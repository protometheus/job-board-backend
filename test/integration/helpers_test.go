//go:build integration

// Package integration tests a running Job Board service over HTTP: the
// deployed Cloud Run service or a local `go run ./cmd/jobboard`. It imports
// nothing from the service so it checks only the public contract.
//
//	LIVE_BASE_URL   required; the suite skips without it (for example http://127.0.0.1:8080)
//	LIVE_ID_TOKEN   optional; sent as "Authorization: Bearer" (Cloud Run IAM)
package integration

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// extensionOrigin is allowed by the service's default and deployed ALLOWED_ORIGINS.
const extensionOrigin = "chrome-extension://hplmfekkgbifcdnghiplkfjbafalnegb"

type response struct {
	status      int
	contentType string
	body        []byte
}

// json decodes the body into a generic map.
func (r response) json(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(r.body, &m); err != nil {
		t.Fatalf("response is not a JSON object (status %d): %v", r.status, err)
	}
	return m
}

func baseURL(t *testing.T) string {
	t.Helper()
	u := strings.TrimRight(os.Getenv("LIVE_BASE_URL"), "/")
	if u == "" {
		t.Skip("LIVE_BASE_URL is not set; skipping the live integration tests")
	}
	return u
}

// call sends one request; headers override the defaults. A timeout of 0 means 2 minutes.
func call(t *testing.T, method, path string, headers map[string]string, body []byte, timeout time.Duration) response {
	t.Helper()
	if timeout == 0 {
		timeout = 2 * time.Minute
	}
	req, err := http.NewRequest(method, baseURL(t)+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if token := os.Getenv("LIVE_ID_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := (&http.Client{Timeout: timeout}).Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("%s %s: reading body: %v", method, path, err)
	}
	return response{status: res.StatusCode, contentType: res.Header.Get("Content-Type"), body: data}
}

func get(t *testing.T, path string) response { return call(t, "GET", path, nil, nil, 0) }

// send sends a same-origin JSON request, as the browser extension does.
func send(t *testing.T, method, path string, body any) response {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return call(t, method, path, map[string]string{"Content-Type": "application/json", "Origin": extensionOrigin}, data, 0)
}

func wantStatus(t *testing.T, r response, want int) {
	t.Helper()
	if r.status != want {
		t.Fatalf("status = %d, want %d; body: %.300s", r.status, want, r.body)
	}
}
