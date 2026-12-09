package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type ereportEmbedSettings struct {
	base   string
	key    string
	org    string
	report string
}

type ereportEmbedCached struct {
	token   string
	expires time.Time
	org     string
	report  string
	section string
	group   string
	base    string
}

var (
	ereportEmbedMu    sync.Mutex
	ereportEmbedCache = map[string]ereportEmbedCached{}
)

func ereportEmbedSettingsFromEnv() ereportEmbedSettings {
	file := map[string]string{}
	for _, path := range []string{filepath.Join(".ereport", ".env"), filepath.Join("..", ".ereport", ".env")} {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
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
			val = strings.Trim(strings.TrimSpace(val), `"'`)
			if key != "" && file[key] == "" {
				file[key] = val
			}
		}
		break
	}
	pick := func(key string) string {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
		return strings.TrimSpace(file[key])
	}
	base := strings.TrimRight(pick("EDUARDOOS_BASE_URL"), "/")
	if base == "" {
		base = "https://eduardoos.com"
	}
	return ereportEmbedSettings{
		base:   base,
		key:    pick("EDUARDOOS_API_KEY"),
		org:    pick("EDUARDOOS_ORG_ID"),
		report: pick("EDUARDOOS_REPORT_ID"),
	}
}

func ereportAllowedOrigin(raw string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return "", false
	}
	host := strings.ToLower(parsed.Hostname())
	switch host {
	case "homeschoolvzla.com", "www.homeschoolvzla.com", "localhost", "127.0.0.1":
		return parsed.Scheme + "://" + parsed.Host, true
	default:
		return "", false
	}
}

func ereportEmbedRequestOrigin(r *http.Request) string {
	candidates := []string{
		strings.TrimSpace(r.Header.Get("Origin")),
		strings.TrimSpace(r.Header.Get("Referer")),
	}
	proto := "https"
	if fwd := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))); fwd == "http" || fwd == "https" {
		proto = fwd
	} else if r.TLS == nil {
		name := strings.ToLower(r.Host)
		if strings.HasPrefix(name, "localhost") || strings.HasPrefix(name, "127.0.0.1") {
			proto = "http"
		}
	}
	if r.Host != "" {
		candidates = append(candidates, proto+"://"+r.Host)
	}
	for _, candidate := range candidates {
		if origin, ok := ereportAllowedOrigin(candidate); ok {
			return origin
		}
	}
	return ""
}

func (a *App) getEreportEmbedHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	cfg := ereportEmbedSettingsFromEnv()
	origin := ereportEmbedRequestOrigin(r)
	if cfg.key == "" || cfg.org == "" || cfg.report == "" || origin == "" {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
		return
	}
	if cached, ok := ereportEmbedTake(origin, cfg); ok {
		writeJSON(w, http.StatusOK, ereportEmbedBody(cfg.base, cached))
		return
	}
	minted, ok := a.mintEreportEmbed(r, cfg, origin)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
		return
	}
	ereportEmbedStore(origin, minted)
	writeJSON(w, http.StatusOK, ereportEmbedBody(cfg.base, minted))
}

func ereportEmbedTake(origin string, cfg ereportEmbedSettings) (ereportEmbedCached, bool) {
	ereportEmbedMu.Lock()
	defer ereportEmbedMu.Unlock()
	cached, ok := ereportEmbedCache[origin]
	if !ok || time.Until(cached.expires) < time.Minute {
		return ereportEmbedCached{}, false
	}
	if cached.org != cfg.org || cached.report != cfg.report || cached.base != cfg.base {
		return ereportEmbedCached{}, false
	}
	return cached, true
}

func ereportEmbedStore(origin string, minted ereportEmbedCached) {
	ereportEmbedMu.Lock()
	ereportEmbedCache[origin] = minted
	ereportEmbedMu.Unlock()
}

func ereportEmbedBody(base string, minted ereportEmbedCached) map[string]any {
	return map[string]any{
		"enabled":   true,
		"baseUrl":   base,
		"token":     minted.token,
		"orgId":     minted.org,
		"reportId":  minted.report,
		"sectionId": minted.section,
		"groupId":   minted.group,
		"expiresAt": minted.expires.UTC().Format(time.RFC3339),
	}
}

func (a *App) mintEreportEmbed(r *http.Request, cfg ereportEmbedSettings, origin string) (ereportEmbedCached, bool) {
	payload, err := json.Marshal(map[string]string{
		"orgId":    cfg.org,
		"reportId": cfg.report,
		"origin":   origin,
	})
	if err != nil {
		return ereportEmbedCached{}, false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.base+"/api/v1/ereport/embed-token", bytes.NewReader(payload))
	if err != nil {
		return ereportEmbedCached{}, false
	}
	req.Header.Set("Authorization", "Bearer "+cfg.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 15 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		if mustLog {
			log.Printf("ereport_embed request_id=%s mint_failed", requestID(r))
		}
		return ereportEmbedCached{}, false
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil || res.StatusCode != http.StatusOK {
		if mustLog {
			log.Printf("ereport_embed request_id=%s mint_status=%d", requestID(r), res.StatusCode)
		}
		return ereportEmbedCached{}, false
	}
	var body struct {
		Token     string `json:"token"`
		ExpiresAt string `json:"expiresAt"`
		OrgID     string `json:"orgId"`
		ReportID  string `json:"reportId"`
		SectionID string `json:"sectionId"`
		GroupID   string `json:"groupId"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || strings.TrimSpace(body.Token) == "" {
		return ereportEmbedCached{}, false
	}
	exp, err := time.Parse(time.RFC3339, strings.TrimSpace(body.ExpiresAt))
	if err != nil {
		exp = time.Now().Add(10 * time.Minute)
	}
	org := strings.TrimSpace(body.OrgID)
	if org == "" {
		org = cfg.org
	}
	report := strings.TrimSpace(body.ReportID)
	if report == "" {
		report = cfg.report
	}
	return ereportEmbedCached{
		token:   strings.TrimSpace(body.Token),
		expires: exp,
		org:     org,
		report:  report,
		section: strings.TrimSpace(body.SectionID),
		group:   strings.TrimSpace(body.GroupID),
		base:    cfg.base,
	}, true
}
