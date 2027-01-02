package cmd

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/forge/forgetest"
	"github.com/agenity-org/agenity/internal/runtime"
)

func inGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

// GitHub takes no push of an agent with a workflow in it, so the file is not written there, or all else
// that the agent pushes with it is refused too.
func TestNoWorkflowWhereAnAgentMayPushNone(t *testing.T) {
	for _, allowed := range []bool{false, true} {
		dir := t.TempDir()
		inGit(t, dir, "init", "-q")
		inGit(t, dir, "config", "credential.https://github.com.helper", "${"+runtime.AppVariable+"0A:-agenity}")
		var out strings.Builder
		if err := writeLine(&out, dir, "go", "", allowed); err != nil {
			t.Fatal(err)
		}
		_, err := os.Stat(filepath.Join(dir, ".github", "workflows", "agenity.yml"))
		if (err == nil) != allowed || strings.Contains(out.String(), "agenity commands --workflow") == allowed {
			t.Errorf("allowed %v: the file is there %v, and it says %s", allowed, err == nil, out.String())
		}
	}
}

// Another tool than git gets the token of the clone, and of no other server.
func TestATokenForAnotherTool(t *testing.T) {
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer agent" || r.FormValue("server") != "https://git.example.org" {
			http.Error(w, "Agenity has no login there.", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte("username=x-access-token\npassword=ghs_leakme\n"))
	}))
	defer daemon.Close()
	t.Setenv("CHEPHERD_MCP_URL", daemon.URL+"/mcp")
	t.Setenv("CHEPHERD_TOKEN", "agent")
	dir := t.TempDir()
	t.Chdir(dir)
	var out strings.Builder
	if err := tokenAlone(&out); err == nil {
		t.Error("a folder that is no clone has a token")
	}
	inGit(t, dir, "init", "-q")
	inGit(t, dir, "remote", "add", "origin", "https://git.example.org/acme/shop.git")
	if err := tokenAlone(&out); err != nil || out.String() != "ghs_leakme\n" {
		t.Errorf("%q, %v", out.String(), err)
	}
	inGit(t, dir, "remote", "set-url", "origin", "https://other.example.org/acme/shop.git")
	out.Reset()
	if err := tokenAlone(&out); err == nil || out.Len() > 0 || !strings.Contains(err.Error(), "has no login there") {
		t.Errorf("%q, %v", out.String(), err)
	}
}

func TestLineSeesAGitLab(t *testing.T) {
	forgetest.Needs(t, "gitlab")
	for address, file := range map[string]string{
		"":                               ".github/workflows/agenity.yml",
		"https://github.com/ada/app.git": ".github/workflows/agenity.yml",
		"https://gitlab.com/ada/app.git": ".gitlab-ci.yml",
	} {
		dir := t.TempDir()
		if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		if address != "" {
			if out, err := exec.Command("git", "-C", dir, "remote", "add", "origin", address).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
		}
		var out strings.Builder
		if err := writeLine(&out, dir, "go", "", false); err != nil {
			t.Fatal(err)
		}
		if text := out.String(); !strings.Contains(text, file) || !strings.Contains(text, "none yet: walk, deploy, undo") || !strings.Contains(text, "agenity mise run check") {
			t.Errorf("%q: %s", address, text)
		}
	}
	if err := writeLine(&strings.Builder{}, t.TempDir(), "", "", false); err == nil {
		t.Error("an empty folder without a stack got a line")
	}
}
