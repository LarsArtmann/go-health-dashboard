package dashboard

import (
	"bytes"
	"encoding/json/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	dstarstatic "github.com/larsartmann/go-datastar/static"
	health "github.com/larsartmann/go-health"
)

// Handler returns an http.HandlerFunc that serves the health dashboard with
// content negotiation based on the Accept header:
//
//   - Accept: application/json → returns the probe's cached health response as
//     JSON. HTTP status is 503 when any check is failing, 200 otherwise.
//   - Any other Accept value (or none) → renders the full HTML dashboard page.
//
// Register it at your dashboard route (e.g. /health).
func (d *Dashboard) Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if wantsJSON(r) {
			d.serveJSON(w)

			return
		}

		data := d.buildData(r)

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")

		// Render into a buffer before touching the wire: a mid-stream render
		// failure used to leave clients with torn HTML plus a superfluous
		// second WriteHeader (500 after the implicit 200 was already sent).
		// Buffered, the response is all-or-nothing: full page or clean 500.
		var buf bytes.Buffer
		if err := View(data).Render(r.Context(), &buf); err != nil {
			http.Error(w, "dashboard: failed to render page", http.StatusInternalServerError)

			return
		}

		writeBody(w, buf.Bytes())
	}
}

// wantsJSON reports whether the request prefers JSON over HTML based on
// the Accept header's quality values (RFC 7231 §5.3.2). Returns false when
// the header is empty, absent, or HTML is preferred. When both types have
// equal q-values, HTML wins (the dashboard default).
func wantsJSON(r *http.Request) bool {
	accept := r.Header.Get("Accept")
	if accept == "" {
		return false
	}

	var jsonQ, htmlQ, anyQ float64

	for part := range strings.SplitSeq(accept, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		segments := strings.Split(part, ";")
		mediaType := strings.TrimSpace(strings.ToLower(segments[0]))
		q := 1.0

		for _, seg := range segments[1:] {
			seg = strings.TrimSpace(seg)
			if strings.HasPrefix(strings.ToLower(seg), "q=") {
				if v, err := strconv.ParseFloat(seg[2:], 64); err == nil {
					q = v
				}
			}
		}

		switch mediaType {
		case "application/json":
			jsonQ = max(jsonQ, q)
		case "text/html":
			htmlQ = max(htmlQ, q)
		case "application/*":
			jsonQ = max(jsonQ, q)
		case "text/*":
			htmlQ = max(htmlQ, q)
		case "*/*":
			anyQ = max(anyQ, q)
		}
	}

	jsonQ = max(jsonQ, anyQ)
	htmlQ = max(htmlQ, anyQ)

	return jsonQ > htmlQ
}

// serveJSON writes the probe's cached health response as JSON. The HTTP
// status code is 503 when the overall status is fail, 200 otherwise.
//
// Wire-compatible copy of go-health's readiness handler, kept cache-read-only
// so live-mode probes never evaluate per scrape. The marshal options must
// stay identical to go-health's writeResponse (deterministic map keys), so
// the body stays byte-stable with the probe handlers that scrapers diff.
func (d *Dashboard) serveJSON(w http.ResponseWriter) {
	resp := d.currentResponse()

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-cache")

	code := http.StatusOK
	if resp.Status == health.StatusFail {
		code = http.StatusServiceUnavailable
	}

	payload, err := json.Marshal(resp, json.Deterministic(true))
	if err != nil {
		http.Error(w, "dashboard: failed to encode health response", http.StatusInternalServerError)

		return
	}

	w.WriteHeader(code)
	writeBody(w, payload)
}

// writeBody sends a pre-encoded response body. A failed Write here means the
// client disconnected mid-response: the status line is already on the wire,
// no handler action can recover, and the library deliberately does not log,
// so the error is intentionally discarded.
func writeBody(w http.ResponseWriter, data []byte) {
	_, _ = w.Write(
		data,
	) //nolint:erraudit // client disconnect after headers; nothing to recover or log
}

// SSEHandler returns an http.HandlerFunc that upgrades to an SSE connection
// and streams Datastar patches to the browser.
func (d *Dashboard) SSEHandler() http.HandlerFunc {
	return d.sseHandler
}

// SubscriberCount returns the number of active SSE connections. Returns 0
// when the pusher has not been started.
func (d *Dashboard) SubscriberCount() int64 {
	if p := d.push.Load(); p != nil {
		return p.connections.Load()
	}

	return 0
}

// DroppedPatchCount returns the cumulative number of SSE patches dropped
// because a subscriber's buffer was full. The broadcaster counts per full
// subscriber per broadcast: one patch missed by N stalled clients reports
// N, not 1 — the metric answers "how much real-time delivery stalled",
// which is per-client suffering, not per-message loss. Returns 0 when the
// pusher has not been started.
func (d *Dashboard) DroppedPatchCount() int64 {
	if p := d.push.Load(); p != nil {
		return p.dropTotal.Load()
	}

	return 0
}

// SSEConnectionsOpened returns the cumulative number of SSE connections
// accepted since the pusher started. Limit-rejected attempts are not
// counted (they never became streams). Returns 0 when the pusher has not
// been started.
func (d *Dashboard) SSEConnectionsOpened() int64 {
	if p := d.push.Load(); p != nil {
		return p.openedTotal.Load()
	}

	return 0
}

// SSEConnectionsClosed returns the cumulative number of accepted SSE
// connections that have ended (client disconnect, lifetime cap, or pusher
// shutdown). Quiescent invariant: SubscriberCount equals opened minus
// closed. Returns 0 when the pusher has not been started.
func (d *Dashboard) SSEConnectionsClosed() int64 {
	if p := d.push.Load(); p != nil {
		return p.closedTotal.Load()
	}

	return 0
}

// PusherLastTick returns the time since the pusher's last broadcast tick,
// and whether any tick has happened at all. This is the watchdog's raw
// input (HealthCheck flags staleness past 3× the push interval, floored at
// 1s — ADR-0005); the metric surfaces it so operators can alert on the
// threshold of their choice. ok=false when the pusher is not running.
func (d *Dashboard) PusherLastTick() (time.Duration, bool) {
	p := d.push.Load()
	if p == nil {
		return 0, false
	}

	last := p.lastBroadcast.Load()
	if last == 0 {
		return 0, false
	}

	return time.Since(time.Unix(0, last)), true
}

// buildData constructs the viewModel from one probe read (see
// [Dashboard.probeView]). When a NonceExtractor is configured, the nonce is
// read per-request; otherwise the fixed construction-time Nonce is used.
func (d *Dashboard) buildData(r *http.Request) viewModel {
	resp, sourceStatuses := d.probeView()
	vm := buildViewModelAtWithSourceStatuses(
		resp,
		d.cfg.Title,
		d.cfg.Routes.SSE,
		d.cfg.Grouping,
		time.Now().UTC(),
		sourceStatuses,
	)
	applyCollapsePolicy(&vm, d.cfg.HealthyGroupCollapseThreshold)
	applyLatencyTone(&vm, d.probe.RefreshInterval())

	nonce := d.cfg.Nonce
	if d.cfg.NonceExtractor != nil {
		if extracted := d.cfg.NonceExtractor(r); extracted != "" {
			nonce = extracted
		}
	}

	vm.DatastarNonce = nonce
	vm.TailwindNonce = nonce
	vm.CSSPath = d.cfg.CSSPath
	vm.DatastarSrc = d.cfg.DatastarSrc
	vm.FaviconURL = d.cfg.Routes.Favicon
	vm.ShowStatCards = !d.cfg.HideStatCards
	vm.Description = d.cfg.Description
	vm.PersistCollapse = d.cfg.PersistCollapse
	vm.HasDatastarRuntime = !d.cfg.NoDatastarRuntime
	vm.ExportURL = d.exportURL()
	vm.TrendURL = d.trendURL()
	vm.MetricsURL = d.metricsURL()
	vm.InitialRender = true

	if d.cfg.PublicMode {
		anonymizeViewModel(&vm)
	}

	if d.history != nil {
		populateHistory(&vm, d.history, d.cfg.TimelineMaxAge)
	}

	if d.evidence != nil {
		populateEvidence(&vm, d.evidence, resp)
	}

	return vm
}

// RegisterRoutes registers all dashboard and probe endpoints on the given
// mux using the dashboard's configured routes (set via WithRoutes or
// WithBasePath, defaulting to DefaultRoutes).
//
// This wires up:
//   - Dashboard route (HTML page with Datastar SSE)
//   - SSE route (Datastar patch stream)
//   - Favicon route (SVG favicon)
//   - Metrics route (Prometheus exposition, when enabled via WithMetrics)
//   - Liveness, Readiness, Startup probe endpoints (JSON)
//
// Dashboard-owned routes (dashboard, SSE, favicon, metrics) pass through the
// middleware configured via WithMiddleware; the Kubernetes probe endpoints
// never do, so kubelet probes keep working without credentials.
func (d *Dashboard) RegisterRoutes(mux *http.ServeMux) {
	routes := d.cfg.Routes

	mux.Handle(routes.Dashboard, d.wrap(d.gated(d.Handler())))
	mux.Handle(routes.SSE, d.wrap(d.gated(d.SSEHandler())))

	if routes.Favicon != "" {
		mux.Handle(routes.Favicon, d.wrap(d.gated(d.FaviconHandler())))
	}

	if d.cfg.MetricsEnabled && routes.Metrics != "" {
		mux.Handle(routes.Metrics, d.wrap(d.gated(d.MetricsHandler())))
	}

	if d.cfg.TrendSamples > 0 && routes.Trend != "" {
		mux.Handle(routes.Trend, d.wrap(d.gated(d.TrendHandler())))
	}

	if d.cfg.TrendSamples > 0 && routes.Export != "" {
		mux.Handle(routes.Export, d.wrap(d.gated(d.ExportHandler())))
	}

	if d.cfg.Introspection && routes.Introspect != "" {
		mux.Handle(routes.Introspect, d.wrap(d.applyRateLimit(d.IntrospectionHandler())))
	}

	if d.cfg.EmbeddedDatastarSDK && routes.DatastarJS != "" {
		mux.Handle(routes.DatastarJS, d.wrap(d.embeddedSDKHandler()))
	}

	mux.HandleFunc(routes.Liveness, d.probe.LivenessHandler())
	mux.HandleFunc(routes.Readiness, d.probe.ReadinessHandler())
	mux.HandleFunc(routes.Startup, d.probe.StartupHandler())

	d.registerHealthz(mux, routes)
}

// registerHealthz wires the optional combined-traffic handler: probers that
// implement [Healthzer] get go-health's Healthz registered when
// Routes.Healthz is configured. Like the kubelet probes above, it stays
// unwrapped (no middleware) — it serves LB and composition traffic, not
// browser sessions.
func (d *Dashboard) registerHealthz(mux *http.ServeMux, routes Routes) {
	if routes.Healthz == "" {
		return
	}

	if hz, ok := d.probe.(Healthzer); ok {
		mux.HandleFunc(routes.Healthz, hz.Healthz())
	}
}

// wrap applies the configured middleware (WithMiddleware) to a
// dashboard-owned handler. Probe endpoints bypass it so kubelet probes
// keep working without credentials.
func (d *Dashboard) wrap(h http.Handler) http.Handler {
	if d.cfg.Middleware == nil {
		return h
	}

	return d.cfg.Middleware(h)
}

// gated chains the opt-in dashboard-route guards around a handler:
// request logging (outermost, so rejections are logged too) → per-IP rate
// limit → shared rate limit → handler. Probe endpoints bypass all three.
func (d *Dashboard) gated(h http.Handler) http.Handler {
	return d.applyRequestLogging(d.applyPerIPRateLimit(d.applyRateLimit(h)))
}

// embeddedSDKHandler serves the pinned Datastar SDK bundle from the
// go-datastar/static embed (WithEmbeddedDatastarSDK). Same-origin, so a
// strict CSP needs no CDN exception beyond the SDK's own 'unsafe-eval'.
func (d *Dashboard) embeddedSDKHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != strings.TrimSuffix(d.cfg.Routes.DatastarJS, "/") {
			http.NotFound(w, r)

			return
		}

		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		writeBody(w, dstarstatic.Bytes())
	})
}
