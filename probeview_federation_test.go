package dashboard

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	health "github.com/larsartmann/go-health"
	"github.com/larsartmann/go-health/federation"
)

// The real federation Prober satisfies both optional capabilities the
// dashboard probes for; the one-pass render path is live for a federated hub,
// not only for the fake in probeview_test.go.
var (
	_ ViewReader     = (*federation.Prober)(nil)
	_ SourceStatuser = (*federation.Prober)(nil)
)

type fetchCountingRemote struct {
	hits atomic.Int64
}

// newFetchCountingRemote serves one fixed go-health document and counts the
// requests it answered: the fetch bill a render hands to that remote.
func newFetchCountingRemote(
	t *testing.T,
	doc health.Response,
) (*federation.Remote, *fetchCountingRemote) {
	t.Helper()

	payload, err := json.Marshal(doc, json.Deterministic(true))
	if err != nil {
		t.Fatalf("marshal test document: %v", err)
	}

	counter := &fetchCountingRemote{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		counter.hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(payload)
	}))
	t.Cleanup(server.Close)

	return &federation.Remote{Name: "api", URL: server.URL}, counter
}

// TestFederation_PageRenderCostsOneFetchPerRemote pins the hub's fetch bill:
// one GroupBySource page render fetches each remote exactly once. Two would
// mean every rendered tick fetches every remote twice again (the duplicate
// pass ReadView removed).
func TestFederation_PageRenderCostsOneFetchPerRemote(t *testing.T) {
	t.Parallel()

	remote, hits := newFetchCountingRemote(t, health.Response{
		Status: health.StatusFail,
		Checks: map[string]health.Check{
			"db":  {Status: health.StatusFail, Error: "connection refused"},
			"mem": {Status: health.StatusPass},
		},
	})

	probe, err := federation.New([]federation.Remote{*remote})
	if err != nil {
		t.Fatalf("federation.New: %v", err)
	}

	dash := New(probe, WithGrouping(GroupBySource))

	rec := httptest.NewRecorder()
	dash.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("page render: code %d", rec.Code)
	}
	if !strings.Contains(body, "api/db") || !strings.Contains(body, "connection refused") {
		t.Fatal("page render lost the namespaced check or its error")
	}

	if got := hits.hits.Load(); got != 1 {
		t.Errorf("one page render fetched the remote %d times, want exactly 1", got)
	}
}

// TestFederation_ProbeViewSinglePass pins the read seam itself for the real
// Prober: one probeView call is one fetch per remote and both answers (rows
// and per-source verdicts) come from that same pass.
func TestFederation_ProbeViewSinglePass(t *testing.T) {
	t.Parallel()

	remote, hits := newFetchCountingRemote(t, health.Response{
		Status: health.StatusWarn,
		Checks: map[string]health.Check{"queue": {Status: health.StatusWarn}},
	})

	probe, err := federation.New([]federation.Remote{*remote})
	if err != nil {
		t.Fatalf("federation.New: %v", err)
	}

	dash := New(probe, WithGrouping(GroupBySource))

	resp, statuses := dash.probeView()

	if got := hits.hits.Load(); got != 1 {
		t.Errorf("one probeView fetched the remote %d times, want exactly 1", got)
	}

	if resp.Status != health.StatusWarn {
		t.Errorf("merged status = %q, want warn", resp.Status)
	}
	if statuses["api"] != health.StatusWarn {
		t.Errorf("source verdict for api = %q, want warn (from the same pass)", statuses["api"])
	}
}
