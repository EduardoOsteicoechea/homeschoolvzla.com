package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	out := flag.String("out", "", "archivo de salida; si se omite, imprime los logs")
	limit := flag.Int("limit", 20, "cuántos envíos bajar, de 1 a 100")
	flag.Parse()
	base, key := loadConfig()
	if base == "" || key == "" {
		fmt.Fprintln(os.Stderr, "Faltan HOMESCHOOL_BASE_URL y HOMESCHOOL_API_KEY en el entorno o en .homework/.env")
		os.Exit(1)
	}
	if *limit < 1 || *limit > 100 {
		fmt.Fprintln(os.Stderr, "limit va de 1 a 100")
		os.Exit(1)
	}
	req, err := http.NewRequest(http.MethodGet, strings.TrimRight(base, "/")+"/api/v1/android/logs?limit="+fmt.Sprint(*limit), nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, "No se pudo armar la petición.")
		os.Exit(1)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "text/plain")
	client := &http.Client{Timeout: 30 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, "No hubo respuesta del sitio.")
		os.Exit(1)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		fmt.Fprintln(os.Stderr, "No se pudo leer la respuesta.")
		os.Exit(1)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		fmt.Fprintf(os.Stderr, "El sitio respondió %d.\n", res.StatusCode)
		os.Exit(1)
	}
	if *out == "" {
		os.Stdout.Write(body)
		return
	}
	if err = os.WriteFile(*out, body, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "No se pudo escribir el archivo.")
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "Logs guardados en %s\n", *out)
}

func loadConfig() (string, string) {
	base := strings.TrimSpace(os.Getenv("HOMESCHOOL_BASE_URL"))
	key := strings.TrimSpace(os.Getenv("HOMESCHOOL_API_KEY"))
	if base != "" && key != "" {
		return base, key
	}
	for _, path := range []string{".homework/.env", "../.homework/.env"} {
		values := readEnv(path)
		if base == "" {
			base = values["HOMESCHOOL_BASE_URL"]
		}
		if key == "" {
			key = values["HOMESCHOOL_API_KEY"]
		}
	}
	return base, key
}

func readEnv(path string) map[string]string {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || !strings.Contains(line, "=") {
			continue
		}
		name, value, _ := strings.Cut(line, "=")
		out[strings.TrimSpace(name)] = strings.Trim(strings.TrimSpace(value), `"'`)
	}
	return out
}
