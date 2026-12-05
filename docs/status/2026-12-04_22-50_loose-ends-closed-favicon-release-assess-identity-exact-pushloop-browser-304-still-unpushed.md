# Status 2026-12-04 22:50, loose ends closed (favicon embed shape, release-assess by changelog, identity-exact pusher loop, real-browser 304); all unpushed, now uncommitted too

## Scope of this report

Follow-up leg to the 19:12 report, session 19:12 to 22:50 CET, repo
`go-health-dashboard` only. This report stands alone: everything needed to
judge the leg is below.

## a) Summary

- **Every loose end from the 19:12 report is closed.** The favicon embed
  error path (and the panic it allowed) is gone, `notModified` is
  mutation-checked as a whole function, gate 9 is proven on a fresh clone,
  `nix flake check` passes on the ETag tree, and both `AGENTS.md`
  contradictions are fixed.
- **`release-assess.sh` now reads the changelog, not just commit prefixes.**
  The verdict takes the higher of the two signals; on the real tree it says
  minor, `v0.14.0`, on its own.
- **The pusher-loop test is identity-exact and the real-browser 304 gap is
  closed.** A per-pusher `loopDone` channel replaces the process-wide
  counter with no public API added; a new chromedp test asserts
  `If-None-Match` -> 304 for both embedded assets.
- **The hub `http.Client` timeout question is settled as deliberate:**
  federation bounds every fetch with `context.WithTimeout`; no change, TODO
  row struck DONE.
- **All gates are green, nothing landed.** Lint 0 issues and the full
  pre-push battery exit 0, but the daemon has committed nothing since 16:04
  and pushed nothing since 13:38, so this leg exists only as working-tree
  state.

## b) Ground truth at 22:50 CET

- Dashboard: HEAD `ea2bd4e`; master is **2 ahead of origin** (`fc8eb6a` ETag
  change, `ea2bd4e` TODO harvest); origin/master is `9cb0d37`, the last
  commit CI has seen.
- Auto-commit daemon: **no commit since 16:04, no push since 13:38**. Cause
  unknown (not diagnosed; not my process to touch).
- Everything from this leg is uncommitted working-tree state. Modified:
  `AGENTS.md`, `CHANGELOG.md`, `FEATURES.md`, `TODO_LIST.md`,
  `dashboard.go`, `favicon.go`, `lifecycle_test.go`, `pusher.go`,
  `scripts/release-assess.sh`. Untracked: `browser_staticassets_test.go`,
  `pusher_export_test.go`, the 19:12 status report, this report.
- CI has not seen any of this leg (see section h: `ea2bd4e` was pushed after
  this section was written, and its CI run is red on the FEATURES count
  guard only).
- Nothing was pushed, tagged, closed, or merged by the assistant.

## c) Done this leg

| Step                                                    | Evidence                                                                                                                                                                                                                                                                                                                                                                                                                    |
| ------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Favicon embedded as `[]byte`, built once per handler    | `favicon.go`: blank `embed` import; the embed-read error path (and the panic the ETag change had introduced in `readFavicon`) no longer exists; `newStaticAsset("image/svg+xml", faviconSVG)` built once per `FaviconHandler()` call, returned as `asset.serve`; favicon, brand and routes tests green                                                                                                                      |
| `notModified` mutation-checked as a whole function      | edit tool: an unconditional `return false` fails `TestStaticAssets_ETagAnd304` (304 paths become 200 with body); an unconditional `return true` fails it (first request 200 becomes 304); both reverted, `git diff --quiet staticasset.go` clean, no daemon capture (daemon has not committed since 16:04)                                                                                                                  |
| `AGENTS.md` art-dupl bullet matches the baseline        | no longer claims "0 production groups recorded"; now states the one accepted entry (hash `431a125136df2408`, the 2-token BadgeType annotation pair, below the `--min-tokens 3` floor)                                                                                                                                                                                                                                       |
| `AGENTS.md` release-discipline bullet gained point (9)  | `release-assess.sh` reads the changelog as a second signal                                                                                                                                                                                                                                                                                                                                                                  |
| Gate 9 proven on a fresh clone                          | `git clone` to /tmp; art-dupl check with `--min-tokens 3` exits 0, "No new clones detected (baseline: 1 groups)"                                                                                                                                                                                                                                                                                                            |
| `nix flake check` on the ETag tree                      | exit 0 (incompatible systems aarch64 omitted, as usual)                                                                                                                                                                                                                                                                                                                                                                     |
| `release-assess.sh` rewritten around the changelog      | the `[Unreleased]` section is counted per Keep-a-Changelog subsection (`- Nothing yet.` placeholders excluded); the verdict takes the HIGHER of commit-prefix signal and changelog signal: Added/Changed -> minor, Fixed -> patch, placeholders plus a chore-only delta -> NO CUT (exit 1); shellcheck clean                                                                                                                |
| New verdict verified on the real tree and synthetically | real tree: minor, `v0.14.0`, Added=10 Changed=4 Fixed=5, "feat/perf commits: yes=0"; synthetic changelogs in a throwaway clone: Fixed-only -> patch `v0.13.4`, Added -> minor, Changed -> minor, placeholders with a temp tag one chore commit back -> NO CUT exit 1; temp tag deleted afterwards                                                                                                                           |
| CHANGELOG entry for the gate and script work            | `[Unreleased]` > Fixed gained "Pre-push gate 9 and the release triage script work in daemon-committed repos." (also records the tracked baseline + `--min-tokens 3`); `check-changelog.sh` green                                                                                                                                                                                                                            |
| Hub client timeout verified deliberate, no change       | `cmd/health-hub/main.go:417` (`http.Client` without Timeout): federation bounds each fetch with `context.WithTimeout` (go-health v0.11.0 `federation/fetch.go:152`, `WithTimeout(cfg.fetchExpiry)`); TODO_LIST row struck DONE                                                                                                                                                                                              |
| Pusher-loop test made identity-exact                    | `pusher` gained `loopDone chan struct{}` (closed by `defer close(p.loopDone)` at the top of `(*pusher).start`, made in `Dashboard.Start`); the test runs 8 Start/Shutdown cycles and waits on the started pusher's own channel with a 15s deadline; the process-wide `pusherLoopGoroutines` counter is gone, `pusherLoopStacks` remains as the failure dump                                                                 |
| No public API added for the test                        | new internal `pusher_export_test.go` exposes `PusherLoopExit` to the external `dashboard_test` package (returns a never-closing channel when no pusher is active); a first draft added a public accessor and was sent back                                                                                                                                                                                                  |
| Identity test green, linted, mutation-checked           | green under `-race`, lint 0 issues; deleting `p.cancel()` in Shutdown fails at cycle 0 with the stack dump; `AGENTS.md` testing bullet updated, TODO_LIST row struck DONE                                                                                                                                                                                                                                                   |
| Real-browser 304 proof (closes the 19:12 gap)           | new `TestBrowser_StaticAssetsRevalidateWith304` in `browser_staticassets_test.go`: dashboard with `WithEmbeddedDatastarSDK(true)` behind a counting middleware, normal `chromedp.Reload()`, asserts the server saw `If-None-Match` -> 304 for BOTH `/health/datastar.js` and `/favicon.svg` (headless Chromium 158 fetches the favicon and revalidates it); PASS in ~18-21s, stable over two `-count=3` runs, lint 0 issues |
| FEATURES.md test-suite row recounted                    | 402 top-level test/benchmark/fuzz functions across 59 test files                                                                                                                                                                                                                                                                                                                                                            |
| Final gates on the end-of-leg tree                      | golangci-lint 0 issues; full `bash scripts/pre-push-checks.sh` exit 0 (`/tmp/ghd-prepush5.log`); earlier in the leg `go test -count=1 . ./cmd/... ./internal/...` green incl. browser suite (38s root package); a pre-push run before the FEATURES recount failed only on the test-count drift guard (400 claimed vs 401 actual), fixed                                                                                     |

## d) Self-critique: what I forgot, what I could have done better

1. **The ETag change shipped a panic path in `readFavicon` that this leg
   had to remove.** An embed read of a compiled-in file should never have
   had an error path; the right shape existed before the lint fix and I
   regressed it for `gochecknoglobals`.
2. **A first draft of the identity fix added a public accessor for a
   test.** Caught on review, not by a gate: no lint rule forbids test-only
   public API. The landed version uses an internal `pusher_export_test.go`
   instead.
3. **A sed mutation with `\t` under the mvdan shell corrupted
   `staticasset.go` for about a minute.** Repaired with the edit tool.
   Lesson: mutations only via the edit tool in this environment.
4. **The first `release-assess.sh` version counted `- Nothing yet.`
   placeholders as entries.** The synthetic-changelog test caught it before
   it could produce a wrong verdict in earnest.
5. **The pre-push battery's FEATURES count guard tripped on my own earlier
   test** (400 claimed vs 401 actual). A recount must be part of every
   test-adding change, not an afterthought before the report.
6. **`max-age=86400` is unchanged**, so the ETag only shortens the stale
   window after the day expires. The real fix (versioned URL or shorter
   max-age) is an owner decision and stays open.
7. **The daemon silence means roughly 9 hours of verified work sit
   uncommitted.** The owner question about push authority is now also a
   commit-authority question: without a commit there is nothing to push.

## e) Not verified

- CI on any commit after `9cb0d37` (the two local commits and this leg have
  never run in CI).
- Why the daemon stopped committing (16:04) and pushing (13:38).
- `nix build` of the flake packages (only `nix flake check` ran).
- The v0.14.0 release battery (`verify-release.sh`), since nothing is
  pushed.

## f) Next tasks

1. Owner: settle commit and push authority (question 1 below): restart the
   daemon, or authorize one manual commit + push by the assistant. Until
   then CI stays blind to `fc8eb6a`, `ea2bd4e` and this leg.
2. Owner: authorize the v0.14.0 cut and say who pushes the tag (question 2);
   `release-assess.sh` now derives minor, `v0.14.0`, on its own.
3. Owner: decide #40b, zero-config Play CDN versus embedded precompiled
   stylesheet (question 3), then implement the decision.
4. Owner: carry-over decisions (questions 4 to 8): ADR-0007 confirm or
   revert, Q2 live-mode boot snapshot, Q3 hub Off versus warn rows plus
   OIDC hub metrics exposure, SystemNix hub rollout, embedded-asset
   max-age or versioned URL.
5. Land this leg once authority exists: commit the 9 modified and 2 new
   files, push, watch CI on the result (including the browser job on
   Chromium 158).
6. Rebase dependabot #36 (golang Docker base) and #39 (Dockerfiles) on the
   new master, re-run checks, merge or close per policy.
7. Close #33, #38 and #35 with the gathered evidence (master CI green since
   `78733a3`; #35's failed run was a mid-edit daemon commit missing
   `internal/env`, nightly green since).
8. Make `scripts/check-master-green.sh` close its own issues when master is
   green (it opens #33-class issues but never closes them).
9. Decide the `file-size-check` policy (28 files over 350 lines): split
   plan or documented acceptance.
10. Triage the 128 erraudit warnings (deferred Close in `oidc.go` and
    `webhook.go` first) and the 39 hadolint warnings.
11. Hygiene rows: add `.config/metadata.yaml` to the dprint excludes, pin
    the `TestBrowserHostLock` lock order if it is a contract, set
    `/mnt/buildcache` retention (host level).
12. Larger standing rows: daemon guard against committing non-parsing
    scripts, a daemon watchdog, watchdog watched-list single-sourcing, the
    docs-gates backlog drain, the `AGENTS.md` restructure (blocked on the
    owner), the fleet templ-output proposal.

## g) Questions I cannot answer myself

1. **Commit and push authority (extended).** The daemon has made no commit
   since 16:04 and no push since 13:38; two commits (`fc8eb6a`, `ea2bd4e`)
   and this entire leg exist only on this machine. Restart the daemon, or
   authorize one manual commit + push by the assistant?
2. **v0.14.0 cut:** the changelog makes this a minor and
   `release-assess.sh` now derives that verdict on its own (Added=10,
   Changed=4, Fixed=5; commit prefixes say nothing useful in a daemon
   repo). Authorize the cut once CI is green, and say who pushes the tag.
3. **#40b:** zero-config Play CDN default, or an embedded precompiled
   stylesheet for consumers without `WithCSSPath`?
4. **ADR-0007:** confirm or revert (generated templ files are committed
   unformatted)?
5. **Q2, live-mode boot snapshot:** serve the `Start()` snapshot or
   evaluate live on first request?
6. **Q3, hub rows and metrics:** `cv/database`/`cv/graphrag` Off versus
   warn, and should an OIDC hub expose `/health/metrics`?
7. **SystemNix hub rollout** (`health.home.lan`): go or hold?
8. **Embedded-asset caching:** keep `max-age=86400` with the ETag, or move
   to a versioned URL / shorter max-age?
