package e2e

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
)

// Somebody adds a tool of their own for a job that a built-in one did, and chooses it (docs/adr/0096). No line of the program knows it. One
// project has it, another one has nobody, and an agent reads in one sentence why there is no map.
func TestAToolOfSomebodyElseDrawsTheMap(t *testing.T) {
	var drawn atomic.Int32
	moor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		b, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/draw":
			drawn.Add(1)
			_, _ = fmt.Fprintf(w, `{"seen":%t}`, strings.Contains(string(b), `{"path":"main.py","text":"made up"}`))
		case "/explain":
			_, _ = fmt.Fprintf(w, `{"text":"Moor has seen it: %t"}`, strings.Contains(string(b), `"seen":true`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer moor.Close()

	h := newHouse(t, ".local/state/chepherd", "repos/shop/.git", "repos/mill/.git")
	for _, name := range []string{"shop", "mill"} {
		if err := os.WriteFile(filepath.Join(h.home, "repos", name, "main.py"), []byte("made up"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h.starts()
	for _, name := range []string{"shop", "mill"} {
		if code, says := h.post(h.http+"/api/v1/sessions", "", map[string]any{"name": name, "agent": "sovereign-shell", "team": name, "cwd": filepath.Join(h.home, "repos", name)}); code != http.StatusCreated {
			t.Fatalf("%d %s", code, says)
		}
	}
	asks := func(agent string) string {
		_, answer := h.post(h.mcp+"/mcp", agent, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{
			"name": "agenity.graph_explain", "arguments": map[string]any{"node": "x"}}})
		return answer
	}
	hears := func(agent, want string) {
		t.Helper()
		answer := ""
		for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			if answer = asks(agent); strings.Contains(answer, want) {
				return
			}
		}
		t.Errorf("%s hears %s, want %q\n%s", agent, answer, want, h.output())
	}

	// Agenity works without the tool that it brings along, and the agent reads why there is no map.
	first := "there is no code graph"
	if _, err := connectors.Here.Mapper(""); err != nil {
		first += " here: nothing is set up for it. Read the files"
	}
	hears("mill", first)

	code, says := h.post(h.http+"/api/v1/connectors/read", "", map[string]any{"files": map[string][]byte{"moor/connector.yaml": []byte(
		"version: agenity.org/v1\nkind: connector\nid: moor\nname: Moor\nabout: A made-up tool.\ngives: [{kind: map, address: \"" + moor.URL + "\"}]\n")}})
	var read struct{ Sum string }
	if err := json.Unmarshal([]byte(says), &read); err != nil || code != http.StatusOK {
		t.Fatalf("%d %s", code, says)
	}
	if code, says := h.post(h.http+"/api/v1/connectors", "", map[string]any{"sum": read.Sum}); code != http.StatusOK {
		t.Fatalf("%d %s", code, says)
	}
	if n := drawn.Load(); n != 0 {
		t.Errorf("nobody has chosen it, and it got the code %d times", n)
	}

	lets := func(by, project string, want int) {
		t.Helper()
		if code, says := h.send(http.MethodPut, "/api/v1/connectors/jobs/map", map[string]any{"by": by, "project": project}); code != want {
			t.Errorf("%s in %q: %d %s", by, project, code, says)
		}
	}
	lets("moor", "shop", http.StatusOK)
	lets("nobody", "", http.StatusOK)
	hears("shop", "Moor has seen it: true")
	hears("mill", "there is no code graph here: it is switched off. Read the files")
	if n := drawn.Load(); n != 1 {
		t.Errorf("it got the code %d times", n)
	}
	lets("valley", "", http.StatusNotFound)
	lets("moor", "attic", http.StatusNotFound)
	if code, _ := h.send(http.MethodPut, "/api/v1/connectors/jobs/voice", map[string]any{"by": "moor"}); code != http.StatusNotFound {
		t.Errorf("the voice is no such job: %d", code)
	}

	// The choice is there after a start, and ends with the connector.
	h.starts()
	if is := h.get("/api/v1/connectors"); !strings.Contains(is, `{"id":"map","now":{"":"nobody","shop":"moor"}}`) {
		t.Errorf("what the page gets: %s", is[max(0, strings.Index(is, `"jobs"`)):])
	}
	if code, says := h.send(http.MethodDelete, "/api/v1/connectors/moor", nil); code != http.StatusOK {
		t.Errorf("%d %s", code, says)
	}
	if code, says := h.post(h.http+"/api/v1/sessions", "", map[string]any{"name": "again", "agent": "sovereign-shell", "team": "shop", "cwd": filepath.Join(h.home, "repos/shop")}); code != http.StatusCreated {
		t.Fatalf("%d %s", code, says)
	}
	hears("again", "there is no code graph here: what was chosen for it is not there any more. Read the files")
}

// send is a call of the person to the API.
func (h *house) send(method, path string, body any) (int, string) {
	h.t.Helper()
	b, _ := json.Marshal(body)
	r, err := http.NewRequest(method, "http://"+h.http+path, strings.NewReader(string(b)))
	if err != nil {
		h.t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+h.token)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		h.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if b, err = io.ReadAll(resp.Body); err != nil {
		h.t.Fatal(err)
	}
	return resp.StatusCode, string(b)
}
