#!/usr/bin/env bash
# UI-dependency pin guard.
#
# Fails unless the pinned UI dependency versions are exactly as audited.
#
# History: templ-components v1.12.0 re-introduced the LiveRegion busy-script
# `nonce=""` regression (upstream templ-components#7), and go-datastar
# v0.5.0 swapped the audited SDK bundle — three CSP-invariant tests failed
# and the breakage landed silently twice on 2026-09-04.
#
# Re-audited 2026-09-09 on templ-components v1.13.x + go-datastar v0.5.0
# (the #7 nonce guard present in v1.13.2; the v0.5.0 SDK bundle passed the
# full browser suite under strict CSP).
#
# Re-audited 2026-09-10 on templ-components v1.16.0 + go-datastar v0.5.0:
#   - the full browser suite (CSP-clean runtime, live SSE patch, a11y,
#     keyboard, metrics, aggregate, collapse, filter, pill, mobile) is
#     green on the bumped set,
#   - upstream templ-components#6 (StatCard <dl> markup) is FIXED in
#     v1.16.0 (dt+dd grouped in one wrapper div), so the axe
#     definition-list/dlitem tolerance in browser_test.go was retired,
#   - templ-components/utils is now a direct module and is pinned too.
# The v1.16.0 bump itself arrived as another unguarded sweep (fifth
# occurrence, 2026-09-10) — the guard caught it in CI, as designed.
#
# Re-audited 2026-09-16 on templ-components v1.17.0 + go-datastar v0.5.0:
#   - the v1.17.0 bump (a11y hardening + trust batch) arrived as another
#     unguarded daemon sweep (sixth occurrence, 2026-09-16); adopted as a
#     dedicated change after the full browser suite ran green on the
#     bumped set under strict CSP.
#
# Re-audited 2026-09-18 on templ-components v1.18.0 + go-datastar v0.5.0:
#   - the v1.18.0 bump arrived as an unguarded deps commit (seventh
#     occurrence, 2026-09-18); the full browser suite (incl. the dark-mode
#     axe re-audit) ran green on the bumped set under strict CSP before
#     these pins were updated in the same change.
#
# Re-audited 2026-10-09 on templ-components v1.21.0 + go-datastar v0.6.2:
#   - the v1.19.2 → v1.21.0 climb rode the 2026-10-08 fleet sweep (daemon
#     commit 54cdc59, eighth unguarded occurrence); the unit suite was
#     already green and the full browser suite (CSP, live SSE patch, axe
#     a11y both themes, keyboard, pill, collapse, filter, metrics, mobile)
#     ran green on the bumped set under strict CSP before these pins were
#     updated.
#   - templ-components/icons joined as a DIRECT dependency (timeline trend
#     glyphs, stat-card icons) at the same v1.21.0 — pinned from here on.
#
# Re-audited 2026-10-25 on templ-components v1.23.0 + go-datastar v0.6.2:
#   - the v1.21.0 → v1.23.0 climb rode the 2026-10-15 daemon churn (commit
#     93d13fd, ninth unguarded occurrence — the same commit series that
#     broke the chromedp test build); discovered red-guarded during the
#     2026-10-25 UI batch closeout.
#   - the full browser suite (19 tests: CSP, live SSE patch, axe both
#     themes, keyboard incl. links + new controls, pill, collapse, filter,
#     chips, evidence disclosure, metrics, mobile, off-row, retry) ran
#     green under strict CSP on the bumped set before these pins were
#     updated in the same change.
#
# Re-audited + ADOPTED 2026-10-28 on templ-components v1.24.0 +
# go-datastar v0.6.2:
#   - the v1.23.0 → v1.24.0 climb rode the 2026-10-28 daemon churn (commit
#     44d8a24, tenth unguarded occurrence); discovered red-guarded.
#   - v1.24.0 is an a11y-focused release (tone adapters, prose, position
#     helpers, a11y test hardening). Measured delta — module-cache source
#     diff + golden word-diff, re-derived after TWO earlier prose notes had
#     the Table change backwards (the wrapper does not lose its role; it
#     GAINS one):
#       - display.Table: the horizontal-scroll wrapper GAINS role="region",
#         plus aria-label when AriaLabel or Caption is set (unnamed regions
#         stay valid, they simply stay out of landmark rotors). The
#         dashboard passes neither, so this repo's ENTIRE rendered drift is
#         23 × `tabindex="0" role="region">` insertions across the 7
#         goldens (severity, source, zeroproven, publicmode, sourceproven,
#         trendtimeline, latencywarn).
#       - display.CopyButton: the label span LOSES role="status"
#         aria-live="polite"; a new sibling
#         <span data-tc-copy-status role="status" class="sr-only"> owns the
#         announcement (live regions must live outside interactive
#         elements); display/shared.go gains tcAnnounceCopy. NOT rendered by
#         this repo.
#       - errorpage 404: the search field's leading icon becomes a trailing
#         submit button (+ GoBackText/SearchSubmitLabel prop defaults). NOT
#         rendered by this repo — but the same release drifts 15 of
#         DiscordSync's internal/web snapshots.
#   - goldens regenerated and reviewed in the same change:
#     `go test -run TestGoldenRender -golden-update .`
#   - CEREMONY DEVIATION, recorded honestly: this host's Chromium cannot
#     complete any http(s) navigation (twelve hypotheses eliminated; netlog
#     shows the GET never written; browser_test.go's preflight skips all 19
#     browser tests in 12s with the reason), so the local browser half of
#     the ceremony could not run for this adoption. Runtime-DOM verification
#     rides CI's browser job (it installs its own Chrome); if that job goes
#     red on v1.24.0, revert pins + go.mod in one dedicated change.
#
# Re-audited + ADOPTED 2026-11-04 on templ-components v1.26.0 +
# go-datastar v0.6.2:
#   - MOTIVATION, fleet-level: 8 consumer graphs (ChastityAPI, CV,
#     go-taskqueue, dnsblockd, dynamic-markdown-site, timesheets,
#     library-policy, webphone) already resolve v1.26.0 via MVS — their own
#     templ-components needs outrank this repo's pin, so the dashboard was
#     CI-tested on v1.24.0 while consumers RAN v1.26.0. Adopting converges
#     the tested surface with the shipped surface.
#   - Measured delta (module-cache diff + golden word-diff, all 7 goldens
#     regenerated): display.Badge warning palette yellow→amber
#     (bg-amber-100/text-amber-800 + darks); layout.Base unchanged for this
#     repo (v1.26.0's color-scheme meta addition is layout.Minimal-only,
#     theme-toggle storage-sync lives in upstream's toggle script, not the
#     hand-rolled page script); feedback.Alert/StatCard/Table/datastar
#     byte-identical; display.Sparkline coordinate fix not rendered here.
#   - groupCountTone (status.go) migrated yellow→amber in the same change:
#     its doc comment mirrors upstream BadgeWarning fills, and leaving it
#     yellow would ship BOTH palettes to every consumer's compiled CSS.
#   - CEREMONY DEVIATION as in the v1.24.0 entry: this host's Chromium
#     cannot complete http(s) navigation; runtime-DOM verification rides
#     CI's browser job. A red there means revert pins + go.mod in one
#     change.
#
# Re-audited + ADOPTED 2026-11-04 (second wave) on templ-components
# v1.27.0 + templ v0.3.1100 — the PAIRED release (upstream requires
# templ-components >= v1.27.0 to pair with templ >= v0.3.1100 in go.mod
# AND the generator; the v0.3.1100 generator emits
# templruntime.NewAttributeExpression, which older templ runtimes do not
# provide — mixing fails with undefined compile errors). The bump arrived
# via a parallel buildflow go-mod-update sweep; adopted as a dedicated
# change: go.mod + regeneration (`go tool templ generate` — the stamp
# guard pins the generator half mechanically) + these pins in one commit.
# Measured delta: v1.27.0's changed surface (Slider live track fill,
# Accordion exclusive name-grouping, autofill tint, docs-site code
# chrome, dark-mode scan additions) is NOT rendered by this dashboard;
# the full unit suite including all golden renders is green on the
# v1.27.0 set. Runtime verification rides CI's browser job (host
# Chromium cannot load http(s)); a red there means revert pins + go.mod
# in one change.
#
# Re-audited + ADOPTED 2026-12-06 on templ-components v1.28.0 + templ
# v0.3.1118 + go-datastar v0.7.0 / static v0.8.0. The bump merged as
# PR #41, replacing the red Dependabot PR #39; the upstream tags
# templ-components v1.28.0 and go-datastar/static v0.8.0 have no
# GitHub Release objects, so the evidence is the module-cache source
# diff plus upstream's own CHANGELOG.md inside the templ-components
# module (most of the bump is filed there under the 1.27.1 and
# 1.27.2 headings). Verdict: v1.28.0 changes no element, attribute,
# class, ARIA attribute or script in anything this page renders;
# the 7 goldens differ from the v1.27.0 set only by two spaces
# inside the StatCard grid (one after the grid's opening tag, one
# between the first two StatCards), emitted by this repo's own
# templates regenerated with templ v0.3.1118. Changed upstream but
# neutral for this page: feedback styles now resolve through
# tone.For (byte-equal for the tones used here); accent tokens are
# emitted (this page uses semantic tones only, zero accent classes
# in goldens and assets/css/dashboard.css); the Badge body moved
# into a child template (Dot is false on every badge here); StatCard
# interactive attributes apply only with Href/HxGet (none here); the
# Grid element was extracted (fixed GridCols3/2 here); Sparkline
# gained options (all off here); linked Table rows changed (rows
# here carry no Href); utils.ScriptComponent now errors on a literal
# closing script tag (no rendered script body contains one).
# go-datastar v0.7.0 only refactors option plumbing and its script
# handler (no change to the SSE patch markup). The one behaviour
# change: the self-hosted /health/datastar.js route serves Datastar
# 1.0.4 instead of 1.0.3 (33,553 bytes, the sha pinned below). Not
# verified by that audit: nothing was built or run during it;
# "suite green" is the claim of the PR's CI run.
#
# CEREMONY RULE: if you bump any of these dependencies, update the pins
# in this file IN THE SAME CHANGE and re-run the browser suite. A bump
# without its guard update leaves CI red for every subsequent commit.
#
# REMOVAL CONDITION: the guard stays (decision 2026-09-09, user sign-off
# pending) — five unguarded sweeps say version movement needs a dedicated
# change that updates these pins and re-runs the browser suite.
set -euo pipefail

expected_templ_components="v1.28.0"
expected_templ_components_datastar="v1.28.0"
expected_templ_components_utils="v1.28.0"
expected_templ_components_icons="v1.28.0"
expected_go_datastar="v0.7.0"
expected_go_datastar_static="v0.8.0"

# The exact bytes of the pinned SDK bundle (go-datastar/static datastar.js).
# Upstream pins the same sha in its own checksum_test.go; this is the
# consumer-side belt-and-suspenders: even a same-version module-cache
# anomaly cannot swap the bundle silently. Size is the coarse canary.
expected_sdk_sha256="727844adfc825ee651fb93c544a2a739986f9a21820a94524b35f0cac470cf91"
expected_sdk_bytes="33553"

cd "$(dirname "$0")/.."
# shellcheck source=scripts/go-select.sh
source scripts/go-select.sh

fail=0
check_pin() {
	local module="$1" expected="$2"
	# || true: on a cold cache with downloads fully blocked the version
	# query itself cannot resolve — the guard must still reach its own
	# loud ::error:: path below (empty actual mismatches the pin) instead
	# of dying on the raw tool error under set -e (caught by the
	# cold-cache behavior test, 2026-11-12).
	actual=$("${GO[@]}" list -m "$module" </dev/null 2>/dev/null | awk '{print $2}') || true
	if [[ "$actual" == "$expected" ]]; then
		echo "OK  $module $actual"
	else
		echo "::error::$module is $actual, expected pinned $expected — UI dependency movement is a dedicated change: audit the markup delta (module-cache source diff), regen goldens (go test -run TestGoldenRender -golden-update .), run the browser suite, and update these pins in the same change; see scripts/check-ui-pins.sh audit history"
		fail=1
	fi
}

check_pin github.com/larsartmann/templ-components "$expected_templ_components"
check_pin github.com/larsartmann/templ-components/datastar "$expected_templ_components_datastar"
check_pin github.com/larsartmann/templ-components/utils "$expected_templ_components_utils"
check_pin github.com/larsartmann/templ-components/icons "$expected_templ_components_icons"
check_pin github.com/larsartmann/go-datastar "$expected_go_datastar"
check_pin github.com/larsartmann/go-datastar/static "$expected_go_datastar_static"

# --- SDK bundle content drift (2026-10-25) ------------------------------
# Version pins alone cannot see a content swap inside a module-cache
# anomaly; the embedded datastar.js bytes are pinned here too.

modcache=$("${GO[@]}" env GOMODCACHE </dev/null)

bundle="$modcache/github.com/larsartmann/go-datastar/static@$expected_go_datastar_static/datastar.js"

if [ ! -f "$bundle" ]; then
	# Cold module cache (fresh CI runner, clean checkout): fetch the pinned
	# module instead of failing — the guard must be order-independent where
	# it runs (before any build step populates the cache).
	"${GO[@]}" mod download github.com/larsartmann/go-datastar/static </dev/null
fi

if [ ! -f "$bundle" ]; then
	echo "::error::SDK bundle not found at $bundle even after 'go mod download github.com/larsartmann/go-datastar/static'"
	fail=1
else
	actual_sha=$(sha256sum "$bundle" | cut -d' ' -f1)
	if [ "$actual_sha" != "$expected_sdk_sha256" ]; then
		echo "::error::SDK bundle sha256 $actual_sha != pinned $expected_sdk_sha256 — the embedded Datastar SDK changed bytes; a dedicated change must re-run the browser suite and update this pin"
		fail=1
	else
		echo "OK  SDK bundle sha256 $actual_sha"
	fi

	actual_bytes=$(wc -c <"$bundle" | tr -d ' ')
	if [ "$actual_bytes" != "$expected_sdk_bytes" ]; then
		echo "::error::SDK bundle size $actual_bytes bytes, pinned $expected_sdk_bytes — bundle-size drift (see sha error above if present)"
		fail=1
	else
		echo "OK  SDK bundle size $actual_bytes bytes"
	fi
fi

# --- RecommendedCSP <-> SDK sync (2026-10-25) ---------------------------
# csp.go's policy must keep shipping 'unsafe-eval' while the pinned SDK
# compiles data-* expressions with the Function constructor. If a future
# SDK drops the requirement, removing the directive is a dedicated change
# that updates this guard together with the pin comment above.

if ! grep -q "'unsafe-eval'" csp.go; then
	echo "::error::csp.go no longer ships 'unsafe-eval' — the pinned Datastar SDK ($expected_go_datastar) requires it (Function-constructor expression compiler); CSP and SDK pin have drifted"
	fail=1
else
	echo "OK  csp.go 'unsafe-eval' present (required by pinned SDK $expected_go_datastar)"
fi

if ! grep -q "Datastar SDK" csp.go; then
	echo "::error::csp.go lost the comment explaining WHY 'unsafe-eval' is required — restore the rationale; the CSP↔SDK sync check depends on it"
	fail=1
else
	echo "OK  csp.go unsafe-eval rationale comment present"
fi

exit "$fail"
