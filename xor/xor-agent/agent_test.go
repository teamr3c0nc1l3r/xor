package xoragent

import (
	"context"
	"sync"
	"testing"

	xorllm "github.com/earendil-works/xor/xor-llm"
	"github.com/earendil-works/xor/xor-llm/mock"
)

// recordingProvider wraps the mock provider and exposes the last
// request seen so tests can assert on it.
type recordingProvider struct {
	*mock.Provider
	mu      sync.Mutex
	lastReq *xorllm.Request
}

func newRecordingProvider() *recordingProvider {
	rp := &recordingProvider{Provider: mock.New("test")}
	// Replace the default Complete behavior with one that records the
	// last request before returning the default response. The mock's
	// default CompleteStream also logs the call (via logCall), so we
	// only need to also wire WithStream to record the stream request.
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

// ---------------------------------------------------------------------------
// thinkingConfig helper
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

// ---------------------------------------------------------------------------
// Prompt integration: thinking is plumbed into req.Thinking
// ---------------------------------------------------------------------------

func TestAgentConfig_ThinkingPlumbedToRequest(t *testing.T) {
	rp := newRecordingProvider()

	a := NewAgent(AgentConfig{
		Provider: rp.Provider,
		Model:    "test-model",
		Thinking: xorllm.ThinkingMedium,
	})

	if _, err := a.Prompt(context.Background(), "hello"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	if req := rp.LastRequest(); req == nil {
		t.Fatal("recordingProvider did not record any request")
	} else if req.Thinking == nil {
		t.Fatal("req.Thinking = nil, want *medium")
	} else if req.Thinking.Level != xorllm.ThinkingMedium {
		t.Fatalf("req.Thinking.Level = %q, want %q", req.Thinking.Level, xorllm.ThinkingMedium)
	}
}

func TestAgentConfig_ThinkingNoneOmittedFromRequest(t *testing.T) {
	rp := newRecordingProvider()

	a := NewAgent(AgentConfig{
		Provider: rp.Provider,
		Model:    "test-model",
		Thinking: xorllm.ThinkingNone,
	})

	if _, err := a.Prompt(context.Background(), "hello"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	if req := rp.LastRequest(); req == nil {
		t.Fatal("recordingProvider did not record any request")
	} else if req.Thinking != nil {
		t.Fatalf("req.Thinking = %+v, want nil for ThinkingNone", req.Thinking)
	}
}

func TestAgentConfig_ThinkingEmptyOmittedFromRequest(t *testing.T) {
	rp := newRecordingProvider()

	a := NewAgent(AgentConfig{
		Provider: rp.Provider,
		Model:    "test-model",
		// Thinking omitted (zero value)
	})

	if _, err := a.Prompt(context.Background(), "hello"); err != nil {
		t.Fatalf("Prompt: %v", err)
	}

	if req := rp.LastRequest(); req == nil {
		t.Fatal("recordingProvider did not record any request")
	} else if req.Thinking != nil {
		t.Fatalf("req.Thinking = %+v, want nil for empty Thinking", req.Thinking)
	}
}

func TestAgentConfig_ThinkingPlumbedToStreamingRequest(t *testing.T) {
	rp := newRecordingProvider()

	a := NewAgent(AgentConfig{
		Provider: rp.Provider,
		Model:    "test-model",
		Thinking: xorllm.ThinkingHigh,
	})

	ch, err := a.PromptStream(context.Background(), "hello")
	if err != nil {
		t.Fatalf("PromptStream: %v", err)
	}
	// Drain the channel so the call completes.
	for range ch {
	}

	req := rp.LastRequest()
	if req == nil {
		t.Fatal("recordingProvider did not record any request")
	}
	if req.Thinking == nil {
		t.Fatal("req.Thinking = nil, want *high")
	}
	if req.Thinking.Level != xorllm.ThinkingHigh {
		t.Fatalf("req.Thinking.Level = %q, want %q", req.Thinking.Level, xorllm.ThinkingHigh)
	}
	if !req.Stream {
		t.Fatal("req.Stream = false, want true for PromptStream")
	}
}
