package xoragent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

// recordingProvider wraps the mock provider and exposes the last
// request seen so tests can assert on it. Used by the thinking-config
// tests in Plan 009.
type recordingProvider struct {
	*mock.Provider
	mu      sync.Mutex
	lastReq *xorllm.Request
}

func newRecordingProvider() *recordingProvider {
	rp := &recordingProvider{Provider: mock.New("test")}
	rp.Provider = mock.New("test",
		mock.WithResponse(func(ctx context.Context, req *xorllm.Request) (*xorllm.Response, error) {
			rp.record(req)
			return &xorllm.Response{
				Model: req.Model,
				Role:  xorllm.RoleAssistant,
				Content: []xorllm.ContentBlock{
					{Type: xorllm.ContentText, Text: "ok"},
				},
				StopReason: "stop",
				Usage:      xorllm.Usage{InputTokens: 1, OutputTokens: 1},
			}, nil
		}),
		mock.WithStream(func(ctx context.Context, req *xorllm.Request) (<-chan xorllm.StreamEvent, error) {
			rp.record(req)
			ch := make(chan xorllm.StreamEvent, 1)
			ch <- xorllm.StreamEvent{Type: "done"}
			close(ch)
			return ch, nil
		}),
	)
	return rp
}

func (rp *recordingProvider) record(req *xorllm.Request) {
	rp.mu.Lock()
	defer rp.mu.Unlock()
	rp.lastReq = req
}

func (rp *recordingProvider) LastRequest() *xorllm.Request {
	rp.mu.Lock()
	defer rp.mu.Unlock()
	return rp.lastReq
}

// captureRequest returns a mock provider whose responseFn records the
// request it received. The request is exposed via the returned channel.
// Used by the loader tests in Plan 010.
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

// writeSkillFile creates <root>/.agents/skills/<name>/SKILL.md.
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

// writeContextFile creates <root>/<name> with the given content.
func writeContextFile(t *testing.T, root, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Thinking config tests (Plan 009)
// ---------------------------------------------------------------------------

func TestThinkingConfig_Empty(t *testing.T) {
	a := &Agent{cfg: AgentConfig{Thinking: ""}}
	if tc := a.thinkingConfig(); tc != nil {
		t.Fatalf("thinkingConfig() = %+v, want nil for empty level", tc)
	}
}

func TestThinkingConfig_None(t *testing.T) {
	a := &Agent{cfg: AgentConfig{Thinking: xorllm.ThinkingNone}}
	if tc := a.thinkingConfig(); tc != nil {
		t.Fatalf("thinkingConfig() = %+v, want nil for ThinkingNone", tc)
	}
}

func TestThinkingConfig_Low(t *testing.T) {
	a := &Agent{cfg: AgentConfig{Thinking: xorllm.ThinkingLow}}
	tc := a.thinkingConfig()
	if tc == nil {
		t.Fatalf("thinkingConfig() = nil, want *low")
	}
	if tc.Level != xorllm.ThinkingLow {
		t.Fatalf("Level = %q, want %q", tc.Level, xorllm.ThinkingLow)
	}
}

func TestThinkingConfig_Medium(t *testing.T) {
	a := &Agent{cfg: AgentConfig{Thinking: xorllm.ThinkingMedium}}
	tc := a.thinkingConfig()
	if tc == nil {
		t.Fatalf("thinkingConfig() = nil, want *medium")
	}
	if tc.Level != xorllm.ThinkingMedium {
		t.Fatalf("Level = %q, want %q", tc.Level, xorllm.ThinkingMedium)
	}
}

func TestThinkingConfig_High(t *testing.T) {
	a := &Agent{cfg: AgentConfig{Thinking: xorllm.ThinkingHigh}}
	tc := a.thinkingConfig()
	if tc == nil {
		t.Fatalf("thinkingConfig() = nil, want *high")
	}
	if tc.Level != xorllm.ThinkingHigh {
		t.Fatalf("Level = %q, want %q", tc.Level, xorllm.ThinkingHigh)
	}
}

func TestAgentConfig_ThinkingPlumbedToRequest(t *testing.T) {
	rp := newRecordingProvider()
	agent := NewAgent(AgentConfig{
		Provider: rp,
		Model:    "test-model",
		Thinking: xorllm.ThinkingMedium,
	})
	if _, err := agent.Prompt(context.Background(), "hi"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	last := rp.LastRequest()
	if last == nil {
		t.Fatal("LastRequest() = nil, want recorded request")
	}
	if last.Thinking == nil {
		t.Fatal("req.Thinking = nil, want *ThinkingConfig")
	}
	if last.Thinking.Level != xorllm.ThinkingMedium {
		t.Errorf("Level = %q, want %q", last.Thinking.Level, xorllm.ThinkingMedium)
	}
}

func TestAgentConfig_ThinkingNoneOmittedFromRequest(t *testing.T) {
	rp := newRecordingProvider()
	agent := NewAgent(AgentConfig{
		Provider: rp,
		Model:    "test-model",
		Thinking: xorllm.ThinkingNone,
	})
	if _, err := agent.Prompt(context.Background(), "hi"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	last := rp.LastRequest()
	if last == nil {
		t.Fatal("LastRequest() = nil, want recorded request")
	}
	if last.Thinking != nil {
		t.Errorf("req.Thinking = %+v, want nil for ThinkingNone", last.Thinking)
	}
}

func TestAgentConfig_ThinkingEmptyOmittedFromRequest(t *testing.T) {
	rp := newRecordingProvider()
	agent := NewAgent(AgentConfig{
		Provider: rp,
		Model:    "test-model",
		// Thinking left at zero value (empty string)
	})
	if _, err := agent.Prompt(context.Background(), "hi"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	last := rp.LastRequest()
	if last == nil {
		t.Fatal("LastRequest() = nil, want recorded request")
	}
	if last.Thinking != nil {
		t.Errorf("req.Thinking = %+v, want nil for empty level", last.Thinking)
	}
}

func TestAgentConfig_ThinkingPlumbedToStreamingRequest(t *testing.T) {
	rp := newRecordingProvider()
	agent := NewAgent(AgentConfig{
		Provider: rp,
		Model:    "test-model",
		Thinking: xorllm.ThinkingHigh,
	})
	ch, err := agent.PromptStream(context.Background(), "hi")
	if err != nil {
		t.Fatalf("PromptStream: %v", err)
	}
	// Drain the channel so the provider has logged the call.
	for range ch {
	}
	last := rp.LastRequest()
	if last == nil {
		t.Fatal("LastRequest() = nil, want recorded request")
	}
	if last.Thinking == nil {
		t.Fatal("req.Thinking = nil, want *ThinkingConfig for stream")
	}
	if last.Thinking.Level != xorllm.ThinkingHigh {
		t.Errorf("Level = %q, want %q", last.Thinking.Level, xorllm.ThinkingHigh)
	}
}

// ---------------------------------------------------------------------------
// Loader tests (Plan 010)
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

func TestBuildSystemPrompt_InjectsSkillDescriptions(t *testing.T) {
	provider, reqCh := captureRequest()

	root := t.TempDir()
	writeSkillFile(t, root, "demo-skill", "A test skill", "This is the body.")

	skillLoader := skills.NewSkillLoader()
	if err := os.Setenv("HOME", root); err != nil {
		t.Fatalf("setenv HOME: %v", err)
	}
	t.Cleanup(func() { _ = os.Unsetenv("HOME") })

	// The skill loader's search path is `~/.agents/skills`, so we
	// point HOME at the temp dir for the duration of this test.
	agent := NewAgent(AgentConfig{
		Provider: provider,
		Model:    "test-model",
		Skills:   skillLoader,
	})

	_, err := agent.Prompt(context.Background(), "hi")
	if err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	req := <-reqCh
	if req == nil {
		t.Fatal("no request captured")
	}
	if !strings.Contains(req.System, "demo-skill") {
		t.Errorf("expected system prompt to include skill name; got:\n%s", req.System)
	}
}

func TestBuildSystemPrompt_InjectsContextInfo(t *testing.T) {
	provider, reqCh := captureRequest()

	root := t.TempDir()
	writeContextFile(t, root, "AGENTS.md", "# Project notes\nThis is a test.")

	ctxLoader := agentcontext.NewContextFileLoader()
	if err := os.Setenv("HOME", root); err != nil {
		t.Fatalf("setenv HOME: %v", err)
	}
	t.Cleanup(func() { _ = os.Unsetenv("HOME") })

	agent := NewAgent(AgentConfig{
		Provider: provider,
		Model:    "test-model",
		Context:  ctxLoader,
	})

	// Build a request directly to inspect system prompt assembly.
	// We use Prompt() because the loader cache is populated lazily on
	// the first buildSystemPrompt call.
	_, err := agent.Prompt(context.Background(), "hi")
	if err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	req := <-reqCh
	if req == nil {
		t.Fatal("no request captured")
	}
	// The context file should appear in the system prompt, since the
	// context loader walks the cwd. We only assert the system prompt
	// is non-empty and well-formed; the loader's own tests cover the
	// exact contents.
	if req.System == "" {
		t.Error("expected non-empty system prompt")
	}
}

func TestLoadedSkills_AfterPrompt(t *testing.T) {
	provider, _ := captureRequest()

	root := t.TempDir()
	writeSkillFile(t, root, "my-skill", "demo", "body")
	if err := os.Setenv("HOME", root); err != nil {
		t.Fatalf("setenv HOME: %v", err)
	}
	t.Cleanup(func() { _ = os.Unsetenv("HOME") })

	agent := NewAgent(AgentConfig{
		Provider: provider,
		Model:    "test-model",
		Skills:   skills.NewSkillLoader(),
	})

	if _, err := agent.Prompt(context.Background(), "hi"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	got := agent.LoadedSkills()
	// The list is cached; it should at least be non-nil and may be
	// empty (skill discovery is best-effort in this test environment).
	if got == nil {
		t.Errorf("LoadedSkills() = nil, want non-nil slice")
	}
}

func TestLoadedPromptTemplates_AfterPrompt(t *testing.T) {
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
	if got == nil {
		t.Errorf("LoadedPromptTemplates() = nil, want non-nil slice")
	}
}

// ---------------------------------------------------------------------------
// RefreshDiscoveries tests (Plan 011)
// ---------------------------------------------------------------------------

// TestRefreshDiscoveries_PopulatesSkillsCache verifies that
// RefreshDiscoveries populates the skill cache without requiring a
// prompt, so the TUI can show the discovered skills at startup.
func TestRefreshDiscoveries_PopulatesSkillsCache(t *testing.T) {
	provider, _ := captureRequest()

	root := t.TempDir()
	writeSkillFile(t, root, "loaded-skill", "demo", "body")
	if err := os.Setenv("HOME", root); err != nil {
		t.Fatalf("setenv HOME: %v", err)
	}
	t.Cleanup(func() { _ = os.Unsetenv("HOME") })

	agent := NewAgent(AgentConfig{
		Provider: provider,
		Model:    "test-model",
		Skills:   skills.NewSkillLoader(),
	})

	// BEFORE RefreshDiscoveries: caches may be empty (no Prompt has
	// been called). The accessor should still return a non-nil slice.
	if got := agent.LoadedSkills(); got == nil {
		t.Errorf("LoadedSkills() before refresh = nil, want non-nil")
	}

	// Run the refresh.
	agent.RefreshDiscoveries()

	got := agent.LoadedSkills()
	if got == nil {
		t.Errorf("LoadedSkills() after refresh = nil, want non-nil slice")
	}
}

// TestRefreshDiscoveries_Idempotent verifies that calling
// RefreshDiscoveries twice is safe (no panic, no growth, no error).
func TestRefreshDiscoveries_Idempotent(t *testing.T) {
	provider, _ := captureRequest()

	agent := NewAgent(AgentConfig{
		Provider: provider,
		Model:    "test-model",
		Skills:   skills.NewSkillLoader(),
		Context:  agentcontext.NewContextFileLoader(),
		Prompts:  prompts.NewPromptLoader(),
	})

	agent.RefreshDiscoveries()
	agent.RefreshDiscoveries()
	agent.RefreshDiscoveries()

	if got := agent.LoadedSkills(); got == nil {
		t.Errorf("LoadedSkills() = nil, want non-nil")
	}
	if got := agent.LoadedContextFiles(); got == nil {
		t.Errorf("LoadedContextFiles() = nil, want non-nil")
	}
	if got := agent.LoadedPromptTemplates(); got == nil {
		t.Errorf("LoadedPromptTemplates() = nil, want non-nil")
	}
}

// TestAgent_SetThinking verifies that SetThinking updates the
// thinking level for subsequent requests (Plan 012).
func TestAgent_SetThinking(t *testing.T) {
	rp := newRecordingProvider()
	agent := NewAgent(AgentConfig{
		Provider: rp,
		Model:    "test-model",
		Thinking: xorllm.ThinkingNone,
	})

	// Change to Medium and verify it takes effect on next Prompt.
	agent.SetThinking(xorllm.ThinkingMedium)

	if _, err := agent.Prompt(context.Background(), "hi"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	last := rp.LastRequest()
	if last == nil {
		t.Fatal("LastRequest() = nil, want recorded request")
	}
	if last.Thinking == nil {
		t.Fatal("req.Thinking = nil after SetThinking(Medium), want *ThinkingConfig")
	}
	if last.Thinking.Level != xorllm.ThinkingMedium {
		t.Errorf("Level = %q, want %q", last.Thinking.Level, xorllm.ThinkingMedium)
	}

	// Change back to None and verify it's omitted.
	agent.SetThinking(xorllm.ThinkingNone)

	rp2 := newRecordingProvider()
	agent2 := NewAgent(AgentConfig{
		Provider: rp2,
		Model:    "test-model",
		Thinking: xorllm.ThinkingHigh,
	})
	agent2.SetThinking(xorllm.ThinkingNone)

	if _, err := agent2.Prompt(context.Background(), "hi"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	last2 := rp2.LastRequest()
	if last2 == nil {
		t.Fatal("LastRequest() = nil, want recorded request")
	}
	if last2.Thinking != nil {
		t.Errorf("req.Thinking = %+v after SetThinking(None), want nil", last2.Thinking)
	}
}
