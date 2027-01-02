package runtime

import (
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/wayout/wayouttest"
)

// A repository that a person names at a server of their own is copied over the way out, with git as it is, and so is what
// Agenity asks that server itself.
func TestARepositoryIsCopiedOverTheWayOut(t *testing.T) {
	noPerson(t)
	served, work := t.TempDir(), t.TempDir()
	bare := filepath.Join(served, "ada", "shop.git")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	gitAs(t, bare, "init", "--quiet", "--bare", "--initial-branch=trunk")
	gitAs(t, work, "init", "--quiet", "--initial-branch=trunk")
	gitAs(t, work, "commit", "--quiet", "--allow-empty", "-m", "one")
	gitAs(t, work, "push", "--quiet", bare, "trunk")
	backend := filepath.Join(gitAs(t, work, "--exec-path"), "git-http-backend")
	srv := httptest.NewTLSServer(&cgi.Handler{Path: backend, Env: []string{"GIT_PROJECT_ROOT=" + served, "GIT_HTTP_EXPORT_ALL=1"}})
	defer srv.Close()
	t.Setenv("GIT_SSL_NO_VERIFY", "1") // it has no certificate for this name
	const address = "https://git.example.com/ada/shop.git"
	r, state := bareRuntime(t)

	asked := wayouttest.Opens(t, srv.Listener.Addr().String())
	clone := filepath.Join(state, "workspaces", "ada-shop")
	if err := r.CloneRepository("", clone, address, "", "", false); err != nil {
		t.Fatal(err)
	}
	if got := gitAs(t, clone, "log", "--format=%s"); got != "one" {
		t.Errorf("the copy has %q", got)
	}
	if settings := gitAs(t, clone, "config", "--list"); strings.Contains(settings, "127.0.0.1") {
		t.Errorf("the address of a moment lies in the copy:\n%s", settings)
	}
	if got := asked(); !slices.Equal(got, []string{"git git.example.com:443"}) {
		t.Errorf("asked for %q", got)
	}

	asked = wayouttest.Opens(t, "")
	err := r.CloneRepository("", filepath.Join(state, "workspaces", "second"), address, "", "", false)
	if err == nil || !strings.Contains(err.Error(), "git.example.com does not answer") {
		t.Errorf("a server that does not answer: %v", err)
	}
	if _, err := discovery.NewClient().Get(address); err == nil || !slices.Equal(asked(), []string{"git git.example.com:443"}) {
		t.Errorf("a question to the server: %v, %q", err, asked())
	}
}
