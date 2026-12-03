#!/usr/bin/env bash
# Go-tooling gate — refuse Go tooling while a buildflow run is active in
# THIS repository. Buildflow steps mutate go.mod and *_templ.go mid-flight,
# so any Go invocation in that window reads or writes torn state; the rule
# was attention-enforced and failed twice in two consecutive sessions
# (2026-11-04/05: `go vet` during an active run, then an amend that swept
# buildflow-authored drift). This script makes the rule mechanical.
#
# Attribution is by /proc/PID/cwd: a buildflow run rooted in ANOTHER repo
# (the common case under parallel sessions) is informational only and does
# NOT block here — those runs mutate their own trees. A run whose cwd is
# inside this repo tree exits 1 naming the blocking PIDs. One whose /proc
# entry vanished between pgrep and the read is skipped (exited).
#
# A matched PID whose cwd cannot be read is assumed blocking (fail-closed)
# unless it provably cannot be rooted here: on a multi-user host every
# OTHER account's cwd is unreadable (ptrace access rules), so without this
# exception a sibling user's buildflow blocked all Go tooling in this repo
# (2026-12-03). A PID owned by a different non-root uid can only be rooted
# here if that uid can traverse the repo path. `tree_reachability` walks
# the path the way the kernel does (component owner, named ACL entries
# under the mask, then other) and answers `guarded` when no component lets
# that uid through. Everything uncertain — a root-owned PID, no getfacl on
# PATH, an open component — stays fail-closed.
#
# All output goes to stderr so `nix develop -c <tool>` stdout stays
# parseable (devShell-banner convention).
#
# Wiring: prepended to every flake app (mkApp), the devShell templ wrapper,
# the devShell `go` shell function, and pre-push check 0.
#
# Run: scripts/go-tooling-gate.sh
#     scripts/go-tooling-gate.sh reachability <path> [uid]
#         print `open` or `guarded` for the path check alone (needs no
#         buildflow process; an empty uid asks about anyone who owns none
#         of the components)
# Exit codes: 0 = no repo-local buildflow run; 1 = run active (or cwd
#             unreadable for a matched PID that may be rooted here).
set -euo pipefail

me=$(id -u)
getfacl=$(command -v getfacl 2>/dev/null || true)

tree_reachability() {
	local path=${1#/} uid=${2:-} prefix="" component
	if [ -z "$path" ]; then
		echo open
		return 0
	fi
	while [ -n "$path" ]; do
		component=${path%%/*}
		prefix="$prefix/$component"
		path=${path#"$component"}
		path=${path#/}
		if ! component_admits "$prefix" "$uid"; then
			echo guarded
			return 0
		fi
	done
	echo open
}

component_admits() {
	local component=$1 uid=${2:-} mode owner
	if [ -z "$getfacl" ]; then
		return 0
	fi
	mode=$(stat -L -c %A "$component" 2>/dev/null) || return 0
	case "$mode" in
	?????????[xt])
		return 0
		;;
	esac
	if [ -n "$uid" ]; then
		owner=$(stat -L -c %u "$component" 2>/dev/null) || return 0
		if [ "$owner" = "$uid" ]; then
			return 0
		fi
	fi
	named_acl_entry_executes "$component" "$uid"
}

named_acl_entry_executes() {
	local line entry kind name permissions effective acl
	acl=$("$getfacl" -n -c -p "$1" 2>/dev/null) || return 0
	while IFS= read -r line; do
		entry=${line%%$'\t'*}
		kind=${entry%%:*}
		case "$kind" in
		user | group) ;;
		*) continue ;;
		esac
		name=${entry#*:}
		name=${name%%:*}
		if [ -z "$name" ]; then
			continue
		fi
		if [ "$kind" = "user" ] && [ -n "${2:-}" ] && [ "$name" != "$2" ]; then
			continue
		fi
		permissions=${entry##*:}
		case "$permissions" in
		*x*) ;;
		*) continue ;;
		esac
		effective=${line#*$'\t'}
		case "$effective" in
		"#effective:"*) permissions=${effective#"#effective:"} ;;
		esac
		case "$permissions" in
		*x*)
			return 0
			;;
		esac
	done <<< "$acl"
	return 1
}

if [ "${1:-}" = "reachability" ]; then
	tree_reachability "${2:-.}" "${3:-}"
	exit 0
fi

repo_root=$(git rev-parse --show-toplevel 2>/dev/null || pwd)

matched=$(pgrep -f buildflow || true)
if [ -z "$matched" ]; then
	echo "go-tooling-gate: clear — no buildflow processes at all" >&2
	exit 0
fi

blocking=""
other=""
for pid in $matched; do
	cwd=$(readlink "/proc/$pid/cwd" 2>/dev/null) || {
		if [ ! -d "/proc/$pid" ]; then
			continue
		fi
		owner=$(stat -c %u "/proc/$pid" 2>/dev/null) || owner=""
		if [ -n "$owner" ] && [ "$owner" != "$me" ] && [ "$owner" != "0" ] &&
			[ "$(tree_reachability "$repo_root" "$owner")" = "guarded" ]; then
			echo "go-tooling-gate: PID $pid (uid $owner) is another account's buildflow — that uid cannot traverse into $repo_root (informational, not blocking)" >&2
			continue
		fi
		echo "go-tooling-gate: PID $pid matches 'buildflow' but its cwd is unreadable — assuming blocking (fail-closed)" >&2
		blocking="$blocking $pid"
		continue
	}
	case "$cwd" in
	"$repo_root" | "$repo_root"/*)
		blocking="$blocking $pid"
		;;
	*)
		other="$other $pid:$cwd"
		;;
	esac
done

if [ -n "$other" ]; then
	echo "go-tooling-gate: buildflow in OTHER repos (informational, not blocking):" >&2
	for entry in $other; do
		echo "  $entry" >&2
	done
fi

if [ -z "$blocking" ]; then
	echo "go-tooling-gate: clear — no buildflow run rooted in $repo_root" >&2
	exit 0
fi

echo "::error::go-tooling-gate: buildflow run is ACTIVE in this repository — Go tooling would read/write torn go.mod and *_templ.go state" >&2
for pid in $blocking; do
	ps -p "$pid" -o pid=,etime=,args= 2>/dev/null | cut -c1-160 >&2 ||
		echo "  $pid (exited during reporting)" >&2
done
echo "Wait for the run to finish ('buildflow history' shows state) or do collision-light work meanwhile. Docs, scripts, and git reads are safe; nothing that execs go/golangci-lint/templ is." >&2
exit 1
