package mcpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// The WebSocket server answers a request and never a notification (a message
// without an id, JSON-RPC 2.0 §4.1). claude-code drops the whole connection on
// an answer without an id, and the agent then loses every tool (#754).
func TestWSNeverAnswersANotification(t *testing.T) {
	s := &Server{}
	srv := httptest.NewServer(http.HandlerFunc(s.handleWS))
	defer srv.Close()
	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.Close()

	for _, frame := range []string{
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":7,"method":"initialize","params":{}}`,
	} {
		if err := c.WriteMessage(websocket.TextMessage, []byte(frame)); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, frame, err := c.ReadMessage()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var got struct {
		ID json.RawMessage `json:"id"`
	}
	if err := json.Unmarshal(frame, &got); err != nil {
		t.Fatalf("answer is not JSON: %v", err)
	}
	if string(got.ID) != "7" {
		t.Fatalf("the first answer is %s, want the answer to request 7", frame)
	}
}
