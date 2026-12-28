package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"unicode"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
	"go.mongodb.org/mongo-driver/bson"
)

const homeworkV2ClassJSONFormat = "homework-v2-class"
const homeworkV2ClassJSONVersion = 1

type homeworkV2ClassJSON struct {
	Format    string                     `json:"format"`
	Version   int                        `json:"version"`
	Title     string                     `json:"title"`
	Level     string                     `json:"level"`
	Section   string                     `json:"section"`
	PlanDay   int                        `json:"planDay"`
	Objective string                     `json:"objective"`
	Sheets    []homeworkV2ClassSheetJSON `json:"sheets"`
}

type homeworkV2ClassSheetJSON struct {
	Index   int                       `json:"index"`
	Kind    string                    `json:"kind"`
	Lattice string                    `json:"lattice"`
	Items   []homeworkV2ClassItemJSON `json:"items"`
}

type homeworkV2ClassItemJSON struct {
	ID           string           `json:"id"`
	Kind         string           `json:"kind"`
	Col          *int             `json:"col"`
	Row          int              `json:"row"`
	Width        float64          `json:"width"`
	Rows         int              `json:"rows"`
	PromptRows   int              `json:"promptRows"`
	AnswerRows   int              `json:"answerRows"`
	Text         string           `json:"text"`
	QuestionType string           `json:"questionType"`
	Objective    string           `json:"objective"`
	Hint         string           `json:"hint"`
	Exercise     string           `json:"exercise"`
	A            int              `json:"a"`
	B            int              `json:"b"`
	Citations    []string         `json:"citations"`
	Meta         []homeworkV2Meta `json:"meta"`
}

func homeworkV2ClassJSONSchema() map[string]any {
	return map[string]any{
		"format":  homeworkV2ClassJSONFormat,
		"version": homeworkV2ClassJSONVersion,
		"does":    "Un agente entrega la clase hecha, con texto y placing. El servidor coloca cada caja. El creador sube o baja este mismo JSON.",
		"llm":     homeworkV2ClassJSONLLM(),
		"page": map[string]any{
			"widthMm": 279.4, "heightMm": 215.9, "marginMm": 6, "contentYMm": 14,
			"rowMm": 3, "gapMm": 1, "rowStepMm": 4, "gridCellMm": 3, "columns": 4,
			"rowSheet":   "lattice rows. row 1 es la primera línea de contenido, y=14 mm. Cada fila siguiente suma 4 mm. rows, promptRows y answerRows cuentan filas de 3 mm con hueco de 1 mm: alto = rows*3 + (rows-1)*1. col 1 a 4 es la columna. Si col falta, es 1. col 0 usa el ancho útil de la hoja, de margen a margen. width es el porcentaje de ese ancho, de 1 a 100. 100 llena la columna.",
			"gridSheet":  "lattice grid. row 1 y col 1 son la primera celda de contenido. Cada celda mide 3 mm, sin hueco. width, rows, promptRows y answerRows son cantidades de celdas. El origen horizontal es el margen izquierdo.",
			"linesSheet": "lattice lines. Vale en la Biblia de los días 59 y 60, y desde el día 61 en toda materia que no sea Matemática. row 1 es la primera línea de contenido, y=14 mm. Cada línea suma 6 mm: 1,5 mm, la banda central de 3 mm y 1,5 mm. La letra mide 4 mm y la línea de base queda en el borde inferior de esa banda. rows, promptRows y answerRows cuentan esas líneas. Un blanco es una línea de 6 mm. El recuadro de respuesta mide de 6 a 10 líneas, igual que la Biblia del día 60. El día 59 no reemplaza la Filas asignada; el día 60 es la hoja que abre el niño. Desde el día 61 esa hoja de Líneas es la que abre el niño.",
		},
		"classFields": map[string]any{
			"format":    "obligatorio. Exactamente homework-v2-class.",
			"version":   "obligatorio. Entero 1.",
			"title":     "título de la clase.",
			"level":     "3er grado.",
			"section":   "bib, len, ide, cie, mat, eng o ia.",
			"planDay":   "día lectivo, de 56 a 200.",
			"objective": "objetivo de la ficha. Si un ítem no trae objective, usa este.",
			"sheets":    "lista de hojas, en orden. Cada hoja tiene index, kind, lattice e items.",
		},
		"sheetFields": map[string]any{
			"index":   "número de hoja, desde 1.",
			"kind":    "clase, actividad, evidencia o dictado.",
			"lattice": "rows, grid o lines. Si falta, Matemática usa grid. Hasta el día 60, las demás materias usan rows, salvo que pidas lines en la Biblia de los días 59 y 60. Desde el día 61, toda materia que no sea Matemática usa lines.",
			"items":   "fragmentos de esa hoja, con placing.",
		},
		"itemFields": map[string]any{
			"id":           "minúsculas, números, punto, guion o raya baja. Máximo 61 caracteres, porque la respuesta añade -r.",
			"kind":         "titulo, parrafo, unidad, pregunta, dictado, foto, blanco, tabla, multiplicacion, division, redondeo o mat.",
			"col":          "en rows: 0 a 4. en grid: celda desde 1.",
			"row":          "fila o celda de inicio, desde 1.",
			"width":        "en rows: porcentaje. en grid: celdas.",
			"rows":         "alto en filas. Úsalo en titulo, parrafo, unidad, foto y blanco.",
			"promptRows":   "alto del enunciado, en filas. Úsalo en pregunta, dictado y ejercicios de Matemática.",
			"answerRows":   "alto del recuadro de respuesta, en filas.",
			"text":         "texto visible del fragmento o de la pregunta.",
			"questionType": "identificacion, si-no, frase-corta, evidencia o recomendacion.",
			"objective":    "objetivo de esa pregunta.",
			"hint":         "pista de la respuesta esperada, sin dictar de más.",
			"citations":    "solo en Biblia: arreglo de citas posibles de esa pregunta. No se imprime en la hoja.",
			"exercise":     "tabla, multiplicacion, division o redondeo.",
			"a":            "primer número del ejercicio.",
			"b":            "segundo número del ejercicio.",
			"meta":         "lista de {key, value} con campos extra.",
		},
		"sheetKinds": []string{"clase", "actividad", "evidencia", "dictado"},
		"itemKinds":  []string{"titulo", "parrafo", "unidad", "pregunta", "dictado", "foto", "blanco", "tabla", "multiplicacion", "division", "redondeo", "mat"},
		"pairs":      "pregunta, dictado, mat, tabla, multiplicacion, division y redondeo crean solas su recuadro de respuesta. No mandes respuesta, dictado-respuesta ni mat-respuesta.",
		"rules": []string{
			"Devuelve solo el JSON. Sin markdown, sin comentarios y sin texto alrededor.",
			"format es homework-v2-class y version es 1.",
			"No uses milímetros, x, y, w ni h. El placing va en col, row, width y rows.",
			"En lattice rows, width es porcentaje. En lattice grid, width es cantidad de celdas.",
			"La primera línea de contenido es row 1. Si la actividad tiene título, ese título ocupa row 1 y la pregunta 1 empieza en row 2 de esa columna.",
			"Desde el día 59, después de un parrafo va un blanco de una fila. Antes de un titulo va un blanco de una fila, salvo que ese titulo sea el primer ítem de su columna. Un solo blanco entre el párrafo y el título siguiente alcanza.",
			"Cada pregunta lleva promptRows y answerRows. El servidor crea el recuadro de respuesta en la fila inmediata debajo de la pregunta. En Líneas, promptRows cuenta solo las filas del texto, y entre el recuadro y la pregunta siguiente de la misma columna queda una fila en blanco.",
			"No inventes otra materia, otro día ni el tema de otra semana.",
			"En las clases nuevas, cada pregunta dice de forma explícita cada requisito que la revisión va a calificar. La pregunta misma dice que la respuesta se espera desde una perspectiva protestante reformada. Una regla oculta de revisión no alcanza.",
			"En Biblia, cada pregunta lleva citations, el arreglo de citas posibles. En las clases nuevas de Biblia, la pregunta pide esa cita. La revisión exige la cita solo cuando la pregunta la pide. Si la pregunta no pide cita, no se penaliza la respuesta por no traerla. Si la pregunta sí pide cita, faltar la cita es un fallo.",
			"Si omites la hoja evidencia, el servidor añade las seis fotos.",
			"La hoja evidencia queda siempre al final. Si las preguntas no caben, la hoja extra de actividad va antes de la evidencia.",
		},
		"endpoints": map[string]any{
			"docs":     "GET /api/v1/docs",
			"upload":   "POST /api/v1/homework-v2/from-json",
			"download": "POST /api/v1/homework-v2/class-json",
			"generate": "POST /api/v1/homework-v2/generate y POST /api/eoschool/curriculum/homework-v2/generate",
			"creator":  "POST /api/eoschool/curriculum/homework-v2/from-json y POST /api/eoschool/curriculum/homework-v2/class-json",
		},
		"example": homeworkV2ClassJSONExample(),
	}
}

func homeworkV2ClassJSONExample() map[string]any {
	return map[string]any{
		"format": homeworkV2ClassJSONFormat, "version": 1,
		"title": "Dos recomendaciones", "level": "3er grado", "section": "len", "planDay": 56,
		"objective": "Recomienda obras literarias.",
		"sheets": []map[string]any{
			{
				"index": 1, "kind": "clase", "lattice": "rows",
				"items": []map[string]any{
					{"id": "t1", "kind": "titulo", "col": 1, "row": 1, "width": 100, "rows": 1, "text": "Dos recomendaciones"},
					{"id": "p1", "kind": "parrafo", "col": 1, "row": 2, "width": 100, "rows": 4, "text": "Un cuento tiene título y autor."},
				},
			},
			{
				"index": 2, "kind": "actividad", "lattice": "rows",
				"items": []map[string]any{
					{"id": "h2", "kind": "titulo", "col": 1, "row": 1, "width": 100, "rows": 1, "text": "Escribe"},
					{"id": "q1", "kind": "pregunta", "col": 1, "row": 2, "width": 100, "promptRows": 3, "answerRows": 4, "text": "¿Qué cuento recomiendas?", "questionType": "recomendacion", "hint": "título y autor"},
				},
			},
		},
	}
}

func homeworkV2ClassJSONLLM() string {
	example, _ := json.MarshalIndent(homeworkV2ClassJSONExample(), "", "  ")
	return strings.TrimSpace(`
Eres el autor de una clase v2 de Homeschool Venezuela. Devuelve solo un JSON válido, sin markdown y sin texto alrededor.

Lee primero GET https://homeschoolvzla.com/api/v1/docs y usa payloadSchema.homeworkV2.classJson. Este texto es esa misma instrucción.

El JSON tiene format homework-v2-class y version 1. Campos de la clase: title, level, section, planDay, objective, sheets.
section es bib, len, ide, cie, mat, eng o ia. planDay va de 56 a 200. level es 3er grado.

Cada hoja tiene index, kind, lattice e items.
kind de hoja: clase, actividad, evidencia o dictado.
lattice: rows, grid o lines. Matemática usa grid. Hasta el día 60, las demás materias usan rows, salvo que pidas lo contrario. lines vale en la Biblia de los días 59 y 60, y desde el día 61 en toda materia que no sea Matemática, con líneas de 6 mm y letra de 4 mm. El día 59 no reemplaza la Filas asignada; el día 60 sí es la hoja que abre el niño. Desde el día 61 esa hoja de Líneas es la que abre el niño.

Cada ítem lleva id, kind, col, row, width y el alto.
kind de ítem: titulo, parrafo, unidad, pregunta, dictado, foto, blanco, tabla, multiplicacion, division, redondeo o mat.
id en minúsculas, números, punto, guion o raya baja. Máximo 61 caracteres.

Hoja rows:
- row 1 es la primera línea de contenido.
- col 1 a 4 es la columna. Si falta, es 1. col 0 usa el ancho útil de toda la hoja.
- width es el porcentaje de esa columna, de 1 a 100. 100 llena la columna.
- rows, promptRows y answerRows son filas. Una fila mide 3 mm y el hueco mide 1 mm.

Hoja grid:
- row 1 y col 1 son la primera celda de contenido.
- width, rows, promptRows y answerRows son celdas de 3 mm.

titulo, parrafo, unidad, foto y blanco usan rows.
pregunta, dictado, mat, tabla, multiplicacion, division y redondeo usan promptRows y answerRows.
No mandes el recuadro de respuesta. El servidor lo crea.
No uses x, y, w, h ni milímetros.

Si la hoja de actividad tiene título, ese título ocupa row 1 de su columna y la pregunta 1 empieza en row 2.
Desde el día 59, después de un parrafo va un blanco de una fila. Antes de un titulo va un blanco, salvo que el titulo abra la columna. Un blanco entre el párrafo y el título siguiente alcanza. La caja de respuesta empieza en la fila inmediata después de la pregunta. En Líneas, entre el bajo del rectángulo de respuesta y la pregunta siguiente de la misma columna queda exactamente una fila en blanco.
questionType es identificacion, si-no, frase-corta, evidencia o recomendacion.
hint es la pista de la respuesta. objective es el objetivo de la ficha.
En las clases nuevas, cada pregunta dice de forma explícita cada requisito que la revisión va a calificar. La pregunta misma dice que la respuesta se espera desde una perspectiva protestante reformada. Una regla oculta de revisión no alcanza.
En Biblia, cada pregunta lleva citations, el arreglo de citas posibles. En las clases nuevas de Biblia, la pregunta pide esa cita. La revisión exige la cita solo cuando la pregunta la pide. Si la pregunta no pide cita, no se penaliza la respuesta por no traerla. Si la pregunta sí pide cita, faltar la cita es un fallo.
En Matemática, exercise es tabla, multiplicacion, division o redondeo, con a y b.

Si omites la hoja evidencia, el servidor añade seis fotos.
La hoja evidencia queda siempre al final. Si las preguntas no caben, la hoja extra de actividad va antes de la evidencia.
Para pedir una clase nueva del día: POST /api/v1/homework-v2/generate con planDay y section. Desde el día 59 esa generación usa las medidas del creador.
Para entregar una clase ya colocada: POST /api/v1/homework-v2/from-json con este JSON.
Para bajar una clase ya colocada: POST /api/v1/homework-v2/class-json con la hoja guardada.

Ejemplo:
`) + "\n" + string(example)
}

func parseHomeworkV2ClassJSON(raw []byte) (homeworkV2SheetDoc, string, error) {
	var src homeworkV2ClassJSON
	var out homeworkV2SheetDoc
	if err := json.Unmarshal(raw, &src); err != nil {
		return out, "", fmt.Errorf("json")
	}
	if strings.TrimSpace(src.Format) != homeworkV2ClassJSONFormat || src.Version != homeworkV2ClassJSONVersion {
		return out, "", fmt.Errorf("format")
	}
	section := strings.TrimSpace(src.Section)
	if src.PlanDay < homeworkV2FromDay || src.PlanDay > 200 || !eoschoolCurriculumSectionIDs[section] {
		return out, "", fmt.Errorf("day")
	}
	if len(src.Sheets) == 0 {
		return out, "", fmt.Errorf("sheets")
	}
	out.Title = strings.TrimSpace(src.Title)
	out.Level = strings.TrimSpace(src.Level)
	if out.Level == "" {
		out.Level = "3er grado"
	}
	out.Section = section
	out.PlanDay = src.PlanDay
	out.Published = false
	seq := 0
	nextID := func(prefix string) string {
		seq++
		return prefix + fmt.Sprintf("%d", seq)
	}
	hasEvidence := false
	for i, sheet := range src.Sheets {
		index := sheet.Index
		if index < 1 {
			index = i + 1
		}
		kind := strings.TrimSpace(sheet.Kind)
		if kind == "" {
			kind = pdf.HomeworkKindClass
		}
		if kind == pdf.HomeworkKindEvidence {
			hasEvidence = true
		}
		lattice := homeworkV2Lattice(section, sheet.Lattice)
		if lattice == homeworkV2LatticeLines && !homeworkV2LinesDay(src.PlanDay, section) {
			lattice = homeworkV2Lattice(section, "")
		}
		if homeworkV2LinesOpenDay(src.PlanDay, section) && kind != pdf.HomeworkKindEvidence {
			lattice = homeworkV2LatticeLines
		}
		out.Sheets = append(out.Sheets, homeworkV2Page{
			Index: index, Kind: kind, Header: homeworkV2Header(src.PlanDay, section, index), Lattice: lattice,
		})
		for _, item := range sheet.Items {
			built, err := homeworkV2ClassJSONItems(item, index, lattice, section, src.PlanDay, src.Objective, nextID)
			if err != nil {
				return out, "", err
			}
			out.Items = append(out.Items, built...)
		}
	}
	if !hasEvidence {
		photoSheet := len(out.Sheets) + 1
		out.Sheets = append(out.Sheets, homeworkV2Page{
			Index: photoSheet, Kind: pdf.HomeworkKindEvidence, Header: homeworkV2Header(src.PlanDay, section, photoSheet), Lattice: homeworkV2Lattice(section, ""),
		})
		out.Items = append(out.Items, homeworkV2PhotoItems(photoSheet, section, src.PlanDay)...)
	}
	homeworkV2KeepEvidenceLast(&out)
	if err := homeworkV2BibleReadingOK(src.PlanDay, section, out); err != nil {
		return homeworkV2SheetDoc{}, "", err
	}
	return out, strings.TrimSpace(src.Objective), nil
}

func homeworkV2ClassJSONItems(src homeworkV2ClassItemJSON, sheet int, lattice, section string, planDay int, objective string, nextID func(string) string) ([]homeworkV2Item, error) {
	kind := strings.TrimSpace(src.Kind)
	if kind == "respuesta" || kind == "dictado-respuesta" || kind == "mat-respuesta" {
		return nil, nil
	}
	if kind == "imagen" {
		kind = "foto"
	}
	if !homeworkV2KindOK(kind) {
		return nil, fmt.Errorf("kind")
	}
	id := homeworkV2ClassJSONID(src.ID, nextID)
	pair := homeworkV2ClassJSONPaired(kind)
	x, y, w, promptH, answerH, err := homeworkV2ClassJSONBox(src, lattice, pair)
	if err != nil {
		return nil, err
	}
	text := strings.TrimSpace(src.Text)
	if text == "" && src.Exercise != "" {
		text = strings.TrimSpace(fmt.Sprintf("%s %d %d", src.Exercise, src.A, src.B))
	}
	itemObjective := strings.TrimSpace(src.Objective)
	if itemObjective == "" {
		itemObjective = objective
	}
	prompt := homeworkV2Item{
		ID: id, Kind: kind, Sheet: sheet, X: x, Y: y, W: w, H: promptH,
		Text: text, Read: kind != "foto" && kind != "blanco", Section: section, PlanDay: planDay,
		QuestionType: strings.TrimSpace(src.QuestionType), Objective: itemObjective, Hint: strings.TrimSpace(src.Hint), Meta: src.Meta,
	}
	if cites := cleanHomeworkV2Citations(src.Citations); len(cites) > 0 {
		prompt.Meta = append(prompt.Meta, homeworkV2Meta{Key: "citations", Value: strings.Join(cites, " | ")})
	}
	if kind == "foto" || kind == "blanco" {
		prompt.Read = false
	}
	if !pair {
		if !clampHomeworkV2Box(&prompt) {
			return nil, fmt.Errorf("box")
		}
		return []homeworkV2Item{prompt}, nil
	}
	aid := id + "-r"
	if !homeworkV2ItemID.MatchString(aid) {
		return nil, fmt.Errorf("id")
	}
	answerKind := "respuesta"
	if kind == "dictado" {
		answerKind = "dictado-respuesta"
	} else if kind != "pregunta" {
		answerKind = "mat-respuesta"
		prompt.Kind = kind
		if kind == "tabla" || kind == "multiplicacion" || kind == "division" || kind == "redondeo" {
			prompt.Kind = kind
		}
	}
	gap := homeworkV2Gap
	if lattice == "grid" || lattice == homeworkV2LatticeLines {
		gap = 0
	}
	prompt.PromptH = promptH
	prompt.PairID = aid
	prompt.H = promptH + gap + answerH
	answer := homeworkV2Item{
		ID: aid, Kind: answerKind, Sheet: sheet,
		X: x, Y: y + promptH + gap, W: w, H: answerH,
		PairID: id, Section: section, PlanDay: planDay,
	}
	if !clampHomeworkV2Box(&prompt) || !clampHomeworkV2Box(&answer) {
		return nil, fmt.Errorf("box")
	}
	return []homeworkV2Item{prompt, answer}, nil
}

func homeworkV2ClassJSONPaired(kind string) bool {
	switch kind {
	case "pregunta", "dictado", "mat", "tabla", "multiplicacion", "division", "redondeo":
		return true
	default:
		return false
	}
}

func homeworkV2ClassJSONID(raw string, nextID func(string) string) string {
	id := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	for _, r := range id {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	id = b.String()
	if id == "" || !homeworkV2ItemID.MatchString(id) || len(id) > 61 {
		return nextID("j")
	}
	return id
}

func homeworkV2ClassJSONBox(src homeworkV2ClassItemJSON, lattice string, pair bool) (x, y, w, promptH, answerH float64, err error) {
	row := src.Row
	if row < 1 {
		row = 1
	}
	width := src.Width
	if width <= 0 {
		if lattice == "grid" {
			width = 20
		} else {
			width = 100
		}
	}
	promptRows := src.PromptRows
	answerRows := src.AnswerRows
	rows := src.Rows
	if pair {
		if promptRows < 1 {
			promptRows = 3
		}
		if answerRows < 1 {
			if lattice == "grid" {
				answerRows = 2
			} else {
				answerRows = 4
			}
		}
	} else if rows < 1 {
		rows = 1
	}
	if lattice == "grid" {
		col := 1
		if src.Col != nil && *src.Col > 0 {
			col = *src.Col
		}
		x = homeworkV2Margin + float64(col-1)*homeworkV2Row
		y = homeworkV2SnapGrid(homeworkV2ContentY) + float64(row-1)*homeworkV2Row
		w = float64(int(width+0.5)) * homeworkV2Row
		if w < homeworkV2Row {
			w = homeworkV2Row
		}
		if pair {
			promptH = float64(promptRows) * homeworkV2Row
			answerH = float64(answerRows) * homeworkV2Row
		} else {
			promptH = float64(rows) * homeworkV2Row
		}
		return x, y, w, promptH, answerH, nil
	}
	if lattice == homeworkV2LatticeLines {
		col := 1
		if src.Col != nil {
			col = *src.Col
		}
		x, colW, boxErr := homeworkV2ClassJSONCol(col)
		if boxErr != nil {
			return 0, 0, 0, 0, 0, boxErr
		}
		if width > 100 {
			width = 100
		}
		w = colW * width / 100
		y = homeworkV2ContentY + float64(row-1)*homeworkV2Line
		if pair {
			promptH = float64(promptRows) * homeworkV2Line
			answerH = float64(answerRows) * homeworkV2Line
		} else {
			promptH = float64(rows) * homeworkV2Line
		}
		return x, y, w, promptH, answerH, nil
	}
	col := 1
	if src.Col != nil {
		col = *src.Col
	}
	x, colW, boxErr := homeworkV2ClassJSONCol(col)
	if boxErr != nil {
		return 0, 0, 0, 0, 0, boxErr
	}
	if width > 100 {
		width = 100
	}
	w = colW * width / 100
	y = homeworkV2ContentY + float64(row-1)*(homeworkV2Row+homeworkV2Gap)
	if pair {
		promptH = homeworkV2BlockH(promptRows)
		answerH = homeworkV2BlockH(answerRows)
	} else {
		promptH = homeworkV2BlockH(rows)
	}
	return x, y, w, promptH, answerH, nil
}

func homeworkV2ClassJSONCol(col int) (x, w float64, err error) {
	if col == 0 {
		return homeworkV2Margin, homeworkV2PageW - 2*homeworkV2Margin, nil
	}
	cols := pdf.Day49Lattice().Columns
	if col < 1 || col > len(cols) {
		return 0, 0, fmt.Errorf("col")
	}
	pair := cols[col-1]
	return pair[0], pair[1] - pair[0], nil
}

func readHomeworkV2ClassJSON(r *http.Request) ([]byte, error) {
	defer r.Body.Close()
	return io.ReadAll(io.LimitReader(r.Body, homeworkV2SheetMax))
}

func (a *App) postHomeworkV2FromJSONHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	if !canCreateHomeworkV2(user) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	a.saveHomeworkV2FromJSON(w, r, user)
}

func (a *App) postHomeworkV2APIFromJSONHandler(w http.ResponseWriter, r *http.Request) {
	user := a.homeworkV2APIUser(w, r)
	if user == nil {
		return
	}
	a.saveHomeworkV2FromJSON(w, r, user)
}

func (a *App) saveHomeworkV2FromJSON(w http.ResponseWriter, r *http.Request, user *User) {
	raw, err := readHomeworkV2ClassJSON(r)
	if err != nil || len(raw) == 0 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	generated, objective, err := parseHomeworkV2ClassJSON(raw)
	if err != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", homeworkV2ClassJSONError(err))
		return
	}
	saved, err := a.saveHomeworkV2Sheet(r.Context(), user, generated)
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sheet": saved, "objective": objective})
}

func homeworkV2ClassJSONError(err error) string {
	switch err.Error() {
	case "json":
		return "El archivo no es JSON."
	case "format":
		return "El JSON debe decir format homework-v2-class y version 1."
	case "day":
		return "La clase JSON empieza en el día 56 y pide una materia válida."
	case "sheets":
		return "El JSON no trae hojas."
	case "kind":
		return "Hay un fragmento con un tipo que la hoja no reconoce."
	case "col":
		return "La columna de un fragmento no existe en esa hoja."
	case "box":
		return "Un fragmento no cabe en la hoja con esas filas y ese ancho."
	case "id":
		return "El id de un fragmento no sirve para su respuesta."
	default:
		return "No se pudo leer la clase del JSON."
	}
}

func homeworkV2SheetToClassJSON(doc homeworkV2SheetDoc, objective string) homeworkV2ClassJSON {
	out := homeworkV2ClassJSON{
		Format: homeworkV2ClassJSONFormat, Version: homeworkV2ClassJSONVersion,
		Title: doc.Title, Level: doc.Level, Section: doc.Section, PlanDay: doc.PlanDay, Objective: strings.TrimSpace(objective),
	}
	if out.Level == "" {
		out.Level = "3er grado"
	}
	answers := map[string]homeworkV2Item{}
	for _, item := range doc.Items {
		if item.Kind == "respuesta" || item.Kind == "dictado-respuesta" || item.Kind == "mat-respuesta" {
			answers[item.ID] = item
		}
	}
	for _, page := range doc.Sheets {
		lattice := homeworkV2Lattice(doc.Section, page.Lattice)
		sheet := homeworkV2ClassSheetJSON{Index: page.Index, Kind: page.Kind, Lattice: lattice}
		for _, item := range doc.Items {
			if item.Sheet != page.Index {
				continue
			}
			if item.Kind == "respuesta" || item.Kind == "dictado-respuesta" || item.Kind == "mat-respuesta" {
				continue
			}
			row := homeworkV2ItemToClassJSON(item, answers[item.PairID], lattice)
			if out.Objective == "" && strings.TrimSpace(item.Objective) != "" {
				out.Objective = strings.TrimSpace(item.Objective)
			}
			sheet.Items = append(sheet.Items, row)
		}
		out.Sheets = append(out.Sheets, sheet)
	}
	return out
}

func homeworkV2ItemToClassJSON(item, answer homeworkV2Item, lattice string) homeworkV2ClassItemJSON {
	col, row, width := homeworkV2ClassJSONPlace(item, lattice)
	out := homeworkV2ClassItemJSON{
		ID: item.ID, Kind: item.Kind, Col: &col, Row: row, Width: width,
		Text: item.Text, QuestionType: item.QuestionType, Objective: item.Objective, Hint: item.Hint, Meta: item.Meta,
	}
	for _, meta := range item.Meta {
		if meta.Key == "citations" && strings.TrimSpace(meta.Value) != "" {
			out.Citations = strings.Split(meta.Value, " | ")
			break
		}
	}
	if item.Kind == "imagen" {
		out.Kind = "foto"
	}
	pair := homeworkV2ClassJSONPaired(item.Kind)
	if lattice == homeworkV2LatticeLines {
		if pair {
			promptH := item.PromptH
			if promptH < homeworkV2Line {
				promptH = item.H
				if answer.H >= homeworkV2Line {
					promptH = item.H - answer.H
				}
			}
			out.PromptRows = homeworkV2ClassJSONLineRows(promptH)
			if answer.H >= homeworkV2Line {
				out.AnswerRows = homeworkV2ClassJSONLineRows(answer.H)
			} else {
				out.AnswerRows = 2
			}
		} else {
			out.Rows = homeworkV2ClassJSONLineRows(item.H)
		}
		return out
	}
	if lattice == "grid" {
		if pair {
			promptH := item.PromptH
			if promptH < homeworkV2Row {
				promptH = item.H
				if answer.H >= homeworkV2Row {
					promptH = item.H - answer.H
				}
			}
			out.PromptRows = homeworkV2ClassJSONGridRows(promptH)
			if answer.H >= homeworkV2Row {
				out.AnswerRows = homeworkV2ClassJSONGridRows(answer.H)
			} else {
				out.AnswerRows = 2
			}
		} else {
			out.Rows = homeworkV2ClassJSONGridRows(item.H)
		}
		return out
	}
	if pair {
		promptH := item.PromptH
		if promptH < homeworkV2Row {
			promptH = item.H
			if answer.H >= homeworkV2Row {
				promptH = answer.Y - item.Y - homeworkV2Gap
			}
		}
		out.PromptRows = homeworkV2Rows(promptH)
		if answer.H >= homeworkV2Row {
			out.AnswerRows = homeworkV2Rows(answer.H)
		} else {
			out.AnswerRows = 2
		}
		return out
	}
	out.Rows = homeworkV2Rows(item.H)
	return out
}

func homeworkV2ClassJSONLineRows(h float64) int {
	n := int(math.Round(h / homeworkV2Line))
	if n < 1 {
		return 1
	}
	return n
}

func homeworkV2ClassJSONGridRows(h float64) int {
	n := int(math.Round(h / homeworkV2Row))
	if n < 1 {
		return 1
	}
	return n
}

func homeworkV2ClassJSONPlace(item homeworkV2Item, lattice string) (col, row int, width float64) {
	if lattice == homeworkV2LatticeLines {
		row = int(math.Round((item.Y-homeworkV2ContentY)/homeworkV2Line)) + 1
		if row < 1 {
			row = 1
		}
		contentW := homeworkV2PageW - 2*homeworkV2Margin
		if item.X <= homeworkV2Margin+1 && item.W >= contentW-2 {
			width = math.Round(item.W / contentW * 100)
			if width < 1 {
				width = 1
			}
			if width > 100 {
				width = 100
			}
			return 0, row, width
		}
		cols := pdf.Day49Lattice().Columns
		col = 1
		if len(cols) > 0 {
			col = homeworkV2ColIndex(item.X, cols) + 1
			colW := cols[col-1][1] - cols[col-1][0]
			if colW > 0 {
				width = math.Round(item.W / colW * 100)
			}
		}
		if width < 1 {
			width = 1
		}
		if width > 100 {
			width = 100
		}
		return col, row, width
	}
	if lattice == "grid" {
		col = int(math.Round((item.X-homeworkV2Margin)/homeworkV2Row)) + 1
		if col < 1 {
			col = 1
		}
		origin := homeworkV2SnapGrid(homeworkV2ContentY)
		row = int(math.Round((item.Y-origin)/homeworkV2Row)) + 1
		if row < 1 {
			row = 1
		}
		width = float64(homeworkV2ClassJSONGridRows(item.W))
		return col, row, width
	}
	row = int(math.Round((item.Y-homeworkV2ContentY)/(homeworkV2Row+homeworkV2Gap))) + 1
	if row < 1 {
		row = 1
	}
	contentW := homeworkV2PageW - 2*homeworkV2Margin
	if item.X <= homeworkV2Margin+1 && item.W >= contentW-2 {
		width = math.Round(item.W / contentW * 100)
		if width < 1 {
			width = 1
		}
		if width > 100 {
			width = 100
		}
		return 0, row, width
	}
	cols := pdf.Day49Lattice().Columns
	cx := item.X + item.W/2
	col = 1
	colW := contentW
	for i, pair := range cols {
		if cx >= pair[0]-0.6 && cx <= pair[1]+0.6 {
			col = i + 1
			colW = pair[1] - pair[0]
			break
		}
	}
	width = math.Round(item.W / colW * 100)
	if width < 1 {
		width = 1
	}
	if width > 100 {
		width = 100
	}
	return col, row, width
}

func (a *App) postHomeworkV2ClassJSONHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	if !canCreateHomeworkV2(user) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	a.writeHomeworkV2ClassJSONFromBody(w, r)
}

func (a *App) postHomeworkV2APIClassJSONHandler(w http.ResponseWriter, r *http.Request) {
	if a.homeworkV2APIUser(w, r) == nil {
		return
	}
	a.writeHomeworkV2ClassJSONFromBody(w, r)
}

func (a *App) writeHomeworkV2ClassJSONFromBody(w http.ResponseWriter, r *http.Request) {
	var body homeworkV2SheetDoc
	if err := decodeHomeworkV2JSON(r, &body, homeworkV2SheetMax); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	writeJSON(w, http.StatusOK, homeworkV2SheetToClassJSON(body, homeworkV2ClassJSONObjective(body)))
}

func (a *App) getHomeworkV2ClassJSONHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	if !canCreateHomeworkV2(user) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	a.writeHomeworkV2ClassJSONFromID(w, r, user)
}

func (a *App) getHomeworkV2APIClassJSONHandler(w http.ResponseWriter, r *http.Request) {
	user := a.homeworkV2APIUser(w, r)
	if user == nil {
		return
	}
	a.writeHomeworkV2ClassJSONFromID(w, r, user)
}

func (a *App) writeHomeworkV2ClassJSONFromID(w http.ResponseWriter, r *http.Request, user *User) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var sheet homeworkV2SheetDoc
	if err := a.homeworkV2Sheets().FindOne(r.Context(), bson.M{"_id": id}).Decode(&sheet); err != nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	if user == nil || (sheet.AuthorID != user.ID && user.Role != roleAdmin && !sheet.Published) {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	writeJSON(w, http.StatusOK, homeworkV2SheetToClassJSON(sheet, homeworkV2ClassJSONObjective(sheet)))
}

func cleanHomeworkV2Citations(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]struct{}{}
	for _, item := range in {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if _, dup := seen[item]; dup {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func homeworkV2ClassJSONObjective(doc homeworkV2SheetDoc) string {
	for _, item := range doc.Items {
		if text := strings.TrimSpace(item.Objective); text != "" {
			return text
		}
	}
	return ""
}
