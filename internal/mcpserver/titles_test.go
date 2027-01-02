package mcpserver

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// A title says what will be there. How that is proven stands in the line for it, and no two open tickets of a project have one title.
func TestATitleSaysWhatWillBeThere(t *testing.T) {
	p := proving(t, "github")
	proof := "its test file is green with node --test, and the other ones too"
	for _, more := range []map[string]any{
		{"title": "Proven when: " + proof},
		{"title": "**proven when** " + proof},
		{"title": "Its test file  is green with node --test, and the other ones too.", "proven_when": proof},
		{"title": proof, "text": "**Proven when:** " + proof},
	} {
		fails(t, p.lead, "write_ticket", more, "what will be there", "proven_when", "nothing was made")
	}
	if all := len(p.h.Titles()); all != 0 {
		t.Fatalf("%d tickets were made", all)
	}

	n := p.made(map[string]any{"title": "Total of a basket"})
	fails(t, p.lead, "write_ticket", map[string]any{"title": "total of a  Basket."}, fmt.Sprintf("Ticket #%d", n), "has this title", "no second one was made")
	other := p.made(map[string]any{"title": "Total of a basket with a voucher"})
	fails(t, p.lead, "write_ticket", map[string]any{"number": other, "title": "Total of a basket"}, fmt.Sprintf("Ticket #%d", n), "Nothing was changed")
	fails(t, p.lead, "write_ticket", map[string]any{"number": other, "title": "Proven when: " + proof}, "proven_when", "Nothing was changed")
	ok(t, p.lead, "write_ticket", map[string]any{"number": other, "title": "Total of a basket with a voucher", "comment": "Ten percent."}, nil) // its own

	ok(t, p.lead, "write_ticket", map[string]any{"number": n, "dropped": "The shop has no basket."}, nil)
	if again := p.made(map[string]any{"title": "Total of a basket"}); again == n {
		t.Error("what is closed stands in the way of a new one")
	}

	// A model asks for several in one breath.
	var did sync.WaitGroup
	var mu sync.Mutex
	made := 0
	for range 6 {
		did.Go(func() {
			if got, err := p.lead("write_ticket", map[string]any{"title": "Shipping by weight"}); err == nil && !got.IsError {
				mu.Lock()
				made++
				mu.Unlock()
			}
		})
	}
	if did.Wait(); made != 1 {
		t.Errorf("of six at once with one title %d were made", made)
	}
}

// Whoever leads hears which tickets are not proven before the person hears that all is done, and hears it once.
func TestNobodyHearsThatAllIsDoneWhileItIsNot(t *testing.T) {
	p := proving(t, "github")
	p.rt.KeepDone(p.scribe.NotDone)
	_, lead := p.rt.Get("lead")
	asks := func() { p.rt.HeardPerson(runtime.Caller{ID: lead.AgentID, Name: "lead"}) }
	ends := func(words string) string {
		t.Helper()
		var said map[string]string
		ok(t, p.lead, "said", map[string]any{"text": words}, &said)
		return said["reason"]
	}
	heard := func(words string) (many int) {
		for _, e := range p.rt.Inbox() {
			if strings.Contains(e.Body, words) {
				many++
			}
		}
		return many
	}
	basket, weight := p.made(map[string]any{"title": "Total of a basket"}), p.made(map[string]any{"title": "Shipping by weight"})
	ok(t, p.hand, "write_ticket", map[string]any{"number": basket, "column": "in-progress"}, nil)

	asks()
	if first := ends("The basket is in work."); first != "" || heard("in work") != 1 {
		t.Errorf("while the work goes on it is told %q, and the person heard it %d times", first, heard("in work"))
	}
	ok(t, p.hand, "write_ticket", map[string]any{"number": basket, "column": "uat"}, nil)
	ok(t, p.eyes, "prove", map[string]any{"number": basket, "passed": true, "seen": saw, "output": "12.50"}, nil)
	p.stands("seen", basket, ledger.Proven)

	// With the tool, and the kind says that it is finished.
	want := fmt.Sprintf("ticket #%d “Shipping by weight” has not begun", weight)
	all := map[string]any{"name": "operator", "kind": "finished", "body": "All 2 tickets are completed and proven."}
	fails(t, p.lead, "send_to_session", all, "Nothing was sent", want)
	if heard("completed and proven") != 0 {
		t.Error("the person has heard it")
	}
	ok(t, p.lead, "send_to_session", map[string]any{"name": "operator", "kind": "finished", "ticket": basket, "body": "The basket adds up."}, nil) // that one is
	fails(t, p.lead, "send_to_session", map[string]any{"name": "operator", "kind": "finished", "ticket": weight, "body": "So does the weight."}, "Nothing was sent", want)
	if ok(t, p.lead, "send_to_session", all, nil); heard("completed and proven") != 1 {
		t.Error("the second time it does not go")
	}

	// With its last words: these are nothing that says so, and the state is enough.
	asks()
	if ends("What time is it where you are?"); heard("What time is it") != 1 {
		t.Error("a question waits")
	}
	asks()
	if first := ends("All of them work."); !strings.Contains(first, want) || !strings.Contains(first, "has not gone to them") || heard("All of them work") != 0 {
		t.Errorf("it is told %q, and the person heard it %d times", first, heard("All of them work"))
	}
	if first := ends("The basket works, the weight comes next."); first != "" || heard("the weight comes next") != 1 || heard("All of them work") != 0 {
		t.Errorf("then it is told %q", first)
	}
	asks()
	if first := ends("It is nine."); first != "" || heard("It is nine") != 1 {
		t.Errorf("about the same ticket it is told once more: %q", first)
	}

	// Another one is open. What it said is not lost when its program says nothing more.
	p.made(map[string]any{"title": "Pay by card"})
	asks()
	if first := ends("Everything is there."); !strings.Contains(first, "“Pay by card” has not begun") || heard("Everything is there") != 0 {
		t.Errorf("of the new one it is told %q", first)
	}
	if ends(""); heard("Everything is there") != 1 {
		t.Error("its words are gone")
	}
}
