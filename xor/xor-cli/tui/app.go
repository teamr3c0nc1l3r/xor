package tui

import (
	"fmt"
	"os"

	xoragent "github.com/earendil-works/xor/xor-agent"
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

	// CWD is the current working directory (shown in footer).
	CWD string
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

	m := NewModel(opts.Agent, opts.ModelName, opts.CWD)

	p := tea.NewProgram(m, tea.WithAltScreen())

	finalModel, err := p.Run()
	if err != nil {
		return fmt.Errorf("tui: %w", err)
	}

	_ = finalModel // the final model carries the conversation, ignored for now
	return nil
}
