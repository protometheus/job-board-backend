package httpapi

import (
	"embed"
	"net/http"
)

// The status page is static HTML/CSS/JS compiled into the binary. It is the
// service's only non-JSON response: it reads /api/status from its own origin
// and renders it with textContent (no templates, no inline code).
//
//go:embed web/status.html web/status.css web/status.js
var web embed.FS

// pageCSP allows only this origin's own script, style and API calls (plus the
// inline data: favicon). JSON responses keep the stricter default-src 'none'.
const pageCSP = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; " +
	"connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

// servePage serves one embedded file with the page CSP.
func servePage(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		body, err := web.ReadFile(name)
		if err != nil { // only possible if the embed list and this name diverge
			writeError(w, http.StatusInternalServerError, "Internal server error")
			return
		}
		w.Header().Set("Content-Security-Policy", pageCSP)
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(body)
	}
}

// registerStatusPage serves the page at /status (and redirects / there).
func registerStatusPage(mux *http.ServeMux) {
	mux.HandleFunc("GET /status", servePage("web/status.html", "text/html; charset=utf-8"))
	mux.HandleFunc("GET /status/status.css", servePage("web/status.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /status/status.js", servePage("web/status.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/status", http.StatusFound)
	})
}
