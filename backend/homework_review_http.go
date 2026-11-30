package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
)

const (
	reviewImageMax      = 6
	reviewImageBytes    = 2500000
	reviewVisionTimeout = 90 * time.Second
)

type reviewImage struct {
	MIME string
	Data []byte
}

func (a *App) postHomeworkReviewHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, int64(reviewImageMax*reviewImageBytes)+1<<20)
	if err := r.ParseMultipartForm(int64(reviewImageMax*reviewImageBytes) + 1<<20); err != nil {
		a.writeSafeError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large")
		return
	}
	planDay, err := strconv.Atoi(strings.TrimSpace(r.FormValue("planDay")))
	section := strings.TrimSpace(r.FormValue("section"))
	if err != nil || planDay < 1 || planDay > 200 || !eoschoolCurriculumSectionIDs[section] {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, ok := pdf.ReviewSheetText(planDay, section); !ok {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(r.FormValue("studentKey"))
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	if user.Role != roleAdmin {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	images, err := a.reviewImages(r, ownerID, studentKey, fmt.Sprintf("d%d", planDay), section)
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if len(images) == 0 {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "La hoja no tiene escritura para revisar.")
		return
	}
	sheet, _ := pdf.ReviewSheetText(planDay, section)
	reprint := false
	if doc, found, err := a.eoschoolCurriculum.Get(r.Context(), ownerID, studentKey); err == nil && found {
		key := eoschoolCurriculumSectionKey(fmt.Sprintf("d%d", planDay), section)
		reprint = openAttemptNumber(&doc, key) >= 2
	}
	ctx, cancel := context.WithTimeout(r.Context(), reviewVisionTimeout)
	defer cancel()
	raw, err := completeReviewVision(ctx, reviewVisionSystem, reviewPrompt(section, pdf.SheetQuestions(sheet), reprint), images)
	if err != nil {
		a.mustLogf(r, "homework.review.vision", "day", planDay, "section", section)
		a.auditEvent(r, "homework_review", "vision_failed", user.ID)
		writeErr(w, r, http.StatusBadGateway, "internal_error", "No se pudo leer la escritura. Intenta de nuevo.")
		return
	}
	read, err := parseReviewRead(raw)
	if err != nil {
		a.mustLogf(r, "homework.review.parse", "day", planDay, "section", section)
		writeErr(w, r, http.StatusBadGateway, "internal_error", "No se pudo leer la escritura. Intenta de nuevo.")
		return
	}
	a.writeHomeworkReview(w, r, user, ownerID, studentKey, planDay, section, read)
}

func (a *App) writeHomeworkReview(w http.ResponseWriter, r *http.Request, user *User, ownerID, studentKey string, planDay int, section string, read reviewRead) {
	fills := reviewFills(read)
	transcript := reviewTranscript(planDay, section, read.Summary, fills)
	record, err := normalizeEoschoolActivityRecord(reviewRecord(read.Summary, transcript, fills), studentKey, fmt.Sprintf("d%d", planDay), section)
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	dayID := fmt.Sprintf("d%d", planDay)
	if _, err = a.eoschoolCurriculum.GetOrCreate(r.Context(), ownerID, studentKey); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	score := reviewPercent(fills)
	attemptN := 1
	key := eoschoolCurriculumSectionKey(dayID, section)
	drawing := a.drawingInks(r.Context(), ownerID, studentKey, planDay, section)
	if _, err = a.eoschoolCurriculum.UpdateStudent(r.Context(), ownerID, studentKey, func(row *EoschoolCurriculumProgressDoc) error {
		attemptN = reviewTargetNumber(row, key)
		if attemptN < 1 {
			return errHomeworkFrozen
		}
		for _, item := range row.HomeworkAttempts[key] {
			if item.N == attemptN && len(item.Items) > 0 {
				return errHomeworkFrozen
			}
		}
		applyEoschoolActivityRecord(row, key, record, &score)
		saved := EoschoolHomeworkAttempt{
			N:       attemptN,
			Summary: record.Summary,
			Score:   score,
			Items:   record.Items,
			Inks:    drawing,
			At:      time.Now().UTC(),
		}
		upsertHomeworkAttempt(row, key, saved)
		return nil
	}); err != nil {
		if errors.Is(err, errHomeworkFrozen) {
			writeErr(w, r, http.StatusConflict, "conflict", "El intento ya está corregido.")
			return
		}
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	pages, ok := pdf.HomeworkReviewSVGs(planDay, section, fills)
	if !ok {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	pdfBytes, err := pdf.BuildFilledSheetPDF(planDay, section, fills)
	if err != nil {
		a.mustLogf(r, "homework.review.pdf", "day", planDay, "section", section)
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	sheets := make([]map[string]any, 0, len(pages))
	for i, svg := range pages {
		sheets = append(sheets, map[string]any{"index": i + 1, "backgroundSvg": svg})
	}
	a.auditEvent(r, "homework_review", "ok", user.ID)
	a.mustLogf(r, "homework.review.ok", "day", planDay, "section", section, "items", len(fills))
	writeJSON(w, http.StatusOK, map[string]any{
		"transcript": transcript,
		"filename":   fmt.Sprintf("dia-%d-%s-repaso.pdf", planDay, section),
		"pdf_base64": base64.StdEncoding.EncodeToString(pdfBytes),
		"sheets":     sheets,
		"attempt":    attemptN,
		"score":      score,
	})
}

func (a *App) reviewImages(r *http.Request, owner, student, dayID, section string) ([]reviewImage, error) {
	var files []reviewImage
	if r.MultipartForm != nil {
		for _, header := range r.MultipartForm.File["images"] {
			if len(files) == reviewImageMax {
				break
			}
			f, err := header.Open()
			if err != nil {
				return nil, err
			}
			data, err := io.ReadAll(io.LimitReader(f, reviewImageBytes+1))
			f.Close()
			if err != nil {
				return nil, err
			}
			img, err := sniffReviewImage(data)
			if err != nil {
				return nil, err
			}
			files = append(files, img)
		}
	}
	if len(files) > 0 {
		return files, nil
	}
	if a.eoschoolCurriculum == nil || a.curriculumMaterialsFS == nil {
		return nil, nil
	}
	doc, _, err := a.eoschoolCurriculum.Get(r.Context(), owner, student)
	if err != nil {
		return nil, err
	}
	key := eoschoolCurriculumSectionKey(dayID, section)
	for _, name := range eoschoolActivityPhotoNames(doc, key) {
		if len(files) == reviewImageMax {
			break
		}
		f, _, err := a.curriculumMaterialsFS.open(owner, student, dayID, section, name)
		if err != nil {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(f, reviewImageBytes+1))
		f.Close()
		if err != nil {
			continue
		}
		img, err := sniffReviewImage(data)
		if err != nil {
			continue
		}
		files = append(files, img)
	}
	return files, nil
}

func sniffReviewImage(data []byte) (reviewImage, error) {
	if len(data) < 12 || len(data) > reviewImageBytes {
		return reviewImage{}, fmt.Errorf("image")
	}
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}):
		return reviewImage{MIME: "image/jpeg", Data: data}, nil
	case bytes.HasPrefix(data, []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}):
		return reviewImage{MIME: "image/png", Data: data}, nil
	case bytes.HasPrefix(data, []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return reviewImage{MIME: "image/webp", Data: data}, nil
	default:
		return reviewImage{}, fmt.Errorf("image")
	}
}

func completeReviewVision(ctx context.Context, system, prompt string, images []reviewImage) (string, error) {
	key := strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY"))
	if key == "" || prompt == "" || len(images) == 0 {
		return "", fmt.Errorf("vision")
	}
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("DEEPSEEK_API_BASE")), "/")
	if base == "" {
		base = "https://api.deepseek.com"
	}
	model := strings.TrimSpace(os.Getenv("DEEPSEEK_VISION_MODEL"))
	if model == "" {
		model = "deepseek-flash"
	}
	content := make([]map[string]any, 0, 1+len(images))
	content = append(content, map[string]any{"type": "text", "text": prompt})
	for _, img := range images {
		content = append(content, map[string]any{
			"type": "image_url",
			"image_url": map[string]any{
				"url": "data:" + img.MIME + ";base64," + base64.StdEncoding.EncodeToString(img.Data),
			},
		})
	}
	payload := map[string]any{
		"model": model,
		"messages": []map[string]any{
			{"role": "system", "content": system},
			{"role": "user", "content": content},
		},
		"max_tokens":  2500,
		"temperature": 0.2,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: reviewVisionTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("vision status")
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err = json.Unmarshal(raw, &parsed); err != nil || len(parsed.Choices) == 0 {
		return "", fmt.Errorf("vision empty")
	}
	text := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if text == "" {
		return "", fmt.Errorf("vision empty")
	}
	return text, nil
}
