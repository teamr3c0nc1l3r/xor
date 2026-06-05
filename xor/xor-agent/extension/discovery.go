package extension

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
)

// DefaultExtensionsDir is the default directory where user-installed extensions
// are found. Extensions live in subdirectories named after the extension.
const DefaultExtensionsDir = ".xor/extensions"

// DefaultCacheDir is the default directory for compiled extension binaries.
const DefaultCacheDir = ".xor/cache/extensions"

// ExtensionDiscovery handles discovering and compiling extensions.
//
// Layout:
//
//	~/.xor/extensions/<name>/
//	    main.go       — entry point (uses xor-extension SDK)
//	    go.mod        — module definition
//	    (other source files)
//
// Compiled binaries are cached at:
//
//	~/.xor/cache/extensions/<name>/<name>   (binary)
type ExtensionDiscovery struct {
	extensionsDir string // absolute path to extensions source directory
	cacheDir      string // absolute path to cached binaries
}

// NewExtensionDiscovery creates a discovery rooted at the standard user
// extension directories. If the directories don't exist they are created.
//
// The extensions source root defaults to ~/.xor/extensions/ and the
// compilation cache root defaults to ~/.xor/cache/extensions/.
func NewExtensionDiscovery() (*ExtensionDiscovery, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("get home dir: %w", err)
	}

	extDir := filepath.Join(home, DefaultExtensionsDir)
	cacheDir := filepath.Join(home, DefaultCacheDir)

	if err := os.MkdirAll(extDir, 0755); err != nil {
		return nil, fmt.Errorf("create extensions dir %q: %w", extDir, err)
	}
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return nil, fmt.Errorf("create cache dir %q: %w", cacheDir, err)
	}

	return &ExtensionDiscovery{
		extensionsDir: extDir,
		cacheDir:      cacheDir,
	}, nil
}

// NewExtensionDiscoveryWithDirs creates a discovery with explicit directories.
// Useful for testing or custom installation paths.
func NewExtensionDiscoveryWithDirs(extensionsDir, cacheDir string) *ExtensionDiscovery {
	return &ExtensionDiscovery{
		extensionsDir: extensionsDir,
		cacheDir:      cacheDir,
	}
}

// ExtensionsDir returns the source directory being watched.
func (d *ExtensionDiscovery) ExtensionsDir() string { return d.extensionsDir }

// CacheDir returns the compilation cache directory.
func (d *ExtensionDiscovery) CacheDir() string { return d.cacheDir }

// DiscoverExtensions scans the extensions directory for installed extensions
// and returns their metadata. An extension is recognized by the presence of
// both main.go and go.mod in its subdirectory.
func (d *ExtensionDiscovery) DiscoverExtensions() ([]ExtensionInfo, error) {
	entries, err := os.ReadDir(d.extensionsDir)
	if err != nil {
		return nil, fmt.Errorf("read extensions dir %q: %w", d.extensionsDir, err)
	}

	var result []ExtensionInfo

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		name := entry.Name()
		sourceDir := filepath.Join(d.extensionsDir, name)

		// Require both main.go and go.mod.
		if !fileExists(filepath.Join(sourceDir, "main.go")) {
			continue
		}
		if !fileExists(filepath.Join(sourceDir, "go.mod")) {
			continue
		}

		binaryPath := d.cachedBinaryPath(name)

		info := ExtensionInfo{
			Name:       name,
			Type:       TypeTool,
			Source:     sourceDir,
			Binary:     binaryPath,
			AutoReload: true,
		}

		// Try to read a DESCRIPTION file for a human-readable description.
		if desc, err := os.ReadFile(filepath.Join(sourceDir, "DESCRIPTION")); err == nil && len(desc) > 0 {
			info.Description = string(desc)
		} else {
			info.Description = fmt.Sprintf("Extension %q", name)
		}

		result = append(result, info)
	}

	// Stable order for deterministic startup.
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})

	return result, nil
}

// Compile builds an extension binary and caches it. It returns the path to
// the compiled binary. If a valid cached binary already exists (source mtime
// ≤ cache mtime), compilation is skipped.
//
// Compilation runs "go build -o <cache>/<name> ." in the extension's source
// directory. It requires the Go toolchain to be installed.
func (d *ExtensionDiscovery) Compile(ctx context.Context, info ExtensionInfo) (string, error) {
	sourceDir := info.Source
	name := info.Name
	binaryPath := d.cachedBinaryPath(name)

	// Check cache freshness: if the binary exists and is newer than main.go,
	// skip recompilation.
	srcInfo, err := os.Stat(filepath.Join(sourceDir, "main.go"))
	if err != nil {
		return "", fmt.Errorf("stat extension source %q: %w", sourceDir, err)
	}

	cacheDir := filepath.Dir(binaryPath)
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return "", fmt.Errorf("create cache dir %q: %w", cacheDir, err)
	}

	// Check if cached binary exists and is up to date.
	if cachedInfo, err := os.Stat(binaryPath); err == nil {
		if !srcInfo.ModTime().After(cachedInfo.ModTime()) {
			// Cache hit — binary is current.
			return binaryPath, nil
		}
	}

	// Compile.
	log.Printf("[extension] compiling %q...", name)
	cmd := exec.CommandContext(ctx, "go", "build", "-o", binaryPath, "-ldflags=-s -w", ".")
	cmd.Dir = sourceDir
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("compile extension %q: %w", name, err)
	}

	// Make binary executable.
	if err := os.Chmod(binaryPath, 0755); err != nil {
		return "", fmt.Errorf("chmod extension binary %q: %w", binaryPath, err)
	}

	log.Printf("[extension] compiled %q -> %s", name, binaryPath)
	return binaryPath, nil
}

// cachedBinaryPath returns the expected binary path for a compiled extension.
func (d *ExtensionDiscovery) cachedBinaryPath(name string) string {
	return filepath.Join(d.cacheDir, name, name)
}

// fileExists returns true if the path exists and is a regular file.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// ValidateCompile is a convenience method that discovers, compiles, and
// returns the binary path for a single extension name. Returns an error
// if the extension is not found or compilation fails.
func (d *ExtensionDiscovery) ValidateCompile(ctx context.Context, name string) (string, error) {
	extensions, err := d.DiscoverExtensions()
	if err != nil {
		return "", err
	}

	for _, ext := range extensions {
		if ext.Name == name {
			return d.Compile(ctx, ext)
		}
	}

	return "", fmt.Errorf("extension %q not found in %s", name, d.extensionsDir)
}
