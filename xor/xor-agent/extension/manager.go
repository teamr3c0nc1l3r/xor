package extension

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"
)

// shutdownTimeout is how long to wait for an extension to respond to shutdown
// before force-killing the process.
const shutdownTimeout = 5 * time.Second

// ManagedExtension holds the runtime state of a running extension.
type ManagedExtension struct {
	Info   ExtensionInfo
	Caps   ExtensionCapabilities
	cancel context.CancelFunc
	client *JSONLClient

	mu     sync.RWMutex
	status ExtensionStatus
}

// ExtensionStatus represents the current runtime status of an extension.
type ExtensionStatus int

const (
	StatusStopped  ExtensionStatus = iota
	StatusStarting
	StatusRunning
	StatusError
)

func (s ExtensionStatus) String() string {
	switch s {
	case StatusStopped:
		return "stopped"
	case StatusStarting:
		return "starting"
	case StatusRunning:
		return "running"
	case StatusError:
		return "error"
	default:
		return "unknown"
	}
}

// ExtensionManager manages the full lifecycle of all installed extensions:
// discovery, compilation, startup, initialization, shutdown, and hot reload.
type ExtensionManager struct {
	discovery *ExtensionDiscovery

	mu         sync.RWMutex
	extensions map[string]*ManagedExtension

	watcher *FileWatcher
	logf    func(format string, args ...any)
}

// NewExtensionManager creates a manager using the given discovery.
func NewExtensionManager(discovery *ExtensionDiscovery) *ExtensionManager {
	return &ExtensionManager{
		discovery:  discovery,
		extensions: make(map[string]*ManagedExtension),
		logf:       log.Printf,
	}
}

// SetLogger replaces the default log.Printf with a custom logger.
func (m *ExtensionManager) SetLogger(logf func(format string, args ...any)) {
	if logf == nil {
		return
	}
	m.logf = logf
}

// ---------------------------------------------------------------------------
// Lifecycle
// ---------------------------------------------------------------------------

// StartAll discovers, compiles, starts, and initializes all installed extensions.
// It returns a list of successfully started extension names, and any
// per-extension errors are logged (StartAll does not fail overall if one
// extension fails to start).
func (m *ExtensionManager) StartAll(ctx context.Context) []string {
	discovered, err := m.discovery.DiscoverExtensions()
	if err != nil {
		m.logf("[extension] discover error: %v", err)
		return nil
	}

	var started []string

	for _, info := range discovered {
		if err := m.startOne(ctx, info); err != nil {
			m.logf("[extension] failed to start %q: %v", info.Name, err)
			continue
		}
		started = append(started, info.Name)
		m.logf("[extension] started %q", info.Name)
	}

	// Start the file watcher for hot reload if any extensions are running.
	if len(started) > 0 {
		m.startWatcher(ctx)
	}

	return started
}

// Shutdown gracefully stops all running extensions. Each extension gets a
// "shutdown" JSONL request and then the subprocess is closed. Extensions that
// fail to shut down gracefully are force-killed.
func (m *ExtensionManager) Shutdown() {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Stop watcher first so no reloads happen during shutdown.
	if m.watcher != nil {
		m.watcher.Close()
		m.watcher = nil
	}

	for name, ext := range m.extensions {
		m.logf("[extension] shutting down %q...", name)
		m.shutdownOne(ext)
	}

	m.extensions = make(map[string]*ManagedExtension)
}

// Reload recompiles and restarts a single extension by name. It gracefully
// shuts down the existing process, recompiles, starts, and re-initializes.
func (m *ExtensionManager) Reload(ctx context.Context, name string) error {
	m.mu.RLock()
	existing, ok := m.extensions[name]
	m.mu.RUnlock()

	if !ok {
		return fmt.Errorf("extension %q is not running", name)
	}

	m.logf("[extension] reloading %q...", name)

	// Compile first. If compilation fails, the old process keeps running.
	info := existing.Info
	info.Binary = ""
	binaryPath, err := m.discovery.Compile(ctx, info)
	if err != nil {
		return fmt.Errorf("recompile %q: %w", name, err)
	}
	info.Binary = binaryPath

	// Shutdown old process.
	m.shutdownOne(existing)

	// Start new process.
	if err := m.startOne(ctx, info); err != nil {
		return fmt.Errorf("restart %q after recompile: %w", name, err)
	}

	m.logf("[extension] reloaded %q", name)
	return nil
}

// ---------------------------------------------------------------------------
// Accessors
// ---------------------------------------------------------------------------

// Get returns the extension info and capabilities for a running extension.
// The second return value is false if the extension is not running.
func (m *ExtensionManager) Get(name string) (ExtensionInfo, *ExtensionCapabilities, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	ext, ok := m.extensions[name]
	if !ok {
		return ExtensionInfo{}, nil, false
	}

	ext.mu.RLock()
	caps := ext.Caps
	info := ext.Info
	ext.mu.RUnlock()

	return info, &caps, true
}

// List returns metadata for all running extensions.
func (m *ExtensionManager) List() []ExtensionInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]ExtensionInfo, 0, len(m.extensions))
	for _, ext := range m.extensions {
		ext.mu.RLock()
		result = append(result, ext.Info)
		ext.mu.RUnlock()
	}
	return result
}

// Status returns the runtime status of a named extension, or StatusStopped if
// the extension is not running.
func (m *ExtensionManager) Status(name string) ExtensionStatus {
	m.mu.RLock()
	ext, ok := m.extensions[name]
	m.mu.RUnlock()

	if !ok {
		return StatusStopped
	}

	ext.mu.RLock()
	defer ext.mu.RUnlock()
	return ext.status
}

// ExecuteTool sends a tools/call request to the extension that provides the
// named tool. Returns the tool result or an error if the extension doesn't
// provide the tool, is not running, or the call fails.
func (m *ExtensionManager) ExecuteTool(ctx context.Context, toolName string, args map[string]any) (*ToolResultData, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Find the extension that provides this tool.
	var ext *ManagedExtension
	for _, e := range m.extensions {
		e.mu.RLock()
		provides := false
		for _, t := range e.Caps.Tools {
			if t == toolName {
				provides = true
				break
			}
		}
		e.mu.RUnlock()
		if provides {
			ext = e
			break
		}
	}

	if ext == nil {
		return nil, fmt.Errorf("no running extension provides tool %q", toolName)
	}

	resp, err := ext.client.Call(ctx, "tool-"+toolName, "tools/call", ToolCallParams{
		Name:      toolName,
		Arguments: args,
	})
	if err != nil {
		return nil, fmt.Errorf("ext call tool %q: %w", toolName, err)
	}

	if resp.Error != nil {
		return nil, fmt.Errorf("ext tool %q error: %s", toolName, resp.Error.Message)
	}

	var result ToolResultData
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		return nil, fmt.Errorf("ext tool %q: parse result: %w", toolName, err)
	}

	return &result, nil
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// startOne compiles (if needed), starts, and initializes a single extension.
func (m *ExtensionManager) startOne(ctx context.Context, info ExtensionInfo) error {
	// Compile if we don't have a binary path yet.
	binaryPath := info.Binary
	if binaryPath == "" {
		var err error
		binaryPath, err = m.discovery.Compile(ctx, info)
		if err != nil {
			return fmt.Errorf("compile: %w", err)
		}
		info.Binary = binaryPath
	}

	// Create a cancellable context for this extension.
	extCtx, cancel := context.WithCancel(ctx)

	// Start the subprocess client.
	client, err := NewJSONLClient(extCtx, binaryPath)
	if err != nil {
		cancel()
		return fmt.Errorf("start client: %w", err)
	}

	ext := &ManagedExtension{
		Info:   info,
		cancel: cancel,
		client: client,
		status: StatusStarting,
	}

	// Send initialize request.
	initResp, err := client.CallWithTimeout("init", "initialize", InitializeParams{
		ProtocolVersion: "xor-1.0",
	})
	if err != nil {
		client.Close()
		cancel()
		return fmt.Errorf("initialize: %w", err)
	}

	if initResp.Error != nil {
		client.Close()
		cancel()
		return fmt.Errorf("initialize error: %s", initResp.Error.Message)
	}

	var initResult InitializeResult
	if err := json.Unmarshal(initResp.Result, &initResult); err != nil {
		client.Close()
		cancel()
		return fmt.Errorf("parse initialize result: %w", err)
	}

	// Update info and capabilities from the extension's response.
	if initResult.Info.Name != "" {
		info.Name = initResult.Info.Name
		info.Description = initResult.Info.Description
	}

	ext.Info = info
	ext.Caps = initResult.Capabilities
	ext.status = StatusRunning

	m.mu.Lock()
	m.extensions[info.Name] = ext
	m.mu.Unlock()

	return nil
}

// shutdownOne gracefully stops a single extension.
func (m *ExtensionManager) shutdownOne(ext *ManagedExtension) {
	ext.mu.Lock()
	ext.status = StatusStopped
	ext.mu.Unlock()

	// Send shutdown request with a short timeout.
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if _, err := ext.client.Call(ctx, "shutdown", "shutdown", nil); err != nil {
		// Ignore — process will be killed anyway.
	}

	// Close stdin and wait for process exit.
	if err := ext.client.Close(); err != nil {
		m.logf("[extension] close error: %v", err)
	}

	ext.cancel()
}

// startWatcher initializes the file watcher for hot reload.
func (m *ExtensionManager) startWatcher(ctx context.Context) {
	m.mu.RLock()
	haveExtensions := len(m.extensions) > 0
	m.mu.RUnlock()

	if !haveExtensions {
		return
	}

	watcher, err := NewFileWatcher(m)
	if err != nil {
		m.logf("[extension] watcher init: %v", err)
		return
	}

	// Watch each extension's source directory.
	m.mu.RLock()
	for name, ext := range m.extensions {
		watcher.Add(ext.Info.Source, name)
	}
	m.mu.RUnlock()

	m.watcher = watcher
	watcher.Start(ctx)
}
