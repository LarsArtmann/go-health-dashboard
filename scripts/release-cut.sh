#!/usr/bin/env bash
# The release cut — the mechanical ceremony for docs/release-checklist.md
# steps 1–5: preconditions -> edit the release files -> commit and tag on a
# throwaway branch -> gates on the tagged tree -> tag-first push -> the
# human-owned tail. It exists so a cut is one command instead of a
# hand-ritual: v0.12.0 went red because the gates ran only BEFORE the
# release edits, and v0.14.0 and v0.15.0 were cut by hand because the old
# script could not carry SECURITY.md and its rollback left a tree the re-run
# rejected.
#
# Usage: bash scripts/release-cut.sh <version> ["theme sentence"]
#        bash scripts/release-cut.sh v0.16.0 "per-source collapse, embedded CSS"
#
# What it does (abort on the first failure; nothing is pushed until every
# gate passed):
#   0. preconditions: on master, clean, in sync with origin/master, the
#      version is newer than the latest tag, [Unreleased] holds real entries
#      and its content fits the bump level, and every file it edits has the
#      shape it expects
#   1. edit the four release files: Version const (dashboard.go), CHANGELOG
#      re-head + fresh [Unreleased] + footer links, SECURITY.md supported
#      row + date, AGENTS.md status stamp
#   2. commit them on the throwaway branch cut/<version> and put the
#      annotated tag on that commit
#   3. run the gates on the tagged tree (docs/release-checklist.md §4)
#   4. push the TAG first, then fast-forward master and push it
#   5. print the human tail: CI wait, verify-release, read the draft,
#      publish
#
# WHY THE THROWAWAY BRANCH: an auto-commit daemon pushes master whenever it
# wants. Holding the release commit on cut/<version> keeps master — local
# and remote — at its old tip for the whole gate run, so nothing unverified
# can be pushed by someone else; and because the tag reaches origin BEFORE
# master moves, the CI version-guard can never see a bumped const without
# its tag (the v0.14.0 cut: master was pushed during the battery, CI ran
# without the tag and paged for nothing).
#
# On any failure before the tag is pushed everything is rolled back: local
# tag and branch deleted, the edited files restored, master checked out —
# so a re-run starts from the same clean state. After the tag is on origin
# nothing is undone (tags are immutable); the script then says what is left
# to push by hand.
#
# Knobs:
#   RELEASE_CUT_FAST=1               run only the pre-push battery as the
#                                    gate (the previous behaviour; CI still
#                                    runs the rest, after the push)
#   RELEASE_CUT_GATE_CMD=<command>   run this one command as the gate
#                                    (scripts/test-release-scripts.sh)
#   RELEASE_CUT_ALLOW_LEVEL_MISMATCH=1   cut a patch out of Added/Changed
#                                    entries (the 0.x convention says minor)
#   GHD_REPO=<dir>                   cut in another checkout (the self-test
#                                    in scripts/test-release-scripts.sh)
#
# NOT automated here, deliberately: the CI-green wait and the publish step
# are remote-state decisions a person owns (release discipline: never claim
# remote state without checking it).
set -euo pipefail

cd "$(dirname "$0")/.."
# shellcheck source=scripts/release-lib.sh
source scripts/release-lib.sh
cd "${GHD_REPO:-.}"

die() {
	echo "::error::$1"
	exit 1
}

step() {
	echo
	echo "== $1"
}

if [ $# -lt 1 ] || [ $# -gt 2 ]; then
	echo "usage: $0 <version> [\"theme sentence\"]   (e.g. v0.16.0 \"per-source collapse\")" >&2
	exit 2
fi

VERSION="v${1#v}"
VERSION_N="${VERSION#v}"
THEME="${2:-}"
TODAY=$(date +%F)
BRANCH="cut/$VERSION"
RELEASE_FILES=(dashboard.go CHANGELOG.md SECURITY.md AGENTS.md)

if [[ ! "$VERSION_N" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
	die "'$1' is not a version — expected X.Y.Z, with or without the v prefix"
fi

edited=0     # the release files were modified in this working tree
on_branch=0  # this checkout is on the throwaway branch
committed=0  # the release commit and the local tag exist
tag_pushed=0 # the tag is on origin (immutable from here on)

undo() {
	rc=$?

	if [ "$rc" -eq 0 ] || [ "$tag_pushed" -eq 1 ] || [ "$edited" -eq 0 ]; then
		return
	fi

	echo
	echo "-- rolling back (nothing was pushed)"

	if [ "$committed" -eq 1 ]; then
		git tag -d "$VERSION" >/dev/null 2>&1 || true
	fi

	if [ "$on_branch" -eq 1 ]; then
		if ! git switch master >/dev/null 2>&1; then
			git status --porcelain
			die "could not switch back to master (changes above conflict) — finish by hand: git stash; git switch master; git stash pop; git branch -D $BRANCH"
		fi
		on_branch=0
	fi

	if [ "$committed" -eq 1 ]; then
		git branch -D "$BRANCH" >/dev/null 2>&1 || true
	elif [ "$edited" -eq 1 ]; then
		git restore --source=HEAD --staged --worktree -- "${RELEASE_FILES[@]}" >/dev/null 2>&1 || true
	fi

	echo "-- back on master at $(git rev-parse --short HEAD), no local tag, no $BRANCH; tree: $(git status --porcelain | wc -l | tr -d ' ') change(s). Fix and re-run the cut."
}

trap undo EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# --------------------------------------------------------------------------
step "0. Preconditions"

[ "$(git rev-parse --abbrev-ref HEAD)" = "master" ] || die "run this on master (this checkout is on '$(git rev-parse --abbrev-ref HEAD)')"
[ -z "$(git status --porcelain)" ] || die "working tree dirty — commit or stash first (a cut starts from a clean tree)"
git fetch origin master --quiet || die "cannot fetch origin/master — a cut needs the remote state (network, credentials)"

ahead=$(git rev-list --count origin/master..HEAD)
behind=$(git rev-list --count HEAD..origin/master)
[ "$ahead" = "0" ] && [ "$behind" = "0" ] || die "master is not in sync with origin/master (ahead $ahead, behind $behind) — push or fast-forward first"

if git ls-remote --exit-code --tags origin "refs/tags/$VERSION" >/dev/null 2>&1; then
	die "$VERSION is already tagged on origin — nothing to cut. Fetch it locally and verify it: git fetch origin tag $VERSION && bash scripts/verify-release.sh $VERSION"
fi

if git rev-parse -q --verify "refs/tags/$VERSION" >/dev/null; then
	die "$VERSION exists as a LOCAL tag but not on origin — an earlier cut was interrupted after tagging. Nothing is lost, every edit is regenerated: git tag -d $VERSION && git branch -D $BRANCH (if it exists), then re-run"
fi

if git rev-parse -q --verify "refs/heads/$BRANCH" >/dev/null; then
	die "branch $BRANCH already exists — an earlier cut of $VERSION was interrupted after committing. Nothing is lost, every edit is regenerated: git branch -D $BRANCH, then re-run"
fi

latest_tag=$(git tag --sort=-v:refname | head -1)
version_gt "$VERSION_N" "${latest_tag#v}" || die "$VERSION is not greater than the latest tag $latest_tag"

current_const=$(grep -E 'const Version = ' dashboard.go | head -1 | sed -E 's/.*"([^"]+)".*/\1/')
[ "$current_const" = "${latest_tag#v}" ] || die "dashboard.go's Version const is $current_const but the latest tag is $latest_tag — fix the const (or tag it) before cutting"

read -r cl_added cl_changed cl_fixed cl_removed cl_deprecated cl_security < <(
	changelog_section CHANGELOG.md "[Unreleased]" | changelog_counts
)
real=$((cl_added + cl_changed + cl_fixed + cl_removed + cl_deprecated + cl_security))
[ "$real" -gt 0 ] || die "[Unreleased] holds only placeholders — a cut ships content (see bash scripts/release-assess.sh)"

level=$(bump_level "${latest_tag#v}" "$VERSION_N")
echo "   ..  $latest_tag -> $VERSION is a $level bump; [Unreleased]: Added=$cl_added Changed=$cl_changed Fixed=$cl_fixed Removed=$cl_removed Deprecated=$cl_deprecated Security=$cl_security"

if [ "$((cl_added + cl_changed + cl_removed))" -gt 0 ] && [ "$level" = "patch" ]; then
	if [ "${RELEASE_CUT_ALLOW_LEVEL_MISMATCH:-0}" = "1" ]; then
		echo "   ..  RELEASE_CUT_ALLOW_LEVEL_MISMATCH=1: cutting a patch out of Added/Changed/Removed entries"
	else
		die "[Unreleased] carries Added/Changed/Removed entries, which are a MINOR bump under the 0.x convention — cut v$(next_version "${latest_tag#v}" minor) instead, or set RELEASE_CUT_ALLOW_LEVEL_MISMATCH=1"
	fi
fi

# Every file the edit step rewrites must have the shape it expects, checked
# before anything is touched so a failure never leaves a half-edited tree.
[ "$(grep -cE '^const Version = "[^"]+"$' dashboard.go || true)" = "1" ] || die "dashboard.go must carry exactly one 'const Version = \"X.Y.Z\"' line"
[ "$(grep -cE '^## \[Unreleased\]$' CHANGELOG.md || true)" = "1" ] || die "CHANGELOG.md must carry exactly one '## [Unreleased]' heading"
repo_base=$(sed -n -E 's|^\[Unreleased\]: (.*)/compare/[^ ]+$|\1|p' CHANGELOG.md | head -1)
[ -n "$repo_base" ] || die "CHANGELOG.md has no '[Unreleased]: <repo>/compare/<tag>...HEAD' footer link to read the repository URL from"
[ "$(grep -cE '^\| [0-9]+\.[0-9]+\.x +\| Yes' SECURITY.md || true)" -ge 2 ] || die "SECURITY.md needs at least two '| N.N.x | Yes |' rows to roll its supported-versions window"
[ "$(grep -cE '^\| < [0-9]+\.[0-9]+ +\|' SECURITY.md || true)" = "1" ] || die "SECURITY.md must carry exactly one '| < N.N | ... |' row"
grep -qE 'Last updated: [0-9]{4}-[0-9]{2}-[0-9]{2}' SECURITY.md || die "SECURITY.md has no 'Last updated: YYYY-MM-DD' footer date"
agents_stamp=$(grep -oE '\*\*Status\*\*: v[0-9]+\.[0-9]+\.[0-9]+' AGENTS.md | head -1 | sed 's/.*v//')
[ "$agents_stamp" = "${latest_tag#v}" ] || die "AGENTS.md's status stamp is '${agents_stamp:-missing}' but the latest tag is $latest_tag — align it before cutting"

echo "   OK  on master, clean, in sync with origin, $latest_tag -> $VERSION ($level), $real unreleased entries"

# --------------------------------------------------------------------------
step "1. Edit the release files"

edited=1

# 1a. Version const.
sed -i -E "s|^const Version = \"[^\"]+\"$|const Version = \"$VERSION_N\"|" dashboard.go
grep -qxF "const Version = \"$VERSION_N\"" dashboard.go || die "Version const bump did not apply"

# 1b. CHANGELOG: fresh [Unreleased] on top, the released section under it,
#     the optional theme as its first line. The theme travels through the
#     environment, not awk -v: -v collapses unrecognized escapes.
CUT_THEME="$THEME" awk -v ver="$VERSION_N" -v today="$TODAY" '
	/^## \[Unreleased\]$/ && !done {
		print "## [Unreleased]"
		print ""
		print "### Added"
		print ""
		print "- Nothing yet."
		print ""
		print "### Changed"
		print ""
		print "- Nothing yet."
		print ""
		print "### Fixed"
		print ""
		print "- Nothing yet."
		print ""
		print "## [" ver "] - " today
		if (ENVIRON["CUT_THEME"] != "") {
			print ""
			print "_" ENVIRON["CUT_THEME"] "_"
		}
		done = 1
		next
	}
	{ print }
' CHANGELOG.md >CHANGELOG.md.tmp && mv CHANGELOG.md.tmp CHANGELOG.md

sed -i -E "s|^\[Unreleased\]: .*|[Unreleased]: $repo_base/compare/$VERSION...HEAD|" CHANGELOG.md
[ -z "$(tail -c1 CHANGELOG.md)" ] || printf '\n' >>CHANGELOG.md
printf '[%s]: %s/compare/%s...%s\n' "$VERSION_N" "$repo_base" "$latest_tag" "$VERSION" >>CHANGELOG.md

grep -qxF "## [$VERSION_N] - $TODAY" CHANGELOG.md || die "CHANGELOG re-head did not apply"
grep -qxF "[Unreleased]: $repo_base/compare/$VERSION...HEAD" CHANGELOG.md || die "[Unreleased] footer link was not moved"
grep -qxF "[$VERSION_N]: $repo_base/compare/$latest_tag...$VERSION" CHANGELOG.md || die "footer link for [$VERSION_N] is missing"

# 1c. SECURITY.md: a new minor line opens the window at the top and drops
#     the oldest supported line; the "< N.N" row follows. A patch release
#     inside an open line leaves the table alone.
minor="${VERSION_N%.*}"
current_minor=$(grep -oE '^\| [0-9]+\.[0-9]+\.x' SECURITY.md | head -1 | grep -oE '[0-9]+\.[0-9]+')

if [ "$current_minor" != "$minor" ]; then
	CUT_MINOR="$minor" awk '
		substr($0, 1, 2) == "| " && $2 ~ /^[0-9]+\.[0-9]+\.x$/ { rows[++n] = $0; next }
		substr($0, 1, 2) == "| " && $2 == "<" && $3 ~ /^[0-9]+\.[0-9]+$/ {
			# the newest row of the old window, re-titled to the new line
			split(rows[1], top, "|")
			sub(/[0-9]+\.[0-9]+/, ENVIRON["CUT_MINOR"], top[2])
			print top[1] "|" top[2] "|" top[3] "|"
			# every old row but the oldest stays supported
			for (i = 1; i < n; i++) print rows[i]
			# the "<" row names the lowest line that is still supported
			split(rows[n - 1], low, "|")
			lowest = low[2]
			sub(/^ */, "", lowest)
			sub(/\.x.*$/, "", lowest)
			split($0, bound, "|")
			sub(/< [0-9]+\.[0-9]+/, "< " lowest, bound[2])
			print bound[1] "|" bound[2] "|" bound[3] "|"
			next
		}
		{ print }
	' SECURITY.md >SECURITY.md.tmp && mv SECURITY.md.tmp SECURITY.md
fi

sed -i -E "s/(Last updated: )[0-9]{4}-[0-9]{2}-[0-9]{2}/\1$TODAY/" SECURITY.md
grep -qE "^\| ${minor//./\\.}\.x +\| Yes" SECURITY.md || die "SECURITY.md has no supported row for $minor.x"
grep -qF "Last updated: $TODAY" SECURITY.md || die "SECURITY.md footer date was not refreshed"

# 1d. AGENTS.md status stamp.
sed -i -E "s/\*\*Status\*\*: v[0-9]+\.[0-9]+\.[0-9]+/**Status**: $VERSION/" AGENTS.md
grep -qF "**Status**: $VERSION" AGENTS.md || die "AGENTS.md status stamp was not bumped"

[ ! -f scripts/check-changelog.sh ] || bash scripts/check-changelog.sh
git diff --stat

# --------------------------------------------------------------------------
step "2. Commit on $BRANCH and tag $VERSION (master stays where it is)"

git switch -c "$BRANCH"
on_branch=1
git add -- "${RELEASE_FILES[@]}"

subject="chore(release): cut $VERSION"
[ -n "$THEME" ] && subject="$subject — $THEME"
git commit -q -m "$subject" -m "Version const, CHANGELOG re-head, SECURITY.md supported row and AGENTS.md status stamp in one commit. The gates run on this tagged tree before anything is pushed; the tag is pushed before master moves." -m "$(changelog_section CHANGELOG.md "[$VERSION_N]")"

committed=1
cut_commit=$(git rev-parse HEAD)
base_commit=$(git rev-parse master)

tag_message="$VERSION"
[ -n "$THEME" ] && tag_message="$tag_message — $THEME"
git tag -a "$VERSION" -m "$tag_message"

echo "   ..  $(git rev-parse --short "$cut_commit") committed and tagged $VERSION (local; master still at $(git rev-parse --short "$base_commit"))"

# --------------------------------------------------------------------------
step "3. Gates on the tagged tree"

run_gate() {
	local name="$1"
	shift
	echo "   ..  $name"

	if ! "$@"; then
		echo "::error::gate failed: $name"
		exit 1
	fi
}

if [ -n "${RELEASE_CUT_GATE_CMD:-}" ]; then
	run_gate "custom gate ($RELEASE_CUT_GATE_CMD)" bash -c "$RELEASE_CUT_GATE_CMD"
elif [ "${RELEASE_CUT_FAST:-0}" = "1" ]; then
	run_gate "pre-push battery (RELEASE_CUT_FAST=1: CI runs the rest after the push)" bash scripts/pre-push-checks.sh
else
	run_gate "pre-push battery (static gates + lint)" bash scripts/pre-push-checks.sh
	run_gate "build" nix run .#build
	run_gate "vet" nix run .#vet
	run_gate "test suite under the race detector, browser suite included" nix develop -c nix run .#test-race
	run_gate "flake check (formatting drift included)" nix flake check
	run_gate "vulnerability scan" nix run .#vulncheck
fi

# Nothing may have moved under the gates: another process committing onto
# the branch, or a tool rewriting files, means the tree that passed is not
# the tree that would be pushed.
[ "$(git rev-parse HEAD)" = "$cut_commit" ] || die "HEAD moved while the gates ran — another process committed onto $BRANCH. Nothing pushed; inspect: git log --oneline master..$BRANCH"

dirty=$(git status --porcelain)
if [ -n "$dirty" ]; then
	printf '%s\n' "$dirty"
	die "the gates left the working tree dirty (files above) — the pushed tree must be the tested tree. Nothing was committed by the gates; their changes stay in the working tree for inspection"
fi

echo "   OK  every gate green on $(git rev-parse --short "$cut_commit")"

# --------------------------------------------------------------------------
step "4. Push the tag first, then master"

git push origin "$VERSION"
tag_pushed=1
echo "   ..  $VERSION is on origin"

git fetch origin master --quiet || die "cannot re-fetch origin/master after the tag push — finish by hand: git switch master && git merge --ff-only $BRANCH && git push origin master"

if [ "$(git rev-parse origin/master)" != "$base_commit" ]; then
	die "origin/master moved while the gates ran. $VERSION is on origin and points at a commit on top of $(git rev-parse --short "$base_commit"); bring master to it by hand: git switch master && git merge $BRANCH && git push origin master"
fi

git switch master
git merge --ff-only "$BRANCH"
git branch -d "$BRANCH"
on_branch=0

git push origin master || die "master push failed (the tag is on origin) — fix the cause and run: git push origin master"

[ "$(git rev-parse origin/master)" = "$cut_commit" ] || die "origin/master is $(git rev-parse --short origin/master), expected the release commit $(git rev-parse --short "$cut_commit") — run: git push origin master"

echo "   OK  $VERSION and master ($(git rev-parse --short "$cut_commit")) are on origin"

# --------------------------------------------------------------------------
step "5. Human tail: remote state"

cat <<RELEASE_NEXT

NEXT STEPS (remote state, a person owns these):
  1. wait for CI on $(git rev-parse --short "$cut_commit") and verify everything but the publish step:
         bash scripts/verify-release.sh $VERSION pre --wait
  2. read the draft before publishing it (step 1 already compared it with the CHANGELOG section):
         gh release view $VERSION
  3. publish:
         gh release edit $VERSION --draft=false --latest
  4. verify the published state:
         bash scripts/verify-release.sh $VERSION
RELEASE_NEXT
