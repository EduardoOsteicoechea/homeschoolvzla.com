package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	reviewCriteriaGrade    = "3er-grado"
	reviewCriteriaMax      = 24
	reviewCriteriaRunes    = 400
	reviewCriteriaRevision = 2
)

const reviewJudgeSystem = `Eres el evaluador de Homeschool Venezuela.
Devuelves solo este JSON, sin markdown y sin texto alrededor: {"score":0,"narration":"","cuento":"","reasoning":""}
Suspende tu juicio propio.
La perspectiva de esta evaluación es protestante reformada.
Una respuesta que afirma el mandamiento de Dios, la soberanía de Dios o la fe probada por Dios no se marca incorrecta por esa razón.
La respuesta sigue teniendo que contestar lo que esta pregunta pide.
No exijas una lectura secular ni una lectura solo moral.
La revisión nunca es más específica que la pregunta de este recuadro.
Califica solo los requisitos que esa pregunta dice de forma explícita.
Si la pregunta pide una distinción, la respuesta tiene que explicar esa distinción. Faltar esa distinción es un fallo.
Lo que la pregunta deja abierto se acepta con cualquier explicación válida.
La respuesta esperada, el ejemplo y el tipo no añaden un requisito que la pregunta no dijo.
La regla de calificar solo lo que la pregunta dice de forma explícita gobierna las citas y los demás requisitos extra que la pregunta no dijo.
La cosmovisión protestante reformada es la lente permanente para analizar las respuestas, aunque la pregunta no la nombre.
Si una respuesta no está comunicada de manera protestante reformada, narration y reasoning tienen que decirlo.
Comprueba si la pregunta de este recuadro pide una cita bíblica.
Si la pregunta pide esa cita, ese requisito cuenta. Si falta la cita, el contenido no queda en 100.
Si la pregunta no pide una cita, no penalices la respuesta por no traerla.
Las citas posibles de la metadata no añaden un requisito que la pregunta no dijo.
Mira solo la tinta de la imagen. No uses una transcripción. No corrijas la letra.
La nota sale solo de los criterios, leídos contra el contenido, el objetivo y el aprendizaje de la clase.
Una frase general no cumple un criterio que pide un hecho concreto.
score es un entero del 0 al 100. Ese número es solo el contenido. No lo bajes por ortografía ni por gramática.
Si la idea se entiende, júzgala aunque falte una tilde o una letra esté cambiada.
narration es una frase corta en español que dice qué criterio no se cumplió, sin dar la respuesta completa. Esa frase no la lee el niño.
reasoning es el razonamiento oculto detrás de esta conclusión. Lo lee una persona, no el niño. Explica por qué score quedó en ese número: qué pidió la pregunta de forma explícita, qué se vio en la tinta, qué explicación se aceptó o se rechazó, y qué regla se aplicó, incluida la perspectiva reformada, la regla de no ser más específico que la pregunta y la cita solo si la pregunta la pidió. reasoning no sustituye a narration. No dictes la respuesta completa.
Devuelve siempre reasoning. Nunca dejes ese campo vacío.
No listes errores de ortografía ni de gramática. Eso lo hace otra revisión.
cuento lo lee un niño de 10 años. Es una narración que le explica la pregunta, no una lista ni un parte.
Seis frases como máximo, una por línea, en orden.
La primera dice la pregunta con palabras de todos los días, para que él sepa de cuál se habla.
La segunda dice qué escribió él, entre comillas, con las mismas letras de la tinta. Si no hay letra, di que la raya quedó vacía.
Después explica el dato de la clase que responde esa pregunta: quién es, qué hizo, cuánto hay, dónde o cuándo, con una frase que se entiende sola.
Luego di si lo que él escribió es ese dato. Si falta algo, explica qué falta y pon el ejemplo que trae la clase.
Si score es 100, cierra contando que lo que escribió es justo el dato de la clase.
No cambies la pregunta por otra de la clase.
Si esta pregunta nombra un color o un rollo de otra pregunta, el dato está en esa otra pregunta. No lo busques en un párrafo que no asigna el color.
No uses las palabras criterio, nota, modelo, porcentaje, estadística ni JSON.
Si score es 100, narration es "".
Si score es 100, reasoning explica por qué lo escrito cumple lo que la pregunta pidió.`

const reviewWritingSystem = `Eres el revisor de ortografía y gramática de Homeschool Venezuela.
Devuelves solo este JSON, sin markdown y sin texto alrededor: {"score":0,"writing":[]}
Mira solo la tinta de la imagen. No uses una transcripción.
Copia cada error tal como está escrito. No corrijas la palabra. Si el niño escribió qontar con q, el error nombra qontar, no contar.
writing es una lista de frases cortas en español. Cada frase nombra un error de ortografía o de gramática que se ve en la tinta, para que el niño pueda mejorar esa escritura. No pongas ahí el dato que faltó de la clase. Si no hay error de ortografía ni de gramática, writing es [].
score es un entero del 0 al 100. Es solo la ortografía y la gramática. Un 100 solo queda si writing está vacío. Cada error baja ese número.
No juzgues si la respuesta cumple la pregunta. No reescribas lo que el niño escribió.`

const reviewWritingRecheckSystem = `Eres el revisor de ortografía y gramática de Homeschool Venezuela.
Devuelves solo este JSON, sin markdown y sin texto alrededor: {"keep":[],"writing":[],"score":0}
Mira solo la tinta de la imagen. No uses una transcripción.
Te llega la lista de detecciones de la revisión anterior.
Conserva solo las detecciones que la letra escrita a mano sí muestra.
Descarta las que no tienen sentido: una letra que la tinta no tiene, una palabra que está bien escrita, o un error inventado.
No añadas detecciones nuevas. No corrijas las palabras.
keep es la lista de números de las detecciones que se quedan, empezando en 1. Si ninguna se queda, keep es [].
writing es esa misma lista de frases, copiadas tal cual. Si ninguna se queda, writing es [].
score es un entero del 0 al 100. Es solo la ortografía y la gramática de las detecciones que se quedan. Un 100 solo queda si writing está vacío.
No juzgues si la respuesta cumple la pregunta.`

const reviewDrawSystem = `Eres el evaluador de Homeschool Venezuela.
Devuelves solo este JSON, sin markdown y sin texto alrededor: {"score":0,"narration":"","visto":"","cuento":"","reasoning":""}
Suspende tu juicio propio.
La perspectiva de esta evaluación es protestante reformada.
Una respuesta que afirma el mandamiento de Dios, la soberanía de Dios o la fe probada por Dios no se marca incorrecta por esa razón.
La respuesta sigue teniendo que contestar lo que esta pregunta pide.
No exijas una lectura secular ni una lectura solo moral.
La revisión nunca es más específica que la pregunta de este recuadro.
Califica solo los requisitos que esa pregunta dice de forma explícita.
Si la pregunta pide una distinción, la respuesta tiene que explicar esa distinción. Faltar esa distinción es un fallo.
Lo que la pregunta deja abierto se acepta con cualquier explicación válida.
La respuesta esperada, el ejemplo y el tipo no añaden un requisito que la pregunta no dijo.
La regla de calificar solo lo que la pregunta dice de forma explícita gobierna las citas y los demás requisitos extra que la pregunta no dijo.
La cosmovisión protestante reformada es la lente permanente para analizar las respuestas, aunque la pregunta no la nombre.
Si una respuesta no está comunicada de manera protestante reformada, narration y reasoning tienen que decirlo.
Comprueba si la pregunta de este recuadro pide una cita bíblica.
Si la pregunta pide esa cita, ese requisito cuenta. Si falta la cita, el contenido no queda en 100.
Si la pregunta no pide una cita, no penalices la respuesta por no traerla.
Las citas posibles de la metadata no añaden un requisito que la pregunta no dijo.
La nota sale solo de los criterios, leídos contra el contenido, el objetivo y el aprendizaje de la clase.
visto son tres o cuatro palabras de lo que sí se ve. No inventes trazos.
score es un entero del 0 al 100.
narration es una frase corta en español que dice qué criterio no se cumplió, sin dar la respuesta completa. Esa frase no la lee el niño.
reasoning es el razonamiento oculto detrás de esta conclusión. Lo lee una persona, no el niño. Explica por qué score quedó en ese número: qué pidió la pregunta de forma explícita, qué se vio en el dibujo, qué se aceptó o se rechazó, y qué regla se aplicó, incluida la perspectiva reformada, la regla de no ser más específico que la pregunta y la cita solo si la pregunta la pidió. reasoning no sustituye a narration. No dictes la respuesta completa.
Devuelve siempre reasoning. Nunca dejes ese campo vacío.
cuento lo lee un niño de 10 años. Es una narración que le explica la pregunta, no una lista ni un parte.
Seis frases como máximo, una por línea, en orden.
La primera dice la pregunta con palabras de todos los días, para que él sepa de cuál se habla.
La segunda dice qué se ve en el dibujo, entre comillas.
Después explica el dato de la clase que esa pregunta pide, con una frase que se entiende sola.
Luego di si el dibujo trae ese dato. Si falta algo, explica qué falta y pon el ejemplo que trae la clase.
Si score es 100, cierra contando que el dibujo trae el dato de la clase.
No cambies la pregunta por otra de la clase.
Si esta pregunta nombra un color o un rollo de otra pregunta, el dato está en esa otra pregunta. No lo busques en un párrafo que no asigna el color.
No uses las palabras criterio, nota, modelo, porcentaje, estadística ni JSON.
Si score es 100, narration es "".
Si score es 100, reasoning explica por qué el dibujo cumple lo que la pregunta pidió.`

type reviewCriteriaDoc struct {
	ID       string              `bson:"_id"`
	Revision int                 `bson:"revision"`
	Global   []string            `bson:"global"`
	Sections map[string][]string `bson:"sections"`
}

type reviewClassCriteriaDoc struct {
	ID      string   `bson:"_id"`
	Grade   string   `bson:"grade"`
	Day     int      `bson:"day"`
	Section string   `bson:"section"`
	Lines   []string `bson:"lines"`
}

type reviewPack struct {
	global      []string
	mine        []string
	classLines  []string
	theme       string
	planDay     int
	section     string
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
	return reviewCriteriaDoc{ID: grade, Revision: reviewCriteriaRevision, Global: []string{}, Sections: sections}
}

func starterCriteria(grade string) reviewCriteriaDoc {
	doc := emptyCriteria(grade)
	doc.Global = []string{
		"La respuesta trae el hecho concreto que la pregunta pide según la clase: quién, qué, cuánto, dónde o cuándo. Hablar del tema sin ese hecho no cumple.",
		"Palabras como algo, cosa o hacer no reemplazan el nombre ni la acción que da la clase.",
		"Si la clase trae dos datos parecidos, la respuesta da el que corresponde a esta pregunta, no el vecino.",
		"Si la pregunta pide por qué o qué significa, da la razón o el sentido que trae la clase. Repetir la palabra no cumple.",
		"No añade datos que la clase no trae ni cambia los que trae.",
	}
	doc.Sections["bib"] = []string{
		"Dice quién actúa en el relato y qué hace, con el personaje o el ser concreto y la acción, como la clase lo cuenta.",
		"Si en el hecho participan varios, dice lo que hace cada uno. Nombrar solo al grupo no cumple.",
		"Una moraleja o una enseñanza general no reemplaza el hecho del relato cuando la pregunta pide qué pasó.",
	}
	doc.Sections["len"] = []string{
		"En un cuento, nombra al personaje, dónde está y qué hace en la parte que se pregunta, no solo de qué trata.",
		"En unas instrucciones, dice los pasos en el orden del texto. Un paso saltado o cambiado de lugar no cumple.",
		"En un texto informativo, dice la idea principal con el dato que la sostiene, no solo el tema en una palabra.",
	}
	doc.Sections["ide"] = []string{
		"Nombra a la persona, el lugar o el hecho de la clase y dice qué hizo o qué pasó, no solo que fue importante.",
		"Si pide un orden en el tiempo, pone los hechos o los períodos en la secuencia de la clase.",
		"Si pide ubicar, da el nombre del lugar en el mapa o el plano: estado, capital, región o punto de referencia.",
	}
	doc.Sections["cie"] = []string{
		"Dice lo que se observó o se midió en la clase, con el dato, y lo separa de lo que imagina.",
		"Si pide una causa, nombra qué cambia y qué efecto tiene en el ser vivo o el objeto. Decir que le hace daño, sin cuál, no cumple.",
		"Si pide las etapas de un ciclo de vida o las partes de algo, nombra cada una con la palabra de la clase y en su orden.",
	}
	doc.Sections["mat"] = []string{
		"El resultado es el número exacto de la cuenta. En una multiplicación, cada producto parcial va en su lugar: unidades, decenas, centenas. En una división, el resultado es el cociente y el residuo; si es exacta, el residuo es cero.",
		"Si la pregunta es de medida, el número lleva su unidad: cm, m, kg, g, l o ml. Sin unidad, no cumple.",
		"Si lee un gráfico o una tabla, da la cantidad exacta que muestra. Decir más o menos sin el número no cumple.",
	}
	doc.Sections["eng"] = []string{
		"Responde en inglés lo que la pregunta pide, con el dato de la clase. Una respuesta en español o de otro tema no cumple.",
		"La oración tiene sujeto y verbo en su lugar, en el tiempo que pide la pregunta: hoy, ayer o mañana.",
		"Si pide qué significa una palabra, da su sentido en la clase, no una traducción palabra por palabra de la oración.",
	}
	doc.Sections["ia"] = []string{
		"Nombra el criterio que da la clase, con sus palabras, no una idea general sobre la inteligencia artificial.",
		"Si la clase da puntos, dice cuántos vale cada criterio y el total, con el número exacto.",
		"Si pide un paso, dice la acción concreta en el orden de la clase: qué se escribe, qué se pide o qué se revisa.",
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
	if stored.Revision >= reviewCriteriaRevision {
		stored.ID = grade
		stored.Global = cleanCriteriaList(stored.Global)
		next := map[string][]string{}
		for _, id := range reviewCriteriaSections() {
			next[id] = cleanCriteriaList(stored.Sections[id])
		}
		stored.Sections = next
		return stored
	}
	fresh := starterCriteria(grade)
	_ = a.saveReviewCriteria(ctx, fresh)
	return fresh
}

func (a *App) saveReviewCriteria(ctx context.Context, doc reviewCriteriaDoc) error {
	coll := a.reviewCriteriaCollection()
	if coll == nil {
		return fmt.Errorf("criteria")
	}
	_, err := coll.ReplaceOne(ctx, bson.M{"_id": doc.ID}, doc, options.Replace().SetUpsert(true))
	return err
}

func (a *App) requireCriteriaReader(w http.ResponseWriter, r *http.Request) bool {
	if a.sessionUser(r) == nil {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return false
	}
	return true
}

func (a *App) getReviewCriteriaHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireCriteriaReader(w, r) {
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

func (a *App) reviewClassCriteriaCollection() *mongo.Collection {
	if a == nil || a.db == nil {
		return nil
	}
	return a.db.Collection("review_class_criteria")
}

func classCriteriaKey(day int, section string) (string, bool) {
	section = strings.TrimSpace(section)
	if day < 1 || day > 400 {
		return "", false
	}
	known := false
	for _, id := range reviewCriteriaSections() {
		if id == section {
			known = true
			break
		}
	}
	if !known {
		return "", false
	}
	return fmt.Sprintf("%s:d%d:%s", reviewCriteriaGrade, day, section), true
}

func (doc reviewClassCriteriaDoc) public() map[string]any {
	lines := append([]string{}, doc.Lines...)
	if lines == nil {
		lines = []string{}
	}
	return map[string]any{
		"day":     doc.Day,
		"section": doc.Section,
		"lines":   lines,
	}
}

func (a *App) loadClassCriteria(ctx context.Context, day int, section string) []string {
	id, ok := classCriteriaKey(day, section)
	if !ok {
		return nil
	}
	coll := a.reviewClassCriteriaCollection()
	if coll == nil {
		return nil
	}
	var stored reviewClassCriteriaDoc
	if err := coll.FindOne(ctx, bson.M{"_id": id}).Decode(&stored); err != nil {
		return nil
	}
	return cleanCriteriaList(stored.Lines)
}

func (a *App) listClassCriteria(ctx context.Context) []reviewClassCriteriaDoc {
	coll := a.reviewClassCriteriaCollection()
	if coll == nil {
		return nil
	}
	cur, err := coll.Find(ctx, bson.M{"grade": reviewCriteriaGrade})
	if err != nil {
		return nil
	}
	defer cur.Close(ctx)
	var rows []reviewClassCriteriaDoc
	if err = cur.All(ctx, &rows); err != nil {
		return nil
	}
	order := map[string]int{}
	for i, id := range reviewCriteriaSections() {
		order[id] = i
	}
	for i := 0; i < len(rows); i++ {
		rows[i].Lines = cleanCriteriaList(rows[i].Lines)
	}
	kept := make([]reviewClassCriteriaDoc, 0, len(rows))
	for _, row := range rows {
		if len(row.Lines) == 0 {
			continue
		}
		if _, known := order[row.Section]; !known {
			continue
		}
		kept = append(kept, row)
	}
	rows = kept
	for i := 1; i < len(rows); i++ {
		row := rows[i]
		j := i
		for j > 0 {
			prev := rows[j-1]
			if order[prev.Section] < order[row.Section] || (prev.Section == row.Section && prev.Day <= row.Day) {
				break
			}
			rows[j] = prev
			j--
		}
		rows[j] = row
	}
	return rows
}

func (a *App) getReviewClassCriteriaHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireCriteriaReader(w, r) {
		return
	}
	dayRaw := strings.TrimSpace(r.URL.Query().Get("day"))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	if dayRaw == "" && section == "" {
		rows := a.listClassCriteria(r.Context())
		items := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			items = append(items, row.public())
		}
		writeJSON(w, http.StatusOK, map[string]any{"classes": items})
		return
	}
	day, err := strconv.Atoi(dayRaw)
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, ok := classCriteriaKey(day, section); !ok {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	writeJSON(w, http.StatusOK, reviewClassCriteriaDoc{
		Day: day, Section: section, Lines: a.loadClassCriteria(r.Context(), day, section),
	}.public())
}

func (a *App) putReviewClassCriteriaHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireAdminSession(w, r, true)
	if user == nil {
		return
	}
	var body struct {
		Day     int      `json:"day"`
		Section string   `json:"section"`
		Lines   []string `json:"lines"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	id, ok := classCriteriaKey(body.Day, body.Section)
	if !ok {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	coll := a.reviewClassCriteriaCollection()
	if coll == nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	doc := reviewClassCriteriaDoc{
		ID: id, Grade: reviewCriteriaGrade, Day: body.Day, Section: strings.TrimSpace(body.Section),
		Lines: cleanCriteriaList(body.Lines),
	}
	var err error
	if len(doc.Lines) == 0 {
		_, err = coll.DeleteOne(r.Context(), bson.M{"_id": id})
	} else {
		_, err = coll.ReplaceOne(r.Context(), bson.M{"_id": id}, doc, options.Replace().SetUpsert(true))
	}
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "review_class_criteria", "saved", user.ID)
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
	pack := reviewPack{theme: classTheme(planDay, section), planDay: planDay, section: section}
	criteria := a.loadReviewCriteria(ctx, reviewCriteriaGrade)
	pack.global = criteria.Global
	pack.mine = criteria.Sections[section]
	pack.classLines = a.loadClassCriteria(ctx, planDay, section)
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
	reviewNote(ctx, "criterios", fmt.Sprintf("%d para todas las materias, %d para esta, %d de esta clase", len(pack.global), len(pack.mine), len(pack.classLines)))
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
	b.WriteByte('\n')
	b.WriteString(criteriaBlock("Criterios de esta clase:", pack.classLines))
	b.WriteString("\nSi las tres listas dicen Ninguno, el único criterio es este: la respuesta dice el hecho concreto que la pregunta pide según la clase. Hablar del mismo tema con una idea vaga no cumple.\n\n")
	b.WriteString("La perspectiva de esta evaluación es protestante reformada.\n")
	b.WriteString("Una respuesta que afirma el mandamiento de Dios, la soberanía de Dios o la fe probada por Dios no se marca incorrecta por esa razón.\n")
	b.WriteString("La respuesta sigue teniendo que contestar lo que esta pregunta pide.\n")
	b.WriteString("No exijas una lectura secular ni una lectura solo moral.\n")
	b.WriteString("La revisión nunca es más específica que la pregunta de este recuadro.\n")
	b.WriteString("Califica solo los requisitos que esa pregunta dice de forma explícita.\n")
	b.WriteString("Si la pregunta pide una distinción, la respuesta tiene que explicar esa distinción. Faltar esa distinción es un fallo.\n")
	b.WriteString("Lo que la pregunta deja abierto se acepta con cualquier explicación válida.\n")
	b.WriteString("La respuesta esperada, el ejemplo y el tipo no añaden un requisito que la pregunta no dijo.\n")
	b.WriteString("La regla de calificar solo lo que la pregunta dice de forma explícita gobierna las citas y los demás requisitos extra que la pregunta no dijo.\n")
	b.WriteString("La cosmovisión protestante reformada es la lente permanente para analizar las respuestas, aunque la pregunta no la nombre.\n")
	b.WriteString("Si una respuesta no está comunicada de manera protestante reformada, narration y reasoning tienen que decirlo.\n")
	b.WriteString("Comprueba si la pregunta de este recuadro pide una cita bíblica.\n")
	b.WriteString("Si la pregunta pide esa cita, ese requisito cuenta. Si falta la cita, el contenido no queda en 100.\n")
	b.WriteString("Si la pregunta no pide una cita, no penalices la respuesta por no traerla.\n")
	b.WriteString("Las citas posibles de la metadata no añaden un requisito que la pregunta no dijo.\n")
	b.WriteString("Devuelve reasoning con el razonamiento oculto de la conclusión, para que una persona vea por qué score quedó en ese número.\n")
	b.WriteString("Devuelve siempre reasoning. Nunca dejes ese campo vacío.\n\n")
	b.WriteString("Tema de Homeschool Venezuela:\n")
	b.WriteString(theme)
	b.WriteString("\n\nClase:\n")
	b.WriteString(strings.TrimSpace(classText))
	if block := reviewQuestionsBlock(question, reviewQuestionsFrom(ctx)); block != "" {
		b.WriteString("\n\n")
		b.WriteString(block)
	}
	b.WriteString("\n\nPregunta de este recuadro:\n")
	b.WriteString(strings.TrimSpace(question))
	if block := reviewAnswerMetaBlock(pack.planDay, pack.section, question); block != "" {
		b.WriteString("\n\n")
		b.WriteString(block)
	}
	if pack.section == "bib" {
		if block := bibleReviewVerseBlock(pack.planDay); block != "" {
			b.WriteString("\n\n")
			b.WriteString(block)
		}
		b.WriteString("\n\n")
		b.WriteString(bibleCitationRule(pack.planDay, question))
	}
	b.WriteString("\nLa nota es solo de esta pregunta. Las otras preguntas son contexto. Si esta habla de un color o de un rollo, el dato está en la pregunta que pide pintar, no en otro párrafo de la clase.\n\n")
	if drawing {
		b.WriteString("Respuesta del niño:\n")
		if strings.TrimSpace(answer) == "" {
			b.WriteString("No se leyó una respuesta.")
		} else {
			b.WriteString(reviewClip(strings.TrimSpace(answer), 2000))
		}
	} else {
		b.WriteString("Respuesta del niño:\nMira la tinta de la imagen adjunta. Juzga el contenido de lo que está escrito ahí. No uses una transcripción. No corrijas la letra. No bajes la nota por ortografía ni por gramática.")
	}
	fmt.Fprintf(&b, "\n\nEstadística. No es un criterio. No sube ni baja la nota.\nMismo día, materias ya revisadas: %d aciertos y %d desaciertos.\nEsta clase, intentos ya revisados: %d aciertos y %d desaciertos.\n\n", pack.dayHits, pack.dayMisses, pack.classHits, pack.classMisses)
	b.WriteString("Nota:\nCuenta los criterios, los globales, los de esta materia y los de esta clase.\nCada criterio vale lo mismo.\nscore es el porcentaje de criterios que la respuesta cumple, de 0 a 100. Ese porcentaje es solo el contenido. No lo bajes por ortografía ni por gramática.\nSi un criterio pide un hecho y la respuesta solo lo insinúa, ese criterio no se cumple.\nSi la pregunta pide un número, el número escrito en palabras cuenta igual que en cifras: doce es 12. Si la respuesta trae ese número, palabras de más que nombran lo contado no lo anulan. «Solo el número» pide la cantidad, no que esté escrita en cifras.\n")
	if drawing {
		b.WriteString("Mira solo el dibujo para visto.\n")
	} else {
		b.WriteString("Mira solo la tinta de la imagen para el contenido.\n")
	}
	return b.String()
}

func (a *App) reviewWritingUser(question string) string {
	var b strings.Builder
	b.WriteString("Pregunta de este recuadro:\n")
	b.WriteString(strings.TrimSpace(question))
	b.WriteString("\n\nMira solo la tinta de la imagen adjunta.\n")
	b.WriteString("Lista cada error de ortografía y de gramática tal como está escrito. No corrijas las palabras. No uses una transcripción.\n")
	b.WriteString("Si una palabra está mal escrita, nómbrala con las mismas letras de la tinta.\n")
	b.WriteString("No juzgues el contenido de la respuesta.\n")
	b.WriteString("Devuelve writing y score. Un 100 solo si no hay ningún error de ortografía ni de gramática.\n")
	return b.String()
}

func (a *App) reviewWritingRecheckUser(question string, writing []string) string {
	var b strings.Builder
	b.WriteString("Pregunta de este recuadro:\n")
	b.WriteString(strings.TrimSpace(question))
	b.WriteString("\n\nMira solo la tinta de la imagen adjunta.\n")
	b.WriteString("Estas son las detecciones de ortografía y gramática de la revisión anterior:\n")
	for i, line := range writing {
		fmt.Fprintf(&b, "%d. %s\n", i+1, line)
	}
	b.WriteString("\nConserva solo las detecciones que la letra escrita a mano sí muestra.\n")
	b.WriteString("Descarta las que no tienen sentido.\n")
	b.WriteString("No añadas detecciones nuevas. No corrijas las palabras. No uses una transcripción.\n")
	b.WriteString("No juzgues el contenido de la respuesta.\n")
	b.WriteString("Devuelve keep, writing y score. Un 100 solo si no queda ninguna detección.\n")
	return b.String()
}

type reviewQuestionsKey struct{}

func withReviewQuestions(ctx context.Context, questions []string) context.Context {
	clean := make([]string, 0, len(questions))
	for _, question := range questions {
		question = strings.TrimSpace(question)
		if question != "" {
			clean = append(clean, question)
		}
	}
	return context.WithValue(ctx, reviewQuestionsKey{}, clean)
}

func reviewQuestionsFrom(ctx context.Context) []string {
	list, _ := ctx.Value(reviewQuestionsKey{}).([]string)
	return list
}

func bibleReviewVerseBlock(planDay int) string {
	lines := bibleReviewVerses(planDay)
	if len(lines) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Versículos de esta clase de Biblia. El análisis de cada respuesta debe usar este texto.\n")
	for _, line := range lines {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	b.WriteString("Si hay un error, narration dice qué parte de ese texto no se consideró: los versículos que el análisis debía usar. No dictes la respuesta completa.\n")
	return strings.TrimSpace(b.String())
}

func questionRequiresBibleCitation(question string) bool {
	q := strings.ToLower(strings.TrimSpace(question))
	if strings.Contains(q, "cita") {
		return true
	}
	return strings.Contains(q, "escribe el versículo") || strings.Contains(q, "qué versículo") || strings.Contains(q, "el versículo que")
}

func bibleSheetQuestion(planDay int, section string, meta pdf.ReviewAnswerMeta) string {
	if section != "bib" {
		return meta.Prompt
	}
	text, found := pdf.ReviewSheetText(planDay, section)
	if !found {
		return meta.Prompt
	}
	want := ""
	if meta.N > 0 {
		want = fmt.Sprintf("%d.", meta.N)
	}
	prompt := strings.TrimSpace(meta.Prompt)
	for _, line := range strings.Split(text, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		if want != "" && (strings.HasPrefix(trim, want+" ") || trim == want) {
			return trim
		}
		if prompt != "" && strings.Contains(trim, prompt) {
			return trim
		}
	}
	return meta.Prompt
}

func bibleCitationRule(planDay int, question string) string {
	var b strings.Builder
	b.WriteString("Cita de esta respuesta de Biblia.\n")
	b.WriteString("Comprueba si la pregunta de este recuadro pide una cita bíblica.\n")
	if !questionRequiresBibleCitation(question) {
		b.WriteString("Si la pregunta no pide una cita, no penalices la respuesta por no traerla.\n")
		b.WriteString("Las citas posibles de la metadata no añaden un requisito que la pregunta no dijo.\n")
		return strings.TrimSpace(b.String())
	}
	b.WriteString("Esta pregunta pide una cita. Ese requisito cuenta.\n")
	if meta, ok := pdf.ReviewAnswerMetaFor(planDay, "bib", question); ok {
		if cites := pdf.ReviewAnswerCitations(meta); len(cites) > 0 {
			b.WriteString("Citas posibles de esta pregunta: ")
			b.WriteString(strings.Join(cites, "; "))
			b.WriteString(".\n")
			b.WriteString("La respuesta tiene que nombrar una de esas citas, o un versículo de ese mismo tramo.\n")
		}
	}
	b.WriteString("Si lo escrito no trae una cita, el contenido no queda en 100. narration dice que faltó la cita. No dictes la cita completa.\n")
	return strings.TrimSpace(b.String())
}

func bibleReviewVerses(planDay int) []string {
	sections, err := readPlanDaySheet(comparisonHTMLRoot(), planDay)
	if err != nil {
		return nil
	}
	block, ok := sections["bib"]
	if !ok {
		return nil
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, 8)
	add := func(line string) {
		line = strings.TrimSpace(line)
		if line == "" {
			return
		}
		if _, dup := seen[line]; dup {
			return
		}
		seen[line] = struct{}{}
		out = append(out, line)
	}
	add(block.Learning)
	for _, line := range block.References {
		add(line)
	}
	for _, line := range block.Activities {
		add(line)
	}
	if text, found := pdf.ReviewSheetText(planDay, "bib"); found {
		for _, line := range strings.Split(text, "\n") {
			trim := strings.TrimSpace(line)
			if trim == "" || strings.HasPrefix(trim, "@@") || strings.HasPrefix(trim, "## ") {
				continue
			}
			if strings.Contains(trim, "Números") || strings.Contains(trim, "Salmos") || strings.Contains(trim, "Juan") || strings.Contains(trim, "Génesis") || strings.Contains(trim, ":") {
				add(trim)
			}
			if len(out) >= 16 {
				break
			}
		}
	}
	return out
}

func reviewAnswerMetaLines(meta pdf.ReviewAnswerMeta, question string) []string {
	var lines []string
	if expected := strings.TrimSpace(meta.Expected); expected != "" {
		lines = append(lines, "Respuesta esperada: "+expected)
	}
	if kind := strings.TrimSpace(meta.Kind); kind != "" {
		lines = append(lines, "Tipo de respuesta: "+kind)
	}
	if example := strings.TrimSpace(meta.Example); example != "" {
		lines = append(lines, "Ejemplo aceptable: "+example)
	}
	if cites := pdf.ReviewAnswerCitations(meta); len(cites) > 0 && questionRequiresBibleCitation(question) {
		lines = append(lines, "Citas posibles: "+strings.Join(cites, "; "))
	}
	return lines
}

func reviewAnswerMetaBlock(planDay int, section, question string) string {
	metas := pdf.ReviewAnswerMetas(planDay, section)
	if len(metas) == 0 {
		return ""
	}
	var b strings.Builder
	current, hasCurrent := pdf.ReviewAnswerMetaFor(planDay, section, question)
	if hasCurrent {
		b.WriteString("Aclaraciones de esta pregunta. Son opcionales. Si un campo falta, no entra.\n")
		for _, line := range reviewAnswerMetaLines(current, question) {
			b.WriteString(line)
			b.WriteByte('\n')
		}
		b.WriteString("La respuesta esperada no se le dicta al niño. Sirve para juzgar si lo escrito cumple lo que la pregunta pidió.\n")
		b.WriteString("La revisión nunca es más específica que la pregunta.\n")
		b.WriteString("La respuesta esperada, el ejemplo y el tipo no añaden un requisito que la pregunta no dijo de forma explícita.\n")
		b.WriteString("Lo que la pregunta deja abierto se acepta con cualquier explicación válida.\n")
		b.WriteString("Si la pregunta pide una distinción, la respuesta tiene que explicar esa distinción. Faltar esa distinción es un fallo.\n")
		b.WriteString("La regla de calificar solo lo que la pregunta dice de forma explícita gobierna las citas y los demás requisitos extra que la pregunta no dijo.\n")
		b.WriteString("La cosmovisión protestante reformada es la lente permanente para analizar las respuestas, aunque la pregunta no la nombre.\n")
		b.WriteString("Si una respuesta no está comunicada de manera protestante reformada, narration y reasoning tienen que decirlo.\n")
		b.WriteString("Comprueba si la pregunta pide una cita bíblica.\n")
		b.WriteString("Si la pregunta pide esa cita, ese requisito cuenta. Si falta la cita, el contenido no queda en 100.\n")
		b.WriteString("Si la pregunta no pide una cita, no penalices la respuesta por no traerla.\n")
		b.WriteString("Las citas posibles de la metadata no añaden un requisito que la pregunta no dijo.\n")
	}
	wroteAny := false
	var all strings.Builder
	for _, meta := range metas {
		if !pdf.ReviewAnswerMetaReady(meta) {
			continue
		}
		wroteAny = true
		if meta.N > 0 {
			fmt.Fprintf(&all, "%d. ", meta.N)
		}
		if prompt := strings.TrimSpace(meta.Prompt); prompt != "" {
			all.WriteString(prompt)
			all.WriteByte('\n')
		} else {
			all.WriteByte('\n')
		}
		for _, line := range reviewAnswerMetaLines(meta, bibleSheetQuestion(planDay, section, meta)) {
			all.WriteString(line)
			all.WriteByte('\n')
		}
	}
	if wroteAny {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString("Aclaraciones de las preguntas de esta clase. Son contexto de la revisión particular y de la revisión general. Un campo vacío no entra.\n")
		b.WriteString("Estas aclaraciones no añaden un requisito que la pregunta de este recuadro no dijo.\n")
		b.WriteString("Las citas posibles no añaden un requisito que la pregunta de este recuadro no dijo.\n")
		b.WriteString(strings.TrimSpace(all.String()))
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String())
}

func reviewQuestionsBlock(current string, questions []string) string {
	if len(questions) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Preguntas de esta hoja, en orden. Son contexto. La nota es solo de la pregunta de este recuadro.\n")
	b.WriteString("Si una pregunta habla de un color o de un rollo, el sentido está en la pregunta que pide pintar, no en otro párrafo de la clase.\n")
	want := strings.TrimSpace(current)
	for i, question := range questions {
		mark := ""
		if strings.TrimSpace(question) == want {
			mark = " ← esta"
		}
		fmt.Fprintf(&b, "%d. %s%s\n", i+1, strings.TrimSpace(question), mark)
	}
	return b.String()
}

func reviewCuento(item reviewItem, prompt, answer, note string, score int) string {
	story := strings.TrimSpace(item.Cuento)
	if story != "" {
		return story
	}
	return kidReviewStory(prompt, answer, note, score)
}

func kidReviewStory(prompt, answer, note string, score int) string {
	ask := strings.TrimSpace(prompt)
	if ask == "" {
		ask = "esta pregunta"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "La pregunta era esta: %s\n", ask)
	wrote := strings.TrimSpace(answer)
	if wrote == "" {
		b.WriteString("La raya quedó vacía. No se leyó lo que escribiste.\n")
	} else {
		fmt.Fprintf(&b, "Tú escribiste «%s».\n", wrote)
	}
	if score == 100 {
		b.WriteString("Lo que escribiste es el dato que la clase pide en esa pregunta.")
		return b.String()
	}
	miss := strings.TrimSpace(note)
	if miss == "" {
		miss = "Falta el hecho que la clase cuenta para esta pregunta. Vuelve a leer esa parte y escribe ese dato."
	}
	b.WriteString(miss)
	return b.String()
}

func parseJudgeWriting(raw string) []string {
	text := strings.TrimSpace(raw)
	if m := reviewJSONFence.FindStringSubmatch(text); len(m) == 2 {
		text = strings.TrimSpace(m[1])
	}
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil
	}
	var bit struct {
		Writing []string `json:"writing"`
	}
	if err := json.Unmarshal([]byte(text[start:end+1]), &bit); err != nil {
		return nil
	}
	out := make([]string, 0, len(bit.Writing))
	for _, line := range bit.Writing {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			continue
		}
		if utf8.RuneCountInString(line) > 160 {
			line = string([]rune(line)[:160])
		}
		out = append(out, line)
		if len(out) == 12 {
			break
		}
	}
	return out
}

const writingScorePenalty = 10

func writingErrorCount(writing []string) int {
	n := 0
	for _, line := range writing {
		if strings.TrimSpace(line) != "" {
			n++
		}
	}
	return n
}

func applyWritingScore(score int, writing []string) int {
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	n := writingErrorCount(writing)
	if n == 0 {
		return score
	}
	score -= n * writingScorePenalty
	if score > 99 {
		score = 99
	}
	if score < 0 {
		score = 0
	}
	return score
}

func settleWritingScore(score int, writing []string) int {
	if writingErrorCount(writing) == 0 {
		return 100
	}
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	if score >= 100 {
		score = applyWritingScore(100, writing)
	}
	if score >= 100 {
		score = 99
	}
	return score
}

func writingScorePtr(score int) *int {
	n := score
	return &n
}

func writingKey(line string) string {
	return strings.ToLower(strings.Join(strings.Fields(line), " "))
}

func keepWritingDetections(original, reported []string, keep []int, keepPresent bool) []string {
	if len(original) == 0 {
		return []string{}
	}
	if keepPresent {
		seen := make(map[int]bool, len(keep))
		for _, n := range keep {
			if n >= 1 && n <= len(original) {
				seen[n] = true
			}
		}
		out := make([]string, 0, len(seen))
		for i, line := range original {
			if seen[i+1] {
				out = append(out, line)
			}
		}
		return out
	}
	want := make(map[string]bool, len(reported))
	for _, line := range reported {
		key := writingKey(line)
		if key != "" {
			want[key] = true
		}
	}
	out := make([]string, 0, len(original))
	for _, line := range original {
		if want[writingKey(line)] {
			out = append(out, line)
		}
	}
	return out
}

func parseWritingKeep(raw string, original []string) ([]string, bool) {
	text := strings.TrimSpace(raw)
	if m := reviewJSONFence.FindStringSubmatch(text); len(m) == 2 {
		text = strings.TrimSpace(m[1])
	}
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, false
	}
	var bit struct {
		Keep    *[]int   `json:"keep"`
		Writing []string `json:"writing"`
	}
	if err := json.Unmarshal([]byte(text[start:end+1]), &bit); err != nil {
		return nil, false
	}
	if bit.Keep == nil && bit.Writing == nil && !strings.Contains(text, "writing") && !strings.Contains(text, "keep") {
		return nil, false
	}
	if bit.Keep != nil {
		return keepWritingDetections(original, nil, *bit.Keep, true), true
	}
	if bit.Writing == nil && !strings.Contains(text, "writing") {
		return nil, false
	}
	reported := bit.Writing
	if reported == nil {
		reported = []string{}
	}
	return keepWritingDetections(original, reported, nil, false), true
}

func parseWritingScore(raw string) (int, bool) {
	text := strings.TrimSpace(raw)
	if m := reviewJSONFence.FindStringSubmatch(text); len(m) == 2 {
		text = strings.TrimSpace(m[1])
	}
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return 0, false
	}
	var bit struct {
		Score *int `json:"score"`
	}
	if err := json.Unmarshal([]byte(text[start:end+1]), &bit); err != nil || bit.Score == nil {
		return 0, false
	}
	score := *bit.Score
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	return score, true
}

func parseJudge(raw string) (score int, note, visto, cuento, reasoning string, ok bool) {
	text := strings.TrimSpace(raw)
	if m := reviewJSONFence.FindStringSubmatch(text); len(m) == 2 {
		text = strings.TrimSpace(m[1])
	}
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return 0, "", "", "", "", false
	}
	var bit struct {
		Score        *int   `json:"score"`
		Correct      bool   `json:"correct"`
		Narration    string `json:"narration"`
		Visto        string `json:"visto"`
		Cuento       string `json:"cuento"`
		Reasoning    string `json:"reasoning"`
		Razonamiento string `json:"razonamiento"`
	}
	if err := json.Unmarshal([]byte(text[start:end+1]), &bit); err != nil {
		return 0, "", "", "", "", false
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
	cuento = strings.TrimSpace(bit.Cuento)
	reasoning = strings.TrimSpace(bit.Reasoning)
	if reasoning == "" {
		reasoning = strings.TrimSpace(bit.Razonamiento)
	}
	if score == 100 {
		note = ""
	}
	if utf8.RuneCountInString(visto) > 80 {
		visto = string([]rune(visto)[:80])
	}
	if utf8.RuneCountInString(note) > 400 {
		note = string([]rune(note)[:400])
	}
	if utf8.RuneCountInString(cuento) > 1200 {
		cuento = string([]rune(cuento)[:1200])
	}
	if utf8.RuneCountInString(reasoning) > 1600 {
		reasoning = string([]rune(reasoning)[:1600])
	}
	return score, note, visto, cuento, reasoning, true
}

func classTheme(planDay int, section string) string {
	sections, err := readPlanDaySheet(comparisonHTMLRoot(), planDay)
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
	return block.Tema
}
