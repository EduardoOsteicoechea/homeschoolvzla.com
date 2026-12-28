package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	colEoschoolAnswers = "eoschool_answer_svgs"
	answerSVGMaxBytes  = 1_500_000
)

var answerRegionID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,79}$`)

type answerRow struct {
	OwnerUserID string    `bson:"owner_user_id"`
	StudentKey  string    `bson:"student_key"`
	PlanDay     int       `bson:"plan_day"`
	SectionID   string    `bson:"section_id"`
	Sheet       int       `bson:"sheet"`
	RegionID    string    `bson:"region_id"`
	SVG         string    `bson:"svg"`
	Rev         int       `bson:"rev"`
	UpdatedAt   time.Time `bson:"updated_at"`
}

type answerStore interface {
	Get(ctx context.Context, owner, student string, planDay int, section, id string) (answerRow, bool, error)
	Save(ctx context.Context, row answerRow) error
}

type memoryAnswers struct {
	mu   sync.Mutex
	rows map[string]answerRow
}

func newMemoryAnswers() *memoryAnswers {
	return &memoryAnswers{rows: map[string]answerRow{}}
}

func answerKey(owner, student string, day int, section, id string) string {
	return strings.Join([]string{owner, student, strconv.Itoa(day), section, id}, "|")
}

func (s *memoryAnswers) Get(_ context.Context, owner, student string, planDay int, section, id string) (answerRow, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.rows[answerKey(owner, student, planDay, section, id)]
	return row, ok, nil
}

func (s *memoryAnswers) Save(_ context.Context, row answerRow) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows[answerKey(row.OwnerUserID, row.StudentKey, row.PlanDay, row.SectionID, row.RegionID)] = row
	return nil
}

type mongoAnswers struct{ col *mongo.Collection }

func (s *mongoAnswers) Get(ctx context.Context, owner, student string, planDay int, section, id string) (answerRow, bool, error) {
	var row answerRow
	err := s.col.FindOne(ctx, bson.M{
		"owner_user_id": owner,
		"student_key":   student,
		"plan_day":      planDay,
		"section_id":    section,
		"region_id":     id,
	}).Decode(&row)
	if err == mongo.ErrNoDocuments {
		return row, false, nil
	}
	if err != nil {
		return row, false, err
	}
	return row, true, nil
}

func (s *mongoAnswers) Save(ctx context.Context, row answerRow) error {
	_, err := s.col.ReplaceOne(ctx, bson.M{
		"owner_user_id": row.OwnerUserID,
		"student_key":   row.StudentKey,
		"plan_day":      row.PlanDay,
		"section_id":    row.SectionID,
		"region_id":     row.RegionID,
	}, row, options.Replace().SetUpsert(true))
	return err
}

func newAnswerStore(store DataStore) answerStore {
	if s, ok := store.(*mongoStore); ok && s != nil && s.db != nil {
		return &mongoAnswers{col: s.db.Collection(colEoschoolAnswers)}
	}
	return newMemoryAnswers()
}

var inkPathTag = regexp.MustCompile(`(?i)<path\b[^>]*/?>`)

// unionSheet keeps the client sheet and appends every server path it does not already carry, so a late or queued upload never deletes strokes that reached the server from another device.
func unionSheet(current, answer string) string {
	body := strings.TrimSpace(answer)
	closeAt := strings.LastIndex(strings.ToLower(body), "</svg>")
	if closeAt < 0 {
		return body
	}
	ids := map[string]bool{}
	tags := map[string]bool{}
	for cursor := 0; ; {
		start, end := findNextPathTag(body, cursor)
		if start < 0 {
			break
		}
		if id := scanPathAttrs(body, start+5, end).strokeID; id != "" {
			ids[id] = true
		} else {
			tags[body[start:end+1]] = true
		}
		cursor = end + 1
	}
	var extra strings.Builder
	for cursor := 0; ; {
		start, end := findNextPathTag(current, cursor)
		if start < 0 {
			break
		}
		tag := current[start : end+1]
		id := scanPathAttrs(current, start+5, end).strokeID
		if (id != "" && !ids[id]) || (id == "" && !tags[tag]) {
			extra.WriteString(tag)
		}
		cursor = end + 1
	}
	if extra.Len() == 0 {
		return body
	}
	return body[:closeAt] + extra.String() + body[closeAt:]
}

func mergeAnswerIntoSheet(current, regionID, answer string, union bool) string {
	if regionID == "hoja" {
		if union {
			return unionSheet(current, answer)
		}
		return strings.TrimSpace(answer)
	}
	body := strings.TrimSpace(current)
	if !strings.HasPrefix(strings.ToLower(body), "<svg") {
		body = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 279.4 215.9"></svg>`
	}
	mark := `data-region="` + regionID + `"`
	kept := inkPathTag.ReplaceAllStringFunc(body, func(path string) string {
		if strings.Contains(path, mark) {
			return ""
		}
		return path
	})
	extra := strings.Join(inkPathTag.FindAllString(answer, -1), "")
	if extra == "" {
		return kept
	}
	closeAt := strings.LastIndex(strings.ToLower(kept), "</svg>")
	if closeAt < 0 {
		return kept
	}
	return kept[:closeAt] + extra + kept[closeAt:]
}

func (a *App) mergeAnswerInk(ctx context.Context, owner, student string, planDay int, section string, sheet int, regionID, answer string, union bool) string {
	if a.homeworkInk == nil || !validHomeworkInkSVG(answer) {
		return ""
	}
	rows, err := a.homeworkInk.List(ctx, owner, student, planDay, section)
	if err != nil {
		return ""
	}
	current := ""
	for _, row := range rows {
		if row.SheetIndex == sheet {
			current = row.SVG
			break
		}
	}
	merged := mergeAnswerIntoSheet(current, regionID, answer, union)
	if !validHomeworkInkSVG(merged) {
		return ""
	}
	if _, err := a.homeworkInk.Upsert(ctx, EoschoolHomeworkInk{
		OwnerUserID: owner,
		StudentKey:  student,
		PlanDay:     planDay,
		SectionID:   section,
		SheetIndex:  sheet,
		SVG:         merged,
	}); err != nil {
		return ""
	}
	return merged
}

func validAnswerSVG(raw string) bool {
	svg := strings.TrimSpace(raw)
	if svg == "" || len(svg) > answerSVGMaxBytes {
		return false
	}
	return validHomeworkInkSVG(svg)
}

func (a *App) putAnswerHandler(w http.ResponseWriter, r *http.Request) {
	if !a.validOrigin(r) || !a.validCSRF(r) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, answerSVGMaxBytes*2))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var body struct {
		StudentKey string `json:"studentKey"`
		PlanDay    int    `json:"planDay"`
		Section    string `json:"section"`
		Sheet      int    `json:"sheet"`
		ID         string `json:"id"`
		SVG        string `json:"svg"`
		Merge      bool   `json:"merge"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	section := strings.TrimSpace(body.Section)
	id := strings.TrimSpace(body.ID)
	if body.PlanDay < 1 || body.PlanDay > 200 || !eoschoolCurriculumSectionIDs[section] || body.Sheet < 1 || !answerRegionID.MatchString(id) || !validAnswerSVG(body.SVG) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if body.Sheet > homeworkSheetCount(body.PlanDay, section) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	if a.rejectCoordinatorWrite(w, r, user) {
		return
	}
	if a.rejectHomeworkLegacyWrite(w, r, body.PlanDay) {
		return
	}
	kind := homeworkSheetKind(body.PlanDay, section, body.Sheet)
	if user.Role == roleStudent && kind != "actividad" && kind != "evidencia" && kind != "clase" {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	message, blocked, blockErr := a.homeworkInkBlocked(r, ownerID, studentKey, body.PlanDay, section)
	if blockErr != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if blocked {
		writeErr(w, r, http.StatusConflict, "conflict", message)
		return
	}
	if a.answerInk == nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	prev, found, err := a.answerInk.Get(r.Context(), ownerID, studentKey, body.PlanDay, section, id)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	rev := 1
	if found {
		rev = prev.Rev + 1
	}
	row := answerRow{
		OwnerUserID: ownerID,
		StudentKey:  studentKey,
		PlanDay:     body.PlanDay,
		SectionID:   section,
		Sheet:       body.Sheet,
		RegionID:    id,
		SVG:         strings.TrimSpace(body.SVG),
		Rev:         rev,
		UpdatedAt:   time.Now().UTC(),
	}
	merged := a.mergeAnswerInk(r.Context(), ownerID, studentKey, body.PlanDay, section, body.Sheet, id, row.SVG, body.Merge)
	if id == "hoja" && body.Merge && merged != "" && len(merged) <= answerSVGMaxBytes {
		row.SVG = merged
	}
	if err := a.answerInk.Save(r.Context(), row); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if a.unitHub != nil {
		a.unitHub.publish(unitNote{
			Day:     row.PlanDay,
			Section: row.SectionID,
			Sheet:   row.Sheet,
			UnitID:  row.RegionID,
			Rev:     row.Rev,
			Kind:    "answer",
			Student: row.StudentKey,
		})
	}
	a.auditEvent(r, "curriculum_homework_answer", "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"id": row.RegionID, "sheet": row.Sheet, "rev": row.Rev,
	})
}

func (a *App) getAnswerHandler(w http.ResponseWriter, r *http.Request) {
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	planDay, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("planDay")))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err != nil || planDay < 1 || planDay > 200 || !eoschoolCurriculumSectionIDs[section] || !answerRegionID.MatchString(id) || a.answerInk == nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	row, found, err := a.answerInk.Get(r.Context(), ownerID, studentKey, planDay, section, id)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"id": row.RegionID, "sheet": row.Sheet, "rev": row.Rev, "svg": row.SVG,
	})
}
