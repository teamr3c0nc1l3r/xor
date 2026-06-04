package anthropic

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"

	xorllm "github.com/earendil-works/xor/xor-llm"
)

// DefaultBaseURL is the default Anthropic API endpoint.
const DefaultBaseURL = "https://api.anthropic.com"

// DefaultAPIVersion is the Anthropic API version header value.
const DefaultAPIVersion = "2023-06-01"

// ---------------------------------------------------------------------------
// Provider
// ---------------------------------------------------------------------------

// Provider implements the xorllm.Provider interface for the Anthropic API.
// It communicates with the Anthropic Messages API over HTTP — no external SDK.
type Provider struct {
	name       string
	apiKey     string
	baseURL    string
	apiVersion string
	httpClient *http.Client
	options    map[string]any

	modelsOnce sync.Once      // C4 fix: lazy model cache init
	models     []xorllm.Model
}

// Option configures the Anthropic provider.
type Option func(*Provider)

// WithHTTPClient sets a custom http.Client for API calls.
func WithHTTPClient(client *http.Client) Option {
	return func(p *Provider) { p.httpClient = client }
}

// WithAPIVersion sets the Anthropic-Version header.
func WithAPIVersion(version string) Option {
	return func(p *Provider) { p.apiVersion = version }
}

// WithBaseURL sets a custom API base URL.
func WithBaseURL(baseURL string) Option {
	return func(p *Provider) { p.baseURL = baseURL }
}

// WithOptions sets provider-specific options.
func WithOptions(opts map[string]any) Option {
	return func(p *Provider) { p.options = opts }
}

// New creates a new Anthropic provider instance.
func New(name string, config xorllm.ProviderConfig, opts ...Option) *Provider {
	p := &Provider{
		name:       name,
		apiKey:     config.APIKey,
		baseURL:    config.BaseURL,
		apiVersion: DefaultAPIVersion,
		httpClient: &http.Client{},
		options:    config.Options,
	}
	if p.baseURL == "" {
		p.baseURL = DefaultBaseURL
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// Name returns the provider name.
func (p *Provider) Name() string { return p.name }

// Models returns the built-in Anthropic model definitions.
// Thread-safe via sync.Once (C4 fix).
func (p *Provider) Models(ctx context.Context) ([]xorllm.Model, error) {
	var err error
	p.modelsOnce.Do(func() {
		p.models = defaultAnthropicModels()
	})
	return p.models, err
}

// ---------------------------------------------------------------------------
// Complete (non-streaming)
// ---------------------------------------------------------------------------

// Complete sends a completion request and returns the full response.
func (p *Provider) Complete(ctx context.Context, req *xorllm.Request) (*xorllm.Response, error) {
	anthropicReq := toAnthropicRequest(req)
	anthropicReq.Stream = false

	body, err := json.Marshal(anthropicReq)
	if err != nil {
		return nil, fmt.Errorf("anthropic: marshal request: %w", err)
	}

	httpResp, err := p.doRequest(ctx, body, false)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("anthropic: read response: %w", err)
	}

	if httpResp.StatusCode != http.StatusOK {
		return nil, p.errorFromResponse(httpResp.StatusCode, respBody)
	}

	var anthropicResp anthropicResponse
	if err := json.Unmarshal(respBody, &anthropicResp); err != nil {
		return nil, fmt.Errorf("anthropic: unmarshal response: %w", err)
	}

	return fromAnthropicResponse(&anthropicResp), nil
}

// ---------------------------------------------------------------------------
// CompleteStream (streaming)
// ---------------------------------------------------------------------------

// CompleteStream sends a streaming request and returns a channel of events.
// Context cancellation closes the channel without a "done" event (C1 fix).
func (p *Provider) CompleteStream(ctx context.Context, req *xorllm.Request) (<-chan xorllm.StreamEvent, error) {
	anthropicReq := toAnthropicRequest(req)
	anthropicReq.Stream = true

	body, err := json.Marshal(anthropicReq)
	if err != nil {
		return nil, fmt.Errorf("anthropic: marshal request: %w", err)
	}

	httpResp, err := p.doRequest(ctx, body, true)
	if err != nil {
		return nil, err
	}

	if httpResp.StatusCode != http.StatusOK {
		defer httpResp.Body.Close()
		respBody, _ := io.ReadAll(httpResp.Body)
		return nil, p.errorFromResponse(httpResp.StatusCode, respBody)
	}

	ch := make(chan xorllm.StreamEvent)
	go p.readStream(ctx, httpResp, ch)
	return ch, nil
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// doRequest creates and executes an HTTP request to the Anthropic API.
func (p *Provider) doRequest(ctx context.Context, body []byte, stream bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("anthropic: create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Api-Key", p.apiKey)
	req.Header.Set("Anthropic-Version", p.apiVersion)

	if stream {
		req.Header.Set("Accept", "text/event-stream")
	}

	// Note: prompt caching requires the "anthropic-beta: prompt-caching-2024-07-31"
	// header. This is a known limitation for Phase 0 (see M3 in architecture review).

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("anthropic: do request: %w", err)
	}

	return resp, nil
}

// errorFromResponse constructs an ErrProvider from a non-200 response.
func (p *Provider) errorFromResponse(statusCode int, body []byte) *xorllm.ErrProvider {
	return xorllm.NewErrProvider(p.name, statusCode, string(body), nil)
}

// ---------------------------------------------------------------------------
// SSE stream reader
// ---------------------------------------------------------------------------

// readStream reads SSE events from the HTTP response body and sends them
// to the channel. This runs in a separate goroutine.
func (p *Provider) readStream(ctx context.Context, httpResp *http.Response, ch chan<- xorllm.StreamEvent) {
	defer close(ch)
	defer httpResp.Body.Close()

	scanner := bufio.NewScanner(httpResp.Body)
	// Use a 64 KB initial buffer, expandable to 1 MB for large events.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var currentEventType string

	for scanner.Scan() {
		line := scanner.Text()

		if strings.HasPrefix(line, "event: ") {
			currentEventType = strings.TrimPrefix(line, "event: ")
			continue
		}

		if strings.HasPrefix(line, "data: ") {
			data := strings.TrimPrefix(line, "data: ")

			event, err := p.parseSSEEvent(currentEventType, data)
			if err != nil {
				select {
				case ch <- xorllm.StreamEvent{Type: "error", Error: fmt.Sprintf("parse SSE: %v", err)}:
				case <-ctx.Done():
					return
				}
				continue
			}

			select {
			case ch <- event:
			case <-ctx.Done():
				return // C1 fix: context cancelled, close without done
			}
			continue
		}

		// Empty line (SSE delimiter) — skip.
	}

	// C1 fix: check context cancellation before sending "done".
	if err := scanner.Err(); err != nil {
		if ctx.Err() != nil {
			return // context cancelled: no error, no done
		}
		select {
		case ch <- xorllm.StreamEvent{Type: "error", Error: fmt.Sprintf("read stream: %v", err)}:
		case <-ctx.Done():
			return
		}
	}

	// Only send "done" if context is still valid.
	if ctx.Err() == nil {
		select {
		case ch <- xorllm.StreamEvent{Type: "done"}:
		case <-ctx.Done():
		}
	}
}

// parseSSEEvent parses a single SSE data payload into a xor StreamEvent.
func (p *Provider) parseSSEEvent(eventType, data string) (xorllm.StreamEvent, error) {
	switch eventType {
	case "message_start":
		var msgEvent struct {
			Type    string             `json:"type"`
			Message *anthropicResponse `json:"message"`
		}
		if err := json.Unmarshal([]byte(data), &msgEvent); err != nil {
			return xorllm.StreamEvent{}, fmt.Errorf("message_start: %w", err)
		}
		return xorllm.StreamEvent{
			Type:     "response",
			Response: fromAnthropicResponse(msgEvent.Message),
		}, nil

	case "content_block_start":
		var blockEvent struct {
			Type         string            `json:"type"`
			Index        int               `json:"index"`
			ContentBlock *anthropicContent `json:"content_block"`
		}
		if err := json.Unmarshal([]byte(data), &blockEvent); err != nil {
			return xorllm.StreamEvent{}, fmt.Errorf("content_block_start: %w", err)
		}
		idx := blockEvent.Index
		block := fromAnthropicContent(*blockEvent.ContentBlock)
		return xorllm.StreamEvent{
			Type:         "content_block_start",
			Index:        &idx,
			ContentBlock: &block,
		}, nil

	case "content_block_delta":
		var deltaEvent struct {
			Type  string           `json:"type"`
			Index int              `json:"index"`
			Delta *anthropicDelta  `json:"delta"`
		}
		if err := json.Unmarshal([]byte(data), &deltaEvent); err != nil {
			return xorllm.StreamEvent{}, fmt.Errorf("content_block_delta: %w", err)
		}
		idx := deltaEvent.Index
		delta := fromAnthropicDelta(deltaEvent.Delta)
		return xorllm.StreamEvent{
			Type:  "content_block_delta",
			Index: &idx,
			Delta: &delta,
		}, nil

	case "content_block_stop":
		var stopEvent struct {
			Type  string `json:"type"`
			Index int    `json:"index"`
		}
		if err := json.Unmarshal([]byte(data), &stopEvent); err != nil {
			return xorllm.StreamEvent{}, fmt.Errorf("content_block_stop: %w", err)
		}
		idx := stopEvent.Index
		return xorllm.StreamEvent{
			Type:  "content_block_stop",
			Index: &idx,
		}, nil

	case "message_delta":
		var msgDelta struct {
			Type  string `json:"type"`
			Delta *struct {
				StopReason   string `json:"stop_reason"`
				StopSequence string `json:"stop_sequence"`
			} `json:"delta"`
			Usage *anthropicUsage `json:"usage"`
		}
		if err := json.Unmarshal([]byte(data), &msgDelta); err != nil {
			return xorllm.StreamEvent{}, fmt.Errorf("message_delta: %w", err)
		}

		evt := xorllm.StreamEvent{Type: "message_delta"}

		if msgDelta.Usage != nil {
			usage := fromAnthropicUsage(*msgDelta.Usage)
			evt.Response = &xorllm.Response{Usage: usage}
		}

		if msgDelta.Delta != nil {
			if evt.Response == nil {
				evt.Response = &xorllm.Response{}
			}
			evt.Response.StopReason = msgDelta.Delta.StopReason
		}

		return evt, nil

	case "message_stop":
		return xorllm.StreamEvent{Type: "message_stop"}, nil

	case "ping":
		return xorllm.StreamEvent{Type: "ping"}, nil

	case "error":
		var errEvent struct {
			Type  string `json:"type"`
			Error *struct {
				Type    string `json:"type"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(data), &errEvent); err != nil {
			return xorllm.StreamEvent{}, fmt.Errorf("error event: %w", err)
		}
		msg := errEvent.Error.Message
		if msg == "" {
			msg = "unknown Anthropic API error"
		}
		return xorllm.StreamEvent{Type: "error", Error: msg}, nil

	default:
		// Unknown event type — forward as-is.
		return xorllm.StreamEvent{Type: eventType}, nil
	}
}

// ---------------------------------------------------------------------------
// Factory
// ---------------------------------------------------------------------------

// Factory creates Anthropic provider instances from configuration.
type Factory struct{}

// Name returns "anthropic".
func (f *Factory) Name() string { return "anthropic" }

// Create instantiates an Anthropic provider from the given config.
func (f *Factory) Create(_ context.Context, config xorllm.ProviderConfig) (xorllm.Provider, error) {
	return New("anthropic", config), nil
}
