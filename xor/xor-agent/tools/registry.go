package tools

import (
	"sort"

	xorllm "github.com/earendil-works/xor/xor-llm"
)

// ToolRegistry manages a collection of tools by name.
type ToolRegistry struct {
	tools map[string]ToolDefinition
}

// NewToolRegistry creates an empty tool registry.
func NewToolRegistry() *ToolRegistry {
	return &ToolRegistry{
		tools: make(map[string]ToolDefinition),
	}
}

// Register adds a tool to the registry. If a tool with the same name
// already exists, it is overwritten.
func (r *ToolRegistry) Register(t ToolDefinition) {
	r.tools[t.Name] = t
}

// Get looks up a tool by name. Returns the tool and true if found.
func (r *ToolRegistry) Get(name string) (ToolDefinition, bool) {
	t, ok := r.tools[name]
	return t, ok
}

// List returns all registered tools in name-sorted order.
func (r *ToolRegistry) List() []ToolDefinition {
	result := make([]ToolDefinition, 0, len(r.tools))
	for _, t := range r.tools {
		result = append(result, t)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})
	return result
}

// Names returns the names of all registered tools, sorted.
func (r *ToolRegistry) Names() []string {
	result := make([]string, 0, len(r.tools))
	for name := range r.tools {
		result = append(result, name)
	}
	sort.Strings(result)
	return result
}

// Size returns the number of registered tools.
func (r *ToolRegistry) Size() int {
	return len(r.tools)
}

// ToLLMTools converts the registered tools to xorllm.Tool definitions
// for inclusion in LLM requests.
func (r *ToolRegistry) ToLLMTools() []xorllm.Tool {
	tools := make([]xorllm.Tool, 0, len(r.tools))
	for _, t := range r.tools {
		tools = append(tools, xorllm.Tool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: t.Parameters,
		})
	}
	// Sort for deterministic ordering (some providers are order-sensitive).
	sort.Slice(tools, func(i, j int) bool {
		return tools[i].Name < tools[j].Name
	})
	return tools
}
