package xorllm

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// ---------------------------------------------------------------------------
// Sentinel errors
// ---------------------------------------------------------------------------

// ErrProviderFailure is the sentinel error returned when a provider encounters
// an unrecoverable failure. Use errors.Is(err, ErrProviderFailure) to check.
// Wrap provider-specific details in ErrProvider for richer diagnostics.
var ErrProviderFailure = errors.New("provider failure")

// ErrProvider is a structured error type for provider API failures.
// It implements unwrapping to ErrProviderFailure for errors.Is compatibility.
type ErrProvider struct {
	// Provider is the name of the provider that returned the error.
	Provider string
	// StatusCode is the HTTP status code (0 for non-HTTP errors).
	StatusCode int
	// Body is the response body excerpt, if available.
	Body string
	// IsRetryable indicates whether the operation can be retried.
	IsRetryable bool
	// err is the optional wrapped cause.
	err error
}

func (e *ErrProvider) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("%s: status %d: %s", e.Provider, e.StatusCode, e.Body)
	}
	if e.err != nil {
		return fmt.Sprintf("%s: %v", e.Provider, e.err)
	}
	return fmt.Sprintf("%s: failure", e.Provider)
}

func (e *ErrProvider) Unwrap() error {
	if e.err != nil {
		return e.err
	}
	return ErrProviderFailure
}

// NewErrProvider creates an ErrProvider with IsRetryable set based on status code.
// Status codes >= 500 or == 429 are considered retryable.
func NewErrProvider(provider string, statusCode int, body string, cause error) *ErrProvider {
	return &ErrProvider{
		Provider:    provider,
		StatusCode:  statusCode,
		Body:        body,
		IsRetryable: statusCode >= 500 || statusCode == 429,
		err:         cause,
	}
}

// ---------------------------------------------------------------------------
// Provider interface
// ---------------------------------------------------------------------------

// Provider is the core abstraction over an LLM API provider.
// Implementations must be safe for concurrent use after construction.
type Provider interface {
	// Name returns the provider name (e.g., "anthropic", "openai").
	Name() string

	// Complete sends a completion request and returns the full response.
	// The caller is responsible for setting ctx timeouts/deadlines.
	Complete(ctx context.Context, req *Request) (*Response, error)

	// CompleteStream sends a streaming completion request and returns a
	// channel of StreamEvents. The caller must drain the channel.
	// When the context is cancelled, the channel is closed without a "done" event.
	CompleteStream(ctx context.Context, req *Request) (<-chan StreamEvent, error)

	// Models returns the list of models available from this provider.
	// The context can be used for cancellation of the underlying network call.
	Models(ctx context.Context) ([]Model, error)
}

// ---------------------------------------------------------------------------
// Provider configuration
// ---------------------------------------------------------------------------

// ProviderConfig holds configuration for creating a provider instance.
// Supports both YAML and JSON deserialization.
type ProviderConfig struct {
	// APIKey is the authentication key for the provider.
	APIKey string `yaml:"apiKey" json:"apiKey"`
	// BaseURL overrides the default API endpoint.
	BaseURL string `yaml:"baseUrl,omitempty" json:"baseUrl,omitempty"`
	// Options carries provider-specific configuration.
	Options map[string]any `yaml:"options,omitempty" json:"options,omitempty"`
}

// ---------------------------------------------------------------------------
// Provider factory
// ---------------------------------------------------------------------------

// ProviderFactory creates Provider instances from configuration.
type ProviderFactory interface {
	// Name returns the provider name this factory creates.
	Name() string
	// Create instantiates a provider from the given config.
	// The context is预留 for future use (e.g., async key validation).
	Create(ctx context.Context, config ProviderConfig) (Provider, error)
}

// ---------------------------------------------------------------------------
// Provider registry
// ---------------------------------------------------------------------------

// ProviderRegistry manages provider factories and active provider instances
// with thread-safe access.
type ProviderRegistry struct {
	mu        sync.RWMutex
	factories map[string]ProviderFactory
	providers map[string]Provider
	models    ModelRegistry
}

// NewProviderRegistry creates a new registry linked to the given model registry.
func NewProviderRegistry(models ModelRegistry) *ProviderRegistry {
	return &ProviderRegistry{
		factories: make(map[string]ProviderFactory),
		providers: make(map[string]Provider),
		models:    models,
	}
}

// RegisterFactory adds a provider factory to the registry.
// Returns an error if a factory with the same name is already registered.
func (r *ProviderRegistry) RegisterFactory(factory ProviderFactory) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	name := factory.Name()
	if _, exists := r.factories[name]; exists {
		return fmt.Errorf("provider factory %q already registered", name)
	}
	r.factories[name] = factory
	return nil
}

// Create instantiates a provider using a registered factory and creates a
// model-scoped provider entry. The resulting provider is cached.
func (r *ProviderRegistry) Create(ctx context.Context, name string, config ProviderConfig) (Provider, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Return existing instance if already created.
	if p, exists := r.providers[name]; exists {
		return p, nil
	}

	factory, ok := r.factories[name]
	if !ok {
		return nil, fmt.Errorf("unknown provider factory %q", name)
	}

	provider, err := factory.Create(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("create provider %q: %w", name, err)
	}

	r.providers[name] = provider

	// Auto-register models from this provider.
	if r.models != nil {
		models, err := provider.Models(ctx)
		if err == nil && len(models) > 0 {
			for i := range models {
				models[i].Provider = name
			}
			_ = r.models.Register(models...)
		}
	}

	return provider, nil
}

// Get returns a previously created provider instance.
func (r *ProviderRegistry) Get(name string) (Provider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[name]
	return p, ok
}

// Close shuts down all managed providers.
func (r *ProviderRegistry) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	var errs []error
	for name, p := range r.providers {
		if closer, ok := p.(interface{ Close() error }); ok {
			if err := closer.Close(); err != nil {
				errs = append(errs, fmt.Errorf("close %q: %w", name, err))
			}
		}
	}
	clear(r.providers)

	return errors.Join(errs...)
}

// ListProviders returns the names of all managed providers.
func (r *ProviderRegistry) ListProviders() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.providers))
	for name := range r.providers {
		names = append(names, name)
	}
	return names
}

// ListFactories returns the names of all registered factories.
func (r *ProviderRegistry) ListFactories() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.factories))
	for name := range r.factories {
		names = append(names, name)
	}
	return names
}
