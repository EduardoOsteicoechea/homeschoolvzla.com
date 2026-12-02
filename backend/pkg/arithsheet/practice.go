package arithsheet

import "math/rand"

// PracticeMarks draws the second mathematics sheet inside two column boxes.
// The left box is the tables, the long products, the one-digit products, and
// the divisions. The right box is the 5 by 10 figure grid. Coordinates are
// millimetres from the page top. When divideShort is set, that product row
// becomes a row of exact two-digit divisions.
func PracticeMarks(seed int64, leftX, top, rightX, w, h float64, divideShort bool) string {
	marks, _ := PracticePage(seed, leftX, top, rightX, w, h, divideShort)
	return marks
}

// PracticePage draws the practice sheet and returns each exercise cell in
// page millimetres: x, y, width, height. The order is the tables, the long
// products, the short row, the divisions, then the figure grid.
func PracticePage(seed int64, leftX, top, rightX, w, h float64, divideShort bool) (string, [][4]float64) {
	table, mult, short, div := samplePractice(seed)
	if divideShort {
		alt := rand.New(rand.NewSource(seed + 91))
		short = divisionRow(alt, arithGridCols, div)
	}
	c := newCanvas()
	var cells [][4]float64
	add := func(box rectMm) {
		if box.W <= 0 || box.H <= 0 {
			return
		}
		cells = append(cells, [4]float64{box.X, box.Top, box.W, box.H})
	}

	tableH := h * 0.34
	multH := h * 0.40
	rest := h - tableH - multH
	shortH := rest * 0.5
	divH := rest - shortH

	for _, box := range drawTimesTable(c, rectMm{X: leftX, Top: top, W: w, H: tableH}, table) {
		add(box)
	}

	multTop := top + tableH
	multGeom := sheetGeom{
		contentW: w,
		contentH: multH,
		gridTop:  multTop,
		cellW:    w / arithGridCols,
		cellH:    multH / float64(tomorrowMultRows),
		cols:     arithGridCols,
		rows:     tomorrowMultRows,
	}
	for i, item := range mult {
		box := multGeom.cell(leftX, i%multGeom.cols, i/multGeom.cols)
		drawTripleCell(c, box, item)
		add(box)
	}
	drawGrid(c, multGeom, leftX)

	shortTop := multTop + multH
	shortGeom := sheetGeom{
		contentW: w,
		contentH: shortH,
		gridTop:  shortTop,
		cellW:    w / arithGridCols,
		cellH:    shortH,
		cols:     arithGridCols,
		rows:     1,
	}
	if divideShort {
		drawArithSide(c, shortGeom, leftX, short, "÷", false, true)
	} else {
		for i, item := range short {
			drawShortCell(c, shortGeom.cell(leftX, i, 0), item)
		}
	}
	for i := range short {
		add(shortGeom.cell(leftX, i, 0))
	}
	drawGrid(c, shortGeom, leftX)

	divTop := shortTop + shortH
	divGeom := sheetGeom{
		contentW: w,
		contentH: divH,
		gridTop:  divTop,
		cellW:    w / arithGridCols,
		cellH:    divH,
		cols:     arithGridCols,
		rows:     1,
	}
	drawArithSide(c, divGeom, leftX, div, "÷", false, true)
	for i := range div {
		add(divGeom.cell(leftX, i, 0))
	}
	drawGrid(c, divGeom, leftX)

	fig := sheetGeom{
		contentW: w,
		contentH: h,
		gridTop:  top,
		cellW:    w / 5,
		cellH:    h / 10,
		cols:     5,
		rows:     10,
	}
	shapes := sheet23ShapeIDs(seed)
	drawMixedFigures(c, fig, rightX, shapes, loadSolidPhotos())
	drawSceneCells(c, fig, rightX, sheet23ImageIDs(seed), loadScenePhotos(), len(shapes))
	drawGrid(c, fig, rightX)
	for row := 0; row < fig.rows; row++ {
		for col := 0; col < fig.cols; col++ {
			add(fig.cell(rightX, col, row))
		}
	}
	return c.b.String(), cells
}

func samplePractice(seed int64) (table, mult, short, div []Factors) {
	rng := rand.New(rand.NewSource(seed))
	table = tableFacts(rng, tomorrowTableN)
	mult = make([]Factors, arithGridCols*tomorrowMultRows)
	for i := range mult {
		mult[i] = Factors{A: threeDigit(rng), B: threeDigit(rng)}
	}
	short = make([]Factors, arithGridCols)
	for i := range short {
		short[i] = Factors{A: twoDigit(rng), B: 2 + rng.Intn(8)}
	}
	div = twoDigitDivisions(rng, arithGridCols)
	return table, mult, short, div
}

// divisionRow is an exact two-digit dividend over a one-digit divisor.
// Problems already used in avoid are skipped, so the two division rows differ.
func divisionRow(rng *rand.Rand, n int, avoid []Factors) []Factors {
	pool := twoDigitDivisions(rng, 72)
	out := make([]Factors, 0, n)
	for _, item := range pool {
		skip := false
		for _, prev := range avoid {
			if prev == item {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		out = append(out, item)
		if len(out) == n {
			break
		}
	}
	return out
}

// drawShortCell is the two-digit by one-digit product, on the same squared grid
// as the longer products. The multiplier keeps a single digit.
func drawShortCell(c *canvas, cell rectMm, item Factors) {
	inner := inset(cell, cellPadMm)
	colW := inner.W / arithCols
	rowH := (inner.H - 2*ruleBandMm) / 6
	tops := make([]float64, 6)
	cursor := inner.Top
	for i := 0; i < 3; i++ {
		tops[i] = cursor
		cursor += rowH
	}
	rule1 := cursor + ruleBandMm/2
	cursor += ruleBandMm
	for i := 3; i < 5; i++ {
		tops[i] = cursor
		cursor += rowH
	}
	rule2 := cursor + ruleBandMm/2
	cursor += ruleBandMm
	tops[5] = cursor

	c.fillRect(inner.X+float64(arithCols-1)*colW, tops[4], colW, rowH, 0.86)
	c.setStroke(0.1, guideGray)
	for i := 0; i <= arithCols; i++ {
		x := inner.X + float64(i)*colW
		c.seg(pt{x, inner.Top}, pt{x, inner.Top + inner.H})
	}
	for _, y := range append(append([]float64{}, tops...), inner.Top+inner.H) {
		c.seg(pt{inner.X, y}, pt{inner.X + inner.W, y})
	}
	c.sharpStroke(0.3)
	c.seg(pt{inner.X, rule1}, pt{inner.X + inner.W, rule1})
	c.seg(pt{inner.X, rule2}, pt{inner.X + inner.W, rule2})

	font := fitFont(rowH)
	drawTwoDigit(c, item.A, inner.X, tops[1], rowH, colW, font)
	drawPlaces(c, item.B, 1, inner.X, tops[2], rowH, colW, font)
	opCol := float64(arithCols - 3)
	c.text("×", inner.X+opCol*colW, tops[2], colW, rowH, font, true)
}
