---
type: concept
status: draft
created: 2026-06-04
layer: cli
parent: xor-cli
---

# xor Bubble Tea TUI: Architecture & Component Design

**Layer:** [[xor-cli]] CLI Layer
**Goal:** Interactive mode TUI with streaming responses, tool output boxes, thinking indicator, slash commands, and multi-model support.

## Architecture Overview

```
┌─────────────────────────────────────────────────────┐
│                    tea.Program                       │
│  ┌─────────────┐  ┌──────────────┐  ┌────────────┐  │
│  │  tea.Model  │──│  tea.Cmd     │  │  events    │  │
│  │  (Model)    │  │  (commands)  │  │  (channel) │  │
│  └──────┬──────┘  └──────┬───────┘  └─────┬──────┘  │
│         │                │                 │        │
│  ┌──────┴──────────────────────────────────┴──────┐ │
│  │              View Composition                  │ │
│  │  ┌────────┐ ┌──────────┐ ┌────────┐ ┌──────┐  │ │
│  │  │Output  │ │Thinking  │ │Tool    │ │Footer│  │ │
│  │  │Viewport│ │Indicator │ │Boxes   │ │Status│  │ │
│  │  └────────┘ └──────────┘ └────────┘ └──────┘  │ │
│  │  ┌──────────────────────────────────────────┐  │ │
│  │  │           Input Editor (textarea)         │  │ │
│  │  └──────────────────────────────────────────┘  │ │
│  └────────────────────────────────────────────────┘ │
└─────────────────────────────────────────────────────┘
         ▲                          │
         │ StreamEvent chan         │ MsgNewPrompt
         │                          │ MsgSlashCommand
    ┌────┴──────────────────────────▼─────┐
    │         Agent Goroutine             │
    │   PromptStream → StreamEvent chan   │
    │   (text deltas, tool calls,         │
    │    thinking blocks, errors)         │
    └─────────────────────────────────────┘
```

**Architecture pattern:** Agent runs in a goroutine, sends `StreamEvent` values over a channel. The TUI receives them as `tea.Msg` in `Update`. The `Model` struct orchestrates all sub-components.

**File layout under `xor-cli/tui/`:**

```
tui/
├── app.go             # Main entry point: NewProgram(), program lifecycle
├── model.go           # Model struct implementing tea.Model
├── msg.go             # All message types (TUI events + agent events)
├── commands.go        # tea.Cmd factories for async operations
├── editor.go          # Input editor (textarea bubble)
├── output.go          # Output viewport for conversation messages
├── footer.go          # Status bar (model, tokens, mode, thinking)
├── thinking.go        # Thinking indicator (spinner + level badge)
├── tools.go           # Collapsible tool output boxes
├── agent_bridge.go    # Wraps Agent → channels, handles streaming lifecycle
├── themes.go          # Theme resolution for lipgloss styles
└── keybindings.go     # Keybinding dispatch map
```

---

## 1. Model (`model.go`)

The central `Model` struct implements `tea.Model`. It owns all sub-component states and delegates view rendering to them.

### Model struct

```go
// Package tui implements the Bubble Tea terminal UI for xor interactive mode.
package tui

import (
    "context"
    "github.com/charmbracelet/bubbletea"
    "github.com/charmbracelet/bubbles/viewport"
    "github.com/charmbracelet/bubbles/spinner"
    "github.com/charmbracelet/bubbles/textarea"
    "github.com/charmbracelet/bubbles/key"
    "github.com/charmbracelet/lipgloss"
)

// SessionMode indicates the TUI's current operational phase.
type SessionMode int

const (
    ModeSessionNew     SessionMode = iota // Starting a fresh session
    ModeSessionActive                     // Agent is responding
    ModeSessionDone                       // Response complete, awaiting input
    ModeSessionResume                     // Browsing previous sessions
    ModeSessionError                      // Error state
)

// Model is the root Bubble Tea model for xor's interactive TUI.
type Model struct {
    // --- Core state ---
    ctx            context.Context
    cancel         context.CancelFunc
    agent          AgentBridge        // abstracts the xoragent.Agent
    sessionName    string
    mode           SessionMode

    // --- Terminal dimensions ---
    width          int
    height         int

    // --- Sub-components ---
    editor         textarea.Model     // input textarea at bottom
    output         viewport.Model     // scrollable conversation view
    footer         FooterModel        // status bar
    spinner        spinner.Model      // thinking spinner
    tools          ToolBoxSet         // collapsible tool output boxes
    thinking       ThinkingModel      // thinking indicator state

    // --- Streaming state ---
    streamEvents   chan StreamMsg     // channel of agent events (goroutine safe)
    currentContent strings.Builder   // accumulator for current response text
    agentRunning   bool               // true when agent goroutine is live
    abortChan      chan struct{}      // signal to abort current stream

    // --- History ---
    history        []ConversationEntry    // accumulated conversation
    pendingToolCalls []ToolCallEntry      // tool calls in the current turn

    // --- Theme ---
    theme          *Theme             // resolved lipgloss styles

    // --- Key bindings ---
    keymap         KeyMap

    // --- Config ---
    config         TUConfig           // display preferences
}

// ConversationEntry stores one user-assistant exchange.
type ConversationEntry struct {
    Role    string   // "user" or "assistant"
    Content string   // rendered markdown text
    Tools   []ToolCallEntry
}

// ToolCallEntry stores a single tool invocation and its result.
type ToolCallEntry struct {
    Name      string
    Args      string   // JSON args formatted for display
    Output    string   // truncated tool output
    IsError   bool
    Collapsed bool     // UI collapsed state
    Duration  time.Duration
}

// TUConfig holds display preferences for the TUI.
type TUConfig struct {
    MaxOutputLines    int
    MaxToolOutputLen  int     // max chars before truncating tool output
    ShowLineNumbers   bool
    WordWrapWidth     int
    MarkdownRenderer  bool     // enable glamour rendering
}
```

### tea.Model implementation

```go
// Init returns the initial commands for the Bubble Tea program.
// Starts the spinner tick and focuses the textarea.
func (m Model) Init() tea.Cmd {
    return tea.Batch(
        textarea.Blink,
        m.spinner.Tick,
        waitForStream(m.streamEvents),
    )
}

// Update handles messages and returns the updated model + commands.
// This is the central dispatch for all TUI events.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
    switch msg := msg.(type) {
    // --- Agent events (from goroutine via streamEvents channel) ---
    case StreamMsg:
        return m.handleStreamMsg(msg)
    case StreamDoneMsg:
        return m.handleStreamDone(msg)
    case StreamErrorMsg:
        return m.handleStreamError(msg)

    // --- User input ---
    case tea.KeyMsg:
        return m.handleKeyMsg(msg)

    // --- Terminal resize ---
    case tea.WindowSizeMsg:
        return m.handleResize(msg)

    // --- Spinner tick ---
    case spinner.TickMsg:
        var cmd tea.Cmd
        m.spinner, cmd = m.spinner.Update(msg)
        return m, cmd

    default:
        return m, nil
    }
}

// View renders the complete TUI layout by composing sub-component views.
func (m Model) View() string {
    if m.width == 0 {
        return "Initializing..."
    }

    editorView := m.renderEditor()
    outputView := m.renderOutput()
    footerView := m.footer.View()

    // Stack: output area fills remaining space, editor at bottom, footer below
    return lipgloss.JoinVertical(
        lipgloss.Top,
        outputView,
        editorView,
        footerView,
    )
}
```

---

## 2. Messages (`msg.go`)

All message types flow through Bubble Tea's `tea.Msg` interface. There are two categories:

1. **Agent events** — delivered from the streaming goroutine via the `streamEvents` channel, then forwarded to `Update` as `tea.Msg`.
2. **System events** — generated by Bubble Tea itself (key presses, window resizes, tickers).

### Agent event messages (wrapped for TUI consumption)

```go
// StreamMsg carries incremental content from the agent's streaming response.
// Populated based on the StreamEvent.Type received from xorllm.
type StreamMsg struct {
    // Type mirrors xorllm.StreamEvent.Type:
    //   "content_block_start" — new content block beginning
    //   "content_block_delta" — text delta in current block
    //   "content_block_stop"  — block complete
    //   "message_delta"       — usage update or stop reason
    //   "message_stop"        — message complete
    //   "error"               — streaming error
    Type string

    // Index identifies which content block (0 = text, 1+ = tool use, thinking)
    Index int

    // Text is the delta text for text-type blocks (content_block_delta)
    Text string

    // ToolCall carries tool invocation info (content_block_start for tool_use)
    ToolCall *ToolCallInfo

    // ToolResult carries tool output (content_block_start for tool_result)
    ToolResult *ToolResultInfo

    // Thinking carries thinking block deltas
    Thinking string

    // Usage carries final token usage (message_delta)
    Usage *xorllm.Usage

    // StopReason indicates why generation stopped (message_delta)
    StopReason string
}

// ToolCallInfo describes a tool invocation from the LLM.
type ToolCallInfo struct {
    ID        string
    Name      string
    Arguments string    // pretty-printed JSON
}

// ToolResultInfo describes a completed tool execution.
type ToolResultInfo struct {
    ToolUseID string
    Name      string
    Output    string
    IsError   bool
}

// StreamDoneMsg signals that streaming has completed normally.
type StreamDoneMsg struct {
    Usage  xorllm.Usage
    Reason string   // stop reason (e.g., "end_turn", "tool_use", "max_tokens")
}

// StreamErrorMsg signals that streaming encountered an error.
type StreamErrorMsg struct {
    Err error
}

// SlashCommandMsg is dispatched when the user enters a /command.
type SlashCommandMsg struct {
    Command string   // without the "/" prefix
    Args    string   // arguments after the command
}

// ThinkingLevelChangedMsg is dispatched when thinking level cycles.
type ThinkingLevelChangedMsg struct {
    Level xorllm.ThinkingLevel
}

// ModelCycledMsg is dispatched when the user cycles to a different model.
type ModelCycledMsg struct {
    Model string
}

// AbortStreamMsg is an internal message to cancel the current stream.
type AbortStreamMsg struct{}

// NewSessionMsg creates a fresh conversation in the TUI.
type NewSessionMsg struct {
    SessionName string
}
```

### How agent events reach the TUI

The `agent_bridge.go` goroutine reads from `xorllm.StreamEvent` channel and sends wrapped `StreamMsg` values to a shared `chan StreamMsg`. The `waitForStream` command (see §5) listens on that channel and converts each received value into a `tea.Msg` delivered to `Update`.

```
Agent.PromptStream() → <-chan StreamEvent
  ↕ goroutine reads & maps
chan StreamMsg (buffered, size=64)
  ↕ waitForStream tea.Cmd reads & converts
tea.Msg → Model.Update()
```

---

## 3. Commands (`commands.go`)

`tea.Cmd` factories for async operations using the Bubble Tea command pattern.

```go
// waitForStream returns a tea.Cmd that listens on the streamEvents channel.
// Each received StreamMsg fires as a tea.Msg on the main loop.
// When the channel is closed or a StreamDoneMsg/StreamErrorMsg is received,
// returns the appropriate terminal message or nil (stops listening).
func waitForStream(ch <-chan StreamMsg) tea.Cmd {
    return func() tea.Msg {
        msg, ok := <-ch
        if !ok {
            return nil  // channel closed, stop
        }
        return msg
    }
}

// startPromptCmd launches the agent stream in a goroutine and returns a cmd
// that connects it to the TUI event loop.
func startPromptCmd(m *Model, prompt string) tea.Cmd {
    return func() tea.Msg {
        // Create a fresh streamEvents channel for this prompt
        streamCh := make(chan StreamMsg, 64)
        m.streamEvents = streamCh
        m.agentRunning = true
        m.abortChan = make(chan struct{})

        // Launch agent stream goroutine
        go m.agentBridge.RunPrompt(m.ctx, prompt, streamCh, m.abortChan)

        // Start waiting for stream events
        return startStreamWaitCmd(m)
    }
}

// startStreamWaitCmd returns a cmd that begins streaming ingestion.
// Must be called after the goroutine is launched.
func startStreamWaitCmd(m *Model) tea.Cmd {
    return waitForStream(m.streamEvents)
}

// abortStreamCmd cancels the current agent stream.
func abortStreamCmd() tea.Cmd {
    return func() tea.Msg {
        return AbortStreamMsg{}
    }
}

// execSlashCmd processes a /command and returns the appropriate msg.
func execSlashCmd(m *Model, input string) tea.Cmd {
    // Parse: extract command name and args
    parts := strings.SplitN(strings.TrimSpace(input), " ", 2)
    cmd := strings.TrimPrefix(parts[0], "/")
    args := ""
    if len(parts) > 1 {
        args = parts[1]
    }
    return func() tea.Msg {
        return SlashCommandMsg{Command: cmd, Args: args}
    }
}

// tickMsg signals a periodic refresh (used for spinner/thinking tick).
type tickMsg time.Time
func tickCmd() tea.Cmd {
    return tea.Tick(time.Second, func(t time.Time) tea.Msg {
        return tickMsg(t)
    })
}
```

---

## 4. Input Editor (`editor.go`)

Wraps Charm's `textarea.Model` with xor-specific extensions (slash command autocomplete, history, `!command` detection).

```go
// Editor wraps textarea.Model with xor-specific editor features.
type Editor struct {
    inner   textarea.Model
    history []string            // input history for ↑↓ cycling
    histIdx int                 // current position in history (-1 = new input)
    draft   string              // saved draft when browsing history
}

// NewEditor creates an editor with xor defaults.
func NewEditor() Editor {
    ta := textarea.New()
    ta.Placeholder = "Send a message to xor... (/? for commands)"
    ta.FocusedStyle = textarea.Style{...}
    ta.ShowLineNumbers = false
    ta.CharLimit = 0         // no limit
    ta.MaxHeight = 10        // max 10 lines, scrolls beyond
    return Editor{
        inner:   ta,
        history: make([]string, 0),
        histIdx: -1,
    }
}

// Submit processes the current input and returns the resulting action.
// Returns nil if input is empty.
func (e *Editor) Submit() tea.Cmd {
    input := strings.TrimSpace(e.inner.Value())
    if input == "" {
        return nil
    }

    // Save to history
    e.history = append(e.history, input)
    e.histIdx = -1
    e.inner.Reset()

    // Route
    if strings.HasPrefix(input, "/") {
        return execSlashCmd(input)
    }
    if strings.HasPrefix(input, "!") {
        return execBangCommand(input)
    }
    return startPromptCmd(input)
}

// HistoryUp cycles backwards through input history.
// Returns the previous input or the current draft.
func (e *Editor) HistoryUp() {
    if len(e.history) == 0 {
        return
    }
    if e.histIdx == -1 {
        e.draft = e.inner.Value()
        e.histIdx = len(e.history) - 1
    } else if e.histIdx > 0 {
        e.histIdx--
    }
    e.inner.SetValue(e.history[e.histIdx])
}

// HistoryDown cycles forward through input history.
func (e *Editor) HistoryDown() {
    if e.histIdx == -1 {
        return
    }
    if e.histIdx < len(e.history)-1 {
        e.histIdx++
        e.inner.SetValue(e.history[e.histIdx])
    } else {
        e.histIdx = -1
        e.inner.SetValue(e.draft)
    }
}
```

### Key handler integration (editor section of `handleKeyMsg`)

```go
func (m *Model) handleEditorKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
    // --- Submit on Enter (without shift) ---
    if key.Matches(msg, m.keymap.Submit) {
        cmd := m.editor.Submit()
        if cmd != nil {
            m.mode = ModeSessionActive
            return m, cmd
        }
        return m, nil
    }

    // --- Newline on Shift+Enter ---
    if key.Matches(msg, m.keymap.NewLine) {
        m.editor.inner.InsertString("\n")
        return m, nil
    }

    // --- History navigation ---
    if key.Matches(msg, m.keymap.HistoryUp) {
        m.editor.HistoryUp()
        return m, nil
    }
    if key.Matches(msg, m.keymap.HistoryDown) {
        m.editor.HistoryDown()
        return m, nil
    }

    // --- Tab (autocomplete) ---
    if key.Matches(msg, m.keymap.Autocomplete) {
        // Dispatch autocomplete handler
        return m.handleAutocomplete()
    }

    // --- Delegate to textarea ---
    var cmd tea.Cmd
    m.editor.inner, cmd = m.editor.inner.Update(msg)
    return m, cmd
}
```

---

## 5. Output Viewport (`output.go`)

Renders the conversation history as a scrollable `viewport.Model`. Each entry is a rendered block (user message, assistant response with markdown, tool output boxes, thinking blocks).

```go
// OutputView renders the conversation output in a scrollable viewport.
type OutputView struct {
    viewport.Model
    entries     []OutputBlock
    showTools   bool                // tool boxes visible/hidden
    showThinking bool               // thinking blocks visible/hidden
    theme       *Theme
    renderer    *MarkdownRenderer    // optional glamour renderer
}

// OutputBlock is a single element in the output scroll area.
type OutputBlock struct {
    Type    OutputBlockType
    Content string         // rendered content string
    Data    any            // optional structured data (e.g., ToolCallEntry)
}

type OutputBlockType int
const (
    BlockUserMessage   OutputBlockType = iota
    BlockAssistantText
    BlockThinking
    BlockToolCall
    BlockToolResult
    BlockSeparator
)

// RenderEntry converts a ConversationEntry into one or more OutputBlocks.
func (ov *OutputView) RenderEntry(entry ConversationEntry) {
    blocks := make([]OutputBlock, 0)

    // User message block
    blocks = append(blocks, OutputBlock{
        Type:    BlockUserMessage,
        Content: ov.renderUserMessage(entry.Role, entry.Content),
    })

    // Assistant text block (with optional markdown rendering)
    if entry.Content != "" {
        rendered := entry.Content
        if ov.renderer != nil {
            rendered = ov.renderer.Render(entry.Content)
        }
        blocks = append(blocks, OutputBlock{
            Type:    BlockAssistantText,
            Content: ov.renderAssistantMessage(rendered),
        })
    }

    // Tool blocks
    for _, tc := range entry.Tools {
        blocks = append(blocks, OutputBlock{
            Type:    BlockToolCall,
            Content: ov.renderToolBox(tc),
            Data:    tc,
        })
    }

    ov.entries = append(ov.entries, blocks...)
}

// renderUserMessage styles a user message block with a "You" header.
func (ov *OutputView) renderUserMessage(role, content string) string {
    header := ov.theme.Colors.Accent.Render("─ You ─")
    body := ov.theme.Colors.Text.Render(wordwrap.String(content, ov.Width-4))
    return lipgloss.JoinVertical(lipgloss.Left, header, body)
}

// renderAssistantMessage styles an assistant response.
func (ov *OutputView) renderAssistantMessage(content string) string {
    header := ov.theme.Colors.Accent.Render("─ xor ─")
    return lipgloss.JoinVertical(lipgloss.Left, header, content)
}

// renderToolBox renders a collapsible tool output box.
func (ov *OutputView) renderToolBox(tc ToolCallEntry) string {
    // Delegates to tools.renderToolBox
    return renderToolBox(tc, ov.theme, ov.showTools)
}

// ScrollToBottom ensures the viewport shows the latest content.
func (ov *OutputView) ScrollToBottom() {
    ov.GotoBottom()
}
```

### Viewport sizing in View()

```go
func (m *Model) renderOutput() string {
    outputHeight := m.height - m.editor.inner.Height() - m.footer.Height() - 2
    if outputHeight < 10 {
        outputHeight = 10
    }
    m.output.Height = outputHeight
    m.output.Width = m.width - 2
    return m.output.View()
}
```

---

## 6. Footer (`footer.go`)

A one-line status bar at the very bottom of the terminal. Shows session info, model, tokens, cost, thinking level, and mode indicator.

```go
// FooterModel renders the status bar at the bottom of the TUI.
type FooterModel struct {
    width    int
    theme    *Theme

    // Dynamic state
    modelName    string
    sessionName  string
    cwd          string
    inputTokens  int
    outputTokens int
    thinkingTokens int
    cost         string          // formatted cost string
    thinking     xorllm.ThinkingLevel
    mode         SessionMode
    agentState   xorllm.AgentState  // idle/thinking/executing/error
    gitBranch    string
}

// View renders the footer as a single styled line:
//   session  │  model  │  thinking  │  tokens  │  cost  │  mode
func (f FooterModel) View() string {
    left := lipgloss.JoinHorizontal(lipgloss.Left,
        f.renderModeIndicator(),
        f.renderSeparator(),
        f.renderSession(),
        f.renderSeparator(),
        f.renderModel(),
        f.renderSeparator(),
        f.renderThinking(),
    )

    right := lipgloss.JoinHorizontal(lipgloss.Right,
        f.renderTokens(),
        f.renderSeparator(),
        f.renderCost(),
    )

    // Fill with background color
    bar := lipgloss.JoinHorizontal(
        lipgloss.Center,
        left,
        strings.Repeat(" ", max(0, f.width - lipgloss.Width(left) - lipgloss.Width(right))),
        right,
    )

    return f.theme.Colors.StatusBar.Render(bar)
}

func (f FooterModel) renderModeIndicator() string {
    switch f.mode {
    case ModeSessionActive:
        return f.theme.Colors.ModeActive.Render("● RUN")
    case ModeSessionNew:
        return f.theme.Colors.ModeNew.Render("● NEW")
    case ModeSessionDone:
        return f.theme.Colors.ModeDone.Render("● DONE")
    case ModeSessionResume:
        return f.theme.Colors.ModeResume.Render("● RESUME")
    case ModeSessionError:
        return f.theme.Colors.ModeError.Render("● ERR")
    }
}

func (f FooterModel) renderSeparator() string {
    return f.theme.Colors.Muted.Render(" │ ")
}

func (f FooterModel) renderSession() string {
    return f.theme.Colors.Text.Render(f.sessionName)
}

func (f FooterModel) renderModel() string {
    return f.theme.Colors.Accent.Render(f.modelName)
}

func (f FooterModel) renderThinking() string {
    switch f.thinking {
    case xorllm.ThinkingNone:
        return f.theme.Colors.ThinkingOff.Render("🧠 off")
    case xorllm.ThinkingLow:
        return f.theme.Colors.ThinkingLow.Render("🧠 low")
    case xorllm.ThinkingMedium:
        return f.theme.Colors.ThinkingMedium.Render("🧠 med")
    case xorllm.ThinkingHigh:
        return f.theme.Colors.ThinkingHigh.Render("🧠 high")
    }
}

func (f FooterModel) renderTokens() string {
    return f.theme.Colors.TokenCount.Render(fmt.Sprintf("▲%d ▼%d",
        f.inputTokens, f.outputTokens))
}

func (f FooterModel) renderCost() string {
    return f.theme.Colors.Cost.Render(f.cost)
}

func (f FooterModel) Height() int {
    return 1  // single line
}
```

---

## 7. Thinking Indicator (`thinking.go`)

A combined spinner + thinking level indicator. When the agent is thinking, shows an animated spinner. When extended thinking is enabled, shows a "thinking" block in the output with dimmed text.

```go
// ThinkingModel tracks the extended thinking state.
type ThinkingModel struct {
    spinner    spinner.Model
    level      xorllm.ThinkingLevel
    active     bool               // true when agent is thinking
    visible    bool               // user toggled visibility
    buffer     strings.Builder    // accumulated thinking text
    output     string             // rendered thinking block
}

// NewThinkingModel creates a default thinking model.
func NewThinkingModel() ThinkingModel {
    s := spinner.New()
    s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
    s.Spinner = spinner.Dot
    return ThinkingModel{
        spinner: s,
        level:   xorllm.ThinkingNone,
        active:  false,
        visible: true,
    }
}

// StartThinking is called when message_delta with thinking starts.
func (t *ThinkingModel) StartThinking(level xorllm.ThinkingLevel) {
    t.active = true
    t.level = level
    t.buffer.Reset()
}

// AddThinking appends a thinking delta.
func (t *ThinkingModel) AddThinking(text string) {
    t.buffer.WriteString(text)
}

// StopThinking finalizes the thinking block.
func (t *ThinkingModel) StopThinking() {
    t.active = false
    if t.buffer.Len() > 0 && t.visible {
        t.output = t.renderThinkingBlock(t.buffer.String())
    }
}

// renderThinkingBlock formats thinking text as dimmed/indented.
func (t *ThinkingModel) renderThinkingBlock(text string) string {
    style := lipgloss.NewStyle().
        Foreground(lipgloss.Color("242")).
        Italme(true).
        Padding(0, 2)
    return style.Render(text)
}
```

### Inline thinking indicator (in output)

```go
// renderInlineThinking renders a "xor is thinking..." line with spinner.
func (m *Model) renderInlineThinking() string {
    if !m.thinking.active {
        return ""
    }
    return fmt.Sprintf("\n  %s xor is thinking...\n", m.spinner.View())
}
```

---

## 8. Collapsible Tool Boxes (`tools.go`)

Each tool execution renders as a color-coded box with header, body, and collapse state.

```go
// ToolBoxSet manages all tool output boxes in the current turn.
type ToolBoxSet struct {
    boxes      []ToolBox
    allVisible bool           // master toggle
}

// ToolBox is a single collapsible tool output.
type ToolBox struct {
    Name      string
    Status    ToolStatus
    Args      string           // formatted arguments
    Output    string           // truncated tool output
    Duration  time.Duration
    Collapsed bool
}

type ToolStatus int
const (
    ToolPending ToolStatus = iota
    ToolRunning
    ToolSuccess
    ToolError
)

// AddPending registers a tool call before it executes.
func (ts *ToolBoxSet) AddPending(name, args string, id string) {
    ts.boxes = append(ts.boxes, ToolBox{
        Name:      name,
        Status:    ToolPending,
        Args:      args,
        Collapsed: false,
    })
}

// Complete updates a tool box with execution results.
func (ts *ToolBoxSet) Complete(id string, output string, isError bool, dur time.Duration) {
    for i := range ts.boxes {
        if ts.boxes[i].ID == id {
            ts.boxes[i].Status = ToolSuccess
            ts.boxes[i].Output = output
            ts.boxes[i].Duration = dur
            if isError {
                ts.boxes[i].Status = ToolError
            }
            break
        }
    }
}

// ToggleVisibility toggles all tool boxes collapsed/expanded.
func (ts *ToolBoxSet) ToggleVisibility() {
    ts.allVisible = !ts.allVisible
    for i := range ts.boxes {
        ts.boxes[i].Collapsed = !ts.allVisible
    }
}
```

### Tool box rendering

```go
// renderToolBox renders a single tool box with header + optional body.
func renderToolBox(tb ToolBox, theme *Theme) string {
    // Determine status color and icon
    var statusColor lipgloss.Color
    var icon string
    switch tb.Status {
    case ToolPending:
        statusColor = theme.Colors.ToolPending
        icon = "○"
    case ToolRunning:
        statusColor = theme.Colors.ToolRunning
        icon = "●"
    case ToolSuccess:
        statusColor = theme.Colors.ToolSuccess
        icon = "✓"
    case ToolError:
        statusColor = theme.Colors.ToolError
        icon = "✗"
    }

    // Build header line
    header := fmt.Sprintf(" %s %s(%s)", icon, tb.Name, tb.Args)
    if tb.Duration > 0 {
        header += fmt.Sprintf(" [%s]", tb.Duration.Round(time.Millisecond))
    }
    headerStyled := lipgloss.NewStyle().
        Foreground(statusColor).
        Bold(true).
        Render(header)

    // Collapse indicator
    collapse := "▾"  // expanded
    if tb.Collapsed {
        collapse = "▸"  // collapsed
    }

    // Assemble box
    var sb strings.Builder
    sb.WriteString(lipgloss.NewStyle().
        Border(lipgloss.RoundedBorder()).
        BorderForeground(statusColor).
        Padding(0, 1).
        Render(collapse + headerStyled))

    if !tb.Collapsed && tb.Output != "" {
        body := lipgloss.NewStyle().
            Foreground(theme.Colors.Text).
            Padding(0, 2).
            Render(tb.Output)
        sb.WriteString("\n" + body)
    }

    return sb.String()
}
```

---

## 9. Agent Bridge (`agent_bridge.go`)

Bridges the synchronous `Agent` API to the asynchronous TUI event channel. Wraps `Agent.PromptStream()` and reads from the `<-chan xorllm.StreamEvent`, converts each event into a `StreamMsg`, and sends it to the TUI's `streamEvents` channel.

```go
// AgentBridge wraps an xoragent.Agent for use by the TUI.
// It runs the agent in a goroutine and emits StreamMsg values onto a channel.
type AgentBridge struct {
    agent    *xoragent.Agent
    messages []xorllm.Message    // accumulated conversation
}

// RunPrompt launches the agent prompt in a goroutine.
// It reads from the StreamEvent channel and emits structured StreamMsg values.
// Cancels via abortChan.
func (ab *AgentBridge) RunPrompt(
    ctx context.Context,
    prompt string,
    out chan<- StreamMsg,
    abort <-chan struct{},
) {
    defer close(out)

    // Create a cancellable context for this prompt
    promptCtx, cancel := context.WithCancel(ctx)
    defer cancel()

    // Listen for abort signal
    go func() {
        select {
        case <-abort:
            cancel()
        case <-promptCtx.Done():
        }
    }()

    // Start the agent stream
    eventCh, err := ab.agent.PromptStream(promptCtx, prompt)
    if err != nil {
        out <- StreamMsg{Type: "error", Text: err.Error()}
        return
    }

    // Accumulate the assistant response for later appending to messages
    var assistantBlocks []xorllm.ContentBlock
    var currentBlock *xorllm.ContentBlock

    for event := range eventCh {
        switch event.Type {
        case "content_block_start":
            if event.ContentBlock != nil {
                currentBlock = event.ContentBlock
                switch event.ContentBlock.Type {
                case xorllm.ContentText:
                    // Start of text block
                case xorllm.ContentToolUse:
                    out <- StreamMsg{
                        Type: "tool_call_start",
                        Index: *event.Index,
                        ToolCall: &ToolCallInfo{
                            ID:        event.ContentBlock.ToolUseID,
                            Name:      event.ContentBlock.ToolName,
                            Arguments: prettyJSON(event.ContentBlock.Input),
                        },
                    }
                case xorllm.ContentThinking:
                    out <- StreamMsg{
                        Type:     "thinking_start",
                        Index:    *event.Index,
                        Thinking: event.ContentBlock.Thinking,
                    }
                }
            }

        case "content_block_delta":
            if event.Delta != nil {
                switch {
                case event.Delta.Text != "":
                    out <- StreamMsg{
                        Type:  "delta",
                        Index: *event.Index,
                        Text:  event.Delta.Text,
                    }
                case event.Delta.Thinking != "":
                    out <- StreamMsg{
                        Type:     "thinking_delta",
                        Index:    *event.Index,
                        Thinking: event.Delta.Thinking,
                    }
                }
            }

        case "content_block_stop":
            // Block complete — flush to assistant blocks
            if currentBlock != nil {
                assistantBlocks = append(assistantBlocks, *currentBlock)
                currentBlock = nil
            }

        case "message_delta":
            if event.Response != nil {
                if event.Response.Usage != (xorllm.Usage{}) {
                    out <- StreamMsg{
                        Type:  "usage",
                        Usage: &event.Response.Usage,
                    }
                }
            }

        case "message_stop":
            // Finalize the assistant message
            ab.messages = append(ab.messages, xorllm.Message{
                Role:    xorllm.RoleAssistant,
                Content: assistantBlocks,
            })
            out <- StreamMsg{Type: "done"}

        case "error":
            out <- StreamMsg{Type: "error", Text: event.Error}

        case "done":
            // Channel naturally closing — already handled by for/range
        }
    }
}

// Helper: pretty-print JSON for display
func prettyJSON(raw json.RawMessage) string {
    if raw == nil {
        return "{}"
    }
    var v any
    if err := json.Unmarshal(raw, &v); err != nil {
        return string(raw)
    }
    pretty, err := json.MarshalIndent(v, "", "  ")
    if err != nil {
        return string(raw)
    }
    return string(pretty)
}
```

---

## 10. App Entry Point (`app.go`)

Creates and runs the `tea.Program` from `main.go`. Detects interactive mode vs print/JSON/RPC modes.

```go
// NewProgram creates a configured Bubble Tea program for interactive mode.
func NewProgram(agent *xoragent.Agent, cfg *Config) *tea.Program {
    ctx, cancel := context.WithCancel(context.Background())

    m := Model{
        ctx:    ctx,
        cancel: cancel,
        agent:  AgentBridge{agent: agent},
        mode:   ModeSessionNew,

        editor:   NewEditor(),
        output:   NewOutputView(loadTheme(cfg)),
        footer:   NewFooterModel(loadTheme(cfg)),
        spinner:  NewThinkingModel().spinner,
        tools:    ToolBoxSet{allVisible: true},
        thinking: NewThinkingModel(),

        streamEvents: make(chan StreamMsg, 64),
        abortChan:    make(chan struct{}),
        config:       TUConfig{
            MaxOutputLines:   1000,
            MaxToolOutputLen: 2000,
            WordWrapWidth:    80,
        },
        theme:   loadTheme(cfg),
        keymap:  DefaultKeyMap(),
    }

    return tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
}
```

### Integration into `main.go`

```go
// In main.go, after building the agent:
if flags.Interactive || isInteractiveTerminal() {
    p := tui.NewProgram(agent, cfg)
    if _, err := p.Run(); err != nil {
        fmt.Fprintf(os.Stderr, "xor: TUI error: %v\n", err)
        os.Exit(1)
    }
} else {
    // Existing print-mode behavior
    resp, err := agent.Prompt(ctx, flags.Prompt)
    // ...
}
```

---

## 11. Theme Integration (`themes.go`)

Resolves theme colors to lipgloss styles. Connects the spec'd [[xor-theme-system]] to Bubble Tea's styling.

```go
// Theme holds resolved lipgloss colors and styles for the TUI.
type Theme struct {
    Name    string
    Colors  ThemeColors
}

type ThemeColors struct {
    // Core UI
    Accent         lipgloss.Color
    Text           lipgloss.Color
    Muted          lipgloss.Color
    Dim            lipgloss.Color
    Success        lipgloss.Color
    Error          lipgloss.Color
    Warning        lipgloss.Color
    Border         lipgloss.Color

    // Mode indicators
    ModeActive     lipgloss.Color
    ModeNew        lipgloss.Color
    ModeDone       lipgloss.Color
    ModeResume     lipgloss.Color
    ModeError      lipgloss.Color

    // Backgrounds
    SelectedBg     lipgloss.Color
    UserMsgBg      lipgloss.Color
    StatusBar      lipgloss.Color

    // Tool boxes
    ToolPending    lipgloss.Color
    ToolRunning    lipgloss.Color
    ToolSuccess    lipgloss.Color
    ToolError      lipgloss.Color

    // Thinking levels (for footer indicator)
    ThinkingOff    lipgloss.Color
    ThinkingLow    lipgloss.Color
    ThinkingMedium lipgloss.Color
    ThinkingHigh   lipgloss.Color

    // Tokens & cost
    TokenCount     lipgloss.Color
    Cost           lipgloss.Color
}

// loadTheme reads the theme from config or returns the built-in dark theme.
func loadTheme(cfg *Config) *Theme {
    if cfg != nil && cfg.Theme != "" {
        // Load from file (see xor-theme-system spec)
        // ...
    }
    return DefaultDarkTheme()
}

// DefaultDarkTheme returns the built-in dark theme.
func DefaultDarkTheme() *Theme {
    return &Theme{
        Name: "dark",
        Colors: ThemeColors{
            Accent:         lipgloss.Color("39"),      // cyan
            Text:           lipgloss.Color("255"),     // white
            Muted:          lipgloss.Color("242"),     // gray
            Dim:            lipgloss.Color("238"),     // dim gray
            Success:        lipgloss.Color("76"),      // green
            Error:          lipgloss.Color("196"),     // red
            Warning:        lipgloss.Color("214"),     // yellow
            StatusBar:      lipgloss.Color("235"),     // dark gray
            ToolPending:    lipgloss.Color("242"),     // gray
            ToolRunning:    lipgloss.Color("39"),      // cyan
            ToolSuccess:    lipgloss.Color("76"),      // green
            ToolError:      lipgloss.Color("196"),     // red
            ThinkingOff:    lipgloss.Color("242"),
            ThinkingLow:    lipgloss.Color("39"),
            ThinkingMedium: lipgloss.Color("214"),
            ThinkingHigh:   lipgloss.Color("196"),
        },
    }
}
```

---

## 12. Keybinding Dispatch (`keybindings.go`)

Maps keypresses to actions following the [[xor-keybindings]] spec.

```go
// KeyMap defines all key bindings for the TUI.
type KeyMap struct {
    // Editor
    Submit       key.Binding
    NewLine      key.Binding
    HistoryUp    key.Binding
    HistoryDown  key.Binding
    Autocomplete key.Binding
    ExternalEditor key.Binding

    // Application
    Quit         key.Binding
    ForceQuit    key.Binding
    AbortStream  key.Binding

    // Model selection
    CycleModel   key.Binding
    ModelSelector key.Binding

    // Thinking
    CycleThinking key.Binding
    ToggleThinkingView key.Binding

    // Tools
    ToggleTools    key.Binding

    // Session
    ResumeSessions key.Binding
    NewSession     key.Binding
}

// DefaultKeyMap returns the default key bindings.
func DefaultKeyMap() KeyMap {
    return KeyMap{
        // Editor
        Submit:         key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "send")),
        NewLine:        key.NewBinding(key.WithKeys("shift+enter"), key.WithHelp("S-enter", "new line")),
        HistoryUp:      key.NewBinding(key.WithKeys("up"), key.WithHelp("↑", "history back")),
        HistoryDown:    key.NewBinding(key.WithKeys("down"), key.WithHelp("↓", "history forward")),
        Autocomplete:   key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "complete")),
        ExternalEditor: key.NewBinding(key.WithKeys("ctrl+g"), key.WithHelp("C-g", "external editor")),

        // Application
        Quit:        key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("C-c", "cancel/quit")),
        ForceQuit:   key.NewBinding(key.WithKeys("ctrl+c", "ctrl+c"), key.WithHelp("C-c C-c", "force quit")),
        AbortStream: key.NewBinding(key.WithKeys("escape"), key.WithHelp("esc", "cancel stream")),

        // Model
        CycleModel:   key.NewBinding(key.WithKeys("ctrl+p"), key.WithHelp("C-p", "cycle model")),
        ModelSelector: key.NewBinding(key.WithKeys("ctrl+l"), key.WithHelp("C-l", "model selector")),

        // Thinking
        CycleThinking:     key.NewBinding(key.WithKeys("shift+tab"), key.WithHelp("S-tab", "cycle thinking")),
        ToggleThinkingView: key.NewBinding(key.WithKeys("ctrl+t"), key.WithHelp("C-t", "toggle thinking")),

        // Tools
        ToggleTools: key.NewBinding(key.WithKeys("ctrl+o"), key.WithHelp("C-o", "toggle tools")),

        // Session
        ResumeSessions: key.NewBinding(key.WithKeys("ctrl+r"), key.WithHelp("C-r", "resume session")),
        NewSession:     key.NewBinding(key.WithKeys("ctrl+n"), key.WithHelp("C-n", "new session")),
    }
}
```

### Key dispatch in Update

```go
func (m *Model) handleKeyMsg(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
    // When streaming, only allow abort/quit
    if m.mode == ModeSessionActive {
        switch {
        case key.Matches(msg, m.keymap.AbortStream):
            close(m.abortChan)
            m.mode = ModeSessionDone
            return m, nil
        case key.Matches(msg, m.keymap.Quit):
            return m, tea.Quit
        default:
            return m, nil
        }
    }

    // Global keys (available in all non-streaming modes)
    switch {
    case key.Matches(msg, m.keymap.ForceQuit):
        // Two Ctrl+C in a row
        return m, tea.Quit
    case key.Matches(msg, m.keymap.Quit):
        // Single Ctrl+C when editor is empty → quit
        if m.editor.inner.Value() == "" {
            return m, tea.Quit
        }
        // Otherwise clear editor
        m.editor.inner.Reset()
        return m, nil
    case key.Matches(msg, m.keymap.CycleModel):
        return m, cycleModelCmd()
    case key.Matches(msg, m.keymap.CycleThinking):
        return m, cycleThinkingCmd()
    case key.Matches(msg, m.keymap.ToggleTools):
        m.tools.ToggleVisibility()
        return m, m.syncOutput()
    case key.Matches(msg, m.keymap.NewSession):
        return m.resetSession(), nil
    case key.Matches(msg, m.keymap.ResumeSessions):
        return m, openSessionListCmd()
    }

    // Delegate to editor keys
    return m.handleEditorKey(msg)
}
```

---

## 13. Stream Event Handler Flow

The streaming flow in detail:

```
User presses Enter
  → editor.Submit() creates startPromptCmd(m, prompt)
  → Update receives startStreamWaitCmd
  → goroutine launches: agent.PromptStream(ctx, prompt)
  → goroutine reads xorllm.StreamEvent → converts to StreamMsg → sends to m.streamEvents
  → waitForStream reads from m.streamEvents → returns StreamMsg as tea.Msg
  → Model.Update handles StreamMsg:

    1. "delta" (text):
       - Append text to currentContent
       - Append to last OutputBlock (or start new assistant block)
       - m.output.SetContent(rendered)
       - m.output.ScrollToBottom()

    2. "tool_call_start":
       - Add pending tool box
       - Set footer agentState = executing

    3. "tool_result":
       - Update tool box with output
       - Set footer agentState = thinking

    4. "thinking_start"/"thinking_delta":
       - Accumulate thinking text
       - Show inline thinking indicator

    5. "usage":
       - Update footer token counts

    6. "done":
       - Finalize conversation entry
       - Set mode = ModeSessionDone
       - Set footer agentState = idle
       - Re-enable editor input

    7. "error":
       - Set mode = ModeSessionError
       - Show error in output
```

---

## 14. Slash Commands

```go
// handleSlashCommand dispatches /commands.
func (m *Model) handleSlashCommand(msg SlashCommandMsg) tea.Cmd {
    switch msg.Command {
    case "new":
        m.resetSession()
        return nil
    case "resume":
        return openSessionListCmd()
    case "model":
        return cycleModelCmd()
    case "thinking":
        return cycleThinkingCmd()
    case "help", "?":
        m.showHelpOverlay()
        return nil
    case "clear":
        m.output.entries = nil
        m.output.SetContent("")
        return nil
    case "compact":
        return startCompactCmd()
    default:
        m.showError(fmt.Sprintf("Unknown command: /%s", msg.Command))
        return nil
    }
}
```

---

## 15. Dependency Graph

```
tui/app.go
  depends on: all other tui files

tui/model.go
  depends on: msg.go, editor.go, output.go, footer.go, thinking.go, tools.go, commands.go, agent_bridge.go, themes.go, keybindings.go

tui/commands.go
  depends on: msg.go

tui/agent_bridge.go
  depends on: msg.go, xoragent, xorllm

tui/editor.go
  depends on: msg.go, keybindings.go

tui/output.go
  depends on: themes.go, tools.go, xorllm (for glamour rendering)

tui/footer.go
  depends on: themes.go, xorllm (for ThinkingLevel)

tui/thinking.go
  depends on: themes.go, xorllm

tui/tools.go
  depends on: themes.go

tui/themes.go
  (standalone)

tui/keybindings.go
  (standalone)
```

---

## 16. Implementation Phases

| Phase | Files | Deliverable |
|-------|-------|-------------|
| 1 | `msg.go`, `model.go`, `commands.go`, `app.go` | Tea skeleton: renders empty layout, handles resize, quits on Ctrl+C |
| 2 | `editor.go` | Textarea input with submit, history, basic key dispatch |
| 3 | `agent_bridge.go` | Goroutine streaming: text deltas rendered in output viewport |
| 4 | `output.go`, `tools.go` | Conversation entries with tool boxes, markdown rendering |
| 5 | `thinking.go` | Thinking indicator, spinner, thinking block rendering |
| 6 | `footer.go` | Status bar with all fields |
| 7 | `keybindings.go`, `themes.go` | Full key dispatch, theme loading, slash commands |
| 8 | Polish | Collapse/expand tools, abort stream, session resume, model cycling |

---

## References

- [[xor-impl-tui-basics]] — Snowball Phase 9 spec
- [[xor-output-display]] — Output rendering spec
- [[xor-editor]] — Input editor spec
- [[xor-cli-modes]] — Mode matrix (interactive, print, JSON, RPC)
- [[xor-keybindings]] — Full keybinding table
- [[xor-theme-system]] — Theme format and color tokens
- [[xor-agent-loop]] — Agent streaming API
- [[pi-feature-spec]] — Upstream pi feature spec
