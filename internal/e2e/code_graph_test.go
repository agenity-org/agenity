package e2e

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
)

// A map of the code is drawn only for a repository, once for the agents that start there together,
// and not again when nothing changed. Nobody waits for it.
func TestACodeGraphIsForARepository(t *testing.T) {
	if _, err := connectors.Here.Mapper(""); err != nil {
		t.Skip("no tool for it is part of the image: " + err.Error()) // TestAToolOfSomebodyElseDrawsTheMap is about that too
	}
	h := newHouse(t, ".local/state/chepherd", "plain", "repos/a/.git", "repos/a/sub", "repos/b/.git", "repos/none/.git", "repos/large/.git", ".local/state/chepherd/graphs/left/source")
	tools := t.TempDir()
	calls, slow, left := filepath.Join(tools, "calls"), filepath.Join(tools, "slow"), filepath.Join(h.state, "graphs/left/source")
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	at := func(path string) string { return filepath.Join(h.home, path) }
	for _, path := range []string{"home.py", "plain/plain.py", "repos/a/a.py", "repos/a/sub/sub.py", "repos/b/b.py", "repos/none/none.py", "repos/large/large.py"} {
		write(at(path), "x")
	}
	write(filepath.Join(left, "id"), "private")
	// It writes down what it got.
	write(filepath.Join(tools, "graphify"), `#!/bin/sh
[ "$1" = update ] || { echo "the answer"; exit 0; }
echo $(ls "$2") >> '`+calls+`'
[ -e "$2/none.py" ] && exit 1
[ -e '`+slow+`' ] && sleep "$(cat '`+slow+`')"
echo '{"nodes":[]}' > "$GRAPHIFY_OUT/graph.json"
`)
	t.Setenv("PATH", tools+string(filepath.ListSeparator)+os.Getenv("PATH"))

	seen := 0
	// all are the graphs that were made. One that was brought up to date is made completely once more after a
	// rest, when somebody asks (docs/adr/0051). On a slow computer the rest is over in here, so that one does not count.
	all := func() (made []string) {
		b, _ := os.ReadFile(calls)
		of := map[string]int{}
		for line := range strings.Lines(string(b)) {
			line = strings.TrimSpace(line)
			if of[line]++; line == "" || of[line] == 2 && (line == "a.py new.py sub" || line == "b.py later.py") {
				continue
			}
			made = append(made, line)
		}
		return made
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
			until("nothing about the graph of "+name, func() bool { return strings.Contains(h.output(), "[code map] "+name+": ") })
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
	built([]string{"none"}, "none.py")
	write(at("repos/a/new.py"), "x")
	write(slow, "3")
	h.person("one", at("repos/a"))
	h.person("two", at("repos/a"))
	h.person("three", at("repos/a"))
	built([]string{"one", "two", "three"}, "a.py new.py sub")

	asks := func(agent string) string {
		_, answer := h.post(h.mcp+"/mcp", agent, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{
			"name": "agenity.graph_explain", "arguments": map[string]any{"node": "x"}}})
		return answer
	}
	for agent, want := range map[string]string{
		"home":    "the home of the person who runs Agenity lies in this folder, so there is no code graph",
		"nowhere": "this folder is no git repository, so there is no code graph",
		"plain":   "this folder is no git repository, so there is no code graph",
		"none":    "there is no code graph: Graphify ended with an error, which stands in the log of Agenity; Agenity tries again after an hour",
		"a":       "the answer",
	} {
		if answer := asks(agent); !strings.Contains(answer, want) {
			t.Errorf("%s asks for its graph and gets %s, want %q", agent, answer, want)
		}
	}
	// Whoever asks gets the graph that is there, and it is renewed behind the answer.
	write(slow, "3")
	write(at("repos/b/later.py"), "x")
	was := time.Now()
	if answer := asks("b"); !strings.Contains(answer, "the answer") || !strings.Contains(answer, "of the files as they were on "+was.UTC().Format("2 January ")) || time.Since(was) > 2*time.Second {
		t.Errorf("after %v b gets %s", time.Since(was), answer)
	}
	until("nobody looked whether the graph of b is still right", func() bool { return len(all()) > seen })
	if got := all()[seen:]; !slices.Equal(got, []string{"b.py later.py"}) {
		t.Errorf("the graph of b is made of %q", got)
	}
	seen++
	// The person reads once why there is none.
	h.person("none-too", at("repos/none"))
	built([]string{"none-too"})
	resp, err := http.Get("http://" + h.http + "/api/v1/events?limit=500&token=" + h.token)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	events, err := io.ReadAll(resp.Body)
	if n := strings.Count(string(events), "There is no code map of none: Graphify ended with an error"); err != nil || n != 1 {
		t.Errorf("the person reads it %d times (%v): %s", n, err, events)
	}

	if err := os.Mkdir(at(".git"), 0o700); err != nil { // a person keeps their settings in git
		t.Fatal(err)
	}
	h.person("settings", at(""))
	h.person("own", "")
	h.person("below", at("plain"))
	built([]string{"settings", "own", "below"})

	write(slow, "60")
	h.person("cut", at("repos/large"))
	until("no build of large", func() bool { return len(all()) > seen })
	if answer := asks("cut"); !strings.Contains(answer, "is being made: it has just begun, or waits for another one. Go on without it, and ask again in some minutes") {
		t.Errorf("while its graph is made an agent hears %s", answer)
	}
	h.stop()
	if left, _ := filepath.Glob(filepath.Join(h.state, "graphs/*/source")); len(left) > 0 {
		t.Errorf("the daemon ended and left the files of a build: %q", left)
	}
	if _, err := http.Get("http://" + h.http + "/healthz"); err == nil {
		t.Error("the daemon still runs")
	}
}
