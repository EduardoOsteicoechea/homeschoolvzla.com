package pdf

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
)

const (
	mathTop    = 14.0
	mathBottom = 206.0
	mathStep   = 4.0
	mathDigit  = 6.0
	mathSub    = 29.85
	mathSubW   = 28.0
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
	var units []SheetUnit
	var regions []HomeworkRegion
	mults := [][2]int{
		{1234, 121}, {2405, 112}, {3012, 203},
		{1420, 314}, {2130, 122},
	}
	const multH = 6 * mathStep
	pitch := (mathBottom - mathTop - multH) / 4
	fourthY := mathTop + 3*pitch
	fifthY := mathTop + 4*pitch
	facts, factRegions := f.tableColumn(fourthY)
	units = append(units, facts...)
	regions = append(regions, factRegions...)
	leftA := f.multUnit(0, 4013, 111, fourthY)
	leftB := f.multUnit(0, 3214, 112, fifthY)
	units = append(units, leftA, leftB)
	regions = append(regions, practiceBox(leftA, 10), practiceBox(leftB, 10))
	for i, item := range mults {
		unit := f.multUnit(1, item[0], item[1], mathTop+float64(i)*pitch)
		units = append(units, unit)
		regions = append(regions, practiceBox(unit, 10))
	}
	thirds := [][2]int{{735, 5}, {612, 3}, {948, 4}, {864, 4}}
	for i, item := range thirds {
		unit := f.longDiv(2, 14+float64(i)*48, 46, item[0], item[1])
		units = append(units, unit)
		regions = append(regions, practiceBox(unit, 12))
	}
	fourths := [][2]int{{4824, 6}, {3612, 3}, {5082, 6}}
	for i, item := range fourths {
		unit := f.longDiv(3, 14+float64(i)*64, 62, item[0], item[1])
		units = append(units, unit)
		regions = append(regions, practiceBox(unit, 12))
	}
	return units, regions
}

func practiceBox(unit SheetUnit, promptH float64) HomeworkRegion {
	return HomeworkRegion{
		ID: unit.ID, X: unit.X, Y: unit.Y, W: unit.W, H: unit.H,
		PromptH: snapMm(promptH),
	}
}

func (f *unitFlow) multUnit(col, a, b int, y float64) SheetUnit {
	var body strings.Builder
	f.writeDigits(&body, a, 4, 0)
	fmt.Fprintf(&body, `<text x="%.2f" y="%.2f" font-size="3.00" font-weight="400" font-family="Helvetica, Arial, sans-serif">×</text>`, f.cellX(3)+1.5, mathRowY(1))
	f.writeDigits(&body, b, 3, 1)
	f.mathRule(&body, 2)
	return f.put("question", f.cols[col][0], y, f.mathW(), 6*mathStep, body.String())
}

func (f *unitFlow) writeDigits(b *strings.Builder, n, places, row int) {
	digits := fmt.Sprintf("%0*d", places, n)
	for i := 0; i < places; i++ {
		place := places - 1 - i
		fmt.Fprintf(b, `<text x="%.2f" y="%.2f" font-size="3.00" font-weight="400" font-family="Helvetica, Arial, sans-serif">%c</text>`,
			f.cellX(place)+1.70, mathRowY(row), digits[i])
	}
}

func (f *unitFlow) cellX(placeFromRight int) float64 {
	return f.mathW() - 1 - float64(placeFromRight+1)*mathDigit
}

func mathRowY(row int) float64 { return float64(row)*mathStep + 2.75 }

func (f *unitFlow) mathRule(b *strings.Builder, afterRow int) {
	y := float64(afterRow) * mathStep
	fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#000" stroke-width="0.30"/>`,
		f.cellX(6), y, f.mathW()-1, y)
}

func (f *unitFlow) tableColumn(bottomY float64) ([]SheetUnit, []HomeworkRegion) {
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
	h := bottomY - mathTop - 2
	rows := int((h - 2.75) / 8)
	if rows > len(facts)/2 {
		rows = len(facts) / 2
	}
	var units []SheetUnit
	var regions []HomeworkRegion
	const line = 8.0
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
			regions = append(regions, practiceBox(unit, 4.5))
		}
	}
	return units, regions
}

func (f *unitFlow) longDiv(col int, y, h float64, dividend, divisor int) SheetUnit {
	body := mathDivision(dividend, divisor, 5, 4, mathDigit)
	return f.put("question", f.cols[col][0], y, f.mathW(), h, body)
}

func mathDivision(dividend, divisor int, baseline, x0, step float64) string {
	text := fmt.Sprintf("%d", dividend)
	var b strings.Builder
	x := x0
	size := 3.0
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
