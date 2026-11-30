package main

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"regexp"
	"runtime/debug"
	"strings"
)

type ctxKey int

const requestIDKey ctxKey = 1

var requestIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]{8,64}$`)

func (a *App) withID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if !requestIDRe.MatchString(id) {
			id = randomID(16)
		}
		w.Header().Set("X-Request-ID", id)
		r = r.WithContext(context.WithValue(r.Context(), requestIDKey, id))
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic request_id=%s route=%s err=%v\n%s", id, r.URL.Path, rec, debug.Stack())
				writeErr(w, r, http.StatusInternalServerError, "internal_error", safeMessages["internal_error"])
			}
		}()
		if mustLog {
			log.Printf("request request_id=%s method=%s route=%s", id, r.Method, r.URL.Path)
		}
		next.ServeHTTP(w, r)
	})
}

func requestID(r *http.Request) string {
	if r != nil {
		if id, ok := r.Context().Value(requestIDKey).(string); ok {
			return id
		}
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeErr(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	route := ""
	if r != nil && r.URL != nil {
		route = r.URL.Path
	}
	if status >= 500 {
		log.Printf("api_error request_id=%s status=%d code=%s route=%s", requestID(r), status, code, route)
	}
	writeJSON(w, status, map[string]string{
		"error":      code,
		"message":    message,
		"request_id": w.Header().Get("X-Request-ID"),
	})
}

func (a *App) postClientEvent(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !a.validOrigin(r) || !a.validCSRF(r) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024))
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var body struct {
		Path   string `json:"path"`
		Status int    `json:"status"`
		Error  string `json:"error"`
	}
	if json.Unmarshal(raw, &body) != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	path := strings.TrimSpace(body.Path)
	code := strings.TrimSpace(body.Error)
	if len(path) > 120 {
		path = path[:120]
	}
	if len(code) > 40 {
		code = code[:40]
	}
	if path == "" || strings.Contains(path, " ") {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	log.Printf("client_event request_id=%s status=%d code=%s path=%s", requestID(r), body.Status, code, path)
	w.WriteHeader(http.StatusNoContent)
}

func readJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}
