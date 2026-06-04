package xorllm

import (
	"context"
	"testing"
)

// testRegistry implements ModelRegistry for testing
type testRegistry struct {
	models []Model
}

func (r *testRegistry) Register(models ...Model) error {
	r.models = append(r.models, models...)
	return nil
}
func (r *testRegistry) Get(id string) (*Model, bool) {
	for _, m := range r.models {
		if m.ID == id {
			return &m, true
		}
	}
	return nil, false
}
func (r *testRegistry) Find(predicate func(Model) bool) ([]Model, error) {
	var result []Model
	for _, m := range r.models {
		if predicate(m) {
			result = append(result, m)
		}
	}
	return result, nil
}
func (r *testRegistry) List() []Model            { return r.models }
func (r *testRegistry) ListByProvider(p string) []Model {
	var result []Model
	for _, m := range r.models {
		if m.Provider == p {
			result = append(result, m)
		}
	}
	return result
}

func TestProviderRegistryRegisterAndCreate(t *testing.T) {
	reg := NewProviderRegistry(&testRegistry{})

	// Register a factory
	err := reg.RegisterFactory(&testFactory{})
	if err != nil {
		t.Fatalf("RegisterFactory failed: %v", err)
	}

	// Duplicate registration should fail
	err = reg.RegisterFactory(&testFactory{})
	if err == nil {
		t.Error("expected error for duplicate registration")
	}

	// List factories
	factories := reg.ListFactories()
	if len(factories) != 1 || factories[0] != "test" {
		t.Errorf("expected [test], got %v", factories)
	}
}

func TestProviderRegistryGetProvider(t *testing.T) {
	reg := NewProviderRegistry(&testRegistry{})
	reg.RegisterFactory(&testFactory{})

	ctx := context.Background()
	provider, err := reg.Create(ctx, "test", ProviderConfig{})
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if provider.Name() != "test" {
		t.Errorf("expected name 'test', got %q", provider.Name())
	}

	// Get existing
	p, ok := reg.Get("test")
	if !ok {
		t.Fatal("expected to find provider 'test'")
	}
	if p.Name() != "test" {
		t.Errorf("expected name 'test', got %q", p.Name())
	}

	// Get non-existent
	_, ok = reg.Get("nonexistent")
	if ok {
		t.Error("expected false for nonexistent provider")
	}

	// List providers
	providers := reg.ListProviders()
	if len(providers) != 1 || providers[0] != "test" {
		t.Errorf("expected [test], got %v", providers)
	}
}

type testFactory struct{}

func (f *testFactory) Name() string { return "test" }
func (f *testFactory) Create(ctx context.Context, config ProviderConfig) (Provider, error) {
	return &testProvider{}, nil
}

type testProvider struct{}

func (p *testProvider) Name() string { return "test" }
func (p *testProvider) Complete(ctx context.Context, req *Request) (*Response, error) {
	return &Response{ID: "test-resp", Content: []ContentBlock{{Type: ContentText, Text: "test"}}}, nil
}
func (p *testProvider) CompleteStream(ctx context.Context, req *Request) (<-chan StreamEvent, error) {
	ch := make(chan StreamEvent, 2)
	ch <- StreamEvent{Type: "content_block_delta", Delta: &ContentBlock{Type: ContentText, Text: "test"}}
	ch <- StreamEvent{Type: "done"}
	close(ch)
	return ch, nil
}
func (p *testProvider) Models(ctx context.Context) ([]Model, error) {
	return []Model{{ID: "test-model", DisplayName: "Test Model", SupportsTools: true}}, nil
}

func TestModelRegistry(t *testing.T) {
	reg := &testRegistry{}

	reg.Register(Model{ID: "claude-sonnet-4", DisplayName: "Claude Sonnet 4", Provider: "anthropic"})
	reg.Register(Model{ID: "gpt-4o", DisplayName: "GPT-4o", Provider: "openai"})

	// Get by ID
	m, ok := reg.Get("claude-sonnet-4")
	if !ok {
		t.Fatal("expected to find model")
	}
	if m.DisplayName != "Claude Sonnet 4" {
		t.Errorf("expected 'Claude Sonnet 4', got %q", m.DisplayName)
	}

	// Get non-existent
	_, ok = reg.Get("nonexistent")
	if ok {
		t.Error("expected false for nonexistent")
	}

	// Find by predicate
	results, err := reg.Find(func(m Model) bool { return m.Provider == "anthropic" })
	if err != nil {
		t.Fatalf("Find failed: %v", err)
	}
	if len(results) != 1 {
		t.Errorf("expected 1 anthropic model, got %d", len(results))
	}

	// List by provider
	openaiModels := reg.ListByProvider("openai")
	if len(openaiModels) != 1 {
		t.Errorf("expected 1 openai model, got %d", len(openaiModels))
	}

	// List all
	all := reg.List()
	if len(all) != 2 {
		t.Errorf("expected 2 models, got %d", len(all))
	}
}

func TestThinkingConfigDefaults(t *testing.T) {
	cfg := NewThinkingConfig(ThinkingMedium)
	if cfg.Level != ThinkingMedium {
		t.Errorf("expected ThinkingMedium, got %s", cfg.Level)
	}
	if cfg.BudgetTokens != 4096 {
		t.Errorf("expected budget 4096, got %d", cfg.BudgetTokens)
	}
}

func TestThinkingConfigCustomBudget(t *testing.T) {
	cfg := NewThinkingConfig(ThinkingHigh, 32000)
	if cfg.BudgetTokens != 32000 {
		t.Errorf("expected budget 32000, got %d", cfg.BudgetTokens)
	}
}

func TestGetBudget(t *testing.T) {
	// Default budget
	b := GetBudget(ThinkingLow, DefaultBudget)
	if b != 1024 {
		t.Errorf("expected 1024, got %d", b)
	}

	// Anthropic budget
	b = GetBudget(ThinkingHigh, AnthropicBudget)
	if b != 20000 {
		t.Errorf("expected 20000, got %d", b)
	}
}

func TestErrProvider(t *testing.T) {
	// Retryable (500)
	err := NewErrProvider("test", 500, "internal error", nil)
	if !err.IsRetryable {
		t.Error("expected retryable for 500")
	}

	// Retryable (429)
	err = NewErrProvider("test", 429, "rate limited", nil)
	if !err.IsRetryable {
		t.Error("expected retryable for 429")
	}

	// Not retryable (400)
	err = NewErrProvider("test", 400, "bad request", nil)
	if err.IsRetryable {
		t.Error("expected non-retryable for 400")
	}
}
