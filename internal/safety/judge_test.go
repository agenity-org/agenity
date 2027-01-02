package safety

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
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
			if OlderThan(a, b) != (i < j) {
				t.Errorf("%s older than %s: %v", a, b, OlderThan(a, b))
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

// What was looked at is remembered in the next life of Agenity too, until somebody else looks or with other rules.
func TestWhatWasLookedAtIsRemembered(t *testing.T) {
	at := filepath.Join(t.TempDir(), "looked.json")
	f, now, both := File{Path: "a.ts", Blob: "1"}, time.Now(), []string{Secret, Insecure}
	// As it was written before a connector looked: by the version of the program, without who it is.
	if err := os.WriteFile(at, []byte(`{"leaks":"1.10.1","code":"ab12 2.1.0","files":{"1 a.ts":{"d":`+strconv.Itoa(today(now))+`,"s":[{"r":"x","l":2,"t":"","v":"high"}],"c":[]}},"locks":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	mine := map[string]string{Secret: "1.10.1 by a-tool", Insecure: "ab12 2.1.0 by another"}
	m := &Memory{File: at}
	m.by(mine)
	if found, is := m.spots(f, Secret); !is || len(found) != 1 || !m.knows(f, both) {
		t.Errorf("what was known before is known no more: %v %v", found, is)
	}
	if m.knows(File{Path: "b.ts", Blob: "1"}, both) {
		t.Error("some rules look at the name of a file too")
	}
	m.keep(now)
	m = &Memory{File: at}
	if m.by(mine); !m.knows(f, both) || !m.looks(Secret, mine[Secret]) {
		t.Error("it is forgotten in the next life")
	}
	// Where nobody looks it waits, and where somebody else looks it is worth nothing.
	if m.by(map[string]string{}); !m.knows(f, both) {
		t.Error("nobody looks now, and what is known is gone")
	}
	m.by(map[string]string{Secret: mine[Secret], Insecure: "ab12 2.1.0 by somebody-else"})
	if _, is := m.spots(f, Secret); !is || m.knows(f, both) || m.looks(Insecure, mine[Insecure]) {
		t.Error("what another one said of insecure code counts still")
	}
	m.learns(f, Insecure, nil)
	m.by(map[string]string{Insecure: "cd34 2.1.0 by somebody-else"})
	if m.knows(f, both) {
		t.Error("the rules are others, and what they said counts still")
	}
	m.new = true
	m.keep(now.AddDate(0, 0, forgets+2))
	if m = (&Memory{File: at}); len(m.open().Files) > 0 {
		t.Error("a file that nobody has asked for is not forgotten")
	}
}
