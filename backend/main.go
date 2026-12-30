package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/EduardoOsteicoechea/homeschoolvzla.com/backend/pkg/pdf"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var mustLog = os.Getenv("MUST_LOG") == "true"

type App struct {
	db         *mongo.Database
	store      *mongoStore
	mediaRoot  string
	jwtSecret  []byte
	issuer     string
	adminEmail string

	eoschoolCurriculum    EoschoolCurriculumProgressStore
	homeworkInk           EoschoolHomeworkInkStore
	homeworkLock          EoschoolHomeworkLockStore
	sheetUnits            sheetUnitStore
	answerInk             answerStore
	unitHub               *unitHub
	inkRooms              *inkHub
	unitQueue             chan unitJob
	curriculumMaterials   EoschoolCurriculumMaterialsStore
	curriculumMaterialsFS *eoschoolCurriculumMaterialsFS
	eoschoolStudentsFS    *eoschoolCurriculumStudentsFS
	curriculumTutors      EoschoolCurriculumTutorStore
	s3media               *s3Media
}

func main() {
	port := getenv("PORT", "8088")
	uri := os.Getenv("MONGODB_URI")
	if uri == "" {
		log.Fatal("MONGODB_URI is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		log.Fatal(err)
	}
	db := client.Database(getenv("MONGODB_DB", "homeschoolvzla"))
	store := &mongoStore{db: db}
	mediaRoot := getenv("MEDIA_ROOT", "/var/www/homeschoolvzla.com/media")
	app := &App{
		db:         db,
		store:      store,
		mediaRoot:  mediaRoot,
		jwtSecret:  []byte(os.Getenv("JWT_SECRET")),
		issuer:     getenv("JWT_ISSUER", "https://homeschoolvzla.com"),
		adminEmail: strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))),

		eoschoolCurriculum:    newEoschoolCurriculumProgressStore(store),
		homeworkInk:           newEoschoolHomeworkInkStore(store),
		homeworkLock:          newEoschoolHomeworkLockStore(store),
		sheetUnits:            newSheetUnitStore(store),
		answerInk:             newAnswerStore(store),
		unitHub:               newUnitHub(),
		inkRooms:              newInkHub(),
		unitQueue:             make(chan unitJob, 32),
		curriculumMaterials:   newEoschoolCurriculumMaterialsStore(store),
		curriculumMaterialsFS: newEoschoolCurriculumMaterialsFS(mediaRoot),
		eoschoolStudentsFS:    newEoschoolCurriculumStudentsFS(mediaRoot),
		curriculumTutors:      newEoschoolCurriculumTutorStore(store),
	}
	if len(app.jwtSecret) < 16 {
		log.Fatal("JWT_SECRET is required")
	}
	boot, bootCancel := context.WithTimeout(context.Background(), 30*time.Second)
	media, err := newS3Media(boot)
	if err != nil {
		log.Fatal("s3 media: ", err)
	}
	app.s3media = media
	pdf.PublishedLayout = app.publishedSheetLayout
	pdf.LayoutBytes = app.layoutImageBytes
	if media == nil {
		log.Print("s3 media disabled")
	} else {
		log.Print("s3 media enabled")
	}
	defer bootCancel()
	if _, err = app.users().Indexes().CreateOne(boot, mongo.IndexModel{Keys: bson.D{{Key: "email", Value: 1}}, Options: options.Index().SetUnique(true)}); err != nil {
		log.Fatal(err)
	}
	if _, err = app.passwordResets().Indexes().CreateOne(boot, mongo.IndexModel{Keys: bson.D{{Key: "expires", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0)}); err != nil {
		log.Fatal(err)
	}
	if _, err = app.users().Indexes().CreateOne(boot, mongo.IndexModel{Keys: bson.D{{Key: "username", Value: 1}}, Options: options.Index().SetUnique(true).SetSparse(true)}); err != nil {
		log.Fatal(err)
	}
	if _, err = app.apiKeys().Indexes().CreateOne(boot, mongo.IndexModel{Keys: bson.D{{Key: "tokenHash", Value: 1}}, Options: options.Index().SetUnique(true)}); err != nil {
		log.Fatal(err)
	}
	if _, err = app.sheetLayouts().Indexes().CreateOne(boot, mongo.IndexModel{Keys: bson.D{{Key: "day", Value: 1}, {Key: "section", Value: 1}}, Options: options.Index().SetUnique(true)}); err != nil {
		log.Fatal(err)
	}
	if _, err = app.logicNoderSessions().Indexes().CreateOne(boot, mongo.IndexModel{Keys: bson.D{{Key: "userId", Value: 1}, {Key: "updatedAt", Value: -1}}}); err != nil {
		log.Fatal(err)
	}
	if err = app.ensureAdmin(boot); err != nil {
		log.Fatal(err)
	}
	if err = app.adoptMigratedOwner(boot); err != nil {
		log.Fatal(err)
	}
	if err = app.ensureAdminSelfStudent(boot); err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", app.health)
	mux.HandleFunc("GET /api/health", app.health)
	mux.HandleFunc("GET /api/ereport/embed", app.getEreportEmbedHandler)
	mux.HandleFunc("GET /api/auth/csrf", app.csrfHandler)
	mux.HandleFunc("POST /api/auth/login", app.login)
	mux.HandleFunc("POST /api/client-event", app.postClientEvent)
	mux.HandleFunc("POST /api/auth/logout", app.logout)
	mux.HandleFunc("POST /api/auth/refresh", app.refresh)
	mux.HandleFunc("GET /api/auth/me", app.me)
	mux.HandleFunc("PUT /api/auth/last-class", app.putLastClass)
	mux.HandleFunc("PATCH /api/auth/profile", app.patchProfile)
	mux.HandleFunc("POST /api/auth/password-reset", app.sendPasswordReset)
	mux.HandleFunc("POST /api/auth/password-reset/confirm", app.confirmPasswordReset)
	mux.HandleFunc("POST /api/auth/profile/photo", app.postProfilePhoto)
	mux.HandleFunc("GET /api/auth/profile/photo", app.getProfilePhoto)
	mux.HandleFunc("POST /api/auth/register", app.register)
	mux.HandleFunc("GET /api/auth/api-keys", app.listAPIKeysHandler)
	mux.HandleFunc("POST /api/auth/api-keys", app.createAPIKeyHandler)
	mux.HandleFunc("POST /api/auth/api-keys/{id}/revoke", app.revokeAPIKeyHandler)

	mux.HandleFunc("GET /api/eoschool/curriculum/students", app.listEoschoolCurriculumStudentsHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/students", app.createEoschoolCurriculumStudentHandler)
	mux.HandleFunc("PATCH /api/eoschool/curriculum/students/{studentKey}", app.patchEoschoolCurriculumStudentHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/students/{studentKey}/account", app.putEoschoolChildAccountHandler)
	mux.HandleFunc("DELETE /api/eoschool/curriculum/students/{studentKey}", app.deleteEoschoolCurriculumStudentHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/students/{studentKey}/photo", app.getEoschoolCurriculumStudentPhotoHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/tutors", app.listEoschoolCurriculumTutorsHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/my-tutors", app.listCoordinatorTutorsHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/tutors/{userId}/students", app.putEoschoolCurriculumTutorStudentsHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/accounts/{userId}/tutors", app.putEoschoolCoordinatorTutorsHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/accounts/{userId}/student", app.putEoschoolStudentLinkHandler)
	mux.HandleFunc("PATCH /api/eoschool/curriculum/accounts/{userId}", app.patchEoschoolAccountHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/progress", app.getEoschoolCurriculumProgressHandler)
	mux.HandleFunc("PATCH /api/eoschool/curriculum/progress/sections", app.patchEoschoolCurriculumSectionHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/semester-works", app.putEoschoolSemesterWorksHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/outings", app.putEoschoolOutingsHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/outings/image", app.postEoschoolOutingImageHandler)
	mux.HandleFunc("DELETE /api/eoschool/curriculum/outings/image", app.deleteEoschoolOutingImageHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/outings/image", app.getEoschoolOutingImageHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/activities/photo", app.postEoschoolCurriculumActivityPhotoHandler)
	mux.HandleFunc("DELETE /api/eoschool/curriculum/activities/photo", app.deleteEoschoolCurriculumActivityPhotoHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/activities/photo", app.getEoschoolCurriculumActivityPhotoHandler)
	mux.HandleFunc("PATCH /api/eoschool/curriculum/activities/score", app.patchEoschoolCurriculumActivityScoreHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/activities/record", app.putEoschoolCurriculumActivityRecordHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/review-criteria", app.getReviewCriteriaHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/review-criteria", app.putReviewCriteriaHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/review-class-criteria", app.getReviewClassCriteriaHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/review-class-criteria", app.putReviewClassCriteriaHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/comparison", app.getEoschoolComparisonHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/comparison/sheet", app.getEoschoolComparisonSheetHandler)
	go func() {
		for job := range app.unitQueue {
			app.runSheetUnit(job)
		}
	}()

	mux.HandleFunc("GET /api/eoschool/curriculum/sheet-layout", app.getSheetLayoutHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/sheet-layout", app.putSheetLayoutHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/sheet-layout/preview", app.previewSheetLayoutHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/sheet-layout/image", app.postSheetLayoutImageHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/sheet-layout/image", app.getSheetLayoutImageHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework", app.getEoschoolHomeworkHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/homework/unit", app.putSheetUnitHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework/unit", app.getSheetUnitHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework/units", app.getSheetUnitRevsHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework/units/events", app.sheetUnitEventsHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/homework/answer", app.putAnswerHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework/answer", app.getAnswerHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework/ink", app.inkRoomHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework/ink", app.inkRoomPostHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework/save", app.getEoschoolHomeworkSaveHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/homework", app.putEoschoolHomeworkHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/homework/time", app.putHomeworkTimeHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework/lock", app.postEoschoolHomeworkLockHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework/review", app.postHomeworkReviewHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework/review", app.getHomeworkReviewHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework/review-region", app.postHomeworkReviewRegionHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework/review-cancel", app.postHomeworkReviewCancelHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework/deepseek-balance", app.getDeepSeekBalanceHandler)
	mux.HandleFunc("POST /api/chat/scribe-token", app.postScribeToken)
	mux.HandleFunc("POST /api/chat", app.postChat)
	mux.HandleFunc("POST /api/chat/revision", app.postChatRevision)
	mux.HandleFunc("POST /api/chat/speak", app.postChatSpeak)
	mux.HandleFunc("POST /api/chat/dictate/speak", app.postDictateSpeak)
	mux.HandleFunc("POST /api/chat/dictate/check", app.postDictateCheck)
	mux.HandleFunc("POST /api/eoschool/curriculum/archive", app.postCurriculumArchiveHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/archive/cancel", app.postCurriculumArchiveCancelHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/archive", app.getCurriculumArchiveHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework/attempts", app.getHomeworkAttemptsHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework/attempt", app.postHomeworkAttemptHandler)
	mux.HandleFunc("GET /api/v1/docs", app.getHomeworkDocsHandler)
	mux.HandleFunc("GET /api/v1/homework/tasks", app.getHomeworkTasksHandler)
	mux.HandleFunc("GET /api/v1/homework/sheets", app.getHomeworkSheetsHandler)
	mux.HandleFunc("GET /api/v1/homework/photo", app.getHomeworkPhotoHandler)
	mux.HandleFunc("PUT /api/v1/homework/review", app.putHomeworkReviewHandler)
	mux.HandleFunc("GET /api/v1/homework/review-log", app.getHomeworkReviewLogHandler)
	mux.HandleFunc("POST /api/v1/homework/evidence", app.postHomeworkEvidenceHandler)
	mux.HandleFunc("PUT /api/v1/homework/attempt-drawing", app.putHomeworkAttemptDrawingHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework-v2", app.getHomeworkV2Handler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework-v2/item", app.getHomeworkV2ItemHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/homework-v2/item", app.putHomeworkV2ItemHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework-v2/review-item", app.postHomeworkV2ReviewItemHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework-v2/rebuttal", app.postHomeworkV2RebuttalHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework-v2/rebuttal-photo", app.getHomeworkV2RebuttalPhotoHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework-v2/photo", app.postHomeworkV2PhotoHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework-v2/photo", app.getHomeworkV2PhotoHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework-v2/sheet", app.getHomeworkV2SheetHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/homework-v2/sheet", app.putHomeworkV2SheetHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework-v2/generate", app.postHomeworkV2GenerateHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework-v2/from-json", app.postHomeworkV2FromJSONHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework-v2/class-json", app.postHomeworkV2ClassJSONHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework-v2/class-json", app.getHomeworkV2ClassJSONHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework-v2/publish", app.postHomeworkV2PublishHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework-v2/marketplace", app.getHomeworkV2MarketplaceHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/homework-v2/assign", app.putHomeworkV2AssignHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework-v2/offer", app.postHomeworkV2OfferHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework-v2/message", app.postHomeworkV2MessageHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework-v2/request", app.postHomeworkV2RequestHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework-v2/tutor", app.postHomeworkV2TutorHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework-v2/xray", app.getHomeworkV2XrayHandler)
	mux.HandleFunc("GET /api/logic-noder/sessions", app.listLogicNoderSessionsHandler)
	mux.HandleFunc("POST /api/logic-noder/sessions", app.createLogicNoderSessionHandler)
	mux.HandleFunc("GET /api/logic-noder/sessions/{id}", app.getLogicNoderSessionHandler)
	mux.HandleFunc("PUT /api/logic-noder/sessions/{id}", app.putLogicNoderSessionHandler)
	mux.HandleFunc("POST /api/logic-noder/sessions/{id}/conclude", app.postLogicNoderConcludeHandler)
	mux.HandleFunc("POST /api/logic-noder/sessions/{id}/analyze", app.postLogicNoderAnalyzeHandler)
	mux.HandleFunc("POST /api/logic-noder/sessions/{id}/read", app.postLogicNoderReadHandler)
	mux.HandleFunc("POST /api/logic-noder/sessions/{id}/nodes/{node}/image", app.postLogicNoderImageHandler)
	mux.HandleFunc("GET /api/logic-noder/sessions/{id}/nodes/{node}/image", app.getLogicNoderImageHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/homework-v2/presence", app.putHomeworkV2PresenceHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/homework-v2/fragments", app.getHomeworkV2FragmentsHandler)
	mux.HandleFunc("PUT /api/eoschool/curriculum/homework-v2/fragment", app.putHomeworkV2FragmentHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/homework-v2/fragment/set", app.postHomeworkV2FragmentSetHandler)
	mux.HandleFunc("GET /api/auth/users/{id}/services", app.getUserServicesHandler)
	mux.HandleFunc("PUT /api/auth/users/{id}/services", app.putUserServicesHandler)
	mux.HandleFunc("POST /api/v1/homework-v2/generate", app.postHomeworkV2APIGenerateHandler)
	mux.HandleFunc("POST /api/v1/homework-v2/sheet", app.postHomeworkV2APISheetHandler)
	mux.HandleFunc("PUT /api/v1/homework-v2/sheet", app.putHomeworkV2APISheetHandler)
	mux.HandleFunc("POST /api/v1/homework-v2/publish", app.postHomeworkV2APIPublishHandler)
	mux.HandleFunc("POST /api/v1/homework-v2/from-json", app.postHomeworkV2APIFromJSONHandler)
	mux.HandleFunc("POST /api/v1/homework-v2/class-json", app.postHomeworkV2APIClassJSONHandler)
	mux.HandleFunc("GET /api/v1/homework-v2/class-json", app.getHomeworkV2APIClassJSONHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/day-preview", app.postEoschoolMPPECurriculumDayPreviewHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/class-retry", app.postEoschoolClassRetryPDFHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/week-preview", app.postEoschoolMPPECurriculumWeekPreviewHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/portfolio-sheets", app.getPortfolioSheetsHandler)
	mux.HandleFunc("GET /api/eoschool/curriculum/portfolio-sheets/image", app.getPortfolioSheetImageHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/portfolio-preview", app.postEoschoolMPPECurriculumPortfolioPreviewHandler)
	mux.HandleFunc("POST /api/eoschool/curriculum/semester-work-preview", app.postEoschoolSemesterWorkPreviewHandler)
	mux.HandleFunc("GET /api/eoschool/arithpack/days", app.listArithpackDaysHandler)
	mux.HandleFunc("POST /api/eoschool/arithpack/days", app.postArithpackDayHandler)
	mux.HandleFunc("GET /api/eoschool/arithpack/backup", app.getArithpackBackupHandler)
	mux.HandleFunc("GET /api/eoschool/arithpack/days/{day}/photos/{name}", app.getArithpackPhotoHandler)
	mux.HandleFunc("GET /api/android/shell", app.getAndroidShellHandler)
	mux.HandleFunc("GET /api/android/ui", app.getAndroidUIHandler)
	mux.HandleFunc("PUT /api/android/ui", app.putAndroidUIHandler)
	mux.HandleFunc("POST /api/android/logs", app.postAndroidLogsHandler)
	mux.HandleFunc("GET /api/v1/android/logs", app.getAndroidLogsHandler)

	addr := "127.0.0.1:" + port
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("listening %s", addr)
	go func() {
		census, censusCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer censusCancel()
		app.logMigratedCounts(census)
	}()
	go app.publishSavedSheets()
	srv := &http.Server{Addr: addr, Handler: app.withID(mux), ReadHeaderTimeout: 10 * time.Second}
	if err = srv.Serve(ln); err != nil {
		log.Fatal(err)
	}
}

func (a *App) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := a.db.Client().Ping(ctx, nil); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, bson.M{"ok": true})
}

func getenv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
