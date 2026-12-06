#!/usr/bin/env bash
# Release integrity — every git tag has a GitHub Release page, and every
# CHANGELOG release section has a tag. The nightly "Release integrity"
# workflow runs this; run it by hand after publishing a release.
#
# Usage: bash scripts/check-release-pages.sh
#        RELEASE_PAGE_GRACE_HOURS=24 bash scripts/check-release-pages.sh
#
# A tag is reported in one of four states, never conflated:
#   OK      the page exists and is published
#   DRAFT   the page exists as a draft (only a token with write access sees a
#           draft; the workflow's read-only token gets a 404, the same answer
#           as for no page at all)
#   MISSING no page is visible to this token
#   API FAILURE  GitHub did not answer — retried, then reported as what it is
#
# A DRAFT or MISSING page younger than RELEASE_PAGE_GRACE_HOURS (default 24)
# is a warning: a fresh tag whose draft workflow is still running, or whose
# draft this token cannot see, is not a broken release. Past the window it
# is an error. An API failure is always an error, and never counts as a
# missing page: the 2026-12-06 run read one transient failure as "v0.3.1
# has no Release page" for a release published in September, because the old
# inline loop discarded stderr.
set -euo pipefail

cd "$(dirname "$0")/.."
# shellcheck source=scripts/release-lib.sh
source scripts/release-lib.sh
cd "${GHD_REPO:-.}"

grace_hours="${RELEASE_PAGE_GRACE_HOURS:-24}"
fail=0
now=$(date +%s)

if ! repo=$(github_repo) || [ -z "$repo" ]; then
	echo "::error::cannot determine the repository (GITHUB_REPOSITORY unset and 'gh repo view' failed) — run inside the checkout with gh authenticated"
	exit 2
fi

tag_age_hours() {
	local tag="$1" stamp
	stamp=$(git for-each-ref --format='%(taggerdate:unix)' "refs/tags/$tag")
	[ -n "$stamp" ] || stamp=$(git log -1 --format=%ct "refs/tags/$tag^{commit}")
	echo "$(((now - stamp) / 3600))"
}

tag_count=0
while IFS= read -r tag; do
	tag_count=$((tag_count + 1))
	state=$(github_release_state "$tag" "$repo" </dev/null)
	age=$(tag_age_hours "$tag")

	case "$state" in
	published)
		echo "OK    $tag"
		;;
	missing | draft)
		if [ "$age" -lt "$grace_hours" ]; then
			if [ "$state" = "missing" ]; then
				echo "::warning::tag $tag (${age}h old) has no Release page visible to this token — a draft is invisible to a read-only token; if the page is still missing in ${grace_hours}h this becomes an error"
			else
				echo "::warning::tag $tag (${age}h old) is still a DRAFT — publish it: gh release edit $tag --draft=false --latest"
			fi
		elif [ "$state" = "missing" ]; then
			echo "::error::tag $tag (${age}h old) has no Release page — publish one from the tag's CHANGELOG section: bash scripts/release-notes.sh $tag > notes.md && gh release create $tag --title $tag --notes-file notes.md"
			fail=1
		else
			echo "::error::tag $tag (${age}h old) is still a DRAFT — publish it: gh release edit $tag --draft=false --latest"
			fail=1
		fi
		;;
	*)
		echo "::error::tag $tag: GitHub did not answer (${state#unavailable: }) — an API failure is not evidence of a missing release; re-run this check"
		fail=1
		;;
	esac
done < <(git tag --sort=v:refname)

# The other direction: a CHANGELOG release section without a tag is a cut
# that was re-headed but never tagged (release-cut.sh commits and tags in
# one step, so this only happens on a hand cut).
while IFS= read -r version; do
	if ! git rev-parse -q --verify "refs/tags/v${version}" >/dev/null; then
		echo "::error::CHANGELOG.md has a [$version] section but no tag v${version} exists — the release was never tagged; tag it (git tag -a v$version -m v$version <commit>) or move the section back under [Unreleased]"
		fail=1
	fi
done < <(grep -oE '^## \[[0-9]+\.[0-9]+\.[0-9]+\]' CHANGELOG.md | sed -E 's/^## \[(.*)\]$/\1/')

echo
if [ "$fail" -ne 0 ]; then
	echo "release integrity: FAILED ($tag_count tags checked)"
	exit 1
fi

echo "release integrity: all green ($tag_count tags, every one has a published Release page)"
