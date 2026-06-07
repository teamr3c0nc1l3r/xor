package modes

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"

	xoragent "github.com/earendil-works/xor/xor-agent"
	"github.com/earendil-works/xor/xor-agent/session"
)

// ---------------------------------------------------------------------------
// RPC mode
// ---------------------------------------------------------------------------

// rpcRequest is a single JSONL request read from stdin.
type rpcRequest struct {
	ID     string          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// rpcResponse is a single JSONL response written to stdout.
type rpcResponse struct {
	ID     string          `json:"id,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *rpcError       `json:"error,omitempty"`
}

// rpcError is a structured error in an RPC response.
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// rpcPromptParams are the params for the "prompt" method.
type rpcPromptParams struct {
	Message   string `json:"message"`
	SessionID string `json:"session_id,omitempty"`
}

// rpcSessionInfo is the session metadata returned by session/create and session/list.
type rpcSessionInfo struct {
	ID           string `json:"id"`
	Name         string `json:"name,omitempty"`
	CWD          string `json:"cwd,omitempty"`
	MessageCount int    `json:"message_count"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

// ---------------------------------------------------------------------------
// RPC state
// ---------------------------------------------------------------------------

// rpcState holds the mutable state for an RPC session.
type rpcState struct {
	mu       sync.Mutex
	store    *session.JSONLStore
	agent    *xoragent.Agent
	sessions map[string]*session.Session // sessionID → session
}

// ---------------------------------------------------------------------------
// RunRPC
// ---------------------------------------------------------------------------

// RunRPC starts the JSONL RPC server over stdin/stdout.
// It reads JSONL requests from stdin and writes JSONL responses to stdout.
//
// Supported methods:
//
//	prompt         — Send a prompt to the agent
//	  Params: { "message": "...", "session_id": "..." }
//	  Result: { "content": "...", "session_id": "..." }
//
//	session/create — Create a new session
//	  Params: { "cwd": "..." }
//	  Result: { "id": "...", "message_count": 0, ... }
//
//	session/list   — List recent sessions
//	  Params: none
//	  Result: { "sessions": [...] }
//
//	shutdown       — Shut down the RPC server
//	  Params: none
//	  Result: { "status": "ok" }
func RunRPC(agent *xoragent.Agent, store *session.JSONLStore) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle SIGINT/SIGTERM for graceful shutdown.
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		cancel()
	}()

	state := &rpcState{
		store:    store,
		agent:    agent,
		sessions: make(map[string]*session.Session),
	}

	scanner := bufio.NewScanner(os.Stdin)
	// Use a generous buffer for large requests.
	scanner.Buffer(make([]byte, 0, 1024*64), 1024*1024)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		// Check for context cancellation (shutdown).
		select {
		case <-ctx.Done():
			return nil
		default:
		}

		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			writeRPCError("", -32700, fmt.Sprintf("Parse error: %v", err))
			continue
		}

		if req.ID == "" {
			// Notification — no response expected.
			continue
		}

		state.handleRPC(ctx, req)
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("rpc: read stdin: %w", err)
	}
	return nil
}

// handleRPC dispatches a single RPC request and writes the response.
func (s *rpcState) handleRPC(ctx context.Context, req rpcRequest) {
	switch req.Method {
	case "prompt":
		s.handlePrompt(ctx, req)
	case "session/create":
		s.handleCreateSession(ctx, req)
	case "session/list":
		s.handleListSessions(ctx, req)
	case "shutdown":
		s.handleShutdown(ctx, req)
	default:
		writeRPCError(req.ID, -32601, fmt.Sprintf("Method not found: %q", req.Method))
	}
}

// ---------------------------------------------------------------------------
// Method handlers
// ---------------------------------------------------------------------------

// handlePrompt processes a "prompt" RPC request.
func (s *rpcState) handlePrompt(ctx context.Context, req rpcRequest) {
	var params rpcPromptParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		writeRPCError(req.ID, -32602, fmt.Sprintf("Invalid params: %v", err))
		return
	}

	if params.Message == "" {
		writeRPCError(req.ID, -32602, "Missing 'message' in params")
		return
	}

	// Resolve session.
	s.mu.Lock()
	sess, exists := s.sessions[params.SessionID]
	if !exists && params.SessionID != "" {
		s.mu.Unlock()
		writeRPCError(req.ID, -32602, fmt.Sprintf("Session not found: %q", params.SessionID))
		return
	}
	if sess == nil {
		// Auto-create a session for new conversations.
		cwd, _ := os.Getwd()
		newSess, err := s.store.Create(ctx, cwd, "")
		if err != nil {
			s.mu.Unlock()
			writeRPCError(req.ID, -32000, fmt.Sprintf("Session create: %v", err))
			return
		}
		sess = newSess
		s.sessions[string(sess.ID)] = sess
		params.SessionID = string(sess.ID)
	}
	s.mu.Unlock()

	// Load existing session messages into the agent.
	if sess != nil {
		for _, m := range sess.Messages() {
			s.agent.AppendMessages(m)
		}
	}

	// Run the prompt.
	result, err := s.agent.Prompt(ctx, params.Message)
	if err != nil {
		writeRPCError(req.ID, -32000, fmt.Sprintf("Agent error: %v", err))
		return
	}

	// Persist new messages to the session.
	s.mu.Lock()
	for _, m := range s.agent.Messages() {
		e := session.MessageEntry(sess.LeafID, m)
		sess.AppendEntry(e)
	}
	if err := s.store.Save(ctx, sess); err != nil {
		s.mu.Unlock()
		writeRPCError(req.ID, -32000, fmt.Sprintf("Session save: %v", err))
		return
	}
	s.mu.Unlock()

	// Build the result.
	rpcResult, _ := json.Marshal(map[string]any{
		"content":    result.Text(),
		"session_id": string(sess.ID),
	})
	writeRPCResult(req.ID, rpcResult)
}

// handleCreateSession processes a "session/create" RPC request.
func (s *rpcState) handleCreateSession(ctx context.Context, req rpcRequest) {
	cwd, _ := os.Getwd()

	s.mu.Lock()
	defer s.mu.Unlock()

	sess, err := s.store.Create(ctx, cwd, "")
	if err != nil {
		writeRPCError(req.ID, -32000, fmt.Sprintf("Session create: %v", err))
		return
	}

	info := rpcSessionInfo{
		ID:           string(sess.ID),
		Name:         sess.Name,
		CWD:          sess.CWD,
		MessageCount: len(sess.Messages()),
		CreatedAt:    sess.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:    sess.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
	s.sessions[string(sess.ID)] = sess

	result, _ := json.Marshal(info)
	writeRPCResult(req.ID, result)
}

// handleListSessions processes a "session/list" RPC request.
func (s *rpcState) handleListSessions(ctx context.Context, req rpcRequest) {
	s.mu.Lock()
	defer s.mu.Unlock()

	all, err := s.store.Find(ctx, session.SessionFilter{Limit: 100})
	if err != nil {
		writeRPCError(req.ID, -32000, fmt.Sprintf("Session list: %v", err))
		return
	}

	type sessionEntry struct {
		ID           string `json:"id"`
		Name         string `json:"name,omitempty"`
		CWD          string `json:"cwd,omitempty"`
		MessageCount int    `json:"message_count"`
		CreatedAt    string `json:"created_at"`
		UpdatedAt    string `json:"updated_at"`
	}

	sessions := make([]sessionEntry, 0, len(all))
	for _, s := range all {
		sessions = append(sessions, sessionEntry{
			ID:           string(s.ID),
			Name:         s.Name,
			CWD:          s.CWD,
			MessageCount: s.MessageCount,
			CreatedAt:    s.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
			UpdatedAt:    s.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
		})
	}

	result, _ := json.Marshal(map[string]any{"sessions": sessions})
	writeRPCResult(req.ID, result)
}

// handleShutdown processes a "shutdown" RPC request.
func (s *rpcState) handleShutdown(ctx context.Context, req rpcRequest) {
	result, _ := json.Marshal(map[string]string{"status": "ok"})
	writeRPCResult(req.ID, result)
	os.Exit(0)
}

// ---------------------------------------------------------------------------
// RPC I/O helpers
// ---------------------------------------------------------------------------

// writeRPCResult writes a successful JSONL RPC response to stdout.
func writeRPCResult(id string, result json.RawMessage) {
	resp := rpcResponse{ID: id, Result: result}
	line, err := json.Marshal(resp)
	if err != nil {
		return
	}
	fmt.Println(string(line))
}

// writeRPCError writes an error JSONL RPC response to stdout.
func writeRPCError(id string, code int, message string) {
	resp := rpcResponse{
		ID: id,
		Error: &rpcError{
			Code:    code,
			Message: message,
		},
	}
	// Try stdout first; if that fails (e.g. broken pipe), fall back to stderr.
	line, err := json.Marshal(resp)
	if err != nil {
		fmt.Fprintf(os.Stderr, "rpc marshal error: %v\n", err)
		return
	}
	fmt.Println(string(line))
}


