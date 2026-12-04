# Status 2026-12-04 00:55 — templ drift fixed, full race suite green, go-health gates green, docs landed

## Ground truth

- Dashboard: HEAD `8c49cc5`, tree clean, **10 commits ahead of origin** (nothing
  pushed by me). Full `go test -race ./... -count=1` on this tree: `ok`, browser
  suite RAN (zero `SELF-SKIPPED` lines). `nix run .#lint`: 0 issues.
  `bash scripts/pre-push-checks.sh`: all green (one warning: the last CI run on
  master is the red `242f0b3`, understood below).
- go-health: HEAD `1255b59`. `GOWORK=off nix run .#gates`: all 11 green.
- CI: the newest push run is still `242f0b3` (FAILURE, Hygiene). No run exists
  yet for the fixed HEAD; it needs a push, which is not mine to do.
- Host load during this leg: 37 to 282.

## Done this leg

| Step                                       | Result                                                                                                                                                                                                                                 |
| ------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Hygiene failure on `242f0b3`               | Cause: the daemon commit captured raw generator output (`var x =` shape) without `nix fmt`. Ran `go tool templ generate` then `nix fmt`; result is byte-identical to the pre-drift commit `4106a7a` and idempotent over a second round |
| Full race suite, first run                 | Two failures, no data races. `TestMetrics_RateLimitFamily` (third request 200 instead of 429) and `TestShutdown_StopsPusherLoopGoroutine` (surviving loops all created by sibling fixtures)                                            |
| `TestMetrics_RateLimitFamily`              | Root cause: the bucket refills fractionally (2 tokens/s), so a 0.5s scheduling gap under load refills a token. Window is now 10s (budget still two, gap requirement 5s, refill wait 5.5s). Passes 5x isolated under `-race`            |
| `TestShutdown_StopsPusherLoopGoroutine`    | Load-induced sibling churn beyond the ±2 slack; passes 5x isolated under `-race`. Real fix (identity attribution) is a TODO_LIST row                                                                                                   |
| go-health gates                            | All green on the federation hardening                                                                                                                                                                                                  |
| Benchmark `BenchmarkMergedReadAndStatuses` | Halving confirmed after the hardening: `both` about 70 kB / 697 allocs, `read_view` about 35 kB / 350 allocs. ns/op not comparable at load 280; dated note added to `docs/accessor-read-cost-design.md`                                |
| Dashboard `AGENTS.md`                      | Gate reachability contract; `-race` rule with isolated-worktree control recipe; trailing `//nolint` trap; private `GOCACHE` lesson; `scripts_gate_test.go` and `browser_collapse_test.go` in the file map                              |
| `README.md`                                | "One Read Per Render (`ViewReader`)" section before "How Real-Time Works"                                                                                                                                                              |
| `docs/DOMAIN_LANGUAGE.md`                  | Read Terms (`ViewReader`, read pass) and Tooling Terms (go-tooling gate, reachability, fractional refill)                                                                                                                              |
| `TODO_LIST.md`                             | Open: attributed pusher-loop leak test. Blocked: real-federation `ViewReader` test (pin move), owner decisions Q1 to Q3                                                                                                                |
| `flake.nix`                                | `pkgs.acl` added to devShell `runtimeInputs`; devShell builds and the gate tests use it                                                                                                                                                |
| markdownlint                               | Clean on the 17:07 and 21:33 reports and every doc touched here                                                                                                                                                                        |
| CI browser question (f18)                  | Answered: the Test job has no Chrome and self-skips browser tests; the dedicated Browser job runs `TestBrowser` with Chrome and is the runtime gate (green). No change needed                                                          |
| go-health `AGENTS.md`                      | Already 220 lines (the other session condensed it). Federation hardening is recorded in CHANGELOG, FEATURES and `docs/federation-design.md`; nothing added                                                                             |

## Not done, with reason

- **CI green on the fixed HEAD** — requires a push (10 commits ahead). Standing
  rule: I push nothing. The pre-push battery is green, so the push is ready.
- **`TestShutdown_StopsPusherLoopGoroutine` under extreme load** — still
  baseline-relative; TODO row filed.
- **Owner-gated items** — unchanged, waiting on Q1 to Q3.

## Foreign state to be aware of

- go-health working tree shows a deleted `zz_tmp_do_health_test.go`: a temp
  test file the daemon committed at `1255b59` and another session deleted
  session. Not mine; left untouched.
- Dashboard PR run `47210059463` (`be08d6d`, dependabot) fails on the same
  Hygiene drift because it sits on `242f0b3`; it should go green once rebased
  onto the fixed master.
