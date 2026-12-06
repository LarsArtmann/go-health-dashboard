#!/usr/bin/env bash
# Self-test for the release scripts, on throwaway git fixtures.
#
# Run: bash scripts/test-release-scripts.sh        (CI Build job + pre-push battery)
#
# Under test: release-lib.sh (changelog parsing, version ordering, GitHub
# Release classification, release-body comparison), release-assess.sh
# (verdict and level), release-cut.sh (the whole cut, its rollback and every
# precondition), verify-release.sh (modes, proxy retry, CI wait and
# classification), check-version-guard.sh and check-release-pages.sh.
#
# How: a local bare repository plays origin, a four-file tree plays the
# release surface (dashboard.go, CHANGELOG.md, SECURITY.md, AGENTS.md), stub
# gh and go executables answer from files in a state directory, and
# RELEASE_CUT_GATE_CMD stands in for the multi-minute real gates. Every
# script is pointed at the fixture through GHD_REPO. No network, no Nix,
# about twenty seconds. A release tag is immutable once pushed, so the
# scripts that make one are exercised end to end here, not by reading.
#
# Exit codes: 0 every assertion holds, 1 at least one failed.
set -euo pipefail

repo_root=$(cd "$(dirname "$0")/.." && pwd)
scratch=$(mktemp -d)
echo "scratch: $scratch" >&2
if command -v trash-put >/dev/null 2>&1; then
	trap 'trash-put "$scratch" >/dev/null 2>&1 || true' EXIT
fi

# Hermetic git: no user signing, hooks or ignores leak into the fixtures.
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GITHUB_REPOSITORY=example/project

BARE="" FIX="" RC=0 OUT=""
STATE="$scratch/state"
STUBS="$scratch/stubs"
ENV_EXTRA=()
mkdir -p "$STATE" "$STUBS"

pass=0
failed=0

t_case() {
	echo
	echo "== $1"
}

ok() {
	pass=$((pass + 1))
	echo "   ok    $1"
}

no() {
	failed=$((failed + 1))
	echo "   FAIL  $1"
}

assert_eq() {
	if [ "$1" = "$2" ]; then
		ok "$3"
	else
		no "$3 — expected '$1', got '$2'"
	fi
}

assert_rc() {
	if [ "$1" = "$2" ]; then
		ok "$3 (exit $2)"
	else
		no "$3 — expected exit $1, got $2; output:"
		printf '%s\n' "$OUT" | sed 's/^/          /'
	fi
}

assert_match() {
	if printf '%s\n' "$2" | grep -qE -- "$1"; then
		ok "$3"
	else
		no "$3 — nothing matches /$1/ in:"
		printf '%s\n' "$2" | sed 's/^/          /'
	fi
}

assert_no_match() {
	if printf '%s\n' "$2" | grep -qE -- "$1"; then
		no "$3 — unexpected match /$1/"
	else
		ok "$3"
	fi
}

# run SCRIPT [args...] — run a repo script against the current fixture with
# the stubs on PATH; leaves the output in OUT and the exit code in RC.
run() {
	local script="$1"
	shift
	OUT=$(
		env ${ENV_EXTRA[@]+"${ENV_EXTRA[@]}"} GHD_REPO="$FIX" GHD_STUB_STATE="$STATE" GHD_STUB_REPO="$FIX" \
			PATH="$STUBS:$PATH" bash "$repo_root/scripts/$script" "$@" 2>&1
	) && RC=0 || RC=$?
}

# --- stubs ------------------------------------------------------------------

cat >"$STUBS/gh" <<'STUB'
#!/usr/bin/env bash
# Stub gh for the release-script self-test. Answers from $GHD_STUB_STATE:
#   <tag>          Release state: published | draft | flaky (fails once) |
#                  down (always 502) | anything else, or no file: 404
#   <tag>.body     the stored Release body for `release view --json body`
#   runs.json      the CI runs `run list` returns (a JSON array)
set -euo pipefail
state=${GHD_STUB_STATE:?}
echo "$*" >>"$state/gh-calls.log"

case "${1:-} ${2:-}" in
"auth status") exit 0 ;;
"repo view") echo "example/project" ;;
"run list")
	if [[ " $* " == *" --commit "* ]]; then
		if [ -f "$state/runs.json" ]; then cat "$state/runs.json"; else echo "[]"; fi
	else
		echo ""
	fi
	exit 0
	;;
"release list") echo "[]"; exit 0 ;;
"release view")
	tag=$3
	if [[ " $* " == *" isPrerelease "* ]]; then echo false; exit 0; fi
	if [[ " $* " == *" body "* ]]; then
		if [ -f "$state/$tag.body" ]; then cat "$state/$tag.body"; exit 0; fi
		exit 1
	fi
	;;
esac

if [ "${1:-}" = api ] && [[ "${2:-}" == repos/*/releases/tags/* ]]; then
	tag=${2##*/}
	s=missing
	if [ -f "$state/$tag" ]; then s=$(cat "$state/$tag"); fi
	case "$s" in
	published) echo false ;;
	draft) echo true ;;
	flaky)
		if [ -f "$state/$tag.tried" ]; then echo false; else touch "$state/$tag.tried"; echo "gh: Server Error (HTTP 502)" >&2; exit 1; fi
		;;
	down) echo "gh: Server Error (HTTP 502)" >&2; exit 1 ;;
	*) echo '{"message":"Not Found","status":"404"}gh: Not Found (HTTP 404)' >&2; exit 1 ;;
	esac
	exit 0
fi

echo "stub gh: unexpected call: $*" >&2
exit 99
STUB

cat >"$STUBS/go" <<'STUB'
#!/usr/bin/env bash
# Stub go: answers the few commands verify-release.sh runs, from
# $GHD_STUB_STATE. proxy-fail-first=N makes the first N `mod download`
# attempts fail (a proxy that has not indexed the tag yet); consumer-version
# is what `run .` prints.
set -euo pipefail
state=${GHD_STUB_STATE:?}
repo=${GHD_STUB_REPO:?}
echo "$*" >>"$state/go-calls.log"

case "${1:-} ${2:-}" in
"list -m") echo "github.com/larsartmann/go-health-dashboard" ;;
"mod init" | "mod tidy") ;;
"mod download")
	spec=${*: -1}
	tag=${spec##*@}
	commit=$(git -C "$repo" rev-parse "$tag^{commit}")
	tries=$(cat "$state/proxy-tries" 2>/dev/null || echo 0)
	tries=$((tries + 1))
	echo "$tries" >"$state/proxy-tries"
	fail_first=$(cat "$state/proxy-fail-first" 2>/dev/null || echo 0)
	if [ "$tries" -le "$fail_first" ]; then
		echo "go: stub proxy has not indexed $tag yet" >&2
		exit 1
	fi
	info="$state/proxy-info.json"
	printf '{"Version":"%s","Time":"2026-01-01T00:00:00Z","Origin":{"VCS":"git","URL":"https://github.com/example/project","Ref":"refs/tags/%s","Hash":"%s"}}\n' \
		"${tag#v}" "$tag" "$commit" >"$info"
	# The same pretty-printed shape `go mod download -json` prints.
	printf '{\n\t"Path": "github.com/larsartmann/go-health-dashboard",\n\t"Version": "%s",\n\t"Info": "%s",\n\t"GoMod": "x.mod",\n\t"Zip": "x.zip",\n\t"Dir": "x",\n\t"Sum": "h1:stub=",\n\t"GoModSum": "h1:stub="\n}\n' \
		"${tag#v}" "$info"
	;;
"run .") cat "$state/consumer-version" ;;
*) echo "stub go: unexpected call: $*" >&2; exit 99 ;;
esac
STUB

mkdir -p "$STUBS/go-missing"
cat >"$STUBS/go-missing/go" <<'STUB'
#!/usr/bin/env bash
echo "go: stub toolchain that cannot load the module" >&2
exit 1
STUB
chmod +x "$STUBS/gh" "$STUBS/go" "$STUBS/go-missing/go"

# --- fixture ----------------------------------------------------------------

n=0

commit_at() {
	GIT_AUTHOR_DATE="$1" GIT_COMMITTER_DATE="$1" git -C "$FIX" commit -q -m "$2"
}

tag_at() {
	GIT_COMMITTER_DATE="$1" git -C "$FIX" tag -a "$2" -m "$2"
}

# write_surface CONST_VERSION [UNRELEASED_BODY] writes the four release
# files with CHANGELOG sections for every version down to CONST_VERSION.
write_surface() {
	local ver="$1" body="${2:-}" v prev
	{
		echo "# Changelog"
		echo
		echo "## [Unreleased]"
		echo
		if [ -n "$body" ]; then
			printf '%s\n' "$body"
		else
			printf '%s\n' "### Added" "" "- Nothing yet." "" "### Changed" "" "- Nothing yet." "" "### Fixed" "" "- Nothing yet." ""
		fi
		v="0.4.0"
		while version_gt "$v" "$ver" || [ "$v" = "$ver" ]; do
			case "$v" in
			0.4.0) prev="0.3.0" ;;
			0.3.0) prev="0.2.0" ;;
			0.2.0) prev="0.1.0" ;;
			0.1.0) prev="0000000" ;;
			esac
			echo "## [$v] - 2026-04-01"
			echo
			echo "### Added"
			echo
			echo "- Release $v."
			echo
			v=$prev
			[ "$v" = "0000000" ] && break
		done
		echo "[Unreleased]: https://github.com/example/project/compare/v$ver...HEAD"
		v="$ver"
		while :; do
			case "$v" in
			0.4.0) prev="0.3.0" ;;
			0.3.0) prev="0.2.0" ;;
			0.2.0) prev="0.1.0" ;;
			0.1.0) prev="0000000" ;;
			esac
			echo "[$v]: https://github.com/example/project/compare/$prev...v$v"
			[ "$v" = "0.1.0" ] && break
			v=$prev
		done
	} >"$FIX/CHANGELOG.md"

	printf 'package dashboard\n\n// Version is the module version.\nconst Version = "%s"\n' "$ver" >"$FIX/dashboard.go"

	{
		echo "# Security Policy"
		echo
		echo "| Version | Supported        |"
		echo "| ------- | ---------------- |"
		echo "| 0.4.x   | Yes              |"
		echo "| 0.3.x   | Yes              |"
		echo "| 0.2.x   | Yes              |"
		echo "| 0.1.x   | Yes              |"
		echo "| < 0.1   | No — please bump |"
		echo
		echo "_Maintained with [securitymd](https://github.com/LarsArtmann/securitymd). Last updated: 2026-04-01._"
	} >"$FIX/SECURITY.md"

	# shellcheck disable=SC2016
	printf '# AGENTS\n\n**Module**: `example/project` · **Go**: 1.27 (go.mod floor) · **Status**: v%s\n' "$ver" >"$FIX/AGENTS.md"
}

# mk_fixture [UNRELEASED_BODY] — a clone with four released versions
# (0.1.0 ten days ago, 0.2.0 two hours ago, 0.3.0 three days ago, 0.4.0
# now), pushed to its bare origin; latest tag v0.4.0, const 0.4.0.
mk_fixture() {
	local body="${1:-}" i ver date
	n=$((n + 1))
	BARE="$scratch/origin-$n.git"
	FIX="$scratch/clone-$n"
	git init -q --bare -b master "$BARE"
	git init -q -b master "$FIX"
	git -C "$FIX" config user.name tester
	git -C "$FIX" config user.email tester@example.com
	git -C "$FIX" remote add origin "$BARE"

	local versions=(0.1.0 0.2.0 0.3.0 0.4.0)
	local ages=("-10 days" "-2 hours" "-3 days" "0 seconds")
	for i in 0 1 2 3; do
		ver=${versions[$i]}
		date=$(date -d "${ages[$i]}" +%FT%T%:z)
		if [ "$ver" = "0.4.0" ]; then
			write_surface "$ver" "$body"
		else
			write_surface "$ver" ""
		fi
		git -C "$FIX" add -A
		commit_at "$date" "release v$ver"
		tag_at "$date" "v$ver"
	done
	git -C "$FIX" push -q -u origin master
	git -C "$FIX" push -q origin --tags
}

commit_and_push() {
	git -C "$FIX" add -A
	git -C "$FIX" commit -q -m "$1"
	git -C "$FIX" push -q origin master
}

# fix_in_unreleased turns the placeholder under [Unreleased]'s "### Fixed"
# (the third one in the file) into a real fix entry.
fix_in_unreleased() {
	awk '{
		if ($0 == "- Nothing yet." && !done) { n++; if (n == 3) { print "- Patch fix."; done = 1; next } }
		print
	}' "$FIX/CHANGELOG.md" >"$FIX/CHANGELOG.md.next"
	mv "$FIX/CHANGELOG.md.next" "$FIX/CHANGELOG.md"
}

# fixture_state — one line describing what a rollback must restore.
fixture_state() {
	echo "$(git -C "$FIX" rev-parse --abbrev-ref HEAD) $(git -C "$FIX" rev-parse HEAD) origin=$(git -C "$FIX" rev-parse origin/master) dirty=$(git -C "$FIX" status --porcelain | wc -l | tr -d ' ')"
}

ADDED_AND_FIXED='### Added

- Feature one.
  With a continuation line.

### Changed

- Nothing yet.

### Fixed

- A fix.'

FIXED_ONLY='### Added

- Nothing yet.

### Changed

- Nothing yet.

### Fixed

- Patch fix.'

# ===========================================================================
echo "== release-lib.sh"
# ===========================================================================

# shellcheck source=scripts/release-lib.sh
source "$repo_root/scripts/release-lib.sh"

t_case "changelog_section + changelog_counts skip placeholders and count per subsection"
read -r a c f r d s < <(printf '%s\n' "$ADDED_AND_FIXED" | changelog_counts)
assert_eq "1 0 1 0 0 0" "$a $c $f $r $d $s" "counts: Added=1 (the '- Nothing yet.' lines are not entries), Fixed=1"
assert_eq "0 0 0 0 0 0" "$(changelog_section "$repo_root/CHANGELOG.md" "[Unreleased]" | changelog_counts)" "the real CHANGELOG's [Unreleased] holds only placeholders"
read -r a c f r d s < <(changelog_section "$repo_root/CHANGELOG.md" "[0.15.0]" | changelog_counts)
assert_eq "1 1 0 0 0 0" "$a $c $f $r $d $s" "the real CHANGELOG's [0.15.0] section: one Added, one Changed"
printf '%s\n' "## [Unreleased]" "" "$ADDED_AND_FIXED" "" "## [0.4.0] - 2026-04-01" "" "### Added" "" "- older" >"$STATE/sections.md"
assert_eq "$ADDED_AND_FIXED" "$(changelog_section "$STATE/sections.md" "[Unreleased]" | normalize_notes)" "a section ends at the next '## [' heading"

t_case "version ordering and bump levels"
assert_eq "gt" "$(version_gt 0.15.0 0.9.0 && echo gt)" "0.15.0 > 0.9.0"
if version_gt 0.9.0 0.15.0; then no "0.9.0 must not be greater than 0.15.0"; else ok "0.9.0 < 0.15.0"; fi
if version_gt 1.0.0 1.0.0; then no "equal versions must not compare greater"; else ok "1.0.0 == 1.0.0"; fi
assert_eq "patch minor major" "$(bump_level 0.15.0 0.15.1) $(bump_level 0.15.3 0.16.0) $(bump_level 0.15.3 1.0.0)" "bump_level"
assert_eq "0.15.4 0.16.0 1.0.0" "$(next_version 0.15.3 patch) $(next_version 0.15.3 minor) $(next_version 0.15.3 major)" "next_version resets the counter above the bumped part"

t_case "normalize_notes strips padding on both sides of a comparison"
assert_eq "a" "$(printf '\n\na  \n\n' | normalize_notes)" "leading and trailing blank lines and trailing spaces go"
assert_eq "$(printf 'a\n\nb')" "$(printf 'a\r\n\r\nb\r\n\r\n' | normalize_notes)" "CRLF becomes LF, an interior blank line stays"

t_case "github_release_state tells published, draft, missing and an API failure apart"
run_in_state() {
	# shellcheck disable=SC2016  # the snippet is expanded by the inner bash, not here
	env ${ENV_EXTRA[@]+"${ENV_EXTRA[@]}"} GHD_REPO="$FIX" GHD_STUB_STATE="$STATE" PATH="$STUBS:$PATH" \
		bash -c 'source "$1/scripts/release-lib.sh"; github_release_state "$2" example/project' _ "$repo_root" "$1"
}
assert_eq "missing" "$(run_in_state v-none)" "no state file: 404 is missing"
echo published >"$STATE/v-pub" && assert_eq "published" "$(run_in_state v-pub)" "published"
echo draft >"$STATE/v-draft" && assert_eq "draft" "$(run_in_state v-draft)" "draft"
echo flaky >"$STATE/v-flaky"
assert_eq "published" "$(run_in_state v-flaky)" "a 502 on the first call is retried, not read as missing"
echo down >"$STATE/v-down"
assert_match "^unavailable: .*HTTP 502" "$(run_in_state v-down)" "a 502 that persists is reported as an API failure"
if grep -q "v-none" "$STATE/gh-calls.log" && [ "$(grep -c 'releases/tags/v-none' "$STATE/gh-calls.log")" = "1" ]; then
	ok "a 404 is settled on the first answer (no retry)"
else
	no "a 404 must be settled on the first answer"
fi
[ "$(grep -c 'releases/tags/v-down' "$STATE/gh-calls.log")" = "3" ]
assert_eq "3" "$(grep -c 'releases/tags/v-down' "$STATE/gh-calls.log")" "an API failure is tried three times"

t_case "release_body_matches compares words, not padding, and names a real difference"
mk_fixture
echo draft >"$STATE/v0.4.0.body"
printf '\n\n### Added\n\n- Release 0.4.0.  \n\n\n' >"$STATE/v0.4.0.body"
# body_run — release_body_matches against the fixture, output in OUT, exit in RC.
body_run() {
	# shellcheck disable=SC2016  # the snippet is expanded by the inner bash, not here
	OUT=$(
		env GHD_REPO="$FIX" GHD_STUB_STATE="$STATE" PATH="$STUBS:$PATH" \
			bash -c 'source "$1/scripts/release-lib.sh"; release_body_matches v0.4.0 "$2/CHANGELOG.md"' _ "$repo_root" "$FIX" 2>&1
	) && RC=0 || RC=$?
}

body_run
assert_rc 0 "$RC" "a stored body with other padding still matches"
printf '### Added\n\n- Something else.\n' >"$STATE/v0.4.0.body"
body_run
assert_rc 1 "$RC" "a different body fails"
assert_match "differs from its CHANGELOG section" "$OUT" "the mismatch is named"
assert_match "release-notes.sh v0.4.0" "$OUT" "the repair command is printed"

# ===========================================================================
echo
echo "== go-select.sh"
# ===========================================================================

t_case "go-select.sh picks a toolchain that can load the module, else the devShell"
assert_eq "env GOWORK=off GOEXPERIMENT=jsonv2 go" "$(
	GHD_STUB_STATE="$STATE" GHD_STUB_REPO="$FIX" PATH="$STUBS:$PATH" bash -c 'source "$1/scripts/go-select.sh"; echo "${GO[*]}"' _ "$repo_root"
)" "a working ambient go is used with workspace off and jsonv2 on"
assert_eq "nix develop -c go" "$(
	PATH="$STUBS/go-missing:$PATH" bash -c 'source "$1/scripts/go-select.sh"; echo "${GO[*]}"' _ "$repo_root"
)" "a go that cannot load the module falls back to the devShell"

# ===========================================================================
echo
echo "== release-assess.sh"
# ===========================================================================

t_case "release-assess: zero delta is NO CUT"
mk_fixture
run release-assess.sh
assert_rc 1 "$RC" "no commits since the tag"
assert_match "VERDICT: NO CUT — zero delta" "$OUT" "verdict"

t_case "release-assess: chore-only delta with placeholders is NO CUT"
mk_fixture
echo "chore: tidy" >"$FIX/notes.txt"
commit_and_push "chore: tidy something"
run release-assess.sh
assert_rc 1 "$RC" "nothing consumer-facing"
assert_match "VERDICT: NO CUT — chore/docs-only" "$OUT" "verdict"

t_case "release-assess: chore commits but Added entries → minor (the changelog is the second signal)"
mk_fixture "$ADDED_AND_FIXED"
echo "chore: auto-commit 1 changed file(s) (heuristic)" >"$FIX/notes.txt"
commit_and_push "chore: auto-commit 1 changed file(s) (heuristic)"
run release-assess.sh
assert_rc 0 "$RC" "cut warranted"
assert_match "VERDICT: CUT WARRANTED — minor; suggested v0.5.0" "$OUT" "minor, not patch, although no commit says feat"
assert_match "carries 2 real entries" "$OUT" "placeholders are not entries"

t_case "release-assess: a fix commit with Fixed entries only → patch"
mk_fixture "$FIXED_ONLY"
echo fix >>"$FIX/notes.txt"
commit_and_push "fix: something"
run release-assess.sh
assert_rc 0 "$RC" "cut warranted"
assert_match "VERDICT: CUT WARRANTED — patch; suggested v0.4.1" "$OUT" "patch"

t_case "release-assess: a feat commit alone is a minor signal"
mk_fixture
echo feat >>"$FIX/notes.txt"
commit_and_push "feat: something"
run release-assess.sh
assert_rc 0 "$RC" "cut warranted"
assert_match "VERDICT: CUT WARRANTED — minor; suggested v0.5.0" "$OUT" "minor from the commit prefix"

# ===========================================================================
echo
echo "== release-cut.sh"
# ===========================================================================

t_case "release-cut: a minor cut edits four files, tags, pushes the tag first, and leaves master clean"
mk_fixture "$ADDED_AND_FIXED"
ENV_EXTRA=(RELEASE_CUT_GATE_CMD=true)
run release-cut.sh v0.5.0 "theme sentence"
ENV_EXTRA=()
cut_out=$OUT
assert_rc 0 "$RC" "the cut succeeds"
assert_eq "master" "$(git -C "$FIX" rev-parse --abbrev-ref HEAD)" "back on master"
assert_eq "" "$(git -C "$FIX" status --porcelain)" "working tree clean"
assert_eq "" "$(git -C "$FIX" branch --list 'cut/*')" "the throwaway branch is gone"
assert_eq "tag" "$(git -C "$FIX" cat-file -t v0.5.0)" "the tag is annotated"
assert_eq "$(git -C "$FIX" rev-parse HEAD)" "$(git -C "$FIX" rev-parse 'v0.5.0^{commit}')" "the tag sits on the release commit"
assert_eq "$(git -C "$FIX" rev-parse HEAD)" "$(git -C "$BARE" rev-parse 'v0.5.0^{commit}')" "origin has the tag on the same commit"
assert_eq "$(git -C "$FIX" rev-parse HEAD)" "$(git -C "$BARE" rev-parse master)" "origin master is the release commit"
assert_eq "v0.5.0 — theme sentence" "$(git -C "$FIX" tag -l --format='%(contents:subject)' v0.5.0)" "the tag message carries the theme"
assert_eq "chore(release): cut v0.5.0 — theme sentence" "$(git -C "$FIX" log -1 --format=%s)" "the commit subject carries the theme"
assert_eq "AGENTS.md
CHANGELOG.md
SECURITY.md
dashboard.go" "$(git -C "$FIX" show --name-only --format= HEAD | LC_ALL=C sort)" "the commit carries exactly the four release files"
assert_match "^- Feature one\.$" "$(git -C "$FIX" log -1 --format=%b)" "the commit body names the released entries"
assert_eq "const Version = \"0.5.0\"" "$(grep -E 'const Version' "$FIX/dashboard.go")" "Version const bumped"
assert_eq "0 0 0 0 0 0" "$(changelog_section "$FIX/CHANGELOG.md" "[Unreleased]" | changelog_counts)" "[Unreleased] is fresh (placeholders only)"
assert_eq "1 0 1 0 0 0" "$(changelog_section "$FIX/CHANGELOG.md" "[0.5.0]" | changelog_counts)" "the released section keeps its entries"
assert_match "^## \[0.5.0\] - $(date +%F)$" "$(head -40 "$FIX/CHANGELOG.md")" "the section is re-headed with today's date"
assert_match "^_theme sentence_$" "$(head -40 "$FIX/CHANGELOG.md")" "the theme is the section's first line"
assert_match "^\[Unreleased\]: https://github.com/example/project/compare/v0.5.0...HEAD$" "$(cat "$FIX/CHANGELOG.md")" "the [Unreleased] compare link follows the new tag"
assert_match "^\[0.5.0\]: https://github.com/example/project/compare/v0.4.0...v0.5.0$" "$(cat "$FIX/CHANGELOG.md")" "the new footer link is added"
OUT=$(bash "$repo_root/scripts/check-changelog.sh" "$FIX/CHANGELOG.md" 2>&1) && RC=0 || RC=$?
assert_rc 0 "$RC" "the re-headed CHANGELOG passes the structural lint"
assert_eq "| 0.5.x   | Yes              |" "$(sed -n '5p' "$FIX/SECURITY.md")" "SECURITY.md opens its window at the new line"
assert_eq "| 0.2.x   | Yes              |" "$(sed -n '8p' "$FIX/SECURITY.md")" "the window keeps four lines"
assert_eq "| < 0.2   | No — please bump |" "$(sed -n '9p' "$FIX/SECURITY.md")" "the '<' row follows the lowest supported line"
if grep -q '0\.1\.x' "$FIX/SECURITY.md"; then no "the oldest supported line is dropped"; else ok "the oldest supported line is dropped"; fi
assert_match "Last updated: $(date +%F)" "$(tail -1 "$FIX/SECURITY.md")" "the SECURITY.md date is today"
assert_match "\*\*Status\*\*: v0.5.0" "$(cat "$FIX/AGENTS.md")" "the AGENTS.md status stamp follows"
assert_match "NEXT STEPS" "$cut_out" "the human tail is printed"
assert_match "verify-release.sh v0.5.0 pre --wait" "$cut_out" "the tail names the pre-publish verification"

t_case "release-cut: a patch cut leaves the supported-versions table alone"
fix_in_unreleased
commit_and_push "docs: a fix lands"
ENV_EXTRA=(RELEASE_CUT_GATE_CMD=true)
run release-cut.sh 0.5.1
ENV_EXTRA=()
assert_rc 0 "$RC" "the patch cut succeeds (the v prefix is optional)"
assert_eq "| 0.5.x   | Yes              |" "$(sed -n '5p' "$FIX/SECURITY.md")" "the newest supported line is unchanged"
if grep -q '0\.2\.x   | Yes' "$FIX/SECURITY.md"; then ok "no row was dropped"; else no "no row was dropped"; fi
assert_match "^\[0.5.1\]: https://github.com/example/project/compare/v0.5.0...v0.5.1$" "$(cat "$FIX/CHANGELOG.md")" "footer link from the previous tag"
if changelog_section "$FIX/CHANGELOG.md" "[0.5.1]" | grep -qE '^_[^_]+_$'; then no "no theme line without a theme"; else ok "no theme line without a theme"; fi

t_case "release-cut: a red gate rolls everything back, and a re-run starts clean"
mk_fixture "$ADDED_AND_FIXED"
before=$(fixture_state)
ENV_EXTRA=(RELEASE_CUT_GATE_CMD=false)
run release-cut.sh v0.5.0
ENV_EXTRA=()
assert_rc 1 "$RC" "the cut fails"
assert_match "gate failed" "$OUT" "the failing gate is named"
assert_match "rolling back" "$OUT" "the rollback is announced"
assert_eq "$before" "$(fixture_state)" "branch, HEAD, origin and tree are exactly as before"
if git -C "$FIX" rev-parse -q --verify refs/tags/v0.5.0 >/dev/null; then no "no local tag"; else ok "no local tag"; fi
if git -C "$BARE" rev-parse -q --verify refs/tags/v0.5.0 >/dev/null; then no "nothing on origin"; else ok "nothing on origin"; fi
ENV_EXTRA=(RELEASE_CUT_GATE_CMD=true)
run release-cut.sh v0.5.0
ENV_EXTRA=()
assert_rc 0 "$RC" "the re-run succeeds from the rolled-back state"

t_case "release-cut: a gate that dirties the tree fails the cut"
mk_fixture "$ADDED_AND_FIXED"
ENV_EXTRA=(RELEASE_CUT_GATE_CMD='echo stray > stray.txt')
run release-cut.sh v0.5.0
ENV_EXTRA=()
assert_rc 1 "$RC" "the cut fails"
assert_match "left the working tree dirty" "$OUT" "the dirty tree is reported"
if git -C "$BARE" rev-parse -q --verify refs/tags/v0.5.0 >/dev/null; then no "nothing was pushed"; else ok "nothing was pushed"; fi

t_case "release-cut: a gate that commits onto the branch fails the cut"
mk_fixture "$ADDED_AND_FIXED"
ENV_EXTRA=(RELEASE_CUT_GATE_CMD='echo x > gate.txt && git add gate.txt && git commit -q -m "gate commit"')
run release-cut.sh v0.5.0
ENV_EXTRA=()
assert_rc 1 "$RC" "the cut fails"
assert_match "HEAD moved while the gates ran" "$OUT" "the moved HEAD is reported"

t_case "release-cut: preconditions refuse before anything is touched"
mk_fixture "$ADDED_AND_FIXED"
before=$(fixture_state)
run release-cut.sh v0.4.0
assert_rc 1 "$RC" "a version already tagged on origin"
assert_match "already tagged on origin — nothing to cut" "$OUT" "reason"
assert_no_match "rolling back" "$OUT" "nothing was edited, so nothing is rolled back"
run release-cut.sh v0.3.5
assert_rc 1 "$RC" "a version not above the latest tag"
assert_match "v0.3.5 is not greater than the latest tag v0.4.0" "$OUT" "reason"
run release-cut.sh v0.4.1
assert_rc 1 "$RC" "Added entries under a patch bump"
assert_match "cut v0.5.0 instead" "$OUT" "the right version is proposed"
assert_eq "$before" "$(fixture_state)" "every refusal left the fixture untouched"

t_case "release-cut: RELEASE_CUT_ALLOW_LEVEL_MISMATCH=1 cuts a patch out of Added entries"
ENV_EXTRA=(RELEASE_CUT_GATE_CMD=true RELEASE_CUT_ALLOW_LEVEL_MISMATCH=1)
run release-cut.sh v0.4.1
ENV_EXTRA=()
assert_rc 0 "$RC" "the override is honored"
assert_match "RELEASE_CUT_ALLOW_LEVEL_MISMATCH=1: cutting a patch out of Added" "$OUT" "the override is announced"

t_case "release-cut: placeholder-only [Unreleased], a dirty tree, a stale stamp and an unsynced master are refused"
mk_fixture
before=$(fixture_state)
run release-cut.sh v0.5.0
assert_rc 1 "$RC" "placeholders only"
assert_match "holds only placeholders" "$OUT" "reason"
assert_eq "$before" "$(fixture_state)" "untouched"
echo stray >"$FIX/stray.txt"
run release-cut.sh v0.5.0
assert_rc 1 "$RC" "dirty tree"
assert_match "working tree dirty" "$OUT" "reason"
mk_fixture "$ADDED_AND_FIXED"
sed -i 's/\*\*Status\*\*: v0.4.0/**Status**: v0.3.0/' "$FIX/AGENTS.md"
commit_and_push "docs: stale stamp"
run release-cut.sh v0.5.0
assert_rc 1 "$RC" "stale AGENTS.md stamp"
assert_match "status stamp is '0.3.0' but the latest tag is v0.4.0" "$OUT" "reason"
sed -i 's/\*\*Status\*\*: v0.3.0/**Status**: v0.4.0/' "$FIX/AGENTS.md"
git -C "$FIX" add -A
git -C "$FIX" commit -q -m "docs: fix stamp (not pushed)"
run release-cut.sh v0.5.0
assert_rc 1 "$RC" "master ahead of origin"
assert_match "not in sync with origin/master \(ahead 1, behind 0\)" "$OUT" "reason"

t_case "release-cut: an interrupted earlier cut is named, never silently reused"
mk_fixture "$ADDED_AND_FIXED"
git -C "$FIX" branch "cut/v0.5.0"
run release-cut.sh v0.5.0
assert_rc 1 "$RC" "leftover branch"
assert_match "branch cut/v0.5.0 already exists" "$OUT" "reason"
git -C "$FIX" branch -D "cut/v0.5.0" >/dev/null
git -C "$FIX" tag -a v0.5.0 -m v0.5.0
run release-cut.sh v0.5.0
assert_rc 1 "$RC" "leftover local tag"
assert_match "exists as a LOCAL tag but not on origin" "$OUT" "reason"
git -C "$FIX" tag -d v0.5.0 >/dev/null
git -C "$FIX" push -q origin HEAD:refs/tags/v0.5.0
run release-cut.sh v0.5.0
assert_rc 1 "$RC" "the tag is already on origin"
assert_match "already tagged on origin — nothing to cut" "$OUT" "reason"

# ===========================================================================
echo
echo "== check-version-guard.sh"
# ===========================================================================

t_case "check-version-guard: const == tag is green; a newer const without a tag is red at once"
mk_fixture
run check-version-guard.sh
assert_rc 0 "$RC" "const 0.4.0 has tag v0.4.0"
sed -i 's/const Version = "0.4.0"/const Version = "0.5.0"/' "$FIX/dashboard.go"
run check-version-guard.sh
assert_rc 1 "$RC" "no tag v0.5.0 anywhere"
assert_match "has no tag v0.5.0, locally or on origin" "$OUT" "reason"
sed -i 's/const Version = "0.5.0"/const Version = "0.3.5"/' "$FIX/dashboard.go"
run check-version-guard.sh --wait-seconds 5 --poll-interval 1
assert_rc 1 "$RC" "a const older than the latest tag never waits"
assert_match "is older than the latest tag \(v0.4.0\)" "$OUT" "reason"
if printf '%s\n' "$OUT" | grep -q "a release cut in flight"; then no "no wait happened"; else ok "no wait happened"; fi

t_case "check-version-guard: a tag that lands during the wait turns the check green"
sed -i 's/const Version = "0.3.5"/const Version = "0.5.0"/' "$FIX/dashboard.go"
(
	sleep 2
	git -C "$FIX" push -q origin HEAD:refs/tags/v0.5.0
) &
waiter=$!
start=$(date +%s)
run check-version-guard.sh --wait-seconds 20 --poll-interval 1
elapsed=$(($(date +%s) - start))
wait "$waiter"
assert_rc 0 "$RC" "the tag arrived on origin mid-wait"
assert_match "is on origin \(a release cut in flight" "$OUT" "reported as a cut in flight"
if [ "$elapsed" -lt 10 ]; then ok "the wait ended as soon as the tag appeared (${elapsed}s)"; else no "the wait ended as soon as the tag appeared (${elapsed}s)"; fi

# ===========================================================================
echo
echo "== check-release-pages.sh"
# ===========================================================================

t_case "check-release-pages: OK, young-missing (warning), old-missing (error), old-draft (error), untagged section (error)"
mk_fixture
echo published >"$STATE/v0.4.0"
echo draft >"$STATE/v0.1.0"
# v0.3.0 (three days old): missing; v0.2.0 (two hours old): missing; v0.1.0 (ten days old): draft
printf '\n## [0.0.9] - 2026-01-01\n\n### Added\n\n- Never tagged.\n' >>"$FIX/CHANGELOG.md"
run check-release-pages.sh
assert_rc 1 "$RC" "three errors"
assert_match "^OK    v0.4.0$" "$OUT" "published"
assert_match "::warning::tag v0.2.0 .* has no Release page visible to this token" "$OUT" "young and missing is a warning"
assert_match "::error::tag v0.3.0 .* has no Release page — publish one" "$OUT" "old and missing is an error"
assert_match "::error::tag v0.1.0 .* is still a DRAFT" "$OUT" "old draft is an error"
assert_match "::error::CHANGELOG.md has a \[0.0.9\] section but no tag v0.0.9" "$OUT" "a section without a tag"

t_case "check-release-pages: every page published is green; a draft inside the grace window is a warning"
git -C "$FIX" tag -a v0.0.9 -m v0.0.9
echo published >"$STATE/v0.0.9"
echo published >"$STATE/v0.3.0"
echo published >"$STATE/v0.2.0"
ENV_EXTRA=(RELEASE_PAGE_GRACE_HOURS=300)
run check-release-pages.sh
ENV_EXTRA=()
assert_rc 0 "$RC" "inside the window nothing is an error"
assert_match "::warning::tag v0.1.0 .* is still a DRAFT" "$OUT" "the draft is still named"
assert_match "release integrity: all green \(5 tags" "$OUT" "summary"

t_case "check-release-pages: an API failure is an error in its own right, never a missing page"
echo down >"$STATE/v0.3.0"
run check-release-pages.sh
assert_rc 1 "$RC" "API failure fails the check"
assert_match "::error::tag v0.3.0: GitHub did not answer" "$OUT" "reported as an API failure"
if printf '%s\n' "$OUT" | grep -q "v0.3.0.*has no Release page"; then no "not reported as missing"; else ok "not reported as missing"; fi
echo published >"$STATE/v0.3.0"

# ===========================================================================
echo
echo "== verify-release.sh"
# ===========================================================================

verify_env() {
	# verify_env RELEASE_STATE RUNS_JSON
	echo "$1" >"$STATE/v0.4.0"
	printf '[{"status":"completed","conclusion":"success","event":"push"},{"status":"completed","conclusion":"success","event":"push"}]' >"$STATE/runs.json"
	echo "0.4.0" >"$STATE/consumer-version"
	printf '%s\n' "$(changelog_section "$FIX/CHANGELOG.md" "[0.4.0]")" >"$STATE/v0.4.0.body"
}

t_case "verify-release: argument validation"
mk_fixture
run verify-release.sh
assert_rc 2 "$RC" "no version"
run verify-release.sh v0.4.0 sideways
assert_rc 2 "$RC" "unknown mode"
run verify-release.sh v0.4.0 --wait=soon
assert_rc 2 "$RC" "non-numeric wait"

t_case "verify-release post: published page, matching body, green CI"
mk_fixture
verify_env published
run verify-release.sh v0.4.0
assert_rc 0 "$RC" "all green"
assert_match "Release body == CHANGELOG section \[0.4.0\]" "$OUT" "the body was compared"
assert_match "proxy Origin.Hash .* == tag commit" "$OUT" "proxy hash"
assert_match "consumer run printed 0.4.0" "$OUT" "consumer"
assert_match "all CI runs green \(2 runs" "$OUT" "CI"

t_case "verify-release pre: a draft is the expected state"
echo draft >"$STATE/v0.4.0"
run verify-release.sh v0.5.0 pre
assert_rc 1 "$RC" "v0.5.0 does not exist: the tag check is red"
assert_match "tag v0.5.0 not found locally" "$OUT" "reason"
run verify-release.sh v0.4.0 pre
assert_rc 0 "$RC" "draft present is fine before publishing"
assert_match "draft present, not published yet" "$OUT" "draft accepted"
assert_match "all green for v0.4.0 \(pre\)" "$OUT" "pre summary"

t_case "verify-release post: a draft, a missing page and a differing body are red"
run verify-release.sh v0.4.0
assert_rc 1 "$RC" "still a draft after publishing was due"
assert_match "is still a draft — publish it" "$OUT" "reason"
printf '### Added\n\n- Edited by hand.\n' >"$STATE/v0.4.0.body"
echo published >"$STATE/v0.4.0"
run verify-release.sh v0.4.0
assert_rc 1 "$RC" "body differs"
assert_match "FAIL the Release body for v0.4.0 differs" "$OUT" "reason"
echo missing >"$STATE/v0.4.0"
run verify-release.sh v0.4.0
assert_rc 1 "$RC" "no page"
assert_match "no GitHub Release for v0.4.0 — create it from the CHANGELOG section" "$OUT" "repair hint"

t_case "verify-release: CI red fails, a failing bot updater run does not"
verify_env published
printf '[{"status":"completed","conclusion":"success","event":"push"},{"status":"completed","conclusion":"failure","event":"push"}]' >"$STATE/runs.json"
run verify-release.sh v0.4.0
assert_rc 1 "$RC" "a failing project run"
assert_match "has non-green runs" "$OUT" "reason"
printf '[{"status":"completed","conclusion":"success","event":"push"},{"status":"completed","conclusion":"failure","event":"dynamic"}]' >"$STATE/runs.json"
run verify-release.sh v0.4.0
assert_rc 0 "$RC" "a failing dependabot updater run is not the project's CI"

t_case "verify-release --wait: runs still in progress are waited for"
printf '[{"status":"in_progress","conclusion":"","event":"push"}]' >"$STATE/runs.json"
(
	sleep 3
	printf '[{"status":"completed","conclusion":"success","event":"push"}]' >"$STATE/runs.json"
) &
flipper=$!
ENV_EXTRA=(VERIFY_CI_POLL_SECONDS=1)
run verify-release.sh v0.4.0 --wait=1
ENV_EXTRA=()
wait "$flipper"
assert_rc 0 "$RC" "green after the wait"
assert_match "waiting for CI: 1 run\(s\) listed, 1 still running" "$OUT" "the wait was reported"

t_case "verify-release: a proxy that has not indexed the tag is retried"
verify_env published
echo 0 >"$STATE/proxy-tries"
echo 1 >"$STATE/proxy-fail-first"
ENV_EXTRA=(VERIFY_PROXY_RETRY_SECONDS=1)
run verify-release.sh v0.4.0
ENV_EXTRA=()
assert_rc 0 "$RC" "green after one retry"
assert_match "attempt 1: proxy not ready" "$OUT" "the retry was reported"

# ===========================================================================
echo
echo "== summary"
echo "   $pass assertions passed, $failed failed"
if [ "$failed" -ne 0 ]; then
	echo "release scripts self-test: FAILED"
	exit 1
fi
echo "release scripts self-test: all green"
