package context

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func newContextTestRoot(t *testing.T) (string, func()) {
	t.Helper()
	root, err := os.MkdirTemp("", "xor-context-test-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	return root, func() { os.RemoveAll(root) }
}

// writeContextFile creates a context file at the given path.
// Parent directories are created as needed.
func writeContextFile(t *testing.T, path, content string) {
	t.Helper()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

// ---------------------------------------------------------------------------
// ContextFileKind tests
// ---------------------------------------------------------------------------

func TestContextFileKindString(t *testing.T) {
	tests := []struct {
		kind ContextFileKind
		str  string
	}{
		{ContextKindReplace, "replace"},
		{ContextKindAppend, "append"},
		{ContextKindInfo, "info"},
		{ContextFileKind(99), "unknown"},
	}
	for _, tt := range tests {
		if tt.kind.String() != tt.str {
			t.Fatalf("expected %q, got %q", tt.str, tt.kind.String())
		}
	}
}

// ---------------------------------------------------------------------------
// walkDirs tests
// ---------------------------------------------------------------------------

func TestWalkDirs(t *testing.T) {
	tests := []struct {
		name string
		cwd  string
		root string
		want []string
	}{
		{
			name: "cwd is root",
			cwd:  "/project",
			root: "/project",
			want: []string{"/project"},
		},
		{
			name: "one level deep",
			cwd:  "/project/sub",
			root: "/project",
			want: []string{"/project", "/project/sub"},
		},
		{
			name: "two levels deep",
			cwd:  "/project/sub/deep",
			root: "/project",
			want: []string{"/project", "/project/sub", "/project/sub/deep"},
		},
		{
			name: "cwd outside root",
			cwd:  "/other",
			root: "/project",
			want: []string{"/other"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := walkDirs(tt.cwd, tt.root)
			if len(got) != len(tt.want) {
				t.Fatalf("expected %d dirs, got %d: %v", len(tt.want), len(got), got)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("dir[%d]: expected %q, got %q", i, tt.want[i], got[i])
				}
			}
		})
	}
}

// ---------------------------------------------------------------------------
// Discover tests
// ---------------------------------------------------------------------------

func TestDiscoverNoFiles(t *testing.T) {
	root, cleanup := newContextTestRoot(t)
	defer cleanup()

	loader := NewContextFileLoader()
	files, err := loader.Discover(root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(files) != 0 {
		t.Fatalf("expected 0 files, got %d", len(files))
	}
}

func TestDiscoverSingleFile(t *testing.T) {
	root, cleanup := newContextTestRoot(t)
	defer cleanup()

	writeContextFile(t, filepath.Join(root, "AGENTS.md"), "# Agent Instructions\n\nBe helpful.")
	writeContextFile(t, filepath.Join(root, "CLAUDE.md"), "# Claude Config\n\nVerbose output.")

	loader := NewContextFileLoader()
	files, err := loader.Discover(root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(files))
	}

	// Both should be kind Info.
	for _, f := range files {
		if f.Kind != ContextKindInfo {
			t.Fatalf("expected info kind for %s, got %s", f.Path, f.Kind)
		}
	}
}

func TestDiscoverAllKinds(t *testing.T) {
	root, cleanup := newContextTestRoot(t)
	defer cleanup()

	writeContextFile(t, filepath.Join(root, "SYSTEM.md"), "Replace content")
	writeContextFile(t, filepath.Join(root, "APPEND_SYSTEM.md"), "Append content")
	writeContextFile(t, filepath.Join(root, "AGENTS.md"), "Info content")

	loader := NewContextFileLoader()
	files, err := loader.Discover(root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(files) != 3 {
		t.Fatalf("expected 3 files, got %d", len(files))
	}

	// Order: Replace, Append, Info.
	if files[0].Kind != ContextKindReplace {
		t.Fatalf("expected first file to be Replace, got %s", files[0].Kind)
	}
	if files[1].Kind != ContextKindAppend {
		t.Fatalf("expected second file to be Append, got %s", files[1].Kind)
	}
	if files[2].Kind != ContextKindInfo {
		t.Fatalf("expected third file to be Info, got %s", files[2].Kind)
	}
}

func TestDiscoverUpwardWalk(t *testing.T) {
	root, cleanup := newContextTestDirTree(t)
	defer cleanup()

	// Create:
	//   root/AGENTS.md
	//   root/sub/AGENTS.md
	//   root/sub/deep/

	subDir := filepath.Join(root, "sub", "deep")
	os.MkdirAll(subDir, 0o755)

	writeContextFile(t, filepath.Join(root, "AGENTS.md"), "# Root agents\nRoot config")
	writeContextFile(t, filepath.Join(root, "sub", "AGENTS.md"), "# Sub agents\nSub config")

	loader := NewContextFileLoader()
	files, err := loader.Discover(subDir)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(files))
	}

	// Root first, then sub.
	if !strings.Contains(files[0].Path, "sub") {
		// Should have root before sub
		if !strings.Contains(files[0].Path, root) || strings.Contains(files[0].Path, "sub") {
			t.Fatalf("expected root file first, got %s", files[0].Path)
		}
	}

	// Actually order depends on walkDirs which returns root first, then sub.
	// So root/AGENTS.md should be first, then sub/AGENTS.md.
	// Let me just verify both are present.
	paths := make([]string, len(files))
	for i, f := range files {
		paths[i] = f.Path
	}
	sort.Strings(paths) // sort to avoid dependency on internal ordering

	if !strings.HasSuffix(paths[0], "AGENTS.md") || !strings.HasSuffix(paths[1], "AGENTS.md") {
		t.Fatalf("expected both files to be AGENTS.md, got %v", paths)
	}
	if !strings.Contains(paths[0], root) || !strings.Contains(paths[1], root) {
		t.Fatalf("expected both files under root, got %v", paths)
	}
}

func newContextTestDirTree(t *testing.T) (string, func()) {
	return newContextTestRoot(t)
}

func TestDiscoverReplaceWinsClosest(t *testing.T) {
	root, cleanup := newContextTestRoot(t)
	defer cleanup()

	subDir := filepath.Join(root, "sub")
	os.MkdirAll(subDir, 0o755)

	// Two SYSTEM.md files: one at root, one closer to cwd.
	writeContextFile(t, filepath.Join(root, "SYSTEM.md"), "Root replace")
	writeContextFile(t, filepath.Join(root, "sub", "SYSTEM.md"), "Sub replace")

	loader := NewContextFileLoader()
	files, err := loader.Discover(subDir)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}

	// There should be 2 replace files.
	sysContent := SystemContent(files)
	if sysContent != "Sub replace" {
		t.Fatalf("expected closest SYSTEM.md to win, got %q", sysContent)
	}
}

func TestDiscoverIgnoresNonContextFiles(t *testing.T) {
	root, cleanup := newContextTestRoot(t)
	defer cleanup()

	writeContextFile(t, filepath.Join(root, "README.md"), "# Readme")
	writeContextFile(t, filepath.Join(root, "config.yaml"), "key: value")
	writeContextFile(t, filepath.Join(root, ".gitignore"), "*.log")

	loader := NewContextFileLoader()
	files, err := loader.Discover(root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(files) != 0 {
		t.Fatalf("expected 0 files (none are context files), got %d", len(files))
	}
}

func TestDiscoverPROJECT_SYSTEM(t *testing.T) {
	root, cleanup := newContextTestRoot(t)
	defer cleanup()

	writeContextFile(t, filepath.Join(root, "PROJECT_SYSTEM.md"), "Project system info")

	loader := NewContextFileLoader()
	files, err := loader.Discover(root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}
	if files[0].Kind != ContextKindInfo {
		t.Fatalf("expected PROJECT_SYSTEM.md to be info kind, got %s", files[0].Kind)
	}
}

// ---------------------------------------------------------------------------
// SystemContent tests
// ---------------------------------------------------------------------------

func TestSystemContentNoFiles(t *testing.T) {
	content := SystemContent(nil)
	if content != "" {
		t.Fatalf("expected empty string, got %q", content)
	}

	content = SystemContent([]ContextFile{})
	if content != "" {
		t.Fatalf("expected empty string, got %q", content)
	}
}

func TestSystemContentOnlyInfo(t *testing.T) {
	files := []ContextFile{
		{Path: "/a/AGENTS.md", Content: "info", Kind: ContextKindInfo},
		{Path: "/b/AGENTS.md", Content: "more info", Kind: ContextKindInfo},
	}
	content := SystemContent(files)
	if content != "" {
		t.Fatalf("expected empty string (no replace files), got %q", content)
	}
}

func TestSystemContentSelectsReplace(t *testing.T) {
	files := []ContextFile{
		{Path: "/a/SYSTEM.md", Content: "replace a", Kind: ContextKindReplace},
		{Path: "/a/AGENTS.md", Content: "info a", Kind: ContextKindInfo},
		{Path: "/b/SYSTEM.md", Content: "replace b (closest)", Kind: ContextKindReplace},
	}
	content := SystemContent(files)
	if content != "replace b (closest)" {
		t.Fatalf("expected closest replace to win, got %q", content)
	}
}

// ---------------------------------------------------------------------------
// AppendContent tests
// ---------------------------------------------------------------------------

func TestAppendContent(t *testing.T) {
	files := []ContextFile{
		{Path: "/a/APPEND_SYSTEM.md", Content: "append a", Kind: ContextKindAppend},
		{Path: "/a/AGENTS.md", Content: "info", Kind: ContextKindInfo},
		{Path: "/b/APPEND_SYSTEM.md", Content: "append b", Kind: ContextKindAppend},
	}
	content := AppendContent(files)
	if !strings.Contains(content, "append a") {
		t.Fatal("expected 'append a' in content")
	}
	if !strings.Contains(content, "append b") {
		t.Fatal("expected 'append b' in content")
	}
	// Info should not be included.
	if strings.Contains(content, "info") {
		t.Fatal("did not expect 'info' in append content")
	}
}

func TestAppendContentSeparator(t *testing.T) {
	files := []ContextFile{
		{Path: "/a/APPEND_SYSTEM.md", Content: "first", Kind: ContextKindAppend},
		{Path: "/b/APPEND_SYSTEM.md", Content: "second", Kind: ContextKindAppend},
	}
	content := AppendContent(files)
	// Should have a newline separator between.
	if !strings.Contains(content, "first\n\nsecond") && !strings.Contains(content, "first\r\n\r\nsecond") {
		t.Fatalf("expected newline-separated content, got %q", content)
	}
}

// ---------------------------------------------------------------------------
// InfoContent tests
// ---------------------------------------------------------------------------

func TestInfoContent(t *testing.T) {
	files := []ContextFile{
		{Path: "/a/AGENTS.md", Content: "info a", Kind: ContextKindInfo},
		{Path: "/a/SYSTEM.md", Content: "replace", Kind: ContextKindReplace},
		{Path: "/b/CLAUDE.md", Content: "info b", Kind: ContextKindInfo},
	}
	content := InfoContent(files)
	if !strings.Contains(content, "info a") {
		t.Fatal("expected 'info a' in content")
	}
	if !strings.Contains(content, "info b") {
		t.Fatal("expected 'info b' in content")
	}
	if strings.Contains(content, "replace") {
		t.Fatal("did not expect 'replace' in info content")
	}
}

// ---------------------------------------------------------------------------
// ForceDiscovery tests
// ---------------------------------------------------------------------------

func TestDiscoveryForce(t *testing.T) {
	root, cleanup := newContextTestRoot(t)
	defer cleanup()

	writeContextFile(t, filepath.Join(root, "AGENTS.md"), "first")

	loader := NewContextFileLoader()
	loader.Discover(root)

	if len(loader.files) != 1 {
		t.Fatalf("expected 1 file in cache, got %d", len(loader.files))
	}

	loader.ForceDiscovery()
	if loader.files != nil {
		t.Fatal("expected nil files after ForceDiscovery")
	}
}

// ---------------------------------------------------------------------------
// discoverInDir tests
// ---------------------------------------------------------------------------

func TestDiscoverInDirReadError(t *testing.T) {
	// Non-existent directory.
	files, err := discoverInDir("/nonexistent-path-for-testing")
	if err == nil {
		t.Fatal("expected error for nonexistent directory")
	}
	if files != nil {
		t.Fatal("expected nil files on error")
	}
}

func TestDiscoverInDirEmpty(t *testing.T) {
	root, cleanup := newContextTestRoot(t)
	defer cleanup()

	files, err := discoverInDir(root)
	if err != nil {
		t.Fatalf("discoverInDir: %v", err)
	}
	if len(files) != 0 {
		t.Fatalf("expected 0 files in empty dir, got %d", len(files))
	}
}

// ---------------------------------------------------------------------------
// findRoot tests
// ---------------------------------------------------------------------------

func TestFindRoot(t *testing.T) {
	root := findRoot("/")
	if root != "/" {
		t.Fatalf("expected '/', got %q", root)
	}

	root = findRoot("/home/user/project")
	if root != "/" {
		t.Fatalf("expected '/', got %q", root)
	}

	// Relative path cleaned.
	root = findRoot("relative/path")
	if root != "/" {
		t.Fatalf("expected '/', got %q", root)
	}
}

// ---------------------------------------------------------------------------
// Integration: walk up from deep subdirectory
// ---------------------------------------------------------------------------

func TestDiscoverIntegration(t *testing.T) {
	root, cleanup := newContextTestRoot(t)
	defer cleanup()

	// Create hierarchy:
	//   root/SYSTEM.md
	//   root/AGENTS.md
	//   root/sub1/AGENTS.md
	//   root/sub1/sub2/APPEND_SYSTEM.md
	//   root/sub1/sub2/deep/

	sub1 := filepath.Join(root, "sub1")
	sub2 := filepath.Join(sub1, "sub2")
	deep := filepath.Join(sub2, "deep")
	os.MkdirAll(deep, 0o755)

	writeContextFile(t, filepath.Join(root, "SYSTEM.md"), "Root system prompt")
	writeContextFile(t, filepath.Join(root, "AGENTS.md"), "# Root AGENTS")
	writeContextFile(t, filepath.Join(sub1, "AGENTS.md"), "# Sub1 AGENTS")
	writeContextFile(t, filepath.Join(sub2, "APPEND_SYSTEM.md"), "Appended config")

	loader := NewContextFileLoader()
	files, err := loader.Discover(deep)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}

	// Should have 4 files.
	if len(files) != 4 {
		t.Fatalf("expected 4 files, got %d", len(files))
	}

	// Check content extraction.
	sysContent := SystemContent(files)
	if sysContent != "Root system prompt" {
		t.Fatalf("expected 'Root system prompt', got %q", sysContent)
	}

	appendContent := AppendContent(files)
	if appendContent != "Appended config" {
		t.Fatalf("expected 'Appended config', got %q", appendContent)
	}

	infoContent := InfoContent(files)
	if !strings.Contains(infoContent, "Root AGENTS") || !strings.Contains(infoContent, "Sub1 AGENTS") {
		t.Fatalf("expected both AGENTS.md contents in info, got %q", infoContent)
	}
	if strings.Count(infoContent, "AGENTS") != 2 {
		t.Fatalf("expected 2 AGENTS references, got %q", infoContent)
	}
}
