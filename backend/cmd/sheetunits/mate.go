package main

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strings"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
)

var mateCols = [4][2]float64{
	{6, 63.85},
	{75.85, 133.70},
	{145.70, 203.55},
	{215.55, 273.40},
}

const (
	mateW     = 57.85
	mateTop   = 14.0
	mateStep  = 4.0
	mateDigit = 6.0
)

func writeMathSample(srcPath, outDir string) {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		fatal(err)
	}
	rendered, err := pdf.RenderSheetUnits(49, "mat", string(raw))
	if err != nil {
		fatal(err)
	}
	var explain []pdf.SheetUnit
	for _, unit := range rendered[0].Units {
		if unit.Kind == "code" || unit.X < 70 {
			explain = append(explain, unit)
		} else {
			fmt.Printf("la explicación se salió de la columna 1: %s\n", unit.ID)
		}
	}
	page1 := append([]pdf.SheetUnit{}, explain...)
	page1 = append(page1, shapeColumns()...)
	var page2 []pdf.SheetUnit
	page2 = append(page2, codeRow(2)...)
	mults := [][2]int{
		{1234, 121}, {2405, 112}, {3012, 203},
		{1420, 314}, {2130, 122},
	}
	const multH = 6 * mateStep
	const sheetBottom = 206.0
	pitch := (sheetBottom - mateTop - multH) / 4
	for i, item := range mults {
		page2 = append(page2, multUnit(2, 1, i+1, item[0], item[1], mateTop+float64(i)*pitch))
	}
	lowerY := sheetBottom - multH
	upperY := lowerY - 4 - multH
	page2 = append(page2, multUnit(2, 0, 6, 4013, 111, upperY))
	page2 = append(page2, multUnit(2, 0, 7, 3214, 112, lowerY))
	page2 = append(page2, tableColumn(upperY)...)
	thirds := [][2]int{{735, 5}, {612, 3}, {948, 4}, {864, 4}}
	for i, item := range thirds {
		page2 = append(page2, longDiv(2, 2, i+1, 14+float64(i)*48, 46, item[0], item[1]))
	}
	fourths := [][2]int{{4824, 6}, {3612, 3}, {5082, 6}}
	for i, item := range fourths {
		page2 = append(page2, longDiv(2, 3, i+1, 14+float64(i)*64, 62, item[0], item[1]))
	}
	pages := [][]pdf.SheetUnit{page1, page2}
	dir := filepath.Join(outDir, "matematica-muestra")
	if err := os.RemoveAll(dir); err != nil {
		fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fatal(err)
	}
	var streams [][]byte
	for i, units := range pages {
		for _, unit := range units {
			if err := os.WriteFile(filepath.Join(dir, unit.ID+".svg"), []byte(unit.SVG), 0o644); err != nil {
				fatal(err)
			}
		}
		streams = append(streams, []byte(pageStream(units)))
		fmt.Printf("muestra hoja %d unidades=%d\n", i+1, len(units))
	}
	if err := os.WriteFile(filepath.Join(outDir, "matematica-muestra.pdf"), pdfDocument(streams), 0o644); err != nil {
		fatal(err)
	}
}

func codeRow(sheet int) []pdf.SheetUnit {
	var out []pdf.SheetUnit
	for col, pair := range mateCols {
		code := fmt.Sprintf("3er.10.49.mat.%d.%d.2026-12-10", sheet, col+1)
		body := fmt.Sprintf(`<text x="1.00" y="2.75" font-size="3.00" font-weight="400" font-family="Helvetica, Arial, sans-serif">%s</text>`, code)
		out = append(out, placed(fmt.Sprintf("muestra-s%d-code-%d", sheet, col+1), "code", sheet, pair[0], 6, mateW, 3, body))
	}
	return out
}

func placed(id, kind string, sheet int, x, y, w, h float64, body string) pdf.SheetUnit {
	return pdf.SheetUnit{
		ID: id, Kind: kind, Sheet: sheet,
		X: x, Y: y, W: w, H: h, Rev: 1,
		SVG: fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.2f %.2f" width="%.2fmm" height="%.2fmm">%s</svg>`, w, h, w, h, body),
	}
}

func multUnit(sheet, col, n, a, b int, y float64) pdf.SheetUnit {
	var body strings.Builder
	writeDigits(&body, a, 4, 0)
	fmt.Fprintf(&body, `<text x="%.2f" y="%.2f" font-size="3.00" font-weight="400" font-family="Helvetica, Arial, sans-serif">×</text>`, cellX(3)+1.5, rowY(1))
	writeDigits(&body, b, 3, 1)
	rule(&body, 2)
	h := 6 * mateStep
	return placed(fmt.Sprintf("muestra-s%d-mult-%d", sheet, n), "question", sheet, mateCols[col][0], y, mateW, h, body.String())
}

func writeDigits(b *strings.Builder, n, places, row int) {
	digits := fmt.Sprintf("%0*d", places, n)
	for i := 0; i < places; i++ {
		place := places - 1 - i
		fmt.Fprintf(b, `<text x="%.2f" y="%.2f" font-size="3.00" font-weight="400" font-family="Helvetica, Arial, sans-serif">%c</text>`,
			cellX(place)+1.70, rowY(row), digits[i])
	}
}

func cellX(placeFromRight int) float64 {
	return mateW - 1 - float64(placeFromRight+1)*mateDigit
}

func rowY(row int) float64 { return float64(row)*mateStep + 2.75 }

func rule(b *strings.Builder, afterRow int) {
	y := float64(afterRow) * mateStep
	fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#000" stroke-width="0.30"/>`,
		cellX(6), y, mateW-1, y)
}

func tableColumn(bottomY float64) []pdf.SheetUnit {
	facts := make([][2]int, 0, 84)
	for n := 6; n <= 12; n++ {
		for k := 1; k <= 12; k++ {
			facts = append(facts, [2]int{n, k})
		}
	}
	r := rand.New(rand.NewSource(49))
	r.Shuffle(len(facts), func(i, j int) { facts[i], facts[j] = facts[j], facts[i] })
	for i := 1; i < len(facts); i++ {
		if facts[i][0] != facts[i-1][0] {
			continue
		}
		j := (i + 19) % len(facts)
		if j == i-1 {
			continue
		}
		facts[i], facts[j] = facts[j], facts[i]
	}
	const line = 4.0
	h := bottomY - mateTop - 2
	rows := int((h - 2.75) / line)
	if rows > len(facts)/2 {
		rows = len(facts) / 2
	}
	return []pdf.SheetUnit{
		factColumn(0, facts[:rows], h, line),
		factColumn(1, facts[rows:rows*2], h, line),
	}
}

func factColumn(side int, facts [][2]int, h, line float64) pdf.SheetUnit {
	var b strings.Builder
	for i, fact := range facts {
		fmt.Fprintf(&b, `<text x="0.40" y="%.2f" font-size="3.00" font-weight="400" font-family="Helvetica, Arial, sans-serif">%d × %d =</text>`, 2.75+float64(i)*line, fact[0], fact[1])
		if i+1 < len(facts) {
			fmt.Fprintf(&b, `<line x1="0.40" y1="%.2f" x2="27.40" y2="%.2f" stroke="#000" stroke-width="0.30"/>`, float64(i+1)*line, float64(i+1)*line)
		}
	}
	x := mateCols[0][0] + float64(side)*29.85
	return placed(fmt.Sprintf("muestra-s2-c1-tabla-%d", side+1), "question", 2, x, mateTop, 28, h, b.String())
}

func longDiv(sheet, col, n int, y, h float64, dividend, divisor int) pdf.SheetUnit {
	body := divisionBlock(dividend, divisor, 5, 4, mateDigit)
	return placed(fmt.Sprintf("muestra-s%d-c%d-div-%d", sheet, col+1, n), "question", sheet, mateCols[col][0], y, mateW, h, body)
}

func divisionBlock(dividend, divisor int, baseline, x0, step float64) string {
	text := fmt.Sprintf("%d", dividend)
	var b strings.Builder
	x := x0
	size := 3.0
	if step < 5 {
		size = 2.4
	}
	for _, ch := range text {
		fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" font-size="%.2f" font-weight="400" font-family="Helvetica, Arial, sans-serif">%c</text>`, x, baseline, size, ch)
		x += step
	}
	barX := x + 0.6
	barY := baseline + 0.8
	fmt.Fprintf(&b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#000" stroke-width="0.30"/>`, barX, baseline-2.6, barX, barY+3)
	fmt.Fprintf(&b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#000" stroke-width="0.30"/>`, barX, barY, barX+step*2.2, barY)
	fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" font-size="%.2f" font-weight="400" font-family="Helvetica, Arial, sans-serif">%d</text>`, barX+0.8, baseline, size, divisor)
	return b.String()
}

func shapeColumns() []pdf.SheetUnit {
	grid := [6]string{
		"BHXBST",
		"RXRPCP",
		"CHOTAX",
		"SOPXTS",
		"XRTAXT",
		"HOBTAC",
	}
	var out []pdf.SheetUnit
	for row := 0; row < len(grid); row++ {
		for sub := 0; sub < 6; sub++ {
			col := 1 + sub/2
			y := mateTop + float64(row)*31
			x := mateCols[col][0] + float64(sub%2)*29.85
			out = append(out, placed(fmt.Sprintf("muestra-s1-c%d-r%d-%c", col+1, row+1, 'a'+sub%2), "question", 1, x, y, 28, 30, shapeOf(grid[row][sub])))
		}
	}
	return out
}

func shapeOf(mark byte) string {
	switch mark {
	case 'H':
		return miniHouse()
	case 'P':
		return miniPentagon()
	case 'S':
		return miniSquare()
	case 'R':
		return miniRect()
	case 'T':
		return miniTri()
	case 'X':
		return miniHex()
	case 'C':
		return miniCircle()
	case 'O':
		return miniOval()
	case 'A':
		return miniOpen(true)
	default:
		return miniOpen(false)
	}
}

func miniHouse() string {
	return `<polygon points="13,2 25,12 25,27 1,27 1,12" fill="none" stroke="#000" stroke-width="0.30"/>`
}

func miniPentagon() string {
	return `<polygon points="13,2 25,10 21,27 5,27 1,10" fill="none" stroke="#000" stroke-width="0.30"/>`
}

func miniSquare() string {
	return `<polygon points="4,5 24,5 24,25 4,25" fill="none" stroke="#000" stroke-width="0.30"/>`
}

func miniRect() string {
	return `<polygon points="1,8 27,8 27,22 1,22" fill="none" stroke="#000" stroke-width="0.30"/>`
}

func miniTri() string {
	return `<polygon points="13,2 26,26 0,26" fill="none" stroke="#000" stroke-width="0.30"/>`
}

func miniHex() string {
	return `<polygon points="13,1 25,8 25,20 13,27 1,20 1,8" fill="none" stroke="#000" stroke-width="0.30"/>`
}

func miniCircle() string {
	return `<circle cx="13" cy="14" r="10" fill="none" stroke="#000" stroke-width="0.30"/>`
}

func miniOval() string {
	var b strings.Builder
	fmt.Fprintf(&b, `<polygon points="`)
	for i := 0; i < 36; i++ {
		ang := float64(i) / 36 * 2 * math.Pi
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%.2f,%.2f", 13+12*math.Cos(ang), 14+7*math.Sin(ang))
	}
	b.WriteString(`" fill="none" stroke="#000" stroke-width="0.30"/>`)
	return b.String()
}

func miniOpen(left bool) string {
	if left {
		return `<polyline points="4,26 4,6 24,6 24,16" fill="none" stroke="#000" stroke-width="0.90"/>`
	}
	return `<polyline points="4,6 24,6 24,26 12,26" fill="none" stroke="#000" stroke-width="0.90"/>`
}

func house() string {
	return `<polygon points="28,8 46,22 46,40 10,40 10,22"/>`
}

func square() string {
	return `<polygon points="14,12 42,12 42,40 14,40"/>`
}

func rectangle() string {
	return `<polygon points="8,16 48,16 48,36 8,36"/>`
}

func triangle() string {
	return `<polygon points="28,8 48,40 8,40"/>`
}

func pentagon() string {
	return `<polygon points="28,6 48,18 40,40 16,40 8,18"/>`
}

func hexagon() string {
	return `<polygon points="28,6 46,16 46,34 28,44 10,34 10,16"/>`
}

func circle() string {
	return `<circle cx="28" cy="26" r="14"/>`
}

func oval() string {
	var b strings.Builder
	b.WriteString(`<polygon points="`)
	for i := 0; i < 40; i++ {
		ang := float64(i) / 40 * 2 * math.Pi
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%.2f,%.2f", 28+16*math.Cos(ang), 26+10*math.Sin(ang))
	}
	b.WriteString(`"/>`)
	return b.String()
}

func openLeft() string {
	return `<polyline points="12,40 12,14 40,14 40,28"/>`
}

func openRight() string {
	return `<polyline points="14,14 42,14 42,40 22,40"/>`
}
