package pdf

import (
	"html"
	"regexp"
	"strconv"
	"strings"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/arithsheet"
)

var svgTextMark = regexp.MustCompile(`(?s)<text\b[^>]*>(.*?)</text>`)

// ReviewTarget is one crop the review reads. Page is 1-based.
// Kind is "number" or "name" when Expected is already known.
type ReviewTarget struct {
	Page     int
	ID       string
	X        float64
	Y        float64
	W        float64
	H        float64
	Prompt   string
	Expected string
	Kind     string
	Exercise string
	A        int
	B        int
	Miss     string
}

// HomeworkReviewTargets lists the required crops for a whole-class grade.
func HomeworkReviewTargets(planDay int, section string) ([]ReviewTarget, bool) {
	return homeworkTargets(planDay, section, false)
}

// HomeworkPracticeTargets also allows individual feedback on optional exercises.
func HomeworkPracticeTargets(planDay int, section string) ([]ReviewTarget, bool) {
	return homeworkTargets(planDay, section, true)
}

func homeworkTargets(planDay int, section string, includeOptional bool) ([]ReviewTarget, bool) {
	pages, ok := HomeworkSectionPages(planDay, section)
	if !ok {
		return nil, false
	}
	text, _ := ReviewSheetText(planDay, section)
	out := make([]ReviewTarget, 0)
	for i, page := range pages {
		if page.Kind != HomeworkKindActivity || len(page.Regions) == 0 {
			continue
		}
		if section == "mat" && planDay != 49 && i == len(pages)-1 {
			// The review and presentation days keep the practice sheet for
			// reference. Only the bilingual activity counts toward the grade.
			if !includeOptional && optionalMathPractice(planDay) {
				continue
			}
			if len(page.Units) > 0 {
				for _, region := range page.Regions {
					prompt := strings.TrimSpace(unitQuestion(page, region.ID))
					if prompt == "" {
						prompt = "Respuesta"
					}
					item := ReviewTarget{
						Page: i + 1,
						ID:   region.ID,
						X:    region.X, Y: region.Y, W: region.W, H: region.H,
						Prompt:   prompt,
						Exercise: region.Exercise,
						A:        region.A,
						B:        region.B,
					}
					if !applyExerciseTarget(&item) {
						if a, b, ok := timesFact(prompt); ok {
							item.Expected = strconv.Itoa(a * b)
							item.Kind = "number"
							item.Miss = "El número no es el de la cuenta."
						}
						if a, b, ok := ProductPair(prompt); ok {
							item.Expected = strconv.Itoa(a * b)
							item.Kind = "number"
							item.Miss = "El total no es el de la cuenta."
						}
					}
					out = append(out, item)
				}
				continue
			}
			cells := arithsheet.PracticeCells(mathPracticeArgs(planDay))
			for j, region := range page.Regions {
				item := ReviewTarget{
					Page: i + 1,
					ID:   region.ID,
					X:    region.X, Y: region.Y, W: region.W, H: region.H,
				}
				if j < len(cells) {
					item.Prompt = cells[j].Prompt
					item.Expected = cells[j].Expected
					item.Kind = cells[j].Kind
					item.Miss = cells[j].Miss
				}
				if strings.TrimSpace(item.Prompt) == "" {
					item.Prompt = "Respuesta"
				}
				out = append(out, item)
			}
			continue
		}
		for _, region := range page.Regions {
			prompt := unitQuestion(page, region.ID)
			if strings.TrimSpace(prompt) == "" {
				prompt = activityPrompt(text, region.ID)
			}
			if strings.TrimSpace(prompt) == "" {
				prompt = "Respuesta"
			}
			out = append(out, ReviewTarget{
				Page: i + 1,
				ID:   region.ID,
				X:    region.X, Y: region.Y, W: region.W, H: region.H,
				Prompt: prompt,
			})
		}
	}
	return out, true
}

func applyExerciseTarget(item *ReviewTarget) bool {
	if item == nil {
		return false
	}
	switch item.Exercise {
	case "tabla":
		if item.A < 1 || item.B < 1 {
			return false
		}
		item.Prompt = strconv.Itoa(item.A) + " × " + strconv.Itoa(item.B) + " ="
		item.Expected = strconv.Itoa(item.A * item.B)
		item.Kind = "number"
		item.Miss = "El número no es el de la cuenta."
		return true
	case "multiplicacion":
		if item.A < 100 || item.B < 100 {
			return false
		}
		item.Prompt = strconv.Itoa(item.A) + " × " + strconv.Itoa(item.B)
		item.Expected = strconv.Itoa(item.A * item.B)
		item.Kind = "number"
		item.Miss = "El total no es el de la cuenta."
		return true
	case "redondeo":
		mode := item.B / 10
		place := item.B % 10
		if item.A < 1 || mode < 1 || mode > 3 || place < 1 || place > 6 {
			return false
		}
		item.Prompt = roundingPrompt(item.A, mode, place)
		item.Expected = strconv.Itoa(roundPlace(item.A, mode, place))
		item.Kind = "number"
		item.Miss = "El redondeo no es el de esa posición."
		return true
	case "figura":
		item.Prompt = "Dibuja las figuras sobre la foto."
		item.Kind = "name"
		if item.A == 4 {
			item.Prompt = "Marca con línea roja discontinua los círculos y las esferas de la foto, en su perspectiva."
			item.Kind = ""
		}
		return true
	case "propiedad":
		item.Prompt = "Escribe una propiedad de las figuras."
		item.Kind = "name"
		if item.B == 10 {
			item.Prompt = "Describe 5 formas circulares o esféricas y sus propiedades."
			item.Kind = ""
		}
		return true
	case "division":
		if item.A < 1 || item.B == 0 {
			return false
		}
		item.Prompt = strconv.Itoa(item.A) + " ÷ " + strconv.Itoa(item.B)
		q := item.A / item.B
		r := item.A % item.B
		item.Expected = strconv.Itoa(q)
		if r != 0 {
			item.Expected = strconv.Itoa(q) + " residuo " + strconv.Itoa(r)
		}
		item.Kind = "division"
		item.Miss = "El cociente no es el de la división."
		return true
	default:
		return false
	}
}

func roundingPrompt(n, mode, place int) string {
	modes := []string{"", "aproximada", "baja", "alza"}
	places := []string{"", "la unidad", "la decena", "la centena", "la unidad de mil", "la decena de mil", "la centena de mil"}
	return strconv.Itoa(n) + ", " + modes[mode] + ", " + places[place]
}

func roundPlace(n, mode, place int) int {
	div := 1
	for i := 1; i < place; i++ {
		div *= 10
	}
	if div == 1 {
		return n
	}
	down := (n / div) * div
	rem := n % div
	switch mode {
	case 2:
		return down
	case 3:
		if rem == 0 {
			return n
		}
		return down + div
	default:
		if rem*2 >= div {
			return down + div
		}
		return down
	}
}

// ProductPair reads a long multiplication printed as digits, with or without spaces between them.
func ProductPair(prompt string) (int, int, bool) {
	s := strings.TrimSpace(prompt)
	s = strings.TrimSuffix(s, "=")
	s = strings.TrimSpace(s)
	parts := strings.Split(s, "×")
	if len(parts) != 2 {
		return 0, 0, false
	}
	a, errA := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(parts[0]), " ", ""))
	b, errB := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(parts[1]), " ", ""))
	if errA != nil || errB != nil || a < 100 || a > 9999 || b < 100 || b > 999 {
		return 0, 0, false
	}
	return a, b, true
}

func timesFact(prompt string) (int, int, bool) {
	s := strings.TrimSpace(prompt)
	s = strings.TrimSuffix(s, "=")
	s = strings.TrimSpace(s)
	parts := strings.Split(s, "×")
	if len(parts) != 2 {
		return 0, 0, false
	}
	left := strings.TrimSpace(parts[0])
	right := strings.TrimSpace(parts[1])
	if strings.Contains(left, " ") || strings.Contains(right, " ") {
		return 0, 0, false
	}
	a, errA := strconv.Atoi(left)
	b, errB := strconv.Atoi(right)
	if errA != nil || errB != nil {
		return 0, 0, false
	}
	return a, b, true
}

func unitQuestion(page HomeworkPage, id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	for _, unit := range page.Units {
		if unit.ID != id {
			continue
		}
		return svgPlain(unit.SVG)
	}
	return ""
}

func svgPlain(svg string) string {
	found := svgTextMark.FindAllStringSubmatch(svg, -1)
	parts := make([]string, 0, len(found))
	for _, match := range found {
		line := strings.TrimSpace(html.UnescapeString(match[1]))
		if line != "" {
			parts = append(parts, line)
		}
	}
	return strings.Join(parts, " ")
}

func activityPrompt(src, id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	if id == "escribe" {
		return escribePrompt(lines)
	}
	inActivity := false
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "@@HOJA" {
			inActivity = true
			continue
		}
		if !inActivity {
			continue
		}
		n, ok := activityNumber(trim)
		if !ok || n != id {
			continue
		}
		parts := []string{trim}
		for _, next := range lines[i+1:] {
			nt := strings.TrimSpace(next)
			if isParallelMark(nt) {
				continue
			}
			if nt == "" || strings.HasPrefix(nt, "@@") || strings.HasPrefix(nt, "## ") || isUnderscoreLine(nt) {
				break
			}
			if _, numbered := activityNumber(nt); numbered {
				break
			}
			parts = append(parts, nt)
		}
		return strings.Join(parts, " ")
	}
	return ""
}

func escribePrompt(lines []string) string {
	inActivity := false
	seen := false
	parts := make([]string, 0, 4)
	for _, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "@@HOJA" {
			inActivity = true
			continue
		}
		if !inActivity {
			continue
		}
		if strings.HasPrefix(trim, "## ") && strings.EqualFold(strings.TrimSpace(trim[3:]), "Escribe") {
			seen = true
			parts = append(parts, "Escribe")
			continue
		}
		if !seen {
			continue
		}
		if isParallelMark(trim) {
			continue
		}
		if trim == "" || strings.HasPrefix(trim, "## ") || strings.HasPrefix(trim, "@@") || isUnderscoreLine(trim) {
			if len(parts) > 1 || (len(parts) == 1 && trim != "") {
				break
			}
			continue
		}
		parts = append(parts, trim)
	}
	return strings.Join(parts, " ")
}
