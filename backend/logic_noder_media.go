package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func logicNoderImageKey(userID, sessionID, nodeID, token string) string {
	return "app/" + userID + "_logic_" + sessionID + "_" + nodeID + "_" + token + ".webp"
}

func logicNoderImageKeyOK(userID, sessionID, nodeID, key string) bool {
	if !validS3ObjectKey(key) {
		return false
	}
	prefix := "app/" + userID + "_logic_" + sessionID + "_" + nodeID + "_"
	return strings.HasPrefix(key, prefix) && strings.HasSuffix(key, ".webp")
}

func (a *App) logicNoderDiskPath(key string) (string, error) {
	if !validS3ObjectKey(key) || strings.Contains(key, "..") {
		return "", fmt.Errorf("key")
	}
	root := filepath.Clean(a.mediaRoot)
	path := filepath.Clean(filepath.Join(root, filepath.FromSlash(key)))
	if path != root && !strings.HasPrefix(path, root+string(os.PathSeparator)) {
		return "", fmt.Errorf("path")
	}
	return path, nil
}

func (a *App) putLogicNoderBytes(ctx context.Context, key string, body []byte) error {
	if a.s3media != nil {
		return a.s3media.put(ctx, key, body, "image/webp")
	}
	path, err := a.logicNoderDiskPath(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, body, 0o644)
}

func (a *App) getLogicNoderBytes(ctx context.Context, key string) ([]byte, error) {
	if a.s3media != nil {
		return a.s3media.get(ctx, key)
	}
	path, err := a.logicNoderDiskPath(key)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

func (a *App) logicNoderNodeOf(doc *logicNoderSession, nodeID string) *logicNoderNode {
	for i := range doc.Nodes {
		if doc.Nodes[i].ID == nodeID {
			return &doc.Nodes[i]
		}
	}
	return nil
}

func (a *App) postLogicNoderImageHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.logicNoderUser(w, r)
	if user == nil {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, homescoolProgressMaxBytes+4096)
	doc, ok := a.loadOwnedLogicNoder(w, r, user)
	if !ok {
		return
	}
	nodeID := strings.TrimSpace(r.PathValue("node"))
	node := a.logicNoderNodeOf(doc, nodeID)
	if node == nil || node.Kind != "premise" {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if err := r.ParseMultipartForm(homescoolProgressMaxBytes + 4096); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	file, header, err := r.FormFile("image")
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, homescoolProgressMaxBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > homescoolProgressMaxBytes {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	_ = header
	webp, err := classPhotoWebP(raw)
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	key := logicNoderImageKey(user.ID, doc.ID, node.ID, randomID(8))
	if !logicNoderImageKeyOK(user.ID, doc.ID, node.ID, key) {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := a.putLogicNoderBytes(ctx, key, webp); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	for i := range doc.Nodes {
		if doc.Nodes[i].ID == node.ID {
			doc.Nodes[i].ImageKey = key
		}
	}
	_, err = a.logicNoderSessions().UpdateOne(ctx, bson.M{"_id": doc.ID, "userId": user.ID}, bson.M{"$set": bson.M{
		"nodes":     doc.Nodes,
		"updatedAt": time.Now().UTC(),
	}})
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"imageKey": key})
}

func (a *App) getLogicNoderImageHandler(w http.ResponseWriter, r *http.Request) {
	user := a.logicNoderUser(w, r)
	if user == nil {
		return
	}
	doc, ok := a.loadOwnedLogicNoder(w, r, user)
	if !ok {
		return
	}
	nodeID := strings.TrimSpace(r.PathValue("node"))
	node := a.logicNoderNodeOf(doc, nodeID)
	if node == nil || node.ImageKey == "" || !logicNoderImageKeyOK(user.ID, doc.ID, node.ID, node.ImageKey) {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	raw, err := a.getLogicNoderBytes(ctx, node.ImageKey)
	if err != nil || len(raw) == 0 {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	w.Header().Set("Content-Type", "image/webp")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (a *App) postLogicNoderReadHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.logicNoderUser(w, r)
	if user == nil {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, logicNoderMaxBody)
	doc, ok := a.loadOwnedLogicNoder(w, r, user)
	if !ok {
		return
	}
	if err := r.ParseMultipartForm(logicNoderMaxBody); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	text := clipLogicNoderText(r.FormValue("text"), logicNoderMaxText)
	images := [][]byte{}
	if files := r.MultipartForm.File["image"]; len(files) > 0 {
		if len(files) > 2 {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
		for _, header := range files {
			file, err := header.Open()
			if err != nil {
				a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
				return
			}
			raw, err := io.ReadAll(io.LimitReader(file, 2500001))
			file.Close()
			if err != nil || len(raw) == 0 || len(raw) > 2500000 {
				a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
				return
			}
			images = append(images, raw)
		}
	}
	if text != "" && len(images) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"text": text})
		return
	}
	if len(images) == 0 {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Esa nota no tiene texto para leer.")
		return
	}
	system := "Eres el lector de Logic Noder. Transcribe la nota. Copia lo escrito tal como está. Si hay una imagen adjunta, describe lo que muestra y lo que se lee en ella. Forma: {\"text\":\"la nota\"}"
	prompt := "Lee esta nota de Logic Noder y devuelve solo el texto."
	if text != "" {
		prompt += " Texto de teclado: " + text
	}
	raw, err := askReviewImages(r.Context(), "logic-noder-read", system, prompt, images, 500)
	if err != nil {
		a.auditEvent(r, "logic_noder_read", "error", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo leer la nota.")
		return
	}
	var parsed struct {
		Text string `json:"text"`
	}
	if json.Unmarshal([]byte(logicNoderExtractJSON(raw)), &parsed) != nil || strings.TrimSpace(parsed.Text) == "" {
		a.auditEvent(r, "logic_noder_read", "empty", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo leer la nota.")
		return
	}
	_ = doc
	a.auditEvent(r, "logic_noder_read", "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]any{"text": clipLogicNoderText(parsed.Text, logicNoderMaxText)})
}
