<p align="center"><img src="assets/logo/go-health-dashboard.svg" alt="go-health-dashboard brand mark: a monitor pulse over the pass/warn/fail status badges" width="112" height="112"></p>

# go-health-dashboard

<p align="center">
<a href="https://pkg.go.dev/github.com/larsartmann/go-health-dashboard"><img src="https://pkg.go.dev/badge/github.com/larsartmann/go-health-dashboard.svg" alt="Go Reference"></a>
<a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="License: MIT"></a>
</p>

A real-time health dashboard for [go-health](https://github.com/larsartmann/go-health),
powered by [Datastar](https://data-star.dev) SSE. Drops into your mux with one
call and gives you a live status page with green/yellow/red badges, severity
grouping, and sub-second updates.

![Health dashboard screenshot showing status banner, stat cards, trend sparkline, filter chips, and severity-grouped service tables](docs/screenshot.png)

## What It Does

- **Browser visits `/health`**: sees a rich dashboard with status banners, service
  tables, and badges — updating in real-time via Datastar SSE.
- **Kubelet hits `/readyz`**: gets the JSON readiness response from go-health.
- **Content negotiation on `/health`**: browsers get the HTML dashboard, `Accept: application/json` gets JSON. Kubelet probes (`/readyz`, `/healthz`, `/startupz`) are JSON-only.

## Why a Separate Repo?

go-health is a **single-dependency** library (`samber/do` only). Pulling in templ,
templ-components, go-datastar, and go-sse as transitive dependencies would destroy
that value proposition. The dashboard lives in its own module so consumers who
only want JSON health probes pay zero dependency cost.

## Installation

```sh
go get github.com/larsartmann/go-health-dashboard
```

Or run the federation hub binary straight from the flake:

```sh
nix run github:larsartmann/go-health-dashboard#health-hub
```

## Quick Start

```go
package main

import (
    "context"
    "net/http"
    "time"

    health "github.com/larsartmann/go-health"
    dashboard "github.com/larsartmann/go-health-dashboard"
    "github.com/samber/do/v2"
)

func main() {
    ctx := context.Background()
    injector := do.New()

    // Register your services with samber/do...
    // do.ProvideNamed(injector, "database", NewDatabase)

    probe := health.New(injector,
        health.WithVersion("1.2.3"),
        health.WithCriticalServices("database"),
        health.WithRefreshInterval(2*time.Second),
    )
    _ = probe.Start(ctx)
    defer probe.Shutdown()

    dash := dashboard.New(probe,
        dashboard.WithTitle("My Service"),
    )
    _ = dash.Start(ctx)
    defer dash.Shutdown()

    mux := http.NewServeMux()
    dash.RegisterRoutes(mux)

    http.ListenAndServe(":8080", mux)
}
```

Open `http://localhost:8080/health` in a browser. Done.

Because go-health already requires a samber/do injector, DI-integrated apps
can swap `dashboard.New` + `dash.Shutdown` for one call:

```go
dash := dashboard.Register(injector, probe, dashboard.WithTitle("My Service"))
```

`Register` stores the Dashboard in the injector, so `do.Shutdown(injector)`
and `do.HealthCheck[*Dashboard](injector)` cascade to it automatically.

No samber/do in your app? go-health's `NewWithHealthCheck(fn, opts...)`
builds a probe from a plain function — use it with `dashboard.New` +
`Start`/`Shutdown` as shown above; only `Register` needs an injector.

## Routes

| Path                  | Method | Content-Type                  | What It Does                                                                                                              |
| --------------------- | ------ | ----------------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| `/health`             | GET    | text/html or application/json | HTML dashboard (default) or JSON health response (Accept: application/json). JSON returns 503 when critical services fail |
| `/health/sse`         | GET    | text/event-stream             | SSE endpoint (Datastar patch protocol)                                                                                    |
| `/favicon.svg`        | GET    | image/svg+xml                 | SVG brand mark (embedded favicon; also rendered beside the page title)                                                    |
| `/health/app.css`     | GET    | text/css                      | Embedded precompiled Tailwind stylesheet for the page (skipped when `WithCSSPath` is set or `Routes.CSS` is empty)        |
| `/health/metrics`     | GET    | text/plain                    | Prometheus exposition with latency histogram (only when `WithMetrics(true)`)                                              |
| `/health/trend`       | GET    | application/json              | Status history + transitions (only when `WithTrend`)                                                                      |
| `/health/export`      | GET    | application/json or text/csv  | History export, `?format=csv` or `Accept: text/csv` (only when `WithTrend`)                                               |
| `/health/introspect`  | GET    | application/json              | Resolved configuration as JSON (only when `WithIntrospection()`)                                                          |
| `/health/datastar.js` | GET    | application/javascript        | Embedded Datastar SDK bundle (only when `WithEmbeddedDatastarSDK()`)                                                      |
| `/healthz`            | GET    | application/json              | Liveness probe (always 200, no dependency checks)                                                                         |
| `/readyz`             | GET    | application/json              | Readiness probe (503 when critical services fail)                                                                         |
| `/startupz`           | GET    | application/json              | Startup probe (latched once all critical services pass)                                                                   |

Routes above are the dashboard's own surface. Both shipped binaries add one
route of their own: **`GET /version`** (`{"version":"..."}`, go-health's
`VersionHandler`) answers "which build am I hitting?" without touching the
probe. The example also stamps `WithInstanceID(hostname)`, so the `/health`
JSON attributes responses to the replica that produced them; federation
hubs deliberately don't (per-process scalars would lie about a merged view).

## Options

```go
dash := dashboard.New(probe,
    dashboard.WithTitle("My Service"),                        // Page title
    dashboard.WithPushInterval(5*time.Second),                 // SSE push interval
    dashboard.WithPushMode(dashboard.PushOnChange),            // Only push on change (default)
    // dashboard.WithPushMode(dashboard.PushAlways),            // Push on every tick
    dashboard.WithNonce("abc123"),                             // CSP nonce for script tags
    dashboard.WithNonceExtractor(httputil.NonceFromRequest),   // Per-request nonce (takes precedence; v0.2.0)
    dashboard.WithCSSPath("/static/app.css"),                  // Your own stylesheet (overrides the embedded one)
    dashboard.WithHeartbeatInterval(30*time.Second),           // SSE keepalive interval (default 15s)
    dashboard.WithMaxSSEConnections(100),                      // Max concurrent SSE clients (0 = unlimited)
    dashboard.WithRetryInterval(2*time.Second),                // SSE reconnection delay (browser retry field)
    dashboard.WithTrend(60),                                   // Health trend sparkline (samples retained)
    dashboard.WithHideStatCards(),                             // Hide version/uptime/latency cards
    dashboard.WithHealthyGroupCollapse(8),                     // Collapse healthy group at 8+ rows (default 8)
    // dashboard.WithHealthyGroupExpanded(),                     // Never collapse the healthy group
    dashboard.WithPersistCollapse(),                           // Remember collapse state in localStorage (opt-in)
    dashboard.WithMetrics(true),                               // Prometheus metrics at /health/metrics
    dashboard.WithMiddleware(myAuthMiddleware),                // Protect dashboard routes (see below)
    dashboard.WithShutdownDrain(5*time.Second),                // Wait for SSE clients on Shutdown
    dashboard.WithMaxConnectionLifetime(10*time.Minute),       // Recycle long-lived SSE streams
    dashboard.WithRateLimit(100, time.Minute),                 // ONE shared bucket for all dashboard routes (429 beyond)
    dashboard.WithPerIPRateLimit(30, time.Minute),             // Per-remote-address buckets (fairness for multi-viewer hosts)
    dashboard.WithRequestLogging(slog.Default()),              // One structured line per dashboard request (opt-in)
    dashboard.WithDescription("Status page for My Service"),   // Meta description + Open Graph tags
    dashboard.WithPublicMode(),                                // Anonymize check names/errors in HTML + metrics
    dashboard.WithDatastarSrc("/static/datastar.js"),          // Self-hosted Datastar SDK (CSP 'self')
    dashboard.WithEmbeddedDatastarSDK(),                       // Serve the pinned SDK from /health/datastar.js (script-src 'self')
    dashboard.WithGrouping(dashboard.GroupBySource),           // One card per aggregate source/check prefix (default: severity)
    dashboard.WithPushOnChangeTTL(10),                         // In PushOnChange mode, re-assert unchanged state every 10th tick
    dashboard.WithTimelineMaxAge(24 * time.Hour),              // Hide timeline entries older than 24h
    dashboard.WithIntrospection(),                             // GET /health/introspect: resolved config as JSON
    dashboard.WithCascadeProbeVerdict(),                       // do.HealthCheck cascade also hears the probe's verdict (ADR-0004)
    dashboard.WithBasePath("/admin"),                          // Prefix all routes for sub-path mounting
    dashboard.WithRoutes(dashboard.Routes{
        Dashboard: "/status",
        SSE:       "/status/sse",
        Readiness: "/ready",
        // ...
    }),
)
```

`WithRateLimit` configures **a single shared token bucket** across all
dashboard-owned routes (dashboard HTML, SSE, favicon, metrics, trend,
export) — not one bucket per route. Kubernetes probe endpoints are never
limited. The bucket refills **continuously** (not per-window): bursts up
to the full budget are admitted immediately, then requests pass one at a
time as tokens accrue at budget/window per second — a denied request
consumes nothing. `Retry-After` reports the whole seconds until the next
token (≈ `window/budget` when the bucket is empty: 1s at 100/min, 2s at
30/min).

`WithPerIPRateLimit` gives **each remote address its own bucket** with the
same refill semantics and 429 shape; rejections ride the same
`dashboard_ratelimit_*` metrics family. Addresses are keyed on
`RemoteAddr` only — proxy headers are deliberately ignored (they are
attacker-controlled), so front a reverse-proxy deployment with per-client
fairness at the proxy itself. Idle buckets are swept once the map passes
4096 entries.

`WithRequestLogging` emits one structured `slog` line per dashboard-owned
request (method, path, status, duration, remote address) at Info level.
Opt-in — nil by default logs nothing. Probe endpoints are never logged,
and the line carries only non-identifying wire facts: no query strings,
no headers, no check names.

**Probe-cadence observation (ADR-0003):** wire go-health's evaluation hook
into `Dashboard.Observe` where the probe is built, and trend + evidence
sample at probe cadence instead of push cadence — sub-interval flaps stop
being invisible:

```go
probe := health.NewChecks(checks, health.WithEvaluationHook(dash.Observe))
```

(The probe is usually built before the dashboard; the example shows the
nil-safe forwarding-closure pattern. `/health/trend` and `/health/export`
serve recorded samples even before `Start`.)

## Reading the Dashboard

The page is organized for triage: **failures first, green last**.

- **Status banner** — overall state at a glance: "All Systems Operational",
  "Degraded — Non-Critical Issues", or "Unhealthy — Critical Failures". When
  anything is failing, a **Jump to problems** link scrolls to the first
  non-healthy group.
- **Service tables** — grouped by severity (critical failures, non-critical
  issues, healthy). Card titles carry severity-toned row-count badges
  (amber for warn counts, red for fail). Long check names are
  shortened (`*github.com/org/repo/internal/.../handlers.Handlers` reads as
  `handlers.Handlers`); the full key is in the table cell and on hover.
- **Per-check metadata** — rows answer "how long has it been like this?" and
  "how slow is it?": a `since 14:02:05 UTC (17m)` stamp from the probe's own
  state tracking, plus the execution duration (`42ms`) when your check
  reports timing — no instrumentation required beyond go-health v0.2.0's
  detailed-check sources.
- **Healthy group** — collapsed by default once 8+ services pass
  (`WithHealthyGroupCollapse`); the summary line states the count. An SSE
  patch re-applies the default state; `WithPersistCollapse` lets each
  browser keep its choice.
- **Filter** (self-hosted SDK setups) — type to narrow rows by short or raw
  name, case-insensitive, and use the **All / Problems / Pass** chips to
  narrow by status. A no-match renders an explicit empty-state hint instead
  of a bare blank table.
- **Connection pill** — live / reconnecting / offline, driven by the SSE
  stream's real lifecycle. The stream self-heals across server restarts.
- **Header links** — Export CSV/JSON, trend history, and Prometheus metrics,
  shown only when those endpoints are configured.
- **Updated stamp** — absolute UTC time plus a coarse age; the stamp is the
  time the health state was actually observed.
- **Failure evidence** — a pass badge means "no failure observed", not
  "verified healthy": a check that can never fail looks identical to one
  that just survived a real failure. The strip under the Updated stamp
  reports how many checks have ever deviated from pass since the dashboard
  started ("6 of 60" — or an explicit warning when the answer is zero), and
  each `pass` badge discloses on hover OR keyboard/touch focus whether that
  green is backed by an observed failure (proven greens cite their last
  non-pass; unproven ones wear a dashed outline). Evidence resets on
  restart.

## Protecting the Dashboard

`WithMiddleware` wraps every dashboard-owned route (dashboard HTML, SSE,
favicon, metrics) with your auth middleware — bring your own (Basic Auth,
bearer tokens, sessions) or use your framework's:

```go
func bearerAuth(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        if r.Header.Get("Authorization") != "Bearer "+os.Getenv("DASH_TOKEN") {
            http.Error(w, "unauthorized", http.StatusUnauthorized)
            return
        }
        next.ServeHTTP(w, r)
    })
}

dash := dashboard.New(probe, dashboard.WithMiddleware(bearerAuth))
```

The Kubernetes probe endpoints (`/healthz`, `/readyz`, `/startupz`) are
deliberately NOT wrapped — the kubelet cannot authenticate, and gating them
breaks liveness and readiness gates.

### Native OIDC login (`WithOIDC`)

For a dashboard served from behind TLS on its own hostname, the library
ships a full OpenID Connect login — no reverse-proxy auth chain, no extra
dependencies (stdlib only): authorization code + PKCE S256, id_token
verification via the issuer's JWKS, a userinfo fallback for issuers whose
tokens carry no profile claims, a stateless HMAC-sealed session cookie,
and an optional group gate:

```go
dash := dashboard.New(probe, dashboard.WithOIDC(dashboard.OIDCConfig{
    Issuer:        "https://auth.example.com",
    ClientID:      "health",
    ClientSecret:  "...",                       // confidential client
    RedirectURL:   "https://health.example.com/oidc/callback",
    Group:         "viewers",                   // optional membership gate
    SessionSecret: []byte("32 random bytes"),    // HMAC key, >= 16 bytes
}))
```

Behavior: unauthenticated browser visits redirect to `/oidc/login`
(default route names; configurable); JSON-negotiating requests get a
clean `401 {"error":"unauthenticated"}`; `/oidc/logout` clears the LOCAL
cookie only (the issuer session is never ended — a shared-IdP deployment
keeps its other logins); login failures render a self-contained page
carrying a typed code (`discovery`, `stale`, `exchange`, `token`,
`unverified`, `group`, `config`) stable for monitoring. Kubelet probes
stay public (`WithMiddleware` never wraps them). Call
`dashboard.ValidateOIDC(cfg)` first when reading config from the
environment, so a misconfiguration surfaces as a clean startup error.

## Prometheus Metrics

Enable `WithMetrics(true)` and scrape `/health/metrics` (text exposition
format 0.0.4, zero extra dependencies):

```text
dashboard_health_up 1                           # 1 when overall status is pass
dashboard_health_status 2                       # 2 pass, 1 warn, 0 fail, -1 unknown
dashboard_health_check{check="postgres",status="pass"} 1
dashboard_health_check_last_duration_seconds{check="postgres"} 0.042
dashboard_health_check_last_duration_seconds{check="service_1"} 0.017  # public mode: labels masked
dashboard_health_latency_ms 12                  # last check batch duration
dashboard_health_check_duration_seconds_bucket{le="0.01"} 42
dashboard_health_check_duration_seconds_sum 0.42
dashboard_health_check_duration_seconds_count 96
dashboard_health_shutting_down 0
dashboard_sse_connections 3                     # live dashboard viewers
dashboard_sse_connections_opened_total 41       # accepted since pusher start
dashboard_sse_connections_closed_total 38       # ended; opened − closed = live
dashboard_pusher_active 1                       # SSE pusher goroutine health
dashboard_pusher_last_tick_seconds 0.04         # watchdog: stale past 3x push interval
dashboard_ratelimit_429_total 7                 # WithRateLimit rejections (opt-in)
dashboard_ratelimit_retry_after_seconds_bucket{le="1"} 5
```

The metrics route is middleware-protected when `WithMiddleware` is set.

A Prometheus scrape config matching `deploy/prometheus.yml`:

```yaml
scrape_configs:
  - job_name: go-health-dashboard
    metrics_path: /health/metrics
    scrape_interval: 5s
    static_configs:
      - targets: ["dashboard:8080"]
```

## Health Trend

`WithTrend(n)` retains the last n status samples (one per push interval,
pass=1 / warn=0.5 / fail=0) and renders a sparkline card above the service
tables. The card appears once two samples exist and updates live via the
same SSE stream. Samples record the overall status only — per-check
since/duration facts ride the service tables and `/health/export`, not the
trend series.

## Monitoring Integrations

The dashboard is designed to feed your existing stack — see
[docs/integrations.md](docs/integrations.md) for validated recipes:

- **Prometheus / Grafana / SigNoz**: `WithMetrics(true)` serves
  `/health/metrics`; alert on `dashboard_health_status` (2=pass, 1=warn, 0=fail)
- **Gatus / Uptime Kuma**: point an HTTP monitor at `/readyz` — 200 means
  serving (warn stays 200 by design), 503 means down or draining
- **Webhooks (push)**: `WithWebhook(url)` POSTs a JSON snapshot on every
  transition — for egress-restricted hosts and custom event ingests:

```go
dash := dashboard.New(probe,
    dashboard.WithWebhook("https://ingest.example.com/health-events"),
    dashboard.WithWebhookHeaders(map[string]string{
        "Authorization": "Bearer " + os.Getenv("INGEST_TOKEN"),
    }),
)
```

Receivers can authenticate deliveries instead of trusting the network:
`WithWebhookHMAC(secret)` signs every payload with HMAC-SHA256 over
`<timestamp>.<body>`, delivered as `X-Health-Dashboard-Signature: sha256=<hex>`
plus `X-Health-Dashboard-Timestamp`. Verify by recomputing the HMAC over the
raw body (read it before unmarshalling), comparing with `hmac.Equal`, and
rejecting timestamps outside your replay window.

## Multi-Service Dashboards (aggregate)

One process embedding several logical services? go-health v0.1.0's
`aggregate` package merges N probes into one surface the dashboard renders
natively (checks namespaced `source/check`, worst-of status):

```go
import "github.com/larsartmann/go-health/aggregate"

agg, _ := aggregate.New(
    aggregate.Source{Name: "api", Probe: apiProbe},
    aggregate.Source{Name: "web", Probe: webProbe},
)
dash := dashboard.New(agg) // Prober interface accepts *health.Probe or *aggregate.Aggregate
```

## Federation Hub Binary

Services on different hosts already publish go-health documents? The
`health-hub` binary merges them into one dashboard — no code, just
configuration. Each remote becomes its own card; a dark remote shows up as
a failing `name/reachable` check instead of silently freezing the view.

```bash
# Using Nix (recommended)
nix run .#health-hub

# Manual
go build -o health-hub ./cmd/health-hub
```

NixOS hosts can deploy the hub as a systemd service instead:
`nixosModules.default` exposes `services.health-dashboard` (`enable`,
`package`, `remotes`, `addr`, `trend`, `metrics`, `pushInterval`,
`sseDrain`, `timeout`, `clientTlsCa`, `httpProxy`, and — for a public
hostname — an `oidc` submodule wiring the native login and an optional
egress fence), binds loopback by default, and ships no state — front it
with your own reverse proxy for remote access, or turn `oidc` on.
`metrics` is off by default (opt in to make the hub scrapable at
`/health/metrics`); `pushInterval` (default `2s`) doubles as the remote
polling cadence.

| Variable                                  | Effect                                                                                           |
| ----------------------------------------- | ------------------------------------------------------------------------------------------------ |
| `HEALTH_HUB_REMOTES`                      | Required. `name=url` pairs, e.g. `cv=http://cv:8098/health`                                      |
| `HEALTH_HUB_TIMEOUT=5s`                   | Per-fetch deadline for each remote (default 5s)                                                  |
| `HEALTH_HUB_TREND=1`                      | Trend sparkline + timeline card (off unless set to 1)                                            |
| `HEALTH_HUB_METRICS=1`                    | Prometheus text at `/health/metrics` (off unless set to 1)                                       |
| `HEALTH_HUB_PUSH_INTERVAL=10s`            | SSE push cadence (default 2s; every tick fetches every remote)                                   |
| `HEALTH_HUB_SSE_DRAIN=5s`                 | Graceful SSE drain window on shutdown (default off)                                              |
| `HEALTH_HUB_CLIENT_TLS_CA=/path/ca.pem`   | Trust this CA bundle for remote TLS (validated at startup, fails fast)                           |
| `HEALTH_HUB_HTTP_PROXY=http://proxy:3128` | Route remote fetches through this proxy (absolute http/https URL)                                |
| `PORT=8080`                               | Listen port (default 8080)                                                                       |
| `HEALTH_HUB_ADDR=127.0.0.1:8080`          | Full listen address, overrides `PORT` (e.g. `127.0.0.1:8103`)                                    |
| `HEALTH_HUB_EMBEDDED_SDK=0`               | Embedded Datastar SDK served by the hub itself (default on); `=0` loads it from the jsDelivr CDN |
| `HEALTH_HUB_OIDC_ISSUER`                  | Turns the native OIDC login ON (all five OIDC vars together)                                     |
| `HEALTH_HUB_OIDC_CLIENT_ID`               | Confidential client id at the issuer                                                             |
| `HEALTH_HUB_OIDC_CLIENT_SECRET_FILE`      | Client secret file, read once at startup (fail-fast)                                             |
| `HEALTH_HUB_OIDC_SESSION_SECRET_FILE`     | Cookie HMAC key file (>= 16 bytes), read once at startup                                         |
| `HEALTH_HUB_OIDC_REDIRECT_URL`            | Registered callback (`https://host/oidc/callback`)                                               |
| `HEALTH_HUB_OIDC_GROUP`                   | Optional group gate (id_token/userinfo `groups` claim)                                           |
| `HEALTH_HUB_OIDC_SESSION_TTL=12h`         | Optional session lifetime                                                                        |
| `HEALTH_HUB_OIDC_COOKIE_INSECURE=1`       | Dev only: drop the cookie Secure flag                                                            |

Remote URLs are never logged verbatim (userinfo is redacted), and every
misconfiguration fails fast with the offending entry named.

The hub renders one card per remote (source-grouped mode):

![Federation hub dashboard with one card per remote: a healthy api source and a worker source with a failing queue check](docs/screenshot-grouped.png)

Grouped screenshot captured by `screenshot_test.go`
(`SCREENSHOT_OUTPUT_GROUPED=docs/screenshot-grouped.png`, or
`bash scripts/capture-screenshots.sh grouped`). The same view is available
in-process with `dashboard.WithGrouping(dashboard.GroupBySource)`.

### One Read Per Render (`ViewReader`)

A federated probe is merge-on-read: every `CachedResponse()` is one HTTP
fetch per remote. Source-grouped rendering also asks for each source's
roll-up (`SourceStatuses()`), which is a second fetch pass. The dashboard
takes whichever the probe offers:

| Probe implements                                         | Reads per render | Consistency                                    |
| -------------------------------------------------------- | ---------------- | ---------------------------------------------- |
| `ReadView() (health.Response, map[string]health.Status)` | one pass         | rows and source verdicts from the same instant |
| `CachedResponse()` + `SourceStatuses()` only             | two passes       | rows from pass one, verdicts from pass two     |

The second row can show a card whose verdict contradicts its own rows (a
remote that flipped between the passes). Probes offering `ReadView` halve
the remote fetches and remove that window. Nothing to configure: the
capability is detected at construction and the two-read path is the
fallback, so older go-health releases keep working unchanged. JSON, metrics
and export still read the response alone; they render no source verdicts.

## How Real-Time Works

The dashboard uses [Datastar](https://data-star.dev) for real-time DOM updates:

1. The HTML page loads the Datastar SDK via a `<script>` tag
2. A `datastar.LiveRegion` div wraps the health content with `data-init="@get('/health/sse')"`
3. The Datastar SDK opens an SSE connection to `/health/sse`
4. A background pusher goroutine reads `probe.CachedResponse()` at the configured interval
5. On each update, the pusher renders the content as a Datastar element patch and broadcasts it
6. The Datastar SDK applies the patch, replacing the inner HTML of the LiveRegion

By default, `PushOnChange` mode only sends updates when the health status actually changes — minimizing SSE traffic for NOC monitors that stay connected for long periods.

The `Updated <time>` stamp in the page header shows the **observation time of
the last trend sample** (not the render time) when `WithTrend` is enabled, so
the page never looks fresher than the underlying data.

`dash.HealthCheck(ctx)` powers samber/do health cascades and returns a small
sentinel family you can branch on:

```go
if err := dash.HealthCheck(ctx); err != nil {
    switch {
    case errors.Is(err, dashboard.ErrPusherNotStarted): // Start never called
    case errors.Is(err, dashboard.ErrPusherShutDown):   // Shutdown called
    case errors.Is(err, dashboard.ErrPusherStale):      // push loop wedged
    }
}
```

## Build

**Requires `GOEXPERIMENT=jsonv2`** (the go-sse dependency uses `encoding/json/v2`).

```bash
# Using Nix (recommended)
nix run .#build
nix run .#test
nix run .#lint

# Manual
GOEXPERIMENT=jsonv2 go build ./...
GOEXPERIMENT=jsonv2 go test ./...
```

The headless-browser tests (runtime CSP verification, screenshot capture)
skip automatically when no Chrome/Chromium is available. Point them at one
with `GO_HEALTH_DASHBOARD_CHROME=/path/to/chromium`.

## Run the Example

The demo server exposes every feature behind environment toggles:

```bash
GOEXPERIMENT=jsonv2 DEMO_TREND=1 DEMO_METRICS=1 DEMO_AUTH=my-token DEMO_RATELIMIT=30/1m DEMO_DRAIN=5s go run ./example
# Open http://localhost:8080/health (bearer token: my-token)
```

All toggles are optional — plain `go run ./example` works too.

| Variable                 | Effect                                                               |
| ------------------------ | -------------------------------------------------------------------- |
| `DEMO_TREND=1`           | Health trend sparkline (`WithTrend`)                                 |
| `DEMO_METRICS=1`         | Prometheus endpoint at `/health/metrics` (`WithMetrics`)             |
| `DEMO_AUTH=<token>`      | Bearer-token middleware on dashboard routes (`WithMiddleware`)       |
| `DEMO_RATELIMIT=n/w`     | Token-bucket rate limit, e.g. `30/1m` (`WithRateLimit`)              |
| `DEMO_DRAIN=5s`          | Graceful SSE drain window on shutdown (`WithShutdownDrain`)          |
| `DEMO_PUBLIC=1`          | Public mode — anonymized check names (`WithPublicMode`)              |
| `DEMO_BASE_PATH=/status` | Mount the dashboard under `/status` (`WithBasePath`)                 |
| `DEMO_COLLAPSE=<n>`      | Collapse healthy group at n rows (`WithHealthyGroupCollapse`)        |
| `DEMO_PERSIST=1`         | Persist collapse state (`WithPersistCollapse`)                       |
| `DEMO_EMBEDDED_SDK=1`    | Serve the SDK from `/health/datastar.js` (`WithEmbeddedDatastarSDK`) |
| `DEMO_GROUPING=source`   | Source-grouped cards for aggregates (`WithGrouping`)                 |
| `DEMO_AGGREGATE=1`       | Two-probe go-health aggregate demo (`aggregate.New`)                 |
| `DEMO_DETAILED=1`        | `NewWithDetailedCheck` source with self-timed mock deps              |
| `DEMO_WEBHOOK=<url>`     | POST transitions to a validated receiver (`WithWebhook`)             |
| `PORT`                   | Listen port (default 8080)                                           |

The example includes mock services: one always healthy, one flapping (alternates
pass/fail every 15s), and one always failing. Watch the dashboard update live.

## Status Mapping

| go-health Status | Badge Color      | Alert Banner                     |
| ---------------- | ---------------- | -------------------------------- |
| `pass`           | Green (success)  | "All Systems Operational"        |
| `warn`           | Yellow (warning) | "Degraded — Non-Critical Issues" |
| `fail`           | Red (error)      | "Unhealthy — Critical Failures"  |

## Dependencies

| Dependency                                                          | Purpose                                          |
| ------------------------------------------------------------------- | ------------------------------------------------ |
| [go-health](https://github.com/larsartmann/go-health)               | Health-check Response, Probe, CachedResponse     |
| [templ-components](https://github.com/larsartmann/templ-components) | LiveRegion, SDKScript, Alert, Table, Badge, Card |
| [go-datastar](https://github.com/larsartmann/go-datastar)           | Datastar SSE patch protocol (ElementsFromTempl)  |
| [go-sse](https://github.com/larsartmann/go-sse)                     | SSE transport (Broadcaster, Stream)              |

Tested version matrix (`go.mod` is the live source of truth):

| Dependency       | Version | Note                                                                                                                                                              |
| ---------------- | ------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| go-health        | v0.11.0 | aggregate needs v0.1.0+; per-check metadata v0.2.0+; federation, `SourceStatuses`, `StatusOff`, `StatusSince` all in; `ReadView` (one-pass render) needs v0.11.0+ |
| templ-components | v1.28.0 | pinned — CI guard + browser-suite re-audit on bumps; paired with templ ≥ v0.3.1118 (generator + runtime)                                                          |
| go-datastar      | v0.7.0  | audited SDK bundle; needs CSP `unsafe-eval` (`static` v0.8.0 for embedded serving)                                                                                |
| go-sse           | v0.7.0  | requires `GOEXPERIMENT=jsonv2`                                                                                                                                    |

## Upgrading

- **To v0.15.0:** the zero-config page no longer loads Tailwind from the
  Play CDN: the library embeds a precompiled Tailwind v4 stylesheet and
  serves it at `Routes.CSS` (default `/health/app.css`), honored by
  `WithRoutes`, `WithBasePath` and `RegisterRoutes`; `WithCSSPath` still
  replaces it with a consumer-compiled stylesheet. If you compile your own
  stylesheet from templ-components classes, rebuild it against
  templ-components v1.28.0 (the class surface moved), which pairs with templ
  v0.3.1118 in go.mod and in the generator (`go tool templ generate`); the UI
  dependency set moved to go-datastar v0.7.0 (static v0.8.0). Behavior is
  otherwise unchanged (the golden drift is whitespace only).
- **To v0.10.0:** display-only and opt-in. The dashboard renders the serving
  replica's instance ID when go-health's `WithInstanceID` is set (public
  mode drops the card); `Routes.Healthz` can opt into go-health's
  combined-traffic handler; `/health` and `/health/export` JSON now marshal
  deterministically (byte-stable scrapes). Requires go >= 1.27.1 (go-health
  v0.4.0's module-graph floor).
- **To v0.9.0:** display-only. Check rows gained per-check state metadata
  ("since <time> (<age>) · <duration>") when check sources report it
  (needs go-health v0.2.0); the JSON and webhook wire contracts are
  untouched.
- **To v0.7.0:** `WithBasePath` no longer mutates routes at option-run
  time — the prefix is applied once after all options run. Code that
  relied on `WithRoutes` after `WithBasePath` silently dropping the
  prefix (a footgun) will now see the prefixed routes. The pusher
  fingerprint values also changed (sorted, length-prefixed fields), so
  `PushOnChange` re-announces the current state once after upgrading.
- **Stability:** the exported API is 0.x and may still evolve; see
  [ROADMAP.md](ROADMAP.md) "v1.0 Criteria" for what a 1.0 freeze means.
  Within 0.x, the push fingerprint format (the sorted, length-prefixed
  `name/status/error` serialization behind `PushOnChange` and webhook
  dedup) is pinned byte-exactly by golden vectors: any change to it ships
  as a documented, minor-version-bumped breaking change with a one-time
  re-announce after upgrade — never as a silent refactor.

## Compatibility Policy

The module is 0.x and ships under [Semver](https://semver.org) with these
standing promises:

- **Patch releases (`0.x.Z`) never break.** They carry fixes, docs, and
  tooling only. Wire contracts are pinned by golden/stability tests
  (the `/health` JSON shape, export shape, webhook payload, metric names,
  and the push fingerprint format), so a patch cannot silently change what
  consumers parse.
- **Minor releases (`0.x.0`) may carry breaking changes, but never
  silently.** Every behavior or format change ships with a CHANGELOG
  "Compatibility" note (the v0.7.0 `WithBasePath` precedent) describing
  what changed, who is affected, and how to migrate. Format changes also
  update their golden vectors in the same change — the fingerprint contract
  is the worked example.
- **Deprecation runs one full minor ahead of removal.** An option,
  endpoint, or behavior marked deprecated keeps working for at least one
  minor release with a deprecation notice in its doc comment and the
  CHANGELOG; removal happens no earlier than the next minor after that.
- **Support line: latest minor only.** Bug and security fixes target the
  latest minor; see [SECURITY.md](SECURITY.md) for reporting and supported
  versions. Once a 1.x line exists, it receives fixes per that policy.
- **v1.0 is a freeze, not a number.** After v1.0, breaking changes require
  a major version; the [ROADMAP](ROADMAP.md) "v1.0 Criteria" section owns
  the readiness checklist.

## Dark Mode

The dashboard respects the user's OS dark-mode preference and includes a
toggle button for manual switching. The preference is persisted in
`localStorage`.

![Health dashboard in dark mode showing the same layout with a dark theme](docs/screenshot-dark.png)

Dark screenshot captured by `screenshot_dark_test.go` (`SCREENSHOT_OUTPUT_DARK=docs/screenshot-dark.png`).

### Screenshot freshness

The captures show the full state spectrum on purpose: `pass`, `warn`
(`memory-pressure` from go-health's `checks` battery, reporting its real
live heap number), `fail` (degraded capture), and `off` (`analytics`, the
deliberately-unconfigured row carrying its enable recipe). The memory
warning's byte count and every timestamp are live data — captures differ
between runs, which is the point: the demo measures, it does not
fabricate.

There is no CI freshness gate on the PNGs — a byte-level golden would
break on every timestamp tick. Instead the capture fixture lives next to
the test that produces it (`screenshot_test.go`), and UI-affecting changes
should regenerate the captures in the same change
(`SCREENSHOT_OUTPUT=... go test -run TestCaptureREADME_Screenshot`). The
browser suite pins the rendered contract (badges, groups, counts) that
the pictures illustrate.

## Failure State

With a critical service down, the banner leads with the failure, a
jump-to-problems link skips past the healthy bulk, and the Critical
Failures card sorts to the top:

![Health dashboard with a critical service failing: red status banner, jump-to-problems link, and a Critical Failures card](docs/screenshot-degraded.png)

Degraded screenshot captured by `screenshot_test.go`
(`SCREENSHOT_OUTPUT_DEGRADED=docs/screenshot-degraded.png`).

## Content-Security-Policy

The served HTML is CSP-clean: every inline script carries the configured
nonce, and there are no `<style>` blocks or inline `style=` attributes. The
page needs **no `style-src 'unsafe-inline'`** — it links a same-origin
stylesheet, never the Tailwind Play CDN — verified at runtime by a
headless-Chromium test under a strict policy.

The Datastar SDK compiles its `data-*` expressions with the `Function`
constructor, so `script-src` needs `'unsafe-eval'` alongside the nonce.
Rather than hand-rolling the header, use the built-in helper, which returns
the exact policy the runtime test verifies:

```go
mux.Handle("GET /health", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
    w.Header().Set("Content-Security-Policy", dashboard.RecommendedCSP(nonce))
    dash.Handler().ServeHTTP(w, r)
}))
```

which produces:

```text
default-src 'self';
script-src 'self' 'nonce-<nonce>' 'unsafe-eval';
style-src 'self';
connect-src 'self';
img-src 'self' data:;
object-src 'none';
base-uri 'self';
```

The stylesheet is the library's own: the binary embeds a precompiled Tailwind
v4 stylesheet (every class the page and its SSE patches can render) and
serves it itself at `Routes.CSS` (default `/health/app.css`; `RegisterRoutes`
wires it, `WithBasePath`/`WithRoutes` move it, an empty route removes the
link). Nothing is fetched from a third party. `WithCSSPath` replaces it with
a stylesheet you compile and host yourself.

### The two integration failure signatures

**Unstyled page (all or parts).** Zero-config, the dashboard serves its own
embedded stylesheet at `Routes.CSS` — it is registered by `RegisterRoutes`,
so registering only `Handler()` leaves the page without it. With
`WithCSSPath` the stylesheet is yours: the dashboard emits Tailwind utility
classes only, and Tailwind scans YOUR sources, not the module cache — expose the class strings with an `@source` directive pointing at a
templ-components sibling checkout, a vendored copy, or a class manifest
copied from the module (the `dnsblockd` `library-classes.txt` pattern), then
run `tc doctor` (templ-components' CLI) to diagnose the pipeline. If the
page renders but badges, alerts, or cards have no background, the compiled
CSS predates the classes the module now emits.

**CSP console errors, no live updates.** The Datastar SDK compiles its
`data-*` expressions with the `Function` constructor. Under a policy without
`'unsafe-eval'` it throws `Error: GenerateExpression` on init and the SSE
connection never opens — the page renders, then never updates. The nonce
must also reach the dashboard's scripts: without `WithNonce`/
`WithNonceExtractor`, the fixed construction-time nonce will not match a
per-request policy header and the browser blocks every dashboard script.
Mount `RecommendedCSP` on the dashboard routes. To harden further,
`RecommendedCSPStrict(nonce)` additionally pins `frame-ancestors`,
`form-action`, and `base-uri` to `'none'` — the variant `go-taskqueue`
used to patch by hand (first header wins, so strip-and-reappend rather
than add a second header).

**Dependency-graph drift.** Go's minimal-version selection takes the
HIGHEST templ-components your build requires — if another dependency of
yours needs a newer version than the dashboard pins, you get the newer one,
and its rendered class strings may differ (v1.26.0 renamed the warning
palette yellow → amber). After any dependency bump, recompile your CSS;
this repo's release notes call out rendered drift.

## Security

See [SECURITY.md](SECURITY.md) for how to report vulnerabilities and
which versions receive fixes.

## License

MIT
