package main

import (
	"fmt"
	"math"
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
	mults := [][2]int{
		{1234, 121}, {2405, 112}, {3012, 203},
		{1420, 314}, {2130, 122}, {4013, 111},
		{3214, 112}, {1502, 203}, {2413, 121},
	}
	shorts := [][2]int{{84, 4}, {96, 3}, {75, 5}, {48, 6}, {63, 7}, {56, 8}}
	var page2 []pdf.SheetUnit
	page2 = append(page2, codeRow(2)...)
	slots := []float64{14, 62, 110}
	for col := 0; col < 3; col++ {
		for row := 0; row < 3; row++ {
			n := col*3 + row
			page2 = append(page2, multUnit(2, col, n+1, mults[n][0], mults[n][1], slots[row]))
		}
		page2 = append(page2, miniDiv(2, col, 0, shorts[col*2]))
		page2 = append(page2, miniDiv(2, col, 1, shorts[col*2+1]))
	}
	page2 = append(page2, tallDiv(2, 14, "3 cifras ÷ 1", 864, 4))
	page2 = append(page2, tallDiv(2, 110, "4 cifras ÷ 1", 4824, 6))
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
	fmt.Fprintf(&body, `<text x="1.00" y="2.75" font-size="3.00" font-weight="700" font-family="Helvetica, Arial, sans-serif">%d. 4 × 3</text>`, n)
	writeDigits(&body, a, 4, 1)
	fmt.Fprintf(&body, `<text x="%.2f" y="%.2f" font-size="3.00" font-weight="400" font-family="Helvetica, Arial, sans-serif">×</text>`, cellX(3)+1.5, rowY(2))
	writeDigits(&body, b, 3, 2)
	rule(&body, 3)
	rule(&body, 6)
	h := 7 * mateStep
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

func miniDiv(sheet, col, side int, item [2]int) pdf.SheetUnit {
	body := `<text x="0.50" y="2.75" font-size="2.40" font-weight="700" font-family="Helvetica, Arial, sans-serif">2 ÷ 1</text>` +
		divisionBlock(item[0], item[1], 8.5, 18, 0.5, 4.2)
	x := mateCols[col][0] + float64(side)*29.85
	return placed(fmt.Sprintf("muestra-s%d-c%d-div-%d", sheet, col+1, side+1), "question", sheet, x, 162, 28, 32, body)
}

func tallDiv(sheet int, y float64, title string, dividend, divisor int) pdf.SheetUnit {
	body := fmt.Sprintf(`<text x="1.00" y="2.75" font-size="3.00" font-weight="700" font-family="Helvetica, Arial, sans-serif">%s</text>`, title) +
		divisionBlock(dividend, divisor, 10.75, 68, 4, mateDigit)
	id := "muestra-s2-div3"
	if dividend > 999 {
		id = "muestra-s2-div4"
	}
	return placed(id, "question", sheet, mateCols[3][0], y, mateW, 86, body)
}

func divisionBlock(dividend, divisor int, baseline, drop, x0, step float64) string {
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
	fmt.Fprintf(&b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#000" stroke-width="0.30"/>`, barX, baseline-2.6, barX, baseline+drop)
	fmt.Fprintf(&b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#000" stroke-width="0.30"/>`, barX, baseline+0.8, barX+step*2.2, baseline+0.8)
	fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" font-size="%.2f" font-weight="400" font-family="Helvetica, Arial, sans-serif">%d</text>`, barX+0.8, baseline, size, divisor)
	return b.String()
}

func shapeColumns() []pdf.SheetUnit {
	type pair struct{ left, right, fill string }
	pairs := []pair{
		{miniHouse("#d64545"), miniPentagon("#d64545"), "#d64545"},
		{miniSquare("#3a78c2"), miniRect("#3a78c2"), "#3a78c2"},
		{miniTri("#e0a31a"), miniTri("#e0a31a"), "#e0a31a"},
		{miniHex("#2f9a62"), miniHex("#2f9a62"), "#2f9a62"},
		{miniCircle("#8b919c"), miniOval("#8b919c"), "#8b919c"},
		{miniOpen("#7a57a8", true), miniOpen("#7a57a8", false), "#7a57a8"},
	}
	var out []pdf.SheetUnit
	for col := 1; col <= 3; col++ {
		for row := 0; row < len(pairs); row++ {
			item := pairs[(row+col*2)%len(pairs)]
			y := mateTop + float64(row)*31
			x := mateCols[col][0]
			out = append(out, placed(fmt.Sprintf("muestra-s1-c%d-r%d-a", col+1, row+1), "question", 1, x, y, 28, 30, item.left))
			out = append(out, placed(fmt.Sprintf("muestra-s1-c%d-r%d-b", col+1, row+1), "question", 1, x+29.85, y, 28, 30, item.right))
		}
	}
	return out
}

func miniHouse(fill string) string {
	return fmt.Sprintf(`<polygon points="13,2 25,12 25,27 1,27 1,12" fill="%s" stroke="#000" stroke-width="0.30"/>`, fill)
}

func miniPentagon(fill string) string {
	return fmt.Sprintf(`<polygon points="13,2 25,10 21,27 5,27 1,10" fill="%s" stroke="#000" stroke-width="0.30"/>`, fill)
}

func miniSquare(fill string) string {
	return fmt.Sprintf(`<polygon points="4,5 24,5 24,25 4,25" fill="%s" stroke="#000" stroke-width="0.30"/>`, fill)
}

func miniRect(fill string) string {
	return fmt.Sprintf(`<polygon points="1,8 27,8 27,22 1,22" fill="%s" stroke="#000" stroke-width="0.30"/>`, fill)
}

func miniTri(fill string) string {
	return fmt.Sprintf(`<polygon points="13,2 26,26 0,26" fill="%s" stroke="#000" stroke-width="0.30"/>`, fill)
}

func miniHex(fill string) string {
	return fmt.Sprintf(`<polygon points="13,1 25,8 25,20 13,27 1,20 1,8" fill="%s" stroke="#000" stroke-width="0.30"/>`, fill)
}

func miniCircle(fill string) string {
	return fmt.Sprintf(`<circle cx="13" cy="14" r="10" fill="%s" stroke="#000" stroke-width="0.30"/>`, fill)
}

func miniOval(fill string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<polygon points="`)
	for i := 0; i < 36; i++ {
		ang := float64(i) / 36 * 2 * math.Pi
		if i > 0 {
			b.WriteByte(' ')
		}
		fmt.Fprintf(&b, "%.2f,%.2f", 13+12*math.Cos(ang), 14+7*math.Sin(ang))
	}
	fmt.Fprintf(&b, `" fill="%s" stroke="#000" stroke-width="0.30"/>`, fill)
	return b.String()
}

func miniOpen(color string, left bool) string {
	if left {
		return fmt.Sprintf(`<polyline points="4,26 4,6 24,6 24,16" fill="none" stroke="%s" stroke-width="0.90"/>`, color)
	}
	return fmt.Sprintf(`<polyline points="4,6 24,6 24,26 12,26" fill="none" stroke="%s" stroke-width="0.90"/>`, color)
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
