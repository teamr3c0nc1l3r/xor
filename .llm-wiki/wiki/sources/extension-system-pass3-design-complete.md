---
type: source
title: "Extension system: full Pass 3 design complete"
slug: extension-system-pass3-design-complete
status: insight
created: 2026-06-04
updated: 2026-06-04
category: architecture
---
# Extension system: full Pass 3 design complete
Completed the detailed Pass 3 implementation design for xor's extension system at `docs/extension-system-design.md`. The design covers:

- **Type system**: `ExtensionType` enum (tool/hook/command/render/sandbox), `ManagedExtension` with 3-goroutine lifecycle, `ExtensionManager` with DI-friendly functional options
- **Discovery**: Three-tier search (project → user → ship-embedded), compiled from Go source in dev mode, binary cache in `~/.xor/cache/extensions/`
- **JSONL protocol**: Full request/response schema with correlation IDs, error codes (JSON-RPC inspired), tool/hook registration via capabilities in initialize handshake
- **Client**: Thread-safe `Client` with `sync.Map` pending map, `Call()` blocks on response channel, `dispatch()` routes from stdout reader goroutine
- **SDK**: `xor-extension/sdk/` as a separate zero-dep workspace module exporting `Serve()`, `Extension`, `Tool`, `Hook`, `Command`, `Context`, and result types
- **Error isolation**: Subprocess crash → pipe close → health monitor detects → `alive.Store(false)` → tool calls time out → LLM sees error → agent continues
- **Ship mode**: `xor ship` compiles extensions and generates `embedded_extensions.go` with `//go:embed` directives
- **Hot reload**: fsnotify watcher per extension, context cancellation on reload, recompile + restart + re-register

Key architectural decisions: (1) SDK as separate module avoids dependency conflicts in extension go.mod files, (2) ToolRegistry must add `Unregister(name)` for clean reload support, (3) profile extension config passed during initialize handshake.
*Category: architecture*
---
*Captured: 2026-06-04*
## Related
_Add links to related pages._