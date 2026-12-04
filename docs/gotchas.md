# Session-Detail Gotchas

> Extracted from AGENTS.md 2026-10-10 (linter-budget trim, T20): the incident
> narratives and history behind each one-line pointer there. Load-bearing
> rules stay in AGENTS.md; this file keeps the evidence and the stories so
> nothing was lost to the trim.

## Release discipline (earned during the v0.7.0 cut; all four bit or paid off)

- **(0) Commit beats the daemon — verify batch → commit immediately.** The
  auto-daemon commits continuously and NEVER pushes: master can sit
  arbitrarily ahead of origin with CI blind to it — caveat (2026-09-22
  evening): the directive-restore commit reached origin BEFORE the explicit
  push ran (push printed "Everything up-to-date"), while later daemon
  commits sat unpushed, so SOMETHING auto-pushes under unknown conditions;
  never claim unpushed state without `git fetch` + comparing
  `master...origin/master`. The moment a batch is verified (build+tests
  green), `git add` + commit in the same tool-call chain, before starting
  the NEXT batch (the v0.7.0 release commit's message was lost this way,
  `ebf52d0`; four batches in the 2026-09-17 session); run `git status -sb`
  before any "CI is green" claim, pushing deliberately at milestones (push
  needs authorization). Release sessions start with
  `bash scripts/pre-push-checks.sh` (the desk gate) — see
  `docs/release-checklist.md` §4 gate 0.
- **(1) `nix fmt` runs AFTER the last `templ generate`** — SUPERSEDED
  2026-12-04 by ADR-0007 (`docs/adr/0007-generator-owned-templ-output.md`):
  `*_templ.go` is generator-owned and exempt from treefmt, so generation
  order no longer matters. Historical text kept for the record: every
  build/test app regenerates `view_templ.go` in raw form, so
  fmt-before-generate gets undone and the CI hygiene drift check goes red;
  canonical order was generate → fmt.
- **(2) Commit intent-bearing changes immediately after each verified
  batch** — the daemon ate the v0.7.0 release commit's message (`ebf52d0`);
  on 2026-09-10 two freshly written release scripts were swept into an
  adjacent auto-commit seconds before their intent commit landed. New
  files: commit right after their first successful run, before long
  verification chains. A long gate chain is ONE GIANT uncommitted window:
  on 2026-09-17 (v0.9.0) the daemon swept the raw templ output MID-CHAIN
  (`bdcb69c`, between the build's regenerate and nix fmt), so fmt + commit
  must run back-to-back at the chain's tail and the daemon commit gets
  folded forward, never rebased away.
- **(3) Push the TAG first, then master** — the master run's
  `fetch-depth: 0` checkout then sees the tag and the version-guard job
  cannot lose a fetch race.
- **(4) External-state verification is a script, not a memory** — proxy
  hash, sumdb, clean-dir consumer, GitHub Release state, CI on the release
  commit: `bash scripts/verify-release.sh <ver>`.

## The v0.10.1 dual-cut (2026-09-22)

v0.10.0's tag commit failed two hygiene CI jobs (missing CHANGELOG footer
link; the treefmt goimports bug — see AGENTS.md) and the release-draft
workflow's `awk -v` collapsed `\\[` to a plain `[`, turning the version
into a regex char-class so both tags' draft runs died with "no section
found" (fixed by index() matching, `83962f4`). Since tags are immutable,
the recovery was the green-CI re-cut v0.10.1 (identical code) with both
pages backfilled manually; verify-release check 5 permanently reports the
red draft run on both tags — a disclosed v0.8.0-class known exception, not
a quality-gate failure.

## The templ generator pin — history (rule in AGENTS.md)

The old split-brain: the flake's FOD regenerated with nixpkgs' `templ`, an
UNPINNED version that happened to equal go.mod's `v0.3.1020` on 2026-09-19
by coincidence — any nixpkgs bump would silently change the generated
output the golden tests pin. The rule was still missed once: the go.mod
bump to v0.3.1070 landed without the regenerated output, so the committed
`view_templ.go` stayed 0.3.1020-generated until 2026-10-08 — the first
fresh `nix run .#build` then failed five golden tests on whitespace-only
HTML drift (0.3.1070 folds the inter-component `" "` WriteString calls,
e.g. `</div> <div` → `</div><div`); regenerated files + refreshed goldens
are the canonical state now.

## Bisect wall `071c251..HEAD`

5+19 auto-daemon mid-edit commits do not compile (immutable history);
`git bisect skip` them (list in the audit doc's 2026-09-23 extension). Two
classes: torn-tree carriers, and the 2026-09-22+ go-directive-sweep tears
("updates to go.mod needed"). Root cause class: the daemon snapshots
half-wired trees — run `go build ./...` before walking away. Full audit:
`docs/status/archived/2026-09-04_19-15_bisectability-audit.md` (re-run the
extension's pinned-toolchain method — the ambient go now false-fails every
post-bump commit).

## UI dependency pins — history (rule in AGENTS.md)

The 2026-09-10 v1.16.0 audit retired the axe `definition-list`/`dlitem`
tolerance in `TestBrowser_Accessibility` after upstream templ-components#6
was fixed; the audit now fails on any serious/critical violation, both
themes. Undocumented sweeps have landed nine times (v1.19.2→v1.21.0 rode
the 2026-10-08 fleet sweep, daemon commit `54cdc59`; adopted deliberately
2026-10-09; v1.21.0→v1.23.0 rode the 2026-10-15 daemon churn, commit
`93d13fd`, re-audited 2026-10-25 with the full 19-test browser suite
green before the guard pins moved). Script-emitting upstream components
(CopyButton, Tooltip) are
vetted for nonce/CSP compatibility before adoption: per-element inline
scripts and unconditional `nonce=""` attributes clash with the
per-request-nonce and SSE-patch paths here. Upstream StatCard icon tiles
use `text-green-600` on the green tone — banned page-wide by
`TestRender_ContrastSafeStatusColors`, so stat-card tones stay in the
blue/purple families (contrast-measured).

## erraudit blank-identifier policy — history (rule in AGENTS.md)

RE-VERIFIED 2026-09-23 (erraudit 1c6809a): the old "strings.Cut blank
identifiers are a false positive" claim no longer reproduces — the
analyzer fires nothing on those sites, so the status.go directive was
removed (`docs/upstream/erraudit-nolint-audit-pattern-noop-issue-draft.md`
records the verification AND a real remaining bug: `nolint-audit` reports
a directive as NEEDED even when the analyzer produces no finding there,
and `nolint-audit ./...` silently answers "no directives" while `.` finds
them).

## go-structure-linter is skip-gated until the fleet bump

The step is off in `.buildflow.yml` because BuildFlow pins
go-structure-linter v0.10.0, whose SDK `Lint()` does not call
`LoadProjectConfig`: the `.go-structure-linter.yaml` `flat` preset (the
root package IS the public import path of this single-package library,
same rationale as go-datastar ADR-002) stays inert and 17
root-package-files errors gate every run. The config file is committed and
becomes effective the moment BuildFlow pins a release with project-config
support; unskip then (TODO_LIST Blocked row). Use the named preset rather
than a hand-maintained exclude list — it is the tool's own answer for
deliberately-flat packages.

## go-auto-upgrade's samber/lo suggestions are a deliberate non-adoption

stdlib2lo flags manual Filter/GroupBy loops and suggests adding
github.com/samber/lo; this module keeps zero runtime dependencies (same
policy as the hand-rolled rate limiter and metrics exposition), so those
suggestion warnings are noise, not work. BuildFlow runs the migrators
in-process and ignores `.go-auto-upgrade.json`, so there is currently no
per-project way to silence them — a fleet-level BuildFlow change, not a
per-repo script.

## branching-flow skip history (re-opened then re-gated)

UNSKIPPED 2026-09-22 under the branching-flow v0.6.2+ SDK severity cap
(findings land as warnings/observations, gate stays green). Earlier gate
condition, for the record: 24 PHANTOM_TYPE findings demanding named string
types across the PUBLIC option API (a breaking redesign needing a
versioning decision) and 2 BOOL_BLIND errors wanting Config/introspectModes
bools packed into bit flags; no scoping mechanism existed
(`.branching-flow.yml` carries only tuning knobs, BuildFlow's provider
hardcodes `analysis.RunAll` options, and the phantom/boolblind analyzers
ignore `//nolint` — only roleak/do honor it). The two INDEX_OUT_OF_RANGE
warnings it surfaced were false positives made structurally impossible
anyway (the latency histogram buckets are sized
`[len(latencyBucketBounds)]` at the type level).

## Detect-only advisories that are deliberate non-fixes

- branching-flow flags `Config`/`viewModel` field counts and bool clusters
  as bit-flag candidates: the With*-option surface is the library's public
  API and named bools beat packed flags for readability.
- go-humanize-linter suggests dustin/go-humanize (RelTime/Commaf), which
  would break the zero-runtime-deps policy. Resolution state (2026-10-08):
  the two genuine H003 matches carry reasoned `//nolint:gohumanize`
  directives (`dashboard.go` HealthCheck watchdog — millisecond precision
  beats RelTime's coarse buckets; `status.go` formatAge — the coarse stamp
  IS the anti-fingerprint accepted risk), so a manual
  `go-humanize-linter .` exits 0. Use the UNscoped `//nolint:gohumanize`
  form: golangci's nolintlint rejects the linter's own
  `//nolint:gohumanize:H003` colon-scoped syntax ("should match
  //nolint[:<linters>]"), and wsl_v5 wants no blank line between directive
  and statement. The third finding (H009 on `ExportHandler`) was an
  upstream detector bug — `getBasicLit` strips the unary minus, so
  `FormatFloat('g', -1, 64)` precision looked positive and CSV field
  delimiters looked like digit grouping — fixed in go-humanize-linter
  (sign-aware precision + `'f'`-verb check); the installed system binary
  lags until the next rebuild, so check `--version` against the repo HEAD
  before trusting its output.
- jscpd flags repeated test scaffolding, where per-test isolation is
  preferred over shared helpers.

All three report without gating — don't "fix" them into dependency
additions or API churn.

## art-dupl clone baseline gate (2026-10-25)

The second dedup audit (2026-09-23 browser-rig was the first) turned
clone acceptance into an enforced count, following the go-etag
`pre-release-check.sh` pattern:

- **Gate**: `pre-push-checks.sh` check 9 runs
  `art-dupl --type-aware --sort total-tokens -t 5 --ignore-tests .` and
  requires EXACTLY 1 production clone group. The accepted group is the
  `mapStatusToBadge` (status.go) / `timelineBadgeType` (view.templ)
  `display.BadgeType` return-type annotation pair — different business
  rules (live status vs timeline transition semantics) behind a 2-token
  type shape; merging them would need a flag parameter. Full rationale +
  calibration: `reports/dupl/2026-10-25_art-dupl-baseline.txt`.
- **What was extracted**: 18 hand-rolled `probe → dashboard.New → mux →
  RegisterRoutes → Start ×2 → cleanup` fixture tails across 8 files
  collapsed into `startDashboardFixture` (dashboard_test.go). One of the
  eighteen (`setupAllFailing`, evidence_integration_test.go) had already
  drifted — its cleanup forgot `probe.Shutdown()` — which is exactly the
  must-change-in-N-places failure class the gate exists for.
- **Parser trap**: art-dupl's trailing summary changes wording between
  flag combinations ("Detected 53 clone groups, 2 shown (…)" without
  `--ignore-tests` vs "Found total 1 clone groups." with it) — and under
  `set -euo pipefail`, `shown=$(grep -oE '[0-9]+ shown' …)` exiting 1 on
  a no-match silently killed the entire pre-push script with no message.
  The gate counts `^found [0-9]+ clones:` markers instead, with `|| true`.
- **Scale reference**: full-suite scan (tests included) sits at 53
  groups, all documented-acceptable test scaffolding (`t.Parallel()`,
  `defer s.cleanup()`, per-test mux/probe builds) — do not chase that
  number to zero; `--ignore-tests` keeps the gate on production code
  only, where per-test isolation does not apply.

## templ-generate races nix source snapshots (skip removed 2026-11-24)

The step re-raws `view_templ.go`/`page_scripts_templ.go` mid-run (templ
emits unformatted Go; canonical order is generate → fmt). BuildFlow lets
nix-evaluating steps run concurrently, and a `git+file` source snapshot
ingested during the raw window poisons the flake's treefmt-check
derivation: verified 2026-09-16, files were repaired by nix-fmt at
15:19:12 yet treefmt-check failed at 15:19:57 on gofumpt diffs against the
already-gone raw state — the check never saw the repaired tree. This made
nix-build fail nondeterministically (nix-build-verify 0/10 before the
skip, green after). With the step skipped the pipeline tree is immutable
and runs are deterministic; generated-file freshness stays owned by the CI
hygiene job and the flake apps (both regenerate pre-build). Unskip when
BuildFlow orders tree-mutating generators before all nix-evaluating steps
(fleet-level DAG change; TODO_LIST Blocked row — includes the
upstream-file vs local-patch decision).

UPDATE 2026-11-24: the owner deleted `.buildflow.yml` (its only active skip
was templ-generate) so BuildFlow owns regeneration — the step correctly
invokes `go tool templ generate`, the go.mod pin. The ordering gap is NOT
fixed at buildflow 4381a1e: a full run the same evening reproduced the race
in one shot — templ-generate rawed `*_templ.go` at 21:17:51, nix-fmt:detect
ran concurrently (18ms, cache-clean, never repaired), nix-build built the
treefmt-check derivation from the raw tree at 21:19:06 and failed with the
exact drv hash a raw tree deterministically produces; the auto-daemon also
committed the raw window twice that day (`6bffd1a` after a flake-app run,
`dc85129` mid-buildflow-run — the daemon half is independent of BuildFlow:
ANY regeneration, flake apps included, must be followed by `nix fmt` before
walking away). The DAG-ordering half — tree-mutating generators before all
nix-evaluating steps — remains the upstream fleet fix (TODO_LIST Blocked
row); until it lands, full runs that regenerate can go red on treefmt-check
and the recovery is always `nix fmt` + rebuild.

UPDATE 2026-12-04: ADR-0007 (`docs/adr/0007-generator-owned-templ-output.md`)
closes this class for THIS repo: `*_templ.go` is generator-owned (treefmt
skips it), so a regeneration is byte-identical to the committed file and
the snapshot timing no longer matters — neither for nix-build nor for the
daemon. The same day's incidents that triggered it: `7f46dd7` (the daemon
captured BuildFlow's raw window at 12:02, CI Hygiene red) and the
treefmt-check failure in the 11:54 BuildFlow run. The upstream BuildFlow
ordering fix stays valuable for repos that still post-format generated
files; it is no longer load-bearing here.

## BuildFlow-adjacent tool traps

1. `erraudit nolint-audit` takes a DIRECTORY argument, not a package
   pattern: `./...` doesn't exist as a directory and its best-effort walk
   silently reports "No directives found" — use `.`.
2. A stale erraudit binary fails the same audit with a bogus "go: updates
   to go.mod needed" package-load error; rebuilding from HEAD fixed it
   (same stale-binary class as the buildflow doctor check — trust
   `erraudit version`/git log, not PATH).
3. Never run Go tooling (erraudit, go list, tests) while a buildflow run is
   active: its go-mod/templ steps mutate go.mod and `*_templ.go`
   mid-flight and the concurrent loader reads torn state.
4. **BuildFlow's `go-mod-update` step sweeps the UI pins** — on 2026-09-22
   it bumped templ-components 1.18.0→1.19.1, go-datastar 0.5.0→0.6.0,
   go-health →v0.3.0, go-sse →0.6.1 in one run and the auto-daemon
   committed it (`68ac162`); the golden render tests caught the drift only
   after the fact and the commit had to be reverted, and the same run's
   go-mod-normalize downgraded the `go` directive 1.27.1→1.27 (breaking
   module loading against go-health's floor). Run local gates as
   `buildflow --build-mode dev --exclude go-mod-update` and check
   `git diff go.mod go.sum` after ANY buildflow run — the
   check-ui-pins.sh guard only fires in CI (Build+Test jobs), after the
   sweep already landed locally. RESOLVED 2026-09-25: go-health v0.4.1
   lowered its floor to minor form, this repo's directive settled at
   `go 1.27` legitimately, and go-version-auto-configure v0.2.0+ gates its
   own rewrites with a dependency-floor check (verified: the dashboard
   shape comes back dep-forced and the file is left untouched) — the
   check-go-directive.sh guard was deleted as obsolete. The
   go-mod-update sweep itself remains a real trap (see the
   templ-components revert).
5. The flake's nix-build steps fail on this machine with
   `lookup proxy.golang.org ... connection refused` (FOD sandbox DNS vs
   the local DNS blocker) — chronic 100% failure, environmental, not a
   code signal; `--exclude nix-hash-fix --exclude nix-build-verify` for
   local dev gates and trust CI for flake builds.

## Parallel-session handshake (2026-09-17: two sessions, one tree)

This repo routinely runs TWO agent sessions plus the auto-daemon. Before
ANY write: `git log --oneline -10`, `ls docs/status/ | tail`, `git status`.
The newest file in `docs/status/` is another session's handoff: it lists
what they landed (cross it off, don't redo it) and what they left.
Concurrency also means gate results go stale: re-run gates on the tip
immediately before pushing, and expect `nix run .#build`'s templ
regeneration to be swept into a daemon commit — run `nix fmt` and commit
the canonical formatting yourself if it lands raw.

## Deploy stack facts

Full facts live in `deploy/README.md` (digest-pinned, healthcheck-gated,
boot-verified 2026-09-23 with screenshot). Two machine-level traps: the
provisioned alert example takes `relativeTimeRange` as integer SECONDS,
not duration strings; host ports 8080/9090/3000 collide with other
projects on this machine — remap via a compose override with `!override`
port lists (plain overrides MERGE and still bind the taken port).

## chromedp daemon bump breaks the test build (2026-10-15 → 2026-10-25)

The 2026-10-15 daemon churn (commit `93d13fd`) swept chromedp to v0.21.0

- a floating cdproto pseudoversion. chromedp v0.21 is a breaking API
  generation (`chromedp.Run` returns two values, `Evaluate` went generic,
  `NewRemoteAllocator` moved) — the whole test build failed, not a single
  test. Recovery (2026-10-25): restore chromedp v0.16.0 + cdproto
  `v0.0.0-20260922220944-a19bff23514f` in go.mod/go.sum, then `go mod
tidy`. gopls keeps reporting v0.21-style diagnostics afterward (stale
  module cache view) — trust the nix gates, not the editor squiggles. The
  v0.21 migration stays a deliberate backlog item (TODO_LIST), not
  something to ride in on a daemon sweep.

## Probing the vendored Datastar bundle: ES module + colon grammar

Two traps cost a session its chips feature (2026-10-25):

1. The vendored SDK (`go-datastar/static`, v1.0.x bundle) is an ES
   MODULE. A classic `<script src=...>` throws `Unexpected token
   'export'` and the script never runs — probe pages must use
   `type="module"`. The dashboard's own `SDKScript` does this correctly;
   custom static probe pages must also register `/static/datastar.js`
   themselves (the browser-test `browserStaticJS` handler) or they 404
   the bundle and every Datastar attribute silently does nothing.
2. Plugin keys split on `:` only: `data-on:click` works,
   `data-on-click` is silently ignored (no console error). Same rule as
   `data-bind`/`data-class:hidden`. Signal assignment `$signal = 'v'`
   compiles to a proxy write and reactive attributes follow — verified
   against the bundle before trusting any generated-markup claim.

Methodology lesson: prove the grammar on a MINIMAL module-loaded static
page first; a failing full-stack browser test cannot distinguish
"grammar wrong" from "harness artifact".

## nolint directives for path-excluded linters are dead weight

`.golangci.yml` excludes gosec from ALL `_test.go` files, so any
`//nolint:gosec` directive in a test file suppresses nothing and
nolintlint flags it the moment the runner notices (6 directives, legacy
from before the exclusion rule, stripped 2026-10-25; also one gocognit
28 in `loadtest_test.go` fixed by extracting `streamOneClient`). Rule of
thumb: a nolint directive whose linter is excluded by a path rule is
dead by construction — check the exclusions section before adding a
directive anywhere, and expect strip-and-rerun to be the proof.

## CI was red for 11 days and nobody looked (2026-10-14 → 2026-10-25)

Two independent reds stacked on master: (1) 2026-10-15 the daemon bumped
templ-components to v1.23.0 while `check-ui-pins.sh` still expected
v1.21.0 (guard updated 2026-10-25); (2) the same guard's new SDK-bundle
hash check failed on every CI runner because the module cache is cold at
guard time and the script errored instead of running `go mod download`
(self-heal added 2026-10-25, cold-cache verified via
`GOMODCACHE=/tmp/... bash scripts/check-ui-pins.sh`). Last green run
before the fix: 2026-10-14. Lessons: a gate-script change is not done
until CI proves green on the commit carrying it (local-green ≠ CI-green
when the gate depends on environment state like a module cache), and
red-main needs a notification path (TODO_LIST row).

Also 2026-10-25: securitymd's `missing-response-time` rule only
recognizes conventional phrasings ("initial response", "respond
within", "within 24/48/72 hours") — SECURITY.md's accurate
"acknowledgement within 3 business days" failed it; reworded, meaning
unchanged.

## Consumer MVS drift is invisible to this repo's guard (2026-11-04)

"Projects that integrate us are failing CSS and Content Security policies"
turned out to be three stacked failure modes, none of them a dashboard bug
in the strict sense — every one is the library's integration CONTRACT
being invisible at the moment it matters:

1. **MVS takes the highest templ-components in the consumer's graph, not
   this repo's pin.** On 2026-11-04, 8 consumer graphs (ChastityAPI, CV,
   go-taskqueue, dnsblockd, dynamic-markdown-site, timesheets,
   library-policy, webphone) resolved templ-components v1.26.0 while this
   repo's CI tested v1.24.0 — the guard (`check-ui-pins.sh`) pins OUR
   go.mod and cannot see consumer graphs. v1.26.0 renamed the warning
   palette yellow→amber; consumers whose compiled CSS/manifests predate
   the rename render warn badges and alerts with no background. That is
   why the pins were ADOPTED at v1.26.0 the same day (eleventh movement,
   first deliberate one): converge the tested surface with the shipped
   surface. Consumers on the old palette after this: webphone (rebuilt
   `health.css` 2026-11-04), dnsblockd (`library-classes.txt` still
   carries the v1.24.0 badge line), dynamic-markdown-site (no dashboard
   CSS at all), library-policy (no CSS by design — minimal ADR-0009
   dogfood wiring).

2. **The dashboard ships no stylesheet — consumer Tailwind never scans
   the module cache.** Compiled CSS only exists if the consumer exposes
   class strings to Tailwind (sibling-checkout `@source`, vendored copy,
   or a copied class manifest) and passes `WithCSSPath`. Symptom: page
   renders, styling missing or partial. Remediation lives in README
   ("The two integration failure signatures") + `tc doctor`.

3. **CSP contracts break silently in both directions.** dynamic-markdown-
   site's dashboard routes bypassed its security middleware entirely
   (outer mux in `WithHealthProbes`) — no headers at all, and the site's
   global policy has no `'unsafe-eval'`, which the Datastar SDK needs
   (Function-constructor compilation; without it: `Error:
   GenerateExpression`, SSE never opens, page renders then never
   updates). Fixed there 2026-11-04 (scoped CSP lane + pinned test).
   go-taskqueue already composed `RecommendedCSP` with its own hardening
   (strip-and-reappend — CSP is first-occurrence-wins); that recurring
   local patch is the evidence behind the RecommendedCSP-hardening
   TODO_LIST row. library-policy serves the dashboard with no CSP
   headers at all (works by absence of policy).

Method note: the first consumer greps used `rg -E node_modules` — `-E`
is ripgrep's ENCODING flag, not exclude — producing silent
false-negatives ("no amber anywhere") until rerun with `-g '!…'`.
Trust greps only with verified flag semantics.

## The harness canvas: a11y audits measure against whatever CSS you serve (2026-10-25)

The browser-test harness serves a minimal CSS stand-in
(`browserStaticCSS`, browser_test.go) instead of full Tailwind. The
degraded-fixture axe audit initially flagged UA-default link colors that
pass in production — root cause: the stand-in set NO body background, so
every surface was transparent and axe-core evaluated contrast against
white even in dark color-scheme mode. The fix (mirror production:
`body { background-color: #ffffff }`, `html.dark body { #111827 }` plus
`[hidden] { display: none !important }` mirroring preflight) is a
standing rule, not a one-off:

- A harness CSS stand-in must reproduce every SURFACE the audit's
  contrast math can see (body canvas, dark canvas) and every PREFLIGHT
  behavior the page's visibility logic relies on (`[hidden]` — without
  it, all three connection-pill states render at once in the harness).
- When axe flags something "new", first ask what canvas the harness
  served — a wrong stand-in turns a passing page into failures and can
  equally mask real ones.
- The same lens applies in reverse: a harness that adds styling
  production lacks (Play-CDN-only classes, for example) proves nothing
  about the compiled-CSS deployment.

## Full-file doc rewrites need a row-by-row diff, not a spot check (2026-11-12)

The 2026-11-11 living-docs rebuild rewrote TODO_LIST.md wholesale; a whole-file
diff review caught the MVS watch row silently DROPPED in the rewrite (restored
before commit). Spot-checking a handful of lines cannot see a missing row.
Rule: after any full-file rebuild, diff against the previous version row-by-row
(git diff with word-diff for prose) and reconcile every removed line against an
explicit disposition (moved / merged / deliberately deleted). Same discipline
caught the second miss the same day: a table row's count-bearing claim said
"49 test files" where the CI gate counts 50 glob files — the recount tool
(`rg -c`) lists only files WITH matches, and one test file carries only generic
helpers (chromedp_eval_test.go), so the two counting methods differ by one.
When a CI gate compares counts, verify the gate's own counting method, not just
the number.

## grep -L exits 0 when it lists nothing (2026-11-12)

`grep -L` (files WITHOUT matches) is an inverted-conditional trap twice in one
session: a gate like `grep -L 'pattern' files || fail` PASSES when every file
matches (empty output, exit 0) AND when no file exists — both look like
success. In `if grep -L ...` shells, empty-listed success and no-candidates
success are indistinguishable. Gate scripts that mean "no file may still carry
the marker" should assert on the COUNT of listed files (`[ -z "$(grep -L ...)"
]` with the file list verified non-empty first) or use `! grep -q` on the
complement. Never trust the exit status alone.

## fresh:skip for token-poor status-report items (2026-11-12)

docs-gates freshness heuristics can false-positive on report items whose text
is too token-poor to date-match (a bare pointer or a one-clause residual).
The sanctioned escape is an HTML comment `<!-- fresh:skip -->` on the item
itself (used on the 16-43 report §f item 4) — not editing the item into
something longer just to satisfy the matcher. Prefer the marker to prose
inflation; the marker documents that staleness was CONSIDERED.

## Daemon-commit disclosure mapping at the next intent commit (standing)

When the auto-daemon captures session files as `chore:` commits mid-flow,
the next intent-bearing commit must DISCLOSE the mapping (which daemon
commit holds which content, verified via `git show`). Recipe in AGENTS.md
(daemon-race recovery (1)): verify HEAD's daemon commit holds the content,
then `git commit --amend` carries the full intent message. Worked example
from 2026-11-12: fixes captured as `1175a09`, LSP raw-regen captured as
`e6a5d3a`, the amend then relabeled the capture with the canonical
generate → fmt output. The templ LSP can rewrite `*_templ.go` between a
fmt and a `git add` — when staging generated files against that race,
snapshot the formatted bytes into the object DB (`git hash-object -w` +
`git update-index --cacheinfo`) so the commit content no longer depends on
the racing worktree.

## 26. buildflow's failed-only empty contract (2026-11-12)

`scripts/rerun-failed-uncached.sh` (BUILDFLOW_NO_RESULT_CACHE=1 +
`buildflow --failed-only`) is the ONLY sanctioned re-run path for a failed
buildflow step. Baseline verified live (T19/M23): when the last recorded
run has NO failed steps, buildflow rejects the invocation loudly
(`[Rejection:pipeline.failed_only_empty]` — "drop --failed-only to run
everything") instead of silently no-oping, and exits 0. That rejection is
the healthy shape: a re-run of a green tree means the operator wanted a
full run and should say so. The 2026-10-30 cache-green incident (a failed
test-race step "passing" in ~6s from cache) is the failure mode this
contract prevents recurring.

## 27. The relabel-daemon standing pattern (2026-11-12, exercised twice this session)

When an intent message must ride a commit the daemon already created and
PUSHED (the daemon beat the intent commit), the sanctioned relabel is:
(1) `git show` the daemon commit and verify it holds your content
byte-for-byte; (2) `git commit --amend` carries the full intent message
PLUS a daemon-disclosure line naming the relabeled hash and "no rebase";
(3) `git push --force-with-lease origin master` — lease-protected, so a
concurrent remote move fails the push instead of clobbering it. Plain
`--force` stays banned (fleet doctrine), rebasing a daemon commit away
stays banned, and the disclosure line is what makes the history honest:
a reader sees the intent message AND knows the capture was the daemon's.
This session's worked examples: 07b5d24 → f75506e (T14, browser helper
extraction) and 3a64191 → 70aa379 (T18, devShell tooling batch).
