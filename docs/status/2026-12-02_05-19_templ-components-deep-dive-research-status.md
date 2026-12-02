# Status — templ-components deep dive (research only, no deliverable yet)

**Date:** 2026-12-02 05:19 CET
**Session scope:** "How can we better use/leverage templ-components SUPERBLY
for great UI/UX? Write a DETAILED report to `docs/review/libs/<LIB-NAME>.md`."
**Repo HEAD:** `56e4906` (2026-11-29 13:31), branch `master`
**Consumer pin:** `templ-components v1.27.0` (`go.mod:15-18`), `go-datastar v0.6.2`,
`go-datastar/static v0.6.1` (`scripts/check-ui-pins.sh:136-150`)
**Library state:** local tag `v1.28.0` (2026-11-29 11:25), worktree content at
`utils.Version = "1.27.2"`, checkout git metadata broken (see §d3)

**Verdict up front: the research is done, the report is NOT written.** The
deliverable at `docs/review/libs/templ-components.md` does not exist; `docs/review/`
does not even exist. Everything below is the evidence ledger that report needs.

---

## 0. What the session actually did

Read the two governing skills (`library-deep-dive`, `templ-components`), then:

1. Read the consumer's whole render path: `view.templ` (725 lines),
   `page_scripts.templ` (244), `status.go` (1121), `handlers.go` (365),
   `options.go` (603), `csp.go`.
2. Read the library's actual sources — not the skill's summary: `display/card.templ`
   (StatCard/Card), `display/status_dot.templ` (StatusDot/LivePill),
   `display/tooltip.templ`, `display/list_note.templ`, `display/data_state.*`,
   `display/scrollback.templ`, `display/segment_bar.*`, `display/heatmap.go`,
   `display/table.templ`, `forms/filter_chips.go`, `layout/theme.templ`,
   `layout/datastar_nonce.go`, `utils/script.go`, `utils/format`, `cmd/tc`.
3. Diffed capability sets **across tags** (`v1.27.0`, `v1.27.1`, `v1.27.2`,
   `v1.28.0`) with `git show <tag>:<file>` — this is where the version-currency
   findings came from.
4. Counted the inventory myself: 53 display + 26 forms + 15 feedback + 11 layout
   - 12 navigation + 9 htmx + 8 datastar + 4 errorpage + 2 charts = **140 templ
     components at v1.28.0**, 4 recipe screens in the tree, 106 icon path entries.
5. Dispatched three read-only subagents (capability map, consumer audit, prior
   reports). Two reported; **the consumer-audit agent failed on a provider rate
   limit and was never re-dispatched** — I covered that ground manually instead.

---

## a) FULLY DONE

| #   | Item                                                                                                       | Evidence                                                                                                                                                                                       |
| --- | ---------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| a1  | Library capability map (packages, counts, props, contracts)                                                | `templ-components` SKILL + direct source reads; 140-component recount per package                                                                                                              |
| a2  | Consumer usage inventory (library source only, tests/docs excluded)                                        | symbols enumerated with `rg`; hand-rolled sites listed in §e                                                                                                                                   |
| a3  | Version-currency analysis across 4 tags                                                                    | `git show v1.27.0/v1.27.1/v1.27.2/v1.28.0:…`                                                                                                                                                   |
| a4  | Prior-report reconciliation (2026-08-09 and 2026-10-10 deep dives)                                         | subagent `candice-tc-prior-reports`; both reports read in full                                                                                                                                 |
| a5  | Verified the strongest new finding (SignalChipGroup vs `statusFilterChip`) against the real v1.28.0 source | `datastar/signal_chip.go`, `datastar/signal_chip.templ`                                                                                                                                        |
| a6  | Corrected a false subagent claim before it could ship                                                      | `ListNoteProps.Message` is **v1.27.1**, not v1.27.0 (`git show v1.27.0:display/list_note.templ` lines 34-51 vs `v1.27.1` lines 34-58)                                                          |
| a7  | Verified the Datastar CSP-mode opening (the `'unsafe-eval'` question)                                      | `layout/datastar_nonce.go:22-28` is byte-identical to `status.go:718-724`; v1.27.1 changelog documents nonce-only CSP                                                                          |
| a8  | Verified the Tooltip nonce rationale is factually wrong                                                    | `utils/script.go` at v1.27.0 already omits an empty nonce; `display/shared.go:475-477` routes Tooltip's script through it                                                                      |
| a9  | Identified the real Tooltip blocker (unnamed Tailwind groups)                                              | `display/tooltip.templ:75` `class="group …"` + `:85` `group-hover:block`; same pattern in `lightbox.templ:40,46`, `kanban.templ:163,335`, `collapsible_section.templ:26`                       |
| a10 | StatCard gap confirmed from source (no value tone, no hint)                                                | `display/card.templ:260-291` props; `:447` hard-codes `text-gray-900 dark:text-white` on `<dd>`                                                                                                |
| a11 | Heading-order defect found                                                                                 | `PageHeader` renders `<h1>` (`page_header.templ:60`); `Card`/`CollapsibleSection` default `h3` (`card.templ:52-55`, `collapsible_section.go:16,45`) → every group card skips `h2`              |
| a12 | CSS-delivery gap confirmed                                                                                 | no `vendor/`, no `*.css` in repo, Play-CDN fallback (`view.templ:125-141`); ADR-0050 (`tc css sync/check`, vendor-complete CSS) shipped in v1.28.0                                             |
| a13 | Pin-ceremony blast radius mapped                                                                           | `templ-components/datastar@v1.28.0` requires `go-datastar/static v0.8.0`; bundle 33,538 → 33,553 bytes; `check-ui-pins.sh:146-150` pins sha+size; `view.templ:122` pins `DatastarVersion1_0_3` |
| a14 | Findings ledger captured (this document) so nothing is lost                                                |                                                                                                                                                                                                |

---

## b) PARTIALLY DONE

| #  | Item                                                                                                                            | What is missing                                                                                                                                                                   |
| -- | ------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| b1 | Consumer usage inventory as a **per-symbol file:line table**                                                                    | Done by hand for the hot symbols; not exhaustive per symbol. The agent that would have produced it failed (rate limit)                                                            |
| b2 | Prior-report carry-forward ledger                                                                                               | Extracted (Stack, Badge.Dot, loading affordances, errorpage, Alert.Dismissible, CountBadge/FilterInput non-adoptions, ListNote); **not yet folded into a report section**         |
| b3 | Adoption scoring                                                                                                                | Rubric understood (M leveraged of A applicable, N/A needs a reason); **inventory rows drafted in my head/notes, no N/A=count, no derived score**                                  |
| b4 | Capability inventory table                                                                                                      | ~65 candidate rows identified; not consolidated, not deduplicated, not graded on paper                                                                                            |
| b5 | Upstream filing candidates                                                                                                      | Three identified (Tooltip/ Lightbox/Kanban named groups; StatCard `ValueTone`/`Hint`; responsive Table card-mode + ThemeToggle markup-only variant); **none written up or filed** |
| b6 | Docs drift in this repo (README's stale `'unsafe-eval'` claim and "Tailwind scans YOUR sources, not the module cache" guidance) | Noticed, located (`README.md:675-695`), **not fixed**                                                                                                                             |

---

## c) NOT STARTED

| #   | Item                                                                                     | Why it matters                                                                |
| --- | ---------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------- |
| c1  | **`docs/review/libs/templ-components.md`** (the actual ask)                              | The entire deliverable. Zero bytes written                                    |
| c2  | `docs/review/libs/` directory                                                            | Does not exist (`ls -d docs/review` → MISSING)                                |
| c3  | Derived adoption score (N / A / M, band)                                                 | The skill's Phase-4 rubric demands inputs, not a bare number                  |
| c4  | Ranked opportunity list (impact × ease)                                                  | The Pareto set is the actionable half                                         |
| c5  | Code examples for each recommended adoption                                              | Needed per finding                                                            |
| c6  | "How to verify" appendix + **replaying its commands**                                    | Skill Phase-8 bar: an audit whose own verify commands fail is self-refuting   |
| c7  | Reconciliation of the two prior reports' incompatible denominators (116 vs 87)           | Newer-and-narrower must state where it supersedes; A and B are not comparable |
| c8  | Index row (`docs/research/README.md` does not exist; `docs/review/` has no index either) | A report no fresh session can find is folklore                                |
| c9  | AGENTS.md memory line carrying the verdict + refresh trigger                             | Skill done-bar item                                                           |
| c10 | Any code change in this repo (README/CSP/pins/components)                                | Out of scope for a report, but zero execution happened                        |

---

## d) TOTALLY FUCKED UP

**d1. Deliverable-first violated.** I spent the whole turn on research and wrote
nothing. The user had to interrupt to get a status. A research note should have
been opened on disk at minute ~10 and grown in place; findings lived only in
context, so an interruption costs them.

**d2. Fan-out concurrency mistake.** I dispatched 3 subagents at once; one died
with `too many concurrent requests` and was never resumed. The skill's fleet
runbook says dispatch sequentially / resume in place. I then did the work myself,
which is fine, but I left a hole and did not re-dispatch.

**d3. Trusted a subagent claim that was wrong.** `candice-tc-prior-reports`
asserted `ListNoteProps.Message` exists at v1.27.0. It does not. Had I not
cross-checked with `git show v1.27.0:…`, the report would have told the owner
their `TODO_LIST.md:42` BLOCKED row was unblockable at the current pin — a false
"you can do this today". **Verify external claims against the artifact, always.**

**d4. The library checkout is broken and I nearly reported from it.** In
`/home/lars/projects/templ-components`: `core.bare = true`, `HEAD` →
`refs/heads/backup/tc-1.28.0-attempt` which has **no commits**, and a stale
`.git/index.corrupt`. Consequences:

- `git describe`, `git log`, `git status` all fail (`fatal: Not a valid object name HEAD`).
- The **working tree is v1.27.2**, while the **latest tag is v1.28.0** — the tree
  is mid-release, not a coherent commit.
- `recipes.Imprint` / `recipes.PrivacyPolicy` exist only as **untracked files**
  in this tree; they are in no tag and not on `master`.
  Any capability claim read from the tree needed a tag check. I did that, but the
  first 10 minutes were spent thinking the checkout was simply "v1.27.2".

**d5. Skill fan-out is broken right now.** The session banner reports:
`dangling skill link: /home/lars/.config/crush/skills/go-cqrs-lite` — 1 bad link
among 56. Unrelated to this task, but it means a skill may serve missing content,
and it is the exact class of failure the crush-config README documents.

**d6. Pre-existing dirty tree not mine and not triaged.** 17 tracked files are
modified at session start (AGENTS.md, CHANGELOG.md, README.md, dashboard.go,
pusher.go, view.templ, all 7 goldens, `*_templ.go`…). I did not touch them, did
not revert them, and did not investigate whether they are a daemon capture, a
half-finished UI batch, or generated drift. That ambiguity will confuse the next
session and any score snapshot ("is this HEAD?").

**d6b. The working tree does not compile — proven, not suspected.** The
uncommitted `pusher.go` changed `renderPatch` to take a second parameter
(`pusher.go:166`, called with `sourceStatuses` at `:154` and `:313`), but two
test files still call the old one-arg form: `sourcestatus_test.go:331` and
`status_bench_test.go:90`. gopls reports `WrongArgCount` on both. So the
"quality gate green at HEAD" bar in the deep-dive skill **cannot be claimed for
HEAD** — only for `56e4906`, and only once the tree is restored or the tests are
updated. I did not touch these files and did not fix them; someone else's batch
is mid-flight (it also touches `view.templ` and all 7 goldens). Resolve before
any release or report-shipping claim.

---

## e) WHAT WE SHOULD IMPROVE (findings worth acting on)

These are the report's payload, condensed. Citations are `path:line`.

### e1. Version currency is the single biggest lever

Pin is **v1.27.0**; current is **v1.28.0** (2026-11-29). Three tags of gap, and
the gap is unusually well-aimed at this repo:

| Release | What it unlocks here                                                                                                                                                                                                                                                                                                                              |
| ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| v1.27.1 | `datastar.SignalChip`/`SignalChipGroup` precursors, typed reactive builders (`Bind`, `On`, `Signals`, `Show`, `Text`, `Computed`), Datastar **CSP mode** + `layout.DatastarNonceAttrs`, `Sparkline.Responsive/ZeroAware/ShowZeroLine`, `ListNote.Message`, `CopyButtonScript` + `NoScript`, `wire.Action` fetch options, StatCard/StatusDot fixes |
| v1.27.2 | `utils.ScriptComponent` refuses a literal `</script>`; release-script gates                                                                                                                                                                                                                                                                       |
| v1.28.0 | Vendor-complete CSS (ADR-0050), `tc css sync` / `tc css check`, `SignalChipGroup` final shape                                                                                                                                                                                                                                                     |

**Bump blast radius (must be one change):** `go.mod` + `templ-components/{datastar,utils,icons}`

- `go-datastar/static` v0.6.1 → **v0.8.0** (MVS-forced; bundle 33,538 → **33,553**
  bytes, Datastar 1.0.3 → **1.0.4**) + `scripts/check-ui-pins.sh` (pins, sha, size,
  `utilities` lines) + `view.templ:122` `DatastarVersion1_0_3` → `1_0_4` + goldens
  (7) + **browser suite** (22 tests). `csp_policy_test.go` + `check-ui-pins.sh:246`
  also pin `'unsafe-eval'` and move in the same change if e1b lands.

### e1b. `'unsafe-eval'` can probably go (security + docs)

The repo already stamps `data-nonce` on `<html>` (`status.go:718-724`) and passes
the nonce to the SDK script (`view.templ:114-124`) — the exact pairing upstream
v1.27.1 documents for nonce-only CSP. Yet `cspPolicy` appends `'unsafe-eval'`
unconditionally (`csp.go:21-25`) and the doc comment calls it required
(`csp.go:44-50`). Proposed: include `'unsafe-eval'` **only when the nonce is
empty/invalid**, keep the strict policy otherwise, add a browser assertion of zero
`securitypolicyviolation` events. `layout.DatastarNonceAttrs` then replaces the
hand-rolled `rootNonceAttrs` (they are byte-identical).

### e2. `statusFilterChip` → `datastar.SignalChipGroup`

Hand-rolled at `view.templ:367-378` (button + `data-on:click` + `data-class` +
`data-attr:aria-pressed` + container `role="group"` at `view.templ:217-225`).
`datastar.SignalChipGroup` (v1.28.0) is the same widget with WCAG-measured
contrast, a `Count *int` badge per chip (we can show problem counts per chip —
new UX), signal-name validation, and a no-JS first paint. This is the highest
confidence swap in the whole audit.

### e3. `timelineNote` → `display.ListNote{Message: …}` — blocker is dead

`view.templ:556-562` hand-rolls ListNote's shell because `TODO_LIST.md:42` says
the `Message` hook is unreleased. **It shipped in v1.27.1** (verified). The row
and its premise are stale; the swap is now a one-liner.

### e4. `pageBootstrap` bypasses `utils.ScriptComponent`

`page_scripts.templ:92-97` writes `<script nonce=…>` by hand. That loses:
the `</script>` render-time refusal (v1.27.2), nonce resolution through
`utils.ContextWithNonce`/`templ.WithNonce`, and error wrapping. Pure win.

### e5. The `infoDisclosure`/`statusBadge` tooltip rationale is wrong on its stated premise

`view.templ:573-574` says `display.Tooltip` "emits its aria script with a nonce
attribute even for nonce-less pages". At **v1.27.0** Tooltip already routed
through `utils.ScriptComponent` (`display/shared.go:449-451`), which omits empty
nonces (`utils/script.go` at that tag). The **real** blocker is different and
bigger: Tooltip/Lightbox/Kanban all use **unnamed** Tailwind groups
(`tooltip.templ:75,85`; `lightbox.templ:40,46`; `kanban.templ:163,335`) while
`CollapsibleSection` itself declares an unnamed `group`
(`collapsible_section.templ:26`) — the exact "hover one badge, all tooltips open"
bug fixed in this repo on 2026-11-24. Adopting Tooltip today would reintroduce
it. **Upstream defect report**, not a component swap.

### e6. Latency card is a legitimate upstream gap

`view.templ:575-594` hand-rolls StatCard because `StatCardProps` has no value-tone
and no hint (`display/card.templ:260-291`; `<dd>` is hard-coded at `:447`).
Hand-rolled output mirrors StatCard bytes and is golden-pinned. Right move:
file `ValueTone`/`Hint` upstream, keep the hand-roll until then, and record the
decline so a future audit doesn't "discover" it again.

### e7. Accessibility: heading order skips `h2`

`PageHeader` is `<h1>` (`page_header.templ:60`); `Card` and `CollapsibleSection`
default to `h3` and we never set `TitleTag`. A screen-reader user navigating by
headings sees h1 → h3 for every group. Fix: `TitleTag: display.HeadingTagH2` on
group cards/sections, `HeadingTagH4` for the nested `EmptyState` inside a card.
axe's `heading-order` is a best-practice rule (off by default), which is why the
axe audit never caught it.

### e8. Connection pill is a library component we hand-rolled

`page_scripts.templ:63-78` reimplements `display.LivePill`, whose doc literally
says "the dashboard connection indicator shape" (`display/status_dot.templ:44-53`).
Adopting it brings `motion-reduce:animate-none` pulse handling and shared tone
classes. Add `datastar.SSEErrorHandling` + `feedback.ToastContainer` for the
missing a11y announcement on `error`/`retries-failed` (today only the pill's
`aria-live` text swap; no toast, no typed error copy).

### e9. Glanceability: the page has no proportion bar

`display.SegmentBar` (pass/warn/fail counts, legend with percentages, `role="img"`

- real legend list) is a zero-data-cost addition from the already-built view
  model. `display.DataState` formalises empty/unavailable/disabled (today: one
  `EmptyState` + a filter no-match variant), and would let the page say
  "stream stalled" honestly using the existing `PusherLastTick()`.

### e10. CopyButton is now usable inside SSE patches

v1.27.1 added `CopyButtonScript(nonce)` + `CopyButtonProps.NoScript` for
fragment-mounted buttons. Mount the script in the page shell and every check row
can carry a copy button for the raw check key / error text — a real operator win.

### e11. CSS is the biggest visual-quality hole

No `vendor/`, no compiled CSS in repo, Play-CDN fallback (`view.templ:125-141`).
The library now ships its hand-written CSS (`layout/embed.go`, ADR-0050) so the
vendored layout is complete: two Tailwind lines, or `tc css sync` without a vendor
tree, gated by `tc css check`. `README.md:675-695` still teaches the superseded
"Tailwind scans YOUR sources, not the module cache" path.

### e12. `layout.Stack` still unused (carried since 2026-08-09)

`view.templ:246` `<div class="mt-6 space-y-6">`; `layout.Stack` is the library's
single source of vertical rhythm. Either adopt it or write the decline.

### e13. Error path is a plain-text 500

`handlers.go:42` and `:122` `http.Error(...)`. `errorpage` is a **separate module**
(new pin cost) — a deliberate trade the report must state, with the alternative of
rendering a minimal component-based error page from the existing pins.

### e14. Sparkline is fixed-pixel in a fluid card

`view.templ:510-520` pins `Width: 480, Height: 64`. v1.27.1's `Responsive` mode
gives `viewBox` + `w-full h-auto`; `ZeroAware`/`ShowZeroLine` become available
(the 0..1 status scale is exactly the signed-series case those flags exist for).

### e15. Docs drift between this repo and upstream

- `README.md` states `'unsafe-eval'` is required (now conditional/removable).
- `README.md` teaches the pre-ADR-0050 CSS path.
- `TODO_LIST.md:42` premise is stale (e3).
- `ROADMAP.md:182` still asks to "verify not already shipped upstream" for
  `Badge.Dot` — it shipped (`display/badge.templ:37,88-89`); decide adopt/decline.

### e16. Library-side defects worth filing (verified in the library repo)

1. **Unnamed `group` variants** in Tooltip/Lightbox/Kanban → break inside any
   `group`-classed ancestor. Named groups (`group/tooltip`) fix it.
2. **`StatCard` has no value-tone / hint slot** → every dashboard with a
   judgment-colored metric hand-rolls the card.
3. **`ThemeToggle` ships button+script inseparably** → CSP page-shell consumers
   must copy the markup (`page_scripts.templ:22-30`). A markup-only variant (or
   `Script: false`) closes it.
4. **No responsive table card-mode** → every mobile dashboard hand-rolls
   `max-sm:[&:not(:first-child)]`-class stacking (`view.templ:304-354`).
5. **Doc drift in the library itself**: `display.LoadingDialog` is shipped but
   absent from `skill/SKILL.md` + catalogue; clone-group count says 149 in
   `docs/count-definitions.md` vs 137 in the newest `CHANGELOG.md` entry.

### e17. Prior deep dives are not comparable and not indexed

Score denominators changed 116 → 87 with no counting rule stated; the 2026-10-10
report silently dropped four still-open items (Stack, Badge.Dot, loading,
errorpage). `docs/research/` has no index README. The new report must state one
counting rule (I recommend: **capability families graded**, with the 140-component
inventory as the ceiling reference) and carry the dropped items forward.

---

## f) Up to 50 things to get done next

Ordered by impact ÷ effort. `[R]` = report content, `[C]` = code, `[D]` = docs,
`[U]` = upstream, `[G]` = gate/verify.

0. `[C]` Restore the tree to compiling: update `sourcestatus_test.go:331` and
   `status_bench_test.go:90` to the new `renderPatch(resp, sourceStatuses)`
   signature (or revert the uncommitted `pusher.go` change if it is not yours) —
   nothing below can be verified while the package does not build.
1. `[R]` Create `docs/review/libs/` and write `templ-components.md` (the ask).
2. `[R]` Derive the score: count inventory rows, subtract N/A, publish M of A + band.
3. `[R]` Rank opportunities by impact × ease and actually sort the table.
4. `[R]` Carry forward the four items the 2026-10-10 report dropped.
5. `[R]` State the supersession of both prior reports + the counting rule.
6. `[R]` Write code examples for the top 10 adoptions.
7. `[R]` Add the "How to verify" appendix and **replay every command**.
8. `[R]` Spot-check every `path:line` citation against the tree.
9. `[D]` Add an index row (create `docs/review/README.md` or extend docs index).
10. `[D]` AGENTS.md: pin/verdict/memory line + refresh trigger.
11. `[C]` Bump `templ-components` → v1.28.0 + `go-datastar/static` v0.8.0 in one change.
12. `[C]` Update `scripts/check-ui-pins.sh` pins, sha, size, rationale text.
13. `[C]` `DatastarVersion1_0_3` → `1_0_4` (`view.templ:122`).
14. `[C]` Regenerate goldens (`-golden-update`) and review the word-diff by hand.
15. `[G]` Run the browser suite (22 tests) after the bump; confirm CSP clean.
16. `[C]` `statusFilterChip` → `datastar.SignalChipGroup`, add per-chip counts.
17. `[C]` Replace the hand-rolled `<input>` filter with `datastar.Bind`.
18. `[C]` Replace raw `data-on:*`/`data-class`/`data-attr` strings with typed builders.
19. `[C]` `timelineNote` → `display.ListNote{Message: …}`; close `TODO_LIST.md:42`.
20. `[C]` `pageBootstrap` → `utils.ScriptComponent` (gain `</script>` guard).
21. `[C]` Conditional `'unsafe-eval'` in `csp.go`; `layout.DatastarNonceAttrs`.
22. `[G]` Browser test: zero `securitypolicyviolation` under nonce-only CSP.
23. `[C]` `connectionPill` → `display.LivePill` (three instances, class toggle).
24. `[C]` Add `datastar.SSEErrorHandling` + `feedback.ToastContainer`.
25. `[C]` `groupCountBadge` → `display.Badge{Pill: true, Type: …}`.
26. `[C]` `TitleTag: HeadingTagH2` on group Card/CollapsibleSection; H4 for nested EmptyState.
27. `[G]` Add a heading-order assertion (axe best-practice tag or a unit test).
28. `[C]` `Sparkline` → `Responsive: true` (+ `ZeroAware`/`ShowZeroLine` decision).
29. `[C]` Add `display.SegmentBar` pass/warn/fail overview.
30. `[C]` Adopt `display.DataState` for empty/unavailable; wire `PusherLastTick()` staleness.
31. `[C]` `layout.Stack` for the card column (or write the decline).
32. `[C]` `display.CopyButton` per check row + `CopyButtonScript` in shell + `NoScript`.
33. `[C]` `Table.Caption` + `StickyHeader` (+ `LazyRows` for large fleets).
34. `[C]` `<time>`/`RelativeTime` for timeline entries instead of preformatted strings.
35. `[C]` Optional `display.Scrollback` variant for the status-changes log.
36. `[C]` Decide `errorpage` (new module) vs a component-built minimal 500.
37. `[C]` Optional `CommandPalette` (⌘K) to jump/filter a service by name.
38. `[C]` Optional `forms.FilterChips`/`FilterToggleHref` for a no-JS, shareable `?status=` filter.
39. `[C]` `tc css sync` (or vendor + 2 lines) + compiled CSS in the example app.
40. `[G]` Wire `tc css check` + `tc doctor` into CI/pre-push as a drift gate.
41. `[D]` Fix README: `'unsafe-eval'` (conditional), CSS path (ADR-0050), `tc css check`.
42. `[D]` Fix `ROADMAP.md:182` (Badge.Dot already shipped upstream) and the Stack row.
43. `[D]` Correct `view.templ:573-574`'s tooltip rationale (nonce is not the blocker).
44. `[U]` File: unnamed `group` variants (Tooltip/Lightbox/Kanban).
45. `[U]` File: `StatCard` value-tone + hint slot.
46. `[U]` File: `ThemeToggle` markup-only variant (script consolidation).
47. `[U]` File: responsive table card-mode primitive.
48. `[U]` Fix the library checkout: `core.bare=false`, `HEAD` → `refs/heads/master`, drop `index.corrupt`.
49. `[D]` Report the library doc drift (`LoadingDialog` undocumented; 149 vs 137 clone count).
50. `[G]` Repoint the dangling skill link `/home/lars/.config/crush/skills/go-cqrs-lite`.

---

## g) Three questions I cannot answer myself

**g1. Where is the canonical report — and in which format?**
The instruction says `docs/review/libs/<LIB-NAME>.md` (Markdown, a directory that
does not exist). The `library-deep-dive` skill mandates a self-contained **HTML**
report at `docs/research/<date>_<lib>-deep-dive.html` with a screenshot gate. I
can't decide whether you want (a) the Markdown file only, (b) Markdown + the
skill's HTML artefact, or (c) Markdown now and HTML generated from it later.
Relatedly: do the two older HTML deep dives get superseded _in place_, or does the
new Markdown become the sole current reference?

**g2. Is the v1.28.0 bump in scope of this task, or plan-only?**
Adopting it drags `go-datastar/static` v0.6.1 → v0.8.0 (Datastar 1.0.3 → 1.0.4,
bundle bytes 33,538 → 33,553), rewrites 7 goldens, and needs the browser suite —
and the host's Chromium history says runtime verification rides CI. Do I execute
the bump as part of this work, or does the report only specify it for a dedicated
ceremony change?

**g3. Should I change the public CSP contract, and should I file upstream?**
Dropping `'unsafe-eval'` (when a nonce is present) changes `RecommendedCSP`'s
bytes, which `check-ui-pins.sh:246`, `csp_policy_test.go`, and downstream
consumers depend on. That is a consumer-compat call I should not make alone.
Separately: do you want the four upstream defects (e16) filed as issues now, or
only documented in the report for you to triage?
