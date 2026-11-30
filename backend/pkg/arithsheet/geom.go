// Package arithsheet builds a two-sheet US Letter landscape worksheet.
// Sheet 1 is multiplication (left) and division (right). Sheet 2 is plane
// figures (left) and solid figures (right). It does not use package pdf.
package arithsheet

// US Letter landscape, millimetres. 279.4 = 11 in, 215.9 = 8.5 in.
const (
	pageWidthMm    = 279.4
	pageHeightMm   = 215.9
	marginOuterMm  = 5
	marginGutterMm = 10
	gridCols       = 4
	gridRows       = 8
	arithGridCols  = 3
	arithGridRows  = 6
	wideMultRows   = 5
	wideDivRows    = 8
	sampleSeed     = 20261113
	// classSeed is the next worksheet: new arithmetic and a new geometry shuffle.
	classSeed = 20261116
	// wideSeed is the three-digit multiplication sheet, with its own geometry shuffle.
	wideSeed = 20261117
	// todaySeed is the 18 Nov 2026 series. It must not reuse an earlier shuffle.
	todaySeed = 20261118
	// tomorrowSeed is the 19 Nov 2026 one-page sheet.
	tomorrowSeed = 20261119
	// dateSeed is the 20 Nov 2026 sheet: same one-page layout, new problems.
	dateSeed = 20261120
	// sheet23Seed is the 23 Nov 2026 sheet: tables above the multiplications,
	// two-digit divisions below, shapes and object pictures on the right.
	sheet23Seed = 20261123
	// sheet24Seed is the 24 Nov 2026 sheet: same layout as 23 Nov, new problems.
	sheet24Seed = 20261124
	// sheet25Seed is the 25 Nov 2026 sheet: same layout as 23 Nov, new problems.
	sheet25Seed      = 20261125
	// sheet26Seed is the 26 Nov 2026 sheet: same layout as 23 Nov, new problems.
	sheet26Seed = 20261126
	sheet23Pick      = 25
	tomorrowMultRows = 2
	tomorrowDivs     = 6
	tomorrowTableN   = 32
)

// sheetGeom is the shared chrome of both physical sheets.
type sheetGeom struct {
	contentW float64
	contentH float64
	leftX    float64
	rightX   float64
	gridTop  float64
	cellW    float64
	cellH    float64
	cols     int
	rows     int
}

func newGeom() sheetGeom {
	return newGeomGrid(gridCols, gridRows)
}

func newArithGeom() sheetGeom {
	return newGeomGrid(arithGridCols, arithGridRows)
}

func newGeomGrid(cols, rows int) sheetGeom {
	contentW := (pageWidthMm - 2*marginOuterMm - marginGutterMm) / 2
	contentH := pageHeightMm - 2*marginOuterMm
	return sheetGeom{
		contentW: contentW,
		contentH: contentH,
		leftX:    marginOuterMm,
		rightX:   marginOuterMm + contentW + marginGutterMm,
		gridTop:  marginOuterMm,
		cellW:    contentW / float64(cols),
		cellH:    contentH / float64(rows),
		cols:     cols,
		rows:     rows,
	}
}

// rectMm is a CSS-top box: Top is the distance from the page top.
type rectMm struct {
	X, Top, W, H float64
}

func (g sheetGeom) cell(originX float64, col, row int) rectMm {
	return rectMm{
		X:   originX + float64(col)*g.cellW,
		Top: g.gridTop + float64(row)*g.cellH,
		W:   g.cellW,
		H:   g.cellH,
	}
}

func (g sheetGeom) gutter() (left, right float64) {
	left = marginOuterMm + g.contentW
	right = left + marginGutterMm
	return left, right
}
