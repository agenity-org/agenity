package board

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
)

// At each server an epic is made, changed, filled and closed in the same way, and is there without Agenity.
func TestAnEpicIsTheMilestoneOfEachServer(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		b, ctx := open(t, h, h.Token), context.Background()
		h.Add(boardtest.Issue{Title: "Colours"})
		e, err := b.WriteEpic(ctx, 0, EpicChange{Name: ptr(" The\nsettings "), Text: ptr("Each person has their own.")})
		if err != nil || e.Name != "The settings" || e.Text != "Each person has their own." || e.Closed || e.Number == 0 {
			t.Fatalf("made: %+v, %v", e, err)
		}
		if err := b.Change(ctx, 1, Change{Epic: &e.Number}); err != nil {
			t.Fatal(err)
		}
		i, err := b.Read(ctx, 1)
		if err != nil || i.epic() != e.Number || i.Epic.Name != "The settings" || !strings.HasPrefix(i.Epic.URL, h.Repo()+"/") {
			t.Errorf("the ticket is in %+v, %v", i.Epic, err)
		}
		if got := h.See(1).Milestone; got != 1 {
			t.Errorf("at the server it is in %d", got)
		}
		if err := b.Change(ctx, 1, Change{Title: ptr("Colour")}); err != nil || h.See(1).Milestone != 1 {
			t.Errorf("another title takes it out: %d, %v", h.See(1).Milestone, err)
		}
		if err := b.Change(ctx, 1, Change{Epic: ptr(0)}); err != nil || h.See(1).Milestone != 0 {
			t.Errorf("out of it: %d, %v", h.See(1).Milestone, err)
		}
		e, err = b.WriteEpic(ctx, e.Number, EpicChange{Name: ptr("Settings"), Closed: ptr(true)})
		if m := h.Milestones(); err != nil || !e.Closed || len(m) != 1 || m[0] != (boardtest.Milestone{Title: "Settings", Text: "Each person has their own.", Closed: true}) {
			t.Errorf("changed: %+v, %+v, %v", e, m, err)
		}
		if e, err = b.WriteEpic(ctx, e.Number, EpicChange{Closed: ptr(false)}); err != nil || e.Closed || h.Milestones()[0].Closed {
			t.Errorf("open again: %+v, %v", e, err)
		}

		_, err = b.WriteEpic(ctx, 0, EpicChange{Name: ptr("settings")})
		refused(t, err, http.StatusConflict, "There is an epic “Settings” already.")
		_, err = b.WriteEpic(ctx, 0, EpicChange{Name: ptr(" ")})
		refused(t, err, http.StatusUnprocessableEntity, "from 1 to 120 characters")
		_, err = b.WriteEpic(ctx, 0, EpicChange{Text: ptr("x")})
		refused(t, err, http.StatusUnprocessableEntity, "needs a name")
		_, err = b.WriteEpic(ctx, e.Number+9, EpicChange{Name: ptr("x")})
		refused(t, err, http.StatusNotFound, "not there any more")
		h.Silent = true
		refused(t, b.Change(ctx, 1, Change{Epic: &e.Number}), http.StatusUnprocessableEntity, "")

		for i := range 120 { // more than one page
			h.AddMilestone(boardtest.Milestone{Title: fmt.Sprint("Epic ", i), Closed: i%2 == 0})
		}
		if all, err := b.Epics(ctx); err != nil || len(all) != 121 {
			t.Errorf("%d epics are listed, %v", len(all), err)
		}
	})
}

func TestAnEpicByItsName(t *testing.T) {
	all := []Epic{{Number: 1, Name: "Pay", Closed: true}, {Number: 2, Name: "pay"}, {Number: 3, Name: "Read", Closed: true}}
	for name, want := range map[string]int{" PAY ": 2, "read": 3, "Write": 0, "": 0} {
		if e, there := EpicOf(all, name); e.Number != want || there != (want != 0) {
			t.Errorf("%q is %+v", name, e)
		}
	}
}

// The Board has the epics with what their tickets come to, and says for each ticket when it comes.
func TestTheBoardHasTheBacklog(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		settings := h.AddMilestone(boardtest.Milestone{Title: "Settings", Text: "What a person chooses"})
		pay := h.AddMilestone(boardtest.Milestone{Title: "Pay"})
		h.AddMilestone(boardtest.Milestone{Title: "Old", Closed: true})
		h.Add(boardtest.Issue{Title: "Colours", Text: "Proven when: it is blue", Labels: []string{"points/3"}, Milestone: 1})
		h.Add(boardtest.Issue{Title: "It flickers", Labels: []string{"type/bug"}, Milestone: 1})
		h.Add(boardtest.Issue{Title: "Size", Text: "Proven when: it is big", Labels: []string{"points/5", "status/in-progress"}, Milestone: 1})
		h.Add(boardtest.Issue{Title: "Alone", Labels: []string{"points/2"}})
		s := scribe(t, h, nil)
		s.read()
		table := func() Table {
			t.Helper()
			table, err := s.Table(context.Background(), h.Repo(), false)
			if err != nil {
				t.Fatal(err)
			}
			return table
		}
		is := table()
		var cards []string
		for _, c := range is.Cards {
			cards = append(cards, fmt.Sprintf("#%d %s %s %d epic %d", c.Number, c.Kind, c.When, c.Rank, c.Epic))
		}
		if want := []string{"#4 story later 3 epic 0", fmt.Sprintf("#3 story now 1 epic %d", settings), fmt.Sprintf("#2 bug unsized 4 epic %d", settings), fmt.Sprintf("#1 story next 2 epic %d", settings)}; !reflect.DeepEqual(cards, want) {
			t.Errorf("the cards are %q, and not %q", cards, want)
		}
		if is.Backlog.Tickets != 4 || is.Backlog.Kinds["bug"] != (ledger.Share{Open: 1, All: 1}) || is.Backlog.Kinds["story"].All != 3 || is.Backlog.Points <= 10 {
			t.Errorf("the backlog: %+v", is.Backlog)
		}
		if len(is.Epics) != 3 || is.Epics[0].Name != "Settings" || is.Epics[0].Tickets != 3 || is.Epics[0].Text != "What a person chooses" || is.Epics[1].Number != pay || is.Epics[1].Tickets != 0 || is.Epics[1].Parts == nil || is.Epics[2].Name != "Old" {
			t.Errorf("the epics: %+v", is.Epics)
		}
		if is.NoEpic.Tickets != 1 || is.NoEpic.Points != 2 {
			t.Errorf("in none of them: %+v", is.NoEpic)
		}
		for _, e := range is.Epics {
			if !strings.HasPrefix(e.URL, h.Repo()+"/") {
				t.Errorf("%s has the address %q", e.Name, e.URL)
			}
		}

		if is.Sprint != nil || is.InSprint != nil || is.Steps[0] != ledger.Wishes || is.Cards[1].Sprint {
			t.Errorf("no sprint runs, and the board has %+v, %+v, %q and %+v", is.Sprint, is.InSprint, is.Steps, is.Cards[1])
		}

		// Somebody puts a ticket into another one at the server, and the page hears it.
		heard := 0
		s.OnNews(func(string) { heard++ })
		h.Edit(4, func(i *boardtest.Issue) { i.Milestone, i.Updated = 2, time.Now().Add(time.Minute) })
		if s.read(); table().Cards[0].Epic != pay || heard == 0 {
			t.Errorf("what was changed there: %+v, heard %d times", table().Cards[0], heard)
		}
		if sheet, err := s.Sheet(context.Background(), h.Repo(), 4); err != nil || sheet.Epic == nil || sheet.Epic.Name != "Pay" || !reflect.DeepEqual(sheet.Epics, []EpicName{{pay, "Pay"}, {settings, "Settings"}}) {
			t.Errorf("the page of the ticket has the epic %+v of %+v, %v", sheet.Epic, sheet.Epics, err)
		}
	})
}

// A server that does not show its epics takes none of the others away.
func TestEpicsThatCannotBeRead(t *testing.T) {
	k := &kept{tickets: map[int]Issue{1: {URL: "https://git.example.org/ada/app/issues/1", Epic: &Epic{Number: 9, Name: "Of the group"}}}}
	page := func(string, int) string { return "https://git.example.org/ada/app/milestone/2" }
	if !k.showsEpics(epicsRead{all: []Epic{{Number: 2, Name: "Pay"}}, page: page}) || k.showsEpics(epicsRead{all: []Epic{{Number: 2, Name: "Pay"}}, page: page}) || k.showsEpics(epicsRead{err: context.Canceled}) {
		t.Error("what is new was not told apart")
	}
	if all := k.itsEpics(); len(all) != 2 || all[9].Name != "Of the group" || all[2].URL != "https://git.example.org/ada/app/milestone/2" {
		t.Errorf("known are %+v", all)
	}
}

func TestThePersonAndTheEpics(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		h.Add(boardtest.Issue{Title: "Colours"})
		s, ctx := scribe(t, h, nil), context.Background()
		s.read()
		heard := 0
		s.OnNews(func(string) { heard++ })
		e, err := s.WritesEpic(ctx, h.Repo(), 0, EpicChange{Name: ptr("Settings")})
		if err != nil || heard == 0 {
			t.Fatalf("%v, heard %d times", err, heard)
		}
		if err := s.IntoEpic(ctx, h.Repo(), 1, e.Number); err != nil {
			t.Fatal(err)
		}
		n, err := s.Wants(ctx, h.Repo(), Wish{Title: "It flickers ", Text: "In the evening.", Kind: "bug", Epic: e.Number})
		if i := h.See(2); err != nil || n != 2 || i.Title != "It flickers" || i.Milestone != 1 || strings.Join(i.Labels, " ") != "type/bug" {
			t.Fatalf("made %d: %+v, %v", n, i, err)
		}
		is, err := s.Table(ctx, h.Repo(), false) // without a further look at the server
		if err != nil || is.Cards[0].Epic != e.Number || is.Cards[0].Kind != "bug" || is.Cards[1].Epic != e.Number || len(is.Epics) != 1 || is.Epics[0].Tickets != 2 {
			t.Errorf("the board has %+v and %+v, %v", is.Cards, is.Epics, err)
		}
		if err := s.IntoEpic(ctx, h.Repo(), 1, 0); err != nil || h.See(1).Milestone != 0 {
			t.Errorf("out of it: %+v, %v", h.See(1), err)
		}
		refused(t, s.IntoEpic(ctx, h.Repo(), 1, e.Number+40), http.StatusNotFound, "not there any more")
		_, err = s.Wants(ctx, h.Repo(), Wish{Title: " "})
		refused(t, err, http.StatusUnprocessableEntity, "needs a title")
		_, err = s.Wants(ctx, h.Repo(), Wish{Title: "x", Kind: "epic"})
		refused(t, err, http.StatusUnprocessableEntity, "story, bug, test, text, research")
		h.Silent = true
		n, err = s.Wants(ctx, h.Repo(), Wish{Title: "Third", Epic: e.Number})
		if refused(t, err, http.StatusUnprocessableEntity, "Ticket #3 is there, but not all of it: "); n != 3 {
			t.Errorf("it is not said which one was made: %d", n)
		}
	})
	var none *Scribe
	refused(t, none.IntoEpic(context.Background(), "x", 1, 1), noLog.Status, "")
}

// All its tickets are proven: one word about it, once, and only while it is news.
func TestAnEpicIsDone(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		h.Clock = time.Now
		h.AddMilestone(boardtest.Milestone{Title: "Settings"})
		h.AddMilestone(boardtest.Milestone{Title: "Empty"})
		for _, title := range []string{"Colours", "Sizes"} {
			h.Add(boardtest.Issue{Title: title, Text: "Proven when: it is there", Labels: []string{"points/3"}, Milestone: 1})
		}
		s, ctx := scribe(t, h, nil), context.Background()
		var said []string
		s.OnEpicDone(func(project string, e Epic, tickets int) {
			if project != h.Repo() {
				t.Errorf("it is said of %s", project)
			}
			said = append(said, fmt.Sprintf("%s %d", e.Name, tickets))
		})
		proves := func(numbers ...int) {
			t.Helper()
			for _, n := range numbers {
				if _, err := s.Puts(ctx, h.Repo(), n, ledger.Proven, "I saw it"); err != nil {
					t.Fatal(err)
				}
			}
			s.read()
			s.read()
		}
		s.read()
		if proves(1); len(said) != 0 {
			t.Errorf("one of two is proven: %q", said)
		}
		if proves(2); strings.Join(said, ", ") != "Settings 2" {
			t.Errorf("both are proven: %q", said)
		}
		if is, err := s.Table(ctx, h.Repo(), false); err != nil || !is.Epics[len(is.Epics)-1].Done || is.Epics[0].Done {
			t.Errorf("on the board: %+v, %v", is.Epics, err)
		}
		// One comes back and is proven again: that is no news. One more ticket is.
		if _, err := s.Puts(ctx, h.Repo(), 1, ledger.InWork, "It is gone"); err != nil {
			t.Fatal(err)
		}
		if s.read(); true {
			proves(1)
		}
		if strings.Join(said, ", ") != "Settings 2" {
			t.Errorf("one came back: %q", said)
		}
		h.Add(boardtest.Issue{Title: "Voice", Text: "Proven when: one hears it", Labels: []string{"points/3"}, Milestone: 1})
		s.read()
		if proves(3); strings.Join(said, ", ") != "Settings 2, Settings 3" {
			t.Errorf("one more: %q", said)
		}
		if done := s.kinds(0, ledger.EpicDone); len(done) != 2 || done[1].Data.Nr == 0 || len(done[1].Data.Tickets) != 3 {
			t.Errorf("in the log: %+v", done)
		}
	})
}

// Whoever connects a project that was there before gets no word about what was done long ago.
func TestWhatWasDoneLongAgoIsNoNews(t *testing.T) {
	h := boardtest.New(t, "github")
	h.AddMilestone(boardtest.Milestone{Title: "Settings"})
	long := time.Now().Add(-90 * 24 * time.Hour)
	h.Add(boardtest.Issue{Title: "Colours", Closed: true, Milestone: 1, Created: long, Updated: long, Ended: long})
	s := scribe(t, h, nil)
	s.OnEpicDone(func(_ string, e Epic, _ int) { t.Errorf("%s is news", e.Name) })
	s.read()
	if is, err := s.Table(context.Background(), h.Repo(), false); err != nil || len(is.Epics) != 1 || !is.Epics[0].Done {
		t.Errorf("on the board: %+v, %v", is.Epics, err)
	}
	if done := s.kinds(0, ledger.EpicDone); len(done) != 1 {
		t.Errorf("in the log: %+v", done)
	}
}
