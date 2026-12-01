package main

import (
	"bytes"
	_ "embed"
	"encoding/xml"
	"image"
	"image/color"
	"image/draw"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/gen2brain/webp"
	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
)

//go:embed pkg/pdf/fonts/Raleway-Regular.ttf
var sheetRalewayRegular []byte

//go:embed pkg/pdf/fonts/Raleway-Bold.ttf
var sheetRalewayBold []byte

const (
	homeworkSheetPxW         = 1200
	homeworkSheetWebpQuality = 82
	// Evidence photos use pages 1–40. The sheet snapshot keeps a stable page
	// above that range so a later photo cannot replace the edited sheet.
	homeworkSheetPageBase = 100
)

// publishHomeworkSheet writes the latest background-plus-ink image for one
// sheet. The stored edit remains the SVG. A render or S3 failure leaves the
// ink save in place.
func (a *App) publishHomeworkSheet(r *http.Request, ownerID, studentKey string, planDay int, section string, sheet int, ink string) {
	if a == nil || a.s3media == nil || planDay < s3MediaFromPlanDay {
		return
	}
	pages, ok := pdf.HomeworkSectionSVGs(planDay, section)
	if !ok || sheet < 1 || sheet > len(pages) {
		a.mustLogf(r, "curriculum.homework.sheet.skip", "day", planDay, "section", section, "sheet", sheet)
		return
	}
	body, err := rasterHomeworkWebP(composeHomeworkSVG(pages[sheet-1], ink))
	if err != nil {
		a.mustLogf(r, "curriculum.homework.sheet.render", "err", err.Error())
		return
	}
	doc, found, err := a.eoschoolCurriculum.Get(r.Context(), ownerID, studentKey)
	grade := ""
	var row *EoschoolCurriculumProgressDoc
	if err != nil {
		a.mustLogf(r, "curriculum.homework.sheet.progress", "err", err.Error())
	} else if found {
		row = &doc
		grade = doc.Grade
	}
	dayID := "d" + strconv.Itoa(planDay)
	attempt := openAttemptNumber(row, eoschoolCurriculumSectionKey(dayID, section))
	year := pdf.HomeworkCalendar(planDay).Year()
	key, err := classObjectKey(ownerID, studentKey, grade, section, year, planDay, attempt, homeworkSheetPageBase+sheet)
	if err != nil {
		a.mustLogf(r, "curriculum.homework.sheet.key", "err", err.Error())
		return
	}
	if err = a.s3media.put(r.Context(), key, body, "image/webp"); err != nil {
		a.mustLogf(r, "curriculum.homework.sheet.put", "err", err.Error())
		return
	}
	a.mustLogf(r, "curriculum.homework.sheet.put", "key", key, "bytes", len(body))
}

func composeHomeworkSVG(background, ink string) string {
	bg := strings.TrimSpace(background)
	end := strings.LastIndex(strings.ToLower(bg), "</svg>")
	if end < 0 {
		return bg
	}
	return bg[:end] + inkInner(ink) + bg[end:]
}

func inkInner(ink string) string {
	s := strings.TrimSpace(ink)
	lower := strings.ToLower(s)
	open := strings.Index(lower, "<svg")
	if open < 0 {
		return s
	}
	rest := s[open:]
	tagEnd := strings.Index(rest, ">")
	if tagEnd < 0 {
		return ""
	}
	body := rest[tagEnd+1:]
	if end := strings.LastIndex(strings.ToLower(body), "</svg>"); end >= 0 {
		body = body[:end]
	}
	return body
}

func rasterHomeworkWebP(svg string) ([]byte, error) {
	icon, err := oksvg.ReadIconStream(strings.NewReader(svg))
	if err != nil {
		return nil, err
	}
	if icon.ViewBox.W <= 0 || icon.ViewBox.H <= 0 {
		return nil, io.ErrUnexpectedEOF
	}
	w := homeworkSheetPxW
	h := int(float64(w)*icon.ViewBox.H/icon.ViewBox.W + 0.5)
	if h < 1 {
		return nil, io.ErrUnexpectedEOF
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	icon.SetTarget(0, 0, float64(w), float64(h))
	scanner := rasterx.NewScannerGV(w, h, img, img.Bounds())
	icon.Draw(rasterx.NewDasher(w, h, scanner), 1)
	drawSheetText(img, svg, icon.ViewBox.W, icon.ViewBox.H)
	var buf bytes.Buffer
	if err = webp.Encode(&buf, img, webp.Options{Quality: homeworkSheetWebpQuality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

var sheetFaces struct {
	once sync.Once
	reg  *opentype.Font
	bold *opentype.Font
	err  error
	mu   sync.Mutex
	used map[string]font.Face
}

func drawSheetText(dst *image.RGBA, svg string, viewW, viewH float64) {
	sheetFaces.once.Do(func() {
		sheetFaces.reg, sheetFaces.err = opentype.Parse(sheetRalewayRegular)
		if sheetFaces.err != nil {
			return
		}
		sheetFaces.bold, sheetFaces.err = opentype.Parse(sheetRalewayBold)
		sheetFaces.used = map[string]font.Face{}
	})
	if sheetFaces.err != nil {
		return
	}
	b := dst.Bounds()
	dec := xml.NewDecoder(strings.NewReader(svg))
	var open *xml.StartElement
	for {
		tok, err := dec.Token()
		if err != nil {
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "text" {
				el := t
				open = &el
			}
		case xml.EndElement:
			if t.Name.Local == "text" {
				open = nil
			}
		case xml.CharData:
			if open == nil {
				continue
			}
			text := strings.TrimSpace(string(t))
			if text == "" {
				continue
			}
			x := attrFloat(open.Attr, "x")
			y := attrFloat(open.Attr, "y")
			size := attrFloat(open.Attr, "font-size")
			if size <= 0 {
				continue
			}
			px := size / viewW * float64(b.Dx())
			face := sheetFace(attrValue(open.Attr, "font-weight"), px)
			if face == nil {
				continue
			}
			d := font.Drawer{
				Dst:  dst,
				Src:  image.NewUniform(color.Black),
				Face: face,
				Dot: fixed.Point26_6{
					X: fixed.Int26_6(x / viewW * float64(b.Dx()) * 64),
					Y: fixed.Int26_6(y / viewH * float64(b.Dy()) * 64),
				},
			}
			d.DrawString(text)
		}
	}
}

func sheetFace(weight string, px float64) font.Face {
	bold := weight == "700" || weight == "bold"
	key := "r"
	src := sheetFaces.reg
	if bold {
		key = "b"
		src = sheetFaces.bold
	}
	key += strconv.FormatFloat(px, 'f', 2, 64)
	sheetFaces.mu.Lock()
	defer sheetFaces.mu.Unlock()
	if face := sheetFaces.used[key]; face != nil {
		return face
	}
	face, err := opentype.NewFace(src, &opentype.FaceOptions{
		Size:    px,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil
	}
	sheetFaces.used[key] = face
	return face
}

func attrValue(attrs []xml.Attr, name string) string {
	for _, attr := range attrs {
		if attr.Name.Local == name {
			return attr.Value
		}
	}
	return ""
}

func attrFloat(attrs []xml.Attr, name string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(attrValue(attrs, name)), 64)
	if err != nil {
		return 0
	}
	return v
}
