# Status: CI green on both repos, webhook flake fixed and proven, go-tooling gate false positive fixed, go-health federation hardening coded but not yet committed or gated

Written 2026-12-03 17:07 CET, at the owner's request, then WAIT for instructions.
Covers the session leg from 13:12 CET (owner resumed work) to 17:07 CET.
Supersedes `2026-12-03_12-05_go-health-lint-fixed-gates-green-per-key-collapse-proven-webhook-flake-diagnosed.md`
for current state; that report keeps the earlier history.

## Scope line (what this report rests on)

- Everything below was run or read in this session. Numbers are from command output, not recalled.
- Not done this leg: `pre-push-checks.sh`, the full dashboard suite, a go-health `nix run .#gates`
  run, `nix run .#lint` in either repo on the final tree. See section b.
- Host load rose from 143 to 405 (1-minute average, 32 cores) during this leg. The shared Go build
  cache at `/mnt/buildcache` lost entries under that load: one lint run died with eight
  `could not import` typecheck errors that are cache corruption, not code findings.

## 0. Ground truth at report time

| Repo                | HEAD      | Tree                                                                         | Push state | Newest CI                       |
| ------------------- | --------- | ---------------------------------------------------------------------------- | ---------- | ------------------------------- |
| go-health-dashboard | `7b1dd9a` | `browser_test.go`, `scripts_gate_test.go` modified (uncommitted)             | 1 ahead    | push `951e0bc` success (13:01Z) |
| go-health           | `9b69452` | 8 files modified + `federation/health_audit_test.go` untracked (uncommitted) | 0 ahead    | push `9b69452` success (13:01Z) |

- go-health master on GitHub is GREEN for the first time since 2026-11-29: the push run on `9b69452`
  (the lint fix + `sort` removal) passed. The earlier red runs (`8e4673c`, `0f1e3fc`, `a575ba9`,
  `77fc771`, `bc363f9`) are history.
- Dashboard master is green on `951e0bc`. That commit contains the webhook test fix and the new gate
  script; `7b1dd9a` is one daemon commit ahead, unpushed. No CI verdict on the browser skip line.
- All commits are daemon commits. I committed and pushed nothing.
- Deployed hub still `79fc400`. SystemNix untouched.

## Self-review (the three questions)

**What did you forget?**

1. I ran `nix fmt` in the same command as the go-tooling gate after the gate had exited 1 (the `;`
   chained them). The fmt changed 0 files, so no harm, but the order was wrong: a failed gate must
   stop the chain.
2. I did not run the dashboard lint on the FINAL tree. The last complete lint run predates the
   browser skip line and the last test-file lint fixes.
3. I started go-health code edits without first re-checking that no repo-local buildflow run was
   active in go-health (go-health has no `go-tooling-gate.sh`). The three buildflow processes I
   listed were foreign or other-repo by name only; I did not read their cwd.
4. The FEATURES count row says 397 functions across 56 files. A subagent reported 397 across 55 at
   HEAD with "+10 funcs" for `scripts_gate_test.go`, which contradicts my own count (2 funcs).
   Unreconciled; the CI count gate will decide.

**What could you have done better?**

- My first draft of the gate fix had three bugs (an off-by-one in the mode pattern, an inverted
  aggregation, user ACL entries not matched against the uid). Probing caught all three before any
  commit, but a test should have existed before the code, not after.
- The first two scenario runs for the gate never exercised the blocking case: the decoy process
  died at once (nix coreutils rejects an unknown argv[0]) and then was exec-optimized away. I
  noticed only because the spawned PID was missing from the output.
- I trusted a subagent's summary line (the "+10 funcs" above) without checking it.

**What could you still improve?**

- One lint run at the end of each repo, on the final tree, before pausing.
- Record the lessons in AGENTS.md the moment they are learned (still not done, third leg running).

## a) FULLY DONE (verified locally; CI verdict where stated)

| #  | Item                                                                                                                                                                                                                                                                                                                                                                                                                                                                         | Evidence                                                                                                                                                                                                                                                                       |
| -- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| a1 | go-health CI red closed: push run on `9b69452` is green                                                                                                                                                                                                                                                                                                                                                                                                                      | `gh run list` 13:01:35Z success                                                                                                                                                                                                                                                |
| a2 | Dashboard CI: push run on `951e0bc` is green                                                                                                                                                                                                                                                                                                                                                                                                                                 | `gh run list` 13:01:38Z success                                                                                                                                                                                                                                                |
| a3 | Webhook bound test (`webhook_payload_test.go`): the 40-attempt retry loop is gone. The test waits on `notifier.inFlight == 0`, fires one transition, waits for it. Dead helper `waitForCond` removed                                                                                                                                                                                                                                                                         | `-count=20` green. Ordering proven: in a `/tmp` worktree, a `post` that releases its slot 300 ms after the handler, combined with the old wait, failed 5 of 5 runs. Worktree removed; `git log -S` shows the mutation was never committed                                      |
| a4 | go-tooling gate false positive fixed (`scripts/go-tooling-gate.sh`). Before: any buildflow process whose cwd is unreadable blocked all Go tooling. On this multi-user host that is every other account's buildflow, so the gate refused all dashboard tooling. Now: a PID owned by a different non-root uid is informational when that uid provably cannot traverse the repo path. Root-owned, unreadable-own, or open paths stay fail-closed                                | `shellcheck` clean; the nix store artifact rebuilt (it runs shellcheck at build); 15 reachability shapes probed by hand; scenario A (decoy in repo) exits 1 and names the PID; scenario B (decoy in `/tmp`) exits 0; live run showed two uid-62668 buildflows as informational |
| a5 | New `scripts_gate_test.go`: `TestGoToolingGate_TreeReachability` (10 cases) + `TestGoToolingGate_TreeReachabilityNamedACLs` (6 ACL shapes). Skips without `getfacl`/`setfacl`, and when no world-searchable scratch base exists                                                                                                                                                                                                                                              | both PASS in the devShell                                                                                                                                                                                                                                                      |
| a6 | Dashboard lint on the tree at `7b1dd9a` before the last fixes: the editor's `gci` warning on `browser_collapse_test.go:15` is FALSE (the CLI reported no gci finding). Three real findings in my new test file (prealloc, usetesting, varnamelen) fixed                                                                                                                                                                                                                      | lint log `/tmp/ghd-lint.log` first run                                                                                                                                                                                                                                         |
| a7 | FEATURES.md: all 8 edits of `ba5f992` re-read and verified against code by a read-only subagent: every code-checkable claim TRUE                                                                                                                                                                                                                                                                                                                                             | report in session, table reproduced in section f item 13                                                                                                                                                                                                                       |
| a8 | go-health federation hardening, CODED and unit-green, not yet committed by the daemon at report time: `WithClient(nil)` fails at `New` with the new `ErrInvalidClient`; `StartupHandler` answers 200 without fetching once latched; a body past the 1 MiB cap is reported as `response body exceeds the 1048576 byte cap` instead of a decode error; `Prober.HealthCheck(ctx)` implements `do.HealthcheckerWithContext` (wraps `health.ErrProbeUnhealthy` on a fail roll-up) | `go test ./... -count=1` in go-health: all packages ok. New tests: `TestHealthCheck_FollowsMergedVerdict`, `TestStartupHandler_LatchedAnswersWithoutFetching`, `TestCachedResponse_OversizedBodyIsNamedAsSuch`, plus a `nil client` case in `TestNew_Validation`, all PASS     |
| a9 | go-health docs for a8: CHANGELOG `[Unreleased]` entries (2 Added, 1 Changed, 2 Fixed); FEATURES federation row extended; `docs/federation-design.md` stale "or two reads" sentence now points at `ReadView`                                                                                                                                                                                                                                                                  | edited, not linted                                                                                                                                                                                                                                                             |

## b) PARTIALLY DONE

| #  | Item                                                                                                                                                                                       | State                                                                      | Missing                                                                                                  |
| -- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------- |
| b1 | go-health FEATURES: 16 rows attributed features to `probe.go` that live in `lifecycle.go`, `evaluation.go`, `cache.go`, `options.go`                                                       | all 16 rewritten per a verified table                                      | not re-read after the edit; no lint/docs-check run                                                       |
| b2 | Browser-suite loud skip line (f10): `browserSkipVerdict` in `browser_test.go`, called before both `t.Skip` sites, prints `>>> browser suite: SELF-SKIPPED (<reason>)` once per test binary | edited                                                                     | NOT compiled, NOT tested, NOT linted                                                                     |
| b3 | `scripts_gate_test.go` lint fixes (prealloc, usetesting nolint, `me` to `ownUID`)                                                                                                          | edited, tests PASS                                                         | final lint verdict missing (the rerun hit cache corruption)                                              |
| b4 | Dashboard lint on the final tree                                                                                                                                                           | two runs: one with 3 real findings (fixed), one killed by cache corruption | rerun with a private `GOCACHE` was started in the background; its result was NOT read before this report |

## c) NOT STARTED

- `bash scripts/pre-push-checks.sh` until OK (f4).
- Full dashboard `go test ./... -count=1` with the browser suite confirmed as RAN, not skipped (f5).
- go-health `nix run .#gates` on the new federation code (11 gates), and `buildflow` as the canonical
  lint surface there.
- go-health benchmark re-measure of `BenchmarkMergedReadAndStatuses` (f17); the addendum's numbers
  are still the earlier leg's.
- README `ViewReader` section (f7); TODO_LIST harvest (f8); AGENTS.md bullets in both repos (f9),
  including the gate's changed contract (the AGENTS.md bullet still says "unreadable cwd fails
  closed").
- DOMAIN_LANGUAGE entries for `ViewReader` and the gate verdict.
- Metrics behind OIDC: MEASURED by code reading only (a subagent quoted the path): the metrics
  handler is wrapped by the OIDC middleware, there is no exemption option, and a Prometheus scrape
  gets a 307 to the login route (or 401 with `Accept: application/json`). No test written (f11).
- `/tmp`-copy verification of `ViewReader` against go-health HEAD's real `federation.Prober` (f12).
  A subagent confirmed the signatures match exactly: `ReadView() (health.Response,
  map[string]health.Status)` on both sides.
- Dashboard PR CI failure on `d80ca27` (f37); "Fleet skew" failure and cancelled weekly fuzz on
  `bc363f9` (f27).
- Everything owner-gated.

## d) TOTALLY FUCKED UP

- Nothing broken and left broken. Two process errors, both caught in-session (self-review 1 and 3).
- Environment, not mine but it affects everyone: host load 405 on 32 cores, 79 users; the shared
  build cache is being trimmed under load, which turns lint/vet runs into false typecheck failures.

## e) WHAT WE SHOULD IMPROVE

1. The gate belongs in go-health too (it is BuildFlow-covered and has no gate script).
2. Lint must run with a private `GOCACHE` on this host while the shared cache is unstable.
3. A test should precede the code for anything safety-shaped (the gate's three draft bugs).
4. AGENTS.md is the lesson log; three legs have ended without writing to it.
5. FEATURES count rows are a drift gate; they must be recomputed from the gate's own formula at
   the very end of a leg, not mid-leg.

## f) NEXT (up to 50; "gate" marks what blocks it)

| #   | Task                                                                                                                                                                                                    | Repo            | Effort | Category | Gate                        |
| --- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------- | ------ | -------- | --------------------------- |
| f1  | Read the background lint result (`/tmp/ghd-lint.log`, `LINT_EXIT=`); if red on cache corruption rerun with `GOCACHE=/tmp/ghd-gocache`                                                                   | dashboard       | 10 min | gate     | none                        |
| f2  | Compile + test the browser skip line: `go vet .`, `go test . -run TestBrowser_ConnectionPill -count=1`, then a run with `GO_HEALTH_DASHBOARD_CHROME=/nonexistent` to see the line                       | dashboard       | 15 min | verify   | none                        |
| f3  | `nix fmt` on dashboard; confirm no `*_templ.go` moved; final `nix run .#lint`                                                                                                                           | dashboard       | 20 min | gate     | none                        |
| f4  | `bash scripts/pre-push-checks.sh` until OK; reconcile the FEATURES count (397/56) with its formula                                                                                                      | dashboard       | 20 min | gate     | none                        |
| f5  | Full dashboard `go test ./... -count=1` and confirm `>>> browser suite:` did not print SELF-SKIPPED                                                                                                     | dashboard       | 10 min | verify   | quiet host                  |
| f6  | go-health: `nix run .#gates` (11 gates) on the federation changes; `buildflow --build-mode dev` as the canonical lint                                                                                   | go-health       | 30 min | gate     | no repo-local buildflow run |
| f7  | go-health: re-read the 16 FEATURES attributions and the CHANGELOG diff once the daemon commits                                                                                                          | go-health       | 10 min | verify   | none                        |
| f8  | go-health: confirm the daemon committed and pushed; read CI on the new HEAD                                                                                                                             | go-health       | 5 min  | gate     | daemon                      |
| f9  | Dashboard: confirm the daemon pushed `7b1dd9a`+; read CI                                                                                                                                                | dashboard       | 5 min  | gate     | daemon                      |
| f10 | AGENTS.md (dashboard): gate contract change, `scripts_gate_test.go` + `browser_collapse_test.go` in the file map, isolated-worktree mutation recipe, webhook drain-on-slot lesson, `GOCACHE` under load | dashboard       | 20 min | docs     | none                        |
| f11 | AGENTS.md (go-health, at the 220-line cap): `federation/health_audit_test.go`, `ErrInvalidClient`, startup fast path; needs condensing first                                                            | go-health       | 20 min | docs     | none                        |
| f12 | README `ViewReader` section after line 448 (capability, fallback, one-read contract, cost paid on page loads, SSE connects, changing ticks)                                                             | dashboard       | 20 min | docs     | none                        |
| f13 | TODO_LIST.md harvest of this table and of the 12:05 report (docs-health HARVEST)                                                                                                                        | dashboard       | 20 min | docs     | none                        |
| f14 | DOMAIN_LANGUAGE: `ViewReader`, gate reachability terms                                                                                                                                                  | dashboard       | 10 min | docs     | none                        |
| f15 | Test pinning metrics-behind-OIDC (scraper gets 307/401) so the fact is recorded, whatever the owner decides                                                                                             | dashboard       | 20 min | test     | none                        |
| f16 | `/tmp` copy + `replace`: verify the dashboard's one-read path against go-health HEAD `federation.Prober` (signatures confirmed identical)                                                               | both            | 30 min | verify   | none                        |
| f17 | go-health: re-measure `BenchmarkMergedReadAndStatuses`, correct the addendum, add the `read_view` row to FEATURES benchmarks                                                                            | go-health       | 20 min | docs     | quiet host                  |
| f18 | Investigate the failed PR CI run on `d80ca27`                                                                                                                                                           | dashboard       | 15 min | CI       | none                        |
| f19 | Investigate "Fleet skew" failure + cancelled "Fuzz (weekly long)" on `bc363f9`                                                                                                                          | go-health       | 20 min | CI       | none                        |
| f20 | `view.templ:49` over-long comment line (f41 of the old table)                                                                                                                                           | dashboard       | 5 min  | docs     | none                        |
| f21 | README: document per-card persistence keys in source mode (old f44)                                                                                                                                     | dashboard       | 10 min | docs     | none                        |
| f22 | `HealthCheck` on `aggregate` too, same shape (old f14 second half)                                                                                                                                      | go-health       | 20 min | code     | design                      |
| f23 | 405 responses method-set-aware and JSON (old f21)                                                                                                                                                       | go-health       | 30 min | code     | none                        |
| f24 | `ReadViewContext` for disconnect-cancelled fetches (old f22)                                                                                                                                            | go-health       | 30 min | code     | design                      |
| f25 | Single-flight `fetchAll` (old f23)                                                                                                                                                                      | go-health       | 1 h    | code     | design                      |
| f26 | `BenchmarkReadinessHandler_StartupLatch` (old f25)                                                                                                                                                      | go-health       | 20 min | test     | none                        |
| f27 | "documented mode x Start" pins for cached and draining modes (old f26)                                                                                                                                  | go-health       | 30 min | test     | none                        |
| f28 | `version.go` "which is the truth" comment vs v0.10.0 (old f20)                                                                                                                                          | go-health       | 10 min | docs     | none                        |
| f29 | Release go-health carrying `ReadView` + the federation hardening, bump the dashboard pin                                                                                                                | both            | 1 h    | release  | Q1                          |
| f30 | Hub: `metrics`/`pushInterval` in SystemNix, redeploy, re-audit `health.home.lan`                                                                                                                        | SystemNix       | 1 h    | ops      | Q3                          |
| f31 | Hub: decide whether an OIDC hub exposes `/health/metrics` at all; runbook "SEVEN remotes"                                                                                                               | SystemNix       | 30 min | ops      | Q3                          |
| f32 | `cv/database` + `cv/graphrag` to `health.Off` or keep `warn`                                                                                                                                            | cv              | 20 min | ops      | Q3                          |
| f33 | Live-mode contract: keep "boot snapshot after Start" (old f35)                                                                                                                                          | go-health       | —      | decision | Q2                          |
| f34 | "Master Red Alert" parity on go-health (old f28)                                                                                                                                                        | go-health       | 30 min | CI       | owner                       |
| f35 | Daemon guard: no push when `go vet ./...` fails (old f29)                                                                                                                                               | fleet           | 1 h    | ops      | owner                       |
| f36 | Ruling: may a session fix another absent session's file when CI is red on it (old f50)                                                                                                                  | process         | —      | decision | owner                       |
| f37 | Four real warn rows on the hub (old f34)                                                                                                                                                                | tq, indexer-web | 1 h    | ops      | owner                       |
| f38 | Hub `/health/introspect` decision (old f40)                                                                                                                                                             | SystemNix       | —      | decision | owner                       |
| f39 | Go-taskqueue row 45 (b) pass-detail channel (old f36)                                                                                                                                                   | go-health, tq   | 1 h    | design   | design                      |
| f40 | `ReadView` on `aggregate` too (old f39)                                                                                                                                                                 | go-health       | 30 min | design   | design                      |
| f41 | templ-components deep-dive report (old f38)                                                                                                                                                             | dashboard       | 1 h    | docs     | none                        |
| f42 | Page-level "collapse all healthy" control (old f42)                                                                                                                                                     | dashboard       | 1 h    | UX       | none                        |
| f43 | Re-measure live page size after collapse once redeployed (old f43)                                                                                                                                      | SystemNix       | 15 min | ops      | after f30                   |
| f44 | docs-check `[Unreleased]` rule at commit time in go-health (old f45)                                                                                                                                    | go-health       | 30 min | CI       | none                        |
| f45 | `tools/doanalyzerv2` run on go-health HEAD after the code change (old f48)                                                                                                                              | go-health       | 15 min | audit    | none                        |
| f46 | Unit pin: daemon-window `*_templ.go` equals `nix fmt` output (old f47)                                                                                                                                  | dashboard       | 30 min | test     | none                        |
| f47 | Crush skill fan-out dangling link `go-cqrs-lite` (old f46)                                                                                                                                              | SKILLS          | 10 min | docs     | none                        |
| f48 | Copy `go-tooling-gate.sh` + its test into go-health (BuildFlow-covered, no gate today)                                                                                                                  | go-health       | 40 min | tooling  | none                        |
| f49 | Hub: whether `/health/introspect` and `/health/export` should be session-gated is the same OIDC question as f31                                                                                         | SystemNix       | —      | decision | owner                       |
| f50 | Re-run this report's items f1 to f9 before any owner-gated item; a red gate stops the list                                                                                                              | both            | —      | process  | none                        |

## g) Questions I can NOT answer myself (unchanged, still open)

1. **Release and push authority (Q1):** go-health HEAD now carries `ReadView` plus today's
   federation hardening (a new `HealthCheck` method, a new sentinel, a startup-handler behavior
   change). Should I cut the release (which version: these are additive, but the startup fast path
   and the oversized-body message are observable changes), bump the dashboard pin, and let the
   daemon ship both, or will you?
2. **Live-mode contract (Q2):** keep "boot snapshot after `Start` unless `WithLiveThrottle`"? It
   is pinned by three tests and go-taskqueue's plan depends on it.
3. **Hub exposure (Q3):** should `cv/database` and `cv/graphrag` become `health.Off` or stay
   visibly `warn`, and should an OIDC-protected hub expose `/health/metrics` at all? Measured by
   code reading: today a scraper cannot read it (307/401), and no exemption option exists.
