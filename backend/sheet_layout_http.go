package main

import (
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
)

func layoutDaySection(w http.ResponseWriter, r *http.Request) (int, string, bool) {
	day, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("day")))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	if err != nil || day < 1 || day > 200 || pdf.SectionFile(section) == "" {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Elige un día y una materia de la retícula.")
		return 0, "", false
	}
	return day, section, true
}

func (a *App) writeLayoutView(w http.ResponseWriter, r *http.Request, day int, section string, override *pdf.SheetLayout) bool {
	src, ok := pdf.ClassSource(day, section)
	if !ok {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return false
	}
	view, err := pdf.SheetLayoutDocument(day, section, src, override)
	if err != nil {
		log.Printf("sheet_layout request_id=%s day=%d section=%s err=%v", requestID(r), day, section, err)
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return false
	}
	writeJSON(w, http.StatusOK, view)
	return true
}

func (a *App) getSheetLayoutHandler(w http.ResponseWriter, r *http.Request) {
	if a.requireAdminRead(w, r) == nil {
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	day, section, ok := layoutDaySection(w, r)
	if !ok {
		return
	}
	a.writeLayoutView(w, r, day, section, nil)
}

func (a *App) putSheetLayoutHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	if a.requireAdminRead(w, r) == nil {
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	day, section, ok := layoutDaySection(w, r)
	if !ok {
		return
	}
	if a.rejectHomeworkLegacyWrite(w, r, day) {
		return
	}
	var body pdf.SheetLayout
	if readJSON(r, &body) != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if sentence := pdf.ValidateSheetLayout(body); sentence != "" {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", sentence)
		return
	}
	if day < 51 {
		body.HideText = nil
	}
	if err := a.saveSheetLayout(r.Context(), day, section, body); err != nil {
		log.Printf("sheet_layout save request_id=%s day=%d section=%s err=%v", requestID(r), day, section, err)
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	homeworkSheetCounts.Delete(strconv.Itoa(day) + "/" + section)
	a.writeLayoutView(w, r, day, section, &body)
}

func (a *App) previewSheetLayoutHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	if a.requireAdminRead(w, r) == nil {
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	day, section, ok := layoutDaySection(w, r)
	if !ok {
		return
	}
	var body pdf.SheetLayout
	if readJSON(r, &body) != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if sentence := pdf.ValidateSheetLayout(body); sentence != "" {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", sentence)
		return
	}
	if day < 51 {
		body.HideText = nil
	}
	a.writeLayoutView(w, r, day, section, &body)
}
