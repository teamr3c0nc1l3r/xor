package opencodego

import (
	"encoding/json"
	"testing"

	xorllm "github.com/earendil-works/xor/xor-llm"
)

// ---------------------------------------------------------------------------
// openaiReasoningEffort
// ---------------------------------------------------------------------------

func TestOpenAIReasoningEffort_Empty(t *testing.T) {
	if got := openaiReasoningEffort(""); got != nil {
		t.Fatalf("openaiReasoningEffort(\"\") = %v, want nil", *got)
	}
}

func TestOpenAIReasoningEffort_None(t *testing.T) {
	if got := openaiReasoningEffort(xorllm.ThinkingNone); got != nil {
		t.Fatalf("openaiReasoningEffort(ThinkingNone) = %v, want nil", *got)
	}
}

func TestOpenAIReasoningEffort_Low(t *testing.T) {
	got := openaiReasoningEffort(xorllm.ThinkingLow)
	if got == nil {
		t.Fatalf("openaiReasoningEffort(ThinkingLow) = nil, want *low")
	}
	if *got != "low" {
		t.Fatalf("openaiReasoningEffort(ThinkingLow) = %q, want %q", *got, "low")
	}
}

func TestOpenAIReasoningEffort_Medium(t *testing.T) {
	got := openaiReasoningEffort(xorllm.ThinkingMedium)
	if got == nil {
		t.Fatalf("openaiReasoningEffort(ThinkingMedium) = nil, want *medium")
	}
	if *got != "medium" {
		t.Fatalf("openaiReasoningEffort(ThinkingMedium) = %q, want %q", *got, "medium")
	}
}

func TestOpenAIReasoningEffort_High(t *testing.T) {
	got := openaiReasoningEffort(xorllm.ThinkingHigh)
	if got == nil {
		t.Fatalf("openaiReasoningEffort(ThinkingHigh) = nil, want *high")
	}
	if *got != "high" {
		t.Fatalf("openaiReasoningEffort(ThinkingHigh) = %q, want %q", *got, "high")
	}
}

// ---------------------------------------------------------------------------
// toChatRequest integration
// ---------------------------------------------------------------------------

func TestToChatRequest_ReasoningEffortOmittedWhenNoThinking(t *testing.T) {
	req := &xorllm.Request{
		Model:    "deepseek-v4-flash",
		Messages: []xorllm.Message{},
	}
	cReq := toChatRequest(req)

	data, err := json.Marshal(cReq)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if v, ok := decoded["reasoning_effort"]; ok {
		t.Fatalf("reasoning_effort present in JSON when not set: %v", v)
	}
}

func TestToChatRequest_ReasoningEffortOmittedWhenThinkingNone(t *testing.T) {
	req := &xorllm.Request{
		Model:    "deepseek-v4-flash",
		Messages: []xorllm.Message{},
		Thinking: &xorllm.ThinkingConfig{Level: xorllm.ThinkingNone},
	}
	cReq := toChatRequest(req)

	if cReq.ReasoningEffort != nil {
		t.Fatalf("ReasoningEffort = %v, want nil when ThinkingNone", *cReq.ReasoningEffort)
	}
}

func TestToChatRequest_IncludesReasoningEffort(t *testing.T) {
	req := &xorllm.Request{
		Model:    "deepseek-v4-flash",
		Messages: []xorllm.Message{},
		Thinking: &xorllm.ThinkingConfig{Level: xorllm.ThinkingMedium},
	}
	cReq := toChatRequest(req)

	if cReq.ReasoningEffort == nil {
		t.Fatalf("ReasoningEffort = nil, want *medium")
	}
	if *cReq.ReasoningEffort != "medium" {
		t.Fatalf("ReasoningEffort = %q, want %q", *cReq.ReasoningEffort, "medium")
	}

	data, err := json.Marshal(cReq)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if v, ok := decoded["reasoning_effort"]; !ok {
		t.Fatalf("reasoning_effort missing from JSON output: %s", string(data))
	} else if v != "medium" {
		t.Fatalf("reasoning_effort = %v, want \"medium\"", v)
	}
}

func TestToChatRequest_AllThinkingLevels(t *testing.T) {
	cases := []struct {
		level xorllm.ThinkingLevel
		want  string
	}{
		{xorllm.ThinkingLow, "low"},
		{xorllm.ThinkingMedium, "medium"},
		{xorllm.ThinkingHigh, "high"},
	}
	for _, tc := range cases {
		t.Run(string(tc.level), func(t *testing.T) {
			req := &xorllm.Request{
				Model:    "test-model",
				Messages: []xorllm.Message{},
				Thinking: &xorllm.ThinkingConfig{Level: tc.level},
			}
			cReq := toChatRequest(req)
			if cReq.ReasoningEffort == nil {
				t.Fatalf("ReasoningEffort = nil, want %q", tc.want)
			}
			if *cReq.ReasoningEffort != tc.want {
				t.Fatalf("ReasoningEffort = %q, want %q", *cReq.ReasoningEffort, tc.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// mergeToolCall regression tests
// ---------------------------------------------------------------------------
//
// Bug: mergeToolCall panicked with nil pointer dereference when the
// first tool-call delta had an ID but the slot was nil. The fix creates
// the slot before accessing its fields. These tests verify all the
// realistic delta orderings.

func TestMergeToolCall_FirstDeltaWithID_NoPanic(t *testing.T) {
	// First delta: ID present, no name/args.
	acc := newAccumulatedStreamState()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("mergeToolCall panicked on first ID-only delta: %v", r)
		}
	}()
	acc.mergeToolCall(chatToolCall{
		ID:   "toolu_01",
		Type: "function",
	})
	if acc.toolCalls[0] == nil {
		t.Fatal("mergeToolCall: first ID delta did not create slot 0")
	}
	if acc.toolCalls[0].ID != "toolu_01" {
		t.Errorf("ID = %q, want %q", acc.toolCalls[0].ID, "toolu_01")
	}
	if acc.toolCalls[0].Type != "function" {
		t.Errorf("Type = %q, want %q", acc.toolCalls[0].Type, "function")
	}
}

func TestMergeToolCall_TypicalStreamingSequence(t *testing.T) {
	// Realistic sequence: ID -> Name -> Args (multiple deltas).
	acc := newAccumulatedStreamState()

	// Delta 1: ID
	acc.mergeToolCall(chatToolCall{ID: "toolu_01", Type: "function"})

	// Delta 2: Name
	acc.mergeToolCall(chatToolCall{Function: chatToolCallFunc{Name: "bash"}})

	// Delta 3+: Arguments fragments
	acc.mergeToolCall(chatToolCall{Function: chatToolCallFunc{Arguments: `{"command":`}})
	acc.mergeToolCall(chatToolCall{Function: chatToolCallFunc{Arguments: `"ls"}`}})

	slot := acc.toolCalls[0]
	if slot == nil {
		t.Fatal("slot 0 is nil after multi-delta sequence")
	}
	if slot.ID != "toolu_01" {
		t.Errorf("ID = %q, want %q", slot.ID, "toolu_01")
	}
	if slot.Function.Name != "bash" {
		t.Errorf("Name = %q, want %q", slot.Function.Name, "bash")
	}
	if got := slot.Function.Arguments; got != `{"command":"ls"}` {
		t.Errorf("Arguments = %q, want %q", got, `{"command":"ls"}`)
	}
}

func TestMergeToolCall_ArgOnlyFirstDelta(t *testing.T) {
	// Edge case: first delta has Arguments but no ID/Name.
	acc := newAccumulatedStreamState()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("mergeToolCall panicked on arg-only first delta: %v", r)
		}
	}()
	acc.mergeToolCall(chatToolCall{Function: chatToolCallFunc{Arguments: `{"a":1}`}})

	if acc.toolCalls[0] == nil {
		t.Fatal("slot 0 not created for arg-only first delta")
	}
	if got := acc.toolCalls[0].Function.Arguments; got != `{"a":1}` {
		t.Errorf("Arguments = %q, want %q", got, `{"a":1}`)
	}
}

// TestMergeToolCall_ParallelToolCalls verifies that two tool calls in
// the same SSE stream are routed to different slots by their `index`
// field, instead of being concatenated into slot 0.
func TestMergeToolCall_ParallelToolCalls(t *testing.T) {
	idx0, idx1 := 0, 1
	acc := newAccumulatedStreamState()

	// First tool call: id=call_a, name=read, args={"path":"/a"}
	acc.mergeToolCall(chatToolCall{Index: &idx0, ID: "call_a", Type: "function"})
	acc.mergeToolCall(chatToolCall{Index: &idx0, Function: chatToolCallFunc{Name: "read"}})
	acc.mergeToolCall(chatToolCall{Index: &idx0, Function: chatToolCallFunc{Arguments: `{"path":`}})
	acc.mergeToolCall(chatToolCall{Index: &idx0, Function: chatToolCallFunc{Arguments: `"/a"}`}})

	// Second tool call: id=call_b, name=bash, args={"command":"ls"}
	acc.mergeToolCall(chatToolCall{Index: &idx1, ID: "call_b", Type: "function"})
	acc.mergeToolCall(chatToolCall{Index: &idx1, Function: chatToolCallFunc{Name: "bash"}})
	acc.mergeToolCall(chatToolCall{Index: &idx1, Function: chatToolCallFunc{Arguments: `{"command":`}})
	acc.mergeToolCall(chatToolCall{Index: &idx1, Function: chatToolCallFunc{Arguments: `"ls"}`}})

	if acc.toolCalls[0] == nil {
		t.Fatal("slot 0 nil")
	}
	if acc.toolCalls[1] == nil {
		t.Fatal("slot 1 nil")
	}
	if acc.toolCalls[0].ID != "call_a" {
		t.Errorf("slot 0 ID = %q, want %q", acc.toolCalls[0].ID, "call_a")
	}
	if acc.toolCalls[1].ID != "call_b" {
		t.Errorf("slot 1 ID = %q, want %q", acc.toolCalls[1].ID, "call_b")
	}
	if got := acc.toolCalls[0].Function.Arguments; got != `{"path":"/a"}` {
		t.Errorf("slot 0 args = %q, want %q", got, `{"path":"/a"}`)
	}
	if got := acc.toolCalls[1].Function.Arguments; got != `{"command":"ls"}` {
		t.Errorf("slot 1 args = %q, want %q", got, `{"command":"ls"}`)
	}
	// The bug we fixed: make sure slot 0's args are NOT contaminated
	// by slot 1's fragments.
	if got := acc.toolCalls[0].Function.Arguments; got != `{"path":"/a"}` {
		t.Errorf("slot 0 contaminated: got %q", got)
	}
}
