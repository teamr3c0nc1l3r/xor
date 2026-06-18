package opencodego

import (
	"encoding/json"
	"fmt"

	xorllm "github.com/earendil-works/xor/xor-llm"
)

// ---------------------------------------------------------------------------
// OpenAI Chat Completions wire types (request)
// ---------------------------------------------------------------------------

// chatRequest is the OpenAI-compatible chat completions request body.
type chatRequest struct {
	Model           string          `json:"model"`
	Messages        []chatMessage   `json:"messages"`
	Temperature     *float64        `json:"temperature,omitempty"`
	TopP            *float64        `json:"top_p,omitempty"`
	MaxTokens       int             `json:"max_tokens,omitempty"`
	Stop            []string        `json:"stop,omitempty"`
	Stream          bool            `json:"stream,omitempty"`
	Tools           []chatTool      `json:"tools,omitempty"`
	ReasoningEffort *string         `json:"reasoning_effort,omitempty"`
}

// openaiReasoningEffort maps a xorllm.ThinkingLevel to an OpenAI
// Chat Completions reasoning_effort value. Returns nil if the level
// is empty or ThinkingNone (caller should omit the field).
func openaiReasoningEffort(level xorllm.ThinkingLevel) *string {
	if level == "" || level == xorllm.ThinkingNone {
		return nil
	}
	s := string(level) // "low" / "medium" / "high" — already the right values
	return &s
}

// chatMessage is a single message in the OpenAI chat format.
type chatMessage struct {
	Role       string           `json:"role"`
	Content    string           `json:"content,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
	ToolCalls  []chatToolCall   `json:"tool_calls,omitempty"`
}

// chatTool is a tool definition in OpenAI format.
type chatTool struct {
	Type     string         `json:"type"`
	Function chatFunction   `json:"function"`
}

// chatFunction is the function definition within a tool.
type chatFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

// chatToolCall represents a tool call from the assistant.
type chatToolCall struct {
	Index    *int            `json:"index,omitempty"`
	ID       string          `json:"id"`
	Type     string          `json:"type"`
	Function chatToolCallFunc `json:"function"`
}

// chatToolCallFunc is the function call within a tool call.
//
// Arguments is a string (not json.RawMessage) because the OpenAI protocol
// sends `arguments` as a JSON-encoded string. Using string here lets the
// Go json package auto-unescape the JSON string on parse, so streaming
// deltas can be concatenated as plain strings. The marshaling tag
// `json:"arguments"` re-encodes it as a JSON string on the wire.
type chatToolCallFunc struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// ---------------------------------------------------------------------------
// OpenAI Chat Completions wire types (response)
// ---------------------------------------------------------------------------

// chatResponse is the OpenAI-compatible chat completions response.
type chatResponse struct {
	ID      string         `json:"id"`
	Object  string         `json:"object"`
	Model   string         `json:"model"`
	Choices []chatChoice   `json:"choices"`
	Usage   *chatUsage     `json:"usage,omitempty"`
}

// chatChoice is a single choice in the response.
type chatChoice struct {
	Index        int            `json:"index"`
	Message      *chatRespMsg   `json:"message,omitempty"`
	Delta        *chatRespMsg   `json:"delta,omitempty"`
	FinishReason *string        `json:"finish_reason,omitempty"`
}

// chatRespMsg is the message content in a response choice.
type chatRespMsg struct {
	Role      string         `json:"role,omitempty"`
	Content   *string        `json:"content,omitempty"`
	ToolCalls []chatToolCall `json:"tool_calls,omitempty"`
}

// chatUsage reports token usage in the response.
type chatUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// ---------------------------------------------------------------------------
// SSE stream event types
// ---------------------------------------------------------------------------

// streamEvent is a single SSE data payload from the streaming endpoint.
// Each line is "data: {json}" or "data: [DONE]".
type streamEvent struct {
	ID                string      `json:"id,omitempty"`
	Object            string      `json:"object,omitempty"`
	Created           int64       `json:"created,omitempty"`
	Model             string      `json:"model,omitempty"`
	Choices           []chatChoice `json:"choices,omitempty"`
	Usage             *chatUsage  `json:"usage,omitempty"`
}

// ---------------------------------------------------------------------------
// xorllm.Request → OpenAI chat completions JSON
// ---------------------------------------------------------------------------

// toChatRequest converts a xorllm.Request to an OpenAI-compatible chat request.
func toChatRequest(req *xorllm.Request) *chatRequest {
	cReq := &chatRequest{
		Model:       req.Model,
		Temperature: req.Temperature,
		TopP:        req.TopP,
		MaxTokens:   req.MaxTokens,
		Stop:        req.StopSequences,
		Stream:      req.Stream,
	}

	// Translate thinking to the OpenAI reasoning_effort field used by
	// o-series models. Other providers may not honor it; opencodego
	// passes it through unchanged.
	if req.Thinking != nil {
		cReq.ReasoningEffort = openaiReasoningEffort(req.Thinking.Level)
	}

	// Convert messages.
	cReq.Messages = make([]chatMessage, 0, len(req.Messages)+1)

	// System prompt as a system message.
	if req.System != "" {
		cReq.Messages = append(cReq.Messages, chatMessage{
			Role:    "system",
			Content: req.System,
		})
	}

	for _, msg := range req.Messages {
		cm := chatMessage{
			Role: string(msg.Role),
		}

		for _, block := range msg.Content {
			switch block.Type {
			case xorllm.ContentText:
				cm.Content += block.Text

			case xorllm.ContentToolUse:
				if cm.ToolCalls == nil {
					cm.ToolCalls = make([]chatToolCall, 0)
				}
				// OpenAI tool calls from assistant messages. The wire
				// format expects `arguments` as a JSON string; if the
				// stored Input is a JSON object, json.Marshal(string(...))
				// wraps it in quotes and escapes the inner quotes.
				argsStr := string(block.Input)
				if block.Input == nil || argsStr == "" {
					argsStr = "{}"
				}
				cm.ToolCalls = append(cm.ToolCalls, chatToolCall{
					ID:   block.ToolUseID,
					Type: "function",
					Function: chatToolCallFunc{
						Name:      block.ToolName,
						Arguments: argsStr,
					},
				})

			case xorllm.ContentToolResult:
				cm.Role = "tool"
				cm.ToolCallID = block.ToolResultToolUseID
				cm.Content = block.ToolResultText()
			}
		}

		// For assistant messages with tool calls but no text, content must be null
		// (not empty string) per the OpenAI API spec.
		if msg.Role == xorllm.RoleAssistant && cm.Content == "" && len(cm.ToolCalls) > 0 {
			cm.Content = ""
		}

		cReq.Messages = append(cReq.Messages, cm)
	}

	// Convert tools.
	if len(req.Tools) > 0 {
		cReq.Tools = make([]chatTool, 0, len(req.Tools))
		for _, t := range req.Tools {
			cReq.Tools = append(cReq.Tools, chatTool{
				Type: "function",
				Function: chatFunction{
					Name:        t.Name,
					Description: t.Description,
					Parameters:  t.InputSchema,
				},
			})
		}
	}

	return cReq
}

// ---------------------------------------------------------------------------
// OpenAI chat completions JSON → xorllm.Response
// ---------------------------------------------------------------------------

// fromChatResponse converts an OpenAI chat completions response to xorllm.
func fromChatResponse(resp *chatResponse) *xorllm.Response {
	xr := &xorllm.Response{
		ID:    resp.ID,
		Model: resp.Model,
		Role:  xorllm.RoleAssistant,
	}

	if resp.Usage != nil {
		xr.Usage = xorllm.Usage{
			InputTokens:  resp.Usage.PromptTokens,
			OutputTokens: resp.Usage.CompletionTokens,
		}
	}

	if len(resp.Choices) > 0 {
		choice := resp.Choices[0]
		if choice.Message != nil {
			xr.Content = messageContentToBlocks(choice.Message)
		}
		if choice.FinishReason != nil {
			xr.StopReason = mapFinishReason(*choice.FinishReason)
		}
	}

	if xr.Content == nil {
		xr.Content = []xorllm.ContentBlock{}
	}

	return xr
}

// messageContentToBlocks converts an OpenAI response message to xorllm content blocks.
func messageContentToBlocks(msg *chatRespMsg) []xorllm.ContentBlock {
	var blocks []xorllm.ContentBlock

	// Text content.
	if msg.Content != nil && *msg.Content != "" {
		blocks = append(blocks, xorllm.ContentBlock{
			Type: xorllm.ContentText,
			Text: *msg.Content,
		})
	}

	// Tool calls.
	for _, tc := range msg.ToolCalls {
		blocks = append(blocks, xorllm.ContentBlock{
			Type:      xorllm.ContentToolUse,
			ToolUseID: tc.ID,
			ToolName:  tc.Function.Name,
			Input:     json.RawMessage(tc.Function.Arguments),
		})
	}

	return blocks
}

// ---------------------------------------------------------------------------
// SSE stream event → xorllm.StreamEvent
// ---------------------------------------------------------------------------

// sseDataToStreamEvent converts an SSE data payload to a xorllm StreamEvent.
// Returns nil if the data is "[DONE]".
func sseDataToStreamEvent(data []byte, accumulated *accumulatedStreamState) (*xorllm.StreamEvent, error) {
	// Check for stream end.
	if string(data) == "[DONE]" {
		return &xorllm.StreamEvent{Type: "done"}, nil
	}

	var evt streamEvent
	if err := json.Unmarshal(data, &evt); err != nil {
		return nil, fmt.Errorf("opencodego: parse stream event: %w", err)
	}

	if len(evt.Choices) == 0 {
		// Usage-only events or empty choices — skip.
		if evt.Usage != nil {
			return nil, nil
		}
		return nil, nil
	}

	choice := evt.Choices[0]

	// Update accumulated state from this chunk.
	if choice.Delta != nil {
		if choice.Delta.Role != "" && accumulated.role == "" {
			accumulated.role = choice.Delta.Role
		}
		if choice.Delta.Content != nil {
			accumulated.text += *choice.Delta.Content
		}
		if choice.Delta.ToolCalls != nil {
			for _, tc := range choice.Delta.ToolCalls {
				accumulated.mergeToolCall(tc)
			}
		}
	}

	// Finish reason indicates the stream is done (final chunk).
	if choice.FinishReason != nil && *choice.FinishReason != "" {
		// Build the final response from accumulated state.
		return buildFinalEvent(evt, accumulated)
	}

	// Content delta — emit a text delta event for non-empty content.
	if choice.Delta != nil && choice.Delta.Content != nil && *choice.Delta.Content != "" {
		zero := 0
		return &xorllm.StreamEvent{
			Type:  "content_block_delta",
			Index: &zero,
			Delta: &xorllm.ContentBlock{
				Type: xorllm.ContentText,
				Text: *choice.Delta.Content,
			},
		}, nil
	}

	// Tool call delta in streaming — accumulate only, don't emit until finish.
	if choice.Delta != nil && len(choice.Delta.ToolCalls) > 0 {
		return nil, nil
	}

	return nil, nil
}

// accumulatedStreamState tracks partial data across streaming chunks.
type accumulatedStreamState struct {
	role      string
	text      string
	toolCalls map[int]*chatToolCall // index -> partial tool call
}

func newAccumulatedStreamState() *accumulatedStreamState {
	return &accumulatedStreamState{
		toolCalls: make(map[int]*chatToolCall),
	}
}

// mergeToolCall merges a streaming tool call delta into the accumulated state.
//
// OpenAI streams tool calls by index. Each delta contains partial fields
// (ID, Type, Name, Arguments fragments) that arrive in any order across
// multiple SSE chunks. We coalesce them into the slot for index 0
// (the first/only tool call in a turn).
//
// NOTE: this implementation assumes one tool call per assistant turn.
// A future fix should key the map on the actual tool-call index from
// the SSE delta, or use a slice. The current behaviour matches the
// pre-existing comment in the original code; multi-tool-call turns
// are an out-of-scope bug for this fix.
func (a *accumulatedStreamState) mergeToolCall(tc chatToolCall) {
	// Use the tool-call's index from the SSE delta to route to the
	// correct slot. OpenAI streams parallel tool calls in a single
	// turn, each tagged with an `index` field. The previous
	// implementation always used index 0, which concatenated all
	// tool calls' args into one slot (e.g. '{...}{...}{...}').
	idx := 0
	if tc.Index != nil {
		idx = *tc.Index
	}
	slot := a.toolCalls[idx]
	if slot == nil {
		// Lazily create the slot on the first delta of any kind. This
		// is the bug fix: the original code accessed slot.Function
		// before slot existed, panicking on the first ID-only delta.
		slot = &chatToolCall{Index: tc.Index}
		a.toolCalls[idx] = slot
	}
	if tc.Index != nil {
		slot.Index = tc.Index
	}
	if tc.ID != "" {
		slot.ID = tc.ID
	}
	if tc.Type != "" {
		slot.Type = tc.Type
	}
	if tc.Function.Name != "" {
		slot.Function.Name = tc.Function.Name
	}
	if tc.Function.Arguments != "" {
		slot.Function.Arguments += tc.Function.Arguments
	}
}

// buildFinalEvent creates a "message_delta" StreamEvent with the full accumulated
// response when the stream finishes.
func buildFinalEvent(evt streamEvent, acc *accumulatedStreamState) (*xorllm.StreamEvent, error) {
	resp := &xorllm.Response{
		ID:    evt.ID,
		Model: evt.Model,
		Role:  xorllm.RoleAssistant,
	}

	if evt.Usage != nil {
		resp.Usage = xorllm.Usage{
			InputTokens:  evt.Usage.PromptTokens,
			OutputTokens: evt.Usage.CompletionTokens,
		}
	}

	// Text content.
	if acc.text != "" {
		resp.Content = append(resp.Content, xorllm.ContentBlock{
			Type: xorllm.ContentText,
			Text: acc.text,
		})
	}

	// Tool calls.
	for _, tc := range acc.toolCalls {
		resp.Content = append(resp.Content, xorllm.ContentBlock{
			Type:      xorllm.ContentToolUse,
			ToolUseID: tc.ID,
			ToolName:  tc.Function.Name,
			Input:     json.RawMessage(tc.Function.Arguments),
		})
	}

	if len(evt.Choices) > 0 && evt.Choices[0].FinishReason != nil {
		resp.StopReason = mapFinishReason(*evt.Choices[0].FinishReason)
	}

	return &xorllm.StreamEvent{
		Type:     "message_delta",
		Response: resp,
	}, nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// mapFinishReason converts OpenAI finish reasons to xorllm stop reasons.
func mapFinishReason(reason string) string {
	switch reason {
	case "stop":
		return "end_turn"
	case "length":
		return "max_tokens"
	case "tool_calls":
		return "tool_use"
	case "content_filter":
		return "content_filtered"
	default:
		return reason
	}
}
