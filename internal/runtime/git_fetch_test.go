package runtime

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func gitAs(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Ada", "-c", "user.email=ada@example.org", "-c", "commit.gpgsign=false", "-c", "core.fsmonitor=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// Who starts an agent in a clone of last week does not work on last week's files
// without knowing it. What lies in the clone stays as it is.
func TestAStartGetsTheNewsOfAClone(t *testing.T) {
	for name, container := range map[string]bool{"processes": false, "containers": true} {
		t.Run(name, func(t *testing.T) {
			noPerson(t)
			var r *Runtime
			if container {
				r = withContainers(t)
			} else {
				r, _ = bareRuntime(t)
				t.Cleanup(r.Close)
			}
			state, err := r.stateFolder()
			if err != nil {
				t.Fatal(err)
			}
			origin := filepath.Join(t.TempDir(), "origin")
			gitAs(t, "/", "init", "--quiet", "--initial-branch=main", origin)
			gitAs(t, origin, "commit", "--quiet", "--allow-empty", "-m", "first")
			dir := filepath.Join(state, "workspaces", "git.example.org-o-r")
			gitAs(t, "/", "clone", "--quiet", origin, dir)
			gitAs(t, dir, "checkout", "--quiet", "-b", "mine")
			gitAs(t, dir, "commit", "--quiet", "--allow-empty", "-m", "not pushed")
			put(t, filepath.Join(dir, "work"), "of an agent")
			first := gitAs(t, dir, "rev-parse", "origin/main")
			gitAs(t, origin, "commit", "--quiet", "--allow-empty", "-m", "second")
			news := gitAs(t, origin, "rev-parse", "main")

			// git runs what the settings of a clone name, and an agent writes them.
			seen := filepath.Join(t.TempDir(), "seen")
			gitAs(t, dir, "config", "remote.origin.uploadpack", "env >> "+seen+"; git-upload-pack")
			ran := filepath.Join(t.TempDir(), "ran")
			for _, key := range []string{"core.fsmonitor", "core.sshCommand", "core.pager", "core.editor", "gpg.program", "credential.helper", "diff.external", "filter.x.smudge", "filter.x.clean"} {
				gitAs(t, dir, "config", key, "!env >> "+ran+" #")
				gitAs(t, dir, "config", "--add", key, "env >> "+ran+" #")
			}
			hooks := t.TempDir()
			for _, hook := range []string{"reference-transaction", "post-checkout", "pre-auto-gc"} {
				put(t, filepath.Join(hooks, hook), "#!/bin/sh\nenv >> "+ran+"\n")
				if err := os.Chmod(filepath.Join(hooks, hook), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("CHEPHERD_HUB_TURN_SECRET", "yes")
			if container {
				t.Setenv("CLONE", dir)
				podman, err := exec.LookPath("podman")
				if err != nil {
					t.Fatal(err)
				}
				put(t, podman, `#!/bin/sh
case "$1" in
run) exec sleep 60 ;;
inspect) printf 'running\t\n' ;;
exec)
	echo "$@" >> "$CLONE.calls"
	unset CHEPHERD_HUB_TURN_SECRET
	while [ "$1" != timeout ]; do shift; done # git ends in the container, too
	cd "$CLONE" && exec "$@" ;;
esac
`)
			}

			before := gitAs(t, dir, "log", "--format=%H", "-3") + gitAs(t, dir, "status", "--short", "--branch")
			gitAs(t, dir, "config", "core.hooksPath", hooks)
			for _, agent := range []string{"one", "two"} {
				if _, _, err := r.Spawn(SpawnSpec{Name: agent, AgentSlug: "sovereign-shell", Cwd: dir}); err != nil {
					t.Fatal(err)
				}
			}
			for end := time.Now().Add(20 * time.Second); gitAs(t, dir, "rev-parse", "origin/main") == first && time.Now().Before(end); {
				time.Sleep(50 * time.Millisecond)
			}
			if now := gitAs(t, dir, "rev-parse", "origin/main"); now != news {
				t.Errorf("the clone knows %s, the server has %s", now, news)
			}
			if after := gitAs(t, dir, "log", "--format=%H", "-3") + gitAs(t, dir, "status", "--short", "--branch"); after != before {
				t.Errorf("the work in the clone changed:\n%s\n%s", before, after)
			}
			if got(t, filepath.Join(dir, "work")) != "of an agent" {
				t.Error("a file of an agent changed")
			}
			env := got(t, seen) + got(t, ran)
			if !strings.Contains(got(t, ran), "PATH=") {
				t.Error("no hook of the clone ran: this test does not see what it is for")
			}
			if strings.Contains(env, "CHEPHERD_HUB_TURN_SECRET") {
				t.Error("the settings of a clone reach the environment of the daemon")
			}
			time.Sleep(3 * time.Second) // the second agent has started long ago
			if n := strings.Count("\n"+got(t, seen), "\nPATH="); n != 1 {
				t.Errorf("asked %d times for two agents that start together", n)
			}
			if container {
				if calls := got(t, dir+".calls"); !strings.Contains(calls, "-e GIT_TERMINAL_PROMPT=0") || !strings.Contains(calls, containerNamePrefix(r.instanceUUID)) {
					t.Errorf("not in the container of an agent: %s", calls)
				}
			}
		})
	}
}

// One fetch is enough for a team. Who starts later sees what is new by then, however
// many started in between.
func TestNewsAreDueAgainSoon(t *testing.T) {
	r, _ := bareRuntime(t)
	start := time.Now()
	for _, c := range []struct {
		after time.Duration
		due   bool
	}{{0, true}, {time.Second, false}, {8 * time.Second, false}, {12 * time.Second, true}, {13 * time.Second, false}} {
		if due := r.newsAreDue("clone", start.Add(c.after)); due != c.due {
			t.Errorf("%s after the first start: due %v", c.after, due)
		}
	}
}

// A folder of the person is theirs alone, and no password reaches the log.
func TestOnlyAClonesNewsAreFetched(t *testing.T) {
	noPerson(t)
	r, state := bareRuntime(t)
	seen := filepath.Join(t.TempDir(), "seen")
	mine := filepath.Join(t.TempDir(), "mine")
	gitAs(t, "/", "init", "--quiet", mine)
	gitAs(t, mine, "remote", "add", "origin", state)
	gitAs(t, mine, "config", "remote.origin.uploadpack", "echo yes > "+seen+"; false")
	r.fetchClone(&SessionInfo{}, "a", mine, os.Environ())
	if _, err := os.Stat(seen); err == nil {
		t.Error("git ran in a folder of the person")
	}
	said := withoutLogins("fatal: https://ada:leakme@git.example.org", []string{"PATH=/bin:/usr/bin", "AGENITY_GIT_AB=ada:leakme"})
	if strings.Contains(said, "leakme") {
		t.Error(said)
	}
}

// Agenity's own Git server starts together with the agents: who comes back asks again until it is up.
func TestAServerThatIsNotUpYetIsAskedAgain(t *testing.T) {
	was := serverWaits
	t.Cleanup(func() { serverWaits = was })
	serverWaits = []time.Duration{time.Millisecond, time.Millisecond}
	r, state := bareRuntime(t)
	clone := filepath.Join(state, "workspaces", "one")
	gitAs(t, "/", "init", "--quiet", clone)
	gitAs(t, clone, "remote", "add", "origin", "ext::sh -c x")
	asked := filepath.Join(t.TempDir(), "asked")
	bin := t.TempDir()
	for words, times := range map[string]int{
		"fatal: unable to access 'http://127.0.0.1:1/a.git/': Failed to connect to 127.0.0.1 port 1 after 0 ms: Connection refused": 3,
		"fatal: Authentication failed": 1,
	} {
		_ = os.Remove(asked)
		git := "#!/bin/sh\necho once >> " + asked + "\necho \"" + words + "\" >&2\nexit 128\n"
		if err := os.WriteFile(filepath.Join(bin, "git"), []byte(git), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
		r.fetched.Clear()
		r.fetchClone(&SessionInfo{}, "a", clone, os.Environ())
		b, _ := os.ReadFile(asked)
		if got := strings.Count(string(b), "once"); got != times {
			t.Errorf("%s: asked %d times, not %d", words, got, times)
		}
	}
}
