package arithsheet

import (
	"fmt"
	"math/rand"
	"strconv"
)

// PracticeMarks draws the second mathematics sheet inside two column boxes.
// The left box is the tables, the long products, the one-digit products, and
// the divisions. The right box is the 5 by 10 figure grid. Coordinates are
// millimetres from the page top. When divideShort is set, that product row
// becomes a row of exact two-digit divisions.
func PracticeMarks(seed int64, leftX, top, rightX, w, h float64, divideShort bool) string {
	marks, _ := PracticePage(seed, leftX, top, rightX, w, h, divideShort, false, false)
	return marks
}

// PracticePage draws the practice sheet and returns each exercise cell in
// page millimetres: x, y, width, height. The order is the tables, the long
// products, the short row, the divisions, then the figure grid. When
// roundRight is set, the right box is four rows of rounding and then the
// figure cells, with no object pictures. When wideDiv is set, each division
// row has six columns and each table fact keeps its answer line next to
// the equals sign.
// PracticeCell is one exercise box. Expected is the number or the name the
// sheet already knows. Kind is "number" or "name" when Expected is set.
type PracticeCell struct {
	X, Y, W, H float64
	Prompt     string
	Expected   string
	Kind       string
	Miss       string
}

const numberMiss = "El número no es el de la cuenta."

func PracticeCells(seed int64, leftX, top, rightX, w, h float64, divideShort, roundRight, wideDiv bool) []PracticeCell {
	_, cells := practiceBuild(seed, leftX, top, rightX, w, h, divideShort, roundRight, wideDiv)
	return cells
}

func PracticePage(seed int64, leftX, top, rightX, w, h float64, divideShort, roundRight, wideDiv bool) (string, [][4]float64) {
	marks, cells := practiceBuild(seed, leftX, top, rightX, w, h, divideShort, roundRight, wideDiv)
	boxes := make([][4]float64, len(cells))
	for i, cell := range cells {
		boxes[i] = [4]float64{cell.X, cell.Y, cell.W, cell.H}
	}
	return marks, boxes
}

func practiceBuild(seed int64, leftX, top, rightX, w, h float64, divideShort, roundRight, wideDiv bool) (string, []PracticeCell) {
	divN := arithGridCols
	if wideDiv {
		divN = 6
	}
	table, mult, short, div := samplePractice(seed, divN)
	if divideShort {
		alt := rand.New(rand.NewSource(seed + 91))
		n := arithGridCols
		if wideDiv {
			n = 6
		}
		short = divisionRow(alt, n, div)
	}
	c := newCanvas()
	var cells []PracticeCell
	add := func(box rectMm, prompt, expected, kind, miss string) {
		if box.W <= 0 || box.H <= 0 {
			return
		}
		cells = append(cells, PracticeCell{
			X: box.X, Y: box.Top, W: box.W, H: box.H,
			Prompt: prompt, Expected: expected, Kind: kind, Miss: miss,
		})
	}

	tableH := h * 0.34
	multH := h * 0.40
	rest := h - tableH - multH
	shortH := rest * 0.5
	divH := rest - shortH

	for i, box := range drawTimesTable(c, rectMm{X: leftX, Top: top, W: w, H: tableH}, table, wideDiv) {
		item := table[i]
		add(box, fmt.Sprintf("%d × %d =", item.A, item.B), strconv.Itoa(item.A*item.B), "number", numberMiss)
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
		add(box, fmt.Sprintf("%d × %d =", item.A, item.B), strconv.Itoa(item.A*item.B), "number", numberMiss)
	}
	drawGrid(c, multGeom, leftX)

	shortTop := multTop + multH
	shortCols := arithGridCols
	if divideShort && wideDiv {
		shortCols = 6
	}
	shortGeom := sheetGeom{
		contentW: w,
		contentH: shortH,
		gridTop:  shortTop,
		cellW:    w / float64(shortCols),
		cellH:    shortH,
		cols:     shortCols,
		rows:     1,
	}
	if divideShort {
		places := arithCols
		if wideDiv {
			places = arithCols / 2
		}
		drawArithSide(c, shortGeom, leftX, short, "÷", false, true, places)
	} else {
		for i, item := range short {
			drawShortCell(c, shortGeom.cell(leftX, i, 0), item)
		}
	}
	for i, item := range short {
		prompt := fmt.Sprintf("%d × %d =", item.A, item.B)
		expected := strconv.Itoa(item.A * item.B)
		if divideShort {
			prompt = fmt.Sprintf("%d ÷ %d =", item.A, item.B)
			expected = "0"
			if item.B != 0 {
				expected = strconv.Itoa(item.A / item.B)
			}
		}
		add(shortGeom.cell(leftX, i, 0), prompt, expected, "number", numberMiss)
	}
	drawGrid(c, shortGeom, leftX)

	divTop := shortTop + shortH
	divCols := arithGridCols
	if wideDiv {
		divCols = 6
	}
	divGeom := sheetGeom{
		contentW: w,
		contentH: divH,
		gridTop:  divTop,
		cellW:    w / float64(divCols),
		cellH:    divH,
		cols:     divCols,
		rows:     1,
	}
	divPlaces := arithCols
	if wideDiv {
		divPlaces = arithCols / 2
	}
	drawArithSide(c, divGeom, leftX, div, "÷", false, true, divPlaces)
	for i, item := range div {
		expected := "0"
		if item.B != 0 {
			expected = strconv.Itoa(item.A / item.B)
		}
		add(divGeom.cell(leftX, i, 0), fmt.Sprintf("%d ÷ %d =", item.A, item.B), expected, "number", numberMiss)
	}
	drawGrid(c, divGeom, leftX)

	shapes := sheet23ShapeIDs(seed)
	if roundRight {
		const roundRows = 4
		const figRows = 5
		roundH := h * float64(roundRows) / float64(roundRows+figRows)
		figH := h - roundH
		roundGeom := sheetGeom{
			contentW: w,
			contentH: roundH,
			gridTop:  top,
			cellW:    w / 5,
			cellH:    roundH / roundRows,
			cols:     5,
			rows:     roundRows,
		}
		drawRoundGrid(c, roundGeom, rightX)
		drawGrid(c, roundGeom, rightX)
		for row := 0; row < roundGeom.rows; row++ {
			for col := 0; col < roundGeom.cols; col++ {
				prompt, expected, ok := roundSpec(col, row)
				if !ok {
					add(roundGeom.cell(rightX, col, row), "Redondeo", "", "", "")
					continue
				}
				add(roundGeom.cell(rightX, col, row), prompt, expected, "number", numberMiss)
			}
		}
		fig := sheetGeom{
			contentW: w,
			contentH: figH,
			gridTop:  top + roundH,
			cellW:    w / 5,
			cellH:    figH / figRows,
			cols:     5,
			rows:     figRows,
		}
		drawMixedFigures(c, fig, rightX, shapes, loadSolidPhotos())
		drawGrid(c, fig, rightX)
		addFigureGrid(add, fig, rightX, shapes, nil)
		return c.b.String(), cells
	}
	fig := sheetGeom{
		contentW: w,
		contentH: h,
		gridTop:  top,
		cellW:    w / 5,
		cellH:    h / 10,
		cols:     5,
		rows:     10,
	}
	images := sheet23ImageIDs(seed)
	drawMixedFigures(c, fig, rightX, shapes, loadSolidPhotos())
	drawSceneCells(c, fig, rightX, images, loadScenePhotos(), len(shapes))
	drawGrid(c, fig, rightX)
	addFigureGrid(add, fig, rightX, shapes, images)
	return c.b.String(), cells
}

// drawRoundGrid fills five columns. The first four are one kind each.
// The fifth splits in half: millar up, then millar down.
func drawRoundGrid(c *canvas, g sheetGeom, originX float64) {
	for col := 0; col < g.cols; col++ {
		for row := 0; row < g.rows; row++ {
			label, n, _, ok := roundParts(col, row)
			if !ok {
				continue
			}
			drawRoundCell(c, g.cell(originX, col, row), label, n)
		}
	}
}

func roundSpec(col, row int) (prompt, expected string, ok bool) {
	label, n, value, ok := roundParts(col, row)
	if !ok {
		return "", "", false
	}
	return fmt.Sprintf("%s. %d", label, n), strconv.Itoa(value), true
}

func roundParts(col, row int) (label string, n, expected int, ok bool) {
	labels := []string{"Decena, alza", "Decena, baja", "Centena, alza", "Centena, baja", "Millar, alza"}
	nums := [][]int{
		{38, 56, 65, 79},
		{21, 33, 44, 62},
		{370, 260, 580, 450},
		{130, 420, 240, 310},
		{1600, 2500, 1400, 3200},
	}
	places := []int{10, 10, 100, 100, 1000}
	if col < 0 || col >= len(labels) || row < 0 || row >= len(nums[col]) {
		return "", 0, 0, false
	}
	label = labels[col]
	up := col%2 == 0
	if col == 4 && row >= 2 {
		label = "Millar, baja"
		up = false
	}
	n = nums[col][row]
	return label, n, directedRound(n, places[col], up), true
}

func directedRound(n, place int, up bool) int {
	if place <= 1 || n%place == 0 {
		return n
	}
	base := n / place * place
	if up {
		return base + place
	}
	return base
}

func addFigureGrid(add func(rectMm, string, string, string, string), g sheetGeom, originX float64, shapes, images []int) {
	for row := 0; row < g.rows; row++ {
		for col := 0; col < g.cols; col++ {
			i := row*g.cols + col
			box := g.cell(originX, col, row)
			if i < len(shapes) {
				addNamed(add, box, "Nombre de la figura", figureName(shapes[i]), "El nombre no es el de la figura.")
				continue
			}
			sceneAt := i - len(shapes)
			if images != nil && sceneAt < len(images) {
				addNamed(add, box, "Nombre del objeto", sceneObjectName(images[sceneAt]), "El nombre no es el del objeto.")
				continue
			}
			add(box, "Nombre", "", "", "")
		}
	}
}

func addNamed(add func(rectMm, string, string, string, string), box rectMm, prompt, name, miss string) {
	if name == "" {
		add(box, prompt, "", "", "")
		return
	}
	add(box, prompt, name, "name", miss)
}

func figureName(id int) string {
	if id >= 0 && id < len(figureCaptions) {
		return figureCaptions[id].name
	}
	return ""
}

func sceneObjectName(id int) string {
	if id >= 0 && id < len(sceneObjectNames) {
		return sceneObjectNames[id]
	}
	return ""
}

// sceneObjectNames follows the art pack order of sceneFigs.
var sceneObjectNames = []string{
	"Reloj", "Ojo", "Sol", "Ventana", "Teléfono", "Señal",
	"Pino", "Velero", "Escuadra", "Cometa", "Bandera", "Maceta",
	"Rampa", "Peonza", "Casa", "Panal", "Medalla", "Stop",
	"Placa", "Paraguas", "Pizza", "Dona", "Varita", "Botiquín",
	"Dado", "Libro", "Globo", "Tazón", "Lata", "Helado", "Vaso",
	"Pirámide", "Carpa", "Tienda", "Torre", "Lápiz", "Gema",
	"Templo", "Circo", "Salvavidas",
}

func drawRoundCell(c *canvas, cell rectMm, label string, n int) {
	c.text(label, cell.X, cell.Top+0.3, cell.W, cell.H*0.28, 6.5, false)
	c.text(strconv.Itoa(n), cell.X, cell.Top+cell.H*0.28, cell.W, cell.H*0.34, 11, false)
	y := cell.Top + cell.H*0.78
	c.sharpStroke(0.25)
	c.seg(pt{cell.X + 2, y}, pt{cell.X + cell.W - 2, y})
}

func samplePractice(seed int64, divN int) (table, mult, short, div []Factors) {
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
	div = twoDigitDivisions(rng, divN)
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
