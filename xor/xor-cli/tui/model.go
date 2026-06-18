// Package tui implements the Bubble Tea terminal UI for xor.
//
// Layout (bottom-to-top):
//
//	[ viewport — scrolling output area ]         ← flexible height
//	[ thin separator line ]                      ← lipgloss border
//	[ footer — model | tokens | thinking | cwd ] ← 1 line
//	[ editor — "> " prompt + textarea input ]    ← ~3 lines
//
// The viewport renders ConversationEntry values (user + assistant turns).
// During streaming, text is appended as plain text (fast path). When the
// stream completes, the assistant entry is re-rendered through glamour for
// proper markdown formatting.
//
// Phase 1: text streaming only. Tool calls are displayed as informational
// boxes — execution happens in a subsequent phase.
package tui

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	agentcontext "github.com/earendil-works/xor/xor-agent/context"
	"github.com/earendil-works/xor/xor-agent/prompts"
	"github.com/earendil-works/xor/xor-agent/skills"
	xorllm "github.com/earendil-works/xor/xor-llm"
	xoragent "github.com/earendil-works/xor/xor-agent"

	"github.com/charmbracelet/lipgloss"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
)

// ---------------------------------------------------------------------------
// Mode
// ---------------------------------------------------------------------------

// Mode represents the TUI's operational mode.
type Mode int

const (
	// ModeInput — the user can type and submit prompts.
	ModeInput Mode = iota
	// ModeStreaming — the agent is generating a response.
	ModeStreaming
	// ModeToolExec — tools are being executed (Phase 2).
	ModeToolExec
	// ModeShellExec — a shell command (!) is being executed.
	ModeShellExec
	// ModeError — an unrecoverable error occurred.
	ModeError
)

// ---------------------------------------------------------------------------
// StreamMsg — events from the agent bridge goroutine
// ---------------------------------------------------------------------------

// StreamMsg carries a streaming event from the agent goroutine to the
// Bubble Tea update loop. The Type field determines which other fields
// are populated.
//
// Event types:
//   - "delta"           — text delta to append
//   - "thinking_delta"  — thinking block delta
//   - "tool_call"       — tool call appeared (complete, non-streamed)
//   - "tool_result"     — tool execution completed; ToolResult holds the
//                          text content, ToolIsError indicates failure
//   - "usage"           — token usage update
//   - "done"            — stream complete
//   - "error"           — stream error
type StreamMsg struct {
	Type         string
	Text         string
	Thinking     string
	ToolCallID   string
	ToolName     string
	ToolInput    string
	ToolResult   string
	ToolIsError  bool
	Error        error
	Usage        *xorllm.Usage
}

// ---------------------------------------------------------------------------
// ShellCommandMsg — result of a shell command executed via ! / !!
// ---------------------------------------------------------------------------

// ShellCommandMsg is sent when a shell command (!command or !!command)
// has finished executing. The SendToLLM flag indicates whether the output
// should be injected into the agent's message history as context.
type ShellCommandMsg struct {
	Output    string
	Error     error
	Command   string
	SendToLLM bool
}

// ---------------------------------------------------------------------------
// ToolStatus — lifecycle of a tool call
// ---------------------------------------------------------------------------

type ToolStatus int

const (
	ToolPending ToolStatus = iota
	ToolRunning
	ToolSuccess
	ToolError
)

func (s ToolStatus) String() string {
	switch s {
	case ToolPending:
		return "pending"
	case ToolRunning:
		return "running"
	case ToolSuccess:
		return "success"
	case ToolError:
		return "error"
	default:
		return "unknown"
	}
}

// ---------------------------------------------------------------------------
// ToolBox — a single tool-call display box
// ---------------------------------------------------------------------------

type ToolBox struct {
	ID        string
	ToolName  string
	Arguments string
	Output    string
	Status    ToolStatus
	Collapsed bool
}

// ---------------------------------------------------------------------------
// ConversationEntry — one turn in the conversation
// ---------------------------------------------------------------------------

type ConversationEntry struct {
	Role        string // "user" or "assistant"
	Text        string // plain text (accumulated during streaming)
	Rendered    string // glamour-rendered markdown (set on completion)
	Thinking    string
	ThinkingCollapsed bool // collapse state for the thinking block
	ToolBoxes   []ToolBox
	IsStreaming bool
	HasRendered bool
	Timestamp   time.Time
}

// ---------------------------------------------------------------------------
// EditorModel — wraps textarea with history
// ---------------------------------------------------------------------------

type EditorModel struct {
	inner      textarea.Model
	history    []string
	historyIdx int // -1 = new input; 0..len-1 = browsing history
	prompt     string
}

// NewEditor creates an editor with the given prompt string.
func NewEditor(prompt string) EditorModel {
	ta := textarea.New()
	ta.Prompt = prompt
	ta.Placeholder = "Type a message... (Enter to send, Esc to abort)"
	ta.ShowLineNumbers = false
	ta.CharLimit = 0
	ta.Focus()

	ta.KeyMap.InsertNewline.Unbind() // Enter submits instead of newline
	// Shift+Enter for newline is handled by key binding

	return EditorModel{
		inner:      ta,
		history:    make([]string, 0),
		historyIdx: -1,
		prompt:     prompt,
	}
}

// ---------------------------------------------------------------------------
// FooterModel — status bar
// ---------------------------------------------------------------------------

type FooterModel struct {
	ModelName   string
	TokenCount  int
	Thinking    string
	CWD         string
	Visible     bool
}

// ---------------------------------------------------------------------------
// Styles — all lipgloss styles
// ---------------------------------------------------------------------------

// Styles holds the complete set of lipgloss styles used throughout the TUI.
type Styles struct {
	// Base
	Base lipgloss.Style

	// Separator
	Separator lipgloss.Style

	// Role labels
	UserLabel      lipgloss.Style
	AssistantLabel lipgloss.Style

	// Content
	UserContent    lipgloss.Style
	AssistantContent lipgloss.Style

	// Status
	ErrorStyle   lipgloss.Style
	WarningStyle lipgloss.Style
	MutedStyle   lipgloss.Style

	// Thinking
	ThinkingStyle lipgloss.Style

	// Editor / prompt
	EditorStyle lipgloss.Style
	FooterStyle lipgloss.Style
	PromptStyle lipgloss.Style

	// Tool boxes
	ToolBoxBorder lipgloss.Style
	ToolPending   lipgloss.Style
	ToolRunning   lipgloss.Style
	ToolSuccess   lipgloss.Style
	ToolError     lipgloss.Style
	ToolTitle     lipgloss.Style
	ToolBody      lipgloss.Style
}

// NewStyles creates the default style set.
func NewStyles() Styles {
	subtle := lipgloss.AdaptiveColor{Light: "#999", Dark: "#555"}
	accent := lipgloss.AdaptiveColor{Light: "#1a6b8a", Dark: "#4fb3d4"}
	green := lipgloss.AdaptiveColor{Light: "#2d7d3f", Dark: "#5cb85c"}
	red := lipgloss.AdaptiveColor{Light: "#b33", Dark: "#f55"}
	orange := lipgloss.AdaptiveColor{Light: "#c85", Dark: "#e90"}
	foreground := lipgloss.AdaptiveColor{Light: "#1a1a1a", Dark: "#e0e0e0"}
	background := lipgloss.AdaptiveColor{Light: "#fafafa", Dark: "#1e1e2e"}

	return Styles{
		Base: lipgloss.NewStyle().
			Foreground(foreground).
			Background(background),

		Separator: lipgloss.NewStyle().
			Foreground(subtle).
			MarginTop(0).
			MarginBottom(0),

		UserLabel: lipgloss.NewStyle().
			Foreground(accent).
			Bold(true).
			MarginTop(0).
			MarginBottom(0),

		AssistantLabel: lipgloss.NewStyle().
			Foreground(green).
			Bold(true).
			MarginTop(0).
			MarginBottom(0),

		UserContent: lipgloss.NewStyle().
			Foreground(foreground).
			MarginLeft(2).
			MarginBottom(0),

		AssistantContent: lipgloss.NewStyle().
			Foreground(foreground).
			MarginLeft(2).
			MarginBottom(0),

		ErrorStyle: lipgloss.NewStyle().
			Foreground(red).
			Bold(true),

		WarningStyle: lipgloss.NewStyle().
			Foreground(orange),

		MutedStyle: lipgloss.NewStyle().
			Foreground(subtle),

		ThinkingStyle: lipgloss.NewStyle().
			Foreground(subtle).
			Italic(true),

		EditorStyle: lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(subtle).
			MarginTop(0),

		FooterStyle: lipgloss.NewStyle().
			Foreground(subtle).
			Background(background),

		PromptStyle: lipgloss.NewStyle().
			Foreground(accent).
			Bold(true),

		ToolBoxBorder: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			MarginLeft(4).
			MarginTop(0).
			MarginBottom(0).
			Padding(0, 1),

		ToolPending: lipgloss.NewStyle().
			Foreground(subtle),

		ToolRunning: lipgloss.NewStyle().
			Foreground(accent),

		ToolSuccess: lipgloss.NewStyle().
			Foreground(green),

		ToolError: lipgloss.NewStyle().
			Foreground(red),

		ToolTitle: lipgloss.NewStyle().
			Bold(true),

		ToolBody: lipgloss.NewStyle().
			Foreground(foreground),
	}
}

// ---------------------------------------------------------------------------
// Model — the top-level Bubble Tea model
// ---------------------------------------------------------------------------

// Model is the root Bubble Tea model for the xor TUI.
type Model struct {
	// Dependencies
	agent *xoragent.Agent
	ctx   context.Context

	// UI components
	editor   EditorModel
	viewport viewport.Model
	spinner  spinner.Model
	footer   FooterModel

	// Conversation
	entries        []ConversationEntry
	streamingIdx   int // index into entries that is currently being streamed; -1 = none

	// Stream plumbing
	streamEvents  chan StreamMsg
	mode          Mode
	abortChan     chan struct{}
	streamAborted bool // set by abortCurrentStream; suppresses "context canceled" error entries

	// Tool boxes in-flight
	activeToolBoxes map[string]*ToolBox

	// Key handling
	quitPressed bool
	showQuitMsg bool

	// Window dimensions
	width  int
	height int

	// Configuration
	modelName string
	models    []xorllm.Model // available models for Ctrl+P cycling; empty = no cycling
	modelIdx  int            // index into models for the current model
	cwd       string

	// Thinking config
	thinking xorllm.ThinkingLevel

	// Discovered resources (from agent.RefreshDiscoveries or
	// RunOptions). Surfaces in the welcome screen.
	loadedSkills          []skills.Skill
	loadedContextFiles    []agentcontext.ContextFile
	loadedPromptTemplates []prompts.PromptTemplate

	// Animation
	spinnerActive bool

	// Shell command state
	shellRunning   bool
	shellCmd       string
	shellOutput    string
	shellSendToLLM bool

	// Theme system
	theme        Theme
	themePath    string
	themeModTime time.Time

	// Styles
	styles Styles

	// Glamour renderer (reused, expensive to create per-entry).
	// Only accessed from Bubble Tea's single Update/View goroutine.
	glamourRenderer *glamour.TermRenderer
}

// NewModel creates a fully initialized Model ready for tea.NewProgram.
//
// models is the list of available models for Ctrl+P cycling. Pass nil or
// an empty slice to disable model cycling.
// thinking is the initial thinking level for the session; pass
// xorllm.ThinkingNone to disable thinking.
// loadedSkills, loadedContextFiles, loadedPromptTemplates surface
// in the welcome screen so the user can see what was discovered at
// startup. They are display-only; the actual loader caches live on
// the Agent and are updated by RefreshDiscoveries / buildSystemPrompt.
func NewModel(
	agent *xoragent.Agent,
	modelName, cwd string,
	models []xorllm.Model,
	thinking xorllm.ThinkingLevel,
	loadedSkills []skills.Skill,
	loadedContextFiles []agentcontext.ContextFile,
	loadedPromptTemplates []prompts.PromptTemplate,
) Model {
	ctx := context.Background()

	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("#4fb3d4"))

	vp := viewport.New(80, 24)
	vp.Style = lipgloss.NewStyle().Padding(0, 1)

	// Find the index of the initial model in the provided list.
	startIdx := 0
	if len(models) > 0 {
		for i, m := range models {
			if m.ID == modelName {
				startIdx = i
				break
			}
		}
	}

	m := Model{
		agent:           agent,
		ctx:             ctx,
		editor:          NewEditor("> "),
		viewport:        vp,
		spinner:         s,
		footer:          FooterModel{ModelName: modelName, Thinking: string(thinking), CWD: cwd, Visible: true},
		entries:         make([]ConversationEntry, 0),
		streamingIdx:    -1,
		streamEvents:    nil,
		mode:            ModeInput,
		abortChan:       nil,
		activeToolBoxes: make(map[string]*ToolBox),
		quitPressed:     false,
		showQuitMsg:     false,
		width:           80,
		height:          24,
		modelName:       modelName,
		models:          models,
		modelIdx:        startIdx,
		cwd:             cwd,
		thinking:        thinking,
		loadedSkills:    loadedSkills,
		loadedContextFiles: loadedContextFiles,
		loadedPromptTemplates: loadedPromptTemplates,
		spinnerActive:   false,
		shellRunning:    false,
		shellCmd:        "",
		shellOutput:     "",
		shellSendToLLM:  false,
		theme:           DarkTheme(),
		themePath:       "",
		themeModTime:    time.Time{},
		styles:          NewStyles(),
	}

	// Set up glamour renderer with a reasonable default width.
	m.updateGlamourWidth(78)

	return m
}

// updateGlamourWidth rebuilds the glamour renderer for the given column width.
func (m *Model) updateGlamourWidth(width int) {

	r, err := glamour.NewTermRenderer(
		glamour.WithAutoStyle(),
		glamour.WithWordWrap(width),
	)
	if err != nil {
		// Fallback: disable glamour by storing nil; view code handles this.
		m.glamourRenderer = nil
		return
	}
	m.glamourRenderer = r
}

// renderMarkdown renders markdown text using glamour.
// Falls back to plain text if the renderer is unavailable.
func (m *Model) renderMarkdown(text string) string {
	if m.glamourRenderer == nil || text == "" {
		return text
	}

	out, err := m.glamourRenderer.Render(text)
	if err != nil {
		return text
	}
	return out
}

// ---------------------------------------------------------------------------
// Model helpers
// ---------------------------------------------------------------------------

// AddUserEntry adds a user message as a ConversationEntry and re-renders.
func (m *Model) AddUserEntry(text string) {
	entry := ConversationEntry{
		Role:        "user",
		Text:        text,
		HasRendered: true,
		Timestamp:   time.Now(),
	}
	m.entries = append(m.entries, entry)
	m.streamingIdx = -1
}

// StartAssistantEntry creates a new assistant entry for streaming into.
// Returns its index in m.entries.
func (m *Model) StartAssistantEntry() int {
	entry := ConversationEntry{
		Role:        "assistant",
		Text:        "",
		IsStreaming: true,
		HasRendered: false,
		Timestamp:   time.Now(),
	}
	m.entries = append(m.entries, entry)
	m.streamingIdx = len(m.entries) - 1
	return m.streamingIdx
}

// StopStreaming marks the streaming entry as complete and renders it.
func (m *Model) StopStreaming() {
	if m.streamingIdx >= 0 && m.streamingIdx < len(m.entries) {
		m.entries[m.streamingIdx].IsStreaming = false
		m.entries[m.streamingIdx].Rendered = m.renderMarkdown(
			m.entries[m.streamingIdx].Text,
		)
		m.entries[m.streamingIdx].HasRendered = true
	}
	m.streamingIdx = -1
}

// updateViewport rebuilds the viewport content from all entries and scrolls down.
func (m *Model) updateViewport() {
	m.viewport.SetContent(m.buildViewportContent())
	m.viewport.GotoBottom()
}

// buildViewportContent renders all conversation entries into a single string.
func (m *Model) buildViewportContent() string {
	var b strings.Builder
	for i, entry := range m.entries {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(m.renderEntry(entry))
	}
	return b.String()
}

// renderEntry renders a single ConversationEntry to a string.
func (m *Model) renderEntry(entry ConversationEntry) string {
	var b strings.Builder

	// Role label
	if entry.Role == "user" {
		b.WriteString(m.styles.UserLabel.Render("╺━ You ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━") + "\n")
	} else {
		b.WriteString(m.styles.AssistantLabel.Render("╺━ xor ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━") + "\n")
	}

	// Content
	if entry.Role == "assistant" && entry.IsStreaming {
		// Plain text during streaming (fast path)
		if entry.Text != "" {
			b.WriteString(m.styles.AssistantContent.Render(entry.Text))
		}
		// Render thinking content (collapsible) if present
		if entry.Thinking != "" {
			b.WriteString(RenderThinking(
				entry.Thinking,
				entry.ThinkingCollapsed,
				m.styles,
			))
		}
	} else if entry.Role == "assistant" && entry.HasRendered {
		if entry.Rendered != "" {
			b.WriteString(entry.Rendered)
		} else if entry.Text != "" {
			b.WriteString(m.styles.AssistantContent.Render(entry.Text))
		}
		// Render thinking content (collapsible) for completed entries.
		if entry.Thinking != "" {
			b.WriteString(RenderThinking(
				entry.Thinking,
				entry.ThinkingCollapsed,
				m.styles,
			))
		}
	} else if entry.Role == "user" {
		if entry.Text != "" {
			b.WriteString(m.styles.UserContent.Render(entry.Text) + "\n")
		}
	}

	// Tool boxes for this entry
	for _, tb := range entry.ToolBoxes {
		b.WriteString(renderToolBox(tb, m.styles))
	}

	return b.String()
}

// ---------------------------------------------------------------------------
// streamTick — Tea command that bridges the event channel
// ---------------------------------------------------------------------------

// waitForStream returns a tea.Cmd that reads from the streamEvents channel
// once and returns the received value. If the channel is closed without
// producing a message, it returns an error StreamMsg so the TUI does not
// get stuck in ModeStreaming (Bubble Tea silently drops nil messages).
func waitForStream(ch <-chan StreamMsg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			// Channel closed without a message — the bridge likely panicked.
			return StreamMsg{
				Type: "error",
				Error: fmt.Errorf("stream closed unexpectedly — connection lost or bridge crashed"),
			}
		}
		return msg
	}
}

// startPrompt sets up streaming for a new prompt and returns the tea.Cmd
// that bridges events. Called synchronously inside Update (not wrapped in
// a closure), so there is no race on Model fields.
func (m *Model) startPrompt(prompt string) tea.Cmd {
	streamCh := make(chan StreamMsg, 64)
	m.streamEvents = streamCh
	m.abortChan = make(chan struct{})
	m.streamAborted = false
	m.mode = ModeStreaming
	m.spinnerActive = true

	// Create the assistant entry for streaming into.
	m.StartAssistantEntry()

	// Launch the bridge goroutine with the abort channel.
	bridge := NewAgentBridge(m.agent)
	go bridge.RunPrompt(m.ctx, prompt, streamCh, m.abortChan)

	return waitForStream(m.streamEvents)
}

// cycleModel switches to the next available model in the models list.
// Updates the agent, the in-memory model name, and the footer display.
// If no models are configured, this is a no-op.
func (m *Model) cycleModel() {
	if len(m.models) == 0 {
		return
	}
	m.modelIdx = (m.modelIdx + 1) % len(m.models)
	newModel := m.models[m.modelIdx].ID
	m.modelName = newModel
	m.agent.SetModel(newModel)
	m.footer.ModelName = newModel
}

// cycleThinking advances the thinking level and pushes the new value
// to the agent. The order is: none → low → medium → high → none.
func (m *Model) cycleThinking() {
	next := map[xorllm.ThinkingLevel]xorllm.ThinkingLevel{
		xorllm.ThinkingNone:   xorllm.ThinkingLow,
		xorllm.ThinkingLow:    xorllm.ThinkingMedium,
		xorllm.ThinkingMedium: xorllm.ThinkingHigh,
		xorllm.ThinkingHigh:   xorllm.ThinkingNone,
		"":                    xorllm.ThinkingLow, // treat empty as none
	}
	m.thinking = next[m.thinking]
	m.agent.SetThinking(m.thinking)
	m.footer.Thinking = string(m.thinking)
}

// abortCurrentStream cancels an in-progress stream by closing the abort channel.
// This is called when the user presses Escape during streaming.
// We set streamAborted so that the subsequent "context canceled" error from
// the bridge is not shown as a conversation error entry.
func (m *Model) abortCurrentStream() {
	if m.abortChan != nil {
		close(m.abortChan)
		m.abortChan = nil
	}
	m.streamEvents = nil
	m.mode = ModeInput
	m.spinnerActive = false
	m.StopStreaming()
	m.streamAborted = true
	m.updateViewport()
}

// ---------------------------------------------------------------------------
// Shell command (! / !!)
// -------------------------------------------------------------------------

// handleShellCommand executes a shell command asynchronously and returns a
// tea.Cmd that will deliver a ShellCommandMsg when complete.
//
// When sendToLLM is true (!prefix), the command output is injected into the
// agent's message history as context for the next LLM prompt.
// When false (!!prefix), the output is displayed to the user only.
func (m *Model) handleShellCommand(cmd string, sendToLLM bool) (tea.Model, tea.Cmd) {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return m, nil
	}

	m.shellRunning = true
	m.shellCmd = cmd
	m.shellSendToLLM = sendToLLM
	m.mode = ModeShellExec
	m.spinnerActive = true

	// Add a user entry showing the command.
	m.AddUserEntry(fmt.Sprintf("$ %s", cmd))
	m.updateViewport()

	// Work directory for the command.
	workDir := m.cwd
	if workDir == "" {
		workDir = "."
	}

	return m, func() tea.Msg {
		var stdout, stderr bytes.Buffer

		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		execCmd := exec.CommandContext(ctx, "bash", "-c", cmd)
		execCmd.Dir = workDir
		execCmd.Stdout = &stdout
		execCmd.Stderr = &stderr

		err := execCmd.Run()

		output := stdout.String()
		if stderr.Len() > 0 {
			if output != "" {
				output += "\n"
			}
			output += stderr.String()
		}

		if ctx.Err() == context.DeadlineExceeded {
			output += "\n[command timed out after 30s]"
		}

		return ShellCommandMsg{
			Output:    output,
			Error:     err,
			Command:   cmd,
			SendToLLM: sendToLLM,
		}
	}
}

// handleShellCommandCompleted processes the result of a shell command.
func (m *Model) handleShellCommandCompleted(msg ShellCommandMsg) {
	m.shellRunning = false
	m.mode = ModeInput
	m.spinnerActive = false

	// Build a tool box for the command output.
	tb := ToolBox{
		ID:        fmt.Sprintf("shell-%d", time.Now().UnixNano()),
		ToolName:  fmt.Sprintf("$ %s", msg.Command),
		Output:    msg.Output,
		Status:    ToolSuccess,
		Collapsed: false,
	}
	if msg.Error != nil {
		tb.Status = ToolError
		if msg.Output != "" {
			tb.Output = fmt.Sprintf("exit: %v\n%s", msg.Error, msg.Output)
		} else {
			tb.Output = fmt.Sprintf("exit: %v", msg.Error)
		}
	}

	// Attach to the most recent entry (the user entry we just created).
	if len(m.entries) > 0 {
		m.entries[len(m.entries)-1].ToolBoxes = append(
			m.entries[len(m.entries)-1].ToolBoxes, tb,
		)
	}

	// If sendToLLM, inject the command output into the agent's message
	// history as a user message so it becomes context for the next prompt.
	if msg.SendToLLM && msg.Output != "" {
		contextMsg := xorllm.Message{
			Role: xorllm.RoleUser,
			Content: []xorllm.ContentBlock{
				{
					Type: xorllm.ContentText,
					Text: fmt.Sprintf(
						"Output of `%s`:\n```\n%s\n```",
						msg.Command, msg.Output,
					),
				},
			},
		}
		m.agent.AppendMessages(contextMsg)
	}

	m.updateViewport()
}
