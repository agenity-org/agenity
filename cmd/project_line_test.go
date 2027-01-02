package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/forge/forgetest"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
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
	kitstest.Needs(t, kits.Starts, "go")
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
	kitstest.Needs(t, kits.Starts)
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

// A project begins in a language that somebody has added, and without an answer it gets those that come along and reads so.
func TestAProjectBeginsInALanguageThatSomebodyAdded(t *testing.T) {
	if kits.All().Starts == nil {
		t.Skip("nobody runs the commands of a project here")
	}
	lake := kits.Own{Part: "lake", Projects: []string{"lake.toml"}, Tools: []kits.OwnTool{{Name: "lake", Version: "1.4"}},
		Commands: map[string]kits.OwnCommand{"setup": {Run: []string{"lake fetch"}}, "check": {Run: []string{"lake test"}, Needs: "setup"}}}
	for name, answers := range map[string]bool{"asked": true, "away": false} {
		t.Run(name, func(t *testing.T) {
			daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != runtime.KitsPath || r.Header.Get("Authorization") != "Bearer agent" {
					t.Errorf("it asks %s %s", r.Method, r.URL)
				}
				if !answers {
					http.Error(w, "Not now.", http.StatusInternalServerError)
					return
				}
				_ = json.NewEncoder(w).Encode(kits.Of(kits.Of(lake.Kit(nil)).For("lake"), starter()).Wire())
			}))
			defer daemon.Close()
			t.Setenv("CHEPHERD_MCP_URL", daemon.URL+"/mcp")
			t.Setenv("CHEPHERD_TOKEN", "agent")
			dir := t.TempDir()
			inGit(t, dir, "init", "-q")
			if err := os.WriteFile(filepath.Join(dir, "lake.toml"), []byte("name = pond\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			err := writeLine(&out, dir, "", "", false)
			if !answers {
				if text := fmt.Sprint(err, out.String()); !strings.Contains(text, "Agenity did not say what was chosen for this project") || !strings.Contains(text, "Not now.") {
					t.Errorf("it reads %s", text)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			text, err := os.ReadFile(filepath.Join(dir, kits.All().Starts.File))
			if err != nil || !strings.Contains(string(text), "lake fetch") || !strings.Contains(string(text), "lake test") || !strings.Contains(string(text), `lake = "1.4"`) {
				t.Errorf("its commands, %v:\n%s", err, text)
			}
		})
	}
}

// starter is the kit that runs the commands of a project in the image.
func starter() *kits.Kit {
	for _, id := range kits.Built.IDs() {
		if one, _ := kits.Built.Of(id); one.Starts != nil {
			return one
		}
	}
	return nil
}
