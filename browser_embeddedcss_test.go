package dashboard_test

import (
	"strconv"
	"testing"

	"github.com/chromedp/chromedp"
	dashboard "github.com/larsartmann/go-health-dashboard"
)

// TestBrowser_EmbeddedStylesheetApplies loads the zero-config page exactly
// as a consumer gets it with no options: the Datastar SDK from the embedded
// bundle and the ONLY stylesheet the one the dashboard serves from its
// embedded CSS route — no harness CSS, no CDN. It waits for the SSE
// connection and asserts computed styles only the compiled Tailwind can
// produce: the connection pill lays out as inline-flex and the stat-card
// grid as grid; the class-driven dark mode then flips the theme toggle's
// icon, which proves the stylesheet carries the class-based dark variant
// the Play CDN config used to enable.
func TestBrowser_EmbeddedStylesheetApplies(t *testing.T) {
	t.Parallel()

	s := setupDashboard(t, dashboard.WithEmbeddedDatastarSDK())
	defer s.cleanup()

	session := startBrowserSessionOn(t, s.dash, s.mux, "")
	ctx := session.ctx

	eval := func(expr string) string {
		t.Helper()

		var value string
		if err := chromedp.Do(ctx, evalInto(expr, &value)); err != nil {
			t.Fatalf("evaluate %s: %v", expr, err)
		}

		return value
	}

	waitForSubscriber(t, s.dash)

	if links := eval(
		`String(document.querySelectorAll('link[rel="stylesheet"]').length)`,
	); links != "1" {
		t.Fatalf("want exactly one stylesheet link (the embedded route), saw %s", links)
	}

	if href := eval(
		`document.querySelector('link[rel="stylesheet"]').href`,
	); href != session.server.URL+embeddedCSSRoute {
		t.Fatalf("stylesheet link %q, want the embedded route %s", href, embeddedCSSRoute)
	}

	if rules := eval(
		`String(document.querySelector('link[rel="stylesheet"]').sheet.cssRules.length)`,
	); rules == "0" {
		t.Fatal("the browser parsed zero rules from the embedded stylesheet")
	}

	for _, probe := range []struct {
		name     string
		selector string
		property string
		want     string
	}{
		{"connection pill (blockified inline-flex)", "#conn-state-live", "display", "flex"},
		{"stat card grid", "main .grid", "display", "grid"},
		{"skip link", "a[href='#main-content']", "position", "absolute"},
		{"light theme icon", `svg.dark\:block`, "display", "none"},
	} {
		got := eval(
			`getComputedStyle(document.querySelector(` + strconv.Quote(
				probe.selector,
			) + `)).` + probe.property,
		)
		if got != probe.want {
			t.Errorf("%s: computed %s %q, want %q from the embedded stylesheet",
				probe.name, probe.property, got, probe.want)
		}
	}

	eval(`(()=>{document.documentElement.classList.add('dark'); return 'ok'})()`)

	if got := eval(
		`getComputedStyle(document.querySelector('svg.dark\\:block')).display`,
	); got != "block" {
		t.Errorf(
			"dark theme icon: computed display %q, want block from the class-based dark variant",
			got,
		)
	}

	assertNoBrowserErrors(t, session.errLog)
}
