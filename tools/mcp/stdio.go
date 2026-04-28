package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"sync"
	"time"
)

// stdioTransport launches an MCP server as a subprocess and speaks JSON-RPC
// 2.0 over newline-delimited JSON on its stdin/stdout. A single reader
// goroutine pumps server responses into per-request reply channels keyed by
// request ID.
type stdioTransport struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	writeM sync.Mutex

	pendingM sync.Mutex
	pending  map[int]chan rpcResponse

	notifM   sync.Mutex
	notifier func(method string, params json.RawMessage)

	closeOnce sync.Once
	closeErr  error
	done      chan struct{}
}

// OnNotification registers (or replaces) the handler invoked for every
// incoming server-pushed JSON-RPC notification. nil clears the handler.
// Called at most once per Client — *mcp.Client multiplexes by method.
func (t *stdioTransport) OnNotification(handler func(method string, params json.RawMessage)) {
	t.notifM.Lock()
	defer t.notifM.Unlock()
	t.notifier = handler
}

func (t *stdioTransport) dispatchNotification(method string, params json.RawMessage) {
	t.notifM.Lock()
	h := t.notifier
	t.notifM.Unlock()
	if h != nil {
		h(method, params)
	}
}

func newStdioTransport(command string, args []string, env map[string]string) (*stdioTransport, error) {
	if command == "" {
		return nil, fmt.Errorf("stdio transport: command is required")
	}

	cmd := exec.Command(command, args...)
	cmd.Env = append(os.Environ(), envSliceFromMap(env)...)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", command, err)
	}

	t := &stdioTransport{
		cmd:     cmd,
		stdin:   stdin,
		pending: make(map[int]chan rpcResponse),
		done:    make(chan struct{}),
	}

	go t.readLoop(stdout)
	go t.drainStderr(stderr, command)

	return t, nil
}

func envSliceFromMap(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, k+"="+v)
	}
	return out
}

func (t *stdioTransport) readLoop(stdout io.Reader) {
	defer close(t.done)
	scanner := bufio.NewScanner(stdout)
	// MCP responses can carry large tool outputs; allow up to 16 MiB per line.
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var resp rpcResponse
		if err := json.Unmarshal(line, &resp); err != nil {
			slog.Debug("mcp stdio: non-JSON line", "line", string(line))
			continue
		}
		if resp.ID == 0 {
			// No response ID → this is a server-pushed notification.
			// Re-parse with the notification shape so we keep Params as
			// RawMessage for the subscriber (rpcResponse drops Method).
			var note rpcNotificationIn
			if err := json.Unmarshal(line, &note); err == nil && note.Method != "" {
				t.dispatchNotification(note.Method, note.Params)
			}
			continue
		}
		t.pendingM.Lock()
		ch, ok := t.pending[resp.ID]
		delete(t.pending, resp.ID)
		t.pendingM.Unlock()
		if ok {
			ch <- resp
		}
	}
	// On EOF / error fail any still-pending calls so callers unblock.
	t.pendingM.Lock()
	for id, ch := range t.pending {
		close(ch)
		delete(t.pending, id)
	}
	t.pendingM.Unlock()
}

func (t *stdioTransport) drainStderr(r io.Reader, command string) {
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		slog.Info("mcp stdio stderr", "command", command, "line", scanner.Text())
	}
}

func (t *stdioTransport) registerPending(id int) chan rpcResponse {
	ch := make(chan rpcResponse, 1)
	t.pendingM.Lock()
	t.pending[id] = ch
	t.pendingM.Unlock()
	return ch
}

func (t *stdioTransport) unregisterPending(id int) {
	t.pendingM.Lock()
	delete(t.pending, id)
	t.pendingM.Unlock()
}

func (t *stdioTransport) writeFrame(payload any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal frame: %w", err)
	}
	b = append(b, '\n')
	t.writeM.Lock()
	defer t.writeM.Unlock()
	_, err = t.stdin.Write(b)
	return err
}

func (t *stdioTransport) Call(ctx context.Context, req rpcRequest) (rpcResponse, error) {
	ch := t.registerPending(req.ID)

	if err := t.writeFrame(req); err != nil {
		t.unregisterPending(req.ID)
		return rpcResponse{}, fmt.Errorf("write request: %w", err)
	}

	select {
	case resp, ok := <-ch:
		if !ok {
			return rpcResponse{}, errors.New("stdio transport closed before response")
		}
		return resp, nil
	case <-ctx.Done():
		t.unregisterPending(req.ID)
		return rpcResponse{}, ctx.Err()
	case <-t.done:
		return rpcResponse{}, errors.New("stdio transport closed before response")
	}
}

// Notify sends a JSON-RPC notification (no response expected).
func (t *stdioTransport) Notify(_ context.Context, n rpcNotification) error {
	return t.writeFrame(n)
}

func (t *stdioTransport) Close() error {
	t.closeOnce.Do(func() {
		// Closing stdin signals the server to exit cleanly.
		if err := t.stdin.Close(); err != nil {
			t.closeErr = err
		}
		// Give the process a chance to exit on its own after stdin close. If it
		// doesn't exit within a short window we kill it.
		exited := make(chan error, 1)
		go func() { exited <- t.cmd.Wait() }()
		select {
		case <-exited:
		case <-time.After(2 * time.Second):
			_ = t.cmd.Process.Kill()
			<-exited
		}
	})
	return t.closeErr
}
