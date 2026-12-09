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
	mults := [][2]int{
		{1234, 121},
		{2405, 112},
		{3012, 203},
		{1420, 314},
		{2130, 122},
		{4013, 111},
	}
	page1 := append([]pdf.SheetUnit{}, explain...)
	for i := 0; i < 3; i++ {
		page1 = append(page1, multUnit(1, i+1, i+1, mults[i][0], mults[i][1]))
	}
	var page2 []pdf.SheetUnit
	page2 = append(page2, codeRow(2)...)
	for i := 0; i < 3; i++ {
		page2 = append(page2, multUnit(2, i, i+4, mults[i+3][0], mults[i+3][1]))
		page2 = append(page2, shortDiv(2, i, [][2]int{{84, 4}, {96, 3}, {75, 5}}[i]))
	}
	page2 = append(page2, longDiv(2, 3, 4824, 6))
	page3 := append(codeRow(3), matchSheet()...)
	pages := [][]pdf.SheetUnit{page1, page2, page3}
	dir := filepath.Join(outDir, "matematica-muestra")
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

func multUnit(sheet, col, n, a, b int) pdf.SheetUnit {
	var body strings.Builder
	fmt.Fprintf(&body, `<text x="1.00" y="2.75" font-size="3.00" font-weight="700" font-family="Helvetica, Arial, sans-serif">%d. 4 × 3</text>`, n)
	writeDigits(&body, a, 4, 1)
	fmt.Fprintf(&body, `<text x="%.2f" y="%.2f" font-size="3.00" font-weight="400" font-family="Helvetica, Arial, sans-serif">×</text>`, cellX(3)+1.5, rowY(2))
	writeDigits(&body, b, 3, 2)
	rule(&body, 3)
	rule(&body, 6)
	h := 7 * mateStep
	return placed(fmt.Sprintf("muestra-s%d-mult-%d", sheet, n), "question", sheet, mateCols[col][0], mateTop, mateW, h, body.String())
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

func shortDiv(sheet, col int, item [2]int) pdf.SheetUnit {
	body := `<text x="1.00" y="2.75" font-size="3.00" font-weight="700" font-family="Helvetica, Arial, sans-serif">2 cifras ÷ 1</text>` +
		divisionBlock(item[0], item[1], 10.75, 22)
	return placed(fmt.Sprintf("muestra-s%d-div-%d", sheet, col+1), "question", sheet, mateCols[col][0], 118, mateW, 36, body)
}

func longDiv(sheet, col, dividend, divisor int) pdf.SheetUnit {
	body := `<text x="1.00" y="2.75" font-size="3.00" font-weight="700" font-family="Helvetica, Arial, sans-serif">4 cifras ÷ 1</text>` +
		divisionBlock(dividend, divisor, 10.75, 64)
	return placed(fmt.Sprintf("muestra-s%d-div-4", sheet), "question", sheet, mateCols[col][0], mateTop, mateW, 80, body)
}

func divisionBlock(dividend, divisor int, baseline, drop float64) string {
	text := fmt.Sprintf("%d", dividend)
	var b strings.Builder
	x := 4.0
	for _, ch := range text {
		fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" font-size="3.00" font-weight="400" font-family="Helvetica, Arial, sans-serif">%c</text>`, x, baseline, ch)
		x += mateDigit
	}
	barX := x + 1
	fmt.Fprintf(&b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#000" stroke-width="0.30"/>`, barX, baseline-3, barX, baseline+drop)
	fmt.Fprintf(&b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#000" stroke-width="0.30"/>`, barX, baseline+1, barX+18, baseline+1)
	fmt.Fprintf(&b, `<text x="%.2f" y="%.2f" font-size="3.00" font-weight="400" font-family="Helvetica, Arial, sans-serif">%d</text>`, barX+2, baseline, divisor)
	return b.String()
}

func matchSheet() []pdf.SheetUnit {
	var out []pdf.SheetUnit
	for col, pair := range mateCols {
		side := "Izquierda"
		if col >= 2 {
			side = "Derecha"
		}
		body := fmt.Sprintf(`<text x="1.00" y="2.75" font-size="3.00" font-weight="700" font-family="Helvetica, Arial, sans-serif">%s</text><text x="1.00" y="6.75" font-size="3.00" font-weight="400" font-family="Helvetica, Arial, sans-serif">Une por los mismos lados.</text>`, side)
		out = append(out, placed(fmt.Sprintf("muestra-s3-side-%d", col+1), "heading", 3, pair[0], mateTop, mateW, 7, body))
	}
	shapes := []struct {
		col  int
		mark string
		draw string
	}{
		{0, "A", house()},
		{0, "B", square()},
		{0, "C", circle()},
		{1, "D", triangle()},
		{1, "E", hexagon()},
		{1, "F", openLeft()},
		{2, "1", hexagon()},
		{2, "2", pentagon()},
		{2, "3", oval()},
		{3, "4", openRight()},
		{3, "5", rectangle()},
		{3, "6", triangle()},
	}
	used := map[int]int{}
	for _, shape := range shapes {
		slot := used[shape.col]
		used[shape.col]++
		y := 26.0 + float64(slot)*58
		body := fmt.Sprintf(`<text x="1.00" y="3.00" font-size="3.00" font-weight="700" font-family="Helvetica, Arial, sans-serif">%s</text>%s<line x1="8.00" y1="46.00" x2="40.00" y2="46.00" stroke="#000" stroke-width="0.30"/>`, shape.mark, shape.draw)
		out = append(out, placed(fmt.Sprintf("muestra-s3-fig-%s", shape.mark), "question", 3, mateCols[shape.col][0], y, mateW, 48, body))
	}
	return out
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
