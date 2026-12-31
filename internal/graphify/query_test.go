package graphify

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestExplain_InvokesCLIWithGraphFlag(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	stub := writeStub(t, "printf '%s\\n' \"$@\" > "+argsFile+"\necho EXPLANATION\n")
	c := &Client{Bin: stub}
	out, err := c.Explain(context.Background(), "/g/graph.json", "add()")
	if err != nil {
		t.Fatalf("Explain: %v", err)
	}
	if !strings.Contains(out, "EXPLANATION") {
		t.Errorf("output not returned; got %q", out)
	}
	got, _ := os.ReadFile(argsFile)
	for _, want := range []string{"explain", "add()", "--graph", "/g/graph.json"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("explain args missing %q; got:\n%s", want, got)
		}
	}
}

func TestShortestPath_InvokesCLI(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	stub := writeStub(t, "printf '%s\\n' \"$@\" > "+argsFile+"\necho PATH\n")
	c := &Client{Bin: stub}
	if _, err := c.ShortestPath(context.Background(), "/g/graph.json", "A", "B"); err != nil {
		t.Fatalf("ShortestPath: %v", err)
	}
	got, _ := os.ReadFile(argsFile)
	for _, want := range []string{"path", "A", "B", "--undirected", "--graph", "/g/graph.json"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("path args missing %q; got:\n%s", want, got)
		}
	}
}

// A name that several things have, or none, is no fault of the graph, and graphify says what is
// like it. An agent that hears of an error asks no second time.
func TestAnAnswerThatNamesOthersIsAnAnswer(t *testing.T) {
	for code, answers := range map[string]bool{"0": true, "3": true, "4": true, "1": false, "2": false} {
		c := &Client{Bin: writeStub(t, "echo 'these are like it: a, b' >&2\nexit "+code+"\n")}
		if says, err := c.Explain(context.Background(), "/g/graph.json", "x"); (err == nil) != answers || answers && says != "these are like it: a, b\n" {
			t.Errorf("exit %s: %q, %v", code, says, err)
		}
	}
}

// Each question reads the whole graph into the memory, and many agents ask.
func TestQuestionsAreAnsweredOneAfterTheOther(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	c := &Client{Bin: writeStub(t, "echo begin >> '"+log+"'\nsleep 0.3\necho end >> '"+log+"'\n")}
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if _, err := c.Explain(context.Background(), "/g/graph.json", "x"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if b, _ := os.ReadFile(log); string(b) != strings.Repeat("begin\nend\n", 3) {
		t.Errorf("they ran as %q", b)
	}
	c.asks.Lock()
	defer c.asks.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := c.Explain(ctx, "/g/graph.json", "x"); err == nil || !strings.Contains(err.Error(), "ask again in a minute") {
		t.Errorf("who had no turn hears %v", err)
	}
}

func TestQuery_Validation(t *testing.T) {
	c := New(t.TempDir())
	if _, err := c.Explain(context.Background(), "", "x"); err == nil {
		t.Error("Explain: expected error for empty graphPath")
	}
	if _, err := c.Explain(context.Background(), "g", ""); err == nil {
		t.Error("Explain: expected error for empty node")
	}
	if _, err := c.ShortestPath(context.Background(), "g", "a", ""); err == nil {
		t.Error("ShortestPath: expected error for empty endpoint")
	}
}

// Real-byte coverage: build a graph with the real CLI, then explain a node
// that the build produced. Skips when graphify is absent.
func TestExplain_RealGraphify(t *testing.T) {
	c := New(t.TempDir())
	if !c.Available() {
		t.Skip("real graphify not on PATH")
	}
	repo := t.TempDir()
	src := "package main\nfunc add(a, b int) int { return a + b }\nfunc main() { println(add(1, 2)) }\n"
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err != nil {
		t.Fatalf("build: %v", err)
	}
	out, err := c.Explain(context.Background(), c.GraphPath(repo), "add")
	if err != nil {
		t.Fatalf("real explain: %v", err)
	}
	if strings.TrimSpace(out) == "" {
		t.Error("real graphify explain returned empty output")
	}
}
