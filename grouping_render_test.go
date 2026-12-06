package dashboard_test

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	dashboard "github.com/larsartmann/go-health-dashboard"
)

// stripDecorativeSVGs removes aria-hidden <svg>…</svg> blocks from a
// rendered body so contrast scans judge only content-bearing markup.
// Decorative graphics are exempt from the WCAG 1.4.11 non-text floor, and
// the upstream components' icons (Alert status glyph, chevrons) carry their
// meaning in adjacent text. Rendered SVGs here never nest, so the
// non-greedy match to the first closing tag is exact.
var decorativeSVGRe = regexp.MustCompile(`<svg[^>]*aria-hidden="true"[^>]*>.*?</svg>`)

func stripDecorativeSVGs(body string) string {
	return decorativeSVGRe.ReplaceAllString(body, "")
}

// TestWithGrouping_RendersSourceCards wires WithGrouping end-to-end: the
// plain (un-namespaced) fixture checks land in the fallback Services card
// instead of the severity cards, proving the option reaches the renderer.
func TestWithGrouping_RendersSourceCards(t *testing.T) {
	t.Parallel()

	s := setupDashboardWithFailures(t, dashboard.WithGrouping(dashboard.GroupBySource))
	defer s.cleanup()

	w := doRequest(t, s.mux, "/health")
	if w.Code != http.StatusOK && w.Code != http.StatusServiceUnavailable {
		t.Fatalf("/health: unexpected status %d", w.Code)
	}

	body := w.Body.String()

	if !strings.Contains(body, ">Services<") {
		t.Error("GroupBySource should render the fallback Services card for plain check names")
	}

	if strings.Contains(body, "Critical Failures") {
		t.Error("GroupBySource must not render severity cards")
	}
}

// TestWithNoDatastarRuntime_OmitsSDKDependentUI pins the contract consumers
// like CV need: with a custom patch client instead of the Datastar SDK, the
// filter box, no-match hint, and connection pill are omitted (all three
// would render dead without the SDK's expression engine and fetch events),
// while server-rendered behavior is untouched.
func TestWithNoDatastarRuntime_OmitsSDKDependentUI(t *testing.T) {
	t.Parallel()

	s := setupDashboardWithHealthyServices(t, 3,
		dashboard.WithDatastarSrc("/custom/mini-client.js"),
		dashboard.WithNoDatastarRuntime(),
	)
	defer s.cleanup()

	w := doRequest(t, s.mux, "/health")
	if w.Code != http.StatusOK {
		t.Fatalf("/health: unexpected status %d", w.Code)
	}

	body := w.Body.String()

	// The bootstrap script's SOURCE mentions the pill element ids (its pill
	// section self-guards on their absence), so assert on rendered markup,
	// not bare substrings.
	for _, dead := range []string{"id=\"conn-state-live\"", "id=\"health-filter\"", "data-filter-empty"} {
		if strings.Contains(body, dead) {
			t.Errorf("SDK-dependent UI %q must not render without the Datastar runtime", dead)
		}
	}

	if !strings.Contains(body, "<details") {
		t.Error("server-rendered collapse must keep working without the Datastar runtime")
	}
}

// TestMobileRowStacking_Markup pins the mobile responsive contract: below
// the sm breakpoint (640px) the service table stops laying out as a table —
// the header hides, each row becomes a stacked card, and every cell shows
// its label. Pure Tailwind variants on our own markup (no stylesheet, no
// script), so SSE patches carry the identical classes. The visual side is
// covered by TestBrowser_MobileViewport against the harness CSS stub; the
// real Tailwind pipeline (the embedded stylesheet or a consumer build) is the generator of
// these utilities by construction of the class names.
func TestMobileRowStacking_Markup(t *testing.T) {
	t.Parallel()

	s := setupDashboardWithHealthyServices(t, 2)
	defer s.cleanup()

	w := doRequest(t, s.mux, "/health")
	body := w.Body.String()

	// The upstream-rendered <thead> has no class hook, so the hide rule
	// rides an arbitrary variant on the table element (HTML-escaped in the
	// output: & -> &amp;).
	if !strings.Contains(body, `[&amp;_thead]:max-sm:hidden`) {
		t.Error("table must hide its header row below the sm breakpoint")
	}

	if !strings.Contains(body, `max-sm:[&:not(.hidden)]:block`) {
		t.Error("rows must stack into blocks below the sm breakpoint")
	}

	// The :not(.hidden) guard is load-bearing: the client-side filter hides
	// rows by toggling the hidden class, and without the guard the stacking
	// display:block would out-cascade it on mobile (same specificity, later
	// sort order in generated sheets).
	for _, want := range []string{
		`max-sm:border-b`,
		`max-sm:last:border-b-0`,
		`dark:max-sm:border-gray-700`,
		`>Service</span>`,
		`>Status</span>`,
		`>Details</span>`,
		`sm:hidden">Service`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("mobile stacking markup missing %q", want)
		}
	}

	if strings.Count(body, `sm:hidden">Service`) != 2 {
		t.Errorf("each row must carry a mobile-only Service label, got %d for 2 rows",
			strings.Count(body, `sm:hidden">Service`))
	}
}

// TestRender_ContrastSafeStatusColors locks the WCAG AA color decisions for
// status-bearing text on the live page. The ratios behind every verdict are
// COMPUTED, never hand-copied: TestWCAG_StatusPaletteContrast derives them
// from the Tailwind v3 palette constants and fails the build if any ratio
// crosses the 4.5:1 floor in either direction. This test pins the RENDERED
// half of the same decision: the failing classes must not appear, the safe
// pairs must.
//
// Deliberately out of scope: the upstream CollapsibleSection chevron keeps
// its gray-400 idle class (decorative disclosure icon, upstream-owned
// markup), the Badge/Alert/StatCard chip palettes are upstream's, and the
// upstream Alert's aria-hidden status icon (templ-components v1.26.0 ships
// text-amber-600 there — 3.19:1 clears the 3:1 non-text floor of WCAG
// 1.4.11 for decorative graphics; the 4.5:1 text standard does not apply).
// The scan below strips aria-hidden <svg> elements before checking the
// failing list, so decorative upstream icons cannot trip the text bans
// while any -600 tone on real text still fails.
func TestRender_ContrastSafeStatusColors(t *testing.T) {
	t.Parallel()

	s := setupDashboardWithFailures(t,
		dashboard.WithEmbeddedDatastarSDK(),
		dashboard.WithDatastarSrc("/static/datastar.js"),
	)
	defer s.cleanup()

	w := doRequest(t, s.mux, "/health")
	body := stripDecorativeSVGs(w.Body.String())

	for _, failing := range []string{
		`text-green-600`, // 3.30:1 on white — computed in contrast_test.go
		`text-amber-600`, // 3.19:1 on white — text only; decorative icons are stripped above
		// The pre-fix raw-key form (2.54:1 on white, 3.04:1 on dark). The
		// failures fixture uses plain names, so the raw-key line itself may
		// not render here — the assertion guards against reintroduction.
		`font-mono text-xs text-gray-400 dark:text-gray-500`,
	} {
		if strings.Contains(body, failing) {
			t.Errorf("rendered page uses contrast-failing color class %q", failing)
		}
	}

	for _, want := range []string{
		`text-green-700 dark:text-green-400`,
		`text-amber-700 dark:text-amber-400`,
		`text-red-600 dark:text-red-400`, // 4.83:1 on white — passes (computed)
		// Details dash and raw check keys: the 2.54:1 pre-fix form was
		// replaced by this pair (4.83:1 on white, 5.78:1 on the dark
		// card surface — computed in contrast_test.go).
		`text-gray-500 dark:text-gray-400`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("rendered page missing contrast-safe color class %q", want)
		}
	}
}
