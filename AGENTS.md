# AGENTS.md — go-health-dashboard

Real-time health dashboard that composes [go-health](https://github.com/larsartmann/go-health) (health-checking SDK), [templ-components](https://github.com/larsartmann/templ-components) (UI rendering), [go-datastar](https://github.com/larsartmann/go-datastar) (Datastar SSE patch protocol), and [go-sse](https://github.com/larsartmann/go-sse) (SSE transport). The dashboard lives at a dedicated route (`/health`) and uses Datastar SSE for real-time updates. `/health` serves HTML by default but returns JSON when the client sends `Accept: application/json`. Kubernetes probe endpoints (`/healthz`, `/readyz`, `/startupz`) are JSON-only.

**Module**: `github.com/larsartmann/go-health-dashboard` · **Package**: `dashboard` · **Go**: 1.27 (go.mod floor) · **Status**: v0.15.0

---

## Commands

| Command               | Purpose                          |
| --------------------- | -------------------------------- |
| `nix run .#build`     | Run templ generate + go build    |
| `nix run .#test`      | Run templ generate + all tests   |
| `nix run .#test-race` | Tests with race detector         |
| `nix run .#lint`      | Run golangci-lint                |
| `nix run .#vet`       | Run go vet                       |
| `nix run .#coverage`  | Test coverage report             |
| `nix run .#vulncheck` | Run govulncheck                  |
| `nix run .#generate`  | Run templ generate + go mod tidy |
| `nix run .#example`   | Run example demo server          |
| `nix fmt`             | Format code (gofumpt, goimports) |
| `nix flake check`     | Validate flake + formatting      |

**CRITICAL**: All Go commands require `GOEXPERIMENT=jsonv2` (go-sse dependency uses `encoding/json/v2`). The flake.nix devShell sets this automatically along with `GOWORK=off`.

Uses `flake.nix` with `flake-parts` + `treefmt-nix`.

---

## Architecture

Single-package library (`dashboard`) with these source files:

```text
doc.go           — Package doc comment
status.go        — Status mapping (health.Status → BadgeType, FeedbackType, text), viewModel, checkRow, checkGroup, groupChecks, rowsToTableRows, fingerprintChecks, statusValue
routes.go        — Routes struct (Dashboard, SSE, Favicon, Liveness, Readiness, Startup, Metrics), DefaultRoutes()
dashboard.go     — Dashboard struct, Version const, Prober interface, New(), resolvePushInterval, Start(), Shutdown(), error sentinels (ErrPusherNotActive/NotStarted/ShutDown/Stale), HealthCheck()
options.go       — Config, Option type, all With* option functions, default constants
handlers.go      — Handler() (HTML/JSON content negotiation; HTML render is buffered and written once — full page or clean 500, never torn HTML), wantsJSON, serveJSON, SSEHandler(), SubscriberCount(), buildData, RegisterRoutes(mux), wrap()
history.go       — sample, historyBuffer ring buffer, statusTransition, populateHistory (trend values + timeline + Updated stamp)
evidence.go      — evidenceLog/evidenceSummary: per-check non-pass observations, truth-strip + badge-tooltip text builders, populateEvidence
di.go            — Register(injector, probe, opts...) for samber/do container integration
pusher.go        — pusher struct (with atomic connection counter), PushMode enum, start goroutine, broadcast, shouldBroadcast (change detection), renderPatch, sseHandler
webhook.go       — webhookNotifier: change-only JSON transition pushes (WithWebhook), public-mode masking, bounded in-flight goroutines
changedetector.go — changeDetector: the shared status+fingerprint transition rule behind both the pusher's shouldBroadcast and the webhook's change-only fires (first observation always counts as a change)
metrics.go       — Hand-rolled Prometheus text exposition 0.0.4 (WithMetrics), latency histogram, label escaping, deterministic sorted output
trend.go         — TrendHandler (/health/trend: samples + transitions JSON) and ExportHandler (/health/export: JSON/CSV); shared jsonSamples/jsonTransitions wire mapping and the not-started vs not-enabled 503s
csp.go           — RecommendedCSP(nonce) + RecommendedCSPStrict(nonce): the verified strict CSP policy and its hardened embedder variant (no unsafe-inline; unsafe-eval for the Datastar SDK; strict adds frame-ancestors/form-action/base-uri 'none')
ratelimit.go     — Hand-rolled token bucket for WithRateLimit (429 + Retry-After; probes exempt)
introspect.go    — IntrospectionHandler (WithIntrospection): resolved configuration as JSON, metadata-only
favicon.go       — Embedded SVG brand mark (favicon variant) + FaviconHandler()
staticcss.go     — Embedded precompiled Tailwind stylesheet + StylesheetHandler() (served at Routes.CSS; zero-config replacement for the Tailwind Play CDN)
assets/css/      — dashboard.css (generated, committed) + dashboard.in.css (its input); rebuilt by `nix run .#css` / `scripts/build-css.sh`
staticasset.go   — staticAsset: ETag (SHA-256) + If-None-Match/304 service for the embedded SDK, favicon, and stylesheet
assets/logo/     — Canonical brand assets (go-health-dashboard.svg full mark,
                   favicon.svg simplified variant); flake `passthru.brandAssets`
oidc.go          — Native OIDC login (WithOIDC/ValidateOIDC): the middleware flow (login/callback/logout, discovery + JWKS caches, token exchange, userinfo fallback, session gate)
oidc_jwt.go      — id_token verification (RS256 via JWKS), claim contract (iss/aud/exp/nonce), oidcClaims + mergeClaims, JWK-to-RSA-key decoding
oidc_session.go  — OIDC cookie machinery: HMAC-sealed attempt/session payloads (oidcLogin seal/unseal), random tokens, S256 challenge, the typed error page
view.templ       — View (full page with Datastar SDK + LiveRegion + dark mode toggle), dashboardHead, dashboardContent (alert + trend/timeline grid + check groups), PageHeader/stat cards (outside the SSE patch region), endpoint links, EmptyState
page_scripts.templ — page scripts (connection pill, collapse persistence, theme toggle) + pill markup, split per ADR-0001
view_templ.go    — Generated by templ generate
cmd/health-hub/  — Federation hub binary (health-hub): env-configured remotes → federation.Prober → dashboard; exact-root (/) 307-redirects to the dashboard while unknown paths keep 404ing; flake packages.health-hub; `nix/nixos-module.nix` exposes `flake.nixosModules.default` (systemd service wrapping the hub: enable/package/remotes/addr/trend/metrics/pushInterval/sseDrain/timeout/clientTlsCa/httpProxy/oidc; added `d15fcb6`, runtime options 2026-12-02 — boot-verification still pending, TODO_LIST)
internal/env/    — GetOrDefault shared by the runnable demos (example + cmd/health-hub); library API untouched — env helpers stay out of the public surface
```

Test files: notable ones are `browser_test.go`
(chromedp runtime CSP, serialized Chrome launches), `integration_test.go`
(`Prober` interface + go-health `aggregate` end-to-end), `screenshot_test.go` /
`screenshot_dark_test.go` (env-guarded README captures), `fuzz_test.go`,
`evidence_test.go` + `evidence_integration_test.go`, `history_test.go`
(internal `dashboard` package), `scripts_gate_test.go` (go-tooling gate +
reachability contract), `browser_collapse_test.go` (per-key collapse),
`hardening_test.go` / `watchdog_test.go`
(SSE drain, lifetime, rate limit, watchdog), `csp_policy_test.go`,
`publicmode_test.go`, `trend_endpoints_test.go`, `metrics_bench_test.go`,
plus the standard per-file suites.

### Key Design Decisions

Recorded ADRs: `docs/adr/0001-dashboard-file-split.md` (options/handlers/history
layout), `docs/adr/0002-error-sentinel-family.md` (pusher-state sentinels),
`docs/adr/0003-evaluation-sink.md` (probe-cadence `Observe` seam),
`docs/adr/0004-cascade-verdict.md` (`WithCascadeProbeVerdict`),
`docs/adr/0005-watchdog-staleness-floor.md` (`pusherStaleFloor`, 1s),
`docs/adr/0006-statcard-tone-system.md` (blue/purple stat-card tones), and
`docs/adr/0007-generator-owned-templ-output.md` (`*_templ.go` is never
formatted after generation).

- **Prober interface on the consumer side** — `dashboard.New` takes a narrow `Prober`
  interface (`CachedResponse`, `RefreshInterval`, the three handler getters), not
  `*health.Probe`. Structural typing keeps every existing caller compiling, and
  go-health v0.1.0's `aggregate.Aggregate` satisfies it, so one dashboard renders N
  in-process probes (namespaced `source/check` keys, worst-of status) with zero
  dashboard knowledge of the aggregate type.
- **Webhooks are change-only and best-effort** — fire on status/fingerprint change, independent of PushMode; initial state announced on Start. One goroutine per fire, 10s timeout, bounded in-flight, no retries, no logging (the URL may embed a secret). Receivers own thresholds and dedup Opt-in HMAC (2026-11-05): `WithWebhookHMAC(secret)` signs the payload with HMAC-SHA256 over `<timestamp>.<body>` (headers `X-Health-Dashboard-Signature: sha256=<hex>` + `X-Health-Dashboard-Timestamp`, unix seconds); stdlib-only (crypto/hmac, crypto/sha256, encoding/hex), empty secret = unsigned, custom `WebhookHeaders` still apply and are never overwritten by the signature pair.
- **SSE-first, Datastar-powered** — the Datastar SDK handles connections, reconnection, and DOM patching client-side; `datastar.LiveRegion` wraps the health content with `data-init="@get('/health/sse')"` and `Retry: RetryAlways` (the SDK treats a clean stream EOF — exactly what a graceful restart produces — as a completed request and never reconnects under the default retry mode, leaving browsers stale until reload; verified empirically and documented in templ-components/datastar `retry.go`).
- **Content negotiation on `/health`** — HTML by default; `Accept: application/json` returns the full health response (200 pass/warn, 503 fail). Kubelet probes (`/healthz`, `/readyz`, `/startupz`) are JSON-only.
- **Status mapping: direct constants** — go-health uses `pass`/`warn`/`fail`. We map directly to `BadgeType` constants and `FeedbackType` constants (not the deprecated `AlertType` alias).
- **Broadcaster fan-out (internal)** — one pusher goroutine renders patches and broadcasts to N SSE clients via `sse.Broadcaster[sse.Event]`; an implementation detail.
- **PushOnChange default** — broadcast only on overall-status or check-result change; `fingerprintChecks` with sorted keys, length-prefixed fields for determinism. The fingerprint deliberately hashes only name/status/error: per-check duration (go-health v0.2.0) changes every tick and would turn PushOnChange into a broadcast storm, and `Check.Since` never changes without an accompanying name/status change, so nothing observable is missed. The format is a pinned contract (2026-11-05): byte-exact golden vectors in `TestFingerprintChecks_GoldenVectors`; changing it is a breaking change requiring a CHANGELOG note + minor bump (resolves the old row-46 versioning question — no separate decision needed).
- **CachedResponse for zero-cost reads** — Dashboard reads `probe.CachedResponse()` which reads the atomic `p.latest` pointer. Lock-free.
- **No HTMX loaded** — `layout.Base` is called with `HTMXVersion: ""` to disable HTMX injection. Datastar handles all real-time.
- **`atomic.Pointer[pusher]` for safe concurrent access** — The `Dashboard.push` field is an `atomic.Pointer[pusher]`, not a bare `*pusher`. `Start()` calls `Store(p)`, `Shutdown()` calls `Swap(nil)`, and `sseHandler()` calls `Load()`. This prevents the data race that would occur when `Shutdown()` nils the pointer while `sseHandler()` reads it.
- **SSE hardening options are all opt-in** — `WithShutdownDrain` (Swap
  pusher to nil first so new conns 503, bounded wait, then broadcaster
  close), `WithMaxConnectionLifetime` (server-side close; browser
  reconnects), `WithRateLimit` (hand-rolled token bucket in
  `ratelimit.go`; golang.org/x/time/rate deliberately not used — zero
  runtime deps), and the pusher watchdog in `HealthCheck` (`ErrPusherStale`
  after 3 silent intervals, floored at `pusherStaleFloor` (1s) so fast
  probe-derived cadences can't false-positive under scheduler load;
  report-only, never restarts). The floor is pinned by
  `TestHealthCheck_WatchdogFloorProtectsFastPushers` (hand-wired
  never-started pusher, so no live loop races the backdated stamp;
  mutation-checked: deleting the floor fails with "stale after 60ms") and
  its rationale is ADR-0005.
- **History samples carry timestamps** — `sample{At,Value,Status}` in the ring powers `/health/trend`, `/health/export` (JSON/CSV), the timeline card, and the `Updated` stamp; transitions derived on demand.
- **Pusher-down errors are a sentinel family** — `ErrPusherNotStarted`
  and `ErrPusherShutDown` both wrap `ErrPusherNotActive`; `errors.Is`
  against the parent keeps working. The distinction comes from a
  `started atomic.Bool` on Dashboard (both states have a nil pusher
  pointer, so the pointer alone can't tell them apart).
- **Public mode anonymizes presentation only** — `WithPublicMode` masks
  check names/errors in the HTML and metrics labels; the `/health` JSON
  response and kubelet probes intentionally stay verbatim.
- **Connection pill hides via the hidden CLASS, not the attribute** — Tailwind display utilities (`inline-flex`) are author-level declarations that beat the UA stylesheet's `[hidden]` rule, so the attribute-hidden pill spans rendered all three states at once (issue #31; masked locally because `browserStaticCSS` carried a compensating `[hidden] { display: none !important; }` rule that production compiled CSS does not — removed 2026-11-11 so the harness is production-honest). `setPillState` toggles the hidden/inline-flex class pair (the row filter's `data-class:hidden` doctrine) and keeps the `hidden` attribute in sync as the semantic marker + the cqrs-htmx e2e attribute state-machine contract; `TestBrowser_ConnectionPill` fails with "multiple:…" when more than one state is computed-visible; the earlier "on Chromium 157 the OLD markup renders correctly" reading was the harness compensating rule masking (not a UA change — SOURCED 2026-11-12: the spec's `[hidden]` rule is plain `display: none`, never `!important` (WebKit bug 152883 rejected that), and Chromium's html.css has no `[hidden]` selector at all, so author display utilities beat the bare attribute in EVERY engine/version; #31 carries the correction comment), and the version-independent guard is the unit-level markup/state test, which mutation-checks the class pair. Elements that must hide carry the hidden class; never rely on the bare attribute under a display utility.
- **SSE connection limit** — When `WithMaxSSEConnections(n)` is set, the pusher tracks active connections via `atomic.Int64` and returns HTTP 503 when the limit is exceeded. Default is 0 (unlimited).
- **Dark mode toggle** — The dashboard header includes a `layout.ThemeToggle` button that toggles the `dark` class on `<html>`. The preference is persisted in `localStorage` and respects the OS `prefers-color-scheme` on first visit.
- **Per-request nonce extraction** — `WithNonceExtractor(func(*http.Request) string)` computes the CSP nonce per request; it takes precedence over `WithNonce` and falls back to it when returning empty. SSE patches don't use nonces (pure inner-HTML replacements). A non-empty nonce is also stamped as `data-nonce` on the `<html>` root (`rootNonceAttrs` in status.go → `layout.PageProps.HTMLDataAttrs`; issue #23): the Datastar SDK reads the page nonce from the root to evaluate expressions without the `new Function` path under a strict CSP. Empty nonce = nil attrs = byte-identical page (pinned by `TestCSP_NonceStampedOnHTMLRoot`/`TestCSP_NoNonceOmitsRootDataAttrs`). Note: importing `github.com/a-h/templ` inside a `.templ` file trips the templ LSP — attribute-set helpers live in Go files instead.
- **No httputil dependency** — the dashboard accepts nonce _values_, not nonce _infrastructure_; consumers wire their own middleware (e.g. pass `httputil.NonceFromRequest`) and the library stays decoupled.
- **One brand mark, served everywhere (2026-11-29)** — the project has its
  own logo (`assets/logo/go-health-dashboard.svg`: emerald app tile, monitor
  pulse, the pass/warn/fail badge trio). Three surfaces consume it: the
  embedded `/favicon.svg` (a SIMPLIFIED variant — the badges and thin strokes
  blur below 24px), the page `<h1>` (an `<img>` whose src IS
  `viewModel.FaviconURL`, so `WithBasePath`/`WithRoutes` move it with the
  route; empty favicon route = plain title, no broken image; decorative
  `alt=""` + `aria-hidden` because the title text carries the name), and
  downstream tile packs via the flake's `passthru.brandAssets`
  (SystemNix's PapDashboard services tab; the asset rides the same flake rev
  as the deployed hub binary, timesheets doctrine). `TestBrandAssetsSync`
  pins the embedded favicon to the canonical asset (a Go binary cannot embed
  across the package-dir boundary, so the copy is committed) and
  `TestBrandAssetsSelfContained` forbids `currentColor`/`var(--…)` in any
  asset — both are served STANDALONE, outside the dashboard's DOM, where
  those resolve to the UA default (the old Lucide heart favicon carried
  `currentColor`). Goldens pin the header markup (the golden view model
  sets FaviconURL).
- **CSP-clean render output** — every inline `<script>` carries the nonce (`TestRender_AllScriptsCarryNonce`); zero `<style>` blocks or `style=` attributes (`TestRender_NoInlineStyles`), so `/health` needs no `style-src 'unsafe-inline'`.
- **Single source of truth for routes** — `RegisterRoutes(mux)` reads `Config.Routes` (set via `WithRoutes`/`WithBasePath`/defaults), so the HTML-referenced SSE URL always matches the registered handler.
- **WithMiddleware protects dashboard-owned routes only** — wraps `/health`, `/health/sse`, `/favicon.svg`, and metrics; kubelet probes stay unwrapped (the kubelet cannot authenticate; gating breaks liveness/readiness). Middleware function in, same philosophy as nonce handling.
- **Prometheus metrics are hand-rolled and opt-in** — `WithMetrics(true)` + `Routes.Metrics` (default `/health/metrics`, empty = disabled). Text exposition 0.0.4 written directly (no client_golang); deterministic sorted output with escaped label values; `WithBasePath` prefixes a non-empty Metrics route only.
- **Trend sparkline rides the existing push loop** — `WithTrend(n)` gives the pusher a mutex-guarded ring; every tick records a sample (pass=1, warn=0.5, fail=0) BEFORE change detection, so history accrues even in PushOnChange mode; the card renders only with ≥2 samples; values plot Min=0/Max=1.
- **Runtime CSP is verified in a headless browser** — `browser_test.go` serves the page self-hosted (compiled CSS + embedded SDK) under strict CSP, waits for the SSE connection, and asserts the runtime DOM has zero `<style>` elements and no styled elements besides `<html>` (theme script uses CSSOM, CSP-safe by spec).
- **SSE reconnection via retry field** — `WithRetryInterval(d)` sets the SSE `retry` field on every event, telling the browser how long to wait before reconnecting. The handler always sends current state on connect, so reconnecting clients immediately see the latest health — no event replay needed.
- **Sub-path mounting via WithBasePath** — `WithBasePath("/admin")` prefixes all routes in `Config.Routes`. Combined with `RegisterRoutes(mux)` reading from `Config`, this ensures the HTML-referenced SSE URL always matches the registered handler.
- **`LastUpdatedTime`/age is HTML-only by design** — the JSON health response stays byte-stable with go-health's own probe handlers (kubelets and scrapers diff payloads); freshness rides the trend/export endpoints instead. Revisit only if a JSON consumer asks for it.
- **Export is the one dashboard-owned wire shape that may grow** — the `/health` JSON contract stays go-health-shaped (bullet above), but `/health/export` JSON is dashboard-owned: the payload carries the trend `samples` plus a per-check `checks` object (`since` RFC3339, `duration_ns`, omitted when unknown). CSV/NDJSON stay per-sample (per-sample rows have no check-level column). Extend export freely; never extend `/health`.
- **Greens are observations, not verification (evidence strip)** — per the health-washing thesis (samber-linter README §1: a dashboard's value equals the fraction of its checks that can actually fail), `evidenceLog` records per-check non-pass observations on every pusher tick (before change detection, like the trend ring), and the UI separates proven greens from unproven ones: a truth strip under the Updated stamp reports "X of N checks deviated from pass since <start>" (zero-proven is the explicit health-washing warning), and pass badges carry native `title` tooltips (unproven greens disclose, proven greens cite their last non-pass and the probe-side `Check.Since` state-entry stamp). The log cannot know WHY a check passes (go-health v0.2.0 added `Check.Since`/`DurationNanos`, but a Check still carries no failure reason beyond `Error`) — it claims only what is observable. Window = pusher lifetime (resets on restart, stated in the tooltip); zero `Since` (pusher not started) renders neither strip nor tooltips; proven counts intersect with the CURRENT response's checks so removed checks can't inflate the ratio; capped at `maxEvidenceChecks` names. HTML-only — the JSON/webhook/metrics contracts are untouched; evidence counts are non-identifying so public mode keeps them. Since 2026-10-25 the badge tooltips are FOCUSABLE CSS-only disclosures (`statusBadge` in view.templ: tabindex + sr-only text + aria-hidden badge; no script, CSP-clean, patch-pure), so touch and keyboard users reach them without hover; unproven greens carry a dashed outline (`unprovenBadgeClass`), and the strip's method tooltip sits behind an `infoDisclosure` glyph — proven live by `TestBrowser_EvidenceDisclosureFocus`. The flip is scoped to a NAMED group (`group/badge` wrapper + `group-hover/badge:block` / `group-focus-within/badge:block` tooltip) since the 2026-11-24 fix — see the named-group gotcha for why unnamed variants are forbidden here.
- **Status filter chips ride the same signal fabric as the query filter (2026-10-25)** — `statusFilterChip` buttons (`All` / `Problems` / `Pass`) write a `statusFilter` signal via `data-on:click` (colon grammar — see the gotcha), rows hide through `rowFilterExpr` (query AND status clauses, undefined-safe), the pressed chip styles through `data-attr:aria-pressed` + `data-class` object exprs, and a no-match renders `display.EmptyState` (`filterEmptyAttrs`); group count chips are severity-toned (`groupCountTone`) and the latency StatCard title carries the refresh-interval budget (`latencyTooltipText`/`RefreshIntervalText`). All client-side: no new wire surface, public mode unaffected, goldens pinned.
- **Per-check metadata is derived once per build (go-health v0.2.0)** — `buildViewModelAt` (injected clock) stamps `SinceText`/`DurationText` onto rows so HTML and SSE patches agree and golden files pin the clock instead of time-bombing; the row since-age, like the Updated stamp, only refreshes when a patch actually broadcasts. The metadata line renders for ANY status (a green "since" is as honest as a red one); public mode keeps it — timestamps and durations are non-identifying. Accepted risk (2026-09-17): the RENDERED duration is deliberately coarse (`durationDisplayStep` rounding at the second scale, µs precision only below 1ms), too fuzzy to fingerprint a deployment; raw nanos ride only the operator-owned wire surfaces (`/health` JSON, export), which are verbatim by design.
- **samber/do lifecycle integration** — `Dashboard` implements `do.HealthcheckerWithContext` and `do.Shutdowner` (compile-time asserted). `Register(injector, probe, opts...)` stores it via `do.ProvideValue`, so consumers with an injector get `do.Shutdown`/`do.HealthCheck` cascades for free.
- **Probe-cadence sink + opt-in cascade verdict (ADR-0003/0004, 2026-10-10)** — `Dashboard.Observe` is the `WithEvaluationHook` ingest seam (history/evidence are Dashboard-owned; trend/export serve recorded samples pre-Start), and `WithCascadeProbeVerdict` opts the do cascade into the probe's roll-up verdict (pusher-state errors keep precedence; default off so a hub stays healthy while remotes are dark).
- **One probe read per render (ViewReader, 2026-12-02)** — the optional
  `ViewReader` capability (`ReadView() (health.Response,
  map[string]health.Status)`; same optional-interface pattern as
  `SourceStatuser`) lets a federated probe answer the rows AND the
  per-source verdicts from ONE fetch pass. `Dashboard.probeView()` is the
  single read seam for both render paths (page `buildData`, pusher
  `broadcast` + `sseHandler` initial send): with the capability it costs
  one pass, without it the legacy `CachedResponse` + `SourceStatuses`
  pair. A second pass is not just cost: rows from pass one and verdicts
  from pass two can show a card contradicting its own rows. Since the pin
  moved to go-health v0.11.0 (2026-12-04) federation's real `Prober`
  implements `ReadView`, so the one-pass path is live for a federated hub
  and pinned against the real type
  (`probeview_federation_test.go`: compile pin + fetch-counting remote,
  mutation-checked back to the two-read path = 2 fetches); the fake in
  `probeview_test.go` still covers the legacy fallback. Metrics/JSON/export
  still read `currentResponse()` alone (they need no verdicts).
- **Per-source-card collapse (2026-12-02)** — `applyCollapsePolicy` no
  longer skips `GroupBySource`: each pass-status card with ≥ threshold
  rows sets `checkGroup.Collapsed` (page-level `HealthyCount`/`HealthyCollapsed`
  stay unset in source mode, no summary claims one healthy group). This
  replaced the earlier "source mode never collapses, never persists"
  rule, whose stated reason (several pass sections sharing one key) is
  void now that `storageKey(data, group)` keys each card by title
  (`storageSlug`: letters/digits/hyphen pass through, everything else
  percent-encoded, case preserved; computed from the POST-anonymization
  title, so public-mode keys stay generic — anonymization runs before
  render). The persistence script in `page_scripts.templ` is
  key-agnostic: one `querySelectorAll("details[data-collapsible]")` loop,
  each element keyed by its own attribute. The hub (`GroupBySource`, 10
  remotes, 120 checks) had 7 fully expanded all-pass cards before this.
- **Source cards escalate, never soften (SourceStatuser, 2026-10-11)** — the optional `SourceStatuser` capability (`SourceStatuses() map[string]health.Status`, Healthzer pattern: outside `Prober` so external implementors never break) lets the dashboard fix a row-fold blind spot: a shutting-down source keeps its own all-pass checks, which folded to a green card under a red page. In GroupBySource mode the accessor's verdict may only WORSEN a card (`Rank`-compare; ties keep the row fold), probes without the capability render byte-identically, and public mode is unaffected (override runs before title masking). `aggregate.Aggregate` satisfies it (compile-time pinned), and federation does too as of go-health v0.8.x (also pinned) — its dark-remote `reachable` fail row keeps the row fold honest for unreachables, and the accessor now escalates a draining remote's card instead of folding its stale greens.

### Data Flow

1. User creates `Dashboard` via `New(probe, opts...)` or `Register(injector, probe, opts...)` — options write to a `Config` struct. `Register` also stores the Dashboard in the injector for lifecycle participation.
2. `Start(ctx)` launches the pusher goroutine
3. `RegisterRoutes(mux)` wires dashboard + SSE + probe endpoints (routes read from Config)
4. Browser GETs `/health` → `View(viewModel).Render(ctx, w)` (HTML with Datastar SDK + LiveRegion)
5. Datastar SDK opens SSE connection to `/health/sse`
6. SSE handler sends initial state patch, then forwards broadcaster events
7. Pusher ticks at `PushInterval`, reads `CachedResponse()`, renders `dashboardContent`, creates `ElementsPatch` via `go-datastar`, broadcasts `sse.Event`
8. On shutdown: `do.Shutdown(injector)` cascades to `Dashboard.Shutdown()` (closes broadcaster), or the caller calls `Shutdown()` directly

---

## Testing Patterns

- Standard `testing.T` + table-driven tests with `t.Parallel()`. No ginkgo/testify.
- Test helpers: `setupDashboard(t, opts...)` creates a real probe with mock services, starts both probe and dashboard. Every setup helper ends in `startDashboardFixture(t, probe, opts...)` (dashboard_test.go) — the ONE place that wires probe → dashboard → mux, starts both against `t.Context()`, and owns the cleanup order (dashboard first, then probe). New fixtures must call it, not re-inline the start/shutdown contract; the 2026-10-25 dedup pass collapsed 16 hand-rolled copies (one of which forgot `probe.Shutdown()` in its cleanup) into the helper.
- Services use `do.HealthcheckerWithContext` interface, registered via `do.ProvideNamed`.
- SSE tested with short-timeout context (handler blocks for streaming). Verifies `text/event-stream` content-type and `datastar-patch-elements` event type. Never request `/health/sse` through a plain `httptest.ResponseRecorder` without a timeout — the streaming handler blocks forever and the package hits the 10-minute `go test` timeout.
- Wall-clock test margins must survive `-race` + full-package parallel load: the watchdog only fires after `max(3×push interval, 1s)` and the rate-limit refill test uses a 1s window with a 1.3s refill sleep. Don't tighten these back to sub-100ms budgets — two flakes on 2026-10-11 (selfmonitor `warn`, rate-limit 200-instead-of-429).
- Process-wide goroutine counts are not a leak signal in this package — ~350 parallel fixtures hold live SSE connections at any instant, and a `runtime.NumGoroutine` baseline+2 assertion read +11 unrelated churn as a "leak" on 2026-11-05 (red master on a zero-Go-code commit). `TestShutdown_HeartbeatGoroutinesExit` counts goroutines actually running go-sse's `.Heartbeat(` loop instead (`heartbeatGoroutines` stack scan, slack 2 > the 1-per-sibling-connection bleed, still catches the 5-heartbeat leak signature). Don't "simplify" it back to NumGoroutine. The scan's FAIL path is pinned by `TestHeartbeatScan_DetectsAndDrainsOneConnection` (connect → heartbeat visible to the scan → settle under the live-phase ceiling after Shutdown+close; the permanent form of that incident's before/during/after probe — mutation-checked: blinding the frame match fails loudly with "scan went blind: 0 heartbeat goroutines"). Detection asserts PRESENCE (≥1 while a subscriber is live), never `now > baseline`: the 2026-11-06 `test-race` red (shuffle + full-suite load) captured a baseline of 49 sibling heartbeats that drained to 1 mid-window, so this connection's own visible heartbeat could never clear the stale delta; the drain ceiling is `livePeak+2`, where `livePeak` is the live-phase maximum (it absorbs sibling noise at its observed peak instead of a stale pre-connect snapshot). The 5-connection test keeps its tight `baseline+2` slack deliberately — widening it to a live-phase peak (≥5) would hide its leak signature. The push LOOP.s lifetime is IDENTITY-EXACT since 2026-12-04: `TestShutdown_StopsPusherLoopGoroutine` pins the issue-#14 fix with 8 Start/Shutdown cycles, each waiting on the started pusher.s own `loopDone` channel (closed by `defer` in `(*pusher).start`; exposed to the external test package through `pusher_export_test.go` `PusherLoopExit`, never public API). Before it counted `(*pusher).start` frames process-wide and went red under host saturation (load 205, 2026-12-03) with loops sibling fixtures created; `pusherLoopStacks` stays as the failure-path dump. Mutation-checked: deleting `p.cancel()` fails at cycle 0.
- Change detection tested via `TestFingerprintChecks_Deterministic` and `TestFingerprintChecks_DetectsChanges`.
- Trend rendering tests poll with `waitForBody` (25ms interval, 3s deadline) instead of fixed sleeps; SSE disconnect tests poll `SubscriberCount()` the same way. Patches are asserted CSP-clean (no `style=`) via `TestSSE_PatchContentHasNoInlineStyles` (PushAlways for a multi-patch stream).
- Fuzz: every target in `fuzz_test.go` and `cmd/health-hub/fuzz_test.go` (see
  `.github/workflows/fuzz.yml` — one 60s campaign per target nightly) also runs as
  seed tests in plain `go test`; fuzz properly with `GOEXPERIMENT=jsonv2 go test
  -fuzz <Target> -fuzztime 60s <pkg-dir>` (cmd targets take their package
  directory). New fuzz target ⇒ `fuzz.yml` + this file
  updated in the SAME change — mechanized as `pre-push-checks.sh` check 5
  (registry diff + per-package placement) since 2026-09-23.
- Browser tests need Chrome: the devShell provides it (`GO_HEALTH_DASHBOARD_CHROME` is set to nix chromium), so `nix develop -c go test -run TestBrowser` just works — and a plain `go test .` INSIDE the devShell runs the full browser suite too (the env var is set; 22 tests serialized via `browserSerial`); outside the devShell they skip. Since 2026-10-28 a memoized 12s network preflight (`usableChrome` → `probeChromeNetwork`) self-skips the whole suite with a named reason when the host's Chromium cannot complete an http(s) load — a broken host produces one clean skip, never a timeout (see the Chrome gotcha below). STATUS 2026-11-11: the healed host rides nix-store Chromium 157.0.8103.38 — the preflight passes, the suite is LIVE inside plain `go test` runs (22/22 in ~27s serialized, verified 2026-11-11; the earlier "2-3 minutes" expectation died with the host fix), and `nix run .#test` still shows the suite SKIPPING inside the derivation — a green `.#test` proves the non-browser suite only. Do not re-add permanent-skip logic. CI installs Chrome in the browser job. Screenshot capture additionally needs `SCREENSHOT_OUTPUT=docs/screenshot.png`. Chrome-launch latency is measured by the env-guarded `TestMeasureChromeLaunchLatency` (run it ISOLATED with `GO_HEALTH_DASHBOARD_MEASURE_CHROME=1`); ~155ms/launch vs the 45s timeout, verdict recorded in `docs/research/2026-09-10_benchmarks.md` (M91, 2026-09-23).
- chromedp is v0.21 (API break vs v0.16, migrated 2026-10-28): void action sequences use `chromedp.Do(ctx, steps...)`; `Run[T](ctx, action)` RETURNS `(T, error)`; `Evaluate` is generic — wrap it via the `evalInto`/`evalDiscard` shims (`chromedp_eval_test.go`), and `waitForJS` is split into wait-only and `waitForJSTo[T]` (wait + decode); selectors are typed (`chromedp.CSS(...)`, `ID()`; a bare string is Search); the remote allocator moved to `remote.NewAllocator` (core module, `chromedp/remote`); `ListenTarget` is replaced by `chromedp.Events(ctx, runtime.ConsoleAPICalled)` iterators (`watchBrowserErrors` runs two); `FullScreenshot(q)` returns `[]byte` via `Run` (`captureScreenshot`). Authoritative reference: `docs/MIGRATION.md` inside the chromedp module.
- Load harness: `TestLoad_Aggregate20Sources` (`LOADTEST=1`) is env-parameterized since 2026-09-23 (`LOADTEST_SOURCES/CHECKS/CLIENTS/SCRAPERS/SCRAPES/DURATION/PUSH`); the research docs carry the 2026-09-23 evidence-era re-runs.
- Lifecycle tests in `lifecycle_test.go`: `HealthCheck` before/after Start/Shutdown, `Register` participation in `do.HealthCheck`/`do.Shutdown` cascades, idempotent `Shutdown`.
- Benchmarks: `BenchmarkHandler_HTMLRendering`.

---

## Git Workflow

An auto-commit daemon (pma, `projects-management-automation.service`) watches
`~/projects` and commits a clean tree by itself, so commits you did not make
are expected. What it does, verified 2026-12-06 from its config
(`/etc/projects-management-automation/service.yaml`) and its journal:

- It commits only after a clean `go build ./...` and `go vet` gate
  (`require_clean_build`, `require_clean_vet`), after a 60s debounce, under a
  heuristic message (`chore: auto-commit N changed file(s) (heuristic)`).
  Work that carries intent wants an intent commit from the session whenever
  the harness allows one; a swept commit is relabeled by amending (see
  "Daemon-race recovery recipes" under Gotchas).
- It never pushes (`auto_push: false`). Every push on record came from this
  clone (`git reflog show origin/master` shows `update by push`; `git sync`
  is `town sync`).
- Silence while the tree is dirty is a signal, not a pause: surface it in
  the first line of the reply and stop producing more uncommitted work.
  From 2026-12-02 until 2026-12-06 14:31 it deferred every Go repository on
  this host because its `GOCACHE` (`~/.cache/go-build`) was a symlink into
  the read-only Nix store (journal: `build-gate: tree does not build, commit
  deferred`). That fix belongs to the host configuration, not to a repo.
- A dirty diff you did not author is never folded into a commit silently:
  read it, name it in the reply, and commit it alone or ask. The 2026-12-05
  `.gitignore` change was a `buildflow --fix` regeneration nobody had
  identified when it was folded in.

---

## Gotchas

- **GOEXPERIMENT=jsonv2 is required** — The go-sse dependency uses `encoding/json/v2`. Set `GOEXPERIMENT=jsonv2` for all Go commands. The flake.nix devShell does this automatically.
- **Version stamps follow the fleet standard** — `pkg/version` (copied kit) feeds the example server startup line and `health.WithVersion` sources; contract + nix wiring: `../file-and-image-renamer/docs/FLEET-STANDARD-VERSION-STAMPS.md`.
- **Metrics output is not byte-frozen** — the latency histogram `_sum`/counts change per tick; `TestMetrics_ChecksSortedForDeterministicOutput` strips `dashboard_health_check_duration_seconds*` lines before comparing. Sorted check names stay stable.
- **Browser tests serialize via `browserSerial` mutex** — parallel headless-Chrome
  launches pushed startup past the 45s announce timeout on loaded machines. New
  browser tests go through `startBrowserSession(t, s, cspNonce)` (or
  `startBrowserSessionOn` for wrapped handlers), which owns static handlers, the
  HTTP server, Chrome startup, and first-tab navigation; the test then calls
  `waitForSubscriber` itself. The axe audit downloads axe-core at setup, skips offline.
  The cross-process host lock (`browserHostLockFile`) is pinned by
  `TestBrowserHostLock_SerializesAcrossDescriptions` on a PRIVATE lock path
  through the shared `flockExclusive` helper: the real host lock always has
  queued waiters (every browser test blocked in `startHeadlessChrome`), and
  Linux grants a released flock to a waiter instantly, so the same test on
  the shared path failed CI's Browser job on a scheduling coin-flip
  ("contender could not acquire after release", `a1eddec`, 2026-12-04).
- **gopls stdversion warnings dismissed** — gopls flags `json.Unmarshal requires go1.27` identically with AND without `GOEXPERIMENT=jsonv2` (gopls v0.23.0); `json.Unmarshal` is legitimate on go1.26 under the experiment. Dismissed via `analyses.stdversion: false` in `.vscode/settings.json` (which also sets the gopls env). Trust `nix run .#lint` over editor squiggles; re-check on gopls upgrade (ROADMAP).
- **GOWORK=off in devShell** — The parent `~/projects/go.work` includes all sibling repos. The flake.nix sets `GOWORK=off` to prevent workspace interference.
- **templ-fmt normalizes quotes inside script bodies — never pin a JS
  literal's quote style (2026-12-02)** — `nix fmt` (templ-fmt) rewrote the
  single-quoted strings in `page_scripts.templ`'s inline script to double
  quotes, and `TestConnectionPill_MarkupAndStates` went red asserting
  `classList.toggle('hidden', hide)`. Match generated script text with a
  quote-agnostic regexp (`["']…["']`), not a literal.
- **Images sized only by utility classes render at intrinsic size without
  CSS (2026-12-02)** — the brand-mark `<img>` relied on `h-9 w-9` alone;
  in the browser harness (limited stylesheet) the SVG rendered 512px wide
  and `TestBrowser_MobileViewport` failed at 375px. Give content images
  intrinsic `width`/`height` attributes; the utilities then only override.
- **Gates race the auto-daemon** — a `nix fmt` dirty-tree check (or any diff-based gate) can false-fail when the daemon commits the fmt output between the diff and the status call. Gates must retry once before trusting a failure; and never run Go tooling (erraudit, go list, tests) while a buildflow run is active — its steps mutate go.mod and `*_templ.go` mid-flight.
- **A dependency bump changes the flake `vendorHash` (2026-12-04)** — the
  `health-hub` FOD vendors the module set, so any `go.mod`/`go.sum` change
  invalidates `vendorHash` in `flake.nix` and CI's Nix build goes red with
  `specified: … got: <new>`. Read the `got:` value from the failing job's log
  (or `nix build .#health-hub`), paste it, and land it in the SAME change as
  the bump. The go-health v0.11.0 pin move (2026-12-04) was pushed by the
  daemon before this landed, so master went red on exactly this plus the
  FEATURES test-count drift (new test file ⇒ recount the Test suite row
  before the daemon's next push, not after).
- **Mutation checks race the daemon too (2026-10-13)** — verify-before-trusting applies to "does my test discriminate" runs: `git diff` captured empty and `git restore` restored an already-committed fix, so the "mutation" silently tested the fixed code. In daemon environments, mutation checks must probe the working tree directly (e.g. `rg` the mutated line) or mutate via sed + `git restore` from a HEAD known to hold the fix, never via a captured patch file. The host's destructive-command hook also blocks `git restore <file>` entirely: revert a sed mutation with the inverse sed, then confirm with `git diff --stat` and `git log -S '<mutated string>'`.
- **Daemon-race recovery recipes (2026-10-10, used 5× in one session)** —
  (1) intent commit hits "nothing to commit": verify HEAD's daemon commit
  holds your content (`git show HEAD -- <files> | rg <fresh-symbol>`), then
  `git commit --amend` carries the full intent message (never rebase a
  daemon commit away; a split is fine — the intent message discloses it).
  (2) commit dies on `.git/index.lock`: daemon mid-commit — wait 2s,
  re-check HEAD, amend-relabel per (1). (3) Before ANY write: handshake
  (`git log --oneline -10`, `git status`, `ls docs/status/ | tail`) — the
  newest status file is another session's handoff. (4) Proofread greps
  after docs edits (`rg "a endpoint|teh"` class) catch what spellcheck misses.
- **Repo scripts select their Go toolchain through `scripts/go-select.sh`** —
  source it and run Go as `"${GO[@]}" ...`. It probes the ambient `go` with
  `GOWORK=off GOEXPERIMENT=jsonv2 go list -m github.com/larsartmann/go-health`
  (a parent `go.work` shadows this module without GOWORK=off, and go-sse needs
  the jsonv2 experiment) and falls back to `nix develop -c go` when the probe
  fails. History: on 2026-09-22 the ambient PATH go was 1.26.7 with
  `GOTOOLCHAIN=local`, which died on go.mod's floor with a misleading
  "go: updates to go.mod needed" (hit three times); by 2026-12-06 the host's
  ambient go is 1.27.4 with `GOTOOLCHAIN=auto`, so the probe usually passes
  and `check-ui-pins.sh`, `verify-release.sh` and `test-cold-cache-pins.sh`
  run without a devShell. Scripts that need the devShell's other tools (the
  browser suite's Chromium for `capture-screenshots.sh`) keep
  `nix develop -c`.
- **BuildFlow runs in this repository, and its shell format lane rewrites
  `**/*.sh`** — `.buildflow.yml` is gone (owner decision 2026-11-24), so the
  default lanes apply: `shfmt -w` (tab indent), dprint's managed `.gitignore`
  block, go-mod-update. Traced 2026-12-06 from BuildFlow's own database
  (`~/.local/state/buildflow/buildflow.db`, `step_timings`): a run started at
  08:01:25, seconds after an interactive `git sync`, rewrote
  `scripts/build-css.sh` from 2-space to tab indent at 08:01:33 (three shfmt
  rows, fingerprint shfmt 3.13.1); the 2026-12-05 `.gitignore` change that
  dropped the `reports/` allow-list was its `buildflow --fix` regeneration.
  Consequences: keep every script shfmt-clean (`bash scripts/check-shell.sh`,
  pre-push gate 13 and CI Hygiene) so a buildflow run leaves nothing dirty;
  re-includes for the buildflow-managed `.gitignore` block go OUTSIDE its
  markers (the art-dupl baseline files at the bottom of `.gitignore`); and
  check `git log -1 --stat` for module-file sweeps after any buildflow
  activity (the standing go-mod-update rule further down).
- **The embedded stylesheet has one generator and one pinned Tailwind** —
  `nix run .#css` and `nix develop -c bash scripts/build-css.sh` must produce
  byte-identical `assets/css/dashboard.css`. Until 2026-12-06 the devShell
  path fell through to the host profile's `tailwindcss` (4.3.3) while the
  flake app used nixpkgs' locked `tailwindcss_4` (4.3.5), and the two versions
  emit differently ordered CSS for the same selectors (73,896 vs 73,926
  bytes). The committed file had been built by the host binary, so CI's
  "Embedded stylesheet is current" check went red on its first run
  (`dc37c7d`). The devShell now ships the pinned binary; CI Hygiene and
  pre-push gate 17 fail on any drift; regenerate with `nix run .#css` after
  class-name changes and templ-components bumps.
- **treefmt's goimports needs the flake's go, not nixpkgs'** — nixpkgs' gotools wrapper pins its build go (1.26.x) onto PATH; with go.mod's `1.27` floor, `go list` attempts a GOTOOLCHAIN download inside the NETWORK-LESS treefmt sandbox and `checks.format` fails deterministically (CI included — not a local-DNS problem, first misdiagnosed as one on 2026-09-22). Fixed by wrapping goimports with `goPkg` in `flake.nix`; any new go-invoking formatter needs the same treatment.
- **The v0.10.1 dual-cut (2026-09-22)** — tag-commit hygiene failures + an `awk -v` regex bug in the release-draft workflow; recovered as the green-CI re-cut v0.10.1. Full story: `docs/gotchas.md`.
- **The templ generator is pinned by go.mod's `tool` directive** — `go tool templ generate` is the ONLY sanctioned invocation, everywhere (flake apps, the health-hub FOD preBuild, CI, local shells; `pkgs.templ` was removed), so the generator version structurally cannot diverge from the module's own requirement. Upgrading templ = bump go.mod, run `go tool templ generate`, commit the output in the same change (generator-owned since ADR-0007: no fmt step, no ordering rule). History of the two misses: `docs/gotchas.md`. Third miss (2026-10-25): the system-wide PATH binary (`/run/current-system/sw/bin/templ`, NixOS config, v0.3.1020) was version-skewed against the go.mod pin (v0.3.1070) and FAILED on syntax the pinned tool supports — symptom is a bogus `source formatting error ... missing ',' in argument list` pointing at a valid line (view.templ:168); the same stale binary feeds the editor's templ LSP (persistent squiggle). A stale `// templ: version:` stamp inside `*_templ.go` is the tell that a skewered generator wrote committed output. Recovery: `nix develop -c go tool templ generate`; root fix = bump the system templ package so CLI+LSP match the pin. Belt-and-suspenders SHIPPED in-repo 2026-11-04: `scripts/check-templ-stamps.sh` (stamp==pin guard; CI Build + Hygiene jobs and pre-push gate 10 — Hygiene also lost its dead `go install templ@v0.3.1020` step) and a devShell `templ` wrapper proxying `go tool templ`, so a bare `templ generate` inside `nix develop` runs the pinned generator (ROADMAP Open Question on layering: the in-repo layer exists; the NixOS bump landed 2026-11-05 — system templ is v0.3.1114, the fingerprint-drift preflight warning that day was its signature, and `buildflow format` re-verified cached verdicts under the new identity). Skew reversed by 2026-12-06: system templ is v0.3.1123, newer than the go.mod pin (v0.3.1118), so an editor LSP that regenerates on save writes a stamp the guard rejects; recovery is unchanged (`nix develop -c go tool templ generate`, then commit the pinned output).
- **a-h/parse is effectively pinned by templ (2026-11-06)** — templ v0.3.1100's `internal/jstokenizer` cannot compile against `github.com/a-h/parse ≥ v0.0.0-20261027` (`parse.Parser[string]` lost its `Match` method), so a go-mod-update sweep that bumps a-h/parse breaks `go tool templ` at build time (and with it `nix run .#build`/`.#test` + templ-fmt). Symptom: `utf8RuneParser does not implement parse.Parser[string] (missing method Match)` from the module cache during any `go tool templ` invocation. The 2026-11-06 sweep (daemon commit `495b06b`, also carrying chromedp v0.23.0, go-sse v0.7.0, go-datastar v0.6.3) was reverted for exactly this plus the UI-pin violations; until templ pins a compatible parse, a-h/parse must ride back to templ's requirement on every sweep.
- **Daemon commits bypass the pre-commit hook (2026-11-06)** — the `SWEEP_OK` guard blocks HUMAN commits staging `go.mod`/`go.sum`/`*_templ.go`, but the auto-daemon commits through its own path and swept a full dependency bump into a docs-only commit that was then auto-pushed (`495b06b`). The standing rule "check `git diff go.mod go.sum` after ANY buildflow run" is therefore not enough — check `git log -1 --stat` for daemon captures of module files too, and revert sweeps with a forward-fix commit (restore the pinned versions deliberately; never rebase a daemon commit away).
- **Generated templ files are generator-owned (ADR-0007, 2026-12-04)** — the committed `*_templ.go` shape IS `go tool templ generate` output (separate imports, `var x =` style); the flake's treefmt programs exclude `*_templ.go` (golangci-lint always did), so `go tool templ generate` is idempotent on a clean tree and `nix fmt` has no ordering relationship with it. Nothing needs to run after a regeneration — not BuildFlow's templ-generate step, not the flake apps, not the templ LSP (its `Post-generation event` rewrites are now byte-identical), not the FOD preBuild. This replaces the pre-2026-12-04 rule "committed shape is post-`nix fmt`; generate → fmt", under which every regeneration left a raw window that the auto-daemon captured four times (`6bffd1a`, `dc85129`, `242f0b3`, `7f46dd7`; each redded CI Hygiene's drift check) while BuildFlow's `nix-build` failed the treefmt check on the same raw tree. Tell for a stale client (a pre-ADR worktree or editor) re-formatting generated files: a `*_templ.go` diff of only `var x =` ↔ `x :=` churn — regenerate, never fmt it. Verify shape claims with `git diff`, not a content probe (one line that existed in both styles gave a false "HEAD == tree" twice).
- **Mutation checks must prove the mutation died — `git log -S` is the closer** — a mutation experiment that restores via `git restore` can briefly put the bug back into the tree, and whether the auto-daemon captured it is snapshot TIMING luck (2026-11-11: the mutated generated file lived ~2 minutes; `git log -S '<mutated string>'` proved the daemon never committed it). Written step of every mutation recipe: sed/restore → run the test → `git log -S` the mutated string to confirm zero captures. Don't rely on luck twice.
- **Concurrency tests ship with a `-race -count=N` run, or they are not done (2026-12-03)** — a webhook in-flight test that passed plainly reassigned its `release` channel while a not-yet-scheduled handler goroutine still read it; master's race job was red for ~2.5 hours. Rule: any test that starts goroutines gets `go test -race -run <Name> -count=30` before the claim, and a full `go test -race ./... -count=1` before "done" on this package (the pre-push battery does not run the race suite). Prove the fix with a control: run the OLD shape from a detached worktree (`git worktree add -q --detach /tmp/ghd-mut <sha>` → `nix develop <repo> -c bash -c 'cd /tmp/ghd-mut && GOCACHE=/tmp/ghd-gocache go test -race ...'` → `git worktree remove --force`) and require the race to fire there; the daemon cannot capture a /tmp worktree, so the control is immune to the commit race.
- **Trailing `//nolint` directives orphan when `nix fmt` wraps the call (2026-12-03)** — a directive at the end of a one-line call survives only until the formatter splits the argument list; it then trails a different line than the statement it suppresses (or lands past the closing paren) and lint reports the finding anyway. Put the directive on its OWN line directly above the statement; never as a trailing comment on a call that may wrap.
- **Use a private `GOCACHE` under host load (2026-12-03)** — with 60+ users sharing the machine, the default cache shared by every session and tool run on the box, and it was unstable under that load (lint died on cache corruption; recorded in `docs/status/2026-12-03_17-07_*.md`). `GOCACHE=/tmp/ghd-gocache` for hand-invoked Go commands here (`/tmp/gh-gocache` in go-health) isolates the cache per repo; the flake apps are unaffected.
- **`nix run .#test` greens are non-browser greens** — the derivation's browser suite silently skips (network preflight fails inside the sandbox), so a fast green `.#test` run does NOT exercise Chrome (2026-11-11: a 5.1s `.#test` briefly looked like browser proof). Runtime UI verification = `go test -run TestBrowser` inside the devShell or CI's browser job. Consider making the app print a loud "browser suite skipped" line (ROADMAP §5).
- **Probe and Dashboard must be Started** — Call `probe.Start(ctx)` and `dash.Start(ctx)` before serving traffic. Without Start, `CachedResponse()` returns a zero-value Response and the pusher goroutine isn't running.
- **No replace directives in the released module** — As of v0.1.0 all dependencies resolve from published versions. Local `replace` directives to sibling repos (`../go-health`, `../templ-components`, `../go-datastar`, `../go-sse`) are only needed for local development against unpublished sibling changes; never commit them.
- **templ compiler doesn't support embedded fields** — Must use `utils.BaseProps{ID: "..."}` explicitly in templ struct literals, not `ID: "..."` at the top level.
- **feedback.AlertType is deprecated** — Use `feedback.FeedbackType` with `feedback.FeedbackSuccess/Warning/Error/Info` constants. `AlertProps.Type` accepts `FeedbackType` values since `AlertType = FeedbackType` is a type alias.
- **Two datastar packages** — `github.com/larsartmann/templ-components/datastar` (UI components: LiveRegion, SDKScript) and `github.com/larsartmann/go-datastar` (SSE protocol: ElementsFromTempl, WithModeInner). Import the latter as `dstar` to avoid name collision. A third package, `github.com/larsartmann/go-datastar/static`, embeds the real SDK JS bundle — use it in tests for hermetic browser runs.
- **Datastar SDK requires `script-src 'unsafe-eval'`** — the SDK compiles `data-*` expressions with the `Function` constructor. Under a strict CSP without it, the bundle throws `Error: GenerateExpression` during init and the SSE connection never opens (discovered by `browser_test.go`). Nonce-based script delivery still works; styles stay clean with `WithCSSPath`.
- **Headless Chrome must be launched manually in tests** — this machine's Chromium binds the DevTools listener to IPv6 `[::1]` and never announces a websocket with `--remote-debugging-port=0`. `startHeadlessChrome` (browser_test.go) picks a concrete free port, parses the `DevTools listening on ...` stderr line, and hands it to `chromedp.NewRemoteAllocator`. The profile dir is removed with a bounded retry because renderer children outlive the browser process.
- **A Chrome binary on disk is not a working browser (2026-10-28)** — this host
  (Chromium 156.0.8078.47, load 51 at the time, ~95 leaked browsers) renders
  `data:` and `file:` URLs in under a second and its browser-process URL
  fetcher downloads from the internet successfully, yet EVERY `http(s)`
  navigation hangs forever and the target server never logs a request: the
  netlog shows the TCP connect completing and the headers being generated,
  but the GET is never written. Each browser test therefore burned its
  `browserRunTimeout` instead of failing honestly. `usableChrome`
  (browser_test.go) now runs `probeChromeNetwork` — one
  `chromium --dump-dom` against a loopback `httptest` server, memoized in
  `chromeNetworkPreflight` — and skips via `t.Skipf` with the reason in ~12s, so the
  whole 19-test suite skips in 12s total. `GO_HEALTH_DASHBOARD_CHROME=` does
  NOT disable the suite (locateChrome falls back to the devShell's Chromium);
  the skip lever there is `-skip`. Eliminated as causes: proxy env/PAC,
  `--no-proxy-server`, host-resolver rules, QUIC/HTTP2, the network-service
  sandbox and in-process networking, `--single-process`, conntrack
  saturation (2425/262144), `/dev/shm` (63G free), a pristine
  user-data-dir, and Chrome 156's `LocalNetworkAccessChecks` feature gate.
  Do not "fix" a hang by raising the timeout.
- **Bisect wall `071c251..HEAD`** — 24 auto-daemon mid-edit commits do not compile (immutable history); `git bisect skip` them — classes + list: `docs/gotchas.md`, `docs/status/archived/2026-09-04_19-15_bisectability-audit.md`.
- **UI dependencies are pinned and guarded** — templ-components v1.28.0
  (root/datastar/utils/icons) + go-datastar v0.7.0 / static v0.8.0 (adopted 2026-12-06 with templ v0.3.1118; guard audit history in the script);
  `scripts/check-ui-pins.sh` (CI Build+Test steps) fails loudly on any
  movement — undocumented sweeps have landed ten times (ninth: the
  2026-10-15 daemon climb to v1.23.0, re-audited 2026-10-25 with a 19/19
  green browser suite; tenth: the 2026-10-28 daemon climb to v1.24.0,
  ADOPTED same day — v1.24.0 is an a11y release whose Table scroll wrapper
  GAINS `role="region"` (+ `aria-label` only when Caption/AriaLabel is set;
  the dashboard passes neither, so its entire rendered drift is 23 unnamed
  `role="region"` wrappers across the 7 goldens), CopyButton moves its
  live-region onto a sibling sr-only span plus `tcAnnounceCopy`, and the 404
  search field's icon becomes a submit button (CopyButton/404 not rendered
  here; the same release drifts 15 of DiscordSync's snapshots). The
  ELEVENTH movement (2026-11-04) was the first DELIBERATE adoption driven
  by fleet reality: 8 consumer graphs (ChastityAPI, CV, go-taskqueue,
  dnsblockd, dynamic-markdown-site, timesheets, library-policy, webphone)
  already resolve v1.26.0 via MVS, so CI was testing v1.24.0 while
  consumers RAN v1.26.0. Rendered drift = warning palette yellow→amber
  (Badge + Alert icon; `text-amber-600` on the decorative aria-hidden
  Alert icon passes 1.4.11's 3:1 non-text floor — the contrast scan now
  strips aria-hidden SVGs before applying the 4.5:1 text bans, since it
  always meant status-bearing text); `groupCountTone` migrated to amber in
  the same change so the page ships ONE warning palette (its doc comment
  mirrors upstream BadgeWarning fills); layout.Base/theme script/datastar
  byte-identical for this repo. Consumer-side hazard: MVS drift silently
  changes class strings their compiled CSS doesn't know — README "The two
  integration failure signatures" + `tc doctor` are the remediation path
  (webphone's health.css and dnsblockd's library-classes.txt were stale on
  the old palette). Two earlier prose notes recorded the Table direction
  BACKWARDS (wrapper-loses) — the golden word-diff + module-cache source
  diff are the evidence, and the script's audit history carries the
  corrected delta. The local browser half of the ceremony could not run
  (host Chromium cannot load http(s), see the Chrome gotcha); CI's browser
  job carries the runtime verification, and a red there means revert pins
  - go.mod in one change. UI bumps require a dedicated change with a green
    browser suite (the unit suite cannot see these regressions) and the
    guard pins updated IN THE SAME CHANGE. The TWELFTH movement (2026-11-04,
    hours after the eleventh) rode a buildflow go-mod-update sweep onto the
    day-old PAIRED release templ-components v1.27.0 + templ v0.3.1100 —
    upstream requires the pairing (the v0.3.1100 generator emits
    `templruntime.NewAttributeExpression`, which older templ runtimes do
    not provide; mixing fails with `undefined` compile errors), so bump,
    `go tool templ generate` regeneration, and pin-guard audit MUST land as
    one change; nixpkgs' templ package ships an older generator whose
    version string lies — only `go tool templ generate` is sanctioned
    (the stamp guard enforces the generator half mechanically).
    Audit history, script-emitting-component vetting, and the green-tone
    contrast ban: `docs/gotchas.md`. chromedp/cdproto minors are
    likewise ceremony-gated since 2026-11-12: dependabot IGNORES them
    (the `ignore` block in `.github/dependabot.yml`, yamllint-clean;
    PR #30 closed on that policy) and bumps ride chromedp's per-release
    `docs/MIGRATION.md` ceremony, patch updates staying open.
- **Datastar v1.0 attribute names are colon-keyed** — the SDK (the pinned go-datastar v0.7.0
  module, Datastar 1.0.4 bundle) registers plugins by name and splits keys on `:`:
  `data-bind="query"` (not the pre-1.0 `data-model`),
  `data-class:hidden="expr"` (not `data-class-hidden` — plugin names
  contain hyphens, so hyphen-keyed class attributes silently match
  nothing), and `data-on:click="..."` (not `data-on-click` — the events
  plugin key is colon-keyed too; the status filter chips were dead on
  arrival until this was proven against the vendored bundle, 2026-10-25).
  Verified against the embedded bundle; the filter box, status chips, and
  collapse persistence depend on this. Also: patch application itself
  dispatches `datastar-fetch` events with type `datastar-patch-*`, which
  the connection pill maps to "live" (retry-success paths emit no
  `started`/`finished`).
- **Tailwind `group-*` variants match ANY `.group` ancestor — use named
  groups under component wrappers** (2026-11-24, user-visible bug) —
  `group-hover:block` / `group-focus-within:block` compile to
  "element inside a HOVERED/FOCUSED `.group`", not "inside ITS OWN
  wrapper". The healthy group renders inside `display.CollapsibleSection`,
  whose `<details class="group rounded-lg">` (needed for its
  `group-open:rotate-180` chevron) is an ancestor of every healthy row —
  so the disclosure tooltips' unnamed variants opened EVERY tooltip in
  the section when one badge was hovered or focused (the "hover one
  tooltip, all light up" report; reproduced in Play-CDN and compiled-v4
  CSS). Fix: NAMED groups — `group/badge` on the wrapper,
  `group-hover/badge:block` + `group-focus-within/badge:block` on the
  tooltip (Tailwind ≥ 3.2; Play CDN 3.4 and the pinned v4 CLI both
  support it; consumers must rebuild CSS). Doctrine: any `group-*`
  utility introduced on this page must use a NAMED group, because
  CollapsibleSection (and any future `group`-classed ancestor component)
  silently re-scopes unnamed ones. Runtime pin:
  `TestBrowser_TooltipDisclosureIsolation` (serves the two compiled rule
  forms, asserts exactly one tooltip open on hover AND focus inside the
  section; mutation-checked — reverting to unnamed classes fails it with
  "tooltips are not isolated"). Harness note: headless Chrome reports no
  hover-capable pointer, so the v4 `@media (hover: hover)`-wrapped hover
  rule never fires there — the test CSS mirrors the matching semantics
  without the media wrapper.
- **Env toggles validate before use** — the example's `safeBasePath` is the
  pattern: any env value reaching a route or log line gets validated/normalized
  first (log-injection defense). Copy it for new `DEMO_*`/`HEALTH_HUB_*` toggles
  and for library code absorbing example logic.
- **The devShell banner prints to stderr** — `nix develop -c <tool>` stdout
  stays parseable; go-invoking scripts self-select the right toolchain by
  probing a cheap module load, falling back to `nix develop -c go` (see
  `check-ui-pins.sh`).
- **Deploy stack facts live in deploy/README.md** — digest-pinned,
  healthcheck-gated, boot-verified 2026-09-23. Machine traps: the alert
  example takes `relativeTimeRange` as integer SECONDS; host ports
  8080/9090/3000 collide with other projects here — remap via a compose
  override with `!override` port lists (plain overrides MERGE).
- **go-health marks non-critical failing checks `warn`, not `fail`** — only critical services produce `fail` per-check statuses (and overall fail). `setupDashboardWithFailures` yields cache/queue `warn` checks with overall `warn`; metrics tests assert accordingly.
- **Tag-protection is wildcard-wide** — ruleset `protect-release-tags` (id 23637848) matches `refs/tags/v*`, so every future v-tag (v0.11.*, v1.x) is protected without ruleset edits; `set-tag-protection.sh --check` verifies desired state.
- **Release discipline — the ceremony is scripted.** Cut by hand only when a
  script refuses, and then by its rules.
  - **Assess:** `bash scripts/release-assess.sh` prints the verdict and a
    suggested level (0.x convention: Added/Changed/Removed entries or feat/perf
    commits mean minor, Fixed alone means patch); confirm the level yourself.
  - **Cut:** `bash scripts/release-cut.sh vX.Y.Z "<theme sentence>"`. It refuses
    unless the checkout is on master, clean, in sync with `origin/master`, the
    version is above the latest tag, `[Unreleased]` holds real entries whose
    kind fits the bump level, and both the Version const and the AGENTS.md
    status stamp equal the latest tag. It edits the four release files (Version
    const, CHANGELOG re-head plus a fresh `[Unreleased]` plus footer links,
    SECURITY.md supported row and date, AGENTS.md stamp), commits them on the
    throwaway branch `cut/<version>`, tags, runs the gates (pre-push battery,
    build, vet, the full suite under the race detector with the browser suite,
    flake check, vulnerability scan; `RELEASE_CUT_FAST=1` runs only the
    battery), then pushes the TAG before master moves. On any failure before
    the tag is on origin everything is rolled back: local tag and branch
    deleted, files restored, so a re-run starts clean.
  - **Why the throwaway branch and the tag-first push:** nothing unverified may
    sit on master while the gates run (a `git sync` in another terminal pushes
    whatever master holds), and because the tag reaches origin before master
    moves, the CI version-guard never sees a bumped const without its tag (the
    v0.14.0 cut paged for exactly that window). The guard,
    `scripts/check-version-guard.sh`, additionally polls origin for the tag
    for up to 5 minutes on push runs.
  - **Verify and publish:** `bash scripts/verify-release.sh vX.Y.Z pre --wait`
    waits for CI, then checks the tag on origin, the proxy hash, a sumdb-verified
    download, a clean consumer build, the draft Release page and that its body
    equals the CHANGELOG section, CI green (bot updater runs, `event=dynamic`,
    are excluded: a failing dependabot job is not the project's CI) and const
    == tag. Read the draft (`gh release view vX.Y.Z`), publish
    (`gh release edit vX.Y.Z --draft=false --latest`), then run
    `bash scripts/verify-release.sh vX.Y.Z` for the published state. Drafts
    come from the release-draft workflow; `gh release create` is only for
    backfilling historical pages. Never publish before CI is green on the
    release commit (the v0.8.0 page permanently points at a red-CI commit).
  - **Nightly backstop:** the "Release integrity" workflow runs
    `scripts/check-release-pages.sh`: every tag needs a published Release page
    (missing for more than 24h is an error, younger is a warning), every
    CHANGELOG release section needs a tag, and a GitHub API failure is reported
    as itself. The 2026-12-06 run read one such failure as "v0.3.1 has no
    Release page" for a release published in September: never state a
    remote-state cause without the `gh` call that shows it.
  - **The release scripts are tested, not trusted:**
    `bash scripts/test-release-scripts.sh` runs the cut (edits, rollback, every
    precondition), the verifiers and their guards on throwaway git fixtures
    (CI Build job and pre-push gate 16). Change a release script only together
    with that test.
  - **Standing rules no script can enforce for you:** verify each batch, then
    commit immediately (a long gate chain is one uncommitted window for the
    auto-commit daemon); never claim unpushed or green state without `git
    fetch` plus `git rev-list --left-right --count master...origin/master` and
    `gh run list` (the 11-day red window of 2026-10-14 to 10-25 and the
    `c0991da` red push both happened with all-local-green trees); fixes to
    released surfaces plan their release in the same change (the 2026-11-11
    gap); a new scheduled or master-triggered workflow joins
    `.github/watched-workflows.txt` in the same change (pre-push gate 12 and
    CI enforce it); a UI dependency bump is a dedicated change with a green
    browser suite and a pin-guard update.
  - The ritual, step by step: `docs/release-checklist.md`. The incidents behind
    these rules (v0.8.0 published before CI green, the v0.10.1, v0.12.1 and
    v0.12.0 re-cuts, the release-draft no-op, the v0.14.0 tag race):
    `docs/gotchas.md` and the 2026-12-05 and 2026-12-06 status reports.
- **erraudit blank-identifier policy** — response-writer discards are
  centralized in `writeBody` (handlers.go) with ONE reasoned
  `//nolint:erraudit`; `//nolint:erraudit // reason` is the sanctioned
  form; strip a directive only after a strip-and-rerun proves it
  suppresses nothing. Re-verification history: `docs/gotchas.md`.
- **go-structure-linter is skip-gated until the fleet bump** — BuildFlow's
  pinned v0.10.0 predates project-config support; the committed `.go-structure-linter.yaml`
  `flat` preset becomes effective the moment that lands (TODO_LIST Blocked
  row). Rationale: `docs/gotchas.md`.
- **go-auto-upgrade's samber/lo suggestions are a deliberate non-adoption**
  — zero runtime deps beats stdlib2lo's loops→lo rewrites; BuildFlow runs
  the migrators in-process and ignores `.go-auto-upgrade.json` (fleet-level
  gap). Details: `docs/gotchas.md`.
- **branching-flow skip history** — unskipped 2026-09-22 under the v0.6.2+
  severity cap; the original gate condition (24 PHANTOM_TYPE + 2
  BOOL_BLIND on the public option API, no scoping mechanism, `//nolint`
  ignored) is recorded in `docs/gotchas.md` in case it re-gates.
- **Detect-only advisories that are deliberate non-fixes** — bit-flag
  suggestions on the public option API (named bools win),
  go-humanize-linter's go-humanize suggestion (zero-deps policy; the two
  real H003 sites carry unscoped `//nolint:gohumanize` — colon-scoped form
  breaks nolintlint), jscpd's test-scaffolding flags (per-test isolation
  preferred). All report without gating — don't "fix" them into dependency
  additions or API churn. Full resolution state: `docs/gotchas.md`.
- **art-dupl clone baseline is a pinned pre-push gate (2026-10-25; MIGRATED
  2026-11-12 to the tool's native baseline/check CI mode)** — check 9 runs
  `art-dupl check --type-aware --exclude-pattern "*_test.go" --min-tokens 3
  --baseline-path reports/dupl/baseline.art-dupl.json .` and fails on any
  clone whose hash is NOT in the recorded baseline (one accepted entry,
  hash `431a125136df2408`: the 2-token `mapStatusToBadge`/`timelineBadgeType`
  `display.BadgeType` annotation pair in view.templ/status.go, different
  business rules, same return type; it sits below the `--min-tokens 3`
  floor so only real clones can trip the gate; its rationale stays in
  `reports/dupl/2026-10-25_art-dupl-baseline.txt` as the ledger). The
  migration reason: the `dev` build grew output filtering that silently
  broke the old gate — the parser counted `^found N clones:` shown-group
  markers, and the tool now suppresses groups ("Detected 53, 0 shown")
  so a clean tree read as 0 groups and failed against the 1-group
  expectation; DETECTION was unchanged (the full-suite calibration still
  reproduces exactly 53 groups). Test scaffolding stays excluded
  (`--exclude-pattern "*_test.go"`, the successor of `--ignore-tests`):
  the ~50 test-scaffolding groups are the documented non-fix above, and
  gating them would red every new test. Mutation-checked 2026-11-12: a
  synthetic 16-line duplicate pair fails the gate (exit 2), the clean
  tree exits 0. The 2026-10-25 dedup pass: 18 hand-rolled probe→dash→
  Start→cleanup fixture tails → `startDashboardFixture` helper;
  full-suite groups 57 → 53; the evidence-fixture cleanup that forgot
  `probe.Shutdown()` was fixed by the unification. The 2026-11-14 pass
  drove the user's aggressive `-t 2` scan (no excludes) to ZERO shown
  groups, with rendering equivalence verified old-vs-new via a fixed-SHA
  worktree diff: shared `changeDetector` (pusher shouldBroadcast + webhook
  fireOnChange — the fingerprint-then-lock idiom is one type now), shared
  `recordEvaluation` ingest (Observe + pusher tick), `fingerprintChecks`
  reuses `sortedCheckNames`, shared `normalizeRateLimit` clamp (both
  rate-limit constructors), `checkMetricLabel` (public-mode metric label),
  `parsePushInterval` delegates to `parseTimeout`, demo binaries share
  `internal/env.GetOrDefault`, the four operator endpoint links render
  through one `endpointLink` templ component driven by a derived link list
  (`endpointLinksFor` → single render loop; the golden battery caught and
  fixed a dead `?format=csv` link when the route is unset — the CSV href
  must be gated by an `Enabled` flag, not URL-non-empty), and the evidence
  fixture folds with go-health's own `Status.Rank` instead of a
  hand-rolled switch. No wire contract changed; render equivalence was
  verified by fixed-SHA worktree byte-diffs at each step — the only
  delta against the pre-pass page is three dropped inter-anchor spaces
  inside a flex-gap container (visual: none).
- **templ-generate runs in BuildFlow (owner decision 2026-11-24); its race
  with nix snapshots became harmless on 2026-12-04 (ADR-0007)** —
  `.buildflow.yml` was deleted by owner decision (its only active skip was
  templ-generate) so BuildFlow owns regeneration; the step invokes
  `go tool templ generate`, the go.mod pin (no version skew — the stamp guard
  covers that). buildflow 4381a1e runs nix-evaluating steps concurrently with
  the generator (verified live 2026-11-24 and again 2026-12-04: nix-build
  ingested the tree mid-regeneration and the treefmt-check derivation failed).
  That only ever mattered because generated files were formatted afterwards:
  since ADR-0007 regeneration leaves the tree byte-identical, so the order of
  templ-generate, nix-fmt and nix-build no longer changes any outcome here.
  Older history: the raw window was daemon-committed four times
  (`6bffd1a`, `dc85129`, `242f0b3`, `7f46dd7`), each redding CI Hygiene.
  Evidence + history: `docs/gotchas.md`.
- **Pasted failures may predate HEAD — check provenance before diagnosing**
  — before diagnosing any pasted test failure, `rg` the cited assertion at
  HEAD and compare commit timestamps (`git log -1 --format='%ci'`): the
  FuzzCSVExport seed#13 paste cited `fuzz_test.go:382` with a message that
  lives at `:389` post-fix — the failure was already dead at HEAD, and a
  line shift is the fastest stale-vs-broken tell (2026-10-30).
- **BuildFlow-adjacent tool traps** — (1) `erraudit nolint-audit` takes a
  DIRECTORY (`.`), not `./...`. (2) A stale erraudit binary fails with a
  bogus "updates to go.mod needed" — trust `erraudit version`, rebuild from
  HEAD. (3) Never run Go tooling while a buildflow run is active (torn
  go.mod/`*_templ.go` state) — MECHANICAL since 2026-11-05:
  `scripts/go-tooling-gate.sh` (pgrep + `/proc/PID/cwd` attribution; runs in
  OTHER repos are informational-only and don't block; unreadable cwd fails
  closed UNLESS the owner provably cannot traverse here — the reachability
  contract, below) is prepended to every flake app via mkApp, the devShell templ
  wrapper, the devShell `go` shell function, and pre-push check 0. Run the
  gate directly before any hand-invoked `nix develop -c go ...` that bypasses
  those paths (e.g. inside `bash scripts/<x>.sh`, which doesn't inherit the
  devShell function). **Gate reachability contract (2026-12-03)** — on a
  multi-user host every other account's cwd is unreadable (ptrace rules), so
  fail-closed alone let a sibling user's buildflow block all Go tooling here.
  A matched PID owned by a different non-root uid is informational when
  `tree_reachability <repo> <uid>` answers `guarded`: it walks the repo path
  component by component (owner, then named ACL entries under the mask, then
  other) and any component that admits the uid makes the path `open`.
  Everything uncertain stays blocking: root-owned PIDs, no `getfacl` on PATH,
  a `stat` failure, an open component. Inspect alone with
  `scripts/go-tooling-gate.sh reachability <path> [uid]`; the contract is
  pinned by `TestGoToolingGate_*` in `scripts_gate_test.go` (16 cases, skip
  when `getfacl`/`setfacl` are absent — `pkgs.acl` is on the devShell
  `runtimeInputs` for exactly that reason). (4) `go-mod-update` sweeps the UI pins — run
  local gates as `buildflow --build-mode dev --exclude go-mod-update` and
  check `git diff go.mod go.sum` after ANY buildflow run (the 2026-09-22
  sweep + revert: `docs/gotchas.md`). (5) The flake's nix-build steps fail
  on this machine with proxy DNS refusal — `--exclude nix-hash-fix
  --exclude nix-build-verify` locally, trust CI for flake builds. (6) A
  cache-served green is input-reverification, not execution proof — the
  2026-10-30 triage caught a previously-failed test-race "passing" in 6.1s
  from cache while the real race suite takes minutes; re-running a FAILED
  step must go uncached (`scripts/rerun-failed-uncached.sh` =
  `BUILDFLOW_NO_RESULT_CACHE=1 buildflow --failed-only`; raw go tests:
  `-count=1`) — a suspiciously fast green is the tell, so time it against
  `buildflow history`. (7) Tool timeouts under host saturation are
  transient: templ-fmt died at spawn with zero output at 23x its p95 while
  the 5-min load was 37; rerun once before investigating —
  `pre-push-checks.sh` now retries tool gates automatically when load >
  nproc (`PRE_PUSH_MAX_LOAD` overrides).

---

## Dependency Notes

### go-health (`github.com/larsartmann/go-health`)

Provides `Probe`, `Response`, `Check`, `Status` (v0.11.0 in go.mod, adopted 2026-12-04). The dashboard is a pure consumer — zero changes needed to go-health. v0.9.0 (adopted 2026-11-04 from the v0.8.2 pseudo-version, via a buildflow dependency run): `Check.Since` renamed to `Check.StatusSince` and `SanitizeResponse` to `CoerceValidUTF8` — call sites migrated mechanically; the WIRE field stays `since,omitzero`, so `/health` JSON is byte-stable (tests pin it). v0.10.0 (adopted 2026-11-04, same day, from its release notes): `DefaultRoutes()` now mounts `GET /version` and REQUIRES a `WithVersion` stamp (an un-stamped probe registering the defaults panics at `RegisterRoutes` — an endpoint answering `{"version":""}` would lie), and every default pattern is method-qualified (`GET /healthz` etc.) so registration can no longer conflict with common page-router shapes. THE DASHBOARD IS UNAFFECTED by both changes: it never registers go-health's `DefaultRoutes` (its own `dashboard.Routes` + `RegisterRoutes` wire the probe handlers directly), and the binaries' hand-wired `mux.HandleFunc("/version", health.VersionHandler(...))` stays the SANCTIONED hub pattern per the release notes (aggregate/federation carry no build identity; `VersionHandler` remains exported for exactly this). Zero call-site changes; full suite green on the bump:

- `Probe.CachedResponse() Response` — reads atomic cache, overlays shutdown flag
- `Check.StatusSince` (named `Check.Since` before v0.9.0) / `Check.DurationNanos` (since v0.2.0, additive, `omitzero` on the
  wire) — probe-observed state-entry time and executor-reported execution
  nanoseconds. Timing sources are opt-in: `NewWithDetailedCheck(fn)` (injector-free)
  or a `HealthRecorder` implementing `DetailedHealthRecorder` (`CheckDetail` is the
  raw outcome+duration report; classification stays with the probe). The raw
  samber/do injector path reports zero duration. The wire field is `duration_ns`
  (int64), not `time.Duration` — encoding/json/v2 cannot marshal time.Duration.
  The dashboard surfaces both in the check rows (HTML) and as
  `dashboard_health_check_last_duration_seconds` (metrics)
- `CoerceValidUTF8(Response) Response` (named `SanitizeResponse` before v0.9.0) — replaces invalid UTF-8 with U+FFFD;
  the dashboard applies it once at the response choke point (`currentResponse`)
  so every write seam (JSON, webhook, SSE, metrics, CSV) stays valid under
  jsonv2 semantics
- `StatusOff` (v0.5.1, bump `d84f11f`) — `"off"` marks a deliberately
  unconfigured dependency; pass-tier in Rank, never at the roll-up. The
  dashboard renders it as a neutral badge in the healthy group, excludes it
  from problem counts (alert scale, group roll-up, timeline direction) and
  from the evidence universe (can neither deviate nor sit unproven-green);
  `exhaustive` demands an explicit case in EVERY `health.Status` switch —
  new switches must decide off, not default it. Adopted end to end
  (2026-10-10): the example's `analytics` row (`health.Off` with
  `DEMO_ANALYTICS_URL` promoting it to a live `checks.HTTP` battery) +
  `TestBrowser_OffRowContract`
- `checks` battery package (v0.5.1) — `checks.Disk/Memory/HTTP` are plain
  `CheckFunc` implementations, warn-by-default; example rows: `disk-headroom` (pass),
  `memory-pressure` (warn with the REAL heap number), `analytics` via
  `checks.HTTP` when configured
- `NewWithHealthCheck(fn HealthCheckFunc, opts...)` — constructs a probe from
  a plain function, no samber/do injector involved (non-do apps use it +
  `dashboard.New` + `Start`/`Shutdown`; only `Register` needs the injector)
- `Probe.Status()`/`Alive()`/`Ready()`/`AwaitReady()` — cheap cached accessors
  available to consumers; the dashboard deliberately reads `CachedResponse`
  so the view, metrics, and change detection share one snapshot. GOTCHA
  (2026-10-10): `Ready()` is "not currently failing" — TRUE on the
  zero-value pass cache before any check ran, so `AwaitReady` passes
  instantly and proves nothing; startup gates must poll
  `StartupComplete()` (below)
- `Probe.StartupComplete()` — the ONE-WAY startup latch. Lazy: evaluated
  ONLY inside served `StartupHandler` requests (the kubelet's job); a
  process nobody startup-probes NEVER latches — the example's gate drives
  the evaluation in-process while polling
- `Probe.MarkShuttingDown()` / `WithShutdownGracePeriod` — two-phase drain:
  mark first (readiness → 503, refresh loop keeps serving), stop later;
  adopted in both binaries. `server.Shutdown` closes listeners immediately,
  so the example holds `DEMO_DRAIN_GRACE` (2s default) after the mark so
  LB health checks observe the 503
- `health.VersionHandler(v)` / `WithInstanceID(id)` — build/replica identity:
  `/version` on both binaries; `WithInstanceID(hostname)` stamps the example's
  `/health` JSON. Federation drops per-process scalars in the merge, so the
  hub gets `/version` only
- `Healthzer` optional capability (`Aggregate.Healthz()`) — combined-traffic
  handler (503 latch-unset/fail, 200 pass/warn); demoed via
  `Routes.Healthz = "/livez"` in the example's aggregate mode
- `Probe.RefreshInterval() time.Duration` — returns configured refresh interval
- `Probe.LivenessHandler()`, `Probe.ReadinessHandler()`, `Probe.StartupHandler()` — JSON HTTP handlers
- `aggregate` sub-package (since v0.1.0) — `aggregate.New(sources...)` merges N probes into
  one `Prober`-compatible surface for multi-service dashboards. Sources must have unique
  non-empty names; checks land namespaced as `source/check`. Sources must eagerly invoke
  their samber/do services or they silently health-check as pass (same gotcha as single probes).
  `Aggregate.SourceStatuses()` (v0.6.0) — per-source roll-up map, shutdown reported as
  fail per source; the dashboard consumes it through the optional `SourceStatuser`
  capability (below).
- `federation` sub-package (RELEASED; adopted) — `federation.New(remotes,
  opts...)` merges N remote go-health instances over HTTP into one
  `Prober`-compatible surface: merge-on-read (one parallel fetch per remote
  per read, 5s default timeout), checks namespaced `name/check`, dark
  remotes surface as `name/reachable` FAIL rows (never a silent freeze),
  `Check.StatusSince` survives the wire (wire name `since`), startup latches per remote on first
  successful fetch. go.mod pins the root module **v0.11.0** (2026-12-04; the
  one-pass `ReadView` release — see `ViewReader` in the design decisions;
  v0.10.0 pinned 2026-11-04, v0.8.1 notes kept for
  history): v0.5.x
  added `StatusOff`, `checks`, `VersionHandler`, `WithInstanceID`,
  `MarkShuttingDown` — all adopted here; v0.6.0–v0.7.0 unified the
  merge core with aggregate (shared `internal/merge` worst-of fold) and
  fixed federation rank ties (top-level `off` no longer flips the merged
  roll-up out of pass/warn/fail; the fold is order-independent). v0.8.x
  closed BOTH former upstream gaps — federation now implements
  `Healthz()`, `SourceStatuses()` and `MarkShuttingDown()` — so a hub gets
  the combined-traffic route when `Routes.Healthz` is set (503 once
  draining, pinned by `TestFederation_HealthzCapabilityForwarded`) and its
  source cards escalate like aggregate's (compile-time pinned in
  `sourcestatus_test.go`); `cmd/health-hub` now runs the two-phase drain
  (mark → `drainObservation` window → dashboard → server). Still true:
  per-process scalars are dropped by design, and federation has no
  evaluation hook (ADR-0003's `Observe` wiring belongs on the remotes).
  `cmd/health-hub` is the hub made
  runnable — env knobs are documented in that binary's package comment
  (`HEALTH_HUB_REMOTES`/`_TIMEOUT`/`_TREND`/`_METRICS`/`_PUSH_INTERVAL`/`_SSE_DRAIN`/`_ADDR`);
  the flake exposes `packages.health-hub`.

### templ-components (`github.com/larsartmann/templ-components`)

Provides `display` (Card, Table, Badge, StatCard, Grid), `feedback` (Alert with FeedbackType), `datastar` (LiveRegion, SDKScript), `layout` (Base with HTMXVersion="" to disable HTMX), `utils` (BaseProps). Pinned v1.28.0 with a HARD pairing requirement: templ-components ≥ v1.27.0 must pair with templ ≥ v0.3.1100 in go.mod AND the generator (this module pins templ v0.3.1118 alongside v1.28.0)(upstream release note; mixing generators and runtimes fails with `undefined` compile errors). Upgrade both together and regenerate via `go tool templ generate` only.

### go-datastar (`github.com/larsartmann/go-datastar`)

Lars's Datastar SDK built on go-sse. Provides `ElementsFromTempl(component, opts...)` to create element patches from templ components, `WithModeInner()` / `WithSelectorID()` for patch targeting, and `Patch.Event() sse.Event` to convert patches to SSE events.

### go-sse (`github.com/larsartmann/go-sse`)

Provides `Broadcaster[sse.Event]` (fan-out hub) and `Stream` (single SSE connection). The broadcaster is used internally by the pusher — one goroutine renders patches and broadcasts, N SSE connections subscribe and forward.

### samber/do v2 (`github.com/samber/do/v2`)

The DI container that go-health uses to discover health-checkable services. The Dashboard integrates with it at two levels:

- **Lifecycle interfaces** — `Dashboard` implements `do.HealthcheckerWithContext` (`HealthCheck(ctx) error`) and `do.Shutdowner` (`Shutdown()`), verified by compile-time assertions. When registered via `Register`, the Dashboard participates in container-wide `do.HealthCheck` and `do.Shutdown` cascades.
- **`Register(injector, probe, opts...)`** — Convenience function that creates the Dashboard and calls `do.ProvideValue`. Consumers who already have a `do.Injector` (required by go-health's `Probe`) can register the dashboard with a single call instead of manually wiring Start/Shutdown.
- **`injector.Shutdown()` returns `*do.ShutdownReport`** (not `error` directly, though it implements `error`). Always returns non-nil — check `report.Succeed` or `len(report.Errors)`, not `!= nil`.
- **Pre-commit hook guards drift-prone staging (2026-11-05)** — `.githooks/pre-commit`
  (activated by the fleet-wide `core.hooksPath=.githooks`) blocks commits staging
  `go.mod`/`go.sum`/`*_templ.go` without `SWEEP_OK=1` — the override IS the
  deliberate-change signal (dep bumps, paired templ regenerations). It also runs
  `scripts/check-changelog.sh` at COMMIT time (the lint is Go-free; last session's
  entry sat unvalidated until CI). Ordinary daemon sweeps of docs/scripts/source
  still commit; a sweep touching the trio now fails loudly instead of capturing
  drift (the 2026-09-22 and 2026-11-05 sweep incidents are the rationale).
