package telling

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

// ears is a shelf with services that note what they hear.
type ears struct {
	mu    sync.Mutex
	on    []string
	says  func(hearer string, e connectors.Event) error // what it answers, nil: it takes each
	heard []string
	all   []connectors.Event
}

func (s *ears) Hearers() (all []connectors.Hearer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range s.on {
		all = append(all, connectors.Hearer{ID: id, Connector: id, Name: id})
	}
	return all
}

func (s *ears) HearersOf(string) []string { return s.on }
func (s *ears) TellsFor() time.Duration   { return time.Hour }

func (s *ears) Hear(_ context.Context, hearer string, e connectors.Event) error {
	s.mu.Lock()
	says := s.says
	s.mu.Unlock()
	if says != nil {
		if err := says(hearer, e); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.heard, s.all = append(s.heard, hearer+":"+e.ID), append(s.all, e)
	return nil
}

// are says which services are switched on now.
func (s *ears) are(on ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.on = on
}

func (s *ears) has() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.heard)
}

func (s *ears) answers(says func(hearer string, e connectors.Event) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.says = says
}

type book struct {
	t     *testing.T
	store persistence.Store
	ears  *ears
	log   ledger.Log
	tells *Teller
}

// opens is an Agenity with one service. It can be opened again over the same file.
func opens(t *testing.T, file string, of *ears) *book {
	t.Helper()
	store, err := sqlite.NewStore(t.Context(), file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	b := &book{t: t, store: store, ears: of}
	b.tells = &Teller{Store: store.Tellings(), Shelf: of, Project: func(repo string) string { return strings.TrimPrefix(repo, "git.example/") },
		Uses: func(project, _ string) bool { return project != "secret" }, Home: "https://agenity.example.com", wait: func(int) time.Duration { return 10 * time.Millisecond }}
	b.log = ledger.Telling(store.Ledger(), Hears(of), of.TellsFor, b.tells.News)
	return b
}

// runs lets it tell until the returned func is called.
func (b *book) runs() (ends func()) {
	ctx, cancel := context.WithCancel(b.t.Context())
	over := make(chan struct{})
	go func() { defer close(over); b.tells.Run(ctx) }()
	ends = func() { cancel(); <-over }
	b.t.Cleanup(ends)
	return ends
}

func (b *book) happens(project string, ids ...string) {
	b.t.Helper()
	for _, id := range ids {
		if err := b.log.Append(b.t.Context(), ledger.Event{ID: id, At: time.Now(), Project: "git.example/" + project, Ticket: 7, Kind: ledger.WorkBuilt, By: ledger.By{Agent: "ada"}, Data: ledger.Data{Pull: 12}, From: ledger.Own}); err != nil {
			b.t.Fatal(err)
		}
	}
}

func (b *book) until(what string, is func() bool) {
	b.t.Helper()
	for end := time.Now().Add(30 * time.Second); !is(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			told, _ := b.tells.Stands(b.t.Context(), "lake")
			b.t.Fatalf("%s: it never was so. It has heard %v, and it stands so: %+v", what, b.ears.has(), told)
		}
	}
}

func (b *book) stands() persistence.Told {
	b.t.Helper()
	told, err := b.tells.Stands(b.t.Context(), "lake")
	if err != nil {
		b.t.Fatal(err)
	}
	return told
}

func (b *book) heard(want ...string) {
	b.t.Helper()
	b.until(fmt.Sprintf("it hears %v", want), func() bool { return slices.Equal(b.ears.has(), want) })
}

// What a service hears: what happened, where, when, and a link. Once each, in their order, and what the log has already is no news.
func TestWhatAServiceHears(t *testing.T) {
	b := opens(t, filepath.Join(t.TempDir(), "a.db"), &ears{on: []string{"lake"}})
	b.runs()
	b.happens("shop", "a", "b", "a", "c")
	b.heard("lake:a", "lake:b", "lake:c")
	e := b.ears.all[0]
	if e.Kind != "work.built" || e.Project != "shop" || e.Ticket != 7 || e.Says != "Ticket 7: ada has merged the pull request 12." || e.Link != "https://agenity.example.com/app/?project=shop#/ticket/7" || time.Since(e.At) > time.Minute {
		t.Errorf("it hears %+v", e)
	}
	b.until("nothing waits", func() bool { is := b.stands(); return is.Waits == 0 && !is.Last.IsZero() && is.Fault == "" })
	old := ledger.Event{ID: "old", At: time.Now().Add(-2 * time.Hour), Project: "git.example/shop", Ticket: 1, Kind: ledger.TicketCreated, From: "github"}
	tokens := ledger.Event{ID: "tokens", At: time.Now(), Project: "git.example/shop", Kind: ledger.TokensUsed, Data: ledger.Data{Activity: ledger.Build}, From: ledger.Own}
	if err := b.log.Append(t.Context(), old, tokens); err != nil {
		t.Fatal(err)
	}
	b.happens("secret", "s")
	b.happens("shop", "d")
	b.heard("lake:a", "lake:b", "lake:c", "lake:d")
	b.until("what a project that does not use it has done waits for nobody", func() bool { return b.stands().Waits == 0 })
}

// A receiver that is away: the first one is tried again, those after it wait, and another project and another service go on.
func TestAReceiverThatIsAway(t *testing.T) {
	away := errors.New("lake does not answer")
	of := &ears{on: []string{"lake", "hill"}, says: func(hearer string, e connectors.Event) error {
		if hearer == "lake" && e.Project == "shop" {
			return away
		}
		return nil
	}}
	b := opens(t, filepath.Join(t.TempDir(), "a.db"), of)
	b.runs()
	b.happens("shop", "a", "b")
	b.happens("mill", "m")
	b.until("the others go on", func() bool {
		has := of.has()
		slices.Sort(has)
		return slices.Equal(has, []string{"hill:a", "hill:b", "hill:m", "lake:m"})
	})
	b.until("the page knows why", func() bool { is := b.stands(); return is.Waits == 2 && is.Fault == away.Error() && !is.Next.IsZero() })
	of.answers(nil)
	b.until("it hears all of them, in their order", func() bool {
		has := slices.DeleteFunc(of.has(), func(one string) bool { return strings.HasPrefix(one, "hill") })
		return slices.Equal(has, []string{"lake:m", "lake:a", "lake:b"})
	})
	b.until("nothing is open", func() bool { is := b.stands(); return is.Waits == 0 && is.Fault == "" && !is.Last.IsZero() })
}

// An Agenity that ends while a call is on its way tells it again when it is there again: with the same ID, and before those after it.
func TestARestartInTheMiddle(t *testing.T) {
	file, came, first := filepath.Join(t.TempDir(), "a.db"), make(chan connectors.Event, 8), true
	of := &ears{on: []string{"lake"}}
	b := opens(t, file, of)
	ctx, cancel := context.WithCancel(t.Context())
	of.answers(func(_ string, e connectors.Event) error {
		if came <- e; first {
			first = false
			cancel() // it has taken it, and its answer finds nobody any more
			return context.Canceled
		}
		return nil
	})
	b.happens("shop", "a", "b")
	b.tells.Run(ctx)
	if is := b.stands(); is.Waits != 2 || is.Fault != "" {
		t.Fatalf("when it ends: %+v", is)
	}
	_ = b.store.Close()
	again := opens(t, file, of)
	again.runs()
	again.heard("lake:a", "lake:b")
	one, two := <-came, <-came
	if one.ID != "a" || !one.At.Equal(two.At) || one.Says != two.Says || one.ID != two.ID || one.Link != two.Link {
		t.Errorf("the second time it is another one: %+v\n%+v", one, two)
	}
}

// One that the service does not take is laid aside, and the next one goes. A person sends it again.
func TestOneThatIsNotTaken(t *testing.T) {
	s := &connectors.Shelf{}
	if err := s.Hear(t.Context(), "none", connectors.Event{}); err == nil || connectors.Refused(err) {
		t.Errorf("nobody is there, and that is no no of a service: %v", err)
	}
	of := &ears{on: []string{"lake"}}
	b := opens(t, filepath.Join(t.TempDir(), "a.db"), of)
	old := &old{b.store.Tellings()} // each has waited for too long
	b.tells.Store = old
	of.answers(func(_ string, e connectors.Event) error {
		if e.ID == "a" {
			return errors.New("lake answers with an error (500)")
		}
		return nil
	})
	b.runs()
	b.happens("shop", "a", "b")
	b.heard("lake:b")
	b.until("it is laid aside", func() bool {
		is := b.stands()
		return is.Aside == 1 && is.Waits == 0 && strings.Contains(is.Fault, "500")
	})
	of.answers(nil)
	if err := b.tells.Again(t.Context(), "lake"); err != nil {
		t.Fatal(err)
	}
	b.heard("lake:b", "lake:a")
	b.until("nothing is open", func() bool { is := b.stands(); return is.Aside == 0 && is.Fault == "" })
}

type old struct{ persistence.TellingRepository }

func (o old) FirstTellings(ctx context.Context) ([]persistence.Telling, error) {
	all, err := o.TellingRepository.FirstTellings(ctx)
	for i := range all {
		all[i].Since = all[i].Since.Add(-2 * time.Hour)
	}
	return all, err
}

// The waits grow, they are not all the same, and none is longer than an hour.
func TestHowLongItWaits(t *testing.T) {
	for tries, most := range map[int]time.Duration{0: firstWait, 1: 2 * firstWait, 3: 8 * firstWait, 9: longWait, 400: longWait} {
		for range 50 {
			if is := later(tries); is > most || is <= most/2 {
				t.Errorf("after %d times it waits %v, and the most is %v", tries, is, most)
			}
		}
	}
}

// Each kind that can be told has a sentence, and none names another project.
func TestEachKindHasASentence(t *testing.T) {
	for _, kind := range ledger.Told() {
		one := persistence.LedgerRow{Kind: kind, Who: []byte(`{"person":true}`), Data: []byte(`{"project":"the-other-one","nr":5}`)}
		is, err := says(one)
		if err != nil || strings.Contains(is, "the-other-one") || !strings.HasPrefix(is, "A person ") || !strings.HasSuffix(is, ".") {
			t.Errorf("%s: %q %v", kind, is, err)
		}
	}
	if is, err := says(persistence.LedgerRow{Kind: string(ledger.RoundGreen), Who: []byte(`{}`), Data: []byte(`{}`)}); is != "A change has passed the checks." {
		t.Errorf("%q %v", is, err)
	}
}

// oneOld lets one event wait for longer than the limit, and the others not.
type oneOld struct {
	persistence.TellingRepository
	id string
}

func (o oneOld) FirstTellings(ctx context.Context) ([]persistence.Telling, error) {
	all, err := o.TellingRepository.FirstTellings(ctx)
	for i := range all {
		if all[i].Event.ID == o.id {
			all[i].Since = all[i].Since.Add(-2 * time.Hour) // the limit of these tests is one
		}
	}
	return all, err
}

// A service was switched off. What happened longer ago than the limit is over, and what happened a minute ago it hears when it is back.
func TestWhatIsNotOldIsHeardWhenItIsBack(t *testing.T) {
	b := opens(t, filepath.Join(t.TempDir(), "a.db"), &ears{on: []string{"lake"}})
	b.tells.Store = oneOld{b.store.Tellings(), "old"}
	b.happens("shop", "old", "new", "newer")
	b.ears.are()
	b.runs()
	b.until("the old one is over", func() bool { return b.stands().Waits < 3 })
	if is := b.stands(); is.Waits != 2 {
		t.Errorf("while it is off: %+v", is)
	}
	b.ears.are("lake")
	b.tells.News()
	b.heard("lake:new", "lake:newer")
}

// What was laid aside can be sent again for thirty days, also when something else was over meanwhile.
func TestWhatWasLaidAsideStays(t *testing.T) {
	b := opens(t, filepath.Join(t.TempDir(), "a.db"), &ears{on: []string{"lake"}})
	b.happens("shop", "aside")
	first, err := b.store.Tellings().FirstTellings(t.Context())
	if err != nil || len(first) != 1 {
		t.Fatal(first, err)
	}
	if err := b.store.Tellings().TellingAside(t.Context(), first[0].Nr, "lake answers 422", time.Now(), time.Now().Add(-keepsOff)); err != nil {
		t.Fatal(err)
	}
	b.tells.Store = oneOld{b.store.Tellings(), "old"}
	b.happens("shop", "old")
	b.ears.are()
	b.runs()
	b.until("the old one is over", func() bool { return b.stands().Waits == 0 })
	if is := b.stands(); is.Aside != 1 {
		t.Errorf("what was laid aside a moment ago cannot be sent again any more: %+v", is)
	}
	b.ears.are("lake")
	if err := b.tells.Again(t.Context(), "lake"); err != nil {
		t.Fatal(err)
	}
	b.heard("lake:aside")
}
