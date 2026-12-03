package dashboard_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	health "github.com/larsartmann/go-health"
	dashboard "github.com/larsartmann/go-health-dashboard"
	"github.com/larsartmann/go-health/aggregate"
	"github.com/samber/do/v2"
)

// sourceCardKey is the localStorage key a pass-status source card persists
// its collapse state under (the page's storageKey, mirrored for assertions).
func sourceCardKey(source string) string {
	return "health-source-" + source + "-collapsed"
}

// collapseStatesFunction evaluates to an object mapping every collapsible
// card's persistence key to "open" or "closed".
const collapseStatesFunction = `function () {
	var states = {};
	var cards = document.querySelectorAll("details[data-collapsible]");
	for (var i = 0; i < cards.length; i++) {
		states[cards[i].getAttribute("data-collapsible")] = cards[i].open ? "open" : "closed";
	}
	return states;
}`

// collapseStatesJS is collapseStatesFunction serialized for decoding in Go.
const collapseStatesJS = "JSON.stringify((" + collapseStatesFunction + ")())"

// collapseStorageJS serializes every health-* localStorage key the page
// wrote, so a test can pin exactly which keys exist.
const collapseStorageJS = `(function () {
	var stored = {};
	for (var i = 0; i < localStorage.length; i++) {
		var key = localStorage.key(i);
		if (key.indexOf("health-") === 0) {
			stored[key] = localStorage.getItem(key);
		}
	}
	return JSON.stringify(stored);
})()`

// armPatchCounterJS counts applied Datastar patch events on window, so a test
// can wait for a number of real patch cycles instead of sleeping.
const armPatchCounterJS = `window.__healthPatchCount = 0;
document.addEventListener("datastar-fetch", function (e) {
	var type = e.detail && e.detail.type;
	if (type && type.indexOf("datastar-patch-") === 0) {
		window.__healthPatchCount++;
	}
});`

// collapseStatesMatchJS is a predicate that is true while every collapsible
// card's state equals want, key for key and with no card left over.
func collapseStatesMatchJS(want map[string]string) string {
	pairs := make([]string, 0, len(want))

	for _, key := range slices.Sorted(maps.Keys(want)) {
		pairs = append(pairs, fmt.Sprintf("%q:%q", key, want[key]))
	}

	return `(function () {
		var want = {` + strings.Join(pairs, ",") + `};
		var got = (` + collapseStatesFunction + `)();
		for (var k in want) {
			if (want[k] !== got[k]) {
				return false;
			}
		}
		for (var k in got) {
			if (!(k in want)) {
				return false;
			}
		}
		return true;
	})()`
}

func decodeStringMap(t *testing.T, raw string) map[string]string {
	t.Helper()

	decoded := map[string]string{}

	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		t.Fatalf("browser returned invalid JSON %q: %v", raw, err)
	}

	return decoded
}

// collapseStates reads every collapsible card's current open/closed state.
func collapseStates(t *testing.T, ctx context.Context) map[string]string {
	t.Helper()

	var raw string

	if err := chromedp.Do(ctx, evalInto(collapseStatesJS, &raw)); err != nil {
		t.Fatalf("read collapse states: %v", err)
	}

	return decodeStringMap(t, raw)
}

func patchCount(t *testing.T, ctx context.Context) int64 {
	t.Helper()

	var count int64

	if err := chromedp.Do(ctx, evalInto(`window.__healthPatchCount || 0`, &count)); err != nil {
		t.Fatalf("read patch counter: %v", err)
	}

	return count
}

// holdCollapseStates asserts that want holds across at least minPatches SSE
// patches. Every patch re-derives each card's server-side default, so
// surviving patches is what proves the stored choice is re-applied. A
// mismatch only fails once it persists across three samples, so a patch
// merge observed mid-application cannot fail the test.
func holdCollapseStates(
	t *testing.T,
	ctx context.Context,
	want map[string]string,
	minPatches int64,
) {
	t.Helper()

	start := patchCount(t, ctx)
	deadline := time.Now().Add(30 * time.Second)
	mismatches := 0

	for {
		patches := patchCount(t, ctx) - start

		if maps.Equal(collapseStates(t, ctx), want) {
			if patches >= minPatches {
				return
			}

			mismatches = 0
		} else {
			mismatches++

			if mismatches >= 3 {
				t.Fatalf(
					"collapse states drifted across %d patches: want %v, got %v",
					patches,
					want,
					collapseStates(t, ctx),
				)
			}
		}

		if time.Now().After(deadline) {
			t.Fatalf("only %d of %d SSE patches arrived within 30s", patches, minPatches)
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// assertCollapseStorage pins exactly which health-* localStorage keys exist.
func assertCollapseStorage(t *testing.T, ctx context.Context, want map[string]string) {
	t.Helper()

	var raw string

	if err := chromedp.Do(ctx, evalInto(collapseStorageJS, &raw)); err != nil {
		t.Fatalf("read localStorage: %v", err)
	}

	if got := decodeStringMap(t, raw); !maps.Equal(got, want) {
		t.Errorf("localStorage health-* keys = %v, want exactly %v", got, want)
	}
}

// toggleCard clicks a card's summary until the card reports want. A
// PushAlways patch can replace the node between chromedp's lookup and its
// click, so a click is retried; the state read decides, never the click's
// own error.
func toggleCard(t *testing.T, ctx context.Context, key, want string) {
	t.Helper()

	summary := chromedp.CSS(`details[data-collapsible="` + key + `"] summary`)

	for range 3 {
		if err := chromedp.Do(ctx, chromedp.Click(summary)); err != nil {
			t.Logf("click %s summary: %v", key, err)
		}

		if state := collapseStates(t, ctx)[key]; state == want {
			return
		}
	}

	t.Fatalf("card %s never reported %q after three summary clicks", key, want)
}

// newHealthySource builds a started probe with one healthy check, named as
// the hub's remotes are (source/check).
func newHealthySource(t *testing.T, name, check string) aggregate.Source {
	t.Helper()

	injector := do.New()
	provideHealthy(injector, check)
	invoke[*healthyService](t, injector, check)

	probe := health.New(injector, health.WithRefreshInterval(100*time.Millisecond))
	if err := probe.Start(t.Context()); err != nil {
		t.Fatalf("%s probe start: %v", name, err)
	}

	t.Cleanup(probe.Shutdown)

	return aggregate.Source{Name: name, Probe: probe}
}

// TestBrowser_SourceCollapsePersistPerCard proves per-key collapse
// persistence end to end on a source-grouped page: folding one source card
// writes only that card's localStorage key, the choice survives SSE patches
// and a reload, and a second card moves independently. The severity-mode
// test shares the script but has a single card, so it cannot see one key
// leaking onto every card.
func TestBrowser_SourceCollapsePersistPerCard(t *testing.T) {
	t.Parallel()

	const nonce = "browser-source-collapse-nonce"

	cvKey, tqKey, webKey := sourceCardKey("cv"), sourceCardKey("tq"), sourceCardKey("web")

	sources := []aggregate.Source{
		newHealthySource(t, "cv", "database"),
		newHealthySource(t, "tq", "queue"),
		newHealthySource(t, "web", "cache"),
	}

	agg, err := aggregate.New(sources...)
	if err != nil {
		t.Fatalf("aggregate.New: %v", err)
	}

	s := setupDashboardWithProber(t, agg,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
		dashboard.WithGrouping(dashboard.GroupBySource),
		dashboard.WithPersistCollapse(),
		dashboard.WithPushMode(dashboard.PushAlways),
		dashboard.WithPushInterval(200*time.Millisecond),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, nonce)
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)

	if err := chromedp.Do(ctx, evalDiscard(armPatchCounterJS)); err != nil {
		t.Fatalf("arm patch counter: %v", err)
	}

	// A fresh profile stores nothing, so three one-row cards (below the
	// collapse threshold) start open, each under its own key.
	allOpen := map[string]string{cvKey: "open", tqKey: "open", webKey: "open"}

	waitForJS(t, ctx, collapseStatesMatchJS(allOpen))
	holdCollapseStates(t, ctx, allOpen, 2)

	assertCollapseStorage(t, ctx, map[string]string{})

	// Folding cv writes cv's key only: no shared severity-mode key, and
	// nothing for the cards the operator did not touch.
	toggleCard(t, ctx, cvKey, "closed")

	cvClosed := map[string]string{cvKey: "closed", tqKey: "open", webKey: "open"}

	assertCollapseStorage(t, ctx, map[string]string{cvKey: "closed"})
	holdCollapseStates(t, ctx, cvClosed, 3)

	// A reload re-derives every card's default server-side; the stored
	// choice must win again, for cv only.
	if err := chromedp.Do(ctx, chromedp.Navigate(session.server.URL+"/health")); err != nil {
		t.Fatalf("browser reload: %v", err)
	}

	if err := chromedp.Do(ctx, evalDiscard(armPatchCounterJS)); err != nil {
		t.Fatalf("re-arm patch counter after reload: %v", err)
	}

	waitForJS(t, ctx, collapseStatesMatchJS(cvClosed))
	holdCollapseStates(t, ctx, cvClosed, 2)

	assertCollapseStorage(t, ctx, map[string]string{cvKey: "closed"})

	// Re-opening cv and folding tq moves the two keys independently; web
	// is never touched and stays open throughout.
	toggleCard(t, ctx, cvKey, "open")
	toggleCard(t, ctx, tqKey, "closed")

	cvOpenTqClosed := map[string]string{cvKey: "open", tqKey: "closed", webKey: "open"}

	assertCollapseStorage(t, ctx, map[string]string{cvKey: "open", tqKey: "closed"})
	holdCollapseStates(t, ctx, cvOpenTqClosed, 3)

	assertNoBrowserErrors(t, errLog)
}
