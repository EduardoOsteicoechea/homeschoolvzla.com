package pdf

import (
	"bytes"
	"fmt"
	"image/jpeg"
	"strings"
	"unicode"
	"unicode/utf8"
)

// pdfBuilder accumulates PDF objects as raw byte slices so JPEG streams stay binary-safe.
type pdfBuilder struct {
	objects [][]byte
}

func (b *pdfBuilder) add(obj []byte) int {
	b.objects = append(b.objects, obj)
	return len(b.objects)
}

func (b *pdfBuilder) addString(obj string) int {
	return b.add([]byte(obj))
}

func (b *pdfBuilder) bytes() []byte {
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, 0, len(b.objects)+1)
	offsets = append(offsets, 0)
	for _, obj := range b.objects {
		offsets = append(offsets, out.Len())
		out.Write(obj)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", len(b.objects)+1)
	out.WriteString("0000000000 65535 f \n")
	for _, off := range offsets[1:] {
		fmt.Fprintf(&out, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(b.objects)+1, xref)
	return out.Bytes()
}

func buildStreamObject(objNum int, content string) []byte {
	body := []byte(content)
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "%d 0 obj\n<< /Length %d >>\nstream\n", objNum, len(body))
	buf.Write(body)
	buf.WriteString("\nendstream\nendobj\n")
	return buf.Bytes()
}

func assemblePDF(objs [][]byte) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objs)+1)
	for i, obj := range objs {
		offsets[i+1] = buf.Len()
		buf.Write(obj)
	}
	xrefStart := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(objs)+1)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= len(objs); i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		len(objs)+1, xrefStart)
	return buf.Bytes()
}

// toWinAnsi converts Unicode text to a single-byte WinAnsi string. Already
// WinAnsi high bytes are kept so a second pass does not drop accents.
func toWinAnsi(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			b.WriteByte(s[i])
			i++
			continue
		}
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			b.WriteByte(' ')
		case r < 128:
			b.WriteByte(byte(r))
		case r <= 0xFF:
			b.WriteByte(byte(r))
		default:
			if mapped, ok := winAnsiExtras[r]; ok {
				b.WriteByte(mapped)
			} else if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteByte('?')
			}
		}
		i += size
	}
	return strings.TrimRight(b.String(), " \t\r\n")
}

var winAnsiExtras = map[rune]byte{
	'\u2018': 0x91,
	'\u2019': 0x92,
	'\u201C': 0x93,
	'\u201D': 0x94,
	'\u2013': 0x96,
	'\u2014': 0x97,
	'\u2026': 0x85,
	'\u20AC': 0x80,
}

func nonEmpty(s string) string {
	return strings.TrimSpace(s)
}

func isJPEG(b []byte) bool {
	return len(b) > 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF
}

func jpegSize(b []byte) (w, h int, ok bool) {
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return 0, 0, false
	}
	return cfg.Width, cfg.Height, true
}

func wrapWordsToWidth(text string, sizePt, maxWidthPt float64, bold bool) []string {
	// Preserve intentional space runs (quiz leading indent "    1. opt").
	// strings.Fields would collapse them.
	if strings.TrimSpace(text) == "" {
		return nil
	}
	spaceW := glyphWidthEm(' ', bold) * sizePt
	var lines []string
	var cur strings.Builder
	curWidth := 0.0
	flush := func() {
		if cur.Len() > 0 {
			lines = append(lines, cur.String())
			cur.Reset()
			curWidth = 0
		}
	}
	i := 0
	for i < len(text) {
		if text[i] == ' ' {
			j := i
			for j < len(text) && text[j] == ' ' {
				j++
			}
			for k := i; k < j; k++ {
				if cur.Len() == 0 {
					// Leading indent on the line.
					cur.WriteByte(' ')
					curWidth += spaceW
					continue
				}
				if curWidth+spaceW > maxWidthPt {
					flush()
					continue
				}
				cur.WriteByte(' ')
				curWidth += spaceW
			}
			i = j
			continue
		}
		j := i
		for j < len(text) && text[j] != ' ' {
			j++
		}
		word := text[i:j]
		ww := stringWidthPt(word, sizePt, bold)
		if cur.Len() == 0 {
			if ww > maxWidthPt {
				lines = append(lines, splitLongWord(word, sizePt, maxWidthPt, bold)...)
			} else {
				cur.WriteString(word)
				curWidth = ww
			}
			i = j
			continue
		}
		if curWidth+ww > maxWidthPt {
			flush()
			if ww > maxWidthPt {
				lines = append(lines, splitLongWord(word, sizePt, maxWidthPt, bold)...)
			} else {
				cur.WriteString(word)
				curWidth = ww
			}
			i = j
			continue
		}
		cur.WriteString(word)
		curWidth += ww
		i = j
	}
	flush()
	return lines
}

func splitLongWord(word string, sizePt, maxWidthPt float64, bold bool) []string {
	var lines []string
	start := 0
	w := 0.0
	for i := 0; i < len(word); i++ {
		gw := glyphWidthEm(word[i], bold) * sizePt
		if w+gw > maxWidthPt && i > start {
			lines = append(lines, word[start:i])
			start = i
			w = 0
		}
		w += gw
	}
	if start < len(word) {
		lines = append(lines, word[start:])
	}
	return lines
}
