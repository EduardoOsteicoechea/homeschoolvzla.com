package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
	"go.mongodb.org/mongo-driver/bson"
)

var errHomeworkDrawingKept = errors.New("drawing_kept")
var errHomeworkDrawingMissing = errors.New("drawing_missing")
var errHomeworkFrozen = errors.New("homework_frozen")
var errHomeworkAttemptMissing = errors.New("attempt_missing")

func (a *App) homeworkAPIUser(w http.ResponseWriter, r *http.Request) *User {
	got := bearerToken(r)
	if !strings.HasPrefix(got, "hsv_") || len(got) < 20 {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return nil
	}
	var key apiKeyDoc
	err := a.apiKeys().FindOne(r.Context(), bson.M{
		"tokenHash": tokenHash(got),
		"revokedAt": bson.M{"$exists": false},
	}).Decode(&key)
	if err != nil || key.UserID == "" {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return nil
	}
	var doc userDoc
	if err = a.users().FindOne(r.Context(), bson.M{"_id": key.UserID}).Decode(&doc); err != nil || doc.Role != roleAdmin {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return nil
	}
	return userFromDoc(doc)
}

func bearerToken(r *http.Request) string {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	const prefix = "Bearer "
	if len(h) < len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(h[len(prefix):])
}

func (a *App) getHomeworkDocsHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"auth": "Authorization: Bearer hsv_… La clave se crea en Claves API y se revoca ahí. El servidor guarda el hash.",
		"connector": map[string]any{
			"dir":    ".homework",
			"client": ".homework/homework_client.py",
			"env":    ".homework/.env",
			"install": []string{
				"El cliente ya está en el repo. No hace falta clonar otro.",
				"Copia .homework/.env.example a .homework/.env.",
				"Pon HOMESCHOOL_BASE_URL y HOMESCHOOL_API_KEY. La clave no se commitea.",
				"python .homework/homework_client.py docs",
			},
			"commands": []map[string]string{
				{"name": "docs", "run": "python .homework/homework_client.py docs", "does": "Lee este catálogo y lo imprime."},
				{"name": "pull", "run": "python .homework/homework_client.py pull --day 41 --section ia", "does": "Baja las fotos de evidencia a .homework/inbox/ y deja review.json si no existe."},
				{"name": "sheets", "run": "python .homework/homework_client.py sheets --day 41 --section bib", "does": "Pide el catálogo de intentos y baja solo el que no está en disco. El intento 1 queda en la carpeta de la materia; los siguientes en intento-<n>/."},
				{"name": "push", "run": "python .homework/homework_client.py push --file .homework/inbox/sheets/<alumno>/d41/bib/intento-2/review.json", "does": "Sube la lectura. Lo correcto queda en la raya. Lo incorrecto queda en blanco, con la narración arriba."},
				{"name": "evidence", "run": "python .homework/homework_client.py evidence --day 41 --section ia --file render.png", "does": "Sube uno o más renders como evidencia. --file se puede repetir. No entra en git."},
				{"name": "sandbox", "run": "python .homework/homework_client.py sandbox --day 42 --section ia", "does": "Sube las imágenes de ai_signature/todays_homework/modelo como evidencia de IA. No pone nota. La nota la escribe quien revisa, después de mirar el sandbox."},
				{"name": "review-log", "run": "python .homework/homework_client.py review-log", "does": "Imprime el paso a paso de las últimas revisiones guardadas en el servidor."},
			},
		},
		"routes": []map[string]any{
			{"method": "GET", "path": "/api/v1/docs", "auth": false},
			{"method": "GET", "path": "/api/v1/homework/tasks", "query": []string{"studentKey", "dayId", "sectionId"}},
			{"method": "GET", "path": "/api/v1/homework/photo", "query": []string{"studentKey", "dayId", "sectionId", "name"}},
			{"method": "GET", "path": "/api/v1/homework/sheets", "query": []string{"studentKey", "planDay", "section", "catalog", "attempt"}},
			{"method": "PUT", "path": "/api/v1/homework/review"},
			{"method": "GET", "path": "/api/v1/homework/review-log", "query": []string{"id", "limit"}},
			{"method": "POST", "path": "/api/v1/homework/evidence", "form": []string{"studentKey", "planDay", "section", "image"}},
			{"method": "PUT", "path": "/api/v1/homework/attempt-drawing"},
			{"method": "POST", "path": "/api/v1/homework-v2/generate", "does": "Genera la clase del día y la materia con las medidas del creador. Desde el día 59 usa columnas y filas en blanco. Matemática usa Reticular. Hasta el día 60, las demás materias usan Filas, salvo la Biblia de los días 59 y 60, que puede usar lattice lines: hoja de líneas de 6 mm con letra de 4 mm. El día 59 no reemplaza la Filas asignada; el día 60 sí abre esa hoja de líneas para cada estudiante. Desde el día 61, toda materia que no sea Matemática usa Líneas, con las mismas líneas de 6 mm, la letra de 4 mm y las rayas discontinuas de caligrafía. El recuadro de respuesta de Líneas usa el mismo recuento de 6 a 10 líneas que la Biblia del día 60: el alto de Filas se convierte en esas líneas, el rectángulo sigue al texto de la pregunta y queda una línea en blanco antes de la pregunta siguiente. La hoja de evidencia es siempre la última. Si las preguntas no caben, la hoja extra de actividad va antes de la evidencia."},
			{"method": "POST", "path": "/api/v1/homework-v2/sheet", "does": "Crea la clase vacía del autor. Antes de escribir, lee este catálogo."},
			{"method": "PUT", "path": "/api/v1/homework-v2/sheet", "does": "Coloca cada ítem en la hoja de esa clase."},
			{"method": "POST", "path": "/api/v1/homework-v2/publish", "does": "Publica la clase en el marketplace, bajo ese autor."},
			{"method": "POST", "path": "/api/v1/homework-v2/from-json", "does": "Lee el JSON homework-v2-class y genera la clase colocada."},
			{"method": "POST", "path": "/api/v1/homework-v2/class-json", "does": "Convierte la clase colocada al JSON homework-v2-class."},
			{"method": "GET", "path": "/api/v1/homework-v2/class-json", "query": []string{"id"}, "does": "Baja el JSON homework-v2-class de una clase guardada."},
		},
		"payloadSchema": map[string]any{
			"review": map[string]any{
				"studentKey": "elias-osteicoechea",
				"planDay":    41,
				"section":    "bib",
				"summary":    "una frase",
				"items": []map[string]any{{
					"prompt": "la pregunta impresa", "answer": "lo que escribió", "correct": false, "narration": "qué falló, sin dictar la respuesta",
				}},
			},
			"evidence": "multipart: planDay, section, image. studentKey es opcional. La respuesta trae name y path.",
			"attemptDrawing": map[string]any{
				"studentKey": "",
				"planDay":    41,
				"section":    "bib",
				"inks":       []map[string]any{{"index": 1, "svg": "<svg xmlns=\"http://www.w3.org/2000/svg\">…</svg>"}},
			},
			"homeworkV2": map[string]any{
				"order": []string{
					"Leer GET /api/v1/docs.",
					"Pedir la clase nueva con POST /api/v1/homework-v2/generate. Desde el día 59 el servidor la coloca con la retícula del creador.",
					"O crear la clase vacía del autor con POST /api/v1/homework-v2/sheet.",
					"Colocar cada ítem con PUT /api/v1/homework-v2/sheet.",
					"O entregar la clase hecha con POST /api/v1/homework-v2/from-json.",
					"Bajar esa clase en el mismo JSON con GET o POST /api/v1/homework-v2/class-json.",
					"Publicar con POST /api/v1/homework-v2/publish.",
					"Para un chat web, copia payloadSchema.homeworkV2.classJson.llm.",
				},
				"fromDay": 56,
				"sheet": map[string]any{
					"id": "", "title": "Clase nueva", "level": "3er grado", "section": "bib",
					"items": []map[string]any{{"id": "q1", "kind": "pregunta", "sheet": 1, "x": 6, "y": 14, "w": 60, "h": 12, "text": "la pregunta", "pairId": "q1-r"}},
				},
				"classJson": homeworkV2ClassJSONSchema(),
				"llm":       homeworkV2ClassJSONLLM(),
			},
		},
	})
}

func (a *App) getHomeworkSheetsHandler(w http.ResponseWriter, r *http.Request) {
	user := a.homeworkAPIUser(w, r)
	if user == nil {
		return
	}
	planDay, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(r.URL.Query().Get("planDay")), "d"))
	sectionFilter := strings.TrimSpace(r.URL.Query().Get("section"))
	if err != nil || planDay < 1 || planDay > 200 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	ownerID, found, err := a.resolveEoschoolCurriculumOwner(r.Context(), user, studentKey)
	if err != nil || !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	var doc EoschoolCurriculumProgressDoc
	foundDoc := false
	catalogOnly := r.URL.Query().Get("catalog") == "1"
	attemptN := 0
	if rawN := strings.TrimSpace(r.URL.Query().Get("attempt")); rawN != "" {
		n, nErr := strconv.Atoi(rawN)
		if nErr != nil || n < 1 {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
		attemptN = n
	}
	if a.eoschoolCurriculum != nil {
		var loaded EoschoolCurriculumProgressDoc
		var found bool
		var err error
		if attemptN == 0 {
			loaded, found, err = a.eoschoolCurriculum.GetWithoutInks(r.Context(), ownerID, studentKey)
		} else {
			loaded, found, err = a.eoschoolCurriculum.Get(r.Context(), ownerID, studentKey)
		}
		if err != nil {
			a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
			return
		}
		doc, foundDoc = loaded, found
	}
	ids := pdf.HomeworkSectionIDs(planDay)
	sections := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		if sectionFilter != "" && id != sectionFilter {
			continue
		}
		key := eoschoolCurriculumSectionKey(fmt.Sprintf("d%d", planDay), id)
		var progress *EoschoolCurriculumProgressDoc
		if foundDoc {
			progress = &doc
		}
		attempts, attemptCount, openAttempt := homeworkAttemptCatalog(progress, key, homeworkSheetCount(planDay, id))
		section := map[string]any{
			"id":           id,
			"attemptCount": attemptCount,
			"openAttempt":  openAttempt,
			"attempts":     attempts,
		}
		if !catalogOnly {
			sheets, ok := a.sheetsForAttempt(r, ownerID, studentKey, planDay, id, attemptN, progress)
			if !ok {
				writeErr(w, r, http.StatusNotFound, "not_found", "Ese intento no está.")
				return
			}
			section["sheets"] = sheets
		}
		sections = append(sections, section)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"studentKey": studentKey,
		"planDay":    planDay,
		"sections":   sections,
	})
}

func (a *App) sheetsForAttempt(r *http.Request, ownerID, studentKey string, planDay int, section string, n int, doc *EoschoolCurriculumProgressDoc) ([]map[string]any, bool) {
	key := eoschoolCurriculumSectionKey(fmt.Sprintf("d%d", planDay), section)
	list := []EoschoolHomeworkAttempt{}
	retry := 0
	if doc != nil {
		if doc.HomeworkAttempts != nil {
			list = doc.HomeworkAttempts[key]
		}
		if doc.HomeworkRetry != nil {
			retry = doc.HomeworkRetry[key]
		}
	}
	latest := latestAttemptNumber(list)
	open := retry > latest && n == retry
	stored := false
	for _, item := range list {
		if item.N == n {
			stored = true
		}
	}
	if n != 0 && !open && !stored {
		return nil, false
	}
	pages, _ := pdf.HomeworkSectionSVGs(planDay, section)
	inks := map[int]string{}
	switch {
	case n == 0 || open:
		pages = a.homeworkSheetPages(r, ownerID, studentKey, planDay, section)
		if a.homeworkInk != nil {
			rows, err := a.homeworkInk.List(r.Context(), ownerID, studentKey, planDay, section)
			if err != nil {
				return nil, false
			}
			for _, row := range rows {
				if validHomeworkInkSVG(row.SVG) {
					inks[row.SheetIndex] = row.SVG
				}
			}
		}
	case n == 1:
		for _, snap := range inksForAttempt(list, 1) {
			inks[snap.Index] = snap.SVG
		}
	default:
		for _, snap := range inksForAttempt(list, n) {
			inks[snap.Index] = snap.SVG
		}
	}
	sheets := make([]map[string]any, 0, len(pages)+1)
	for i, background := range pages {
		index := i + 1
		sheets = append(sheets, map[string]any{
			"index":         index,
			"backgroundSvg": background,
			"svg":           inks[index],
		})
	}
	photos := []string{}
	if doc != nil {
		photos = homeworkPhotoNamesFrom(*doc, planDay, section)
	}
	sheets = appendStoredPhotoSheets(planDay, section, sheets, photos)
	return sheets, true
}

func fillsBeforeAttempt(list []EoschoolHomeworkAttempt, n int) []pdf.ClassRetryAnswer {
	best := 0
	for _, item := range list {
		if item.N < n && item.N > best && len(item.Items) > 0 {
			best = item.N
		}
	}
	if best == 0 {
		return nil
	}
	return fillsFromAttempt(list, best)
}

func (a *App) getHomeworkTasksHandler(w http.ResponseWriter, r *http.Request) {
	user := a.homeworkAPIUser(w, r)
	if user == nil {
		return
	}
	askedStudent := strings.TrimSpace(r.URL.Query().Get("studentKey"))
	filter := normalizeEoschoolCurriculumStudentKey(askedStudent)
	dayFilter := strings.TrimSpace(r.URL.Query().Get("dayId"))
	sectionFilter := strings.TrimSpace(r.URL.Query().Get("sectionId"))
	students, err := a.listEoschoolCurriculumStudentsVisible(r.Context(), user)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	tasks := make([]map[string]any, 0)
	for _, student := range students {
		if askedStudent != "" && student.StudentKey != filter {
			continue
		}
		ownerID, found, err := a.resolveEoschoolCurriculumOwner(r.Context(), user, student.StudentKey)
		if err != nil || !found {
			continue
		}
		doc, found, err := a.eoschoolCurriculum.GetWithoutInks(r.Context(), ownerID, student.StudentKey)
		if err != nil || !found {
			continue
		}
		keys := map[string]struct{}{}
		for key := range doc.ActivityPhotoList {
			keys[key] = struct{}{}
		}
		for key := range doc.ActivityPhotos {
			keys[key] = struct{}{}
		}
		ordered := make([]string, 0, len(keys))
		for key := range keys {
			ordered = append(ordered, key)
		}
		sort.Strings(ordered)
		for _, key := range ordered {
			dayID, sectionID, ok := strings.Cut(key, ":")
			if !ok || !eoschoolCurriculumDayID.MatchString(dayID) || !eoschoolCurriculumSectionIDs[sectionID] {
				continue
			}
			if dayFilter != "" && dayID != dayFilter {
				continue
			}
			if sectionFilter != "" && sectionID != sectionFilter {
				continue
			}
			names := eoschoolActivityPhotoNames(doc, key)
			if len(names) == 0 {
				continue
			}
			planDay, _ := strconv.Atoi(strings.TrimPrefix(dayID, "d"))
			sheet, _ := pdf.ReviewSheetText(planDay, sectionID)
			photos := make([]map[string]string, 0, len(names))
			for _, name := range names {
				q := url.Values{}
				q.Set("studentKey", student.StudentKey)
				q.Set("dayId", dayID)
				q.Set("sectionId", sectionID)
				q.Set("name", name)
				photo := map[string]string{
					"name": name,
					"path": "/api/v1/homework/photo?" + q.Encode(),
				}
				if objectKey := classPhotoObjectKey(doc, name); objectKey != "" {
					photo["objectKey"] = objectKey
				}
				photos = append(photos, photo)
			}
			tasks = append(tasks, map[string]any{
				"studentKey": student.StudentKey,
				"dayId":      dayID,
				"planDay":    planDay,
				"sectionId":  sectionID,
				"questions":  pdf.SheetQuestions(sheet),
				"photos":     photos,
			})
		}
	}
	a.mustLogf(r, "homework.api.tasks", "n", len(tasks))
	writeJSON(w, http.StatusOK, map[string]any{"tasks": tasks})
}

func (a *App) getHomeworkPhotoHandler(w http.ResponseWriter, r *http.Request) {
	user := a.homeworkAPIUser(w, r)
	if user == nil {
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	dayID := strings.TrimSpace(r.URL.Query().Get("dayId"))
	sectionID := strings.TrimSpace(r.URL.Query().Get("sectionId"))
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if !validateEoschoolCurriculumSectionToggle(dayID, sectionID) || !validEoschoolActivityPhotoName(name) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	ownerID, found, err := a.resolveEoschoolCurriculumOwner(r.Context(), user, studentKey)
	if err != nil || !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	doc, found, err := a.eoschoolCurriculum.Get(r.Context(), ownerID, studentKey)
	if err != nil || !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	allowed := false
	for _, item := range eoschoolActivityPhotoNames(doc, eoschoolCurriculumSectionKey(dayID, sectionID)) {
		if item == name {
			allowed = true
			break
		}
	}
	if !allowed {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	body, err := a.readClassPhoto(r.Context(), ownerID, studentKey, dayID, sectionID, name, classPhotoObjectKey(doc, name))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			a.writeSafeError(w, r, http.StatusNotFound, "not_found")
			return
		}
		a.mustLogf(r, "homework.photo.get", "err", "s3_get_failed")
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	w.Header().Set("Content-Type", evidenceContentType(name))
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(body))
}

func (a *App) putHomeworkReviewHandler(w http.ResponseWriter, r *http.Request) {
	user := a.homeworkAPIUser(w, r)
	if user == nil {
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var body struct {
		StudentKey string       `json:"studentKey"`
		PlanDay    int          `json:"planDay"`
		Section    string       `json:"section"`
		Summary    string       `json:"summary"`
		Items      []reviewItem `json:"items"`
	}
	if err = json.Unmarshal(raw, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	section := strings.TrimSpace(body.Section)
	if body.PlanDay < 1 || body.PlanDay > 200 || !eoschoolCurriculumSectionIDs[section] {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, ok := pdf.ReviewSheetText(body.PlanDay, section); !ok {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	if a.rejectHomeworkLegacyWrite(w, r, body.PlanDay) {
		return
	}
	read, err := parseReviewRead(string(mustReviewJSON(body.Summary, body.Items)))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	ownerID, found, err := a.resolveEoschoolCurriculumOwner(r.Context(), user, studentKey)
	if err != nil || !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	a.writeHomeworkReview(w, r, user, ownerID, studentKey, body.PlanDay, section, read)
}

func (a *App) postHomeworkEvidenceHandler(w http.ResponseWriter, r *http.Request) {
	user := a.homeworkAPIUser(w, r)
	if user == nil {
		return
	}
	if a.curriculumMaterialsFS == nil || a.eoschoolCurriculum == nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, eoschoolCurriculumStudentMaxPhoto+1<<20)
	if err := r.ParseMultipartForm(eoschoolCurriculumStudentMaxPhoto + 1<<20); err != nil {
		a.writeSafeError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large")
		return
	}
	rawDay := strings.TrimSpace(r.FormValue("planDay"))
	if rawDay == "" {
		rawDay = strings.TrimSpace(r.FormValue("dayId"))
	}
	planDay, err := strconv.Atoi(strings.TrimPrefix(rawDay, "d"))
	section := strings.TrimSpace(r.FormValue("section"))
	if section == "" {
		section = strings.TrimSpace(r.FormValue("sectionId"))
	}
	if err != nil || planDay < 1 || planDay > 200 || !eoschoolCurriculumSectionIDs[section] {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if a.rejectHomeworkLegacyWrite(w, r, planDay) {
		return
	}
	dayID := fmt.Sprintf("d%d", planDay)
	studentKey := normalizeEoschoolCurriculumStudentKey(r.FormValue("studentKey"))
	ownerID, found, err := a.resolveEoschoolCurriculumOwner(r.Context(), user, studentKey)
	if err != nil || !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	file, header, err := r.FormFile("image")
	if err != nil {
		file, header, err = r.FormFile("photo")
	}
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	defer file.Close()
	if header != nil && strings.Contains(header.Filename, "..") {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, eoschoolCurriculumStudentMaxPhoto+1))
	if err != nil || int64(len(data)) > eoschoolCurriculumStudentMaxPhoto {
		a.writeSafeError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large")
		return
	}
	prepared, ext, prepErr := prepareClassEvidence(planDay, section, data)
	if prepErr != nil {
		status, code := mapEoschoolStudentPhotoErr(prepErr)
		a.writeSafeError(w, r, status, code)
		return
	}
	name := "p" + randomID(8) + ext
	key := eoschoolCurriculumSectionKey(dayID, section)
	head, names, found, err := a.eoschoolCurriculum.ActivityPhotoHead(r.Context(), ownerID, studentKey, key)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	if len(names) >= activityPhotoLimit(eoschoolCurriculumSectionKey(dayID, section)) {
		writeErr(w, r, http.StatusConflict, "conflict", "Esa materia ya tiene todas las evidencias que caben.")
		return
	}
	objectKey, err := a.putClassPhoto(r.Context(), ownerID, studentKey, dayID, section, name, head, prepared)
	if err != nil {
		a.mustLogf(r, "homework.evidence.put", "err", "write_failed")
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if err = a.eoschoolCurriculum.AppendActivityPhoto(r.Context(), ownerID, studentKey, key, name, objectKey, photoSlotValue(r.FormValue("slot"))); err != nil {
		_ = a.deleteClassPhoto(r.Context(), ownerID, studentKey, dayID, section, name, objectKey)
		if errors.Is(err, errEoschoolActivityPhotoLimit) {
			writeErr(w, r, http.StatusConflict, "conflict", "Esa materia ya tiene todas las evidencias que caben.")
			return
		}
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if key == day52IAKey && evidenceIsVideo(name) {
		_, _ = a.eoschoolCurriculum.UpdateStudent(r.Context(), ownerID, studentKey, func(row *EoschoolCurriculumProgressDoc) error {
			approveDay52IAVideo(row)
			return nil
		})
	}
	if key == day53IAKey && evidenceIsVideo(name) {
		_ = a.gradeDay53IA(r.Context(), ownerID, studentKey)
	}
	if key == day54IAKey && evidenceIsVideo(name) {
		_ = a.gradeDay54IA(r.Context(), ownerID, studentKey)
	}
	q := url.Values{}
	q.Set("studentKey", studentKey)
	q.Set("dayId", dayID)
	q.Set("sectionId", section)
	q.Set("name", name)
	a.auditEvent(r, "homework_evidence", "ok", user.ID)
	payload := map[string]any{
		"name": name,
		"path": "/api/v1/homework/photo?" + q.Encode(),
	}
	if objectKey != "" {
		payload["objectKey"] = objectKey
	}
	writeJSON(w, http.StatusOK, payload)
}

func validAttemptDrawingSVG(raw string) bool {
	if validHomeworkInkSVG(raw) && strings.Contains(strings.ToLower(raw), "<path") {
		return true
	}
	svg := strings.TrimSpace(raw)
	if svg == "" || len(svg) > homeworkInkMaxBytes {
		return false
	}
	lower := strings.ToLower(svg)
	if !strings.HasPrefix(lower, "<svg") || !strings.Contains(lower, "</svg>") {
		return false
	}
	head := lower
	if cut := strings.Index(lower, "base64,"); cut >= 0 {
		head = lower[:cut]
	}
	for _, bad := range []string{"<script", "javascript:", "onload=", "onerror=", "<foreignobject", "<iframe", "<use", "href=\"http", "href='http"} {
		if strings.Contains(head, bad) {
			return false
		}
	}
	return strings.Contains(head, "<image") && strings.Contains(head, "data:image/png;")
}

func (a *App) putHomeworkAttemptDrawingHandler(w http.ResponseWriter, r *http.Request) {
	user := a.homeworkAPIUser(w, r)
	if user == nil {
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var body struct {
		StudentKey string                    `json:"studentKey"`
		PlanDay    int                       `json:"planDay"`
		Section    string                    `json:"section"`
		Inks       []EoschoolHomeworkInkSnap `json:"inks"`
	}
	if err = json.Unmarshal(raw, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	section := strings.TrimSpace(body.Section)
	if body.PlanDay < 1 || body.PlanDay > 200 || !eoschoolCurriculumSectionIDs[section] || len(body.Inks) == 0 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if a.rejectHomeworkLegacyWrite(w, r, body.PlanDay) {
		return
	}
	seen := map[int]bool{}
	snaps := make([]EoschoolHomeworkInkSnap, 0, len(body.Inks))
	for _, ink := range body.Inks {
		if ink.Index < 1 || ink.Index > homeworkSheetCount(body.PlanDay, section) || seen[ink.Index] || !validAttemptDrawingSVG(ink.SVG) {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
		seen[ink.Index] = true
		snaps = append(snaps, EoschoolHomeworkInkSnap{Index: ink.Index, SVG: strings.TrimSpace(ink.SVG)})
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	ownerID, found, err := a.resolveEoschoolCurriculumOwner(r.Context(), user, studentKey)
	if err != nil || !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	key := eoschoolCurriculumSectionKey(fmt.Sprintf("d%d", body.PlanDay), section)
	savedN := 0
	if _, err = a.eoschoolCurriculum.UpdateStudent(r.Context(), ownerID, studentKey, func(row *EoschoolCurriculumProgressDoc) error {
		list := row.HomeworkAttempts[key]
		for i := range list {
			if list[i].N != 1 {
				continue
			}
			if len(list[i].Inks) > 0 {
				return errHomeworkDrawingKept
			}
			list[i].Inks = snaps
			row.HomeworkAttempts[key] = list
			savedN = len(snaps)
			return nil
		}
		return errHomeworkDrawingMissing
	}); err != nil {
		if errors.Is(err, errHomeworkDrawingKept) {
			writeErr(w, r, http.StatusConflict, "conflict", "El intento 1 ya tiene el dibujo.")
			return
		}
		if errors.Is(err, errHomeworkDrawingMissing) {
			writeErr(w, r, http.StatusNotFound, "not_found", "Primero hay que corregir el intento 1.")
			return
		}
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "homework_attempt_drawing", "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]any{"saved": savedN})
}

func mustReviewJSON(summary string, items []reviewItem) []byte {
	raw, err := json.Marshal(reviewRead{Summary: summary, Items: items})
	if err != nil {
		return []byte("{}")
	}
	return raw
}
