package pdf

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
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
	dictateLineH  = 7.0
	dictateGutter = 5.0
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

type textRun struct {
	text string
	bold bool
}

type unitLine struct {
	text   string
	bold   bool
	italic bool
	gray   bool
	indent float64
	runs   []textRun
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

// UnitTextRows is how many lattice rows the question text needs at this width.
func UnitTextRows(text string, width float64) int {
	inner := width - 2*unitInset
	if inner < 4 {
		inner = 4
	}
	n := len(wrapText(strings.TrimSpace(text), inner, false))
	if n < 1 {
		return 1
	}
	return n
}

const linesTypeMm = 4.0

// UnitTextRowsFull counts the rows of the question text at the full item width.
// The Líneas sheet paints that text without the inset of the older printed sheet.
func UnitTextRowsFull(text string, width float64) int {
	return UnitTextRowsLines(text, width, false)
}

// UnitTextRowsLines counts the 6 mm rows of Líneas text set at 4 mm in Raleway.
func UnitTextRowsLines(text string, width float64, bold bool) int {
	n := len(WrapLinesText(text, width, bold))
	if n < 1 {
		return 1
	}
	return n
}

// WrapLinesText wraps Líneas text at the 4 mm Raleway size of that sheet.
func WrapLinesText(text string, width float64, bold bool) []string {
	if width < 4 {
		width = 4
	}
	words := strings.Fields(strings.TrimSpace(text))
	if len(words) == 0 {
		return nil
	}
	var lines []string
	cur := words[0]
	for _, word := range words[1:] {
		trial := cur + " " + word
		if linesTextWidth(trial, bold) <= width {
			cur = trial
			continue
		}
		lines = append(lines, cur)
		cur = word
	}
	return append(lines, cur)
}

func linesTextWidth(s string, bold bool) float64 {
	w := 0.0
	for _, r := range s {
		w += linesRuneWidth(r, bold)
	}
	return w
}

func linesRuneWidth(r rune, bold bool) float64 {
	face := ralewayRegular
	if bold {
		face = ralewayBold
	}
	if b, ok := runeWinAnsi(r); ok {
		if w := face.widths[b]; w > 0 {
			return linesTypeMm * float64(w) / 1000
		}
	}
	return linesTypeMm * 0.62
}

func runeWinAnsi(r rune) (byte, bool) {
	if r >= 0 && r <= 0xFF {
		return byte(r), true
	}
	switch r {
	case '\u20AC':
		return 0x80, true
	case '\u2026':
		return 0x85, true
	case '\u2018':
		return 0x91, true
	case '\u2019':
		return 0x92, true
	case '\u201C':
		return 0x93, true
	case '\u201D':
		return 0x94, true
	case '\u2013':
		return 0x96, true
	case '\u2014':
		return 0x97, true
	default:
		return 0, false
	}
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
	inActivity := false
	for i := 0; i < len(lines); i++ {
		raw := strings.TrimSpace(lines[i])
		if raw == "@@COL" || strings.HasPrefix(raw, "@@TITULO ") || strings.HasPrefix(raw, "@@SUB ") {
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
		if raw == "@@MAPA" {
			inGroup = false
			items = append(items, unitItem{kind: "map"})
			continue
		}
		if raw == "@@MEDIO" {
			inGroup = false
			items = append(items, unitItem{kind: "half"})
			continue
		}
		if raw == "@@HOJA" {
			inGroup = false
			inActivity = true
			items = append(items, unitItem{kind: "sheet"})
			continue
		}
		if raw == "@@DICTADO" {
			var block strings.Builder
			for i+1 < len(lines) && !dictationStops(strings.TrimSpace(lines[i+1])) {
				i++
				if block.Len() > 0 {
					block.WriteByte('\n')
				}
				block.WriteString(strings.TrimSpace(lines[i]))
			}
			inGroup = false
			items = append(items, unitItem{kind: "dictate", text: block.String()})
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
		if inActivity {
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
		}
		if isListLine(raw) {
			if len(items) > 0 && items[len(items)-1].kind == "paragraph" && paragraphIsList(items[len(items)-1].text) {
				items[len(items)-1].text += "\n" + raw
				continue
			}
			items = append(items, unitItem{kind: "paragraph", text: raw, italic: nextItalic})
			nextItalic = false
			continue
		}
		if len(items) > 0 && items[len(items)-1].kind == "paragraph" && !paragraphIsList(items[len(items)-1].text) {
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
	if paragraphIsList(text) {
		var lines []unitLine
		for _, raw := range strings.Split(text, "\n") {
			lines = append(lines, wrapListLine(strings.TrimSpace(raw), width, bold)...)
		}
		return lines
	}
	lines := wrapRich(text, width, bold)
	if len(lines) == 0 && text != "" {
		plain := stripBoldMarks(text)
		lines = []unitLine{{text: plain, bold: bold, runs: []textRun{{text: plain, bold: bold}}}}
	}
	return lines
}

func isListLine(raw string) bool {
	if strings.HasPrefix(raw, "* ") || strings.HasPrefix(raw, "- ") {
		return true
	}
	_, ok := activityNumber(raw)
	return ok
}

func paragraphIsList(text string) bool {
	first := text
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		first = text[:i]
	}
	return isListLine(strings.TrimSpace(first))
}

func listPrefix(raw string) (string, string) {
	if strings.HasPrefix(raw, "* ") || strings.HasPrefix(raw, "- ") {
		return "• ", strings.TrimSpace(raw[2:])
	}
	if n, ok := activityNumber(raw); ok {
		rest := strings.TrimSpace(raw[len(n)+1:])
		return n + ". ", rest
	}
	return "", raw
}

func stripBoldMarks(s string) string {
	return strings.ReplaceAll(s, "**", "")
}

type richWord struct {
	text string
	bold bool
	glue bool
}

func splitRichWords(s string, forceBold bool) []richWord {
	var words []richWord
	bold := forceBold
	var cur strings.Builder
	curBold := bold
	glue := false
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		words = append(words, richWord{text: cur.String(), bold: curBold, glue: glue})
		cur.Reset()
		glue = true
	}
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		if i+1 < len(runes) && runes[i] == '*' && runes[i+1] == '*' {
			flush()
			if !forceBold {
				bold = !bold
			}
			curBold = bold
			i++
			continue
		}
		if runes[i] == ' ' || runes[i] == '\t' {
			flush()
			curBold = bold
			glue = false
			continue
		}
		if cur.Len() == 0 {
			curBold = bold
		}
		cur.WriteRune(runes[i])
	}
	flush()
	return words
}

func richWordWidth(word richWord) float64 {
	return textWidth(word.text, word.bold)
}

func wrapRich(s string, width float64, forceBold bool) []unitLine {
	words := splitRichWords(s, forceBold)
	if len(words) == 0 {
		return nil
	}
	var lines []unitLine
	var cur []richWord
	curW := 0.0
	flush := func() {
		if len(cur) == 0 {
			return
		}
		lines = append(lines, lineFromWords(cur, forceBold))
		cur = nil
		curW = 0
	}
	for _, word := range words {
		add := richWordWidth(word)
		if len(cur) > 0 && !word.glue {
			add += textWidth(" ", forceBold || word.bold)
		}
		if len(cur) > 0 && curW+add > width {
			flush()
			word.glue = false
			add = richWordWidth(word)
		}
		cur = append(cur, word)
		curW += add
	}
	flush()
	return lines
}

func lineFromWords(words []richWord, forceBold bool) unitLine {
	var runs []textRun
	var plain strings.Builder
	for i, word := range words {
		piece := word.text
		if i > 0 && !word.glue {
			piece = " " + piece
		}
		plain.WriteString(piece)
		if n := len(runs); n > 0 && runs[n-1].bold == word.bold {
			runs[n-1].text += piece
			continue
		}
		runs = append(runs, textRun{text: piece, bold: word.bold || forceBold})
	}
	return unitLine{text: plain.String(), bold: forceBold, runs: runs}
}

func wrapListLine(raw string, width float64, bold bool) []unitLine {
	prefix, body := listPrefix(raw)
	prefixW := textWidth(prefix, bold)
	inner := width - prefixW
	if inner < unitRow {
		inner = width
		prefixW = 0
		prefix = ""
	}
	wrapped := wrapRich(body, inner, bold)
	if len(wrapped) == 0 {
		plain := prefix + stripBoldMarks(body)
		return []unitLine{{text: plain, bold: bold, runs: []textRun{{text: plain, bold: bold}}}}
	}
	for i := range wrapped {
		if i == 0 && prefix != "" {
			wrapped[i].runs = append([]textRun{{text: prefix, bold: bold}}, wrapped[i].runs...)
			wrapped[i].text = prefix + wrapped[i].text
			continue
		}
		wrapped[i].indent = prefixW
	}
	return wrapped
}

type unitFlow struct {
	bands     []unitBand
	cols      [4][2]float64
	pages     [][]SheetUnit
	regions   [][]HomeworkRegion
	kinds     []string
	blocked   [][]bool
	col       int
	row       int
	colMin    int
	colMax    int
	evenEvery int
	evenLeft  int
	evenUsed  int
	section   string
	day       int
	seq       int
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
		x := snapMm(unitInset + line.indent)
		if len(line.runs) > 0 {
			fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" font-size="%.2f" font-weight="400"%s%s font-family="Helvetica, Arial, sans-serif">`,
				x, y, unitRow, style, fill)
			for _, run := range line.runs {
				if run.bold {
					fmt.Fprintf(&b, `<tspan font-weight="700">%s</tspan>`, xmlText(run.text))
					continue
				}
				b.WriteString(xmlText(run.text))
			}
			b.WriteString(`</text>`)
			continue
		}
		fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" font-size="%.2f" font-weight="%s"%s%s font-family="Helvetica, Arial, sans-serif">%s</text>`,
			x, y, unitRow, weight, style, fill, xmlText(line.text))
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

func dictationSection(section string) bool {
	switch section {
	case "len", "ide", "cie", "mat":
		return true
	default:
		return false
	}
}

func dictationStops(raw string) bool {
	if strings.HasPrefix(raw, "@@") || strings.HasPrefix(raw, "## ") || strings.HasPrefix(raw, "Lo que aprendes hoy:") {
		return true
	}
	_, ok := activityNumber(raw)
	return ok
}

func dictationSentences(block string) []string {
	block = strings.ReplaceAll(block, "\r\n", "\n")
	var out []string
	for _, para := range strings.Split(block, "\n\n") {
		para = strings.Join(strings.Fields(strings.ReplaceAll(para, "\n", " ")), " ")
		if para == "" {
			continue
		}
		out = append(out, splitDictationSentences(para)...)
	}
	return out
}

func splitDictationSentences(para string) []string {
	var out []string
	var b strings.Builder
	runes := []rune(para)
	for i, r := range runes {
		b.WriteRune(r)
		if r != '.' && r != '?' && r != '!' {
			continue
		}
		if r == '.' && i > 0 && i+1 < len(runes) && isDigitRune(runes[i-1]) && isDigitRune(runes[i+1]) {
			continue
		}
		if i+1 < len(runes) && runes[i+1] != ' ' {
			continue
		}
		if s := strings.TrimSpace(b.String()); s != "" {
			out = append(out, s)
		}
		b.Reset()
	}
	if tail := strings.TrimSpace(b.String()); tail != "" {
		out = append(out, tail)
	}
	return out
}

func isDigitRune(r rune) bool {
	return r >= '0' && r <= '9'
}

func dictateHalves() [2][2]float64 {
	half := unitPageW / 2
	return [2][2]float64{
		{dictateGutter, half - dictateGutter},
		{half + dictateGutter, unitPageW - dictateGutter},
	}
}

func dictateLineRule(width float64, n int) string {
	y := snapMm(dictateLineH - 0.35)
	numW := 6.0
	return fmt.Sprintf(`<text x="%.2f" y="%.2f" font-size="3" font-family="Helvetica, Arial, sans-serif">%d</text><line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#000" stroke-width="0.30"/>`,
		unitInset, snapMm(dictateLineH*0.62), n, snapMm(numW), y, snapMm(width-unitInset), y)
}

func dictateBodies(src string) []string {
	var out []string
	for _, item := range parseUnitItems(src) {
		if item.kind == "dictate" && strings.TrimSpace(item.text) != "" {
			out = append(out, item.text)
		}
	}
	return out
}

func activityDictationBlocks(src string) []string {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	idx := strings.Index(src, "@@HOJA")
	if idx < 0 {
		return nil
	}
	return dictateBodies(src[idx:])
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

func (f *unitFlow) stampText(text string) {
	for p := len(f.pages) - 1; p >= 0; p-- {
		if len(f.pages[p]) == 0 {
			continue
		}
		f.pages[p][len(f.pages[p])-1].Text = text
		return
	}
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

// placeDictation draws one 7 mm rule per sentence.
// Each column is half the page, with 5 mm clear on both sides of that half.
// The first column is one dictation. The continuation, in the next column, is another.
// The sentence text is not written into the SVG.
func (f *unitFlow) placeDictation(text string, seq *int) {
	sentences := dictationSentences(text)
	if len(sentences) == 0 || seq == nil {
		return
	}
	*seq++
	dictID := *seq
	if f.col != 0 || f.row != unitContent || len(f.pages[len(f.pages)-1]) > 0 {
		f.newLatticePage()
	}
	cols := dictateHalves()
	top := f.bands[unitContent].top
	bottom := unitPageH - unitMargin
	per := int((bottom - top + 0.001) / dictateLineH)
	if per < 1 {
		per = 1
	}
	leftCount := per
	if len(sentences) <= per*len(cols) && len(sentences) > 1 {
		leftCount = (len(sentences) + 1) / 2
	}
	colH := snapMm(bottom - top)
	col := 0
	y := top
	placed := 0
	var lines []DictationLine
	var first *SheetUnit
	sheet := len(f.pages) - 1
	flush := func() {
		if first == nil || len(lines) == 0 || sheet < 0 || sheet >= len(f.regions) || col >= len(cols) {
			lines = nil
			first = nil
			return
		}
		left := cols[col][0]
		width := snapMm(cols[col][1] - left)
		f.regions[sheet] = append(f.regions[sheet], HomeworkRegion{
			ID:      first.ID,
			X:       snapMm(left),
			Y:       snapMm(top),
			W:       width,
			H:       colH,
			Dictate: true,
			Dict:    dictID,
			Count:   len(lines),
			Lines:   append([]DictationLine(nil), lines...),
		})
		lines = nil
		first = nil
	}
	nextColumn := func() {
		flush()
		col++
		y = top
		placed = 0
		if col >= len(cols) {
			f.newLatticePage()
			sheet = len(f.pages) - 1
			col = 0
		}
	}
	for i := range sentences {
		if placed >= per || (col == 0 && placed >= leftCount) {
			nextColumn()
		}
		left := cols[col][0]
		width := snapMm(cols[col][1] - left)
		f.placeFixed(f.nextID("answer"), "answer", dictateLineRule(width, i+1), left, y, width, dictateLineH)
		page := f.pages[len(f.pages)-1]
		unit := page[len(page)-1]
		if first == nil {
			copy := unit
			first = &copy
			sheet = unit.Sheet - 1
		}
		lines = append(lines, DictationLine{I: i, X: unit.X, Y: unit.Y, W: unit.W, H: unit.H})
		y = snapMm(y + dictateLineH)
		placed++
	}
	flush()
	f.parkWide()
}

// parkWide leaves the cursor past the last column so the next block
// opens a new page instead of climbing beside the full-width lines.
func (f *unitFlow) parkWide() {
	limit := len(f.cols)
	if f.colMax > 0 && f.colMax < limit {
		limit = f.colMax
	}
	f.col = limit
	f.row = len(f.bands)
}

// One render serves every sentence of the same class. Repeating it for each
// voice redraws the whole sheet and leaves the API stuck.
var dictationPageMu sync.Mutex
var dictationPageReady = map[string]dictationPageHit{}
var dictationPageBusy = map[string]*dictationPageCall{}

type dictationPageHit struct {
	pages []HomeworkPage
	ok    bool
	at    time.Time
}

type dictationPageCall struct {
	done  chan struct{}
	pages []HomeworkPage
	ok    bool
}

func dictationPages(planDay int, section string) (pages []HomeworkPage, ok bool) {
	key := strconv.Itoa(planDay) + "|" + section
	dictationPageMu.Lock()
	if hit, found := dictationPageReady[key]; found && time.Since(hit.at) < 2*time.Minute {
		dictationPageMu.Unlock()
		return hit.pages, hit.ok
	}
	if call, found := dictationPageBusy[key]; found {
		dictationPageMu.Unlock()
		<-call.done
		return call.pages, call.ok
	}
	call := &dictationPageCall{done: make(chan struct{})}
	dictationPageBusy[key] = call
	dictationPageMu.Unlock()
	defer func() {
		if rec := recover(); rec != nil {
			dictationPageMu.Lock()
			delete(dictationPageBusy, key)
			dictationPageMu.Unlock()
			close(call.done)
			panic(rec)
		}
	}()
	pages, ok = HomeworkSectionPages(planDay, section)
	dictationPageMu.Lock()
	call.pages, call.ok = pages, ok
	dictationPageReady[key] = dictationPageHit{pages: pages, ok: ok, at: time.Now()}
	delete(dictationPageBusy, key)
	dictationPageMu.Unlock()
	close(call.done)
	return pages, ok
}

// DictationExpected reads one sentence, or the whole dictation, for a region.
// The words are not part of the sheet JSON.
func DictationExpected(planDay int, section, regionID string, index int, whole bool) (string, bool) {
	if !dictationSection(section) || regionID == "" {
		return "", false
	}
	pages, ok := dictationPages(planDay, section)
	if !ok {
		return "", false
	}
	var hit HomeworkRegion
	found := false
	for i := range pages {
		for _, region := range pages[i].Regions {
			if region.ID == regionID && region.Dictate {
				hit = region
				found = true
			}
		}
	}
	if !found || hit.Dict < 1 {
		return "", false
	}
	text, ok := ReviewSheetText(planDay, section)
	if !ok {
		return "", false
	}
	blocks := activityDictationBlocks(text)
	if hit.Dict > len(blocks) {
		return "", false
	}
	block := blocks[hit.Dict-1]
	if whole {
		body := strings.TrimSpace(block)
		return body, body != ""
	}
	sentences := dictationSentences(block)
	if index < 0 || index >= len(sentences) {
		return "", false
	}
	return sentences[index], true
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

// egyptMapHref is the 1997 CIA shaded-relief map of Egypt.
// It is a work of the United States Government and is in the public domain.
const egyptMapHref = "/mapas/egipto.jpg"

func (f *unitFlow) figureBody(width, height float64) (string, error) {
	if f.section == "ide" && f.day == 53 {
		return fmt.Sprintf(
			`<image href="%s" x="0" y="0" width="%.2f" height="%.2f" preserveAspectRatio="xMidYMid meet"/>`,
			egyptMapHref, snapMm(width), snapMm(height),
		), nil
	}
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
		f.blocked = nil
	} else {
		f.kinds[len(f.kinds)-1] = "actividad"
		f.blocked = nil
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

func (f *unitFlow) placeClassMap() {
	span := 2
	if f.col+span > len(f.cols) {
		span = len(f.cols) - f.col
	}
	if span < 1 {
		span = 1
	}
	width := snapMm(f.cols[f.col+span-1][1] - f.cols[f.col][0])
	height := snapMm(width * 1197 / 1000)
	if height > 108 {
		height = 108
	}
	if height < 36 {
		height = 36
	}
	rows := rowsFromHeight(height)
	if f.row+rows > len(f.bands) {
		f.advance()
	}
	start := f.row
	f.paintFigure(len(f.pages)-1, f.cols[f.col][0], f.bands[start].top, width, height)
	f.blockSpan(f.col, span, start, rows)
	f.row = start + rows
	if f.row >= len(f.bands) {
		f.advance()
	}
}

// blockSpan reserves the map's rows in the columns it covers.
// The next column still starts at the top and skips those rows.
func (f *unitFlow) blockSpan(col, span, row, n int) {
	if f.blocked == nil {
		f.blocked = make([][]bool, len(f.cols))
		for i := range f.blocked {
			f.blocked[i] = make([]bool, len(f.bands))
		}
	}
	for c := col; c < col+span && c < len(f.blocked); c++ {
		for i := 0; i < n; i++ {
			r := row + i
			if r >= 0 && r < len(f.blocked[c]) {
				f.blocked[c][r] = true
			}
		}
	}
}

func (f *unitFlow) paintSideFigure(page int) {
	x := f.cols[2][0]
	w := f.cols[3][1] - x
	top := f.bands[unitContent].top
	h := unitPageH - unitMargin - top
	f.paintFigure(page, x, top, w, h)
}

func (f *unitFlow) activityPage() int {
	for i, kind := range f.kinds {
		if kind == "actividad" {
			return i
		}
	}
	return 0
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
	case 56:
		return "3er", 12, "2026-12-21", true
	case 57:
		return "3er", 12, "2026-12-22", true
	case 58:
		return "3er", 12, "2026-12-23", true
	case 59:
		return "3er", 12, "2026-12-24", true
	case 60:
		return "3er", 12, "2026-12-25", true
	case 61:
		return "3er", 13, "2026-12-28", true
	case 62:
		return "3er", 13, "2026-12-29", true
	case 63:
		return "3er", 13, "2026-12-30", true
	case 64:
		return "3er", 13, "2026-12-31", true
	case 65:
		return "3er", 13, "2027-01-01", true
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
// The orange lattice is not drawn. Days 51–60 use that same grid.
// A disposition file places the saved boxes. Without one, the figure waits for a box.
func RenderSheetUnits(planDay int, section, src string) ([]HomeworkPage, error) {
	var layout *SheetLayout
	if !(planDay == 52 && section == "ia") {
		if saved, ok := ActiveSheetLayout(planDay, section); ok {
			if !staleQuestionBoxes(planDay, section, saved) {
				layout = &saved
			}
		}
	}
	return renderSheetUnits(planDay, section, src, layout)
}

// staleQuestionBoxes drops a three-question layout with a figure. Day 57
// Biblia, Lenguaje, Identidad, Ciencias e Inglés, and day 58 Inglés, now carry
// fifteen questions and no drawing.
func staleQuestionBoxes(planDay int, section string, layout SheetLayout) bool {
	switch {
	case planDay == 57 && (section == "eng" || section == "len" || section == "ide" || section == "cie" || section == "bib"):
	case planDay == 58 && section == "eng":
	default:
		return false
	}
	preguntas := 0
	for _, rect := range layout.Rects {
		if rect.Type == "imagen" {
			return true
		}
		if rect.Type == "pregunta" {
			preguntas++
		}
	}
	return preguntas < 15
}

func renderSheetUnits(planDay int, section, src string, layout *SheetLayout) ([]HomeworkPage, error) {
	level, week, date, ok := latticeMeta(planDay)
	if !ok {
		return nil, fmt.Errorf("sin retícula para el día %d", planDay)
	}
	var held []string
	if section == "mat" && (planDay == 49 || (planDay >= 51 && planDay <= 63)) {
		if cut := strings.Index(src, "\n@@HOJA"); cut >= 0 {
			held = dictateBodies(src[cut:])
			src = src[:cut]
		}
	}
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
	spread := planDay >= 51 && planDay <= 65
	if strings.Contains(src, "@@MEDIO") {
		flow.armEven(itemsUntil(items, "half"), 2)
	} else if spread && planDay <= 58 && planDay != 56 && (section == "ia" || (section == "cie" && planDay != 55)) {
		flow.colMax = 2
	} else if spread && section == "bib" {
		flow.armEven(items, 4)
	} else if planDay >= 51 && planDay <= 55 && section == "mat" {
		flow.colMax = 1
	} else if spread && planDay <= 58 && section == "eng" {
		flow.armEven(itemsUntil(items, "sheet"), 4)
	}
	consumed := map[int]bool{}
	pinned := false
	dictSeq := 0
	flowQuestion := func(item unitItem, extra int) {
		lines := wrapItem(item.text, item.english, flow.width(), false)
		rules := item.rules + extra
		promptRows := len(lines) + unitPromptPad
		if rules > 0 {
			flow.skip(promptRows + rules)
		}
		q := flow.place("question", textBodyLines(lines), promptRows, false)
		flow.stampText(item.text)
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
		if item.kind == "dictate" {
			closeQuestion()
			if dictationSection(flow.section) && len(flow.kinds) > 0 && flow.kinds[len(flow.kinds)-1] == "actividad" {
				flow.placeDictation(item.text, &dictSeq)
			}
			i++
			continue
		}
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
			if spread && section != "bib" && section != "ia" {
				flow.evenEvery = 0
				flow.evenLeft = 0
				flow.evenUsed = 0
				flow.colMin = 0
				flow.colMax = 4
				flow.col = 0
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
		case "map":
			closeQuestion()
			flow.placeClassMap()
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
			flow.stampText(item.text)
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
			flow.stampText(item.text)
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
	if dictationSection(section) && len(held) > 0 {
		bodies := make([]string, 0, len(held))
		for _, body := range held {
			if len(dictationSentences(body)) > 0 {
				bodies = append(bodies, body)
			}
		}
		if len(bodies) > 0 {
			flow.sheet()
			for _, body := range bodies {
				flow.placeDictation(body, &dictSeq)
			}
		}
	}
	if section == "mat" && (planDay == 49 || (planDay >= 51 && planDay <= 63)) && !hidesSheetText(layout, planDay) {
		flow.attachMathPractice()
	}
	if planDay >= 51 && planDay <= 58 && planDay != 56 {
		switch section {
		case "ia":
			flow.paintSideFigure(0)
		case "cie":
			if planDay != 55 {
				flow.paintSideFigure(0)
			}
		case "eng":
			if planDay != 55 && planDay != 57 && planDay != 58 {
				flow.paintBottomFigure(0)
			}
		case "bib":
			if planDay < 55 {
				flow.paintBottomFigure(flow.activityPage())
			}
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
