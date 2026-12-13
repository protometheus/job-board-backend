// Package config reads and validates settings from the environment. It is the
// only package that reads environment variables.
package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config is the validated service configuration.
type Config struct {
	Host           string   // bind address; 127.0.0.1 by default (local-only)
	Port           int      // default 8080
	DataDir        string   // holds cache.db; default ./data
	ExtraHosts     []string // ALLOWED_HOSTS: Host values besides loopback (the private Cloud Run host)
	AllowedOrigins []string // the web app's origins allowed to make POST requests
	PageSize       int      // jobs per page (5–100)
	ReviewWithLLM  bool     // REVIEW_MODE=llm: resume review by a local model, rules as the fallback
	OllamaURL      string   // loopback URL of the local Ollama
	OllamaModel    string   // model the review asks for
}

const (
	defaultOllamaURL   = "http://127.0.0.1:11434"
	defaultOllamaModel = "qwen3:4b"
)

// DBPath is the SQLite file for the cache and posting history.
func (c Config) DBPath() string { return filepath.Join(c.DataDir, "cache.db") }

// Addr is the listen address.
func (c Config) Addr() string { return fmt.Sprintf("%s:%d", c.Host, c.Port) }

// AllowedHosts are the Host header values the service answers to.
func (c Config) AllowedHosts() []string {
	hosts := []string{fmt.Sprintf("127.0.0.1:%d", c.Port), fmt.Sprintf("localhost:%d", c.Port)}
	return append(hosts, c.ExtraHosts...)
}

// IsLocalOnly reports whether the service is bound to the loopback interface.
func (c Config) IsLocalOnly() bool { return c.Host == "127.0.0.1" || c.Host == "localhost" }

// Load reads the configuration using getenv (os.Getenv in production).
func Load(getenv func(string) string) Config {
	if getenv == nil {
		getenv = os.Getenv
	}
	return Config{
		Host:           orDefault(getenv("HOST"), "127.0.0.1"),
		Port:           clampInt(getenv("PORT"), 8080, 1, 65535),
		DataDir:        orDefault(getenv("DATA_DIR"), "data"),
		ExtraHosts:     splitList(getenv("ALLOWED_HOSTS")),
		AllowedOrigins: splitList(orDefault(getenv("ALLOWED_ORIGINS"), "http://127.0.0.1:3000,http://localhost:3000,chrome-extension://hplmfekkgbifcdnghiplkfjbafalnegb")),
		PageSize:       clampInt(getenv("BOARDS_PAGE_SIZE"), 25, 5, 100),
		ReviewWithLLM:  strings.EqualFold(strings.TrimSpace(getenv("REVIEW_MODE")), "llm"),
		OllamaURL:      loopbackURL(getenv("OLLAMA_URL"), defaultOllamaURL),
		OllamaModel:    orDefault(getenv("OLLAMA_MODEL"), defaultOllamaModel),
	}
}

// loopbackURL returns v when it is an http URL for the local machine, and
// fallback otherwise, so resume text can never be sent to another host.
func loopbackURL(v, fallback string) string {
	u, err := url.Parse(strings.TrimSpace(v))
	if err != nil || u.Scheme != "http" || u.User != nil {
		return fallback
	}
	switch u.Hostname() {
	case "127.0.0.1", "localhost", "::1":
		return strings.TrimRight(u.String(), "/")
	}
	return fallback
}

func orDefault(v, fallback string) string {
	if v = strings.TrimSpace(v); v != "" {
		return v
	}
	return fallback
}

// clampInt parses v, falling back on errors and clamping into [lo, hi].
func clampInt(v string, fallback, lo, hi int) int {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return fallback
	}
	return min(max(n, lo), hi)
}

func splitList(v string) []string {
	var out []string
	for _, part := range strings.Split(v, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
