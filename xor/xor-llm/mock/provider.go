package mock

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	xorllm "github.com/earendil-works/xor/xor-llm"
)

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// ResponseFunc defines a function that produces a response for a given request.
type ResponseFunc func(ctx context.Context, req *xorllm.Request) (*xorllm.Response, error)

// StreamFunc defines a function that produces stream events for a given request.
type StreamFunc func(ctx context.Context, req *xorllm.Request) (<-chan xorllm.StreamEvent, error)

// CallRecord records a single invocation of the mock provider.
type CallRecord struct {
	// Request is the request that was made.
	Request *xorllm.Request
	// Time is when the call occurred.
	Time time.Time
}

// Provider is a mock LLM provider for unit testing.
// It can simulate completions, streaming, tool calls, and errors.
// All public methods are thread-safe.
type Provider struct {
	name       string
	responseFn ResponseFunc
	streamFn   StreamFunc
	models     []xorllm.Model
	callLog    []CallRecord
	mu         sync.RWMutex
}

// Option configures the mock provider.
type Option func(*Provider)

// WithResponse sets the response function for non-streaming calls.
// When set, Complete() calls this function instead of using defaults.
func WithResponse(fn ResponseFunc) Option {
	return func(p *Provider) { p.responseFn = fn }
}

// WithStream sets the stream function for streaming calls.
// When set, CompleteStream() calls this function instead of using defaults.
func WithStream(fn StreamFunc) Option {
	return func(p *Provider) { p.streamFn = fn }
}

// WithModels sets the models list returned by Models().
func WithModels(models []xorllm.Model) Option {
	return func(p *Provider) { p.models = models }
}

// ---------------------------------------------------------------------------
// Construction
// ---------------------------------------------------------------------------

// New creates a new mock provider with the given name and options.
func New(name string, opts ...Option) *Provider {
	p := &Provider{
		name: name,
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Name returns the provider name.
func (p *Provider) Name() string { return p.name }

// Models returns the configured mock models.
func (p *Provider) Models(ctx context.Context) ([]xorllm.Model, error) {
	return p.models, nil
}

// ---------------------------------------------------------------------------
// Complete
// ---------------------------------------------------------------------------

// Complete returns a response using the configured response function, or a
// default response if no function is set.
func (p *Provider) Complete(ctx context.Context, req *xorllm.Request) (*xorllm.Response, error) {
	p.logCall(req)

	if p.responseFn != nil {
		return p.responseFn(ctx, req)
	}

	return p.defaultResponse(req), nil
}

// defaultResponse generates a simple mock response.
func (p *Provider) defaultResponse(req *xorllm.Request) *xorllm.Response {
	id := generateID()

	// If the request has tools, simulate a tool call.
	if len(req.Tools) > 0 && req.Messages[len(req.Messages)-1].Role == xorllm.RoleUser {
		return p.simulateToolCall(id, req)
	}

	return &xorllm.Response{
		ID:    id,
		Model: req.Model,
		Role:  xorllm.RoleAssistant,
		Content: []xorllm.ContentBlock{
			{Type: xorllm.ContentText, Text: "This is a mock response."},
		},
		StopReason: "stop",
		Usage: xorllm.Usage{
			InputTokens:  10,
			OutputTokens: 5,
		},
	}
}

// simulateToolCall creates a mock response that includes a tool call.
func (p *Provider) simulateToolCall(id string, req *xorllm.Request) *xorllm.Response {
	if len(req.Tools) == 0 {
		return p.defaultResponse(req)
	}

	tool := req.Tools[0]
	args, _ := json.Marshal(map[string]string{"input": "mock argument"})

	return &xorllm.Response{
		ID:    id,
		Model: req.Model,
		Role:  xorllm.RoleAssistant,
		Content: []xorllm.ContentBlock{
			{Type: xorllm.ContentText, Text: "I'll use a tool to help you."},
			{
				Type:      xorllm.ContentToolUse,
				ToolUseID: generateID(),
				ToolName:  tool.Name,
				Input:     args,
			},
		},
		StopReason: "tool_use",
		Usage: xorllm.Usage{
			InputTokens:  15,
			OutputTokens: 12,
		},
	}
}

// ---------------------------------------------------------------------------
// CompleteStream
// ---------------------------------------------------------------------------

// CompleteStream returns a channel of stream events using the configured
// stream function, or a default sequence if none is set.
func (p *Provider) CompleteStream(ctx context.Context, req *xorllm.Request) (<-chan xorllm.StreamEvent, error) {
	p.logCall(req)

	if p.streamFn != nil {
		return p.streamFn(ctx, req)
	}

	ch := make(chan xorllm.StreamEvent)
	go p.defaultStream(ctx, req, ch)
	return ch, nil
}

// defaultStream produces a simple streaming response sequence.
func (p *Provider) defaultStream(ctx context.Context, req *xorllm.Request, ch chan<- xorllm.StreamEvent) {
	defer close(ch)

	text := "Mock stream response"

	events := []xorllm.StreamEvent{
		{
			Type:  "content_block_start",
			Index: intPtr(0),
			ContentBlock: &xorllm.ContentBlock{
				Type: xorllm.ContentText,
				Text: "",
			},
		},
		{
			Type:  "content_block_delta",
			Index: intPtr(0),
			Delta: &xorllm.ContentBlock{
				Type: xorllm.ContentText,
				Text: text,
			},
		},
		{
			Type:  "content_block_stop",
			Index: intPtr(0),
		},
		{
			Type: "message_delta",
			Response: &xorllm.Response{
				Usage: xorllm.Usage{InputTokens: 10, OutputTokens: 5},
			},
		},
		{Type: "done"},
	}

	for _, evt := range events {
		select {
		case ch <- evt:
			time.Sleep(10 * time.Millisecond) // Simulate network delay
		case <-ctx.Done():
			return // C1 fix: context cancelled, close without done
		}
	}
}

// ---------------------------------------------------------------------------
// Call log
// ---------------------------------------------------------------------------

// Calls returns a copy of all recorded calls.
func (p *Provider) Calls() []CallRecord {
	p.mu.RLock()
	defer p.mu.RUnlock()
	result := make([]CallRecord, len(p.callLog))
	copy(result, p.callLog)
	return result
}

// ClearCalls clears the call history.
func (p *Provider) ClearCalls() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.callLog = nil
}

// CallCount returns the number of recorded calls.
func (p *Provider) CallCount() int {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.callLog)
}

// logCall appends a call to the history.
func (p *Provider) logCall(req *xorllm.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.callLog = append(p.callLog, CallRecord{
		Request: req,
		Time:    time.Now(),
	})
}

// ---------------------------------------------------------------------------
// Utilities
// ---------------------------------------------------------------------------

// generateID creates a mock-style unique identifier.
func generateID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("mock_%x", b)
}

// intPtr returns a pointer to the given int.
func intPtr(i int) *int { return &i }
