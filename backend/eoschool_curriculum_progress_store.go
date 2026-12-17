package main

import (
	"context"
	"errors"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var errEoschoolCurriculumStudentExists = errors.New("student_exists")
var errEoschoolCurriculumStudentNotFound = errors.New("student_not_found")
var errActivityScoresDropped = errors.New("activity_scores")

type EoschoolCurriculumProgressStore interface {
	GetOrCreate(ctx context.Context, ownerUserID, studentKey string) (EoschoolCurriculumProgressDoc, error)
	Get(ctx context.Context, ownerUserID, studentKey string) (EoschoolCurriculumProgressDoc, bool, error)
	OwnerByStudentKey(ctx context.Context, studentKey string) (string, bool, error)
	// StudentHead is the name and grade only. It does not load drawings.
	StudentHead(ctx context.Context, ownerUserID, studentKey string) (EoschoolCurriculumStudent, bool, error)
	// GetWithoutInks is the same record without the drawing SVG stored on each attempt.
	GetWithoutInks(ctx context.Context, ownerUserID, studentKey string) (EoschoolCurriculumProgressDoc, bool, error)
	ListStudents(ctx context.Context, ownerUserID string) ([]EoschoolCurriculumStudent, error)
	CreateStudent(ctx context.Context, doc EoschoolCurriculumProgressDoc) (EoschoolCurriculumProgressDoc, error)
	UpdateStudent(ctx context.Context, ownerUserID, studentKey string, mutate func(*EoschoolCurriculumProgressDoc) error) (EoschoolCurriculumProgressDoc, error)
	// BumpHomeworkElapsed raises one subject's seconds. It does not rewrite the rest of the student.
	BumpHomeworkElapsed(ctx context.Context, ownerUserID, studentKey, sectionKey string, seconds int) (int, error)
	// SaveStudentProfile writes the name and grade without loading the drawings.
	SaveStudentProfile(ctx context.Context, ownerUserID, studentKey, first, last, grade string) (EoschoolCurriculumProgressDoc, error)
	// SaveHomeworkReview writes one graded attempt without loading or rewriting
	// the ink stored on older attempts. A full document replace exceeds the gateway.
	SaveHomeworkReview(ctx context.Context, ownerUserID, studentKey, sectionKey string, attempt EoschoolHomeworkAttempt, record EoschoolActivityRecord, score int) (int, error)
	// MergeGradedAttempt writes one score, one attempt, or both. Other score keys stay.
	// An attempt with no ink leaves the ink already stored on that attempt.
	MergeGradedAttempt(ctx context.Context, ownerUserID, studentKey, sectionKey string, attempt EoschoolHomeworkAttempt, record EoschoolActivityRecord, score int, writeScore, writeRecord, markDone bool) error
	// AttemptInks is the drawing stored on one attempt. It does not load the other days.
	AttemptInks(ctx context.Context, ownerUserID, studentKey, sectionKey string, n int) ([]EoschoolHomeworkInkSnap, error)
	// ActivityPhotoHead reads the grade, the open attempt and the evidence names
	// of one subject. It does not load the drawings.
	ActivityPhotoHead(ctx context.Context, ownerUserID, studentKey, sectionKey string) (EoschoolCurriculumProgressDoc, []string, bool, error)
	// AppendActivityPhoto records one evidence image without rewriting the progress document.
	// slot is the rectangle, or -1 for the first free one.
	AppendActivityPhoto(ctx context.Context, ownerUserID, studentKey, sectionKey, name, objectKey string, slot int) error
	DeleteStudent(ctx context.Context, ownerUserID, studentKey string) (EoschoolCurriculumProgressDoc, error)
	SetSectionDone(ctx context.Context, ownerUserID, studentKey, dayID, sectionID string, done bool) (EoschoolCurriculumProgressDoc, error)
}

func newEoschoolCurriculumProgressStore(store DataStore) EoschoolCurriculumProgressStore {
	if s, ok := store.(*mongoStore); ok && s != nil && s.db != nil {
		return &mongoEoschoolCurriculumProgressStore{col: s.db.Collection(colEoschoolCurriculumProgress)}
	}
	return newMemoryEoschoolCurriculumProgressStore()
}

type memoryEoschoolCurriculumProgressStore struct {
	mu   sync.RWMutex
	rows map[string]EoschoolCurriculumProgressDoc
}

func newMemoryEoschoolCurriculumProgressStore() *memoryEoschoolCurriculumProgressStore {
	return &memoryEoschoolCurriculumProgressStore{rows: map[string]EoschoolCurriculumProgressDoc{}}
}

func eoschoolCurriculumProgressStoreKey(owner, student string) string {
	return owner + "|" + student
}

func (s *memoryEoschoolCurriculumProgressStore) GetOrCreate(_ context.Context, ownerUserID, studentKey string) (EoschoolCurriculumProgressDoc, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	key := eoschoolCurriculumProgressStoreKey(ownerUserID, studentKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	if row, ok := s.rows[key]; ok {
		return row, nil
	}
	row := defaultEoschoolCurriculumProgress(ownerUserID, studentKey)
	row.ID = randomID(16)
	s.rows[key] = row
	return row, nil
}

func (s *memoryEoschoolCurriculumProgressStore) OwnerByStudentKey(_ context.Context, studentKey string) (string, bool, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	if studentKey == "" {
		return "", false, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, row := range s.rows {
		if row.StudentKey == studentKey && row.OwnerUserID != "" {
			return row.OwnerUserID, true, nil
		}
	}
	return "", false, nil
}

func (s *memoryEoschoolCurriculumProgressStore) StudentHead(_ context.Context, ownerUserID, studentKey string) (EoschoolCurriculumStudent, bool, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	row, ok := s.rows[eoschoolCurriculumProgressStoreKey(ownerUserID, studentKey)]
	if !ok {
		return EoschoolCurriculumStudent{}, false, nil
	}
	return row.studentView(), true, nil
}

func (s *memoryEoschoolCurriculumProgressStore) Get(_ context.Context, ownerUserID, studentKey string) (EoschoolCurriculumProgressDoc, bool, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	key := eoschoolCurriculumProgressStoreKey(ownerUserID, studentKey)
	s.mu.RLock()
	defer s.mu.RUnlock()
	row, ok := s.rows[key]
	return row, ok, nil
}

func (s *memoryEoschoolCurriculumProgressStore) GetWithoutInks(ctx context.Context, ownerUserID, studentKey string) (EoschoolCurriculumProgressDoc, bool, error) {
	row, found, err := s.Get(ctx, ownerUserID, studentKey)
	if err != nil || !found {
		return row, found, err
	}
	for key, list := range row.HomeworkAttempts {
		for i := range list {
			list[i].Inks = nil
		}
		row.HomeworkAttempts[key] = list
	}
	return row, true, nil
}

func (s *memoryEoschoolCurriculumProgressStore) ListStudents(_ context.Context, ownerUserID string) ([]EoschoolCurriculumStudent, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]EoschoolCurriculumStudent, 0)
	for _, row := range s.rows {
		if row.OwnerUserID != ownerUserID {
			continue
		}
		out = append(out, row.studentView())
	}
	return out, nil
}

func (s *memoryEoschoolCurriculumProgressStore) CreateStudent(_ context.Context, doc EoschoolCurriculumProgressDoc) (EoschoolCurriculumProgressDoc, error) {
	doc.StudentKey = normalizeEoschoolCurriculumStudentKey(doc.StudentKey)
	key := eoschoolCurriculumProgressStoreKey(doc.OwnerUserID, doc.StudentKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.rows[key]; ok {
		return EoschoolCurriculumProgressDoc{}, errEoschoolCurriculumStudentExists
	}
	if doc.ID == "" {
		doc.ID = randomID(16)
	}
	now := time.Now().UTC()
	if doc.CreatedAt.IsZero() {
		doc.CreatedAt = now
	}
	doc.UpdatedAt = now
	if doc.SectionsDone == nil {
		doc.SectionsDone = []string{}
	}
	s.rows[key] = doc
	return doc, nil
}

func (s *memoryEoschoolCurriculumProgressStore) UpdateStudent(_ context.Context, ownerUserID, studentKey string, mutate func(*EoschoolCurriculumProgressDoc) error) (EoschoolCurriculumProgressDoc, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	key := eoschoolCurriculumProgressStoreKey(ownerUserID, studentKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.rows[key]
	if !ok {
		return EoschoolCurriculumProgressDoc{}, errEoschoolCurriculumStudentNotFound
	}
	kept := map[string]int{}
	for scoreKey, score := range row.ActivityScores {
		kept[scoreKey] = score
	}
	if err := mutate(&row); err != nil {
		return EoschoolCurriculumProgressDoc{}, err
	}
	dropped := false
	for scoreKey, score := range kept {
		if _, ok := row.ActivityScores[scoreKey]; ok {
			continue
		}
		if row.ActivityScores == nil {
			row.ActivityScores = map[string]int{}
		}
		row.ActivityScores[scoreKey] = score
		dropped = true
	}
	if dropped {
		return EoschoolCurriculumProgressDoc{}, errActivityScoresDropped
	}
	row.UpdatedAt = time.Now().UTC()
	s.rows[key] = row
	return row, nil
}

func (s *memoryEoschoolCurriculumProgressStore) BumpHomeworkElapsed(_ context.Context, ownerUserID, studentKey, sectionKey string, seconds int) (int, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	key := eoschoolCurriculumProgressStoreKey(ownerUserID, studentKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.rows[key]
	if !ok {
		return 0, errEoschoolCurriculumStudentNotFound
	}
	if row.HomeworkElapsed == nil {
		row.HomeworkElapsed = map[string]int{}
	}
	if seconds > row.HomeworkElapsed[sectionKey] {
		row.HomeworkElapsed[sectionKey] = seconds
	}
	row.UpdatedAt = time.Now().UTC()
	s.rows[key] = row
	return row.HomeworkElapsed[sectionKey], nil
}

func (s *memoryEoschoolCurriculumProgressStore) SaveStudentProfile(_ context.Context, ownerUserID, studentKey, first, last, grade string) (EoschoolCurriculumProgressDoc, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	key := eoschoolCurriculumProgressStoreKey(ownerUserID, studentKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.rows[key]
	if !ok {
		return EoschoolCurriculumProgressDoc{}, errEoschoolCurriculumStudentNotFound
	}
	if err := applyEoschoolStudentProfile(&row, first, last, grade); err != nil {
		return EoschoolCurriculumProgressDoc{}, err
	}
	row.UpdatedAt = time.Now().UTC()
	s.rows[key] = row
	return row, nil
}

func (s *memoryEoschoolCurriculumProgressStore) SaveHomeworkReview(_ context.Context, ownerUserID, studentKey, sectionKey string, attempt EoschoolHomeworkAttempt, record EoschoolActivityRecord, score int) (int, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	key := eoschoolCurriculumProgressStoreKey(ownerUserID, studentKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.rows[key]
	if !ok {
		return 0, errEoschoolCurriculumStudentNotFound
	}
	n, err := placeHomeworkReview(&row, sectionKey, attempt, record, score)
	if err != nil {
		return 0, err
	}
	row.UpdatedAt = time.Now().UTC()
	s.rows[key] = row
	return n, nil
}

func (s *memoryEoschoolCurriculumProgressStore) MergeGradedAttempt(_ context.Context, ownerUserID, studentKey, sectionKey string, attempt EoschoolHomeworkAttempt, record EoschoolActivityRecord, score int, writeScore, writeRecord, markDone bool) error {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	key := eoschoolCurriculumProgressStoreKey(ownerUserID, studentKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.rows[key]
	if !ok {
		return errEoschoolCurriculumStudentNotFound
	}
	if writeScore {
		if row.ActivityScores == nil {
			row.ActivityScores = map[string]int{}
		}
		row.ActivityScores[sectionKey] = score
	}
	if writeRecord {
		if row.ActivityRecords == nil {
			row.ActivityRecords = map[string]EoschoolActivityRecord{}
		}
		row.ActivityRecords[sectionKey] = record
		if row.ActivityScoreNotes == nil {
			row.ActivityScoreNotes = map[string]string{}
		}
		row.ActivityScoreNotes[sectionKey] = record.Summary
	}
	if attempt.N > 0 {
		attempt.Inks = nil
		upsertHomeworkAttempt(&row, sectionKey, attempt)
	}
	if markDone {
		markEoschoolSectionDone(&row, sectionKey)
	}
	row.UpdatedAt = time.Now().UTC()
	s.rows[key] = row
	return nil
}

func (s *memoryEoschoolCurriculumProgressStore) AttemptInks(_ context.Context, ownerUserID, studentKey, sectionKey string, n int) ([]EoschoolHomeworkInkSnap, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	key := eoschoolCurriculumProgressStoreKey(ownerUserID, studentKey)
	s.mu.RLock()
	defer s.mu.RUnlock()
	row, ok := s.rows[key]
	if !ok {
		return nil, nil
	}
	return append([]EoschoolHomeworkInkSnap{}, inksForAttempt(row.HomeworkAttempts[sectionKey], n)...), nil
}

func (s *memoryEoschoolCurriculumProgressStore) DeleteStudent(_ context.Context, ownerUserID, studentKey string) (EoschoolCurriculumProgressDoc, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	key := eoschoolCurriculumProgressStoreKey(ownerUserID, studentKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.rows[key]
	if !ok {
		return EoschoolCurriculumProgressDoc{}, errEoschoolCurriculumStudentNotFound
	}
	delete(s.rows, key)
	return row, nil
}

func (s *memoryEoschoolCurriculumProgressStore) SetSectionDone(ctx context.Context, ownerUserID, studentKey, dayID, sectionID string, done bool) (EoschoolCurriculumProgressDoc, error) {
	row, err := s.GetOrCreate(ctx, ownerUserID, studentKey)
	if err != nil {
		return row, err
	}
	sectionKey := eoschoolCurriculumSectionKey(dayID, sectionID)
	s.mu.Lock()
	defer s.mu.Unlock()
	key := eoschoolCurriculumProgressStoreKey(ownerUserID, row.StudentKey)
	stored := s.rows[key]
	set := map[string]bool{}
	for _, v := range stored.SectionsDone {
		set[v] = true
	}
	if done {
		set[sectionKey] = true
	} else {
		delete(set, sectionKey)
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	stored.SectionsDone = out
	stored.UpdatedAt = time.Now().UTC()
	s.rows[key] = stored
	return stored, nil
}

type mongoEoschoolCurriculumProgressStore struct {
	col *mongo.Collection
}

func (s *mongoEoschoolCurriculumProgressStore) GetOrCreate(ctx context.Context, ownerUserID, studentKey string) (EoschoolCurriculumProgressDoc, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	filter := bson.M{"owner_user_id": ownerUserID, "student_key": studentKey}
	var row EoschoolCurriculumProgressDoc
	err := s.col.FindOne(ctx, filter).Decode(&row)
	if err == nil {
		return row, nil
	}
	if err != mongo.ErrNoDocuments {
		return row, err
	}
	row = defaultEoschoolCurriculumProgress(ownerUserID, studentKey)
	row.ID = randomID(16)
	_, err = s.col.InsertOne(ctx, row)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			var existing EoschoolCurriculumProgressDoc
			if findErr := s.col.FindOne(ctx, filter).Decode(&existing); findErr == nil {
				return existing, nil
			}
		}
		return row, err
	}
	return row, nil
}

func attemptsWithoutInksExpr() bson.M {
	return bson.M{"$arrayToObject": bson.M{"$map": bson.M{
		"input": bson.M{"$objectToArray": bson.M{"$ifNull": bson.A{"$homework_attempts", bson.M{}}}},
		"as":    "pair",
		"in": bson.M{
			"k": "$$pair.k",
			"v": bson.M{"$map": bson.M{
				"input": bson.M{"$ifNull": bson.A{"$$pair.v", bson.A{}}},
				"as":    "a",
				"in": bson.M{
					"n":       "$$a.n",
					"summary": "$$a.summary",
					"score":   "$$a.score",
					"items":   bson.M{"$ifNull": bson.A{"$$a.items", bson.A{}}},
					"at":      "$$a.at",
				},
			}},
		},
	}}}
}

func (s *mongoEoschoolCurriculumProgressStore) GetWithoutInks(ctx context.Context, ownerUserID, studentKey string) (EoschoolCurriculumProgressDoc, bool, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	filter := bson.M{"owner_user_id": ownerUserID, "student_key": studentKey}
	pipeline := mongo.Pipeline{
		bson.D{{Key: "$match", Value: filter}},
		bson.D{{Key: "$set", Value: bson.M{"homework_attempts": attemptsWithoutInksExpr()}}},
	}
	cur, err := s.col.Aggregate(ctx, pipeline)
	if err != nil {
		return EoschoolCurriculumProgressDoc{}, false, err
	}
	defer cur.Close(ctx)
	if !cur.Next(ctx) {
		if err = cur.Err(); err != nil {
			return EoschoolCurriculumProgressDoc{}, false, err
		}
		return EoschoolCurriculumProgressDoc{}, false, nil
	}
	var row EoschoolCurriculumProgressDoc
	if err = cur.Decode(&row); err != nil {
		return EoschoolCurriculumProgressDoc{}, false, err
	}
	return row, true, nil
}

func (s *mongoEoschoolCurriculumProgressStore) OwnerByStudentKey(ctx context.Context, studentKey string) (string, bool, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	if studentKey == "" {
		return "", false, nil
	}
	var row struct {
		Owner string `bson:"owner_user_id"`
	}
	err := s.col.FindOne(ctx, bson.M{"student_key": studentKey}, options.FindOne().SetProjection(bson.M{"owner_user_id": 1})).Decode(&row)
	if err == mongo.ErrNoDocuments {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if row.Owner == "" {
		return "", false, nil
	}
	return row.Owner, true, nil
}

func (s *mongoEoschoolCurriculumProgressStore) StudentHead(ctx context.Context, ownerUserID, studentKey string) (EoschoolCurriculumStudent, bool, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	var doc EoschoolCurriculumProgressDoc
	err := s.col.FindOne(ctx, bson.M{"owner_user_id": ownerUserID, "student_key": studentKey}, options.FindOne().SetProjection(bson.M{
		"student_key":        1,
		"first_name":         1,
		"last_name":          1,
		"display_name":       1,
		"age":                1,
		"grade":              1,
		"photo_storage_name": 1,
		"photo_object_key":   1,
	})).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		return EoschoolCurriculumStudent{}, false, nil
	}
	if err != nil {
		return EoschoolCurriculumStudent{}, false, err
	}
	return doc.studentView(), true, nil
}

func (s *mongoEoschoolCurriculumProgressStore) Get(ctx context.Context, ownerUserID, studentKey string) (EoschoolCurriculumProgressDoc, bool, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	filter := bson.M{"owner_user_id": ownerUserID, "student_key": studentKey}
	var row EoschoolCurriculumProgressDoc
	err := s.col.FindOne(ctx, filter).Decode(&row)
	if err == nil {
		return row, true, nil
	}
	if err == mongo.ErrNoDocuments {
		return row, false, nil
	}
	return row, false, err
}

func (s *mongoEoschoolCurriculumProgressStore) ListStudents(ctx context.Context, ownerUserID string) ([]EoschoolCurriculumStudent, error) {
	cur, err := s.col.Find(ctx, bson.M{"owner_user_id": ownerUserID}, options.Find().SetSort(bson.D{{Key: "display_name", Value: 1}}).SetProjection(bson.M{
		"owner_user_id":      1,
		"student_key":        1,
		"first_name":         1,
		"last_name":          1,
		"display_name":       1,
		"age":                1,
		"grade":              1,
		"photo_storage_name": 1,
		"photo_object_key":   1,
	}))
	if err != nil {
		return []EoschoolCurriculumStudent{}, err
	}
	defer cur.Close(ctx)
	var docs []EoschoolCurriculumProgressDoc
	if err := cur.All(ctx, &docs); err != nil {
		return []EoschoolCurriculumStudent{}, err
	}
	out := make([]EoschoolCurriculumStudent, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.studentView())
	}
	return out, nil
}

func (s *mongoEoschoolCurriculumProgressStore) CreateStudent(ctx context.Context, doc EoschoolCurriculumProgressDoc) (EoschoolCurriculumProgressDoc, error) {
	doc.StudentKey = normalizeEoschoolCurriculumStudentKey(doc.StudentKey)
	if doc.ID == "" {
		doc.ID = randomID(16)
	}
	now := time.Now().UTC()
	if doc.CreatedAt.IsZero() {
		doc.CreatedAt = now
	}
	doc.UpdatedAt = now
	if doc.SectionsDone == nil {
		doc.SectionsDone = []string{}
	}
	_, err := s.col.InsertOne(ctx, doc)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return EoschoolCurriculumProgressDoc{}, errEoschoolCurriculumStudentExists
		}
		return EoschoolCurriculumProgressDoc{}, err
	}
	return doc, nil
}

func (s *mongoEoschoolCurriculumProgressStore) SaveHomeworkReview(ctx context.Context, ownerUserID, studentKey, sectionKey string, attempt EoschoolHomeworkAttempt, record EoschoolActivityRecord, score int) (int, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	heads, retry, found, err := s.homeworkAttemptHeads(ctx, ownerUserID, studentKey, sectionKey)
	if err != nil {
		return 0, err
	}
	if !found {
		return 0, errEoschoolCurriculumStudentNotFound
	}
	n, err := homeworkReviewTarget(heads, retry)
	if err != nil {
		return 0, err
	}
	attempt.N = n
	attempt.Score = score
	attempt.Summary = record.Summary
	attempt.Items = record.Items
	attempt.Inks = nil
	if attempt.At.IsZero() {
		attempt.At = time.Now().UTC()
	}
	filter := bson.M{"owner_user_id": ownerUserID, "student_key": studentKey}
	note := record.Summary
	update := mongo.Pipeline{bson.D{{Key: "$set", Value: bson.M{
		"updated_at": time.Now().UTC(),
		"sections_done": bson.M{"$setUnion": bson.A{
			bson.M{"$ifNull": bson.A{"$sections_done", bson.A{}}},
			bson.A{sectionKey},
		}},
		"activity_scores":      mergeField("activity_scores", sectionKey, score),
		"activity_score_notes": mergeField("activity_score_notes", sectionKey, note),
		"activity_records":     mergeField("activity_records", sectionKey, record),
		"homework_attempts":    mergeField("homework_attempts", sectionKey, attemptListExpr(sectionKey, attempt)),
	}}}}
	res, err := s.col.UpdateOne(ctx, filter, update)
	if err != nil {
		return 0, err
	}
	if res.MatchedCount == 0 {
		return 0, errEoschoolCurriculumStudentNotFound
	}
	return n, nil
}

func (s *mongoEoschoolCurriculumProgressStore) MergeGradedAttempt(ctx context.Context, ownerUserID, studentKey, sectionKey string, attempt EoschoolHomeworkAttempt, record EoschoolActivityRecord, score int, writeScore, writeRecord, markDone bool) error {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	if sectionKey == "" {
		return errActivityScoresDropped
	}
	filter := bson.M{"owner_user_id": ownerUserID, "student_key": studentKey}
	set := bson.M{"updated_at": time.Now().UTC()}
	if writeScore {
		set["activity_scores"] = mergeField("activity_scores", sectionKey, score)
	}
	if writeRecord {
		set["activity_score_notes"] = mergeField("activity_score_notes", sectionKey, record.Summary)
		set["activity_records"] = mergeField("activity_records", sectionKey, record)
	}
	if attempt.N > 0 {
		attempt.Inks = nil
		set["homework_attempts"] = mergeField("homework_attempts", sectionKey, attemptListExpr(sectionKey, attempt))
	}
	if markDone {
		set["sections_done"] = bson.M{"$setUnion": bson.A{
			bson.M{"$ifNull": bson.A{"$sections_done", bson.A{}}},
			bson.A{sectionKey},
		}}
	}
	res, err := s.col.UpdateOne(ctx, filter, mongo.Pipeline{bson.D{{Key: "$set", Value: set}}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return errEoschoolCurriculumStudentNotFound
	}
	return nil
}

func (s *mongoEoschoolCurriculumProgressStore) AttemptInks(ctx context.Context, ownerUserID, studentKey, sectionKey string, n int) ([]EoschoolHomeworkInkSnap, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	filter := bson.M{"owner_user_id": ownerUserID, "student_key": studentKey}
	listExpr := bson.M{"$ifNull": bson.A{bson.M{"$getField": bson.M{
		"field": sectionKey,
		"input": bson.M{"$ifNull": bson.A{"$homework_attempts", bson.M{}}},
	}}, bson.A{}}}
	pipeline := mongo.Pipeline{
		bson.D{{Key: "$match", Value: filter}},
		bson.D{{Key: "$project", Value: bson.M{
			"inks": bson.M{"$let": bson.M{
				"vars": bson.M{"list": listExpr},
				"in": bson.M{"$ifNull": bson.A{bson.M{"$getField": bson.M{
					"field": "inks",
					"input": bson.M{"$arrayElemAt": bson.A{bson.M{"$filter": bson.M{
						"input": "$$list",
						"as":    "a",
						"cond":  bson.M{"$eq": bson.A{"$$a.n", n}},
					}}, 0}},
				}}, bson.A{}}},
			}},
		}}},
	}
	cur, err := s.col.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	if !cur.Next(ctx) {
		return nil, cur.Err()
	}
	var row struct {
		Inks []EoschoolHomeworkInkSnap `bson:"inks"`
	}
	if err = cur.Decode(&row); err != nil {
		return nil, err
	}
	return row.Inks, nil
}

func (s *mongoEoschoolCurriculumProgressStore) activityScoreKeys(ctx context.Context, ownerUserID, studentKey string) ([]string, error) {
	pipeline := mongo.Pipeline{
		bson.D{{Key: "$match", Value: bson.M{"owner_user_id": ownerUserID, "student_key": studentKey}}},
		bson.D{{Key: "$project", Value: bson.M{
			"keys": bson.M{"$map": bson.M{
				"input": bson.M{"$objectToArray": bson.M{"$ifNull": bson.A{"$activity_scores", bson.M{}}}},
				"as":    "pair",
				"in":    "$$pair.k",
			}},
		}}},
	}
	cur, err := s.col.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	if !cur.Next(ctx) {
		if err = cur.Err(); err != nil {
			return nil, err
		}
		return nil, errEoschoolCurriculumStudentNotFound
	}
	var row struct {
		Keys []string `bson:"keys"`
	}
	if err = cur.Decode(&row); err != nil {
		return nil, err
	}
	return row.Keys, nil
}

func (s *memoryEoschoolCurriculumProgressStore) ActivityPhotoHead(_ context.Context, ownerUserID, studentKey, sectionKey string) (EoschoolCurriculumProgressDoc, []string, bool, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	key := eoschoolCurriculumProgressStoreKey(ownerUserID, studentKey)
	s.mu.RLock()
	defer s.mu.RUnlock()
	row, ok := s.rows[key]
	if !ok {
		return EoschoolCurriculumProgressDoc{}, nil, false, nil
	}
	head := EoschoolCurriculumProgressDoc{
		Grade:                row.Grade,
		StudentKey:           row.StudentKey,
		HomeworkRetry:        map[string]int{sectionKey: row.HomeworkRetry[sectionKey]},
		ActivityPhotoObjects: row.ActivityPhotoObjects,
	}
	return head, append([]string{}, eoschoolActivityPhotoNames(row, sectionKey)...), true, nil
}

func (s *memoryEoschoolCurriculumProgressStore) AppendActivityPhoto(_ context.Context, ownerUserID, studentKey, sectionKey, name, objectKey string, slot int) error {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	key := eoschoolCurriculumProgressStoreKey(ownerUserID, studentKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	row, ok := s.rows[key]
	if !ok {
		return errEoschoolCurriculumStudentNotFound
	}
	placed, err := placeActivityPhoto(eoschoolActivityPhotoSlots(row, sectionKey), slot, name)
	if err != nil {
		return err
	}
	if row.ActivityPhotoList == nil {
		row.ActivityPhotoList = map[string][]string{}
	}
	if row.ActivityPhotos == nil {
		row.ActivityPhotos = map[string]string{}
	}
	row.ActivityPhotoList[sectionKey] = placed
	row.ActivityPhotos[sectionKey] = name
	rememberClassObject(&row, name, objectKey)
	row.UpdatedAt = time.Now().UTC()
	s.rows[key] = row
	return nil
}

func (s *mongoEoschoolCurriculumProgressStore) ActivityPhotoHead(ctx context.Context, ownerUserID, studentKey, sectionKey string) (EoschoolCurriculumProgressDoc, []string, bool, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	opts := options.FindOne().SetProjection(bson.M{
		"grade":                  1,
		"homework_retry":         1,
		"activity_photo_list":    1,
		"activity_photos":        1,
		"activity_photo_objects": 1,
	})
	var row bson.M
	err := s.col.FindOne(ctx, bson.M{"owner_user_id": ownerUserID, "student_key": studentKey}, opts).Decode(&row)
	if err == mongo.ErrNoDocuments {
		return EoschoolCurriculumProgressDoc{}, nil, false, nil
	}
	if err != nil {
		return EoschoolCurriculumProgressDoc{}, nil, false, err
	}
	names := photoNamesFromRaw(row["activity_photo_list"], row["activity_photos"], sectionKey)
	objects := map[string]string{}
	if listed, ok := row["activity_photo_objects"].(bson.M); ok {
		for key, value := range listed {
			text, ok := value.(string)
			if ok && validS3ObjectKey(text) {
				objects[key] = text
			}
		}
	}
	retry := 0
	if listed, ok := row["homework_retry"].(bson.M); ok {
		retry = bsonInt(listed[sectionKey])
	}
	head := EoschoolCurriculumProgressDoc{
		Grade:                bsonString(row["grade"]),
		StudentKey:           studentKey,
		HomeworkRetry:        map[string]int{sectionKey: retry},
		ActivityPhotoObjects: objects,
	}
	return head, names, true, nil
}

func bsonString(value any) string {
	text, _ := value.(string)
	return text
}

func bsonInt(value any) int {
	switch n := value.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	default:
		return 0
	}
}

func photoNamesFromRaw(listRaw, singleRaw any, sectionKey string) []string {
	if listed, ok := listRaw.(bson.M); ok {
		names := make([]string, 0)
		switch items := listed[sectionKey].(type) {
		case bson.A:
			for _, item := range items {
				text, ok := item.(string)
				if ok && validEoschoolActivityPhotoName(text) {
					names = append(names, text)
				}
			}
		}
		if len(names) > 0 {
			return names
		}
	}
	if singles, ok := singleRaw.(bson.M); ok {
		if text, ok := singles[sectionKey].(string); ok && validEoschoolActivityPhotoName(text) {
			return []string{text}
		}
	}
	return nil
}

func photoSlotsFromRaw(listRaw, singleRaw any, sectionKey string) []string {
	if listed, ok := listRaw.(bson.M); ok {
		if items, ok := listed[sectionKey].(bson.A); ok && len(items) > 0 {
			out := make([]string, 0, len(items))
			for _, item := range items {
				text, _ := item.(string)
				if text == "" || validEoschoolActivityPhotoName(text) {
					out = append(out, text)
				}
			}
			for len(out) > 0 && out[len(out)-1] == "" {
				out = out[:len(out)-1]
			}
			if len(out) > sheetPhotoMax {
				out = out[:sheetPhotoMax]
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	if singles, ok := singleRaw.(bson.M); ok {
		if text, ok := singles[sectionKey].(string); ok && validEoschoolActivityPhotoName(text) {
			return []string{text}
		}
	}
	return nil
}

func (s *mongoEoschoolCurriculumProgressStore) AppendActivityPhoto(ctx context.Context, ownerUserID, studentKey, sectionKey, name, objectKey string, slot int) error {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	var raw bson.M
	err := s.col.FindOne(ctx, bson.M{"owner_user_id": ownerUserID, "student_key": studentKey}, options.FindOne().SetProjection(bson.M{
		"activity_photo_list": 1,
		"activity_photos":     1,
	})).Decode(&raw)
	if err == mongo.ErrNoDocuments {
		return errEoschoolCurriculumStudentNotFound
	}
	if err != nil {
		return err
	}
	placed, err := placeActivityPhoto(photoSlotsFromRaw(raw["activity_photo_list"], raw["activity_photos"], sectionKey), slot, name)
	if err != nil {
		return err
	}
	next := placed
	set := bson.M{
		"updated_at":          time.Now().UTC(),
		"activity_photos":     setMapKey("activity_photos", sectionKey, name),
		"activity_photo_list": setMapKey("activity_photo_list", sectionKey, next),
	}
	if objectKey != "" {
		set["activity_photo_objects"] = setMapKey("activity_photo_objects", name, objectKey)
	}
	res, err := s.col.UpdateOne(ctx, bson.M{"owner_user_id": ownerUserID, "student_key": studentKey}, mongo.Pipeline{bson.D{{Key: "$set", Value: set}}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return errEoschoolCurriculumStudentNotFound
	}
	return nil
}

func mergeField(field, key string, value any) bson.M {
	return bson.M{"$mergeObjects": bson.A{
		bson.M{"$ifNull": bson.A{"$" + field, bson.M{}}},
		bson.M{key: value},
	}}
}

// setMapKey writes one map entry whose name may contain a dot, such as pxxxx.webp.
func setMapKey(field, key string, value any) bson.M {
	current := bson.M{"$ifNull": bson.A{"$" + field, bson.M{}}}
	usable := bson.M{"$cond": bson.A{
		bson.M{"$eq": bson.A{bson.M{"$type": current}, "object"}},
		current,
		bson.M{},
	}}
	return bson.M{"$setField": bson.M{
		"field": key,
		"input": usable,
		"value": value,
	}}
}

func attemptListExpr(sectionKey string, attempt EoschoolHomeworkAttempt) bson.M {
	current := bson.M{"$ifNull": bson.A{bson.M{"$getField": bson.M{
		"field": sectionKey,
		"input": bson.M{"$ifNull": bson.A{"$homework_attempts", bson.M{}}},
	}}, bson.A{}}}
	return bson.M{"$let": bson.M{
		"vars": bson.M{"list": current},
		"in": bson.M{"$slice": bson.A{
			bson.M{"$cond": bson.A{
				bson.M{"$in": bson.A{attempt.N, bson.M{"$map": bson.M{
					"input": "$$list",
					"as":    "a",
					"in":    "$$a.n",
				}}}},
				bson.M{"$map": bson.M{
					"input": "$$list",
					"as":    "a",
					"in": bson.M{"$cond": bson.A{
						bson.M{"$eq": bson.A{"$$a.n", attempt.N}},
						bson.M{"$mergeObjects": bson.A{"$$a", attempt}},
						"$$a",
					}},
				}},
				bson.M{"$concatArrays": bson.A{"$$list", bson.A{attempt}}},
			}},
			-6,
		}},
	}}
}

func (s *mongoEoschoolCurriculumProgressStore) homeworkAttemptHeads(ctx context.Context, ownerUserID, studentKey, sectionKey string) ([]EoschoolHomeworkAttempt, int, bool, error) {
	filter := bson.M{"owner_user_id": ownerUserID, "student_key": studentKey}
	listExpr := bson.M{"$ifNull": bson.A{bson.M{"$getField": bson.M{
		"field": sectionKey,
		"input": bson.M{"$ifNull": bson.A{"$homework_attempts", bson.M{}}},
	}}, bson.A{}}}
	pipeline := mongo.Pipeline{
		bson.D{{Key: "$match", Value: filter}},
		bson.D{{Key: "$project", Value: bson.M{
			"retry": bson.M{"$ifNull": bson.A{bson.M{"$getField": bson.M{
				"field": sectionKey,
				"input": bson.M{"$ifNull": bson.A{"$homework_retry", bson.M{}}},
			}}, 0}},
			"attempts": bson.M{"$map": bson.M{
				"input": listExpr,
				"as":    "a",
				"in": bson.M{
					"n":          "$$a.n",
					"item_count": bson.M{"$size": bson.M{"$ifNull": bson.A{"$$a.items", bson.A{}}}},
				},
			}},
		}}},
	}
	cur, err := s.col.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, 0, false, err
	}
	defer cur.Close(ctx)
	if !cur.Next(ctx) {
		if err = cur.Err(); err != nil {
			return nil, 0, false, err
		}
		return nil, 0, false, nil
	}
	var row struct {
		Retry    int `bson:"retry"`
		Attempts []struct {
			N         int `bson:"n"`
			ItemCount int `bson:"item_count"`
		} `bson:"attempts"`
	}
	if err = cur.Decode(&row); err != nil {
		return nil, 0, false, err
	}
	out := make([]EoschoolHomeworkAttempt, 0, len(row.Attempts))
	for _, item := range row.Attempts {
		head := EoschoolHomeworkAttempt{N: item.N}
		if item.ItemCount > 0 {
			head.Items = make([]EoschoolActivityItem, item.ItemCount)
		}
		out = append(out, head)
	}
	return out, row.Retry, true, nil
}

func (s *mongoEoschoolCurriculumProgressStore) UpdateStudent(ctx context.Context, ownerUserID, studentKey string, mutate func(*EoschoolCurriculumProgressDoc) error) (EoschoolCurriculumProgressDoc, error) {
	row, found, err := s.Get(ctx, ownerUserID, studentKey)
	if err != nil {
		return row, err
	}
	if !found {
		return row, errEoschoolCurriculumStudentNotFound
	}
	if err := mutate(&row); err != nil {
		return row, err
	}
	storedKeys, err := s.activityScoreKeys(ctx, ownerUserID, row.StudentKey)
	if err != nil {
		return row, err
	}
	for _, scoreKey := range storedKeys {
		if _, ok := row.ActivityScores[scoreKey]; !ok {
			return row, errActivityScoresDropped
		}
	}
	row.UpdatedAt = time.Now().UTC()
	_, err = s.col.ReplaceOne(ctx, bson.M{"owner_user_id": ownerUserID, "student_key": row.StudentKey}, row)
	if err != nil {
		return row, err
	}
	return row, nil
}

func (s *mongoEoschoolCurriculumProgressStore) BumpHomeworkElapsed(ctx context.Context, ownerUserID, studentKey, sectionKey string, seconds int) (int, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	if sectionKey == "" || seconds < 0 {
		return 0, errEoschoolCurriculumStudentNotFound
	}
	filter := bson.M{"owner_user_id": ownerUserID, "student_key": studentKey}
	elapsed := bson.M{"$ifNull": bson.A{"$homework_elapsed", bson.M{}}}
	asObject := bson.M{"$cond": bson.A{
		bson.M{"$eq": bson.A{bson.M{"$type": elapsed}, "object"}},
		elapsed,
		bson.M{},
	}}
	current := bson.M{"$convert": bson.M{
		"input":   bson.M{"$getField": bson.M{"field": sectionKey, "input": asObject}},
		"to":      "int",
		"onError": 0,
		"onNull":  0,
	}}
	update := mongo.Pipeline{bson.D{{Key: "$set", Value: bson.M{
		"updated_at": time.Now().UTC(),
		"homework_elapsed": bson.M{"$setField": bson.M{
			"field": sectionKey,
			"input": asObject,
			"value": bson.M{"$max": bson.A{current, seconds}},
		}},
	}}}}
	res, err := s.col.UpdateOne(ctx, filter, update)
	if err != nil {
		return 0, err
	}
	if res.MatchedCount == 0 {
		return 0, errEoschoolCurriculumStudentNotFound
	}
	var row struct {
		Elapsed map[string]int `bson:"homework_elapsed"`
	}
	err = s.col.FindOne(ctx, filter, options.FindOne().SetProjection(bson.M{"homework_elapsed": 1})).Decode(&row)
	if err != nil {
		return 0, err
	}
	return row.Elapsed[sectionKey], nil
}

func (s *mongoEoschoolCurriculumProgressStore) SaveStudentProfile(ctx context.Context, ownerUserID, studentKey, first, last, grade string) (EoschoolCurriculumProgressDoc, error) {
	studentKey = normalizeEoschoolCurriculumStudentKey(studentKey)
	filter := bson.M{"owner_user_id": ownerUserID, "student_key": studentKey}
	var row struct {
		Age              int    `bson:"age"`
		FirstName        string `bson:"first_name"`
		LastName         string `bson:"last_name"`
		Grade            string `bson:"grade"`
		DisplayName      string `bson:"display_name"`
		StudentKey       string `bson:"student_key"`
		PhotoStorageName string `bson:"photo_storage_name"`
		PhotoObjectKey   string `bson:"photo_object_key"`
	}
	err := s.col.FindOne(ctx, filter, options.FindOne().SetProjection(bson.M{
		"age": 1, "first_name": 1, "last_name": 1, "grade": 1, "display_name": 1, "student_key": 1,
		"photo_storage_name": 1, "photo_object_key": 1,
	})).Decode(&row)
	if err == mongo.ErrNoDocuments {
		return EoschoolCurriculumProgressDoc{}, errEoschoolCurriculumStudentNotFound
	}
	if err != nil {
		return EoschoolCurriculumProgressDoc{}, err
	}
	doc := EoschoolCurriculumProgressDoc{
		Age: row.Age, FirstName: row.FirstName, LastName: row.LastName, Grade: row.Grade,
		DisplayName: row.DisplayName, StudentKey: row.StudentKey,
		PhotoStorageName: row.PhotoStorageName, PhotoObjectKey: row.PhotoObjectKey,
	}
	if err = applyEoschoolStudentProfile(&doc, first, last, grade); err != nil {
		return EoschoolCurriculumProgressDoc{}, err
	}
	_, err = s.col.UpdateOne(ctx, filter, bson.M{"$set": bson.M{
		"first_name":   doc.FirstName,
		"last_name":    doc.LastName,
		"display_name": doc.DisplayName,
		"grade":        doc.Grade,
		"age":          doc.Age,
		"updated_at":   time.Now().UTC(),
	}})
	if err != nil {
		return EoschoolCurriculumProgressDoc{}, err
	}
	return doc, nil
}

func (s *mongoEoschoolCurriculumProgressStore) DeleteStudent(ctx context.Context, ownerUserID, studentKey string) (EoschoolCurriculumProgressDoc, error) {
	row, found, err := s.Get(ctx, ownerUserID, studentKey)
	if err != nil {
		return row, err
	}
	if !found {
		return row, errEoschoolCurriculumStudentNotFound
	}
	_, err = s.col.DeleteOne(ctx, bson.M{"owner_user_id": ownerUserID, "student_key": row.StudentKey})
	if err != nil {
		return row, err
	}
	return row, nil
}

func (s *mongoEoschoolCurriculumProgressStore) SetSectionDone(ctx context.Context, ownerUserID, studentKey, dayID, sectionID string, done bool) (EoschoolCurriculumProgressDoc, error) {
	row, err := s.GetOrCreate(ctx, ownerUserID, studentKey)
	if err != nil {
		return row, err
	}
	sectionKey := eoschoolCurriculumSectionKey(dayID, sectionID)
	now := time.Now().UTC()
	if done {
		_, err = s.col.UpdateOne(ctx,
			bson.M{"owner_user_id": ownerUserID, "student_key": row.StudentKey},
			bson.M{
				"$addToSet": bson.M{"sections_done": sectionKey},
				"$set":      bson.M{"updated_at": now},
			},
		)
	} else {
		_, err = s.col.UpdateOne(ctx,
			bson.M{"owner_user_id": ownerUserID, "student_key": row.StudentKey},
			bson.M{
				"$pull": bson.M{"sections_done": sectionKey},
				"$set":  bson.M{"updated_at": now},
			},
		)
	}
	if err != nil {
		return row, err
	}
	return s.GetOrCreate(ctx, ownerUserID, row.StudentKey)
}
