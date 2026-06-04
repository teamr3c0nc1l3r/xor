---
type: source
title: "Xor profiles + ship architecture designed"
slug: xor-profiles-and-ship-architecture
status: insight
created: 2026-06-02
updated: 2026-06-02
category: architecture
---
# Xor profiles + ship architecture designed
Designed four interconnected subsystems for [[xor]] in LLM Week brainstorm 2026-06-02:

1. **[[xor-profiles]]** — Named, inheritable YAML profiles bundling sandbox config, tool setup, extensions, provider, and UI. Profile inheritance via `extends` with deep-merge semantics. Layered at runtime via `--profile a,b,c`. Ship mode bakes a profile as the default.

2. **[[xor-extension-system]]** — All-Go extension architecture. Extensions are compiled Go programs communicating via JSONL stdin/stdout (MCP-style protocol). Development mode: compile + subprocess with hot-reload on source change. Ship mode: embed compiled extensions in binary. SDK provides `api.Serve()`, `Context` with `Exec`, `ReadFile`, `Fetch`, `Log` capabilities.

3. **[[xor-ship-system]]** — `xor ship --profile <name> --target <os>/<arch>` command that generates a Go source tree with `//go:embed` directives for profile YAML, compiled extensions, runsc binary, and OCI rootfs, then compiles into a single self-contained binary.

4. **[[xor-sandbox-integration]]** — gVisor embedded via `//go:embed runsc` (~30MB). Uses `go-containerregistry` for OCI image pull/extract. Rootless runsc for user-mode operation. OCI bundle builder generates runtime spec. Per-platform fallback (disabled on macOS/Windows).

Key architectural decisions: extensions as subprocesses (not Go plugins) for cross-platform hot-reload; code generation approach for ship (not binary appending); dual-mode (development with hot-reload, ship with single binary).
*Category: architecture*
---
*Captured: 2026-06-02*
## Related
_Add links to related pages._