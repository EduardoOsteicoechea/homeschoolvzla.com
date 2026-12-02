package arithsheet

import "strconv"

// BuildSample returns the three-sheet worksheet PDF.
func BuildSample() []byte {
	pdf, _, _ := renderSample()
	return pdf
}

func renderSample() (pdf []byte, arith, figures string) {
	mult, div := SampleFactors(sampleSeed)
	arith = renderArith(mult, div)
	var solids []sheetImage
	figures, solids = renderFigures()
	sceneContent, scenes := renderScenes(sampleSeed)
	return assembleDocs([]pageDoc{
		{content: arith},
		{content: figures, images: solids},
		{content: sceneContent, images: scenes},
	}), arith, figures
}

// BuildClass is the next worksheet. Divisions are exact one-digit problems.
// Multiplications, the figure sheet, and the object puzzles use a new shuffle.
// The last page is the figure key: each shape with its name and a short description.
func BuildClass() []byte {
	pdf, _, _ := renderClass()
	return pdf
}

func renderClass() (pdf []byte, arith, figures string) {
	mult, div := SampleClass(classSeed)
	arith = renderArith(mult, div)
	var solids []sheetImage
	figures, solids = renderFiguresScrambled(classSeed)
	sceneContent, scenes := renderScenes(classSeed + 53)
	legend, legendImages := renderLegend()
	return assembleDocs([]pageDoc{
		{content: arith},
		{content: figures, images: solids},
		{content: sceneContent, images: scenes},
		{content: legend, images: legendImages},
	}), arith, figures
}

// BuildWide is the second local worksheet: three-digit multiplications in five
// rows, one-digit divisions in eight rows, and a new geometry shuffle.
func BuildWide() []byte {
	pdf, _, _ := renderWide()
	return pdf
}

func renderWide() (pdf []byte, arith, figures string) {
	return renderWideSeed(wideSeed)
}

// BuildToday is the 18 Nov 2026 series: same three-digit sheet, new problems,
// and a geometry shuffle that does not repeat the earlier classes.
func BuildToday() []byte {
	pdf, _, _ := renderWideSeed(todaySeed)
	return pdf
}

// BuildTomorrow is the 19 Nov 2026 sheet: one landscape page.
// The left holds two rows of three-digit multiplication, then the 6–9 tables
// and six divisions. The right is a 5 by 10 grid of figures to name.
func BuildTomorrow() []byte {
	pdf, _ := renderTomorrow(tomorrowSeed)
	return pdf
}

// BuildDate is the 20 Nov 2026 sheet. It keeps the 19 Nov layout and
// draws a new set of problems and a new figure shuffle.
func BuildDate() []byte {
	pdf, _ := renderTomorrow(dateSeed)
	return pdf
}

// BuildSheet23 is the 23 Nov 2026 sheet. The left column puts the 6–9 tables
// above two rows of three-digit multiplication and six two-digit divisions
// below them. The right column names a shuffled subset of shapes, then names
// the shape inside a shuffled mix of the 2D and 3D object pictures.
func BuildSheet23() []byte {
	pdf, _ := renderSheet23(sheet23Seed)
	return pdf
}

// BuildSheet24 is the 24 Nov 2026 sheet. It keeps the 23 Nov layout and
// draws a new set of problems and a new figure shuffle.
func BuildSheet24() []byte {
	pdf, _ := renderSheet23(sheet24Seed)
	return pdf
}

// BuildSheet25 is the 25 Nov 2026 sheet. It keeps the 23 Nov layout and
// draws a new set of problems and a new figure shuffle.
func BuildSheet25() []byte {
	pdf, _ := renderSheet23(sheet25Seed)
	return pdf
}

// BuildSheet26 is the 26 Nov 2026 sheet. It keeps the 23 Nov layout and
// draws a new set of problems and a new figure shuffle.
func BuildSheet26() []byte {
	pdf, _ := renderSheet23(sheet26Seed)
	return pdf
}

func renderTomorrow(seed int64) (pdf []byte, content string) {
	mult, div, table := SampleTomorrow(seed)
	c := newCanvas()
	page := newGeom()
	contentH := page.contentH
	multH := contentH * float64(tomorrowMultRows) / float64(wideMultRows)
	rest := contentH - multH
	bandH := rest / 2

	multGeom := sheetGeom{
		contentW: page.contentW,
		contentH: multH,
		leftX:    page.leftX,
		rightX:   page.rightX,
		gridTop:  page.gridTop,
		cellW:    page.contentW / arithGridCols,
		cellH:    multH / float64(tomorrowMultRows),
		cols:     arithGridCols,
		rows:     tomorrowMultRows,
	}
	for i, item := range mult {
		drawTripleCell(c, multGeom.cell(multGeom.leftX, i%multGeom.cols, i/multGeom.cols), item)
	}
	drawGrid(c, multGeom, multGeom.leftX)

	tableTop := page.gridTop + multH
	drawTimesTable(c, rectMm{X: page.leftX, Top: tableTop, W: page.contentW, H: bandH}, table, false)

	divGeom := sheetGeom{
		contentW: page.contentW,
		contentH: bandH,
		leftX:    page.leftX,
		rightX:   page.rightX,
		gridTop:  tableTop + bandH,
		cellW:    page.contentW / arithGridCols,
		cellH:    bandH / 2,
		cols:     arithGridCols,
		rows:     2,
	}
	drawArithSide(c, divGeom, divGeom.leftX, div, "÷", false, true, arithCols)
	drawGrid(c, divGeom, divGeom.leftX)

	fig := page
	fig.cols = 5
	fig.rows = 10
	fig.cellW = page.contentW / float64(fig.cols)
	fig.cellH = page.contentH / float64(fig.rows)
	drawMixedFigures(c, fig, page.rightX, repeatIDs(scrambledSceneOrder(seed), fig.cols*fig.rows), loadSolidPhotos())
	drawGrid(c, fig, page.rightX)

	content = c.b.String()
	return assembleDocs([]pageDoc{{content: content, images: c.images}}), content
}

func renderSheet23(seed int64) (pdf []byte, content string) {
	mult, div, table := SampleSheet23(seed)
	c := newCanvas()
	page := newGeom()
	contentH := page.contentH
	multH := contentH * float64(tomorrowMultRows) / float64(wideMultRows)
	bandH := (contentH - multH) / 2

	drawTimesTable(c, rectMm{X: page.leftX, Top: page.gridTop, W: page.contentW, H: bandH}, table, false)

	multTop := page.gridTop + bandH
	multGeom := sheetGeom{
		contentW: page.contentW,
		contentH: multH,
		leftX:    page.leftX,
		rightX:   page.rightX,
		gridTop:  multTop,
		cellW:    page.contentW / arithGridCols,
		cellH:    multH / float64(tomorrowMultRows),
		cols:     arithGridCols,
		rows:     tomorrowMultRows,
	}
	for i, item := range mult {
		drawTripleCell(c, multGeom.cell(multGeom.leftX, i%multGeom.cols, i/multGeom.cols), item)
	}
	drawGrid(c, multGeom, multGeom.leftX)

	divGeom := sheetGeom{
		contentW: page.contentW,
		contentH: bandH,
		leftX:    page.leftX,
		rightX:   page.rightX,
		gridTop:  multTop + multH,
		cellW:    page.contentW / arithGridCols,
		cellH:    bandH / 2,
		cols:     arithGridCols,
		rows:     2,
	}
	drawArithSide(c, divGeom, divGeom.leftX, div, "÷", false, true, arithCols)
	drawGrid(c, divGeom, divGeom.leftX)

	fig := page
	fig.cols = 5
	fig.rows = 10
	fig.cellW = page.contentW / float64(fig.cols)
	fig.cellH = page.contentH / float64(fig.rows)
	shapes := sheet23ShapeIDs(seed)
	drawMixedFigures(c, fig, page.rightX, shapes, loadSolidPhotos())
	drawSceneCells(c, fig, page.rightX, sheet23ImageIDs(seed), loadScenePhotos(), len(shapes))
	drawGrid(c, fig, page.rightX)

	content = c.b.String()
	return assembleDocs([]pageDoc{{content: content, images: c.images}}), content
}

func sheet23ShapeIDs(seed int64) []int {
	return scrambledSceneOrder(seed)[:sheet23Pick]
}

func sheet23ImageIDs(seed int64) []int {
	return scrambledSceneOrder(seed + 53)[:sheet23Pick]
}

func repeatIDs(order []int, n int) []int {
	out := make([]int, n)
	if len(order) == 0 {
		return out
	}
	for i := range out {
		out[i] = order[i%len(order)]
	}
	// The catalog is shorter than the grid. Shift the extras so they are
	// not a copy of the first rows in the same columns.
	if n > len(order) {
		shift := len(order) / 2
		for i := len(order); i < n; i++ {
			out[i] = order[(i+shift)%len(order)]
		}
	}
	return out
}

func drawTimesTable(c *canvas, box rectMm, items []Factors, tight bool) []rectMm {
	const cols = 4
	rows := (len(items) + cols - 1) / cols
	if rows < 1 {
		return nil
	}
	cellW := box.W / cols
	cellH := box.H / float64(rows)
	c.sharpStroke(0.2)
	c.rect(box.X, box.Top, box.W, box.H)
	if tight {
		for col := 1; col < cols; col++ {
			x := box.X + float64(col)*cellW
			c.seg(pt{x, box.Top}, pt{x, box.Top + box.H})
		}
	}
	cells := make([]rectMm, 0, len(items))
	for i, item := range items {
		col := i % cols
		row := i / cols
		cell := rectMm{
			X:   box.X + float64(col)*cellW,
			Top: box.Top + float64(row)*cellH,
			W:   cellW,
			H:   cellH,
		}
		label := strconv.Itoa(item.A) + " × " + strconv.Itoa(item.B) + " ="
		// text() already insets 1 mm. 2.5 mm is 0.25 cm from the column line.
		left := 0.0
		if tight {
			left = 1.5
		}
		c.text(label, cell.X+left, cell.Top, cell.W*0.62, cell.H, 11, false)
		y := cell.Top + cell.H*0.68
		c.sharpStroke(0.25)
		if tight {
			start := cell.X + 2.5 + labelWidthMm(label, 11) + 1.2
			end := start + 11
			if end > cell.X+cell.W-1.2 {
				end = cell.X + cell.W - 1.2
			}
			c.seg(pt{start, y}, pt{end, y})
		} else {
			c.seg(pt{cell.X + cell.W*0.58, y}, pt{cell.X + cell.W - 1.4, y})
		}
		cells = append(cells, cell)
	}
	return cells
}

// labelWidthMm is the Raleway regular width of a table fact, in millimetres.
func labelWidthMm(s string, fontPt float64) float64 {
	em := map[rune]float64{
		'0': 0.612, '1': 0.428, '2': 0.521, '3': 0.534, '4': 0.546,
		'5': 0.545, '6': 0.603, '7': 0.535, '8': 0.593, '9': 0.586,
		' ': 0.255, '×': 0.457, '=': 0.438,
	}
	total := 0.0
	for _, r := range s {
		w, ok := em[r]
		if !ok {
			w = 0.55
		}
		total += w
	}
	return total * fontPt * 25.4 / 72.0
}

func renderWideSeed(seed int64) (pdf []byte, arith, figures string) {
	mult, div := SampleWide(seed)
	arith = renderWideArith(mult, div)
	var solids []sheetImage
	figures, solids = renderFiguresScrambled(seed)
	sceneContent, scenes := renderScenes(seed + 53)
	return assembleDocs([]pageDoc{
		{content: arith},
		{content: figures, images: solids},
		{content: sceneContent, images: scenes},
	}), arith, figures
}
