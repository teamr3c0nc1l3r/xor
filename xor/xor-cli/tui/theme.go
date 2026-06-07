package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	tea "github.com/charmbracelet/bubbletea"
)

// ---------------------------------------------------------------------------
// Theme color tokens
// ---------------------------------------------------------------------------

// Theme holds named color tokens for the xor TUI. Tokens use hex color strings
// (e.g., "#e0e0e0") without the # prefix being required.
type Theme struct {
	Name       string `json:"name"`
	Foreground string `json:"foreground"` // primary text
	Background string `json:"background"`
	Accent     string `json:"accent"`     // highlights, links, active
	Success    string `json:"success"`    // green for positive states
	Error      string `json:"error"`      // red for errors
	Warning    string `json:"warning"`    // orange for warnings
	Muted      string `json:"muted"`      // dimmed/secondary text
	Border     string `json:"border"`     // border and separator lines
	Selection  string `json:"selection"`  // selection highlight
	Code       string `json:"code"`       // inline code

	// internal: path and mod-time for hot-reload tracking
	filePath   string
	fileModTime time.Time
}

// ---------------------------------------------------------------------------
// Built-in themes
// ---------------------------------------------------------------------------

// DarkTheme returns the default dark theme, matching the original AdaptiveColor
// dark values.
func DarkTheme() Theme {
	return Theme{
		Name:       "dark",
		Foreground: "#e0e0e0",
		Background: "#1e1e2e",
		Accent:     "#4fb3d4",
		Success:    "#5cb85c",
		Error:      "#f55",
		Warning:    "#e90",
		Muted:      "#555",
		Border:     "#555",
		Selection:  "#4fb3d4",
		Code:       "#5cb85c",
	}
}

// LightTheme returns the default light theme, matching the original AdaptiveColor
// light values.
func LightTheme() Theme {
	return Theme{
		Name:       "light",
		Foreground: "#1a1a1a",
		Background: "#fafafa",
		Accent:     "#1a6b8a",
		Success:    "#2d7d3f",
		Error:      "#b33",
		Warning:    "#c85",
		Muted:      "#999",
		Border:     "#999",
		Selection:  "#1a6b8a",
		Code:       "#2d7d3f",
	}
}

// ---------------------------------------------------------------------------
// File I/O
// ---------------------------------------------------------------------------

// ThemeDir returns the themes directory path (~/.xor/themes).
func ThemeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".xor", "themes")
	}
	return filepath.Join(home, ".xor", "themes")
}

// EnsureThemeDir creates the themes directory if it does not exist.
func EnsureThemeDir() error {
	return os.MkdirAll(ThemeDir(), 0755)
}

// ThemePath returns the full path for a theme file by name.
func ThemePath(name string) string {
	if !strings.HasSuffix(name, ".json") {
		name += ".json"
	}
	return filepath.Join(ThemeDir(), name)
}

// LoadTheme loads a Theme from a JSON file.
func LoadTheme(path string) (Theme, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Theme{}, fmt.Errorf("theme: read %s: %w", path, err)
	}

	var t Theme
	if err := json.Unmarshal(data, &t); err != nil {
		return Theme{}, fmt.Errorf("theme: parse %s: %w", path, err)
	}

	t.filePath = path
	info, err := os.Stat(path)
	if err == nil {
		t.fileModTime = info.ModTime()
	}

	// Normalise hex colours — ensure they start with #.
	t.Foreground = normaliseHex(t.Foreground)
	t.Background = normaliseHex(t.Background)
	t.Accent = normaliseHex(t.Accent)
	t.Success = normaliseHex(t.Success)
	t.Error = normaliseHex(t.Error)
	t.Warning = normaliseHex(t.Warning)
	t.Muted = normaliseHex(t.Muted)
	t.Border = normaliseHex(t.Border)
	t.Selection = normaliseHex(t.Selection)
	t.Code = normaliseHex(t.Code)

	return t, nil
}

// SaveTheme writes a Theme to a JSON file at the standard location.
func SaveTheme(t Theme) error {
	if err := EnsureThemeDir(); err != nil {
		return err
	}
	path := ThemePath(t.Name)
	data, err := json.MarshalIndent(t, "", "  ")
	if err != nil {
		return fmt.Errorf("theme: marshal: %w", err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("theme: write %s: %w", path, err)
	}
	return nil
}

// ListThemes returns the names of available theme files.
func ListThemes() ([]string, error) {
	dir := ThemeDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, strings.TrimSuffix(e.Name(), ".json"))
		}
	}
	return names, nil
}

// normaliseHex ensures a hex color string starts with #.
func normaliseHex(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	if s[0] != '#' {
		return "#" + s
	}
	return s
}

// ---------------------------------------------------------------------------
// Apply theme to styles
// ---------------------------------------------------------------------------

// Apply updates all styles in-place using the theme's color tokens.
// All prior style properties (bold, margin, padding, borders, etc.) are
// preserved — only the colour-related attributes are replaced.
func (t Theme) Apply(s *Styles) {
	fg := lipgloss.Color(t.Foreground)
	bg := lipgloss.Color(t.Background)
	accent := lipgloss.Color(t.Accent)
	green := lipgloss.Color(t.Success)
	red := lipgloss.Color(t.Error)
	orange := lipgloss.Color(t.Warning)
	subtle := lipgloss.Color(t.Muted)
	border := lipgloss.Color(t.Border)

	// Base
	s.Base = s.Base.Foreground(fg).Background(bg)

	// Separator
	s.Separator = s.Separator.Foreground(subtle)

	// Role labels
	s.UserLabel = s.UserLabel.Foreground(accent)
	s.AssistantLabel = s.AssistantLabel.Foreground(green)

	// Content
	s.UserContent = s.UserContent.Foreground(fg)
	s.AssistantContent = s.AssistantContent.Foreground(fg)

	// Status
	s.ErrorStyle = s.ErrorStyle.Foreground(red)
	s.WarningStyle = s.WarningStyle.Foreground(orange)
	s.MutedStyle = s.MutedStyle.Foreground(subtle)

	// Thinking
	s.ThinkingStyle = s.ThinkingStyle.Foreground(subtle)

	// Editor / prompt
	s.EditorStyle = s.EditorStyle.BorderForeground(border)
	s.FooterStyle = s.FooterStyle.Foreground(subtle)
	s.PromptStyle = s.PromptStyle.Foreground(accent)

	// Tool boxes
	s.ToolBoxBorder = s.ToolBoxBorder.BorderForeground(border)
	s.ToolPending = s.ToolPending.Foreground(subtle)
	s.ToolRunning = s.ToolRunning.Foreground(accent)
	s.ToolSuccess = s.ToolSuccess.Foreground(green)
	s.ToolError = s.ToolError.Foreground(red)
	s.ToolTitle = s.ToolTitle.Foreground(accent)
	s.ToolBody = s.ToolBody.Foreground(fg)
}

// ---------------------------------------------------------------------------
// Theme polling for hot reload
// ---------------------------------------------------------------------------

// ThemePollMsg is sent periodically to check whether the active theme file
// has changed on disk.
type ThemePollMsg struct{}

// themePollCmd returns a tea.Cmd that fires every 5 seconds to check the
// active theme file for modifications.
func themePollCmd() tea.Cmd {
	return tea.Tick(5*time.Second, func(t time.Time) tea.Msg {
		return ThemePollMsg{}
	})
}

// handleThemePoll checks whether the theme file at model.themePath has been
// modified. If so, it reloads the theme and reapplies it to the current styles.
// It always re-schedules the next poll.
func (m *Model) handleThemePoll() (tea.Model, tea.Cmd) {
	if m.themePath == "" {
		return m, themePollCmd()
	}

	info, err := os.Stat(m.themePath)
	if err != nil {
		// File removed — fall back to built-in.
		m.themePath = ""
		DarkTheme().Apply(&m.styles)
		m.updateViewport()
		return m, nil
	}

	if info.ModTime().After(m.themeModTime) {
		theme, err := LoadTheme(m.themePath)
		if err == nil {
			m.theme = theme
			m.themeModTime = info.ModTime()
			theme.Apply(&m.styles)
			m.updateViewport()
		}
	}

	return m, themePollCmd()
}
