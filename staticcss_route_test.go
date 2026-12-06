package dashboard_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	dashboard "github.com/larsartmann/go-health-dashboard"
)

const embeddedCSSRoute = "/health/app.css"

func TestStaticCSS_RouteServesEmbeddedStylesheetWithETag(t *testing.T) {
	t.Parallel()

	s := setupDashboard(t)
	defer s.cleanup()

	first := doRequest(t, s.mux, embeddedCSSRoute)
	if first.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", first.Code)
	}

	if ct := first.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
		t.Errorf("Content-Type: want text/css, got %q", ct)
	}

	body := first.Body.String()
	if !strings.Contains(body, ".hidden{display:none}") ||
		!strings.Contains(body, ".dark\\:block") {
		t.Errorf("route must serve the compiled Tailwind stylesheet (%d bytes)", len(body))
	}

	etag := first.Header().Get("ETag")
	if !strings.HasPrefix(etag, `"`) {
		t.Errorf("ETag must be a quoted strong validator, got %q", etag)
	}

	revalidate := doRequestWithHeader(t, s.mux, embeddedCSSRoute, "If-None-Match", etag)
	if revalidate.Code != http.StatusNotModified {
		t.Errorf("If-None-Match with the served ETag: want 304, got %d", revalidate.Code)
	}

	page := doRequest(t, s.mux, "/health").Body.String()
	if !strings.Contains(page, `<link rel="stylesheet" href="`+embeddedCSSRoute+`">`) {
		t.Errorf("zero-config page must link the embedded stylesheet route")
	}
}

func TestStaticCSS_EmptyRouteRemovesLinkAndRoute(t *testing.T) {
	t.Parallel()

	routes := dashboard.DefaultRoutes()
	routes.CSS = ""

	s := setupDashboard(t, dashboard.WithRoutes(routes))
	defer s.cleanup()

	page := doRequest(t, s.mux, "/health").Body.String()
	if strings.Contains(page, "stylesheet") {
		t.Errorf("an empty CSS route must render no stylesheet link")
	}

	if w := doRequest(t, s.mux, embeddedCSSRoute); w.Code != http.StatusNotFound {
		t.Errorf("an empty CSS route must not be registered: want 404, got %d", w.Code)
	}
}

func TestStaticCSS_BasePathMovesRouteAndLink(t *testing.T) {
	t.Parallel()

	s := setupDashboard(t, dashboard.WithBasePath("/monitoring"))
	defer s.cleanup()

	const prefixed = "/monitoring" + embeddedCSSRoute

	page := doRequest(t, s.mux, "/monitoring/health").Body.String()
	if !strings.Contains(page, `<link rel="stylesheet" href="`+prefixed+`">`) {
		t.Errorf("page must link the base-path-prefixed stylesheet %s", prefixed)
	}

	if w := doRequest(t, s.mux, prefixed); w.Code != http.StatusOK {
		t.Errorf("%s: want 200, got %d", prefixed, w.Code)
	}
}

func TestStaticCSS_CSSPathOverridesLinkButKeepsRoute(t *testing.T) {
	t.Parallel()

	s := setupDashboard(t, dashboard.WithCSSPath("/static/app.css"))
	defer s.cleanup()

	page := doRequest(t, s.mux, "/health").Body.String()
	if strings.Contains(page, embeddedCSSRoute) ||
		!strings.Contains(page, `href="/static/app.css"`) {
		t.Errorf("WithCSSPath must replace the embedded stylesheet link with the consumer's")
	}

	if w := doRequest(t, s.mux, embeddedCSSRoute); w.Code != http.StatusOK {
		t.Errorf(
			"the embedded route stays servable for consumers pointing WithCSSPath at it: want 200, got %d",
			w.Code,
		)
	}
}

func TestStaticCSS_MiddlewareWrapsRoute(t *testing.T) {
	t.Parallel()

	var hits int

	s := setupDashboard(t, dashboard.WithMiddleware(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits++

			next.ServeHTTP(w, r)
		})
	}))
	defer s.cleanup()

	if w := doRequest(t, s.mux, embeddedCSSRoute); w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d", w.Code)
	}

	if hits != 1 {
		t.Errorf(
			"stylesheet route must pass through WithMiddleware exactly once, saw %d calls",
			hits,
		)
	}
}

func doRequestWithHeader(
	t *testing.T,
	handler http.Handler,
	target, header, value string,
) *httptest.ResponseRecorder {
	t.Helper()

	w := httptest.NewRecorder()

	r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
	if err != nil {
		t.Fatal(err)
	}

	r.Header.Set(header, value)
	handler.ServeHTTP(w, r)

	return w
}
