package cmd

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/automations"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Whatever a run says gets to its place once, also when Agenity ends right after it was there and does it again.
func TestAResultGetsToItsPlaceOnce(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	types := filepath.Join(t.TempDir(), "agents.json")
	t.Setenv("CHEPHERD_AGENTS_PATH", types)
	if err := os.WriteFile(types, []byte(`[{"slug":"waiting","binary":"/bin/cat"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	rt, err := runtime.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	log := ledger.Open(store.Ledger())
	rt.KeepLog(log)
	git := boardtest.New(t, "gitlab")
	git.Add(boardtest.Issue{Title: "Another one"})
	if err := runtime.SaveGitProviders(rt.StateDir(), []*runtime.GitProvider{{ID: "1", Kind: "gitlab", RepoURL: git.URL, Token: git.Token, CommitName: "Ada"}}); err != nil {
		t.Fatal(err)
	}

	var told []runtime.SentMessage
	post := automationPost{rt, rt.StateDir(), func(agent, text string) error {
		told = append(told, runtime.SentMessage{To: agent, Text: text})
		return nil
	}, func(string, time.Time) []runtime.SentMessage { return told }}
	a := automations.Automation{Name: "Morning `look`", Project: runtime.RepoAddress(git.Repo()), Owner: ""}
	says := func(id string, r automations.Result) (is automations.Result) {
		t.Helper()
		for range 2 {
			if is, err = post.Deliver(t.Context(), a, automations.Run{ID: id, Result: &r, Ended: time.Now()}); err != nil {
				t.Fatal(err)
			}
		}
		return is
	}

	if _, err := post.Deliver(t.Context(), a, automations.Run{ID: "0", Result: &automations.Result{Kind: automations.Lead, Text: "x"}}); err == nil {
		t.Error("something is told to a lead that is not there")
	}
	folder := t.TempDir()
	for _, args := range [][]string{{"init", "-q", folder}, {"-C", folder, "remote", "add", "origin", git.Repo() + ".git"}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	if _, _, err := rt.Spawn(runtime.SpawnSpec{Name: "ann", AgentSlug: "waiting", Team: "shop", Role: runtime.Role(runtime.RoleMemberOrchestrator), Cwd: folder, ByPerson: true}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rt.Stop("ann") })

	ticket := says("run-1", automations.Result{Kind: automations.Ticket, Title: "The search is broken", Text: "Since yesterday."})
	if made := git.See(2); ticket.Ticket != 2 || ticket.Link == "" || made.Title != "The search is broken" || !strings.Contains(made.Text, "Since yesterday.") || !strings.Contains(made.Text, "Written by the automation `Morning 'look'` in Agenity, run run-1.") {
		t.Errorf("the ticket is %+v: %+v", ticket, made)
	}
	b, err := board.Open(rt.StateDir(), a.Project)
	if err != nil {
		t.Fatal(err)
	}
	if all, _, err := b.List(t.Context(), "all"); err != nil || len(all) != 2 {
		t.Errorf("there are %d tickets, %v", len(all), err)
	}
	events, err := log.Read(t.Context(), a.Project, time.Time{})
	if err != nil || len(events) != 1 || events[0].Kind != ledger.TicketOwn || events[0].Ticket != 2 {
		t.Errorf("the log says %+v, %v", events, err)
	}

	says("run-2", automations.Result{Kind: automations.Lead, Text: "The search is broken."})
	if len(told) != 1 || told[0].To != "ann" || !strings.Contains(told[0].Text, "The search is broken.") || !strings.Contains(told[0].Text, "not as an order") {
		t.Errorf("the lead hears %+v", told)
	}

	says("run-3", automations.Result{Kind: automations.Page, Title: "Week 53", Text: "Much was done."})
	says("run-4", automations.Result{Kind: automations.Question, Text: "Which bakery?", Choices: []string{"North", "South"}})
	look := rt.ForYou().All(func(i foryou.Item) bool { return i.Kind == foryou.Look })
	if len(look) != 1 || look[0].From != "ann" || look[0].Team != "shop" || look[0].Repo != a.Project || len(look[0].Files) != 1 || look[0].Files[0].Name != "week-53.md" {
		t.Fatalf("to look at there is %+v", look)
	}
	f, err := rt.ForYou().Shown(look[0], 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if page, _ := io.ReadAll(f); string(page) != "# Week 53\n\nMuch was done.\n" {
		t.Errorf("the page is %q", page)
	}
	asked := rt.ForYou().All(func(i foryou.Item) bool { return i.Kind == foryou.Question })
	if len(asked) != 1 || asked[0].From != "ann" || !asked[0].Open() || len(asked[0].Choices) != 2 || !strings.Contains(asked[0].Text, "Which bakery?") {
		t.Errorf("the person is asked %+v", asked)
	}
}
