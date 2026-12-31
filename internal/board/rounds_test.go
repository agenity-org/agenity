package board_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/runtime"
)

func TestAStatusAtACommit(t *testing.T) {
	const commit = "9f3c1ab0000000000000000000000000000000aa"
	for kind, want := range map[string][4]string{
		"github": {"pending", "success", "failure", "error"},
		"gitea":  {"pending", "success", "failure", "error"},
		"gitlab": {"pending", "success", "failed", "canceled"},
	} {
		t.Run(kind, func(t *testing.T) {
			h, dir := boardtest.New(t, kind), t.TempDir()
			if err := runtime.SaveGitProviders(dir, []*runtime.GitProvider{{ID: "1", Kind: runtime.GitProviderKind(kind), RepoURL: h.URL, Token: h.Token, CommitName: "Ada"}}); err != nil {
				t.Fatal(err)
			}
			at := board.Rounds{StateDir: dir}
			for i, state := range []string{"pending", "success", "failure", "error"} {
				if err := at.Say(t.Context(), h.Repo(), commit, state, strings.Repeat("ü", 200)); err != nil {
					t.Fatalf("%s: %v", state, err)
				}
				got := h.Changes()
				if len(got) != 1 || !strings.HasPrefix(got[0], "POST /statuses/"+commit+" ") || !strings.Contains(got[0], `"`+want[i]+`"`) || !strings.Contains(got[0], board.StatusName) {
					t.Errorf("%s was sent as %q", state, got)
				}
				if n := strings.Count(got[0], "ü"); n != 139 {
					t.Errorf("the sentence has %d characters and a sign that it goes on", n)
				}
			}
			if fresh, err := at.Untouched(t.Context(), h.Repo()); err != nil || !fresh {
				t.Errorf("a new repository has tickets: %v, %v", fresh, err)
			}
			number, err := at.Ticket(t.Context(), h.Repo(), "The line stands", "text", "security", 2)
			if err != nil {
				t.Fatal(err)
			}
			if made := h.See(number); made.Title != "The line stands" || !slices.ContainsFunc(made.Labels, func(l string) bool { return strings.Contains(l, "2") }) || !slices.Contains(made.Labels, "type/security") {
				t.Errorf("the ticket is %+v", made)
			}
			if fresh, err := at.Untouched(t.Context(), h.Repo()); err != nil || fresh {
				t.Errorf("now it has one: %v, %v", fresh, err)
			}
			if err := runtime.SaveGitProviders(dir, []*runtime.GitProvider{{ID: "1", Kind: runtime.GitProviderKind(kind), RepoURL: h.URL, Token: h.Reads}}); err != nil {
				t.Fatal(err)
			}
			if err := at.Say(t.Context(), h.Repo(), commit, "success", "x"); err == nil || !strings.Contains(err.Error(), "may not put a status") {
				t.Errorf("an account that may not write: %v", err)
			}
		})
	}
}
