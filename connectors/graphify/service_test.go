package graphify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/codemap"
)

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(body), 0o644)); err != nil {
		t.Fatal(err)
	}
}

// stub is a program in the place of graphify. body is what follows the first line of the script.
func stub(t *testing.T, body string) program {
	t.Helper()
	p := filepath.Join(t.TempDir(), "graphify")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return program(p)
}

// drawing is one of these files, with a new folder for the work.
func drawing(t *testing.T, files map[string]string) codemap.Drawing {
	t.Helper()
	dir := t.TempDir()
	d := codemap.Drawing{Source: filepath.Join(dir, "source"), Work: filepath.Join(dir, "work"), Map: filepath.Join(dir, "map"), Files: len(files), Anew: true}
	for name, body := range files {
		put(t, filepath.Join(d.Source, name), body)
	}
	return d
}

var main = map[string]string{"main.py": "a = 1\n"}

func TestHowItIsCalled(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	p := stub(t, "sleep 1 # its rank is set when it runs already\necho \"$@\" >> '"+log+"'\nnice >> '"+log+"'\ncat /proc/self/oom_score_adj >> '"+log+"'\n[ $1 = update ] || exit 0\n[ $GRAPHIFY_MAX_WORKERS -le 2 ] && cat \"$2/.git/HEAD\" >> '"+log+"'\n"+
		"mkdir -p graphify-out\necho '{}' > \"$GRAPHIFY_OUT/graph.json\"\n")
	d := drawing(t, main)
	if err := p.Draw(t.Context(), d); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(d.Map); string(b) != "{}\n" {
		t.Errorf("the map is %q, %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(d.Source, "graphify-out")); err == nil {
		t.Error("it ran in the folder of the code")
	}
	if _, err := p.Explain(t.Context(), "/g/map", "add()"); err != nil {
		t.Error(err)
	}
	if _, err := p.Path(t.Context(), "/g/map", "A", "B"); err != nil {
		t.Error(err)
	}
	usual, err := exec.Command("nice").Output()
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("update %s --no-cluster\n19\n1000\nref: refs/heads/main\nexplain add() --graph /g/map\n%s1000\npath A B --undirected --graph /g/map\n%[2]s1000\n", d.Source, usual)
	if b, _ := os.ReadFile(log); string(b) != want {
		t.Errorf("it was called so:\n%swant\n%s", b, want)
	}
}

func TestWhatWentWrong(t *testing.T) {
	if err := stub(t, "echo '[graphify watch] No code files found - nothing to rebuild.'\nexit 1\n").Draw(t.Context(), drawing(t, main)); !errors.Is(err, codemap.NoCode) {
		t.Errorf("without code: %v", err)
	}
	if err := stub(t, "echo boom >&2\nexit 1\n").Draw(t.Context(), drawing(t, main)); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("an error: %v", err)
	}
	if err := stub(t, "exit 0\n").Draw(t.Context(), drawing(t, main)); err == nil {
		t.Error("no map, and no error")
	}
	ctx, end := context.WithCancel(t.Context())
	end()
	if err := stub(t, "sleep 20\n").Draw(ctx, drawing(t, main)); !errors.Is(err, context.Canceled) {
		t.Errorf("Agenity ends: %v", err)
	}
	if _, err := program("no-such-program").Version(); err == nil {
		t.Error("a program that is not there has a version")
	}
}

// A name that several things have, or none, is no fault of the map, and graphify says what is like it. An agent that hears of an error
// asks no second time.
func TestAnAnswerThatNamesOthersIsAnAnswer(t *testing.T) {
	for code, answers := range map[string]bool{"0": true, "3": true, "4": true, "1": false, "2": false} {
		p := stub(t, "echo 'these are like it: a, b' >&2\nexit "+code+"\n")
		if says, err := p.Explain(t.Context(), "/g/map", "x"); (err == nil) != answers || answers && says != "these are like it: a, b\n" {
			t.Errorf("exit %s: %q, %v", code, says, err)
		}
	}
}

func TestHowFarItIs(t *testing.T) {
	var far []string
	d := drawing(t, main)
	d.Far = func(read, of int) { far = append(far, fmt.Sprint(read, "/", of)) }
	p := stub(t, "printf '  AST extraction: 800/7752 unca'\nsleep 0.3\necho 'ched files (10%) [2 workers]'\nseq 1 500\necho '  AST extraction: 7752/7752 uncached files (100%)'\necho '{}' > \"$GRAPHIFY_OUT/graph.json\"\n")
	if err := p.Draw(t.Context(), d); err != nil {
		t.Fatal(err)
	}
	if len(far) < 2 || far[0] != "800/7752" || far[len(far)-1] != "7752/7752" {
		t.Errorf("it is so far: %q", far)
	}
}

// graphify keeps what it has read of a file under what stands in it, and forgets nothing.
func TestWhatWasReadDoesNotGrowForEver(t *testing.T) {
	for entries, want := range map[int]string{102: "102\n", 103: "0\n"} { // twice the one file, and a hundred
		d := drawing(t, main)
		put(t, filepath.Join(d.Work, "graph.json"), "the one before")
		for i := range entries {
			put(t, filepath.Join(d.Work, "cache/ast", strconv.Itoa(i)), "")
		}
		p := stub(t, "[ -e \"$GRAPHIFY_OUT/graph.json\" ] && exit 1\nmkdir -p \"$GRAPHIFY_OUT/cache/ast\"\nls \"$GRAPHIFY_OUT/cache/ast\" | wc -l > \"$GRAPHIFY_OUT/graph.json\"\n")
		if err := p.Draw(t.Context(), d); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(d.Map); string(b) != want {
			t.Errorf("with %d it found %q, want %q", entries, b, want)
		}
	}
}

// real is the program itself. Where it is not installed there is nothing to test.
func real(t *testing.T) program {
	p := program("graphify")
	if _, err := p.Version(); err != nil {
		t.Skip("graphify is not on the PATH")
	}
	return p
}

type link struct{ Source, Target, Relation string }

func readMap(t *testing.T, at string) (nodes map[string]string, links map[link]int) {
	t.Helper()
	b, err := os.ReadFile(at)
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		Nodes []struct {
			ID, Label string
			File      string `json:"source_file"`
		}
		Links []link
	}
	if err := json.Unmarshal(b, &g); err != nil {
		t.Fatal(err)
	}
	nodes, links = map[string]string{}, map[link]int{}
	for _, n := range g.Nodes {
		if _, twice := nodes[n.ID]; twice {
			t.Errorf("%s is there twice", n.ID)
		}
		nodes[n.ID] = n.File
	}
	for _, l := range g.Links {
		links[l]++
	}
	return nodes, links
}

// A person who keeps their home in git, and lets it ignore everything else there, gets a map all the same. And a change leads to what is
// there then: nothing twice, and nothing of code that is gone.
func TestTheRealProgram(t *testing.T) {
	p := real(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	put(t, filepath.Join(home, ".git/HEAD"), "ref: refs/heads/main\n")
	put(t, filepath.Join(home, ".gitignore"), "*\n")
	files := map[string]string{
		"go.mod": "module example.org/m\n\ngo 1.26\n", "main.go": "package main\n\nimport \"example.org/m/pkg\"\n\nfunc main() { pkg.One(); pkg.Two() }\n",
		"pkg/one.go": "package pkg\n\nfunc One() { helper() }\n\nfunc helper() {}\n", "pkg/two.go": "package pkg\n\nfunc Two() { One() }\n", "pkg/gone.go": "package pkg\n\nfunc Gone() { One() }\n",
		"web/a.py": "from web.b import run\n\ndef start():\n    run()\n", "web/b.py": "def run():\n    pass\n",
	}
	at := filepath.Join(home, ".local/state/maps")
	draw := func(anew bool) (map[string]string, map[link]int) {
		t.Helper()
		d := drawing(t, files)
		d.Work, d.Map, d.Anew = filepath.Join(at, "work"), filepath.Join(at, "map"), anew
		_ = os.Remove(d.Map)
		if err := os.Rename(d.Source, filepath.Join(at, "source")); err != nil {
			t.Fatal(err)
		}
		d.Source = filepath.Join(at, "source")
		defer os.RemoveAll(d.Source)
		if err := p.Draw(t.Context(), d); err != nil {
			t.Fatal(err)
		}
		return readMap(t, d.Map)
	}
	has := func(nodes map[string]string, file string) bool {
		for id, f := range nodes {
			if strings.HasSuffix(f, file) || strings.Contains(id, file) {
				return true
			}
		}
		return false
	}
	if err := os.MkdirAll(at, 0o755); err != nil {
		t.Fatal(err)
	}
	if nodes, _ := draw(true); !has(nodes, "pkg/gone.go") || !has(nodes, "web/b.py") {
		t.Fatalf("the first map is %v", nodes)
	}
	files["pkg/two.go"] = "package pkg\n\nfunc Two() { fresh() }\n\nfunc fresh() {}\n"
	delete(files, "pkg/gone.go")
	nodes, links := draw(false)
	if has(nodes, "pkg/gone.go") || !has(nodes, "fresh") {
		t.Errorf("after a change the map is %v", nodes)
	}
	for l, n := range links {
		if n > 1 {
			t.Errorf("%v is there %d times", l, n)
		}
	}
	if says, err := p.Explain(t.Context(), filepath.Join(at, "map"), "fresh"); err != nil || strings.TrimSpace(says) == "" {
		t.Errorf("a question: %q, %v", says, err)
	}
	after, _ := draw(true)
	if fmt.Sprint(after) != fmt.Sprint(nodes) {
		t.Errorf("made anew it has %v, and after the change it had %v", after, nodes)
	}
}
