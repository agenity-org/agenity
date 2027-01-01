package safety

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/safety/standin"
)

func TestReadsWhatIsSetAside(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	all, bad := readAside(`# why
secret  test/keys.ts  github-pat           until 2027-03-01: made up, and no server knows it
library "a b" GHSA-1 until 2026-12-31: its last day

code src/run.ts * until 2026-12-30: it is over
code src/run.ts x until 2028-01-02: too long
code src/run.ts x until 2027-02-30: no such day
code src/run.ts x until 2027-02-20:
secret keys.ts
`, now, nil)
	if want := []aside{{"secret", "test/keys.ts", "github-pat", "2027-03-01"}, {"library", "a b", "GHSA-1", "2026-12-31"}}; !slices.Equal(all, want) {
		t.Errorf("%+v", all)
	}
	for i, want := range []string{":5 held until", ":6 holds for more than 366 days", ":7: there is no day", ":8 says nothing", ":9 says nothing"} {
		if i >= len(bad) || !strings.Contains(bad[i], AsideFile+want) {
			t.Errorf("%q is not said: %q", want, bad)
		}
	}
	// The line that Agenity proposes is one that it can read.
	for _, f := range []Finding{{Kind: Secret, File: "a b.ts", Rule: "x"}, {Kind: Library, File: "go.mod", Library: "@a/b", Rule: "CVE-1"}} {
		if all, bad := readAside(f.AsideFor(now)+"why", now, nil); len(all) != 1 || len(bad) > 0 {
			t.Errorf("%q cannot be read: %q", f.AsideFor(now), bad)
		}
	}
}

func TestWhichVersionIsOlder(t *testing.T) {
	order := []string{"0.9", "1.0.0-rc.1", "1.0.0", "1.0.1", "1.2", "1.10.0", "v2.0.0"}
	for i, a := range order {
		for j, b := range order {
			if olderThan(a, b) != (i < j) {
				t.Errorf("%s older than %s: %v", a, b, olderThan(a, b))
			}
		}
	}
}

func TestOnlyAPinnedVersionSaysWhatIsThere(t *testing.T) {
	is := pinned(&lock{called: "requirements.txt", text: []byte("Flask_Login==1.0 ; python_version > '3'\nurllib3 >= 1.2\na==1.*,<2\nb[c]==2.0 \\\n  --hash=sha256:x\nd==3 # it is\n-r other.txt\ne")})
	for name, want := range map[string]bool{"flask-login": true, "urllib3": false, "a": false, "b": true, "d": true, "e": false} {
		if is[name] != want {
			t.Errorf("%s: %v", name, is[name])
		}
	}
	if pinned(&lock{called: "uv.lock"}) != nil {
		t.Error("a lock file has nothing but versions")
	}
}

func TestWhichFilesAreWhat(t *testing.T) {
	for name, want := range map[string]string{
		"a/package-lock.json": "npm", "node_modules/a/package-lock.json": "", "testdata/x/go.mod": "", "go.mod": "Go", "requirements-dev.txt": "PyPI", "requirements/base.txt": "PyPI", "notes.txt": "",
	} {
		if kind, _ := lockOf(name); kind != want {
			t.Errorf("%s: %q", name, kind)
		}
	}
	for name, want := range map[string]bool{"src/a.ts": true, "src/a.test.ts": false, "a_test.go": false, "tests/a.py": false, "vendor/a.go": false, "a.min.js": false, "a.d.ts": false, "a.md": false, "latest/a.py": true} {
		if isCode(name) != want {
			t.Errorf("%s: %v", name, isCode(name))
		}
	}
	for name, want := range map[string]bool{"deploy/.env": true, ".env.production": true, ".env.example": false, ".env.sample": false, "prod.tfvars": true, "a.ts": false} {
		if real(File{Path: name}, spot{Level: Low}) != want {
			t.Errorf("a guess in %s: %v", name, !want)
		}
	}
}

// A person reads one line for each library, and how many more there are.
func TestTheLinesForAnAgent(t *testing.T) {
	some := []Finding{
		{Kind: Library, Library: "a", Version: "1", File: "go.mod", Line: 3, Rule: "CVE-1", Words: "a 1 has one.", Fixed: "1.2", Repair: "Take a 1.2 or newer."},
		{Kind: Library, Library: "a", Version: "1", File: "go.mod", Line: 3, Rule: "CVE-2", Fixed: "1.10", Repair: "Take a 1.10 or newer."},
		{Kind: Secret, File: "b.ts", Line: 9, Words: "A secret stands here (x).", Repair: "Take it out."}, {Kind: Secret, File: "c.ts"}, {Kind: Secret, File: "d.ts"},
	}
	want := []string{"go.mod:3: a 1 has one. It has 1 more of this kind (CVE-2). Take a 1.10 or newer.", "b.ts:9: A secret stands here (x). Take it out.", "and 2 more"}
	if got := Lines(some, 2); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

// broken is a Place where a program ends as somebody says.
type broken struct {
	*here
	run  error
	text string
	of   string
}

func (b broken) Run(ctx context.Context, program, at string, env, args []string, out string) (int, []byte, error) {
	if program == b.of && (b.run != nil || b.text != "") {
		return 0, []byte(b.text), b.run
	}
	return b.here.Run(ctx, program, at, env, args, out)
}

// A program that has not looked says so, and the next search looks at the files again: none of them counts as clean.
func TestAProgramThatDidNotLookSaysSo(t *testing.T) {
	programs := &Programs{Dir: standin.Programs(t, VersionOf)}
	for _, program := range []string{Libraries, Leaks, Code} {
		for name, c := range map[string]struct {
			at  broken
			why string
		}{
			"nobody could fetch it": {broken{}, NoProgram},
			"no memory":             {broken{run: ErrMemory}, TooSmall},
			"half a report":         {broken{text: "[{"}, Broken},
			"another file":          {broken{text: map[string]string{Leaks: `[{"File":"/x"}]`, Code: `{"results":[{"path":"/x","check_id":"js-runs-text-as-code"}]}`, Libraries: `{"results":[{"source":{"path":"/x"}}]}`}[program]}, Broken},
		} {
			t.Run(program+" "+name, func(t *testing.T) {
				p := newProject(t)
				main := p.commit(map[string]string{"README.md": "# Shop\n"})
				bad := p.commit(map[string]string{"src/run.ts": "export const go = (text: string) => eval(text);\n", "src/key.ts": "const key = '" + standin.Secret(1) + "';\n", "package-lock.json": npmLock("lodash", "4.17.4")})
				at := c.at
				at.of, at.here = program, &here{t: t, programs: programs, dir: t.TempDir()}
				s := &Search{Data: p.data, Programs: programs}
				if c.why == NoProgram {
					s.Programs = &Programs{Dir: t.TempDir(), From: t.TempDir()}
					for _, one := range []string{Libraries, Leaks, Code} {
						if one != program {
							_ = os.Symlink(folderOf(programs, one), folderOf(s.Programs, one))
						}
					}
				}
				ask := Ask{Repo: p.repo(), Tree: bad, Base: main, Branch: bad, Memory: p.memory}
				j, err := s.Prepare(t.Context(), ask, t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				j.Look(t.Context(), at)
				if r := j.Judge(); r.Gaps[program] != c.why || r.Errs[program] == nil || len(r.Gaps) != 1 {
					t.Errorf("gaps %v, faults %v", r.Gaps, r.Errs)
				}
				at.here.dir = t.TempDir()
				if r := p.looks(at.here, main, bad, false); len(r.Gaps) > 0 || !slices.ContainsFunc(r.Stop(), func(f Finding) bool {
					return f.Kind == map[string]string{Libraries: Library, Leaks: Secret, Code: Insecure}[program]
				}) {
					t.Errorf("the next one has gaps %v and stops for %q", r.Gaps, names(r.Stop()))
				}
			})
		}
	}
}

// Without data nobody says that all is well, and data that are too old say so.
func TestWithoutDataNobodySaysAllIsWell(t *testing.T) {
	p := newProject(t)
	at := &here{t: t, programs: &Programs{Dir: standin.Programs(t, VersionOf)}, dir: t.TempDir()}
	main := p.commit(map[string]string{"package-lock.json": npmLock("lodash", "4.17.4")})
	there := p.data
	p.data = &Data{Dir: t.TempDir(), From: "http://127.0.0.1:1"}
	if r := p.looks(at, main, main, false); r.Gaps[Libraries] != NoData || len(r.Says) != 1 {
		t.Errorf("without data: %v, %q", r.Gaps, r.Says)
	}
	p.data = there
	p.looks(at, main, main, false)
	p.data = &Data{Dir: there.Dir, From: "http://127.0.0.1:1", Now: func() time.Time { return time.Now().Add(15 * 24 * time.Hour) }}
	if r := p.looks(at, main, main, false); r.Gaps[Libraries] != OldData || len(r.Findings) != 2 {
		t.Errorf("with old data: %v, %q", r.Gaps, names(r.Findings))
	}
	// A project without libraries and without code has no measurement of them, and nothing went wrong.
	none := p.commit(map[string]string{"package-lock.json": "", "README.md": "# Shop\n"})
	if r := p.looks(at, none, none, false); r.Gaps[Libraries] != Nothing || r.Gaps[Code] != Nothing || r.Gaps[Leaks] != "" {
		t.Errorf("with neither: %v", r.Gaps)
	}
}

// One lock file that nobody can read keeps the others from nothing.
func TestALockFileThatNobodyCanRead(t *testing.T) {
	p := newProject(t)
	at := &here{t: t, programs: &Programs{Dir: standin.Programs(t, VersionOf)}, dir: t.TempDir()}
	main := p.commit(map[string]string{"README.md": "# Shop\n"})
	bad := p.commit(map[string]string{"a/package-lock.json": "<<<<<<< HEAD\n", "b/package-lock.json": npmLock("lodash", "4.17.4")})
	if r := p.looks(at, main, bad, false); len(r.Stop()) != 2 || len(r.Says) != 1 || !strings.Contains(r.Says[0], "a/package-lock.json cannot be read") {
		t.Errorf("%q says %q", names(r.Findings), r.Says)
	}
}

// What was looked at is remembered in the next life of Agenity too, until a rule or a program is another.
func TestWhatWasLookedAtIsRemembered(t *testing.T) {
	at := filepath.Join(t.TempDir(), "looked.json")
	f, now := File{Path: "a.ts", Blob: "1"}, time.Now()
	m := &Memory{File: at}
	m.learns(f, Leaks, []spot{{Rule: "x", Line: 2}})
	if m.knows(f) {
		t.Error("nobody has looked for insecure code yet")
	}
	m.learns(f, Code, nil)
	m.keep(now)
	m = &Memory{File: at}
	if found, is := m.spots(f, Leaks); !is || len(found) != 1 || !m.knows(f) {
		t.Errorf("%v %v", found, is)
	}
	if m.knows(File{Path: "b.ts", Blob: "1"}) {
		t.Error("some rules look at the name of a file too")
	}
	text, err := os.ReadFile(at)
	if err != nil {
		t.Fatal(err)
	}
	if err := wholly(at, 0o600, func(to io.Writer) error {
		_, err := io.WriteString(to, strings.Replace(string(text), RulesVersion(), "older", 1))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	m = &Memory{File: at}
	if _, is := m.spots(f, Leaks); !is || m.knows(f) {
		t.Error("the rules for insecure code are others, and what they said counts still")
	}
	m.new = true
	m.keep(now.AddDate(0, 0, forgets+2))
	if m = (&Memory{File: at}); len(m.open().Files) > 0 {
		t.Error("a file that nobody has asked for is not forgotten")
	}
}

func folderOf(p *Programs, name string) string {
	return filepath.Join(p.Dir, name+"-"+VersionOf(name)+"-"+runtime.GOOS+"-"+runtime.GOARCH)
}
