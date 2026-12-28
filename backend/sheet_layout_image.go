package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gen2brain/webp"
)

var layoutByteCache sync.Map

func classImageKey(day int, section, token string) (string, bool) {
	key := fmt.Sprintf("app/clase_%d_%s_%s.webp", day, section, token)
	if !validS3ObjectKey(key) {
		return "", false
	}
	return key, true
}

func (a *App) layoutImageBytes(key string) []byte {
	if !strings.HasPrefix(key, "app/clase_") || !validS3ObjectKey(key) {
		return nil
	}
	if cached, ok := layoutByteCache.Load(key); ok {
		raw, _ := cached.([]byte)
		return raw
	}
	if a.s3media == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	raw, err := a.s3media.get(ctx, key)
	if err != nil || len(raw) == 0 {
		return nil
	}
	layoutByteCache.Store(key, raw)
	return raw
}

func classPhotoWebP(data []byte) ([]byte, error) {
	if len(data) == 0 || len(data) > homescoolProgressMaxBytes {
		return nil, errAvatarInvalid
	}
	var src image.Image
	var err error
	if len(data) > 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		src, err = webp.Decode(bytes.NewReader(data))
	} else if _, sniffErr := sniffImage(data); sniffErr != nil {
		return nil, errAvatarInvalid
	} else {
		src, _, err = image.Decode(bytes.NewReader(data))
	}
	if err != nil || src == nil {
		return nil, errAvatarInvalid
	}
	bounds := src.Bounds()
	if bounds.Dx() > homescoolProgressMaxSniffEdge || bounds.Dy() > homescoolProgressMaxSniffEdge || bounds.Dx() < 1 || bounds.Dy() < 1 {
		return nil, errAvatarInvalid
	}
	return homescoolProgressEncodeWebp(downscaleHomescoolProgressImage(src, homescoolProgressMaxPhotoEdge))
}

func (a *App) postSheetLayoutImageHandler(w http.ResponseWriter, r *http.Request) {
	if !a.requireUnsafe(w, r) {
		return
	}
	if a.requireAdminRead(w, r) == nil {
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	day, section, ok := layoutDaySection(w, r)
	if !ok {
		return
	}
	if a.rejectHomeworkLegacyWrite(w, r, day) {
		return
	}
	if a.s3media == nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "La imagen no se pudo guardar.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, homescoolProgressMaxBytes+4096)
	if err := r.ParseMultipartForm(homescoolProgressMaxBytes + 4096); err != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "La imagen no se pudo leer.")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "La imagen no se pudo leer.")
		return
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, homescoolProgressMaxBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > homescoolProgressMaxBytes {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "La imagen no se pudo leer.")
		return
	}
	body, err := classPhotoWebP(raw)
	if err != nil || len(body) == 0 {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "La imagen tiene que ser jpeg, png o webp.")
		return
	}
	var token [8]byte
	if _, err = rand.Read(token[:]); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	key, valid := classImageKey(day, section, hex.EncodeToString(token[:]))
	if !valid {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	if err = a.s3media.put(r.Context(), key, body, "image/webp"); err != nil {
		a.writeSafeError(w, r, http.StatusInternalServerError, "internal_error")
		return
	}
	layoutByteCache.Store(key, body)
	writeJSON(w, http.StatusOK, map[string]string{"key": key})
}

func (a *App) getSheetLayoutImageHandler(w http.ResponseWriter, r *http.Request) {
	if a.requireAdminRead(w, r) == nil {
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	key := strings.TrimSpace(r.URL.Query().Get("key"))
	if !strings.HasPrefix(key, "app/clase_") || !validS3ObjectKey(key) {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "La imagen no está.")
		return
	}
	raw := a.layoutImageBytes(key)
	if len(raw) == 0 {
		a.writeSafeError(w, r, http.StatusNotFound, "not_found")
		return
	}
	w.Header().Set("Content-Type", "image/webp")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}
