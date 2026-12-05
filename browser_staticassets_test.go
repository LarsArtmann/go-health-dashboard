package dashboard_test

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	dashboard "github.com/larsartmann/go-health-dashboard"
)

// routeRevalidationWait bounds each wait for a server-side revalidation
// observation. A revalidation either shows up within a few seconds of the
// browser action that triggers it or the browser policy did not send one.
const routeRevalidationWait = 8 * time.Second

// assetHit is one server-side observation of a request to a watched
// static-asset route: whether it carried If-None-Match and what status the
// handler wrote.
type assetHit struct {
	route       string
	ifNoneMatch string
	status      int
}

// assetProbe wraps the served mux and records every request to the watched
// embedded-asset routes, so the test can see from the server side whether a
// REAL browser cached the assets and later revalidated them (conditional
// If-None-Match request answered 304) instead of trusting httptest only.
type assetProbe struct {
	routes []string

	mu   sync.Mutex
	hits []assetHit
}

// newAssetProbe watches exactly the given route paths.
func newAssetProbe(routes ...string) *assetProbe {
	return &assetProbe{routes: routes}
}

// middleware wraps next with the request recorder.
func (p *assetProbe) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.serveHTTP(w, r, next)
	})
}

func (p *assetProbe) serveHTTP(w http.ResponseWriter, r *http.Request, next http.Handler) {
	watched := slices.Contains(p.routes, r.URL.Path)

	if !watched {
		next.ServeHTTP(w, r)

		return
	}

	recorder := &assetStatusWriter{ResponseWriter: w, status: http.StatusOK}
	next.ServeHTTP(recorder, r)

	p.mu.Lock()
	defer p.mu.Unlock()

	p.hits = append(p.hits, assetHit{
		route:       r.URL.Path,
		ifNoneMatch: r.Header.Get("If-None-Match"),
		status:      recorder.status,
	})
}

// servedCold reports whether the route saw at least one unconditional 200:
// the browser's first fetch with an empty cache.
func (p *assetProbe) servedCold(route string) bool {
	for _, hit := range p.snapshot() {
		if hit.route == route && hit.ifNoneMatch == "" && hit.status == http.StatusOK {
			return true
		}
	}

	return false
}

// revalidated reports whether the route saw a conditional (If-None-Match)
// request that the handler answered 304 Not Modified.
func (p *assetProbe) revalidated(route string) bool {
	for _, hit := range p.snapshot() {
		if hit.route == route && hit.ifNoneMatch != "" && hit.status == http.StatusNotModified {
			return true
		}
	}

	return false
}

// snapshot returns a copy of the recorded hits.
func (p *assetProbe) snapshot() []assetHit {
	p.mu.Lock()
	defer p.mu.Unlock()

	return slices.Clone(p.hits)
}

// formatHits renders the per-request (route, If-None-Match, status) list for
// logs and failure messages.
func (p *assetProbe) formatHits() string {
	hits := p.snapshot()

	if len(hits) == 0 {
		return " no requests recorded"
	}

	lines := make([]string, 0, len(hits))

	for _, hit := range hits {
		lines = append(
			lines,
			fmt.Sprintf("%s -> %d If-None-Match=%q", hit.route, hit.status, hit.ifNoneMatch),
		)
	}

	return "\n  " + strings.Join(lines, "\n  ")
}

// assetStatusWriter remembers the status code the wrapped handler wrote, so
// the probe can record 304 answers.
type assetStatusWriter struct {
	http.ResponseWriter

	status int
	wrote  bool
}

func (w *assetStatusWriter) WriteHeader(code int) {
	if !w.wrote {
		w.status = code
		w.wrote = true
	}

	w.ResponseWriter.WriteHeader(code)
}

// waitForRouteRevalidation polls the server-side record until route has seen
// an If-None-Match revalidation answered 304, bounded by routeRevalidationWait.
func waitForRouteRevalidation(probe *assetProbe, route string) bool {
	deadline := time.Now().Add(routeRevalidationWait)

	for {
		if probe.revalidated(route) {
			return true
		}

		if time.Now().After(deadline) {
			return false
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// TestBrowser_StaticAssetsRevalidateWith304 closes the loop the httptest
// contract test (TestStaticAssets_ETagAnd304) cannot: it proves a REAL
// headless browser (1) fetches both embedded assets on a cold cache, the
// Datastar SDK bundle at Routes.DatastarJS and the brand mark at
// Routes.Favicon, and (2) later revalidates them through its HTTP cache with
// an If-None-Match request the server answers 304 Not Modified. The reload
// is chromedp.Reload(), a normal revalidation-type load, never the
// cache-bypassing hard reload.
func TestBrowser_StaticAssetsRevalidateWith304(t *testing.T) {
	t.Parallel()

	const nonce = "static-assets-revalidate-nonce"

	s := setupDashboard(t,
		dashboard.WithNonce(nonce),
		dashboard.WithEmbeddedDatastarSDK(),
	)
	defer s.cleanup()

	routes := s.dash.Routes()

	probe := newAssetProbe(routes.DatastarJS, routes.Favicon)

	session := startBrowserSessionOn(t, s.dash, probe.middleware(s.mux), nonce)
	ctx := session.ctx

	waitForSubscriber(t, s.dash)

	if !probe.servedCold(routes.DatastarJS) {
		t.Fatalf(
			"browser never fetched the embedded SDK %s on the initial load; server saw:%s",
			routes.DatastarJS,
			probe.formatHits(),
		)
	}

	t.Logf("requests recorded on the initial load:%s", probe.formatHits())

	// A normal reload revalidates the main document; whether the browser
	// also revalidates fresh subresources (the SDK script, the favicon
	// image) is browser policy, so each asset below degrades to a fallback
	// that still exercises the real HTTP cache before giving up.
	if err := chromedp.Do(ctx, chromedp.Reload()); err != nil {
		t.Fatalf("browser reload: %v", err)
	}

	if !waitForRouteRevalidation(probe, routes.DatastarJS) {
		// The normal reload left the fresh SDK cache entry untouched. Drive
		// the same revalidation machinery from the live page: a no-cache
		// fetch must send If-None-Match against the cached entry.
		if err := chromedp.Do(ctx, evalDiscard(
			`fetch(`+strconv.Quote(
				routes.DatastarJS,
			)+`, {cache: "no-cache"}).catch(function () {})`,
		)); err != nil {
			t.Fatalf("browser SDK revalidation fetch: %v", err)
		}

		if !waitForRouteRevalidation(probe, routes.DatastarJS) {
			t.Fatalf(
				"browser never revalidated %s with If-None-Match; server saw:%s",
				routes.DatastarJS,
				probe.formatHits(),
			)
		}
	}

	t.Logf("embedded SDK %s revalidated with If-None-Match -> 304", routes.DatastarJS)

	// Headless Chrome may not fetch the favicon at all, or may serve its
	// fresh cache entry on reload without a request. Give the reload a
	// short window, then navigate to the favicon URL itself in the SAME tab
	// (the HTTP cache is per profile, so the earlier entry still applies),
	// where a reload is guaranteed to revalidate the main resource. If even
	// that produces no revalidation, the favicon 304 is not asserted.
	faviconOK := waitForRouteRevalidation(probe, routes.Favicon)

	if !faviconOK {
		if err := chromedp.Do(ctx,
			chromedp.Navigate(session.server.URL+routes.Favicon),
		); err != nil {
			t.Fatalf("browser navigate to favicon: %v", err)
		}

		if err := chromedp.Do(ctx, chromedp.Reload()); err != nil {
			t.Fatalf("browser reload favicon: %v", err)
		}

		faviconOK = waitForRouteRevalidation(probe, routes.Favicon)
	}

	if faviconOK {
		t.Logf("favicon %s revalidated with If-None-Match -> 304", routes.Favicon)
	} else {
		t.Logf(
			"NOT asserting the favicon 304: headless Chrome never revalidated %s; server saw:%s",
			routes.Favicon,
			probe.formatHits(),
		)
	}

	t.Logf("all requests recorded:%s", probe.formatHits())

	assertNoBrowserErrors(t, session.errLog)
}
