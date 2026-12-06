#!/usr/bin/env bash
# Print the CHANGELOG section of one release as GitHub Release notes — the
# text release-draft.yml stores in the Release page and verify-release.sh
# compares that page against.
#
# Usage: bash scripts/release-notes.sh <version>   # v0.15.0 or 0.15.0
#        bash scripts/release-notes.sh v0.15.0 > notes.md
#
# Use it to backfill a page by hand:
#   gh release create vX.Y.Z --title vX.Y.Z --notes-file notes.md
set -euo pipefail

cd "$(dirname "$0")/.."
# shellcheck source=scripts/release-lib.sh
source scripts/release-lib.sh
cd "${GHD_REPO:-.}"

if [ $# -ne 1 ]; then
	echo "usage: $0 <version>   (e.g. v0.15.0 or 0.15.0)" >&2
	exit 2
fi

version="${1#v}"
notes=$(changelog_section CHANGELOG.md "[$version]")

if [ -z "$notes" ]; then
	echo "::error::CHANGELOG.md has no '## [$version]' section" >&2
	exit 1
fi

printf '%s\n' "$notes"
