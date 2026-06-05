package sdk

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
)

// Serve starts the extension's JSONL protocol loop. It reads JSON-encoded
// requests from stdin, dispatches them to the appropriate handler on the
// Extension, and writes JSON-encoded responses to stdout.
//
// Serve blocks until stdin is closed or a "shutdown" request is received.
// The function never returns an error — all errors are logged and sent back
// as error responses to the agent.
func Serve(ext *Extension) {
	dec := json.NewDecoder(os.Stdin)
	enc := json.NewEncoder(os.Stdout)

	for {
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			// Stdin closed or error — exit loop.
			return
		}

		// Decode just the envelope to get id and method.
		var envelope struct {
			ID     string          `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil || envelope.ID == "" {
			log.Printf("[ext-sdk] skipping malformed request: %v", err)
			continue
		}

		switch envelope.Method {
		case "initialize":
			handleInitialize(enc, envelope.ID, envelope.Params, ext)
		case "tools/call":
			handleToolCall(enc, envelope.ID, envelope.Params, ext)
		case "shutdown":
			handleShutdown(enc, envelope.ID, envelope.Params, ext)
			return
		default:
			writeError(enc, envelope.ID, -3, fmt.Sprintf("unknown method: %q", envelope.Method))
		}
	}
}

// ---------------------------------------------------------------------------
// Request handlers
// ---------------------------------------------------------------------------

// handleInitialize processes the "initialize" method.
func handleInitialize(enc *json.Encoder, id string, params json.RawMessage, ext *Extension) {
	// Call OnInitialize if set.
	if ext.OnInitialize != nil {
		if err := ext.OnInitialize(context.Background()); err != nil {
			writeResult(enc, id, map[string]any{"error": err.Error()})
			return
		}
	}

	// Return capabilities.
	writeResult(enc, id, ext.capabilities())
}

// handleToolCall processes the "tools/call" method.
func handleToolCall(enc *json.Encoder, id string, params json.RawMessage, ext *Extension) {
	if params == nil {
		writeError(enc, id, -4, "missing params for tools/call")
		return
	}

	var callParams struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(params, &callParams); err != nil {
		writeError(enc, id, -5, fmt.Sprintf("invalid tool call params: %v", err))
		return
	}

	// Find the tool.
	var tool *Tool
	for i := range ext.Tools {
		if ext.Tools[i].Name == callParams.Name {
			tool = &ext.Tools[i]
			break
		}
	}

	if tool == nil {
		writeError(enc, id, -6, fmt.Sprintf("unknown tool: %q", callParams.Name))
		return
	}

	// Execute the tool.
	if callParams.Arguments == nil {
		callParams.Arguments = make(map[string]any)
	}

	result, err := tool.Execute(context.Background(), callParams.Arguments)
	if err != nil {
		writeResult(enc, id, ToolResult{
			Content: fmt.Sprintf("tool error: %v", err),
			IsError: true,
		})
		return
	}

	writeResult(enc, id, result)
}

// handleShutdown processes the "shutdown" method.
func handleShutdown(enc *json.Encoder, id string, _ json.RawMessage, ext *Extension) {
	if ext.OnShutdown != nil {
		if err := ext.OnShutdown(context.Background()); err != nil {
			writeError(enc, id, -7, fmt.Sprintf("shutdown error: %v", err))
			return
		}
	}

	writeResult(enc, id, "ok")
}

// ---------------------------------------------------------------------------
// Response helpers
// ---------------------------------------------------------------------------

// writeResult sends a success response.
func writeResult(enc *json.Encoder, id string, result any) {
	resp := map[string]any{
		"id":     id,
		"result": result,
	}
	if err := enc.Encode(resp); err != nil {
		log.Printf("[ext-sdk] encode response error: %v", err)
	}
}

// writeError sends an error response.
func writeError(enc *json.Encoder, id string, code int, message string) {
	resp := map[string]any{
		"id": id,
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	}
	if err := enc.Encode(resp); err != nil {
		log.Printf("[ext-sdk] encode error response: %v", err)
	}
}
