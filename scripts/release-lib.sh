#!/usr/bin/env bash
# shellcheck shell=bash
# Shared release helpers. Sourced (never executed) by release-assess.sh,
# release-cut.sh, verify-release.sh, check-version-guard.sh,
# check-release-pages.sh and their self-test, so every script reads the
# CHANGELOG, orders versions and classifies a GitHub Release the same way.
#
#   source scripts/release-lib.sh
#
# Pure bash + awk + gh. Nothing here writes to a file or to GitHub.

# changelog_section FILE HEADING prints the body of the `## HEADING` section
# (the heading line excluded) up to the next `## [` heading or the first
# footer link definition, whichever comes first: the definitions that close
# a Keep a Changelog file are not `## ` headings, so without that second
# stop they would ride along with the OLDEST release's notes. The heading is
# matched as a line prefix with index(), never as a regex: awk -v collapses
# unrecognized escapes, so "\[" in a -v value became a plain "[" and turned
# the version into a character class that matched nothing (the v0.10.0 and
# v0.10.1 drafts failed on exactly that).
changelog_section() {
	awk -v want="## $2" '
		index($0, want) == 1 { found = 1; next }
		found && (/^## \[/ || /^\[[^]]+\]: /) { exit }
		found { print }
	' "$1"
}

# changelog_counts reads a changelog section body on stdin and prints the
# number of real entries per Keep-a-Changelog subsection, in this order and
# on one line: added changed fixed removed deprecated security. A real entry
# is a top-level bullet that is not the placeholder bullet "- Nothing yet."
# Counting per subsection is what keeps placeholders from reading as
# entries: a grep over the whole section cannot tell "- Nothing yet." under
# Fixed from a fix.
changelog_counts() {
	awk '
		/^### / { section = $2 }
		/^- / && $0 !~ /^- Nothing yet\.$/ { count[section]++ }
		END {
			printf "%d %d %d %d %d %d\n",
				count["Added"] + 0, count["Changed"] + 0, count["Fixed"] + 0,
				count["Removed"] + 0, count["Deprecated"] + 0, count["Security"] + 0
		}
	'
}

# version_gt A B succeeds when version A is greater than version B.
version_gt() {
	[ "$1" != "$2" ] && [ "$(printf '%s\n%s\n' "$2" "$1" | sort -V | tail -1)" = "$1" ]
}

# bump_level OLD NEW prints the level of the step OLD -> NEW: patch, minor
# or major.
bump_level() {
	local old_major old_minor new_major new_minor
	IFS=. read -r old_major old_minor _ <<<"$1"
	IFS=. read -r new_major new_minor _ <<<"$2"

	if [ "$new_major" != "$old_major" ]; then
		echo major
	elif [ "$new_minor" != "$old_minor" ]; then
		echo minor
	else
		echo patch
	fi
}

# next_version OLD LEVEL prints the version that follows OLD at LEVEL
# (patch, minor or major), with the patch counter reset above patch level.
next_version() {
	local major minor patch
	IFS=. read -r major minor patch <<<"$1"

	case "$2" in
	major) echo "$((major + 1)).0.0" ;;
	minor) echo "$major.$((minor + 1)).0" ;;
	patch) echo "$major.$minor.$((patch + 1))" ;;
	*) return 2 ;;
	esac
}

# github_repo prints owner/name: GITHUB_REPOSITORY in a workflow, otherwise
# derived from the origin remote.
github_repo() {
	if [ -n "${GITHUB_REPOSITORY:-}" ]; then
		echo "$GITHUB_REPOSITORY"
	else
		gh repo view --json nameWithOwner --jq .nameWithOwner
	fi
}

# github_release_state TAG prints one of:
#   published                 the Release page exists and is not a draft
#   draft                     the page exists as a draft (only a token with
#                             write access sees a draft; a read-only token
#                             gets a 404, the same answer as no page at all)
#   missing                   no page is visible to this token
#   unavailable: <message>   GitHub did not answer the question
# A 404 is settled on the first answer. Any other failure (rate limit, 5xx,
# network) is retried twice, then reported as what it is: an API failure is
# never evidence that a release is missing. The 2026-12-06 Release integrity
# run read one such failure as "v0.3.1 has no Release page" for a release
# published in September, because the workflow discarded stderr.
github_release_state() {
	local tag="$1" repo="$2" attempt out rc

	for attempt in 1 2 3; do
		out=$(gh api "repos/${repo}/releases/tags/${tag}" --jq .draft 2>&1)
		rc=$?

		if [ "$rc" -eq 0 ]; then
			case "$out" in
			true) echo draft ;;
			false) echo published ;;
			*) echo "unavailable: unexpected .draft value '${out}'" ;;
			esac

			return
		fi

		if printf '%s' "$out" | grep -q 'HTTP 404'; then
			echo missing

			return
		fi

		[ "$attempt" -lt 3 ] && sleep "$((attempt * 2))"
	done

	echo "unavailable: ${out}"
}

# normalize_notes reads release-note text on stdin and prints it in the one
# form both sides of a comparison share: LF line endings, no trailing
# whitespace, no blank lines before the first or after the last content
# line. GitHub returns a stored body with its own padding; the words are
# what must match, not the padding.
normalize_notes() {
	sed -e 's/\r$//' -e 's/[[:space:]]*$//' | sed '/./,$!d' | sed -e :a -e '/^\n*$/{$d;N;ba' -e '}'
}

# release_notes_for FILE VERSION prints the normalized body of the
# `## [VERSION]` section: what release-draft.yml copies into the GitHub
# Release (release-notes.sh prints the same body verbatim).
release_notes_for() {
	changelog_section "$1" "[$2]" | normalize_notes
}

# release_body_matches TAG FILE compares the Release page body with the
# CHANGELOG section the release-draft workflow copied it from. Succeeds when
# they are equal after normalization; on a mismatch it prints the diff and
# the command that repairs the page.
release_body_matches() {
	local tag="$1" file="$2" repo body diff_out rc=0
	repo=$(github_repo)
	body=$(gh release view "$tag" --repo "$repo" --json body --jq .body | normalize_notes)

	if [ -z "$body" ]; then
		echo "   FAIL the Release page for $tag has an empty body"
		echo "        repair: bash scripts/release-notes.sh $tag > notes.md && gh release edit $tag --notes-file notes.md"

		return 1
	fi

	diff_out=$(diff <(release_notes_for "$file" "${tag#v}") <(printf '%s\n' "$body") 2>&1) || rc=$?

	if [ "$rc" -eq 0 ]; then
		echo "   OK   Release body == CHANGELOG section [${tag#v}]"

		return 0
	fi

	echo "   FAIL the Release body for $tag differs from its CHANGELOG section (< changelog, > release page):"
	printf '%s\n' "$diff_out" | sed 's/^/        /'
	echo "        repair: bash scripts/release-notes.sh $tag > notes.md && gh release edit $tag --notes-file notes.md"

	return 1
}
