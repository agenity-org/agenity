package board

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
)

// The sheet of a ticket has its whole way, who worked on it and with what, what was seen, and the
// words of each, on every Git server.
func TestTheSheetOfATicket(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		var later atomic.Int64 // each step is a second after the one before
		h.Clock = func() time.Time { return time.Now().Add(time.Duration(2+later.Load()) * time.Second) }
		s, ctx := scribe(t, h, map[int]string{1: "hand"}), context.Background()
		b, err := Open(s.stateDir, h.Repo())
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		must(err)
		s.read() // so proofs have begun
		h.Add(boardtest.Issue{Title: "The door opens", Text: "Now it is stuck.\n\n**Proven when:** a person walks through\n\nWritten by the agent `lead` in Agenity.", Labels: []string{"type/story", "points/3", "status/in-progress"},
			Comments: []string{"Which door?", "The red one.\n\nWritten by the agent `lead` in Agenity.", "**Proven.** I say so.\n\nWritten by the agent `hand` in Agenity."}})
		s.read()
		later.Add(1)
		h.Push("ada", "ticket-1-door")
		where, err := b.Fork(ctx)
		must(err)
		pull, err := b.Offer(ctx, where, "ticket-1-door", "Oil", "Refs #1.")
		must(err)
		later.Add(1)
		must(b.Merge(ctx, pull.Number, pull.Commit))
		h.Edit(1, func(i *boardtest.Issue) { i.Closed = true }) // as "Closes #1" does
		s.read()

		uses := func(who, id, model, activity string, out int64) {
			must(s.Says(ctx, h.Repo(), ledger.Event{Ticket: 1, By: ledger.By{Agent: who, ID: id, Model: model}, Kind: ledger.TokensUsed, Data: ledger.Data{Activity: activity, Calls: 1, In: 1000, Cached: 900, Out: out}}))
		}
		uses("hand", "h1", "big", ledger.Build, 50)
		uses("hand", "h1", "big", ledger.Build, 20)
		uses("hand", "h1", "small", ledger.Rework, 7) // it went on with another model
		uses("eyes", "e1", "small", ledger.Proving, 5)
		later.Add(1)
		same := func(text string) string { return text + "\n\nWritten by the agent `eyes` in Agenity." }
		eyes, hand := ledger.By{Agent: "eyes", ID: "e1", Model: "small"}, ledger.By{Agent: "hand", ID: "h1"}
		_, err = s.Prove(ctx, h.Repo(), Looked{Number: 1, By: eyes, Holder: hand, Seen: "The handle came off in my hand.", Sign: same})
		must(err)
		later.Add(1)
		must(s.puts(ctx, h.Repo(), b, Issue{Number: 1}, ledger.Ticket{}, ledger.Unproven, ledger.By{Person: true}))
		_, err = s.AsksForProof(ctx, h.Repo(), 1, ledger.By{Agent: "lead"}, ledger.By{Person: true}, hand, "whether the red is that of your shop", same)
		must(err)

		sheet, err := s.Sheet(ctx, h.Repo(), 1)
		must(err)
		if sheet.Text != "Now it is stuck." || sheet.Proven != "a person walks through" || !strings.HasPrefix(sheet.Rule, "Somebody has used it") || sheet.Card.Points != 3 || sheet.Card.Column != ledger.Unproven || sheet.Said != "" || sheet.NoPull != "" {
			t.Errorf("the sheet: %+v", sheet)
		}
		if a := sheet.Asked; a == nil || a.To != ledger.Person || a.By.Agent != "lead" || a.Words != "whether the red is that of your shop" {
			t.Errorf("who is asked: %+v", a)
		}
		var talk, hands, way []string
		for _, r := range sheet.Talk {
			talk = append(talk, r.Agent+": "+r.Text)
		}
		if got := strings.Join(talk, "; "); got != ": Which door?; lead: The red one.; hand: **Proven.** I say so." {
			t.Errorf("the talk: %s", got)
		}
		for _, one := range sheet.Hands {
			for _, u := range one.Uses {
				hands = append(hands, fmt.Sprintf("%s %s %s %d of %d", one.Agent, one.Model, u.Activity, u.Out, u.Calls))
			}
			if built := one.Agent != "eyes"; one.Built != built {
				t.Errorf("%+v has built it: %v", one, one.Built)
			}
		}
		if got := strings.Join(hands, "; "); got != "hand big build 70 of 2; hand small rework 7 of 1; eyes small proof 5 of 1" {
			t.Errorf("who worked on it: %s", got)
		}
		if a := sheet.Again; a == nil || a.Times < 2 {
			t.Errorf("for the so manieth time: %+v", a)
		}
		if p := sheet.Pulls; len(p) != 1 || p[0].Title != "Oil" || !p[0].Merged || p[0].Files != "4" || h.Kind != "gitlab" && (p[0].Added == nil || *p[0].Added != 30 || *p[0].Removed != 10) || h.Kind == "gitlab" && p[0].Added != nil {
			t.Errorf("the pull requests: %+v", p)
		}

		_, err = s.Prove(ctx, h.Repo(), Looked{Number: 1, By: eyes, Holder: hand, Passed: true, Seen: "I pressed the handle on the first page and stood in the next room.", Picture: []byte("a picture"), Sign: same})
		must(err)
		s.read()
		sheet, err = s.Sheet(ctx, h.Repo(), 1)
		must(err)
		if p := sheet.Proofs; len(p) != 2 || !p[0].Passed || p[0].Words != "I pressed the handle on the first page and stood in the next room." || p[0].Shown != ledger.Picture || p[1].Passed || p[1].Words != "The handle came off in my hand." || sheet.Asked != nil {
			t.Errorf("the proofs: %+v, asked %+v", p, sheet.Asked)
		}
		for _, m := range sheet.Way {
			way = append(way, m.Step)
		}
		// A GitLab does not say when a ticket got a label: Agenity finds that out a moment later.
		if got := strings.Join(way, " "); !strings.HasSuffix(got, " work review merged built returned built proven") || !strings.HasPrefix(got, "wishes ") {
			t.Errorf("the way: %s", got)
		}
		text, err := json.Marshal(sheet)
		must(err)
		for _, null := range []string{`"way":null`, `"hands":null`, `"proofs":null`, `"pulls":null`, `"talk":null`} {
			if strings.Contains(string(text), null) {
				t.Errorf("a page gets %s", null)
			}
		}

		// Without its server the sheet has what the log has, and says why the rest is missing.
		h.Fail(http.StatusBadGateway)
		sheet, err = s.Sheet(ctx, h.Repo(), 1)
		must(err)
		if sheet.Card.Title != "The door opens" || len(sheet.Way) != len(way) || len(sheet.Hands) != 4 && len(sheet.Hands) != 3 || !strings.Contains(sheet.Said, "has a problem at the moment") || sheet.NoPull == "" || len(sheet.Talk) != 0 {
			t.Errorf("without its server: %+v", sheet)
		}
		if _, err := s.Sheet(ctx, h.Repo(), 7); err == nil {
			t.Error("there is a sheet for a ticket that nobody knows")
		}
		h.Fail(0)
		_, err = s.Sheet(ctx, h.Repo(), 7)
		refused(t, err, http.StatusNotFound, "There is no issue #7")
	})
}

// What the person answers is a proof only when it says so. "It works, but" is not.
// Who gave a ticket a type a moment ago has not given it the other one that stands there now.
func TestWhoGaveATypeGaveNoOther(t *testing.T) {
	now := time.Now()
	did := []ledger.Event{{Ticket: 1, At: now, Kind: ledger.TicketTyped, By: ledger.By{Agent: "lead"}, Data: ledger.Data{Type: "bug"}}}
	for kind, want := range map[string]string{"bug": "lead", "spike": ""} {
		e := ledger.Event{Ticket: 1, At: now, Kind: ledger.TicketTyped, Data: ledger.Data{Type: kind}}
		if attribute(&e, did, nil); e.By.Agent != want {
			t.Errorf("%q made it a %s, and not %q", e.By.Agent, kind, want)
		}
	}
}

func TestWhatIsTheNameOfACheck(t *testing.T) {
	for said, want := range map[string][]string{
		"TestTheDoor": {"TestTheDoor"}, "`TestTheDoor/opens_at_once`": {"TestTheDoor", "opens_at_once", "TestTheDoor/opens_at_once"}, "web/tests/door.spec.ts": {"door.spec.ts", "web/tests/door.spec.ts"},
		"door.spec.ts › it opens at once": {"door.spec.ts", "door.spec.ts › it opens at once"}, "the door opens at once": {"the door opens at once"},
		"e2e-door": {"e2e-door"}, "الباب يفتح مرة واحدة": {"الباب يفتح مرة واحدة"},
		"yes": nil, "tests": nil, "all the tests": nil, "CI": nil, "smoke": nil, "": nil, "...": nil, "all tests passed": nil,
	} {
		if got := checkNames(said); !slices.Equal(got, want) {
			t.Errorf("%q is %q and not %q", said, got, want)
		}
	}
}

func TestOnlySoManyWordsAreAProof(t *testing.T) {
	for answer, want := range map[string]string{
		"It works": "true true ", " it works. ": "true true ", "It works!": "true true ",
		"It does not work": "true false It does not work", "it does not work yet": "true false it does not work yet",
		"It does not work: the hour is wrong.": "true false the hour is wrong.", "It does not work, the hour is wrong": "true false the hour is wrong", "It does not work\nنعم، الوقت خطأ": "true false نعم، الوقت خطأ",
		"It works, but the colour is wrong": "false false ", "Does it work?": "false false ", "You decide": "false false ", "": "false false ", "It works on my phone": "false false ", "İt does not wor": "false false ",
	} {
		is, passed, seen := Verdict(answer)
		if got := fmt.Sprint(is, " ", passed, " ", seen); got != want {
			t.Errorf("%q is %q and not %q", answer, got, want)
		}
	}
}
