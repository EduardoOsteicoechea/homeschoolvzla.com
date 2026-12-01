package main

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var comparisonStop = map[string]struct{}{
	"a": {}, "al": {}, "como": {}, "con": {}, "de": {}, "del": {}, "el": {}, "en": {},
	"entre": {}, "esa": {}, "ese": {}, "esta": {}, "este": {}, "esto": {}, "la": {},
	"las": {}, "lo": {}, "los": {}, "mas": {}, "para": {}, "por": {}, "que": {},
	"se": {}, "sin": {}, "su": {}, "sus": {}, "un": {}, "una": {}, "sobre": {},
	"desde": {}, "cuando": {}, "donde": {}, "cada": {}, "todo": {}, "toda": {},
	"muy": {}, "pero": {}, "tambien": {}, "no": {}, "ni": {}, "si": {}, "hay": {},
	"son": {}, "grade": {}, "year": {}, "years": {}, "key": {}, "stage": {},
	"marco": {}, "grados": {},
}

var comparisonFrame = regexp.MustCompile(`(?i)^(?:en\s+)?(?:grade\s+\d+|years?\s+\d+(?:\s*[–-]\s*\d+)?|key\s+stage\s+\d+|el\s+marco\s+c3,\s+grados\s+[\d\s–-]+,|los\s+grados\s+[\d\s–-]+)\s+`)

var comparisonAbsence = regexp.MustCompile(`(?i)\bno\s+(?:está|estan|están|es\b|son\b|pide|piden|se\s+nombra|queda|quedan|hay|está\s+nombrad|están\s+nombrad)\b|\bno\s+es\s+un\b|\bno\s+están\b|\bno\s+está\s+en\b`)

func comparisonPlain(value string) string {
	folded := norm.NFD.String(strings.ToLower(value))
	var b strings.Builder
	for _, r := range folded {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == ' ' {
			b.WriteRune(r)
			continue
		}
		b.WriteByte(' ')
	}
	return b.String()
}

func comparisonWords(value string) map[string]struct{} {
	out := map[string]struct{}{}
	for _, word := range strings.Fields(comparisonPlain(value)) {
		if len(word) <= 3 {
			continue
		}
		if _, stop := comparisonStop[word]; stop {
			continue
		}
		out[word] = struct{}{}
	}
	return out
}

func comparisonSignature(value string) string {
	words := comparisonWords(value)
	list := make([]string, 0, len(words))
	for word := range words {
		list = append(list, word)
	}
	sort.Strings(list)
	return strings.Join(list, " ")
}

func comparisonSentences(text string) []string {
	var parts []string
	var cur strings.Builder
	for _, r := range text {
		cur.WriteRune(r)
		if r == '.' {
			parts = append(parts, cur.String())
			cur.Reset()
		}
	}
	if strings.TrimSpace(cur.String()) != "" {
		parts = append(parts, cur.String())
	}
	return parts
}

func comparisonRequirement(text string) string {
	var kept []string
	for _, part := range comparisonSentences(strings.Join(strings.Fields(text), " ")) {
		part = strings.TrimSpace(part)
		if part == "" || comparisonAbsence.MatchString(part) {
			continue
		}
		kept = append(kept, part)
	}
	joined := strings.TrimSpace(comparisonFrame.ReplaceAllString(strings.Join(kept, " "), ""))
	if joined == "" {
		return ""
	}
	runes := []rune(joined)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func comparisonHolds(cell comparisonCell) bool {
	return cell.Fit == "directo" && comparisonRequirement(cell.Text) != ""
}

func comparisonNovel(base, clause string) bool {
	foreign := comparisonWords(clause)
	if len(foreign) == 0 {
		return false
	}
	known := comparisonWords(base)
	shared := 0
	for word := range foreign {
		if _, ok := known[word]; ok {
			shared++
		}
	}
	novel := len(foreign) - shared
	return novel >= 2 && float64(shared)/float64(len(foreign)) < 0.55
}

func comparisonUnique(clauses []string) []string {
	var kept []string
	for _, clause := range clauses {
		sign := comparisonSignature(clause)
		if sign == "" {
			continue
		}
		next := map[string]struct{}{}
		for _, word := range strings.Fields(sign) {
			next[word] = struct{}{}
		}
		duplicate := false
		for _, previous := range kept {
			prev := map[string]struct{}{}
			for _, word := range strings.Fields(comparisonSignature(previous)) {
				prev[word] = struct{}{}
			}
			shared := 0
			for word := range next {
				if _, ok := prev[word]; ok {
					shared++
				}
			}
			union := map[string]struct{}{}
			for word := range prev {
				union[word] = struct{}{}
			}
			for word := range next {
				union[word] = struct{}{}
			}
			if len(union) > 0 && float64(shared)/float64(len(union)) >= 0.7 {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		if strings.HasSuffix(clause, ".") {
			kept = append(kept, clause)
			continue
		}
		kept = append(kept, clause+".")
	}
	return kept
}

func comparisonAdditions(learning string, cells []comparisonCell) []string {
	var found []string
	acc := learning
	for _, cell := range cells {
		if !comparisonHolds(cell) {
			continue
		}
		clause := comparisonRequirement(cell.Text)
		if !comparisonNovel(acc, clause) {
			continue
		}
		found = append(found, clause)
		acc = acc + " " + clause
	}
	return comparisonUnique(found)
}

func comparisonHomeschool(learning string, cells []comparisonCell) (string, bool) {
	extras := comparisonAdditions(learning, cells)
	if len(extras) == 0 {
		return learning, false
	}
	base := strings.TrimRight(strings.TrimSpace(learning), ".。…")
	parts := make([]string, 0, len(extras))
	for _, extra := range extras {
		sentence := strings.TrimRight(strings.TrimSpace(extra), ".。")
		if sentence == "" {
			continue
		}
		runes := []rune(sentence)
		runes[0] = unicode.ToLower(runes[0])
		parts = append(parts, string(runes))
	}
	return base + ". Además, " + strings.Join(parts, "; ") + ".", true
}
