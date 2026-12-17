package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
)

func parseArchiveStamp(raw string) (time.Time, bool) {
	if len(raw) != 16 || raw[8] != 't' || raw[15] != 'z' {
		return time.Time{}, false
	}
	for i, r := range raw {
		if i == 8 || i == 15 {
			continue
		}
		if r < '0' || r > '9' {
			return time.Time{}, false
		}
	}
	year, err1 := strconv.Atoi(raw[0:4])
	month, err2 := strconv.Atoi(raw[4:6])
	day, err3 := strconv.Atoi(raw[6:8])
	hour, err4 := strconv.Atoi(raw[9:11])
	minute, err5 := strconv.Atoi(raw[11:13])
	second, err6 := strconv.Atoi(raw[13:15])
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil || err6 != nil {
		return time.Time{}, false
	}
	at := time.Date(year, time.Month(month), day, hour, minute, second, 0, time.UTC)
	if at.Year() != year || int(at.Month()) != month || at.Day() != day || at.Hour() != hour || at.Minute() != minute || at.Second() != second {
		return time.Time{}, false
	}
	return at, true
}

func (a *App) archiveProgress(r *http.Request, ownerID, studentKey string) (EoschoolCurriculumProgressDoc, bool, error) {
	if a == nil || a.eoschoolCurriculum == nil {
		return EoschoolCurriculumProgressDoc{}, false, errors.New("curriculum")
	}
	doc, found, err := a.eoschoolCurriculum.GetWithoutInks(r.Context(), ownerID, studentKey)
	if err != nil || !found {
		return EoschoolCurriculumProgressDoc{}, found, err
	}
	doc = a.restorePastScores(r.Context(), ownerID, studentKey, doc)
	if strings.TrimSpace(doc.Grade) == "" {
		doc.Grade = eoschoolCurriculumDefaultGrade
	}
	return doc, true, nil
}

func (a *App) storeDayArchive(ctx context.Context, ownerID, studentKey, grade string, year, planDay int, built dayArchive) (string, error) {
	if a == nil || a.s3media == nil {
		return "", errS3Required
	}
	if len(built.PDF) == 0 || len(built.Zip) == 0 || len(built.PDF) > archiveObjectMax || len(built.Zip) > archiveObjectMax {
		return "", errArchiveTooBig
	}
	at := time.Now().UTC().Truncate(time.Second)
	var pdfKey, zipKey string
	placed := false
	for i := 0; i < 5; i++ {
		var err error
		pdfKey, err = archiveObjectKey(ownerID, studentKey, grade, year, planDay, at, ".pdf")
		if err != nil {
			return "", err
		}
		zipKey, err = archiveObjectKey(ownerID, studentKey, grade, year, planDay, at, ".zip")
		if err != nil {
			return "", err
		}
		pdfThere, err := a.s3media.exists(ctx, pdfKey)
		if err != nil {
			return "", err
		}
		zipThere, err := a.s3media.exists(ctx, zipKey)
		if err != nil {
			return "", err
		}
		if !pdfThere && !zipThere {
			placed = true
			break
		}
		at = at.Add(time.Second)
	}
	if !placed {
		return "", fmt.Errorf("archive stamp")
	}
	if err := a.s3media.put(ctx, zipKey, built.Zip, "application/zip"); err != nil {
		return "", err
	}
	if err := a.s3media.put(ctx, pdfKey, built.PDF, "application/pdf"); err != nil {
		_ = a.s3media.delete(ctx, zipKey)
		return "", err
	}
	return at.UTC().Format("20060102t150405z"), nil
}

func (a *App) listDayArchive(ctx context.Context, ownerID, studentKey, grade string, year, planDay int) ([]string, error) {
	if a == nil || a.s3media == nil {
		return nil, errS3Required
	}
	prefix, err := archiveDayPrefix(ownerID, studentKey, grade, year, planDay)
	if err != nil {
		return nil, err
	}
	keys, err := a.s3media.listPrefix(ctx, prefix)
	if err != nil {
		return nil, err
	}
	stamps := []string{}
	for _, key := range keys {
		if !strings.HasSuffix(key, ".pdf") {
			continue
		}
		stamp := strings.TrimSuffix(strings.TrimPrefix(key, prefix), ".pdf")
		if _, ok := parseArchiveStamp(stamp); !ok {
			continue
		}
		stamps = append(stamps, stamp)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(stamps)))
	return stamps, nil
}

func (a *App) readDayArchive(ctx context.Context, ownerID, studentKey, grade string, year, planDay int, stamp, ext string) ([]byte, error) {
	if a == nil || a.s3media == nil {
		return nil, errS3Required
	}
	at, ok := parseArchiveStamp(stamp)
	if !ok || (ext != ".pdf" && ext != ".zip") {
		return nil, os.ErrNotExist
	}
	key, err := archiveObjectKey(ownerID, studentKey, grade, year, planDay, at, ext)
	if err != nil {
		return nil, err
	}
	return a.s3media.readObject(ctx, key, archiveObjectMax)
}

func archiveDownloadName(planDay int, stamp, ext string) string {
	return fmt.Sprintf("dia-%d-%s%s", planDay, stamp, ext)
}

func writeArchiveFile(w http.ResponseWriter, body []byte, name, contentType string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", name))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func (a *App) postCurriculumArchiveHandler(w http.ResponseWriter, r *http.Request) {
	if !a.validOrigin(r) || !a.validCSRF(r) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var body struct {
		StudentKey string `json:"studentKey"`
		PlanDay    int    `json:"planDay"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || body.PlanDay < 1 || body.PlanDay > 200 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	doc, found, err := a.archiveProgress(r, ownerID, studentKey)
	if err != nil {
		a.mustLogf(r, "curriculum.archive.read", "day", body.PlanDay)
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	if a.s3media == nil {
		a.mustLogf(r, "curriculum.archive.s3", "day", body.PlanDay)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo guardar el archivo.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	built, err := a.buildDayArchive(ctx, r, ownerID, studentKey, body.PlanDay, doc)
	if err != nil {
		if errors.Is(err, errArchiveEmpty) {
			writeErr(w, r, http.StatusConflict, "conflict", "Este día no tiene clases hechas.")
			return
		}
		if errors.Is(err, errArchiveTooBig) {
			writeErr(w, r, http.StatusRequestEntityTooLarge, "payload_too_large", "El archivo de este día es demasiado grande.")
			return
		}
		a.mustLogf(r, "curriculum.archive.build", "day", body.PlanDay)
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	year := pdf.HomeworkCalendar(body.PlanDay).Year()
	stamp, err := a.storeDayArchive(ctx, ownerID, studentKey, doc.Grade, year, body.PlanDay, built)
	if err != nil {
		a.mustLogf(r, "curriculum.archive.put", "day", body.PlanDay)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo guardar el archivo.")
		return
	}
	a.auditEvent(r, "curriculum_archive", "ok", user.ID)
	a.mustLogf(r, "curriculum.archive.ok", "day", body.PlanDay, "stamp", stamp)
	writeArchiveFile(w, built.PDF, archiveDownloadName(body.PlanDay, stamp, ".pdf"), "application/pdf")
}

func (a *App) getCurriculumArchiveHandler(w http.ResponseWriter, r *http.Request) {
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	planDay, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("planDay")))
	if err != nil || planDay < 1 || planDay > 200 || studentKey == "" {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	doc, found, err := a.archiveProgress(r, ownerID, studentKey)
	if err != nil {
		a.mustLogf(r, "curriculum.archive.read", "day", planDay)
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	year := pdf.HomeworkCalendar(planDay).Year()
	stamp := strings.TrimSpace(r.URL.Query().Get("at"))
	if stamp == "" {
		if a.s3media == nil {
			writeJSON(w, http.StatusOK, map[string]any{"copies": []string{}})
			return
		}
		stamps, err := a.listDayArchive(r.Context(), ownerID, studentKey, doc.Grade, year, planDay)
		if err != nil {
			a.mustLogf(r, "curriculum.archive.list", "day", planDay)
			a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
			return
		}
		copies := make([]map[string]string, 0, len(stamps))
		for _, item := range stamps {
			copies = append(copies, map[string]string{"at": item})
		}
		writeJSON(w, http.StatusOK, map[string]any{"copies": copies})
		return
	}
	kind := strings.TrimSpace(r.URL.Query().Get("kind"))
	ext := ""
	contentType := ""
	switch kind {
	case "pdf":
		ext = ".pdf"
		contentType = "application/pdf"
	case "zip":
		ext = ".zip"
		contentType = "application/zip"
	default:
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, ok := parseArchiveStamp(stamp); !ok {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	body, err := a.readDayArchive(ctx, ownerID, studentKey, doc.Grade, year, planDay, stamp, ext)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			a.writeSafeError(w, r, http.StatusNotFound, "not_found")
			return
		}
		a.mustLogf(r, "curriculum.archive.get", "day", planDay, "kind", kind)
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	writeArchiveFile(w, body, archiveDownloadName(planDay, stamp, ext), contentType)
}
