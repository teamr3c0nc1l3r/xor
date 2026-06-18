package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// ---------------------------------------------------------------------------
// View
// ---------------------------------------------------------------------------

// View implements tea.Model.View.
func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "Initializing..."
	}

	var b strings.Builder

	// ── Main output area ──────────────────────────────────────────────
	b.WriteString(m.renderMainArea())

	// ── Separator ─────────────────────────────────────────────────────
	b.WriteString("\n")
	separator := strings.Repeat("─", max(0, m.width-2))
	b.WriteString(m.styles.MutedStyle.Render(separator))
	b.WriteString("\n")

	// ── Quit warning ──────────────────────────────────────────────────
	if m.showQuitMsg {
		b.WriteString(m.styles.WarningStyle.Render(
			"⚠ Press Ctrl+C again to quit\n",
		))
	}

	// ── Footer ───────────────────────────────────────────────────────
	if m.footer.Visible {
		b.WriteString(m.renderFooter())
		b.WriteString("\n")
	}

	// ── Editor ───────────────────────────────────────────────────────
	b.WriteString(m.renderEditor())

	return b.String()
}

// ---------------------------------------------------------------------------
// Main area rendering
// ---------------------------------------------------------------------------

func (m Model) renderMainArea() string {
	if len(m.entries) == 0 && m.mode == ModeInput {
		return m.renderWelcome()
	}

	return m.viewport.View()
}

// renderWelcome shows the welcome screen when the conversation is empty.
func (m Model) renderWelcome() string {
	var b strings.Builder

	// Center the welcome message in the viewport area.
	welcomeStyle := lipgloss.NewStyle().
		Width(m.viewport.Width).
		Height(m.viewport.Height).
		Align(lipgloss.Center, lipgloss.Center)

	version := "xor v0.1.0"
	if m.modelName != "" {
		version += " — " + m.modelName
	}

	content := fmt.Sprintf(
		"%s\n\n%s\n\n%s\n%s\n%s\n%s\n%s\n%s\n%s",
		m.styles.AssistantLabel.Render("xor coding agent"),
		m.styles.MutedStyle.Render(version),
		m.styles.MutedStyle.Render("Type a message and press Enter to start."),
		m.styles.MutedStyle.Render("Ctrl+C twice to quit. Esc to cancel."),
		m.styles.MutedStyle.Render("Shift+Enter for multiline."),
		m.styles.MutedStyle.Render("↑↓ for history, PgUp/PgDn to scroll."),
		m.styles.MutedStyle.Render("!command runs cmd, feeds to LLM; !! just shows output."),
		m.styles.MutedStyle.Render("Ctrl+T toggles thinking; Ctrl+O toggles tool boxes."),
		m.styles.MutedStyle.Render("Ctrl+P cycles through available models."),
	)

	b.WriteString(welcomeStyle.Render(content))
	return b.String()
}

// ---------------------------------------------------------------------------
// Footer rendering
// ---------------------------------------------------------------------------

func (m Model) renderFooter() string {
	var parts []string

	// Model name.
	if m.modelName != "" {
		parts = append(parts, m.styles.MutedStyle.Render(m.modelName))
	}

	// Token count.
	if m.footer.TokenCount > 0 {
		tokenStr := fmt.Sprintf("%d tokens", m.footer.TokenCount)
		parts = append(parts, m.styles.MutedStyle.Render(tokenStr))
	}

	// Thinking level.
	if m.footer.Thinking != "" && m.footer.Thinking != "none" {
		parts = append(parts, m.styles.MutedStyle.Render(
			fmt.Sprintf("thinking: %s", m.footer.Thinking),
		))
	}

	// CWD.
	if m.cwd != "" {
		cwdStr := m.styles.MutedStyle.Render(shortenPath(m.cwd, 30))
		parts = append(parts, cwdStr)
	}

	// Streaming indicator.
	if m.mode == ModeStreaming {
		spinnerStr := m.spinner.View()
		parts = append(parts, m.styles.WarningStyle.Render(spinnerStr+" xor is thinking..."))
	}

	if len(parts) == 0 {
		return ""
	}

	// Join with │ separator.
	separator := m.styles.MutedStyle.Render(" │ ")
	footerStr := strings.Join(parts, separator)

	// Pad to terminal width so residual characters from a longer
	// previous footer (e.g. " ⣾ xor is thinking...") are fully
	// overwritten instead of lingering on screen.
	if m.width > 0 {
		// Get the visible length (strip ANSI from styles used above)
		if pad := m.width - 2 - lipgloss.Width(footerStr); pad > 0 {
			footerStr += strings.Repeat(" ", pad)
		}
	}

	return footerStr
}

// ---------------------------------------------------------------------------
// Editor rendering
// ---------------------------------------------------------------------------

func (m Model) renderEditor() string {
	editorContent := m.editor.inner.View()
	return m.styles.EditorStyle.Render(editorContent)
}

// ---------------------------------------------------------------------------
// Utilities
// ---------------------------------------------------------------------------

// shortenPath shortens a file path to at most maxLen characters by
// truncating the middle.
func shortenPath(p string, maxLen int) string {
	if len(p) <= maxLen {
		return p
	}
	// Keep first 1/3 and last 2/3
	first := len(p) / 3
	last := len(p) - maxLen + 3 // +3 for "..."
	if last <= first+3 {
		return "..." + p[len(p)-maxLen+3:]
	}
	return p[:first] + "..." + p[last:]
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
