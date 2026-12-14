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
	Week    int    `json:"week"`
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
	if !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	ref := portfolioSheetRef{Day: day, Section: section, Sheet: sheet}
	body, err := a.portfolioSheetWebP(r.Context(), ownerID, studentKey, &doc, ref)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			a.writeSafeError(w, r, http.StatusNotFound, "not_found")
			return
		}
		a.mustLogf(r, "curriculum.portfolio.sheet", "err", "sheet_read_failed")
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
	if !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	sortPortfolioSheets(picked)
	images := make([]pdf.MPPEEvidenceImage, 0, len(picked))
	learnings := map[int]map[string]string{}
	for _, ref := range picked {
		data, readErr := a.portfolioSheetWebP(r.Context(), ownerID, studentKey, &progress, ref)
		if readErr != nil || len(data) == 0 || int64(len(data)) > eoschoolCurriculumStudentMaxPhoto {
			if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
				a.mustLogf(r, "curriculum.portfolio.preview", "err", "sheet_read_failed")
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

func (a *App) portfolioSheetCatalog(_ context.Context, _ string, doc *EoschoolCurriculumProgressDoc, semester int) ([]portfolioSheetItem, error) {
	if doc == nil {
		return []portfolioSheetItem{}, nil
	}
	from, to := semesterDayRange(semester)
	refs := make([]portfolioSheetRef, 0)
	for day := from; day <= to; day++ {
		refs = append(refs, portfolioDaySheets(day, doc)...)
	}
	sortPortfolioSheets(refs)
	items := make([]portfolioSheetItem, 0, len(refs))
	for _, ref := range refs {
		items = append(items, portfolioSheetItem{
			Day:     ref.Day,
			Week:    portfolioWeek(ref.Day),
			Section: ref.Section,
			Sheet:   ref.Sheet,
			Label:   portfolioSheetLabel(ref),
		})
	}
	return items, nil
}

func portfolioDaySheets(day int, doc *EoschoolCurriculumProgressDoc) []portfolioSheetRef {
	refs := make([]portfolioSheetRef, 0)
	for _, section := range pdf.HomeworkSectionIDs(day) {
		pages, ok := pdf.HomeworkSectionPages(day, section)
		if !ok {
			continue
		}
		for i := range pages {
			refs = append(refs, portfolioSheetRef{Day: day, Section: section, Sheet: i + 1})
		}
		if doc != nil && homeworkEvidenceSheet(day, section, len(pages)+1) && activityPhotosFilled(homeworkPhotoNamesFrom(*doc, day, section)) > 0 {
			refs = append(refs, portfolioSheetRef{Day: day, Section: section, Sheet: len(pages) + 1})
		}
	}
	return refs
}

func homeworkEvidenceSheet(day int, section string, sheet int) bool {
	pages, ok := pdf.HomeworkSectionPages(day, section)
	return ok && len(pages) > 0 && sheet == len(pages)+1
}

func (a *App) portfolioSheetWebP(ctx context.Context, ownerID, studentKey string, doc *EoschoolCurriculumProgressDoc, ref portfolioSheetRef) ([]byte, error) {
	pages, ok := pdf.HomeworkSectionPages(ref.Day, ref.Section)
	pageCount := 0
	if ok {
		pageCount = len(pages)
	}
	if homeworkEvidenceSheet(ref.Day, ref.Section, ref.Sheet) && (doc == nil || activityPhotosFilled(homeworkPhotoNamesFrom(*doc, ref.Day, ref.Section)) == 0) {
		return nil, os.ErrNotExist
	}
	if a.s3media != nil && ref.Day >= s3MediaFromPlanDay && ref.Sheet >= 1 && ref.Sheet <= pageCount {
		key, err := portfolioSheetKey(ownerID, studentKey, doc, ref)
		if err == nil {
			data, getErr := a.s3media.get(ctx, key)
			if getErr == nil && len(data) > 0 && int64(len(data)) <= eoschoolCurriculumStudentMaxPhoto {
				return data, nil
			}
			if getErr != nil && !errors.Is(getErr, os.ErrNotExist) {
				return nil, getErr
			}
		}
	}
	body, err := a.rasterPortfolioSheet(ctx, ownerID, studentKey, ref, pages)
	if err != nil || !homeworkEvidenceSheet(ref.Day, ref.Section, ref.Sheet) || doc == nil {
		return body, err
	}
	names := homeworkPhotoNamesFrom(*doc, ref.Day, ref.Section)
	if activityPhotosFilled(names) == 0 {
		return nil, os.ErrNotExist
	}
	photos := make([][]byte, 0, len(names))
	dayID := "d" + strconv.Itoa(ref.Day)
	for _, name := range names {
		if !validEoschoolActivityPhotoName(name) {
			photos = append(photos, nil)
			continue
		}
		data, readErr := a.readClassPhoto(ctx, ownerID, studentKey, dayID, ref.Section, name, classPhotoObjectKey(*doc, name))
		if readErr != nil || len(data) == 0 {
			photos = append(photos, nil)
			continue
		}
		photos = append(photos, data)
	}
	return composeEvidenceWebP(body, photos)
}

func (a *App) rasterPortfolioSheet(ctx context.Context, ownerID, studentKey string, ref portfolioSheetRef, pages []pdf.HomeworkPage) ([]byte, error) {
	bg := ""
	if ref.Sheet >= 1 && ref.Sheet <= len(pages) {
		bg = pages[ref.Sheet-1].SVG
	} else if homeworkEvidenceSheet(ref.Day, ref.Section, ref.Sheet) {
		bg = pdf.HomeworkPhotoSVG(ref.Day, ref.Section, ref.Sheet)
	}
	if strings.TrimSpace(bg) == "" {
		return nil, os.ErrNotExist
	}
	ink := ""
	if a.homeworkInk != nil {
		rows, err := a.homeworkInk.List(ctx, ownerID, studentKey, ref.Day, ref.Section)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.SheetIndex == ref.Sheet {
				ink = row.SVG
			}
		}
	}
	return rasterHomeworkWebP(composeHomeworkSVG(bg, ink))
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
	if day < 1 || day > mppeCurriculumProgramDayCount || !eoschoolCurriculumSectionIDs[section] || sheet < 1 {
		return false
	}
	pages, ok := pdf.HomeworkSectionPages(day, section)
	if !ok {
		return false
	}
	if sheet <= len(pages) {
		return true
	}
	return homeworkEvidenceSheet(day, section, sheet)
}

func portfolioWeek(day int) int {
	if day < 1 {
		return 0
	}
	return (day-1)/5 + 1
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
	return "S" + strconv.Itoa(portfolioWeek(ref.Day)) + " · Día " + strconv.Itoa(ref.Day) + " · " + label + " · hoja " + strconv.Itoa(ref.Sheet)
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

func portfolioSectionRank(id string) int {
	order := []string{"bib", "len", "ide", "cie", "mat", "eng", "ia"}
	for i, section := range order {
		if section == id {
			return i
		}
	}
	return len(order)
}

func sortPortfolioSheets(refs []portfolioSheetRef) {
	sort.SliceStable(refs, func(i, j int) bool {
		if refs[i].Day != refs[j].Day {
			return refs[i].Day < refs[j].Day
		}
		if portfolioSectionRank(refs[i].Section) != portfolioSectionRank(refs[j].Section) {
			return portfolioSectionRank(refs[i].Section) < portfolioSectionRank(refs[j].Section)
		}
		return refs[i].Sheet < refs[j].Sheet
	})
}
