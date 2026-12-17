package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gen2brain/webp"
	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	xdraw "golang.org/x/image/draw"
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

type homeworkSaveProgress struct {
	Stage   string    `json:"stage"`
	Message string    `json:"message"`
	Updated time.Time `json:"-"`
}

var homeworkSaveProgressStore sync.Map

func homeworkSaveProgressKey(ownerID, studentKey string, planDay int, section string, sheet int) string {
	return strings.Join([]string{ownerID, studentKey, strconv.Itoa(planDay), section, strconv.Itoa(sheet)}, "|")
}

func setHomeworkSaveProgress(ownerID, studentKey string, planDay int, section string, sheet int, stage, message string) homeworkSaveProgress {
	row := homeworkSaveProgress{Stage: stage, Message: message, Updated: time.Now().UTC()}
	homeworkSaveProgressStore.Store(homeworkSaveProgressKey(ownerID, studentKey, planDay, section, sheet), row)
	return row
}

func getHomeworkSaveProgress(ownerID, studentKey string, planDay int, section string, sheet int) (homeworkSaveProgress, bool) {
	raw, ok := homeworkSaveProgressStore.Load(homeworkSaveProgressKey(ownerID, studentKey, planDay, section, sheet))
	if !ok {
		return homeworkSaveProgress{}, false
	}
	row, ok := raw.(homeworkSaveProgress)
	if !ok {
		return homeworkSaveProgress{}, false
	}
	if time.Since(row.Updated) > 15*time.Minute {
		homeworkSaveProgressStore.Delete(homeworkSaveProgressKey(ownerID, studentKey, planDay, section, sheet))
		return homeworkSaveProgress{}, false
	}
	return row, true
}

func homeworkSaveProgressJSON(row homeworkSaveProgress) map[string]string {
	return map[string]string{"stage": row.Stage, "message": row.Message}
}

// publishHomeworkSheet queues the background-plus-ink image for one sheet.
// The PUT that saved the SVG must return before this render; the raster and
// S3 upload are too heavy to keep the browser waiting.
func (a *App) publishHomeworkSheet(r *http.Request, ownerID, studentKey string, planDay int, section string, sheet int, ink string) homeworkSaveProgress {
	if a == nil || a.s3media == nil || planDay < s3MediaFromPlanDay {
		return setHomeworkSaveProgress(ownerID, studentKey, planDay, section, sheet, "done", "Dibujo guardado.")
	}
	reqID := requestID(r)
	inkCopy := ink
	progress := setHomeworkSaveProgress(ownerID, studentKey, planDay, section, sheet, "queued", "Dibujo guardado. La foto de la hoja espera su turno.")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		key, err := a.writeHomeworkSheet(ctx, ownerID, studentKey, planDay, section, sheet, inkCopy, func(stage, message string) {
			setHomeworkSaveProgress(ownerID, studentKey, planDay, section, sheet, stage, message)
		}, false)
		if err != nil {
			setHomeworkSaveProgress(ownerID, studentKey, planDay, section, sheet, "error", "El dibujo quedó guardado. La foto de la hoja falló.")
			log.Printf("curriculum.homework.sheet request_id=%s err=%s", reqID, err.Error())
			return
		}
		setHomeworkSaveProgress(ownerID, studentKey, planDay, section, sheet, "done", "Dibujo y foto de la hoja listos.")
		if key != "" {
			log.Printf("curriculum.homework.sheet.put request_id=%s key=%s", reqID, key)
		}
	}()
	return progress
}

// publishSavedSheets writes the sheets whose ink was saved before this process
// started. Opening a class only reads that SVG, so those images are still missing.
func (a *App) publishSavedSheets() {
	if a == nil || a.s3media == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	rows, err := a.homeworkInk.Saved(ctx, s3MediaFromPlanDay)
	if err != nil {
		log.Printf("sheet snapshot list: %s", err.Error())
		return
	}
	n := 0
	for _, row := range rows {
		if ctx.Err() != nil {
			return
		}
		key, err := a.writeHomeworkSheet(ctx, row.OwnerUserID, row.StudentKey, row.PlanDay, row.SectionID, row.SheetIndex, row.SVG, nil, true)
		if err != nil {
			log.Printf("sheet snapshot %s %d %s %d: %s", row.StudentKey, row.PlanDay, row.SectionID, row.SheetIndex, err.Error())
			continue
		}
		if key == "" {
			continue
		}
		n++
		log.Printf("sheet snapshot %s", key)
	}
	log.Printf("sheet snapshots %d", n)
}

func (a *App) writeHomeworkSheet(ctx context.Context, ownerID, studentKey string, planDay int, section string, sheet int, ink string, onStage func(stage, message string), keep bool) (string, error) {
	if a == nil || a.s3media == nil || planDay < s3MediaFromPlanDay {
		return "", nil
	}
	pages, ok := pdf.HomeworkSectionSVGs(planDay, section)
	if ok && sheet == len(pages)+1 {
		return "", nil
	}
	if !ok || sheet < 1 || sheet > len(pages) {
		return "", fmt.Errorf("sheet %d", sheet)
	}
	dayID := "d" + strconv.Itoa(planDay)
	sectionKey := eoschoolCurriculumSectionKey(dayID, section)
	head, _, found, err := a.eoschoolCurriculum.ActivityPhotoHead(ctx, ownerID, studentKey, sectionKey)
	if err != nil {
		return "", err
	}
	grade := ""
	var row *EoschoolCurriculumProgressDoc
	if found {
		row = &head
		grade = head.Grade
	}
	attempt := openAttemptNumber(row, sectionKey)
	year := pdf.HomeworkCalendar(planDay).Year()
	key, err := classObjectKey(ownerID, studentKey, grade, section, year, planDay, attempt, homeworkSheetPageBase+sheet)
	if err != nil {
		return "", err
	}
	if keep {
		there, err := a.s3media.exists(ctx, key)
		if err != nil {
			return "", err
		}
		if there {
			return "", nil
		}
	}
	if onStage != nil {
		onStage("raster", "Dibujando la foto de la hoja…")
	}
	body, err := rasterHomeworkWebP(composeHomeworkSVG(pages[sheet-1], ink))
	if err != nil {
		return "", err
	}
	if onStage != nil {
		onStage("upload", "Subiendo la foto de la hoja…")
	}
	if err = a.s3media.put(ctx, key, body, "image/webp"); err != nil {
		return "", err
	}
	return key, nil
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

func rasterHomeworkImage(svg string) (*image.RGBA, error) {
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
	return img, nil
}

func rasterHomeworkWebP(svg string) ([]byte, error) {
	img, err := rasterHomeworkImage(svg)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err = webp.Encode(&buf, img, webp.Options{Quality: homeworkSheetWebpQuality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func composeEvidenceWebP(sheet []byte, photos [][]byte) ([]byte, error) {
	src, err := webp.Decode(bytes.NewReader(sheet))
	if err != nil {
		return nil, err
	}
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Src)
	frames := pdf.HomeworkPhotoFrames()
	if dst.Bounds().Dx() < 1 || dst.Bounds().Dy() < 1 {
		return nil, io.ErrUnexpectedEOF
	}
	sx := float64(dst.Bounds().Dx()) / pdf.HomeworkPageWidthMm
	sy := float64(dst.Bounds().Dy()) / pdf.HomeworkPageHeightMm
	const pad = 1.5
	for i, photo := range photos {
		if i >= len(frames) || len(photo) == 0 {
			continue
		}
		pic, decErr := webp.Decode(bytes.NewReader(photo))
		if decErr != nil {
			continue
		}
		frame := frames[i]
		box := image.Rect(
			int((frame[0]+pad)*sx),
			int((frame[1]+pad)*sy),
			int((frame[0]+frame[2]-pad)*sx),
			int((frame[1]+frame[3]-pad)*sy),
		)
		if box.Dx() < 1 || box.Dy() < 1 {
			continue
		}
		xdraw.BiLinear.Scale(dst, fitPhotoRect(pic.Bounds(), box), pic, pic.Bounds(), xdraw.Over, nil)
	}
	var buf bytes.Buffer
	if err = webp.Encode(&buf, dst, webp.Options{Quality: homeworkSheetWebpQuality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func fitPhotoRect(src, box image.Rectangle) image.Rectangle {
	sw, sh := src.Dx(), src.Dy()
	bw, bh := box.Dx(), box.Dy()
	if sw < 1 || sh < 1 || bw < 1 || bh < 1 {
		return box
	}
	scale := float64(bw) / float64(sw)
	if float64(sh)*scale > float64(bh) {
		scale = float64(bh) / float64(sh)
	}
	w := int(float64(sw)*scale + 0.5)
	h := int(float64(sh)*scale + 0.5)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	x := box.Min.X + (bw-w)/2
	y := box.Min.Y + (bh-h)/2
	return image.Rect(x, y, x+w, y+h)
}

var sheetFaces struct {
	once sync.Once
	reg  *opentype.Font
	bold *opentype.Font
	err  error
	mu   sync.Mutex
	used map[string]font.Face
}

// oksvg draws the paths, but text is painted separately. Follow the nested
// translations and scales emitted by the sheet renderer for illustration labels.
func sheetGroupMatrix(parent rasterx.Matrix2D, transform string) rasterx.Matrix2D {
	for _, op := range strings.Split(transform, ")") {
		name, args, ok := strings.Cut(strings.TrimSpace(op), "(")
		if !ok {
			continue
		}
		var x, y float64
		n, _ := fmt.Sscan(strings.ReplaceAll(args, ",", " "), &x, &y)
		if n == 0 {
			continue
		}
		switch name {
		case "translate":
			parent = parent.Translate(x, y)
		case "scale":
			if n == 1 {
				y = x
			}
			parent = parent.Scale(x, y)
		}
	}
	return parent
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
	groups := []rasterx.Matrix2D{{A: 1, D: 1}}
	for {
		tok, err := dec.Token()
		if err != nil {
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "g" {
				parent := groups[len(groups)-1]
				groups = append(groups, sheetGroupMatrix(parent, attrValue(t.Attr, "transform")))
			} else if t.Name.Local == "text" {
				el := t
				open = &el
			}
		case xml.EndElement:
			if t.Name.Local == "g" {
				groups = groups[:len(groups)-1]
			} else if t.Name.Local == "text" {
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
			group := groups[len(groups)-1]
			x, y := group.Transform(attrFloat(open.Attr, "x"), attrFloat(open.Attr, "y"))
			size := group.D * attrFloat(open.Attr, "font-size")
			if !(size > 0 && size <= viewH) {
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
			switch attrValue(open.Attr, "text-anchor") {
			case "middle":
				d.Dot.X -= d.MeasureString(text) / 2
			case "end":
				d.Dot.X -= d.MeasureString(text)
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
