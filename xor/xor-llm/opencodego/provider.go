package opencodego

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
	"time"

	xorllm "github.com/earendil-works/xor/xor-llm"
)

// ---------------------------------------------------------------------------
// Constants
// ---------------------------------------------------------------------------

// DefaultBaseURL is the default OpenCode Go API base URL.
const DefaultBaseURL = "https://opencode.ai/zen/go/v1"

// DefaultModelsCacheTTL is how long model data is cached before refresh.
const DefaultModelsCacheTTL = 5 * time.Minute

// ---------------------------------------------------------------------------
// Provider
// ---------------------------------------------------------------------------

// Provider implements the xorllm.Provider interface for the OpenCode Go API
// (OpenAI-compatible endpoint at opencode.ai/zen/go/v1).
//
// Thread-safe: all mutable state (model cache) is protected by sync.RWMutex.
type Provider struct {
	name       string
	baseURL    string
	apiKey     string
	httpClient *http.Client

	mu         sync.Mutex
	modelsCache *modelCache
}

// Option configures the OpenCode Go provider.
type Option func(*Provider)

// WithHTTPClient sets a custom http.Client for API calls.
func WithHTTPClient(client *http.Client) Option {
	return func(p *Provider) { p.httpClient = client }
}

// WithBaseURL sets a custom API base URL.
func WithBaseURL(baseURL string) Option {
	return func(p *Provider) { p.baseURL = baseURL }
}

// WithAPIKey sets the API key explicitly.
func WithAPIKey(apiKey string) Option {
	return func(p *Provider) { p.apiKey = apiKey }
}

// New creates a new OpenCode Go provider instance.
// API key resolution: explicit key > config.APIKey > GetAPIKey() env vars.
func New(name string, config xorllm.ProviderConfig, opts ...Option) *Provider {
	p := &Provider{
		name:        name,
		baseURL:     config.BaseURL,
		httpClient: &http.Client{Timeout: 120 * time.Second},
		modelsCache: newModelCache(DefaultModelsCacheTTL),
	}

	// Set base URL from config or default.
	if p.baseURL == "" {
		p.baseURL = DefaultBaseURL
	}

	// Set API key: explicit > config > env.
	if config.APIKey != "" {
		p.apiKey = config.APIKey
	} else {
		p.apiKey = GetAPIKey()
	}

	for _, opt := range opts {
		opt(p)
	}

	return p
}

// Name returns the provider name.
func (p *Provider) Name() string { return p.name }

// ---------------------------------------------------------------------------
// Complete (non-streaming)
// ---------------------------------------------------------------------------

// Complete sends a non-streaming chat completion request.
func (p *Provider) Complete(ctx context.Context, req *xorllm.Request) (*xorllm.Response, error) {
	// Build the OpenAI-compatible request.
	chatReq := toChatRequest(req)
	chatReq.Stream = false

	body, err := json.Marshal(chatReq)
	if err != nil {
		return nil, fmt.Errorf("opencodego: marshal request: %w", err)
	}

	httpResp, err := p.doRequest(ctx, "/chat/completions", body)
	if err != nil {
		return nil, err
	}
	defer httpResp.Body.Close()

	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("opencodego: read response: %w", err)
	}

	if httpResp.StatusCode != http.StatusOK {
		return nil, p.errorFromResponse(httpResp.StatusCode, respBody)
	}

	var chatResp chatResponse
	if err := json.Unmarshal(respBody, &chatResp); err != nil {
		return nil, fmt.Errorf("opencodego: unmarshal response: %w", err)
	}

	return fromChatResponse(&chatResp), nil
}

// ---------------------------------------------------------------------------
// CompleteStream (streaming)
// ---------------------------------------------------------------------------

// CompleteStream sends a streaming chat completion request and returns
// a channel of StreamEvents.
func (p *Provider) CompleteStream(ctx context.Context, req *xorllm.Request) (<-chan xorllm.StreamEvent, error) {
	chatReq := toChatRequest(req)
	chatReq.Stream = true

	body, err := json.Marshal(chatReq)
	if err != nil {
		return nil, fmt.Errorf("opencodego: marshal stream request: %w", err)
	}

	httpResp, err := p.doRequest(ctx, "/chat/completions", body)
	if err != nil {
		return nil, err
	}

	if httpResp.StatusCode != http.StatusOK {
		defer httpResp.Body.Close()
		respBody, _ := io.ReadAll(httpResp.Body)
		return nil, p.errorFromResponse(httpResp.StatusCode, respBody)
	}

	ch := make(chan xorllm.StreamEvent)
	go p.readSSEStream(ctx, httpResp, ch)

	return ch, nil
}

// readSSEStream reads Server-Sent Events from the streaming response.
func (p *Provider) readSSEStream(ctx context.Context, httpResp *http.Response, ch chan<- xorllm.StreamEvent) {
	defer httpResp.Body.Close()
	defer close(ch)

	accumulated := newAccumulatedStreamState()
	reader := bufio.NewReader(httpResp.Body)

	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		line, err := reader.ReadString('\n')
		if err != nil {
			// End of stream or connection error.
			if err == io.EOF {
				// End of stream — emit done if not already sent.
				return
			}
			select {
			case ch <- xorllm.StreamEvent{Type: "error", Error: fmt.Sprintf("opencodego: read stream: %v", err)}:
			case <-ctx.Done():
			}
			return
		}

		line = strings.TrimSpace(line)

		// SSE data lines start with "data: ".
		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		data := []byte(strings.TrimPrefix(line, "data: "))

		evt, err := sseDataToStreamEvent(data, accumulated)
		if err != nil {
			select {
			case ch <- xorllm.StreamEvent{Type: "error", Error: err.Error()}:
			case <-ctx.Done():
			}
			return
		}

		if evt == nil {
			continue
		}

		// Send the event; done events signal final message.
		select {
		case ch <- *evt:
		case <-ctx.Done():
			return
		}

		if evt.Type == "done" {
			return
		}
	}
}

// ---------------------------------------------------------------------------
// Models
// ---------------------------------------------------------------------------

// Models returns the list of available models from the OpenCode Go API.
// Results are cached with a 5-minute TTL. On cache miss, fetches from
// GET /v1/models.
func (p *Provider) Models(ctx context.Context) ([]xorllm.Model, error) {
	// Fast path: return from cache if fresh.
	if models, ok := p.modelsCache.get(); ok {
		return models, nil
	}

	// Slow path: acquire lock and fetch.
	p.mu.Lock()
	defer p.mu.Unlock()

	// Double-check after acquiring lock.
	if models, ok := p.modelsCache.get(); ok {
		return models, nil
	}

	models, err := fetchModels(ctx, p.baseURL, p.httpClient)
	if err != nil {
		return nil, fmt.Errorf("opencodego: fetch models: %w", err)
	}

	p.modelsCache.set(models)
	return models, nil
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// doRequest creates and executes an HTTP request to the OpenCode Go API.
func (p *Provider) doRequest(ctx context.Context, path string, body []byte) (*http.Response, error) {
	url := strings.TrimRight(p.baseURL, "/") + "/" + strings.TrimLeft(path, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("opencodego: create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	if p.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.apiKey)
	}

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("opencodego: do request: %w", err)
	}

	return resp, nil
}

// errorFromResponse constructs an ErrProvider from a non-200 response.
func (p *Provider) errorFromResponse(statusCode int, body []byte) *xorllm.ErrProvider {
	return xorllm.NewErrProvider(p.name, statusCode, string(body), nil)
}

// ---------------------------------------------------------------------------
// Factory
// ---------------------------------------------------------------------------

// Factory creates OpenCode Go provider instances from configuration.
type Factory struct{}

// Name returns "opencodego".
func (f *Factory) Name() string { return "opencodego" }

// Create instantiates an OpenCode Go provider from the given config.
func (f *Factory) Create(_ context.Context, config xorllm.ProviderConfig) (xorllm.Provider, error) {
	return New("opencodego", config), nil
}
