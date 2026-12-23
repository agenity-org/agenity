package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A person may start an agent in their home, and the state folder lies in it.
// The agent works in the home as before, and the container shows nothing of the
// state folder but what the agent needs.
func TestAHomeAsFolderShowsNothingOfTheState(t *testing.T) {
	for _, engine := range []string{"podman", "docker"} {
		t.Run(engine, func(t *testing.T) {
			home, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			bin, state := t.TempDir(), filepath.Join(home, ".local/state/chepherd")
			started := filepath.Join(bin, "started")
			t.Setenv("HOME", home)
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1") // look for no podman
			for path, body := range map[string]string{
				filepath.Join(bin, engine): "#!/bin/sh\ncase \"$1\" in\nrun) shift; printf '%s\\0' \"$@\" > '" + started + ".part'; mv '" + started + ".part' '" + started + "'; exec sleep 60 ;;\n" +
					"inspect) printf 'running\\t\\n' ;;\nesac\n",
				filepath.Join(state, "auth.printed"):              "hidden",
				filepath.Join(state, "vault.json"):                "hidden",
				filepath.Join(state, "vault.key"):                 "hidden",
				filepath.Join(state, "sessions/other/.mcp.json"):  "hidden",
				filepath.Join(state, "agents/other/home/session"): "hidden",
				filepath.Join(state, "workspaces/clone/README"):   "shown",
				filepath.Join(home, "repos/a/README"):             "shown",
				filepath.Join(home, ".local/state/other/file"):    "shown",
				filepath.Join(home, ".local/share/file"):          "shown",
			} {
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			r, err := New(state)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(r.Close)
			r.containerRuntime = map[string]ContainerRuntime{"podman": &PodmanRuntime{}, "docker": &DockerRuntime{}}[engine]
			r.spawner = &LocalRuntimeSpawner{cr: r.containerRuntime}

			for _, folder := range []string{home, filepath.Join(home, ".local/state"), home + "/"} {
				name := "in-" + filepath.Base(folder)
				if _, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "sovereign-shell", Cwd: folder}); err != nil {
					t.Fatal(err)
				}
				var args []string
				for limit := time.Now().Add(10 * time.Second); args == nil; time.Sleep(5 * time.Millisecond) {
					if b, err := os.ReadFile(started); err == nil {
						args = strings.Split(string(b), "\x00")
						_ = os.Remove(started)
					} else if time.Now().After(limit) {
						t.Fatal("no container was started")
					}
				}
				// read is what the container finds at a path below the folder.
				read := func(path string) string {
					at, from := "", ""
					for i, a := range args {
						if a != "-v" {
							continue
						}
						m := strings.Split(args[i+1], ":")
						if rel, err := filepath.Rel(m[1], path); err == nil && filepath.IsLocal(rel) && len(m[1]) > len(at) {
							at, from = m[1], filepath.Join(m[0], rel)
						}
					}
					b, _ := os.ReadFile(from)
					return string(b)
				}
				for _, path := range []string{"auth.printed", "vault.json", "vault.key", "sessions/other/.mcp.json", "agents/other/home/session"} {
					if read(filepath.Join(state, path)) != "" {
						t.Errorf("in %s: the container shows %s", folder, path)
					}
				}
				for _, path := range []string{filepath.Join(state, "workspaces/clone/README"), filepath.Join(home, ".local/state/other/file")} {
					if read(path) != "shown" {
						t.Errorf("in %s: the container does not show %s", folder, path)
					}
				}
				if read(filepath.Join(state, "sessions", name, ".mcp.json")) == "" {
					t.Errorf("in %s: the agent does not see its own settings", folder)
				}
				if folder != filepath.Join(home, ".local/state") && (read(filepath.Join(home, "repos/a/README")) != "shown" || read(filepath.Join(home, ".local/share/file")) != "shown") {
					t.Errorf("in %s: the rest of the home is not shown", folder)
				}
				if err := r.Stop(name); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
