package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/bsonrw"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	defaultAndroidShellPath = "/opt/apps/homeschoolvzla/android/shell.apk"
	androidShellFilename    = "homeschool-shell.apk"
	androidUICollection     = "android_ui_packs"
	androidUICurrentID      = "current"
	androidUIMaxBody        = 256 << 10
	androidUIMaxDepth       = 8
	androidUIMaxNodes       = 200
)

var (
	errAndroidUI          = errors.New("invalid android ui")
	errAndroidShellRefuse = errors.New("android shell path refused")
	errAndroidShellOpen   = errors.New("android shell open failed")
)

type androidUIResponse struct {
	Version     int    `json:"version"`
	PublishedAt string `json:"publishedAt"`
	Document    any    `json:"document"`
}

type androidUIStored struct {
	Version     int       `bson:"version"`
	PublishedAt time.Time `bson:"publishedAt"`
	Document    bson.Raw  `bson:"document"`
}

func (a *App) androidUIPacks() *mongo.Collection {
	return a.db.Collection(androidUICollection)
}

func (a *App) getAndroidShellHandler(w http.ResponseWriter, r *http.Request) {
	admin := a.requireAdminRead(w, r)
	if admin == nil {
		return
	}
	f, info, err := openAndroidShell()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, errAndroidShellRefuse) {
			a.writeSafeError(w, r, http.StatusNotFound, "not_found")
			return
		}
		a.mustLogf(r, "android_shell_open", "err", "open_failed")
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", "attachment; filename="+androidShellFilename)
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	if _, err = io.Copy(w, f); err != nil {
		a.mustLogf(r, "android_shell_stream", "err", "copy_failed")
		return
	}
	a.auditEvent(r, "android_shell_download", "ok", admin.ID)
}

func (a *App) getAndroidUIHandler(w http.ResponseWriter, r *http.Request) {
	admin := a.requireAdminRead(w, r)
	if admin == nil {
		return
	}
	resp, err := a.readAndroidUI(r)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "android_ui_read", "ok", admin.ID)
	writeJSON(w, http.StatusOK, resp)
}

func (a *App) putAndroidUIHandler(w http.ResponseWriter, r *http.Request) {
	if !a.validOrigin(r) || !a.validCSRF(r) {
		a.writeSafeError(w, r, http.StatusForbidden, "csrf_invalid")
		return
	}
	admin := a.requireAdminRead(w, r)
	if admin == nil {
		return
	}
	body := http.MaxBytesReader(w, r.Body, androidUIMaxBody)
	defer body.Close()
	raw, err := io.ReadAll(body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			a.writeSafeError(w, r, http.StatusRequestEntityTooLarge, "payload_too_large")
			return
		}
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	document, err := validateAndroidUIPack(raw)
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	resp, err := a.publishAndroidUI(r, document)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "android_ui_publish", "ok", admin.ID)
	writeJSON(w, http.StatusOK, resp)
}

func openAndroidShell() (*os.File, os.FileInfo, error) {
	path, ok := androidShellConfiguredPath()
	if !ok {
		return nil, nil, errAndroidShellRefuse
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, os.ErrNotExist
		}
		return nil, nil, errAndroidShellOpen
	}
	if !androidResolvedStays(filepath.Dir(path), resolved) {
		return nil, nil, errAndroidShellRefuse
	}
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, os.ErrNotExist
		}
		return nil, nil, errAndroidShellOpen
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, errAndroidShellOpen
	}
	if !info.Mode().IsRegular() {
		f.Close()
		return nil, nil, os.ErrNotExist
	}
	return f, info, nil
}

// androidShellConfiguredPath returns the single cleaned shell path.
// A ".." segment is refused before Clean can walk out of the directory.
func androidShellConfiguredPath() (string, bool) {
	raw := getenv("ANDROID_SHELL_PATH", defaultAndroidShellPath)
	if strings.ContainsRune(raw, 0) || androidHasDotDot(raw) {
		return "", false
	}
	cleaned := filepath.Clean(raw)
	base := filepath.Base(cleaned)
	if cleaned == "" || androidHasDotDot(cleaned) || !filepath.IsAbs(cleaned) || base == "." || base == ".." || base == string(filepath.Separator) {
		return "", false
	}
	return cleaned, true
}

func androidHasDotDot(p string) bool {
	p = strings.ReplaceAll(p, `\`, "/")
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			return true
		}
	}
	return false
}

func androidResolvedStays(parent, resolved string) bool {
	parentResolved, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(parentResolved, resolved)
	if err != nil || rel == "" || rel == "." || filepath.IsAbs(rel) {
		return false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

func (a *App) readAndroidUI(r *http.Request) (androidUIResponse, error) {
	var row androidUIStored
	err := a.androidUIPacks().FindOne(r.Context(), bson.M{"_id": androidUICurrentID}).Decode(&row)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return androidUIResponse{Version: 0, PublishedAt: "", Document: nil}, nil
	}
	if err != nil {
		return androidUIResponse{}, err
	}
	document, err := decodeAndroidDocument(row.Document)
	if err != nil {
		return androidUIResponse{}, err
	}
	return androidUIResponse{
		Version:     row.Version,
		PublishedAt: androidPublishedAt(row.PublishedAt),
		Document:    document,
	}, nil
}

func (a *App) publishAndroidUI(r *http.Request, document map[string]any) (androidUIResponse, error) {
	col := a.androidUIPacks()
	var current struct {
		Version int `bson:"version"`
	}
	err := col.FindOne(r.Context(), bson.M{"_id": androidUICurrentID}).Decode(&current)
	next := 1
	if err == nil {
		next = current.Version + 1
		if next < 1 {
			next = 1
		}
	} else if !errors.Is(err, mongo.ErrNoDocuments) {
		return androidUIResponse{}, err
	}
	published := time.Now().UTC()
	_, err = col.ReplaceOne(r.Context(), bson.M{"_id": androidUICurrentID}, bson.M{
		"_id":         androidUICurrentID,
		"version":     next,
		"publishedAt": published,
		"document":    document,
	}, options.Replace().SetUpsert(true))
	if err != nil {
		return androidUIResponse{}, err
	}
	return androidUIResponse{
		Version:     next,
		PublishedAt: androidPublishedAt(published),
		Document:    document,
	}, nil
}

func androidPublishedAt(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func decodeAndroidDocument(raw bson.Raw) (any, error) {
	if len(raw) == 0 {
		return nil, errAndroidUI
	}
	dec, err := bson.NewDecoder(bsonrw.NewBSONDocumentReader(raw))
	if err != nil {
		return nil, err
	}
	dec.DefaultDocumentM()
	var doc bson.M
	if err = dec.Decode(&doc); err != nil {
		return nil, err
	}
	return androidPlain(doc), nil
}

func androidPlain(v any) any {
	switch t := v.(type) {
	case bson.D:
		out := make(map[string]any, len(t))
		for _, el := range t {
			out[el.Key] = androidPlain(el.Value)
		}
		return out
	case bson.M:
		out := make(map[string]any, len(t))
		for key, val := range t {
			out[key] = androidPlain(val)
		}
		return out
	case bson.A:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = androidPlain(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = androidPlain(val)
		}
		return out
	default:
		return v
	}
}

func validateAndroidUIPack(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var payload any
	if err := dec.Decode(&payload); err != nil {
		return nil, errAndroidUI
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errAndroidUI
	}
	doc, ok := payload.(map[string]any)
	if !ok || len(doc) != 1 {
		return nil, errAndroidUI
	}
	root, ok := doc["root"]
	if !ok {
		return nil, errAndroidUI
	}
	var count int
	if err := validateAndroidNode(root, 1, &count); err != nil {
		return nil, err
	}
	return doc, nil
}

func validateAndroidNode(v any, depth int, count *int) error {
	if depth < 1 || depth > androidUIMaxDepth {
		return errAndroidUI
	}
	*count++
	if *count > androidUIMaxNodes {
		return errAndroidUI
	}
	node, ok := v.(map[string]any)
	if !ok {
		return errAndroidUI
	}
	typeName, ok := node["type"].(string)
	if !ok || !androidNodeType(typeName) {
		return errAndroidUI
	}
	for key, val := range node {
		if androidIsNumber(val) || !androidAllowedKey(typeName, key) {
			return errAndroidUI
		}
	}
	switch typeName {
	case "column", "row":
		if err := androidChildren(node, depth, count); err != nil {
			return err
		}
		if gap, exists := node["gap"]; exists {
			text, ok := gap.(string)
			if !ok || !androidSpaceToken(text) {
				return errAndroidUI
			}
		}
	case "card":
		if err := androidChildren(node, depth, count); err != nil {
			return err
		}
	case "text":
		role, ok := androidRequiredString(node, "role")
		if !ok || !androidTextRole(role) {
			return errAndroidUI
		}
		if _, ok = androidRequiredString(node, "value"); !ok {
			return errAndroidUI
		}
	case "button":
		if _, ok = androidRequiredString(node, "label"); !ok {
			return errAndroidUI
		}
		action, ok := androidRequiredString(node, "action")
		if !ok || !androidButtonAction(action) {
			return errAndroidUI
		}
		if action == "abrir-hoja-local" {
			for _, key := range []string{"studentKey", "planDay", "section"} {
				if !androidOptionalString(node, key) {
					return errAndroidUI
				}
			}
			return nil
		}
		if _, exists := node["studentKey"]; exists {
			return errAndroidUI
		}
		if _, exists := node["planDay"]; exists {
			return errAndroidUI
		}
		if _, exists := node["section"]; exists {
			return errAndroidUI
		}
	case "field":
		if _, ok = androidRequiredString(node, "label"); !ok {
			return errAndroidUI
		}
		if _, ok = androidRequiredString(node, "name"); !ok {
			return errAndroidUI
		}
	case "spacer":
		token, ok := androidRequiredString(node, "token")
		if !ok || !androidSpaceToken(token) {
			return errAndroidUI
		}
	case "icon":
		if _, ok = androidRequiredString(node, "name"); !ok {
			return errAndroidUI
		}
	default:
		return errAndroidUI
	}
	return nil
}

func androidChildren(node map[string]any, depth int, count *int) error {
	raw, ok := node["children"]
	if !ok {
		return errAndroidUI
	}
	kids, ok := raw.([]any)
	if !ok {
		return errAndroidUI
	}
	for _, kid := range kids {
		if err := validateAndroidNode(kid, depth+1, count); err != nil {
			return err
		}
	}
	return nil
}

func androidRequiredString(node map[string]any, key string) (string, bool) {
	val, ok := node[key]
	if !ok {
		return "", false
	}
	text, ok := val.(string)
	return text, ok
}

func androidOptionalString(node map[string]any, key string) bool {
	val, ok := node[key]
	if !ok {
		return true
	}
	_, ok = val.(string)
	return ok
}

func androidIsNumber(v any) bool {
	switch v.(type) {
	case json.Number, float32, float64, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, uintptr:
		return true
	default:
		return false
	}
}

func androidNodeType(name string) bool {
	switch name {
	case "column", "row", "text", "button", "field", "card", "spacer", "icon":
		return true
	default:
		return false
	}
}

func androidAllowedKey(nodeType, key string) bool {
	switch nodeType {
	case "column", "row":
		return key == "type" || key == "children" || key == "gap"
	case "card":
		return key == "type" || key == "children"
	case "text":
		return key == "type" || key == "role" || key == "value"
	case "button":
		return key == "type" || key == "label" || key == "action" || key == "studentKey" || key == "planDay" || key == "section"
	case "field":
		return key == "type" || key == "label" || key == "name"
	case "spacer":
		return key == "type" || key == "token"
	case "icon":
		return key == "type" || key == "name"
	default:
		return false
	}
}

func androidSpaceToken(value string) bool {
	switch value {
	case "space", "gap", "control":
		return true
	default:
		return false
	}
}

func androidTextRole(value string) bool {
	switch value {
	case "title", "body", "meta":
		return true
	default:
		return false
	}
}

func androidButtonAction(value string) bool {
	switch value {
	case "none", "refresh-pack", "guardar", "abrir-hoja-local", "encolar":
		return true
	default:
		return false
	}
}
