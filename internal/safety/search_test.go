package safety_test

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/safety/standin"
)

func TestMain(m *testing.M) {
	standin.Main(nil)
	os.Exit(m.Run())
}

func TestNewStopsAndOldCounts(t *testing.T) { standin.Contract(t, standin.Programs(t), "", nil) }

var looked = map[string]string{"src/run.ts": "export const go = (text: string) => eval(text);\n", "src/key.ts": "const key = '" + standin.Secret(1) + "';\n", "package-lock.json": standin.NpmLock("lodash", "4.17.4")}

func doer(one *standin.Tool) safety.Doer {
	return safety.Doer{ID: standin.Name(one.Part), Name: standin.Name(one.Part), Tool: one}
}

// Whoever has not looked says so, and the next search looks at the files again: none of them counts as clean.
func TestWhoDidNotLookSaysSo(t *testing.T) {
	for _, part := range safety.Parts {
		for name, c := range map[string]struct {
			one safety.Doer
			why string
		}{
			"nobody could reach it": {doer(&standin.Tool{Part: part, Err: safety.NotHere{Err: errors.New("it could not be fetched"), Server: "a.example.org"}}), safety.NoProgram},
			"no memory":             {doer(&standin.Tool{Part: part, Err: safety.ErrMemory}), safety.TooSmall},
			"half an answer":        {doer(&standin.Tool{Part: part, Err: errors.New("unexpected end of JSON input")}), safety.Broken},
			"another file":          {doer(&standin.Tool{Part: part, Says: &safety.Answer{Found: []safety.Hit{{File: "/x", Rule: "x"}}}}), safety.Broken},
			"a file of another":     {doer(&standin.Tool{Part: part, Says: &safety.Answer{Found: []safety.Hit{{File: map[bool]string{true: "safe/look/c/0/src/run.ts", false: "safe/locks/1/package-lock.json"}[part == safety.Library], Rule: "x"}}}}), safety.Broken},
		} {
			t.Run(part+" "+name, func(t *testing.T) {
				p := standin.NewProject(t, c.one)
				main := p.Commit(map[string]string{"README.md": "# Shop\n"})
				bad := p.Commit(looked)
				at := &standin.Here{T: t}
				if r := p.Tries(at, main, bad, false); r.Gaps[part] != c.why || r.Errs[part] == nil || len(r.Gaps) != 1 || c.why == safety.NoProgram && r.Servers[part] != "a.example.org" {
					t.Errorf("gaps %v, faults %v", r.Gaps, r.Errs)
				}
				p.By = standin.By()
				if r := p.Looks(at, main, bad, false); len(r.Gaps) > 0 || !slices.ContainsFunc(r.Stop(), func(f safety.Finding) bool { return f.Kind == part }) {
					t.Errorf("the next one has gaps %v and stops for %q", r.Gaps, standin.Names(r.Stop()))
				}
			})
		}
	}
}

// Where nobody looks for a part, one sentence says so, the others look as before, and nothing is called clean. Who does it can change from one search to the next.
func TestNobodyLooksForAPart(t *testing.T) {
	no := errors.New("it is switched off")
	for _, part := range safety.Parts {
		t.Run(part, func(t *testing.T) {
			p := standin.NewProject(t)
			by := p.By
			main := p.Commit(map[string]string{"README.md": "# Shop\n"})
			bad := p.Commit(looked)
			at := &standin.Here{T: t}
			p.By = func(repo, one string) (safety.Doer, error) {
				if one == part {
					return safety.Doer{}, no
				}
				return by(repo, one)
			}
			r := p.Tries(at, main, bad, false)
			if r.Gaps[part] != safety.NoTool || !errors.Is(r.Errs[part], no) || len(r.Gaps) != 1 || slices.Contains(at.Ran, standin.Name(part)) ||
				slices.ContainsFunc(r.Findings, func(f safety.Finding) bool { return f.Kind == part }) || len(r.Stop()) == 0 {
				t.Errorf("gaps %v, faults %v, %q ran, found %q", r.Gaps, r.Errs, at.Ran, standin.Names(r.Findings))
			}
			at.Ran, p.By = nil, by
			if r := p.Looks(at, main, bad, false); !slices.Contains(at.Ran, standin.Name(part)) || slices.Contains(at.Ran, standin.Name(safety.Library)) && part != safety.Library || len(r.Gaps) > 0 || len(r.Stop()) != 4 {
				t.Errorf("switched on again %q ran, gaps %v, and it stops for %q", at.Ran, r.Gaps, standin.Names(r.Stop()))
			}
			if part == safety.Library {
				return
			}
			// Somebody else looks at all of it anew.
			at.Ran, p.By = nil, func(repo, one string) (safety.Doer, error) {
				d, err := by(repo, one)
				if one == part {
					d.ID = "another"
				}
				return d, err
			}
			if r := p.Looks(at, main, bad, false); !slices.Contains(at.Ran, standin.Name(part)) || len(r.Stop()) != 4 {
				t.Errorf("of somebody else %q ran, and it stops for %q", at.Ran, standin.Names(r.Stop()))
			}
		})
	}
	// Nothing is missing where there is nothing to look at.
	p := standin.NewProject(t)
	p.By = func(string, string) (safety.Doer, error) { return safety.Doer{}, no }
	main := p.Commit(map[string]string{"README.md": "# Shop\n"})
	if r := p.Tries(&standin.Here{T: t}, main, main, false); r.Gaps[safety.Library] != safety.Nothing || r.Gaps[safety.Insecure] != safety.Nothing || r.Gaps[safety.Secret] != safety.NoTool {
		t.Errorf("in a project with one text: %v", r.Gaps)
	}
}

// When somebody chooses another one while a search runs, its answer counts for nothing, and nobody says that all is well.
func TestAnotherOneIsChosenInTheMiddle(t *testing.T) {
	p := standin.NewProject(t)
	main := p.Commit(map[string]string{"README.md": "# Shop\n"})
	bad := p.Commit(looked)
	prepares := func(by func(string, string) (safety.Doer, error)) *safety.Job {
		s := &safety.Search{Home: p.Home, By: by}
		j, err := s.Prepare(t.Context(), safety.Ask{Repo: p.Repo(), Tree: bad, Base: main, Branch: bad, Memory: p.Memory}, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		return j
	}
	first := prepares(p.By)
	prepares(func(repo, part string) (safety.Doer, error) {
		d, err := p.By(repo, part)
		d.ID = "another"
		return d, err
	})
	first.Look(t.Context(), &standin.Here{T: t, Dir: t.TempDir()})
	if r := first.Judge(); r.Gaps[safety.Secret] != safety.Broken || r.Gaps[safety.Insecure] != safety.Broken || r.Errs[safety.Secret] == nil {
		t.Errorf("gaps %v, faults %v", r.Gaps, r.Errs)
	}
}

// Without a list nobody says that all is well, and a list that is too old says so.
func TestWithoutAListNobodySaysAllIsWell(t *testing.T) {
	day, none := time.Now(), true
	p := standin.NewProject(t, doer(&standin.Tool{Part: safety.Library, List: func(kinds []string) (time.Time, []string, error) {
		if none {
			return time.Time{}, kinds, errors.New("nobody answers")
		}
		return day, nil, nil
	}}))
	at := &standin.Here{T: t}
	main := p.Commit(map[string]string{"package-lock.json": standin.NpmLock("lodash", "4.17.4")})
	if r := p.Looks(at, main, main, false); r.Gaps[safety.Library] != safety.NoData || len(r.Says) != 1 || r.Servers[safety.Library] == "" {
		t.Errorf("without a list: %v, %q", r.Gaps, r.Says)
	}
	none = false
	p.Looks(at, main, main, false)
	p.Home.Now = func() time.Time { return time.Now().Add(15 * 24 * time.Hour) }
	if r := p.Looks(at, main, main, false); r.Gaps[safety.Library] != safety.OldData || len(r.Findings) != 2 {
		t.Errorf("with an old list: %v, %q", r.Gaps, standin.Names(r.Findings))
	}
	// A project without libraries and without code has no measurement of them, and nothing went wrong.
	empty := p.Commit(map[string]string{"package-lock.json": "", "README.md": "# Shop\n"})
	if r := p.Looks(at, empty, empty, false); r.Gaps[safety.Library] != safety.Nothing || r.Gaps[safety.Insecure] != safety.Nothing || r.Gaps[safety.Secret] != "" {
		t.Errorf("with neither: %v", r.Gaps)
	}
}

// One lock file that nobody can read keeps the others from nothing.
func TestALockFileThatNobodyCanRead(t *testing.T) {
	p := standin.NewProject(t)
	main := p.Commit(map[string]string{"README.md": "# Shop\n"})
	bad := p.Commit(map[string]string{"a/package-lock.json": "<<<<<<< HEAD\n", "b/package-lock.json": standin.NpmLock("lodash", "4.17.4")})
	if r := p.Looks(&standin.Here{T: t}, main, bad, false); len(r.Stop()) != 2 || len(r.Says) != 1 || !strings.Contains(r.Says[0], "a/package-lock.json cannot be read") {
		t.Errorf("%q says %q", standin.Names(r.Findings), r.Says)
	}
	bad = p.Commit(map[string]string{"b/package-lock.json": ""})
	if r := p.Tries(&standin.Here{T: t}, main, bad, false); r.Gaps[safety.Library] != safety.Broken {
		t.Errorf("none can be read, and the gaps are %v", r.Gaps)
	}
}
