package runtime

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// A refresh token works once. Whoever spends it must put the new one where the
// old one was, or the next agent has to sign in again.
func TestARenewedSignInIsNeverLost(t *testing.T) {
	var posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		posts.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"access_token":"AT-new","refresh_token":"RT-new","expires_in":3600}`)
	}))
	defer srv.Close()
	prev := claudeOAuthTokenEndpointOverride
	claudeOAuthTokenEndpointOverride = srv.URL
	defer func() { claudeOAuthTokenEndpointOverride = prev }()

	t.Run("without containers the shared home keeps its own", func(t *testing.T) {
		posts.Store(0)
		home := t.TempDir()
		t.Setenv("HOME", home)
		path := filepath.Join(home, ".claude", ".credentials.json")
		write(t, path, stalePayload())
		r := &Runtime{stateDir: t.TempDir(), containerRuntime: &BareExecRuntime{}}
		for _, id := range []string{"", "host"} {
			if _, _, err := r.materializeAgentSecrets(SpawnSpec{Name: "a", AgentSlug: "claude-code", ClaudeTokenID: id}); err != nil {
				t.Fatalf("token id %q: %v", id, err)
			}
		}
		if n := posts.Load(); n != 0 {
			t.Errorf("the daemon renewed the sign-in %d times; claude-code does that itself", n)
		}
		if b, _ := os.ReadFile(path); !strings.Contains(string(b), "RT-original") {
			t.Errorf("the sign-in in the home was changed: %s", b)
		}
	})

	t.Run("with containers the machine's own sign-in gets it back", func(t *testing.T) {
		posts.Store(0)
		home := t.TempDir()
		t.Setenv("HOME", home)
		path := filepath.Join(home, ".claude", ".credentials.json")
		write(t, path, strings.Replace(stalePayload(), "{", `{"mcpOAuth":{"mine":1},`, 1))
		r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}}
		for _, name := range []string{"a", "b"} {
			if _, _, err := r.materializeAgentSecrets(SpawnSpec{Name: name, AgentSlug: "claude-code", ClaudeTokenID: "host"}); err != nil {
				t.Fatal(err)
			}
		}
		if n := posts.Load(); n != 1 {
			t.Errorf("%d renewals for two agents, want 1", n)
		}
		got := mustRead(t, path)
		for _, want := range []string{"RT-new", "AT-new", "mcpOAuth", "subscriptionType"} {
			if !strings.Contains(got, want) {
				t.Errorf("the file lost %s: %s", want, got)
			}
		}
	})

	t.Run("a sign-in that cannot be put back is not renewed", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root writes anywhere")
		}
		posts.Store(0)
		home := t.TempDir()
		t.Setenv("HOME", home)
		readOnlySignIn(t, home)
		r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}}
		_, _, err := r.materializeAgentSecrets(SpawnSpec{Name: "a", AgentSlug: "claude-code"})
		if err == nil || !strings.Contains(err.Error(), "has expired") {
			t.Errorf("error %v, want one that says what to do", err)
		}
		if n := posts.Load(); n != 0 {
			t.Errorf("the refresh token was spent %d times", n)
		}
	})

	t.Run("an account goes before an expired sign-in of the machine", func(t *testing.T) {
		posts.Store(0)
		home := t.TempDir()
		t.Setenv("HOME", home)
		readOnlySignIn(t, home)
		older := strings.Replace(stalePayload(), `"expiresAt":1`, `"expiresAt":`, 1) // one digit less: long expired
		vault := &inMemoryVault{data: map[string]string{"test-token": older}}
		r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}, vault: vault}
		for _, id := range []string{"test-token", ""} {
			dir, _, err := r.materializeAgentSecrets(SpawnSpec{Name: "a", AgentSlug: "claude-code", ClaudeTokenID: id})
			if err != nil {
				t.Fatalf("token id %q: %v", id, err)
			}
			if got := mustRead(t, filepath.Join(dir, "claude-credentials")); !strings.Contains(got, "AT-new") {
				t.Errorf("token id %q: the agent got %s", id, got)
			}
		}
		if v, _ := vault.GetValue("test-token"); posts.Load() != 1 || !strings.Contains(v, "RT-new") {
			t.Errorf("%d renewals, the vault holds %s", posts.Load(), v)
		}
	})

	t.Run("a tool's sign-in written meanwhile stays", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		path := filepath.Join(home, ".claude", ".credentials.json")
		write(t, path, stalePayload())
		during := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			write(t, path, strings.Replace(stalePayload(), "{", `{"mcpOAuth":{"mine":1},`, 1))
			fmt.Fprint(w, `{"access_token":"AT-new","refresh_token":"RT-new","expires_in":3600}`)
		}))
		defer during.Close()
		claudeOAuthTokenEndpointOverride = during.URL
		defer func() { claudeOAuthTokenEndpointOverride = srv.URL }()
		r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}}
		if _, _, err := r.materializeAgentSecrets(SpawnSpec{Name: "a", AgentSlug: "claude-code"}); err != nil {
			t.Fatal(err)
		}
		if got := mustRead(t, path); !strings.Contains(got, "mcpOAuth") || !strings.Contains(got, "RT-new") {
			t.Errorf("the file is now %s", got)
		}
		if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
			t.Errorf("the sign-in has the rights %o", fi.Mode().Perm())
		}
	})

	t.Run("an account the spawn did not name gets it back", func(t *testing.T) {
		posts.Store(0)
		t.Setenv("HOME", t.TempDir())
		vault := &inMemoryVault{data: map[string]string{"test-token": stalePayload()}}
		r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}, vault: vault}
		for _, name := range []string{"a", "b"} {
			if _, _, err := r.materializeAgentSecrets(SpawnSpec{Name: name, AgentSlug: "claude-code"}); err != nil {
				t.Fatal(err)
			}
		}
		if n := posts.Load(); n != 1 {
			t.Errorf("%d renewals for two agents, want 1", n)
		}
		if v, _ := vault.GetValue("test-token"); !strings.Contains(v, "RT-new") {
			t.Errorf("the vault still holds the spent token: %s", v)
		}
	})
}

// The clean-up of a start runs late. It must not take the folder of the next
// start of the same agent, which then failed for want of its sign-in.
func TestCleanUpLeavesALaterStartAlone(t *testing.T) {
	parent := t.TempDir()
	old, own, later := filepath.Join(parent, "spawn-100"), filepath.Join(parent, "spawn-200"), filepath.Join(parent, "spawn-300")
	for _, dir := range []string{old, own, later} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cleanupStaleSecretsDirs(parent, own)
	for dir, stays := range map[string]bool{old: false, own: true, later: true} {
		if _, err := os.Stat(dir); (err == nil) != stays {
			t.Errorf("%s stays: %v, want %v", filepath.Base(dir), err == nil, stays)
		}
	}
}

// readOnlySignIn puts an expired sign-in into home that cannot be written, as
// the start script mounts it.
func readOnlySignIn(t *testing.T, home string) {
	t.Helper()
	path := filepath.Join(home, ".claude", ".credentials.json")
	write(t, path, stalePayload())
	if err := os.Chmod(path, 0o400); err != nil {
		t.Fatal(err)
	}
}
