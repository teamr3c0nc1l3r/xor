package session

import (
	"context"
	"time"
)

// ---------------------------------------------------------------------------
// SessionStore
// ---------------------------------------------------------------------------

// SessionStore persists session data and provides querying capabilities.
//
// Implementations:
//   - JSONLStore  — file-based storage using JSONL files on disk
//   - MemStore    — in-memory store for testing
//
// The Create/Open/Save/Append cycle:
//
//	store.Create(ctx, cwd, parentID)  → new session (writes header)
//	store.Append(ctx, id, entry)      → fast path: append one line
//	store.Save(ctx, session)          → full rewrite (after compaction)
//	store.Open(ctx, id)               → read all entries from disk
type SessionStore interface {
	// Create creates a new session, optionally branching from a parent.
	// It writes the session-header entry to storage and returns the session.
	Create(ctx context.Context, cwd string, parentID SessionID) (*Session, error)

	// Open loads a complete session from storage by ID, reconstructing all
	// entries from the JSONL file.
	Open(ctx context.Context, id SessionID) (*Session, error)

	// Save performs a full rewrite of the session file. Use after compaction
	// or when many entries have changed. For single-entry appends, prefer
	// Append (which avoids rewriting the entire file).
	Save(ctx context.Context, s *Session) error

	// Append adds entries to an existing session file without rewriting it.
	// This is the hot-path for interactive use.
	Append(ctx context.Context, id SessionID, entries ...Entry) error

	// List returns session summaries for a given working directory, newest
	// first. The summaries contain lightweight metadata (no entries loaded).
	List(ctx context.Context, cwd string) ([]SessionSummary, error)

	// Find searches sessions across all directories with optional filters.
	Find(ctx context.Context, filter SessionFilter) ([]SessionSummary, error)

	// Delete removes a session file from storage.
	Delete(ctx context.Context, id SessionID) error

	// Recent returns the most recent session summary globally, for auto-resume.
	Recent(ctx context.Context) (*SessionSummary, error)
}

// ---------------------------------------------------------------------------
// SessionSummary
// ---------------------------------------------------------------------------

// SessionSummary is a lightweight descriptor for listing sessions.
// It carries metadata but NOT the full entry list.
type SessionSummary struct {
	ID           SessionID `json:"id"`
	ParentID     SessionID `json:"parentId,omitempty"`
	Name         string    `json:"name,omitempty"`
	CWD          string    `json:"cwd"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
	MessageCount int       `json:"messageCount"`
}

// ---------------------------------------------------------------------------
// SessionFilter
// ---------------------------------------------------------------------------

// SessionFilter carries optional search criteria for SessionStore.Find().
type SessionFilter struct {
	// NamePrefix filters sessions whose Name starts with this value.
	NamePrefix string

	// IDPrefix filters sessions whose ID starts with this value.
	IDPrefix string

	// Cwd restricts results to sessions from this working directory.
	// When empty, all directories are searched.
	CWD string

	// Since filters to sessions updated at or after this time.
	Since time.Time

	// Until filters to sessions updated before or at this time.
	Until time.Time

	// Limit caps the number of results. 0 means no limit.
	Limit int
}
