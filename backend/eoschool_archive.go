package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"strconv"
	"strings"
	"time"

	"github.com/gen2brain/webp"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
)

var errArchiveEmpty = errors.New("archive empty")
var errArchiveTooBig = errors.New("archive too big")

var archiveSectionLabel = map[string]string{
	"bib": "Biblia",
	"len": "Lenguaje",
	"ide": "Identidad",
	"cie": "Ciencias",
	"mat": "Matemática",
	"eng": "Inglés",
	"ia":  "IA",
}

type dayArchive struct {
	PDF []byte
	Zip []byte
}

type archiveManifest struct {
	PlanDay  int                      `json:"planDay"`
	Grade    string                   `json:"grade"`
	At       string                   `json:"at"`
	Sections []archiveManifestSection `json:"sections"`
}

type archiveManifestSection struct {
	ID       string                 `json:"id"`
	Label    string                 `json:"label"`
	Score    *int                   `json:"score,omitempty"`
	Summary  string                 `json:"summary,omitempty"`
	Sheets   []archiveManifestSheet `json:"sheets"`
	Evidence []archiveManifestFile  `json:"evidence,omitempty"`
	Items    []archiveManifestItem  `json:"items,omitempty"`
}

type archiveManifestSheet struct {
	Index      int    `json:"index"`
	Kind       string `json:"kind"`
	Background string `json:"background"`
	Ink        string `json:"ink,omitempty"`
}

type archiveManifestFile struct {
	Name string `json:"name"`
	Key  string `json:"key,omitempty"`
	File string `json:"file,omitempty"`
}

type archiveManifestItem struct {
	Prompt  string `json:"prompt,omitempty"`
	Answer  string `json:"answer,omitempty"`
	Score   int    `json:"score"`
	Correct *bool  `json:"correct,omitempty"`
	Page    int    `json:"page,omitempty"`
	Region  string `json:"region,omitempty"`
	Note    string `json:"note,omitempty"`
}

func (a *App) buildDayArchive(ctx context.Context, ownerID, studentKey string, planDay int, doc EoschoolCurriculumProgressDoc, beat func(done, total int, step string)) (dayArchive, error) {
	if planDay >= homeworkV2FromDay {
		return a.buildDayArchiveV2(ctx, ownerID, studentKey, planDay, doc, beat)
	}
	ids := pdf.HomeworkSectionIDs(planDay)
	if len(ids) == 0 {
		return dayArchive{}, errArchiveEmpty
	}
	total := len(ids)
	done := 0
	report := func(step string) {
		if beat != nil {
			beat(done, total, step)
		}
	}
	report("Leyendo el día")
	dayID := "d" + strconv.Itoa(planDay)
	var dayPages [][]byte
	manifest := archiveManifest{
		PlanDay: planDay,
		Grade:   doc.Grade,
		At:      time.Now().UTC().Format(time.RFC3339),
	}
	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	written := 0
	add := func(name string, body []byte) error {
		if len(body) == 0 {
			return nil
		}
		if written+len(body) > archiveObjectMax {
			return errArchiveTooBig
		}
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		if _, err = w.Write(body); err != nil {
			return err
		}
		written += len(body)
		return nil
	}
	for _, section := range ids {
		if ctx.Err() != nil {
			return dayArchive{}, ctx.Err()
		}
		label := archiveSectionLabel[section]
		if label == "" {
			label = section
		}
		report("Dibujando " + label)
		key := eoschoolCurriculumSectionKey(dayID, section)
		attempts := []EoschoolHomeworkAttempt{}
		if doc.HomeworkAttempts != nil {
			attempts = doc.HomeworkAttempts[key]
		}
		graded, gradedOK := latestGradedAttempt(attempts)
		var score int
		hasScore := false
		if doc.ActivityScores != nil {
			score, hasScore = doc.ActivityScores[key]
		}
		if !hasScore && gradedOK {
			score = graded.Score
			hasScore = true
		}
		items := []EoschoolActivityItem{}
		summary := ""
		if gradedOK {
			items = graded.Items
			summary = graded.Summary
		} else if doc.ActivityRecords != nil {
			record := doc.ActivityRecords[key]
			items = record.Items
			summary = record.Summary
		}
		names := homeworkPhotoNamesFrom(doc, planDay, section)
		inkBySheet := map[int]string{}
		hasInk := false
		if a.homeworkInk != nil {
			rows, err := a.homeworkInk.List(ctx, ownerID, studentKey, planDay, section)
			if err != nil {
				return dayArchive{}, err
			}
			for _, row := range rows {
				if !validHomeworkInkSVG(row.SVG) || !homeworkInkHasPaths(row.SVG) {
					continue
				}
				inkBySheet[row.SheetIndex] = row.SVG
				hasInk = true
			}
		}
		photos := make([][]byte, len(names))
		evidence := []archiveManifestFile{}
		filled := 0
		for i, name := range names {
			if !validEoschoolActivityPhotoName(name) {
				continue
			}
			objectKey := classPhotoObjectKey(doc, name)
			body, err := a.readClassPhoto(ctx, ownerID, studentKey, dayID, section, name, objectKey)
			file := archiveManifestFile{Name: name, Key: objectKey}
			if err == nil && len(body) > 0 {
				photos[i] = body
				file.File = section + "/evidencia/" + name
				filled++
			}
			evidence = append(evidence, file)
		}
		pages, pagesOK := pdf.HomeworkSectionPages(planDay, section)
		if pagesOK {
			pages = a.applyStoredUnits(ctx, planDay, section, pages)
		} else {
			pages = nil
		}
		if !hasInk && !hasScore && !gradedOK && filled == 0 && activityPhotosFilled(names) == 0 {
			done++
			report("Dibujando " + label)
			continue
		}
		if len(pages) == 0 && filled == 0 && activityPhotosFilled(names) == 0 {
			done++
			report("Dibujando " + label)
			continue
		}
		sectionPages := []archiveManifestSheet{}
		blankPages := [][]byte{}
		first := true
		for i, page := range pages {
			if ctx.Err() != nil {
				return dayArchive{}, ctx.Err()
			}
			index := i + 1
			report(fmt.Sprintf("Dibujando %s, hoja %d", label, index))
			kind := page.Kind
			regions := page.Regions
			if kind != pdf.HomeworkKindActivity {
				kind = pdf.HomeworkKindClass
				regions = nil
			}
			backgroundName := fmt.Sprintf("%s/fondo-%d.svg", section, index)
			inkName := ""
			if inkBySheet[index] != "" {
				inkName = fmt.Sprintf("%s/tinta-%d.svg", section, index)
			}
			if err := add(backgroundName, []byte(page.SVG)); err != nil {
				return dayArchive{}, err
			}
			if inkName != "" {
				if err := add(inkName, []byte(inkBySheet[index])); err != nil {
					return dayArchive{}, err
				}
			}
			blank, err := rasterArchivePage(page.SVG, "", nil, nil, index, 0, false, nil)
			if err != nil {
				return dayArchive{}, err
			}
			blankPages = append(blankPages, blank)
			showScore := first && hasScore
			painted, err := rasterArchivePage(page.SVG, inkBySheet[index], regions, items, index, score, showScore, nil)
			if err != nil {
				return dayArchive{}, err
			}
			first = false
			dayPages = append(dayPages, painted)
			sectionPages = append(sectionPages, archiveManifestSheet{
				Index: index, Kind: kind, Background: backgroundName, Ink: inkName,
			})
		}
		if homeworkHasEvidence(planDay, section) && activityPhotosFilled(names) > 0 {
			if ctx.Err() != nil {
				return dayArchive{}, ctx.Err()
			}
			index := len(pages) + 1
			report(fmt.Sprintf("Dibujando %s, evidencia", label))
			background := pdf.HomeworkPhotoSVG(planDay, section, index)
			backgroundName := fmt.Sprintf("%s/fondo-%d.svg", section, index)
			if err := add(backgroundName, []byte(background)); err != nil {
				return dayArchive{}, err
			}
			blank, err := rasterArchivePage(background, "", nil, nil, index, 0, false, nil)
			if err != nil {
				return dayArchive{}, err
			}
			blankPages = append(blankPages, blank)
			painted, err := rasterArchivePage(background, inkBySheet[index], nil, nil, index, score, first && hasScore, photos)
			if err != nil {
				return dayArchive{}, err
			}
			dayPages = append(dayPages, painted)
			inkName := ""
			if inkBySheet[index] != "" {
				inkName = fmt.Sprintf("%s/tinta-%d.svg", section, index)
				if err := add(inkName, []byte(inkBySheet[index])); err != nil {
					return dayArchive{}, err
				}
			}
			sectionPages = append(sectionPages, archiveManifestSheet{
				Index: index, Kind: pdf.HomeworkKindEvidence, Background: backgroundName, Ink: inkName,
			})
		}
		if len(blankPages) > 0 {
			blankPDF, err := pdf.BuildRasterPDF(blankPages, pdf.HomeworkPageWidthMm, pdf.HomeworkPageHeightMm)
			if err != nil {
				return dayArchive{}, err
			}
			if err := add(section+"/fondo.pdf", blankPDF); err != nil {
				return dayArchive{}, err
			}
		}
		for _, file := range evidence {
			if file.File == "" {
				continue
			}
			raw := photoByName(names, photos, file.Name)
			if err := add(file.File, raw); err != nil {
				return dayArchive{}, err
			}
		}
		row := archiveManifestSection{
			ID:       section,
			Label:    archiveSectionLabel[section],
			Summary:  summary,
			Sheets:   sectionPages,
			Evidence: evidence,
			Items:    archiveManifestItems(items),
		}
		if row.Label == "" {
			row.Label = section
		}
		if hasScore {
			n := score
			row.Score = &n
		}
		manifest.Sections = append(manifest.Sections, row)
		done++
		report("Dibujando " + label)
	}
	if len(dayPages) == 0 {
		return dayArchive{}, errArchiveEmpty
	}
	done = total
	report("Armando el PDF")
	dayPDF, err := pdf.BuildRasterPDF(dayPages, pdf.HomeworkPageWidthMm, pdf.HomeworkPageHeightMm)
	if err != nil {
		return dayArchive{}, err
	}
	if len(dayPDF) > archiveObjectMax {
		return dayArchive{}, errArchiveTooBig
	}
	body, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return dayArchive{}, err
	}
	if err := add("manifiesto.json", body); err != nil {
		return dayArchive{}, err
	}
	if err := zw.Close(); err != nil {
		return dayArchive{}, err
	}
	if zipBuf.Len() > archiveObjectMax {
		return dayArchive{}, errArchiveTooBig
	}
	return dayArchive{PDF: dayPDF, Zip: zipBuf.Bytes()}, nil
}

func photoByName(names []string, photos [][]byte, name string) []byte {
	for i, item := range names {
		if item == name && i < len(photos) {
			return photos[i]
		}
	}
	return nil
}

func archiveManifestItems(items []EoschoolActivityItem) []archiveManifestItem {
	out := make([]archiveManifestItem, 0, len(items))
	for _, item := range items {
		score, ok := archiveItemScore(item)
		if !ok && strings.TrimSpace(item.Answer) == "" && strings.TrimSpace(item.Prompt) == "" {
			continue
		}
		if !ok {
			score = item.Score
		}
		out = append(out, archiveManifestItem{
			Prompt:  item.Prompt,
			Answer:  item.Answer,
			Score:   score,
			Correct: item.Correct,
			Page:    item.Page,
			Region:  item.Region,
			Note:    item.Note,
		})
	}
	return out
}

func archiveItemScore(item EoschoolActivityItem) (int, bool) {
	if item.Correct == nil && item.Score == 0 {
		return 0, false
	}
	score := item.Score
	if item.Correct != nil && score == 0 && *item.Correct {
		score = 100
	}
	if score < 0 || score > 100 {
		return 0, false
	}
	return score, true
}

func scoresForRegion(items []EoschoolActivityItem, page int, id string) []int {
	if id == "" {
		return nil
	}
	var out []int
	for _, item := range items {
		if item.Page != page || item.Region != id {
			continue
		}
		score, ok := archiveItemScore(item)
		if ok {
			out = append(out, score)
		}
	}
	return out
}

func rasterArchivePage(background, ink string, regions []pdf.HomeworkRegion, items []EoschoolActivityItem, page, subjectScore int, showSubject bool, photos [][]byte) ([]byte, error) {
	svg := background
	if strings.TrimSpace(ink) != "" {
		svg = composeHomeworkSVG(background, ink)
	}
	img, err := rasterHomeworkImage(svg)
	if err != nil {
		return nil, err
	}
	if showSubject {
		stampSubjectScore(img, subjectScore)
	}
	for _, region := range regions {
		scores := scoresForRegion(items, page, region.ID)
		if len(scores) == 0 {
			continue
		}
		if region.Dictate && len(region.Lines) > 1 && len(scores) > 1 {
			n := len(region.Lines)
			if n > len(scores) {
				n = len(scores)
			}
			for i := 0; i < n; i++ {
				line := region.Lines[i]
				stampRegionScore(img, line.X, line.Y, line.W, line.H, scores[i])
			}
			continue
		}
		stampRegionScore(img, region.X, region.Y, region.W, region.H, scores[len(scores)-1])
	}
	if len(photos) > 0 {
		paintEvidencePhotos(img, photos)
	}
	return jpegPage(img)
}

func jpegPage(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 82}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func stampSubjectScore(img *image.RGBA, score int) {
	stampScoreBoxAt(img, pdf.HomeworkPageWidthMm-pdf.HomeworkMarginMm-8, 2, 8, 4.2, score)
}

func stampRegionScore(img *image.RGBA, x, y, w, h float64, score int) {
	boxW := w
	if boxW > 8 {
		boxW = 8
	}
	boxH := h
	if boxH > 4.2 {
		boxH = 4.2
	}
	if boxW <= 0 || boxH <= 0 {
		return
	}
	stampScoreBoxAt(img, x+w-boxW, y, boxW, boxH, score)
}

func stampScoreBoxAt(img *image.RGBA, xMm, yMm, wMm, hMm float64, score int) {
	if img == nil || score < 0 || score > 100 || wMm <= 0 || hMm <= 0 {
		return
	}
	bounds := img.Bounds()
	sx := float64(bounds.Dx()) / pdf.HomeworkPageWidthMm
	sy := float64(bounds.Dy()) / pdf.HomeworkPageHeightMm
	x := bounds.Min.X + int(xMm*sx)
	y := bounds.Min.Y + int(yMm*sy)
	w := int(wMm*sx + 0.5)
	h := int(hMm*sy + 0.5)
	if w < 1 || h < 1 {
		return
	}
	fill, ink := archiveScoreColors(score)
	draw.Draw(img, image.Rect(x, y, x+w, y+h), image.NewUniform(fill), image.Point{}, draw.Src)
	if sheetFaces.err != nil {
		return
	}
	px := float64(h) * 0.62
	if px > float64(w)*0.7 {
		px = float64(w) * 0.45
	}
	face := sheetFace("700", px)
	if face == nil {
		return
	}
	label := strconv.Itoa(score)
	pen := font.Drawer{Dst: img, Src: image.NewUniform(ink), Face: face}
	width := pen.MeasureString(label)
	pen.Dot = fixed.Point26_6{
		X: fixed.I(x) + fixed.I(w)/2 - width/2,
		Y: fixed.I(y) + fixed.Int26_6(float64(h)*0.75*64),
	}
	pen.DrawString(label)
}

func archiveScoreColors(score int) (color.RGBA, color.RGBA) {
	dark := color.RGBA{R: 0x14, G: 0x28, B: 0x1a, A: 0xff}
	if score > 70 {
		return color.RGBA{R: 0x22, G: 0xc5, B: 0x5e, A: 0xff}, dark
	}
	if score >= 50 {
		return color.RGBA{R: 0xea, G: 0xb3, B: 0x08, A: 0xff}, dark
	}
	return color.RGBA{R: 0xb9, G: 0x1c, B: 0x1c, A: 0xff}, color.RGBA{R: 0xf8, G: 0xfa, B: 0xfc, A: 0xff}
}

func paintEvidencePhotos(dst *image.RGBA, photos [][]byte) {
	frames := pdf.HomeworkPhotoFrames()
	if dst == nil || dst.Bounds().Dx() < 1 || dst.Bounds().Dy() < 1 {
		return
	}
	sx := float64(dst.Bounds().Dx()) / pdf.HomeworkPageWidthMm
	sy := float64(dst.Bounds().Dy()) / pdf.HomeworkPageHeightMm
	const pad = 1.5
	for i, raw := range photos {
		if i >= len(frames) || len(raw) == 0 {
			continue
		}
		pic, ok := decodeArchivePhoto(raw)
		if !ok {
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
}

func decodeArchivePhoto(raw []byte) (image.Image, bool) {
	if img, err := webp.Decode(bytes.NewReader(raw)); err == nil && img.Bounds().Dx() > 0 {
		return img, true
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil || img.Bounds().Dx() < 1 {
		return nil, false
	}
	return img, true
}
