package main

import (
	"context"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	colEoschoolHomeworkInk = "eoschool_homework_ink"
	homeworkInkMaxBytes    = 8_000_000
)

// EoschoolHomeworkInk is the drawing SVG for one landscape sheet.
// The printed background is rendered on read and is not stored.
type EoschoolHomeworkInk struct {
	ID          string    `json:"id" bson:"id"`
	OwnerUserID string    `json:"ownerUserId" bson:"owner_user_id"`
	StudentKey  string    `json:"studentKey" bson:"student_key"`
	PlanDay     int       `json:"planDay" bson:"plan_day"`
	SectionID   string    `json:"sectionId" bson:"section_id"`
	SheetIndex  int       `json:"sheet" bson:"sheet_index"`
	SVG         string    `json:"svg" bson:"svg"`
	UpdatedAt   time.Time `json:"updatedAt" bson:"updated_at"`
}

type homeworkInkMark struct {
	PlanDay    int
	SectionID  string
	SheetIndex int
}

type EoschoolHomeworkInkStore interface {
	List(ctx context.Context, ownerUserID, studentKey string, planDay int, sectionID string) ([]EoschoolHomeworkInk, error)
	Saved(ctx context.Context, minDay int) ([]EoschoolHomeworkInk, error)
	Marks(ctx context.Context, ownerUserID, studentKey string) ([]homeworkInkMark, error)
	Upsert(ctx context.Context, ink EoschoolHomeworkInk) (EoschoolHomeworkInk, error)
	Clear(ctx context.Context, ownerUserID, studentKey string, planDay int, sectionID string) error
}

func newEoschoolHomeworkInkStore(store DataStore) EoschoolHomeworkInkStore {
	if s, ok := store.(*mongoStore); ok && s != nil && s.db != nil {
		return &mongoEoschoolHomeworkInkStore{col: s.db.Collection(colEoschoolHomeworkInk)}
	}
	return newMemoryEoschoolHomeworkInkStore()
}

func homeworkInkKey(owner, student string, planDay int, section string, sheet int) string {
	return strings.Join([]string{owner, student, itoa(planDay), section, itoa(sheet)}, "|")
}

func validHomeworkInkSVG(raw string) bool {
	svg := strings.TrimSpace(raw)
	if svg == "" || len(svg) > homeworkInkMaxBytes {
		return false
	}
	lower := strings.ToLower(svg)
	if !strings.HasPrefix(lower, "<svg") || !strings.Contains(lower, "</svg>") {
		return false
	}
	for _, bad := range []string{"<script", "javascript:", "onload=", "onerror=", "<foreignobject", "<iframe", "<image", "<use"} {
		if strings.Contains(lower, bad) {
			return false
		}
	}
	return true
}

type memoryEoschoolHomeworkInkStore struct {
	mu   sync.Mutex
	rows map[string]EoschoolHomeworkInk
}

func newMemoryEoschoolHomeworkInkStore() *memoryEoschoolHomeworkInkStore {
	return &memoryEoschoolHomeworkInkStore{rows: map[string]EoschoolHomeworkInk{}}
}

func (s *memoryEoschoolHomeworkInkStore) List(_ context.Context, ownerUserID, studentKey string, planDay int, sectionID string) ([]EoschoolHomeworkInk, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]EoschoolHomeworkInk, 0)
	for _, row := range s.rows {
		if row.OwnerUserID == ownerUserID && row.StudentKey == studentKey && row.PlanDay == planDay && row.SectionID == sectionID {
			out = append(out, row)
		}
	}
	sortHomeworkInk(out)
	return out, nil
}

func (s *memoryEoschoolHomeworkInkStore) Saved(_ context.Context, minDay int) ([]EoschoolHomeworkInk, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]EoschoolHomeworkInk, 0)
	for _, row := range s.rows {
		if row.PlanDay >= minDay {
			out = append(out, row)
		}
	}
	return out, nil
}

func (s *memoryEoschoolHomeworkInkStore) Marks(_ context.Context, ownerUserID, studentKey string) ([]homeworkInkMark, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]homeworkInkMark, 0)
	for _, row := range s.rows {
		if row.OwnerUserID != ownerUserID || row.StudentKey != studentKey || !strings.Contains(row.SVG, "<path") {
			continue
		}
		out = append(out, homeworkInkMark{PlanDay: row.PlanDay, SectionID: row.SectionID, SheetIndex: row.SheetIndex})
	}
	return out, nil
}

func homeworkInkHasPaths(svg string) bool {
	return strings.Contains(strings.ToLower(svg), "<path")
}

func homeworkInkPathCount(svg string) int {
	return strings.Count(strings.ToLower(svg), "<path")
}

func (s *memoryEoschoolHomeworkInkStore) Upsert(_ context.Context, ink EoschoolHomeworkInk) (EoschoolHomeworkInk, error) {
	ink.StudentKey = normalizeEoschoolCurriculumStudentKey(ink.StudentKey)
	if homeworkInkHasPaths(ink.SVG) {
		ink.SVG = compactInkSVG(ink.SVG)
	}
	ink.UpdatedAt = time.Now().UTC()
	key := homeworkInkKey(ink.OwnerUserID, ink.StudentKey, ink.PlanDay, ink.SectionID, ink.SheetIndex)
	s.mu.Lock()
	defer s.mu.Unlock()
	if prev, ok := s.rows[key]; ok {
		if prev.ID != "" {
			ink.ID = prev.ID
		}
		// An empty sheet must not erase a drawing that already has strokes.
		if homeworkInkHasPaths(prev.SVG) && !homeworkInkHasPaths(ink.SVG) {
			return prev, nil
		}
	}
	if ink.ID == "" {
		ink.ID = randomID(16)
	}
	s.rows[key] = ink
	return ink, nil
}

func (s *memoryEoschoolHomeworkInkStore) Clear(_ context.Context, ownerUserID, studentKey string, planDay int, sectionID string) error {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, row := range s.rows {
		if row.OwnerUserID == ownerUserID && row.StudentKey == studentKey && row.PlanDay == planDay && row.SectionID == sectionID {
			delete(s.rows, key)
		}
	}
	return nil
}

func sortHomeworkInk(rows []EoschoolHomeworkInk) {
	for i := 1; i < len(rows); i++ {
		j := i
		for j > 0 && rows[j].SheetIndex < rows[j-1].SheetIndex {
			rows[j], rows[j-1] = rows[j-1], rows[j]
			j--
		}
	}
}

type mongoEoschoolHomeworkInkStore struct {
	col *mongo.Collection
}

func (s *mongoEoschoolHomeworkInkStore) List(ctx context.Context, ownerUserID, studentKey string, planDay int, sectionID string) ([]EoschoolHomeworkInk, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	cur, err := s.col.Find(ctx, bson.M{
		"owner_user_id": ownerUserID,
		"student_key":   studentKey,
		"plan_day":      planDay,
		"section_id":    sectionID,
	}, options.Find().SetSort(bson.D{{Key: "sheet_index", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []EoschoolHomeworkInk
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []EoschoolHomeworkInk{}
	}
	return out, nil
}

func (s *mongoEoschoolHomeworkInkStore) Saved(ctx context.Context, minDay int) ([]EoschoolHomeworkInk, error) {
	cur, err := s.col.Find(ctx, bson.M{"plan_day": bson.M{"$gte": minDay}})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []EoschoolHomeworkInk
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []EoschoolHomeworkInk{}
	}
	return out, nil
}

func (s *mongoEoschoolHomeworkInkStore) Marks(ctx context.Context, ownerUserID, studentKey string) ([]homeworkInkMark, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	// The drawing stays in the database. The week list only needs which sheets have a stroke.
	pipeline := mongo.Pipeline{
		bson.D{{Key: "$match", Value: bson.M{
			"owner_user_id": ownerUserID,
			"student_key":   studentKey,
		}}},
		bson.D{{Key: "$project", Value: bson.M{
			"plan_day":    1,
			"section_id":  1,
			"sheet_index": 1,
			"inked": bson.M{"$gte": bson.A{
				bson.M{"$indexOfCP": bson.A{bson.M{"$ifNull": bson.A{"$svg", ""}}, "<path"}},
				0,
			}},
		}}},
		bson.D{{Key: "$match", Value: bson.M{"inked": true}}},
	}
	cur, err := s.col.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var rows []struct {
		PlanDay    int    `bson:"plan_day"`
		SectionID  string `bson:"section_id"`
		SheetIndex int    `bson:"sheet_index"`
	}
	if err := cur.All(ctx, &rows); err != nil {
		return nil, err
	}
	out := make([]homeworkInkMark, 0, len(rows))
	for _, row := range rows {
		out = append(out, homeworkInkMark{PlanDay: row.PlanDay, SectionID: row.SectionID, SheetIndex: row.SheetIndex})
	}
	return out, nil
}

func (s *mongoEoschoolHomeworkInkStore) Upsert(ctx context.Context, ink EoschoolHomeworkInk) (EoschoolHomeworkInk, error) {
	ink.StudentKey = normalizeEoschoolCurriculumStudentKey(ink.StudentKey)
	if homeworkInkHasPaths(ink.SVG) {
		ink.SVG = compactInkSVG(ink.SVG)
	}
	ink.UpdatedAt = time.Now().UTC()
	if ink.ID == "" {
		ink.ID = randomID(16)
	}
	filter := bson.M{
		"owner_user_id": ink.OwnerUserID,
		"student_key":   ink.StudentKey,
		"plan_day":      ink.PlanDay,
		"section_id":    ink.SectionID,
		"sheet_index":   ink.SheetIndex,
	}
	var prev EoschoolHomeworkInk
	err := s.col.FindOne(ctx, filter).Decode(&prev)
	if err == nil {
		if prev.ID != "" {
			ink.ID = prev.ID
		}
		// An empty sheet must not erase a drawing that already has strokes.
		if homeworkInkHasPaths(prev.SVG) && !homeworkInkHasPaths(ink.SVG) {
			return prev, nil
		}
	} else if err != mongo.ErrNoDocuments {
		return ink, err
	}
	_, err = s.col.ReplaceOne(ctx, filter, ink, options.Replace().SetUpsert(true))
	return ink, err
}

func (s *mongoEoschoolHomeworkInkStore) Clear(ctx context.Context, ownerUserID, studentKey string, planDay int, sectionID string) error {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	_, err := s.col.DeleteMany(ctx, bson.M{
		"owner_user_id": ownerUserID,
		"student_key":   studentKey,
		"plan_day":      planDay,
		"section_id":    sectionID,
	})
	return err
}

const colEoschoolHomeworkLock = "eoschool_homework_lock"

// EoschoolHomeworkLock marks one subject on one day as corrected.
type EoschoolHomeworkLock struct {
	OwnerUserID string `bson:"owner_user_id"`
	StudentKey  string `bson:"student_key"`
	PlanDay     int    `bson:"plan_day"`
	SectionID   string `bson:"section_id"`
	Locked      bool   `bson:"locked"`
}

type EoschoolHomeworkLockStore interface {
	Locked(ctx context.Context, ownerUserID, studentKey string, planDay int, sectionID string) (bool, error)
	Set(ctx context.Context, ownerUserID, studentKey string, planDay int, sectionID string, locked bool) error
}

func newEoschoolHomeworkLockStore(store DataStore) EoschoolHomeworkLockStore {
	if s, ok := store.(*mongoStore); ok && s != nil && s.db != nil {
		return &mongoEoschoolHomeworkLockStore{col: s.db.Collection(colEoschoolHomeworkLock)}
	}
	return newMemoryEoschoolHomeworkLockStore()
}

func homeworkLockKey(owner, student string, planDay int, section string) string {
	return strings.Join([]string{owner, student, itoa(planDay), section}, "|")
}

type memoryEoschoolHomeworkLockStore struct {
	mu   sync.Mutex
	rows map[string]bool
}

func newMemoryEoschoolHomeworkLockStore() *memoryEoschoolHomeworkLockStore {
	return &memoryEoschoolHomeworkLockStore{rows: map[string]bool{}}
}

func (s *memoryEoschoolHomeworkLockStore) Locked(_ context.Context, ownerUserID, studentKey string, planDay int, sectionID string) (bool, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rows[homeworkLockKey(ownerUserID, studentKey, planDay, sectionID)], nil
}

func (s *memoryEoschoolHomeworkLockStore) Set(_ context.Context, ownerUserID, studentKey string, planDay int, sectionID string, locked bool) error {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows[homeworkLockKey(ownerUserID, studentKey, planDay, sectionID)] = locked
	return nil
}

type mongoEoschoolHomeworkLockStore struct {
	col *mongo.Collection
}

func (s *mongoEoschoolHomeworkLockStore) Locked(ctx context.Context, ownerUserID, studentKey string, planDay int, sectionID string) (bool, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	var row EoschoolHomeworkLock
	err := s.col.FindOne(ctx, bson.M{
		"owner_user_id": ownerUserID,
		"student_key":   studentKey,
		"plan_day":      planDay,
		"section_id":    sectionID,
	}).Decode(&row)
	if err == mongo.ErrNoDocuments {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return row.Locked, nil
}

func (s *mongoEoschoolHomeworkLockStore) Set(ctx context.Context, ownerUserID, studentKey string, planDay int, sectionID string, locked bool) error {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	_, err := s.col.ReplaceOne(ctx, bson.M{
		"owner_user_id": ownerUserID,
		"student_key":   studentKey,
		"plan_day":      planDay,
		"section_id":    sectionID,
	}, EoschoolHomeworkLock{
		OwnerUserID: ownerUserID,
		StudentKey:  studentKey,
		PlanDay:     planDay,
		SectionID:   sectionID,
		Locked:      locked,
	}, options.Replace().SetUpsert(true))
	return err
}
