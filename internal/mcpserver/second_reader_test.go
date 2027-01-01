package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/runtime"
)

// seconds are rounds with a change that is read a second time.
type seconds struct {
	Rounds
	reader string
	seen   bool
	why    string // it is not merged
	passes bool   // a word at the Git server lets it go in
	did    []string
}

func (s *seconds) ToRead(_ context.Context, _ string, ticket int, branch string, who delivery.Reader, file string) (string, bool, error) {
	if who.Name != s.reader || who.ID == "" || who.Person {
		return "", false, errors.New("You were not asked to read ticket #1.")
	}
	first := !s.seen && file == ""
	s.seen = true
	return fmt.Sprintf("What has changed for #%d%s %s:\n+\tif a < b && c > d {\n", ticket, branch, file), first, nil
}

func (s *seconds) HasRead(_ context.Context, _ string, ticket int, branch string, who delivery.Reader, commit string, passed bool, points []delivery.Point) (string, error) {
	s.did = append(s.did, fmt.Sprint(who.Name, " #", ticket, branch, commit, " ", passed, " ", points))
	return "It is noted.", nil
}

func (s *seconds) HowToRead(_ string, ticket int) string {
	return fmt.Sprintf("You read ticket #%d a second time. Call agenity.read_change with number %d.", ticket, ticket)
}

func (s *seconds) Test(string, int) (delivery.Test, bool) { return delivery.Test{}, false }

func (s *seconds) MayMerge(context.Context, string, string, string) string { return s.why }

func (s *seconds) Reviewed(_ context.Context, _, branch, _, by string, passed bool, said string, _ time.Time) bool {
	s.did = append(s.did, fmt.Sprint(branch, " ", by, " ", passed, " ", said))
	if s.passes {
		s.why = ""
	}
	return s.passes
}

// Whoever reads gets the ticket and the change, and no more: no quotes around it, and the ticket once.
func TestAReaderGetsTheTicketAndTheChange(t *testing.T) {
	p := proving(t, "github")
	n := p.made(map[string]any{"text": "Now it does not.\n" + strings.Repeat("And more of it. ", 400)})
	args := func(more map[string]any) map[string]any {
		all := map[string]any{"number": n}
		for k, v := range more {
			all[k] = v
		}
		return all
	}
	fails(t, p.eyes, "read_change", args(nil), "nothing is read a second time")
	f := &seconds{reader: "eyes"}
	p.server.Rounds = f
	fails(t, p.hand, "read_change", args(nil), "You were not asked")
	fails(t, p.eyes, "read_change", map[string]any{}, "say number")
	fails(t, p.eyes, "read_change", args(map[string]any{"branch": "work"}), "say number")
	fails(t, p.eyes, "read_change", args(map[string]any{"wrong": []any{map[string]any{"what": "x"}}}), "say passed too")

	got := ok(t, p.eyes, "read_change", args(nil), nil)
	for _, want := range []string{fmt.Sprintf("Ticket #%d “The door opens”\nProven when: a person walks through\n> Now it does not.\n", n), fromOthers, "\n+\tif a < b && c > d {\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is not in %q", want, got)
		}
	}
	if len([]rune(got)) > mostToReader+1000 || strings.Contains(got, "write_ticket") {
		t.Errorf("it is more than somebody needs who only reads: %q", got)
	}
	if got = ok(t, p.eyes, "read_change", args(nil), nil); strings.Contains(got, "The door opens") {
		t.Errorf("the second time: %q", got)
	}
	ok(t, p.eyes, "read_change", args(map[string]any{"file": "go.sum"}), nil)
	ok(t, p.eyes, "read_change", args(map[string]any{"passed": false, "wrong": []any{map[string]any{"file": "door.go", "line": 7, "what": "It opens for everybody."}}}), nil)
	ok(t, p.eyes, "read_change", map[string]any{"branch": "refs/heads/work", "passed": true}, nil)
	if want := []string{fmt.Sprintf("eyes #%d false [door.go:7: It opens for everybody.]", n), "eyes #0work true []"}; !slices.Equal(f.did, want) {
		t.Errorf("%q, want %q", f.did, want)
	}
}

// The merge waits for the second reader and says so. A person can have said it at the Git server, and that is looked at only then.
func TestTheMergeWaitsForTheSecondReader(t *testing.T) {
	rt := newRuntime(t)
	h := boardtest.NewBuiltIn(t, rt.StateDir())
	dir := runtime.WorkspaceDir(rt.StateDir(), h.Repo())
	if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	setOrigin(t, dir, h.Repo())
	s := NewWithDeliverer(rt, &letters{})
	f := &seconds{why: "This is read a second time before it is merged, because it changes auth/login.go."}
	s.Rounds = f
	hand := at(t, rt, serve(t, s), "hand", "worker", dir)
	rounds := board.Rounds{StateDir: rt.StateDir()}
	merges := func(branch string, want ...string) int {
		t.Helper()
		if err := rounds.Say(t.Context(), h.Repo(), h.Push("ada", branch), "success", "good"); err != nil {
			t.Fatal(err)
		}
		fails(t, hand, "merge", map[string]any{"branch": branch}, want...)
		return len(h.Pulls())
	}
	n := merges("work", "read a second time", "because it changes auth/login.go")
	if p := h.SeePull(n); p.Merged != "" || p.Looked != 1 || len(f.did) != 0 {
		t.Errorf("%+v, %q", p, f.did)
	}
	h.Review(n, "eve", "APPROVED", "", false)
	f.passes = true
	ok(t, hand, "merge", map[string]any{"branch": "work"}, nil)
	if p := h.SeePull(n); p.Merged == "" || !slices.Equal(f.did, []string{"work eve true "}) {
		t.Errorf("%+v, %q", p, f.did)
	}

	// One that needs nobody goes in as before, and nobody asks for its reviews.
	if err := rounds.Say(t.Context(), h.Repo(), h.Push("ada", "other"), "success", "good"); err != nil {
		t.Fatal(err)
	}
	ok(t, hand, "merge", map[string]any{"branch": "other"}, nil)
	if p := h.SeePull(n + 1); p.Merged == "" || p.Looked != 0 {
		t.Errorf("%+v", p)
	}
}

// The page of a conversation in which somebody reads is how that goes. The ticket comes with the change, so it is not read from the server twice.
func TestThePageOfOneThatReads(t *testing.T) {
	p := proving(t, "github")
	it := runtime.Ticket{Repo: runtime.RepoAddress(p.h.Repo()), Number: p.made(nil)}
	p.server.Rounds = &seconds{reader: "eyes"}
	if _, may := p.rt.Reads("eyes", it); !may {
		t.Fatal("eyes cannot read")
	}
	if page := p.server.Page(t.Context(), "eyes", it, ""); page != fmt.Sprintf("You read ticket #%d a second time. Call agenity.read_change with number %[1]d.\n", it.Number) {
		t.Errorf("%q", page)
	}
	if page := p.server.Page(t.Context(), "hand", it, ""); !strings.Contains(page, "a person walks through") {
		t.Errorf("%q", page)
	}
}
