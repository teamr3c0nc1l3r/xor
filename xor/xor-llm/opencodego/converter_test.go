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
