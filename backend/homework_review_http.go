package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
)

const (
	reviewImageMax   = 6
	reviewImageBytes = 2500000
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
	planDay, section, studentKey, user, ownerID, ok := a.reviewRequest(w, r)
	if !ok {
		return
	}
	if closed, err := a.reviewDayClosed(r.Context(), ownerID, studentKey, planDay, section); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	} else if closed {
		writeErr(w, r, http.StatusConflict, "conflict", "Este día ya pasó.")
		return
	}
	pages, err := reviewPageImages(r)
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if len(pages) == 0 {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "La hoja no tiene escritura para revisar.")
		return
	}
	job := newReviewJob(user.ID)
	bg := r.Clone(context.Background())
	go a.runReviewJob(bg, job, user, ownerID, studentKey, planDay, section, pages)
	writeJSON(w, http.StatusAccepted, map[string]any{
		"id": job.id, "status": "running", "done": 0, "total": 0,
	})
}

func (a *App) getHomeworkReviewHandler(w http.ResponseWriter, r *http.Request) {
	user := a.sessionUser(r)
	if user == nil {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return
	}
	job := lookupReviewJob(strings.TrimSpace(r.URL.Query().Get("id")), user.ID)
	if job == nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	status, message, step, done, total, body := job.snapshot()
	out := map[string]any{"id": job.id, "status": status, "done": done, "total": total, "step": step}
	if status == "error" {
		out["message"] = message
	}
	if status == "done" && body != nil {
		for key, value := range body {
			out[key] = value
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *App) postHomeworkReviewRegionHandler(w http.ResponseWriter, r *http.Request) {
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
	if closed, err := a.reviewDayClosed(r.Context(), ownerID, studentKey, planDay, section); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	} else if closed {
		writeErr(w, r, http.StatusConflict, "conflict", "Este día ya pasó.")
		return
	}
	page, err := strconv.Atoi(strings.TrimSpace(r.FormValue("page")))
	regionID := strings.TrimSpace(r.FormValue("region"))
	if err != nil || page < 1 || regionID == "" {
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
	job := newReviewJob(user.ID)
	bg := r.Clone(context.Background())
	go a.runRegionJob(bg, job, user, ownerID, studentKey, planDay, section, page, regionID, target, crop)
	writeJSON(w, http.StatusAccepted, map[string]any{
		"id": job.id, "status": "running", "done": 0, "total": 1,
	})
}

func (a *App) postHomeworkReviewCancelHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.sessionUser(r)
	if user == nil {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil || strings.TrimSpace(body.ID) == "" {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	job := lookupReviewJob(strings.TrimSpace(body.ID), user.ID)
	if job == nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	job.stop()
	writeJSON(w, http.StatusOK, map[string]any{"id": job.id, "status": "cancelled"})
}

func (a *App) runRegionJob(r *http.Request, job *reviewJob, user *User, ownerID, studentKey string, planDay int, section string, page int, regionID string, target pdf.ReviewTarget, crop []byte) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	job.bind(cancel)
	defer cancel()
	job.setProgress(0, 1)
	trace := newReviewTrace("pregunta", planDay, section, page, regionID, target.Prompt)
	ctx = withReviewTrace(ctx, trace)
	ctx = withReviewJob(ctx, job)
	ctx = withReviewDetail(ctx, "low")
	defer keepReviewTrace(trace)
	ctx = a.attachReviewPack(ctx, ownerID, studentKey, planDay, section)
	if all, found := pdf.HomeworkPracticeTargets(planDay, section); found {
		ctx = withReviewQuestions(ctx, reviewTargetPrompts(all))
	}
	_, _, age := a.reviewContext(ctx, ownerID, studentKey, planDay, section)
	sheet, _ := pdf.ReviewSheetText(planDay, section)
	reviewNote(ctx, "foto", "detalle bajo")
	reviewNote(ctx, "edad", strconv.Itoa(age))
	item, image := a.gradeTarget(ctx, target, crop, sheet, age, false, nil)
	if ctx.Err() != nil {
		job.fail("La revisión tardó demasiado.")
		return
	}
	fills := reviewFills(reviewRead{Items: []reviewItem{item}})
	fill := fills[0]
	score := item.Score
	if score == 0 && fill.Correct {
		score = 100
	}
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	item.Score = score
	item.Page = page
	item.Region = regionID
	saveCtx, saveCancel := context.WithTimeout(context.Background(), 15*time.Second)
	savedItems, savedScore, saveErr := a.mergeRegionReview(saveCtx, ownerID, studentKey, planDay, section, item)
	saveCancel()
	if saveErr != nil {
		a.mustLogf(r, "homework.review.region.save", "day", planDay, "section", section, "page", page)
	}
	a.auditEvent(r, "homework_review", "region", user.ID)
	out := map[string]any{
		"prompt":    fill.Prompt,
		"answer":    fill.Answer,
		"correct":   fill.Correct,
		"narration": fill.Narration,
		"cuento":    reviewCuento(item, fill.Prompt, fill.Answer, fill.Narration, score),
		"reasoning": item.Reasoning,
		"score":     score,
		"age":       age,
		"workflow":  trace.text(),
		"logId":     trace.ID,
	}
	if saveErr == nil {
		out["attemptScore"] = savedScore
		out["items"] = savedItems
	}
	if image != "" {
		out["image"] = image
	}
	job.finish(out)
}

func (a *App) getDeepSeekBalanceHandler(w http.ResponseWriter, r *http.Request) {
	user := a.sessionUser(r)
	if user == nil {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return
	}
	if user.Role != roleAdmin {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	out := map[string]any{"available": false, "elevenAvailable": true, "elevenRemaining": 0, "elevenLimit": 0}
	if body, err := deepSeekBalance(r.Context()); err == nil {
		for key, value := range body {
			out[key] = value
		}
	}
	if left, limit, err := elevenCredits(r.Context()); err == nil {
		out["elevenRemaining"] = left
		out["elevenLimit"] = limit
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *App) getHomeworkReviewLogHandler(w http.ResponseWriter, r *http.Request) {
	if a.homeworkAPIUser(w, r) == nil {
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	limit := 5
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > reviewLogKeep {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
		limit = n
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": reviewLogPublic(id, limit)})
}

func (a *App) reviewRequest(w http.ResponseWriter, r *http.Request) (int, string, string, *User, string, bool) {
	planDay, err := strconv.Atoi(strings.TrimSpace(r.FormValue("planDay")))
	section := strings.TrimSpace(r.FormValue("section"))
	if err != nil || planDay < 1 || planDay > 200 || !eoschoolCurriculumSectionIDs[section] {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return 0, "", "", nil, "", false
	}
	if _, ok := pdf.ReviewSheetText(planDay, section); !ok {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return 0, "", "", nil, "", false
	}
	if homeworkLegacyReadOnly(planDay) {
		writeErr(w, r, http.StatusConflict, "conflict", "Esta semana es solo lectura.")
		return 0, "", "", nil, "", false
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(r.FormValue("studentKey"))
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return 0, "", "", nil, "", false
	}
	return planDay, section, studentKey, user, ownerID, true
}

func (a *App) writeHomeworkReview(w http.ResponseWriter, r *http.Request, user *User, ownerID, studentKey string, planDay int, section string, read reviewRead) {
	body, err := a.storeHomeworkReview(r, user, ownerID, studentKey, planDay, section, read, nil)
	if err != nil {
		if errors.Is(err, errHomeworkFrozen) {
			writeErr(w, r, http.StatusConflict, "conflict", "Este día ya pasó.")
			return
		}
		if errors.Is(err, errEoschoolActivityRecord) {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, body)
}

func (a *App) reviewDayClosed(ctx context.Context, ownerID, studentKey string, planDay int, section string) (bool, error) {
	if homeworkLegacyReadOnly(planDay) {
		return true, nil
	}
	if !schoolDayPassed(planDay) {
		return false, nil
	}
	return a.homeworkGradeHeld(ctx, ownerID, studentKey, planDay, section)
}

func (a *App) storeHomeworkReview(r *http.Request, user *User, ownerID, studentKey string, planDay int, section string, read reviewRead, pages map[int][]byte) (map[string]any, error) {
	closed, err := a.reviewDayClosed(r.Context(), ownerID, studentKey, planDay, section)
	if err != nil {
		return nil, err
	}
	if closed {
		return nil, errHomeworkFrozen
	}
	fills := reviewFills(read)
	transcript := reviewTranscript(planDay, section, read.Summary, fills)
	record, err := normalizeEoschoolActivityRecord(reviewRecord(read.Summary, transcript, read), studentKey, fmt.Sprintf("d%d", planDay), section)
	if err != nil {
		return nil, err
	}
	dayID := fmt.Sprintf("d%d", planDay)
	score := reviewMean(read.Items)
	key := eoschoolCurriculumSectionKey(dayID, section)
	attemptN, err := a.eoschoolCurriculum.SaveHomeworkReview(r.Context(), ownerID, studentKey, key, EoschoolHomeworkAttempt{
		Summary: record.Summary,
		Score:   score,
		Items:   record.Items,
		At:      time.Now().UTC(),
	}, record, score)
	if err != nil {
		return nil, err
	}
	pdfBytes, err := reviewSheetPDF(planDay, section, fills, pages)
	if err != nil {
		a.mustLogf(r, "homework.review.pdf", "day", planDay, "section", section)
		return nil, err
	}
	a.auditEvent(r, "homework_review", "ok", user.ID)
	a.mustLogf(r, "homework.review.ok", "day", planDay, "section", section, "items", len(fills))
	return map[string]any{
		"transcript": transcript,
		"filename":   fmt.Sprintf("dia-%d-%s.pdf", planDay, section),
		"pdf_base64": base64.StdEncoding.EncodeToString(pdfBytes),
		"attempt":    attemptN,
		"score":      score,
	}, nil
}

func reviewSheetPDF(planDay int, section string, fills []pdf.ClassRetryAnswer, pages map[int][]byte) ([]byte, error) {
	ordered := orderedReviewPages(pages)
	if len(ordered) > 0 {
		return pdf.BuildRasterPDF(ordered, pdf.HomeworkPageWidthMm, pdf.HomeworkPageHeightMm)
	}
	return pdf.BuildFilledSheetPDF(planDay, section, fills)
}

func orderedReviewPages(pages map[int][]byte) [][]byte {
	if len(pages) == 0 {
		return nil
	}
	max := 0
	for n := range pages {
		if n > max {
			max = n
		}
	}
	out := make([][]byte, 0, len(pages))
	for i := 1; i <= max; i++ {
		if len(pages[i]) > 0 {
			out = append(out, pages[i])
		}
	}
	return out
}

func reviewTargetByID(targets []pdf.ReviewTarget, page int, id string) (pdf.ReviewTarget, bool) {
	for _, target := range targets {
		if target.Page == page && target.ID == id {
			return target, true
		}
	}
	return pdf.ReviewTarget{}, false
}

func reviewPageImages(r *http.Request) (map[int][]byte, error) {
	pages := map[int][]byte{}
	if r.MultipartForm == nil {
		return pages, nil
	}
	next := 1
	for _, header := range r.MultipartForm.File["images"] {
		if len(pages) == reviewImageMax {
			break
		}
		img, err := readReviewUpload(header)
		if err != nil {
			return nil, err
		}
		n := sheetIndexFromName(header.Filename)
		if n < 1 {
			for pages[next] != nil {
				next++
			}
			n = next
		}
		pages[n] = img.Data
		if n >= next {
			next = n + 1
		}
	}
	return pages, nil
}

func reviewOneImage(r *http.Request) ([]byte, error) {
	if r.MultipartForm == nil || len(r.MultipartForm.File["image"]) == 0 {
		return nil, fmt.Errorf("image")
	}
	img, err := readReviewUpload(r.MultipartForm.File["image"][0])
	if err != nil {
		return nil, err
	}
	return img.Data, nil
}

func readReviewUpload(header *multipart.FileHeader) (reviewImage, error) {
	f, err := header.Open()
	if err != nil {
		return reviewImage{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, reviewImageBytes+1))
	if err != nil {
		return reviewImage{}, err
	}
	return sniffReviewImage(data)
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
