package board

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/poker"
	"github.com/agenity-org/agenity/internal/runtime"
)

// chairs are seats without a model: each answers with what the test has for its question.
type chairs struct {
	mu    sync.Mutex
	free  []runtime.Seat
	says  func(q poker.Question, turn int, text string) string // "" for silence
	heard []string                                             // the question, the model, and all that this one got
	sat   []string                                             // the models, in the order in which they sat down
	ended int
	uses  ledger.Tokens
}

type chair struct {
	*chairs
	q     poker.Question
	model string
	turn  int
}

var (
	claude  = runtime.Seat{Program: "claude-code", Model: "opus", Name: "Opus", Account: "one"}
	claude2 = runtime.Seat{Program: "claude-code", Model: "opus", Name: "Opus", Account: "two"}
	gpt     = runtime.Seat{Program: "codex", Model: "gpt", Name: "GPT", Maker: "chatgpt", Account: "three"}
	glm     = runtime.Seat{Program: "opencode", Model: "glm", Name: "GLM", Maker: "glm-plan", Account: "four"}
)

func (c *chairs) Free(string, time.Time) []runtime.Seat { return c.free }

func (c *chairs) SitDown(where runtime.Seat, briefing string) (Sitter, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, q := range []poker.Question{poker.Count, poker.Compare, poker.Risk} {
		if briefing == poker.Briefing(q) {
			c.sat = append(c.sat, where.Name)
			return &chair{chairs: c, q: q, model: where.Name}, nil
		}
	}
	return nil, fmt.Errorf("a briefing that nobody knows: %s", briefing)
}

func (c *chair) Ask(ctx context.Context, text string) (string, error) {
	c.mu.Lock()
	c.turn++
	c.heard = append(c.heard, fmt.Sprintf("%s %s: %s", c.q, c.model, text))
	turn := c.turn
	c.mu.Unlock()
	if words := c.says(c.q, turn, text); words != "" {
		return words, nil
	}
	return "", errors.New(c.model + " gave no answer in time")
}

func (c *chair) End() ledger.Tokens {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ended++
	return c.uses
}

var askedFor = regexp.MustCompile(`one JSON list: ([0-9, ]+)`)

// cards answers with these for the tickets that are asked for: "7:3" is a 3 for ticket 7.
func cards(text, all, because string) string {
	var out []string
	for n := range strings.SplitSeq(askedFor.FindStringSubmatch(text)[1], ", ") {
		for one := range strings.FieldsSeq(all) {
			if number, card, _ := strings.Cut(one, ":"); number == n {
				out = append(out, fmt.Sprintf(`{"ticket": %s, "card": %q, "because": %q, "missing": ""}`, n, card, because))
			}
		}
	}
	return "Here they are:\n[" + strings.Join(out, ",") + "]"
}

type table struct {
	scribed
	*Dealer
	*chairs
	b *Board
}

func atATable(t *testing.T, free ...runtime.Seat) *table {
	t.Helper()
	h := boardtest.New(t, "github")
	var steps atomic.Int64 // its clock is an hour behind ours, and between two things a second goes by
	h.Clock = func() time.Time { return time.Now().Add(-time.Hour + time.Duration(steps.Add(1))*time.Second) }
	s := scribe(t, h, nil)
	b, err := Open(s.stateDir, h.Repo())
	if err != nil {
		t.Fatal(err)
	}
	seats := &chairs{free: free, uses: ledger.Tokens{Calls: 1, In: 1001, Cached: 500, Out: 21}}
	d := NewDealer(s.Scribe, nil, seats)
	d.time = dealTimes{first: 5 * time.Second, talk: 5 * time.Second, again: time.Hour}
	return &table{s, d, seats, b}
}

func (x *table) looks() {
	x.t.Helper()
	x.read()
	if err := x.Dealer.Look(x.t.Context(), x.h.Repo()); err != nil {
		x.t.Fatal(err)
	}
	x.read()
}

func (x *table) votes(number int) ledger.Event { return ledger.Votes(x.all())[number] }

func (x *table) has(number int, label string, comments ...string) {
	x.t.Helper()
	is := x.h.See(number)
	points := slices.DeleteFunc(slices.Clone(is.Labels), func(l string) bool { return !strings.HasPrefix(l, "points/") })
	if strings.Join(points, " ") != label {
		x.t.Errorf("#%d has the labels %q, want %q", number, is.Labels, label)
	}
	for _, words := range comments {
		if len(is.Comments) == 0 || !strings.Contains(is.Comments[len(is.Comments)-1], words) {
			x.t.Errorf("the last comment of #%d does not say %q: %q", number, words, is.Comments)
		}
	}
}

// Two say how big each ticket is that is ready and has no size. What they get says nothing about what
// anybody else has said: not the ticket, not its labels and comments, and not the other one.
func TestTwoSayItAndDoNotSeeEachOther(t *testing.T) {
	x := atATable(t, claude, claude2, gpt)
	x.read() // so proofs have begun
	const when = "\n\nProven when: a guest orders a bread"
	x.h.Add(boardtest.Issue{Title: "The menu", Text: "The list." + when, Labels: []string{"type/story", "points/8"}, Closed: true})
	x.h.Add(boardtest.Issue{Title: "The order page (5 points)", Text: "A page for orders.\nSize: 13\nThe lead says that is 3 points." + when, Labels: []string{"type/story", "for-13-guests"},
		Comments: []string{"Poker: 8 points, says Grace."}})
	x.h.Add(boardtest.Issue{Title: "Tidy the kitchen", Text: "All of it." + when, Labels: []string{"type/chore"}})
	x.h.Add(boardtest.Issue{Title: "Somebody wants cakes", Text: "Some day."})
	x.h.Add(boardtest.Issue{Title: "Has a size", Text: "It has." + when, Labels: []string{"points/2"}})
	x.h.Add(boardtest.Issue{Title: "The button does nothing", Text: "On a phone." + when, Labels: []string{"type/bug", "status/in-progress"}})
	x.h.Add(boardtest.Issue{Title: "Not now", Text: "Later." + when, Labels: []string{"status/parked"}})
	x.h.Add(boardtest.Issue{Title: "The shop is down", Text: "Since noon." + when, Labels: []string{"type/incident"}})
	x.h.Add(boardtest.Issue{Title: "Each change is tried out", Text: "By itself." + when, Labels: []string{"type/chore", "points/2"}, Closed: true})
	x.read()
	for _, e := range []ledger.Event{{Ticket: 1, Kind: ledger.ProofPassed, By: ledger.By{Person: true}, Data: ledger.Data{How: ledger.Person}},
		{Ticket: 9, Kind: ledger.ProofPassed, Data: ledger.Data{How: ledger.Checks}}, {Ticket: 9, Kind: ledger.TicketOwn}} {
		if err := x.Says(t.Context(), x.h.Repo(), e); err != nil {
			t.Fatal(err)
		}
	}
	x.says = func(q poker.Question, _ int, text string) string {
		if q == poker.Count {
			return cards(text, "2:3 3:1 6:1", "Two files and a test, thinks @grace")
		}
		return cards(text, "2:5 3:2 6:1", "It is like the menu")
	}
	x.looks()
	if fmt.Sprint(x.sat) != "[Opus GPT]" || x.ended != 2 {
		t.Errorf("there sat %q, and %d were let go", x.sat, x.ended)
	}
	x.has(2, "points/5", "**Poker: 5 points.** Two agents have said it, and neither has seen the card of the other one.", "- How much changes? **3** (Opus): Two files and a test, thinks @\u200bgrace",
		"- Which proven ticket is like it? **5** (GPT): It is like the menu", "\n\nWritten by the agent `Agenity` in Agenity.")
	x.has(6, "points/1", "**Poker: 1 point.**")
	x.has(3, "points/2", "**Poker: 2 points.**") // a chore too
	x.has(4, "")
	x.has(5, "points/2")
	x.has(7, "")
	x.has(8, "")
	if v := x.votes(2); v.Data.Points != 5 || len(v.Data.Cards) != 2 || v.Data.Cards[0] != (ledger.Card{Question: "count", Model: "Opus", Card: "3", Round: 1}) || v.Data.Note == 0 || v.Data.Sum == "" {
		t.Errorf("the log has %+v", v)
	}
	used := map[string]int64{}
	for _, e := range x.all() {
		if e.Kind == ledger.TokensUsed {
			used[fmt.Sprintf("#%d %s %s", e.Ticket, e.By.Model, e.Data.Activity)] += e.Data.In + e.Data.Out
		}
	}
	if fmt.Sprint(used) != "map[#2 GPT poker:341 #2 Opus poker:341 #3 GPT poker:341 #3 Opus poker:341 #6 GPT poker:340 #6 Opus poker:340]" {
		t.Errorf("the tokens: %v", used)
	}

	// All that they got, looked through for the cards of anybody.
	if len(x.heard) != 2 {
		t.Fatalf("they got %d texts", len(x.heard))
	}
	for _, text := range x.heard {
		_, body, _ := strings.Cut(text, "THE TICKETS")
		for _, no := range []string{"13", "5 points", "(5", "points", "Size", "Grace", "Poker", "type/", "status/", "Two files", "like the menu", "Has a size", "shop is down"} {
			if strings.Contains(body, no) {
				t.Errorf("somebody reads %q in\n%s", no, body)
			}
		}
		if !strings.Contains(body, "The order page") || !strings.Contains(body, "A page for orders.") || !strings.Contains(body, "The button does nothing") {
			t.Errorf("somebody does not get the tickets:\n%s", body)
		}
		if !strings.Contains(text, `- 8: "The menu" (story)`) {
			t.Errorf("somebody does not get the measure:\n%s", text)
		}
		if strings.Contains(text, "is tried out") {
			t.Errorf("what Agenity itself has put there is no measure:\n%s", text)
		}
	}
	if a, b := strings.SplitN(x.heard[0], ": ", 2)[1], strings.SplitN(x.heard[1], ": ", 2)[1]; a != b {
		t.Errorf("they do not get the same:\n%s\n\n%s", a, b)
	}

	came := x.h.Requests()
	if err := x.Dealer.Look(t.Context(), x.h.Repo()); err != nil || x.h.Requests() != came || len(x.sat) != 2 {
		t.Errorf("all have a size, and it asks again: %v, %q", err, x.sat)
	}
}

// The sheet of a ticket has the cards with their reasons, and what it was like in the end. The person has
// the last word, and the cards stay beside it.
func TestTheSheetHasTheCards(t *testing.T) {
	x := atATable(t, claude, gpt, glm)
	const when = "\n\nProven when: somebody has paid"
	x.read()
	x.h.Add(boardtest.Issue{Title: "The till", Text: "It pays." + when, Labels: []string{"type/story"}, Comments: []string{"- How much changes? **8** (Opus): I only look like a card"}})
	x.h.Add(boardtest.Issue{Title: "Faster", Text: "All of it." + when, Labels: []string{"type/story"}})
	x.says = func(q poker.Question, turn int, text string) string {
		switch {
		case q == poker.Count && turn == 1:
			return `[{"ticket": 1, "card": 2, "because": "One file, says @grace"}, {"ticket": 2, "card": "?", "because": "Nobody says what", "missing": "Say which page is slow."}]`
		case q == poker.Compare && turn == 1:
			return `[{"ticket": 1, "card": 8, "because": "Nobody has paid here yet"}, {"ticket": 2, "card": "?", "because": "It is like nothing", "missing": "Say how fast it has to be."}]`
		}
		return cards(text, "1:5", "The bank can say no")
	}
	x.looks()
	sheet := func(number int) Sheet {
		t.Helper()
		is, err := x.Sheet(t.Context(), x.h.Repo(), number)
		if err != nil {
			t.Fatal(err)
		}
		return is
	}
	is := sheet(1)
	if is.Poker == nil {
		t.Fatalf("the sheet has no cards: %+v", is)
	}
	var got []string
	for _, c := range is.Poker.Cards {
		got = append(got, fmt.Sprintf("%d %s %s %s: %s", c.Round, c.Question, c.Model, c.Card.Card, c.Because))
	}
	if want := []string{"1 count Opus 2: One file, says @grace", "1 compare GPT 8: Nobody has paid here yet", "2 count Opus 5: The bank can say no", "2 compare GPT 5: The bank can say no", "2 risk GLM 5: The bank can say no"}; !slices.Equal(got, want) {
		t.Errorf("the cards are\n%s\nand not\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if is.Poker.Points != 5 || is.Card.Points != 5 || is.Yours || is.Poker.Like != 0 || len(is.Hands) != 0 {
		t.Errorf("it is %+v, %+v, with the hands %+v", is.Card, is.Poker, is.Hands)
	}
	if len(is.Talk) != 1 || !strings.Contains(is.Talk[0].Text, "I only look like a card") {
		t.Errorf("the talk has %+v", is.Talk)
	}
	if is := sheet(2); is.Poker == nil || is.Poker.Points != 0 || !slices.Equal(is.Poker.Missing, []string{"Say which page is slow.", "Say how fast it has to be."}) || is.Card.Column != ledger.Wishes {
		t.Errorf("what goes back: %+v, %+v", is.Card, is.Poker)
	}

	// The person says 8, and nobody asks again. An agent that changes the label later is not the person.
	for _, no := range []int{0, 4, 13, -1} {
		if err := x.Sizes(t.Context(), x.h.Repo(), 1, no); err == nil {
			t.Errorf("there is a card %d", no)
		}
	}
	if err := x.Sizes(t.Context(), x.h.Repo(), 1, 8); err != nil {
		t.Fatal(err)
	}
	x.looks()
	x.has(1, "points/8")
	if is := sheet(1); !is.Yours || is.Card.Points != 8 || is.Poker == nil || is.Poker.Points != 5 || len(is.Poker.Cards) != 5 {
		t.Errorf("after the word of the person: %v, %+v, %+v", is.Yours, is.Card, is.Poker)
	}
	if len(x.sat) != 3 {
		t.Errorf("somebody was asked again: %q", x.sat)
	}
	x.Did(x.h.Repo(), ledger.Event{Ticket: 1, Kind: ledger.TicketSized, By: ledger.By{Agent: "lead"}, Data: ledger.Data{Points: 3, Why: ledger.Asked}})
	if err := x.b.Estimate(t.Context(), 1, 3); err != nil {
		t.Fatal(err)
	}
	x.looks()
	if is := sheet(1); is.Yours || is.Card.Points != 3 {
		t.Errorf("an agent has said 3, and it is the word of the person: %v, %+v", is.Yours, is.Card)
	}

	// Before anybody has voted: then nobody is asked.
	x.h.Add(boardtest.Issue{Title: "The bell", Text: "It rings." + when, Labels: []string{"type/bug", "status/in-progress"}})
	x.read()
	if err := x.Sizes(t.Context(), x.h.Repo(), 3, 1); err != nil {
		t.Fatal(err)
	}
	x.looks()
	if is := sheet(3); !is.Yours || is.Poker != nil || len(x.sat) != 3 {
		t.Errorf("they vote on what the person has sized: %+v, %q", is.Poker, x.sat)
	}

	// What it was like in the end, by the tokens that others here took.
	proves := func(number int, tokens int64) {
		t.Helper()
		if err := x.Says(t.Context(), x.h.Repo(), ledger.Event{Ticket: number, Kind: ledger.TokensUsed, By: ledger.By{Agent: "hand"}, Data: ledger.Data{Activity: ledger.Build, In: tokens}},
			ledger.Event{Ticket: number, Kind: ledger.ProofPassed, By: ledger.By{Person: true}, Data: ledger.Data{How: ledger.Person}}); err != nil {
			t.Fatal(err)
		}
	}
	for i, points := range []string{"points/2", "points/2", "points/8"} {
		x.h.Add(boardtest.Issue{Title: "Before", Text: "It was." + when, Labels: []string{"type/story", points}, Closed: true})
		x.read()
		proves(4+i, []int64{100_000, 110_000, 900_000}[i])
	}
	if err := x.Says(t.Context(), x.h.Repo(), ledger.Event{Ticket: 1, Kind: ledger.TokensUsed, By: ledger.By{Agent: "hand"}, Data: ledger.Data{Activity: ledger.Build, In: 800_000}}); err != nil {
		t.Fatal(err)
	}
	if _, err := x.Puts(t.Context(), x.h.Repo(), 1, ledger.Proven, ""); err != nil {
		t.Fatal(err)
	}
	if is := sheet(1); is.Poker.Like != 8 {
		t.Errorf("in the end it was like one of %d points", is.Poker.Like)
	}
	if err := x.Sizes(t.Context(), x.h.Repo(), 1, 5); err == nil {
		t.Error("the size of a proven ticket changes")
	}
}

// Only where they are far apart a third one comes, and all say it once more with the two reasons.
func TestOnlyWhereTheyAreFarApartTheyTalk(t *testing.T) {
	x := atATable(t, claude, gpt, glm)
	x.h.Add(boardtest.Issue{Title: "The till", Text: "It pays.\n\nProven when: somebody has paid", Labels: []string{"type/story"}})
	x.h.Add(boardtest.Issue{Title: "The bell", Text: "It rings.\n\nProven when: it rings", Labels: []string{"type/story"}})
	x.says = func(q poker.Question, turn int, text string) string {
		switch {
		case q == poker.Count && turn == 1:
			return cards(text, "1:2 2:2", "One file, so 2 points")
		case q == poker.Compare && turn == 1:
			return cards(text, "1:8 2:3", "Nobody has paid here yet, an 8 at least")
		case q == poker.Risk:
			return cards(text, "1:8", "The bank can say no")
		}
		return cards(text, "1:5", "The bank was not in my count")
	}
	x.looks()
	if fmt.Sprint(x.sat) != "[Opus GPT GLM]" || x.ended != 3 {
		t.Errorf("there sat %q, and %d were let go", x.sat, x.ended)
	}
	x.has(1, "points/5", "**Poker: 5 points.** The first two cards were far apart.", "First:\n\n- How much changes? **2** (Opus)", "Once more:\n\n- How much changes? **5** (Opus)", "- What can go wrong? **8** (GLM): The bank can say no")
	x.has(2, "points/3", "neither has seen")
	if v := x.votes(1); len(v.Data.Cards) != 5 || v.Data.Cards[4].Round != 2 {
		t.Errorf("the log has %+v", v.Data.Cards)
	}
	talks := 0
	for _, text := range x.heard {
		_, talk, is := strings.Cut(text, "ONCE MORE")
		if !is {
			continue
		}
		talks++
		if !strings.Contains(talk, "- Nobody has paid here yet") || !strings.Contains(talk, "- One file, so …") || strings.Contains(talk, "8") || strings.Contains(talk, "Opus") || strings.Contains(talk, "GPT") || strings.Contains(talk, "Ticket 2") {
			t.Errorf("in the talk somebody reads\n%s", talk)
		}
		if new := strings.HasPrefix(text, "risk"); new != strings.Contains(text, "It pays.") {
			t.Errorf("who has read the ticket gets it again, or who has not does not:\n%s", text)
		}
	}
	if talks != 3 {
		t.Errorf("%d have talked", talks)
	}
}

// A ticket that nobody can size goes back with what is missing, and is not asked about again before its text is another one.
func TestWhatNobodyCanSizeGoesBack(t *testing.T) {
	x := atATable(t, claude, gpt)
	x.h.Add(boardtest.Issue{Title: "Faster", Text: "All of it.\n\nProven when: it is faster", Labels: []string{"type/story"}})
	x.says = func(q poker.Question, _ int, text string) string {
		if strings.Contains(text, "under a second") {
			return cards(text, "1:3", "One query")
		}
		return `[{"ticket": 1, "card": "?", "because": "Nobody says what", "missing": "Say which page is slow, and how fast it has to be."}]`
	}
	x.looks()
	x.has(1, "", "**Poker: no size.** It goes back.", "What is missing before it can be sized:\n\n- Say which page is slow, and how fast it has to be.")
	if v := x.votes(1); v.Data.Points != 0 || v.Data.Cards[0].Card != "?" {
		t.Errorf("the log has %+v", v)
	}
	if got := x.Returned(x.h.Repo()); !slices.Equal(got, []int{1}) {
		t.Errorf("the lead hears of %v", got)
	}
	x.looks()
	came := x.h.Requests()
	if err := x.Dealer.Look(t.Context(), x.h.Repo()); err != nil || x.h.Requests() != came || len(x.sat) != 2 {
		t.Errorf("nothing has changed, and somebody is asked: %v, %d requests, %q", err, x.h.Requests()-came, x.sat)
	}
	if _, err := x.b.Comment(t.Context(), 1, "I think about it."); err != nil {
		t.Fatal(err)
	}
	x.looks()
	if len(x.sat) != 2 {
		t.Errorf("somebody has said something, and it is voted on again: %q", x.sat)
	}
	x.h.Edit(1, func(i *boardtest.Issue) {
		i.Text = "The order page.\n\nProven when: it is there in under a second"
	})
	x.looks()
	x.has(1, "points/3", "**Poker: 3 points.**")
	if got := x.Returned(x.h.Repo()); len(got) != 0 {
		t.Errorf("it has a size, and the lead hears of %v", got)
	}

	// Somebody takes the size away again. They want it so.
	x.h.Edit(1, func(i *boardtest.Issue) { i.Labels = []string{"type/story"} })
	x.looks()
	x.has(1, "")
	if len(x.sat) != 4 {
		t.Errorf("they have sat down %d times", len(x.sat))
	}
}

// What happens while they think, and when they do not answer.
func TestWhileTheyThink(t *testing.T) {
	const text = "It pays.\n\nProven when: somebody has paid"
	three := func(x *table) {
		x.says = func(_ poker.Question, _ int, text string) string { return cards(text, "1:3", "Two files") }
	}
	for name, c := range map[string]struct {
		free  []runtime.Seat
		begin func(x *table)
		sat   string
		label string
		says  []string
		fails bool
	}{
		"the person is faster": {free: []runtime.Seat{claude, gpt}, sat: "[Opus GPT]", label: "points/8", says: []string{"**Poker: 3 points.** Somebody has said 8 meanwhile, and that counts."}, begin: func(x *table) {
			x.says = func(q poker.Question, _ int, text string) string {
				if q == poker.Count {
					x.h.Edit(1, func(i *boardtest.Issue) { i.Labels = append(slices.Clone(i.Labels), "points/8") })
				}
				return cards(text, "1:3", "Two files")
			}
		}},
		"the ticket changes": {free: []runtime.Seat{claude, gpt}, sat: "[Opus GPT]", begin: func(x *table) {
			x.says = func(q poker.Question, _ int, text string) string {
				if q == poker.Count {
					x.h.Edit(1, func(i *boardtest.Issue) { i.Text = "It pays by card too.\n\nProven when: somebody has paid" })
				}
				return cards(text, "1:3", "Two files")
			}
		}},
		"one says nothing": {free: []runtime.Seat{claude, gpt}, sat: "[Opus GPT]", label: "points/3", says: []string{"One agent has said it. The other one gave no card in time."}, begin: func(x *table) {
			x.says = func(q poker.Question, _ int, text string) string {
				if q == poker.Count {
					return ""
				}
				return cards(text, "1:3", "Like the till")
			}
		}},
		"one learns how to say it": {free: []runtime.Seat{claude, gpt}, sat: "[Opus GPT]", label: "points/3", says: []string{"neither has seen"}, begin: func(x *table) {
			x.says = func(q poker.Question, turn int, text string) string {
				if q == poker.Count && turn == 1 {
					return `[{"ticket": 1, "card": "4", "because": "Between"}]`
				}
				if strings.HasPrefix(text, "Your cards were not taken: ticket 1 has the card \"4\"") {
					return `[{"ticket": 1, "card": 3, "because": "Between"}]`
				}
				return cards(text, "1:3", "Like the till")
			}
		}},
		"both say nothing":            {free: []runtime.Seat{claude, gpt}, sat: "[Opus GPT]", fails: true, begin: func(x *table) { x.says = func(poker.Question, int, string) string { return "" } }},
		"two subscriptions of one":    {free: []runtime.Seat{claude, claude2}, sat: "[Opus Opus]", label: "points/3", says: []string{"Two agents"}, begin: three},
		"one subscription":            {free: []runtime.Seat{claude}, sat: "[Opus]", label: "points/3", says: []string{"One agent has said it: there was room for one voice only."}, begin: three},
		"nobody has room":             {sat: "[]", begin: three},
		"poker has used a lot":        {free: []runtime.Seat{claude, gpt}, sat: "[Opus]", label: "points/3", says: []string{"room for one voice"}, begin: func(x *table) { three(x); x.uses3(1_100_000) }},
		"and the work ten times that": {free: []runtime.Seat{claude, gpt}, sat: "[Opus GPT]", label: "points/3", begin: func(x *table) { three(x); x.uses3(1_100_000, 40_000_000) }},
	} {
		t.Run(name, func(t *testing.T) {
			x := atATable(t, c.free...)
			x.h.Add(boardtest.Issue{Title: "The till", Text: text, Labels: []string{"type/story"}})
			x.read()
			c.begin(x)
			err := x.Dealer.Look(t.Context(), x.h.Repo())
			if (err != nil) != c.fails {
				t.Errorf("it says %v", err)
			}
			if fmt.Sprint(x.sat) != c.sat || x.ended != len(x.sat) {
				t.Errorf("there sat %q, and %d were let go", x.sat, x.ended)
			}
			x.has(1, c.label, c.says...)
			if v := x.votes(1); (v.ID != "") != (c.says != nil || c.label != "") {
				t.Errorf("the log has %+v", v)
			}
			if c.fails { // it does not go on asking
				if err := x.Dealer.Look(t.Context(), x.h.Repo()); err != nil || len(x.sat) != 2 {
					t.Errorf("it asks again at once: %v, %q", err, x.sat)
				}
			}
		})
	}
}

func (x *table) uses3(tokens ...int64) {
	x.t.Helper()
	for i, n := range tokens {
		if err := x.Says(x.t.Context(), x.h.Repo(), ledger.Event{Ticket: 1, Kind: ledger.TokensUsed, Data: ledger.Data{Activity: []string{ledger.Poker, ledger.Build}[i], In: n}}); err != nil {
			x.t.Fatal(err)
		}
	}
}

// It broke off when all was said and the size did not stand at the ticket yet: nobody is asked once more. And
// an incident gets its size when it works again, by one that compares.
func TestItGoesOnWhereItBrokeOff(t *testing.T) {
	x := atATable(t, claude, gpt)
	x.h.Add(boardtest.Issue{Title: "The till", Text: "It pays.\n\nProven when: somebody has paid", Labels: []string{"type/story"}})
	x.read()
	issue, err := x.b.Read(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := x.Says(t.Context(), x.h.Repo(), ledger.Event{Ticket: 1, Kind: ledger.TicketVoted, Data: ledger.Data{Points: 5, Sum: sumOf(issue), Cards: []ledger.Card{{Question: "count", Card: "5", Round: 1}}}}); err != nil {
		t.Fatal(err)
	}
	x.looks()
	if x.has(1, "points/5"); len(x.sat) != 0 {
		t.Errorf("they are asked again: %q", x.sat)
	}
	dealt := func() bool {
		t.Helper()
		x.read()
		is, err := x.Table(t.Context(), x.h.Repo(), false)
		if err != nil {
			t.Fatal(err)
		}
		return is.Cards[0].Dealt
	}
	if !dealt() {
		t.Error("nobody hears that a person can still play")
	}
	if err := x.Sizes(t.Context(), x.h.Repo(), 1, 5); err != nil {
		t.Fatal(err)
	}
	if dealt() {
		t.Error("the person has said the same, and is asked again")
	}

	x.h.Add(boardtest.Issue{Title: "The shop is down", Text: "Since noon.\n\nProven when: it is up", Labels: []string{"type/incident", "status/completed"}})
	x.says = func(_ poker.Question, _ int, text string) string { return cards(text, "2:2", "Like the till") }
	x.looks()
	if x.has(2, "points/2", "Which proven ticket is like it?"); fmt.Sprint(x.sat) != "[Opus]" {
		t.Errorf("there sat %q", x.sat)
	}
}
