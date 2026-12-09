package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	reviewCriteriaGrade = "3er-grado"
	reviewCriteriaMax   = 24
	reviewCriteriaRunes = 400
)

const reviewJudgeSystem = `Eres el evaluador de Homeschool Venezuela.
Devuelves solo este JSON, sin markdown y sin texto alrededor: {"score":0,"narration":""}
Suspende tu juicio propio.
La nota sale solo de los criterios, leídos contra el contenido, el objetivo y el aprendizaje de la clase.
Una frase general no cumple un criterio que pide un hecho concreto.
score es un entero del 0 al 100.
narration es una frase corta en español que dice qué criterio no se cumplió, sin dar la respuesta completa.
Si score es 100, narration es "".`

const reviewDrawSystem = `Eres el evaluador de Homeschool Venezuela.
Devuelves solo este JSON, sin markdown y sin texto alrededor: {"score":0,"narration":"","visto":""}
Suspende tu juicio propio.
La nota sale solo de los criterios, leídos contra el contenido, el objetivo y el aprendizaje de la clase.
visto son tres o cuatro palabras de lo que sí se ve. No inventes trazos.
score es un entero del 0 al 100.
narration es una frase corta en español que dice qué criterio no se cumplió, sin dar la respuesta completa.
Si score es 100, narration es "".`

type reviewCriteriaDoc struct {
	ID       string              `bson:"_id"`
	Global   []string            `bson:"global"`
	Sections map[string][]string `bson:"sections"`
}

type reviewPack struct {
	global      []string
	mine        []string
	theme       string
	dayHits     int
	dayMisses   int
	classHits   int
	classMisses int
}

type reviewPackKey struct{}

func reviewCriteriaSections() []string {
	return []string{"bib", "len", "ide", "cie", "mat", "eng", "ia"}
}

func (a *App) reviewCriteriaCollection() *mongo.Collection {
	if a == nil || a.db == nil {
		return nil
	}
	return a.db.Collection("review_criteria")
}

func cleanCriteriaList(lines []string) []string {
	out := make([]string, 0, len(lines))
	seen := map[string]struct{}{}
	for _, line := range lines {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			continue
		}
		if utf8.RuneCountInString(line) > reviewCriteriaRunes {
			line = string([]rune(line)[:reviewCriteriaRunes])
		}
		if _, ok := seen[line]; ok {
			continue
		}
		seen[line] = struct{}{}
		out = append(out, line)
		if len(out) == reviewCriteriaMax {
			break
		}
	}
	return out
}

func emptyCriteria(grade string) reviewCriteriaDoc {
	sections := map[string][]string{}
	for _, id := range reviewCriteriaSections() {
		sections[id] = []string{}
	}
	return reviewCriteriaDoc{ID: grade, Global: []string{}, Sections: sections}
}

func starterCriteria(grade string) reviewCriteriaDoc {
	doc := emptyCriteria(grade)
	doc.Global = []string{
		"La respuesta dice el hecho concreto que pide la pregunta. Una idea del mismo tema, sin ese hecho, no cumple.",
		"Si la clase nombra una persona, un objeto, un número o una acción, la respuesta lo nombra cuando la pregunta lo pide.",
		"Una frase que serviría para otra pregunta de la misma clase no cumple.",
		"No inventa datos que la clase no trae.",
	}
	doc.Sections["bib"] = []string{
		"Nombra el episodio o el pasaje que la pregunta pide, no solo el tema.",
		"Si se pide quién, qué hizo o qué pasó, la respuesta trae ese dato del relato.",
		"Una moraleja general no cumple si la pregunta pide el hecho.",
	}
	doc.Sections["len"] = []string{
		"La oración dice quién hace algo y qué hace.",
		"Usa la palabra o la letra que la clase pide.",
		"Se lee como frase, no como una lista de palabras sueltas.",
	}
	doc.Sections["ide"] = []string{
		"Nombra el hecho, el lugar o la persona que la pregunta pide.",
		"Distingue el dato de una opinión general.",
		"Si la clase da una fecha o un nombre, la respuesta lo trae cuando la pregunta lo pide.",
	}
	doc.Sections["cie"] = []string{
		"Dice qué se observa o qué cambia, no solo el nombre del tema.",
		"Separa lo que se vio de lo que se imagina.",
		"Si se pide una causa, dice la causa y el efecto.",
	}
	doc.Sections["mat"] = []string{
		"El número es el de la cuenta, no uno cercano.",
		"En una multiplicación larga, cada línea corresponde a su lugar: unidades, decenas, centenas y la suma.",
		"La respuesta es el resultado pedido, no el procedimiento contado en palabras.",
	}
	doc.Sections["eng"] = []string{
		"La respuesta está en inglés y responde esa pregunta.",
		"La oración tiene sujeto y verbo.",
		"Usa el dato de la clase, no otra historia.",
	}
	doc.Sections["ia"] = []string{
		"Nombra el criterio y, si se pide, cuántos puntos vale.",
		"Dice qué se revisa y qué cuenta como cumplido.",
		"No describe la herramienta en general si la pregunta pide un paso.",
	}
	return doc
}

func (doc reviewCriteriaDoc) public() map[string]any {
	sections := map[string][]string{}
	for _, id := range reviewCriteriaSections() {
		lines := []string{}
		if doc.Sections != nil {
			lines = append(lines, doc.Sections[id]...)
		}
		sections[id] = lines
	}
	global := append([]string{}, doc.Global...)
	if global == nil {
		global = []string{}
	}
	return map[string]any{
		"grade":    doc.ID,
		"global":   global,
		"sections": sections,
	}
}

func (a *App) loadReviewCriteria(ctx context.Context, grade string) reviewCriteriaDoc {
	doc := starterCriteria(grade)
	coll := a.reviewCriteriaCollection()
	if coll == nil {
		return doc
	}
	var stored reviewCriteriaDoc
	err := coll.FindOne(ctx, bson.M{"_id": grade}).Decode(&stored)
	if errors.Is(err, mongo.ErrNoDocuments) {
		doc = starterCriteria(grade)
		_ = a.saveReviewCriteria(ctx, doc)
		return doc
	}
	if err != nil {
		return starterCriteria(grade)
	}
	stored.ID = grade
	stored.Global = cleanCriteriaList(stored.Global)
	next := map[string][]string{}
	for _, id := range reviewCriteriaSections() {
		next[id] = cleanCriteriaList(stored.Sections[id])
	}
	stored.Sections = next
	return stored
}

func (a *App) saveReviewCriteria(ctx context.Context, doc reviewCriteriaDoc) error {
	coll := a.reviewCriteriaCollection()
	if coll == nil {
		return fmt.Errorf("criteria")
	}
	_, err := coll.ReplaceOne(ctx, bson.M{"_id": doc.ID}, doc, options.Replace().SetUpsert(true))
	return err
}

func (a *App) getReviewCriteriaHandler(w http.ResponseWriter, r *http.Request) {
	if a.requireAdminSession(w, r, false) == nil {
		return
	}
	grade := strings.TrimSpace(r.URL.Query().Get("grade"))
	if grade == "" {
		grade = reviewCriteriaGrade
	}
	if grade != reviewCriteriaGrade {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	writeJSON(w, http.StatusOK, a.loadReviewCriteria(r.Context(), grade).public())
}

func (a *App) putReviewCriteriaHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireAdminSession(w, r, true)
	if user == nil {
		return
	}
	var body struct {
		Grade    string              `json:"grade"`
		Global   []string            `json:"global"`
		Sections map[string][]string `json:"sections"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	grade := strings.TrimSpace(body.Grade)
	if grade == "" {
		grade = reviewCriteriaGrade
	}
	if grade != reviewCriteriaGrade {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	doc := emptyCriteria(grade)
	doc.Global = cleanCriteriaList(body.Global)
	for _, id := range reviewCriteriaSections() {
		doc.Sections[id] = cleanCriteriaList(body.Sections[id])
	}
	if err := a.saveReviewCriteria(r.Context(), doc); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "review_criteria", "saved", user.ID)
	writeJSON(w, http.StatusOK, doc.public())
}

func countGraded(items []EoschoolActivityItem) (hits, misses int) {
	for _, item := range items {
		if item.Correct == nil {
			continue
		}
		if *item.Correct {
			hits++
		} else {
			misses++
		}
	}
	return hits, misses
}

func (a *App) attachReviewPack(ctx context.Context, ownerID, studentKey string, planDay int, section string) context.Context {
	pack := reviewPack{theme: classTheme(planDay, section)}
	criteria := a.loadReviewCriteria(ctx, reviewCriteriaGrade)
	pack.global = criteria.Global
	pack.mine = criteria.Sections[section]
	if a.eoschoolCurriculum != nil {
		doc, found, err := a.eoschoolCurriculum.GetWithoutInks(ctx, ownerID, studentKey)
		if err == nil && found {
			dayID := fmt.Sprintf("d%d", planDay)
			for _, id := range reviewCriteriaSections() {
				latest, ok := latestGradedAttempt(doc.HomeworkAttempts[eoschoolCurriculumSectionKey(dayID, id)])
				if !ok {
					continue
				}
				hits, misses := countGraded(latest.Items)
				pack.dayHits += hits
				pack.dayMisses += misses
			}
			key := eoschoolCurriculumSectionKey(dayID, section)
			for _, attempt := range doc.HomeworkAttempts[key] {
				hits, misses := countGraded(attempt.Items)
				pack.classHits += hits
				pack.classMisses += misses
			}
		}
	}
	reviewNote(ctx, "criterios", fmt.Sprintf("%d para todas las materias, %d para esta", len(pack.global), len(pack.mine)))
	if pack.theme != "" {
		reviewNote(ctx, "tema", reviewClip(pack.theme, 180))
	}
	reviewNote(ctx, "estadística", fmt.Sprintf("día %d aciertos y %d desaciertos; esta clase %d aciertos y %d desaciertos", pack.dayHits, pack.dayMisses, pack.classHits, pack.classMisses))
	return context.WithValue(ctx, reviewPackKey{}, pack)
}

func reviewPackFrom(ctx context.Context) reviewPack {
	pack, _ := ctx.Value(reviewPackKey{}).(reviewPack)
	return pack
}

func criteriaBlock(title string, lines []string) string {
	var b strings.Builder
	b.WriteString(title)
	b.WriteByte('\n')
	if len(lines) == 0 {
		b.WriteString("Ninguno.\n")
		return b.String()
	}
	for i, line := range lines {
		fmt.Fprintf(&b, "%d. %s\n", i+1, line)
	}
	return b.String()
}

func (a *App) reviewJudgeUser(ctx context.Context, age int, sheet, question, answer string, drawing bool) string {
	pack := reviewPackFrom(ctx)
	classText := reviewClassSnippet(sheet, question)
	if strings.TrimSpace(classText) == "" {
		classText = reviewClip(sheet, 900)
	}
	theme := strings.TrimSpace(pack.theme)
	if theme == "" {
		theme = "Esta clase no tiene un tema comparado."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Niño: %d años.\n\n", age)
	b.WriteString(criteriaBlock("Criterios para todas las materias:", pack.global))
	b.WriteByte('\n')
	b.WriteString(criteriaBlock("Criterios de esta materia:", pack.mine))
	b.WriteString("\nSi las dos listas dicen Ninguno, el único criterio es este: la respuesta dice el hecho concreto que la pregunta pide según la clase. Hablar del mismo tema con una idea vaga no cumple.\n\n")
	b.WriteString("Tema de Homeschool Venezuela:\n")
	b.WriteString(theme)
	b.WriteString("\n\nClase:\n")
	b.WriteString(strings.TrimSpace(classText))
	b.WriteString("\n\nPregunta:\n")
	b.WriteString(strings.TrimSpace(question))
	b.WriteString("\n\nRespuesta del niño:\n")
	if strings.TrimSpace(answer) == "" {
		b.WriteString("No se leyó una respuesta.")
	} else {
		b.WriteString(reviewClip(strings.TrimSpace(answer), 500))
	}
	fmt.Fprintf(&b, "\n\nEstadística. No es un criterio. No sube ni baja la nota.\nMismo día, materias ya revisadas: %d aciertos y %d desaciertos.\nEsta clase, intentos ya revisados: %d aciertos y %d desaciertos.\n\n", pack.dayHits, pack.dayMisses, pack.classHits, pack.classMisses)
	b.WriteString("Nota:\nCuenta los criterios, los globales y los de esta materia.\nCada criterio vale lo mismo.\nscore es el porcentaje de criterios que la respuesta cumple, de 0 a 100.\nSi un criterio pide un hecho y la respuesta solo lo insinúa, ese criterio no se cumple.\n")
	if drawing {
		b.WriteString("Mira solo el dibujo para visto.\n")
	}
	return b.String()
}

func parseJudge(raw string) (score int, note, visto string, ok bool) {
	text := strings.TrimSpace(raw)
	if m := reviewJSONFence.FindStringSubmatch(text); len(m) == 2 {
		text = strings.TrimSpace(m[1])
	}
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return 0, "", "", false
	}
	var bit struct {
		Score     *int   `json:"score"`
		Correct   bool   `json:"correct"`
		Narration string `json:"narration"`
		Visto     string `json:"visto"`
	}
	if err := json.Unmarshal([]byte(text[start:end+1]), &bit); err != nil {
		return 0, "", "", false
	}
	if bit.Score != nil {
		score = *bit.Score
	} else if bit.Correct {
		score = 100
	}
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	note = strings.TrimSpace(bit.Narration)
	visto = strings.TrimSpace(bit.Visto)
	if score == 100 {
		note = ""
	}
	if utf8.RuneCountInString(visto) > 80 {
		visto = string([]rune(visto)[:80])
	}
	if utf8.RuneCountInString(note) > 240 {
		note = string([]rune(note)[:240])
	}
	return score, note, visto, true
}

func classTheme(planDay int, section string) string {
	sections, err := readPlanDaySheet(planDay)
	if err != nil {
		return ""
	}
	block, ok := sections[section]
	if !ok {
		return ""
	}
	learning := strings.TrimSpace(block.Learning)
	doc, err := loadComparison()
	if err == nil {
		if _, known := comparisonAreas[section]; known {
			if area, found := comparisonAreaByID(doc, section); found {
				if index, matched := matchComparisonRow(area.Rows, learning); matched {
					level := comparisonLevelSlug(doc.Meta.Grade)
					if item, _, ok := comparisonItemAt(area, level, index); ok {
						for _, place := range item.Places {
							if place.Title == "Homeschool Venezuela" && strings.TrimSpace(place.Text) != "" {
								return strings.TrimSpace(place.Text)
							}
						}
					}
				}
			}
		}
	}
	if learning != "" {
		return learning
	}
	return strings.TrimSpace(block.Objective)
}
