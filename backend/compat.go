package main

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

const (
	roleAdmin       = "admin"
	roleTutor       = "tutor"
	roleStudent     = "student"
	roleCoordinator = "coordinator"
)

// User is the session identity the curriculum handlers receive.
type User struct {
	ID              string
	Email           string
	EmailNormalized string
	Username        string
	DisplayName     string
	Role            string
	Phone           string
	WhatsApp        string
	Nationality     string
	Country         string
	State           string
	City            string
	Municipality    string
	Parish          string
	StudentKey      string
	TutorIDs        []string
}

func userFromDoc(doc userDoc) *User {
	email := strings.ToLower(strings.TrimSpace(doc.Email))
	name := strings.TrimSpace(doc.Username)
	if name == "" {
		name, _, _ = strings.Cut(email, "@")
	}
	return &User{
		ID:              doc.ID,
		Email:           doc.Email,
		EmailNormalized: email,
		Username:        name,
		DisplayName:     name,
		Role:            doc.Role,
		Phone:           doc.Phone,
		WhatsApp:        doc.WhatsApp,
		Nationality:     doc.Nationality,
		Country:         doc.Country,
		State:           doc.State,
		City:            doc.City,
		Municipality:    doc.Municipality,
		Parish:          doc.Parish,
		StudentKey:      normalizeEoschoolCurriculumStudentKey(doc.StudentKey),
		TutorIDs:        doc.TutorIDs,
	}
}

func accountRoleOK(role string) bool {
	return role == roleTutor || role == roleStudent || role == roleCoordinator
}

func (a *App) rejectCoordinatorWrite(w http.ResponseWriter, r *http.Request, user *User) bool {
	if user == nil || user.Role != roleCoordinator {
		return false
	}
	a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
	return true
}

func (a *App) rejectUnlessAdmin(w http.ResponseWriter, r *http.Request, user *User) bool {
	if user != nil && user.Role == roleAdmin {
		return false
	}
	a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
	return true
}

func (a *App) rejectStudentOrCoordinator(w http.ResponseWriter, r *http.Request, user *User) bool {
	if user == nil || (user.Role != roleStudent && user.Role != roleCoordinator) {
		return false
	}
	a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
	return true
}

// DataStore is what the curriculum stores are built from.
type DataStore interface{}

type mongoStore struct {
	db *mongo.Database
}

func (s *mongoStore) ListUsers(ctx context.Context) ([]*User, error) {
	cur, err := s.db.Collection("users").Find(ctx, bson.M{})
	if err != nil {
		return nil, err
	}
	var docs []userDoc
	if err = cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]*User, 0, len(docs))
	for _, d := range docs {
		out = append(out, userFromDoc(d))
	}
	return out, nil
}

func (s *mongoStore) UserByID(ctx context.Context, id string) (*User, error) {
	var doc userDoc
	if err := s.db.Collection("users").FindOne(ctx, bson.M{"_id": id}).Decode(&doc); err != nil {
		return nil, err
	}
	return userFromDoc(doc), nil
}

var safeMessages = map[string]string{
	"invalid_request":   "Revisa el formulario e intenta de nuevo.",
	"unauthorized":      "Inicia sesión para continuar.",
	"forbidden":         "No tienes acceso a este recurso.",
	"csrf_invalid":      "La verificación de seguridad falló. Recarga la página.",
	"conflict":          "Ya existe un registro con esos datos.",
	"payload_too_large": "El archivo es demasiado grande.",
	"image_too_large":   "La imagen es demasiado grande.",
	"invalid_image":     "Usa una imagen JPEG o PNG.",
	"unsupported_media": "Usa una imagen JPEG o PNG.",
	"not_found":         "No encontrado.",
	"internal_error":    "Algo salió mal.",
}

func (a *App) writeSafeError(w http.ResponseWriter, r *http.Request, status int, code string) {
	msg, ok := safeMessages[code]
	if !ok {
		code = "internal_error"
		msg = safeMessages[code]
	}
	writeErr(w, r, status, code, msg)
}

func (a *App) validOrigin(r *http.Request) bool {
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		return origin == a.issuer
	}
	if referer := strings.TrimSpace(r.Header.Get("Referer")); referer != "" {
		parsed, err := url.Parse(referer)
		if err != nil {
			return false
		}
		return parsed.Scheme+"://"+parsed.Host == a.issuer
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")), "same-origin")
}

func (a *App) validCSRF(r *http.Request) bool {
	return a.csrfOK(r)
}

func (a *App) requireUnsafe(w http.ResponseWriter, r *http.Request) bool {
	if !a.validOrigin(r) || !a.validCSRF(r) {
		a.mustLogf(r, "require_unsafe_denied", "origin_ok", a.validOrigin(r))
		a.writeSafeError(w, r, http.StatusForbidden, "csrf_invalid")
		return false
	}
	return true
}

func (a *App) sessionUser(r *http.Request) *User {
	doc, ok := a.currentUser(r)
	if !ok {
		return nil
	}
	return userFromDoc(doc)
}

func (a *App) requireAdminRead(w http.ResponseWriter, r *http.Request) *User {
	user := a.sessionUser(r)
	if user == nil {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return nil
	}
	if user.Role != roleAdmin {
		a.auditEvent(r, "admin_denied", "forbidden", user.ID)
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return nil
	}
	return user
}

// requireHomescoolMaterialsAccess keeps the eduardoos signature; any signed-in
// account may enter, and ownership is decided per student afterwards.
func (a *App) requireHomescoolMaterialsAccess(w http.ResponseWriter, r *http.Request) (*User, []string, bool) {
	user := a.sessionUser(r)
	if user == nil {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return nil, nil, false
	}
	return user, []string{user.ID}, true
}

func (a *App) auditEvent(r *http.Request, kind, status, userID string) {
	log.Printf("audit request_id=%s kind=%s status=%s user_id=%s route=%s", requestID(r), kind, status, userID, r.URL.Path)
}

func (a *App) mustLogf(r *http.Request, msg string, args ...any) {
	if !mustLog {
		return
	}
	log.Println(append([]any{msg, "request_id", requestID(r)}, args...)...)
}
