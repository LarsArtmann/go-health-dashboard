package dashboard

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync/atomic"
	"time"

	health "github.com/larsartmann/go-health"
	"github.com/samber/do/v2"
)

// Version is the current package version.
//
// CI enforces that this matches the latest git tag (the version-guard job
// in .github/workflows/ci.yml). When cutting a release, bump this const in
// the same commit you tag.
const Version = "0.14.0"

// Prober is the minimal health-probe surface the dashboard renders. It is
// satisfied by *health.Probe (the common case) and by go-health's
// aggregate.Aggregate, so one dashboard can serve a merged multi-service
// view without the dashboard importing or knowing the concrete source type.
// The interface lives on the consumer side by Go convention: providers stay
// concrete, consumers define what they need.
type Prober interface {
	// CachedResponse returns the current health snapshot without running
	// dependency checks. The pusher reads it once per push interval.
	CachedResponse() health.Response
	// RefreshInterval reports the probe's cache refresh cadence. Used as the
	// default push interval; zero means the probe evaluates live.
	RefreshInterval() time.Duration
	// LivenessHandler serves the JSON liveness probe (always 200).
	LivenessHandler() http.HandlerFunc
	// ReadinessHandler serves the JSON readiness probe (503 on fail).
	ReadinessHandler() http.HandlerFunc
	// StartupHandler serves the JSON startup probe (503 until latched).
	StartupHandler() http.HandlerFunc
}

// Healthzer is the OPTIONAL probe capability of serving go-health's
// combined-traffic handler — one endpoint answering "should traffic be
// routed here?" (503 while booting, unready, or shutting down; 200 with the
// full response otherwise). It is deliberately NOT part of [Prober]: adding
// a method to an exported interface breaks every external implementor.
// Probes that have it (go-health's own Probe does) get the route registered
// when Routes.Healthz is configured; probers without it silently leave the
// route unregistered.
type Healthzer interface {
	// Healthz serves the combined-traffic health endpoint.
	Healthz() http.HandlerFunc
}

// SourceStatuser is the OPTIONAL probe capability of reporting per-source
// roll-up statuses — one entry per aggregate source (or federation remote)
// answering "is source api healthy overall?" without refolding the
// namespaced check keys. It is deliberately NOT part of [Prober]: adding a
// method to an exported interface breaks every external implementor (same
// reasoning as [Healthzer]).
//
// Why it matters for rendering: the merged response carries only the
// namespaced checks, and a source can be unhealthy in a way no row shows.
// A source that is shutting down contributes its own checks unchanged —
// all-pass rows under a merged fail — and go-health's fold reports fail
// for exactly that source ([aggregate.Aggregate].SourceStatuses). Folding
// rows per card (the fallback) would render a green card under a red page;
// probes that expose the capability let the card tell the truth.
//
// go-health's aggregate (v0.6.0+) and federation (v0.8.x+) both implement
// this, so one capability covers both merge surfaces.
type SourceStatuser interface {
	// SourceStatuses folds each source's cached view to its roll-up status.
	SourceStatuses() map[string]health.Status
}

// ViewReader is the OPTIONAL probe capability of serving the merged response
// AND the per-source roll-up from ONE read pass. It is deliberately NOT part
// of [Prober], for the same compatibility reason as [Healthzer] and
// [SourceStatuser].
//
// Why it matters for a federated hub: federation reads are merge-on-read, so
// [Prober.CachedResponse] plus [SourceStatuser.SourceStatuses] is TWO passes
// — one HTTP fetch per remote each. The dashboard renders on page loads, SSE
// connects and changing push ticks, so the duplicate pass is paid on each of
// those, and it also mixes two instants in one render (rows from pass one,
// source verdicts from pass two), which can show a card that contradicts its
// own rows. A probe that ships this capability answers both questions from
// the same fetches: half the fetches, and one instant per render.
//
// The dashboard degrades silently: probes without it keep the two-read path,
// so a consumer pinning a go-health release older than the one that adds
// federation's ReadView simply pays the two passes it always did.
type ViewReader interface {
	// ReadView returns the merged response and the per-source roll-up from
	// one read pass.
	ReadView() (health.Response, map[string]health.Status)
}

// Dashboard renders a browser-friendly health dashboard from a go-health
// Probe using Datastar SSE for real-time updates.
//
// The dashboard lives at a dedicated HTML route (default /health). It serves
// HTML by default but returns JSON when the client sends Accept:
// application/json. Kubernetes probe endpoints (/healthz, /readyz,
// /startupz) are wired separately as JSON-only.
//
// Dashboard is safe for concurrent use by multiple goroutines.
type Dashboard struct {
	probe   Prober
	cfg     Config
	push    atomic.Pointer[pusher]
	limiter *rateLimiter
	// perIPLimiter gates dashboard-owned routes per remote address
	// (WithPerIPRateLimit); nil unless configured.
	perIPLimiter *perIPRateLimiter
	latency      *latencyHistogram
	notify       *webhookNotifier

	// history and evidence are the presentation-state ingest buffers,
	// owned by the Dashboard (not the pusher) so probe-cadence observations
	// via Observe accrue from the first hook fire — including before Start —
	// and survive Shutdown/restart of the pusher. Both are internally
	// mutex-guarded; ADR-0003.
	history  *historyBuffer
	evidence *evidenceLog

	// webhookStats accumulates delivery outcomes for the metrics endpoint.
	webhookStats *webhookDeliveryStats

	// ratelimit429Total counts 429 responses handed out by applyRateLimit
	// and ratelimitRetryAfter histograms the Retry-After seconds served
	// with them (M14). Both are non-nil exactly when limiter is.
	ratelimit429Total   atomic.Int64
	ratelimitRetryAfter *latencyHistogram

	// started records whether Start has ever been called, so HealthCheck
	// can distinguish "never started" from "shut down" (both have a nil
	// pusher pointer).
	started atomic.Bool
}

// Compile-time assertions that Dashboard satisfies samber/do lifecycle interfaces.
// These enable automatic participation in do.HealthCheck and do.Shutdown cascades
// when the Dashboard is registered in a DI container via Register.
var (
	_ do.HealthcheckerWithContext = (*Dashboard)(nil)
	_ do.Shutdowner               = (*Dashboard)(nil)
)

// New creates a Dashboard wired to the given Prober. The Prober provides
// health data (via CachedResponse) and JSON handlers (via ReadinessHandler,
// LivenessHandler, StartupHandler). Both *health.Probe and go-health's
// aggregate.Aggregate satisfy it — pass an aggregate to render several
// in-process probes as one multi-service dashboard.
//
// Default configuration:
//   - Title: "Health Dashboard"
//   - PushInterval: probe's RefreshInterval, or 2s if probe is live
//   - PushMode: PushOnChange
//   - Routes: DefaultRoutes()
//   - HealthyGroupCollapseThreshold: 8 (collapse the healthy group at 8+ rows)
func New(probe Prober, opts ...Option) *Dashboard {
	cfg := Config{
		Title:                         defaultTitle,
		PushMode:                      PushOnChange,
		Routes:                        DefaultRoutes(),
		HeartbeatInterval:             defaultHeartbeatInterval,
		HealthyGroupCollapseThreshold: defaultHealthyGroupCollapseThreshold,
		Grouping:                      GroupBySeverity,
	}

	for _, opt := range opts {
		opt(&cfg)
	}

	cfg.resolveRoutes()

	if cfg.EmbeddedDatastarSDK {
		cfg.DatastarSrc = cfg.Routes.DatastarJS
	}

	cfg.PushInterval = resolvePushInterval(cfg.PushInterval, probe)

	d := &Dashboard{
		probe:        probe,
		cfg:          cfg,
		latency:      newLatencyHistogram(),
		webhookStats: &webhookDeliveryStats{duration: *newLatencyHistogram()},
		notify:       newWebhookNotifier(cfg),
		evidence:     newEvidenceLog(),
	}

	if cfg.TrendSamples > 0 {
		d.history = newHistoryBuffer(cfg.TrendSamples)
	}

	if d.notify != nil {
		d.notify.stats = d.webhookStats
	}

	if cfg.RateLimitRequests > 0 && cfg.RateLimitWindow > 0 {
		d.limiter = newRateLimiter(cfg.RateLimitRequests, cfg.RateLimitWindow)
		d.ratelimitRetryAfter = newLatencyHistogram()
	}

	if cfg.PerIPRateLimitRequests > 0 && cfg.PerIPRateLimitWindow > 0 {
		d.perIPLimiter = newPerIPRateLimiter(cfg.PerIPRateLimitRequests, cfg.PerIPRateLimitWindow)

		if d.ratelimitRetryAfter == nil {
			d.ratelimitRetryAfter = newLatencyHistogram()
		}
	}

	return d
}

// Routes returns the dashboard's fully resolved routes: defaults or
// WithRoutes, then the WithBasePath prefix applied once after all options
// ran. Empty string values mean "endpoint disabled" and were not prefixed.
func (d *Dashboard) Routes() Routes {
	return d.cfg.Routes
}

// resolvePushInterval determines the effective push interval. When the
// caller provides a positive interval via WithPushInterval, it wins.
// Otherwise we fall back to the probe's configured interval, or the default
// when the probe is in live mode (interval == 0).
func resolvePushInterval(configured time.Duration, probe Prober) time.Duration {
	if configured > 0 {
		return configured
	}

	if probeInterval := probe.RefreshInterval(); probeInterval > 0 {
		return probeInterval
	}

	return defaultPushInterval
}

// currentResponse returns the probe's cached health snapshot, sanitized for
// wire consumption: go-health's CoerceValidUTF8 replaces invalid UTF-8 (a
// real possibility in service-supplied error strings) with U+FFFD, keeping
// every downstream write seam — JSON responses, webhook payloads, SSE
// patches, metrics labels, CSV export — valid under jsonv2 semantics.
func (d *Dashboard) currentResponse() health.Response {
	return health.CoerceValidUTF8(d.probe.CachedResponse())
}

// sourceStatuses returns the probe's per-source roll-up statuses when the
// concrete probe implements [SourceStatuser], else nil — the nil return is
// the renderer's signal to keep folding rows per card.
func (d *Dashboard) sourceStatuses() map[string]health.Status {
	if s, ok := d.probe.(SourceStatuser); ok {
		return s.SourceStatuses()
	}

	return nil
}

// probeView returns the sanitized response and the per-source roll-up a
// render needs, from ONE probe read when the probe ships [ViewReader] and
// from the two independent reads otherwise. Both render paths (initial HTML
// and SSE patches) go through it, so a federated hub fetches each remote once
// per render instead of twice — and the rows and the source verdicts in that
// render describe the same instant.
func (d *Dashboard) probeView() (health.Response, map[string]health.Status) {
	if r, ok := d.probe.(ViewReader); ok {
		resp, statuses := r.ReadView()

		return health.CoerceValidUTF8(resp), statuses
	}

	return d.currentResponse(), d.sourceStatuses()
}

// Start launches the SSE pusher goroutine that broadcasts health updates to
// connected clients. Call before serving HTTP traffic.
//
// The push loop's lifetime derives from ctx internally (a child context the
// Dashboard owns), so Shutdown stops the loop even when the caller's ctx
// stays live; cancelling ctx also stops it.
func (d *Dashboard) Start(ctx context.Context) error {
	p := newPusher(d)

	loopCtx, cancel := context.WithCancel(ctx)
	p.cancel = cancel
	p.loopDone = make(chan struct{})

	d.push.Store(p)
	d.started.Store(true)

	go p.start(loopCtx)

	return nil
}

// Shutdown stops the SSE pusher loop and closes all broadcaster connections.
// The loop goroutine exits even though the ctx passed to Start may still be
// live — Shutdown owns the loop's internal lifetime, not the caller's ctx
// (issue #14). When WithShutdownDrain is configured, new connections are
// rejected immediately and existing clients get up to the configured window
// to disconnect before the broadcaster closes. Safe to call multiple times.
func (d *Dashboard) Shutdown() {
	p := d.push.Swap(nil)
	if p == nil {
		return
	}

	if drain := d.cfg.ShutdownDrain; drain > 0 {
		deadline := time.Now().Add(drain)

		for p.connections.Load() > 0 && time.Now().Before(deadline) {
			time.Sleep(2 * time.Millisecond)
		}
	}

	p.broadcaster.Close()

	// The loop exits through its usual ctx.Done path; the extra Close inside
	// is a no-op (go-sse Close is idempotent).
	p.cancel()
}

// ErrPusherNotActive is the parent sentinel for all "the real-time pusher is
// not running" errors returned by HealthCheck. Use it when you only care
// that the pusher is down; use ErrPusherNotStarted or ErrPusherShutDown when
// the distinction matters.
var ErrPusherNotActive = errors.New("dashboard: SSE pusher is not active")

// ErrPusherNotStarted is returned by HealthCheck when Start has never been
// called. It wraps ErrPusherNotActive.
var ErrPusherNotStarted = fmt.Errorf("%w: Start has not been called", ErrPusherNotActive)

// ErrPusherShutDown is returned by HealthCheck after Shutdown has stopped
// the pusher. It wraps ErrPusherNotActive.
var ErrPusherShutDown = fmt.Errorf("%w: Shutdown has been called", ErrPusherNotActive)

// ErrPusherStale is returned by HealthCheck when the pusher goroutine has
// not completed a broadcast tick recently (more than three push intervals,
// but never less than pusherStaleFloor — resolvePushInterval inherits fast
// probe refresh intervals, and three sub-100ms intervals is shorter than a
// single slow tick under scheduler load, which would report healthy pushers
// stale).
// The watchdog is report-only: a wedged pusher is surfaced to container
// health checks, not restarted, so operators see the underlying problem.
var ErrPusherStale = errors.New("dashboard: SSE pusher stopped ticking")

const pusherStaleFloor = time.Second

// HealthCheck reports whether the dashboard's real-time update mechanism is
// healthy. Returns ErrPusherNotStarted when Start has never been called and
// ErrPusherShutDown after Shutdown (both detectable via
// errors.Is(err, ErrPusherNotActive)), and reports staleness when the push
// loop stopped ticking (watchdog; report-only, never restarts the
// goroutine).
//
// This method satisfies do.HealthcheckerWithContext, enabling the dashboard
// to participate in container-wide health checks when registered in a
// samber/do injector.
func (d *Dashboard) HealthCheck(_ context.Context) error {
	push := d.push.Load()
	if push == nil {
		if d.started.Load() {
			return ErrPusherShutDown
		}

		return ErrPusherNotStarted
	}

	// resolvePushInterval (called in New) guarantees a positive interval,
	// so a non-zero last-broadcast stamp is all the watchdog needs.
	if last := push.lastBroadcast.Load(); last != 0 {
		const stalenessFactor = 3

		staleAfter := max(stalenessFactor*push.interval, pusherStaleFloor)

		if elapsed := time.Since(time.Unix(0, last)); elapsed > staleAfter {
			//nolint:gohumanize // watchdog diagnostic needs millisecond precision; humanize.RelTime would coarsen it
			return fmt.Errorf("%w: last broadcast %s ago, stale after %s",
				ErrPusherStale, elapsed.Round(time.Millisecond), staleAfter)
		}
	}

	// Opt-in cascade verdict forwarding (ADR-0004): when enabled and the
	// prober carries its own roll-up verdict (go-health's Probe.HealthCheck),
	// the container cascade hears the fleet's health, not just the real-time
	// surface's. Pusher-state errors above take precedence: a shut-down
	// dashboard never masquerades as healthy because the probe would pass.
	if d.cfg.CascadeProbeVerdict {
		if hc, ok := d.probe.(ProberHealthchecker); ok {
			if err := hc.HealthCheck(context.Background()); err != nil {
				return fmt.Errorf("dashboard: probe verdict: %w", err)
			}
		}
	}

	return nil
}

// ProberHealthchecker is the optional capability of a prober that carries
// its own roll-up verdict — the method shape of do.HealthcheckerWithContext
// and go-health's Probe.HealthCheck. Forwarding is gated behind
// WithCascadeProbeVerdict (ADR-0004).
type ProberHealthchecker interface {
	HealthCheck(ctx context.Context) error
}

// recordEvaluation feeds one evaluated response into the presentation
// buffers: the evidence log accrues non-pass observations and the trend
// ring records a sample. Both ingest paths — Dashboard.Observe at probe
// cadence (ADR-0003) and the pusher's per-tick ingest — share this body so
// adjacent samples agree regardless of which path observed the state.
func recordEvaluation(
	evidence *evidenceLog,
	history *historyBuffer,
	resp health.Response,
	now time.Time,
) {
	if evidence != nil {
		evidence.observe(resp, now)
	}

	if history != nil {
		history.record(sample{
			At:     now,
			Value:  statusValue(resp.Status),
			Status: string(resp.Status),
		})
	}
}

// Observe ingests one probe evaluation into the trend ring and the evidence
// log — the ingest seam for go-health's WithEvaluationHook (ADR-0003).
// Wire it where the probe is constructed:
//
//	health.WithEvaluationHook(dash.Observe)
//
// or, when the probe must be built before the dashboard exists, through a
// nil-safe forwarding closure. Observe is safe for concurrent use, no-ops
// when the corresponding buffer is unset (no WithTrend), and never touches
// the wire contracts (JSON, webhook, metrics) — it feeds the HTML-only
// presentation state. With the hook wired, trend and evidence sample at
// probe cadence; the pusher keeps its own tick ingest, so adjacent samples
// agree (both paths read the same evaluated state).
func (d *Dashboard) Observe(resp health.Response) {
	recordEvaluation(d.evidence, d.history, resp, time.Now())
}
