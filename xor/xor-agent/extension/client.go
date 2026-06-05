package extension

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"sync"
	"time"
)

// defaultCallTimeout is the maximum time to wait for a single extension call
// (initialize, tool execution, shutdown) before timing out.
const defaultCallTimeout = 30 * time.Second

// JSONLClient communicates with an extension subprocess over JSONL
// (JSON Lines) on stdin/stdout.
//
// The client starts the extension binary, sends requests as JSON objects
// terminated by newlines on stdin, and reads responses from stdout.
// A background readLoop goroutine dispatches incoming responses back to
// the correct pending caller using the request ID as a key.
type JSONLClient struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser
	dec    *json.Decoder
	done   chan struct{} // closed when readLoop exits

	pending   sync.Map // map[string]chan<- *Response
	writeMu   sync.Mutex
	closeOnce sync.Once
	closed    bool
}

// NewJSONLClient starts the extension binary and creates a client connected
// to its stdin/stdout. The binary is expected to be a compiled Go extension
// that reads JSONL from stdin and writes JSONL to stdout.
//
// The provided context can be used to kill the process on cancellation.
// The process's stderr is forwarded to the agent's stderr for debugging.
func NewJSONLClient(ctx context.Context, binaryPath string) (*JSONLClient, error) {
	cmd := exec.CommandContext(ctx, binaryPath)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("extension stdin pipe: %w", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		return nil, fmt.Errorf("extension stdout pipe: %w", err)
	}

	cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		stdin.Close()
		stdout.Close()
		return nil, fmt.Errorf("start extension binary %q: %w", binaryPath, err)
	}

	c := &JSONLClient{
		cmd:    cmd,
		stdin:  stdin,
		stdout: stdout,
		dec:    json.NewDecoder(bufio.NewReader(stdout)),
		done:   make(chan struct{}),
	}

	go c.readLoop()

	return c, nil
}

// readLoop continuously reads JSONL responses from stdout and dispatches
// them to the channel registered for the response ID. Exits when the
// decoder returns an error (stdin closed, process exited, etc.).
func (c *JSONLClient) readLoop() {
	defer close(c.done)

	for {
		var raw json.RawMessage
		if err := c.dec.Decode(&raw); err != nil {
			if err != io.EOF {
				log.Printf("[extension] read error: %v", err)
			}
			return
		}

		// Extract the ID to find the pending channel.
		var base struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(raw, &base); err != nil || base.ID == "" {
			log.Printf("[extension] skipping malformed response: %s", string(raw))
			continue
		}

		// Dispatch to the waiting caller.
		if ch, ok := c.pending.Load(base.ID); ok {
			resp := new(Response)
			if err := json.Unmarshal(raw, resp); err != nil {
				// Send a synthetic error so the caller doesn't hang.
				resp = &Response{
					ID: base.ID,
					Error: &ErrorObj{
						Code:    -2,
						Message: fmt.Sprintf("malformed response: %v", err),
					},
				}
			}
			// Non-blocking send: channel has buffer 1.
			select {
			case ch.(chan *Response) <- resp:
			default:
			}
		}
	}
}

// WriteRequest sends a JSONL request to the extension's stdin.
// It is safe for concurrent use.
func (c *JSONLClient) WriteRequest(id, method string, params any) error {
	req := Request{
		ID:     id,
		Method: method,
		Params: params,
	}

	data, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal request: %w", err)
	}

	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	if c.closed {
		return fmt.Errorf("client is closed")
	}

	data = append(data, '\n')
	if _, err := c.stdin.Write(data); err != nil {
		return fmt.Errorf("write to extension stdin: %w", err)
	}

	return nil
}

// Call sends a request and waits for the response. It creates a pending
// entry so the readLoop can dispatch the response back to this goroutine.
//
// The caller should use a context with timeout to prevent hanging on
// unresponsive extensions.
func (c *JSONLClient) Call(ctx context.Context, id, method string, params any) (*Response, error) {
	// Create a buffered channel so the readLoop never blocks on send.
	ch := make(chan *Response, 1)

	// Register the pending channel before writing the request to avoid
	// a race where the response arrives before registration.
	c.pending.Store(id, ch)
	defer c.pending.Delete(id)

	if err := c.WriteRequest(id, method, params); err != nil {
		return nil, err
	}

	// Wait for response or timeout.
	select {
	case resp := <-ch:
		return resp, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.done:
		return nil, fmt.Errorf("extension process exited before responding")
	}
}

// CallWithTimeout is a convenience wrapper around Call that uses a default
// timeout and sends a human-readable error on timeout.
func (c *JSONLClient) CallWithTimeout(id, method string, params any) (*Response, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultCallTimeout)
	defer cancel()

	resp, err := c.Call(ctx, id, method, params)
	if err != nil {
		return nil, fmt.Errorf("extension call %s/%s: %w", id, method, err)
	}
	return resp, nil
}

// PID returns the process ID of the extension subprocess, or 0 if not started.
func (c *JSONLClient) PID() int {
	if c.cmd == nil || c.cmd.Process == nil {
		return 0
	}
	return c.cmd.Process.Pid
}

// Close sends a graceful shutdown signal by closing stdin, then waits for
// the process to exit. It is safe to call multiple times.
func (c *JSONLClient) Close() error {
	var closeErr error

	c.closeOnce.Do(func() {
		c.writeMu.Lock()
		c.closed = true
		c.writeMu.Unlock()

		// Close stdin to signal the extension to exit.
		if err := c.stdin.Close(); err != nil {
			closeErr = fmt.Errorf("close extension stdin: %w", err)
		}

		// Wait for readLoop to finish.
		<-c.done

		// Wait for the process to exit.
		if err := c.cmd.Wait(); err != nil {
			if closeErr != nil {
				closeErr = fmt.Errorf("%v; wait: %v", closeErr, err)
			} else {
				closeErr = fmt.Errorf("extension wait: %w", err)
			}
		}
	})

	return closeErr
}
