#!/usr/bin/env bash
# Release verification — the mechanical tail of docs/release-checklist.md §6.
#
# Usage: bash scripts/verify-release.sh <version> [pre|post] [--wait[=minutes]]
#        bash scripts/verify-release.sh v0.16.0 pre --wait   # right after the cut
#        bash scripts/verify-release.sh v0.16.0              # after publishing
#
# Two modes, because the publish step sits in the middle of the chain (the
# old single mode failed on "is a draft" before publishing and on "is not a
# draft" never — an expected FAIL was part of the ritual):
#   pre   everything that must be true BEFORE the draft is published: the
#         Release page exists (a draft is fine) and its body equals the
#         tag's CHANGELOG section.
#   post  (default) the same chain with the page published, not a draft.
#
#   --wait[=minutes]   poll CI on the release commit until every run has
#                      completed (up to N minutes, default 30) before
#                      checking it. GitHub lists zero runs for a commit in
#                      the first seconds after a push; the wait covers that.
#
# Checks, in order:
#   1. the tag exists locally AND on origin, pointing at the same commit
#   2. the Go proxy serves the version and its Origin.Hash equals the tag
#      commit (proxy.golang.org .info documents the origin VCS hash and ref
#      it indexed — learned on the v0.7.0 cut)
#   3. the download passes the checksum database (GOSUMDB, default on) in a
#      throwaway module cache, so a stale local cache cannot mask drift
#   4. a clean consumer directory can go get + compile + run the published
#      module and prints the expected dashboard.Version (GOEXPERIMENT=jsonv2,
#      GOWORK=off — the flake devShell's contract)
#   5. the GitHub Release page exists (pre: draft allowed; post: published)
#      and its body equals the tag's CHANGELOG section
#   6. every CI run on the release commit concluded green (bot updater runs
#      excluded: GitHub-service noise, not the project's CI)
#   7. when HEAD is the release commit: the Version const matches the tag
#
# Exits non-zero when any check is red. Network + gh required.
#
# VERIFY_CI_POLL_SECONDS (default 30) and VERIFY_PROXY_RETRY_SECONDS (default
# 10) only exist so the self-test can run the wait paths quickly.
# GHD_REPO=<dir> verifies another checkout (scripts/test-release-scripts.sh).
set -euo pipefail

cd "$(dirname "$0")/.."
# shellcheck source=scripts/release-lib.sh
source scripts/release-lib.sh
# shellcheck source=scripts/go-select.sh
source scripts/go-select.sh
cd "${GHD_REPO:-.}"

usage() {
	echo "usage: $0 <version> [pre|post] [--wait[=minutes]]   (e.g. v0.16.0 pre --wait)" >&2
	exit 2
}

[ $# -ge 1 ] || usage
TAG="v${1#v}"
shift

mode=post
wait_minutes="" # "" = do not wait for CI

while [ $# -gt 0 ]; do
	case "$1" in
	pre | post) mode=$1 ;;
	--wait) wait_minutes=30 ;;
	--wait=*) wait_minutes="${1#--wait=}" ;;
	*) usage ;;
	esac
	shift
done

if [ -n "$wait_minutes" ] && [[ ! "$wait_minutes" =~ ^[0-9]+$ ]]; then
	usage
fi

repo=$(github_repo)
fail=0

step() {
	echo
	echo "== $1"
}
ok() { echo "   OK  $1"; }
bad() {
	echo "   FAIL $1"
	fail=1
}
info() { echo "   ..  $1"; }

TMP=$(mktemp -d)
# Go marks downloaded module-cache files read-only; restore write bits before rm.
trap 'chmod -R u+w "$TMP" 2>/dev/null; rm -rf "$TMP"' EXIT

MODULE=$("${GO[@]}" list -m)
step "Release $TAG ($mode-publish verification) — module $MODULE, repo $repo"

# 1. Local + remote tag consistency.
step "1. Tag exists locally and on origin"
local_commit=$(git rev-parse -q --verify "$TAG^{commit}" 2>/dev/null || true)

if [ -n "$local_commit" ]; then
	ok "local $TAG -> $local_commit"
else
	bad "tag $TAG not found locally (git fetch origin tag $TAG)"
fi

if [ -n "$local_commit" ]; then
	remote_peeled=$(git ls-remote origin "refs/tags/$TAG" "refs/tags/$TAG^{}" | awk '$2 ~ /\^\{\}$/ { peeled = $1 } $2 !~ /\^\{\}$/ { plain = $1 } END { if (peeled != "") print peeled; else print plain }')

	if [ "$remote_peeled" = "$local_commit" ]; then
		ok "origin $TAG -> $remote_peeled"
	else
		bad "origin $TAG resolves to '$remote_peeled', expected $local_commit (push the tag first: git push origin $TAG)"
	fi
fi

# 2+3. Proxy serves the version; Origin.Hash matches the tag commit; sumdb
# verified. go mod download verifies against the checksum database by
# default (GOSUMDB), so a passing download here IS the sumdb check. A fresh
# tag can take a few moments to index: bounded retry, never one try.
step "2. Proxy serves $TAG; Origin.Hash == tag commit; sumdb verified (fresh cache)"

if [ -n "$local_commit" ]; then
	dl_json=""
	attempt=1
	while :; do
		if dl_json=$(GOWORK=off GOFLAGS='' GOMODCACHE="$TMP/gomodcache" "${GO[@]}" mod download -json "$MODULE@$TAG" 2>"$TMP/download.err"); then
			break
		fi

		if [ "$attempt" -ge 6 ]; then
			sed 's/^/       /' "$TMP/download.err"
			bad "the proxy does not serve $MODULE@$TAG after $attempt attempts (not indexed yet, or the tag is not on origin)"

			break
		fi

		info "attempt $attempt: proxy not ready — retrying in ${VERIFY_PROXY_RETRY_SECONDS:-10}s"
		attempt=$((attempt + 1))
		sleep "${VERIFY_PROXY_RETRY_SECONDS:-10}"
	done

	if [ -n "$dl_json" ]; then
		proxy_info=$(printf '%s' "$dl_json" | sed -n 's/^[[:space:]]*"Info": "\(.*\)",/\1/p')

		if [ -z "$proxy_info" ] || [ ! -f "$proxy_info" ]; then
			bad "cannot read the proxy's .info file from the 'go mod download -json' output — the proxy answered, but not in the expected shape"
		else
			proxy_hash=$(grep -o '"Hash":"[^"]*"' "$proxy_info" | head -1 | cut -d'"' -f4)
			proxy_ref=$(grep -o '"Ref":"[^"]*"' "$proxy_info" | head -1 | cut -d'"' -f4)

			if [ "$proxy_hash" = "$local_commit" ]; then
				ok "proxy Origin.Hash $proxy_hash == tag commit"
			else
				bad "proxy Origin.Hash '$proxy_hash' != tag commit '$local_commit' — the proxy indexed a different commit; never move a pushed tag, cut a new version"
			fi

			if [ "$proxy_ref" = "refs/tags/$TAG" ]; then
				ok "proxy Origin.Ref $proxy_ref"
			else
				bad "proxy Origin.Ref '$proxy_ref' != refs/tags/$TAG"
			fi
		fi

		content_hash=$(printf '%s' "$dl_json" | sed -n 's/^[[:space:]]*"Sum": "\(.*\)",/\1/p')
		ok "sumdb-verified download; content hash ${content_hash:-<none>}"
	fi
else
	echo "   skipped (no local tag)"
fi

# 4. Clean-dir consumer: get + compile + run, expect the version string.
step "3. Clean consumer: go get + build + run prints ${TAG#v}"

if [ -n "$local_commit" ]; then
	consumer="$TMP/consumer"
	mkdir -p "$consumer"
	(
		cd "$consumer"
		export GOWORK=off GOFLAGS='' GOEXPERIMENT=jsonv2 GOMODCACHE="$TMP/gomodcache2"
		"${GO[@]}" mod init consumer >/dev/null 2>&1
		printf 'package main\n\nimport (\n\t"fmt"\n\n\t"github.com/larsartmann/go-health-dashboard"\n)\n\nfunc main() { fmt.Println(dashboard.Version) }\n' >main.go
		"${GO[@]}" mod tidy >/dev/null
		got=$("${GO[@]}" run .)

		if [ "$got" = "${TAG#v}" ]; then
			echo "   OK  consumer run printed $got"
		else
			echo "   FAIL consumer run printed '$got', expected '${TAG#v}'"
			exit 1
		fi
	) || bad "consumer go get/tidy/build/run failed (see output above)"
else
	echo "   skipped (no local tag)"
fi

# 5. GitHub Release page + body.
step "4. GitHub Release $TAG (mode: $mode)"
state=$(github_release_state "$TAG" "$repo" </dev/null)

case "$state" in
published)
	if [ "$mode" = "pre" ]; then
		info "already published — the pre checks apply to the published page as well"
	else
		ok "published (not a draft)"
	fi
	;;
draft)
	if [ "$mode" = "pre" ]; then
		ok "draft present, not published yet"
	else
		bad "release $TAG is still a draft — publish it: gh release edit $TAG --draft=false --latest"
	fi
	;;
missing)
	if [ "$mode" = "pre" ]; then
		bad "no Release page yet — the release-draft workflow opens the draft when the tag lands: gh run list --workflow release-draft.yml"
	else
		bad "no GitHub Release for $TAG — create it from the CHANGELOG section: bash scripts/release-notes.sh $TAG > notes.md && gh release create $TAG --title $TAG --notes-file notes.md"
	fi
	;;
*)
	bad "GitHub did not answer (${state#unavailable: }) — an API failure is not evidence about the release; re-run"
	;;
esac

if [ "$state" = "published" ] || [ "$state" = "draft" ]; then
	release_body_matches "$TAG" CHANGELOG.md </dev/null || fail=1

	is_prerelease=$(gh release view "$TAG" --repo "$repo" --json isPrerelease --jq .isPrerelease 2>/dev/null </dev/null || echo "")

	if [ "$is_prerelease" = "true" ]; then
		info "marked as a prerelease (the repo convention is full releases marked Latest)"
	fi
fi

# 6. CI green on the release commit.
step "5. CI green on release commit"

if [ -n "$local_commit" ]; then
	if [ -n "$wait_minutes" ]; then
		deadline=$(($(date +%s) + wait_minutes * 60))
		while :; do
			runs_json=$(gh run list --repo "$repo" --commit "$local_commit" --json status --limit 50 2>/dev/null </dev/null || echo '[]')
			total=$(printf '%s' "$runs_json" | jq 'length')
			running=$(printf '%s' "$runs_json" | jq '[.[] | select(.status != "completed")] | length')

			if [ "$total" -gt 0 ] && [ "$running" -eq 0 ]; then
				ok "$total run(s) completed"
				break
			fi

			if [ "$(date +%s)" -ge "$deadline" ]; then
				bad "after ${wait_minutes} minutes CI is still not complete ($total run(s) listed, $running running)"
				break
			fi

			info "waiting for CI: $total run(s) listed, $running still running"
			sleep "${VERIFY_CI_POLL_SECONDS:-30}"
		done
	fi

	conclusions=$(gh run list --repo "$repo" --commit "$local_commit" --json conclusion,event --limit 50 2>/dev/null </dev/null || true)

	if [ -z "$conclusions" ]; then
		bad "could not list CI runs for $local_commit (gh auth? network?)"
	else
		runs=$(printf '%s' "$conclusions" | jq -r '.[] | select(.event != "dynamic") | .conclusion' | grep -o '[a-z_]*' || true)

		if [ -z "$runs" ]; then
			bad "no CI runs recorded for $local_commit (they start seconds after the push — re-run, or pass --wait)"
		elif printf '%s\n' "$runs" | grep -qvE '^(success|skipped|neutral)$'; then
			printf '%s\n' "$runs" | sed 's/^/       run: /'
			bad "CI on $local_commit has non-green runs (expected success/skipped/neutral only)"
		else
			ok "all CI runs green ($(printf '%s\n' "$runs" | wc -l | tr -d ' ') runs, bot updater runs excluded)"
		fi
	fi
else
	echo "   skipped (no local tag)"
fi

# 7. Version const matches the tag — only meaningful when HEAD is the release commit.
step "6. Version const vs tag (HEAD-on-tag check)"
head_commit=$(git rev-parse HEAD)

if [ -n "$local_commit" ] && [ "$head_commit" = "$local_commit" ]; then
	const_version=$(grep -E 'const Version = ' dashboard.go | sed -E 's/.*"([^"]+)".*/\1/')

	if [ "$const_version" = "${TAG#v}" ]; then
		ok "Version const $const_version == ${TAG#v} (HEAD is the release commit)"
	else
		bad "Version const ($const_version) != ${TAG#v} although HEAD is the release commit"
	fi
else
	echo "   skipped (HEAD is not $TAG — the const check only applies on the release commit)"
fi

echo

if [ "$fail" -ne 0 ]; then
	echo "verify-release: FAILED for $TAG ($mode)"
	exit 1
fi

if [ "$mode" = "pre" ]; then
	echo "verify-release: all green for $TAG (pre) — read the draft (gh release view $TAG), then publish: gh release edit $TAG --draft=false --latest"
else
	echo "verify-release: all green for $TAG"
fi
