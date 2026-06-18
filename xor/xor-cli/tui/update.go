package tui

import (
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
)

// ---------------------------------------------------------------------------
// Key bindings
// ---------------------------------------------------------------------------

// keyMap defines the key bindings for the xor TUI.
// Key matching uses the key.NewBinding / key.Matches pattern from bubbles.
type keyMap struct {
	Submit        key.Binding
	Quit          key.Binding
	AbortStream   key.Binding
	NewLine       key.Binding
	HistoryUp     key.Binding
	HistoryDown   key.Binding
	PageUp        key.Binding
	PageDown      key.Binding
	ToggleThinking key.Binding
	ToggleTools   key.Binding
	CycleModel    key.Binding
	CycleThinking key.Binding
}

// defaultKeyMap returns the default set of key bindings.
func defaultKeyMap() keyMap {
	return keyMap{
		Submit: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "submit"),
		),
		Quit: key.NewBinding(
			key.WithKeys("ctrl+c"),
			key.WithHelp("ctrl+c", "quit (twice when empty)"),
		),
		AbortStream: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "abort stream"),
		),
		NewLine: key.NewBinding(
			key.WithKeys("shift+enter"),
			key.WithHelp("shift+enter", "new line"),
		),
		HistoryUp: key.NewBinding(
			key.WithKeys("up"),
			key.WithHelp("↑", "history up"),
		),
		HistoryDown: key.NewBinding(
			key.WithKeys("down"),
			key.WithHelp("↓", "history down"),
		),
		PageUp: key.NewBinding(
			key.WithKeys("pgup"),
			key.WithHelp("pgup", "scroll up"),
		),
		PageDown: key.NewBinding(
			key.WithKeys("pgdown"),
			key.WithHelp("pgdn", "scroll down"),
		),
		ToggleThinking: key.NewBinding(
			key.WithKeys("ctrl+t"),
			key.WithHelp("ctrl+t", "toggle thinking"),
		),
		ToggleTools: key.NewBinding(
			key.WithKeys("ctrl+o"),
			key.WithHelp("ctrl+o", "toggle tool boxes"),
		),
		CycleModel: key.NewBinding(
			key.WithKeys("ctrl+p"),
			key.WithHelp("ctrl+p", "cycle model"),
		),
		CycleThinking: key.NewBinding(
			key.WithKeys("ctrl+shift+t"),
			key.WithHelp("ctrl+shift+t", "cycle thinking level"),
		),
	}
}

// ShortHelp returns key bindings for the short help view.
func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Submit, k.Quit, k.AbortStream}
}

// FullHelp returns key bindings for the full help view.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Submit, k.NewLine, k.Quit},
		{k.AbortStream, k.HistoryUp, k.HistoryDown},
		{k.PageUp, k.PageDown},
		{k.ToggleThinking, k.ToggleTools},
		{k.CycleModel, k.CycleThinking},
	}
}

// ---------------------------------------------------------------------------
// Init
// ---------------------------------------------------------------------------

// Init implements tea.Model.Init.
func (m Model) Init() tea.Cmd {
	var cmds []tea.Cmd
	cmds = append(cmds, textarea.Blink, m.spinner.Tick)

	// Start theme file polling if a theme path is set.
	if m.themePath != "" {
		cmds = append(cmds, themePollCmd())
	}

	return tea.Batch(cmds...)
}

// ---------------------------------------------------------------------------
// Update
// ---------------------------------------------------------------------------

// Update implements tea.Model.Update.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.handleResize()
		return m, nil

	case tea.KeyMsg:
		return m.handleKeyMsg(msg)

	case spinner.TickMsg:
		if m.spinnerActive {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			cmds = append(cmds, cmd)
		}
		return m, tea.Batch(cmds...)

	case StreamMsg:
		return m.handleStreamMsg(msg)

	case ShellCommandMsg:
		m.handleShellCommandCompleted(msg)
		return m, nil

	case ThemePollMsg:
		return m.handleThemePoll()

	default:
		return m, nil
	}
}

// ---------------------------------------------------------------------------
// Resize handler
// ---------------------------------------------------------------------------

func (m *Model) handleResize() {
	// Layout:
	//   [viewport] ← remaining height
	//   [separator] ← 1 line
	//   [footer]   ← 1 line
	//   [editor]   ← ~4 lines (border + prompt + input)
	const (
		separatorHeight = 1
		footerHeight    = 1
		editorMinHeight = 4
	)

	viewportHeight := m.height - separatorHeight - footerHeight - editorMinHeight
	if viewportHeight < 3 {
		viewportHeight = 3
	}

	m.viewport.Width = m.width - 2
	m.viewport.Height = viewportHeight

	// Rebuild glamour renderer with new width.
	renderWidth := m.width - 4 // account for margins
	if renderWidth < 40 {
		renderWidth = 40
	}
	m.updateGlamourWidth(renderWidth)

	// Resize editor.
	m.editor.inner.SetWidth(m.width - 4)

	// Update viewport content after resize.
	m.updateViewport()
}

// ---------------------------------------------------------------------------
// Key message handler
// ---------------------------------------------------------------------------

func (m *Model) handleKeyMsg(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// When streaming or executing a shell command, only allow abort and quit.
	if m.mode == ModeStreaming || m.mode == ModeToolExec || m.mode == ModeShellExec {
		switch {
		case key.Matches(msg, defaultKeyMap().AbortStream):
			if m.mode == ModeShellExec {
				m.shellRunning = false
				m.mode = ModeInput
				m.spinnerActive = false
				return m, nil
			}
			m.abortCurrentStream()
			return m, nil
		case key.Matches(msg, defaultKeyMap().Quit):
			return m, tea.Quit
		default:
			return m, nil
		}
	}

	// Global keys (non-streaming / non-shell).
	switch {
	case key.Matches(msg, defaultKeyMap().Quit):
		return m.handleQuit()
	case key.Matches(msg, defaultKeyMap().PageUp):
		m.viewport.HalfViewUp()
		return m, nil
	case key.Matches(msg, defaultKeyMap().PageDown):
		m.viewport.HalfViewDown()
		return m, nil
	case key.Matches(msg, defaultKeyMap().ToggleThinking):
		m.toggleThinkingCollapse()
		m.updateViewport()
		return m, nil
	case key.Matches(msg, defaultKeyMap().ToggleTools):
		m.toggleAllToolBoxes()
		m.updateViewport()
		return m, nil
	case key.Matches(msg, defaultKeyMap().CycleModel):
		m.cycleModel()
		m.updateViewport()
		return m, nil
	case key.Matches(msg, defaultKeyMap().CycleThinking):
		m.cycleThinking()
		m.updateViewport()
		return m, nil
	}

	// Delegate to editor key handling.
	return m.handleEditorKey(msg)
}

// handleQuit handles the Ctrl+C quit sequence.
// First press when editor is empty: show warning, require second press.
// First press when editor is non-empty: clear editor.
func (m *Model) handleQuit() (tea.Model, tea.Cmd) {
	if m.editor.inner.Value() == "" {
		if m.quitPressed {
			return m, tea.Quit
		}
		m.quitPressed = true
		m.showQuitMsg = true
		return m, nil
	}
	// Clear editor on first Ctrl+C when non-empty.
	m.editor.inner.Reset()
	m.showQuitMsg = false
	return m, nil
}

// handleEditorKey processes key events delegated to the editor.
func (m *Model) handleEditorKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Reset quit warning on any editor input.
	m.showQuitMsg = false
	m.quitPressed = false

	// Submit on Enter.
	if key.Matches(msg, defaultKeyMap().Submit) {
		return m.handleSubmit()
	}

	// Newline on Shift+Enter.
	if key.Matches(msg, defaultKeyMap().NewLine) {
		m.editor.inner.InsertString("\n")
		return m, nil
	}

	// History navigation.
	if key.Matches(msg, defaultKeyMap().HistoryUp) {
		m.editorHistoryUp()
		return m, nil
	}
	if key.Matches(msg, defaultKeyMap().HistoryDown) {
		m.editorHistoryDown()
		return m, nil
	}

	// Default: let the textarea handle it.
	var cmd tea.Cmd
	m.editor.inner, cmd = m.editor.inner.Update(msg)
	return m, cmd
}

// handleSubmit processes the user pressing Enter to submit a prompt.
func (m *Model) handleSubmit() (tea.Model, tea.Cmd) {
	input := strings.TrimSpace(m.editor.inner.Value())
	if input == "" {
		return m, nil
	}

	// Save to history.
	m.editor.history = append(m.editor.history, input)
	m.editor.historyIdx = len(m.editor.history) // point to end

	// Reset editor.
	m.editor.inner.Reset()
	m.showQuitMsg = false
	_ = m.editor.inner.Focus()

	// ── Shell commands (! and !!) ─────────────────────────────────────
	// !!command — execute, show output, do NOT send to LLM.
	if strings.HasPrefix(input, "!!") {
		rest := strings.TrimSpace(input[2:])
		return m.handleShellCommand(rest, false)
	}
	// !command — execute, show output, and feed as context to LLM.
	if strings.HasPrefix(input, "!") {
		rest := strings.TrimSpace(input[1:])
		return m.handleShellCommand(rest, true)
	}

	// ── Normal prompt submission ──────────────────────────────────────
	// Add user entry to conversation.
	m.AddUserEntry(input)

	// Update viewport with the user message.
	m.updateViewport()

	// Start streaming.
	return m, m.startPrompt(input)
}

// ---------------------------------------------------------------------------
// Editor history
// ---------------------------------------------------------------------------

func (m *Model) editorHistoryUp() {
	if len(m.editor.history) == 0 {
		return
	}
	// Save current input if we're starting to browse.
	if m.editor.historyIdx >= len(m.editor.history) {
		// Save the current input as a pending entry at the end.
		m.editor.history = append(m.editor.history, m.editor.inner.Value())
		m.editor.historyIdx = len(m.editor.history) - 1
	}
	if m.editor.historyIdx > 0 {
		m.editor.historyIdx--
		m.editor.inner.SetValue(m.editor.history[m.editor.historyIdx])
		m.editor.inner.SetCursor(len(m.editor.history[m.editor.historyIdx]))
	}
}

func (m *Model) editorHistoryDown() {
	if m.editor.historyIdx < 0 || len(m.editor.history) == 0 {
		return
	}
	m.editor.historyIdx++
	if m.editor.historyIdx >= len(m.editor.history) {
		// Past the end — clear.
		m.editor.historyIdx = len(m.editor.history)
		m.editor.inner.Reset()
	} else {
		m.editor.inner.SetValue(m.editor.history[m.editor.historyIdx])
		m.editor.inner.SetCursor(len(m.editor.history[m.editor.historyIdx]))
	}
}

// ---------------------------------------------------------------------------
// Stream message handler
// ---------------------------------------------------------------------------

func (m *Model) handleStreamMsg(msg StreamMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case "delta":
		return m.handleStreamDelta(msg)

	case "thinking_delta":
		return m.handleStreamThinking(msg)

	case "tool_call":
		return m.handleStreamToolCall(msg)

	case "tool_result":
		return m.handleStreamToolResult(msg)

	case "usage":
		return m.handleStreamUsage(msg)

	case "done":
		return m.handleStreamDone()

	case "error":
		return m.handleStreamError(msg)

	default:
		return m, nil
	}
}

func (m *Model) handleStreamDelta(msg StreamMsg) (tea.Model, tea.Cmd) {
	// Append text to the current streaming entry.
	if m.streamingIdx >= 0 && m.streamingIdx < len(m.entries) {
		m.entries[m.streamingIdx].Text += msg.Text
	}

	// Update viewport content and continue waiting.
	m.updateViewport()
	return m, waitForStream(m.streamEvents)
}

func (m *Model) handleStreamThinking(msg StreamMsg) (tea.Model, tea.Cmd) {
	if m.streamingIdx >= 0 && m.streamingIdx < len(m.entries) {
		m.entries[m.streamingIdx].Thinking += msg.Thinking
	}
	m.updateViewport()
	return m, waitForStream(m.streamEvents)
}

func (m *Model) handleStreamToolCall(msg StreamMsg) (tea.Model, tea.Cmd) {
	tb := ToolBox{
		ID:        msg.ToolCallID,
		ToolName:  msg.ToolName,
		Arguments: msg.ToolInput,
		Status:    ToolPending,
		Collapsed: true,
	}
	m.activeToolBoxes[msg.ToolCallID] = &tb

	// Attach the tool box to the current streaming entry.
	if m.streamingIdx >= 0 && m.streamingIdx < len(m.entries) {
		m.entries[m.streamingIdx].ToolBoxes = append(
			m.entries[m.streamingIdx].ToolBoxes, tb,
		)
	}

	m.updateViewport()
	return m, waitForStream(m.streamEvents)
}

// handleStreamToolResult updates an existing tool box with the
// execution result and continues waiting for more events.
func (m *Model) handleStreamToolResult(msg StreamMsg) (tea.Model, tea.Cmd) {
	if msg.ToolIsError {
		// Update the active tool box state.
		if tb, ok := m.activeToolBoxes[msg.ToolCallID]; ok {
			tb.Status = ToolError
			tb.Output = msg.ToolResult
		}
	} else {
		if tb, ok := m.activeToolBoxes[msg.ToolCallID]; ok {
			tb.Status = ToolSuccess
			tb.Output = msg.ToolResult
		}
	}
	// Mirror the update onto the entry's tool box slice (the one the
	// viewport actually renders).
	if m.streamingIdx >= 0 && m.streamingIdx < len(m.entries) {
		for i, tb := range m.entries[m.streamingIdx].ToolBoxes {
			if tb.ID == msg.ToolCallID {
				if msg.ToolIsError {
					m.entries[m.streamingIdx].ToolBoxes[i].Status = ToolError
				} else {
					m.entries[m.streamingIdx].ToolBoxes[i].Status = ToolSuccess
				}
				m.entries[m.streamingIdx].ToolBoxes[i].Output = msg.ToolResult
				break
			}
		}
	}
	m.updateViewport()
	return m, waitForStream(m.streamEvents)
}

func (m *Model) handleStreamUsage(msg StreamMsg) (tea.Model, tea.Cmd) {
	if msg.Usage != nil {
		m.footer.TokenCount = msg.Usage.OutputTokens
		if msg.Usage.InputTokens > 0 {
			m.footer.TokenCount += msg.Usage.InputTokens
		}
	}
	return m, waitForStream(m.streamEvents)
}

func (m *Model) handleStreamDone() (tea.Model, tea.Cmd) {
	// If the stream was aborted, ignore the "done" message.
	if m.streamAborted {
		m.streamAborted = false
		return m, nil
	}
	m.mode = ModeInput
	m.spinnerActive = false
	m.StopStreaming()
	m.updateViewport()
	return m, nil
}

func (m *Model) handleStreamError(msg StreamMsg) (tea.Model, tea.Cmd) {
	// If the user intentionally aborted the stream, don't show
	// the resulting "context canceled" error as a conversation entry.
	if m.streamAborted {
		m.streamAborted = false
		return m, nil
	}

	// Transition back to input mode so the user can immediately retry.
	m.mode = ModeInput
	m.spinnerActive = false

	// Properly clean up the streaming assistant entry.
	m.StopStreaming()
	m.streamingIdx = -1

	// Nil out stream plumbing so stale references are clear.
	m.streamEvents = nil
	if m.abortChan != nil {
		close(m.abortChan)
		m.abortChan = nil
	}

	// Create an error entry so the user sees what happened.
	errEntry := ConversationEntry{
		Role:        "assistant",
		Text:        "Error: " + msg.Error.Error(),
		HasRendered: true,
		Timestamp:   time.Now(),
	}
	m.entries = append(m.entries, errEntry)

	m.updateViewport()
	return m, nil
}

// ---------------------------------------------------------------------------
// Tool box helpers
// ---------------------------------------------------------------------------

// toggleAllToolBoxes toggles the collapsed state of all tool boxes in all entries.
func (m *Model) toggleAllToolBoxes() {
	for i := range m.entries {
		for j := range m.entries[i].ToolBoxes {
			m.entries[i].ToolBoxes[j].Collapsed = !m.entries[i].ToolBoxes[j].Collapsed
		}
	}
}

// toggleThinkingCollapse toggles the thinking collapse state for all assistant
// entries that have thinking content.
func (m *Model) toggleThinkingCollapse() {
	for i := range m.entries {
		if m.entries[i].Role == "assistant" && m.entries[i].Thinking != "" {
			m.entries[i].ThinkingCollapsed = !m.entries[i].ThinkingCollapsed
		}
	}
}
