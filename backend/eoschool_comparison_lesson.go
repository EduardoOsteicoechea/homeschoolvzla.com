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
	References []string `json:"references,omitempty"`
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
	var list []comparisonLesson
	for day := 1; day <= 220; day++ {
		sections, err := readPlanDaySheet(root, day)
		if err != nil {
			continue
		}
		for id, lesson := range sections {
			if _, known := comparisonAreas[id]; known {
				list = append(list, lesson)
			}
		}
	}
	return list
}

func readPlanDaySheet(root string, day int) (map[string]comparisonLesson, error) {
	if root == "" {
		return nil, os.ErrNotExist
	}
	path := filepath.Join(root, "eoschool", "requirements", "curriculum", "day-sheets", "d"+strconv.Itoa(day)+".mppe-day.json")
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var sheet mppeCurriculumDaySheetJSON
	if err := json.Unmarshal(body, &sheet); err != nil {
		return nil, err
	}
	sections := make(map[string]comparisonLesson, len(sheet.Sections))
	for _, section := range sheet.Sections {
		id := strings.TrimSpace(section.ID)
		if id == "" {
			continue
		}
		activities := make([]string, 0, len(section.Activities))
		for _, activity := range section.Activities {
			if line := strings.TrimSpace(activity); line != "" {
				activities = append(activities, line)
			}
		}
		sections[id] = comparisonLesson{
			PlanDay:    day,
			Section:    id,
			Label:      strings.TrimSpace(section.Label),
			Tema:       strings.TrimSpace(section.Objective),
			Topic:      strings.TrimSpace(section.TopicShort),
			Learning:   strings.TrimSpace(section.Learning),
			CanDo:      strings.TrimSpace(section.CanDo),
			Activities: activities,
			References: sectionReferences(section.References),
			HasSheet:   pdf.HomeworkHasSheet(day, id),
		}
	}
	return sections, nil
}

func sectionReferences(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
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
