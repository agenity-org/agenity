package runtimehttp

import (
	"context"
	"crypto/ed25519"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/runtime"
)

// computers is a place that takes every order, or says why not.
type computers struct {
	places.Place
	no    error
	taken atomic.Int32
}

func (c *computers) Offers(context.Context, places.Order) error    { return c.no }
func (c *computers) List(context.Context) ([]places.Status, error) { return nil, nil }
func (c *computers) Stop(context.Context, string) error            { return nil }
func (c *computers) Cost(places.Order) float64                     { return 0 }
func (c *computers) Start(_ context.Context, o places.Order) (places.Status, error) {
	c.taken.Add(1)
	return places.Status{ID: "1", Name: o.Name, State: places.Waiting}, nil
}
func (c *computers) State(ctx context.Context, _ string, known places.Status) (places.Status, error) {
	<-ctx.Done()
	return known, ctx.Err()
}

// wayTo gives the daemon a way to a place.
func wayTo(t *testing.T, s *Server, place string) *computers {
	t.Helper()
	host, err := line.NewHost(ed25519.NewKeyFromSeed(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(host.Close)
	there := &computers{}
	s.rt.RunElsewhere(host, map[string]runtime.FarPlace{place: {Place: there, Door: "ws://daemon.example/line"}})
	return there
}

func TestThePageStartsAnAgentElsewhere(t *testing.T) {
	s, _, state := bareServer(t)
	there := wayTo(t, s, "kubernetes")
	besideGitea(t)
	ensureEmbeddedGiteaFn = func(_, name string) (*runtime.EmbeddedGiteaInfo, error) {
		return &runtime.EmbeddedGiteaInfo{CloneURLBase: "http://git.example:3000", AdminUser: "chepherd-admin", AdminPass: "leakme"}, nil
	}

	start := func(name, more string) (int, string) {
		rec := call(t, s, http.MethodPost, "/api/v1/sessions", `{"name":"`+name+`","agent":"claude-code","place":"kubernetes"`+more+`}`)
		t.Cleanup(func() { _ = s.rt.Stop(name) })
		return rec.Code, rec.Body.String()
	}
	for name, c := range map[string]struct{ more, repo string }{
		"built-in": {`,"provider_id":"embedded","cwd":"` + wizardCwd + `shop"`, "http://git.example:3000/chepherd-admin/shop"},
		"address":  {`,"clone_url":"https://git.example/ada/shop.git"`, "https://git.example/ada/shop"},
		"nothing":  {``, ""},
	} {
		if code, body := start(name, c.more); code != http.StatusCreated {
			t.Errorf("%s: %d %s", name, code, body)
			continue
		}
		_, info := s.rt.Get(name)
		if info.RepoURL != c.repo || info.Where != "kubernetes" || info.Far == nil || info.Far.Place != "Kubernetes" {
			t.Errorf("%s: repository %q in %q, %+v", name, info.RepoURL, info.Where, info.Far)
		}
		if info.Cwd != "" {
			t.Errorf("%s: it has the folder %s of this machine", name, info.Cwd)
		}
	}
	if n := there.taken.Load(); n != 3 {
		t.Errorf("%d orders for three agents", n)
	}
	// Its code goes from the git server to its computer, and not to this machine as well.
	if all, _ := os.ReadDir(filepath.Join(state, "workspaces")); len(all) > 0 {
		t.Errorf("cloned here: %v", all)
	}

	there.no = &places.Refusal{Code: places.NoCredit, Message: "The credit there is used up."}
	if code, body := start("late", ""); code < 400 || !strings.Contains(body, "The credit there is used up.") {
		t.Errorf("a place that says no: %d %s", code, body)
	}
}

// Where the cluster takes agents, one of the page goes there without anybody naming the place, but
// not when its work would be lost there or was begun here.
func TestThePageNamesNoPlace(t *testing.T) {
	t.Setenv("CHEPHERD_AGENTS_BESIDE", "1")
	s, _, _ := bareServer(t)
	bin := t.TempDir()
	for _, program := range []string{"opencode", "claude"} { // both are here too
		if err := os.WriteFile(filepath.Join(bin, program), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	host, err := line.NewHost(ed25519.NewKeyFromSeed(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(host.Close)
	s.rt.RunElsewhere(host, map[string]runtime.FarPlace{"kubernetes": {Place: &computers{}, Door: "ws://daemon.example/line", Brought: true}})
	const repo = "https://git.example/ada/shop.git"
	for name, c := range map[string]struct {
		req  beginAgent
		want string
	}{
		"with a repository":         {beginAgent{Agent: "opencode", CloneURL: repo}, "kubernetes"},
		"without one":               {beginAgent{Agent: "opencode"}, ""},
		"a person wants it here":    {beginAgent{Agent: "opencode", CloneURL: repo, Place: "here"}, "here"},
		"in the folder of another":  {beginAgent{Agent: "opencode", CloneURL: repo, Beside: "lead"}, ""},
		"with an old conversation":  {beginAgent{Agent: "claude-code", CloneURL: repo, ResumeUUID: "1"}, ""},
		"Claude, and no sign-in":    {beginAgent{Agent: "claude-code", CloneURL: repo}, ""},
		"Claude, and a person says": {beginAgent{Agent: "claude-code", Place: "kubernetes"}, "kubernetes"},
	} {
		if got := s.placeOf(t.Context(), c.req, runtime.RoleWorker); got != c.want {
			t.Errorf("%s it starts at %q, want %q", name, got, c.want)
		}
	}
}
