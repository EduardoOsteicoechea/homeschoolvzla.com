package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
)

type comparisonLesson struct {
	PlanDay    int      `json:"planDay"`
	Section    string   `json:"section"`
	Label      string   `json:"label"`
	Tema       string   `json:"tema"`
	Topic      string   `json:"topic"`
	Learning   string   `json:"learning"`
	CanDo      string   `json:"canDo,omitempty"`
	Activities []string `json:"activities,omitempty"`
	HasSheet   bool     `json:"hasSheet"`
}

var lessonState struct {
	mu    sync.Mutex
	root  string
	list  []comparisonLesson
	ready bool
}

func comparisonLessons() []comparisonLesson {
	root := comparisonHTMLRoot()
	lessonState.mu.Lock()
	defer lessonState.mu.Unlock()
	if lessonState.ready && lessonState.root == root {
		return lessonState.list
	}
	lessonState.root = root
	lessonState.ready = true
	lessonState.list = scanComparisonLessons(root)
	return lessonState.list
}

func scanComparisonLessons(root string) []comparisonLesson {
	if root == "" {
		return nil
	}
	dir := filepath.Join(root, "eoschool", "requirements", "curriculum", "day-sheets")
	var list []comparisonLesson
	for day := 1; day <= 220; day++ {
		body, err := os.ReadFile(filepath.Join(dir, "d"+strconv.Itoa(day)+".mppe-day.json"))
		if err != nil {
			continue
		}
		var sheet struct {
			Sections []struct {
				ID         string   `json:"id"`
				Label      string   `json:"label"`
				Objective  string   `json:"objective"`
				TopicShort string   `json:"topicShort"`
				Learning   string   `json:"learning"`
				CanDo      string   `json:"canDo"`
				Activities []string `json:"activities"`
			} `json:"sections"`
		}
		if json.Unmarshal(body, &sheet) != nil {
			continue
		}
		for _, section := range sheet.Sections {
			id := strings.TrimSpace(section.ID)
			if _, known := comparisonAreas[id]; !known {
				continue
			}
			activities := make([]string, 0, len(section.Activities))
			for _, activity := range section.Activities {
				line := strings.TrimSpace(activity)
				if line != "" {
					activities = append(activities, line)
				}
			}
			list = append(list, comparisonLesson{
				PlanDay:    day,
				Section:    id,
				Label:      strings.TrimSpace(section.Label),
				Tema:       strings.TrimSpace(section.Objective),
				Topic:      strings.TrimSpace(section.TopicShort),
				Learning:   strings.TrimSpace(section.Learning),
				CanDo:      strings.TrimSpace(section.CanDo),
				Activities: activities,
				HasSheet:   pdf.HomeworkHasSheet(day, id),
			})
		}
	}
	return list
}

func lessonBetter(next, current comparisonLesson) bool {
	if next.HasSheet != current.HasSheet {
		return next.HasSheet
	}
	return next.PlanDay < current.PlanDay
}

func lessonFor(area, learning string, lessons []comparisonLesson) (comparisonLesson, bool) {
	want := comparisonNorm(learning)
	if want == "" {
		return comparisonLesson{}, false
	}
	var exact comparisonLesson
	exactOK := false
	var fuzzy comparisonLesson
	fuzzyOK := false
	fuzzyLen := 0
	for _, item := range lessons {
		if item.Section != area {
			continue
		}
		got := comparisonNorm(item.Learning)
		if got == "" {
			continue
		}
		if got == want || comparisonShares(item.Learning, learning) {
			if !exactOK || lessonBetter(item, exact) {
				exact = item
				exactOK = true
			}
			continue
		}
		if len([]rune(got)) < 40 || len([]rune(want)) < 40 {
			continue
		}
		if !strings.Contains(got, want) && !strings.Contains(want, got) {
			continue
		}
		n := len([]rune(got))
		if !fuzzyOK || n > fuzzyLen || (n == fuzzyLen && lessonBetter(item, fuzzy)) {
			fuzzy = item
			fuzzyOK = true
			fuzzyLen = n
		}
	}
	if exactOK {
		return exact, true
	}
	return fuzzy, fuzzyOK
}

func (a *App) getEoschoolComparisonSheetHandler(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	planDay, err := strconv.Atoi(strings.TrimSpace(query.Get("planDay")))
	section := strings.TrimSpace(query.Get("section"))
	if err != nil || planDay < 1 || planDay > 220 || !eoschoolCurriculumSectionIDs[section] {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	pages, ok := pdf.HomeworkSectionSVGs(planDay, section)
	if !ok || len(pages) == 0 {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	a.mustLogf(r, "curriculum.comparison.sheet", "planDay", planDay, "section", section, "pages", len(pages))
	writeJSON(w, http.StatusOK, map[string]any{
		"planDay": planDay,
		"section": section,
		"pages":   pages,
	})
}
