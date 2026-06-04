---
type: source
title: "Plugin-based sandbox architecture designed for xor"
slug: plugin-based-sandbox-architecture
status: insight
created: 2026-06-03
updated: 2026-06-03
category: architecture
---
# Plugin-based sandbox architecture designed for xor
Designed the plugin-based sandbox architecture for [[xor]] as Proposal 002. Key decisions:

1. **New extension type `SandboxProvider`** — Added to the extension system alongside tool/hook/command/render. Registers via the existing JSONL subprocess protocol with a `sandbox_provider` capability block during handshake.

2. **SandboxRouter** — A lightweight core component (no sandbox logic) that maintains a registry of providers and routes tool calls. Contains `ResolveProvider()`, `ExecSandboxed()`, `RegisterProvider()`.

3. **Profile schema change** — `sandbox` is no longer a top-level struct with `mode`/`defaultImage`/`network`. Now: `sandbox.provider` (extension name) + `sandbox.config` (provider-specific, schema from extension).

4. **"local" default provider** — Ships as a bundled extension (~2MB). Runs `os/exec.Command()` directly. No container/gViso dependencies. Universal fallback.

5. **Migration path** — 5 phases: (0) core types, (1) local provider, (2) router integration, (3) gVisor extraction to extension, (4) ship system update, (5) cleanup.

6. **Ship system** — Resolves `sandbox.provider` from profile, compiles that extension + any fallbacks, embeds via `//go:embed` in generated main.go. Old approach of embedding `runsc`/`rootfs` directly is removed.

Full design at `.ai/proposals/002-plugin-sandbox-architecture-design.md`.
*Category: architecture*
---
*Captured: 2026-06-03*
## Related
_Add links to related pages._