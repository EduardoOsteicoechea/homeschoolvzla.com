package pdf

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed classsrc/d56/*.review.json classsrc/d57/*.review.json classsrc/d58/*.review.json classsrc/d59/*.review.json classsrc/d6[0-5]/*.review.json
var reviewMetaFiles embed.FS

// ReviewAnswerMeta is the expected answer and the answer type for one question.
type ReviewAnswerMeta struct {
	N         int      `json:"n"`
	Prompt    string   `json:"prompt"`
	Expected  string   `json:"expected"`
	Kind      string   `json:"kind"`
	Example   string   `json:"example"`
	Citations []string `json:"citations"`
}

type reviewMetaDoc struct {
	PlanDay   int                `json:"planDay"`
	Section   string             `json:"section"`
	Questions []ReviewAnswerMeta `json:"questions"`
}

// ReviewAnswerMetas returns the AI review notes for a day and subject, if the class published them.
func ReviewAnswerMetas(planDay int, section string) []ReviewAnswerMeta {
	section = strings.TrimSpace(section)
	name := map[string]string{
		"bib": "biblia", "len": "lenguaje", "ide": "identidad", "cie": "ciencias",
		"mat": "matematica", "eng": "ingles", "ia": "ia",
	}[section]
	if name == "" || planDay < 51 || planDay > 65 {
		return nil
	}
	raw, err := reviewMetaFiles.ReadFile(fmt.Sprintf("classsrc/d%d/%s.review.json", planDay, name))
	if err != nil {
		return nil
	}
	var doc reviewMetaDoc
	if json.Unmarshal(raw, &doc) != nil {
		return nil
	}
	return doc.Questions
}

// ReviewAnswerMetaReady reports whether a published note has any review field.
func ReviewAnswerMetaReady(row ReviewAnswerMeta) bool {
	return strings.TrimSpace(row.Expected) != "" || strings.TrimSpace(row.Kind) != "" || strings.TrimSpace(row.Example) != "" || len(cleanCitations(row.Citations)) > 0
}

func cleanCitations(in []string) []string {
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

// ReviewAnswerCitations returns the published possible citations of one question.
func ReviewAnswerCitations(row ReviewAnswerMeta) []string {
	return cleanCitations(row.Citations)
}

// ReviewAnswerMetaFor finds the note whose prompt is inside the question text.
func ReviewAnswerMetaFor(planDay int, section, question string) (ReviewAnswerMeta, bool) {
	question = strings.TrimSpace(question)
	for _, row := range ReviewAnswerMetas(planDay, section) {
		if !ReviewAnswerMetaReady(row) {
			continue
		}
		if row.Prompt != "" && strings.Contains(question, row.Prompt) {
			return row, true
		}
		if row.N > 0 && strings.HasPrefix(question, fmt.Sprintf("%d.", row.N)) {
			return row, true
		}
	}
	return ReviewAnswerMeta{}, false
}
