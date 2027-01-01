package board

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

// desk is a person's Inbox with room for one question.
type desk struct {
	asked  []NewPlan
	back   []string
	broken error
}

func (d *desk) AskPlan(q NewPlan) error {
	if d.broken == nil {
		d.asked = append(d.asked, q)
	}
	return d.broken
}

func (d *desk) TakeBackPlan(_, why string) { d.back = append(d.back, why) }

// planned is a project of 240 points, of which one was proven in each hour from its first noon on.
type plannedProject struct {
	*clocked
	store *sqlite.Store
	desk  *desk
	news  int
	s     *Scribe
}

func aPlannedProject(t *testing.T) *plannedProject {
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "all.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	p := &plannedProject{store: store, desk: &desk{}, clocked: &clocked{T: t, log: ledger.Open(store.Ledger()), from: time.Now().UTC().Truncate(24 * time.Hour).Add(-14 * 24 * time.Hour)}}
	for n := 1; n <= 240; n++ {
		p.did(12, n, ledger.TicketCreated, ledger.Data{Type: "story"})
		p.did(12, n, ledger.TicketSized, ledger.Data{Points: 1})
	}
	p.begins()
	return p
}

func (p *plannedProject) begins() {
	p.s = p.agenity()
	p.s.Plans, p.s.Desk = p.store.Plans(), p.desk
	p.s.OnNews(func(string) { p.news++ })
}

func (p *plannedProject) proves(from, until int) {
	for n := from; n <= until; n++ {
		p.did(12+float64(n), n, ledger.WorkStarted, ledger.Data{})
		p.did(12+float64(n), n, ledger.ProofPassed, ledger.Data{})
	}
}

func (p *plannedProject) comes(hour float64, from, many int) {
	for n := from; n < from+many; n++ {
		p.did(hour, n, ledger.TicketCreated, ledger.Data{Type: "bug", Cause: ledger.Found})
		p.did(hour, n, ledger.TicketSized, ledger.Data{Points: 1})
	}
}

// at is what the plans are after somebody has looked at the clock at an hour.
func (p *plannedProject) at(hour float64) string {
	p.Helper()
	now := p.from.Add(time.Duration(hour * float64(time.Hour)))
	if err := p.s.LookAtPlan(p.Context(), bakery, now); err != nil {
		p.Fatal(err)
	}
	rows, err := p.store.Plans().Plans(p.Context(), bakery)
	if err != nil {
		p.Fatal(err)
	}
	var all []string
	for _, r := range rows {
		ends := "-"
		if !r.Ends.IsZero() {
			ends = fmt.Sprint(r.Ends.Sub(p.from).Round(time.Hour).Hours())
		}
		all = append(all, fmt.Sprintf("%d %s, %d of %d left at %v, ends %s", r.Number, r.State, r.Left, r.Scope, r.Drawn.Sub(p.from).Hours(), ends))
	}
	return strings.Join(all, "; ")
}

func (p *plannedProject) expect(what, got, want string) {
	p.Helper()
	if got != want {
		p.Errorf("%s: %s\nand it is: %s", what, got, want)
	}
}

// The first plan is written down when its day is over, its end when one can be said, and neither changes any more.
func TestTheFirstPlanIsKept(t *testing.T) {
	p := aPlannedProject(t)
	p.expect("before midnight", p.at(20), "")
	p.proves(1, 40)
	p.expect("after it", p.at(24.1), "1 stands, 228 of 240 left at 24, ends -")
	if p.news != 1 {
		t.Errorf("the pages have heard of it %d times", p.news)
	}
	p.proves(41, 84)
	const stands = "1 stands, 228 of 240 left at 24, ends 252"
	p.expect("on the fifth day", p.at(96.5), stands)
	p.begins() // Agenity has begun again
	p.proves(85, 90)
	p.expect("later", p.at(102.5), stands)
	if len(p.desk.asked) > 0 {
		t.Errorf("it goes as planned, and somebody is asked %+v", p.desk.asked)
	}
	other := aPlannedProject(t) // one whose plans nobody has kept until today
	other.proves(1, 90)
	other.expect("found later", other.at(102.5), stands)
}

const firstOfAll = "1 stands, 228 of 240 left at 24, ends 252"

// moreCame is a project that goes as planned for three days, before anybody can say when it ends. Then 40 points come in.
func moreCame(t *testing.T) *plannedProject {
	p := aPlannedProject(t)
	p.proves(1, 61)
	p.at(73.2)
	p.comes(73.5, 301, 40)
	p.proves(62, 84)
	return p
}

// When the likely end leaves the plan, the person is asked once, and only a yes draws the new line.
func TestANewPlanIsAsked(t *testing.T) {
	p := moreCame(t)
	asked := p.at(96.5)
	if len(p.desk.asked) != 1 {
		t.Fatalf("it is asked %d times, with %s", len(p.desk.asked), asked)
	}
	q := p.desk.asked[0]
	const open = firstOfAll + "; 2 asked, 196 of 280 left at 96.5, ends 292"
	p.expect("asked", asked, open)
	if q.Number != 2 || q.Left != 196 || q.Came.Came != 40 || len(q.Came.Kinds) != 1 || q.Came.Kinds[0].Kind != "bug" || q.Was.Sub(p.from) != 252*time.Hour || q.First.Sub(p.from) != 24*time.Hour {
		t.Errorf("the question is %+v", q)
	}
	p.begins()
	p.expect("a minute later, after a restart", p.at(96.6), open)
	if len(p.desk.asked) != 1 {
		t.Errorf("it is asked %d times", len(p.desk.asked))
	}
	if err := p.s.PlanSaid(p.Context(), bakery, 2, q.Asked.Add(-time.Second), true); !errors.Is(err, ErrOtherPlan) {
		t.Errorf("a yes to what was asked before: %v", err)
	}
	all, err := p.s.PlansOf(p.Context(), bakery, time.Now())
	if err != nil || len(all) != 2 || Holds(all, time.Now()).Number != 1 {
		t.Errorf("until the yes the first one holds: %+v, %v", all, err)
	}
	for range 2 { // the second time nothing happens
		if err := p.s.PlanSaid(p.Context(), bakery, 2, q.Asked, true); err != nil {
			t.Fatal(err)
		}
	}
	all, err = p.s.PlansOf(p.Context(), bakery, time.Now())
	if err != nil || len(all) != 2 || Holds(all, time.Now()).Number != 2 || !all[1].Ends.Equal(q.Ends) || time.Since(all[1].Drawn) > time.Minute || all[1].Left != 196 {
		t.Errorf("after the yes: %+v, %v", all, err)
	}
	if all, _ = p.s.PlansOf(p.Context(), bakery, p.from.Add(30*time.Hour)); len(all) != 1 || !all[0].Ends.IsZero() {
		t.Errorf("on the second day nobody could say when it ends: %+v", all)
	}
}

// A no is a no, until the end moves again as far; a question that nobody answers follows the end, and goes when nobody needs it.
func TestWhatBecomesOfAQuestion(t *testing.T) {
	p := moreCame(t)
	p.proves(85, 85)
	p.desk.broken = errors.New("the disk is full")
	if err := p.s.LookAtPlan(p.Context(), bakery, p.from.Add(97*time.Hour)); err == nil {
		t.Error("nobody was asked, and it is no trouble")
	}
	p.desk.broken = nil
	p.at(97.2)
	if len(p.desk.asked) != 1 {
		t.Fatalf("after the trouble it is asked %d times", len(p.desk.asked))
	}
	if err := p.s.PlanSaid(p.Context(), bakery, 2, p.desk.asked[0].Asked, false); err != nil {
		t.Fatal(err)
	}
	p.proves(86, 90)
	p.at(102.2)
	if len(p.desk.asked) != 1 {
		t.Errorf("after a no it is asked again: %+v", p.desk.asked[1:])
	}
	p.comes(102.5, 401, 30) // and now it is another end
	p.proves(91, 96)
	is := p.at(108.2)
	if len(p.desk.asked) != 2 || p.desk.asked[1].Number != 3 || p.desk.asked[1].Came.Came != 70 {
		t.Fatalf("%s, and it is asked %+v", is, p.desk.asked)
	}
	p.comes(108.5, 501, 30)
	p.proves(97, 130)
	if is = p.at(142.2); len(p.desk.asked) != 3 || p.desk.asked[2].Number != 3 || strings.Contains(is, "4 ") {
		t.Fatalf("the open question follows the end: %s, and it is asked %+v", is, p.desk.asked)
	}
	if err := p.s.PlanSaid(p.Context(), bakery, 3, p.desk.asked[1].Asked, true); !errors.Is(err, ErrOtherPlan) {
		t.Errorf("a yes to the one before: %v", err)
	}
	for from, many := range map[int]int{301: 40, 401: 30, 501: 30} {
		for n := from; n < from+many; n++ {
			p.did(142.5, n, ledger.TicketDropped, ledger.Data{})
		}
	}
	p.proves(131, 134)
	is = p.at(146.2)
	if len(p.desk.back) != 1 || !strings.Contains(is, "3 over") || !strings.Contains(p.desk.back[0], "near the plan again") {
		t.Errorf("nobody needs it any more: %s, and it is taken back with %q", is, p.desk.back)
	}
	if err := p.s.PlanSaid(p.Context(), bakery, 3, p.desk.asked[2].Asked, true); err != nil || !strings.Contains(p.at(146.4), "3 over") {
		t.Errorf("a late yes: %v, %s", err, p.at(146.4))
	}
}
