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
          xor = pkgs.buildGoModule rec {
            pname = "xor";
            version = "0.1.0";
            src = ./xor;
            # Vendor directory is at xor-cli/vendor (generated with GOWORK=off)
            # We build from the xor-cli module within the workspace tree so
            # that replace directives (../xor-agent, ../xor-llm) resolve.
            modRoot = "xor-cli";
            vendorHash = "sha256-L3WQLhThOTDyzM0iQXxThxqS1I16K4gDuwJpvOKGsWY=";

            # Disable workspace mode so `go mod vendor` works on xor-cli alone
            env.GOWORK = "off";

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
            echo "[xor dev shell] go $(go version 2>/dev/null | grep -oP 'go\S+')"
            echo "  commands: xor, go build ./..., go test ./..."
          '';
        };
      }
    );
}
