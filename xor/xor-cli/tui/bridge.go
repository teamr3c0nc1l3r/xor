package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	xorllm "github.com/earendil-works/xor/xor-llm"
	xoragent "github.com/earendil-works/xor/xor-agent"
)

// ---------------------------------------------------------------------------
// AgentBridge
// ---------------------------------------------------------------------------

// AgentBridge manages the lifecycle of a streaming agent interaction.
// It wraps an xoragent.Agent and provides a goroutine-safe streaming API
// that sends StreamMsg values into a channel consumable by the TUI update loop.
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
func (ab *AgentBridge) RunPrompt(
	ctx context.Context,
	prompt string,
	out chan<- StreamMsg,
	abort <-chan struct{},
) {
	defer func() {
		if r := recover(); r != nil {
			out <- StreamMsg{
				Type:  "error",
				Error: fmt.Errorf("bridge panic: %v", r),
			}
		}
		close(out)
	}()

	promptCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	go func() {
		select {
		case <-abort:
			cancel()
		case <-promptCtx.Done():
		}
	}()

	eventCh, err := ab.agent.PromptStream(promptCtx, prompt)
	if err != nil {
		out <- StreamMsg{Type: "error", Error: err}
		return
	}

	// Safety timer: if we receive text but the stream never signals
	// completion (no [DONE], no close), fire after responseTimeout to
	// prevent the TUI hanging in ModeStreaming indefinitely.
	const (
		responseTimeout = 30 * time.Second
		maxSilent       = 120 * time.Second
	)
	responseTimer := time.NewTimer(maxSilent)
	defer responseTimer.Stop()
	gotFirstDelta := false

		var textBuilder strings.Builder
	var toolCalls []ToolBox
	streamDone := false

	for !streamDone {
		select {
		case <-responseTimer.C:
			msg := "stream did not complete"
			if gotFirstDelta {
				msg = fmt.Sprintf("stream timed out %.0fs after first text", responseTimeout.Seconds())
			}
			out <- StreamMsg{Type: "error", Error: fmt.Errorf(msg)}
			return

		case event, ok := <-eventCh:
			if !ok {
				streamDone = true
				continue
			}

			if !gotFirstDelta && event.Type != "done" && event.Type != "error" {
				gotFirstDelta = true
				responseTimer.Reset(responseTimeout)
			}

			switch event.Type {
			case "content_block_delta":
				if gotFirstDelta {
					responseTimer.Reset(responseTimeout)
				}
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
				if event.Response != nil {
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
					if event.Response.Usage != (xorllm.Usage{}) {
						out <- StreamMsg{
							Type:  "usage",
							Usage: &event.Response.Usage,
						}
					}
				}

			case "done":

			case "error":
				out <- StreamMsg{Type: "error", Error: fmt.Errorf(event.Error)}
				return
			}
		}
	}

// Build the assistant message from accumulated content.
	assistantBlocks := []xorllm.ContentBlock{
		{Type: xorllm.ContentText, Text: textBuilder.String()},
	}
	for _, tc := range toolCalls {
		assistantBlocks = append(assistantBlocks, xorllm.ContentBlock{
			Type:      xorllm.ContentToolUse,
			ToolUseID: tc.ID,
			ToolName:  tc.ToolName,
			Input:     []byte(tc.Arguments),
		})
	}
	assistantMsg := xorllm.Message{
		Role:    xorllm.RoleAssistant,
		Content: assistantBlocks,
	}
	ab.messages = append(ab.messages, assistantMsg)
	ab.agent.AppendMessages(assistantMsg)

	out <- StreamMsg{Type: "done"}
}

// Messages returns a copy of the bridge's current message history.
func (ab *AgentBridge) Messages() []xorllm.Message {
	result := make([]xorllm.Message, len(ab.messages))
	copy(result, ab.messages)
	return result
}
