package prompts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func newPromptTestDirs(t *testing.T) (string, func()) {
	t.Helper()
	root, err := os.MkdirTemp("", "xor-prompts-test-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	return root, func() { os.RemoveAll(root) }
}

func writeTemplate(t *testing.T, dir, name, content string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return path
}

// ---------------------------------------------------------------------------
// extractDescription tests
// ---------------------------------------------------------------------------

func TestExtractDescription(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected string
	}{
		{
			name:     "h1 heading",
			content:  "# Code Review\n\nReview pull requests.",
			expected: "Code Review",
		},
		{
			name:     "h2 heading",
			content:  "## Debugging\n\nDebug issues.",
			expected: "Debugging",
		},
		{
			name:     "no heading, short content",
			content:  "Just a brief description",
			expected: "Just a brief description",
		},
		{
			name:     "empty content",
			content:  "",
			expected: "",
		},
		{
			name:     "heading not first line",
			content:  "\n\n# Late Heading\n\nBody",
			expected: "Late Heading",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			desc := extractDescription(tt.content)
			if desc != tt.expected {
				t.Fatalf("expected %q, got %q", tt.expected, desc)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// loadTemplate tests
// ---------------------------------------------------------------------------

func TestLoadTemplate(t *testing.T) {
	root, cleanup := newPromptTestDirs(t)
	defer cleanup()

	writeTemplate(t, root, "code-review.md", "# Code Review\n\nReview all code changes thoroughly.\nArgs: $1")

	tmpl, err := loadTemplate(filepath.Join(root, "code-review.md"))
	if err != nil {
		t.Fatalf("loadTemplate: %v", err)
	}
	if tmpl.Name != "code-review" {
		t.Fatalf("expected name 'code-review', got %q", tmpl.Name)
	}
	if tmpl.Description != "Code Review" {
		t.Fatalf("expected description 'Code Review', got %q", tmpl.Description)
	}
	if !strings.Contains(tmpl.Content, "$1") {
		t.Fatal("expected content to include $1 placeholder")
	}
}

func TestLoadTemplateMissing(t *testing.T) {
	_, err := loadTemplate("/nonexistent/template.md")
	if err == nil {
		t.Fatal("expected error for nonexistent template")
	}
}

// ---------------------------------------------------------------------------
// DiscoverTemplates tests
// ---------------------------------------------------------------------------

func TestDiscoverTemplates(t *testing.T) {
	root, cleanup := newPromptTestDirs(t)
	defer cleanup()

	promptsDir := filepath.Join(root, ".xor", "prompts")
	os.MkdirAll(promptsDir, 0o755)

	writeTemplate(t, promptsDir, "review.md", "# Review\nReview code.")
	writeTemplate(t, promptsDir, "debug.md", "# Debug\nDebug issues.")
	writeTemplate(t, promptsDir, "ARCHIVE.txt", "# Archive\nSkipped — not .md")

	origHome := os.Getenv("HOME")
	os.Setenv("HOME", root)
	defer os.Setenv("HOME", origHome)

	loader := NewPromptLoader()
	templates, err := loader.DiscoverTemplates()
	if err != nil {
		t.Fatalf("DiscoverTemplates: %v", err)
	}
	if len(templates) != 2 {
		t.Fatalf("expected 2 templates, got %d", len(templates))
	}

	names := make(map[string]bool)
	for _, t := range templates {
		names[t.Name] = true
	}
	if !names["review"] {
		t.Fatal("expected 'review' template")
	}
	if !names["debug"] {
		t.Fatal("expected 'debug' template")
	}
}

func TestDiscoverTemplatesPriority(t *testing.T) {
	root, cleanup := newPromptTestDirs(t)
	defer cleanup()

	userPrompts := filepath.Join(root, ".xor", "prompts")
	projectPrompts := filepath.Join(root, "project", ".xor", "prompts")
	os.MkdirAll(userPrompts, 0o755)
	os.MkdirAll(projectPrompts, 0o755)

	// Same name in both locations.
	writeTemplate(t, userPrompts, "common.md", "# User version")
	writeTemplate(t, projectPrompts, "common.md", "# Project version")

	origHome := os.Getenv("HOME")
	os.Setenv("HOME", root)
	defer os.Setenv("HOME", origHome)

	loader := NewPromptLoader()
	templates, err := loader.DiscoverTemplates()
	if err != nil {
		t.Fatalf("DiscoverTemplates: %v", err)
	}

	// Should have only "common" from ~/.xor/prompts (higher priority).
	found := false
	for _, tmpl := range templates {
		if tmpl.Name == "common" {
			found = true
			if !strings.Contains(tmpl.Content, "User version") {
				t.Fatalf("expected User version to win, got: %s", tmpl.Content)
			}
		}
	}
	if !found {
		t.Fatal("expected 'common' template")
	}
	if len(templates) != 1 {
		t.Fatalf("expected 1 template, got %d", len(templates))
	}
}

func TestDiscoverTemplatesCache(t *testing.T) {
	root, cleanup := newPromptTestDirs(t)
	defer cleanup()

	promptsDir := filepath.Join(root, ".xor", "prompts")
	os.MkdirAll(promptsDir, 0o755)

	origHome := os.Getenv("HOME")
	os.Setenv("HOME", root)
	defer os.Setenv("HOME", origHome)

	loader := NewPromptLoader()

	// First call: empty.
	templates, err := loader.DiscoverTemplates()
	if err != nil {
		t.Fatalf("DiscoverTemplates: %v", err)
	}
	if len(templates) != 0 {
		t.Fatalf("expected 0 templates initially, got %d", len(templates))
	}

	// Add a template.
	writeTemplate(t, promptsDir, "later.md", "# Later\nAdded after first discovery.")

	// Second call without ForceDiscovery: cached.
	templates, err = loader.DiscoverTemplates()
	if err != nil {
		t.Fatalf("DiscoverTemplates: %v", err)
	}
	if len(templates) != 0 {
		t.Fatalf("expected 0 templates (cached), got %d", len(templates))
	}

	// Force and re-discover.
	loader.ForceDiscovery()
	templates, err = loader.DiscoverTemplates()
	if err != nil {
		t.Fatalf("DiscoverTemplates: %v", err)
	}
	if len(templates) != 1 {
		t.Fatalf("expected 1 template after force, got %d", len(templates))
	}
}

// ---------------------------------------------------------------------------
// Get tests
// ---------------------------------------------------------------------------

func TestGetTemplate(t *testing.T) {
	root, cleanup := newPromptTestDirs(t)
	defer cleanup()

	promptsDir := filepath.Join(root, ".xor", "prompts")
	os.MkdirAll(promptsDir, 0o755)
	writeTemplate(t, promptsDir, "my-template.md", "# My Template\nBody")

	origHome := os.Getenv("HOME")
	os.Setenv("HOME", root)
	defer os.Setenv("HOME", origHome)

	loader := NewPromptLoader()
	loader.DiscoverTemplates()

	tmpl1 := loader.Get("my-template")
	if tmpl1 == nil {
		t.Fatal("expected non-nil template")
	}
	if tmpl1.Name != "my-template" {
		t.Fatalf("expected name 'my-template', got %q", tmpl1.Name)
	}

	tmpl2 := loader.Get("nonexistent")
	if tmpl2 != nil {
		t.Fatal("expected nil for nonexistent template")
	}
}

// ---------------------------------------------------------------------------
// Expand tests
// ---------------------------------------------------------------------------

func TestExpand(t *testing.T) {
	root, cleanup := newPromptTestDirs(t)
	defer cleanup()

	promptsDir := filepath.Join(root, ".xor", "prompts")
	os.MkdirAll(promptsDir, 0o755)
	writeTemplate(t, promptsDir, "greet.md", "Hello $1! Your job is $2.\nAll args: $@")

	origHome := os.Getenv("HOME")
	os.Setenv("HOME", root)
	defer os.Setenv("HOME", origHome)

	loader := NewPromptLoader()
	loader.DiscoverTemplates()
	tmpl := loader.Get("greet")
	if tmpl == nil {
		t.Fatal("expected non-nil template")
	}

	tests := []struct {
		name     string
		args     []string
		expected string
	}{
		{
			name:     "single arg",
			args:     []string{"Alice"},
			expected: "Hello Alice! Your job is $2.\nAll args: Alice",
		},
		{
			name:     "multiple args",
			args:     []string{"Bob", "testing"},
			expected: "Hello Bob! Your job is testing.\nAll args: Bob testing",
		},
		{
			name:     "no args",
			args:     nil,
			expected: "Hello ! Your job is .\nAll args: ",
		},
		{
			name:     "extra args beyond placeholders",
			args:     []string{"Charlie", "coding", "extra"},
			expected: "Hello Charlie! Your job is coding.\nAll args: Charlie coding extra",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := loader.Expand(*tmpl, tt.args)
			if result != tt.expected {
				t.Fatalf("expected %q, got %q", tt.expected, result)
			}
		})
	}
}

func TestExpandPreservesOriginal(t *testing.T) {
	// Verify that Expand does not modify the original template content.
	loader := NewPromptLoader()
	tmpl := PromptTemplate{
		Name:    "test",
		Content: "Hello $1! $@",
	}

	// Expand with args.
	_ = loader.Expand(tmpl, []string{"World"})
	if tmpl.Content != "Hello $1! $@" {
		t.Fatal("Expand must not modify the original template content")
	}
}

func TestExpandMultipleSamePlaceholder(t *testing.T) {
	loader := NewPromptLoader()
	tmpl := PromptTemplate{
		Name:    "repeat",
		Content: "$1, $1, $1",
	}

	result := loader.Expand(tmpl, []string{"echo"})
	if result != "echo, echo, echo" {
		t.Fatalf("expected 'echo, echo, echo', got %q", result)
	}
}

func TestExpandAllArgsOnly(t *testing.T) {
	loader := NewPromptLoader()
	tmpl := PromptTemplate{
		Name:    "summarize",
		Content: "Summarize: $@",
	}

	result := loader.Expand(tmpl, []string{"a", "b", "c"})
	if result != "Summarize: a b c" {
		t.Fatalf("expected 'Summarize: a b c', got %q", result)
	}
}

// ---------------------------------------------------------------------------
// ForceDiscovery tests
// ---------------------------------------------------------------------------

func TestForceDiscoveryPrompts(t *testing.T) {
	root, cleanup := newPromptTestDirs(t)
	defer cleanup()

	promptsDir := filepath.Join(root, ".xor", "prompts")
	os.MkdirAll(promptsDir, 0o755)
	writeTemplate(t, promptsDir, "cached.md", "# Cached")

	origHome := os.Getenv("HOME")
	os.Setenv("HOME", root)
	defer os.Setenv("HOME", origHome)

	loader := NewPromptLoader()
	loader.DiscoverTemplates()

	if loader.templates == nil || len(loader.templates) != 1 {
		t.Fatalf("expected 1 cached template, got %d", len(loader.templates))
	}

	loader.ForceDiscovery()
	if loader.templates != nil {
		t.Fatal("expected nil templates after ForceDiscovery")
	}
	if len(loader.names) != 0 {
		t.Fatal("expected empty names after ForceDiscovery")
	}
}
