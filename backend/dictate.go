package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
)

var dictateAudioSaved = struct {
	sync.Mutex
	clip map[string][]byte
}{clip: map[string][]byte{}}

var dictateSpeakGate = make(chan struct{}, 1)

const dictateSystem = `Eres el revisor del dictado en Homeschool Venezuela.
El niño tiene 8 años. Hablas en español, en frases cortas. No uses voz de bebé ni emojis.
Miras la imagen de lo que escribió a mano y la comparas con el texto esperado.
Devuelves solo este JSON, sin markdown y sin texto alrededor: {"ok":false,"text":""}
ok es true solo si copió el texto esperado, con los signos de puntuación y las tildes.
Un punto, una coma, ¿, ?, ! o una tilde que falte o que sobre deja ok en false.
text es una frase corta. Si está bien, di que copió. Si falta algo, di el tipo de fallo: una palabra, una letra, un signo de puntuación o una tilde. No escribas el texto correcto.
No uses las palabras criterio, nota, modelo, porcentaje ni JSON.`

func (a *App) postDictateSpeak(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		a.writeSafeError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large")
		return
	}
	planDay, section, _, user, _, ok := a.reviewRequest(w, r)
	if !ok {
		return
	}
	regionID := strings.TrimSpace(r.FormValue("region"))
	index, okIndex := dictateIndex(r.FormValue("index"))
	if regionID == "" || !okIndex {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	sentence, found := pdf.DictationExpected(planDay, section, regionID, index, false)
	if !found {
		writeErr(w, r, http.StatusNotFound, "not_found", "Esa oración no está en el dictado.")
		return
	}
	audio, err := a.dictateClip(r.Context(), sentence)
	if err != nil || len(audio) == 0 {
		a.auditEvent(r, "dictate_speak", "error", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo dictar.")
		return
	}
	a.auditEvent(r, "dictate_speak", "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]string{
		"audio": base64.StdEncoding.EncodeToString(audio),
		"mime":  "audio/mpeg",
	})
}

func (a *App) postDictateCheck(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, reviewImageBytes+1<<20)
	if err := r.ParseMultipartForm(reviewImageBytes + 1<<20); err != nil {
		a.writeSafeError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large")
		return
	}
	planDay, section, _, user, _, ok := a.reviewRequest(w, r)
	if !ok {
		return
	}
	regionID := strings.TrimSpace(r.FormValue("region"))
	scope := strings.TrimSpace(r.FormValue("scope"))
	whole := scope == "todo"
	index, okIndex := dictateIndex(r.FormValue("index"))
	if regionID == "" || (scope != "esta" && scope != "todo") || (scope == "esta" && !okIndex) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if scope == "todo" && !okIndex {
		index = 0
	}
	expected, found := pdf.DictationExpected(planDay, section, regionID, index, whole)
	if !found {
		writeErr(w, r, http.StatusNotFound, "not_found", "Ese dictado no está en la hoja.")
		return
	}
	crop, err := reviewOneImage(r)
	if err != nil || len(crop) == 0 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	prompt := dictatePrompt(expected, whole)
	raw, err := askReviewAt(r.Context(), "dictado", dictateSystem, prompt, crop, 180, "low")
	if err != nil {
		a.auditEvent(r, "dictate_check", "error", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo revisar el dictado.")
		return
	}
	copied, text, parsed := parseDictateReply(raw, expected)
	if !parsed {
		a.auditEvent(r, "dictate_check", "empty", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo revisar el dictado.")
		return
	}
	a.auditEvent(r, "dictate_check", "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": copied, "text": text})
}

func (a *App) dictateClip(ctx context.Context, sentence string) ([]byte, error) {
	sum := sha256.Sum256([]byte(strings.TrimSpace(sentence)))
	key := hex.EncodeToString(sum[:])
	dictateAudioSaved.Lock()
	if audio, ok := dictateAudioSaved.clip[key]; ok && len(audio) > 32 {
		dictateAudioSaved.Unlock()
		return audio, nil
	}
	dictateAudioSaved.Unlock()
	path := filepath.Join(a.mediaRoot, "dictate-audio", key+".mp3")
	if audio := readDictateFile(path); len(audio) > 32 {
		dictateAudioSaved.Lock()
		dictateAudioSaved.clip[key] = audio
		dictateAudioSaved.Unlock()
		return audio, nil
	}
	select {
	case dictateSpeakGate <- struct{}{}:
		defer func() { <-dictateSpeakGate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	dictateAudioSaved.Lock()
	if audio, ok := dictateAudioSaved.clip[key]; ok && len(audio) > 32 {
		dictateAudioSaved.Unlock()
		return audio, nil
	}
	dictateAudioSaved.Unlock()
	audio, err := elevenSpeak(ctx, sentence)
	if err != nil || len(audio) < 32 {
		if err == nil {
			err = errReviewEmpty
		}
		return nil, err
	}
	dictateAudioSaved.Lock()
	dictateAudioSaved.clip[key] = audio
	dictateAudioSaved.Unlock()
	go writeDictateFile(path, audio)
	return audio, nil
}

func readDictateFile(path string) []byte {
	done := make(chan []byte, 1)
	go func() {
		audio, err := os.ReadFile(path)
		if err != nil || len(audio) < 32 {
			done <- nil
			return
		}
		done <- audio
	}()
	select {
	case audio := <-done:
		return audio
	case <-time.After(time.Second):
		return nil
	}
}

func writeDictateFile(path string, audio []byte) {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return
	}
	tmp := path + ".part"
	if err := os.WriteFile(tmp, audio, 0o640); err != nil {
		return
	}
	_ = os.Rename(tmp, path)
}

func dictateIndex(raw string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 0 || n > 200 {
		return 0, false
	}
	return n, true
}

func dictatePrompt(expected string, whole bool) string {
	var b strings.Builder
	if whole {
		b.WriteString("El niño debió copiar el dictado completo.\n\n")
	} else {
		b.WriteString("El niño debió copiar solo esta oración.\n\n")
	}
	b.WriteString("Texto esperado:\n")
	b.WriteString(strings.TrimSpace(expected))
	b.WriteString("\n\nLa imagen es la tinta de esa copia. Compara solo con ese texto.\n")
	b.WriteString("Revisa los signos de puntuación y las tildes. Un punto, una coma, un signo de pregunta o una tilde que falte o que sobre es un fallo.\n")
	return b.String()
}

func parseDictateReply(raw, secret string) (bool, string, bool) {
	text := strings.TrimSpace(raw)
	if m := reviewJSONFence.FindStringSubmatch(text); len(m) == 2 {
		text = strings.TrimSpace(m[1])
	}
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return false, "", false
	}
	var bit struct {
		OK   *bool  `json:"ok"`
		Text string `json:"text"`
	}
	if json.Unmarshal([]byte(text[start:end+1]), &bit) != nil || bit.OK == nil {
		return false, "", false
	}
	reply := strings.TrimSpace(bit.Text)
	if reply == "" {
		return false, "", false
	}
	if utf8.RuneCountInString(reply) > 240 {
		reply = string([]rune(reply)[:240])
	}
	secret = strings.TrimSpace(secret)
	if secret != "" && strings.Contains(strings.ToLower(reply), strings.ToLower(secret)) {
		if *bit.OK {
			reply = "Copiaste esta parte."
		} else {
			reply = "Falta algo. Escucha otra vez."
		}
	}
	return *bit.OK, reply, true
}
