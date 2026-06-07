package tui

import (
	"fmt"
	"strings"
)

// ---------------------------------------------------------------------------
// Thinking block rendering
// ---------------------------------------------------------------------------

// ThinkingLevel represents how deeply nested the thinking content is.
// Level 0 is top-level thinking (e.g., the model's own reasoning trace).
// Higher levels represent sub-thoughts or nested reasoning chains.
type ThinkingLevel int

const (
	ThinkingLevelTop   ThinkingLevel = 0
	ThinkingLevelMid   ThinkingLevel = 1
	ThinkingLevelDeep  ThinkingLevel = 2
	ThinkingLevelDebug ThinkingLevel = 3
)

// String returns a short label for the thinking level.
func (l ThinkingLevel) String() string {
	switch l {
	case ThinkingLevelTop:
		return ""
	case ThinkingLevelMid:
		return "[L1]"
	case ThinkingLevelDeep:
		return "[L2]"
	case ThinkingLevelDebug:
		return "[DBG]"
	default:
		return fmt.Sprintf("[L%d]", l)
	}
}

// RenderThinking renders a string of thinking content as a styled, collapsible
// block. It returns the rendered string, suitable for inclusion in the
// conversation viewport.
//
// Parameters:
//   - content: the raw thinking text to render.
//   - collapsed: if true, only a header line is shown.
//   - styles: the active Styles for colouring.
func RenderThinking(content string, collapsed bool, styles Styles) string {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return ""
	}

	lines := strings.Split(trimmed, "\n")
	lineCount := len(lines)

	// Compute a rough level from leading whitespace.
	level := detectThinkingLevel(trimmed)

	// ── Header ────────────────────────────────────────────────────────
	var b strings.Builder

	icon := "▼"
	if collapsed {
		icon = "▶"
	}

	levelLabel := level.String()
	if levelLabel != "" {
		levelLabel = " " + levelLabel
	}

	plural := ""
	if lineCount != 1 {
		plural = "s"
	}
	header := fmt.Sprintf("%s thinking%s — %d line%s", icon, levelLabel, lineCount, plural)
	b.WriteString(styles.ThinkingStyle.Render(header))
	b.WriteString("\n")

	// ── Content (when expanded) ───────────────────────────────────────
	if !collapsed {
		for _, line := range lines {
			if line == "" {
				continue
			}
			b.WriteString(styles.ThinkingStyle.Render(" ▸ " + line))
			b.WriteString("\n")
		}
	}

	return b.String()
}

// detectThinkingLevel estimates the nesting depth of thinking content by
// measuring the leading whitespace of the first content line.
func detectThinkingLevel(content string) ThinkingLevel {
	for _, line := range strings.Split(content, "\n") {
		stripped := strings.TrimLeft(line, " \t")
		if stripped == "" || stripped == line {
			continue
		}
		indent := len(line) - len(stripped)
		switch {
		case indent <= 2:
			return ThinkingLevelTop
		case indent <= 4:
			return ThinkingLevelMid
		case indent <= 8:
			return ThinkingLevelDeep
		default:
			return ThinkingLevelDebug
		}
	}
	return ThinkingLevelTop
}
