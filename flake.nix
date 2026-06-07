{
  description = "xor — AI coding agent framework (Go workspace)";

  inputs = {
    nixpkgs.url = "github:nixos/nixpkgs/nixos-24.11";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs =
    {
      self,
      nixpkgs,
      flake-utils,
      ...
    }:
    flake-utils.lib.eachDefaultSystem (
      system:
      let
        pkgs = nixpkgs.legacyPackages.${system};
      in
      {
        # Build the xor CLI binary from the Go workspace
        packages = {
          xor = pkgs.stdenv.mkDerivation {
            pname = "xor";
            version = "0.1.0";
            src = ./xor;
            nativeBuildInputs = with pkgs; [ go ];

            buildPhase = ''
              runHook preBuild
              go build -o xor -trimpath -ldflags="-s -w" ./xor-cli
              runHook postBuild
            '';

            installPhase = ''
              runHook preInstall
              mkdir -p $out/bin
              install -m755 xor $out/bin/xor
              runHook postInstall
            '';

            meta = with pkgs.lib; {
              description = "AI coding agent framework written in Go";
              homepage = "https://github.com/earendil-works/xor";
              platforms = platforms.linux ++ platforms.darwin;
            };
          };

          default = self.packages.${system}.xor;
        };

        # Development shell with Go tools for working on xor
        devShells.default = pkgs.mkShell {
          packages = with pkgs; [
            go
            gopls
            gotools
            go-tools
            golangci-lint
            gnumake
          ];

          shellHook = ''
            echo ''
            echo '  ╭──────────────────────────────────────╮'
            echo '  │  xor dev shell                        │'
            echo '  │                                      │'
            echo '  │  Commands:                           │'
            echo '  │    xor            — run the CLI      │'
            echo '  │    go build ./... — build all        │'
            echo '  │    go test ./...  — test all         │'
            echo '  │                                      │'
            printf '  │  Go %-33s │\n' "$(go version | grep -oP 'go\S+')"
            echo '  ╰──────────────────────────────────────╯'
            echo ''
          '';
        };
      }
    );
}
