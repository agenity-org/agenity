package runtime

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/forge/forgetest"
)

// What an earlier version left in the state folder, with a password in the
// addresses. All of it is made up.

func TestGitServersFromBeforeLoseThePassword(t *testing.T) {
	forgetest.Needs(t, "github", "gitlab", "bitbucket")
	const address = "https://ada:leakme-typed@git.example.org"
	token := "leakme" + strings.Repeat("0", 40)
	state := t.TempDir()
	if err := SaveGitProviders(state, []*GitProvider{
		{ID: "gitea:" + address, Kind: GitProviderGitea, RepoURL: address, DisplayName: address},
		{ID: "gitlab:" + address, Kind: GitProviderGitLab, RepoURL: address, DisplayName: "mine", Token: "stored"},
		{ID: "github:https://" + token + "@github.com", Kind: GitProviderGitHub, RepoURL: "https://" + token + "@github.com", DisplayName: "hub"},
		// The same server twice, once without the password: the later one stays.
		{ID: "bitbucket:" + address, Kind: GitProviderBitbucket, RepoURL: address, DisplayName: address},
		{ID: "bitbucket:https://git.example.org", Kind: GitProviderBitbucket, RepoURL: "https://git.example.org", DisplayName: "new", Token: "new"},
		{ID: "embedded", Kind: GitProviderEmbedded, DisplayName: "crew"},
	}); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{ // id → address, name, token
		"gitea:https://git.example.org":     "https://git.example.org https://git.example.org leakme-typed",
		"gitlab:https://git.example.org":    "https://git.example.org mine stored",
		"github:https://github.com":         "https://github.com hub " + token,
		"bitbucket:https://git.example.org": "https://git.example.org new new",
		"embedded":                          " crew ",
	}
	for _, when := range []string{"first", "second"} {
		got, err := LoadGitProviders(state)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(want) {
			t.Errorf("%s time: %d git servers, want %d", when, len(got), len(want))
		}
		for _, p := range got {
			if s := p.RepoURL + " " + p.DisplayName + " " + p.Token; s != want[p.ID] {
				t.Errorf("%s time: %s is %q, want %q", when, p.ID, s, want[p.ID])
			}
		}
		b, err := os.ReadFile(gitProvidersPath(state))
		if err != nil || strings.Contains(string(b), "leakme") {
			t.Errorf("%s time: the file still has it (%v): %s", when, err, b)
		}
	}
}

func TestSessionFilesFromBeforeLoseThePassword(t *testing.T) {
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	state := t.TempDir()
	sessions := filepath.Join(state, "sessions")
	if err := os.MkdirAll(sessions, 0o700); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(sessions, "worker-1.json")
	files := map[string]string{
		old:                                      `{"id":"worker-1","total_bytes":9007199254740993,"github_url":"http://chepherd-admin:leakme@10.0.0.2:3000/chepherd-admin/demo","repo_url":"http://chepherd-admin:leakme@10.0.0.2:3000/chepherd-admin/demo"}`,
		filepath.Join(sessions, "worker-2.json"): `{"id":"worker-2","repo_url":"https://github.com/o/r"}`,
		filepath.Join(sessions, "worker-3.json"): `not json, leakme@ `,
	}
	for path, body := range files {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := New(state); err != nil {
		t.Fatal(err)
	}
	for path, body := range files {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if path != old {
			if string(b) != body {
				t.Errorf("%s was changed: %s", path, b)
			}
			continue
		}
		var rec struct {
			ID         string
			TotalBytes int64  `json:"total_bytes"`
			GitHubURL  string `json:"github_url"`
			RepoURL    string `json:"repo_url"`
		}
		if err := json.Unmarshal(b, &rec); err != nil {
			t.Fatal(err)
		}
		const clean = "http://10.0.0.2:3000/chepherd-admin/demo"
		if rec.ID != "worker-1" || rec.TotalBytes != 9007199254740993 || rec.GitHubURL != clean || rec.RepoURL != clean {
			t.Errorf("the session file is now %s", b)
		}
		if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("mode %v, %v", fi.Mode(), err)
		}
	}
}

// .mcp.json holds the daemon's token. Without containers the agent is the same
// user as the daemon. In a container it is another one, which has to read the
// file; there the folder above keeps the other users of the machine out.
func TestToolSettingsAreReadableOnlyWhereTheyMustBe(t *testing.T) {
	for _, tc := range []struct {
		runtime      ContainerRuntime
		folder, file os.FileMode
	}{
		{&BareExecRuntime{}, 0o700, 0o600},
		{&PodmanRuntime{}, 0o755, 0o644},
		{&DockerRuntime{}, 0o755, 0o644},
	} {
		t.Run(tc.runtime.Name(), func(t *testing.T) {
			t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
			state := t.TempDir()
			r, err := New(state)
			if err != nil {
				t.Fatal(err)
			}
			r.containerRuntime = tc.runtime
			// One that an earlier version left.
			path := filepath.Join(state, "sessions", "worker", ".mcp.json")
			if err := os.Mkdir(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, _, err := r.writeMCPConfig("worker", "worker", t.TempDir()); err != nil {
				t.Fatal(err)
			}
			for p, want := range map[string]os.FileMode{path: tc.file, filepath.Dir(path): tc.folder, filepath.Join(state, "sessions"): 0o700} {
				if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != want {
					t.Errorf("%s has mode %v (%v), want %v", p, fi.Mode().Perm(), err, want)
				}
			}
		})
	}
}
