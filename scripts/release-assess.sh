#!/usr/bin/env bash
# Phase-0 release triage — answers "is a release warranted, and at what
# level?" mechanically instead of hand-rolling the assessment each release
# session (three sessions did exactly that before this script existed).
#
# Usage: bash scripts/release-assess.sh
#
# Reads, in order:
#   1. latest tag (v:refname) + its date
#   2. the delta range <tag>..HEAD, classified by conventional prefix:
#      feat/fix/perf are consumer-facing; chore/docs/test/ci are not
#   3. whether templ-GENERATED files carry drift with no source behind it
#      4. the [Unreleased] CHANGELOG state, counted per subsection with
#      release-lib.sh: a SECOND release signal, because the auto-commit
#      daemon lands every change as an uninformative "chore" (2026-12-04: a
#      minor's worth of Added entries read as a patch cut)
#   5. last master CI conclusion + release/draft state (gh; degrades to a
#      warning when gh is unavailable)
#
# Verdict (printed as a table, exit 0 = cut warranted, exit 1 = not, 2 =
# cannot triage). The 0.x convention: Added/Changed/Removed entries or
# feat/perf commits mean minor; Fixed entries or fix commits alone mean
# patch; the HIGHER of the two signals wins.
#   - chore/docs-only delta AND placeholder-only changelog -> NO CUT
#     (standing default: chores batch into the next consumer-facing cut)
#   - empty delta                                     -> NO CUT
#
# Read-only: no tree mutation, no pushes.
#
# GHD_REPO=<dir> points the script at another checkout (the self-test in
# scripts/test-release-scripts.sh drives it on fixtures).
#
# Companion: scripts/release-cut.sh performs the cut this script proposes.
set -euo pipefail

cd "$(dirname "$0")/.."
# shellcheck source=scripts/release-lib.sh
source scripts/release-lib.sh
cd "${GHD_REPO:-.}"

ok() { echo "   OK  $1"; }
warn() { echo "   WARN $1"; }
info() { echo "   ..  $1"; }

echo "== Release assessment (phase 0 triage)"

# 1. Latest tag + date.
tag=$(git tag --sort=-v:refname | head -1)
if [ -z "$tag" ]; then
	echo "   FAIL no tags found — cannot triage"
	exit 2
fi
tag_date=$(git log -1 --format=%cs "$tag")
info "latest tag: $tag ($tag_date)"

# 2. Delta + classification.
range="$tag..HEAD"
delta=$(git log --format=%s "$range")
if [ -z "$delta" ]; then
	echo "   OK  no commits since $tag"
	echo
	echo "VERDICT: NO CUT — zero delta"
	exit 1
fi

commit_count=$(git rev-list --count "$range")
info "delta: $commit_count commits in $range"

facing=""
internal=""
while IFS= read -r subject; do
	case "$subject" in
	feat* | fix* | perf*) facing="${facing}${subject}"$'\n' ;;
	*) internal="${internal}${subject}"$'\n' ;;
	esac
done < <(git log --format=%s "$range")

facing_n=$(printf '%s' "$facing" | grep -c . || true)
internal_n=$(printf '%s' "$internal" | grep -c . || true)

echo
echo "   consumer-facing ($facing_n):"
[ -n "$facing" ] && printf '%s' "$facing" | sed 's/^/     /'
echo "   internal ($internal_n):"
[ -n "$internal" ] && printf '%s' "$internal" | sed 's/^/     /'

# 3. Generated-file drift with no committed source behind it: if only
#    *_templ.go files changed in the range, the "delta" is generator shape,
#    not product change.
changed=$(git diff --name-only "$tag" HEAD || true)
src_changed=$(printf '%s\n' "$changed" | grep -v '_templ\.go$' | grep -c . || true)
templ_changed=$(printf '%s\n' "$changed" | grep -c '_templ\.go$' || true)
if [ "$templ_changed" -gt 0 ] && [ "$src_changed" -eq 0 ]; then
	warn "$templ_changed templ-generated files changed with NO source change — generator-shape drift only"
else
	ok "source changes present: $src_changed files ($templ_changed generated-only)"
fi

# 4. [Unreleased] state, counted per subsection (placeholders excluded).
read -r cl_added cl_changed cl_fixed cl_removed cl_deprecated cl_security < <(
	changelog_section CHANGELOG.md "[Unreleased]" | changelog_counts
)
real=$((cl_added + cl_changed + cl_fixed + cl_removed + cl_deprecated + cl_security))
info "[Unreleased] by subsection: Added=$cl_added Changed=$cl_changed Fixed=$cl_fixed Removed=$cl_removed Deprecated=$cl_deprecated Security=$cl_security"
if [ "$real" -gt 0 ]; then
	ok "[Unreleased] carries $real real entries"
else
	warn "[Unreleased] holds only placeholders"
fi
if [ "$cl_removed" -gt 0 ] || [ "$cl_deprecated" -gt 0 ]; then
	warn "Removed/Deprecated entries present — check for a breaking (major) bump yourself"
fi

# 5. Remote state (best-effort — offline triage stays useful).
if command -v gh >/dev/null 2>&1 && repo=$(github_repo) && [ -n "$repo" ]; then
	last_run=$(gh run list --repo "$repo" --branch master --limit 1 --json conclusion,displayTitle --jq '.[0] | "\(.conclusion): \(.displayTitle)"' 2>/dev/null || true)
	if [ -n "$last_run" ]; then
		info "last master run: $last_run"
		case "$last_run" in
		success*) ok "master CI green" ;;
		*) warn "master CI NOT green — resolve before cutting (11-day red window precedent)" ;;
		esac
	else
		warn "gh run list returned nothing (auth or offline?)"
	fi

	latest_release=$(gh release list --repo "$repo" --limit 5 --json tagName,isDraft,isLatest --jq '.[] | select(.isLatest) | "\(.tagName) draft=\(.isDraft)"' 2>/dev/null || true)
	info "latest GitHub release: ${latest_release:-none visible}"
else
	warn "gh not available — remote state unchecked"
fi

# Verdict + suggested version. Levels: 0 none, 1 patch, 2 minor; the higher
# of the commit-prefix signal and the changelog signal wins.
commit_level=0
if [ "$facing_n" -gt 0 ]; then
	commit_level=1
	if printf '%s' "$facing" | grep -qE '^(feat|perf)(\(|:|!)'; then
		commit_level=2
	fi
fi
changelog_level=0
if [ "$((cl_added + cl_changed + cl_removed))" -gt 0 ]; then
	changelog_level=2
elif [ "$cl_fixed" -gt 0 ]; then
	changelog_level=1
fi
level=$((commit_level > changelog_level ? commit_level : changelog_level))

echo
if [ "$level" -eq 0 ]; then
	echo "VERDICT: NO CUT — chore/docs-only delta ($internal_n commits) and only placeholder changelog entries; batch into the next consumer-facing cut"
	exit 1
fi

case "$level" in
2) level_name="minor" ;;
1) level_name="patch" ;;
esac
suggested="v$(next_version "${tag#v}" "$level_name")"

echo "VERDICT: CUT WARRANTED — $level_name; suggested $suggested (Added/Changed/Removed entries: $((cl_added + cl_changed + cl_removed)), Fixed: $cl_fixed; feat/perf commits: $([ "$commit_level" -eq 2 ] && echo yes || echo no))"
[ "$commit_level" -eq 0 ] && info "commit prefixes carry no feat/fix/perf (auto-commit daemon); the [Unreleased] changelog is the signal"
echo "confirm the level yourself, then: bash scripts/release-cut.sh $suggested \"<theme>\""
exit 0
