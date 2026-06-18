# Plan 007: Terminal UI Improvements (design doc — SUPERSEDED)

**Priority:** P2 (foundation for interactive quality-of-life)
**Effort:** XL (multiple subsystems)
**Branch:** `impl/tui-improvements`
**Status:** SUPERSEDED — kept as a design reference

> **Implementation plans:** This design doc was refined on 2026-06-17
> into five focused, executable plans. **Do not implement 007
> directly** — read this file for context (the Pi reference table and
> the phased breakdown) and then execute the implementation plans
> below:
>
> - **008** — Fix streaming timer bugs in bridge.go
> - **009** — Plumb thinking config end-to-end (Agent → provider → TUI)
> - **010** — Wire skills/extensions/prompts/context loaders
> - **011** — Display loaded resources on startup (welcome screen)
> - **012** — Add thinking-level control (Ctrl+Shift+T cycles level)
>
> See `plans/README.md` for the dependency graph and recommended
> execution order. The 27-finding audit referenced below is at
> `/tmp/xor-audit/dir-tui-survey.md` (commit `e0fa079`).

---

## Why This Matters

The current xor TUI works — streaming, tool boxes, themes — but it feels
spartan compared to Pi's terminal UX. The goal is parity on the visual
experience: startup splash, responsive loading indicators, rich status
display, and polished conversation rendering.

Pi's TUI is a bespoke TypeScript framework (`@earendil-works/pi-tui`).
xor uses Bubble Tea (`charmbracelet/bubbletea`), a mature Go framework.
The features we need map cleanly onto Bubble Tea patterns — no
framework migration required.

---

## Current State

`xor/xor-cli/tui/` — Bubble Tea TUI, ~1500 lines across 10 files:

| File | What it does | Quality |
|------|-------------|---------|
| `app.go` | Entry point, tea.NewProgram | Good — clean options struct |
| `model.go` | Main model, ~500 lines | God object — carries everything |
| `view.go` | View rendering, welcome screen | Basic — minimal layout |
| `update.go` | Update loop, key handling, stream handling | Functional — adequate |
| `bridge.go` | Agent bridge goroutine for streaming | Good — has abort channel |
| `thinking.go` | Thinking block rendering | Basic — collapsible, level detection |
| `toolbox.go` | Tool box rendering | Basic — collapsible, color-coded |
| `diff.go` | Diff highlighting for tool output | Minimal — 3-line regex |
| `theme.go` | JSON theme system + hot reload | Good — file polling, light/dark |
| `message_queue.go` | Queue for RPC | Not TUI-related |

Current gaps:
- No startup splash (shows a bare welcome screen)
- No loading spinner during streaming (just a footer text)
- No thinking indicator during model reasoning
- No status bar for transient messages
- No rich tool rendering (text-only tool boxes)
- No assistant message markdown rendering (glamour only on completion)
- Footer is minimal (model name, tokens, cwd)
- No session cost / token breakdown display
- No keyboard shortcut hints beyond welcome screen
- No inline diff rendering in tool output
- No abort/error display beyond an error entry

---

## Pi Reference Features

Based on analysis of `@earendil-works/pi-coding-agent` and `@earendil-works/pi-tui`:

### 1. Startup Splash (`interactive-mode.js`)

```
╔══════════════════════════════════════════════════════╗
║  xor v0.1.0                                         ║
║  (compact help — expandable)                        ║
║                                                      ║
║  [Context]                                           ║
║    AGENTS.md                                         ║
║  [Skills]                                            ║
║    xor-tmux-test, improving-llm-providers            ║
║  [Extensions]                                        ║
║    my-extension                                      ║
║  [Themes]                                            ║
║    default                                           ║
╚══════════════════════════════════════════════════════╝
```

- Expandable section with compact view (comma-separated) and expanded
  view (full paths with scope grouping)
- Double-tap a keybinding to expand/collapse all sections
- Shows context files, skills, prompt templates, extensions, themes
- Diagnostics section for warnings/errors

### 2. Working Indicator & Thinking States

- Animated spinner in status bar during streaming (via `Loader` component)
- Customizable working indicator frames (extensions can change)
- Status container above editor for transient messages like:
  - "Auto-compacting..." (with cancel hint)
  - "Retrying in 5s..." (with countdown)
  - "Operation aborted"
  - "Session compacted 3 times"

### 3. Thinking Level Display

- Footer shows model name + thinking level when model supports reasoning:
  - `model • thinking off` | `model • low` | `model • medium` | `model • high`
- Thinking blocks in assistant messages are collapsible with right
  indicator: `▶ 42 lines of thinking`
- Hidden thinking mode: shows "Thinking..." label instead of content
- Thinking content rendered in italic, muted color

### 4. Rich Footer

```
~/project (main) • session-name
↑12k ↓4k R8k W2k CH45.1% $0.042 45%/128k (auto)
extension-status-1 extension-status-2
                                          model • medium
```

- CWD with git branch and session name
- Token stats: ↑input ↓output RcacheRead WcacheWrite
- Cache hit rate percentage
- Cumulative cost (with "(sub)" indication for OAuth)
- Context usage % / contextWindow (color-coded: green <70%, yellow 70-90%, red >90%)
- Auto-compaction indicator
- Model name with provider and thinking level
- Extension statuses (sorted, sanitized)

### 5. Status Line System

- `showStatus(msg)` — displays a transient message in the pending
  messages container, automatically cleared on next action
- `showWarning(msg)` / `showError(msg)` — colored status messages
- Widgets above/below editor (settable by extensions)

### 6. Tool Execution Display

```
┌─ ⚡ read (path: "main.go") ──────────────────────────┐
│ package main                                          │
│ ...                                                    │
└────────────────────────────────────────────────────────┘
```
- Expandable per-tool box with status icons
- Pending → Running (spinner) → Success/Error transition
- Inline diff syntax highlighting (green for +, red for -, cyan for @@)
- Custom renderers for extension tools (renderCall/renderResult)
- Image rendering for tools that return images
- Arguments display (JSON formatted)

### 7. Assistant Message Rendering

- Markdown rendering via glamour (already in xor but only on completion)
- Thinking blocks: collapsible, italic, muted color
- Thinking label when collapsed: "Thinking..."
- Aborted state indicator
- Error state indicator
- OSC 133 terminal integration zones

---

## Implementation Plan

### Phase 1: Streaming & Status Foundation (S)

**Files:** `model.go`, `update.go`, `view.go`

1. **Add streaming spinner to status container**
   - Create a `statusContainer` in the model layout (between chat and footer)
   - Show animated spinner when `ModeStreaming` or `ModeToolExec`
   - Spinner style: Dot spinner from Bubble Tea (already imported), accent color

2. **Add status line API**
   - `SetStatus(text string)` — transient status shown in status container
   - Auto-clears on next user input
   - `SetWarning(text string)` / `SetError(text string)` — colored variants

3. **Add thinking indicator during stream**
   - Before first text delta arrives, show "xor is thinking..." with spinner
   - On first text delta, transition to showing text
   - On thinking delta, show thinking block (collapsible)

4. **Enhance footer with thinking level display**
   - When model supports thinking (`cfg.Thinking`), show thinking level
   - Format: "model • thinking: level" or "model • thinking off"

### Phase 2: Startup Splash & Resources Display (M)

**Files:** `model.go`, `view.go`, new `startup.go`

1. **Replace welcome screen with Pi-style startup header**
   - Show xor logo (bold accent), version, model name
   - Compact keybinding hints (collapsible to expanded view)
   - Loaded resources section:
     - Skills list
     - Extensions list
     - Prompt templates list
     - Context files list
     - Themes list

2. **Expandable sections**
   - Compact view: comma-separated names in dim color
   - Expanded view: full paths with scope grouping
   - Toggle with a keybinding (e.g., Ctrl+E)

3. **Resources display data plumbing**
   - Pass loaded skills/extensions/themes/prompts through RunOptions
   - Collect from main.go startup sequence

### Phase 3: Rich Footer & Status (M)

**Files:** `model.go`, `footer_model.go`, `view.go`

1. **Extract footer into proper FooterModel**
   - Get git branch (via `git rev-parse --abbrev-ref HEAD`)
   - Track session name
   - Track cumulative token stats (input, output, cache read/write)
   - Track cumulative cost
   - Track context usage %
   - Track cache hit rate

2. **Color-coded context usage**
   - Green: <70%
   - Yellow: 70-90%
   - Red: >90%

3. **Token formatting**
   - <1000: raw number
   - <10000: `X.Xk`
   - <1000000: `Xk`
   - Higher: `XM`

4. **Extension status support in footer**
   - `footer.SetExtensionStatus(key, text)` API

### Phase 4: Enhanced Tool & Message Rendering (L)

**Files:** `toolbox.go`, `thinking.go`, `diff.go`, new `assistant_message.go`

1. **Tool box status animation**
   - Visual state transition: pending (dim) → running (accent spinner) →
     success (green) / error (red)
   - Spinner per running tool

2. **Inline diff syntax highlighting enhancements**
   - Current: checks first 30 lines for +/-/@@ prefix
   - Enhance: apply to multi-file diffs, handle `--- a/` / `+++ b/` headers
   - Color: green for added, red for removed, cyan for hunk headers

3. **Assistant message component**
   - Extract assistant rendering into its own component
   - Markdown rendering via glamour (already done, but improve timing)
   - Thinking block extraction with proper collapsible UI
   - Aborted/error state overlays

4. **Inline image support for tools**
   - When a tool result contains base64 images, render them inline
   - Requires terminal support detection (Kitty, iTerm2, etc.)

### Phase 5: Polish & Edge Cases (S)

1. **Layout improvements**
   - Proper resize handling for all containers
   - Minimum editor height enforcement
   - Better welcome → first message transition

2. **Loading states**
   - Auto-compaction loader with cancel hint
   - Retry countdown display

3. **Session management UI**
   - Session picker on `--resume`
   - Session tree navigation

4. **Terminal integration**
   - OSC 133 zone markers for tmux/iTerm2 integration
   - Terminal title updates with session name + cwd

---

## Dependencies

- **None** — TUI improvements are self-contained in `xor/xor-cli/tui/`
- However, Phase 2 needs `RunOptions` to carry resource lists from
  `main.go` (skills, extensions, themes, prompts)

## Risks

- **God object growth**: `Model` is already ~500 lines. Each phase
  should extract new components into separate files to keep it
  manageable.
- **Bubble Tea compatibility**: Pi-tui's Markdown, Image, and SelectList
  components are not available. We implement equivalents using
  Bubble Tea's viewport + lipgloss + glamour (already imported).
- **Terminal image rendering**: Platform-specific. Defer to last phase.
- **Git branch polling**: Needs a watcher goroutine (but Pi uses a
  simple stateless provider, no polling).

## Testing Strategy

- Each component extracted into its own file can be unit-tested (e.g.,
  `thinking_test.go`, `footer_test.go`)
- Integration: `tea.NewProgram` smoke test (create, send WindowSizeMsg,
  verify no panic)
- Visual: screenshots via Bubble Tea's testing utilities if feasible

## Out of Scope

- Extension system UI integration (custom editors, footers, widgets) —
  deferred until the extension system (Phase 5) is wired up
- Session picker/tree navigation — deferred
- Terminal image rendering — deferred (requires terminal capability
  detection)
