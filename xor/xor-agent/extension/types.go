// Package extension manages the lifecycle of xor extensions — subprocesses that
// communicate with the agent via JSONL over stdin/stdout.
//
// Architecture
//
// Extensions are standalone binaries that the agent discovers, compiles (if
// needed), and starts as subprocesses. Communication uses a simple JSONL
// protocol: one JSON object per line on stdin/stdout.
//
//     Agent ──stdin──→ Extension (JSONL requests)
//     Agent ←─stdout── Extension (JSONL responses)
//
// The protocol is schema-typed via Go structs but serialized as JSON. Cap'n
// Proto can be dropped in later when the toolchain is in place.
package extension

// ExtensionType categorizes what kind of functionality an extension provides.
type ExtensionType string

const (
	// TypeTool extensions contribute additional tools the LLM can invoke.
	TypeTool ExtensionType = "tool"

	// TypeHook extensions listen for lifecycle events (before/after tool
	// execution, agent state changes, etc.).
	TypeHook ExtensionType = "hook"

	// TypeSandbox extensions provide an execution sandbox provider.
	TypeSandbox ExtensionType = "sandbox"
)

// ExtensionInfo describes an installed extension and its current state.
type ExtensionInfo struct {
	Name        string        `json:"name"`
	Type        ExtensionType `json:"type"`
	Description string        `json:"description"`
	Source      string        `json:"source"`      // file path to extension source directory
	Binary      string        `json:"binary"`      // cached binary path
	AutoReload  bool          `json:"auto_reload"` // whether hot reload is enabled
}

// ExtensionCapabilities describes what an extension provides after initializing.
type ExtensionCapabilities struct {
	Tools []string `json:"tools"` // tool names the extension provides
	Hooks []string `json:"hooks"` // hook events the extension listens for
}
