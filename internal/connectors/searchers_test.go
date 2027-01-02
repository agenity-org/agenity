package connectors

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/safety/standin"
)

// The stand-ins for the other parts run this program.
func TestMain(m *testing.M) {
	standin.Main(nil)
	os.Exit(m.Run())
}

const hillsLook = "{kind: safety, id: hills-known, looks_for: library, address: AT}\n  - {kind: safety, id: hills-secrets, looks_for: secret, address: AT}\n  - {kind: safety, id: hills-code, looks_for: code, address: AT}"

// looking is a service that looks for every part. says is what it answers instead.
func looking(t *testing.T, says func(w http.ResponseWriter) bool) (*Shelf, *atomic.Int32) {
	t.Helper()
	calls := &atomic.Int32{}
	at := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var asked struct {
			LooksFor string `json:"looks_for"`
			Files    []lookedAt
		}
		b, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(b, &asked); err != nil || r.Method+" "+r.URL.Path != "POST /look" {
			t.Errorf("%s %s: %v", r.Method, r.URL.Path, err)
		}
		if says != nil && says(w) {
			return
		}
		texts := map[string][]byte{}
		for _, f := range asked.Files {
			texts[f.Name] = []byte(f.Text)
		}
		_ = json.NewEncoder(w).Encode(standin.Answer(asked.LooksFor, texts))
	}))
	t.Cleanup(at.Close)
	s, _ := added(t, hills(strings.ReplaceAll(hillsLook, "AT", at.URL), ""), nil)
	return s, calls
}

func searchers(t *testing.T, s *Shelf) (all []safety.Doer) {
	t.Helper()
	for _, part := range safety.Parts {
		d, err := s.Searcher(part, "hills")
		if err != nil || d.ID != "hills" || d.Name != "Hills" {
			t.Fatalf("%s: %+v %v", part, d, err)
		}
		all = append(all, standin.For(part, d))
	}
	return all
}

// A service at an address does what those do that are part of the image, for every part.
func TestSomebodyElseLooksForWhatIsNotSafe(t *testing.T) {
	alone(t)
	s, calls := looking(t, nil)
	standin.Contract(t, standin.Programs(t), "", nil, searchers(t, s)...)
	if calls.Load() == 0 {
		t.Error("nobody has asked it")
	}
}

// An answer that lacks something is none, and one that nobody reached holds up nobody.
func TestWhatItSaysHasToBeWhole(t *testing.T) {
	alone(t)
	for name, c := range map[string]struct {
		status int
		text   string
		why    string
	}{
		"nothing in it":             {200, `{}`, safety.Broken},
		"no JSON":                   {200, `fine`, safety.Broken},
		"which libraries":           {200, `{"found":[]}`, safety.Broken},
		"a rule of two lines":       {200, `{"libraries":[],"found":[{"file":"x","line":1,"rule":"a\nb"}]}`, safety.Broken},
		"a file that nobody gave":   {200, `{"libraries":[],"found":[{"file":"/etc/passwd","line":1,"rule":"a","library":"b","version":"1"}]}`, safety.Broken},
		"a fault":                   {500, `{"error":"no"}`, safety.Broken},
		"its account is over":       {401, ``, safety.NoProgram},
		"it asks for less":          {429, ``, safety.NoProgram},
		"what stands before it":     {503, ``, safety.NoProgram},
		"a call that it knows not":  {404, ``, safety.NoProgram},
		"a page instead of a call ": {502, `<html>`, safety.NoProgram},
	} {
		t.Run(name, func(t *testing.T) {
			s, _ := looking(t, func(w http.ResponseWriter) bool {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(c.status)
				_, _ = io.WriteString(w, c.text)
				return true
			})
			one := searchers(t, s)[0]
			p := standin.NewProject(t, one)
			main := p.Commit(map[string]string{"README.md": "# Shop\n"})
			bad := p.Commit(map[string]string{"package-lock.json": standin.NpmLock("lodash", "4.17.4")})
			p.Home.Programs = standin.Programs(t)
			r := p.Tries(&standin.Here{T: t}, main, bad, false)
			if r.Gaps[safety.Library] != c.why || r.Errs[safety.Library] == nil || !strings.Contains(r.Errs[safety.Library].Error(), "Hills") && c.why == safety.Broken {
				t.Errorf("%v, want %s: %v", r.Gaps, c.why, r.Errs)
			}
			if server := r.Servers[safety.Library]; (c.why == safety.NoProgram) != strings.HasPrefix(server, "127.0.0.1") {
				t.Errorf("it was not reached at %q", server)
			}
		})
	}
}

// A tool in a form of its own needs a folder with an adapter, and no line in the program.
func TestAToolLooksThroughAnAdapter(t *testing.T) {
	alone(t)
	f := hills("{kind: safety, looks_for: secret}", adapted)
	f["run"] = []byte(`#!/bin/bash
printf 'Content-Type: application/json\n\n'
asked=$(cat)
grep -q '"looks_for":"secret"' <<< "$asked" && [ "$PATH_INFO" = /look ] || exit 1
grep -q MADE-UP <<< "$asked" && printf '{"found":[{"file":"%s","line":1,"rule":"made-up","level":"high"}]}' "$(grep -o '"name":"[^"]*new.txt"' <<< "$asked" | cut -d'"' -f4)" || printf '{"found":[]}'
`)
	s, _ := added(t, f, map[string]string{"hills.account": "s3cret"})
	s.Boxes(&stage{t: t})
	d, err := s.Searcher(safety.Secret, "hills")
	if err != nil {
		t.Fatal(err)
	}
	p := standin.NewProject(t, standin.For(safety.Secret, d))
	p.Home.Programs = standin.Programs(t)
	main := p.Commit(map[string]string{"README.md": "# Shop\n"})
	r := p.Looks(&standin.Here{T: t}, main, p.Commit(map[string]string{"new.txt": "MADE-UP\n"}), false)
	if got := standin.Names(r.Stop()); len(r.Errs) > 0 || !standin.Same(got, []string{"secret made-up new.txt:1 new=true stops=true"}) {
		t.Errorf("%q %v", got, r.Errs)
	}
}

// Each part has somebody of its own, and what a person adds does not run in Agenity itself.
func TestWhoLooksForAPart(t *testing.T) {
	alone(t)
	s, _ := added(t, hills("{kind: safety, looks_for: secret, address: \"https://hills.example.com\"}", ""), nil)
	for _, part := range safety.Parts {
		job, is := JobOf(Safety, part)
		if !is || OneDoes(Safety) || OneDoes(Map+"/"+part) {
			t.Errorf("one tool at a time looks for %s, and the kind alone is no such job", part)
		}
		want := map[bool]string{true: "", false: "what was chosen for it is not there any more"}[part == safety.Secret]
		said := ""
		if _, err := s.Searcher(part, "hills"); err != nil {
			said = err.Error()
		}
		if said != want {
			t.Errorf("%s: %q, want %q", part, said, want)
		}
		if _, err := s.Searcher(part, builtin.Nobody); err == nil || err.Error() != "it is switched off" {
			t.Errorf("%s: %v", part, err)
		}
		if can := len(s.CanDo(job)); can != len(safety.Built[part].IDs())+map[bool]int{true: 1}[part == safety.Secret] {
			t.Errorf("%d can look for %s", can, part)
		}
	}
	for gives, why := range map[string]string{
		"{kind: safety, looks_for: secret, form: image}":                          "image",
		"{kind: safety, address: \"https://hills.example.com\"}":                  "looks_for",
		"{kind: safety, looks_for: luck, address: \"https://hills.example.com\"}": "library, secret, code",
	} {
		if _, err := s.Read(hills(gives, ""), nil, nil); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v", gives, err)
		}
	}
}
