---
type: concept
status: draft
created: 2026-06-03
layer: agent
parent: xor-agent
supersedes: xor-sandbox-integration
references:
  - xor-plugin-sandbox-provider
  - xor-default-plugins
  - xor-extension-system
  - xor-profiles
  - xor-ship-system
---

# xor-agent: Plugin-Based Sandbox Architecture

**Layer:** [[xor-agent]] (Agent Framework)
**Source:** Proposal 002 — Plugin-Based Sandbox Architecture

The plugin-based sandbox architecture replaces the embedded gVisor sandbox with an extension-based approach. Sandbox providers are registered as `SandboxProvider` type extensions communicating via subprocess JSONL.

## Key Concepts

### SandboxProvider Extension Type
A new extension type (`TypeSandboxProvider`) alongside tool/hook/command/render. Registers capabilities during handshake:
- `name`, `version`, `methods` (e.g., `sandbox/exec`, `sandbox/create`)
- `features`: isolation level, supported OS/arch, network modes, resource limits
- `config_schema`: JSON Schema for provider-specific configuration from the profile

### SandboxRouter
A lightweight core component with no sandbox logic. Responsibilities:
- Maintains registry of connected `SandboxProviderClient` instances
- Resolves active provider from profile (`sandbox.provider` field)
- Routes tool calls via `ExecSandboxed()` → translates to `sandbox/exec` JSONL calls
- Supports per-tool provider override (e.g., bash in gvisor, npm in docker)
- Handles fallback logic (`auto` provider selection, crash recovery)

### Profile Schema Change
Old (`sandbox.mode`/`sandbox.defaultImage`/`sandbox.network`) → new (`sandbox.provider`/`sandbox.config`).

### Bundled Providers

| Provider | Isolation | Binary Size | Platforms |
|----------|-----------|-------------|-----------|
| `local` | Process | ~2 MB | linux/darwin/windows |
| `gvisor` | OS-level (runsc) | ~37 MB | linux only |
| `docker` | OS-level (Docker) | ~8 MB | linux/darwin |

## Migration

5-phase migration from embedded sandbox to plugin-based:
1. Foundation types (SandboxRouter, SandboxProviderClient)
2. Local provider implementation
3. Router integration into tool execution path
4. gVisor extraction into extension
5. Ship system update + cleanup

## References
- [[xor-plugin-sandbox-provider]] — Sandbox provider extension interface, profile schema, and tool routing
- [[xor-default-plugins]] — Bundled plugins including sandbox-local provider
- [[xor-extension-system]] — Extension framework and subprocess protocol
- [[xor-profiles]] — Profile system with sandbox provider selection
- [[xor-ship-system]] — Ship pipeline for extension bundling
- [[xor-sandbox-integration]] — Legacy embedded gVisor design (retained as reference)
