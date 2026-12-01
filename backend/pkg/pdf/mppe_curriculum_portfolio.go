package pdf

import (
	"fmt"
	"strings"
)

// MPPEEvidenceImage is one photo page in a portfolio or semester-work PDF.
type MPPEEvidenceImage struct {
	Caption string
	JPEG    []byte
}

// MPPEEvidenceBlock is a run of text followed by photo pages.
type MPPEEvidenceBlock struct {
	Title  string
	Lines  []string
	Images []MPPEEvidenceImage
}

// BuildMPPEEvidencePDF renders letter pages: wrapped text, then one image per photo.
func BuildMPPEEvidencePDF(blocks []MPPEEvidenceBlock) ([]byte, error) {
	pageW := MmToPoints(EoschoolPageWidthMm)
	pageH := MmToPoints(EoschoolPageHeightMm)
	margin := MmToPoints(EoschoolMarginMm)

	type page struct {
		content string
		jpeg    []byte
		jw, jh  int
	}
	var pages []page
	for _, block := range blocks {
		for _, content := range renderEvidenceTextPages(block.Title, block.Lines, pageW, pageH, margin) {
			pages = append(pages, page{content: content})
		}
		for _, image := range block.Images {
			if len(image.JPEG) == 0 {
				continue
			}
			jpegBytes, w, h, err := normalizeColorJPEG(image.JPEG)
			if err != nil || len(jpegBytes) == 0 || w < 1 || h < 1 {
				continue
			}
			pages = append(pages, page{
				content: renderEvidenceImagePage(image.Caption, pageW, pageH, margin, w, h),
				jpeg:    jpegBytes,
				jw:      w,
				jh:      h,
			})
		}
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("no pages")
	}

	var objs [][]byte
	objs = append(objs, nil, nil,
		[]byte("3 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>\nendobj\n"),
		[]byte("4 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>\nendobj\n"),
	)
	kids := make([]string, 0, len(pages))
	nextObj := 5
	for _, p := range pages {
		pageObj := nextObj
		contentObj := nextObj + 1
		nextObj += 2
		kids = append(kids, fmt.Sprintf("%d 0 R", pageObj))
		if len(p.jpeg) > 0 {
			imageObj := nextObj
			nextObj++
			objs = append(objs, []byte(fmt.Sprintf(
				"%d 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Contents %d 0 R /Resources << /Font << /F1 3 0 R /F2 4 0 R >> /XObject << /Im0 %d 0 R >> >> >>\nendobj\n",
				pageObj, pageW, pageH, contentObj, imageObj,
			)))
			objs = append(objs, buildStreamObject(contentObj, p.content))
			objs = append(objs, buildColorJPEGXObject(imageObj, p.jw, p.jh, p.jpeg))
			continue
		}
		objs = append(objs, []byte(fmt.Sprintf(
			"%d 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Contents %d 0 R /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> >>\nendobj\n",
			pageObj, pageW, pageH, contentObj,
		)))
		objs = append(objs, buildStreamObject(contentObj, p.content))
	}
	objs[0] = []byte("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	objs[1] = []byte(fmt.Sprintf(
		"2 0 obj\n<< /Type /Pages /Kids [%s] /Count %d >>\nendobj\n",
		strings.Join(kids, " "), len(pages),
	))
	return assemblePDF(objs), nil
}

type evidenceDraw struct {
	font string
	size float64
	text string
}

func renderEvidenceTextPages(title string, lines []string, pageW, pageH, margin float64) []string {
	maxW := pageW - 2*margin
	var draws []evidenceDraw
	if title = strings.TrimSpace(title); title != "" {
		for _, line := range wrapWordsToWidth(toWinAnsi(title), 16, maxW, true) {
			draws = append(draws, evidenceDraw{"F2", 16, line})
		}
	}
	for _, line := range lines {
		wrapped := wrapWordsToWidth(toWinAnsi(line), 11, maxW, false)
		if len(wrapped) == 0 {
			draws = append(draws, evidenceDraw{"F1", 11, ""})
			continue
		}
		for _, item := range wrapped {
			draws = append(draws, evidenceDraw{"F1", 11, item})
		}
	}
	if len(draws) == 0 {
		return nil
	}
	floor := margin + MmToPoints(8)
	startY := pageH - margin - MmToPoints(16)
	var pages []string
	var sb strings.Builder
	y := startY
	flush := func() {
		if sb.Len() == 0 {
			return
		}
		pages = append(pages, sb.String())
		sb.Reset()
		y = startY
	}
	for _, draw := range draws {
		text := strings.TrimSpace(draw.text)
		step := draw.size + MmToPoints(2.4)
		if text == "" {
			y -= MmToPoints(3)
			continue
		}
		if y-step < floor {
			flush()
		}
		sb.WriteString(fmt.Sprintf("BT /%s %.2f Tf %.2f %.2f Td (%s) Tj ET\n",
			draw.font, draw.size, margin, y, escape(text)))
		y -= step
	}
	flush()
	return pages
}

func renderEvidenceImagePage(caption string, pageW, pageH, margin float64, imgW, imgH int) string {
	var sb strings.Builder
	y := pageH - margin - MmToPoints(8)
	maxW := pageW - 2*margin
	lines := wrapWordsToWidth(toWinAnsi(caption), 9, maxW, false)
	if len(lines) > 4 {
		lines = lines[:4]
		last := strings.TrimSpace(lines[3])
		if len(last) > 3 {
			last = strings.TrimSpace(last[:len(last)-3])
		}
		lines[3] = last + "..."
	}
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		sb.WriteString(fmt.Sprintf("BT /F1 9 Tf %.2f %.2f Td (%s) Tj ET\n", margin, y, escape(line)))
		y -= 9 + MmToPoints(1.2)
	}
	availW := maxW
	availH := y - margin - MmToPoints(4)
	if availH < MmToPoints(20) {
		availH = MmToPoints(20)
	}
	scale := availW / float64(imgW)
	if float64(imgH)*scale > availH {
		scale = availH / float64(imgH)
	}
	drawW := float64(imgW) * scale
	drawH := float64(imgH) * scale
	x := margin + (availW-drawW)/2
	yImg := margin
	sb.WriteString(fmt.Sprintf("q\n%.2f 0 0 %.2f %.2f %.2f cm\n/Im0 Do\nQ\n", drawW, drawH, x, yImg))
	return sb.String()
}
