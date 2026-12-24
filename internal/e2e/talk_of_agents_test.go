package e2e

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Agents write to each other while no dashboard is open. With each message the program
// stores who is in the team, so Talk still shows it when both have ended.
func TestTalkShowsWhatAgentsWroteThatHaveEnded(t *testing.T) {
	h := newHouse(t, ".local/state/chepherd", "repos")
	repos := filepath.Join(h.home, "repos")
	h.starts("--cwd", repos)
	for _, name := range []string{"ann", "bob"} {
		if code, answer := h.post(h.http+"/api/v1/sessions", "", map[string]any{"name": name, "agent": "sovereign-shell", "team": "crew", "cwd": repos}); code != http.StatusCreated {
			t.Fatalf("%s: %d %s\n%s", name, code, answer, h.output())
		}
	}
	const words = "the work is done"
	if _, answer := h.post(h.mcp+"/mcp", "ann", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{
		"name": "agenity.send_to_session", "arguments": map[string]any{"name": "bob", "body": words}}}); !strings.Contains(answer, `"isError":false`) {
		t.Fatalf("ann cannot write to bob: %s", answer)
	}
	for _, name := range []string{"ann", "bob"} {
		if code := h.ask(http.MethodDelete, "http://"+h.http+"/api/v1/sessions/"+name, "", h.token); code >= 300 {
			t.Fatalf("%s does not end: %d", name, code)
		}
	}
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if list := h.get("/api/v1/sessions"); !strings.Contains(list, `"ann"`) && !strings.Contains(list, `"bob"`) {
			break
		} else if time.Now().After(end) {
			t.Fatalf("they are still there: %s", list)
		}
	}
	if talk := h.get("/api/v1/teams/crew/messages"); strings.Count(talk, words) != 1 {
		t.Errorf("Talk of their team shows it %d times: %s", strings.Count(talk, words), talk)
	}
}

// get is what the person gets from the API.
func (h *house) get(path string) string {
	h.t.Helper()
	r, err := http.NewRequest(http.MethodGet, "http://"+h.http+path, nil)
	if err != nil {
		h.t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer "+h.token)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		h.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK {
		h.t.Fatalf("%s: %d %v %s", path, resp.StatusCode, err, b)
	}
	return string(b)
}
