// Package session implements persistent session storage for xor.
//
// Sessions use JSONL (JSON Lines) format stored under
// ~/.xor/sessions/<encoded-cwd>/<session-id>.jsonl. Each file begins with
// a session_header entry carrying session metadata, followed by message,
// model_change, compaction, and other entry types. Tree branching is
// supported via parentId fields on each entry.
//
// A Session represents a conversation. Entries form a tree via ParentID,
// allowing branches (forked sub-conversations) and abandoned branch
// detection for compaction summarization.
//
// Session IDs are generated as UUIDv4 strings prefixed with "sess_".
package session

import (
	"encoding/json"
	"fmt"
	"time"

	xorllm "github.com/earendil-works/xor/xor-llm"
)

// ---------------------------------------------------------------------------
// SessionID
// ---------------------------------------------------------------------------

// SessionID is a unique identifier for a session.
type SessionID string

// String returns the string representation.
func (id SessionID) String() string { return string(id) }

// ---------------------------------------------------------------------------
// EntryType
// ---------------------------------------------------------------------------

// EntryType discriminates the kind of data in an Entry.
type EntryType string

const (
	// EntrySessionHeader is the first line of a JSONL file; carries session
	// metadata (cwd, version, created_at, etc.) inside the Data field.
	EntrySessionHeader EntryType = "session_header"

	// EntryMessage records a user or assistant message.
	EntryMessage EntryType = "message"

	// EntryModelChange records a model switch during the session.
	EntryModelChange EntryType = "model_change"

	// EntryThinkingChange records a thinking-mode toggle during the session.
	EntryThinkingChange EntryType = "thinking_change"

	// EntryCompaction marks a compaction event where older entries were
	// summarized into a single entry to reduce context window pressure.
	EntryCompaction EntryType = "compaction"

	// EntryBranchSummary records a summarization of an abandoned branch,
	// produced when the agent detects a fork that was not continued.
	EntryBranchSummary EntryType = "branch_summary"

	// EntrySessionInfo records arbitrary session-level metadata (e.g., tool
	// usage stats, error summaries, or user-settable notes).
	EntrySessionInfo EntryType = "session_info"
)

// ---------------------------------------------------------------------------
// Entry
// ---------------------------------------------------------------------------

// Entry is one JSONL line in the session file. Each entry has a type
// discriminator, tree position via ParentID, a timestamp, and type-specific
// data carried in the Data field (json.RawMessage).
//
// For EntryMessage entries, the Data field is a JSON-encoded xorllm.Message.
// For EntrySessionHeader, it carries session creation metadata. For other
// entry types, the Data shape is defined per-type below.
type Entry struct {
	ID        SessionID        `json:"id"`
	ParentID  SessionID        `json:"parentId,omitempty"`
	Kind      EntryType        `json:"kind"`
	Timestamp time.Time        `json:"timestamp"`
	Data      json.RawMessage  `json:"data,omitempty"`
}

// ---------------------------------------------------------------------------
// Session
// ---------------------------------------------------------------------------

// Session represents a conversation in memory.
//
// The Session is the unit of persistence. It holds a list of entries
// (messages and metadata events) that form a tree through ParentID links.
// The LeafID tracks which entry is the current tip of the active branch.
type Session struct {
	ID        SessionID        `json:"id"`
	ParentID  SessionID        `json:"parentId,omitempty"`
	Version   int              `json:"version"` // schema version
	CreatedAt time.Time        `json:"createdAt"`
	UpdatedAt time.Time        `json:"updatedAt"`
	CWD       string           `json:"cwd"`
	Name      string           `json:"name,omitempty"`
	Entries   []Entry          `json:"entries"`
	LeafID    SessionID        `json:"leafId,omitempty"`
	Metadata  map[string]any   `json:"metadata,omitempty"`
}

// NewSession creates a fresh Session with defaults.
// It generates a new session ID, records the current time, and initializes
// the entries slice. If parentID is non-empty, the session is recorded as a
// fork from an existing session.
func NewSession(cwd string, parentID SessionID) *Session {
	now := time.Now().UTC()
	return &Session{
		ID:        generateSessionID(),
		ParentID:  parentID,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
		CWD:       cwd,
		Entries:   make([]Entry, 0),
		Metadata:  make(map[string]any),
	}
}

// AppendEntry adds an entry to the session's in-memory list and updates the
// leaf and timestamp. It does NOT persist to disk — call SessionStore.Save
// or SessionStore.Append for that.
func (s *Session) AppendEntry(e Entry) {
	s.Entries = append(s.Entries, e)
	s.LeafID = e.ID
	s.UpdatedAt = time.Now().UTC()
}

// Messages returns all entries of kind EntryMessage, extracted into
// xorllm.Message values in insertion order. Entries with nil Data are
// skipped. This is the primary way to reconstruct the conversation history
// for feeding into an LLM provider.
func (s *Session) Messages() []xorllm.Message {
	var msgs []xorllm.Message
	for _, e := range s.Entries {
		if e.Kind != EntryMessage || len(e.Data) == 0 {
			continue
		}
		msg, err := e.DecodeMessage()
		if err != nil {
			continue
		}
		msgs = append(msgs, msg)
	}
	return msgs
}

// HeaderEntry builds the session-header Entry that is written as the first
// line of every JSONL session file. It carries the session's creation
// metadata so that the file is self-describing.
func (s *Session) HeaderEntry() Entry {
	data, _ := json.Marshal(map[string]any{
		"version": s.Version,
		"cwd":     s.CWD,
		"name":    s.Name,
	})
	return Entry{
		ID:        s.ID,
		Kind:      EntrySessionHeader,
		Timestamp: s.CreatedAt,
		Data:      data,
	}
}

// ---------------------------------------------------------------------------
// Entry encoding / decoding helpers
// ---------------------------------------------------------------------------

// headerFields is the JSON shape inside the session_header entry's Data.
type headerFields struct {
	Version int    `json:"version"`
	CWD     string `json:"cwd"`
	Name    string `json:"name,omitempty"`
}

// DecodeHeader extracts session metadata from a session_header Entry.
func (e Entry) DecodeHeader() (version int, cwd, name string, err error) {
	if e.Kind != EntrySessionHeader {
		return 0, "", "", fmt.Errorf("entry is not a session header (kind=%s)", e.Kind)
	}
	var h headerFields
	if err := json.Unmarshal(e.Data, &h); err != nil {
		return 0, "", "", err
	}
	return h.Version, h.CWD, h.Name, nil
}

// DecodeMessage extracts a xorllm.Message from a message Entry.
func (e Entry) DecodeMessage() (xorllm.Message, error) {
	if e.Kind != EntryMessage {
		return xorllm.Message{}, fmt.Errorf("entry is not a message (kind=%s)", e.Kind)
	}
	var msg xorllm.Message
	if err := json.Unmarshal(e.Data, &msg); err != nil {
		return xorllm.Message{}, err
	}
	return msg, nil
}

// ---------------------------------------------------------------------------
// Entry constructors
// ---------------------------------------------------------------------------

// SessionHeaderEntry creates a session_header Entry from a Session's metadata.
func SessionHeaderEntry(s *Session) Entry {
	return s.HeaderEntry()
}

// MessageEntry creates an Entry wrapping a xorllm.Message.
// The entry ID is auto-generated. parentID links this message in the tree.
func MessageEntry(parentID SessionID, msg xorllm.Message) Entry {
	data, _ := json.Marshal(msg)
	return Entry{
		ID:        entryID(),
		ParentID:  parentID,
		Kind:      EntryMessage,
		Timestamp: time.Now().UTC(),
		Data:      data,
	}
}

// ModelChangeEntry creates an Entry recording a model switch.
func ModelChangeEntry(parentID SessionID, oldModel, newModel string) Entry {
	data, _ := json.Marshal(map[string]string{
		"from": oldModel,
		"to":   newModel,
	})
	return Entry{
		ID:        entryID(),
		ParentID:  parentID,
		Kind:      EntryModelChange,
		Timestamp: time.Now().UTC(),
		Data:      data,
	}
}

// ThinkingChangeEntry creates an Entry recording a thinking-mode toggle.
func ThinkingChangeEntry(parentID SessionID, enabled bool) Entry {
	data, _ := json.Marshal(map[string]bool{"enabled": enabled})
	return Entry{
		ID:        entryID(),
		ParentID:  parentID,
		Kind:      EntryThinkingChange,
		Timestamp: time.Now().UTC(),
		Data:      data,
	}
}

// CompactionEntry creates an Entry marking a compaction event.
// summary is the condensed text that replaces the compacted entries.
func CompactionEntry(parentID SessionID, summary string, compactedCount int) Entry {
	data, _ := json.Marshal(map[string]any{
		"summary":        summary,
		"compactedCount": compactedCount,
	})
	return Entry{
		ID:        entryID(),
		ParentID:  parentID,
		Kind:      EntryCompaction,
		Timestamp: time.Now().UTC(),
		Data:      data,
	}
}

// BranchSummaryEntry creates an Entry summarizing an abandoned branch.
func BranchSummaryEntry(parentID SessionID, branchRootID SessionID, summary string) Entry {
	data, _ := json.Marshal(map[string]any{
		"branchRoot": branchRootID,
		"summary":    summary,
	})
	return Entry{
		ID:        entryID(),
		ParentID:  parentID,
		Kind:      EntryBranchSummary,
		Timestamp: time.Now().UTC(),
		Data:      data,
	}
}

// ---------------------------------------------------------------------------
// ID generation
// ---------------------------------------------------------------------------

var idCounter int64 // global counter for uniqueness within the process

// generateSessionID creates a unique session ID.
func generateSessionID() SessionID {
	return SessionID(fmt.Sprintf("sess_%d_%d", time.Now().UnixNano(), idCounter))
}

// entryID creates a unique entry ID.
func entryID() SessionID {
	idCounter++
	return SessionID(fmt.Sprintf("e_%d_%d", time.Now().UnixNano(), idCounter))
}
