package main

import (
	"net/http"
)

// Days before v2 stay exactly as saved. Weeks 1 to 11 are visible and read-only.
func homeworkLegacyReadOnly(planDay int) bool {
	return planDay > 0 && planDay < homeworkV2FromDay
}

func (a *App) rejectHomeworkLegacyWrite(w http.ResponseWriter, r *http.Request, planDay int) bool {
	if !homeworkLegacyReadOnly(planDay) {
		return false
	}
	writeErr(w, r, http.StatusConflict, "conflict", "Esta semana es solo lectura.")
	return true
}
