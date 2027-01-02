package mcpserver

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/runtime"
)

// letters are the messages that agents get.
type letters struct {
	mu  sync.Mutex
	all []a2a.Message
}

func (l *letters) Deliver(_ context.Context, m a2a.Message) (*a2a.Task, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.all = append(l.all, m)
	return &a2a.Task{ID: "7", Status: a2a.TaskStatus{State: a2a.TaskStateWorking}}, nil
}

// last is the newest one, and to whom it went.
func (l *letters) last() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.all) == 0 {
		return ""
	}
	m := l.all[len(l.all)-1]
	return m.From + " to " + m.ContextID + ": " + m.Parts[0].Text
}

// proofs is a project with a log, whose lead does not build.
type proofs struct {
	t                *testing.T
	h                *boardtest.Host
	rt               *runtime.Runtime
	log              ledger.Log
	scribe           *board.Scribe
	post             *letters
	base, dir        string
	server           *Server
	lead, hand, eyes agent
	many             int // tickets that made has made
}

func proving(t *testing.T, kind string) *proofs {
	p := &proofs{t: t, rt: newRuntime(t), h: boardtest.New(t, kind), log: someLog(t), post: &letters{}}
	p.h.Clock = func() time.Time { return time.Now().Add(2 * time.Second) } // a server counts in seconds
	connect(t, p.rt, p.h, p.h.Token)
	s := NewWithDeliverer(p.rt, p.post)
	p.scribe = board.NewScribe(p.rt.StateDir(), p.log, p.rt.Holding)
	s.Scribe, p.server = p.scribe, s
	p.rt.KeepLog(p.scribe.Log())
	if err := p.scribe.Read(t.Context(), p.h.Repo()); err != nil { // so proofs have begun
		t.Fatal(err)
	}
	p.base, p.dir = serve(t, s), inRepo(t, p.h.Repo()+".git")
	p.lead = at(t, p.rt, p.base, "lead", "tech-lead", p.dir)
	p.hand = at(t, p.rt, p.base, "hand", "worker", p.dir)
	p.eyes = at(t, p.rt, p.base, "eyes", "worker", p.dir)
	return p
}

// is is a ticket as the tools and the page have it: the log, and what the server shows since then.
func (p *proofs) is(number int) ledger.Ticket {
	p.t.Helper()
	if err := p.scribe.Read(p.t.Context(), p.h.Repo()); err != nil {
		p.t.Fatal(err)
	}
	b, err := board.Open(p.rt.StateDir(), p.h.Repo())
	if err != nil {
		p.t.Fatal(err)
	}
	issue, err := b.Read(p.t.Context(), number)
	if err != nil {
		p.t.Fatal(err)
	}
	is, _, err := p.scribe.Standing(p.t.Context(), p.h.Repo(), issue)
	if err != nil {
		p.t.Fatal(err)
	}
	return is
}

func (p *proofs) stands(when string, number int, place string) {
	p.t.Helper()
	if is := p.is(number); is.Place() != place {
		p.t.Errorf("%s ticket #%d stands in %q, and not in %q: %+v", when, number, is.Place(), place, is)
	}
}

func (p *proofs) made(more map[string]any) int {
	p.t.Helper()
	title := "The door opens"
	if p.many++; p.many > 1 {
		title = fmt.Sprintf("Door %d opens", p.many)
	}
	args := map[string]any{"title": title, "text": "Now it does not.", "proven_when": "a person walks through", "points": 3, "agent": "hand"}
	for k, v := range more {
		args[k] = v
	}
	var made struct{ Number int }
	ok(p.t, p.lead, "write_ticket", args, &made)
	return made.Number
}

const saw = "I pressed the handle on the first page, the door turned and I stood in the next room."

func aPicture() []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	return b.Bytes()
}

// Who built a ticket cannot prove it, whatever it calls: not with the tool, not by closing it, not
// with a label at the Git server or a merge that closes it, and not under another name.
func TestWhoBuiltItCannotProveIt(t *testing.T) {
	for _, kind := range []string{"github", "gitlab", "gitea"} {
		t.Run(kind, func(t *testing.T) {
			p := proving(t, kind)
			n := p.made(nil)
			p.stands("before anybody begins", n, ledger.Ready)
			fails(t, p.eyes, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "output": "open"}, "is not handed in yet")
			ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "in-progress"}, nil)
			p.stands("begun", n, ledger.InWork)
			ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "uat"}, nil)
			p.stands("handed in", n, ledger.Unproven)

			h := p.h
			h.Changes()
			fails(t, p.hand, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "output": "open"}, "You have built ticket", "These did not build it: lead, eyes")
			fails(t, p.hand, "prove", map[string]any{"number": n, "by": "hand"}, "hand has built ticket")
			for _, args := range []map[string]any{{"closed": true}, {"column": "completed"}, {"column": "completed", "closed": true}} {
				args["number"] = n
				fails(t, p.hand, "write_ticket", args, "is not proven", "agenity.prove", "Nothing was changed")
				fails(t, p.lead, "write_ticket", args, "is not proven")
			}
			if asked := h.Changes(); len(asked) != 0 {
				t.Errorf("a refusal changed something: %q", asked)
			}

			// Past the tools: everybody there writes with the account of the person.
			h.Edit(n, func(i *boardtest.Issue) { i.Labels = append(i.Labels, "status/completed") })
			p.stands("with the label of what is done", n, ledger.Unproven)
			h.Edit(n, func(i *boardtest.Issue) { i.Closed = true })
			p.stands("closed there", n, ledger.Unproven)
			h.Edit(n, func(i *boardtest.Issue) { i.Labels = append(i.Labels, "proven", "status/proven") })
			p.stands("with a label that it has made up", n, ledger.Unproven)
			if _, err := h.See(n), p.rt.Rename(runtime.Doer{}, "hand", "somebody-else"); err != nil {
				t.Fatal(err)
			}
			fails(t, p.hand, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "output": "open"}, "You have built ticket")
			ok(t, p.lead, "write_ticket", map[string]any{"number": n, "agent": "eyes"}, nil) // and it does not have it any more
			fails(t, p.hand, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "output": "open"}, "You have built ticket")
			fails(t, p.eyes, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "output": "open"}, "You have built ticket") // now it is its own
			p.stands("after all that", n, ledger.Unproven)

			// The lead has not built it.
			ok(t, p.lead, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "output": "open"}, nil)
			p.stands("seen by the lead", n, ledger.Proven)
			if is := p.is(n); is.Proof != ledger.Seen || !h.See(n).Closed {
				t.Errorf("after that: %+v", is)
			}
		})
	}
}

// What an agent does to one ticket does not wait until the whole project was read, which takes long where there are many.
func TestAToolWaitsForItsOwnTicketAlone(t *testing.T) {
	for _, kind := range []string{"github", "gitlab", "gitea"} {
		t.Run(kind, func(t *testing.T) {
			p := proving(t, kind)
			works, does := p.made(nil), p.made(nil)
			goesOn := p.h.HoldLists(t)
			defer goesOn()
			for _, n := range []int{works, does} {
				ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "in-progress"}, nil)
				ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "uat"}, nil)
				ok(t, p.lead, "prove", map[string]any{"number": n, "by": "operator", "why": "whether the red of the door is the red of your shop, on the first page"}, nil)
			}
			ok(t, p.eyes, "prove", map[string]any{"number": works, "passed": true, "seen": saw, "output": "open"}, nil)
			fails(t, p.lead, "prove", map[string]any{"number": works, "by": "eyes"}, "is proven already")
			ok(t, p.eyes, "prove", map[string]any{"number": does, "passed": false, "seen": saw}, nil)
			if waits := p.rt.ForYou().Waiting(foryou.Question); !p.h.See(works).Closed || p.h.See(does).Closed || len(waits) != 0 {
				t.Errorf("after that: %+v, %+v, and the person is asked %+v", p.h.See(works), p.h.See(does), waits)
			}
			goesOn()
			p.stands("when all was read", works, ledger.Proven)
			p.stands("when all was read", does, ledger.InWork)
		})
	}
}

// A merged pull request that closes its ticket, as most of them do, proves nothing.
func TestAMergeProvesNothing(t *testing.T) {
	p := proving(t, "github")
	n := p.made(nil)
	ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "in-progress"}, nil)
	b, err := board.Open(p.rt.StateDir(), p.h.Repo())
	if err != nil {
		t.Fatal(err)
	}
	p.h.Push("ada", "ticket-1-door")
	where, err := b.Fork(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	pull, err := b.Offer(t.Context(), where, "ticket-1-door", "Oil", "It opens. Closes #1.")
	if err != nil {
		t.Fatal(err)
	}
	ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "uat"}, nil)
	p.stands("offered", n, ledger.InReview)
	fails(t, p.eyes, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "output": "open"}, "is still open")
	fails(t, p.lead, "prove", map[string]any{"number": n, "by": "eyes"}, "is still open")
	if err := b.Merge(t.Context(), pull.Number, pull.Commit); err != nil {
		t.Fatal(err)
	}
	p.h.Edit(n, func(i *boardtest.Issue) { i.Closed = true })
	p.stands("merged and closed", n, ledger.Unproven)
	fails(t, p.hand, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "output": "open"}, "You have built ticket")
	ok(t, p.eyes, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "output": "open"}, nil)
	p.stands("seen", n, ledger.Proven)
}

// A proof says what somebody saw, and shows it. The words are a comment at the ticket, and the log
// names it.
func TestAProofShowsSomething(t *testing.T) {
	p := proving(t, "gitea")
	n := p.made(nil)
	ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "uat"}, nil)
	file := filepath.Join(p.dir, "door.png")
	if err := os.WriteFile(file, aPicture(), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.dir, "door.svg"), []byte("<svg onload='x()'/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "secret.png")
	if err := os.WriteFile(outside, aPicture(), 0o600); err != nil {
		t.Fatal(err)
	}
	p.h.Changes()
	try := func(args map[string]any, words ...string) {
		t.Helper()
		args["number"] = n
		fails(t, p.eyes, "prove", args, words...)
	}
	try(map[string]any{}, "either you have looked yourself")
	try(map[string]any{"passed": true, "by": "lead"}, "either you have looked yourself")
	for _, words := range []string{"", "It works.", "Tested and verified, everything works as expected now!", "LGTM, all tests passed successfully"} {
		try(map[string]any{"passed": true, "seen": words, "output": "x"}, "says nothing that others could check")
	}
	try(map[string]any{"passed": true, "seen": saw}, "needs something that others can look at")
	try(map[string]any{"passed": true, "seen": saw, "link": "javascript:alert(1)"}, "is no address")
	try(map[string]any{"passed": true, "seen": saw, "picture": "nothing.png"}, "cannot be read")
	try(map[string]any{"passed": true, "seen": saw, "picture": "door.svg"}, "is no picture")
	try(map[string]any{"passed": true, "seen": saw, "picture": outside}, "is not in your folder")
	try(map[string]any{"passed": true, "seen": saw, "picture": "../x.png"}, "is not in your folder")
	if asked := p.h.Changes(); len(asked) != 0 {
		t.Errorf("a refusal changed something: %q", asked)
	}

	ok(t, p.eyes, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "picture": file, "link": "https://example.org/door", "output": "```\nopen"}, nil)
	i := p.h.See(n)
	want := "**Proven.** " + saw + "\n\nhttps://example.org/door\n\n````\n```\nopen\n````\n\nThe picture of it is in Agenity.\n\nWritten by the agent `eyes` in Agenity."
	if len(i.Comments) != 1 || i.Comments[0] != want || !i.Closed || slices.ContainsFunc(i.Labels, func(l string) bool { return strings.HasPrefix(l, "status/") }) {
		t.Errorf("the ticket: %+v", i)
	}
	events, err := p.log.Read(t.Context(), p.h.Repo(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(events, func(e ledger.Event) bool { return e.Kind == ledger.ProofPassed && e.Data.How == ledger.Seen })
	if at < 0 {
		t.Fatalf("the log has no proof: %+v", events)
	}
	if e := events[at]; e.By.Agent != "eyes" || e.By.ID == "" || e.Data.Note != 1 || e.Data.Shown != ledger.Picture || e.From != ledger.Own {
		t.Errorf("the log has %+v", e)
	}
	if b, err := p.scribe.Picture(t.Context(), p.h.Repo(), n, events[at].ID); err != nil || !bytes.Equal(b, aPicture()) {
		t.Errorf("the picture: %d bytes, %v", len(b), err)
	}
	for _, id := range []string{"", "..", "../auth.printed", "/etc/passwd", "nothing"} {
		if _, err := p.scribe.Picture(t.Context(), p.h.Repo(), n, id); err == nil {
			t.Errorf("there is a picture %q", id)
		}
	}
	if _, err := p.scribe.Picture(t.Context(), p.h.Repo(), n+1, events[at].ID); err == nil {
		t.Error("another ticket has the same picture")
	}
	if _, err := p.scribe.Picture(t.Context(), "https://git.example.org/ada/other", n, events[at].ID); err == nil {
		t.Error("another project has the same picture")
	}
	try(map[string]any{"passed": true, "seen": saw, "output": "x"}, "is proven already")
}

// Who writes when a ticket is proven is in the log at once, and the way of the ticket has that step also
// when the work begins right after it. No history of a server says it.
func TestTheLogKnowsWhenATicketBecameReady(t *testing.T) {
	p := proving(t, "gitea")
	n := p.made(nil)
	bare := p.made(map[string]any{"proven_when": "", "agent": ""})
	ok(t, p.lead, "write_ticket", map[string]any{"number": bare, "proven_when": "it is warm"}, nil)
	ok(t, p.lead, "write_ticket", map[string]any{"number": bare, "proven_when": "it is warm and dry"}, nil) // that is no new step
	ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "in-progress"}, nil)
	for range 2 { // and the server says nothing more about it
		if err := p.scribe.Read(t.Context(), p.h.Repo()); err != nil {
			t.Fatal(err)
		}
	}
	events, err := p.log.Read(t.Context(), p.h.Repo(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	said := map[int]int{}
	for _, e := range events {
		if e.Kind == ledger.TicketReady {
			if said[e.Ticket]++; e.By.Agent != "lead" || e.From != ledger.Own || e.Data.Back {
				t.Errorf("the log has %+v", e)
			}
		}
	}
	if said[n] != 1 || said[bare] != 1 {
		t.Errorf("tickets #%d and #%d became ready: %v", n, bare, said)
	}
}

// What the person's own tools say is the word of the person, also when they send the name of an agent:
// the log does not say that this one has looked.
func TestThePersonsToolsHaveTheWordOfThePerson(t *testing.T) {
	p := proving(t, "github")
	n := p.made(nil)
	ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "uat"}, nil)
	args, err := json.Marshal(map[string]any{"number": n, "passed": true, "seen": "I walked through the door on the first page."})
	if err != nil {
		t.Fatal(err)
	}
	if resp := p.server.toolCallDirect(nil, "prove", args, who{runtime.Caller{Name: "eyes"}, false}); resp.Error != nil {
		t.Fatalf("the person cannot prove it: %+v", resp.Error)
	}
	events, err := p.log.Read(t.Context(), p.h.Repo(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(events, func(e ledger.Event) bool { return e.Kind == ledger.ProofPassed })
	if at < 0 || !events[at].By.Person || events[at].By.Agent != "" || events[at].Data.How != ledger.Person {
		t.Errorf("the log says that this one has looked: %+v", events[max(at, 0)])
	}
}

// What breaks off half way can be done again, and does not stand there twice.
func TestAProofThatBrokeOff(t *testing.T) {
	p := proving(t, "github")
	n := p.made(nil)
	ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "uat"}, nil)
	p.h.Edit(n, func(i *boardtest.Issue) { // the comment came, and nothing after it
		i.Comments = append(i.Comments, "**Proven.** "+saw+"\n\n```\nopen\n```\n\nWritten by the agent `eyes` in Agenity.")
	})
	p.stands("before that", n, ledger.Unproven) // words that only look like a proof are none
	ok(t, p.eyes, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "output": "open"}, nil)
	p.stands("then", n, ledger.Proven)
	if c := p.h.See(n).Comments; len(c) != 1 {
		t.Errorf("the comments: %q", c)
	}
}

// What does not work goes back into work, and whoever built it hears what somebody saw.
func TestAProofThatFails(t *testing.T) {
	for _, kind := range []string{"github", "gitlab", "gitea"} {
		t.Run(kind, func(t *testing.T) {
			p := proving(t, kind)
			n := p.made(nil)
			ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "in-progress"}, nil)
			p.h.Edit(n, func(i *boardtest.Issue) { i.Closed = true })
			p.stands("closed", n, ledger.Unproven)
			var got struct{ Told string }
			ok(t, p.eyes, "prove", map[string]any{"number": n, "passed": false, "seen": "The handle came off in my hand on the first page."}, &got)
			if i := p.h.See(n); i.Closed || !slices.Contains(i.Labels, "status/in-progress") || len(i.Comments) != 1 || !strings.HasPrefix(i.Comments[0], "**It does not work yet.** The handle came off") {
				t.Errorf("the ticket: %+v", i)
			}
			if said := p.post.last(); got.Told != "hand" || !strings.HasPrefix(said, "eyes to hand: ") || !strings.Contains(said, "The handle came off") {
				t.Errorf("told %q: %s", got.Told, said)
			}
			p.stands("after that", n, ledger.InWork)
			ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "uat"}, nil)
			ok(t, p.eyes, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "output": "open"}, nil)
			if is := p.is(n); is.Place() != ledger.Proven || is.Back != 1 {
				t.Errorf("repaired: %+v", is)
			}

			// Somebody sees later that it does not work after all.
			ok(t, p.lead, "prove", map[string]any{"number": n, "passed": false, "seen": "The handle came off again in the second room."}, nil)
			if is := p.is(n); is.Place() != ledger.InWork || is.Back != 2 || p.h.See(n).Closed {
				t.Errorf("not proven any more: %+v", is)
			}
		})
	}
}

// Who is asked to look gets all that it needs, and the person only what nobody else can see.
func TestSomebodyIsAskedToLook(t *testing.T) {
	p := proving(t, "github")
	n := p.made(map[string]any{"type": "bug"})
	ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "in-progress"}, nil)
	fails(t, p.lead, "prove", map[string]any{"number": n, "by": "eyes"}, "hands it in: agenity.write_ticket")
	ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "uat"}, nil)
	p.is(n)
	if got := p.scribe.Unproven(p.h.Repo()); !slices.Equal(got, []int{n}) {
		t.Errorf("nobody was asked to look at %v", got)
	}
	fails(t, p.lead, "prove", map[string]any{"number": n, "by": "nobody"}, "there is no agent")
	ok(t, p.lead, "prove", map[string]any{"number": n, "by": "eyes", "why": "Use the second door."}, nil)
	said := p.post.last()
	for _, w := range []string{"lead to eyes: ", "The door opens", "Proven when: a person walks through", "a check holds it", "agenity.prove", "Use the second door."} {
		if !strings.Contains(said, w) {
			t.Errorf("it is told %q, without %q", said, w)
		}
	}
	if is := p.is(n); is.Asked != "eyes" || len(p.scribe.Unproven(p.h.Repo())) != 0 {
		t.Errorf("who was asked: %+v", is)
	}
	fails(t, p.eyes, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "output": "open"}, "Name the check that holds it")

	isAsked(t, p.rt, limits.ProofAsk, 1) // shipped is "no", see docs/adr/0098
	fails(t, p.lead, "prove", map[string]any{"number": n, "by": "operator", "why": "please check"}, "what only the person can see")
	ok(t, p.lead, "prove", map[string]any{"number": n, "by": "operator", "why": "whether the red of the door is the red of your shop, on the first page"}, nil)
	waits := p.rt.ForYou().Waiting(foryou.Question)
	if is := p.is(n); is.Asked != ledger.Person || len(waits) != 1 || !waits[0].Proof || waits[0].Ticket != n || waits[0].Repo != p.h.Repo() || waits[0].From != "lead" ||
		!strings.HasPrefix(waits[0].Text, "Ticket 1, ") || !strings.Contains(waits[0].Why, "the red of your shop") || !slices.Equal(waits[0].Choices, []string{"It works", "It does not work"}) {
		t.Errorf("the person was asked: %+v, %+v", is, waits)
	}
	if c := p.h.See(n).Comments; len(c) != 1 || !strings.HasPrefix(c[0], "**The person is asked to look.** whether the red") {
		t.Errorf("the ticket says %q", c)
	}
	var did struct{ Note string }
	ok(t, p.eyes, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "output": "open", "check": "TestTheDoor"}, &did)
	if !strings.Contains(did.Note, "Nobody looked whether there is a check “TestTheDoor”") {
		t.Errorf("no code is read here, and the answer says %q", did.Note)
	}
	if c := p.h.See(n).Comments; !strings.Contains(c[len(c)-1], "The check that holds it: TestTheDoor") {
		t.Errorf("the ticket says %q", c)
	}
	if waits := p.rt.ForYou().Waiting(foryou.Question); len(waits) != 0 {
		t.Errorf("it is proven, and the person is still asked: %+v", waits)
	}
	fails(t, p.lead, "prove", map[string]any{"number": n, "by": "eyes"}, "is proven already")
}

// How a ticket is proven is written before the work, and whoever builds it does not change that.
func TestTheProofIsWrittenBeforeTheWork(t *testing.T) {
	p := proving(t, "gitlab")
	var made struct {
		Number int
		Note   string
	}
	ok(t, p.lead, "write_ticket", map[string]any{"title": "A wish"}, &made)
	if !strings.Contains(made.Note, "It does not say yet when it is proven (proven_when). Until then it is a wish") {
		t.Errorf("a new ticket: %+v", made)
	}
	n := made.Number
	p.stands("a wish", n, ledger.Wishes)
	ok(t, p.lead, "write_ticket", map[string]any{"number": n, "proven_when": "the bell\nrings", "points": 2, "agent": "lead", "type": "task"}, nil)
	if i := p.h.See(n); i.Text != "**Proven when:** the bell rings\n\nWritten by the agent `lead` in Agenity." || !slices.Contains(i.Labels, "type/task") {
		t.Errorf("the ticket: %+v", i)
	}
	p.stands("ready", n, ledger.Ready)
	ok(t, p.lead, "write_ticket", map[string]any{"number": n, "proven_when": "the bell rings twice"}, nil) // nobody has begun
	ok(t, p.lead, "write_ticket", map[string]any{"number": n, "column": "in-progress"}, nil)
	p.is(n)

	fails(t, p.lead, "write_ticket", map[string]any{"number": n, "proven_when": "there is a bell"}, "You build ticket", "the bell rings twice")
	fails(t, p.lead, "write_ticket", map[string]any{"number": n, "proven_when": ""}, "You build ticket")
	ok(t, p.lead, "write_ticket", map[string]any{"number": n, "text": "A bell.\n\nProven when: there is a bell"}, &made)
	if i := p.h.See(n); board.ProvenWhen(i.Text) != "the bell rings twice" || !strings.Contains(i.Text, "A bell.") || !strings.Contains(made.Note, "stays as it was") {
		t.Errorf("with another text: %q, %q", i.Text, made.Note)
	}
	fails(t, p.hand, "write_ticket", map[string]any{"number": n, "proven_when": "x"}, "says what a ticket is, when it is proven")

	// Who does not build it can change it, and a new text does not lose it.
	n = p.made(nil)
	ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "in-progress"}, nil)
	ok(t, p.lead, "write_ticket", map[string]any{"number": n, "text": "Another text."}, nil)
	if got := board.ProvenWhen(p.h.See(n).Text); got != "a person walks through" {
		t.Errorf("a new text says %q", got)
	}
	ok(t, p.lead, "write_ticket", map[string]any{"number": n, "proven_when": "two persons walk through"}, nil)
	if got := board.ProvenWhen(p.h.See(n).Text); got != "two persons walk through" {
		t.Errorf("the lead says %q", got)
	}
}

// The ticket that Agenity itself has put into a project counts apart. What the person asked for gets one of its own.
func TestTheTicketOfAgenityStaysWhatItIs(t *testing.T) {
	p := proving(t, "gitea")
	n := p.made(map[string]any{"title": "Each change is tried out", "agent": ""})
	p.rt.PutThere(p.h.Repo(), n, "")
	if !p.is(n).Own {
		t.Fatal("it is not Agenity's own")
	}
	was := p.h.See(n)
	for _, other := range []map[string]any{{"title": "Good morning in five languages"}, {"text": "A page."}, {"proven_when": "a person reads it"}} {
		other["number"], other["column"] = n, "in-progress"
		fails(t, p.lead, "write_ticket", other, "is Agenity's own", "nothing was changed", "without number")
	}
	if i := p.h.See(n); i.Title != was.Title || i.Text != was.Text || !slices.Equal(i.Labels, was.Labels) {
		t.Errorf("it is %+v, and was %+v", i, was)
	}
	ok(t, p.lead, "write_ticket", map[string]any{"number": n, "title": was.Title, "column": "in-progress", "comment": "I begin."}, nil) // the work at it goes on as at every one
	p.stands("while somebody works at it", n, ledger.InWork)
	if m := p.made(map[string]any{"title": "Good morning in five languages"}); p.is(m).Own {
		t.Error("a new one is Agenity's own too")
	}
}

// What nobody wants any more is no work that is left, and it is not proven.
func TestATicketThatNobodyWants(t *testing.T) {
	for _, kind := range []string{"github", "gitlab", "gitea"} {
		t.Run(kind, func(t *testing.T) {
			p := proving(t, kind)
			n := p.made(nil)
			fails(t, p.hand, "write_ticket", map[string]any{"number": n, "dropped": "too much work"}, "whether anybody still wants it")
			fails(t, p.lead, "write_ticket", map[string]any{"number": n, "dropped": "x", "closed": true}, "dropped says why")
			ok(t, p.lead, "write_ticket", map[string]any{"number": n, "dropped": "There is no door any more."}, nil)
			i := p.h.See(n)
			if !i.Closed || len(i.Comments) != 1 || !strings.HasPrefix(i.Comments[0], "**Dropped.** There is no door") || kind == "github" && i.Reason != "not_planned" {
				t.Errorf("the ticket: %+v", i)
			}
			if is := p.is(n); is.Place() != "" || is.Proven || !is.Gone {
				t.Errorf("in the log: %+v", is)
			}
			fails(t, p.eyes, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "output": "x"}, "Nobody wants ticket")
		})
	}
}

// A chore is proven when everything still works a day later.
func TestAChoreWaitsForADay(t *testing.T) {
	p := proving(t, "github")
	n := p.made(map[string]any{"type": "chore"})
	ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "uat"}, nil)
	fails(t, p.eyes, "prove", map[string]any{"number": n, "passed": true, "seen": saw}, "is in since", "one day after it is in")
}

// A lead that builds a ticket itself does not choose an easier type for it once the work has begun.
func TestWhoBuildsItDoesNotChangeItsType(t *testing.T) {
	p := proving(t, "github")
	for _, kind := range []string{"bug", ""} {
		n := p.made(map[string]any{"type": kind, "agent": "", "column": "in-progress"})
		p.stands("begun", n, ledger.InWork)
		fails(t, p.lead, "write_ticket", map[string]any{"number": n, "type": "spike"}, "you do not change its type", "Nothing was changed")
		ok(t, p.lead, "write_ticket", map[string]any{"number": n, "type": cmp.Or(kind, "story"), "comment": "The handle is new."}, nil)
	}
	n := p.made(map[string]any{"type": "bug", "column": "in-progress"}) // it is with somebody else
	ok(t, p.lead, "write_ticket", map[string]any{"number": n, "type": "spike"}, nil)
}

// A lead that gives work away has not built it, in whatever order it does that. The log says who
// works there, and the lead can look whether it works.
func TestWhoGivesWorkAwayHasNotBuiltIt(t *testing.T) {
	for way, begins := range map[string]func(p *proofs) int{
		"in one call": func(p *proofs) int {
			return p.made(map[string]any{"column": "in-progress"})
		},
		"in one call for a ticket that is there": func(p *proofs) int {
			n := p.made(map[string]any{"agent": ""})
			ok(p.t, p.lead, "write_ticket", map[string]any{"number": n, "agent": "hand", "column": "in-progress"}, nil)
			return n
		},
		"into work first, and then given": func(p *proofs) int {
			n := p.made(map[string]any{"agent": "", "column": "in-progress"})
			ok(p.t, p.lead, "write_ticket", map[string]any{"number": n, "agent": "hand"}, nil)
			return n
		},
		"and the log was read between the two": func(p *proofs) int {
			n := p.made(map[string]any{"agent": "", "column": "in-progress"})
			if is := p.is(n); is.Who != "lead" {
				p.t.Errorf("nobody else has it, and it is with %q", is.Who)
			}
			ok(p.t, p.lead, "write_ticket", map[string]any{"number": n, "agent": "hand"}, nil)
			return n
		},
		"a person has put it into work": func(p *proofs) int {
			n := p.made(map[string]any{"agent": ""})
			p.is(n)
			if _, err := p.scribe.Puts(p.t.Context(), p.h.Repo(), n, ledger.InWork, ""); err != nil {
				p.t.Fatal(err)
			}
			ok(p.t, p.lead, "write_ticket", map[string]any{"number": n, "agent": "hand"}, nil)
			return n
		},
	} {
		t.Run(way, func(t *testing.T) {
			p := proving(t, "github")
			n := begins(p)
			if is := p.is(n); is.Who != "hand" || is.Place() != ledger.InWork {
				t.Errorf("it is with %q in %q", is.Who, is.Place())
			}
			p.is(n) // and to look again says nothing new
			events, err := p.log.Read(t.Context(), p.h.Repo(), time.Time{})
			if err != nil {
				t.Fatal(err)
			}
			if busy := ledger.Busy(events); busy["hand"] != n || len(busy) != 1 {
				t.Errorf("who works where: %v", busy)
			}
			over, want := 0, 1
			if strings.HasPrefix(way, "in one call") {
				want = 0
			}
			for _, e := range events {
				if e.Kind == ledger.WorkHandedOver {
					over++
				}
			}
			if over != want {
				t.Errorf("it was handed over %d times, and not %d", over, want)
			}
			if hands := ledger.Hands(events, n); slices.ContainsFunc(hands, func(h ledger.Hand) bool { return h.Agent == "lead" }) || len(hands) == 0 {
				t.Errorf("who worked on it: %+v", hands)
			}
			ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "uat"}, nil)
			p.is(n)
			seen := map[string]any{"number": n, "passed": true, "seen": saw, "output": "open"}
			fails(t, p.hand, "prove", seen, "You have built ticket")
			ok(t, p.lead, "prove", seen, nil)
			p.stands("and then", n, ledger.Proven)
		})
	}
}

// Of whom nobody knows who built it, no agent can prove it: it could be the one.
func TestNobodyKnowsWhoBuiltIt(t *testing.T) {
	p := proving(t, "github")
	p.h.Add(boardtest.Issue{Title: "A bell", Text: "Proven when: it rings", Labels: []string{"points/3"}, Closed: true})
	for _, a := range []agent{p.lead, p.eyes, p.hand} {
		fails(t, a, "prove", map[string]any{"number": 1, "passed": true, "seen": saw, "output": "ring"}, "Nobody knows who built ticket #1")
	}
	ok(t, p.lead, "write_ticket", map[string]any{"number": 1, "agent": "hand"}, nil)
	fails(t, p.hand, "prove", map[string]any{"number": 1, "passed": true, "seen": saw, "output": "ring"}, "You have built ticket")
	ok(t, p.eyes, "prove", map[string]any{"number": 1, "passed": true, "seen": saw, "output": "ring"}, nil)
	p.stands("then", 1, ledger.Proven)
}

// Whoever has it built does not say how big it is against those who have no part in it, but with what the
// person has said, or with what is asked for now.
func TestTheLeadDoesNotSizeWhatOthersHaveSized(t *testing.T) {
	p := proving(t, "github")
	n := p.made(nil)
	write := func(a map[string]any) string {
		t.Helper()
		a["number"] = n
		var said struct{ Note string }
		ok(t, p.lead, "write_ticket", a, &said)
		return said.Note
	}
	has := func(want string) {
		t.Helper()
		if is := p.h.See(n); !slices.ContainsFunc(is.Labels, func(l string) bool { return l == want }) {
			t.Errorf("it has the labels %q, and not %s", is.Labels, want)
		}
	}
	write(map[string]any{"points": 5})
	has("points/5")
	if err := p.scribe.Says(t.Context(), p.h.Repo(), ledger.Event{Ticket: n, Kind: ledger.TicketVoted, Data: ledger.Data{Points: 5, Cards: []ledger.Card{{Question: "count", Card: "5", Round: 1}}}}); err != nil {
		t.Fatal(err)
	}
	if note := write(map[string]any{"points": 1, "title": "The door opens by itself"}); !strings.Contains(note, "Your points were not taken: others who have no part in it have said 5") {
		t.Errorf("the lead hears %q", note)
	}
	has("points/5")
	if is := p.h.See(n); is.Title != "The door opens by itself" {
		t.Errorf("the rest of it was not done: %q", is.Title)
	}
	if note := write(map[string]any{"points": 8, "why": "The person wants two doors now."}); note != "" {
		t.Errorf("with a reason the lead hears %q", note)
	}
	has("points/8")
}

// The lead hears once of each ticket that waits, when its step ends, also when it did nothing itself.
func TestTheLeadHearsWhatWaitsForItsProof(t *testing.T) {
	p := proving(t, "github")
	var returned []int
	p.rt.KeepProofs(p.scribe.Unproven)
	p.rt.KeepSizes(func(string) []int { return returned })
	p.rt.HoldMethod(t.Context(), board.Covers(p.rt.StateDir()))
	ends := func(who agent) string {
		t.Helper()
		ok(t, who, "said", map[string]any{"turn": "begins"}, nil)
		var said map[string]string
		ok(t, who, "said", map[string]any{"text": "It is nine."}, &said)
		return said["reason"]
	}
	n := p.made(nil)
	ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "in-progress"}, nil)
	p.is(n)
	if said := ends(p.lead); said != "" {
		t.Errorf("before it is in: %s", said)
	}
	ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "uat"}, nil)
	p.is(n)
	if said := ends(p.hand); strings.Contains(said, "seen it work") {
		t.Errorf("a helper hears %s", said)
	}
	if said := ends(p.lead); !strings.Contains(said, fmt.Sprintf("Ticket #%d is in, and nobody has seen it work", n)) || !strings.Contains(said, "agenity.prove") {
		t.Errorf("the lead hears %q", said)
	}
	if who, let, idle := p.rt.LetPass(p.h.Repo(), n, time.Now(), time.Now()); who != "lead" || let || idle {
		t.Errorf("it has heard it a moment ago, and %s has let it pass: %v, %v", who, let, idle)
	}
	if said := ends(p.lead); said != "" { // the end of what it did about that
		t.Errorf("a second time: %s", said)
	}
	if _, let, _ := p.rt.LetPass(p.h.Repo(), n, time.Now(), time.Now()); !let {
		t.Error("its step is over without a question, and nobody asks in its place")
	}
	if _, let, _ := p.rt.LetPass(p.h.Repo(), n+1, time.Now(), time.Now()); let {
		t.Error("it has let another one pass of which it has never heard")
	}
	if said := ends(p.lead); said != "" {
		t.Errorf("a third time: %s", said)
	}

	// The same for those that nobody could size. It hears of one again only when that had a size meanwhile.
	for _, now := range []struct {
		back  []int
		hears string
	}{
		{[]int{7, 9}, "Tickets #7 and #9 came back: nobody could say how big they are. The newest comment of each says what is missing."},
		{[]int{7, 9}, ""}, {[]int{7, 9}, ""},
		{[]int{9}, ""}, {[]int{7, 9}, "Ticket #7 came back: nobody could say how big it is. Its newest comment says what is missing."},
	} {
		returned = now.back
		_, lead := p.rt.Get("lead")
		p.rt.Heard(runtime.Caller{ID: lead.AgentID, Name: "lead"}, "eyes") // it is told once until somebody writes to it
		if said := ends(p.hand); said != "" {
			t.Errorf("with %v a helper hears %q", now.back, said)
		}
		if said := ends(p.lead); now.hears == "" && said != "" || !strings.Contains(said, now.hears) {
			t.Errorf("with %v the lead hears %q, want %q", now.back, said, now.hears)
		}
	}
}
