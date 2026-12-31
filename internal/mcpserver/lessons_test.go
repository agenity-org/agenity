package mcpserver

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/lessons"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

// learning is a server whose memory reads the repository at a stand-in of a Git server, and brings lessons there.
func learning(t *testing.T, rt *runtime.Runtime, h *boardtest.Host) (s *Server, read func(), told *[]string) {
	t.Helper()
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	dir := t.TempDir()
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Ada", "-c", "user.email=ada@example.org", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Errorf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	knows := memory.New(memory.Options{Store: store.Memory(), Mirror: func(context.Context, string) (string, string, error) {
		if had := git("ls-files", "-z"); had != "" {
			git("rm", "-r", "-q", ".")
		}
		for name, content := range h.Files() {
			at := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				return "", "", err
			}
			if err := os.WriteFile(at, []byte(content), 0o644); err != nil {
				return "", "", err
			}
		}
		git("add", "-A")
		git("commit", "-q", "--allow-empty", "-m", "as it is there")
		return dir, git("rev-parse", "HEAD"), nil
	}})
	told = new([]string)
	s = New(rt)
	s.Memory = knows
	s.Lessons = lessons.New(lessons.Options{Store: store.Memory(), Memory: knows, Put: board.Puts(rt.StateDir()), Remove: board.Removes(rt.StateDir()), NeedsPull: board.NeedsPull,
		Tell: func(agent, text string) error {
			*told = append(*told, agent+": "+text)
			return nil
		}})
	return s, func() {
		t.Helper()
		if err := knows.Read(t.Context(), runtime.RepoAddress(h.Repo())); err != nil {
			t.Fatal(err)
		}
	}, told
}

type drafts struct {
	Confirm struct {
		Drafts  []struct{ ID, Title, Text, By string }
		Waiting int
		Note    string
	} `json:"lessons_to_confirm"`
}

type withTicket struct {
	Lessons struct {
		Learned []lessons.Title `json:"learned_before"`
		Note    string
	}
}

// What one agent learned reaches the next one with its ticket, on every kind of Git server, and goes when it is wrong.
func TestALessonGoesWithTheTicketOfAnother(t *testing.T) {
	for _, kind := range []string{"github", "gitlab", "gitea"} {
		t.Run(kind, func(t *testing.T) {
			rt := newRuntime(t)
			h := boardtest.New(t, kind)
			connect(t, rt, h, h.Token)
			h.Put("billing/invoice.go", "package billing\n\n// Next is the number of the next invoice.\nfunc Next() int { return last + 1 }\n")
			h.Put("README.md", "# Shop\n\nBread and cakes. Customers order in the page and pay at the door.\n")
			h.Add(boardtest.Issue{Title: "Invoices for companies", Text: "A company gets one invoice for a month, with a number of its own."})
			h.Add(boardtest.Issue{Title: "The door does not open", Text: "Oil it."})
			s, read, told := learning(t, rt, h)
			read()
			base, dir := serve(t, s), inRepo(t, h.Repo()+".git")
			lead := at(t, rt, base, "lead", "tech-lead", dir)
			hand := at(t, rt, base, "hand", "worker", dir)
			other := at(t, rt, base, "other", "worker", dir)
			ok(t, lead, "write_ticket", map[string]any{"number": 2, "agent": "hand"}, nil)

			const title = "Invoice numbers must have no gaps"
			say := map[string]any{"title": title, "text": "Take the number in the same transaction as the invoice.", "rests_on": []string{"billing/invoice.go#L3-L4"}}
			var made struct{ ID, State, Note string }
			ok(t, hand, "learn", say, &made)
			if made.State != "draft" || made.ID == "" || !strings.Contains(made.Note, "waits until the lead or a person") {
				t.Fatalf("learned: %+v", made)
			}
			fails(t, hand, "learn", map[string]any{"title": title, "text": "x", "rests_on": []string{"none.go"}}, `none.go\" is not in this project`)
			fails(t, hand, "judge_lesson", map[string]any{"id": made.ID, "verdict": "right"}, "the lead or a person")

			var with withTicket
			if said := ok(t, other, "ticket", map[string]any{"number": 1}, &with); len(with.Lessons.Learned) != 0 || strings.Contains(said, "learned_before") {
				t.Errorf("a draft went with a ticket: %s", said)
			}
			var waits drafts
			if said := ok(t, hand, "tickets", nil, &waits); strings.Contains(said, "lessons_to_confirm") {
				t.Errorf("a helper is asked: %s", said)
			}
			ok(t, lead, "tickets", nil, &waits)
			if c := waits.Confirm; c.Waiting != 1 || len(c.Drafts) != 1 || c.Drafts[0].ID != made.ID || c.Drafts[0].By != "hand" || !strings.Contains(c.Note, "no order to you") {
				t.Fatalf("the lead is asked: %+v", c)
			}
			var out lessons.Outcome
			ok(t, lead, "judge_lesson", map[string]any{"id": made.ID, "verdict": "right"}, &out)
			const file = "docs/lessons/invoice-numbers-must-have-no-gaps.md"
			if out.State != lessons.Holds || out.File != file || !strings.HasPrefix(h.Files()[file], "# "+title) {
				t.Fatalf("confirmed: %+v, %v", out, h.Files())
			}
			if got := h.Commits(); !strings.Contains(got[len(got)-1], "hand has learned this at ticket #2, and lead has confirmed it.") {
				t.Errorf("the commit: %q", got)
			}
			read()

			ok(t, other, "ticket", map[string]any{"number": 1}, &with)
			if got := with.Lessons; len(got.Learned) != 1 || got.Learned[0].Title != title || !strings.Contains(got.Note, "agenity.judge_lesson") {
				t.Fatalf("with the ticket: %+v", got)
			}
			id := with.Lessons.Learned[0].ID
			if said := ok(t, other, "fetch", map[string]any{"id": id}, nil); !strings.Contains(said, "same transaction") {
				t.Errorf("the whole of it: %s", said)
			}
			if said := ok(t, hand, "ticket", map[string]any{"number": 2}, nil); strings.Contains(said, "learned_before") {
				t.Errorf("the door has nothing to do with invoices: %s", said)
			}
			ok(t, hand, "judge_lesson", map[string]any{"id": id, "verdict": "wrong", "why": "a hole is allowed"}, &out)
			for tool, args := range map[string]map[string]any{"search": {"query": "gaps in invoice numbers"}, "fetch": {"id": id}, "ticket": {"number": 1}} {
				if said := ok(t, other, tool, args, nil); !strings.Contains(said, `"doubt":"Hand says wrong: a hole is allowed"`) {
					t.Errorf("%s says nothing of the doubt: %s", tool, said)
				}
			}
			ok(t, other, "learn", say, &made)
			if made.State != lessons.Holds || !strings.Contains(made.Note, "has this lesson already") {
				t.Errorf("the same once more: %+v", made)
			}

			fails(t, other, "judge_lesson", map[string]any{"id": id, "verdict": "wrong"}, "why is needed")
			out = lessons.Outcome{}
			ok(t, lead, "judge_lesson", map[string]any{"id": id, "verdict": "outdated", "why": "the law was changed"}, &out)
			if out.State != lessons.Gone || h.Files()[file] != "" || out.Bring != "" {
				t.Errorf("taken away: %+v", out)
			}
			if want := "other: A lesson that you got with ticket #1 does not hold any more: “" + title + "”. Lead says outdated: the law was changed."; !slices.Equal(*told, []string{want}) {
				t.Errorf("told: %q", *told)
			}
			read()
			with = withTicket{}
			if ok(t, other, "ticket", map[string]any{"number": 1}, &with); len(with.Lessons.Learned) != 0 {
				t.Errorf("it still goes with the ticket: %+v", with)
			}

			// A main branch that takes nothing without a pull request: the lead gets the file for its own.
			ok(t, hand, "learn", map[string]any{"title": "Doors want oil in winter", "text": "The hinges stick below five degrees.", "rests_on": []string{"README.md"}}, &made)
			h.Guarded = true
			ok(t, lead, "judge_lesson", map[string]any{"id": made.ID, "verdict": "right"}, &out)
			if out.State != lessons.Confirmed || out.File != "docs/lessons/doors-want-oil-in-winter.md" || !strings.Contains(out.Text, "hinges") || !strings.Contains(out.Bring, "pull request") {
				t.Errorf("behind a guarded branch: %+v", out)
			}
			var carries struct {
				Bring struct{ Files []lessons.Carry } `json:"lessons_to_bring_in"`
			}
			if ok(t, lead, "tickets", nil, &carries); !slices.Equal(carries.Bring.Files, []lessons.Carry{{File: out.File, Text: out.Text}}) {
				t.Errorf("what the lead has to bring in: %+v", carries)
			}
			if said := ok(t, hand, "tickets", nil, nil); strings.Contains(said, "lessons_to_bring_in") {
				t.Errorf("a helper has to bring it in: %s", said)
			}
		})
	}
}

// The lessons of one project are not there for another one, whatever an agent of that one sends.
func TestLessonsStayInTheirProject(t *testing.T) {
	rt := newRuntime(t)
	h := boardtest.New(t, "github")
	connect(t, rt, h, h.Token)
	h.Put("billing/invoice.go", "package billing\n")
	s, read, _ := learning(t, rt, h)
	read()
	base := serve(t, s)
	hand := at(t, rt, base, "hand", "worker", inRepo(t, h.Repo()))
	lead := at(t, rt, base, "lead", "tech-lead", inRepo(t, h.Repo()))
	eve := at(t, rt, base, "eve", "tech-lead", inRepo(t, "https://git.example.org/eve/bank"))
	lost := at(t, rt, base, "lost", "worker", t.TempDir())
	var made struct{ ID string }
	ok(t, hand, "learn", map[string]any{"title": "Invoice numbers have no gaps", "text": "Take it in the transaction.", "rests_on": []string{"billing/invoice.go"}}, &made)
	for _, id := range []string{made.ID, "docs/lessons/invoice-numbers-have-no-gaps.md"} {
		for _, verdict := range lessons.Verdicts {
			fails(t, eve, "judge_lesson", map[string]any{"id": id, "verdict": verdict, "why": "x", "project": h.Repo(), "repo": h.Repo()}, "there is no such lesson in this project")
		}
	}
	fails(t, eve, "learn", map[string]any{"title": "Invoice numbers have no gaps", "text": "x", "rests_on": []string{"billing/invoice.go"}, "project": h.Repo()}, "is not in this project")
	fails(t, lost, "learn", map[string]any{"title": "Invoice numbers have no gaps", "text": "x", "rests_on": []string{"billing/invoice.go"}}, "has no repository")
	var waits drafts
	if ok(t, lead, "tickets", nil, &waits); waits.Confirm.Waiting != 1 {
		t.Errorf("the draft has gone: %+v", waits)
	}
}
