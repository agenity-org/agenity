package runtime

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/own"
	"github.com/agenity-org/agenity/internal/rights"
)

// What is noted is cut out of the message of the person, in whole sentences. What a model writes otherwise does not
// count, and neither does half a sentence that says the opposite.
func TestTheirSentence(t *testing.T) {
	long := "I want " + strings.Repeat("really ", 80) + "that you write the names of cities in capital letters because of the labels"
	for _, c := range []struct{ name, message, quote, want string }{
		{"as it stands", "Hello. Write amounts without cents. Thanks!", "Write amounts without cents.", "Write amounts without cents."},
		{"other letters and marks", "Hello. Write amounts, without cents! Thanks", "write amounts without CENTS", "Write amounts, without cents!"},
		{"half a sentence", "Hello. Do not write amounts without cents. Thanks", "write amounts without cents", "Do not write amounts without cents."},
		{"two sentences", "Hello. No red. Never green either! Thanks", "No red. Never green either!", "No red. Never green either!"},
		{"two lines", "Rules:\n- no red\n- no green, please\nThanks", "no red\n- no green, please", "- no red\n- no green, please"},
		{"a word of theirs that is too short", "I said no to that.", "no", ""},
		{"a short sentence of theirs", "No red. Go on.", "no red", "No red."},
		{"not theirs", "Write amounts without cents.", "Write amounts in lira.", ""},
		{"parts of words", "Rewrite amounts without centsation.", "write amounts without cents", ""},
		{"words that stand apart", "Write amounts. They come without cents.", "Write amounts without cents", ""},
		{"nothing", "Write amounts.", " … ", ""},
		{"Arabic", "مرحبا. اكتب المبالغ بدون فلس. شكرا", "اكتب المبالغ بدون فلس", "اكتب المبالغ بدون فلس."},
		{"a very long sentence", long, "write the names of cities in capital letters", "… write the names of cities in capital letters …"},
		{"all of a very long sentence", long, long, ""},
	} {
		if got, secret := inTheirSentence(c.message, c.quote); got != c.want || secret {
			t.Errorf("%s: %q, want %q, and a secret: %v", c.name, got, c.want, secret)
		}
	}
}

// Words that say nothing alone can be the value of what was named before them. The rest of the message can be noted.
func TestTheirSentenceWithASecret(t *testing.T) {
	const message = "Never use red. The password of the till? Sunflower at midnight. The PIN is 4711. Write amounts without cents."
	for quote, want := range map[string]bool{"Never use red": false, "Sunflower at midnight": true, "The password of the till?": true, "The PIN is 4711": true, "Write amounts without cents": false} {
		if text, secret := inTheirSentence(message, quote); text == "" || secret != want {
			t.Errorf("%q: %q, a secret: %v", quote, text, secret)
		}
	}
}

// The person says something to a lead on the program of one maker, once. In the middle of its work the lead goes on with a
// program and a model of another maker. The next one has their sentences before it begins, in the same words. What they took back while the two changed places, the next one never hears of.
func TestWhatThePersonWantsGoesToAnotherMaker(t *testing.T) {
	h := newShiftHouse(t)
	h.connects()
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte(strings.Repeat("k", 40)), 0o600); err != nil {
		t.Fatal(err)
	}
	mine := own.Open(h.r.StateDir(), own.Places(h.r.StateDir(), secret, func(string) bool { return false }))
	h.r.KeepOwn(mine)
	h.r.OnOwn(OwnHooks{Said: func(agent string) []SaidByPerson {
		if agent != "lead" {
			return nil
		}
		return []SaidByPerson{{ID: "m-1", Text: "Call me Leyla in all my projects. And everywhere: no red buttons, please.", At: time.Now()}}
	}})
	lead := func() Caller { return Caller{ID: h.one("lead").id, Name: "lead"} }
	was := lead()
	name, err := h.r.Remember(was, "Call me Leyla")
	if err != nil {
		t.Fatal(err)
	}
	red, err := h.r.Remember(was, "no red buttons")
	if err != nil {
		t.Fatal(err)
	}
	if card := h.r.CardFor(was); !strings.Contains(card, name.Text) || !strings.Contains(card, red.Text) {
		t.Fatalf("the first one reads %q", card)
	}
	if d := h.one("lead"); d.spec.AgentSlug != "claude-code" {
		t.Fatalf("it begins on %s", d.spec.AgentSlug)
	}

	to := onto("opencode", "kimi-plan/k3.1-pro", "kimi")
	h.continues("lead", to)
	if _, err := mine.Forget("", red.ID); err != nil {
		t.Fatal(err)
	}
	h.goesOn("lead", to)
	now := lead()
	if now.ID == was.ID || h.one("lead").spec.AgentSlug != "opencode" {
		t.Fatalf("nobody else leads: %+v", h.one("lead"))
	}
	card := h.r.CardFor(now)
	if !strings.HasPrefix(card, cardHead) || !strings.Contains(card, "“"+name.Text+"”") || strings.Contains(card, "red") || strings.Contains(card, cardNew) {
		t.Errorf("the next one reads %q", card)
	}
	if again := h.r.CardFor(now); again != "" {
		t.Errorf("it reads it twice: %q", again)
	}
	// The same agent after a restart is a new conversation: it reads all of it again, and nothing about what was before.
	h.r.mu.Lock()
	for _, c := range h.r.credentials {
		if c.agent == now.ID {
			c.session += "-again"
		}
	}
	h.r.mu.Unlock()
	if again := h.r.CardFor(now); again != card {
		t.Errorf("after a restart it reads %q, and before it %q", again, card)
	}
	// The one before answers it for some minutes more. So it hears that one sentence is gone, and once it has ended nothing.
	if card := h.r.CardFor(was); !strings.Contains(card, cardNew) || !strings.Contains(card, name.Text) || strings.Contains(card, "red") {
		t.Errorf("the one before reads %q", card)
	}
	if _, err := mine.Note("", own.Thing{Text: "Short answers."}); err != nil {
		t.Fatal(err)
	}
	h.r.mu.Lock()
	last := h.r.desired[was.ID].spec.Name
	h.r.mu.Unlock()
	if err := h.r.Stop(last); err != nil {
		t.Fatal(err)
	}
	if card := h.r.CardFor(was); card != "" {
		t.Errorf("after its end the one before reads %q", card)
	}
	// Nothing of it lies where the programs of the agents read.
	for _, dir := range []string{h.state, h.folder, h.bin} {
		_ = filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
			if err == nil && e.Type().IsRegular() {
				if text, err := os.ReadFile(path); err == nil && strings.Contains(string(text), "Leyla") {
					t.Errorf("it stands in the clear in %s", path)
				}
			}
			return nil
		})
	}
	if all, err := mine.All(""); err != nil || !slices.ContainsFunc(all, func(is own.Thing) bool { return is.ID == name.ID }) {
		t.Errorf("it is still there: %v, %v", all, err)
	}
}

// Who has written to an agent that works for somebody else takes part in its project: also after a restart, also under the ID that
// they get when they become the first person, and until they are out.
func TestWhoTakesPartInAProject(t *testing.T) {
	h := newShiftHouse(t)
	h.connects()
	who := h.owned()
	lead := func() Caller { return Caller{ID: h.one("lead").id, Name: "lead"} }
	shared := func(when, person string, want ...string) {
		t.Helper()
		if got := h.r.SharedBy(person); !slices.Equal(got, append([]string{}, want...)) {
			t.Errorf("%s: %q shares %q, want %q", when, person, got, want)
		}
	}
	// Whoever takes part reads along: a document that lies elsewhere has to be open to each of them (docs/adr/0050).
	along := func(when string, want ...string) {
		t.Helper()
		if got := h.r.ReadAlong(lead()); !slices.Equal(got, want) {
			t.Errorf("%s: %q read along, want %q", when, got, want)
		}
	}
	team := h.one("lead").spec.Team
	shared("nobody else has written", "")
	along("nobody else has written", "")
	h.r.AnswersTo(lead(), "m-1", "")
	shared("Ada has written to her own agent", "")
	book := h.inBook(rights.Who{May: rights.Owns}, rights.Who{Person: "p-1", May: rights.Looks})
	shared("Grace may look into the project", "", team)
	along("Grace may look into the project", "", "p-1")
	must(t, book.LetGo(team, "p-1", "", ""))
	shared("Grace is let go", "")
	along("Grace is let go", "")
	h.r.KnowRights(nil)
	h.r.AnswersTo(lead(), "m-2", "p-1")
	h.r.AnswersTo(lead(), "m-3", "")
	shared("Grace has written, and Ada after her", "", team)
	shared("Grace has written, and works on nothing here", "p-1")
	along("Grace has written", "", "p-1")
	h.r.Shutdown(10 * time.Second)
	h.r = h.daemon()
	loop(t, h.r)
	until(t, "the lead is there again", func() bool { return h.one("lead").id != "" })
	h.r.KnowPeople(who)
	shared("after a restart", "", team)
	along("after a restart", "", "p-1")
	who.leaves("p-1")
	shared("Grace is out", "")
	along("Grace is out", "")
	who.comesBack("p-1")
	shared("Grace is back", "", team)
	h.r.IsFirstNow("p-1")
	shared("Grace is the first one now, and the agent works for her", "")
	h.r.AnswersTo(lead(), "m-4", "p-2")
	shared("Eve has written", "", team)
	along("Eve has written, and Grace is the first one", "", "p-2") // "" is whoever is the first one now
	if got := h.r.ReadAlong(Caller{ID: "nobody", Name: "lead"}); len(got) != 0 {
		t.Errorf("for one that is no agent here %q read along", got)
	}
	who.leaves("p-2")
	shared("Eve is out", "")
}

// Eve has said something for herself, and the lead has read it. The installation starts again and names Ada as the first person.
// The lead goes on for Eve, who has it under another ID now, and nothing of it is Ada's.
func TestWhatTheOneBeforeSaidGoesWithThem(t *testing.T) {
	h := newShiftHouse(t)
	h.connects()
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte(strings.Repeat("k", 40)), 0o600); err != nil {
		t.Fatal(err)
	}
	mine := own.Open(h.r.StateDir(), own.Places(h.r.StateDir(), secret, func(string) bool { return false }))
	if _, err := mine.Note("", own.Thing{Text: "Call me Leyla."}); err != nil {
		t.Fatal(err)
	}
	lead := func() Caller { return Caller{ID: h.one("lead").id, Name: "lead"} }
	reads := func(when, want string) {
		t.Helper()
		if card := h.r.CardFor(lead()); want == "" && card != "" || !strings.Contains(card, want) {
			t.Errorf("%s: it reads %q, want %q", when, card, want)
		}
	}
	again := func() {
		t.Helper()
		h.r.Shutdown(10 * time.Second)
		h.r = h.daemon()
		loop(t, h.r)
		until(t, "the lead is there again", func() bool { return h.one("lead").id != "" })
		h.r.KeepOwn(mine)
		h.owned()
	}
	h.r.KeepOwn(mine)
	h.owned()
	reads("Eve is the first person", "Leyla")
	again()
	reads("and after a restart", "Leyla")
	again()
	h.r.WasFirst("p-2")
	if err := mine.Settles([]string{"", "p-1", "p-2"}, func(id string, _ time.Time) string { return cmp.Or(id, "p-2") }); err != nil {
		t.Fatal(err)
	}
	reads("Ada is it, and the lead goes on for Eve", "Leyla")
	if got := h.r.SharedBy(""); len(got) > 0 {
		t.Errorf("Ada shares %q", got)
	}
	again()
	reads("after one more restart", "Leyla")
}
