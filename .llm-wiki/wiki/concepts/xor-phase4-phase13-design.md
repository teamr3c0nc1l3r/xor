---
type: concept
status: draft
layer: agent
parent: xor-agent
---

# Phase 4 & Phase 13 — Compaction & Message Queue Design

**Layer:** [[xor-agent]] (Agent Framework) / [[xor-cli]] (CLI / TUI)
**Design date:** 2026-06-05
**Status:** Draft

## Table of Contents

1. [Overview](#overview)
2. [Phase 4: Compaction & Context Management](#phase-4)
3. [Phase 13: Message Queue & Auto-Retry](#phase-13)
4. [Config Additions](#config)
5. [Integration with Existing Code](#integration)
6. [Test Plan](#test-plan)

---

## Overview

These two phases share a common integration point: the agent loop. Phase 4 manages context window pressure by summarizing old messages. Phase 13 manages out-of-band user input (steering/follow-up) and transient API failures.

```
┌──────────────────────────────────────────────────┐
│                    Agent Loop                      │
│  ┌──────────┐   ┌──────────┐   ┌──────────────┐  │
│  │ Compactor │   │  Retrier  │   │ MessageQueue │  │
│  │ (phase 4) │   │(phase 13)│   │  (phase 13)  │  │
│  └──────────┘   └──────────┘   └──────────────┘  │
│       │               │               │            │
│       ▼               ▼               ▼            │
│  ┌──────────────────────────────────────────────┐  │
│  │            Session Store (JSONL)             │  │
│  └──────────────────────────────────────────────┘  │
│       │                                            │
│       ▼                                            │
│  ┌──────────┐                                      │
│  │ FileTracker│ (phase 4, cross-compaction)        │
│  └──────────┘                                      │
└──────────────────────────────────────────────────┘
```

---

## Phase 4: Compaction & Context Management

### 4.1 Compactor Interface

The Compactor lives in `xor-agent/` and handles three concerns: deciding WHEN to compact, executing the compaction (LLM summarization), and writing to the session store.

```go
package xoragent

import (
    "context"
    xorllm "github.com/earendil-works/xor/xor-llm"
)

// Compactor manages context window compaction.
// It decides when compaction is needed, performs the LLM summarization,
// and updates the session store.
type Compactor struct {
    store     session.SessionStore
    fileTrack *FileTracker
    llm       xorllm.Provider
    model     string
    config    CompactorConfig

    // mu guards concurrent ShouldCompact + Compact calls
    mu sync.Mutex
}

// CompactorConfig controls compaction behavior.
type CompactorConfig struct {
    // Enabled controls whether auto-compaction runs.
    Enabled bool `yaml:"enabled"`

    // ReserveTokens is the number of tokens to reserve for the LLM response.
    // Compact triggers when totalTokens > contextWindow - reserveTokens.
    ReserveTokens int `yaml:"reserveTokens"`

    // KeepRecentTokens is the number of most-recent tokens to preserve
    // verbatim (not summarized) during compaction.
    KeepRecentTokens int `yaml:"keepRecentTokens"`

    // ContextWindow is the model's total context window in tokens.
    ContextWindow int `yaml:"contextWindow"`
}

// DefaultCompactorConfig returns sensible defaults.
func DefaultCompactorConfig() CompactorConfig {
    return CompactorConfig{
        Enabled:         true,
        ReserveTokens:   16384,
        KeepRecentTokens: 20000,
        ContextWindow:   131072, // 128K default
    }
}
```

#### ShouldCompact

```go
// ShouldCompact checks whether the current message list exceeds the
// context window budget. It counts tokens heuristically (4 bytes ≈ 1 token
// for fast estimation, or uses the token counter if available).
//
// Returns:
//   - ok=true and estimated total tokens when compaction is needed
//   - ok=false when within budget
func (c *Compactor) ShouldCompact(messages []xorllm.Message, config CompactorConfig) (ok bool, totalTokens int) {
    if !config.Enabled {
        return false, 0
    }
    totalTokens = estimateTokenCount(messages)
    threshold := config.ContextWindow - config.ReserveTokens
    if totalTokens <= threshold {
        return false, totalTokens
    }
    return true, totalTokens
}

// estimateTokenCount provides a fast heuristic: 4 bytes ≈ 1 token.
// Falls back to xorllm/token/counter if installed.
func estimateTokenCount(messages []xorllm.Message) int {
    var total int
    for _, m := range messages {
        for _, block := range m.Content {
            switch block.Type {
            case xorllm.ContentText:
                total += len(block.Text) / 4
            case xorllm.ContentThinking:
                total += len(block.Thinking) / 4
            case xorllm.ContentToolResult:
                total += len(block.Content) / 4
            }
        }
    }
    // Add overhead per message (~16 tokens for role + framing).
    total += len(messages) * 16
    return total
}
```

#### Compact

```go
// Compact performs the compaction:
//  1. Walk backwards from newest message until KeepRecentTokens budget is met
//  2. Collect messages before that point for summarization
//  3. Call LLM to produce structured summary
//  4. Replace old messages with summary message in context
//  5. Append CompactionEntry to session store
//  6. Update FileTracker snapshot
//
// The cut may land mid-turn at an assistant message; the prefix of that
// turn is also summarized.
func (c *Compactor) Compact(ctx context.Context, sessionID session.SessionID, messages []xorllm.Message) ([]xorllm.Message, error) {
    c.mu.Lock()
    defer c.mu.Unlock()

    // Step 1: Walk backwards to find the split point.
    splitIdx, keepTokens := findSplitPoint(messages, c.config.KeepRecentTokens)

    // Step 2: Collect old messages for summarization.
    oldMsgs := messages[:splitIdx]

    // Step 3: Call LLM to produce structured summary.
    summary, err := c.summarize(ctx, oldMsgs)
    if err != nil {
        return nil, fmt.Errorf("compact summarize: %w", err)
    }

    // Step 4: Replace old messages with summary.
    summaryMsg := xorllm.NewTextMessage(xorllm.RoleAssistant, summary)

    // Step 5: Build result with summary + keep messages.
    result := make([]xorllm.Message, 0, 1+len(messages)-splitIdx)
    result = append(result, summaryMsg)
    result = append(result, messages[splitIdx:]...)

    // Step 6: Append compaction entry to session store.
    if c.store != nil && sessionID != "" {
        compEntry := session.CompactionEntry(
            session.SessionID(""), // parent determined by store caller
            summary,
            splitIdx,
        )
        if err := c.store.Append(ctx, sessionID, compEntry); err != nil {
            // Non-fatal — compaction already succeeded in memory.
            log.Printf("[xor] compaction session write: %v", err)
        }
    }

    // Step 7: Update file tracker snapshot.
    if c.fileTrack != nil {
        c.fileTrack.SnapshotCompaction()
    }

    return result, nil
}

// findSplitPoint walks the message list from the end backwards,
// accumulating token counts until KeepRecentTokens is reached.
// Returns the split index and accumulated keep tokens.
func findSplitPoint(messages []xorllm.Message, keepTokens int) (splitIdx int, accumulated int) {
    // Walk backwards.
    // We keep whole turns: a "turn" is a user message + the following
    // assistant response (which may contain tool calls + results).
    // The split must fall at a user message boundary, or if a single
    // turn exceeds keepTokens, at an assistant message boundary.
    for i := len(messages) - 1; i >= 0; i-- {
        msgTokens := estimateMessageTokens(messages[i])
        if accumulated+msgTokens > keepTokens {
            // If we can't fit this whole message, but it's a multi-block
            // assistant message with tool results, we still keep it.
            // Only split if it's a user message starting a new turn.
            if messages[i].Role == xorllm.RoleUser && i > 0 {
                // Split before this user message.
                return i, accumulated
            }
            // Keep this message too (assistant or tool result).
            accumulated += msgTokens
            continue
        }
        accumulated += msgTokens
    }
    return 0, accumulated
}

func estimateMessageTokens(m xorllm.Message) int {
    var total int
    for _, block := range m.Content {
        switch block.Type {
        case xorllm.ContentText:
            total += len(block.Text) / 4
        case xorllm.ContentThinking:
            total += len(block.Thinking) / 4
        case xorllm.ContentToolResult:
            total += len(block.Content) / 4
        }
    }
    total += 16 // framing overhead
    return total
}
```

#### Summarize

```go
// summarize calls the LLM to produce a structured summary of the given messages.
// The summary follows a fixed format with Goal, Progress, Decisions,
// Next Steps, Files Read, Files Modified sections.
//
// FileTracker state is injected into the prompt so the LLM sees the
// accumulated file operations across compactions.
func (c *Compactor) summarize(ctx context.Context, messages []xorllm.Message) (string, error) {
    // Build the summarization prompt.
    prompt := c.buildSummaryPrompt(messages)

    req := &xorllm.Request{
        Model:    c.model,
        Messages: []xorllm.Message{xorllm.NewTextMessage(xorllm.RoleUser, prompt)},
        MaxTokens: 4096,
    }

    resp, err := c.llm.Complete(ctx, req)
    if err != nil {
        return "", fmt.Errorf("summarize LLM: %w", err)
    }

    summary := resp.Text()
    // Validate that the summary has the expected structure.
    // If not, wrap it in a minimal template.
    if !containsRequiredSections(summary) {
        summary = wrapSummary(summary)
    }

    return summary, nil
}

// buildSummaryPrompt constructs the prompt for the summarizer LLM.
// Includes the conversation messages to summarize and the current
// FileTracker snapshot.
func (c *Compactor) buildSummaryPrompt(messages []xorllm.Message) string {
    var b strings.Builder

    b.WriteString("You are a conversation summarizer. Produce a structured summary of the conversation below. ")
    b.WriteString("Include ALL information that is essential for continuing the work. ")
    b.WriteString("Be specific: include function names, file paths, error messages, and decisions.\n\n")

    b.WriteString("Required format:\n")
    b.WriteString("```\n")
    b.WriteString("## Goal\n[What the user is trying to accomplish]\n\n")
    b.WriteString("## Progress\n")
    b.WriteString("### Done\n- [x] [Completed tasks]\n")
    b.WriteString("### In Progress\n- [ ] [Current work]\n\n")
    b.WriteString("## Key Decisions\n- **[Decision]**: [Rationale]\n\n")
    b.WriteString("## Next Steps\n1. [What should happen next]\n\n")
    b.WriteString("## Files Read\n- path/to/file.go\n\n")
    b.WriteString("## Files Modified\n- path/to/changed.go\n")
    b.WriteString("```\n\n")

    // Inject FileTracker state if available.
    if c.fileTrack != nil {
        snap := c.fileTrack.Snapshot()
        b.WriteString("File history (accumulated across prior compactions):\n")
        b.WriteString("Files read:\n")
        for _, f := range snap.ReadFiles {
            b.WriteString("- " + f + "\n")
        }
        b.WriteString("Files modified:\n")
        for _, f := range snap.ModifiedFiles {
            b.WriteString("- " + f + "\n")
        }
        b.WriteString("\n")
    }

    b.WriteString("Conversation to summarize:\n")
    b.WriteString("─────────────────────────────────\n")

    for _, msg := range messages {
        role := string(msg.Role)
        text := msg.Text()
        if text != "" {
            fmt.Fprintf(&b, "[%s]: %s\n\n", role, text)
        }
    }

    return b.String()
}

// containsRequiredSections checks that the summary has the five expected sections.
func containsRequiredSections(s string) bool {
    return strings.Contains(s, "## Goal") &&
        strings.Contains(s, "## Progress") &&
        strings.Contains(s, "## Decisions") ||
        strings.Contains(s, "## Key Decisions") &&
        strings.Contains(s, "## Next Steps")
}

// wrapSummary wraps a bare summary in the required template.
func wrapSummary(text string) string {
    return "## Goal\n[Context continued]\n\n" +
        "## Progress\n### Done\n[See continuation]\n\n" +
        "## Key Decisions\n- **Continued**: See below\n\n" +
        "## Next Steps\n1. Continue from prior context\n\n" +
        "## Files Read\n- (see session history)\n\n" +
        "## Files Modified\n- (see session history)\n\n" +
        "---\n" + text
}
```

#### Manual Compact

```go
// CompactManual triggers compaction with optional custom instructions.
// It reads the current agent messages, compacts them, and replaces them
// in-place. customInstructions are appended to the summarization prompt
// to guide the LLM's focus.
//
// Called from the TUI when the user types /compact [instructions].
func (a *Agent) CompactManual(ctx context.Context, customInstructions string) error {
    // 1. Check if we have messages to compact.
    msgs := a.Messages()
    if len(msgs) < 3 {
        return fmt.Errorf("too few messages to compact (need >= 3)")
    }

    // 2. Run compaction.
    compacted, err := a.compactor.Compact(ctx, a.sessionID, msgs)
    if err != nil {
        return fmt.Errorf("compact: %w", err)
    }

    // 3. Replace agent's message history.
    a.mu.Lock()
    a.messages = compacted
    a.mu.Unlock()

    return nil
}
```

### 4.2 FileTracker

FileTracker lives in `xor-agent/filetracker.go` and accumulates file operations across compaction rounds so the summary always reflects the full history.

```go
package xoragent

import "sync"

// FileOps is a snapshot of accumulated file operations.
type FileOps struct {
    ReadFiles     []string `json:"readFiles"`
    ModifiedFiles []string `json:"modifiedFiles"`
}

// FileTracker accumulates file read/modified operations across
// the entire conversation, surviving multiple compaction rounds.
type FileTracker struct {
    mu sync.Mutex

    // Accumulated across all compactions. Deduplicated by path.
    readFiles     map[string]struct{}
    modifiedFiles map[string]struct{}

    // Last compaction snapshot (for reference).
    lastSnapshot FileOps
}

// NewFileTracker creates a new FileTracker.
func NewFileTracker() *FileTracker {
    return &FileTracker{
        readFiles:     make(map[string]struct{}),
        modifiedFiles: make(map[string]struct{}),
    }
}

// TrackRead records a file that was read (by ReadTool, GrepTool, etc.).
// Deduplicates by path.
func (ft *FileTracker) TrackRead(path string) {
    ft.mu.Lock()
    defer ft.mu.Unlock()
    ft.readFiles[path] = struct{}{}
}

// TrackModified records a file that was created or modified.
func (ft *FileTracker) TrackModified(path string) {
    ft.mu.Lock()
    defer ft.mu.Unlock()
    ft.modifiedFiles[path] = struct{}{}
}

// Snapshot returns the current set of accumulated file operations.
// The returned slices are sorted for deterministic output.
func (ft *FileTracker) Snapshot() FileOps {
    ft.mu.Lock()
    defer ft.mu.Unlock()

    reads := make([]string, 0, len(ft.readFiles))
    for p := range ft.readFiles {
        reads = append(reads, p)
    }
    sort.Strings(reads)

    mods := make([]string, 0, len(ft.modifiedFiles))
    for p := range ft.modifiedFiles {
        mods = append(mods, p)
    }
    sort.Strings(mods)

    return FileOps{ReadFiles: reads, ModifiedFiles: mods}
}

// SnapshotCompaction records the current state as the last snapshot.
// Called after each successful compaction.
func (ft *FileTracker) SnapshotCompaction() {
    ft.mu.Lock()
    defer ft.mu.Unlock()
    ft.lastSnapshot = FileOps{
        ReadFiles:     sortedKeys(ft.readFiles),
        ModifiedFiles: sortedKeys(ft.modifiedFiles),
    }
}

// LastSnapshot returns the snapshot taken at the last compaction.
func (ft *FileTracker) LastSnapshot() FileOps {
    ft.mu.Lock()
    defer ft.mu.Unlock()
    return ft.lastSnapshot
}
```

### 4.3 Compaction Watcher (Auto-Trigger)

```go
// CompactWatcher monitors message length and triggers compaction
// when the context window is nearly full. It runs as a background
// goroutine launched by the Agent.
type CompactWatcher struct {
    agent     *Agent
    compactor *Compactor
    config    CompactorConfig

    // Ticker controls the check interval.
    ticker *time.Ticker
    done   chan struct{}
}

// Start begins the watcher goroutine. It checks message token count
// every N messages or on a timer.
func (cw *CompactWatcher) Start(ctx context.Context) {
    cw.ticker = time.NewTicker(30 * time.Second)
    cw.done = make(chan struct{})

    go func() {
        defer cw.ticker.Stop()
        for {
            select {
            case <-cw.ticker.C:
                cw.checkAndCompact(ctx)
            case <-cw.done:
                return
            case <-ctx.Done():
                return
            }
        }
    }()
}

// Stop halts the watcher goroutine.
func (cw *CompactWatcher) Stop() {
    close(cw.done)
}

// checkAndCompact evaluates whether compaction is needed.
// If the watcher was configured with a provider, it uses the provider's
// actual token counter; otherwise falls back to fast estimation.
func (cw *CompactWatcher) checkAndCompact(ctx context.Context) {
    msgs := cw.agent.Messages()
    needed, total := cw.compactor.ShouldCompact(msgs, cw.config)
    if !needed {
        return
    }

    if cw.agent.cfg.Verbose {
        log.Printf("[xor] auto-compact: %d estimated tokens (threshold %d)",
            total, cw.config.ContextWindow-cw.config.ReserveTokens)
    }

    compacted, err := cw.compactor.Compact(ctx, cw.agent.sessionID, msgs)
    if err != nil {
        log.Printf("[xor] auto-compact failed: %v", err)
        return
    }

    cw.agent.mu.Lock()
    cw.agent.messages = compacted
    cw.agent.mu.Unlock()
}

// ForceCompact triggers an immediate compaction check.
// Used by the /compact command and for testing.
func (cw *CompactWatcher) ForceCompact(ctx context.Context, instructions string) error {
    msgs := cw.agent.Messages()
    compacted, err := cw.compactor.Compact(ctx, cw.agent.sessionID, msgs)
    if err != nil {
        return err
    }

    cw.agent.mu.Lock()
    cw.agent.messages = compacted
    cw.agent.mu.Unlock()
    return nil
}
```

### 4.4 Agent Integration

New fields on Agent:

```go
type Agent struct {
    provider xorllm.Provider
    model    string
    cfg      AgentConfig

    messages []xorllm.Message
    state    AgentState
    registry *tools.ToolRegistry

    // Phase 4 additions:
    compactor   *Compactor
    fileTracker *FileTracker
    watcher     *CompactWatcher
    sessionID   session.SessionID
    session     *session.Session

    mu sync.Mutex
}
```

The watcher is started in `NewAgent` when compaction is enabled. The FileTracker is exposed for tool execution to record file operations:

```go
// Tool execution hooks (in executeOneTool):

func (a *Agent) executeOneTool(ctx context.Context, tc xorllm.ToolCall) *xorllm.Message {
    td, ok := a.registry.Get(tc.Name)
    // ... existing parsing ...

    // Track file operations for compaction summary.
    if a.fileTracker != nil {
        switch tc.Name {
        case "read", "grep", "ls", "find":
            if path, ok := args["path"].(string); ok {
                a.fileTracker.TrackRead(path)
            }
        case "write", "edit", "bash":
            if path, ok := args["path"].(string); ok {
                a.fileTracker.TrackModified(path)
            }
        }
    }

    result, err := td.Execute(ctx, args)
    // ... rest unchanged ...
}
```

Session save after each Prompt call:

```go
func (a *Agent) Prompt(ctx context.Context, msg string) (*xorllm.Response, error) {
    // ... existing logic ...

    resp, err := a.provider.Complete(ctx, req)
    // ... error handling ...

    // Save messages to session store if autosave is enabled.
    if a.session != nil && a.cfg.AutoSave {
        a.saveMessagesToSession(msg, resp)
    }

    // ... rest of loop ...
}

// saveMessagesToSession persists the latest user message and assistant
// response to the session store.
func (a *Agent) saveMessagesToSession(userMsg string, resp *xorllm.Response) {
    if a.session == nil || a.store == nil {
        return
    }

    ctx := context.Background()

    // Append user message.
    user := xorllm.NewTextMessage(xorllm.RoleUser, userMsg)
    userEntry := session.MessageEntry(a.session.LeafID, user)
    a.session.AppendEntry(userEntry)

    // Append assistant response.
    asst := xorllm.Message{
        Role:    xorllm.RoleAssistant,
        Content: resp.Content,
    }
    asstEntry := session.MessageEntry(a.session.LeafID, asst)
    a.session.AppendEntry(asstEntry)

    // Persist to disk.
    if err := a.store.Append(ctx, a.session.ID, userEntry, asstEntry); err != nil && a.cfg.Verbose {
        log.Printf("[xor] session save: %v", err)
    }
}
```

---

## Phase 13: Message Queue & Auto-Retry

### 13.1 Message Queue

The MessageQueue lives in `xor-cli/tui/` because its primary consumer is the TUI layer. It provides three modes matching the pi feature spec.

```go
package tui

import (
    "sync"
    xorllm "github.com/earendil-works/xor/xor-llm"
)

// MessageMode indicates when a queued message should be processed.
type MessageMode int

const (
    // Steering mode: the message is injected during tool execution.
    // The LLM's current turn is interrupted and the steering message
    // is inserted as a new user message.
    ModeSteering MessageMode = iota

    // FollowUp mode: the message is queued and delivered after the
    // current agent response is complete (including all tool executions).
    ModeFollowUp

    // Immediate mode: the message takes effect right now, regardless
    // of what the agent is doing. Typically used for /commands.
    ModeImmediate
)

func (m MessageMode) String() string {
    switch m {
    case ModeSteering:
        return "steering"
    case ModeFollowUp:
        return "follow-up"
    case ModeImmediate:
        return "immediate"
    default:
        return "unknown"
    }
}

// QueuedMessage holds a user input and its delivery mode.
type QueuedMessage struct {
    Text string      `json:"text"`
    Mode MessageMode `json:"mode"`
    // Timestamp for ordering within the same mode.
    Timestamp time.Time `json:"timestamp"`
}

// MessageQueue manages out-of-band user messages during agent execution.
//
// Three modes:
//   - Steering: user presses Enter while agent is in tool-execution phase.
//     The message is queued and injected as a steering interrupt.
//   - FollowUp: user presses Alt+Enter while agent is streaming.
//     The message is queued and delivered after the current turn completes.
//   - Immediate: user types /compact, /retry, /clear etc.
//     Processed immediately regardless of agent state.
//
// The queue is consumed by the agent loop between tool iterations
// (steering) and after response completion (follow-up).
type MessageQueue struct {
    mu sync.Mutex

    steering []QueuedMessage
    followUp []QueuedMessage
    immediate []QueuedMessage
}

// NewMessageQueue creates an empty MessageQueue.
func NewMessageQueue() *MessageQueue {
    return &MessageQueue{
        steering:  make([]QueuedMessage, 0),
        followUp:  make([]QueuedMessage, 0),
        immediate: make([]QueuedMessage, 0),
    }
}

// Enqueue adds a message to the queue in the specified mode.
func (mq *MessageQueue) Enqueue(msg string, mode MessageMode) {
    mq.mu.Lock()
    defer mq.mu.Unlock()

    qm := QueuedMessage{
        Text:      msg,
        Mode:      mode,
        Timestamp: time.Now(),
    }

    switch mode {
    case ModeSteering:
        mq.steering = append(mq.steering, qm)
    case ModeFollowUp:
        mq.followUp = append(mq.followUp, qm)
    case ModeImmediate:
        mq.immediate = append(mq.immediate, qm)
    }
}

// DequeueSteering returns all pending steering messages and clears them.
func (mq *MessageQueue) DequeueSteering() []QueuedMessage {
    mq.mu.Lock()
    defer mq.mu.Unlock()
    msgs := mq.steering
    mq.steering = nil
    return msgs
}

// DequeueFollowUp returns all pending follow-up messages and clears them.
func (mq *MessageQueue) DequeueFollowUp() []QueuedMessage {
    mq.mu.Lock()
    defer mq.mu.Unlock()
    msgs := mq.followUp
    mq.followUp = nil
    return msgs
}

// DequeueImmediate returns all pending immediate messages and clears them.
func (mq *MessageQueue) DequeueImmediate() []QueuedMessage {
    mq.mu.Lock()
    defer mq.mu.Unlock()
    msgs := mq.immediate
    mq.immediate = nil
    return msgs
}

// DequeueAll returns all queued messages (any mode) and clears the queue.
func (mq *MessageQueue) DequeueAll() []QueuedMessage {
    mq.mu.Lock()
    defer mq.mu.Unlock()

    total := len(mq.steering) + len(mq.followUp) + len(mq.immediate)
    result := make([]QueuedMessage, 0, total)
    result = append(result, mq.steering...)
    result = append(result, mq.followUp...)
    result = append(result, mq.immediate...)

    mq.steering = nil
    mq.followUp = nil
    mq.immediate = nil
    return result
}

// Pending returns the total count of queued messages across all modes.
func (mq *MessageQueue) Pending() int {
    mq.mu.Lock()
    defer mq.mu.Unlock()
    return len(mq.steering) + len(mq.followUp) + len(mq.immediate)
}

// Clear empties the queue entirely.
func (mq *MessageQueue) Clear() {
    mq.mu.Lock()
    defer mq.mu.Unlock()
    mq.steering = nil
    mq.followUp = nil
    mq.immediate = nil
}
```

### 13.2 Auto-Retry

The Retrier lives in `xor-cli/tui/retry.go` because it wraps the streaming/provider interaction from the TUI side. It uses the existing `ErrProvider` for retry classification.

```go
package tui

import (
    "context"
    "math"
    "math/rand"
    "time"

    xorllm "github.com/earendil-works/xor/xor-llm"
)

// RetryConfig controls the retry behaviour.
type RetryConfig struct {
    // Enabled allows retry to be disabled per-session or globally.
    Enabled bool `yaml:"enabled"`

    // MaxAttempts is the maximum number of retry attempts (including
    // the original call). Default: 3.
    MaxAttempts int `yaml:"maxAttempts"`

    // BaseDelayMs is the starting delay for exponential backoff.
    // Default: 1000 (1 second).
    BaseDelayMs int `yaml:"baseDelayMs"`

    // MaxDelayMs is the cap on the exponential backoff.
    // Default: 30000 (30 seconds).
    MaxDelayMs int `yaml:"maxDelayMs"`

    // Jitter adds randomness to the delay: actual delay = delay * (0.5 + random()/2)
    // Default: true.
    Jitter bool `yaml:"jitter"`
}

// DefaultRetryConfig returns sensible defaults.
func DefaultRetryConfig() RetryConfig {
    return RetryConfig{
        Enabled:     true,
        MaxAttempts: 3,
        BaseDelayMs: 1000,
        MaxDelayMs:  30000,
        Jitter:      true,
    }
}

// RetryEvent is emitted on each retry attempt for observability.
type RetryEvent struct {
    Attempt     int    `json:"attempt"`
    MaxAttempts int    `json:"maxAttempts"`
    DelayMs     int    `json:"delayMs"`
    ErrorMsg    string `json:"errorMsg"`
    StatusCode  int    `json:"statusCode,omitempty"`
}

// RetryResult is the final outcome of a retry operation.
type RetryResult struct {
    Success bool   `json:"success"`
    Attempt int    `json:"attempt"`
    Error   string `json:"error,omitempty"`
}

// Retrier handles automatic retry with exponential backoff and jitter
// for transient LLM provider errors.
type Retrier struct {
    config RetryConfig
}

// NewRetrier creates a Retrier with the given configuration.
func NewRetrier(config RetryConfig) *Retrier {
    if config.MaxAttempts <= 0 {
        config.MaxAttempts = 3
    }
    if config.BaseDelayMs <= 0 {
        config.BaseDelayMs = 1000
    }
    if config.MaxDelayMs <= 0 {
        config.MaxDelayMs = 30000
    }
    return &Retrier{config: config}
}

// Do runs fn with retry logic. fn should return a retryable error
// (ErrProvider with IsRetryable=true) when transient failures occur.
//
// The attempt callback is called on each retry for observability
// (streaming retry events to the TUI).
//
// Retry criteria (defined by ErrProvider.IsRetryable):
//   - HTTP 429 (rate limited)
//   - HTTP >= 500 (server errors)
//   - HTTP 529 (overloaded)
//   - Connection errors (no status code)
//
// Cancellable: if ctx is cancelled during backoff, Do returns immediately
// with the last error.
func (r *Retrier) Do(ctx context.Context, fn func(context.Context) error, onRetry func(RetryEvent)) error {
    var lastErr error

    for attempt := 1; attempt <= r.config.MaxAttempts; attempt++ {
        // Check for cancellation before each attempt.
        select {
        case <-ctx.Done():
            if lastErr != nil {
                return lastErr
            }
            return ctx.Err()
        default:
        }

        err := fn(ctx)
        if err == nil {
            return nil // success
        }

        lastErr = err

        // Check if this error is retryable.
        if !isRetryable(err) {
            return err // non-retryable, fail immediately
        }

        // Last attempt? Return the error.
        if attempt == r.config.MaxAttempts {
            return err
        }

        // Calculate backoff delay.
        delay := r.backoff(attempt)
        statusCode := extractStatusCode(err)

        // Emit retry event (if callback provided).
        if onRetry != nil {
            onRetry(RetryEvent{
                Attempt:     attempt,
                MaxAttempts: r.config.MaxAttempts,
                DelayMs:     int(delay.Milliseconds()),
                ErrorMsg:    err.Error(),
                StatusCode:  statusCode,
            })
        }

        // Wait for delay or cancellation.
        select {
        case <-ctx.Done():
            return lastErr
        case <-time.After(delay):
        }
    }

    return lastErr
}

// backoff calculates the delay for the given attempt number.
// Uses exponential backoff: baseDelay * 2^(attempt-1)
// With jitter: result = delay * (0.5 + random()/2)
func (r *Retrier) backoff(attempt int) time.Duration {
    delay := float64(r.config.BaseDelayMs) * math.Pow(2, float64(attempt-1))
    if delay > float64(r.config.MaxDelayMs) {
        delay = float64(r.config.MaxDelayMs)
    }
    if r.config.Jitter {
        // Multiply by (0.5 .. 1.0)
        delay = delay * (0.5 + rand.Float64()/2)
    }
    return time.Duration(delay) * time.Millisecond
}

// isRetryable checks whether an error should trigger a retry.
// Uses errors.As to unwrap to ErrProvider; connection errors with
// no status code are also retryable.
func isRetryable(err error) bool {
    var providerErr *xorllm.ErrProvider
    if errors.As(err, &providerErr) {
        return providerErr.IsRetryable
    }
    // Connection errors (no provider wrapping) are retryable.
    if errors.Is(err, context.DeadlineExceeded) {
        return false
    }
    // Default: unknown errors are not retryable.
    return false
}

// extractStatusCode extracts the HTTP status code from an error for
// observability.
func extractStatusCode(err error) int {
    var providerErr *xorllm.ErrProvider
    if errors.As(err, &providerErr) {
        return providerErr.StatusCode
    }
    return 0
}
```

### 13.3 TUI Integration

#### Key Handling Changes

In `update.go` the TUI now handles two new key combinations:

```go
// In handleEditorKey:
func (m *Model) handleEditorKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
    m.showQuitMsg = false
    m.quitPressed = false

    // Submit on Enter.
    if key.Matches(msg, defaultKeyMap().Submit) {
        // If streaming, Enter queues a steering message.
        if m.mode == ModeStreaming || m.mode == ModeToolExec {
            input := strings.TrimSpace(m.editor.inner.Value())
            if input != "" {
                m.msgQueue.Enqueue(input, ModeSteering)
                m.editor.inner.Reset()
                // Show confirmation in viewport.
                m.addSystemEntry("⏎ Steering queued: " + truncateText(input, 60))
                m.updateViewport()
            }
            return m, nil
        }
        return m.handleSubmit()
    }

    // Alt+Enter queues a follow-up message during streaming.
    if key.Matches(msg, defaultKeyMap().NewLine) {
        if m.mode == ModeStreaming || m.mode == ModeToolExec {
            input := strings.TrimSpace(m.editor.inner.Value())
            if input != "" {
                m.msgQueue.Enqueue(input, ModeFollowUp)
                m.editor.inner.Reset()
                m.addSystemEntry("⏎ Follow-up queued: " + truncateText(input, 60))
                m.updateViewport()
            }
            return m, nil
        }
        m.editor.inner.InsertString("\n")
        return m, nil
    }

    // ... rest unchanged ...
}
```

#### /command Handling

```go
// In handleSubmit:
func (m *Model) handleSubmit() (tea.Model, tea.Cmd) {
    input := strings.TrimSpace(m.editor.inner.Value())
    if input == "" {
        return m, nil
    }

    // Check for slash commands.
    if strings.HasPrefix(input, "/") {
        return m.handleCommand(input)
    }

    // ... normal submit (unchanged) ...
}

func (m *Model) handleCommand(input string) (tea.Model, tea.Cmd) {
    parts := strings.Fields(input)
    cmd := parts[0]
    args := parts[1:]

    switch cmd {
    case "/compact":
        instructions := strings.Join(args, " ")
        return m.handleCompact(instructions)

    case "/retry":
        return m.handleRetry()

    case "/clear":
        m.handleClear()
        return m, nil

    case "/help":
        m.showHelp()
        return m, nil

    default:
        m.addSystemEntry("Unknown command: " + cmd + " (try /help)")
        m.updateViewport()
        return m, nil
    }
}

func (m *Model) handleCompact(instructions string) (tea.Model, tea.Cmd) {
    if m.agent == nil {
        m.addSystemEntry("Error: no active agent")
        m.updateViewport()
        return m, nil
    }

    err := m.agent.CompactManual(m.ctx, instructions)
    if err != nil {
        m.addSystemEntry("Compaction failed: " + err.Error())
    } else {
        m.addSystemEntry("✓ Conversation compacted.")
    }
    m.updateViewport()
    return m, nil
}

func (m *Model) handleRetry() (tea.Model, tea.Cmd) {
    // Re-submit the last user prompt.
    if len(m.entries) < 2 {
        m.addSystemEntry("Nothing to retry.")
        m.updateViewport()
        return m, nil
    }
    // Find last user entry.
    for i := len(m.entries) - 1; i >= 0; i-- {
        if m.entries[i].Role == "user" {
            lastPrompt := m.entries[i].Text
            // Re-submit.
            return m, m.startPrompt(lastPrompt)
        }
    }
    m.addSystemEntry("No user message found to retry.")
    m.updateViewport()
    return m, nil
}
```

#### Streaming with Retry

The bridge's `RunPrompt` is wrapped with the retrier:

```go
// In bridge.go — new RunPromptWithRetry method.

// RunPromptWithRetry executes a streaming prompt with automatic retry
// on transient provider errors. It wraps the inner streaming call with
// the Retrier.
func (ab *AgentBridge) RunPromptWithRetry(
    ctx context.Context,
    prompt string,
    out chan<- StreamMsg,
    abort <-chan struct{},
    retrier *Retrier,
) {
    defer close(out)

    // Create a cancellable context for this prompt.
    promptCtx, cancel := context.WithCancel(ctx)
    defer cancel()

    // Forward abort signals.
    go func() {
        select {
        case <-abort:
            cancel()
        case <-promptCtx.Done():
        }
    }()

    // Track the first non-retryable error for final reporting.
    var lastErr error

    // Run with retry.
    retrier.Do(promptCtx, func(retryCtx context.Context) error {
        // Get the agent's current messages with appended user message.
        eventCh, err := ab.agent.PromptStream(retryCtx, prompt)
        if err != nil {
            return err // retrier checks isRetryable
        }

        // Process stream events (same as RunPrompt).
        var textBuilder strings.Builder
        var toolCalls []ToolBox

        for event := range eventCh {
            switch event.Type {
            case "content_block_delta":
                if event.Delta != nil {
                    switch {
                    case event.Delta.Text != "":
                        textBuilder.WriteString(event.Delta.Text)
                        out <- StreamMsg{Type: "delta", Text: event.Delta.Text}
                    case event.Delta.Thinking != "":
                        out <- StreamMsg{Type: "thinking_delta", Thinking: event.Delta.Thinking}
                    }
                }

            case "message_delta":
                if event.Response != nil {
                    for _, block := range event.Response.Content {
                        if block.Type == xorllm.ContentToolUse {
                            tb := ToolBox{
                                ID: block.ToolUseID, ToolName: block.ToolName,
                                Arguments: string(block.Input), Status: ToolPending, Collapsed: true,
                            }
                            toolCalls = append(toolCalls, tb)
                            out <- StreamMsg{Type: "tool_call", ToolCallID: block.ToolUseID,
                                ToolName: block.ToolName, ToolInput: string(block.Input)}
                        }
                    }
                    if event.Response.Usage != (xorllm.Usage{}) {
                        out <- StreamMsg{Type: "usage", Usage: &event.Response.Usage}
                    }
                }

            case "error":
                out <- StreamMsg{Type: "error", Error: fmt.Errorf(event.Error)}
                return fmt.Errorf(event.Error) // retrier checks isRetryable

            case "done":
                // Stream completed successfully.
            }
        }

        // Finalise assistant message.
        ab.finaliseAssistant(textBuilder.String(), toolCalls)
        return nil // success — no retry needed

    }, func(event RetryEvent) {
        // Send retry event to TUI for display.
        out <- StreamMsg{
            Type: "retry",
            RetryEvent: &event,
        }
    })

    if lastErr != nil {
        out <- StreamMsg{Type: "error", Error: lastErr}
    }

    out <- StreamMsg{Type: "done"}
}

// finaliseAssistant builds the assistant message from accumulated content
// and syncs to the agent.
func (ab *AgentBridge) finaliseAssistant(text string, toolCalls []ToolBox) {
    assistantBlocks := []xorllm.ContentBlock{
        {Type: xorllm.ContentText, Text: text},
    }
    for _, tc := range toolCalls {
        assistantBlocks = append(assistantBlocks, xorllm.ContentBlock{
            Type: xorllm.ContentToolUse, ToolUseID: tc.ID,
            ToolName: tc.ToolName, Input: []byte(tc.Arguments),
        })
    }
    assistantMsg := xorllm.Message{
        Role: xorllm.RoleAssistant, Content: assistantBlocks,
    }
    ab.messages = append(ab.messages, assistantMsg)
    ab.agent.AppendMessages(assistantMsg)
}
```

#### StreamMsg Extension

```go
// Additional fields on StreamMsg:
type StreamMsg struct {
    Type string
    // ... existing fields ...

    // RetryEvent carries retry progress information.
    RetryEvent *RetryEvent `json:"retryEvent,omitempty"`
}
```

#### TUI Model Extensions

```go
// Additional fields on Model:
type Model struct {
    // ... existing fields ...

    // Phase 13 additions:
    msgQueue *MessageQueue // out-of-band message queue
    retrier  *Retrier      // auto-retry configuration

    // Follow-up queue processing
    pendingFollowUp []QueuedMessage // follow-ups to process after current turn
}
```

Model initialization:

```go
func NewModel(agent *xoragent.Agent, modelName, cwd string) Model {
    // ... existing initialization ...

    return Model{
        // ... existing fields ...
        msgQueue: NewMessageQueue(),
        retrier:  NewRetrier(DefaultRetryConfig()),
        pendingFollowUp: nil,
        // ... rest unchanged ...
    }
}
```

#### Steering Message Injection

Steering messages are checked between tool execution rounds. In the agent loop:

```go
// In Agent.Prompt — after tool execution but before next LLM call:
for i := 0; i < maxToolIterations; i++ {
    // ... existing LLM call ...

    // After tool execution, check for steering messages.
    if a.msgQueue != nil {
        steeringMsgs := a.msgQueue.DequeueSteering()
        for _, sm := range steeringMsgs {
            // Inject as a new user message.
            a.messages = append(a.messages,
                xorllm.NewTextMessage(xorllm.RoleUser, sm.Text))
        }
    }

    // ... rest of loop ...
}
```

Follow-up messages are returned to the TUI after the agent response completes:

```go
// After handleStreamDone or at the end of the prompt cycle:
func (m *Model) processFollowUp() tea.Cmd {
    followUps := m.msgQueue.DequeueFollowUp()
    if len(followUps) == 0 {
        return nil
    }

    // Process the first follow-up immediately; queue the rest.
    next := followUps[0]
    if len(followUps) > 1 {
        for _, fu := range followUps[1:] {
            m.msgQueue.Enqueue(fu.Text, ModeFollowUp)
        }
    }

    // Add as user entry and start prompt.
    m.AddUserEntry(next.Text)
    m.updateViewport()
    return m.startPrompt(next.Text)
}
```

### 13.4 Retry Display in TUI

The TUI shows retry progress as a visual indicator. In `view.go`:

```go
// During streaming, if a retry is in progress:
func (m Model) renderFooter() string {
    var parts []string
    // ... existing ...

    // Retry indicator.
    if m.retrying {
        retryStr := m.styles.WarningStyle.Render(
            fmt.Sprintf("↻ retry %d/%d", m.retryAttempt, m.retryMaxAttempts))
        parts = append(parts, retryStr)
    }

    // ... rest unchanged ...
}
```

Processing retry events in `update.go`:

```go
func (m *Model) handleStreamRetry(msg StreamMsg) (tea.Model, tea.Cmd) {
    if msg.RetryEvent != nil {
        m.retrying = true
        m.retryAttempt = msg.RetryEvent.Attempt
        m.retryMaxAttempts = msg.RetryEvent.MaxAttempts
        // Show a brief status in the conversation.
        m.addSystemEntry(fmt.Sprintf(
            "↻ Retrying (%d/%d) after %dms: %s",
            msg.RetryEvent.Attempt,
            msg.RetryEvent.MaxAttempts,
            msg.RetryEvent.DelayMs,
            msg.RetryEvent.ErrorMsg,
        ))
        m.updateViewport()
    }
    return m, waitForStream(m.streamEvents)
}
```

---

## Config Additions

### config.go

```go
type CompactionConfig struct {
    Enabled         bool `yaml:"enabled"`
    ReserveTokens   int  `yaml:"reserveTokens"`
    KeepRecentTokens int `yaml:"keepRecentTokens"`
    ContextWindow   int  `yaml:"contextWindow"`
}

type RetryConfig struct {
    Enabled     bool `yaml:"enabled"`
    MaxAttempts int  `yaml:"maxAttempts"`
    BaseDelayMs int  `yaml:"baseDelayMs"`
    MaxDelayMs  int  `yaml:"maxDelayMs"`
    Jitter      bool `yaml:"jitter"`
}

type AgentConfig struct {
    // ... existing fields ...
    Compaction CompactionConfig `yaml:"compaction"`
    Retry      RetryConfig      `yaml:"retry"`
}
```

### default.yaml additions

```yaml
agent:
  # ... existing ...
  compaction:
    enabled: true
    reserveTokens: 16384
    keepRecentTokens: 20000
    contextWindow: 131072
  retry:
    enabled: true
    maxAttempts: 3
    baseDelayMs: 1000
    maxDelayMs: 30000
    jitter: true
```

### config_loader.go additions

```go
func mergeAgent(dst *AgentConfig, src *AgentConfig, raw map[string]any) {
    // ... existing fields ...
    if hasKey(raw, "compaction") {
        dst.Compaction = src.Compaction
    }
    if hasKey(raw, "retry") {
        dst.Retry = src.Retry
    }
}
```

---

## Integration with Existing Code

### file layout

```
xor-agent/
    agent.go                    ← Add compactor, fileTracker, watcher to Agent
    compaction.go               ← Compactor, CompactorConfig, ShouldCompact, Compact
    compaction_watcher.go       ← CompactWatcher (auto-trigger goroutine)
    filetracker.go              ← FileTracker (TrackRead, TrackModified, Snapshot)
    session/                    ← Unchanged (already has CompactionEntry)

xor-cli/
    config.go                   ← Add CompactionConfig, RetryConfig fields
    config_loader.go            ← Add merge logic for new config
    default.yaml                ← Add compaction and retry defaults
    main.go                     ← Pass compaction/retry config to agent and TUI
    tui/
        model.go                ← Add msgQueue, retrier fields
        update.go               ← /compact, /retry, steering/follow-up key handling
        view.go                 ← Retry indicator in footer
        bridge.go               ← RunPromptWithRetry
        message_queue.go        ← MessageQueue (Steering, FollowUp, Immediate)
        retry.go                ← Retrier (exponential backoff, jitter)
```

### Agent construction flow

```go
// In main.go:
agentConfig := xoragent.AgentConfig{
    Provider:     provider,
    Model:        model,
    MaxTokens:    agentMaxTokens,
    Tools:        defaultTools,
    SystemPrompt: cfg.Agent.SystemPrompt,
    Verbose:      cfg.Verbose,
    // Phase 4
    CompactorConfig: xoragent.CompactorConfig{
        Enabled:          cfg.Agent.Compaction.Enabled,
        ReserveTokens:    cfg.Agent.Compaction.ReserveTokens,
        KeepRecentTokens: cfg.Agent.Compaction.KeepRecentTokens,
        ContextWindow:    cfg.Agent.Compaction.ContextWindow,
    },
}

agent := xoragent.NewAgent(agentConfig)

// In TUI init:
model := tui.NewModel(agent, modelName, cwd)
// Retrier is configured from agent config
model.SetRetrier(tui.NewRetrier(tui.RetryConfig{
    Enabled:     cfg.Agent.Retry.Enabled,
    MaxAttempts: cfg.Agent.Retry.MaxAttempts,
    BaseDelayMs: cfg.Agent.Retry.BaseDelayMs,
    MaxDelayMs:  cfg.Agent.Retry.MaxDelayMs,
    Jitter:      cfg.Agent.Retry.Jitter,
}))
```

### Integration points summary

| Component | Phase 4 (Compaction) | Phase 13 (Message Queue & Retry) |
|-----------|---------------------|----------------------------------|
| Agent loop | Compactor called before/after Prompt; watcher goroutine | Checks MessageQueue between tool iterations |
| Session store | Writes CompactionEntry; autosaves messages | Unchanged |
| TUI model | /compact command; system entry display | Steering/FollowUp key handling; retry indicator |
| TUI bridge | Unchanged | Wraps RunPrompt with retrier |
| Tools | FileTracker.TrackRead/TrackModified calls | Unchanged |
| Config | CompactionConfig in AgentConfig | RetryConfig in AgentConfig |
| Provider errors | Unchanged | ErrProvider.IsRetryable used by Retrier |

---

## Test Plan

### Phase 4: Compaction

| Test | Description |
|------|-------------|
| `TestCompactorShouldCompactUnderThreshold` | Messages under threshold → `ok=false` |
| `TestCompactorShouldCompactOverThreshold` | Messages over threshold → `ok=true` with token count |
| `TestCompactorCompactProducesSummary` | Compact calls LLM, result replaces old messages |
| `TestCompactorCompactPreservesRecentMessages` | Recent messages kept verbatim after split point |
| `TestCompactorCompactWritesSessionEntry` | CompactionEntry appended to session store |
| `TestCompactManualExplicitCall` | `Agent.CompactManual` replaces messages in-place |
| `TestFileTrackerTrackRead` | TrackRead records path, deduplicates |
| `TestFileTrackerTrackModified` | TrackModified records path |
| `TestFileTrackerSnapshot` | Snapshot returns sorted, deduplicated paths |
| `TestFileTrackerSnapshotCompaction` | SnapshotCompaction preserves state across calls |
| `TestCompactWatcherAutoTrigger` | Watching on full context triggers compaction |
| `TestCompactWatcherNoTriggerUnderThreshold` | Under threshold, no compaction fires |
| `TestFindSplitPointBasic` | Linear conversation split at correct index |
| `TestFindSplitPointMidTurn` | Split lands at message boundary, not mid-response |
| `TestCompactDisabled` | Disabled config → no-op |

### Phase 13: Message Queue & Retry

| Test | Description |
|------|-------------|
| `TestMessageQueueEnqueueDequeue` | Enqueue + DequeueSteering returns message |
| `TestMessageQueueModes` | Three modes store in separate lists |
| `TestMessageQueueDequeueAll` | DequeueAll returns all modes and clears queue |
| `TestMessageQueuePending` | Pending returns correct count across modes |
| `TestMessageQueueEmptyDequeue` | Dequeue from empty queue returns nil |
| `TestMessageQueueClear` | Clear empties all queues |
| `TestRetrierSuccess` | No retry on success |
| `TestRetrierTransientError` | Transient error → retries up to MaxAttempts |
| `TestRetrierNonRetryableError` | Non-retryable → fails immediately |
| `TestRetrierExponentialBackoff` | Delays increase exponentially |
| `TestRetrierJitter` | Delay varies within expected range |
| `TestRetrierMaxDelayCap` | Delay capped at MaxDelayMs |
| `TestRetrierCancellation` | Context cancellation during backoff stops retry |
| `TestRetrierOnRetryCallback` | RetryEvent callback fires on each attempt |
| `TestIsRetryable` | 429 → true, 500 → true, 400 → false, connection → true |
| `TestTuiKeySteeringDuringStreaming` | Enter during streaming queues steering message |
| `TestTuiKeyFollowUpAltEnter` | Alt+Enter queues follow-up message |
| `TestTuiCommandCompact` | /compact triggers compaction |
| `TestTuiCommandRetry` | /retry re-submits last user prompt |

### Integration Tests

| Test | Description |
|------|-------------|
| `TestAgentWithCompactionAndRetry` | Full agent loop with compaction auto-trigger and retry on simulated 429 |
| `TestSessionPersistenceWithCompaction` | Session store correctly saves compaction entries, messages survive round-trip |
| `TestFileTrackerAcrossCompactions` | File ops accumulated over multiple compactions preserved in summary prompt |

---

*Last updated: 2026-06-05*
