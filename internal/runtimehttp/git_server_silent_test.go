package runtimehttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/automations"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/runtime/giteatest"
)

// Of which project an old clone is, the built-in Git server says. While it does not answer nobody knows it, and
// no page says that the project has no repository or no tickets. As soon as it answers the pages show them.
func TestNoPageSaysThatAProjectHasNoneWhileItsServerIsSilent(t *testing.T) {
	h := newTalkers(t)
	git, accounts := boardtest.New(t, "gitea"), giteatest.Open("", "ada", "made-up")
	accounts.Make("ada/app", false)
	var silent atomic.Bool
	silent.Store(true)
	built := giteatest.Serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case silent.Load():
			w.WriteHeader(http.StatusServiceUnavailable)
		case strings.HasPrefix(r.URL.Path, "/api/v1/repos/ada/app/") && !strings.Contains(r.URL.Path, "/collaborators"):
			r.Header.Set("Authorization", "token "+git.Token)
			git.ServeHTTP(w, r)
		default:
			accounts.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(built.Close)
	git.URL = built.URL
	git.Add(boardtest.Issue{Title: "Menu", Labels: []string{"points/5", "type/story"}})
	writeFile(t, filepath.Join(h.state, "embedded-gitea", "credentials.json"), fmt.Sprintf(`{"clone_url_base":%q,"admin_user":"ada","admin_pass":"made-up"}`, built.URL))
	clone := runtime.WorkspaceDir(h.state, git.Repo())
	h.mkdir(clone)
	h.git(clone, "init", "-q")
	h.git(clone, "remote", "add", "origin", git.Repo()+".git")
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	h.person.Memory = memory.New(memory.Options{Store: store.Memory(), Mirror: func(context.Context, string) (string, string, error) {
		return clone, "", nil
	}})
	h.person.Scribe = board.NewScribe(h.state, someLog(t), h.rt.Holding)
	if h.person.Automations, err = automations.New(t.Context(), automations.Options{Store: store.Automations(), Here: quick{}}); err != nil {
		t.Fatal(err)
	}
	h.gives()
	h.startsIn(map[string]any{"name": "ann", "agent": "sovereign-shell", "team": "shop", "roles": []string{"tech-lead"}, "cwd": clone})

	type page struct{ Repo, Error, Tickets, Far, Text string }
	page0 := h.person.Handler()
	asks := func(method, path string, body any, code int) (got page) {
		t.Helper()
		rec := h.ask(page0.ServeHTTP, method, "/api/v1"+path, body)
		if rec.Code != code {
			t.Errorf("%s %s: %d %s, want %d", method, path, rec.Code, rec.Body, code)
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		got.Text = rec.Body.String()
		return got
	}
	const says = "The built-in Git server does not answer now."
	look := map[string]any{"team": "shop", "name": "Morning look", "does": "Look.", "when": map[string]any{"clock": map[string]any{"at": "08:00"}, "zone": "Asia/Muscat"}, "may": []string{"lead"}}
	for _, one := range []struct {
		method, path string
		body         any
		code         int
	}{
		{http.MethodGet, "/teams/shop/course", nil, 200},
		{http.MethodGet, "/teams/shop/progress", nil, 200},
		{http.MethodGet, "/teams/shop/tickets/1", nil, 503},
		{http.MethodGet, "/teams/shop/tickets/1?agent=ann", nil, 503},
		{http.MethodPost, "/teams/shop/flow", map[string]any{"off": true}, 503},
		{http.MethodGet, "/teams/shop/memory", nil, 503},
		{http.MethodGet, "/teams/shop/memory/search?q=menu", nil, 503},
		{http.MethodGet, "/teams/shop/memory/open?id=ticket:1", nil, 503},
		{http.MethodGet, "/teams/shop/found", nil, 503},
		{http.MethodPost, "/mine", map[string]any{"text": "Prices in lira.", "team": "shop"}, 503},
		{http.MethodGet, "/automations?team=shop", nil, 503},
		{http.MethodPost, "/automations", look, 503},
	} {
		if got := asks(one.method, one.path, one.body, one.code); !strings.HasPrefix(got.Error, says) || got.Repo != "" {
			t.Errorf("%s %s says %s", one.method, one.path, got.Text)
		}
	}
	if got := asks(http.MethodGet, "/teams/shop/tickets/1?agent=nobody", nil, 404); strings.Contains(got.Text, says) {
		t.Errorf("a ticket of somebody who is not there: %s", got.Text)
	}
	if got := asks(http.MethodGet, "/teams/nobody/course", nil, 200); got.Error != "" {
		t.Errorf("a project that is not there says %s", got.Text)
	}
	if got := h.home(page0, "?project=shop"); got.Tickets != "not read" || !strings.Contains(got.Says, "The tickets cannot be read now") {
		t.Errorf("Home says %q, %s", got.Tickets, got.Says)
	}
	h.tells("ann", "look", "A plan.")
	id := h.rt.ForYou().Waiting(foryou.Look)[0].ID
	ann := runtime.Caller{Name: "ann", ID: h.rt.ForYou().Waiting(foryou.Look)[0].By}
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "Blue, always."}, 201, nil)
	if _, err := h.rt.Remember(ann, "Blue, always."); err == nil || !strings.Contains(err.Error(), says) || strings.Contains(err.Error(), "no repository") {
		t.Errorf("what holds in the project is noted: %v", err)
	}
	if line := h.person.projectsInShort(t.Context(), ""); !strings.Contains(line, `"tickets_not_read":true`) {
		t.Errorf("Agenity itself hears %s", line)
	}
	if _, wrong := h.keeps(id, "project", 503); !strings.HasPrefix(wrong, says) {
		t.Errorf("what it shows cannot be kept, and it says %q", wrong)
	}

	silent.Store(false)
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(100 * time.Millisecond) { // it asks again after some seconds
		got := asks(http.MethodGet, "/teams/shop/course", nil, 200)
		if got.Repo != "" && got.Error == "" {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("the server answers, and the course says %s", got.Text)
		}
	}
	if got := asks(http.MethodGet, "/teams/shop/tickets/1?agent=ann", nil, 200); !strings.Contains(got.Text, "Menu") {
		t.Errorf("then the ticket is %s", got.Text)
	}
	if got := h.home(page0, "?project=shop"); got.Tickets != "" || got.Of != 5 {
		t.Errorf("then Home says %q, %s", got.Tickets, got.Says)
	}
	asks(http.MethodPost, "/mine", map[string]any{"text": "Prices in lira.", "team": "shop"}, 201)
	asks(http.MethodPost, "/automations", look, 200)
	if got := asks(http.MethodGet, "/automations?team=shop", nil, 200); !strings.Contains(got.Text, "Morning look") {
		t.Errorf("then the automations are %s", got.Text)
	}
	h.keeps(id, "project", 200)
	if got, err := h.rt.Remember(ann, "Blue, always."); err != nil || got.Project == "" {
		t.Errorf("then what is noted is %+v, %v", got, err)
	}
}
