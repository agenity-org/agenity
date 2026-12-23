package mcpserver

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

// The bridge writes one line per message. The server's frames already end in a
// newline, and the bridge added another: claude-code logged each empty line as
// an error.
func TestBridgeWritesOneLinePerMessage(t *testing.T) {
	if url := os.Getenv("TEST_BRIDGE_URL"); url != "" {
		_ = BridgeStdioToHTTP(url)
		os.Exit(0)
	}
	up := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		if _, _, err := c.ReadMessage(); err != nil {
			return
		}
		for id := 1; id <= 2; id++ {
			_ = c.WriteJSON(rpcResp{JSONRPC: "2.0", ID: id, Result: map[string]any{}})
		}
	}))
	defer srv.Close()

	// The bridge reads and writes the process's own stdin and stdout, so it
	// runs in a process of its own: this test binary, with the address set.
	cmd := exec.Command(os.Args[0], "-test.run=^TestBridgeWritesOneLinePerMessage$")
	cmd.Env = append(os.Environ(), "CHEPHERD_AGENT_NAME=", "TEST_BRIDGE_URL=ws"+strings.TrimPrefix(srv.URL, "http"))
	in, err := cmd.StdinPipe() // stays open: a closed stdin ends the bridge
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	_, _ = io.WriteString(in, `{"jsonrpc":"2.0","id":1,"method":"ping"}`+"\n")
	got, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(got), "\n"); n != 2 || strings.Contains(string(got), "\n\n") {
		t.Fatalf("2 messages gave %d lines: %q", n, got)
	}
}
