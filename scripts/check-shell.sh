#!/usr/bin/env bash
# Shell hygiene over every repo script: shellcheck for correctness and
# shfmt -d for style. CI's Hygiene job and pre-push gate 13 run this one
# script.
#
# The style half matters because BuildFlow's shell format lane rewrites
# every `**/*.sh` with `shfmt -w` (tab indent) whenever buildflow touches
# this repository: a script that is not shfmt-clean leaves the tree dirty
# after that run (2026-12-06: scripts/build-css.sh came back 2-space-indented
# from an edit and was reformatted under the operator's feet).
#
# Usage: bash scripts/check-shell.sh
# Both tools must be on PATH (the devShell ships them; CI installs them).
set -uo pipefail

cd "$(dirname "$0")/.." || exit 1

missing=""
command -v shellcheck >/dev/null 2>&1 || missing="$missing shellcheck"
command -v shfmt >/dev/null 2>&1 || missing="$missing shfmt"
if [ -n "$missing" ]; then
	echo "::error::check-shell.sh needs these tools on PATH:$missing — run inside 'nix develop'"
	exit 2
fi

rc=0
count=0
for script in scripts/*.sh; do
	count=$((count + 1))
	shellcheck -x "$script" || rc=1
	shfmt -d "$script" || rc=1
done

if [ "$rc" -ne 0 ]; then
	echo "shell hygiene: FAILED (shellcheck or shfmt findings above; fix style with 'shfmt -w <script>')"
	exit 1
fi

echo "shell hygiene: all green (shellcheck + shfmt over $count scripts)"
