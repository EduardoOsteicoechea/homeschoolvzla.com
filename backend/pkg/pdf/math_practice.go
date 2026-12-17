package pdf

import (
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"strings"
)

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

func (f *unitFlow) attachMathPractice() {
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
	if f.day == 54 {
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

func (f *unitFlow) mathSquareSheet() ([]SheetUnit, []HomeworkRegion) {
	mults, left, thirds, fourths := f.practiceNumbers()
	var body strings.Builder
	paintSquareLattice(&body)
	var regions []HomeworkRegion
	facts := f.shuffledFacts()
	const tableRows = 24
	const tableCols = 10
	// One blank grid row between table facts. The two lists sit in the
	// first two sheet columns, clear of the gray gutters.
	tableCol := [2]int{0, 23}
	for side := 0; side < 2; side++ {
		chunk := facts[side*tableRows : (side+1)*tableRows]
		col := tableCol[side]
		for i, fact := range chunk {
			row := 1 + i*2
			paintTableFact(&body, col, row, fact[0], fact[1])
			regions = append(regions, f.squareRegion(col, row, tableCols, 1, col+6, row, 4, 1, "tabla", fact[0], fact[1]))
		}
	}
	regions = append(regions, f.paintProduct(&body, 0, 49, left[0][0], left[0][1]))
	regions = append(regions, f.paintProduct(&body, 8, 49, left[1][0], left[1][1]))
	for i, item := range mults {
		regions = append(regions, f.paintProduct(&body, 47, 1+i*8, item[0], item[1]))
	}
	for i, item := range thirds {
		regions = append(regions, f.paintDivision(&body, 70, 1+i*8, 8, item[0], item[1]))
	}
	for i, item := range fourths {
		regions = append(regions, f.paintDivision(&body, 78, 1+i*8, 10, item[0], item[1]))
	}
	return []SheetUnit{f.put("grid", 0, 0, unitPageW, unitPageH, body.String())}, regions
}

// mathColumnGaps are the 12 mm gutters of unitColumns, snapped to the
// 3 mm cells that fall mostly inside each gutter. Four cells, three gutters.
var mathColumnGaps = []int{19, 20, 21, 22, 43, 44, 45, 46, 66, 67, 68, 69}

func paintSquareLattice(b *strings.Builder) {
	x0, yTop := mathAt(0, 1)
	x1, _ := mathAt(mathSquareCols, 0)
	_, yBot := mathAt(0, mathSquareRows)
	gapH := snapMm(yBot - yTop)
	for _, c := range mathColumnGaps {
		x, _ := mathAt(c, 0)
		fmt.Fprintf(b, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="#ddd"/>`, x, yTop, mathCell, gapH)
	}
	for c := 0; c <= mathSquareCols; c++ {
		x, _ := mathAt(c, 0)
		fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#c6c6c6" stroke-width="0.18"/>`, x, yTop, x, yBot)
	}
	for r := 1; r <= mathSquareRows; r++ {
		_, y := mathAt(0, r)
		fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#c6c6c6" stroke-width="0.18"/>`, x0, y, x1, y)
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

func (f *unitFlow) paintProduct(b *strings.Builder, col, row, a, n int) HomeworkRegion {
	writeRightAt(b, a, row+1, col+gridN-1)
	writeRightAt(b, n, row+2, col+gridN-1)
	width := len(strconv.Itoa(a))
	if places := len(strconv.Itoa(n)); places > width {
		width = places
	}
	squareLabel(b, col+gridN-1-width, row+2, "×")
	squareRule(b, col, row+3, gridN)
	squareRule(b, col, row+6, gridN)
	return f.squareRegion(col, row, gridN, gridN, col, row, gridN, gridN, "multiplicacion", a, n)
}

func (f *unitFlow) paintDivision(b *strings.Builder, col, row, cols, dividend, divisor int) HomeworkRegion {
	text := strconv.Itoa(dividend)
	for i := 0; i < len(text); i++ {
		squareLabel(b, col+i, row+1, text[i:i+1])
	}
	barX, _ := mathAt(col+len(text), 0)
	_, top := mathAt(0, row)
	_, mid := mathAt(0, row+1)
	_, bot := mathAt(0, row+4)
	right, _ := mathAt(col+cols, 0)
	fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#111111" stroke-width="0.40"/>`, barX, top+0.25, barX, bot)
	fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#111111" stroke-width="0.40"/>`, barX, mid, right-0.25, mid)
	squareLabel(b, col+len(text), row+1, strconv.Itoa(divisor))
	return f.squareRegion(col, row, cols, gridN, col, row, cols, gridN, "division", dividend, divisor)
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
	if f.day >= 51 && f.day <= 55 {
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
