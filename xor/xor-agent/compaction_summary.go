package xoragent

import (
	"fmt"
	"strings"
)

// ---------------------------------------------------------------------------
// CompactionSummary
// ---------------------------------------------------------------------------

// CompactionSummary describes what was compacted in a compaction operation.
// It preserves the essential context from the compacted messages so the
// agent can continue working without loss of critical information.
type CompactionSummary struct {
	// Goal is the original goal of the conversation.
	Goal string `json:"goal"`

	// Progress describes what has been accomplished (the full summary text).
	Progress string `json:"progress"`

	// Decisions lists key decisions made during the compacted portion.
	Decisions []string `json:"decisions,omitempty"`

	// NextSteps lists what remains to be done.
	NextSteps []string `json:"nextSteps,omitempty"`

	// FilesRead lists files that were read in the compacted portion.
	FilesRead []string `json:"filesRead,omitempty"`

	// FilesModified lists files that were created or modified.
	FilesModified []string `json:"filesModified,omitempty"`

	// TokenCount is the estimated token count of the original messages.
	TokenCount int `json:"tokenCount"`

	// MessageCount is the number of messages that were compacted.
	MessageCount int `json:"messageCount"`
}

// Format produces a structured markdown summary for injection into
// the system prompt. The output includes all non-empty fields in an
// easy-to-scan format.
func (s *CompactionSummary) Format() string {
	var b strings.Builder

	b.WriteString("## Conversation Summary (compacted)\n\n")

	if s.Goal != "" {
		fmt.Fprintf(&b, "**Goal:** %s\n\n", s.Goal)
	}

	if s.TokenCount > 0 || s.MessageCount > 0 {
		b.WriteString("**Scope:** ")
		if s.MessageCount > 0 {
			fmt.Fprintf(&b, "%d messages", s.MessageCount)
			if s.TokenCount > 0 {
				fmt.Fprintf(&b, " (~%d tokens)", s.TokenCount)
			}
		} else if s.TokenCount > 0 {
			fmt.Fprintf(&b, "~%d tokens", s.TokenCount)
		}
		b.WriteString(" compacted\n\n")
	}

	if s.Progress != "" {
		b.WriteString("### Progress\n")
		b.WriteString(s.Progress)
		b.WriteString("\n")
	}

	if len(s.Decisions) > 0 {
		b.WriteString("### Key Decisions\n")
		for _, d := range s.Decisions {
			fmt.Fprintf(&b, "- %s\n", d)
		}
		b.WriteString("\n")
	}

	if len(s.NextSteps) > 0 {
		b.WriteString("### Next Steps\n")
		for i, ns := range s.NextSteps {
			fmt.Fprintf(&b, "%d. %s\n", i+1, ns)
		}
		b.WriteString("\n")
	}

	if len(s.FilesRead) > 0 {
		b.WriteString("### Files Read\n")
		for _, f := range s.FilesRead {
			fmt.Fprintf(&b, "- `%s`\n", f)
		}
		b.WriteString("\n")
	}

	if len(s.FilesModified) > 0 {
		b.WriteString("### Files Modified\n")
		for _, f := range s.FilesModified {
			fmt.Fprintf(&b, "- `%s`\n", f)
		}
		b.WriteString("\n")
	}

	return b.String()
}

// String returns a compact one-line description of the summary.
func (s *CompactionSummary) String() string {
	if s == nil {
		return "no compaction"
	}
	return fmt.Sprintf("compacted %d messages (~%d tokens): %s",
		s.MessageCount, s.TokenCount, truncateString(s.Goal, 60))
}

// truncateString truncates a string to the given length with ellipsis.
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}
