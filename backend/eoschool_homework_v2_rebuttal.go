package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const rebuttalJudgeSystem = `Eres el juez de una réplica de Homeschool Venezuela.
Devuelves solo este JSON, sin markdown y sin texto alrededor: {"logical":false,"adjustContent":false,"adjustWriting":false,"contentScore":0,"writingScore":0,"writing":[],"narration":"","reasoning":""}
Esta revisión no vuelve a calificar la respuesta original con las reglas de la pregunta.
Juzgas si la réplica es lógica contra el único error que esta réplica discute.
Cada réplica discute un solo error: o una pastilla de ortografía o gramática, o el error de contenido. No juzgues los demás errores de esa pregunta.
La réplica puede ser escritura a mano, una o más imágenes adjuntas, o las dos. Una imagen adjunta sin escritura a mano sí es una réplica. No digas que no hay réplica solo porque la hoja de escritura está en blanco.
Si el error discutido es de ortografía o gramática, una captura de la Real Academia Española, u otra imagen que muestre la palabra discutida, cuenta como réplica de ese error aunque no haya escritura a mano.
logical es true solo si la réplica se sostiene: muestra un fallo real de ese único error y ese fallo se ve contra lo que la pregunta pidió, contra la tinta de la respuesta original, o contra la imagen adjunta.
Si la réplica no se entiende, no discute ese error, o pide un requisito que la pregunta no dijo, logical es false.
La revisión nunca es más específica que la pregunta.
Califica solo los requisitos que esa pregunta dice de forma explícita.
Lo que la pregunta deja abierto se acepta con cualquier explicación válida.
La respuesta esperada, el ejemplo y el tipo no añaden un requisito que la pregunta no dijo.
La regla de calificar solo lo que la pregunta dice de forma explícita gobierna las citas y los demás requisitos extra que la pregunta no dijo.
La cosmovisión protestante reformada es la lente permanente para analizar las respuestas, aunque la pregunta no la nombre.
Si una respuesta no está comunicada de manera protestante reformada, narration y reasoning tienen que decirlo.
Comprueba si la pregunta pide una cita bíblica.
Si la pregunta pide esa cita, ese requisito cuenta.
Si la pregunta no pide una cita, no penalices la respuesta ni la réplica por no traerla.
Las citas posibles de la metadata no añaden un requisito que la pregunta no dijo.
Mira la tinta de la réplica si hay tinta. Si la hoja de escritura está en blanco, no la trates como una réplica vacía cuando hay imágenes adjuntas. Si llega la imagen de la respuesta original, mírala también. Si llegan imágenes adjuntas, míralas como la réplica o como parte de ella: por ejemplo una página de la Real Academia Española con la palabra discutida. No uses una transcripción para inventar letras.
Si logical es false, deja adjustContent y adjustWriting en false. No cambies los puntajes.
Si esta réplica discute el error de contenido y logical es true, adjustContent es true y contentScore es el puntaje de contenido que corresponde, de 0 a 100, usando solo lo que la pregunta pidió. Un 100 de contenido solo queda si el contenido está perfecto contra esa pregunta. adjustWriting queda en false.
Si esta réplica discute una pastilla de ortografía o gramática y logical es true, adjustWriting es true, writing conserva solo los errores que la tinta original sí muestra, sin esa pastilla si la réplica la desmiente, y writingScore es el puntaje de ortografía que corresponde. Un 100 de ortografía solo queda si writing está vacío. adjustContent queda en false.
narration es una frase corta en español que dice si la réplica se sostuvo y qué puntaje cambió, o que el puntaje se queda. Esa frase no dicta la respuesta de la pregunta.
reasoning es el razonamiento oculto de esta conclusión. Lo lee una persona. Explica qué pidió la pregunta, qué dijo la réplica, qué se vio en la tinta y por qué logical quedó así.
Devuelve siempre reasoning. Nunca dejes ese campo vacío.`

type rebuttalVerdict struct {
	Logical       bool     `json:"logical"`
	AdjustContent bool     `json:"adjustContent"`
	AdjustWriting bool     `json:"adjustWriting"`
	ContentScore  *int     `json:"contentScore"`
	WritingScore  *int     `json:"writingScore"`
	Writing       []string `json:"writing"`
	Narration     string   `json:"narration"`
	Reasoning     string   `json:"reasoning"`
}

func clampReviewScore(n int) int {
	if n < 0 {
		return 0
	}
	if n > 100 {
		return 100
	}
	return n
}

func parseRebuttalVerdict(raw string) (rebuttalVerdict, error) {
	text := strings.TrimSpace(raw)
	if m := reviewJSONFence.FindStringSubmatch(text); len(m) == 2 {
		text = strings.TrimSpace(m[1])
	}
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return rebuttalVerdict{}, fmt.Errorf("no json object")
	}
	var out rebuttalVerdict
	if err := json.Unmarshal([]byte(text[start:end+1]), &out); err != nil {
		return rebuttalVerdict{}, err
	}
	out.Narration = strings.TrimSpace(out.Narration)
	out.Reasoning = strings.TrimSpace(out.Reasoning)
	clean := make([]string, 0, len(out.Writing))
	for _, line := range out.Writing {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		clean = append(clean, line)
	}
	out.Writing = clean
	if out.ContentScore != nil {
		n := clampReviewScore(*out.ContentScore)
		out.ContentScore = &n
	}
	if out.WritingScore != nil {
		n := clampReviewScore(*out.WritingScore)
		out.WritingScore = &n
	}
	if !out.Logical {
		out.AdjustContent = false
		out.AdjustWriting = false
	}
	return out, nil
}

func rebuttalUserPrompt(planDay int, section, prompt, target, errorText string, errorIndex int, hasInk bool, work homeworkV2WorkDoc) string {
	var b strings.Builder
	b.WriteString("Pregunta de este recuadro:\n")
	b.WriteString(strings.TrimSpace(prompt))
	b.WriteString("\n\nEsta réplica discute un solo error.\n")
	if target == "writing" {
		b.WriteString(fmt.Sprintf("Error discutido: pastilla de ortografía o gramática número %d: %s\n", errorIndex+1, strings.TrimSpace(errorText)))
		b.WriteString("Juzga solo esa pastilla. No cambies el puntaje de contenido. No juzgues las demás pastillas.\n")
	} else {
		b.WriteString("Error discutido: el error de contenido: ")
		b.WriteString(strings.TrimSpace(errorText))
		b.WriteString("\nJuzga solo ese error de contenido. No cambies el puntaje de ortografía ni las pastillas.\n")
	}
	if hasInk {
		b.WriteString("La réplica trae escritura a mano.\n")
	} else {
		b.WriteString("La hoja de escritura de la réplica está en blanco. Las imágenes adjuntas son la réplica. No digas que no hay réplica por esa hoja en blanco.\n")
	}
	b.WriteString("\nRevisión original de esta pregunta.\n")
	if work.ContentScore != nil {
		b.WriteString(fmt.Sprintf("Puntaje de contenido: %d.\n", *work.ContentScore))
	} else if work.Score != nil {
		b.WriteString(fmt.Sprintf("Puntaje de contenido: %d.\n", *work.Score))
	}
	if work.WritingScore != nil {
		b.WriteString(fmt.Sprintf("Puntaje de ortografía: %d.\n", *work.WritingScore))
	}
	if work.Score != nil {
		b.WriteString(fmt.Sprintf("Puntaje de la pregunta: %d.\n", *work.Score))
	}
	if strings.TrimSpace(work.Answer) != "" {
		b.WriteString("Lo que se leyó de la tinta original: ")
		b.WriteString(strings.TrimSpace(work.Answer))
		b.WriteString("\n")
	}
	if len(work.Writing) > 0 {
		b.WriteString("Pastillas de ortografía: ")
		b.WriteString(strings.Join(work.Writing, "; "))
		b.WriteString("\n")
	} else {
		b.WriteString("Pastillas de ortografía: ninguna.\n")
	}
	if strings.TrimSpace(work.Narration) != "" {
		b.WriteString("Error de contenido: ")
		b.WriteString(strings.TrimSpace(work.Narration))
		b.WriteString("\n")
	}
	if strings.TrimSpace(work.Reasoning) != "" {
		b.WriteString("Razonamiento de la revisión original: ")
		b.WriteString(strings.TrimSpace(work.Reasoning))
		b.WriteString("\n")
	}
	b.WriteString("\nLa primera imagen es la réplica: la escritura a mano si hay tinta, o la primera imagen adjunta si la hoja está en blanco. Si hay una imagen siguiente de la respuesta original, es la tinta de esa respuesta. Las demás imágenes, si llegan, son adjuntos de la réplica.\n")
	b.WriteString("Juzga solo si esa réplica es lógica contra el único error discutido y contra los requisitos que la pregunta dijo.\n")
	if meta, ok := pdf.ReviewAnswerMetaFor(planDay, section, prompt); ok {
		if block := reviewAnswerMetaLines(meta, prompt); len(block) > 0 {
			b.WriteString("\nAclaraciones de esta pregunta. Son opcionales. Si un campo falta, no entra.\n")
			for _, line := range block {
				b.WriteString(line)
				b.WriteByte('\n')
			}
			b.WriteString("La respuesta esperada, el ejemplo y el tipo no añaden un requisito que la pregunta no dijo.\n")
		}
	}
	if section == "bib" {
		b.WriteString("\n")
		b.WriteString(bibleCitationRule(planDay, prompt))
		b.WriteString("\n")
	}
	b.WriteString("Comprueba si la pregunta pide una cita bíblica.\n")
	b.WriteString("Si la pregunta pide esa cita, ese requisito cuenta.\n")
	b.WriteString("Si la pregunta no pide una cita, no penalices la respuesta ni la réplica por no traerla.\n")
	return strings.TrimSpace(b.String())
}

func applyRebuttalScores(work homeworkV2WorkDoc, verdict rebuttalVerdict, target, errorText string, errorIndex int) (content int, writing *int, writingLines []string, score int, changed bool) {
	content, _ = homeworkV2ContentScore(work)
	writingLines = append([]string{}, work.Writing...)
	if work.WritingScore != nil {
		n := *work.WritingScore
		writing = &n
	}
	if !verdict.Logical {
		score, _ = homeworkV2QuestionScore(work)
		return content, writing, writingLines, score, false
	}
	if target == "content" {
		if verdict.ContentScore != nil {
			content = *verdict.ContentScore
		} else if content < 100 {
			content = 100
		}
		changed = true
	}
	if target == "writing" {
		writingLines = dropWritingError(writingLines, errorText, errorIndex)
		n := 100
		if len(writingLines) > 0 {
			n = clampReviewScore(100 - 10*len(writingLines))
		}
		writing = &n
		changed = true
	}
	if writing != nil {
		score = questionScoreWeighted(content, *writing)
	} else {
		score = content
	}
	return content, writing, writingLines, score, changed
}

func dropWritingError(lines []string, errorText string, errorIndex int) []string {
	want := strings.TrimSpace(errorText)
	out := make([]string, 0, len(lines))
	dropped := false
	for i, line := range lines {
		if !dropped && ((want != "" && strings.TrimSpace(line) == want) || i == errorIndex) {
			dropped = true
			continue
		}
		out = append(out, line)
	}
	return out
}

func homeworkV2RebuttalList(work homeworkV2WorkDoc) []homeworkV2RebuttalDoc {
	if len(work.Rebuttals) > 0 {
		return append([]homeworkV2RebuttalDoc{}, work.Rebuttals...)
	}
	if strings.TrimSpace(work.RebuttalSVG) == "" && len(work.RebuttalPhotoKeys) == 0 {
		return nil
	}
	return []homeworkV2RebuttalDoc{{
		Target:    "legacy",
		SVG:       work.RebuttalSVG,
		Logical:   work.RebuttalLogical,
		Narration: work.RebuttalNarration,
		Reasoning: work.RebuttalReasoning,
		At:        work.RebuttalAt,
		PhotoKeys: append([]string{}, work.RebuttalPhotoKeys...),
	}}
}

func findHomeworkV2Rebuttal(work homeworkV2WorkDoc, target string, index int) (homeworkV2RebuttalDoc, bool) {
	for _, row := range homeworkV2RebuttalList(work) {
		if row.Target == target && row.Index == index {
			return row, true
		}
	}
	return homeworkV2RebuttalDoc{}, false
}

func upsertHomeworkV2Rebuttal(list []homeworkV2RebuttalDoc, next homeworkV2RebuttalDoc) []homeworkV2RebuttalDoc {
	out := make([]homeworkV2RebuttalDoc, 0, len(list)+1)
	replaced := false
	for _, row := range list {
		if row.Target == next.Target && row.Index == next.Index {
			out = append(out, next)
			replaced = true
			continue
		}
		if row.Target == "legacy" {
			continue
		}
		out = append(out, row)
	}
	if !replaced {
		out = append(out, next)
	}
	return out
}

func homeworkV2RebuttalPhotoKeys(work homeworkV2WorkDoc) []string {
	keys := make([]string, 0)
	for _, row := range homeworkV2RebuttalList(work) {
		keys = append(keys, row.PhotoKeys...)
	}
	return keys
}

func (a *App) postHomeworkV2RebuttalHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, int64((2+rebuttalAttachMax)*reviewImageBytes)+homeworkV2InkMax+1<<20)
	if err := r.ParseMultipartForm(int64((2+rebuttalAttachMax)*reviewImageBytes) + homeworkV2InkMax + 1<<20); err != nil {
		a.writeSafeError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(r.FormValue("studentKey"))
	planDay, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("planDay")))
	section := strings.TrimSpace(r.FormValue("section"))
	sheet, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("sheet")))
	itemID := strings.TrimSpace(r.FormValue("item"))
	prompt := strings.TrimSpace(r.FormValue("prompt"))
	svg := strings.TrimSpace(r.FormValue("svg"))
	target := strings.TrimSpace(r.FormValue("target"))
	errorText := strings.TrimSpace(r.FormValue("errorText"))
	errorIndex, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("errorIndex")))
	if planDay < homeworkV2FromDay || sheet < 1 || !eoschoolCurriculumSectionIDs[section] || !homeworkV2ItemID.MatchString(itemID) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if target != "writing" && target != "content" {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if errorText == "" || errorIndex < 0 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if svg == "" || !validHomeworkInkSVG(svg) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	hasInk := homeworkInkHasPaths(svg) || strings.Contains(strings.ToLower(svg), "<circle")
	hasAttach := r.MultipartForm != nil && len(r.MultipartForm.File["attach"]) > 0
	if !hasInk && !hasAttach {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	var crop []byte
	var err error
	if hasInk {
		crop, err = reviewOneImage(r)
		if err != nil || len(crop) == 0 {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
	}
	var answerCrop []byte
	if r.MultipartForm != nil && len(r.MultipartForm.File["answer"]) > 0 {
		if img, readErr := readReviewUpload(r.MultipartForm.File["answer"][0]); readErr == nil {
			answerCrop = img.Data
		}
	}
	id := homeworkV2WorkID(ownerID, studentKey, planDay, section, sheet, itemID)
	var work homeworkV2WorkDoc
	if err = a.homeworkV2Items().FindOne(r.Context(), bson.M{"_id": id}).Decode(&work); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if work.Score == nil && work.ContentScore == nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if target == "writing" {
		if errorIndex >= len(work.Writing) || strings.TrimSpace(work.Writing[errorIndex]) != errorText {
			matched := -1
			for i, line := range work.Writing {
				if strings.TrimSpace(line) == errorText {
					matched = i
					break
				}
			}
			if matched < 0 {
				a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
				return
			}
			errorIndex = matched
		}
	} else if strings.TrimSpace(work.Narration) == "" {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	} else if errorText != strings.TrimSpace(work.Narration) {
		errorText = strings.TrimSpace(work.Narration)
	}
	if prompt == "" {
		prompt = "Revisa esta respuesta."
	}
	trace := newReviewTrace("replica-v2", planDay, section, sheet, itemID, prompt)
	defer keepReviewTrace(trace)
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Minute)
	defer cancel()
	ctx = withReviewTrace(ctx, trace)
	reviewNote(ctx, "replica", itemID)
	images := make([][]byte, 0, 2+rebuttalAttachMax)
	if len(crop) > 0 {
		images = append(images, crop)
		reviewNote(ctx, "recorte", reviewImageNote(crop))
	}
	prev, _ := findHomeworkV2Rebuttal(work, target, errorIndex)
	attachCrops, attachKeys, uploaded, attachErr := a.saveRebuttalAttachments(r, ownerID, studentKey, planDay, section, itemID, prev.PhotoKeys)
	if attachErr != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	dropUploaded := func() {
		if !uploaded || a.s3media == nil {
			return
		}
		for _, key := range attachKeys {
			_ = a.s3media.delete(r.Context(), key)
		}
	}
	if !hasInk {
		for _, extra := range attachCrops {
			images = append(images, extra)
			reviewNote(ctx, "adjunto", reviewImageNote(extra))
		}
	}
	if len(answerCrop) > 0 {
		images = append(images, answerCrop)
		reviewNote(ctx, "respuesta", reviewImageNote(answerCrop))
	}
	if hasInk {
		for _, extra := range attachCrops {
			images = append(images, extra)
			reviewNote(ctx, "adjunto", reviewImageNote(extra))
		}
	}
	if len(images) == 0 {
		dropUploaded()
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	started := time.Now()
	raw, askErr := askReviewImages(ctx, "replica", rebuttalJudgeSystem, rebuttalUserPrompt(planDay, section, prompt, target, errorText, errorIndex, hasInk, work), images, 700)
	if askErr != nil || strings.TrimSpace(raw) == "" {
		reviewNote(ctx, "replica", "sin juicio")
		dropUploaded()
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	verdict, parseErr := parseRebuttalVerdict(raw)
	if parseErr != nil {
		reviewNote(ctx, "replica", "json inválido")
		dropUploaded()
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if strings.TrimSpace(verdict.Reasoning) == "" {
		if verdict.Logical {
			verdict.Reasoning = "La réplica se sostuvo contra lo que la pregunta pidió de forma explícita."
		} else {
			verdict.Reasoning = "La réplica no se sostuvo contra lo que la pregunta pidió de forma explícita."
		}
	}
	content, writing, writingLines, score, changed := applyRebuttalScores(work, verdict, target, errorText, errorIndex)
	now := time.Now().UTC()
	logical := verdict.Logical
	savedRebuttal := homeworkV2RebuttalDoc{
		Target:    target,
		Index:     errorIndex,
		ErrorText: errorText,
		SVG:       svg,
		Logical:   &logical,
		Narration: verdict.Narration,
		Reasoning: verdict.Reasoning,
		At:        now,
		PhotoKeys: attachKeys,
	}
	rebuttals := upsertHomeworkV2Rebuttal(homeworkV2RebuttalList(work), savedRebuttal)
	set := bson.M{
		"rebuttal_svg":        svg,
		"rebuttal_logical":    logical,
		"rebuttal_narration":  verdict.Narration,
		"rebuttal_reasoning":  verdict.Reasoning,
		"rebuttal_at":         now,
		"rebuttal_photo_keys": attachKeys,
		"rebuttals":           rebuttals,
		"updated_at":          now,
	}
	if changed {
		correct := content == 100
		set["score"] = score
		set["content_score"] = content
		set["correct"] = correct
		if writing != nil {
			set["writing_score"] = *writing
		}
		set["writing"] = writingLines
		if target == "content" {
			if content == 100 {
				set["narration"] = ""
			} else if verdict.Narration != "" {
				set["narration"] = verdict.Narration
			}
			if verdict.Reasoning != "" {
				set["reasoning"] = verdict.Reasoning
			}
		}
	}
	_, err = a.homeworkV2Items().UpdateOne(r.Context(), bson.M{"_id": id}, bson.M{"$set": set}, options.Update())
	if err != nil {
		reviewNote(ctx, "guardar", "error")
		dropUploaded()
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	var saved homeworkV2WorkDoc
	if err = a.homeworkV2Items().FindOne(r.Context(), bson.M{"_id": id}).Decode(&saved); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if a.s3media != nil {
		keep := map[string]bool{}
		for _, key := range homeworkV2RebuttalPhotoKeys(saved) {
			keep[key] = true
		}
		for _, key := range append(append([]string{}, prev.PhotoKeys...), work.RebuttalPhotoKeys...) {
			if key != "" && !keep[key] {
				_ = a.s3media.delete(r.Context(), key)
			}
		}
	}
	presentHomeworkV2Work(&saved)
	works, _ := a.listHomeworkV2Work(r.Context(), ownerID, studentKey, planDay, section)
	classSheet, sheetErr := a.homeworkV2ClassForArchive(r.Context(), ownerID, studentKey, planDay, section)
	average := map[string]any{"count": 0}
	if sheetErr == nil {
		average = homeworkV2ClassScore(classSheet, works)
	}
	reviewNote(ctx, "replica", fmt.Sprintf("logical=%v changed=%v score=%d", logical, changed, score))
	a.mustLogf(r, "homework.v2.rebuttal.done", "day", planDay, "section", section, "item", itemID, "logical", logical, "score", score, "ms", time.Since(started).Milliseconds())
	out := map[string]any{
		"logical":            logical,
		"changed":            changed,
		"score":              saved.Score,
		"contentScore":       saved.ContentScore,
		"correct":            saved.Correct,
		"narration":          saved.Narration,
		"reasoning":          saved.Reasoning,
		"answer":             saved.Answer,
		"writing":            saved.Writing,
		"average":            average,
		"rebuttalSvg":        saved.RebuttalSVG,
		"rebuttalLogical":    saved.RebuttalLogical,
		"rebuttalNarration":  saved.RebuttalNarration,
		"rebuttalReasoning":  saved.RebuttalReasoning,
		"rebuttalPhotoKeys":  saved.RebuttalPhotoKeys,
		"rebuttalPhotoCount": len(saved.RebuttalPhotoKeys),
		"rebuttals":          homeworkV2RebuttalList(saved),
	}
	if saved.WritingScore != nil {
		out["writingScore"] = *saved.WritingScore
	}
	writeJSON(w, http.StatusOK, out)
}

const rebuttalAttachMax = 4

func rebuttalPhotoObjectKey(userID, studentKey string, planDay int, section, itemID, token string) (string, error) {
	user := s3UserToken(userID)
	student := studentFileToken(studentKey)
	sec := s3Slug(section)
	item := strings.ToLower(strings.TrimSpace(itemID))
	if user == "" || student == "" || !eoschoolCurriculumSectionIDs[sec] || planDay < 1 || planDay > 200 || !homeworkV2ItemID.MatchString(item) || len(token) != 16 {
		return "", fmt.Errorf("invalid rebuttal key")
	}
	key := fmt.Sprintf("app/%s_%s_replica_%d_%s_%s_%s.webp", user, student, planDay, sec, item, token)
	if !validS3ObjectKey(key) {
		return "", fmt.Errorf("invalid rebuttal key")
	}
	return key, nil
}

func rebuttalPhotoToken() (string, error) {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

func (a *App) saveRebuttalAttachments(r *http.Request, ownerID, studentKey string, planDay int, section, itemID string, previous []string) ([][]byte, []string, bool, error) {
	var files []*multipart.FileHeader
	if r.MultipartForm != nil {
		files = r.MultipartForm.File["attach"]
	}
	if len(files) == 0 {
		crops := make([][]byte, 0, len(previous))
		if a.s3media != nil {
			for _, key := range previous {
				if !validS3ObjectKey(key) {
					continue
				}
				body, err := a.s3media.get(r.Context(), key)
				if err == nil && len(body) > 0 {
					crops = append(crops, body)
				}
			}
		}
		return crops, append([]string{}, previous...), false, nil
	}
	if len(files) > rebuttalAttachMax {
		return nil, nil, false, fmt.Errorf("attach")
	}
	if a.s3media == nil {
		return nil, nil, false, fmt.Errorf("s3")
	}
	crops := make([][]byte, 0, len(files))
	keys := make([]string, 0, len(files))
	for _, header := range files {
		img, err := readReviewUpload(header)
		if err != nil {
			return nil, nil, false, err
		}
		webpBody, err := classPhotoWebP(img.Data)
		if err != nil {
			return nil, nil, false, err
		}
		token, err := rebuttalPhotoToken()
		if err != nil {
			return nil, nil, false, err
		}
		key, err := rebuttalPhotoObjectKey(ownerID, studentKey, planDay, section, itemID, token)
		if err != nil {
			return nil, nil, false, err
		}
		if err = a.s3media.put(r.Context(), key, webpBody, "image/webp"); err != nil {
			for _, done := range keys {
				_ = a.s3media.delete(r.Context(), done)
			}
			return nil, nil, false, err
		}
		crops = append(crops, img.Data)
		keys = append(keys, key)
	}
	return crops, keys, true, nil
}

func (a *App) getHomeworkV2RebuttalPhotoHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	planDay, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("planDay")))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	sheet, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("sheet")))
	itemID := strings.TrimSpace(r.URL.Query().Get("item"))
	index, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("n")))
	target := strings.TrimSpace(r.URL.Query().Get("target"))
	errorIndex, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("i")))
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	var work homeworkV2WorkDoc
	err := a.homeworkV2Items().FindOne(r.Context(), bson.M{"_id": homeworkV2WorkID(ownerID, studentKey, planDay, section, sheet, itemID)}).Decode(&work)
	keys := work.RebuttalPhotoKeys
	if target != "" {
		row, found := findHomeworkV2Rebuttal(work, target, errorIndex)
		if !found {
			a.writeSafeError(w, r, http.StatusNotFound, "not_found")
			return
		}
		keys = row.PhotoKeys
	}
	if err != nil || index < 0 || index >= len(keys) || !validS3ObjectKey(keys[index]) || a.s3media == nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	body, err := a.s3media.get(r.Context(), keys[index])
	if err != nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	w.Header().Set("Content-Type", "image/webp")
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(body)
}
