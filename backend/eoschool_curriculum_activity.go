package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	eoschoolActivityRecordMaxItems = 128
	eoschoolActivitySummaryMax     = 500
	eoschoolActivityRewriteMax     = 4000
	eoschoolActivityPromptMax      = 300
	eoschoolActivityAnswerMax      = 800
	eoschoolActivityItemRewriteMax = 800
	eoschoolActivityNoteMax        = 160
	eoschoolActivityRecordMaxBody  = 1 << 18
)

var errEoschoolActivityRecord = errors.New("activity record")
var errEoschoolActivityPhotoRef = errors.New("activity photo ref")

const (
	eoschoolActivityPhotoName = "activity.webp"
	eoschoolActivityPhotoMax  = 40
	sheetPhotoMax             = 6
	eoschoolActivityScoreKey  = "20797190"
)

var errEoschoolActivityPhotoLimit = errors.New("activity photo limit")

var eoschoolActivityPhotoFileRe = regexp.MustCompile(`^p[0-9a-f]{16}\.(?:webp|mp4|webm|blend)$`)

func validEoschoolActivityPhotoName(name string) bool {
	return name == eoschoolActivityPhotoName || eoschoolActivityPhotoFileRe.MatchString(name)
}

func eoschoolActivityScoreKeyOK(user *User, key string) bool {
	if user == nil || (user.Role != roleAdmin && user.Role != roleTutor) {
		return false
	}
	got := []byte(strings.TrimSpace(key))
	want := []byte(eoschoolActivityScoreKey)
	if len(got) != len(want) {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

func markEoschoolSectionDone(row *EoschoolCurriculumProgressDoc, key string) {
	for _, existing := range row.SectionsDone {
		if existing == key {
			return
		}
	}
	row.SectionsDone = append(row.SectionsDone, key)
}

const day52IAKey = "d52:ia"
const day52IASummary = "El video está subido. La actividad está aprobada."
const day53IAKey = "d53:ia"
const day53IASummary = "La pared de seis hiladas está hecha. La foto y el video están subidos."
const day54IAKey = "d54:ia"
const day54IASummary = "El dormitorio de 4 por 3 está armado. Las fotos y el video están subidos."

func evidenceIsVideo(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp4", ".webm":
		return true
	default:
		return false
	}
}

func day52IAApprovedItem() EoschoolActivityItem {
	ok := true
	return EoschoolActivityItem{
		Kind:    "text",
		Prompt:  "El video",
		Answer:  "Subido",
		Correct: &ok,
		Score:   100,
	}
}

func day52IASettled(row *EoschoolCurriculumProgressDoc) bool {
	if row == nil || row.ActivityScores[day52IAKey] != 100 {
		return false
	}
	latest, graded := latestGradedAttempt(row.HomeworkAttempts[day52IAKey])
	if !graded || latest.Score != 100 || latest.Summary != day52IASummary || len(latest.Items) != 1 {
		return false
	}
	item := latest.Items[0]
	if item.Prompt != "El video" || item.Score != 100 || item.Correct == nil || !*item.Correct {
		return false
	}
	for _, key := range row.SectionsDone {
		if key == day52IAKey {
			return true
		}
	}
	return false
}

// approveDay52IAVideo marks day 52 IA at 100.
// The sheet has no questions: the video is the finished activity.
func approveDay52IAVideo(row *EoschoolCurriculumProgressDoc) bool {
	if row == nil || day52IASettled(row) {
		return false
	}
	if row.HomeworkAttempts == nil {
		row.HomeworkAttempts = map[string][]EoschoolHomeworkAttempt{}
	}
	list := row.HomeworkAttempts[day52IAKey]
	n := latestAttemptNumber(list)
	if n == 0 {
		n = 1
		list = append(list, EoschoolHomeworkAttempt{N: n, At: time.Now().UTC()})
	}
	for i := range list {
		if list[i].N != n {
			continue
		}
		list[i].Score = 100
		list[i].Summary = day52IASummary
		list[i].Items = []EoschoolActivityItem{day52IAApprovedItem()}
		if list[i].At.IsZero() {
			list[i].At = time.Now().UTC()
		}
	}
	row.HomeworkAttempts[day52IAKey] = list
	applyEoschoolActivityScore(row, day52IAKey, 100)
	if row.ActivityScoreNotes == nil {
		row.ActivityScoreNotes = map[string]string{}
	}
	row.ActivityScoreNotes[day52IAKey] = day52IASummary
	if row.ActivityRecords == nil {
		row.ActivityRecords = map[string]EoschoolActivityRecord{}
	}
	row.ActivityRecords[day52IAKey] = EoschoolActivityRecord{
		Summary: day52IASummary,
		Kind:    "prose",
		Items:   []EoschoolActivityItem{day52IAApprovedItem()},
	}
	return true
}

func pastScoreKey(key string) bool {
	return strings.HasPrefix(key, "d51:") || strings.HasPrefix(key, "d52:")
}

// restorePastScores writes back a day 51 or 52 score that remains only on an attempt.
// Keys of any other day, including day 53, stay as they are.
func (a *App) restorePastScores(ctx context.Context, ownerID, studentKey string, doc EoschoolCurriculumProgressDoc) EoschoolCurriculumProgressDoc {
	if a == nil || a.eoschoolCurriculum == nil {
		return doc
	}
	if doc.ActivityScores == nil {
		doc.ActivityScores = map[string]int{}
	}
	for key, list := range doc.HomeworkAttempts {
		if !pastScoreKey(key) {
			continue
		}
		if _, ok := doc.ActivityScores[key]; ok {
			continue
		}
		latest, ok := latestGradedAttempt(list)
		if !ok {
			continue
		}
		if err := a.eoschoolCurriculum.MergeGradedAttempt(ctx, ownerID, studentKey, key, EoschoolHomeworkAttempt{}, EoschoolActivityRecord{}, latest.Score, true, false, false); err != nil {
			continue
		}
		doc.ActivityScores[key] = latest.Score
	}
	return doc
}

func day53IAApprovedItem() EoschoolActivityItem {
	ok := true
	return EoschoolActivityItem{
		Kind:    "text",
		Prompt:  "La pared",
		Answer:  "Subida",
		Correct: &ok,
		Score:   100,
	}
}

// gradeDay53IA marks day 53 IA at 100 when the animation video is stored.
// It writes only that subject. The rest of the student record stays.
func (a *App) gradeDay53IA(ctx context.Context, ownerID, studentKey string) error {
	if a == nil || a.eoschoolCurriculum == nil {
		return nil
	}
	attempt := EoschoolHomeworkAttempt{
		N:       1,
		Score:   100,
		Summary: day53IASummary,
		Items:   []EoschoolActivityItem{day53IAApprovedItem()},
		At:      time.Now().UTC(),
	}
	record := EoschoolActivityRecord{
		Summary: day53IASummary,
		Kind:    "prose",
		Items:   []EoschoolActivityItem{day53IAApprovedItem()},
	}
	return a.eoschoolCurriculum.MergeGradedAttempt(ctx, ownerID, studentKey, day53IAKey, attempt, record, 100, true, true, true)
}

func day54IAApprovedItem() EoschoolActivityItem {
	ok := true
	return EoschoolActivityItem{
		Kind:    "text",
		Prompt:  "El cuarto",
		Answer:  "Subido",
		Correct: &ok,
		Score:   100,
	}
}

// gradeDay54IA marks day 54 IA at 100 when the animation video is stored.
// It writes only that subject. The rest of the student record stays.
func (a *App) gradeDay54IA(ctx context.Context, ownerID, studentKey string) error {
	if a == nil || a.eoschoolCurriculum == nil {
		return nil
	}
	attempt := EoschoolHomeworkAttempt{
		N:       1,
		Score:   100,
		Summary: day54IASummary,
		Items:   []EoschoolActivityItem{day54IAApprovedItem()},
		At:      time.Now().UTC(),
	}
	record := EoschoolActivityRecord{
		Summary: day54IASummary,
		Kind:    "prose",
		Items:   []EoschoolActivityItem{day54IAApprovedItem()},
	}
	return a.eoschoolCurriculum.MergeGradedAttempt(ctx, ownerID, studentKey, day54IAKey, attempt, record, 100, true, true, true)
}

func (a *App) settleDay52IA(ctx context.Context, ownerID, studentKey string, doc EoschoolCurriculumProgressDoc) EoschoolCurriculumProgressDoc {
	if a == nil || a.eoschoolCurriculum == nil || day52IASettled(&doc) {
		return doc
	}
	approveDay52IAVideo(&doc)
	list := doc.HomeworkAttempts[day52IAKey]
	var attempt EoschoolHomeworkAttempt
	for _, item := range list {
		if item.N == latestAttemptNumber(list) {
			attempt = item
		}
	}
	attempt.Inks = nil
	record := doc.ActivityRecords[day52IAKey]
	if err := a.eoschoolCurriculum.MergeGradedAttempt(ctx, ownerID, studentKey, day52IAKey, attempt, record, 100, true, true, true); err != nil {
		return doc
	}
	return doc
}

func applyEoschoolActivityScore(row *EoschoolCurriculumProgressDoc, key string, score int) {
	if row.ActivityScores == nil {
		row.ActivityScores = map[string]int{}
	}
	row.ActivityScores[key] = score
	delete(row.ActivityScoreNotes, key)
	markEoschoolSectionDone(row, key)
	if row.HomeworkAttempts == nil {
		return
	}
	list := row.HomeworkAttempts[key]
	latest, ok := latestGradedAttempt(list)
	if !ok {
		return
	}
	for i := range list {
		if list[i].N == latest.N {
			list[i].Score = score
		}
	}
	row.HomeworkAttempts[key] = list
}

func clipEoschoolText(s string, max int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) > max {
		return string(runes[:max])
	}
	return s
}

func normalizeEoschoolActivityItem(item EoschoolActivityItem) (EoschoolActivityItem, error) {
	item.Kind = strings.ToLower(strings.TrimSpace(item.Kind))
	item.Prompt = clipEoschoolText(item.Prompt, eoschoolActivityPromptMax)
	item.Answer = clipEoschoolText(item.Answer, eoschoolActivityAnswerMax)
	item.Rewrite = clipEoschoolText(item.Rewrite, eoschoolActivityItemRewriteMax)
	item.Note = clipEoschoolText(item.Note, eoschoolActivityNoteMax)
	switch item.Kind {
	case "text":
		if item.Page < 0 || item.Page > 12 {
			item.Page = 0
		}
		item.Row, item.Col = 0, 0
		item.A, item.B, item.Expected = 0, 0, 0
		item.Given = nil
		item.Region = clipEoschoolText(strings.TrimSpace(item.Region), 40)
		if item.Score < 0 {
			item.Score = 0
		}
		if item.Score > 100 {
			item.Score = 100
		}
		if item.Prompt == "" && item.Answer == "" && item.Rewrite == "" {
			return item, errEoschoolActivityRecord
		}
		return item, nil
	case "mult", "div":
		if item.Page < 1 || item.Page > 3 || item.Row < 0 || item.Row > 7 || item.Col < 0 || item.Col > 3 {
			return item, errEoschoolActivityRecord
		}
		if item.A < 1 || item.A > 99 || item.B < 1 || item.B > 99 {
			return item, errEoschoolActivityRecord
		}
		expected := item.A * item.B
		if item.Kind == "div" {
			if item.A%item.B != 0 {
				return item, errEoschoolActivityRecord
			}
			expected = item.A / item.B
		}
		if item.Expected != 0 && item.Expected != expected {
			return item, errEoschoolActivityRecord
		}
		item.Expected = expected
		if item.Given != nil && (*item.Given < 0 || *item.Given > 99999) {
			return item, errEoschoolActivityRecord
		}
		if item.Correct == nil {
			ok := item.Given != nil && *item.Given == expected
			item.Correct = &ok
		}
		return item, nil
	default:
		return item, errEoschoolActivityRecord
	}
}

func eoschoolActivityPhotoAPIPath(studentKey, dayID, sectionID, name string) string {
	q := url.Values{}
	q.Set("studentKey", studentKey)
	q.Set("dayId", dayID)
	q.Set("sectionId", sectionID)
	q.Set("name", name)
	return "/api/v1/homescool/activities/photo?" + q.Encode()
}

func eoschoolActivityPhotoPaths(studentKey, key string, photos []string) []string {
	dayID, sectionID, ok := strings.Cut(key, ":")
	if !ok || studentKey == "" || len(photos) == 0 {
		return nil
	}
	out := make([]string, 0, len(photos))
	for _, name := range photos {
		if !validEoschoolActivityPhotoName(name) {
			continue
		}
		out = append(out, eoschoolActivityPhotoAPIPath(studentKey, dayID, sectionID, name))
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func eoschoolActivityPhotoNameFromRef(raw, studentKey, dayID, sectionID string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if !strings.ContainsAny(raw, "/\\?") {
		if !validEoschoolActivityPhotoName(raw) {
			return "", errEoschoolActivityRecord
		}
		return raw, nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.User != nil {
		return "", errEoschoolActivityRecord
	}
	switch parsed.Path {
	case "/api/v1/homescool/activities/photo", "/api/eoschool/curriculum/activities/photo":
	default:
		return "", errEoschoolActivityRecord
	}
	q := parsed.Query()
	if normalizeEoschoolCurriculumStudentKey(q.Get("studentKey")) != studentKey ||
		strings.TrimSpace(q.Get("dayId")) != dayID ||
		strings.TrimSpace(q.Get("sectionId")) != sectionID {
		return "", errEoschoolActivityRecord
	}
	name := strings.TrimSpace(q.Get("name"))
	if !validEoschoolActivityPhotoName(name) {
		return "", errEoschoolActivityRecord
	}
	return name, nil
}

func normalizeEoschoolActivityPhotoRefs(raw []string, studentKey, dayID, sectionID string) ([]string, error) {
	if len(raw) > eoschoolActivityPhotoMax {
		return nil, errEoschoolActivityRecord
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		name, err := eoschoolActivityPhotoNameFromRef(item, studentKey, dayID, sectionID)
		if err != nil {
			return nil, err
		}
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

func ensureEoschoolActivityPhotoRefs(row *EoschoolCurriculumProgressDoc, key string, photos []string) error {
	if len(photos) == 0 {
		return nil
	}
	have := map[string]struct{}{}
	for _, name := range eoschoolActivityPhotoNames(*row, key) {
		have[name] = struct{}{}
	}
	for _, name := range photos {
		if _, ok := have[name]; !ok {
			return errEoschoolActivityPhotoRef
		}
	}
	return nil
}

func normalizeEoschoolActivityRecord(rec EoschoolActivityRecord, studentKey, dayID, sectionID string) (EoschoolActivityRecord, error) {
	rec.Summary = clipEoschoolText(rec.Summary, eoschoolActivitySummaryMax)
	rec.Rewrite = clipEoschoolText(rec.Rewrite, eoschoolActivityRewriteMax)
	rec.Kind = strings.ToLower(strings.TrimSpace(rec.Kind))
	if rec.Summary == "" {
		return rec, errEoschoolActivityRecord
	}
	switch rec.Kind {
	case "prose", "multiplication", "mixed":
	default:
		return rec, errEoschoolActivityRecord
	}
	if len(rec.Items) > eoschoolActivityRecordMaxItems {
		return rec, errEoschoolActivityRecord
	}
	if rec.Items == nil {
		rec.Items = []EoschoolActivityItem{}
	}
	for i := range rec.Items {
		item, err := normalizeEoschoolActivityItem(rec.Items[i])
		if err != nil {
			return rec, err
		}
		rec.Items[i] = item
	}
	photos, err := normalizeEoschoolActivityPhotoRefs(append(append([]string{}, rec.Photos...), rec.PhotoPaths...), studentKey, dayID, sectionID)
	if err != nil {
		return rec, err
	}
	rec.Photos = photos
	rec.PhotoPaths = nil
	return rec, nil
}

func applyEoschoolActivityRecord(row *EoschoolCurriculumProgressDoc, key string, record EoschoolActivityRecord, score *int) {
	if score != nil {
		applyEoschoolActivityScore(row, key, *score)
	}
	if row.ActivityRecords == nil {
		row.ActivityRecords = map[string]EoschoolActivityRecord{}
	}
	row.ActivityRecords[key] = record
	if row.ActivityScoreNotes == nil {
		row.ActivityScoreNotes = map[string]string{}
	}
	if record.Summary == "" {
		delete(row.ActivityScoreNotes, key)
		return
	}
	row.ActivityScoreNotes[key] = record.Summary
}

func eoschoolActivityFactLabel(item EoschoolActivityItem) string {
	op := "×"
	if item.Kind == "div" {
		op = "÷"
	}
	return strconv.Itoa(item.A) + " " + op + " " + strconv.Itoa(item.B)
}

func eoschoolActivityFacts(records map[string]EoschoolActivityRecord) []EoschoolActivityFact {
	type acc struct {
		fact EoschoolActivityFact
		sum  int
	}
	by := map[string]*acc{}
	for _, rec := range records {
		for _, item := range rec.Items {
			if item.Kind != "mult" && item.Kind != "div" {
				continue
			}
			key := item.Kind + ":" + strconv.Itoa(item.A) + "x" + strconv.Itoa(item.B)
			slot := by[key]
			if slot == nil {
				slot = &acc{fact: EoschoolActivityFact{
					Key: key, Kind: item.Kind, A: item.A, B: item.B,
					Label: eoschoolActivityFactLabel(item),
				}}
				by[key] = slot
			}
			slot.fact.Attempts++
			hit := 0
			if item.Correct != nil && *item.Correct {
				hit = 1
			}
			slot.sum += hit
			if hit == 0 {
				slot.fact.Misses++
			}
		}
	}
	out := make([]EoschoolActivityFact, 0, len(by))
	for _, slot := range by {
		if slot.fact.Attempts > 0 {
			slot.fact.Avg = float64(slot.sum) / float64(slot.fact.Attempts)
		}
		out = append(out, slot.fact)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Misses != out[j].Misses {
			return out[i].Misses > out[j].Misses
		}
		if out[i].Avg != out[j].Avg {
			return out[i].Avg < out[j].Avg
		}
		return out[i].Label < out[j].Label
	})
	return out
}

func eoschoolActivityRecordsView(doc EoschoolCurriculumProgressDoc) (map[string]EoschoolActivityRecord, []EoschoolActivityFact) {
	records := map[string]EoschoolActivityRecord{}
	for key, rec := range doc.ActivityRecords {
		rec.Summary = clipEoschoolText(rec.Summary, eoschoolActivitySummaryMax)
		rec.Rewrite = clipEoschoolText(rec.Rewrite, eoschoolActivityRewriteMax)
		if rec.Summary == "" {
			continue
		}
		if rec.Items == nil {
			rec.Items = []EoschoolActivityItem{}
		}
		rec.PhotoPaths = eoschoolActivityPhotoPaths(doc.StudentKey, key, rec.Photos)
		records[key] = rec
	}
	return records, eoschoolActivityFacts(records)
}

func dropEoschoolActivityPhoto(row *EoschoolCurriculumProgressDoc, key, name string) bool {
	if !validEoschoolActivityPhotoName(name) {
		return false
	}
	slots := eoschoolActivityPhotoSlots(*row, key)
	found := false
	for i, item := range slots {
		if item != name {
			continue
		}
		slots[i] = ""
		found = true
		break
	}
	if !found {
		return false
	}
	for len(slots) > 0 && slots[len(slots)-1] == "" {
		slots = slots[:len(slots)-1]
	}
	if row.ActivityPhotoList == nil {
		row.ActivityPhotoList = map[string][]string{}
	}
	if row.ActivityPhotos == nil {
		row.ActivityPhotos = map[string]string{}
	}
	if activityPhotosFilled(slots) == 0 {
		delete(row.ActivityPhotoList, key)
		delete(row.ActivityPhotos, key)
		return true
	}
	row.ActivityPhotoList[key] = slots
	last := ""
	for _, item := range slots {
		if validEoschoolActivityPhotoName(item) {
			last = item
		}
	}
	row.ActivityPhotos[key] = last
	return true
}

// photoSlotValue reads the rectangle the child pressed. An empty value means
// the first free rectangle.
func photoSlotValue(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return -1
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 || n >= sheetPhotoMax {
		return -1
	}
	return n
}

func activityPhotosFilled(names []string) int {
	n := 0
	for _, name := range names {
		if validEoschoolActivityPhotoName(name) {
			n++
		}
	}
	return n
}

// eoschoolActivityPhotoSlots keeps each photo in the rectangle where it was
// placed. An empty string is a free rectangle between two photos.
func eoschoolActivityPhotoSlots(doc EoschoolCurriculumProgressDoc, key string) []string {
	raw := doc.ActivityPhotoList[key]
	if len(raw) == 0 {
		if name := doc.ActivityPhotos[key]; validEoschoolActivityPhotoName(name) {
			return []string{name}
		}
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, name := range raw {
		if name == "" || validEoschoolActivityPhotoName(name) {
			out = append(out, name)
		}
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	if len(out) > sheetPhotoMax {
		out = out[:sheetPhotoMax]
	}
	return out
}

func placeActivityPhoto(slots []string, slot int, name string) ([]string, error) {
	next := append([]string{}, slots...)
	if slot < 0 {
		slot = 0
		for slot < len(next) && validEoschoolActivityPhotoName(next[slot]) {
			slot++
		}
	}
	if slot < 0 || slot >= sheetPhotoMax || activityPhotosFilled(next) >= sheetPhotoMax {
		return nil, errEoschoolActivityPhotoLimit
	}
	for len(next) <= slot {
		next = append(next, "")
	}
	if validEoschoolActivityPhotoName(next[slot]) {
		return nil, errEoschoolActivityPhotoLimit
	}
	next[slot] = name
	return next, nil
}

func activityPhotoLimit(string) int {
	return sheetPhotoMax
}

func eoschoolActivityPhotoNames(doc EoschoolCurriculumProgressDoc, key string) []string {
	if names := doc.ActivityPhotoList[key]; len(names) > 0 {
		out := make([]string, 0, len(names))
		for _, name := range names {
			if validEoschoolActivityPhotoName(name) {
				out = append(out, name)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	if name := doc.ActivityPhotos[key]; validEoschoolActivityPhotoName(name) {
		return []string{name}
	}
	return nil
}

func sniffEvidenceFile(data []byte) (ext, mime string, ok bool) {
	if len(data) >= 12 && string(data[4:8]) == "ftyp" {
		return ".mp4", "video/mp4", true
	}
	if len(data) >= 4 && data[0] == 0x1a && data[1] == 0x45 && data[2] == 0xdf && data[3] == 0xa3 {
		return ".webm", "video/webm", true
	}
	if len(data) >= 7 && string(data[:7]) == "BLENDER" {
		return ".blend", "application/octet-stream", true
	}
	// Blender guarda el archivo comprimido. El texto BLENDER queda dentro del zstd.
	if len(data) >= 4 && data[0] == 0x28 && data[1] == 0xb5 && data[2] == 0x2f && data[3] == 0xfd {
		return ".blend", "application/octet-stream", true
	}
	return "", "", false
}

func evidenceContentType(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".blend":
		return "application/octet-stream"
	default:
		return "image/webp"
	}
}

func prepareClassEvidence(planDay int, section string, data []byte) ([]byte, string, error) {
	if planDay >= 51 && planDay <= 58 && section == "ia" {
		if ext, _, ok := sniffEvidenceFile(data); ok {
			if int64(len(data)) > eoschoolCurriculumStudentMaxPhoto {
				return nil, "", errAvatarTooLarge
			}
			return data, ext, nil
		}
	}
	out, err := prepareEoschoolActivityPhoto(data)
	if err != nil {
		return nil, "", err
	}
	return out, ".webp", nil
}

func prepareEoschoolActivityPhoto(data []byte) ([]byte, error) {
	if int64(len(data)) > eoschoolCurriculumStudentMaxPhoto {
		return nil, errAvatarTooLarge
	}
	kind, err := detectHomescoolProgressImage(data)
	if err != nil {
		return nil, err
	}
	out, err := homescoolProgressToWebp(data, kind.mime)
	if err != nil {
		return nil, errAvatarInvalid
	}
	return out, nil
}

func (a *App) postEoschoolCurriculumActivityPhotoHandler(w http.ResponseWriter, r *http.Request) {
	if !a.validOrigin(r) || !a.validCSRF(r) {
		a.writeSafeError(w, r, http.StatusForbidden, "csrf_invalid")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, eoschoolCurriculumStudentMaxPhoto+1<<20)
	if err := r.ParseMultipartForm(eoschoolCurriculumStudentMaxPhoto + 1<<20); err != nil {
		a.writeSafeError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(r.FormValue("studentKey"))
	dayID := strings.TrimSpace(r.FormValue("dayId"))
	sectionID := strings.TrimSpace(r.FormValue("sectionId"))
	if !validateEoschoolCurriculumSectionToggle(dayID, sectionID) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	if a.rejectCoordinatorWrite(w, r, user) {
		return
	}
	file, header, err := r.FormFile("photo")
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	defer file.Close()
	if header != nil && strings.Contains(header.Filename, "..") {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, eoschoolCurriculumStudentMaxPhoto+1))
	if err != nil || int64(len(data)) > eoschoolCurriculumStudentMaxPhoto {
		a.writeSafeError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large")
		return
	}
	planDay := planDayOf(dayID)
	if a.rejectHomeworkLegacyWrite(w, r, planDay) {
		return
	}
	prepared, ext, prepErr := prepareClassEvidence(planDay, sectionID, data)
	if prepErr != nil {
		status, code := mapEoschoolStudentPhotoErr(prepErr)
		a.writeSafeError(w, r, status, code)
		return
	}
	name := "p" + randomID(8) + ext
	key := eoschoolCurriculumSectionKey(dayID, sectionID)
	if _, err = a.eoschoolCurriculum.GetOrCreate(r.Context(), ownerID, studentKey); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	current, _, err := a.eoschoolCurriculum.Get(r.Context(), ownerID, studentKey)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if activityPhotosFilled(eoschoolActivityPhotoNames(current, key)) >= activityPhotoLimit(key) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	slot := photoSlotValue(r.FormValue("slot"))
	objectKey, err := a.putClassPhoto(r.Context(), ownerID, studentKey, dayID, sectionID, name, current, prepared)
	if err != nil {
		a.mustLogf(r, "eoschool.activity.photo.put_err", "err", "write_failed")
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	doc, err := a.eoschoolCurriculum.UpdateStudent(r.Context(), ownerID, studentKey, func(row *EoschoolCurriculumProgressDoc) error {
		if row.ActivityPhotos == nil {
			row.ActivityPhotos = map[string]string{}
		}
		if row.ActivityPhotoList == nil {
			row.ActivityPhotoList = map[string][]string{}
		}
		placed, placeErr := placeActivityPhoto(eoschoolActivityPhotoSlots(*row, key), slot, name)
		if placeErr != nil {
			return placeErr
		}
		row.ActivityPhotoList[key] = placed
		row.ActivityPhotos[key] = name
		rememberClassObject(row, name, objectKey)
		if key == day52IAKey && evidenceIsVideo(name) {
			approveDay52IAVideo(row)
		}
		return nil
	})
	if err == nil && key == day53IAKey && evidenceIsVideo(name) {
		if gradeErr := a.gradeDay53IA(r.Context(), ownerID, studentKey); gradeErr == nil {
			if doc.ActivityScores == nil {
				doc.ActivityScores = map[string]int{}
			}
			doc.ActivityScores[day53IAKey] = 100
			if doc.ActivityScoreNotes == nil {
				doc.ActivityScoreNotes = map[string]string{}
			}
			doc.ActivityScoreNotes[day53IAKey] = day53IASummary
			markEoschoolSectionDone(&doc, day53IAKey)
		}
	}
	if err == nil && key == day54IAKey && evidenceIsVideo(name) {
		if gradeErr := a.gradeDay54IA(r.Context(), ownerID, studentKey); gradeErr == nil {
			if doc.ActivityScores == nil {
				doc.ActivityScores = map[string]int{}
			}
			doc.ActivityScores[day54IAKey] = 100
			if doc.ActivityScoreNotes == nil {
				doc.ActivityScoreNotes = map[string]string{}
			}
			doc.ActivityScoreNotes[day54IAKey] = day54IASummary
			markEoschoolSectionDone(&doc, day54IAKey)
		}
	}
	if err != nil {
		_ = a.deleteClassPhoto(r.Context(), ownerID, studentKey, dayID, sectionID, name, objectKey)
		if errors.Is(err, errEoschoolActivityPhotoLimit) {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "eoschool_curriculum_activity_photo", "ok", user.ID)
	writeJSON(w, http.StatusOK, curriculumProgressJSON(doc))
}

type eoschoolCurriculumActivityPhotoDelete struct {
	StudentKey string `json:"studentKey"`
	DayID      string `json:"dayId"`
	SectionID  string `json:"sectionId"`
	Name       string `json:"name"`
}

func (a *App) deleteEoschoolCurriculumActivityPhotoHandler(w http.ResponseWriter, r *http.Request) {
	if !a.validOrigin(r) || !a.validCSRF(r) {
		a.writeSafeError(w, r, http.StatusForbidden, "csrf_invalid")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8192))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var body eoschoolCurriculumActivityPhotoDelete
	if err = json.Unmarshal(raw, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	dayID := strings.TrimSpace(body.DayID)
	sectionID := strings.TrimSpace(body.SectionID)
	name := strings.TrimSpace(body.Name)
	if !validateEoschoolCurriculumSectionToggle(dayID, sectionID) || !validEoschoolActivityPhotoName(name) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	if a.rejectCoordinatorWrite(w, r, user) {
		return
	}
	key := eoschoolCurriculumSectionKey(dayID, sectionID)
	var objectKey string
	doc, err := a.eoschoolCurriculum.UpdateStudent(r.Context(), ownerID, studentKey, func(row *EoschoolCurriculumProgressDoc) error {
		objectKey = classPhotoObjectKey(*row, name)
		if !dropEoschoolActivityPhoto(row, key, name) {
			return errEoschoolCurriculumStudentNotFound
		}
		if row.ActivityPhotoObjects != nil {
			delete(row.ActivityPhotoObjects, name)
		}
		return nil
	})
	if errors.Is(err, errEoschoolCurriculumStudentNotFound) {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if delErr := a.deleteClassPhoto(r.Context(), ownerID, studentKey, dayID, sectionID, name, objectKey); delErr != nil {
		a.mustLogf(r, "eoschool.activity.photo.delete_err", "err", "delete_failed")
	}
	a.auditEvent(r, "eoschool_curriculum_activity_photo_delete", "ok", user.ID)
	writeJSON(w, http.StatusOK, curriculumProgressJSON(doc))
}

func (a *App) getEoschoolCurriculumActivityPhotoHandler(w http.ResponseWriter, r *http.Request) {
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	dayID := strings.TrimSpace(r.URL.Query().Get("dayId"))
	sectionID := strings.TrimSpace(r.URL.Query().Get("sectionId"))
	if !validateEoschoolCurriculumSectionToggle(dayID, sectionID) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	doc, found, err := a.eoschoolCurriculum.Get(r.Context(), ownerID, studentKey)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	key := eoschoolCurriculumSectionKey(dayID, sectionID)
	names := eoschoolActivityPhotoNames(doc, key)
	if !found || len(names) == 0 {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		name = names[len(names)-1]
	}
	allowed := false
	for _, item := range names {
		if item == name {
			allowed = true
			break
		}
	}
	if !allowed || !validEoschoolActivityPhotoName(name) {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	body, err := a.readClassPhoto(r.Context(), ownerID, studentKey, dayID, sectionID, name, classPhotoObjectKey(doc, name))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			a.writeSafeError(w, r, http.StatusNotFound, "not_found")
			return
		}
		a.mustLogf(r, "eoschool.activity.photo.get_err", "err", "s3_get_failed")
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	w.Header().Set("Content-Type", evidenceContentType(name))
	w.Header().Set("Cache-Control", "private, no-store")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.webp"`, dayID, sectionID))
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(body))
}

type eoschoolCurriculumActivityScorePatch struct {
	StudentKey string `json:"studentKey"`
	DayID      string `json:"dayId"`
	SectionID  string `json:"sectionId"`
	Score      int    `json:"score"`
	Key        string `json:"key"`
}

func (a *App) patchEoschoolCurriculumActivityScoreHandler(w http.ResponseWriter, r *http.Request) {
	if !a.validOrigin(r) || !a.validCSRF(r) {
		a.writeSafeError(w, r, http.StatusForbidden, "csrf_invalid")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8192))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var body eoschoolCurriculumActivityScorePatch
	if err = json.Unmarshal(raw, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	dayID := strings.TrimSpace(body.DayID)
	sectionID := strings.TrimSpace(body.SectionID)
	if !validateEoschoolCurriculumSectionToggle(dayID, sectionID) || body.Score < 0 || body.Score > 100 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	if !eoschoolActivityScoreKeyOK(user, body.Key) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	if _, err = a.eoschoolCurriculum.GetOrCreate(r.Context(), ownerID, studentKey); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	key := eoschoolCurriculumSectionKey(dayID, sectionID)
	doc, err := a.eoschoolCurriculum.UpdateStudent(r.Context(), ownerID, studentKey, func(row *EoschoolCurriculumProgressDoc) error {
		applyEoschoolActivityScore(row, key, body.Score)
		return nil
	})
	if err != nil {
		if errors.Is(err, errEoschoolCurriculumStudentNotFound) {
			a.writeSafeError(w, r, http.StatusNotFound, "not_found")
			return
		}
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "eoschool_curriculum_activity_score", "ok", user.ID)
	writeJSON(w, http.StatusOK, curriculumProgressJSON(doc))
}

type eoschoolCurriculumActivityRecordPut struct {
	StudentKey string                 `json:"studentKey"`
	DayID      string                 `json:"dayId"`
	SectionID  string                 `json:"sectionId"`
	Key        string                 `json:"key"`
	Score      *int                   `json:"score"`
	Record     EoschoolActivityRecord `json:"record"`
}

func (a *App) putEoschoolCurriculumActivityRecordHandler(w http.ResponseWriter, r *http.Request) {
	if !a.validOrigin(r) || !a.validCSRF(r) {
		a.writeSafeError(w, r, http.StatusForbidden, "csrf_invalid")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, eoschoolActivityRecordMaxBody))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var body eoschoolCurriculumActivityRecordPut
	if err = json.Unmarshal(raw, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	dayID := strings.TrimSpace(body.DayID)
	sectionID := strings.TrimSpace(body.SectionID)
	if !validateEoschoolCurriculumSectionToggle(dayID, sectionID) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if body.Score != nil && (*body.Score < 0 || *body.Score > 100) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	record, normErr := normalizeEoschoolActivityRecord(body.Record, studentKey, dayID, sectionID)
	if normErr != nil {
		a.mustLogf(r, "eoschool.activity.record.invalid", "day", dayID, "section", sectionID)
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	if a.rejectHomeworkLegacyWrite(w, r, planDayOf(dayID)) {
		return
	}
	if !eoschoolActivityScoreKeyOK(user, body.Key) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	if _, err = a.eoschoolCurriculum.GetOrCreate(r.Context(), ownerID, studentKey); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	key := eoschoolCurriculumSectionKey(dayID, sectionID)
	doc, err := a.eoschoolCurriculum.UpdateStudent(r.Context(), ownerID, studentKey, func(row *EoschoolCurriculumProgressDoc) error {
		if refErr := ensureEoschoolActivityPhotoRefs(row, key, record.Photos); refErr != nil {
			return refErr
		}
		applyEoschoolActivityRecord(row, key, record, body.Score)
		return nil
	})
	if err != nil {
		if errors.Is(err, errEoschoolCurriculumStudentNotFound) {
			a.writeSafeError(w, r, http.StatusNotFound, "not_found")
			return
		}
		if errors.Is(err, errEoschoolActivityPhotoRef) {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "eoschool_curriculum_activity_record", "ok", user.ID)
	writeJSON(w, http.StatusOK, curriculumProgressJSON(doc))
}
