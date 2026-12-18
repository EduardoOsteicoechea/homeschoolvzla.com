package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"golang.org/x/crypto/argon2"
)

const (
	cookieAccess  = "__Host-access"
	cookieRefresh = "__Host-refresh"
	cookieCSRF    = "__Host-csrf"
	accessTTL     = 15 * time.Minute
	refreshTTL    = 30 * 24 * time.Hour
	// Two tabs or two requests can refresh with the same cookie at once; only a later reuse is theft.
	refreshRaceGrace = 30 * time.Second
)

type userDoc struct {
	ID             string          `bson:"_id"`
	Email          string          `bson:"email"`
	Username       string          `bson:"username,omitempty"`
	PasswordHash   string          `bson:"passwordHash"`
	Role           string          `bson:"role"`
	Phone          string          `bson:"phone,omitempty"`
	WhatsApp       string          `bson:"whatsapp,omitempty"`
	Nationality    string          `bson:"nationality,omitempty"`
	Country        string          `bson:"country,omitempty"`
	State          string          `bson:"state,omitempty"`
	City           string          `bson:"city,omitempty"`
	Municipality   string          `bson:"municipality,omitempty"`
	Parish         string          `bson:"parish,omitempty"`
	PhotoObjectKey string          `bson:"photoObjectKey,omitempty"`
	StudentKey     string          `bson:"studentKey,omitempty"`
	TutorIDs       []string        `bson:"tutorIds,omitempty"`
	LastClass      string          `bson:"lastClass,omitempty"`
	Services       map[string]bool `bson:"services,omitempty"`
	Plan           string          `bson:"plan,omitempty"`
	PlanPeriod     string          `bson:"planPeriod,omitempty"`
}

type sessionDoc struct {
	ID         string    `bson:"_id"`
	UserID     string    `bson:"userId"`
	FamilyID   string    `bson:"familyId"`
	TokenHash  string    `bson:"tokenHash"`
	Expires    time.Time `bson:"expires"`
	ReplacedBy string    `bson:"replacedBy,omitempty"`
	ReplacedAt time.Time `bson:"replacedAt,omitempty"`
	Revoked    bool      `bson:"revoked"`
}

func (a *App) users() *mongo.Collection    { return a.db.Collection("users") }
func (a *App) sessions() *mongo.Collection { return a.db.Collection("auth_sessions") }

func (a *App) ensureAdmin(ctx context.Context) error {
	email := a.adminEmail
	password := osGetenv("ADMIN_PASSWORD")
	if email == "" || password == "" {
		return nil
	}
	n, err := a.users().CountDocuments(ctx, bson.M{"email": email})
	if err != nil || n > 0 {
		return err
	}
	_, err = a.users().InsertOne(ctx, userDoc{
		ID:           randomID(16),
		Email:        email,
		PasswordHash: hashPassword(password),
		Role:         "admin",
	})
	return err
}

func osGetenv(key string) string {
	return strings.TrimSpace(getenv(key, ""))
}

func hashPassword(password string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	sum := argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, 32)
	return hex.EncodeToString(salt) + ":" + hex.EncodeToString(sum)
}

func checkPassword(password, stored string) bool {
	saltHex, sumHex, ok := strings.Cut(stored, ":")
	if !ok {
		return false
	}
	salt, err1 := hex.DecodeString(saltHex)
	want, err2 := hex.DecodeString(sumHex)
	if err1 != nil || err2 != nil {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, 32)
	return subtle.ConstantTimeCompare(got, want) == 1
}

func randomID(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (a *App) setCookie(w http.ResponseWriter, name, value string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

func (a *App) clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
}

var csrfIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (a *App) csrfHandler(w http.ResponseWriter, r *http.Request) {
	id := ""
	if c, err := r.Cookie(cookieCSRF); err == nil {
		id = c.Value
	}
	if !csrfIDPattern.MatchString(id) {
		id = randomID(16)
		a.setCookie(w, cookieCSRF, id, 12*time.Hour)
	}
	writeJSON(w, http.StatusOK, map[string]string{"csrf": a.csrfToken(id)})
}

// The token is a signature of the cookie id, so it survives API restarts and needs no stored state.
func (a *App) csrfToken(id string) string {
	mac := hmac.New(sha256.New, a.jwtSecret)
	mac.Write([]byte("csrf|" + id))
	return hex.EncodeToString(mac.Sum(nil))
}

func (a *App) csrfOK(r *http.Request) bool {
	c, err := r.Cookie(cookieCSRF)
	if err != nil || !csrfIDPattern.MatchString(c.Value) {
		return false
	}
	got := r.Header.Get("X-CSRF-Token")
	return hmac.Equal([]byte(a.csrfToken(c.Value)), []byte(got))
}

func (a *App) issue(w http.ResponseWriter, ctx context.Context, user userDoc, family string) error {
	if family == "" {
		family = randomID(16)
	}
	refresh := randomID(16) + randomID(16)
	sid := randomID(16)
	_, err := a.sessions().InsertOne(ctx, sessionDoc{
		ID:        sid,
		UserID:    user.ID,
		FamilyID:  family,
		TokenHash: tokenHash(refresh),
		Expires:   time.Now().Add(refreshTTL),
	})
	if err != nil {
		return err
	}
	access, err := a.sign(user, sid)
	if err != nil {
		return err
	}
	a.setCookie(w, cookieAccess, access, accessTTL)
	a.setCookie(w, cookieRefresh, refresh, refreshTTL)
	return nil
}

func (a *App) sign(user userDoc, sid string) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{
		"iss":  a.issuer,
		"aud":  a.issuer,
		"sub":  user.ID,
		"role": user.Role,
		"sid":  sid,
		"iat":  now.Unix(),
		"exp":  now.Add(accessTTL).Unix(),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(a.jwtSecret)
}

func (a *App) userByID(ctx context.Context, id string) (userDoc, bool) {
	var user userDoc
	if strings.TrimSpace(id) == "" {
		return user, false
	}
	err := a.users().FindOne(ctx, bson.M{"_id": id}).Decode(&user)
	return user, err == nil
}

func (a *App) currentUser(r *http.Request) (userDoc, bool) {
	c, err := r.Cookie(cookieAccess)
	if err != nil {
		return userDoc{}, false
	}
	token, err := jwt.Parse(c.Value, func(t *jwt.Token) (any, error) {
		return a.jwtSecret, nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(a.issuer), jwt.WithAudience(a.issuer))
	if err != nil || !token.Valid {
		return userDoc{}, false
	}
	claims, _ := token.Claims.(jwt.MapClaims)
	var user userDoc
	err = a.users().FindOne(r.Context(), bson.M{"_id": claims["sub"]}).Decode(&user)
	return user, err == nil
}

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	if !a.csrfOK(r) {
		writeErr(w, r, http.StatusForbidden, "forbidden", "Recarga la página e intenta de nuevo.")
		return
	}
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if readJSON(r, &body) != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Revisa el formulario e intenta de nuevo.")
		return
	}
	loginID := strings.ToLower(strings.TrimSpace(body.Email))
	filter := bson.M{"email": loginID}
	if !strings.Contains(loginID, "@") {
		name := validUsername(loginID)
		if name == "" {
			writeErr(w, r, http.StatusUnauthorized, "invalid_credentials", "Revisa el formulario e intenta de nuevo.")
			return
		}
		filter = bson.M{"username": name}
	}
	var user userDoc
	err := a.users().FindOne(r.Context(), filter).Decode(&user)
	if err != nil || !checkPassword(body.Password, user.PasswordHash) {
		writeErr(w, r, http.StatusUnauthorized, "invalid_credentials", "Revisa el formulario e intenta de nuevo.")
		return
	}
	if err = a.issue(w, r.Context(), user, ""); err != nil {
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "El servicio no está disponible.")
		return
	}
	reply := map[string]string{"email": user.Email, "role": user.Role}
	if path, ok := cleanLastClass(user.LastClass); ok {
		reply["lastClass"] = path
	}
	writeJSON(w, http.StatusOK, reply)
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	if !a.csrfOK(r) {
		writeErr(w, r, http.StatusForbidden, "forbidden", "Recarga la página e intenta de nuevo.")
		return
	}
	if c, err := r.Cookie(cookieRefresh); err == nil {
		_, _ = a.sessions().UpdateOne(r.Context(), bson.M{"tokenHash": tokenHash(c.Value)}, bson.M{"$set": bson.M{"revoked": true}})
	}
	a.clearCookie(w, cookieAccess)
	a.clearCookie(w, cookieRefresh)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) refresh(w http.ResponseWriter, r *http.Request) {
	if !a.csrfOK(r) {
		writeErr(w, r, http.StatusForbidden, "forbidden", "Recarga la página e intenta de nuevo.")
		return
	}
	c, err := r.Cookie(cookieRefresh)
	if err != nil {
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Inicia sesión de nuevo.")
		return
	}
	var session sessionDoc
	err = a.sessions().FindOne(r.Context(), bson.M{"tokenHash": tokenHash(c.Value)}).Decode(&session)
	if err != nil || session.Revoked || session.Expires.Before(time.Now()) {
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Inicia sesión de nuevo.")
		return
	}
	if session.ReplacedBy != "" && time.Since(session.ReplacedAt) < refreshRaceGrace {
		writeErr(w, r, http.StatusConflict, "conflict", "La sesión ya se renovó.")
		return
	}
	if session.ReplacedBy != "" {
		_, _ = a.sessions().UpdateMany(r.Context(), bson.M{"familyId": session.FamilyID}, bson.M{"$set": bson.M{"revoked": true}})
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Inicia sesión de nuevo.")
		return
	}
	var user userDoc
	if a.users().FindOne(r.Context(), bson.M{"_id": session.UserID}).Decode(&user) != nil {
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Inicia sesión de nuevo.")
		return
	}
	next := randomID(16)
	_, _ = a.sessions().UpdateOne(r.Context(), bson.M{"_id": session.ID}, bson.M{"$set": bson.M{"replacedBy": next, "replacedAt": time.Now()}})
	if err = a.issue(w, r.Context(), user, session.FamilyID); err != nil {
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "El servicio no está disponible.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *App) me(w http.ResponseWriter, r *http.Request) {
	user, ok := a.currentUser(r)
	if !ok {
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Inicia sesión de nuevo.")
		return
	}
	writeJSON(w, http.StatusOK, profileJSON(user))
}

func validUsername(raw string) string {
	name := strings.ToLower(strings.TrimSpace(raw))
	if len(name) < 3 || len(name) > 32 {
		return ""
	}
	for i, r := range name {
		ok := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-'
		if !ok || (i == 0 && (r == '_' || r == '-')) {
			return ""
		}
	}
	return name
}

func (a *App) register(w http.ResponseWriter, r *http.Request) {
	if !a.csrfOK(r) {
		writeErr(w, r, http.StatusForbidden, "forbidden", "Recarga la página e intenta de nuevo.")
		return
	}
	user, ok := a.currentUser(r)
	if !ok || user.Role != "admin" {
		writeErr(w, r, http.StatusForbidden, "forbidden", "Solo el administrador puede crear cuentas.")
		return
	}
	var body struct {
		Email    string `json:"email"`
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if readJSON(r, &body) != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Revisa el formulario e intenta de nuevo.")
		return
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	username := validUsername(body.Username)
	role := strings.TrimSpace(body.Role)
	if !accountRoleOK(role) || username == "" || len(body.Password) < 8 || len(body.Password) > 128 || !strings.Contains(email, "@") || strings.ContainsAny(email, " \t") {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Revisa el formulario e intenta de nuevo.")
		return
	}
	_, err := a.users().InsertOne(r.Context(), userDoc{
		ID:           randomID(16),
		Email:        email,
		Username:     username,
		PasswordHash: hashPassword(body.Password),
		Role:         role,
	})
	if mongo.IsDuplicateKeyError(err) {
		writeErr(w, r, http.StatusConflict, "conflict", "Revisa el formulario e intenta de nuevo.")
		return
	}
	if err != nil {
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "El servicio no está disponible.")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"email": email, "username": username, "role": role})
}
