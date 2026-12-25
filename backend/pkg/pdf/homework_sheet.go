package pdf

import (
	"embed"
	"fmt"
	"strings"
	"time"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/arithsheet"
)

// Homework sheet: US Letter landscape. The printed task sits on both halves.
// The printed task sits in two columns. Ink may cover the whole page, including
// the outer margin, the center gap, and the header. This geometry is independent
// of the day-40 class PDF margins.

const (
	HomeworkPageWidthMm  = 279.4
	HomeworkPageHeightMm = 215.9
	HomeworkMarginMm     = 10.0
	HomeworkGutterMm     = 20.0
	homeworkLineHmm      = 4.55
	homeworkFontPt       = 9.0
	homeworkEnglishPt    = 7.5
	homeworkEnglishHmm   = 3.65
	homeworkEnglishPadMm = 2.0
	homeworkFigureHmm    = 55.0
	homeworkEnglishMark  = "@@EN "
	homeworkFigureMark   = "@@FIG 55"
	homeworkHeadCutMm    = 3.5 // 0.35 cm off the metadata band
	homeworkBodyTopMm    = 24.0 - homeworkHeadCutMm
	// 0.25 cm between the column border and the text or the writing rules.
	homeworkPadMm = 2.5
	// Metadata band: pad, one line, pad, then 0.35 cm shorter. The writing box starts below it.
	homeworkHeadBandMm = homeworkPadMm + homeworkLineHmm + homeworkPadMm - homeworkHeadCutMm
)

//go:embed classsrc/d41/biblia.txt
var homeworkD41Biblia string

//go:embed classsrc/d41/lenguaje.txt
var homeworkD41Lenguaje string

//go:embed classsrc/d41/ciencias.txt
var homeworkD41Ciencias string

//go:embed classsrc/d41/matematica.txt
var homeworkD41Matematica string

//go:embed classsrc/d41/ingles.txt
var homeworkD41Ingles string

//go:embed classsrc/d41/ia.txt
var homeworkD41IA string

//go:embed classsrc/d42/biblia.txt
var homeworkD42Biblia string

//go:embed classsrc/d42/lenguaje.txt
var homeworkD42Lenguaje string

//go:embed classsrc/d42/identidad.txt
var homeworkD42Identidad string

//go:embed classsrc/d42/matematica.txt
var homeworkD42Matematica string

//go:embed classsrc/d42/ingles.txt
var homeworkD42Ingles string

//go:embed classsrc/d42/ia.txt
var homeworkD42IA string

//go:embed classsrc/d43/biblia.txt
var homeworkD43Biblia string

//go:embed classsrc/d43/lenguaje.txt
var homeworkD43Lenguaje string

//go:embed classsrc/d43/ciencias.txt
var homeworkD43Ciencias string

//go:embed classsrc/d43/matematica.txt
var homeworkD43Matematica string

//go:embed classsrc/d43/ingles.txt
var homeworkD43Ingles string

//go:embed classsrc/d43/ia.txt
var homeworkD43IA string

//go:embed classsrc/d44/biblia.txt
var homeworkD44Biblia string

//go:embed classsrc/d44/lenguaje.txt
var homeworkD44Lenguaje string

//go:embed classsrc/d44/identidad.txt
var homeworkD44Identidad string

//go:embed classsrc/d44/matematica.txt
var homeworkD44Matematica string

//go:embed classsrc/d44/ingles.txt
var homeworkD44Ingles string

//go:embed classsrc/d44/ia.txt
var homeworkD44IA string

//go:embed classsrc/d45/biblia.txt
var homeworkD45Biblia string

//go:embed classsrc/d45/identidad.txt
var homeworkD45Identidad string

//go:embed classsrc/d45/lenguaje.txt
var homeworkD45Lenguaje string

//go:embed classsrc/d45/matematica.txt
var homeworkD45Matematica string

//go:embed classsrc/d45/ciencias.txt
var homeworkD45Ciencias string

//go:embed classsrc/d45/ingles.txt
var homeworkD45Ingles string

//go:embed classsrc/d45/ia.txt
var homeworkD45IA string

//go:embed classsrc/d46/biblia.txt
var homeworkD46Biblia string

//go:embed classsrc/d46/lenguaje.txt
var homeworkD46Lenguaje string

//go:embed classsrc/d46/ciencias.txt
var homeworkD46Ciencias string

//go:embed classsrc/d46/matematica.txt
var homeworkD46Matematica string

//go:embed classsrc/d46/ingles.txt
var homeworkD46Ingles string

//go:embed classsrc/d46/ia.txt
var homeworkD46IA string

//go:embed classsrc/d47/biblia.txt
var homeworkD47Biblia string

//go:embed classsrc/d47/lenguaje.txt
var homeworkD47Lenguaje string

//go:embed classsrc/d47/identidad.txt
var homeworkD47Identidad string

//go:embed classsrc/d47/matematica.txt
var homeworkD47Matematica string

//go:embed classsrc/d47/ingles.txt
var homeworkD47Ingles string

//go:embed classsrc/d47/ia.txt
var homeworkD47IA string

//go:embed classsrc/d48/biblia.txt
var homeworkD48Biblia string

//go:embed classsrc/d48/lenguaje.txt
var homeworkD48Lenguaje string

//go:embed classsrc/d48/ciencias.txt
var homeworkD48Ciencias string

//go:embed classsrc/d48/matematica.txt
var homeworkD48Matematica string

//go:embed classsrc/d48/ingles.txt
var homeworkD48Ingles string

//go:embed classsrc/d48/ia.txt
var homeworkD48IA string

//go:embed classsrc/d49/biblia.txt
var homeworkD49Biblia string

//go:embed classsrc/d49/lenguaje.txt
var homeworkD49Lenguaje string

//go:embed classsrc/d49/identidad.txt
var homeworkD49Identidad string

//go:embed classsrc/d49/matematica.txt
var homeworkD49Matematica string

//go:embed classsrc/d49/ingles.txt
var homeworkD49Ingles string

//go:embed classsrc/d49/ia.txt
var homeworkD49IA string

//go:embed classsrc/d50/biblia.txt
var homeworkD50Biblia string

//go:embed classsrc/d50/identidad.txt
var homeworkD50Identidad string

//go:embed classsrc/d50/lenguaje.txt
var homeworkD50Lenguaje string

//go:embed classsrc/d50/matematica.txt
var homeworkD50Matematica string

//go:embed classsrc/d50/ciencias.txt
var homeworkD50Ciencias string

//go:embed classsrc/d50/ingles.txt
var homeworkD50Ingles string

//go:embed classsrc/d50/ia.txt
var homeworkD50IA string

//go:embed classsrc/d5[1-9]/*.txt classsrc/d6[0-5]/*.txt
var week11Files embed.FS

var week11Sources = func() map[int]map[string]string {
	files := map[string]string{
		"bib": "biblia", "len": "lenguaje", "ide": "identidad", "cie": "ciencias",
		"mat": "matematica", "eng": "ingles", "ia": "ia",
	}
	days := make(map[int]map[string]string, 10)
	for day := 51; day <= 65; day++ {
		days[day] = make(map[string]string, len(files))
		for id, name := range files {
			path := fmt.Sprintf("classsrc/d%d/%s.txt", day, name)
			if text, err := week11Files.ReadFile(path); err == nil {
				days[day][id] = string(text)
			}
		}
	}
	return days
}()

// HomeworkColumn is one writable half of the landscape sheet, in mm from the top-left.
type HomeworkColumn struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// DictationLine is one ruled sentence inside a dictation box, in page millimetres.
// I is the sentence index. The words stay on the server.
type DictationLine struct {
	I int     `json:"i"`
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// HomeworkRegion is one question on an activity sheet, in page millimetres.
// The box covers the question and its answer so the immersive view shows both.
// A dictation box is lines only: Dictate, Dict, Count and Lines, never the text.
type HomeworkRegion struct {
	ID       string          `json:"id"`
	X        float64         `json:"x"`
	Y        float64         `json:"y"`
	W        float64         `json:"w"`
	H        float64         `json:"h"`
	PromptH  float64         `json:"promptH,omitempty"`
	InkX     float64         `json:"inkX,omitempty"`
	InkY     float64         `json:"inkY,omitempty"`
	InkW     float64         `json:"inkW,omitempty"`
	InkH     float64         `json:"inkH,omitempty"`
	Exercise string          `json:"exercise,omitempty"`
	A        int             `json:"a,omitempty"`
	B        int             `json:"b,omitempty"`
	Dictate  bool            `json:"dictate,omitempty"`
	Dict     int             `json:"dict,omitempty"`
	Count    int             `json:"count,omitempty"`
	Lines    []DictationLine `json:"lines,omitempty"`
}

const (
	HomeworkKindClass    = "clase"
	HomeworkKindActivity = "actividad"
	HomeworkKindEvidence = "evidencia"
)

// SheetUnit is one SVG placed on the sheet. Coordinates are millimetres from the top left.
type SheetUnit struct {
	ID    string  `json:"id"`
	Kind  string  `json:"kind"`
	Sheet int     `json:"sheet"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	W     float64 `json:"w"`
	H     float64 `json:"h"`
	Rev   int     `json:"rev"`
	SVG   string  `json:"svg"`
	Text  string  `json:"text,omitempty"`
}

// HomeworkPage is one physical sheet and, on an activity sheet, its question rectangles.
type HomeworkPage struct {
	SVG     string
	Kind    string
	Regions []HomeworkRegion
	Units   []SheetUnit
}

// HomeworkColumns returns the left and right writing rectangles, under the metadata band.
func HomeworkColumns() [2]HomeworkColumn {
	colW, _, leftX, rightX := homeworkGeom()
	_, _, bodyY, bodyH := homeworkFrames()
	return [2]HomeworkColumn{
		{X: leftX, Y: bodyY, W: colW, H: bodyH},
		{X: rightX, Y: bodyY, W: colW, H: bodyH},
	}
}

func homeworkFrames() (headY, headH, bodyY, bodyH float64) {
	_, maxY, _, _ := homeworkGeom()
	headY = HomeworkMarginMm
	headH = homeworkHeadBandMm
	bodyY = homeworkBodyTopMm - homeworkPadMm
	bodyH = maxY - bodyY
	return headY, headH, bodyY, bodyH
}

// HomeworkInkAllowed reports whether a point in page millimetres is on the sheet.
func HomeworkInkAllowed(x, y float64) bool {
	return x >= 0 && y >= 0 && x <= HomeworkPageWidthMm && y <= HomeworkPageHeightMm
}

func homeworkGeom() (colW, maxY, leftX, rightX float64) {
	colW = (HomeworkPageWidthMm - 2*HomeworkMarginMm - HomeworkGutterMm) / 2
	maxY = HomeworkPageHeightMm - HomeworkMarginMm
	leftX = HomeworkMarginMm
	rightX = HomeworkMarginMm + colW + HomeworkGutterMm
	return colW, maxY, leftX, rightX
}

func homeworkSources(planDay int) map[string]string {
	switch planDay {
	case 41:
		return map[string]string{
			"bib": homeworkD41Biblia,
			"len": homeworkD41Lenguaje,
			"cie": homeworkD41Ciencias,
			"mat": homeworkD41Matematica,
			"eng": homeworkD41Ingles,
			"ia":  homeworkD41IA,
		}
	case 42:
		return map[string]string{
			"bib": homeworkD42Biblia,
			"len": homeworkD42Lenguaje,
			"ide": homeworkD42Identidad,
			"mat": homeworkD42Matematica,
			"eng": homeworkD42Ingles,
			"ia":  homeworkD42IA,
		}
	case 43:
		return map[string]string{
			"bib": homeworkD43Biblia,
			"len": homeworkD43Lenguaje,
			"cie": homeworkD43Ciencias,
			"mat": homeworkD43Matematica,
			"eng": homeworkD43Ingles,
			"ia":  homeworkD43IA,
		}
	case 44:
		return map[string]string{
			"bib": homeworkD44Biblia,
			"len": homeworkD44Lenguaje,
			"ide": homeworkD44Identidad,
			"mat": homeworkD44Matematica,
			"eng": homeworkD44Ingles,
			"ia":  homeworkD44IA,
		}
	case 45:
		return map[string]string{
			"bib": homeworkD45Biblia,
			"ide": homeworkD45Identidad,
			"len": homeworkD45Lenguaje,
			"mat": homeworkD45Matematica,
			"cie": homeworkD45Ciencias,
			"eng": homeworkD45Ingles,
			"ia":  homeworkD45IA,
		}
	case 46:
		return map[string]string{
			"bib": homeworkD46Biblia,
			"len": homeworkD46Lenguaje,
			"cie": homeworkD46Ciencias,
			"mat": homeworkD46Matematica,
			"eng": homeworkD46Ingles,
			"ia":  homeworkD46IA,
		}
	case 47:
		return map[string]string{
			"bib": homeworkD47Biblia,
			"len": homeworkD47Lenguaje,
			"ide": homeworkD47Identidad,
			"mat": homeworkD47Matematica,
			"eng": homeworkD47Ingles,
			"ia":  homeworkD47IA,
		}
	case 48:
		return map[string]string{
			"bib": homeworkD48Biblia,
			"len": homeworkD48Lenguaje,
			"cie": homeworkD48Ciencias,
			"mat": homeworkD48Matematica,
			"eng": homeworkD48Ingles,
			"ia":  homeworkD48IA,
		}
	case 49:
		return map[string]string{
			"bib": homeworkD49Biblia,
			"len": homeworkD49Lenguaje,
			"ide": homeworkD49Identidad,
			"mat": homeworkD49Matematica,
			"eng": homeworkD49Ingles,
			"ia":  homeworkD49IA,
		}
	case 50:
		return map[string]string{
			"bib": homeworkD50Biblia,
			"ide": homeworkD50Identidad,
			"len": homeworkD50Lenguaje,
			"mat": homeworkD50Matematica,
			"cie": homeworkD50Ciencias,
			"eng": homeworkD50Ingles,
			"ia":  homeworkD50IA,
		}
	default:
		return week11Sources[planDay]
	}
}

// HomeworkSectionIDs is the subject order that has a landscape sheet for this day.
func HomeworkSectionIDs(planDay int) []string {
	src := homeworkSources(planDay)
	if len(src) == 0 {
		return nil
	}
	order := []string{"bib", "len", "ide", "cie", "mat", "eng", "ia"}
	out := make([]string, 0, len(order))
	for _, id := range order {
		if strings.TrimSpace(src[id]) != "" {
			out = append(out, id)
		}
	}
	return out
}

// HomeworkHasSheet reports whether this day and subject have a blank sheet to draw on.
func HomeworkHasSheet(planDay int, section string) bool {
	src := homeworkSources(planDay)
	return strings.TrimSpace(src[section]) != ""
}

// HomeworkSectionSVGs renders one background SVG per physical sheet of a subject.
func HomeworkSectionSVGs(planDay int, section string) ([]string, bool) {
	pages, ok := HomeworkSectionPages(planDay, section)
	if !ok {
		return nil, false
	}
	return homeworkPageSVGs(pages), true
}

// HomeworkSectionPages renders each sheet with the activity rectangles from that same pass.
func HomeworkSectionPages(planDay int, section string) ([]HomeworkPage, bool) {
	src := homeworkSources(planDay)
	text := strings.TrimSpace(src[section])
	if text == "" {
		return nil, false
	}
	if _, _, _, lattice := latticeMeta(planDay); lattice {
		pages, err := RenderSheetUnits(planDay, section, text)
		if err != nil || len(pages) == 0 {
			return nil, false
		}
		return pages, true
	}
	if section == "mat" && week11Sources[planDay] == nil {
		if cut := strings.Index(text, "@@HOJA"); cut >= 0 {
			text = strings.TrimSpace(text[:cut])
		}
	}
	head := homeworkHeadFor(planDay, section)
	pages, err := renderHomeworkPages(text, head)
	if err != nil || len(pages) == 0 {
		return nil, false
	}
	if section == "mat" {
		svg, regions := renderMathPractice(planDay, head, len(pages)+1)
		pages = append(pages, HomeworkPage{SVG: svg, Kind: HomeworkKindActivity, Regions: regions})
	}
	return pages, true
}

// HomeworkReviewSVGs reprints the sheet with correct answers filled in.
// Wrong answers stay on a blank rule, with the narration on the line above.
func HomeworkReviewSVGs(planDay int, section string, fills []ClassRetryAnswer) ([]string, bool) {
	pages, ok := HomeworkReviewPages(planDay, section, fills)
	if !ok {
		return nil, false
	}
	return homeworkPageSVGs(pages), true
}

// HomeworkReviewPages reprints the sheet and keeps the rectangles from that pass.
func HomeworkReviewPages(planDay int, section string, fills []ClassRetryAnswer) ([]HomeworkPage, bool) {
	text, ok := ReviewSheetText(planDay, section)
	if !ok {
		return nil, false
	}
	// Practice cells have their own printed page. They aren't unmatched
	// questions to insert between the bilingual activity and that page.
	if section == "mat" && week11Sources[planDay] != nil && len(fills) > 0 {
		practice := make(map[string]bool)
		for _, cell := range arithsheet.PracticeCells(mathPracticeArgs(planDay)) {
			practice[cell.Prompt] = true
		}
		written := make([]ClassRetryAnswer, 0, len(fills))
		for _, fill := range fills {
			if !practice[fill.Prompt] {
				written = append(written, fill)
			}
		}
		fills = written
	}
	text, used := applyClassRetryLines(text, fills)
	text = AppendUnmatchedRetry(text, fills, used)
	if _, _, _, lattice := latticeMeta(planDay); lattice {
		pages, err := RenderSheetUnits(planDay, section, text)
		if err != nil || len(pages) == 0 {
			return nil, false
		}
		return pages, true
	}
	head := homeworkHeadFor(planDay, section)
	pages, err := renderHomeworkPages(text, head)
	if err != nil || len(pages) == 0 {
		return nil, false
	}
	if section == "mat" && strings.TrimSpace(homeworkSources(planDay)[section]) != "" {
		svg, regions := renderMathPractice(planDay, head, len(pages)+1)
		pages = append(pages, HomeworkPage{SVG: svg, Kind: HomeworkKindActivity, Regions: regions})
	}
	return pages, true
}

func homeworkPageSVGs(pages []HomeworkPage) []string {
	out := make([]string, len(pages))
	for i, page := range pages {
		out[i] = page.SVG
	}
	return out
}

func optionalMathPractice(planDay int) bool {
	return planDay == 55
}

func renderMathPractice(planDay int, head homeworkHead, page int) (string, []HomeworkRegion) {
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.2f %.2f">`, HomeworkPageWidthMm, HomeworkPageHeightMm)
	fmt.Fprintf(&b, `<rect width="%.2f" height="%.2f" fill="#ffffff"/>`, HomeworkPageWidthMm, HomeworkPageHeightMm)
	headY, headH, _, _ := homeworkFrames()
	_, _, leftX, rightX := homeworkGeom()
	label := fmt.Sprintf("%s . S%d . D%d . %s . p%d", head.subject, head.week, head.day, head.date, page)
	if optionalMathPractice(planDay) {
		label += " . Referencia opcional / Optional reference"
	}
	sizeMm := homeworkFontPt * 25.4 / 72.0
	y := headY + (headH-sizeMm)/2 + sizeMm*0.8
	for _, x := range []float64{leftX, rightX} {
		fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" font-size="%.2f" font-weight="700" font-family="Raleway, Liberation Sans, sans-serif">%s</text>`,
			x+homeworkPadMm, y, sizeMm, homeworkXML(label))
	}
	seed, left, top, right, width, height, divideShort, roundRight, wideDiv := mathPracticeArgs(planDay)
	marks, cells := arithsheet.PracticePage(seed, left, top, right, width, height, divideShort, roundRight, wideDiv)
	b.WriteString(marks)
	b.WriteString(`</svg>`)
	regions := make([]HomeworkRegion, 0, len(cells))
	for i, cell := range cells {
		regions = append(regions, HomeworkRegion{
			ID: fmt.Sprintf("%d", i+1),
			X:  cell[0],
			Y:  cell[1],
			W:  cell[2],
			H:  cell[3],
		})
	}
	return b.String(), regions
}

func mathPracticeArgs(planDay int) (seed int64, left, top, right, width, height float64, divideShort, roundRight, wideDiv bool) {
	_, _, bodyY, bodyH := homeworkFrames()
	colW, _, leftX, rightX := homeworkGeom()
	pad := 1.2
	if planDay >= 43 {
		pad = 2.5
	}
	return int64(20260000 + planDay), leftX + pad, bodyY + pad, rightX + pad, colW - 2*pad, bodyH - 2*pad, planDay == 43, planDay == 43, planDay >= 43
}

type homeworkHead struct {
	section string
	subject string
	week    int
	day     int
	date    string
}

// HomeworkCalendar is the calendar day of a plan day.
// Day 1 is Monday 21 September 2026. School days are weekdays.
// After day 37 (10 November 2026) the next school day, day 38, is 25 November 2026.
func HomeworkCalendar(planDay int) time.Time {
	if planDay < 1 {
		planDay = 1
	}
	var cursor time.Time
	var left int
	if planDay >= 38 {
		cursor = time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)
		left = planDay - 38
	} else {
		cursor = time.Date(2026, 9, 21, 0, 0, 0, 0, time.UTC)
		left = planDay - 1
	}
	for left > 0 {
		cursor = cursor.AddDate(0, 0, 1)
		weekday := cursor.Weekday()
		if weekday != time.Saturday && weekday != time.Sunday {
			left--
		}
	}
	return cursor
}

func homeworkHeadFor(planDay int, section string) homeworkHead {
	names := map[string]string{
		"bib": "Biblia",
		"len": "Lenguaje",
		"ide": "Identidad",
		"cie": "Ciencias",
		"mat": "Matemática",
		"eng": "Inglés",
		"ia":  "IA",
	}
	day := HomeworkCalendar(planDay)
	return homeworkHead{
		section: section,
		subject: names[section],
		week:    (planDay + 4) / 5,
		day:     planDay,
		date:    day.Format("2006-01-02"),
	}
}

type homeworkLayout struct {
	pages       []string
	pageKinds   []string
	pageRegions [][]HomeworkRegion
	cur         strings.Builder
	curRegions  []HomeworkRegion
	started     bool
	drew        bool
	side        string
	leftY       float64
	rightY      float64
	bold        bool
	fontPt      float64
	head        homeworkHead
	page        int
	onActivity  bool
	itemID      string
	frag        *homeworkFrag
	gridOn      bool
	gridN       int
	gridW       float64
	gridX       [4]float64
	gridY       [4]float64
}

type homeworkFrag struct {
	id     string
	side   string
	x      float64
	y      float64
	w      float64
	bottom float64
}

func activityNumber(line string) (string, bool) {
	line = strings.TrimSpace(line)
	i := 0
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i == 0 || i >= len(line) || line[i] != '.' {
		return "", false
	}
	return line[:i], true
}

func renderHomeworkPages(src string, head homeworkHead) ([]HomeworkPage, error) {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	lay := &homeworkLayout{head: head}
	lay.setFont(false, homeworkFontPt)
	lay.newSheet()
	colW, maxY, leftX, rightX := homeworkGeom()
	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		if strings.HasPrefix(line, "@@TITULO ") {
			subtitle := ""
			if i+1 < len(lines) && strings.HasPrefix(lines[i+1], "@@SUB ") {
				subtitle = strings.TrimSpace(lines[i+1][6:])
			}
			lay.drawBanner(strings.TrimSpace(line[9:]), subtitle)
			continue
		}
		if strings.HasPrefix(line, "@@SUB ") || strings.TrimSpace(line) == "@@MAPA" {
			continue
		}
		if strings.TrimSpace(line) == "@@DICTADO" {
			for i+1 < len(lines) && !dictationStops(strings.TrimSpace(lines[i+1])) {
				i++
			}
			continue
		}
		if strings.TrimSpace(line) == "@@HOJA" {
			lay.endItem()
			if lay.pageHasContent() {
				lay.newSheet()
			}
			lay.onActivity = true
			continue
		}
		if strings.TrimSpace(line) == "@@COL" || strings.HasPrefix(line, "## ") {
			lay.gridOn = false
		}
		if strings.TrimSpace(line) == "@@COL" {
			if lay.side == "left" {
				lay.side = "right"
			}
			continue
		}
		if strings.TrimSpace(line) == "@@TRES" {
			lay.startGrid(colW, leftX, rightX)
			continue
		}
		if strings.TrimSpace(line) == "@@|" {
			lay.nextGrid()
			continue
		}
		if strings.TrimSpace(line) == "" {
			if lay.onActivity && lay.itemID != "" && lay.itemID != "escribe" {
				lay.endItem()
			}
			lay.gap(homeworkLineHmm * 0.35)
			continue
		}
		if i+1 < len(lines) && strings.HasPrefix(lines[i+1], homeworkEnglishMark) {
			n, err := lay.writeBilingual(lines[i:], colW, maxY, leftX, rightX)
			if err != nil {
				return nil, err
			}
			i += n - 1
			continue
		}
		if strings.HasPrefix(line, "## ") {
			title := strings.TrimSpace(line[3:])
			lay.gap(homeworkLineHmm * 0.55)
			if lay.onActivity {
				if title == "Escribe" {
					lay.beginItem("escribe")
				} else {
					lay.endItem()
				}
			}
			lay.setFont(true, 11)
			lay.writeLine(title, colW, maxY, leftX, rightX)
			lay.setFont(false, homeworkFontPt)
			lay.gap(homeworkLineHmm * 0.55)
			continue
		}
		if lay.onActivity {
			if id, ok := activityNumber(line); ok {
				lay.beginItem(id)
			}
		}
		lay.writeLine(line, colW, maxY, leftX, rightX)
	}
	lay.flush()
	if len(lay.pages) == 0 {
		return nil, fmt.Errorf("blank homework sheet")
	}
	out := make([]HomeworkPage, len(lay.pages))
	for i, svg := range lay.pages {
		kind := HomeworkKindClass
		regions := []HomeworkRegion{}
		if i > 0 && i < len(lay.pageKinds) && lay.pageKinds[i] == HomeworkKindActivity {
			kind = HomeworkKindActivity
			if i < len(lay.pageRegions) && lay.pageRegions[i] != nil {
				regions = lay.pageRegions[i]
			}
		}
		out[i] = HomeworkPage{SVG: svg, Kind: kind, Regions: regions}
	}
	return out, nil
}

func (l *homeworkLayout) setFont(bold bool, pt float64) {
	l.bold = bold
	l.fontPt = pt
}

func (l *homeworkLayout) face() *ttfFace {
	if l.bold {
		return liberationBold
	}
	return liberationRegular
}

func (l *homeworkLayout) newSheet() {
	l.commitFrag()
	if l.started {
		l.storePage()
	}
	l.started = true
	l.drew = false
	l.gridOn = false
	l.side = "left"
	l.leftY = homeworkBodyTopMm
	l.rightY = homeworkBodyTopMm
	l.page++
	l.openSVG()
	l.drawPageHeader()
}

func (l *homeworkLayout) openSVG() {
	fmt.Fprintf(&l.cur, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.2f %.2f">`, HomeworkPageWidthMm, HomeworkPageHeightMm)
	fmt.Fprintf(&l.cur, `<rect width="%.2f" height="%.2f" fill="#ffffff"/>`, HomeworkPageWidthMm, HomeworkPageHeightMm)
}

func (l *homeworkLayout) flush() {
	l.endItem()
	if !l.started {
		return
	}
	l.storePage()
	l.started = false
}

func (l *homeworkLayout) storePage() {
	l.cur.WriteString(`</svg>`)
	l.pages = append(l.pages, l.cur.String())
	kind := HomeworkKindClass
	regions := l.takeRegions()
	if l.onActivity {
		kind = HomeworkKindActivity
	} else {
		regions = []HomeworkRegion{}
	}
	l.pageKinds = append(l.pageKinds, kind)
	l.pageRegions = append(l.pageRegions, regions)
	l.cur.Reset()
}

func (l *homeworkLayout) takeRegions() []HomeworkRegion {
	regions := l.curRegions
	l.curRegions = nil
	if regions == nil {
		return []HomeworkRegion{}
	}
	return regions
}

func (l *homeworkLayout) beginItem(id string) {
	if l.itemID == id {
		return
	}
	l.endItem()
	l.itemID = id
}

func (l *homeworkLayout) endItem() {
	l.commitFrag()
	l.itemID = ""
}

func (l *homeworkLayout) commitFrag() {
	if l.frag == nil {
		return
	}
	h := l.frag.bottom - l.frag.y
	if h > 0 && l.frag.w > 0 {
		l.curRegions = append(l.curRegions, HomeworkRegion{
			ID: l.frag.id,
			X:  l.frag.x,
			Y:  l.frag.y,
			W:  l.frag.w,
			H:  h,
		})
	}
	l.frag = nil
}

func (l *homeworkLayout) noteItemLine(x, y, colW float64, side string) {
	if !l.onActivity || l.itemID == "" {
		return
	}
	rx := x + homeworkPadMm
	rw := colW - 2*homeworkPadMm
	bottom := y + homeworkLineHmm
	if l.frag != nil && l.frag.side != side {
		l.commitFrag()
	}
	if l.frag == nil {
		l.frag = &homeworkFrag{id: l.itemID, side: side, x: rx, y: y, w: rw, bottom: bottom}
		return
	}
	if y < l.frag.y {
		l.frag.y = y
	}
	if bottom > l.frag.bottom {
		l.frag.bottom = bottom
	}
}

func (l *homeworkLayout) pageHasContent() bool {
	return l.drew
}

func (l *homeworkLayout) startGrid(colW, leftX, rightX float64) {
	origin := leftX
	top := l.leftY
	if l.side == "right" {
		origin = rightX
		top = l.rightY
	}
	const gap = 1.5
	const cols = 4
	l.gridOn = true
	l.gridN = 0
	l.gridW = (colW - gap*float64(cols-1)) / float64(cols)
	for i := 0; i < cols; i++ {
		l.gridX[i] = origin + float64(i)*(l.gridW+gap)
		l.gridY[i] = top
	}
}

func (l *homeworkLayout) nextGrid() {
	if !l.gridOn || l.gridN >= 3 {
		return
	}
	l.gridN++
}

func (l *homeworkLayout) gap(amount float64) {
	if l.gridOn {
		l.gridY[l.gridN] += amount
		return
	}
	if l.side == "left" {
		if l.leftY > homeworkBodyTopMm+0.2 {
			l.leftY += amount
		}
		return
	}
	if l.rightY > homeworkBodyTopMm+0.2 {
		l.rightY += amount
	}
}

func (l *homeworkLayout) drawPageHeader() {
	if l.head.subject == "" {
		return
	}
	text := fmt.Sprintf("%s . S%d . D%d . %s . p%d", l.head.subject, l.head.week, l.head.day, l.head.date, l.page)
	_, _, leftX, rightX := homeworkGeom()
	l.setFont(true, homeworkFontPt)
	_, headH, _, _ := homeworkFrames()
	sizeMm := homeworkFontPt * 25.4 / 72.0
	y := HomeworkMarginMm + (headH-sizeMm)/2
	l.drawText(leftX+homeworkPadMm, y, text)
	l.drawText(rightX+homeworkPadMm, y, text)
	l.setFont(false, homeworkFontPt)
}

func (l *homeworkLayout) drawBanner(_, _ string) {
	l.leftY = homeworkBodyTopMm
	l.rightY = homeworkBodyTopMm
	l.side = "left"
	l.setFont(false, homeworkFontPt)
}

// Keep the instruction under Escribe, the figure, retry notes and all
// writing rules with their question, up to the next item or column.
func bilingualBlock(lines []string, activity bool) (string, int) {
	id := ""
	if activity {
		id, _ = activityNumber(lines[0])
		if lines[0] == "## Escribe" {
			id = "escribe"
		}
	}
	n := 2
	for id != "" && n < len(lines) {
		line := strings.TrimSpace(lines[n])
		_, numbered := activityNumber(line)
		nextQuestion := numbered && n+1 < len(lines) && strings.HasPrefix(lines[n+1], homeworkEnglishMark)
		if nextQuestion || strings.HasPrefix(line, "## ") || (line == "" && id != "escribe") {
			break
		}
		if strings.HasPrefix(line, "@@") && !isParallelMark(line) {
			break
		}
		n++
	}
	return id, n
}

type bilingualRow struct {
	mark, text string
	y          float64
}

func bilingualRows(lines []string, width float64) ([]bilingualRow, float64) {
	var rows []bilingualRow
	var height float64
	for _, line := range lines {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
			height += homeworkLineHmm * 0.35
		case line == homeworkFigureMark:
			rows = append(rows, bilingualRow{mark: line, y: height})
			height += homeworkFigureHmm
		case strings.HasPrefix(line, homeworkEnglishMark):
		case isUnderscoreLine(line):
			rows = append(rows, bilingualRow{text: line, y: height})
			height += homeworkLineHmm
		default:
			face, pt, w, h := liberationRegular, homeworkFontPt, width, homeworkLineHmm
			prefix := ""
			if strings.HasPrefix(line, homeworkEnglishMark) {
				prefix = homeworkEnglishMark
				pt, w, h = homeworkEnglishPt, width-homeworkEnglishPadMm, homeworkEnglishHmm
			} else if strings.HasPrefix(line, "## ") {
				prefix = "## "
				face, pt = liberationBold, 11
			}
			for _, part := range wrapClassLine(face, pt, strings.TrimPrefix(line, prefix), w) {
				rows = append(rows, bilingualRow{prefix, part, height})
				height += h
			}
		}
	}
	return rows, height
}

// Measure the pair and any answer area before choosing a column. The same
// wrapped rows drive both the drawing and the single zoom/review rectangle.
func (l *homeworkLayout) writeBilingual(lines []string, colW, maxY, leftX, rightX float64) (int, error) {
	l.endItem()
	id, n := bilingualBlock(lines, l.onActivity)
	block := strings.Join(lines[:n], "\n")
	if l.gridOn && strings.Contains(block, homeworkFigureMark) {
		return 0, fmt.Errorf("figure belongs above @@TRES, not inside a grid cell")
	}
	boxW := colW
	width := colW - 2*homeworkPadMm
	if l.gridOn {
		boxW = l.gridW
		width = l.gridW - 2*homeworkPadMm
	}
	rows, height := bilingualRows(lines[:n], width)
	heading := strings.HasPrefix(lines[0], "## ")
	if heading {
		l.gap(homeworkLineHmm * 0.55)
	}
	if height > maxY-homeworkBodyTopMm {
		return 0, fmt.Errorf("homework item %q exceeds column height", id)
	}
	var x float64
	var top *float64
	if l.gridOn {
		if l.gridY[l.gridN]+height > maxY {
			return 0, fmt.Errorf("homework grid item %q exceeds column height", id)
		}
		x = l.gridX[l.gridN]
		y0 := l.gridY[l.gridN]
		top = &y0
	} else {
		if l.side == "left" && l.leftY+height > maxY {
			l.side = "right"
		}
		if l.side == "right" && l.rightY+height > maxY {
			l.newSheet()
		}
		x, top = leftX, &l.leftY
		if l.side == "right" {
			x, top = rightX, &l.rightY
		}
	}
	for _, r := range rows {
		y := *top + r.y
		switch r.mark {
		case homeworkFigureMark:
			figure := week11Figure(l.head.day, l.head.section)
			if figure == "" {
				return 0, fmt.Errorf("missing figure for day %d %s", l.head.day, l.head.section)
			}
			scale := min(width/220, homeworkFigureHmm/100)
			fmt.Fprintf(&l.cur, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="none" stroke="#cccccc" stroke-width="0.2"/>`,
				x+homeworkPadMm, y, width, homeworkFigureHmm)
			fmt.Fprintf(&l.cur, `<g transform="translate(%.3f %.3f) scale(%.6f)">%s</g>`,
				x+(boxW-220*scale)/2, y+(homeworkFigureHmm-100*scale)/2, scale, figure)
		case homeworkEnglishMark:
			l.setFont(false, homeworkEnglishPt)
			fmt.Fprintf(&l.cur, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#cccccc" stroke-width="0.25"/><g fill="#555555">`,
				x+homeworkPadMm, y, x+homeworkPadMm, y+homeworkEnglishHmm)
			l.drawText(x+homeworkPadMm+homeworkEnglishPadMm, y, r.text)
			l.cur.WriteString(`</g>`)
		case "## ":
			l.setFont(true, 11)
			l.paintLine(x, y, colW, r.text)
		default:
			l.setFont(false, homeworkFontPt)
			l.paintLine(x, y, colW, r.text)
		}
	}
	l.setFont(false, homeworkFontPt)
	if id != "" {
		l.curRegions = append(l.curRegions, HomeworkRegion{ID: id, X: x + homeworkPadMm, Y: *top, W: width, H: height})
	}
	*top += height
	if l.gridOn {
		l.gridY[l.gridN] = *top
	}
	if heading {
		l.gap(homeworkLineHmm * 0.55)
	}
	return n, nil
}

func (l *homeworkLayout) writeLine(text string, colW, maxY, leftX, rightX float64) {
	width := colW
	if l.gridOn {
		width = l.gridW
	}
	if isUnderscoreLine(strings.TrimSpace(text)) {
		l.placeLine(text, width, maxY, leftX, rightX)
		return
	}
	for _, sub := range wrapClassLine(l.face(), l.fontPt, text, width-2*homeworkPadMm) {
		l.placeLine(sub, width, maxY, leftX, rightX)
	}
}

func (l *homeworkLayout) placeLine(text string, colW, maxY, leftX, rightX float64) {
	if l.gridOn {
		y := l.gridY[l.gridN]
		if y+homeworkLineHmm <= maxY {
			l.paintLine(l.gridX[l.gridN], y, colW, text)
			l.gridY[l.gridN] = y + homeworkLineHmm
		}
		return
	}
	for {
		if l.side == "left" {
			y := l.leftY
			if y+homeworkLineHmm <= maxY {
				l.paintLine(leftX, y, colW, text)
				l.noteItemLine(leftX, y, colW, "left")
				l.leftY = y + homeworkLineHmm
				return
			}
			l.side = "right"
			continue
		}
		y := l.rightY
		if y+homeworkLineHmm <= maxY {
			l.paintLine(rightX, y, colW, text)
			l.noteItemLine(rightX, y, colW, "right")
			l.rightY = y + homeworkLineHmm
			return
		}
		l.newSheet()
	}
}

func (l *homeworkLayout) paintLine(x, y, colW float64, text string) {
	l.drew = true
	if isUnderscoreLine(strings.TrimSpace(text)) {
		ruleY := y + homeworkLineHmm*0.72
		fmt.Fprintf(&l.cur, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#dddddd" stroke-width="0.25"/>`,
			x+homeworkPadMm, ruleY, x+colW-homeworkPadMm, ruleY)
		return
	}
	l.drawText(x+homeworkPadMm, y, text)
}

func (l *homeworkLayout) drawText(x, yTop float64, text string) {
	text = strings.TrimRight(text, " \t")
	if text == "" {
		return
	}
	sizeMm := l.fontPt * 25.4 / 72.0
	baseline := yTop + sizeMm*0.8
	weight := "400"
	if l.bold {
		weight = "700"
	}
	fmt.Fprintf(&l.cur, `<text x="%.2f" y="%.2f" font-size="%.2f" font-weight="%s" font-family="Raleway, Liberation Sans, sans-serif">%s</text>`,
		x, baseline, sizeMm, weight, homeworkXML(text))
}

// HomeworkPhotoSVG is one evidence sheet: the same header and margins, with
// three rows on the left page and three on the right. Six photos is the maximum.
func HomeworkPhotoSVG(planDay int, section string, page int) string {
	return homeworkPhotoPage(planDay, section, page, nil)
}

// HomeworkEvidenceSVG is the evidence sheet with the photos published from Preparación.
func HomeworkEvidenceSVG(planDay int, section string, page int, keys []string) string {
	return homeworkPhotoPage(planDay, section, page, keys)
}

func homeworkPhotoPage(planDay int, section string, page int, keys []string) string {
	head := homeworkHeadFor(planDay, section)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.2f %.2f">`, HomeworkPageWidthMm, HomeworkPageHeightMm)
	fmt.Fprintf(&b, `<rect width="%.2f" height="%.2f" fill="#ffffff"/>`, HomeworkPageWidthMm, HomeworkPageHeightMm)
	_, headH, _, _ := homeworkFrames()
	_, _, leftX, rightX := homeworkGeom()
	label := fmt.Sprintf("%s . S%d . D%d . %s . p%d", head.subject, head.week, head.day, head.date, page)
	sizeMm := homeworkFontPt * 25.4 / 72.0
	y := HomeworkMarginMm + (headH-sizeMm)/2 + sizeMm*0.8
	for _, x := range []float64{leftX, rightX} {
		fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" font-size="%.2f" font-weight="700" font-family="Raleway, Liberation Sans, sans-serif">%s</text>`,
			x+homeworkPadMm, y, sizeMm, homeworkXML(label))
	}
	for i, frame := range homeworkPhotoFrames() {
		fmt.Fprintf(&b, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="#ffffff" stroke="#bbbbbb" stroke-width="0.3"/>`,
			frame[0], frame[1], frame[2], frame[3])
		if i < len(keys) && keys[i] != "" {
			b.WriteString(layoutImageMarkup(frame[0], frame[1], frame[2], frame[3], 0, 0, 1, keys[i]))
		}
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// homeworkPhotoFrames is three rows on each page of the sheet. The left page
// takes the first three photos and the right page the next three.
// HomeworkPhotoFrames is the six photo slots, in millimetres, left column then right.
func HomeworkPhotoFrames() [][4]float64 {
	return homeworkPhotoFrames()
}

func homeworkPhotoFrames() [][4]float64 {
	colW, maxY, leftX, rightX := homeworkGeom()
	bodyY := homeworkBodyTopMm - homeworkPadMm
	const rows = 3
	const gap = 4.0
	rowH := (maxY - bodyY - gap*float64(rows-1)) / float64(rows)
	frames := make([][4]float64, 0, rows*2)
	for _, x := range []float64{leftX, rightX} {
		for i := 0; i < rows; i++ {
			frames = append(frames, [4]float64{x, bodyY + float64(i)*(rowH+gap), colW, rowH})
		}
	}
	return frames
}

func homeworkXML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	return s
}
