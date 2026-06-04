---
type: concept
status: draft
layer: llm
parent: xor-llm
---

# xor-llm Phase 0 Architecture

**Layer:** [[xor-llm]] (LLM Library — bottom of [[three-layer-architecture]])
**Phase:** 0 — LLM Foundation (Snowball Phase 1)
**Go Version:** 1.26
**Dependencies:** None (stdlib only)

## 1. Workspace Layout

```
/home/k/Git/Personal/caloric/
├── go.work                     # Go workspace — project root
│   go 1.26
│   use ./xor-llm
│
├── xor-llm/                    # Module: xor-llm (package xorllm)
│   ├── go.mod                  # module xor-llm; go 1.26
│   │
│   ├── types.go                # Core type definitions
│   ├── provider.go             # Provider interface + registry
│   ├── model.go                # Model struct + Cost
│   ├── model_registry.go       # ModelRegistry + built-in models
│   ├── thinking.go             # ThinkingLevel + ThinkingConfig
│   │
│   ├── anthropic/              # Anthropic provider (package anthropic)
│   │   ├── provider.go         # AnthropicProvider (Complete/CompleteStream)
│   │   └── converter.go        # xor ↔ Anthropic JSON shape converters
│   │
│   ├── mock/                   # Mock provider for testing (package mock)
│   │   └── provider.go         # MockProvider with response patterns
│   │
│   └── token/                  # Token counter (optional, package token)
│       └── counter.go          # Rough token estimation
```

**Module path:** `xor-llm` — local-only resolution via `go.work`. No remote fetch needed.
**Package name:** `xorllm` — standard Go convention (no underscore). Imported as `xor-llm`.

## 2. Core Type Definitions — `types.go`

### 2.1 Role

```go
// Role identifies the sender of a message.
type Role string

const (
    RoleUser      Role = "user"
    RoleAssistant Role = "assistant"
    RoleTool      Role = "tool"
    // RoleSystem is used by providers that pass system prompts as messages
    // (OpenAI, Google). For Anthropic, System is a separate Request field.
    RoleSystem    Role = "system"
)
```

**Design note:** Only four roles. `system` is included for provider compatibility but in xor's `Request` type the system prompt is a dedicated field (`Request.System`). Providers that use messages-based system prompts (OpenAI) convert during serialization.

### 2.2 ContentBlock — Tagged Union

```go
// ContentType discriminates ContentBlock variants.
type ContentType string

const (
    ContentText       ContentType = "text"
    ContentToolUse    ContentType = "tool_use"
    ContentToolResult ContentType = "tool_result"
    ContentThinking   ContentType = "thinking"
    ContentImage      ContentType = "image"
)

// ContentBlock is a tagged union. Exactly one field group is populated
// based on Type. Use the New*Block constructors for correct initialization.
type ContentBlock struct {
    Type ContentType `json:"type"`

    // --- Text (ContentText) ---
    Text string `json:"text,omitempty"`

    // --- Tool Use (ContentToolUse) ---
    // ID is the unique call identifier assigned by the provider.
    // Name is the tool being called.
    // Input is the JSON arguments the provider constructed.
    ID    string          `json:"id,omitempty"`
    Name  string          `json:"name,omitempty"`
    Input json.RawMessage `json:"input,omitempty"`

    // --- Tool Result (ContentToolResult) ---
    // ToolUseID references the ContentToolUse block this result fulfills.
    // Content is the tool's output text (may be a JSON string).
    // IsError signals a tool execution failure.
    ToolUseID string `json:"tool_use_id,omitempty"`
    IsError   bool   `json:"is_error,omitempty"`

    // --- Thinking (ContentThinking) ---
    // Thinking holds the model's internal reasoning text.
    // Signature is a cryptographic signature (Anthropic) for verification.
    Thinking  string `json:"thinking,omitempty"`
    Signature string `json:"signature,omitempty"`

    // --- Image (ContentImage) ---
    // Source is either a base64-encoded Data blob or a URL.
    // MediaType describes the image format (e.g. "image/png", "image/jpeg").
    ImageURL  string `json:"image_url,omitempty"`
    MediaType string `json:"media_type,omitempty"`
    Data      []byte `json:"data,omitempty"`
}

// Constructors
func NewTextBlock(text string) ContentBlock
func NewToolUseBlock(id, name string, input json.RawMessage) ContentBlock
func NewToolResultBlock(toolUseID, content string, isError bool) ContentBlock
func NewThinkingBlock(thinking, signature string) ContentBlock
func NewImageBlockURL(url, mediaType string) ContentBlock
func NewImageBlockData(data []byte, mediaType string) ContentBlock

// Helper methods
func (cb ContentBlock) IsText() bool
func (cb ContentBlock) IsToolUse() bool
func (cb ContentBlock) IsToolResult() bool
func (cb ContentBlock) IsThinking() bool
func (cb ContentBlock) IsImage() bool
```

**Design rationale:** A flat struct with `omitempty` tags was chosen over an interface-based tagged union (`type ContentBlock interface { Type() ContentType }`) for three reasons:
1. **Serialization simplicity** — One `json.Marshal`/`Unmarshal` call, no custom marshaling.
2. **Type-switch ergonomics** — `cb.Type` switch is simpler than `switch cb.(type)` with type assertions.
3. **Phase 0 pragmatism** — An interface hierarchy can be introduced later without breaking callers by adding accessor methods.

### 2.3 Message

```go
// Message is a single turn in a conversation. A message can contain multiple
// content blocks (e.g. text + tool_use in one assistant response).
type Message struct {
    Role    Role           `json:"role"`
    Content []ContentBlock `json:"content"`
}

func NewUserMessage(text string) Message
func NewUserMessageWithImages(text string, images ...ContentBlock) Message
func NewAssistantMessage(blocks ...ContentBlock) Message
func NewToolMessage(toolUseID, content string, isError bool) Message
```

### 2.4 Tool

```go
// Tool defines a function the LLM may call.
type Tool struct {
    Name        string          `json:"name"`
    Description string          `json:"description"`
    InputSchema json.RawMessage `json:"input_schema"` // JSON Schema object
}
```

### 2.5 Request

```go
// Request encapsulates everything needed to call an LLM.
type Request struct {
    Model    string  `json:"model"`              // Required: model identifier
    Messages []Message `json:"messages"`           // Required: conversation
    System   string  `json:"system,omitempty"`    // System prompt (Anthropic-style)
    Tools    []Tool  `json:"tools,omitempty"`     // Available tools
    MaxTokens int    `json:"max_tokens,omitempty"` // Max output tokens

    // Temperature controls randomness (0.0-1.0). Omit for default.
    Temperature *float64      `json:"temperature,omitempty"`
    Thinking    *ThinkingConfig `json:"thinking,omitempty"`
    Stream      bool          `json:"-"` // Not serialized; set by CompleteStream

    // Metadata — not sent to providers
    Metadata map[string]string `json:"-"`
}
```

**Design notes:**
- `Temperature` is `*float64` (pointer) to distinguish "not set" from "set to 0.0".
- `Stream` is excluded from JSON serialization — the caller sets it by calling `Complete` vs `CompleteStream`.
- `Metadata` is excluded from provider payload — used by xor-agent for session tracking.

### 2.6 Response

```go
// Response from an LLM provider.
type Response struct {
    ID         string         `json:"id"`                   // Provider-specific message ID
    Model      string         `json:"model"`                // Model that generated this
    Content    []ContentBlock `json:"content"`              // Generated content
    StopReason string         `json:"stop_reason,omitempty"` // "end_turn", "tool_use", "max_tokens", "stop_sequence"
    Usage      Usage          `json:"usage"`                // Token counts
}
```

### 2.7 Usage

```go
// Usage tracks token consumption for a request/response.
type Usage struct {
    InputTokens         int `json:"input_tokens"`
    OutputTokens        int `json:"output_tokens"`
    CacheReadTokens     int `json:"cache_read_tokens,omitempty"`
    CacheCreationTokens int `json:"cache_creation_tokens,omitempty"`
}
```

### 2.8 StreamEvent

```go
// StreamEvent represents one event in a streaming response.
// Events arrive in order: message_start → (content_block_start | (text|thinking)_delta)* → message_delta → message_stop
// Phase 0 uses a simplified event model:
//   "text"      - incremental text content
//   "thinking"  - incremental thinking content (Anthropic)
//   "tool_use"  - complete tool use block arrived
//   "tool_result" - tool result block (for round-trip streaming)
//   "error"     - a non-recoverable error occurred
//   "done"      - final event; carries Usage and final stop_reason
type StreamEvent struct {
    Type    string       `json:"type"`
    Content ContentBlock `json:"content,omitempty"`
    Usage   Usage        `json:"usage,omitempty"`
    Error   string       `json:"error,omitempty"`
    Index   int          `json:"index,omitempty"` // content block index (for deltas)
}
```

## 3. Provider Interface — `provider.go`

### 3.1 Provider

```go
// Provider abstracts an LLM backend.
type Provider interface {
    // Name returns a unique identifier for this provider (e.g. "anthropic", "openai").
    Name() string

    // Complete sends a request and waits for the full response.
    Complete(ctx context.Context, req *Request) (*Response, error)

    // CompleteStream sends a request and returns a channel of stream events.
    // The provider MUST close the channel after the final event.
    // The caller MAY cancel the stream by cancelling the context.
    // Events are delivered in order; the final event is always "done".
    CompleteStream(ctx context.Context, req *Request) (<-chan StreamEvent, error)

    // Models returns the list of models this provider supports.
    // May return an error if model discovery requires a network call
    // (e.g. OpenAI's model list endpoint).
    Models() ([]Model, error)
}
```

**Streaming contract:**
1. Provider opens the channel immediately and returns it.
2. Provider sends content events as they arrive.
3. Provider sends a single `done` event as the last event, containing final Usage and StopReason.
4. Provider closes the channel after `done`.
5. If context is cancelled, provider stops producing and closes the channel (no `done` event).
6. On transport error, provider sends an `error` event then closes the channel.

### 3.2 ProviderConfig

```go
// ProviderConfig holds the configuration needed to instantiate a provider.
type ProviderConfig struct {
    APIKey  string         `yaml:"apiKey"`
    BaseURL string         `yaml:"baseUrl,omitempty"`
    Options map[string]any `yaml:"options,omitempty"` // Provider-specific options
}
```

### 3.3 ProviderFactory

```go
// ProviderFactory creates Provider instances from configuration.
// This indirection allows lazy, config-driven provider construction.
type ProviderFactory interface {
    // Name matches the provider's Name() (e.g. "anthropic").
    Name() string

    // Create instantiates a configured provider.
    Create(config ProviderConfig) (Provider, error)
}
```

### 3.4 ProviderRegistry

```go
// ProviderRegistry maps provider names to factories.
// It is the single point of provider registration and discovery.
type ProviderRegistry struct {
    factories map[string]ProviderFactory
    mu        sync.RWMutex
}

func NewProviderRegistry() *ProviderRegistry

// Register adds a factory. Returns error if name already registered.
func (r *ProviderRegistry) Register(factory ProviderFactory) error

// Get returns the factory for a provider name.
func (r *ProviderRegistry) Get(name string) (ProviderFactory, bool)

// List returns all registered provider names.
func (r *ProviderRegistry) List() []string

// Create is a convenience: Get + Create.
// Returns (nil, ErrProviderNotFound) if no factory registered.
func (r *ProviderRegistry) Create(ctx context.Context, name string, config ProviderConfig) (Provider, error)
```

**Provider lifecycle in Phase 0:**
```
Config (YAML) → ProviderRegistry.Get("anthropic") → ProviderFactory
→ ProviderFactory.Create(config) → Provider
→ provider.Complete(ctx, req) → Response
```

In Phase 0, the Anthropic and Mock providers self-register via `init()` or explicit registration in `main()`. Future phases will add a `LoadProvidersFromConfig(cfg)` helper.

## 4. Model Types — `model.go` & `model_registry.go`

### 4.1 Cost

```go
// Cost represents per-million-token pricing.
type Cost struct {
    Input               float64 `yaml:"input"`
    Output              float64 `yaml:"output"`
    CacheRead           float64 `yaml:"cacheRead,omitempty"`
    CacheWrite          float64 `yaml:"cacheWrite,omitempty"`
}
```

### 4.2 Model

```go
// Model describes an LLM endpoint with capability metadata.
type Model struct {
    ID            string              `yaml:"id"`       // e.g. "claude-sonnet-4"
    Name          string              `yaml:"name"`      // Human-readable, e.g. "Claude Sonnet 4"
    Provider      string              `yaml:"provider"`  // e.g. "anthropic"
    APIType       string              `yaml:"apiType"`   // e.g. "anthropic-messages", "openai-responses"
    ContextWindow int                 `yaml:"contextWindow"`
    MaxOutput     int                 `yaml:"maxOutput"`
    Reasoning     bool                `yaml:"reasoning"` // Supports extended thinking
    InputTypes    []string            `yaml:"inputTypes"`  // "text", "image", etc.
    OutputTypes   []string            `yaml:"outputTypes"` // "text", "tool_use", "thinking"
    Cost          Cost                `yaml:"cost"`
}
```

### 4.3 ModelRegistry

```go
// ModelRegistry stores and resolves model definitions.
type ModelRegistry struct {
    models []Model
    byID   map[string]*Model // ID → Model (fast lookup)
}

func NewModelRegistry() *ModelRegistry

// Register adds one or more models. Returns error on duplicate ID.
func (r *ModelRegistry) Register(models ...Model) error

// Get returns a model by exact ID.
func (r *ModelRegistry) Get(id string) (*Model, bool)

// Find returns models matching a pattern (shell glob: "claude-*", "gpt-*").
// Matching is case-insensitive.
func (r *ModelRegistry) Find(pattern string) ([]Model, error)

// Resolve parses "provider/model" shorthand (e.g. "anthropic/claude-sonnet-4").
func (r *ModelRegistry) Resolve(shorthand string) (*Model, error)

// List returns all registered models, sorted alphabetically by provider then ID.
func (r *ModelRegistry) List() []Model

// ListByProvider filters models by provider name.
func (r *ModelRegistry) ListByProvider(provider string) []Model
```

### 4.4 Built-in Models

Built-in models are registered via `RegisterDefaultModels(r *ModelRegistry)`:

```go
func RegisterDefaultModels(r *ModelRegistry) error {
    return r.Register(
        Model{
            ID:            "claude-sonnet-4",
            Name:          "Claude Sonnet 4",
            Provider:      "anthropic",
            APIType:       "anthropic-messages",
            ContextWindow: 200000,
            MaxOutput:     8192,
            Reasoning:     true,
            InputTypes:    []string{"text", "image"},
            OutputTypes:   []string{"text", "tool_use", "thinking"},
            Cost: Cost{
                Input:     3.00,
                Output:    15.00,
                CacheRead: 0.30,
                CacheWrite: 3.75,
            },
        },
        Model{
            ID:            "claude-haiku-4",
            Name:          "Claude Haiku 4",
            Provider:      "anthropic",
            APIType:       "anthropic-messages",
            ContextWindow: 200000,
            MaxOutput:     8192,
            Reasoning:     true,
            InputTypes:    []string{"text", "image"},
            OutputTypes:   []string{"text", "tool_use", "thinking"},
            Cost: Cost{
                Input:     1.00,
                Output:    5.00,
                CacheRead: 0.10,
                CacheWrite: 1.25,
            },
        },
        // Additional models as needed...
    )
}
```

## 5. Thinking Types — `thinking.go`

### 5.1 ThinkingLevel

```go
// ThinkingLevel expresses the desired reasoning depth.
// 6 ordinal levels matching Pi's convention.
type ThinkingLevel int

const (
    ThinkingOff     ThinkingLevel = 0
    ThinkingMinimal ThinkingLevel = 1
    ThinkingLow     ThinkingLevel = 2
    ThinkingMedium  ThinkingLevel = 3
    ThinkingHigh    ThinkingLevel = 4
    ThinkingXHigh   ThinkingLevel = 5
)
```

### 5.2 ThinkingConfig

```go
// ThinkingConfig controls extended thinking (reasoning).
// When Level is ThinkingOff, no thinking block is present in the request.
type ThinkingConfig struct {
    Level        ThinkingLevel `json:"level"`
    BudgetTokens int           `json:"budget_tokens"`
}

// NewThinkingConfig creates a config with the given level and the default budget.
func NewThinkingConfig(level ThinkingLevel) *ThinkingConfig

func (c *ThinkingConfig) Enabled() bool // Level != ThinkingOff
```

### 5.3 Budget Maps

```go
// DefaultBudget is the recommended token budget for each thinking level.
// These are reasonable defaults for 200K-context models.
var DefaultBudget = map[ThinkingLevel]int{
    ThinkingOff:     0,
    ThinkingMinimal: 1024,
    ThinkingLow:     2048,
    ThinkingMedium:  4096,
    ThinkingHigh:    8192,
    ThinkingXHigh:   16384,
}

// AnthropicBudget maps xor thinking levels to Anthropic thinking budget_tokens.
// Anthropic requires budget_tokens >= 1024 and recommends >= 8192 for complex reasoning.
var AnthropicBudget = map[ThinkingLevel]int{
    ThinkingOff:     0,
    ThinkingMinimal: 1024,  // Anthropic minimum
    ThinkingLow:     2048,
    ThinkingMedium:  4096,
    ThinkingHigh:    8192,
    ThinkingXHigh:   16384, // Max recommended
}

// GetBudget returns the budget from a provider-specific map, falling back
// to DefaultBudget if the provider map doesn't have an entry.
func GetBudget(level ThinkingLevel, providerBudget map[ThinkingLevel]int) int
```

### 5.4 Provider Mapping Strategy

Each provider's `Complete`/`CompleteStream` converts the xor `ThinkingConfig` to its native format:

| Provider | Thinking Off | Thinking On |
|----------|-------------|-------------|
| Anthropic | `thinking: null` or omitted | `thinking: {type: "enabled", budget_tokens: N}` |
| OpenAI | `reasoning_effort: null` | `reasoning_effort: "low"\|"medium"\|"high"` |
| Google | `thinking_config: null` | `thinking_config: {thinking_budget: N}` |

Mapping functions live in each provider's `converter.go`:

```go
// In anthropic/converter.go:
func toAnthropicThinking(cfg *xorllm.ThinkingConfig) *anthropicThinking {
    if cfg == nil || !cfg.Enabled() {
        return nil
    }
    budget := xorllm.GetBudget(cfg.Level, xorllm.AnthropicBudget)
    if cfg.BudgetTokens > 0 {
        budget = cfg.BudgetTokens // caller override wins
    }
    return &anthropicThinking{Type: "enabled", BudgetTokens: budget}
}
```

## 6. Anthropic Provider — `anthropic/provider.go`

### 6.1 Provider Struct

```go
type Provider struct {
    apiKey  string
    baseURL string          // defaults to "https://api.anthropic.com/v1"
    httpClient *http.Client
    version string          // "2023-06-01" (Anthropic API version)
    models  []xorllm.Model // cached model list
}

type Option func(*Provider)

func WithBaseURL(url string) Option
func WithHTTPClient(client *http.Client) Option
func WithAPIVersion(version string) Option

func NewProvider(apiKey string, opts ...Option) *Provider
```

### 6.2 Complete Implementation (Phase 0)

Phase 0 implements `Complete` via raw `net/http` — no SDK dependency:

```go
func (p *Provider) Complete(ctx context.Context, req *xorllm.Request) (*xorllm.Response, error) {
    // 1. Convert req → anthropic request JSON body
    body := toAnthropicRequest(req)

    // 2. POST to messages endpoint
    httpReq, _ := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/messages", jsonBody(body))
    httpReq.Header.Set("x-api-key", p.apiKey)
    httpReq.Header.Set("anthropic-version", p.version)
    httpReq.Header.Set("content-type", "application/json")

    // 3. Parse response
    httpResp, err := p.httpClient.Do(httpReq)
    if err != nil { return nil, err }
    defer httpResp.Body.Close()

    if httpResp.StatusCode != 200 {
        return nil, parseAnthropicError(httpResp)
    }

    var anthropicResp anthropicResponse
    json.NewDecoder(httpResp.Body).Decode(&anthropicResp)

    // 4. Convert Anthropic response → xor Response
    return fromAnthropicResponse(&anthropicResp), nil
}
```

### 6.3 Partial Stream Implementation

Phase 0 implements a working SSE stream reader:

```go
func (p *Provider) CompleteStream(ctx context.Context, req *xorllm.Request) (<-chan xorllm.StreamEvent, error) {
    ch := make(chan xorllm.StreamEvent, 10)

    // Set stream: true in the request body
    body := toAnthropicRequest(req)
    body.Stream = true

    httpReq, _ := http.NewRequestWithContext(ctx, "POST", p.baseURL+"/messages", jsonBody(body))
    // ... headers ...

    httpResp, err := p.httpClient.Do(httpReq)
    if err != nil { return nil, err }

    go func() {
        defer close(ch)
        defer httpResp.Body.Close()

        scanner := bufio.NewScanner(httpResp.Body)
        for scanner.Scan() {
            line := scanner.Text()
            if !strings.HasPrefix(line, "data: ") {
                continue
            }
            data := strings.TrimPrefix(line, "data: ")
            if data == "[DONE]" {
                ch <- xorllm.StreamEvent{Type: "done"}
                return
            }

            var anthropicEvent anthropicStreamEvent
            json.Unmarshal([]byte(data), &anthropicEvent)
            event := fromAnthropicStreamEvent(anthropicEvent)
            ch <- event
        }

        if err := scanner.Err(); err != nil {
            ch <- xorllm.StreamEvent{Type: "error", Error: err.Error()}
        }
        ch <- xorllm.StreamEvent{Type: "done"}
    }()

    return ch, nil
}
```

### 6.4 Converter — `anthropic/converter.go`

```go
// --- Anthropic API request shapes ---

type anthropicMessage struct {
    Role    string              `json:"role"`
    Content []anthropicContent  `json:"content"`
}

type anthropicContent struct {
    Type  string          `json:"type"`            // "text", "tool_use", "tool_result", "thinking"
    Text  string          `json:"text,omitempty"`
    ID    string          `json:"id,omitempty"`    // tool_use
    Name  string          `json:"name,omitempty"`  // tool_use
    Input json.RawMessage `json:"input,omitempty"` // tool_use

    // tool_result
    ToolUseID string          `json:"tool_use_id,omitempty"`
    Content   json.RawMessage `json:"content,omitempty"`
    IsError   bool            `json:"is_error,omitempty"`

    // thinking
    Thinking  string `json:"thinking,omitempty"`
    Signature string `json:"signature,omitempty"`

    // image source
    Source *anthropicImageSource `json:"source,omitempty"`
}

type anthropicImageSource struct {
    Type      string `json:"type"`      // "base64"
    MediaType string `json:"media_type"`
    Data      string `json:"data"`      // base64-encoded
}

type anthropicThinkingConfig struct {
    Type         string `json:"type"`          // "enabled"
    BudgetTokens int    `json:"budget_tokens"`
}

type anthropicRequest struct {
    Model         string                 `json:"model"`
    Messages      []anthropicMessage     `json:"messages"`
    System        string                 `json:"system,omitempty"`
    Tools         []anthropicTool        `json:"tools,omitempty"`
    MaxTokens     int                    `json:"max_tokens"`
    Temperature   *float64               `json:"temperature,omitempty"`
    Thinking      *anthropicThinkingConfig `json:"thinking,omitempty"`
    Stream        bool                   `json:"stream,omitempty"`
}

type anthropicTool struct {
    Name        string          `json:"name"`
    Description string          `json:"description"`
    InputSchema json.RawMessage `json:"input_schema"`
}

type anthropicResponse struct {
    ID         string             `json:"id"`
    Type       string             `json:"type"`
    Role       string             `json:"role"`
    Content    []anthropicContent `json:"content"`
    Model      string             `json:"model"`
    StopReason string             `json:"stop_reason"`
    Usage      anthropicUsage     `json:"usage"`
}

type anthropicUsage struct {
    InputTokens         int `json:"input_tokens"`
    OutputTokens        int `json:"output_tokens"`
    CacheReadInputTokens  int `json:"cache_read_input_tokens,omitempty"`
    CacheCreationInputTokens int `json:"cache_creation_input_tokens,omitempty"`
}

type anthropicStreamEvent struct {
    Type  string           `json:"type"` // "message_start", "content_block_start", "content_block_delta", "content_block_stop", "message_delta", "message_stop", "ping", "error"
    Index int              `json:"index,omitempty"`
    Delta *anthropicDelta  `json:"delta,omitempty"`
    ContentBlock *anthropicContent `json:"content_block,omitempty"`
    Message *anthropicResponse `json:"message,omitempty"`
    Error *anthropicErrorResponse `json:"error,omitempty"`
}

type anthropicDelta struct {
    Type      string `json:"type,omitempty"`      // "text_delta", "thinking_delta"
    Text      string `json:"text,omitempty"`
    Thinking  string `json:"thinking,omitempty"`
    Signature string `json:"signature,omitempty"`
    StopReason string `json:"stop_reason,omitempty"`
}

// Converter functions:

func toAnthropicRequest(req *xorllm.Request) *anthropicRequest { ... }

func toAnthropicMessages(messages []xorllm.Message) []anthropicMessage { ... }

func toAnthropicContent(blocks []xorllm.ContentBlock) []anthropicContent { ... }

func fromAnthropicResponse(resp *anthropicResponse) *xorllm.Response { ... }

func fromAnthropicContent(blocks []anthropicContent) []xorllm.ContentBlock { ... }

func fromAnthropicStreamEvent(event anthropicStreamEvent) xorllm.StreamEvent { ... }

func parseAnthropicError(resp *http.Response) error { ... }
```

## 7. Mock Provider — `mock/provider.go`

### 7.1 MockProvider

```go
// Provider is a configurable mock for testing.
// It implements xorllm.Provider and supports response patterns.
type Provider struct {
    name       string
    models     []xorllm.Model
    respond    RespondFunc // overridable response function
    streamFunc StreamFunc  // overridable stream function
}

// RespondFunc generates a response for a given request.
type RespondFunc func(req *xorllm.Request) (*xorllm.Response, error)

// StreamFunc generates stream events for a given request.
type StreamFunc func(req *xorllm.Request) []xorllm.StreamEvent

type Option func(*Provider)

func NewProvider(opts ...Option) *Provider

func (p *Provider) Name() string
func (p *Provider) Complete(ctx context.Context, req *xorllm.Request) (*xorllm.Response, error)
func (p *Provider) CompleteStream(ctx context.Context, req *xorllm.Request) (<-chan xorllm.StreamEvent, error)
func (p *Provider) Models() ([]xorllm.Model, error)

// --- Response pattern constructors ---

// WithEcho returns a provider that echoes the last user message as the response.
func WithEcho() Option

// WithFixedResponse returns a provider that always returns the given text.
func WithFixedResponse(text string) Option

// WithJSONResponse returns a provider that responds with the given JSON-serializable value.
// Useful for testing tool call parsing.
func WithJSONResponse(v any) Option

// WithToolCall returns a provider that issues a single tool call in response.
func WithToolCall(name string, input json.RawMessage) Option

// WithToolCalls returns a provider that issues multiple tool calls.
func WithToolCalls(calls []ToolCallDef) Option

// WithError returns a provider that always returns the given error.
func WithError(err error) Option

// WithRespondFunc sets an arbitrary response function.
func WithRespondFunc(fn RespondFunc) Option

// WithStreamEvents returns a provider that emits the given stream events.
func WithStreamEvents(events []xorllm.StreamEvent) Option

// ToolCallDef describes a tool call for mock configuration.
type ToolCallDef struct {
    Name  string
    Input json.RawMessage
}
```

### 7.2 Usage Examples

```go
// Echo provider for integration tests
mockProvider := mock.NewProvider(mock.WithEcho())
resp, _ := mockProvider.Complete(ctx, &xorllm.Request{
    Messages: []xorllm.Message{xorllm.NewUserMessage("hello")},
})
fmt.Println(resp.Content[0].Text) // "hello"

// Tool call provider for tool loop tests
mockProvider := mock.NewProvider(mock.WithToolCall("read_file", json.RawMessage(`{"path":"main.go"}`)))

// Error provider for error path tests
mockProvider := mock.NewProvider(mock.WithError(errors.New("rate limited")))
_, err := mockProvider.Complete(ctx, someRequest)
assert.Error(t, err)

// Full streaming mock
mockProvider := mock.NewProvider(mock.WithStreamEvents([]xorllm.StreamEvent{
    {Type: "text", Content: xorllm.NewTextBlock("Hello")},
    {Type: "text", Content: xorllm.NewTextBlock(" world")},
    {Type: "done", Usage: xorllm.Usage{InputTokens: 10, OutputTokens: 2}},
}))
ch, _ := mockProvider.CompleteStream(ctx, someRequest)
for event := range ch { ... }
```

## 8. Token Counter (Optional) — `token/counter.go`

```go
// Counter provides a rough token estimation by counting bytes and dividing.
// This is NOT a tokenizer — it's a fast approximation for context window tracking.
// Accurate counters require provider-specific tokenizers (e.g. anthropic-tokenizer).
type Counter struct{}

func NewCounter() *Counter

// Count estimates the number of tokens in a text string.
// Uses the formula: ceil(len(text) / 4) for English-biased approximation.
// For more accurate counts, implement a provider-specific tokenizer.
func (c *Counter) Count(text string) int

// CountMessages estimates tokens for a full message list.
func (c *Counter) CountMessages(messages []xorllm.Message) int

// CountRequest estimates tokens for an entire request (messages + system + tools).
func (c *Counter) CountRequest(req *xorllm.Request) int
```

## 9. Testing Strategy

### 9.1 Unit Tests (`xor-llm/types_test.go`)

```go
func TestContentBlockConstruction(t *testing.T)
func TestContentBlockTypeMethods(t *testing.T)
func TestMessageConstructors(t *testing.T)
func TestRequestResponseSerialization(t *testing.T)
```

### 9.2 Provider Interface Tests (`xor-llm/provider_test.go`)

```go
func TestProviderInterfaceCompile(t *testing.T) // Verify MockProvider implements Provider
func TestProviderRegistry(t *testing.T)
func TestProviderFactoryCreate(t *testing.T)
```

### 9.3 Mock Provider Tests (`xor-llm/mock/provider_test.go`)

```go
func TestMockEchoResponse(t *testing.T)
func TestMockFixedResponse(t *testing.T)
func TestMockToolCallResponse(t *testing.T)
func TestMockErrorResponse(t *testing.T)
func TestMockStreaming(t *testing.T)
func TestMockStreamCancellation(t *testing.T)
```

### 9.4 Thinking Tests (`xor-llm/thinking_test.go`)

```go
func TestThinkingLevelValues(t *testing.T)
func TestDefaultBudgets(t *testing.T)
func TestGetBudgetWithFallback(t *testing.T)
func TestNewThinkingConfig(t *testing.T)
```

### 9.5 Model Tests (`xor-llm/model_registry_test.go`)

```go
func TestModelRegistryRegisterAndGet(t *testing.T)
func TestModelRegistryFind(t *testing.T)
func TestModelRegistryResolveShorthand(t *testing.T)
func TestDefaultModelsRegistered(t *testing.T)
```

### 9.6 Anthropic Converter Tests (`xor-llm/anthropic/converter_test.go`)

```go
func TestToAnthropicRequest(t *testing.T)
func TestFromAnthropicResponse(t *testing.T)
func TestRoundTrip(t *testing.T) // xor → anthropic → xor
func TestToAnthropicThinking(t *testing.T)
```

## 10. Error Handling

```go
// xorllm errors are typed for retry and diagnostics.

// ErrProviderNotFound is returned when a provider is not registered.
var ErrProviderNotFound = errors.New("provider not found")

// ErrModelNotFound is returned when a model is not found in the registry.
var ErrModelNotFound = errors.New("model not found")

// ErrProvider is a base type for provider-specific errors.
type ErrProvider struct {
    Provider    string
    StatusCode  int
    Body        string
    IsRetryable bool
}

func (e *ErrProvider) Error() string
func (e *ErrProvider) Unwrap() error // returns ErrProviderFailure
```

## 11. File-by-File Implementation Order

Suggested implementation sequence (each file is testable independently):

| # | File | Depends On | Test File | Est. |
|---|------|-----------|-----------|------|
| 1 | `types.go` | — | `types_test.go` | Small |
| 2 | `thinking.go` | — | `thinking_test.go` | Small |
| 3 | `model.go` | — | — | Small |
| 4 | `model_registry.go` | `model.go` | `model_registry_test.go` | Small |
| 5 | `provider.go` | `types.go` | — | Small |
| 6 | `mock/provider.go` | `provider.go`, `types.go` | `mock/provider_test.go` | Medium |
| 7 | `anthropic/converter.go` | `types.go`, `thinking.go` | `anthropic/converter_test.go` | Medium |
| 8 | `anthropic/provider.go` | `converter.go`, `provider.go` | — | Medium |
| 9 | `token/counter.go` | — | `token/counter_test.go` | Small |
| — | `go.work` + `go.mod` | — | — | Trivial |

**Total estimated: 4-6 focused coding sessions.**

## 12. Key Architectural Decisions

| Decision | Choice | Rationale |
|----------|--------|-----------|
| ContentBlock representation | Flat tagged struct | Simpler serialize/deserialize vs interface hierarchy; can refactor later |
| Module path | `xor-llm` (local) | go.work resolves locally; no remote fetch needed in Phase 0 |
| Provider lifecycle | Registry → Factory → Provider | Config-driven instantiation; eager registration, lazy creation |
| Streaming return type | `<-chan StreamEvent` | Idiomatic Go; context cancellation for teardown |
| Thinking budget | Per-provider maps + DefaultBudget fallback | Each provider has different constraints; sensible defaults |
| Anthropic HTTP | stdlib `net/http` only | Zero dependencies; explicit, debuggable |
| Temperature type | `*float64` (pointer) | Distinguishes "unset" from "zero" |
| Built-in models | `RegisterDefaultModels()` | Bundled definitions; override via config in later phases |

## 13. References

- [[xor-llm-provider-system]]
- [[xor-llm-message-types]]
- [[xor-llm-model-system]]
- [[xor-llm-thinking]]
- [[xor-llm]]
- [[xor-snowball-phases]] §Phase 1
- [[pi-feature-spec]] §5, §6
