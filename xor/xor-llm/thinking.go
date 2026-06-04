package xorllm

// ThinkingLevel controls the depth of extended thinking for models that
// support it. Higher levels allocate more tokens for reasoning before
// generating the final response.
type ThinkingLevel string

const (
	// ThinkingNone disables extended thinking.
	ThinkingNone ThinkingLevel = "none"
	// ThinkingLow enables extended thinking with a small token budget.
	ThinkingLow ThinkingLevel = "low"
	// ThinkingMedium enables extended thinking with a moderate token budget.
	ThinkingMedium ThinkingLevel = "medium"
	// ThinkingHigh enables extended thinking with a large token budget.
	ThinkingHigh ThinkingLevel = "high"
)

// ThinkingConfig configures extended thinking for a request.
type ThinkingConfig struct {
	// Level selects the thinking depth.
	Level ThinkingLevel `json:"level"`
	// BudgetTokens overrides the default token budget for this level.
	// When <= 0, the default for the selected level is used.
	BudgetTokens int `json:"budget_tokens,omitempty"`
}

// DefaultBudget maps thinking levels to default token budgets.
// These are exported but should not be mutated directly — use GetBudget
// or SetBudget for controlled access. Mutating the map directly is a
// global side effect.
var DefaultBudget = map[ThinkingLevel]int{
	ThinkingLow:    1024,
	ThinkingMedium: 4096,
	ThinkingHigh:   16000,
}

// AnthropicBudget contains Anthropic-specific thinking token budgets,
// which differ from the general defaults.
var AnthropicBudget = map[ThinkingLevel]int{
	ThinkingLow:    1024,
	ThinkingMedium: 4096,
	ThinkingHigh:   20000,
}

// GetBudget looks up the token budget for a given thinking level in the
// provided map. Falls back to DefaultBudget if the level is not found.
// The map argument is typically DefaultBudget, AnthropicBudget, or a
// provider-specific override.
func GetBudget(level ThinkingLevel, providerBudget map[ThinkingLevel]int) int {
	if b, ok := providerBudget[level]; ok {
		return b
	}
	return DefaultBudget[level]
}

// NewThinkingConfig creates a ThinkingConfig with the specified level.
// An optional budget override can be provided as the second argument.
// If the override is <= 0, the default budget for the level is used.
//
//	cfg := NewThinkingConfig(ThinkingMedium)             // default budget (4096)
//	cfg := NewThinkingConfig(ThinkingHigh, 32000)         // custom budget
func NewThinkingConfig(level ThinkingLevel, budgetOverride ...int) *ThinkingConfig {
	budget := DefaultBudget[level]
	if len(budgetOverride) > 0 && budgetOverride[0] > 0 {
		budget = budgetOverride[0]
	}
	return &ThinkingConfig{Level: level, BudgetTokens: budget}
}
