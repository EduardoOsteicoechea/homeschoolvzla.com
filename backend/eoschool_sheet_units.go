package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const colEoschoolSheetUnits = "eoschool_sheet_units"

type sheetUnitRow struct {
	PlanDay   int       `bson:"plan_day" json:"planDay"`
	SectionID string    `bson:"section_id" json:"section"`
	UnitID    string    `bson:"unit_id" json:"id"`
	Sheet     int       `bson:"sheet" json:"sheet"`
	SVG       string    `bson:"svg" json:"svg"`
	Rev       int       `bson:"rev" json:"rev"`
	UpdatedAt time.Time `bson:"updated_at" json:"-"`
}

type sheetUnitStore interface {
	List(ctx context.Context, planDay int, section string) ([]sheetUnitRow, error)
	Get(ctx context.Context, planDay int, section, id string) (sheetUnitRow, bool, error)
	Save(ctx context.Context, row sheetUnitRow) error
}

type memorySheetUnits struct {
	mu   sync.Mutex
	rows map[string]sheetUnitRow
}

func newMemorySheetUnits() *memorySheetUnits {
	return &memorySheetUnits{rows: map[string]sheetUnitRow{}}
}

func sheetUnitKey(day int, section, id string) string {
	return strconv.Itoa(day) + "|" + section + "|" + id
}

func (s *memorySheetUnits) List(_ context.Context, planDay int, section string) ([]sheetUnitRow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []sheetUnitRow{}
	for _, row := range s.rows {
		if row.PlanDay == planDay && row.SectionID == section {
			out = append(out, row)
		}
	}
	return out, nil
}

func (s *memorySheetUnits) Get(_ context.Context, planDay int, section, id string) (sheetUnitRow, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.rows[sheetUnitKey(planDay, section, id)]
	return row, ok, nil
}

func (s *memorySheetUnits) Save(_ context.Context, row sheetUnitRow) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows[sheetUnitKey(row.PlanDay, row.SectionID, row.UnitID)] = row
	return nil
}

type mongoSheetUnits struct{ col *mongo.Collection }

func (s *mongoSheetUnits) List(ctx context.Context, planDay int, section string) ([]sheetUnitRow, error) {
	cur, err := s.col.Find(ctx, bson.M{"plan_day": planDay, "section_id": section})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := []sheetUnitRow{}
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *mongoSheetUnits) Get(ctx context.Context, planDay int, section, id string) (sheetUnitRow, bool, error) {
	var row sheetUnitRow
	err := s.col.FindOne(ctx, bson.M{"plan_day": planDay, "section_id": section, "unit_id": id}).Decode(&row)
	if err == mongo.ErrNoDocuments {
		return row, false, nil
	}
	if err != nil {
		return row, false, err
	}
	return row, true, nil
}

func (s *mongoSheetUnits) Save(ctx context.Context, row sheetUnitRow) error {
	_, err := s.col.ReplaceOne(ctx,
		bson.M{"plan_day": row.PlanDay, "section_id": row.SectionID, "unit_id": row.UnitID},
		row,
		options.Replace().SetUpsert(true),
	)
	return err
}

func newSheetUnitStore(store DataStore) sheetUnitStore {
	if s, ok := store.(*mongoStore); ok && s != nil && s.db != nil {
		return &mongoSheetUnits{col: s.db.Collection(colEoschoolSheetUnits)}
	}
	return newMemorySheetUnits()
}

type unitJob struct {
	PlanDay int
	Section string
	ID      string
	SVG     string
}

type unitNote struct {
	Day     int    `json:"day"`
	Section string `json:"section"`
	Sheet   int    `json:"sheet"`
	UnitID  string `json:"unitId"`
	Rev     int    `json:"rev"`
	Kind    string `json:"kind,omitempty"`
	Student string `json:"student,omitempty"`
	Svg     string `json:"svg,omitempty"`
}

type unitHub struct {
	mu   sync.Mutex
	subs map[chan unitNote]struct{}
}

func newUnitHub() *unitHub {
	return &unitHub{subs: map[chan unitNote]struct{}{}}
}

func (h *unitHub) listen() chan unitNote {
	ch := make(chan unitNote, 32)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

func (h *unitHub) drop(ch chan unitNote) {
	h.mu.Lock()
	delete(h.subs, ch)
	h.mu.Unlock()
}

func (h *unitHub) publish(note unitNote) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- note:
		default:
		}
	}
}

var unitIDPattern = regexp.MustCompile(`^d49-[a-z]+-s(\d+)-(code|heading|paragraph|question|answer)-\d+$`)
var unitDecimal = regexp.MustCompile(`-?\d+\.\d+`)

func sheetOfUnit(id string) int {
	match := unitIDPattern.FindStringSubmatch(id)
	if match == nil {
		return 0
	}
	n, _ := strconv.Atoi(match[1])
	return n
}

func snapUnitSVG(raw string) (string, bool) {
	svg := strings.TrimSpace(raw)
	if !validHomeworkInkSVG(svg) || len(svg) > 200_000 {
		return "", false
	}
	if !strings.Contains(svg, "viewBox") {
		return "", false
	}
	snapped := unitDecimal.ReplaceAllStringFunc(svg, func(s string) string {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return s
		}
		return fmt.Sprintf("%.2f", math.Round(v/0.05)*0.05)
	})
	return snapped, true
}

func (a *App) applyStoredUnits(ctx context.Context, planDay int, section string, pages []pdf.HomeworkPage) []pdf.HomeworkPage {
	if a.sheetUnits == nil || planDay != 49 || len(pages) == 0 {
		return pages
	}
	rows, err := a.sheetUnits.List(ctx, planDay, section)
	if err != nil || len(rows) == 0 {
		return pages
	}
	for _, row := range rows {
		if row.SVG == "" || row.Rev < 1 {
			continue
		}
		pages, _ = pdf.ReplaceSheetUnit(pages, row.UnitID, row.SVG, row.Rev)
	}
	return pages
}

func (a *App) runSheetUnit(job unitJob) {
	svg, ok := snapUnitSVG(job.SVG)
	if !ok || a.sheetUnits == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	prev, found, err := a.sheetUnits.Get(ctx, job.PlanDay, job.Section, job.ID)
	if err != nil {
		return
	}
	rev := 1
	if found {
		rev = prev.Rev + 1
	}
	row := sheetUnitRow{
		PlanDay:   job.PlanDay,
		SectionID: job.Section,
		UnitID:    job.ID,
		Sheet:     sheetOfUnit(job.ID),
		SVG:       svg,
		Rev:       rev,
		UpdatedAt: time.Now().UTC(),
	}
	if err := a.sheetUnits.Save(ctx, row); err != nil {
		return
	}
	if a.unitHub != nil {
		a.unitHub.publish(unitNote{
			Day:     row.PlanDay,
			Section: row.SectionID,
			Sheet:   row.Sheet,
			UnitID:  row.UnitID,
			Rev:     row.Rev,
		})
	}
}

func (a *App) putSheetUnitHandler(w http.ResponseWriter, r *http.Request) {
	if !a.validOrigin(r) || !a.validCSRF(r) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	user, ok := a.userFromRequest(r)
	if !ok {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return
	}
	if a.rejectUnlessAdmin(w, r, user) {
		return
	}
	var body struct {
		PlanDay int    `json:"planDay"`
		Section string `json:"section"`
		ID      string `json:"id"`
		SVG     string `json:"svg"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 250_000)).Decode(&body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	body.Section = strings.TrimSpace(body.Section)
	body.ID = strings.TrimSpace(body.ID)
	if body.PlanDay != 49 || !eoschoolCurriculumSectionIDs[body.Section] || sheetOfUnit(body.ID) < 1 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if a.rejectHomeworkLegacyWrite(w, r, body.PlanDay) {
		return
	}
	if _, ok := snapUnitSVG(body.SVG); !ok {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	select {
	case a.unitQueue <- unitJob{PlanDay: body.PlanDay, Section: body.Section, ID: body.ID, SVG: body.SVG}:
	default:
		a.writeSafeError(w, r, http.StatusServiceUnavailable, "rate_limited")
		return
	}
	a.auditEvent(r, "curriculum_sheet_unit", "queued", user.ID)
	writeJSON(w, http.StatusAccepted, map[string]any{"id": body.ID, "queued": true})
}

func (a *App) getSheetUnitHandler(w http.ResponseWriter, r *http.Request) {
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	if _, _, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey); !ok {
		return
	}
	planDay, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("planDay")))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if err != nil || planDay != 49 || !eoschoolCurriculumSectionIDs[section] || sheetOfUnit(id) < 1 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if a.sheetUnits == nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	row, found, err := a.sheetUnits.Get(r.Context(), planDay, section, id)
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
		"id": row.UnitID, "sheet": row.Sheet, "rev": row.Rev, "svg": row.SVG,
	})
}

func (a *App) getSheetUnitRevsHandler(w http.ResponseWriter, r *http.Request) {
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	if _, _, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey); !ok {
		return
	}
	planDay, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("planDay")))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	if err != nil || planDay != 49 || !eoschoolCurriculumSectionIDs[section] || a.sheetUnits == nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	rows, err := a.sheetUnits.List(r.Context(), planDay, section)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	revs := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		revs = append(revs, map[string]any{"id": row.UnitID, "sheet": row.Sheet, "rev": row.Rev})
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, map[string]any{"units": revs})
}

func (a *App) sheetUnitEventsHandler(w http.ResponseWriter, r *http.Request) {
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	if _, _, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey); !ok {
		return
	}
	planDay, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("planDay")))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	if err != nil || planDay < 1 || planDay > 200 || !eoschoolCurriculumSectionIDs[section] || a.unitHub == nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-store, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	ch := a.unitHub.listen()
	defer a.unitHub.drop(ch)
	if _, err := fmt.Fprintf(w, ": ok %s\n\n", strings.Repeat(" ", 8192)); err != nil {
		return
	}
	flusher.Flush()
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			if _, err := fmt.Fprintf(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case note := <-ch:
			if note.Day != planDay || note.Section != section {
				continue
			}
			if note.Student != "" && note.Student != studentKey {
				continue
			}
			raw, err := json.Marshal(note)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", raw); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (a *App) userFromRequest(r *http.Request) (*User, bool) {
	doc, ok := a.currentUser(r)
	if !ok {
		return nil, false
	}
	return userFromDoc(doc), true
}
