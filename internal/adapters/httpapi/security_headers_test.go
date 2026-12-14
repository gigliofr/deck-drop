package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// La SPA e le API devono uscire con CSP e Permissions-Policy: senza, un
// eventuale bug di iniezione potrebbe caricare script da qualunque dominio.
func TestSecurityHeaders(t *testing.T) {
	router := NewServer(ServerOptions{WebDistDir: t.TempDir()}).Router()
	for _, path := range []string{"/", "/dips", "/api/v1/health"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		h := rec.Header()
		csp := h.Get("Content-Security-Policy")
		for _, want := range []string{"default-src 'self'", "script-src 'self';", "img-src 'self' data: https://cards.scryfall.io", "object-src 'none'", "frame-ancestors 'self'"} {
			if !strings.Contains(csp, want) {
				t.Errorf("%s: CSP senza %q: %q", path, want, csp)
			}
		}
		if !strings.Contains(h.Get("Permissions-Policy"), "camera=()") {
			t.Errorf("%s: Permissions-Policy mancante: %q", path, h.Get("Permissions-Policy"))
		}
		if h.Get("X-Frame-Options") != "SAMEORIGIN" {
			t.Errorf("%s: X-Frame-Options = %q", path, h.Get("X-Frame-Options"))
		}
	}
}
