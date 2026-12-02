package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
)

type eoschoolAccountRow struct {
	UserID      string   `json:"userId"`
	Email       string   `json:"email"`
	Username    string   `json:"username"`
	DisplayName string   `json:"displayName"`
	Role        string   `json:"role"`
	StudentKeys []string `json:"studentKeys"`
	TutorIDs    []string `json:"tutorIds"`
	StudentKey  string   `json:"studentKey"`
}

func (a *App) listEoschoolCurriculumTutorsHandler(w http.ResponseWriter, r *http.Request) {
	admin := a.requireAdminRead(w, r)
	if admin == nil {
		return
	}
	users, err := a.store.ListUsers(r.Context())
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	assignments, err := a.curriculumTutors.ListByOwner(r.Context(), admin.ID)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	byTutor := map[string][]string{}
	for _, asg := range assignments {
		byTutor[asg.TutorUserID] = append(byTutor[asg.TutorUserID], asg.StudentKey)
	}
	rows := make([]eoschoolAccountRow, 0)
	for _, u := range users {
		if u == nil || u.ID == admin.ID || !accountRoleOK(u.Role) {
			continue
		}
		keys := byTutor[u.ID]
		if keys == nil || u.Role != roleTutor {
			keys = []string{}
		}
		tutors := u.TutorIDs
		if tutors == nil || u.Role != roleCoordinator {
			tutors = []string{}
		}
		linked := ""
		if u.Role == roleStudent {
			linked = u.StudentKey
		}
		display := strings.TrimSpace(u.DisplayName)
		if display == "" {
			display = u.Username
		}
		rows = append(rows, eoschoolAccountRow{
			UserID:      u.ID,
			Email:       u.Email,
			Username:    u.Username,
			DisplayName: display,
			Role:        u.Role,
			StudentKeys: keys,
			TutorIDs:    tutors,
			StudentKey:  linked,
		})
	}
	students, err := a.eoschoolCurriculum.ListStudents(r.Context(), admin.ID)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "eoschool_tutors_list", "ok", admin.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"accounts": rows,
		"students": students,
		"ownerId":  admin.ID,
	})
}

func (a *App) putEoschoolCurriculumTutorStudentsHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	admin := a.requireAdminRead(w, r)
	if admin == nil {
		return
	}
	tutorID := strings.TrimSpace(r.PathValue("userId"))
	tutor, err := a.store.UserByID(r.Context(), tutorID)
	if err != nil || tutor == nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	if tutor.Role != roleTutor || tutor.ID == admin.ID {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var body struct {
		StudentKeys []string `json:"studentKeys"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	ownStudents, err := a.eoschoolCurriculum.ListStudents(r.Context(), admin.ID)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	allowed := map[string]struct{}{}
	for _, s := range ownStudents {
		allowed[s.StudentKey] = struct{}{}
	}
	keys := make([]string, 0, len(body.StudentKeys))
	for _, raw := range body.StudentKeys {
		key := normalizeEoschoolCurriculumStudentKey(raw)
		if _, ok := allowed[key]; !ok {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
		keys = append(keys, key)
	}
	if err := a.curriculumTutors.ReplaceTutorStudents(r.Context(), admin.ID, tutor.ID, tutor.EmailNormalized, keys); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "eoschool_tutor_assign", "ok", admin.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"userId":      tutor.ID,
		"email":       tutor.Email,
		"studentKeys": keys,
	})
}

func (a *App) putEoschoolCoordinatorTutorsHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	admin := a.requireAdminRead(w, r)
	if admin == nil {
		return
	}
	coordinatorID := strings.TrimSpace(r.PathValue("userId"))
	coordinator, err := a.store.UserByID(r.Context(), coordinatorID)
	if err != nil || coordinator == nil || coordinator.Role != roleCoordinator {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	var body struct {
		TutorIDs []string `json:"tutorIds"`
	}
	if err = json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	ids := make([]string, 0, len(body.TutorIDs))
	seen := map[string]struct{}{}
	for _, raw := range body.TutorIDs {
		id := strings.TrimSpace(raw)
		if id == "" || id == coordinator.ID {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
		if _, dup := seen[id]; dup {
			continue
		}
		tutor, lookupErr := a.store.UserByID(r.Context(), id)
		if lookupErr != nil || tutor == nil || tutor.Role != roleTutor {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	_, err = a.users().UpdateOne(r.Context(), bson.M{"_id": coordinator.ID}, bson.M{"$set": bson.M{"tutorIds": ids}})
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "eoschool_coordinator_assign", "ok", admin.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"userId":   coordinator.ID,
		"email":    coordinator.Email,
		"tutorIds": ids,
	})
}

func (a *App) putEoschoolStudentLinkHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	admin := a.requireAdminRead(w, r)
	if admin == nil {
		return
	}
	studentID := strings.TrimSpace(r.PathValue("userId"))
	account, err := a.store.UserByID(r.Context(), studentID)
	if err != nil || account == nil || account.Role != roleStudent {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	var body struct {
		StudentKey string `json:"studentKey"`
	}
	if err = json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	key := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	if key == "" || !a.adminOwnsStudent(r.Context(), admin.ID, key) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	_, err = a.users().UpdateOne(r.Context(), bson.M{"_id": account.ID}, bson.M{"$set": bson.M{"studentKey": key}})
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "eoschool_student_link", "ok", admin.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"userId":     account.ID,
		"email":      account.Email,
		"studentKey": key,
	})
}

func (a *App) listCoordinatorTutorsHandler(w http.ResponseWriter, r *http.Request) {
	user := a.sessionUser(r)
	if user == nil {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return
	}
	if user.Role != roleCoordinator {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	rows := make([]map[string]any, 0, len(user.TutorIDs))
	for _, tutorID := range user.TutorIDs {
		tutor, err := a.store.UserByID(r.Context(), tutorID)
		if err != nil || tutor == nil || tutor.Role != roleTutor {
			continue
		}
		assigned, err := a.curriculumTutors.ListByTutor(r.Context(), tutor.ID)
		if err != nil {
			a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
			return
		}
		children := make([]map[string]string, 0, len(assigned))
		for _, asg := range assigned {
			name := asg.StudentKey
			if doc, found, getErr := a.eoschoolCurriculum.Get(r.Context(), asg.OwnerUserID, asg.StudentKey); getErr == nil && found {
				if strings.TrimSpace(doc.DisplayName) != "" {
					name = doc.DisplayName
				}
			}
			children = append(children, map[string]string{
				"studentKey":  asg.StudentKey,
				"displayName": name,
			})
		}
		display := strings.TrimSpace(tutor.DisplayName)
		if display == "" {
			display = tutor.Username
		}
		rows = append(rows, map[string]any{
			"userId":      tutor.ID,
			"displayName": display,
			"email":       tutor.Email,
			"students":    children,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"tutors": rows})
}
