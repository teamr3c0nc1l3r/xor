package prompts

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ---------------------------------------------------------------------------
// PromptLoader
// ---------------------------------------------------------------------------

// PromptLoader discovers and loads prompt templates from well-known
// directories. Templates support positional argument expansion via $1, $2,
// and $@ placeholders.
type PromptLoader struct {
	// discovered tracks whether discovery has been run at least once.
	discovered bool

	// templates caches the most recently discovered templates.
	templates []PromptTemplate

	// names maps name -> PromptTemplate for quick lookup.
	names map[string]PromptTemplate
}

// NewPromptLoader creates a new PromptLoader. Discovery is lazy —
// no filesystem I/O happens until DiscoverTemplates or Get is called.
func NewPromptLoader() *PromptLoader {
	return &PromptLoader{
		names: make(map[string]PromptTemplate),
	}
}

// promptSearchDirs returns the directories to search for prompt template
// files, in priority order.
func promptSearchDirs() []string {
	home, _ := os.UserHomeDir()
	var dirs []string

	candidates := []string{
		filepath.Join(home, ".xor", "prompts"),
		".xor", "prompts",
	}

	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			dirs = append(dirs, p)
		}
	}
	return dirs
}

// DiscoverTemplates scans all prompt directories and returns the discovered
// templates. Results are cached; subsequent calls return the same slice
// unless ForceDiscovery is called first.
func (l *PromptLoader) DiscoverTemplates() ([]PromptTemplate, error) {
	if l.discovered {
		return l.templates, nil
	}

	var found []PromptTemplate
	dirs := promptSearchDirs()

	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			if !strings.HasSuffix(entry.Name(), ".md") {
				continue
			}

			tmplPath := filepath.Join(dir, entry.Name())
			tmpl, err := loadTemplate(tmplPath)
			if err != nil {
				fmt.Fprintf(os.Stderr, "xor-agent/prompts: warning: skipping template %q: %v\n", entry.Name(), err)
				continue
			}
			// Higher-priority directory wins for same name.
			if _, exists := l.names[tmpl.Name]; exists {
				continue
			}
			l.names[tmpl.Name] = tmpl
			found = append(found, tmpl)
		}
	}

	l.templates = found
	l.discovered = true
	return found, nil
}

// ForceDiscovery clears the cache and forces re-discovery on the next call.
func (l *PromptLoader) ForceDiscovery() {
	l.discovered = false
	l.templates = nil
	l.names = make(map[string]PromptTemplate)
}

// Get returns the named template. Returns nil if no template with that
// name was found during discovery.
func (l *PromptLoader) Get(name string) *PromptTemplate {
	if !l.discovered {
		return nil
	}
	t, ok := l.names[name]
	if !ok {
		return nil
	}
	return &t
}

// Expand performs positional argument substitution on the template content.
// $1, $2, ..., $N are replaced with the corresponding args elements (1-indexed).
// $@ is replaced with all args joined by spaces.
// Returns the expanded string.
func (l *PromptLoader) Expand(tmpl PromptTemplate, args []string) string {
	content := tmpl.Content
	if len(args) == 0 {
		// No args — just strip any remaining $ placeholders.
		content = strings.ReplaceAll(content, "$@", "")
		for i := 1; i <= 9; i++ {
			placeholder := fmt.Sprintf("$%d", i)
			content = strings.ReplaceAll(content, placeholder, "")
		}
		return content
	}

	// Expand $@ to all args joined by space.
	allArgs := strings.Join(args, " ")
	content = strings.ReplaceAll(content, "$@", allArgs)

	// Expand $1, $2, ..., $9.
	for i, arg := range args {
		placeholder := fmt.Sprintf("$%d", i+1)
		content = strings.ReplaceAll(content, placeholder, arg)
	}

	return content
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// loadTemplate reads a .md file from disk and returns a PromptTemplate.
// The name is derived from the file name (without extension).
// The description is taken from the first heading line if present.
func loadTemplate(path string) (PromptTemplate, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return PromptTemplate{}, fmt.Errorf("reading %s: %w", path, err)
	}

	content := string(data)
	name := strings.TrimSuffix(filepath.Base(path), ".md")
	description := extractDescription(content)

	return PromptTemplate{
		Name:        name,
		Content:     content,
		Description: description,
	}, nil
}

// extractDescription extracts a brief description from the template content.
// It looks for the first markdown heading (## ...) or h1 (# ...) and uses
// that as the description. Falls back to the beginning of the content if no
// heading is found.
func extractDescription(content string) string {
	lines := strings.SplitN(content, "\n", 10)
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# ") || strings.HasPrefix(trimmed, "## ") {
			return strings.TrimSpace(trimmed[2:])
		}
	}
	if len(content) > 60 {
		return strings.TrimSpace(content[:60]) + "..."
	}
	return strings.TrimSpace(content)
}
