package pdf

import (
	"fmt"
	"math"
	"strings"
)

const (
	unitPageW     = 279.4
	unitPageH     = 215.9
	unitMargin    = 6.0
	unitRow       = 3.0
	unitRowGap    = 1.0
	unitInset     = 1.0
	unitQuantum   = 0.05
	unitContent   = 2
	unitRules     = 2
	unitPromptPad = 1
)

type unitBand struct{ top, bot float64 }

type unitItem struct {
	kind    string
	text    string
	english string
	rules   int
	group   int
	italic  bool
}

type unitLine struct {
	text   string
	bold   bool
	italic bool
	gray   bool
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

// unitTextBase is the first baseline inside a 3 mm row. Arial's ascender is
// about 0.92 em, so 3.10 mm leaves the accents below a zoom frame that sits
// on the edge of the question.
const unitTextBase = 3.10

// runeWidth is the advance of one glyph at the 3 mm sheet size.
// Helvetica is named in the SVG and is not installed here, so the sheet
// paints in Arial. These fractions are Arial's advances, plus a small margin
// so a line the wrapper keeps still fits inside the column.
func runeWidth(r rune, bold bool) float64 {
	em := arialEm(foldAccent(r))
	if bold {
		em *= 1.08
	}
	return unitRow * em * 1.03
}

func foldAccent(r rune) rune {
	switch r {
	case 'á', 'à', 'â', 'ä', 'ã':
		return 'a'
	case 'Á', 'À', 'Â', 'Ä', 'Ã':
		return 'A'
	case 'é', 'è', 'ê', 'ë':
		return 'e'
	case 'É', 'È', 'Ê', 'Ë':
		return 'E'
	case 'í', 'ì', 'î', 'ï':
		return 'i'
	case 'Í', 'Ì', 'Î', 'Ï':
		return 'I'
	case 'ó', 'ò', 'ô', 'ö', 'õ':
		return 'o'
	case 'Ó', 'Ò', 'Ô', 'Ö', 'Õ':
		return 'O'
	case 'ú', 'ù', 'û', 'ü':
		return 'u'
	case 'Ú', 'Ù', 'Û', 'Ü':
		return 'U'
	case 'ñ':
		return 'n'
	case 'Ñ':
		return 'N'
	case 'ç':
		return 'c'
	case 'Ç':
		return 'C'
	default:
		return r
	}
}

func arialEm(r rune) float64 {
	switch r {
	case ' ', 'f', 't', 'I', '.', ',', ':', ';', '\'', '´':
		return 0.278
	case 'i', 'j', 'l':
		return 0.222
	case 'r', '-', '/':
		return 0.333
	case 'c', 'k', 's', 'v', 'x', 'y', 'z', 'J':
		return 0.500
	case 'm', 'M':
		return 0.833
	case 'w':
		return 0.722
	case 'A', 'B', 'E', 'K', 'P', 'S', 'V', 'X', 'Y':
		return 0.667
	case 'C', 'D', 'H', 'N', 'R', 'U':
		return 0.722
	case 'F', 'T', 'Z':
		return 0.611
	case 'G', 'O', 'Q':
		return 0.778
	case 'L', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return 0.556
	case 'W':
		return 0.944
	case '—':
		return 1.000
	case '–':
		return 0.500
	default:
		if r >= 'a' && r <= 'z' {
			return 0.556
		}
		return 0.620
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
	group := 0
	inGroup := false
	nextItalic := false
	for i := 0; i < len(lines); i++ {
		raw := strings.TrimSpace(lines[i])
		if raw == "@@COL" || strings.HasPrefix(raw, "@@TITULO ") || strings.HasPrefix(raw, "@@SUB ") || raw == "@@MAPA" {
			if raw == "@@COL" {
				inGroup = false
			}
			continue
		}
		if raw == "@@TRES" {
			inGroup = true
			group++
			continue
		}
		if raw == "@@|" {
			continue
		}
		if raw == "" {
			if len(items) == 0 || items[len(items)-1].kind != "gap" {
				items = append(items, unitItem{kind: "gap"})
			}
			continue
		}
		if raw == "@@MEDIO" {
			inGroup = false
			items = append(items, unitItem{kind: "half"})
			continue
		}
		if raw == "@@HOJA" {
			inGroup = false
			items = append(items, unitItem{kind: "sheet"})
			continue
		}
		if strings.HasPrefix(raw, homeworkEnglishMark) {
			if n := len(items); n > 0 {
				kind := items[n-1].kind
				if kind == "heading" || kind == "paragraph" || kind == "question" {
					if items[n-1].english != "" {
						items[n-1].english += " "
					}
					items[n-1].english += strings.TrimSpace(raw[len(homeworkEnglishMark):])
				}
			}
			continue
		}
		if strings.HasPrefix(raw, "@@FIG") {
			items = append(items, unitItem{kind: "figure"})
			continue
		}
		if raw == "@@C" {
			nextItalic = true
			continue
		}
		if strings.HasPrefix(raw, "## ") {
			inGroup = false
			nextItalic = false
			items = append(items, unitItem{kind: "heading", text: strings.TrimSpace(raw[3:])})
			continue
		}
		if strings.HasPrefix(raw, "Lo que aprendes hoy:") {
			items = append(items, unitItem{kind: "heading", text: raw})
			continue
		}
		if strings.HasPrefix(raw, "____") {
			item := unitItem{kind: "answer", rules: 1}
			if inGroup {
				item.group = group
			}
			items = append(items, item)
			continue
		}
		if _, ok := activityNumber(raw); ok {
			rules := 0
			if i+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i+1]), "____") {
				rules = unitRules
				for i+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i+1]), "____") {
					i++
				}
			}
			item := unitItem{kind: "question", text: raw, rules: rules}
			if inGroup {
				item.group = group
			}
			items = append(items, item)
			continue
		}
		if len(items) > 0 && items[len(items)-1].kind == "paragraph" {
			items[len(items)-1].text += " " + raw
			continue
		}
		items = append(items, unitItem{kind: "paragraph", text: raw, italic: nextItalic})
		nextItalic = false
	}
	for i := 0; i < len(items)-1; i++ {
		if items[i].kind == "paragraph" && items[i+1].kind == "answer" {
			items[i].kind = "question"
			items[i].group = items[i+1].group
		}
	}
	return items
}

func wrapItem(text, _ string, width float64, bold bool) []unitLine {
	var lines []unitLine
	for _, line := range wrapText(text, width, bold) {
		lines = append(lines, unitLine{text: line, bold: bold})
	}
	if len(lines) == 0 && text != "" {
		lines = []unitLine{{text: text, bold: bold}}
	}
	return lines
}

type unitFlow struct {
	bands        []unitBand
	cols         [4][2]float64
	pages        [][]SheetUnit
	regions      [][]HomeworkRegion
	kinds        []string
	blocked      [][]bool
	col          int
	row          int
	colMin       int
	colMax       int
	evenEvery    int
	evenLeft     int
	evenUsed     int
	evidencePage int
	section      string
	day          int
	seq          int
}

func (f *unitFlow) width() float64 {
	left, right := f.cols[f.col][0], f.cols[f.col][1]
	return right - left - 2*unitInset
}

func (f *unitFlow) advance() {
	f.col++
	f.row = unitContent
	limit := len(f.cols)
	if f.colMax > 0 {
		limit = f.colMax
	}
	if f.col < limit {
		return
	}
	kind := "clase"
	if n := len(f.kinds); n > 0 {
		kind = f.kinds[n-1]
	}
	f.pages = append(f.pages, nil)
	f.regions = append(f.regions, nil)
	f.kinds = append(f.kinds, kind)
	f.blocked = nil
	if f.colMin > 0 {
		f.col = f.colMin
		return
	}
	f.col = 0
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
		y := snapMm(float64(i)*(unitRow+unitRowGap) + unitTextBase)
		fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" font-size="%.2f" font-weight="%s" font-family="Helvetica, Arial, sans-serif">%s</text>`,
			unitInset, y, unitRow, weight, xmlText(line))
	}
	return b.String()
}

func textBodyLines(lines []unitLine) string {
	var b strings.Builder
	for i, line := range lines {
		y := snapMm(float64(i)*(unitRow+unitRowGap) + unitTextBase)
		weight := "400"
		if line.bold {
			weight = "700"
		}
		fill := ""
		if line.gray {
			fill = ` fill="#555555"`
		}
		style := ""
		if line.italic {
			style = ` font-style="italic"`
		}
		fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" font-size="%.2f" font-weight="%s"%s%s font-family="Helvetica, Arial, sans-serif">%s</text>`,
			unitInset, y, unitRow, weight, style, fill, xmlText(line.text))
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

func (f *unitFlow) skip(n int) {
	if n < 1 {
		n = 1
	}
	if f.blocked == nil {
		f.reserve(n)
		return
	}
	limit := len(f.bands)*len(f.cols)*2 + 4
	for step := 0; step < limit; step++ {
		if f.row+n <= len(f.bands) && !f.blockedSpan(f.col, f.row, n) {
			return
		}
		if f.row+n > len(f.bands) {
			f.advance()
			if f.blocked == nil {
				return
			}
			continue
		}
		f.row++
	}
}

func (f *unitFlow) blockedSpan(col, row, n int) bool {
	if f.blocked == nil || col < 0 || col >= len(f.blocked) {
		return false
	}
	for i := 0; i < n; i++ {
		r := row + i
		if r >= 0 && r < len(f.blocked[col]) && f.blocked[col][r] {
			return true
		}
	}
	return false
}

func (f *unitFlow) place(kind, body string, rows int, bold bool) SheetUnit {
	if f.evenEvery > 0 && f.evenLeft > 0 && kind != "answer" && f.evenUsed >= f.evenEvery {
		f.advance()
		f.evenUsed = 0
		f.evenLeft--
		if f.evenLeft == 0 {
			f.evenEvery = 0
		}
	}
	f.evenUsed += rows
	f.skip(rows)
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

func (f *unitFlow) spanWidth() float64 {
	return f.cols[len(f.cols)-1][1] - f.cols[0][0]
}

func (f *unitFlow) widthAt(col int) float64 {
	return f.cols[col][1] - f.cols[col][0] - 2*unitInset
}

// newLatticePage starts a fresh sheet when a block needs every column at once.
func (f *unitFlow) newLatticePage() {
	kind := "clase"
	if n := len(f.kinds); n > 0 {
		kind = f.kinds[n-1]
	}
	if len(f.pages[len(f.pages)-1]) == 0 && f.col == 0 && f.row == unitContent {
		return
	}
	f.pages = append(f.pages, nil)
	f.regions = append(f.regions, nil)
	f.kinds = append(f.kinds, kind)
	f.col = 0
	f.row = unitContent
}

func (f *unitFlow) placeWide(kind, body string, rows int) SheetUnit {
	if rows < 1 {
		rows = 1
	}
	if f.row+rows > len(f.bands) {
		f.newLatticePage()
	}
	left := f.cols[0][0]
	top := f.bands[f.row].top
	width := snapMm(f.spanWidth())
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
	f.pages[len(f.pages)-1] = append(f.pages[len(f.pages)-1], unit)
	f.row += rows
	f.col = 0
	if f.row >= len(f.bands) {
		f.newLatticePage()
	}
	return unit
}

func (f *unitFlow) placeAt(col, row int, kind, body string, rows int) SheetUnit {
	left := f.cols[col][0]
	top := f.bands[row].top
	width := snapMm(f.cols[col][1] - left)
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
	f.pages[len(f.pages)-1] = append(f.pages[len(f.pages)-1], unit)
	return unit
}

func (f *unitFlow) figureBody(width, height float64) (string, error) {
	figure := week11Figure(f.day, f.section)
	if figure == "" {
		return "", fmt.Errorf("missing figure for day %d %s", f.day, f.section)
	}
	scale := width / 220
	if scale*100 > height {
		scale = height / 100
	}
	x := (width - 220*scale) / 2
	y := (height - 100*scale) / 2
	body := fmt.Sprintf(
		`<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="#ffffff" stroke="#cccccc" stroke-width="0.2"/>`+
			`<g transform="translate(%.3f %.3f) scale(%.6f)">%s</g>`,
		0.4, 0.4, width-0.8, height-0.8, x, y, scale, figure,
	)
	return body, nil
}

func (f *unitFlow) placeBand(items []unitItem) {
	type cell struct {
		lines []unitLine
		rules int
	}
	var cells []cell
	for _, item := range items {
		switch item.kind {
		case "question":
			col := len(cells)
			if col >= len(f.cols) {
				col = len(f.cols) - 1
			}
			cells = append(cells, cell{lines: wrapItem(item.text, item.english, f.widthAt(col), false)})
		case "answer":
			if n := len(cells); n > 0 {
				cells[n-1].rules++
			}
		}
	}
	if len(cells) > len(f.cols) {
		cells = cells[:len(f.cols)]
	}
	maxLines := 1
	maxRules := unitRules
	for i := range cells {
		if cells[i].rules < unitRules {
			cells[i].rules = unitRules
		}
		if cells[i].rules > maxRules {
			maxRules = cells[i].rules
		}
		if len(cells[i].lines) > maxLines {
			maxLines = len(cells[i].lines)
		}
	}
	promptRows := maxLines + unitPromptPad
	maxRows := promptRows + maxRules
	if f.col != 0 || f.row+maxRows > len(f.bands) {
		f.newLatticePage()
	}
	start := f.row
	sheet := len(f.regions) - 1
	for i, cell := range cells {
		q := f.placeAt(i, start, "question", textBodyLines(cell.lines), promptRows)
		ans := f.placeAt(i, start+promptRows, "answer", ruleBody(cell.rules, q.W), cell.rules)
		box := unionBox(q, ans)
		if sheet >= 0 {
			f.regions[sheet] = append(f.regions[sheet], HomeworkRegion{
				ID: q.ID, X: box.X, Y: box.Y, W: box.W, H: box.H, PromptH: q.H,
			})
		}
	}
	f.row = start + maxRows
	f.col = 0
	if f.row >= len(f.bands) {
		f.newLatticePage()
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

func scienceEvidenceFrames() [][4]float64 {
	cols := unitColumns()
	x := cols[2][0]
	w := cols[3][1] - x
	top := unitBands()[unitContent].top
	bottom := unitPageH - unitMargin
	const gap = 4.0
	h := (bottom - top - 2*gap) / 3
	frames := make([][4]float64, 3)
	for i := 0; i < 3; i++ {
		frames[i] = [4]float64{x, top + float64(i)*(h+gap), w, h}
	}
	return frames
}

func itemsUntil(items []unitItem, kind string) []unitItem {
	for i, item := range items {
		if item.kind == kind {
			return items[:i]
		}
	}
	return items
}

func bandRows(items []unitItem, width float64) int {
	total := 0
	for i := 0; i < len(items); i++ {
		item := items[i]
		switch item.kind {
		case "gap":
			total++
		case "heading":
			n := len(wrapItem(item.text, item.english, width, true))
			if n < 1 {
				n = 1
			}
			total += n
		case "paragraph":
			total += len(wrapItem(item.text, item.english, width, false))
		case "question":
			n := len(wrapItem(item.text, item.english, width, false))
			if n < 1 {
				n = 1
			}
			extra := 0
			j := i + 1
			for j < len(items) && items[j].kind == "answer" {
				extra++
				j++
			}
			total += n + unitPromptPad + extra
			i = j - 1
		}
	}
	return total
}

func (f *unitFlow) armEven(items []unitItem, cols int) {
	f.evenEvery = 0
	f.evenLeft = 0
	f.evenUsed = 0
	if cols < 2 {
		return
	}
	width := f.cols[0][1] - f.cols[0][0] - 2*unitInset
	every := bandRows(items, width) / cols
	if every < 8 {
		return
	}
	f.evenEvery = every
	f.evenLeft = cols - 1
}

func (f *unitFlow) paintFigure(page int, x, y, w, h float64) {
	if page < 0 || page >= len(f.pages) || w < 20 || h < 28 {
		return
	}
	body, err := f.figureBody(w, h)
	if err != nil {
		return
	}
	f.pages[page] = append(f.pages[page], SheetUnit{
		ID:    fmt.Sprintf("d%d-%s-s%d-figura", f.day, f.section, page+1),
		Kind:  "figure",
		Sheet: page + 1,
		X:     snapMm(x),
		Y:     snapMm(y),
		W:     snapMm(w),
		H:     snapMm(h),
		Rev:   1,
		SVG:   unitSVG(w, h, body),
	})
}

func (f *unitFlow) paintSideFigure(page int) {
	x := f.cols[2][0]
	w := f.cols[3][1] - x
	top := f.bands[unitContent].top
	h := unitPageH - unitMargin - top
	f.paintFigure(page, x, top, w, h)
}

func (f *unitFlow) paintBottomFigure(page int) {
	if page < 0 || page >= len(f.pages) {
		return
	}
	top := f.bands[unitContent].top
	for _, unit := range f.pages[page] {
		if unit.Kind == "code" || unit.Kind == "figure" {
			continue
		}
		if bottom := unit.Y + unit.H; bottom > top {
			top = bottom
		}
	}
	top += 4
	bot := unitPageH - unitMargin
	f.paintFigure(page, unitMargin, top, unitPageW-2*unitMargin, bot-top)
}

func (f *unitFlow) paintEvidence(page int) {
	for i, frame := range scienceEvidenceFrames() {
		body := fmt.Sprintf(
			`<rect x="0.40" y="0.40" width="%.2f" height="%.2f" fill="#ffffff" stroke="#bbbbbb" stroke-width="0.30"/>`+
				`<text x="2.00" y="6.00" font-size="3.00" font-family="Raleway, Liberation Sans, sans-serif">Evidencia %d</text>`,
			frame[2]-0.8, frame[3]-0.8, i+1,
		)
		f.pages[page] = append(f.pages[page], SheetUnit{
			ID:    fmt.Sprintf("d%d-%s-s%d-evidencia-%d", f.day, f.section, page+1, i+1),
			Kind:  "photo",
			Sheet: page + 1,
			X:     snapMm(frame[0]),
			Y:     snapMm(frame[1]),
			W:     snapMm(frame[2]),
			H:     snapMm(frame[3]),
			Rev:   1,
			SVG:   unitSVG(frame[2], frame[3], body),
		})
	}
}

func latticeMeta(planDay int) (level string, week int, date string, ok bool) {
	switch planDay {
	case 49:
		return "3er", 10, "2026-12-10", true
	case 51:
		return "3er", 11, "2026-12-14", true
	case 52:
		return "3er", 11, "2026-12-15", true
	case 53:
		return "3er", 11, "2026-12-16", true
	case 54:
		return "3er", 11, "2026-12-17", true
	case 55:
		return "3er", 11, "2026-12-18", true
	default:
		return "", 0, "", false
	}
}

func figureAhead(items []unitItem) bool {
	for _, item := range items {
		if item.kind == "sheet" {
			return false
		}
		if item.kind == "figure" {
			return true
		}
	}
	return false
}

// RenderSheetUnits lays the sheet on the four-column, 3 mm grid used on day 49.
// The orange lattice is not drawn. Days 51–55 use that same grid.
// A disposition file places the saved boxes. Without one, the figure waits for a box.
func RenderSheetUnits(planDay int, section, src string) ([]HomeworkPage, error) {
	var layout *SheetLayout
	if saved, ok := ActiveSheetLayout(planDay, section); ok {
		layout = &saved
	}
	return renderSheetUnits(planDay, section, src, layout)
}

func renderSheetUnits(planDay int, section, src string, layout *SheetLayout) ([]HomeworkPage, error) {
	level, week, date, ok := latticeMeta(planDay)
	if !ok {
		return nil, fmt.Errorf("sin retícula para el día %d", planDay)
	}
	if section == "mat" && (planDay == 49 || (planDay >= 51 && planDay <= 55)) {
		if cut := strings.Index(src, "\n@@HOJA"); cut >= 0 {
			src = src[:cut]
		}
	}
	flow := &unitFlow{
		bands:        unitBands(),
		cols:         unitColumns(),
		pages:        [][]SheetUnit{nil},
		regions:      [][]HomeworkRegion{nil},
		kinds:        []string{"clase"},
		row:          unitContent,
		section:      section,
		day:          planDay,
		evidencePage: -1,
	}
	if strings.Contains(src, "@@MEDIO") {
		flow.colMax = 2
	}
	var open *SheetUnit
	var answers []SheetUnit
	closeQuestion := func() {
		if open == nil {
			return
		}
		region := HomeworkRegion{ID: open.ID, X: open.X, Y: open.Y, W: open.W, H: open.H, PromptH: open.H}
		acc := SheetUnit{X: open.X, Y: open.Y, W: open.W, H: open.H}
		for _, ans := range answers {
			box := unionBox(acc, ans)
			acc.X, acc.Y, acc.W, acc.H = box.X, box.Y, box.W, box.H
			region.X, region.Y, region.W, region.H = box.X, box.Y, box.W, box.H
		}
		sheet := open.Sheet - 1
		if sheet >= 0 && sheet < len(flow.regions) {
			flow.regions[sheet] = append(flow.regions[sheet], region)
		}
		open = nil
		answers = nil
	}
	items := parseUnitItems(src)
	spread := planDay >= 51 && planDay <= 55
	if strings.Contains(src, "@@MEDIO") {
		flow.armEven(itemsUntil(items, "half"), 2)
	} else if spread && (section == "ia" || section == "cie") {
		flow.colMax = 2
		flow.armEven(itemsUntil(items, "sheet"), 2)
	} else if spread && section == "bib" {
		flow.armEven(items, 4)
	} else if spread && section == "mat" {
		flow.colMax = 1
	} else if spread {
		flow.armEven(itemsUntil(items, "sheet"), 4)
	}
	consumed := map[int]bool{}
	pinned := false
	flowQuestion := func(item unitItem, extra int) {
		lines := wrapItem(item.text, item.english, flow.width(), false)
		rules := item.rules + extra
		promptRows := len(lines) + unitPromptPad
		if rules > 0 {
			flow.skip(promptRows + rules)
		}
		q := flow.place("question", textBodyLines(lines), promptRows, false)
		open = &q
		if rules > 0 {
			ans := flow.place("answer", ruleBody(rules, q.W), rules, false)
			answers = []SheetUnit{ans}
			closeQuestion()
		}
	}
	for i := 0; i < len(items); {
		if consumed[i] {
			i++
			continue
		}
		item := items[i]
		if item.group > 0 && (item.kind == "question" || item.kind == "answer") {
			start := i
			for start > 0 && items[start-1].group == item.group {
				start--
			}
			j := i + 1
			for j < len(items) && items[j].group == item.group {
				j++
			}
			if hidesSheetText(layout, planDay) && pinned {
				closeQuestion()
				i = j
				continue
			}
			if !groupPinned(consumed, start, j) {
				closeQuestion()
				flow.placeBand(items[i:j])
				i = j
				continue
			}
		}
		if item.kind == "question" && i+1 < len(items) && items[i+1].kind == "figure" {
			closeQuestion()
			if hidesSheetText(layout, planDay) && pinned {
				i++
				continue
			}
			flowQuestion(item, 0)
			i += 2
			continue
		}
		if hidesSheetText(layout, planDay) && pinned && (item.kind == "heading" || item.kind == "paragraph" || item.kind == "question" || item.kind == "answer") {
			closeQuestion()
			if item.kind == "question" {
				j := i + 1
				for j < len(items) && items[j].kind == "answer" {
					consumed[j] = true
					j++
				}
				i = j
				continue
			}
			i++
			continue
		}
		switch item.kind {
		case "half":
			closeQuestion()
			flow.colMin = 2
			flow.colMax = 4
			flow.col = 2
			flow.row = unitContent
			flow.armEven(items[i+1:], 2)
		case "sheet":
			closeQuestion()
			flow.sheet()
			if spread && section != "bib" && section != "ia" && section != "cie" {
				flow.evenEvery = 0
				flow.evenLeft = 0
				flow.evenUsed = 0
			}
			if planDay >= 51 && planDay <= 55 && section == "cie" {
				flow.colMin = 0
				flow.colMax = 2
				flow.col = 0
				flow.evidencePage = len(flow.pages) - 1
				flow.armEven(items[i+1:], 2)
			}
			if layout != nil && !pinned {
				var err error
				consumed, err = flow.applyLayout(items, layout)
				if err != nil {
					return nil, err
				}
				pinned = true
			}
		case "gap":
			closeQuestion()
			flow.gap()
		case "figure":
			closeQuestion()
		case "heading":
			closeQuestion()
			wide := layout == nil && item.text == "Actividades" && figureAhead(items[i+1:])
			inner := flow.width()
			if wide {
				inner = flow.spanWidth() - 2*unitInset
			}
			lines := wrapItem(item.text, item.english, inner, true)
			body := textBodyLines(lines)
			if wide {
				flow.placeWide("heading", body, len(lines))
			} else {
				flow.place("heading", body, len(lines), true)
			}
		case "paragraph":
			closeQuestion()
			width := flow.width()
			if item.italic {
				width *= 0.94
			}
			lines := wrapItem(item.text, item.english, width, false)
			if item.italic {
				for n := range lines {
					lines[n].italic = true
				}
			}
			if len(lines) == 0 {
				break
			}
			flow.place("paragraph", textBodyLines(lines), len(lines), false)
		case "question":
			closeQuestion()
			extra := 0
			j := i + 1
			for j < len(items) && items[j].kind == "answer" {
				consumed[j] = true
				extra++
				j++
			}
			flowQuestion(item, extra)
		case "answer":
			width := flow.cols[flow.col][1] - flow.cols[flow.col][0]
			ans := flow.place("answer", ruleBody(1, width), 1, false)
			if open != nil {
				answers = append(answers, ans)
			}
		}
		i++
	}
	closeQuestion()
	if section == "mat" && (planDay == 49 || (planDay >= 51 && planDay <= 55)) && !hidesSheetText(layout, planDay) {
		flow.attachMathPractice()
	}
	if flow.evidencePage >= 0 && flow.evidencePage < len(flow.pages) {
		flow.paintEvidence(flow.evidencePage)
	}
	if planDay >= 51 && planDay <= 55 {
		switch section {
		case "ia", "cie":
			flow.paintSideFigure(0)
		case "eng", "bib":
			flow.paintBottomFigure(0)
		}
	}
	if pinned && layout != nil {
		if err := flow.appendPreguntaPages(items, layout); err != nil {
			return nil, err
		}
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
