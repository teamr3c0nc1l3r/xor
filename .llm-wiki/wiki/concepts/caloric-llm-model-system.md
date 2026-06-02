---
type: concept
status: draft
created: 2026-05-29
layer: llm
parent: caloric-llm
---

# caloric-llm: Model System

**Layer:** [[caloric-llm]] (LLM Library)
**Source:** [[pi-feature-spec]] §5 — Model Configuration

Models describe available LLM endpoints with metadata for capabilities, cost, and context limits.

## Model Type

```go
type Model struct {
    ID               string
    Name             string
    Provider         string
    BaseURL          string
    APIType          string           // "anthropic-messages", "openai-responses", etc.
    Reasoning        bool             // Supports extended thinking
    ThinkingLevelMap map[string]any   // Maps Caloric levels to provider values
    Input            []string         // "text", "image"
    ContextWindow    int
    MaxTokens        int
    Cost             Cost
}

type Cost struct {
    Input     float64 // per 1M tokens
    Output    float64
    CacheRead float64
    CacheWrite float64
}
```

## Model Registry

```go
type ModelRegistry struct { ... }
func NewModelRegistry() *ModelRegistry
func (r *ModelRegistry) Register(model Model) error
func (r *ModelRegistry) Find(provider, id string) (*Model, error)
func (r *ModelRegistry) List() []Model
func (r *ModelRegistry) ListByProvider(provider string) []Model
func (r *ModelRegistry) Resolve(pattern string) (*Model, error) // supports "provider/id"
```

## Model Config

```yaml
models:
  enabled:                          # For cycling
    - "anthropic/*"
    - "openai/gpt-*"
  overrides:
    anthropic/claude-sonnet-4:
      maxTokens: 32768
```

## Built-in Models

Maintain a bundled list matching Pi's model definitions, updated per release. Start with:
- Anthropic: claude-sonnet-4, claude-haiku-4, claude-opus-4
- OpenAI: gpt-5, gpt-5-mini

## References

- [[pi-feature-spec]] §5
- [[caloric-llm-provider-system]]
- [[caloric-llm-thinking]]
