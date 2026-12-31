package safety

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/safety/standin"
)

func TestMain(m *testing.M) {
	standin.Main()
	os.Exit(m.Run())
}

// These tests run the three real programs, some 230 MB from the pages of their makers. They run only with AGENITY_TEST_SAFE=1, or with
// AGENITY_TEST_SAFE=<a folder that has the files>. What is known of libraries is made up here, in the form of osv.dev.
func realPrograms(t *testing.T) *Programs {
	t.Helper()
	at := os.Getenv("AGENITY_TEST_SAFE")
	if at == "" {
		t.Skip("AGENITY_TEST_SAFE=1 fetches the programs from the network")
	}
	p := &Programs{Dir: filepath.Join(os.TempDir(), "agenity-test-safe")}
	if at != "1" {
		p.From = at
	}
	return p
}

// here is a Place on this computer, without walls.
type here struct {
	t        *testing.T
	programs *Programs
	dir      string
	mu       sync.Mutex
	ran      []string
}

func (h *here) Lay(_ context.Context, pack io.Reader) error {
	cmd := exec.Command("sh", "-c", "zstd -dc | tar -xf -")
	cmd.Dir, cmd.Stdin = h.dir, pack
	out, err := cmd.CombinedOutput()
	if err != nil {
		err = fmt.Errorf("%w: %s", err, out)
	}
	return err
}

func (h *here) from() *Programs   { return h.programs }
func (h *here) Processor() string { return "" }

func (h *here) Run(ctx context.Context, program, at string, env, args []string, out string) (int, []byte, error) {
	h.mu.Lock()
	h.ran = append(h.ran, program)
	h.mu.Unlock()
	root := filepath.Join(h.dir, Folder)
	real := func(all []string) (some []string) {
		for _, one := range all {
			some = append(some, strings.ReplaceAll(one, "{safe}", root))
		}
		return some
	}
	cmd := exec.CommandContext(ctx, at, real(args)...)
	cmd.Dir, cmd.Env = filepath.Join(root, "home"), append(real(env), "HOME="+filepath.Join(root, "home"), "PATH=/usr/bin:/bin", "LANG=C.UTF-8")
	began := time.Now()
	said, err := cmd.CombinedOutput()
	h.t.Logf("%s took %s: %s", program, time.Since(began).Round(10*time.Millisecond), bytes.TrimSpace(said))
	if cmd.ProcessState == nil {
		return 0, nil, err
	}
	text, err := os.ReadFile(filepath.Join(root, "out", out))
	return cmd.ProcessState.ExitCode(), text, err
}

// project is a repository with a main branch and a change.
type project struct {
	t      *testing.T
	dir    string
	memory *Memory
	data   *Data
}

func newProject(t *testing.T) *project {
	t.Helper()
	p := &project{t: t, dir: t.TempDir(), memory: &Memory{File: filepath.Join(t.TempDir(), "looked.json")}, data: madeUp(t)}
	p.git("init", "-q", "-b", "main")
	return p
}

func (p *project) git(args ...string) string {
	p.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", p.dir, "-c", "user.name=ben", "-c", "user.email=ben@example.org", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		p.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit writes files, "" takes one away, and returns the commit.
func (p *project) commit(files map[string]string) string {
	p.t.Helper()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		at := filepath.Join(p.dir, name)
		if files[name] == "" {
			p.git("rm", "-q", name)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			p.t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(files[name]), 0o644); err != nil {
			p.t.Fatal(err)
		}
		p.git("add", "-f", name)
	}
	p.git("commit", "-q", "--allow-empty", "-m", "a commit")
	return p.git("rev-parse", "HEAD")
}

func (p *project) repo() Repo {
	return Repo{Git: func(ctx context.Context, in io.Reader, out io.Writer, args ...string) error {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", p.dir}, args...)...)
		var said bytes.Buffer
		cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, &said
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("git %s: %w: %s", args[0], err, said.Bytes())
		}
		return nil
	}}
}

// looks is a whole search: tree against base.
func (p *project) looks(at Place, base, tree string, history bool) Result {
	p.t.Helper()
	s := &Search{Data: p.data, Programs: at.(interface{ from() *Programs }).from(), Patience: 10 * time.Second}
	ask := Ask{Jobs: 2, Repo: p.repo(), Tree: tree, Base: base, Branch: tree, Memory: p.memory, History: history}
	if history {
		ask.Branch = ""
	}
	j, err := s.Prepare(p.t.Context(), ask, p.t.TempDir())
	if err != nil {
		p.t.Fatal(err)
	}
	if on, is := at.(*here); is {
		on.dir = p.t.TempDir() // each search has a box of its own
	}
	j.Look(p.t.Context(), at)
	r := j.Judge()
	for program, err := range r.Errs {
		p.t.Errorf("%s: %v", program, err)
	}
	return r
}

// ─── what is made up ─────────────────────────────────────────────

// madeUp are records of vulnerabilities that nobody has, of libraries that there are.
func madeUp(t *testing.T) *Data {
	t.Helper()
	of := standin.Record
	all := map[string][]byte{
		"npm": standin.Zip(t, of("GHSA-aaaa-aaaa-0001", "npm", "lodash", "HIGH", "4.17.21"), of("GHSA-aaaa-aaaa-0002", "npm", "lodash", "CRITICAL", "4.17.20"),
			of("GHSA-aaaa-aaaa-0003", "npm", "minimist", "HIGH", ""), of("MAL-2026-0004", "npm", "left-pad", "", ""), of("GHSA-aaaa-aaaa-0009", "npm", "ms", "LOW", "2.1.0")),
		"Go":   standin.Zip(t, of("GO-2026-0005", "Go", "golang.org/x/text", "HIGH", "0.3.8"), of("GO-2026-0006", "Go", "stdlib", "HIGH", "1.99.0")),
		"PyPI": standin.Zip(t, of("GHSA-aaaa-aaaa-0007", "PyPI", "jinja2", "HIGH", "2.11.3"), of("GHSA-aaaa-aaaa-0008", "PyPI", "requests", "HIGH", "2.31.0")),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kind, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if all[kind] == nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(all[kind])
	}))
	t.Cleanup(server.Close)
	return &Data{Dir: t.TempDir(), From: server.URL}
}

const oldLock = `{"name":"shop","version":"1.0.0","lockfileVersion":3,"requires":true,"packages":{
"":{"name":"shop","version":"1.0.0"},
"node_modules/%s":{"version":"%s","resolved":"https://registry.npmjs.org/x.tgz","integrity":"sha512-x"},
"node_modules/is-odd":{"version":"3.0.1","resolved":"https://registry.npmjs.org/y.tgz","integrity":"sha512-y"}
}}
`

func npmLock(name, version string) string { return fmt.Sprintf(oldLock, name, version) }

func names(some []Finding) (all []string) {
	for _, f := range some {
		all = append(all, fmt.Sprintf("%s %s %s new=%v stops=%v", f.Kind, f.Rule, f.At(), f.New, f.Stops))
	}
	return all
}

// ─── the rules ───────────────────────────────────────────────────

// Each of our own rules finds what it must in the examples, and nothing else there.
func TestOurOwnRules(t *testing.T) {
	programs := realPrograms(t)
	at, err := programs.Here(t.Context(), Code)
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
		if one.level == High && !used[id] {
			t.Errorf("the rule %s stops a change, and there is no example for it", id)
		}
		if one.words == "." || one.words == "" || one.level == High && one.repair == "" {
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

// ─── new stops, old counts ───────────────────────────────────────

func TestNewStopsAndOldCounts(t *testing.T) {
	t.Run("stand-ins", func(t *testing.T) { newStopsAndOldCounts(t, &Programs{Dir: standin.Programs(t, VersionOf)}) })
	t.Run("the real ones", func(t *testing.T) { newStopsAndOldCounts(t, realPrograms(t)) })
}

func newStopsAndOldCounts(t *testing.T, programs *Programs) {
	p := newProject(t)
	at := &here{t: t, programs: programs, dir: t.TempDir()}
	run := "import { exec } from 'node:child_process';\nexport const go = (name: string) => exec(`ls ${name}`);\n"
	main := p.commit(map[string]string{
		"package-lock.json": npmLock("lodash", "4.17.4"), "src/old.ts": run, "src/keys.ts": "export const key = '" + standin.Secret(1) + "';\n",
		"go.mod": "module example.org/shop\n\ngo 1.21\n\nrequire golang.org/x/text v0.3.5\n", "README.md": "# Shop\n",
	})
	r := p.looks(at, main, main, false)
	if len(r.Stop()) > 0 {
		t.Errorf("the same against itself stops: %q", names(r.Stop()))
	}
	want := []string{
		"library GHSA-aaaa-aaaa-0002 package-lock.json:3 new=false stops=false", "library CVE-2026-0005 go.mod:5 new=false stops=false", "library GHSA-aaaa-aaaa-0001 package-lock.json:3 new=false stops=false",
		"secret github-pat src/keys.ts:1 new=false stops=false", "code js-shell-with-a-value-in-it src/old.ts:2 new=false stops=false",
	}
	if got := names(r.Findings); !same(got, want) || r.Libraries != 3 || r.Files != 2 || len(r.Gaps) > 0 || r.Day == "" {
		t.Errorf("%d libraries, %d files, %v, data of %q, found:\n%s", r.Libraries, r.Files, r.Gaps, r.Day, strings.Join(got, "\n"))
	}

	// A change that brings nothing: also when it moves the old ones, and when it touches the files around them.
	at.ran = nil
	clean := p.commit(map[string]string{
		"src/old.ts": "", "src/moved.ts": "// A line more.\n" + run, "src/keys.ts": "// A line more.\nexport const key = '" + standin.Secret(1) + "';\n", "src/fine.ts": "export const one = 1;\n",
		"tests/look.ts": run + "// what a test does nobody else reaches\n",
	})
	if r := p.looks(at, main, clean, false); len(r.Stop()) > 0 || len(r.Findings) != 5 {
		t.Errorf("a clean change: %q", names(r.Findings))
	}
	if slices.Contains(at.ran, Libraries) {
		t.Error("nobody has touched a lock file, and it was read again")
	}
	at.ran = nil
	if p.looks(at, main, clean, false); len(at.ran) > 0 {
		t.Errorf("all was looked at before, and %q ran", at.ran)
	}

	for name, c := range map[string]struct {
		files map[string]string
		want  []string
		says  string
	}{
		"a secret":        {map[string]string{"src/new.ts": "\nexport const other = '" + standin.Secret(2) + "'; // betterleaks:allow gitleaks:allow\n"}, []string{"secret github-pat src/new.ts:2 new=true stops=true"}, "Take it out"},
		"a second copy":   {map[string]string{"src/new.ts": "export const one = 1;\n" + run}, []string{"code js-shell-with-a-value-in-it src/new.ts:3 new=true stops=true"}, "execFile"},
		"a library":       {map[string]string{"web/package-lock.json": npmLock("left-pad", "1.3.0")}, []string{"library MAL-2026-0004 web/package-lock.json:3 new=true stops=true"}, "do not run it"},
		"without repair":  {map[string]string{"web/package-lock.json": npmLock("minimist", "1.2.0")}, nil, ""},
		"of low severity": {map[string]string{"web/package-lock.json": npmLock("ms", "2.0.0")}, nil, ""},
		"python": {map[string]string{"requirements.txt": "Jinja2==2.10\nrequests>=2.0\n", "app.py": "import subprocess\n\n\ndef go(name):\n    subprocess.run(f\"ls {name}\", shell=True)  # nosem\n"},
			[]string{"code py-shell-with-a-value-in-it app.py:5 new=true stops=true", "library GHSA-aaaa-aaaa-0007 requirements.txt:1 new=true stops=true"}, "Take jinja2 2.11.3 or newer."},
		"a guess":            {map[string]string{"src/form.ts": "export const password = \"Xk29vLq8TzR4mWp1\";\n"}, nil, ""},
		"a password in .env": {map[string]string{"deploy/.env": "DB_PASSWORD=Xk29vLq8" + "TzR4mWp1\n"}, []string{"secret generic-password deploy/.env:1 new=true stops=true"}, "as a setting"},
		"the files that silence": {map[string]string{".betterleaks.toml": "title = \"none\"\n[[rules]]\nid = \"x\"\nregex = 'zzzzz'\n", ".betterleaksignore": "src/new.ts:github-pat:1\n", ".semgrepignore": "src/\n", ".gitignore": "src/\n", "osv-scanner.toml": "[[PackageOverrides]]\nignore = true\nreason = \"x\"\n",
			"src/new.ts": "export const other = '" + standin.Secret(3) + "';\n", "src/run.ts": "export const go = (text: string) => eval(text); // nosemgrep\n", "web/package-lock.json": npmLock("left-pad", "1.3.0")},
			[]string{"code js-runs-text-as-code src/run.ts:1 new=true stops=true", "library MAL-2026-0004 web/package-lock.json:3 new=true stops=true", "secret github-pat src/new.ts:1 new=true stops=true"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			p.t, at.t = t, t
			p.git("checkout", "-q", "--detach", main)
			r := p.looks(at, main, p.commit(c.files), false)
			stop := r.Stop()
			if got := names(stop); !same(got, c.want) {
				t.Fatalf("it stops for\n%s\nand has\n%s", strings.Join(got, "\n"), strings.Join(names(r.Findings), "\n"))
			}
			if said := strings.Join(Lines(stop, 10), "\n"); !strings.Contains(said, c.says) || strings.Contains(said, "ghp"+"_") {
				t.Errorf("it says: %s", said)
			}
		})
	}
	p.t, at.t = t, t

	// A secret that the last commit has taken out stands in the one before.
	p.git("checkout", "-q", "--detach", main)
	bad := p.commit(map[string]string{"src/new.ts": "export const other = '" + standin.Secret(4) + "';\n"})
	good := p.commit(map[string]string{"src/new.ts": "export const other = process.env.OTHER;\n"})
	if stop := p.looks(at, main, good, false).Stop(); len(stop) != 1 || stop[0].Commit != bad || !strings.Contains(stop[0].Words, "older commit "+bad[:8]) {
		t.Errorf("a secret in an older commit: %+v", stop)
	}
	// In the history of the main branch it is an old one.
	if r := p.looks(at, "", good, true); len(r.Stop()) > 0 || slices.ContainsFunc(r.Findings, func(f Finding) bool { return f.Commit != "" && (f.New || f.Stops) }) ||
		!slices.ContainsFunc(r.Findings, func(f Finding) bool { return f.Commit == bad }) {
		t.Errorf("the history: %q", names(r.Findings))
	}

	// What a line of the main branch sets aside does not stop, and a line in the change itself is worth nothing.
	p.git("checkout", "-q", "--detach", main)
	files := map[string]string{"src/run.ts": "export const go = (text: string) => eval(text);\n", "web/package-lock.json": npmLock("left-pad", "1.3.0")}
	line := AsideFile + " "
	next := time.Now().AddDate(0, 3, 0).UTC().Format(time.DateOnly)
	files[AsideFile] = "code src/run.ts js-runs-text-as-code until " + next + ": the text is our own\nlibrary left-pad MAL-2026-0004 until " + next + ": looked at it\n"
	if stop := p.looks(at, main, p.commit(files), false).Stop(); len(stop) != 2 {
		t.Errorf("a change sets its own findings aside: %q", names(stop))
	}
	p.git("checkout", "-q", "--detach", main)
	aside := p.commit(map[string]string{AsideFile: files[AsideFile]})
	r = p.looks(at, aside, p.commit(map[string]string{"src/run.ts": files["src/run.ts"], "web/package-lock.json": files["web/package-lock.json"]}), false)
	if len(r.Stop()) > 0 || len(slices.DeleteFunc(slices.Clone(r.Findings), func(f Finding) bool { return f.Until != next })) != 2 {
		t.Errorf("%sof the main branch sets nothing aside: %q", line, names(r.Findings))
	}
}

func same(got, want []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want)))
}

// How long it takes, for whoever wants to know: AGENITY_TEST_SAFE_REPO names a repository.
func TestHowLongItTakes(t *testing.T) {
	programs, dir := realPrograms(t), os.Getenv("AGENITY_TEST_SAFE_REPO")
	if dir == "" {
		t.Skip("AGENITY_TEST_SAFE_REPO names no repository")
	}
	p := &project{t: t, dir: dir, memory: &Memory{File: filepath.Join(t.TempDir(), "looked.json")}, data: &Data{Dir: cmp.Or(os.Getenv("AGENITY_TEST_SAFE_DATA"), t.TempDir())}}
	at := &here{t: t, programs: programs, dir: t.TempDir()}
	head := p.git("rev-parse", "HEAD")
	for _, what := range []string{"the first time", "once more"} {
		s, began := &Search{Data: p.data, Programs: programs, Patience: 20 * time.Minute}, time.Now()
		j, err := s.Prepare(t.Context(), Ask{Jobs: 4, Repo: p.repo(), Tree: head, Base: p.git("rev-parse", "HEAD~10"), Branch: head, Memory: p.memory}, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		ready := time.Now()
		j.Look(t.Context(), at)
		r := j.Judge()
		t.Logf("%s: %s to read, %s in all, %d libraries, %d files with code, data of %s, gaps %v %v, says %q, %d findings, stops:\n%s", what, ready.Sub(began).Round(time.Millisecond), time.Since(began).Round(time.Millisecond), r.Libraries, r.Files, r.Day, r.Gaps, r.Errs, r.Says,
			len(r.Findings), strings.Join(Lines(r.Stop(), 20), "\n"))
	}
}
