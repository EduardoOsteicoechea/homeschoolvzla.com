package pdf

import (
	"embed"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

//go:embed classsrc/d5[1-5]/*.disp.json
var week11Layouts embed.FS

// SheetLayout is the adult's placement for one activity sheet.
// The class text stays in the .txt. This file stores boxes only.
type SheetLayout struct {
	Grid  string       `json:"grid"`
	W     float64      `json:"w"`
	H     float64      `json:"h"`
	Rects []LayoutRect `json:"rects"`
}

// LayoutRect is one box on the day-49 grid, in page millimetres.
// A libre box is drawn in the content grid. It keeps a heading and one fill: texto, imagen, or json.
type LayoutRect struct {
	ID      string  `json:"id"`
	Type    string  `json:"type"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	W       float64 `json:"w"`
	H       float64 `json:"h"`
	PromptH float64 `json:"promptH"`
	Cols    []int   `json:"cols"`
	Heading string  `json:"heading,omitempty"`
	Fill    string  `json:"fill,omitempty"`
	Body    string  `json:"body,omitempty"`
}

// LayoutItem is a placeable object read from the class text. The label is not stored in the layout file.
type LayoutItem struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Label string `json:"label"`
	Lines int    `json:"lines"`
}

// LatticeSpec is the day-49 grid the editor snaps to.
type LatticeSpec struct {
	Grid       string       `json:"grid"`
	W          float64      `json:"w"`
	H          float64      `json:"h"`
	Quantum    float64      `json:"quantum"`
	Row        float64      `json:"row"`
	Gap        float64      `json:"gap"`
	ContentTop float64      `json:"contentTop"`
	Columns    [][2]float64 `json:"columns"`
	BandTops   []float64    `json:"bandTops"`
}

// SheetLayoutView is what the preparation screen loads.
type SheetLayoutView struct {
	Lattice LatticeSpec      `json:"lattice"`
	Items   []LayoutItem     `json:"items"`
	Layout  *SheetLayout     `json:"layout"`
	SVG     string           `json:"svg"`
	Regions []HomeworkRegion `json:"regions"`
}

// ClassSource is the class text for a day and subject, when that sheet exists.
func ClassSource(day int, section string) (string, bool) {
	text := strings.TrimSpace(homeworkSources(day)[section])
	return text, text != ""
}

// SectionFile is the class filename stem for a subject id.
func SectionFile(id string) string {
	return sectionSourceName(id)
}

func sectionSourceName(id string) string {
	switch id {
	case "bib":
		return "biblia"
	case "len":
		return "lenguaje"
	case "ide":
		return "identidad"
	case "cie":
		return "ciencias"
	case "mat":
		return "matematica"
	case "eng":
		return "ingles"
	case "ia":
		return "ia"
	default:
		return ""
	}
}

func snappedColumns() [][2]float64 {
	raw := unitColumns()
	out := make([][2]float64, len(raw))
	for i, pair := range raw {
		out[i] = [2]float64{snapMm(pair[0]), snapMm(pair[1])}
	}
	return out
}

// Day49Lattice returns the grid the editor and the validator share.
func Day49Lattice() LatticeSpec {
	bands := unitBands()
	tops := make([]float64, len(bands))
	for i, band := range bands {
		tops[i] = snapMm(band.top)
	}
	content := 0.0
	if len(bands) > unitContent {
		content = snapMm(bands[unitContent].top)
	}
	return LatticeSpec{
		Grid:       "day49",
		W:          unitPageW,
		H:          unitPageH,
		Quantum:    unitQuantum,
		Row:        unitRow,
		Gap:        unitRowGap,
		ContentTop: content,
		Columns:    snappedColumns(),
		BandTops:   tops,
	}
}

func rowsFromHeight(h float64) int {
	n := int(math.Round((h + 1) / (unitRow + unitRowGap)))
	if n < 1 {
		return 1
	}
	return n
}

func bandIndex(y float64) int {
	return int(math.Round((y - unitMargin) / (unitRow + unitRowGap)))
}

func near(a, b float64) bool {
	return math.Abs(a-b) <= unitQuantum/2+0.001
}

func coveredColumns(x, w float64) ([]int, bool) {
	cols := snappedColumns()
	left := snapMm(x)
	right := snapMm(x + w)
	var got []int
	for i, pair := range cols {
		if pair[0] >= left-0.02 && pair[1] <= right+0.02 {
			got = append(got, i+1)
		}
	}
	if len(got) == 0 {
		return nil, false
	}
	for i := 1; i < len(got); i++ {
		if got[i] != got[i-1]+1 {
			return nil, false
		}
	}
	if !near(left, cols[got[0]-1][0]) || !near(right, cols[got[len(got)-1]-1][1]) {
		return nil, false
	}
	return got, true
}

func sameCols(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func validateLibre(rect LayoutRect) string {
	if rect.Fill != "texto" && rect.Fill != "imagen" && rect.Fill != "json" {
		return "La caja no cae en la retícula."
	}
	if utf8.RuneCountInString(rect.Heading) > 120 || utf8.RuneCountInString(rect.Body) > 8000 {
		return "La caja no cae en la retícula."
	}
	if rect.Fill == "json" && strings.TrimSpace(rect.Body) != "" && !json.Valid([]byte(rect.Body)) {
		return "Ese JSON no se lee."
	}
	if rect.PromptH != 0 || !moduleBox(rect.X, rect.Y, rect.W, rect.H) {
		return "La caja no cae en la retícula."
	}
	if !sameCols(rect.Cols, overlappingColumns(rect.X, rect.W)) {
		return "La caja no cae en la retícula."
	}
	return ""
}

func moduleBox(x, y, w, h float64) bool {
	bands := unitBands()
	if unitContent >= len(bands) {
		return false
	}
	step := unitRow + unitRowGap
	if !onLattice(x, unitMargin, step) || !onLattice(y, bands[unitContent].top, step) {
		return false
	}
	n := rowsFromHeight(w)
	m := rowsFromHeight(h)
	if n < 1 || m < 1 || !near(w, blockHeight(n)) || !near(h, blockHeight(m)) {
		return false
	}
	if x+w > unitPageW-unitMargin+0.05 || y+h > unitPageH-unitMargin+0.05 {
		return false
	}
	return true
}

func onLattice(v, origin, step float64) bool {
	k := math.Round((v - origin) / step)
	return k >= 0 && near(v, origin+k*step)
}

func overlappingColumns(x, w float64) []int {
	cols := snappedColumns()
	right := x + w
	var got []int
	for i, pair := range cols {
		if x < pair[1]-0.02 && pair[0] < right-0.02 {
			got = append(got, i+1)
		}
	}
	return got
}

func libreBody(rect LayoutRect) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<rect x="0.15" y="0.15" width="%.2f" height="%.2f" fill="#ffffff" stroke="#bbbbbb" stroke-width="0.2"/>`, rect.W-0.3, rect.H-0.3)
	inner := rect.W - 2*unitInset
	if inner < 4 {
		inner = 4
	}
	var lines []string
	if heading := strings.TrimSpace(rect.Heading); heading != "" {
		lines = append(lines, wrapText(heading, inner, true)...)
	}
	body := strings.TrimSpace(rect.Body)
	if rect.Fill == "imagen" && body != "" {
		body = "Imagen " + body
	}
	if body != "" {
		lines = append(lines, wrapText(body, inner, false)...)
	}
	fit := rowsFromHeight(rect.H)
	if len(lines) > fit {
		lines = lines[:fit]
	}
	b.WriteString(textBodyLines(styledLines(lines)))
	return b.String()
}

func styledLines(lines []string) []unitLine {
	out := make([]unitLine, len(lines))
	for i, line := range lines {
		out[i] = unitLine{text: line, bold: i == 0}
	}
	return out
}

func rectsOverlap(a, b LayoutRect) bool {
	return a.X < b.X+b.W-0.02 && b.X < a.X+a.W-0.02 && a.Y < b.Y+b.H-0.02 && b.Y < a.Y+a.H-0.02
}

// ValidateSheetLayout reports a sentence when a box leaves the grid or covers another answer.
func ValidateSheetLayout(layout SheetLayout) string {
	if layout.Grid != "day49" || !near(layout.W, unitPageW) || !near(layout.H, unitPageH) {
		return "La caja no cae en la retícula."
	}
	bands := unitBands()
	seen := map[string]bool{}
	for i, rect := range layout.Rects {
		if rect.ID == "" || seen[rect.ID] {
			return "La caja no cae en la retícula."
		}
		seen[rect.ID] = true
		if rect.Type == "libre" {
			if sentence := validateLibre(rect); sentence != "" {
				return sentence
			}
			for j := 0; j < i; j++ {
				if rectsOverlap(rect, layout.Rects[j]) {
					return "Ese rectángulo tapa otra respuesta."
				}
			}
			continue
		}
		if rect.Type != "pregunta" && rect.Type != "imagen" && rect.Type != "escribe" {
			return "La caja no cae en la retícula."
		}
		cols, ok := coveredColumns(rect.X, rect.W)
		if !ok || !sameCols(cols, rect.Cols) {
			return "La caja no cae en la retícula."
		}
		bi := bandIndex(rect.Y)
		if bi < unitContent || bi >= len(bands) || !near(rect.Y, bands[bi].top) {
			return "La caja no cae en la retícula."
		}
		n := rowsFromHeight(rect.H)
		if !near(rect.H, blockHeight(n)) || bi+n > len(bands) {
			return "La caja no cae en la retícula."
		}
		if rect.Type == "imagen" {
			if rect.PromptH != 0 {
				return "La caja no cae en la retícula."
			}
		} else {
			k := rowsFromHeight(rect.PromptH)
			if k < 1 || k >= n || !near(rect.PromptH, blockHeight(k)) {
				return "La caja no cae en la retícula."
			}
		}
		for j := 0; j < i; j++ {
			if rectsOverlap(rect, layout.Rects[j]) {
				return "Ese rectángulo tapa otra respuesta."
			}
		}
	}
	return ""
}

func layoutDiskPath(day int, section string) (string, bool) {
	name := sectionSourceName(section)
	if name == "" || day < 1 {
		return "", false
	}
	rel := fmt.Sprintf("classsrc/d%d/%s.disp.json", day, name)
	for _, root := range []string{filepath.Join("pkg", "pdf"), filepath.Join("backend", "pkg", "pdf")} {
		dir := filepath.Join(root, "classsrc", fmt.Sprintf("d%d", day))
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}
		return filepath.Join(root, rel), true
	}
	return "", false
}

// LoadSheetLayout reads the disposition next to the class text, then the embedded copy.
func LoadSheetLayout(day int, section string) (SheetLayout, bool) {
	if path, ok := layoutDiskPath(day, section); ok {
		if raw, err := os.ReadFile(path); err == nil {
			var layout SheetLayout
			if json.Unmarshal(raw, &layout) == nil && layout.Grid == "day49" {
				return layout, true
			}
		}
	}
	name := sectionSourceName(section)
	if name == "" {
		return SheetLayout{}, false
	}
	raw, err := week11Layouts.ReadFile(fmt.Sprintf("classsrc/d%d/%s.disp.json", day, name))
	if err != nil {
		return SheetLayout{}, false
	}
	var layout SheetLayout
	if json.Unmarshal(raw, &layout) != nil || layout.Grid != "day49" {
		return SheetLayout{}, false
	}
	return layout, true
}

// WriteSheetLayout stores the disposition beside the class text when that folder is on disk.
func WriteSheetLayout(day int, section string, layout SheetLayout) error {
	path, ok := layoutDiskPath(day, section)
	if !ok {
		return os.ErrNotExist
	}
	raw, err := json.MarshalIndent(layout, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(path, raw, 0o644)
}

func clipLabel(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= 90 {
		return s
	}
	runes := []rune(s)
	return string(runes[:90])
}

func columnInner() float64 {
	cols := snappedColumns()
	if len(cols) == 0 {
		return 40
	}
	return cols[0][1] - cols[0][0] - 2*unitInset
}

func layoutItems(src string) []LayoutItem {
	items := parseUnitItems(src)
	width := columnInner()
	var out []LayoutItem
	q, fig, esc := 0, 0, 0
	for _, item := range items {
		switch item.kind {
		case "figure":
			fig++
			out = append(out, LayoutItem{ID: fmt.Sprintf("imagen-%d", fig), Type: "imagen", Label: "Imagen", Lines: 12})
		case "question":
			q++
			lines := wrapItem(item.text, item.english, width, false)
			out = append(out, LayoutItem{
				ID:    fmt.Sprintf("pregunta-%d", q),
				Type:  "pregunta",
				Label: clipLabel(item.text),
				Lines: len(lines),
			})
		case "heading":
			if item.text != "Escribe" {
				continue
			}
			esc++
			out = append(out, LayoutItem{ID: fmt.Sprintf("escribe-%d", esc), Type: "escribe", Label: "Escribe", Lines: 2})
		}
	}
	return out
}

// SheetLayoutDocument renders the activity sheet, using override when the editor is previewing.
func SheetLayoutDocument(day int, section, src string, override *SheetLayout) (SheetLayoutView, error) {
	view := SheetLayoutView{Lattice: Day49Lattice(), Items: layoutItems(src), Regions: []HomeworkRegion{}}
	var layout *SheetLayout
	if override != nil {
		layout = override
	} else if saved, ok := LoadSheetLayout(day, section); ok {
		layout = &saved
	}
	if layout != nil {
		copy := *layout
		view.Layout = &copy
	}
	pages, err := renderSheetUnits(day, section, src, layout)
	if err != nil {
		return view, err
	}
	for _, page := range pages {
		if page.Kind != HomeworkKindActivity {
			continue
		}
		view.SVG = page.SVG
		if page.Regions != nil {
			view.Regions = page.Regions
		}
		return view, nil
	}
	if len(pages) > 0 {
		view.SVG = pages[0].SVG
		if pages[0].Regions != nil {
			view.Regions = pages[0].Regions
		}
	}
	return view, nil
}

func ordinalID(id, prefix string) int {
	rest, ok := strings.CutPrefix(id, prefix+"-")
	if !ok {
		return 0
	}
	n, err := strconv.Atoi(rest)
	if err != nil || n < 1 {
		return 0
	}
	return n
}

type escribeSpan struct {
	head    int
	body    []int
	answers []int
}

func questionIndexes(items []unitItem) []int {
	var out []int
	for i, item := range items {
		if item.kind == "question" {
			out = append(out, i)
		}
	}
	return out
}

func figureIndexes(items []unitItem) []int {
	var out []int
	for i, item := range items {
		if item.kind == "figure" {
			out = append(out, i)
		}
	}
	return out
}

func findEscribe(items []unitItem) []escribeSpan {
	var spans []escribeSpan
	for i, item := range items {
		if item.kind != "heading" || item.text != "Escribe" {
			continue
		}
		span := escribeSpan{head: i}
		for j := i + 1; j < len(items); j++ {
			kind := items[j].kind
			if kind == "heading" || kind == "sheet" {
				break
			}
			if kind == "answer" {
				span.answers = append(span.answers, j)
				continue
			}
			if kind == "paragraph" || kind == "question" {
				span.body = append(span.body, j)
			}
		}
		spans = append(spans, span)
	}
	return spans
}

func consumeAnswers(items []unitItem, index int, consumed map[int]bool) {
	consumed[index] = true
	for j := index + 1; j < len(items); j++ {
		if items[j].kind != "answer" {
			return
		}
		consumed[j] = true
	}
}

func (f *unitFlow) placeFixed(id, kind, body string, x, y, w, h float64) {
	f.pages[len(f.pages)-1] = append(f.pages[len(f.pages)-1], SheetUnit{
		ID:    id,
		Kind:  kind,
		Sheet: len(f.pages),
		X:     snapMm(x),
		Y:     snapMm(y),
		W:     snapMm(w),
		H:     snapMm(h),
		Rev:   1,
		SVG:   unitSVG(w, h, body),
	})
}

func (f *unitFlow) blockRect(rect LayoutRect) {
	if f.blocked == nil {
		f.blocked = make([][]bool, len(f.cols))
		for i := range f.blocked {
			f.blocked[i] = make([]bool, len(f.bands))
		}
	}
	row := bandIndex(rect.Y)
	n := rowsFromHeight(rect.H)
	for _, col := range rect.Cols {
		c := col - 1
		if c < 0 || c >= len(f.blocked) {
			continue
		}
		for i := 0; i < n; i++ {
			r := row + i
			if r >= 0 && r < len(f.blocked[c]) {
				f.blocked[c][r] = true
			}
		}
	}
}

func (f *unitFlow) pinBox(rect LayoutRect, text, english string, bold bool) LayoutRect {
	lines := wrapItem(text, english, rect.W-2*unitInset, bold)
	need := blockHeight(len(lines) + unitPromptPad)
	if rect.PromptH+0.01 < need {
		rect.H = snapMm(rect.H + (need - rect.PromptH))
		rect.PromptH = need
	}
	f.placeFixed(rect.ID, "question", textBodyLines(lines), rect.X, rect.Y, rect.W, rect.PromptH)
	rules := rowsFromHeight(rect.H) - rowsFromHeight(rect.PromptH)
	if rules < 1 {
		rules = 1
	}
	ansY := rect.Y + rect.PromptH + unitRowGap
	f.placeFixed(rect.ID+"-raya", "answer", ruleBody(rules, rect.W), rect.X, ansY, rect.W, blockHeight(rules))
	sheet := len(f.regions) - 1
	if sheet >= 0 {
		f.regions[sheet] = append(f.regions[sheet], HomeworkRegion{
			ID:      rect.ID,
			X:       snapMm(rect.X),
			Y:       snapMm(rect.Y),
			W:       snapMm(rect.W),
			H:       snapMm(rect.H),
			PromptH: snapMm(rect.PromptH),
		})
	}
	return rect
}

func (f *unitFlow) pinFigure(rect LayoutRect) error {
	body, err := f.figureBody(rect.W, rect.H)
	if err != nil {
		return err
	}
	f.placeFixed(rect.ID, "figure", body, rect.X, rect.Y, rect.W, rect.H)
	return nil
}

func joinEscribe(items []unitItem, span escribeSpan) (string, string) {
	text := items[span.head].text
	english := items[span.head].english
	for _, i := range span.body {
		if items[i].text != "" {
			if text != "" {
				text += " "
			}
			text += items[i].text
		}
		if items[i].english != "" {
			if english != "" {
				english += " "
			}
			english += items[i].english
		}
	}
	return text, english
}

func (f *unitFlow) applyLayout(items []unitItem, layout *SheetLayout) (map[int]bool, error) {
	consumed := map[int]bool{}
	if layout == nil {
		return consumed, nil
	}
	questions := questionIndexes(items)
	figures := figureIndexes(items)
	writes := findEscribe(items)
	for _, rect := range layout.Rects {
		switch rect.Type {
		case "imagen":
			n := ordinalID(rect.ID, "imagen")
			if n < 1 || n > len(figures) {
				continue
			}
			if err := f.pinFigure(rect); err != nil {
				return nil, err
			}
			consumed[figures[n-1]] = true
		case "pregunta":
			n := ordinalID(rect.ID, "pregunta")
			if n < 1 || n > len(questions) {
				continue
			}
			item := items[questions[n-1]]
			rect = f.pinBox(rect, item.text, item.english, false)
			consumeAnswers(items, questions[n-1], consumed)
		case "escribe":
			n := ordinalID(rect.ID, "escribe")
			if n < 1 || n > len(writes) {
				continue
			}
			span := writes[n-1]
			text, english := joinEscribe(items, span)
			rect = f.pinBox(rect, text, english, true)
			consumed[span.head] = true
			for _, i := range span.body {
				consumed[i] = true
			}
			for _, i := range span.answers {
				consumed[i] = true
			}
		case "libre":
			f.placeFixed(rect.ID, "note", libreBody(rect), rect.X, rect.Y, rect.W, rect.H)
		}
		f.blockRect(rect)
	}
	return consumed, nil
}

func groupPinned(consumed map[int]bool, i, j int) bool {
	for k := i; k < j; k++ {
		if consumed[k] {
			return true
		}
	}
	return false
}
