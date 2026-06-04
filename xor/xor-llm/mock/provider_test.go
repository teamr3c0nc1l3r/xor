package mock

import (
	"context"
	"testing"

	xorllm "github.com/earendil-works/xor/xor-llm"
)

func TestMockProviderName(t *testing.T) {
	p := New("test-mock")
	if p.Name() != "test-mock" {
		t.Errorf("expected name 'test-mock', got %q", p.Name())
	}
}

func TestMockProviderComplete(t *testing.T) {
	p := New("test")
	ctx := context.Background()
	req := &xorllm.Request{
		Messages: []xorllm.Message{
			{Role: xorllm.RoleUser, Content: []xorllm.ContentBlock{{Type: xorllm.ContentText, Text: "hello"}}},
		},
	}
	resp, err := p.Complete(ctx, req)
	if err != nil {
		t.Fatalf("Complete failed: %v", err)
	}
	if resp == nil {
		t.Fatal("expected non-nil response")
	}
	if len(resp.Content) == 0 {
		t.Fatal("expected at least one content block")
	}
	if resp.Usage.InputTokens <= 0 {
		t.Errorf("expected positive input tokens, got %d", resp.Usage.InputTokens)
	}
}

func TestMockProviderCompleteStream(t *testing.T) {
	p := New("test")
	ctx := context.Background()
	req := &xorllm.Request{
		Messages: []xorllm.Message{
			{Role: xorllm.RoleUser, Content: []xorllm.ContentBlock{{Type: xorllm.ContentText, Text: "hello"}}},
		},
	}
	ch, err := p.CompleteStream(ctx, req)
	if err != nil {
		t.Fatalf("CompleteStream failed: %v", err)
	}
	var events []string
	for event := range ch {
		if event.Delta != nil && event.Delta.Text != "" {
			events = append(events, event.Delta.Text)
		}
		if event.Type == "done" {
			break
		}
	}
	if len(events) == 0 {
		t.Error("expected at least one stream event with text")
	}
}

func TestMockProviderModels(t *testing.T) {
	p := New("test",
		WithModels([]xorllm.Model{
			{ID: "mock-model", MaxTokens: 100000},
		}),
	)
	ctx := context.Background()
	models, err := p.Models(ctx)
	if err != nil {
		t.Fatalf("Models failed: %v", err)
	}
	if len(models) != 1 {
		t.Errorf("expected 1 model, got %d", len(models))
	}
	if models[0].ID != "mock-model" {
		t.Errorf("expected ID 'mock-model', got %q", models[0].ID)
	}
}

func TestMockProviderCustomResponse(t *testing.T) {
	p := New("custom",
		WithResponse(func(ctx context.Context, req *xorllm.Request) (*xorllm.Response, error) {
			return &xorllm.Response{
				ID: "custom",
				Content: []xorllm.ContentBlock{
					{Type: xorllm.ContentText, Text: "custom response"},
				},
				Usage: xorllm.Usage{InputTokens: 1, OutputTokens: 1},
			}, nil
		}),
	)
	ctx := context.Background()
	req := &xorllm.Request{
		Messages: []xorllm.Message{
			{Role: xorllm.RoleUser, Content: []xorllm.ContentBlock{{Type: xorllm.ContentText, Text: "ping"}}},
		},
	}
	resp, err := p.Complete(ctx, req)
	if err != nil {
		t.Fatalf("Complete failed: %v", err)
	}
	if resp.Text() != "custom response" {
		t.Errorf("expected 'custom response', got %q", resp.Text())
	}
}

func TestMockProviderCallLog(t *testing.T) {
	p := New("logged")
	ctx := context.Background()
	req := &xorllm.Request{
		Messages: []xorllm.Message{
			{Role: xorllm.RoleUser, Content: []xorllm.ContentBlock{{Type: xorllm.ContentText, Text: "hi"}}},
		},
	}

	// Make a call
	_, _ = p.Complete(ctx, req)

	if p.CallCount() != 1 {
		t.Errorf("expected 1 call, got %d", p.CallCount())
	}

	calls := p.Calls()
	if len(calls) != 1 {
		t.Fatalf("expected 1 call record, got %d", len(calls))
	}

	// Clear and verify
	p.ClearCalls()
	if p.CallCount() != 0 {
		t.Errorf("expected 0 calls after clear, got %d", p.CallCount())
	}
}

func TestMockProviderToolCallSimulation(t *testing.T) {
	p := New("tool-test")
	ctx := context.Background()
	req := &xorllm.Request{
		Messages: []xorllm.Message{
			{Role: xorllm.RoleUser, Content: []xorllm.ContentBlock{{Type: xorllm.ContentText, Text: "use a tool"}}},
		},
		Tools: []xorllm.Tool{
			{Name: "test_tool", Description: "A test tool", InputSchema: []byte(`{}`)},
		},
	}
	resp, err := p.Complete(ctx, req)
	if err != nil {
		t.Fatalf("Complete failed: %v", err)
	}
	calls := resp.ToolCalls()
	if len(calls) == 0 {
		t.Fatal("expected at least one tool call")
	}
	if calls[0].Name != "test_tool" {
		t.Errorf("expected tool name 'test_tool', got %q", calls[0].Name)
	}
}

func TestMockProviderToolCallStream(t *testing.T) {
	p := New("stream-tool-test",
		WithStream(func(ctx context.Context, req *xorllm.Request) (<-chan xorllm.StreamEvent, error) {
			ch := make(chan xorllm.StreamEvent, 3)
			ch <- xorllm.StreamEvent{
				Type:  "content_block_delta",
				Index: intPtr(1),
				Delta: &xorllm.ContentBlock{Type: xorllm.ContentToolUse},
			}
			ch <- xorllm.StreamEvent{Type: "message_delta"}
			ch <- xorllm.StreamEvent{Type: "done"}
			close(ch)
			return ch, nil
		}),
	)
	ctx := context.Background()
	req := &xorllm.Request{}
	ch, err := p.CompleteStream(ctx, req)
	if err != nil {
		t.Fatalf("CompleteStream failed: %v", err)
	}
	var gotToolEvent bool
	for evt := range ch {
		if evt.Type == "done" {
			break
		}
		if evt.Delta != nil && evt.Delta.Type == xorllm.ContentToolUse {
			gotToolEvent = true
		}
	}
	if !gotToolEvent {
		t.Error("expected a tool use delta in stream")
	}
}
