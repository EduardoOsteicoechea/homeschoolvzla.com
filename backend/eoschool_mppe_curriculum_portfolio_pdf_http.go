package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
	"github.com/gen2brain/webp"
	_ "image/png"
)

const (
	evidenceKindPortfolio    = "portfolio"
	evidenceKindSemesterWork = "semester-work"
	semesterWorkMaxImages    = 29
	semesterWorkPerSection   = 5
)

var evidenceSectionOrder = []string{"bib", "ide", "len", "mat", "cie", "eng", "ia"}

var evidenceSectionLabels = map[string]string{
	"bib": "Biblia",
	"ide": "Identidad",
	"len": "Lenguaje",
	"mat": "Matemáticas",
	"cie": "Ciencias",
	"eng": "Inglés",
	"ia":  "Informática",
}

var semesterWorkSections = map[string]bool{
	"bib": true,
	"len": true,
	"mat": true,
	"cie": true,
	"ide": true,
}

func (a *App) postEoschoolMPPECurriculumPortfolioPreviewHandler(w http.ResponseWriter, r *http.Request) {
	a.postEvidencePDF(w, r, evidenceKindPortfolio)
}

func (a *App) postEoschoolSemesterWorkPreviewHandler(w http.ResponseWriter, r *http.Request) {
	a.postEvidencePDF(w, r, evidenceKindSemesterWork)
}

func (a *App) postEvidencePDF(w http.ResponseWriter, r *http.Request, kind string) {
	if !a.validOrigin(r) || !a.validCSRF(r) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var body struct {
		StudentKey string `json:"studentKey"`
		Semester   int    `json:"semester"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || !validEoschoolSemester(body.Semester) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	progress, found, err := a.eoschoolCurriculum.Get(r.Context(), ownerID, studentKey)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if !found {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	blocks := a.evidenceBlocks(r.Context(), ownerID, progress, body.Semester, kind, user.Email)
	pdfBytes, err := pdf.BuildMPPEEvidencePDF(blocks)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	audit := "mppe_curriculum_portfolio_preview"
	if kind == evidenceKindSemesterWork {
		audit = "mppe_curriculum_semester_work_preview"
	}
	a.auditEvent(r, audit, "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"pdf_base64":     base64.StdEncoding.EncodeToString(pdfBytes),
		"page_width_mm":  pdf.EoschoolPageWidthMm,
		"page_height_mm": pdf.EoschoolPageHeightMm,
		"studentKey":     studentKey,
		"semester":       body.Semester,
	})
}

type evidencePhoto struct {
	day       int
	section   string
	name      string
	dayID     string
	folder    string
	caption   string
	objectKey string
}

func (a *App) evidenceBlocks(ctx context.Context, ownerID string, progress EoschoolCurriculumProgressDoc, semester int, kind, email string) []pdf.MPPEEvidenceBlock {
	student := progress.studentView()
	limit := 0
	if kind == evidenceKindSemesterWork {
		limit = semesterWorkPerSection
	}
	photos := a.collectActivityPhotos(progress, semester, kind, limit)
	if kind == evidenceKindSemesterWork && len(photos) > semesterWorkMaxImages {
		photos = photos[:semesterWorkMaxImages]
	}
	images := make([]pdf.MPPEEvidenceImage, 0, len(photos))
	for _, photo := range photos {
		jpegBytes := a.readMaterialJPEG(ctx, ownerID, progress.StudentKey, photo.dayID, photo.folder, photo.name, photo.objectKey)
		if len(jpegBytes) == 0 {
			continue
		}
		images = append(images, pdf.MPPEEvidenceImage{Caption: photo.caption, JPEG: jpegBytes})
	}
	if kind == evidenceKindSemesterWork {
		return []pdf.MPPEEvidenceBlock{{
			Title:  "Trabajo semestral",
			Lines:  semesterWorkCover(student, progress.StudentKey, email, semester, len(images)),
			Images: images,
		}}
	}
	blocks := []pdf.MPPEEvidenceBlock{{
		Title:  "Portafolio del estudiante",
		Lines:  portfolioCover(student, semester, len(images), outingsInSemester(progress, semester)),
		Images: images,
	}}
	outingLines, outingImages := a.outingBlock(ctx, ownerID, progress, semester)
	if len(outingLines) > 0 || len(outingImages) > 0 {
		blocks = append(blocks, pdf.MPPEEvidenceBlock{
			Title:  "Salidas",
			Lines:  outingLines,
			Images: outingImages,
		})
	}
	return blocks
}

func (a *App) collectActivityPhotos(doc EoschoolCurriculumProgressDoc, semester int, kind string, perSection int) []evidencePhoto {
	from, to := semesterDayRange(semester)
	keys := map[string]struct{}{}
	for key := range doc.ActivityPhotoList {
		keys[key] = struct{}{}
	}
	for key := range doc.ActivityPhotos {
		keys[key] = struct{}{}
	}
	learnings := map[int]map[string]string{}
	var photos []evidencePhoto
	for key := range keys {
		dayID, section, ok := strings.Cut(key, ":")
		if !ok || !eoschoolCurriculumSectionIDs[section] {
			continue
		}
		if kind == evidenceKindSemesterWork && !semesterWorkSections[section] {
			continue
		}
		day := planDayOf(dayID)
		if day < from || day > to {
			continue
		}
		for _, name := range eoschoolActivityPhotoNames(doc, key) {
			photos = append(photos, evidencePhoto{
				day: day, section: section, name: name, dayID: dayID, folder: section,
				caption:   activityCaption(day, section, learningLine(learnings, day, section)),
				objectKey: classPhotoObjectKey(doc, name),
			})
		}
	}
	sort.SliceStable(photos, func(i, j int) bool {
		if photos[i].day != photos[j].day {
			return photos[i].day < photos[j].day
		}
		if evidenceSectionRank(photos[i].section) != evidenceSectionRank(photos[j].section) {
			return evidenceSectionRank(photos[i].section) < evidenceSectionRank(photos[j].section)
		}
		return photos[i].name < photos[j].name
	})
	if perSection <= 0 {
		return photos
	}
	counts := map[string]int{}
	kept := make([]evidencePhoto, 0, len(photos))
	for _, photo := range photos {
		if counts[photo.section] >= perSection {
			continue
		}
		counts[photo.section]++
		kept = append(kept, photo)
	}
	return kept
}

func (a *App) outingBlock(ctx context.Context, ownerID string, doc EoschoolCurriculumProgressDoc, semester int) ([]string, []pdf.MPPEEvidenceImage) {
	var lines []string
	var images []pdf.MPPEEvidenceImage
	for _, row := range doc.Outings {
		if row.Semester != semester {
			continue
		}
		lines = append(lines,
			outingDate(row.Date)+" · "+strings.TrimSpace(row.Place)+" · "+strings.TrimSpace(row.Subject),
			strings.TrimSpace(row.Objective),
			strings.TrimSpace(row.Notes),
			"",
		)
		for _, shot := range []struct {
			kind    string
			caption string
			names   []string
		}{
			{"drawing", "Dibujo", row.Drawings},
			{"photo", "Foto", row.Photos},
		} {
			for _, name := range shot.names {
				if !validEoschoolActivityPhotoName(name) {
					continue
				}
				raw, readErr := a.readOutingImage(ctx, ownerID, doc.StudentKey, row.ID, shot.kind, name)
				if readErr != nil || len(raw) == 0 || int64(len(raw)) > eoschoolCurriculumStudentMaxPhoto {
					continue
				}
				jpegBytes, jpegErr := eoschoolMaterialBytesToJPEG(raw, "image/webp")
				if jpegErr != nil || len(jpegBytes) == 0 {
					continue
				}
				images = append(images, pdf.MPPEEvidenceImage{
					Caption: "Salida · " + outingDate(row.Date) + " · " + strings.TrimSpace(row.Place) + " · " + shot.caption + " · " + strings.TrimSpace(row.Objective),
					JPEG:    jpegBytes,
				})
			}
		}
	}
	return lines, images
}

func (a *App) readMaterialJPEG(ctx context.Context, ownerID, studentKey, dayID, sectionID, name, objectKey string) []byte {
	data, err := a.readClassPhoto(ctx, ownerID, studentKey, dayID, sectionID, name, objectKey)
	if err != nil || len(data) == 0 || int64(len(data)) > eoschoolCurriculumStudentMaxPhoto {
		return nil
	}
	jpegBytes, err := eoschoolMaterialBytesToJPEG(data, "image/webp")
	if err != nil {
		return nil
	}
	return jpegBytes
}

func portfolioCover(student EoschoolCurriculumStudent, semester, photos int, outings []EoschoolOuting) []string {
	lines := []string{
		student.DisplayName,
		studentMeta(student),
		semesterName(semester),
		countLine(photos, "foto de clase", "fotos de clase"),
		countLine(len(outings), "salida", "salidas"),
	}
	if photos == 0 {
		lines = append(lines, "Todavía no hay fotos cargadas para este semestre.")
	}
	return compactLines(lines)
}

func semesterWorkCover(student EoschoolCurriculumStudent, studentKey, email string, semester, photos int) []string {
	lines := []string{
		student.DisplayName,
		semesterName(semester) + " · " + strings.TrimSpace(student.Grade),
		"Id: " + studentKey,
	}
	if email = strings.TrimSpace(email); email != "" {
		lines = append(lines, "Correo: "+email)
	}
	lines = append(lines,
		"Fecha: "+time.Now().Format("02/01/2006"),
		countLine(photos, "foto", "fotos"),
	)
	if photos == 0 {
		lines = append(lines, "Todavía no hay fotos cargadas para este semestre.")
	}
	return compactLines(lines)
}

func studentMeta(student EoschoolCurriculumStudent) string {
	grade := strings.TrimSpace(student.Grade)
	if student.Age > 0 && grade != "" {
		return strconv.Itoa(student.Age) + " años · " + grade
	}
	if student.Age > 0 {
		return strconv.Itoa(student.Age) + " años"
	}
	return grade
}

func semesterName(semester int) string {
	if semester == 2 {
		return "2.º semestre"
	}
	return "1.er semestre"
}

func countLine(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func compactLines(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func outingsInSemester(doc EoschoolCurriculumProgressDoc, semester int) []EoschoolOuting {
	out := make([]EoschoolOuting, 0)
	for _, row := range doc.Outings {
		if row.Semester == semester {
			out = append(out, row)
		}
	}
	return out
}

func semesterDayRange(semester int) (int, int) {
	if semester == 2 {
		return 101, mppeCurriculumProgramDayCount
	}
	return 1, 100
}

func planDayOf(dayID string) int {
	if len(dayID) < 2 || dayID[0] != 'd' {
		return 0
	}
	n, err := strconv.Atoi(dayID[1:])
	if err != nil || n < 1 || n > mppeCurriculumProgramDayCount {
		return 0
	}
	return n
}

func evidenceSectionRank(id string) int {
	for i, section := range evidenceSectionOrder {
		if section == id {
			return i
		}
	}
	return len(evidenceSectionOrder)
}

func activityCaption(day int, section, learning string) string {
	label := evidenceSectionLabels[section]
	if label == "" {
		label = section
	}
	caption := "Día " + strconv.Itoa(day) + " · " + label
	if learning = strings.TrimSpace(learning); learning != "" {
		caption += " · " + learning
	}
	return caption
}

func learningLine(cache map[int]map[string]string, day int, section string) string {
	loaded, ok := cache[day]
	if !ok {
		loaded = dayLearnings(day)
		cache[day] = loaded
	}
	return loaded[section]
}

func dayLearnings(day int) map[string]string {
	out := map[string]string{}
	raw, err := loadMPPEDaySheetBytes(day)
	if err != nil {
		return out
	}
	sheet, err := parseMPPECurriculumDaySheet(raw)
	if err != nil {
		return out
	}
	for _, section := range sheet.Sections {
		text := strings.TrimSpace(section.Learning)
		if text == "" {
			text = strings.TrimSpace(section.Objective)
		}
		out[section.ID] = strings.Join(strings.Fields(text), " ")
	}
	return out
}

func eoschoolMaterialBytesToJPEG(data []byte, contentType string) ([]byte, error) {
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if strings.Contains(ct, "jpeg") || strings.Contains(ct, "jpg") || (len(data) > 2 && data[0] == 0xff && data[1] == 0xd8) {
		return data, nil
	}
	var img image.Image
	var err error
	if strings.Contains(ct, "webp") || (len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP") {
		img, err = webp.Decode(bytes.NewReader(data))
	} else {
		img, _, err = image.Decode(bytes.NewReader(data))
	}
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func outingDate(raw string) string {
	if len(raw) == 10 && raw[4] == '-' && raw[7] == '-' {
		return raw[8:10] + "/" + raw[5:7] + "/" + raw[0:4]
	}
	return strings.TrimSpace(raw)
}
