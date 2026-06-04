package anthropic

import (
	"encoding/json"
	"strings"

	xorllm "github.com/earendil-works/xor/xor-llm"
)

// ---------------------------------------------------------------------------
// Anthropic API wire types
// ---------------------------------------------------------------------------

// anthropicRequest is the request body sent to the Anthropic Messages API.
type anthropicRequest struct {
	Model         string             `json:"model"`
	MaxTokens     int                `json:"max_tokens"`
	Messages      []anthropicMessage `json:"messages"`
	System        string             `json:"system,omitempty"`
	Temperature   *float64           `json:"temperature,omitempty"`
	TopP          *float64           `json:"top_p,omitempty"`
	StopSequences []string           `json:"stop_sequences,omitempty"`
	Tools         []anthropicTool    `json:"tools,omitempty"`
	Thinking      *anthropicThinking `json:"thinking,omitempty"`
	Stream        bool               `json:"stream"`
}

// anthropicTool is a type alias for xorllm.Tool — identical JSON schema.
// Using a type alias ensures the xor type definition is the single source
// of truth; any changes propagate automatically.
type anthropicTool = xorllm.Tool

// anthropicThinking maps the Anthropic thinking configuration.
type anthropicThinking struct {
	Type         string `json:"type"`
	BudgetTokens int    `json:"budget_tokens"`
}

// anthropicMessage represents a message in the Anthropic API format.
type anthropicMessage struct {
	Role    string              `json:"role"`
	Content []anthropicContent  `json:"content,omitempty"`
}

// anthropicContent represents a content block in the Anthropic API format.
type anthropicContent struct {
	Type   string          `json:"type"`
	Text   string          `json:"text,omitempty"`
	ID     string          `json:"id,omitempty"`
	Name   string          `json:"name,omitempty"`
	Input  json.RawMessage `json:"input,omitempty"`

	// Tool result fields.
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   json.RawMessage `json:"content,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`

	// Thinking/signature fields.
	Thinking  string `json:"thinking,omitempty"`
	Signature string `json:"signature,omitempty"`
}

// anthropicResponse is the response body from the Anthropic Messages API.
type anthropicResponse struct {
	ID           string             `json:"id"`
	Type         string             `json:"type"`
	Role         string             `json:"role"`
	Content      []anthropicContent `json:"content"`
	Model        string             `json:"model"`
	StopReason   string             `json:"stop_reason"`
	StopSequence string             `json:"stop_sequence"`
	Usage        anthropicUsage     `json:"usage"`
}

// anthropicUsage reports token counts in the Anthropic response format.
type anthropicUsage struct {
	InputTokens         int `json:"input_tokens"`
	OutputTokens        int `json:"output_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens,omitempty"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens,omitempty"`
}

// anthropicStreamEvent is a single SSE event from the streaming endpoint.
type anthropicStreamEvent struct {
	Type         string             `json:"type"`
	Message      *anthropicResponse `json:"message,omitempty"`
	Index        *int               `json:"index,omitempty"`
	ContentBlock *anthropicContent  `json:"content_block,omitempty"`
	Delta        *anthropicDelta    `json:"delta,omitempty"`
	Error        *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// anthropicDelta carries partial content block updates during streaming.
type anthropicDelta struct {
	Type         string `json:"type"`
	Text         string `json:"text,omitempty"`
	PartialJSON  string `json:"partial_json,omitempty"`
	Thinking     string `json:"thinking,omitempty"`
	Signature    string `json:"signature,omitempty"`
	StopReason   string `json:"stop_reason,omitempty"`
	StopSequence string `json:"stop_sequence,omitempty"`
}

// ---------------------------------------------------------------------------
// xor → Anthropic conversion
// ---------------------------------------------------------------------------

// toAnthropicRequest converts a xor Request to an Anthropic API request body.
// It handles system message merging (D5): system content from both
// req.System and RoleSystem messages are combined into the System field.
func toAnthropicRequest(req *xorllm.Request) *anthropicRequest {
	// Merge system prompts from req.System and RoleSystem messages.
	var systemBuilder strings.Builder
	if req.System != "" {
		systemBuilder.WriteString(req.System)
	}

	var filteredMessages []xorllm.Message
	for _, msg := range req.Messages {
		if msg.Role == xorllm.RoleSystem {
			for _, block := range msg.Content {
				if block.Type == xorllm.ContentText {
					if systemBuilder.Len() > 0 {
						systemBuilder.WriteString("\n\n")
					}
					systemBuilder.WriteString(block.Text)
				}
			}
		} else {
			filteredMessages = append(filteredMessages, msg)
		}
	}

	systemStr := systemBuilder.String()

	return &anthropicRequest{
		Model:         req.Model,
		MaxTokens:     req.MaxTokens,
		Messages:      toAnthropicMessages(filteredMessages),
		System:        systemStr,
		Temperature:   req.Temperature,
		TopP:          req.TopP,
		StopSequences: req.StopSequences,
		Tools:         req.Tools,
		Thinking:      toAnthropicThinking(req.Thinking),
		Stream:        req.Stream,
	}
}

// toAnthropicMessages converts a slice of xor Messages to Anthropic messages.
func toAnthropicMessages(msgs []xorllm.Message) []anthropicMessage {
	result := make([]anthropicMessage, 0, len(msgs))
	for _, msg := range msgs {
		result = append(result, toAnthropicMessage(msg))
	}
	return result
}

// toAnthropicMessage converts a single xor Message to an Anthropic message.
func toAnthropicMessage(msg xorllm.Message) anthropicMessage {
	role := string(msg.Role)

	// Tool role messages are sent as role "user" with tool_result content blocks.
	if msg.Role == xorllm.RoleTool {
		role = "user"
	}

	return anthropicMessage{
		Role:    role,
		Content: toAnthropicContentBlocks(msg.Content),
	}
}

// toAnthropicContentBlocks converts xor content blocks to Anthropic format.
func toAnthropicContentBlocks(blocks []xorllm.ContentBlock) []anthropicContent {
	if len(blocks) == 0 {
		return nil
	}
	result := make([]anthropicContent, 0, len(blocks))
	for _, block := range blocks {
		result = append(result, toAnthropicContentBlock(block))
	}
	return result
}

// toAnthropicContentBlock converts a single xor ContentBlock to Anthropic format.
func toAnthropicContentBlock(block xorllm.ContentBlock) anthropicContent {
	switch block.Type {
	case xorllm.ContentText:
		return anthropicContent{
			Type: "text",
			Text: block.Text,
		}

	case xorllm.ContentToolUse:
		return anthropicContent{
			Type:  "tool_use",
			ID:    block.ToolUseID,
			Name:  block.ToolName,
			Input: block.Input,
		}

	case xorllm.ContentToolResult:
		// Content is json.RawMessage — already valid JSON, pass through.
		return anthropicContent{
			Type:      "tool_result",
			ToolUseID: block.ToolResultToolUseID,
			Content:   block.Content,
			IsError:   block.IsError,
		}

	case xorllm.ContentThinking:
		return anthropicContent{
			Type:      "thinking",
			Thinking:  block.Thinking,
			Signature: block.Signature,
		}

	default:
		return anthropicContent{
			Type: "text",
			Text: block.Text,
		}
	}
}

// toAnthropicThinking converts xor ThinkingConfig to Anthropic format.
// Returns nil if thinking is disabled or has no budget.
func toAnthropicThinking(cfg *xorllm.ThinkingConfig) *anthropicThinking {
	if cfg == nil || cfg.Level == xorllm.ThinkingNone || cfg.BudgetTokens <= 0 {
		return nil
	}
	return &anthropicThinking{
		Type:         "enabled",
		BudgetTokens: cfg.BudgetTokens,
	}
}

// ---------------------------------------------------------------------------
// Anthropic → xor conversion
// ---------------------------------------------------------------------------

// fromAnthropicResponse converts an Anthropic API response to a xor Response.
func fromAnthropicResponse(resp *anthropicResponse) *xorllm.Response {
	xr := &xorllm.Response{
		ID:    resp.ID,
		Model: resp.Model,
		Role:  xorllm.Role(resp.Role),
		Usage: fromAnthropicUsage(resp.Usage),
	}

	if len(resp.Content) > 0 {
		xr.Content = make([]xorllm.ContentBlock, 0, len(resp.Content))
		for _, c := range resp.Content {
			xr.Content = append(xr.Content, fromAnthropicContent(c))
		}
	}

	// Map stop_reason — pass through unrecognized values.
	xr.StopReason = resp.StopReason

	return xr
}

// fromAnthropicUsage converts Anthropic usage to xor Usage,
// mapping the different field names for cache metrics.
func fromAnthropicUsage(u anthropicUsage) xorllm.Usage {
	return xorllm.Usage{
		InputTokens:         u.InputTokens,
		OutputTokens:        u.OutputTokens,
		CacheCreationTokens: u.CacheCreationInputTokens,
		CacheReadTokens:     u.CacheReadInputTokens,
	}
}

// fromAnthropicContent converts an Anthropic content block to xor format.
func fromAnthropicContent(c anthropicContent) xorllm.ContentBlock {
	switch c.Type {
	case "text":
		return xorllm.ContentBlock{
			Type: xorllm.ContentText,
			Text: c.Text,
		}

	case "tool_use":
		return xorllm.ContentBlock{
			Type:      xorllm.ContentToolUse,
			ToolUseID: c.ID,
			ToolName:  c.Name,
			Input:     c.Input,
		}

	case "tool_result":
		return xorllm.ContentBlock{
			Type:               xorllm.ContentToolResult,
			ToolResultToolUseID: c.ToolUseID,
			Content:            c.Content,
			IsError:            c.IsError,
		}

	case "thinking":
		return xorllm.ContentBlock{
			Type:      xorllm.ContentThinking,
			Thinking:  c.Thinking,
			Signature: c.Signature,
		}

	default:
		return xorllm.ContentBlock{
			Type: xorllm.ContentText,
			Text: c.Text,
		}
	}
}

// fromAnthropicDelta converts an Anthropic streaming delta to a xor ContentBlock.
// The Type field indicates what kind of delta it is.
func fromAnthropicDelta(delta *anthropicDelta) xorllm.ContentBlock {
	block := xorllm.ContentBlock{}
	switch delta.Type {
	case "text_delta":
		block.Type = xorllm.ContentText
		block.Text = delta.Text
	case "input_json_delta":
		block.Type = xorllm.ContentToolUse
		block.Input = json.RawMessage(delta.PartialJSON)
	case "thinking_delta":
		block.Type = xorllm.ContentThinking
		block.Thinking = delta.Thinking
		block.Signature = delta.Signature
	}
	return block
}
