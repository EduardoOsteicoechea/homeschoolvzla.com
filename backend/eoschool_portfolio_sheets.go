package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
)

const portfolioMaxSheets = 29

type portfolioSheetRef struct {
	Day     int    `json:"day"`
	Section string `json:"section"`
	Sheet   int    `json:"sheet"`
}

type portfolioSheetItem struct {
	Day     int    `json:"day"`
	Section string `json:"section"`
	Sheet   int    `json:"sheet"`
	Label   string `json:"label"`
}

func (a *App) getPortfolioSheetsHandler(w http.ResponseWriter, r *http.Request) {
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	semester, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("semester")))
	if err != nil || !validEoschoolSemester(semester) || studentKey == "" {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	doc, found, err := a.eoschoolCurriculum.Get(r.Context(), ownerID, studentKey)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	sheets, err := a.portfolioSheetCatalog(r.Context(), ownerID, &doc, semester)
	if err != nil {
		a.mustLogf(r, "curriculum.portfolio.sheets", "err", err.Error())
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"studentKey": studentKey,
		"semester":   semester,
		"limit":      portfolioMaxSheets,
		"sheets":     sheets,
	})
}

func (a *App) getPortfolioSheetImageHandler(w http.ResponseWriter, r *http.Request) {
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	day, dayErr := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("day")))
	sheet, sheetErr := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("sheet")))
	if dayErr != nil || sheetErr != nil || studentKey == "" || !validPortfolioSheet(day, sheet, section) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	doc, found, err := a.eoschoolCurriculum.Get(r.Context(), ownerID, studentKey)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if !found || a.s3media == nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	key, err := portfolioSheetKey(ownerID, studentKey, &doc, portfolioSheetRef{Day: day, Section: section, Sheet: sheet})
	if err != nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	body, err := a.s3media.get(r.Context(), key)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			a.writeSafeError(w, r, http.StatusNotFound, "not_found")
			return
		}
		a.mustLogf(r, "curriculum.portfolio.sheet", "err", "s3_get_failed")
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	w.Header().Set("Content-Type", "image/webp")
	w.Header().Set("Cache-Control", "private, max-age=300")
	http.ServeContent(w, r, "hoja.webp", time.Time{}, bytes.NewReader(body))
}

func (a *App) postEoschoolMPPECurriculumPortfolioPreviewHandler(w http.ResponseWriter, r *http.Request) {
	if !a.validOrigin(r) || !a.validCSRF(r) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8192))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var body struct {
		StudentKey string              `json:"studentKey"`
		Semester   int                 `json:"semester"`
		Sheets     []portfolioSheetRef `json:"sheets"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || !validEoschoolSemester(body.Semester) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	picked := uniquePortfolioSheets(body.Sheets)
	if len(picked) == 0 {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Elige al menos una hoja.")
		return
	}
	if len(picked) > portfolioMaxSheets {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "El portafolio admite 29 hojas.")
		return
	}
	for _, ref := range picked {
		if !validPortfolioSheet(ref.Day, ref.Sheet, ref.Section) || portfolioSemester(ref.Day) != body.Semester {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	progress, found, err := a.eoschoolCurriculum.Get(r.Context(), ownerID, studentKey)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if !found || a.s3media == nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	sortPortfolioSheets(picked)
	images := make([]pdf.MPPEEvidenceImage, 0, len(picked))
	learnings := map[int]map[string]string{}
	for _, ref := range picked {
		key, keyErr := portfolioSheetKey(ownerID, studentKey, &progress, ref)
		if keyErr != nil {
			continue
		}
		data, readErr := a.s3media.get(r.Context(), key)
		if readErr != nil || len(data) == 0 || int64(len(data)) > eoschoolCurriculumStudentMaxPhoto {
			if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
				a.mustLogf(r, "curriculum.portfolio.preview", "err", "s3_get_failed")
				a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
				return
			}
			continue
		}
		jpegBytes, jpegErr := eoschoolMaterialBytesToJPEG(data, "image/webp")
		if jpegErr != nil || len(jpegBytes) == 0 {
			continue
		}
		images = append(images, pdf.MPPEEvidenceImage{
			Caption: activityCaption(ref.Day, ref.Section, learningLine(learnings, ref.Day, ref.Section)),
			JPEG:    jpegBytes,
		})
	}
	if len(images) == 0 {
		writeErr(w, r, http.StatusNotFound, "not_found", "Esas hojas ya no están.")
		return
	}
	blocks := []pdf.MPPEEvidenceBlock{{
		Title:  "Portafolio del estudiante",
		Lines:  portfolioCover(progress.studentView(), body.Semester, len(images), outingsInSemester(progress, body.Semester)),
		Images: images,
	}}
	pdfBytes, err := pdf.BuildMPPEEvidencePDF(blocks)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "mppe_curriculum_portfolio_preview", "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"pdf_base64":     base64.StdEncoding.EncodeToString(pdfBytes),
		"page_width_mm":  pdf.EoschoolPageWidthMm,
		"page_height_mm": pdf.EoschoolPageHeightMm,
		"studentKey":     studentKey,
		"semester":       body.Semester,
	})
}

func (a *App) portfolioSheetCatalog(ctx context.Context, ownerID string, doc *EoschoolCurriculumProgressDoc, semester int) ([]portfolioSheetItem, error) {
	if a.homeworkInk == nil || a.s3media == nil || doc == nil {
		return []portfolioSheetItem{}, nil
	}
	marks, err := a.homeworkInk.Marks(ctx, ownerID, doc.StudentKey)
	if err != nil {
		return nil, err
	}
	refs := make([]portfolioSheetRef, 0, len(marks))
	for _, mark := range marks {
		ref := portfolioSheetRef{Day: mark.PlanDay, Section: strings.TrimSpace(mark.SectionID), Sheet: mark.SheetIndex}
		if portfolioSemester(ref.Day) != semester || !validPortfolioSheet(ref.Day, ref.Sheet, ref.Section) {
			continue
		}
		refs = append(refs, ref)
	}
	sortPortfolioSheets(refs)
	present, err := a.portfolioSheetsPresent(ctx, ownerID, doc, refs)
	if err != nil {
		return nil, err
	}
	items := make([]portfolioSheetItem, 0, len(present))
	for _, ref := range present {
		items = append(items, portfolioSheetItem{
			Day:     ref.Day,
			Section: ref.Section,
			Sheet:   ref.Sheet,
			Label:   portfolioSheetLabel(ref),
		})
	}
	return items, nil
}

func (a *App) portfolioSheetsPresent(ctx context.Context, ownerID string, doc *EoschoolCurriculumProgressDoc, refs []portfolioSheetRef) ([]portfolioSheetRef, error) {
	if len(refs) == 0 {
		return []portfolioSheetRef{}, nil
	}
	ok := make([]bool, len(refs))
	var first error
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for i, ref := range refs {
		key, err := portfolioSheetKey(ownerID, doc.StudentKey, doc, ref)
		if err != nil {
			continue
		}
		wg.Add(1)
		go func(i int, key string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			there, err := a.s3media.exists(ctx, key)
			if err != nil {
				mu.Lock()
				if first == nil {
					first = err
				}
				mu.Unlock()
				return
			}
			ok[i] = there
		}(i, key)
	}
	wg.Wait()
	if first != nil {
		return nil, first
	}
	out := make([]portfolioSheetRef, 0, len(refs))
	for i, ref := range refs {
		if ok[i] {
			out = append(out, ref)
		}
	}
	return out, nil
}

func portfolioSheetKey(ownerID, studentKey string, doc *EoschoolCurriculumProgressDoc, ref portfolioSheetRef) (string, error) {
	grade := ""
	if doc != nil {
		grade = doc.Grade
	}
	dayID := "d" + strconv.Itoa(ref.Day)
	attempt := openAttemptNumber(doc, eoschoolCurriculumSectionKey(dayID, ref.Section))
	year := pdf.HomeworkCalendar(ref.Day).Year()
	return classObjectKey(ownerID, studentKey, grade, ref.Section, year, ref.Day, attempt, homeworkSheetPageBase+ref.Sheet)
}

func validPortfolioSheet(day, sheet int, section string) bool {
	if day < s3MediaFromPlanDay || day > mppeCurriculumProgramDayCount || !eoschoolCurriculumSectionIDs[section] || sheet < 1 {
		return false
	}
	pages, ok := pdf.HomeworkSectionSVGs(day, section)
	return ok && sheet <= len(pages)
}

func portfolioSemester(day int) int {
	if day > 100 {
		return 2
	}
	return 1
}

func portfolioSheetLabel(ref portfolioSheetRef) string {
	label := evidenceSectionLabels[ref.Section]
	if label == "" {
		label = ref.Section
	}
	return "Día " + strconv.Itoa(ref.Day) + " · " + label + " · hoja " + strconv.Itoa(ref.Sheet)
}

func uniquePortfolioSheets(refs []portfolioSheetRef) []portfolioSheetRef {
	seen := map[string]struct{}{}
	out := make([]portfolioSheetRef, 0, len(refs))
	for _, ref := range refs {
		ref.Section = strings.TrimSpace(ref.Section)
		id := strconv.Itoa(ref.Day) + ":" + ref.Section + ":" + strconv.Itoa(ref.Sheet)
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, ref)
	}
	return out
}

func sortPortfolioSheets(refs []portfolioSheetRef) {
	sort.SliceStable(refs, func(i, j int) bool {
		if refs[i].Day != refs[j].Day {
			return refs[i].Day < refs[j].Day
		}
		if evidenceSectionRank(refs[i].Section) != evidenceSectionRank(refs[j].Section) {
			return evidenceSectionRank(refs[i].Section) < evidenceSectionRank(refs[j].Section)
		}
		return refs[i].Sheet < refs[j].Sheet
	})
}
