package main

import (
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

var studentKeyRE = regexp.MustCompile(`^[a-z0-9-]{2,80}$`)

type studentDoc struct {
	Key         string `bson:"_id" json:"studentKey"`
	FirstName   string `bson:"firstName" json:"firstName"`
	LastName    string `bson:"lastName" json:"lastName"`
	DisplayName string `bson:"displayName" json:"displayName"`
	Age         int    `bson:"age" json:"age"`
	Grade       string `bson:"grade" json:"grade"`
	PhotoURL    string `bson:"photoUrl,omitempty" json:"photoUrl,omitempty"`
}

type outing struct {
	Date      string `bson:"date" json:"date"`
	Semester  int    `bson:"semester" json:"semester"`
	Place     string `bson:"place" json:"place"`
	Objective string `bson:"objective" json:"objective"`
	Subject   string `bson:"subject" json:"subject"`
	Notes     string `bson:"notes" json:"notes"`
}

type semesterWork struct {
	Semester int    `bson:"semester" json:"semester"`
	DriveURL string `bson:"driveUrl" json:"driveUrl"`
}

type progressDoc struct {
	StudentKey     string         `bson:"_id"`
	SectionsDone   []string       `bson:"sectionsDone"`
	SemesterWorks  []semesterWork `bson:"semesterWorks"`
	Outings        []outing       `bson:"outings"`
	ActivityPhotos []string       `bson:"activityPhotos"`
}

func (a *App) studentsCol() *mongo.Collection { return a.db.Collection("students") }
func (a *App) progressCol() *mongo.Collection { return a.db.Collection("eoschool_curriculum_progress") }
func (a *App) tutorsCol() *mongo.Collection {
	return a.db.Collection("eoschool_curriculum_tutor_assignments")
}

func (a *App) allowedStudent(r *http.Request, user userDoc, key string) bool {
	if !studentKeyRE.MatchString(key) {
		return false
	}
	if user.Role == "admin" {
		return true
	}
	var row struct {
		Keys []string `bson:"studentKeys"`
	}
	err := a.tutorsCol().FindOne(r.Context(), bson.M{"_id": user.ID}).Decode(&row)
	if err != nil {
		return false
	}
	for _, item := range row.Keys {
		if item == key {
			return true
		}
	}
	return false
}

func (a *App) requireStudent(w http.ResponseWriter, r *http.Request, key string) (userDoc, bool) {
	user, ok := a.currentUser(r)
	if !ok {
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Sign in again.")
		return userDoc{}, false
	}
	if !a.allowedStudent(r, user, key) {
		writeErr(w, r, http.StatusForbidden, "forbidden", "That student is not available.")
		return userDoc{}, false
	}
	return user, true
}

func slug(first, last string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	s, _, _ := transform.String(t, strings.ToLower(first+"-"+last))
	s = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return r
		}
		return '-'
	}, s)
	s = strings.Trim(regexp.MustCompile(`-+`).ReplaceAllString(s, "-"), "-")
	if s == "" {
		s = "estudiante"
	}
	return s
}

func (a *App) listStudents(w http.ResponseWriter, r *http.Request) {
	user, ok := a.currentUser(r)
	if !ok {
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Sign in again.")
		return
	}
	cur, err := a.studentsCol().Find(r.Context(), bson.M{})
	if err != nil {
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "The service is unavailable.")
		return
	}
	var all []studentDoc
	if err = cur.All(r.Context(), &all); err != nil {
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "The service is unavailable.")
		return
	}
	out := make([]studentDoc, 0, len(all))
	for _, student := range all {
		if a.allowedStudent(r, user, student.Key) {
			out = append(out, student)
		}
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"students": out})
}

func (a *App) createStudent(w http.ResponseWriter, r *http.Request) {
	if !a.csrfOK(r) {
		writeErr(w, r, http.StatusForbidden, "forbidden", "Refresh the page and try again.")
		return
	}
	user, ok := a.currentUser(r)
	if !ok {
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Sign in again.")
		return
	}
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Check the form and try again.")
		return
	}
	first := strings.TrimSpace(r.FormValue("firstName"))
	last := strings.TrimSpace(r.FormValue("lastName"))
	grade := strings.TrimSpace(r.FormValue("grade"))
	if first == "" || last == "" || grade == "" {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Check the form and try again.")
		return
	}
	var age int
	_, _ = parseInt(r.FormValue("age"), &age)
	student := studentDoc{Key: slug(first, last), FirstName: first, LastName: last, DisplayName: first + " " + last, Age: age, Grade: grade}
	if file, _, err := r.FormFile("photo"); err == nil {
		url, saveErr := a.storeImage(file)
		_ = file.Close()
		if saveErr != nil {
			writeErr(w, r, http.StatusBadRequest, "invalid_request", "Use a JPEG or PNG image.")
			return
		}
		student.PhotoURL = url
	}
	if _, err := a.studentsCol().InsertOne(r.Context(), student); err != nil {
		writeErr(w, r, http.StatusConflict, "conflict", "Check the form and try again.")
		return
	}
	if user.Role != "admin" {
		_, _ = a.tutorsCol().UpdateByID(r.Context(), user.ID, bson.M{"$addToSet": bson.M{"studentKeys": student.Key}}, options.Update().SetUpsert(true))
	}
	writeJSON(w, r, http.StatusCreated, map[string]any{"student": student})
}

func parseInt(raw string, dst *int) (int, error) {
	n := 0
	for _, r := range raw {
		if r < '0' || r > '9' {
			return 0, http.ErrBodyNotAllowed
		}
		n = n*10 + int(r-'0')
	}
	*dst = n
	return n, nil
}

func (a *App) deleteStudent(w http.ResponseWriter, r *http.Request) {
	if !a.csrfOK(r) {
		writeErr(w, r, http.StatusForbidden, "forbidden", "Refresh the page and try again.")
		return
	}
	key := r.PathValue("studentKey")
	if _, ok := a.requireStudent(w, r, key); !ok {
		return
	}
	_, _ = a.studentsCol().DeleteOne(r.Context(), bson.M{"_id": key})
	writeJSON(w, r, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) loadProgress(r *http.Request, key string) progressDoc {
	var doc progressDoc
	_ = a.progressCol().FindOne(r.Context(), bson.M{"_id": key}).Decode(&doc)
	if doc.StudentKey == "" {
		doc.StudentKey = key
	}
	if doc.SectionsDone == nil {
		doc.SectionsDone = []string{}
	}
	return doc
}

func (a *App) progressPayload(r *http.Request, key string) map[string]any {
	doc := a.loadProgress(r, key)
	var student studentDoc
	_ = a.studentsCol().FindOne(r.Context(), bson.M{"_id": key}).Decode(&student)
	return map[string]any{
		"student":        student,
		"sectionsDone":   doc.SectionsDone,
		"semesterWorks":  doc.SemesterWorks,
		"outings":        doc.Outings,
		"activityPhotos": doc.ActivityPhotos,
	}
}

func (a *App) getProgress(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("studentKey")
	if _, ok := a.requireStudent(w, r, key); !ok {
		return
	}
	writeJSON(w, r, http.StatusOK, a.progressPayload(r, key))
}

func (a *App) patchSection(w http.ResponseWriter, r *http.Request) {
	if !a.csrfOK(r) {
		writeErr(w, r, http.StatusForbidden, "forbidden", "Refresh the page and try again.")
		return
	}
	var body struct {
		StudentKey string `json:"studentKey"`
		DayID      string `json:"dayId"`
		SectionID  string `json:"sectionId"`
		Completed  bool   `json:"completed"`
	}
	if readJSON(r, &body) != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Check the form and try again.")
		return
	}
	if _, ok := a.requireStudent(w, r, body.StudentKey); !ok {
		return
	}
	id := body.DayID + ":" + body.SectionID
	doc := a.loadProgress(r, body.StudentKey)
	next := make([]string, 0, len(doc.SectionsDone)+1)
	for _, item := range doc.SectionsDone {
		if item != id {
			next = append(next, item)
		}
	}
	if body.Completed {
		next = append(next, id)
	}
	_, err := a.progressCol().UpdateByID(r.Context(), body.StudentKey, bson.M{"$set": bson.M{"sectionsDone": next, "updatedAt": time.Now()}}, options.Update().SetUpsert(true))
	if err != nil {
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "The service is unavailable.")
		return
	}
	writeJSON(w, r, http.StatusOK, a.progressPayload(r, body.StudentKey))
}

func (a *App) putSemester(w http.ResponseWriter, r *http.Request) {
	if !a.csrfOK(r) {
		writeErr(w, r, http.StatusForbidden, "forbidden", "Refresh the page and try again.")
		return
	}
	var body struct {
		StudentKey string         `json:"studentKey"`
		Works      []semesterWork `json:"works"`
	}
	if readJSON(r, &body) != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Check the form and try again.")
		return
	}
	if _, ok := a.requireStudent(w, r, body.StudentKey); !ok {
		return
	}
	_, err := a.progressCol().UpdateByID(r.Context(), body.StudentKey, bson.M{"$set": bson.M{"semesterWorks": body.Works}}, options.Update().SetUpsert(true))
	if err != nil {
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "The service is unavailable.")
		return
	}
	writeJSON(w, r, http.StatusOK, a.progressPayload(r, body.StudentKey))
}

func (a *App) putOutings(w http.ResponseWriter, r *http.Request) {
	if !a.csrfOK(r) {
		writeErr(w, r, http.StatusForbidden, "forbidden", "Refresh the page and try again.")
		return
	}
	var body struct {
		StudentKey string   `json:"studentKey"`
		Year       string   `json:"year"`
		Outings    []outing `json:"outings"`
	}
	if readJSON(r, &body) != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Check the form and try again.")
		return
	}
	if _, ok := a.requireStudent(w, r, body.StudentKey); !ok {
		return
	}
	_, err := a.progressCol().UpdateByID(r.Context(), body.StudentKey, bson.M{"$set": bson.M{"outings": body.Outings, "outingYear": body.Year}}, options.Update().SetUpsert(true))
	if err != nil {
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "The service is unavailable.")
		return
	}
	writeJSON(w, r, http.StatusOK, a.progressPayload(r, body.StudentKey))
}

func (a *App) listTutors(w http.ResponseWriter, r *http.Request) {
	user, ok := a.currentUser(r)
	if !ok || user.Role != "admin" {
		writeErr(w, r, http.StatusForbidden, "forbidden", "Only an admin can register a user.")
		return
	}
	cur, err := a.users().Find(r.Context(), bson.M{"role": "tutor"})
	if err != nil {
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "The service is unavailable.")
		return
	}
	var users []userDoc
	_ = cur.All(r.Context(), &users)
	type row struct {
		ID          string   `json:"id"`
		Email       string   `json:"email"`
		StudentKeys []string `json:"studentKeys"`
	}
	out := make([]row, 0, len(users))
	for _, tutor := range users {
		var assign struct {
			Keys []string `bson:"studentKeys"`
		}
		_ = a.tutorsCol().FindOne(r.Context(), bson.M{"_id": tutor.ID}).Decode(&assign)
		out = append(out, row{ID: tutor.ID, Email: tutor.Email, StudentKeys: assign.Keys})
	}
	writeJSON(w, r, http.StatusOK, map[string]any{"tutors": out})
}

func (a *App) assignTutor(w http.ResponseWriter, r *http.Request) {
	if !a.csrfOK(r) {
		writeErr(w, r, http.StatusForbidden, "forbidden", "Refresh the page and try again.")
		return
	}
	user, ok := a.currentUser(r)
	if !ok || user.Role != "admin" {
		writeErr(w, r, http.StatusForbidden, "forbidden", "Only an admin can register a user.")
		return
	}
	var body struct {
		StudentKeys []string `json:"studentKeys"`
	}
	if readJSON(r, &body) != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Check the form and try again.")
		return
	}
	_, err := a.tutorsCol().UpdateByID(r.Context(), r.PathValue("userId"), bson.M{"$set": bson.M{"studentKeys": body.StudentKeys}}, options.Update().SetUpsert(true))
	if err != nil {
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "The service is unavailable.")
		return
	}
	writeJSON(w, r, http.StatusOK, map[string]bool{"ok": true})
}
