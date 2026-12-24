package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

const (
	colEoschoolCurriculumProgress        = "eoschool_curriculum_progress"
	eoschoolCurriculumDefaultStudentKey  = "elias-osteicoechea"
	eoschoolCurriculumDefaultStudentName = "Elías Osteicoechea"
	eoschoolCurriculumDefaultFirstName   = "Elías"
	eoschoolCurriculumDefaultLastName    = "Osteicoechea"
	eoschoolCurriculumDefaultGrade       = "3er grado"
	eoschoolCurriculumDefaultAge         = 8
	// Intake limit before downscale/WebP (phone camera JPEGs are often >5 MiB).
	eoschoolCurriculumStudentMaxPhoto = 20 << 20
)

var eoschoolCurriculumDayID = regexp.MustCompile(`^d[1-9][0-9]*$`)

var eoschoolCurriculumSectionIDs = map[string]bool{
	"bib": true, "ide": true, "len": true, "mat": true, "cie": true, "eng": true, "ia": true, "imi": true, "bld": true,
}

var eoschoolCurriculumStudentKeyRe = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type EoschoolCurriculumStudent struct {
	StudentKey     string `json:"studentKey" bson:"student_key"`
	FirstName      string `json:"firstName" bson:"first_name"`
	LastName       string `json:"lastName" bson:"last_name"`
	DisplayName    string `json:"displayName" bson:"display_name"`
	Age            int    `json:"age" bson:"age"`
	Grade          string `json:"grade" bson:"grade"`
	PhotoURL       string `json:"photoUrl,omitempty" bson:"-"`
	PhotoObjectKey string `json:"photoObjectKey,omitempty" bson:"-"`
	HasPhoto       bool   `json:"hasPhoto" bson:"-"`
}

type EoschoolCurriculumProgressDoc struct {
	ID                   string                               `json:"id" bson:"id"`
	OwnerUserID          string                               `json:"ownerUserId" bson:"owner_user_id"`
	StudentKey           string                               `json:"studentKey" bson:"student_key"`
	FirstName            string                               `json:"firstName" bson:"first_name"`
	LastName             string                               `json:"lastName" bson:"last_name"`
	DisplayName          string                               `json:"displayName" bson:"display_name"`
	Age                  int                                  `json:"age" bson:"age"`
	Grade                string                               `json:"grade" bson:"grade"`
	PhotoStorageName     string                               `json:"photoStorageName,omitempty" bson:"photo_storage_name,omitempty"`
	PhotoObjectKey       string                               `json:"-" bson:"photo_object_key,omitempty"`
	PhotoContentType     string                               `json:"photoContentType,omitempty" bson:"photo_content_type,omitempty"`
	SectionsDone         []string                             `json:"sectionsDone" bson:"sections_done"`
	ActivityScores       map[string]int                       `json:"activityScores,omitempty" bson:"activity_scores,omitempty"`
	ActivityScoreNotes   map[string]string                    `json:"activityScoreNotes,omitempty" bson:"activity_score_notes,omitempty"`
	ActivityRecords      map[string]EoschoolActivityRecord    `json:"activityRecords,omitempty" bson:"activity_records,omitempty"`
	HomeworkAttempts     map[string][]EoschoolHomeworkAttempt `json:"homeworkAttempts,omitempty" bson:"homework_attempts,omitempty"`
	HomeworkRetry        map[string]int                       `json:"homeworkRetry,omitempty" bson:"homework_retry,omitempty"`
	HomeworkElapsed      map[string]int                       `json:"homeworkElapsed,omitempty" bson:"homework_elapsed,omitempty"`
	ActivityPhotos       map[string]string                    `json:"-" bson:"activity_photos,omitempty"`
	ActivityPhotoList    map[string][]string                  `json:"-" bson:"activity_photo_list,omitempty"`
	ActivityPhotoObjects map[string]string                    `json:"-" bson:"activity_photo_objects,omitempty"`
	SemesterWorks        []EoschoolSemesterWork               `json:"semesterWorks,omitempty" bson:"semester_works,omitempty"`
	OutingYear           string                               `json:"outingYear,omitempty" bson:"outing_year,omitempty"`
	Outings              []EoschoolOuting                     `json:"outings,omitempty" bson:"outings,omitempty"`
	CreatedAt            time.Time                            `json:"createdAt" bson:"created_at"`
	UpdatedAt            time.Time                            `json:"updatedAt" bson:"updated_at"`
}

// EoschoolActivityItem is one normalized answer. Photos stay as evidence;
// this struct is what analytics reads. mult/div items mirror an arithpack cell.
type EoschoolActivityItem struct {
	Kind     string `json:"kind" bson:"kind"`
	Prompt   string `json:"prompt,omitempty" bson:"prompt,omitempty"`
	Answer   string `json:"answer,omitempty" bson:"answer,omitempty"`
	Rewrite  string `json:"rewrite,omitempty" bson:"rewrite,omitempty"`
	Page     int    `json:"page,omitempty" bson:"page,omitempty"`
	Row      int    `json:"row,omitempty" bson:"row,omitempty"`
	Col      int    `json:"col,omitempty" bson:"col,omitempty"`
	A        int    `json:"a,omitempty" bson:"a,omitempty"`
	B        int    `json:"b,omitempty" bson:"b,omitempty"`
	Given    *int   `json:"given,omitempty" bson:"given,omitempty"`
	Expected int    `json:"expected,omitempty" bson:"expected,omitempty"`
	Correct  *bool  `json:"correct,omitempty" bson:"correct,omitempty"`
	Note     string `json:"note,omitempty" bson:"note,omitempty"`
	Score    int    `json:"score,omitempty" bson:"score,omitempty"`
	Region   string `json:"region,omitempty" bson:"region,omitempty"`
}

// EoschoolActivityRecord is the graded reading of one day+section.
// Photos stores the task-photo file names this reading came from.
// PhotoPaths is filled on read as the API download URL for each name.
type EoschoolActivityRecord struct {
	Summary    string                 `json:"summary" bson:"summary"`
	Rewrite    string                 `json:"rewrite,omitempty" bson:"rewrite,omitempty"`
	Kind       string                 `json:"kind" bson:"kind"`
	Items      []EoschoolActivityItem `json:"items" bson:"items"`
	Photos     []string               `json:"photos,omitempty" bson:"photos,omitempty"`
	PhotoPaths []string               `json:"photoPaths,omitempty" bson:"-"`
}

// EoschoolHomeworkInkSnap is the child's drawing on one sheet of an attempt.
type EoschoolHomeworkInkSnap struct {
	Index int    `json:"index" bson:"index"`
	SVG   string `json:"svg,omitempty" bson:"svg,omitempty"`
}

// EoschoolHomeworkAttempt is one graded reading of a subject's sheet.
// Attempt 1 keeps the child's drawing. The reprint, with right answers in
// the sheet font and wrong ones blank, is shown as attempt 2.
type EoschoolHomeworkAttempt struct {
	N       int                       `json:"n" bson:"n"`
	Summary string                    `json:"summary" bson:"summary"`
	Score   int                       `json:"score" bson:"score"`
	Items   []EoschoolActivityItem    `json:"items" bson:"items"`
	Inks    []EoschoolHomeworkInkSnap `json:"inks,omitempty" bson:"inks,omitempty"`
	At      time.Time                 `json:"at" bson:"at"`
}

// EoschoolActivityFact rolls multiplication and division items across days.
type EoschoolActivityFact struct {
	Key      string  `json:"key"`
	Kind     string  `json:"kind"`
	A        int     `json:"a,omitempty"`
	B        int     `json:"b,omitempty"`
	Label    string  `json:"label"`
	Attempts int     `json:"attempts"`
	Misses   int     `json:"misses"`
	Avg      float64 `json:"avg"`
}

func eoschoolCurriculumSectionKey(dayID, sectionID string) string {
	return dayID + ":" + sectionID
}

func normalizeEoschoolCurriculumStudentKey(raw string) string {
	key := strings.TrimSpace(strings.ToLower(raw))
	if key == "" {
		return eoschoolCurriculumDefaultStudentKey
	}
	return key
}

func eoschoolCurriculumDisplayName(first, last string) string {
	return strings.TrimSpace(first + " " + last)
}

func defaultEoschoolCurriculumProgress(ownerUserID, studentKey string) EoschoolCurriculumProgressDoc {
	now := time.Now().UTC()
	first := eoschoolCurriculumDefaultFirstName
	last := eoschoolCurriculumDefaultLastName
	name := eoschoolCurriculumDefaultStudentName
	grade := eoschoolCurriculumDefaultGrade
	age := eoschoolCurriculumDefaultAge
	if studentKey != eoschoolCurriculumDefaultStudentKey {
		name = strings.TrimSpace(studentKey)
		first = name
		last = ""
	}
	return EoschoolCurriculumProgressDoc{
		OwnerUserID:  ownerUserID,
		StudentKey:   studentKey,
		FirstName:    first,
		LastName:     last,
		DisplayName:  name,
		Age:          age,
		Grade:        grade,
		SectionsDone: []string{},
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

func (d EoschoolCurriculumProgressDoc) studentView() EoschoolCurriculumStudent {
	first := strings.TrimSpace(d.FirstName)
	last := strings.TrimSpace(d.LastName)
	display := strings.TrimSpace(d.DisplayName)
	if display == "" {
		display = eoschoolCurriculumDisplayName(first, last)
	}
	if first == "" && display != "" {
		parts := strings.Fields(display)
		if len(parts) > 0 {
			first = parts[0]
		}
		if len(parts) > 1 {
			last = strings.Join(parts[1:], " ")
		}
	}
	objectKey := ""
	if validS3ObjectKey(d.PhotoObjectKey) {
		objectKey = d.PhotoObjectKey
	}
	hasPhoto := strings.TrimSpace(d.PhotoStorageName) != "" || objectKey != ""
	out := EoschoolCurriculumStudent{
		StudentKey:     d.StudentKey,
		FirstName:      first,
		LastName:       last,
		DisplayName:    display,
		Age:            d.Age,
		Grade:          d.Grade,
		HasPhoto:       hasPhoto,
		PhotoObjectKey: objectKey,
	}
	if hasPhoto {
		out.PhotoURL = eoschoolCurriculumStudentPhotoURL(d.StudentKey)
	}
	return out
}

func eoschoolCurriculumStudentPhotoURL(studentKey string) string {
	return "/api/eoschool/curriculum/students/" + studentKey + "/photo"
}

func validateEoschoolCurriculumSectionToggle(dayID, sectionID string) bool {
	dayID = strings.TrimSpace(dayID)
	sectionID = strings.TrimSpace(sectionID)
	if !eoschoolCurriculumDayID.MatchString(dayID) {
		return false
	}
	return eoschoolCurriculumSectionIDs[sectionID]
}

func slugifyEoschoolCurriculumStudentKey(first, last string) string {
	raw := strings.TrimSpace(first) + " " + strings.TrimSpace(last)
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	s, _, _ := transform.String(t, raw)
	s = strings.ToLower(s)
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
	if out == "" {
		out = "student"
	}
	if len(out) > 64 {
		out = out[:64]
		out = strings.Trim(out, "-")
	}
	return out
}

func applyEoschoolStudentProfile(doc *EoschoolCurriculumProgressDoc, first, last, grade string) error {
	hydrateEoschoolCurriculumStudentNames(doc)
	nextAge := doc.Age
	if nextAge < 3 || nextAge > 99 {
		nextAge = eoschoolCurriculumDefaultAge
	}
	first = strings.TrimSpace(first)
	last = strings.TrimSpace(last)
	grade = strings.TrimSpace(grade)
	if err := validateEoschoolCurriculumStudentProfile(first, last, grade, nextAge); err != nil {
		return err
	}
	doc.FirstName = first
	doc.LastName = last
	doc.Grade = grade
	doc.Age = nextAge
	doc.DisplayName = eoschoolCurriculumDisplayName(first, last)
	return nil
}

func studentProfileMessage(err error) string {
	if err == nil {
		return ""
	}
	switch err.Error() {
	case "name_required", "name_too_long":
		return "Escribe el nombre y el apellido."
	case "grade_invalid":
		return "Elige el grado."
	default:
		return "Revisa los datos del niño e intenta de nuevo."
	}
}

func validateEoschoolCurriculumStudentProfile(first, last, grade string, age int) error {
	first = strings.TrimSpace(first)
	last = strings.TrimSpace(last)
	grade = strings.TrimSpace(grade)
	if first == "" || last == "" {
		return fmt.Errorf("name_required")
	}
	if len(first) > 80 || len(last) > 80 {
		return fmt.Errorf("name_too_long")
	}
	if age < 3 || age > 99 {
		return fmt.Errorf("age_invalid")
	}
	if !validCurriculumGrade(grade) {
		return fmt.Errorf("grade_invalid")
	}
	return nil
}

func validCurriculumGrade(grade string) bool {
	switch strings.TrimSpace(grade) {
	case "1er grado", "2do grado", "3er grado", "4to grado", "5to grado", "6to grado", "DT1":
		return true
	default:
		return false
	}
}

func validateEoschoolCurriculumStudentKeyExplicit(key string) bool {
	key = strings.TrimSpace(strings.ToLower(key))
	if key == "" || len(key) > 80 {
		return false
	}
	return eoschoolCurriculumStudentKeyRe.MatchString(key)
}
