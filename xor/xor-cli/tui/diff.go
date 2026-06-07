package tui

import "strings"

// ---------------------------------------------------------------------------
// Diff highlighting
// ---------------------------------------------------------------------------

// HasDiffSections returns true if the text contains lines that look like diff
// output (+, -, or @@ prefixes). It is a cheap heuristic used to decide
// whether to apply highlightDiff on a block of text.
func HasDiffSections(text string) bool {
	if len(text) == 0 {
		return false
	}
	idx := 0
	for _, line := range strings.Split(text, "\n") {
		if len(line) == 0 {
			continue
		}
		// Check up to the first 30 non-empty lines.
		switch line[0] {
		case '+', '-':
			// Exclude +++ / --- headers.
			if !strings.HasPrefix(line, "+++") && !strings.HasPrefix(line, "---") {
				return true
			}
		case '@':
			if strings.HasPrefix(line, "@@") {
				return true
			}
		}
		idx++
		if idx > 30 {
			return false
		}
	}
	return false
}

// highlightDiff applies per-line diff syntax colouring to a block of text.
//
// Rules:
//   - Lines starting with '@@' are rendered in the accent colour (cyan/blue).
//   - Lines starting with '+' (but not '+++') are rendered in green (success).
//   - Lines starting with '-' (but not '---') are rendered in red (error).
//   - All other lines are rendered in the standard ToolBody style.
func highlightDiff(text string, s Styles) string {
	if text == "" {
		return text
	}

	lines := strings.Split(text, "\n")
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, "@@"):
			lines[i] = s.ToolRunning.Render(line)

		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			lines[i] = s.ToolSuccess.Render(line)

		case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
			lines[i] = s.ToolError.Render(line)

		default:
			lines[i] = s.ToolBody.Render(line)
		}
	}
	return strings.Join(lines, "\n")
}
