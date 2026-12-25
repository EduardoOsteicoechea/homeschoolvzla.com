package pdf

import (
	"encoding/base64"
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"strings"

	_ "embed"
)

//go:embed classsrc/d54/fondo-opera.jpg
var day54Opera []byte

//go:embed classsrc/d54/fondo-rueda.jpg
var day54Wheel []byte

//go:embed classsrc/d54/fondo-edificio.jpg
var day54Building []byte

//go:embed classsrc/d58/farola-gaudi.jpg
var day58Lamp []byte

const (
	mathTop        = 14.0
	mathBottom     = 206.0
	mathStep       = 4.0
	mathSub        = 29.85
	mathSubW       = 28.0
	gridN          = 8
	mathCell       = 3.0
	mathOriginX    = 6.0
	mathOriginY    = 6.0
	mathSquareCols = 89
	mathSquareRows = 68
	// mathGridRow is the first grid row. Row 1, just under the header, stays blank.
	mathGridRow = 2
	// 0.5 px at 96 dpi, in the sheet's millimetres.
	mathGridStroke = 0.13
)

func (f *unitFlow) put(kind string, x, y, w, h float64, body string) SheetUnit {
	return SheetUnit{
		ID:    f.nextID(kind),
		Kind:  kind,
		Sheet: len(f.pages),
		X:     snapMm(x),
		Y:     snapMm(y),
		W:     snapMm(w),
		H:     snapMm(h),
		Rev:   1,
		SVG:   unitSVG(w, h, body),
	}
}

func (f *unitFlow) mathW() float64 {
	return snapMm(f.cols[0][1] - f.cols[0][0])
}

func mathSquareDay(day int) bool {
	return (day >= 54 && day <= 58) || (day >= 61 && day <= 63)
}

func (f *unitFlow) attachMathPractice() {
	if mathSquareDay(f.day) {
		units, regions := f.mathSquareSheet()
		f.pages = [][]SheetUnit{units}
		f.regions = [][]HomeworkRegion{regions}
		f.kinds = []string{"actividad"}
		return
	}
	for _, unit := range f.mathShapes() {
		f.pages[0] = append(f.pages[0], unit)
	}
	f.pages = append(f.pages, nil)
	f.regions = append(f.regions, nil)
	f.kinds = append(f.kinds, "actividad")
	units, regions := f.mathPractice()
	last := len(f.pages) - 1
	f.pages[last] = units
	f.regions[last] = regions
}

func (f *unitFlow) mathPractice() ([]SheetUnit, []HomeworkRegion) {
	if mathSquareDay(f.day) {
		return f.mathSquareSheet()
	}
	var units []SheetUnit
	var regions []HomeworkRegion
	mults, left, thirds, fourths := f.practiceNumbers()
	const multH = 6 * mathStep
	pitch := (mathBottom - mathTop - multH) / 4
	fourthY := mathTop + 3*pitch
	facts, factRegions := f.tableColumn(fourthY)
	units = append(units, facts...)
	regions = append(regions, factRegions...)
	slot := (mathBottom - mathTop) / float64(len(mults))
	for i, item := range mults {
		unit, region := f.placeSquared(1, mathTop+float64(i)*slot, slot, "multiplicacion", item[0], item[1], multGrid)
		units = append(units, unit)
		regions = append(regions, region)
	}
	leftSlot := (mathBottom - fourthY) / float64(len(left))
	for i, item := range left {
		unit, region := f.placeSquared(0, fourthY+float64(i)*leftSlot, leftSlot, "multiplicacion", item[0], item[1], multGrid)
		units = append(units, unit)
		regions = append(regions, region)
	}
	thirdSlot := (mathBottom - mathTop) / float64(len(thirds))
	for i, item := range thirds {
		unit, region := f.placeSquared(2, mathTop+float64(i)*thirdSlot, thirdSlot, "division", item[0], item[1], divGrid)
		units = append(units, unit)
		regions = append(regions, region)
	}
	fourthSlot := (mathBottom - mathTop) / float64(len(fourths))
	for i, item := range fourths {
		unit, region := f.placeSquared(3, mathTop+float64(i)*fourthSlot, fourthSlot, "division", item[0], item[1], divGrid)
		units = append(units, unit)
		regions = append(regions, region)
	}
	return units, regions
}

func (f *unitFlow) practiceNumbers() (mults, left, thirds, fourths [][2]int) {
	switch f.day {
	case 51:
		return [][2]int{{1324, 121}, {2506, 112}, {3102, 203}, {1520, 211}, {2231, 122}},
			[][2]int{{4123, 111}, {3314, 121}},
			[][2]int{{864, 6}, {735, 5}, {612, 3}, {948, 4}},
			[][2]int{{4812, 6}, {3609, 3}, {5076, 6}}
	case 52:
		return [][2]int{{2143, 112}, {1608, 203}, {3412, 121}, {2504, 212}, {1320, 311}},
			[][2]int{{4216, 112}, {3108, 211}},
			[][2]int{{756, 6}, {845, 5}, {936, 4}, {824, 4}},
			[][2]int{{5418, 6}, {4806, 3}, {3618, 6}}
	case 53:
		return [][2]int{{1532, 213}, {2408, 122}, {3215, 112}, {4102, 203}, {1624, 121}},
			[][2]int{{3512, 111}, {2406, 212}},
			[][2]int{{972, 6}, {615, 5}, {848, 4}, {723, 3}},
			[][2]int{{4218, 6}, {5106, 3}, {4812, 6}}
	case 54:
		return [][2]int{{2314, 121}, {1602, 312}, {3405, 112}, {2510, 203}, {1423, 122}},
			[][2]int{{4012, 121}, {3204, 112}},
			[][2]int{{648, 6}, {925, 5}, {736, 4}, {519, 3}},
			[][2]int{{3612, 6}, {4509, 3}, {5082, 6}}
	case 55:
		return [][2]int{{1246, 213}, {3104, 122}, {2415, 112}, {1608, 203}, {3520, 121}},
			[][2]int{{4312, 111}, {2508, 212}},
			[][2]int{{534, 6}, {815, 5}, {624, 4}, {936, 3}},
			[][2]int{{4818, 6}, {2706, 3}, {3612, 6}}
	default:
		return [][2]int{{1234, 121}, {2405, 112}, {3012, 203}, {1420, 314}, {2130, 122}},
			[][2]int{{4013, 111}, {3214, 112}},
			[][2]int{{735, 5}, {612, 3}, {948, 4}, {864, 4}},
			[][2]int{{4824, 6}, {3612, 3}, {5082, 6}}
	}
}

func practiceBox(unit SheetUnit, promptH float64, exercise string, a, b int) HomeworkRegion {
	inkX, inkY, inkW, inkH := unit.X, unit.Y, unit.W, unit.H
	if exercise == "tabla" {
		inkX = snapMm(unit.X + unit.W*0.55)
		inkW = snapMm(unit.W * 0.45)
	}
	return HomeworkRegion{
		ID: unit.ID, X: unit.X, Y: unit.Y, W: unit.W, H: unit.H,
		PromptH:  snapMm(promptH),
		InkX:     snapMm(inkX),
		InkY:     snapMm(inkY),
		InkW:     snapMm(inkW),
		InkH:     snapMm(inkH),
		Exercise: exercise,
		A:        a,
		B:        b,
	}
}

func (f *unitFlow) placeSquared(col int, y, slot float64, exercise string, a, b int, draw func(int, int, float64) string) (SheetUnit, HomeworkRegion) {
	room := slot - 1.5
	if room < 18 {
		room = slot
	}
	limit := math.Min(f.mathW()-0.4, room)
	cell, side := fitSquare(limit, gridN)
	x := snapMm(f.cols[col][0] + f.mathW() - side)
	unit := f.put("question", x, y, side, side, draw(a, b, cell))
	return unit, practiceBox(unit, side, exercise, a, b)
}

func fitSquare(limit float64, n int) (cell, side float64) {
	if limit < 16 {
		limit = 16
	}
	cell = snapMm(limit / float64(n))
	for cell > unitQuantum && float64(n)*cell > limit+0.001 {
		cell = snapMm(cell - unitQuantum)
	}
	side = snapMm(float64(n) * cell)
	return cell, side
}

func multGrid(a, b int, cell float64) string {
	var body strings.Builder
	squarePaper(&body, cell, gridN)
	writeRight(&body, a, 1, gridN-1, cell)
	writeRight(&body, b, 2, gridN-1, cell)
	width := len(strconv.Itoa(a))
	if places := len(strconv.Itoa(b)); places > width {
		width = places
	}
	cellLabel(&body, gridN-1-width, 2, cell, "×")
	gridRule(&body, 3, cell)
	gridRule(&body, 6, cell)
	return body.String()
}

func divGrid(dividend, divisor int, cell float64) string {
	var body strings.Builder
	squarePaper(&body, cell, gridN)
	text := strconv.Itoa(dividend)
	for i := 0; i < len(text); i++ {
		cellLabel(&body, i, 1, cell, text[i:i+1])
	}
	barX := snapMm(float64(len(text)) * cell)
	side := snapMm(float64(gridN) * cell)
	barY := snapMm(cell)
	fmt.Fprintf(&body, `<line x1="%.2f" y1="0.25" x2="%.2f" y2="%.2f" stroke="#111111" stroke-width="0.40"/>`, barX, barX, snapMm(4*cell))
	fmt.Fprintf(&body, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#111111" stroke-width="0.40"/>`, barX, barY, side-0.25, barY)
	cellLabel(&body, len(text), 1, cell, strconv.Itoa(divisor))
	return body.String()
}

func squarePaper(b *strings.Builder, cell float64, n int) {
	side := snapMm(float64(n) * cell)
	fmt.Fprintf(b, `<rect x="0" y="0" width="%.2f" height="%.2f" fill="#ffffff"/>`, side, side)
	for i := 1; i < n; i++ {
		p := snapMm(float64(i) * cell)
		fmt.Fprintf(b, `<line x1="%.2f" y1="0" x2="%.2f" y2="%.2f" stroke="#c6c6c6" stroke-width="0.18"/>`, p, p, side)
		fmt.Fprintf(b, `<line x1="0" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#c6c6c6" stroke-width="0.18"/>`, p, side, p)
	}
	fmt.Fprintf(b, `<rect x="0.15" y="0.15" width="%.2f" height="%.2f" fill="none" stroke="#b0b0b0" stroke-width="0.30"/>`, side-0.30, side-0.30)
}

func writeRight(b *strings.Builder, n, row, lastCol int, cell float64) {
	text := strconv.Itoa(n)
	for i := 0; i < len(text); i++ {
		cellLabel(b, lastCol-(len(text)-1-i), row, cell, text[i:i+1])
	}
}

func cellLabel(b *strings.Builder, col, row int, cell float64, s string) {
	x := snapMm((float64(col) + 0.5) * cell)
	y := snapMm((float64(row) + 0.72) * cell)
	size := snapMm(cell * 0.52)
	if size > 3.2 {
		size = 3.2
	}
	if size < 2 {
		size = 2
	}
	fmt.Fprintf(b, `<text x="%.2f" y="%.2f" text-anchor="middle" font-size="%.2f" font-family="Helvetica, Arial, sans-serif" fill="#111111">%s</text>`, x, y, size, xmlText(s))
}

func gridRule(b *strings.Builder, row int, cell float64) {
	y := snapMm(float64(row) * cell)
	side := snapMm(float64(gridN) * cell)
	fmt.Fprintf(b, `<line x1="0.30" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#111111" stroke-width="0.35"/>`, y, side-0.30, y)
}

func mathAt(col, row int) (float64, float64) {
	return snapMm(mathOriginX + float64(col)*mathCell), snapMm(mathOriginY + float64(row)*mathCell)
}

func (f *unitFlow) squareMultiplications() (byThree, byFour [][2]int) {
	switch f.day {
	case 56:
		return [][2]int{{4126, 121}, {5234, 112}, {6108, 203}, {1840, 122}, {2510, 213}, {3405, 111}, {4620, 122}, {5312, 203}, {6084, 311}},
			[][2]int{{4281, 1213}, {5102, 1124}, {6423, 2031}, {2510, 1212}, {1602, 3121}, {3405, 1123}, {5734, 1211}, {6204, 1022}}
	case 57:
		return nil,
			[][2]int{{4512, 4123}, {5306, 4212}, {6124, 4301}, {5813, 4502}}
	case 58:
		return [][2]int{{4612, 121}, {5520, 203}, {6304, 112}, {1420, 311}, {2735, 122}, {3012, 213}, {4908, 111}, {5146, 212}, {6702, 121}},
			[][2]int{{4128, 1213}, {5034, 1124}, {6215, 2031}, {1846, 1212}, {2508, 3121}, {3204, 1123}, {5624, 1211}, {6082, 1022}}
	case 61:
		return [][2]int{{4712, 132}, {5208, 213}, {6340, 121}, {1835, 312}, {2640, 122}, {3155, 203}, {4820, 111}, {5064, 212}, {6418, 131}},
			[][2]int{{4712, 4231}, {5208, 4310}, {6340, 4125}, {1835, 4212}, {2640, 3121}, {3155, 1323}, {5821, 4402}, {6104, 1213}}
	case 62:
		return [][2]int{{4830, 141}, {5412, 223}, {6255, 132}, {1742, 321}, {2751, 212}, {3284, 113}, {4936, 121}, {5188, 203}, {6520, 142}},
			[][2]int{{4830, 4215}, {5412, 4320}, {6255, 4108}, {1742, 4311}, {2751, 3221}, {3284, 1432}, {5904, 4511}, {6218, 1324}}
	case 63:
		return [][2]int{{4608, 122}, {5316, 231}, {6180, 143}, {1654, 312}, {2860, 221}, {3392, 132}, {4715, 113}, {5270, 204}, {6432, 151}},
			[][2]int{{4608, 4120}, {5316, 4233}, {6180, 4012}, {1654, 4410}, {2860, 3321}, {3392, 1542}, {5742, 4305}, {6326, 1435}}
	default:
		return [][2]int{{4012, 121}, {3204, 112}, {2314, 203}, {1602, 312}, {2510, 122}, {1423, 213}, {3405, 111}, {2104, 203}, {1320, 311}},
			[][2]int{{2341, 1213}, {3102, 1124}, {1423, 2031}, {2510, 1212}, {1602, 3121}, {4012, 1123}, {3204, 1211}, {2134, 1022}}
	}
}

func (f *unitFlow) mathSquareSheet() ([]SheetUnit, []HomeworkRegion) {
	if f.day == 58 {
		return f.mathDay58Sheet()
	}
	var body strings.Builder
	paintFigureGrounds(&body)
	byThree, byFour := f.squareMultiplications()
	byOne, byTwo := f.squareDivisions()
	paintAnswerGreen(&body, len(byThree), len(byFour), len(byOne), len(byTwo))
	paintSquareLattice(&body)
	paintFigureGrid(&body)
	var regions []HomeworkRegion
	facts := f.shuffledFacts()
	for i, fact := range facts[:33] {
		row := mathGridRow + i*2
		paintTableFact(&body, 0, row, fact[0], fact[1])
		regions = append(regions, f.squareRegion(0, row, 9, 1, 6, row, 3, 1, "tabla", fact[0], fact[1]))
	}
	regions = append(regions, f.paintRounding(&body)...)
	for i, item := range byThree {
		regions = append(regions, f.paintProduct(&body, 23, mathGridRow+i*7, 7, item[0], item[1], 3))
	}
	for i, item := range byFour {
		regions = append(regions, f.paintProduct(&body, 31, mathGridRow+i*8, 12, item[0], item[1], 4))
	}
	for i, item := range byOne {
		regions = append(regions, f.paintDivision(&body, 47, mathGridRow+i*8, 9, item[0], item[1]))
	}
	for i, item := range byTwo {
		regions = append(regions, f.paintDivision(&body, 57, mathGridRow+i*8, 9, item[0], item[1]))
	}
	regions = append(regions, f.paintFigureBlocks(&body)...)
	return []SheetUnit{f.put("grid", 0, 0, unitPageW, unitPageH, body.String())}, regions
}

// mathColumnGaps are the blank columns between the four sheet columns, plus
// the blank cell that splits each of the first three columns. No grid there.
var mathColumnGaps = []int{9, 19, 20, 21, 22, 30, 43, 44, 45, 46, 56, 66, 67, 68, 69}

func paintFigureGrounds(b *strings.Builder) {
	photos := [][]byte{day54Opera, day54Wheel, day54Building}
	const blockH = 16
	const stride = blockH + 5
	for i, raw := range photos {
		row := mathGridRow + i*stride
		x, y := mathAt(70, row)
		w := snapMm(19 * mathCell)
		h := snapMm(float64(blockH) * mathCell)
		fmt.Fprintf(b, `<image x="%.2f" y="%.2f" width="%.2f" height="%.2f" preserveAspectRatio="xMidYMid slice" href="data:image/jpeg;base64,%s"/>`,
			x, y, w, h, base64.StdEncoding.EncodeToString(raw))
		fmt.Fprintf(b, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="#ffffff" opacity="0.02"/>`, x, y, w, h)
	}
}

func paintFigureGrid(b *strings.Builder) {
	const blockH = 16
	const stride = blockH + 5
	for i := 0; i < 3; i++ {
		row := mathGridRow + i*stride
		x0, y0 := mathAt(70, row)
		x1, _ := mathAt(89, 0)
		_, y1 := mathAt(0, row+blockH)
		for c := 70; c <= 89; c++ {
			x, _ := mathAt(c, 0)
			fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#ffffff" stroke-width="%.2f" opacity="0.55"/>`, x, y0, x, y1, mathGridStroke)
		}
		for r := row; r <= row+blockH; r++ {
			_, y := mathAt(0, r)
			fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#ffffff" stroke-width="%.2f" opacity="0.55"/>`, x0, y, x1, y, mathGridStroke)
		}
	}
}

func (f *unitFlow) squareDivisions() (byOne, byTwo [][2]int) {
	if f.day == 57 {
		return nil, [][2]int{{4512, 12}, {5304, 24}, {6120, 30}, {5824, 32}}
	}
	if f.day == 61 {
		return [][2]int{{3724, 7}, {4620, 5}, {5184, 6}, {4935, 7}, {3710, 5}, {5166, 6}, {4928, 7}, {5530, 5}},
			[][2]int{{3724, 14}, {4620, 22}, {4968, 18}, {3712, 16}, {5166, 14}, {4928, 16}, {5536, 16}, {7462, 26}}
	}
	if f.day == 62 {
		return [][2]int{{3843, 7}, {4715, 5}, {5292, 6}, {5040, 7}, {3825, 5}, {5274, 6}, {5033, 7}, {5645, 5}},
			[][2]int{{3843, 21}, {4715, 23}, {5076, 18}, {3824, 16}, {5274, 14}, {5032, 17}, {5648, 16}, {7575, 25}}
	}
	if f.day == 63 {
		return [][2]int{{3955, 7}, {4820, 5}, {5406, 6}, {5152, 7}, {3940, 5}, {5382, 6}, {5145, 7}, {5760, 5}},
			[][2]int{{3955, 15}, {4820, 20}, {5184, 18}, {3936, 16}, {5382, 13}, {5145, 15}, {5760, 16}, {7680, 24}}
	}
	return [][2]int{{3612, 6}, {4509, 3}, {5082, 6}, {4824, 6}, {3609, 3}, {5076, 6}, {4812, 6}, {5418, 6}},
		[][2]int{{3612, 12}, {4500, 25}, {4848, 12}, {3600, 16}, {5076, 12}, {4816, 16}, {5424, 16}, {7350, 25}}
}

func paintAnswerGreen(b *strings.Builder, byThree, byFour, byOne, byTwo int) {
	for i := 0; i < 33; i++ {
		fillCells(b, 6, mathGridRow+i*2, 3, 1)
	}
	for i := 0; i < byThree; i++ {
		fillCells(b, 23, mathGridRow+i*7+2, 7, 4)
	}
	for i := 0; i < byFour; i++ {
		fillCells(b, 31, mathGridRow+i*8+2, 12, 5)
	}
	for i := 0; i < byOne; i++ {
		fillDivisionGreen(b, 47, mathGridRow+i*8, 9)
	}
	for i := 0; i < byTwo; i++ {
		fillDivisionGreen(b, 57, mathGridRow+i*8, 9)
	}
	for _, item := range roundingSlots() {
		fillCells(b, 13, item.answer, 6, 1)
	}
}

func fillDivisionGreen(b *strings.Builder, col, row, cols int) {
	fillCells(b, col, row+1, cols, 1)
	fillCells(b, col, row+2, cols, 6)
}

func fillCells(b *strings.Builder, col, row, cols, rows int) {
	x, y := mathAt(col, row)
	fmt.Fprintf(b, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="#f0f8f0"/>`,
		x, y, snapMm(float64(cols)*mathCell), snapMm(float64(rows)*mathCell))
}

func mathGapsFor(day int) []int {
	if day == 58 {
		return []int{43, 44, 45, 46, 66, 67, 68, 69}
	}
	return mathColumnGaps
}

func paintSquareLattice(b *strings.Builder) {
	paintSquareLatticeDay(b, 0)
}

func paintSquareLatticeDay(b *strings.Builder, day int) {
	_, yTop := mathAt(0, mathGridRow)
	_, yBot := mathAt(0, mathSquareRows)
	gap := map[int]bool{}
	for _, c := range mathGapsFor(day) {
		gap[c] = true
	}
	for c := 0; c <= mathSquareCols; c++ {
		leftGap := c > 0 && gap[c-1]
		rightGap := c < mathSquareCols && gap[c]
		if leftGap && rightGap {
			continue
		}
		x, _ := mathAt(c, 0)
		fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#f0f0f0" stroke-width="%.2f"/>`, x, yTop, x, yBot, mathGridStroke)
	}
	for r := mathGridRow; r <= mathSquareRows; r++ {
		_, y := mathAt(0, r)
		c := 0
		for c < mathSquareCols {
			if gap[c] {
				c++
				continue
			}
			start := c
			for c < mathSquareCols && !gap[c] {
				c++
			}
			x0, _ := mathAt(start, 0)
			x1, _ := mathAt(c, 0)
			fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#f0f0f0" stroke-width="%.2f"/>`, x0, y, x1, y, mathGridStroke)
		}
	}
}

func (f *unitFlow) squareRegion(col, row, cols, rows, inkCol, inkRow, inkCols, inkRows int, exercise string, a, b int) HomeworkRegion {
	x, y := mathAt(col, row)
	ix, iy := mathAt(inkCol, inkRow)
	h := snapMm(float64(rows) * mathCell)
	return HomeworkRegion{
		ID: f.nextID("question"), X: x, Y: y,
		W: snapMm(float64(cols) * mathCell), H: h,
		PromptH: h,
		InkX:    ix, InkY: iy,
		InkW:     snapMm(float64(inkCols) * mathCell),
		InkH:     snapMm(float64(inkRows) * mathCell),
		Exercise: exercise, A: a, B: b,
	}
}

func paintTableFact(b *strings.Builder, col, row, a, n int) {
	writeRightAt(b, a, row, col+1)
	squareLabel(b, col+2, row, "×")
	writeRightAt(b, n, row, col+4)
	squareLabel(b, col+5, row, "=")
}

func (f *unitFlow) paintProduct(b *strings.Builder, col, row, cols, a, n, partials int) HomeworkRegion {
	last := col + cols - 1
	writeRightAt(b, a, row, last)
	writeRightAt(b, n, row+1, last)
	width := len(strconv.Itoa(a))
	if places := len(strconv.Itoa(n)); places > width {
		width = places
	}
	squareLabel(b, last-width, row+1, "×")
	squareRule(b, col, row+2, cols)
	squareRule(b, col, row+2+partials, cols)
	height := 3 + partials
	return f.squareRegion(col, row, cols, height, col, row, cols, height, "multiplicacion", a, n)
}

func (f *unitFlow) paintDivision(b *strings.Builder, col, row, cols, dividend, divisor int) HomeworkRegion {
	text := strconv.Itoa(dividend)
	for i := 0; i < len(text); i++ {
		squareLabel(b, col+i, row, text[i:i+1])
	}
	barCol := col + len(text)
	divText := strconv.Itoa(divisor)
	for i := 0; i < len(divText); i++ {
		squareLabel(b, barCol+i, row, divText[i:i+1])
	}
	barX, _ := mathAt(barCol, 0)
	_, top := mathAt(0, row)
	_, lineY := mathAt(0, row+1)
	bot := snapMm(lineY + mathCell)
	right, _ := mathAt(col+cols, 0)
	fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#111111" stroke-width="0.40"/>`, barX, top, barX, bot)
	fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#111111" stroke-width="0.40"/>`, barX, lineY, right-0.25, lineY)
	return f.squareRegion(col, row, cols, 8, col, row, cols, 8, "division", dividend, divisor)
}

type roundingSlot struct {
	mode, place, label, number, answer int
	name                               string
}

func roundingSlots() []roundingSlot {
	modes := []string{"aproximada", "baja", "alza"}
	places := []string{"unidad", "decena", "centena", "unidad de mil", "decena de mil", "centena de mil"}
	var out []roundingSlot
	row := mathGridRow
	for mode, word := range modes {
		for place, name := range places {
			out = append(out, roundingSlot{
				mode: mode, place: place,
				label: row, number: row + 1, answer: row + 2,
				name: name + " " + word,
			})
			row += 3
		}
	}
	return out
}

func (f *unitFlow) paintRounding(b *strings.Builder) []HomeworkRegion {
	const number = 348219
	var regions []HomeworkRegion
	for _, item := range roundingSlots() {
		squareTextSize(b, 10, item.label, item.name, 1.55)
		writeRightAt(b, number, item.number, 18)
		regions = append(regions, f.squareRegion(10, item.label, 9, 3, 13, item.answer, 6, 1, "redondeo", number, (item.mode+1)*10+(item.place+1)))
	}
	return regions
}

func (f *unitFlow) paintFigureBlocks(b *strings.Builder) []HomeworkRegion {
	var regions []HomeworkRegion
	const blockH = 16
	const writeH = 5
	const stride = blockH + writeH
	for i := 0; i < 3; i++ {
		row := mathGridRow + i*stride
		regions = append(regions, f.squareRegion(70, row, 19, blockH+writeH, 70, row, 19, blockH+writeH, "figura", i+1, writeH))
	}
	_ = b
	return regions
}

func squareText(b *strings.Builder, col, row int, s string) {
	squareTextSize(b, col, row, s, 2.10)
}

func squareTextSize(b *strings.Builder, col, row int, s string, size float64) {
	x, y := mathAt(col, row)
	fmt.Fprintf(b, `<text x="%.2f" y="%.2f" font-size="%.2f" font-family="Helvetica, Arial, sans-serif" fill="#111111">%s</text>`,
		x+0.25, y+2.20, size, xmlText(s))
}

func writeRightAt(b *strings.Builder, n, row, lastCol int) {
	text := strconv.Itoa(n)
	for i := 0; i < len(text); i++ {
		squareLabel(b, lastCol-(len(text)-1-i), row, text[i:i+1])
	}
}

func squareLabel(b *strings.Builder, col, row int, s string) {
	x, y := mathAt(col, row)
	fmt.Fprintf(b, `<text x="%.2f" y="%.2f" text-anchor="middle" font-size="2.40" font-family="Helvetica, Arial, sans-serif" fill="#111111">%s</text>`,
		x+mathCell*0.5, y+2.35, xmlText(s))
}

func squareRule(b *strings.Builder, col, row, cols int) {
	x0, y := mathAt(col, row)
	x1, _ := mathAt(col+cols, 0)
	fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#111111" stroke-width="0.35"/>`, x0+0.2, y, x1-0.2, y)
}

func (f *unitFlow) shuffledFacts() [][2]int {
	facts := make([][2]int, 0, 84)
	for n := 6; n <= 12; n++ {
		for k := 1; k <= 12; k++ {
			facts = append(facts, [2]int{n, k})
		}
	}
	seed := int64(49)
	if f.day == 55 {
		seed = 54
	} else if (f.day >= 51 && f.day <= 58) || (f.day >= 61 && f.day <= 63) {
		seed = int64(f.day)
	}
	r := rand.New(rand.NewSource(seed))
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
	return facts
}

func (f *unitFlow) tableColumn(bottomY float64) ([]SheetUnit, []HomeworkRegion) {
	facts := f.shuffledFacts()
	h := bottomY - mathTop - 2
	const line = 5.0
	rows := int((h - 2.75) / line)
	if rows > len(facts)/2 {
		rows = len(facts) / 2
	}
	var units []SheetUnit
	var regions []HomeworkRegion
	for side := 0; side < 2; side++ {
		chunk := facts[side*rows : (side+1)*rows]
		x := f.cols[0][0] + float64(side)*mathSub
		for i, fact := range chunk {
			var b strings.Builder
			fmt.Fprintf(&b, `<text x="0.40" y="2.75" font-size="3.00" font-weight="400" font-family="Helvetica, Arial, sans-serif">%d × %d =</text>`, fact[0], fact[1])
			if i+1 < len(chunk) {
				fmt.Fprintf(&b, `<line x1="0.40" y1="4.00" x2="27.40" y2="4.00" stroke="#000" stroke-width="0.30"/>`)
			}
			unit := f.put("question", x, mathTop+float64(i)*line, mathSubW, line, b.String())
			units = append(units, unit)
			regions = append(regions, practiceBox(unit, 4.5, "tabla", fact[0], fact[1]))
		}
	}
	return units, regions
}

func (f *unitFlow) mathShapes() []SheetUnit {
	grid := [6]string{
		"BHXBST",
		"RXRPCP",
		"CHOTAX",
		"SOPXTS",
		"XRTAXT",
		"HOBTAC",
	}
	var out []SheetUnit
	for row := 0; row < len(grid); row++ {
		for sub := 0; sub < 6; sub++ {
			col := 1 + sub/2
			y := mathTop + float64(row)*31
			x := f.cols[col][0] + float64(sub%2)*mathSub
			out = append(out, f.put("question", x, y, mathSubW, 30, mathShape(grid[row][sub])))
		}
	}
	return out
}

func mathShape(mark byte) string {
	switch mark {
	case 'H':
		return `<polygon points="13,2 25,12 25,27 1,27 1,12" fill="none" stroke="#000" stroke-width="0.30"/>`
	case 'P':
		return `<polygon points="13,2 25,10 21,27 5,27 1,10" fill="none" stroke="#000" stroke-width="0.30"/>`
	case 'S':
		return `<polygon points="4,5 24,5 24,25 4,25" fill="none" stroke="#000" stroke-width="0.30"/>`
	case 'R':
		return `<polygon points="1,8 27,8 27,22 1,22" fill="none" stroke="#000" stroke-width="0.30"/>`
	case 'T':
		return `<polygon points="13,2 26,26 0,26" fill="none" stroke="#000" stroke-width="0.30"/>`
	case 'X':
		return `<polygon points="13,1 25,8 25,20 13,27 1,20 1,8" fill="none" stroke="#000" stroke-width="0.30"/>`
	case 'C':
		return `<circle cx="13" cy="14" r="10" fill="none" stroke="#000" stroke-width="0.30"/>`
	case 'O':
		return mathOval()
	case 'A':
		return `<polyline points="4,26 4,6 24,6 24,16" fill="none" stroke="#000" stroke-width="0.90"/>`
	default:
		return `<polyline points="4,6 24,6 24,26 12,26" fill="none" stroke="#000" stroke-width="0.90"/>`
	}
}

func mathOval() string {
	var b strings.Builder
	b.WriteString(`<polygon points="`)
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

func (f *unitFlow) mathDay58Sheet() ([]SheetUnit, []HomeworkRegion) {
	var body strings.Builder
	paintSquareLatticeDay(&body, 58)
	paintDay58Lamp(&body)
	var regions []HomeworkRegion
	facts := f.shuffledFacts()
	for i, fact := range facts[:16] {
		row := mathGridRow + i*2
		fillCells(&body, 53, row, 3, 1)
		paintTableFact(&body, 47, row, fact[0], fact[1])
		regions = append(regions, f.squareRegion(47, row, 9, 1, 53, row, 3, 1, "tabla", fact[0], fact[1]))
	}
	regions = append(regions, f.paintDay58Rounding(&body)...)
	mults := [][2]int{{6234, 6108}, {6412, 6205}, {6708, 6314}, {6851, 6420}}
	for i, item := range mults {
		row := mathGridRow + i*8
		fillCells(&body, 70, row+2, 12, 5)
		regions = append(regions, f.paintProduct(&body, 70, row, 12, item[0], item[1], 4))
	}
	divs := [][2]int{{68420, 11}, {73515, 15}, {81216, 24}, {90123, 33}}
	for i, item := range divs {
		row := 36 + i*8
		fillDivisionGreen(&body, 70, row, 12)
		regions = append(regions, f.paintDivision(&body, 70, row, 12, item[0], item[1]))
	}
	squareTextSize(&body, 0, 56, "Marca con línea roja discontinua cada círculo y cada esfera, según se ven.", 1.45)
	regions = append(regions, f.squareRegion(0, mathGridRow, 43, 55, 0, mathGridRow, 43, 53, "figura", 4, 0))
	fillCells(&body, 0, 57, 43, 10)
	regions = append(regions, f.squareRegion(0, 57, 43, 10, 0, 57, 43, 10, "propiedad", 5, 10))
	return []SheetUnit{f.put("grid", 0, 0, unitPageW, unitPageH, body.String())}, regions
}

func paintDay58Lamp(b *strings.Builder) {
	x, y := mathAt(0, mathGridRow)
	w := snapMm(43 * mathCell)
	h := snapMm(53 * mathCell)
	fmt.Fprintf(b, `<image x="%.2f" y="%.2f" width="%.2f" height="%.2f" preserveAspectRatio="xMidYMid meet" href="data:image/jpeg;base64,%s"/>`,
		x, y, w, h, base64.StdEncoding.EncodeToString(day58Lamp))
	squareTextSize(b, 0, 55, "Selbymay, trabajo propio, CC BY-SA 3.0, Wikimedia Commons", 1.35)
}

func (f *unitFlow) paintDay58Rounding(b *strings.Builder) []HomeworkRegion {
	const number = 348219
	var regions []HomeworkRegion
	slots := roundingSlots()
	row := 36
	for i := 0; i < 10 && i < len(slots); i++ {
		item := slots[i]
		fillCells(b, 60, row+2, 6, 1)
		squareTextSize(b, 47, row, item.name, 1.55)
		writeRightAt(b, number, row+1, 65)
		regions = append(regions, f.squareRegion(47, row, 19, 3, 60, row+2, 6, 1, "redondeo", number, (item.mode+1)*10+(item.place+1)))
		row += 3
	}
	return regions
}
