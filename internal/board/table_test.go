package board

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

func TestWhatATicketSaysOfItsProof(t *testing.T) {
	for text, want := range map[string]string{
		"":                "",
		"The door opens.": "",
		"It was proven when I sat there: I saw it.":                                                    "",
		"**Proven when:** a person has walked through.":                                                "a person has walked through.",
		"Now it is shut.\n\nProven when: a person\nhas walked through.\n\nMore.":                       "a person has walked through.",
		"Now it is shut.\r\n\r\n- proven when: it opens\r\n\r\nWritten by the agent `lea` in Agenity.": "it opens",
		"## Proven when\n\nIt opens.\n\n## Else":                                                       "It opens.",
		"### Proven when:\nIt opens.":                                                                  "It opens.",
		"Proven when:":                                                                                 "",
		"Proven when:\n\nWritten by the agent `lea` in Agenity.":                                       "",
	} {
		if got := ProvenWhen(text); got != want {
			t.Errorf("%q says %q, and not %q", text, got, want)
		}
	}
	for _, c := range [][3]string{
		{"", "it opens", "**Proven when:** it opens"},
		{"Now it is shut.", " it\nopens ", "Now it is shut.\n\n**Proven when:** it opens"},
		{"Now it is shut.\n\nProven when: a\nb\n\nMore.\n\nWritten by the agent `lea` in Agenity.", "it opens", "Now it is shut.\n\n**Proven when:** it opens\n\nMore."},
		{"Now it is shut.\n\nProven when: a\n\nMore.", "", "Now it is shut.\n\nMore."},
		{"Proven when: a", "it costs $1 and \\1", "**Proven when:** it costs $1 and \\1"},
	} {
		if got := WithProvenWhen(c[0], c[1]); got != c[2] || ProvenWhen(got) != inOneLine(c[1]) {
			t.Errorf("%q with %q is %q, and not %q", c[0], c[1], got, c[2])
		}
	}
	if got := []rune(ProvenWhen("Proven when: " + strings.Repeat("ä", 5000))); len(got) > mostProven+2 {
		t.Errorf("a very long one has %d characters", len(got))
	}
}

func TestATicketSaysWhatItNeeds(t *testing.T) {
	for text, want := range map[string]bool{
		"":                                       false,
		"It needs: an oven.":                     false,
		"This needs a door.":                     false,
		"Needs:":                                 false,
		"**Needs:**\n\nA door.":                  false,
		"Needs: nothing":                         true,
		"Now it is shut.\r\nNeeds: #3":           true,
		"- **Needs:** #3, #7":                    true,
		"Proven when: it opens\nneeds : the key": true,
	} {
		if got := SaysNeeds(text); got != want {
			t.Errorf("%q says what it needs: %v", text, got)
		}
	}
	for text, want := range map[string][]int{
		"After #3 somebody paints it.":        nil,
		"Needs: nothing. It was made with #4": {4},
		"Needs: #3":                           {3},
		"Now it is shut.\r\n- **Needs:** #7, #3 (the key), #7\r\n#9": {7, 3},
		"Needs: shop/web#3 and #12.\n\nProven when: #5 is over":      {12},
	} {
		if got := Needed(text); !slices.Equal(got, want) {
			t.Errorf("%q needs %v, and not %v", text, got, want)
		}
	}
}

func TestTheTypeOfATicket(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		b, ctx := open(t, h, h.Token), context.Background()
		h.Add(boardtest.Issue{Labels: []string{"type/bug", "points/3", "wall"}})
		for _, name := range []string{"task", "task", "", "", "spike"} {
			if err := b.Type(ctx, 1, name); err != nil {
				t.Fatal(err)
			}
			if i, err := b.Read(ctx, 1); err != nil || i.Type != name || i.Points != 3 || !slices.Contains(h.See(1).Labels, "wall") {
				t.Errorf("as %q it is %+v, %v", name, i, err)
			}
		}
		refused(t, b.Type(ctx, 1, "wish"), 400, "The type of a ticket is one of story, bug, task")
	})
}

func at(cards []Card) string {
	var all []string
	for _, c := range cards {
		all = append(all, fmt.Sprintf("%d %s", c.Number, c.Column))
	}
	slices.Sort(all)
	return strings.Join(all, ", ")
}

// The board says at once what it knows, and where a card stands follows from what happened and not
// from who says so: a ticket that was closed after this version came is built, and not proven.
func TestTheTable(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		later := atomic.Int64{} // the servers count in seconds
		h.Clock = func() time.Time { return time.Now().Add(time.Duration(later.Load())) }
		h.Add(boardtest.Issue{Title: "closed long ago", Closed: true, Labels: []string{"points/5"}})
		h.Add(boardtest.Issue{Title: "a wish", Labels: []string{"points/2", "type/bug", "wall", Free}})
		h.Add(boardtest.Issue{Title: "ready", Text: "Proven when: it opens", Labels: []string{"points/3"}, Assignees: []string{"ada"}})
		h.Add(boardtest.Issue{Title: "in work", Labels: []string{"points/8", "status/in-progress"}})
		h.Add(boardtest.Issue{Title: "aside", Labels: []string{"status/parked"}})
		ctx, s, news := context.Background(), scribe(t, h, map[int]string{4: "ada"}), atomic.Int32{}
		s.OnNews(func(repo string) {
			if repo != h.Repo() {
				t.Errorf("news of %q", repo)
			}
			news.Add(1)
		})
		shows := func(when, want string, points ...int) Table {
			t.Helper()
			table, err := s.Table(ctx, h.Repo()+".git", false)
			if err != nil || at(table.Cards) != want {
				t.Errorf("%s: the board shows %q, and not %q (%v)", when, at(table.Cards), want, err)
			}
			for i, c := range table.Columns {
				if c.ID != ledger.Columns[i] || c.Points != points[i] {
					t.Errorf("%s: the sums are %+v, and not %v", when, table.Columns, points)
				}
			}
			if aside := table.Columns[5]; aside.Unsized != 1 || aside.Guessed != 2 { // a guess stands beside the points
				t.Errorf("%s: the ticket without a size counts as %+v", when, aside)
			}
			return table
		}
		first := shows("at first", "1 proven, 2 wishes, 3 ready, 4 work, 5 parked", 2, 3, 8, 0, 5, 0)
		if c := first.Cards[3]; c.Number != 2 || c.Type != "bug" || !c.Free || c.Guessed || len(c.Labels) != 1 || c.Labels[0].Name != "wall" {
			t.Errorf("a card: %+v", c)
		}
		if c := first.Cards[1]; c.Agent != "ada" || c.Points != 8 {
			t.Errorf("who has it: %+v", c)
		}
		if c := first.Cards[0]; !c.Guessed || first.Server == "" || time.Since(first.AsOf) > time.Minute || news.Load() == 0 {
			t.Errorf("nobody has sized it: %+v, %+v", c, first)
		}

		// Nobody asks the server again for each page, and nobody waits for it.
		s.read()
		first.AsOf = s.of(h.Repo()).asOf
		h.Fail(500)
		asked := h.Requests()
		for range 5 {
			shows("again", "1 proven, 2 wishes, 3 ready, 4 work, 5 parked", 2, 3, 8, 0, 5, 0)
		}
		if h.Requests() != asked {
			t.Error("the server was asked again")
		}
		s.of(h.Repo()).asked = time.Time{}
		shows("while it does not answer", "1 proven, 2 wishes, 3 ready, 4 work, 5 parked", 2, 3, 8, 0, 5, 0)
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			if table, _ := s.Table(ctx, h.Repo(), false); strings.Contains(table.Said, "has a problem at the moment") && table.AsOf.Equal(first.AsOf) {
				break
			}
			if time.Now().After(end) {
				t.Fatal("nobody says that the server does not answer")
			}
		}
		h.Fail(0)

		// What somebody does here shows at once.
		later.Store(int64(2 * time.Second))
		b, before := open(t, h, h.Token), news.Load()
		for number, change := range map[int]Change{3: {Closed: ptr(true)}, 4: {Closed: ptr(true)}} {
			if err := b.Change(ctx, number, change); err != nil {
				t.Fatal(err)
			}
			s.Look(ctx, h.Repo(), number)
		}
		shows("after two were closed", "1 proven, 2 wishes, 3 built, 4 built, 5 parked", 2, 0, 0, 11, 5, 0)
		if news.Load() != before+2 {
			t.Errorf("%d news instead of 2", news.Load()-before)
		}
		s.read()
		shows("after the log has it", "1 proven, 2 wishes, 3 built, 4 built, 5 parked", 2, 0, 0, 11, 5, 0)
		if err := s.Says(ctx, h.Repo(), ledger.Event{Ticket: 3, Kind: ledger.ProofPassed, By: ledger.By{Agent: "eli"}, Data: ledger.Data{How: ledger.Seen, Note: 1}}); err != nil {
			t.Fatal(err)
		}
		shows("after somebody has seen it", "1 proven, 2 wishes, 3 proven, 4 built, 5 parked", 2, 0, 0, 8, 8, 0)
		state, err := s.Known(ctx, h.Repo(), false, time.Now())
		if day := state.Days[len(state.Days)-1]; err != nil || day.Proven != 8 || day.Built != 8 || day.Left != 10 {
			t.Errorf("the chart says something else: %+v, %v", day, err)
		}
	})
}

// A server that does not answer at all is a sentence for the person, and no empty board.
func TestTheTableWithoutItsServer(t *testing.T) {
	h := boardtest.New(t, "github")
	h.Fail(500)
	s := scribe(t, h, nil)
	if _, err := s.Table(context.Background(), h.Repo(), false); err == nil || !strings.Contains(err.Error(), "has a problem at the moment") {
		t.Errorf("it says %v", err)
	}
	if _, err := s.Table(context.Background(), "nothing", false); err == nil {
		t.Error("there is no such repository")
	}
}

// The clock of a server can be before ours. What is said here stands after what it says all the same.
func TestWhatIsSaidHereComesAfterWhatTheServerSaid(t *testing.T) {
	h := boardtest.New(t, "github")
	h.Clock = func() time.Time { return time.Now().Add(10 * time.Minute) }
	h.Add(boardtest.Issue{Labels: []string{"status/in-progress"}})
	h.Edit(1, func(i *boardtest.Issue) { i.Closed = true })
	s := scribe(t, h, nil)
	s.read()
	if err := s.Says(context.Background(), h.Repo(), ledger.Event{Ticket: 1, Kind: ledger.ProofFailed}, ledger.Event{Ticket: 1, Kind: ledger.ProofPassed, Data: ledger.Data{How: ledger.Person}}); err != nil {
		t.Fatal(err)
	}
	if is := ledger.Tickets(s.all())[1]; !is.Proven || is.Proof != ledger.Person {
		t.Errorf("the ticket is %+v", is)
	}
}

// Only the newest proven cards go to a page, and the sums count all of them.
func TestABoardWithManyTickets(t *testing.T) {
	h := boardtest.New(t, "github")
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	h.Clock = func() time.Time { now = now.Add(time.Second); return now }
	for n := range 500 {
		h.Add(boardtest.Issue{Closed: n%2 == 0, Labels: []string{"points/3"}, Text: strings.Repeat("a long text ", 100)})
	}
	s := scribe(t, h, nil)
	s.read()
	some, err := s.Table(context.Background(), h.Repo(), false)
	if err != nil || len(some.Cards) != 250+MostProven || some.Left != 150 || some.Columns[4].Points != 750 || some.Columns[0].Points != 750 {
		t.Errorf("%d cards, %d left out, %+v, %v", len(some.Cards), some.Left, some.Columns, err)
	}
	if last := some.Cards[len(some.Cards)-1]; last.Number != 2 || slices.ContainsFunc(some.Cards, func(c Card) bool { return c.Number == 299 }) || !slices.ContainsFunc(some.Cards, func(c Card) bool { return c.Number == 301 }) {
		t.Errorf("the wrong ones are left out, the last one is #%d", last.Number)
	}
	if all, _ := s.Table(context.Background(), h.Repo(), true); len(all.Cards) != 500 || all.Left != 0 {
		t.Errorf("all of them are %d", len(all.Cards))
	}
}

// The bar of the page: 300 ms with 500 tickets and 50,000 events. It takes a tenth of that, and many
// times as long while the tests look for races (tableMayTake).
func TestTheTableIsFast(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	h := boardtest.New(t, "github")
	now := time.Now().Add(-200 * day)
	h.Clock = func() time.Time { now = now.Add(time.Second); return now }
	for range 500 {
		h.Add(boardtest.Issue{Labels: []string{"points/3"}})
	}
	store, err := sqlite.NewStore(context.Background(), t.TempDir()+"/log.db")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	log := ledger.Open(store.Ledger())
	var events []ledger.Event
	for n := range 50000 {
		e := ledger.Event{ID: ledger.NewID(), At: now.Add(time.Duration(n) * 5 * time.Minute), Project: h.Repo(), Ticket: n%500 + 1, From: ledger.Own}
		e.Learned = e.At
		if e.Kind = ledger.WorkStarted; n%2 == 0 {
			e.Kind = ledger.TicketReady
		}
		events = append(events, e)
	}
	if err := log.Append(context.Background(), events...); err != nil {
		t.Fatal(err)
	}
	// What the processors work for it counts, and not the clock: a computer that has more to do makes nothing here slower.
	// The clock only says that it waits for nothing. The best of three tries, each with a scribe of its own, as only the
	// first table of one is the first.
	works := func() time.Duration {
		var all syscall.Rusage
		if err := syscall.Getrusage(syscall.RUSAGE_SELF, &all); err != nil {
			t.Fatal(err)
		}
		return time.Duration(all.Utime.Nano() + all.Stime.Nano())
	}
	times, clocks := map[string][]time.Duration{}, map[string][]time.Duration{}
	for range 3 {
		s := NewScribe(connected(t, runtime.GitProvider{Kind: runtime.GitProviderGitHub, RepoURL: h.URL, Token: h.Token}), log, func(string) map[int]ledger.By { return nil })
		if err := s.Read(context.Background(), h.Repo()); err != nil {
			t.Fatal(err)
		}
		for _, what := range []string{"the first time", "and again"} {
			before, began := works(), time.Now()
			table, err := s.Table(context.Background(), h.Repo(), false)
			clocks[what] = append(clocks[what], time.Since(began))
			times[what] = append(times[what], works()-before)
			if err != nil || len(table.Cards) != 500 {
				t.Errorf("%s: %d cards, %v", what, len(table.Cards), err)
			}
		}
	}
	for what, took := range times {
		if t.Logf("%s: %v of work, %v by the clock", what, took, clocks[what]); slices.Min(took) > tableMayTake || slices.Min(clocks[what]) > 10*tableMayTake {
			t.Errorf("%s: it took too long", what)
		}
	}
}
