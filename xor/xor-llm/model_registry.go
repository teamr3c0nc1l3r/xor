package xorllm

import (
	"fmt"
	"sync"
)

// BuiltInModelRegistry is a concrete, thread-safe implementation of
// ModelRegistry using an in-memory map and slice.
//
// NOTE: OpenCode Go models are NOT pre-populated here.
// They are fetched dynamically from the OpenCode Go API's /v1/models
// endpoint and cached by the opencodego.Provider.Models() method with a
// 5-minute TTL. See xor/xor-llm/opencodego/provider.go for details.
type BuiltInModelRegistry struct {
	mu     sync.RWMutex
	models []Model
	byID   map[string]*Model
}

// NewBuiltInModelRegistry creates an empty model registry.
func NewBuiltInModelRegistry() *BuiltInModelRegistry {
	return &BuiltInModelRegistry{
		byID: make(map[string]*Model),
	}
}

// Register adds one or more models to the registry.
// Returns an error if any model ID is already registered.
// Thread-safe.
func (r *BuiltInModelRegistry) Register(models ...Model) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	for i := range models {
		m := &models[i]
		fullID := m.ID
		if m.Provider != "" {
			fullID = m.Provider + "/" + m.ID
		}
		if _, exists := r.byID[fullID]; exists {
			return fmt.Errorf("model %q already registered", fullID)
		}
		r.models = append(r.models, *m)
		r.byID[fullID] = m
	}

	return nil
}

// Get returns a model by its ID. The ID may be qualified as "provider/id"
// or just "id". Returns nil and false if not found.
func (r *BuiltInModelRegistry) Get(id string) (*Model, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	// Try exact match first.
	if m, ok := r.byID[id]; ok {
		return m, true
	}

	// Fall back to searching by short ID (just model name).
	for _, m := range r.models {
		if m.ID == id {
			return &m, true
		}
	}

	return nil, false
}

// Find returns all models matching the predicate function.
func (r *BuiltInModelRegistry) Find(predicate func(Model) bool) ([]Model, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var result []Model
	for _, m := range r.models {
		if predicate(m) {
			result = append(result, m)
		}
	}
	return result, nil
}

// List returns a copy of all registered models.
func (r *BuiltInModelRegistry) List() []Model {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]Model, len(r.models))
	copy(result, r.models)
	return result
}

// ListByProvider returns a copy of all models from the given provider.
func (r *BuiltInModelRegistry) ListByProvider(provider string) []Model {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var result []Model
	for _, m := range r.models {
		if m.Provider == provider {
			result = append(result, m)
		}
	}
	return result
}
