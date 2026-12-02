package main

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func (a *App) passwordResets() *mongo.Collection {
	return a.db.Collection("password_resets")
}

func (a *App) sendPasswordReset(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	admin := a.requireAdminRead(w, r)
	if admin == nil {
		return
	}
	var body struct {
		UserID string `json:"userId"`
	}
	if readJSON(r, &body) != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Revisa el formulario e intenta de nuevo.")
		return
	}
	account, err := a.store.UserByID(r.Context(), strings.TrimSpace(body.UserID))
	if err != nil || account == nil || !accountRoleOK(account.Role) {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	email := strings.ToLower(strings.TrimSpace(account.Email))
	if !strings.Contains(email, "@") {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Esa cuenta no tiene correo.")
		return
	}
	token := randomID(32)
	expires := time.Now().UTC().Add(15 * time.Minute)
	_, _ = a.passwordResets().UpdateMany(r.Context(), bson.M{"userId": account.ID, "used": false}, bson.M{"$set": bson.M{"used": true}})
	_, err = a.passwordResets().InsertOne(r.Context(), bson.M{
		"_id":     tokenHash(token),
		"userId":  account.ID,
		"expires": expires,
		"used":    false,
	})
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	link := strings.TrimRight(a.issuer, "/") + "/app/recuperar?token=" + url.QueryEscape(token)
	text := "Para elegir una contraseña nueva, abre este enlace. Caduca en 15 minutos.\n\n" + link + "\n"
	if err = sendPlainMail(email, "Contraseña de Homeschool", text); err != nil {
		_, _ = a.passwordResets().DeleteOne(r.Context(), bson.M{"_id": tokenHash(token)})
		if errors.Is(err, errMailOff) {
			writeErr(w, r, http.StatusServiceUnavailable, "internal_error", "El correo de recuperación no está configurado.")
			return
		}
		writeErr(w, r, http.StatusBadGateway, "internal_error", "No se pudo enviar el correo.")
		return
	}
	a.auditEvent(r, "password_reset_send", "ok", account.ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) confirmPasswordReset(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	var body struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if readJSON(r, &body) != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Revisa el formulario e intenta de nuevo.")
		return
	}
	if len(body.Password) < 8 || len(body.Password) > 128 || strings.TrimSpace(body.Token) == "" {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "La contraseña tiene que tener de 8 a 128 caracteres.")
		return
	}
	var doc struct {
		UserID  string    `bson:"userId"`
		Expires time.Time `bson:"expires"`
		Used    bool      `bson:"used"`
	}
	err := a.passwordResets().FindOne(r.Context(), bson.M{"_id": tokenHash(body.Token)}).Decode(&doc)
	if err != nil || doc.Used || time.Now().UTC().After(doc.Expires) || doc.UserID == "" {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "El enlace no sirve. Pide otro correo.")
		return
	}
	res, err := a.users().UpdateOne(r.Context(), bson.M{"_id": doc.UserID}, bson.M{"$set": bson.M{"passwordHash": hashPassword(body.Password)}})
	if err != nil || res.MatchedCount == 0 {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "El enlace no sirve. Pide otro correo.")
		return
	}
	_, _ = a.passwordResets().UpdateOne(r.Context(), bson.M{"_id": tokenHash(body.Token)}, bson.M{"$set": bson.M{"used": true}})
	_, _ = a.sessions().UpdateMany(r.Context(), bson.M{"userId": doc.UserID, "revoked": false}, bson.M{"$set": bson.M{"revoked": true}})
	a.auditEvent(r, "password_reset_confirm", "ok", doc.UserID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
