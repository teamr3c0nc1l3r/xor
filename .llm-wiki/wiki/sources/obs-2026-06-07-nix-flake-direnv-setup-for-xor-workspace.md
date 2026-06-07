---
type: source
title: "Observation: Nix flake + direnv setup for xor workspace"
slug: obs-2026-06-07-nix-flake-direnv-setup-for-xor-workspace
status: observation
created: 2026-06-07
updated: 2026-06-07
relevance: high
observed_at: 2026-06-07T18:02:28.918Z
tags: ["nix", "direnv", "xor", "dev-env"]
source_context: "Setting up Nix flake and direnv config for the xor project"
---
# ⭐ Observation: Nix flake + direnv setup for xor workspace
Set up Nix flake (flake.nix) and direnv (.envrc) for the xor Go workspace project at /home/k/Git/Personal/caloric.

- Nix 2.34.7 installed via official installer (single-user mode on CachyOS)
- direnv 2.37.1 and nix-direnv 3.1.2 installed via nixpkgs
- flake.nix: nixpkgs 24.11 pin, buildGoModule for xor CLI (modRoot=xor-cli, env.GOWORK=off, vendorHash computed), devShell with Go/gopls/gotools/golangci-lint
- .envrc: nix-direnv integration with local path detection + GitHub fallback
- xor/.envrc: same for cd-ing directly into xor/
- .gitignore: .direnv/, result*
- direnv hook added to ~/.zshrc
- Remote push failed: origin git@github.com:k/caloric.git not accessible (SSH key is lilkren, not k). Commits are local on branch impl/phase-0-core-types.

Note: 'nix build .#xor' passes module vendoring step but TUI package has pre-existing compilation errors (undefined: Theme, DarkTheme, etc.) unrelated to the flake setup. The devShell (nix develop / direnv) works fine and provides Go + tools.
*Relevance: high*

*Context: Setting up Nix flake and direnv config for the xor project*

*Tags: nix direnv xor dev-env*
---
*Observed: 2026-06-07T18:02:28.918Z*