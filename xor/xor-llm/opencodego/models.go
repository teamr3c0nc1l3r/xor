// Package opencodego provides an OpenAI-compatible provider for OpenCode Go
// (https://opencode.ai/zen/go/v1).
//
// Models are NOT hardcoded — they are fetched dynamically from the
// provider's /v1/models endpoint and cached with a 5-minute TTL.
package opencodego

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	xorllm "github.com/earendil-works/xor/xor-llm"
)

// ---------------------------------------------------------------------------
// Model cache
// ---------------------------------------------------------------------------

// modelCache holds a cached list of models with an expiry timestamp.
type modelCache struct {
	mu       sync.RWMutex
	models   []xorllm.Model
	expiresAt time.Time
	ttl      time.Duration
}

// newModelCache creates a model cache with the given TTL.
func newModelCache(ttl time.Duration) *modelCache {
	return &modelCache{
		ttl: ttl,
	}
}

// get returns cached models if they are still fresh.
func (mc *modelCache) get() ([]xorllm.Model, bool) {
	mc.mu.RLock()
	defer mc.mu.RUnlock()

	if mc.models == nil || time.Now().After(mc.expiresAt) {
		return nil, false
	}

	result := make([]xorllm.Model, len(mc.models))
	copy(result, mc.models)
	return result, true
}

// set stores models and updates the expiry.
func (mc *modelCache) set(models []xorllm.Model) {
	mc.mu.Lock()
	defer mc.mu.Unlock()

	mc.models = models
	mc.expiresAt = time.Now().Add(mc.ttl)
}

// ---------------------------------------------------------------------------
// Wire types for OpenAI /v1/models response
// ---------------------------------------------------------------------------

// modelsResponse maps the OpenAI-compatible /v1/models endpoint response.
type modelsResponse struct {
	Object string       `json:"object"`
	Data   []modelEntry `json:"data"`
}

// modelEntry is a single model entry from the /v1/models endpoint.
type modelEntry struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

// ---------------------------------------------------------------------------
// Model fetching
// ---------------------------------------------------------------------------

// fetchModels calls GET /v1/models on the OpenCode Go API.
func fetchModels(ctx context.Context, baseURL string, httpClient *http.Client) ([]xorllm.Model, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/models", http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("opencodego: create models request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("opencodego: models request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("opencodego: models status %d: %s", resp.StatusCode, string(body))
	}

	var mResp modelsResponse
	if err := json.NewDecoder(resp.Body).Decode(&mResp); err != nil {
		return nil, fmt.Errorf("opencodego: decode models: %w", err)
	}

	models := make([]xorllm.Model, 0, len(mResp.Data))
	for _, entry := range mResp.Data {
		models = append(models, xorllm.Model{
			ID:               entry.ID,
			Provider:         "opencodego",
			DisplayName:      entry.ID,
			Description:      fmt.Sprintf("OpenCode Go model: %s", entry.ID),
			MaxTokens:        8192, // Conservative default; actual limits vary
			SupportsThinking: false,
			SupportsStreaming: true,
			SupportsTools:    true,
		})
	}

	if models == nil {
		models = []xorllm.Model{}
	}

	return models, nil
}
