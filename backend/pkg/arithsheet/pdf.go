package arithsheet

import (
	"fmt"
	"math"
	"strings"
)

func mmToPt(mm float64) float64 { return mm * (72.0 / 25.4) }

type canvas struct {
	b          strings.Builder
	d          strings.Builder
	pageH      float64
	images     []sheetImage
	sw         float64
	sr, sg, sb float64
	fr, fg, fb float64
	cap        string
}

type sheetImage struct {
	w, h int
	data string
}

func newCanvas() *canvas {
	return &canvas{
		pageH: pageHeightMm,
		sw:    0.25,
		cap:   "butt",
	}
}

func (c *canvas) rgb(r, g, b float64) string {
	return fmt.Sprintf("#%02x%02x%02x", colorByte(r), colorByte(g), colorByte(b))
}

func colorByte(v float64) int {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	return int(v*255 + 0.5)
}

func (c *canvas) flush(fill, stroke bool) {
	if c.d.Len() == 0 {
		return
	}
	d := c.d.String()
	c.d.Reset()
	fillV := "none"
	if fill {
		fillV = c.rgb(c.fr, c.fg, c.fb)
	}
	strokeV := "none"
	sw := 0.0
	if stroke {
		strokeV = c.rgb(c.sr, c.sg, c.sb)
		sw = c.sw
		if sw <= 0 {
			sw = 0.2
		}
	}
	fmt.Fprintf(&c.b, `<path d="%s" fill="%s" stroke="%s" stroke-width="%.3f" stroke-linecap="%s" stroke-linejoin="%s"/>`,
		d, fillV, strokeV, sw, c.cap, c.cap)
}

func (c *canvas) setStroke(widthMm, gray float64) {
	c.sw = widthMm
	c.sr, c.sg, c.sb = gray, gray, gray
	c.cap = "butt"
}

func (c *canvas) figureStroke() {
	c.cap = "round"
	c.sw = 0.28
	c.sr, c.sg, c.sb = 0, 0, 0
}

func (c *canvas) sharpStroke(widthMm float64) {
	c.cap = "butt"
	c.setStroke(widthMm, 0)
}

func (c *canvas) stroke() { c.flush(false, true) }

func (c *canvas) closePath() { c.d.WriteString("Z ") }

func (c *canvas) moveTo(x, top float64) {
	fmt.Fprintf(&c.d, "M %.2f %.2f ", x, top)
}

func (c *canvas) lineTo(x, top float64) {
	fmt.Fprintf(&c.d, "L %.2f %.2f ", x, top)
}

func (c *canvas) seg(a, b pt) {
	fmt.Fprintf(&c.b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="%s" stroke-width="%.3f" stroke-linecap="%s"/>`,
		a.x, a.top, b.x, b.top, c.rgb(c.sr, c.sg, c.sb), c.sw, c.cap)
}

func (c *canvas) poly(pts []pt, close bool) {
	if len(pts) < 2 {
		return
	}
	c.moveTo(pts[0].x, pts[0].top)
	for _, p := range pts[1:] {
		c.lineTo(p.x, p.top)
	}
	if close {
		c.closePath()
	}
	c.stroke()
}

func (c *canvas) rect(x, top, w, h float64) {
	fmt.Fprintf(&c.b, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="none" stroke="%s" stroke-width="%.3f"/>`,
		x, top, w, h, c.rgb(c.sr, c.sg, c.sb), c.sw)
}

func (c *canvas) fillRect(x, top, w, h, gray float64) {
	fmt.Fprintf(&c.b, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="%s" stroke="none"/>`,
		x, top, w, h, c.rgb(gray, gray, gray))
}

func (c *canvas) resetColor() {
	c.fr, c.fg, c.fb = 0, 0, 0
	c.sr, c.sg, c.sb = 0, 0, 0
}

func (c *canvas) fillRGB(r, g, b float64) { c.fr, c.fg, c.fb = r, g, b }

func (c *canvas) strokeRGB(r, g, b, widthMm float64) {
	c.sr, c.sg, c.sb = r, g, b
	c.sw = widthMm
}

func (c *canvas) fillRectRGB(x, top, w, h, r, g, b float64) {
	fmt.Fprintf(&c.b, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="%s" stroke="none"/>`,
		x, top, w, h, c.rgb(r, g, b))
}

func (c *canvas) fillStrokeRectRGB(x, top, w, h, fr, fg, fb, sr, sg, sb, widthMm float64) {
	fmt.Fprintf(&c.b, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="%s" stroke="%s" stroke-width="%.3f"/>`,
		x, top, w, h, c.rgb(fr, fg, fb), c.rgb(sr, sg, sb), widthMm)
}

func (c *canvas) fillPoly(pts []pt, r, g, b float64) {
	if len(pts) < 3 {
		return
	}
	c.fr, c.fg, c.fb = r, g, b
	c.moveTo(pts[0].x, pts[0].top)
	for _, p := range pts[1:] {
		c.lineTo(p.x, p.top)
	}
	c.closePath()
	c.flush(true, false)
}

func (c *canvas) fillStrokePoly(pts []pt, fr, fg, fb, sr, sg, sb, widthMm float64) {
	if len(pts) < 3 {
		return
	}
	c.fr, c.fg, c.fb = fr, fg, fb
	c.sr, c.sg, c.sb = sr, sg, sb
	c.sw = widthMm
	c.moveTo(pts[0].x, pts[0].top)
	for _, p := range pts[1:] {
		c.lineTo(p.x, p.top)
	}
	c.closePath()
	c.flush(true, true)
}

func (c *canvas) fillEllipse(cx, ctop, rx, ry, r, g, b float64) {
	c.fr, c.fg, c.fb = r, g, b
	c.arc(cx, ctop, rx, ry, 0, 2*math.Pi)
	c.flush(true, false)
}

func (c *canvas) fillStrokeEllipse(cx, ctop, rx, ry float64, fr, fg, fb, sr, sg, sb, widthMm float64) {
	c.fr, c.fg, c.fb = fr, fg, fb
	c.sr, c.sg, c.sb = sr, sg, sb
	c.sw = widthMm
	c.arc(cx, ctop, rx, ry, 0, 2*math.Pi)
	c.flush(true, true)
}

func (c *canvas) fillCircle(cx, ctop, rad, r, g, b float64) {
	c.fillEllipse(cx, ctop, rad, rad, r, g, b)
}

func (c *canvas) fillStrokeCircle(cx, ctop, rad float64, fr, fg, fb, sr, sg, sb, widthMm float64) {
	c.fillStrokeEllipse(cx, ctop, rad, rad, fr, fg, fb, sr, sg, sb, widthMm)
}

func (c *canvas) fillStrokePie(cx, ctop, rx, ry, a0, a1 float64, fr, fg, fb, sr, sg, sb, widthMm float64) {
	c.fr, c.fg, c.fb = fr, fg, fb
	c.sr, c.sg, c.sb = sr, sg, sb
	c.sw = widthMm
	c.moveTo(cx, ctop)
	p0x, p0t := polar(cx, ctop, rx, ry, a0)
	c.lineTo(p0x, p0t)
	const maxSeg = math.Pi / 2
	sweep := a1 - a0
	n := int(math.Ceil(math.Abs(sweep)/maxSeg - 1e-9))
	if n < 1 {
		n = 1
	}
	step := sweep / float64(n)
	for i := 0; i < n; i++ {
		c.arcSeg(cx, ctop, rx, ry, a0+float64(i)*step, a0+float64(i+1)*step, false)
	}
	c.lineTo(cx, ctop)
	c.closePath()
	c.flush(true, true)
}

func (c *canvas) lineRGB(p1, p2 pt, r, g, b, widthMm float64) {
	fmt.Fprintf(&c.b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="%s" stroke-width="%.3f" stroke-linecap="%s"/>`,
		p1.x, p1.top, p2.x, p2.top, c.rgb(r, g, b), widthMm, c.cap)
}

func (c *canvas) arc(cx, ctop, rx, ry, a0, a1 float64) {
	const maxSeg = math.Pi / 2
	sweep := a1 - a0
	n := int(math.Ceil(math.Abs(sweep)/maxSeg - 1e-9))
	if n < 1 {
		n = 1
	}
	step := sweep / float64(n)
	for i := 0; i < n; i++ {
		c.arcSeg(cx, ctop, rx, ry, a0+float64(i)*step, a0+float64(i+1)*step, i == 0)
	}
}

func (c *canvas) arcSeg(cx, ctop, rx, ry, a0, a1 float64, move bool) {
	p0x, p0t := polar(cx, ctop, rx, ry, a0)
	p3x, p3t := polar(cx, ctop, rx, ry, a1)
	k := (4.0 / 3.0) * math.Tan((a1-a0)/4)
	cp1x := p0x + k*(-rx*math.Sin(a0))
	cp1t := p0t + k*(-ry*math.Cos(a0))
	cp2x := p3x - k*(-rx*math.Sin(a1))
	cp2t := p3t - k*(-ry*math.Cos(a1))
	if move {
		fmt.Fprintf(&c.d, "M %.2f %.2f ", p0x, p0t)
	}
	fmt.Fprintf(&c.d, "C %.2f %.2f %.2f %.2f %.2f %.2f ", cp1x, cp1t, cp2x, cp2t, p3x, p3t)
}

func (c *canvas) ellipse(cx, ctop, rx, ry float64) {
	c.arc(cx, ctop, rx, ry, 0, 2*math.Pi)
	c.stroke()
}

// text draws s in a box. center places it on the box midpoint; otherwise it
// sits on the left with a 1 mm inset. The baseline is vertically centered.
func (c *canvas) text(s string, x, top, w, h, fontPt float64, center bool) {
	if s == "" {
		return
	}
	fontMm := fontPt * 25.4 / 72.0
	baselineTop := top + h/2 + 0.28*fontMm
	xPos := x + 1
	anchor := "start"
	if center {
		xPos = x + w/2
		anchor = "middle"
	}
	fmt.Fprintf(&c.b, `<text x="%.2f" y="%.2f" font-size="%.2f" text-anchor="%s" font-family="Raleway, Liberation Sans, sans-serif">%s</text>`,
		xPos, baselineTop, fontMm, anchor, svgText(s))
}

func polar(cx, ctop, rx, ry, ang float64) (x, top float64) {
	return cx + rx*math.Cos(ang), ctop - ry*math.Sin(ang)
}

type pt struct {
	x, top float64
}

func toWinAnsi(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case 'á':
			b.WriteByte(0xE1)
		case 'é':
			b.WriteByte(0xE9)
		case 'í':
			b.WriteByte(0xED)
		case 'ó':
			b.WriteByte(0xF3)
		case 'ú':
			b.WriteByte(0xFA)
		case 'ñ':
			b.WriteByte(0xF1)
		case 'Á':
			b.WriteByte(0xC1)
		case 'É':
			b.WriteByte(0xC9)
		case 'Í':
			b.WriteByte(0xCD)
		case 'Ó':
			b.WriteByte(0xD3)
		case 'Ú':
			b.WriteByte(0xDA)
		case 'Ñ':
			b.WriteByte(0xD1)
		case '×':
			b.WriteByte(0xD7)
		case '÷':
			b.WriteByte(0xF7)
		default:
			if r >= 0 && r < 128 {
				b.WriteByte(byte(r))
			}
		}
	}
	return b.String()
}

func svgText(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

func escapePDF(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch == '\\':
			b.WriteString(`\\`)
		case ch == '(':
			b.WriteString(`\(`)
		case ch == ')':
			b.WriteString(`\)`)
		case ch < 0x20 || ch >= 0x7F:
			fmt.Fprintf(&b, `\%03o`, ch)
		default:
			b.WriteByte(ch)
		}
	}
	return b.String()
}

type pageDoc struct {
	content string
	images  []sheetImage
}

func assemble(pages []string) []byte {
	docs := make([]pageDoc, len(pages))
	for i, content := range pages {
		docs[i] = pageDoc{content: content}
	}
	return assembleDocs(docs)
}

func assembleDocs(pages []pageDoc) []byte {
	font := "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>\n"
	kids := make([]string, len(pages))
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>\n",
		"", // pages, filled once kids are known
		font,
	}
	for i, page := range pages {
		pageObj := len(objects) + 1
		contentObj := pageObj + 1
		kids[i] = fmt.Sprintf("%d 0 R", pageObj)
		xobj := ""
		var imageObjs []string
		if len(page.images) > 0 {
			refs := make([]string, len(page.images))
			imageObjs = make([]string, len(page.images))
			for n, im := range page.images {
				refs[n] = fmt.Sprintf("/Im%d %d 0 R", n+1, contentObj+1+n)
				imageObjs[n] = imageObject(im)
			}
			xobj = " /XObject << " + strings.Join(refs, " ") + " >>"
		}
		objects = append(objects,
			fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Contents %d 0 R /Resources << /Font << /F1 3 0 R >>%s >> >>\n",
				mmToPt(pageWidthMm), mmToPt(pageHeightMm), contentObj, xobj),
			contentObject(page.content),
		)
		objects = append(objects, imageObjs...)
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>\n", strings.Join(kids, " "), len(pages))

	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects)+1)
	for i, obj := range objects {
		offsets[i+1] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%sendobj\n", i+1, obj)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n", len(objects)+1)
	b.WriteString("0000000000 65535 f \n")
	for i := 1; i <= len(objects); i++ {
		fmt.Fprintf(&b, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return []byte(b.String())
}

func imageObject(im sheetImage) string {
	return fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream\n",
		im.w, im.h, len(im.data), im.data)
}

func contentObject(data string) string {
	if !strings.HasSuffix(data, "\n") {
		data += "\n"
	}
	return fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream\n", len(data), data)
}
