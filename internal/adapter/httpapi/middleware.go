package httpapi

import (
	"log/slog"
	"net/http"
	"strings"
)

// localOnly guards against other websites driving this local service.
//
//   - Host check: blocks DNS rebinding, where a malicious site points its own
//     hostname at 127.0.0.1 so the browser treats this service as "same origin".
//   - Origin check on state-changing requests: blocks cross-site posts (CSRF).
//     The allowed origins are the web app's (requests arrive via its proxy,
//     which forwards the browser's Origin header).
func localOnly(allowedHosts, allowedOrigins map[string]bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowedHosts[strings.ToLower(r.Host)] {
			writeError(w, http.StatusForbidden, "Forbidden host")
			return
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if origin := r.Header.Get("Origin"); origin == "" || !allowedOrigins[strings.ToLower(origin)] {
				writeError(w, http.StatusForbidden, "Forbidden origin")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// securityHeaders sets conservative headers on every response. The default CSP
// (default-src 'none') suits JSON; the status page replaces it with its own
// self-only policy (see page.go). Nothing may be framed or sniffed.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// recoverer turns panics into a generic 500 and logs the details server-side.
func recoverer(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				log.Error("panic serving request", "path", r.URL.Path, "panic", v)
				writeError(w, http.StatusInternalServerError, "Internal server error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
