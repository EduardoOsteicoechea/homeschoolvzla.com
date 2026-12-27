package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	_ "image/jpeg"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
)

const (
	reviewStepTimeout = 40 * time.Second
	reviewJobTimeout  = 20 * time.Minute
	reviewJobKeep     = 30 * time.Minute
	reviewCropPadMm   = 0.8
	reviewParallel    = 8
)

// reviewHTTP reuses connections. The grade runs several questions at once.
var reviewHTTP = &http.Client{
	Timeout: reviewStepTimeout,
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          32,
		MaxIdleConnsPerHost:   reviewParallel,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   8 * time.Second,
		ExpectContinueTimeout: time.Second,
	},
}

type reviewJob struct {
	mu      sync.Mutex
	id      string
	userID  string
	status  string
	done    int
	total   int
	step    string
	message string
	body    map[string]any
	at      time.Time
	cancel  context.CancelFunc
}

type reviewJobKey struct{}

func withReviewJob(ctx context.Context, job *reviewJob) context.Context {
	if job == nil {
		return ctx
	}
	return context.WithValue(ctx, reviewJobKey{}, job)
}

func reviewJobFrom(ctx context.Context) *reviewJob {
	job, _ := ctx.Value(reviewJobKey{}).(*reviewJob)
	return job
}

var (
	reviewJobMu sync.Mutex
	reviewJobs  = map[string]*reviewJob{}
	balanceMu   sync.Mutex
	balanceSnap deepSeekBalanceSnap
)

type deepSeekBalanceSnap struct {
	at   time.Time
	body map[string]any
	err  error
}

func newReviewJob(userID string) *reviewJob {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	job := &reviewJob{
		id:     hex.EncodeToString(buf),
		userID: userID,
		status: "running",
		at:     time.Now().UTC(),
	}
	reviewJobMu.Lock()
	now := time.Now().UTC()
	for id, item := range reviewJobs {
		item.mu.Lock()
		old := now.Sub(item.at) > reviewJobKeep
		item.mu.Unlock()
		if old {
			delete(reviewJobs, id)
		}
	}
	reviewJobs[job.id] = job
	reviewJobMu.Unlock()
	return job
}

func lookupReviewJob(id, userID string) *reviewJob {
	reviewJobMu.Lock()
	job := reviewJobs[id]
	reviewJobMu.Unlock()
	if job == nil || job.userID != userID {
		return nil
	}
	return job
}

func (job *reviewJob) setProgress(done, total int) {
	job.mu.Lock()
	if job.status == "running" {
		job.done = done
		job.total = total
	}
	job.mu.Unlock()
}

func (job *reviewJob) setStep(line string) {
	job.mu.Lock()
	if job.status == "running" {
		job.step = line
	}
	job.mu.Unlock()
}

func (job *reviewJob) bind(cancel context.CancelFunc) {
	job.mu.Lock()
	job.cancel = cancel
	stopped := job.status == "cancelled"
	job.mu.Unlock()
	if stopped {
		cancel()
	}
}

func (job *reviewJob) stop() {
	job.mu.Lock()
	cancel := job.cancel
	if job.status == "running" {
		job.status = "cancelled"
		job.message = "Cancelada."
	}
	job.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (job *reviewJob) finish(body map[string]any) {
	job.mu.Lock()
	defer job.mu.Unlock()
	if job.status != "running" {
		return
	}
	job.status = "done"
	job.body = body
	if job.total > 0 {
		job.done = job.total
	}
}

func (job *reviewJob) fail(message string) {
	job.mu.Lock()
	defer job.mu.Unlock()
	if job.status != "running" {
		return
	}
	job.status = "error"
	job.message = message
}

func (job *reviewJob) snapshot() (status, message, step string, done, total int, body map[string]any) {
	job.mu.Lock()
	defer job.mu.Unlock()
	return job.status, job.message, job.step, job.done, job.total, job.body
}

func (a *App) runReviewJob(r *http.Request, job *reviewJob, user *User, ownerID, studentKey string, planDay int, section string, pages map[int][]byte) {
	ctx, cancel := context.WithTimeout(context.Background(), reviewJobTimeout)
	job.bind(cancel)
	defer cancel()
	trace := newReviewTrace("hoja", planDay, section, 0, "", "")
	ctx = withReviewTrace(ctx, trace)
	ctx = withReviewJob(ctx, job)
	defer keepReviewTrace(trace)
	read, images, err := a.gradeSheet(ctx, r, ownerID, studentKey, planDay, section, pages, job)
	if err != nil {
		if errors.Is(err, errReviewCancelled) || ctx.Err() != nil {
			job.fail("La revisión tardó demasiado.")
			return
		}
		if errors.Is(err, errReviewEmpty) {
			job.fail("La hoja no tiene escritura para revisar.")
			return
		}
		job.fail("No se pudo leer la escritura. Intenta de nuevo.")
		a.auditEvent(r, "homework_review", "vision_failed", user.ID)
		return
	}
	if ctx.Err() != nil {
		job.fail("La revisión tardó demasiado.")
		return
	}
	body, err := a.storeHomeworkReview(r, user, ownerID, studentKey, planDay, section, read, pages)
	if err != nil {
		if errors.Is(err, errHomeworkFrozen) {
			job.fail("Este día ya pasó.")
			return
		}
		job.fail("No se pudo guardar la revisión.")
		return
	}
	body["items"] = reviewPublicItems(read, images)
	body["workflow"] = trace.text()
	body["logId"] = trace.ID
	job.finish(body)
}

func reviewTargetPrompts(targets []pdf.ReviewTarget) []string {
	out := make([]string, 0, len(targets))
	for _, target := range targets {
		out = append(out, target.Prompt)
	}
	return out
}

func (a *App) gradeSheet(ctx context.Context, r *http.Request, ownerID, studentKey string, planDay int, section string, pages map[int][]byte, job *reviewJob) (reviewRead, []string, error) {
	targets, ok := pdf.HomeworkReviewTargets(planDay, section)
	if !ok || len(targets) == 0 {
		return reviewRead{}, nil, errReviewEmpty
	}
	if len(targets) > eoschoolActivityRecordMaxItems {
		targets = targets[:eoschoolActivityRecordMaxItems]
	}
	job.setProgress(0, len(targets))
	job.setStep("Leyendo las preguntas")
	ctx = a.attachReviewPack(ctx, ownerID, studentKey, planDay, section)
	prompts := reviewTargetPrompts(targets)
	if all, found := pdf.HomeworkPracticeTargets(planDay, section); found && len(all) > 0 {
		prompts = reviewTargetPrompts(all)
	}
	ctx = withReviewQuestions(ctx, prompts)
	reprint, prior, age := a.reviewContext(ctx, ownerID, studentKey, planDay, section)
	sheet, _ := pdf.ReviewSheetText(planDay, section)
	decoded := decodeReviewPages(pages)
	items := make([]reviewItem, len(targets))
	images := make([]string, len(targets))
	var wg sync.WaitGroup
	sem := make(chan struct{}, reviewParallel)
	var finished atomic.Int32
	for i, target := range targets {
		wg.Add(1)
		go func(i int, target pdf.ReviewTarget) {
			defer wg.Done()
			select {
			case <-ctx.Done():
				return
			case sem <- struct{}{}:
			}
			defer func() { <-sem }()
			if ctx.Err() != nil {
				return
			}
			reviewNote(ctx, "pregunta", fmt.Sprintf("%d/%d hoja %d %s", i+1, len(targets), target.Page, target.Prompt))
			var crop []byte
			if img := decoded[target.Page]; img != nil {
				var cropErr error
				crop, cropErr = cropReviewImage(img, target)
				if cropErr != nil {
					reviewNote(ctx, "recorte", "no se pudo recortar")
				}
			}
			item, image := a.gradeTarget(ctx, target, crop, sheet, age, reprint, prior)
			if strings.TrimSpace(item.Prompt) == "" {
				item.Prompt = target.Prompt
			}
			item.Page = target.Page
			item.Region = target.ID
			items[i] = item
			images[i] = image
			n := int(finished.Add(1))
			job.setProgress(n, len(targets))
			a.mustLogf(r, "homework.review.step", "done", n, "total", len(targets))
		}(i, target)
	}
	wg.Wait()
	if ctx.Err() != nil {
		return reviewRead{}, nil, errReviewCancelled
	}
	return reviewRead{Items: items}, images, nil
}

func (a *App) gradeTarget(ctx context.Context, target pdf.ReviewTarget, crop []byte, sheet string, age int, reprint bool, prior []pdf.ClassRetryAnswer) (reviewItem, string) {
	blank := reviewItem{Prompt: target.Prompt}
	if len(crop) == 0 {
		reviewNote(ctx, "recorte", "vacío")
		if kept, ok := priorKept(prior, target.Prompt); ok {
			reviewNote(ctx, "resultado", "se conserva la letra anterior")
			return kept, ""
		}
		reviewNote(ctx, "resultado", "sin letra")
		return blank, ""
	}
	reviewNote(ctx, "recorte", reviewImageNote(crop))
	if target.Exercise == "division" || target.Kind == "division" {
		item, image := a.gradeDivision(ctx, target, crop, prior)
		a.gradeWritingFromInk(ctx, &item, target.Prompt, crop)
		return item, image
	}
	if target.Expected != "" && (target.Kind == "number" || target.Kind == "name") {
		item, image := a.gradeKnown(ctx, target, crop, reprint, prior)
		a.gradeWritingFromInk(ctx, &item, target.Prompt, crop)
		return item, image
	}
	kind, answer, err := readInk(ctx, target, crop, reprint)
	if err != nil || kind == "VACIO" || (kind == "LETRAS" && answer == "") {
		reviewNote(ctx, "copia", "sin letra")
		if kept, ok := priorKept(prior, target.Prompt); ok {
			reviewNote(ctx, "resultado", "se conserva la letra anterior")
			return kept, ""
		}
		reviewNote(ctx, "resultado", "sin letra")
		a.gradeWritingFromInk(ctx, &blank, target.Prompt, crop)
		return blank, ""
	}
	reviewNote(ctx, "tipo", kind)
	if kind == "DIBUJO" {
		return a.gradeDrawing(ctx, target, crop, sheet, age)
	}
	reviewNote(ctx, "copia", answer)
	item := a.gradeText(ctx, target, sheet, age, answer, crop)
	ensureReviewReasoning(&item)
	mark := "mal"
	if item.Correct {
		mark = "bien"
	}
	reviewNote(ctx, "nota", mark+" "+item.Narration)
	return item, ""
}

func longProduct(prompt string) (int, int, bool) {
	return pdf.ProductPair(prompt)
}

func (a *App) gradeLongProduct(ctx context.Context, target pdf.ReviewTarget, crop []byte, left, right int, prior []pdf.ClassRetryAnswer) (reviewItem, string) {
	blank := reviewItem{Prompt: target.Prompt}
	system := "Copia solo los números escritos a mano. Cuatro líneas. Sin comillas."
	user := fmt.Sprintf("La cuenta es %d × %d. Es una multiplicación larga. No mires solo el resultado.\nHay tres líneas de productos parciales y después la línea del total.\nLa primera es %d por la cifra de las unidades.\nLa segunda es %d por la cifra de las decenas, corrida un lugar.\nLa tercera es %d por la cifra de las centenas, corrida dos lugares.\nLa última es la suma de esas tres líneas.\nCopia las cuatro líneas en ese orden. En cada línea, solo los dígitos escritos a mano.\nSi una línea no tiene números, escribe VACIO.", left, right, left, left, left)
	var raw string
	var err error
	for try := 0; try < 2; try++ {
		raw, err = askReview(ctx, "lineas", system, user, crop, 160)
		if err == nil && strings.TrimSpace(raw) != "" {
			break
		}
	}
	if err != nil || strings.TrimSpace(raw) == "" {
		reviewNote(ctx, "lineas", "sin letra")
		if kept, ok := priorKept(prior, target.Prompt); ok {
			reviewNote(ctx, "resultado", "se conserva la letra anterior")
			return kept, ""
		}
		return blank, ""
	}
	got := productLines(raw)
	for i, line := range got {
		ok := productLineMatches(left, right, i, line)
		mark := "no"
		if ok {
			mark = "sí"
		}
		reviewNote(ctx, "linea", fmt.Sprintf("%d %s %s", i+1, strings.TrimSpace(line), mark))
	}
	answer := strings.Join(got, " | ")
	score, note := judgeProductLines(left, right, got)
	return reviewItem{Prompt: target.Prompt, Answer: answer, Correct: note == "", Narration: note, Score: score}, ""
}

func productLines(raw string) []string {
	out := make([]string, 0, 4)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		out = append(out, line)
		if len(out) == 4 {
			break
		}
	}
	for len(out) < 4 {
		out = append(out, "VACIO")
	}
	return out
}

func judgeProductLines(left, right int, got []string) (int, string) {
	notes := []string{
		"La primera línea no es la de las unidades.",
		"La segunda línea no es la de las decenas.",
		"La tercera línea no es la de las centenas.",
		"El total no es la suma.",
	}
	lines := got
	if len(lines) < 4 {
		lines = append([]string{}, lines...)
		for len(lines) < 4 {
			lines = append(lines, "VACIO")
		}
	}
	note := ""
	for i := 0; i < 4; i++ {
		if !productLineMatches(left, right, i, lines[i]) && note == "" {
			note = notes[i]
		}
	}
	if note == "" {
		return 100, ""
	}
	return 0, note
}

func productLineMatches(left, right, index int, got string) bool {
	ones := right % 10
	tens := (right / 10) % 10
	hundreds := right / 100
	switch index {
	case 0:
		return productLineOK(got, left*ones, 0)
	case 1:
		return productLineOK(got, left*tens*10, 1)
	case 2:
		return productLineOK(got, left*hundreds*100, 2)
	default:
		return productLineOK(got, left*right, 0)
	}
}

func productLineOK(got string, want int, shift int) bool {
	if strings.EqualFold(strings.TrimSpace(got), "VACIO") || strings.TrimSpace(got) == "" {
		return want == 0
	}
	var b strings.Builder
	for _, r := range got {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	digits := strings.TrimLeft(b.String(), "0")
	if digits == "" && strings.ContainsAny(got, "0") {
		digits = "0"
	}
	if want == 0 {
		return digits == "" || digits == "0"
	}
	full := strconv.Itoa(want)
	if digits == full {
		return true
	}
	if shift <= 0 {
		return false
	}
	base := want
	for i := 0; i < shift; i++ {
		if base%10 != 0 {
			return false
		}
		base /= 10
	}
	return digits == strconv.Itoa(base)
}

func storedProductLines(answer string) []string {
	raw := strings.TrimSpace(answer)
	if strings.Contains(raw, "|") {
		parts := strings.Split(raw, "|")
		out := make([]string, 0, 4)
		for _, part := range parts {
			out = append(out, strings.TrimSpace(part))
			if len(out) == 4 {
				break
			}
		}
		for len(out) < 4 {
			out = append(out, "VACIO")
		}
		return out
	}
	return productLines(raw)
}

func rescoreLongProducts(row *EoschoolCurriculumProgressDoc) bool {
	if row == nil || len(row.HomeworkAttempts) == 0 {
		return false
	}
	changed := false
	for key, list := range row.HomeworkAttempts {
		keyChanged := false
		for i := range list {
			if rescoreAttemptLongProducts(&list[i]) {
				keyChanged = true
			}
		}
		if !keyChanged {
			continue
		}
		changed = true
		row.HomeworkAttempts[key] = list
		latest, ok := latestGradedAttempt(list)
		if !ok {
			continue
		}
		if row.ActivityScores == nil {
			row.ActivityScores = map[string]int{}
		}
		row.ActivityScores[key] = latest.Score
		if row.ActivityRecords == nil {
			continue
		}
		rec, ok := row.ActivityRecords[key]
		if !ok {
			continue
		}
		rec.Items = append([]EoschoolActivityItem(nil), latest.Items...)
		row.ActivityRecords[key] = rec
	}
	return changed
}

func rescoreAttemptLongProducts(attempt *EoschoolHomeworkAttempt) bool {
	if attempt == nil || len(attempt.Items) == 0 {
		return false
	}
	changed := false
	for i := range attempt.Items {
		item := &attempt.Items[i]
		left, right, ok := pdf.ProductPair(item.Prompt)
		if !ok || strings.TrimSpace(item.Answer) == "" {
			continue
		}
		score, note := judgeProductLines(left, right, storedProductLines(item.Answer))
		if score <= item.Score {
			continue
		}
		correct := note == ""
		item.Score = score
		item.Note = note
		item.Correct = &correct
		changed = true
	}
	if !changed {
		return false
	}
	sum := 0
	for _, item := range attempt.Items {
		score := item.Score
		if score == 0 && item.Correct != nil && *item.Correct {
			score = 100
		}
		if score < 0 {
			score = 0
		}
		if score > 100 {
			score = 100
		}
		sum += score
	}
	attempt.Score = int(math.Round(float64(sum) / float64(len(attempt.Items))))
	return true
}

func rescoreDivisionAnswers(row *EoschoolCurriculumProgressDoc) bool {
	if row == nil || len(row.HomeworkAttempts) == 0 {
		return false
	}
	changed := false
	for key, list := range row.HomeworkAttempts {
		day, section, ok := sectionKeyParts(key)
		if !ok || section != "mat" {
			continue
		}
		byID := divisionRegions(day, section)
		if len(byID) == 0 {
			continue
		}
		keyChanged := false
		for i := range list {
			if rescoreAttemptDivisions(&list[i], byID) {
				keyChanged = true
			}
		}
		if !keyChanged {
			continue
		}
		changed = true
		row.HomeworkAttempts[key] = list
		latest, ok := latestGradedAttempt(list)
		if !ok {
			continue
		}
		if row.ActivityScores == nil {
			row.ActivityScores = map[string]int{}
		}
		row.ActivityScores[key] = latest.Score
		if row.ActivityRecords == nil {
			continue
		}
		rec, ok := row.ActivityRecords[key]
		if !ok {
			continue
		}
		rec.Items = append([]EoschoolActivityItem(nil), latest.Items...)
		row.ActivityRecords[key] = rec
	}
	return changed
}

func sectionKeyParts(key string) (int, string, bool) {
	day, section, ok := strings.Cut(key, ":")
	if !ok || !strings.HasPrefix(day, "d") || section == "" {
		return 0, "", false
	}
	n, err := strconv.Atoi(strings.TrimPrefix(day, "d"))
	if err != nil || n < 1 {
		return 0, "", false
	}
	return n, section, true
}

func divisionRegions(planDay int, section string) map[string]pdf.HomeworkRegion {
	pages, ok := pdf.HomeworkSectionPages(planDay, section)
	if !ok {
		return nil
	}
	out := map[string]pdf.HomeworkRegion{}
	for _, page := range pages {
		for _, region := range page.Regions {
			if region.Exercise == "division" && region.B != 0 {
				out[region.ID] = region
			}
		}
	}
	return out
}

func rescoreAttemptDivisions(attempt *EoschoolHomeworkAttempt, byID map[string]pdf.HomeworkRegion) bool {
	if attempt == nil || len(attempt.Items) == 0 {
		return false
	}
	changed := false
	for i := range attempt.Items {
		item := &attempt.Items[i]
		region, ok := byID[item.Region]
		if !ok || strings.TrimSpace(item.Answer) == "" {
			continue
		}
		score, note := judgeDivision(region.A, region.B, item.Answer)
		if score <= item.Score {
			continue
		}
		correct := note == ""
		item.Score = score
		item.Note = note
		item.Prompt = strconv.Itoa(region.A) + " ÷ " + strconv.Itoa(region.B)
		item.Correct = &correct
		changed = true
	}
	if !changed {
		return false
	}
	sum := 0
	for _, item := range attempt.Items {
		score := item.Score
		if score == 0 && item.Correct != nil && *item.Correct {
			score = 100
		}
		if score < 0 {
			score = 0
		}
		if score > 100 {
			score = 100
		}
		sum += score
	}
	attempt.Score = int(math.Round(float64(sum) / float64(len(attempt.Items))))
	return true
}

func attemptGradeStamp(list []EoschoolHomeworkAttempt) string {
	var b strings.Builder
	for _, attempt := range list {
		fmt.Fprintf(&b, "%d:%d:%d;", attempt.N, attempt.Score, len(attempt.Items))
		for _, item := range attempt.Items {
			fmt.Fprintf(&b, "%d,", item.Score)
		}
	}
	return b.String()
}

func (a *App) settleLongProducts(ctx context.Context, ownerID, studentKey string, doc EoschoolCurriculumProgressDoc) EoschoolCurriculumProgressDoc {
	if a == nil || a.eoschoolCurriculum == nil {
		return doc
	}
	before := map[string]string{}
	for key, list := range doc.HomeworkAttempts {
		before[key] = attemptGradeStamp(list)
	}
	products := rescoreLongProducts(&doc)
	divisions := rescoreDivisionAnswers(&doc)
	if !products && !divisions {
		return doc
	}
	for key, list := range doc.HomeworkAttempts {
		if before[key] == attemptGradeStamp(list) {
			continue
		}
		latest, graded := latestGradedAttempt(list)
		record, hasRecord := doc.ActivityRecords[key]
		for i := range list {
			attempt := list[i]
			attempt.Inks = nil
			last := i == len(list)-1
			writeRecord := last && graded && hasRecord
			if err := a.eoschoolCurriculum.MergeGradedAttempt(ctx, ownerID, studentKey, key, attempt, record, latest.Score, last && graded, writeRecord, false); err != nil {
				return doc
			}
		}
	}
	return doc
}

func (a *App) gradeDivision(ctx context.Context, target pdf.ReviewTarget, crop []byte, prior []pdf.ClassRetryAnswer) (reviewItem, string) {
	blank := reviewItem{Prompt: target.Prompt}
	dividend, divisor := target.A, target.B
	if divisor == 0 {
		dividend, divisor = divisionPair(target.Prompt)
	}
	if divisor == 0 {
		reviewNote(ctx, "division", "sin divisor")
		return blank, ""
	}
	system := "Copia solo lo escrito a mano. Tres líneas. Sin comillas."
	user := fmt.Sprintf("La cuenta es %d ÷ %d. Es una división. No es una multiplicación.\nEl cociente es el número escrito a la derecha de la raya vertical.\nEl residuo es el último número de la resta, el que queda abajo del todo.\nSi escribió Exacta, la tercera línea es exacta. Si no la escribió, escribe no.\nResponde exactamente tres líneas:\nel cociente\nel residuo\nexacta o no\nSi no hay números, escribe VACIO.", dividend, divisor)
	var raw string
	var err error
	for try := 0; try < 2; try++ {
		raw, err = askReview(ctx, "division", system, user, crop, 120)
		if err == nil && strings.TrimSpace(raw) != "" {
			break
		}
	}
	if err != nil || strings.TrimSpace(raw) == "" {
		reviewNote(ctx, "division", "sin letra")
		if kept, ok := priorKept(prior, target.Prompt); ok {
			reviewNote(ctx, "resultado", "se conserva la letra anterior")
			return kept, ""
		}
		return blank, ""
	}
	score, note := judgeDivision(dividend, divisor, raw)
	reviewNote(ctx, "division", fmt.Sprintf("%d %s", score, note))
	return reviewItem{Prompt: target.Prompt, Answer: strings.TrimSpace(raw), Correct: note == "", Narration: note, Score: score}, ""
}

func divisionPair(prompt string) (int, int) {
	s := strings.TrimSpace(prompt)
	parts := strings.Split(s, "÷")
	if len(parts) != 2 {
		return 0, 0
	}
	a, errA := strconv.Atoi(strings.TrimSpace(parts[0]))
	b, errB := strconv.Atoi(strings.TrimSpace(parts[1]))
	if errA != nil || errB != nil || b == 0 {
		return 0, 0
	}
	return a, b
}

func judgeDivision(dividend, divisor int, raw string) (int, string) {
	if divisor == 0 {
		return 0, "La división no tiene divisor."
	}
	wantQ := dividend / divisor
	wantR := dividend % divisor
	text := strings.ToLower(raw)
	exact := strings.Contains(text, "exacta")
	hasQ := false
	hasR := false
	for _, n := range numberTokens(raw) {
		if n == wantQ {
			hasQ = true
		}
		if n == wantR {
			hasR = true
		}
	}
	if hasQ && (wantR != 0 && hasR || wantR == 0 && (hasR || exact)) {
		return 100, ""
	}
	if !hasQ {
		return 0, "El cociente no es el de la división."
	}
	return 0, "El residuo no es el de la división."
}

func numberTokens(raw string) []int {
	var out []int
	var b strings.Builder
	flush := func() {
		if b.Len() == 0 {
			return
		}
		digits := strings.TrimLeft(b.String(), "0")
		if digits == "" {
			digits = "0"
		}
		n, err := strconv.Atoi(digits)
		b.Reset()
		if err != nil {
			return
		}
		out = append(out, n)
	}
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return out
}

func (a *App) gradeKnown(ctx context.Context, target pdf.ReviewTarget, crop []byte, reprint bool, prior []pdf.ClassRetryAnswer) (reviewItem, string) {
	if left, right, ok := longProduct(target.Prompt); ok {
		return a.gradeLongProduct(ctx, target, crop, left, right, prior)
	}
	blank := reviewItem{Prompt: target.Prompt}
	reviewNote(ctx, "cuenta", target.Kind)
	system, user := copyPrompt(target, reprint)
	answer, err := askLine(ctx, "copia", system, user, crop)
	if err != nil || answer == "" {
		reviewNote(ctx, "copia", "sin letra")
		if kept, ok := priorKept(prior, target.Prompt); ok {
			reviewNote(ctx, "resultado", "se conserva la letra anterior")
			return kept, ""
		}
		reviewNote(ctx, "resultado", "sin letra")
		return blank, ""
	}
	reviewNote(ctx, "copia", answer)
	ok := reviewMatches(target.Kind, answer, target.Expected)
	note := ""
	if !ok {
		note = target.Miss
	}
	mark := "no coincide"
	if ok {
		mark = "coincide"
	}
	reviewNote(ctx, "comparar", mark)
	score := 0
	if ok {
		score = 100
	}
	return reviewItem{Prompt: target.Prompt, Answer: answer, Correct: ok, Narration: note, Score: score}, ""
}

func ensureReviewReasoning(item *reviewItem) {
	if item == nil {
		return
	}
	if strings.TrimSpace(item.Reasoning) != "" {
		return
	}
	score := item.Score
	if score == 0 && item.Correct {
		score = 100
	}
	if score == 100 {
		item.Reasoning = "Lo escrito cumple lo que la pregunta pidió de forma explícita."
		return
	}
	note := strings.TrimSpace(item.Narration)
	if note != "" {
		item.Reasoning = fmt.Sprintf("El puntaje de contenido quedó en %d porque %s", score, note)
		return
	}
	item.Reasoning = fmt.Sprintf("El puntaje de contenido quedó en %d según lo que la pregunta pidió y lo que se vio en la tinta.", score)
}

func (a *App) gradeText(ctx context.Context, target pdf.ReviewTarget, sheet string, age int, answer string, crop []byte) reviewItem {
	item := reviewItem{Prompt: target.Prompt, Answer: answer}
	a.gradeWritingFromInk(ctx, &item, target.Prompt, crop)
	pack := reviewPackFrom(ctx)
	if pack.section != "bib" {
		if meta, ok := pdf.ReviewAnswerMetaFor(pack.planDay, pack.section, target.Prompt); ok && meta.Kind == "number" {
			got := reviewNumber(answer)
			want := reviewNumber(meta.Expected)
			if got != "" && want != "" {
				item.Correct = got == want
				if item.Correct {
					item.Score = 100
				} else {
					item.Narration = "El número no es el que pide la pregunta."
				}
				reviewNote(ctx, "nota", fmt.Sprintf("%d %s", item.Score, item.Narration))
				return item
			}
		}
	}
	user := a.reviewJudgeUser(ctx, age, sheet, target.Prompt, "", false)
	for try := 0; try < 2; try++ {
		raw, err := askReview(ctx, "nota", reviewJudgeSystem, user, crop, 1400)
		if err != nil {
			continue
		}
		score, note, _, cuento, reasoning, parsed := parseJudge(raw)
		if !parsed {
			continue
		}
		item.Score = score
		item.Correct = item.Score == 100
		item.Narration = note
		if item.Score == 100 {
			item.Narration = ""
		}
		item.Cuento = cuento
		item.Reasoning = reasoning
		if item.Reasoning == "" {
			reviewNote(ctx, "razonamiento", "vacío")
			continue
		}
		reviewNote(ctx, "nota", fmt.Sprintf("%d %s", item.Score, item.Narration))
		reviewNote(ctx, "razonamiento", reviewClip(item.Reasoning, 400))
		return item
	}
	reviewNote(ctx, "nota", "no se pudo leer el JSON")
	ensureReviewReasoning(&item)
	return item
}

func (a *App) gradeWritingFromInk(ctx context.Context, item *reviewItem, question string, crop []byte) {
	if item == nil || len(crop) == 0 {
		return
	}
	user := a.reviewWritingUser(question)
	for try := 0; try < 2; try++ {
		raw, err := askReview(ctx, "ortografia", reviewWritingSystem, user, crop, 480)
		if err != nil {
			continue
		}
		writing := parseJudgeWriting(raw)
		score, ok := parseWritingScore(raw)
		if !ok && writing == nil && !strings.Contains(raw, "writing") {
			continue
		}
		if writing == nil {
			writing = []string{}
		}
		if !ok {
			score = 100
		}
		score = settleWritingScore(score, writing)
		reviewNote(ctx, "ortografia", fmt.Sprintf("%d %s", score, strings.Join(writing, "; ")))
		writing, score = a.recheckWritingFromInk(ctx, question, crop, writing, score)
		item.Writing = writing
		item.WritingScore = writingScorePtr(score)
		return
	}
	item.Writing = []string{"No se pudo revisar la ortografía de esta letra."}
	item.WritingScore = writingScorePtr(0)
	reviewNote(ctx, "ortografia", "no se pudo leer el JSON")
}

func (a *App) recheckWritingFromInk(ctx context.Context, question string, crop []byte, writing []string, score int) ([]string, int) {
	if writingErrorCount(writing) == 0 {
		return writing, score
	}
	user := a.reviewWritingRecheckUser(question, writing)
	for try := 0; try < 2; try++ {
		raw, err := askReview(ctx, "ortografia-recheck", reviewWritingRecheckSystem, user, crop, 480)
		if err != nil {
			continue
		}
		kept, parsed := parseWritingKeep(raw, writing)
		if !parsed {
			continue
		}
		if kept == nil {
			kept = []string{}
		}
		keptScore := settleWritingScore(100, kept)
		reviewNote(ctx, "ortografia-recheck", fmt.Sprintf("%d %s", keptScore, strings.Join(kept, "; ")))
		return kept, keptScore
	}
	reviewNote(ctx, "ortografia-recheck", "no se pudo leer el JSON")
	return writing, score
}

func (a *App) gradeDrawing(ctx context.Context, target pdf.ReviewTarget, crop []byte, sheet string, age int) (reviewItem, string) {
	item := reviewItem{Prompt: target.Prompt}
	image := base64.StdEncoding.EncodeToString(crop)
	user := a.reviewJudgeUser(ctx, age, sheet, target.Prompt, "", true)
	for try := 0; try < 2; try++ {
		raw, err := askReview(ctx, "dibujo", reviewDrawSystem, user, crop, 1400)
		if err != nil {
			continue
		}
		score, note, visto, cuento, reasoning, parsed := parseJudge(raw)
		if !parsed {
			continue
		}
		item.Answer = visto
		item.Score = score
		item.Correct = score == 100
		item.Narration = note
		item.Cuento = cuento
		item.Reasoning = reasoning
		if item.Reasoning == "" {
			reviewNote(ctx, "razonamiento", "vacío")
			continue
		}
		reviewNote(ctx, "dibujo", fmt.Sprintf("%d %s", score, visto))
		reviewNote(ctx, "razonamiento", reviewClip(item.Reasoning, 400))
		return item, image
	}
	reviewNote(ctx, "dibujo", "no se pudo leer el JSON")
	ensureReviewReasoning(&item)
	return item, image
}

func copyPrompt(target pdf.ReviewTarget, reprint bool) (system, user string) {
	system = "Copia solo lo escrito a mano. Una línea. No corrijas. Sin comillas."
	switch target.Kind {
	case "number":
		user = "La cuenta impresa es: " + target.Prompt + ". Copia solo el número que escribió el niño, con las mismas cifras. No corrijas. Si no hay número, responde VACIO."
	case "name":
		user = "Copia solo la palabra escrita en la raya, letra por letra. No corrijas. No describas el dibujo. Si no hay palabra, responde VACIO."
	default:
		user = "La pregunta impresa es: " + target.Prompt + ". Copia solo la letra del niño, letra por letra. No corrijas. Si no hay letra, responde VACIO."
		if reprint {
			user += " Si la raya ya trae la letra de la hoja, eso no es letra nueva. Copia solo la letra nueva. Si no hay letra nueva, responde VACIO."
		}
	}
	return system, user
}

func askLine(ctx context.Context, action, system, user string, img []byte) (string, error) {
	var last error
	for try := 0; try < 2; try++ {
		raw, err := askReview(ctx, action, system, user, img, 80)
		if err != nil {
			last = err
			continue
		}
		line := firstReviewLine(raw)
		if strings.EqualFold(line, "VACIO") {
			return "", nil
		}
		if line != "" {
			return line, nil
		}
		last = fmt.Errorf("empty")
	}
	if last == nil {
		last = fmt.Errorf("empty")
	}
	return "", last
}

func readInk(ctx context.Context, target pdf.ReviewTarget, crop []byte, reprint bool) (string, string, error) {
	system := "Mira solo la tinta del niño. Copia letra por letra. No corrijas. Sin comillas."
	user := "La pregunta impresa es: " + target.Prompt + ". No la copies.\nSi hay un dibujo y no una palabra ni un número, la primera línea es DIBUJO y la segunda son tres o cuatro palabras de lo que sí se ve.\nSi hay letras o números, la primera línea es LETRAS y después va todo lo que escribió el niño, completo, sin cortar.\nCopia cada letra como está en la tinta. Conserva las tildes que haya y las que falten. No corrijas, no completes y no cambies una palabra por otra. Si escribió qontar con q, copia qontar.\nSi no hay tinta del niño, responde una sola línea: VACIO."
	if reprint {
		user += " Si la raya ya trae la letra de la hoja, eso no es letra nueva. Copia solo la letra nueva. Si no hay letra nueva, responde VACIO."
	}
	var last error
	for try := 0; try < 2; try++ {
		if ctx.Err() != nil {
			return "", "", ctx.Err()
		}
		raw, err := askReview(ctx, "copia", system, user, crop, 400)
		if err != nil {
			last = err
			continue
		}
		kind, text, ok := parseInkRead(raw)
		if !ok {
			last = fmt.Errorf("empty")
			continue
		}
		return kind, text, nil
	}
	if last == nil {
		last = fmt.Errorf("empty")
	}
	return "", "", last
}

func parseInkRead(raw string) (kind, text string, ok bool) {
	lines := make([]string, 0, 4)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.Trim(strings.TrimSpace(line), "\"'` ")
		if line == "" || strings.HasPrefix(line, "```") {
			continue
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return "", "", false
	}
	head := strings.ToUpper(strings.Trim(lines[0], ".: "))
	rest := ""
	if len(lines) > 1 {
		rest = strings.Join(lines[1:], " ")
	} else {
		trim := strings.TrimSpace(lines[0])
		upper := strings.ToUpper(trim)
		for _, tag := range []string{"VACIO", "VACÍO", "DIBUJO", "LETRAS"} {
			prefix := tag + ":"
			if !strings.HasPrefix(upper, prefix) {
				continue
			}
			head = tag
			rest = strings.TrimSpace(trim[len(prefix):])
			break
		}
	}
	switch head {
	case "VACIO", "VACÍO":
		return "VACIO", "", true
	case "DIBUJO":
		return "DIBUJO", firstReviewLine(rest), true
	case "LETRAS":
		text = fullReviewText(rest)
		if text == "" || strings.EqualFold(text, "VACIO") || strings.EqualFold(text, "VACÍO") {
			return "VACIO", "", true
		}
		return "LETRAS", text, true
	default:
		text = fullReviewText(strings.Join(lines, " "))
		if text == "" || strings.EqualFold(text, "VACIO") || strings.EqualFold(text, "VACÍO") {
			return "VACIO", "", true
		}
		return "LETRAS", text, true
	}
}

type reviewDetailKey struct{}

func withReviewDetail(ctx context.Context, detail string) context.Context {
	return context.WithValue(ctx, reviewDetailKey{}, detail)
}

func reviewDetail(ctx context.Context) string {
	detail, _ := ctx.Value(reviewDetailKey{}).(string)
	if detail == "low" || detail == "auto" {
		return detail
	}
	return "high"
}

func askReview(ctx context.Context, action, system, prompt string, img []byte, tokens int) (string, error) {
	return askReviewAt(ctx, action, system, prompt, img, tokens, reviewDetail(ctx))
}

func askReviewImages(ctx context.Context, action, system, prompt string, images [][]byte, tokens int) (string, error) {
	return askReviewImagesAt(ctx, action, system, prompt, images, tokens, reviewDetail(ctx))
}

func askReviewAt(ctx context.Context, action, system, prompt string, img []byte, tokens int, detail string) (string, error) {
	var images [][]byte
	if len(img) > 0 {
		images = [][]byte{img}
	}
	return askReviewImagesAt(ctx, action, system, prompt, images, tokens, detail)
}

func askReviewImagesAt(ctx context.Context, action, system, prompt string, images [][]byte, tokens int, detail string) (string, error) {
	start := time.Now()
	key := strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY"))
	if key == "" || prompt == "" {
		reviewNote(ctx, action, "sin clave")
		return "", fmt.Errorf("vision")
	}
	reviewNote(ctx, action, "pide "+reviewClip(prompt, reviewLogRunes))
	ctx, cancel := context.WithTimeout(ctx, reviewStepTimeout)
	defer cancel()
	var content any = prompt
	parts := make([]map[string]any, 0, 1+len(images))
	parts = append(parts, map[string]any{"type": "text", "text": prompt})
	for _, img := range images {
		if len(img) == 0 {
			continue
		}
		if detail != "low" && detail != "auto" {
			detail = "high"
		}
		mime := "image/png"
		if bytes.HasPrefix(img, []byte{0xff, 0xd8, 0xff}) {
			mime = "image/jpeg"
		}
		parts = append(parts, map[string]any{
			"type": "image_url",
			"image_url": map[string]any{
				"url":    "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(img),
				"detail": detail,
			},
		})
	}
	if len(parts) > 1 {
		content = parts
	}
	if tokens < 8 {
		tokens = 8
	}
	model := deepSeekModel()
	payload := map[string]any{
		"model": model,
		"messages": []map[string]any{
			{"role": "system", "content": system},
			{"role": "user", "content": content},
		},
		"max_tokens":       tokens,
		"temperature":      0,
		"thinking":         map[string]string{"type": "disabled"},
		"reasoning_effort": "none",
	}
	body, err := json.Marshal(payload)
	if err != nil {
		reviewNote(ctx, action, "no se armó el pedido")
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, deepSeekBase()+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		reviewNote(ctx, action, "no se armó el pedido")
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := reviewHTTP.Do(req)
	ms := time.Since(start).Milliseconds()
	if err != nil {
		reviewNote(ctx, action, fmt.Sprintf("%dms error de red", ms))
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		reviewNote(ctx, action, fmt.Sprintf("%dms HTTP %d %s", ms, resp.StatusCode, reviewClip(reviewRedact(string(raw)), 180)))
		if resp.StatusCode == http.StatusTooManyRequests {
			timer := time.NewTimer(400 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
			case <-timer.C:
			}
		}
		return "", fmt.Errorf("vision status")
	}
	var parsed struct {
		Model   string `json:"model"`
		Choices []struct {
			Finish  string `json:"finish_reason"`
			Message struct {
				Content   string `json:"content"`
				Reasoning string `json:"reasoning_content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err = json.Unmarshal(raw, &parsed); err != nil || len(parsed.Choices) == 0 {
		reviewNote(ctx, action, fmt.Sprintf("%dms modelo %s HTTP %d respuesta vacía", ms, model, resp.StatusCode))
		return "", fmt.Errorf("vision empty")
	}
	choice := parsed.Choices[0]
	served := strings.TrimSpace(parsed.Model)
	if served == "" {
		served = model
	}
	text := strings.TrimSpace(choice.Message.Content)
	if text == "" {
		extra := "contenido vacío"
		if strings.TrimSpace(choice.Message.Reasoning) != "" {
			extra = "contenido vacío, el razonamiento se comió la respuesta"
		}
		reviewNote(ctx, action, fmt.Sprintf("%dms modelo %s fin %s %s", ms, served, choice.Finish, extra))
		return "", fmt.Errorf("vision empty")
	}
	reviewNote(ctx, action, fmt.Sprintf("%dms modelo %s fin %s «%s»", ms, served, choice.Finish, reviewClip(text, reviewLogRunes)))
	return text, nil
}

func decodeReviewPages(pages map[int][]byte) map[int]image.Image {
	out := make(map[int]image.Image, len(pages))
	for n, data := range pages {
		if len(data) == 0 {
			continue
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil || img == nil {
			continue
		}
		out[n] = img
	}
	return out
}

func cropReviewImage(img image.Image, target pdf.ReviewTarget) ([]byte, error) {
	if img == nil {
		return nil, fmt.Errorf("crop")
	}
	b := img.Bounds()
	if b.Dx() < 2 || b.Dy() < 2 {
		return nil, fmt.Errorf("crop")
	}
	sx := float64(b.Dx()) / pdf.HomeworkPageWidthMm
	sy := float64(b.Dy()) / pdf.HomeworkPageHeightMm
	x0 := int(math.Floor((target.X - reviewCropPadMm) * sx))
	y0 := int(math.Floor((target.Y - reviewCropPadMm) * sy))
	x1 := int(math.Ceil((target.X + target.W + reviewCropPadMm) * sx))
	y1 := int(math.Ceil((target.Y + target.H + reviewCropPadMm) * sy))
	if x0 < b.Min.X {
		x0 = b.Min.X
	}
	if y0 < b.Min.Y {
		y0 = b.Min.Y
	}
	if x1 > b.Max.X {
		x1 = b.Max.X
	}
	if y1 > b.Max.Y {
		y1 = b.Max.Y
	}
	if x1-x0 < 8 || y1-y0 < 8 {
		return nil, fmt.Errorf("crop")
	}
	dst := image.NewRGBA(image.Rect(0, 0, x1-x0, y1-y0))
	draw.Draw(dst, dst.Bounds(), img, image.Point{X: x0, Y: y0}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (a *App) reviewContext(ctx context.Context, ownerID, studentKey string, planDay int, section string) (bool, []pdf.ClassRetryAnswer, int) {
	age := eoschoolCurriculumDefaultAge
	if a.eoschoolCurriculum == nil {
		return false, nil, age
	}
	doc, found, err := a.eoschoolCurriculum.GetWithoutInks(ctx, ownerID, studentKey)
	if err != nil || !found {
		return false, nil, age
	}
	if doc.Age >= 3 && doc.Age <= 18 {
		age = doc.Age
	}
	key := eoschoolCurriculumSectionKey(fmt.Sprintf("d%d", planDay), section)
	reprint := openAttemptNumber(&doc, key) >= 2
	if !reprint {
		return false, nil, age
	}
	latest, ok := latestGradedAttempt(doc.HomeworkAttempts[key])
	if !ok {
		return true, nil, age
	}
	return true, fillsFromAttempt(doc.HomeworkAttempts[key], latest.N), age
}

func priorKept(prior []pdf.ClassRetryAnswer, prompt string) (reviewItem, bool) {
	want := foldReview(prompt)
	if want == "" {
		return reviewItem{}, false
	}
	for _, fill := range prior {
		if fill.Correct && foldReview(fill.Prompt) == want && strings.TrimSpace(fill.Answer) != "" {
			return reviewItem{Prompt: prompt, Answer: fill.Answer, Correct: true}, true
		}
	}
	return reviewItem{}, false
}

func reviewMatches(kind, got, expected string) bool {
	if kind == "number" {
		g := reviewNumber(got)
		e := reviewNumber(expected)
		return g != "" && g == e
	}
	g := foldReview(got)
	e := foldReview(expected)
	return e != "" && g == e
}

func reviewNumber(s string) string {
	if n := lastNumber(s); n != "" {
		return n
	}
	folded := foldReview(s)
	words := []struct {
		word string
		n    string
	}{
		{"doce", "12"}, {"once", "11"}, {"diez", "10"}, {"nueve", "9"}, {"ocho", "8"},
		{"siete", "7"}, {"seis", "6"}, {"cinco", "5"}, {"cuatro", "4"}, {"tres", "3"},
		{"dos", "2"}, {"uno", "1"}, {"una", "1"}, {"cero", "0"},
		{"trece", "13"}, {"catorce", "14"}, {"quince", "15"}, {"dieciseis", "16"},
		{"diecisiete", "17"}, {"dieciocho", "18"}, {"diecinueve", "19"}, {"veinte", "20"},
	}
	for _, row := range words {
		if strings.Contains(folded, row.word) {
			return row.n
		}
	}
	return ""
}

func lastNumber(s string) string {
	last := ""
	cur := ""
	flush := func() {
		if cur == "" {
			return
		}
		n := strings.TrimLeft(cur, "0")
		if n == "" {
			n = "0"
		}
		last = n
		cur = ""
	}
	for _, r := range s {
		if r >= '0' && r <= '9' {
			cur += string(r)
			continue
		}
		flush()
	}
	flush()
	return last
}

func foldReview(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer(
		"á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n",
	).Replace(s)
	return strings.Join(strings.Fields(s), "")
}

func reviewClassSnippet(src, question string) string {
	body := src
	if cut := strings.Index(src, "@@HOJA"); cut >= 0 {
		body = src[:cut]
	}
	var paras []string
	var cur []string
	flush := func() {
		if len(cur) == 0 {
			return
		}
		paras = append(paras, strings.Join(cur, " "))
		cur = nil
	}
	for _, line := range strings.Split(body, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" {
			flush()
			continue
		}
		if strings.HasPrefix(trim, "@@") {
			continue
		}
		trim = strings.TrimPrefix(trim, "## ")
		cur = append(cur, trim)
	}
	flush()
	words := reviewWords(question)
	best, bestScore := "", 0
	second, secondScore := "", 0
	for _, para := range paras {
		score := 0
		folded := foldReview(para)
		for _, word := range words {
			if strings.Contains(folded, foldReview(word)) {
				score++
			}
		}
		if score > bestScore {
			second, secondScore = best, bestScore
			best, bestScore = para, score
		} else if score > secondScore {
			second, secondScore = para, score
		}
	}
	out := best
	if secondScore > 0 && second != "" {
		out = strings.TrimSpace(best + " " + second)
	}
	if out == "" && len(paras) > 0 {
		out = paras[0]
		if len(paras) > 1 {
			out += " " + paras[1]
		}
	}
	runes := []rune(out)
	if len(runes) > 500 {
		out = string(runes[:500])
	}
	return strings.TrimSpace(out)
}

func reviewWords(s string) []string {
	out := make([]string, 0)
	for _, word := range strings.Fields(strings.ToLower(s)) {
		word = strings.Trim(word, ".,;:¿?¡!\"")
		if len([]rune(word)) >= 4 {
			out = append(out, word)
		}
	}
	return out
}

func firstReviewLine(raw string) string {
	line := strings.TrimSpace(raw)
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	line = strings.Trim(line, "\"'` ")
	line = strings.TrimPrefix(line, "Escribió:")
	line = strings.TrimSpace(line)
	runes := []rune(line)
	if len(runes) > 180 {
		line = string(runes[:180])
	}
	return strings.TrimSpace(line)
}

func fullReviewText(raw string) string {
	line := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	line = strings.Trim(line, "\"'` ")
	line = strings.TrimPrefix(line, "Escribió:")
	line = strings.TrimSpace(line)
	runes := []rune(line)
	if len(runes) > 2000 {
		line = string(runes[:2000])
	}
	return strings.TrimSpace(line)
}

func reviewPublicItems(read reviewRead, images []string) []map[string]any {
	fills := reviewFills(read)
	out := make([]map[string]any, 0, len(fills))
	for i, fill := range fills {
		item := reviewItem{}
		if i < len(read.Items) {
			item = read.Items[i]
		}
		score := item.Score
		if score == 0 && fill.Correct {
			score = 100
		}
		ensureReviewReasoning(&item)
		row := map[string]any{
			"prompt":    fill.Prompt,
			"answer":    fill.Answer,
			"correct":   fill.Correct,
			"narration": fill.Narration,
			"cuento":    reviewCuento(item, fill.Prompt, fill.Answer, fill.Narration, score),
			"reasoning": item.Reasoning,
			"score":     score,
			"page":      item.Page,
			"region":    item.Region,
		}
		if i < len(images) && images[i] != "" {
			row["image"] = images[i]
		}
		out = append(out, row)
	}
	return out
}

var errReviewEmpty = errors.New("empty review")
var errReviewCancelled = errors.New("review cancelled")

func deepSeekModel() string {
	model := strings.TrimSpace(os.Getenv("DEEPSEEK_VISION_MODEL"))
	if model == "" {
		return "deepseek-flash"
	}
	return model
}

func deepSeekBalance(ctx context.Context) (map[string]any, error) {
	balanceMu.Lock()
	if !balanceSnap.at.IsZero() && time.Since(balanceSnap.at) < 45*time.Second {
		body, err := balanceSnap.body, balanceSnap.err
		balanceMu.Unlock()
		return body, err
	}
	balanceMu.Unlock()
	body, err := fetchDeepSeekBalance(ctx)
	balanceMu.Lock()
	balanceSnap = deepSeekBalanceSnap{at: time.Now(), body: body, err: err}
	balanceMu.Unlock()
	return body, err
}

func fetchDeepSeekBalance(ctx context.Context) (map[string]any, error) {
	key := strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY"))
	if key == "" {
		return nil, fmt.Errorf("vision")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, deepSeekBase()+"/user/balance", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("balance status")
	}
	var parsed struct {
		IsAvailable  bool `json:"is_available"`
		BalanceInfos []struct {
			Currency     string `json:"currency"`
			TotalBalance string `json:"total_balance"`
		} `json:"balance_infos"`
	}
	if err = json.Unmarshal(raw, &parsed); err != nil || len(parsed.BalanceInfos) == 0 {
		return nil, fmt.Errorf("balance empty")
	}
	pick := parsed.BalanceInfos[0]
	for _, item := range parsed.BalanceInfos {
		if strings.EqualFold(item.Currency, "USD") {
			pick = item
			break
		}
	}
	return map[string]any{
		"available": parsed.IsAvailable,
		"currency":  pick.Currency,
		"total":     pick.TotalBalance,
	}, nil
}

func deepSeekBase() string {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("DEEPSEEK_API_BASE")), "/")
	if base == "" {
		return "https://api.deepseek.com"
	}
	return base
}

func sheetIndexFromName(name string) int {
	base := strings.ToLower(strings.TrimSpace(name))
	base = strings.TrimSuffix(base, ".png")
	base = strings.TrimSuffix(base, ".jpg")
	base = strings.TrimSuffix(base, ".jpeg")
	base = strings.TrimSuffix(base, ".webp")
	if i := strings.LastIndex(base, "hoja-"); i >= 0 {
		base = base[i+len("hoja-"):]
	}
	n := 0
	for _, r := range base {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}
