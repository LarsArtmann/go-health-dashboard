package dashboard_test

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"
	"time"

	health "github.com/larsartmann/go-health"
	dashboard "github.com/larsartmann/go-health-dashboard"
	"github.com/samber/do/v2"
)

func TestHealthCheck_NotStarted_ReturnsError(t *testing.T) {
	t.Parallel()

	injector := do.New()
	defer injector.Shutdown()

	provideHealthy(injector, "db")
	invoke[*healthyService](t, injector, "db")

	probe := health.New(injector)
	dash := dashboard.New(probe)

	if err := dash.HealthCheck(t.Context()); err == nil {
		t.Fatal("expected error when pusher is not started, got nil")
	}
}

func TestHealthCheck_Started_ReturnsNil(t *testing.T) {
	t.Parallel()

	setup := setupDashboard(t)
	defer setup.cleanup()

	if err := setup.dash.HealthCheck(t.Context()); err != nil {
		t.Fatalf("expected nil after Start, got %v", err)
	}
}

func TestHealthCheck_AfterShutdown_ReturnsError(t *testing.T) {
	t.Parallel()

	setup := setupDashboard(t)
	setup.cleanup()

	if err := setup.dash.HealthCheck(t.Context()); err == nil {
		t.Fatal("expected error after Shutdown, got nil")
	}
}

func TestRegister_HealthCheckViaContainer(t *testing.T) {
	t.Parallel()

	injector := do.New()
	defer injector.Shutdown()

	provideHealthy(injector, "db")
	invoke[*healthyService](t, injector, "db")

	probe := health.New(injector)
	if err := probe.Start(t.Context()); err != nil {
		t.Fatalf("probe.Start: %v", err)
	}
	defer probe.Shutdown()

	dash := dashboard.Register(injector, probe, dashboard.WithTitle("Test"))
	if err := dash.Start(t.Context()); err != nil {
		t.Fatalf("dash.Start: %v", err)
	}

	if err := do.HealthCheck[*dashboard.Dashboard](injector); err != nil {
		t.Fatalf("do.HealthCheck returned error after Start: %v", err)
	}
}

func TestRegister_HealthCheckBeforeStart_ReturnsError(t *testing.T) {
	t.Parallel()

	injector := do.New()
	defer injector.Shutdown()

	provideHealthy(injector, "db")
	invoke[*healthyService](t, injector, "db")

	probe := health.New(injector)
	if err := probe.Start(t.Context()); err != nil {
		t.Fatalf("probe.Start: %v", err)
	}
	defer probe.Shutdown()

	dashboard.Register(injector, probe)
	// Intentionally not calling dash.Start

	if err := do.HealthCheck[*dashboard.Dashboard](injector); err == nil {
		t.Fatal("expected do.HealthCheck to fail when pusher is not started")
	}
}

func TestRegister_ShutdownCascadeStopsPusher(t *testing.T) {
	t.Parallel()

	injector := do.New()

	provideHealthy(injector, "db")
	invoke[*healthyService](t, injector, "db")

	probe := health.New(injector)
	if err := probe.Start(t.Context()); err != nil {
		t.Fatalf("probe.Start: %v", err)
	}

	dash := dashboard.Register(injector, probe)
	if err := dash.Start(t.Context()); err != nil {
		t.Fatalf("dash.Start: %v", err)
	}

	// do.Shutdown should cascade to Dashboard.Shutdown.
	report := injector.Shutdown()
	if !report.Succeed {
		t.Fatalf("injector.Shutdown failed: %v", report)
	}

	// After container shutdown, HealthCheck should fail.
	if err := dash.HealthCheck(t.Context()); err == nil {
		t.Fatal("expected HealthCheck to fail after do.Shutdown cascade")
	}
}

func TestShutdown_IsIdempotent(t *testing.T) {
	t.Parallel()

	setup := setupDashboard(t)
	defer setup.cleanup()

	// Multiple Shutdown calls should not panic.
	setup.dash.Shutdown()
	setup.dash.Shutdown()
}

func TestHealthCheck_WithCancelledContext(t *testing.T) {
	t.Parallel()

	setup := setupDashboard(t)
	defer setup.cleanup()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// HealthCheck should still succeed — it's a fast atomic check,
	// not dependent on context cancellation.
	if err := setup.dash.HealthCheck(ctx); err != nil {
		t.Fatalf("expected nil even with cancelled context, got %v", err)
	}
}

func TestRegister_ReturnsSameInstance(t *testing.T) {
	t.Parallel()

	injector := do.New()
	defer injector.Shutdown()

	provideHealthy(injector, "db")
	invoke[*healthyService](t, injector, "db")

	probe := health.New(injector)
	dash := dashboard.Register(injector, probe)

	resolved, err := do.Invoke[*dashboard.Dashboard](injector)
	if err != nil {
		t.Fatalf("do.Invoke: %v", err)
	}

	if resolved != dash {
		t.Fatal("Register should return the same instance stored in the container")
	}
}

// Ensure errors.Is works on the HealthCheck error for consumers who want to
// distinguish dashboard-push-down from other health check failures.
func TestHealthCheck_ErrorIsDetectable(t *testing.T) {
	t.Parallel()

	injector := do.New()
	defer injector.Shutdown()

	provideHealthy(injector, "db")
	invoke[*healthyService](t, injector, "db")

	probe := health.New(injector)
	dash := dashboard.New(probe)

	err := dash.HealthCheck(t.Context())
	if err == nil {
		t.Fatal("expected error")
	}

	if !errors.Is(err, dashboard.ErrPusherNotActive) {
		t.Fatalf("errors.Is(err, ErrPusherNotActive) = false, want true (err: %v)", err)
	}
}

func TestHealthCheck_NotStarted_ReturnsNotStartedSentinel(t *testing.T) {
	t.Parallel()

	injector := do.New()
	defer injector.Shutdown()

	provideHealthy(injector, "db")
	invoke[*healthyService](t, injector, "db")

	dash := dashboard.New(health.New(injector))

	err := dash.HealthCheck(t.Context())
	if err == nil {
		t.Fatal("expected error before Start, got nil")
	}

	if !errors.Is(err, dashboard.ErrPusherNotStarted) {
		t.Errorf("errors.Is(err, ErrPusherNotStarted) = false, want true (err: %v)", err)
	}

	if errors.Is(err, dashboard.ErrPusherShutDown) {
		t.Errorf("not-started error must not match ErrPusherShutDown (err: %v)", err)
	}
}

func TestHealthCheck_AfterShutdown_ReturnsShutDownSentinel(t *testing.T) {
	t.Parallel()

	setup := setupDashboard(t)
	setup.cleanup()

	err := setup.dash.HealthCheck(t.Context())
	if err == nil {
		t.Fatal("expected error after Shutdown, got nil")
	}

	if !errors.Is(err, dashboard.ErrPusherShutDown) {
		t.Errorf("errors.Is(err, ErrPusherShutDown) = false, want true (err: %v)", err)
	}

	if errors.Is(err, dashboard.ErrPusherNotStarted) {
		t.Errorf("shut-down error must not match ErrPusherNotStarted (err: %v)", err)
	}
}

// BenchmarkHealthCheck measures the do-cascade hot path: every container
// health check calls Dashboard.HealthCheck, so its steady-state cost
// (pusher liveness read + watchdog arithmetic) matters to consumers that
// cascade frequently. The started steady state is the number worth
// tracking; the not-started error path is included for contrast.
func BenchmarkHealthCheck(b *testing.B) {
	injector := do.New()
	defer injector.Shutdown()

	provideHealthy(injector, "db")
	do.MustInvokeNamed[*healthyService](injector, "db")

	probe := health.New(injector, health.WithRefreshInterval(50*time.Millisecond))
	dash := dashboard.New(probe)

	ctx := context.Background()

	if err := probe.Start(ctx); err != nil {
		b.Fatalf("probe start: %v", err)
	}
	defer probe.Shutdown()

	if err := dash.Start(ctx); err != nil {
		b.Fatalf("dash start: %v", err)
	}
	defer dash.Shutdown()

	b.Run("started", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			if err := dash.HealthCheck(ctx); err != nil {
				b.Fatalf("steady-state HealthCheck: %v", err)
			}
		}
	})
}

// pusherLoopStacks returns the full stack dumps of every goroutine whose
// stack mentions (*pusher).start — the failure-path diagnostic for
// TestShutdown_StopsPusherLoopGoroutine, so a red names WHERE the surviving
// loops are stuck instead of just how many.
func pusherLoopStacks() string {
	buf := make([]byte, 1<<20) //nolint:makezero // runtime.Stack writes up to len, never append
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			break
		}
		buf = make([]byte, 2*len(buf)) //nolint:makezero // ditto — grow the stack dump window
	}

	var kept []string
	for goroutine := range strings.SplitSeq(string(buf), "\n\n") {
		if strings.Contains(goroutine, "(*pusher).start") {
			kept = append(kept, goroutine)
		}
	}

	return strings.Join(kept, "\n\n")
}

// TestShutdown_StopsPusherLoopGoroutine pins the issue-#14 fix: Shutdown
// must end the push loop even though the ctx passed to Start stays live.
// The assertion is identity-exact: each cycle waits on the pusher that THIS
// dashboard's Start created (its loopDone channel), so the live loops that
// sibling fixtures churn in parallel are irrelevant. A leaked loop is that
// channel never closing, and the dump from pusherLoopStacks names where it
// is stuck.
func TestShutdown_StopsPusherLoopGoroutine(t *testing.T) {
	t.Parallel()

	setup := setupDashboard(t)
	defer setup.cleanup()

	// 15s, not less: on 2-4 vCPU race-instrumented runners under the full
	// suite's parallel load, loop exit and final scheduling can lag seconds.
	const loopExitDeadline = 15 * time.Second

	const cycles = 8
	for cycle := range cycles {
		if err := setup.dash.Start(t.Context()); err != nil {
			t.Fatalf("cycle %d: dashboard start: %v", cycle, err)
		}

		loopDone := setup.dash.PusherLoopExit()
		if loopDone == nil {
			t.Fatalf("cycle %d: Start stored no pusher", cycle)
		}

		setup.dash.Shutdown()

		select {
		case <-loopDone:
		case <-time.After(loopExitDeadline):
			t.Logf("surviving pusher-loop goroutine stacks (diagnostic):\n%s", pusherLoopStacks())
			t.Fatalf(
				"cycle %d: push loop still running %s after Shutdown (issue #14)",
				cycle,
				loopExitDeadline,
			)
		}
	}
}
