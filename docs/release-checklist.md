# Release Checklist

The release ceremony is scripted: one command assesses, one command
cuts and gates, one command verifies. This file is the short, true
description of that ceremony and the human decisions around it; follow
top to bottom. Version history source of truth: `CHANGELOG.md` (Keep a
Changelog).

The scripts are self-tested: `scripts/test-release-scripts.sh`
exercises the cut, its rollback and the verifiers on throwaway git
fixtures (CI Build job and pre-push gate 16).

## 1. Reconcile

- [ ] `git fetch && git status`: clean tree, synced with
      `origin/master`.
- [ ] Dependency pins intact: `bash scripts/check-ui-pins.sh` exits 0
      (pins live in `scripts/check-ui-pins.sh`; never restate versions
      here, they rot). Any movement must be a dedicated, audited change
      with a green browser suite, never a silent sweep.
- [ ] Fuzz registry in sync: every `func Fuzz…` in `fuzz_test.go` has a
      60s step in `.github/workflows/fuzz.yml` (registry-in-same-change
      rule: a new target without its nightly step never truly fuzzes).
- [ ] Tag ruleset intact: the `protect-release-tags` ruleset
      (id 23637848: `refs/tags/v*` deletion and non-fast-forward
      blocked, bypass never) is active. Break-glass = disable the rule
      in the web UI; re-create via the rulesets API if ever removed.
- [ ] `TODO_LIST.md` rows intended for this release are done or
      deferred.

## 2. CHANGELOG

The cut script re-heads this file (§5); your job is its content.

- [ ] Every merged change has a real entry under `[Unreleased]`
      (Added / Changed / Deprecated / Removed / Fixed / Security).
      Placeholder-only entries make the cut refuse: a cut ships
      content.
- [ ] Breaking or behavior-visible changes are duplicated in a
      **Compatibility** section with migration notes.

## 3. Version const

The cut script bumps `const Version` in `dashboard.go` in the same
commit as the tag. Before the cut the const must still equal the
latest tag, and so must the `AGENTS.md` status stamp; the script
checks both and refuses otherwise. The CI version-guard
(`scripts/check-version-guard.sh`) fails whenever the const and the
latest tag diverge; on push events it waits up to 300s for the tag to
reach origin, the window the tag-first push order (§5) closes.

- [ ] `FEATURES.md` Released row updated (and the README dependency
      matrix if `go.mod` versions moved); the script does not edit
      these.

## 4. Gates

Nobody runs the gates by hand anymore: the cut script runs them on the
tagged tree after committing (§5) and pushes nothing until all are
green. Watch the output, in this order:

- [ ] pre-push battery (`bash scripts/pre-push-checks.sh`, the desk
      consolidation of the FEATURES-count, version-vs-tag, pin-guard,
      fuzz registry, templ-pin and lint formulas)
- [ ] `nix run .#build`
- [ ] `nix run .#vet`
- [ ] `nix develop -c nix run .#test-race` (the full suite under the
      race detector, browser suite included)
- [ ] `nix flake check` (formatting drift included)
- [ ] `nix run .#vulncheck`

Knob `RELEASE_CUT_FAST=1` runs only the pre-push battery; CI still
runs the rest after the push.

Pipes are banned on gates: run `cmd > log 2>&1; rc=$?` and read `rc`.
`nix flake check | tail; echo $?` once reported tail's exit code on a
FAILING gate (the v0.8.0 near-miss false green).

Formatting note (ADR-0007, 2026-12-04): `*_templ.go` is
generator-owned. `templ generate` and `nix fmt` no longer interact:
every build/test app regenerates the generated files
byte-identically and `nix fmt` skips them. Canonical tail: build,
then `nix fmt`, then flake check.

## 5. Commit, tag, push

One command does the whole mechanical ceremony:
`bash scripts/release-cut.sh vX.Y.Z "<theme>"`.

It refuses unless every precondition holds: on master, clean tree, in
sync with `origin/master`, version above the latest tag, `[Unreleased]`
holding real entries whose kind fits the bump level
(Added/Changed/Removed under a patch bump is refused; override with
`RELEASE_CUT_ALLOW_LEVEL_MISMATCH=1`), the `Version` const equal to
the latest tag, and the `AGENTS.md` status stamp equal to the latest
tag.

Then it edits four files (`dashboard.go` const, `CHANGELOG.md` re-head
plus a fresh `[Unreleased]` plus footer links, `SECURITY.md` supported
row plus date, `AGENTS.md` stamp), commits them on the throwaway
branch `cut/<version>`, tags that commit, runs the gates (§4), pushes
the TAG first and only then fast-forwards master and pushes it.

Why a throwaway branch: nothing unverified may sit on master while
the gates run (the auto-commit daemon pushes master whenever it
wants), and because the tag reaches origin before master moves, the
CI version-guard never sees a bumped const without its tag (the
v0.14.0 cut: master was pushed during the battery, CI ran without the
tag and paged for nothing).

Rollback: on any failure before the tag is pushed everything is
undone, local tag and branch deleted, the files restored, master
checked out, so a re-run starts from the same clean state. After the
tag is on origin nothing is undone (tags are immutable); the script
then says what is left to do by hand.

Daemon-intent recovery (condensed; full recipes in AGENTS.md
"Daemon-race recovery recipes"):

- BEFORE writing: handshake (`git log --oneline -10`, `git status`,
  `ls docs/status/ | tail`); the newest status file may be another
  session's handoff.
- Intent commit lost to a daemon sweep: verify HEAD's daemon commit
  holds your content (`git show HEAD -- <files>`), then
  `git commit --amend` carries the full intent message. A split
  across several daemon commits is fine; the intent message
  discloses it. NEVER rebase daemon commits away.
- `.git/index.lock` during a commit: the daemon was mid-commit. Wait
  2s, re-check HEAD, amend-relabel again.

- [ ] Screenshots refreshed when the render changed:
      `bash scripts/capture-screenshots.sh` (one command, all three;
      light/dark/degraded subsets via argument), then EYEBALL the PNGs
      before cutting (v0.8.0 was eyeballed only post-push; it happened
      to be fine).

## 6. Verify

Two automations wake at tag push:
`.github/workflows/release-draft.yml` drafts the GitHub Release from
the tag's CHANGELOG section (extraction: `scripts/release-notes.sh`),
and CI runs on the release commit.

- [ ] `bash scripts/verify-release.sh vX.Y.Z pre --wait`: waits for
      CI, then checks the tag on origin, the proxy hash, the sumdb
      download, a clean consumer build, the draft Release page and
      that its body equals the CHANGELOG section, CI green, const ==
      tag.
- [ ] Read the draft before publishing: `gh release view vX.Y.Z`.
- [ ] Publish: `gh release edit vX.Y.Z --draft=false --latest`.
- [ ] `bash scripts/verify-release.sh vX.Y.Z`: the same chain against
      the published state.

Publish-ordering rule: publish only after `verify-release.sh ... pre
--wait` is green, which includes CI on the release commit. The v0.8.0
page was published 90 seconds before its CI went red (FEATURES drift
guard) and permanently points at a red-CI commit. Known exception: a
historical release commit whose CI failed can never green the CI
check retroactively (immutable tags); expected, not actionable; the
v0.8.0 page discloses it.

If a slow external surface (pkg.go.dev, proxy indexing) lags, poll on
a bounded loop (e.g. 30×10s), never two fetches and a shrug (the
v0.7.0 cut left pkg.go.dev dangling ~12 min for exactly that reason).

Release convention (decided 2026-09-17, codifying repo practice since
v0.6.0): 0.x releases are FULL releases marked Latest, no
`--prerelease` flag for pre-1.0 tags. Consumers pin versions; semver
0.x already signals instability.

Backfilling a page for a historical release without a draft: print
the section with `bash scripts/release-notes.sh vX.Y.Z` and run
`gh release create vX.Y.Z --title vX.Y.Z --notes-file <notes>` (pass
`--latest=false` when backfilling anything older than the current
Latest).

## 7. Tag and verifier expectations

- [ ] Tags are annotated, signed preferred (the cut script creates an
      annotated tag). `verify-release.sh` peels `refs/tags/vX^{}` and
      compares structurally; a lightweight tag or a moved tag behaves
      differently downstream (proxy Origin.Hash).
- [ ] Verifier expectations: every check in `verify-release.sh` must
      be expected-green for the tag you cut (proxy hash, sumdb,
      consumer run, CI-on-commit, release state). If any check's
      mechanics are unclear for your tag, STOP and read the script;
      never assume it generalizes.
- Anti-pattern ban in gate scripts: no `sort | tail -1` on
  heterogeneous shas; structural parsing (`^{}` peeling) only.

## 8. Close the loop

- [ ] Update `TODO_LIST.md` release rows to `DONE` with the tag/commit
      and verification evidence.
- [ ] Announce anything Compatibility-section-worthy to consumers.
- [ ] Run `bash scripts/check-release-pages.sh` by hand once after
      publishing. The nightly "Release integrity" workflow
      (`.github/workflows/release-check.yml`) backstops it: every tag
      needs a published Release page (a page missing for more than
      24h is an error, a younger one a warning), every CHANGELOG
      release section needs a tag, and a GitHub API failure is
      reported as itself.
