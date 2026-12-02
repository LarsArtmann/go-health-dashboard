package dashboard

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	health "github.com/larsartmann/go-health"
)

// countingViewProber is a Prober fake that implements BOTH capability
// interfaces and counts every read: the shape of go-health's federation
// Prober once it ships ReadView. For a federated probe each CachedResponse
// or SourceStatuses call is one HTTP fetch per remote, so the counters are
// the fetch bill a render hands to the remotes.
// countingViewProber is a Prober fake that implements BOTH capability
// interfaces and counts every read: the shape of go-health's federation
// Prober once it ships ReadView. For a federated probe each CachedResponse
// or SourceStatuses call is one HTTP fetch per remote, so the counters are
// the fetch bill a render hands to the remotes.
type countingViewProber struct {
	handlerProber

	resp health.Response

	views      atomic.Int64
	cached     atomic.Int64
	statusRead atomic.Int64
}

// legacyCountingProber implements SourceStatuser but NOT ViewReader: the
// shape of every probe on a go-health release without ReadView.
type legacyCountingProber struct {
	handlerProber

	resp health.Response

	cached     atomic.Int64
	statusRead atomic.Int64
}

// handlerProber carries the three probe handlers every fake here shares.
type handlerProber struct{}

func (handlerProber) RefreshInterval() time.Duration { return 20 * time.Millisecond }

func (handlerProber) LivenessHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
}

func (handlerProber) ReadinessHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
}

func (handlerProber) StartupHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
}

func (p *countingViewProber) CachedResponse() health.Response {
	p.cached.Add(1)

	return p.resp
}

func (p *countingViewProber) SourceStatuses() map[string]health.Status {
	p.statusRead.Add(1)

	return map[string]health.Status{"api": health.StatusPass}
}

func (p *countingViewProber) ReadView() (health.Response, map[string]health.Status) {
	p.views.Add(1)

	return p.resp, map[string]health.Status{"api": health.StatusPass}
}

func (p *legacyCountingProber) CachedResponse() health.Response {
	p.cached.Add(1)

	return p.resp
}

func (p *legacyCountingProber) SourceStatuses() map[string]health.Status {
	p.statusRead.Add(1)

	return map[string]health.Status{"api": health.StatusPass}
}

func viewCountingResponse() health.Response {
	return health.Response{
		Status: health.StatusFail,
		Checks: map[string]health.Check{
			"api/db":    {Status: health.StatusPass},
			"api/cache": {Status: health.StatusPass},
		},
	}
}

// TestProbeView_OneReadPerRender pins the fetch bill of both render paths
// for a probe that ships ViewReader: the page and the SSE patch each cost
// exactly ONE view and zero legacy reads. Two would mean a federated hub
// fetches every remote twice per render again.
func TestProbeView_OneReadPerRender(t *testing.T) {
	t.Parallel()

	probe := &countingViewProber{resp: viewCountingResponse()}

	dash := New(probe, WithGrouping(GroupBySource))

	rec := httptest.NewRecorder()
	dash.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "api/db") {
		t.Fatalf("page render failed: code %d", rec.Code)
	}

	p := newPusher(dash)

	resp, statuses := dash.probeView()
	if _, ok := p.renderPatch(resp, statuses); !ok {
		t.Fatal("renderPatch failed")
	}

	if got := probe.views.Load(); got != 2 {
		t.Errorf("one page + one patch used ReadView %d times, want 2", got)
	}

	if got := probe.cached.Load() + probe.statusRead.Load(); got != 0 {
		t.Errorf(
			"a ViewReader probe was also read through CachedResponse/SourceStatuses %d times, want 0 (each is a second fetch pass)",
			got,
		)
	}
}

// TestProbeView_LegacyProbeKeepsTwoReads pins the fallback: a probe without
// ViewReader still gets both answers, through the two reads it always paid.
func TestProbeView_LegacyProbeKeepsTwoReads(t *testing.T) {
	t.Parallel()

	probe := &legacyCountingProber{resp: viewCountingResponse()}
	dash := New(probe, WithGrouping(GroupBySource))

	resp, statuses := dash.probeView()

	if resp.Status != health.StatusFail || statuses["api"] != health.StatusPass {
		t.Fatalf("legacy view lost an answer: status=%q statuses=%v", resp.Status, statuses)
	}

	if probe.cached.Load() != 1 || probe.statusRead.Load() != 1 {
		t.Errorf(
			"legacy probe reads: cached=%d statuses=%d, want exactly 1 each",
			probe.cached.Load(),
			probe.statusRead.Load(),
		)
	}
}
