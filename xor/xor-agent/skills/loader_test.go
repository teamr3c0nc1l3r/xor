package skills

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// newSkillTestDirs creates a temporary directory structure for testing
// skill discovery. Returns the temp root and a cleanup function.
func newSkillTestDirs(t *testing.T) (string, func()) {
	t.Helper()
	root, err := os.MkdirTemp("", "xor-skills-test-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	return root, func() { os.RemoveAll(root) }
}

// writeSkill creates a SKILL.md file at dir/name/SKILL.md with the
// given frontmatter and body.
func writeSkill(t *testing.T, dir, name, frontmatter, body string) string {
	t.Helper()
	skillDir := filepath.Join(dir, name)
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	var content strings.Builder
	if frontmatter != "" {
		content.WriteString("---\n")
		content.WriteString(frontmatter)
		content.WriteString("\n---\n")
	}
	content.WriteString(body)
	path := filepath.Join(skillDir, "SKILL.md")
	if err := os.WriteFile(path, []byte(content.String()), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return path
}

// skillLoaderWithDirs sets up a SkillLoader whose searchPaths return the
// given directories instead of the defaults.
func skillLoaderWithDirs(dirs []string) *SkillLoader {
	return &SkillLoader{
		names: make(map[string]Skill),
	}
}

// loaderFromDirs creates a loader, replaces the searchPaths by patching
// the function via the package var... actually we'll just create temp
// dirs and set home appropriately by using os.Setenv.
// Instead we test directly: we create the temp structure and call
// loadSkill / parseFrontmatter internals, plus we test the exported API
// with known paths.

// ---------------------------------------------------------------------------
// parseFrontmatter tests
// ---------------------------------------------------------------------------

func TestParseFrontmatter(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		wantDesc string
		wantLen  int
	}{
		{
			name:    "no frontmatter",
			content: "Just a description\nNo markers here.",
			wantLen: 0,
		},
		{
			name: "with frontmatter",
			content: `---
description: Test skill for unit testing
version: 1
tags:
  - test
  - demo
---
# Skill Body

Some content here.`,
			wantDesc: "Test skill for unit testing",
			wantLen:  3,
		},
		{
			name: "frontmatter with no newline before closing",
			content: `---
description: inline
---`,
			wantDesc: "inline",
			wantLen:  1,
		},
		{
			name:     "just dashes",
			content:  "---\ninvalid",
			wantLen:  0,
		},
		{
			name: "empty frontmatter",
			content: `---
---
Body`,
			wantLen: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fm := parseFrontmatter(tt.content)
			if len(fm) != tt.wantLen {
				t.Fatalf("expected %d frontmatter keys, got %d", tt.wantLen, len(fm))
			}
			if tt.wantDesc != "" {
				if desc, ok := fm["description"]; !ok {
					t.Fatal("expected 'description' key in frontmatter")
				} else if desc != tt.wantDesc {
					t.Fatalf("expected description %q, got %v", tt.wantDesc, desc)
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// loadSkill tests
// ---------------------------------------------------------------------------

func TestLoadSkill(t *testing.T) {
	root, cleanup := newSkillTestDirs(t)
	defer cleanup()

	writeSkill(t, root, "test-skill", "description: A test skill\nkey: value", "# Test\n\nBody content")

	skillDir := filepath.Join(root, "test-skill")
	skillPath := filepath.Join(skillDir, "SKILL.md")

	skill, err := loadSkill(skillDir, skillPath)
	if err != nil {
		t.Fatalf("loadSkill: %v", err)
	}
	if skill.Name != "test-skill" {
		t.Fatalf("expected name 'test-skill', got %q", skill.Name)
	}
	if skill.Description != "A test skill" {
		t.Fatalf("expected description 'A test skill', got %q", skill.Description)
	}
	if skill.Path != skillPath {
		t.Fatalf("expected path %q, got %q", skillPath, skill.Path)
	}
	if !strings.Contains(skill.Content, "# Test") {
		t.Fatal("expected content to include body")
	}
	if skill.Frontmatter["key"] != "value" {
		t.Fatalf("expected frontmatter key 'value', got %v", skill.Frontmatter["key"])
	}
}

func TestLoadSkillMissingDir(t *testing.T) {
	_, err := loadSkill("/nonexistent/skill", "/nonexistent/skill/SKILL.md")
	if err == nil {
		t.Fatal("expected error for nonexistent skill")
	}
}

func TestLoadSkillDescriptionFallback(t *testing.T) {
	root, cleanup := newSkillTestDirs(t)
	defer cleanup()

	writeSkill(t, root, "fallback-skill", "", "# No frontmatter")

	skillDir := filepath.Join(root, "fallback-skill")
	skillPath := filepath.Join(skillDir, "SKILL.md")

	skill, err := loadSkill(skillDir, skillPath)
	if err != nil {
		t.Fatalf("loadSkill: %v", err)
	}
	if skill.Description != "fallback-skill" {
		t.Fatalf("expected description to fall back to name 'fallback-skill', got %q", skill.Description)
	}
}

// ---------------------------------------------------------------------------
// DiscoverSkills tests
// ---------------------------------------------------------------------------

func TestDiscoverSkills(t *testing.T) {
	// Override searchPaths by manipulating HOME temporarily.
	root, cleanup := newSkillTestDirs(t)
	defer cleanup()

	// Create a .agents/skills structure under root.
	agentsSkills := filepath.Join(root, ".agents", "skills")
	os.MkdirAll(agentsSkills, 0o755)

	writeSkill(t, agentsSkills, "skill-one", "description: First skill", "# Skill One")
	writeSkill(t, agentsSkills, "skill-two", "description: Second skill", "# Skill Two")
	writeSkill(t, agentsSkills, "skill-three", "description: Third skill", "# Skill Three")

	// Save and patch searchPaths via home detection.
	origHome := os.Getenv("HOME")
	os.Setenv("HOME", root)
	defer os.Setenv("HOME", origHome)

	// Create a subdirectory without SKILL.md (should be skipped).
	os.MkdirAll(filepath.Join(agentsSkills, "empty-dir"), 0o755)

	loader := NewSkillLoader()
	skills, err := loader.DiscoverSkills()
	if err != nil {
		t.Fatalf("DiscoverSkills: %v", err)
	}
	if len(skills) != 3 {
		t.Fatalf("expected 3 skills, got %d", len(skills))
	}

	// Verify names.
	names := make(map[string]bool)
	for _, s := range skills {
		names[s.Name] = true
	}
	for _, n := range []string{"skill-one", "skill-two", "skill-three"} {
		if !names[n] {
			t.Fatalf("expected skill %q to be discovered", n)
		}
	}
}

func TestDiscoverSkillsPriority(t *testing.T) {
	root, cleanup := newSkillTestDirs(t)
	defer cleanup()

	// Create two skill directories with the same skill name.
	agentsSkills := filepath.Join(root, ".agents", "skills")
	xorSkills := filepath.Join(root, ".xor", "skills")
	os.MkdirAll(agentsSkills, 0o755)
	os.MkdirAll(xorSkills, 0o755)

	writeSkill(t, agentsSkills, "same-name", "description: From agents", "# Agents version")
	writeSkill(t, xorSkills, "same-name", "description: From xor", "# Xor version")

	origHome := os.Getenv("HOME")
	os.Setenv("HOME", root)
	defer os.Setenv("HOME", origHome)

	loader := NewSkillLoader()
	skills, err := loader.DiscoverSkills()
	if err != nil {
		t.Fatalf("DiscoverSkills: %v", err)
	}

	// Should only have one "same-name" — the one from .agents (higher priority).
	found := false
	for _, s := range skills {
		if s.Name == "same-name" {
			found = true
			if !strings.Contains(s.Content, "Agents") {
				t.Fatalf("expected Agents version to win (higher priority), got: %s", s.Content)
			}
		}
	}
	if !found {
		t.Fatal("expected 'same-name' skill to be discovered")
	}
	if len(skills) != 1 {
		t.Fatalf("expected only 1 skill (deduped), got %d", len(skills))
	}
}

func TestDiscoverSkillsCache(t *testing.T) {
	root, cleanup := newSkillTestDirs(t)
	defer cleanup()

	agentsSkills := filepath.Join(root, ".agents", "skills")
	os.MkdirAll(agentsSkills, 0o755)

	origHome := os.Getenv("HOME")
	os.Setenv("HOME", root)
	defer os.Setenv("HOME", origHome)

	loader := NewSkillLoader()

	// First call: empty.
	skills, err := loader.DiscoverSkills()
	if err != nil {
		t.Fatalf("DiscoverSkills: %v", err)
	}
	if len(skills) != 0 {
		t.Fatalf("expected 0 skills initially, got %d", len(skills))
	}

	// Add a skill.
	writeSkill(t, agentsSkills, "new-skill", "description: New", "# New")

	// Second call without ForceDiscovery: should still be cached.
	skills, err = loader.DiscoverSkills()
	if err != nil {
		t.Fatalf("DiscoverSkills: %v", err)
	}
	if len(skills) != 0 {
		t.Fatalf("expected 0 skills (cached), got %d", len(skills))
	}

	// Force and re-discover.
	loader.ForceDiscovery()
	skills, err = loader.DiscoverSkills()
	if err != nil {
		t.Fatalf("DiscoverSkills: %v", err)
	}
	if len(skills) != 1 {
		t.Fatalf("expected 1 skill after force, got %d", len(skills))
	}
}

// ---------------------------------------------------------------------------
// Get tests
// ---------------------------------------------------------------------------

func TestGet(t *testing.T) {
	root, cleanup := newSkillTestDirs(t)
	defer cleanup()

	agentsSkills := filepath.Join(root, ".agents", "skills")
	os.MkdirAll(agentsSkills, 0o755)

	origHome := os.Getenv("HOME")
	os.Setenv("HOME", root)
	defer os.Setenv("HOME", origHome)

	writeSkill(t, agentsSkills, "my-skill", "description: My skill", "# Body")

	loader := NewSkillLoader()
	loader.DiscoverSkills()

	skill := loader.Get("my-skill")
	if skill == nil {
		t.Fatal("expected non-nil skill")
	}
	if skill.Name != "my-skill" {
		t.Fatalf("expected name 'my-skill', got %q", skill.Name)
	}

	skill = loader.Get("nonexistent")
	if skill != nil {
		t.Fatal("expected nil for nonexistent skill")
	}
}

// ---------------------------------------------------------------------------
// FullContent tests
// ---------------------------------------------------------------------------

func TestFullContent(t *testing.T) {
	root, cleanup := newSkillTestDirs(t)
	defer cleanup()

	agentsSkills := filepath.Join(root, ".agents", "skills")
	os.MkdirAll(agentsSkills, 0o755)
	writeSkill(t, agentsSkills, "content-skill", "description: Content", "# Full body\n\nMore content.")

	origHome := os.Getenv("HOME")
	os.Setenv("HOME", root)
	defer os.Setenv("HOME", origHome)

	loader := NewSkillLoader()
	loader.DiscoverSkills()

	skill := loader.Get("content-skill")
	if skill == nil {
		t.Fatal("expected non-nil skill")
	}

	// FullContent should load the content.
	content, err := loader.FullContent(*skill)
	if err != nil {
		t.Fatalf("FullContent: %v", err)
	}
	if !strings.Contains(content, "# Full body") {
		t.Fatal("expected content to include body")
	}
	if !strings.Contains(content, "More content.") {
		t.Fatal("expected content to include more text")
	}

	// Second call should use cached content on the skill struct.
	// The full Content field is populated after the first load.
	content2, err := loader.FullContent(*skill)
	if err != nil {
		t.Fatalf("FullContent (cached): %v", err)
	}
	if content != content2 {
		t.Fatal("expected cached content to match")
	}
}

// ---------------------------------------------------------------------------
// InjectDescriptions tests
// ---------------------------------------------------------------------------

func TestInjectDescriptions(t *testing.T) {
	root, cleanup := newSkillTestDirs(t)
	defer cleanup()

	agentsSkills := filepath.Join(root, ".agents", "skills")
	os.MkdirAll(agentsSkills, 0o755)
	writeSkill(t, agentsSkills, "code-review", "description: Review code changes", "# Code review skill")
	writeSkill(t, agentsSkills, "testing", "description: Run and fix tests", "# Testing skill")

	origHome := os.Getenv("HOME")
	os.Setenv("HOME", root)
	defer os.Setenv("HOME", origHome)

	loader := NewSkillLoader()
	skills, err := loader.DiscoverSkills()
	if err != nil {
		t.Fatalf("DiscoverSkills: %v", err)
	}

	prompt := "You are a helpful coding assistant."
	enhanced := loader.InjectDescriptions(skills, prompt)

	if !strings.HasPrefix(enhanced, prompt) {
		t.Fatal("injected prompt should preserve original system prompt")
	}
	if !strings.Contains(enhanced, "Available skills:") {
		t.Fatal("expected 'Available skills:' header")
	}
	if !strings.Contains(enhanced, "code-review: Review code changes") {
		t.Fatal("expected code-review skill description")
	}
	if !strings.Contains(enhanced, "testing: Run and fix tests") {
		t.Fatal("expected testing skill description")
	}
}

func TestInjectDescriptionsEmpty(t *testing.T) {
	loader := NewSkillLoader()
	prompt := "You are a helpful assistant."
	result := loader.InjectDescriptions(nil, prompt)
	if result != prompt {
		t.Fatal("should return original prompt unchanged for nil skills")
	}

	result = loader.InjectDescriptions([]Skill{}, prompt)
	if result != prompt {
		t.Fatal("should return original prompt unchanged for empty skills")
	}
}

// ---------------------------------------------------------------------------
// ForceDiscovery tests
// ---------------------------------------------------------------------------

func TestForceDiscoveryClearsCache(t *testing.T) {
	root, cleanup := newSkillTestDirs(t)
	defer cleanup()

	agentsSkills := filepath.Join(root, ".agents", "skills")
	os.MkdirAll(agentsSkills, 0o755)
	writeSkill(t, agentsSkills, "cached-skill", "description: Cached", "# Cached")

	origHome := os.Getenv("HOME")
	os.Setenv("HOME", root)
	defer os.Setenv("HOME", origHome)

	loader := NewSkillLoader()
	loader.DiscoverSkills()

	// Confirm it's cached.
	if loader.skills == nil || len(loader.skills) != 1 {
		t.Fatalf("expected 1 cached skill, got %d", len(loader.skills))
	}

	loader.ForceDiscovery()
	if loader.skills != nil {
		t.Fatal("expected nil skills after ForceDiscovery")
	}
	if len(loader.names) != 0 {
		t.Fatal("expected empty names after ForceDiscovery")
	}
}
