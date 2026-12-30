package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

const s3MediaFromPlanDay = 42

var errS3Required = errors.New("s3 required")
var errProfilePresent = errors.New("profile present")

var s3ObjectKeyRe = regexp.MustCompile(`^(?:` +
	`users/profile/[a-z0-9-]{1,64}(?:/[a-z0-9-]{1,64})?\.webp|` +
	`app/[a-z0-9-]{1,64}/[a-z0-9-]{1,64}/[1-9][0-9]*/[1-9][0-9]*/[a-z]{2,8}/p[0-9a-f]{16}\.webp|` +
	`app/[0-9a-f]{24}(?:[0-9a-f]{8})?_perfil\.webp|` +
	`app/[0-9a-f]{24}(?:[0-9a-f]{8})?_[a-z0-9]{1,64}_perfil\.webp|` +
	`app/[0-9a-f]{24}(?:[0-9a-f]{8})?_[a-z0-9]{1,64}_[12][0-9]{3}_s[12]_[a-z0-9]{1,24}_[1-9][0-9]*_[1-9][0-9]*_[a-z]{2,8}_[1-9][0-9]*_[1-9][0-9]*\.(?:webp|mp4|webm|blend)|` +
	`app/[0-9a-f]{24}(?:[0-9a-f]{8})?_[a-z0-9]{1,64}_[12][0-9]{3}_s[12]_[a-z0-9]{1,24}_[1-9][0-9]*_[1-9][0-9]*_[a-z]{2,8}_[1-9][0-9]*_[1-9][0-9]*_v2\.webp|` +
	`app/[0-9a-f]{24}(?:[0-9a-f]{8})?_[a-z0-9]{1,64}_salida_[0-9a-f]{8,40}_(?:drawing|photo)_p[0-9a-f]{16}\.webp|` +
	`app/clase_[1-9][0-9]{0,2}_[a-z]{2,8}_[a-f0-9]{16}\.webp|` +
	`app/[0-9a-f]{24}(?:[0-9a-f]{8})?_[a-z0-9]{1,64}_replica_[1-9][0-9]*_[a-z]{2,8}_[a-z0-9._-]{1,64}_[a-f0-9]{16}\.webp|` +
	`app/[0-9a-f]{24}(?:[0-9a-f]{8})?_logic_[0-9a-f]{32}_[0-9a-f]{24}_[a-f0-9]{16}\.webp|` +
	`app/archive/[0-9a-f]{24}(?:[0-9a-f]{8})?_[a-z0-9]{1,64}_[12][0-9]{3}_s[12]_[a-z0-9]{1,24}_[1-9][0-9]*_[1-9][0-9]*_[0-9]{8}t[0-9]{6}z\.(?:pdf|zip)` +
	`)$`)

type s3Media struct {
	client *s3.Client
	bucket string
}

func newS3Media(ctx context.Context) (*s3Media, error) {
	bucket := strings.TrimSpace(os.Getenv("AWS_S3_BUCKET"))
	region := strings.TrimSpace(os.Getenv("AWS_REGION"))
	access := strings.TrimSpace(os.Getenv("AWS_ACCESS_KEY_ID"))
	secret := strings.TrimSpace(os.Getenv("AWS_SECRET_ACCESS_KEY"))
	if bucket == "" && region == "" && access == "" && secret == "" {
		return nil, nil
	}
	if bucket == "" || region == "" || access == "" || secret == "" {
		return nil, errors.New("AWS_S3_BUCKET, AWS_REGION, AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY must be set together")
	}
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(access, secret, "")),
	)
	if err != nil {
		return nil, err
	}
	return &s3Media{client: s3.NewFromConfig(cfg), bucket: bucket}, nil
}

func validS3ObjectKey(key string) bool {
	return s3ObjectKeyRe.MatchString(key)
}

func s3Slug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if ok {
			b.WriteRune(r)
			prevDash = false
			continue
		}
		if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 64 {
		out = strings.Trim(out[:64], "-")
	}
	return out
}

func s3UserToken(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	if len(id) != 24 && len(id) != 32 {
		return ""
	}
	for _, r := range id {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return ""
		}
	}
	return id
}

func studentFileToken(studentKey string) string {
	return strings.ReplaceAll(s3Slug(studentKey), "-", "")
}

func gradeFileToken(grade string) string {
	token := strings.ReplaceAll(s3Slug(grade), "-", "")
	if token == "" {
		token = "grado"
	}
	if len(token) > 24 {
		token = token[:24]
	}
	return token
}

func studyPeriod(planDay int) string {
	if planDay > 100 {
		return "s2"
	}
	return "s1"
}

func userProfileObjectKey(userID string) (string, error) {
	user := s3UserToken(userID)
	if user == "" {
		return "", fmt.Errorf("invalid profile key")
	}
	key := "app/" + user + "_perfil.webp"
	if !validS3ObjectKey(key) {
		return "", fmt.Errorf("invalid profile key")
	}
	return key, nil
}

func profileObjectKey(userID, studentKey string) (string, error) {
	user := s3UserToken(userID)
	student := studentFileToken(studentKey)
	if user == "" || student == "" {
		return "", fmt.Errorf("invalid profile key")
	}
	key := "app/" + user + "_" + student + "_perfil.webp"
	if !validS3ObjectKey(key) {
		return "", fmt.Errorf("invalid profile key")
	}
	return key, nil
}

const archiveObjectMax = 120 << 20

func archiveDayPrefix(userID, studentKey, grade string, year, planDay int) (string, error) {
	user := s3UserToken(userID)
	student := studentFileToken(studentKey)
	level := gradeFileToken(grade)
	if user == "" || student == "" || year < 1000 || planDay < 1 || planDay > 200 {
		return "", fmt.Errorf("invalid archive key")
	}
	week := (planDay-1)/5 + 1
	return fmt.Sprintf("app/archive/%s_%s_%d_%s_%s_%d_%d_", user, student, year, studyPeriod(planDay), level, week, planDay), nil
}

func archiveObjectKey(userID, studentKey, grade string, year, planDay int, at time.Time, ext string) (string, error) {
	if ext != ".pdf" && ext != ".zip" {
		return "", fmt.Errorf("invalid archive key")
	}
	prefix, err := archiveDayPrefix(userID, studentKey, grade, year, planDay)
	if err != nil {
		return "", err
	}
	key := prefix + at.UTC().Format("20060102t150405z") + ext
	if !validS3ObjectKey(key) {
		return "", fmt.Errorf("invalid archive key")
	}
	return key, nil
}

func validArchivePrefix(prefix string) bool {
	if !strings.HasPrefix(prefix, "app/archive/") || !strings.HasSuffix(prefix, "_") || strings.Contains(prefix, "..") {
		return false
	}
	for _, r := range prefix {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '/'
		if !ok {
			return false
		}
	}
	return true
}

func classObjectKey(userID, studentKey, grade, section string, year, planDay, attempt, page int) (string, error) {
	return classEvidenceKey(userID, studentKey, grade, section, year, planDay, attempt, page, ".webp")
}

func classEvidenceKey(userID, studentKey, grade, section string, year, planDay, attempt, page int, ext string) (string, error) {
	switch ext {
	case ".webp", ".mp4", ".webm", ".blend":
	default:
		return "", fmt.Errorf("invalid class key")
	}
	user := s3UserToken(userID)
	student := studentFileToken(studentKey)
	level := gradeFileToken(grade)
	sec := s3Slug(section)
	if user == "" || student == "" || !eoschoolCurriculumSectionIDs[sec] || year < 1000 || planDay < 1 || planDay > 200 || attempt < 1 || page < 1 {
		return "", fmt.Errorf("invalid class key")
	}
	week := (planDay-1)/5 + 1
	key := fmt.Sprintf("app/%s_%s_%d_%s_%s_%d_%d_%s_%d_%d%s", user, student, year, studyPeriod(planDay), level, week, planDay, sec, attempt, page, ext)
	if !validS3ObjectKey(key) {
		return "", fmt.Errorf("invalid class key")
	}
	return key, nil
}

func outingObjectKey(userID, studentKey, outingID, kind, name string) (string, error) {
	user := s3UserToken(userID)
	student := studentFileToken(studentKey)
	if user == "" || student == "" || !validEoschoolOutingID(outingID) || !validEoschoolOutingKind(kind) || !eoschoolActivityPhotoFileRe.MatchString(name) {
		return "", fmt.Errorf("invalid outing key")
	}
	key := "app/" + user + "_" + student + "_salida_" + outingID + "_" + kind + "_" + name
	if !validS3ObjectKey(key) {
		return "", fmt.Errorf("invalid outing key")
	}
	return key, nil
}

func (a *App) putOutingImage(ctx context.Context, ownerID, studentKey, outingID, kind, name string, body []byte) error {
	if a.s3media == nil {
		return a.curriculumMaterialsFS.put(ownerID, studentKey, "outings", outingID, name, body)
	}
	key, err := outingObjectKey(ownerID, studentKey, outingID, kind, name)
	if err != nil {
		return err
	}
	return a.s3media.put(ctx, key, body, "image/webp")
}

func (a *App) deleteOutingImage(ctx context.Context, ownerID, studentKey, outingID, kind, name string) error {
	var s3err error
	if a.s3media != nil {
		if key, err := outingObjectKey(ownerID, studentKey, outingID, kind, name); err == nil {
			s3err = a.s3media.delete(ctx, key)
		}
	}
	fserr := a.curriculumMaterialsFS.delete(ownerID, studentKey, "outings", outingID, name)
	if s3err != nil {
		return s3err
	}
	return fserr
}

func (a *App) readOutingImage(ctx context.Context, ownerID, studentKey, outingID, kind, name string) ([]byte, error) {
	key, keyErr := outingObjectKey(ownerID, studentKey, outingID, kind, name)
	if a.s3media != nil && keyErr == nil {
		data, err := a.s3media.get(ctx, key)
		if err == nil {
			return data, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	data, err := a.curriculumMaterialsFS.readAll(ownerID, studentKey, "outings", outingID, name)
	if err != nil || a.s3media == nil || keyErr != nil || len(data) == 0 {
		return data, err
	}
	if putErr := a.s3media.put(ctx, key, data, "image/webp"); putErr == nil {
		_ = a.curriculumMaterialsFS.delete(ownerID, studentKey, "outings", outingID, name)
	}
	return data, nil
}

func nextClassPhotoPage(doc EoschoolCurriculumProgressDoc, userID, studentKey, grade, section string, year, planDay, attempt int) int {
	for page := 1; page <= eoschoolActivityPhotoMax; page++ {
		used := false
		for _, ext := range []string{".webp", ".mp4", ".webm", ".blend"} {
			key, err := classEvidenceKey(userID, studentKey, grade, section, year, planDay, attempt, page, ext)
			if err != nil {
				return page
			}
			for _, stored := range doc.ActivityPhotoObjects {
				if stored == key {
					used = true
					break
				}
			}
			if used {
				break
			}
		}
		if !used {
			return page
		}
	}
	return eoschoolActivityPhotoMax + 1
}

func (m *s3Media) put(ctx context.Context, key string, body []byte, contentType string) error {
	if m == nil || !validS3ObjectKey(key) || len(body) == 0 {
		return fmt.Errorf("invalid s3 put")
	}
	ctx, cancel := s3CallContext(ctx)
	defer cancel()
	_, err := m.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:               aws.String(m.bucket),
		Key:                  aws.String(key),
		Body:                 bytes.NewReader(body),
		ContentLength:        aws.Int64(int64(len(body))),
		ContentType:          aws.String(contentType),
		ServerSideEncryption: types.ServerSideEncryptionAes256,
	})
	return err
}

func (m *s3Media) get(ctx context.Context, key string) ([]byte, error) {
	return m.readObject(ctx, key, eoschoolCurriculumStudentMaxPhoto+1)
}

func (m *s3Media) readObject(ctx context.Context, key string, limit int64) ([]byte, error) {
	if m == nil || !validS3ObjectKey(key) || limit < 1 {
		return nil, fmt.Errorf("invalid s3 get")
	}
	ctx, cancel := s3CallContext(ctx)
	defer cancel()
	out, err := m.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(m.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		if s3Missing(err) {
			return nil, os.ErrNotExist
		}
		return nil, err
	}
	defer out.Body.Close()
	body, err := io.ReadAll(io.LimitReader(out.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("s3 object too large")
	}
	return body, nil
}

func (m *s3Media) listPrefix(ctx context.Context, prefix string) ([]string, error) {
	if m == nil || !validArchivePrefix(prefix) {
		return nil, fmt.Errorf("invalid s3 list")
	}
	ctx, cancel := s3CallContext(ctx)
	defer cancel()
	var keys []string
	var token *string
	for {
		out, err := m.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket:            aws.String(m.bucket),
			Prefix:            aws.String(prefix),
			ContinuationToken: token,
			MaxKeys:           aws.Int32(200),
		})
		if err != nil {
			return nil, err
		}
		for _, obj := range out.Contents {
			key := aws.ToString(obj.Key)
			if strings.HasPrefix(key, prefix) && validS3ObjectKey(key) {
				keys = append(keys, key)
			}
		}
		if !aws.ToBool(out.IsTruncated) || len(keys) >= 200 || out.NextContinuationToken == nil {
			break
		}
		token = out.NextContinuationToken
	}
	return keys, nil
}

func (m *s3Media) delete(ctx context.Context, key string) error {
	if key == "" {
		return nil
	}
	if m == nil || !validS3ObjectKey(key) {
		return fmt.Errorf("invalid s3 delete")
	}
	ctx, cancel := s3CallContext(ctx)
	defer cancel()
	_, err := m.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(m.bucket),
		Key:    aws.String(key),
	})
	if err != nil && s3Missing(err) {
		return nil
	}
	return err
}

func s3CallContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, 30*time.Second)
}

func (m *s3Media) exists(ctx context.Context, key string) (bool, error) {
	if m == nil || !validS3ObjectKey(key) {
		return false, fmt.Errorf("invalid s3 head")
	}
	ctx, cancel := s3CallContext(ctx)
	defer cancel()
	_, err := m.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(m.bucket),
		Key:    aws.String(key),
	})
	if err == nil {
		return true, nil
	}
	if s3Missing(err) {
		return false, nil
	}
	return false, err
}

func s3Missing(err error) bool {
	var nsk *types.NoSuchKey
	if errors.As(err, &nsk) {
		return true
	}
	var nf *types.NotFound
	if errors.As(err, &nf) {
		return true
	}
	var re *smithyhttp.ResponseError
	return errors.As(err, &re) && re.HTTPStatusCode() == 404
}

func classPhotoObjectKey(doc EoschoolCurriculumProgressDoc, name string) string {
	if doc.ActivityPhotoObjects == nil {
		return ""
	}
	key := doc.ActivityPhotoObjects[name]
	if !validS3ObjectKey(key) {
		return ""
	}
	return key
}

func (a *App) adoptStudentProfilePhoto(ctx context.Context, owner *User, studentKey string) bool {
	if a == nil || a.s3media == nil || owner == nil {
		return false
	}
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	key, err := profileObjectKey(owner.ID, studentKey)
	if err != nil {
		return false
	}
	if _, err = a.readProfilePhoto(ctx, key); err != nil {
		return false
	}
	_, err = a.eoschoolCurriculum.UpdateStudent(ctx, owner.ID, studentKey, func(doc *EoschoolCurriculumProgressDoc) error {
		if validS3ObjectKey(doc.PhotoObjectKey) {
			return errProfilePresent
		}
		doc.PhotoObjectKey = key
		doc.PhotoStorageName = "photo.webp"
		doc.PhotoContentType = "image/webp"
		return nil
	})
	return err == nil
}

func (a *App) putUserProfilePhoto(ctx context.Context, user *User, body []byte) (string, error) {
	if a.s3media == nil {
		return "", errS3Required
	}
	key, err := userProfileObjectKey(user.ID)
	if err != nil {
		return "", err
	}
	if err = a.s3media.put(ctx, key, body, "image/webp"); err != nil {
		return "", err
	}
	return key, nil
}

func (a *App) putProfilePhoto(ctx context.Context, ownerID, studentKey string, body []byte) (string, error) {
	if a.s3media == nil {
		return "", errS3Required
	}
	key, err := profileObjectKey(ownerID, studentKey)
	if err != nil {
		return "", err
	}
	if err = a.s3media.put(ctx, key, body, "image/webp"); err != nil {
		return "", err
	}
	return key, nil
}

func (a *App) readProfilePhoto(ctx context.Context, objectKey string) ([]byte, error) {
	if a.s3media == nil {
		return nil, errS3Required
	}
	return a.s3media.get(ctx, objectKey)
}

func (a *App) deleteProfilePhoto(ctx context.Context, objectKey string) error {
	if objectKey == "" {
		return nil
	}
	if a.s3media == nil {
		return errS3Required
	}
	return a.s3media.delete(ctx, objectKey)
}

func (a *App) putClassPhoto(ctx context.Context, ownerID, studentKey, dayID, section, name string, doc EoschoolCurriculumProgressDoc, body []byte) (string, error) {
	planDay := planDayOf(dayID)
	if planDay < s3MediaFromPlanDay || a.s3media == nil {
		return "", a.curriculumMaterialsFS.put(ownerID, studentKey, dayID, section, name, body)
	}
	owner, err := a.store.UserByID(ctx, ownerID)
	if err != nil {
		return "", a.curriculumMaterialsFS.put(ownerID, studentKey, dayID, section, name, body)
	}
	sectionKey := eoschoolCurriculumSectionKey(dayID, section)
	attempt := openAttemptNumber(&doc, sectionKey)
	if attempt < 1 {
		attempt = 1
	}
	year := time.Now().UTC().Year()
	page := nextClassPhotoPage(doc, owner.ID, studentKey, doc.Grade, section, year, planDay, attempt)
	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" {
		ext = ".webp"
	}
	key, err := classEvidenceKey(owner.ID, studentKey, doc.Grade, section, year, planDay, attempt, page, ext)
	if err != nil {
		return "", a.curriculumMaterialsFS.put(ownerID, studentKey, dayID, section, name, body)
	}
	if err = a.s3media.put(ctx, key, body, evidenceContentType(name)); err != nil {
		return "", a.curriculumMaterialsFS.put(ownerID, studentKey, dayID, section, name, body)
	}
	return key, nil
}

func (a *App) deleteClassPhoto(ctx context.Context, ownerID, studentKey, dayID, section, name, objectKey string) error {
	if objectKey != "" {
		if a.s3media == nil {
			return errS3Required
		}
		return a.s3media.delete(ctx, objectKey)
	}
	return a.curriculumMaterialsFS.delete(ownerID, studentKey, dayID, section, name)
}

func (a *App) readClassPhoto(ctx context.Context, ownerID, studentKey, dayID, section, name, objectKey string) ([]byte, error) {
	if objectKey != "" {
		if a.s3media == nil {
			return nil, errS3Required
		}
		return a.s3media.get(ctx, objectKey)
	}
	return a.curriculumMaterialsFS.readAll(ownerID, studentKey, dayID, section, name)
}

func rememberClassObject(row *EoschoolCurriculumProgressDoc, name, objectKey string) {
	if row == nil || objectKey == "" || !validS3ObjectKey(objectKey) {
		return
	}
	if row.ActivityPhotoObjects == nil {
		row.ActivityPhotoObjects = map[string]string{}
	}
	row.ActivityPhotoObjects[name] = objectKey
}
