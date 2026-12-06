#!/usr/bin/env bash
#
# Regenerates assets/css/dashboard.css, the precompiled Tailwind v4
# stylesheet the library embeds for its zero-config page. Run it after any
# change to class names in *.templ, in the Go files that compose class
# strings (status.go, page_scripts.templ), or after a templ-components bump.
#
#   nix develop -c bash scripts/build-css.sh
#
# Sources scanned: the repo-root *.templ and *.go (non-test) files, plus the
# templ-components packages this repo imports. Both build paths (the flake
# app `nix run .#css` and `nix develop -c bash scripts/build-css.sh`) run
# this script with the same pinned tailwindcss_4 from the flake, so the
# output matches the committed stylesheet byte for byte; the paths differ
# only in where the templ-components sources come from (flake app: a
# vendor-style copy of github.com/larsartmann/templ-components/<package>
# under TEMPL_COMPONENTS_DIR, since the store has no module cache; devShell:
# the Go module cache via go list).
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
input="$root/assets/css/dashboard.in.css"
output="$root/assets/css/dashboard.css"

if ! command -v tailwindcss >/dev/null 2>&1; then
	echo "build-css: tailwindcss not on PATH (both paths supply the flake's pinned tailwindcss_4: nix run .#css or nix develop -c bash scripts/build-css.sh)" >&2
	exit 1
fi

# templ-components packages whose class strings reach the rendered page:
# the packages this repo imports under templ-components/. Keep in sync with
# the imports in *.templ and status.go.
tc_packages=(layout display feedback icons utils datastar)

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
sources="$work/sources.css"

{
	cat "$input"
	echo "@source \"$root/*.templ\";"
	echo "@source \"$root/*.go\";"
	echo "@source not \"$root/*_test.go\";"
	echo "@source not \"$root/*_templ.go\";"

	for pkg in "${tc_packages[@]}"; do
		if [[ -n "${TEMPL_COMPONENTS_DIR:-}" ]]; then
			dir="$TEMPL_COMPONENTS_DIR/$pkg"
		else
			dir=$(go list -f '{{.Dir}}' "github.com/larsartmann/templ-components/$pkg")
		fi
		if [[ ! -d "$dir" ]]; then
			echo "build-css: package directory not found for $pkg: $dir" >&2
			exit 1
		fi
		echo "@source \"$dir\";"
		echo "@source not \"$dir/*_test.go\";"
		echo "@source not \"$dir/testdata\";"
	done
} >"$sources"

tailwindcss --cwd "$root" -i "$sources" -o "$output" --minify

echo "build-css: wrote $output ($(wc -c <"$output") bytes)"
