package main

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"path/filepath"
	"strings"

	"github.com/gen2brain/webp"
	"golang.org/x/image/draw"
)

const (
	homescoolProgressWebpQuality  = 82
	homescoolProgressMaxPhotoEdge = 4096
	homescoolProgressMaxBytes     = 50 << 20
	homescoolProgressMaxSniffEdge = 8192
	maxStoredWebpBytes            = 512000
	mppeCurriculumProgramDayCount = 200
)

var errAvatarInvalid = errors.New("invalid image")
var errAvatarTooLarge = errors.New("image too large")

type avatarKind struct {
	ext  string
	mime string
}

// sniffImage trusts the file signature only: uploads must be JPEG or PNG.
func sniffImage(data []byte) (avatarKind, error) {
	if bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}) {
		return avatarKind{ext: ".jpg", mime: "image/jpeg"}, nil
	}
	if bytes.HasPrefix(data, []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}) {
		return avatarKind{ext: ".png", mime: "image/png"}, nil
	}
	return avatarKind{}, errAvatarInvalid
}

func detectHomescoolProgressImage(data []byte) (avatarKind, error) {
	if len(data) > homescoolProgressMaxBytes {
		return avatarKind{}, errAvatarTooLarge
	}
	if len(data) < 12 {
		return avatarKind{}, errAvatarInvalid
	}
	kind, err := sniffImage(data)
	if err != nil {
		return avatarKind{}, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > homescoolProgressMaxSniffEdge || cfg.Height > homescoolProgressMaxSniffEdge {
		return avatarKind{}, errAvatarInvalid
	}
	return kind, nil
}

func homescoolProgressToWebp(data []byte, mime string) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return homescoolProgressEncodeWebp(downscaleHomescoolProgressImage(src, homescoolProgressMaxPhotoEdge))
}

// homescoolProgressEncodeWebp lowers quality, then size, until the file is
// under maxStoredWebpBytes.
func homescoolProgressEncodeWebp(src image.Image) ([]byte, error) {
	cur := src
	quality := homescoolProgressWebpQuality
	for range 16 {
		var buf bytes.Buffer
		if err := webp.Encode(&buf, cur, webp.Options{Quality: quality}); err != nil {
			return nil, err
		}
		if buf.Len() <= maxStoredWebpBytes {
			return buf.Bytes(), nil
		}
		if quality > 50 {
			quality -= 10
			continue
		}
		b := cur.Bounds()
		edge := max(b.Dx(), b.Dy())
		if edge <= 480 {
			break
		}
		cur = downscaleHomescoolProgressImage(cur, edge*3/4)
		quality = 70
	}
	return nil, errAvatarTooLarge
}

func downscaleHomescoolProgressImage(src image.Image, maxEdge int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || (w <= maxEdge && h <= maxEdge) {
		return src
	}
	scale := float64(maxEdge) / float64(w)
	if h > w {
		scale = float64(maxEdge) / float64(h)
	}
	nw, nh := max(int(float64(w)*scale+.5), 1), max(int(float64(h)*scale+.5), 1)
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}

func avatarContentType(key string) string {
	switch strings.ToLower(filepath.Ext(key)) {
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	default:
		return "image/jpeg"
	}
}
