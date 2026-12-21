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
	"eng": {},
}

const comparisonEnglishHomeschool = "Meta propia. La clase pide producir en inglés; no se califica la traducción memorizada."

type comparisonMeta struct {
	Grade string `json:"grade"`
}

type comparisonFile struct {
	Meta  comparisonMeta   `json:"meta"`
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
	CL        comparisonCell `json:"cl"`
	ES        comparisonCell `json:"es"`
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
	Code  string           `json:"code"`
	Title string           `json:"title"`
	Rows  []comparisonItem `json:"rows"`
}

type comparisonItem struct {
	ID       string            `json:"id"`
	Code     string            `json:"code"`
	Tone     string            `json:"tone"`
	Learning string            `json:"learning"`
	Places   []comparisonPlace `json:"places"`
	Lesson   *comparisonLesson `json:"lesson,omitempty"`
}

type comparisonAreaResponse struct {
	Area   string            `json:"area"`
	Title  string            `json:"title"`
	Grade  string            `json:"grade"`
	Groups []comparisonGroup `json:"groups"`
}

type comparisonClassResponse struct {
	PlanDay   int               `json:"planDay"`
	Section   string            `json:"section"`
	Tema      string            `json:"tema"`
	UnitTitle string            `json:"unitTitle,omitempty"`
	UnitCode  string            `json:"unitCode,omitempty"`
	ID        string            `json:"id,omitempty"`
	Code      string            `json:"code,omitempty"`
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

func comparisonMarkPlaces(places []comparisonPlace) []comparisonPlace {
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

func comparisonEnglishPlaces(row comparisonRow, ours string) []comparisonPlace {
	chile := row.CL
	if chile.Text == "" {
		chile.Text = row.Learning
	}
	if ours == "" {
		ours = comparisonEnglishHomeschool
	}
	return comparisonMarkPlaces([]comparisonPlace{
		{Title: "Chile", Text: chile.Text, Code: chile.Code, Href: chile.Href, Fit: chile.Fit, FitLabel: comparisonFitLabel(chile.Fit), Stars: comparisonForeignStars(chile)},
		{Title: "España", Text: row.ES.Text, Code: row.ES.Code, Href: row.ES.Href, Fit: row.ES.Fit, FitLabel: comparisonFitLabel(row.ES.Fit), Stars: comparisonForeignStars(row.ES)},
		{Title: "Homeschool Venezuela", Text: ours, Stars: 3},
	})
}

func comparisonPlaces(areaID string, row comparisonRow) []comparisonPlace {
	if areaID == "eng" {
		return comparisonEnglishPlaces(row, comparisonEnglishHomeschool)
	}
	foreign := []comparisonCell{row.US, row.UK, row.AU}
	vz := comparisonVenezuelaStars(foreign...)
	ours, added := comparisonHomeschool(row.Learning, foreign)
	oursStars := vz
	if ours == "" {
		oursStars = 0
	} else if added {
		oursStars = 5
	}
	return comparisonMarkPlaces([]comparisonPlace{
		{Title: "Venezuela", Text: row.Learning, Stars: vz},
		{Title: "Estados Unidos", Text: row.US.Text, Code: row.US.Code, Href: row.US.Href, Fit: row.US.Fit, FitLabel: comparisonFitLabel(row.US.Fit), Stars: comparisonForeignStars(row.US)},
		{Title: "Inglaterra", Text: row.UK.Text, Code: row.UK.Code, Href: row.UK.Href, Fit: row.UK.Fit, FitLabel: comparisonFitLabel(row.UK.Fit), Stars: comparisonForeignStars(row.UK)},
		{Title: "Australia", Text: row.AU.Text, Code: row.AU.Code, Href: row.AU.Href, Fit: row.AU.Fit, FitLabel: comparisonFitLabel(row.AU.Fit), Stars: comparisonForeignStars(row.AU)},
		{Title: "Homeschool Venezuela", Text: ours, Stars: oursStars},
	})
}

var comparisonSlugStop = map[string]struct{}{
	"a": {}, "al": {}, "con": {}, "de": {}, "del": {}, "el": {}, "en": {}, "entre": {},
	"la": {}, "las": {}, "lo": {}, "los": {}, "para": {}, "por": {}, "que": {}, "se": {},
	"sin": {}, "su": {}, "sus": {}, "un": {}, "una": {}, "y": {}, "o": {}, "u": {}, "e": {},
	"sobre": {}, "desde": {}, "como": {}, "mas": {}, "pero": {}, "hasta": {}, "cuando": {},
	"donde": {}, "cada": {}, "todo": {}, "toda": {}, "muy": {}, "tambien": {}, "no": {},
	"ni": {}, "si": {}, "hay": {}, "son": {}, "este": {}, "esta": {}, "eso": {}, "esa": {},
	"ese": {}, "esto": {},
}

func comparisonFold(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.NewReplacer(
		"á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n",
		"à", "a", "è", "e", "ì", "i", "ò", "o", "ù", "u",
	).Replace(value)
	var b strings.Builder
	b.Grow(len(value))
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			continue
		}
		b.WriteByte(' ')
	}
	return b.String()
}

func comparisonLevelSlug(grade string) string {
	compact := strings.ReplaceAll(comparisonFold(grade), " ", "")
	if compact == "" {
		return "3ergrado"
	}
	return compact
}

func comparisonGradeLabel(grade string) string {
	grade = strings.TrimSpace(grade)
	if grade == "" {
		return "3er grado"
	}
	return grade
}

func comparisonSlugWords(value string) []string {
	var out []string
	for _, word := range strings.Fields(comparisonFold(value)) {
		if _, stop := comparisonSlugStop[word]; stop {
			continue
		}
		if len(word) < 3 && !strings.ContainsAny(word, "0123456789") {
			continue
		}
		out = append(out, word)
	}
	return out
}

func comparisonTakeWords(words []string, n int) []string {
	if len(words) <= n {
		return words
	}
	return words[:n]
}

func comparisonHasWord(words []string, word string) bool {
	for _, item := range words {
		if item == word {
			return true
		}
	}
	return false
}

func comparisonTemaWords(title string) []string {
	source := title
	if start := strings.LastIndex(title, "("); start >= 0 {
		if end := strings.LastIndex(title, ")"); end > start+1 {
			inner := strings.TrimSpace(title[start+1 : end])
			if inner != "" {
				source = inner
			}
		}
	}
	words := comparisonTakeWords(comparisonSlugWords(source), 3)
	if len(words) == 0 {
		words = comparisonTakeWords(comparisonSlugWords(title), 3)
	}
	if len(words) == 0 {
		return []string{"tema"}
	}
	return words
}

func comparisonSubWords(learning string, tema []string) []string {
	var extra []string
	for _, word := range comparisonSlugWords(learning) {
		if comparisonHasWord(tema, word) {
			continue
		}
		extra = append(extra, word)
	}
	extra = comparisonTakeWords(extra, 2)
	if len(extra) > 0 {
		return extra
	}
	fallback := comparisonTakeWords(comparisonSlugWords(learning), 2)
	if len(fallback) == 0 {
		return []string{"subtema"}
	}
	return fallback
}

func comparisonTakeCode(base string, used map[string]struct{}) string {
	code := base
	if _, ok := used[code]; ok {
		for n := 2; ; n++ {
			code = base + "_" + strconv.Itoa(n)
			if _, taken := used[code]; !taken {
				break
			}
		}
	}
	used[code] = struct{}{}
	return code
}

func comparisonGroups(area comparisonArea, level string) []comparisonGroup {
	tones := []string{"a", "b", "c", "d"}
	lessons := comparisonLessons()
	groups := []comparisonGroup{}
	used := map[string]struct{}{}
	flat := 0
	for _, row := range area.Rows {
		if len(groups) == 0 || groups[len(groups)-1].Title != row.UnitTitle {
			tema := comparisonTemaWords(row.UnitTitle)
			groups = append(groups, comparisonGroup{
				ID:    area.ID + "-" + strconv.Itoa(len(groups)),
				Code:  comparisonTakeCode(level+"_"+area.ID+"_"+strings.Join(tema, "_"), used),
				Title: row.UnitTitle,
			})
		}
		group := &groups[len(groups)-1]
		tema := comparisonTemaWords(group.Title)
		sub := strings.Join(comparisonSubWords(row.Learning, tema), "_")
		item := comparisonItem{
			ID:       group.ID + "-" + strconv.Itoa(len(group.Rows)),
			Code:     comparisonTakeCode(group.Code+"_"+sub, used),
			Tone:     tones[flat%len(tones)],
			Learning: row.Learning,
			Places:   comparisonPlaces(area.ID, row),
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

func comparisonItemAt(area comparisonArea, level string, index int) (comparisonItem, comparisonGroup, bool) {
	flat := 0
	for _, group := range comparisonGroups(area, level) {
		for _, item := range group.Rows {
			if flat == index {
				return item, group, true
			}
			flat++
		}
	}
	return comparisonItem{}, comparisonGroup{}, false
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
	chunks := []string{whole}
	for _, sep := range []string{"·", ":"} {
		next := make([]string, 0, len(chunks)*2)
		for _, chunk := range chunks {
			for _, bit := range strings.Split(chunk, sep) {
				part := comparisonNorm(bit)
				if part == "" {
					continue
				}
				if part != whole && len([]rune(part)) < 12 {
					continue
				}
				next = append(next, part)
			}
		}
		chunks = next
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(chunks))
	for _, part := range chunks {
		if _, ok := seen[part]; ok {
			continue
		}
		seen[part] = struct{}{}
		out = append(out, part)
	}
	if len(out) == 0 {
		return []string{whole}
	}
	return out
}

func comparisonShares(a, b string) bool {
	left := comparisonNorm(a)
	right := comparisonNorm(b)
	if left != "" && left == right {
		return true
	}
	for _, pa := range comparisonParts(a) {
		if len([]rune(pa)) < 12 {
			continue
		}
		for _, pb := range comparisonParts(b) {
			if len([]rune(pb)) < 12 {
				continue
			}
			if pa == pb {
				return true
			}
			if len([]rune(pa)) >= 40 && len([]rune(pb)) >= 40 && (strings.Contains(pa, pb) || strings.Contains(pb, pa)) {
				return true
			}
		}
	}
	return false
}

func comparisonRowTexts(row comparisonRow) []string {
	return []string{
		comparisonNorm(row.Learning),
		comparisonNorm(row.US.Text),
		comparisonNorm(row.UK.Text),
		comparisonNorm(row.AU.Text),
		comparisonNorm(row.CL.Text),
		comparisonNorm(row.ES.Text),
	}
}

func comparisonEnglishScore(row comparisonRow, query string) int {
	want := comparisonFold(query)
	if want == "" {
		return 0
	}
	hay := comparisonFold(strings.Join([]string{row.UnitTitle, row.Learning, row.CL.Text, row.ES.Text, row.CL.Code, row.ES.Code}, " "))
	score := 0
	for _, word := range strings.Fields(want) {
		if len([]rune(word)) < 4 {
			continue
		}
		if strings.Contains(hay, word) {
			score++
		}
	}
	return score
}

func comparisonBestEnglishRow(rows []comparisonRow, query string) (comparisonRow, bool) {
	best := -1
	score := 0
	for i, row := range rows {
		n := comparisonEnglishScore(row, query)
		if n > score {
			score = n
			best = i
		}
	}
	if best < 0 || score == 0 {
		if len(rows) == 0 {
			return comparisonRow{}, false
		}
		return rows[0], true
	}
	return rows[best], true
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

var comparisonCodeRE = regexp.MustCompile(`C3\s+D2\.[A-Za-z]+\.\d+\.\d+-\d+|D2\.[A-Za-z]+\.\d+\.\d+-\d+|\d+-[A-Z]{1,4}\d+-\d+|[A-Z]{1,3}\.\d+\.\d+|\d+\.[A-Z]{1,3}(?:\.[A-Z0-9]+)+(?:[–-]\d+)?|AC9[A-Z0-9]+|(?:En|Ma|Sc|Ge|Hi)/[A-Za-z0-9-]+(?:/[A-Za-z0-9-]+)?`)

type comparisonCitation struct {
	country string
	code    string
	fit     string
	note    string
}

func comparisonProgramPlaces(doc comparisonFile, areaID, learning string, refs []string) []comparisonPlace {
	byCountry := map[string][]comparisonCitation{}
	for _, cite := range comparisonCitations(refs) {
		byCountry[cite.country] = append(byCountry[cite.country], cite)
	}
	var places []comparisonPlace
	for _, country := range []string{"Estados Unidos", "Inglaterra", "Australia"} {
		list := byCountry[country]
		if len(list) == 0 {
			continue
		}
		places = append(places, comparisonBestCite(doc, areaID, learning, list))
	}
	if len(places) == 0 && strings.HasPrefix(comparisonFold(learning), "grade 3") {
		places = append(places, comparisonPlace{
			Title: "Estados Unidos",
			Text:  strings.TrimSpace(learning),
			Stars: 3,
		})
	}
	return places
}

func comparisonCitations(refs []string) []comparisonCitation {
	var out []comparisonCitation
	for _, ref := range refs {
		line := strings.TrimSpace(ref)
		if line == "" || strings.Contains(comparisonFold(line), "criterio local") {
			continue
		}
		if strings.Contains(comparisonFold(line), "ampliacion de la malla") {
			note := ""
			head := line
			if i := strings.LastIndex(line, "·"); i >= 0 {
				note = strings.TrimSpace(line[i+len("·"):])
				head = line[:i]
			}
			for _, code := range comparisonExtractCodes(head) {
				out = append(out, comparisonCitation{country: "Estados Unidos", code: code, note: note})
			}
			continue
		}
		for _, bit := range strings.Split(line, "·") {
			bit = strings.TrimSpace(bit)
			country := comparisonCountry(bit)
			if country == "" {
				continue
			}
			fit := comparisonFitIn(bit)
			for _, code := range comparisonExtractCodes(bit) {
				out = append(out, comparisonCitation{country: country, code: code, fit: fit})
			}
		}
	}
	return out
}

func comparisonCountry(bit string) string {
	folded := comparisonFold(bit)
	switch {
	case strings.Contains(folded, "ee uu") || strings.Contains(folded, "estados unidos"):
		return "Estados Unidos"
	case strings.Contains(folded, "inglaterra"):
		return "Inglaterra"
	case strings.Contains(folded, "australia"):
		return "Australia"
	case strings.Contains(folded, "chile"):
		return "Chile"
	case strings.Contains(folded, "espana") || strings.Contains(folded, "españa"):
		return "España"
	default:
		return ""
	}
}

func comparisonFitIn(bit string) string {
	folded := " " + comparisonFold(bit) + " "
	for _, fit := range []string{"directo", "parcial", "nacional", "anterior"} {
		if strings.Contains(folded, " "+fit+" ") {
			return fit
		}
	}
	return ""
}

func comparisonExtractCodes(text string) []string {
	var out []string
	seen := map[string]struct{}{}
	for _, match := range comparisonCodeRE.FindAllString(text, -1) {
		code := strings.Join(strings.Fields(strings.ReplaceAll(strings.ReplaceAll(match, "–", "-"), "—", "-")), " ")
		if strings.HasPrefix(code, "D2.") {
			code = "C3 " + code
		}
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		out = append(out, code)
	}
	return out
}

func comparisonBestCite(doc comparisonFile, areaID, learning string, list []comparisonCitation) comparisonPlace {
	best := list[0]
	bestCell, bestFound := comparisonFindCell(doc, areaID, best.code)
	bestText := comparisonCiteText(best, bestCell, bestFound)
	bestScore := comparisonOverlap(learning, bestText)
	if bestFound {
		bestScore++
	}
	for _, cite := range list[1:] {
		cell, found := comparisonFindCell(doc, areaID, cite.code)
		text := comparisonCiteText(cite, cell, found)
		score := comparisonOverlap(learning, text)
		if found {
			score++
		}
		if score > bestScore {
			best = cite
			bestCell = cell
			bestFound = found
			bestText = text
			bestScore = score
		}
	}
	fit := best.fit
	href := ""
	code := best.code
	if bestFound {
		if fit == "" {
			fit = bestCell.Fit
		}
		if strings.TrimSpace(bestCell.Code) != "" {
			code = strings.TrimSpace(bestCell.Code)
		}
		href = bestCell.Href
	}
	if href == "" && code != "" {
		href = comparisonCodeHref(code)
	}
	stars := 3
	if fit != "" {
		stars = comparisonForeignStars(comparisonCell{Code: code, Fit: fit})
	}
	return comparisonPlace{
		Title:    best.country,
		Text:     bestText,
		Code:     code,
		Href:     href,
		Fit:      fit,
		FitLabel: comparisonFitLabel(fit),
		Stars:    stars,
	}
}

func comparisonCodeHref(code string) string {
	switch {
	case strings.HasPrefix(code, "C3 "):
		return "https://www.socialstudies.org/standards/c3"
	case strings.Contains(code, "-PS") || strings.Contains(code, "-ESS") || strings.Contains(code, "-LS"):
		return "https://www.nextgenscience.org/"
	case strings.HasPrefix(code, "AC9"):
		return "https://v9.australiancurriculum.edu.au/"
	case strings.HasPrefix(code, "En/") || strings.HasPrefix(code, "Ma/") || strings.HasPrefix(code, "Sc/") || strings.HasPrefix(code, "Ge/") || strings.HasPrefix(code, "Hi/"):
		return "https://www.gov.uk/government/publications/national-curriculum-in-england-primary-curriculum"
	case strings.HasPrefix(code, "EN03"):
		return "https://www.curriculumnacional.cl/614/w3-propertyvalue-52064.html"
	case strings.HasPrefix(code, "LE2"):
		return "https://educagob.educacionfpydeportes.gob.es/curriculo/curriculo-lomloe/menu-curriculos-basicos/ed-primaria/areas/lengua-extranjera/criterios-evaluacion-segundo-ciclo.html"
	default:
		return "https://www.thecorestandards.org/"
	}
}

func comparisonCiteText(cite comparisonCitation, cell comparisonCell, found bool) string {
	if found && strings.TrimSpace(cell.Text) != "" {
		return strings.TrimSpace(cell.Text)
	}
	if cite.note != "" {
		return cite.note
	}
	return cite.code
}

func comparisonFindCell(doc comparisonFile, areaID, code string) (comparisonCell, bool) {
	keys := comparisonCodeKeys(code)
	var fallback comparisonCell
	foundFallback := false
	for _, area := range doc.Areas {
		for _, row := range area.Rows {
			for _, cell := range []comparisonCell{row.US, row.UK, row.AU, row.CL, row.ES} {
				if !comparisonCodeMatch(cell.Code, keys) {
					continue
				}
				if area.ID == areaID {
					return cell, true
				}
				if !foundFallback {
					fallback = cell
					foundFallback = true
				}
			}
		}
	}
	return fallback, foundFallback
}

func comparisonCodeKeys(code string) []string {
	folded := comparisonFoldCode(code)
	keys := []string{folded}
	if i := strings.LastIndex(folded, "-"); i > 0 {
		keys = append(keys, folded[:i])
	}
	return keys
}

func comparisonCodeMatch(cellCode string, keys []string) bool {
	folded := comparisonFoldCode(cellCode)
	if folded == "" {
		return false
	}
	for _, key := range keys {
		if key != "" && key == folded {
			return true
		}
	}
	return false
}

func comparisonFoldCode(code string) string {
	code = strings.ReplaceAll(code, "–", "-")
	code = strings.ReplaceAll(code, "—", "-")
	return strings.ToLower(strings.Join(strings.Fields(code), " "))
}

func comparisonOverlap(a, b string) int {
	left := comparisonWordSet(a)
	right := comparisonWordSet(b)
	n := 0
	for word := range left {
		if _, ok := right[word]; ok {
			n++
		}
	}
	return n
}

func comparisonWordSet(value string) map[string]struct{} {
	out := map[string]struct{}{}
	for _, word := range strings.Fields(comparisonFold(value)) {
		if len([]rune(word)) < 4 {
			continue
		}
		if _, stop := comparisonSlugStop[word]; stop {
			continue
		}
		out[word] = struct{}{}
	}
	return out
}

func comparisonMarkBest(places []comparisonPlace) {
	best := 0
	for _, place := range places {
		if place.Stars > best {
			best = place.Stars
		}
	}
	for i := range places {
		places[i].Best = best > 0 && places[i].Stars == best
	}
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
		Grade:  comparisonGradeLabel(doc.Meta.Grade),
		Groups: comparisonGroups(area, comparisonLevelSlug(doc.Meta.Grade)),
	})
}

func (a *App) writeComparisonClass(w http.ResponseWriter, r *http.Request, doc comparisonFile, planDay int, section string) {
	if planDay < 1 || planDay > 220 || section == "" || len(section) > 8 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	sections, err := readPlanDaySheet(comparisonHTMLRoot(), planDay)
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
	tema := block.Topic
	if tema == "" {
		tema = block.Tema
	}
	resp := comparisonClassResponse{
		PlanDay:  planDay,
		Section:  section,
		Tema:     tema,
		Learning: strings.TrimSpace(block.Learning),
		Places:   []comparisonPlace{},
		// The standard can recur on many days; its example lesson is not
		// necessarily the lesson the child opened.
		Lesson: &block,
	}
	if _, known := comparisonAreas[section]; known {
		if area, found := comparisonAreaByID(doc, section); found {
			if index, matched := matchComparisonRow(area.Rows, block.Learning); matched {
				level := comparisonLevelSlug(doc.Meta.Grade)
				if item, group, ok := comparisonItemAt(area, level, index); ok {
					resp.UnitTitle = group.Title
					resp.UnitCode = group.Code
					resp.ID = item.ID
					resp.Code = item.Code
					resp.Tone = item.Tone
					resp.Learning = item.Learning
					resp.Places = item.Places
				}
			}
		}
	}
	if len(resp.Places) == 0 {
		text := strings.TrimSpace(block.Learning)
		if text == "" {
			text = block.Tema
		}
		if section == "eng" {
			query := strings.TrimSpace(strings.Join([]string{block.Topic, block.Tema, text}, " "))
			if area, found := comparisonAreaByID(doc, "eng"); found {
				if row, ok := comparisonBestEnglishRow(area.Rows, query); ok {
					if text != "" {
						resp.Learning = text
					} else {
						resp.Learning = row.Learning
					}
					resp.Places = comparisonEnglishPlaces(row, text)
				}
			}
		}
		if len(resp.Places) == 0 {
			places := comparisonProgramPlaces(doc, section, text, block.References)
			if text != "" {
				stars := 4
				if len(places) == 0 {
					stars = 5
				}
				places = append(places, comparisonPlace{
					Title: "Homeschool Venezuela",
					Text:  text,
					Stars: stars,
				})
				resp.Learning = text
			}
			comparisonMarkBest(places)
			resp.Places = places
		}
	}
	a.mustLogf(r, "curriculum.comparison.class", "day", planDay, "section", section, "places", len(resp.Places))
	writeJSON(w, http.StatusOK, resp)
}
