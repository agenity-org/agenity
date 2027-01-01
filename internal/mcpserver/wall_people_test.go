package mcpserver

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	people "github.com/agenity-org/agenity/internal/rights"
)

// An agent gets nothing with the tools that the person for whom it works may not have, whatever way there is between two
// projects (docs/adr/0062). The shop is Ada's, for whom all four agents were started, and the blog is Grace's.
func TestAnAgentReachesWhatItsPersonMay(t *testing.T) {
	rt, as, daemon := twoProjects(t)
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "rights.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	book, err := people.Open(t.Context(), store.ProjectPeople())
	if err != nil {
		t.Fatal(err)
	}
	ask := func(call agent, tool string, args map[string]any) toolAnswer {
		t.Helper()
		got, err := call(tool, args)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := ask(daemon, "grant_channel", map[string]any{"from_team": "shop", "to_team": "blog", "scope": "write"}); got.IsError {
		t.Fatal(got.Text)
	}
	note := map[string]any{"target": "blog-writer", "body": "x"}
	if got := ask(as["shop-lead"], "note", note); got.IsError {
		t.Fatalf("with one person a channel is enough: %s", got.Text)
	}

	rt.KnowRights(book)
	rt.KnowPeople(twoPeople{})
	lets := func(project, person string, may people.Set) {
		t.Helper()
		if err := book.Let(project, people.Who{Person: person, May: may}); err != nil {
			t.Fatal(err)
		}
	}
	lets("blog", "p-1", people.Owns)
	if err := book.LetGo("blog", "", "", ""); err != nil {
		t.Fatal(err)
	}
	pane := map[string]any{"name": "blog-writer"}
	for tool, args := range map[string]map[string]any{"note": note, "read_pane": pane, "peer_status": pane, "get_peer_card": pane, "stop_session": pane, "pause": pane, "read_canon": {"team": "blog"}, "list_peers": {"team": "blog"}} {
		if got := ask(as["shop-lead"], tool, args); !got.IsError || !strings.Contains(got.Text, "works on another project") {
			t.Errorf("an agent of Ada uses %s on the project of Grace: %s", tool, got.Text)
		}
		// The token of the daemon is that of the first person, and she is not in it either.
		if got := ask(daemon, tool, args); !got.IsError || !strings.Contains(got.Text, "there is nothing of this name in a project that you are in") {
			t.Errorf("the first person uses %s on the project of Grace: %s", tool, got.Text)
		}
	}
	for who, call := range map[string]agent{"an agent of Ada": as["shop-lead"], "Ada": daemon} {
		for _, tool := range []string{"list", "list_teams", "list_memberships"} {
			if got := ask(call, tool, map[string]any{}); strings.Contains(got.Text, "blog") {
				t.Errorf("%s sees with %s: %s", who, tool, got.Text)
			}
		}
	}
	// Nobody opens a way into a project of others, or out of it.
	for _, way := range [][2]string{{"shop", "blog"}, {"blog", "shop"}} {
		if got := ask(daemon, "grant_channel", map[string]any{"from_team": way[0], "to_team": way[1], "scope": "read"}); !got.IsError {
			t.Errorf("Ada opens a channel from %s to %s", way[0], way[1])
		}
	}

	// Its agents ask no project of which she may not know, and do not hear its name.
	for _, args := range []map[string]any{{}, {"to": "blog", "what": "The list of prices"}, {"what": "who writes"}} {
		asks := args["what"] != nil
		if got := ask(as["shop-lead"], "ask", args); strings.Contains(strings.ReplaceAll(got.Text, `project "blog"`, ""), "blog") || asks && !got.IsError {
			t.Errorf("an agent of Ada asks %q of %q: %s", args["what"], args["to"], got.Text)
		}
	}

	// Ada looks at the blog now: with the channel her agent reads there, and gives nobody work.
	lets("blog", "", people.Looks)
	if got := ask(as["shop-lead"], "ask", map[string]any{"to": "blog", "what": "The list of prices"}); got.IsError {
		t.Errorf("she looks at it, and her agent asks it: %s", got.Text)
	}
	if got := ask(as["shop-lead"], "peer_status", pane); got.IsError {
		t.Errorf("she looks at it: %s", got.Text)
	}
	if got := ask(as["shop-lead"], "note", note); !got.IsError || !strings.Contains(got.Text, "looks at the project of") {
		t.Errorf("she looks at it, and her agent writes: %s", got.Text)
	}
	if got := ask(daemon, "grant_channel", map[string]any{"from_team": "shop", "to_team": "blog", "scope": "read"}); !got.IsError {
		t.Error("whoever only looks opens a channel")
	}
	lets("blog", "", people.Orders)
	if got := ask(as["shop-lead"], "note", note); got.IsError {
		t.Errorf("she orders work there: %s", got.Text)
	}

	// Eve looks at the shop, and reads there what its lead asks and hears. So it asks only whom Eve may ask too.
	price := map[string]any{"to": "blog", "what": "The price of a post"}
	lets("shop", "p-2", people.Looks)
	if got := ask(as["shop-lead"], "ask", price); !got.IsError {
		t.Errorf("Eve reads in the shop what the blog, where she is not, is asked: %s", got.Text)
	}
	if got := ask(as["shop-lead"], "peer_status", pane); !got.IsError {
		t.Errorf("Eve reads in the shop what an agent of the blog does: %s", got.Text)
	}
	lets("blog", "p-2", people.Looks)
	if got := ask(as["shop-lead"], "ask", price); got.IsError {
		t.Errorf("all who read in the shop look at the blog: %s", got.Text)
	}
}
