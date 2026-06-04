# Adding LLM Providers to Xor

## Overview

How to implement new LLM providers in the xor-llm module. This skill covers the provider interface, best practices, directory structure, and testing patterns for adding support for any LLM API.

## Provider Interface

The `Provider` interface in `xor-llm/provider.go` requires:

```go
type Provider interface {
    Name() string
    Complete(ctx context.Context, req *Request) (*Response, error)
    CompleteStream(ctx context.Context, req *Request) (<-chan StreamEvent, error)
    Models(ctx context.Context) ([]Model, error)
}
```

Implement these four methods on a struct in the provider's package. The `Request` type carries messages, tools, model name, temperature, max tokens, and streaming flags. `Response` carries the completion result, usage stats, and the model used.

## Best Practices

### 1. NO Hardcoded Model Definitions

**Models should ALWAYS be fetched from the provider API endpoint, not hardcoded.** Hardcoded model lists go stale the moment the provider adds, deprecates, or renames a model. Users miss out on new capabilities until they update xor.

- Fetch from `GET /v1/models` (or equivalent) at runtime.
- Cache the result with a TTL (e.g., 5 minutes) to avoid repeated API calls on every request.
- Use `sync.RWMutex` or `sync.Map` for cache — see the thread safety section below.
- Return cached models from `Models(ctx)`; refresh the cache on read if expired.
- **Example**: OpenCode Go provider fetches from `GET /v1/models` and caches for 5 minutes.

### 2. Raw HTTP Only — No SDKs

**All providers must use raw `net/http` with `encoding/json`.** Do not import provider-specific Go SDKs.

SDKs introduce:
- **cgo dependencies** — break cross-compilation and increase build complexity.
- **Version conflicts** — two SDKs may pull incompatible transitive dependencies.
- **Binary bloat** — each SDK adds substantial weight to the final binary.
- **Abstraction leakage** — SDK bugs or unexpected behavior is harder to debug than raw HTTP.

Use Go's standard library:
- `http.Client` (with reasonable timeouts — default 30s for non-streaming, no timeout for streaming).
- `encoding/json` for marshal/unmarshal.
- `io` and `bufio` for streaming response bodies.

### 3. Thread Safety

All provider methods must be safe for concurrent use. xor may call `Complete`, `CompleteStream`, and `Models` from different goroutines simultaneously.

- Use `sync.RWMutex` for cached data (model lists, token counts, auth tokens).
- Use `sync.Once` for lazy initialization that must run exactly once.
- Do **not** use global state — each provider instance should carry its own mutex and cache.
- Document thread-safety guarantees in the provider's package doc comment.

```go
type Provider struct {
    mu       sync.RWMutex
    models   []Model
    modelsAt time.Time
    client   *http.Client
    apiKey   string
}
```

### 4. API Key Handling

Keys are sensitive credentials. Handle them with care:

- **Read from environment variables first.** Use the provider's standard env var (e.g., `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`).
- **Fallback**: `XOR_<PROVIDER>_KEY` convention (uppercase, provider name normalized).
- **Never log or expose keys** in error messages. If a request fails due to auth, say "authentication failed" — not "API key `sk-...` was rejected".
- **Trim whitespace** from env var values.
- **Document** the required env var name in the provider package README.
- Use a dedicated `env.go` file for key resolution logic.

```go
const EnvVar = "OPENAI_API_KEY"
const XorEnvVar = "XOR_OPENAI_KEY"

func apiKey() string {
    if key := os.Getenv(EnvVar); key != "" {
        return strings.TrimSpace(key)
    }
    return strings.TrimSpace(os.Getenv(XorEnvVar))
}
```

### 5. Streaming

Support SSE (Server-Sent Events) streaming via `CompleteStream`.

- **Channel lifecycle**: The returned channel must be closed when streaming is complete (either clean finish or error).
- **Context cancellation**: `Context.Done()` must stop streaming immediately — close the channel and return. Always `select` on both the context and the response reader.
- **SSE format**: Follow the same SSE event format used by the provider. Parse `data: {...}` lines, handle `data: [DONE]` signals, propagate `event:` type lines when present.
- **Buffering**: Use `bufio.Scanner` or `bufio.Reader` for reading the streaming body. Avoid reading the entire response into memory.
- **Error on stream**: Send an error event on the channel, then close the channel. Do not leave the channel hanging.

```go
func (p *Provider) CompleteStream(ctx context.Context, req *Request) (<-chan StreamEvent, error) {
    ch := make(chan StreamEvent)
    go func() {
        defer close(ch)
        // ... SSE parsing loop with select on ctx.Done()
    }()
    return ch, nil
}
```

### 6. Error Handling

Use structured errors for consistency across providers.

- Define `ErrProvider` as a base sentinel or use a provider-specific error type with fields for status code, retryable flag, and underlying cause.
- **Retryable status codes**: `>= 500` and `429` (rate limited). Return a retryable error with suggested backoff if the response includes a `Retry-After` header.
- **Non-retryable**: `400`, `401`, `403`, `404`. Return immediately with a clear message.
- **Wrap provider-specific errors** with context: "anthropic: rate limited (retry after 30s)".
- Use Go's `errors` package or `fmt.Errorf("provider: %w", err)` for wrapping.

```go
type Error struct {
    Provider  string
    Status    int
    Message   string
    Retryable bool
}

func (e *Error) Error() string {
    return fmt.Sprintf("%s: %s", e.Provider, e.Message)
}
```

### 7. Type Converting

Create a `converter.go` file for each provider that handles all type mapping. Keeping conversion logic separate from transport logic makes both easier to test and maintain.

**Convert**:
- `xorllm.Request` types → Provider API JSON request body.
- Provider API JSON response → `xorllm.Response`.
- Provider SSE events → `xorllm.StreamEvent`.
- Provider model objects → `xorllm.Model`.

Keep converters as pure functions with no side effects — they take input, return output, and are trivially testable.

### 8. OpenAI-Compatible Providers

Many providers use OpenAI's API format. This makes implementation faster and more consistent.

**Common OpenAI-compatible format**:
- `POST /v1/chat/completions` for completions.
- `GET /v1/models` for model listing.
- SSE stream with `data: {...}` lines, terminated by `data: [DONE]`.
- Tool/function calls in the OpenAI format (`tool_calls` array in delta/choices).
- Bearer token auth via `Authorization: Bearer <key>` header.

**Known OpenAI-compatible providers**:
- OpenCode Go (self-hosted)
- Groq
- Together AI
- OpenRouter
- DeepSeek
- Any OpenAI-proxy / gateway

These providers can share a common converter with minor overrides (e.g., different model ID prefixes, different rate limit headers). Consider extracting shared logic into a base package that providers can compose rather than copy.

### 9. Do Your Research

Before writing any code, research the provider thoroughly. A half-hour of research saves hours of debugging.

**Checklist**:

| Question | Where to look |
|----------|--------------|
| What API format? (OpenAI, Anthropic, custom) | Provider docs, `/v1/chat/completions` vs `/v1/messages` |
| What endpoints are available? | API reference page |
| Does it support streaming? What SSE format? | Streaming docs, try a curl first |
| Does it support tools/function calling? | Chat completions docs, tool_choice parameter |
| Auth mechanism? | Bearer token, x-api-key header, custom scheme |
| Rate limits? Error status codes? | Rate limit docs, community reports |
| Model list endpoint? | `/v1/models` or equivalent |

**Do a web search** for the provider's official docs, GitHub repositories (official SDKs reveal API shape), and community experience (common issues, gotchas, workarounds).

### 10. Test Plan

Each provider needs three layers of testing.

**Unit tests** (`provider_test.go`):
- Use `httptest.NewServer` to mock the provider API.
- Test `Complete` with valid request → expected response.
- Test `Complete` with auth error → expected error.
- Test `Complete` with rate limit → retryable error.
- Test `CompleteStream` with SSE response → stream events.
- Test `CompleteStream` with context cancellation → immediate close.
- Test `Models` with valid response → model list.
- Test `Models` with cache TTL → cache hit vs cache miss.

**Converter tests** (`converter_test.go`):
- Test request → JSON body round-trip.
- Test JSON response → `xorllm.Response` mapping.
- Test SSE line → `StreamEvent` for each event type.
- Test edge cases: empty content, null fields, unexpected fields.

**Integration test notes**:
- Mark integration tests with a build tag (e.g., `//go:build integration`).
- Require a real API key via env var; skip with `t.Skip("set XOR_<PROVIDER>_KEY to run")`.
- Document the integration test procedure in the provider README.

## Directory Structure

```
xor-llm/<provider-name>/
  provider.go           -- Provider implementation (Complete, CompleteStream, Models, Name)
  converter.go          -- Type conversion (request/response/SSE mapping)
  env.go                -- API key resolution, env var constants
  provider_test.go      -- Unit tests with httptest.NewServer
  converter_test.go     -- Converter tests for type mapping
  README.md             -- Env var docs, integration test notes, caveats
```

## References

- [[xor-llm-provider-system]] — Architecture of xor-llm's provider registration and dispatch
- [[xor-llm-message-types]] — Message, ToolCall, and StreamEvent type definitions
- [[xor-impl-foundation]] — Core xor-llm package structure and conventions
