package opengrep

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/safety/standin"
)

func TestMain(m *testing.M) {
	standin.Main(map[string]func([]string) (int, error){program.Name: looks})
	os.Exit(m.Run())
}

// looks takes the arguments of the program, writes the same file and ends with the same numbers.
func looks(args []string) (int, error) {
	texts, err := standin.Texts(args[len(args)-1])
	if err != nil {
		return 0, err
	}
	for _, text := range texts {
		if bytes.Contains(text, []byte(standin.Breaks)) {
			return 2, nil
		}
	}
	found := []map[string]any{}
	for _, one := range standin.Answer(safety.Insecure, texts).Found {
		at := map[string]int{"line": one.Line}
		found = append(found, map[string]any{"check_id": one.Rule, "path": one.File, "start": at, "end": at}, map[string]any{"check_id": "a-rule-that-nobody-gave-it", "path": one.File, "start": at, "end": at})
	}
	return 0, standin.Writes(standin.Option(args, "--json-output")[0], map[string]any{"results": found, "errors": []any{}, "paths": map[string]any{}})
}

var mine = safety.Doer{ID: program.Name, Name: "Opengrep", Tool: tool{}}

// silent is how one tells it to look away.
var silent = map[string]string{".semgrepignore": "src/\n", safety.Insecure: "nosem nosemgrep"}

func TestItDoesWhatItMust(t *testing.T) {
	t.Run("a stand-in", func(t *testing.T) { standin.Contract(t, standin.Programs(t, program), "", silent, mine) })
	t.Run("the real one", func(t *testing.T) { standin.Contract(t, standin.Real(t, program), "", silent, mine) })
	standin.ContractWhenItBreaks(t, standin.Programs(t, program), "", `{"results":[{"path":"/x","check_id":"js-runs-text-as-code"}]}`, mine)
}

// Each of our own rules finds what it must in the examples, and nothing else there.
func TestOurOwnRules(t *testing.T) {
	at, err := standin.Real(t, program).Here(t.Context(), program)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	examples, _ := filepath.Abs("testdata/insecure")
	cmd := exec.Command(at, "scan", "--config", mustAbs(t, "rules/own"), "--json", "--json-output="+filepath.Join(dir, "out.json"), "--quiet", "--disable-nosem", "--no-git-ignore", "--no-rewrite-rule-ids",
		filepath.Join(examples, "go.go"), filepath.Join(examples, "web.ts"), filepath.Join(examples, "python.py"))
	cmd.Dir, cmd.Env = dir, []string{"HOME=" + dir, "PATH=/usr/bin:/bin"}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	text, err := os.ReadFile(filepath.Join(dir, "out.json"))
	if err != nil {
		t.Fatal(err)
	}
	var said struct {
		Results []struct {
			ID    string `json:"check_id"`
			Path  string
			Start struct{ Line int }
		}
		Errors []any
	}
	if err := json.Unmarshal(text, &said); err != nil || len(said.Errors) > 0 {
		t.Fatalf("%v %v", err, said.Errors)
	}
	found, used := map[string][]string{}, map[string]bool{}
	for _, one := range said.Results {
		at := fmt.Sprintf("%s:%d", filepath.Base(one.Path), one.Start.Line)
		if !slices.Contains(found[at], one.ID) {
			found[at] = append(found[at], one.ID)
		}
	}
	wants := regexp.MustCompile(`finds: (\S+)`)
	for _, name := range []string{"go.go", "web.ts", "python.py"} {
		text, err := os.ReadFile(filepath.Join(examples, name))
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for line := range strings.Lines(string(text)) {
			n++
			var want []string
			for _, m := range wants.FindAllStringSubmatch(line, -1) {
				want, used[m[1]] = append(want, m[1]), true
			}
			if at := fmt.Sprintf("%s:%d", name, n); !slices.Equal(found[at], want) {
				t.Errorf("%s wants %q and gets %q: %s", at, want, found[at], strings.TrimSpace(line))
			}
		}
	}
	for id, one := range rulesOf().rules {
		if one.level == safety.High && !used[id] {
			t.Errorf("the rule %s stops a change, and there is no example for it", id)
		}
		if one.words == "." || one.words == "" || one.level == safety.High && one.repair == "" {
			t.Errorf("%s says %q and %q", id, one.words, one.repair)
		}
	}
}

func mustAbs(t *testing.T, name string) string {
	t.Helper()
	at, err := filepath.Abs(name)
	if err != nil {
		t.Fatal(err)
	}
	return at
}
