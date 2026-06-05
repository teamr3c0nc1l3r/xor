// Package context provides context file discovery and loading for the xor agent.
// Context files (AGENTS.md, CLAUDE.md, SYSTEM.md, APPEND_SYSTEM.md) are discovered
// by walking up from the current working directory to the filesystem root.
// They provide additional instructions that shape the agent's behavior.
package context

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ContextFileKind specifies the semantics of a context file's content.
type ContextFileKind int

const (
	// ContextKindReplace means the content from this file replaces the default
	// system prompt entirely (e.g., SYSTEM.md).
	ContextKindReplace ContextFileKind = iota

	// ContextKindAppend means the content from this file is appended to the
	// system prompt (e.g., APPEND_SYSTEM.md).
	ContextKindAppend

	// ContextKindInfo means the content provides supplementary information
	// that is included in the system prompt as context but does not replace
	// or append directly (e.g., AGENTS.md, CLAUDE.md).
	ContextKindInfo
)

// String returns a human-readable name for the context file kind.
func (k ContextFileKind) String() string {
	switch k {
	case ContextKindReplace:
		return "replace"
	case ContextKindAppend:
		return "append"
	case ContextKindInfo:
		return "info"
	default:
		return "unknown"
	}
}

// ContextFile represents a discovered context file with its path, content,
// and semantic kind.
type ContextFile struct {
	// Path is the absolute filesystem path to the context file.
	Path string

	// Content is the full text content of the file.
	Content string

	// Kind specifies how the content should be incorporated into the
	// agent's system prompt (replace, append, or info).
	Kind ContextFileKind
}

// ContextFileLoader discovers context files by walking up the directory
// tree from a starting directory to the filesystem root.
type ContextFileLoader struct {
	// files caches the most recent discovery result.
	files []ContextFile
}

// NewContextFileLoader creates a new ContextFileLoader.
func NewContextFileLoader() *ContextFileLoader {
	return &ContextFileLoader{}
}

// walkDirs returns the ordered list of directories from root down to cwd,
// inclusive. If cwd is a subdirectory of root, the result is
// [root, root/a, root/a/b, ...]. If cwd equals root, returns just [root].
func walkDirs(cwd, root string) []string {
	if !strings.HasPrefix(cwd, root) {
		// Outside root — just use cwd.
		return []string{cwd}
	}

	if cwd == root {
		return []string{root}
	}

	rel, _ := filepath.Rel(root, cwd)
	parts := strings.Split(rel, string(filepath.Separator))

	dirs := make([]string, 0, len(parts)+1)
	dirs = append(dirs, root)
	for i := 1; i <= len(parts); i++ {
		dirs = append(dirs, filepath.Join(root, filepath.Join(parts[:i]...)))
	}
	return dirs
}

// Discover walks up from cwd to the filesystem root, finding context files
// in each directory. It returns the files ordered from root to cwd.
//
// The following files are recognized:
//   - SYSTEM.md          — replaces the default system prompt (ContextKindReplace)
//   - APPEND_SYSTEM.md   — appended to the system prompt (ContextKindAppend)
//   - AGENTS.md          — info context (ContextKindInfo)
//   - CLAUDE.md          — info context (ContextKindInfo)
//   - PROJECT_SYSTEM.md  — info context (ContextKindInfo)
//
// The last (closest to cwd) file with kind Replace is the effective replace
// file. All Append and Info files are collected in ascending order.
func (l *ContextFileLoader) Discover(cwd string) ([]ContextFile, error) {
	// Determine root — stop at / or the first path without a parent.
	absCwd, err := filepath.Abs(cwd)
	if err != nil {
		return nil, fmt.Errorf("resolving cwd %q: %w", cwd, err)
	}

	root := findRoot(absCwd)
	dirs := walkDirs(absCwd, root)

	var files []ContextFile
	for _, dir := range dirs {
		dirFiles, err := discoverInDir(dir)
		if err != nil {
			continue
		}
		// Apply priority within this directory: Replace comes before Append
		// and Append comes before Info, to maintain a consistent order.
		files = append(files, dirFiles...)
	}

	l.files = files
	return files, nil
}

// ForceDiscovery clears the cached results from the last Discover call.
func (l *ContextFileLoader) ForceDiscovery() {
	l.files = nil
}

// SystemContent returns the content from files that have ContextKindReplace
// semantics. If multiple replace files exist, the one closest to cwd wins.
func SystemContent(files []ContextFile) string {
	// Iterate in reverse — the last (closest to cwd) replace wins.
	for i := len(files) - 1; i >= 0; i-- {
		if files[i].Kind == ContextKindReplace {
			return files[i].Content
		}
	}
	return ""
}

// AppendContent returns the concatenated content from all files with
// ContextKindAppend semantics, in root-to-cwd order.
func AppendContent(files []ContextFile) string {
	var b strings.Builder
	for _, f := range files {
		if f.Kind == ContextKindAppend {
			if b.Len() > 0 {
				b.WriteString("\n\n")
			}
			b.WriteString(f.Content)
		}
	}
	return b.String()
}

// InfoContent returns the concatenated content from all files with
// ContextKindInfo semantics, in root-to-cwd order.
func InfoContent(files []ContextFile) string {
	var b strings.Builder
	for _, f := range files {
		if f.Kind == ContextKindInfo {
			if b.Len() > 0 {
				b.WriteString("\n\n")
			}
			b.WriteString(f.Content)
		}
	}
	return b.String()
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// contextFileNames maps file names to their semantic kind.
var contextFileNames = map[string]ContextFileKind{
	"SYSTEM.md":         ContextKindReplace,
	"APPEND_SYSTEM.md":  ContextKindAppend,
	"AGENTS.md":         ContextKindInfo,
	"CLAUDE.md":         ContextKindInfo,
	"PROJECT_SYSTEM.md": ContextKindInfo,
}

// discoverInDir scans a single directory for known context files.
// Returns them in a consistent order: Replace, Append, then Info.
func discoverInDir(dir string) ([]ContextFile, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	// Collect matches, grouped by kind. Multiple files of the same kind
	// are allowed (e.g., both AGENTS.md and CLAUDE.md are ContextKindInfo).
	found := map[ContextFileKind][]string{
		ContextKindReplace: nil,
		ContextKindAppend:  nil,
		ContextKindInfo:    nil,
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		kind, ok := contextFileNames[entry.Name()]
		if !ok {
			continue
		}
		found[kind] = append(found[kind], filepath.Join(dir, entry.Name()))
	}

	// Read and order: Replace, Append, Info.
	var result []ContextFile
	for _, kind := range []ContextFileKind{ContextKindReplace, ContextKindAppend, ContextKindInfo} {
		for _, path := range found[kind] {
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			result = append(result, ContextFile{
				Path:    path,
				Content: string(data),
				Kind:    kind,
			})
		}
	}

	return result, nil
}

// findRoot walks up from path to find the filesystem root.
// Returns the root path (e.g., "/" on Unix).
func findRoot(path string) string {
	// Clean the path first.
	path = filepath.Clean(path)

	// On Unix, root is "/".
	if path == "/" {
		return "/"
	}

	// Walk up until we reach "/".
	vol := filepath.VolumeName(path)
	root := vol
	if root == "" {
		root = "/"
	} else {
		root += string(filepath.Separator)
	}

	return root
}
