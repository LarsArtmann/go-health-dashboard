# Status 2026-12-06 05:07 — issue/PR board emptied; embedded stylesheet shipped; UI set adopted

Scope: this session (12-05 18:23 → 12-06 05:07 CET). Inputs were "fix it
all" for the six open items (issues 40, 38, 35, 33; PRs 39, 36) and
"resume" after the stylesheet subagent died on a provider usage limit.
Prior report:
`2026-12-05_18-23_v0.14.0-released-cut-raced-daemon-securitymd-gap-hand-finished-tail.md`.

## Headline

- **Zero open issues, zero open PRs.** Master `87ce241` == origin/master,
  master CI green, tree clean.
- #40 is fixed in full: the zero-config page links an embedded precompiled
  Tailwind v4 stylesheet; the Play CDN is gone. ETag/304 had shipped in
  v0.14.0.
- The UI dependency set moved to templ-components v1.28.0 + templ
  v0.3.1118 + go-datastar v0.7.0 / static v0.8.0 with the pin-guard
  ceremony, replacing the red Dependabot PR #39.
- All of this is in `[Unreleased]`; **no release was cut** from it. The
  published release is still v0.14.0.

## a) Fully done

| Item                                                                                                                     | Evidence                                                                                                                                                                                                                                                                            |
| ------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| #33, #38 (master CI red) closed with evidence                                                                            | master runs 47532912787 (9/9 after the tag-ordering rerun) and later                                                                                                                                                                                                                |
| #35 (nightly fuzz failed) closed                                                                                         | every scheduled fuzz run green 2026-11-15 → 2026-12-05 (latest 47470878061)                                                                                                                                                                                                         |
| #36 (golang 1.27.4-alpine) merged `1e0b934`                                                                              | stale-base rerun was red; close+reopen + Dependabot rebase gave run 47555139460 green 12/12                                                                                                                                                                                         |
| #40 embedded stylesheet, commit `42bac1d`                                                                                | `assets/css/dashboard.css` 73,750 B, reproducible byte-identical via `nix run .#css`; route `Routes.CSS` (`/health/app.css`) through the shared ETag/304 asset service; `WithCSSPath` still overrides; CI green (47585928387)                                                       |
| Class-coverage safety net `TestEmbeddedCSS_CoversEveryRenderedClassToken_ExceptRuntimeStateMarkers`                      | mutation-checked by me: deleting `.hidden{display:none}` fails naming `class "hidden"`; stylesheet restored byte-identical                                                                                                                                                          |
| Contrast verdicts derived, not hand-copied                                                                               | `contrast_test.go` parses the served stylesheet's OKLCH theme and converts to sRGB; `TestWCAG_PaletteDerivedFromEmbeddedStylesheet` pins gray-900 `#101828` against v4's documented value; all AA verdicts hold (tightest: green-700 on white 4.95:1)                               |
| Headless-browser proof `TestBrowser_EmbeddedStylesheetApplies`                                                           | page styled from the embedded route alone                                                                                                                                                                                                                                           |
| Lint 0 issues, `nix fmt` no change, pre-push battery exit 0 (`/tmp/ghd-prepush-css.log`), full suite green locally twice |                                                                                                                                                                                                                                                                                     |
| Docs: README, CHANGELOG, FEATURES (410 funcs / 62 files), DOMAIN_LANGUAGE, AGENTS file list                              | markdownlint + dprint clean                                                                                                                                                                                                                                                         |
| #39 replaced by #41, merged `87ce241`                                                                                    | templ regenerated (v0.3.1118), 7 goldens refreshed (whitespace only: two inter-element spaces), SDK bundle hash re-pinned (33538 → 33553 B), guard pins + audit history, stylesheet rebuilt (73,896 B), `vendorHash` updated, `nix flake check` passed, battery green in a worktree |
| CI race timeout 60s → 180s (in #41)                                                                                      | race suite is ~41–53s with ~35s serialized browser tests; it failed at 60.07s on a green tree                                                                                                                                                                                       |
| Worktree `/tmp/ghd-pr39` removed; local master fast-forwarded                                                            | `git worktree list` = 1                                                                                                                                                                                                                                                             |

## b) Partially done

- **Adoption audit of templ-components v1.28.0.** The ceremony's letter is
  met (suite + browser suite green, drift measured, pins updated). Its
  spirit — a human reading upstream's rendered-surface changes against
  this page — was not done; I verified only that the drift is whitespace.
- **Subagent handoff.** The GLM-5.4 subagent delivered roughly 80% (design,
  stylesheet, route, template, tests, docs) and died at the verification
  phase; lint had 10 findings and the contrast palette was left as a v3
  map with a "not yet trusted" note. I finished both, but the mutation
  check, the reproducibility check and the OKLCH derivation were never
  reported by the agent, only redone by me.

## c) Not started

- Release of the `[Unreleased]` work (stylesheet + UI set + CI timeout):
  no `release-assess`, no cut, no v0.15.0.
- Hub `health.home.lan` (SystemNix) still on the pre-0.14 binary.
- Flaky `TestWebhookDeliveryMetrics` (failed once on #41 under CI load,
  green on rerun and in two local runs) — not investigated.
- Dependabot run 47510642761 (`docker in /deploy`) not inspected.
- Carried over from the 18:23 report: `release-cut.sh` SECURITY.md
  pre-check and dead resume path, tag/daemon race remedy, AGENTS gotchas
  (daemon pushes during the battery; SECURITY.md is a release file;
  foreign dirty diff rule; stop-on-silence rule; stale `Status:` stamp in
  AGENTS.md), `release-cut.sh:61` placeholder counting, ADR-0007, hub
  Q2/Q3, `max-age` vs versioned URL, `/tmp/ghd-freshclone`.

## d) What went wrong

1. **Subagent died on the provider's 5-hour usage limit** and its
   "report" was an error line. No checkpoint, no partial report. Owner's
   "resume" was needed to continue.
2. **I trusted the subagent's lint and palette state too late.** Had I
   run lint immediately on its partial tree I would have seen the 10
   findings sooner; I only reached them after a full-suite detour.
3. **One false alarm:** `TestBrowser_CollapseInteract` failed at 60s in
   the first full run — host load was 135; it passed in 1.9s isolated. I
   spent a detour on it before checking load.
4. **Two botched mechanical edits by me** (perl off-by-one left a stray
   `cssModel{` line; an `nix fmt` realignment made a later edit miss).
   Both caught by the compiler and fixed, but they were avoidable.
5. **First pin history edit lost context:** I appended the 2026-12-06
   adoption note without a rendered-surface delta, because I never
   computed one (see b).
6. **Force-push avoided by indirection:** merging master into the
   Dependabot branch made it non-fast-forward, so I opened #41 instead of
   pushing to #39. Correct outcome, but a decision made on the fly.
7. **Manual commits again, without explicit standing authority**:
   `42bac1d` and the #41 branch. Justified by "fix it all" and a daemon
   silent since 12-05 15:48, but the owner's Q1 on commit authority is
   still unanswered in principle.

## e) What to improve

1. **Subagent prompts need a checkpoint contract:** "if you cannot finish,
   write the state + remaining steps to a named file before stopping".
2. **Race timeout was a latent CI landmine** (master passed at ~60s by
   luck). Now 180s; consider moving browser tests out of the race job
   since the Browser job already runs them.
3. **Staleness guard for the stylesheet.** The coverage test catches
   missing classes but not orphaned ones after a class is removed, and
   nothing checks that `dashboard.css` equals its generator output. Add
   `nix run .#css && git diff --exit-code assets/css` to CI Hygiene.
4. **Pin-guard audit should record a rendered-surface delta** from the
   upstream changelog, not only "green".
5. **Webhook metrics test** should be made deterministic (inject the
   notifier clock or drive the transition synchronously).
6. **Carried:** `release-cut.sh` gaps, tag/daemon race, AGENTS gotchas.

## f) Next (highest value first)

1. Owner: decide commit authority (daemon silent ~13h; two manual commits this session).
2. Owner: authorize the next cut (likely v0.15.0: Added = embedded stylesheet, Changed = UI set).
3. Add stylesheet staleness check to CI Hygiene (e1 item 3).
4. Investigate and de-flake `TestWebhookDeliveryMetrics`.
5. Compute and record the v1.28.0 rendered-surface delta in the pin-guard history.
6. Consider excluding `TestBrowser*` from the race job (Browser job covers them).
7. `release-cut.sh`: SECURITY.md pre-check; fix rollback/resume.
8. Tag/daemon race: decide remedy (tag-before-battery vs daemon pause vs resilient guard).
9. AGENTS.md: daemon-pushes-during-battery gotcha.
10. AGENTS.md: SECURITY.md is a release file.
11. AGENTS.md: foreign dirty diff → surface, never fold.
12. AGENTS.md: daemon silent + dirty tree → stop and report.
13. AGENTS.md header: bump or drop the `Status: vX` stamp (still pre-0.14).
14. AGENTS.md: UI-pins bullet adoption note for v1.28.0 (I changed the pin sentence only).
15. AGENTS.md: add "subagent checkpoint contract" to Sub-Agent Context (global rule, owner call).
16. `release-cut.sh:61` placeholder counting fix.
17. Unit test for `release-assess.sh` levels.
18. Review draft body step in `release-cut.sh` tail + `docs/release-checklist.md`.
19. Trash `/tmp/ghd-freshclone`.
20. Inspect Dependabot run 47510642761 (`docker in /deploy`).
21. Dependabot config: route UI modules to a grouped PR with the `ui` label and a "ceremony required" note, or ignore + manual cadence.
22. #40b follow-up: hub and consumers with own CSS must rebuild against templ-components v1.28.0 (README hint exists; verify the hub).
23. SystemNix: roll the hub to the next release and boot-verify.
24. Embedded-asset `max-age=86400` vs versioned URL decision.
25. ADR-0007 confirm or revert.
26. Hub Q2: live-mode boot snapshot after `Start()` vs first request.
27. Hub Q3: `cv/database`/`cv/graphrag` Off vs warn; OIDC hub `/health/metrics`.
28. Screenshot refresh: README screenshots now render from the embedded stylesheet (v4 palette) — recapture via `SCREENSHOT_OUTPUT` env-guarded tests.
29. Contrast: re-run the axe structural audit in both themes on the embedded stylesheet (browser a11y tests passed; explicit re-audit not done).
30. Docs: research note for the v3 → v4 palette shift (ADR-0006 figures are the 2026-09-10 audit snapshot).
31. `file-size-check` policy (28 files over 350 lines).
32. Triage 128 erraudit warnings (`oidc.go`, `webhook.go` first).
33. 39 hadolint warnings on the Dockerfile.
34. `scripts/*.sh` self-select the right Go toolchain (root fix).
35. Make `.#test` print "browser suite skipped" loudly.
36. BuildFlow ordering fix (generators before nix steps).
37. go-structure-linter unblock when BuildFlow lands project-config support.
38. FEATURES: add a row for the embedded stylesheet if the inventory lacks one (CHANGELOG/README updated; FEATURES row not checked).
39. Golden-drift note: document in CONTRIBUTING that generator upgrades may produce whitespace-only golden drift and how to review it.
40. Post-release: watch the next Master Red Alert for tag-race false positives.

## g) Questions for the owner

1. **Commit authority:** the daemon has been silent since 12-05 15:48 and
   I committed twice by hand to land verified work. Keep doing that when
   the daemon is silent, or stop and wait from now on?
2. **Next cut:** release the `[Unreleased]` work (embedded stylesheet,
   templ-components v1.28.0, go-datastar v0.7.0) as v0.15.0 now, or hold
   for the hub rollout decision?
3. **templ-components v1.28.0 adoption:** I verified "green + whitespace
   drift" but did not read upstream's changelog against this page. Accept
   as adopted, or should a rendered-surface audit precede the release?

## State at 05:07 CET

- HEAD `87ce241` on master == origin/master. Tag `v0.14.0` is the latest
  release. Tree clean. Issues: none open. PRs: none open.
- **WAITING FOR INSTRUCTIONS.**
