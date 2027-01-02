package runtimehttp

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/sources/microsoft"
	"github.com/agenity-org/agenity/internal/sources/microsoft/standin"
	"github.com/agenity-org/agenity/internal/vault"
)

// aShopOfAda is Ada's shop with a repository at a Git server, and Grace's bakery without one.
func aShopOfAda(t *testing.T) (*twoPeople, *boardtest.Host) {
	h := theTwo(t, "link")
	h.apart = true
	h.can.Store(true)
	h.person.Scribe = board.NewScribe(h.rt.StateDir(), someLog(t), h.rt.Holding)
	git := boardtest.New(t, "github")
	in := filepath.Join(h.repos, "a")
	h.git(in, "init", "-q")
	h.git(in, "remote", "add", "origin", git.Repo()+".git")
	h.works("the account", runtime.SaveGitProviders(h.rt.StateDir(), []*runtime.GitProvider{{ID: "1", Kind: "github", RepoURL: git.URL, Token: git.Token}}))
	h.starts("", "shop", "ann", map[string]any{"roles": []string{"tech-lead"}, "goal": "Sell socks"})
	h.starts(h.graceID, "bakery", "cat", map[string]any{"roles": []string{"tech-lead"}, "goal": "Bake rolls", "cwd": filepath.Join(h.repos, "b")})
	git.Add(boardtest.Issue{Title: "Socks", Text: "Proven when: somebody wears them"})
	return h, git
}

// Grace is not in the shop. Whatever she writes behind the ?, she never hears where its repository is.
func TestTheSourcesNameNoRepositoryOfSomebodyElse(t *testing.T) {
	h, git := aShopOfAda(t)
	at := standin.New(theProgram)
	t.Cleanup(at.Close)
	keys, err := vault.Open(filepath.Join(t.TempDir(), "vault.json"))
	h.works("the vault", err)
	service, err := microsoft.New(at.Login(), at.Graph(), "test")
	h.works("the stand-in", err)
	h.person.Sources = sources.New(sources.Options{Store: h.store.Sources(), Vault: keys, Memory: h.person.Memory, Kinds: map[string]sources.Kind{microsoft.Name: service}, Owners: SourceOwners(h.person.People), Rests: func() bool { return false }})
	repo := runtime.RepoAddress(git.Repo())
	hears := func(when string) {
		t.Helper()
		for _, query := range []string{"", "?team=", "?team=default", "?team=shop", "?team=bakery&team=shop", "?team=&team=shop", "?Team=shop", "?team=%20", "?team=bakery"} {
			if got := answer(t, h.person, h.grace(), "GET", "/api/v1/sources"+query, "", 0, nil); strings.Contains(got.Body.String(), repo) {
				t.Errorf("%s, the page of Grace, %q: %d %.300s", when, query, got.Code, got.Body)
			}
		}
	}
	if got := answer(t, h.person, h.ada(), "GET", "/api/v1/sources?team=shop", "", 200, nil); !strings.Contains(got.Body.String(), repo) {
		t.Fatalf("Ada does not hear it, so this shows nothing: %.300s", got.Body)
	}
	hears("ann works in the shop")
	// Ada takes ann out of the shop: it is in no project then, and of Ada alone.
	got := answer(t, h.person, h.ada(), "DELETE", "/api/v1/memberships?agent=ann&team=shop", "", 0, nil)
	is, _ := h.rt.Standing("ann")
	t.Logf("taken out: %d %.100s, its team is %q now", got.Code, got.Body, is.Team)
	if is.Team != "" {
		t.Fatal("ann is still in a project, so this shows nothing")
	}
	hears("ann is in no project")
}
