package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const androidLogMaxBody = 256 << 10

type androidLogDoc struct {
	UserID string    `bson:"userId"`
	At     time.Time `bson:"at"`
	Client string    `bson:"client,omitempty"`
	Lines  []string  `bson:"lines"`
}

func (a *App) postAndroidLogsHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.sessionUser(r)
	if user == nil {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, androidLogMaxBody+1))
	if err != nil || len(raw) == 0 || len(raw) > androidLogMaxBody {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var body struct {
		Lines  []string `json:"lines"`
		Client string   `json:"client"`
	}
	if err = json.Unmarshal(raw, &body); err != nil || len(body.Lines) == 0 || len(body.Lines) > 800 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	lines := make([]string, 0, len(body.Lines))
	for _, line := range body.Lines {
		clean := compactLogLine(line)
		if clean == "" {
			continue
		}
		lines = append(lines, clean)
	}
	if len(lines) == 0 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	client := "android"
	if strings.TrimSpace(body.Client) == "desktop" {
		client = "desktop"
	}
	_, err = a.db.Collection("android_client_logs").InsertOne(r.Context(), androidLogDoc{
		UserID: user.ID,
		At:     time.Now().UTC(),
		Client: client,
		Lines:  lines,
	})
	if err != nil {
		a.mustLogf(r, "android_logs_insert", "err", "insert_failed")
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "android_logs_upload", "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "lines": len(lines)})
}

func (a *App) getAndroidLogsHandler(w http.ResponseWriter, r *http.Request) {
	user := a.homeworkAPIUser(w, r)
	if user == nil {
		return
	}
	limit := 20
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
		limit = n
	}
	cur, err := a.db.Collection("android_client_logs").Find(
		r.Context(),
		bson.M{},
		options.Find().SetSort(bson.D{{Key: "at", Value: -1}}).SetLimit(int64(limit)),
	)
	if err != nil {
		a.mustLogf(r, "android_logs_find", "err", "find_failed")
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	defer cur.Close(r.Context())
	var docs []androidLogDoc
	if err = cur.All(r.Context(), &docs); err != nil {
		a.mustLogf(r, "android_logs_read", "err", "decode_failed")
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	var b strings.Builder
	for i := len(docs) - 1; i >= 0; i-- {
		doc := docs[i]
		b.WriteString("--- ")
		b.WriteString(doc.UserID)
		b.WriteString(" ")
		if doc.Client != "" {
			b.WriteString(doc.Client)
			b.WriteString(" ")
		}
		b.WriteString(doc.At.UTC().Format(time.RFC3339))
		b.WriteString(" ---\n")
		for _, line := range doc.Lines {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, b.String())
}

func compactLogLine(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r == '\n' || r == '\r' || r == '\t' {
			b.WriteByte(' ')
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
		if b.Len() >= 400 {
			break
		}
	}
	return strings.TrimSpace(b.String())
}
