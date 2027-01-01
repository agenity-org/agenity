package board

import (
	"context"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
)

// What somebody does here is in the log soon, and the page hears that there is news.
func TestTheLogHearsOfItSoon(t *testing.T) {
	h := boardtest.New(t, "gitea")
	h.Clock = time.Now
	h.Add(boardtest.Issue{Labels: []string{"points/3"}})
	s := scribe(t, h, nil)
	news := make(chan string, 100)
	s.OnNews(func(project string) { news <- project })
	state, err := s.Known(context.Background(), h.Repo(), false, time.Now())
	if err != nil || len(state.Days) != 1 || state.Days[0].Left != 3 {
		t.Fatalf("the first answer: %+v, %v", state, err)
	}
	if end := s.End(h.Repo(), state, time.Now()); end.No != ledger.Early || end.Done != 0 {
		t.Errorf("nothing is proven yet, and when it is done: %+v", end)
	}
	asked := h.Requests()
	if state, _ = s.Known(context.Background(), h.Repo(), false, time.Now()); h.Requests() != asked || state.Days[0].Left != 3 || len(state.Issues) != 1 || state.Issues[0].Points != 3 {
		t.Errorf("the server was asked again at once, or the answer is another one: %+v", state.Days)
	}
	h.Clock = func() time.Time { return time.Now().Add(2 * time.Second) } // a server counts in seconds
	h.Edit(1, func(i *boardtest.Issue) { i.Closed = true })
	s.Did(h.Repo(), ledger.Event{Ticket: 1, Kind: ledger.ProofPassed, By: ledger.By{Agent: "ada"}})
	for deadline := time.Now().Add(20 * time.Second); len(s.all()) < 5; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("nobody looked at the server")
		}
	}
	if got := <-news; got != h.Repo() {
		t.Errorf("there is news of %q", got)
	}
	if state, _ = s.Known(context.Background(), h.Repo(), false, time.Now()); state.Days[0].Left != 3 || state.Days[0].Built != 3 || state.Days[0].Proven != 0 || state.FromBefore != 0 {
		t.Errorf("after it was closed: %+v", state)
	}
	if err := s.Says(context.Background(), h.Repo(), ledger.Event{Ticket: 1, Kind: ledger.ProofPassed, By: ledger.By{Person: true}, Data: ledger.Data{How: ledger.Person}}); err != nil {
		t.Fatal(err)
	}
	state, _ = s.Known(context.Background(), h.Repo(), false, time.Now())
	if end := s.End(h.Repo(), state, time.Now()); state.Days[0].Left != 0 || !reflect.DeepEqual(end, ledger.When{}) {
		t.Errorf("nothing is left, and when it is done: %+v", end)
	}
	if state, err := (*Scribe)(nil).Known(context.Background(), h.Repo(), true, time.Now()); err != nil || state.Days != nil {
		t.Errorf("where nobody keeps a log: %+v, %v", state, err)
	}
}

// The scores are made once for each news, and a new version of their rules is written down once, so that the course can mark
// the day.
func TestTheScoresAndTheirRules(t *testing.T) {
	was, asked := newRules, 0
	defer func() { newRules = was }()
	newRules = func(log []ledger.Event) int {
		asked++
		for _, e := range log {
			if e.Kind == ledger.ScoresRuled {
				return 0
			}
		}
		return 2
	}
	h := boardtest.New(t, "gitea")
	h.Clock = func() time.Time { return time.Now().Add(-time.Hour) } // what changed a moment ago is not compared yet
	h.Add(boardtest.Issue{Labels: []string{"points/3"}, Text: "Needs: nothing\n\nProven when: it rains."})
	h.Add(boardtest.Issue{})
	s := scribe(t, h, nil)
	for range 3 {
		if err := s.Read(context.Background(), h.Repo()); err != nil {
			t.Fatal(err)
		}
	}
	var ruled []ledger.Event
	for _, e := range s.all() {
		if e.Kind == ledger.ScoresRuled {
			ruled = append(ruled, e)
		}
	}
	if len(ruled) != 1 || ruled[0].Data.Version != 2 || asked < 3 {
		t.Errorf("the rules were asked for %d times and are in the log as %+v", asked, ruled)
	}
	now := time.Now()
	is, err := s.Known(context.Background(), h.Repo(), false, now)
	if err != nil {
		t.Fatal(err)
	}
	scores := s.Scores(h.Repo(), is, now)
	if p := scores.Now[0].Parts; p[0].N != 1 || p[0].Of != 2 || p[1].N != 1 || p[2].N != 1 || p[2].Of != 2 || !slices.Equal(p[0].Tickets, []int{2}) {
		t.Errorf("one of two says when it is proven and what it needs: %+v", p)
	}
	if again := s.Scores(h.Repo(), is, now); &again.Now[0] != &scores.Now[0] {
		t.Error("they were made again, and nothing is new")
	}
	if there := s.Scores(h.Repo(), is, now.In(time.FixedZone("", 9*3600))); &there.Now[0] == &scores.Now[0] {
		t.Error("whose day ends at another time gets the days of somebody else")
	}
	if none := (*Scribe)(nil).Scores(h.Repo(), is, now); none.Now != nil {
		t.Errorf("where nobody keeps a log: %+v", none)
	}
}

// A server that takes long, or gives nothing, holds nobody up once something is known; and what went
// wrong stands beside what was known before.
func TestNobodyWaitsForTheGitServer(t *testing.T) {
	h := boardtest.New(t, "gitea")
	h.Clock = time.Now
	h.Add(boardtest.Issue{Title: "Socks", Labels: []string{"points/3"}})
	first := scribe(t, h, nil)
	if _, err := first.Known(context.Background(), h.Repo(), false, time.Now()); err != nil {
		t.Fatal(err)
	}
	s := NewScribe(first.stateDir, first.log, first.holders) // Agenity was started again
	news := make(chan string, 100)
	s.OnNews(func(project string) { news <- project })
	let := make(chan struct{})
	h.Hold(let)
	began := time.Now()
	is, err := s.Known(context.Background(), h.Repo(), false, time.Now())
	if err != nil || time.Since(began) > time.Second || len(is.Days) != 1 || is.Days[0].Left != 3 || !is.AsOf.IsZero() {
		t.Errorf("after %s: %+v, %v", time.Since(began), is, err)
	}
	// Who needs the tickets waits for the one answer that is on its way.
	got := make(chan Known, 1)
	go func() {
		is, _ := s.Known(context.Background(), h.Repo(), true, time.Now())
		got <- is
	}()
	select {
	case is := <-got:
		t.Errorf("it says that there are no tickets: %+v", is)
	case <-time.After(200 * time.Millisecond):
	}
	close(let)
	if is := <-got; len(is.Issues) != 1 || is.Issues[0].Title != "Socks" {
		t.Errorf("the tickets: %+v", is.Issues)
	}
	<-news // their titles

	h.Hold(nil)
	h.Fail(http.StatusServiceUnavailable)
	if err := s.Read(context.Background(), h.Repo()); err == nil {
		t.Fatal("the server is down")
	}
	if is, _ := s.Known(context.Background(), h.Repo(), true, time.Now()); is.Said == "" || len(is.Issues) != 1 || is.Days[0].Left != 3 || is.AsOf.IsZero() {
		t.Errorf("while it is down: %+v", is)
	}
	<-news
	h.Fail(0)
	if err := s.Read(context.Background(), h.Repo()); err != nil {
		t.Fatal(err)
	}
	if is, _ := s.Known(context.Background(), h.Repo(), true, time.Now()); is.Said != "" {
		t.Errorf("it is there again, and %q", is.Said)
	}
}

// The list of the tickets is there before what happened to them. Who asks in between waits for the rest of the
// answer: an empty log is no empty project.
func TestAnEmptyLogIsNoEmptyProject(t *testing.T) {
	h := boardtest.New(t, "gitea")
	h.Clock = time.Now
	h.Add(boardtest.Issue{Title: "Socks", Labels: []string{"points/3"}})
	let := make(chan struct{})
	h.Before = func(r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/timeline") {
			<-let
		}
	}
	s := scribe(t, h, nil)
	news := make(chan string, 100)
	s.OnNews(func(project string) { news <- project })
	asks := func(tickets bool) chan Known {
		got := make(chan Known, 1)
		go func() {
			is, err := s.Known(context.Background(), h.Repo(), tickets, time.Now())
			if err != nil {
				t.Error(err)
			}
			got <- is
		}()
		return got
	}
	first := asks(false)
	<-news // the list is there
	began := time.Now()
	if is := <-asks(true); len(is.Issues) != 1 || time.Since(began) > time.Second { // it shows the tickets already
		t.Errorf("after %s the Board has %+v", time.Since(began), is.Issues)
	}
	between := asks(false)
	select {
	case is := <-between:
		t.Errorf("it says that nothing is there: %+v", is.Days)
		between <- is
	case <-time.After(200 * time.Millisecond):
	}
	close(let)
	for who, got := range map[string]chan Known{"the first": first, "who asked in between": between} {
		if is := <-got; len(is.Days) != 1 || is.Days[0].Left != 3 {
			t.Errorf("%s got %+v", who, is.Days)
		}
	}
}

// Once all of a project was read nobody waits for its server, also when nothing is in it.
func TestAnEmptyProjectIsKnown(t *testing.T) {
	h := boardtest.New(t, "gitea")
	h.Clock = time.Now
	s := scribe(t, h, nil)
	if _, err := s.Known(context.Background(), h.Repo(), false, time.Now()); err != nil {
		t.Fatal(err)
	}
	goesOn := h.HoldLists(t)
	defer goesOn()
	k := s.of(h.Repo())
	s.mu.Lock()
	k.asked = time.Time{} // the answer is old
	s.mu.Unlock()
	began := time.Now()
	if is, err := s.Known(context.Background(), h.Repo(), false, time.Now()); err != nil || is.AsOf.IsZero() || time.Since(began) > time.Second {
		t.Errorf("after %s: %+v, %v", time.Since(began), is, err)
	}
}

// A server that has never answered: nothing is known, and it says why.
func TestAServerThatHasNeverAnswered(t *testing.T) {
	h := boardtest.New(t, "gitea")
	h.Fail(http.StatusServiceUnavailable)
	is, err := scribe(t, h, nil).Known(context.Background(), h.Repo(), false, time.Now())
	if err != nil || is.Said == "" || !is.AsOf.IsZero() || len(is.Days) != 0 || len(is.Course.Moments) != 0 {
		t.Errorf("%+v, %v", is, err)
	}
}

// The list of the tickets is here before what happened to them. Who wants to know how far a project is waits for that, and
// who wants its tickets has them.
func TestTheFirstListIsNotTheLog(t *testing.T) {
	h := boardtest.New(t, "gitea")
	h.Clock = time.Now
	h.Add(boardtest.Issue{Labels: []string{"points/3"}})
	listed, goesOn, known := make(chan bool, 10), make(chan bool), make(chan Known, 2)
	h.Before = func(r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/timeline") {
			listed <- true
			<-goesOn
		}
	}
	s := scribe(t, h, nil)
	asks := func() {
		is, err := s.Known(context.Background(), h.Repo(), false, time.Now())
		if err != nil {
			t.Error(err)
		}
		known <- is
	}
	go asks()
	<-listed
	go asks()
	if is, err := s.Known(context.Background(), h.Repo(), true, time.Now()); err != nil || len(is.Issues) != 1 {
		t.Errorf("the tickets: %+v, %v", is.Issues, err)
	}
	time.Sleep(50 * time.Millisecond)
	if n := len(known); n != 0 {
		t.Errorf("%d had an answer before the log had one", n)
	}
	close(goesOn)
	for range 2 {
		if is := <-known; len(is.Days) != 1 || is.Days[0].Left != 3 {
			t.Errorf("how far it is: %+v", is.Days)
		}
	}
}

// In a project without a ticket nothing happens, and still only the first one who asks waits for its server.
func TestAnEmptyProjectIsKnownToo(t *testing.T) {
	h := boardtest.New(t, "gitea")
	h.Clock = time.Now
	s := scribe(t, h, nil)
	if is, err := s.Known(context.Background(), h.Repo(), false, time.Now()); err != nil || is.AsOf.IsZero() || len(is.Days) != 0 {
		t.Fatalf("%+v, %v", is, err)
	}
	k, asked, goesOn := s.of(h.Repo()), make(chan bool, 10), make(chan bool)
	h.Before = func(*http.Request) { asked <- true; <-goesOn }
	defer close(goesOn)
	s.mu.Lock()
	k.asked = time.Now().Add(-2 * fresh)
	s.mu.Unlock()
	for range 2 {
		began := time.Now()
		if _, err := s.Known(context.Background(), h.Repo(), false, time.Now()); err != nil || time.Since(began) > patience/2 {
			t.Errorf("after %v: %v", time.Since(began), err)
		}
	}
	<-asked // it is read again meanwhile
}

// What the daemon itself writes into the log is news too.
func TestTheLogOfTheOthersIsNews(t *testing.T) {
	h := boardtest.New(t, "gitea")
	s := scribe(t, h, nil)
	var news []string
	s.OnNews(func(project string) { news = append(news, project) })
	e := ledger.Event{ID: "1", At: time.Now(), Project: h.Repo(), From: ledger.Own, Kind: ledger.LimitReached}
	if err := s.Log().Append(context.Background(), e, e); err != nil || len(news) != 1 || news[0] != h.Repo() {
		t.Errorf("%v, %v", news, err)
	}
	if err := s.Log().Append(context.Background(), ledger.Event{}); err == nil || len(news) != 1 {
		t.Errorf("what the log refuses is no news: %v", news)
	}
}

// A person reads of tickets while nobody has sized one, and of points from the first size on.
func TestAProjectWithoutSizes(t *testing.T) {
	h := boardtest.New(t, "gitea")
	h.Clock = time.Now
	h.Add(boardtest.Issue{})
	h.Add(boardtest.Issue{})
	if is, err := scribe(t, h, nil).Known(context.Background(), h.Repo(), false, time.Now()); err != nil || is.Days[0].Scope != 2 || !is.Days[0].InTickets() {
		t.Errorf("two tickets without a size: %+v, %v", is.Days, err)
	}
	h.Edit(1, func(i *boardtest.Issue) { i.Labels = []string{"points/5"} })
	if is, err := scribe(t, h, nil).Known(context.Background(), h.Repo(), false, time.Now()); err != nil || is.Days[0].Scope != 7 || is.Days[0].InTickets() {
		t.Errorf("one of them has a size: %+v, %v", is.Days, err)
	}
}

// Two people see two days while it is one date for both: the zone that a browser tells has no name, and the days of one
// are not those of the other.
func TestWhereADayEnds(t *testing.T) {
	h := boardtest.New(t, "gitea")
	now := time.Now().UTC()
	h.Clock = func() time.Time { return now.Add(-12*time.Hour - 30*time.Minute) }
	h.Add(boardtest.Issue{})
	h.Clock = time.Now
	s := scribe(t, h, nil)
	// Here it is one in the afternoon and there it is noon, so the ticket was made today here and yesterday there.
	ahead := 13*3600 - now.Hour()*3600 - now.Minute()*60 - now.Second()
	here, there := time.FixedZone("", ahead), time.FixedZone("", ahead-3600)
	for _, one := range []struct {
		in   *time.Location
		days int
	}{{here, 1}, {there, 2}, {here, 1}} {
		is, err := s.Known(t.Context(), h.Repo(), false, now.In(one.in))
		if err != nil || len(is.Days) != one.days {
			t.Errorf("at %s it has %d days, and not %d: %v", now.In(one.in).Format(time.TimeOnly), len(is.Days), one.days, err)
		}
	}
}
