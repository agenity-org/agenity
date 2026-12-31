package githubapp_test

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/agenity-org/agenity/internal/githubapp/githubapptest"
)

// For web/tests/github-program.spec.ts: a GitHub with its pages, which says into a file where it is, until this process is ended.
func TestGitHubForABrowser(t *testing.T) {
	at := os.Getenv("AGENITY_TEST_GITHUB_AT")
	if at == "" {
		t.Skip("a browser is needed: web/tests/github-program.spec.ts")
	}
	h := githubapptest.New(t)
	h.Git = t.TempDir()
	for _, path := range []string{"acme/shop", "acme/bank"} {
		h.Make(path)
		if out, err := exec.Command("git", "init", "-q", "--bare", "-b", "main", filepath.Join(h.Git, path+".git")).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	front := httptest.NewServer(h.Pages())
	t.Cleanup(front.Close)
	h.URL = front.URL
	if err := os.WriteFile(at, []byte(h.URL), 0o600); err != nil {
		t.Fatal(err)
	}
	select {}
}
