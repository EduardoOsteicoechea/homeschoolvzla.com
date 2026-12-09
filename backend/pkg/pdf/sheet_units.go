package pdf

import (
	"fmt"
	"math"
	"strings"
)

const (
	unitPageW   = 279.4
	unitPageH   = 215.9
	unitMargin  = 6.0
	unitRow     = 3.0
	unitRowGap  = 1.0
	unitInset   = 1.0
	unitQuantum = 0.05
	unitContent = 2
	unitRules   = 2
)

type unitBand struct{ top, bot float64 }

type unitItem struct {
	kind  string
	text  string
	rules int
}

func snapMm(v float64) float64 {
	return math.Round(v/unitQuantum) * unitQuantum
}

func unitColumns() [4][2]float64 {
	center := unitPageW / 2
	outerL := unitMargin
	outerR := unitPageW - unitMargin
	centralL := center - unitMargin
	centralR := center + unitMargin
	leftMid := (outerL + centralL) / 2
	rightMid := (centralR + outerR) / 2
	return [4][2]float64{
		{outerL, leftMid - unitMargin},
		{leftMid + unitMargin, centralL},
		{centralR, rightMid - unitMargin},
		{rightMid + unitMargin, outerR},
	}
}

func unitBands() []unitBand {
	bottom := unitPageH - unitMargin
	var bands []unitBand
	y := unitMargin
	for y+unitRow <= bottom+0.001 {
		bands = append(bands, unitBand{top: y, bot: y + unitRow})
		y += unitRow + unitRowGap
	}
	return bands
}

func runeWidth(r rune, bold bool) float64 {
	base := 1.55
	if bold {
		base = 1.68
	}
	switch r {
	case ' ', 'i', 'l', 'I', 'j', 't', 'f', 'r', '.', ',', ':', ';', '\'':
		return base * 0.45
	case 'm', 'w', 'M', 'W', '—':
		return base * 1.4
	default:
		return base
	}
}

func textWidth(s string, bold bool) float64 {
	w := 0.0
	for _, r := range s {
		w += runeWidth(r, bold)
	}
	return w
}

func wrapText(s string, width float64, bold bool) []string {
	words := strings.Fields(s)
	if len(words) == 0 {
		return nil
	}
	var lines []string
	cur := words[0]
	for _, word := range words[1:] {
		trial := cur + " " + word
		if textWidth(trial, bold) <= width {
			cur = trial
			continue
		}
		lines = append(lines, cur)
		cur = word
	}
	return append(lines, cur)
}

func xmlText(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

func parseUnitItems(src string) []unitItem {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	var items []unitItem
	for i := 0; i < len(lines); i++ {
		raw := strings.TrimSpace(lines[i])
		if raw == "@@COL" || strings.HasPrefix(raw, "@@TITULO ") || strings.HasPrefix(raw, "@@SUB ") || raw == "@@MAPA" {
			continue
		}
		if raw == "" {
			if len(items) == 0 || items[len(items)-1].kind != "gap" {
				items = append(items, unitItem{kind: "gap"})
			}
			continue
		}
		if raw == "@@HOJA" {
			items = append(items, unitItem{kind: "sheet"})
			continue
		}
		if strings.HasPrefix(raw, "## ") {
			items = append(items, unitItem{kind: "heading", text: strings.TrimSpace(raw[3:])})
			continue
		}
		if strings.HasPrefix(raw, "Lo que aprendes hoy:") {
			items = append(items, unitItem{kind: "heading", text: raw})
			continue
		}
		if strings.HasPrefix(raw, "____") {
			items = append(items, unitItem{kind: "answer", rules: 1})
			continue
		}
		if _, ok := activityNumber(raw); ok {
			for i+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i+1]), "____") {
				i++
			}
			items = append(items, unitItem{kind: "question", text: raw, rules: unitRules})
			continue
		}
		if len(items) > 0 && items[len(items)-1].kind == "paragraph" {
			items[len(items)-1].text += " " + raw
			continue
		}
		items = append(items, unitItem{kind: "paragraph", text: raw})
	}
	for i := 0; i < len(items)-1; i++ {
		if items[i].kind == "paragraph" && items[i+1].kind == "answer" {
			items[i].kind = "question"
		}
	}
	return items
}

type unitFlow struct {
	bands   []unitBand
	cols    [4][2]float64
	pages   [][]SheetUnit
	regions [][]HomeworkRegion
	kinds   []string
	col     int
	row     int
	section string
	day     int
	seq     int
}

func (f *unitFlow) width() float64 {
	left, right := f.cols[f.col][0], f.cols[f.col][1]
	return right - left - 2*unitInset
}

func (f *unitFlow) advance() {
	f.col++
	f.row = unitContent
	if f.col >= len(f.cols) {
		f.pages = append(f.pages, nil)
		f.regions = append(f.regions, nil)
		f.kinds = append(f.kinds, "clase")
		f.col = 0
	}
}

func (f *unitFlow) reserve(n int) {
	if n <= len(f.bands) && f.row+n > len(f.bands) {
		f.advance()
	}
}

func (f *unitFlow) nextID(kind string) string {
	f.seq++
	return fmt.Sprintf("d%d-%s-s%d-%s-%d", f.day, f.section, len(f.pages), kind, f.seq)
}

func unitSVG(w, h float64, body string) string {
	return fmt.Sprintf(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.2f %.2f" width="%.2fmm" height="%.2fmm">%s</svg>`,
		snapMm(w), snapMm(h), snapMm(w), snapMm(h), body,
	)
}

func textBody(lines []string, bold bool) string {
	weight := "400"
	if bold {
		weight = "700"
	}
	var b strings.Builder
	for i, line := range lines {
		y := snapMm(float64(i)*(unitRow+unitRowGap) + unitRow*0.91)
		fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" font-size="%.2f" font-weight="%s" font-family="Helvetica, Arial, sans-serif">%s</text>`,
			unitInset, y, unitRow, weight, xmlText(line))
	}
	return b.String()
}

func ruleBody(n int, width float64) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		y := snapMm(float64(i)*(unitRow+unitRowGap) + unitRow*0.91)
		fmt.Fprintf(&b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#000" stroke-width="0.30"/>`,
			unitInset, y, snapMm(width-unitInset), y)
	}
	return b.String()
}

func blockHeight(rows int) float64 {
	if rows < 1 {
		rows = 1
	}
	return snapMm(float64(rows)*unitRow + float64(rows-1)*unitRowGap)
}

func (f *unitFlow) place(kind, body string, rows int, bold bool) SheetUnit {
	f.reserve(rows)
	left := f.cols[f.col][0]
	top := f.bands[f.row].top
	width := snapMm(f.cols[f.col][1] - left)
	height := blockHeight(rows)
	unit := SheetUnit{
		ID:    f.nextID(kind),
		Kind:  kind,
		Sheet: len(f.pages),
		X:     snapMm(left),
		Y:     snapMm(top),
		W:     width,
		H:     height,
		Rev:   1,
		SVG:   unitSVG(width, height, body),
	}
	if bold {
		_ = bold
	}
	f.pages[len(f.pages)-1] = append(f.pages[len(f.pages)-1], unit)
	f.row += rows
	if f.row >= len(f.bands) {
		f.advance()
	}
	return unit
}

func (f *unitFlow) gap() {
	if f.row <= unitContent {
		return
	}
	f.row++
	if f.row >= len(f.bands) {
		f.advance()
	}
}

func (f *unitFlow) sheet() {
	if len(f.pages[len(f.pages)-1]) > 0 || f.col > 0 || f.row > unitContent {
		f.pages = append(f.pages, nil)
		f.regions = append(f.regions, nil)
		f.kinds = append(f.kinds, "actividad")
		f.col = 0
		f.row = unitContent
	} else {
		f.kinds[len(f.kinds)-1] = "actividad"
	}
}

func (f *unitFlow) stampCodes(level string, week, day int, date string) {
	for sheet := range f.pages {
		var codes []SheetUnit
		for col, pair := range f.cols {
			code := fmt.Sprintf("%s.%d.%d.%s.%d.%d.%s", level, week, day, f.section, sheet+1, col+1, date)
			width := snapMm(pair[1] - pair[0])
			body := textBody([]string{code}, false)
			codes = append(codes, SheetUnit{
				ID:    fmt.Sprintf("d%d-%s-s%d-code-%d", day, f.section, sheet+1, col+1),
				Kind:  "code",
				Sheet: sheet + 1,
				X:     snapMm(pair[0]),
				Y:     snapMm(f.bands[0].top),
				W:     width,
				H:     snapMm(unitRow),
				Rev:   1,
				SVG:   unitSVG(width, unitRow, body),
			})
		}
		f.pages[sheet] = append(codes, f.pages[sheet]...)
		for i := range f.pages[sheet] {
			f.pages[sheet][i].Sheet = sheet + 1
		}
	}
}

func composePage(units []SheetUnit) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.2f %.2f">`, unitPageW, unitPageH)
	fmt.Fprintf(&b, `<rect width="%.2f" height="%.2f" fill="#ffffff"/>`, unitPageW, unitPageH)
	for _, unit := range units {
		inner := unit.SVG
		if i := strings.Index(inner, ">"); i >= 0 {
			inner = inner[i+1:]
		}
		inner = strings.TrimSuffix(inner, "</svg>")
		fmt.Fprintf(&b, `<g transform="translate(%.2f %.2f)">%s</g>`, unit.X, unit.Y, inner)
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func unionBox(a, b SheetUnit) HomeworkRegion {
	x1 := math.Min(a.X, b.X)
	y1 := math.Min(a.Y, b.Y)
	x2 := math.Max(a.X+a.W, b.X+b.W)
	y2 := math.Max(a.Y+a.H, b.Y+b.H)
	return HomeworkRegion{ID: a.ID, X: snapMm(x1), Y: snapMm(y1), W: snapMm(x2 - x1), H: snapMm(y2 - y1)}
}

// RenderSheetUnits lays day 49 on the 3 mm grid. The orange lattice is not drawn.
func RenderSheetUnits(planDay int, section, src string) ([]HomeworkPage, error) {
	if planDay != 49 {
		return nil, fmt.Errorf("solo el día 49")
	}
	if section == "mat" {
		if cut := strings.Index(src, "\n@@HOJA"); cut >= 0 {
			src = src[:cut]
		}
	}
	level, week, date := "3er", 10, "2026-12-10"
	flow := &unitFlow{
		bands:   unitBands(),
		cols:    unitColumns(),
		pages:   [][]SheetUnit{nil},
		regions: [][]HomeworkRegion{nil},
		kinds:   []string{"clase"},
		row:     unitContent,
		section: section,
		day:     planDay,
	}
	var open *SheetUnit
	var answers []SheetUnit
	closeQuestion := func() {
		if open == nil {
			return
		}
		region := HomeworkRegion{ID: open.ID, X: open.X, Y: open.Y, W: open.W, H: open.H, PromptH: open.H}
		for _, ans := range answers {
			box := unionBox(*open, ans)
			region.X, region.Y, region.W, region.H = box.X, box.Y, box.W, box.H
			region.ID = open.ID
		}
		sheet := open.Sheet - 1
		if sheet >= 0 && sheet < len(flow.regions) {
			flow.regions[sheet] = append(flow.regions[sheet], region)
		}
		open = nil
		answers = nil
	}
	for _, item := range parseUnitItems(src) {
		switch item.kind {
		case "sheet":
			closeQuestion()
			flow.sheet()
		case "gap":
			closeQuestion()
			flow.gap()
		case "heading":
			closeQuestion()
			lines := wrapText(item.text, flow.width(), true)
			if len(lines) == 0 {
				lines = []string{item.text}
			}
			flow.place("heading", textBody(lines, true), len(lines), true)
		case "paragraph":
			closeQuestion()
			lines := wrapText(item.text, flow.width(), false)
			if len(lines) == 0 {
				continue
			}
			flow.place("paragraph", textBody(lines, false), len(lines), false)
		case "question":
			closeQuestion()
			lines := wrapText(item.text, flow.width(), false)
			if len(lines) == 0 {
				lines = []string{item.text}
			}
			rules := item.rules
			if rules > 0 {
				flow.reserve(len(lines) + rules)
			}
			q := flow.place("question", textBody(lines, false), len(lines), false)
			open = &q
			if rules > 0 {
				ans := flow.place("answer", ruleBody(rules, q.W), rules, false)
				answers = []SheetUnit{ans}
				closeQuestion()
			}
		case "answer":
			width := flow.cols[flow.col][1] - flow.cols[flow.col][0]
			ans := flow.place("answer", ruleBody(1, width), 1, false)
			if open != nil {
				answers = append(answers, ans)
			}
		}
	}
	closeQuestion()
	if section == "mat" {
		flow.attachMathPractice()
	}
	for len(flow.pages) > 1 && len(flow.pages[len(flow.pages)-1]) == 0 {
		flow.pages = flow.pages[:len(flow.pages)-1]
		flow.regions = flow.regions[:len(flow.regions)-1]
		flow.kinds = flow.kinds[:len(flow.kinds)-1]
	}
	flow.stampCodes(level, week, planDay, date)
	out := make([]HomeworkPage, len(flow.pages))
	for i, units := range flow.pages {
		kind := HomeworkKindClass
		if i < len(flow.kinds) && flow.kinds[i] == "actividad" {
			kind = HomeworkKindActivity
		}
		regions := flow.regions[i]
		if regions == nil {
			regions = []HomeworkRegion{}
		}
		out[i] = HomeworkPage{
			SVG:     composePage(units),
			Kind:    kind,
			Regions: regions,
			Units:   units,
		}
	}
	return out, nil
}

// ReplaceSheetUnit swaps one unit SVG and rebuilds that page. Neighbors stay put.
func ReplaceSheetUnit(pages []HomeworkPage, id, svg string, rev int) ([]HomeworkPage, bool) {
	found := false
	for i := range pages {
		for j := range pages[i].Units {
			if pages[i].Units[j].ID != id {
				continue
			}
			pages[i].Units[j].SVG = svg
			pages[i].Units[j].Rev = rev
			pages[i].SVG = composePage(pages[i].Units)
			found = true
		}
	}
	return pages, found
}
