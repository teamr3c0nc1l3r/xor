package tui

import (
	"fmt"
	"strings"
)

// ---------------------------------------------------------------------------
// ToolBox rendering
// ---------------------------------------------------------------------------

// renderToolBox renders a single ToolBox as a styled, collapsible block.
//
// Layout:
//
//	┌─ [icon] tool_name ──────────────────────────────────┐
//	│ arguments / output                                   │
//	└──────────────────────────────────────────────────────┘
func renderToolBox(tb ToolBox, s Styles) string {
	var b strings.Builder

	// Determine icon and border color based on status.
	icon := "⚡"
	borderColor := s.ToolPending.GetForeground()

	switch tb.Status {
	case ToolRunning:
		icon = "⟳"
		borderColor = s.ToolRunning.GetForeground()
	case ToolSuccess:
		icon = "✓"
		borderColor = s.ToolSuccess.GetForeground()
	case ToolError:
		icon = "✗"
		borderColor = s.ToolError.GetForeground()
	}

	// Status label.
	statusLabel := s.MutedStyle.Render(fmt.Sprintf(" [%s]", tb.Status))

	// Title line.
	title := fmt.Sprintf("%s %s%s", icon, tb.ToolName, statusLabel)

	// Collapse/expand indicator.
	collapseIndicator := "▼"
	if tb.Collapsed {
		collapseIndicator = "▶"
	}
	title = fmt.Sprintf("%s %s", collapseIndicator, title)

	// Render the bordered box.
	box := s.ToolBoxBorder.Copy().
		BorderForeground(borderColor)

	var innerText string
	if !tb.Collapsed {
		if tb.Arguments != "" {
			innerText += s.ToolBody.Render(tb.Arguments)
		}
		if tb.Output != "" {
			if tb.Arguments != "" {
				innerText += "\n"
			}
			// Apply diff highlighting for output that looks like a diff.
			if HasDiffSections(tb.Output) {
				innerText += highlightDiff(tb.Output, s)
			} else {
				innerText += s.ToolBody.Render(tb.Output)
			}
		}
	} else {
		// Collapsed: show a one-line summary.
		switch tb.Status {
		case ToolPending:
			innerText = s.MutedStyle.Render("pending...")
		case ToolRunning:
			innerText = s.ToolRunning.Render("running...")
		case ToolSuccess:
			summary := truncateString(tb.Output, 80)
			innerText = s.MutedStyle.Render("done → " + summary)
		case ToolError:
			summary := truncateString(tb.Output, 80)
			innerText = s.ToolError.Render("error → " + summary)
		}
	}

	body := s.ToolTitle.Render(title)
	if innerText != "" {
		body += "\n" + innerText
	}

	b.WriteString(box.Render(body))
	b.WriteString("\n")

	return b.String()
}

// truncateString truncates a string to maxLen chars, appending "..." if needed.
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}
