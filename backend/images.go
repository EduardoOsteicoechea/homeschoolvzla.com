package main

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gen2brain/webp"
	xdraw "golang.org/x/image/draw"
	_ "image/jpeg"
)

func (a *App) postActivityPhoto(w http.ResponseWriter, r *http.Request) {
	if !a.csrfOK(r) {
		writeErr(w, r, http.StatusForbidden, "forbidden", "Refresh the page and try again.")
		return
	}
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Check the form and try again.")
		return
	}
	key := r.FormValue("studentKey")
	if _, ok := a.requireStudent(w, r, key); !ok {
		return
	}
	file, _, err := r.FormFile("photo")
	if err != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Choose a JPEG or PNG image.")
		return
	}
	defer file.Close()
	url, err := a.storeImage(file)
	if err != nil {
		writeErr(w, r, http.StatusBadRequest, "invalid_request", "Use a JPEG or PNG image under 0.5 MB after conversion.")
		return
	}
	_, err = a.progressCol().UpdateByID(r.Context(), key, bsonAddPhoto(url))
	if err != nil {
		writeErr(w, r, http.StatusInternalServerError, "internal_error", "The service is unavailable.")
		return
	}
	writeJSON(w, r, http.StatusOK, a.progressPayload(r, key))
}

func bsonAddPhoto(url string) any {
	return map[string]any{"$push": map[string]any{"activityPhotos": url}, "$setOnInsert": map[string]any{"sectionsDone": []string{}}}
}

func (a *App) storeImage(file multipart.File) (string, error) {
	raw, err := io.ReadAll(io.LimitReader(file, 20<<20))
	if err != nil {
		return "", err
	}
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil || (format != "jpeg" && format != "png") {
		return "", errImage
	}
	id := randomID()
	dir := filepath.Join(a.mediaRoot, "public")
	if err = os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	full := filepath.Join(dir, id+".webp")
	if err = writeWebPUnder(full, img, 512000); err != nil {
		return "", err
	}
	thumb := filepath.Join(dir, id+".thumb.png")
	if err = writeThumb(thumb, img); err != nil {
		_ = os.Remove(full)
		return "", err
	}
	return "/media/public/" + id + ".webp", nil
}

var errImage = errString("image")

type errString string

func (e errString) Error() string { return string(e) }

func writeWebPUnder(path string, src image.Image, max int) error {
	bounds := src.Bounds()
	cur := src
	quality := 80
	for range 12 {
		var buf bytes.Buffer
		if err := webp.Encode(&buf, cur, webp.Options{Quality: quality}); err != nil {
			return err
		}
		if buf.Len() <= max {
			return os.WriteFile(path, buf.Bytes(), 0o640)
		}
		if quality > 40 {
			quality -= 10
			continue
		}
		b := cur.Bounds()
		next := image.NewNRGBA(image.Rect(0, 0, b.Dx()*3/4, b.Dy()*3/4))
		if next.Bounds().Dx() < 320 {
			return errImage
		}
		xdraw.ApproxBiLinear.Scale(next, next.Bounds(), cur, b, xdraw.Over, nil)
		cur = next
		quality = 70
	}
	_ = bounds
	return errImage
}

func writeThumb(path string, src image.Image) error {
	b := src.Bounds()
	side := b.Dx()
	if b.Dy() < side {
		side = b.Dy()
	}
	x0 := b.Min.X + (b.Dx()-side)/2
	y0 := b.Min.Y + (b.Dy()-side)/2
	crop := image.NewNRGBA(image.Rect(0, 0, side, side))
	draw.Draw(crop, crop.Bounds(), src, image.Point{x0, y0}, draw.Src)
	dst := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), crop, crop.Bounds(), xdraw.Over, nil)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o640)
}
