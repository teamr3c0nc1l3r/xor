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

// drainTimer consumes any pending value from a Timer's channel so
// the next Reset() does not race with a stale token.
func drainTimer(t *time.Timer) {
	if !t.Stop() {
		select {
		case <-t.C:
		default:
		}
	}
}

// AgentBridge manages the lifecycle of a streaming agent interaction.
// It wraps an xoragent.Agent and provides a goroutine-safe streaming API
// that sends StreamMsg values into a channel consumable by the TUI update loop.
type AgentBridge struct {
	agent              *xoragent.Agent
	messages           []xorllm.Message
	lastToolCallsResult []ToolBox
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
// If the model returns tool calls, RunPrompt executes them and starts
// a new stream with the tool results, looping up to maxToolIterations
// times. This is the tool-execution-during-streaming gap that the
// audit identified; the previous implementation saved a dangling
// tool_call message to history and the next prompt failed with
// "insufficient tool messages following tool_calls".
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

	const maxToolIterations = 25
	for iter := 0; iter < maxToolIterations; iter++ {
		eventCh, err := ab.streamOnce(promptCtx, prompt, out)
		if err != nil {
			out <- StreamMsg{Type: "error", Error: err}
			return
		}
		if eventCh == nil {
			// streamOnce returned nil channel = no more work, final answer reached.
			break
		}
		_ = eventCh // already drained inside streamOnce

		// Check whether the last stream produced tool calls.
		toolCalls := ab.lastToolCalls()
		if len(toolCalls) == 0 {
			break
		}

		// Execute each tool call and append results to history.
		for _, tc := range toolCalls {
			toolCall := xorllm.ToolCall{
				ID:        tc.ID,
				Name:      tc.ToolName,
				Arguments: []byte(tc.Arguments),
			}
			resultMsg := ab.agent.ExecuteToolCall(promptCtx, toolCall)
			if resultMsg != nil {
				ab.agent.AppendMessages(*resultMsg)
				ab.messages = append(ab.messages, *resultMsg)

				// Update the tool box with the result.
				resultText := ""
				for _, cb := range resultMsg.Content {
					resultText = cb.ToolResultText()
					if resultText != "" {
						break
					}
				}
				out <- StreamMsg{
					Type:         "tool_result",
					ToolCallID:   tc.ID,
					ToolResult:   resultText,
					ToolIsError:  false,
				}
			}
		}
		// Next iteration: stream with the tool results appended.
		prompt = "" // user prompt only on first iter; subsequent iters use history
	}

	out <- StreamMsg{Type: "done"}
}

// streamOnce performs one LLM streaming call and returns either:
//   - (nil, nil)  if the stream produced no tool calls (final answer — caller should break)
//   - (nil, err)  if the stream errored
//   - (ch, nil)   (legacy — channel is now drained inside this function)
//
// On success the assistant message has been appended to the agent's
// history and the per-iteration tool calls are stored in
// lastToolCallsResult for retrieval via lastToolCalls().
func (ab *AgentBridge) streamOnce(
	ctx context.Context,
	prompt string,
	out chan<- StreamMsg,
) (interface{}, error) {
	var eventCh <-chan xorllm.StreamEvent
	var err error
	if prompt == "" {
		// Continuing a tool-execution loop: do NOT append a new user
		// message (the LLM APIs require a tool result right after the
		// assistant's tool_calls block; an empty user message would
		// break that contract).
		eventCh, err = ab.agent.PromptStreamContinue(ctx)
	} else {
		eventCh, err = ab.agent.PromptStream(ctx, prompt)
	}
	if err != nil {
		return nil, err
	}

	// Safety timer: single-use timer — if the stream produces no events
	// for maxSilent, fire to prevent the TUI hanging in ModeStreaming
	// indefinitely. If Reset is ever needed in future, wrap in drainTimer().
	const maxSilent = 120 * time.Second
	responseTimer := time.NewTimer(maxSilent)
	defer responseTimer.Stop()

	var textBuilder strings.Builder
	var toolCalls []ToolBox
	streamDone := false

	for !streamDone {
		select {
		case <-responseTimer.C:
			return nil, fmt.Errorf("stream did not produce events for %.0fs", maxSilent.Seconds())

		case event, ok := <-eventCh:
			if !ok {
				streamDone = true
				continue
			}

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
				return nil, fmt.Errorf(event.Error)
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
	ab.lastToolCallsResult = toolCalls

	if len(toolCalls) == 0 {
		// Final answer — signal the outer loop to break.
		return nil, nil
	}
	// Tool calls produced — outer loop will execute and stream again.
	return eventCh, nil
}

// lastToolCalls returns the tool calls from the most recent stream.
// Used by RunPrompt to decide whether to continue the loop.
func (ab *AgentBridge) lastToolCalls() []ToolBox {
	return ab.lastToolCallsResult
}

// Messages returns a copy of the bridge's current message history.
func (ab *AgentBridge) Messages() []xorllm.Message {
	result := make([]xorllm.Message, len(ab.messages))
	copy(result, ab.messages)
	return result
}
