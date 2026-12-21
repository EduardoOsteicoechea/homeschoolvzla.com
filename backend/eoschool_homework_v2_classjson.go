package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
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
	Meta         []homeworkV2Meta `json:"meta"`
}

func homeworkV2ClassJSONSchema() map[string]any {
	return map[string]any{
		"format":  homeworkV2ClassJSONFormat,
		"version": homeworkV2ClassJSONVersion,
		"does":    "Un agente entrega la clase hecha. El creador la sube y el servidor coloca cada caja.",
		"page": map[string]any{
			"rowSheet":  "Hoja de filas: row 1 es la primera línea de contenido. width es el porcentaje del ancho de la columna, de 1 a 100. col 1 a 4 es la columna; si falta, es la 1. col 0 usa el ancho útil de la hoja. rows, promptRows y answerRows son filas de 3 mm con hueco de 1 mm.",
			"gridSheet": "Hoja reticular: row 1 y col 1 son la primera celda de contenido. width, rows, promptRows y answerRows son celdas de 3 mm.",
		},
		"sheetKinds": []string{"clase", "actividad", "evidencia", "dictado"},
		"itemKinds":  []string{"titulo", "parrafo", "pregunta", "dictado", "foto", "blanco", "tabla", "multiplicacion", "division", "redondeo", "mat"},
		"pairs":      "pregunta, dictado, mat, tabla, multiplicacion, division y redondeo crean solas su recuadro de respuesta. No hace falta mandar respuesta, dictado-respuesta ni mat-respuesta.",
		"example": map[string]any{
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
						{"id": "q1", "kind": "pregunta", "col": 1, "row": 2, "width": 100, "promptRows": 3, "answerRows": 2, "text": "¿Qué cuento recomiendas?", "questionType": "recomendacion", "hint": "título y autor"},
					},
				},
			},
		},
	}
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
	return out, strings.TrimSpace(src.Objective), nil
}

func homeworkV2ClassJSONItems(src homeworkV2ClassItemJSON, sheet int, lattice, section string, planDay int, objective string, nextID func(string) string) ([]homeworkV2Item, error) {
	kind := strings.TrimSpace(src.Kind)
	if kind == "respuesta" || kind == "dictado-respuesta" || kind == "mat-respuesta" {
		return nil, nil
	}
	if !homeworkV2KindOK(kind) || kind == "unidad" || kind == "imagen" {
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
	if lattice == "grid" {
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
			answerRows = 2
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
	user := a.requireV2Admin(w, r)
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
