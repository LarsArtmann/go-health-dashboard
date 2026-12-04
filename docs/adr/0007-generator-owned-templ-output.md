# ADR-0007: Generated templ Files Are Generator-Owned

**Date:** decided 2026-12-04
**Status:** Accepted (pinned by the flake's `checks.format` and the CI
Hygiene drift check)
**Covers:** the "raw templ output vs committed output" incident class
(2026-11-24 twice, 2026-12-03, 2026-12-04)

## Context

`go tool templ generate` writes Go that gofumpt and goimports rewrite:
`var templ_x_Var77 = []any{...}` becomes `templ_x_Var77 := []any{...}`,
adjacent `const` lines are merged into one block, and the generator's
separate import statements are regrouped. Until 2026-12-04 the committed
shape was the post-`nix fmt` form, so the canonical order was "generate,
then fmt". That made every regeneration a dirty tree until a second,
separate command ran.

Regeneration is not a rare, deliberate act here. It happens in at least
five places, none of which run `nix fmt` afterwards:

- BuildFlow's `templ-generate` step (owner decision 2026-11-24: BuildFlow
  owns regeneration)
- the flake apps `nix run .#build`, `.#test` and `.#generate`
- the templ language server, on every `.templ` save
- the health-hub FOD `preBuild`
- five CI workflow steps

An auto-commit daemon snapshots the working tree every few minutes. It
therefore kept committing the raw window, and each such commit redded the
CI Hygiene job ("go tool templ generate + nix fmt produced diffs"):
`6bffd1a` and `dc85129` (2026-11-24), `242f0b3` (2026-12-03), `7f46dd7`
(2026-12-04). The mirror failure hit the other direction: BuildFlow's
`nix-build` step ingested the raw tree and the treefmt check derivation
failed (2026-11-24, 2026-12-04), although nothing in the repository was
actually wrong.

Four red master runs in ten days, each needing a manual recovery cycle,
and a red master blocks tagging.

## Decision

`*_templ.go` files are generator-owned.

1. The committed shape of every `*_templ.go` file is exactly what
   `go tool templ generate` writes. Nothing post-processes them.
2. The flake's treefmt programs (gofumpt, goimports, golines) exclude
   `*_templ.go`. `.golangci.yml` already excluded them from linters and
   formatters.
3. `nix fmt` has no ordering relationship with `templ generate` any
   more. It still formats hand-written Go and Nix.

## Alternatives Rejected

- **Keep "generate, then fmt" and rely on discipline.** This is the status
  quo that failed four times. It fails by construction as long as a commit
  daemon coexists with tools that regenerate without formatting.
- **A self-formatting generate wrapper script.** It can cover in-repo entry
  points, but not BuildFlow's own step, the language server, or the FOD
  `preBuild`.
- **A git `clean` filter on `*_templ.go`.** It needs per-clone git config
  and gofumpt on the committer's PATH. A required filter would block every
  daemon commit from an environment that lacks the tool.
- **Only fix the step order upstream in BuildFlow.** Still worth doing for
  the fleet, but it cannot cover the language server or the flake apps,
  so the incident class would survive in this repository.

## Consequences

- `go tool templ generate` is idempotent on a clean tree. Every
  regeneration source now leaves the tree byte-identical, so there is no
  raw window for the daemon to capture.
- The CI Hygiene drift check is unchanged in shape (regenerate, `nix fmt`,
  fail on any diff) and still catches stale generated output and a stale
  generator stamp. `nix fmt` is now a no-op for generated files.
- Generated files are not gofumpt-formatted. Nobody reads or reviews them,
  no linter runs on them, and their content is fully determined by the
  `.templ` sources plus the generator pinned in `go.mod`.
- The templ stamp guard (`scripts/check-templ-stamps.sh`) is unaffected:
  provenance still comes from the `// templ: version:` stamp.
- New generated files are covered automatically by the `*_templ.go` glob.
- One-time cost: a single mechanical diff over the two generated files
  (~50 lines) and this documentation update.

## Verification

```bash
go tool templ generate ./...   # tree stays clean on a committed checkout
nix fmt                        # reports 0 changed for *_templ.go
nix build .#checks.x86_64-linux.format --no-link
bash scripts/check-templ-stamps.sh
```
