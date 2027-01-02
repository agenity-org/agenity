package delivery

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/agenity-org/agenity/connectors"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/safety/standin"
)

// realSearch has the tools that are part of the image. Where one of them is taken out, nothing of this runs.
func realSearch(t *testing.T) *safety.Search {
	t.Helper()
	at := os.Getenv("AGENITY_TEST_SAFE")
	if at == "" {
		t.Skip("AGENITY_TEST_SAFE=1 fetches the programs from the network")
	}
	home := &safety.Home{Programs: &safety.Programs{Dir: filepath.Join(os.TempDir(), "agenity-test-safe")}, Known: cmp.Or(os.Getenv("AGENITY_TEST_SAFE_DATA"), filepath.Join(os.TempDir(), "agenity-test-known"))}
	if at != "1" {
		home.Programs.From = at
	}
	for _, part := range safety.Parts {
		if len(safety.Built[part].IDs()) == 0 {
			t.Skip("nobody in the image looks for " + safety.LooksFor[part])
		}
	}
	return &safety.Search{Home: home, By: func(_, part string) (safety.Doer, error) {
		id := safety.Built[part].IDs()[0]
		tool, _ := safety.Built[part].Of(id)
		return safety.Doer{ID: id, Name: id, Tool: tool}, nil
	}}
}

// The real programs beside Agenity and in a box, where the walls are others. Only mise is a stand-in.
func TestTheRealSearchInEachPlace(t *testing.T) {
	search := realSearch(t)
	inEach(t, func(t *testing.T, b *bench) {
		b.safety = search
		b.pushes(false, "main", "old faults", map[string]string{"src/old.ts": badShell, "package-lock.json": npmLock("minimist@1.2.0")})
		b.run()
		clean := b.ends(b.push("feat/1-clean", "clean (#1)", map[string]string{"src/fine.ts": "export const one = 1;\n"}), Green)
		if m := b.measures(clean.Commit); m[ledger.KnownFaults].Value < 1 || m[ledger.InsecureCode].Value != 1 || m[ledger.Secrets].State != ledger.Got {
			t.Errorf("%+v\n%s", m, read(t, b.rounds.LogFile(clean.ID)))
		}
		t.Logf("clean: %v", clean.Took)
		gitIn(t, b.clone, "checkout", "-q", "main")
		bad := b.ends(b.push("feat/2-bad", "bad (#2)", map[string]string{"src/new.ts": "// one more\n" + badShell, "key.txt": standin.Secret(3) + "\n", "tools/requirements.txt": "jinja2==2.10\n"}), Red)
		if bad.Step != stepSafe || len(bad.Found) < 3 {
			t.Errorf("%+v", bad)
		}
		for _, f := range bad.Found {
			t.Logf("%s", f.Sentence())
		}
	})
}

// Whole rounds of the three stacks with everything real: mise, the tools, the programs that look for what is not safe, and what is known of libraries.
// They run with AGENITY_TEST_MISE=1 and AGENITY_TEST_SAFE=1, or a folder with the programs in place of the 1. AGENITY_TEST_SAFE_DATA is a
// folder that keeps what was fetched of that.
func TestEachStackWithTheRealSearch(t *testing.T) {
	mise, search := realMise(t), realSearch(t)
	if _, err := mise.Program(t.Context()); err != nil {
		t.Fatal(err)
	}
	lock := func(version string) string { return npmLock("minimist@" + version) }
	for _, c := range []struct {
		stack, ext, badCode, goodCode string
		lock                          string // of a second package of the project, which its check does not install
		with                          func(version string) string
		bad                           string // a version with a fault. The round says which one has none
		library, repair               string
	}{
		{Web, "js", "const { exec } = require('child_process');\nexports.go = (name) => exec(`ls ${name}`);\n", "const { execFile } = require('child_process');\nexports.go = (name) => execFile('ls', [name]);\n",
			"tools/package-lock.json", lock, "1.2.0", "minimist 1.2.0", "Take minimist 1.2.6 or newer."},
		{Go, "go", "package old\n\nimport \"os/exec\"\n\nfunc list(name string) error { return exec.Command(\"sh\", \"-c\", \"ls \"+name).Run() }\n", "package old\n\nimport \"os/exec\"\n\nfunc list(name string) error { return exec.Command(\"ls\", \"--\", name).Run() }\n",
			"tools/go.mod", func(version string) string {
				return "module example.org/tools\n\ngo 1.24\n\nrequire golang.org/x/text v" + version + "\n"
			}, "0.3.0", "golang.org/x/text 0.3.0", "or newer."},
		{Python, "py", "import subprocess\n\n\ndef listed(name):\n    return subprocess.run(f\"ls {name}\", shell=True, check=True)\n", "import subprocess\n\n\ndef listed(name):\n    return subprocess.run([\"ls\", name], check=True)\n",
			"tools/requirements.txt", func(version string) string { return "jinja2==" + version + "\n" }, "2.10", "jinja2 2.10", "or newer."},
	} {
		t.Run(c.stack, func(t *testing.T) {
			b := newBench(t)
			t.Setenv("CHEPHERD_MISE", "")
			b.safety, b.limit = search, 5*time.Minute
			gitIn(t, b.clone, "rm", "-rq", ".")
			if _, err := WriteLine(b.clone, Wanted{Stack: c.stack}); err != nil {
				t.Fatal(err)
			}
			gitIn(t, b.clone, "add", "-A")
			// Ten old findings: five secrets, and five places with insecure code. A folder of its own each, so that Go takes them for five packages.
			old := map[string]string{}
			for i := range 5 {
				old[fmt.Sprintf("old/key%d.txt", i)] = "token = " + standin.Secret(i) + "\n"
				old[fmt.Sprintf("old/n%d/list.%s", i, c.ext)] = strings.ReplaceAll(c.badCode, "list(", fmt.Sprintf("list%d(", i))
			}
			b.pushes(false, "main", "an old project", old)
			r := b.open()
			r.Mise = mise
			r.look(t.Context(), b.repo)
			b.goOn()

			clean := b.ends(b.push("feat/1-clean", "clean (#1)", map[string]string{"README.md": "# A shop\n"}), Green)
			t.Logf("clean, green in %s: %v", clean.Over.Sub(*clean.Began), clean.Took)
			b.waits(func() bool { is, _ := b.rounds.Found(b.repo); return len(is.Findings) > 0 && is.Findings[0].Ticket > 0 })
			b.server.mu.Lock()
			for i, text := range b.server.tickets {
				title, _, _ := strings.Cut(text, "\n")
				t.Logf("ticket %d (%s, %d points): %s", i+1, b.server.kinds[i], b.server.points[i], title)
			}
			if n := len(b.server.tickets); n != 6 {
				t.Errorf("%d tickets for five files with a secret and one rule", n)
			}
			b.server.mu.Unlock()
			for name, m := range b.measures(clean.Commit) {
				t.Logf("%s: %s %s %v of %v %v by %s %s", name, m.State, m.Why, m.Value, m.Of, m.Parts, m.Tool, m.ToolVersion)
			}
			if m := b.measures(clean.Commit); m[ledger.Secrets].Value != 5 || m[ledger.InsecureCode].Value != 5 || m[ledger.Secrets].Parts[ledger.News]+m[ledger.InsecureCode].Parts[ledger.News] != 0 {
				t.Errorf("ten old findings: %+v", m)
			}

			if m := b.measures(clean.Commit)[ledger.Coverage]; c.stack == Go && (m.State != ledger.Got || m.Of < 5) {
				t.Errorf("nobody knows which lines its tests have run: %+v", m)
			}

			newCode := "new/list." + c.ext
			faults := map[string]struct {
				files map[string]string
				says  []string
			}{
				"a secret":      {map[string]string{"new/key.txt": "\ntoken = " + standin.Secret(7) + "\n"}, []string{"new/key.txt:2: A secret stands here (github-pat)."}},
				"a library":     {map[string]string{c.lock: c.with(c.bad)}, []string{c.lock + ":", c.library + " has a known vulnerability (", c.repair}},
				"insecure code": {map[string]string{newCode: c.badCode}, []string{newCode + ":", "shell"}},
			}
			n, fixed := 2, ""
			for name, f := range faults {
				gitIn(t, b.clone, "checkout", "-q", "main")
				one := b.ends(b.push(fmt.Sprintf("feat/%d-bad", n), fmt.Sprintf("bad (#%d)", n), f.files), Red)
				t.Logf("%s, red in %s: %s", name, one.Over.Sub(*one.Began), one.First)
				if one.Step != stepSafe || len(one.Found) != 1 && name != "a library" {
					t.Errorf("%s: %+v", name, one)
				}
				for _, says := range f.says {
					if !strings.Contains(one.First, says) {
						t.Errorf("%s: %q is not in %q", name, says, one.First)
					}
				}
				if n++; name == "a library" {
					fixed = safety.Newest(one.Found)
				}
			}
			gitIn(t, b.clone, "checkout", "-q", "main")
			good := map[string]string{"new/key.txt": "token = the one of the environment\n", c.lock: c.with(fixed), newCode: c.goodCode}
			repaired := b.ends(b.push("feat/9-good", "repaired (#9)", maps.Clone(good)), Green)
			t.Logf("repaired, green in %s: %v", repaired.Over.Sub(*repaired.Began), repaired.Took)
		})
	}
}
