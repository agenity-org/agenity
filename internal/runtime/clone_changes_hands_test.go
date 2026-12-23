package runtime

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// With podman and a daemon directly on the machine, a clone belongs to the
// agents' user after the first start. The daemon is another user from then on.

// The next agent starts there all the same: the container goes into the folder,
// not the program that starts the container.
func TestAgentStartsWhereTheDaemonCannotGo(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can go everywhere")
	}
	for _, engine := range []string{"podman", "docker"} {
		t.Run(engine, func(t *testing.T) {
			bin, state := t.TempDir(), t.TempDir()
			started := filepath.Join(bin, "started")
			put(t, filepath.Join(bin, engine), "#!/bin/sh\n[ \"$1\" = run ] || exit 0\n{ pwd; printf '%s\\n' \"$@\"; } > '"+started+".part'\nmv '"+started+".part' '"+started+"'\nexec sleep 30\n")
			if err := os.Chmod(filepath.Join(bin, engine), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1") // look for no podman
			r, err := New(state)
			if err != nil {
				t.Fatal(err)
			}
			r.containerRuntime = map[string]ContainerRuntime{"podman": &PodmanRuntime{}, "docker": &DockerRuntime{}}[engine]
			r.spawner = &LocalRuntimeSpawner{cr: r.containerRuntime}

			clone := filepath.Join(state, "workspaces", "clone")
			put(t, filepath.Join(clone, "README"), "")
			if err := os.Chmod(clone, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(clone, 0o700) })

			if _, _, err := r.Spawn(SpawnSpec{Name: "second", AgentSlug: "sovereign-shell", Cwd: clone}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = r.Stop("second") })
			for limit := time.Now().Add(10 * time.Second); !exists(started); time.Sleep(5 * time.Millisecond) {
				if time.Now().After(limit) {
					t.Fatal("no container was started")
				}
			}
			lines := strings.Split(got(t, started), "\n")
			if lines[0] == clone {
				t.Error("the client of the container runs in the clone")
			}
			if i := slices.Index(lines, "--workdir"); i < 0 || lines[i+1] != clone {
				t.Errorf("the container does not begin in %s: %q", clone, lines)
			}
			if _, info := r.Get("second"); info.Cwd != clone {
				t.Errorf("the folder of the agent is %s, want %s", info.Cwd, clone)
			}
		})
	}
}

// Podman gives a folder to the agents' user when the daemon made it, whatever
// the state folder is called, and never one of the person's own. An agent can
// put a link to one into its clone.
func TestOnlyTheDaemonsClonesChangeHands(t *testing.T) {
	bin, home := t.TempDir(), t.TempDir()
	state := filepath.Join(home, "any-name")
	put(t, filepath.Join(bin, "podman"), "#!/bin/sh\nexit 0\n")
	if err := os.Chmod(filepath.Join(bin, "podman"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "")
	r, err := New(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{state + "/workspaces/clone/sub", state + "/workspaces-mine/x", home + "/repos/demo", home + "/state/chepherd/workspaces/demo"} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for link, to := range map[string]string{state + "/workspaces/clone/out": home + "/repos/demo", home + "/short": state} {
		if err := os.Symlink(to, link); err != nil {
			t.Fatal(err)
		}
	}
	for cwd, want := range map[string]string{
		state + "/workspaces/clone":              ":rw,U",
		state + "/workspaces/clone/sub":          ":rw,U",
		home + "/short/workspaces/clone":         ":rw,U",
		state + "/workspaces/clone/out":          ":rw",
		state + "/workspaces":                    ":rw",
		state + "/workspaces/../workspaces-mine": ":rw",
		state + "/workspaces-mine/x":             ":rw",
		home + "/repos/demo":                     ":rw",
		home + "/state/chepherd/workspaces/demo": ":rw", // not of this daemon
	} {
		args, _ := r.containerRuntime.SpawnArgs("worker", state+"/agents/worker/home", "", cwd, []Mount{{cwd, cwd, "rw"}}, []string{"sh"}, nil)
		if mount := cwd + ":" + cwd + want; !slices.Contains(args, mount) {
			t.Errorf("no mount %s in %q", mount, args)
		}
	}
}

// The daemon reads the address and the branch of a clone that is not its own any
// more. So a clone is open, and the folder around it is closed for other users.
func TestCleanStateOpensTheClonesForTheDaemonOnly(t *testing.T) {
	state := t.TempDir()
	workspaces := filepath.Join(state, "workspaces")
	put(t, filepath.Join(workspaces, "clone", ".git", "config"), "")
	if err := os.Chmod(filepath.Join(workspaces, "clone"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := CleanState(state); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]os.FileMode{workspaces: 0o700, filepath.Join(workspaces, "clone"): 0o755} {
		if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != want {
			t.Errorf("%s: %v, %v; want %v", path, fi.Mode().Perm(), err, want)
		}
	}
}

// Where the daemon cannot read the settings of a clone, its own list tells which
// login its agents get, and never the name of the folder.
func TestPushRightInACloneThatCannotBeRead(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read everything")
	}
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	state := t.TempDir()
	r, err := New(state)
	if err != nil {
		t.Fatal(err)
	}
	server := &GitProvider{ID: "gitea:https://git.example.org", Kind: GitProviderGitea, RepoURL: "https://git.example.org", Token: "stored"}
	if err := SaveGitProviders(state, []*GitProvider{server}); err != nil {
		t.Fatal(err)
	}
	if _, err := cloneServers(state, "listed", nil, "https://git.example.org"); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][]string{
		"embedded-demo":                {"AGENITY_GIT_BUILTIN=chepherd-admin:made-up"},
		"listed":                       {server.login().env()},
		"https---git-example-org-o-r":  nil,
		"https---git-example-org2-o-r": nil,
		"http---10-0-0-3-3000-o-r":     nil,
	} {
		dir := filepath.Join(state, "workspaces", name)
		put(t, filepath.Join(dir, ".git", "config"), "")
		if err := os.Chmod(filepath.Join(dir, ".git", "config"), 0); err != nil {
			t.Fatal(err)
		}
		if env := r.prepareWorkspace(dir); name == "embedded-demo" && env != nil {
			t.Errorf("%s: %q, but there is no Gitea", name, env)
		}
		put(t, filepath.Join(state, "embedded-gitea", "credentials.json"), `{"clone_url_base":"http://10.0.0.2:3000","admin_pass":"made-up"}`)
		if env := r.prepareWorkspace(dir); !slices.Equal(env, want) {
			t.Errorf("%s: %q, want %q", name, env, want)
		}
		if err := os.Remove(filepath.Join(state, "embedded-gitea", "credentials.json")); err != nil {
			t.Fatal(err)
		}
	}
}
