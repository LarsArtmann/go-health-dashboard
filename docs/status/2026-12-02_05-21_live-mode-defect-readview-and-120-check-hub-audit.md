# Status: live-mode defect found, federation read consolidation half-landed, 120-check hub audited

> **CORRECTION (2026-12-02, later the same day) — the "live-mode defect" was
> not a defect.** The frozen-after-`Start` read path is the PINNED,
> DOCUMENTED contract of live mode: `TestReadiness_CachedMode_ServesFromCache`
> asserts exactly it, and go-health's `AGENTS.md` "Throttled live eval is
> the only path that stores into `latest`" describes it. What was actually
> wrong was the prose: `WithRefreshInterval`/`WithLiveThrottle` godoc, the
> package doc, README and FEATURES all said "evaluates on every request".
> Applying the §b2 "fix" broke the pinned test, so the fix was withdrawn;
> the docs were corrected and `probe_live_mode_test.go` now pins the real
> contract (snapshot served after Start; per-request evaluation only while
> no snapshot exists; the throttle is what refreshes it). Everything else
> below stands as written at 05:21.

**Date:** 2026-12-02 05:21 CET · **Session scope:** `go-health` + `go-health-dashboard` +
the deployed hub at `https://health.home.lan` · **Verdict:** one real library
defect found and pinned by a failing test, one API consolidation landed in
`go-health` (committed by the daemon) and half-finished in the dashboard, and
**three broken states left in the tree** (§d).

---

## 0. What the session set out to do

"How can we make this project + `~/projects/go-health` even better?" — plus a
look at how `SystemNix` configures the deployed `health.home.lan` hub. Read →
understand → research → plan → execute in verified steps.

The research produced one dominant finding (a real, tested defect in
`go-health`'s live mode), one clear waste (the hub fetches every remote twice
per render), and one clear UX failure on the live page (120 checks, nothing
collapses). Work started on all three, in the wrong order (see §e).

---

## a) FULLY DONE

| #  | Item                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | Evidence                                                                                                                          |
| -- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| a1 | **Measured the live deployment** instead of guessing: 10 remotes, 120 checks, `113 pass / 6 warn / 1 off`, overall `warn`, `total_latency_ms: 84-91`. Every route probed (`/health` 200, `/health/trend` 200, `/health/metrics` **404**, `/health/introspect` **404**, `/favicon.svg` 200, `/healthz` 200, `/readyz` 200, `/startupz` 200, `/version` → `{"version":"79fc400"}`).                                                                                                                                   | `curl` against `https://health.home.lan`                                                                                          |
| a2 | **Diagnosed the live page's UX failure with code, not vibes**: 394 888-byte HTML, 7 all-pass source cards rendered **fully expanded** because `applyCollapsePolicy` early-returns in `GroupBySource` (`status.go:1091-1094`) and `storageKey` returns `""` in source mode (`view.templ:22-30`). The healthy-collapse mitigation exists only in severity mode.                                                                                                                                                       | `status.go:1091`, `view.templ:22`, live HTML                                                                                      |
| a3 | **`federation.Prober.ReadView()`** implemented: one parallel fetch pass yields the merged response _and_ the per-remote roll-up, halving the fetch count for the hub's render path and making rows + source verdicts describe the same instant. Latch asymmetry preserved (it is a full read, like `CachedResponse`).                                                                                                                                                                                               | `federation/federation.go:272-300`, `federation/fetch.go:64` (`foldSourceStatuses`), commit `8599b51`                             |
| a4 | **5 new `ReadView` tests**, including a request-counting pin (`countingUpstream`) that asserts **exactly 1 fetch per remote per ReadView**, equivalence with the two accessors (dark + draining remote), drain overlay, and latch behaviour. Green.                                                                                                                                                                                                                                                                 | `federation/federation_readview_test.go`, `go test ./federation/` → `ok 1.011s`                                                   |
| a5 | **Benchmarked the claim** instead of asserting it (`BenchmarkMergedReadAndStatuses` gained a `read_view` shape; 4 remotes, loopback): `both` ≈ 678-774 k ns / 75.0-76.5 kB / 705-708 allocs; `read_view` ≈ 471-484 k ns / 39.2-40.1 kB / 357-358 allocs. Exactly half the bytes and allocations.                                                                                                                                                                                                                    | `federation/federation_benchmark_test.go:142`, commit `8df5cdc`, run output                                                       |
| a6 | **Found a real library defect and proved it with a failing test**: live mode (`WithRefreshInterval(0)`) after `Start()` serves the _boot-time_ snapshot forever — `readinessResponse` returns `p.latest` whenever it exists (`handlers.go:201-203`) and `Start` publishes even in live mode (`lifecycle.go:85`), so a live probe runs **zero** further batches. `WithLiveThrottle`'s own godoc promises the opposite ("Without it, live mode runs one full batch per request"). Three tests written first, all red. | `probe_live_mode_test.go`, run output: `3 live-mode readiness requests ran 0 batches, want 3`; `readiness answered 200; want 503` |
| a7 | **Fixed doc/code drift in the dashboard**: `SourceStatuser`'s godoc still claimed "federation does not yet [implement this] (upstream gap)" while `sourcestatus_test.go` and go-health v0.8.x pin the opposite.                                                                                                                                                                                                                                                                                                     | `dashboard.go:71-78` (uncommitted)                                                                                                |
| a8 | **Read the decision record I should have read first** and confirmed it argues against the API I just added (`docs/accessor-read-cost-design.md`: "DECIDED (documented cost, no merged accessor)", with two explicit revisit conditions). Captured the reasoning needed to supersede it honestly (§c3).                                                                                                                                                                                                              | `docs/accessor-read-cost-design.md`                                                                                               |
| a9 | **Independently reproduced the audit's findings** rather than trusting the report: `go build` green, `go test ./federation/` green, `nix run .#docs-check` red with 3 named drifts, dashboard `go build` green / `go vet` red on 2 test files.                                                                                                                                                                                                                                                                      | command output in §d                                                                                                              |

---

## b) PARTIALLY DONE

| #  | Item                                                  | State                                                                                                                                                                                                                                                                                                                                                                                                                                                | What is missing                                                                                                                                                                                                                                                                       |
| -- | ----------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| b1 | **Dashboard consumes `ReadView`**                     | `ViewReader` capability added (`dashboard.go:81-101`), `probeView()` added (`dashboard.go:261-277`), wired into `buildData` (**not yet edited**), `pusher.broadcast` + `renderPatch(resp, statuses)` + `sseHandler` (`pusher.go`, uncommitted). Production `go build` is green.                                                                                                                                                                      | `handlers.go:217-226` (`buildData`) still calls `currentResponse()` + `sourceStatuses()`; and **two test call sites still pass one argument** → `go vet` red (§d2). No test yet pins "one fetch per render" on the dashboard side.                                                    |
| b2 | **live-mode fix**                                     | The defect is proven by three red tests.                                                                                                                                                                                                                                                                                                                                                                                                             | The fix itself (`readinessResponse`: branch on `refreshInterval` instead of "is there a snapshot", publish the live evaluation, keep cache mode untouched) was designed and written out mentally but **not applied**. HEAD is red because the daemon committed the tests (`bc363f9`). |
| b3 | **`go-health` docs lockstep**                         | Diagnosis complete: 3 drifts, one of them pre-existing.                                                                                                                                                                                                                                                                                                                                                                                              | Nothing written: `CHANGELOG [Unreleased]` (says "Nothing yet." 8 commits past `v0.10.0`), `docs/federation-design.md`'s `` ```go api:federation `` block (missing `ReadView`), `FEATURES.md` inventory row.                                                                           |
| b4 | **Superseding `docs/accessor-read-cost-design.md`**   | Evidence gathered (benchmark + the coherence argument + the latch question answered).                                                                                                                                                                                                                                                                                                                                                                | The addendum is not written, and `federation.go:271` still points at `docs/federation-read-view-design.md`, **which does not exist**.                                                                                                                                                 |
| b5 | **Per-source-card collapse** (the live 120-check fix) | Fully designed: add `Collapsed` to `checkGroup`, set it in `applyCollapsePolicy` for `GroupBySource` when an all-pass card exceeds the threshold, per-source storage key from `group.Title`, and generalize `page_scripts.templ`'s persistence from one hardcoded `KEY` + `querySelector` to `querySelectorAll('details[data-collapsible]')` keyed by each section's own attribute value (upstream already renders `data-collapsible={StorageKey}`). | Zero code written. Goldens not regenerated.                                                                                                                                                                                                                                           |
| b6 | **NixOS module gaps**                                 | Gap identified and confirmed against production: the module (`nix/nixos-module.nix`) exposes only `enable/package/remotes/addr/trend/oidc`, while the binary supports `HEALTH_HUB_METRICS`, `HEALTH_HUB_PUSH_INTERVAL`, `HEALTH_HUB_SSE_DRAIN`, `HEALTH_HUB_TIMEOUT`, TLS/CA, proxy. Production `/health/metrics` is 404 as a direct consequence.                                                                                                    | No options added.                                                                                                                                                                                                                                                                     |

---

## c) NOT STARTED

| #  | Item                                                                                                                                                                                                                                           | Why it matters                                                                                                                                                                                                                                                                               |
| -- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| c1 | **Single-flight/coalesced fetch pass** in `federation` (the audit's Option B): overlapping readers (page load, SSE connect, metrics scrape, `/readyz`, `/healthz`) each start a full 10-GET wave today; nothing is retained, so it cannot lie. | Bounds fan-in, no doctrine change. ~40 lines + follower-context care.                                                                                                                                                                                                                        |
| c2 | **`federation.Prober.HealthCheck`** (and `aggregate`'s)                                                                                                                                                                                        | The dashboard's `WithCascadeProbeVerdict` silently no-ops on a hub: both merge surfaces fail the `ProberHealthchecker` assertion. A named consumer gap.                                                                                                                                      |
| c3 | **`WithClient(nil)` validation**                                                                                                                                                                                                               | `WithClient` stores the pointer unvalidated (`federation.go:104`), `New` validates only the timeout, and the first read dereferences it inside a `wg.Go` goroutine where nothing recovers → process death on a config typo. Sibling errors (`ErrInvalidTimeout`) are eager; this one is not. |
| c4 | **`StartupHandler` latch fast-path ordering**                                                                                                                                                                                                  | `federation/handlers.go:50-52` fetches a full N-remote wave _before_ testing `StartupComplete()`, then throws the body away — every `/startupz` poll after latching still costs the whole fan-out.                                                                                           |
| c5 | **Oversized-body cause**                                                                                                                                                                                                                       | A remote serving >1 MiB is truncated by `LimitReader` and reported as `decode response: unexpected EOF`, pointing the operator at JSON instead of at size (`fetch.go:178` + `federation.go:74`).                                                                                             |
| c6 | **Foreground `probeView` test with a real federation prober**                                                                                                                                                                                  | Needs go-health's `ReadView` to reach the dashboard's pin; blocked on a release (§g1). Planned workaround: `/tmp` copy + `replace` directive so the tree stays replace-free.                                                                                                                 |
| c7 | **Deployment-side work** (`SystemNix`): enable `/health/metrics`, decide the CV `warn`-for-intentionally-unconfigured rows, bump the hub input off `79fc400`.                                                                                  | The hub runs 4 commits behind dashboard master and exposes no metrics at all.                                                                                                                                                                                                                |
| c8 | **`go-health`: delete the tracked zero-byte `sort` file**, fix 12 stale `FEATURES.md` file attributions, correct `docs/federation-design.md:243-246` (federation _scrubs_ `Timestamp`, so the freeze-detection claim is wrong).                | Repo hygiene + two documentation lies the audit found.                                                                                                                                                                                                                                       |

---

## d) TOTALLY FUCKED UP (state of the tree, right now)

| #  | What                                                                                                                                                                                                                                                                                                   | Detail                                                                                                                                                                                                                                                                                                                                                                                                                         | Fix                                                                                                       |
| -- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------- |
| d1 | **`go-health` HEAD is red.**                                                                                                                                                                                                                                                                           | The auto-commit daemon committed my three new test files before their fix existed: `8599b51` (federation + ReadView tests), `8df5cdc` (benchmark), `bc363f9` (`probe_live_mode_test.go`). `go test .` now fails 3 tests on master. Working tree is clean, so the failure is _committed_, not local.                                                                                                                            | Apply the `readinessResponse` fix in the same forward motion; never leave a red test committed (see §e1). |
| d2 | **`go-health-dashboard` tests do not compile.**                                                                                                                                                                                                                                                        | `go vet ./...` → `sourcestatus_test.go:331` and `status_bench_test.go:90`: `not enough arguments in call to p.renderPatch`. I changed the signature and moved on without updating the call sites. Production `go build` is green, so this is test-only — but it blocks the whole suite.                                                                                                                                        | Two one-line call-site updates.                                                                           |
| d3 | **My own new godoc overstates the win.**                                                                                                                                                                                                                                                               | `ViewReader`'s comment says the duplicate pass "doubles its steady-state loopback traffic". It does not: `PushOnChange` (the default) gates `renderPatch` on change, so the second pass is paid on _page loads, SSE connects, and changing ticks_ — not on every tick. Steady state is ~300 req/min (≈432 k/day) for 10 remotes, spiking toward ~600-720/min, not the ~600/min constant I implied.                             | Correct the sentence; the API is still right, the number is not.                                          |
| d4 | **A dangling doc reference I introduced.**                                                                                                                                                                                                                                                             | `federation.go:271` says "See docs/federation-read-view-design.md". No such file exists.                                                                                                                                                                                                                                                                                                                                       | Write it, or point at the superseded-cost doc.                                                            |
| d5 | **`nix run .#docs-check` is RED in `go-health`** (gates + `nix flake check`).                                                                                                                                                                                                                          | 3 drifts: pre-existing `[Unreleased] documents nothing although HEAD is past v0.10.0`; and 2 caused by my change (`federation-design.md` api block missing `ReadView`; `FEATURES.md` not naming it).                                                                                                                                                                                                                           | §b3 — all three in the same change as the fix.                                                            |
| d6 | **Order-of-operations failure:** I added public API to a subsystem whose _decision record_ rejects that API, before reading the record.                                                                                                                                                                | `docs/accessor-read-cost-design.md` explicitly rejected a combined `Snapshot()` accessor and set two revisit conditions. `ReadView` satisfies condition 2 (no boolean latch mode: it always latches) and _arguably_ 1 (measured 2× on loopback, plus a coherence argument the record never considered), but that argument is not written down anywhere. Right now the repo contains a shipped API contradicting a DECIDED doc. | §b4.                                                                                                      |
| d7 | **Dashboard worktree was already dirty** when I started (17 files: `AGENTS.md`, `CHANGELOG.md`, `README.md`, 7 goldens, `view.templ`, `view_templ.go` at 748 changed lines = the raw-templ-shape window, plus an untracked prior-session report). I did not touch those, and I did not verify who did. | Flagged, not fixed: `nix fmt` + `go tool templ generate` should be run before any commit that includes `view_templ.go`, or the daemon will capture the raw shape (existing AGENTS gotcha).                                                                                                                                                                                                                                     |                                                                                                           |

---

## e) WHAT WE SHOULD IMPROVE (session discipline, honestly)

1. **Never let a red test reach a commit boundary.** TDD is test-then-fix _within one uninterrupted edit batch_; this repo runs an auto-commit daemon that snapshots every ~minute, so a red test file on disk is a red test file in history. Either write the fix first or hold the test until the fix compiles.
2. **Fix every call site of a changed signature in the same batch.** Two one-line test edits were skipped; the result is a suite that does not compile. `go vet ./...` (not just `go build ./...`) is the cheap check that catches it.
3. **Read the decision records before adding API.** `docs/accessor-read-cost-design.md` told me exactly what the project had already thought about, and the shape it had rejected, and why. Ten minutes of reading would have produced a better-targeted API (and an addendum written _first_).
4. **Verify the call-path gating before quoting a number.** My `864 000 requests/day` figure assumed both reads happen per tick; `PushOnChange` (default, `dashboard.go:145`) makes `renderPatch` change-gated. A number in a godoc becomes a claim future readers trust.
5. **Do not invent version numbers or document paths.** I wrote "gained in v0.11.0" (no such release) and referenced a design doc that does not exist — both caught on review, but only because I happened to re-read.
6. **Run `git status` in both repos before and after each batch.** I discovered at report time that the daemon had already committed `go-health` work; knowing earlier would have changed the sequencing.
7. **The library was already telling us.** `WithLiveThrottle`'s godoc promised one batch per request; the code delivered zero after `Start`. That contradiction is visible in the same file. A cheap invariant test ("documented behaviour × Start") would have caught it in v0.1.

---

## f) NEXT — 50 concrete items

**A. Make the tree green again (do first, in this order)**

1. Apply the `readinessResponse` fix (`go-health/handlers.go`): branch on `refreshInterval`, not on `latest != nil`; publish the live evaluation; leave cache mode identical.
2. Re-run the 3 red tests → green; then `go test ./...` for `go-health`.
3. Fix `dashboard/sourcestatus_test.go:331` and `dashboard/status_bench_test.go:90` (`renderPatch` now takes the source-status map).
4. Wire `probeView()` into `dashboard/handlers.go:buildData`.
5. `go vet ./...` + `go test .` in the dashboard.
6. Correct the `ViewReader` godoc's traffic claim (§d3); fix or fulfil the `docs/federation-read-view-design.md` reference.
7. Add the `CHANGELOG [Unreleased]` entries in `go-health` (human intent message, per the daemon-race recipe in AGENTS).
8. Add `ReadView` to `docs/federation-design.md`'s `api:federation` block; name it in `FEATURES.md`.
9. Add a superseding addendum to `docs/accessor-read-cost-design.md` (new evidence table + the coherence argument + "latch asymmetry is preserved, not a mode flag").
10. `nix run .#docs-check` green in `go-health`; commit as one intent-bearing change.
11. Write `dashboard` CHANGELOG entry for the `ViewReader` capability + the doc-drift fix.
12. `nix fmt` in both repos; verify `view_templ.go` and goldens are in post-fmt shape before anything is committed.

**B. Defect sweep in `go-health` (found, cheap, real)**

13. `WithClient(nil)` → eager `ErrInvalidClient` at `New` (or documented fallback), plus a test.
14. `StartupHandler`: test `StartupComplete()` before fetching; add a fetch-count test.
15. `LimitReader(maxResponseBytes+1)` and report an explicit "response exceeds 1 MiB" cause; test with a 2 MiB body.
16. `federation.Prober.HealthCheck(ctx) error` mirroring `accessors.go:129-135`, so `WithCascadeProbeVerdict` stops no-op'ing on a hub; same for `aggregate`.
17. Delete the tracked zero-byte `sort` file (`git rm sort`).
18. Fix the 12 stale `FEATURES.md` file attributions left by the v0.10.0 file split.
19. Correct `docs/federation-design.md:243-246` (federation scrubs `Timestamp`; freeze detection cannot ride it).
20. Reconcile `version.go:9-12`'s "which is the truth" comment with the v0.10.0 hard-fail stance.
21. Make 405 responses method-set-aware and JSON (`probe.go:132`, `version.go:65-70`).
22. Consider exporting `ReadViewContext(ctx)` / `CachedResponseContext(ctx)` so a disconnecting client cancels its 10 fetches.
23. Add single-flight coalescing to `fetchAll` (no retention, follower context handling).
24. Document the live-mode-remote amplification: a hub fetch on a live remote triggers a full dependency batch.
25. Correct `docs/federation-design.md:14-18`'s circular claim ("the hub's read cadence bounds it" — the library sets no cadence, `RefreshInterval()` returns 0).
26. Add `BenchmarkReadinessHandler_StartupLatch` to prove the fast-path saving.

**C. Dashboard: the live 120-check page**

27. `checkGroup.Collapsed` + `applyCollapsePolicy` source-mode branch (all-pass card ≥ threshold collapses).
28. `storageKey(data, groupTitle)` → `health-source-<slug>-collapsed` in source mode; keep the existing severity key byte-identical so stored user state survives.
29. Generalize `page_scripts.templ`'s persistence to all `details[data-collapsible]` keyed by their own attribute (upstream renders the key value).
30. Regenerate goldens (`-golden-update`) and diff-review the collapse markup; add `grouping_test.go` assertions for source-mode collapse.
31. Add a browser test: collapse one source card, push a patch, assert it stays collapsed.
32. Consider a page-level "collapse all healthy" control if 10 source cards still feel long.
33. Re-measure the live page size after collapse (394 888 bytes today).

**D. Deployment (`SystemNix`, owner-gated)**

34. Add `metrics`, `pushInterval`, `sseDrain`, `timeout` options to `dashboard/nix/nixos-module.nix` (the binary already supports all four).
35. Enable `/health/metrics` on `health.home.lan` so Prometheus/Gatus can watch 120 checks instead of 2 probes.
36. Bump the hub input off `79fc400` (live `/version`) to current master after §A lands.
37. Decide the CV rows that warn for _intentionally unconfigured_ dependencies (`cv/database`, `cv/graphrag`) — they are exactly what `health.Off` exists for, and they pin the hub at `warn`.
38. Investigate `tq/projection` (`fold 29918 fact(s) behind the journal head (#0 of #29918) — the fold is wedged or restarting`), `tq/dlq` (538), `tq/workers` (no heartbeat 10m), `indexer-web/projection-lag` (16h30m).
39. Re-check whether `cvagent` is still the only failing half; `name/reachable` rows are the hub's cheapest signal.
40. Confirm the rediscover sweep's exclusion list still matches reality (10 remotes today, not the 7 the runbook lists).

**E. Systemic quality**

41. Add a `go-health` invariant test: "documented mode behaviour × `Start`" for every serving mode (cached, live, live+throttle, draining).
42. Add a dashboard test that counts probe reads per render (fake `ViewReader`) — the network-cost contract as a test, not a comment.
43. Add a `/tmp`-copy + `replace` verification recipe so cross-repo API adoption is provable before a release exists.
44. Make `docs-check`'s `[Unreleased]` rule fail _at commit time_ (the pre-commit hook already exists for the dashboard) instead of only at gate time.
45. Add a `make`-free "green tree check" script: `go build` + `go vet` + the daemon's uncommitted-diff report, runnable in one line.
46. Pin the live page's fetch budget in `DEPLOY`/README (10 remotes × 1 pass/render, change-gated) so the next person does not re-derive it.
47. Revisit `src/appkit`-style consolidation: `ReadView` should probably be one interface across `aggregate` + `federation` (today only federation has it).
48. Decide whether the hub should serve `/health/introspect` (currently 404) — the resolved remotes list is exactly the kind of thing an operator asks for at 3 a.m.
49. Fix the crush skill fan-out dangling link (`go-cqrs-lite`) that surfaced in this session's shell banner — unrelated to these repos but it is lying to every session.
50. Batch the two repos' release dance: `go-health` tag → dashboard `go get` → SystemNix input bump → deploy → re-verify `health.home.lan` end to end.

---

## g) Three questions only you can answer

1. **Release and push authority.** `ReadView` is useless to the deployed hub until `go-health` is
   tagged (or a pseudo-version is pushed) and the dashboard bumps. I do not push or tag without
   you saying so. Do you want me to (a) finish + commit green locally and hand you the push/tag
   steps, or (b) push and cut the release myself this session?
2. **"Warn by design" on the live page.** `cv/database` and `cv/graphrag` report `warn` for
   dependencies that are _intentionally_ unconfigured — the exact shape `health.Off` was built
   for (pass-tier, excluded from the roll-up). Converting them is a CV-side change in another
   repo, outside what I can verify here. Is that the intended direction, or do you want them to
   stay visibly `warn` so the absence keeps shouting?
3. **Metrics on the hub.** Enabling `/health/metrics` at `health.home.lan` turns 120 federated
   checks into scrapable Prometheus series (and makes alerting possible on a single check), at
   the cost of one more probe read per scrape and a new public-ish surface behind the vhost. Is
   that wanted, and should it be on by default in the NixOS module or opt-in?

---

## Appendix: evidence index

| Claim                 | Command / file                                                                                                                                                       |
| --------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Live fleet shape      | `curl -H 'Accept: application/json' https://health.home.lan/health` → 120 checks, 113/6/1, `warn`, 84-91 ms                                                          |
| Live build identity   | `curl https://health.home.lan/version` → `{"version":"79fc400"}` (4 commits behind master `56e4906`)                                                                 |
| Live route matrix     | `/health/trend` 200 (105 767 B), `/health/metrics` 404, `/health/introspect` 404, `/health/datastar.js` 404                                                          |
| Live page shape       | 394 888 B HTML, 10 `<details>` cards, 7 expanded all-pass cards, no `data-collapsible` in source mode                                                                |
| Live-mode defect      | `go test . -run TestLiveMode_` → 3 FAIL: `0 batches`, `200 want 503`, `cached pass want fail`                                                                        |
| ReadView win          | `go test ./federation/ -bench BenchmarkMergedReadAndStatuses -benchmem -count=3` → `both` 75.0-76.5 kB / 705-708 allocs vs `read_view` 39.2-40.1 kB / 357-358 allocs |
| Dashboard test build  | `go vet ./...` → `sourcestatus_test.go:331`, `status_bench_test.go:90` (`p.renderPatch` arity)                                                                       |
| `go-health` docs gate | `nix run .#docs-check` → 3 DRIFT lines (one pre-existing, two from `ReadView`)                                                                                       |
| Daemon commits        | `git log --oneline -6` → `bc363f9`, `8df5cdc`, `8599b51`                                                                                                             |
