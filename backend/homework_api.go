package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
	"go.mongodb.org/mongo-driver/bson"
)

func (a *App) homeworkAPIUser(w http.ResponseWriter, r *http.Request) *User {
	secret := strings.TrimSpace(os.Getenv("HOMESCHOOL_API_KEY"))
	got := bearerToken(r)
	if secret == "" || len(secret) < 16 || len(got) != len(secret) || subtle.ConstantTimeCompare([]byte(got), []byte(secret)) != 1 {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return nil
	}
	user, err := a.adminActor(r.Context())
	if err != nil || user == nil || user.Role != roleAdmin {
		a.mustLogf(r, "homework.api.admin_missing")
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return nil
	}
	return user
}

func bearerToken(r *http.Request) string {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	const prefix = "Bearer "
	if len(h) < len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(h[len(prefix):])
}

func (a *App) adminActor(ctx context.Context) (*User, error) {
	var doc userDoc
	err := a.users().FindOne(ctx, bson.M{"email": a.adminEmail}).Decode(&doc)
	if err != nil {
		err = a.users().FindOne(ctx, bson.M{"role": roleAdmin}).Decode(&doc)
	}
	if err != nil {
		return nil, err
	}
	return userFromDoc(doc), nil
}

func (a *App) getHomeworkTasksHandler(w http.ResponseWriter, r *http.Request) {
	user := a.homeworkAPIUser(w, r)
	if user == nil {
		return
	}
	askedStudent := strings.TrimSpace(r.URL.Query().Get("studentKey"))
	filter := normalizeEoschoolCurriculumStudentKey(askedStudent)
	dayFilter := strings.TrimSpace(r.URL.Query().Get("dayId"))
	sectionFilter := strings.TrimSpace(r.URL.Query().Get("sectionId"))
	students, err := a.listEoschoolCurriculumStudentsVisible(r.Context(), user)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	tasks := make([]map[string]any, 0)
	for _, student := range students {
		if askedStudent != "" && student.StudentKey != filter {
			continue
		}
		ownerID, found, err := a.resolveEoschoolCurriculumOwner(r.Context(), user, student.StudentKey)
		if err != nil || !found {
			continue
		}
		doc, found, err := a.eoschoolCurriculum.Get(r.Context(), ownerID, student.StudentKey)
		if err != nil || !found {
			continue
		}
		keys := map[string]struct{}{}
		for key := range doc.ActivityPhotoList {
			keys[key] = struct{}{}
		}
		for key := range doc.ActivityPhotos {
			keys[key] = struct{}{}
		}
		ordered := make([]string, 0, len(keys))
		for key := range keys {
			ordered = append(ordered, key)
		}
		sort.Strings(ordered)
		for _, key := range ordered {
			dayID, sectionID, ok := strings.Cut(key, ":")
			if !ok || !eoschoolCurriculumDayID.MatchString(dayID) || !eoschoolCurriculumSectionIDs[sectionID] {
				continue
			}
			if dayFilter != "" && dayID != dayFilter {
				continue
			}
			if sectionFilter != "" && sectionID != sectionFilter {
				continue
			}
			names := eoschoolActivityPhotoNames(doc, key)
			if len(names) == 0 {
				continue
			}
			planDay, _ := strconv.Atoi(strings.TrimPrefix(dayID, "d"))
			sheet, _ := pdf.ReviewSheetText(planDay, sectionID)
			photos := make([]map[string]string, 0, len(names))
			for _, name := range names {
				q := url.Values{}
				q.Set("studentKey", student.StudentKey)
				q.Set("dayId", dayID)
				q.Set("sectionId", sectionID)
				q.Set("name", name)
				photos = append(photos, map[string]string{
					"name": name,
					"path": "/api/v1/homework/photo?" + q.Encode(),
				})
			}
			tasks = append(tasks, map[string]any{
				"studentKey": student.StudentKey,
				"dayId":      dayID,
				"planDay":    planDay,
				"sectionId":  sectionID,
				"questions":  pdf.SheetQuestions(sheet),
				"photos":     photos,
			})
		}
	}
	a.mustLogf(r, "homework.api.tasks", "n", len(tasks))
	writeJSON(w, http.StatusOK, map[string]any{"tasks": tasks})
}

func (a *App) getHomeworkPhotoHandler(w http.ResponseWriter, r *http.Request) {
	user := a.homeworkAPIUser(w, r)
	if user == nil {
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	dayID := strings.TrimSpace(r.URL.Query().Get("dayId"))
	sectionID := strings.TrimSpace(r.URL.Query().Get("sectionId"))
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if !validateEoschoolCurriculumSectionToggle(dayID, sectionID) || !validEoschoolActivityPhotoName(name) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	ownerID, found, err := a.resolveEoschoolCurriculumOwner(r.Context(), user, studentKey)
	if err != nil || !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	doc, found, err := a.eoschoolCurriculum.Get(r.Context(), ownerID, studentKey)
	if err != nil || !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	allowed := false
	for _, item := range eoschoolActivityPhotoNames(doc, eoschoolCurriculumSectionKey(dayID, sectionID)) {
		if item == name {
			allowed = true
			break
		}
	}
	if !allowed {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	f, info, err := a.curriculumMaterialsFS.open(ownerID, studentKey, dayID, sectionID, name)
	if err != nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "image/webp")
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

func (a *App) putHomeworkReviewHandler(w http.ResponseWriter, r *http.Request) {
	user := a.homeworkAPIUser(w, r)
	if user == nil {
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var body struct {
		StudentKey string       `json:"studentKey"`
		PlanDay    int          `json:"planDay"`
		Section    string       `json:"section"`
		Summary    string       `json:"summary"`
		Items      []reviewItem `json:"items"`
	}
	if err = json.Unmarshal(raw, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	section := strings.TrimSpace(body.Section)
	if body.PlanDay < 1 || body.PlanDay > 200 || !eoschoolCurriculumSectionIDs[section] {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, ok := pdf.ReviewSheetText(body.PlanDay, section); !ok {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	read, err := parseReviewRead(string(mustReviewJSON(body.Summary, body.Items)))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	ownerID, found, err := a.resolveEoschoolCurriculumOwner(r.Context(), user, studentKey)
	if err != nil || !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	a.writeHomeworkReview(w, r, user, ownerID, studentKey, body.PlanDay, section, read)
}

func mustReviewJSON(summary string, items []reviewItem) []byte {
	raw, err := json.Marshal(reviewRead{Summary: summary, Items: items})
	if err != nil {
		return []byte("{}")
	}
	return raw
}
