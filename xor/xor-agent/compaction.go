package xoragent

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"

	xorllm "github.com/earendil-works/xor/xor-llm"
	"github.com/earendil-works/xor/xor-agent/session"
)

// ---------------------------------------------------------------------------
// Compactor
// ---------------------------------------------------------------------------

// Compactor manages context window compaction.
// It decides when compaction is needed, performs LLM summarization,
// and updates the session store.
type Compactor struct {
	store     session.SessionStore
	fileTrack *FileTracker
	llm       xorllm.Provider
	model     string
	config    CompactorConfig

	mu sync.Mutex
}

// CompactorConfig controls compaction behaviour.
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
		Enabled:          true,
		ReserveTokens:    16384,
		KeepRecentTokens: 20000,
		ContextWindow:    131072, // 128K default
	}
}

// NewCompactor creates a Compactor.
// The config should be pre-configured with defaults (see DefaultCompactorConfig).
// Zero values are used as-is (e.g. KeepRecentTokens=0 means compact all).
func NewCompactor(llm xorllm.Provider, model string, cfg CompactorConfig, store session.SessionStore, fileTrack *FileTracker) *Compactor {
	return &Compactor{
		llm:       llm,
		model:     model,
		config:    cfg,
		store:     store,
		fileTrack: fileTrack,
	}
}

// ---------------------------------------------------------------------------
// ShouldCompact
// ---------------------------------------------------------------------------

// ShouldCompact checks whether the current message list exceeds the
// context window budget. It counts tokens heuristically (4 bytes ≈ 1 token).
//
// Returns:
//   - ok=true and estimated total tokens when compaction is needed
//   - ok=false when within budget
func (c *Compactor) ShouldCompact(messages []xorllm.Message) (ok bool, totalTokens int) {
	if !c.config.Enabled {
		return false, 0
	}
	totalTokens = c.EstimateTokens(messages)
	threshold := c.config.ContextWindow - c.config.ReserveTokens
	if totalTokens <= threshold {
		return false, totalTokens
	}
	return true, totalTokens
}

// EstimateTokens provides a fast heuristic: 4 bytes ≈ 1 token,
// plus 16 tokens of overhead per message for role + framing.
func (c *Compactor) EstimateTokens(messages []xorllm.Message) int {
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
	total += len(messages) * 16
	return total
}

// ---------------------------------------------------------------------------
// Compact
// ---------------------------------------------------------------------------

// Compact performs compaction:
//  1. Walk backwards from newest message until KeepRecentTokens budget is met
//  2. Collect messages before that point for summarization
//  3. Call LLM to produce structured summary (or use fallback)
//  4. Replace old messages with summary message in context
//  5. Append CompactionEntry to session store
//  6. Update FileTracker snapshot
//
// Returns the compacted message list and a CompactionSummary describing what
// was compacted. When no compaction is needed, returns the original messages
// with a summary indicating "no compaction needed".
func (c *Compactor) Compact(ctx context.Context, sessionID session.SessionID, messages []xorllm.Message) ([]xorllm.Message, *CompactionSummary, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if len(messages) == 0 {
		return messages, nil, nil
	}

	// Step 1: Walk backwards to find the split point.
	splitIdx, _ := findSplitPoint(messages, c.config.KeepRecentTokens)

	if splitIdx == 0 {
		// Nothing to compact — all messages fit within KeepRecentTokens.
		return messages, &CompactionSummary{
			Progress:     "No compaction needed",
			MessageCount: 0,
		}, nil
	}

	// Step 2: Collect old messages for summarization.
	oldMsgs := messages[:splitIdx]

	// Step 3: Call LLM to produce structured summary, or use fallback.
	var summaryText string
	var sumErr error
	if c.llm != nil {
		summaryText, sumErr = c.summarize(ctx, oldMsgs)
		if sumErr != nil {
			log.Printf("[xor] compact summarize failed: %v — using fallback", sumErr)
			summaryText = fallbackSummary(oldMsgs)
		}
	} else {
		summaryText = fallbackSummary(oldMsgs)
	}

	// Step 3b: Build summary object.
	summary := &CompactionSummary{
		Goal:         extractGoal(summaryText),
		Progress:     summaryText,
		MessageCount: len(oldMsgs),
		TokenCount:   c.EstimateTokens(oldMsgs),
	}

	// Step 4: Replace old messages with summary message.
	summaryMsg := xorllm.NewTextMessage(xorllm.RoleAssistant, "─ Compacted conversation ─\n\n"+summaryText)

	result := make([]xorllm.Message, 0, 1+len(messages)-splitIdx)
	result = append(result, summaryMsg)
	result = append(result, messages[splitIdx:]...)

	// Step 5: Append compaction entry to session store.
	if c.store != nil && sessionID != "" {
		compEntry := session.CompactionEntry(session.SessionID(""), summaryText, len(oldMsgs))
		if err := c.store.Append(ctx, sessionID, compEntry); err != nil {
			log.Printf("[xor] compaction session write: %v", err)
		}
	}

	// Step 6: Update file tracker snapshot.
	if c.fileTrack != nil {
		c.fileTrack.SnapshotCompaction()
	}

	return result, summary, nil
}

// ---------------------------------------------------------------------------
// summarize (LLM-based)
// ---------------------------------------------------------------------------

// summarize calls the LLM to produce a structured summary of the given messages.
func (c *Compactor) summarize(ctx context.Context, messages []xorllm.Message) (string, error) {
	prompt := c.buildSummaryPrompt(messages)

	req := &xorllm.Request{
		Model:     c.model,
		Messages:  []xorllm.Message{xorllm.NewTextMessage(xorllm.RoleUser, prompt)},
		MaxTokens: 4096,
	}

	resp, err := c.llm.Complete(ctx, req)
	if err != nil {
		return "", fmt.Errorf("summarize LLM: %w", err)
	}

	summary := resp.Text()
	if !containsRequiredSections(summary) {
		summary = wrapSummary(summary)
	}

	return summary, nil
}

// buildSummaryPrompt constructs the prompt for the summarizer LLM.
// Includes FileTracker snapshot when available.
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
		if text := messageText(msg); text != "" {
			fmt.Fprintf(&b, "[%s]: %s\n\n", role, text)
		}
	}

	return b.String()
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// findSplitPoint walks the message list from the end backwards,
// accumulating token counts until KeepRecentTokens is reached.
// Returns the split index and accumulated keep tokens.
//
// The split favours keeping whole turns: user+assistant pairs. If a single
// turn exceeds KeepRecentTokens, it's still kept to avoid mid-conversation
// breaks.
func findSplitPoint(messages []xorllm.Message, keepTokens int) (splitIdx int, accumulated int) {
	if keepTokens <= 0 || len(messages) == 0 {
		return len(messages), 0
	}

	for i := len(messages) - 1; i >= 0; i-- {
		msgTokens := estimateMessageTokens(messages[i])
		if accumulated+msgTokens > keepTokens {
			// If this is a user message starting a new turn, split here.
			if messages[i].Role == xorllm.RoleUser && i > 0 {
				return i, accumulated
			}
			// Keep this message too (assistant continuation / tool result).
			accumulated += msgTokens
			continue
		}
		accumulated += msgTokens
	}
	return 0, accumulated
}

// estimateMessageTokens counts tokens for a single message.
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
	total += 16
	return total
}

// containsRequiredSections checks that the summary has the expected sections.
func containsRequiredSections(s string) bool {
	return strings.Contains(s, "## Goal") &&
		strings.Contains(s, "## Progress") &&
		(strings.Contains(s, "## Decisions") || strings.Contains(s, "## Key Decisions")) &&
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

// fallbackSummary creates a simple summary when LLM is unavailable.
func fallbackSummary(messages []xorllm.Message) string {
	return "## Goal\nConversation continuation (compacted)\n\n" +
		"## Progress\n### Done\n" +
		"- " + fmt.Sprintf("%d prior messages compacted", len(messages)) + "\n" +
		"### In Progress\n- Continuing from last state\n\n" +
		"## Key Decisions\n- See conversation history\n\n" +
		"## Next Steps\n1. Continue prior work\n\n" +
		"## Files Read\n- (see session history)\n\n" +
		"## Files Modified\n- (see session history)\n\n"
}

// messageText extracts the combined text from a Message.
func messageText(m xorllm.Message) string {
	var result string
	for _, block := range m.Content {
		switch block.Type {
		case xorllm.ContentText:
			result += block.Text
		case xorllm.ContentThinking:
			result += block.Thinking
		case xorllm.ContentToolResult:
			result += block.ToolResultText()
		}
	}
	return result
}

// extractGoal pulls the first line of the ## Goal section from a summary.
func extractGoal(summary string) string {
	idx := strings.Index(summary, "## Goal")
	if idx < 0 {
		return "Conversation continuation"
	}
	rest := summary[idx+len("## Goal"):]
	rest = strings.TrimSpace(rest)
	if nl := strings.Index(rest, "\n"); nl >= 0 {
		goal := strings.TrimSpace(rest[:nl])
		if goal != "" {
			return goal
		}
	}
	return "Conversation continuation"
}
