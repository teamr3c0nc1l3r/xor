---
type: concept
status: draft
created: 2026-05-29
layer: llm
parent: caloric-llm
---

# caloric-llm: Provider System

**Layer:** [[caloric-llm]] (LLM Library)
**Source:** [[pi-feature-spec]] §5 — Provider System

The provider system abstracts multiple LLM backends behind a unified interface. Caloric's implementation starts with Anthropic (primary) and adds OpenAI and Google.

## Interfaces

```go
type Provider interface {
    Name() string
    Complete(ctx context.Context, req *Request) (*Response, error)
    CompleteStream(ctx context.Context, req *Request) (<-chan StreamEvent, error)
    Models() ([]Model, error)
}
```

## Provider Registry

```go
type Registry struct { ... }
func NewRegistry() *Registry
func (r *Registry) Register(p Provider) error
func (r *Registry) Get(name string) (Provider, error)
func (r *Registry) Providers() map[string]Provider
func (r *Registry) ListModels() ([]Model, error)
```

## Auth

| Method | Priority | Notes |
|--------|----------|-------|
| API key (env var or config) | Must-have | ANTHROPIC_API_KEY, OPENAI_API_KEY, etc. |
| Auth file (~/.caloric/auth.json) | Should-have | For persisted keys |
| OAuth | Nice-to-have | For subscription providers |

## Launch Providers

| Provider | Priority | API Type | Notes |
|----------|----------|----------|-------|
| Anthropic | Must-have | anthropic-messages | Primary provider |
| OpenAI | Should-have | openai-responses | Secondary |
| Google Gemini | Nice-to-have | google-generative-ai | |
| OpenRouter | Nice-to-have | openai-completions | |
| Custom (config) | Should-have | config-driven | baseUrl + api + models |

## Provider Configuration (config)

```yaml
providers:
  anthropic:
    apiKey: "${ANTHROPIC_API_KEY}"
    api: anthropic-messages
  openai:
    apiKey: "${OPENAI_API_KEY}"
    api: openai-responses
  custom-proxy:
    baseUrl: "https://proxy.example.com/v1"
    apiKey: "${MY_KEY}"
    api: anthropic-messages
```

## References

- [[pi-feature-spec]] §5
- [[caloric-llm-model-system]]
- [[caloric-llm-message-types]]
- [[caloric]]
