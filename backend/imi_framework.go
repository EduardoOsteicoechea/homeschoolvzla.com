package main

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
)

const (
	gradeDT1          = "DT1"
	levelSlugDT1      = "dt1"
	sectionIMI        = "imi"
	imiFrameworkFrom  = 59
	adminSelfEmail    = "eduardooost@gmail.com"
	adminSelfStudent  = "eduardooost"
	imiMortaHost      = "app.morta.io"
	imiMortaHubPrefix = "https://app.morta.io/hub/a690e3a3-aa56-4a14-bb59-887f9c743b31/document/"
)

type imiSlice struct {
	Doc     string
	Title   string
	Heading string
	URL     string
	Weight  int
}

func isDT1Grade(grade string) bool {
	g := strings.TrimSpace(grade)
	return strings.EqualFold(g, gradeDT1) || strings.EqualFold(g, "DT1 (Design technologist 1)")
}

func homeworkV2GradeLabel(grade string) string {
	if isDT1Grade(grade) {
		return gradeDT1
	}
	grade = strings.TrimSpace(grade)
	if grade == "" {
		return eoschoolCurriculumDefaultGrade
	}
	return grade
}

func homeworkV2HeaderFor(planDay int, section, grade string, sheet int) string {
	header := homeworkV2Header(planDay, section, sheet)
	if !isDT1Grade(grade) {
		return header
	}
	if strings.HasPrefix(header, "3er.") {
		return "DT1." + strings.TrimPrefix(header, "3er.")
	}
	if strings.HasPrefix(header, "1er.") {
		return "DT1." + strings.TrimPrefix(header, "1er.")
	}
	if strings.HasPrefix(header, "2do.") {
		return "DT1." + strings.TrimPrefix(header, "2do.")
	}
	return header
}

func homeworkV2SectionListFor(planDay int, grade string) []map[string]any {
	if isDT1Grade(grade) {
		var out []map[string]any
		if pdf.HomeworkHasSheet(planDay, "bib") {
			out = append(out, map[string]any{"id": "bib", "ready": true})
		}
		if planDay >= imiFrameworkFrom && planDay <= 200 && len(imiFrameworkDays[planDay]) > 0 {
			out = append(out, map[string]any{"id": sectionIMI, "ready": true})
		}
		return out
	}
	return homeworkV2SectionList(planDay)
}

func homeworkV2DayCatalog() []int {
	var days []int
	for day := homeworkV2FromDay; day <= 200; day++ {
		if pdf.HomeworkHasSheet(day, "bib") || pdf.HomeworkHasSheet(day, "mat") || (day >= imiFrameworkFrom && len(imiFrameworkDays[day]) > 0) {
			days = append(days, day)
		}
	}
	return days
}

func homeworkV2ArchiveSections(planDay int, grade string) []string {
	if isDT1Grade(grade) {
		var ids []string
		if pdf.HomeworkHasSheet(planDay, "bib") {
			ids = append(ids, "bib")
		}
		if planDay >= imiFrameworkFrom && len(imiFrameworkDays[planDay]) > 0 {
			ids = append(ids, sectionIMI)
		}
		return ids
	}
	return pdf.HomeworkSectionIDs(planDay)
}

func generateHomeworkV2Level(planDay int, section, grade string) (homeworkV2SheetDoc, error) {
	section = strings.TrimSpace(section)
	grade = homeworkV2GradeLabel(grade)
	if section == sectionIMI {
		return generateIMIClass(planDay)
	}
	out, err := generateHomeworkV2(planDay, section)
	if err != nil {
		return out, err
	}
	if isDT1Grade(grade) {
		out.Level = gradeDT1
		for i := range out.Sheets {
			out.Sheets[i].Header = homeworkV2HeaderFor(planDay, section, gradeDT1, out.Sheets[i].Index)
		}
	}
	return out, nil
}

func generateIMIClass(planDay int) (homeworkV2SheetDoc, error) {
	var out homeworkV2SheetDoc
	slices := imiFrameworkDays[planDay]
	if planDay < imiFrameworkFrom || planDay > 200 || len(slices) == 0 {
		return out, fmt.Errorf("day")
	}
	out.Title = slices[0].Title
	if slices[0].Heading != "" {
		out.Title = slices[0].Heading
	}
	out.Level = gradeDT1
	out.Section = sectionIMI
	out.PlanDay = planDay
	out.Sheets = []homeworkV2Page{{
		Index: 1, Kind: pdf.HomeworkKindClass,
		Header: homeworkV2HeaderFor(planDay, sectionIMI, gradeDT1, 1), Lattice: "rows",
	}}
	seq := 0
	nextID := func(prefix string) string {
		seq++
		return prefix + fmt.Sprintf("%d", seq)
	}
	out.Items = append(out.Items, homeworkV2Item{
		ID: nextID("t"), Kind: "titulo", Sheet: 1,
		X: 6, Y: 14, W: 60, H: 6,
		Text: "## " + out.Title, Read: true, Section: sectionIMI, PlanDay: planDay,
	})
	out.Items = append(out.Items, homeworkV2Item{
		ID: nextID("p"), Kind: "parrafo", Sheet: 1,
		X: 6, Y: 21, W: 60, H: 12,
		Text: "Lee el IMI Framework de este día. El recuadro abre la misma sección en Morta.",
		Read: true, Section: sectionIMI, PlanDay: planDay,
	})
	for _, slice := range slices {
		if !validIMIFrameURL(slice.URL) {
			continue
		}
		heading := strings.TrimSpace(slice.Heading)
		if heading == "" {
			heading = slice.Title
		}
		out.Items = append(out.Items, homeworkV2Item{
			ID: nextID("t"), Kind: "titulo", Sheet: 1,
			X: 6, Y: 14, W: 60, H: 6,
			Text: "## " + heading, Read: true, Section: sectionIMI, PlanDay: planDay,
		})
		out.Items = append(out.Items, homeworkV2Item{
			ID: nextID("p"), Kind: "parrafo", Sheet: 1,
			X: 6, Y: 21, W: 60, H: 9,
			Text: slice.Title + ". Esta parte entra en la lectura de hoy.",
			Read: true, Section: sectionIMI, PlanDay: planDay,
		})
		out.Items = append(out.Items, homeworkV2Item{
			ID: nextID("f"), Kind: "iframe", Sheet: 1,
			X: 6, Y: 31, W: 60, H: 36,
			Text: heading, Frame: slice.URL, Read: true, Section: sectionIMI, PlanDay: planDay,
		})
	}
	homeworkV2FlowRows(&out)
	homeworkV2SplitOverflowSheets(&out)
	return out, nil
}

func homeworkV2SplitOverflowSheets(doc *homeworkV2SheetDoc) {
	if doc == nil {
		return
	}
	bottom := homeworkV2PageH - homeworkV2Margin
	for step := 0; step < 8; step++ {
		maxSheet := 1
		for _, page := range doc.Sheets {
			if page.Index > maxSheet {
				maxSheet = page.Index
			}
		}
		moved := false
		for i := range doc.Items {
			item := &doc.Items[i]
			if item.Sheet != maxSheet {
				continue
			}
			if item.Y+item.H > bottom+0.05 {
				item.Sheet = maxSheet + 1
				item.Y = homeworkV2ContentY
				moved = true
			}
		}
		if !moved {
			return
		}
		header := homeworkV2HeaderFor(doc.PlanDay, doc.Section, doc.Level, maxSheet+1)
		doc.Sheets = append(doc.Sheets, homeworkV2Page{
			Index: maxSheet + 1, Kind: pdf.HomeworkKindClass, Header: header, Lattice: "rows",
		})
		homeworkV2FlowRows(doc)
	}
}

func validIMIFrameURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host != imiMortaHost {
		return false
	}
	return strings.HasPrefix(u.String(), imiMortaHubPrefix)
}

func (a *App) homeworkV2StudentGrade(ctx context.Context, ownerID, studentKey string) string {
	if a == nil || a.eoschoolCurriculum == nil {
		return eoschoolCurriculumDefaultGrade
	}
	head, found, err := a.eoschoolCurriculum.StudentHead(ctx, ownerID, studentKey)
	if err != nil || !found || strings.TrimSpace(head.Grade) == "" {
		return eoschoolCurriculumDefaultGrade
	}
	return homeworkV2GradeLabel(head.Grade)
}

func staleDT1BibleSheet(planDay int, section string, sheet homeworkV2SheetDoc) bool {
	if section != "bib" || !isDT1Grade(sheet.Level) {
		return false
	}
	want, err := generateHomeworkV2Level(planDay, "bib", gradeDT1)
	if err != nil {
		return false
	}
	if sheet.Title != want.Title || len(sheet.Items) != len(want.Items) {
		return true
	}
	if len(sheet.Items) > 0 && len(want.Items) > 0 && sheet.Items[0].Text != want.Items[0].Text {
		return true
	}
	return false
}

func staleIMISheet(planDay int, section string, sheet homeworkV2SheetDoc) bool {
	if section != sectionIMI {
		return false
	}
	want, err := generateIMIClass(planDay)
	if err != nil {
		return false
	}
	if len(sheet.Items) != len(want.Items) || len(sheet.Sheets) != len(want.Sheets) {
		return true
	}
	for i, item := range sheet.Items {
		wantItem := want.Items[i]
		if item.Kind != wantItem.Kind || item.Frame != wantItem.Frame || item.Text != wantItem.Text || item.H != wantItem.H || item.Sheet != wantItem.Sheet {
			return true
		}
	}
	return false
}
