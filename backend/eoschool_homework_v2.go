package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	colHomeworkV2Sheets      = "eoschool_homework_v2_sheets"
	colHomeworkV2Assign      = "eoschool_homework_v2_assign"
	colHomeworkV2Items       = "eoschool_homework_v2_items"
	colHomeworkV2Devices     = "eoschool_homework_v2_devices"
	colHomeworkV2DevFrags    = "eoschool_homework_v2_device_frags"
	colMarketplaceTutors     = "eoschool_marketplace_tutors"
	colMarketplaceOffers     = "eoschool_marketplace_offers"
	colMarketplaceNotes      = "eoschool_marketplace_messages"
	colMarketplaceReqs       = "eoschool_marketplace_requests"
	colCreditsWallet         = "eoschool_credits_wallet"
	colCreditsLedger         = "eoschool_credits_ledger"
	homeworkV2FromDay        = 56
	homeworkV2CreatorFromDay = 59
	homeworkV2PageW          = 279.4
	homeworkV2PageH          = 215.9
	homeworkV2Margin         = 6.0
	homeworkV2Row            = 3.0
	homeworkV2Gap            = 1.0
	homeworkV2Line           = 6.0
	homeworkV2LinePad        = 1.5
	homeworkV2LatticeLines   = "lines"
	homeworkV2HeaderY        = 6.0
	homeworkV2BlankTop       = 10.0
	homeworkV2ContentY       = 14.0
	homeworkV2InkMax         = 2_000_000
	homeworkV2SheetMax       = 8 << 20
	homeworkV2PlatformMin    = 1
	homeworkV2AuthorGain     = 1
)

var homeworkV2ItemID = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
var homeworkV2DeviceID = regexp.MustCompile(`^[a-z0-9]{8,32}$`)
var homeworkV2IndexOnce sync.Once

var homeworkV2ServiceKeys = []string{
	"clases", "guardar", "audio", "dictado", "comparacion", "chat",
	"revision", "portafolio", "trabajoSemestral", "progreso", "xray",
}

type homeworkV2Meta struct {
	Key   string `json:"key" bson:"key"`
	Value string `json:"value" bson:"value"`
}

type homeworkV2Item struct {
	ID           string           `json:"id" bson:"id"`
	Kind         string           `json:"kind" bson:"kind"`
	Sheet        int              `json:"sheet" bson:"sheet"`
	X            float64          `json:"x" bson:"x"`
	Y            float64          `json:"y" bson:"y"`
	W            float64          `json:"w" bson:"w"`
	H            float64          `json:"h" bson:"h"`
	Text         string           `json:"text,omitempty" bson:"text,omitempty"`
	SVG          string           `json:"svg,omitempty" bson:"svg,omitempty"`
	PairID       string           `json:"pairId,omitempty" bson:"pair_id,omitempty"`
	PromptH      float64          `json:"promptH,omitempty" bson:"prompt_h,omitempty"`
	Image        string           `json:"image,omitempty" bson:"image,omitempty"`
	Read         bool             `json:"read,omitempty" bson:"read,omitempty"`
	Section      string           `json:"section,omitempty" bson:"section,omitempty"`
	PlanDay      int              `json:"planDay,omitempty" bson:"plan_day,omitempty"`
	QuestionType string           `json:"questionType,omitempty" bson:"question_type,omitempty"`
	Objective    string           `json:"objective,omitempty" bson:"objective,omitempty"`
	Hint         string           `json:"hint,omitempty" bson:"hint,omitempty"`
	Frame        string           `json:"frame,omitempty" bson:"frame,omitempty"`
	Meta         []homeworkV2Meta `json:"meta,omitempty" bson:"meta,omitempty"`
}

type homeworkV2SheetDoc struct {
	ID        string           `json:"id" bson:"_id"`
	AuthorID  string           `json:"authorId" bson:"author_id"`
	Author    string           `json:"author" bson:"author"`
	Title     string           `json:"title" bson:"title"`
	Level     string           `json:"level" bson:"level"`
	Section   string           `json:"section" bson:"section"`
	PlanDay   int              `json:"planDay,omitempty" bson:"plan_day,omitempty"`
	Published bool             `json:"published" bson:"published"`
	Uses      int              `json:"uses" bson:"uses"`
	Rev       int              `json:"rev" bson:"rev"`
	Sheets    []homeworkV2Page `json:"sheets" bson:"sheets"`
	Items     []homeworkV2Item `json:"items" bson:"items"`
	UpdatedAt time.Time        `json:"updatedAt" bson:"updated_at"`
}

type homeworkV2Page struct {
	Index   int    `json:"index" bson:"index"`
	Kind    string `json:"kind" bson:"kind"`
	Header  string `json:"header" bson:"header"`
	Lattice string `json:"lattice,omitempty" bson:"lattice,omitempty"`
}

func homeworkV2Lattice(section, lattice string) string {
	if lattice == "grid" || lattice == "rows" || lattice == homeworkV2LatticeLines {
		return lattice
	}
	if section == "mat" {
		return "grid"
	}
	return "rows"
}

func homeworkV2LinesSubject(section string) bool {
	return section != "" && section != "mat" && section != sectionIMI && section != sectionBlender
}

func homeworkV2LinesDay(planDay int, section string) bool {
	if !homeworkV2LinesSubject(section) {
		return false
	}
	if planDay == 59 || planDay == 60 {
		return section == "bib"
	}
	return planDay >= 61
}

func homeworkV2LinesOpenDay(planDay int, section string) bool {
	if planDay == 60 && section == "bib" {
		return true
	}
	return planDay >= 61 && homeworkV2LinesSubject(section)
}

func homeworkV2DocLines(doc *homeworkV2SheetDoc) bool {
	if doc == nil {
		return false
	}
	for _, page := range doc.Sheets {
		if page.Lattice == homeworkV2LatticeLines && page.Kind != pdf.HomeworkKindEvidence {
			return true
		}
	}
	return false
}

func homeworkV2SheetHasLines(sheet homeworkV2SheetDoc) bool {
	return homeworkV2DocLines(&sheet)
}

func homeworkV2DocRow(doc *homeworkV2SheetDoc) float64 {
	if homeworkV2DocLines(doc) {
		return homeworkV2Line
	}
	return homeworkV2Row
}

func homeworkV2DocGap(doc *homeworkV2SheetDoc) float64 {
	if homeworkV2DocLines(doc) {
		return 0
	}
	return homeworkV2Gap
}

func homeworkV2DocStep(doc *homeworkV2SheetDoc) float64 {
	return homeworkV2DocRow(doc) + homeworkV2DocGap(doc)
}

func homeworkV2DocBlockH(doc *homeworkV2SheetDoc, rows int) float64 {
	if rows < 1 {
		rows = 1
	}
	if homeworkV2DocLines(doc) {
		return float64(rows) * homeworkV2Line
	}
	return homeworkV2BlockH(rows)
}

type homeworkV2AssignDoc struct {
	ID         string    `json:"id" bson:"_id"`
	OwnerID    string    `json:"ownerId" bson:"owner_id"`
	StudentKey string    `json:"studentKey" bson:"student_key"`
	Level      string    `json:"level" bson:"level"`
	PlanDay    int       `json:"planDay" bson:"plan_day"`
	Section    string    `json:"section" bson:"section"`
	SheetID    string    `json:"sheetId" bson:"sheet_id"`
	UpdatedAt  time.Time `json:"updatedAt" bson:"updated_at"`
}

type homeworkV2WorkDoc struct {
	ID                string                  `json:"id" bson:"_id"`
	OwnerID           string                  `json:"ownerId" bson:"owner_id"`
	StudentKey        string                  `json:"studentKey" bson:"student_key"`
	PlanDay           int                     `json:"planDay" bson:"plan_day"`
	Section           string                  `json:"section" bson:"section"`
	Sheet             int                     `json:"sheet" bson:"sheet"`
	ItemID            string                  `json:"itemId" bson:"item_id"`
	Kind              string                  `json:"kind" bson:"kind"`
	PairID            string                  `json:"pairId,omitempty" bson:"pair_id,omitempty"`
	X                 float64                 `json:"x" bson:"x"`
	Y                 float64                 `json:"y" bson:"y"`
	W                 float64                 `json:"w" bson:"w"`
	H                 float64                 `json:"h" bson:"h"`
	SVG               string                  `json:"svg,omitempty" bson:"svg,omitempty"`
	PhotoKey          string                  `json:"photoKey,omitempty" bson:"photo_key,omitempty"`
	Rev               int                     `json:"rev" bson:"rev"`
	Score             *int                    `json:"score" bson:"score,omitempty"`
	ContentScore      *int                    `json:"contentScore" bson:"content_score,omitempty"`
	Correct           *bool                   `json:"correct" bson:"correct,omitempty"`
	Narration         string                  `json:"narration,omitempty" bson:"narration,omitempty"`
	Reasoning         string                  `json:"reasoning,omitempty" bson:"reasoning,omitempty"`
	Answer            string                  `json:"answer,omitempty" bson:"answer,omitempty"`
	Writing           []string                `json:"writing,omitempty" bson:"writing,omitempty"`
	WritingScore      *int                    `json:"writingScore" bson:"writing_score,omitempty"`
	ReviewedAt        time.Time               `json:"reviewedAt,omitempty" bson:"reviewed_at,omitempty"`
	RebuttalSVG       string                  `json:"rebuttalSvg,omitempty" bson:"rebuttal_svg,omitempty"`
	RebuttalLogical   *bool                   `json:"rebuttalLogical,omitempty" bson:"rebuttal_logical,omitempty"`
	RebuttalNarration string                  `json:"rebuttalNarration,omitempty" bson:"rebuttal_narration,omitempty"`
	RebuttalReasoning string                  `json:"rebuttalReasoning,omitempty" bson:"rebuttal_reasoning,omitempty"`
	RebuttalAt        time.Time               `json:"rebuttalAt,omitempty" bson:"rebuttal_at,omitempty"`
	RebuttalPhotoKeys []string                `json:"rebuttalPhotoKeys,omitempty" bson:"rebuttal_photo_keys,omitempty"`
	Rebuttals         []homeworkV2RebuttalDoc `json:"rebuttals,omitempty" bson:"rebuttals,omitempty"`
	UpdatedAt         time.Time               `json:"updatedAt" bson:"updated_at"`
}

type homeworkV2RebuttalDoc struct {
	Target    string    `json:"target" bson:"target"`
	Index     int       `json:"index" bson:"index"`
	ErrorText string    `json:"errorText,omitempty" bson:"error_text,omitempty"`
	SVG       string    `json:"svg,omitempty" bson:"svg,omitempty"`
	Logical   *bool     `json:"logical,omitempty" bson:"logical,omitempty"`
	Narration string    `json:"narration,omitempty" bson:"narration,omitempty"`
	Reasoning string    `json:"reasoning,omitempty" bson:"reasoning,omitempty"`
	At        time.Time `json:"at,omitempty" bson:"at,omitempty"`
	PhotoKeys []string  `json:"photoKeys,omitempty" bson:"photo_keys,omitempty"`
}

func (a *App) homeworkV2Sheets() *mongo.Collection  { return a.db.Collection(colHomeworkV2Sheets) }
func (a *App) homeworkV2Assign() *mongo.Collection  { return a.db.Collection(colHomeworkV2Assign) }
func (a *App) homeworkV2Items() *mongo.Collection   { return a.db.Collection(colHomeworkV2Items) }
func (a *App) homeworkV2Devices() *mongo.Collection { return a.db.Collection(colHomeworkV2Devices) }
func (a *App) homeworkV2DevFrags() *mongo.Collection {
	return a.db.Collection(colHomeworkV2DevFrags)
}
func (a *App) marketplaceTutors() *mongo.Collection { return a.db.Collection(colMarketplaceTutors) }
func (a *App) marketplaceOffers() *mongo.Collection { return a.db.Collection(colMarketplaceOffers) }
func (a *App) marketplaceNotes() *mongo.Collection  { return a.db.Collection(colMarketplaceNotes) }
func (a *App) marketplaceReqs() *mongo.Collection   { return a.db.Collection(colMarketplaceReqs) }
func (a *App) creditsWallet() *mongo.Collection     { return a.db.Collection(colCreditsWallet) }
func (a *App) creditsLedger() *mongo.Collection     { return a.db.Collection(colCreditsLedger) }

func (a *App) ensureHomeworkV2Indexes(ctx context.Context) {
	homeworkV2IndexOnce.Do(func() {
		_, _ = a.homeworkV2Assign().Indexes().CreateOne(ctx, mongo.IndexModel{
			Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "student_key", Value: 1}, {Key: "plan_day", Value: 1}, {Key: "section", Value: 1}},
			Options: options.Index().SetUnique(true),
		})
		_, _ = a.homeworkV2Items().Indexes().CreateOne(ctx, mongo.IndexModel{
			Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "student_key", Value: 1}, {Key: "plan_day", Value: 1}, {Key: "section", Value: 1}, {Key: "sheet", Value: 1}, {Key: "item_id", Value: 1}},
			Options: options.Index().SetUnique(true),
		})
		_, _ = a.homeworkV2Sheets().Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "author_id", Value: 1}, {Key: "published", Value: 1}}})
		_, _ = a.homeworkV2Devices().Indexes().CreateOne(ctx, mongo.IndexModel{
			Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "student_key", Value: 1}, {Key: "plan_day", Value: 1}, {Key: "section", Value: 1}, {Key: "device_id", Value: 1}},
			Options: options.Index().SetUnique(true),
		})
		_, _ = a.homeworkV2DevFrags().Indexes().CreateOne(ctx, mongo.IndexModel{
			Keys:    bson.D{{Key: "owner_id", Value: 1}, {Key: "student_key", Value: 1}, {Key: "plan_day", Value: 1}, {Key: "section", Value: 1}, {Key: "device_id", Value: 1}, {Key: "fragment_id", Value: 1}},
			Options: options.Index().SetUnique(true),
		})
	})
}

func (a *App) requireV2User(w http.ResponseWriter, r *http.Request) *User {
	user := a.sessionUser(r)
	if user == nil {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return nil
	}
	return user
}

func canCreateHomeworkV2(user *User) bool {
	return user != nil
}

func homeworkV2AssignID(owner, student string, day int, section string) string {
	return strings.Join([]string{owner, student, strconv.Itoa(day), section}, "|")
}

func homeworkV2WorkID(owner, student string, day int, section string, sheet int, itemID string) string {
	return strings.Join([]string{owner, student, strconv.Itoa(day), section, strconv.Itoa(sheet), itemID}, "|")
}

func classV2ObjectKey(userID, studentKey, grade, section string, year, planDay, attempt, page int) (string, error) {
	base, err := classObjectKey(userID, studentKey, grade, section, year, planDay, attempt, page)
	if err != nil {
		return "", err
	}
	key := strings.TrimSuffix(base, ".webp") + "_v2.webp"
	if !validS3ObjectKey(key) {
		return "", fmt.Errorf("invalid class key")
	}
	return key, nil
}

func homeworkV2Header(planDay int, section string, sheet int) string {
	level, week, date, ok := "3er", (planDay-1)/5+1, "", false
	if lv, wk, dt, hit := pdfLatticeMeta(planDay); hit {
		level, week, date, ok = lv, wk, dt, true
	}
	if !ok {
		date = time.Now().UTC().Format("2006-01-02")
	}
	return fmt.Sprintf("%s.%d.%d.%s.%d.1.%s", level, week, planDay, section, sheet, date)
}

func pdfLatticeMeta(planDay int) (string, int, string, bool) {
	raw, err := loadMPPEDaySheetBytes(planDay)
	if err != nil {
		return "", 0, "", false
	}
	var sheet struct {
		Week         int    `json:"week"`
		Grade        string `json:"grade"`
		CalendarDate string `json:"calendarDate"`
	}
	if json.Unmarshal(raw, &sheet) != nil {
		return "", 0, "", false
	}
	level := "3er"
	if strings.Contains(sheet.Grade, "1") {
		level = "1er"
	} else if strings.Contains(sheet.Grade, "2") {
		level = "2do"
	}
	week := sheet.Week
	if week < 1 {
		week = (planDay-1)/5 + 1
	}
	return level, week, sheet.CalendarDate, sheet.CalendarDate != ""
}

func clampHomeworkV2Box(item *homeworkV2Item) bool {
	if item.W < 4 || item.H < 3 {
		return false
	}
	if item.X < homeworkV2Margin-0.05 || item.Y < homeworkV2ContentY-0.05 {
		return false
	}
	if item.X+item.W > homeworkV2PageW-homeworkV2Margin+0.05 {
		return false
	}
	if item.Y+item.H > homeworkV2PageH-homeworkV2Margin+0.05 {
		return false
	}
	if item.Y < homeworkV2ContentY {
		item.Y = homeworkV2ContentY
	}
	return true
}

func homeworkV2KindOK(kind string) bool {
	switch kind {
	case "titulo", "parrafo", "pregunta", "respuesta", "imagen", "dictado", "dictado-respuesta", "mat", "mat-respuesta", "foto", "blanco", "unidad", "tabla", "multiplicacion", "division", "redondeo", "iframe":
		return true
	default:
		return false
	}
}

func generateHomeworkV2(planDay int, section string) (homeworkV2SheetDoc, error) {
	var out homeworkV2SheetDoc
	if section == sectionIMI {
		return generateIMIClass(planDay)
	}
	if section == sectionBlender {
		return generateBlenderClass(planDay)
	}
	if planDay < homeworkV2FromDay || planDay > 200 || !eoschoolCurriculumSectionIDs[section] {
		return out, fmt.Errorf("day")
	}
	pages, ok := pdf.HomeworkSectionPages(planDay, section)
	if !ok || len(pages) == 0 {
		return out, fmt.Errorf("sheet")
	}
	text, _ := pdf.ReviewSheetText(planDay, section)
	dictates := homeworkV2DictationBlocks(text)
	prompts := map[string]string{}
	if targets, found := pdf.HomeworkPracticeTargets(planDay, section); found {
		for _, target := range targets {
			prompts[target.ID] = target.Prompt
		}
	}
	out.Title = homeworkV2Title(text, planDay, section)
	out.Level = "3er grado"
	out.Section = section
	out.PlanDay = planDay
	seq := 0
	nextID := func(prefix string) string {
		seq++
		return prefix + strconv.Itoa(seq)
	}
	dictUsed := 0
	for i, page := range pages {
		sheet := i + 1
		kind := page.Kind
		if kind == "" {
			kind = pdf.HomeworkKindClass
		}
		out.Sheets = append(out.Sheets, homeworkV2Page{Index: sheet, Kind: kind, Header: homeworkV2Header(planDay, section, sheet), Lattice: homeworkV2Lattice(section, "")})
		if homeworkV2PageHasDictate(page) {
			body := ""
			if dictUsed < len(dictates) {
				body = dictates[dictUsed]
				dictUsed++
			}
			out.Items = append(out.Items, homeworkV2DictationItems(sheet, body, nextID)...)
			continue
		}
		for _, unit := range page.Units {
			if section == "mat" && (unit.Kind == "grid" || unit.Kind == "code") {
				continue
			}
			if len(page.Regions) > 0 && section != "mat" && (unit.Kind == "question" || unit.Kind == "answer" || unit.Kind == "code") {
				continue
			}
			item := homeworkV2Item{
				ID: unit.ID, Kind: "unidad", Sheet: sheet,
				X: unit.X, Y: unit.Y, W: unit.W, H: unit.H,
				Text: unit.Text, SVG: unit.SVG, Read: true, Section: section, PlanDay: planDay,
			}
			if planDay >= homeworkV2CreatorFromDay && section != "mat" {
				item.Kind = homeworkV2CreatorKind(unit.Kind, unit.ID)
				if item.Kind == "titulo" || item.Kind == "parrafo" {
					item.SVG = ""
				}
			}
			if item.ID == "" || !homeworkV2ItemID.MatchString(item.ID) {
				item.ID = nextID("u")
			}
			if item.W < 4 || item.H < 3 {
				continue
			}
			if item.Y < homeworkV2ContentY {
				continue
			}
			homeworkV2SnapItem(&item, section == "mat")
			out.Items = append(out.Items, item)
		}
		for _, region := range page.Regions {
			promptH := region.PromptH
			if region.Exercise != "" {
				promptH = region.H
			} else {
				if promptH < 3 {
					promptH = region.H * 0.35
				}
				if promptH > region.H-3 {
					promptH = region.H * 0.4
				}
			}
			qid := region.ID
			if qid == "" || !homeworkV2ItemID.MatchString(qid) {
				qid = nextID("q")
			}
			aid := qid + "-r"
			promptText := homeworkV2RegionPrompt(region, prompts)
			if region.Exercise == "" {
				promptH = homeworkV2BlockH(homeworkV2PromptRows(promptText, region.W, planDay))
			} else {
				promptH = homeworkV2ModuleH(promptH)
			}
			promptY := homeworkV2SnapY(region.Y)
			promptX, promptW := region.X, region.W
			if region.Exercise != "" {
				promptX, promptY, promptW, promptH = pdf.MathPromptBox(region)
				promptX = homeworkV2SnapGrid(promptX)
				promptY = homeworkV2SnapGrid(promptY)
				promptW = homeworkV2SnapGridSize(promptW)
				promptH = homeworkV2SnapGridSize(promptH)
			}
			prompt := homeworkV2Item{
				ID: qid, Kind: "pregunta", Sheet: sheet,
				X: promptX, Y: promptY, W: promptW, H: promptH,
				PromptH: promptH, PairID: aid, Read: true, Section: section, PlanDay: planDay,
				Text: promptText,
			}
			if meta, ok := pdf.ReviewAnswerMetaFor(planDay, section, prompt.Text); ok {
				if kind := strings.TrimSpace(meta.Kind); kind != "" {
					prompt.QuestionType = kind
				}
				if expected := strings.TrimSpace(meta.Expected); expected != "" {
					prompt.Hint = expected
				}
				if example := strings.TrimSpace(meta.Example); example != "" {
					prompt.Meta = append(prompt.Meta, homeworkV2Meta{Key: "example", Value: example})
				}
				if cites := pdf.ReviewAnswerCitations(meta); len(cites) > 0 {
					prompt.Meta = append(prompt.Meta, homeworkV2Meta{Key: "citations", Value: strings.Join(cites, " | ")})
				}
			}
			if region.Exercise != "" {
				prompt.Kind = "mat"
			}
			inkX, inkY, inkW, inkH := region.InkX, region.InkY, region.InkW, region.InkH
			if inkW < 4 || inkH < 3 {
				inkX, inkY, inkW, inkH = region.X, region.Y+promptH, region.W, region.H-promptH
			}
			if region.Exercise == "" {
				inkX, inkW = region.X, region.W
				inkH = homeworkV2BlockH(homeworkV2AnswerRows(prompt.QuestionType, prompt.Hint, prompt.Text, region.W))
				inkY = prompt.Y + prompt.H + homeworkV2Gap
			} else {
				inkX, inkY, inkW, inkH = pdf.MathAnswerBox(region)
				inkX = homeworkV2SnapGrid(inkX)
				inkY = homeworkV2SnapGrid(inkY)
				inkW = homeworkV2SnapGridSize(inkW)
				inkH = homeworkV2SnapGridSize(inkH)
				prompt.SVG = pdf.MathFragmentSVG(region, false)
			}
			answer := homeworkV2Item{
				ID: aid, Kind: "respuesta", Sheet: sheet,
				X: inkX, Y: inkY, W: inkW, H: inkH,
				PairID: qid, Section: section, PlanDay: planDay,
			}
			if region.Exercise == "" {
				prompt.H = prompt.PromptH + homeworkV2Gap + answer.H
			}
			if region.Exercise != "" {
				answer.Kind = "mat-respuesta"
				answer.SVG = pdf.MathFragmentSVG(region, true)
				answer.Text = region.Exercise
			}
			floor := homeworkV2ContentY
			if region.Exercise != "" {
				floor = 12
			}
			if prompt.Y >= floor {
				out.Items = append(out.Items, prompt)
			}
			if answer.Y >= floor && answer.H >= 3 {
				out.Items = append(out.Items, answer)
			}
		}
	}
	if planDay >= homeworkV2CreatorFromDay {
		homeworkV2CreatorPlace(&out)
	} else {
		homeworkV2FlowRows(&out)
	}
	photoSheet := len(out.Sheets) + 1
	out.Sheets = append(out.Sheets, homeworkV2Page{Index: photoSheet, Kind: pdf.HomeworkKindEvidence, Header: homeworkV2Header(planDay, section, photoSheet), Lattice: homeworkV2Lattice(section, "")})
	out.Items = append(out.Items, homeworkV2PhotoItems(photoSheet, section, planDay)...)
	homeworkV2KeepEvidenceLast(&out)
	if err := homeworkV2BibleReadingOK(planDay, section, out); err != nil {
		return homeworkV2SheetDoc{}, err
	}
	return out, nil
}

func generateHomeworkV2LinesLevel(planDay int, section, grade string) (homeworkV2SheetDoc, error) {
	var out homeworkV2SheetDoc
	if !homeworkV2LinesDay(planDay, section) {
		return out, fmt.Errorf("lines")
	}
	out, err := generateHomeworkV2Level(planDay, section, grade)
	if err != nil {
		return out, err
	}
	if !homeworkV2SheetHasLines(out) {
		homeworkV2ApplyLines(&out)
	}
	return out, nil
}

func homeworkV2ApplyLines(doc *homeworkV2SheetDoc) {
	if doc == nil || !homeworkV2LinesDay(doc.PlanDay, doc.Section) || homeworkV2DocLines(doc) {
		return
	}
	for i := range doc.Sheets {
		if doc.Sheets[i].Kind == pdf.HomeworkKindEvidence {
			continue
		}
		doc.Sheets[i].Lattice = homeworkV2LatticeLines
	}
	for i := range doc.Items {
		item := &doc.Items[i]
		if item.Kind == "foto" || item.Kind == "mat" || item.Kind == "mat-respuesta" {
			continue
		}
		if item.Kind == "pregunta" && item.PromptH > 0 {
			item.PromptH = float64(homeworkV2Rows(item.PromptH)) * homeworkV2Line
		}
		if item.H > 0 {
			item.H = float64(homeworkV2Rows(item.H)) * homeworkV2Line
		}
	}
	homeworkV2CreatorPlace(doc)
	homeworkV2KeepEvidenceLast(doc)
}

func homeworkV2SnapY(y float64) float64 {
	step := homeworkV2Row + homeworkV2Gap
	n := math.Round((y - homeworkV2Margin) / step)
	if n < 0 {
		n = 0
	}
	return homeworkV2Margin + n*step
}

func homeworkV2SnapGrid(n float64) float64 {
	i := math.Round((n - homeworkV2Margin) / homeworkV2Row)
	if i < 0 {
		i = 0
	}
	return homeworkV2Margin + i*homeworkV2Row
}

func homeworkV2SnapGridSize(n float64) float64 {
	size := math.Round(n/homeworkV2Row) * homeworkV2Row
	if size < homeworkV2Row {
		return homeworkV2Row
	}
	return size
}

func homeworkV2SnapItem(item *homeworkV2Item, grid bool) {
	if grid {
		item.X = homeworkV2SnapGrid(item.X)
		item.Y = homeworkV2SnapGrid(item.Y)
		item.W = homeworkV2SnapGridSize(item.W)
		item.H = homeworkV2SnapGridSize(item.H)
		return
	}
	item.Y = homeworkV2SnapY(item.Y)
	item.H = homeworkV2ModuleH(item.H)
}

func homeworkV2Rows(h float64) int {
	n := int(math.Round((h + homeworkV2Gap) / (homeworkV2Row + homeworkV2Gap)))
	if n < 1 {
		return 1
	}
	return n
}

func homeworkV2BlockH(rows int) float64 {
	if rows < 1 {
		rows = 1
	}
	return float64(rows)*homeworkV2Row + float64(rows-1)*homeworkV2Gap
}

func homeworkV2ModuleH(h float64) float64 {
	return homeworkV2BlockH(homeworkV2Rows(h))
}

func homeworkV2WordCount(text string) int {
	return len(strings.Fields(text))
}

func homeworkV2WordsPerLine(width, mmPerWord float64) int {
	n := int(width / mmPerWord)
	if n < 1 {
		return 1
	}
	return n
}

func homeworkV2PromptRows(text string, width float64, planDay int) int {
	rows := pdf.UnitTextRows(text, width)
	if planDay < homeworkV2CreatorFromDay {
		rows++
	}
	if rows < 1 {
		return 1
	}
	return rows
}

func homeworkV2FitPrompt(item *homeworkV2Item, width float64) {
	homeworkV2FitPromptDoc(nil, item, width)
}

func homeworkV2FitPromptDoc(doc *homeworkV2SheetDoc, item *homeworkV2Item, width float64) {
	if item == nil || item.Kind != "pregunta" || width < 4 {
		return
	}
	item.W = width
	rows := homeworkV2PromptRows(item.Text, width, item.PlanDay)
	if homeworkV2DocLines(doc) {
		rows = pdf.UnitTextRowsFull(item.Text, width)
	}
	item.PromptH = homeworkV2DocBlockH(doc, rows)
}

func homeworkV2FitLinesText(doc *homeworkV2SheetDoc, item *homeworkV2Item, width float64) {
	if item == nil || !homeworkV2DocLines(doc) || width < 4 {
		return
	}
	if item.Kind != "parrafo" && item.Kind != "titulo" {
		return
	}
	item.W = width
	rows := pdf.UnitTextRowsLines(item.Text, width, item.Kind == "titulo")
	item.H = homeworkV2DocBlockH(doc, rows)
}

func homeworkV2AnswerRows(kind, expected, prompt string, width float64) int {
	text := strings.TrimSpace(expected)
	if text == "" {
		text = strings.TrimSpace(prompt)
	}
	words := homeworkV2WordCount(text)
	per := homeworkV2WordsPerLine(width, 12)
	rows := 1
	if words > 0 {
		rows = (words + per - 1) / per
	}
	switch kind {
	case "si-no", "palabra", "eleccion":
		if rows < 1 {
			rows = 1
		}
	case "frase-corta", "recomendacion", "evidencia":
		if rows < 2 {
			rows = 2
		}
	default:
		if rows < 2 {
			rows = 2
		}
	}
	rows += 2
	if rows < 6 {
		rows = 6
	}
	if rows > 10 {
		rows = 10
	}
	return rows
}

func staleShortAnswerV2Sheet(planDay int, section string, sheet homeworkV2SheetDoc) bool {
	if section == "mat" || planDay < homeworkV2FromDay {
		return false
	}
	var generated homeworkV2SheetDoc
	var err error
	if homeworkV2SheetHasLines(sheet) {
		generated, err = generateHomeworkV2LinesLevel(planDay, section, sheet.Level)
	} else {
		generated, err = generateHomeworkV2Level(planDay, section, sheet.Level)
	}
	if err != nil {
		return false
	}
	want := map[string]float64{}
	for _, item := range generated.Items {
		if item.Kind == "respuesta" {
			want[item.ID] = item.H
		}
	}
	if len(want) == 0 {
		return false
	}
	for _, item := range sheet.Items {
		if item.Kind != "respuesta" {
			continue
		}
		if h, ok := want[item.ID]; ok && item.H+0.05 < h {
			return true
		}
	}
	return false
}

func homeworkV2OnLineGrid(h float64) bool {
	n := math.Round(h / homeworkV2Line)
	if n < 1 {
		n = 1
	}
	return math.Abs(h-n*homeworkV2Line) <= 0.05
}

func homeworkV2OnLineY(y float64) bool {
	n := math.Round((y - homeworkV2ContentY) / homeworkV2Line)
	if n < 0 {
		n = 0
	}
	return math.Abs(y-(homeworkV2ContentY+n*homeworkV2Line)) <= 0.05
}

func staleHomeworkV2LinesGrid(sheet homeworkV2SheetDoc) bool {
	if !homeworkV2SheetHasLines(sheet) {
		return false
	}
	lineSheets := map[int]bool{}
	for _, page := range sheet.Sheets {
		if page.Lattice == homeworkV2LatticeLines && page.Kind != pdf.HomeworkKindEvidence {
			lineSheets[page.Index] = true
		}
	}
	for _, item := range sheet.Items {
		if !lineSheets[item.Sheet] || item.Kind == "foto" {
			continue
		}
		if item.H > 0 && !homeworkV2OnLineGrid(item.H) {
			return true
		}
		if item.PromptH > 0 && !homeworkV2OnLineGrid(item.PromptH) {
			return true
		}
		if !homeworkV2OnLineY(item.Y) {
			return true
		}
	}
	return false
}

func staleHomeworkV2LinesAnswers(sheet homeworkV2SheetDoc) bool {
	if !homeworkV2SheetHasLines(sheet) {
		return false
	}
	cols := pdf.Day49Lattice().Columns
	if len(cols) == 0 {
		return false
	}
	answers := map[string]homeworkV2Item{}
	for _, item := range sheet.Items {
		if item.Kind == "respuesta" {
			answers[item.PairID] = item
		}
	}
	for _, item := range sheet.Items {
		if (item.Kind == "parrafo" || item.Kind == "titulo") && item.W >= 4 {
			want := float64(pdf.UnitTextRowsLines(item.Text, item.W, item.Kind == "titulo")) * homeworkV2Line
			if item.H > want+0.2 || item.H+0.2 < want {
				return true
			}
			continue
		}
		if item.Kind != "pregunta" || item.W < 4 {
			continue
		}
		want := float64(pdf.UnitTextRowsFull(item.Text, item.W)) * homeworkV2Line
		if item.PromptH > want+0.2 || item.PromptH+0.2 < want {
			return true
		}
		answer, ok := answers[item.ID]
		if !ok {
			continue
		}
		if math.Abs(answer.Y-(item.Y+item.PromptH)) > 0.2 {
			return true
		}
		answerBottom := answer.Y + answer.H
		var next *homeworkV2Item
		for i := range sheet.Items {
			other := &sheet.Items[i]
			if other.Sheet != item.Sheet || other.Kind != "pregunta" {
				continue
			}
			if homeworkV2ColIndex(other.X, cols) != homeworkV2ColIndex(item.X, cols) {
				continue
			}
			if other.Y+0.05 < answerBottom {
				continue
			}
			if next == nil || other.Y < next.Y {
				next = other
			}
		}
		if next == nil {
			continue
		}
		blocked := false
		for _, other := range sheet.Items {
			if other.Sheet != item.Sheet || other.ID == next.ID || other.Kind == "blanco" || itemIsAnswerKind(other.Kind) {
				continue
			}
			if homeworkV2ColIndex(other.X, cols) != homeworkV2ColIndex(item.X, cols) {
				continue
			}
			if other.Y+0.05 >= answerBottom && other.Y+0.05 < next.Y {
				blocked = true
				break
			}
		}
		if !blocked && math.Abs(next.Y-(answerBottom+homeworkV2Line)) > 0.2 {
			return true
		}
	}
	return false
}

func (a *App) currentHomeworkV2Sheet(ctx context.Context, planDay int, section string, sheet homeworkV2SheetDoc) homeworkV2SheetDoc {
	if homeworkLegacyReadOnly(planDay) {
		return sheet
	}
	if homeworkV2SheetHasLines(sheet) {
		if !staleHomeworkV2LinesGrid(sheet) && !staleHomeworkV2LinesAnswers(sheet) && !staleBibleSourceTextV2Sheet(planDay, section, sheet) && !staleBibleOffReadingV2Sheet(planDay, section, sheet) && !staleShortAnswerV2Sheet(planDay, section, sheet) && !staleEvidenceSheetOrderV2(sheet) && !staleWeek13QuestionCountV2(planDay, section, sheet) {
			return sheet
		}
		generated, err := generateHomeworkV2LinesLevel(planDay, section, sheet.Level)
		if err != nil {
			return sheet
		}
		return a.replaceCurrentHomeworkV2Sheet(ctx, sheet, generated)
	}
	if homeworkV2LinesOpenDay(planDay, section) {
		generated, err := generateHomeworkV2LinesLevel(planDay, section, sheet.Level)
		if err != nil {
			return sheet
		}
		return a.replaceCurrentHomeworkV2Sheet(ctx, sheet, generated)
	}
	if !staleEnglishV2Sheet(planDay, section, sheet) && !staleDay57MathV2Sheet(planDay, section, sheet) && !staleDay58MathV2Sheet(planDay, section, sheet) && !staleDay58ReviewV2Sheet(planDay, section, sheet) && !staleDay58BibleV2Sheet(planDay, section, sheet) && !staleDay59BibleV2Sheet(planDay, section, sheet) && !staleBibleRuleV2Sheet(planDay, section, sheet) && !staleBibleSourceTextV2Sheet(planDay, section, sheet) && !staleBibleOffReadingV2Sheet(planDay, section, sheet) && !staleFourColumnFillV2Sheet(planDay, section, sheet) && !staleAnswerNextRowV2Sheet(planDay, section, sheet) && !staleShortAnswerV2Sheet(planDay, section, sheet) && !staleIMISheet(planDay, section, sheet) && !staleDT1BibleSheet(planDay, section, sheet) && !staleEvidenceSheetOrderV2(sheet) && !staleWeek13QuestionCountV2(planDay, section, sheet) {
		return sheet
	}
	generated, err := generateHomeworkV2Level(planDay, section, sheet.Level)
	if err != nil {
		return sheet
	}
	return a.replaceCurrentHomeworkV2Sheet(ctx, sheet, generated)
}

func (a *App) replaceCurrentHomeworkV2Sheet(ctx context.Context, sheet, generated homeworkV2SheetDoc) homeworkV2SheetDoc {
	generated.ID = sheet.ID
	generated.AuthorID = sheet.AuthorID
	generated.Author = sheet.Author
	generated.Published = sheet.Published
	generated.Uses = sheet.Uses
	generated.Rev = sheet.Rev + 1
	generated.UpdatedAt = time.Now().UTC()
	if a != nil && a.db != nil && sheet.ID != "" {
		_, _ = a.homeworkV2Sheets().ReplaceOne(ctx, bson.M{"_id": sheet.ID}, generated)
	}
	if generated.Section == "bib" && !isDT1Grade(generated.Level) {
		if homeworkV2SheetHasLines(generated) {
			a.pushDT1BibleLinesCopy(ctx, generated.PlanDay)
		} else {
			a.pushDT1BibleCopy(ctx, generated.PlanDay)
		}
	}
	return generated
}

func (a *App) pushDT1BibleCopy(ctx context.Context, planDay int) {
	if a == nil || a.db == nil {
		return
	}
	want, err := generateHomeworkV2Level(planDay, "bib", gradeDT1)
	if err != nil {
		return
	}
	cur, err := a.homeworkV2Sheets().Find(ctx, bson.M{"plan_day": planDay, "section": "bib", "level": gradeDT1})
	if err != nil {
		return
	}
	defer cur.Close(ctx)
	found := false
	for cur.Next(ctx) {
		var prev homeworkV2SheetDoc
		if cur.Decode(&prev) != nil || prev.ID == "" || homeworkV2SheetHasLines(prev) {
			continue
		}
		found = true
		want.ID = prev.ID
		want.AuthorID = prev.AuthorID
		want.Author = prev.Author
		want.Published = prev.Published
		want.Uses = prev.Uses
		want.Rev = prev.Rev + 1
		want.UpdatedAt = prev.UpdatedAt
		_, _ = a.homeworkV2Sheets().ReplaceOne(ctx, bson.M{"_id": prev.ID}, want)
	}
	if !found {
		want.ID = randomID(12)
		want.Published = true
		want.Rev = 1
		want.UpdatedAt = time.Now().UTC()
		_, _ = a.homeworkV2Sheets().InsertOne(ctx, want)
	}
}

func (a *App) pushDT1BibleLinesCopy(ctx context.Context, planDay int) {
	if a == nil || a.db == nil {
		return
	}
	want, err := generateHomeworkV2LinesLevel(planDay, "bib", gradeDT1)
	if err != nil {
		return
	}
	cur, err := a.homeworkV2Sheets().Find(ctx, bson.M{"plan_day": planDay, "section": "bib", "level": gradeDT1})
	if err != nil {
		return
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var prev homeworkV2SheetDoc
		if cur.Decode(&prev) != nil || prev.ID == "" || !homeworkV2SheetHasLines(prev) {
			continue
		}
		want.ID = prev.ID
		want.AuthorID = prev.AuthorID
		want.Author = prev.Author
		want.Published = prev.Published
		want.Uses = prev.Uses
		want.Rev = prev.Rev + 1
		want.UpdatedAt = prev.UpdatedAt
		_, _ = a.homeworkV2Sheets().ReplaceOne(ctx, bson.M{"_id": prev.ID}, want)
	}
}

func homeworkV2CreatorKind(pdfKind, id string) string {
	switch pdfKind {
	case "heading":
		return "titulo"
	case "paragraph":
		return "parrafo"
	case "question":
		return "pregunta"
	}
	if strings.Contains(id, "-heading-") {
		return "titulo"
	}
	return "parrafo"
}

func homeworkV2NextBlankID(doc *homeworkV2SheetDoc) string {
	used := map[string]bool{}
	for _, item := range doc.Items {
		used[item.ID] = true
	}
	for n := 1; n < 10000; n++ {
		id := "b" + strconv.Itoa(n)
		if !used[id] {
			return id
		}
	}
	return "b1"
}

func homeworkV2InsertBlank(doc *homeworkV2SheetDoc, sheet int, x, w, y float64, section string, planDay int) {
	doc.Items = append(doc.Items, homeworkV2Item{
		ID: homeworkV2NextBlankID(doc), Kind: "blanco", Sheet: sheet,
		X: x, Y: y, W: w, H: homeworkV2DocRow(doc), Read: false, Section: section, PlanDay: planDay,
	})
}

func homeworkV2CreatorPlace(doc *homeworkV2SheetDoc) {
	if doc == nil || doc.Section == "mat" {
		return
	}
	for i := range doc.Items {
		item := &doc.Items[i]
		if item.Kind == "unidad" {
			item.Kind = homeworkV2CreatorKind("", item.ID)
		}
		if item.Kind == "titulo" || item.Kind == "parrafo" {
			item.SVG = ""
		}
	}
	cols := pdf.Day49Lattice().Columns
	if len(cols) == 0 {
		return
	}
	bottom := homeworkV2PageH - homeworkV2Margin
	step := homeworkV2DocStep(doc)
	row := homeworkV2DocRow(doc)
	gap := homeworkV2DocGap(doc)
	homeworkV2DropFlowBlanks(doc)
	groups := homeworkV2CreatorGroups(doc)
	for _, group := range groups {
		order := homeworkV2CreatorOrder(doc, group, cols)
		if len(order) == 0 {
			continue
		}
		sheetPos := 0
		page := group[sheetPos]
		col := 0
		y := homeworkV2ContentY
		firstInCol := true
		prevKind := ""
		used := map[int]bool{page.Index: true}
		for n, idx := range order {
			item := &doc.Items[idx]
			needBlank := item.Kind == "titulo" && !firstInCol && prevKind != "blanco"
			if homeworkV2DocLines(doc) && item.Kind == "pregunta" && prevKind == "pregunta" && !firstInCol {
				needBlank = true
			}
			for {
				w := cols[col][1] - cols[col][0]
				homeworkV2FitPromptDoc(doc, item, w)
				homeworkV2FitLinesText(doc, item, w)
				h := homeworkV2FlowH(doc, item)
				need := h
				if needBlank {
					need += step
				}
				if homeworkV2HeadingDoc(doc, item) && n+1 < len(order) {
					next := &doc.Items[order[n+1]]
					homeworkV2FitPromptDoc(doc, next, w)
					homeworkV2FitLinesText(doc, next, w)
					need += gap + homeworkV2FlowH(doc, next)
				}
				if y > homeworkV2ContentY && y+need > bottom {
					if col < len(cols)-1 {
						col++
					} else {
						sheetPos++
						if sheetPos >= len(group) {
							group = append(group, homeworkV2AppendCreatorSheet(doc, page))
						}
						page = group[sheetPos]
						col = 0
					}
					y = homeworkV2ContentY
					firstInCol = true
					prevKind = ""
					needBlank = false
					used[page.Index] = true
					continue
				}
				break
			}
			h := homeworkV2FlowH(doc, item)
			x := cols[col][0]
			w := cols[col][1] - cols[col][0]
			if needBlank {
				homeworkV2InsertBlank(doc, page.Index, x, w, y, doc.Section, doc.PlanDay)
				y += step
				firstInCol = false
				prevKind = "blanco"
			}
			item = &doc.Items[idx]
			item.Sheet = page.Index
			homeworkV2PlaceFlow(doc, item, x, w, y)
			item.W = w
			if item.Kind != "pregunta" && item.H < h {
				item.H = h
			}
			homeworkV2MovePairSheet(doc, item)
			y += h + gap
			firstInCol = false
			prevKind = item.Kind
			if item.Kind == "parrafo" && y+row <= bottom {
				homeworkV2InsertBlank(doc, page.Index, x, w, y, doc.Section, doc.PlanDay)
				y += step
				prevKind = "blanco"
			}
		}
		homeworkV2DropUnusedCreatorSheets(doc, group, used)
	}
	homeworkV2KeepEvidenceLast(doc)
}

// homeworkV2KeepEvidenceLast keeps the evidence sheet last.
// Question sheets stay together. An overflow question sheet comes before evidence.
// This rule lives with docs/hoja-evidencia-ultima.md and
// .cursor/rules/hoja-evidencia-ultima.mdc. A change in one requires the same
// change in the other two.
func homeworkV2KeepEvidenceLast(doc *homeworkV2SheetDoc) {
	if doc == nil || len(doc.Sheets) == 0 {
		return
	}
	pages := append([]homeworkV2Page(nil), doc.Sheets...)
	sort.Slice(pages, func(i, j int) bool { return pages[i].Index < pages[j].Index })
	rest := make([]homeworkV2Page, 0, len(pages))
	evidence := make([]homeworkV2Page, 0, 1)
	for _, page := range pages {
		if page.Kind == pdf.HomeworkKindEvidence {
			evidence = append(evidence, page)
			continue
		}
		rest = append(rest, page)
	}
	if len(evidence) == 0 {
		homeworkV2RenumberSheets(doc)
		return
	}
	ordered := append(rest, evidence...)
	remap := map[int]int{}
	for i := range ordered {
		remap[ordered[i].Index] = i + 1
		ordered[i].Index = i + 1
		ordered[i].Header = homeworkV2Header(doc.PlanDay, doc.Section, i+1)
	}
	doc.Sheets = ordered
	for i := range doc.Items {
		if next, ok := remap[doc.Items[i].Sheet]; ok {
			doc.Items[i].Sheet = next
		}
	}
}

func staleEvidenceSheetOrderV2(sheet homeworkV2SheetDoc) bool {
	pages := append([]homeworkV2Page(nil), sheet.Sheets...)
	sort.Slice(pages, func(i, j int) bool { return pages[i].Index < pages[j].Index })
	seenEvidence := false
	for _, page := range pages {
		if page.Kind == pdf.HomeworkKindEvidence {
			seenEvidence = true
			continue
		}
		if seenEvidence {
			return true
		}
	}
	return false
}

func homeworkV2PreguntaCount(sheet homeworkV2SheetDoc) int {
	n := 0
	for _, item := range sheet.Items {
		if item.Kind == "pregunta" {
			n++
		}
	}
	return n
}

func staleWeek13QuestionCountV2(planDay int, section string, sheet homeworkV2SheetDoc) bool {
	if planDay < 61 || planDay > 65 {
		return false
	}
	if section == "mat" || section == "bib" || section == "ia" {
		return false
	}
	var generated homeworkV2SheetDoc
	var err error
	if homeworkV2SheetHasLines(sheet) || homeworkV2LinesOpenDay(planDay, section) {
		generated, err = generateHomeworkV2LinesLevel(planDay, section, sheet.Level)
	} else {
		generated, err = generateHomeworkV2Level(planDay, section, sheet.Level)
	}
	if err != nil {
		return false
	}
	return homeworkV2PreguntaCount(sheet) != homeworkV2PreguntaCount(generated)
}

func homeworkV2DropFlowBlanks(doc *homeworkV2SheetDoc) {
	kept := make([]homeworkV2Item, 0, len(doc.Items))
	for _, item := range doc.Items {
		if item.Kind == "blanco" && !homeworkV2SheetLocked(doc, item.Sheet) {
			continue
		}
		kept = append(kept, item)
	}
	doc.Items = kept
}

func homeworkV2SheetLocked(doc *homeworkV2SheetDoc, sheet int) bool {
	for _, page := range doc.Sheets {
		if page.Index != sheet {
			continue
		}
		if page.Lattice == "grid" || page.Kind == pdf.HomeworkKindEvidence {
			return true
		}
		for _, item := range doc.Items {
			if item.Sheet == sheet && (item.Kind == "dictado" || item.Kind == "dictado-respuesta") {
				return true
			}
		}
		return false
	}
	return false
}

func homeworkV2CreatorGroups(doc *homeworkV2SheetDoc) [][]homeworkV2Page {
	pages := append([]homeworkV2Page(nil), doc.Sheets...)
	sort.Slice(pages, func(i, j int) bool { return pages[i].Index < pages[j].Index })
	var groups [][]homeworkV2Page
	var current []homeworkV2Page
	kind := ""
	flush := func() {
		if len(current) > 0 {
			groups = append(groups, current)
			current = nil
			kind = ""
		}
	}
	for _, page := range pages {
		if homeworkV2SheetLocked(doc, page.Index) {
			flush()
			continue
		}
		pageKind := page.Kind
		if pageKind == "" {
			pageKind = pdf.HomeworkKindClass
		}
		if kind != "" && pageKind != kind {
			flush()
		}
		kind = pageKind
		current = append(current, page)
	}
	flush()
	return groups
}

func homeworkV2CreatorOrder(doc *homeworkV2SheetDoc, pages []homeworkV2Page, cols [][2]float64) []int {
	onSheet := map[int]bool{}
	for _, page := range pages {
		onSheet[page.Index] = true
	}
	var order []int
	for i, item := range doc.Items {
		if !onSheet[item.Sheet] {
			continue
		}
		if itemIsAnswerKind(item.Kind) || item.Kind == "blanco" {
			continue
		}
		order = append(order, i)
	}
	sort.Slice(order, func(i, j int) bool {
		a, b := doc.Items[order[i]], doc.Items[order[j]]
		if a.Sheet != b.Sheet {
			return a.Sheet < b.Sheet
		}
		ac, bc := homeworkV2ColIndex(a.X, cols), homeworkV2ColIndex(b.X, cols)
		if ac != bc {
			return ac < bc
		}
		if a.Y != b.Y {
			return a.Y < b.Y
		}
		return a.X < b.X
	})
	return order
}

func homeworkV2AppendCreatorSheet(doc *homeworkV2SheetDoc, like homeworkV2Page) homeworkV2Page {
	index := 1
	for _, page := range doc.Sheets {
		if page.Index >= index {
			index = page.Index + 1
		}
	}
	kind := like.Kind
	if kind == "" {
		kind = pdf.HomeworkKindClass
	}
	page := homeworkV2Page{
		Index: index, Kind: kind,
		Header:  homeworkV2Header(doc.PlanDay, doc.Section, index),
		Lattice: homeworkV2Lattice(doc.Section, like.Lattice),
	}
	doc.Sheets = append(doc.Sheets, page)
	return page
}

func homeworkV2MovePairSheet(doc *homeworkV2SheetDoc, item *homeworkV2Item) {
	if item == nil || item.PairID == "" {
		return
	}
	for i := range doc.Items {
		if doc.Items[i].ID == item.PairID {
			doc.Items[i].Sheet = item.Sheet
			return
		}
	}
}

func homeworkV2DropUnusedCreatorSheets(doc *homeworkV2SheetDoc, group []homeworkV2Page, used map[int]bool) {
	drop := map[int]bool{}
	for _, page := range group {
		if !used[page.Index] {
			drop[page.Index] = true
		}
	}
	if len(drop) == 0 {
		return
	}
	sheets := make([]homeworkV2Page, 0, len(doc.Sheets))
	for _, page := range doc.Sheets {
		if drop[page.Index] {
			continue
		}
		sheets = append(sheets, page)
	}
	doc.Sheets = sheets
	items := make([]homeworkV2Item, 0, len(doc.Items))
	for _, item := range doc.Items {
		if drop[item.Sheet] {
			continue
		}
		items = append(items, item)
	}
	doc.Items = items
}

func homeworkV2RenumberSheets(doc *homeworkV2SheetDoc) {
	pages := append([]homeworkV2Page(nil), doc.Sheets...)
	sort.Slice(pages, func(i, j int) bool { return pages[i].Index < pages[j].Index })
	remap := map[int]int{}
	for i := range pages {
		remap[pages[i].Index] = i + 1
		pages[i].Index = i + 1
		pages[i].Header = homeworkV2Header(doc.PlanDay, doc.Section, i+1)
	}
	doc.Sheets = pages
	for i := range doc.Items {
		if next, ok := remap[doc.Items[i].Sheet]; ok {
			doc.Items[i].Sheet = next
		}
	}
}

func homeworkV2FlowRows(doc *homeworkV2SheetDoc) {
	if doc == nil || doc.Section == "mat" {
		return
	}
	cols := pdf.Day49Lattice().Columns
	if len(cols) == 0 {
		return
	}
	bottom := homeworkV2PageH - homeworkV2Margin
	for _, page := range doc.Sheets {
		if page.Lattice == "grid" || page.Kind == pdf.HomeworkKindEvidence {
			continue
		}
		dictation := false
		var order []int
		for i, item := range doc.Items {
			if item.Sheet != page.Index {
				continue
			}
			if item.Kind == "dictado" || item.Kind == "dictado-respuesta" {
				dictation = true
				break
			}
			if itemIsAnswerKind(item.Kind) {
				continue
			}
			order = append(order, i)
		}
		if dictation || len(order) == 0 {
			continue
		}
		sort.Slice(order, func(i, j int) bool {
			a, b := doc.Items[order[i]], doc.Items[order[j]]
			ac, bc := homeworkV2ColIndex(a.X, cols), homeworkV2ColIndex(b.X, cols)
			if ac != bc {
				return ac < bc
			}
			if a.Y != b.Y {
				return a.Y < b.Y
			}
			return a.X < b.X
		})
		col := 0
		y := homeworkV2ContentY
		for n, idx := range order {
			item := &doc.Items[idx]
			w := cols[col][1] - cols[col][0]
			homeworkV2FitPrompt(item, w)
			h := homeworkV2FlowH(doc, item)
			need := h
			if homeworkV2Heading(item) && n+1 < len(order) {
				next := &doc.Items[order[n+1]]
				homeworkV2FitPrompt(next, w)
				need += homeworkV2Gap + homeworkV2FlowH(doc, next)
			}
			if y > homeworkV2ContentY && y+need > bottom && col < len(cols)-1 {
				col++
				y = homeworkV2ContentY
				w = cols[col][1] - cols[col][0]
				homeworkV2FitPrompt(item, w)
				h = homeworkV2FlowH(doc, item)
			}
			homeworkV2PlaceFlow(doc, item, cols[col][0], w, y)
			y += h + homeworkV2Gap
		}
	}
}

func homeworkV2Heading(item *homeworkV2Item) bool {
	return homeworkV2HeadingDoc(nil, item)
}

func homeworkV2HeadingDoc(doc *homeworkV2SheetDoc, item *homeworkV2Item) bool {
	if item == nil {
		return false
	}
	if item.Kind == "titulo" {
		return true
	}
	return item.Kind == "unidad" && (strings.Contains(item.ID, "-heading-") || item.H <= homeworkV2DocRow(doc)+0.2)
}

func itemIsAnswerKind(kind string) bool {
	return kind == "respuesta" || kind == "mat-respuesta" || kind == "dictado-respuesta"
}

func homeworkV2ColIndex(x float64, cols [][2]float64) int {
	best := 0
	dist := math.Abs(x - cols[0][0])
	for i, col := range cols {
		d := math.Abs(x - col[0])
		if d < dist {
			best, dist = i, d
		}
	}
	return best
}

func homeworkV2FlowH(doc *homeworkV2SheetDoc, item *homeworkV2Item) float64 {
	row := homeworkV2DocRow(doc)
	gap := homeworkV2DocGap(doc)
	if item.Kind != "pregunta" {
		if item.H < row {
			return row
		}
		return item.H
	}
	answerH := row
	for i := range doc.Items {
		if doc.Items[i].ID == item.PairID {
			answerH = doc.Items[i].H
			break
		}
	}
	promptH := item.PromptH
	if promptH < row {
		promptH = item.H
	}
	return promptH + gap + answerH
}

func homeworkV2PlaceFlow(doc *homeworkV2SheetDoc, item *homeworkV2Item, x, w, y float64) {
	item.X = x
	item.Y = y
	if item.Kind != "pregunta" {
		return
	}
	item.W = w
	homeworkV2FitPromptDoc(doc, item, w)
	promptH := item.PromptH
	row := homeworkV2DocRow(doc)
	gap := homeworkV2DocGap(doc)
	if promptH < row {
		promptH = row
	}
	item.PromptH = promptH
	for i := range doc.Items {
		if doc.Items[i].ID != item.PairID {
			continue
		}
		answer := &doc.Items[i]
		answer.X = x
		answer.W = w
		answer.Y = y + promptH + gap
		item.H = promptH + gap + answer.H
		return
	}
	item.H = promptH
}

func homeworkV2ReflowPairs(doc *homeworkV2SheetDoc) {
	bySheet := map[int][]int{}
	for i, item := range doc.Items {
		if item.Kind != "pregunta" && item.Kind != "mat" {
			continue
		}
		bySheet[item.Sheet] = append(bySheet[item.Sheet], i)
	}
	for _, indexes := range bySheet {
		sort.Slice(indexes, func(i, j int) bool {
			a, b := doc.Items[indexes[i]], doc.Items[indexes[j]]
			if a.X == b.X {
				return a.Y < b.Y
			}
			return a.X < b.X
		})
		colY := map[int]float64{}
		for _, idx := range indexes {
			prompt := &doc.Items[idx]
			col := int(math.Round(prompt.X))
			if _, ok := colY[col]; !ok {
				if prompt.Kind == "mat" {
					colY[col] = homeworkV2SnapGrid(prompt.Y)
					if colY[col] < homeworkV2SnapGrid(homeworkV2ContentY) {
						colY[col] = homeworkV2SnapGrid(homeworkV2ContentY)
					}
				} else {
					colY[col] = homeworkV2SnapY(prompt.Y)
					if colY[col] < homeworkV2ContentY {
						colY[col] = homeworkV2ContentY
					}
				}
			}
			oldY := prompt.Y
			prompt.Y = colY[col]
			answerIdx := -1
			for j := range doc.Items {
				if doc.Items[j].ID == prompt.PairID {
					answerIdx = j
					break
				}
			}
			if answerIdx >= 0 {
				answer := &doc.Items[answerIdx]
				if prompt.Kind != "mat" {
					answer.X = prompt.X
					answer.W = prompt.W
					answer.Y = prompt.Y + prompt.PromptH + homeworkV2Gap
					prompt.H = prompt.PromptH + homeworkV2Gap + answer.H
				} else {
					answer.Y += prompt.Y - oldY
					if answer.Y < prompt.Y {
						answer.Y = prompt.Y
					}
				}
			}
			bottom := homeworkV2PageH - homeworkV2Margin
			if prompt.Y+prompt.H > bottom && prompt.Kind != "mat" && answerIdx >= 0 {
				answer := &doc.Items[answerIdx]
				room := bottom - answer.Y
				if room < homeworkV2Row {
					room = homeworkV2Row
				}
				answer.H = homeworkV2ModuleH(room)
				if answer.Y+answer.H > bottom {
					answer.H = homeworkV2Row
				}
				prompt.H = prompt.PromptH + homeworkV2Gap + answer.H
			}
			if prompt.Kind == "mat" {
				colY[col] = homeworkV2SnapGrid(prompt.Y + prompt.H)
			} else {
				colY[col] = prompt.Y + prompt.H + homeworkV2Gap
			}
		}
	}
}

func staleEnglishV2Sheet(planDay int, section string, sheet homeworkV2SheetDoc) bool {
	if section != "eng" || (planDay != 57 && planDay != 58) {
		return false
	}
	title := strings.TrimSpace(sheet.Title)
	return title == "Inglés — Una pared distinta" || title == "Inglés — Sin el modelo a la vista"
}

func homeworkV2QuestionTexts(sheet homeworkV2SheetDoc) []string {
	var out []string
	for _, item := range sheet.Items {
		if item.Kind == "pregunta" {
			out = append(out, item.Text)
		}
	}
	return out
}

func homeworkV2BiblePromptTexts(sheet homeworkV2SheetDoc) []string {
	var out []string
	for _, item := range sheet.Items {
		if item.Kind == "pregunta" || strings.Contains(item.Text, "Si faltaste") {
			out = append(out, item.Text)
		}
	}
	return out
}

// homeworkV2BibleReadingOK rejects a Bible sheet whose questions cite another passage.
// This rule lives with docs/biblia-lectura-del-dia.md and
// .cursor/rules/biblia-lectura-del-dia.mdc. A change in one requires the same
// change in the other two.
func homeworkV2BibleReadingOK(planDay int, section string, sheet homeworkV2SheetDoc) error {
	if section != "bib" {
		return nil
	}
	if pdf.BibleSheetOffReading(planDay, homeworkV2BiblePromptTexts(sheet)) {
		return fmt.Errorf("bible-reading")
	}
	return nil
}

func staleBibleOffReadingV2Sheet(planDay int, section string, sheet homeworkV2SheetDoc) bool {
	if section != "bib" {
		return false
	}
	return pdf.BibleSheetOffReading(planDay, homeworkV2BiblePromptTexts(sheet))
}

func staleBibleSourceTextV2Sheet(planDay int, section string, sheet homeworkV2SheetDoc) bool {
	if section != "bib" || planDay < homeworkV2FromDay || planDay > 65 {
		return false
	}
	var want homeworkV2SheetDoc
	var err error
	if homeworkV2SheetHasLines(sheet) {
		want, err = generateHomeworkV2LinesLevel(planDay, section, sheet.Level)
	} else {
		want, err = generateHomeworkV2Level(planDay, section, sheet.Level)
	}
	if err != nil {
		return false
	}
	got := homeworkV2QuestionTexts(sheet)
	need := homeworkV2QuestionTexts(want)
	if len(got) != len(need) {
		return true
	}
	for i := range got {
		if got[i] != need[i] {
			return true
		}
	}
	return false
}

func staleBibleRuleV2Sheet(planDay int, section string, sheet homeworkV2SheetDoc) bool {
	if planDay < 60 || section != "bib" {
		return false
	}
	hasCitation := false
	questions := 0
	for _, item := range sheet.Items {
		if item.Kind == "pregunta" {
			questions++
		}
		text := item.Text
		if strings.Contains(text, "Lo que aprendes hoy") || strings.Contains(text, "Dibuja un símbolo") {
			return true
		}
		if item.Kind == "pregunta" && (strings.Contains(text, "Contesta sí o no:") || strings.Contains(text, "Elige una") || strings.Contains(text, "frase corta") || strings.Contains(text, "Escribe solo")) {
			return true
		}
		if strings.Contains(text, "Lee Números") {
			hasCitation = true
		}
	}
	if planDay >= 61 {
		return !hasCitation || questions != 6
	}
	return !hasCitation || questions < 15
}

func staleDay59BibleV2Sheet(planDay int, section string, sheet homeworkV2SheetDoc) bool {
	if planDay != 59 || section != "bib" || homeworkV2SheetHasLines(sheet) {
		return false
	}
	hasCitation := false
	for _, item := range sheet.Items {
		text := item.Text
		if strings.Contains(text, "Las trompetas del campamento") || strings.Contains(text, "Lo que aprendes hoy") {
			return true
		}
		if strings.Contains(text, "Números 10, 11 y 12") {
			hasCitation = true
		}
	}
	return !hasCitation
}

func staleFourColumnFillV2Sheet(planDay int, section string, sheet homeworkV2SheetDoc) bool {
	if planDay < homeworkV2CreatorFromDay || section == "mat" || homeworkV2SheetHasLines(sheet) {
		return false
	}
	cols := pdf.Day49Lattice().Columns
	if len(cols) < 4 {
		return false
	}
	type span struct {
		kind    string
		hasFlow bool
		col4    bool
	}
	var spans []span
	for _, page := range sheet.Sheets {
		if page.Kind == pdf.HomeworkKindEvidence || page.Lattice == "grid" {
			continue
		}
		kind := page.Kind
		if kind == "" {
			kind = pdf.HomeworkKindClass
		}
		row := span{kind: kind}
		locked := false
		for _, item := range sheet.Items {
			if item.Sheet != page.Index {
				continue
			}
			if item.Kind == "dictado" || item.Kind == "dictado-respuesta" {
				locked = true
				break
			}
			if itemIsAnswerKind(item.Kind) || item.Kind == "blanco" || item.Kind == "foto" {
				continue
			}
			row.hasFlow = true
			if homeworkV2ColIndex(item.X, cols) == len(cols)-1 {
				row.col4 = true
			}
		}
		if locked || !row.hasFlow {
			continue
		}
		spans = append(spans, row)
	}
	for i := 0; i < len(spans)-1; i++ {
		if spans[i].kind != spans[i+1].kind {
			continue
		}
		if !spans[i].col4 && spans[i+1].hasFlow {
			return true
		}
	}
	return false
}

func staleAnswerNextRowV2Sheet(planDay int, section string, sheet homeworkV2SheetDoc) bool {
	if planDay < homeworkV2CreatorFromDay || section == "mat" || homeworkV2SheetHasLines(sheet) {
		return false
	}
	for _, item := range sheet.Items {
		if item.Kind != "pregunta" || item.W < 4 {
			continue
		}
		want := homeworkV2BlockH(homeworkV2PromptRows(item.Text, item.W, planDay))
		if item.PromptH > want+0.2 || item.PromptH+0.2 < want {
			return true
		}
	}
	return false
}

func staleDay58BibleV2Sheet(planDay int, section string, sheet homeworkV2SheetDoc) bool {
	if planDay != 58 || section != "bib" {
		return false
	}
	for _, item := range sheet.Items {
		if item.Kind != "pregunta" {
			continue
		}
		if strings.Contains(item.Text, "une una imagen de tu lectura") || strings.Contains(item.Text, "ejemplo esencial: qué pasó con los panes") || strings.Contains(item.Text, "qué pasó con los panes en Juan 6") {
			return true
		}
	}
	return false
}

func staleDay58ReviewV2Sheet(planDay int, section string, sheet homeworkV2SheetDoc) bool {
	if planDay != 58 || (section != "len" && section != "ide") {
		return false
	}
	title := strings.TrimSpace(sheet.Title)
	if title == "Lenguaje — La recomendación, otra vez" || title == "Identidad — El aviso y la cantidad" {
		return true
	}
	questions := 0
	for _, item := range sheet.Items {
		if item.Kind == "pregunta" {
			questions++
		}
	}
	return questions > 0 && questions < 15
}

func staleDay58MathV2Sheet(planDay int, section string, sheet homeworkV2SheetDoc) bool {
	if planDay != 58 || section != "mat" {
		return false
	}
	if strings.TrimSpace(sheet.Title) == "Matemática — La planilla" {
		return true
	}
	lamp := false
	for _, item := range sheet.Items {
		if item.Kind == "mat" && strings.Contains(item.SVG, "línea roja discontinua") {
			lamp = true
		}
		if item.Kind != "mat" {
			continue
		}
		parts := strings.Fields(item.Text)
		if len(parts) == 3 && parts[0] == "multiplicacion" {
			b, err := strconv.Atoi(parts[2])
			if err == nil && b < 6000 {
				return true
			}
		}
	}
	return !lamp
}

func staleDay57MathV2Sheet(planDay int, section string, sheet homeworkV2SheetDoc) bool {
	if planDay != 57 || section != "mat" {
		return false
	}
	mults, divs := 0, 0
	for _, item := range sheet.Items {
		if item.Kind != "mat" {
			continue
		}
		parts := strings.Fields(item.Text)
		if len(parts) != 3 {
			continue
		}
		b, err := strconv.Atoi(parts[2])
		if err != nil {
			continue
		}
		switch parts[0] {
		case "multiplicacion":
			mults++
			if b < 4000 {
				return true
			}
		case "division":
			divs++
			if b < 10 || b > 32 {
				return true
			}
		}
	}
	return mults != 4 || divs != 4
}

func homeworkV2Title(text string, planDay int, section string) string {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "@@TITULO ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "@@TITULO "))
		}
	}
	return fmt.Sprintf("Día %d · %s", planDay, section)
}

func homeworkV2PageHasDictate(page pdf.HomeworkPage) bool {
	for _, region := range page.Regions {
		if region.Dictate {
			return true
		}
	}
	return false
}

func homeworkV2DictationBlocks(src string) []string {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	lines := strings.Split(src, "\n")
	var out []string
	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != "@@DICTADO" {
			continue
		}
		var block []string
		for i+1 < len(lines) {
			next := strings.TrimSpace(lines[i+1])
			if next == "" && len(block) > 0 {
				break
			}
			if strings.HasPrefix(next, "@@") || strings.HasPrefix(next, "## ") {
				break
			}
			i++
			if next != "" {
				block = append(block, next)
			}
		}
		if text := strings.TrimSpace(strings.Join(block, " ")); text != "" {
			out = append(out, text)
		}
	}
	return out
}

func homeworkV2DictationItems(sheet int, body string, nextID func(string) string) []homeworkV2Item {
	if strings.TrimSpace(body) == "" {
		body = "Copia el párrafo que se lee en esta hoja."
	}
	qid := nextID("d")
	aid := qid + "-r"
	return []homeworkV2Item{
		{ID: qid, Kind: "dictado", Sheet: sheet, X: homeworkV2Margin, Y: homeworkV2ContentY, W: homeworkV2PageW - 2*homeworkV2Margin, H: homeworkV2PageH - homeworkV2Margin - homeworkV2ContentY, PromptH: 28, Text: body, PairID: aid, Read: true},
		{ID: aid, Kind: "dictado-respuesta", Sheet: sheet, X: homeworkV2Margin, Y: 46, W: homeworkV2PageW - 2*homeworkV2Margin, H: homeworkV2PageH - homeworkV2Margin - 46, PairID: qid},
	}
}

func homeworkV2PhotoItems(sheet int, section string, planDay int) []homeworkV2Item {
	cols := [2]float64{homeworkV2Margin, homeworkV2PageW/2 + homeworkV2Margin}
	colW := homeworkV2PageW/2 - 2*homeworkV2Margin
	gap := 4.0
	top := homeworkV2ContentY
	rowH := (homeworkV2PageH - homeworkV2Margin - top - 2*gap) / 3
	var out []homeworkV2Item
	n := 0
	for _, x := range cols {
		for i := 0; i < 3; i++ {
			n++
			out = append(out, homeworkV2Item{
				ID: "foto" + strconv.Itoa(n), Kind: "foto", Sheet: sheet,
				X: x, Y: top + float64(i)*(rowH+gap), W: colW, H: rowH,
				Section: section, PlanDay: planDay,
			})
		}
	}
	return out
}

func homeworkV2RegionPrompt(region pdf.HomeworkRegion, prompts map[string]string) string {
	if text := strings.TrimSpace(prompts[region.ID]); text != "" {
		return text
	}
	if region.Exercise != "" {
		return strings.TrimSpace(fmt.Sprintf("%s %d %d", region.Exercise, region.A, region.B))
	}
	return ""
}

func decodeHomeworkV2JSON(r *http.Request, dst any, limit int64) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, limit))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func (a *App) getHomeworkV2Handler(w http.ResponseWriter, r *http.Request) {
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	a.ensureHomeworkV2Indexes(r.Context())
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	if studentKey != "" {
		if _, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey); ok {
			grade := a.homeworkV2StudentGrade(r.Context(), ownerID, studentKey)
			a.ensureWeekClassAssign(r.Context(), ownerID, studentKey, grade)
			a.ensureHomeworkV2Day60BibleLines(r.Context(), ownerID, studentKey, grade)
		} else {
			return
		}
	}
	rawDay := strings.TrimSpace(r.URL.Query().Get("planDay"))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	if rawDay == "" {
		writeJSON(w, http.StatusOK, map[string]any{"fromDay": homeworkV2FromDay, "days": homeworkV2DayCatalog()})
		return
	}
	planDay, err := strconv.Atoi(rawDay)
	if err != nil || planDay < 1 || planDay > 200 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if homeworkLegacyReadOnly(planDay) {
		if section == "" {
			writeJSON(w, http.StatusOK, map[string]any{"planDay": planDay, "sections": []map[string]any{}})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"assigned": false, "message": "Este niño no tiene clase v2 asignada."})
		return
	}
	if section == "" {
		grade := eoschoolCurriculumDefaultGrade
		if studentKey != "" {
			_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
			if !ok {
				return
			}
			grade = a.homeworkV2StudentGrade(r.Context(), ownerID, studentKey)
		}
		sections := homeworkV2SectionListFor(planDay, grade)
		if studentKey != "" {
			_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
			if !ok {
				return
			}
			for i, row := range sections {
				id, _ := row["id"].(string)
				sheet, err := a.homeworkV2ClassForArchive(r.Context(), ownerID, studentKey, planDay, id)
				if err != nil {
					continue
				}
				works, err := a.listHomeworkV2Work(r.Context(), ownerID, studentKey, planDay, id)
				if err != nil {
					continue
				}
				score := homeworkV2ClassScore(sheet, works)
				reviewed, _ := score["reviewed"].(int)
				if reviewed > 0 {
					sections[i]["score"] = score
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"planDay": planDay, "sections": sections})
		return
	}
	if !eoschoolCurriculumSectionIDs[section] {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	grade := a.homeworkV2StudentGrade(r.Context(), ownerID, studentKey)
	if (section == sectionIMI || section == sectionBlender) && !isDT1Grade(grade) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	classGrade := homeworkV2ClassGrade(grade, section)
	var assign homeworkV2AssignDoc
	err = a.homeworkV2Assign().FindOne(r.Context(), bson.M{"_id": homeworkV2AssignID(ownerID, studentKey, planDay, section)}).Decode(&assign)
	preview := false
	var sheet homeworkV2SheetDoc
	if err == mongo.ErrNoDocuments {
		if planDay < homeworkV2FromDay {
			writeJSON(w, http.StatusOK, map[string]any{"assigned": false, "message": "Este niño no tiene clase v2 asignada."})
			return
		}
		generated, genErr := generateHomeworkV2Level(planDay, section, classGrade)
		if genErr != nil {
			writeJSON(w, http.StatusOK, map[string]any{"assigned": false, "message": "Este niño no tiene clase v2 asignada."})
			return
		}
		sheet = generated
		preview = true
	} else if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	} else if err = a.homeworkV2Sheets().FindOne(r.Context(), bson.M{"_id": assign.SheetID}).Decode(&sheet); err != nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	} else {
		if !isDT1Grade(classGrade) && isDT1Grade(sheet.Level) && section != "bib" {
			generated, genErr := generateHomeworkV2Level(planDay, section, classGrade)
			if genErr == nil {
				sheet = a.replaceCurrentHomeworkV2Sheet(r.Context(), sheet, generated)
			}
		}
		before := sheet.Rev
		sheet = a.currentHomeworkV2Sheet(r.Context(), planDay, section, sheet)
		if sheet.Rev != before {
			a.remapHomeworkV2WorkSheets(r.Context(), ownerID, studentKey, planDay, section, sheet)
		}
	}
	works, _ := a.listHomeworkV2Work(r.Context(), ownerID, studentKey, planDay, section)
	writeJSON(w, http.StatusOK, map[string]any{
		"assigned":   !preview,
		"preview":    preview,
		"studentKey": studentKey,
		"planDay":    planDay,
		"section":    section,
		"page": map[string]any{
			"widthMm": homeworkV2PageW, "heightMm": homeworkV2PageH,
			"marginMm": homeworkV2Margin, "headerY": homeworkV2HeaderY,
			"blankTop": homeworkV2BlankTop, "contentY": homeworkV2ContentY,
			"rowMm": homeworkV2Row, "gapMm": homeworkV2Gap,
		},
		"class":  sheet,
		"works":  works,
		"score":  homeworkV2ClassScore(sheet, works),
		"access": a.homeworkV2Access(r, user),
	})
}

func homeworkV2SectionList(planDay int) []map[string]any {
	order := []string{"bib", "len", "ide", "cie", "mat", "eng", "ia"}
	var out []map[string]any
	for _, section := range order {
		if pdf.HomeworkHasSheet(planDay, section) {
			out = append(out, map[string]any{"id": section, "ready": true})
		}
	}
	return out
}

func (a *App) homeworkV2Access(r *http.Request, user *User) map[string]bool {
	out := map[string]bool{}
	for _, key := range homeworkV2ServiceKeys {
		out[key] = user.Role == roleAdmin
	}
	doc, ok := a.currentUser(r)
	if !ok || doc.Services == nil {
		return out
	}
	if user.Role == roleAdmin {
		return out
	}
	for _, key := range homeworkV2ServiceKeys {
		out[key] = doc.Services[key]
	}
	return out
}

func (a *App) remapHomeworkV2WorkSheets(ctx context.Context, owner, student string, day int, section string, sheet homeworkV2SheetDoc) {
	if a == nil || a.db == nil {
		return
	}
	works, err := a.listHomeworkV2Work(ctx, owner, student, day, section)
	if err != nil {
		return
	}
	byID := map[string]int{}
	for _, item := range sheet.Items {
		byID[item.ID] = item.Sheet
	}
	for _, work := range works {
		next, ok := byID[work.ItemID]
		if !ok || next == work.Sheet {
			continue
		}
		oldID := work.ID
		if oldID == "" {
			oldID = homeworkV2WorkID(owner, student, day, section, work.Sheet, work.ItemID)
		}
		work.ID = homeworkV2WorkID(owner, student, day, section, next, work.ItemID)
		work.Sheet = next
		_, _ = a.homeworkV2Items().ReplaceOne(ctx, bson.M{"_id": work.ID}, work, options.Replace().SetUpsert(true))
		if oldID != work.ID {
			_, _ = a.homeworkV2Items().DeleteOne(ctx, bson.M{"_id": oldID})
		}
	}
}

func (a *App) listHomeworkV2Work(ctx context.Context, owner, student string, day int, section string) ([]homeworkV2WorkDoc, error) {
	cur, err := a.homeworkV2Items().Find(ctx, bson.M{"owner_id": owner, "student_key": student, "plan_day": day, "section": section})
	if err != nil {
		return nil, err
	}
	var rows []homeworkV2WorkDoc
	if err = cur.All(ctx, &rows); err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []homeworkV2WorkDoc{}
	}
	presentHomeworkV2Works(rows)
	return rows, nil
}

func questionScoreWeighted(content, writing int) int {
	return int(math.Round(float64(content)*0.6 + float64(writing)*0.4))
}

func homeworkV2ContentScore(work homeworkV2WorkDoc) (int, bool) {
	if work.ContentScore != nil {
		return *work.ContentScore, true
	}
	if work.Score != nil {
		return *work.Score, true
	}
	return 0, false
}

func homeworkV2QuestionScore(work homeworkV2WorkDoc) (int, bool) {
	content, ok := homeworkV2ContentScore(work)
	if !ok {
		return 0, false
	}
	if work.WritingScore == nil {
		return content, true
	}
	return questionScoreWeighted(content, *work.WritingScore), true
}

func presentHomeworkV2Work(work *homeworkV2WorkDoc) {
	if work == nil {
		return
	}
	content, ok := homeworkV2ContentScore(*work)
	if !ok {
		return
	}
	score, _ := homeworkV2QuestionScore(*work)
	work.ContentScore = &content
	work.Score = &score
	if strings.TrimSpace(work.Reasoning) == "" {
		item := reviewItem{Score: content, Narration: work.Narration, Correct: content == 100}
		ensureReviewReasoning(&item)
		work.Reasoning = item.Reasoning
	}
	if len(work.Rebuttals) == 0 {
		work.Rebuttals = homeworkV2RebuttalList(*work)
	}
}

func presentHomeworkV2Works(works []homeworkV2WorkDoc) {
	for i := range works {
		presentHomeworkV2Work(&works[i])
	}
}

func homeworkV2ClassScore(sheet homeworkV2SheetDoc, works []homeworkV2WorkDoc) map[string]any {
	byKey := map[string]int{}
	for _, work := range works {
		score, ok := homeworkV2QuestionScore(work)
		if !ok {
			continue
		}
		byKey[strconv.Itoa(work.Sheet)+"/"+work.ItemID] = score
	}
	sum, total, reviewed := 0, 0, 0
	for _, item := range sheet.Items {
		if !itemIsAnswerKind(item.Kind) {
			continue
		}
		total++
		if score, ok := byKey[strconv.Itoa(item.Sheet)+"/"+item.ID]; ok {
			sum += score
			reviewed++
		}
	}
	if total == 0 {
		return map[string]any{"count": 0}
	}
	return map[string]any{"count": total, "reviewed": reviewed, "average": sum / total}
}

func (a *App) getHomeworkV2ItemHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	planDay, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("planDay")))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	sheet, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("sheet")))
	itemID := strings.TrimSpace(r.URL.Query().Get("item"))
	if planDay < 1 || sheet < 1 || !eoschoolCurriculumSectionIDs[section] || !homeworkV2ItemID.MatchString(itemID) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	var work homeworkV2WorkDoc
	err := a.homeworkV2Items().FindOne(r.Context(), bson.M{"_id": homeworkV2WorkID(ownerID, studentKey, planDay, section, sheet, itemID)}).Decode(&work)
	if err == mongo.ErrNoDocuments {
		writeJSON(w, http.StatusOK, map[string]any{"item": nil})
		return
	}
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	presentHomeworkV2Work(&work)
	writeJSON(w, http.StatusOK, map[string]any{"item": work})
}

func (a *App) putHomeworkV2ItemHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	var body struct {
		StudentKey string  `json:"studentKey"`
		PlanDay    int     `json:"planDay"`
		Section    string  `json:"section"`
		Sheet      int     `json:"sheet"`
		ItemID     string  `json:"itemId"`
		Kind       string  `json:"kind"`
		PairID     string  `json:"pairId"`
		X          float64 `json:"x"`
		Y          float64 `json:"y"`
		W          float64 `json:"w"`
		H          float64 `json:"h"`
		SVG        string  `json:"svg"`
		Rev        int     `json:"rev"`
	}
	if err := decodeHomeworkV2JSON(r, &body, homeworkV2InkMax+4096); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	body.Section = strings.TrimSpace(body.Section)
	body.ItemID = strings.TrimSpace(body.ItemID)
	if body.PlanDay < homeworkV2FromDay || body.Sheet < 1 || !eoschoolCurriculumSectionIDs[body.Section] || !homeworkV2ItemID.MatchString(body.ItemID) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if strings.TrimSpace(body.SVG) != "" && !validHomeworkInkSVG(body.SVG) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	id := homeworkV2WorkID(ownerID, studentKey, body.PlanDay, body.Section, body.Sheet, body.ItemID)
	var prev homeworkV2WorkDoc
	err := a.homeworkV2Items().FindOne(r.Context(), bson.M{"_id": id}).Decode(&prev)
	if err != nil && err != mongo.ErrNoDocuments {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if err == nil && body.Rev > 0 && prev.Rev > body.Rev {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "conflict", "message": "Ese ítem tiene una copia más nueva.", "item": prev})
		return
	}
	now := time.Now().UTC()
	rev := prev.Rev + 1
	if rev < 1 {
		rev = 1
	}
	set := bson.M{
		"owner_id": ownerID, "student_key": studentKey, "plan_day": body.PlanDay, "section": body.Section,
		"sheet": body.Sheet, "item_id": body.ItemID, "kind": body.Kind, "pair_id": body.PairID,
		"x": body.X, "y": body.Y, "w": body.W, "h": body.H, "svg": body.SVG, "rev": rev, "updated_at": now,
	}
	if prev.PhotoKey != "" {
		set["photo_key"] = prev.PhotoKey
	}
	_, err = a.homeworkV2Items().UpdateOne(r.Context(), bson.M{"_id": id}, bson.M{
		"$set":         set,
		"$setOnInsert": bson.M{"_id": id},
	}, options.Update().SetUpsert(true))
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	var saved homeworkV2WorkDoc
	if err = a.homeworkV2Items().FindOne(r.Context(), bson.M{"_id": id}).Decode(&saved); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"item": saved})
}

func (a *App) postHomeworkV2ReviewItemHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, reviewImageBytes+1<<20)
	if err := r.ParseMultipartForm(reviewImageBytes + 1<<20); err != nil {
		a.writeSafeError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(r.FormValue("studentKey"))
	planDay, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("planDay")))
	section := strings.TrimSpace(r.FormValue("section"))
	sheet, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("sheet")))
	itemID := strings.TrimSpace(r.FormValue("item"))
	prompt := strings.TrimSpace(r.FormValue("prompt"))
	if planDay < homeworkV2FromDay || sheet < 1 || !eoschoolCurriculumSectionIDs[section] || !homeworkV2ItemID.MatchString(itemID) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	crop, err := reviewOneImage(r)
	if err != nil || len(crop) == 0 {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if prompt == "" {
		prompt = "Revisa esta respuesta."
	}
	trace := newReviewTrace("pregunta-v2", planDay, section, sheet, itemID, prompt)
	defer keepReviewTrace(trace)
	a.mustLogf(r, "homework.v2.review.start", "day", planDay, "section", section, "item", itemID, "bytes", len(crop))
	target := pdf.ReviewTarget{Page: sheet, ID: itemID, Prompt: prompt}
	if targets, found := pdf.HomeworkPracticeTargets(planDay, section); found {
		for _, hit := range targets {
			if hit.ID == itemID || hit.ID+"-r" == itemID {
				target = hit
				break
			}
		}
	}
	if strings.TrimSpace(target.Prompt) == "" {
		target.Prompt = prompt
	}
	if meta, ok := pdf.ReviewAnswerMetaFor(planDay, section, target.Prompt); ok {
		if target.Kind == "" {
			target.Kind = meta.Kind
		}
		if target.Expected == "" {
			target.Expected = meta.Expected
		}
		if target.Miss == "" && meta.Kind == "number" {
			target.Miss = "El número no es el que pide la pregunta."
		}
	} else if meta, ok := pdf.ReviewAnswerMetaFor(planDay, section, prompt); ok {
		if target.Kind == "" {
			target.Kind = meta.Kind
		}
		if target.Expected == "" {
			target.Expected = meta.Expected
		}
		if target.Miss == "" && meta.Kind == "number" {
			target.Miss = "El número no es el que pide la pregunta."
		}
		if strings.TrimSpace(target.Prompt) == "" || target.Prompt == "Respuesta" {
			target.Prompt = prompt
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Minute)
	defer cancel()
	ctx = withReviewTrace(ctx, trace)
	reviewNote(ctx, "pregunta", itemID)
	reviewNote(ctx, "recorte", reviewImageNote(crop))
	ctx = a.attachReviewPack(ctx, ownerID, studentKey, planDay, section)
	if all, found := pdf.HomeworkPracticeTargets(planDay, section); found {
		ctx = withReviewQuestions(ctx, reviewTargetPrompts(all))
	}
	_, _, age := a.reviewContext(ctx, ownerID, studentKey, planDay, section)
	reviewNote(ctx, "edad", strconv.Itoa(age))
	sheetText, _ := pdf.ReviewSheetText(planDay, section)
	started := time.Now()
	item, _ := a.gradeTarget(ctx, target, crop, sheetText, age, false, nil)
	ensureReviewReasoning(&item)
	reviewNote(ctx, "tiempo", fmt.Sprintf("%d ms", time.Since(started).Milliseconds()))
	content := item.Score
	if content == 0 && item.Correct {
		content = 100
	}
	if content < 0 {
		content = 0
	}
	if content > 100 {
		content = 100
	}
	score := content
	if item.WritingScore != nil {
		score = questionScoreWeighted(content, *item.WritingScore)
	}
	id := homeworkV2WorkID(ownerID, studentKey, planDay, section, sheet, itemID)
	now := time.Now().UTC()
	correct := content == 100
	set := bson.M{
		"score": score, "content_score": content, "correct": correct, "narration": item.Narration, "reasoning": item.Reasoning, "answer": item.Answer, "writing": item.Writing, "reviewed_at": now, "updated_at": now,
		"owner_id": ownerID, "student_key": studentKey, "plan_day": planDay, "section": section, "sheet": sheet, "item_id": itemID,
	}
	if item.WritingScore != nil {
		set["writing_score"] = *item.WritingScore
	}
	_, err = a.homeworkV2Items().UpdateOne(r.Context(), bson.M{"_id": id}, bson.M{
		"$set":         set,
		"$setOnInsert": bson.M{"rev": 1},
	}, options.Update().SetUpsert(true))
	if err != nil {
		reviewNote(ctx, "guardar", "error")
		a.mustLogf(r, "homework.v2.review.save_err", "day", planDay, "section", section, "item", itemID)
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	works, _ := a.listHomeworkV2Work(r.Context(), ownerID, studentKey, planDay, section)
	classSheet, sheetErr := a.homeworkV2ClassForArchive(r.Context(), ownerID, studentKey, planDay, section)
	average := map[string]any{"count": 0}
	if sheetErr == nil {
		average = homeworkV2ClassScore(classSheet, works)
	}
	reviewNote(ctx, "nota", fmt.Sprintf("%d", score))
	a.mustLogf(r, "homework.v2.review.done", "day", planDay, "section", section, "item", itemID, "score", score, "ms", time.Since(started).Milliseconds())
	out := map[string]any{
		"score": score, "contentScore": content, "correct": correct, "narration": item.Narration, "reasoning": item.Reasoning, "answer": item.Answer, "writing": item.Writing, "average": average,
	}
	if item.WritingScore != nil {
		out["writingScore"] = *item.WritingScore
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *App) postHomeworkV2PhotoHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, int64(eoschoolCurriculumStudentMaxPhoto)+1<<20)
	if err := r.ParseMultipartForm(int64(eoschoolCurriculumStudentMaxPhoto) + 1<<20); err != nil {
		a.writeSafeError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(r.FormValue("studentKey"))
	planDay, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("planDay")))
	section := strings.TrimSpace(r.FormValue("section"))
	sheet, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("sheet")))
	itemID := strings.TrimSpace(r.FormValue("item"))
	if planDay < homeworkV2FromDay || sheet < 1 || !eoschoolCurriculumSectionIDs[section] || !homeworkV2ItemID.MatchString(itemID) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	file, _, err := r.FormFile("image")
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, int64(eoschoolCurriculumStudentMaxPhoto)+1))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	webpBody, err := classPhotoWebP(raw)
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if a.s3media == nil {
		a.writeSafeError(w, r, http.StatusServiceUnavailable, "internal_error")
		return
	}
	page := sheet
	if n, convErr := strconv.Atoi(strings.TrimPrefix(itemID, "foto")); convErr == nil && n > 0 {
		page = n
	}
	key, err := classV2ObjectKey(ownerID, studentKey, "3er grado", section, time.Now().Year(), planDay, 1, page)
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if err = a.s3media.put(r.Context(), key, webpBody, "image/webp"); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	id := homeworkV2WorkID(ownerID, studentKey, planDay, section, sheet, itemID)
	now := time.Now().UTC()
	_, err = a.homeworkV2Items().UpdateOne(r.Context(), bson.M{"_id": id}, bson.M{
		"$set": bson.M{"photo_key": key, "updated_at": now, "owner_id": ownerID, "student_key": studentKey, "plan_day": planDay, "section": section, "sheet": sheet, "item_id": itemID, "kind": "foto"},
		"$inc": bson.M{"rev": 1},
	}, options.Update().SetUpsert(true))
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"key": key})
}

func (a *App) getHomeworkV2PhotoHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	planDay, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("planDay")))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	sheet, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("sheet")))
	itemID := strings.TrimSpace(r.URL.Query().Get("item"))
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	var work homeworkV2WorkDoc
	err := a.homeworkV2Items().FindOne(r.Context(), bson.M{"_id": homeworkV2WorkID(ownerID, studentKey, planDay, section, sheet, itemID)}).Decode(&work)
	if err != nil || !validS3ObjectKey(work.PhotoKey) || a.s3media == nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	body, err := a.s3media.get(r.Context(), work.PhotoKey)
	if err != nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	w.Header().Set("Content-Type", "image/webp")
	w.Header().Set("Cache-Control", "private, no-store")
	_, _ = w.Write(body)
}

func (a *App) getHomeworkV2SheetHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		cur, err := a.homeworkV2Sheets().Find(r.Context(), bson.M{"author_id": user.ID})
		if err != nil {
			a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
			return
		}
		var rows []homeworkV2SheetDoc
		_ = cur.All(r.Context(), &rows)
		if rows == nil {
			rows = []homeworkV2SheetDoc{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"sheets": rows})
		return
	}
	var sheet homeworkV2SheetDoc
	if err := a.homeworkV2Sheets().FindOne(r.Context(), bson.M{"_id": id}).Decode(&sheet); err != nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	if sheet.AuthorID != user.ID && user.Role != roleAdmin && !sheet.Published {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sheet": sheet})
}

func (a *App) putHomeworkV2SheetHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	if !canCreateHomeworkV2(user) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	var body homeworkV2SheetDoc
	if err := decodeHomeworkV2JSON(r, &body, homeworkV2SheetMax); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	saved, err := a.saveHomeworkV2Sheet(r.Context(), user, body)
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sheet": saved})
}

func (a *App) postHomeworkV2GenerateHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	if !canCreateHomeworkV2(user) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	var body struct {
		PlanDay int    `json:"planDay"`
		Section string `json:"section"`
		Lattice string `json:"lattice"`
	}
	if err := readJSON(r, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	section := strings.TrimSpace(body.Section)
	lattice := strings.TrimSpace(body.Lattice)
	if lattice == homeworkV2LatticeLines {
		if _, err := generateHomeworkV2LinesLevel(body.PlanDay, section, "3er grado"); err != nil {
			writeErr(w, r, http.StatusBadRequest, "invalid_request", "La hoja de líneas vale en la Biblia de los días 59 y 60, y desde el día 61 en toda materia que no sea Matemática.")
			return
		}
		saved, err := a.saveGeneratedHomeworkV2Lines(r.Context(), user, body.PlanDay, section, "3er grado")
		if err != nil {
			a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"sheet": saved})
		return
	}
	if _, err := generateHomeworkV2Level(body.PlanDay, section, "3er grado"); err != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "La generación empieza en el día 56.")
		return
	}
	saved, err := a.saveGeneratedHomeworkV2(r.Context(), user, body.PlanDay, section, "3er grado")
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sheet": saved})
}

func (a *App) saveGeneratedHomeworkV2(ctx context.Context, user *User, planDay int, section, grade string) (homeworkV2SheetDoc, error) {
	var empty homeworkV2SheetDoc
	generated, err := generateHomeworkV2Level(planDay, section, grade)
	if err != nil {
		return empty, err
	}
	generated.Published = false
	saved, err := a.saveHomeworkV2Sheet(ctx, user, generated)
	if err == nil && section == "bib" && !isDT1Grade(grade) {
		if dt1, dtErr := generateHomeworkV2Level(planDay, "bib", gradeDT1); dtErr == nil {
			dt1.Published = false
			_, _ = a.saveHomeworkV2Sheet(ctx, user, dt1)
		}
	}
	return saved, err
}

func (a *App) saveGeneratedHomeworkV2Lines(ctx context.Context, user *User, planDay int, section, grade string) (homeworkV2SheetDoc, error) {
	var empty homeworkV2SheetDoc
	generated, err := generateHomeworkV2LinesLevel(planDay, section, grade)
	if err != nil {
		return empty, err
	}
	generated.Published = false
	if prev, ok := a.findHomeworkV2LinesSheet(ctx, user.ID, planDay, section, grade); ok {
		generated.ID = prev.ID
		generated.Uses = prev.Uses
	}
	saved, err := a.saveHomeworkV2Sheet(ctx, user, generated)
	if err == nil && section == "bib" && !isDT1Grade(grade) {
		if dt1, dtErr := generateHomeworkV2LinesLevel(planDay, "bib", gradeDT1); dtErr == nil {
			dt1.Published = false
			if prev, ok := a.findHomeworkV2LinesSheet(ctx, user.ID, planDay, "bib", gradeDT1); ok {
				dt1.ID = prev.ID
				dt1.Uses = prev.Uses
			}
			_, _ = a.saveHomeworkV2Sheet(ctx, user, dt1)
		}
	}
	return saved, err
}

func (a *App) findHomeworkV2LinesSheet(ctx context.Context, authorID string, planDay int, section, grade string) (homeworkV2SheetDoc, bool) {
	var empty homeworkV2SheetDoc
	if a == nil || a.db == nil || authorID == "" {
		return empty, false
	}
	cur, err := a.homeworkV2Sheets().Find(ctx, bson.M{
		"author_id": authorID,
		"plan_day":  planDay,
		"section":   section,
		"level":     homeworkV2GradeLabel(grade),
	})
	if err != nil {
		return empty, false
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var row homeworkV2SheetDoc
		if cur.Decode(&row) != nil || row.ID == "" || !homeworkV2SheetHasLines(row) {
			continue
		}
		return row, true
	}
	return empty, false
}

func (a *App) saveHomeworkV2Sheet(ctx context.Context, user *User, body homeworkV2SheetDoc) (homeworkV2SheetDoc, error) {
	if strings.TrimSpace(body.Title) == "" {
		body.Title = "Clase nueva"
	}
	if body.Level == "" {
		body.Level = "3er grado"
	}
	if body.Section != "" && !eoschoolCurriculumSectionIDs[body.Section] {
		return body, fmt.Errorf("section")
	}
	for i := range body.Items {
		item := &body.Items[i]
		if item.ID == "" {
			item.ID = "i" + strconv.Itoa(i+1)
		}
		if !homeworkV2ItemID.MatchString(item.ID) || !homeworkV2KindOK(item.Kind) {
			return body, fmt.Errorf("item")
		}
		if item.Sheet < 1 {
			item.Sheet = 1
		}
		if !clampHomeworkV2Box(item) {
			return body, fmt.Errorf("box")
		}
		if item.SVG != "" && !strings.HasPrefix(strings.ToLower(strings.TrimSpace(item.SVG)), "<svg") {
			item.SVG = ""
		}
		if item.Kind == "iframe" && !validClassFrameURL(item.Frame) {
			return body, fmt.Errorf("item")
		}
	}
	if len(body.Sheets) == 0 {
		body.Sheets = []homeworkV2Page{{Index: 1, Kind: pdf.HomeworkKindClass, Header: homeworkV2Header(body.PlanDay, body.Section, 1), Lattice: homeworkV2Lattice(body.Section, "")}}
	}
	for i := range body.Sheets {
		lattice := homeworkV2Lattice(body.Section, body.Sheets[i].Lattice)
		if lattice == homeworkV2LatticeLines && !homeworkV2LinesDay(body.PlanDay, body.Section) {
			lattice = homeworkV2Lattice(body.Section, "")
		}
		if homeworkV2LinesOpenDay(body.PlanDay, body.Section) && body.Sheets[i].Kind != pdf.HomeworkKindEvidence {
			lattice = homeworkV2LatticeLines
		}
		body.Sheets[i].Lattice = lattice
	}
	homeworkV2KeepEvidenceLast(&body)
	if err := homeworkV2BibleReadingOK(body.PlanDay, body.Section, body); err != nil {
		return body, err
	}
	now := time.Now().UTC()
	if body.ID == "" {
		body.ID = randomID(12)
		body.Rev = 1
	} else {
		var prev homeworkV2SheetDoc
		if err := a.homeworkV2Sheets().FindOne(ctx, bson.M{"_id": body.ID}).Decode(&prev); err == nil {
			if prev.AuthorID != user.ID && user.Role != roleAdmin {
				return body, fmt.Errorf("owner")
			}
			body.Rev = prev.Rev + 1
			body.Uses = prev.Uses
			if body.AuthorID == "" {
				body.AuthorID = prev.AuthorID
			}
		} else {
			body.Rev = 1
		}
	}
	body.AuthorID = user.ID
	body.Author = user.Username
	body.UpdatedAt = now
	_, err := a.homeworkV2Sheets().ReplaceOne(ctx, bson.M{"_id": body.ID}, body, options.Replace().SetUpsert(true))
	return body, err
}

func (a *App) getHomeworkV2MarketplaceHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	sortBy := strings.TrimSpace(r.URL.Query().Get("sort"))
	filter := bson.M{"published": true}
	if author := strings.TrimSpace(r.URL.Query().Get("author")); author != "" {
		filter["author"] = author
	}
	cur, err := a.homeworkV2Sheets().Find(r.Context(), filter)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	var sheets []homeworkV2SheetDoc
	_ = cur.All(r.Context(), &sheets)
	if sortBy == "popular" {
		sort.Slice(sheets, func(i, j int) bool { return sheets[i].Uses > sheets[j].Uses })
	} else {
		sort.Slice(sheets, func(i, j int) bool {
			if sheets[i].Author == sheets[j].Author {
				return sheets[i].Title < sheets[j].Title
			}
			return sheets[i].Author < sheets[j].Author
		})
	}
	if sheets == nil {
		sheets = []homeworkV2SheetDoc{}
	}
	tutors := a.listMarketplaceDocs(r.Context(), a.marketplaceTutors())
	offers := a.listMarketplaceDocs(r.Context(), a.marketplaceOffers())
	reqs := a.listMarketplaceDocs(r.Context(), a.marketplaceReqs())
	writeJSON(w, http.StatusOK, map[string]any{"classes": sheets, "tutors": tutors, "offers": offers, "requests": reqs})
}

func (a *App) listMarketplaceDocs(ctx context.Context, col *mongo.Collection) []bson.M {
	cur, err := col.Find(ctx, bson.M{})
	if err != nil {
		return []bson.M{}
	}
	var rows []bson.M
	_ = cur.All(ctx, &rows)
	if rows == nil {
		return []bson.M{}
	}
	return rows
}

func (a *App) putHomeworkV2AssignHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	var body struct {
		SheetID    string `json:"sheetId"`
		StudentKey string `json:"studentKey"`
		Level      string `json:"level"`
		PlanDay    int    `json:"planDay"`
		Section    string `json:"section"`
	}
	if err := readJSON(r, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	body.Section = strings.TrimSpace(body.Section)
	if body.PlanDay < homeworkV2FromDay || !eoschoolCurriculumSectionIDs[body.Section] || strings.TrimSpace(body.SheetID) == "" {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "La asignación empieza en el día 56.")
		return
	}
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	var sheet homeworkV2SheetDoc
	if err := a.homeworkV2Sheets().FindOne(r.Context(), bson.M{"_id": body.SheetID, "published": true}).Decode(&sheet); err != nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	now := time.Now().UTC()
	assign := homeworkV2AssignDoc{
		ID: homeworkV2AssignID(ownerID, studentKey, body.PlanDay, body.Section), OwnerID: ownerID, StudentKey: studentKey,
		Level: body.Level, PlanDay: body.PlanDay, Section: body.Section, SheetID: sheet.ID, UpdatedAt: now,
	}
	if assign.Level == "" {
		assign.Level = "3er grado"
	}
	_, err := a.homeworkV2Assign().ReplaceOne(r.Context(), bson.M{"_id": assign.ID}, assign, options.Replace().SetUpsert(true))
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	_, _ = a.homeworkV2Sheets().UpdateOne(r.Context(), bson.M{"_id": sheet.ID}, bson.M{"$inc": bson.M{"uses": 1}})
	a.creditHomeworkV2Use(r.Context(), sheet, ownerID, studentKey)
	writeJSON(w, http.StatusOK, map[string]any{"assign": assign})
}

func (a *App) creditHomeworkV2Use(ctx context.Context, sheet homeworkV2SheetDoc, ownerID, studentKey string) {
	now := time.Now().UTC()
	_, _ = a.creditsLedger().InsertOne(ctx, bson.M{
		"_id": randomID(12), "sheetId": sheet.ID, "authorId": sheet.AuthorID, "ownerId": ownerID, "studentKey": studentKey,
		"platform": homeworkV2PlatformMin, "author": homeworkV2AuthorGain, "at": now,
	})
	_, _ = a.creditsWallet().UpdateOne(ctx, bson.M{"_id": sheet.AuthorID}, bson.M{
		"$inc": bson.M{"credits": homeworkV2AuthorGain},
		"$set": bson.M{"updatedAt": now},
	}, options.Update().SetUpsert(true))
}

func (a *App) postHomeworkV2OfferHandler(w http.ResponseWriter, r *http.Request) {
	a.postMarketplaceDoc(w, r, a.marketplaceOffers(), []string{"tutorId", "subject", "schedule", "limit"})
}

func (a *App) postHomeworkV2MessageHandler(w http.ResponseWriter, r *http.Request) {
	a.postMarketplaceDoc(w, r, a.marketplaceNotes(), []string{"tutorId", "text"})
}

func (a *App) postHomeworkV2RequestHandler(w http.ResponseWriter, r *http.Request) {
	a.postMarketplaceDoc(w, r, a.marketplaceReqs(), []string{"studentKey", "trait", "need"})
}

func (a *App) postHomeworkV2TutorHandler(w http.ResponseWriter, r *http.Request) {
	a.postMarketplaceDoc(w, r, a.marketplaceTutors(), []string{"name", "subject", "bio"})
}

func (a *App) postMarketplaceDoc(w http.ResponseWriter, r *http.Request, col *mongo.Collection, fields []string) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	var body map[string]string
	if err := readJSON(r, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	doc := bson.M{"_id": randomID(12), "userId": user.ID, "createdAt": time.Now().UTC(), "status": "abierta"}
	for _, field := range fields {
		value := strings.TrimSpace(body[field])
		if value == "" {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
		if len(value) > 2000 {
			value = value[:2000]
		}
		doc[field] = value
	}
	if _, err := col.InsertOne(r.Context(), doc); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"item": doc})
}

func (a *App) getHomeworkV2XrayHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	cur, err := a.homeworkV2Items().Find(r.Context(), bson.M{"owner_id": ownerID, "student_key": studentKey})
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	var works []homeworkV2WorkDoc
	_ = cur.All(r.Context(), &works)
	bySection := map[string][]int{}
	byTopic := map[string][]int{}
	reviewed, photos, saved := 0, 0, 0
	var scores []int
	for _, work := range works {
		saved++
		if work.PhotoKey != "" {
			photos++
		}
		score, ok := homeworkV2QuestionScore(work)
		if !ok {
			continue
		}
		reviewed++
		scores = append(scores, score)
		bySection[work.Section] = append(bySection[work.Section], score)
		topic := homeworkV2Topic(work.PlanDay, work.Section)
		byTopic[topic] = append(byTopic[topic], score)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"studentKey": studentKey,
		"stats": map[string]any{
			"saved": saved, "reviewed": reviewed, "photos": photos, "average": avgInts(scores),
		},
		"progress":  homeworkV2Progress(works),
		"overall":   homeworkV2Strengths(scores),
		"bySection": summarizeScoreGroups(bySection),
		"byTopic":   summarizeScoreGroups(byTopic),
	})
}

func homeworkV2Topic(day int, section string) string {
	raw, err := loadMPPEDaySheetBytes(day)
	if err != nil {
		return fmt.Sprintf("d%d.%s", day, section)
	}
	var sheet struct {
		Sections []struct {
			ID        string `json:"id"`
			Objective string `json:"objective"`
			Learning  string `json:"learning"`
		} `json:"sections"`
	}
	if json.Unmarshal(raw, &sheet) != nil {
		return fmt.Sprintf("d%d.%s", day, section)
	}
	for _, item := range sheet.Sections {
		if item.ID == section {
			if item.Objective != "" {
				return item.Objective
			}
			return item.Learning
		}
	}
	return fmt.Sprintf("d%d.%s", day, section)
}

func homeworkV2Progress(works []homeworkV2WorkDoc) []map[string]any {
	type key struct {
		day     int
		section string
	}
	groups := map[key][]int{}
	for _, work := range works {
		score, ok := homeworkV2QuestionScore(work)
		if !ok {
			continue
		}
		k := key{work.PlanDay, work.Section}
		groups[k] = append(groups[k], score)
	}
	var keys []key
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].day == keys[j].day {
			return keys[i].section < keys[j].section
		}
		return keys[i].day < keys[j].day
	})
	out := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		out = append(out, map[string]any{"planDay": k.day, "section": k.section, "average": avgInts(groups[k])})
	}
	return out
}

func homeworkV2Strengths(scores []int) map[string]any {
	if len(scores) == 0 {
		return map[string]any{"strong": []string{}, "weak": []string{}}
	}
	avg := avgInts(scores)
	strong, weak := []string{}, []string{}
	if avg >= 70 {
		strong = append(strong, "El promedio de las respuestas revisadas está en aprobado.")
	} else {
		weak = append(weak, "El promedio de las respuestas revisadas todavía no llega a 70.")
	}
	return map[string]any{"average": avg, "strong": strong, "weak": weak}
}

func summarizeScoreGroups(groups map[string][]int) []map[string]any {
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]map[string]any, 0, len(keys))
	for _, key := range keys {
		avg := avgInts(groups[key])
		row := map[string]any{"name": key, "average": avg, "count": len(groups[key])}
		if avg >= 70 {
			row["strong"] = true
		} else {
			row["weak"] = true
		}
		out = append(out, row)
	}
	return out
}

func avgInts(values []int) int {
	if len(values) == 0 {
		return 0
	}
	sum := 0
	for _, value := range values {
		sum += value
	}
	return sum / len(values)
}

func (a *App) getUserServicesHandler(w http.ResponseWriter, r *http.Request) {
	admin := a.requireAdminRead(w, r)
	if admin == nil {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var doc userDoc
	if err := a.users().FindOne(r.Context(), bson.M{"_id": id}).Decode(&doc); err != nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": doc.ID, "plan": doc.Plan, "period": doc.PlanPeriod, "services": normalizeServices(doc.Services)})
}

func (a *App) putUserServicesHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	admin := a.requireAdminRead(w, r)
	if admin == nil {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	var body struct {
		Service string `json:"service"`
		On      bool   `json:"on"`
		Plan    string `json:"plan"`
		Period  string `json:"period"`
		Addon   bool   `json:"addon"`
	}
	if err := readJSON(r, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var doc userDoc
	if err := a.users().FindOne(r.Context(), bson.M{"_id": id}).Decode(&doc); err != nil {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	services := normalizeServices(doc.Services)
	plan := doc.Plan
	period := doc.PlanPeriod
	if body.Plan != "" {
		next, ok := servicesForPlan(body.Plan, body.Addon)
		if !ok {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
		services = next
		plan = body.Plan
		if body.Period == "month" || body.Period == "year" {
			period = body.Period
		}
	} else {
		if !serviceKeyOK(body.Service) {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
		services[body.Service] = body.On
	}
	_, err := a.users().UpdateOne(r.Context(), bson.M{"_id": id}, bson.M{"$set": bson.M{"services": services, "plan": plan, "planPeriod": period}})
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "plan": plan, "period": period, "services": services})
}

func normalizeServices(in map[string]bool) map[string]bool {
	out := map[string]bool{}
	for _, key := range homeworkV2ServiceKeys {
		out[key] = in[key]
	}
	return out
}

func serviceKeyOK(key string) bool {
	for _, item := range homeworkV2ServiceKeys {
		if item == key {
			return true
		}
	}
	return false
}

func servicesForPlan(plan string, addon bool) (map[string]bool, bool) {
	out := normalizeServices(nil)
	switch plan {
	case "minimo":
		out["clases"] = true
		if addon {
			out["comparacion"] = true
		}
	case "estudio":
		for _, key := range []string{"clases", "comparacion", "guardar", "audio", "dictado", "chat", "revision", "progreso"} {
			out[key] = true
		}
	case "completo":
		for _, key := range homeworkV2ServiceKeys {
			out[key] = true
		}
	default:
		return nil, false
	}
	return out, true
}

func (a *App) homeworkV2APIUser(w http.ResponseWriter, r *http.Request) *User {
	user := a.homeworkAPIUser(w, r)
	if user == nil {
		return nil
	}
	if !canCreateHomeworkV2(user) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return nil
	}
	return user
}

func (a *App) postHomeworkV2APIGenerateHandler(w http.ResponseWriter, r *http.Request) {
	user := a.homeworkV2APIUser(w, r)
	if user == nil {
		return
	}
	var body struct {
		PlanDay int    `json:"planDay"`
		Section string `json:"section"`
		Level   string `json:"level"`
		Lattice string `json:"lattice"`
	}
	if err := readJSON(r, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	grade := strings.TrimSpace(body.Level)
	if grade == "" {
		grade = "3er grado"
	}
	section := strings.TrimSpace(body.Section)
	if strings.TrimSpace(body.Lattice) == homeworkV2LatticeLines {
		if _, err := generateHomeworkV2LinesLevel(body.PlanDay, section, grade); err != nil {
			writeErr(w, r, http.StatusBadRequest, "invalid_request", "La hoja de líneas vale en la Biblia de los días 59 y 60, y desde el día 61 en toda materia que no sea Matemática.")
			return
		}
		saved, err := a.saveGeneratedHomeworkV2Lines(r.Context(), user, body.PlanDay, section, grade)
		if err != nil {
			a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"sheet": saved})
		return
	}
	if _, err := generateHomeworkV2Level(body.PlanDay, section, grade); err != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "La generación empieza en el día 56.")
		return
	}
	saved, err := a.saveGeneratedHomeworkV2(r.Context(), user, body.PlanDay, section, grade)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sheet": saved})
}

func (a *App) postHomeworkV2APISheetHandler(w http.ResponseWriter, r *http.Request) {
	user := a.homeworkV2APIUser(w, r)
	if user == nil {
		return
	}
	var body homeworkV2SheetDoc
	if r.Body != nil {
		_ = decodeHomeworkV2JSON(r, &body, homeworkV2SheetMax)
	}
	body.ID = ""
	body.Published = false
	if body.Title == "" {
		body.Title = "Clase vacía"
	}
	saved, err := a.saveHomeworkV2Sheet(r.Context(), user, body)
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sheet": saved})
}

func (a *App) putHomeworkV2APISheetHandler(w http.ResponseWriter, r *http.Request) {
	user := a.homeworkV2APIUser(w, r)
	if user == nil {
		return
	}
	var body homeworkV2SheetDoc
	if err := decodeHomeworkV2JSON(r, &body, homeworkV2SheetMax); err != nil || body.ID == "" {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	saved, err := a.saveHomeworkV2Sheet(r.Context(), user, body)
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sheet": saved})
}

func (a *App) postHomeworkV2APIPublishHandler(w http.ResponseWriter, r *http.Request) {
	user := a.homeworkV2APIUser(w, r)
	if user == nil {
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := readJSON(r, &body); err != nil || strings.TrimSpace(body.ID) == "" {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	res, err := a.homeworkV2Sheets().UpdateOne(r.Context(), bson.M{"_id": body.ID, "author_id": user.ID}, bson.M{"$set": bson.M{"published": true, "updated_at": time.Now().UTC()}})
	if err != nil || res.MatchedCount == 0 {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": body.ID, "published": true})
}

func (a *App) postHomeworkV2PublishHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if err := readJSON(r, &body); err != nil || strings.TrimSpace(body.ID) == "" {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	filter := bson.M{"_id": body.ID}
	if user.Role != roleAdmin {
		filter["author_id"] = user.ID
	}
	res, err := a.homeworkV2Sheets().UpdateOne(r.Context(), filter, bson.M{"$set": bson.M{"published": true, "updated_at": time.Now().UTC()}})
	if err != nil || res.MatchedCount == 0 {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": body.ID, "published": true})
}

type homeworkV2DeviceDoc struct {
	ID         string    `json:"id" bson:"_id"`
	OwnerID    string    `json:"ownerId" bson:"owner_id"`
	StudentKey string    `json:"studentKey" bson:"student_key"`
	PlanDay    int       `json:"planDay" bson:"plan_day"`
	Section    string    `json:"section" bson:"section"`
	DeviceID   string    `json:"deviceId" bson:"device_id"`
	Label      string    `json:"label" bson:"label"`
	SeenAt     time.Time `json:"seenAt" bson:"seen_at"`
}

type homeworkV2DevFragDoc struct {
	ID         string    `json:"id" bson:"_id"`
	OwnerID    string    `json:"ownerId" bson:"owner_id"`
	StudentKey string    `json:"studentKey" bson:"student_key"`
	PlanDay    int       `json:"planDay" bson:"plan_day"`
	Section    string    `json:"section" bson:"section"`
	DeviceID   string    `json:"deviceId" bson:"device_id"`
	FragmentID string    `json:"fragmentId" bson:"fragment_id"`
	Sheet      int       `json:"sheet" bson:"sheet"`
	SVG        string    `json:"svg,omitempty" bson:"svg,omitempty"`
	Rev        int       `json:"rev" bson:"rev"`
	Queued     bool      `json:"queued" bson:"queued"`
	UpdatedAt  time.Time `json:"updatedAt" bson:"updated_at"`
}

func homeworkV2DeviceKey(owner, student string, day int, section, device string) string {
	return strings.Join([]string{owner, student, strconv.Itoa(day), section, device}, "|")
}

func homeworkV2DevFragKey(owner, student string, day int, section, device, fragment string) string {
	return strings.Join([]string{owner, student, strconv.Itoa(day), section, device, fragment}, "|")
}

func (a *App) putHomeworkV2PresenceHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	a.ensureHomeworkV2Indexes(r.Context())
	var body struct {
		StudentKey string `json:"studentKey"`
		PlanDay    int    `json:"planDay"`
		Section    string `json:"section"`
		DeviceID   string `json:"deviceId"`
		Label      string `json:"label"`
	}
	if err := decodeHomeworkV2JSON(r, &body, 4096); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	body.Section = strings.TrimSpace(body.Section)
	body.DeviceID = strings.TrimSpace(body.DeviceID)
	body.Label = strings.TrimSpace(body.Label)
	if body.PlanDay < homeworkV2FromDay || !eoschoolCurriculumSectionIDs[body.Section] || !homeworkV2DeviceID.MatchString(body.DeviceID) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if body.Label == "" {
		body.Label = "Aparato"
	}
	if len(body.Label) > 40 {
		body.Label = body.Label[:40]
	}
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	doc := homeworkV2DeviceDoc{
		ID:      homeworkV2DeviceKey(ownerID, studentKey, body.PlanDay, body.Section, body.DeviceID),
		OwnerID: ownerID, StudentKey: studentKey, PlanDay: body.PlanDay, Section: body.Section,
		DeviceID: body.DeviceID, Label: body.Label, SeenAt: time.Now().UTC(),
	}
	_, err := a.homeworkV2Devices().ReplaceOne(r.Context(), bson.M{"_id": doc.ID}, doc, options.Replace().SetUpsert(true))
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"device": doc})
}

func (a *App) putHomeworkV2FragmentHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	a.ensureHomeworkV2Indexes(r.Context())
	var body struct {
		StudentKey string `json:"studentKey"`
		PlanDay    int    `json:"planDay"`
		Section    string `json:"section"`
		DeviceID   string `json:"deviceId"`
		FragmentID string `json:"fragmentId"`
		Sheet      int    `json:"sheet"`
		SVG        string `json:"svg"`
		Queued     bool   `json:"queued"`
	}
	if err := decodeHomeworkV2JSON(r, &body, homeworkV2InkMax+4096); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	body.Section = strings.TrimSpace(body.Section)
	body.DeviceID = strings.TrimSpace(body.DeviceID)
	body.FragmentID = strings.TrimSpace(body.FragmentID)
	if body.PlanDay < homeworkV2FromDay || body.Sheet < 1 || !eoschoolCurriculumSectionIDs[body.Section] || !homeworkV2DeviceID.MatchString(body.DeviceID) || !homeworkV2ItemID.MatchString(body.FragmentID) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if strings.TrimSpace(body.SVG) != "" && !validHomeworkInkSVG(body.SVG) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	id := homeworkV2DevFragKey(ownerID, studentKey, body.PlanDay, body.Section, body.DeviceID, body.FragmentID)
	var prev homeworkV2DevFragDoc
	_ = a.homeworkV2DevFrags().FindOne(r.Context(), bson.M{"_id": id}).Decode(&prev)
	rev := prev.Rev + 1
	if rev < 1 {
		rev = 1
	}
	doc := homeworkV2DevFragDoc{
		ID: id, OwnerID: ownerID, StudentKey: studentKey, PlanDay: body.PlanDay, Section: body.Section,
		DeviceID: body.DeviceID, FragmentID: body.FragmentID, Sheet: body.Sheet, SVG: body.SVG,
		Rev: rev, Queued: body.Queued, UpdatedAt: time.Now().UTC(),
	}
	_, err := a.homeworkV2DevFrags().ReplaceOne(r.Context(), bson.M{"_id": id}, doc, options.Replace().SetUpsert(true))
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"fragment": doc})
}

func (a *App) getHomeworkV2FragmentsHandler(w http.ResponseWriter, r *http.Request) {
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	a.ensureHomeworkV2Indexes(r.Context())
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	planDay, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("planDay")))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	if planDay < homeworkV2FromDay || !eoschoolCurriculumSectionIDs[section] {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	devCur, err := a.homeworkV2Devices().Find(r.Context(), bson.M{"owner_id": ownerID, "student_key": studentKey, "plan_day": planDay, "section": section})
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	var devices []homeworkV2DeviceDoc
	_ = devCur.All(r.Context(), &devices)
	labels := map[string]string{}
	for _, device := range devices {
		labels[device.DeviceID] = device.Label
	}
	fragCur, err := a.homeworkV2DevFrags().Find(r.Context(), bson.M{"owner_id": ownerID, "student_key": studentKey, "plan_day": planDay, "section": section})
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	var frags []homeworkV2DevFragDoc
	_ = fragCur.All(r.Context(), &frags)
	works, _ := a.listHomeworkV2Work(r.Context(), ownerID, studentKey, planDay, section)
	canonical := map[string]string{}
	for _, work := range works {
		canonical[work.ItemID] = work.SVG
	}
	grouped := map[string][]map[string]any{}
	order := []string{}
	for _, frag := range frags {
		if _, seen := grouped[frag.FragmentID]; !seen {
			order = append(order, frag.FragmentID)
		}
		grouped[frag.FragmentID] = append(grouped[frag.FragmentID], map[string]any{
			"deviceId": frag.DeviceID,
			"label":    labels[frag.DeviceID],
			"rev":      frag.Rev,
			"queued":   frag.Queued,
			"svg":      frag.SVG,
			"sheet":    frag.Sheet,
		})
	}
	sort.Strings(order)
	groups := make([]map[string]any, 0, len(order))
	for _, id := range order {
		groups = append(groups, map[string]any{
			"fragmentId":   id,
			"canonicalSvg": canonical[id],
			"copies":       grouped[id],
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": devices, "groups": groups})
}

func (a *App) postHomeworkV2FragmentSetHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.requireV2User(w, r)
	if user == nil {
		return
	}
	var body struct {
		StudentKey string `json:"studentKey"`
		PlanDay    int    `json:"planDay"`
		Section    string `json:"section"`
		FragmentID string `json:"fragmentId"`
		DeviceID   string `json:"deviceId"`
	}
	if err := decodeHomeworkV2JSON(r, &body, 4096); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(body.StudentKey)
	body.Section = strings.TrimSpace(body.Section)
	body.FragmentID = strings.TrimSpace(body.FragmentID)
	body.DeviceID = strings.TrimSpace(body.DeviceID)
	if body.PlanDay < homeworkV2FromDay || !eoschoolCurriculumSectionIDs[body.Section] || !homeworkV2ItemID.MatchString(body.FragmentID) || !homeworkV2DeviceID.MatchString(body.DeviceID) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	_, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	var frag homeworkV2DevFragDoc
	err := a.homeworkV2DevFrags().FindOne(r.Context(), bson.M{"_id": homeworkV2DevFragKey(ownerID, studentKey, body.PlanDay, body.Section, body.DeviceID, body.FragmentID)}).Decode(&frag)
	if err == mongo.ErrNoDocuments {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	id := homeworkV2WorkID(ownerID, studentKey, body.PlanDay, body.Section, frag.Sheet, frag.FragmentID)
	var prev homeworkV2WorkDoc
	_ = a.homeworkV2Items().FindOne(r.Context(), bson.M{"_id": id}).Decode(&prev)
	rev := prev.Rev + 1
	if rev < 1 {
		rev = 1
	}
	now := time.Now().UTC()
	_, err = a.homeworkV2Items().UpdateOne(r.Context(), bson.M{"_id": id}, bson.M{
		"$set": bson.M{
			"owner_id": ownerID, "student_key": studentKey, "plan_day": body.PlanDay, "section": body.Section,
			"sheet": frag.Sheet, "item_id": frag.FragmentID, "svg": frag.SVG, "rev": rev, "updated_at": now,
		},
		"$setOnInsert": bson.M{"_id": id},
	}, options.Update().SetUpsert(true))
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	var saved homeworkV2WorkDoc
	if err = a.homeworkV2Items().FindOne(r.Context(), bson.M{"_id": id}).Decode(&saved); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"item": saved})
}
