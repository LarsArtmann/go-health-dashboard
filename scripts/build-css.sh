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
# templ-components packages this repo imports. The package directories are
# resolved from the Go module cache; a flake app (which has no module cache)
# points TEMPL_COMPONENTS_DIR at a vendor-style copy of
# github.com/larsartmann/templ-components/<package> instead.
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
input="$root/assets/css/dashboard.in.css"
output="$root/assets/css/dashboard.css"

if ! command -v tailwindcss >/dev/null 2>&1; then
  echo "build-css: tailwindcss not on PATH (flake: nix run .#css; devShell: use the system binary)" >&2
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
