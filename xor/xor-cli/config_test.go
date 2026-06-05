package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Provider != "opencode-go" {
		t.Errorf("expected provider opencode-go, got %q", cfg.Provider)
	}
	if cfg.Model != "deepseek-v4-flash" {
		t.Errorf("expected model deepseek-v4-flash, got %q", cfg.Model)
	}
	if cfg.MaxTokens != 16384 {
		t.Errorf("expected maxTokens 16384, got %d", cfg.MaxTokens)
	}
	if cfg.Session.Dir != "~/.xor/sessions" {
		t.Errorf("expected session dir ~/.xor/sessions, got %q", cfg.Session.Dir)
	}
	if !cfg.Session.AutoSave {
		t.Error("expected autoSave true")
	}
	if cfg.Agent.Temperature != 0 {
		t.Errorf("expected temperature 0, got %f", cfg.Agent.Temperature)
	}
}

func TestExpandEnv(t *testing.T) {
	os.Setenv("XOR_TEST_VAR", "hello")
	defer os.Unsetenv("XOR_TEST_VAR")

	tests := []struct {
		input    string
		expected string
	}{
		{"${XOR_TEST_VAR}", "hello"},
		{"prefix-${XOR_TEST_VAR}-suffix", "prefix-hello-suffix"},
		{"no-variable", "no-variable"},
	}
	for _, tt := range tests {
		result := ExpandEnv(tt.input)
		if result != tt.expected {
			t.Errorf("ExpandEnv(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestExpandTilde(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		input    string
		expected string
	}{
		{"~/foo", home + "/foo"},
		{"~/" + "subdir", home + "/subdir"},
		{"/absolute/path", "/absolute/path"},
		{"relative/path", "relative/path"},
		{"", ""},
	}
	for _, tt := range tests {
		result := ExpandTilde(tt.input)
		if result != tt.expected {
			t.Errorf("ExpandTilde(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestLoadConfigDefaultsOnly(t *testing.T) {
	// Load with no flags — should get defaults only.
	flags := CLIFlags{}
	cfg, err := LoadConfig(flags)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	if cfg.Provider != "opencode-go" {
		t.Errorf("expected default provider opencode-go, got %q", cfg.Provider)
	}
	if cfg.Model != "deepseek-v4-flash" {
		t.Errorf("expected default model deepseek-v4-flash, got %q", cfg.Model)
	}
}

func TestLoadConfigWithCLIOverrides(t *testing.T) {
	flags := CLIFlags{
		Model:          "claude-opus-4",
		Provider:       "anthropic",
		MaxTokens:      32000,
		MaxTokensSet:   true,
		Temperature:    0.7,
		TemperatureSet: true,
		Verbose:        true,
	}

	cfg, err := LoadConfig(flags)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	if cfg.Provider != "anthropic" {
		t.Errorf("expected provider anthropic, got %q", cfg.Provider)
	}
	if cfg.Model != "claude-opus-4" {
		t.Errorf("expected model claude-opus-4, got %q", cfg.Model)
	}
	if cfg.MaxTokens != 32000 {
		t.Errorf("expected maxTokens 32000, got %d", cfg.MaxTokens)
	}
	if cfg.Agent.Temperature != 0.7 {
		t.Errorf("expected temperature 0.7, got %f", cfg.Agent.Temperature)
	}
	if !cfg.Verbose {
		t.Error("expected verbose true")
	}
}

func TestProviderActiveConfig(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Providers["test-provider"] = ProviderConfig{
		BaseURL: "https://test.api/v1",
		APIKey:  "test-key-123",
		APIType: "openai",
	}
	cfg.Provider = "test-provider"

	pc := cfg.ProviderActiveConfig()
	if pc == nil {
		t.Fatal("expected non-nil provider config")
	}
	if pc.APIKey != "test-key-123" {
		t.Errorf("expected API key test-key-123, got %q", pc.APIKey)
	}
	if pc.BaseURL != "https://test.api/v1" {
		t.Errorf("expected BaseURL https://test.api/v1, got %q", pc.BaseURL)
	}

	// Unknown provider returns nil.
	cfg.Provider = "nonexistent"
	if pc := cfg.ProviderActiveConfig(); pc != nil {
		t.Error("expected nil provider config for unknown provider")
	}
}

func TestResolvePath(t *testing.T) {
	home, _ := os.UserHomeDir()

	// Tilde expansion.
	result := ResolvePath("~/test")
	expected := filepath.Join(home, "test")
	if result != expected {
		t.Errorf("ResolvePath(~/) = %q, want %q", result, expected)
	}

	// Absolute path passes through.
	result = ResolvePath("/tmp/test")
	if result != "/tmp/test" {
		t.Errorf("ResolvePath(/tmp/test) = %q, want /tmp/test", result)
	}
}

func TestDefaultConfigFromEmbed(t *testing.T) {
	cfg, err := DefaultConfigFromEmbed()
	if err != nil {
		t.Fatalf("DefaultConfigFromEmbed: %v", err)
	}

	if cfg.Provider != "opencode-go" {
		t.Errorf("expected provider opencode-go, got %q", cfg.Provider)
	}
	if cfg.Model != "deepseek-v4-flash" {
		t.Errorf("expected model deepseek-v4-flash, got %q", cfg.Model)
	}
	if cfg.MaxTokens != 16384 {
		t.Errorf("expected maxTokens 16384, got %d", cfg.MaxTokens)
	}
	if cfg.Session.Dir != "~/.xor/sessions" {
		t.Errorf("expected session dir, got %q", cfg.Session.Dir)
	}
	if !cfg.Session.AutoSave {
		t.Error("expected autoSave true")
	}
	if cfg.Agent.MaxToolIterations != 25 {
		t.Errorf("expected maxToolIterations 25, got %d", cfg.Agent.MaxToolIterations)
	}
	if cfg.Providers == nil {
		t.Fatal("expected non-nil Providers map")
	}
	pc, ok := cfg.Providers["opencode-go"]
	if !ok {
		t.Fatal("expected opencode-go provider in embed")
	}
	if pc.BaseURL != "https://opencode.ai/zen/go/v1" {
		t.Errorf("expected baseUrl, got %q", pc.BaseURL)
	}
	if pc.APIType != "openai" {
		t.Errorf("expected apiType openai, got %q", pc.APIType)
	}
}

func TestProviderNamesSorted(t *testing.T) {
	cfg := DefaultConfig()
	// Add some providers in insertion order that isn't alphabetical.
	cfg.Providers["zephyr"] = ProviderConfig{BaseURL: "https://zephyr.test"}
	cfg.Providers["alpha"] = ProviderConfig{BaseURL: "https://alpha.test"}
	cfg.Providers["beta"] = ProviderConfig{BaseURL: "https://beta.test"}

	names := cfg.ProviderNames()
	if len(names) != 4 {
		t.Fatalf("expected 4 provider names, got %d", len(names))
	}
	// Must be sorted: alpha, beta, opencode-go, zephyr
	expected := []string{"alpha", "beta", "opencode-go", "zephyr"}
	for i, name := range names {
		if name != expected[i] {
			t.Errorf("ProviderNames[%d] = %q, want %q", i, name, expected[i])
		}
	}
}

func BenchmarkDefaultConfig(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = DefaultConfig()
	}
}

func BenchmarkExpandEnv(b *testing.B) {
	os.Setenv("XOR_BENCH_VAR", "benchmark-value")
	defer os.Unsetenv("XOR_BENCH_VAR")

	input := "prefix-${XOR_BENCH_VAR}-suffix-end"
	for i := 0; i < b.N; i++ {
		_ = ExpandEnv(input)
	}
}
