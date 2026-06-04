---
type: concept
status: draft
layer: cli
parent: xor-cli
created: 2026-06-04
---

# xor-cli: TUI Design

**Layer:** [[xor-cli]] (CLI Layer)
**Source:** Pass 3 Review — `docs/IMPLEMENTATION-PLAN.md` §7, §4.13, Phase 7 + [[pi-feature-spec]] §3, §14, §15, §16, §19

The Terminal UI (TUI) provides interactive mode for xor. Built with **charmbracelet/bubbletea** (CSP-based model-view-update framework), **bubbles** (prebuilt components), **lipgloss** (styling), and **glamour** (markdown rendering).

---

## 1. Package Structure

```
xor-cli/tui/
├── app.go                # Top-level Model, Init(), Update(), View()
├── app_init.go           # tea.Program creation, config wiring, startup logic
├── model.go              # AppModel struct — the root Bubble Tea model
├── msg.go                # All Msg type definitions
├── constants.go          # Key constants (max lines, buffer sizes, timing)

├── agent_cmd.go          # tea.Cmd wrappers bridging TUI ↔ Agent
│                          #   AgentCmd, StreamWatcher, CancelAgent
├── agent_bridge.go       # AgentOutputCh reader goroutine → program.Send()
│                          #   RunOutputBridge(), BridgeMsg types

├── editor/               # Input editor subsystem (owns its own model)
│   ├── editor.go         #   EditorModel, Init/Update/View, textarea
│   ├── autocomplete.go   #   @-fuzzy finder + /-slash command completion
│   ├── history.go        #   ↑/↓ input history ring buffer
│   ├── shell.go          #   !/!! shell command execution flow
│   └── image_paste.go    #   Ctrl+V image paste (nice-to-have)

├── view/
│   ├── main_view.go      # Overall layout: messages + input + footer
│   ├── messages.go       # MessageList component (markdown + code + tool boxes)
│   ├── footer.go         # FooterBar component (git, model, tokens, cost, thinking)
│   ├── thinking.go       # ThinkingIndicator component (spinner + level border)
│   └── sidebar.go        # File tree sidebar (overlay/popup)

├── messages/
│   ├── message_list.go   # MessageListModel — scrollable list of entries
│   ├── markdown.go       # glamour markdown rendering wrapper
│   ├── tool_box.go       # ToolBox component (collapsible, color-coded)
│   ├── diff_box.go       # DiffHighlight component (green/red/gray)
│   └── image_rend.go     # Kitty/iTerm2 image protocol (nice-to-have)

├── commands/
│   ├── slash_cmd.go      # SlashCommand discovery + dispatch (/resume, /new, etc.)
│   ├── model_picker.go   # Ctrl+P model cycling (scoped subset)
│   └── thinking_picker.go# Shift+Tab thinking level cycling

├── overlay/
│   ├── session_picker.go # /resume session picker overlay
│   ├── tree_view.go      # /tree navigation overlay
│   └── help_view.go      # Keybinding help overlay

└── theme.go              # Theme integration: Theme struct → lipgloss styles
```

### Dependencies

| File | Depends On | Purpose |
|------|-----------|---------|
| `app.go` | Everything | Root model, composes all sub-models |
| `model.go` | `msg.go`, `constants.go` | Root state definition |
| `agent_cmd.go` | `xor-agent` | Wrap agent.Prompt() as tea.Cmd |
| `agent_bridge.go` | `msg.go` | Stream events from AgentOutputCh → program.Send() |
| `editor/` | `bubbles/textarea`, `bubbles/autocomplete` | Input handling |
| `view/` | `lipgloss`, `glamour` | Rendering layout |
| `messages/` | `view/messages.go` | Individual message rendering |
| `overlay/` | `bubbles/viewport` | Modal overlays |
| `theme.go` | `xor-cli/theme.go` | Style lookup |

---

## 2. Component Hierarchy

```
tea.Program
└── AppModel (root)
    ├── EditorModel (editor/)
    │   ├── textarea.Model          ← bubbles/textarea for multi-line input
    │   ├── AutocompleteModel       ← @-file fuzzy + /-command completion
    │   ├── HistoryRing             ← ↑/↓ input history (ring buffer, cap 200)
    │   └── ShellHandler            ← !/!! bash processing
    │
    ├── MessageListModel (messages/)
    │   ├── Viewport.Model          ← bubbles/viewport for scrolling
    │   ├── []MessageEntry          ← ordered list of rendered messages
    │   │   ├── MarkdownMsg         ← glamour rendered markdown
    │   │   ├── ToolBoxMsg          ← collapsible tool output with header
    │   │   ├── ThinkingMsg         ← dimmed thinking content block
    │   │   ├── DiffMsg             ← diff-highlighted block
    │   │   └── SystemMsg           ← state/system notifications
    │   └── CollapseState           ← per-tool-box collapse toggle
    │
    ├── FooterModel (view/footer.go)
    │   ├── cwd string              ← working directory
    │   ├── sessionName string      ← session display name
    │   ├── modelName string        ← current model
    │   ├── tokenUsage TokenUsage   ← current / max tokens
    │   ├── cost float64            ← cumulative session cost
    │   ├── thinkingLevel string    ← current thinking level
    │   ├── gitBranch string        ← git branch from cwd
    │   └── agentState AgentState   ← idle/thinking/executing/compacting/error
    │
    ├── ThinkingIndicator (view/thinking.go)
    │   ├── spinner.Model           ← bubbles/spinner
    │   ├── thinkingLevel           ← current level for border color
    │   └── visible bool            ← shown during agent processing
    │
    ├── OverlayManager (overlay/)
    │   ├── activeOverlay Overlay   ← currently active overlay (nil if none)
    │   │   ├── SessionPicker       ← /resume session list
    │   │   ├── TreeView            ← /tree navigation
    │   │   └── HelpView            ← keybindings reference
    │   └── closed chan struct{}    ← overlay close signal
    │
    ├── AgentBridge                 ← connection to xor-agent
    │   ├── inputCh chan<- UserInput
    │   ├── outputCh <-chan StreamEvent
    │   ├── cancelFunc context.CancelFunc
    │   └── state AgentState        ← cached from atomic.Int32
    │
    ├── MessageQueue (commands/)
    │   ├── steering []string       ← queued steering msgs (Enter while busy)
    │   └── followUp []string       ← queued follow-up msgs (Alt+Enter)
    │
    └── Theme *Theme                ← resolved color palette → lipgloss styles
```

---

## 3. Event Flow Architecture

### 3.1 User Input → Agent

```
User keystroke
    │
    ▼
tea.Program.Send(tea.KeyMsg)
    │
    ▼
AppModel.Update() ──→ editor/EditorModel.Update()
    │
    ├── Enter (idle state)
    │     └──→ AgentCmd(agent, input) → tea.Cmd
    │              │
    │              ▼  (runs in Bubble Tea's goroutine scheduler)
    │         agent.Prompt(ctx, input)
    │              │
    │              ├── Success: return AgentResponseMsg{Response}
    │              └── Error:   return AgentErrorMsg{Err}
    │
    ├── Enter (streaming state)
    │     └──→ append to MessageQueue.steering[]
    │
    ├── Alt+Enter (streaming state)
    │     └──→ append to MessageQueue.followUp[]
    │
    ├── Escape (streaming state)
    │     └──→ CancelAgent() → cancel context
    │
    ├── Shift+Enter (any state)
    │     └──→ editor.Newline()
    │
    ├── Tab (at @ or / )
    │     └──→ editor/autocomplete.Show()
    │
    ├── Ctrl+P
    │     └──→ ModelCycleMsg → cycle model
    │
    ├── Shift+Tab
    │     └──→ ThinkingCycleMsg → cycle thinking level
    │
    ├── Ctrl+G
    │     └──→ OpenExternalEditor() → $EDITOR → paste result
    │
    ├── ! or !! prefix
    │     └──→ editor/ShellHandler → execute bash → capture output
    │
    └── Ctrl+O (streaming state)
          └──→ ToggleToolCollapseMsg → toggle all tool boxes
```

### 3.2 Agent Output → TUI

```
Agent goroutine
    │
    ├── streamCh ← LLM provider goroutine pushes tokens
    │     │
    │     ▼
    │ Agent event loop processes StreamEvent
    │     │
    │     ▼
    │ AgentOutputCh (buffered=16) push events
    │     │
    │     ▼
    ├── AgentBridge goroutine (RunOutputBridge)
    │     │
    │     ▼
    │ program.Send(StreamEventMsg{Event})
    │     │
    │     ▼
    └── AppModel.Update()
          │
          ├── StreamTextMsg{Token}       → append to last Assistant message
          ├── StreamToolUseMsg{Call}     → create tool box (pending state)
          ├── StreamToolResultMsg{Result}→ update tool box (success/error)
          ├── AgentStateMsg{Thinking}    → show thinking indicator
          ├── AgentStateMsg{Executing}   → show spinner + tool status
          ├── AgentStateMsg{Compacting}  → show compaction indicator
          ├── AgentStateMsg{Idle}        → stop spinner, update footer
          │                                → deliver queued messages
          └── TokenUsageMsg{Usage}       → update footer
```

### 3.3 Queue Delivery Flow

```
AgentState changes to Idle after a turn
    │
    ▼
AppModel checks MessageQueue
    │
    ├── len(steering) > 0
    │     └──→ pop first steering msg → AgentCmd(agent, msg)
    │              → agent calls Steer() → continues LLM (no new user entry)
    │
    ├── len(steering) == 0 && len(followUp) > 0
    │     └──→ pop first followUp msg → AgentCmd(agent, msg)
    │              → agent calls Prompt() → full turn
    │
    └── both empty → return editor focus to user
```

### 3.4 Overlay Flow

```
User types /command or triggers overlay keybinding
    │
    ▼
AppModel.Update() sets AppModel.overlay.active
    │
    ▼
AppModel.View()
    ├── if overlay active → render Overlay View() layered on top
    └── overlay intercepts keys until dismissed
          │
          ├── Enter → select, send message to AppModel
          ├── Escape → dismiss, return to main view
          └── ↑/↓ → navigate overlay items
```

---

## 4. Model-Update-View for Main Components

### 4.1 AppModel (root)

**Model:**

```go
type AppModel struct {
    // Sub-models
    editor     EditorModel
    messages   MessageListModel
    footer     FooterModel
    thinking   ThinkingIndicator
    overlay    OverlayManager

    // Agent connection
    bridge     *AgentBridge
    state      AgentState          // current state, driven by bridge events

    // Queue
    queue      MessageQueue

    // Theme
    theme      *Theme

    // Layout
    width      int
    height     int
}
```

**Update (key branches):**

```go
func (m AppModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    var cmds []tea.Cmd

    switch msg := msg.(type) {
    // Window resize
    case tea.WindowSizeMsg:
        m.width = msg.Width
        m.height = msg.Height
        m = m.layout(msg.Width, msg.Height)

    // Agent responses
    case AgentResponseMsg:
        m.state = StateIdle
        m.messages.Add(msg.Response)
        cmds = append(cmds, m.deliverQueue())

    case StreamTextMsg:
        m.messages.AppendToken(msg.Token)

    case StreamToolUseMsg:
        m.messages.AddToolBox(msg.Call, Pending)
        m.state = StateExecuting

    case StreamToolResultMsg:
        m.messages.UpdateToolBox(msg.Call.ID, msg.Result)
        m.footer.UpdateTokens(msg.Usage)

    case AgentStateMsg:
        m.state = msg.State
        m.thinking.SetVisible(msg.State != StateIdle)

    case AgentErrorMsg:
        m.messages.AddSystemMsg("Error: "+msg.Err.Error(), Error)
        m.state = StateIdle

    // Keyboard
    case tea.KeyMsg:
        if m.overlay.Active() {
            return m.overlay.Update(msg)
        }
        switch msg.Type {
        case tea.KeyEnter:
            if m.state != StateIdle {
                // Queue steering/followup
                return m, m.queueInput(msg.Alt)
            }
            input := m.editor.Value()
            if input == "" { break }
            m.editor.Reset()
            return m, AgentCmd(m.bridge, input)
        case tea.KeyEscape:
            if m.state == StateIdle { break }
            return m, CancelAgent(m.bridge)
        // ... more key handlers
        }

    // Overlay results
    case SessionSelectedMsg:
        m.overlay.Dismiss()
        // switch session
        return m, m.switchSession(msg.ID)
    }

    // Update sub-models
    m.editor, cmd := m.editor.Update(msg); cmds = append(cmds, cmd)
    m.footer, cmd = m.footer.Update(msg); cmds = append(cmds, cmd)
    m.thinking, cmd = m.thinking.Update(msg); cmds = append(cmds, cmd)

    return m, tea.Batch(cmds...)
}
```

**View:**

```go
func (m AppModel) View() string {
    // ┌─────────────────────────────────┐
    // │         Message List            │  ← viewport with messages
    // │  ┌─ tool box ────────────────┐  │
    // │  │ $ read main.go            │  │
    // │  │ (collapsible body...)     │  │
    // │  └───────────────────────────┘  │
    // │  ● thinking (spinning...)       │  ← thinking indicator
    // │                                 │
    // │─────────────────────────────────│
    // │ > editor input area...          │  ← editor with @completion
    // │─────────────────────────────────│
    // │ ~/project │ main │ claude-4 │   │  ← footer
    // │ 12.5k │ $0.03 │ 45%            │
    // └─────────────────────────────────┘

    if m.overlay.Active() {
        return m.overlay.Render(m.ViewportHeight())
    }

    msgView := m.messages.View()
    editorView := m.editor.View()
    thinkingView := m.thinking.View()
    footerView := m.footer.View()

    // Compose vertically
    return lipgloss.JoinVertical(lipgloss.Top,
        msgView,
        thinkingView,        // shown only when thinking is visible
        editorView,
        footerView,
    )
}

func (m AppModel) layout(width, height int) AppModel {
    footerHeight := 1
    editorHeight := min(m.editor.LineCount()+2, 8)
    thinkingHeight := boolToInt(m.thinking.Visible) * 1
    msgHeight := height - footerHeight - editorHeight - thinkingHeight

    m.messages.SetSize(width, msgHeight)
    m.editor.SetWidth(width)

    // resize across sub-models
    m.messages, _ = m.messages.Update(tea.WindowSizeMsg{Width: width, Height: msgHeight})
    m.editor, _ = m.editor.Update(tea.WindowSizeMsg{Width: width, Height: editorHeight})
    m.footer, _ = m.footer.Update(tea.WindowSizeMsg{Width: width, Height: footerHeight})

    return m
}
```

### 4.2 MessageListModel

**Model:**

```go
type MessageListModel struct {
    viewport    viewport.Model    // bubbles/viewport
    entries     []MessageEntry
    toolCollapsed map[string]bool  // toolBoxID → collapsed
}

type MessageEntry struct {
    ID      string
    Type    MsgEntryType
    Content string          // rendered via glamour for markdown
    Raw     any             // original data (tool result, diff, etc.)
    Time    time.Time
}

type MsgEntryType int
const (
    MsgUser        MsgEntryType = iota
    MsgAssistant
    MsgToolBox
    MsgThinking
    MsgDiff
    MsgSystem
)
```

**Update:**

```go
func (m MessageListModel) Update(msg tea.Msg) (MessageListModel, tea.Cmd) {
    switch msg := msg.(type) {
    case tea.WindowSizeMsg:
        m.viewport.Width = msg.Width
        m.viewport.Height = msg.Height

    case AgentResponseMsg:
        rendered := glamour.Render(msg.Response.Content[0].Text, "dark")
        m.entries = append(m.entries, MessageEntry{
            ID:      msg.Response.ID,
            Type:    MsgAssistant,
            Content: rendered,
        })
        m.viewport.ScrollToBottom()
        m.viewport.SetContent(m.renderAll())

    case StreamToolUseMsg:
        m.entries = append(m.entries, MessageEntry{
            ID:   msg.Call.ID,
            Type: MsgToolBox,
            Content: m.renderToolBox(msg.Call, Pending),
        })
        m.viewport.ScrollToBottom()

    case StreamToolResultMsg:
        for i, entry := range m.entries {
            if entry.ID == msg.CallID && entry.Type == MsgToolBox {
                m.entries[i].Content = m.renderToolBoxResult(msg.Result)
                break
            }
        }
        m.viewport.SetContent(m.renderAll())

    case ToggleToolCollapseMsg:
        // toggle all collapsible
        // or collapse all, or expand all
        for _, entry := range m.entries {
            if entry.Type == MsgToolBox {
                m.toolCollapsed[entry.ID] = !m.toolCollapsed[entry.ID]
            }
        }
        m.viewport.SetContent(m.renderAll())
    }

    var cmd tea.Cmd
    m.viewport, cmd = m.viewport.Update(msg)
    return m, cmd
}
```

**View:**

```go
func (m MessageListModel) renderAll() string {
    var sb strings.Builder
    for i, entry := range m.entries {
        switch entry.Type {
        case MsgUser:
            sb.WriteString(m.theme.Fg("userMessageBg", "─ "))
            sb.WriteString(lipgloss.NewStyle().
                Width(m.viewport.Width-2).Render(entry.Content))
        case MsgAssistant:
            sb.WriteString(entry.Content)
        case MsgToolBox:
            if m.toolCollapsed[entry.ID] {
                sb.WriteString(m.renderCollapsed(entry))
            } else {
                sb.WriteString(entry.Content)
            }
        case MsgThinking:
            sb.WriteString(m.theme.Fg("thinkingText", entry.Content))
        case MsgSystem:
            sb.WriteString(m.theme.Fg("muted", entry.Content))
        }
        if i < len(m.entries)-1 {
            sb.WriteString("\n")
        }
    }
    return sb.String()
}
```

### 4.3 EditorModel

**Model:**

```go
type EditorModel struct {
    // bubbles/textarea for the actual input
    textarea     textarea.Model
    autocomplete AutocompleteModel
    history      HistoryRing
    shell        ShellHandler

    // State
    mode      EditorMode
    dirty     bool
    pasteBuf  string   // pending paste content
}

type EditorMode int
const (
    ModeNormal     EditorMode = iota  // typing input
    ModeAutocomplete                   // @ or / completion active
    ModeSlashCommand                   // / typed, showing commands
    ModeExternalEditor                 // waiting for $EDITOR
    ModeShellResult                    // showing !/!! output
)
```

**Update:**

```go
func (m EditorModel) Update(msg tea.Msg) (EditorModel, tea.Cmd) {
    switch msg := msg.(type) {
    case tea.KeyMsg:
        switch m.mode {
        case ModeAutocomplete:
            return m.autocomplete.Update(msg)
        case ModeSlashCommand:
            return m.handleSlashCommand(msg)
        }

        // Character handling
        if msg.Type == tea.KeyRunes {
            // @ triggers file autocomplete
            if string(msg.Runes) == "@" && m.cursorAtWordStart() {
                m.mode = ModeAutocomplete
                m.autocomplete.Start("@")
            }
            // / at line start triggers slash commands
            if string(msg.Runes) == "/" && m.cursorAtLineStart() {
                m.mode = ModeSlashCommand
                // show command list
            }
            // ! at line start triggers shell
            if string(msg.Runes) == "!" && m.cursorAtLineStart() {
                m.mode = ModeShellResult
                // shell handler activated on Enter
            }
        }

        switch msg.Type {
        case tea.KeyEnter:
            if m.mode == ModeAutocomplete || m.mode == ModeSlashCommand {
                return m.confirmCompletion()
            }
            return m, nil // Enter bubbles up to AppModel

        case tea.KeyTab:
            if m.mode == ModeNormal {
                m.mode = ModeAutocomplete
                m.autocomplete.Start("")
            }
        }
    }

    var cmd tea.Cmd
    m.textarea, cmd = m.textarea.Update(msg)
    return m, cmd
}
```

**View:**

```go
func (m EditorModel) View() string {
    prompt := m.theme.Fg("accent", "> ")
    if m.mode == ModeAutocomplete || m.mode == ModeSlashCommand {
        return m.autocomplete.View()
    }
    return prompt + m.textarea.View()
}
```

### 4.4 FooterModel

**Model:**

```go
type FooterModel struct {
    CWD           string
    SessionName   string
    ModelName     string
    TokenUsage    TokenUsage    // current / max
    Cost          float64
    ThinkingLevel string        // "off" | "low" | "medium" | "high" | "xhigh"
    GitBranch     string
    AgentState    AgentState

    theme         *Theme
}
```

**View:**

```go
func (m FooterModel) View() string {
    parts := []string{}

    // Git branch
    if m.GitBranch != "" {
        parts = append(parts, m.theme.Fg("muted", m.GitBranch))
    }

    // CWD
    parts = append(parts, abbreviatePath(m.CWD, 30))

    // Session name
    if m.SessionName != "" {
        parts = append(parts, m.theme.Fg("accent", m.SessionName))
    }

    // Model
    parts = append(parts, m.theme.Fg("accent", m.ModelName))

    // Token usage
    tokStr := fmt.Sprintf("%dk", m.TokenUsage.Current/1000)
    if m.TokenUsage.Max > 0 {
        tokStr += fmt.Sprintf("/%dk", m.TokenUsage.Max/1000)
    }
    parts = append(parts, m.theme.Fg("muted", tokStr))

    // Cost
    parts = append(parts, m.theme.Fg("muted",
        fmt.Sprintf("$%.4f", m.Cost)))

    // Thinking level
    if m.ThinkingLevel != "" && m.ThinkingLevel != "off" {
        parts = append(parts, m.theme.Fg("thinkingText",
            fmt.Sprintf("%d%%", percentForLevel(m.ThinkingLevel))))
    }

    // State indicator
    stateChar := map[AgentState]string{
        StateIdle:       "●",
        StateThinking:   "◌",
        StateExecuting:  "▶",
        StateCompacting: "◎",
        StateError:      "✕",
    }[m.AgentState]
    parts = append(parts, stateChar)

    sep := m.theme.Fg("borderMuted", "  │  ")
    return sep + strings.Join(parts, sep)
}
```

### 4.5 ThinkingIndicator

**Model:**

```go
type ThinkingIndicator struct {
    spinner    spinner.Model     // bubbles/spinner
    visible    bool
    level      xorllm.ThinkingLevel
    theme      *Theme
}
```

**View:**

```go
func (m ThinkingIndicator) View() string {
    if !m.visible {
        return ""
    }
    borderColor := map[xorllm.ThinkingLevel]string{
        LevelMinimal: "thinkingMinimal",
        LevelLow:     "thinkingLow",
        LevelMedium:  "thinkingMedium",
        LevelHigh:    "thinkingHigh",
        LevelXHigh:   "thinkingXhigh",
    }[m.level]

    style := lipgloss.NewStyle().
        Foreground(lipgloss.Color(m.theme.Resolve(borderColor))).
        Italic(true)

    return style.Render(fmt.Sprintf(" %s thinking...", m.spinner.View()))
}
```

### 4.6 OverlayManager

**Model:**

```go
type OverlayManager struct {
    active Overlay
    theme *Theme
}

type Overlay interface {
    Init() tea.Cmd
    Update(tea.Msg) (Overlay, tea.Cmd)
    View() string
    Result() tea.Msg     // returns nil if dismissed without selection
}
```

**Update:**

```go
func (m OverlayManager) Update(msg tea.Msg) (AppModel, tea.Cmd) {
    updated, cmd := m.active.Update(msg)
    m.active = updated

    // Check if overlay closed
    if result := m.active.Result(); result != nil {
        m.active = nil
        switch r := result.(type) {
        case SessionSelectedMsg:
            return m, m.switchSession(r)
        case TreeSelectMsg:
            return m, m.navigateTree(r)
        }
    }

    return m, cmd
}
```

---

## 5. Key Msg Types

```go
// ── Agent Bridge Messages ───────────────────────────────────

// AgentCmd wraps agent.Prompt() as a tea.Cmd
// Defined in agent_cmd.go; called from AppModel.Update on Enter
type AgentResponseMsg struct {
    Response *xorllm.Response
    Err      error
}

// StreamWatcherMsg — injected by AgentBridge goroutine from AgentOutputCh
type StreamTextMsg struct {
    Token string
}

type StreamToolUseMsg struct {
    Call xoragent.ToolCall
}

type StreamToolResultMsg struct {
    CallID string
    Result *xoragent.ToolResult
}

type AgentStateMsg struct {
    State xoragent.AgentState
}

type TokenUsageMsg struct {
    Usage xorllm.Usage
}

type AgentErrorMsg struct {
    Err error
}

// ── Editor/Slash Messages ───────────────────────────────────

type SlashCommandMsg struct {
    Command string
    Args    []string
}

type ExternalEditorResultMsg struct {
    Content string
}

type ShellOutputMsg struct {
    Command string
    Output  string
    Code    int
}

// ── Queue Messages ──────────────────────────────────────────

type QueueSteerMsg struct {
    Text string
}

type QueueFollowUpMsg struct {
    Text string
}

// ── Model/Thinking Switch Messages ──────────────────────────

type ModelCycleMsg struct {
    Direction int    // +1 forward, -1 backward
}

type ThinkingCycleMsg struct {
    Delta int           // +1 increase, -1 decrease
}

// ── Display Messages ────────────────────────────────────────

type ToggleToolCollapseMsg struct{}
type ToggleThinkingCollapseMsg struct{}
type ToggleHelpMsg struct{}

// ── Overlay Messages ────────────────────────────────────────

type SessionSelectedMsg struct {
    ID string
}

type TreeSelectMsg struct {
    EntryID string
}

// ── Theme Messages ──────────────────────────────────────────

type ThemeChangedMsg struct {
    Theme *Theme
}
```

---

## 6. Pi Feature → Bubble Tea Mapping

| Pi Feature | Implementation | Bubble Tea Pattern | Complexity |
|-----------|---------------|-------------------|------------|
| **Message editor** | `bubbles/textarea` with custom completion layer | Composed model + `tea.KeyMsg` handling | Medium |
| **Output viewport** | `bubbles/viewport` with custom message rendering | `viewport.Model` + `SetContent()` on each update | Medium |
| **Footer** | Custom `FooterModel` with `lipgloss.JoinHorizontal` | Separate sub-model, inline style | Low |
| **Thinking indicator** | `bubbles/spinner` + lipgloss border color per level | Sub-model with `spinner.Tick` + conditional visibility | Low |
| **@ file completion** | Custom `AutocompleteModel` — fuzzy match on project files | `bubbles/autocomplete` (or custom via `bubbles/list`) + file walker | Medium |
| **Slash commands** | Custom `AutocompleteModel` — prefix `/` dispatches to `SlashCommandMsg` | Same component, different data source | Medium |
| **Tool output boxes** | Custom `ToolBoxModel` — collapsible, color-coded per pending/success/error | Sub-model with `CollapseState` + `lipgloss.Border` | Medium |
| **Diff highlighting** | Line-by-line rendering with `lipgloss` green/red/gray | Post-processed string, no sub-model | Low |
| **Markdown rendering** | `glamour` with dark/light theme matching xor theme | `glamour.Render()` → set viewport content | Low |
| **Image rendering** | Detect terminal via `$TERM` + write escape sequences | `program.Send()`  → write raw bytes on stdout | High |
| **Message queue** | `MessageQueue` struct with steering/follow-up arrays + idle check | No visual component; state machine in `AppModel` | Low |
| **Model cycling (Ctrl+P)** | `ModelCycleMsg` → notify agent context via `ModelSwitchMsg` | `tea.KeyMsg` → `cmd` → agent method call | Low |
| **Thinking cycling (Shift+Tab)** | `ThinkingCycleMsg` → update `xor-agent` thinking level | Same pattern as model cycling | Low |
| **Session picker overlay** | Overlay `viewport.Model` + `bubbles/list` displayed above main content | `OverlayManager` intercepts keys, renders on top | Medium |
| **Tree navigation overlay** | Overlay with tree-drawn via `lipgloss` indentation + selection | Same overlay pattern, tree data source | Medium |
| **External editor (Ctrl+G)** | `os.Exec` $EDITOR, wait for file close, paste content | `tea.ExecCommand` + `ExternalEditorResultMsg` | Medium |
| **Shell commands (!/!!)** | `EditorModel` prefix detection → `ShellHandler` → `ShellOutputMsg` | Split at `tea.KeyEnter`, dispatch to bash tool | Medium |
| **Theme hot-reload** | `fsnotify` watcher on theme file → `program.Send(ThemeChangedMsg)` | External goroutine injects msg, `AppModel` re-renders | Medium |
| **Image paste (Ctrl+V)** | `xclip`/`pbpaste` pasteboard → encode → append to messages | `tea.ExecCommand` + image encoding | High |
| **Overlay components** | Generic `OverlayManager` with `Overlay` interface | Interface-based, one active at a time, dismiss on Escape | Medium |
| **Custom footer** | `FooterModel` composable — extension can replace | Tee `AppModel.footer` to extension renderer | Medium |
| **Keybinding hints** | Hardcoded in `constants.go` + theme-based style | No sub-model; rendered as dim text in editor | Low |

---

## 7. Theme Integration

```go
// theme.go
package tui

import "xor-cli/theme"   // the 51-token theme system

func StyleFromTheme(t *theme.Theme) *AppStyles {
    return &AppStyles{
        Accent:    lipgloss.NewStyle().Foreground(lipgloss.Color(t.Resolve("accent"))),
        Muted:     lipgloss.NewStyle().Foreground(lipgloss.Color(t.Resolve("muted"))),
        Success:   lipgloss.NewStyle().Foreground(lipgloss.Color(t.Resolve("success"))),
        Error:     lipgloss.NewStyle().Foreground(lipgloss.Color(t.Resolve("error"))),
        Warning:   lipgloss.NewStyle().Foreground(lipgloss.Color(t.Resolve("warning"))),
        BorderDim: lipgloss.NewStyle().
                       Border(lipgloss.RoundedBorder()).
                       BorderForeground(lipgloss.Color(t.Resolve("borderMuted"))),
        UserMsgBg: lipgloss.NewStyle().
                       Background(lipgloss.Color(t.Resolve("userMessageBg"))),
        ToolPending: lipgloss.NewStyle().
                         BorderForeground(lipgloss.Color(t.Resolve("toolPendingBg"))),
        ToolSuccess: lipgloss.NewStyle().
                         BorderForeground(lipgloss.Color(t.Resolve("toolSuccessBg"))),
        ToolError: lipgloss.NewStyle().
                       BorderForeground(lipgloss.Color(t.Resolve("toolErrorBg"))),
        ThinkingMinimal: lipgloss.NewStyle().
                             Foreground(lipgloss.Color(t.Resolve("thinkingMinimal"))),
        // ... per-level thinking styles
    }
}

type AppStyles struct {
    Accent           lipgloss.Style
    Muted            lipgloss.Style
    Success          lipgloss.Style
    Error            lipgloss.Style
    Warning          lipgloss.Style
    BorderDim        lipgloss.Style
    UserMsgBg        lipgloss.Style
    ToolPending      lipgloss.Style
    ToolSuccess      lipgloss.Style
    ToolError        lipgloss.Style
    ThinkingMinimal  lipgloss.Style
    ThinkingLow      lipgloss.Style
    ThinkingMedium   lipgloss.Style
    ThinkingHigh     lipgloss.Style
    ThinkingXHigh    lipgloss.Style
}
```

Theme hot-reload flow:

```
fsnotify detects file change
    │
    ▼
Bridge goroutine calls program.Send(ThemeChangedMsg{theme})
    │
    ▼
AppModel.Update(ThemeChangedMsg)
    └──→ m.theme = msg.Theme
    └──→ m.styles = StyleFromTheme(msg.Theme)
    └──→ Propagate to sub-models via sub-model Update or direct setter
```

---

## 8. AgentBridge Type

```go
// agent_bridge.go
package tui

// AgentBridge is the connection between the TUI goroutine
// and the xor-agent goroutine. Created during AppModel init.
type AgentBridge struct {
    agent     *xoragent.Agent
    ctx       context.Context
    cancel    context.CancelFunc

    // For blocking Prompt calls via AgentCmd
    promptCh chan promptResult
}

type promptResult struct {
    Resp *xorllm.Response
    Err  error
}

func NewAgentBridge(agent *xoragent.Agent, ctx context.Context) *AgentBridge {
    ctx, cancel := context.WithCancel(ctx)
    return &AgentBridge{
        agent:    agent,
        ctx:      ctx,
        cancel:   cancel,
        promptCh: make(chan promptResult, 1),
    }
}

// PromptCall starts a Prompt in a background goroutine.
// The result arrives via AgentBridge.{nextResult, drain} methods.
// Used by AgentCmd to create a tea.Cmd.
// (actually AgentCmd runs directly inside Bubble Tea's goroutine scheduler)
func (b *AgentBridge) Prompt(ctx context.Context, input string) tea.Cmd {
    return func() tea.Msg {
        resp, err := b.agent.Prompt(ctx, input)
        if err != nil {
            return AgentErrorMsg{Err: err}
        }
        return AgentResponseMsg{Response: resp}
    }
}

func (b *AgentBridge) Cancel() {
    b.cancel()
}

// RunOutputBridge spawns a goroutine that reads from AgentOutputCh
// and sends events into the Bubble Tea program.
func RunOutputBridge(program *tea.Program, agent *xoragent.Agent) {
    go func() {
        for event := range agent.OutputCh() {
            switch e := event.(type) {
            case xoragent.StreamTokenEvent:
                program.Send(StreamTextMsg{Token: e.Token})
            case xoragent.StreamToolUseEvent:
                program.Send(StreamToolUseMsg{Call: e.Call})
            case xoragent.StreamToolResultEvent:
                program.Send(StreamToolResultMsg{CallID: e.CallID, Result: e.Result})
            case xoragent.StateChangeEvent:
                program.Send(AgentStateMsg{State: e.State})
            case xoragent.TokenUsageEvent:
                program.Send(TokenUsageMsg{Usage: e.Usage})
            }
        }
    }()
}
```

---

## 9. app.go — Application Wiring

```go
// app.go
package tui

import (
    "context"
    "github.com/charmbracelet/bubbletea"
    "xor-cli/theme"
    xoragent "xor-agent"
)

type TUIConfig struct {
    Agent    *xoragent.Agent
    Theme    *theme.Theme
    CWD      string
    Model    string
    Session  string
}

func Run(ctx context.Context, cfg TUIConfig) error {
    m := NewAppModel(ctx, cfg)

    p := tea.NewProgram(m,
        tea.WithAltScreen(),        // alternate screen buffer
        tea.WithMouseCellMotion(),  // mouse support
        tea.WithContext(ctx),
    )

    // Start stream bridge (AgentOutputCh → program.Send)
    RunOutputBridge(p, cfg.Agent)

    // Start theme watcher (if theme file is known)
    if cfg.Theme.Path != "" {
        go WatchThemeFile(cfg.Theme.Path, p)
    }

    _, err := p.Run()
    return err
}

func NewAppModel(ctx context.Context, cfg TUIConfig) AppModel {
    bridge := NewAgentBridge(cfg.Agent, ctx)

    return AppModel{
        editor:   NewEditorModel(cfg.CWD),
        messages: NewMessageListModel(cfg.Theme),
        footer:   NewFooterModel(cfg),
        thinking: NewThinkingIndicator(cfg.Theme),
        bridge:   bridge,
        state:    StateIdle,
        queue:    NewMessageQueue(),
        theme:    cfg.Theme,
        styles:   StyleFromTheme(cfg.Theme),
    }
}
```

---

## 10. Slash Command Dispatch

```go
// commands/slash_cmd.go

type SlashCommand struct {
    Name        string
    Description string
    Handler     func(ctx context.Context, args []string) tea.Cmd
    Hidden      bool  // hide from autocomplete (e.g., /compact)
}

var BuiltinSlashCommands = []SlashCommand{
    {Name: "resume",  Description: "Resume a previous session",          Handler: cmdResume},
    {Name: "new",     Description: "Start a new session",                Handler: cmdNewSession},
    {Name: "fork",    Description: "Fork current session branch",        Handler: cmdForkSession},
    {Name: "tree",    Description: "Show session tree navigation",       Handler: cmdTree},
    {Name: "name",    Description: "Set session display name",           Handler: cmdName},
    {Name: "session", Description: "Show session info (id, cost, msgs)", Handler: cmdSession},
    {Name: "compact", Description: "Request compaction",                 Handler: cmdCompact},
    {Name: "help",    Description: "Show keybindings help",              Handler: cmdHelp},
    {Name: "export",  Description: "Export session to HTML",             Handler: cmdExport},
    {Name: "model",   Description: "Show/switch model",                  Handler: cmdModel},
    {Name: "clear",   Description: "Clear the message viewport",         Handler: cmdClear},
}
```

---

## 11. Implementation Sequence (Phase 7 milestones)

| Step | File(s) | What Works | Testable |
|------|---------|------------|----------|
| 7.1 | `theme.go` | Theme loading + `StyleFromTheme()` | Unit: theme → style mapping |
| 7.2 | `app.go`, `model.go`, `msg.go` | Top-level model composes sub-models; empty View shows skeleton | Unit: model init |
| 7.3 | `agent_cmd.go`, `agent_bridge.go` | `AgentCmd` wraps `agent.Prompt()` as `tea.Cmd`; output bridge pushes events | Integration: mock agent → TUI |
| 7.4 | `editor/editor.go`, `editor/autocomplete.go`, `editor/history.go` | Text input, multi-line, history, @-completion | Manual: type, Shift+Enter, @ |
| 7.5 | `messages/message_list.go`, `messages/markdown.go` | Message viewport with glamour rendering | Unit: assert rendered markdown |
| 7.6 | `view/footer.go` | Footer with model, tokens, cost from agent state | Unit: footer string assertion |
| 7.7 | `view/thinking.go` | Spinner + level-colored border | Visual: thinking state |
| 7.8 | `commands/slash_cmd.go` | /resume, /new, /tree parsing + dispatch | Unit: cmd routing |
| 7.9 | `messages/tool_box.go` | Collapsible tool boxes with color states | Unit: tool box rendering |
| 7.11 | `overlay/session_picker.go` | Session list overlay | Integration: resume flow |
| 7.12 | `view/sidebar.go` | File tree overlay | Visual: toggle sidebar |
| 7.13 | `overlay/help_view.go` | Keybinding help | Visual: /help |

---

## 12. Key Design Decisions

### 12.1 Single AgentCmd vs Separate Prompt + Steer

**Decision:** Single `AgentCmd` wraps `agent.Prompt()`. `agent.Steer()` is called directly from `AppModel.Update` when delivering queued steering messages.

**Rationale:** Bubble Tea `tea.Cmd` executes in the main goroutine scheduler. For simplicity, all agent interaction goes through one cmd factory. Steering is a direct method call on the agent object (which is goroutine-safe via channels), not a separate cmd.

### 12.2 Output Bridge Goroutine

**Decision:** Separate goroutine calls `program.Send()` for stream events.

**Rationale:** Bubble Tea's `Update` is single-threaded. The agent pushes events onto `AgentOutputCh` from its own goroutine. A bridge goroutine reads the channel and injects events into Bubble Tea's message loop. This is safe because `program.Send()` is the documented thread-safe injection point.

### 12.3 Overlay → Separate Sub-Model

**Decision:** Overlays have their own `Init/Update/View` cycle via the `Overlay` interface. The `OverlayManager` routes `tea.Msg` to the active overlay.

**Rationale:** Keeps overlay logic isolated. Each overlay (session picker, tree view, help) is a self-contained Bubble Tea model that intercepts keyboard input until dismissed.

### 12.4 No Tea.WindowSizeMsg Propagation

**Decision:** Window resize triggers a re-layout that calls `SetSize` on all sub-models directly, rather than re-sending `tea.WindowSizeMsg` through each sub-model's Update.

**Rationale:** Direct `SetSize` is more predictable than piping `tea.WindowSizeMsg` through the full Update chain, which can be re-entrant. The sub-models' `SetSize` methods update width/height without side effects.

### 12.5 glamour for Markdown

**Decision:** Use `glamour` with the dark theme as default, switching to light theme based on terminal background detection.

**Rationale:** `glamour` is the established Charm markdown renderer. It supports tables, code blocks with syntax highlighting, and is customizable with custom style configs. Risk: table rendering in constrained viewport widths may need custom CSS.

### 12.6 Message Queue → AppModel State

**Decision:** Queue is an `AppModel` field (steering/follow-up slices), not a separate model. Delivery is checked on every `AgentStateMsg` transition to `StateIdle`.

**Rationale:** The queue is a simple data structure, not a UI component. It doesn't need its own Init/Update/View cycle. The idle transition is the natural trigger point.

---

## References

- [[xor-cli]] — CLI layer
- [[xor-editor]] — Input editor spec
- [[xor-output-display]] — Output rendering spec
- [[xor-keybindings]] — Keyboard shortcuts
- [[xor-message-queue]] — Steering/follow-up queue
- [[xor-theme-system]] — 51-token color system
- [[xor-agent-loop]] — Agent event loop (5-channel select)
- [[pi-feature-spec]] — Full Pi feature audit
- `docs/IMPLEMENTATION-PLAN.md` §7 — Concurrency model (TUI event flow)
- `docs/IMPLEMENTATION-PLAN.md` Phase 7 — TUI implementation milestones
