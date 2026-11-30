package pdf

import (
	_ "embed"
	"fmt"
	"strings"
)

// Homework sheet: US Letter landscape. The printed task sits on both halves.
// Ink is allowed only inside the two columns: 1 cm outer margin, 2 cm center gap.
// This geometry is independent of the day-40 class PDF margins.

const (
	HomeworkPageWidthMm  = 279.4
	HomeworkPageHeightMm = 215.9
	HomeworkMarginMm     = 10.0
	HomeworkGutterMm     = 20.0
	homeworkLineHmm      = 4.55
	homeworkFontPt       = 9.0
	homeworkBodyTopMm    = 24.0
)

//go:embed classsrc/d41/biblia.txt
var homeworkD41Biblia string

//go:embed classsrc/d41/lenguaje.txt
var homeworkD41Lenguaje string

//go:embed classsrc/d41/ciencias.txt
var homeworkD41Ciencias string

//go:embed classsrc/d41/matematica.txt
var homeworkD41Matematica string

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

//go:embed classsrc/d45/ia.txt
var homeworkD45IA string

// HomeworkColumn is one writable half of the landscape sheet, in mm from the top-left.
type HomeworkColumn struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// HomeworkColumns returns the left and right writable rectangles.
func HomeworkColumns() [2]HomeworkColumn {
	colW, maxY, leftX, rightX := homeworkGeom()
	h := maxY - HomeworkMarginMm
	return [2]HomeworkColumn{
		{X: leftX, Y: HomeworkMarginMm, W: colW, H: h},
		{X: rightX, Y: HomeworkMarginMm, W: colW, H: h},
	}
}

// HomeworkInkAllowed reports whether a point in page millimetres may receive ink.
func HomeworkInkAllowed(x, y float64) bool {
	for _, col := range HomeworkColumns() {
		if x >= col.X && x <= col.X+col.W && y >= col.Y && y <= col.Y+col.H {
			return true
		}
	}
	return false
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
			"ia":  homeworkD41IA,
		}
	case 42:
		return map[string]string{
			"bib": homeworkD42Biblia,
			"len": homeworkD42Lenguaje,
			"ide": homeworkD42Identidad,
			"mat": homeworkD42Matematica,
			"ia":  homeworkD42IA,
		}
	case 43:
		return map[string]string{
			"bib": homeworkD43Biblia,
			"len": homeworkD43Lenguaje,
			"cie": homeworkD43Ciencias,
			"mat": homeworkD43Matematica,
			"ia":  homeworkD43IA,
		}
	case 44:
		return map[string]string{
			"bib": homeworkD44Biblia,
			"len": homeworkD44Lenguaje,
			"ide": homeworkD44Identidad,
			"mat": homeworkD44Matematica,
			"ia":  homeworkD44IA,
		}
	case 45:
		return map[string]string{
			"bib": homeworkD45Biblia,
			"ide": homeworkD45Identidad,
			"len": homeworkD45Lenguaje,
			"mat": homeworkD45Matematica,
			"cie": homeworkD45Ciencias,
			"ia":  homeworkD45IA,
		}
	default:
		return nil
	}
}

// HomeworkSectionIDs is the subject order that has a landscape sheet for this day.
func HomeworkSectionIDs(planDay int) []string {
	src := homeworkSources(planDay)
	if len(src) == 0 {
		return nil
	}
	order := []string{"bib", "len", "ide", "cie", "mat", "ia"}
	out := make([]string, 0, len(order))
	for _, id := range order {
		if strings.TrimSpace(src[id]) != "" {
			out = append(out, id)
		}
	}
	return out
}

// HomeworkSectionSVGs renders one background SVG per physical sheet of a subject.
func HomeworkSectionSVGs(planDay int, section string) ([]string, bool) {
	src := homeworkSources(planDay)
	text := strings.TrimSpace(src[section])
	if text == "" {
		return nil, false
	}
	pages, err := renderHomeworkSVG(text)
	if err != nil || len(pages) == 0 {
		return nil, false
	}
	return pages, true
}

type homeworkLayout struct {
	pages   []string
	cur     strings.Builder
	started bool
	drew    bool
	side    string
	leftY   float64
	rightY  float64
	bold    bool
	fontPt  float64
}

func renderHomeworkSVG(src string) ([]string, error) {
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	lay := &homeworkLayout{}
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
		if strings.TrimSpace(line) == "@@HOJA" {
			if lay.pageHasContent() {
				lay.newSheet()
			}
			continue
		}
		if strings.TrimSpace(line) == "@@COL" {
			if lay.side == "left" {
				lay.side = "right"
			}
			continue
		}
		if strings.TrimSpace(line) == "" {
			lay.gap(homeworkLineHmm * 0.35)
			continue
		}
		if strings.HasPrefix(line, "## ") {
			lay.gap(homeworkLineHmm * 0.55)
			lay.setFont(true, 11)
			lay.writeLine(line[3:], colW, maxY, leftX, rightX)
			lay.setFont(false, homeworkFontPt)
			continue
		}
		lay.writeLine(line, colW, maxY, leftX, rightX)
	}
	lay.flush()
	if len(lay.pages) == 0 {
		return nil, fmt.Errorf("blank homework sheet")
	}
	return lay.pages, nil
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
	if l.started {
		l.cur.WriteString(`</svg>`)
		l.pages = append(l.pages, l.cur.String())
		l.cur.Reset()
	}
	l.started = true
	l.drew = false
	l.side = "left"
	l.leftY = homeworkBodyTopMm
	l.rightY = homeworkBodyTopMm
	l.openSVG()
}

func (l *homeworkLayout) openSVG() {
	fmt.Fprintf(&l.cur, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.2f %.2f">`, HomeworkPageWidthMm, HomeworkPageHeightMm)
	fmt.Fprintf(&l.cur, `<rect width="%.2f" height="%.2f" fill="#ffffff"/>`, HomeworkPageWidthMm, HomeworkPageHeightMm)
	cols := HomeworkColumns()
	for _, col := range cols {
		fmt.Fprintf(&l.cur, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="none" stroke="#111111" stroke-width="0.25"/>`,
			col.X, col.Y, col.W, col.H)
	}
}

func (l *homeworkLayout) flush() {
	if !l.started {
		return
	}
	l.cur.WriteString(`</svg>`)
	l.pages = append(l.pages, l.cur.String())
	l.cur.Reset()
	l.started = false
}

func (l *homeworkLayout) pageHasContent() bool {
	return l.drew
}

func (l *homeworkLayout) gap(amount float64) {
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

func (l *homeworkLayout) drawBanner(title, subtitle string) {
	l.setFont(true, 14)
	l.drawText(HomeworkMarginMm, HomeworkMarginMm, title)
	l.setFont(false, homeworkFontPt)
	if subtitle != "" {
		l.drawText(HomeworkMarginMm, HomeworkMarginMm+6.5, subtitle)
	}
	y := HomeworkMarginMm + 12
	fmt.Fprintf(&l.cur, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#111111" stroke-width="0.3"/>`,
		HomeworkMarginMm, y, HomeworkPageWidthMm-HomeworkMarginMm, y)
	l.leftY = homeworkBodyTopMm
	l.rightY = homeworkBodyTopMm
	l.side = "left"
	l.drew = true
	l.setFont(false, homeworkFontPt)
}

func (l *homeworkLayout) writeLine(text string, colW, maxY, leftX, rightX float64) {
	for _, sub := range wrapClassLine(l.face(), l.fontPt, text, colW-1) {
		l.placeLine(sub, colW, maxY, leftX, rightX)
	}
}

func (l *homeworkLayout) placeLine(text string, colW, maxY, leftX, rightX float64) {
	for {
		if l.side == "left" {
			y := l.leftY
			if y+homeworkLineHmm <= maxY {
				l.paintLine(leftX, y, colW, text)
				l.leftY = y + homeworkLineHmm
				return
			}
			l.side = "right"
			continue
		}
		y := l.rightY
		if y+homeworkLineHmm <= maxY {
			l.paintLine(rightX, y, colW, text)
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
		fmt.Fprintf(&l.cur, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#111111" stroke-width="0.25"/>`,
			x+1, ruleY, x+colW-1, ruleY)
		return
	}
	l.drawText(x+1, y, text)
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

func homeworkXML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	return s
}
