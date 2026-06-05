---
type: source
title: "Observation: Bubble Tea TUI implemented for xor-cli"
slug: obs-2026-06-05-bubble-tea-tui-implemented-for-xor-cli
status: observation
created: 2026-06-05
updated: 2026-06-05
relevance: high
observed_at: 2026-06-05T01:43:52.712Z
tags: ["tui", "bubble-tea", "xor-cli", "implementation"]
source_context: "Implementing Bubble Tea TUI based on design review findings"
---
# ⭐ Observation: Bubble Tea TUI implemented for xor-cli
Complete Bubble Tea TUI implementation for xor-cli with 6 Go files (1550+ lines):
- tui/model.go (595 lines): Types (Mode, StreamMsg, ToolBox, ConversationEntry, EditorModel, FooterModel, Styles), Model struct, NewModel, helpers (AddUserEntry, StartAssistantEntry, StopStreaming, buildViewportContent, renderEntry), styles (NewStyles using lipgloss AdaptiveColor), startPrompt (synchronous stream setup per design review), glamour rendering per-entry with fallback to plain text
- tui/bridge.go (176 lines): AgentBridge wrapping xoragent.Agent, RunPrompt goroutine using PromptStream, StreamMsg channel bridge, tool call extraction, message sync via AppendMessages
- tui/update.go (453 lines): Update loop handling WindowSizeMsg, KeyMsg, spinner.TickMsg, StreamMsg. Key bindings via bubbles/key. Double Ctrl+C quit, Esc abort streaming, Up/Down history, PgUp/PgDn scroll, Ctrl+O toggle tools. Stream state machine with delta/thinking_delta/tool_call/usage/done/error event types
- tui/view.go (170 lines): View with welcome screen, main area, footer (model|tokens|thinking|cwd), spinner during streaming, separator line, editor
- tui/toolbox.go (99 lines): Collapsible tool boxes with status icons (⚡pending, ⟳running, ✓success, ✗error), bordered with colored status indicators
- tui/app.go (57 lines): Run entry point, tea.NewProgram with AltScreen

Modified files:
- xor-agent/agent.go: Added AppendMessages method for TUI bridge sync
- xor-cli/flags.go: Added Mode/ModeSet fields, --mode flag (auto/tui/prompt)
- xor-cli/main.go: Refactored for mode dispatch, TUI automatically launches when no -p flag given
- xor-cli/go.mod: Added bubbletea v1.1.0, bubbles v0.20.0, lipgloss v1.0.0, glamour v0.8.0

Key design decisions:
- Synchronous startPrompt in Update (no nested cmd closure - fixes Bug #1)
- Double Ctrl+C quit tracking in Model (no ForceQuit binding - fixes Bug #2)
- no abortChan race (channel created in startPrompt before goroutine launch - fixes Bug #3)
- Agent messages synced back via AppendMessages (fixes Bug #5)
- Plain text during streaming, glamour on completion (fixes Bug #8)
- No mutex in Model struct (Bubble Tea single-goroutine model - fixes vet warnings)
*Relevance: high*

*Context: Implementing Bubble Tea TUI based on design review findings*

*Tags: tui bubble-tea xor-cli implementation*
---
*Observed: 2026-06-05T01:43:52.712Z*