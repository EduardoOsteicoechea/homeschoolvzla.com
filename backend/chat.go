package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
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
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusPaymentRequired {
		a.auditEvent(r, "scribe_token", "quota", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "Eleven Labs no tiene créditos.")
		return
	}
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

const chatRevisionSystem = `Eres el asistente de la clase en Homeschool Venezuela.
El niño tiene 8 años. Hablas en español, en frases cortas y claras. Explicas cada palabra nueva. No uses voz de bebé ni emojis.
Miras la imagen de la pregunta en la que él está y lees lo que acaba de decir.
La nota sale solo de los criterios, leídos contra lo que se ve en la imagen y contra lo que él dijo.
No dictas la respuesta completa. No cambies la pregunta por otra de la clase.
Devuelves solo este JSON, sin markdown y sin texto alrededor: {"score":0,"text":""}
score es un entero del 0 al 100: el porcentaje de criterios que se cumplen.
text es lo que él lee o escucha. Respondes a lo que él acaba de decir. Si falta el dato de la pregunta, dices qué falta sin dar la respuesta completa.
No uses las palabras criterio, nota, modelo, porcentaje, estadística ni JSON.`

type chatTurn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (a *App) postChatRevision(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, reviewImageBytes+1<<20)
	if err := r.ParseMultipartForm(reviewImageBytes + 1<<20); err != nil {
		a.writeSafeError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large")
		return
	}
	planDay, section, studentKey, user, ownerID, ok := a.reviewRequest(w, r)
	if !ok {
		return
	}
	pageRaw := strings.TrimSpace(r.FormValue("page"))
	regionID := strings.TrimSpace(r.FormValue("region"))
	said := strings.TrimSpace(r.FormValue("text"))
	page := 0
	if n, err := json.Number(pageRaw).Int64(); err == nil {
		page = int(n)
	}
	if page < 1 || regionID == "" || said == "" || utf8.RuneCountInString(said) > 4000 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	history, err := parseChatHistory(r.FormValue("history"))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	targets, found := pdf.HomeworkPracticeTargets(planDay, section)
	if !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	target, hit := reviewTargetByID(targets, page, regionID)
	if !hit {
		writeErr(w, r, http.StatusNotFound, "not_found", "Esa pregunta no está en la hoja.")
		return
	}
	crop, err := reviewOneImage(r)
	if err != nil || len(crop) == 0 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	ctx := a.attachReviewPack(r.Context(), ownerID, studentKey, planDay, section)
	_, _, age := a.reviewContext(ctx, ownerID, studentKey, planDay, section)
	sheet, _ := pdf.ReviewSheetText(planDay, section)
	prompt := chatRevisionPrompt(ctx, age, sheet, target.Prompt, said, history)
	raw, err := askReviewAt(ctx, "chat", chatRevisionSystem, prompt, crop, 280, "low")
	if err != nil {
		a.auditEvent(r, "chat_revision", "error", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo responder.")
		return
	}
	score, text, parsed := parseChatRevision(raw)
	if !parsed {
		a.auditEvent(r, "chat_revision", "empty", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo responder.")
		return
	}
	a.auditEvent(r, "chat_revision", "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]any{"text": text, "score": score})
}

func parseChatHistory(raw string) ([]chatTurn, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var rows []chatTurn
	if json.Unmarshal([]byte(raw), &rows) != nil {
		return nil, errReviewEmpty
	}
	if len(rows) > 8 {
		rows = rows[len(rows)-8:]
	}
	out := make([]chatTurn, 0, len(rows))
	for _, row := range rows {
		role := strings.TrimSpace(row.Role)
		if role != "user" && role != "assistant" {
			continue
		}
		content := strings.TrimSpace(row.Content)
		if content == "" {
			continue
		}
		if utf8.RuneCountInString(content) > 800 {
			content = string([]rune(content)[:800])
		}
		out = append(out, chatTurn{Role: role, Content: content})
	}
	return out, nil
}

func chatRevisionPrompt(ctx context.Context, age int, sheet, question, said string, history []chatTurn) string {
	pack := reviewPackFrom(ctx)
	classText := reviewClassSnippet(sheet, question)
	if strings.TrimSpace(classText) == "" {
		classText = reviewClip(sheet, 900)
	}
	theme := strings.TrimSpace(pack.theme)
	if theme == "" {
		theme = "Esta clase no tiene un tema comparado."
	}
	var b strings.Builder
	if age < 1 {
		age = 8
	}
	fmt.Fprintf(&b, "Niño: %d años.\n\n", age)
	b.WriteString(criteriaBlock("Criterios para todas las materias:", pack.global))
	b.WriteByte('\n')
	b.WriteString(criteriaBlock("Criterios de esta materia:", pack.mine))
	b.WriteByte('\n')
	b.WriteString(criteriaBlock("Criterios de esta clase:", pack.classLines))
	b.WriteString("\nSi las tres listas dicen Ninguno, el único criterio es este: lo que se ve y lo que él dijo traen el hecho concreto que la pregunta pide según la clase.\n\n")
	b.WriteString("Tema de Homeschool Venezuela:\n")
	b.WriteString(theme)
	b.WriteString("\n\nClase:\n")
	b.WriteString(strings.TrimSpace(classText))
	b.WriteString("\n\nPregunta de este recuadro:\n")
	b.WriteString(strings.TrimSpace(question))
	b.WriteString("\nEsta es la única pregunta. La imagen es esa pregunta con lo que él escribió o dibujó ahora.\n")
	if len(history) > 0 {
		b.WriteString("\nConversación ya dicha:\n")
		for _, turn := range history {
			who := "Niño"
			if turn.Role == "assistant" {
				who = "Asistente"
			}
			b.WriteString(who)
			b.WriteString(": ")
			b.WriteString(turn.Content)
			b.WriteByte('\n')
		}
	}
	b.WriteString("\nEl niño acaba de decir:\n")
	b.WriteString(reviewClip(strings.TrimSpace(said), 4000))
	b.WriteString("\n")
	return b.String()
}

func parseChatRevision(raw string) (int, string, bool) {
	text := strings.TrimSpace(raw)
	if m := reviewJSONFence.FindStringSubmatch(text); len(m) == 2 {
		text = strings.TrimSpace(m[1])
	}
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return 0, "", false
	}
	var bit struct {
		Score *int   `json:"score"`
		Text  string `json:"text"`
	}
	if json.Unmarshal([]byte(text[start:end+1]), &bit) != nil || bit.Score == nil {
		return 0, "", false
	}
	score := *bit.Score
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	reply := strings.TrimSpace(bit.Text)
	if reply == "" {
		return 0, "", false
	}
	if utf8.RuneCountInString(reply) > 1200 {
		reply = string([]rune(reply)[:1200])
	}
	return score, reply, true
}

func (a *App) postChatSpeak(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.sessionUser(r)
	if user == nil {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return
	}
	var body struct {
		Text string `json:"text"`
	}
	if readJSON(r, &body) != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	text := strings.TrimSpace(body.Text)
	if text == "" || utf8.RuneCountInString(text) > 4000 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	audio, err := a.dictateClip(r.Context(), text)
	if err != nil || len(audio) == 0 {
		a.auditEvent(r, "chat_speak", "error", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo leer en voz.")
		return
	}
	a.auditEvent(r, "chat_speak", "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]string{
		"audio": base64.StdEncoding.EncodeToString(audio),
		"mime":  "audio/mpeg",
	})
}

// elevenClient dies on its own if ElevenLabs stops answering. The shared
// client has no deadline, and a stuck call there holds the API.
var elevenClient = &http.Client{Timeout: 8 * time.Second}

// Premade voices the free text-to-speech key can use. Library voices answer 402.
var premadeVoices = []string{
	"JBFqnCBsd6RMkjVDRZzb",
	"EXAVITQu4vr4xnSDxMaL",
	"pNInz6obpgDQGcFmaJgB",
	"onwK4e9ZLuTAKqWW03F9",
}

type elevenCreditSnap struct {
	at        time.Time
	remaining int
	limit     int
	err       error
}

var (
	elevenCreditMu    sync.Mutex
	elevenCreditCache elevenCreditSnap
)

func elevenCredits(ctx context.Context) (int, int, error) {
	elevenCreditMu.Lock()
	if !elevenCreditCache.at.IsZero() && time.Since(elevenCreditCache.at) < 45*time.Second {
		remaining, limit, err := elevenCreditCache.remaining, elevenCreditCache.limit, elevenCreditCache.err
		elevenCreditMu.Unlock()
		return remaining, limit, err
	}
	elevenCreditMu.Unlock()
	remaining, limit, err := fetchElevenCredits(ctx)
	elevenCreditMu.Lock()
	elevenCreditCache = elevenCreditSnap{at: time.Now(), remaining: remaining, limit: limit, err: err}
	elevenCreditMu.Unlock()
	return remaining, limit, err
}

func fetchElevenCredits(ctx context.Context) (int, int, error) {
	key := strings.TrimSpace(os.Getenv("ELEVEN_LABS_API_KEY"))
	if key == "" {
		return 0, 0, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.elevenlabs.io/v1/user/subscription", nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("xi-api-key", key)
	req.Header.Set("Accept", "application/json")
	resp, err := elevenClient.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusPaymentRequired {
		return 0, 0, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, 0, errReviewEmpty
	}
	count, limit, ok := elevenCharacterCounts(raw)
	if !ok {
		return 0, 0, nil
	}
	left := int(limit - count)
	if left < 0 {
		left = 0
	}
	if limit < 0 {
		limit = 0
	}
	return left, int(limit), nil
}

func elevenCharacterCounts(raw []byte) (count, limit float64, ok bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return 0, 0, false
	}
	src := obj
	if _, has := obj["character_limit"]; !has {
		var sub map[string]json.RawMessage
		if json.Unmarshal(obj["subscription"], &sub) != nil {
			return 0, 0, false
		}
		src = sub
	}
	if _, has := src["character_limit"]; !has {
		return 0, 0, false
	}
	return jsonFloat(src["character_count"]), jsonFloat(src["character_limit"]), true
}

func jsonFloat(raw json.RawMessage) float64 {
	var n float64
	if json.Unmarshal(raw, &n) != nil {
		return 0
	}
	return n
}

func elevenSpeak(ctx context.Context, text string) ([]byte, error) {
	key := strings.TrimSpace(os.Getenv("ELEVEN_LABS_API_KEY"))
	if key == "" {
		return nil, errReviewEmpty
	}
	model := strings.TrimSpace(os.Getenv("ELEVEN_LABS_TTS_MODEL"))
	if model == "" {
		model = "eleven_flash_v2_5"
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	seen := map[string]bool{}
	voices := make([]string, 0, len(premadeVoices)+1)
	if id := strings.TrimSpace(os.Getenv("ELEVEN_LABS_VOICE_ID")); id != "" {
		voices = append(voices, id)
	}
	voices = append(voices, premadeVoices...)
	var last error = errReviewEmpty
	for _, voice := range voices {
		if seen[voice] || ctx.Err() != nil {
			continue
		}
		seen[voice] = true
		audio, err := elevenTTS(ctx, key, voice, model, text, true)
		if err == nil {
			return audio, nil
		}
		last = err
		audio, err = elevenTTS(ctx, key, voice, model, text, false)
		if err == nil {
			return audio, nil
		}
		last = err
	}
	return nil, last
}

func elevenTTS(ctx context.Context, key, voice, model, text string, withLang bool) ([]byte, error) {
	payload := map[string]any{
		"text":     text,
		"model_id": model,
	}
	if withLang {
		payload["language_code"] = "es"
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	endpoint := "https://api.elevenlabs.io/v1/text-to-speech/" + url.PathEscape(voice) + "?output_format=mp3_44100_128"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("xi-api-key", key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "audio/mpeg")
	resp, err := elevenClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	audio, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || len(audio) < 32 {
		return nil, errReviewEmpty
	}
	return audio, nil
}
