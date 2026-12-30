package runtimehttp

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	checks "github.com/agenity-org/agenity/internal/delivery"
)

type someRounds struct{ dir string }

func (s someRounds) Show(repo string) checks.Shown {
	return checks.Shown{Rounds: []checks.Round{{ID: "r1", Repo: repo, State: checks.Red}}}
}

func (s someRounds) LogFile(id string) string {
	if id != "r1" {
		return ""
	}
	return filepath.Join(s.dir, "r1.log")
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
