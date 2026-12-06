{
  description = "go-health-dashboard — browser-friendly health dashboard for go-health";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    flake-parts = {
      url = "github:hercules-ci/flake-parts";
      inputs.nixpkgs-lib.follows = "nixpkgs";
    };
    treefmt-nix = {
      url = "github:numtide/treefmt-nix";
      inputs.nixpkgs.follows = "nixpkgs";
    };
  };

  outputs =
    inputs@{
      self,
      flake-parts,
      treefmt-nix,
      ...
    }:
    flake-parts.lib.mkFlake { inherit inputs; } {
      # Inline systems: nixpkgs 26.11 dropped x86_64-darwin, which github:nix-systems/default still lists.
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
      ];

      # Deployment contract for the hub — generic unit + options; hosts
      # layer site specifics (reverse proxy, port registries, drift sweeps).
      # See nix/nixos-module.nix.
      #
      # The package default is injected HERE, not in the module file, and
      # capture-at-definition makes it THIS flake's hub package: a consumer
      # importing `inputs.go-health-dashboard.nixosModules.default` gets
      # go-health-dashboard's build, not their own, so the documented usage
      # (enable + remotes) evaluates without naming a package. Found by the
      # 2026-11-12 boot-smoke: without it, eval dies on "option
      # services.health-dashboard.package accessed but has no value".
      flake.nixosModules.default =
        { pkgs, ... }:
        {
          imports = [ (import ./nix/nixos-module.nix) ];
          services.health-dashboard.package = self.packages.${pkgs.system}.default;
        };

      imports = [
        treefmt-nix.flakeModule
      ];

      perSystem =
        { config, pkgs, ... }:
        let
          inherit (pkgs) lib;
          # Must satisfy go.mod's floor — bump both in the same change.
          goPkg = pkgs.go_1_27;

          # Go-tooling gate as a store artifact: every app below and the
          # templ wrapper prepend it, so `nix run .#test` (and friends)
          # refuse to start while a buildflow run is active in this repo —
          # its steps mutate go.mod and *_templ.go mid-flight, and the
          # attention-enforced version of that rule failed twice in two
          # consecutive sessions (2026-11-04/05).
          goToolingGate = pkgs.writeShellApplication {
            name = "go-tooling-gate";
            runtimeInputs = [
              pkgs.coreutils
              pkgs.procps
              pkgs.git
            ];
            text = builtins.readFile ./scripts/go-tooling-gate.sh;
          };

          mkApp =
            name: description: runtimeInputs: text:
            let
              script = pkgs.writeShellApplication {
                inherit name runtimeInputs;
                # Gate first: writeShellApplication enables errexit, so a
                # repo-local buildflow run aborts the app before any Go
                # tooling spawns.
                text = ''
                  ${lib.getExe goToolingGate}
                  ${text}
                '';
              };
            in
            {
              type = "app";
              program = lib.getExe script;
              meta.description = description;
            };

          # Bare `templ` inside the devShell proxies to `go tool templ`, so
          # the sanctioned invocation (go.mod's tool directive pin) is also
          # the lazy one. The stale system binary (/run/current-system
          # v0.3.1020 vs the pin) shadows PATH otherwise and re-regresses
          # the tree on every bare run (2026-10-25 skew incident).
          templWrapper = pkgs.writeShellApplication {
            name = "templ";
            runtimeInputs = [
              goPkg
              pkgs.coreutils
              pkgs.procps
              pkgs.git
            ];
            text = ''
              ${lib.getExe goToolingGate}
              exec go tool templ "$@"
            '';
          };
          # The test apps stream `go test -json`, print it as plain text and
          # end with a browser-suite verdict derived from the test events
          # themselves. Per-test SKIP lines scroll by and a green run says
          # nothing about whether the browser tests executed; they are the
          # only runtime proof for CSP, a11y and SDK behavior. Inside a
          # bare `nix run` no browser is configured and the suite skips —
          # the verdict says so from what ran, not from a config guess (the
          # 2026-11-12 version read GO_HEALTH_DASHBOARD_CHROME, which is
          # set but unusable on a broken host).
          mkTestApp =
            name: description: extraArgs:
            mkApp name description
              [
                goPkg
                pkgs.jq
                pkgs.coreutils
              ]
              ''
                go tool templ generate
                log=$(mktemp -d)
                trap 'rm -rf "$log"' EXIT
                rc=0
                GOEXPERIMENT=jsonv2 go test -json ./... -count=1 ${extraArgs} "$@" \
                | tee "$log/tests.json" \
                | jq -r 'select(.Action == "output" or .Action == "build-output") | .Output' || rc=$?

                browser_tests() {
                jq -r --arg action "$1" \
                'select(.Action == $action and ((.Test // "") | test("^TestBrowser")) and ((.Test // "") | contains("/") | not)) | .Test' \
                "$log/tests.json" | sort -u
                }

                ran=$(browser_tests pass | wc -l)
                skipped=$(browser_tests skip | wc -l)
                total=$((ran + skipped))

                if [ "$total" -eq 0 ]; then
                echo ">>> browser suite: NO TESTS MATCHED TestBrowser* — the verdict rule in flake.nix is stale"
                elif [ "$skipped" -eq 0 ]; then
                echo ">>> browser suite: RAN — all $total browser tests executed"
                else
                reason=$(jq -r --arg test "$(browser_tests skip | head -1)" \
                'select(.Action == "output" and (.Test // "") == $test) | .Output' "$log/tests.json" \
                | head -1 | sed -E 's/^[^:]+:[0-9]+: //')
                echo ">>> browser suite: SKIPPED $skipped of $total browser tests — first reason: $reason"
                if [ "$ran" -eq 0 ]; then
                echo ">>>   (a bare 'nix run' configures no browser; run 'nix develop -c nix run .#${name}' to execute the suite)"
                fi
                fi

                exit "$rc"
              '';

        in
        {
          treefmt = {
            projectRootFile = "go.mod";
            programs = {
              gofumpt = {
                enable = true;
                excludes = [ "*_templ.go" ];
              };
              goimports = {
                enable = true;
                excludes = [ "*_templ.go" ];
                # goimports execs `go list`, and nixpkgs' gotools wrapper
                # appends ITS build go (1.26.x) to PATH — older than
                # go.mod's 1.27 floor, so GOTOOLCHAIN=auto attempts a
                # toolchain download that can never succeed inside the
                # network-less treefmt sandbox (checks.format failed
                # deterministically on CI and locally). Prefix the same
                # go_1_27 the rest of the flake builds with, ahead of the
                # built-in 1.26.x, so no toolchain switch is ever needed.
                package = pkgs.symlinkJoin {
                  name = "goimports-with-go-1_27";
                  paths = [ pkgs.gotools ];
                  nativeBuildInputs = [ pkgs.makeWrapper ];
                  postBuild = ''
                    wrapProgram "$out/bin/goimports" --prefix PATH : ${lib.makeBinPath [ goPkg ]}
                  '';
                };
              };
              golines = {
                enable = true;
                excludes = [ "*_templ.go" ];
              };
              nixfmt.enable = true;
            };
          };

          checks.format = config.treefmt.build.check self;

          packages = rec {
            health-hub = (pkgs.buildGoModule.override { go = pkgs.go_1_27; }) {
              pname = "health-hub";
              version = self.shortRev or self.dirtyShortRev or "dev";
              src = self;
              subPackages = [ "cmd/health-hub" ];

              # go-sse uses encoding/json/v2, which only the jsonv2
              # experiment exposes.
              env.GOEXPERIMENT = "jsonv2";

              # view_templ.go is generated from view.templ; fresh checkouts
              # (and the flake source) may not carry it. The generator comes
              # from go.mod's tool directive, so its version can never
              # diverge from the one the committed output was generated with.
              preBuild = ''
                go tool templ generate
              '';

              ldflags = [
                "-s"
                "-w"
                "-X github.com/larsartmann/go-health-dashboard/pkg/version.injected=${self.shortRev or "dev"}"
              ];

              vendorHash = "sha256-Wymm73oLGEHaNqHy/XqrzSp/UOAAtyCzyFxrvkvWyGM=";

              # Brand asset pass-through for deployments: SystemNix's
              # PapDashboard tile pack copies
              # <package>.brandAssets/go-health-dashboard.svg into
              # PAP_ICONS_DIR so the services tab shows this project's own
              # mark instead of a borrowed pack glyph (beszel.png until
              # 2026-11-29). Rides the SAME flake rev as the deployed hub
              # binary, so tile logo and binary identity cannot drift. Must
              # stay byte-identical with the embedded package-root
              # favicon.svg (TestBrandAssetsSync enforces it).
              passthru.brandAssets = ./assets/logo;

              meta = {
                description = "Federation hub serving a real-time health dashboard over N remote go-health instances";
                homepage = "https://github.com/larsartmann/go-health-dashboard";
                license = lib.licenses.mit;
                maintainers = [
                  {
                    name = "Lars Artmann";
                    github = "larsartmann";
                  }
                ];
                platforms = lib.platforms.unix;
                mainProgram = "health-hub";
              };
            };

            default = health-hub;
          };

          devShells.default = pkgs.mkShell {
            packages = [
              goPkg
              templWrapper
              pkgs.golangci-lint
              pkgs.gofumpt
              pkgs.golines
              pkgs.gopls
              pkgs.gotools
              pkgs.govulncheck
              pkgs.gosec
              pkgs.shellcheck
              # tailwindcss_4: the same pinned binary `nix run .#css` uses, so `nix develop -c bash scripts/build-css.sh` reproduces the committed stylesheet byte for byte (a host tailwindcss of another version emits differently ordered CSS).
              pkgs.tailwindcss_4
              # shfmt: scripts/check-shell.sh enforces the style BuildFlow's
              # shell format lane writes (pre-push gate 13).
              pkgs.shfmt
              pkgs.actionlint
              pkgs.markdownlint-cli
              pkgs.trash-cli
              pkgs.chromium
              # getfacl/setfacl: scripts/go-tooling-gate.sh reachability + its tests
              pkgs.acl
            ];

            GOWORK = "off";
            GOEXPERIMENT = "jsonv2";
            GO_HEALTH_DASHBOARD_CHROME = "${pkgs.chromium}/bin/chromium";

            shellHook = ''
              # Banner on stderr: scripts parse `nix develop -c <tool>` stdout.
              echo "go-health-dashboard dev shell — $(go version)" >&2
              echo "GOEXPERIMENT=$GOEXPERIMENT (required for go-sse dependency)" >&2
              echo "GOWORK=off (ignore parent workspace)" >&2
              echo "GO_HEALTH_DASHBOARD_CHROME=$GO_HEALTH_DASHBOARD_CHROME (browser suite)" >&2
              echo "templ is proxied to 'go tool templ' (go.mod pin) — bare invocations are safe here" >&2
              # Mechanical no-Go-during-buildflow rule for bare `go ...
              # invocations (scripts/go-tooling-gate.sh). Defined after the
              # banner so the banner's own `go version` stays ungated;
              # stdout stays clean because the gate writes to stderr.
              go() {
                local gate
                gate="$({ git rev-parse --show-toplevel 2>/dev/null || pwd; })/scripts/go-tooling-gate.sh"
                if [ -f "$gate" ]; then
                  bash "$gate" || return 1
                else
                  echo "go-tooling-gate: gate script not found — running ungated" >&2
                fi
                command go "$@"
              }
            '';
          };

          apps = {
            generate = mkApp "generate" "Regenerate templ output and tidy go.mod" [ goPkg ] ''
              go tool templ generate
              go mod tidy
            '';

            test = mkTestApp "test" "Regenerate templ output and run the full test suite" "";

            test-race = mkTestApp "test-race" "Run the test suite under the race detector" "-race";

            build = mkApp "build" "Regenerate templ output and compile all packages" [ goPkg ] ''
              go tool templ generate
              GOEXPERIMENT=jsonv2 go build ./...
            '';

            # Rebuilds the embedded Tailwind stylesheet the library serves
            # at Routes.CSS. The script scans the templ-components packages
            # this repo imports: inside the store there is no Go module cache,
            # so the package sources come from the flake's own vendored module
            # tree (the same pinned versions the binary is built against).
            css =
              mkApp "css" "Rebuild the embedded Tailwind stylesheet (assets/css/dashboard.css)"
                [ pkgs.tailwindcss_4 ]
                ''
                  TEMPL_COMPONENTS_DIR=${config.packages.health-hub.goModules}/github.com/larsartmann/templ-components bash scripts/build-css.sh
                '';

            vet = mkApp "vet" "Run go vet over all packages" [ goPkg ] ''
              GOEXPERIMENT=jsonv2 go vet ./...
            '';

            lint = mkApp "lint" "Run golangci-lint over all packages" [ goPkg pkgs.golangci-lint ] ''
              GOEXPERIMENT=jsonv2 golangci-lint run ./...
            '';

            coverage = mkApp "coverage" "Run the library test suite with a coverage report" [ goPkg ] ''
              # Scoped to the library package like CI's coverage floor; the
              # example carries no tests and would dilute the percentage.
              GOEXPERIMENT=jsonv2 go test . -coverprofile=coverage.out -covermode=atomic "$@"
              go tool cover -func=coverage.out
            '';

            vulncheck = mkApp "vulncheck" "Run govulncheck over all packages" [ goPkg pkgs.govulncheck ] ''
              GOEXPERIMENT=jsonv2 govulncheck ./...
            '';

            security = mkApp "security" "Run gosec over all packages" [ goPkg pkgs.gosec ] ''
              GOEXPERIMENT=jsonv2 gosec ./...
            '';

            example = mkApp "example" "Run the example demo server" [ goPkg ] ''
              go tool templ generate
              GOEXPERIMENT=jsonv2 go run ./example "$@"
            '';

            clean =
              mkApp "clean" "Remove coverage output and clear the Go test cache" [ goPkg pkgs.trash-cli ]
                ''
                  trash-put coverage.out 2>/dev/null || true
                  go clean -testcache
                '';
          };
        };
    };
}
