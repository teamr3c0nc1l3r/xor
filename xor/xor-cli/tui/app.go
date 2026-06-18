package tui

import (
	"fmt"
	"os"
	"path/filepath"

	agentcontext "github.com/earendil-works/xor/xor-agent/context"
	xoragent "github.com/earendil-works/xor/xor-agent"
	"github.com/earendil-works/xor/xor-agent/prompts"
	"github.com/earendil-works/xor/xor-agent/skills"
	xorllm "github.com/earendil-works/xor/xor-llm"
	tea "github.com/charmbracelet/bubbletea"
)

// ---------------------------------------------------------------------------
// RunOptions
// ---------------------------------------------------------------------------

// RunOptions configures the TUI program.
type RunOptions struct {
	// Agent is the xoragent.Agent to use for completions.
	Agent *xoragent.Agent

	// ModelName is the display name of the active model (shown in footer).
	ModelName string

	// Thinking selects the initial thinking level for the session.
	// Empty or "none" means thinking is disabled. The user can cycle
	// this with Ctrl+Shift+T at runtime.
	Thinking xorllm.ThinkingLevel

	// CWD is the current working directory (shown in footer).
	CWD string

	// ThemeName selects an installed theme (loaded from ~/.xor/themes/<name>.json).
	// Empty string uses the built-in dark theme.
	ThemeName string

	// Models is the list of available models for Ctrl+P cycling in the TUI.
	// If nil or empty, model cycling is disabled.
	Models []xorllm.Model

	// LoadedSkills is the list of skills discovered at startup. Surfaces
	// in the welcome screen so the user knows which skills are available.
	LoadedSkills []skills.Skill

	// LoadedContextFiles is the list of context files (AGENTS.md, CLAUDE.md)
	// discovered at startup. Surfaces in the welcome screen.
	LoadedContextFiles []agentcontext.ContextFile

	// LoadedPromptTemplates is the list of prompt templates discovered
	// at startup. Surfaces in the welcome screen.
	LoadedPromptTemplates []prompts.PromptTemplate
}

// ---------------------------------------------------------------------------
// Run
// ---------------------------------------------------------------------------

// Run launches the Bubble Tea TUI program. It blocks until the user quits,
// then returns an error if the program failed unexpectedly.
func Run(opts RunOptions) error {
	if opts.CWD == "" {
		var err error
		opts.CWD, err = os.Getwd()
		if err != nil {
			opts.CWD = "."
		}
	}

	if opts.ModelName == "" {
		opts.ModelName = "xor"
	}

	m := NewModel(
		opts.Agent, opts.ModelName, opts.CWD, opts.Models, opts.Thinking,
		opts.LoadedSkills, opts.LoadedContextFiles, opts.LoadedPromptTemplates,
	)

	// Load theme if specified.
	if opts.ThemeName != "" {
		themePath := ThemePath(opts.ThemeName)
		if theme, err := LoadTheme(themePath); err == nil {
			m.theme = theme
			m.themePath = themePath
			m.themeModTime = theme.fileModTime
			theme.Apply(&m.styles)
		}
	} else {
		// Check for default theme file.
		defaultPath := filepath.Join(ThemeDir(), "default.json")
		if theme, err := LoadTheme(defaultPath); err == nil {
			m.theme = theme
			m.themePath = defaultPath
			m.themeModTime = theme.fileModTime
			theme.Apply(&m.styles)
		}
	}

	p := tea.NewProgram(m, tea.WithAltScreen())

	finalModel, err := p.Run()
	if err != nil {
		return fmt.Errorf("tui: %w", err)
	}

	_ = finalModel // the final model carries the conversation, ignored for now
	return nil
}
