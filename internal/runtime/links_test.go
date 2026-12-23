package runtime

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestFollow(t *testing.T) {
	r := withContainers(t)
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	state, err := r.stateFolder()
	if err != nil {
		t.Fatal(err)
	}
	// Two agents: the folder of one holds the folder of the other.
	wide, narrow, home := filepath.Join(top, "wide"), filepath.Join(top, "wide/narrow"), filepath.Join(state, "agents/a/home")
	for _, dir := range []string{narrow, filepath.Join(top, "outside"), filepath.Join(home, "kept"), filepath.Join(state, "workspaces/one"), filepath.Join(state, "workspaces/two")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.worksIn(wide); err != nil {
		t.Fatal(err)
	}
	if err := r.worksIn(narrow); err != nil {
		t.Fatal(err)
	}
	for path, to := range map[string]string{
		"person":           wide, // the person's own links
		"outside/link":     "../wide",
		"wide/here":        "file",
		"wide/up":          "../outside",
		"wide/out-back":    "../outside/link/file",
		"wide/in":          narrow,
		"wide/loop":        "loop",
		"wide/two":         "up",
		"wide/state":       state,
		"wide/dots":        "narrow/../../outside",
		"wide/narrow/up":   "../file",
		"wide/narrow/here": filepath.Join(narrow, "file"),
		"wide/narrow/own":  ".",
	} {
		link(t, to, filepath.Join(top, path))
	}
	link(t, "/home/agent/kept", filepath.Join(home, "seen"))
	link(t, "/home/agent/../../etc", filepath.Join(home, "etc"))
	link(t, "../../b/home", filepath.Join(home, "other"))
	link(t, "../two", filepath.Join(state, "workspaces/one/two"))
	link(t, filepath.Join(state, "auth.printed"), filepath.Join(state, "workspaces/one/token"))

	for path, want := range map[string]string{ // "" is refused
		"/":                                   "/",
		top + "/none/at/all":                  top + "/none/at/all",
		top + "/person/file":                  wide + "/file",
		top + "/person/up/file":               "",
		top + "/outside/link/here":            wide + "/file",
		wide + "/":                            wide,
		wide + "/here":                        wide + "/file",
		wide + "/up":                          "",
		wide + "/up/new/file":                 "",
		wide + "/up/../wide/file":             wide + "/up/../wide/file", // cleaned before it is followed
		wide + "/out-back":                    wide + "/file",
		wide + "/in/file":                     narrow + "/file",
		wide + "/two":                         "",
		wide + "/state/auth.printed":          "",
		wide + "/dots":                        "",
		wide + "/dots/link/file":              wide + "/file",
		narrow + "/up":                        "",
		narrow + "/here":                      narrow + "/file",
		narrow + "/own/own/here":              narrow + "/file",
		home + "/seen/file":                   home + "/kept/file",
		home + "/etc/passwd":                  "",
		home + "/other/file":                  "",
		state + "/workspaces/one/two/file":    "",
		state + "/workspaces/one/token":       "",
		state + "/workspaces/one/file":        state + "/workspaces/one/file",
		state + "/agents/../auth.printed":     state + "/auth.printed",
		"/" + top + "//person/./narrow//here": narrow + "/file",
	} {
		got, err := r.follow(path)
		if want == "" {
			if !errors.Is(err, errLeadsOut) {
				t.Errorf("%s leads to %q (%v) and is not refused", path, got, err)
			}
			continue
		}
		if err != nil || got != filepath.Clean(want) {
			t.Errorf("%s leads to %q (%v), want %s", path, got, err, want)
		}
	}
	if _, err := r.follow(wide + "/loop"); err == nil || errors.Is(err, errLeadsOut) {
		t.Errorf("a link to itself: %v", err)
	}
	for path, want := range map[string]bool{wide + "/x": true, top + "/person/new/folder": true, wide + "/up": true, top + "/outside": false, home: true, state: false, state + "/workspaces/one": true, state + "/workspaces": false} {
		if got := r.AgentsWrite(path); got != want {
			t.Errorf("agents write in %s: %v", path, got)
		}
	}
}

// The agent in the container is another user, and reads its files all the same.
func TestTheFilesInAHomeAreForTheAgent(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	r := withContainers(t)
	home, err := r.containerRuntime.AgentHomeDir("a", r.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	r.giveFiles("test", "a", home, map[string]string{".gemini/settings.json": "{}", "x/../../out": "{}"})
	if _, err := os.Stat(filepath.Join(filepath.Dir(home), "out")); err == nil {
		t.Error("a file beside the home was written")
	}
	is, err := os.Stat(filepath.Join(home, ".gemini/settings.json"))
	if err != nil || is.Mode().Perm() != 0o644 {
		t.Errorf("%v, %v", is, err)
	}
}
