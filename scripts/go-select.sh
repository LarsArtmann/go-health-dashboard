#!/usr/bin/env bash
# shellcheck shell=bash
# Go toolchain selection for repo scripts: source this file, then run Go
# through "${GO[@]}".
#
#   source scripts/go-select.sh
#   "${GO[@]}" list -m all
#
# The ambient PATH go is not guaranteed to load this module: it may predate
# go.mod's floor (with GOTOOLCHAIN=local it dies on a misleading "go:
# updates to go.mod needed"), and a parent go.work shadows the module unless
# GOWORK=off is set. The probe loads a dependency exactly the way the scripts
# need it — workspace off, the jsonv2 experiment go-sse requires — and the
# flake devShell's go answers when the ambient one cannot. Every Go-invoking
# script shares this one selection, so the "right toolchain" rule lives in
# one file instead of in each script's header.
#
# The devShell sets GOWORK and GOEXPERIMENT itself; the ambient branch pins
# both for the same reason.

go_select() {
	if GOWORK=off GOEXPERIMENT=jsonv2 go list -m github.com/larsartmann/go-health >/dev/null 2>&1; then
		GO=(env GOWORK=off GOEXPERIMENT=jsonv2 go)
	else
		# GO is the array every caller expands ("${GO[@]}").
		# shellcheck disable=SC2034
		GO=(nix develop -c go)
	fi
}

go_select
