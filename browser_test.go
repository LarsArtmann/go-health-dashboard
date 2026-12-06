package dashboard_test

import (
	"bufio"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/remote"
	dstarstatic "github.com/larsartmann/go-datastar/static"
	health "github.com/larsartmann/go-health"
	dashboard "github.com/larsartmann/go-health-dashboard"
	"github.com/larsartmann/go-health/aggregate"
	healthfederation "github.com/larsartmann/go-health/federation"
	"github.com/samber/do/v2"
)

// chromeNetworkPreflightTimeout bounds the one-off probe that proves this
// host's Chromium can actually complete an HTTP load.
const chromeNetworkPreflightTimeout = 12 * time.Second

// chromePreflight runs the network probe at most once and caches the verdict:
// it costs a Chrome launch and cannot change within a test binary's run.
type chromePreflight struct {
	once sync.Once
	err  error
}

// chromeNetworkPreflight is the process-wide preflight verdict.
var chromeNetworkPreflight = &chromePreflight{}

// browserSkipVerdictOnce keeps the suite-level skip line to one per binary.
var browserSkipVerdictOnce sync.Once

// browserSkipVerdict prints the loud suite verdict, at most once per test
// binary: per-test SKIP lines scroll by quietly, and a green run then says
// nothing about whether the browser tests executed at all.
func browserSkipVerdict(reason string) {
	browserSkipVerdictOnce.Do(func() {
		fmt.Fprintf(os.Stderr, ">>> browser suite: SELF-SKIPPED (%s)\n", reason)
	})
}

// check runs the probe once and returns the cached verdict.
func (p *chromePreflight) check(chromePath string) error {
	p.once.Do(func() { p.err = probeChromeNetwork(chromePath) })

	return p.err
}

// usableChrome returns a Chrome/Chromium executable that can load an HTTP
// page, or skips the test. Resolution order: GO_HEALTH_DASHBOARD_CHROME env
// var, then well-known binary names on PATH.
//
// A binary on disk is not proof of a working browser. This host has been
// observed rendering data: URLs in 500ms while every http:// navigation hung
// forever (no connect ever reached the target server), which turns each
// browser test into a 150s timeout instead of an honest skip. The preflight
// probes once per test binary and skips with the reason attached.
func usableChrome(t *testing.T) string {
	t.Helper()

	chromePath := locateChrome(t)

	if err := chromeNetworkPreflight.check(chromePath); err != nil {
		browserSkipVerdict("this host's Chromium cannot complete an HTTP load")
		t.Skipf(
			"this host's Chromium cannot complete an HTTP load (%v); set GO_HEALTH_DASHBOARD_CHROME to a working browser or run browser tests on a healthy host",
			err,
		)
	}

	return chromePath
}

// locateChrome resolves the Chrome/Chromium executable, skipping when none is
// installed.
func locateChrome(t *testing.T) string {
	t.Helper()

	if p := os.Getenv("GO_HEALTH_DASHBOARD_CHROME"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}

		t.Fatalf("GO_HEALTH_DASHBOARD_CHROME is set but the file does not exist: %s", p)
	}

	for _, name := range []string{"google-chrome-stable", "google-chrome", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}

	browserSkipVerdict("no Chrome/Chromium binary found")
	t.Skip(
		"no Chrome/Chromium binary found; set GO_HEALTH_DASHBOARD_CHROME to enable browser tests",
	)

	return ""
}

// probeChromeNetwork asks headless Chrome to render a page served over
// loopback HTTP and reports why that failed. Any failure here is a host
// problem, never a dashboard problem, so callers skip instead of failing.
func probeChromeNetwork(chromePath string) error {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(
			w,
			"<!doctype html><html><body><h1>chrome-preflight</h1></body></html>",
		)
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), chromeNetworkPreflightTimeout)
	defer cancel()

	cmd := exec.CommandContext(
		ctx,
		chromePath,
		"--headless",
		"--no-sandbox",
		"--disable-gpu",
		"--dump-dom",
		server.URL+"/",
	)
	cmd.WaitDelay = 2 * time.Second

	output, err := cmd.Output()
	if ctx.Err() != nil {
		return fmt.Errorf(
			"no HTTP response within %s (the navigation never reached the httptest server)",
			chromeNetworkPreflightTimeout,
		)
	}

	if err != nil {
		return fmt.Errorf("run chromium --dump-dom: %w", err)
	}

	if !strings.Contains(string(output), "chrome-preflight") {
		return errors.New("chromium --dump-dom returned no rendered probe page")
	}

	return nil
}

// freePort reserves an ephemeral TCP port and immediately releases it, so
// Chrome can be pinned to a concrete debugging port — this Chromium build
// never announces a DevTools websocket when asked for port 0.
func freePort(t *testing.T) int {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve free port: %v", err)
	}

	defer listener.Close()

	tcpAddr, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("reserved address is not TCP: %v", listener.Addr())
	}

	return tcpAddr.Port
}

// browserSerial gates all browser tests: headless Chrome startups are
// heavyweight and contend for CPU with parallel launches on loaded machines,
// which historically pushed startup past the announce timeout. Running them
// one at a time trades a little wall time for reliability.
var browserSerial sync.Mutex

// lastChromeLaunch records the wall time of the most recent Chrome launch
// (process start → DevTools websocket announce) for
// TestMeasureChromeLaunchLatency. Written under browserSerial; the
// measurement test is the only reader and must run in isolation so no
// other test launches Chrome concurrently.
var lastChromeLaunch atomic.Int64

// browserHostLockFile is the cross-process serialization lock (M19,
// 2026-11-12): browserSerial only serializes goroutines of ONE test
// process, but the host runs many agent/test processes at once — the
// 2026-10-28 incident class was ~95 leaked Chromium processes from
// concurrent sessions competing for the same CPU. An flock on this file
// held for each browser session's lifetime makes any process' browser
// tests take turns, exactly mirroring the in-process mutex semantics.
const browserHostLockFile = "go-health-dashboard-browser-serial.lock"

// lockBrowserHost takes the cross-process flock and returns its release
// func. Blocking flock: waiters queue in arrival order like the in-process
// mutex; the session timeout (45s announce) bounds any single holder.
func lockBrowserHost(t *testing.T) func() {
	t.Helper()

	return flockExclusive(t, filepath.Join(os.TempDir(), browserHostLockFile))
}

// flockExclusive takes a blocking exclusive flock on path and returns its
// release func.
func flockExclusive(t *testing.T, path string) func() {
	t.Helper()

	lockFile, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatalf("browser host lock open: %v", err)
	}

	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX); err != nil {
		_ = lockFile.Close()
		t.Fatalf("browser host lock: %v", err)
	}

	return func() {
		_ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
		_ = lockFile.Close()
	}
}

// startHeadlessChrome launches Chrome manually with a concrete DevTools port
// and returns the websocket debugger URL parsed from stderr. chromedp's own
// launcher queries the debugger over 127.0.0.1, which hangs when Chrome
// binds the DevTools listener to IPv6 ::1 only — parsing the announced URL
// avoids that failure mode entirely.
func startHeadlessChrome(t *testing.T, chromePath string) (string, func()) {
	t.Helper()

	launchedAt := time.Now()

	browserSerial.Lock()
	releaseHost := lockBrowserHost(t)
	release := func() {
		releaseHost()
		browserSerial.Unlock()
	}

	// t.TempDir cleanup races Chrome's renderer children, which keep writing
	// into the profile after the browser process exits — removal is retried
	// in stopChrome instead.
	//nolint:usetesting // see above
	profileDir, err := os.MkdirTemp("", "go-health-dashboard-chrome-")
	if err != nil {
		release()

		t.Fatalf("chrome profile dir: %v", err)
	}

	cmd := exec.Command(chromePath,
		"--headless",
		"--no-sandbox",
		"--disable-gpu",
		"--remote-debugging-port="+strconv.Itoa(freePort(t)),
		"--user-data-dir="+profileDir,
		"about:blank",
	)

	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatalf("chrome stderr pipe: %v", err)
	}

	if err := cmd.Start(); err != nil {
		release()

		t.Fatalf("chrome start: %v", err)
	}

	lines := make(chan string)

	go func() {
		defer close(lines)

		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
	}()

	timeout := time.After(45 * time.Second)

	// stopChrome terminates the browser and removes the profile. Renderer
	// child processes may outlive the browser process for a few milliseconds
	// and keep writing into the profile, so removal retries briefly before
	// giving up (the OS temp dir is the final safety net).
	stopChrome := func() {
		defer release()

		_ = cmd.Process.Signal(os.Interrupt)
		_ = cmd.Wait()

		for range 3 {
			if err := os.RemoveAll(profileDir); err == nil {
				return
			}

			time.Sleep(100 * time.Millisecond)
		}
	}

	for {
		select {
		case <-timeout:
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			_ = os.RemoveAll(profileDir)
			release()

			t.Fatal("chrome did not announce a DevTools websocket within 45s")
		case line, ok := <-lines:
			if !ok {
				_ = cmd.Wait()
				_ = os.RemoveAll(profileDir)
				release()

				t.Fatal("chrome exited before announcing a DevTools websocket")
			}

			if url, found := strings.CutPrefix(line, "DevTools listening on "); found {
				lastChromeLaunch.Store(int64(time.Since(launchedAt)))

				return url, stopChrome
			}
		}
	}
}

// strictCSPMiddleware serves a locked-down CSP: no unsafe-inline for scripts
// or styles, everything self-hosted. 'unsafe-eval' is required because the
// Datastar SDK compiles its data-* expressions with the Function
// constructor — without it the bundle throws "GenerateExpression" during
// init and the SSE connection never opens.
func strictCSPMiddleware(nonce string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; "+
				"script-src 'self' 'nonce-"+nonce+"' 'unsafe-eval'; "+
				"style-src 'self'; "+
				"img-src 'self' data:; "+
				"connect-src 'self'; "+
				"font-src 'self'; "+
				"object-src 'none'; "+
				"base-uri 'self'")
		next.ServeHTTP(w, r)
	})
}

// browserSession bundles the shared browser-test rig: the serving HTTP
// server, the Chrome allocator context (for tests that open extra tabs),
// the first tab's execution context and cancel (for tests that release the
// tab mid-test), and that tab's console-error log.
type browserSession struct {
	server *httptest.Server
	//nolint:containedctx // a chromedp session IS a pair of contexts: the allocator and the tab
	allocCtx context.Context
	//nolint:containedctx // the first tab's execution context, exposed for per-test assertions
	ctx    context.Context
	cancel context.CancelFunc
	errLog *browserErrorLog
}

// browserRunTimeout bounds every chromedp operation; individual waits in
// the tests poll with their own shorter deadlines.
const browserRunTimeout = 150 * time.Second

// startBrowserSession wires the rig shared by every browser test: static
// asset handlers, an HTTP server for the dashboard mux (behind the
// strict-CSP middleware when cspNonce is non-empty), headless Chrome, and a
// first tab navigated to /health. The caller then waits for the SSE
// subscriber (waitForSubscriber) or runs its own readiness loop.
func startBrowserSession(t *testing.T, s *probeSetup, cspNonce string) *browserSession {
	t.Helper()

	browserStaticHandlers(t, s)

	return startBrowserSessionOn(t, s.dash, s.mux, cspNonce)
}

// startBrowserSessionOn is startBrowserSession for tests that serve a
// wrapped handler (proxied SSE, a custom mux) instead of the raw dashboard
// mux.
func startBrowserSessionOn(
	t *testing.T,
	dash *dashboard.Dashboard,
	next http.Handler,
	cspNonce string,
) *browserSession {
	t.Helper()

	handler := next
	if cspNonce != "" {
		handler = strictCSPMiddleware(cspNonce, next)
	}

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	wsURL, stopChrome := startHeadlessChrome(t, usableChrome(t))
	t.Cleanup(stopChrome)

	runCtx, runCancel := context.WithTimeout(context.Background(), browserRunTimeout)
	t.Cleanup(runCancel)

	allocCtx, allocCancel := remote.NewAllocator(runCtx, wsURL)
	t.Cleanup(allocCancel)

	ctx, cancel := chromedp.NewContext(allocCtx)
	t.Cleanup(cancel)

	errLog := watchBrowserErrors(ctx)

	if err := chromedp.Do(ctx, chromedp.Navigate(server.URL+"/health")); err != nil {
		t.Fatalf("browser navigate: %v", err)
	}

	return &browserSession{
		server:   server,
		allocCtx: allocCtx,
		ctx:      ctx,
		cancel:   cancel,
		errLog:   errLog,
	}
}

// TestBrowser_CSPCleanRuntime closes the runtime-CSP verification loop the
// CLI tests cannot: it loads the real page in a headless browser under a
// strict CSP and verifies that
//
//  1. the Datastar SDK executes and connects via SSE (a wrong or missing
//     nonce would get the inline script blocked and the connection would
//     never open),
//  2. the DOM stays free of inline style attributes and <style> elements at
//     runtime, including after Datastar applies SSE patches.
//
// The page is fully self-hosted (compiled CSS + embedded Datastar bundle), so
// the test runs hermetically without CDN access.
func TestBrowser_CSPCleanRuntime(t *testing.T) {
	t.Parallel()

	const nonce = "browser-test-nonce"

	s := setupDashboard(t,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, nonce)
	ctx, errLog := session.ctx, session.errLog

	deadline := time.Now().Add(15 * time.Second)
	for s.dash.SubscriberCount() == 0 {
		if time.Now().After(deadline) {
			t.Fatal(
				"Datastar SDK never connected via SSE; CSP blocked the inline script or the connection",
			)
		}

		time.Sleep(50 * time.Millisecond)
	}

	time.Sleep(250 * time.Millisecond) // allow at least one SSE patch to apply

	var styleViolations, styleTags int64

	var bodyText string

	// The dark-mode pre-paint script sets `color-scheme` on <html> via the
	// CSSOM (el.style.*), which CSP does not restrict — only style markup in
	// the served HTML is. So <html> is the one allowed carrier of a style
	// attribute; any other styled element is a real leak that would break a
	// style-src policy without 'unsafe-inline'.
	if err := chromedp.Do(ctx,
		evalInto(
			`[...document.querySelectorAll('[style]')].filter(e => e !== document.documentElement).length`,
			&styleViolations,
		),
		evalInto(`document.querySelectorAll('style').length`, &styleTags),
		evalInto(`document.body.innerText`, &bodyText),
	); err != nil {
		t.Fatalf("browser evaluate: %v", err)
	}

	if styleViolations != 0 {
		var styledHTML string

		if err := chromedp.Do(ctx,
			evalInto(
				`[...document.querySelectorAll('[style]')].map(e => e.outerHTML).join("\n---\n")`,
				&styledHTML,
			)); err != nil {
			styledHTML = "could not fetch styled elements: " + err.Error()
		}

		t.Errorf(
			"runtime DOM contains %d CSP-relevant elements with inline style attributes; want 0:\n%s",
			styleViolations,
			styledHTML,
		)
	}

	if styleTags != 0 {
		t.Errorf("runtime DOM contains %d <style> elements; want 0", styleTags)
	}

	if !strings.Contains(bodyText, "All Systems Operational") {
		t.Errorf("health content missing from live DOM; got: %.200s", bodyText)
	}

	assertNoBrowserErrors(t, errLog)
}

// --- Console / CSP-violation observation ---

// browserErrorLog records console.error calls and uncaught exceptions from
// the page. CSP violations surface as console errors ("Refused to ..."),
// so watching this channel catches both broken scripts and policy breaches.
type browserErrorLog struct {
	mu      sync.Mutex
	entries []string
}

// watchBrowserErrors subscribes to console and exception events and collects
// page errors. It must be called before the first navigation: both
// subscriptions are live as soon as chromedp.Events returns, and the event
// iterators buffer until they are drained here.
func watchBrowserErrors(ctx context.Context) *browserErrorLog {
	log := &browserErrorLog{}

	consoleEvents := chromedp.Events(ctx, runtime.ConsoleAPICalled)
	exceptionEvents := chromedp.Events(ctx, runtime.ExceptionThrown)

	go func() {
		for event, err := range consoleEvents {
			if err != nil {
				return
			}

			if event.Type != "error" {
				continue
			}

			var parts []string

			for _, arg := range event.Args {
				parts = append(parts, arg.Description)
			}

			log.mu.Lock()
			log.entries = append(log.entries, "console.error: "+strings.Join(parts, " "))
			log.mu.Unlock()
		}
	}()

	go func() {
		for event, err := range exceptionEvents {
			if err != nil {
				return
			}

			if event.ExceptionDetails == nil {
				continue
			}

			text := event.ExceptionDetails.Text

			if event.ExceptionDetails.Exception != nil {
				text += ": " + event.ExceptionDetails.Exception.Description
			}

			log.mu.Lock()
			log.entries = append(log.entries, "uncaught exception: "+text)
			log.mu.Unlock()
		}
	}()

	return log
}

// all returns the collected entries so far.
func (l *browserErrorLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return append([]string(nil), l.entries...)
}

// assertNoBrowserErrors fails the test when the page logged errors or threw.
func assertNoBrowserErrors(t *testing.T, log *browserErrorLog) {
	t.Helper()

	if entries := log.all(); len(entries) != 0 {
		t.Errorf(
			"browser logged %d error(s); want 0:\n%s",
			len(entries),
			strings.Join(entries, "\n"),
		)
	}
}

// --- Live SSE patch verification ---

// TestBrowser_LiveSSEPatch proves the dashboard's headline behavior
// end-to-end in a real browser: the page starts green, a service actually
// breaks, and the DOM updates to the degraded banner through the normal
// Datastar SSE patch stream — no reload, under a strict CSP, with a clean
// console throughout.
func TestBrowser_LiveSSEPatch(t *testing.T) {
	t.Parallel()

	const nonce = "browser-live-nonce"

	toggle := &toggleService{}
	toggle.healthy.Store(true)

	injector := do.New()
	provideToggleService(injector, "database", toggle)
	provideHealthy(injector, "redis")
	invoke[*healthyService](t, injector, "redis")

	probe := health.New(injector,
		health.WithVersion("2.1.0"),
		health.WithRefreshInterval(100*time.Millisecond),
	)

	s := startDashboardFixture(t, probe,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
	)
	defer s.cleanup()

	s.mux.HandleFunc("/static/app.css", browserStaticCSS)
	s.mux.HandleFunc("/static/datastar.js", browserStaticJS)

	session := startBrowserSessionOn(t, s.dash, s.mux, nonce)
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)

	waitForBodyText(t, ctx, "All Systems Operational")

	toggle.healthy.Store(false)

	waitForBodyText(t, ctx, "Degraded")

	assertNoBrowserErrors(t, errLog)
}

// waitForSubscriber blocks until an SSE client connects or the test times out.
func waitForSubscriber(t *testing.T, dash *dashboard.Dashboard) {
	t.Helper()

	deadline := time.Now().Add(15 * time.Second)

	for dash.SubscriberCount() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("Datastar SDK never connected via SSE")
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// waitForBodyText polls the live DOM until it contains the given text.
func waitForBodyText(t *testing.T, ctx context.Context, want string) {
	t.Helper()

	const query = `document.body.innerText`

	deadline := time.Now().Add(15 * time.Second)

	for {
		var bodyText string

		if err := chromedp.Do(ctx, evalInto(query, &bodyText)); err != nil {
			t.Fatalf("browser evaluate: %v", err)
		}

		if strings.Contains(bodyText, want) {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("live DOM never showed %q; got: %.300s", want, bodyText)
		}

		time.Sleep(100 * time.Millisecond)
	}
}

// --- Off row contract (go-health v0.5.1 StatusOff) ---

// setupDashboardWithOffCheck builds a probe whose rows exercise the off
// contract end to end: one healthy pass row and one deliberately-off
// analytics row (health.Off, the intentional-absence state).
func setupDashboardWithOffCheck(t *testing.T, opts ...dashboard.Option) *probeSetup {
	t.Helper()

	probe := health.NewChecks(map[string]health.CheckFunc{
		"database": func(_ context.Context) error { return nil },
		"analytics": func(_ context.Context) error {
			return health.Off("not configured: analytics is deliberately off in this demo")
		},
	},
		health.WithRefreshInterval(100*time.Millisecond),
	)

	return startDashboardFixture(t, probe, opts...)
}

// TestBrowser_OffRowContract pins the off contract in a real browser: the
// off row renders a NEUTRAL badge (no warn/fail/success tone), stays
// outside the evidence strip's population, and stays outside the alert
// banner's problem counts — visibility, never a verdict.
func TestBrowser_OffRowContract(t *testing.T) {
	t.Parallel()

	const nonce = "off-row-contract-nonce"

	s := setupDashboardWithOffCheck(t,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, nonce)
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)

	// The evidence strip and alert banner render from the initial HTML and
	// are stable for a static pass+off probe; one patch window suffices.
	time.Sleep(250 * time.Millisecond)

	var raw string

	var badge struct {
		Found     bool   `json:"found"`
		Badge     bool   `json:"badge"`
		Class     string `json:"cls"`
		Text      string `json:"text"`
		RowSample string `json:"row_sample,omitempty"`
	}

	const probeJS = `(() => {
		const row = document.querySelector('tr[data-filter-row*="analytics"]');
		if (!row) { return JSON.stringify({found: false}); }
		const cell = row.querySelectorAll("td")[1];
		if (!cell) { return JSON.stringify({found: true, badge: false, rowSample: row.textContent.slice(0, 200)}); }
		const el = [...cell.querySelectorAll("*")].find(e => e.textContent.trim().toLowerCase() === "off" && e.children.length === 0);
		if (!el) { return JSON.stringify({found: true, badge: false, rowSample: row.textContent.slice(0, 200)}); }
		return JSON.stringify({found: true, badge: true, cls: el.className, text: el.textContent.trim()});
	})()`

	if err := chromedp.Do(ctx, evalInto(probeJS, &raw)); err != nil {
		t.Fatalf("browser evaluate: %v", err)
	}

	if err := json.Unmarshal([]byte(raw), &badge); err != nil {
		t.Fatalf("probe JS returned invalid JSON %q: %v", raw, err)
	}

	if !badge.Found {
		t.Fatal("off row (analytics) never rendered")
	}

	if !badge.Badge {
		t.Fatalf("off row rendered without an Off badge; row text: %s", badge.RowSample)
	}

	for _, banned := range []string{"bg-yellow", "bg-red", "bg-green", "text-yellow", "text-red", "text-green"} {
		if strings.Contains(badge.Class, banned) {
			t.Errorf(
				"off badge carries verdict styling %q (class: %q) — off must render neutral",
				banned,
				badge.Class,
			)
		}
	}

	if !strings.Contains(badge.Class, "bg-gray-100") {
		t.Errorf("off badge lacks the neutral tone (class: %q)", badge.Class)
	}

	// Evidence strip: off is outside the population. One pass row means
	// "0 of 1" — the off row must not count as a green that could be proven.
	waitForBodyText(t, ctx, "Failure evidence: 0 of 1 checks")

	// Alert banner problem counts: "0 of 1 services reporting pass." — the
	// off row is not a service reporting anything.
	waitForBodyText(t, ctx, "0 of 1 services reporting pass")

	var bodyText string

	if err := chromedp.Do(
		ctx,
		evalInto(`document.body.innerText`, &bodyText),
	); err != nil {
		t.Fatalf("browser evaluate: %v", err)
	}

	if strings.Contains(bodyText, "0 of 2 checks") || strings.Contains(bodyText, "2 of 2") ||
		strings.Contains(bodyText, "of 2 services") {
		t.Errorf("off row leaked into a population count; body text: %.400s", bodyText)
	}

	assertNoBrowserErrors(t, errLog)
}

// --- Accessibility ---

// axeCoreCDN is the pinned axe-core build injected into the page for the
// accessibility audit (verified available at this URL).
const axeCoreCDN = "https://cdnjs.cloudflare.com/ajax/libs/axe-core/4.10.2/axe.min.js"

// fetchAxeCore downloads the axe-core runtime so the audit runs fully
// same-origin (strict CSP blocks third-party script). It skips the test
// when the machine is offline; the targeted ARIA checks below still run.
func fetchAxeCore(t *testing.T) []byte {
	t.Helper()

	client := &http.Client{Timeout: 10 * time.Second}

	resp, err := client.Get(axeCoreCDN)
	if err != nil {
		t.Skipf("axe-core unavailable (offline?): %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Skipf("axe-core CDN returned %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Skipf("axe-core download failed: %v", err)
	}

	return body
}

// TestBrowser_Accessibility runs two layers of accessibility checks:
//
//  1. targeted, hermetic assertions (html lang, landmarks, named buttons,
//     labelled live region) that always run when Chrome is available;
//  2. a full axe-core audit served same-origin, skipped when offline.
func TestBrowser_Accessibility(t *testing.T) {
	t.Parallel()

	axeBytes := fetchAxeCore(t)

	const nonce = "browser-a11y-nonce"

	s := setupDashboard(t,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
	)
	defer s.cleanup()

	s.mux.HandleFunc("/static/axe.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		_, _ = w.Write(axeBytes)
	})

	session := startBrowserSession(t, s, "")
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)

	var lang, missingNames, missingRegions string

	if err := chromedp.Do(ctx,
		evalInto(`document.documentElement.lang || ""`, &lang),
		evalInto(
			`[...document.querySelectorAll("button,a")].filter(e => !e.textContent.trim() && !e.getAttribute("aria-label") && !e.getAttribute("title")).length + ""`,
			&missingNames,
		),
		evalInto(
			`document.querySelector("main,[role=main]") ? "main" : (document.querySelector("[aria-label],[role=region]") ? "region" : "none")`,
			&missingRegions,
		),
	); err != nil {
		t.Fatalf("browser evaluate: %v", err)
	}

	if lang == "" {
		t.Error("html element has no lang attribute")
	}

	if missingNames != "0" {
		t.Errorf("%s button(s)/link(s) have no accessible name", missingNames)
	}

	if missingRegions == "none" {
		t.Error("page has no main landmark or labelled region")
	}

	if axeBytes == nil {
		return
	}

	inject := `(function () {
		if (window.axe) { return; }
		var s = document.createElement("script");
		s.src = "/static/axe.js";
		document.head.appendChild(s);
	})()`

	if err := chromedp.Do(ctx, evalDiscard(inject)); err != nil {
		t.Fatalf("axe inject: %v", err)
	}

	waitForJS(
		t, ctx, `window.axe !== undefined`)

	// The skip link is sr-only until keyboard focus and this harness serves
	// no real Tailwind stylesheet, so axe cannot compute meaningful contrast
	// for it; production colors (blue-600 on white) pass WCAG AA.
	// (The StatCard definition-list/dlitem tolerance was retired with
	// templ-components v1.16.0, which fixed upstream #6 by grouping <dt>
	// and <dd> inside the same wrapper div.)
	start := `axe.run(
		{ include: [document], exclude: [["a[href='#main-content']"]] },
		{ resultTypes: ["violations"] }
	).then(function (r) {
		window.__axeViolations = JSON.stringify(r.violations.filter(function (v) {
			return v.impact === "serious" || v.impact === "critical";
		}).map(function (v) { return v.id + ":" + v.impact + ":" + v.nodes.length + ":" + v.nodes.map(function (n) { return n.html; }).join(" | ").slice(0, 200); }));
	}).catch(function (e) {
		window.__axeViolations = "AXE_ERROR: " + e;
	})`

	if audit := runAxeAudit(t, ctx, start); audit != "[]" {
		t.Errorf("axe-core found serious/critical violations: %s", audit)
	}

	// Dark-mode re-audit: theming is CSS-class-only (the HTML is
	// byte-identical between themes), but the toggle flips Tailwind classes
	// and colorScheme at runtime, so structural a11y must still hold with
	// the dark class applied. One Chrome launch covers both themes.
	var darkClass string

	if err := chromedp.Do(ctx,
		chromedp.Click(chromedp.CSS(`[data-theme-toggle]`)),
		evalInto(`document.documentElement.classList.contains("dark") + ""`, &darkClass),
	); err != nil {
		t.Fatalf("dark toggle: %v", err)
	}

	if darkClass != "true" {
		t.Fatalf("theme toggle did not apply the dark class (got %q)", darkClass)
	}

	if audit := runAxeAudit(t, ctx, start); audit != "[]" {
		t.Errorf("axe-core found serious/critical violations in dark mode: %s", audit)
	}

	assertNoBrowserErrors(t, errLog)
}

// runAxeAudit resets the violation slot, runs the axe audit expression,
// and returns the JSON string of serious/critical violations. Safe to
// call repeatedly: every call resets before running, so a second audit
// (e.g. after the dark-mode toggle) can never read the first one's result.
func runAxeAudit(t *testing.T, ctx context.Context, start string) string {
	t.Helper()

	if err := chromedp.Do(
		ctx,
		evalDiscard(`window.__axeViolations = undefined`),
	); err != nil {
		t.Fatalf("axe reset: %v", err)
	}

	if err := chromedp.Do(ctx, evalDiscard(start)); err != nil {
		t.Fatalf("axe start: %v", err)
	}

	var audit string

	waitForJSTo(
		t, ctx,
		`window.__axeViolations !== undefined`,
		`window.__axeViolations`,
		&audit,
	)

	return audit
}

// waitForJS polls a JavaScript predicate until it is truthy, bounded by a 30s
// deadline. This avoids chromedp.Poll's predicate-value unmarshalling
// semantics, which complicate boolean-gated string results.
func waitForJS(t *testing.T, ctx context.Context, predicate string) {
	t.Helper()
	pollJS(t, ctx, predicate, nil)
}

// waitForJSTo is waitForJS plus a decode of the value expression into out.
func waitForJSTo[T any](t *testing.T, ctx context.Context, predicate, valueExpr string, out *T) {
	t.Helper()
	pollJS(t, ctx, predicate, func() {
		if err := chromedp.Do(ctx, evalInto(valueExpr, out)); err != nil {
			t.Fatalf("browser fetch %q: %v", valueExpr, err)
		}
	})
}

// pollJS polls predicate until it is truthy, then runs after (when given).
func pollJS(t *testing.T, ctx context.Context, predicate string, after func()) {
	t.Helper()

	deadline := time.Now().Add(30 * time.Second)

	for {
		var truthy bool

		if err := chromedp.Do(ctx, evalInto("!!("+predicate+")", &truthy)); err != nil {
			t.Fatalf("browser evaluate %q: %v", predicate, err)
		}

		if truthy {
			if after != nil {
				after()
			}

			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("condition never became true within 30s: %s", predicate)
		}

		time.Sleep(100 * time.Millisecond)
	}
}

// browserStaticHandlers wires the minimal static assets the strict-CSP
// harness pages reference (compiled CSS stand-in + embedded SDK).
func browserStaticHandlers(t *testing.T, s *probeSetup) {
	t.Helper()

	s.mux.HandleFunc("/static/app.css", browserStaticCSS)
	s.mux.HandleFunc("/static/datastar.js", browserStaticJS)
}

// browserStaticCSS and browserStaticJS are the shared handlers behind
// browserStaticHandlers, for tests that register them on a bare mux.
func browserStaticCSS(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/css")
	// The harness deliberately ships NO preflight [hidden] rule so the
	// display-class mechanism is exercised on its own (issue #31 — the
	// compensating rule this file once carried masked exactly that bug; the
	// embedded Tailwind v4 stylesheet does carry one, TestBrowser_EmbeddedStylesheetApplies
	// covers that setup). Tailwind display utilities
	// beat the UA stylesheet's [hidden] rule regardless (issue #31 — the
	// compensating rule this file once carried masked exactly that bug).
	// Elements that must hide carry the hidden class; the connection pill
	// keeps the hidden attribute in sync as a semantic marker only.
	// The body backgrounds mirror production Tailwind (white canvas,
	// gray-900 under the dark class): without them every background is
	// transparent and axe-core evaluates contrast against white even in
	// dark color-scheme mode, flagging UA-default link colors that pass
	// against the real dark canvas (found by the degraded-fixture audit,
	// 2026-10-25).
	_, _ = w.Write([]byte("body { margin: 0; background-color: #ffffff; }\n" +
		"html.dark body { background-color: #111827; }"))
}

func browserStaticJS(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/javascript")
	_, _ = w.Write(dstarstatic.Bytes())
}

// TestBrowser_KeyboardNavigation walks the page with real Tab keystrokes
// and asserts the focus ring stays on visible, meaningful targets in a
// classifyFocusStop interprets a focus descriptor: the first result reports
// whether the stop is an interactive element (anything but <body>), the
// second whether it was visible with a non-none focus outline.
func classifyFocusStop(desc string) (bool, bool) {
	if desc == "body" {
		return false, false
	}

	parts := strings.SplitN(desc, "|", 4)
	if len(parts) != 4 {
		return true, false
	}

	w, h := 0, 0
	if _, err := fmt.Sscanf(parts[2], "%dx%d", &w, &h); err != nil || w <= 0 || h <= 0 {
		return true, false
	}

	return true, !strings.HasPrefix(parts[3], "none/")
}

// sane order: it must reach at least two distinct interactive elements,
// never die on <body>, and every stop must be visible with a non-none
// focus outline (Chrome's default ring — the harness loads no Tailwind).
func TestBrowser_KeyboardNavigation(t *testing.T) {
	t.Parallel()

	const nonce = "browser-kbd-nonce"

	s := setupDashboard(t,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, "")
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)

	const describeFocus = `(() => {
		const a = document.activeElement;
		if (!a || a === document.body) { return "body"; }
		const r = a.getBoundingClientRect();
		const cs = getComputedStyle(a);
		return [a.tagName, a.id || a.getAttribute("aria-label") || a.textContent.trim().slice(0, 30),
			Math.round(r.width) + "x" + Math.round(r.height),
			cs.outlineStyle + "/" + cs.outlineWidth].join("|");
	})()`

	var desc string
	stops := make([]string, 0, 15)
	visibleWithOutline := 0

	if err := chromedp.Do(ctx,
		evalInto(`document.activeElement && document.activeElement.blur(); "ok"`, &desc),
	); err != nil {
		t.Fatalf("blur initial focus: %v", err)
	}

	for i := range 15 {
		if err := chromedp.Do(ctx, chromedp.KeyEvent("\t")); err != nil {
			t.Fatalf("tab keypress %d: %v", i, err)
		}
		if err := chromedp.Do(ctx, evalInto(describeFocus, &desc)); err != nil {
			t.Fatalf("describe focus after tab %d: %v", i, err)
		}
		stops = append(stops, desc)
		if _, visible := classifyFocusStop(desc); visible {
			visibleWithOutline++
		}
	}

	distinct := map[string]bool{}
	bodyDeadEnds := 0
	for _, stop := range stops {
		if stop == "body" {
			bodyDeadEnds++

			continue
		}
		distinct[stop] = true
	}

	if len(distinct) < 2 {
		t.Errorf(
			"keyboard walk reached %d distinct interactive targets (%d body dead ends), want >= 2; stops: %v",
			len(distinct),
			bodyDeadEnds,
			stops,
		)
	}

	if visibleWithOutline < 2 {
		t.Errorf("only %d focused targets were visible with a focus outline, want >= 2; stops: %v",
			visibleWithOutline, stops)
	}

	assertNoBrowserErrors(t, errLog)
}

// TestBrowser_MetricsUnderStrictCSP fetches /health/metrics from inside
// the strict-CSP dashboard page: same-origin fetch must be allowed by
// connect-src 'self', the scrape must parse as Prometheus exposition, and
// the CSP sandbox must stay silent (no console errors).
func TestBrowser_MetricsUnderStrictCSP(t *testing.T) {
	t.Parallel()

	const nonce = "browser-metrics-nonce"

	s := setupDashboard(t,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
		dashboard.WithMetrics(true),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, "")
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)

	fetch := `(() => {
		fetch("/health/metrics")
			.then(function (r) { return r.text(); })
			.then(function (text) { window.__scrape = text; })
			.catch(function (e) { window.__scrape = "FETCH_ERROR:" + e; });
		return "started";
	})()`

	var status string
	if err := chromedp.Do(ctx, evalInto(fetch, &status)); err != nil {
		t.Fatalf("metrics fetch evaluate: %v", err)
	}

	var scrape string
	waitForJSTo(
		t,
		ctx,
		`window.__scrape !== undefined`,
		`window.__scrape === undefined ? "pending" : (String(window.__scrape).indexOf("FETCH_ERROR") === 0 ? window.__scrape : "loaded")`,
		&scrape,
	)

	if scrape == "pending" {
		t.Fatal("in-page metrics fetch never completed")
	}

	if scrape != "loaded" {
		t.Fatalf("in-page metrics fetch failed under strict CSP: %s", scrape)
	}

	var body string
	if err := chromedp.Do(ctx, evalInto(`window.__scrape`, &body)); err != nil {
		t.Fatalf("read scrape text: %v", err)
	}

	if !strings.Contains(body, "dashboard_health") {
		t.Errorf(
			"scrape does not look like dashboard exposition (no dashboard_health series): %.200s",
			body,
		)
	}

	assertNoBrowserErrors(t, errLog)
}

// TestBrowser_AggregateCSPClean renders a two-source aggregate page (the
// multi-service dashboard) under the strict CSP harness: namespaced
// source/check rows must appear, the runtime must stay style-free, and the
// SSE connection must come up — proving the aggregate surface is
// browser-valid, not just unit-tested.
func TestBrowser_AggregateCSPClean(t *testing.T) {
	t.Parallel()

	const nonce = "browser-agg-nonce"

	apiInjector := do.New()
	provideHealthy(apiInjector, "postgres")
	invoke[*healthyService](t, apiInjector, "postgres")

	apiProbe := health.New(apiInjector, health.WithRefreshInterval(100*time.Millisecond))
	if err := apiProbe.Start(context.Background()); err != nil {
		t.Fatalf("api probe start: %v", err)
	}
	defer apiProbe.Shutdown()

	agg, err := aggregate.New(
		aggregate.Source{Name: "api", Probe: apiProbe},
	)
	if err != nil {
		t.Fatalf("aggregate.New: %v", err)
	}

	s := setupDashboardWithProber(t, agg,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, "")
	ctx, errLog := session.ctx, session.errLog

	if dash := s.dash; dash.SubscriberCount() == 0 {
		deadline := time.Now().Add(20 * time.Second)

		for dash.SubscriberCount() == 0 && time.Now().Before(deadline) {
			time.Sleep(100 * time.Millisecond)
		}

		if dash.SubscriberCount() == 0 {
			var html string
			_ = chromedp.Do(ctx, evalInto(`document.body.innerHTML.slice(0, 600)`, &html))
			t.Fatalf(
				"aggregate page SSE never connected; console: %v; body: %s",
				errLog.all(),
				html,
			)
		}
	}

	var namespaced string
	if err := chromedp.Do(ctx, evalInto(
		`document.body.innerText.includes("api/postgres") ? "yes" : "no"`,
		&namespaced,
	)); err != nil {
		t.Fatalf("evaluate: %v", err)
	}

	if namespaced != "yes" {
		t.Errorf(
			"aggregate page does not show the namespaced api/postgres check; console: %v",
			errLog.all(),
		)
	}

	// CSP-clean invariants, same as the single-probe page.
	var styles string
	if err := chromedp.Do(ctx, evalInto(
		`document.querySelectorAll("style").length + ":" + [...document.querySelectorAll("[style]:not(html)")].length`,
		&styles,
	)); err != nil {
		t.Fatalf("style probe: %v", err)
	}

	if styles != "0:0" {
		var offender string
		_ = chromedp.Do(ctx, evalInto(
			`[...document.querySelectorAll("[style]")].map(e => e.outerHTML.slice(0, 300)).join(" || ")`,
			&offender,
		))
		t.Errorf(
			"aggregate page has inline styles or style tags: %s; offender: %s",
			styles,
			offender,
		)
	}

	assertNoBrowserErrors(t, errLog)
}

// TestBrowser_AggregateAxeAudit runs the full axe-core audit against the
// source-GROUPED aggregate page — the hub-card surface (source cards,
// severity-toned count chips, filter chips, namespaced rows) that the
// single-probe TestBrowser_Accessibility never renders, and that the
// 2026-10-25 quality batch flagged as never audited. Light theme only:
// theming is CSS-class-only, the toggle mechanism is audited in the
// single-probe test, and the harness serves no real stylesheet so contrast
// is not computable either way.
func TestBrowser_AggregateAxeAudit(t *testing.T) {
	t.Parallel()

	axeBytes := fetchAxeCore(t)

	const nonce = "browser-agg-a11y-nonce"

	apiInjector := do.New()
	provideHealthy(apiInjector, "postgres")
	invoke[*healthyService](t, apiInjector, "postgres")

	apiProbe := health.New(apiInjector, health.WithRefreshInterval(100*time.Millisecond))
	if err := apiProbe.Start(context.Background()); err != nil {
		t.Fatalf("api probe start: %v", err)
	}
	defer apiProbe.Shutdown()

	agg, err := aggregate.New(
		aggregate.Source{Name: "api", Probe: apiProbe},
	)
	if err != nil {
		t.Fatalf("aggregate.New: %v", err)
	}

	s := setupDashboardWithProber(t, agg,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
		dashboard.WithGrouping(dashboard.GroupBySource),
		dashboard.WithTitle("Federation Hub"),
	)
	defer s.cleanup()

	if axeBytes != nil {
		s.mux.HandleFunc("/static/axe.js", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/javascript")
			_, _ = w.Write(axeBytes)
		})
	}

	session := startBrowserSession(t, s, "")
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)

	// Structural spot-checks that always run when Chrome is available:
	// every interactive element on the card surface needs an accessible
	// name (the count and filter chips are the new button population
	// here), and the grouped page must actually render the card it
	// audits — a fixture drift that hides the cards must not produce a
	// vacuously green audit.
	var missingNames, groupVisible string

	if err := chromedp.Do(ctx,
		evalInto(
			`[...document.querySelectorAll("button,a")].filter(e => !e.textContent.trim() && !e.getAttribute("aria-label") && !e.getAttribute("title")).length + ""`,
			&missingNames,
		),
		evalInto(`document.body.innerText.includes("api/postgres") ? "yes" : "no"`, &groupVisible),
	); err != nil {
		t.Fatalf("browser evaluate: %v", err)
	}

	if missingNames != "0" {
		t.Errorf("%s button(s)/link(s) on the grouped page have no accessible name", missingNames)
	}

	if groupVisible != "yes" {
		t.Fatalf("grouped aggregate page does not show the namespaced api/postgres row")
	}

	if axeBytes == nil {
		return
	}

	inject := `(function () {
		if (window.axe) { return; }
		var s = document.createElement("script");
		s.src = "/static/axe.js";
		document.head.appendChild(s);
	})()`

	if err := chromedp.Do(ctx, evalDiscard(inject)); err != nil {
		t.Fatalf("axe inject: %v", err)
	}

	waitForJS(
		t, ctx, `window.axe !== undefined`)

	// Same skip-link exclusion as the single-probe audit: sr-only until
	// keyboard focus, and the harness serves no real Tailwind stylesheet.
	start := `axe.run(
		{ include: [document], exclude: [["a[href='#main-content']"]] },
		{ resultTypes: ["violations"] }
	).then(function (r) {
		window.__axeViolations = JSON.stringify(r.violations.filter(function (v) {
			return v.impact === "serious" || v.impact === "critical";
		}).map(function (v) { return v.id + ":" + v.impact + ":" + v.nodes.length + ":" + v.nodes.map(function (n) { return n.html; }).join(" | ").slice(0, 200); }));
	}).catch(function (e) {
		window.__axeViolations = "AXE_ERROR: " + e;
	})`

	if audit := runAxeAudit(t, ctx, start); audit != "[]" {
		t.Errorf("axe-core found serious/critical violations on the grouped page: %s", audit)
	}

	assertNoBrowserErrors(t, errLog)
}

// TestBrowser_CollapseInteract proves the healthy-group collapse end-to-end
// under a strict CSP: the group starts collapsed (server-derived default),
// clicking the summary expands it, and the next SSE patch re-applies the
// collapsed default — collapse state is re-derived server-side on every
// patch by design, and this test pins that documented behavior.
func TestBrowser_CollapseInteract(t *testing.T) {
	t.Parallel()

	const nonce = "browser-collapse-nonce"

	// PushAlways guarantees patches flow after the manual toggle without
	// needing an actual health change.
	s := setupDashboardWithHealthyServices(t, 9,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
		dashboard.WithPushMode(dashboard.PushAlways),
		dashboard.WithPushInterval(200*time.Millisecond),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, nonce)
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)
	time.Sleep(250 * time.Millisecond) // allow the initial SSE patch to apply

	const detailsState = `(function () {
		var d = document.querySelector("details");
		return d ? (d.open ? "open" : "closed") : "missing";
	})()`

	var state string

	if err := chromedp.Do(ctx, evalInto(detailsState, &state)); err != nil {
		t.Fatalf("browser evaluate: %v", err)
	}

	if state != "closed" {
		t.Fatalf("healthy group should start collapsed, got %q", state)
	}

	// PushAlways patches every 200ms and each patch re-collapses the group
	// (the server-derived default proven at the bottom), so the click and
	// the state read must not sit two CDP round-trips apart: under runner
	// load a patch lands inside that window and the read sees "closed" even
	// though the click worked (run 43061375783). A pre-installed toggle
	// listener records the expansion on `window`, which patch-replaced
	// content cannot touch; waiting on the flag proves the click toggled
	// the group no matter how many patches interleave.
	const armToggleProbe = `window.__collapseSawOpen = false;
	document.addEventListener("toggle", function (e) {
		if (e.target && e.target.tagName === "DETAILS" && e.target.open) {
			window.__collapseSawOpen = true;
		}
	}, true);`

	if err := chromedp.Do(ctx, evalDiscard(armToggleProbe)); err != nil {
		t.Fatalf("arm toggle probe: %v", err)
	}

	if err := chromedp.Do(ctx, chromedp.Click(chromedp.CSS("details summary"))); err != nil {
		t.Fatalf("click summary: %v", err)
	}

	waitForJS(t, ctx, `window.__collapseSawOpen === true`)

	// A patch may already have re-collapsed the group, so the table check
	// force-opens and inspects inside ONE synchronous evaluation — a patch
	// task cannot interleave with synchronous JS.
	const expandedTableVisible = `(function () {
		var d = document.querySelector("details");
		if (!d) return false;
		if (!d.open) d.open = true;
		var tb = d.querySelector("table");
		return !!tb && tb.offsetParent !== null;
	})()`

	waitForJS(t, ctx, expandedTableVisible)

	// The next SSE patch (PushAlways, 200ms) replaces #health-region with a
	// fresh server-side render, which re-collapses the group. This is the
	// documented trade-off of server-derived collapse state.
	waitForJS(t, ctx, detailsState+` === "closed"`)

	assertNoBrowserErrors(t, errLog)
}

// TestBrowser_CollapsePersistInteract proves WithPersistCollapse end-to-end:
// a manual toggle survives SSE patches (localStorage re-apply) and a full
// page reload, unlike the server-derived default proven above.
func TestBrowser_CollapsePersistInteract(t *testing.T) {
	t.Parallel()

	const nonce = "browser-collapse-persist-nonce"

	s := setupDashboardWithHealthyServices(t, 9,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
		dashboard.WithPushMode(dashboard.PushAlways),
		dashboard.WithPushInterval(200*time.Millisecond),
		dashboard.WithPersistCollapse(),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, nonce)
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)
	time.Sleep(250 * time.Millisecond) // allow the initial SSE patch to apply

	const detailsState = `(function () {
		var d = document.querySelector("details");
		return d ? (d.open ? "open" : "closed") : "missing";
	})()`

	var state string

	if err := chromedp.Do(ctx, evalInto(detailsState, &state)); err != nil {
		t.Fatalf("browser evaluate: %v", err)
	}

	if state != "closed" {
		t.Fatalf(
			"healthy group should start collapsed (threshold default 8 < 9 rows), got %q",
			state,
		)
	}

	if err := chromedp.Do(ctx, chromedp.Click(chromedp.CSS("details summary"))); err != nil {
		t.Fatalf("click summary: %v", err)
	}

	var stored string

	if err := chromedp.Do(ctx, evalInto(
		`localStorage.getItem("health-healthy-group-collapsed") || ""`,
		&stored,
	)); err != nil {
		t.Fatalf("browser evaluate localStorage: %v", err)
	}

	if stored == "" {
		t.Error("toggle should persist the collapse state to localStorage")
	}

	// PushAlways patches every 200ms; the persistence script must re-apply
	// the stored "open" state after each patch. Give it a few patch cycles,
	// then assert it is still open.
	time.Sleep(700 * time.Millisecond)

	if err := chromedp.Do(ctx, evalInto(detailsState, &state)); err != nil {
		t.Fatalf("browser evaluate after patches: %v", err)
	}

	if state != "open" {
		var diag string
		_ = chromedp.Do(ctx, evalInto(`(function () {
			var d = document.querySelector('details[data-collapsible]');
			var plain = document.querySelector('details');
			return JSON.stringify({
				init: !!window.__healthCollapseInit,
				stored: (function(){ try { return localStorage.getItem('health-healthy-group-collapsed'); } catch (e) { return 'ERR:'+e.message; } })(),
				hasDataAttr: d !== null,
				plainDetailsOpen: plain ? plain.open : null,
				regionHTML: (document.getElementById('health-region') || {innerHTML:'NO_REGION'}).innerHTML.slice(0, 200)
			});
		})()`, &diag))
		t.Fatalf(
			"with WithPersistCollapse the expanded state must survive SSE patches, got %q; diag=%s",
			state,
			diag,
		)
	}

	// A full reload must also honor the stored state.
	if err := chromedp.Do(ctx, chromedp.Navigate(session.server.URL+"/health")); err != nil {
		t.Fatalf("browser reload: %v", err)
	}

	waitForJS(t, ctx, detailsState+` === "open"`)

	assertNoBrowserErrors(t, errLog)
}

// TestBrowser_FilterInteract proves the client-side filter end-to-end:
// typing narrows the visible rows to matches, clearing restores all of
// them, and the page stays free of browser errors under strict CSP.
func TestBrowser_FilterInteract(t *testing.T) {
	t.Parallel()

	const nonce = "browser-filter-nonce"

	s := setupDashboardWithHealthyServices(t, 12,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
		dashboard.WithEmbeddedDatastarSDK(),
		dashboard.WithHealthyGroupExpanded(),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, nonce)
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)

	visibleRows := `(function () {
		return [...document.querySelectorAll("tr[data-filter-row]")].filter(function (tr) {
			return !tr.classList.contains("hidden");
		}).length + "";
	})()`

	var visible string

	if err := chromedp.Do(ctx, evalInto(visibleRows, &visible)); err != nil {
		t.Fatalf("browser evaluate: %v", err)
	}

	if visible != "12" {
		t.Fatalf("all 12 rows should start visible, got %s", visible)
	}

	if err := chromedp.Do(ctx,
		chromedp.SetValue(chromedp.CSS(`#health-filter`), "svc-03"),
	); err != nil {
		t.Fatalf("type into filter: %v", err)
	}

	waitForJS(t, ctx, visibleRows+` === "1"`)

	// Plan C5 leftover: re-run the accessibility audit on the FILTERED
	// state, not just the full page — hiding rows via data-class must not
	// introduce violations (e.g. a dangling no-match region or removed
	// table semantics).
	axeBytes := fetchAxeCore(t)

	s.mux.HandleFunc("/static/axe.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		_, _ = w.Write(axeBytes)
	})

	if err := chromedp.Do(ctx, evalDiscard(`(function () {
		if (window.axe) { return; }
		var el = document.createElement("script");
		el.src = "/static/axe.js";
		document.head.appendChild(el);
	})()`)); err != nil {
		t.Fatalf("axe inject: %v", err)
	}

	waitForJS(t, ctx, `window.axe !== undefined`)

	var filteredAudit string

	if err := chromedp.Do(ctx, evalDiscard(`axe.run(
		{ include: [document] },
		{ resultTypes: ["violations"] }
	).then(function (r) {
		window.__filteredAxe = JSON.stringify(r.violations.filter(function (v) {
			return v.impact === "serious" || v.impact === "critical";
		}).map(function (v) { return v.id + ":" + v.nodes.length; }));
	}).catch(function (e) {
		window.__filteredAxe = "AXE_ERROR: " + e;
	})`)); err != nil {
		t.Fatalf("axe run: %v", err)
	}

	waitForJSTo(
		t,
		ctx,
		`window.__filteredAxe !== undefined`,
		`window.__filteredAxe`,
		&filteredAudit,
	)

	if filteredAudit != "[]" {
		t.Errorf("axe on the filtered DOM found serious/critical violations: %s", filteredAudit)
	}

	// chromedp.SetValue cannot set an empty string, so clear via JS and
	// dispatch the input event data-bind listens on.
	if err := chromedp.Do(ctx, evalDiscard(`(function () {
		var el = document.getElementById("health-filter");
		el.value = "";
		el.dispatchEvent(new Event("input", { bubbles: true }));
	})()`)); err != nil {
		t.Fatalf("clear filter: %v", err)
	}

	waitForJS(t, ctx, visibleRows+` === "12"`)

	assertNoBrowserErrors(t, errLog)
}

// TestBrowser_StatusFilterChips proves the status filter chips end to end on
// the real SDK: the failure fixture renders one pass row and two warn rows;
// Problems keeps the two warn rows, Pass keeps the one pass row, All restores
// all three; aria-pressed follows the active chip; and the no-match
// EmptyState stays hidden at load, appears for a query that matches nothing,
// and hides again once cleared (the hidden-expression polarity fix).
func TestBrowser_StatusFilterChips(t *testing.T) {
	t.Parallel()

	const nonce = "browser-status-chips-nonce"

	s := setupDashboardWithFailures(t,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
		dashboard.WithEmbeddedDatastarSDK(),
		dashboard.WithHealthyGroupExpanded(),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, nonce)
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)
	time.Sleep(250 * time.Millisecond) // let the initial patch settle

	visibleRows := `(function () {
		return [...document.querySelectorAll("tr[data-filter-row]")].filter(function (tr) {
			return !tr.classList.contains("hidden");
		}).length + "";
	})()`

	hintHidden := `(function () {
		var el = document.querySelector("[data-filter-empty]");
		return el ? el.classList.contains("hidden") + "" : "missing";
	})()`

	var visible, hint string

	if err := chromedp.Do(ctx, evalInto(visibleRows, &visible)); err != nil {
		t.Fatalf("evaluate visible rows: %v", err)
	}

	if visible != "3" {
		t.Fatalf("all 3 rows must start visible (1 pass, 2 warn), got %s", visible)
	}

	if err := chromedp.Do(ctx, evalInto(hintHidden, &hint)); err != nil {
		t.Fatalf("evaluate hint: %v", err)
	}

	if hint != "true" {
		t.Fatalf("no-match hint must start hidden, got hidden=%s", hint)
	}

	if err := chromedp.Do(ctx,
		chromedp.Click(chromedp.CSS("#status-filter-problems")),
	); err != nil {
		t.Fatalf("click problems chip: %v", err)
	}

	waitForJS(t, ctx, visibleRows+` === "2"`)

	var problemsPressed, allPressed string

	if err := chromedp.Do(ctx,
		evalInto(
			`document.getElementById("status-filter-problems").getAttribute("aria-pressed")`,
			&problemsPressed,
		),
		evalInto(
			`document.getElementById("status-filter-all").getAttribute("aria-pressed")`,
			&allPressed,
		),
	); err != nil {
		t.Fatalf("evaluate aria-pressed: %v", err)
	}

	if problemsPressed != "true" || allPressed != "false" {
		t.Errorf(
			"aria-pressed after Problems click: problems=%s all=%s, want true/false",
			problemsPressed, allPressed,
		)
	}

	if err := chromedp.Do(ctx,
		chromedp.Click(chromedp.CSS("#status-filter-pass")),
	); err != nil {
		t.Fatalf("click pass chip: %v", err)
	}

	waitForJS(t, ctx, visibleRows+` === "1"`)

	if err := chromedp.Do(ctx,
		chromedp.Click(chromedp.CSS("#status-filter-all")),
	); err != nil {
		t.Fatalf("click all chip: %v", err)
	}

	waitForJS(t, ctx, visibleRows+` === "3"`)

	if err := chromedp.Do(ctx,
		chromedp.SetValue(chromedp.CSS(`#health-filter`), "zzz-no-such-service"),
	); err != nil {
		t.Fatalf("type non-matching query: %v", err)
	}

	waitForJS(t, ctx, hintHidden+` === "false"`)

	if err := chromedp.Do(ctx, evalDiscard(`(function () {
		var el = document.getElementById("health-filter");
		el.value = "";
		el.dispatchEvent(new Event("input", { bubbles: true }));
	})()`)); err != nil {
		t.Fatalf("clear filter: %v", err)
	}

	waitForJS(t, ctx, hintHidden+` === "true"`)

	assertNoBrowserErrors(t, errLog)
}

// TestBrowser_EvidenceDisclosureFocus proves the touch/keyboard evidence
// disclosure: the pass badge's disclosure span is focusable, carries the
// tooltip in a role="tooltip" element toggled by the named
// group-focus-within/badge variant, and the sr-only copy holds the same
// text for screen readers. The class contract is asserted (the browser
// harness serves no Tailwind stylesheet, so the visual flip itself is
// Tailwind's documented group-focus-within behavior, pinned by the
// screenshot captures that render real CSS). The hover/focus isolation
// against the healthy section's unnamed group ancestor has its own runtime
// test below (TestBrowser_TooltipDisclosureIsolation).
func TestBrowser_EvidenceDisclosureFocus(t *testing.T) {
	t.Parallel()

	const nonce = "browser-evidence-focus-nonce"

	s := setupDashboardWithFailures(t,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
		dashboard.WithEmbeddedDatastarSDK(),
		dashboard.WithHealthyGroupExpanded(),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, nonce)
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)
	time.Sleep(250 * time.Millisecond)

	var focusState string

	if err := chromedp.Do(ctx, evalInto(`(function () {
		var badge = document.querySelector('tr td span[tabindex="0"]');
		if (!badge) { return "no-disclosure"; }
		badge.focus();
		var tip = badge.querySelector('[role="tooltip"]');
		var sr = badge.querySelector(".sr-only");
		if (!tip || !sr) { return "no-tooltip-or-sr"; }
		return JSON.stringify({
			focused: document.activeElement === badge,
			tipCarriesFlip: tip.className.indexOf("group-focus-within/badge:block") !== -1,
			tipStartsHidden: tip.className.indexOf("hidden") !== -1,
			srMatchesTip: sr.textContent === tip.textContent,
			srIsUnproven: sr.textContent.indexOf("unproven") !== -1
		});
	})()`, &focusState)); err != nil {
		t.Fatalf("evaluate disclosure focus: %v", err)
	}

	if focusState != `{"focused":true,"tipCarriesFlip":true,"tipStartsHidden":true,"srMatchesTip":true,"srIsUnproven":true}` {
		t.Errorf("disclosure focus state = %s, want all contracts true", focusState)
	}

	assertNoBrowserErrors(t, errLog)
}

// disclosureIsolationCSS mirrors the compiled Tailwind output the production
// page runs under, minus the @media (hover: hover) wrapper (headless Chrome
// reports no hover-capable pointer, so the media-gated hover rule would
// never fire in this harness; the matching semantics under test are
// media-independent). Both variant forms are served on purpose: the UNNAMED
// rules are what CollapsibleSection's <details class="group ..."> wrapper
// makes every group-hover/group-focus-within utility inside the healthy
// section respond to (the shared ancestor that once opened ALL tooltips at
// once), and the NAMED rules are what the disclosure's group/badge classes
// compile to. The test fails against unnamed-class markup precisely because
// the unnamed rules reproduce that production hazard.
const disclosureIsolationCSS = `.hidden { display: none; }
.group:hover .group-hover\:block { display: block; }
.group:focus-within .group-focus-within\:block { display: block; }
.group\/badge:hover .group-hover\/badge\:block { display: block; }
.group\/badge:focus-within .group-focus-within\/badge\:block { display: block; }
`

// TestBrowser_TooltipDisclosureIsolation pins the runtime fix for the
// all-tooltips-open bug: the healthy group renders inside CollapsibleSection,
// whose <details> carries an unnamed "group" class wrapping every healthy
// row. Tailwind group variants match ANY .group ancestor, so before the
// named group/badge scoping, hovering (or focusing) one badge inside the
// section opened every tooltip in it. This test serves the isolation CSS
// above, hovers badge 1 and focuses badge 2 inside the section, and asserts
// exactly one tooltip is visible each time — the hovered/focused badge's own.
func TestBrowser_TooltipDisclosureIsolation(t *testing.T) {
	t.Parallel()

	const nonce = "browser-tooltip-isolation-nonce"

	s := setupDashboard(t,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithEmbeddedDatastarSDK(),
		dashboard.WithHealthyGroupExpanded(),
	)
	defer s.cleanup()

	mux := http.NewServeMux()
	mux.HandleFunc("/static/app.css", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css")
		_, _ = w.Write([]byte(disclosureIsolationCSS))
	})
	mux.Handle("/", s.mux)

	session := startBrowserSessionOn(t, s.dash, mux, nonce)
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)
	time.Sleep(250 * time.Millisecond)

	// Step 1: hover badge 1 inside the healthy section and assert the flip
	// is isolated to its own tooltip.
	var hoverResult string
	if err := chromedp.Do(ctx, evalInto(`(function () {
		const badges = [...document.querySelectorAll('details span[tabindex="0"]')];
		if (badges.length < 2) { return "need-two-badges"; }
		const target = badges[0];
		const inSection = !!target.closest("details");
		const srText = target.querySelector(".sr-only").textContent;
		target.scrollIntoView({block: "center"});
		const r = target.getBoundingClientRect();
		return JSON.stringify({
			in_section: inSection,
			x: r.x + r.width / 2,
			y: r.y + r.height / 2,
			sr_text: srText
		});
	})()`, &hoverResult)); err != nil {
		t.Fatalf("locate hover badge: %v", err)
	}

	var hover struct {
		InSection bool    `json:"in_section"`
		X         float64 `json:"x"`
		Y         float64 `json:"y"`
		SrText    string  `json:"sr_text"`
	}
	if err := json.Unmarshal([]byte(hoverResult), &hover); err != nil {
		t.Fatalf("parse hover target %q: %v", hoverResult, err)
	}
	if !hover.InSection {
		t.Fatal(
			"fixture drift: hovered badge is not inside the healthy details section; the isolation assertion would be vacuous",
		)
	}

	if err := chromedp.Do(
		ctx,
		chromedp.MouseEvent(chromedp.MouseMoved, hover.X, hover.Y),
	); err != nil {
		t.Fatalf("hover badge: %v", err)
	}
	time.Sleep(150 * time.Millisecond)

	assertOnlyTooltip := func(label, wantText string) {
		t.Helper()

		var report string
		if err := chromedp.Do(ctx, evalInto(`(() => {
			const visible = [...document.querySelectorAll('[role="tooltip"]')]
				.filter((tip) => getComputedStyle(tip).display !== "none")
				.map((tip) => tip.textContent.trim());
			return JSON.stringify(visible);
		})()`, &report)); err != nil {
			t.Fatalf("probe visible tooltips: %v", err)
		}

		var visible []string
		if err := json.Unmarshal([]byte(report), &visible); err != nil {
			t.Fatalf("parse visible tooltips %q: %v", report, err)
		}
		if len(visible) != 1 {
			t.Errorf(
				"%s: %d tooltips visible (%v), want exactly 1 — tooltips are not isolated",
				label,
				len(visible),
				visible,
			)

			return
		}
		if visible[0] != wantText {
			t.Errorf(
				"%s: visible tooltip text = %q, want the target badge's own %q",
				label,
				visible[0],
				wantText,
			)
		}
	}

	assertOnlyTooltip("HOVER", hover.SrText)

	// Step 2: focus badge 2 inside the section and assert the same isolation
	// on the keyboard path.
	var focusText string
	if err := chromedp.Do(ctx, evalInto(`(() => {
		const badges = [...document.querySelectorAll('details span[tabindex="0"]')];
		const target = badges[1];
		target.focus();
		return target.querySelector(".sr-only").textContent;
	})()`, &focusText)); err != nil {
		t.Fatalf("focus badge: %v", err)
	}
	time.Sleep(150 * time.Millisecond)

	assertOnlyTooltip("FOCUS", focusText)

	assertNoBrowserErrors(t, errLog)
}

// TestBrowser_ConnectionPill proves the pill reflects the SSE stream
// lifecycle: Live while the stream is up, a degraded state when the stream
// cannot be reached, and Live again after the stream recovers.
func TestBrowser_ConnectionPill(t *testing.T) {
	t.Parallel()

	const nonce = "browser-pill-nonce"

	var blockSSE atomic.Bool

	s := setupDashboard(t,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
	)
	defer s.cleanup()

	browserStaticHandlers(t, s)

	ssePath := s.dash.Routes().SSE

	proxied := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if blockSSE.Load() && r.URL.Path == ssePath {
			w.WriteHeader(http.StatusNotFound)

			return
		}
		s.mux.ServeHTTP(w, r)
	})

	session := startBrowserSessionOn(t, s.dash, proxied, nonce)
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)

	// Record every SDK lifecycle event so a failure can show what actually
	// fired instead of guessing from minified bundle logic.
	if err := chromedp.Do(ctx, evalDiscard(`(function () {
		window.__fetchEvents = [];
		document.addEventListener("datastar-fetch", function (e) {
			var d = e.detail || {};
			window.__fetchEvents.push(d.type + (d.argsRaw && d.argsRaw.status ? ":" + d.argsRaw.status : ""));
		});
	})()`)); err != nil {
		t.Fatalf("inject event recorder: %v", err)
	}

	pillState := browserPillStateJS()

	var state string

	if err := chromedp.Do(ctx, evalInto(pillState, &state)); err != nil {
		t.Fatalf("browser evaluate: %v", err)
	}

	if state != "live" {
		t.Fatalf("pill should start live, got %q", state)
	}

	// Break the stream: block new connections and close the broadcaster so
	// the live stream ends and the SDK starts retrying into the 404.
	blockSSE.Store(true)
	s.dash.Shutdown()

	if state = pollPillState(
		t,
		ctx,
		pillState,
		[]string{"reconnecting", "offline"},
		20*time.Second,
	); state == "live" {
		t.Fatalf("pill never left live; events: %s", dumpFetchEvents(ctx))
	}

	// Recover: unblock and restart the pusher. The SDK's RetryAlways mode
	// keeps re-running the connect through the outage (retrying into the
	// 404, then succeeding), so the pill must return to live on its own —
	// without any page reload.
	blockSSE.Store(false)

	if err := s.dash.Start(t.Context()); err != nil {
		t.Fatalf("dash restart: %v", err)
	}

	if state = pollPillState(t, ctx, pillState, []string{"live"}, 45*time.Second); state != "live" {
		t.Fatalf("pill never returned to live; state %q; events: %s", state, dumpFetchEvents(ctx))
	}

	assertNoBrowserErrors(t, errLog)
}

// browserPillStateJS is the ONE computed-style visibility probe for the
// connection pill, shared by every test that asserts pill state. It returns
// "live"/"reconnecting"/"offline", "none", or "multiple:<names>" when more
// than one state span is computed-visible — the #31 bug class (a display
// utility beats the UA stylesheet's [hidden] rule, so the attribute alone
// lies; visibility must come from getComputedStyle().display).
func browserPillStateJS() string {
	return `(function () {
		var states = ["live", "reconnecting", "offline"];
		var visible = [];
		for (var i = 0; i < states.length; i++) {
			var el = document.getElementById("conn-state-" + states[i]);
			if (el && !el.hidden && getComputedStyle(el).display !== "none") { visible.push(states[i]); }
		}
		if (visible.length === 0) { return "none"; }
		if (visible.length > 1) { return "multiple:" + visible.join(","); }
		return visible[0];
	})()`
}

// pollPillState polls the connection pill until it reaches one of the wanted
// states or the deadline expires, returning the last observed state.
func pollPillState(
	t *testing.T,
	ctx context.Context,
	pillState string,
	want []string,
	timeout time.Duration,
) string {
	t.Helper()

	deadline := time.Now().Add(timeout)

	var state string

	for {
		if err := chromedp.Do(ctx, evalInto(pillState, &state)); err != nil {
			t.Fatalf("browser evaluate pill: %v", err)
		}

		if slices.Contains(want, state) {
			return state
		}

		if time.Now().After(deadline) {
			return state
		}

		time.Sleep(100 * time.Millisecond)
	}
}

// dumpFetchEvents returns the recorded datastar-fetch event types for
// diagnostics when a pill assertion fails.
func dumpFetchEvents(ctx context.Context) string {
	var events string
	_ = chromedp.Do(ctx, evalInto(`JSON.stringify(window.__fetchEvents || [])`, &events))

	return events
}

// TestBrowser_RetryAlwaysRidesOutMaxConnections proves the client-side
// interplay of RetryAlways with WithMaxSSEConnections: with the limit held
// by one tab, a second tab's SSE requests are rejected with 503 and the SDK
// keeps retrying without user action; once the holding tab disconnects, the
// waiting tab connects and renders live state. The same non-200 retry path
// in the SDK bundle serves 429 rate-limit responses (verified in the pinned
// v0.5.0 bundle: any non-200 under retry=always schedules a retry), so this
// also documents the RetryAlways × rate-limit interplay.
func TestBrowser_RetryAlwaysRidesOutMaxConnections(t *testing.T) {
	t.Parallel()

	const nonce = "browser-retry-503-nonce"

	s := setupDashboardWithHealthyServices(t, 4,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
		dashboard.WithPushMode(dashboard.PushAlways),
		dashboard.WithPushInterval(200*time.Millisecond),
		dashboard.WithMaxSSEConnections(1),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, nonce)
	errLog := session.errLog

	waitForSubscriber(t, s.dash)

	if s.dash.SubscriberCount() != 1 {
		t.Fatalf("connection limit 1: want exactly 1 subscriber, got %d", s.dash.SubscriberCount())
	}

	tabB, cancelB := chromedp.NewContext(session.allocCtx)
	defer cancelB()

	errLogB := watchBrowserErrors(tabB)

	if err := chromedp.Do(tabB, chromedp.Navigate(session.server.URL+"/health")); err != nil {
		t.Fatalf("tab B navigate: %v", err)
	}

	// Tab B's SSE requests get 503 for as long as tab A holds the only
	// slot. The SDK must keep retrying (RetryAlways) without connecting.
	time.Sleep(1500 * time.Millisecond)

	if got := s.dash.SubscriberCount(); got != 1 {
		t.Fatalf("tab B must not exceed the connection limit, subscribers = %d", got)
	}

	// Releasing tab A closes its SSE stream; tab B's pending retry should
	// take the freed slot and render live state.
	session.cancel()

	deadline := time.Now().Add(20 * time.Second)

	for s.dash.SubscriberCount() == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("tab B never connected after the slot freed (retry loop gave up?)")
		}

		time.Sleep(100 * time.Millisecond)
	}

	waitForBodyText(t, tabB, "Healthy")

	assertNoBrowserErrors(t, errLog)
	assertNoBrowserErrors(t, errLogB)
}

// TestBrowser_MobileViewport proves the dashboard is usable at a phone
// width: no page-level horizontal overflow (the table's scroll wrapper
// contains its own overflow), and the content is reachable.
func TestBrowser_MobileViewport(t *testing.T) {
	t.Parallel()

	const nonce = "browser-mobile-nonce"

	s := setupDashboardWithHealthyServices(t, 9,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
		dashboard.WithEmbeddedDatastarSDK(),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, nonce)
	ctx, errLog := session.ctx, session.errLog

	// The session's first navigation ran at the default viewport; reload
	// under mobile emulation before asserting layout.
	if err := chromedp.Do(ctx,
		chromedp.EmulateViewport(375, 667),
		chromedp.Navigate(session.server.URL+"/health"),
	); err != nil {
		t.Fatalf("browser navigate: %v", err)
	}

	waitForSubscriber(t, s.dash)

	var pageOverflow, wrapperContained bool

	if err := chromedp.Do(ctx,
		evalInto(
			`document.documentElement.scrollWidth <= window.innerWidth + 1`,
			&pageOverflow,
		),
		evalInto(
			`(function () {
				var w = document.querySelector(".overflow-x-auto");
				return !!w && w.scrollWidth >= w.clientWidth - 2 && w.scrollWidth <= w.clientWidth + 400;
			})()`,
			&wrapperContained,
		),
	); err != nil {
		t.Fatalf("browser evaluate: %v", err)
	}

	if !pageOverflow {
		t.Error(
			"page must not overflow horizontally at 375px; table overflow must be contained in its scroll wrapper",
		)
	}

	var bodyText string

	if err := chromedp.Do(
		ctx,
		evalInto(`document.body.innerText`, &bodyText),
	); err != nil {
		t.Fatalf("browser evaluate body: %v", err)
	}

	if !strings.Contains(bodyText, "All Systems Operational") {
		t.Errorf("health content missing from mobile DOM; got: %.200s", bodyText)
	}

	assertNoBrowserErrors(t, errLog)
}

// TestBrowser_KeyboardNewControls proves the new interactive controls are
// keyboard-operable end-to-end: the filter input is reachable and typeable,
// and the collapsed healthy group toggles with Enter alone (native
// <details>/<summary> semantics) under a strict CSP.
func TestBrowser_KeyboardNewControls(t *testing.T) {
	t.Parallel()

	const nonce = "browser-keyboard-nonce"

	s := setupDashboardWithHealthyServices(t, 9,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
		dashboard.WithEmbeddedDatastarSDK(),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, nonce)
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)
	time.Sleep(250 * time.Millisecond) // let the initial patch settle before focusing

	detailsState := `(function () {
		var d = document.querySelector("details");
		return d ? (d.open ? "open" : "closed") : "missing";
	})()`

	// Focus the summary directly (keyboard path) and toggle with Enter
	// ("\r" is the rune chromedp's keyboard encoder maps to the Enter key).
	if err := chromedp.Do(ctx,
		chromedp.Focus(chromedp.CSS(`details summary`)),
		chromedp.KeyEvent("\r"),
	); err != nil {
		t.Fatalf("keyboard toggle: %v", err)
	}

	waitForJS(t, ctx, detailsState+` === "open"`)

	// Focus the filter input and type through the keyboard; the signal
	// updates through the real input events.
	if err := chromedp.Do(ctx,
		chromedp.Focus(chromedp.CSS(`#health-filter`)),
		chromedp.KeyEvent("svc-01"),
	); err != nil {
		t.Fatalf("keyboard filter focus: %v", err)
	}

	visibleRows := `(function () {
		return [...document.querySelectorAll("tr[data-filter-row]")].filter(function (tr) {
			return !tr.classList.contains("hidden");
		}).length + "";
	})()`

	waitForJS(t, ctx, visibleRows+` === "1"`)

	assertNoBrowserErrors(t, errLog)
}

// TestBrowser_KeyboardLinks proves the navigation affordances are keyboard
// operable and labelled: the jump-to-problems anchor activates with Enter
// and lands on the problems group, and the header links (export, trend,
// metrics) are focusable anchors with non-empty accessible names.
func TestBrowser_KeyboardLinks(t *testing.T) {
	t.Parallel()

	const nonce = "browser-keyboard-links-nonce"

	s := setupDashboardWithFailures(t,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
		dashboard.WithEmbeddedDatastarSDK(),
		dashboard.WithTrend(8),
		dashboard.WithMetrics(true),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, nonce)
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)
	time.Sleep(250 * time.Millisecond) // let the initial patch settle

	// Every configured header link must be a real anchor with an accessible
	// name (its trimmed text) — reachable by keyboard via ordinary Tab order.
	var unnamed string

	if err := chromedp.Do(ctx, evalInto(`(function () {
		var links = document.querySelectorAll('a[href*="export"], a[href*="trend"], a[href*="metrics"]');
		var missing = [];
		links.forEach(function (a) {
			if (!a.getAttribute("href") || !(a.textContent || "").trim()) {
				missing.push(a.getAttribute("href") || "(no href)");
			}
		});
		return missing.join(",");
	})()`, &unnamed)); err != nil {
		t.Fatalf("browser evaluate header links: %v", err)
	}

	if unnamed != "" {
		t.Errorf("header links without an accessible name: %s", unnamed)
	}

	var linkCount string

	if err := chromedp.Do(ctx, evalInto(
		`document.querySelectorAll('a[href*="export"], a[href*="trend"], a[href*="metrics"]').length + ""`,
		&linkCount,
	)); err != nil {
		t.Fatalf("browser evaluate link count: %v", err)
	}

	if linkCount != "4" {
		t.Errorf("want 4 header links (export CSV, export JSON, trend, metrics), got %s", linkCount)
	}

	// The jump-to-problems anchor must exist on a failing page and activate
	// via keyboard: focus + Enter navigates to the problems group.
	var jumpHref string

	if err := chromedp.Do(ctx, evalInto(
		`(function () {
			var links = [...document.querySelectorAll("a")];
			var jump = links.find(function (a) { return a.getAttribute("href") === "#group-problems"; });
			return jump ? jump.getAttribute("href") : "";
		})()`,
		&jumpHref,
	)); err != nil {
		t.Fatalf("browser evaluate jump link: %v", err)
	}

	if jumpHref != "#group-problems" {
		t.Fatal("jump-to-problems anchor missing on a page with failing groups")
	}

	if err := chromedp.Do(ctx,
		chromedp.Focus(chromedp.CSS(`a[href="#group-problems"]`)),
		chromedp.KeyEvent("\r"),
	); err != nil {
		t.Fatalf("keyboard jump activation: %v", err)
	}

	waitForJS(t, ctx, `window.location.hash === "#group-problems"`)

	assertNoBrowserErrors(t, errLog)
}

// TestBrowser_AggregateNewUI exercises the 0.7.x UI surface on an aggregate
// page: namespaced source/check keys survive short-name rendering, the
// client-side filter narrows by source prefix, and the healthy-group summary
// states the merged count — all under the strict CSP harness.
func TestBrowser_AggregateNewUI(t *testing.T) {
	t.Parallel()

	const nonce = "browser-agg-newui-nonce"

	apiInjector := do.New()
	provideHealthy(apiInjector, "postgres")
	invoke[*healthyService](t, apiInjector, "postgres")

	apiProbe := health.New(apiInjector, health.WithRefreshInterval(100*time.Millisecond))
	if err := apiProbe.Start(context.Background()); err != nil {
		t.Fatalf("api probe start: %v", err)
	}
	defer apiProbe.Shutdown()

	workerInjector := do.New()
	provideHealthy(workerInjector, "redis")
	provideHealthy(workerInjector, "queue")
	invoke[*healthyService](t, workerInjector, "redis")
	invoke[*healthyService](t, workerInjector, "queue")

	workerProbe := health.New(workerInjector, health.WithRefreshInterval(100*time.Millisecond))
	if err := workerProbe.Start(context.Background()); err != nil {
		t.Fatalf("worker probe start: %v", err)
	}
	defer workerProbe.Shutdown()

	agg, err := aggregate.New(
		aggregate.Source{Name: "api", Probe: apiProbe},
		aggregate.Source{Name: "worker", Probe: workerProbe},
	)
	if err != nil {
		t.Fatalf("aggregate.New: %v", err)
	}

	s := setupDashboardWithProber(t, agg,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
		dashboard.WithEmbeddedDatastarSDK(),
		dashboard.WithHealthyGroupExpanded(),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, nonce)
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)
	time.Sleep(250 * time.Millisecond) // let the initial patch settle

	// Namespaced keys must survive short-name rendering verbatim — the
	// aggregate source prefix is the load-bearing part of the name.
	waitForBodyText(t, ctx, "api/postgres")
	waitForBodyText(t, ctx, "worker/redis")
	waitForBodyText(t, ctx, "worker/queue")

	// The healthy-group summary states the merged count across sources.
	waitForBodyText(t, ctx, "3")

	visibleRows := `(function () {
		return [...document.querySelectorAll("tr[data-filter-row]")].filter(function (tr) {
			return !tr.classList.contains("hidden");
		}).length + "";
	})()`

	var visible string

	if err := chromedp.Do(ctx, evalInto(visibleRows, &visible)); err != nil {
		t.Fatalf("browser evaluate rows: %v", err)
	}

	if visible != "3" {
		t.Fatalf("aggregate page should render 3 rows, got %s", visible)
	}

	// Filtering by source prefix narrows to that source's checks only.
	if err := chromedp.Do(ctx,
		chromedp.SetValue(chromedp.CSS(`#health-filter`), "worker"),
	); err != nil {
		t.Fatalf("filter by source: %v", err)
	}

	waitForJS(t, ctx, visibleRows+` === "2"`)

	if err := chromedp.Do(ctx,
		chromedp.SetValue(chromedp.CSS(`#health-filter`), "api/post"),
	); err != nil {
		t.Fatalf("filter by full namespaced key: %v", err)
	}

	waitForJS(t, ctx, visibleRows+` === "1"`)

	assertNoBrowserErrors(t, errLog)
}

// TestBrowser_RetryReconnectAfterLifetimeClose proves the retry field and
// the max connection lifetime compose end-to-end in a real browser: the
// server closes the stream at the lifetime cap, the Datastar SDK
// reconnects after the retry interval, and live patches resume. Without
// the retry field, a closed stream would leave the page stale until
// reload — the failure mode the retry feature exists to prevent.
func TestBrowser_RetryReconnectAfterLifetimeClose(t *testing.T) {
	t.Parallel()

	s := setupDashboard(t,
		dashboard.WithNonce("retry-lifetime-nonce"),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
		dashboard.WithPushInterval(50*time.Millisecond),
		dashboard.WithPushMode(dashboard.PushAlways),
		dashboard.WithRetryInterval(200*time.Millisecond),
		dashboard.WithMaxConnectionLifetime(500*time.Millisecond),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, "")
	errLog := session.errLog

	waitForSubscriber(t, s.dash)

	// The lifetime cap closes the stream ~500ms in; the SDK must
	// reconnect after its 200ms retry and resume streaming. Subscriber
	// count going 1 → 0 → 1 is the server-side fingerprint of that
	// reconnection.
	var sawZero, reconnected bool

	deadline := time.Now().Add(10 * time.Second)

	for time.Now().Before(deadline) {
		switch count := s.dash.SubscriberCount(); {
		case count == 0:
			sawZero = true
		case count >= 1 && sawZero:
			reconnected = true
		}

		if reconnected {
			break
		}

		time.Sleep(20 * time.Millisecond)
	}

	if !sawZero {
		t.Error("stream was never closed by the max connection lifetime")
	}

	if !reconnected {
		t.Error("SDK did not reconnect after the lifetime close (retry field interplay broken)")
	}

	// Patches must RESUME after the reconnection: with PushAlways a fresh
	// patch lands within a couple of intervals. Wait for a subsequent
	// patch by watching the subscriber stay connected while events flow —
	// SubscriberCount remaining >= 1 for the post-reconnect window proves
	// the new stream is live, and the browser error log catches protocol
	// fallout.
	time.Sleep(300 * time.Millisecond)

	if s.dash.SubscriberCount() < 1 {
		t.Error("reconnected stream did not stay open (patches not resuming)")
	}

	assertNoBrowserErrors(t, errLog)
}

// startRemoteHealthServer builds and starts one remote go-health instance
// for federation tests: a real probe with one healthy check per name, its
// readiness document served at /health — the endpoint shape federation
// fetches. Returns the remote's health URL.
func startRemoteHealthServer(t *testing.T, names ...string) string {
	t.Helper()

	injector := do.New()

	for _, name := range names {
		provideHealthy(injector, name)
		invoke[*healthyService](t, injector, name)
	}

	probe := health.New(injector, health.WithRefreshInterval(100*time.Millisecond))
	if err := probe.Start(context.Background()); err != nil {
		t.Fatalf("remote probe start: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", probe.ReadinessHandler())

	server := httptest.NewServer(mux)

	t.Cleanup(func() {
		server.Close()
		probe.Shutdown()
	})

	return server.URL + "/health"
}

// TestBrowser_FederationHubTwoRemotes pins the health-hub wiring end to
// end: two remote go-health instances served over real HTTP, merged by
// federation, rendered by one source-grouped dashboard — the exact surface
// cmd/health-hub serves (its run() mounts WithGrouping(GroupBySource)).
// Per-remote cards must come up through the reworked markup with
// namespaced rows intact, so a hub markup regression fails here, not in
// production.
func TestBrowser_FederationHubTwoRemotes(t *testing.T) {
	t.Parallel()

	const nonce = "browser-hub-nonce"

	cvURL := startRemoteHealthServer(t, "postgres")
	forgejoURL := startRemoteHealthServer(t, "mysql", "mirror")

	fed, err := healthfederation.New(
		[]healthfederation.Remote{
			{Name: "cv", URL: cvURL},
			{Name: "forgejo", URL: forgejoURL},
		},
		healthfederation.WithTimeout(2*time.Second),
	)
	if err != nil {
		t.Fatalf("federation.New: %v", err)
	}

	s := setupDashboardWithProber(t, fed,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
		dashboard.WithGrouping(dashboard.GroupBySource),
	)
	defer s.cleanup()

	session := startBrowserSession(t, s, nonce)
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)
	time.Sleep(250 * time.Millisecond) // let the initial patch settle

	// Per-remote rows: namespaced keys must render verbatim — the remote
	// name is the grouping axis, the load-bearing part of the key.
	waitForBodyText(t, ctx, "cv/postgres")
	waitForBodyText(t, ctx, "forgejo/mysql")
	waitForBodyText(t, ctx, "forgejo/mirror")

	// One source card per remote, each summarizing only its own checks.
	waitForBodyText(t, ctx, "cv \u00b7 1 \u00b7 all pass")
	waitForBodyText(t, ctx, "forgejo \u00b7 2 \u00b7 all pass")

	// Exactly two source sections carry the summaries — no third group
	// (a severity-mode leak would fold everything into one card).
	const sourceCards = `[...document.querySelectorAll("h3")]` +
		`.filter(h => h.textContent.includes("all pass")).length + ""`

	var cards string
	waitForJSTo(t, ctx, sourceCards+` === "2"`, sourceCards, &cards)

	if cards != "2" {
		t.Fatalf("federation page should render 2 source cards, got %s", cards)
	}

	assertNoBrowserErrors(t, errLog)
}

// TestBrowser_AccessibilityDegraded runs the axe audit on the degraded
// fixture (warn rows, alert banner, error cells) in both themes.
// TestBrowser_Accessibility covers the default fixture only; the degraded
// markup (banner + failure badges + error text) is the surface operators
// stare at during incidents, so it earns its own audit.
func TestBrowser_AccessibilityDegraded(t *testing.T) {
	t.Parallel()

	axeBytes := fetchAxeCore(t)

	const nonce = "browser-a11y-degraded-nonce"

	s := setupDashboardWithFailures(t,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
	)
	defer s.cleanup()

	s.mux.HandleFunc("/static/axe.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript")
		_, _ = w.Write(axeBytes)
	})

	session := startBrowserSession(t, s, "")
	ctx, errLog := session.ctx, session.errLog

	waitForSubscriber(t, s.dash)

	// The fixture must actually BE degraded before auditing it.
	waitForBodyText(t, ctx, "connection refused")

	if axeBytes == nil {
		assertNoBrowserErrors(t, errLog)

		return
	}

	inject := `(function () {
		if (window.axe) { return; }
		var s = document.createElement("script");
		s.src = "/static/axe.js";
		document.head.appendChild(s);
	})()`

	if err := chromedp.Do(ctx, evalDiscard(inject)); err != nil {
		t.Fatalf("axe inject: %v", err)
	}

	waitForJS(t, ctx, `window.axe !== undefined`)

	// Same skip-link exclusion as the default-fixture audit: the link is
	// sr-only until keyboard focus and the harness serves no real Tailwind
	// stylesheet, so axe cannot compute meaningful contrast for it.
	start := `axe.run(
		{ include: [document], exclude: [["a[href='#main-content']"]] },
		{ resultTypes: ["violations"] }
	).then(function (r) {
		window.__axeViolations = JSON.stringify(r.violations.filter(function (v) {
			return v.impact === "serious" || v.impact === "critical";
		}).map(function (v) { return v.id + ":" + v.impact + ":" + v.nodes.length + ":" + v.nodes.map(function (n) { return n.html; }).join(" | ").slice(0, 300); }));
	}).catch(function (e) {
		window.__axeViolations = "AXE_ERROR: " + e;
	})`

	if audit := runAxeAudit(t, ctx, start); audit != "[]" {
		t.Errorf("axe-core found serious/critical violations on the degraded fixture: %s", audit)
	}

	var darkClass string

	if err := chromedp.Do(ctx,
		chromedp.Click(chromedp.CSS(`[data-theme-toggle]`)),
		evalInto(`document.documentElement.classList.contains("dark") + ""`, &darkClass),
	); err != nil {
		t.Fatalf("dark toggle: %v", err)
	}

	if darkClass != "true" {
		t.Fatalf("theme toggle did not apply the dark class (got %q)", darkClass)
	}

	if audit := runAxeAudit(t, ctx, start); audit != "[]" {
		t.Errorf(
			"axe-core found serious/critical violations on the degraded fixture in dark mode: %s",
			audit,
		)
	}

	assertNoBrowserErrors(t, errLog)
}

// TestBrowser_StrictCSPNoEvalConnects pins the #23 behavioral contract end
// to end: under a strict CSP whose script-src carries NO 'unsafe-eval'
// (every other browser test here still grants it for the SDK's legacy
// Function-constructor path), the page must still connect, patch, and
// evaluate data-* expressions. The SDK reads its nonce from the root
// data-nonce attribute (#23) and compiles expressions without
// new Function; a structural pin (the attribute renders —
// TestCSP_NonceStampedOnHTMLRoot) cannot catch an upstream SDK regression
// that reintroduces Function compilation, and this test can: without the
// root-nonce path the bundle throws GenerateExpression during init and
// the connection never opens. The proof is layered — SSE subscriber
// (connection), the connection pill flipping live (a patch actually
// applied and its events dispatched), a filter chip's data-on:click
// handler writing its signal and data-attr:aria-pressed reflecting it
// (expression evaluation in nonce mode) — plus a zero-console-error
// assertion that would surface any residual eval attempt.
func TestBrowser_StrictCSPNoEvalConnects(t *testing.T) {
	t.Parallel()

	const nonce = "browser-strict-csp-noeval"

	s := setupDashboard(t,
		dashboard.WithNonce(nonce),
		dashboard.WithCSSPath("/static/app.css"),
		dashboard.WithDatastarSrc("/static/datastar.js"),
		dashboard.WithPushMode(dashboard.PushAlways),
		dashboard.WithPushInterval(200*time.Millisecond),
	)
	defer s.cleanup()

	s.mux.HandleFunc("/static/app.css", browserStaticCSS)
	s.mux.HandleFunc("/static/datastar.js", browserStaticJS)

	noEval := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy",
				"default-src 'self'; "+
					"script-src 'self' 'nonce-"+nonce+"'; "+
					"style-src 'self'; "+
					"img-src 'self' data:; "+
					"connect-src 'self'; "+
					"font-src 'self'; "+
					"object-src 'none'; "+
					"base-uri 'self'")
			next.ServeHTTP(w, r)
		})
	}

	session := startBrowserSessionOn(t, s.dash, noEval(s.mux), "")
	ctx, errLog := session.ctx, session.errLog

	deadline := time.Now().Add(15 * time.Second)
	for s.dash.SubscriberCount() == 0 {
		if time.Now().After(deadline) {
			t.Fatal(
				"Datastar SDK never connected under the no-unsafe-eval CSP — the root data-nonce path is broken (issue #23)",
			)
		}
		time.Sleep(50 * time.Millisecond)
	}

	// The pill's live state proves a patch actually applied and its events
	// dispatched (it is driven by the SDK's patch-event stream). The shared
	// computed-style probe, not a bare `.hidden` check: the #31 bug class
	// renders all three spans with the attribute visible — exactly what a
	// weaker assertion would wave through.
	waitForJS(t, ctx, browserPillStateJS()+` === "live"`)

	// Expression evaluation in nonce mode: the chip's data-on:click writes
	// the statusFilter signal and its own data-attr:aria-pressed reflects
	// it — both compile through the root-nonce path, not the Function
	// constructor.
	if err := chromedp.Do(ctx, chromedp.Click(chromedp.ID("status-filter-problems"))); err != nil {
		t.Fatalf("click problems chip: %v", err)
	}

	waitForJS(
		t,
		ctx,
		`document.getElementById("status-filter-problems") !== null && document.getElementById("status-filter-problems").getAttribute("aria-pressed") === "true"`,
	)

	assertNoBrowserErrors(t, errLog)
}
