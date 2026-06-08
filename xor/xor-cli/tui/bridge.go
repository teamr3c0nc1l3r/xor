package tui

import (
	"context"
	"fmt"
	"strings"

	xorllm "github.com/earendil-works/xor/xor-llm"
	xoragent "github.com/earendil-works/xor/xor-agent"
)

// ---------------------------------------------------------------------------
// AgentBridge
// ---------------------------------------------------------------------------

// AgentBridge manages the lifecycle of a streaming agent interaction.
// It wraps an xoragent.Agent and provides a goroutine-safe streaming API
// that sends StreamMsg values into a channel consumable by the TUI update loop.
//
// Phase 1: The bridge delegates to Agent.PromptStream for the initial LLM
// call. Tool calls are forwarded as informational StreamMsg values but are
// not executed — the agent loop for tool execution is a Phase 2 feature.
// After the stream completes, messages are synced back to the Agent via
// AppendMessages.
type AgentBridge struct {
	agent    *xoragent.Agent
	messages []xorllm.Message
}

// NewAgentBridge creates a bridge that wraps the given agent.
// It snapshots the agent's current message history at construction time.
func NewAgentBridge(agent *xoragent.Agent) *AgentBridge {
	return &AgentBridge{
		agent:    agent,
		messages: agent.Messages(),
	}
}

// RunPrompt executes a streaming prompt and sends events to the output
// channel. It runs in a goroutine and MUST NOT access the TUI Model directly.
//
// The output channel is closed when the stream ends (success, error, or abort).
// The abort channel signals the bridge to cancel the underlying LLM call.
//
// A recover() guard catches panics so the channel is never closed silently
// without an error message — that would leave the TUI stuck in ModeStreaming.
func (ab *AgentBridge) RunPrompt(
	ctx context.Context,
	prompt string,
	out chan<- StreamMsg,
	abort <-chan struct{},
) {
	defer func() {
		if r := recover(); r != nil {
			out <- StreamMsg{
				Type: "error",
				Error: fmt.Errorf("bridge panic: %v", r),
			}
		}
		close(out)
	}()

	// Create a cancellable context for this prompt.
	promptCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Forward abort signals.
	go func() {
		select {
		case <-abort:
			cancel()
		case <-promptCtx.Done():
		}
	}()

	// Use Agent.PromptStream to get the event channel.
	// PromptStream internally appends the user message to agent state.
	eventCh, err := ab.agent.PromptStream(promptCtx, prompt)
	if err != nil {
		out <- StreamMsg{Type: "error", Error: err}
		return
	}

	// Accumulate assistant content blocks across events.
	// For the OpenAI-compatible provider, text arrives as content_block_delta
	// events, and the final message_delta carries the complete response
	// (including tool calls and usage). We also track text here so we can
	// build the assistant message after the stream completes.
	var textBuilder strings.Builder
	var toolCalls []ToolBox

	for event := range eventCh {
		switch event.Type {
		case "content_block_delta":
			if event.Delta != nil {
				switch {
				case event.Delta.Text != "":
					textBuilder.WriteString(event.Delta.Text)
					out <- StreamMsg{
						Type: "delta",
						Text: event.Delta.Text,
					}

				case event.Delta.Thinking != "":
					out <- StreamMsg{
						Type:     "thinking_delta",
						Thinking: event.Delta.Thinking,
					}
				}
			}

		case "message_delta":
			// Final chunk — the response carries the complete content
			// including any tool calls that were accumulated during the stream.
			if event.Response != nil {
				// Extract tool calls from the final response.
				for _, block := range event.Response.Content {
					if block.Type == xorllm.ContentToolUse {
						tb := ToolBox{
							ID:        block.ToolUseID,
							ToolName:  block.ToolName,
							Arguments: string(block.Input),
							Status:    ToolPending,
							Collapsed: true,
						}
						toolCalls = append(toolCalls, tb)
						out <- StreamMsg{
							Type:       "tool_call",
							ToolCallID: block.ToolUseID,
							ToolName:   block.ToolName,
							ToolInput:  string(block.Input),
						}
					}
				}

				// Forward usage info.
				if event.Response.Usage != (xorllm.Usage{}) {
					out <- StreamMsg{
						Type:  "usage",
						Usage: &event.Response.Usage,
					}
				}
			}

		case "done":
			// Stream completed — fall through to finalisation below.

		case "error":
			out <- StreamMsg{Type: "error", Error: fmt.Errorf(event.Error)}
			return
		}
	}

	// The event channel was closed — the stream is done.
	// Build the assistant message from accumulated content.
	assistantBlocks := []xorllm.ContentBlock{
		{Type: xorllm.ContentText, Text: textBuilder.String()},
	}

	// If we have tool calls, add tool_use blocks.
	for _, tc := range toolCalls {
		assistantBlocks = append(assistantBlocks, xorllm.ContentBlock{
			Type:      xorllm.ContentToolUse,
			ToolUseID: tc.ID,
			ToolName:  tc.ToolName,
			Input:     []byte(tc.Arguments),
		})
	}

	// Append the assistant message to our local copy and sync to the agent.
	assistantMsg := xorllm.Message{
		Role:    xorllm.RoleAssistant,
		Content: assistantBlocks,
	}
	ab.messages = append(ab.messages, assistantMsg)
	ab.agent.AppendMessages(assistantMsg)

	// Signal done.
	out <- StreamMsg{Type: "done"}
}

// Messages returns a copy of the bridge's current message history.
func (ab *AgentBridge) Messages() []xorllm.Message {
	result := make([]xorllm.Message, len(ab.messages))
	copy(result, ab.messages)
	return result
}
