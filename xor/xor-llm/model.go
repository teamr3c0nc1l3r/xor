package xorllm

// Model describes an LLM model available through a provider.
type Model struct {
	// ID is the model identifier used in requests (e.g., "claude-sonnet-4-20250514").
	ID string `json:"id"`
	// Provider is the name of the provider that serves this model.
	Provider string `json:"provider"`
	// DisplayName is a human-readable name (optional).
	DisplayName string `json:"display_name,omitempty"`
	// Description provides additional context about the model.
	Description string `json:"description,omitempty"`
	// MaxTokens is the maximum output token limit for this model.
	MaxTokens int `json:"max_tokens"`
	// SupportsThinking indicates whether this model supports extended thinking.
	SupportsThinking bool `json:"supports_thinking"`
	// SupportsStreaming indicates whether this model supports streaming.
	SupportsStreaming bool `json:"supports_streaming"`
	// SupportsTools indicates whether this model supports tool/function calling.
	SupportsTools bool `json:"supports_tools"`
}

// ModelRegistry is the interface for managing known models with thread-safe
// registration and lookup.
type ModelRegistry interface {
	// Register adds one or more models to the registry.
	// Returns an error if any model ID conflicts with an existing entry.
	Register(models ...Model) error

	// Get returns a model by its full ID. The bool is false if not found.
	Get(id string) (*Model, bool)

	// Find returns all models matching the predicate function.
	Find(predicate func(Model) bool) ([]Model, error)

	// List returns all registered models.
	List() []Model

	// ListByProvider returns models filtered by provider name.
	ListByProvider(provider string) []Model
}
