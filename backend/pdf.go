package main

import (
	"bytes"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

type curriculumDoc struct {
	Weeks []curriculumWeek `json:"weeks"`
}

type curriculumWeek struct {
	Week   int               `json:"week"`
	Blocks []curriculumBlock `json:"blocks"`
}

type curriculumBlock struct {
	CalendarDate string `json:"calendarDate"`
	Bible        struct {
		Days []struct {
			DayInPlan int          `json:"dayInPlan"`
			GenEster  []chapterRef `json:"genEster"`
			JobMal    []chapterRef `json:"jobMal"`
			NT        []chapterRef `json:"nt"`
		} `json:"days"`
	} `json:"bible"`
}

type chapterRef struct {
	Book    string `json:"book"`
	Chapter int    `json:"chapter"`
}

func (a *App) weekPDF(w http.ResponseWriter, r *http.Request) {
	if !a.csrfOK(r) {
		writeErr(w, r, http.StatusForbidden, "forbidden", "Refresh the page and try again.")
		return
	}
	var body struct {
		Week       int    `json:"week"`
		StudentKey string `json:"studentKey"`
	}
	if readJSON(r, &body) != nil || body.Week < 1 {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Check the form and try again.")
		return
	}
	if body.StudentKey != "" {
		if _, ok := a.requireStudent(w, r, body.StudentKey); !ok {
			return
		}
	} else if _, ok := a.currentUser(r); !ok {
		writeErr(w, r, http.StatusUnauthorized, "unauthorized", "Sign in again.")
		return
	}
	var lines []string
	for _, week := range a.curriculum.Weeks {
		if week.Week != body.Week {
			continue
		}
		lines = append(lines, fmt.Sprintf("Semana %d", week.Week))
		for _, block := range week.Blocks {
			if block.CalendarDate != "" {
				lines = append(lines, block.CalendarDate)
			}
			for _, day := range block.Bible.Days {
				lines = append(lines, fmt.Sprintf("Dia %d", day.DayInPlan))
				for _, ch := range append(append(day.GenEster, day.JobMal...), day.NT...) {
					lines = append(lines, ch.Book+" "+strconv.Itoa(ch.Chapter))
				}
			}
		}
	}
	if len(lines) == 0 {
		writeErr(w, r, http.StatusNotFound, "not_found", "That week is not in the program.")
		return
	}
	pdf := simplePDF(lines)
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("X-Request-ID", w.Header().Get("X-Request-ID"))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdf)
}

func simplePDF(lines []string) []byte {
	var content strings.Builder
	content.WriteString("BT /F1 12 Tf 48 760 Td 14 TL\n")
	for i, line := range lines {
		if i > 0 && i%48 == 0 {
			break
		}
		content.WriteString(pdfString(ascii(line)) + " Tj T*\n")
	}
	content.WriteString("ET\n")
	stream := content.String()
	var buf bytes.Buffer
	write := func(s string) { buf.WriteString(s) }
	write("%PDF-1.4\n")
	offsets := []int{0}
	add := func(obj string) {
		offsets = append(offsets, buf.Len())
		write(obj)
	}
	add("1 0 obj<< /Type /Catalog /Pages 2 0 R >>endobj\n")
	add("2 0 obj<< /Type /Pages /Kids [3 0 R] /Count 1 >>endobj\n")
	add("3 0 obj<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources<< /Font<< /F1 5 0 R >> >> >>endobj\n")
	add(fmt.Sprintf("4 0 obj<< /Length %d >>stream\n%s\nendstream endobj\n", len(stream), stream))
	add("5 0 obj<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>endobj\n")
	start := buf.Len()
	write("xref\n0 6\n0000000000 65535 f \n")
	for _, off := range offsets[1:] {
		write(fmt.Sprintf("%010d 00000 n \n", off))
	}
	write(fmt.Sprintf("trailer<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", start))
	return buf.Bytes()
}

func pdfString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "(", `\(`)
	s = strings.ReplaceAll(s, ")", `\)`)
	return "(" + s + ")"
}

func ascii(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 32 && r < 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}
