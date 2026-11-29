package main

import (
	"context"
	"embed"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

//go:embed data/curriculum.json
var curriculumFS embed.FS

var mustLog = os.Getenv("MUST_LOG") == "true"

type App struct {
	db         *mongo.Database
	mediaRoot  string
	jwtSecret  []byte
	issuer     string
	adminEmail string
	csrf       map[string]string
	curriculum curriculumDoc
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
	app := &App{
		db:         client.Database(getenv("MONGODB_DB", "homeschoolvzla")),
		mediaRoot:  getenv("MEDIA_ROOT", "/var/www/homeschoolvzla.com/media"),
		jwtSecret:  []byte(os.Getenv("JWT_SECRET")),
		issuer:     getenv("JWT_ISSUER", "https://homeschoolvzla.com"),
		adminEmail: strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))),
		csrf:       map[string]string{},
	}
	if len(app.jwtSecret) < 16 {
		log.Fatal("JWT_SECRET is required")
	}
	raw, err := curriculumFS.ReadFile("data/curriculum.json")
	if err != nil {
		log.Fatal(err)
	}
	if err = json.Unmarshal(raw, &app.curriculum); err != nil {
		log.Fatal(err)
	}
	if err = app.ensureAdmin(context.Background()); err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", app.health)
	mux.HandleFunc("GET /api/auth/csrf", app.csrfHandler)
	mux.HandleFunc("POST /api/auth/login", app.login)
	mux.HandleFunc("POST /api/auth/logout", app.logout)
	mux.HandleFunc("POST /api/auth/refresh", app.refresh)
	mux.HandleFunc("GET /api/auth/me", app.me)
	mux.HandleFunc("POST /api/auth/register", app.register)
	mux.HandleFunc("GET /api/eoschool/curriculum/students", app.listStudents)
	mux.HandleFunc("POST /api/eoschool/curriculum/students", app.createStudent)
	mux.HandleFunc("DELETE /api/eoschool/curriculum/students/{studentKey}", app.deleteStudent)
	mux.HandleFunc("GET /api/eoschool/curriculum/progress", app.getProgress)
	mux.HandleFunc("PATCH /api/eoschool/curriculum/progress/sections", app.patchSection)
	mux.HandleFunc("PUT /api/eoschool/curriculum/semester-works", app.putSemester)
	mux.HandleFunc("PUT /api/eoschool/curriculum/outings", app.putOutings)
	mux.HandleFunc("POST /api/eoschool/curriculum/activities/photo", app.postActivityPhoto)
	mux.HandleFunc("GET /api/eoschool/curriculum/tutors", app.listTutors)
	mux.HandleFunc("PUT /api/eoschool/curriculum/tutors/{userId}/students", app.assignTutor)
	mux.HandleFunc("POST /api/eoschool/curriculum/week-preview", app.weekPDF)
	addr := "127.0.0.1:" + port
	log.Printf("listening %s", addr)
	if err = http.ListenAndServe(addr, app.withID(mux)); err != nil {
		log.Fatal(err)
	}
}

func (a *App) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := a.db.Client().Ping(ctx, nil); err != nil {
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "The service is unavailable.")
		return
	}
	writeJSON(w, r, http.StatusOK, bson.M{"ok": true})
}

func getenv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
