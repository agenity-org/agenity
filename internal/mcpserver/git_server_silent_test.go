package mcpserver

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/runtime/giteatest"
)

// Of which project an old clone is, the built-in Git server says. While it does not answer no agent hears that its
// folder has no repository: it would keep its tickets in a file then. It hears that it has to ask again.
func TestAnAgentAsksAgainWhileItsGitServerIsSilent(t *testing.T) {
	rt := newRuntime(t)
	h, accounts := boardtest.New(t, "gitea"), giteatest.Open("", "ada", "made-up")
	accounts.Make("ada/app", false)
	var silent atomic.Bool
	built := giteatest.Serve(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case silent.Load():
			w.WriteHeader(http.StatusServiceUnavailable)
		case strings.HasPrefix(r.URL.Path, "/api/v1/repos/ada/app/") && !strings.Contains(r.URL.Path, "/collaborators"):
			r.Header.Set("Authorization", "token "+h.Token)
			h.ServeHTTP(w, r)
		default:
			accounts.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(built.Close)
	h.URL = built.URL
	folder := filepath.Join(rt.StateDir(), "embedded-gitea")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "credentials.json"), fmt.Appendf(nil, `{"clone_url_base":%q,"admin_user":"ada","admin_pass":"made-up"}`, h.URL), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	s := New(rt)
	s.Memory = memory.New(memory.Options{Store: store.Memory()})
	base := serve(t, s)
	other := inRepo(t, "https://git.example.org/ada/other") // there it is certain, whoever is silent
	eve := at(t, rt, base, "eve", "orchestrator", other)

	silent.Store(true)
	dir := runtime.WorkspaceDir(rt.StateDir(), h.Repo())
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	setOrigin(t, dir, h.Repo())
	lead := at(t, rt, base, "lead", "orchestrator", dir)
	bob := at(t, rt, base, "bob", runtime.RoleWorker, dir)
	const says, again = "The built-in Git server does not answer now.", "Nothing was done. Ask again then"
	for _, one := range []struct {
		call agent
		tool string
		args map[string]any
	}{
		{lead, "tickets", nil},
		{lead, "write_ticket", map[string]any{"title": "The door does not open"}},
		{bob, "write_ticket", map[string]any{"number": 1, "comment": "Oil helps"}},
		{lead, "search", map[string]any{"query": "door"}},
		{lead, "ask", map[string]any{"do": "ask", "to": "bank", "what": "Does the door open?", "ticket": 1}},
		{lead, "ask", map[string]any{"do": "take", "id": "ask-1", "ticket": 1}},
	} {
		got, err := one.call(one.tool, one.args)
		if err != nil || !got.IsError || !strings.Contains(got.Text, says) || !strings.Contains(got.Text, again) || strings.Contains(got.Text, "no repository") {
			t.Errorf("%s: %+v, %v", one.tool, got, err)
		}
	}
	if got, err := eve("tickets", nil); err != nil || !got.IsError || strings.Contains(got.Text, says) {
		t.Errorf("at another server: %+v, %v", got, err)
	}

	silent.Store(false)
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(100 * time.Millisecond) { // it asks again after some seconds
		got, err := lead("tickets", nil)
		if err == nil && !got.IsError {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("the server answers, and the agent hears %+v, %v", got, err)
		}
	}
	ok(t, lead, "write_ticket", map[string]any{"title": "The door does not open", "agent": "bob"}, nil)
	ok(t, bob, "write_ticket", map[string]any{"number": 1, "comment": "Oil helps"}, nil)
}
