# Status 2026-12-03 21:33 — webhook race fixed, OIDC metrics pin, ViewReader proven on real federation; CI red on a later foreign commit

Scope of this report: the 17:59→19:00 leg (the owner's "execute one step at a time" go) plus ground truth taken at 21:33. Nothing was executed between 19:00 and 21:33. Owner-gated items (Q1–Q3) untouched.

## Ground truth at 21:33:31 CET

| Fact                      | Value                                                                                                             |
| ------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| Dashboard HEAD            | `242f0b3` (2026-12-03 19:47), tree clean, 0/0 vs origin                                                           |
| Dashboard CI on `242f0b3` | push run **FAILURE** — only job `Hygiene (actionlint, templ drift, flake)`; the follow-up `workflow_run` is green |
| go-health HEAD            | `aa4c682` (19:22), tree clean, 0/0 vs origin, push run **success**                                                |
| Host load                 | 37 (1-min) on 32 cores, 64 users — down from 405 at 17:07                                                         |
| Deployed hub              | `79fc400` (unchanged, not re-checked)                                                                             |
| Commits                   | all daemon auto-commits; I committed and pushed nothing                                                           |

The red Hygiene job fails with "go tool templ generate + nix fmt produced diffs — commit the result". `242f0b3` carries 9 files committed at 19:47, an hour after my last edit (18:50, committed as `a6e4d4a`). I did not author or inspect that change; its drift is not diagnosed here.

## Self-review: what I forgot, what was worse than it should have been

- **I shipped a race and called the test fixed.** The 17:07 record said the webhook bound test was "20× green". CI at `7b1dd9a` then failed with `WARNING: DATA RACE` in exactly that test, which took seven unrelated tests down with it. My local runs had no `-race`. A concurrency test is not verified without the race detector.
- **I left a half-finished rename in the tree.** `me` → `ownUID` was applied to the declaration and not the use; the daemon committed it; Lint and Test went red. The 17:07 handoff did flag `browser_test.go` as unverified but called the gate tests PASS, which was no longer true.
- **A trailing `//nolint` died in the formatter.** `nix fmt` wrapped the call over four lines and the directive landed on the `)` line, where it covers nothing. Fixed by putting the directive on its own line above the statement; this is a repo-wide trap, not a one-off.
- **Edit tooling mistakes cost real time:** a malformed edit string, an edit that silently did not land because the file had just changed, a test written against a helper from the other test package and without the go-health import.
- **Federation "uncommitted" was stale within 45 minutes.** The daemon had committed it and a second session had started editing go-health (skill refs, fleet tooling, last write 18:11). I ran only read-only checks there and did not touch its files. The full `nix run .#gates` is still not run on the federation change.
- **Skipped silently between reports:** the Lint rerun result from 17:07 was never read before the handoff said "PASS".

## a) Fully done

| Item                                                             | Evidence                                                                                                                                                                                                                                             |
| ---------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `scripts_gate_test.go` compiles again; `nolint` formatter-stable | `nix run .#lint`: `0 issues. LINT_EXIT=0` on the tree that became `a6e4d4a`                                                                                                                                                                          |
| Browser skip line verified                                       | Chromium removed from PATH → `>>> browser suite: SELF-SKIPPED (no Chrome/Chromium binary found)` printed once for two skipped tests, `ok` in 0.125s; with the real browser the same tests PASS                                                       |
| Webhook bound test race-free                                     | `go test -race -run TestWebhook_BoundedInFlightVsSlowReceiver -count=30` → ok; old shape at `7b1dd9a` in a `/tmp` worktree → race detected at `:260`/`:307` (3 report hits in 12 runs)                                                               |
| `TestOIDC_MetricsRequireSession`                                 | PASS (0.27s): anonymous scrape 307, JSON scrape 401 `unauthenticated`, session 200 `text/plain` with `dashboard_health_`                                                                                                                             |
| FEATURES count                                                   | 397 → 398 funcs / 56 files, by the gate formula                                                                                                                                                                                                      |
| `bash scripts/pre-push-checks.sh`                                | `PREPUSH_EXIT=0` on the tree that became `a6e4d4a`                                                                                                                                                                                                   |
| ViewReader against the real `federation.Prober`                  | `/tmp` copy + `replace` → go-health HEAD: `var _ dashboard.ViewReader = (*federation.Prober)(nil)` compiles; one page render = 1 remote fetch (2.4ms), source card rendered. Control: `go doc …/federation@v0.10.0 Prober.ReadView` → no such method |
| go-health federation hardening                                   | is in HEAD (`federation/` tree == HEAD); `go vet ./federation/...` + `go test ./federation/... -count=1` ok; body cap at `fetch.go:180`, `ErrInvalidClient`, `HealthCheck` present                                                                   |

## b) Partially done

- **Red CI on dashboard** — the race I caused is fixed (`7b1dd9a` → `a6e4d4a`), but master is red again at `242f0b3` for a templ/fmt drift in a commit I did not make.
- **Full dashboard suite with `-race` on the final tree** — not run. Only the two changed tests were run with `-race`.
- **go-health gates** — federation package verified; `GOWORK=off nix run .#gates` never run because another session was mid-edit.
- **Docs** — none of the planned doc updates landed (see c).

## c) Not started

- AGENTS.md updates (dashboard: gate contract, `nolint` trap, race-detector rule; go-health: 220-line cap)
- README `ViewReader` section; TODO_LIST harvest; DOMAIN_LANGUAGE entries
- `BenchmarkMergedReadAndStatuses` re-measure and addendum correction
- markdownlint of the 17:07 report

## d) Badly handled

- Declared the webhook test fixed without `-race`; master was red for roughly 2.5 hours (`16:21Z` run until the fix landed).
- Half-applied rename committed by the daemon.

## e) What to improve

- Every concurrency or goroutine test ships with a `-race -count=N` run, recorded in the handoff.
- Handoffs state "unverified" for anything not re-run on the current tree; a daemon commit changes the tree under every claim.
- `nolint` directives go on their own line above the statement in this repo.
- Full `go test -race ./... -count=1` before any "done" on a shared test package.

## f) Next steps (priority order)

1. Diagnose the Hygiene templ-drift failure on `242f0b3` (who/what; run `go tool templ generate` + `nix fmt`, commit).
2. Dashboard full suite: `go test -race ./... -count=1` on the final tree, private GOCACHE.
3. Confirm dashboard CI green on the new HEAD.
4. go-health: `GOWORK=off nix run .#gates` once the other session's edits settle.
5. Re-read go-health FEATURES/CHANGELOG diffs from the other session for conflicts with the federation entries.
6. Dashboard AGENTS.md: gate reachability contract, `nolint` trap, race-detector rule, GOCACHE lesson, mutation recipe.
7. go-health AGENTS.md: condense, stay ≤ 220 lines.
8. README: `ViewReader` section after line 448.
9. TODO_LIST harvest (docs-health skill).
10. DOMAIN_LANGUAGE: reachability, ViewReader, generation-gated test.
11. markdownlint the 17:07 and 21:33 reports.
12. `BenchmarkMergedReadAndStatuses` re-measure; correct the addendum.
13. Add `pkgs.acl` to the dashboard flake `runtimeInputs` so the gate does not rely on ambient `getfacl`.
14. Persist the real-federation `ViewReader` test to land when the pin moves (park as a patch or TODO row).
15. Land Q3 decision output: if metrics should stay scrapeable behind OIDC, design a metrics exemption option (not built, owner-gated).
16. Re-verify the deployed hub after any SystemNix change (owner-gated).
17. Consider `GO_HEALTH_DASHBOARD_CHROME=` empty + no chromium printing the skip line in `nix run .#test` (ROADMAP §5 item) — verify it shows in the derivation.
18. Check whether the browser suite actually ran in CI's Test job vs the Browser job (the skip line now makes this visible).

## g) Questions (still the same three, unanswered)

- **Q1** — go-health release: cut the version that carries `ReadView` + the federation hardening (startup fast path and error text are observable) so the dashboard can move its pin? Which version number?
- **Q2** — live-mode contract: should the dashboard take its boot snapshot after `Start()` (current) or on first request?
- **Q3** — hub: `cv/database` / `cv/graphrag` as Off or warn, and should an OIDC hub expose `/health/metrics` to Prometheus (today it cannot: the scrape gets 307/401, now pinned by test)?

Waiting for instructions.
