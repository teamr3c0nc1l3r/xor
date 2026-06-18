package xoragent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	xorllm "github.com/earendil-works/xor/xor-llm"
	"github.com/earendil-works/xor/xor-llm/mock"
	agentcontext "github.com/earendil-works/xor/xor-agent/context"
	"github.com/earendil-works/xor/xor-agent/prompts"
	"github.com/earendil-works/xor/xor-agent/skills"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// captureRequest returns a mock provider whose responseFn records the
// request it received. The request is exposed via the returned channel.
func captureRequest() (*mock.Provider, <-chan *xorllm.Request) {
	ch := make(chan *xorllm.Request, 1)
	provider := mock.New("mock", mock.WithResponse(
		func(ctx context.Context, req *xorllm.Request) (*xorllm.Response, error) {
			select {
			case ch <- req:
			default:
			}
			return &xorllm.Response{
				ID:    "mock-1",
				Model: req.Model,
				Role:  xorllm.RoleAssistant,
				Content: []xorllm.ContentBlock{
					{Type: xorllm.ContentText, Text: "ok"},
				},
				StopReason: "stop",
				Usage:      xorllm.Usage{InputTokens: 1, OutputTokens: 1},
			}, nil
		},
	))
	return provider, ch
}

// writeSkillFile creates ~/.agents/skills/<name>/SKILL.md inside root.
func writeSkillFile(t *testing.T, root, name, description, body string) {
	t.Helper()
	dir := filepath.Join(root, ".agents", "skills", name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	content := "---\ndescription: " + description + "\n---\n" + body
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

// writeContextFile creates <root>/<name> with the given content — used
// for AGENTS.md and friends (the context loader walks the cwd).
func writeContextFile(t *testing.T, root, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

// ---------------------------------------------------------------------------
// TestBuildSystemPrompt_NoLoaders
// ---------------------------------------------------------------------------

// Regression test for the default-cfg path: no loaders configured
// means buildSystemPrompt returns the default prompt + tool list,
// without panicking.
func TestBuildSystemPrompt_NoLoaders(t *testing.T) {
	provider, reqCh := captureRequest()

	agent := NewAgent(AgentConfig{
		Provider: provider,
		Model:    "test-model",
		// Skills, Context, Prompts are nil
	})

	_, err := agent.Prompt(context.Background(), "hi")
	if err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	req := <-reqCh
	if req == nil {
		t.Fatal("no request captured")
	}
	if !strings.Contains(req.System, "xor") {
		t.Errorf("expected default system prompt; got %q", req.System)
	}
}

// ---------------------------------------------------------------------------
// TestBuildSystemPrompt_InjectsSkillDescriptions
// ---------------------------------------------------------------------------

func TestBuildSystemPrompt_InjectsSkillDescriptions(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)

	writeSkillFile(t, root, "alpha-skill", "the alpha skill", "# alpha")
	writeSkillFile(t, root, "beta-skill", "the beta skill", "# beta")

	provider, reqCh := captureRequest()
	agent := NewAgent(AgentConfig{
		Provider: provider,
		Model:    "test-model",
		Skills:   skills.NewSkillLoader(),
	})

	_, err := agent.Prompt(context.Background(), "hi")
	if err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	req := <-reqCh
	if !strings.Contains(req.System, "alpha-skill") {
		t.Errorf("expected system prompt to contain 'alpha-skill'; got:\n%s", req.System)
	}
	if !strings.Contains(req.System, "beta-skill") {
		t.Errorf("expected system prompt to contain 'beta-skill'; got:\n%s", req.System)
	}
}

// ---------------------------------------------------------------------------
// TestBuildSystemPrompt_InjectsContextInfo
// ---------------------------------------------------------------------------

func TestBuildSystemPrompt_InjectsContextInfo(t *testing.T) {
	root := t.TempDir()
	// Chdir so the context loader walks from the project root.
	origDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatalf("Chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(origDir) })

	writeContextFile(t, root, "AGENTS.md", "This is the agents context file.\nMore content here.")

	provider, reqCh := captureRequest()
	agent := NewAgent(AgentConfig{
		Provider: provider,
		Model:    "test-model",
		Context:  agentcontext.NewContextFileLoader(),
	})

	_, err = agent.Prompt(context.Background(), "hi")
	if err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	req := <-reqCh
	if !strings.Contains(req.System, "agents context file") {
		t.Errorf("expected system prompt to contain AGENTS.md content; got:\n%s", req.System)
	}
}

// ---------------------------------------------------------------------------
// TestLoadedSkills_AfterPrompt
// ---------------------------------------------------------------------------

func TestLoadedSkills_AfterPrompt(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)

	writeSkillFile(t, root, "loaded-skill", "loaded", "# body")

	provider, _ := captureRequest()
	agent := NewAgent(AgentConfig{
		Provider: provider,
		Model:    "test-model",
		Skills:   skills.NewSkillLoader(),
	})

	// Before any prompt: empty (lazy).
	if got := agent.LoadedSkills(); len(got) != 0 {
		t.Errorf("expected LoadedSkills to be empty before Prompt, got %d", len(got))
	}

	if _, err := agent.Prompt(context.Background(), "hi"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	// After prompt: the discovered list is populated.
	got := agent.LoadedSkills()
	if len(got) != 1 {
		t.Fatalf("expected 1 loaded skill after Prompt, got %d", len(got))
	}
	if got[0].Name != "loaded-skill" {
		t.Errorf("expected skill name 'loaded-skill', got %q", got[0].Name)
	}
}

// ---------------------------------------------------------------------------
// TestLoadedPromptTemplates_AfterPrompt
// ---------------------------------------------------------------------------

// Companion test to confirm prompt-template discovery also populates.
func TestLoadedPromptTemplates_AfterPrompt(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)

	// Prompts live at ~/.xor/prompts/<name>.md per the loader.
	promptsDir := filepath.Join(root, ".xor", "prompts")
	if err := os.MkdirAll(promptsDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(promptsDir, "review.md"),
		[]byte("---\ndescription: code review\n---\nReview the code."), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	provider, _ := captureRequest()
	agent := NewAgent(AgentConfig{
		Provider: provider,
		Model:    "test-model",
		Prompts:  prompts.NewPromptLoader(),
	})

	if _, err := agent.Prompt(context.Background(), "hi"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	got := agent.LoadedPromptTemplates()
	if len(got) != 1 {
		t.Fatalf("expected 1 loaded prompt template after Prompt, got %d", len(got))
	}
	if got[0].Name != "review" {
		t.Errorf("expected prompt name 'review', got %q", got[0].Name)
	}
}
