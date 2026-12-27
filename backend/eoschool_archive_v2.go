package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"image"
	"image/draw"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	xdraw "golang.org/x/image/draw"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

var homeworkV2MathGaps = map[int]bool{
	9: true, 19: true, 20: true, 21: true, 22: true, 30: true,
	43: true, 44: true, 45: true, 46: true, 56: true, 66: true,
	67: true, 68: true, 69: true,
}

func (a *App) homeworkV2ClassForArchive(ctx context.Context, ownerID, studentKey string, planDay int, section string) (homeworkV2SheetDoc, error) {
	var sheet homeworkV2SheetDoc
	if a == nil || a.db == nil {
		generated, err := generateHomeworkV2Level(planDay, section, a.homeworkV2StudentGrade(ctx, ownerID, studentKey))
		return generated, err
	}
	var assign homeworkV2AssignDoc
	err := a.homeworkV2Assign().FindOne(ctx, bson.M{"_id": homeworkV2AssignID(ownerID, studentKey, planDay, section)}).Decode(&assign)
	if err == mongo.ErrNoDocuments {
		return generateHomeworkV2Level(planDay, section, a.homeworkV2StudentGrade(ctx, ownerID, studentKey))
	}
	if err != nil {
		return sheet, err
	}
	err = a.homeworkV2Sheets().FindOne(ctx, bson.M{"_id": assign.SheetID}).Decode(&sheet)
	if err != nil {
		return sheet, err
	}
	return a.currentHomeworkV2Sheet(ctx, planDay, section, sheet), nil
}

func (a *App) buildDayArchiveV2(ctx context.Context, ownerID, studentKey string, planDay int, doc EoschoolCurriculumProgressDoc, beat func(done, total int, step string)) (dayArchive, error) {
	ids := homeworkV2ArchiveSections(planDay, doc.Grade)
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
		class, err := a.homeworkV2ClassForArchive(ctx, ownerID, studentKey, planDay, section)
		if err != nil || (len(class.Sheets) == 0 && len(class.Items) == 0) {
			done++
			report("Dibujando " + label)
			continue
		}
		works, err := a.listHomeworkV2Work(ctx, ownerID, studentKey, planDay, section)
		if err != nil {
			return dayArchive{}, err
		}
		workByItem := map[string]homeworkV2WorkDoc{}
		for _, work := range works {
			workByItem[strconv.Itoa(work.Sheet)+"/"+work.ItemID] = work
		}
		avg := homeworkV2ClassScore(class, works)
		hasScore := false
		score := 0
		if n, ok := avg["count"].(int); ok && n > 0 {
			if v, ok := avg["average"].(int); ok {
				score = v
				hasScore = true
			}
		}
		pages := class.Sheets
		if len(pages) == 0 {
			maxSheet := 1
			for _, item := range class.Items {
				if item.Sheet > maxSheet {
					maxSheet = item.Sheet
				}
			}
			for i := 1; i <= maxSheet; i++ {
				pages = append(pages, homeworkV2Page{Index: i, Kind: pdf.HomeworkKindClass, Header: homeworkV2Header(planDay, section, i), Lattice: homeworkV2Lattice(section, "")})
			}
		}
		sectionPages := []archiveManifestSheet{}
		blankPages := [][]byte{}
		evidence := []archiveManifestFile{}
		manifestItems := []archiveManifestItem{}
		first := true
		for _, page := range pages {
			if ctx.Err() != nil {
				return dayArchive{}, ctx.Err()
			}
			index := page.Index
			if index < 1 {
				index = 1
			}
			report(fmt.Sprintf("Dibujando %s, hoja %d", label, index))
			background := homeworkV2ArchiveSheetSVG(class, page, section, workByItem, false)
			inkSVG := homeworkV2ArchiveInkSVG(class, page, workByItem)
			backgroundName := fmt.Sprintf("%s/fondo-%d.svg", section, index)
			inkName := ""
			if err := add(backgroundName, []byte(background)); err != nil {
				return dayArchive{}, err
			}
			if strings.TrimSpace(inkSVG) != "" {
				inkName = fmt.Sprintf("%s/tinta-%d.svg", section, index)
				if err := add(inkName, []byte(inkSVG)); err != nil {
					return dayArchive{}, err
				}
			}
			blank, err := rasterArchivePage(background, "", nil, nil, index, 0, false, nil)
			if err != nil {
				return dayArchive{}, err
			}
			blankPages = append(blankPages, blank)
			paintedSVG := background
			if inkName != "" {
				paintedSVG = composeHomeworkSVG(background, inkSVG)
			}
			img, err := rasterHomeworkImage(paintedSVG)
			if err != nil {
				return dayArchive{}, err
			}
			if first && hasScore {
				stampSubjectScore(img, score)
			}
			for _, item := range class.Items {
				if item.Sheet != index {
					continue
				}
				work := workByItem[strconv.Itoa(index)+"/"+item.ID]
				if item.Kind == "foto" && validS3ObjectKey(work.PhotoKey) && a.s3media != nil {
					raw, getErr := a.s3media.get(ctx, work.PhotoKey)
					file := archiveManifestFile{Name: item.ID + ".webp", Key: work.PhotoKey}
					if getErr == nil && len(raw) > 0 {
						file.File = section + "/evidencia/" + item.ID + ".webp"
						if err := add(file.File, raw); err != nil {
							return dayArchive{}, err
						}
						paintV2ItemPhoto(img, item, raw)
					}
					evidence = append(evidence, file)
				}
				if score, ok := homeworkV2QuestionScore(work); ok {
					stampRegionScore(img, item.X, item.Y, item.W, item.H, score)
					manifestItems = append(manifestItems, archiveManifestItem{
						Prompt:  item.Text,
						Score:   score,
						Correct: work.Correct,
						Page:    index,
						Region:  item.ID,
						Note:    work.Narration,
					})
				}
			}
			painted, err := jpegPage(img)
			if err != nil {
				return dayArchive{}, err
			}
			first = false
			dayPages = append(dayPages, painted)
			kind := page.Kind
			if kind == "" {
				kind = pdf.HomeworkKindClass
			}
			sectionPages = append(sectionPages, archiveManifestSheet{
				Index: index, Kind: kind, Background: backgroundName, Ink: inkName,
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
		row := archiveManifestSection{
			ID:       section,
			Label:    label,
			Sheets:   sectionPages,
			Evidence: evidence,
			Items:    manifestItems,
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

func homeworkV2ArchiveSheetSVG(class homeworkV2SheetDoc, page homeworkV2Page, section string, works map[string]homeworkV2WorkDoc, withInk bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.2f %.2f">`, homeworkV2PageW, homeworkV2PageH)
	fmt.Fprintf(&b, `<rect width="%.2f" height="%.2f" fill="#ffffff"/>`, homeworkV2PageW, homeworkV2PageH)
	lattice := homeworkV2Lattice(section, page.Lattice)
	lines := lattice == homeworkV2LatticeLines && homeworkV2LinesDay(class.PlanDay, section)
	if lattice == "grid" {
		homeworkV2ArchiveGrid(&b)
	} else if lines {
		homeworkV2ArchiveLines(&b)
	} else {
		homeworkV2ArchiveLattice(&b)
	}
	header := page.Header
	if header == "" {
		header = class.Title
	}
	fmt.Fprintf(&b, `<text x="%.2f" y="8.4" font-size="2.4" font-family="Raleway, sans-serif">%s</text>`, homeworkV2Margin, html.EscapeString(header))
	index := page.Index
	if index < 1 {
		index = 1
	}
	for _, item := range class.Items {
		if item.Sheet != index {
			continue
		}
		homeworkV2ArchiveItem(&b, item, lines)
		if withInk {
			work := works[strconv.Itoa(index)+"/"+item.ID]
			homeworkV2ArchiveInk(&b, item, work)
		}
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func homeworkV2ArchiveInkSVG(class homeworkV2SheetDoc, page homeworkV2Page, works map[string]homeworkV2WorkDoc) string {
	var b strings.Builder
	index := page.Index
	if index < 1 {
		index = 1
	}
	wrote := false
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.2f %.2f">`, homeworkV2PageW, homeworkV2PageH)
	for _, item := range class.Items {
		if item.Sheet != index {
			continue
		}
		work := works[strconv.Itoa(index)+"/"+item.ID]
		if homeworkV2ArchiveInk(&b, item, work) {
			wrote = true
		}
	}
	b.WriteString(`</svg>`)
	if !wrote {
		return ""
	}
	return b.String()
}

func homeworkV2ArchiveItem(b *strings.Builder, item homeworkV2Item, lines bool) {
	if strings.TrimSpace(item.SVG) != "" {
		fmt.Fprintf(b, `<g transform="translate(%.2f %.2f)">%s</g>`, item.X, item.Y, inkInner(item.SVG))
		return
	}
	if strings.TrimSpace(item.Text) == "" || item.Kind == "mat" {
		return
	}
	homeworkV2ArchiveText(b, item, lines)
}

func homeworkV2ArchiveInk(b *strings.Builder, item homeworkV2Item, work homeworkV2WorkDoc) bool {
	svg := strings.TrimSpace(work.SVG)
	if svg == "" || !validHomeworkInkSVG(svg) || !homeworkInkHasPaths(svg) {
		return false
	}
	x, y := item.X, item.Y
	if work.W >= 4 && work.H >= 3 {
		x, y = work.X, work.Y
	}
	fmt.Fprintf(b, `<g transform="translate(%.2f %.2f)">%s</g>`, x, y, inkInner(svg))
	return true
}

func homeworkV2ArchiveText(b *strings.Builder, item homeworkV2Item, lines bool) {
	size := 2.6
	lineH := 3.3
	pad := 0.8
	if lines {
		size = 4
		lineH = homeworkV2Line
		pad = 0
	}
	maxW := item.W - 2*pad
	if maxW < 4 {
		maxW = item.W
		pad = 0
	}
	maxH := item.H - pad
	if item.PromptH > 0 && item.PromptH < item.H {
		maxH = item.PromptH
	}
	wrapped := homeworkV2WrapText(item.Text, maxW, size)
	if lines {
		wrapped = pdf.WrapLinesText(item.Text, maxW, false)
	}
	y := item.Y + pad + size
	if lines {
		y = item.Y + homeworkV2LinePad + 3
	}
	for _, line := range wrapped {
		if y > item.Y+maxH {
			break
		}
		fmt.Fprintf(b, `<text x="%.2f" y="%.2f" font-size="%.2f" font-family="Raleway, sans-serif">%s</text>`, item.X+pad, y, size, html.EscapeString(line))
		y += lineH
	}
}

func homeworkV2WrapText(text string, maxW, size float64) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var out []string
	charW := size * 0.48
	if charW < 0.8 {
		charW = 0.8
	}
	limit := int(maxW / charW)
	if limit < 4 {
		limit = 4
	}
	for _, para := range strings.Split(text, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := words[0]
		for _, word := range words[1:] {
			next := line + " " + word
			if utf8.RuneCountInString(next) <= limit {
				line = next
				continue
			}
			out = append(out, line)
			line = word
		}
		out = append(out, line)
	}
	return out
}

func homeworkV2ArchiveLines(b *strings.Builder) {
	yEnd := homeworkV2ContentY
	for yEnd+homeworkV2Line <= homeworkV2PageH-homeworkV2Margin+0.001 {
		yEnd += homeworkV2Line
	}
	xRight := homeworkV2PageW - homeworkV2Margin
	for x := homeworkV2Margin + 1.75; x < xRight-0.001; x += 1.75 {
		fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#d8d8d8" stroke-width="0.1" stroke-dasharray="0.9 0.6"/>`, x, homeworkV2ContentY, x, yEnd)
	}
	y := homeworkV2ContentY
	for y+homeworkV2Line <= homeworkV2PageH-homeworkV2Margin+0.001 {
		fmt.Fprintf(b, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="none" stroke="#e4e4e7" stroke-width="0.15"/>`, homeworkV2Margin, y, homeworkV2PageW-2*homeworkV2Margin, homeworkV2Line)
		dashY := y + homeworkV2LinePad + homeworkV2Row - 1.75
		fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#cdcdd0" stroke-width="0.15" stroke-dasharray="0.9 0.6"/>`, homeworkV2Margin, dashY, homeworkV2PageW-homeworkV2Margin, dashY)
		baseY := y + homeworkV2LinePad + homeworkV2Row
		fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#cdcdd0" stroke-width="0.15" stroke-dasharray="0.9 0.6"/>`, homeworkV2Margin, baseY, homeworkV2PageW-homeworkV2Margin, baseY)
		y += homeworkV2Line
	}
}

func homeworkV2ArchiveLattice(b *strings.Builder) {
	y := homeworkV2Margin
	for y+homeworkV2Row <= homeworkV2PageH-homeworkV2Margin+0.001 {
		fmt.Fprintf(b, `<rect x="%.2f" y="%.2f" width="%.2f" height="%.2f" fill="none" stroke="#e4e4e7" stroke-width="0.15"/>`, homeworkV2Margin, y, homeworkV2PageW-2*homeworkV2Margin, homeworkV2Row)
		y += homeworkV2Row + homeworkV2Gap
	}
}

func homeworkV2ArchiveGrid(b *strings.Builder) {
	const cell = 3.0
	const cols = 89
	const rows = 68
	const gridRow = 2
	yTop := homeworkV2Margin + float64(gridRow)*cell
	yBot := homeworkV2Margin + float64(rows)*cell
	for c := 0; c <= cols; c++ {
		leftGap := c > 0 && homeworkV2MathGaps[c-1]
		rightGap := c < cols && homeworkV2MathGaps[c]
		if leftGap && rightGap {
			continue
		}
		x := homeworkV2Margin + float64(c)*cell
		fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#f0f0f0" stroke-width="0.13"/>`, x, yTop, x, yBot)
	}
	for r := gridRow; r <= rows; r++ {
		y := homeworkV2Margin + float64(r)*cell
		c := 0
		for c < cols {
			if homeworkV2MathGaps[c] {
				c++
				continue
			}
			start := c
			for c < cols && !homeworkV2MathGaps[c] {
				c++
			}
			fmt.Fprintf(b, `<line x1="%.2f" y1="%.2f" x2="%.2f" y2="%.2f" stroke="#f0f0f0" stroke-width="0.13"/>`, homeworkV2Margin+float64(start)*cell, y, homeworkV2Margin+float64(c)*cell, y)
		}
	}
}

func paintV2ItemPhoto(dst *image.RGBA, item homeworkV2Item, raw []byte) {
	if dst == nil || len(raw) == 0 {
		return
	}
	pic, ok := decodeArchivePhoto(raw)
	if !ok {
		return
	}
	bounds := dst.Bounds()
	if bounds.Dx() < 1 || bounds.Dy() < 1 {
		return
	}
	sx := float64(bounds.Dx()) / homeworkV2PageW
	sy := float64(bounds.Dy()) / homeworkV2PageH
	const pad = 0.6
	box := image.Rect(
		int((item.X+pad)*sx),
		int((item.Y+pad)*sy),
		int((item.X+item.W-pad)*sx),
		int((item.Y+item.H-pad)*sy),
	)
	if box.Dx() < 1 || box.Dy() < 1 {
		return
	}
	xdraw.BiLinear.Scale(dst, fitPhotoRect(pic.Bounds(), box), pic, pic.Bounds(), draw.Over, nil)
}
