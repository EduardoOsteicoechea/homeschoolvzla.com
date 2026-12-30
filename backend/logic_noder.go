package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	colLogicNoderSessions = "logic_noder_sessions"
	logicNoderMaxBody     = 8 << 20
	logicNoderMaxNodes    = 80
	logicNoderMaxWires    = 160
	logicNoderMaxInputs   = 40
	logicNoderMaxSVG      = 400000
	logicNoderMaxText     = 4000
	logicNoderMaxFrames   = 40
	logicNoderPadW        = 80.0
	logicNoderPadH        = 36.0
)

type logicNoderNode struct {
	ID        string  `json:"id" bson:"id"`
	Kind      string  `json:"kind" bson:"kind"`
	X         float64 `json:"x" bson:"x"`
	Y         float64 `json:"y" bson:"y"`
	SVG       string  `json:"svg" bson:"svg"`
	Title     string  `json:"title,omitempty" bson:"title,omitempty"`
	WriteMode string  `json:"writeMode,omitempty" bson:"writeMode,omitempty"`
	Text      string  `json:"text,omitempty" bson:"text,omitempty"`
	ImageKey  string  `json:"imageKey,omitempty" bson:"imageKey,omitempty"`
	ReadText  string  `json:"readText,omitempty" bson:"readText,omitempty"`
}

type logicNoderFrame struct {
	ID    string   `json:"id" bson:"id"`
	Name  string   `json:"name" bson:"name"`
	Nodes []string `json:"nodes" bson:"nodes"`
}

type logicNoderWire struct {
	ID   string `json:"id" bson:"id"`
	From string `json:"from" bson:"from"`
	To   string `json:"to" bson:"to"`
}

type logicNoderSession struct {
	ID                  string            `json:"id" bson:"_id"`
	UserID              string            `json:"-" bson:"userId"`
	Title               string            `json:"title" bson:"title"`
	Nodes               []logicNoderNode  `json:"nodes" bson:"nodes"`
	Wires               []logicNoderWire  `json:"wires" bson:"wires"`
	Frames              []logicNoderFrame `json:"frames" bson:"frames"`
	Selected            []string          `json:"selected" bson:"selected"`
	Inputs              []string          `json:"inputs" bson:"inputs"`
	GeneratedConclusion string            `json:"generatedConclusion" bson:"generatedConclusion"`
	Score               *int              `json:"score" bson:"score"`
	Reasoning           string            `json:"reasoning,omitempty" bson:"reasoning,omitempty"`
	CreatedAt           time.Time         `json:"createdAt" bson:"createdAt"`
	UpdatedAt           time.Time         `json:"updatedAt" bson:"updatedAt"`
}

type logicNoderSessionSummary struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Score     *int      `json:"score"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (a *App) logicNoderSessions() *mongo.Collection {
	return a.db.Collection(colLogicNoderSessions)
}

func logicNoderKindOK(kind string) bool {
	switch kind {
	case "premise", "hermeneutic", "premiseSet", "hermeneuticSet", "statement", "conclusion", "analysis":
		return true
	}
	return false
}

func logicNoderIDOK(id string) bool {
	if n := len(id); n < 8 || n > 64 {
		return false
	}
	for _, r := range id {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

func readLogicNoderJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, logicNoderMaxBody))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func clipLogicNoderText(s string, max int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max])
}

func sanitizeLogicNoderSession(in logicNoderSession) (logicNoderSession, error) {
	out := logicNoderSession{
		Title:               clipLogicNoderText(in.Title, 120),
		GeneratedConclusion: clipLogicNoderText(in.GeneratedConclusion, logicNoderMaxText),
		Reasoning:           clipLogicNoderText(in.Reasoning, logicNoderMaxText),
		Score:               in.Score,
	}
	if out.Title == "" {
		out.Title = "Sesión"
	}
	if in.Score != nil {
		score := *in.Score
		if score < 0 {
			score = 0
		}
		if score > 100 {
			score = 100
		}
		out.Score = &score
	}
	if len(in.Nodes) > logicNoderMaxNodes || len(in.Wires) > logicNoderMaxWires || len(in.Inputs) > logicNoderMaxInputs || len(in.Frames) > logicNoderMaxFrames {
		return out, fmt.Errorf("limit")
	}
	seen := map[string]logicNoderNode{}
	for _, node := range in.Nodes {
		if !logicNoderIDOK(node.ID) || !logicNoderKindOK(node.Kind) {
			return out, fmt.Errorf("node")
		}
		if _, ok := seen[node.ID]; ok {
			return out, fmt.Errorf("dup")
		}
		if math.IsNaN(node.X) || math.IsNaN(node.Y) || math.IsInf(node.X, 0) || math.IsInf(node.Y, 0) {
			return out, fmt.Errorf("pos")
		}
		svg := strings.TrimSpace(node.SVG)
		if len(svg) > logicNoderMaxSVG {
			return out, fmt.Errorf("svg")
		}
		mode := strings.TrimSpace(node.WriteMode)
		if mode != "keys" {
			mode = "ink"
		}
		imageKey := strings.TrimSpace(node.ImageKey)
		if imageKey != "" && !validS3ObjectKey(imageKey) {
			return out, fmt.Errorf("image")
		}
		title := clipLogicNoderText(node.Title, 80)
		if node.Kind == "statement" {
			title = "Enunciado para análisis"
		}
		if node.Kind == "analysis" {
			title = "Análisis de enunciado"
		}
		clean := logicNoderNode{
			ID:        node.ID,
			Kind:      node.Kind,
			X:         node.X,
			Y:         node.Y,
			SVG:       svg,
			Title:     title,
			WriteMode: mode,
			Text:      clipLogicNoderText(node.Text, logicNoderMaxText),
			ImageKey:  imageKey,
			ReadText:  clipLogicNoderText(node.ReadText, logicNoderMaxText),
		}
		seen[node.ID] = clean
		out.Nodes = append(out.Nodes, clean)
	}
	wireSeen := map[string]bool{}
	for _, wire := range in.Wires {
		if !logicNoderIDOK(wire.ID) || wireSeen[wire.ID] {
			return out, fmt.Errorf("wire")
		}
		from, okFrom := seen[wire.From]
		to, okTo := seen[wire.To]
		if !okFrom || !okTo || !logicNoderWireOK(from.Kind, to.Kind) {
			return out, fmt.Errorf("link")
		}
		wireSeen[wire.ID] = true
		out.Wires = append(out.Wires, logicNoderWire{ID: wire.ID, From: wire.From, To: wire.To})
	}
	if err := logicNoderGraphOK(out.Nodes, out.Wires); err != nil {
		return out, err
	}
	for _, input := range in.Inputs {
		text := clipLogicNoderText(input, 500)
		out.Inputs = append(out.Inputs, text)
	}
	frameSeen := map[string]bool{}
	for _, frame := range in.Frames {
		if !logicNoderIDOK(frame.ID) || frameSeen[frame.ID] {
			return out, fmt.Errorf("frame")
		}
		members := []string{}
		memberSeen := map[string]bool{}
		for _, id := range frame.Nodes {
			if _, ok := seen[id]; !ok || memberSeen[id] {
				continue
			}
			memberSeen[id] = true
			members = append(members, id)
		}
		if len(members) == 0 {
			continue
		}
		frameSeen[frame.ID] = true
		name := clipLogicNoderText(frame.Name, 80)
		if name == "" {
			name = "Marco"
		}
		out.Frames = append(out.Frames, logicNoderFrame{ID: frame.ID, Name: name, Nodes: members})
	}
	selectedSeen := map[string]bool{}
	for _, id := range in.Selected {
		if _, ok := seen[id]; !ok || selectedSeen[id] {
			continue
		}
		selectedSeen[id] = true
		out.Selected = append(out.Selected, id)
	}
	if out.Nodes == nil {
		out.Nodes = []logicNoderNode{}
	}
	if out.Wires == nil {
		out.Wires = []logicNoderWire{}
	}
	if out.Inputs == nil {
		out.Inputs = []string{}
	}
	if out.Frames == nil {
		out.Frames = []logicNoderFrame{}
	}
	if out.Selected == nil {
		out.Selected = []string{}
	}
	return out, nil
}

func logicNoderWireOK(fromKind, toKind string) bool {
	switch toKind {
	case "premiseSet":
		return fromKind == "premise"
	case "hermeneuticSet":
		return fromKind == "hermeneutic"
	case "conclusion", "analysis":
		return fromKind == "premiseSet" || fromKind == "hermeneuticSet" || fromKind == "statement"
	}
	return false
}

func logicNoderGraphOK(nodes []logicNoderNode, wires []logicNoderWire) error {
	byID := map[string]logicNoderNode{}
	for _, node := range nodes {
		byID[node.ID] = node
	}
	inCount := map[string]map[string]int{}
	pair := map[string]bool{}
	for _, wire := range wires {
		key := wire.From + ">" + wire.To
		if pair[key] {
			return fmt.Errorf("dup-wire")
		}
		pair[key] = true
		to := byID[wire.To]
		from := byID[wire.From]
		if inCount[wire.To] == nil {
			inCount[wire.To] = map[string]int{}
		}
		inCount[wire.To][from.Kind]++
		if to.Kind == "conclusion" || to.Kind == "analysis" {
			if inCount[wire.To]["premiseSet"] > 1 || inCount[wire.To]["hermeneuticSet"] > 1 || inCount[wire.To]["statement"] > 1 {
				return fmt.Errorf("conclusion-inputs")
			}
		}
	}
	return nil
}

func (a *App) logicNoderUser(w http.ResponseWriter, r *http.Request) *User {
	user := a.sessionUser(r)
	if user == nil {
		a.writeSafeError(w, r, http.StatusUnauthorized, "unauthorized")
		return nil
	}
	return user
}

func (a *App) listLogicNoderSessionsHandler(w http.ResponseWriter, r *http.Request) {
	user := a.logicNoderUser(w, r)
	if user == nil {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	opts := options.Find().SetSort(bson.D{{Key: "updatedAt", Value: -1}}).SetLimit(80).SetProjection(bson.M{
		"title": 1, "score": 1, "updatedAt": 1,
	})
	cur, err := a.logicNoderSessions().Find(ctx, bson.M{"userId": user.ID}, opts)
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	defer cur.Close(ctx)
	out := []logicNoderSessionSummary{}
	for cur.Next(ctx) {
		var row logicNoderSession
		if cur.Decode(&row) != nil {
			continue
		}
		out = append(out, logicNoderSessionSummary{ID: row.ID, Title: row.Title, Score: row.Score, UpdatedAt: row.UpdatedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

func (a *App) createLogicNoderSessionHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.logicNoderUser(w, r)
	if user == nil {
		return
	}
	now := time.Now().UTC()
	doc := logicNoderSession{
		ID:        randomID(16),
		UserID:    user.ID,
		Title:     "Sesión " + now.Format("2006-01-02 15:04"),
		Nodes:     []logicNoderNode{},
		Wires:     []logicNoderWire{},
		Frames:    []logicNoderFrame{},
		Selected:  []string{},
		Inputs:    []string{},
		CreatedAt: now,
		UpdatedAt: now,
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	if _, err := a.logicNoderSessions().InsertOne(ctx, doc); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	a.auditEvent(r, "logic_noder_create", "ok", user.ID)
	writeJSON(w, http.StatusOK, doc)
}

func (a *App) getLogicNoderSessionHandler(w http.ResponseWriter, r *http.Request) {
	user := a.logicNoderUser(w, r)
	if user == nil {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if !logicNoderIDOK(id) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	var doc logicNoderSession
	err := a.logicNoderSessions().FindOne(ctx, bson.M{"_id": id, "userId": user.ID}).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	logicNoderRenameStatement(&doc)
	writeJSON(w, http.StatusOK, doc)
}

func logicNoderRenameStatement(doc *logicNoderSession) {
	for i := range doc.Nodes {
		if doc.Nodes[i].Kind == "statement" {
			doc.Nodes[i].Title = "Enunciado para análisis"
		}
		if doc.Nodes[i].Kind == "analysis" {
			doc.Nodes[i].Title = "Análisis de enunciado"
		}
	}
}

func (a *App) putLogicNoderSessionHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.logicNoderUser(w, r)
	if user == nil {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if !logicNoderIDOK(id) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var body logicNoderSession
	if err := readLogicNoderJSON(w, r, &body); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	clean, err := sanitizeLogicNoderSession(body)
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	for _, node := range clean.Nodes {
		if node.ImageKey != "" && !logicNoderImageKeyOK(user.ID, id, node.ID, node.ImageKey) {
			a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	now := time.Now().UTC()
	res, err := a.logicNoderSessions().UpdateOne(ctx, bson.M{"_id": id, "userId": user.ID}, bson.M{"$set": bson.M{
		"title":               clean.Title,
		"nodes":               clean.Nodes,
		"wires":               clean.Wires,
		"frames":              clean.Frames,
		"selected":            clean.Selected,
		"inputs":              clean.Inputs,
		"generatedConclusion": clean.GeneratedConclusion,
		"score":               clean.Score,
		"reasoning":           clean.Reasoning,
		"updatedAt":           now,
	}})
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if res.MatchedCount == 0 {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	var stored logicNoderSession
	if err = a.logicNoderSessions().FindOne(ctx, bson.M{"_id": id, "userId": user.ID}).Decode(&stored); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	writeJSON(w, http.StatusOK, stored)
}

func logicNoderExtractJSON(text string) string {
	text = strings.TrimSpace(text)
	if m := reviewJSONFence.FindStringSubmatch(text); len(m) == 2 {
		return strings.TrimSpace(m[1])
	}
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start >= 0 && end > start {
		return text[start : end+1]
	}
	return text
}

func logicNoderSystem(inputs []string, task string) string {
	var b strings.Builder
	b.WriteString("Eres el analista de Logic Noder. Lees la letra manuscrita, el texto de teclado y las imágenes de cada nota. ")
	b.WriteString("Las premisas pueden ir a mano, con una imagen o escritas con el teclado. Las condiciones hermenéuticas y el enunciado se escriben a mano. La conclusión se imprime como texto. ")
	b.WriteString("Respondes en español. Devuelves solo un objeto JSON, sin markdown.\n")
	b.WriteString(task)
	kept := 0
	for _, input := range inputs {
		text := strings.TrimSpace(input)
		if text == "" {
			continue
		}
		if kept == 0 {
			b.WriteString("\nCondiciones del análisis, en este orden:\n")
		}
		kept++
		fmt.Fprintf(&b, "%d. %s\n", kept, text)
	}
	return b.String()
}

func logicNoderImagesFromRequest(r *http.Request) ([][]byte, []string, error) {
	if err := r.ParseMultipartForm(logicNoderMaxBody); err != nil {
		return nil, nil, err
	}
	labels := r.MultipartForm.Value["label"]
	files := r.MultipartForm.File["image"]
	if len(files) == 0 {
		return nil, labels, nil
	}
	if len(files) > 40 {
		return nil, nil, fmt.Errorf("images")
	}
	images := make([][]byte, 0, len(files))
	for _, header := range files {
		file, err := header.Open()
		if err != nil {
			return nil, nil, err
		}
		raw, err := io.ReadAll(io.LimitReader(file, 2500001))
		file.Close()
		if err != nil {
			return nil, nil, err
		}
		if len(raw) == 0 || len(raw) > 2500000 {
			return nil, nil, fmt.Errorf("image")
		}
		images = append(images, raw)
	}
	return images, labels, nil
}

func (a *App) loadOwnedLogicNoder(w http.ResponseWriter, r *http.Request, user *User) (*logicNoderSession, bool) {
	id := strings.TrimSpace(r.PathValue("id"))
	if !logicNoderIDOK(id) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return nil, false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	var doc logicNoderSession
	err := a.logicNoderSessions().FindOne(ctx, bson.M{"_id": id, "userId": user.ID}).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return nil, false
	}
	if err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return nil, false
	}
	return &doc, true
}

type logicNoderGraph struct {
	Conclusion     logicNoderNode
	PremiseSet     logicNoderNode
	HermeneuticSet logicNoderNode
	Statement      logicNoderNode
	Premises       []logicNoderNode
	Hermeneutics   []logicNoderNode
}

func logicNoderReadyGraph(doc logicNoderSession) (logicNoderGraph, error) {
	return logicNoderReadyKind(doc, "conclusion")
}

func logicNoderReadyKind(doc logicNoderSession, kind string) (logicNoderGraph, error) {
	byID := map[string]logicNoderNode{}
	for _, node := range doc.Nodes {
		byID[node.ID] = node
	}
	var conclusions []logicNoderNode
	for _, node := range doc.Nodes {
		if node.Kind == kind {
			conclusions = append(conclusions, node)
		}
	}
	if len(conclusions) == 0 {
		return logicNoderGraph{}, fmt.Errorf("sin nodo")
	}
	var chosen logicNoderGraph
	found := false
	for _, conclusion := range conclusions {
		var premiseSetID, hermeneuticSetID, statementID string
		premiseN, hermeneuticN, statementN := 0, 0, 0
		for _, wire := range doc.Wires {
			if wire.To != conclusion.ID {
				continue
			}
			from := byID[wire.From]
			if from.Kind == "premiseSet" {
				premiseSetID = from.ID
				premiseN++
			}
			if from.Kind == "hermeneuticSet" {
				hermeneuticSetID = from.ID
				hermeneuticN++
			}
			if from.Kind == "statement" {
				statementID = from.ID
				statementN++
			}
		}
		if premiseN != 1 || hermeneuticN != 1 || statementN != 1 {
			continue
		}
		graph := logicNoderGraph{
			Conclusion:     conclusion,
			PremiseSet:     byID[premiseSetID],
			HermeneuticSet: byID[hermeneuticSetID],
			Statement:      byID[statementID],
		}
		for _, wire := range doc.Wires {
			if wire.To == premiseSetID {
				graph.Premises = append(graph.Premises, byID[wire.From])
			}
			if wire.To == hermeneuticSetID {
				graph.Hermeneutics = append(graph.Hermeneutics, byID[wire.From])
			}
		}
		if len(graph.Premises) == 0 || len(graph.Hermeneutics) == 0 {
			continue
		}
		chosen = graph
		found = true
		break
	}
	if !found {
		return logicNoderGraph{}, fmt.Errorf("grafo incompleto")
	}
	return chosen, nil
}

func logicNoderPromptLabels(labels []string, images [][]byte) string {
	var b strings.Builder
	b.WriteString("Cada nota puede traer texto de teclado, escritura a mano o una imagen.\n")
	for i, label := range labels {
		text := strings.TrimSpace(label)
		if text == "" {
			text = fmt.Sprintf("Nota %d", i+1)
		}
		fmt.Fprintf(&b, "- Nota %d: %s\n", i+1, text)
	}
	for i := range images {
		fmt.Fprintf(&b, "- Imagen %d\n", i+1)
	}
	return b.String()
}

func logicNoderSavedNotes(doc logicNoderSession) string {
	var b strings.Builder
	for _, node := range doc.Nodes {
		text := strings.TrimSpace(node.Text)
		read := strings.TrimSpace(node.ReadText)
		if text == "" && read == "" {
			continue
		}
		fmt.Fprintf(&b, "%s", node.Title)
		if text != "" {
			fmt.Fprintf(&b, ". Teclado: %s", text)
		}
		if read != "" {
			fmt.Fprintf(&b, ". Lectura: %s", read)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func (a *App) postLogicNoderConcludeHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.logicNoderUser(w, r)
	if user == nil {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, logicNoderMaxBody)
	doc, ok := a.loadOwnedLogicNoder(w, r, user)
	if !ok {
		return
	}
	graph, err := logicNoderReadyGraph(*doc)
	if err != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Conecta un conjunto de premisas, un conjunto hermenéutico y el enunciado para análisis a la conclusión.")
		return
	}
	images, labels, err := logicNoderImagesFromRequest(r)
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	system := logicNoderSystem(doc.Inputs, `Tarea: genera una conclusión que analice el enunciado escrito en el nodo Enunciado para análisis, a la luz del conjunto de premisas y del conjunto hermenéutico.
Forma: {"conclusion":"la conclusión en markdown, con párrafos, listas o negritas si ayudan a leerla"}
El enunciado es la premisa que se juzga. La conclusión dice si ese enunciado se sostiene, y cómo, según las premisas y las condiciones hermenéuticas. No inventes una premisa que no esté escrita.`)
	prompt := logicNoderPromptLabels(labels, images)
	prompt += logicNoderSavedNotes(*doc)
	prompt += fmt.Sprintf("Premisas en orden: %d. Condiciones hermenéuticas: %d. El enunciado para análisis es el recuadro que se juzga a la luz de esas premisas y de esas condiciones.\n", len(graph.Premises), len(graph.Hermeneutics))
	if text := strings.TrimSpace(doc.GeneratedConclusion); text != "" {
		prompt += "Conclusión generada antes: " + text + "\n"
	}
	raw, err := askReviewImages(r.Context(), "logic-noder-conclude", system, prompt, images, 700)
	if err != nil {
		a.auditEvent(r, "logic_noder_conclude", "error", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo generar la conclusión.")
		return
	}
	var parsed struct {
		Conclusion string `json:"conclusion"`
	}
	if json.Unmarshal([]byte(logicNoderExtractJSON(raw)), &parsed) != nil || strings.TrimSpace(parsed.Conclusion) == "" {
		a.auditEvent(r, "logic_noder_conclude", "empty", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo generar la conclusión.")
		return
	}
	conclusion := clipLogicNoderText(parsed.Conclusion, logicNoderMaxText)
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	_, _ = a.logicNoderSessions().UpdateOne(ctx, bson.M{"_id": doc.ID, "userId": user.ID}, bson.M{"$set": bson.M{
		"generatedConclusion": conclusion,
		"updatedAt":           time.Now().UTC(),
	}})
	a.auditEvent(r, "logic_noder_conclude", "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]any{"conclusion": conclusion})
}

func (a *App) postLogicNoderAnalyzeHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	user := a.logicNoderUser(w, r)
	if user == nil {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, logicNoderMaxBody)
	doc, ok := a.loadOwnedLogicNoder(w, r, user)
	if !ok {
		return
	}
	graph, err := logicNoderReadyKind(*doc, "analysis")
	if err != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Conecta un conjunto de premisas, un conjunto hermenéutico y el enunciado para análisis al nodo Análisis de enunciado.")
		return
	}
	images, labels, err := logicNoderImagesFromRequest(r)
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	system := logicNoderSystem(doc.Inputs, `Tarea: analiza el enunciado escrito en el nodo Enunciado para análisis, a la luz del conjunto de premisas y del conjunto hermenéutico, y también la conclusión impresa. Califica la solidez de ese juicio de 0 a 100.
Forma: {"score":0,"reasoning":"por qué quedó ese puntaje"}
El enunciado es la premisa que se juzga. score es un entero de 0 a 100. 100 solo si el enunciado y la conclusión se sostienen a la luz de las premisas y de las condiciones hermenéuticas. reasoning no puede quedar vacío.`)
	prompt := logicNoderPromptLabels(labels, images)
	prompt += logicNoderSavedNotes(*doc)
	prompt += fmt.Sprintf("Premisas en orden: %d. Condiciones hermenéuticas: %d. El enunciado para análisis es el recuadro que se juzga a la luz de esas premisas y de esas condiciones.\n", len(graph.Premises), len(graph.Hermeneutics))
	if text := strings.TrimSpace(doc.GeneratedConclusion); text != "" {
		prompt += "Conclusión impresa: " + text + "\n"
	}
	raw, err := askReviewImages(r.Context(), "logic-noder-analyze", system, prompt, images, 800)
	if err != nil {
		a.auditEvent(r, "logic_noder_analyze", "error", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo analizar el argumento.")
		return
	}
	var parsed struct {
		Score     int    `json:"score"`
		Reasoning string `json:"reasoning"`
	}
	if json.Unmarshal([]byte(logicNoderExtractJSON(raw)), &parsed) != nil {
		a.auditEvent(r, "logic_noder_analyze", "empty", user.ID)
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "No se pudo analizar el argumento.")
		return
	}
	if parsed.Score < 0 {
		parsed.Score = 0
	}
	if parsed.Score > 100 {
		parsed.Score = 100
	}
	reasoning := clipLogicNoderText(parsed.Reasoning, logicNoderMaxText)
	if reasoning == "" {
		reasoning = fmt.Sprintf("El argumento quedó en %d.", parsed.Score)
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	score := parsed.Score
	_, _ = a.logicNoderSessions().UpdateOne(ctx, bson.M{"_id": doc.ID, "userId": user.ID}, bson.M{"$set": bson.M{
		"score":     score,
		"reasoning": reasoning,
		"updatedAt": time.Now().UTC(),
	}})
	a.auditEvent(r, "logic_noder_analyze", "ok", user.ID)
	writeJSON(w, http.StatusOK, map[string]any{"score": score, "reasoning": reasoning})
}
