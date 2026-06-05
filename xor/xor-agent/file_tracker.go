package xoragent

import (
	"sort"
	"sync"
)

// ---------------------------------------------------------------------------
// FileOps
// ---------------------------------------------------------------------------

// FileOps is a snapshot of accumulated file operations.
type FileOps struct {
	ReadFiles     []string `json:"readFiles"`
	ModifiedFiles []string `json:"modifiedFiles"`
}

// ---------------------------------------------------------------------------
// FileTracker
// ---------------------------------------------------------------------------

// FileTracker accumulates file read/modified operations across the entire
// conversation, surviving multiple compaction rounds. It provides thread-safe
// access for concurrent tool execution and compaction.
type FileTracker struct {
	mu sync.Mutex

	// Accumulated across all operations. Deduplicated by path.
	readFiles     map[string]struct{}
	modifiedFiles map[string]struct{}

	// Last compaction snapshot (for reference and persistence).
	lastSnapshot FileOps
}

// NewFileTracker creates a new FileTracker.
func NewFileTracker() *FileTracker {
	return &FileTracker{
		readFiles:     make(map[string]struct{}),
		modifiedFiles: make(map[string]struct{}),
	}
}

// TrackRead records a file that was read (by ReadTool, GrepTool, LsTool, etc.).
// Deduplicates by path. Thread-safe.
func (ft *FileTracker) TrackRead(path string) {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	ft.readFiles[path] = struct{}{}
}

// TrackModified records a file that was created or modified
// (by WriteTool, EditTool, BashTool, etc.). Thread-safe.
func (ft *FileTracker) TrackModified(path string) {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	ft.modifiedFiles[path] = struct{}{}
}

// Snapshot returns the current set of accumulated file operations.
// The returned slices are sorted for deterministic output.
// Thread-safe.
func (ft *FileTracker) Snapshot() FileOps {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	return FileOps{
		ReadFiles:     sortedKeys(ft.readFiles),
		ModifiedFiles: sortedKeys(ft.modifiedFiles),
	}
}

// Clear resets all tracked files. Thread-safe.
func (ft *FileTracker) Clear() {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	ft.readFiles = make(map[string]struct{})
	ft.modifiedFiles = make(map[string]struct{})
	ft.lastSnapshot = FileOps{}
}

// Merge combines a snapshot into the current tracker state.
// Used to restore file tracking state after a session reload.
// Thread-safe.
func (ft *FileTracker) Merge(snapshot FileOps) {
	ft.mu.Lock()
	defer ft.mu.Unlock()

	for _, p := range snapshot.ReadFiles {
		ft.readFiles[p] = struct{}{}
	}
	for _, p := range snapshot.ModifiedFiles {
		ft.modifiedFiles[p] = struct{}{}
	}
}

// SnapshotCompaction records the current state as the last snapshot.
// Called after each successful compaction so the file list survives
// across compaction rounds.
func (ft *FileTracker) SnapshotCompaction() {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	ft.lastSnapshot = FileOps{
		ReadFiles:     sortedKeys(ft.readFiles),
		ModifiedFiles: sortedKeys(ft.modifiedFiles),
	}
}

// LastSnapshot returns the snapshot taken at the last compaction.
func (ft *FileTracker) LastSnapshot() FileOps {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	return ft.lastSnapshot
}

// Counts returns the number of unique read and modified files.
func (ft *FileTracker) Counts() (reads int, mods int) {
	ft.mu.Lock()
	defer ft.mu.Unlock()
	return len(ft.readFiles), len(ft.modifiedFiles)
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// sortedKeys returns the keys of a string set as a sorted slice.
func sortedKeys(m map[string]struct{}) []string {
	result := make([]string, 0, len(m))
	for k := range m {
		result = append(result, k)
	}
	sort.Strings(result)
	return result
}
