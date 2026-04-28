package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// httpTransport speaks JSON-RPC 2.0 to a streamable-HTTP MCP server. Each call
// is a single POST; responses may come back as `application/json` or as an SSE
// stream (DeepWiki and friends do the latter even for unary calls).
type httpTransport struct {
	baseURL   string
	authToken string
	http      *http.Client
}

func newHTTPTransport(baseURL, authToken string) *httpTransport {
	return &httpTransport{
		baseURL:   baseURL,
		authToken: authToken,
		http:      &http.Client{Timeout: 30 * time.Second},
	}
}

func (t *httpTransport) Close() error { return nil }

func (t *httpTransport) Call(ctx context.Context, req rpcRequest) (rpcResponse, error) {
	b, err := json.Marshal(req)
	if err != nil {
		return rpcResponse{}, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, t.baseURL, bytes.NewReader(b))
	if err != nil {
		return rpcResponse{}, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json, text/event-stream")
	if t.authToken != "" {
		httpReq.Header.Set("Authorization", "Bearer "+t.authToken)
	}

	resp, err := t.http.Do(httpReq)
	if err != nil {
		return rpcResponse{}, fmt.Errorf("request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return rpcResponse{}, fmt.Errorf("status %d: %s", resp.StatusCode, string(body))
	}

	return decodeHTTPResponse(resp.Header.Get("Content-Type"), resp.Body, req.ID)
}

// decodeHTTPResponse handles both plain JSON and Server-Sent Events responses.
// Streamable-HTTP MCP servers (e.g. DeepWiki) may respond with text/event-stream
// even for unary requests; we scan for the first matching-ID data: payload.
func decodeHTTPResponse(contentType string, body io.Reader, wantID int) (rpcResponse, error) {
	if strings.Contains(contentType, "text/event-stream") {
		scanner := bufio.NewScanner(body)
		scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			payload, ok := strings.CutPrefix(line, "data: ")
			if !ok {
				payload, ok = strings.CutPrefix(line, "data:")
			}
			if !ok {
				continue
			}
			var r rpcResponse
			if err := json.Unmarshal([]byte(strings.TrimSpace(payload)), &r); err != nil {
				continue
			}
			if r.ID == wantID {
				return r, nil
			}
		}
		if err := scanner.Err(); err != nil {
			return rpcResponse{}, fmt.Errorf("read sse stream: %w", err)
		}
		return rpcResponse{}, fmt.Errorf("sse stream closed without matching response for id %d", wantID)
	}
	var r rpcResponse
	if err := json.NewDecoder(body).Decode(&r); err != nil {
		return rpcResponse{}, fmt.Errorf("decode response: %w", err)
	}
	return r, nil
}
