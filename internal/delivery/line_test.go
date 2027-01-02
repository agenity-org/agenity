package delivery

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/forge/forgetest"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
)

func folder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	put(t, dir, files)
	return dir
}

func put(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		at := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func read(t *testing.T, parts ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// taskOf is the text of one command in a mise.toml.
func taskOf(text, name string) string {
	if strings.Contains(name, ":") {
		name = `"` + name + `"`
	}
	_, task, _ := strings.Cut(text, "[tasks."+name+"]")
	task, _, _ = strings.Cut(task, "\n[")
	return task
}

func TestANewProjectGetsSevenCommands(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	for _, stack := range Stacks(allKits) {
		dir := folder(t, map[string]string{"README.md": "# mine\n"})
		w, err := WriteLine(dir, Wanted{Stack: stack})
		if err != nil {
			t.Fatal(err)
		}
		text := read(t, dir, "mise.toml")
		for _, name := range Names {
			if !toRun.Has(text, name) {
				t.Errorf("%s: no %s in\n%s", stack, name, text)
			}
		}
		for _, name := range []string{"walk", "deploy", "undo"} {
			if task := taskOf(text, name); !strings.Contains(task, "exit 78") {
				t.Errorf("%s: %s does not say that there is none:\n%s", stack, name, task)
			}
		}
		for _, name := range []string{"setup", "check", "check:fast"} {
			if task := taskOf(text, name); task == "" || strings.Contains(task, "exit 78") {
				t.Errorf("%s: there is no %s:\n%s", stack, name, text)
			}
		}
		for _, name := range []string{"mise.lock", ".github/workflows/agenity.yml", ".gitignore"} {
			if !slices.Contains(w.Files, name) || read(t, dir, name) == "" {
				t.Errorf("%s: no %s, only %v", stack, name, w.Files)
			}
		}
		if got := read(t, dir, "README.md"); got != "# mine\n" {
			t.Errorf("%s: the README was changed: %q", stack, got)
		}
		again, err := WriteLine(dir, Wanted{})
		if err != nil || len(again.Files) != 0 {
			t.Errorf("%s: the second time it wrote %v, %v", stack, again.Files, err)
		}
	}
	if _, err := WriteLine(folder(t, nil), Wanted{}); err == nil || !strings.Contains(err.Error(), "web") {
		t.Errorf("an empty folder without a stack: %v", err)
	}
	if _, err := WriteLine(folder(t, nil), Wanted{Stack: "cobol"}); err == nil {
		t.Error("cobol was taken")
	}
}

// Nobody is asked to name another language, and nothing is written.
func TestTheLanguageOfAProjectIsSwitchedOff(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "go", "python")
	on := []*kits.Kit{{Part: kits.Starts, Starts: allKits.Starts}}
	for _, one := range allKits.Kits {
		if one.Part != "go" {
			on = append(on, one)
		}
	}
	for file, want := range map[string]string{"go.mod": "the language of this project, go, is switched off for it", "README.md": "Name it: "} {
		dir := folder(t, map[string]string{file: "module example.org/shop\n"})
		if w, err := WriteLine(dir, Wanted{Kits: kits.Of(on...)}); err == nil || !strings.Contains(err.Error(), want) || len(w.Files) > 0 {
			t.Errorf("with %s: %v, %v", file, w.Files, err)
		}
	}
}

func TestTheCommandsCallWhatTheProjectHas(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "web", "go", "python")
	for name, c := range map[string]struct {
		files map[string]string
		want  map[string][]string // of a command, what has to stand in it in this order
		not   map[string]string
	}{
		"just": {
			map[string]string{"go.mod": "module x\n", "justfile": "set shell := [\"sh\"]\nversion := \"1\"\n\ncheck: lint test\n\tgo test\n\n@deploy target='x': build\n\techo\n\nbuild:\n\tgo build\n"},
			map[string][]string{"check": {`"just check"`}, "deploy": {`"just deploy"`}, "build": {`"just build"`}, "setup": {`"go mod download"`}, "undo": {"exit 78"}}, nil,
		},
		"make": {
			map[string]string{"pyproject.toml": "[project]\n", "Makefile": "CHECK := 1\ncheck := 2\n.PHONY: test lint\ntest: x\n\tpytest\nlint:\n\truff\n"},
			map[string][]string{"check": {`"make lint"`, `"make test"`}, "check:fast": {`"make lint"`}, "build": {"exit 78"}}, nil,
		},
		"npm": {
			map[string]string{"package.json": `{"scripts": {"test": "vitest run", "check": "tsc --noEmit", "e2e": "playwright test", "setup": "true"}}`, "package-lock.json": "{}"},
			map[string][]string{"check": {`"npm run check"`, `"npm run test"`}, "walk": {`"npm run e2e"`}, "setup": {"npm ci"}},
			map[string]string{"setup": "npm run setup"},
		},
		"npm init": {
			map[string]string{"package.json": `{"scripts": {"test": "echo \"Error: no test specified\" && exit 1"}}`},
			map[string][]string{"check": {"exit 78"}, "check:fast": {"exit 78"}}, map[string]string{"check": "npm run test"},
		},
		"requirements": {
			map[string]string{"requirements.txt": "pytest\nflask\n"},
			map[string][]string{"setup": {"uv venv", "uv pip install --quiet -r requirements.txt"}, "check": {"uv run --no-sync --no-project pytest -q"}}, nil,
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := folder(t, c.files)
			if _, err := WriteLine(dir, Wanted{}); err != nil {
				t.Fatal(err)
			}
			text := read(t, dir, "mise.toml")
			for command, parts := range c.want {
				task := taskOf(text, command)
				for _, p := range parts {
					before, after, found := strings.Cut(task, p)
					if !found {
						t.Errorf("%s has not %s after %q", command, p, before)
					}
					task = after
				}
			}
			for command, part := range c.not {
				if strings.Contains(taskOf(text, command), part) {
					t.Errorf("%s has %s", command, part)
				}
			}
			for file, was := range c.files {
				if read(t, dir, file) != was {
					t.Errorf("%s was changed", file)
				}
			}
			if just := strings.Contains(read(t, dir, "mise.lock"), "tools.just"); just != (name == "just") {
				t.Errorf("just in the lock file: %v", just)
			}
		})
	}
}

func TestTheVersionThatTheProjectNames(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "web", "go", "python")
	for name, c := range map[string]struct {
		stack, file, says, want string
		lock                    bool
	}{
		"another node":        {"web", ".nvmrc", "26\n", `node = "26"`, false},
		"an exact one":        {"web", ".node-version", "v22.21.1\n", `node = "22.21.1"`, false},
		"the usual one":       {"web", ".nvmrc", "24\n", `node = "24"`, true},
		"a word of nvm alone": {"web", ".nvmrc", "lts/*\n", `node = "24"`, true},
		"another python":      {"python", ".python-version", "3.12\n", `python = "3.12"`, false},
		"of another tool":     {"go", ".nvmrc", "26\n", `go = "1.27"`, true},
	} {
		dir := t.TempDir()
		put(t, dir, map[string]string{c.file: c.says})
		w, err := WriteLine(dir, Wanted{Stack: c.stack})
		if err != nil {
			t.Fatal(err)
		}
		_, noLock := os.Stat(filepath.Join(dir, toRun.Lock))
		if text := read(t, filepath.Join(dir, toRun.File)); !strings.Contains(text, "\n"+c.want+"\n") || c.lock != (noLock == nil) || c.lock == strings.Contains(strings.Join(w.Notes, " "), "agenity mise lock") {
			t.Errorf("%s: lock %v, %q\n%s", name, noLock == nil, w.Notes, text)
		}
	}
}

func TestWhatStandsInMiseTomlStays(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	const own = "[tools]\nnode = \"22\"\n\n[tasks]\nwalk = \"npm run walk\"\n\n[tasks.check]\nrun = \"make all\"\n"
	dir := folder(t, map[string]string{"mise.toml": own, "package.json": "{}", ".github/workflows/agenity.yml": "name: mine\n"})
	w, err := WriteLine(dir, Wanted{})
	if err != nil {
		t.Fatal(err)
	}
	text := read(t, dir, "mise.toml")
	if !strings.HasPrefix(text, own) {
		t.Errorf("what stood there was changed:\n%s", text)
	}
	if n := strings.Count(text, "[tasks.check]"); n != 1 {
		t.Errorf("check stands there %d times", n)
	}
	if strings.Contains(text, "[tasks.walk]") || !toRun.Has(text, "deploy") || strings.Count(text, "[tools]") != 1 {
		t.Errorf("it is now\n%s", text)
	}
	if slices.Contains(w.Files, "mise.lock") || len(w.Notes) != 2 {
		t.Errorf("the tools are not Agenity's, so no lock file of its own, and two notes: %v %q", w.Files, w.Notes)
	}
	if read(t, dir, ".github/workflows/agenity.yml") != "name: mine\n" {
		t.Error("the workflow was replaced")
	}
}

func TestOneWorkflowForEachServer(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	forgetest.Needs(t, "gitlab")
	hub, lab := folder(t, nil), folder(t, nil)
	if _, err := WriteLine(hub, Wanted{Stack: "go"}); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteLine(lab, Wanted{Stack: "go", Server: "gitlab"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(lab, ".github")); err == nil {
		t.Error("a GitLab got the file for GitHub")
	}
	for _, text := range []string{read(t, hub, ".github/workflows/agenity.yml"), read(t, lab, ".gitlab-ci.yml")} {
		for _, want := range []string{"mise run setup", "mise run check", "mise run walk || test $? -eq 78", "AGENITY_RUNNER", toRun.Version, sums()[0], sums()[1], "sha256sum -c"} {
			if !strings.Contains(text, want) {
				t.Errorf("%q is not in\n%s", want, text)
			}
		}
		if strings.Contains(text, "secrets.") {
			t.Error("a secret goes into the round")
		}
	}
	// Without the variable the job must not wait for a machine that nobody has, nor take one of GitHub's.
	if text := read(t, hub, ".github/workflows/agenity.yml"); !strings.Contains(text, "if: vars.AGENITY_RUNNER != ''") || strings.Contains(text, "runs-on: ubuntu") {
		t.Error("it runs without a runner of the person")
	}
}
