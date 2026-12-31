package cmd

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/automations"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

// saysAtOnce is an agent that says the same each time, and keeps what it was started for.
type saysAtOnce struct {
	says automations.Result
	mu   sync.Mutex
	jobs []automations.Job
}

type saysOnce struct {
	of *saysAtOnce
	j  automations.Job
}

func (s *saysAtOnce) Begin(_ context.Context, j automations.Job) (automations.Worker, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs = append(s.jobs, j)
	return saysOnce{s, j}, nil
}

func (o saysOnce) On() string             { return "a model" }
func (o saysOnce) Used() (int64, float64) { return 2000, 0 }
func (o saysOnce) End()                   {}
func (o saysOnce) Ask(context.Context, string) (string, error) {
	return "", o.j.Report(o.of.says)
}

func (s *saysAtOnce) began() []automations.Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.jobs)
}

// The installation names another first person, and then the one from before again. Each automation goes with the human who
// has made it, and is paid by what is theirs, also while nobody is the first person.
func TestAnAutomationStaysWithItsHuman(t *testing.T) {
	dir := t.TempDir()
	comes := func(p *people.People, name string) (seenAs string) {
		t.Helper()
		v, err := p.BySignIn(people.SignIn{Issuer: "https://id.example.org", Subject: name, Name: name}, func() bool { return true })
		if err != nil {
			t.Fatal(err)
		}
		return p.WhoIs(v.Person, time.Time{}) // as a route sees them
	}
	rt, err := runtime.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	agent := &saysAtOnce{says: automations.Result{Kind: automations.Nothing}}
	began, days := time.Now(), atomic.Int64{} // the engine before this one can still look at it
	starts := func(names string) (*people.People, *automations.Engine) {
		t.Helper()
		p, err := people.Open(dir, names)
		if err != nil {
			t.Fatal(err)
		}
		rt.KnowPeople(p)
		e, err := automations.New(t.Context(), automations.Options{Store: store.Automations(), Here: agent, Owners: ownersOfAutomations{p}, Look: time.Millisecond, Now: func() time.Time { return began.Add(time.Duration(days.Load()) * 24 * time.Hour) }})
		if err != nil {
			t.Fatal(err)
		}
		return p, e
	}

	p, e := starts("ada")
	ids := map[string]string{}
	for _, name := range []string{"ada", "grace"} {
		who := comes(p, name)
		if err := p.Own(people.Subscription, "of "+name, who); err != nil {
			t.Fatal(err)
		}
		v, err := e.Make(t.Context(), automations.Automation{Name: name, Project: "https://git.example.org/shop", Does: "Look.",
			When: automations.When{Clock: &automations.Clock{At: "08:00"}, Zone: "UTC"}, Active: true}, automations.Who{Person: who})
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = v.ID
	}
	// day is one more day, and what has begun on it with whose subscriptions.
	day := func(when string) {
		t.Helper()
		before := len(agent.began())
		days.Add(1)
		e.Once(t.Context())
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(2 * time.Millisecond) {
			e.Once(t.Context())
			ada, _ := e.One(t.Context(), ids["ada"], automations.Who{})
			grace, _ := e.One(t.Context(), ids["grace"], automations.Who{})
			if len(agent.began()) == before+2 && ada.Last.State == automations.Done && grace.Last.State == automations.Done {
				break
			}
			if time.Now().After(end) {
				t.Fatalf("%s: there are %d runs: %+v %+v", when, len(agent.began())-before, ada, grace)
			}
		}
		for _, j := range agent.began()[before:] {
			var paid []string
			for _, one := range []string{"of ada", "of grace"} {
				if rt.MayRunOn(one, runtime.Order{Person: j.Automation.Owner}) {
					paid = append(paid, one)
				}
			}
			if !slices.Equal(paid, []string{"of " + j.Automation.Name}) {
				t.Errorf("%s: that of %s runs on what is %q", when, j.Automation.Name, paid)
			}
		}
	}
	theirs := func(when string) {
		t.Helper()
		for _, who := range []string{"ada", "grace"} {
			as := automations.Who{Person: comes(p, who)}
			for of, id := range ids {
				v, err := e.One(t.Context(), id, as)
				if err != nil || v.Mine != (of == who) || !v.Active {
					t.Errorf("%s: for %s that of %s is %+v, %v", when, who, of, v, err)
				}
			}
		}
	}
	day("Ada is the first person")
	theirs("Ada is the first person")
	p, e = starts("grace")
	day("nobody has come since the installation names Grace")
	theirs("Grace is the first person")
	day("Grace is the first person")
	p, e = starts("ada")
	day("nobody has come since it names Ada again")
	theirs("Ada is it again")
	day("Ada is it again")

	p.Disown(people.Automation, ids["ada"]) // the list of the people is another one: nobody knows whose it is
	before := len(agent.began())
	days.Add(1)
	for range 3 {
		e.Once(t.Context())
	}
	v, err := e.One(t.Context(), ids["ada"], automations.Who{Person: comes(p, "ada"), First: true})
	if err != nil || v.Active || v.Mine || !strings.Contains(v.Off, "owner is not here") {
		t.Errorf("what is nobody's is that of the first person: %+v, %v", v, err)
	}
	for _, j := range agent.began()[before:] {
		if j.Automation.ID == ids["ada"] {
			t.Errorf("it runs for %q", j.Automation.Owner)
		}
	}
}
