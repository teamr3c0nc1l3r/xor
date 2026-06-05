package extension

import "encoding/json"

// ---------------------------------------------------------------------------
// JSONL protocol message types
//
// The protocol is a simple request-response pattern over JSONL.
// Each line on stdin is a Request; each line on stdout is a Response.
// Requests may be concurrent — the agent assigns unique IDs and dispatches
// responses back to the correct caller via the ID field.
// ---------------------------------------------------------------------------

// Request is sent from agent to extension.
type Request struct {
	ID     string `json:"id"`
	Method string `json:"method"`
	Params any    `json:"params,omitempty"`
}

// Response is sent from extension to agent.
type Response struct {
	ID     string          `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *ErrorObj       `json:"error,omitempty"`
}

// ErrorObj carries structured error information in a response.
type ErrorObj struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// ---------------------------------------------------------------------------
// Method-specific parameter and result types
// ---------------------------------------------------------------------------

// InitializeParams is sent with the "initialize" method.
type InitializeParams struct {
	ProtocolVersion string `json:"protocolVersion"`
}

// InitializeResult is returned from the "initialize" method.
type InitializeResult struct {
	Capabilities ExtensionCapabilities `json:"capabilities"`
	Info         ExtensionInfo         `json:"info,omitempty"`
}

// ToolCallParams is sent with the "tools/call" method.
type ToolCallParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

// ToolResultData is the result payload for a tool call response.
type ToolResultData struct {
	Content string `json:"content"`
	IsError bool   `json:"is_error"`
}
