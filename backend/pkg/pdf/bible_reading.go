package pdf

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Bible questions must stay on the biblical passages of that day's reading.
// This rule lives with docs/biblia-lectura-del-dia.md and
// .cursor/rules/biblia-lectura-del-dia.mdc. A change in one requires the same
// change in the other two.

type bibleRef struct {
	Book    string
	Chapter int
}

var bibleBookPattern = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(Génesis|Genesis|Éxodo|Exodo|Levítico|Levitico|Números|Numeros|Deuteronomio|Josué|Josue|Jueces|Rut|Samuel|Reyes|Crónicas|Cronicas|Esdras|Nehemías|Nehemias|Ester|Job|Salmos?|Proverbios|Eclesiastés|Eclesiastes|Cantares|Isaías|Isaias|Jeremías|Jeremias|Lamentaciones|Ezequiel|Daniel|Oseas|Joel|Amós|Amos|Abdías|Abdias|Jonás|Jonas|Miqueas|Nahúm|Nahum|Habacuc|Sofonías|Sofonias|Hageo|Zacarías|Zacarias|Malaquías|Malaquias|Mateo|Marcos|Lucas|Juan|Hechos|Romanos|Corintios|Gálatas|Galatas|Efesios|Filipenses|Colosenses|Tesalonicenses|Timoteo|Tito|Filemón|Filemon|Hebreos|Santiago|Pedro|Judas|Apocalipsis)\s+(\d+(?:\s*(?:,|y|e)\s*\d+)*)`)

var bibleWeekPassagePattern = regexp.MustCompile(`(?i)(?:El pasaje de la semana(?: sigue siendo)?|Pasaje de trabajo de la semana)\s*:?\s*[^.]*\.?`)

var bibleQuestionLinePattern = regexp.MustCompile(`^\d+\.\s+`)

var bibleLeeLinePattern = regexp.MustCompile(`(?i)(?:^|\b)(?:Lee(?: hoy estos pasajes)?|Lecturas)\s*:`)

func bibleNormBook(book string) string {
	b := strings.ToLower(strings.TrimSpace(book))
	repl := strings.NewReplacer(
		"á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u",
	)
	b = repl.Replace(b)
	if b == "salmo" || b == "salmos" {
		return "salmos"
	}
	return b
}

func bibleRefsIn(text string) []bibleRef {
	var out []bibleRef
	for _, match := range bibleBookPattern.FindAllStringSubmatch(text, -1) {
		book := bibleNormBook(match[1])
		for _, part := range regexp.MustCompile(`\d+`).FindAllString(match[2], -1) {
			chapter, err := strconv.Atoi(part)
			if err != nil || chapter < 1 {
				continue
			}
			out = append(out, bibleRef{Book: book, Chapter: chapter})
		}
	}
	return out
}

func bibleAddRefs(out map[string]map[int]bool, text string) {
	for _, ref := range bibleRefsIn(text) {
		if out[ref.Book] == nil {
			out[ref.Book] = map[int]bool{}
		}
		out[ref.Book][ref.Chapter] = true
	}
}

func bibleReadingText(source string) string {
	source = bibleWeekPassagePattern.ReplaceAllString(source, " ")
	var lee strings.Builder
	var body strings.Builder
	inEscribe := false
	for _, line := range strings.Split(source, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "## Escribe") {
			inEscribe = true
			continue
		}
		if inEscribe {
			continue
		}
		if bibleQuestionLinePattern.MatchString(trim) {
			continue
		}
		if strings.Contains(strings.ToLower(trim), "no entra") {
			continue
		}
		body.WriteString(line)
		body.WriteByte('\n')
		if bibleLeeLinePattern.MatchString(trim) || strings.Contains(trim, "Lee:") || strings.Contains(trim, "Lee ") {
			lee.WriteString(line)
			lee.WriteByte('\n')
		}
	}
	if lee.Len() > 0 && len(bibleRefsIn(lee.String())) > 0 {
		return lee.String()
	}
	return body.String()
}

func bibleDaySheetLearning(planDay int) string {
	name := "d" + strconv.Itoa(planDay) + ".mppe-day.json"
	rel := filepath.Join("eoschool", "requirements", "curriculum", "day-sheets", name)
	cwd, _ := os.Getwd()
	candidates := []string{
		filepath.Join(cwd, "..", "frontend", rel),
		filepath.Join(cwd, "frontend", rel),
		filepath.Join(cwd, "..", "frontend", "public", rel),
		filepath.Join("/var/www/homeschoolvzla.com/html", rel),
	}
	var raw []byte
	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if err == nil {
			raw = data
			break
		}
	}
	if len(raw) == 0 {
		return ""
	}
	var doc struct {
		Sections []struct {
			ID       string `json:"id"`
			Learning string `json:"learning"`
		} `json:"sections"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return ""
	}
	for _, section := range doc.Sections {
		if section.ID == "bib" {
			return section.Learning
		}
	}
	return ""
}

// BibleDayReading returns the book-and-chapter set of that day's Bible class.
func BibleDayReading(planDay int) map[string]map[int]bool {
	src := strings.TrimSpace(homeworkSources(planDay)["bib"])
	out := map[string]map[int]bool{}
	if src != "" {
		bibleAddRefs(out, bibleReadingText(src))
	}
	if learning := bibleDaySheetLearning(planDay); learning != "" {
		bibleAddRefs(out, bibleWeekPassagePattern.ReplaceAllString(learning, " "))
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func bibleRefAllowed(reading map[string]map[int]bool, ref bibleRef) bool {
	if reading == nil {
		return true
	}
	chapters := reading[ref.Book]
	return chapters != nil && chapters[ref.Chapter]
}

// BibleTextOffReading reports whether text cites a passage outside that day's reading.
func BibleTextOffReading(planDay int, text string) bool {
	reading := BibleDayReading(planDay)
	if reading == nil {
		return false
	}
	text = bibleWeekPassagePattern.ReplaceAllString(text, " ")
	for _, ref := range bibleRefsIn(text) {
		if !bibleRefAllowed(reading, ref) {
			return true
		}
	}
	return false
}

// BibleSheetOffReading reports whether any Bible question cites another passage.
func BibleSheetOffReading(planDay int, texts []string) bool {
	for _, text := range texts {
		if BibleTextOffReading(planDay, text) {
			return true
		}
	}
	for _, meta := range ReviewAnswerMetas(planDay, "bib") {
		if BibleTextOffReading(planDay, meta.Prompt) || BibleTextOffReading(planDay, meta.Expected) || BibleTextOffReading(planDay, meta.Example) {
			return true
		}
		for _, citation := range meta.Citations {
			if BibleTextOffReading(planDay, citation) {
				return true
			}
		}
	}
	return false
}
