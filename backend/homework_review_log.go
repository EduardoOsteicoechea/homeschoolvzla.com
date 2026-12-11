package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"image"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	reviewLogKeep  = 30
	reviewLogSteps = 1024
	reviewLogRunes = 400
)

type reviewStep struct {
	At     string `json:"at"`
	Action string `json:"action"`
	Detail string `json:"detail"`
}

type reviewTrace struct {
	mu      sync.Mutex
	ID      string
	At      time.Time
	Kind    string
	Day     int
	Section string
	Page    int
	Region  string
	Prompt  string
	Steps   []reviewStep
}

type reviewTraceKey struct{}

var (
	reviewLogMu sync.Mutex
	reviewLogs  []*reviewTrace
)

func newReviewTrace(kind string, day int, section string, page int, region, prompt string) *reviewTrace {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	return &reviewTrace{
		ID:      hex.EncodeToString(buf),
		At:      time.Now().UTC(),
		Kind:    kind,
		Day:     day,
		Section: section,
		Page:    page,
		Region:  region,
		Prompt:  strings.TrimSpace(prompt),
	}
}

func withReviewTrace(ctx context.Context, trace *reviewTrace) context.Context {
	if trace == nil {
		return ctx
	}
	return context.WithValue(ctx, reviewTraceKey{}, trace)
}

func reviewTraceFrom(ctx context.Context) *reviewTrace {
	trace, _ := ctx.Value(reviewTraceKey{}).(*reviewTrace)
	return trace
}

func reviewNote(ctx context.Context, action, detail string) {
	trace := reviewTraceFrom(ctx)
	if trace == nil {
		return
	}
	trace.add(action, detail)
	if job := reviewJobFrom(ctx); job != nil {
		job.setStep(trace.lastLine())
	}
}

func (trace *reviewTrace) lastLine() string {
	if trace == nil {
		return ""
	}
	trace.mu.Lock()
	defer trace.mu.Unlock()
	if len(trace.Steps) == 0 {
		return ""
	}
	step := trace.Steps[len(trace.Steps)-1]
	title := reviewStepTitle(step.Action)
	detail := strings.TrimSpace(step.Detail)
	runes := []rune(detail)
	if len(runes) > 180 {
		detail = string(runes[:180])
	}
	if detail == "" {
		return title
	}
	return title + ". " + detail
}

func reviewStepTitle(action string) string {
	switch action {
	case "pregunta":
		return "Pregunta"
	case "recorte":
		return "Recorte"
	case "edad":
		return "Edad"
	case "criterios":
		return "Criterios"
	case "tema":
		return "Tema"
	case "estadística":
		return "Estadística"
	case "tipo":
		return "Tipo"
	case "copia":
		return "Lectura"
	case "lineas":
		return "Líneas"
	case "linea":
		return "Línea"
	case "cuenta":
		return "Cuenta"
	case "comparar":
		return "Comparación"
	case "nota":
		return "Nota"
	case "dibujo":
		return "Dibujo"
	case "resultado":
		return "Resultado"
	default:
		if action == "" {
			return "Paso"
		}
		return action
	}
}

func (trace *reviewTrace) add(action, detail string) {
	if trace == nil {
		return
	}
	trace.mu.Lock()
	defer trace.mu.Unlock()
	if len(trace.Steps) >= reviewLogSteps {
		return
	}
	trace.Steps = append(trace.Steps, reviewStep{
		At:     time.Now().UTC().Format(time.RFC3339),
		Action: strings.TrimSpace(action),
		Detail: reviewClip(reviewRedact(detail), reviewLogRunes),
	})
}

func keepReviewTrace(trace *reviewTrace) {
	if trace == nil {
		return
	}
	reviewLogMu.Lock()
	defer reviewLogMu.Unlock()
	reviewLogs = append(reviewLogs, trace)
	if len(reviewLogs) > reviewLogKeep {
		reviewLogs = reviewLogs[len(reviewLogs)-reviewLogKeep:]
	}
}

func reviewLogPublic(id string, limit int) []map[string]any {
	if limit < 1 {
		limit = 1
	}
	if limit > reviewLogKeep {
		limit = reviewLogKeep
	}
	reviewLogMu.Lock()
	rows := append([]*reviewTrace(nil), reviewLogs...)
	reviewLogMu.Unlock()
	out := make([]map[string]any, 0, limit)
	for i := len(rows) - 1; i >= 0 && len(out) < limit; i-- {
		row := rows[i]
		if id != "" && row.ID != id {
			continue
		}
		out = append(out, row.public())
		if id != "" {
			break
		}
	}
	return out
}

func (trace *reviewTrace) public() map[string]any {
	if trace == nil {
		return map[string]any{}
	}
	trace.mu.Lock()
	defer trace.mu.Unlock()
	return map[string]any{
		"id":      trace.ID,
		"at":      trace.At.UTC().Format(time.RFC3339),
		"kind":    trace.Kind,
		"day":     trace.Day,
		"section": trace.Section,
		"page":    trace.Page,
		"region":  trace.Region,
		"prompt":  trace.Prompt,
		"text":    trace.lockedText(),
	}
}

func (trace *reviewTrace) text() string {
	if trace == nil {
		return ""
	}
	trace.mu.Lock()
	defer trace.mu.Unlock()
	return trace.lockedText()
}

func (trace *reviewTrace) lockedText() string {
	var b strings.Builder
	fmt.Fprintf(&b, "id %s\n", trace.ID)
	fmt.Fprintf(&b, "cuando %s\n", trace.At.UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "origen %s\n", trace.Kind)
	if trace.Day > 0 {
		fmt.Fprintf(&b, "día %d  %s", trace.Day, trace.Section)
		if trace.Page > 0 {
			fmt.Fprintf(&b, "  hoja %d", trace.Page)
		}
		if trace.Region != "" {
			fmt.Fprintf(&b, "  región %s", trace.Region)
		}
		b.WriteByte('\n')
	}
	if trace.Prompt != "" {
		fmt.Fprintf(&b, "pregunta %s\n", trace.Prompt)
	}
	for i, step := range trace.Steps {
		fmt.Fprintf(&b, "%d. %s  %s\n", i+1, step.Action, step.Detail)
	}
	return strings.TrimSpace(b.String())
}

func reviewImageNote(data []byte) string {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Sprintf("%d bytes, no se midió", len(data))
	}
	b := img.Bounds()
	dark := 0
	total := 0
	for y := b.Min.Y; y < b.Max.Y; y += 2 {
		for x := b.Min.X; x < b.Max.X; x += 2 {
			r, g, bl, _ := img.At(x, y).RGBA()
			total++
			if r>>8 < 230 || g>>8 < 230 || bl>>8 < 230 {
				dark++
			}
		}
	}
	pct := 0.0
	if total > 0 {
		pct = float64(dark) * 100 / float64(total)
	}
	return fmt.Sprintf("%d bytes, %dx%d, tinta %.1f%%", len(data), b.Dx(), b.Dy(), pct)
}

func reviewClip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n]) + "…"
}

func reviewRedact(s string) string {
	if key := strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY")); len(key) > 8 {
		s = strings.ReplaceAll(s, key, "…")
	}
	lower := strings.ToLower(s)
	if i := strings.Index(lower, "bearer "); i >= 0 {
		s = s[:i] + "bearer …"
	}
	return s
}
