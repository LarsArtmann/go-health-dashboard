# Release Checklist

The ritual for cutting a release, learned by scar tissue across the
v0.3.x–v0.5.x cycles. Follow top to bottom; do not skip the gates.
Version history source of truth: `CHANGELOG.md` (Keep a Changelog).

## 1. Reconcile

- [ ] `git fetch && git status` — clean tree, synced with `origin/master`.
- [ ] Dependency pins intact: `scripts/check-ui-pins.sh` exits 0
      (pins live in that script — currently the templ-components v1.23.0
      family + go-datastar v0.6.2/static v0.6.1 + the SDK bundle sha;
      don't restate versions here, they rot).
      Any movement must be a dedicated, audited change with a green
      browser suite — never a silent sweep.
- [ ] Fuzz registry in sync: every `func Fuzz…` in `fuzz_test.go` has a
      60s step in `.github/workflows/fuzz.yml` (registry-in-same-change
      rule — a new target without its nightly step never truly fuzzes).
- [ ] Tag ruleset intact: the `protect-release-tags` ruleset
      (id 23637848: `refs/tags/v*` deletion + non-fast-forward blocked,
      bypass never) is active. Break-glass = disable the rule in the web
      UI; re-create via the rulesets API if ever removed.
- [ ] `TODO_LIST.md` rows intended for this release are done or deferred.

## 2. CHANGELOG

- [ ] Every merged change has an entry under `[Unreleased]`
      (Added / Changed / Deprecated / Removed / Fixed / Security).
- [ ] Breaking or behavior-visible changes are duplicated in a
      **Compatibility** section with migration notes.
- [ ] Re-head: `## [Unreleased]` → `## [X.Y.Z] - YYYY-MM-DD`, add a
      3–6 line blurb explaining the release's theme.

## 3. Version const

- [ ] Bump `const Version` in `dashboard.go` **in the same commit as
      the tag** — the CI version-guard job fails when the const and the
      latest tag diverge.
- [ ] Update the Released row in `FEATURES.md` (and the README
      dependency matrix if `go.mod` versions moved).

## 4. Gates (all green before anything is pushed)

Gate 0, before any edits: `bash scripts/pre-push-checks.sh` — the desk
consolidation of the FEATURES-count, version-vs-tag, pin-guard, fuzz
registry, templ-pin, and lint formulas (lint added 2026-10-11 after
three sessions where the desk gate went green while CI's Lint job
would have caught findings). It exists so a stale count, pin, or lint
finding is discovered AT THE DESK, not by CI after tagging (the
v0.8.0→v0.8.1 incident: the drift guard that failed CI is its check 1).

Pipes are banned on gates: run `cmd > log 2>&1; rc=$?` and read `rc` —
`nix flake check | tail; echo $?` once reported tail's exit code on a
FAILING gate (the v0.8.0 near-miss false green).

Formatting rule (ADR-0007, 2026-12-04): `*_templ.go` is generator-owned,
so `templ generate` and `nix fmt` no longer interact — every build/test
app regenerates the generated files byte-identically and `nix fmt` skips
them. The old ordering rule ("fmt AFTER the last generate", earned in the
v0.7.0 cut, fumble d-2) is retired. Canonical tail: build → `nix fmt` →
flake check.

- [ ] `nix run .#build`
- [ ] `nix run .#test-race`
- [ ] `nix run .#lint` (0 issues)
- [ ] `nix run .#vet`
- [ ] `nix flake check`
- [ ] Browser suite green after ANY render change (not just dependency
      movement — the unit suite cannot see CSP, a11y, or SDK-runtime
      regressions): `nix develop -c go test -run TestBrowser`
- [ ] `nix run .#vulncheck`

Contradiction stop-loss: if two tools disagree about the same gate
(`nix fmt` said "0 changed" while the treefmt check said "2 changed" —
v0.8.0), HALT the release until explained. The stale-cache recipe is
`nix fmt -- --no-cache`. A release-gating test run should print pass vs
skip counts (`-v` or counting `--- PASS`/`--- SKIP`) so "green" cannot
mean "silently skipped".

## 5. Commit, tag, push

Commit discipline: the auto-daemon commits continuously. Commit each
verified batch immediately — a multi-minute edit→commit window loses the
release commit's message to a `chore: auto-commit` heuristic (v0.7.0's
`ebf52d0` wears that scar permanently; it happened again 2026-09-10).

Daemon-intent recovery (condensed; full recipes in AGENTS.md "Daemon-race
recovery recipes"):

- BEFORE writing: handshake (`git log --oneline -10`, `git status`,
  `ls docs/status/ | tail`) — the newest status file may be another
  session's handoff.
- Intent commit lost to a daemon sweep: verify HEAD's daemon commit
  holds your content (`git show HEAD -- <files> | rg <fresh-symbol>`),
  then `git commit --amend` carries the full intent message. A split
  across several daemon commits is fine — the intent message discloses
  it. NEVER rebase daemon commits away.
- `.git/index.lock` during a commit: the daemon was mid-commit — wait
  2s, re-check HEAD, amend-relabel again.

- [ ] `nix fmt`, then commit `chore(release): vX.Y.Z — <theme>` with a
      body naming the user-visible changes.
- [ ] Annotated tag: `git tag -a vX.Y.Z -m "<notes>"` (signed tags
      encouraged: `git config tag.gpgSign true` once, then plain
      `git tag -a` produces signed tags).
- [ ] Screenshots refreshed when the render changed:
      `bash scripts/capture-screenshots.sh` (one command, all three;
      light/dark/degraded subsets via argument) — then EYEBALL the PNGs
      before pushing (v0.8.0 was eyeballed only post-push; it happened
      to be fine).
- [ ] Push order: TAG FIRST (`git push origin vX.Y.Z`), then master.
      The master CI run's `fetch-depth: 0` checkout then sees the tag and
      the version-guard job cannot lose a fetch race (validated on the
      v0.7.0 cut).

## 6. Verify

One command runs the whole chain (tag on origin, proxy hash == tag
commit, sumdb-verified fresh-cache download, clean-dir consumer
get/build/run, GitHub Release state, CI runs on the release commit):

- [ ] `bash scripts/verify-release.sh vX.Y.Z`

Publish-ordering rule: `gh release create` runs ONLY after
`verify-release.sh` is green AND CI is green on the release commit —
the v0.8.0 page was published 90 seconds before its CI went red
(FEATURES drift guard) and permanently points at a red-CI commit.
Known-exception: a historical release commit whose CI failed can never
green check 5 retroactively (immutable tags) — expected, not actionable;
the v0.8.0 page discloses it.

If a slow external surface (pkg.go.dev, proxy indexing) lags, poll on a
bounded loop (e.g. 30×10s) — never two fetches and a shrug (the v0.7.0
cut left pkg.go.dev dangling ~12 min for exactly that reason).

- [ ] Publish the draft the `release-draft.yml` workflow created at tag
      push (`gh release edit vX.Y.Z --draft=false --latest`; review its
      notes against `CHANGELOG.md` first — the workflow extracts the
      section automatically). Historical releases without a draft get
      their pages created the old way:
      `gh release create vX.Y.Z --title vX.Y.Z --notes-file <notes>`
      (pass `--latest=false` when backfilling anything older than the
      current Latest).

Release convention (decided 2026-09-17, codifying repo practice since
v0.6.0): 0.x releases are FULL releases marked Latest — no `--prerelease`
flag for pre-1.0 tags. Consumers pin versions; semver 0.x already signals
instability.

## 7. Pre-tag verifier expectations (d-4 addendum, 2026-10-12)

Before creating the tag, re-read `scripts/verify-release.sh` against the
tag you are ABOUT to create — the v0.11.0 cut found the verifier comparing
tag-object and peeled-commit shas through an order-dependent
`sort -u | tail -1` (fixed in `5d71768`): v0.10.2 passed by luck.

- [ ] Tag convention check: annotated (`git tag -a`), signed preferred —
      the verifier peels `refs/tags/vX^{}` and compares structurally; a
      lightweight tag or a moved tag behaves differently downstream
      (proxy Origin.Hash).
- [ ] Verifier expectations: every check in verify-release.sh must be
      expected-green for the tag type you cut (proxy hash, sumdb,
      consumer run, CI-on-commit, release state). If any check's
      mechanics are unclear for your tag, STOP and read the script —
      never assume it generalizes.
- Anti-pattern ban in gate scripts: no `sort | tail -1` on heterogeneous
  shas — structural parsing (`^{}` peeling) only.

## 8. Close the loop

- [ ] Update `TODO_LIST.md` release rows to `DONE` with the tag/commit
      and verification evidence.
- [ ] Announce anything Compatibility-section-worthy to consumers.
