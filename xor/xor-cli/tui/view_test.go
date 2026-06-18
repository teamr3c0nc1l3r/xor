package tui

import (
	"strings"
	"testing"

	agentcontext "github.com/earendil-works/xor/xor-agent/context"
	"github.com/earendil-works/xor/xor-agent/prompts"
	"github.com/earendil-works/xor/xor-agent/skills"
	xorllm "github.com/earendil-works/xor/xor-llm"
)

// TestRenderLoadedResources_Empty asserts that an empty Model
// produces an empty resources panel (no headings).
func TestRenderLoadedResources_Empty(t *testing.T) {
	m := NewModel(nil, "test-model", "/tmp", nil, xorllm.ThinkingNone, nil, nil, nil)
	got := m.renderLoadedResources()
	if got != "" {
		t.Errorf("renderLoadedResources() with empty lists = %q, want empty", got)
	}
}

// TestRenderLoadedResources_OneSkill asserts a single skill shows
// under the [Skills] heading with its name.
func TestRenderLoadedResources_OneSkill(t *testing.T) {
	loaded := []skills.Skill{{Name: "foo"}}
	m := NewModel(nil, "test-model", "/tmp", nil, xorllm.ThinkingNone, loaded, nil, nil)
	got := m.renderLoadedResources()
	if !strings.Contains(got, "[Skills]") {
		t.Errorf("output missing [Skills] heading: %q", got)
	}
	if !strings.Contains(got, "foo") {
		t.Errorf("output missing skill name 'foo': %q", got)
	}
}

// TestRenderLoadedResources_Truncation asserts a list of 10 skills
// shows only the first 6 names and a trailing "(10)" count.
func TestRenderLoadedResources_Truncation(t *testing.T) {
	loaded := make([]skills.Skill, 10)
	for i := range loaded {
		loaded[i] = skills.Skill{Name: strings.Repeat("s", i+1)}
	}
	m := NewModel(nil, "test-model", "/tmp", nil, xorllm.ThinkingNone, loaded, nil, nil)
	got := m.renderLoadedResources()
	// First 6 names: "s", "ss", "sss", "ssss", "sssss", "ssssss" -> join
	first6 := strings.Join([]string{"s", "ss", "sss", "ssss", "sssss", "ssssss"}, ", ")
	if !strings.Contains(got, first6) {
		t.Errorf("output missing first 6 names %q in: %q", first6, got)
	}
	if !strings.Contains(got, "… (10)") {
		t.Errorf("output missing truncation marker '… (10)': %q", got)
	}
	// Name index 6 is "sssssss" (7 chars) — it should NOT appear in
	// the rendered output.
	if strings.Contains(got, "sssssss") {
		t.Errorf("output unexpectedly contains 7th skill name (truncation broken): %q", got)
	}
}

// TestRenderLoadedResources_AllCategories asserts context, skills, and
// prompt templates each render their own heading.
func TestRenderLoadedResources_AllCategories(t *testing.T) {
	loadedSkills := []skills.Skill{{Name: "a-skill"}}
	loadedCtx := []agentcontext.ContextFile{{Path: "/some/dir/AGENTS.md"}}
	loadedPrompts := []prompts.PromptTemplate{{Name: "review"}}

	m := NewModel(nil, "test-model", "/tmp", nil, xorllm.ThinkingNone, loadedSkills, loadedCtx, loadedPrompts)
	got := m.renderLoadedResources()
	for _, want := range []string{"[Context]", "AGENTS.md", "[Skills]", "a-skill", "[Prompts]", "review"} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q in: %q", want, got)
		}
	}
}

// TestRenderWelcome_IncludesResources asserts that the welcome screen
// contains the resource panel when a skill is loaded. The model needs
// a non-zero viewport so renderWelcome doesn't return early.
func TestRenderWelcome_IncludesResources(t *testing.T) {
	loaded := []skills.Skill{{Name: "my-skill"}}
	m := NewModel(nil, "test-model", "/tmp", nil, xorllm.ThinkingNone, loaded, nil, nil)
	m.width = 80
	m.height = 24
	m.viewport.Width = 78
	m.viewport.Height = 20
	got := m.renderWelcome()
	if !strings.Contains(got, "[Skills]") {
		t.Errorf("welcome screen missing [Skills] heading: %q", got)
	}
	if !strings.Contains(got, "my-skill") {
		t.Errorf("welcome screen missing skill name: %q", got)
	}
}
