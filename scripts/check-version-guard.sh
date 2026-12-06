#!/usr/bin/env bash
# Version const vs git tag — the CI "Version const matches latest tag" job
# and pre-push gate 2 run this one formula.
#
# Usage: bash scripts/check-version-guard.sh [--wait-seconds N] [--poll-interval S]
#
# The contract: dashboard.go's `const Version` names the latest release and
# that release's tag v<Version> exists. A mismatch is correct only inside a
# release cut, between "master carries the bumped const" and "the tag lands
# on origin".
#
#   v<Version> exists ....................... OK
#   Version is OLDER than the latest tag ... error at once (a stale const,
#                                             never a cut in flight)
#   Version is NEWER than every tag ........ a cut may be in flight:
#                                             with --wait-seconds N, poll
#                                             origin for the tag for up to N
#                                             seconds; without it, error
#
# CI passes a few minutes on push runs: release-cut.sh pushes the tag before
# master moves, but a hand cut — or a daemon that pushes master early — can
# start this check inside the window (the v0.14.0 cut: master CI began
# before the tag existed, this guard went red and paged for nothing).
# Pull-request runs have no tag to wait for and fail at once.
set -euo pipefail

cd "$(dirname "$0")/.."
# shellcheck source=scripts/release-lib.sh
source scripts/release-lib.sh
cd "${GHD_REPO:-.}"

wait_seconds=0
poll_interval=5

while [ $# -gt 0 ]; do
	case "$1" in
	--wait-seconds)
		[ $# -ge 2 ] || {
			echo "usage: $0 [--wait-seconds N] [--poll-interval S]" >&2
			exit 2
		}
		wait_seconds=$2
		shift 2
		;;
	--poll-interval)
		[ $# -ge 2 ] || {
			echo "usage: $0 [--wait-seconds N] [--poll-interval S]" >&2
			exit 2
		}
		poll_interval=$2
		shift 2
		;;
	*)
		echo "usage: $0 [--wait-seconds N] [--poll-interval S]   (unknown argument: $1)" >&2
		exit 2
		;;
	esac
done

version=$(grep -E 'const Version = ' dashboard.go | head -1 | sed -E 's/.*"([^"]+)".*/\1/')

if [ -z "$version" ]; then
	echo "::error::dashboard.go carries no 'const Version = \"...\"' line — the version guard has nothing to compare"
	exit 1
fi

latest_tag=$(git tag --sort=-v:refname | head -1)
echo "Version const: ${version} | latest fetched tag: ${latest_tag:-<none>}"

if git rev-parse -q --verify "refs/tags/v${version}" >/dev/null; then
	echo "OK   tag v${version} exists and carries Version ${version}"
	exit 0
fi

if [ -n "$latest_tag" ] && version_gt "${latest_tag#v}" "$version"; then
	echo "::error::Version const (${version}) is older than the latest tag (${latest_tag}) — a release exists that the const no longer names; restore the const to ${latest_tag#v}"
	exit 1
fi

# Version is newer than every fetched tag: a cut may still be in flight.
deadline=$(($(date +%s) + wait_seconds))

while :; do
	if git ls-remote --exit-code --tags origin "refs/tags/v${version}" >/dev/null 2>&1; then
		echo "OK   tag v${version} is on origin (a release cut in flight; the local clone has not fetched it)"
		exit 0
	fi

	if [ "$(date +%s)" -ge "$deadline" ]; then
		break
	fi

	sleep "$poll_interval"
done

echo "::error::Version const (${version}) has no tag v${version}, locally or on origin — bump the const in the same commit as the tag (bash scripts/release-cut.sh), or push the tag"
exit 1
