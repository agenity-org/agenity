package runtime

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	gitea "github.com/agenity-org/agenity/connectors/gitea/server"
	"github.com/agenity-org/agenity/internal/runtime/giteatest"
)

// laidOut puts the folders of a printed installation where roots says. A line "=== <root>/<path> <mode>" begins each folder and file, and
// what stands below it is its content with one more line end, as base64 where the line says so.
func laidOut(t *testing.T, name string, roots map[string]string, says ...string) {
	t.Helper()
	all := "\n" + strings.TrimSuffix(content(filepath.Join("..", "..", "connectors", "gitea", "server", "testdata", name)), "\n")
	parts, put := strings.Split(all, "\n=== ")[1:], strings.NewReplacer(says...)
	if len(parts) == 0 {
		t.Fatalf("%s is empty", name)
	}
	for _, part := range parts {
		head, text, _ := strings.Cut(part, "\n")
		is := strings.Fields(head)
		root, path, _ := strings.Cut(is[0], "/")
		at, mode := filepath.Join(roots[root], path), must1(strconv.ParseUint(is[1], 8, 32))(t)
		if strings.HasSuffix(path, "/") {
			if err := os.MkdirAll(at, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		b := []byte(put.Replace(text))
		if len(is) == 3 {
			b = must1(base64.StdEncoding.DecodeString(text))(t)
		}
		if err := os.WriteFile(at, b, fs.FileMode(mode)); err != nil {
			t.Fatal(err)
		}
	}
}

// allBelow are the files below a folder, with what is in them.
func allBelow(t *testing.T, folder string) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			all[strings.TrimPrefix(path, folder)] = content(path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// An installation with two projects, as the version before the Git server became a connector left it, gets this version. Nobody does
// anything: each project has its address, its commits and a login that is good there, and a new project can be made beside them.
func TestTheProjectsOfTodayGoOnAfterTheUpdate(t *testing.T) {
	for _, form := range []string{"program", "container"} {
		t.Run(form, func(t *testing.T) {
			withGrace(t, 0)
			state, podman, owner, its := t.TempDir(), t.TempDir(), gitea.Owner, "built-in-git/repositories"
			roots := map[string]string{"state": state, "podman": podman}
			if form == "program" {
				withStandInGitea(t)
				t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
				laidOut(t, "installation-program.txt", roots, "{{state}}", state, "{{port}}", strconv.Itoa(gitea.FirstPort))
			} else {
				ip := containerAddress(t)
				laidOut(t, "installation-container.txt", roots, "{{state}}", state, "{{ip}}", ip)
				h := giteatest.Open(filepath.Join(podman, "gitea.json"), gitea.AdminUser, "")
				h.URL = fmt.Sprintf("http://%s:%d", ip, gitea.Port)
				inAStandInContainer(t, podman, state, ip, h)
				owner, its = gitea.AdminUser, "embedded-gitea/data/git/repositories"
			}
			repositories := filepath.Join(state, its)
			logins := content(filepath.Join(state, strings.Split(its, "/")[0], "logins.json"))
			label, git, setup := content(filepath.Join(podman, "label")), allBelow(t, repositories), content(filepath.Join(state, "setup.json"))
			projects := projectsOf(t, state)
			if len(projects) != 2 || len(git) == 0 {
				t.Fatalf("the installation has %d projects and %d files of git", len(projects), len(git))
			}

			r := must1(New(state))(t)
			t.Cleanup(func() { r.endBuiltInGit(); r.Close(); gitTrouble.Store("") })
			r.StartBuiltInGit(false)
			select {
			case <-r.gitServerEnded:
			case <-time.After(time.Minute):
				t.Fatalf("it does not start: %q. podman was asked:\n%s", gitTrouble.Load(), content(filepath.Join(podman, "calls")))
			}

			if is := gitServerHere(state); is.ID != "gitea" || is.why != "" {
				t.Errorf("the Git server is %q: %s", is.ID, is.why)
			}
			for name, at := range projects {
				short := strings.TrimPrefix(name, "embedded-")
				if BuiltInGitRests(at) != "" || BuiltInGitSilent(at) == "" && !IsBuiltInGit(at) {
					t.Errorf("%s is not served: %s", at, BuiltInGitRests(at))
				}
				user, token, err := builtInLoginAt(state, at)
				if err != nil || user != "agenity-"+short || !strings.Contains(logins, `"`+token+`"`) {
					t.Fatalf("the login of %s is another one, of %q: %v", short, user, err)
				}
				server, path, _ := strings.Cut(strings.TrimSuffix(at, ".git"), "/"+owner+"/")
				req := must1(http.NewRequest(http.MethodGet, server+"/api/v1/repos/"+owner+"/"+path, nil))(t)
				req.SetBasicAuth(user, token)
				answer := must1(http.DefaultClient.Do(req))(t)
				answer.Body.Close()
				if answer.StatusCode != http.StatusOK {
					t.Errorf("with its login %s answers %s", at, answer.Status)
				}
				made := must1(EnsureBuiltInGit(state, short))(t)
				if made.Made || made.Address != at {
					t.Errorf("%s is %+v now, and was at %s", short, made, at)
				}
				log := exec.Command("git", "--git-dir", filepath.Join(repositories, owner, short+".git"), "log", "--format=%s", "main")
				if said, err := log.CombinedOutput(); err != nil || string(said) != "The work of "+short+"\n" {
					t.Errorf("the commits of %s: %v %s", short, err, said)
				}
			}
			for name, was := range git {
				if is := content(filepath.Join(repositories, name)); is != was {
					t.Errorf("%s was %q and is %q", name, was, is)
				}
			}
			if now := projectsOf(t, state); fmt.Sprint(now) != fmt.Sprint(projects) {
				t.Errorf("the projects were %v and are %v", projects, now)
			}
			if now := content(filepath.Join(state, "setup.json")); now != setup {
				t.Errorf("the first steps were %s and are %s", setup, now)
			}
			if calls := content(filepath.Join(podman, "calls")); strings.Contains(calls, " run -d ") || strings.Contains(calls, " rm -f chepherd-gitea") || content(filepath.Join(podman, "label")) != label {
				t.Errorf("its container was made again:\n%s", calls)
			}
			if made := must1(EnsureBuiltInGit(state, "garden"))(t); !made.Made || !strings.HasSuffix(made.Address, "/"+owner+"/garden.git") {
				t.Errorf("a new project is %+v", made)
			}
		})
	}
}

// projectsOf are the names of all projects in a state folder, each with its address.
func projectsOf(t *testing.T, state string) map[string]string {
	t.Helper()
	var all map[string]struct{ Address string }
	if err := json.Unmarshal([]byte(content(filepath.Join(state, "projects.json"))), &all); err != nil {
		t.Fatal(err)
	}
	at := map[string]string{}
	for name, p := range all {
		at[name] = p.Address
	}
	return at
}
