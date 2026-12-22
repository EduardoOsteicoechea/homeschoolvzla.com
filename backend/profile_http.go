package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func cleanContact(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if len(s) > 20 {
		return "", errAvatarInvalid
	}
	digits := 0
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '+' || r == ' ' || r == '-':
		default:
			return "", errAvatarInvalid
		}
	}
	if digits < 7 || digits > 15 {
		return "", errAvatarInvalid
	}
	if strings.Count(s, "+") > 1 || (strings.Contains(s, "+") && !strings.HasPrefix(s, "+")) {
		return "", errAvatarInvalid
	}
	return s, nil
}

func (a *App) patchProfile(w http.ResponseWriter, r *http.Request) {
	if !a.csrfOK(r) {
		writeErr(w, r, http.StatusForbidden, "forbidden", "Recarga la página e intenta de nuevo.")
		return
	}
	user, ok := a.currentUser(r)
	if !ok {
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Inicia sesión de nuevo.")
		return
	}
	if user.Role == roleStudent {
		writeErr(w, r, http.StatusForbidden, "forbidden", "No puedes editar tu perfil.")
		return
	}
	var body struct {
		Phone        string `json:"phone"`
		WhatsApp     string `json:"whatsapp"`
		Nationality  string `json:"nationality"`
		Country      string `json:"country"`
		State        string `json:"state"`
		City         string `json:"city"`
		Municipality string `json:"municipality"`
		Parish       string `json:"parish"`
	}
	if readJSON(r, &body) != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Revisa el formulario e intenta de nuevo.")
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
	set := bson.M{
		"phone":    phone,
		"whatsapp": whatsapp,
	}
	for key, value := range placeBSON(place) {
		set[key] = value
	}
	_, err = a.users().UpdateOne(r.Context(), bson.M{"_id": user.ID}, bson.M{"$set": set})
	if err != nil {
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "El servicio no está disponible.")
		return
	}
	user.Phone = phone
	user.WhatsApp = whatsapp
	user.Nationality = place.Nationality
	user.Country = place.Country
	user.State = place.State
	user.City = place.City
	user.Municipality = place.Municipality
	user.Parish = place.Parish
	a.auditEvent(r, "profile_update", "ok", user.ID)
	writeJSON(w, http.StatusOK, profileJSON(user))
}

func (a *App) postProfilePhoto(w http.ResponseWriter, r *http.Request) {
	if !a.csrfOK(r) {
		writeErr(w, r, http.StatusForbidden, "forbidden", "Recarga la página e intenta de nuevo.")
		return
	}
	user, ok := a.currentUser(r)
	if !ok {
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Inicia sesión de nuevo.")
		return
	}
	if user.Role == roleStudent {
		writeErr(w, r, http.StatusForbidden, "forbidden", "No puedes editar tu perfil.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, eoschoolCurriculumStudentMaxPhoto+1<<20)
	if err := r.ParseMultipartForm(eoschoolCurriculumStudentMaxPhoto + 1<<20); err != nil {
		writeErr(w, r, http.StatusRequestEntityTooLarge, "payload_too_large", "La foto es demasiado grande.")
		return
	}
	file, header, err := r.FormFile("photo")
	if err != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Elige una foto.")
		return
	}
	defer file.Close()
	if header != nil && strings.Contains(header.Filename, "..") {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Revisa el formulario e intenta de nuevo.")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, eoschoolCurriculumStudentMaxPhoto+1))
	if err != nil || int64(len(data)) > eoschoolCurriculumStudentMaxPhoto {
		writeErr(w, r, http.StatusRequestEntityTooLarge, "payload_too_large", "La foto es demasiado grande.")
		return
	}
	kind, prepared, prepErr := prepareEoschoolStudentPhoto(data)
	if prepErr != nil {
		writeErr(w, r, http.StatusBadRequest, "unsupported_media", "La foto tiene que ser JPEG, PNG o WebP.")
		return
	}
	sessionUser := userFromDoc(user)
	objectKey, putErr := a.putUserProfilePhoto(r.Context(), sessionUser, prepared)
	if putErr != nil {
		a.mustLogf(r, "profile.photo.put_err", "err", "s3_put_failed")
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo guardar la foto.")
		return
	}
	_, err = a.users().UpdateOne(r.Context(), bson.M{"_id": user.ID}, bson.M{"$set": bson.M{
		"photoObjectKey": objectKey,
	}})
	if err != nil {
		_ = a.deleteProfilePhoto(r.Context(), objectKey)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo guardar la foto.")
		return
	}
	user.PhotoObjectKey = objectKey
	a.auditEvent(r, "profile_photo", "ok", user.ID)
	body := profileJSON(user)
	body["contentType"] = kind.mime
	writeJSON(w, http.StatusOK, body)
}

func (a *App) getProfilePhoto(w http.ResponseWriter, r *http.Request) {
	user, ok := a.currentUser(r)
	if !ok {
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Inicia sesión de nuevo.")
		return
	}
	if !validS3ObjectKey(user.PhotoObjectKey) {
		writeErr(w, r, http.StatusNotFound, "not_found", "Todavía no hay foto.")
		return
	}
	body, err := a.readProfilePhoto(r.Context(), user.PhotoObjectKey)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeErr(w, r, http.StatusNotFound, "not_found", "Todavía no hay foto.")
			return
		}
		a.mustLogf(r, "profile.photo.get_err", "err", "s3_get_failed")
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo leer la foto.")
		return
	}
	w.Header().Set("Content-Type", "image/webp")
	w.Header().Set("Cache-Control", "private, max-age=300")
	http.ServeContent(w, r, "photo.webp", time.Time{}, bytes.NewReader(body))
}

func cleanLastClass(raw string) (string, bool) {
	path := strings.TrimSpace(raw)
	if path == "" || len(path) > 180 || strings.Contains(path, "..") || strings.ContainsAny(path, "?#\\ ") {
		return "", false
	}
	if path == "/app/v2/clases" {
		return path, true
	}
	const prefix = "/app/clases/"
	if !strings.HasPrefix(path, prefix) {
		return "", false
	}
	parts := strings.Split(strings.TrimPrefix(path, prefix), "/")
	if len(parts) < 1 || len(parts) > 5 {
		return "", false
	}
	for _, part := range parts {
		if part == "" || part == "." || strings.ContainsAny(part, "<>\"%") {
			return "", false
		}
	}
	return path, true
}

func (a *App) putLastClass(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user, ok := a.currentUser(r)
	if !ok {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return
	}
	var body struct {
		Path string `json:"path"`
	}
	if readJSON(r, &body) != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Revisa la clase e intenta de nuevo.")
		return
	}
	path, okPath := cleanLastClass(body.Path)
	if !okPath {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Revisa la clase e intenta de nuevo.")
		return
	}
	if user.Role == roleStudent && strings.HasPrefix(path, "/app/clases/") {
		parts := strings.Split(strings.TrimPrefix(path, "/app/clases/"), "/")
		if normalizeEoschoolCurriculumStudentKey(parts[0]) != normalizeEoschoolCurriculumStudentKey(user.StudentKey) {
			a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
			return
		}
	}
	_, err := a.users().UpdateOne(r.Context(), bson.M{"_id": user.ID}, bson.M{"$set": bson.M{"lastClass": path}})
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"lastClass": path})
}

func profileJSON(user userDoc) map[string]any {
	body := map[string]any{
		"id":           user.ID,
		"email":        user.Email,
		"username":     user.Username,
		"role":         user.Role,
		"phone":        user.Phone,
		"whatsapp":     user.WhatsApp,
		"nationality":  user.Nationality,
		"country":      user.Country,
		"state":        user.State,
		"city":         user.City,
		"municipality": user.Municipality,
		"parish":       user.Parish,
	}
	if path, ok := cleanLastClass(user.LastClass); ok {
		body["lastClass"] = path
	}
	if validS3ObjectKey(user.PhotoObjectKey) {
		body["photoUrl"] = "/api/auth/profile/photo"
		body["photoObjectKey"] = user.PhotoObjectKey
	}
	return body
}
