# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/),
and this project adheres to [Semantic Versioning](https://semver.org/).

`[Unreleased]` convention: new work accrues in the `[Unreleased]` section at
the top. When a version is tagged, the section is re-headed with the version
and date IN THE SAME CHANGE as the `Version` const bump and the tag (the
version-guard CI job fails otherwise). An `[Unreleased]` section may never
sit sandwiched between two released sections — at tag time it ships into the
cut or its contents wait for the next one; decide explicitly, never by
forgetting.

## [Unreleased]

### Compatibility

- Embedded assets revalidate on every use. Browsers now send a conditional
  request for `/health/app.css`, `/health/datastar.js` and `/favicon.svg` on
  each page load (304 when unchanged). Nobody needs to migrate; a proxy or
  CDN in front of the dashboard must pass `Cache-Control` and `ETag`
  through, or it will serve stale bytes.
- HUB: The health-hub page loads the Datastar SDK from the hub itself. Hub
  operators no longer need egress to cdn.jsdelivr.net for a live page, and
  a Content-Security-Policy in front of the hub no longer needs that origin
  (it still needs `'self'` and `'unsafe-eval'`). Set
  `HEALTH_HUB_EMBEDDED_SDK=0` for the previous behavior.

### Added

- Release tooling as tested scripts. `bash scripts/release-cut.sh <version>
  ["theme sentence"]` cuts a release in one command: it edits the Version
  const, re-heads the CHANGELOG, rolls the SECURITY.md supported-versions
  row and bumps the AGENTS.md status stamp, commits on a throwaway branch,
  runs the gates on the tagged tree, pushes the tag before master moves,
  and rolls everything back on any failure (scripts/release-cut.sh).
  `scripts/verify-release.sh` gained `pre` and `post` modes, `--wait` for
  CI, and a check that the Release body equals the CHANGELOG section.
  `scripts/release-notes.sh` prints a section as Release notes,
  `scripts/check-release-pages.sh` backs the nightly Release integrity
  workflow, and `scripts/check-version-guard.sh` is the one version guard
  for CI and the desk (on pushes it waits up to five minutes for the tag).
  `scripts/test-release-scripts.sh` exercises all of them on throwaway git
  fixtures (CI Build job and pre-push gate 16).
- CI Hygiene fails when the embedded stylesheet differs from the output of
  `nix run .#css`, and runs `scripts/check-shell.sh` (shellcheck plus
  shfmt, the style BuildFlow's shell format lane writes) over every script
  (`.github/workflows/ci.yml`).
- `nix run .#test` and `nix run .#test-race` end with a browser-suite
  verdict derived from the test events themselves: ran, skipped with the
  first skip reason, or no tests matched (`flake.nix`, `mkTestApp`).

### Changed

- Embedded assets (the stylesheet, the Datastar SDK and the favicon)
  answer `Cache-Control: public, max-age=0, must-revalidate` instead of
  `max-age=86400`. Their URLs are stable across binary upgrades while
  their bytes change; under the old policy a browser could keep serving
  the previous release's stylesheet or SDK for up to a day after an
  upgrade. Unchanged assets still answer 304 (staticasset.go,
  embedded_sdk_test.go).
- The default Datastar CDN script URL follows templ-components' pinned
  version instead of the deprecated `DatastarVersion1_0_3` constant, so
  the CDN fallback and the embedded bundle resolve to the same Datastar
  version (view.templ, csp_test.go).
- CI's Test job takes its Go version from go.mod like every other job; it
  was pinned to 1.27.1 while the rest ran the newest 1.27.x patch
  (`.github/workflows/ci.yml`).
- The devShell ships the flake's pinned `tailwindcss_4` and `shfmt`, so
  `nix develop -c bash scripts/build-css.sh` reproduces the committed
  stylesheet byte for byte, and Go-invoking repo scripts select their
  toolchain through `scripts/go-select.sh` (flake.nix,
  scripts/go-select.sh).
- Dependabot declares the UI family group first (a dependency joins the
  first group that matches it, so the UI modules used to ride the generic
  minor-and-patch group) and reads `deploy/docker-compose.yml` through the
  `docker-compose` ecosystem; the former `docker` entry for that directory
  failed every week with `dependency_file_not_found`
  (`.github/dependabot.yml`).
- The nightly Release integrity check reports a missing Release page by
  tag age (an error after 24 hours, a warning before), a GitHub API
  failure as itself rather than as a missing page, and a CHANGELOG
  release section that has no tag (scripts/check-release-pages.sh,
  `.github/workflows/release-check.yml`).
- HUB: The health-hub binary serves the embedded Datastar SDK by default
  (`/health/datastar.js`, same-origin, which also turns on the client-side
  filter); `HEALTH_HUB_EMBEDDED_SDK=0` restores the CDN script
  (cmd/health-hub/main.go).

### Fixed

- `scripts/release-cut.sh` could not carry SECURITY.md or the AGENTS.md
  status stamp, and its rollback left a tree the re-run rejected (two
  releases were cut by hand). Both are fixed, and the cut no longer holds
  an unverified release commit on master while the gates run (the v0.14.0
  tag race).
- `scripts/verify-release.sh` no longer exits with a usage error on
  `--wait`, retries a proxy that has not indexed a fresh tag yet, and
  reports an unexpected `go mod download -json` shape instead of failing
  inside a grep.
- `TestWebhookDeliveryMetrics` no longer depends on a timing race for its
  error delivery; the test forces the status transition
  (webhook_metrics_test.go).
- The committed stylesheet had been built by the host's Tailwind 4.3.3
  while the pinned build uses 4.3.5, and the two order the same CSS
  differently; the committed file is now the pinned build's output
  (assets/css/dashboard.css, flake.nix).
- `.gitignore` again re-includes the two tracked art-dupl baseline files
  that the regenerated buildflow-managed block had started to ignore.
- The release scripts' changelog reader stops at the first footer link
  definition, so the oldest release's notes no longer swallow the
  changelog footer (scripts/release-lib.sh).

## [0.15.0] - 2026-12-06

### Added

- The zero-config dashboard no longer loads Tailwind from the Play CDN: the library embeds a precompiled Tailwind v4 stylesheet (`assets/css/dashboard.css`, rebuilt with `nix run .#css` or `scripts/build-css.sh`) and serves it itself at the new `Routes.CSS` (default `/health/app.css`, honored by `WithRoutes`/`WithBasePath`/`RegisterRoutes`, ETag/304 like the other embedded assets). The page needs no third-party origin and no `style-src 'unsafe-inline'`; `WithCSSPath` still replaces it with a consumer-supplied stylesheet. A render-coverage test pins that every class the page and its SSE patches emit has a rule in the embedded stylesheet, and a browser test verifies the computed styles under the self-hosted setup.

### Changed

- **UI dependency set adopted (2026-12-06)** — templ-components v1.28.0
  (root, datastar, utils, icons), templ v0.3.1118, go-datastar v0.7.0 with
  static v0.8.0. The full suite, headless-browser suite included, is green
  on the bumped set; the rendered drift is whitespace only (two
  inter-element spaces from the new generator). Consumers whose compiled
  CSS predates v1.28.0 should rebuild their stylesheet.

### Fixed

- Nothing yet.

## [0.14.0] - 2026-12-05

### Added

- **One probe read per render (`ViewReader`, 2026-12-02)** — probes that
  implement the optional `ReadView() (health.Response,
  map[string]health.Status)` capability (go-health's federation `Prober`
  since v0.11.0) are read exactly once per render on both render paths
  (initial HTML and SSE patches). Before, a federated hub paid two full
  fetch passes per render (one HTTP GET per remote each) and could mix two
  instants: rows from pass one, card verdicts from pass two. Probes
  without the capability keep the two-read path, so nothing changes for
  consumers on older go-health releases. Pinned by
  `TestProbeView_OneReadPerRender` / `TestProbeView_LegacyProbeKeepsTwoReads`,
  and against the real federation `Prober` by
  `TestFederation_PageRenderCostsOneFetchPerRemote` /
  `TestFederation_ProbeViewSinglePass` (fetch-counting remote).
- **go-health v0.11.0 (2026-12-04)** — pin moved from v0.10.0 to consume
  federation's `ReadView`; no call-site change (additive release, wire
  format untouched).
- **Per-source-card collapse (2026-12-02)** — in `GroupBySource` mode every
  pass-status card with at least `WithHealthyGroupCollapse` rows (default
  8) now renders as a closed `<details>` section, each under its own
  collapse-persistence key (`health-source-<title>-collapsed`). A
  120-check hub no longer renders every green table expanded. Problem cards
  never collapse; small pass cards stay open by default and can be folded
  by hand; keys derive from the post-anonymization title, so public mode
  stays generic. `WithHealthyGroupCollapse(0)` opts out.
- **NixOS module runtime options (2026-12-02)** — `services.health-dashboard`
  gained `metrics` (off by default), `pushInterval` (`2s`), `sseDrain`
  (off), `timeout` (`5s`), `clientTlsCa` and `httpProxy`, mapping onto the
  hub's `HEALTH_HUB_*` variables. Until now the deployed hub could not
  expose `/health/metrics` through the module at all.
- **Brand mark** — go-health-dashboard has its own logo
  (`assets/logo/go-health-dashboard.svg`: a monitor pulse over the three
  status badges) instead of a borrowed Lucide heart. It ships as the
  embedded favicon (`/favicon.svg`, simplified variant), renders beside the
  page title (sourced from the configured favicon route, so `WithBasePath`
  and `WithRoutes` move it with the route), and is exported as the
  package's `passthru.brandAssets` so downstream deployments (SystemNix's
  PapDashboard services tab) show the project's own tile logo instead of a
  generic glyph. `TestBrandAssetsSync` pins the embedded copy to the
  canonical asset; `TestBrandAssetsSelfContained` forbids `currentColor`
  and CSS custom properties in an asset served outside the dashboard's DOM.
  The page-title mark carries intrinsic `width`/`height` (36px, the `h-9`
  box) so it cannot render at the SVG default size before CSS loads or on
  a page whose stylesheet lacks the utilities (that default was 512px and
  pushed the 375px layout into horizontal overflow, caught by
  `TestBrowser_MobileViewport`).
- **Native OIDC login** (`dashboard.WithOIDC`, plus the
  `HEALTH_HUB_OIDC_*` environment family for the `health-hub` binary and
  a `services.health-dashboard.oidc` submodule for the NixOS module):
  the whole browser dance against any OIDC-compliant issuer —
  authorization code + PKCE S256, id_token verification via the issuer's
  JWKS, a userinfo fallback for issuers whose tokens carry no profile
  claims, an optional group gate, and a stateless HMAC-sealed session
  cookie. Stdlib only, zero new dependencies. Unauthenticated browsers
  redirect to `/oidc/login`; JSON-negotiating requests get a clean 401;
  login failures render typed codes (`discovery`, `stale`, `exchange`,
  `token`, `unverified`, `group`, `config`); `/oidc/logout` clears the
  LOCAL cookie only (the issuer session is never ended); kubelet probes
  stay public (`WithMiddleware` never wraps them). The NixOS module reads
  both secret files directly as a static `health-dashboard` service user
  (deployment grants the group read, 0640 root:health-dashboard shape)
  and fences egress with the optional `egressCidrs` (IPAddressAllow
  loopback + pins) for issuers behind split-horizon DNS on the same host.
- SSE connection lifecycle metrics (`dashboard_sse_connections_opened_total`
  / `_closed_total`) and the watchdog gauge
  (`dashboard_pusher_last_tick_seconds`) — operators see live/leak state
  and can alert before the do.HealthCheck staleness verdict (M13).
- Rate-limit observability (`dashboard_ratelimit_429_total` +
  `dashboard_ratelimit_retry_after_seconds`), ±10% jitter on
  `WithMaxConnectionLifetime` (reconnect herds spread), and `Retry-After`
  on connection-limit 503s (M14/M15).
- `WithPerIPRateLimit`: per-remote-address token buckets with the shared
  limiter's 429 shape and metrics family; RemoteAddr-keyed only, idle
  buckets swept past 4096 entries (M16).
- `WithRequestLogging`: opt-in structured slog line per dashboard-owned
  request (method, path, status, duration, remote addr); probe endpoints
  stay unlogged (M17).

### Fixed

- **Pre-push gate 9 and the release triage script work in daemon-committed
  repos.** The art-dupl baseline (`reports/dupl/baseline.art-dupl.json` and
  its rationale ledger) was gitignored, so gate 9 hard-failed (exit 2,
  missing baseline) on every fresh clone; both files are tracked now. The
  gate also passes `--min-tokens 3`, because the host tool v0.9.1 reports
  1-token "clones" (a lone `display.BadgeType` annotation) as new groups
  on an unchanged tree; real 21-line twins still fail it.
  `scripts/release-assess.sh` classified releases by commit prefix alone,
  which reads every change in this repo as `chore` and suggested a patch
  for a minor's worth of `Added` entries; the `[Unreleased]` changelog is
  now a second signal and the higher level wins (Added/Changed → minor,
  Fixed → patch, placeholders only + chores → no cut).

- **Embedded assets revalidate instead of serving stale bytes (#40, part 2).**
  `/health/datastar.js` and `/favicon.svg` now send a strong `ETag` (quoted
  SHA-256 of the body) and answer `If-None-Match` with `304 Not Modified`
  and no body (plain, weak, list and wildcard forms). Before, the URL was
  unversioned with `max-age=86400` and no validator, so a browser could hold
  a pre-release SDK bundle for a day and then had no cheap way to confirm it
  changed. The `Cache-Control` policy is unchanged; the Play CDN default
  (issue #40, part 1) is still an open decision.

- **Badge tooltips no longer all open at once.** The evidence disclosure
  tooltip flipped open on Tailwind's unnamed `group-hover` /
  `group-focus-within` variants, which match ANY `.group` ancestor — and
  the healthy group renders inside `CollapsibleSection`, whose
  `<details class="group ...">` wraps every healthy row. Hovering (or
  focusing) anything in the healthy section therefore opened EVERY
  tooltip in it. The disclosure now scopes its flip to a NAMED group
  (`group/badge` wrapper, `group-hover/badge:block` +
  `group-focus-within/badge:block` tooltip), so only the hovered/focused
  badge's own tooltip opens. Consumer CSS must be rebuilt so the named
  variants compile (Tailwind ≥ 3.2 syntax; the Play CDN path needs no
  action). Pinned by the runtime isolation test
  `TestBrowser_TooltipDisclosureIsolation`.

- `nixosModules.default`: the OIDC deployment no longer rides
  `LoadCredential` — the module now runs a static `health-dashboard`
  user/group and points `HEALTH_HUB_OIDC_{CLIENT,SESSION}_SECRET_FILE`
  at the configured files directly. The credential indirection could
  never work for root-owned secret sources: systemd's credential copy
  preserves the source mode, so a `0600 root` file lands unreadable for
  the unit's (dynamic) user and the hub crash-loops with `permission
  denied` on `client-secret` — the health.artmann.tech hub's exact
  never-green signature (start-limit-hit within 15s of boot). The
  secret-file options moved from `str` to `path` (a same-shape absolute
  string still coerces); deployment glue (an ownership heal granting
  0640 root:health-dashboard) moves to the consumer, matching the
  direct-secret-read doctrine used by the other services on that host.

- Post-cut changelog backfill for three v0.13.3 changes whose entries were
  omitted at tag time (the code rode the release train via the auto-daemon;
  the entries were written after the publish) — the released CHANGELOG is
  otherwise accurate:

  - `nixosModules.default` now defaults `services.health-dashboard.package`
    to this flake's hub package (capture-at-definition), so the documented
    usage (`enable` + `remotes`) evaluates standalone — previously eval
    died with "option services.health-dashboard.package accessed but has
    no value" (found by the 2026-11-12 boot-smoke).
  - `scripts/verify-release.sh` step 5 excludes bot updater runs
    (`event=dynamic`, e.g. dependabot's per-ecosystem "Update #N" jobs)
    from the release-commit CI-green check — a failing /deploy dependabot
    update sat on an otherwise-green release commit and failed the gate
    for nothing (a post-push field-set correction landed after v0.13.3).
  - Pre-push gate 9 (art-dupl clone baseline) migrated to the tool's
    native `baseline`/`check` CI mode
    (`reports/dupl/baseline.art-dupl.json`): the `dev` build's output
    filtering silently broke the old shown-group parser (detection
    unchanged — the full-suite calibration still reproduces the same 53
    groups; "0 shown" was suppression, not absence). Mutation-checked: a
    synthetic 16-line clone fails the gate, the clean tree passes.

### Changed

- `.docs-gates.json` `audit_max` lowered 87 → 76 (2026-11-12 drain): the
  eleven-item open cluster in the 2026-08-08 docs-health-audit report is
  annotated resolved / won't-implement with current-tree evidence (gosec
  app, coverage floor run, README screenshots, metrics, public mode,
  dependabot config; auth and PDF as documented non-goals), and the two
  live wishes (coverage badge, OG metadata) are harvested into ROADMAP.
- Internal deduplication pass drove the aggressive `-t 2` clone scan to
  zero with no behavior change: the SSE pusher and the webhook notifier
  share one `changeDetector` (the status+fingerprint transition rule),
  both evaluation-ingest paths share one recording helper,
  `fingerprintChecks` reuses the metrics' sorted-name helper, both
  rate-limit constructors share one clamp floor, the public-mode metric
  label is one method, `parsePushInterval` delegates to `parseTimeout`,
  the demo binaries share `internal/env.GetOrDefault`, the four operator
  endpoint links render through one templ component driven by a derived
  link list, and the evidence fixture folds with go-health's own
  `Status.Rank`. The only rendered delta is three dropped inter-anchor
  spaces inside a flex-gap container (verified byte-diffed old vs new);
  no wire contract changed.
- Generated templ files are generator-owned (ADR-0007, 2026-12-04):
  `*_templ.go` is committed exactly as `go tool templ generate` writes it
  and the flake's treefmt programs skip it, so regeneration is idempotent
  and `nix fmt` no longer has to run after `templ generate`. Until now
  every regeneration (BuildFlow, the flake apps, the templ language
  server) left an unformatted window that the auto-commit daemon captured
  four times, redding the CI Hygiene job each time.
- `TestBrowserHostLock_SerializesAcrossDescriptions` pins the cross-process
  browser lock on a private lock path. The shared host lock always has
  queued waiters during a browser run and Linux hands a released flock to
  a waiter at once, so the test failed CI's Browser job on a scheduling
  coin-flip ("contender could not acquire after release").

## [0.13.3] - 2026-11-12

### Added

- NixOS module for the health-hub federation dashboard:
  `flake.nixosModules.default` (`nix/nixos-module.nix`) wraps the hub
  binary in a stateless systemd service configured via
  `services.health-dashboard` (`enable`, `remotes`, plus the hub knobs).
  Binds loopback by default — check names and error strings are internal,
  so the raw port must not reach an unauthenticated network; front it with
  your own reverse proxy for remote access. Module verified by evaluation
  plus the CI flake build; the unit's boot behavior is pending a smoke test
  (TODO_LIST).
- `.docs-gates.json` with `audit_max: 87`: the docs-gates annotate/audit battery
  is green fleet-wide; the 87-item pre-canon audit backlog (August-era reports)
  is pinned and drains via the TODO_LIST "Drain the docs-gates audit-all
  backlog" row instead of holding the battery red.

### Changed

- Documentation-gates repair sweep: status-report annotations brought to the
  canonical verdict vocabulary (`done at`/`resolved`/`decided`/`moot`), the
  759 malformed `| ~~ |` marker cells closed to the canonical `~~ ~~` form,
  whole-row table strikes re-struck per cell, inline-code spacing fixed, three
  reports archived with Live-remainder banners and an archive-manifest entry,
  and four unharvested items routed to their TODO_LIST rows.

### Fixed

- CI: `.github/workflows/ci.yml` gained the top-level `permissions:
  contents: read` block (fleet cue-policy requires it; every sibling workflow
  already carried one).
- Master carried a daemon-swept dependency bump (chromedp v0.21.0→v0.23.0 +
  cdproto v0.159.2, go-sse v0.6.2→v0.7.0, go-datastar v0.6.3, and a-h/parse to
  a 2026-10-27 pseudo-version) that broke `go tool templ` compilation (templ
  v0.3.1100's jstokenizer cannot build against a-h/parse ≥ 2026-10-27) and
  violated the deliberate UI/runtime pins. Pins restored to the v0.13.2 set
  (the sha256s in go.sum included); treat a-h/parse as pinned until templ
  upgrades its own requirement.
- Connection pill showed all three states at once (#31): the pre-rendered
  Reconnecting/Offline spans carried Tailwind's `inline-flex` display class
  alongside the `hidden` attribute, and an author-level display declaration
  beats the UA stylesheet's `[hidden]` rule — while the browser harness's own
  compensating `[hidden] { display: none !important; }` rule masked the bug
  in every local run. Visibility now rides the hidden/inline-flex class pair
  (the row filter's doctrine); the attribute stays in sync as the semantic
  marker and the e2e attribute state-machine contract. The browser probe
  asserts exactly-one-visible state via computed style and the harness CSS no
  longer carries the compensating rule, so this class of bug cannot hide.
- `<html>` now carries `data-nonce="<nonce>"` when a CSP nonce is wired (#23):
  the Datastar SDK reads the page nonce from the root element to evaluate its
  expressions without the `new Function` path, which a strict CSP forbids.
  The nonce value was already forwarded to every script tag; only the root
  stamp was unreachable from both the library's `View()` literal and the
  consumer. Pages served without a nonce stay byte-identical (nil
  attributes).

## [0.13.2] - 2026-11-05

### Added

- README "Compatibility Policy" section (v1.0-readiness criterion 3): semver
  discipline stated explicitly — patch releases never break, minor releases
  may break only with a CHANGELOG Compatibility note, deprecations run one
  full minor ahead of removal, the support line is the latest minor, and
  v1.0 is a freeze owned by the ROADMAP criteria. The push fingerprint
  contract (below) is the worked example of the format-change discipline.
- Webhook HMAC signing: `WithWebhookHMAC(secret)` authenticates deliveries to
  receivers — HMAC-SHA256 over `<timestamp>.<body>` delivered as
  `X-Health-Dashboard-Signature: sha256=<hex>` plus
  `X-Health-Dashboard-Timestamp` (unix seconds). Opt-in and stdlib-only;
  empty secret (default) leaves deliveries unsigned, and user-supplied
  `WebhookHeaders` are unaffected. Receivers verify by recomputing the HMAC
  over the raw body with `hmac.Equal` and rejecting stale timestamps.
- Mechanical buildflow gate for Go tooling: `scripts/go-tooling-gate.sh`
  attributes buildflow processes via `/proc/PID/cwd` and exits 1 while a run
  is active in THIS repository (runs in other repos are informational; an
  unreadable cwd fails closed). Wired into every flake app, the devShell templ
  wrapper, the devShell `go` shell function, and pre-push check 0 — the
  attention-enforced "no Go tooling during a buildflow run" rule now fails
  mechanically instead of by memory.

### Changed

- The push fingerprint format is now a pinned, documented contract (resolves
  the 0.4.0-era "pending a versioning decision"): the sorted, length-prefixed
  `name/status/error` serialization is frozen byte-exactly by golden-vector
  tests, the function doc declares any format change a breaking change
  (CHANGELOG note + minor-version bump), and README states the guarantee.
  No behavior change — the format is exactly what 0.4.0 shipped.
- Dependency bumps adopted in-tree (dependabot PR #22 auto-closed as
  superseded by the templ paired adoption; PR #24's scope): chromedp/cdproto
  v0.158.4 → v0.159.1 and prometheus/common v0.72.1 → v0.73.1, with the
  vendorHash moved in the same change and the health-hub FOD verified green.

### Fixed

- `Shutdown` now stops the SSE push loop goroutine (issue #14). The loop
  previously ran on the `ctx` passed to `Start` and nothing cancelled it, so
  a `Shutdown()` call leaked one ticking goroutine per dashboard — it kept
  reading the probe cache, accruing trend/evidence samples, and broadcasting
  into the already-closed broadcaster (silently dropped) for the life of the
  process. The loop now runs on an internal child of `Start`'s ctx that
  `Shutdown` releases after the broadcaster close; cancelling the caller's
  ctx also stops it, and `Start`/`Shutdown` remain safe to call in cycles.
  Pinned by `TestShutdown_StopsPusherLoopGoroutine` (8 Start/Shutdown cycles:
  a leak is +8 permanent goroutines against ±2 sibling churn, counted via an
  attributed `(*pusher).start` stack scan; mutation-checked) and soaked
  green under the full-package `-race -count=3` run (root package 72.5s,
  2026-11-05).
- The SSE heartbeat-leak watchdog test (`TestShutdown_HeartbeatGoroutinesExit`)
  no longer false-fails under loaded CI: its leak signal is now the count of
  goroutines actually running go-sse's per-connection `Heartbeat` loop
  (attributed, sibling-noise tolerant) instead of a process-wide
  `runtime.NumGoroutine` baseline, whose +2 slack over a ~190-goroutine
  package baseline read +11 unrelated parallel-fixture churn as a leak while
  the dashboard's own subscribers had already drained to zero. The scan's
  FAIL path is now pinned permanently by
  `TestHeartbeatScan_DetectsAndDrainsOneConnection` (one live connection →
  the scan must see its heartbeat; Shutdown + close → back to the
  sibling-noise floor; mutation-checked: blinding the frame match fails
  loudly with "scan went blind").

## [0.13.1] - 2026-11-04

The green-CI re-cut of v0.13.0 (whose tag commit red on the CHANGELOG
structural lint — the v0.12.1 precedent), shipping the same-day wave:
the master-red-alert watchdog, the CI nix-build job (which caught real
vendorHash drift on its first run), `RecommendedCSPStrict`, the
templ-components v1.27.0 + templ v0.3.1100 pairing, go-health v0.10.0
(the routes release), and the CI-verified aggregate-page axe audit.

### Added

- `RecommendedCSPStrict(nonce)`: the hardened variant of the verified
  policy — `base-uri` tightens from `'self'` to `'none'` and
  `frame-ancestors`/`form-action` pin to `'none'` (neither falls back to
  `default-src`, so the base policy leaves them permissive). Replaces the
  strip-and-reappend patch strict consumers (go-taskqueue) had to carry,
  which CSP's first-occurrence-wins semantics make impossible to express
  by appending. The dashboard page runs unmodified under it; the base
  `RecommendedCSP` bytes are unchanged.
- Master-red-alert watchdog (`.github/workflows/master-red-alert.yml` +
  `scripts/check-master-green.sh`): every completed CI run of master and
  a nightly sweep turn a red default branch into an open tracking issue
  (secretless — the workflow's own `GITHUB_TOKEN`; paging happens via
  GitHub notifications). A green-recency detector on the sweep also fires
  when CI has not been green for 3 days, covering the silently-dead-CI
  class. Fleet precedents: templ-components' master-red-alert and
  go-cqrs-lite's sentinel; closes the 11-day red-window blind spot.
- CI `nix-build` job: builds the flake's default package (the health-hub
  `buildGoModule` FOD) on every push, so vendorHash and FOD drift are
  caught remotely — the 2026-10-15..10-25 vendorHash drift and the guard
  cold-cache class were both invisible to the plain-go CI jobs.
- Pre-push remote-state gate now also watches the Nightly Flake Canary
  conclusion: a red timing-flake leg (race/shuffle/count=5) is invisible
  to the per-push suite, so the desk gate surfaces it.
- Fleet `sort | tail -1` anti-pattern audit over the sibling repos'
  gate/release scripts: clean — every version pick already uses
  `--sort=-v:refname` or `sort -V`; the plain-collation form was found
  only over fixed-format `go tool cover` output, where it is safe.

### Changed

- Adopted the paired UI-toolchain wave (templ-components v1.27.0 +
  templ v0.3.1100): the release notes require the two to move together
  (the v0.3.1100 generator emits `templruntime.NewAttributeExpression`,
  which older templ runtimes do not provide), so the bump, the
  regeneration, and the pin-guard audit landed in one change. No
  rendered markup changed for the dashboard's component set.
- Adopted go-health v0.10.0 (the routes release) the day it shipped:
  its breaking changes — `DefaultRoutes()` mounting `GET /version` with
  a mandatory `WithVersion` stamp and method-qualified default patterns
  — do not touch this dashboard, which registers its own
  `dashboard.Routes` and keeps the hand-wired `VersionHandler` the
  release notes explicitly sanction for hub processes. Zero call-site
  changes; the wire format of `/health` is unchanged (pinned by tests).

### Fixed

- Nothing yet.

## [0.13.0] - 2026-11-04

The coordinated-wave release: adopts go-health v0.9.0 (the
`Check.StatusSince` rename and branded `InstanceID` end-to-end) and
templ-components v1.26.0 (amber warning palette), and ships the
2026-11-04 gates-and-truth batch: computed WCAG contrast verdicts,
content-asserting screenshot tests, the templ stamp guard, and a
release-draft workflow that can no longer silently skip draft creation.

### Compatibility

- The module graph now requires go-health v0.9.0 (renamed
  `Check.StatusSince`, branded `health.InstanceID`). No dashboard API
  changed; consumers pinning go-health v0.8.x must move to v0.9.0 in
  the same bump.
- Warning badge and alert palette migrate yellow → amber
  (templ-components v1.25+): integrators rendering the dashboard page
  inside their own app MUST recompile their Tailwind CSS after
  upgrading (see README "The CSS contract"). JSON, webhook, and
  metrics surfaces are unchanged.

### Added

- templ generator stamp guard (`scripts/check-templ-stamps.sh`): every
  committed `*_templ.go` stamp must equal go.mod's templ pin, the `tool`
  directive must exist, and no `replace` may target the generator module.
  Wired into the CI Build and Hygiene jobs (the Hygiene job also lost its
  dead `go install templ@v0.3.1020` step, which put a STALE binary on PATH)
  and into the local pre-push gate. Catches the 2026-10-25 skew-incident
  class at the desk.
- Bare `templ` inside the devShell now proxies to `go tool templ`
  (flake.nix wrapper), so the sanctioned invocation is also the lazy one —
  the stale system binary can no longer shadow the pinned generator
  interactively.
- Remote-state pre-push gate (warning-only): `git fetch` + unpushed-commit
  count + the last `ci.yml` run conclusion on master, so red-remote and
  unpushed state are part of the gate instead of the operator's memory.
  Never fails offline; warns loudly instead.
- `TestWCAG_StatusPaletteContrast` (contrast_test.go): every WCAG AA
  verdict for the status palette is now COMPUTED from the Tailwind v3
  palette constants (verified against upstream `colors.js`), replacing
  four hand-maintained copies that had already drifted — the dark-contrast
  research note claimed gray-500 on white ≈ 7.5:1; the true value is
  4.83:1 (correction recorded in the note and ADR-0006 annotated). The
  test pins both directions: safe pairs must clear 4.5:1, the banned
  -600 tones must stay below it.
- Screenshot capture tests assert content, not bytes: all four README
  captures now wait for the expected DOM text (banner verdict, check
  names, error strings, source-group rows) and the requested theme class
  before writing the PNG — a broken render can no longer ship as a valid
  screenshot. The first CI run of the guard caught its own wrong
  expectations (the light fixture's roll-up is warn, and healthy rows
  hide inside a collapsed `<details>` whose content `innerText`
  excludes); expectations now assert only deterministic content, and a
  timeout dumps the actual body text.
- README "Installation" section (`go get` + `nix run ...#health-hub`).
- Release-draft workflow: the existence probe no longer masks the 404
  (the old `--jq '.draft' || echo absent` pattern made jq succeed on the
  error JSON, print null, match no case branch, and silently exit 0 — no
  draft was ever created for ANY tag), the state value is asserted with a
  loud catch-all, and a SECURITY.md supported-versions freshness check
  mirrors pre-push gate 7 at the release moment.

### Changed

- go-health pseudo-version → released v0.9.0: `Check.Since` renamed to
  `Check.StatusSince` and `SanitizeResponse` to `CoerceValidUTF8` (call
  sites migrated mechanically; no dashboard API change). Arrived via a
  buildflow dependency run and adopted after build + full test suite
  verification.
- templ-components v1.24.0 → v1.26.0 (pins + guard in one change). Rendered
  drift: the warning badge and alert palette migrates yellow → amber
  (`bg-amber-100 text-amber-800` + darks); `groupCountTone` follows in the
  same change so the page ships one warning palette, not two. Integrators
  MUST recompile their Tailwind CSS after upgrading (see README "The CSS
  contract"): consumers whose builds resolve templ-components ≥ v1.25 via
  their own dependency graphs already render amber today.
  No JSON/webhook/metrics surface changes.

### Fixed

- Committed generated templ output restored to the canonical fmt shape
  (raw generator output had landed via a mid-edit daemon commit, turning
  the CI Hygiene drift check red; rendered HTML byte-identical).

## [0.12.2] - 2026-10-30

The dependency-alignment release: templ-components v1.24.0 (a11y markup
drift), go-health v0.8.1, the chromedp v0.21 test migration, and the
health-hub two-phase drain. No new library API; rendered markup gains only
the Table scroll-wrapper `role="region"` attributes, and the CSV/export
wire surfaces are byte-identical.

### Changed

- Adopted templ-components v1.24.0 (a11y-focused release): `display.Table`
  scroll wrappers now render `role="region"` (plus `aria-label` when a
  caption/label is set — the dashboard passes neither, so its rendered
  markup gains only the region roles); the 7 render goldens were
  regenerated and the `check-ui-pins.sh` guard pins updated in the same
  change. The local browser-suite half of the adoption ceremony could not
  run (host Chromium cannot load http(s)); CI's browser job carries the
  runtime verification.
- Browser test suite migrated to the chromedp v0.21 API (generic
  `Run`/`Evaluate`, `remote.NewAllocator`, `Events` iterators,
  `captureScreenshot` helper) and now self-skips in ~12s with a named
  reason when the host's Chromium cannot complete an http(s) load,
  instead of burning the timeout per test.
- `cmd/health-hub` runs the real two-phase drain against federation
  (`MarkShuttingDown` → 2s observation window → dashboard → server), now
  that go-health v0.8.1 exposes it upstream.

### Fixed

- Nightly fuzz green again: `FuzzCSVExport`'s round-trip assertion parsed
  rows with a naive comma split, so two legitimate exporter behaviors —
  `csv.Writer` quoting fields with leading whitespace (Excel-safe) and
  `exportCSVField` neutralizing formula-starter statuses with a leading
  `'` — failed the invariant on non-bugs (corpus 8643a79bab153d1b, two
  red nightlies in a row). The assertion now parses the export via
  `encoding/csv` — the parser any consumer uses — and accepts the status
  or its neutralized form; seeds pin `" "`, `"\t"`, and `"trailing "`.
  Test-only: exporter output is unchanged.

## [0.12.1] - 2026-10-25

Re-cut of v0.12.0 with a green tag commit: the v0.12.0 tag's commit
failed CI's CHANGELOG structural lint (no standing `[Unreleased]`
section remained above the cut and the `[0.12.0]` footer link
definition was missing — the same failure class v0.10.1 re-cut for).
No code changes; consumers on v0.12.0 do not need to move.

### Fixed

- CHANGELOG structure: restored the standing `[Unreleased]` section
  above the cut and added the missing `[0.12.0]` footer compare-link
  definition (plus the stale `[Unreleased]` base, two releases behind).

## [0.12.0] - 2026-10-25

The UI-batch + hardening-train release: a more honest and more accessible
dashboard (touch/keyboard evidence disclosures, status filter chips,
severity-toned group count chips, latency budget tooltip), two
security/robustness fixes (CSV formula injection neutralized, torn-HTML
render eliminated), the root causes of an 11-day red-CI streak fixed with
new gates, and a fixture dedup that shrank the test surface by 235 lines.

### Fixed

- **CSV export was spreadsheet-formula-injectable.** `/health/export?format=csv`
  wrote fields with bare `fmt`-style concatenation — a check or status string
  like `=HYPERLINK(...)` or `+cmd|...` would execute when an operator opened
  the export in Excel/LibreOffice. The export now writes through stdlib
  `encoding/csv` (RFC-4180 quoting) and prefixes `'` onto any field starting
  with `= + - @` or whitespace; normal rows stay byte-identical. Pinned by
  `TestExportHandler_CSVFormulaInjectionNeutralized`.
- `HealthCheck` carried a dead `push.interval > 0` guard —
  `resolvePushInterval` already guarantees a positive interval (configured >
  probe > 2s default, now pinned by `TestResolvePushInterval`); the redundant
  condition was removed with an explanatory comment.
- **The client-side filter's "no services match" hint was inverted**: the
  hidden-class expression kept the hint hidden exactly when nothing matched
  the query and revealed it once a typed query was cleared. The expression
  is now an undefined-safe miss-negation (and gains status-filter miss
  clauses), pinned by `TestFilterEmptyExpr` and browser-verified end to end
  in `TestBrowser_StatusFilterChips`.
- **The package's test build was broken at HEAD**: an auto-daemon go.mod
  bump (`93d13fd`) moved chromedp v0.16.0 → v0.21.0 (a generics API
  rework: `Run[T]`, `Do`, `remote.NewAllocator`, `ListenTarget` removed)
  without migrating the ~100 browser/screenshot test call sites. go.mod
  pins chromedp v0.16.0 + its matching cdproto again until the migration
  happens deliberately; the incident and the probe-methodology lessons
  are recorded in `docs/gotchas.md`.
- `scripts/verify-release.sh` section 1 picked the remote tag sha with a
  `sort -u | tail -1` heuristic, which only worked when the peeled commit
  sha happened to sort above the annotated tag-object sha (v0.11.0's didn't
  — the release was correct, the checker lied). The peeled `^{}` line is now
  preferred explicitly, falling back to the plain ref for lightweight tags.
- **CI was red for 11 days (2026-10-14 → 2026-10-25) on two stacked causes,
  both fixed.** (1) The 10-15 auto-daemon sweep moved templ-components
  v1.21.0 → v1.23.0 while the pin guard still expected v1.21.0 (guard
  updated 2026-10-25 with the re-audit). (2) The guard's SDK-bundle hash
  check failed on every runner's cold module cache with "run
  `go mod download` first" instead of downloading — the guard now
  self-heals by downloading the `go-datastar/static` module on a missing
  bundle and fails only if it is still absent (verified warm, cold-cache
  simulated, and green in CI on `e8eeefa`).
- **The `health-hub` flake package carried only `meta.mainProgram`**, which
  the fleet flake-meta-checker rejects (error-severity gate exit 69). The
  package now carries a full meta block (description, homepage, license,
  maintainers, platforms, mainProgram) and all 11 flake apps get a
  `meta.description` via a shared `mkApp` helper.
- **SECURITY.md's response-time wording was invisible to the securitymd
  validator** ("acknowledgement within 3 business days" matches none of its
  accepted phrasings). Reworded to "initial response within 3 business
  days" — commitment unchanged, wording now machine-recognized.
- **Torn HTML pages + `superfluous response.WriteHeader` noise when the
  HTML render failed mid-stream.** The `/health` handler streamed the page
  straight to the client, so a render failure after the implicit 200 was
  sent left browsers with a truncated page followed by a mid-stream 500 —
  and net/http logged a superfluous second header write. The page now
  renders into a buffer first: clients get the full page or a clean 500,
  never torn HTML. Pinned by
  `TestHandler_FailingConnectionWritesHeaderOnce`.
- **FEATURES.md claimed the watchdog fires "after 3 silent intervals"** —
  true only for cadences above ~333ms; since v0.11.0 the bound is
  `max(3× push interval, 1s floor)`. Wording corrected.

### Added

- **Hardening + evidence test batch (2026-10-25).** Direct coverage for
  previously transitive-only or untested claims: `TestRateLimiter_Refill…`
  trio + `FuzzRateLimiterAllow` (fuzz.yml registry updated in the same
  change), `TestWebhook_BoundedInFlightVsSlowReceiver`,
  `TestEvidenceLog_CapsAtMaxEvidenceChecks`,
  `TestPublicMode_DifferentialHTMLVsJSON`, `TestStatusValue_PinsEveryStatus`,
  `TestConfigFromEnv_HappyPaths` (health-hub env parsing),
  `TestTimelineEntryMappers_DegradedAndRecovered` + source-grouped
  `TestAlertSummary` cases, and `BenchmarkHealthCheck` (68 ns/op, 0 allocs
  steady-state).
- **Browser evidence batch.** `TestBrowser_FederationHubTwoRemotes` pins the
  health-hub surface end to end (two remotes over real HTTP, federation,
  source-grouped cards); `TestBrowser_AccessibilityDegraded` runs the axe
  audit on the degraded fixture in both themes (the default fixture never
  renders the jump-to-problems link — that markup was unaudited); the
  browser-harness CSS now mirrors production canvases (white / gray-900
  dark) so axe measures real colors instead of UA defaults on transparent
  backgrounds; `TestCaptureREADME_ScreenshotGrouped` +
  `capture-screenshots.sh grouped` capture the source-grouped page
  (`docs/screenshot-grouped.png`) with a Federation Hub README section.
- **CI + gates.** Nightly flake canary (`flake-canary.yml`:
  `go test -race -shuffle=on -count=5` with Chrome); `pre-push-checks.sh`
  check 7 keeps SECURITY.md's supported-versions row and footer date fresh
  against the latest tag; `check-ui-pins.sh` pins the vendored Datastar SDK
  bundle sha256+bytes and greps CSP↔SDK sync (`'unsafe-eval'` rationale);
  `verify-release.sh` self-selects the devShell Go.
- **Docs.** ADR-0006 (stat-card two-family tone system, WCAG ratios, green
  tile ban); release-checklist §7 (verifier expectations, peeled-sha rule);
  `docs/research/2026-10-25_research-notes.md` (render cost vs the v0.10.2
  baseline, SSE patch payload floor/per-row costs, Chrome launch latency,
  LOADTEST numbers, and the v0.11.0 consumer-adoption sweep).
- **Touch/keyboard-accessible evidence disclosures (2026-10-25 UI batch).**
  Native `title` tooltips never reach touch users, so the unproven/proven
  green story now rides CSS-only tooltips: a focusable disclosure span
  reveals the same text on hover, keyboard focus, and tap
  (`group-focus-within`), with an sr-only copy for screen readers and the
  visual badge+tip aria-hidden. Unproven greens additionally wear a dashed
  provisional outline, visible at a glance without any hover. The truth
  strip's explanation got the same treatment behind an information glyph.
  Class-only markup: CSP-clean and SSE-patch-pure. Browser-pinned by
  `TestBrowser_EvidenceDisclosureFocus`.
- **Status filter chips (All / Problems / Pass).** A segmented control
  next to the filter box narrows the page to warn+fail rows or pass rows
  in one click. Wiring is fully declarative: `data-on:click` writes the
  `statusFilter` signal (the colon grammar is mandatory on the pinned
  Datastar v1.0.3 bundle), every row's hide expression and the chips'
  active styling react to it, and `data-attr` keeps `aria-pressed`
  truthful. Off rows hide under both filters (not a problem, not a green).
  The no-match EmptyState covers status-filter misses too. Browser-pinned
  by `TestBrowser_StatusFilterChips`.
- **Severity-toned group count chips.** Warn-group cards carry an amber
  row count, fail groups a red one (mirroring the badge palette); pass and
  off stay neutral gray, so only problems carry color.
- **The Check Latency tooltip now discloses its budget**: when the probe
  reports a refresh interval the tooltip states it and the amber line
  ("past half that budget"), so an amber number carries its own yardstick.
- **The no-match filter hint renders as a proper `EmptyState`** (search
  icon, title, description) instead of a bare gray line.
- **Watchdog staleness floor is now pinned by a regression test**
  (`TestHealthCheck_WatchdogFloorProtectsFastPushers`): a hand-wired
  never-started 20ms pusher must stay healthy at a 700ms-old last broadcast
  and report `ErrPusherStale` at 2s — deleting `pusherStaleFloor` fails the
  first assertion with the exact pre-fix message. Rationale recorded in
  ADR-0005 (`docs/adr/0005-watchdog-staleness-floor.md`).

## [0.11.0] - 2026-10-12

### Added

- **SSE drop visibility (`DroppedPatchCount` / `dashboard_sse_drops_total`).**
  The pusher now registers go-sse's `OnDrop` hook: patches dropped because a
  subscriber's buffer was full are counted (atomically) and exposed on the
  metrics route. Silent per-client patch loss was previously invisible. The
  HELP text discloses the upstream counting semantics — one patch missed by
  N stalled clients adds N (per-subscriber suffering, not per-message loss).
- **Truthful per-source cards (`SourceStatuser` capability).** In source
  grouping mode a card's verdict previously folded from its rows, and a
  merged view can be unhealthy in a way no row shows: a shutting-down
  source keeps its own all-pass checks, rendering a green card under a red
  page. Probes implementing the new optional `SourceStatuser` capability
  (`SourceStatuses() map[string]health.Status` — go-health's
  `aggregate.Aggregate` since v0.6.0) now escalate card verdicts: the
  accessor may worsen a card, never soften one. Probes without the
  capability render exactly as before; federation.Prober does not expose
  the accessor yet (upstream gap), where its dark-remote `reachable` fail
  row keeps the row fold honest. Requires go-health v0.7.0.
- **Probe-cadence evaluation sink (`Dashboard.Observe`, ADR-0003).** The
  trend ring and evidence log previously sampled only at pusher cadence, so
  a flap that started and cleared between two push ticks was invisible (the
  health-washing window). `Observe(health.Response)` is the public ingest
  seam for go-health's `WithEvaluationHook`: wire
  `health.WithEvaluationHook(dash.Observe)` where the probe is constructed
  (the example does, via a nil-safe forwarding closure) and trend/evidence
  sample at probe cadence. The history buffer and evidence log are now
  Dashboard-owned — observations accrue from the first hook fire,
  `/health/trend` and `/health/export` serve recorded samples even before
  `Start` (previously a 503 "pusher not active"), and the evidence strip
  renders pre-Start. JSON/webhook/metrics contracts untouched.
- **Opt-in cascade verdict forwarding (`WithCascadeProbeVerdict`,
  ADR-0004).** `Dashboard.HealthCheck` still reports the real-time surface
  by default (pusher started/alive — a federation hub stays healthy when
  its remotes are dark). With the option, and when the prober implements
  the `ProberHealthchecker` capability (go-health's `Probe.HealthCheck`
  shape), the `do.HealthCheck` cascade also hears the fleet's roll-up
  verdict; pusher-state errors keep precedence.
- `templ-components/icons` promoted to a direct dependency (stat-card and
  timeline glyphs) at the audited v1.21.0 pin.
- **Reactive latency stat card.** The Check Latency value text grades the
  probe batch against its refresh cadence (derived from the probe's
  `RefreshInterval`, decided 2026-10-09): neutral within half the interval,
  amber past half (`text-amber-700 dark:text-amber-400`, 5.02:1), red at or
  past the whole interval (`text-red-600 dark:text-red-400`, 4.83:1). The
  tile keeps its metrics blue — the two-family tone system holds; the
  card is hand-rolled on the StatCard skeleton because upstream has no
  value-tone hook (filed upstream). Both render paths re-derive the tone;
  goldens pin the wiring (`latencywarn`).
- **Timeline truncation notice.** When the trend ring held more transitions
  than the 5-entry cap, the Status Changes card discloses "Showing the
  latest 5 of N status changes." (ListNote shell classes, honest window
  copy — upstream's truncated variant advises "narrow your search", which
  is wrong for a rolling window; custom-message hook filed upstream).
- **go-health v0.5.1 `StatusOff` integration.** A deliberately unconfigured
  dependency (`health.Off`, status `"off"`) renders as a neutral badge in
  the healthy group, never counts as a problem (alert scale, group roll-up,
  timeline direction all treat off as visibility, never a verdict), plots
  and gauges pass-tier via the upstream Rank, and sits outside the
  evidence universe (can neither deviate nor sit unproven-green); an
  all-off instance renders no truth strip.
- **Age precision tied to public mode (decided 2026-10-09, Q2).** Private
  deployments render a precise client-ticked age (`display.RelativeTime`,
  server text correct without JS); `WithPublicMode` keeps the coarse
  stamp — precise ages fingerprint a deployment (exact restart times,
  instance uptime), so the anti-fingerprint stance follows the audience
  switch. While wiring this, the public-mode patch path was found to skip
  anonymization entirely — see Fixed.

### Changed

- **go-health v0.5.1 → v0.7.0.** Picks up the unified aggregate/federation
  merge core and the federation rank-tie roll-up fix (a remote document
  with top-level `off` no longer flips the hub roll-up out of the frozen
  pass/warn/fail enum; the fold is order-independent). The breaking
  `WithGETOnly` removal is a non-event here (zero usages). No exported
  dashboard API changed.
- **Dashboard UI revamp on templ-components v1.21.0.** The header renders
  through `display.PageHeader` (gains `flex-wrap` on narrow viewports), the
  stat cards carry icon tiles with semantic tones, the overall-status banner
  answers "how bad?" with a scale line ("1 of 3 services reporting issues."),
  the export/trend/metrics links wear inline glyphs, the status-change
  timeline rows became direction glyph + SM badge, the empty state explains
  how checks appear, and the theme toggle has a visible keyboard-focus ring.
  The Health Trend and Status Changes cards share a half/half grid when both
  have content and render full-width alone (a lone half-width sparkline was
  caught on the README recapture and pinned by `TestTrendTimelineLayout`).
  Stat-card tones deliberately stay in the blue/purple families: upstream's
  green icon tile renders `text-green-600`, which fails the page-wide
  WCAG scan in `TestRender_ContrastSafeStatusColors`.

### Fixed

- **Watchdog false-positive on fast probes (`ErrPusherStale`).**
  `resolvePushInterval` inherits the probe's refresh interval as the push
  cadence, so a 20ms probe made the staleness bound 3×20ms=60ms — under
  scheduler load (race detector, CPU contention) a single slow tick exceeded
  it and `HealthCheck` reported a healthy pusher stale, surfacing as a
  spurious `warn` self-monitoring row (and, with `WithCascadeProbeVerdict`,
  in the `do.HealthCheck` cascade). The staleness bound is now
  `max(3×push interval, 1s)` (`pusherStaleFloor`): wedged-pusher detection
  is unchanged in practice (≤ ~1s for fast cadences, 3×interval otherwise).
  Found via a `-race` test-race failure (`TestSelfMonitoring`); the
  rate-limit refill test margins were widened in the same motion.
- **Public-mode SSE patches leaked real names and errors.**
  `anonymizeViewModel` ran only on the initial HTML render; every SSE
  broadcast re-renders `dashboardContent` from the raw response, so a
  public-mode dashboard pushed real check names and error strings into
  every connected browser's DOM. The leak scanner swept only `/health` and
  `/health/metrics`, never patches — it now has a patch-path companion
  (`TestPublicMode_PatchesStayAnonymized`). Caught 2026-10-09 while wiring
  the age-precision flag.

- Evidence truth-strip grammar: "0 of N checks **have** ever deviated from
  pass" (was "has"), and the unproven remainder now pluralizes correctly —
  "the other 1 green row **is** unproven" (was "1 green rows are"). Copy-only;
  found by visually reviewing the recaptured degraded README screenshot.

## [0.10.2] - 2026-10-03

### Changed

- **`go` directive back to minor form (`go 1.27`)** — the fleet supply-side de-poisoning (go-version-auto-configure campaign, 2026-10-03): the patch-form floor `1.27.1` re-poisoned every consumer's `go` directive through MVS. Pins moved to the clean generation in the same motion: go-sse v0.6.2, go-datastar v0.6.2. Proxy `.mod` verified post-push. Render goldens regenerated (templ/Tailwind class-order and a `tabindex` attribute from the dependency drift — no semantic change; reviewed line-by-line). Also carries the previously-Unreleased items below.

- The devShell banner prints to stderr, keeping `nix develop -c <tool>`
  stdout parseable; `check-ui-pins.sh` self-selects the correct Go (probe
  plus devShell fallback) instead of requiring a devShell-internal run.
- `verify-dep-bump.sh` reads the coverage floor from `ci.yml` (single
  source), retries the fmt dirty-tree check once to ride out auto-daemon
  races, and runs the coverage parse through `nix develop -c`.
- The compose demo stack digest-pins its images (dependabot `docker`
  ecosystem entries for `/` and `/deploy`), gates Grafana on a Prometheus
  readiness healthcheck, and its Dockerfile base now matches go.mod's
  1.27.1 floor.
- Bumped go-health to v0.4.1 (its floor lowered to minor form) and
  settled this repo's `go` directive at `go 1.27` via
  go-version-auto-configure's gate-verified fix; deleted the now-obsolete
  `scripts/check-go-directive.sh` guard and its CI wiring (Build + Test
  jobs). `who-forces` confirms no dependency forces a higher floor; the
  go-mod-normalize downgrade class is fixed upstream (gvac v0.2.0+
  dependency-floor gate).

### Added

- `HEALTH_HUB_PUSH_INTERVAL` for the `health-hub` binary: the SSE push
  cadence is now environment-configurable (default stays the library's 2s).
  Every pusher tick fetches each federation remote once, so the startup log
  now prints the effective interval alongside the fetch timeout. The library
  exports `DefaultPushInterval` so consumers can log the default without
  duplicating the constant.
- `docs/metrics.md`: consumer-facing reference for every exported metric
  (names, types, labels, histogram buckets, the status-encoding rationale,
  and the cardinality guarantee that labels are bounded by configuration,
  never traffic).
- `deploy/README.md`: ports, provisioning layout, anonymous-viewer security
  posture, teardown, and the boot-verification history for the demo stack.
- Provisioned Grafana threshold-alert example
  (`deploy/grafana/provisioning/alerting/dashboard-down-alert.yaml.example`),
  live-verified against a failing probe before being made inert.
- A nightly `release-check.yml` workflow verifying every tag has a GitHub
  Release page (catches a missed `gh release create` mechanically).
- `scripts/set-tag-protection.sh`: rulesets-as-code for
  `protect-release-tags` — name-resolved, idempotent create-or-update, with
  a read-only `--check` that verified the live ruleset byte-for-byte.
- Gate coverage: `pre-push-checks.sh` now diffs `fuzz.yml`'s `-fuzz` steps
  against the actual `Fuzz*` definitions (including per-package placement)
  and rejects any bare `templ generate` / `pkgs.templ` invocation in
  flake/CI/scripts; CI's build job runs `shellcheck` over all gate scripts.
- Package-doc examples for the two most-asked option combinations:
  webhook + public mode, and `WithBasePath` sub-path mounting.

### Fixed

- The compose stack had never been booted since the Go floor moved: the
  Dockerfile's `golang:1.26` base failed `go mod download` against the
  1.27.1 requirement. First full e2e boot now passes (live scrape, all 8
  panels rendering, screenshot in `docs/screenshot-grafana.png`).
- The load-test fixture is env-parameterized
  (`LOADTEST_SOURCES/CHECKS/CLIENTS/SCRAPERS/SCRAPES/DURATION/PUSH`);
  re-runs on the current render recorded in the research docs.
- CI's version-guard grep is pinned by a unit test
  (`TestVersionConst_MatchesCIGrep`), and the `shutting_down:true` webhook
  branch is wire-pinned.

## [0.10.1] - 2026-09-22

Re-cut of v0.10.0 with a green tag commit: the v0.10.0 tag carried two
repo-hygiene CI failures (no code defects — the Go module content is
identical apart from the version string). Consumers on v0.10.0 do not
need to move.

### Fixed

- CHANGELOG footer link definition for `[0.10.0]` was missing when the
  v0.10.0 section was cut, failing the structural lint on that tag's CI.
- `checks.format` (treefmt): nixpkgs' goimports wrapper pins go 1.26.x on
  PATH — older than go.mod's `1.27.1` floor — so the formatter's
  `go list` attempted a toolchain download inside the network-less
  sandbox and failed deterministically (CI and locally). goimports now
  runs with the flake's `go_1_27` prefixed ahead of the built-in 1.26.x.

## [0.10.0] - 2026-09-22

The go-health v0.4.0 consumption release: the dashboard renders the serving
replica's instance ID (public mode drops the card), can serve go-health's
combined-traffic Healthz handler behind `Routes.Healthz` (opt-in), and now
derives its status encoders from upstream's `Status.Rank()` ladder. The
`/health` and `/health/export` JSON surfaces marshal deterministically
(byte-stable scrapes), the example builds on `NewChecks` detailed checks with
a Grafana demo stack, and the flake's health-hub package is buildable again.
Display-only and opt-in additions — the JSON health contract and webhook wire
stay untouched. Toolchain floor: go 1.27.1 (go-health v0.4.0's module graph).

### Added

- `Response.InstanceID` rendering: when go-health's `WithInstanceID` is
  configured, the dashboard shows an "Instance" stat card so replicas
  behind one load balancer are distinguishable (federation hubs
  included). Public mode drops the card entirely — instance IDs are
  semi-identifying (they often encode host or zone names). The golden
  fixtures pick up one whitespace byte from the new conditional; the
  rendered HTML is otherwise unchanged when no instance ID is set.
- `Healthz()` passthrough via an optional capability: probers that
  implement the new `Healthzer` interface (go-health's `Probe` does)
  get go-health's combined-traffic handler registered when
  `Routes.Healthz` is configured — one endpoint answering "should
  traffic be routed here?" for single-endpoint deployments behind load
  balancers. The route is disabled by default (kubelet liveness owns
  `/healthz`, and the combined handler's 503-on-boot semantics must be
  a deliberate choice); `WithBasePath` prefixes it like every other
  route; the exported `Prober` interface is unchanged.
- The example's default probe builds its demo services with go-health
  v0.3.0's `NewChecks` constructor: checks are plain functions, the
  probe times every execution, and the rendered rows show real measured
  durations (the raw injector path reports zero). The samber/do
  lifecycle integration stays demonstrated — the injector still hosts
  the dashboard via `Register`, and the aggregate mode keeps its
  injector-based sources.
- Regression tests locking the v0.9.0 metadata surfaces: real SSE patch
  payloads (both the connect-time snapshot and subsequent broadcasts) must
  carry the "since (age) · duration" metadata line and the zero-proven
  evidence-strip warning; aggregate renders must carry namespaced
  `source/check` keys with their since/duration metadata; the latency
  histogram's bucket/bounds pairing and cumulative placement are pinned at
  the value level.
- Fuzz targets `FuzzFormatCheckDuration` and `FuzzFormatStateAge` with
  hostile seeds (negative, zero, huge, sub-microsecond), locking their
  contracts: unknown durations render absent (never "0s") and clock skew
  never renders a negative age. Sixty-second campaigns on the four
  highest-risk targets surfaced no failures
  (`docs/research/2026-09-10_benchmarks.md`).
- Proven-green evidence tooltips now also cite the probe-side state-entry
  stamp (`Check.Since`), pairing the dashboard-observed last non-pass with
  when the probe entered the current state.
- `/health/export` JSON payload gains a per-check `checks` object (`since`
  RFC3339, `duration_ns`; omitted when unknown). Export is the one
  dashboard-owned wire shape that may grow: the `/health` JSON contract
  stays go-health-shaped, and CSV/NDJSON are unchanged (per-sample rows
  have no check-level column).
- Golden fixtures locking the zero-proven health-washing warning wording
  and the public-mode masked render. Dark mode needs no golden: theming is
  CSS-class-only and the HTML is byte-identical.
- Example `DEMO_DETAILED=1` toggle: a `NewWithDetailedCheck` probe with
  self-timed mock dependencies so the demo shows real durations,
  composable with `DEMO_AGGREGATE`. The example's startup line now
  identifies the serving build (`go-health-dashboard v<version>`).
- `scripts/verify-dep-bump.sh`: the fixed gate chain for a dependency
  bump (build, tests, race, lint, vet, vulncheck, an ENFORCED coverage
  floor of 80% — not report-only, bench smoke, UI pins, changelog lint,
  canonical formatting) so a bump cannot skip gates by forgetting them —
  a per-repo answer mirroring `scripts/verify-release.sh`; the
  fleet-level placement question stays open.
- Dark-mode accessibility re-audit: the axe run now toggles the theme and
  re-audits in the same browser session — zero serious/critical findings
  in either theme.
- Grafana in the demo stack (`deploy/`): a provisioned Prometheus
  datasource and an 8-panel dashboard (overall status, passing checks,
  last-batch wall-clock, the per-check last-duration gauge, histogram
  p50/p95, executions per second). `docker compose -f
  deploy/docker-compose.yml up` now ends at http://localhost:3000
  (anonymous viewer, no login).
- Fuzz and mutation hardening of the change-detection core: a
  `FuzzEvidenceSummaryText` target locks the evidence strip (one line,
  empty for a zero window, no leaked fmt verbs), 60s campaigns on the
  CSV-export, CSP-builder, and evidence targets surfaced no failures,
  and a mutation spot-check proved the fingerprint determinism
  assertion was too weak to catch a removed sort — the unit test now
  iterates a 12-key map 200 times. `BenchmarkRenderPatch` (~0.35ms per
  60-check tick, retry stamping within noise) and
  `BenchmarkDashboard_HealthCheck` (~3ns, 0 allocs) record the
  lifecycle costs.
- `FuzzShortDisplayName`, `FuzzFormatCheckDuration`,
  `FuzzFormatStateAge`, and `FuzzEvidenceSummaryText` joined the
  nightly fuzz workflow, which now runs one 60s campaign for every
  target in `fuzz_test.go` (registry-in-same-change rule).
- `scripts/check-go-directive.sh` and its CI wiring (Build + Test
  jobs): the fleet BuildFlow go-mod-normalize step downgraded the
  `go 1.27.1` directive to `go 1.27` twice on 2026-09-22, breaking
  every module load against go-health's floor with a bare `updates to
  go.mod needed`; the guard fails loudly before any Go tool runs and
  carries the atomic restore pattern in its header.
- Federation consumer insurance batch (`federation_test.go`, unblocked
  by the v0.4.0 pin): a compile-time assertion that go-health's
  `federation.Prober` satisfies the dashboard's consumer-side `Prober`
  interface; an end-to-end evidence test proving an unreachable remote's
  synthetic `name/reachable` fail row counts as a non-pass observation
  (a dark remote makes the strip less proven, never silently green); and
  seam spot-checks driving a remote name hostile to both wire formats
  (a double quote) through the hand-rolled Prometheus label escaping and
  a webhook announce payload. The health-hub binary remains the
  federation example (a dedicated example app adds nothing the hub
  doesn't already demo).

### Changed

- The three known-status encoders now derive from go-health's
  `Status.Rank()` severity ladder instead of restating it: the metrics
  gauge returns `Rank()` for known statuses (unknown stays its own −1),
  and the trend scale computes `Rank()/2` (unknown still plots as fail).
  Zero behavior change — pinned by the pre-existing status, metrics, and
  history suites; the local divergence policies (grouping unknown→warn,
  gauge unknown→−1, trend unknown→0) are now documented at each site as
  deliberate, with the upstream default cited.
- templ-components v1.17.0 → v1.18.0. The bump landed as an unguarded
  deps commit (seventh sweep — the pin guard went red in CI as
  designed); adoption was completed as a dedicated change: the full
  browser suite (runtime CSP, live SSE patch, a11y including the
  dark-mode re-audit) ran green on the bumped set under strict CSP,
  and the guard pins, README matrix, and FEATURES row moved in the
  same change.
- `prometheus/client_model` bumped 0.6.2 → 0.6.3.
- README light/dark/degraded screenshots regenerated through the
  detailed-check recorder fixture: the metadata line and the
  failure-evidence strip are visible in all three with real measured
  durations.
- Benchmark evidence recorded for the metadata feature: the per-tick
  stamping loop costs ~0.21µs and 6 allocs per row (negligible per tick);
  the full render is honestly ~25-60% pricier per page from the metadata
  line's templ scaffolding (`docs/research/2026-09-10_benchmarks.md`
  re-baselined).
- go-health pinned release `v0.2.1-0.20260918115637-aafc76e229a5`
  (federation on master) → `v0.4.0`. The tag landed upstream mid-session
  and arrived here via a fleet go-mod-update sweep; ratified deliberately
  (additive changelog; the deep-dive audit's `Deterministic` findings are
  independently endorsed by go-health ADR-006 and its sorted Prometheus
  example). The `go` directive floor is `1.27.1` (dep-driven; enforced
  by the guard above).

### Fixed

- `/health` JSON (content-negotiated) and `/health/export` JSON marshal
  with `json.Deterministic(true)`: two scrapes of the same response are
  now byte-identical, so diff-based scrapers see only real change instead
  of random map iteration. `/health/trend` gets the same option as
  future-proofing (its payload is slices-only today, pinned by
  `TestTrendHandler_JSONIsByteStable`). Regression tests:
  `TestContentNegotiation_HealthJSONIsByteStable`,
  `TestExportHandler_JSONIsByteStable`.
- `packages.health-hub` (nix) builds again: the vendorHash had last been
  computed against the 2026-09-18 go-health pseudo-version and went stale
  when the v0.4.0 pin changed the module set; the fleet normalize step's
  `go 1.27` downgrades additionally broke every module graph load (restored
  on sight — the `check-go-directive.sh` guard above now catches that class
  in CI before any Go tool runs).

## [0.9.0] - 2026-09-17

Per-check observability release: service-table rows now show each check's
state-entry time ("since HH:MM:SS UTC (age)") and execution duration when
check sources report them (go-health v0.2.0 metadata), and Prometheus gains
a per-check last-duration gauge. Ships with rate-limit response hardening,
a distroless-pinned Dockerfile, and dead-link fixes. Display-only — the
JSON and webhook wire contracts are untouched.

### Added

- Per-check state metadata in the service tables (go-health v0.2.0's
  `Check.Since`/`Check.DurationNanos`): rows show "since HH:MM:SS UTC
  (age)" for checks reporting their state-entry time and the execution
  duration ("42ms") when the check source reports timing. Unknown
  metadata is omitted, never rendered as zero. Display-only — the JSON
  and webhook wire contracts are untouched.
- `dashboard_health_check_last_duration_seconds{check=...}` Prometheus
  gauge: last execution duration per check. The series is absent for
  checks whose executor reports no timing, and labels follow the
  `dashboard_health_check` masking in public mode.

### Changed

- go-health dependency bumped to v0.2.0 (additive release). The `/health`
  JSON response now passes through the new per-check `since` and
  `duration_ns` fields when sources produce them.
- Rate-limit JSON responses are encoded before the status line is
  committed, so an (in practice unreachable) encode failure falls back to
  a clean 429 instead of a torn response; the example server now reports
  DI-container shutdown errors instead of discarding them.

### Fixed

- Dockerfile pins the distroless runtime stage to the explicit `:nonroot`
  tag (hadolint DL3006; rootless runtime as a bonus).
- Dead release link in CHANGELOG (v0.1.0-alpha never had a git tag) now
  points at the initial commit; CONTRIBUTING's Nix link migrated from the
  retired nixos.wiki to wiki.nixos.org.

## [0.8.1] - 2026-09-16

Metadata-only patch: the FEATURES test-suite counts (the CI drift
guard's source of truth) were not recounted after the failure-evidence
tests landed, leaving the v0.8.0 release commit's CI red on that guard
alone. No code changes — the published v0.8.0 module is unaffected.

### Fixed

- FEATURES.md test-suite counts recounted (246 → 248 functions,
  33 → 34 test files) so the drift guard is green on the release
  commit.

## [0.8.0] - 2026-09-16

Operator trust release: the dashboard now distinguishes proven greens
from unproven ones (failure-evidence truth strip + per-badge tooltips,
per the health-washing thesis), status text colors meet WCAG AA on the
live page, the service table stacks into labeled cards below the `sm`
breakpoint, and the three client scripts consolidate into one
nonce-carried bootstrap. Ships with templ-components v1.17.0 (audited,
browser-suite green) and the release-verification tooling first used
to cut this very release.

### Added

- Mobile row stacking: below the `sm` breakpoint (640px) the service
  table stops laying out as a table — the header row hides and each row
  stacks into a labeled card (Service / Status / Details). Pure Tailwind
  variants on the dashboard's own markup (no stylesheet, no script), so
  SSE patches carry identical classes; a `:not(.hidden)` guard keeps the
  client-side filter winning over the stacking display rule on mobile.
  Requires Tailwind ≥3.1 (arbitrary variants).
- Page scripts consolidated: the connection-pill wiring, the collapse
  persistence observer, and the theme toggle now share ONE nonce-carried
  bootstrap script (`page_scripts.templ`), removing two inline script
  tags per page load; behavior is unchanged and proven by the existing
  CSP browser suite. The theme toggle button is now rendered by the
  dashboard itself (same markup, switch semantics, and icons as the
  upstream component) so its script could join the bootstrap; the
  pre-paint dark-mode script in `<head>` is untouched (it must run
  before first paint). `view.templ` split per ADR-0001: page scripts
  and pill markup live in `page_scripts.templ` (531 → 403 lines).
- Release verification tooling: `scripts/verify-release.sh <version>`
  mechanically checks the post-push tail (tag on origin, proxy
  `Origin.Hash` == tag commit, sumdb-verified fresh-cache download,
  clean-dir consumer get/build/run, GitHub Release state, CI runs on
  the release commit), and `scripts/check-changelog.sh` turns the
  sandwiched-`[Unreleased]` bug class into a build failure (exactly one
  `[Unreleased]`, first section only, semver-descending sections —
  explicit sort key, since `sort -V` is not semver-aware). Both wired
  into CI (`Build` job) and `scripts/pre-push-checks.sh`.
- v0.6.1 GitHub Release backfilled from its CHANGELOG section
  (2026-09-10; `--latest=false` — v0.7.0 stays Latest).
- Failure-evidence truth strip (`evidence.go`): the dashboard now
  distinguishes verified greens from unproven ones. The pusher records
  per-check non-pass observations on every tick; the page reports "X of N
  checks have deviated from pass since <start>" under the Updated stamp
  (with an explicit warning when the ratio is zero — green rows may be
  unable to fail), and every `pass` badge carries a native tooltip:
  unproven greens disclose their lack of evidence, proven greens cite the
  last observed non-pass. HTML-only; the JSON response, webhooks, and
  metrics are unchanged. Evidence accrues from dashboard start and resets
  on restart.

### Changed

- Status-bearing text colors upgraded to WCAG AA on the live page
  (normal text needs 4.5:1): pill/timeline `green-600 → green-700`
  (3.30 → 5.02 on white) and `amber-600 → amber-700` (3.19 → 5.02);
  raw check keys and dim labels `gray-400/gray-500 → gray-500/gray-400`
  (2.54 → 4.83 on white; 3.04 → 5.78 on dark cards). Dark-mode variants
  were already passing (5.31-10.63:1). Locked by
  `TestRender_ContrastSafeStatusColors` with the measured ratios.
- Release lessons codified: AGENTS.md gained the release-discipline
  gotcha (fmt after the last `templ generate`; commit intent-bearing
  batches immediately vs the auto-daemon; tag-first push order;
  `verify-release.sh` as the external-state loop), and
  `docs/release-checklist.md` carries the ordering rule, tag-first
  push, the one-command verification, the poll-loop rule for slow
  surfaces, the `--latest=false` backfill convention, and refreshed
  v1.16.0 pin wording.
- templ-components v1.16.0 → v1.17.0 (upstream a11y hardening + trust
  batch) adopted as a dedicated audited change: the sweep itself landed
  unguarded via the auto-daemon (sixth occurrence, caught by
  `scripts/check-ui-pins.sh` as designed), so the guard pins, README
  matrix, FEATURES, and checklist wording were updated in the same
  change after the full browser suite ran green on the bumped set.

### Fixed

- Nothing yet.

## [0.7.0] - 2026-09-10

Dashboard UI/UX overhaul, executed as a Pareto plan
(`docs/planning/archived/2026-09-09_19-21_dashboard-ui-ux-pareto.md`): maximize
operator signal-per-glance with the existing design system — no visual
redesign, no CSP regressions — plus route ergonomics and observability
groundwork: the `WithBasePath` ordering footgun is gone, the resolved
routes are queryable, and a new opt-in introspection endpoint exposes
the running configuration.

### Compatibility

- `WithBasePath` no longer mutates routes at option-run time; the
  prefix is applied once after all options run. Code that relied on
  `WithRoutes` after `WithBasePath` silently dropping the prefix (a
  footgun, never a feature) will now see the prefixed routes.

### Added

- Healthy-group collapse: the healthy group renders as a native
  `<details>` section with a count summary ("Healthy Services · 57 · all
  pass") and collapses automatically at 8+ rows
  (`WithHealthyGroupCollapse`, `WithHealthyGroupExpanded`). Failing and
  warning groups keep their cards.
- Human-readable service names: fully-qualified Go type names shorten to
  the last package segment plus type (`handlers.Handlers`); the raw key
  stays recoverable via the title attribute and a monospace line in the
  details cell. Aggregate `source/check` keys pass through untouched.
- Group count badges in card titles; the healthy group states its count
  inline in the summary.
- Client-side filter box (self-hosted-SDK setups): rows hide via
  `data-class:hidden` matching short and raw names case-insensitively,
  with a no-match hint.
- Connection pill (live / reconnecting / offline) driven by Datastar
  `datastar-fetch` lifecycle events.
- Jump-to-problems anchor from the status banner to the first failing or
  warning group.
- Header links row surfacing the export/trend/metrics endpoints when
  configured.
- Relative "updated" age next to the absolute stamp (server-rendered,
  patch-safe); the latency StatCard gained an honest hover tooltip.
- `WithPersistCollapse`: opt-in localStorage persistence of the healthy
  group's open/closed state, re-applied after every SSE patch.
- `Routes()` accessor: returns the dashboard's fully resolved routes
  (defaults or `WithRoutes`, then the `WithBasePath` prefix).
- `WithIntrospection()` + `GET /health/introspect`
  (`Routes.Introspect`, empty disables): a deterministic JSON document
  of the resolved configuration — version, routes, limits, modes.
  Opt-in; configuration metadata only (never check results or names);
  passes through the same middleware and rate limiting as other
  dashboard-owned routes.
- `WithPushOnChangeTTL(n)`: in PushOnChange mode, re-assert the
  unchanged state every n-th tick so a client that missed an event
  self-heals instead of showing stale state until the next real change.
- `WithTimelineMaxAge(d)`: hide timeline entries older than d from the
  timeline card (trend/export keep the full history).
- `WithRateLimit` 429 responses now negotiate: JSON clients receive
  `{"error": …, "retry_after": <seconds>}` (mirroring the Retry-After
  header); HTML clients keep the plain-text body.
- During a configured shutdown drain, new SSE connections receive 503
  with a `Retry-After` header pointing past the drain window, so
  well-behaved clients reconnect instead of hammering a draining
  server.
- With `WithMetrics(true)` and a webhook configured, the metrics
  endpoint exposes `dashboard_webhook_deliveries_total{result="ok"|"error"}`
  and a `dashboard_webhook_delivery_duration_seconds` histogram so
  receiver health is observable in Prometheus.
- Example: `DEMO_AGGREGATE=1` serves a two-probe go-health aggregate
  (namespaced `api/…` / `worker/…` checks, worst-of status) and
  `DEMO_WEBHOOK=<url>` pushes transitions to a validated http/https
  receiver; webhook URLs are env-validated and never logged. A browser
  test renders the aggregate page under the strict CSP harness.
- `WithEmbeddedDatastarSDK()` + `GET /health/datastar.js`
  (`Routes.DatastarJS`, empty disables): serves the pinned SDK bundle
  from the `go-datastar/static` embed and points the dashboard's script
  tag at it. Same-origin script means `script-src 'self'` is sufficient
  (the SDK's own `unsafe-eval` requirement remains); no CDN dependency.
- `?format=ndjson` on the export endpoint: newline-delimited JSON, one
  sample object per line (`application/x-ndjson`), for consumers that
  stream or tail export data. Per-check latency histogram labels remain
  blocked on go-health exposing per-check durations (tracked upstream).
- `WithGrouping(GroupBySource)`: one card per aggregate `source/check`
  prefix, worst-of status per card (fail > warn > pass), plain keys in a
  fallback Services card. The healthy-group collapse policy and
  persistence deliberately do not apply in source mode (no single
  healthy group; several pass sections must not share one storage key),
  and public mode masks source titles — topology is identifying.
- `WithNoDatastarRuntime()`: omits the SDK-dependent UI (client-side
  filter box, no-match hint, connection pill) for pages served without
  the Datastar SDK runtime — e.g. behind a custom CSP-safe patch client
  (CV's mini-client). Without it, a straight bump would render a dead
  filter input (no expression engine) and a pill stuck on "Live". All
  server-rendered behavior is unaffected.
- Example toggles `DEMO_COLLAPSE=<n>`, `DEMO_PERSIST=1`,
  `DEMO_EMBEDDED_SDK=1`, and `DEMO_GROUPING=source|severity` dogfood the
  collapse threshold, persistence, the client-side filter, and source
  grouping.

### Changed

- UI dependency ceremony for the templ-components v1.16.0 sweep (fifth
  unguarded sweep; caught by the CI pin guard as designed): the full
  browser suite re-ran green on v1.16.0 + go-datastar v0.5.0, the pin
  guard now pins v1.16.0 (including the newly direct
  `templ-components/utils` module), and the axe `definition-list`/
  `dlitem` tolerance is retired — upstream #6 fixed the StatCard `<dl>`
  markup in v1.16.0 (`dt`+`dd` grouped in one wrapper div), so
  `TestBrowser_Accessibility` again fails on any serious/critical
  violation. Guard header now encodes the ceremony rule: pin updates
  land in the same change as any bump.

### Fixed

- Stale browsers after a graceful server restart: the LiveRegion now
  uses the SDK's `RetryAlways` retry mode. A clean stream EOF (what a
  restart produces) previously disposed the connection silently and
  every open dashboard stayed frozen until manually reloaded.
- `WithPersistCollapse` never actually survived an SSE patch (found by
  the new end-to-end browser test): the SDK dispatches its
  `datastar-patch-*` events before merging the patch into the DOM, so
  re-applying on the event always targeted the replaced-away node; and
  Datastar's inner-mode merge syncs attributes, whose removal of `open`
  fired a `toggle` that overwrote the stored choice with the server
  default. The persistence script now keys storage off summary clicks
  (user intent, pre-toggle state read synchronously) and re-applies via
  a scoped MutationObserver watching both the `open` attribute and
  inserted nodes (guarded sets — an identical `setAttribute` still
  queues a mutation record and would loop the observer forever). The
  toggle, patch-survival, and reload-restoration paths are proven in
  `TestBrowser_CollapsePersistInteract`.

## [0.6.1] - 2026-09-05

### Fixed

- Follow templ-components v1.13.1+: `DatastarVersion1_0_2` was renamed to
  `DatastarVersion1_0_3` (the name-matches-value truth pin) and the old name
  now exists only as a deprecated literal compat alias. The dashboard pins
  `DatastarVersion1_0_3` explicitly and requires
  `templ-components/datastar v1.13.2`.

## [0.6.0] - 2026-09-04

Integrity and watchtowers. Every dashboard write seam now sanitizes the
probe snapshot; error sentinels distinguish pusher states; the CI
pipeline gained dependency pins, a version-tag guard, and a coverage
floor; and the `Updated` stamp tells the truth about when the health
state was observed. No public API changes except two new error
sentinels (both wrap the existing `ErrPusherNotActive`, so existing
`errors.Is` checks keep working).

### Compatibility

- New error sentinels `ErrPusherNotStarted` and `ErrPusherShutDown`
  both wrap the existing `ErrPusherNotActive` — `errors.Is(err,
  ErrPusherNotActive)` keeps matching.
- The `Updated <time>` stamp now shows the last sample's observation
  time when trend history is enabled (previously the render time).
  Anything scraping the rendered HTML sees the newer, more honest
  timestamp.
- The dependency bump to `github.com/larsartmann/go-health v0.1.3`
  adopts the strict aggregate source-name contract: source names must
  not contain `/`. Dashboard source names like `api` or `web` are
  unaffected.

### Added

- CI `version-guard` job: fails when the `Version` const does not match
  the latest git tag (the stale-const bug had bitten twice).
- Coverage artifact upload plus a 75% coverage floor in the CI test job
  (baseline 76.9%).
- Nightly fuzz workflow opens a deduplicated GitHub issue on failure
  (previously it only printed crashers into the void).
- CI concurrency groups cancel superseded runs on the same branch.
- `ErrPusherNotStarted` and `ErrPusherShutDown`: `HealthCheck` now
  distinguishes "never started" from "shut down". Both wrap
  `ErrPusherNotActive`.
- Example toggles `DEMO_PUBLIC=1` (public mode) and
  `DEMO_BASE_PATH=/status` (sub-path mounting).

### Changed

- CI pins: golangci-lint `v2.13.1` (was `latest`, matching the nixpkgs
  version), templ CLI `v0.3.1020` (was `@latest`, matching go.mod).
- The `Updated <time>` stamp now shows the last sample's observation
  time when trend history is enabled, instead of the render time — the
  initial HTML page could previously look up to one probe interval
  fresher than reality.
- `TrendHandler`/`ExportHandler` 503 messages now distinguish "pusher
  not started" from "trend not enabled (set WithTrend)".
- Source layout: `dashboard.go` split into `options.go` (Config/Option/
  With*), `handlers.go` (HTTP handlers, routing, middleware), and
  `history.go` (sample ring buffer + view-model history population);
  the sample→JSON mapping is shared by the trend/export endpoints.
- Axe `definition-list` tolerance in the browser audit is scoped to the
  StatCard figure markup (upstream templ-components#6); any other
  definition-list violation now fails the test.
- `BenchmarkDashboard_PatchRender` renamed to
  `BenchmarkDashboard_FullHTML` — it measures the complete HTML page,
  not an SSE patch.
- Docs: `doc.go` gained `Register` and error-sentinel examples;
  CONTRIBUTING.md explains browser/screenshot tests and the DI
  registration path; README documents the rate limiter's shared-bucket
  semantics.
- `go.mod`: `github.com/larsartmann/go-health` v0.1.0 → v0.1.3 (patch
  bumps; v0.1.3 enforces the strict aggregate source-name contract).
- Restored the UI dependency pins after an undocumented `go get` sweep
  moved templ-components to v1.12.0 and go-datastar to v0.5.0: v1.12.0
  re-introduces the LiveRegion busy-script `nonce=""` regression
  (upstream templ-components#7 is still unfixed at v1.12.0) and the
  bump swapped the audited Datastar SDK bundle — three CSP-invariant
  tests failed. Pins restored to templ-components v1.11.0 and
  go-datastar v0.4.0 (`8cf2c62`); the bumps can re-land once upstream
  ships the nonce guard and the browser suite validates the bundle.
  A second sweep re-landed the same bumps later that day and was
  re-reverted; go-health's own patch bumps (v0.1.1 → v0.1.2, then a
  deliberate v0.1.3 for the strict source-name contract) stay.

### Fixed

- Every dashboard write seam (the `/health` JSON response, webhook
  payloads, SSE patches, metrics, CSV export) now sanitizes the probe
  snapshot via go-health's `SanitizeResponse`, applied once at the
  dashboard's response choke point: service-supplied error strings can
  carry invalid UTF-8, which previously leaked raw bytes into
  jsonv2-encoded JSON output; those bytes are now replaced with U+FFFD
  (`integration_test.go` proves the fix fails without the change).

### Verified

- `fuzz.yml` executed end-to-end via `workflow_dispatch` on a real
  runner (run 33896794771, success).
- Bisectability audit `071c251..HEAD` (91 commits): 86 build, 5
  auto-daemon mid-edit snapshots do not — all five documented in
  AGENTS.md for `git bisect skip`
  (`docs/status/archived/2026-09-04_19-15_bisectability-audit.md`).
- Full gate re-run green after the dependency-pin restore (`8cf2c62`):
  build, vet, `-race` suite, `golangci-lint` 0 issues, `nix flake
  check`.

## [0.5.0] - 2026-09-04

Integrate, don't compete. The dashboard now feeds monitoring platforms
(Prometheus, SigNoz, Gatus, Uptime Kuma) instead of trying to replace
them, and natively renders go-health's new multi-probe aggregate.
go-health is bumped to v0.1.0, which introduces the `aggregate`
sub-package this release consumes.

### Compatibility

- `dashboard.New` now accepts the new `Prober` interface instead of the
  concrete `*health.Probe`. Source-compatible: every existing caller
  keeps compiling unchanged (structural typing), and
  `*aggregate.Aggregate` satisfies the same interface.
- The dependency bumps to `github.com/larsartmann/go-health v0.1.0`.

### Added

- `WithWebhook(url)` and `WithWebhookHeaders(map[string]string)`:
  push a JSON status snapshot on every health transition (initial
  state included), independent of `PushMode`. Deliveries are
  best-effort (10s timeout, no retries, no logging) with bounded
  in-flight goroutines, so a slow receiver can never block the SSE
  push loop. `WithPublicMode` masks check names (`check-N`) and
  strips error strings from the payload. Docs:
  `docs/integrations.md`
- `Prober` interface: the minimal probe surface the dashboard
  renders, defined on the consumer side (Go convention). Satisfied
  by `*health.Probe` and go-health's `*aggregate.Aggregate`, enabling
  one dashboard to serve N in-process probes with `source/check`
  namespaced checks and worst-of status (`integration_test.go`
  verifies the aggregate end-to-end).
- Integration cookbook `docs/integrations.md`: validated recipes for
  Prometheus/SigNoz alerting (including the SigNoz `target=0` and
  `{{$value}}` traps), Gatus and Uptime Kuma endpoint configuration
  against go-health semantics, and the webhook payload contract.

### Changed

- `go.mod`: `github.com/larsartmann/go-health` v0.0.2 → v0.1.0.
- README: new "Monitoring Integrations" and "Multi-Service
  Dashboards (aggregate)" sections.

## [0.4.0] - 2026-09-03

Harden and expose. The dashboard gains opt-in SSE hardening (graceful
drain, connection lifetime, rate limiting, a pusher watchdog),
timestamped history with JSON and CSV export endpoints, a status
change timeline, a latency histogram, public status-page mode, and
a verified CSP helper.

### Compatibility

- The change-detection fingerprint encoding changed from
  delimiter-separated fields to length-prefixed fields (fixing a real
  collision).
  Fingerprints are in-memory and short-lived, so upgrades are seamless
  in practice; but a fingerprint persisted across an upgrade produces
  exactly one spurious change detection on the first tick.
- templ-components is pinned at v1.11.0: v1.12.0's new LiveRegion
  busy-script emits `nonce=""` (unguarded attribute), breaking no-nonce
  and strict-CSP renders. Reported upstream (templ-components#7); the
  pin lifts when the guard ships.

### Added

- `RecommendedCSP(nonce string) string` helper: returns the exact
  Content-Security-Policy value the headless-browser test verifies — strict,
  self-hosted, no `unsafe-inline`, with the `'unsafe-eval'` the Datastar SDK
  requires. Invalid nonce tokens (outside the CSP base64 alphabet) are
  omitted so the header can never be malformed (`csp.go`,
  `csp_policy_test.go`)
- Fuzz targets `FuzzEscapeLabelValue` (Prometheus label escaper: no raw
  newlines, lossless round-trip) and `FuzzFingerprintChecks` (change-detection
  fingerprint: deterministic, distinguishes any single-field mutation)
  (`fuzz_test.go`)
- Nightly fuzz workflow (`.github/workflows/fuzz.yml`): 60s per target on a
  03:00 UTC schedule plus manual dispatch, printing crasher inputs on failure
- CI browser job: the runtime CSP test now runs on every push/PR against a
  real Chrome (`GO_HEALTH_DASHBOARD_CHROME`), and the test job reports
  coverage totals (`.github/workflows/ci.yml`)
- Browser hardening: every headless-browser test now captures
  `console.error` calls and uncaught exceptions and fails on them (this
  catches CSP violations at runtime), a live-patch test proves a real
  service failure reaches the rendered DOM through the SSE stream without a
  reload under strict CSP (`TestBrowser_LiveSSEPatch`), and an axe-core
  audit (downloaded same-origin, skipped offline) enforces serious/critical
  accessibility violations plus targeted ARIA/landmark checks
  (`TestBrowser_Accessibility`)
- Dashboard presentation options: `WithDescription(description)` renders
  the meta description plus Open Graph tags (omitted by default), and
  `WithPublicMode()` anonymizes the rendered HTML and the metrics labels
  for untrusted audiences — check names and error details become generic
  `check-N` labels while statuses stay visible (`status.go`, `metrics.go`,
  `publicmode_test.go`)
- History features built on timestamped trend samples
  (`sample{At,Value,Status}`): `TrendHandler` serving samples plus derived
  status transitions as JSON at `Routes.Trend` (default `/health/trend`),
  `ExportHandler` for JSON/CSV export at `Routes.Export` (default
  `/health/export`, `?format=csv` or `Accept: text/csv`), a status-change
  timeline card in the UI, an "Updated <time>" refresh stamp, and a
  hand-rolled `dashboard_health_check_duration_seconds` histogram in the
  metrics exposition (`pusher.go`, `trend.go`, `metrics.go`, `view.templ`)
- SSE hardening options: `WithShutdownDrain(d)` (Shutdown rejects new
  connections immediately and waits up to d for existing clients before
  closing the broadcaster), `WithMaxConnectionLifetime(d)` (server closes
  streams past the cap; browsers reconnect and receive fresh state),
  `WithRateLimit(max, window)` (shared hand-rolled token bucket across
  dashboard-owned routes with 429 + Retry-After; probes exempt), and a
  report-only pusher watchdog in `HealthCheck` returning
  `ErrPusherStale` when the push loop stops ticking for three intervals
  (`ratelimit.go`, `hardening_test.go`, `watchdog_test.go`)
- Metrics conformance test: the exposition is parsed with the official
  `prometheus/common` text-format parser under strict legacy name
  validation, covering all seven metric families and label values with
  quotes/backslashes/newlines; a second test pipes a scrape through
  `promtool check metrics` when a promtool binary is on PATH
  (`metrics_test.go`). Note: nixpkgs' prometheus 3.x package no longer
  ships promtool, so the lint pass is opt-in via PATH while the parser
  check always runs

### Fixed

- `fingerprintChecks` delimiter collision: a check name containing `:` or
  `;` could alias a different split of the same bytes across name, status,
  and error (e.g. name `a:b` with status `c` collided with name `a` and
  status `b:c`), causing missed change detection. Fields are now
  length-prefixed so boundaries are unambiguous (`status.go`,
  `status_test.go`)
  **Compatibility:** this changes fingerprint values. Fingerprints are
  in-memory change-detection state only — nothing persisted or exposed — so
  the only visible effect after upgrading is at most one spurious broadcast
  on the first tick. Code that persisted fingerprints across versions (not a
  supported use) will see one false "changed" report.

## [0.3.1] - 2026-09-02

Protect, measure, trend. The dashboard gains consumer-supplied auth middleware,
an opt-in zero-dependency Prometheus metrics endpoint, a live health trend
sparkline, and runtime CSP verification in a headless browser — plus fuzzing
for the Accept parser and JSON serialization.

### Added

- `WithMiddleware(fn)` option: wraps every dashboard-owned route (dashboard
  HTML, SSE, favicon, metrics) with consumer-supplied middleware for auth
  integration. Kubernetes probe endpoints are deliberately not wrapped —
  the kubelet cannot authenticate (`dashboard.go`, `middleware_test.go`)
- `WithMetrics(enabled)` option and `Dashboard.MetricsHandler()`: opt-in
  Prometheus metrics endpoint at `Routes.Metrics` (default `/health/metrics`)
  serving hand-rolled text exposition 0.0.4 — zero new runtime dependencies,
  deterministic sorted output, proper label escaping (`metrics.go`,
  `metrics_test.go`)
- `WithTrend(n)` option: health trend sparkline card driven by a mutex-guarded
  ring buffer of status samples in the pusher (pass=1, warn=0.5, fail=0),
  rendered with `display.Sparkline` and updated via the normal SSE stream
  (`pusher.go`, `view.templ`, `trend_test.go`)
- `WithHideStatCards()` option: hides the version/uptime/latency stat card
  grid for compact dashboards (`dashboard.go`, `trend_test.go`)
- Fuzz targets `FuzzWantsJSON` (Accept-header parser) and
  `FuzzHealthResponseSerialization` (JSON round-trip + idempotence invariants)
  in `fuzz_test.go`
- Headless-browser runtime CSP test (`browser_test.go`): loads the dashboard
  under a strict CSP in Chromium via chromedp, proves the Datastar SDK
  connects via SSE, and asserts the runtime DOM stays free of CSP-relevant
  inline styles. Skips automatically when no Chrome is available; point it at
  a binary with `GO_HEALTH_DASHBOARD_CHROME`
- Screenshot capture test (`screenshot_test.go`): env-guarded
  (`SCREENSHOT_OUTPUT`) chromedp capture used to generate `docs/screenshot.png`
- README: embedded dashboard screenshot, "Protecting the Dashboard",
  "Prometheus Metrics", "Health Trend", and "Content-Security-Policy" sections

### Changed

- **Documented CSP requirement:** the Datastar SDK compiles its `data-*`
  expressions with the `Function` constructor, so `script-src` needs
  `'unsafe-eval'` next to the nonce; without it the bundle throws
  `GenerateExpression` during init and SSE never connects (found by the
  headless-browser test)
- Test dependencies: chromedp and `go-datastar/static` (embedded SDK bundle
  for hermetic browser tests) added to `go.mod`
- Test count: 78 → 120 top-level test functions across 12 test files

### Fixed

- `WithBasePath` no longer converts an intentionally empty `Routes.Metrics`
  into the bare prefix

## [0.3.0] - 2026-08-10

Self-hosted Datastar SDK, SSE reconnection, sub-path mounting, and samber/do
lifecycle integration. Note: this release was tagged on 2026-08-10 while the
CHANGELOG still read `[Unreleased]` and the Version constant still said
`0.2.0`; this section was written afterwards to document what the tag
actually contains.

### Added

- `WithDatastarSrc(src string)` option: serve a local copy of the Datastar
  runtime instead of the pinned jsdelivr CDN URL, keeping the dashboard fully
  offline and CSP-compliant under `script-src 'self'`. Falls back to the CDN
  URL when unset (`dashboard.go`, `csp_test.go`)
- samber/do lifecycle integration: `Register(injector, probe, opts...)` plus
  `do.HealthcheckerWithContext` / `do.Shutdowner` assertions, so the Dashboard
  participates in container-wide `do.HealthCheck` and `do.Shutdown` cascades
  (`di.go`, `lifecycle_test.go`)
- `WithRetryInterval(d time.Duration)` option and `Config.RetryInterval` field:
  sets the SSE retry field so browsers know how long to wait before reconnecting
  after a disconnect. Default zero uses the browser's built-in ~3s delay
  (`dashboard.go:121`)
- `WithBasePath(prefix string)` option: prefixes all dashboard and probe routes
  for mounting under a non-root path (e.g. `/admin` produces `/admin/health`,
  `/admin/health/sse`). Applied to whatever routes are currently configured
  (`dashboard.go:132`)
- SSE reconnection support: events carry the `retry` field when configured, and
  the SSE handler always sends current state on connect, so reconnecting clients
  immediately see the latest health status (`pusher.go:105`)
- `SubscriberCount()` tracking test: verifies count increments/decrements with
  connections and returns 0 when pusher not started (`sse_integration_test.go`)
- `WithHeartbeatInterval` keepalive test: verifies custom heartbeat sends SSE
  comment frames at the configured interval (`sse_integration_test.go`)
- SSE CSP nonce flow test: verifies SSE patches contain no `<script>` tags,
  confirming they are CSP-safe inner-HTML replacements (`sse_integration_test.go`)
- Sub-path mounting tests: verify routes are prefixed, default routes not
  registered, and HTML references the prefixed SSE URL (`dashboard_test.go`)
- `WithBasePath` / `WithRoutes` ordering tests: verify that `WithBasePath`
  after `WithRoutes` prefixes custom routes, and `WithRoutes` after
  `WithBasePath` replaces the prefixed set entirely (`dashboard_test.go`)
- `WithRetryInterval` default test: verifies that zero (the default) omits the
  `retry:` field from SSE events (`sse_integration_test.go`)

### Changed

- **Breaking:** `RegisterRoutes` signature changed from
  `(mux *http.ServeMux, routes Routes)` to `(mux *http.ServeMux)`. Routes are
  now read from `Config` as the single source of truth (`dashboard.go:364`)
- Test count: 67 → 78 top-level test functions; coverage 80.0% → 79.7%

### Fixed

- `Version` constant updated from `"0.1.0"` to `"0.2.0"` to match the released
  tag — it was left stale when v0.2.0 was tagged (`dashboard.go:27`)
- `RegisterRoutes` latent bug: the `routes` parameter could diverge from
  `Config.Routes`, causing the HTML to reference an SSE URL that didn't match
  the registered handler — now uses `Config.Routes` as single source of truth
- `WithRetryInterval` negative-duration guard: negative values are now clamped
  to zero instead of producing a nonsensical `uint` underflow
- Reconnection test race condition: replaced fixed `time.Sleep(150ms)` with
  deterministic event-driven waiting (keep stream open until state confirmed)

## [0.2.0] - 2026-08-09

Per-request CSP nonce extraction. A single construction-time nonce is
incompatible with strict per-request CSP policies in long-running services;
per-request nonces defend against nonce reuse. Backward compatible.

### Added

- `WithNonceExtractor(func(*http.Request) string)` option and
  `Config.NonceExtractor` field: host applications supply a per-request CSP
  nonce (e.g. `httputil.NonceFromRequest`) instead of a single
  construction-time nonce. The extractor takes precedence over `WithNonce`,
  with graceful fallback when it returns an empty string (`dashboard.go:84`)
- Per-request nonce extractor tests: applies per-request nonce, distinct nonce
  per request, falls back to fixed nonce, does not affect JSON response
  (`csp_test.go`)
- Render-cleanliness regression guards: `TestRender_AllScriptsCarryNonce`
  (every inline `<script>` carries the nonce) and `TestRender_NoInlineStyles`
  (zero `<style>` blocks, zero inline `style=` attributes) (`csp_test.go`)

### Changed

- **Breaking (internal):** `buildData` signature changed from no arguments to
  `(r *http.Request)` so the nonce can be read per-request (`dashboard.go:299`)

## [0.1.0] - 2026-08-08

First proper release. A real-time, browser-friendly health dashboard that
composes [go-health](https://github.com/larsartmann/go-health),
[templ-components](https://github.com/larsartmann/templ-components),
[go-datastar](https://github.com/larsartmann/go-datastar), and
[go-sse](https://github.com/larsartmann/go-sse). All module dependencies now
resolve from published versions; the local `replace` directives used during
development have been removed.

### Added

- `WithCSSPath` option to use compiled CSS instead of the Tailwind Play CDN
  (`dashboard.go:77`)
- `WithHeartbeatInterval` option for configurable SSE keepalive interval
  (default 15s) (`dashboard.go:84`)
- `WithMaxSSEConnections` option to limit concurrent SSE clients, returning
  HTTP 503 when exceeded (DoS prevention) (`dashboard.go:91`)
- `SubscriberCount()` method for SSE connection observability
  (`dashboard.go:269`)
- Favicon endpoint (`/favicon.svg`) with embedded SVG green-heart icon
  (`favicon.go:13`)
- Dark mode toggle button in dashboard header (`view.templ:36`)
- `docs/DOMAIN_LANGUAGE.md` with ubiquitous language glossary
- CI/CD GitHub Actions workflow: build, test with race detector, lint,
  vulncheck (`.github/workflows/ci.yml`)
- Dependabot config for Go modules and GitHub Actions
  (`.github/dependabot.yml`)
- Comprehensive `.golangci.yml` (80+ linters, pragmatic test/example
  exclusions, 0 issues)
- SSE integration tests: change detection, resilience, connection limit,
  multi-client fan-out (`sse_integration_test.go` — 10 tests)
- CSP nonce verification tests (`csp_test.go` — 9 tests)
- Content negotiation q-value tests (RFC 7231 wildcards, equal-q-value
  defaults) (`dashboard_test.go`)
- README badges: CI status, Go Reference, Go Report Card, License
- Example app `PORT` environment variable support
- MIT LICENSE (replaced PROPRIETARY)

### Changed

- **Breaking (internal):** `Dashboard.push` field changed from `*pusher` to
  `atomic.Pointer[pusher]` to fix a production data race (`dashboard.go:107`)
- Content negotiation rewritten with full RFC 7231 §5.3.2 q-value parsing,
  replacing naive `strings.Contains` check (`dashboard.go:190`)
- `RegisterRoutes` now conditionally registers favicon route (skips when empty)
  (`dashboard.go:301`)

### Fixed

- Production data race: concurrent `Shutdown()` writing `push = nil` while
  `sseHandler` read `d.push` without synchronization — now uses atomic
  pointer
- CSP nonce rendering: script tags no longer render empty `nonce=""` attribute
  when no nonce is configured (fixed in templ-components SDKScript,
  ThemeScript, and ThemeToggle)

## [0.1.0-alpha] - 2026-08-08

*2026-09-17 audit: the link target `01277d3` is the bare module-init commit
(only `doc.go` and `go.mod`). The bullets below describe the development
window between module init and v0.1.0 rather than the state of that commit —
verified against it: `pusher.go`, `fingerprintChecks`, and the test suite
did not exist at `01277d3`.*

### Added

- Initial project structure: `go.mod`, `doc.go`, `example/`
- `status.go` — status mapping layer: `mapStatusToBadge`,
  `mapStatusToFeedback`, `mapStatusToText`, `groupChecks`, `buildViewModel`,
  `rowsToTableRows`, `fingerprintChecks`
- `view.templ` — full HTML dashboard with `layout.Base`, StatCards grid,
  severity-grouped Cards with Tables, Alert banner
- `routes.go` — `Routes` struct and `DefaultRoutes()`
- `dashboard.go` — `Dashboard` struct, `Config`, `Option` type, `New()`,
  `Handler()`, `RegisterRoutes()`, `Start()`, `Shutdown()`
- `pusher.go` — SSE pusher goroutine with broadcaster fan-out,
  `PushOnChange`/`PushAlways` modes, Datastar `ElementsFromTempl` patches
- Content negotiation on `/health`: `Accept: application/json` returns JSON
  health response (200 for pass/warn, 503 for fail)
- Kubernetes probe endpoints wired from go-health: `/healthz`, `/readyz`,
  `/startupz`
- 37 tests (12 status + 25 dashboard), all passing with `-race`
- `README.md`, `AGENTS.md`, `CONTRIBUTING.md`, `CHANGELOG.md`

### Changed

- **Breaking:** Migrated from HTMX polling to Datastar SSE as the sole
  real-time transport. Removed `RefreshMode` type, `WithRefreshMode` option,
  `Partial` route, `partial.templ`, and `handlers.go` content-negotiation
  handler
- **Breaking:** Renamed `mapStatusToAlert` to `mapStatusToFeedback`; now uses
  canonical `feedback.FeedbackType` instead of deprecated
  `feedback.AlertType`
- `viewModel` struct: removed `PartialURL`, `Every`, `SSE`, `AlertType`;
  added `SSEURL`, `DatastarNonce`, `TailwindNonce`, `FeedbackType`
- `Routes` struct: removed `Partial` field; now has Dashboard, SSE,
  Liveness, Readiness, Startup
- `layout.Base` called with `HTMXVersion: ""` to disable HTMX injection
  entirely
- `buildViewModel` signature changed from
  `(resp, title, partialURL, every)` to `(resp, title, sseURL)`

### Removed

- `partial.templ` and `partial_templ.go` — HTMX polling fragment
- `handlers.go` — old content-negotiation handler
- `realtime.go` — old SSE pusher (replaced by `pusher.go`)
- `hashChecks` function — non-deterministic, replaced by `fingerprintChecks`

### Fixed

- Non-deterministic change detection: `hashChecks` iterated a Go map
  (randomized order), causing `PushOnChange` to broadcast every tick.
  Replaced by `fingerprintChecks` which sorts keys before concatenating
  (`status.go:215`)

[Unreleased]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.14.0...HEAD
[0.13.3]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.13.2...v0.13.3
[0.13.2]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.13.1...v0.13.2
[0.13.1]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.13.0...v0.13.1
[0.13.0]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.12.2...v0.13.0
[0.12.2]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.12.1...v0.12.2
[0.12.1]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.12.0...v0.12.1
[0.12.0]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.10.2...v0.11.0
[0.10.2]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.10.1...v0.10.2
[0.10.1]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.10.0...v0.10.1
[0.10.0]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.8.1...v0.9.0
[0.8.1]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.6.1...v0.7.0
[0.6.1]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.6.0...v0.6.1
[0.6.0]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.3.1...v0.4.0
[0.3.1]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/LarsArtmann/go-health-dashboard/compare/01277d3...v0.1.0
[0.1.0-alpha]: https://github.com/LarsArtmann/go-health-dashboard/commit/01277d35044e4a71b8f309d0ebc48f0972d5f596
[0.14.0]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.13.3...v0.14.0
[0.15.0]: https://github.com/LarsArtmann/go-health-dashboard/compare/v0.14.0...v0.15.0
