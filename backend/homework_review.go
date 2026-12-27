package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
)

const reviewVisionSystem = `Lees la hoja impresa de una tarea, con la letra del niño encima de las rayas.
Devuelve solo un objeto JSON, sin markdown, con esta forma:
{"summary":"una frase","items":[{"prompt":"la pregunta impresa","answer":"lo que el niño escribió","correct":true,"narration":""}]}
Reglas:
- Un item por cada respuesta escrita que veas.
- prompt es la pregunta o la cuenta impresa. Cópiala.
- answer es solo la letra del niño. Si la raya está vacía, answer va vacío y correct es false.
- correct es true solo cuando lo escrito se sostiene con la clase impresa.
- Si correct es false, narration es una frase corta en español que dice qué falló, sin dictar la respuesta completa.
- Si correct es true, narration va vacía.
- No inventes letra que no esté en la imagen.`

var reviewJSONFence = regexp.MustCompile("(?s)```(?:json)?\\s*(.*?)\\s*```")

type reviewItem struct {
	Prompt       string   `json:"prompt"`
	Answer       string   `json:"answer"`
	Correct      bool     `json:"correct"`
	Narration    string   `json:"narration"`
	Score        int      `json:"score,omitempty"`
	Cuento       string   `json:"cuento,omitempty"`
	Reasoning    string   `json:"reasoning,omitempty"`
	Writing      []string `json:"writing,omitempty"`
	WritingScore *int     `json:"writingScore,omitempty"`
	Page         int      `json:"page,omitempty"`
	Region       string   `json:"region,omitempty"`
}

type reviewRead struct {
	Summary string       `json:"summary"`
	Items   []reviewItem `json:"items"`
}

func parseReviewRead(raw string) (reviewRead, error) {
	text := strings.TrimSpace(raw)
	if m := reviewJSONFence.FindStringSubmatch(text); len(m) == 2 {
		text = strings.TrimSpace(m[1])
	}
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return reviewRead{}, fmt.Errorf("no json object")
	}
	var out reviewRead
	if err := json.Unmarshal([]byte(text[start:end+1]), &out); err != nil {
		return reviewRead{}, err
	}
	clean := make([]reviewItem, 0, len(out.Items))
	for _, item := range out.Items {
		item.Prompt = strings.TrimSpace(item.Prompt)
		item.Answer = strings.TrimSpace(item.Answer)
		item.Narration = strings.TrimSpace(item.Narration)
		if item.Prompt == "" && item.Answer == "" {
			continue
		}
		if item.Answer == "" {
			item.Correct = false
		}
		if item.Correct {
			item.Narration = ""
		}
		clean = append(clean, item)
		if len(clean) == 80 {
			break
		}
	}
	out.Items = clean
	out.Summary = strings.TrimSpace(out.Summary)
	if len(out.Items) == 0 {
		return reviewRead{}, fmt.Errorf("empty read")
	}
	return out, nil
}

func reviewFills(read reviewRead) []pdf.ClassRetryAnswer {
	out := make([]pdf.ClassRetryAnswer, 0, len(read.Items))
	for _, item := range read.Items {
		note := item.Narration
		if !item.Correct && note == "" {
			if item.Answer == "" {
				note = "No se pudo leer lo que escribiste. Hazla de nuevo con letra clara."
			} else {
				note = "Esta quedó en blanco. Vuelve a leer la clase y escríbela otra vez."
			}
		}
		out = append(out, pdf.ClassRetryAnswer{
			Prompt:    item.Prompt,
			Answer:    item.Answer,
			Correct:   item.Correct,
			Narration: note,
		})
	}
	return out
}

func activityItemMean(items []EoschoolActivityItem) int {
	if len(items) == 0 {
		return 0
	}
	sum := 0
	for _, item := range items {
		score := item.Score
		if score == 0 && item.Correct != nil && *item.Correct {
			score = 100
		}
		if score < 0 {
			score = 0
		}
		if score > 100 {
			score = 100
		}
		sum += score
	}
	return int(math.Round(float64(sum) / float64(len(items))))
}

func sameReviewSlot(item EoschoolActivityItem, page int, region, prompt string) bool {
	if region != "" && item.Region == region && (item.Page == 0 || item.Page == page) {
		return true
	}
	return prompt != "" && item.Prompt == prompt && (item.Page == 0 || item.Page == page)
}

func (a *App) mergeRegionReview(ctx context.Context, ownerID, studentKey string, planDay int, section string, item reviewItem) ([]EoschoolActivityItem, int, error) {
	if a.eoschoolCurriculum == nil {
		return nil, 0, errEoschoolCurriculumStudentNotFound
	}
	closed, err := a.reviewDayClosed(ctx, ownerID, studentKey, planDay, section)
	if err != nil {
		return nil, 0, err
	}
	if closed {
		return nil, 0, errHomeworkFrozen
	}
	read := reviewRead{Items: []reviewItem{item}}
	record, err := normalizeEoschoolActivityRecord(reviewRecord("", "", read), studentKey, fmt.Sprintf("d%d", planDay), section)
	if err != nil {
		return nil, 0, err
	}
	if len(record.Items) == 0 {
		return nil, 0, errEoschoolActivityRecord
	}
	next := record.Items[0]
	key := eoschoolCurriculumSectionKey(fmt.Sprintf("d%d", planDay), section)
	doc, found, err := a.eoschoolCurriculum.GetWithoutInks(ctx, ownerID, studentKey)
	if err != nil {
		return nil, 0, err
	}
	if !found {
		doc, err = a.eoschoolCurriculum.GetOrCreate(ctx, ownerID, studentKey)
		if err != nil {
			return nil, 0, err
		}
	}
	list := doc.HomeworkAttempts[key]
	retry := 0
	if doc.HomeworkRetry != nil {
		retry = doc.HomeworkRetry[key]
	}
	n, err := homeworkReviewTarget(list, retry)
	if err != nil {
		return nil, 0, err
	}
	var attempt EoschoolHomeworkAttempt
	for _, row := range list {
		if row.N == n {
			attempt = row
			break
		}
	}
	attempt.N = n
	attempt.Inks = nil
	attempt.At = time.Now().UTC()
	replaced := false
	for i, row := range attempt.Items {
		if sameReviewSlot(row, next.Page, next.Region, next.Prompt) {
			attempt.Items[i] = next
			replaced = true
			break
		}
	}
	if !replaced {
		attempt.Items = append(attempt.Items, next)
	}
	score := activityItemMean(attempt.Items)
	attempt.Score = score
	if strings.TrimSpace(attempt.Summary) == "" {
		attempt.Summary = record.Summary
	}
	record.Items = attempt.Items
	record.Summary = attempt.Summary
	if err := a.eoschoolCurriculum.MergeGradedAttempt(ctx, ownerID, studentKey, key, attempt, record, score, true, true, false); err != nil {
		return nil, 0, err
	}
	return attempt.Items, score, nil
}

func reviewMean(items []reviewItem) int {
	if len(items) == 0 {
		return 0
	}
	sum := 0
	for _, item := range items {
		score := item.Score
		if score == 0 && item.Correct {
			score = 100
		}
		if score < 0 {
			score = 0
		}
		if score > 100 {
			score = 100
		}
		sum += score
	}
	return int(math.Round(float64(sum) / float64(len(items))))
}

func reviewPercent(fills []pdf.ClassRetryAnswer) int {
	if len(fills) == 0 {
		return 0
	}
	ok := 0
	for _, fill := range fills {
		if fill.Correct {
			ok++
		}
	}
	return int(math.Round(float64(ok) * 100 / float64(len(fills))))
}

func openAttemptNumber(row *EoschoolCurriculumProgressDoc, key string) int {
	if row != nil && row.HomeworkRetry != nil && row.HomeworkRetry[key] >= 2 {
		return row.HomeworkRetry[key]
	}
	return 1
}

func applyLatestAttemptGrades(scores map[string]int, notes map[string]string, records map[string]EoschoolActivityRecord, attempts map[string][]EoschoolHomeworkAttempt) {
	if scores == nil || records == nil {
		return
	}
	for key, list := range attempts {
		latest, ok := latestGradedAttempt(list)
		if !ok {
			continue
		}
		scores[key] = latest.Score
		summary := clipEoschoolText(latest.Summary, eoschoolActivitySummaryMax)
		if notes != nil && summary != "" {
			notes[key] = summary
		}
		rec := records[key]
		rec.Summary = summary
		rec.Items = append([]EoschoolActivityItem(nil), latest.Items...)
		if rec.Kind == "" {
			rec.Kind = "prose"
		}
		records[key] = rec
	}
}

func attemptCarriesGrade(item EoschoolHomeworkAttempt) bool {
	if item.N < 1 {
		return false
	}
	if item.Score > 0 {
		return true
	}
	for _, row := range item.Items {
		if row.Correct != nil {
			return true
		}
	}
	return strings.TrimSpace(item.Summary) != "" && len(item.Items) > 0
}

func latestGradedAttempt(list []EoschoolHomeworkAttempt) (EoschoolHomeworkAttempt, bool) {
	var found EoschoolHomeworkAttempt
	ok := false
	for _, item := range list {
		if !attemptCarriesGrade(item) {
			continue
		}
		if !ok || item.N > found.N {
			found = item
			ok = true
		}
	}
	return found, ok
}

func latestAttemptNumber(list []EoschoolHomeworkAttempt) int {
	latest := 0
	for _, item := range list {
		if item.N > latest {
			latest = item.N
		}
	}
	return latest
}

func homeworkAttemptFrozen(doc *EoschoolCurriculumProgressDoc, key string) bool {
	if doc == nil || len(doc.HomeworkAttempts[key]) == 0 {
		return false
	}
	latest := latestAttemptNumber(doc.HomeworkAttempts[key])
	retry := 0
	if doc.HomeworkRetry != nil {
		retry = doc.HomeworkRetry[key]
	}
	return retry <= latest
}

// homeworkReviewTarget is the attempt a new reading writes.
// While the school day is still open, a later reading replaces that attempt.
func homeworkReviewTarget(attempts []EoschoolHomeworkAttempt, retry int) (int, error) {
	row := &EoschoolCurriculumProgressDoc{
		HomeworkRetry:    map[string]int{"k": retry},
		HomeworkAttempts: map[string][]EoschoolHomeworkAttempt{"k": attempts},
	}
	n := reviewTargetNumber(row, "k")
	if n < 1 {
		return 0, errHomeworkFrozen
	}
	return n, nil
}

func placeHomeworkReview(row *EoschoolCurriculumProgressDoc, key string, attempt EoschoolHomeworkAttempt, record EoschoolActivityRecord, score int) (int, error) {
	retry := 0
	if row.HomeworkRetry != nil {
		retry = row.HomeworkRetry[key]
	}
	n, err := homeworkReviewTarget(row.HomeworkAttempts[key], retry)
	if err != nil {
		return 0, err
	}
	attempt.N = n
	attempt.Score = score
	attempt.Summary = record.Summary
	attempt.Items = record.Items
	applyEoschoolActivityRecord(row, key, record, &score)
	upsertHomeworkAttempt(row, key, attempt)
	return n, nil
}

func reviewTargetNumber(row *EoschoolCurriculumProgressDoc, key string) int {
	if row == nil {
		return 1
	}
	latest := latestAttemptNumber(row.HomeworkAttempts[key])
	if latest == 0 {
		return 1
	}
	open := openAttemptNumber(row, key)
	if open > latest {
		return open
	}
	return latest
}

func homeworkAttemptCatalog(doc *EoschoolCurriculumProgressDoc, key string, sheets int) ([]map[string]any, int, int) {
	stored := []EoschoolHomeworkAttempt{}
	retry := 0
	if doc != nil {
		if doc.HomeworkAttempts != nil {
			stored = doc.HomeworkAttempts[key]
		}
		if doc.HomeworkRetry != nil {
			retry = doc.HomeworkRetry[key]
		}
	}
	latest := latestAttemptNumber(stored)
	list := make([]map[string]any, 0, len(stored)+1)
	for _, item := range stored {
		kind := "writing"
		if item.N == 1 {
			kind = "drawing"
		}
		list = append(list, map[string]any{
			"n":        item.N,
			"kind":     kind,
			"score":    item.Score,
			"graded":   true,
			"readOnly": true,
			"open":     false,
			"sheets":   sheets,
		})
	}
	open := 0
	if retry > latest {
		open = retry
		list = append(list, map[string]any{
			"n":        retry,
			"kind":     "writing",
			"score":    0,
			"graded":   false,
			"readOnly": false,
			"open":     true,
			"sheets":   sheets,
		})
	}
	return list, len(list), open
}

func upsertHomeworkAttempt(row *EoschoolCurriculumProgressDoc, key string, attempt EoschoolHomeworkAttempt) {
	if row.HomeworkAttempts == nil {
		row.HomeworkAttempts = map[string][]EoschoolHomeworkAttempt{}
	}
	list := row.HomeworkAttempts[key]
	replaced := false
	for i := range list {
		if list[i].N == attempt.N {
			if len(attempt.Inks) == 0 {
				attempt.Inks = list[i].Inks
			}
			list[i] = attempt
			replaced = true
			break
		}
	}
	if !replaced {
		list = append(list, attempt)
	}
	if len(list) > 6 {
		list = list[len(list)-6:]
	}
	row.HomeworkAttempts[key] = list
}

func homeworkAttemptsPublic(in map[string][]EoschoolHomeworkAttempt) map[string][]EoschoolHomeworkAttempt {
	if len(in) == 0 {
		return map[string][]EoschoolHomeworkAttempt{}
	}
	out := make(map[string][]EoschoolHomeworkAttempt, len(in))
	for key, list := range in {
		cleaned := make([]EoschoolHomeworkAttempt, len(list))
		for i, item := range list {
			item.Inks = nil
			cleaned[i] = item
		}
		out[key] = cleaned
	}
	return out
}

func fillsFromAttempt(list []EoschoolHomeworkAttempt, n int) []pdf.ClassRetryAnswer {
	var found *EoschoolHomeworkAttempt
	for i := range list {
		if list[i].N == n {
			found = &list[i]
		}
	}
	if found == nil {
		return nil
	}
	out := make([]pdf.ClassRetryAnswer, 0, len(found.Items))
	for _, item := range found.Items {
		if item.Kind != "" && item.Kind != "text" {
			continue
		}
		correct := item.Correct != nil && *item.Correct
		out = append(out, pdf.ClassRetryAnswer{
			Prompt:    item.Prompt,
			Answer:    item.Answer,
			Correct:   correct,
			Narration: item.Note,
		})
	}
	return out
}

func reviewPrompt(section string, questions []string, reprint bool) string {
	var b strings.Builder
	b.WriteString("Materia: ")
	b.WriteString(reviewSubjectName(section))
	b.WriteString(".\n")
	if reprint {
		b.WriteString("La hoja ya trae impresas, en la letra de la hoja, las respuestas que salieron bien. Eso no es letra nueva. Califica la letra nueva de las rayas en blanco y deja correctas las que ya vienen impresas.\n")
	}
	if len(questions) == 0 {
		b.WriteString("La hoja puede ser una planilla de cuentas o de figuras. Lee cada cuenta y lo que el niño escribió.\n")
	} else {
		b.WriteString("Preguntas impresas, en orden:\n")
		for i, q := range questions {
			fmt.Fprintf(&b, "%d. %s\n", i+1, q)
		}
	}
	b.WriteString("Lee las imágenes y devuelve el JSON.")
	return b.String()
}

func reviewTranscript(planDay int, section, summary string, fills []pdf.ClassRetryAnswer) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s. Día %d.\n", reviewSubjectName(section), planDay)
	if summary != "" {
		b.WriteString(summary)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	for i, fill := range fills {
		fmt.Fprintf(&b, "%d. %s\n", i+1, strings.TrimSpace(fill.Prompt))
		wrote := strings.TrimSpace(fill.Answer)
		if wrote == "" {
			b.WriteString("No se leyó letra.\n")
		} else {
			b.WriteString("Escribió: ")
			b.WriteString(wrote)
			b.WriteString(".\n")
		}
		if fill.Correct {
			b.WriteString("Quedó bien.\n\n")
			continue
		}
		b.WriteString(strings.TrimSpace(fill.Narration))
		b.WriteString("\n\n")
	}
	return strings.TrimSpace(b.String())
}

func reviewSubjectName(section string) string {
	names := map[string]string{
		"bib": "Biblia",
		"len": "Lenguaje",
		"ide": "Identidad",
		"cie": "Ciencias",
		"mat": "Matemática",
		"eng": "Inglés",
		"ia":  "IA",
	}
	if name := names[section]; name != "" {
		return name
	}
	return section
}

func reviewRecord(summary, transcript string, read reviewRead) EoschoolActivityRecord {
	fills := reviewFills(read)
	if strings.TrimSpace(summary) == "" {
		blank := 0
		for _, fill := range fills {
			if !fill.Correct {
				blank++
			}
		}
		summary = fmt.Sprintf("Escribió %d respuestas. %d quedaron en blanco.", len(fills), blank)
	}
	items := make([]EoschoolActivityItem, 0, len(fills))
	for i, fill := range fills {
		ok := fill.Correct
		score := 0
		page := 0
		region := ""
		if i < len(read.Items) {
			score = read.Items[i].Score
			page = read.Items[i].Page
			region = read.Items[i].Region
		}
		if score == 0 && ok {
			score = 100
		}
		if score < 0 {
			score = 0
		}
		if score > 100 {
			score = 100
		}
		items = append(items, EoschoolActivityItem{
			Kind:    "text",
			Prompt:  fill.Prompt,
			Answer:  fill.Answer,
			Correct: &ok,
			Note:    fill.Narration,
			Score:   score,
			Page:    page,
			Region:  region,
		})
	}
	return EoschoolActivityRecord{
		Summary: summary,
		Rewrite: transcript,
		Kind:    "prose",
		Items:   items,
	}
}
