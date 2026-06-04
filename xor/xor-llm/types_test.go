package xorllm

import (
	"encoding/json"
	"testing"
)

func TestRoleString(t *testing.T) {
	if string(RoleUser) != "user" {
		t.Errorf("RoleUser = %q, want %q", RoleUser, "user")
	}
	if string(RoleAssistant) != "assistant" {
		t.Errorf("RoleAssistant = %q, want %q", RoleAssistant, "assistant")
	}
	if string(RoleTool) != "tool" {
		t.Errorf("RoleTool = %q, want %q", RoleTool, "tool")
	}
}

func TestNewTextMessage(t *testing.T) {
	msg := NewTextMessage(RoleUser, "hello world")
	if msg.Role != RoleUser {
		t.Errorf("expected role user, got %s", msg.Role)
	}
	if len(msg.Content) != 1 {
		t.Fatalf("expected 1 content block, got %d", len(msg.Content))
	}
	if msg.Content[0].Type != ContentText {
		t.Errorf("expected text content, got %s", msg.Content[0].Type)
	}
	if msg.Content[0].Text != "hello world" {
		t.Errorf("expected text 'hello world', got %q", msg.Content[0].Text)
	}
}

func TestNewToolResultMessage(t *testing.T) {
	content := json.RawMessage(`"result ok"`)
	msg := NewToolResultMessage("call-123", content, false)
	if msg.Role != RoleTool {
		t.Errorf("expected role tool, got %s", msg.Role)
	}
	if msg.Content[0].ToolResultToolUseID != "call-123" {
		t.Errorf("expected tool use id 'call-123', got %q", msg.Content[0].ToolResultToolUseID)
	}
}

func TestResponseText(t *testing.T) {
	resp := &Response{
		Content: []ContentBlock{
			{Type: ContentText, Text: "Hello "},
			{Type: ContentText, Text: "World"},
		},
	}
	if got := resp.Text(); got != "Hello World" {
		t.Errorf("Response.Text() = %q, want %q", got, "Hello World")
	}
}

func TestResponseToolCalls(t *testing.T) {
	resp := &Response{
		Content: []ContentBlock{
			{Type: ContentToolUse, ToolUseID: "call-1", ToolName: "test_tool", Input: json.RawMessage(`{"key":"val"}`)},
		},
	}
	calls := resp.ToolCalls()
	if len(calls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(calls))
	}
	if calls[0].ID != "call-1" {
		t.Errorf("expected ID 'call-1', got %q", calls[0].ID)
	}
	if calls[0].Name != "test_tool" {
		t.Errorf("expected name 'test_tool', got %q", calls[0].Name)
	}
}

func TestToolResultToContentBlock(t *testing.T) {
	tr := &ToolResult{
		ToolUseID: "call-456",
		Content:   json.RawMessage(`"done"`),
		IsError:   false,
	}
	cb := tr.ToContentBlock()
	if cb.Type != ContentToolResult {
		t.Errorf("expected tool_result, got %s", cb.Type)
	}
	if cb.ToolResultToolUseID != "call-456" {
		t.Errorf("expected id 'call-456', got %q", cb.ToolResultToolUseID)
	}
}

func TestToolResultText(t *testing.T) {
	// Simple string result
	cb := ContentBlock{
		Type:    ContentToolResult,
		Content: json.RawMessage(`"plain text result"`),
	}
	if got := cb.ToolResultText(); got != "plain text result" {
		t.Errorf("ToolResultText() = %q, want %q", got, "plain text result")
	}

	// Array of blocks
	cb2 := ContentBlock{
		Type: ContentToolResult,
		Content: json.RawMessage(`[{"type":"text","text":"array text"}]`),
	}
	if got := cb2.ToolResultText(); got != "array text" {
		t.Errorf("ToolResultText() = %q, want %q", got, "array text")
	}

	// Non-tool-result type
	cb3 := ContentBlock{Type: ContentText, Text: "hello"}
	if got := cb3.ToolResultText(); got != "" {
		t.Errorf("expected empty for non-tool-result, got %q", got)
	}
}

func TestThinkingLevels(t *testing.T) {
	if ThinkingNone != "none" {
		t.Errorf("expected ThinkingNone='none', got %q", ThinkingNone)
	}
	if ThinkingHigh != "high" {
		t.Errorf("expected ThinkingHigh='high', got %q", ThinkingHigh)
	}
}

func TestGenerateID(t *testing.T) {
	id1 := GenerateID("test")
	id2 := GenerateID("test")
	if id1 == id2 {
		t.Error("expected unique IDs")
	}
	if len(id1) <= len("test_") {
		t.Error("expected ID longer than prefix")
	}
}

func TestMessageContentTypes(t *testing.T) {
	msg := NewTextMessage(RoleUser, "test")
	if len(msg.Content) != 1 {
		t.Fatalf("expected 1 block")
	}
	if msg.Content[0].Type != ContentText {
		t.Errorf("expected text type")
	}
}
