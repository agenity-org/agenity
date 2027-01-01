package runtimehttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/safety"
)

type someRounds struct{ dir string }

func (s someRounds) Busy() checks.Busy {
	since := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)
	return checks.Busy{Full: &checks.Full{Checks: 1, Runs: 2, Wait: 1, Why: "Another try runs."}, Tries: []checks.Try{
		{ID: "t1", Agent: "bob", Command: "go test ./...", State: checks.Runs, Step: "command", Ticket: 2, Asked: since.Add(-time.Hour), Began: &since, Last: []string{"what it wrote"}},
		{ID: "t2", Agent: "bob", Command: "make", State: checks.Waits, Asked: since, Waiting: &checks.Waiting{Why: "Another try runs."}},
		{ID: "t3", Agent: "nobody", Command: "of an agent that this page does not show", State: checks.Runs, Asked: since, Began: &since}}}
}

func (someRounds) Open(string) bool { return false }

func (someRounds) SecondReads(string) (map[int]checks.Reading, map[int]checks.Need) { return nil, nil }

func (someRounds) NeedsReader(context.Context, string, int, string, *bool) error { return nil }

func (someRounds) HasRead(context.Context, string, int, string, checks.Reader, string, bool, []checks.Point) (string, error) {
	return "", nil
}

func (someRounds) Stands(string) map[int]board.Held { return nil }

func (someRounds) Shut(string) []checks.Shut { return nil }

func (someRounds) GoesOn(context.Context, string, string, string, bool, string, string) error {
	return checks.ErrGoes
}

func (someRounds) Says(string, string, bool, string) error { return nil }

func (s someRounds) Show(repo string) checks.Shown {
	return checks.Shown{Rounds: []checks.Round{{ID: "r1", Repo: repo, State: checks.Red}}, Own: checks.OnComputer, Clusters: []checks.Offered{{ID: "c-1", Name: "Cellar", Away: "It is away."}}}
}

func (s someRounds) LogFile(id string) string {
	if id != "r1" {
		return ""
	}
	return filepath.Join(s.dir, "r1.log")
}

func (s someRounds) Set(want checks.Settings) error {
	if len(want.Hosts) > 0 && want.Hosts[0] == "x/y" {
		return errors.New("That is no name of a host.")
	}
	return os.WriteFile(filepath.Join(s.dir, "set"), fmt.Append(nil, want), 0o600)
}

func (s someRounds) Checking(context.Context, string, int) bool { return false }

func (s someRounds) Found(repo string) (checks.Found, bool) {
	if s.dir == "" {
		return checks.Found{}, false
	}
	return checks.Found{Commit: "c1", At: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), Findings: []safety.Finding{
		{Kind: safety.Secret, File: "keys.ts", Line: 3, Level: safety.High, Words: "A secret stands here (a-key).", Ticket: 7},
		{Kind: safety.Insecure, File: "run.ts", Line: 9, Level: safety.Low, Words: "It asks " + repo + "."},
	}}, true
}

func (s someRounds) Again(id string) error {
	switch id {
	case "r1":
		return nil
	case "r2":
		return errors.New("There is a newer check of this branch.")
	}
	return checks.ErrNoRound
}

func TestAPersonSetsWhatACheckMayUse(t *testing.T) {
	s, _, _ := bareServer(t)
	h := s.Handler()
	ask := func(method, path, body string) (int, string) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w.Code, w.Body.String()
	}
	if code, text := ask("PUT", "/api/v1/rounds/settings", "{}"); code != 409 || !strings.Contains(text, "switched off") {
		t.Errorf("without rounds: %d %s", code, text)
	}
	if code, _ := ask("POST", "/api/v1/rounds/r1/again", ""); code != 404 {
		t.Errorf("without rounds: %d", code)
	}
	dir := t.TempDir()
	s.Rounds = someRounds{dir}
	if code, text := ask("PUT", "/api/v1/rounds/settings", `{"at":"c-1","memory_mib":4096,"at_once":2,"tries":3,"cores":6,"minutes":20,"hosts":["registry.example.org"],"hosts_of":{"https://git.example.org/ada/shop":["npm.example.org"]}}`); code != 200 || !strings.Contains(text, `"where":`) || !strings.Contains(text, `"own":"computer","clusters":[{"id":"c-1","name":"Cellar","away":"It is away."}]`) {
		t.Errorf("%d %s", code, text)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "set")); string(got) != "{c-1 {4096 0 2 3} 6 20 [registry.example.org] map[https://git.example.org/ada/shop:[npm.example.org]]}" {
		t.Errorf("%s", got)
	}
	for body, want := range map[string]string{`{"hosts":["x/y"]}`: "no name of a host", `{"memory":1}`: "unknown field", `[]`: "cannot be read"} {
		if code, text := ask("PUT", "/api/v1/rounds/settings", body); code != 400 || !strings.Contains(text, want) {
			t.Errorf("%s: %d %s", body, code, text)
		}
	}
	for id, want := range map[string]int{"r1": 200, "r2": 409, "r3": 404} {
		if code, text := ask("POST", "/api/v1/rounds/"+id+"/again", ""); code != want {
			t.Errorf("%s: %d %s", id, code, text)
		}
	}
}

// How much a check may use and where it runs holds for all projects: the first person says it.
func TestWhoChoosesWhereTheChecksRun(t *testing.T) {
	h := theTwo(t, "link")
	h.person.Rounds = someRounds{t.TempDir()}
	answer(t, h.person, h.grace(), "PUT", "/api/v1/rounds/settings", `{"minutes":20}`, 403, nil)
	answer(t, h.person, h.grace(), "PUT", "/api/v1/rounds/settings", `{"at":"c-1","minutes":20}`, 403, nil)
	answer(t, h.person, h.ada(), "PUT", "/api/v1/rounds/settings", `{"at":"c-1","minutes":20}`, 200, nil)
}

// The page of Security names each finding of the project with its file and line, in the order in which the daemon has them.
func TestWhatIsNotSafeInAProjectHasItsFileAndLine(t *testing.T) {
	h := waitsForProof(t)
	h.person.Rounds = someRounds{}
	var got struct {
		At       *time.Time
		Findings []safety.Finding
	}
	answer(t, h.person, "", "GET", "/api/v1/teams/shop/found", "", 200, &got)
	if got.At != nil || got.Findings != nil {
		t.Errorf("nobody has looked: %+v", got)
	}
	h.person.Rounds = someRounds{t.TempDir()}
	answer(t, h.person, "", "GET", "/api/v1/teams/shop/found", "", 200, &got)
	repo, _, _ := h.person.repoOf("shop")
	if got.At == nil || len(got.Findings) != 2 || got.Findings[0].At() != "keys.ts:3" || got.Findings[0].Ticket != 7 || got.Findings[1].At() != "run.ts:9" || repo == "" || got.Findings[1].Words != "It asks "+repo+"." {
		t.Errorf("it has %+v", got)
	}
}

func TestTheRoundsAndTheirLogs(t *testing.T) {
	s, _, _ := bareServer(t)
	h := s.Handler()
	get := func(path string) (int, string) {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		h.ServeHTTP(w, r)
		if kind := w.Header().Get("Content-Type"); !strings.HasPrefix(kind, "application/json") {
			t.Errorf("%s is sent as %q", path, kind)
		}
		return w.Code, w.Body.String()
	}
	if code, text := get("/api/v1/rounds"); code != 200 || !strings.Contains(text, "switched off") {
		t.Errorf("without rounds: %d %s", code, text)
	}
	if code, _ := get("/api/v1/rounds/r1/log"); code != 404 {
		t.Errorf("a log without rounds: %d", code)
	}
	dir := t.TempDir()
	s.Rounds = someRounds{dir}
	if code, text := get("/api/v1/rounds?repo=https://git.example.org/ada/shop"); code != 200 || !strings.Contains(text, `"repo":"https://git.example.org/ada/shop"`) {
		t.Errorf("%d %s", code, text)
	}
	if code, _ := get("/api/v1/rounds/r1/log"); code != 404 {
		t.Errorf("a log that is gone: %d", code)
	}
	// It is what a program of an agent wrote, and as long as that liked.
	long := "<script>alert(1)</script> the beginning\n" + strings.Repeat("x", 3*mostLog) + "\nthe end\n"
	if err := os.WriteFile(filepath.Join(dir, "r1.log"), []byte(long), 0o600); err != nil {
		t.Fatal(err)
	}
	code, text := get("/api/v1/rounds/r1/log")
	if code != 200 || strings.Contains(text, "<script>") || !strings.Contains(text, "the beginning") || !strings.Contains(text, "left out here") || !strings.Contains(text, `the end\n`) || len(text) > 3*mostLog {
		t.Errorf("%d, %d bytes: %.200s", code, len(text), text)
	}
	if code, _ := get("/api/v1/rounds/..%2f..%2fauth.secret/log"); code < 400 {
		t.Errorf("another file: %d", code)
	}
}
