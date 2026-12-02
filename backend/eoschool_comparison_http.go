package main

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed grade3-standards-crosswalk.json
var comparisonEmbed []byte

const comparisonFileName = "grade3-standards-crosswalk.json"

var comparisonBand = regexp.MustCompile(`Y3-4|Y3–4|KS2|3-5|3–5|Spoken|MS-|AC9HP4|AC9TD[EI]4|AC9A(?:DA|DR|MA|MU|VA)4`)

var comparisonAreas = map[string]struct{}{
	"len": {},
	"mat": {},
	"cie": {},
	"ide": {},
}

type comparisonFile struct {
	Areas []comparisonArea `json:"areas"`
}

type comparisonArea struct {
	ID    string          `json:"id"`
	Title string          `json:"title"`
	Rows  []comparisonRow `json:"rows"`
}

type comparisonRow struct {
	UnitTitle string         `json:"unitTitle"`
	Learning  string         `json:"learning"`
	US        comparisonCell `json:"us"`
	UK        comparisonCell `json:"uk"`
	AU        comparisonCell `json:"au"`
}

type comparisonCell struct {
	Code string `json:"code"`
	Text string `json:"text"`
	Fit  string `json:"fit"`
	Href string `json:"href"`
}

type comparisonPlace struct {
	Title    string `json:"title"`
	Text     string `json:"text"`
	Code     string `json:"code,omitempty"`
	Href     string `json:"href,omitempty"`
	Fit      string `json:"fit,omitempty"`
	FitLabel string `json:"fitLabel,omitempty"`
	Stars    int    `json:"stars"`
	Best     bool   `json:"best"`
}

type comparisonGroup struct {
	ID    string           `json:"id"`
	Title string           `json:"title"`
	Rows  []comparisonItem `json:"rows"`
}

type comparisonItem struct {
	ID       string            `json:"id"`
	Tone     string            `json:"tone"`
	Learning string            `json:"learning"`
	Places   []comparisonPlace `json:"places"`
	Lesson   *comparisonLesson `json:"lesson,omitempty"`
}

type comparisonAreaResponse struct {
	Area   string            `json:"area"`
	Title  string            `json:"title"`
	Groups []comparisonGroup `json:"groups"`
}

type comparisonClassResponse struct {
	PlanDay   int               `json:"planDay"`
	Section   string            `json:"section"`
	Tema      string            `json:"tema"`
	UnitTitle string            `json:"unitTitle,omitempty"`
	ID        string            `json:"id,omitempty"`
	Tone      string            `json:"tone,omitempty"`
	Learning  string            `json:"learning,omitempty"`
	Places    []comparisonPlace `json:"places"`
	Lesson    *comparisonLesson `json:"lesson,omitempty"`
}

type comparisonSnapshot struct {
	mod  time.Time
	path string
	doc  comparisonFile
}

var comparisonState struct {
	mu   sync.Mutex
	snap comparisonSnapshot
}

func comparisonHTMLRoot() string {
	if p := strings.TrimSpace(os.Getenv("SITE_HTML")); p != "" {
		return p
	}
	candidates := []string{
		"/var/www/homeschoolvzla.com/html",
		"frontend",
		filepath.Join("..", "frontend"),
	}
	for _, candidate := range candidates {
		info, err := os.Stat(filepath.Join(candidate, "eoschool"))
		if err == nil && info.IsDir() {
			return candidate
		}
	}
	return ""
}

func comparisonDiskPath() string {
	if p := strings.TrimSpace(os.Getenv("COMPARISON_FILE")); p != "" {
		return p
	}
	root := comparisonHTMLRoot()
	if root == "" {
		return ""
	}
	return filepath.Join(root, "eoschool", "requirements", "curriculum", comparisonFileName)
}

func loadComparison() (comparisonFile, error) {
	path := comparisonDiskPath()
	var mod time.Time
	if path != "" {
		info, err := os.Stat(path)
		if err == nil && !info.IsDir() {
			mod = info.ModTime()
		} else {
			path = ""
		}
	}
	comparisonState.mu.Lock()
	defer comparisonState.mu.Unlock()
	if comparisonState.snap.doc.Areas != nil && comparisonState.snap.path == path && comparisonState.snap.mod.Equal(mod) {
		return comparisonState.snap.doc, nil
	}
	raw := comparisonEmbed
	if path != "" {
		body, err := os.ReadFile(path)
		if err != nil {
			return comparisonFile{}, err
		}
		raw = body
	}
	var doc comparisonFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		return comparisonFile{}, err
	}
	comparisonState.snap = comparisonSnapshot{mod: mod, path: path, doc: doc}
	return doc, nil
}

func comparisonNorm(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func comparisonFitLabel(fit string) string {
	switch fit {
	case "directo":
		return "Directo"
	case "parcial":
		return "Parcial"
	case "nacional":
		return "Nacional"
	case "anterior":
		return "Anterior"
	default:
		return ""
	}
}

func comparisonForeignStars(cell comparisonCell) int {
	if cell.Fit == "directo" {
		if comparisonBand.MatchString(cell.Code) {
			return 4
		}
		return 5
	}
	if cell.Fit == "parcial" {
		return 3
	}
	return 2
}

func comparisonVenezuelaStars(cells ...comparisonCell) int {
	if len(cells) > 0 {
		all := true
		for _, cell := range cells {
			if cell.Fit != "nacional" {
				all = false
				break
			}
		}
		if all {
			return 5
		}
		all = true
		anyAnterior := false
		for _, cell := range cells {
			if cell.Fit != "anterior" {
				all = false
			} else {
				anyAnterior = true
			}
		}
		if all {
			return 2
		}
		if anyAnterior {
			return 3
		}
	}
	return 4
}

func comparisonPlaces(row comparisonRow) []comparisonPlace {
	foreign := []comparisonCell{row.US, row.UK, row.AU}
	vz := comparisonVenezuelaStars(foreign...)
	ours, added := comparisonHomeschool(row.Learning, foreign)
	oursStars := vz
	if ours == "" {
		oursStars = 0
	} else if added {
		oursStars = 5
	}
	places := []comparisonPlace{
		{Title: "Venezuela", Text: row.Learning, Stars: vz},
		{Title: "Estados Unidos", Text: row.US.Text, Code: row.US.Code, Href: row.US.Href, Fit: row.US.Fit, FitLabel: comparisonFitLabel(row.US.Fit), Stars: comparisonForeignStars(row.US)},
		{Title: "Inglaterra", Text: row.UK.Text, Code: row.UK.Code, Href: row.UK.Href, Fit: row.UK.Fit, FitLabel: comparisonFitLabel(row.UK.Fit), Stars: comparisonForeignStars(row.UK)},
		{Title: "Australia", Text: row.AU.Text, Code: row.AU.Code, Href: row.AU.Href, Fit: row.AU.Fit, FitLabel: comparisonFitLabel(row.AU.Fit), Stars: comparisonForeignStars(row.AU)},
		{Title: "Homeschool Venezuela", Text: ours, Stars: oursStars},
	}
	best := 0
	for _, place := range places {
		if place.Stars > best {
			best = place.Stars
		}
	}
	for i := range places {
		places[i].Best = best > 0 && places[i].Stars == best
	}
	return places
}

func comparisonGroups(area comparisonArea) []comparisonGroup {
	tones := []string{"a", "b", "c", "d"}
	lessons := comparisonLessons()
	groups := []comparisonGroup{}
	flat := 0
	for _, row := range area.Rows {
		if len(groups) == 0 || groups[len(groups)-1].Title != row.UnitTitle {
			groups = append(groups, comparisonGroup{
				ID:    area.ID + "-" + strconv.Itoa(len(groups)),
				Title: row.UnitTitle,
			})
		}
		group := &groups[len(groups)-1]
		item := comparisonItem{
			ID:       group.ID + "-" + strconv.Itoa(len(group.Rows)),
			Tone:     tones[flat%len(tones)],
			Learning: row.Learning,
			Places:   comparisonPlaces(row),
		}
		if lesson, ok := lessonFor(area.ID, row.Learning, lessons); ok {
			copy := lesson
			item.Lesson = &copy
		}
		group.Rows = append(group.Rows, item)
		flat++
	}
	return groups
}

func comparisonItemAt(area comparisonArea, index int) (comparisonItem, string, bool) {
	flat := 0
	for _, group := range comparisonGroups(area) {
		for _, item := range group.Rows {
			if flat == index {
				return item, group.Title, true
			}
			flat++
		}
	}
	return comparisonItem{}, "", false
}

func comparisonAreaByID(doc comparisonFile, id string) (comparisonArea, bool) {
	for _, area := range doc.Areas {
		if area.ID == id {
			return area, true
		}
	}
	return comparisonArea{}, false
}

func comparisonParts(learning string) []string {
	whole := comparisonNorm(learning)
	if whole == "" {
		return nil
	}
	bits := strings.Split(whole, "·")
	out := make([]string, 0, len(bits))
	for _, bit := range bits {
		part := comparisonNorm(bit)
		if part != "" {
			out = append(out, part)
		}
	}
	if len(out) == 0 {
		return []string{whole}
	}
	return out
}

func comparisonRowTexts(row comparisonRow) []string {
	return []string{
		comparisonNorm(row.Learning),
		comparisonNorm(row.US.Text),
		comparisonNorm(row.UK.Text),
		comparisonNorm(row.AU.Text),
	}
}

func matchComparisonRow(rows []comparisonRow, learning string) (int, bool) {
	parts := comparisonParts(learning)
	for _, part := range parts {
		for i, row := range rows {
			for _, text := range comparisonRowTexts(row) {
				if text != "" && text == part {
					return i, true
				}
			}
		}
	}
	bestLen := 0
	found := -1
	for _, part := range parts {
		if len([]rune(part)) < 40 {
			continue
		}
		for i, row := range rows {
			for _, text := range comparisonRowTexts(row) {
				if len([]rune(text)) < 40 {
					continue
				}
				if strings.Contains(part, text) || strings.Contains(text, part) {
					n := len([]rune(text))
					if n > bestLen {
						bestLen = n
						found = i
					}
				}
			}
		}
	}
	return found, found >= 0
}

func readPlanDaySheet(planDay int) (map[string]struct {
	Objective  string `json:"objective"`
	TopicShort string `json:"topicShort"`
	Learning   string `json:"learning"`
}, error) {
	root := comparisonHTMLRoot()
	if root == "" {
		return nil, os.ErrNotExist
	}
	path := filepath.Join(root, "eoschool", "requirements", "curriculum", "day-sheets", "d"+strconv.Itoa(planDay)+".mppe-day.json")
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var sheet struct {
		Sections []struct {
			ID         string `json:"id"`
			Objective  string `json:"objective"`
			TopicShort string `json:"topicShort"`
			Learning   string `json:"learning"`
		} `json:"sections"`
	}
	if err = json.Unmarshal(body, &sheet); err != nil {
		return nil, err
	}
	out := map[string]struct {
		Objective  string `json:"objective"`
		TopicShort string `json:"topicShort"`
		Learning   string `json:"learning"`
	}{}
	for _, section := range sheet.Sections {
		id := strings.TrimSpace(section.ID)
		if id == "" {
			continue
		}
		out[id] = struct {
			Objective  string `json:"objective"`
			TopicShort string `json:"topicShort"`
			Learning   string `json:"learning"`
		}{Objective: section.Objective, TopicShort: section.TopicShort, Learning: section.Learning}
	}
	return out, nil
}

func (a *App) getEoschoolComparisonHandler(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	planDay, _ := strconv.Atoi(strings.TrimSpace(query.Get("planDay")))
	section := strings.TrimSpace(query.Get("section"))
	if planDay > 0 || section != "" {
		if _, _, ok := a.requireHomescoolMaterialsAccess(w, r); !ok {
			return
		}
	}
	doc, err := loadComparison()
	if err != nil {
		a.mustLogf(r, "curriculum.comparison.read", "err", err.Error())
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if planDay > 0 || section != "" {
		a.writeComparisonClass(w, r, doc, planDay, section)
		return
	}
	areaID := strings.TrimSpace(query.Get("area"))
	if _, known := comparisonAreas[areaID]; !known {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	area, ok := comparisonAreaByID(doc, areaID)
	if !ok {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	a.mustLogf(r, "curriculum.comparison.area", "area", areaID, "rows", len(area.Rows))
	writeJSON(w, http.StatusOK, comparisonAreaResponse{
		Area:   area.ID,
		Title:  area.Title,
		Groups: comparisonGroups(area),
	})
}

func (a *App) writeComparisonClass(w http.ResponseWriter, r *http.Request, doc comparisonFile, planDay int, section string) {
	if planDay < 1 || planDay > 220 || section == "" || len(section) > 8 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	sections, err := readPlanDaySheet(planDay)
	if err != nil {
		if os.IsNotExist(err) {
			a.writeSafeError(w, r, http.StatusNotFound, "not_found")
			return
		}
		a.mustLogf(r, "curriculum.comparison.day", "err", err.Error())
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	block, ok := sections[section]
	if !ok {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	tema := strings.TrimSpace(block.TopicShort)
	if tema == "" {
		tema = strings.TrimSpace(block.Objective)
	}
	resp := comparisonClassResponse{
		PlanDay:  planDay,
		Section:  section,
		Tema:     tema,
		Learning: strings.TrimSpace(block.Learning),
		Places:   []comparisonPlace{},
	}
	if _, known := comparisonAreas[section]; known {
		if area, found := comparisonAreaByID(doc, section); found {
			if index, matched := matchComparisonRow(area.Rows, block.Learning); matched {
				if item, title, ok := comparisonItemAt(area, index); ok {
					resp.UnitTitle = title
					resp.ID = item.ID
					resp.Tone = item.Tone
					resp.Learning = item.Learning
					resp.Places = item.Places
					resp.Lesson = item.Lesson
				}
			}
		}
	}
	a.mustLogf(r, "curriculum.comparison.class", "day", planDay, "section", section, "places", len(resp.Places))
	writeJSON(w, http.StatusOK, resp)
}
