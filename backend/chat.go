package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

const chatSystem = "Eres el asistente de Homeschool. Respondes en español, en frases cortas y claras. Explicas cada palabra nueva. No uses voz de bebé ni emojis. Sigues lo que ya se dijo en esta conversación."

func (a *App) postScribeToken(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.sessionUser(r)
	if user == nil {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return
	}
	key := strings.TrimSpace(os.Getenv("ELEVEN_LABS_API_KEY"))
	if key == "" {
		a.auditEvent(r, "scribe_token", "missing", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "El audio a texto no está listo.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.elevenlabs.io/v1/single-use-token/realtime_scribe?max_session_duration_seconds=600", nil)
	if err != nil {
		a.auditEvent(r, "scribe_token", "error", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo abrir el audio a texto.")
		return
	}
	req.Header.Set("xi-api-key", key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.auditEvent(r, "scribe_token", "error", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo abrir el audio a texto.")
		return
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		a.auditEvent(r, "scribe_token", "denied", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo abrir el audio a texto.")
		return
	}
	var parsed struct {
		Token string `json:"token"`
	}
	if json.Unmarshal(raw, &parsed) != nil || strings.TrimSpace(parsed.Token) == "" {
		a.auditEvent(r, "scribe_token", "empty", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo abrir el audio a texto.")
		return
	}
	a.auditEvent(r, "scribe_token", "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]string{"token": parsed.Token})
}

func (a *App) postChat(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.sessionUser(r)
	if user == nil {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return
	}
	var body struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	if readJSON(r, &body) != nil || len(body.Messages) == 0 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	turns := body.Messages
	if len(turns) > 16 {
		turns = turns[len(turns)-16:]
	}
	messages := make([]map[string]string, 0, len(turns)+1)
	messages = append(messages, map[string]string{"role": "system", "content": chatSystem})
	for _, turn := range turns {
		role := strings.TrimSpace(turn.Role)
		if role != "user" && role != "assistant" {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
		content := strings.TrimSpace(turn.Content)
		if content == "" || utf8.RuneCountInString(content) > 4000 {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
		messages = append(messages, map[string]string{"role": role, "content": content})
	}
	if messages[len(messages)-1]["role"] != "user" {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	text, err := askChat(r.Context(), messages)
	if err != nil {
		a.auditEvent(r, "chat", "error", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo responder.")
		return
	}
	a.auditEvent(r, "chat", "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]string{"text": text})
}

func askChat(ctx context.Context, messages []map[string]string) (string, error) {
	key := strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY"))
	if key == "" {
		return "", errReviewEmpty
	}
	model := strings.TrimSpace(os.Getenv("DEEPSEEK_CHAT_MODEL"))
	if model == "" {
		model = "deepseek-chat"
	}
	payload := map[string]any{
		"model":            model,
		"messages":         messages,
		"max_tokens":       800,
		"temperature":      0.3,
		"thinking":         map[string]string{"type": "disabled"},
		"reasoning_effort": "none",
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, deepSeekBase()+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", errReviewEmpty
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if json.Unmarshal(raw, &parsed) != nil || len(parsed.Choices) == 0 {
		return "", errReviewEmpty
	}
	text := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if text == "" {
		return "", errReviewEmpty
	}
	return text, nil
}
