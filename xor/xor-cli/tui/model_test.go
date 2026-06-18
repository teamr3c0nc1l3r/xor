package tui

import (
	"context"
	"testing"

	xorllm "github.com/earendil-works/xor/xor-llm"
	"github.com/earendil-works/xor/xor-llm/mock"
	agentcontext "github.com/earendil-works/xor/xor-agent/context"
	"github.com/earendil-works/xor/xor-agent/prompts"
	"github.com/earendil-works/xor/xor-agent/skills"
	xoragent "github.com/earendil-works/xor/xor-agent"
)

// ---------------------------------------------------------------------------
// cycleThinking tests
// ---------------------------------------------------------------------------

func TestCycleThinking_AdvancesLevel(t *testing.T) {
	provider := mock.New("mock")
	agent := xoragent.NewAgent(xoragent.AgentConfig{
		Provider: provider,
		Model:    "test-model",
	})

	m := NewModel(agent, "test-model", "/tmp", nil, xorllm.ThinkingNone, nil, nil, nil)
	if m.thinking != xorllm.ThinkingNone {
		t.Fatalf("m.thinking = %q, want %q", m.thinking, xorllm.ThinkingNone)
	}

	m.cycleThinking()
	if m.thinking != xorllm.ThinkingLow {
		t.Errorf("after cycleThinking() from none: m.thinking = %q, want %q",
			m.thinking, xorllm.ThinkingLow)
	}
}

func TestCycleThinking_WrapsAround(t *testing.T) {
	provider := mock.New("mock")
	agent := xoragent.NewAgent(xoragent.AgentConfig{
		Provider: provider,
		Model:    "test-model",
	})

	m := NewModel(agent, "test-model", "/tmp", nil, xorllm.ThinkingHigh, nil, nil, nil)
	m.cycleThinking()

	if m.thinking != xorllm.ThinkingNone {
		t.Errorf("after cycleThinking() from high: m.thinking = %q, want %q",
			m.thinking, xorllm.ThinkingNone)
	}
}

func TestCycleThinking_PushesToAgent(t *testing.T) {
	reqCh := make(chan *xorllm.Request, 1)

	provider := mock.New("mock", mock.WithResponse(
		func(ctx context.Context, req *xorllm.Request) (*xorllm.Response, error) {
			select {
			case reqCh <- req:
			default:
			}
			return &xorllm.Response{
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

	agent := xoragent.NewAgent(xoragent.AgentConfig{
		Provider: provider,
		Model:    "test-model",
	})

	m := NewModel(agent, "test-model", "/tmp", nil, xorllm.ThinkingNone, nil, nil, nil)
	m.cycleThinking() // none → low. cycleThinking calls agent.SetThinking,
	// which sets cfg.Thinking on the agent.

	_, err := agent.Prompt(context.Background(), "hi")
	if err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	req := <-reqCh
	if req.Thinking == nil {
		t.Fatal("req.Thinking = nil after cycleThinking to low, want *ThinkingConfig")
	}
	if req.Thinking.Level != xorllm.ThinkingLow {
		t.Errorf("Level = %q, want %q", req.Thinking.Level, xorllm.ThinkingLow)
	}
}

// silence unused-import warnings for types referenced only via the
// NewModel signature
var (
	_ = skills.Skill{}
	_ = agentcontext.ContextFile{}
	_ = prompts.PromptTemplate{}
)
