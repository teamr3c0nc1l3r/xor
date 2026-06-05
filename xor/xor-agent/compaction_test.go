package xoragent

import (
	"context"
	"strings"
	"sync"
	"testing"

	xorllm "github.com/earendil-works/xor/xor-llm"
	"github.com/earendil-works/xor/xor-llm/mock"
	"github.com/earendil-works/xor/xor-agent/session"
)

// ---------------------------------------------------------------------------
// ShouldCompact tests
// ---------------------------------------------------------------------------

func TestShouldCompactBelowThreshold(t *testing.T) {
	cfg := CompactorConfig{
		Enabled:          true,
		ReserveTokens:    16384,
		KeepRecentTokens: 20000,
		ContextWindow:    131072,
	}
	c := NewCompactor(nil, "test-model", cfg, nil, nil)

	msgs := []xorllm.Message{
		xorllm.NewTextMessage(xorllm.RoleUser, "hi"),
		xorllm.NewTextMessage(xorllm.RoleAssistant, "hello"),
	}

	ok, total := c.ShouldCompact(msgs)
	if ok {
		t.Fatalf("ShouldCompact returned true for small message set (total=%d, threshold=%d)",
			total, cfg.ContextWindow-cfg.ReserveTokens)
	}
	if total <= 0 {
		t.Fatalf("expected positive token estimate, got %d", total)
	}
}

func TestShouldCompactOverThreshold(t *testing.T) {
	cfg := CompactorConfig{
		Enabled:          true,
		ReserveTokens:    16384,
		KeepRecentTokens: 20000,
		ContextWindow:    100,
	}
	c := NewCompactor(nil, "test-model", cfg, nil, nil)

	msgs := make([]xorllm.Message, 50)
	for i := range msgs {
		role := xorllm.RoleUser
		if i%2 == 1 {
			role = xorllm.RoleAssistant
		}
		msgs[i] = xorllm.NewTextMessage(role, "this message has enough content to exceed the tiny context window")
	}

	ok, total := c.ShouldCompact(msgs)
	if !ok {
		t.Fatalf("ShouldCompact returned false for large message set (total=%d, threshold=%d)",
			total, cfg.ContextWindow-cfg.ReserveTokens)
	}
	if total <= 0 {
		t.Fatalf("expected positive token estimate, got %d", total)
	}
}

func TestShouldCompactWhenDisabled(t *testing.T) {
	cfg := DefaultCompactorConfig()
	cfg.Enabled = false
	c := NewCompactor(nil, "test-model", cfg, nil, nil)

	msgs := []xorllm.Message{
		xorllm.NewTextMessage(xorllm.RoleUser, "hi"),
	}

	ok, total := c.ShouldCompact(msgs)
	if ok {
		t.Fatal("ShouldCompact should return false when compaction is disabled")
	}
	if total != 0 {
		t.Fatalf("expected 0 tokens when disabled, got %d", total)
	}
}

// ---------------------------------------------------------------------------
// EstimateTokens tests
// ---------------------------------------------------------------------------

func TestEstimateTokens(t *testing.T) {
	c := NewCompactor(nil, "test-model", DefaultCompactorConfig(), nil, nil)

	msgs := []xorllm.Message{
		xorllm.NewTextMessage(xorllm.RoleUser, strings.Repeat("a", 400)),
		xorllm.NewTextMessage(xorllm.RoleAssistant, strings.Repeat("b", 800)),
	}

	total := c.EstimateTokens(msgs)
	expected := (400 / 4) + (800 / 4) + (2 * 16)
	if total != expected {
		t.Fatalf("expected %d tokens, got %d", expected, total)
	}
}

func TestEstimateTokensEmpty(t *testing.T) {
	c := NewCompactor(nil, "test-model", DefaultCompactorConfig(), nil, nil)
	total := c.EstimateTokens(nil)
	if total != 0 {
		t.Fatalf("expected 0 tokens for nil messages, got %d", total)
	}
	total = c.EstimateTokens([]xorllm.Message{})
	if total != 0 {
		t.Fatalf("expected 0 tokens for empty messages, got %d", total)
	}
}

func TestEstimateTokensWithThinking(t *testing.T) {
	c := NewCompactor(nil, "test-model", DefaultCompactorConfig(), nil, nil)

	msgs := []xorllm.Message{
		{
			Role: xorllm.RoleAssistant,
			Content: []xorllm.ContentBlock{
				{Type: xorllm.ContentThinking, Thinking: "thinking text"},
				{Type: xorllm.ContentText, Text: "response text"},
			},
		},
	}

	total := c.EstimateTokens(msgs)
	expected := (13 / 4) + (12 / 4) + 16
	if total != expected {
		t.Fatalf("expected %d tokens, got %d", expected, total)
	}
}

// ---------------------------------------------------------------------------
// Compact tests — use keepTokens=0 to force full compaction
// ---------------------------------------------------------------------------

func makeLargeMsg(role xorllm.Role, content string) xorllm.Message {
	return xorllm.NewTextMessage(role, content+strings.Repeat(" ", 200))
}

func TestCompactWithLLM(t *testing.T) {
	llm := mock.New("test-mock",
		mock.WithResponse(func(ctx context.Context, req *xorllm.Request) (*xorllm.Response, error) {
			return &xorllm.Response{
				ID:    "mock-compact-1",
				Model: req.Model,
				Role:  xorllm.RoleAssistant,
				Content: []xorllm.ContentBlock{
					{Type: xorllm.ContentText, Text: "## Goal\nTest compaction\n\n## Progress\n### Done\n- Compacted messages\n\n## Key Decisions\n- Test: verify\n\n## Next Steps\n1. Verify\n\n## Files Read\n- test.go\n\n## Files Modified\n- test.go\n"},
				},
				StopReason: "stop",
			}, nil
		}),
	)

	// Use keepTokens=0 to force full compaction of all messages.
	cfg := CompactorConfig{
		Enabled:          true,
		ReserveTokens:    16384,
		KeepRecentTokens: 0,
		ContextWindow:    131072,
	}
	c := NewCompactor(llm, "test-model", cfg, nil, nil)

	msgs := []xorllm.Message{
		makeLargeMsg(xorllm.RoleUser, "first message"),
		makeLargeMsg(xorllm.RoleAssistant, "response"),
	}

	ctx := context.Background()
	result, summary, err := c.Compact(ctx, "", msgs)
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}

	// With keepTokens=0, all messages get compacted into one summary.
	if len(result) != 1 {
		t.Fatalf("expected 1 message (summary), got %d", len(result))
	}
	if result[0].Role != xorllm.RoleAssistant {
		t.Fatalf("expected summary role 'assistant', got %q", result[0].Role)
	}
	if !strings.Contains(result[0].Content[0].Text, "Compacted") {
		t.Fatal("expected summary message to contain 'Compacted'")
	}

	if summary == nil {
		t.Fatal("expected non-nil summary")
	}
	if summary.MessageCount != 2 {
		t.Fatalf("expected MessageCount=2, got %d", summary.MessageCount)
	}
	if summary.TokenCount <= 0 {
		t.Fatalf("expected positive TokenCount, got %d", summary.TokenCount)
	}
}

func TestCompactFallback(t *testing.T) {
	// No LLM → fallback used.
	cfg := CompactorConfig{
		Enabled:          true,
		ReserveTokens:    16384,
		KeepRecentTokens: 0, // force full compaction
		ContextWindow:    131072,
	}
	c := NewCompactor(nil, "test-model", cfg, nil, nil)

	msgs := []xorllm.Message{
		makeLargeMsg(xorllm.RoleUser, "old message"),
		makeLargeMsg(xorllm.RoleAssistant, "old response"),
		makeLargeMsg(xorllm.RoleUser, "recent"),
	}

	ctx := context.Background()
	result, summary, err := c.Compact(ctx, "", msgs)
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}

	// All messages compacted into one summary.
	if len(result) != 1 {
		t.Fatalf("expected 1 message, got %d", len(result))
	}
	if summary == nil {
		t.Fatal("expected non-nil summary")
	}
	if summary.MessageCount != 3 {
		t.Fatalf("expected MessageCount=3, got %d", summary.MessageCount)
	}
}

func TestCompactEmptyMessages(t *testing.T) {
	c := NewCompactor(nil, "test-model", DefaultCompactorConfig(), nil, nil)

	ctx := context.Background()

	result, summary, err := c.Compact(ctx, "", nil)
	if err != nil {
		t.Fatalf("Compact nil: %v", err)
	}
	if result != nil {
		t.Fatal("expected nil result for nil messages")
	}
	if summary != nil {
		t.Fatal("expected nil summary for nil messages")
	}

	result, summary, err = c.Compact(ctx, "", []xorllm.Message{})
	if err != nil {
		t.Fatalf("Compact empty: %v", err)
	}
	if len(result) != 0 {
		t.Fatalf("expected empty result, got %d messages", len(result))
	}
}

func TestCompactNoCompactionNeeded(t *testing.T) {
	cfg := CompactorConfig{
		Enabled:          true,
		ReserveTokens:    16384,
		KeepRecentTokens: 100000,
		ContextWindow:    131072,
	}
	c := NewCompactor(nil, "test-model", cfg, nil, nil)

	msgs := []xorllm.Message{
		xorllm.NewTextMessage(xorllm.RoleUser, "hi"),
		xorllm.NewTextMessage(xorllm.RoleAssistant, "hello"),
	}

	ctx := context.Background()
	result, summary, err := c.Compact(ctx, "", msgs)
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("expected 2 messages unchanged, got %d", len(result))
	}
	if summary == nil {
		t.Fatal("expected non-nil summary")
	}
	if summary.MessageCount != 0 {
		t.Fatalf("expected MessageCount=0, got %d", summary.MessageCount)
	}
}

func TestCompactPartialCompaction(t *testing.T) {
	// 3 turns: old (large) + recent (small). keepTokens fits only the last turn.
	cfg := CompactorConfig{
		Enabled:          true,
		ReserveTokens:    16384,
		KeepRecentTokens: 50,
		ContextWindow:    131072,
	}
	c := NewCompactor(nil, "test-model", cfg, nil, nil)

	// Turn 1 (old, large): messages 0,1 → will be compacted
	// Turn 2 (old, large): messages 2,3 → boundary turn, kept due to assistant overflow
	// Turn 3 (recent, small): messages 4,5 → fits within keepTokens
	msgs := []xorllm.Message{
		makeLargeMsg(xorllm.RoleUser, "first turn user"),
		makeLargeMsg(xorllm.RoleAssistant, "first turn asst"),
		makeLargeMsg(xorllm.RoleUser, "second turn user"),
		makeLargeMsg(xorllm.RoleAssistant, "second turn asst"),
		xorllm.NewTextMessage(xorllm.RoleUser, "tiny"),
		xorllm.NewTextMessage(xorllm.RoleAssistant, "tiny"),
	}

	ctx := context.Background()
	result, summary, err := c.Compact(ctx, "", msgs)
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}

	// Should have summary (turn 1 compacted) + remaining messages
	if len(result) <= 1 || len(result) > 6 {
		t.Fatalf("expected 2-5 messages after partial compaction, got %d", len(result))
	}
	if summary == nil {
		t.Fatal("expected non-nil summary")
	}
	if summary.MessageCount <= 0 {
		t.Fatalf("expected positive MessageCount for partial compaction, got %d", summary.MessageCount)
	}
}

func TestCompactWithFileTracker(t *testing.T) {
	ft := NewFileTracker()
	ft.TrackRead("main.go")
	ft.TrackModified("main.go")
	ft.TrackRead("utils.go")

	cfg := CompactorConfig{
		Enabled:          true,
		ReserveTokens:    16384,
		KeepRecentTokens: 0, // force compaction
		ContextWindow:    131072,
	}
	c := NewCompactor(nil, "test-model", cfg, nil, ft)

	msgs := []xorllm.Message{
		makeLargeMsg(xorllm.RoleUser, "file ops"),
		makeLargeMsg(xorllm.RoleAssistant, "processed"),
	}

	ctx := context.Background()
	_, _, err := c.Compact(ctx, "", msgs)
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}

	snap := ft.LastSnapshot()
	if len(snap.ReadFiles) == 0 {
		t.Fatal("expected ReadFiles in snapshot after compaction")
	}
	if len(snap.ModifiedFiles) == 0 {
		t.Fatal("expected ModifiedFiles in snapshot after compaction")
	}
}

// ---------------------------------------------------------------------------
// CompactionSummary tests
// ---------------------------------------------------------------------------

func TestCompactionSummaryFormat(t *testing.T) {
	s := &CompactionSummary{
		Goal:          "Implement feature X",
		Progress:      "## Progress\n### Done\n- [x] Designed API\n",
		Decisions:     []string{"Use Go channels", "SQLite for storage"},
		NextSteps:     []string{"Write tests", "Deploy"},
		FilesRead:     []string{"main.go", "handler.go"},
		FilesModified: []string{"main.go"},
		TokenCount:    1500,
		MessageCount:  12,
	}

	formatted := s.Format()
	checks := []string{
		"Conversation Summary (compacted)",
		"Goal:",
		"Implement feature X",
		"12 messages",
		"1500 tokens",
		"Key Decisions",
		"Use Go channels",
		"Next Steps",
		"Write tests",
		"Files Read",
		"main.go",
		"Files Modified",
	}
	for _, c := range checks {
		if !strings.Contains(formatted, c) {
			t.Fatalf("expected Format output to contain %q", c)
		}
	}
}

func TestCompactionSummaryFormatEmpty(t *testing.T) {
	s := &CompactionSummary{}
	formatted := s.Format()
	if !strings.Contains(formatted, "Conversation Summary") {
		t.Fatal("expected Format to produce content even for empty summary")
	}
}

func TestCompactionSummaryString(t *testing.T) {
	s := &CompactionSummary{
		Goal:          "Implement feature X",
		MessageCount:  12,
		TokenCount:    1500,
	}
	str := s.String()
	if !strings.Contains(str, "12") || !strings.Contains(str, "1500") {
		t.Fatalf("String() missing count info: %q", str)
	}
}

func TestCompactionSummaryStringNil(t *testing.T) {
	var s *CompactionSummary
	str := s.String()
	if str != "no compaction" {
		t.Fatalf("expected 'no compaction' for nil summary, got %q", str)
	}
}

// ---------------------------------------------------------------------------
// FileTracker tests
// ---------------------------------------------------------------------------

func TestFileTrackerTrackRead(t *testing.T) {
	ft := NewFileTracker()
	ft.TrackRead("main.go")
	ft.TrackRead("utils.go")
	ft.TrackRead("main.go") // duplicate

	snap := ft.Snapshot()
	if len(snap.ReadFiles) != 2 {
		t.Fatalf("expected 2 unique read files, got %d: %v", len(snap.ReadFiles), snap.ReadFiles)
	}
	if snap.ReadFiles[0] != "main.go" || snap.ReadFiles[1] != "utils.go" {
		t.Fatalf("unexpected read files: %v", snap.ReadFiles)
	}
}

func TestFileTrackerTrackModified(t *testing.T) {
	ft := NewFileTracker()
	ft.TrackModified("main.go")
	ft.TrackModified("main.go") // duplicate

	snap := ft.Snapshot()
	if len(snap.ModifiedFiles) != 1 {
		t.Fatalf("expected 1 modified file, got %d: %v", len(snap.ModifiedFiles), snap.ModifiedFiles)
	}
	if snap.ModifiedFiles[0] != "main.go" {
		t.Fatalf("unexpected modified files: %v", snap.ModifiedFiles)
	}
}

func TestFileTrackerSnapshot(t *testing.T) {
	ft := NewFileTracker()
	ft.TrackRead("z.go")
	ft.TrackRead("a.go")
	ft.TrackModified("m.go")

	snap := ft.Snapshot()
	if len(snap.ReadFiles) != 2 || snap.ReadFiles[0] != "a.go" || snap.ReadFiles[1] != "z.go" {
		t.Fatalf("expected sorted read files, got %v", snap.ReadFiles)
	}
	if len(snap.ModifiedFiles) != 1 || snap.ModifiedFiles[0] != "m.go" {
		t.Fatalf("unexpected modified files: %v", snap.ModifiedFiles)
	}
}

func TestFileTrackerClear(t *testing.T) {
	ft := NewFileTracker()
	ft.TrackRead("main.go")
	ft.TrackModified("main.go")
	ft.Clear()

	snap := ft.Snapshot()
	if len(snap.ReadFiles) != 0 {
		t.Fatalf("expected 0 read files after clear, got %d", len(snap.ReadFiles))
	}
	if len(snap.ModifiedFiles) != 0 {
		t.Fatalf("expected 0 modified files after clear, got %d", len(snap.ModifiedFiles))
	}
}

func TestFileTrackerMerge(t *testing.T) {
	ft := NewFileTracker()
	ft.Merge(FileOps{
		ReadFiles:     []string{"main.go", "utils.go"},
		ModifiedFiles: []string{"main.go"},
	})

	snap := ft.Snapshot()
	if len(snap.ReadFiles) != 2 {
		t.Fatalf("expected 2 read files after merge, got %d", len(snap.ReadFiles))
	}
	if len(snap.ModifiedFiles) != 1 {
		t.Fatalf("expected 1 modified file after merge, got %d", len(snap.ModifiedFiles))
	}

	ft.Merge(FileOps{
		ReadFiles: []string{"utils.go", "new.go"},
	})

	snap = ft.Snapshot()
	if len(snap.ReadFiles) != 3 {
		t.Fatalf("expected 3 read files after second merge, got %d: %v", len(snap.ReadFiles), snap.ReadFiles)
	}
}

func TestFileTrackerSnapshotCompaction(t *testing.T) {
	ft := NewFileTracker()
	ft.TrackRead("main.go")
	ft.TrackModified("main.go")
	ft.SnapshotCompaction()

	snap := ft.LastSnapshot()
	if len(snap.ReadFiles) != 1 || snap.ReadFiles[0] != "main.go" {
		t.Fatalf("unexpected last snapshot read files: %v", snap.ReadFiles)
	}
	if len(snap.ModifiedFiles) != 1 || snap.ModifiedFiles[0] != "main.go" {
		t.Fatalf("unexpected last snapshot modified files: %v", snap.ModifiedFiles)
	}

	ft.TrackRead("utils.go")
	current := ft.Snapshot()
	if len(current.ReadFiles) != 2 {
		t.Fatalf("expected 2 current read files, got %d", len(current.ReadFiles))
	}
	last := ft.LastSnapshot()
	if len(last.ReadFiles) != 1 {
		t.Fatalf("expected last snapshot to still have 1 read file, got %d", len(last.ReadFiles))
	}
}

func TestFileTrackerConcurrent(t *testing.T) {
	ft := NewFileTracker()
	var wg sync.WaitGroup

	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			ft.TrackRead("file.go")
			ft.TrackModified("mod.go")
		}(i)
	}
	wg.Wait()

	snap := ft.Snapshot()
	if len(snap.ReadFiles) != 1 {
		t.Fatalf("expected 1 read file after concurrent adds, got %d", len(snap.ReadFiles))
	}
	if len(snap.ModifiedFiles) != 1 {
		t.Fatalf("expected 1 modified file after concurrent adds, got %d", len(snap.ModifiedFiles))
	}
}

func TestFileTrackerConcurrentUniquePaths(t *testing.T) {
	ft := NewFileTracker()
	var wg sync.WaitGroup

	const n = 50
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			path := "file_" + strings.Repeat("x", n%20+1)
			ft.TrackRead(path)
			ft.TrackModified(path)
		}(i)
	}
	wg.Wait()

	snap := ft.Snapshot()
	if len(snap.ReadFiles) < 1 {
		t.Fatal("expected at least 1 read file")
	}
	if len(snap.ModifiedFiles) != len(snap.ReadFiles) {
		t.Fatalf("expected same count for read and modified, got read=%d mod=%d",
			len(snap.ReadFiles), len(snap.ModifiedFiles))
	}

	reads, mods := ft.Counts()
	if reads < 1 || mods < 1 {
		t.Fatalf("Counts: reads=%d mods=%d", reads, mods)
	}
}

// ---------------------------------------------------------------------------
// FindSplitPoint tests
// ---------------------------------------------------------------------------

func TestFindSplitPointAllFit(t *testing.T) {
	msgs := []xorllm.Message{
		xorllm.NewTextMessage(xorllm.RoleUser, "hi"),
		xorllm.NewTextMessage(xorllm.RoleAssistant, "hello"),
	}

	splitIdx, accumulated := findSplitPoint(msgs, 100000)
	if splitIdx != 0 {
		t.Fatalf("expected splitIdx=0 when all fit, got %d", splitIdx)
	}
	if accumulated <= 0 {
		t.Fatalf("expected positive accumulated tokens, got %d", accumulated)
	}
}

func TestFindSplitPointEmpty(t *testing.T) {
	splitIdx, accumulated := findSplitPoint(nil, 1000)
	if splitIdx != 0 {
		t.Fatalf("expected splitIdx=0 for nil, got %d", splitIdx)
	}
	if accumulated != 0 {
		t.Fatalf("expected accumulated=0 for nil, got %d", accumulated)
	}

	splitIdx, accumulated = findSplitPoint([]xorllm.Message{}, 1000)
	if splitIdx != 0 {
		t.Fatalf("expected splitIdx=0 for empty, got %d", splitIdx)
	}
	if accumulated != 0 {
		t.Fatalf("expected accumulated=0 for empty, got %d", accumulated)
	}
}

func TestFindSplitPointZeroKeep(t *testing.T) {
	msgs := []xorllm.Message{
		xorllm.NewTextMessage(xorllm.RoleUser, "hi"),
	}

	splitIdx, accumulated := findSplitPoint(msgs, 0)
	if splitIdx != len(msgs) {
		t.Fatalf("expected splitIdx=%d (all), got %d", len(msgs), splitIdx)
	}
	if accumulated != 0 {
		t.Fatalf("expected accumulated=0, got %d", accumulated)
	}
}

func TestFindSplitPointAtUserBoundary(t *testing.T) {
	// 3 turns. KeepRecentTokens fits only the last turn.
	// Turn 1 (idx 0-1): large → compacted
	// Turn 2 (idx 2-3): large → kept as overflow (assistant overflows, pulls in preceding user)
	// Turn 3 (idx 4-5): tiny → fits
	msgs := []xorllm.Message{
		makeLargeMsg(xorllm.RoleUser, "turn 1 user"),
		makeLargeMsg(xorllm.RoleAssistant, "turn 1 asst"),
		makeLargeMsg(xorllm.RoleUser, "turn 2 user"),
		makeLargeMsg(xorllm.RoleAssistant, "turn 2 asst"),
		xorllm.NewTextMessage(xorllm.RoleUser, "tiny"),
		xorllm.NewTextMessage(xorllm.RoleAssistant, "tiny"),
	}

	// KeepRecentTokens enough for the last turn (~2*17=34) + some margin.
	// Turn 2 assistant at index 3 will overflow (it's ~66 tokens with padding),
	// so turn 2 is kept as a unit. Turn 1 user at index 0 is the split boundary.
	splitIdx, accumulated := findSplitPoint(msgs, 50)

	// Should find a split at index 2 (start of turn 2, which is the overflow boundary).
	if splitIdx != 2 {
		t.Fatalf("expected splitIdx=2 (boundary at turn 2 start), got %d (accumulated=%d)",
			splitIdx, accumulated)
	}
	if accumulated <= 0 {
		t.Fatalf("expected positive accumulated tokens, got %d", accumulated)
	}
}

func TestFindSplitPointKeepsCompleteTurns(t *testing.T) {
	// 4 messages forming 2 turns.
	// Turn 1: messages 0-1 (large)
	// Turn 2: messages 2-3 (small)
	msgs := []xorllm.Message{
		makeLargeMsg(xorllm.RoleUser, "turn 1"),    // ~66 tokens
		makeLargeMsg(xorllm.RoleAssistant, "turn 1"), // ~66 tokens
		xorllm.NewTextMessage(xorllm.RoleUser, "keep"),   // ~17 tokens
		xorllm.NewTextMessage(xorllm.RoleAssistant, "keep"), // ~17 tokens
	}

	// KeepRecentTokens = 50 fits turn 2 (34 tokens).
	// At i=1 (assistant turn 1): acc=34+66=100 > 50 → not user, so add to acc
	// At i=0 (user turn 1): acc=100+66=166 > 50 → user at i=0, can't split. Fall through.
	// Result: splitIdx=0 (can't split because the overflow is assistant belonging to turn 1)
	splitIdx, accumulated := findSplitPoint(msgs, 50)
	if splitIdx != 0 {
		t.Fatalf("expected splitIdx=0 (no clean split when first turn overflows), got %d", splitIdx)
	}
	if accumulated <= 0 {
		t.Fatalf("expected positive accumulated, got %d", accumulated)
	}

	// With 3 turns, the overflow hits a user boundary at i>0.
	msgs3 := []xorllm.Message{
		makeLargeMsg(xorllm.RoleUser, "turn 1"),
		makeLargeMsg(xorllm.RoleAssistant, "turn 1"),
		makeLargeMsg(xorllm.RoleUser, "boundary"),
		makeLargeMsg(xorllm.RoleAssistant, "boundary"),
		xorllm.NewTextMessage(xorllm.RoleUser, "ok"),
		xorllm.NewTextMessage(xorllm.RoleAssistant, "ok"),
	}

	splitIdx2, acc2 := findSplitPoint(msgs3, 50)
	if splitIdx2 <= 0 {
		t.Fatalf("expected splitIdx > 0 with 3 turns, got %d (acc=%d)", splitIdx2, acc2)
	}
}

// ---------------------------------------------------------------------------
// Internal helper tests
// ---------------------------------------------------------------------------

func TestContainsRequiredSections(t *testing.T) {
	valid := "## Goal\n...\n## Progress\n...\n## Key Decisions\n...\n## Next Steps\n..."
	if !containsRequiredSections(valid) {
		t.Fatal("expected valid summary to pass check")
	}

	valid2 := "## Goal\n...\n## Progress\n...\n## Decisions\n...\n## Next Steps\n..."
	if !containsRequiredSections(valid2) {
		t.Fatal("expected summary with '## Decisions' to pass check")
	}

	invalid := "## Goal\n...\n## Progress\n..."
	if containsRequiredSections(invalid) {
		t.Fatal("expected incomplete summary to fail check")
	}
}

func TestWrapSummary(t *testing.T) {
	text := "some bare text"
	wrapped := wrapSummary(text)
	if !strings.Contains(wrapped, text) {
		t.Fatal("expected wrapped text to contain original text")
	}
	if !strings.Contains(wrapped, "## Goal") {
		t.Fatal("expected wrapped text to have ## Goal section")
	}
}

func TestExtractGoal(t *testing.T) {
	summary := "## Goal\nImplement feature X\n\n## Progress\n..."
	goal := extractGoal(summary)
	if goal != "Implement feature X" {
		t.Fatalf("expected 'Implement feature X', got %q", goal)
	}

	goal = extractGoal("some text without a goal")
	if goal != "Conversation continuation" {
		t.Fatalf("expected default goal, got %q", goal)
	}
}

func TestMessageText(t *testing.T) {
	m := xorllm.NewTextMessage(xorllm.RoleUser, "hello world")
	text := messageText(m)
	if text != "hello world" {
		t.Fatalf("expected 'hello world', got %q", text)
	}
}

func TestDefaultCompactorConfig(t *testing.T) {
	cfg := DefaultCompactorConfig()
	if !cfg.Enabled {
		t.Fatal("expected Enabled=true")
	}
	if cfg.ReserveTokens != 16384 {
		t.Fatalf("expected ReserveTokens=16384, got %d", cfg.ReserveTokens)
	}
	if cfg.KeepRecentTokens != 20000 {
		t.Fatalf("expected KeepRecentTokens=20000, got %d", cfg.KeepRecentTokens)
	}
	if cfg.ContextWindow != 131072 {
		t.Fatalf("expected ContextWindow=131072, got %d", cfg.ContextWindow)
	}
}

func TestNewCompactorPreservesConfig(t *testing.T) {
	cfg := CompactorConfig{
		Enabled:          true,
		ReserveTokens:    100,
		KeepRecentTokens: 0,
		ContextWindow:    500,
	}
	c := NewCompactor(nil, "test", cfg, nil, nil)
	if c.config.ReserveTokens != 100 {
		t.Fatalf("expected ReserveTokens=100, got %d", c.config.ReserveTokens)
	}
	if c.config.KeepRecentTokens != 0 {
		t.Fatalf("expected KeepRecentTokens=0, got %d", c.config.KeepRecentTokens)
	}
	if c.config.ContextWindow != 500 {
		t.Fatalf("expected ContextWindow=500, got %d", c.config.ContextWindow)
	}
	if !c.config.Enabled {
		t.Fatal("expected Enabled=true")
	}
}

// ---------------------------------------------------------------------------
// Integration tests
// ---------------------------------------------------------------------------

func TestCompactWithSessionStore(t *testing.T) {
	store, tmpDir := newTestStore(t)
	defer cleanupTestStore(tmpDir)

	ctx := context.Background()
	sess, err := store.Create(ctx, "/tmp/test", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	cfg := CompactorConfig{
		Enabled:          true,
		ReserveTokens:    16384,
		KeepRecentTokens: 0, // force compaction
		ContextWindow:    131072,
	}
	c := NewCompactor(nil, "test-model", cfg, store, nil)

	msgs := []xorllm.Message{
		makeLargeMsg(xorllm.RoleUser, "old"),
		makeLargeMsg(xorllm.RoleAssistant, "old"),
	}

	_, _, err = c.Compact(ctx, sess.ID, msgs)
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}

	loaded, err := store.Open(ctx, sess.ID)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	foundCompaction := false
	for _, e := range loaded.Entries {
		if e.Kind == session.EntryCompaction {
			foundCompaction = true
			break
		}
	}
	if !foundCompaction {
		t.Fatal("expected compaction entry in session store")
	}
}

func TestFileTrackerAcrossCompactions(t *testing.T) {
	ft := NewFileTracker()

	ft.TrackRead("main.go")
	ft.TrackModified("main.go")
	ft.SnapshotCompaction()

	ft.TrackRead("utils.go")
	ft.TrackModified("utils.go")
	ft.SnapshotCompaction()

	snap := ft.Snapshot()
	if len(snap.ReadFiles) != 2 {
		t.Fatalf("expected 2 read files across compactions, got %d: %v",
			len(snap.ReadFiles), snap.ReadFiles)
	}
	if len(snap.ModifiedFiles) != 2 {
		t.Fatalf("expected 2 modified files across compactions, got %d: %v",
			len(snap.ModifiedFiles), snap.ModifiedFiles)
	}
}

func TestShouldCompactIntegration(t *testing.T) {
	// Full integration: ShouldCompact + Compact cycle.
	llm := mock.New("test-mock",
		mock.WithResponse(func(ctx context.Context, req *xorllm.Request) (*xorllm.Response, error) {
			return &xorllm.Response{
				ID:    "mock",
				Model: req.Model,
				Role:  xorllm.RoleAssistant,
				Content: []xorllm.ContentBlock{
					{Type: xorllm.ContentText, Text: "## Goal\nTest\n\n## Progress\n### Done\n- Compacted\n\n## Key Decisions\n- Verified\n\n## Next Steps\n1. Done\n\n## Files Read\n-\n\n## Files Modified\n-\n"},
				},
				StopReason: "stop",
			}, nil
		}),
	)

	cfg := CompactorConfig{
		Enabled:          true,
		ReserveTokens:    100,
		KeepRecentTokens: 0, // compact all
		ContextWindow:    500,
	}
	c := NewCompactor(llm, "test-model", cfg, nil, nil)

	msg := makeLargeMsg(xorllm.RoleUser, "this message has enough content to exceed a small context window")
	msgs := []xorllm.Message{msg, msg, msg, msg, msg}

	ok, total := c.ShouldCompact(msgs)
	if !ok {
		t.Fatalf("ShouldCompact: expected true for 5 large messages (total=%d)", total)
	}

	ctx := context.Background()
	result, summary, err := c.Compact(ctx, "", msgs)
	if err != nil {
		t.Fatalf("Compact: %v", err)
	}
	if len(result) == 0 {
		t.Fatal("expected non-empty result after compact")
	}
	if summary == nil {
		t.Fatal("expected non-nil summary")
	}
	if summary.MessageCount <= 0 {
		t.Fatalf("expected positive MessageCount, got %d", summary.MessageCount)
	}
}

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

func newTestStore(t *testing.T) (*session.JSONLStore, string) {
	t.Helper()
	dir := t.TempDir()
	return session.NewJSONLStore(dir), dir
}

func cleanupTestStore(dir string) {
	// t.TempDir handles cleanup; this is a no-op for compatibility.
}
