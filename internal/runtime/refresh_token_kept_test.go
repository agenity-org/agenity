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
			if _, err := r.materializeAgentSecrets(SpawnSpec{Name: "a", AgentSlug: "claude-code", ClaudeTokenID: id}); err != nil {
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

	t.Run("an account the spawn did not name gets it back", func(t *testing.T) {
		posts.Store(0)
		t.Setenv("HOME", t.TempDir())
		vault := &inMemoryVault{data: map[string]string{"test-token": stalePayload()}}
		r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}, vault: vault}
		for _, name := range []string{"a", "b"} {
			if _, err := r.materializeAgentSecrets(SpawnSpec{Name: name, AgentSlug: "claude-code"}); err != nil {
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
