package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
)

type homeworkInkPut struct {
	StudentKey string `json:"studentKey"`
	PlanDay    int    `json:"planDay"`
	Section    string `json:"section"`
	Sheet      int    `json:"sheet"`
	SVG        string `json:"svg"`
	Merge      bool   `json:"merge"`
}

var homeworkSheetCounts sync.Map

func homeworkSheetCount(planDay int, section string) int {
	key := strconv.Itoa(planDay) + "/" + section
	if cached, ok := homeworkSheetCounts.Load(key); ok {
		return cached.(int)
	}
	pages, ok := pdf.HomeworkSectionSVGs(planDay, section)
	count := 0
	if ok {
		count = len(pages)
	}
	if count > 0 && homeworkHasEvidence(planDay, section) {
		count++
	}
	homeworkSheetCounts.Store(key, count)
	return count
}

func homeworkSheetKind(planDay int, section string, sheet int) string {
	pages, ok := pdf.HomeworkSectionPages(planDay, section)
	if !ok || sheet < 1 {
		return ""
	}
	if sheet <= len(pages) {
		if pages[sheet-1].Kind == pdf.HomeworkKindActivity {
			return pdf.HomeworkKindActivity
		}
		return pdf.HomeworkKindClass
	}
	if homeworkHasEvidence(planDay, section) && sheet == len(pages)+1 {
		return pdf.HomeworkKindEvidence
	}
	return ""
}

func homeworkHasEvidence(planDay int, section string) bool {
	if planDay == 53 || planDay == 54 || (planDay >= 56 && planDay <= 58) {
		return section == "cie" || section == "ia"
	}
	if planDay == 59 || planDay == 60 {
		return false
	}
	return true
}

func (a *App) getEoschoolHomeworkHandler(w http.ResponseWriter, r *http.Request) {
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	rawDay := strings.TrimSpace(r.URL.Query().Get("planDay"))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	if rawDay == "" {
		a.mustLogf(r, "curriculum.homework.days")
		writeJSON(w, http.StatusOK, map[string]any{"days": a.homeworkDayCatalog(r, ownerID, studentKey)})
		return
	}
	planDay, err := strconv.Atoi(rawDay)
	if err != nil || planDay < 1 || planDay > 200 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if section == "" {
		a.mustLogf(r, "curriculum.homework.sections", "day", planDay)
		writeJSON(w, http.StatusOK, map[string]any{
			"planDay":  planDay,
			"sections": homeworkSectionList(planDay),
		})
		return
	}
	if !eoschoolCurriculumSectionIDs[section] {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	a.mustLogf(r, "curriculum.homework.get", "day", planDay, "section", section)
	view, err := a.homeworkView(r, user, ownerID, studentKey, planDay, section)
	if err != nil {
		a.mustLogf(r, "curriculum.homework.get.error", "err", err.Error())
		a.writeSafeError(w, r, http.StatusServiceUnavailable, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func readHomeworkPut(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1_500_000))
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("Content-Encoding")), "gzip") {
		return raw, nil
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(io.LimitReader(zr, 12_000_000))
}

func (a *App) putEoschoolHomeworkHandler(w http.ResponseWriter, r *http.Request) {
	if !a.validOrigin(r) || !a.validCSRF(r) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	raw, err := readHomeworkPut(w, r)
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var body homeworkInkPut
	if err := json.Unmarshal(raw, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	section := strings.TrimSpace(body.Section)
	if body.PlanDay < 1 || body.PlanDay > 200 || !eoschoolCurriculumSectionIDs[section] || body.Sheet < 1 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if body.Sheet > homeworkSheetCount(body.PlanDay, section) || !validHomeworkInkSVG(body.SVG) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	if a.rejectCoordinatorWrite(w, r, user) {
		return
	}
	if a.rejectHomeworkLegacyWrite(w, r, body.PlanDay) {
		return
	}
	kind := homeworkSheetKind(body.PlanDay, section, body.Sheet)
	if user.Role == roleStudent && kind != pdf.HomeworkKindActivity && kind != pdf.HomeworkKindEvidence {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	message, blocked, blockErr := a.homeworkInkBlocked(r, ownerID, studentKey, body.PlanDay, section)
	if blockErr != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if blocked && (!body.Merge || a.homeworkLocked(r, ownerID, studentKey, body.PlanDay, section)) {
		writeErr(w, r, http.StatusConflict, "conflict", message)
		return
	}
	svg := strings.TrimSpace(body.SVG)
	if body.Merge {
		if rows, listErr := a.homeworkInk.List(r.Context(), ownerID, studentKey, body.PlanDay, section); listErr == nil {
			for _, row := range rows {
				if row.SheetIndex == body.Sheet {
					svg = unionSheet(row.SVG, svg)
					break
				}
			}
		}
	}
	saved, err := a.homeworkInk.Upsert(r.Context(), EoschoolHomeworkInk{
		OwnerUserID: ownerID,
		StudentKey:  studentKey,
		PlanDay:     body.PlanDay,
		SectionID:   section,
		SheetIndex:  body.Sheet,
		SVG:         svg,
	})
	if err != nil {
		a.mustLogf(r, "curriculum.homework.put.error", "err", err.Error())
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "curriculum_homework_ink", "ok", user.ID)
	setHomeworkSaveProgress(ownerID, studentKey, body.PlanDay, section, body.Sheet, "ink", "Dibujo guardado en el servidor.")
	progress := a.publishHomeworkSheet(r, ownerID, studentKey, body.PlanDay, section, body.Sheet, saved.SVG)
	a.mustLogf(r, "curriculum.homework.put", "day", body.PlanDay, "section", section, "sheet", body.Sheet, "bytes", len(saved.SVG), "paths", homeworkInkPathCount(saved.SVG), "merge", body.Merge, "stage", progress.Stage)
	writeJSON(w, http.StatusOK, map[string]any{
		"sheet":  saved.SheetIndex,
		"svg":    saved.SVG,
		"server": homeworkSaveProgressJSON(progress),
	})
}

func (a *App) getEoschoolHomeworkSaveHandler(w http.ResponseWriter, r *http.Request) {
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	planDay, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("planDay")))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	sheet, sheetErr := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("sheet")))
	if err != nil || sheetErr != nil || planDay < 1 || planDay > 200 || sheet < 1 || !eoschoolCurriculumSectionIDs[section] {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	progress, found := getHomeworkSaveProgress(ownerID, studentKey, planDay, section, sheet)
	if !found {
		writeJSON(w, http.StatusOK, map[string]any{
			"planDay": planDay,
			"section": section,
			"sheet":   sheet,
			"server":  map[string]string{"stage": "idle", "message": "Sin trabajo en curso en el servidor."},
		})
		return
	}
	a.mustLogf(r, "curriculum.homework.save", "day", planDay, "section", section, "sheet", sheet, "stage", progress.Stage)
	writeJSON(w, http.StatusOK, map[string]any{
		"planDay": planDay,
		"section": section,
		"sheet":   sheet,
		"server":  homeworkSaveProgressJSON(progress),
	})
}

func homeworkSectionList(planDay int) []map[string]any {
	ids := pdf.HomeworkSectionIDs(planDay)
	sections := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		section := map[string]any{"id": id}
		if cached, ok := homeworkSheetCounts.Load(strconv.Itoa(planDay) + "/" + id); ok {
			section["sheets"] = cached
		}
		sections = append(sections, section)
	}
	return sections
}

func (a *App) homeworkDayCatalog(r *http.Request, ownerID, studentKey string) []map[string]any {
	ink := map[string][]int{}
	if a.homeworkInk != nil {
		marks, err := a.homeworkInk.Marks(r.Context(), ownerID, studentKey)
		if err != nil {
			a.mustLogf(r, "curriculum.homework.marks.error", "err", err.Error())
		}
		for _, mark := range marks {
			key := strconv.Itoa(mark.PlanDay) + "/" + mark.SectionID
			ink[key] = append(ink[key], mark.SheetIndex)
		}
	}
	days := make([]map[string]any, 0)
	for day := 1; day <= 200; day++ {
		sections := homeworkSectionList(day)
		if len(sections) == 0 {
			continue
		}
		for _, section := range sections {
			id, _ := section["id"].(string)
			saved := ink[strconv.Itoa(day)+"/"+id]
			if saved == nil {
				saved = []int{}
			}
			sort.Ints(saved)
			section["ink"] = saved
		}
		days = append(days, map[string]any{"planDay": day, "sections": sections})
	}
	return days
}

func (a *App) homeworkLocked(r *http.Request, ownerID, studentKey string, planDay int, section string) bool {
	if a.homeworkLock == nil {
		return false
	}
	locked, err := a.homeworkLock.Locked(r.Context(), ownerID, studentKey, planDay, section)
	if err != nil {
		a.mustLogf(r, "curriculum.homework.lock.read", "err", err.Error())
		return false
	}
	return locked
}

type homeworkLockPut struct {
	StudentKey string `json:"studentKey"`
	PlanDay    int    `json:"planDay"`
	Section    string `json:"section"`
	Locked     bool   `json:"locked"`
}

func (a *App) postEoschoolHomeworkLockHandler(w http.ResponseWriter, r *http.Request) {
	if !a.validOrigin(r) || !a.validCSRF(r) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8192))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var body homeworkLockPut
	if err := json.Unmarshal(raw, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	section := strings.TrimSpace(body.Section)
	if body.PlanDay < 1 || body.PlanDay > 200 || !eoschoolCurriculumSectionIDs[section] {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	if user.Role != roleAdmin {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	if a.rejectHomeworkLegacyWrite(w, r, body.PlanDay) {
		return
	}
	if a.homeworkLock == nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if !body.Locked && a.homeworkFrozen(r.Context(), ownerID, studentKey, body.PlanDay, section) {
		writeErr(w, r, http.StatusConflict, "conflict", "Este día ya pasó.")
		return
	}
	if err := a.homeworkLock.Set(r.Context(), ownerID, studentKey, body.PlanDay, section, body.Locked); err != nil {
		a.mustLogf(r, "curriculum.homework.lock.write", "err", err.Error())
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "curriculum_homework_lock", "ok", user.ID)
	a.mustLogf(r, "curriculum.homework.lock", "day", body.PlanDay, "section", section, "locked", body.Locked)
	writeJSON(w, http.StatusOK, map[string]any{"locked": body.Locked})
}

func homeworkPhotoNamesFrom(doc EoschoolCurriculumProgressDoc, planDay int, section string) []string {
	if !eoschoolCurriculumSectionIDs[section] {
		return []string{}
	}
	key := eoschoolCurriculumSectionKey("d"+strconv.Itoa(planDay), section)
	names := eoschoolActivityPhotoSlots(doc, key)
	if len(names) > activityPhotoLimit(key) {
		names = names[:activityPhotoLimit(key)]
	}
	if names == nil {
		return []string{}
	}
	return names
}

func (a *App) homeworkPhotoNames(ctx context.Context, ownerID, studentKey string, planDay int, section string) []string {
	if !eoschoolCurriculumSectionIDs[section] || a.eoschoolCurriculum == nil {
		return []string{}
	}
	doc, found, err := a.eoschoolCurriculum.GetWithoutInks(ctx, ownerID, studentKey)
	if err != nil || !found {
		return []string{}
	}
	return homeworkPhotoNamesFrom(doc, planDay, section)
}

func appendPhotoSheets(planDay int, section string, sheets []map[string]any) []map[string]any {
	if !eoschoolCurriculumSectionIDs[section] || len(sheets) == 0 || !homeworkHasEvidence(planDay, section) {
		return sheets
	}
	start := len(sheets)
	return append(sheets, map[string]any{
		"index":         start + 1,
		"backgroundSvg": pdf.HomeworkPhotoSVG(planDay, section, start+1),
		"kind":          pdf.HomeworkKindEvidence,
		"regions":       []pdf.HomeworkRegion{},
	})
}

// appendStoredPhotoSheets keeps the image sheet only when the class has photos.
// An empty sheet stays in the editor so the child can load images, and it is
// left out of reprint, review, and any stored copy.
func appendStoredPhotoSheets(planDay int, section string, sheets []map[string]any, photos []string) []map[string]any {
	if activityPhotosFilled(photos) == 0 {
		return sheets
	}
	return appendPhotoSheets(planDay, section, sheets)
}

func (a *App) homeworkView(r *http.Request, user *User, ownerID, studentKey string, planDay int, section string) (map[string]any, error) {
	pages := a.homeworkSheetDetail(r, ownerID, studentKey, planDay, section)
	photos := a.homeworkPhotoNames(r.Context(), ownerID, studentKey, planDay, section)
	sheets := make([]map[string]any, 0, len(pages)+2)
	for i, page := range pages {
		kind := page.Kind
		if kind != pdf.HomeworkKindActivity {
			kind = pdf.HomeworkKindClass
		}
		regions := page.Regions
		if kind != pdf.HomeworkKindActivity || regions == nil {
			regions = []pdf.HomeworkRegion{}
		}
		sheet := map[string]any{
			"index":         i + 1,
			"backgroundSvg": page.SVG,
			"kind":          kind,
			"regions":       regions,
		}
		if len(page.Units) > 0 {
			sheet["units"] = page.Units
		}
		sheets = append(sheets, sheet)
	}
	if photos, custom := a.publishedEvidencePhotos(planDay, section); custom && homeworkHasEvidence(planDay, section) {
		start := len(sheets)
		sheets = append(sheets, map[string]any{
			"index":         start + 1,
			"backgroundSvg": pdf.HomeworkEvidenceSVG(planDay, section, start+1, photos),
			"kind":          pdf.HomeworkKindEvidence,
			"regions":       []pdf.HomeworkRegion{},
		})
	} else {
		sheets = appendPhotoSheets(planDay, section, sheets)
	}
	inks := []map[string]any{}
	if a.homeworkInk != nil {
		rows, err := a.homeworkInk.List(r.Context(), ownerID, studentKey, planDay, section)
		if err != nil {
			a.mustLogf(r, "curriculum.homework.list.error", "err", err.Error())
			return nil, err
		}
		for _, row := range rows {
			if !validHomeworkInkSVG(row.SVG) {
				continue
			}
			svg := row.SVG
			if !homeworkLegacyReadOnly(planDay) && (len(svg) > inkCompactTriggerBytes || strings.Contains(svg, "data-spine=")) {
				compact := compactInkSVG(svg)
				if len(compact) < len(svg) && validHomeworkInkSVG(compact) && homeworkInkHasPaths(compact) {
					svg = compact
					saved := row
					saved.SVG = compact
					go func(next EoschoolHomeworkInk) {
						saveCtx, saveCancel := context.WithTimeout(context.Background(), 8*time.Second)
						defer saveCancel()
						_, _ = a.homeworkInk.Upsert(saveCtx, next)
					}(saved)
				}
			}
			inks = append(inks, map[string]any{"index": row.SheetIndex, "svg": svg})
		}
	}
	if schoolDayPassed(planDay) && a.eoschoolCurriculum != nil {
		key := eoschoolCurriculumSectionKey("d"+strconv.Itoa(planDay), section)
		snaps, err := a.eoschoolCurriculum.AttemptInks(r.Context(), ownerID, studentKey, key, 1)
		if err == nil {
			have := map[int]bool{}
			for _, ink := range inks {
				svg, _ := ink["svg"].(string)
				index, _ := ink["index"].(int)
				if homeworkInkHasPaths(svg) {
					have[index] = true
				}
			}
			for _, snap := range snaps {
				if have[snap.Index] || !homeworkInkHasPaths(snap.SVG) {
					continue
				}
				inks = append(inks, map[string]any{"index": snap.Index, "svg": snap.SVG})
			}
		}
	}
	cols := pdf.HomeworkColumns()
	columns := make([]map[string]any, 0, len(cols))
	for _, col := range cols {
		columns = append(columns, map[string]any{"x": col.X, "y": col.Y, "w": col.W, "h": col.H})
	}
	frozen := a.homeworkFrozen(r.Context(), ownerID, studentKey, planDay, section)
	legacy := homeworkLegacyReadOnly(planDay)
	inkPaths := 0
	for _, ink := range inks {
		svg, _ := ink["svg"].(string)
		inkPaths += homeworkInkPathCount(svg)
	}
	areaCount := 0
	for _, sheet := range sheets {
		if regions, ok := sheet["regions"].([]pdf.HomeworkRegion); ok {
			areaCount += len(regions)
		}
	}
	a.mustLogf(r, "curriculum.homework.get.ink", "day", planDay, "section", section, "sheets", len(sheets), "paths", inkPaths, "areas", areaCount)
	return map[string]any{
		"planDay":        planDay,
		"section":        section,
		"pageWidthMm":    pdf.HomeworkPageWidthMm,
		"pageHeightMm":   pdf.HomeworkPageHeightMm,
		"marginMm":       pdf.HomeworkMarginMm,
		"gutterMm":       pdf.HomeworkGutterMm,
		"columns":        columns,
		"sheets":         sheets,
		"photos":         photos,
		"inks":           inks,
		"locked":         a.homeworkLocked(r, ownerID, studentKey, planDay, section) || frozen || legacy || (user != nil && user.Role == roleCoordinator),
		"readOnly":       frozen || legacy || (user != nil && user.Role == roleCoordinator),
		"elapsedSeconds": a.homeworkElapsed(r.Context(), ownerID, studentKey, planDay, section),
		"canLock":        user != nil && user.Role == roleAdmin && !legacy,
		"canGrade":       user != nil && (user.Role == roleAdmin || user.Role == roleTutor) && !legacy,
	}, nil
}

func (a *App) homeworkElapsed(ctx context.Context, ownerID, studentKey string, planDay int, section string) int {
	if a.eoschoolCurriculum == nil {
		return 0
	}
	doc, found, err := a.eoschoolCurriculum.GetWithoutInks(ctx, ownerID, studentKey)
	if err != nil || !found || doc.HomeworkElapsed == nil {
		return 0
	}
	return doc.HomeworkElapsed[eoschoolCurriculumSectionKey("d"+strconv.Itoa(planDay), section)]
}

func (a *App) putHomeworkTimeHandler(w http.ResponseWriter, r *http.Request) {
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
		StudentKey string `json:"studentKey"`
		PlanDay    int    `json:"planDay"`
		Section    string `json:"section"`
		Seconds    int    `json:"seconds"`
	}
	if err = json.Unmarshal(raw, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	section := strings.TrimSpace(body.Section)
	if body.PlanDay < 1 || body.PlanDay > 200 || !eoschoolCurriculumSectionIDs[section] || body.Seconds < 0 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if body.Seconds > 24*60*60 {
		body.Seconds = 24 * 60 * 60
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	if a.rejectCoordinatorWrite(w, r, user) {
		return
	}
	if a.rejectHomeworkLegacyWrite(w, r, body.PlanDay) {
		return
	}
	if a.eoschoolCurriculum == nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	key := eoschoolCurriculumSectionKey("d"+strconv.Itoa(body.PlanDay), section)
	stopped := a.homeworkFrozen(r.Context(), ownerID, studentKey, body.PlanDay, section)
	stored, err := a.eoschoolCurriculum.BumpHomeworkElapsed(r.Context(), ownerID, studentKey, key, body.Seconds)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "curriculum_homework_time", "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]any{"seconds": stored, "stopped": stopped})
}

func (a *App) homeworkFrozen(_ context.Context, _, _ string, planDay int, _ string) bool {
	return homeworkLegacyReadOnly(planDay) || schoolDayPassed(planDay)
}

// homeworkInkBlocked stops a drawing that would replace a closed or already graded sheet.
// A past day with no grade still accepts the drawing waiting on the device.
// Days before 56 stay read-only even when that past day has no grade.
func (a *App) homeworkInkBlocked(r *http.Request, ownerID, studentKey string, planDay int, section string) (string, bool, error) {
	if homeworkLegacyReadOnly(planDay) {
		return "Esta semana es solo lectura.", true, nil
	}
	if a.homeworkLocked(r, ownerID, studentKey, planDay, section) {
		return "La hoja está cerrada.", true, nil
	}
	if !schoolDayPassed(planDay) {
		return "", false, nil
	}
	held, err := a.homeworkGradeHeld(r.Context(), ownerID, studentKey, planDay, section)
	if err != nil {
		return "", false, err
	}
	if held {
		return "La hoja está cerrada.", true, nil
	}
	return "", false, nil
}

func (a *App) homeworkGradeHeld(ctx context.Context, ownerID, studentKey string, planDay int, section string) (bool, error) {
	if a.eoschoolCurriculum == nil {
		return false, nil
	}
	doc, found, err := a.eoschoolCurriculum.GetWithoutInks(ctx, ownerID, studentKey)
	if err != nil {
		return false, err
	}
	if !found {
		return true, nil
	}
	key := eoschoolCurriculumSectionKey("d"+strconv.Itoa(planDay), section)
	if _, ok := doc.ActivityScores[key]; ok {
		return true, nil
	}
	_, graded := latestGradedAttempt(doc.HomeworkAttempts[key])
	return graded, nil
}

func schoolDayPassed(planDay int) bool {
	loc, err := time.LoadLocation("America/Caracas")
	if err != nil {
		loc = time.FixedZone("VET", -4*60*60)
	}
	now := time.Now().In(loc)
	today := now.Format("2006-01-02")
	day := pdf.HomeworkCalendar(planDay).Format("2006-01-02")
	return day < today
}

func (a *App) drawingInks(ctx context.Context, ownerID, studentKey string, planDay int, section string) []EoschoolHomeworkInkSnap {
	if a.homeworkInk == nil {
		return nil
	}
	rows, err := a.homeworkInk.List(ctx, ownerID, studentKey, planDay, section)
	if err != nil {
		return nil
	}
	out := make([]EoschoolHomeworkInkSnap, 0, len(rows))
	for _, row := range rows {
		if !validHomeworkInkSVG(row.SVG) || !strings.Contains(row.SVG, "<path") {
			continue
		}
		out = append(out, EoschoolHomeworkInkSnap{Index: row.SheetIndex, SVG: row.SVG})
	}
	return out
}

func (a *App) keepAttemptDrawing(ctx context.Context, ownerID, studentKey string, planDay int, section string) []EoschoolHomeworkInkSnap {
	if a.eoschoolCurriculum == nil {
		return a.drawingInks(ctx, ownerID, studentKey, planDay, section)
	}
	key := eoschoolCurriculumSectionKey("d"+strconv.Itoa(planDay), section)
	doc, found, err := a.eoschoolCurriculum.Get(ctx, ownerID, studentKey)
	if err != nil || !found {
		return a.drawingInks(ctx, ownerID, studentKey, planDay, section)
	}
	if saved := inksForAttempt(doc.HomeworkAttempts[key], 1); len(saved) > 0 {
		return saved
	}
	// A later attempt is open. The live ink belongs to that attempt, not to the graded one.
	if openAttemptNumber(&doc, key) != 1 {
		return nil
	}
	snaps := a.drawingInks(ctx, ownerID, studentKey, planDay, section)
	if len(snaps) == 0 {
		return nil
	}
	needs := false
	for _, item := range doc.HomeworkAttempts[key] {
		if item.N == 1 {
			needs = true
		}
	}
	if !needs {
		return snaps
	}
	_, _ = a.eoschoolCurriculum.UpdateStudent(ctx, ownerID, studentKey, func(row *EoschoolCurriculumProgressDoc) error {
		list := row.HomeworkAttempts[key]
		for i := range list {
			if list[i].N == 1 && len(list[i].Inks) == 0 {
				list[i].Inks = snaps
				row.HomeworkAttempts[key] = list
				break
			}
		}
		return nil
	})
	return snaps
}

func (a *App) homeworkSheetPages(r *http.Request, ownerID, studentKey string, planDay int, section string) []string {
	pages := a.homeworkSheetDetail(r, ownerID, studentKey, planDay, section)
	out := make([]string, len(pages))
	for i, page := range pages {
		out[i] = page.SVG
	}
	return out
}

func (a *App) homeworkSheetDetail(r *http.Request, ownerID, studentKey string, planDay int, section string) []pdf.HomeworkPage {
	pages, ok := pdf.HomeworkSectionPages(planDay, section)
	if !ok {
		return nil
	}
	return a.applyStoredUnits(r.Context(), planDay, section, pages)
}

func (a *App) getHomeworkAttemptsHandler(w http.ResponseWriter, r *http.Request) {
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	planDay, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("planDay")))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	if err != nil || planDay < 1 || planDay > 200 || !eoschoolCurriculumSectionIDs[section] {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	doc, found, err := a.eoschoolCurriculum.GetWithoutInks(r.Context(), ownerID, studentKey)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if found {
		doc = a.restorePastScores(r.Context(), ownerID, studentKey, doc)
		doc = a.settleDay52IA(r.Context(), ownerID, studentKey, doc)
		doc = a.settleLongProducts(r.Context(), ownerID, studentKey, doc)
	}
	key := eoschoolCurriculumSectionKey("d"+strconv.Itoa(planDay), section)
	attempts := []EoschoolHomeworkAttempt{}
	retry := 0
	if found {
		if doc.HomeworkAttempts != nil && doc.HomeworkAttempts[key] != nil {
			attempts = doc.HomeworkAttempts[key]
		}
		if doc.HomeworkRetry != nil {
			retry = doc.HomeworkRetry[key]
		}
		if len(inksForAttempt(attempts, 1)) == 0 && len(attempts) > 0 {
			if saved := a.keepAttemptDrawing(r.Context(), ownerID, studentKey, planDay, section); len(saved) > 0 {
				for i := range attempts {
					if attempts[i].N == 1 {
						attempts[i].Inks = saved
					}
				}
			}
		}
	}
	next := 0
	if len(attempts) > 0 {
		candidate := attempts[len(attempts)-1].N + 1
		if candidate == 2 {
			candidate = 3
		}
		if retry != candidate {
			next = candidate
		}
	}
	_, attemptCount, openAttempt := homeworkAttemptCatalog(&doc, key, homeworkSheetCount(planDay, section))
	out := map[string]any{
		"attempts":     homeworkAttemptList(attempts),
		"attemptCount": attemptCount,
		"openAttempt":  openAttempt,
		"retry":        retry,
		"next":         next,
	}
	if rawN := strings.TrimSpace(r.URL.Query().Get("n")); rawN != "" {
		n, nErr := strconv.Atoi(rawN)
		sourceN := n
		kind := "drawing"
		if n == 2 && len(fillsFromAttempt(attempts, 2)) == 0 {
			sourceN = 1
			kind = "reprint"
		}
		fills := fillsFromAttempt(attempts, sourceN)
		if nErr != nil || n < 1 || len(fills) == 0 {
			writeErr(w, r, http.StatusNotFound, "not_found", "Ese intento no está.")
			return
		}
		pages, ok := pdf.HomeworkSectionSVGs(planDay, section)
		if kind == "reprint" {
			kind = "drawing"
		}
		if !ok || len(pages) == 0 {
			a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
			return
		}
		names := []string{}
		if found {
			names = homeworkPhotoNamesFrom(doc, planDay, section)
		}
		sheets := make([]map[string]any, 0, len(pages)+2)
		for i, svg := range pages {
			sheets = append(sheets, map[string]any{"index": i + 1, "backgroundSvg": svg})
		}
		sheets = appendStoredPhotoSheets(planDay, section, sheets, names)
		out["kind"] = kind
		out["photos"] = names
		out["sheets"] = sheets
		if kind == "drawing" {
			saved := inksForAttempt(attempts, sourceN)
			if sourceN == 1 && len(saved) == 0 {
				saved = a.keepAttemptDrawing(r.Context(), ownerID, studentKey, planDay, section)
			}
			out["inks"] = saved
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func homeworkAttemptList(list []EoschoolHomeworkAttempt) []EoschoolHomeworkAttempt {
	out := make([]EoschoolHomeworkAttempt, len(list))
	for i, item := range list {
		item.Inks = nil
		out[i] = item
	}
	return out
}

func inksForAttempt(list []EoschoolHomeworkAttempt, n int) []EoschoolHomeworkInkSnap {
	for _, item := range list {
		if item.N == n && len(item.Inks) > 0 {
			return item.Inks
		}
	}
	return nil
}

func (a *App) postHomeworkAttemptHandler(w http.ResponseWriter, r *http.Request) {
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
		StudentKey string `json:"studentKey"`
		PlanDay    int    `json:"planDay"`
		Section    string `json:"section"`
	}
	if err = json.Unmarshal(raw, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	section := strings.TrimSpace(body.Section)
	if body.PlanDay < 1 || body.PlanDay > 200 || !eoschoolCurriculumSectionIDs[section] {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	if user.Role != roleAdmin {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	if a.rejectHomeworkLegacyWrite(w, r, body.PlanDay) {
		return
	}
	doc, found, err := a.eoschoolCurriculum.GetWithoutInks(r.Context(), ownerID, studentKey)
	if err != nil || !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	key := eoschoolCurriculumSectionKey("d"+strconv.Itoa(body.PlanDay), section)
	list := doc.HomeworkAttempts[key]
	if len(list) == 0 {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Primero hay que corregir el intento 1.")
		return
	}
	next := list[len(list)-1].N + 1
	if next == 2 {
		next = 3
	}
	if doc.HomeworkRetry != nil && doc.HomeworkRetry[key] == next {
		writeErr(w, r, http.StatusConflict, "conflict", "Ese intento ya está abierto.")
		return
	}
	if a.homeworkInk != nil {
		a.keepAttemptDrawing(r.Context(), ownerID, studentKey, body.PlanDay, section)
	}
	if _, err = a.eoschoolCurriculum.UpdateStudent(r.Context(), ownerID, studentKey, func(row *EoschoolCurriculumProgressDoc) error {
		if row.HomeworkRetry == nil {
			row.HomeworkRetry = map[string]int{}
		}
		row.HomeworkRetry[key] = next
		return nil
	}); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if a.homeworkInk != nil {
		if err = a.homeworkInk.Clear(r.Context(), ownerID, studentKey, body.PlanDay, section); err != nil {
			a.mustLogf(r, "curriculum.homework.attempt.clear", "err", err.Error())
			a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
			return
		}
	}
	a.auditEvent(r, "homework_attempt", "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]any{"attempt": next})
}
