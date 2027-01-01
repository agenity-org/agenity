package runtimehttp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/agenity-org/agenity/internal/runtime"
)

// A repository that Agenity makes is told on before an agent works there, and one that was there is not.
func TestANewRepositoryIsToldOn(t *testing.T) {
	s, _, state := bareServer(t)
	var told []string
	s.NewProject = func(_ context.Context, address string) { told = append(told, address) }

	made := true
	orig := ensureEmbeddedGiteaFn
	ensureEmbeddedGiteaFn = func(string, string) (*runtime.EmbeddedGiteaInfo, error) {
		return &runtime.EmbeddedGiteaInfo{CloneURLBase: "http://127.0.0.1:1", AdminUser: "ada", Made: made}, nil
	}
	t.Cleanup(func() { ensureEmbeddedGiteaFn = orig })
	besideGitea(t)
	const its = "http://127.0.0.1:1/ada/shop.git"
	// The clone fails, because nobody answers there. The ticket comes before it.
	_, _ = s.resolveEmbeddedCwd(t.Context(), "shop", "", func(string, string) error { return nil })
	if !slices.Equal(told, []string{its}) {
		t.Errorf("on the built-in Git server: %q", told)
	}
	if _, err := s.repositoryElsewhere("embedded", "", "/home/chepherd/repos/ada/shop"); err != nil || !slices.Equal(told, []string{its, its}) {
		t.Errorf("for an agent on another computer: %q, %v", told, err)
	}
	made = false
	_, _ = s.resolveEmbeddedCwd(t.Context(), "shop", "", func(string, string) error { return nil })
	if len(told) != 2 {
		t.Errorf("a repository that was there already: %q", told)
	}

	told = nil
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
		}
		_, _ = w.Write([]byte(`{"id":1,"login":"ada","name":"shop","full_name":"ada/shop","clone_url":"https://git.example.org/ada/shop.git"}`))
	}))
	defer srv.Close()
	if err := runtime.SaveGitProviders(state, []*runtime.GitProvider{{ID: "1", Kind: "gitea", RepoURL: srv.URL, Token: "made-up"}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.makeRepository(t.Context(), "1", "shop", true); err != nil {
		t.Fatal(errors.Unwrap(err), err)
	}
	if !slices.Equal(told, []string{srv.URL + "/ada/shop.git"}) { // the address that a person opens
		t.Errorf("on an account: %q", told)
	}
}
