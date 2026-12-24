package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCutUserPart(t *testing.T) {
	for _, tc := range []struct{ address, clean, user, password string }{
		{"https://ada:secret@host/o/r.git", "https://host/o/r.git", "ada", "secret"},
		{"http://ada:secret@10.0.0.2:3000/o/r", "http://10.0.0.2:3000/o/r", "ada", "secret"},
		{"HTTPS://ada:secret@host/o/r", "HTTPS://host/o/r", "ada", "secret"},
		{"https://TOKEN@host/o/r", "https://host/o/r", "TOKEN", ""},
		{"https://:TOKEN@host/o/r", "https://host/o/r", "", "TOKEN"},
		{"https://ada:a%40b%2Fc+d@host/o/r", "https://host/o/r", "ada", "a@b/c+d"},
		{"https://ada:100%@host/o/r", "https://host/o/r", "ada", "100%"},
		{"https://ada:a:b@c@host/o/r", "https://host/o/r", "ada", "a:b@c"},
		{"https://ada:a/b#c?d@host/o/r", "https://host/o/r", "ada", "a/b#c?d"},
		{"https://ada:secret@host", "https://host", "ada", "secret"},
		{"github:https://ada:secret@host/o/r", "github:https://host/o/r", "ada", "secret"},
		// An @ behind the host is none of ours.
		{"https://ghp_" + strings.Repeat("x", 36) + "@host/o/r", "https://host/o/r", "", "ghp_" + strings.Repeat("x", 36)},
		{"https://" + strings.Repeat("a", 40) + ":x-oauth-basic@host/o/r", "https://host/o/r", "", strings.Repeat("a", 40)},
		{"https://ada:secret@host/o/r@v1", "https://host/o/r@v1", "ada", "secret"},
		{"https://host/@scope/r?q=a@b", "https://host/@scope/r?q=a@b", "", ""},
		{"https://host:8443/o/r@v1", "https://host:8443/o/r@v1", "", ""},
		{"https://[::1]:3000/o/r@v1", "https://[::1]:3000/o/r@v1", "", ""},
		// The user of ssh is no secret, and nothing works without it.
		{"git@host:o/r.git", "git@host:o/r.git", "", ""},
		{"ssh://git@host:22/o/r.git", "ssh://git@host:22/o/r.git", "", ""},
		{"git+ssh://git@host/o/r.git", "git+ssh://git@host/o/r.git", "", ""},
		{"ssh://git:secret@host/o/r.git", "ssh://git@host/o/r.git", "", ""},
		{"/home/ada/o@r", "/home/ada/o@r", "", ""},
		{"embedded", "embedded", "", ""},
		{"", "", "", ""},
	} {
		clean, user, password := CutUserPart(tc.address)
		if clean != tc.clean || user != tc.user || password != tc.password {
			t.Errorf("%s: %q, %q, %q; want %q, %q, %q", tc.address, clean, user, password, tc.clean, tc.user, tc.password)
		}
		if again := WithoutUser(clean); again != clean {
			t.Errorf("%s: a second cut gives %s", clean, again)
		}
	}
}

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func got(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const oldConfig = "[remote \"origin\"]\n\turl = http://chepherd-admin:leakme@10.0.0.2:3000/chepherd-admin/demo.git\n"

// An agent can turn .git of its folder into a link to another repository.
func TestPrepareCloneFollowsNoLinkOut(t *testing.T) {
	own, clone := t.TempDir(), t.TempDir()
	put(t, filepath.Join(own, ".git", "config"), oldConfig)
	if err := os.Symlink(filepath.Join(own, ".git"), filepath.Join(clone, ".git")); err != nil {
		t.Fatal(err)
	}
	if _, err := prepareClone(t.TempDir(), clone); err == nil {
		t.Error("no error")
	}
	if c := got(t, filepath.Join(own, ".git", "config")); c != oldConfig {
		t.Errorf("another repository was changed: %s", c)
	}
	if exists(filepath.Join(own, ".git", "info")) {
		t.Error("another repository got an exclude file")
	}
}

// A folder keeps the name that an earlier version gave it, with its work. While
// that name holds a password, each start says so, once, and without the password.
func TestFolderNamedAfterAPassword(t *testing.T) {
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	state := t.TempDir()
	const clean = "https://git.example.org/o/r.git"
	names := map[string]string{ // name of the folder → address in its settings
		SanitizeID("https://ada:leakme@git.example.org/o/r.git"):                    "https://ada:leakme@git.example.org/o/r.git",
		SanitizeID("gitea:https://ada:leakme@git.example.org/o/r.git"):              "https://ada:leakme@git.example.org/o/r.git",
		SanitizeID("https://ada:leakme%40x@git.example.org/o/r.git"):                clean, // cleaned before
		SanitizeID("https://leakme" + strings.Repeat("0", 40) + "@git.example.org"): "https://leakme" + strings.Repeat("0", 40) + "@git.example.org",
	}
	for name, address := range names {
		put(t, filepath.Join(state, "workspaces", name, ".git", "config"), "[remote \"origin\"]\n\turl = "+address+"\n")
		put(t, filepath.Join(state, "workspaces", name, "work.txt"), name)
	}
	for name, address := range map[string]string{ // nothing to say
		SanitizeID(clean): clean,
		SanitizeID("https://ada@bitbucket.org/o/r.git"): "https://ada@bitbucket.org/o/r.git",
		"embedded-demo": "http://chepherd-admin:leakme@10.0.0.2:3000/chepherd-admin/demo.git",
	} {
		put(t, filepath.Join(state, "workspaces", name, ".git", "config"), "[remote \"origin\"]\n\turl = "+address+"\n")
	}
	for _, when := range []string{"first", "second"} {
		r, err := New(state)
		if err != nil {
			t.Fatal(err)
		}
		events := r.Events(0)
		if len(events) != len(names) {
			t.Errorf("%s start: %d events, want %d", when, len(events), len(names))
		}
		for _, e := range events {
			if !strings.Contains(e.Body, " https://git.example.org") || !strings.Contains(e.Body, "-git-example-org") || strings.Contains(e.Body, "leakme") || strings.Contains(e.Body, "ada") {
				t.Errorf("%s start: the event says %s", when, e.Body)
			}
		}
		for name := range names {
			if w := got(t, filepath.Join(state, "workspaces", name, "work.txt")); w != name {
				t.Errorf("%s start: the work is %q", when, w)
			}
			if c := got(t, filepath.Join(state, "workspaces", name, ".git", "config")); strings.Contains(c, "leakme") {
				t.Errorf("%s start: the settings are %q", when, c)
			}
		}
	}
}
