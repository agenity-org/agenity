// internal/runtime/repo_url_test.go — pins the lossless-repo-URL contract.
//
// Root cause (operator-reported): sessions returned github_url/repo_url = null,
// so the dashboard decoded the repo from the cwd-encoded path — lossy, because
// the encoding flattens `/ . :` → `-` and (pre-fix) didn't strip `.git`. The
// fix stores the spawn's clone_url ON the session (SessionInfo.RepoURL,
// json:"repo_url,omitempty") BEFORE it's lost to cwd-encoding.
//
// These tests assert (1) the SpawnSpec.RepoURL → SessionInfo.RepoURL
// normalization (ssh→https, .git stripped) and (2) that the field marshals to
// the `repo_url` JSON key the dashboard reads.
package runtime

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// TestRepoURL_Marshal confirms RepoURL surfaces under the `repo_url` JSON key
// (and is omitted when empty) — the exact key CalmInspector.svelte prefers.
func TestRepoURL_Marshal(t *testing.T) {
	t.Parallel()

	withURL := SessionInfo{Name: "w1", RepoURL: "https://github.com/ping-cash/ping-cash"}
	b, err := json.Marshal(withURL)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got["repo_url"] != "https://github.com/ping-cash/ping-cash" {
		t.Errorf("repo_url = %v, want https://github.com/ping-cash/ping-cash", got["repo_url"])
	}

	// Empty RepoURL must be omitted (omitempty) so we never emit repo_url:"".
	empty := SessionInfo{Name: "w2"}
	be, _ := json.Marshal(empty)
	var gotEmpty map[string]any
	_ = json.Unmarshal(be, &gotEmpty)
	if _, present := gotEmpty["repo_url"]; present {
		t.Errorf("repo_url present on empty SessionInfo = %v, want omitted", gotEmpty["repo_url"])
	}
}

// TestRepoURL_NormalizesCloneURL pins the spawn-time normalization that Spawn
// applies to SpawnSpec.RepoURL (githubFromGitURL): ssh/https variants collapse
// to the canonical https form and the trailing .git is stripped. This is the
// transform that makes the dashboard REPO link exact (not .../git, not x/y).
func TestRepoURL_NormalizesCloneURL(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in, want string
	}{
		{"https://github.com/ping-cash/ping-cash.git", "https://github.com/ping-cash/ping-cash"},
		{"https://github.com/ping-cash/ping-cash", "https://github.com/ping-cash/ping-cash"},
		{"git@github.com:ping-cash/ping-cash.git", "https://github.com/ping-cash/ping-cash"},
		{"ssh://git@github.com/ping-cash/ping-cash.git", "https://github.com/ping-cash/ping-cash"},
		// Non-github remote (gitea/gitlab): returned raw (minus .git) so the
		// dashboard link still works.
		{"https://gitea.example.com/team/repo.git", "https://gitea.example.com/team/repo"},
	}
	for _, c := range cases {
		if got := githubFromGitURL(c.in); got != c.want {
			t.Errorf("githubFromGitURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestNormalizeRepoURL pins the #1 serve-time normalization: ssh→https for
// ANY host, strip .git + trailing slash, and — critically — preserve the
// EXACT owner/repo for dashed names (ping-cash/ping-cash) where cwd-decode
// would mis-split to ping-cash-ping/cash. normalizeRepoURL never touches
// cwd; it normalizes the on-disk remote so the exact repo survives.
func TestNormalizeRepoURL(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in, want string
	}{
		// The exact reported failure: dashed owner AND repo, lossless.
		{"https://github.com/ping-cash/ping-cash.git", "https://github.com/ping-cash/ping-cash"},
		{"git@github.com:ping-cash/ping-cash.git", "https://github.com/ping-cash/ping-cash"},
		{"ssh://git@github.com/ping-cash/ping-cash.git", "https://github.com/ping-cash/ping-cash"},
		// Trailing slash stripped.
		{"https://github.com/ping-cash/ping-cash/", "https://github.com/ping-cash/ping-cash"},
		{"https://github.com/ping-cash/ping-cash.git/", "https://github.com/ping-cash/ping-cash"},
		// Non-github hosts normalize too (not dropped like githubFromGitURL).
		{"git@gitea.example.com:team/repo.git", "https://gitea.example.com/team/repo"},
		{"ssh://git@gitlab.com/group/sub/repo.git", "https://gitlab.com/group/sub/repo"},
		{"https://gitea.example.com/team/repo.git", "https://gitea.example.com/team/repo"},
		// Empty in → empty out.
		{"", ""},
		{"   ", ""},
	}
	for _, c := range cases {
		if got := normalizeRepoURL(c.in); got != c.want {
			t.Errorf("normalizeRepoURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// An agent writes the settings of its repository. What it writes there gets into the
// page as a link, so only an address of the web gets there.
func TestAnAddressOfARepositoryIsALinkOrNothing(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{
		`https://github.com/a/b" onmouseover="alert(1)`, `https://github.com/a/b"><img src=x onerror=alert(1)>`, "https://github.com/a/b'x",
		"git@github.com:a/b\" onclick=\"x", "ssh://git@github.com/a/<b>", "javascript:alert(1)//github.com/a/b", "data:text/html,x",
		"https://github.com/a b", "https://github.com/a\nb", "https://github.com/a?b=\"", "https://github.com/a#b", "/srv/git/a", "file:///srv/git/a", "https://",
	} {
		if got := githubFromGitURL(bad); got != "" {
			t.Errorf("githubFromGitURL(%q) = %q, want nothing", bad, got)
		}
		if got := normalizeRepoURL(bad); got != "" {
			t.Errorf("normalizeRepoURL(%q) = %q, want nothing", bad, got)
		}
	}
	for _, good := range []string{"http://127.0.0.1:3000/me/one", "http://[::1]:3000/me/one", "https://git.example.org/a/b.c_d-e~f/%C3%A4", "https://git.example.org/grün/größe"} {
		if got := githubFromGitURL(good); got != good {
			t.Errorf("githubFromGitURL(%q) = %q", good, got)
		}
		if got := normalizeRepoURL(good); got != good {
			t.Errorf("normalizeRepoURL(%q) = %q", good, got)
		}
	}
}

// TestDeriveRepoURL_ReadsOnDiskRemote confirms the serve-time fallback (#1)
// reads remote.origin.url from the settings of the repository and returns the
// normalized, EXACT repo — proving sessions with an empty RepoURL recover the
// real repo from disk instead of guessing from the ambiguous cwd path. Also
// asserts that the per-cwd cache avoids a second read.
func TestDeriveRepoURL_ReadsOnDiskRemote(t *testing.T) {
	cwd := filepath.Join(t.TempDir(), "p0-ping-cash-ping-cash-abc123")
	config := filepath.Join(cwd, ".git", "config")
	write(t, config, "[remote \"origin\"]\n\turl = git@github.com:ping-cash/ping-cash.git\n")

	r := &Runtime{repoURLCache: make(map[string]string)}
	got := r.deriveRepoURL(cwd)
	if got != "https://github.com/ping-cash/ping-cash" {
		t.Errorf("deriveRepoURL = %q, want https://github.com/ping-cash/ping-cash", got)
	}
	write(t, config, "")
	if got2 := r.deriveRepoURL(cwd); got2 != got {
		t.Errorf("cached deriveRepoURL = %q, want %q", got2, got)
	}
}
