// Package toolstest is a small server of tools for the tests (MCP over HTTP). It imports nothing of Agenity, so that every
// package can use it.
package toolstest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Key is the account that a Server takes.
const Key = "lake-4711-key-of-the-tests"

// Server has two tools at first: find_boat only reads, and rent_boat changes something.
type Server struct {
	*httptest.Server
	mu     sync.Mutex
	tools  []map[string]any
	answer func(tool string, args map[string]any) any
	stream bool
	called []string
	keys   []string
}

// New starts one that ends with the test.
func New(t *testing.T) *Server {
	t.Helper()
	s := &Server{tools: []map[string]any{FindBoat(), RentBoat()}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.answers))
	t.Cleanup(s.Close)
	return s
}

// FindBoat is a tool that the server marks as one that only reads.
func FindBoat() map[string]any {
	return map[string]any{"name": "find_boat", "description": "Find a boat on the lake by its name.", "annotations": map[string]any{"readOnlyHint": true},
		"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"name": map[string]any{"type": "string"}}, "required": []any{"name"}}}
}

// RentBoat is a tool that changes something.
func RentBoat() map[string]any {
	return map[string]any{"name": "rent_boat", "description": "Rent a boat for some hours.",
		"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"boat": map[string]any{"type": "string"}, "hours": map[string]any{"type": "integer"}}, "required": []any{"boat"}}}
}

// Has gives it other tools from now on.
func (s *Server) Has(tools ...map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tools = tools
}

// Answers is what a tool gives back from now on: the result of tools/call, or a string for a text. An http.HandlerFunc answers
// the whole call itself.
func (s *Server) Answers(with func(tool string, args map[string]any) any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answer = with
}

// Streams lets it answer as a stream of events, with something else before the answer.
func (s *Server) Streams() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stream = true
}

// Called are the calls of tools that it got, as "rent_boat {"boat":"Anna"}".
func (s *Server) Called() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.called)
}

// Keys are what it was shown as an account, each once.
func (s *Server) Keys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Compact(slices.Sorted(slices.Values(s.keys)))
}

func (s *Server) answers(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	s.mu.Lock()
	s.keys = append(s.keys, key)
	tools, answer, stream := s.tools, s.answer, s.stream
	s.mu.Unlock()
	if key != Key {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var q struct {
		ID     *int
		Method string
		Params struct {
			Name      string
			Arguments map[string]any
			Cursor    string
		}
	}
	if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&q) != nil || q.ID == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if q.Method != "initialize" && r.Header.Get("Mcp-Session-Id") != "one" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var result any
	switch q.Method {
	case "initialize":
		w.Header().Set("Mcp-Session-Id", "one")
		result = map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "lake", "version": "1"}}
	case "tools/list": // one on each page
		at := 0
		_, _ = fmt.Sscan(q.Params.Cursor, &at)
		page := map[string]any{"tools": tools[min(at, len(tools)):min(at+1, len(tools))]}
		if at+1 < len(tools) {
			page["nextCursor"] = fmt.Sprint(at + 1)
		}
		result = page
	case "tools/call":
		args, _ := json.Marshal(q.Params.Arguments)
		s.mu.Lock()
		s.called = append(s.called, q.Params.Name+" "+string(args))
		s.mu.Unlock()
		result = "Done: " + q.Params.Name
		if answer != nil {
			result = answer(q.Params.Name, q.Params.Arguments)
		}
		if whole, is := result.(http.HandlerFunc); is {
			whole(w, r)
			return
		}
		if text, is := result.(string); is {
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}}
		}
	}
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": *q.ID, "result": result})
	if stream {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/message\",\"params\":{}}\n\nid: 7\ndata: %s\n\n", b)
		w.(http.Flusher).Flush()
		<-r.Context().Done() // it leaves the stream open
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}
