#!/usr/bin/env bash
# Local session-closing gate — encodes the exact drift-guard formulas CI
# runs, so a red job is discovered at the desk instead of after a push:
#
#   0. Buildflow-run gate (scripts/go-tooling-gate.sh) — must precede
#      every Go-tooling check below; a repo-local buildflow run mutates
#      go.mod/*_templ.go mid-flight (see the script header)
#   1. FEATURES.md test-suite counts vs the actual *_test.go files
#   2. Version const vs latest git tag (scripts/check-version-guard.sh, the
#      CI version-guard job) + the AGENTS.md status stamp
#   3. UI dependency pins (scripts/check-ui-pins.sh)
#   4. CHANGELOG structural lint (scripts/check-changelog.sh)
#   5. Fuzz-target registry: fuzz.yml steps vs `func Fuzz*` definitions
#   6. templ generator pin: no bare `templ generate` / `pkgs.templ`
#   7. SECURITY.md freshness: supported-versions row vs latest tag
#   8. golangci-lint (nix run .#lint, same as CI's Lint job)
#   9. art-dupl accepted-clone baseline (reports/dupl/, go-etag gate pattern)
#   10. templ stamp guard: committed *_templ.go stamps == go.mod tool pin
#   12. watched-workflows drift guard (watchdog single-source completeness)
#   13. shellcheck + shfmt over every repo script (scripts/check-shell.sh)
#   14. cold-cache pins-guard behavior (scripts/test-cold-cache-pins.sh)
#   15. markdown lint (scripts/check-markdown.sh; via the devShell when
#       markdownlint is not on PATH)
#   16. release scripts self-test (scripts/test-release-scripts.sh): the cut,
#       its rollback and every verifier, on throwaway fixtures
#   17. embedded stylesheet is current (nix run .#css leaves no diff)
#   11. Remote state: origin fetch + unpushed commits + last master CI
#       conclusion (warning-only — the 11-day red window and the c0991da
#       red push both happened with all-local-green trees)
#
# The numbers are historical and stable (other docs cite them); the file
# runs them in the order above, with 11 last on purpose.
#
# NOT covered here: the timing-flake leg (go test -race -shuffle=on
# -count=5) runs NIGHTLY ONLY in flake-canary.yml — a green pre-push does
# not cover it; check the last canary conclusion when touching
# timing-sensitive code (the 2026-10-11 selfmonitor/rate-limit flakes
# surfaced only under that load).
#
# Tool gates retry once when the host is saturated: templ-fmt died at spawn
# with zero output while the 5-min load was 37 (2026-10-30 triage) — a
# transient kill class, not a real failure. PRE_PUSH_MAX_LOAD overrides the
# saturation threshold (default: nproc).
#
# Run: bash scripts/pre-push-checks.sh
# Exits non-zero on the first failure with the same wording CI prints.
set -euo pipefail

cd "$(dirname "$0")/.."

fail=0

load5=$(cut -d' ' -f2 /proc/loadavg)
echo "host load: 5-min ${load5} on $(nproc) cores (tool-retry threshold ${PRE_PUSH_MAX_LOAD:-$(nproc)}; override PRE_PUSH_MAX_LOAD)"

# run_tool COMMAND... — retry once when the first attempt fails while the
# host is saturated. A genuine failure fails both attempts; only the
# load-starvation class (kills/timeouts at or right after spawn) gets a
# second chance.
run_tool() {
	if "$@"; then
		return 0
	fi
	load_at_fail=$(cut -d' ' -f2 /proc/loadavg)
	if awk -v l="$load_at_fail" -v m="${PRE_PUSH_MAX_LOAD:-$(nproc)}" 'BEGIN { exit !(l+0 > m+0) }'; then
		echo "::warning::tool '$1' failed under host load ${load_at_fail} — retrying once (transient spawn-starvation class, see 2026-10-30 templ-fmt incident)"
		sleep 2
		"$@"
	else
		return 1
	fi
}

# 0. Buildflow-run gate: checks 8+ exec Go tooling; running them while a
#    repo-local buildflow run mutates go.mod/*_templ.go reads torn state
#    (violated attentionally twice, 2026-11-04/05 — now mechanical).
#    Abort immediately: later checks must not run in that window.
bash scripts/go-tooling-gate.sh || {
	echo "::error::pre-push aborted at check 0 — resolve the repo-local buildflow run before pushing"
	exit 1
}

# 1. FEATURES test-count drift guard (same formula as ci.yml).
actual_funcs=$(cat ./*_test.go | grep -cE '^func (Test|Benchmark|Fuzz)' || true)
set -- ./*_test.go
actual_files=$#
expected_funcs=$(grep -oE '[0-9]+ top-level test/benchmark/fuzz functions' FEATURES.md | grep -oE '^[0-9]+')
expected_files=$(grep -oE 'across [0-9]+ test files' FEATURES.md | grep -oE '[0-9]+')

echo "FEATURES claims ${expected_funcs} functions across ${expected_files} files; actual ${actual_funcs} across ${actual_files}"
if [ "$actual_funcs" != "$expected_funcs" ] || [ "$actual_files" != "$expected_files" ]; then
	echo "::error::FEATURES.md test-suite counts drifted from reality — recount and update the Test suite row"
	fail=1
fi

# 2. Version const vs latest tag (the CI version-guard job's formula, from
# one script). A mismatch is only correct in the one commit that tags; the
# guard exists so that state never lingers. The AGENTS.md status stamp is
# documentation, so it is checked here at the desk and not in CI (doc
# drift must not fail a build): the v0.14.0 and v0.15.0 hand-cuts both left
# a stale stamp on the very line they had just edited.
if ! bash scripts/check-version-guard.sh; then
	fail=1
fi

released=$(git tag --sort=-v:refname | head -1)
agents_stamp=$(grep -oE '\*\*Status\*\*: v[0-9]+\.[0-9]+\.[0-9]+' AGENTS.md | head -1 | sed 's/.*v//')
if [ "$agents_stamp" != "${released#v}" ]; then
	echo "::error::AGENTS.md's status stamp is '${agents_stamp:-missing}' but the latest tag is $released — update '**Status**: v…' on the AGENTS.md header line in the same change as the tag (release-cut.sh does)"
	fail=1
else
	echo "AGENTS.md status stamp v${agents_stamp} == latest tag"
fi

latest_tag=${released#v}

# 3. UI dependency pins.
if ! run_tool bash scripts/check-ui-pins.sh; then
	fail=1
fi

# 4. CHANGELOG structural lint (same script CI runs).
if ! bash scripts/check-changelog.sh; then
	fail=1
fi

# 5. Fuzz-target registry (AGENTS.md: "New fuzz target ⇒ fuzz.yml + this
# file updated in the SAME change"). Every `func FuzzX` needs exactly one
# `-fuzz` step in .github/workflows/fuzz.yml, and the step's package
# argument must point at the file that defines the target.
code_root=$(cat ./*_test.go | grep -hoE '^func Fuzz[A-Za-z0-9_]+' | sed -E 's/^func (Fuzz[A-Za-z0-9_]+).*/\1/' | sed '/^$/d' | sort)
code_hub=$(cat cmd/health-hub/*_test.go 2>/dev/null | grep -hoE '^func Fuzz[A-Za-z0-9_]+' | sed -E 's/^func (Fuzz[A-Za-z0-9_]+).*/\1/' | sed '/^$/d' | sort)
code_all=$({ printf '%s\n' "$code_root" "$code_hub"; } | sed '/^$/d' | sort)
wf_all=$(grep -E -- '-fuzz Fuzz' .github/workflows/fuzz.yml | sed -E 's/.*-fuzz[[:space:]]+(Fuzz[A-Za-z0-9_]+).*/\1/' | sed '/^$/d' | sort)

echo "fuzz registry: $(printf '%s\n' "$code_all" | wc -l) code targets, $(printf '%s\n' "$wf_all" | wc -l) workflow steps"
if ! diff <(printf '%s\n' "$code_all") <(printf '%s\n' "$wf_all") >/dev/null; then
	echo "::error::fuzz.yml steps drifted from the Fuzz targets defined in the test files — every target needs exactly one -fuzz step (diff: <code> vs <fuzz.yml>)"
	diff <(printf '%s\n' "$code_all") <(printf '%s\n' "$wf_all") || true
	fail=1
fi
while IFS= read -r line; do
	[ -z "$line" ] && continue
	target=$(printf '%s\n' "$line" | sed -E 's/.*-fuzz[[:space:]]+(Fuzz[A-Za-z0-9_]+).*/\1/')
	pkg=$(printf '%s\n' "$line" | awk '{print $NF}')
	case "$pkg" in
	./cmd/health-hub)
		if ! printf '%s\n' "$code_hub" | grep -qx "$target"; then
			echo "::error::fuzz step for ${target} runs in ./cmd/health-hub but the target is not defined in cmd/health-hub/fuzz_test.go"
			fail=1
		fi
		;;
	.)
		if ! printf '%s\n' "$code_root" | grep -qx "$target"; then
			echo "::error::fuzz step for ${target} runs in the root package but the target is not defined in a root *_test.go"
			fail=1
		fi
		;;
	*)
		echo "::error::fuzz step for ${target} has an unrecognized package argument '${pkg}' (expected '.' or './cmd/health-hub')"
		fail=1
		;;
	esac
done < <(grep -E -- '-fuzz Fuzz' .github/workflows/fuzz.yml)

# 6. templ generator pin: go.mod's `tool` directive is the only sanctioned
# generator path, so its version structurally cannot diverge from the
# module's requirement (AGENTS.md "The templ generator is pinned..."). A
# bare `templ generate` (whatever binary is on PATH) or `pkgs.templ`
# (nixpkgs' unpinned attr) reintroduces the split-brain.
templ_violations=$(
	grep -rnE '(^|[[:space:]]|[;&|`]|\$\(| && | \|\| )templ generate' flake.nix .github/workflows scripts 2>/dev/null |
		grep -v 'go tool templ generate' |
		grep -vE ':[0-9]+:[[:space:]]*(#|- )' || true
)
pkgs_templ=$(grep -rnE 'pkgs\.templ([^[:alnum:]_-]|$)' flake.nix .github/workflows scripts 2>/dev/null | grep -vE ':[0-9]+:[[:space:]]*#' || true)
if [ -n "$templ_violations" ]; then
	echo "::error::bare 'templ generate' invocation outside the go.mod tool pin — use 'go tool templ generate':"
	echo "$templ_violations"
	fail=1
fi
if [ -n "$pkgs_templ" ]; then
	echo "::error::unpinned nixpkgs templ attr found — the generator must come from go.mod's tool directive (go tool templ generate):"
	echo "$pkgs_templ"
	fail=1
fi

# 7. SECURITY.md freshness: the supported-versions row must cover the
#    latest tag's minor line, and the footer "Last updated" date must not
#    predate the release (rows rot every release — caught 0.10.x-stale
#    against v0.11.0 on 2026-10-25).
security_row=$(grep -oE '^\| [0-9]+\.[0-9]+\.x' SECURITY.md | head -1 | grep -oE '[0-9]+\.[0-9]+')
security_date=$(grep -oE 'Last updated: [0-9]{4}-[0-9]{2}-[0-9]{2}' SECURITY.md | grep -oE '[0-9]{4}-[0-9]{2}-[0-9]{2}')
latest_minor=$(echo "$latest_tag" | cut -d. -f1-2)
tag_date=$(git log -1 --format=%cs "v${latest_tag}" 2>/dev/null || echo "")

echo "SECURITY.md row ${security_row}.x (footer ${security_date}); latest tag v${latest_tag} (${tag_date})"
if [ "$security_row" != "$latest_minor" ]; then
	echo "::error::SECURITY.md supported-versions row (${security_row}.x) does not cover the latest release (v${latest_tag}) — update the row in the same change as the tag"
	fail=1
fi
if [ -n "$tag_date" ] && [ -n "$security_date" ] && [ "$security_date" \< "$tag_date" ]; then
	echo "::error::SECURITY.md footer predates the latest release (${security_date} < ${tag_date}) — refresh it in the same change as the tag"
	fail=1
fi

# 8. Lint (CI Lint-job parity): the desk gate went green three sessions
# in a row while lint findings sat in the tree; only the explicit lint
# run caught them. Same flake app the CI Lint job runs.
if ! run_tool nix run .#lint; then
	fail=1
fi

# 9. art-dupl accepted-clone baseline (go-etag gate pattern, 2026-10-25;
# migrated 2026-11-12 to the tool's native baseline/check CI mode after the
# `dev` build grew output filtering that broke the old shown-group parser —
# detection was unchanged, "0 shown" was suppression, not absence). The
# hash baseline at reports/dupl/baseline.art-dupl.json pins the accepted
# set; check reports only clones whose hash is NEW. Test scaffolding is
# excluded (--exclude-pattern "*_test.go", the successor of --ignore-tests)
# because per-test isolation is the documented non-fix — gating it would
# fight the policy. New production clones must be extracted or the
# baseline re-recorded deliberately, with rationale, in the same change.
# --min-tokens 3 (2026-12-04): the host binary (v0.9.1-0.20261017) reports
# 1-token "clones" (a lone `display.BadgeType` annotation, a bare function
# signature) as groups outside the baseline, which reddened the gate on an
# unchanged tree. Those are not duplication; the floor filters them while a
# synthetic 21-line twin pair still fails (mutation-checked).
if command -v art-dupl >/dev/null 2>&1; then
	dupl_out=$(mktemp)
	dupl_rc=0
	# run_tool may legitimately fail here (art-dupl exits 2 on new clones
	# — that IS the finding); capture the code instead of letting set -e
	# abort before the findings are even printed.
	run_tool env GOEXPERIMENT=jsonv2 art-dupl check --type-aware --exclude-pattern "*_test.go" --min-tokens 3 --baseline-path reports/dupl/baseline.art-dupl.json . >"$dupl_out" 2>&1 || dupl_rc=$?
	cat "$dupl_out"
	rm -f "$dupl_out"
	if [ "$dupl_rc" -ne 0 ]; then
		echo "::error::art-dupl found clone groups outside the accepted baseline (reports/dupl/baseline.art-dupl.json; rationale history in reports/dupl/2026-10-25_art-dupl-baseline.txt). Extract the new duplication or re-record the baseline deliberately, with rationale, in the same change"
		fail=1
	else
		echo "art-dupl clone baseline: green (no new production clones)"
	fi
else
	echo "art-dupl not on PATH — skipping clone-baseline gate (install it or run via the devShell)"
fi

# 10. templ stamp guard (scripts/check-templ-stamps.sh): committed stamps
# must match go.mod's generator pin — the 2026-10-25 skew incident class.
if ! bash scripts/check-templ-stamps.sh; then
	fail=1
fi

# 12. Watched-workflows drift guard (same script CI Hygiene runs): the
# watchdog's single source must name every master/scheduled workflow and
# only real ones — a silently unwatched workflow is the 11-day failure
# mode recurring at a smaller scale.
if ! bash scripts/check-watched-workflows.sh; then
	fail=1
fi

# 13. Shell hygiene: shellcheck + shfmt over every repo script
# (scripts/check-shell.sh). shfmt's style is enforced because BuildFlow's
# shell format lane rewrites `**/*.sh` with `shfmt -w` whenever buildflow
# touches this repo, so a script that is not shfmt-clean leaves the tree
# dirty after that run. The devShell ships both tools; a bare host shell
# runs the check through the devShell instead of skipping.
if command -v shellcheck >/dev/null 2>&1 && command -v shfmt >/dev/null 2>&1; then
	if ! bash scripts/check-shell.sh; then
		fail=1
	fi
elif command -v nix >/dev/null 2>&1; then
	if ! run_tool nix develop -c bash scripts/check-shell.sh; then
		fail=1
	fi
else
	echo "::warning::shellcheck/shfmt or nix missing — skipping gate 13 (CI Hygiene enforces it)"
fi

# 14. Cold-cache pins-guard behavior (M24): the guard must fail loudly
# with downloads impossible and self-heal when they are not. The script
# selects its Go toolchain through scripts/go-select.sh (ambient go when it
# loads the module, else the devShell), so there is no PATH to check; leg 2
# skips itself offline, CI's Hygiene job runs the enforcing copy online.
if ! bash scripts/test-cold-cache-pins.sh; then
	fail=1
fi

# 15. Markdown lint (M21): live docs against the root conventions, the two
# archived report dirs against their annotate-only relaxation. The devShell
# ships markdownlint-cli; a bare host shell does not, so the gate runs the
# check through the devShell there instead of skipping (the 2026-12-06
# battery skipped this gate locally and CI Hygiene was the only evidence).
if command -v markdownlint >/dev/null 2>&1; then
	if ! bash scripts/check-markdown.sh; then
		fail=1
	fi
elif command -v nix >/dev/null 2>&1; then
	if ! run_tool nix develop -c bash scripts/check-markdown.sh; then
		fail=1
	fi
else
	echo "::warning::neither markdownlint nor nix on PATH — skipping gate 15 (CI Hygiene enforces it)"
fi

# 16. Release scripts self-test: release-cut.sh, verify-release.sh and
# their guards run end to end on throwaway git fixtures (a tag is
# immutable once pushed, so the scripts that make one are exercised, not
# read). Pure bash + git, about half a minute.
if ! bash scripts/test-release-scripts.sh; then
	echo "::error::the release scripts self-test failed — do not cut a release from this tree"
	fail=1
fi

# 17. Embedded stylesheet is current: assets/css/dashboard.css must equal
# what its generator produces from the current templates and UI dependency
# set (the render-coverage test catches missing classes, not a stylesheet
# that drifted from a renamed class). A stale sheet is left in the working
# tree for the operator to commit; nix is required (CI Hygiene runs the
# enforcing copy).
if command -v nix >/dev/null 2>&1; then
	if ! run_tool nix run .#css; then
		fail=1
	elif ! git diff --quiet --exit-code -- assets/css; then
		git diff --stat -- assets/css
		echo "::error::assets/css/dashboard.css is stale — 'nix run .#css' rewrote it; commit the rewritten stylesheet in the same change as the class change"
		fail=1
	else
		echo "embedded stylesheet: current"
	fi
else
	echo "::warning::nix not on PATH — skipping gate 17 (CI Hygiene enforces it)"
fi

# 11. Remote state (warning-only): red-main and unpushed-work detection.
# The 11-day red window (2026-10-14→25) and the c0991da red push both
# happened with all-local-green trees; remote state must be part of the
# gate, not the operator's memory. Never fails the gate (offline/gh
# absence must not block a legitimate push) — it warns loudly instead.
if git fetch origin master --quiet 2>/dev/null; then
	ahead=$(git rev-list --count origin/master..HEAD 2>/dev/null || echo "?")
	if [ "$ahead" != "0" ]; then
		echo "::warning::${ahead} local commit(s) not pushed to origin/master — verify-release and consumers only see pushed state"
	fi
	if command -v gh >/dev/null 2>&1; then
		ci_json=$(gh run list --workflow ci.yml --branch master --limit 1 --json conclusion,headSha --jq '.[0] | "\(.conclusion) \(.headSha)"' 2>/dev/null || echo "")
		ci_conclusion=${ci_json%% *}
		ci_sha=${ci_json#* }
		origin_tip=$(git rev-parse origin/master 2>/dev/null || echo "")
		if [ -n "$ci_conclusion" ] && [ "$ci_conclusion" != "success" ]; then
			echo "::warning::last CI run on master is ${ci_conclusion} (${ci_sha}) — confirm the failure is understood before pushing on top of red"
		fi
		if [ -n "$ci_sha" ] && [ -n "$origin_tip" ] && [ "$ci_sha" != "$origin_tip" ]; then
			echo "::warning::origin/master (${origin_tip}) has commits newer than the last CI run (${ci_sha}) — remote tip is not CI-tested"
		fi
		# The canary (race/shuffle/count=5) is the timing-flake leg; a red
		# there is invisible to the per-push CI suite, so the desk gate
		# surfaces it (report §e6, 2026-11-04).
		canary_json=$(gh run list --workflow flake-canary.yml --branch master --limit 1 --json conclusion,headSha --jq '.[0] | "\(.conclusion) \(.headSha)"' 2>/dev/null || echo "")
		canary_conclusion=${canary_json%% *}
		if [ -n "$canary_conclusion" ] && [ "$canary_conclusion" != "success" ]; then
			echo "::warning::last Nightly Flake Canary run on master is ${canary_conclusion} — the timing-flake leg failed; check flake-canary.yml runs before trusting a green unit suite"
		fi
	else
		echo "::warning::gh not on PATH — CI-conclusion check skipped"
	fi
else
	echo "::warning::git fetch failed (offline?) — remote-state check skipped"
fi

if [ "$fail" -ne 0 ]; then
	echo "pre-push checks: FAILED"
	exit 1
fi

echo "pre-push checks: all green"
