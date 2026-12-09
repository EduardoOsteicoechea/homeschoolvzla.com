package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
)

var day49 = []struct {
	file, section string
}{
	{"biblia", "bib"},
	{"lenguaje", "len"},
	{"identidad", "ide"},
	{"matematica", "mat"},
	{"ingles", "eng"},
	{"ia", "ia"},
}

func main() {
	root, err := os.Getwd()
	if err != nil {
		fatal(err)
	}
	if filepath.Base(root) == "backend" {
		root = filepath.Dir(root)
	}
	srcDir := filepath.Join(root, "backend", "pkg", "pdf", "classsrc", "d49")
	outDir := filepath.Join(root, "sheet_generator", "d49")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fatal(err)
	}
	for _, row := range day49 {
		raw, err := os.ReadFile(filepath.Join(srcDir, row.file+".txt"))
		if err != nil {
			fatal(err)
		}
		pages, err := pdf.RenderSheetUnits(49, row.section, string(raw))
		if err != nil {
			fatal(err)
		}
		dir := filepath.Join(outDir, row.file)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fatal(err)
		}
		var streams [][]byte
		units := 0
		for _, page := range pages {
			for _, unit := range page.Units {
				path := filepath.Join(dir, unit.ID+".svg")
				if err := os.WriteFile(path, []byte(unit.SVG), 0o644); err != nil {
					fatal(err)
				}
				units++
			}
			streams = append(streams, []byte(pageStream(page.Units)))
		}
		blob := pdfDocument(streams)
		if err := os.WriteFile(filepath.Join(outDir, row.file+".pdf"), blob, 0o644); err != nil {
			fatal(err)
		}
		fmt.Printf("%s hojas=%d unidades=%d\n", row.file, len(pages), units)
		if row.section == "mat" {
			for i, page := range pages {
				fmt.Printf("  hoja %d %s regiones=%d\n", i+1, page.Kind, len(page.Regions))
			}
			for _, unit := range pages[0].Units {
				if unit.Kind != "code" && unit.Kind != "question" && unit.X >= 70 {
					fmt.Printf("  aviso %s salio de la columna 1 x=%.2f\n", unit.ID, unit.X)
				}
			}
		}
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func pt(mm float64) float64 { return mm * 72 / 25.4 }

func pageStream(units []pdf.SheetUnit) string {
	var b strings.Builder
	b.WriteString("1 1 1 rg\n")
	fmt.Fprintf(&b, "0 0 %.4f %.4f re f\n", pt(279.4), pt(215.9))
	b.WriteString("0 0 0 rg\n0 0 0 RG\n")
	fmt.Fprintf(&b, "%.4f w\n", pt(0.3))
	for _, unit := range units {
		paintUnit(&b, unit)
	}
	return b.String()
}

var (
	textTag  = regexp.MustCompile(`<text x="([0-9.]+)" y="([0-9.]+)" font-size="([0-9.]+)" font-weight="([0-9]+)"[^>]*>([^<]*)</text>`)
	lineTag  = regexp.MustCompile(`<line x1="([0-9.]+)" y1="([0-9.]+)" x2="([0-9.]+)" y2="([0-9.]+)"([^>]*)/>`)
	polyTag  = regexp.MustCompile(`<(polygon|polyline) points="([^"]+)"([^>]*)/>`)
	circTag  = regexp.MustCompile(`<circle cx="([0-9.]+)" cy="([0-9.]+)" r="([0-9.]+)"([^>]*)/>`)
	fillAttr = regexp.MustCompile(`fill="#([0-9A-Fa-f]{6})"`)
	strokeAt = regexp.MustCompile(`stroke="#([0-9A-Fa-f]{6})"`)
	widthAt  = regexp.MustCompile(`stroke-width="([0-9.]+)"`)
)

func paintUnit(b *strings.Builder, unit pdf.SheetUnit) {
	for _, match := range textTag.FindAllStringSubmatch(unit.SVG, -1) {
		x := unit.X + num(match[1])
		y := unit.Y + num(match[2])
		size := num(match[3])
		font := "/F1"
		if match[4] == "700" {
			font = "/F2"
		}
		b.WriteString("0 0 0 rg\n")
		fmt.Fprintf(b, "BT %s %.4f Tf 1 0 0 1 %.4f %.4f Tm %s Tj ET\n",
			font, pt(size), pt(x), pt(215.9-y), pdfLiteral(xmlUnescape(match[5])))
	}
	for _, match := range lineTag.FindAllStringSubmatch(unit.SVG, -1) {
		setInk(b, match[5], false)
		x1 := unit.X + num(match[1])
		y1 := unit.Y + num(match[2])
		x2 := unit.X + num(match[3])
		y2 := unit.Y + num(match[4])
		fmt.Fprintf(b, "%.4f %.4f m %.4f %.4f l S\n", pt(x1), pt(215.9-y1), pt(x2), pt(215.9-y2))
	}
	for _, match := range polyTag.FindAllStringSubmatch(unit.SVG, -1) {
		filled := setInk(b, match[3], match[1] == "polygon")
		paintPoly(b, unit, match[2], match[1] == "polygon", filled)
	}
	for _, match := range circTag.FindAllStringSubmatch(unit.SVG, -1) {
		filled := setInk(b, match[4], true)
		cx := pt(unit.X + num(match[1]))
		cy := pt(215.9 - (unit.Y + num(match[2])))
		paintCircle(b, cx, cy, pt(num(match[3])), filled)
	}
}

func setInk(b *strings.Builder, attrs string, allowFill bool) bool {
	width := 0.30
	if m := widthAt.FindStringSubmatch(attrs); m != nil {
		width = num(m[1])
	}
	fmt.Fprintf(b, "%.4f w\n", pt(width))
	sr, sg, sb := 0.0, 0.0, 0.0
	if m := strokeAt.FindStringSubmatch(attrs); m != nil {
		sr, sg, sb = hexRGB(m[1])
	}
	fmt.Fprintf(b, "%.3f %.3f %.3f RG\n", sr, sg, sb)
	if allowFill {
		if m := fillAttr.FindStringSubmatch(attrs); m != nil {
			r, g, bl := hexRGB(m[1])
			fmt.Fprintf(b, "%.3f %.3f %.3f rg\n", r, g, bl)
			return true
		}
	}
	b.WriteString("0 0 0 rg\n")
	return false
}

func hexRGB(hex string) (float64, float64, float64) {
	var n int
	fmt.Sscanf(hex, "%06x", &n)
	return float64(n>>16) / 255, float64((n>>8)&0xff) / 255, float64(n&0xff) / 255
}

func paintCircle(b *strings.Builder, cx, cy, r float64, filled bool) {
	k := 0.5522847498 * r
	fmt.Fprintf(b, "%.4f %.4f m\n", cx+r, cy)
	fmt.Fprintf(b, "%.4f %.4f %.4f %.4f %.4f %.4f c\n", cx+r, cy+k, cx+k, cy+r, cx, cy+r)
	fmt.Fprintf(b, "%.4f %.4f %.4f %.4f %.4f %.4f c\n", cx-k, cy+r, cx-r, cy+k, cx-r, cy)
	fmt.Fprintf(b, "%.4f %.4f %.4f %.4f %.4f %.4f c\n", cx-r, cy-k, cx-k, cy-r, cx, cy-r)
	fmt.Fprintf(b, "%.4f %.4f %.4f %.4f %.4f %.4f c\n", cx+k, cy-r, cx+r, cy-k, cx+r, cy)
	if filled {
		b.WriteString("b\n")
		return
	}
	b.WriteString("h S\n")
}

func paintPoly(b *strings.Builder, unit pdf.SheetUnit, points string, close, filled bool) {
	fields := strings.Fields(points)
	if len(fields) == 0 {
		return
	}
	for i, field := range fields {
		xy := strings.Split(field, ",")
		if len(xy) != 2 {
			continue
		}
		x := unit.X + num(xy[0])
		y := unit.Y + num(xy[1])
		op := "l"
		if i == 0 {
			op = "m"
		}
		fmt.Fprintf(b, "%.4f %.4f %s\n", pt(x), pt(215.9-y), op)
	}
	if filled {
		b.WriteString("b\n")
		return
	}
	if close {
		b.WriteString("h S\n")
		return
	}
	b.WriteString("S\n")
}

func num(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func xmlUnescape(s string) string {
	s = strings.ReplaceAll(s, "&lt;", "<")
	s = strings.ReplaceAll(s, "&gt;", ">")
	s = strings.ReplaceAll(s, "&amp;", "&")
	return s
}

func pdfLiteral(s string) string {
	var b strings.Builder
	b.WriteByte('(')
	for _, r := range s {
		c := byte('?')
		if r < 256 {
			c = byte(r)
		}
		switch c {
		case '(', ')', '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		default:
			if c >= 32 && c < 127 {
				b.WriteByte(c)
			} else {
				fmt.Fprintf(&b, "\\%03o", c)
			}
		}
	}
	b.WriteByte(')')
	return b.String()
}

func pdfDocument(streams [][]byte) []byte {
	resources := []byte("<< /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >> /F2 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >> >> >>")
	kids := make([]int, len(streams))
	for i := range streams {
		kids[i] = 3 + 2*i
	}
	objects := [][]byte{
		[]byte("<< /Type /Catalog /Pages 2 0 R >>"),
	}
	var kidsText strings.Builder
	kidsText.WriteString("<< /Type /Pages /Count ")
	kidsText.WriteString(strconv.Itoa(len(streams)))
	kidsText.WriteString(" /Kids [")
	for i, n := range kids {
		if i > 0 {
			kidsText.WriteByte(' ')
		}
		fmt.Fprintf(&kidsText, "%d 0 R", n)
	}
	kidsText.WriteString("] >>")
	objects = append(objects, []byte(kidsText.String()))
	for i, stream := range streams {
		page := fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.4f %.4f] /Contents %d 0 R /Resources %s >>",
			pt(279.4), pt(215.9), 4+2*i, resources)
		objects = append(objects, []byte(page))
		body := fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream)
		objects = append(objects, []byte(body))
	}
	out := []byte("%PDF-1.4\n")
	offsets := []int{0}
	for i, body := range objects {
		offsets = append(offsets, len(out))
		out = append(out, []byte(fmt.Sprintf("%d 0 obj\n", i+1))...)
		out = append(out, body...)
		out = append(out, []byte("\nendobj\n")...)
	}
	xref := len(out)
	out = append(out, []byte(fmt.Sprintf("xref\n0 %d\n", len(objects)+1))...)
	out = append(out, []byte("0000000000 65535 f \n")...)
	for _, offset := range offsets[1:] {
		out = append(out, []byte(fmt.Sprintf("%010d 00000 n \n", offset))...)
	}
	out = append(out, []byte(fmt.Sprintf("trailer << /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref))...)
	return out
}
