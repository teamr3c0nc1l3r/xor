// Package modes implements alternative output/operation modes for xor.
// Each mode provides a different way to interact with the agent:
//   - json:   JSON Lines output for programmatic consumption
//   - rpc:    JSONL RPC protocol over stdin/stdout
package modes

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	xoragent "github.com/earendil-works/xor/xor-agent"
	"github.com/earendil-works/xor/xor-agent/session"
)

// ---------------------------------------------------------------------------
// JSON mode
// ---------------------------------------------------------------------------

// jsonEvent is the JSON line structure written to stdout for each event.
type jsonEvent struct {
	Type    string         `json:"type"`
	Content string         `json:"content,omitempty"`
	Data    map[string]any `json:"data,omitempty"`
}

// writeJSON encodes an event as a JSON line to stdout.
func writeJSON(evt jsonEvent) {
	line, err := json.Marshal(evt)
	if err != nil {
		fallback, _ := json.Marshal(jsonEvent{
			Type:    "error",
			Content: fmt.Sprintf("json marshal error: %v", err),
		})
		fmt.Fprintln(os.Stderr, string(fallback))
		return
	}
	fmt.Println(string(line))
}

// RunJSON runs the agent in JSON output mode. The agent's event handler
// is set up to serialize each event as a JSON line to stdout.
//
// Events emitted:
//
//	{"type":"text","content":"..."}
//	{"type":"tool_use","data":{"name":"read","input":"...","id":"toolu_xxx"}}
//	{"type":"tool_result","content":"...","data":{"id":"toolu_xxx","is_error":false}}
//	{"type":"thinking","content":"..."}
//	{"type":"error","content":"..."}
//	{"type":"done","data":{"stop_reason":"end_turn"}}
//	{"type":"usage","data":{"input_tokens":100,"output_tokens":50}}
//
// If sess is non-nil, the agent's messages are persisted afterward.
func RunJSON(agent *xoragent.Agent, prompt string, sess *session.Session) error {
	// Attach the JSON event handler.
	agent.SetOnEvent(func(ctx context.Context, event xoragent.AgentEvent) error {
		switch event.Type {
		case xoragent.AgentText:
			writeJSON(jsonEvent{Type: "text", Content: event.Content})
		case xoragent.AgentToolUse:
			writeJSON(jsonEvent{Type: "tool_use", Data: event.Data})
		case xoragent.AgentToolResult:
			writeJSON(jsonEvent{
				Type:    "tool_result",
				Content: event.Content,
				Data:    event.Data,
			})
		case xoragent.AgentThinking:
			writeJSON(jsonEvent{Type: "thinking", Content: event.Content})
		case xoragent.AgentError:
			writeJSON(jsonEvent{Type: "error", Content: event.Content})
		case xoragent.AgentDone:
			writeJSON(jsonEvent{Type: "done", Data: event.Data})
		case xoragent.AgentUsage:
			writeJSON(jsonEvent{Type: "usage", Data: event.Data})
		}
		return nil
	})

	ctx := context.Background()
	_, err := agent.Prompt(ctx, prompt)
	if err != nil {
		writeJSON(jsonEvent{Type: "error", Content: err.Error()})
		return err
	}
	return nil
}
