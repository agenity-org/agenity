package runtimehttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/runtime"
)

func TestChangesOfAnAgentInTheAPI(t *testing.T) {
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	t.Setenv("CHEPHERD_AGENTS_BESIDE", "1")
	h := newHousehold(t)
	dir := filepath.Join(h.repos, "a")
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	h.write(filepath.Join(dir, "new.txt"), "hello\n")
	if _, _, err := h.rt.Spawn(runtime.SpawnSpec{Name: "mine", AgentSlug: "sovereign-shell", Cwd: dir, AgentArgs: []string{"-c", "sleep 60"}}); err != nil {
		t.Fatal(err)
	}
	h.person.AuthToken = secret
	api := h.person.Handler()
	ask := func(path, token string, to any) int {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/api/v1/sessions/"+path, nil)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, r)
		if keep := rec.Header().Get("Cache-Control"); keep != "no-store" && rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d may be kept (%q), and the page never asks again", path, rec.Code, keep)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), to); err != nil {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
		return rec.Code
	}

	var c runtime.Changes
	if code := ask("mine/changes", secret, &c); code != http.StatusOK || !c.NoCommit || len(c.Files) != 1 || c.Files[0].Path != "new.txt" {
		t.Fatalf("%d %+v", code, c)
	}
	var d runtime.Difference
	if code := ask("mine/changes?file="+c.Files[0].ID, secret, &d); code != http.StatusOK || len(d.Parts) != 1 || d.Parts[0].Lines[0] != "+hello" {
		t.Errorf("%d %+v", code, d)
	}
	if code := ask("mine/changes?whole=1&file="+c.Lying[0].ID, secret, &d); code != http.StatusOK || len(d.Parts) != 1 || d.Parts[0].Lines[0] != "+hello" {
		t.Errorf("the whole file: %d %+v", code, d)
	}
	for path, saved := range map[string]string{"mine/files?file=" + c.Files[0].ID: "new.txt", "mine/files": "mine.zip"} {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/sessions/"+path, nil)
		r.Header.Set("Authorization", "Bearer "+secret)
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, r)
		if rec.Code != http.StatusOK || saved == "new.txt" && rec.Body.String() != "hello\n" || saved == "mine.zip" && !strings.HasPrefix(rec.Body.String(), "PK") {
			t.Errorf("%s: %d %.20q", path, rec.Code, rec.Body)
		}
		// An agent wrote it: a browser may save it, and never show it as a page of Agenity.
		for name, want := range map[string]string{
			"Content-Type": "application/octet-stream", "Content-Disposition": "attachment; filename=" + saved,
			"X-Content-Type-Options": "nosniff", "Content-Security-Policy": "sandbox; default-src 'none'", "Cache-Control": "no-store",
		} {
			if is := rec.Header().Get(name); is != want {
				t.Errorf("%s: %s is %q, want %q", path, name, is, want)
			}
		}
	}
	for _, x := range []struct {
		path, token string
		code        int
	}{
		{"mine/changes", "", http.StatusUnauthorized},
		{"mine/changes?file=" + c.Files[0].ID, "another", http.StatusUnauthorized},
		{"mine/changes?file=", secret, http.StatusNotFound},
		{"mine/changes?file=Li4veA", secret, http.StatusNotFound}, // ../x
		{"nobody/changes", secret, http.StatusNotFound},
		{"mine/files", "", http.StatusUnauthorized},
		{"mine/files", "another", http.StatusUnauthorized},
		{"mine/files?file=", secret, http.StatusNotFound},
		{"mine/files?file=Li4veA", secret, http.StatusNotFound},
		{"nobody/files", secret, http.StatusNotFound},
	} {
		var no struct{ Error string }
		if code := ask(x.path, x.token, &no); code != x.code || no.Error == "" {
			t.Errorf("%s: %d %q, want %d", x.path, code, no.Error, x.code)
		}
	}
}
