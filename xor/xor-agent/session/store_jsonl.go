package session

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// JSONLStore
// ---------------------------------------------------------------------------

// JSONLStore implements SessionStore using JSONL files on disk.
//
// Directory layout:
//
//	<baseDir>/                        # default: ~/.xor/sessions
//	  <encoded-cwd-1>/               # URL-safe base64 of SHA-256(cwd)[:12]
//	    <session-id-a>.jsonl          # first line: session_header entry
//	    <session-id-b>.jsonl          # subsequent lines: entries
//	  <encoded-cwd-2>/
//	    <session-id-c>.jsonl
//
// Each session file is a JSONL (JSON Lines) file where each line is a
// complete JSON object representing one Entry. The first line is always
// a session_header entry containing version, cwd, and name metadata.
// Subsequent lines are message, model_change, compaction, etc. entries.
//
// Thread safety: a per-store mutex guards all file operations. Concurrent
// Append calls to different session files are NOT blocked — the lock is
// only held for the duration of the file open/append/close cycle for one
// session. Concurrent calls to the same session file are serialized.
//
// Append is O(1) (one line appended). Save is O(n) (full file rewrite).
type JSONLStore struct {
	baseDir string
	mu      sync.Mutex
}

// NewJSONLStore creates a JSONLStore rooted at baseDir.
// baseDir is typically ~/.xor/sessions (resolved from config).
// The directory is created on first write if it does not exist.
func NewJSONLStore(baseDir string) *JSONLStore {
	return &JSONLStore{baseDir: baseDir}
}

// ---------------------------------------------------------------------------
// SessionStore implementation
// ---------------------------------------------------------------------------

// Create creates a new session, writes the header entry, and returns the
// session. If parentID is non-empty, ParentID is recorded for tree tracking.
func (s *JSONLStore) Create(ctx context.Context, cwd string, parentID SessionID) (*Session, error) {
	sess := NewSession(cwd, parentID)
	if err := s.ensureDir(cwd); err != nil {
		return nil, fmt.Errorf("session create dir: %w", err)
	}
	header := sess.HeaderEntry()
	if err := s.writeEntries(sess.CWD, sess.ID, []Entry{header}); err != nil {
		return nil, fmt.Errorf("session create write: %w", err)
	}
	return sess, nil
}

// Open reads a complete session from disk. The file is parsed line by line.
// The first line must be a session_header entry (used for metadata); subsequent
// lines become Entries. The session's timestamps are derived from the header.
func (s *JSONLStore) Open(ctx context.Context, id SessionID) (*Session, error) {
	path, err := s.resolvePath(id)
	if err != nil {
		return nil, err
	}
	return s.readFile(path, id)
}

// Save performs a full rewrite of the session file. All entries are written
// as JSONL lines, with the session header as the first line. Use Save after
// compaction or when multiple entries have been modified in memory.
func (s *JSONLStore) Save(ctx context.Context, sess *Session) error {
	if err := s.ensureDir(sess.CWD); err != nil {
		return fmt.Errorf("session save dir: %w", err)
	}
	sess.UpdatedAt = time.Now().UTC()

	// Build the complete entry list: header + all entries.
	all := make([]Entry, 1, 1+len(sess.Entries))
	all[0] = sess.HeaderEntry()
	all = append(all, sess.Entries...)

	if err := s.writeEntries(sess.CWD, sess.ID, all); err != nil {
		return fmt.Errorf("session save write: %w", err)
	}
	return nil
}

// Append adds entries to the end of an existing session file without
// rewriting it. This is the fast-path for interactive use.
func (s *JSONLStore) Append(ctx context.Context, id SessionID, entries ...Entry) error {
	if len(entries) == 0 {
		return nil
	}

	// Resolve the path first (requires reading the existing header for cwd).
	path, _, err := s.resolveAndDiscoverCWD(id)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("session append open %s: %w", id, err)
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false)
	for _, entry := range entries {
		if entry.Timestamp.IsZero() {
			entry.Timestamp = time.Now().UTC()
		}
		if err := enc.Encode(entry); err != nil {
			return fmt.Errorf("session append encode %s: %w", id, err)
		}
	}
	return nil
}

// List returns lightweight session summaries for a given cwd, sorted newest
// first. Only the header line of each JSONL file is read (efficient).
func (s *JSONLStore) List(ctx context.Context, cwd string) ([]SessionSummary, error) {
	dirPath := s.dirForCwd(cwd)

	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := os.ReadDir(dirPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil // no sessions yet
		}
		return nil, fmt.Errorf("session list readdir %s: %w", dirPath, err)
	}

	var summaries []SessionSummary
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		fullPath := filepath.Join(dirPath, e.Name())
		summary, err := s.readSummary(fullPath)
		if err != nil {
			continue // skip corrupted files
		}
		summaries = append(summaries, summary)
	}

	// Sort newest first.
	sort.Slice(summaries, func(i, j int) bool {
		return summaries[i].UpdatedAt.After(summaries[j].UpdatedAt)
	})
	return summaries, nil
}

// Find searches sessions globally (all cwd directories) with optional filters.
func (s *JSONLStore) Find(ctx context.Context, filter SessionFilter) ([]SessionSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var all []SessionSummary

	// Walk all encoded-cwd directories under baseDir.
	baseEntries, err := os.ReadDir(s.baseDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("session find basedir: %w", err)
	}

	for _, de := range baseEntries {
		if !de.IsDir() {
			continue
		}
		dirPath := filepath.Join(s.baseDir, de.Name())

		fileEntries, err := os.ReadDir(dirPath)
		if err != nil {
			continue
		}
		for _, fe := range fileEntries {
			if fe.IsDir() || !strings.HasSuffix(fe.Name(), ".jsonl") {
				continue
			}
			fullPath := filepath.Join(dirPath, fe.Name())
			summary, err := s.readSummary(fullPath)
			if err != nil {
				continue
			}
			if matchFilter(summary, filter) {
				all = append(all, summary)
			}
		}
	}

	// Sort newest first.
	sort.Slice(all, func(i, j int) bool {
		return all[i].UpdatedAt.After(all[j].UpdatedAt)
	})

	if filter.Limit > 0 && len(all) > filter.Limit {
		all = all[:filter.Limit]
	}
	return all, nil
}

// Delete removes a session file from disk.
func (s *JSONLStore) Delete(ctx context.Context, id SessionID) error {
	path, err := s.resolvePath(id)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.Remove(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("session %s: not found", id)
		}
		return fmt.Errorf("session delete %s: %w", id, err)
	}
	return nil
}

// Recent returns the most recent session summary from any directory.
// This powers the --resume / auto-resume feature.
func (s *JSONLStore) Recent(ctx context.Context) (*SessionSummary, error) {
	all, err := s.Find(ctx, SessionFilter{Limit: 1})
	if err != nil {
		return nil, err
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("no sessions found")
	}
	return &all[0], nil
}

// ---------------------------------------------------------------------------
// Internal: read / write
// ---------------------------------------------------------------------------

// writeEntries encodes entries as JSONL and writes them to the session file,
// truncating any existing content. Must be called with baseDir already created.
func (s *JSONLStore) writeEntries(cwd string, id SessionID, entries []Entry) error {
	dirPath := s.dirForCwd(cwd)

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(dirPath, 0755); err != nil {
		return err
	}

	path := filepath.Join(dirPath, s.filename(id))
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false)
	for _, entry := range entries {
		if entry.Timestamp.IsZero() {
			entry.Timestamp = time.Now().UTC()
		}
		if err := enc.Encode(entry); err != nil {
			return err
		}
	}
	return nil
}

// readFile parses a JSONL file into a Session. The first line MUST be a
// session_header entry; subsequent lines become Entries. Line count for
// message entries is tracked as MessageCount.
func (s *JSONLStore) readFile(path string, id SessionID) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("session %s: not found", id)
		}
		return nil, fmt.Errorf("session open %s: %w", id, err)
	}
	defer f.Close()

	var sess *Session
	var entries []Entry
	lineNum := 0

	scanner := bufio.NewScanner(f)
	// Use a generous buffer for large entries.
	scanner.Buffer(make([]byte, 0, 1024*64), 1024*1024)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		lineNum++

		var entry Entry
		if err := json.Unmarshal(line, &entry); err != nil {
			return nil, fmt.Errorf("session %s line %d: parse error: %w", id, lineNum, err)
		}

		if entry.Kind == EntrySessionHeader {
			// First line: build the session from header metadata.
			version, cwd, name, err := entry.DecodeHeader()
			if err != nil {
				return nil, fmt.Errorf("session %s line %d: bad header: %w", id, lineNum, err)
			}
			sess = &Session{
				ID:        id,
				Version:   version,
				CWD:       cwd,
				Name:      name,
				CreatedAt: entry.Timestamp,
				UpdatedAt: entry.Timestamp,
				Entries:   make([]Entry, 0),
				Metadata:  make(map[string]any),
			}
			continue
		}

		if sess == nil {
			return nil, fmt.Errorf("session %s: missing header entry (line 1)", id)
		}

		entries = append(entries, entry)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("session %s read error: %w", id, err)
	}
	if sess == nil {
		return nil, fmt.Errorf("session %s: empty or missing header", id)
	}

	sess.Entries = entries
	if len(entries) > 0 {
		sess.LeafID = entries[len(entries)-1].ID
		sess.UpdatedAt = entries[len(entries)-1].Timestamp
	}
	return sess, nil
}

// readSummary reads only the first line of a JSONL file to extract a
// lightweight SessionSummary without loading all entries.
func (s *JSONLStore) readSummary(path string) (SessionSummary, error) {
	f, err := os.Open(path)
	if err != nil {
		return SessionSummary{}, err
	}
	defer f.Close()

	// Parse the session ID from the filename.
	id := sessionIDFromFilename(filepath.Base(path))

	reader := bufio.NewReader(f)
	line, err := reader.ReadBytes('\n')
	if err != nil && err != io.EOF {
		return SessionSummary{}, err
	}
	if len(line) == 0 {
		return SessionSummary{}, fmt.Errorf("empty session file: %s", path)
	}

	var entry Entry
	if err := json.Unmarshal(line, &entry); err != nil {
		return SessionSummary{}, err
	}
	if entry.Kind != EntrySessionHeader {
		return SessionSummary{}, fmt.Errorf("missing header: %s", path)
	}

	_, cwd, name, err := entry.DecodeHeader()
	if err != nil {
		return SessionSummary{}, err
	}

	// Count remaining lines (message entries).
	messageCount := 0
	for {
		more, err := reader.ReadBytes('\n')
		if err == io.EOF {
			if len(more) > 0 {
				messageCount++
			}
			break
		}
		if err != nil {
			break
		}
		messageCount++
	}

	return SessionSummary{
		ID:           id,
		Name:         name,
		CWD:          cwd,
		CreatedAt:    entry.Timestamp,
		UpdatedAt:    entry.Timestamp, // header timestamp; UpdatedAt refined by Open
		MessageCount: messageCount,
	}, nil
}

// ---------------------------------------------------------------------------
// Path / directory helpers
// ---------------------------------------------------------------------------

// resolvePath finds the full filesystem path for a session by searching all
// cwd directories under baseDir. Returns an error if not found.
func (s *JSONLStore) resolvePath(id SessionID) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	baseEntries, err := os.ReadDir(s.baseDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("session %s: not found", id)
		}
		return "", fmt.Errorf("session resolve %s: %w", id, err)
	}

	for _, de := range baseEntries {
		if !de.IsDir() {
			continue
		}
		dirPath := filepath.Join(s.baseDir, de.Name())
		candidate := filepath.Join(dirPath, s.filename(id))
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("session %s: not found", id)
}

// resolveAndDiscoverCWD resolves the path for a session AND decodes the cwd
// from the header. This is used by Append to ensure we write to the right
// directory without requiring the caller to pass cwd.
func (s *JSONLStore) resolveAndDiscoverCWD(id SessionID) (path, cwd string, err error) {
	path, err = s.resolvePath(id)
	if err != nil {
		return "", "", err
	}
	summary, err := s.readSummary(path)
	if err != nil {
		return "", "", fmt.Errorf("session %s: %w", id, err)
	}
	return path, summary.CWD, nil
}

// dirForCwd returns the encoded directory path for a given cwd.
func (s *JSONLStore) dirForCwd(cwd string) string {
	return filepath.Join(s.baseDir, encodeCwd(cwd))
}

// filename returns the JSONL filename for a session ID.
func (s *JSONLStore) filename(id SessionID) string {
	return fmt.Sprintf("%s.jsonl", id)
}

// ensureDir creates the encoded-cwd directory under baseDir if it doesn't exist.
func (s *JSONLStore) ensureDir(cwd string) error {
	dir := s.dirForCwd(cwd)
	return os.MkdirAll(dir, 0755)
}

// ---------------------------------------------------------------------------
// CWD encoding
// ---------------------------------------------------------------------------

// encodeCwd produces a safe, deterministic directory name from a working
// directory path. Uses SHA-256 truncated to 12 bytes, URL-safe base64
// encoded (16 characters, no padding). This avoids filesystem issues with
// special characters, long paths, or mount-point-sensitive paths.
//
//   encodeCwd("/home/user/project") → "abc123def456ghi7"
//   encodeCwd("/tmp/test spaces/!@#") → "xyz789uvw321rst4"
func encodeCwd(cwd string) string {
	h := sha256.Sum256([]byte(cwd))
	return strings.TrimRight(base64.URLEncoding.EncodeToString(h[:12]), "=")
}

// ---------------------------------------------------------------------------
// Filter matching
// ---------------------------------------------------------------------------

// matchFilter checks whether a SessionSummary matches all non-zero fields
// in the SessionFilter.
func matchFilter(summary SessionSummary, filter SessionFilter) bool {
	if filter.CWD != "" && summary.CWD != filter.CWD {
		return false
	}
	if filter.NamePrefix != "" && !strings.HasPrefix(summary.Name, filter.NamePrefix) {
		return false
	}
	if filter.IDPrefix != "" && !strings.HasPrefix(string(summary.ID), filter.IDPrefix) {
		return false
	}
	if !filter.Since.IsZero() && summary.UpdatedAt.Before(filter.Since) {
		return false
	}
	if !filter.Until.IsZero() && summary.UpdatedAt.After(filter.Until) {
		return false
	}
	return true
}

// sessionIDFromFilename extracts the SessionID from a filename like
// "sess_1234_5678.jsonl".
func sessionIDFromFilename(name string) SessionID {
	return SessionID(strings.TrimSuffix(name, ".jsonl"))
}
