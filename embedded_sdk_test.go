package dashboard_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	dstarstatic "github.com/larsartmann/go-datastar/static"
	health "github.com/larsartmann/go-health"
	dashboard "github.com/larsartmann/go-health-dashboard"
)

// TestEmbeddedSDK_ServesPinnedBundle verifies WithEmbeddedDatastarSDK
// registers Routes.DatastarJS serving byte-identical SDK bytes and points
// the HTML script tag at it.
func TestEmbeddedSDK_ServesPinnedBundle(t *testing.T) {
	t.Parallel()

	s := setupDashboard(t, dashboard.WithEmbeddedDatastarSDK())
	defer s.cleanup()

	w := doRequest(t, s.mux, "/health/datastar.js")
	if w.Code != http.StatusOK {
		t.Fatalf("embedded SDK: want 200, got %d", w.Code)
	}

	if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/javascript") {
		t.Errorf("Content-Type: want text/javascript, got %q", ct)
	}

	if got := w.Body.Bytes(); string(got) != string(dstarstatic.Bytes()) {
		t.Errorf("served bytes differ from the pinned go-datastar/static bundle")
	}

	html := doRequest(t, s.mux, "/health").Body.String()
	if !strings.Contains(html, `src="/health/datastar.js"`) {
		t.Errorf("HTML script tag does not reference the embedded SDK path:\n%.400s", html)
	}
}

// TestEmbeddedSDK_DisabledByDefault pins the opt-in contract.
func TestEmbeddedSDK_DisabledByDefault(t *testing.T) {
	t.Parallel()

	s := setupDashboard(t)
	defer s.cleanup()

	if w := doRequest(t, s.mux, "/health/datastar.js"); w.Code != http.StatusNotFound {
		t.Errorf("embedded SDK without the option: want 404, got %d", w.Code)
	}
}

// TestEmbeddedSDK_RespectsBasePath verifies the SDK route participates in
// WithBasePath resolution (the order-independent kind).
func TestEmbeddedSDK_RespectsBasePath(t *testing.T) {
	t.Parallel()

	d := dashboard.New(
		newStubProber(health.Response{}),
		dashboard.WithEmbeddedDatastarSDK(),
		dashboard.WithBasePath("/admin"),
	)

	if got := d.Routes().DatastarJS; got != "/admin/health/datastar.js" {
		t.Fatalf("DatastarJS: want /admin/health/datastar.js, got %q", got)
	}
}

// TestStaticAssets_ETagAnd304 pins the validator contract of the two
// embedded assets (#40): a strong ETag on every 200, a 304 with no body
// when If-None-Match matches (plain, weak, list, wildcard), and a full 200
// when it names something else. It also pins Cache-Control to revalidate on
// every use, because the asset URLs are stable across releases while their
// bytes change.
func TestStaticAssets_ETagAnd304(t *testing.T) {
	t.Parallel()

	s := setupDashboard(t, dashboard.WithEmbeddedDatastarSDK())
	defer s.cleanup()

	const wantCacheControl = "public, max-age=0, must-revalidate"

	for _, target := range []string{"/health/datastar.js", "/favicon.svg"} {
		first := doRequest(t, s.mux, target)
		if first.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d", target, first.Code)
		}

		etag := first.Header().Get("ETag")
		if len(etag) < 3 || etag[0] != '"' || etag[len(etag)-1] != '"' {
			t.Fatalf("%s: ETag must be a quoted strong validator, got %q", target, etag)
		}

		if cc := first.Header().Get("Cache-Control"); cc != wantCacheControl {
			t.Errorf(
				"%s: Cache-Control: want %q, got %q (a cached copy from a previous release must never be reused without revalidation)",
				target,
				wantCacheControl,
				cc,
			)
		}

		matching := []string{etag, "W/" + etag, `"nope", ` + etag, etag + `, "nope"`, "*"}
		for _, inm := range matching {
			req := httptest.NewRequest(http.MethodGet, target, nil)
			req.Header.Set("If-None-Match", inm)

			w := httptest.NewRecorder()
			s.mux.ServeHTTP(w, req)

			if w.Code != http.StatusNotModified {
				t.Errorf("%s If-None-Match %q: want 304, got %d", target, inm, w.Code)
			}

			if w.Body.Len() != 0 {
				t.Errorf(
					"%s If-None-Match %q: 304 must carry no body, got %d bytes",
					target,
					inm,
					w.Body.Len(),
				)
			}
		}

		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set("If-None-Match", `"nope"`)

		w := httptest.NewRecorder()
		s.mux.ServeHTTP(w, req)

		if w.Code != http.StatusOK || w.Body.Bytes() == nil || w.Body.Len() != first.Body.Len() {
			t.Errorf(
				"%s If-None-Match \"nope\": want 200 with the full body, got %d (%d bytes)",
				target,
				w.Code,
				w.Body.Len(),
			)
		}
	}
}
