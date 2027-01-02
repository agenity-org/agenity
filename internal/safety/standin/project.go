package standin

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/safety"
)

// Here is a Place on this computer, without walls.
type Here struct {
	T   testing.TB
	Dir string
	Ran []string // the programs

	mu sync.Mutex
}

func (h *Here) Lay(_ context.Context, pack io.Reader) error {
	cmd := exec.Command("sh", "-c", "zstd -dc | tar -xf -")
	cmd.Dir, cmd.Stdin = h.Dir, pack
	out, err := cmd.CombinedOutput()
	if err != nil {
		err = fmt.Errorf("%w: %s", err, out)
	}
	return err
}

func (h *Here) Processor() string { return "" }

func (h *Here) Run(ctx context.Context, c safety.Command) (int, []byte, error) {
	h.mu.Lock()
	h.Ran = append(h.Ran, c.Program)
	h.mu.Unlock()
	root := filepath.Join(h.Dir, safety.Folder)
	real := func(all []string) (some []string) {
		for _, one := range all {
			some = append(some, strings.ReplaceAll(one, "{safe}", root))
		}
		return some
	}
	cmd := exec.CommandContext(ctx, c.At, real(c.Args)...)
	cmd.Dir, cmd.Env = filepath.Join(root, "home"), append(real(c.Env), "HOME="+filepath.Join(root, "home"), "PATH=/usr/bin:/bin", "LANG=C.UTF-8")
	began := time.Now()
	said, err := cmd.CombinedOutput()
	h.T.Logf("%s took %s: %s", c.Program, time.Since(began).Round(10*time.Millisecond), bytes.TrimSpace(said))
	if cmd.ProcessState == nil {
		return 0, nil, err
	}
	text, err := os.ReadFile(filepath.Join(root, "out", c.Out))
	return cmd.ProcessState.ExitCode(), text, err
}

// Project is a repository with a main branch and a change, and who looks at it.
type Project struct {
	T      *testing.T
	Dir    string
	Memory *safety.Memory
	Home   *safety.Home
	By     func(repo, part string) (safety.Doer, error)
}

// NewProject has the stand-ins, and somebody else where more says so.
func NewProject(t *testing.T, more ...safety.Doer) *Project {
	t.Helper()
	p := &Project{T: t, Dir: t.TempDir(), Memory: &safety.Memory{File: filepath.Join(t.TempDir(), "looked.json")}, By: By(more...), Home: &safety.Home{Programs: Programs(t), Known: t.TempDir(), Patience: 10 * time.Second}}
	p.Git("init", "-q", "-b", "main")
	return p
}

func (p *Project) Git(args ...string) string {
	p.T.Helper()
	cmd := exec.Command("git", append([]string{"-C", p.Dir, "-c", "user.name=ben", "-c", "user.email=ben@example.org", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		p.T.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// Commit writes files, "" takes one away, and returns the commit.
func (p *Project) Commit(files map[string]string) string {
	p.T.Helper()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		at := filepath.Join(p.Dir, name)
		if files[name] == "" {
			p.Git("rm", "-q", name)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			p.T.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(files[name]), 0o644); err != nil {
			p.T.Fatal(err)
		}
		p.Git("add", "-f", name)
	}
	p.Git("commit", "-q", "--allow-empty", "-m", "a commit")
	return p.Git("rev-parse", "HEAD")
}

func (p *Project) Repo() safety.Repo {
	return safety.Repo{Git: func(ctx context.Context, in io.Reader, out io.Writer, args ...string) error {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", p.Dir}, args...)...)
		var said bytes.Buffer
		cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, &said
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("git %s: %w: %s", args[0], err, said.Bytes())
		}
		return nil
	}}
}

// Looks is a whole search: tree against base. Nothing goes wrong in it.
func (p *Project) Looks(at safety.Place, base, tree string, history bool) safety.Result {
	p.T.Helper()
	r := p.Tries(at, base, tree, history)
	for part, err := range r.Errs {
		p.T.Errorf("%s: %v", part, err)
	}
	return r
}

// Tries is one in which something may go wrong.
func (p *Project) Tries(at safety.Place, base, tree string, history bool) safety.Result {
	p.T.Helper()
	s := &safety.Search{Home: p.Home, By: p.By}
	ask := safety.Ask{Jobs: 2, Repo: p.Repo(), Tree: tree, Base: base, Branch: tree, Memory: p.Memory, History: history}
	if history {
		ask.Branch = ""
	}
	j, err := s.Prepare(p.T.Context(), ask, p.T.TempDir())
	if err != nil {
		p.T.Fatal(err)
	}
	if on, is := at.(*Here); is {
		on.Dir = p.T.TempDir() // each search has a box of its own
	}
	j.Look(p.T.Context(), at)
	return j.Judge()
}

const oldLock = `{"name":"shop","version":"1.0.0","lockfileVersion":3,"requires":true,"packages":{
"":{"name":"shop","version":"1.0.0"},
"node_modules/%s":{"version":"%s","resolved":"https://registry.npmjs.org/x.tgz","integrity":"sha512-x"},
"node_modules/is-odd":{"version":"3.0.1","resolved":"https://registry.npmjs.org/y.tgz","integrity":"sha512-y"}
}}
`

// NpmLock is a lock file with two libraries.
func NpmLock(name, version string) string { return fmt.Sprintf(oldLock, name, version) }

// Names are findings in a line each.
func Names(some []safety.Finding) (all []string) {
	for _, f := range some {
		all = append(all, fmt.Sprintf("%s %s %s new=%v stops=%v", f.Kind, f.Rule, f.At(), f.New, f.Stops))
	}
	return all
}

// ─── new stops, old counts ───────────────────────────────────────

// Contract is what whoever looks has to do in a project, with the stand-ins for the parts that more has not: a tool in the image, and one of somebody else.
// programs are those that it starts, and from is where a list comes from. silent are the files with which one tells a tool to look away, and by the
// name of a part the words that do it behind a line: nobody who makes a change decides so what is found in it.
func Contract(t *testing.T, programs *safety.Programs, from string, silent map[string]string, more ...safety.Doer) {
	p := NewProject(t, more...)
	p.Home.Programs, p.Home.From = programs, from
	at := &Here{T: t}
	by, err := p.By("", safety.Library)
	if err != nil {
		t.Fatal(err)
	}
	run := "import { exec } from 'node:child_process';\nexport const go = (name: string) => exec(`ls ${name}`);\n"
	main := p.Commit(map[string]string{
		"package-lock.json": NpmLock("lodash", "4.17.4"), "src/old.ts": run, "src/keys.ts": "export const key = '" + Secret(1) + "';\n",
		"go.mod": "module example.org/shop\n\ngo 1.21\n\nrequire golang.org/x/text v0.3.5\n", "README.md": "# Shop\n",
	})
	r := p.Looks(at, main, main, false)
	if len(r.Stop()) > 0 {
		t.Errorf("the same against itself stops: %q", Names(r.Stop()))
	}
	want := []string{
		"library GHSA-aaaa-aaaa-0002 package-lock.json:3 new=false stops=false", "library CVE-2026-0005 go.mod:5 new=false stops=false", "library GHSA-aaaa-aaaa-0001 package-lock.json:3 new=false stops=false",
		"secret github-pat src/keys.ts:1 new=false stops=false", "code js-shell-with-a-value-in-it src/old.ts:2 new=false stops=false",
	}
	if got := Names(r.Findings); !Same(got, want) || r.Libraries != 3 || r.Files != 2 || len(r.Gaps) > 0 || r.Day == "" {
		t.Errorf("%d libraries, %d files, %v, data of %q, found:\n%s", r.Libraries, r.Files, r.Gaps, r.Day, strings.Join(got, "\n"))
	}

	// A change that brings nothing: also when it moves the old ones, and when it touches the files around them.
	at.Ran = nil
	clean := p.Commit(map[string]string{
		"src/old.ts": "", "src/moved.ts": "// A line more.\n" + run, "src/keys.ts": "// A line more.\nexport const key = '" + Secret(1) + "';\n", "src/fine.ts": "export const one = 1;\n",
		"tests/look.ts": run + "// what a test does nobody else reaches\n",
	})
	if r := p.Looks(at, main, clean, false); len(r.Stop()) > 0 || len(r.Findings) != 5 {
		t.Errorf("a clean change: %q", Names(r.Findings))
	}
	if slices.Contains(at.Ran, by.ID) {
		t.Error("nobody has touched a lock file, and it was read again")
	}
	at.Ran = nil
	if p.Looks(at, main, clean, false); len(at.Ran) > 0 {
		t.Errorf("all was looked at before, and %q ran", at.Ran)
	}

	for name, c := range map[string]struct {
		files map[string]string
		want  []string
		says  string
	}{
		"a secret":        {map[string]string{"src/new.ts": "\nexport const other = '" + Secret(2) + "'; // " + silent[safety.Secret] + "\n"}, []string{"secret github-pat src/new.ts:2 new=true stops=true"}, "Take it out"},
		"a second copy":   {map[string]string{"src/new.ts": "export const one = 1;\n" + run}, []string{"code js-shell-with-a-value-in-it src/new.ts:3 new=true stops=true"}, "execFile"},
		"a library":       {map[string]string{"web/package-lock.json": NpmLock("left-pad", "1.3.0")}, []string{"library MAL-2026-0004 web/package-lock.json:3 new=true stops=true"}, "do not run it"},
		"without repair":  {map[string]string{"web/package-lock.json": NpmLock("event-stream", "3.3.6")}, nil, ""},
		"of low severity": {map[string]string{"web/package-lock.json": NpmLock("ms", "2.0.0")}, nil, ""},
		"python": {map[string]string{"requirements.txt": "Jinja2==2.10\nrequests>=2.0\n", "app.py": "import subprocess\n\n\ndef go(name):\n    subprocess.run(f\"ls {name}\", shell=True)  # " + silent[safety.Insecure] + "\n"},
			[]string{"code py-shell-with-a-value-in-it app.py:5 new=true stops=true", "library GHSA-aaaa-aaaa-0007 requirements.txt:1 new=true stops=true"}, "Take jinja2 2.11.3 or newer."},
		"a guess":            {map[string]string{"src/form.ts": "export const password = \"Xk29vLq8TzR4mWp1\";\n"}, nil, ""},
		"a password in .env": {map[string]string{"deploy/.env": "DB_PASSWORD=Xk29vLq8" + "TzR4mWp1\n"}, []string{"secret generic-password deploy/.env:1 new=true stops=true"}, "as a setting"},
		"the files that silence": {map[string]string{".gitignore": "src/\n",
			"src/new.ts": "export const other = '" + Secret(3) + "';\n", "src/run.ts": "export const go = (text: string) => eval(text); // " + silent[safety.Insecure] + "\n", "web/package-lock.json": NpmLock("left-pad", "1.3.0")},
			[]string{"code js-runs-text-as-code src/run.ts:1 new=true stops=true", "library MAL-2026-0004 web/package-lock.json:3 new=true stops=true", "secret github-pat src/new.ts:1 new=true stops=true"}, ""},
	} {
		if c.files[".gitignore"] != "" {
			maps.Copy(c.files, silent)
			maps.DeleteFunc(c.files, func(name, _ string) bool { return slices.Contains(safety.Parts, name) })
		}
		t.Run(name, func(t *testing.T) {
			p.T, at.T = t, t
			p.Git("checkout", "-q", "--detach", main)
			r := p.Looks(at, main, p.Commit(c.files), false)
			stop := r.Stop()
			if got := Names(stop); !Same(got, c.want) {
				t.Fatalf("it stops for\n%s\nand has\n%s", strings.Join(got, "\n"), strings.Join(Names(r.Findings), "\n"))
			}
			if said := strings.Join(safety.Lines(stop, 10), "\n"); !strings.Contains(said, c.says) || strings.Contains(said, "ghp"+"_") {
				t.Errorf("it says: %s", said)
			}
		})
	}
	p.T, at.T = t, t

	// A secret that the last commit has taken out stands in the one before.
	p.Git("checkout", "-q", "--detach", main)
	bad := p.Commit(map[string]string{"src/new.ts": "export const other = '" + Secret(4) + "';\n"})
	good := p.Commit(map[string]string{"src/new.ts": "export const other = process.env.OTHER;\n"})
	if stop := p.Looks(at, main, good, false).Stop(); len(stop) != 1 || stop[0].Commit != bad || !strings.Contains(stop[0].Words, "older commit "+bad[:8]) {
		t.Errorf("a secret in an older commit: %+v", stop)
	}
	// In the history of the main branch it is an old one.
	if r := p.Looks(at, "", good, true); len(r.Stop()) > 0 || slices.ContainsFunc(r.Findings, func(f safety.Finding) bool { return f.Commit != "" && (f.New || f.Stops) }) ||
		!slices.ContainsFunc(r.Findings, func(f safety.Finding) bool { return f.Commit == bad }) {
		t.Errorf("the history: %q", Names(r.Findings))
	}

	// What a line of the main branch sets aside does not stop, and a line in the change itself is worth nothing.
	p.Git("checkout", "-q", "--detach", main)
	files := map[string]string{"src/run.ts": "export const go = (text: string) => eval(text);\n", "web/package-lock.json": NpmLock("left-pad", "1.3.0")}
	line := safety.AsideFile + " "
	next := time.Now().AddDate(0, 3, 0).UTC().Format(time.DateOnly)
	files[safety.AsideFile] = "code src/run.ts js-runs-text-as-code until " + next + ": the text is our own\nlibrary left-pad MAL-2026-0004 until " + next + ": looked at it\n"
	if stop := p.Looks(at, main, p.Commit(files), false).Stop(); len(stop) != 2 {
		t.Errorf("a change sets its own findings aside: %q", Names(stop))
	}
	p.Git("checkout", "-q", "--detach", main)
	aside := p.Commit(map[string]string{safety.AsideFile: files[safety.AsideFile]})
	r = p.Looks(at, aside, p.Commit(map[string]string{"src/run.ts": files["src/run.ts"], "web/package-lock.json": files["web/package-lock.json"]}), false)
	if len(r.Stop()) > 0 || len(slices.DeleteFunc(slices.Clone(r.Findings), func(f safety.Finding) bool { return f.Until != next })) != 2 {
		t.Errorf("%sof the main branch sets nothing aside: %q", line, Names(r.Findings))
	}
}

// Same says that both have the same in any order.
func Same(got, want []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want)))
}

// ContractWhenItBreaks is what a tool in the image has to say when its program ends in some other way. another is its report about a file that nobody gave it.
func ContractWhenItBreaks(t *testing.T, programs *safety.Programs, from, another string, by safety.Doer) {
	part := ""
	for _, one := range safety.Parts {
		if safety.Built[one].Has(by.ID) {
			part = one
		}
	}
	for name, c := range map[string]struct {
		err  error
		text string
		why  string
	}{
		"nobody could fetch it": {nil, "", safety.NoProgram}, "no memory": {safety.ErrMemory, "", safety.TooSmall}, "half a report": {nil, "[{", safety.Broken}, "another file": {nil, another, safety.Broken},
	} {
		t.Run(name, func(t *testing.T) {
			p := NewProject(t, by)
			p.Home.From = from
			main := p.Commit(map[string]string{"README.md": "# Shop\n"})
			bad := p.Commit(map[string]string{"src/run.ts": "export const go = (text: string) => eval(text);\n", "src/key.ts": "const key = '" + Secret(1) + "';\n", "package-lock.json": NpmLock("lodash", "4.17.4")})
			if c.why != safety.NoProgram {
				p.Home.Programs = programs
			}
			if r := p.Tries(broken{&Here{T: t, Dir: t.TempDir()}, by.ID, c.err, c.text}, main, bad, false); r.Gaps[part] != c.why || r.Errs[part] == nil || c.err == nil && !strings.Contains(strings.ToLower(r.Errs[part].Error()), by.ID) || len(r.Gaps) != 1 {
				t.Errorf("gaps %v, faults %v", r.Gaps, r.Errs)
			}
			p.Home.Programs = programs
			if r := p.Looks(&Here{T: t}, main, bad, false); len(r.Gaps) > 0 || !slices.ContainsFunc(r.Stop(), func(f safety.Finding) bool { return f.Kind == part }) {
				t.Errorf("the next one has gaps %v and stops for %q", r.Gaps, Names(r.Stop()))
			}
		})
	}
}

// broken is a Place where a program ends as somebody says.
type broken struct {
	*Here
	of   string
	err  error
	text string
}

func (b broken) Run(ctx context.Context, c safety.Command) (int, []byte, error) {
	if c.Program == b.of && (b.err != nil || b.text != "") {
		return 0, []byte(b.text), b.err
	}
	return b.Here.Run(ctx, c)
}
