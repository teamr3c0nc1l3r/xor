package main

import (
	"sort"
	"time"
)

// ---------------------------------------------------------------------------
// Config is the top-level configuration for xor.
// It is loaded from multiple sources (defaults → global YAML → local YAML → CLI flags)
// with later sources overriding earlier ones.
// ---------------------------------------------------------------------------

// Config holds all xor-cli configuration.
type Config struct {
	// Provider is the name of the LLM provider to use.
	// Must match a key in the Providers map, or be a built-in provider name.
	Provider string `yaml:"provider"`

	// Model is the LLM model identifier (e.g., "deepseek-v4-flash").
	Model string `yaml:"model"`

	// MaxTokens is the default maximum tokens for LLM completions.
	MaxTokens int `yaml:"maxTokens"`

	// Session configures session persistence.
	Session SessionConfig `yaml:"session"`

	// Agent configures the agent loop defaults.
	Agent AgentConfig `yaml:"agent"`

	// Providers is a map of provider name → provider-specific configuration.
	// The key selected by Config.Provider is used at startup.
	Providers map[string]ProviderConfig `yaml:"providers"`

	// Verbose enables detailed logging.
	Verbose bool `yaml:"verbose"`
}

// SessionConfig controls session persistence.
type SessionConfig struct {
	// Dir is the directory for storing session files.
	Dir string `yaml:"dir"`

	// AutoSave enables automatic session saving after each interaction.
	AutoSave bool `yaml:"autoSave"`
}

// AgentConfig controls agent loop defaults.
type AgentConfig struct {
	// MaxTokens is the maximum tokens per LLM call.
	MaxTokens int `yaml:"maxTokens"`

	// Temperature controls output randomness (0.0 = deterministic).
	Temperature float64 `yaml:"temperature"`

	// SystemPrompt overrides the default system prompt.
	SystemPrompt string `yaml:"systemPrompt"`

	// Thinking selects extended thinking depth: "none" (default),
	// "low", "medium", or "high". Empty string is treated as "none".
	Thinking string `yaml:"thinking"`

	// MaxToolIterations limits the tool-use loop to prevent infinite runs.
	MaxToolIterations int `yaml:"maxToolIterations"`
}

// ProviderConfig holds connection details for an LLM provider.
type ProviderConfig struct {
	// BaseURL overrides the default API endpoint for this provider.
	BaseURL string `yaml:"baseUrl"`

	// APIKey is the authentication key.
	// If empty, the provider falls back to environment variables.
	APIKey string `yaml:"apiKey"`

	// APIType indicates the API compatibility style (e.g., "openai", "anthropic").
	APIType string `yaml:"apiType"`

	// Options carries provider-specific configuration.
	Options map[string]any `yaml:"options"`
}

// DefaultConfig returns the embedded default configuration.
// It is a convenience wrapper around DefaultConfigFromEmbed that panics
// on error, suitable for tests and simple use.
func DefaultConfig() Config {
	cfg, err := DefaultConfigFromEmbed()
	if err != nil {
		panic("xor: embedded default config corrupt: " + err.Error())
	}
	return cfg
}

// ---------------------------------------------------------------------------
// ConfigFunc is a functional option for modifying Config after loading.
// Use with Configure() for composable modifications.
// ---------------------------------------------------------------------------

// ConfigFunc is a functional option applied to a Config.
type ConfigFunc func(*Config)

// Configure applies one or more ConfigFunc options to a Config.
func (c *Config) Configure(opts ...ConfigFunc) {
	for _, opt := range opts {
		opt(c)
	}
}

// WithProvider sets the provider name.
func WithProvider(name string) ConfigFunc {
	return func(c *Config) { c.Provider = name }
}

// WithModel sets the model identifier.
func WithModel(model string) ConfigFunc {
	return func(c *Config) { c.Model = model }
}

// WithVerbose enables or disables verbose logging.
func WithVerbose(v bool) ConfigFunc {
	return func(c *Config) { c.Verbose = v }
}

// WithMaxTokens sets the default max tokens.
func WithMaxTokens(n int) ConfigFunc {
	return func(c *Config) { c.MaxTokens = n }
}

// ProviderActiveConfig returns the ProviderConfig for the currently
// selected provider. Returns nil if the provider is not found in the map.
func (c *Config) ProviderActiveConfig() *ProviderConfig {
	if c.Providers == nil {
		return nil
	}
	pc, ok := c.Providers[c.Provider]
	if !ok {
		return nil
	}
	return &pc
}

// ProviderNames returns the sorted list of configured provider names.
func (c *Config) ProviderNames() []string {
	names := make([]string, 0, len(c.Providers))
	for name := range c.Providers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// ---------------------------------------------------------------------------
// Duration constants
// ---------------------------------------------------------------------------

const (
	// DefaultHTTPTimeout is the default HTTP client timeout.
	DefaultHTTPTimeout = 120 * time.Second

	// DefaultModelCacheTTL is how long model lists are cached.
	DefaultModelCacheTTL = 5 * time.Minute
)
