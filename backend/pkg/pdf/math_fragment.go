package pdf

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
)

// MathPromptBox is the printed prompt of one math exercise, in page millimetres.
func MathPromptBox(region HomeworkRegion) (x, y, w, h float64) {
	switch region.Exercise {
	case "tabla":
		return region.X, region.Y, snapMm(6 * mathCell), region.H
	case "redondeo", "multiplicacion":
		return region.X, region.Y, region.W, snapMm(2 * mathCell)
	case "division":
		return region.X, region.Y, region.W, mathCell
	case "figura":
		if region.B == 0 {
			return region.X, region.Y, region.W, region.H
		}
		return region.X, region.Y, region.W, snapMm(16 * mathCell)
	case "propiedad":
		return region.X, region.Y, region.W, region.H
	}
	return region.X, region.Y, region.W, region.PromptH
}

// MathAnswerBox is the writable cells of one math exercise, in page millimetres.
func MathAnswerBox(region HomeworkRegion) (x, y, w, h float64) {
	switch region.Exercise {
	case "tabla", "redondeo":
		if region.InkW >= 3 && region.InkH >= 3 {
			return region.InkX, region.InkY, region.InkW, region.InkH
		}
	case "multiplicacion":
		return region.X, snapMm(region.Y + 2*mathCell), region.W, snapMm(region.H - 2*mathCell)
	case "division":
		return region.X, snapMm(region.Y + mathCell), region.W, snapMm(region.H - mathCell)
	case "figura":
		if region.B == 0 {
			if region.InkW >= 3 && region.InkH >= 3 {
				return region.InkX, region.InkY, region.InkW, region.InkH
			}
			return region.X, region.Y, region.W, region.H
		}
		writeH := snapMm(5 * mathCell)
		if region.B > 0 {
			writeH = snapMm(float64(region.B) * mathCell)
		}
		return region.X, snapMm(region.Y + region.H - writeH), region.W, writeH
	case "propiedad":
		if region.InkW >= 3 && region.InkH >= 3 {
			return region.InkX, region.InkY, region.InkW, region.InkH
		}
		return region.X, region.Y, region.W, region.H
	}
	return region.InkX, region.InkY, region.InkW, region.InkH
}

// MathFragmentSVG draws one math module: the prompt cells, or the answer cells.
func MathFragmentSVG(region HomeworkRegion, answer bool) string {
	x, y, w, h := MathPromptBox(region)
	if answer {
		x, y, w, h = MathAnswerBox(region)
	}
	if w < 3 || h < 3 {
		return ""
	}
	var body strings.Builder
	fmt.Fprintf(&body, `<g transform="translate(%.2f %.2f)">`, -x, -y)
	if answer && region.Exercise != "figura" {
		fmt.Fprintf(&body, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="#f0f8f0"/>`, x, y, w, h)
	}
	if !(region.Exercise == "figura" && region.A == 4) {
		paintFragmentGrid(&body, x, y, w, h, region.Exercise == "figura" && !answer)
	}
	if answer {
		paintFragmentAnswer(&body, region)
	} else {
		paintFragmentPrompt(&body, region)
	}
	body.WriteString(`</g>`)
	return unitSVG(w, h, body.String())
}

func paintFragmentGrid(b *strings.Builder, x, y, w, h float64, photo bool) {
	stroke := "#d4d4d8"
	opacity := ""
	if photo {
		stroke = "#ffffff"
		opacity = ` opacity="0.55"`
	}
	cols := int(w/mathCell + 0.5)
	rows := int(h/mathCell + 0.5)
	for c := 0; c <= cols; c++ {
		gx := snapMm(x + float64(c)*mathCell)
		fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="%s" stroke-width="%.2f"%s/>`, gx, y, gx, snapMm(y+h), stroke, mathGridStroke, opacity)
	}
	for r := 0; r <= rows; r++ {
		gy := snapMm(y + float64(r)*mathCell)
		fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="%s" stroke-width="%.2f"%s/>`, x, gy, snapMm(x+w), gy, stroke, mathGridStroke, opacity)
	}
}

func paintFragmentPrompt(b *strings.Builder, region HomeworkRegion) {
	col := int((region.X-mathOriginX)/mathCell + 0.5)
	row := int((region.Y-mathOriginY)/mathCell + 0.5)
	switch region.Exercise {
	case "tabla":
		paintTableFact(b, col, row, region.A, region.B)
	case "redondeo":
		squareTextSize(b, col, row, roundingName(region.B), 1.55)
		writeRightAt(b, region.A, row+1, col+8)
	case "multiplicacion":
		cols := int(region.W/mathCell + 0.5)
		last := col + cols - 1
		writeRightAt(b, region.A, row, last)
		writeRightAt(b, region.B, row+1, last)
		width := len(strconv.Itoa(region.A))
		if places := len(strconv.Itoa(region.B)); places > width {
			width = places
		}
		squareLabel(b, last-width, row+1, "×")
	case "division":
		text := strconv.Itoa(region.A)
		for i := 0; i < len(text); i++ {
			squareLabel(b, col+i, row, text[i:i+1])
		}
		barCol := col + len(text)
		divText := strconv.Itoa(region.B)
		for i := 0; i < len(divText); i++ {
			squareLabel(b, barCol+i, row, divText[i:i+1])
		}
		barX, _ := mathAt(barCol, 0)
		_, top := mathAt(0, row)
		_, bot := mathAt(0, row+1)
		fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#111111" stroke-width="0.40"/>`, barX, top, barX, bot)
	case "figura":
		paintFragmentFigure(b, region)
	}
}

func paintFragmentAnswer(b *strings.Builder, region HomeworkRegion) {
	col := int((region.X-mathOriginX)/mathCell + 0.5)
	row := int((region.Y-mathOriginY)/mathCell + 0.5)
	cols := int(region.W/mathCell + 0.5)
	switch region.Exercise {
	case "multiplicacion":
		partials := 3
		if region.B >= 1000 {
			partials = 4
		}
		squareRule(b, col, row+2, cols)
		squareRule(b, col, row+2+partials, cols)
	case "division":
		text := strconv.Itoa(region.A)
		barCol := col + len(text)
		barX, _ := mathAt(barCol, 0)
		_, top := mathAt(0, row+1)
		bot := snapMm(top + mathCell)
		right, _ := mathAt(col+cols, 0)
		fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#111111" stroke-width="0.40"/>`, barX, top, barX, bot)
		fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#111111" stroke-width="0.40"/>`, barX, top, right-0.25, top)
	}
}

func roundingName(code int) string {
	modes := []string{"aproximada", "baja", "alza"}
	places := []string{"unidad", "decena", "centena", "unidad de mil", "decena de mil", "centena de mil"}
	mode := code/10 - 1
	place := code%10 - 1
	if mode < 0 || mode >= len(modes) || place < 0 || place >= len(places) {
		return ""
	}
	return places[place] + " " + modes[mode]
}

func paintFragmentFigure(b *strings.Builder, region HomeworkRegion) {
	if region.A == 4 {
		photoH := snapMm(53 * mathCell)
		fmt.Fprintf(b, `<image x="%.2f" y="%.2f" width="%.2f" height="%.2f" preserveAspectRatio="xMidYMid meet" href="data:image/jpeg;base64,%s"/>`,
			region.X, region.Y, region.W, photoH, base64.StdEncoding.EncodeToString(day58Lamp))
		fmt.Fprintf(b, `<text x="%.2f" y="%.2f" font-size="1.35" font-family="Helvetica, Arial, sans-serif" fill="#111111">Selbymay, trabajo propio, CC BY-SA 3.0, Wikimedia Commons</text>`,
			region.X+0.4, region.Y+photoH+2.1)
		fmt.Fprintf(b, `<text x="%.2f" y="%.2f" font-size="1.45" font-family="Helvetica, Arial, sans-serif" fill="#111111">Marca con línea roja discontinua cada círculo y cada esfera, según se ven.</text>`,
			region.X+0.4, region.Y+photoH+5.1)
		return
	}
	photos := [][]byte{day54Opera, day54Wheel, day54Building}
	i := region.A - 1
	if i < 0 || i >= len(photos) {
		return
	}
	photoH := snapMm(16 * mathCell)
	fmt.Fprintf(b, `<image x="%.2f" y="%.2f" width="%.2f" height="%.2f" preserveAspectRatio="xMidYMid slice" href="data:image/jpeg;base64,%s"/>`,
		region.X, region.Y, region.W, photoH, base64.StdEncoding.EncodeToString(photos[i]))
}
