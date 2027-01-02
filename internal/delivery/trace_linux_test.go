package delivery

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
)

// shelf is a log of tickets that stands still.
type shelf struct {
	has   board.Worked
	is    board.Repeats
	said  []string
	aside []int
}

func (s *shelf) SetsAside(_ context.Context, _ string, ticket int) error {
	s.aside = append(s.aside, ticket)
	return nil
}

func (s *shelf) Worked(context.Context, string) (board.Worked, error) { return s.has, nil }

func (s *shelf) Traced(_ context.Context, _ string, ticket, causedBy int, _ string) error {
	s.said = append(s.said, fmt.Sprintf("#%d repairs #%d", ticket, causedBy))
	return nil
}

// Nobody is asked whose work a repair changes: git knows who wrote the lines.
func TestWhoseWorkARepairChanges(t *testing.T) {
	b, log := newBench(t), &shelf{has: board.Worked{Tickets: map[int]bool{}, Pulls: map[int][]int{30: {20}}}}
	for _, story := range []int{7, 8, 12, 18} {
		log.has.Tickets[story] = false
	}
	for _, bug := range []int{9, 10, 11, 13, 14, 15, 16, 17, 20, 21} {
		log.has.Tickets[bug] = true
	}
	r := b.open()
	r.Work = log
	looks := func() []string {
		t.Helper()
		r.look(t.Context(), b.repo)
		clear(r.waits)
		r.traces(t.Context())
		said := log.said
		log.said = nil
		return said
	}
	is := func(what string, want ...string) {
		t.Helper()
		if got := looks(); strings.Join(got, ", ") != strings.Join(want, ", ") {
			t.Errorf("%s: %q, and not %q", what, got, want)
		}
	}
	lines := func(all ...string) string { return strings.Join(all, "\n") + "\n" }
	is("what is there before anybody looks")

	// The branch names the ticket, and what merges it does not.
	b.pushes(false, "feat/7-a", "a basket (#7)", map[string]string{"basket": lines("one", "two", "three", "four"), "CHANGELOG.md": "a basket\n"})
	gitIn(t, b.clone, "checkout", "-q", "main")
	gitIn(t, b.clone, "merge", "-q", "--no-ff", "-m", "Merge the basket", "feat/7-a")
	gitIn(t, b.clone, "push", "-q", "origin", "main")
	is("a story")
	b.pushes(false, "main", "a lamp (#8)", map[string]string{"lamp": lines("red", "green", "blue"), "CHANGELOG.md": "a basket\na lamp\n"})
	b.pushes(false, "main", "two of the basket (#9)", map[string]string{"basket": lines("one", "TWO", "three", "four"), "CHANGELOG.md": "a basket\na lamp\na repair\n"})
	is("a story and the repair of another one", "#9 repairs #7")
	b.pushes(false, "main", "two again (#10)", map[string]string{"basket": lines("one", "Two", "three", "four")})
	is("the repair of a repair", "#10 repairs #9")
	b.pushes(false, "main", "hello (#11)", map[string]string{"main.go": "say Hello you\n"})
	is("what nobody here has built", "#11 repairs #0")
	b.pushes(false, "main", "a better lamp (#12)", map[string]string{"lamp": lines("red", "yellow", "blue")})
	is("no repair at all")
	b.pushes(false, "main", "it lacks a line (#13)", map[string]string{"basket": lines("one", "Two", "three", "and a half", "four")})
	is("a line between two", "#13 repairs #7")
	b.pushes(false, "main", "a line behind the lamp (#14)\n\nIt came with #8.", map[string]string{"shoe": lines("left", "right")})
	is("a file of its own", "#14 repairs #0")
	b.pushes(false, "main", "most of the lamp, and some of the basket (#15)", map[string]string{"lamp": lines("RED", "yellow", "BLUE"), "basket": lines("ONE", "Two", "three", "and a half", "four")})
	is("the work of two", "#15 repairs #8")
	b.pushes(false, "main", "once more (#15)", map[string]string{"lamp": lines("Red", "yellow", "Blue")})
	is("its own work", "#15 repairs #0")
	b.pushes(false, "main", "no shoe (#16)", map[string]string{"shoe": ""})
	is("a file that goes away", "#16 repairs #14")

	// The work of three weeks ago.
	long := time.Now().AddDate(0, 0, -21).Format(time.RFC3339)
	t.Setenv("GIT_COMMITTER_DATE", long)
	gitIn(t, b.clone, "checkout", "-q", "--orphan", "old")
	gitIn(t, b.clone, "commit", "-q", "-m", "begin (#1)")
	b.pushes(false, "old", "a coat (#18)", map[string]string{"coat": lines("long", "warm")})
	t.Setenv("GIT_COMMITTER_DATE", time.Now().Format(time.RFC3339))
	gitIn(t, b.clone, "checkout", "-q", "main")
	gitIn(t, b.clone, "merge", "-q", "--no-ff", "--allow-unrelated-histories", "-m", "Merge the coat", "old")
	gitIn(t, b.clone, "push", "-q", "origin", "main")
	is("a story that took long")
	b.pushes(false, "main", "a short coat (#17)", map[string]string{"coat": lines("short", "warm")})
	is("work that is older than the rule", "#17 repairs #0")

	// What the server has made of a pull request names that one, and not the ticket.
	b.pushes(false, "main", "a hat (#30)", map[string]string{"basket": lines("ONE", "Two", "3", "and a half", "four")})
	is("by the number of its pull request", "#20 repairs #7")
	b.pushes(false, "main", "a hat (#31)", map[string]string{"basket": lines("ONE", "Two", "3", "and a half", "4")})
	is("one that the log does not know yet")
	log.has.Pulls[31] = []int{21}
	is("and now it does", "#21 repairs #7")
	is("a second time")
}

// What comes while Agenity is off is looked at after that, and a branch that somebody writes anew too.
func TestTheTraceAfterAStart(t *testing.T) {
	b, log := newBench(t), &shelf{has: board.Worked{Tickets: map[int]bool{7: false, 9: true, 10: true}}}
	r := b.open()
	r.Work = log
	r.look(t.Context(), b.repo)
	r.traces(t.Context())
	b.pushes(false, "main", "a basket (#7)", map[string]string{"basket": "one\n"})
	b.pushes(false, "main", "a repair (#9)", map[string]string{"basket": "two\n"})
	r = b.open() // what came while nobody looked
	r.Work = log
	r.look(t.Context(), b.repo)
	r.traces(t.Context())
	if got := strings.Join(log.said, ", "); got != "#9 repairs #7" {
		t.Errorf("after a start: %q", got)
	}
	gitIn(t, b.clone, "reset", "-q", "--hard", "HEAD~2")
	b.pushes(false, "main", "another repair (#10)", map[string]string{"main.go": "say Hi\n"})
	r.look(t.Context(), b.repo)
	r.traces(t.Context())
	b.pushes(false, "main", "and one more (#9)", map[string]string{"main.go": "say Hello\n"})
	r.look(t.Context(), b.repo)
	r.traces(t.Context())
	if got := strings.Join(log.said, ", "); got != "#9 repairs #7, #10 repairs #0, #9 repairs #10" {
		t.Errorf("after the branch was written anew: %q", got)
	}
}
