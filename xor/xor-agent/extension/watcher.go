package extension

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// debounceInterval is the time to wait after the last file change before
// triggering a reload. This prevents rapid recompilation when multiple files
// are saved at once (e.g., gofmt, git checkout).
const debounceInterval = 500 * time.Millisecond

// FileWatcher watches extension source directories for file changes and
// triggers hot reloads. Changes are debounced: the watcher waits for a
// quiet period (debounceInterval) after the last change before recompiling.
type FileWatcher struct {
	manager *ExtensionManager

	watcher *fsnotify.Watcher

	mu         sync.Mutex
	dirs       map[string]string   // source dir -> extension name
	pending    map[string]bool     // extension names with pending reloads
	timers     map[string]*time.Timer // extension name -> debounce timer
	started    bool
	cancel     context.CancelFunc
}

// NewFileWatcher creates a new watcher backed by fsnotify.
func NewFileWatcher(manager *ExtensionManager) (*FileWatcher, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}

	return &FileWatcher{
		manager: manager,
		watcher: w,
		dirs:    make(map[string]string),
		pending: make(map[string]bool),
		timers:  make(map[string]*time.Timer),
	}, nil
}

// Add registers a source directory to watch for changes. The name is the
// extension name used for reloading. Calling Add after Start is safe.
func (fw *FileWatcher) Add(sourceDir, name string) error {
	fw.mu.Lock()
	defer fw.mu.Unlock()

	fw.dirs[sourceDir] = name

	if fw.started {
		return fw.watcher.Add(sourceDir)
	}
	return nil
}

// Remove stops watching a directory.
func (fw *FileWatcher) Remove(sourceDir string) {
	fw.mu.Lock()
	defer fw.mu.Unlock()

	delete(fw.dirs, sourceDir)
	fw.watcher.Remove(sourceDir)
}

// Start begins watching all registered directories. The watcher runs until
// the context is cancelled or Close is called.
func (fw *FileWatcher) Start(ctx context.Context) {
	fw.mu.Lock()
	if fw.started {
		fw.mu.Unlock()
		return
	}
	fw.started = true

	// Add all registered directories to the fsnotify watcher.
	for dir := range fw.dirs {
		if err := fw.watcher.Add(dir); err != nil {
			log.Printf("[extension] watch add %q: %v", dir, err)
		}
	}

	watchCtx, cancel := context.WithCancel(ctx)
	fw.cancel = cancel
	fw.mu.Unlock()

	go fw.loop(watchCtx)
}

// loop is the main event loop. It reads fsnotify events and manages debounce
// timers for each extension.
func (fw *FileWatcher) loop(ctx context.Context) {
	defer fw.watcher.Close()

	for {
		select {
		case <-ctx.Done():
			return

		case event, ok := <-fw.watcher.Events:
			if !ok {
				return
			}

			// Ignore non-source files and directories.
			if !isSourceFile(event.Name) || event.Op&(fsnotify.Create|fsnotify.Write) == 0 {
				continue
			}

			fw.handleEvent(event)

		case err, ok := <-fw.watcher.Errors:
			if !ok {
				return
			}
			log.Printf("[extension] watch error: %v", err)
		}
	}
}

// handleEvent processes a single fsnotify event. It finds the extension that
// owns the changed file and starts/debounces a reload timer.
func (fw *FileWatcher) handleEvent(event fsnotify.Event) {
	fw.mu.Lock()
	defer fw.mu.Unlock()

	// Find which extension this file belongs to.
	dir := event.Name
	// Walk up to find registered directory.
	for {
		parentDir := dir
		if name, ok := fw.dirs[parentDir]; ok {
			fw.debounceReload(name)
			return
		}
		// Try parent.
		p := parentDir
		parentDir = ""
		for i := len(p) - 1; i >= 0; i-- {
			if p[i] == '/' {
				parentDir = p[:i]
				break
			}
		}
		if parentDir == "" || parentDir == p {
			return
		}
		dir = parentDir
	}
}

// debounceReload resets the debounce timer for the named extension.
func (fw *FileWatcher) debounceReload(name string) {
	if t, ok := fw.timers[name]; ok {
		t.Stop()
	}

	fw.timers[name] = time.AfterFunc(debounceInterval, func() {
		fw.mu.Lock()
		delete(fw.timers, name)

		// Check that we haven't already started a reload since the
		// timer was created.
		if fw.pending[name] {
			fw.mu.Unlock()
			return
		}
		fw.pending[name] = true
		fw.mu.Unlock()

		// Trigger reload. Use a background context since the parent
		// may have a deadline.
		ctx := context.Background()
		if err := fw.manager.Reload(ctx, name); err != nil {
			log.Printf("[extension] hot reload %q: %v", name, err)
		}

		fw.mu.Lock()
		delete(fw.pending, name)
		fw.mu.Unlock()
	})
}

// Close stops the watcher and cleans up all timers.
func (fw *FileWatcher) Close() {
	fw.mu.Lock()
	defer fw.mu.Unlock()

	if fw.cancel != nil {
		fw.cancel()
	}

	for _, t := range fw.timers {
		t.Stop()
	}
	fw.timers = make(map[string]*time.Timer)
	fw.pending = make(map[string]bool)
}

// isSourceFile returns true if the file extension is one we should watch
// for recompilation.
func isSourceFile(path string) bool {
	switch {
	case hasExt(path, ".go"),
		hasExt(path, ".mod"),
		hasExt(path, ".sum"),
		hasExt(path, ".yaml"),
		hasExt(path, ".yml"),
		hasExt(path, ".json"),
		hasExt(path, ".toml"):
		return true
	default:
		return false
	}
}

// hasExt checks if the path ends with the given extension.
func hasExt(path, ext string) bool {
	if len(path) < len(ext) {
		return false
	}
	return path[len(path)-len(ext):] == ext
}
