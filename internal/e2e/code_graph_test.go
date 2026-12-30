package e2e

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// graphify takes every processor. So it runs only for a repository, once for the
// agents that start there together, and not again when nothing changed.
func TestACodeGraphIsForARepository(t *testing.T) {
	h := newHouse(t, ".local/state/chepherd", "plain", "repos/a/.git", "repos/a/sub", "repos/b/.git", "repos/none/.git", ".local/state/chepherd/graphs/left/source")
	tools := t.TempDir()
	calls, slow, left := filepath.Join(tools, "calls"), filepath.Join(tools, "slow"), filepath.Join(h.state, "graphs/left/source")
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	at := func(path string) string { return filepath.Join(h.home, path) }
	for _, path := range []string{"home.py", "plain/plain.py", "repos/a/a.py", "repos/a/sub/sub.py", "repos/b/b.py", "repos/none/none.txt"} {
		write(at(path), "x")
	}
	write(filepath.Join(left, "id"), "private")
	// It writes down what it got.
	write(filepath.Join(tools, "graphify"), `#!/bin/sh
[ "$1" = update ] || { echo "the answer"; exit 0; }
echo $(ls "$2") >> '`+calls+`'
[ -e "$2/none.txt" ] && exit 1
[ -e '`+slow+`' ] && sleep "$(cat '`+slow+`')"
echo '{"nodes":[]}' > "$GRAPHIFY_OUT/graph.json"
`)
	t.Setenv("PATH", tools+string(filepath.ListSeparator)+os.Getenv("PATH"))

	seen := 0
	all := func() []string {
		b, _ := os.ReadFile(calls)
		return strings.FieldsFunc(string(b), func(c rune) bool { return c == '\n' })
	}
	until := func(what string, is func() bool) {
		t.Helper()
		for end := time.Now().Add(30 * time.Second); !is(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s: %q\n%s", what, all(), h.output())
			}
		}
	}
	// built checks what graphs were made for these agents.
	built := func(agents []string, want ...string) {
		t.Helper()
		for _, name := range agents {
			until("nothing about the graph of "+name, func() bool { return strings.Contains(h.output(), "[graphify] "+name+": ") })
		}
		got := all()[seen:]
		seen += len(got)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("graphs for %q: made of %q, want %q", agents, got, want)
		}
	}

	h.starts()
	if _, err := os.Stat(left); !os.IsNotExist(err) {
		t.Errorf("the files of a build that was cut off stay: %v", err)
	}
	h.person("home", at(""))
	h.person("nowhere", "") // it has a folder of its own beside the state
	h.person("plain", at("plain"))
	built([]string{"lead", "home", "nowhere", "plain"})

	h.person("a", at("repos/a"))
	h.person("sub", at("repos/a/sub"))
	h.person("b", at("repos/b"))
	built([]string{"a", "sub", "b"}, "a.py sub", "b.py", "sub.py")
	h.person("later", at("repos/a"))
	built([]string{"later"})
	h.person("none", at("repos/none"))
	built([]string{"none"}, "none.txt")
	write(at("repos/a/new.py"), "x")
	write(slow, "3")
	h.person("one", at("repos/a"))
	h.person("two", at("repos/a"))
	h.person("three", at("repos/a"))
	built([]string{"one", "two", "three"}, "a.py new.py sub")

	for agent, want := range map[string]string{
		"home":    "the home of the person who runs Agenity lies in this folder, so there is no code graph",
		"nowhere": "this folder is no git repository, so there is no code graph",
		"plain":   "this folder is no git repository, so there is no code graph",
		"none":    "there is no code graph: graphify made no graph: it found no code, or it failed",
		"a":       "the answer",
	} {
		_, answer := h.post(h.mcp+"/mcp", agent, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{
			"name": "agenity.graph_explain", "arguments": map[string]any{"node": "x"}}})
		if !strings.Contains(answer, want) {
			t.Errorf("%s asks for its graph and gets %s, want %q", agent, answer, want)
		}
	}

	if err := os.Mkdir(at(".git"), 0o700); err != nil { // a person keeps their settings in git
		t.Fatal(err)
	}
	h.person("settings", at(""))
	h.person("own", "")
	h.person("below", at("plain"))
	built([]string{"settings", "own", "below"})

	write(at("repos/b/new.py"), "x")
	write(slow, "60")
	h.person("cut", at("repos/b"))
	until("no build of b", func() bool { return len(all()) > seen })
	h.stop()
	if left, _ := filepath.Glob(filepath.Join(h.state, "graphs/*/source")); len(left) > 0 {
		t.Errorf("the daemon ended and left the files of a build: %q", left)
	}
	if _, err := http.Get("http://" + h.http + "/healthz"); err == nil {
		t.Error("the daemon still runs")
	}
}
