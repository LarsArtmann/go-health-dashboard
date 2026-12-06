package dashboard_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	health "github.com/larsartmann/go-health"
	dashboard "github.com/larsartmann/go-health-dashboard"
)

// TestWebhookDeliveryMetrics verifies WithMetrics exposes webhook delivery
// counters and a duration histogram, classified ok/error by receiver
// response. The probe is built here rather than through setupDashboard on
// purpose: the notifier only fires when the status or the check fingerprint
// changes, and the fixture's permanently healthy services never transition,
// so an error delivery could only come from a timing race. Here the ok
// delivery is the initial-state announcement and the error delivery is a
// forced transition, announced to a receiver that already answers 500.
func TestWebhookDeliveryMetrics(t *testing.T) {
	t.Parallel()

	var receiverFails, degraded atomic.Bool
	cacheDown := errors.New("connection refused")

	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if receiverFails.Load() {
			w.WriteHeader(http.StatusInternalServerError)

			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer receiver.Close()

	// cache is non-critical, so its failure degrades the status to warn
	// instead of failing it; either way the fingerprint changes.
	probe := health.NewWithHealthCheck(func(_ context.Context) map[string]error {
		results := map[string]error{"database": nil, "cache": nil}
		if degraded.Load() {
			results["cache"] = cacheDown
		}

		return results
	},
		health.WithVersion("1.0.0"),
		health.WithCriticalServices("database"),
		health.WithRefreshInterval(100*time.Millisecond),
	)

	s := startDashboardFixture(t, probe,
		dashboard.WithMetrics(true),
		dashboard.WithWebhook(receiver.URL),
	)
	defer s.cleanup()

	// Phase 1: the initial-state announcement fires on Start, but the
	// delivery runs in its own goroutine, so the ok counter must be awaited.
	// The receiver stays healthy until this returns, which places that first
	// delivery on the ok side for certain.
	waitForMetricAtLeast(t, s.mux, `dashboard_webhook_deliveries_total{result="ok"}`, 1)

	// Phase 2: fail the receiver before touching the service state, so the
	// transition announced next cannot reach a healthy receiver. The next
	// probe refresh turns cache from pass to warn, which changes the status
	// and the check fingerprint, so the notifier fires again and the failing
	// receiver yields the error delivery.
	receiverFails.Store(true)
	degraded.Store(true)

	waitForMetricAtLeast(t, s.mux, `dashboard_webhook_deliveries_total{result="error"}`, 1)

	body := doRequest(t, s.mux, "/health/metrics").Body.String()
	for _, want := range []string{
		"# TYPE dashboard_webhook_deliveries_total counter",
		"# TYPE dashboard_webhook_delivery_duration_seconds histogram",
		"dashboard_webhook_delivery_duration_seconds_bucket",
		"dashboard_webhook_delivery_duration_seconds_count",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("scrape missing %q", want)
		}
	}
}

// waitForMetricAtLeast polls the metrics scrape every 50ms until series
// reports at least minimum, and fails the test with the last observed value
// when the 10s deadline passes first. Delivery is asynchronous, so a zero
// counter only means "not yet".
func waitForMetricAtLeast(t *testing.T, handler http.Handler, series string, minimum uint64) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)

	var value string
	for {
		body := doRequest(t, handler, "/health/metrics").Body.String()
		value = metricValue(body, series)

		if count, err := strconv.ParseUint(value, 10, 64); err == nil && count >= minimum {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("%s want >= %d, last scrape value %q", series, minimum, value)
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// metricValue extracts the sample value for an exact metric series line, or
// "" when absent.
func metricValue(scrape, series string) string {
	for line := range strings.SplitSeq(scrape, "\n") {
		if strings.HasPrefix(line, series+" ") {
			fields := strings.Fields(line)

			if len(fields) == 2 {
				return fields[1]
			}
		}
	}

	return ""
}
