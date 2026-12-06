package dashboard

import (
	"context"
	"math"
	"math/rand/v2"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	dstar "github.com/larsartmann/go-datastar"
	health "github.com/larsartmann/go-health"
	"github.com/larsartmann/go-sse"
)

// PushMode controls when the SSE pusher sends updates to connected clients.
type PushMode string

const (
	// PushOnChange broadcasts only when the overall status or any individual
	// check result changes (default). Minimises SSE traffic for NOC monitors
	// that stay connected for long periods.
	PushOnChange PushMode = "on-change"

	// PushAlways broadcasts on every tick, regardless of whether anything
	// changed. Use this when you want continuous confirmation that the
	// pusher is alive.
	PushAlways PushMode = "always"
)

const (
	// healthRegionID is the DOM element ID that Datastar patches on each update.
	healthRegionID = "health-region"
)

// pusher periodically reads the probe's cached response and broadcasts
// Datastar element patches to all connected SSE clients via a go-sse
// Broadcaster. Only one pusher goroutine runs per Dashboard instance.
type pusher struct {
	broadcaster   *sse.Broadcaster[sse.Event]
	dashboard     *Dashboard
	interval      time.Duration
	pushMode      PushMode
	heartbeat     time.Duration
	maxConns      int
	retry         time.Duration
	maxLifetime   time.Duration
	connections   atomic.Int64
	lastBroadcast atomic.Int64
	// cancel stops the push loop: the loop runs on a child of Start's ctx
	// (the caller owns that ctx, so Shutdown must not cancel it directly),
	// and Shutdown releases the child to end the loop (issue #14).
	cancel context.CancelFunc
	// loopDone is closed when the push loop goroutine has returned, so a
	// test can wait on THIS pusher's loop exit instead of a process-wide
	// goroutine count that sibling fixtures pollute.
	loopDone chan struct{}
	// dropTotal counts SSE patches dropped because a subscriber's buffer
	// was full. The broadcaster fires the hook once per FULL subscriber
	// per broadcast, so this counts (client, broadcast) pairs — N slow
	// clients missing the same patch increment it N times. Exposed via
	// DroppedPatchCount / dashboard_sse_drops_total.
	dropTotal atomic.Int64
	// openedTotal/closedTotal count SSE connection lifecycles (M13): opened
	// counts every accepted upgrade; closed counts every exit AFTER the
	// upgrade, so limit-rejected attempts appear in neither. Quiescent
	// invariant: the connections gauge equals opened − closed. Exposed via
	// dashboard_sse_connections_{opened,closed}_total.
	openedTotal atomic.Int64
	closedTotal atomic.Int64
	history     *historyBuffer
	evidence    *evidenceLog
	ttl         int
	ticks       int

	// mu guards ticks, the TTL counter advanced by shouldBroadcast on the
	// push loop goroutine.
	mu      sync.Mutex
	changes changeDetector
}

// newPusher creates a pusher that broadcasts at the dashboard's configured
// push interval. When TrendSamples is configured, the pusher also maintains
// a ring buffer of recent status samples for the trend sparkline.
func newPusher(d *Dashboard) *pusher {
	p := &pusher{
		dashboard:   d,
		interval:    d.cfg.PushInterval,
		pushMode:    d.cfg.PushMode,
		heartbeat:   d.cfg.HeartbeatInterval,
		maxConns:    d.cfg.MaxSSEConnections,
		retry:       d.cfg.RetryInterval,
		maxLifetime: d.cfg.MaxConnectionLifetime,
		history:     d.history,
		evidence:    d.evidence,
		ttl:         d.cfg.PushOnChangeTTL,
	}
	p.broadcaster = sse.NewBroadcaster[sse.Event]()
	// The hook runs under the broadcaster's read lock: an atomic add is the
	// entire sanctioned body (fast, non-blocking, no re-entry).
	p.broadcaster.OnDrop(func(_ sse.Event) { p.dropTotal.Add(1) })

	return p
}

// start runs the push loop until ctx is cancelled, then closes the broadcaster.
func (p *pusher) start(ctx context.Context) {
	defer close(p.loopDone)

	p.broadcast()

	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			p.broadcaster.Close()

			return
		case <-ticker.C:
			p.broadcast()
		}
	}
}

// broadcast renders the current dashboard content as a Datastar patch and
// sends it to all subscribers. Respects PushMode for change detection. Every
// tick records a trend sample, regardless of whether a patch is broadcast.
func (p *pusher) broadcast() {
	p.lastBroadcast.Store(time.Now().UnixNano())

	// One probe read per tick, source verdicts included: a federated hub must
	// not pay two fetch passes for one render (see [ViewReader]).
	resp, sourceStatuses := p.dashboard.probeView()
	now := time.Now()

	// Evidence accrues BEFORE change detection, on every tick, so the
	// observational record stays complete even in PushOnChange mode (same
	// discipline as the trend ring).
	recordEvaluation(p.evidence, p.history, resp, now)

	if p.dashboard.latency != nil {
		p.dashboard.latency.observe(msToSeconds(resp.TotalLatencyMs))
	}

	if !p.shouldBroadcast(resp) {
		return
	}

	// Announce the transition to the webhook before rendering the SSE patch:
	// webhook delivery is state propagation and must not depend on rendering
	// success. fireOnChange is change-only and non-blocking.
	if n := p.dashboard.notify; n != nil {
		n.fireOnChange(resp)
	}

	evt, ok := p.renderPatch(resp, sourceStatuses)
	if !ok {
		return
	}

	p.broadcaster.Broadcast(evt)
}

// renderPatch renders the dashboard content to a Datastar ElementsPatch
// and returns the resulting sse.Event. Returns ok=false if rendering fails.
// The source statuses come from the same probe read as resp (see
// [Dashboard.probeView]), so a patch's rows and source cards agree.
func (p *pusher) renderPatch(
	resp health.Response,
	sourceStatuses map[string]health.Status,
) (sse.Event, bool) {
	vm := buildViewModelAtWithSourceStatuses(
		resp,
		p.dashboard.cfg.Title,
		p.dashboard.cfg.Routes.SSE,
		p.dashboard.cfg.Grouping,
		time.Now().UTC(),
		sourceStatuses,
	)
	applyCollapsePolicy(&vm, p.dashboard.cfg.HealthyGroupCollapseThreshold)
	applyLatencyTone(&vm, p.dashboard.probe.RefreshInterval())
	vm.CSSPath = p.dashboard.cfg.CSSPath
	vm.EmbeddedCSSURL = p.dashboard.cfg.embeddedCSSURL()

	vm.HasDatastarRuntime = !p.dashboard.cfg.NoDatastarRuntime
	vm.DatastarSrc = p.dashboard.cfg.DatastarSrc
	vm.ShowStatCards = !p.dashboard.cfg.HideStatCards
	vm.PersistCollapse = p.dashboard.cfg.PersistCollapse
	vm.ExportURL = p.dashboard.exportURL()
	vm.TrendURL = p.dashboard.trendURL()
	vm.MetricsURL = p.dashboard.metricsURL()

	// Public mode must hold on the patch path too: every broadcast
	// re-renders dashboardContent from the raw response, so skipping
	// anonymization here would leak real names and errors into the DOM of
	// every connected browser (the leak scanner originally swept only the
	// initial HTML — caught 2026-10-09 while wiring the age-precision
	// flag).
	if p.dashboard.cfg.PublicMode {
		anonymizeViewModel(&vm)
	}

	if p.history != nil {
		populateHistory(&vm, p.history, p.dashboard.cfg.TimelineMaxAge)
	}

	populateEvidence(&vm, p.evidence, resp)

	content := dashboardContent(vm)

	patch, err := dstar.ElementsFromTempl(content,
		dstar.WithModeInner(),
		dstar.WithSelectorID(healthRegionID),
	)
	if err != nil {
		return sse.Event{}, false
	}

	evt := patch.Event()
	if p.retry > 0 {
		evt.Retry = uint(p.retry.Milliseconds())
	}

	return evt, true
}

// shouldBroadcast returns true when the pusher should send an update based
// on the PushMode and whether anything changed since the last broadcast.
func (p *pusher) shouldBroadcast(resp health.Response) bool {
	if p.pushMode == PushAlways {
		return true
	}

	shouldSend := p.changes.changed(resp)

	p.mu.Lock()
	defer p.mu.Unlock()

	// PushOnChangeTTL: re-assert the unchanged state every n-th tick so
	// clients that missed an event self-heal.
	if p.ttl > 0 {
		p.ticks++
		if p.ticks >= p.ttl {
			shouldSend = true
		}
	}

	if shouldSend {
		p.ticks = 0
	}

	return shouldSend
}

// atCapacity reports (and writes) the 503 shown when the SSE connection
// limit is configured and already reached. The 503 carries Retry-After
// pointing at the client retry interval (falling back to the push
// interval): the cap frees through client churn, not a fixed outage, so
// the hint tells rejected browsers when a reconnect has a real chance —
// and spaces the herd that arrives when one connection ends.
func (p *pusher) atCapacity(w http.ResponseWriter) bool {
	if p.maxConns <= 0 || p.connections.Load() < int64(p.maxConns) {
		return false
	}

	wait := p.retry
	if wait <= 0 {
		wait = p.interval
	}

	w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))

	http.Error(w, "dashboard: too many SSE connections", http.StatusServiceUnavailable)

	return true
}

// writeSSEUnavailable answers a new SSE connection while no pusher is
// running. A configured shutdown drain makes the 503 temporary, so the
// response carries Retry-After pointing past the drain window.
func (d *Dashboard) writeSSEUnavailable(w http.ResponseWriter) {
	if d.cfg.ShutdownDrain > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(d.cfg.ShutdownDrain.Seconds()))))
	}

	http.Error(w, "dashboard: SSE push is not active", http.StatusServiceUnavailable)
}

// sseHandler upgrades to an SSE connection, sends the initial state as a
// Datastar patch, then forwards broadcaster events to the client. Blocks
// until the client disconnects or the pusher shuts down.
func (d *Dashboard) sseHandler(w http.ResponseWriter, r *http.Request) {
	push := d.push.Load()
	if push == nil {
		d.writeSSEUnavailable(w)

		return
	}

	if push.atCapacity(w) {
		return
	}

	push.connections.Add(1)
	push.openedTotal.Add(1)

	defer func() {
		push.connections.Add(-1)
		push.closedTotal.Add(1)
	}()

	stream := sse.NewStream(w, r)
	defer func() { _ = stream.Close() }() //nolint:erraudit // SSE handler exit; the client is disconnecting, close errors are unactionable

	// Send initial state so the client doesn't wait for the next tick.
	resp, sourceStatuses := d.probeView()
	if evt, ok := push.renderPatch(resp, sourceStatuses); ok {
		if err := stream.Send(evt); err != nil {
			return
		}
	}

	ch := push.broadcaster.Subscribe()
	defer push.broadcaster.Unsubscribe(ch)

	// Heartbeat goroutine prevents proxy timeouts on long-lived connections.
	go stream.Heartbeat(r.Context(), push.heartbeat)

	var lifetime <-chan time.Time

	if push.maxLifetime > 0 {
		// Jitter (M15): ±10% around the cap so a cohort of clients that
		// connected together does not reconnect as a synchronized herd
		// when the cap fires.
		timer := time.NewTimer(jitterLifetime(push.maxLifetime))
		defer timer.Stop()

		lifetime = timer.C
	}

	for {
		select {
		case <-stream.Context().Done():
			return
		case <-lifetime:
			// Connection lifetime cap: close the stream; the browser
			// reconnects automatically (SSE semantics) and receives fresh
			// state on connect.
			return
		case evt, ok := <-ch:
			if !ok {
				return
			}

			if err := stream.Send(evt); err != nil {
				return
			}
		}
	}
}

// msToSeconds converts milliseconds to seconds.
func msToSeconds(ms int64) float64 {
	const millisPerSecond = 1000

	return float64(ms) / millisPerSecond
}

// jitterLifetime spreads a connection-lifetime cap over ±10% (M15): the
// cap exists to rotate long-lived streams, and an un-jittered cap turns
// every simultaneous connect burst into a synchronized reconnect burst.

// lifetimeJitterPercent is the ± spread around the connection-lifetime
// cap, in percent.
const lifetimeJitterPercent = 10

func jitterLifetime(d time.Duration) time.Duration {
	if d <= 0 {
		return d
	}

	spread := d / lifetimeJitterPercent

	//nolint:gosec // reconnect jitter is load-shaping, not security; crypto/rand buys nothing here
	return d - spread + time.Duration(rand.Int64N(int64(2*spread)+1))
}
