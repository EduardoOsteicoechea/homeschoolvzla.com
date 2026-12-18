package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

type eoschoolAccountRow struct {
	UserID       string          `json:"userId"`
	Email        string          `json:"email"`
	Username     string          `json:"username"`
	DisplayName  string          `json:"displayName"`
	Role         string          `json:"role"`
	StudentKeys  []string        `json:"studentKeys"`
	TutorIDs     []string        `json:"tutorIds"`
	StudentKey   string          `json:"studentKey"`
	Phone        string          `json:"phone"`
	WhatsApp     string          `json:"whatsapp"`
	Nationality  string          `json:"nationality"`
	Country      string          `json:"country"`
	State        string          `json:"state"`
	City         string          `json:"city"`
	Municipality string          `json:"municipality"`
	Parish       string          `json:"parish"`
	Plan         string          `json:"plan,omitempty"`
	Services     map[string]bool `json:"services,omitempty"`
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
		row := eoschoolAccountRow{
			UserID:       u.ID,
			Email:        u.Email,
			Username:     u.Username,
			DisplayName:  display,
			Role:         u.Role,
			StudentKeys:  keys,
			TutorIDs:     tutors,
			StudentKey:   linked,
			Phone:        u.Phone,
			WhatsApp:     u.WhatsApp,
			Nationality:  u.Nationality,
			Country:      u.Country,
			State:        u.State,
			City:         u.City,
			Municipality: u.Municipality,
			Parish:       u.Parish,
		}
		var doc userDoc
		if a.users().FindOne(r.Context(), bson.M{"_id": u.ID}).Decode(&doc) == nil {
			row.Plan = doc.Plan
			row.Services = normalizeServices(doc.Services)
		}
		rows = append(rows, row)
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

func (a *App) patchEoschoolAccountHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	admin := a.requireAdminRead(w, r)
	if admin == nil {
		return
	}
	accountID := strings.TrimSpace(r.PathValue("userId"))
	account, err := a.store.UserByID(r.Context(), accountID)
	if err != nil || account == nil || !accountRoleOK(account.Role) || account.ID == admin.ID {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	var body struct {
		Username     string `json:"username"`
		Phone        string `json:"phone"`
		WhatsApp     string `json:"whatsapp"`
		Nationality  string `json:"nationality"`
		Country      string `json:"country"`
		State        string `json:"state"`
		City         string `json:"city"`
		Municipality string `json:"municipality"`
		Parish       string `json:"parish"`
	}
	if err = json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	username := validUsername(body.Username)
	if username == "" {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Revisa el usuario e intenta de nuevo.")
		return
	}
	phone, err := cleanContact(body.Phone)
	if err != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Revisa el teléfono e intenta de nuevo.")
		return
	}
	whatsapp, err := cleanContact(body.WhatsApp)
	if err != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Revisa el WhatsApp e intenta de nuevo.")
		return
	}
	place, okPlace := cleanPlace(accountPlace{
		Nationality:  body.Nationality,
		Country:      body.Country,
		State:        body.State,
		City:         body.City,
		Municipality: body.Municipality,
		Parish:       body.Parish,
	})
	if !okPlace {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Revisa el lugar e intenta de nuevo.")
		return
	}
	var other userDoc
	err = a.users().FindOne(r.Context(), bson.M{"username": username, "_id": bson.M{"$ne": account.ID}}).Decode(&other)
	if err == nil {
		writeErr(w, r, http.StatusConflict, "conflict", "Ese usuario ya está en uso.")
		return
	}
	if err != mongo.ErrNoDocuments {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	set := bson.M{
		"username": username,
		"phone":    phone,
		"whatsapp": whatsapp,
	}
	for key, value := range placeBSON(place) {
		set[key] = value
	}
	_, err = a.users().UpdateOne(r.Context(), bson.M{"_id": account.ID}, bson.M{"$set": set})
	if mongo.IsDuplicateKeyError(err) {
		writeErr(w, r, http.StatusConflict, "conflict", "Ese usuario ya está en uso.")
		return
	}
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "eoschool_account_update", "ok", admin.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"userId":       account.ID,
		"email":        account.Email,
		"username":     username,
		"displayName":  username,
		"phone":        phone,
		"whatsapp":     whatsapp,
		"nationality":  place.Nationality,
		"country":      place.Country,
		"state":        place.State,
		"city":         place.City,
		"municipality": place.Municipality,
		"parish":       place.Parish,
	})
}

func (a *App) putEoschoolChildAccountHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	admin := a.requireAdminRead(w, r)
	if admin == nil {
		return
	}
	key := normalizeEoschoolCurriculumStudentKey(r.PathValue("studentKey"))
	if key == "" || !a.adminOwnsStudent(r.Context(), admin.ID, key) {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	var body struct {
		FirstName    string `json:"firstName"`
		LastName     string `json:"lastName"`
		Grade        string `json:"grade"`
		Email        string `json:"email"`
		Username     string `json:"username"`
		Password     string `json:"password"`
		Phone        string `json:"phone"`
		WhatsApp     string `json:"whatsapp"`
		Nationality  string `json:"nationality"`
		Country      string `json:"country"`
		State        string `json:"state"`
		City         string `json:"city"`
		Municipality string `json:"municipality"`
		Parish       string `json:"parish"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	username := validUsername(body.Username)
	phone, err := cleanContact(body.Phone)
	if err != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Revisa el teléfono e intenta de nuevo.")
		return
	}
	whatsapp, err := cleanContact(body.WhatsApp)
	if err != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Revisa el WhatsApp e intenta de nuevo.")
		return
	}
	place, okPlace := cleanPlace(accountPlace{
		Nationality:  body.Nationality,
		Country:      body.Country,
		State:        body.State,
		City:         body.City,
		Municipality: body.Municipality,
		Parish:       body.Parish,
	})
	if !okPlace {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Revisa el lugar e intenta de nuevo.")
		return
	}
	if strings.TrimSpace(body.Username) != "" && username == "" {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "El usuario solo lleva letras minúsculas, números, guion o guion bajo, de 3 a 32 caracteres.")
		return
	}
	if strings.TrimSpace(body.Email) != "" && (!strings.Contains(email, "@") || strings.ContainsAny(email, " \t") || len(email) > 200) {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Revisa el correo e intenta de nuevo.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	updated, err := a.eoschoolCurriculum.SaveStudentProfile(ctx, admin.ID, key, body.FirstName, body.LastName, body.Grade)
	if err != nil {
		if writeIfTimedOut(w, r, err) {
			return
		}
		if errors.Is(err, errEoschoolCurriculumStudentNotFound) {
			a.writeSafeError(w, r, http.StatusNotFound, "not_found")
			return
		}
		writeErr(w, r, http.StatusBadRequest, "invalid_request", studentProfileMessage(err))
		return
	}
	password := body.Password
	var existing userDoc
	err = a.users().FindOne(ctx, bson.M{"role": roleStudent, "studentKey": key}).Decode(&existing)
	creating := err == mongo.ErrNoDocuments
	if err != nil && !creating {
		if writeIfTimedOut(w, r, err) {
			return
		}
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	accountEmpty := username == "" && email == "" && password == "" && phone == "" && whatsapp == "" && place.Nationality == "" && place.Country == "" && place.State == "" && place.City == "" && place.Municipality == "" && place.Parish == ""
	if creating && accountEmpty {
		writeJSON(w, http.StatusOK, map[string]any{"student": updated.studentView()})
		return
	}
	if username == "" || !strings.Contains(email, "@") || strings.ContainsAny(email, " \t") || len(email) > 200 {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "El usuario solo lleva letras minúsculas, números, guion o guion bajo. El correo tiene que ser válido.")
		return
	}
	if creating && (len(password) < 8 || len(password) > 128) {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Escribe la contraseña inicial, de 8 a 128 caracteres.")
		return
	}
	selfID := existing.ID
	var other userDoc
	err = a.users().FindOne(ctx, bson.M{"username": username, "_id": bson.M{"$ne": selfID}}).Decode(&other)
	if err == nil {
		writeErr(w, r, http.StatusConflict, "conflict", "Ese usuario ya está en uso.")
		return
	}
	if err != mongo.ErrNoDocuments {
		if writeIfTimedOut(w, r, err) {
			return
		}
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	err = a.users().FindOne(ctx, bson.M{"email": email, "_id": bson.M{"$ne": selfID}}).Decode(&other)
	if err == nil {
		writeErr(w, r, http.StatusConflict, "conflict", "Ese correo ya está en uso.")
		return
	}
	if err != mongo.ErrNoDocuments {
		if writeIfTimedOut(w, r, err) {
			return
		}
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	set := bson.M{
		"email":    email,
		"username": username,
		"phone":    phone,
		"whatsapp": whatsapp,
	}
	for field, value := range placeBSON(place) {
		set[field] = value
	}
	userID := selfID
	if creating {
		userID = randomID(16)
		doc := userDoc{
			ID:           userID,
			Email:        email,
			Username:     username,
			PasswordHash: hashPassword(password),
			Role:         roleStudent,
			Phone:        phone,
			WhatsApp:     whatsapp,
			Nationality:  place.Nationality,
			Country:      place.Country,
			State:        place.State,
			City:         place.City,
			Municipality: place.Municipality,
			Parish:       place.Parish,
			StudentKey:   key,
		}
		_, err = a.users().InsertOne(ctx, doc)
	} else {
		_, err = a.users().UpdateOne(ctx, bson.M{"_id": userID}, bson.M{"$set": set})
	}
	if writeIfTimedOut(w, r, err) {
		return
	}
	if mongo.IsDuplicateKeyError(err) {
		writeErr(w, r, http.StatusConflict, "conflict", "Ese correo o usuario ya está en uso.")
		return
	}
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "eoschool_child_account", "ok", admin.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"student":      updated.studentView(),
		"userId":       userID,
		"email":        email,
		"username":     username,
		"displayName":  username,
		"role":         roleStudent,
		"studentKey":   key,
		"studentKeys":  []string{},
		"tutorIds":     []string{},
		"phone":        phone,
		"whatsapp":     whatsapp,
		"nationality":  place.Nationality,
		"country":      place.Country,
		"state":        place.State,
		"city":         place.City,
		"municipality": place.Municipality,
		"parish":       place.Parish,
	})
}

func writeIfTimedOut(w http.ResponseWriter, r *http.Request, err error) bool {
	if !errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	writeErr(w, r, http.StatusGatewayTimeout, "internal_error", "El guardado tardó demasiado. Intenta de nuevo.")
	return true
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
