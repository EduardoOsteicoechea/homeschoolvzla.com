package main

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	inkRingMax    = 128
	inkSubBuffer  = 64
	inkPointBatch = 48
	inkPointMax   = 4000
	inkSnapMax    = 48_000
	inkClientMax  = 65_536
	wsGUID        = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
)

var (
	inkStrokeID = regexp.MustCompile(`^s[a-z0-9]{8,40}$`)
	inkColorHex = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	inkPathOpen = regexp.MustCompile(`(?i)<path\b[^>]*/?>`)
)

type inkMsg struct {
	Op     string       `json:"op"`
	Seq    int          `json:"seq,omitempty"`
	Conn   string       `json:"conn,omitempty"`
	ID     string       `json:"id,omitempty"`
	Color  string       `json:"color,omitempty"`
	Width  float64      `json:"width,omitempty"`
	Theme  string       `json:"theme,omitempty"`
	Pts    [][2]float64 `json:"pts,omitempty"`
	Radius float64      `json:"radius,omitempty"`
	SVG    string       `json:"svg,omitempty"`
	Reload bool         `json:"reload,omitempty"`
}

type liveStroke struct {
	color string
	theme string
	width float64
	pts   [][2]float64
}

type inkSub struct {
	id       string
	canWrite bool
	out      chan inkMsg
}

type inkRoom struct {
	mu      sync.Mutex
	persist sync.Mutex
	seq     int
	ring    []inkMsg
	subs    map[string]*inkSub
	open    map[string]*liveStroke
	idle    time.Time
}

type inkHub struct {
	mu    sync.Mutex
	rooms map[string]*inkRoom
}

func newInkHub() *inkHub {
	return &inkHub{rooms: map[string]*inkRoom{}}
}

func (h *inkHub) room(key string) *inkRoom {
	h.mu.Lock()
	defer h.mu.Unlock()
	if room, ok := h.rooms[key]; ok {
		room.idle = time.Now()
		return room
	}
	if len(h.rooms) > 200 {
		var drop string
		var oldest time.Time
		for key, room := range h.rooms {
			room.mu.Lock()
			quiet := len(room.subs) == 0 && (oldest.IsZero() || room.idle.Before(oldest))
			when := room.idle
			room.mu.Unlock()
			if quiet {
				drop = key
				oldest = when
			}
		}
		if drop != "" {
			delete(h.rooms, drop)
		}
	}
	room := &inkRoom{
		subs: map[string]*inkSub{},
		open: map[string]*liveStroke{},
		idle: time.Now(),
	}
	h.rooms[key] = room
	return room
}

func (room *inkRoom) join(sub *inkSub) {
	room.mu.Lock()
	room.subs[sub.id] = sub
	room.idle = time.Now()
	room.mu.Unlock()
}

func (room *inkRoom) leave(id string) {
	room.mu.Lock()
	delete(room.subs, id)
	room.idle = time.Now()
	room.mu.Unlock()
}

func (room *inkRoom) publish(from string, msg inkMsg) {
	room.mu.Lock()
	defer room.mu.Unlock()
	for id, sub := range room.subs {
		if id == from {
			continue
		}
		select {
		case sub.out <- msg:
		default:
			if msg.Op == "points" {
				continue
			}
			select {
			case sub.out <- msg:
			default:
			}
		}
	}
}

func (room *inkRoom) push(from string, msg inkMsg) inkMsg {
	room.mu.Lock()
	room.seq++
	msg.Seq = room.seq
	if msg.Op != "ack" {
		stored := msg
		stored.SVG = ""
		stored.Conn = ""
		room.ring = append(room.ring, stored)
		if len(room.ring) > inkRingMax {
			room.ring = room.ring[len(room.ring)-inkRingMax:]
		}
	}
	room.idle = time.Now()
	room.mu.Unlock()
	room.publish(from, msg)
	return msg
}

func (room *inkRoom) hello(seq int) (replay []inkMsg, snap bool) {
	room.mu.Lock()
	defer room.mu.Unlock()
	if seq < 0 || seq > room.seq {
		seq = 0
	}
	if room.seq == 0 || seq == room.seq {
		return nil, false
	}
	oldest := room.seq - len(room.ring) + 1
	if len(room.ring) == 0 || seq+1 < oldest {
		return nil, true
	}
	for _, msg := range room.ring {
		if msg.Seq > seq {
			replay = append(replay, msg)
		}
	}
	return replay, false
}

func (a *App) inkRoomHandler(w http.ResponseWriter, r *http.Request) {
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	if !a.validOrigin(r) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	planDay, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("planDay")))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	sheet, sheetErr := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("sheet")))
	if err != nil || sheetErr != nil || planDay < 1 || planDay > 200 || sheet < 1 || !eoschoolCurriculumSectionIDs[section] || a.inkRooms == nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	if sheet > homeworkSheetCount(planDay, section) {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	canWrite := a.inkWritable(r, user, ownerID, studentKey, planDay, section, sheet)
	key := strings.Join([]string{ownerID, studentKey, strconv.Itoa(planDay), section, strconv.Itoa(sheet)}, "|")
	room := a.inkRooms.room(key)
	if r.URL.Query().Get("snap") == "1" && !wsUpgrade(r) {
		seq, svg := a.inkSnap(room, ownerID, studentKey, planDay, section, sheet)
		w.Header().Set("Cache-Control", "private, no-store")
		writeJSON(w, http.StatusOK, map[string]any{"seq": seq, "svg": svg})
		return
	}
	a.auditEvent(r, "curriculum_homework_ink", "ok", user.ID)
	if wsUpgrade(r) {
		a.serveInkSocket(w, r, room, canWrite, ownerID, studentKey, planDay, section, sheet)
		return
	}
	a.serveInkSSE(w, r, room, canWrite, ownerID, studentKey, planDay, section, sheet)
}

func (a *App) inkRoomPostHandler(w http.ResponseWriter, r *http.Request) {
	if !a.validOrigin(r) {
		a.writeSafeError(w, r, http.StatusForbidden, "forbidden")
		return
	}
	studentKey := normalizeEoschoolCurriculumStudentKey(r.URL.Query().Get("studentKey"))
	user, ownerID, ok := a.requireEoschoolCurriculumOwner(w, r, studentKey)
	if !ok {
		return
	}
	planDay, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("planDay")))
	section := strings.TrimSpace(r.URL.Query().Get("section"))
	sheet, sheetErr := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("sheet")))
	if err != nil || sheetErr != nil || planDay < 1 || planDay > 200 || sheet < 1 || !eoschoolCurriculumSectionIDs[section] || a.inkRooms == nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, inkClientMax))
	if err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	var msg inkMsg
	if err := json.Unmarshal(raw, &msg); err != nil {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	canWrite := a.inkWritable(r, user, ownerID, studentKey, planDay, section, sheet)
	key := strings.Join([]string{ownerID, studentKey, strconv.Itoa(planDay), section, strconv.Itoa(sheet)}, "|")
	room := a.inkRooms.room(key)
	from := strings.TrimSpace(msg.Conn)
	done, bad := a.applyInk(room, from, canWrite, ownerID, studentKey, planDay, section, sheet, msg)
	if bad {
		a.writeSafeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, map[string]any{"seq": done.Seq, "op": done.Op})
}

func (a *App) inkWritable(r *http.Request, user *User, ownerID, studentKey string, planDay int, section string, sheet int) bool {
	if user == nil || user.Role == roleCoordinator {
		return false
	}
	kind := homeworkSheetKind(planDay, section, sheet)
	if user.Role == roleStudent && kind != "actividad" && kind != "evidencia" && kind != "clase" {
		return false
	}
	if a.homeworkLocked(r, ownerID, studentKey, planDay, section) || a.homeworkFrozen(r.Context(), ownerID, studentKey, planDay, section) {
		return false
	}
	return true
}

func (a *App) applyInk(room *inkRoom, from string, canWrite bool, owner, student string, day int, section string, sheet int, msg inkMsg) (inkMsg, bool) {
	msg.Op = strings.TrimSpace(msg.Op)
	msg.Conn = ""
	msg.Seq = 0
	msg.SVG = ""
	msg.Reload = false
	if !canWrite || msg.Op == "hello" || msg.Op == "ack" {
		return msg, true
	}
	switch msg.Op {
	case "begin":
		if !inkStrokeID.MatchString(msg.ID) || !inkLook(msg.Color, msg.Width, msg.Theme) {
			return msg, true
		}
		msg.Pts = nil
		room.mu.Lock()
		room.open[msg.ID] = &liveStroke{color: msg.Color, theme: msg.Theme, width: msg.Width}
		room.mu.Unlock()
	case "points":
		pts, ok := cleanPts(msg.Pts, inkPointBatch)
		if !ok || !inkStrokeID.MatchString(msg.ID) {
			return msg, true
		}
		msg.Pts = pts
		room.mu.Lock()
		stroke, found := room.open[msg.ID]
		if found && len(stroke.pts) < inkPointMax {
			stroke.pts = append(stroke.pts, append([][2]float64{}, pts...)...)
		}
		room.mu.Unlock()
		if !found {
			return inkMsg{Op: "points", ID: msg.ID}, false
		}
	case "end":
		pts, ok := cleanPts(msg.Pts, inkPointMax)
		if !ok || len(pts) == 0 || !inkStrokeID.MatchString(msg.ID) {
			return msg, true
		}
		room.mu.Lock()
		stroke := room.open[msg.ID]
		delete(room.open, msg.ID)
		room.mu.Unlock()
		color, theme, width := msg.Color, msg.Theme, msg.Width
		if stroke != nil {
			if color == "" {
				color = stroke.color
			}
			if theme == "" {
				theme = stroke.theme
			}
			if width == 0 {
				width = stroke.width
			}
		}
		if !inkLook(color, width, theme) {
			return msg, true
		}
		msg.Color, msg.Theme, msg.Width, msg.Pts = color, theme, width, pts
	case "drop":
		if !inkStrokeID.MatchString(msg.ID) {
			return msg, true
		}
		msg.Pts = nil
		room.mu.Lock()
		delete(room.open, msg.ID)
		room.mu.Unlock()
	case "erase":
		pts, ok := cleanPts(msg.Pts, inkPointMax)
		if !ok || len(pts) == 0 {
			return msg, true
		}
		radius := msg.Radius
		if radius == 0 {
			radius = 2.5
		}
		if radius < 0.5 || radius > 8 {
			return msg, true
		}
		msg.Radius = radius
		msg.Pts = pts
	default:
		return msg, true
	}
	if mustLog {
		logInk(msg)
	}
	done := room.push(from, msg)
	if msg.Op == "end" || msg.Op == "drop" || msg.Op == "erase" {
		saved := msg
		ackID := saved.ID
		if saved.Op == "erase" {
			ackID = "erase"
		}
		go func() {
			var ok bool
			switch saved.Op {
			case "end":
				ok = a.persistStroke(room, owner, student, day, section, sheet, saved.ID, strokePath(saved.ID, saved.Color, saved.Theme, saved.Width, saved.Pts))
			case "drop":
				ok = a.persistDrop(room, owner, student, day, section, sheet, saved.ID)
			default:
				ok = a.persistErase(room, owner, student, day, section, sheet, saved.Pts, saved.Radius)
			}
			if !ok {
				return
			}
			ack := inkMsg{Op: "ack", Seq: done.Seq, ID: ackID}
			room.mu.Lock()
			sub := room.subs[from]
			room.mu.Unlock()
			if sub != nil {
				sendSub(sub.out, ack)
			}
		}()
	}
	return done, false
}

func sendSub(ch chan inkMsg, msg inkMsg) bool {
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	select {
	case ch <- msg:
		return true
	case <-timer.C:
		return false
	}
}

func logInk(msg inkMsg) {
	log.Printf("ink op=%s id=%s pts=%d", msg.Op, msg.ID, len(msg.Pts))
}

func (a *App) persistStroke(room *inkRoom, owner, student string, day int, section string, sheet int, id, path string) bool {
	room.persist.Lock()
	defer room.persist.Unlock()
	return a.mutateSheet(owner, student, day, section, sheet, func(svg string) string {
		return appendStroke(svg, id, path)
	})
}

func (a *App) persistDrop(room *inkRoom, owner, student string, day int, section string, sheet int, id string) bool {
	room.persist.Lock()
	defer room.persist.Unlock()
	return a.mutateSheet(owner, student, day, section, sheet, func(svg string) string {
		return dropStroke(svg, id)
	})
}

func (a *App) persistErase(room *inkRoom, owner, student string, day int, section string, sheet int, pts [][2]float64, radius float64) bool {
	room.persist.Lock()
	defer room.persist.Unlock()
	return a.mutateSheet(owner, student, day, section, sheet, func(svg string) string {
		return eraseNear(svg, pts, radius)
	})
}

func (a *App) mutateSheet(owner, student string, day int, section string, sheet int, mutate func(string) string) bool {
	if a.homeworkInk == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	rows, err := a.homeworkInk.List(ctx, owner, student, day, section)
	if err != nil {
		return false
	}
	current := ""
	for _, row := range rows {
		if row.SheetIndex == sheet {
			current = row.SVG
			break
		}
	}
	next := mutate(current)
	if next == current {
		return true
	}
	if !validHomeworkInkSVG(next) {
		return false
	}
	_, err = a.homeworkInk.Upsert(ctx, EoschoolHomeworkInk{
		OwnerUserID: owner,
		StudentKey:  student,
		PlanDay:     day,
		SectionID:   section,
		SheetIndex:  sheet,
		SVG:         next,
	})
	return err == nil
}

func (a *App) inkSnap(room *inkRoom, owner, student string, day int, section string, sheet int) (int, string) {
	room.mu.Lock()
	seq := room.seq
	room.mu.Unlock()
	if a.homeworkInk == nil {
		return seq, ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	rows, err := a.homeworkInk.List(ctx, owner, student, day, section)
	if err != nil {
		return seq, ""
	}
	for _, row := range rows {
		if row.SheetIndex == sheet {
			return seq, row.SVG
		}
	}
	return seq, ""
}

func (a *App) greet(room *inkRoom, sub *inkSub, seq int, owner, student string, day int, section string, sheet int) {
	replay, snap := room.hello(seq)
	room.mu.Lock()
	now := room.seq
	room.mu.Unlock()
	hello := inkMsg{Op: "hello", Seq: now, Conn: sub.id}
	if snap {
		_, svg := a.inkSnap(room, owner, student, day, section, sheet)
		if svg != "" && len(svg) <= inkSnapMax {
			hello.SVG = svg
		} else if svg != "" {
			hello.Reload = true
		}
	}
	if !sendSub(sub.out, hello) {
		return
	}
	for _, msg := range replay {
		if !sendSub(sub.out, msg) {
			return
		}
	}
}

func (a *App) serveInkSSE(w http.ResponseWriter, r *http.Request, room *inkRoom, canWrite bool, owner, student string, day int, section string, sheet int) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-store, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	sub := &inkSub{id: randomID(12), canWrite: canWrite, out: make(chan inkMsg, inkSubBuffer)}
	room.join(sub)
	defer room.leave(sub.id)
	seq, _ := strconv.Atoi(r.URL.Query().Get("seq"))
	go a.greet(room, sub, seq, owner, student, day, section, sheet)
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	if _, err := fmt.Fprintf(w, ": ok %s\n\n", strings.Repeat(" ", 2048)); err != nil {
		return
	}
	flusher.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			if _, err := fmt.Fprintf(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case msg := <-sub.out:
			raw, err := json.Marshal(msg)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", raw); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (a *App) serveInkSocket(w http.ResponseWriter, r *http.Request, room *inkRoom, canWrite bool, owner, student string, day int, section string, sheet int) {
	hj, ok := w.(http.Hijacker)
	if !ok {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	key := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key"))
	if key == "" || r.Header.Get("Sec-WebSocket-Version") != "13" {
		_, _ = io.WriteString(rw, "HTTP/1.1 400 Bad Request\r\nConnection: close\r\nContent-Length: 0\r\n\r\n")
		_ = rw.Flush()
		return
	}
	sum := sha1.Sum([]byte(key + wsGUID))
	accept := base64.StdEncoding.EncodeToString(sum[:])
	_, err = io.WriteString(rw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: "+accept+"\r\n\r\n")
	if err != nil || rw.Flush() != nil {
		return
	}
	sub := &inkSub{id: randomID(12), canWrite: canWrite, out: make(chan inkMsg, inkSubBuffer)}
	room.join(sub)
	defer room.leave(sub.id)
	done := make(chan struct{})
	var once sync.Once
	stop := func() { once.Do(func() { close(done) }) }
	go func() {
		defer stop()
		a.writeInkSocket(conn, sub, done)
	}()
	_ = conn.SetReadDeadline(time.Now().Add(70 * time.Second))
	seenHello := false
	for {
		opcode, payload, err := readWSMessage(rw.Reader)
		if err != nil {
			break
		}
		_ = conn.SetReadDeadline(time.Now().Add(70 * time.Second))
		if opcode == 8 {
			break
		}
		if opcode == 9 {
			sendSub(sub.out, inkMsg{Op: "pong"})
			continue
		}
		if opcode == 10 || opcode != 1 {
			continue
		}
		var msg inkMsg
		if json.Unmarshal(payload, &msg) != nil {
			continue
		}
		if msg.Op == "hello" {
			if !seenHello {
				seenHello = true
				go a.greet(room, sub, msg.Seq, owner, student, day, section, sheet)
			}
			continue
		}
		if !seenHello || msg.Op == "pong" {
			continue
		}
		a.applyInk(room, sub.id, sub.canWrite, owner, student, day, section, sheet, msg)
	}
	stop()
}

func (a *App) writeInkSocket(conn net.Conn, sub *inkSub, done <-chan struct{}) {
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	var mu sync.Mutex
	write := func(opcode byte, payload []byte) error {
		mu.Lock()
		defer mu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return writeWSFrame(conn, opcode, payload)
	}
	for {
		select {
		case <-done:
			return
		case <-ping.C:
			if write(9, []byte("ping")) != nil {
				return
			}
		case msg := <-sub.out:
			if msg.Op == "pong" {
				if write(10, nil) != nil {
					return
				}
				continue
			}
			raw, err := json.Marshal(msg)
			if err != nil {
				continue
			}
			if write(1, raw) != nil {
				return
			}
		}
	}
}

func wsUpgrade(r *http.Request) bool {
	if !strings.EqualFold(strings.TrimSpace(r.Header.Get("Upgrade")), "websocket") {
		return false
	}
	return strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade")
}

func writeWSFrame(w io.Writer, opcode byte, payload []byte) error {
	n := len(payload)
	head := []byte{0x80 | opcode, 0}
	switch {
	case n < 126:
		head[1] = byte(n)
	case n <= 65535:
		head[1] = 126
		head = append(head, byte(n>>8), byte(n))
	default:
		head[1] = 127
		var ext [8]byte
		binary.BigEndian.PutUint64(ext[:], uint64(n))
		head = append(head, ext[:]...)
	}
	if _, err := w.Write(head); err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	_, err := w.Write(payload)
	return err
}

func readWSMessage(r *bufio.Reader) (byte, []byte, error) {
	var opcode byte
	var payload []byte
	for {
		op, chunk, fin, err := readWSFrame(r)
		if err != nil {
			return 0, nil, err
		}
		if op == 8 || op == 9 || op == 10 {
			return op, chunk, nil
		}
		if opcode == 0 {
			opcode = op
		}
		payload = append(payload, chunk...)
		if len(payload) > inkClientMax {
			return 0, nil, errors.New("large")
		}
		if fin {
			return opcode, payload, nil
		}
	}
}

func readWSFrame(r *bufio.Reader) (byte, []byte, bool, error) {
	head := make([]byte, 2)
	if _, err := io.ReadFull(r, head); err != nil {
		return 0, nil, false, err
	}
	fin := head[0]&0x80 != 0
	opcode := head[0] & 0x0f
	masked := head[1]&0x80 != 0
	ln := uint64(head[1] & 0x7f)
	switch ln {
	case 126:
		ext := make([]byte, 2)
		if _, err := io.ReadFull(r, ext); err != nil {
			return 0, nil, false, err
		}
		ln = uint64(binary.BigEndian.Uint16(ext))
	case 127:
		ext := make([]byte, 8)
		if _, err := io.ReadFull(r, ext); err != nil {
			return 0, nil, false, err
		}
		ln = binary.BigEndian.Uint64(ext)
	}
	if ln > inkClientMax {
		return 0, nil, false, errors.New("large")
	}
	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(r, mask[:]); err != nil {
			return 0, nil, false, err
		}
	} else {
		return 0, nil, false, errors.New("mask")
	}
	payload := make([]byte, ln)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, false, err
	}
	for i := range payload {
		payload[i] ^= mask[i%4]
	}
	return opcode, payload, fin, nil
}

func inkLook(color string, width float64, theme string) bool {
	if !inkColorHex.MatchString(color) {
		return false
	}
	if theme != "dark" && theme != "light" {
		return false
	}
	return width >= 0.05 && width <= 2
}

func cleanPts(pts [][2]float64, max int) ([][2]float64, bool) {
	if len(pts) == 0 || len(pts) > max {
		return nil, false
	}
	out := make([][2]float64, 0, len(pts))
	for _, pt := range pts {
		x, y := pt[0], pt[1]
		if x != x || y != y || x < -20 || x > 320 || y < -20 || y > 260 {
			return nil, false
		}
		if x < 0 {
			x = 0
		} else if x > 279.4 {
			x = 279.4
		}
		if y < 0 {
			y = 0
		} else if y > 215.9 {
			y = 215.9
		}
		out = append(out, [2]float64{x, y})
	}
	return out, true
}

func strokePath(id, color, theme string, width float64, pts [][2]float64) string {
	if len(pts) == 1 {
		pts = append(pts, [2]float64{pts[0][0] + 0.02, pts[0][1]})
	}
	var b strings.Builder
	b.WriteString(`<path d="`)
	for i, pt := range pts {
		if i == 0 {
			fmt.Fprintf(&b, "M%.2f %.2f ", pt[0], pt[1])
		} else {
			fmt.Fprintf(&b, "L%.2f %.2f ", pt[0], pt[1])
		}
	}
	fmt.Fprintf(&b, `" fill="none" stroke="%s" stroke-width="%.3f" stroke-linecap="round" stroke-linejoin="round" data-stroke="%s" data-theme="%s"/>`, color, width, id, theme)
	return b.String()
}

func sheetWrap(svg string) string {
	body := strings.TrimSpace(svg)
	if !strings.HasPrefix(strings.ToLower(body), "<svg") {
		return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 279.4 215.9"></svg>`
	}
	return body
}

func appendStroke(svg, id, path string) string {
	body := dropStroke(sheetWrap(svg), id)
	closeAt := strings.LastIndex(strings.ToLower(body), "</svg>")
	if closeAt < 0 {
		return body
	}
	return body[:closeAt] + path + body[closeAt:]
}

func dropStroke(svg, id string) string {
	mark := `data-stroke="` + id + `"`
	return inkPathOpen.ReplaceAllStringFunc(svg, func(path string) string {
		if strings.Contains(path, mark) {
			return ""
		}
		return path
	})
}

func eraseNear(svg string, pts [][2]float64, radius float64) string {
	limit := radius * radius
	return inkPathOpen.ReplaceAllStringFunc(svg, func(path string) string {
		if pathNearPts(path, pts, limit) {
			return ""
		}
		return path
	})
}

func pathNearPts(path string, pts [][2]float64, limit float64) bool {
	drawn := path
	if i := strings.Index(path, `d="`); i >= 0 {
		drawn = path[i+3:]
		if j := strings.Index(drawn, `"`); j >= 0 {
			drawn = drawn[:j]
		}
	}
	nums := numberRe.FindAllString(drawn, -1)
	for i := 0; i+1 < len(nums); i += 2 {
		x, errX := strconv.ParseFloat(nums[i], 64)
		y, errY := strconv.ParseFloat(nums[i+1], 64)
		if errX != nil || errY != nil {
			continue
		}
		for _, pt := range pts {
			dx := x - pt[0]
			dy := y - pt[1]
			if dx*dx+dy*dy <= limit {
				return true
			}
		}
	}
	return false
}

var numberRe = regexp.MustCompile(`-?\d+(?:\.\d+)?`)
