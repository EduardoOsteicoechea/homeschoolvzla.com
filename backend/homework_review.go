package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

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
	Prompt    string `json:"prompt"`
	Answer    string `json:"answer"`
	Correct   bool   `json:"correct"`
	Narration string `json:"narration"`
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
		if len(clean) == 40 {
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

func reviewPrompt(section string, questions []string) string {
	var b strings.Builder
	b.WriteString("Materia: ")
	b.WriteString(reviewSubjectName(section))
	b.WriteString(".\n")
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

func reviewRecord(summary, transcript string, fills []pdf.ClassRetryAnswer) EoschoolActivityRecord {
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
	for _, fill := range fills {
		ok := fill.Correct
		items = append(items, EoschoolActivityItem{
			Kind:    "text",
			Prompt:  fill.Prompt,
			Answer:  fill.Answer,
			Correct: &ok,
			Note:    fill.Narration,
		})
	}
	return EoschoolActivityRecord{
		Summary: summary,
		Rewrite: transcript,
		Kind:    "prose",
		Items:   items,
	}
}
