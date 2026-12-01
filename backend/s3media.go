package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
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

var s3ObjectKeyRe = regexp.MustCompile(`^(users/profile/[a-z0-9-]{1,64}(?:/[a-z0-9-]{1,64})?\.webp|app/[a-z0-9-]{1,64}/[a-z0-9-]{1,64}/[1-9][0-9]*/[1-9][0-9]*/[a-z]{2,8}/p[0-9a-f]{16}\.webp)$`)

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

func s3Username(user *User) string {
	if user == nil {
		return "user"
	}
	if s := s3Slug(user.Username); s != "" {
		return s
	}
	if s := s3Slug(user.ID); s != "" {
		return s
	}
	return "user"
}

func userProfileObjectKey(username string) (string, error) {
	user := s3Slug(username)
	if user == "" {
		return "", fmt.Errorf("invalid profile key")
	}
	key := "users/profile/" + user + ".webp"
	if !validS3ObjectKey(key) {
		return "", fmt.Errorf("invalid profile key")
	}
	return key, nil
}

func profileObjectKey(username, studentKey string) (string, error) {
	user := s3Slug(username)
	student := s3Slug(studentKey)
	if user == "" || student == "" {
		return "", fmt.Errorf("invalid profile key")
	}
	key := "users/profile/" + user + "/" + student + ".webp"
	if !validS3ObjectKey(key) {
		return "", fmt.Errorf("invalid profile key")
	}
	return key, nil
}

func classObjectKey(username, studentKey, section, name string, planDay int) (string, error) {
	user := s3Slug(username)
	student := s3Slug(studentKey)
	sec := s3Slug(section)
	if user == "" || student == "" || !eoschoolCurriculumSectionIDs[sec] || !validEoschoolActivityPhotoName(name) || planDay < 1 {
		return "", fmt.Errorf("invalid class key")
	}
	week := (planDay-1)/5 + 1
	key := fmt.Sprintf("app/%s/%s/%d/%d/%s/%s", user, student, week, planDay, sec, name)
	if !validS3ObjectKey(key) {
		return "", fmt.Errorf("invalid class key")
	}
	return key, nil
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
	if m == nil || !validS3ObjectKey(key) {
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
	return io.ReadAll(io.LimitReader(out.Body, eoschoolCurriculumStudentMaxPhoto+1))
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

func s3Missing(err error) bool {
	var nsk *types.NoSuchKey
	if errors.As(err, &nsk) {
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
	key, err := profileObjectKey(s3Username(owner), studentKey)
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
	key, err := userProfileObjectKey(s3Username(user))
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
	owner, err := a.store.UserByID(ctx, ownerID)
	if err != nil {
		return "", err
	}
	key, err := profileObjectKey(s3Username(owner), studentKey)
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

func (a *App) putClassPhoto(ctx context.Context, ownerID, studentKey, dayID, section, name string, body []byte) (string, error) {
	planDay := planDayOf(dayID)
	if planDay < s3MediaFromPlanDay {
		return "", a.curriculumMaterialsFS.put(ownerID, studentKey, dayID, section, name, body)
	}
	if a.s3media == nil {
		return "", errS3Required
	}
	owner, err := a.store.UserByID(ctx, ownerID)
	if err != nil {
		return "", err
	}
	key, err := classObjectKey(s3Username(owner), studentKey, section, name, planDay)
	if err != nil {
		return "", err
	}
	if err = a.s3media.put(ctx, key, body, "image/webp"); err != nil {
		return "", err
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
