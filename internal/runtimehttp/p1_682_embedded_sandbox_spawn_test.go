// internal/runtimehttp/p1_682_embedded_sandbox_spawn_test.go pins #682:
// the built-in / embedded sandbox is a VIRTUAL provider — the wizard
// sends provider_id "embedded" with no clone_url and never persists a
// git-providers.json record. Before the fix, resolveProviderCwd iterated
// the persisted providers, found nothing matching "embedded", and fell
// through to `provider "embedded" not registered`, so the default
// Solo + Built-in spawn could never produce a running agent.
//
// These tests pin the ROUTING decision without booting the Gitea
// sidecar (podman is unavailable in CI): provider_id "embedded" must
// route to the embedded ensure+clone path, NOT the "not registered"
// dead-end. The embedded path will still error in CI (no podman), but
// the error must be that of the embedded Gitea — proving the request
// reached the right branch.
//
// Refs #682.
package runtimehttp

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/connectors/podman"
	"github.com/agenity-org/agenity/internal/runtime"
)

// besideGitea lets the daemon believe that it runs in the container of scripts/start.sh:
// Gitea is the sandbox only there. Else it is local_sandbox.go.
func besideGitea(t *testing.T) {
	t.Helper()
	was := reachesEmbeddedGiteaFn
	reachesEmbeddedGiteaFn = func(*runtime.Runtime) bool { return true }
	t.Cleanup(func() { reachesEmbeddedGiteaFn = was })
}

func TestP1_682_EmbeddedProvider_RoutesToEmbeddedPath_NotNotRegistered(t *testing.T) {
	besideGitea(t)
	// A podman that answers yes.
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "podman"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "")
	rt, err := runtime.New(t.TempDir())
	if err != nil {
		t.Fatalf("runtime.New: %v", err)
	}
	if n := rt.ContainerRuntime().Name(); n != "podman" {
		t.Fatalf("container runtime %q, want podman", n)
	}
	s := &Server{rt: rt}

	// Stub the embedded-Gitea boot so the test pins the ROUTING decision
	// without booting a real container. The stub records the repo name it
	// was asked for and returns a sentinel error — if the request reaches
	// the embedded path, we see the sentinel; if it hits the old dead-end,
	// we see "not registered" instead.
	var gotRepo string
	sentinel := errors.New("stub-embedded-boot-reached")
	orig := ensureEmbeddedGiteaFn
	ensureEmbeddedGiteaFn = func(stateDir, repoName string) (*runtime.EmbeddedGiteaInfo, error) {
		gotRepo = repoName
		return nil, sentinel
	}
	t.Cleanup(func() { ensureEmbeddedGiteaFn = orig })

	// This is exactly what the wizard sends for Solo + Built-in:
	// provider_id "embedded", empty clone_url, cwd under repos/<owner>/<repo>.
	_, err = s.resolveProviderCwd(t.Context(), "embedded", "/home/chepherd/repos/chepherd-admin/uat-walk-demo", "")
	if err == nil {
		t.Fatal("expected the stub sentinel error, got nil — embedded path not reached")
	}
	if strings.Contains(err.Error(), "not registered") {
		t.Fatalf("embedded provider hit the 'not registered' dead-end (the #682 bug): %v", err)
	}
	if !errors.Is(err, sentinel) {
		t.Fatalf("error %q does not wrap the embedded-path sentinel — routing unclear", err)
	}
	// And the repo name must come from the cwd basename, not a default.
	if gotRepo != "uat-walk-demo" {
		t.Fatalf("embedded repo name = %q, want %q (derived from cwd basename)", gotRepo, "uat-walk-demo")
	}
}

// The page says why the built-in Git server does not run: among the accounts, in the list of
// repositories, and when a lead cannot begin there.
func TestThePageSaysWhyTheBuiltInGitDoesNotRun(t *testing.T) {
	s, _, state := bareServer(t)
	besideGitea(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "podman"), []byte("#!/bin/sh\necho 'Error: no route to host'\nexit 125\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	was := podman.Socket // the engine beside whose containers Agenity runs starts that server
	podman.Socket = filepath.Join(bin, "podman.sock")
	t.Cleanup(func() { podman.Socket = was })
	writeFile(t, podman.Socket, "")
	ensureEmbeddedGiteaFn = runtime.EnsureEmbeddedGitea
	writeFile(t, filepath.Join(state, "embedded-gitea", "credentials.json"), `{"clone_url_base":"http://127.0.0.1:1","admin_pass":"made-up"}`)
	account := func() setupGit {
		t.Helper()
		var v setupView
		if err := json.Unmarshal(call(t, s, http.MethodGet, "/api/v1/setup", "").Body.Bytes(), &v); err != nil || len(v.Git.Accounts) != 1 {
			t.Fatalf("%v %+v", err, v.Git)
		}
		return v.Git.Accounts[0]
	}
	if a := account(); a.Trouble != "" {
		t.Errorf("nobody has needed it, and the page says %q", a.Trouble)
	}
	const want = "The built-in Git server does not run: Gitea "
	rec := call(t, s, http.MethodGet, "/api/v1/discovery/embedded", "")
	if words := said(t, rec); rec.Code != http.StatusUnprocessableEntity || !strings.HasPrefix(words, want) || !strings.HasSuffix(words, "Error: no route to host.") {
		t.Errorf("the list of repositories: %d %s", rec.Code, words)
	}
	if a := account(); !strings.HasPrefix(a.Trouble, want) || !strings.HasSuffix(a.Trouble, "Error: no route to host.") {
		t.Errorf("among the accounts: %q", a.Trouble)
	}
	if _, err := s.resolveProviderCwd(t.Context(), "embedded", "/home/chepherd/repos/chepherd-admin/shop", ""); err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("a lead that begins there: %v", err)
	}
}

func TestP1_682_RepoNameFromCwd(t *testing.T) {
	cases := []struct{ cwd, want string }{
		{"/home/chepherd/repos/chepherd-admin/uat-walk-demo", "uat-walk-demo"},
		{"/home/chepherd/repos/chepherd-admin/uat-walk-demo/", "uat-walk-demo"},
		{"/home/chepherd/repos/single", "single"},
		{"", ""},
	}
	for _, c := range cases {
		if got := repoNameFromCwd(c.cwd); got != c.want {
			t.Errorf("repoNameFromCwd(%q) = %q, want %q", c.cwd, got, c.want)
		}
	}
}

// A genuinely unknown provider id (not "embedded", no persisted record)
// must STILL return the clear "not connected any more" error — the fix must not
// swallow that diagnostic for real external providers.
func TestP1_682_UnknownProvider_StillNotRegistered(t *testing.T) {
	rt, err := runtime.New(t.TempDir())
	if err != nil {
		t.Fatalf("runtime.New: %v", err)
	}
	s := &Server{rt: rt}
	_, err = s.resolveProviderCwd(t.Context(), "github:does-not-exist", filepath.Join(t.TempDir(), "x"), "")
	if err == nil {
		t.Fatal("expected 'not connected' error for unknown provider, got nil")
	}
	if !strings.Contains(err.Error(), "not connected any more") {
		t.Fatalf("unknown provider error = %q, want 'not connected any more'", err)
	}
}
