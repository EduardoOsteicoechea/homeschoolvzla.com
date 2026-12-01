package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/gen2brain/webp"
	xdraw "golang.org/x/image/draw"
)

const s3MediaFromPlanDay = 42

var s3ObjectKeyRe = regexp.MustCompile(`^(users/profile/[a-z0-9-]{1,64}(?:/[a-z0-9-]{1,64})?\.webp|app/[a-z0-9-]{1,64}/[a-z0-9-]{1,64}/[1-9][0-9]*/[1-9][0-9]*/[a-z]{2,8}/p[0-9a-f]{16}\.webp)$`)

var classSections = map[string]bool{
	"bib": true, "ide": true, "len": true, "mat": true, "cie": true, "eng": true, "ia": true,
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	if err := loadDotEnv(); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
	var err error
	switch os.Args[1] {
	case "check":
		err = cmdCheck(os.Args[2:])
	case "put":
		err = cmdPut(os.Args[2:])
	case "folders":
		err = cmdFolders(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `Uso (desde backend/):

  go run ./cmd/s3media check
  go run ./cmd/s3media folders -user USUARIO -student ESTUDIANTE
  go run ./cmd/s3media put -kind user -user USUARIO -file FOTO
  go run ./cmd/s3media put -kind profile -user USUARIO -student ESTUDIANTE -file FOTO
  go run ./cmd/s3media put -kind class -user USUARIO -student ESTUDIANTE -day 42 -section mat -file FOTO

check sube una imagen de prueba, la baja y la borra.
put deja la foto en el bucket con la misma clave que usa la API.
Lee AWS_REGION, AWS_S3_BUCKET, AWS_ACCESS_KEY_ID y AWS_SECRET_ACCESS_KEY
desde el entorno o desde .env en la raíz del repo. No imprime las claves.
`)
}

func cmdCheck(args []string) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return err
	}
	client, bucket, err := s3client()
	if err != nil {
		return err
	}
	name, err := photoName()
	if err != nil {
		return err
	}
	key := "app/s3-check/probe/9/42/mat/" + name
	if !s3ObjectKeyRe.MatchString(key) {
		return fmt.Errorf("clave de prueba inválida")
	}
	body, err := probeWebP()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	fmt.Printf("bucket %s\nregion %s\n", bucket, os.Getenv("AWS_REGION"))
	if err = putObject(ctx, client, bucket, key, body); err != nil {
		return fmt.Errorf("put: %w", err)
	}
	fmt.Printf("put %s (%d bytes)\n", key, len(body))
	got, err := getObject(ctx, client, bucket, key)
	if delErr := deleteObject(ctx, client, bucket, key); delErr != nil {
		fmt.Fprintf(os.Stderr, "delete: %s\n", delErr.Error())
	} else {
		fmt.Printf("delete %s\n", key)
	}
	if err != nil {
		return fmt.Errorf("get: %w", err)
	}
	if !bytes.Equal(got, body) {
		return fmt.Errorf("get devolvió %d bytes distintos", len(got))
	}
	fmt.Println("ok")
	return nil
}

func cmdPut(args []string) error {
	fs := flag.NewFlagSet("put", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	kind := fs.String("kind", "", "profile o class")
	user := fs.String("user", "", "username")
	student := fs.String("student", "", "student key")
	day := fs.Int("day", 0, "día del plan, desde 42")
	section := fs.String("section", "", "bib, ide, len, mat, cie, eng o ia")
	file := fs.String("file", "", "jpeg, png o webp")
	if err := fs.Parse(args); err != nil {
		return err
	}
	key, err := objectKey(*kind, *user, *student, *day, *section)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(*file)
	if err != nil {
		return err
	}
	if len(raw) == 0 || len(raw) > 20<<20 {
		return fmt.Errorf("la imagen debe pesar entre 1 byte y 20 MiB")
	}
	body, err := toWebP(raw)
	if err != nil {
		return err
	}
	client, bucket, err := s3client()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	fmt.Printf("bucket %s\nregion %s\n", bucket, os.Getenv("AWS_REGION"))
	if err = putObject(ctx, client, bucket, key, body); err != nil {
		return fmt.Errorf("put: %w", err)
	}
	fmt.Printf("put %s (%d bytes)\n", key, len(body))
	got, err := getObject(ctx, client, bucket, key)
	if err != nil {
		return fmt.Errorf("get: %w", err)
	}
	if !bytes.Equal(got, body) {
		return fmt.Errorf("get devolvió %d bytes distintos", len(got))
	}
	fmt.Println("ok")
	fmt.Println("La API sigue sirviendo la foto por sesión. Esta clave queda en Mongo cuando la sube el sitio.")
	return nil
}

func objectKey(kind, user, student string, day int, section string) (string, error) {
	user = slug(user)
	student = slug(student)
	if user == "" || (kind != "user" && student == "") {
		return "", fmt.Errorf("hacen falta -user y, salvo -kind user, -student")
	}
	switch kind {
	case "user":
		key := "users/profile/" + user + ".webp"
		if !s3ObjectKeyRe.MatchString(key) {
			return "", fmt.Errorf("clave de perfil inválida")
		}
		return key, nil
	case "profile":
		key := "users/profile/" + user + "/" + student + ".webp"
		if !s3ObjectKeyRe.MatchString(key) {
			return "", fmt.Errorf("clave de perfil inválida")
		}
		return key, nil
	case "class":
		section = slug(section)
		if !classSections[section] {
			return "", fmt.Errorf("sección inválida")
		}
		if day < s3MediaFromPlanDay || day > 200 {
			return "", fmt.Errorf("el día tiene que ser de 42 a 200")
		}
		name, err := photoName()
		if err != nil {
			return "", err
		}
		week := (day-1)/5 + 1
		key := fmt.Sprintf("app/%s/%s/%d/%d/%s/%s", user, student, week, day, section, name)
		if !s3ObjectKeyRe.MatchString(key) {
			return "", fmt.Errorf("clave de clase inválida")
		}
		return key, nil
	default:
		return "", fmt.Errorf("-kind es user, profile o class")
	}
}

func s3client() (*s3.Client, string, error) {
	bucket := strings.TrimSpace(os.Getenv("AWS_S3_BUCKET"))
	region := strings.TrimSpace(os.Getenv("AWS_REGION"))
	access := strings.TrimSpace(os.Getenv("AWS_ACCESS_KEY_ID"))
	secret := strings.TrimSpace(os.Getenv("AWS_SECRET_ACCESS_KEY"))
	if bucket == "" || region == "" || access == "" || secret == "" {
		return nil, "", fmt.Errorf("faltan AWS_S3_BUCKET, AWS_REGION, AWS_ACCESS_KEY_ID o AWS_SECRET_ACCESS_KEY")
	}
	cfg, err := config.LoadDefaultConfig(context.Background(),
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(access, secret, "")),
	)
	if err != nil {
		return nil, "", err
	}
	return s3.NewFromConfig(cfg), bucket, nil
}

func putObject(ctx context.Context, client *s3.Client, bucket, key string, body []byte) error {
	_, err := client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:               aws.String(bucket),
		Key:                  aws.String(key),
		Body:                 bytes.NewReader(body),
		ContentLength:        aws.Int64(int64(len(body))),
		ContentType:          aws.String("image/webp"),
		ServerSideEncryption: types.ServerSideEncryptionAes256,
	})
	return err
}

func getObject(ctx context.Context, client *s3.Client, bucket, key string) ([]byte, error) {
	out, err := client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, err
	}
	defer out.Body.Close()
	return io.ReadAll(io.LimitReader(out.Body, 21<<20))
}

func deleteObject(ctx context.Context, client *s3.Client, bucket, key string) error {
	_, err := client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	return err
}

func photoName() (string, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return "p" + hex.EncodeToString(buf) + ".webp", nil
}

func probeWebP() ([]byte, error) {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{R: 32, G: 96, B: 64, A: 255}}, image.Point{}, draw.Src)
	return encodeWebP(img)
}

func toWebP(raw []byte) ([]byte, error) {
	var src image.Image
	var err error
	if isWebP(raw) {
		src, err = webp.Decode(bytes.NewReader(raw))
	} else {
		src, _, err = image.Decode(bytes.NewReader(raw))
	}
	if err != nil {
		return nil, fmt.Errorf("la foto tiene que ser jpeg, png o webp")
	}
	return encodeWebP(downscale(src, 1600))
}

func encodeWebP(src image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := webp.Encode(&buf, src, webp.Options{Quality: 82}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func downscale(src image.Image, maxEdge int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxEdge && h <= maxEdge {
		return src
	}
	scale := float64(maxEdge) / float64(w)
	if h > w {
		scale = float64(maxEdge) / float64(h)
	}
	nw := max(int(float64(w)*scale+0.5), 1)
	nh := max(int(float64(h)*scale+0.5), 1)
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, xdraw.Over, nil)
	return dst
}

func isWebP(raw []byte) bool {
	return len(raw) > 12 && string(raw[0:4]) == "RIFF" && string(raw[8:12]) == "WEBP"
}

func slug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	prev := false
	for _, r := range s {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if ok {
			b.WriteRune(r)
			prev = false
			continue
		}
		if !prev && b.Len() > 0 {
			b.WriteByte('-')
			prev = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 64 {
		out = strings.Trim(out[:64], "-")
	}
	return out
}

func loadDotEnv() error {
	for _, path := range envCandidates() {
		if err := applyEnvFile(path); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		return nil
	}
	return nil
}

func envCandidates() []string {
	out := []string{}
	if p := strings.TrimSpace(os.Getenv("ENV_FILE")); p != "" {
		out = append(out, p)
	}
	out = append(out, ".env", filepath.Join("..", ".env"))
	return out
}

func applyEnvFile(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" || os.Getenv(key) != "" {
			continue
		}
		val = strings.TrimSpace(val)
		if n, err := strconv.Unquote(val); err == nil {
			val = n
		}
		if err = os.Setenv(key, val); err != nil {
			return err
		}
	}
	return nil
}
