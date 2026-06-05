package session

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	xorllm "github.com/earendil-works/xor/xor-llm"
)

// ---------------------------------------------------------------------------
// Session & Entry tests
// ---------------------------------------------------------------------------

func TestNewSession(t *testing.T) {
	s := NewSession("/tmp/test", "")
	if s.ID == "" {
		t.Fatal("expected non-empty session ID")
	}
	if s.Version != 1 {
		t.Fatalf("expected version 1, got %d", s.Version)
	}
	if s.CWD != "/tmp/test" {
		t.Fatalf("expected CWD /tmp/test, got %q", s.CWD)
	}
	if s.CreatedAt.IsZero() {
		t.Fatal("expected non-zero CreatedAt")
	}
	if s.UpdatedAt.IsZero() {
		t.Fatal("expected non-zero UpdatedAt")
	}
	if len(s.Entries) != 0 {
		t.Fatalf("expected 0 entries, got %d", len(s.Entries))
	}
	if s.Metadata == nil {
		t.Fatal("expected non-nil Metadata")
	}
}

func TestNewSessionWithParent(t *testing.T) {
	parentID := SessionID("parent_123")
	s := NewSession("/tmp/test", parentID)
	if s.ParentID != parentID {
		t.Fatalf("expected ParentID %q, got %q", parentID, s.ParentID)
	}
}

func TestSessionAppendEntry(t *testing.T) {
	s := NewSession("/tmp/test", "")
	if len(s.Entries) != 0 {
		t.Fatalf("expected 0 entries initially")
	}

	msg := xorllm.NewTextMessage(xorllm.RoleUser, "hello")
	e := MessageEntry(s.LeafID, msg)
	s.AppendEntry(e)

	if len(s.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(s.Entries))
	}
	if s.LeafID != e.ID {
		t.Fatalf("expected LeafID %q, got %q", e.ID, s.LeafID)
	}
}

func TestSessionMessages(t *testing.T) {
	s := NewSession("/tmp/test", "")

	// Append two messages.
	msg1 := xorllm.NewTextMessage(xorllm.RoleUser, "hello")
	msg2 := xorllm.NewTextMessage(xorllm.RoleAssistant, "hi there")
	s.AppendEntry(MessageEntry("", msg1))
	s.AppendEntry(MessageEntry(s.LeafID, msg2))

	msgs := s.Messages()
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(msgs))
	}
	if msgs[0].Role != xorllm.RoleUser || msgs[0].Content[0].Text != "hello" {
		t.Fatalf("unexpected first message: %+v", msgs[0])
	}
	if msgs[1].Role != xorllm.RoleAssistant || msgs[1].Content[0].Text != "hi there" {
		t.Fatalf("unexpected second message: %+v", msgs[1])
	}
}

func TestSessionMessagesSkipsNonMessageEntries(t *testing.T) {
	s := NewSession("/tmp/test", "")

	msg1 := xorllm.NewTextMessage(xorllm.RoleUser, "hello")
	s.AppendEntry(MessageEntry("", msg1))
	s.AppendEntry(ModelChangeEntry(s.LeafID, "model-a", "model-b"))

	msgs := s.Messages()
	if len(msgs) != 1 {
		t.Fatalf("expected 1 message (skipping model_change), got %d", len(msgs))
	}
}

func TestHeaderEntry(t *testing.T) {
	s := NewSession("/tmp/test", "")
	s.Name = "my-session"
	h := s.HeaderEntry()

	if h.Kind != EntrySessionHeader {
		t.Fatalf("expected header kind, got %q", h.Kind)
	}
	if h.ID != s.ID {
		t.Fatalf("expected header ID %q, got %q", s.ID, h.ID)
	}

	version, cwd, name, err := h.DecodeHeader()
	if err != nil {
		t.Fatalf("DecodeHeader: %v", err)
	}
	if version != 1 {
		t.Fatalf("expected version 1, got %d", version)
	}
	if cwd != "/tmp/test" {
		t.Fatalf("expected cwd /tmp/test, got %q", cwd)
	}
	if name != "my-session" {
		t.Fatalf("expected name 'my-session', got %q", name)
	}
}

func TestEntryConstructors(t *testing.T) {
	parentID := SessionID("e_parent")

	// MessageEntry
	msg := xorllm.NewTextMessage(xorllm.RoleUser, "test")
	e := MessageEntry(parentID, msg)
	if e.Kind != EntryMessage {
		t.Fatalf("expected message kind, got %q", e.Kind)
	}
	if e.ParentID != parentID {
		t.Fatalf("expected ParentID %q, got %q", parentID, e.ParentID)
	}
	decoded, err := e.DecodeMessage()
	if err != nil {
		t.Fatalf("DecodeMessage: %v", err)
	}
	if decoded.Role != xorllm.RoleUser || decoded.Content[0].Text != "test" {
		t.Fatalf("unexpected decoded message: %+v", decoded)
	}

	// ModelChangeEntry
	e2 := ModelChangeEntry(parentID, "old", "new")
	if e2.Kind != EntryModelChange {
		t.Fatalf("expected model_change kind, got %q", e2.Kind)
	}

	// ThinkingChangeEntry
	e3 := ThinkingChangeEntry(parentID, true)
	if e3.Kind != EntryThinkingChange {
		t.Fatalf("expected thinking_change kind, got %q", e3.Kind)
	}

	// CompactionEntry
	e4 := CompactionEntry(parentID, "compacted 10 messages", 10)
	if e4.Kind != EntryCompaction {
		t.Fatalf("expected compaction kind, got %q", e4.Kind)
	}

	// BranchSummaryEntry
	e5 := BranchSummaryEntry(parentID, SessionID("branch_root"), "branch summary")
	if e5.Kind != EntryBranchSummary {
		t.Fatalf("expected branch_summary kind, got %q", e5.Kind)
	}
}

// ---------------------------------------------------------------------------
// JSONLStore tests
// ---------------------------------------------------------------------------

func newTestStore(t *testing.T) (*JSONLStore, string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "xor-session-test-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	return NewJSONLStore(dir), dir
}

func TestCreateAndOpen(t *testing.T) {
	store, tmpDir := newTestStore(t)
	defer os.RemoveAll(tmpDir)

	ctx := context.Background()
	cwd := "/tmp/test-project"

	sess, err := store.Create(ctx, cwd, "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if sess.ID == "" {
		t.Fatal("expected non-empty session ID")
	}
	if sess.CWD != cwd {
		t.Fatalf("expected CWD %q, got %q", cwd, sess.CWD)
	}

	// Verify file exists.
	encoded := encodeCwd(cwd)
	expectedPath := filepath.Join(tmpDir, encoded, string(sess.ID)+".jsonl")
	if _, err := os.Stat(expectedPath); err != nil {
		t.Fatalf("expected file at %s: %v", expectedPath, err)
	}

	// Open the session.
	loaded, err := store.Open(ctx, sess.ID)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if loaded.ID != sess.ID {
		t.Fatalf("expected ID %q, got %q", sess.ID, loaded.ID)
	}
	if loaded.CWD != cwd {
		t.Fatalf("expected CWD %q, got %q", cwd, loaded.CWD)
	}
	if len(loaded.Entries) != 0 {
		t.Fatalf("expected 0 entries, got %d", len(loaded.Entries))
	}
}

func TestCreateBranch(t *testing.T) {
	store, tmpDir := newTestStore(t)
	defer os.RemoveAll(tmpDir)

	ctx := context.Background()
	parent := SessionID("parent_sess")

	sess, err := store.Create(ctx, "/tmp/branch-test", parent)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if sess.ParentID != parent {
		t.Fatalf("expected ParentID %q, got %q", parent, sess.ParentID)
	}
}

func TestSaveAndAppend(t *testing.T) {
	store, tmpDir := newTestStore(t)
	defer os.RemoveAll(tmpDir)

	ctx := context.Background()
	sess, err := store.Create(ctx, "/tmp/save-test", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Append a message entry.
	msg1 := xorllm.NewTextMessage(xorllm.RoleUser, "first message")
	e1 := MessageEntry(sess.LeafID, msg1)
	if err := store.Append(ctx, sess.ID, e1); err != nil {
		t.Fatalf("Append: %v", err)
	}

	// Open and verify.
	loaded, err := store.Open(ctx, sess.ID)
	if err != nil {
		t.Fatalf("Open after append: %v", err)
	}
	if len(loaded.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(loaded.Entries))
	}
	msgs := loaded.Messages()
	if len(msgs) != 1 || msgs[0].Content[0].Text != "first message" {
		t.Fatalf("unexpected messages: %+v", msgs)
	}

	// Append a second message.
	msg2 := xorllm.NewTextMessage(xorllm.RoleAssistant, "second message")
	e2 := MessageEntry(loaded.LeafID, msg2)
	if err := store.Append(ctx, sess.ID, e2); err != nil {
		t.Fatalf("Append second: %v", err)
	}

	// Open and verify both messages.
	loaded2, err := store.Open(ctx, sess.ID)
	if err != nil {
		t.Fatalf("Open after second append: %v", err)
	}
	if len(loaded2.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(loaded2.Entries))
	}

	// Test Save (full rewrite).
	loaded2.Name = "renamed"
	if err := store.Save(ctx, loaded2); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded3, err := store.Open(ctx, sess.ID)
	if err != nil {
		t.Fatalf("Open after save: %v", err)
	}
	if loaded3.Name != "renamed" {
		t.Fatalf("expected name 'renamed', got %q", loaded3.Name)
	}
	if len(loaded3.Entries) != 2 {
		t.Fatalf("expected 2 entries after save, got %d", len(loaded3.Entries))
	}
}

func TestAppendMultiple(t *testing.T) {
	store, tmpDir := newTestStore(t)
	defer os.RemoveAll(tmpDir)

	ctx := context.Background()
	sess, err := store.Create(ctx, "/tmp/multi-append", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Append multiple entries at once.
	msg1 := xorllm.NewTextMessage(xorllm.RoleUser, "msg1")
	msg2 := xorllm.NewTextMessage(xorllm.RoleAssistant, "msg2")
	e1 := MessageEntry(sess.LeafID, msg1)
	e2 := MessageEntry(e1.ID, msg2)

	if err := store.Append(ctx, sess.ID, e1, e2); err != nil {
		t.Fatalf("Append multiple: %v", err)
	}

	loaded, err := store.Open(ctx, sess.ID)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(loaded.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(loaded.Entries))
	}
}

func TestList(t *testing.T) {
	store, tmpDir := newTestStore(t)
	defer os.RemoveAll(tmpDir)

	ctx := context.Background()
	cwd := "/tmp/list-test"

	// Create two sessions for the same cwd.
	sess1, err := store.Create(ctx, cwd, "")
	if err != nil {
		t.Fatalf("Create 1: %v", err)
	}
	time.Sleep(time.Millisecond) // ensure different UpdatedAt
	sess2, err := store.Create(ctx, cwd, "")
	if err != nil {
		t.Fatalf("Create 2: %v", err)
	}
	_ = sess1

	summaries, err := store.List(ctx, cwd)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(summaries) != 2 {
		t.Fatalf("expected 2 summaries, got %d", len(summaries))
	}

	// Newest first.
	if summaries[0].ID != sess2.ID {
		t.Fatalf("expected newest first: got %q then %q", summaries[0].ID, summaries[1].ID)
	}
}

func TestListDifferentCWD(t *testing.T) {
	store, tmpDir := newTestStore(t)
	defer os.RemoveAll(tmpDir)

	ctx := context.Background()

	store.Create(ctx, "/tmp/project-a", "")
	store.Create(ctx, "/tmp/project-b", "")

	// List only project-a.
	summaries, err := store.List(ctx, "/tmp/project-a")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(summaries) != 1 {
		t.Fatalf("expected 1 summary for project-a, got %d", len(summaries))
	}
}

func TestFind(t *testing.T) {
	store, tmpDir := newTestStore(t)
	defer os.RemoveAll(tmpDir)

	ctx := context.Background()

	sess, err := store.Create(ctx, "/tmp/find-test", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Find by ID prefix.
	results, err := store.Find(ctx, SessionFilter{IDPrefix: string(sess.ID[:10])})
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result by ID prefix, got %d", len(results))
	}

	// Find by CWD.
	results2, err := store.Find(ctx, SessionFilter{CWD: "/tmp/find-test"})
	if err != nil {
		t.Fatalf("Find by CWD: %v", err)
	}
	if len(results2) != 1 {
		t.Fatalf("expected 1 result by CWD, got %d", len(results2))
	}

	// Find non-matching CWD.
	results3, err := store.Find(ctx, SessionFilter{CWD: "/tmp/nowhere"})
	if err != nil {
		t.Fatalf("Find non-matching: %v", err)
	}
	if len(results3) != 0 {
		t.Fatalf("expected 0 results, got %d", len(results3))
	}

	// Opening with name set.
	_ = sess // the session, we didn't set Name, but that's fine
}

func TestDelete(t *testing.T) {
	store, tmpDir := newTestStore(t)
	defer os.RemoveAll(tmpDir)

	ctx := context.Background()
	sess, err := store.Create(ctx, "/tmp/delete-test", "")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Delete it.
	if err := store.Delete(ctx, sess.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	// Verify it's gone.
	if _, err := store.Open(ctx, sess.ID); err == nil {
		t.Fatal("expected error opening deleted session")
	}

	// List should be empty.
	summaries, err := store.List(ctx, "/tmp/delete-test")
	if err != nil {
		t.Fatalf("List after delete: %v", err)
	}
	if len(summaries) != 0 {
		t.Fatalf("expected 0 summaries after delete, got %d", len(summaries))
	}
}

func TestDeleteNotFound(t *testing.T) {
	store, tmpDir := newTestStore(t)
	defer os.RemoveAll(tmpDir)

	ctx := context.Background()
	if err := store.Delete(ctx, SessionID("nonexistent")); err == nil {
		t.Fatal("expected error deleting nonexistent session")
	}
}

func TestRecent(t *testing.T) {
	store, tmpDir := newTestStore(t)
	defer os.RemoveAll(tmpDir)

	ctx := context.Background()

	// No sessions yet.
	_, err := store.Recent(ctx)
	if err == nil {
		t.Fatal("expected error for Recent on empty store")
	}

	// Create first session.
	sess1, err := store.Create(ctx, "/tmp/recent-a", "")
	if err != nil {
		t.Fatalf("Create 1: %v", err)
	}
	time.Sleep(2 * time.Millisecond)

	// Create second session — should be more recent.
	sess2, err := store.Create(ctx, "/tmp/recent-b", "")
	if err != nil {
		t.Fatalf("Create 2: %v", err)
	}
	_ = sess1

	recent, err := store.Recent(ctx)
	if err != nil {
		t.Fatalf("Recent: %v", err)
	}
	if recent.ID != sess2.ID {
		t.Fatalf("expected recent session %q, got %q", sess2.ID, recent.ID)
	}
	if recent.CWD != "/tmp/recent-b" {
		t.Fatalf("expected CWD /tmp/recent-b, got %q", recent.CWD)
	}
}

func TestOpenNonExistent(t *testing.T) {
	store, tmpDir := newTestStore(t)
	defer os.RemoveAll(tmpDir)

	ctx := context.Background()
	_, err := store.Open(ctx, SessionID("does_not_exist"))
	if err == nil {
		t.Fatal("expected error opening nonexistent session")
	}
}

func TestEncodeCwdDeterministic(t *testing.T) {
	a := encodeCwd("/home/user/project")
	b := encodeCwd("/home/user/project")
	if a != b {
		t.Fatalf("expected deterministic encoding: %q vs %q", a, b)
	}
}

func TestEncodeCwdDifferent(t *testing.T) {
	a := encodeCwd("/home/user/project")
	b := encodeCwd("/home/user/different")
	if a == b {
		t.Fatal("expected different cwds to produce different encodings")
	}
}

func TestEncodeCwdSpecialChars(t *testing.T) {
	encoded := encodeCwd("/tmp/special chars/!@#$%^&*()")
	if encoded == "" {
		t.Fatal("expected non-empty encoding for special chars")
	}
	// Should be URL-safe (no / or + characters after TrimRight of =).
	for _, c := range encoded {
		if c == '/' || c == '+' || c == '=' {
			t.Fatalf("URL-unsafe character %c in encoding %q", c, encoded)
		}
	}
}

// ---------------------------------------------------------------------------
// TreeBuilder tests
// ---------------------------------------------------------------------------

func TestTreeBuilderRoots(t *testing.T) {
	rootID := SessionID("root")
	entries := []Entry{
		{ID: rootID, Kind: EntrySessionHeader, ParentID: ""},
		{ID: "e1", Kind: EntryMessage, ParentID: rootID},
		{ID: "e2", Kind: EntryMessage, ParentID: "e1"},
	}
	tb := NewTreeBuilder(entries)
	roots := tb.Roots()
	if len(roots) != 1 {
		t.Fatalf("expected 1 root, got %d", len(roots))
	}
	if roots[0].ID != rootID {
		t.Fatalf("expected root ID %q, got %q", rootID, roots[0].ID)
	}
}

func TestTreeBuilderAncestors(t *testing.T) {
	rootID := SessionID("root")
	entries := []Entry{
		{ID: rootID, Kind: EntrySessionHeader, ParentID: ""},
		{ID: "e1", Kind: EntryMessage, ParentID: rootID},
		{ID: "e2", Kind: EntryMessage, ParentID: "e1"},
		{ID: "e3", Kind: EntryMessage, ParentID: "e2"},
	}
	tb := NewTreeBuilder(entries)

	ancestors := tb.Ancestors("e3")
	if len(ancestors) != 3 {
		t.Fatalf("expected 3 ancestors of e3 (root→e1→e2), got %d: %v", len(ancestors), ancestors)
	}
	if ancestors[0].ID != rootID {
		t.Fatalf("expected first ancestor root, got %q", ancestors[0].ID)
	}
	if ancestors[1].ID != "e1" {
		t.Fatalf("expected second ancestor e1, got %q", ancestors[1].ID)
	}
	if ancestors[2].ID != "e2" {
		t.Fatalf("expected third ancestor e2, got %q", ancestors[2].ID)
	}
}

func TestTreeBuilderAncestorsRoot(t *testing.T) {
	rootID := SessionID("root")
	entries := []Entry{
		{ID: rootID, Kind: EntrySessionHeader, ParentID: ""},
	}
	tb := NewTreeBuilder(entries)
	if ancestors := tb.Ancestors(rootID); len(ancestors) != 0 {
		t.Fatalf("expected 0 ancestors for root, got %d", len(ancestors))
	}
}

func TestTreeBuilderAncestorsNotFound(t *testing.T) {
	entries := []Entry{{ID: "e1", Kind: EntryMessage, ParentID: ""}}
	tb := NewTreeBuilder(entries)
	if ancestors := tb.Ancestors("nonexistent"); ancestors != nil {
		t.Fatal("expected nil for nonexistent entry")
	}
}

func TestTreeBuilderBranch(t *testing.T) {
	rootID := SessionID("root")
	entries := []Entry{
		{ID: rootID, Kind: EntrySessionHeader, ParentID: ""},
		{ID: "e1", Kind: EntryMessage, ParentID: rootID},
		{ID: "e2", Kind: EntryMessage, ParentID: "e1"},
	}
	tb := NewTreeBuilder(entries)

	branch := tb.Branch("e2")
	if len(branch) != 3 {
		t.Fatalf("expected 3 entries in branch, got %d", len(branch))
	}
	if branch[0].ID != rootID || branch[1].ID != "e1" || branch[2].ID != "e2" {
		t.Fatalf("unexpected branch order: %v", branch)
	}
}

func TestTreeBuilderChildren(t *testing.T) {
	rootID := SessionID("root")
	entries := []Entry{
		{ID: rootID, Kind: EntrySessionHeader, ParentID: ""},
		{ID: "e1", Kind: EntryMessage, ParentID: rootID},
		{ID: "e2", Kind: EntryMessage, ParentID: rootID}, // sibling
	}
	tb := NewTreeBuilder(entries)

	children := tb.Children(rootID)
	if len(children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(children))
	}
}

func TestTreeBuilderChildrenNone(t *testing.T) {
	entries := []Entry{{ID: "e1", Kind: EntryMessage, ParentID: ""}}
	tb := NewTreeBuilder(entries)
	if children := tb.Children("e1"); len(children) != 0 {
		t.Fatalf("expected 0 children for leaf, got %d", len(children))
	}
}

func TestTreeBuilderAbandonedBranches(t *testing.T) {
	// Build a tree with an abandoned branch:
	// root → e1 → e2 (active path, leaf = e2)
	//      ↘ e3 → e4 (abandoned)
	rootID := SessionID("root")
	entries := []Entry{
		{ID: rootID, Kind: EntrySessionHeader, ParentID: ""},
		{ID: "e1", Kind: EntryMessage, ParentID: rootID},
		{ID: "e2", Kind: EntryMessage, ParentID: "e1"},   // leaf
		{ID: "e3", Kind: EntryMessage, ParentID: rootID}, // fork from root
		{ID: "e4", Kind: EntryMessage, ParentID: "e3"},
	}
	tb := NewTreeBuilder(entries)

	abandoned := tb.AbandonedBranches("e2")
	if len(abandoned) != 1 {
		t.Fatalf("expected 1 abandoned branch, got %d", len(abandoned))
	}
	if len(abandoned[0]) != 2 {
		t.Fatalf("expected 2 entries in abandoned branch (e3, e4), got %d", len(abandoned[0]))
	}
	if abandoned[0][0].ID != "e3" || abandoned[0][1].ID != "e4" {
		t.Fatalf("unexpected abandoned branch: %v", abandoned[0])
	}
}

func TestTreeBuilderAbandonedBranchesNone(t *testing.T) {
	// Linear chain — no abandoned branches.
	entries := []Entry{
		{ID: "root", Kind: EntrySessionHeader, ParentID: ""},
		{ID: "e1", Kind: EntryMessage, ParentID: "root"},
		{ID: "e2", Kind: EntryMessage, ParentID: "e1"},
	}
	tb := NewTreeBuilder(entries)
	abandoned := tb.AbandonedBranches("e2")
	if len(abandoned) != 0 {
		t.Fatalf("expected 0 abandoned branches for linear chain, got %d", len(abandoned))
	}
}

func TestTreeBuilderAbandonedBranchesEmptyLeaf(t *testing.T) {
	entries := []Entry{{ID: "e1", Kind: EntryMessage, ParentID: ""}}
	tb := NewTreeBuilder(entries)
	if abandoned := tb.AbandonedBranches(""); abandoned != nil {
		t.Fatal("expected nil for empty leaf ID")
	}
}

func TestTreeBuilderAbandonedBranchesLeafNotFound(t *testing.T) {
	entries := []Entry{{ID: "e1", Kind: EntryMessage, ParentID: ""}}
	tb := NewTreeBuilder(entries)
	if abandoned := tb.AbandonedBranches("nonexistent"); abandoned != nil {
		t.Fatal("expected nil for nonexistent leaf")
	}
}
