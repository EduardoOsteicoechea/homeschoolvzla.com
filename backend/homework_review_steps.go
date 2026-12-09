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
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "image/jpeg"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
)

const (
	reviewStepTimeout = 40 * time.Second
	reviewJobTimeout  = 20 * time.Minute
	reviewJobKeep     = 30 * time.Minute
	reviewCropPadMm   = 0.8
)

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
		return
	}
	body, err := a.storeHomeworkReview(r, user, ownerID, studentKey, planDay, section, read, pages)
	if err != nil {
		if errors.Is(err, errHomeworkFrozen) {
			job.fail("El intento ya está corregido.")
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

func (a *App) gradeSheet(ctx context.Context, r *http.Request, ownerID, studentKey string, planDay int, section string, pages map[int][]byte, job *reviewJob) (reviewRead, []string, error) {
	targets, ok := pdf.HomeworkReviewTargets(planDay, section)
	if !ok || len(targets) == 0 {
		return reviewRead{}, nil, errReviewEmpty
	}
	if len(targets) > eoschoolActivityRecordMaxItems {
		targets = targets[:eoschoolActivityRecordMaxItems]
	}
	job.setProgress(0, len(targets))
	ctx = a.attachReviewPack(ctx, ownerID, studentKey, planDay, section)
	reprint, prior, age := a.reviewContext(ctx, ownerID, studentKey, planDay, section)
	sheet, _ := pdf.ReviewSheetText(planDay, section)
	items := make([]reviewItem, 0, len(targets))
	images := make([]string, 0, len(targets))
	for i, target := range targets {
		if ctx.Err() != nil {
			return reviewRead{}, nil, errReviewCancelled
		}
		page := pages[target.Page]
		reviewNote(ctx, "pregunta", fmt.Sprintf("%d/%d hoja %d %s", i+1, len(targets), target.Page, target.Prompt))
		var crop []byte
		if len(page) > 0 {
			var cropErr error
			crop, cropErr = cropReviewPNG(page, target)
			if cropErr != nil {
				reviewNote(ctx, "recorte", "no se pudo recortar")
			}
		}
		item, image := a.gradeTarget(ctx, target, crop, sheet, age, reprint, prior)
		items = append(items, item)
		images = append(images, image)
		job.setProgress(i+1, len(targets))
		a.mustLogf(r, "homework.review.step", "done", i+1, "total", len(targets))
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
	if target.Expected != "" && (target.Kind == "number" || target.Kind == "name") {
		return a.gradeKnown(ctx, target, crop, reprint, prior)
	}
	kind, err := askWord(ctx, "tipo", "Responde una sola palabra.",
		"Mira solo este recuadro. Si hay un dibujo y no una palabra ni un número, responde DIBUJO. Si hay letras o números, responde LETRAS. Si no hay nada escrito, responde VACIO.",
		crop, []string{"DIBUJO", "LETRAS", "VACIO"})
	if err != nil {
		reviewNote(ctx, "tipo", "no salió una palabra válida; se copia la letra")
		kind = "LETRAS"
	}
	if kind == "VACIO" {
		reviewNote(ctx, "tipo", "VACIO")
		if kept, ok := priorKept(prior, target.Prompt); ok {
			reviewNote(ctx, "resultado", "se conserva la letra anterior")
			return kept, ""
		}
		reviewNote(ctx, "resultado", "sin letra")
		return blank, ""
	}
	if kind == "DIBUJO" {
		reviewNote(ctx, "tipo", "DIBUJO")
		return a.gradeDrawing(ctx, target, crop, sheet, age)
	}
	reviewNote(ctx, "tipo", "LETRAS")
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
	item := a.gradeText(ctx, target, sheet, age, answer)
	mark := "mal"
	if item.Correct {
		mark = "bien"
	}
	reviewNote(ctx, "nota", mark+" "+item.Narration)
	return item, ""
}

var longProductRe = regexp.MustCompile(`^(\d{3}) × (\d{3}) =$`)

func longProduct(prompt string) (int, int, bool) {
	m := longProductRe.FindStringSubmatch(strings.TrimSpace(prompt))
	if m == nil {
		return 0, 0, false
	}
	a, errA := strconv.Atoi(m[1])
	b, errB := strconv.Atoi(m[2])
	if errA != nil || errB != nil {
		return 0, 0, false
	}
	return a, b, true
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
	ones := right % 10
	tens := (right / 10) % 10
	hundreds := right / 100
	want := []int{left * ones, left * tens * 10, left * hundreds * 100, left * right}
	notes := []string{
		"La primera línea no es la de las unidades.",
		"La segunda línea no es la de las decenas.",
		"La tercera línea no es la de las centenas.",
		"El total no es la suma.",
	}
	note := ""
	for i, line := range got {
		ok := productLineOK(line, want[i])
		mark := "no"
		if ok {
			mark = "sí"
		}
		reviewNote(ctx, "linea", fmt.Sprintf("%d %s %s", i+1, strings.TrimSpace(line), mark))
		if !ok && note == "" {
			note = notes[i]
		}
	}
	answer := strings.Join(got, " | ")
	score := 0
	if note == "" {
		score = 100
	}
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

func productLineOK(got string, want int) bool {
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
	shifted := strings.TrimRight(full, "0")
	return shifted != "" && digits == shifted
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

func (a *App) gradeText(ctx context.Context, target pdf.ReviewTarget, sheet string, age int, answer string) reviewItem {
	item := reviewItem{Prompt: target.Prompt, Answer: answer}
	user := a.reviewJudgeUser(ctx, age, sheet, target.Prompt, answer, false)
	for try := 0; try < 2; try++ {
		raw, err := askReview(ctx, "nota", reviewJudgeSystem, user, nil, 720)
		if err != nil {
			continue
		}
		score, note, _, cuento, parsed := parseJudge(raw)
		if !parsed {
			continue
		}
		item.Score = score
		item.Correct = score == 100
		item.Narration = note
		item.Cuento = cuento
		reviewNote(ctx, "nota", fmt.Sprintf("%d %s", score, note))
		return item
	}
	reviewNote(ctx, "nota", "no se pudo leer el JSON")
	return item
}

func (a *App) gradeDrawing(ctx context.Context, target pdf.ReviewTarget, crop []byte, sheet string, age int) (reviewItem, string) {
	item := reviewItem{Prompt: target.Prompt}
	image := base64.StdEncoding.EncodeToString(crop)
	user := a.reviewJudgeUser(ctx, age, sheet, target.Prompt, "", true)
	for try := 0; try < 2; try++ {
		raw, err := askReview(ctx, "dibujo", reviewDrawSystem, user, crop, 720)
		if err != nil {
			continue
		}
		score, note, visto, cuento, parsed := parseJudge(raw)
		if !parsed {
			continue
		}
		item.Answer = visto
		item.Score = score
		item.Correct = score == 100
		item.Narration = note
		item.Cuento = cuento
		reviewNote(ctx, "dibujo", fmt.Sprintf("%d %s", score, visto))
		return item, image
	}
	reviewNote(ctx, "dibujo", "no se pudo leer el JSON")
	return item, image
}

func copyPrompt(target pdf.ReviewTarget, reprint bool) (system, user string) {
	system = "Copia solo lo escrito a mano. Una línea. Sin comillas."
	switch target.Kind {
	case "number":
		user = "La cuenta impresa es: " + target.Prompt + ". Copia solo el número que escribió el niño. Si no hay número, responde VACIO."
	case "name":
		user = "Copia solo la palabra escrita en la raya. No describas el dibujo. Si no hay palabra, responde VACIO."
	default:
		user = "La pregunta impresa es: " + target.Prompt + ". Copia solo la letra del niño. Si no hay letra, responde VACIO."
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

func askWord(ctx context.Context, action, system, user string, img []byte, allowed []string) (string, error) {
	var last error
	for try := 0; try < 2; try++ {
		raw, err := askReview(ctx, action, system, user, img, 16)
		if err != nil {
			last = err
			continue
		}
		if word, ok := reviewWord(raw, allowed); ok {
			return word, nil
		}
		last = fmt.Errorf("word")
	}
	return "", last
}

func askReview(ctx context.Context, action, system, prompt string, img []byte, tokens int) (string, error) {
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
	if len(img) > 0 {
		content = []map[string]any{
			{"type": "text", "text": prompt},
			{"type": "image_url", "image_url": map[string]any{
				"url":    "data:image/png;base64," + base64.StdEncoding.EncodeToString(img),
				"detail": "high",
			}},
		}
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
	client := &http.Client{Timeout: reviewStepTimeout}
	resp, err := client.Do(req)
	ms := time.Since(start).Milliseconds()
	if err != nil {
		reviewNote(ctx, action, fmt.Sprintf("%dms error de red", ms))
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		reviewNote(ctx, action, fmt.Sprintf("%dms HTTP %d %s", ms, resp.StatusCode, reviewClip(reviewRedact(string(raw)), 180)))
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

func cropReviewPNG(data []byte, target pdf.ReviewTarget) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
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
	if err = png.Encode(&buf, dst); err != nil {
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
		g := lastNumber(got)
		e := lastNumber(expected)
		return g != "" && g == e
	}
	g := foldReview(got)
	e := foldReview(expected)
	return e != "" && g == e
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

func reviewWord(raw string, allowed []string) (string, bool) {
	fields := strings.Fields(strings.ToUpper(strings.TrimSpace(raw)))
	found := ""
	for _, field := range fields {
		word := strings.Trim(field, ".,;:\"'`")
		for _, item := range allowed {
			if word != item {
				continue
			}
			if found != "" && found != item {
				return "", false
			}
			found = item
		}
	}
	if found == "" {
		return "", false
	}
	return found, true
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
		row := map[string]any{
			"prompt":    fill.Prompt,
			"answer":    fill.Answer,
			"correct":   fill.Correct,
			"narration": fill.Narration,
			"cuento":    reviewCuento(item, fill.Prompt, fill.Answer, fill.Narration, score),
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
