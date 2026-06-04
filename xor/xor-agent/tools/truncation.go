package tools

import (
	"strconv"
	"strings"
)

const (
	// MaxBytes is the maximum number of bytes allowed in a tool result.
	MaxBytes = 50 * 1024
	// MaxLines is the maximum number of lines allowed in a tool result.
	MaxLines = 2000
)

// Truncate truncates content to within MaxBytes and MaxLines limits.
// Returns the truncated content and a boolean indicating whether truncation occurred.
// A truncation notice is appended when the content exceeds either limit.
func Truncate(content string) (string, bool) {
	truncated := false

	// Check line count first (more user-friendly to truncate by lines).
	lines := strings.Split(content, "\n")
	if len(lines) > MaxLines {
		lines = lines[:MaxLines]
		truncated = true
		content = strings.Join(lines, "\n")
	}

	// Check byte length.
	if len(content) > MaxBytes {
		content = content[:MaxBytes]
		truncated = true
	}

	if truncated {
		notice := "\n\n[Output truncated at " + strconv.Itoa(MaxLines) +
			" lines / " + strconv.Itoa(MaxBytes) + " bytes]"
		content += notice
	}

	return content, truncated
}
