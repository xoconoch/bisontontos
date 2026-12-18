{
  description = "Entorno de desarrollo de Bisontontos (Go + SvelteKit)";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { nixpkgs, ... }:
    let
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "x86_64-darwin"
        "aarch64-darwin"
      ];
      forAllSystems = f: nixpkgs.lib.genAttrs systems (system: f nixpkgs.legacyPackages.${system});
    in
    {
      devShells = forAllSystems (pkgs: {
        default = pkgs.mkShell {
          packages = with pkgs; [
            go_1_27
            nodejs_24
            gopls
            govulncheck
            golangci-lint
            sqlite
            git
            curl
            gnumake
            jq
          ];

          shellHook = ''
            # go.mod exige Go 1.27.5; nixpkgs puede traer 1.27.4 y Go descarga
            # la toolchain exacta la primera vez (queda cacheada en GOPATH).
            export GOTOOLCHAIN=go1.27.5

            echo "Bisontontos dev shell"
            echo "  Go:      $(go version | awk '{print $3}')"
            echo "  Node:    $(node --version) / npm $(npm --version)"
            echo "  Tooling: gopls, govulncheck, golangci-lint, sqlite3"
          '';
        };
      });
    };
}
