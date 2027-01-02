package mcpserver

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/runtime"
)

// What an agent reads first about its ticket: all that it needs to begin, and not more than it may have (docs/adr/0071).
func TestThePageOfATicket(t *testing.T) {
	p := proving(t, "github")
	p.h.Put("billing/invoice.go", "package billing\n\n// Next is the number of the next invoice.\nfunc Next() int { return last + 1 }\n")
	p.h.Put("AGENTS.md", "# Rules\n\nAsk before you add a library.\n")
	s, read, _ := learning(t, p.rt, p.h)
	p.server.Memory, p.server.Lessons = s.Memory, s.Lessons
	read()

	door := p.made(nil)
	hinge := p.made(map[string]any{"title": "Oil for the hinge", "agent": "eyes"})
	ok(t, p.hand, "write_ticket", map[string]any{"number": door, "column": "in-progress"}, nil)
	ok(t, p.hand, "write_ticket", map[string]any{"number": door, "column": "uat"}, nil)
	ok(t, p.eyes, "prove", map[string]any{"number": door, "passed": true, "seen": saw, "output": "open"}, nil)
	var learned struct{ ID string }
	ok(t, p.hand, "learn", map[string]any{"title": "Invoice numbers must have no gaps", "text": "Take the number in the same transaction.", "rests_on": []string{"billing/invoice.go#L3-L4"}}, &learned)
	ok(t, p.lead, "judge_lesson", map[string]any{"id": learned.ID, "verdict": "right"}, nil)
	read()

	p.is(hinge) // the log has read it
	words := fmt.Sprintf("Needs: #%d, #%d, shop/other#9\n\nA company gets one invoice for a month. Its number comes from billing/invoice.go, and `no/such.go` is not there.", door, hinge)
	ticket := func(title, text string) runtime.Ticket {
		return runtime.Ticket{Repo: p.h.Repo(), Number: p.made(map[string]any{"title": title, "text": text, "proven_when": "the book-keeper finds one invoice for May"})}
	}
	short, long := ticket("Invoices for companies", words), ticket("Invoices for companies abroad", words+"\n\n"+strings.Repeat("And this has to be thought of as well. ", 700))
	for _, c := range []struct {
		name  string
		of    runtime.Ticket
		title string
		back  string
	}{{"short", short, "Invoices for companies", ""}, {"long", long, "Invoices for companies abroad", ""}, {"back", long, "Invoices for companies abroad", "- The sum is wrong.\n- " + strings.Repeat("Still wrong. ", 150)}} {
		t.Run(c.name, func(t *testing.T) {
			page := p.server.Page(t.Context(), "hand", c.of, c.back)
			for _, want := range []string{
				fmt.Sprintf("Your ticket is #%d “%s”", c.of.Number, c.title), "**Proven when:** the book-keeper finds one invoice for May\n", fmt.Sprintf("`agenity.write_ticket` with number %d and column uat", c.of.Number), "> A company gets one invoice for a month.", fromOthers,
				fmt.Sprintf("- #%d “The door opens”: it is in, and somebody has seen it work (hand)\n- #%d “Oil for the hinge”: nobody has begun with it\n\n", door, hinge),
				"names\n- billing/invoice.go\n\n", "They stand in AGENTS.md. ", "\n- Invoice numbers must have no gaps (", "docs/lessons/invoice-numbers-must-have-no-gaps.md",
			} {
				if !strings.Contains(page, want) {
					t.Errorf("%q is not on the page: %q", want, page)
				}
			}
			if n := utf8.RuneCountInString(page); n > mostOnPage || c.name == "long" && n < mostOnPage-700 {
				t.Errorf("it has %d characters", n)
			}
			if strings.Contains(page, "has the rest, and its comments") != (c.name != "short") || strings.Contains(page, "It came back twice") != (c.back != "") || !strings.Contains(page, c.back) {
				t.Errorf("the page:\n%s", page)
			}
			if strings.Count(page, "Proven when") != 1 {
				t.Errorf("it says twice when it is proven:\n%s", page)
			}
		})
	}

	p.is(short.Number)
	p.h.Fail(http.StatusBadGateway)
	if page := p.server.Page(t.Context(), "hand", short, ""); !strings.Contains(page, "What it says cannot be read now. Read it with `agenity.ticket` before you begin.") || !strings.Contains(page, "the book-keeper") {
		t.Errorf("while the server does not answer: %q", page)
	}
	p.h.Fail(0)
	if page := p.server.Page(t.Context(), "hand", runtime.Ticket{Repo: p.h.Repo(), Number: 99}, ""); page != "" {
		t.Errorf("a page about a ticket that is not there: %q", page)
	}
}

// Whoever gives a ticket hears what becomes of it, and the agent that it is the next one.
func TestWhatBecomesOfATicketThatIsGiven(t *testing.T) {
	p := proving(t, "github")
	var mu sync.Mutex
	var pages []string
	p.rt.KeepWork(runtime.WorkHooks{Page: p.server.Page, Once: func(name, id, text string) error {
		mu.Lock()
		defer mu.Unlock()
		pages = append(pages, name+": "+text)
		return nil
	}})
	go p.rt.FollowShifts(t.Context())
	_ = os.Remove(filepath.Join(p.dir, "credential"))
	ok(t, p.lead, "spawn", map[string]any{"name": "maker", "agent": "telling"}, nil)
	t.Cleanup(func() { _ = p.rt.Stop("maker") })
	maker := overPOST(p.base+"/mcp", credentialIn(t, p.dir), "")
	note := func(by agent, number int, args map[string]any, want string) {
		t.Helper()
		args["number"] = number
		var got struct{ Note string }
		if ok(t, by, "write_ticket", args, &got); !strings.Contains(got.Note, want) {
			t.Errorf("after %v of #%d: %q", args, number, got.Note)
		}
	}
	one, two, three := p.made(map[string]any{"agent": ""}), p.made(map[string]any{"agent": ""}), p.made(map[string]any{"agent": ""})
	note(p.lead, one, map[string]any{"agent": "maker"}, "Send maker a message with the number, so that it begins.")
	note(p.lead, two, map[string]any{"agent": "maker"}, fmt.Sprintf("maker still works at #%d, so #%d waits until that one is handed in. Then it begins a new conversation for it by itself", one, two))
	note(p.lead, three, map[string]any{"agent": "hand"}, "Send hand a message with the number")
	ok(t, maker, "write_ticket", map[string]any{"number": one, "column": "in-progress"}, nil)
	_ = os.Remove(filepath.Join(p.dir, "credential"))
	note(maker, one, map[string]any{"column": "uat"}, fmt.Sprintf("Ticket #%d is your next one. End your turn now: you begin a new conversation for it by yourself.", two))
	for until := time.Now().Add(time.Minute); ; time.Sleep(50 * time.Millisecond) {
		mu.Lock()
		got := strings.Join(pages, "\n")
		mu.Unlock()
		if strings.HasPrefix(got, fmt.Sprintf("maker: Your ticket is #%d “Door 2 opens”", two)) {
			break
		}
		if time.Now().After(until) {
			t.Fatalf("it has not begun anew: %q", got)
		}
	}
	maker = overPOST(p.base+"/mcp", credentialIn(t, p.dir), "")

	// The first time it hears in its conversation what somebody saw, and the second time it begins anew.
	for i, want := range []string{"", "It came back for the second time, so maker begins a new conversation for it"} {
		ok(t, maker, "write_ticket", map[string]any{"number": two, "column": "in-progress"}, nil)
		ok(t, maker, "write_ticket", map[string]any{"number": two, "column": "uat"}, nil)
		seen := fmt.Sprintf("The handle came off in my hand, and that was look %d at it.", i)
		var got struct{ Told, Note string }
		ok(t, p.eyes, "prove", map[string]any{"number": two, "passed": false, "seen": seen}, &got)
		if got.Told != "maker" || !strings.HasPrefix(got.Note, want) || strings.Contains(p.post.last(), seen) != (i == 0) {
			t.Errorf("look %d: %+v, and the last message is %q", i, got, p.post.last())
		}
	}
}
