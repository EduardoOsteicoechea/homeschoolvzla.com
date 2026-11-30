package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	colAPIKeys      = "api_keys"
	apiKeyPrefix    = "hsv_"
	apiKeyActiveMax = 8
	apiKeyLabelMax  = 60
)

type apiKeyDoc struct {
	ID        string     `bson:"_id"`
	UserID    string     `bson:"userId"`
	Label     string     `bson:"label"`
	Prefix    string     `bson:"prefix"`
	TokenHash string     `bson:"tokenHash"`
	CreatedAt time.Time  `bson:"createdAt"`
	RevokedAt *time.Time `bson:"revokedAt,omitempty"`
}

func (a *App) apiKeys() *mongo.Collection { return a.db.Collection(colAPIKeys) }

func (a *App) requireAdminSession(w http.ResponseWriter, r *http.Request, unsafe bool) *User {
	if unsafe && !a.requireUnsafe(w, r) {
		return nil
	}
	user := a.sessionUser(r)
	if user == nil {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return nil
	}
	if user.Role != roleAdmin {
		a.auditEvent(r, "api_key_denied", "forbidden", user.ID)
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return nil
	}
	return user
}

func (a *App) listAPIKeysHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireAdminSession(w, r, false)
	if user == nil {
		return
	}
	cur, err := a.apiKeys().Find(r.Context(), bson.M{"userId": user.ID}, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}))
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	var docs []apiKeyDoc
	if err = cur.All(r.Context(), &docs); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	keys := make([]map[string]any, 0, len(docs))
	for _, doc := range docs {
		item := map[string]any{
			"id":        doc.ID,
			"label":     doc.Label,
			"prefix":    doc.Prefix,
			"createdAt": doc.CreatedAt,
			"revoked":   doc.RevokedAt != nil,
		}
		if doc.RevokedAt != nil {
			item["revokedAt"] = doc.RevokedAt
		}
		keys = append(keys, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": keys})
}

func (a *App) createAPIKeyHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireAdminSession(w, r, true)
	if user == nil {
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var body struct {
		Label string `json:"label"`
	}
	if err = json.Unmarshal(raw, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	label := strings.TrimSpace(body.Label)
	if label == "" || utf8.RuneCountInString(label) > apiKeyLabelMax {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	active, err := a.apiKeys().CountDocuments(r.Context(), bson.M{"userId": user.ID, "revokedAt": bson.M{"$exists": false}})
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if active >= apiKeyActiveMax {
		writeErr(w, r, http.StatusConflict, "conflict", "Revoca una clave antes de crear otra.")
		return
	}
	token := apiKeyPrefix + randomID(24)
	now := time.Now().UTC()
	doc := apiKeyDoc{
		ID:        randomID(16),
		UserID:    user.ID,
		Label:     label,
		Prefix:    token[:12],
		TokenHash: tokenHash(token),
		CreatedAt: now,
	}
	if _, err = a.apiKeys().InsertOne(r.Context(), doc); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "api_key_create", "ok", user.ID)
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":        doc.ID,
		"label":     doc.Label,
		"prefix":    doc.Prefix,
		"token":     token,
		"createdAt": doc.CreatedAt,
	})
}

func (a *App) revokeAPIKeyHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireAdminSession(w, r, true)
	if user == nil {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" || len(id) > 64 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	now := time.Now().UTC()
	res, err := a.apiKeys().UpdateOne(r.Context(), bson.M{"_id": id, "userId": user.ID, "revokedAt": bson.M{"$exists": false}}, bson.M{"$set": bson.M{"revokedAt": now}})
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if res.MatchedCount == 0 {
		var existing apiKeyDoc
		err = a.apiKeys().FindOne(r.Context(), bson.M{"_id": id, "userId": user.ID}).Decode(&existing)
		if err != nil {
			a.writeSafeError(w, r, http.StatusNotFound, "not_found")
			return
		}
	}
	a.auditEvent(r, "api_key_revoke", "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "revoked": true})
}
