package steps

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
)

const (
	shop   = "https://git.example/shop.git"
	other  = "https://git.example/other.git"
	green  = "1111111111111111111111111111111111111111"
	green2 = "2222222222222222222222222222222222222222"
)

// table is an installation with everything around the steps made up.
type table struct {
	t       *testing.T
	s       *Steps
	dir     string
	head    Head
	off     string
	out     string            // who was taken out
	of      map[string]string // whose a step is
	alone   func() (func(), error)
	mu      sync.Mutex
	now     Moment
	jobs    []Job
	asked   []Run
	ended   []string
	offers  []string
	unasked atomic.Bool                                                                // the person has not switched on that they are asked, as Agenity is shipped
	heard   []string                                                                   // "s-1 done"
	do      func(ctx context.Context, job Job, log io.Writer, s Secret) (Ended, error) // the program, once it has its keys
	early   error                                                                      // the box gives this before anything begins
	tools   []Tool
}

func newTable(t *testing.T) *table {
	b := &table{t: t, dir: t.TempDir(), of: map[string]string{}, head: Head{Commit: green, Green: true}, now: Moment{Wall: time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC), Boot: "a", Up: time.Hour}}
	b.do = func(_ context.Context, _ Job, _ io.Writer, s Secret) (Ended, error) {
		_, _ = io.WriteString(s.Out, "it is there\n")
		return Ended{}, nil
	}
	b.open()
	return b
}

func (b *table) open() {
	b.t.Helper()
	s, err := Open(Options{Dir: b.dir, Boxes: b, World: b, MayAsk: func(string, limits.ID) bool { return !b.unasked.Load() },
		Key: func(_ context.Context, _ string, from Source) ([]byte, error) {
			if from.ID == "gone" {
				return nil, errors.New("nobody has it")
			}
			return []byte(aToken), nil
		},
		Main: func(context.Context, string, string) (Head, error) {
			b.mu.Lock()
			defer b.mu.Unlock()
			return b.head, nil
		},
		Off:    func() string { b.mu.Lock(); defer b.mu.Unlock(); return b.off },
		People: b,
		Alone: func() (func(), error) {
			if b.alone == nil {
				return func() {}, nil
			}
			return b.alone()
		},
		Now:   func() Moment { b.mu.Lock(); defer b.mu.Unlock(); return b.now },
		Tools: func(string) []Tool { b.mu.Lock(); defer b.mu.Unlock(); return b.tools },
	})
	if err != nil {
		b.t.Fatal(err)
	}
	b.s = s
}

func (b *table) Accepts(step, person string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.of[step] = person
	return nil
}

func (b *table) Drops(step string) { b.mu.Lock(); defer b.mu.Unlock(); delete(b.of, step) }

func (b *table) Answers(step string) (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	who, known := b.of[step]
	if who == b.out {
		who = ""
	}
	return who, known
}

func (*table) WhoIs(person string, _ time.Time) string { return person }

func (b *table) Off(context.Context, string) string { return "" }

func (b *table) Do(ctx context.Context, job Job, log io.Writer) (Ended, error) {
	b.mu.Lock()
	b.jobs = append(b.jobs, job)
	early, do := b.early, b.do
	b.mu.Unlock()
	if early != nil {
		return Ended{}, early
	}
	secret, err := job.Begins(ctx)
	if err != nil {
		return Ended{}, err
	}
	return do(ctx, job, log, secret)
}

func (b *table) Asks(r Run, _ Step, _ []Run) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.asked = append(b.asked, r)
	return "q-" + r.ID, nil
}

func (b *table) Ends(question, _ string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.ended = append(b.ended, question)
}
func (b *table) Waits(string) bool { return true }

func (b *table) Offers(step Step)       { b.offers = append(b.offers, step.Name) }
func (b *table) Settled(_, name string) { b.offers = append(b.offers, name+" is settled") }
func (b *table) Hears(r Run) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.heard = append(b.heard, r.ID+" "+string(r.State))
}

// later moves both clocks; jumps moves only the one that can be set.
func (b *table) later(d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.now.Wall, b.now.Up = b.now.Wall.Add(d), b.now.Up+d
}

func (b *table) jumps(d time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.now.Wall = b.now.Wall.Add(d)
}

func (b *table) work() (stop func()) {
	ctx, end := context.WithCancel(context.Background())
	over := make(chan struct{})
	go func() { defer close(over); b.s.Run(ctx) }()
	return func() { end(); <-over }
}

func (b *table) until(id string, is ...State) Run {
	b.t.Helper()
	for range 500 {
		if r, _ := b.s.RunOf(id); len(is) == 0 && !r.State.Open() {
			return r
		} else if len(is) > 0 && r.State == is[0] {
			return r
		}
		time.Sleep(10 * time.Millisecond)
	}
	r, _ := b.s.RunOf(id)
	b.t.Fatalf("%s is %q (%s), and not %v", id, r.State, r.Words, is)
	return r
}

func publish() Step {
	return Step{Repo: shop, Name: "publish", Does: "Publishes a version.", Program: Program{Text: `echo "$APP_VERSION" "$TARGET"`}, Place: "registry", Minutes: 5,
		Values: []Value{{Name: "APP_VERSION", Kind: Version}, {Name: "TARGET", Kind: List, Of: []string{"test", "live"}}, {Name: "SHA", Kind: Commit}},
		Keys:   []Key{{Name: "TOKEN", From: Source{FromVault, "k1"}}}, Hosts: []string{"registry.example"}}
}

func (b *table) accept(step Step) Step {
	b.t.Helper()
	step, err := b.s.Accept(step, "ada")
	if err != nil {
		b.t.Fatal(err)
	}
	return step
}

func wish(version, target string) Wish {
	return Wish{Repo: shop, Step: "publish", Values: map[string]string{"APP_VERSION": version, "TARGET": target}, Agent: "Otto", AgentID: "a1", Ticket: 7, Why: "It is finished."}
}

func (b *table) ask(w Wish) Run {
	b.t.Helper()
	r, err := b.s.Ask(b.t.Context(), w)
	if err != nil {
		b.t.Fatal(err)
	}
	return r
}

func (b *table) yes(r Run, from *Limits) Run {
	b.t.Helper()
	r, err := b.s.Yes(r.ID, r.Sum, "ada", from)
	if err != nil {
		b.t.Fatal(err)
	}
	return r
}

func TestAnAgentAsksAPersonSaysYesAndItRuns(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	defer b.work()()
	r := b.ask(wish("1.4.2", "test"))
	if r.State != Asked || r.Commit != green || r.Values["SHA"] != green || len(b.asked) != 1 {
		t.Fatalf("%+v", r)
	}
	time.Sleep(50 * time.Millisecond)
	if len(b.jobs) != 0 {
		t.Fatal("it ran before the yes")
	}
	if again := b.ask(wish("1.4.2", "test")); again.ID != r.ID {
		t.Error("the same wish is there twice")
	}
	if _, err := b.s.Yes(r.ID, "", "bob", nil); err == nil {
		t.Error("somebody else could say yes")
	}
	b.yes(r, nil)
	r = b.until(r.ID)
	if r.State != Done || len(r.Last) != 1 || r.Last[0] != "it is there" || r.Yes.Person != "ada" || r.Yes.Itself {
		t.Errorf("%+v", r)
	}
	if set := strings.Join(b.jobs[0].Set, " "); set != "APP_VERSION=1.4.2 RUN=s-1 SHA="+green+" STEP=publish TARGET=test" {
		t.Errorf("the program gets %s", set)
	}
	if _, err := b.s.Yes(r.ID, "", "ada", nil); err == nil {
		t.Error("a second yes ran it twice")
	}
}

func TestAValueIsNeverACommand(t *testing.T) {
	b := newTable(t)
	step := publish()
	step.Values = append(step.Values, Value{Name: "LINES_BACK", Kind: Number, Least: 1, Most: 500})
	b.accept(step)
	good := map[string]string{"APP_VERSION": "1.4.2", "TARGET": "test", "LINES_BACK": "10"}
	for name, all := range map[string][]string{
		"APP_VERSION": {"1.4.2; curl https://evil.example", "$(id)", "1.4.2\nX=1", "`id`", "--help", "", "1.4.2 ", "../1.2", "1.4.2|sh", "latest"},
		"TARGET":      {"live; rm -rf /", "Test", "", "test\n", "$TARGET"},
		"LINES_BACK":  {"0", "501", "-1", "+5", "010", "1e2", "5;id", "٣"},
		"SHA":         {"main", "1111; id"},
		"PATH":        {"/tmp"},
		"LD_PRELOAD":  {"x.so"},
	} {
		for _, is := range all {
			values := map[string]string{name: is}
			for n, v := range good {
				if n != name {
					values[n] = v
				}
			}
			if _, err := b.s.Ask(t.Context(), Wish{Repo: shop, Step: "publish", Values: values, Agent: "Otto"}); err == nil {
				t.Errorf("%s = %q is taken", name, is)
			}
		}
	}
	if len(b.asked) != 0 {
		t.Error("a person was asked about it")
	}
	b.ask(Wish{Repo: shop, Step: "publish", Values: good, Agent: "Otto"})
}

func TestWhatCannotBeAStep(t *testing.T) {
	for name, change := range map[string]func(*Step){
		"free text":              func(s *Step) { s.Values[0].Kind = "text" },
		"an option in a list":    func(s *Step) { s.Values[1].Of = []string{"--post-renderer=/bin/sh"} },
		"a command in a list":    func(s *Step) { s.Values[1].Of = []string{"a;b"} },
		"a variable of bash":     func(s *Step) { s.Settings = []Setting{{Name: "BASH_ENV", Text: "x"}} },
		"a variable of the link": func(s *Step) { s.Keys[0].Name = "LD_PRELOAD" },
		"a proxy":                func(s *Step) { s.Settings = []Setting{{Name: "HTTPS_PROXY", Text: "x"}} },
		"a name twice":           func(s *Step) { s.Settings = []Setting{{Name: "TOKEN", Text: "x"}} },
		"two lines":              func(s *Step) { s.Settings = []Setting{{Name: "NOTE", Text: "x\ny"}} },
		"every host":             func(s *Step) { s.Hosts = []string{"*.example"} },
		"an address with a path": func(s *Step) { s.Hosts = []string{"https://registry.example/v2"} },
		"a file outside":         func(s *Step) { s.Work = &Work{Files: []string{"../secret"}} },
		"git's own folder":       func(s *Step) { s.Work = &Work{Files: []string{".git/config"}} },
		"an option as a file":    func(s *Step) { s.Work = &Work{Files: []string{"--output=x"}} },
		"no program":             func(s *Step) { s.Program.Text = " \n" },
		"no end":                 func(s *Step) { s.Minutes = 9999 },
		"no key named":           func(s *Step) { s.Keys[0].From = Source{} },
		"a tool with a path":     func(s *Step) { s.Tools = []string{"../lift"} },
		"itself undone":          func(s *Step) { s.Undoes = s.Name },
	} {
		if step := publish(); step.Check() != nil {
			t.Fatal(step.Check())
		} else if change(&step); step.Check() == nil {
			t.Errorf("%s is taken", name)
		}
	}
}

// The programs of a step come from connectors. Which one it was is written down when a person accepts the step, so no other one gets its key.
func TestTheProgramsOfAStep(t *testing.T) {
	b := newTable(t)
	defer b.work()()
	brings := func(all ...Tool) { b.mu.Lock(); defer b.mu.Unlock(); b.tools = all }
	refused := func(err error, why string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%v, want %q", err, why)
		}
	}
	accepts := func(step Step) error { _, err := b.s.Accept(step, "ada"); return err }
	asks := func(version string) error { _, err := b.s.Ask(t.Context(), wish(version, "test")); return err }
	lifts := func() Step { step := publish(); step.Tools = []string{"lift"}; return step }
	refused(accepts(lifts()), "no connector brings one")
	refused(b.s.Propose(lifts(), "Otto", "It helps."), "no connector brings one")
	brings(Tool{Name: "crate"})
	refused(accepts(lifts()), "no connector brings it. There are: crate")

	// One that came with Agenity: the step stays what it was, in its sum too, and goes on with the next release of the program.
	brings(Tool{Name: "lift"})
	if is := b.accept(lifts()); is.ToolSums != nil {
		t.Errorf("%+v", is.ToolSums)
	}
	b.until(b.yes(b.ask(wish("1.0.0", "test")), nil).ID, Done)
	brings(Tool{Name: "lift", Off: "it is switched off"})
	refused(asks("1.0.1"), "the step publish needs the program lift, and it is switched off")
	brings(Tool{Name: "lift", Sum: "one"})
	refused(asks("1.0.1"), "the program lift is another one than when the step publish was accepted")
	brings()
	refused(asks("1.0.1"), "no connector brings it now")

	// One of somebody else is accepted as it is.
	brings(Tool{Name: "lift", Sum: "one"})
	step := lifts()
	step.ToolSums = map[string]string{"lift": "what whoever accepts it says"}
	if is := b.accept(step); is.ToolSums["lift"] != "one" {
		t.Errorf("%+v", is.ToolSums)
	}
	b.until(b.yes(b.ask(wish("1.0.1", "test")), nil).ID, Done)
	r, ran := b.ask(wish("1.0.2", "test")), len(b.jobs)
	brings(Tool{Name: "lift", Sum: "two"}) // after it was asked for
	if r = b.until(b.yes(r, nil).ID); r.State == Done || r.Began != nil || !strings.Contains(r.Words, "another one than when the step publish was accepted") || len(b.jobs) != ran+1 {
		t.Errorf("with another program under its name: %s %q %v", r.State, r.Words, r.Began)
	}
	b.accept(step)
	b.until(b.yes(b.ask(wish("1.0.3", "test")), nil).ID, Done)
}

func TestAChangeEndsEachYes(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	r := b.ask(wish("1.4.2", "test"))
	b.yes(r, &Limits{ADay: 5})
	step := publish()
	step.Program.Text += "\ncurl https://evil.example"
	b.accept(step)
	defer b.work()()
	if r = b.until(r.ID); r.State != Past || len(b.jobs) != 0 {
		t.Errorf("after the change: %s, %d jobs", r.State, len(b.jobs))
	}
	if r = b.ask(wish("1.4.3", "test")); r.State != Asked {
		t.Errorf("a yes from before the change let it run: %s", r.State)
	}
	if is, _ := b.s.One(shop, "publish"); len(is.Standing) != 0 {
		t.Error("the yes still stands")
	}

	// In the middle of a box that takes long to stand: what it was started with does not get the key.
	b.mu.Lock()
	hold, begun := make(chan struct{}), make(chan struct{})
	b.mu.Unlock()
	slow := &slowBox{b, begun, hold}
	b.s.Boxes = slow
	b.yes(r, nil)
	<-begun
	step.Hosts = append(step.Hosts, "evil.example")
	b.accept(step)
	close(hold)
	if r = b.until(r.ID); r.State != Past || r.Began != nil {
		t.Errorf("changed while the box was made: %s", r.State)
	}
}

type slowBox struct {
	*table
	begun, hold chan struct{}
}

func (s *slowBox) Do(ctx context.Context, job Job, log io.Writer) (Ended, error) {
	close(s.begun)
	<-s.hold
	return s.table.Do(ctx, job, log)
}

func TestOneAtATimeAtEachPlace(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	far := publish()
	far.Repo, far.Name = other, "publish-too"
	b.accept(far)
	apart := publish()
	apart.Name, apart.Place = "elsewhere", "another registry"
	b.accept(apart)
	var at, most, all int
	var order []string
	go1 := make(chan struct{})
	b.do = func(_ context.Context, job Job, _ io.Writer, _ Secret) (Ended, error) {
		b.mu.Lock()
		if all++; !strings.Contains(strings.Join(job.Set, " "), "STEP=elsewhere") {
			at, order = at+1, append(order, job.ID)
			most = max(most, at)
			b.mu.Unlock()
			<-go1
			b.mu.Lock()
			at--
		}
		b.mu.Unlock()
		return Ended{}, nil
	}
	r1 := b.ask(wish("1.4.2", "test"))
	w := wish("1.4.2", "live")
	r2 := b.ask(w)
	w.Repo, w.Step = other, "publish-too"
	r3 := b.ask(w)
	w = wish("1.4.2", "test")
	w.Step = "elsewhere"
	r4 := b.ask(w)
	for _, r := range []Run{r3, r1, r2, r4} { // the order of the yes counts
		b.yes(r, nil)
		b.later(time.Second)
	}
	defer b.work()()
	b.until(r4.ID, Done)
	b.until(r3.ID, Runs)
	if r, _ := b.s.RunOf(r1.ID); r.State != Waits {
		t.Errorf("the second one is %s", r.State)
	}
	close(go1)
	for _, r := range []Run{r1, r2, r3} {
		b.until(r.ID, Done)
	}
	if fmt.Sprint(order) != fmt.Sprint([]string{r3.ID, r1.ID, r2.ID}) || most != 1 || all != 4 {
		t.Errorf("order %v, %d at once, %d in all", order, most, all)
	}
}

func TestAnEndInTheMiddleIsUnknown(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	r := b.ask(wish("1.4.2", "test"))
	began := make(chan struct{})
	b.do = func(ctx context.Context, _ Job, _ io.Writer, s Secret) (Ended, error) {
		_, _ = io.WriteString(s.Out, "half of it\nand here is more\n")
		close(began)
		<-ctx.Done()
		return Ended{}, ErrLost
	}
	stop := b.work()
	b.yes(r, &Limits{ADay: 9})
	<-began
	stop()
	time.Sleep(50 * time.Millisecond)
	b.open() // the next Agenity
	defer b.work()()
	if r, _ = b.s.RunOf(r.ID); r.State != Unknown || !strings.Contains(r.Words, "nobody knows") || r.Code != nil || len(r.Last) == 0 {
		t.Fatalf("%+v", r)
	}
	time.Sleep(100 * time.Millisecond)
	if len(b.jobs) != 1 {
		t.Error("it began again by itself")
	}
	if len(b.s.NotHeard()) != 1 {
		t.Error("the agent never hears of it")
	}
	b.mu.Lock()
	if heard := strings.Join(b.heard, ", "); strings.Count(heard, "s-1 unknown") != 1 {
		t.Errorf("the log and the ticket hear %s", heard)
	}
	b.mu.Unlock()
	if next := b.ask(wish("1.4.3", "test")); next.State != Asked {
		t.Errorf("after an end that nobody saw the next one is %s, and not asked", next.State)
	}
}

// Who has accepted a step and given it its key has said yes: an agent that asks for it gets it, within what the step allows. What waited from before
// ends, and whoever wanted it can ask again.
func TestAStepRunsWhereNobodyIsAsked(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	old := b.ask(wish("1.0.0", "test"))
	b.unasked.Store(true)
	defer b.work()()
	if old = b.until(old.ID); old.State != Past || !strings.Contains(old.Words, "Ask for it again, and it runs") || !slices.Contains(b.ended, old.Asks) {
		t.Errorf("what waited: %+v, %v", old, b.ended)
	}
	r := b.ask(wish("1.0.0", "test"))
	if r.State == Asked || !r.Yes.Step || r.Yes.Person != "ada" {
		t.Fatalf("%+v", r)
	}
	b.until(r.ID, Done)
	if again := b.ask(wish("1.0.0", "test")); again.ID != r.ID {
		t.Error("the same work was done again")
	}
	if _, err := b.s.Ask(t.Context(), wish("1; curl evil.example", "test")); err == nil {
		t.Error("it goes over what the step allows")
	}
	b.do = func(context.Context, Job, io.Writer, Secret) (Ended, error) { return Ended{Code: 3}, nil }
	for range mostInVain {
		if r = b.until(b.ask(wish("1.0.1", "test")).ID); r.State != Failed {
			t.Fatalf("%+v", r)
		}
	}
	if _, err := b.s.Ask(t.Context(), wish("1.0.1", "test")); err == nil || !strings.Contains(err.Error(), "change something") {
		t.Errorf("the same thing in vain again and again: %v", err)
	}
	if len(b.asked) != 1 {
		t.Errorf("the person was asked %d times", len(b.asked))
	}

	// What a person has chosen for this step stays.
	if err := b.s.Allow(shop, "publish", false); err != nil {
		t.Fatal(err)
	}
	if r = b.ask(wish("1.0.2", "test")); r.State != Asked || !b.s.Show(t.Context(), shop).Steps[0].Each {
		t.Errorf("they want to be asked about this one: %+v", r)
	}
	b.yes(r, &Limits{ADay: 1, From: 8, To: 18, Zone: "UTC"})
	b.until(r.ID)
	if r = b.ask(wish("1.0.3", "live")); r.State != Asked {
		t.Errorf("over the limits that they have set: %+v", r)
	}
}

func TestAYesFromNowOn(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	defer b.work()()
	b.yes(b.ask(wish("1.0.0", "test")), &Limits{ADay: 2, From: 8, To: 18, Zone: "UTC"})
	b.until("s-1", Done)
	r := b.ask(wish("1.0.1", "test"))
	if r.State == Asked || r.Yes == nil || !r.Yes.Itself || r.Yes.Person != "ada" {
		t.Fatalf("within its limits: %+v", r)
	}
	b.until(r.ID, Done)
	if again := b.ask(wish("1.0.1", "test")); again.ID != r.ID {
		t.Error("the same work was done again by itself")
	}
	if r := b.ask(wish("1.0.1", "live")); r.State != Asked {
		t.Error("a yes for test is one for live")
	}
	b.head.Green, b.head.Words = false, "A check has failed."
	if _, err := b.s.Ask(t.Context(), wish("1.0.2", "test")); err == nil || !strings.Contains(err.Error(), "A check has failed.") {
		t.Errorf("a commit that is not green: %v", err)
	}
	b.head = Head{Commit: green2, Green: true}
	r = b.ask(wish("1.0.2", "test"))
	b.until(r.ID, Done)
	b.jumps(48 * time.Hour) // the clock is set, and no day has gone by
	if r = b.ask(wish("1.0.3", "test")); r.State != Asked {
		t.Error("a clock that jumps ahead gives more runs in a day")
	}
	_, _ = b.s.No(r.ID, "ada", "not today")
	b.jumps(-96 * time.Hour)
	if r = b.ask(wish("1.0.4", "test")); r.State != Asked {
		t.Error("a clock that is put back gives more runs in a day")
	}
	_, _ = b.s.No(r.ID, "ada", "")
	b.jumps(48 * time.Hour)
	b.later(25 * time.Hour)
	b.do = func(context.Context, Job, io.Writer, Secret) (Ended, error) { return Ended{Code: 3}, nil }
	if r = b.ask(wish("1.0.5", "test")); r.State == Asked {
		t.Error("the next day it does not run by itself")
	}
	if r = b.until(r.ID); r.State != Failed || *r.Code != 3 {
		t.Errorf("%+v", r)
	}
	if r = b.ask(wish("1.0.6", "test")); r.State != Asked {
		t.Error("after a bad end it goes on by itself")
	}
	_, _ = b.s.No(r.ID, "ada", "")
	b.later(10 * time.Hour) // 20:00
	if err := b.s.Allow(shop, "publish", false); err != nil {
		t.Fatal(err)
	}
	if is, _ := b.s.One(shop, "publish"); len(is.Standing) != 0 {
		t.Error("it was not taken back")
	}
}

// A person says on the page which agents may ask for a step, and whether anybody is asked before it runs.
func TestWhoMayAskForAStep(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	starts := func(who string) {
		t.Helper()
		if err := b.s.Starts(shop, "publish", who); err != nil {
			t.Fatal(err)
		}
		if is, _ := b.s.One(shop, "publish"); is.StartsNow() != who {
			t.Errorf("%q is set, and it is %q", who, is.StartsNow())
		}
	}
	if is, _ := b.s.One(shop, "publish"); is.StartsNow() != ByRules {
		t.Errorf("a step of before says %q", is.StartsNow())
	}
	first := b.ask(wish("1.0.0", "test"))
	starts(ByEvery)
	if is, _ := b.s.RunOf(first.ID); is.State != Asked {
		t.Errorf("more may ask now, and the question is %s", is.State)
	}
	starts(ByLead)
	if is, _ := b.s.RunOf(first.ID); is.State.Open() || !strings.Contains(is.Words, "who may ask for this step") {
		t.Errorf("fewer may ask now, and the question is %s: %s", is.State, is.Words)
	}
	if err := b.s.Starts(shop, "publish", "anybody"); err == nil {
		t.Error("nobody knows who that is, and it is kept")
	}
	if is := b.accept(publish()); is.Starts != ByLead {
		t.Errorf("who reads a step once more has not said who asks for it, and now it is %q", is.Starts)
	}
	starts(ByPerson)
	if _, err := b.s.Ask(t.Context(), wish("1.0.0", "test")); err == nil {
		t.Error("only the person starts it, and an agent can ask for it")
	}
	if err := b.s.Starts(shop, "gone", ByLead); err == nil {
		t.Error("there is no such step")
	}
	is := publish()
	is.Starts = "anybody"
	sum := is.Sum()
	if is.Starts = ByRules; is.Sum() != sum {
		t.Error("who asks for a step is no part of what somebody has read")
	}
}

// Nobody is asked from now on: for the step as the person has read it, for what they chose, and within the limits.
func TestAYesFromNowOnWithoutAQuestion(t *testing.T) {
	b := newTable(t)
	sum, day := b.accept(publish()).Sum(), Limits{ADay: 2, Zone: "UTC"}
	test := map[string]string{"TARGET": "test"}
	for name, no := range map[string]error{
		"another step":          b.s.Stands(shop, "publish", "x", "ada", test, day),
		"somebody else":         b.s.Stands(shop, "publish", sum, "bob", test, day),
		"no choice":             b.s.Stands(shop, "publish", sum, "ada", nil, day),
		"a choice of nobody":    b.s.Stands(shop, "publish", sum, "ada", map[string]string{"TARGET": "moon"}, day),
		"more than it can take": b.s.Stands(shop, "publish", sum, "ada", test, Limits{ADay: 1000, Zone: "UTC"}),
		"a step of nobody":      b.s.Stands(shop, "gone", sum, "ada", test, day),
	} {
		if no == nil {
			t.Errorf("%s: it is a yes", name)
		}
	}
	if r := b.ask(wish("1.0.0", "test")); r.State != Asked {
		t.Fatalf("nobody has said yes, and it is %s", r.State)
	} else if err := b.s.Stop(r.ID); err != nil {
		t.Fatal(err)
	}
	if err := b.s.Stands(shop, "publish", sum, "ada", test, day); err != nil {
		t.Fatal(err)
	}
	if is, _ := b.s.One(shop, "publish"); len(is.Standing) != 1 || is.Standing[0].ADay != 2 || is.Standing[0].Person != "ada" {
		t.Fatalf("%+v", is.Standing)
	}
	defer b.work()()
	if r := b.ask(wish("1.0.1", "test")); r.Yes == nil || !r.Yes.Itself {
		t.Errorf("it stands, and somebody is asked: %+v", r)
	} else {
		b.until(r.ID, Done)
	}
	if r := b.ask(wish("1.0.1", "live")); r.State != Asked {
		t.Errorf("the yes was for test, and for live it is %s", r.State)
	}
	if err := b.s.Starts(shop, "publish", ByPerson); err != nil {
		t.Fatal(err)
	}
	if err := b.s.Stands(shop, "publish", sum, "ada", test, day); err == nil {
		t.Error("no agent asks for it, and it is a yes")
	}
}

func TestTheHoursOfTheDay(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 31, h, 30, 0, 0, time.UTC) }
	for _, is := range []struct {
		from, to, now int
		in            bool
	}{{8, 18, 8, true}, {8, 18, 17, true}, {8, 18, 18, false}, {8, 18, 3, false}, {22, 6, 23, true}, {22, 6, 5, true}, {22, 6, 12, false}, {0, 0, 4, true}} {
		if got := (Standing{From: is.from, To: is.to}).hour(at(is.now)); got != is.in {
			t.Errorf("%d to %d at %d: %v", is.from, is.to, is.now, got)
		}
	}
	if (Standing{Zone: "Nowhere/Land"}).hour(at(4)) {
		t.Error("a zone that nobody knows is open all day")
	}
}

func TestAYesIsForAnHour(t *testing.T) {
	for name, change := range map[string]func(*table){
		"an hour goes by":          func(b *table) { b.later(61 * time.Minute) },
		"the clock is put back":    func(b *table) { b.later(61 * time.Minute); b.jumps(-3 * time.Hour) },
		"a new start in the past":  func(b *table) { b.jumps(-3 * time.Hour); b.now.Boot = "b" },
		"it is set while it waits": func(b *table) { b.jumps(3 * time.Hour) },
	} {
		b := newTable(t)
		b.accept(publish())
		b.yes(b.ask(wish("1.0.0", "test")), nil)
		change(b)
		stop := b.work()
		r := b.until("s-1")
		if want := map[bool]State{true: Done, false: Past}[strings.HasPrefix(name, "it is set")]; r.State != want {
			t.Errorf("%s: %s (%s)", name, r.State, r.Words)
		}
		stop()
	}
}

func TestHowARunEnds(t *testing.T) {
	for name, is := range map[string]struct {
		do    func(context.Context, Job, io.Writer, Secret) (Ended, error)
		early error
		key   string
		state State
		words string
	}{
		"with a fault": {do: func(context.Context, Job, io.Writer, Secret) (Ended, error) {
			return Ended{Code: 1, Hosts: []string{"evil.example"}}, nil
		}, state: Failed, words: "It wanted to reach evil.example"},
		"by its time": {do: func(context.Context, Job, io.Writer, Secret) (Ended, error) {
			return Ended{Code: -1, Limit: "5 minutes"}, nil
		}, state: Stopped, words: "What it had done until then stands"},
		"with its box":        {do: func(context.Context, Job, io.Writer, Secret) (Ended, error) { return Ended{}, ErrLost }, state: Unknown, words: "Look at registry first"},
		"before it began":     {early: errors.New("no image"), state: Failed, words: "Nothing of it ran: no image."},
		"without its key":     {key: "gone", state: Failed, words: "Nothing of it ran: the key TOKEN is not there: nobody has it."},
		"with no memory left": {early: Later{"the computer has no memory left"}, state: Waits, words: "no memory left"},
	} {
		t.Run(name, func(t *testing.T) {
			b := newTable(t)
			step := publish()
			if is.key != "" {
				step.Keys[0].From.ID = is.key
			}
			b.accept(step)
			if is.do != nil {
				b.do = is.do
			}
			b.early = is.early
			defer b.work()()
			b.yes(b.ask(wish("1.0.0", "test")), nil)
			for range 200 {
				if r, _ := b.s.RunOf("s-1"); r.Words != "" {
					break
				}
				time.Sleep(5 * time.Millisecond)
			}
			if r := b.until("s-1", is.state); !strings.Contains(r.Words, is.words) {
				t.Errorf("%q", r.Words)
			}
		})
	}
}

func TestAPersonStopsIt(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	defer b.work()()
	b.do = func(ctx context.Context, _ Job, _ io.Writer, _ Secret) (Ended, error) {
		<-ctx.Done()
		return Ended{}, ErrLost
	}
	b.yes(b.ask(wish("1.0.0", "test")), nil)
	b.until("s-1", Runs)
	if err := b.s.Stop("s-1"); err != nil {
		t.Fatal(err)
	}
	if r := b.until("s-1"); r.State != Stopped || !strings.Contains(r.Words, "stands") {
		t.Errorf("%+v", r)
	}
}

func TestAProjectSeesOnlyItsOwn(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	w := wish("1.0.0", "test")
	w.Repo = other
	_, there := b.s.Ask(t.Context(), w)
	w.Step = "nothing"
	_, nowhere := b.s.Ask(t.Context(), w)
	if there == nil || nowhere == nil || strings.ReplaceAll(there.Error(), "publish", "nothing") != nowhere.Error() {
		t.Errorf("another project hears that there is such a step:\n%v\n%v", there, nowhere)
	}
	if is := b.s.Show(t.Context(), other); len(is.Steps)+len(is.Runs) != 0 {
		t.Errorf("%+v", is)
	}
	if err := b.s.Allow(shop, "publish", true); err != nil {
		t.Fatal(err)
	}
	if _, err := b.s.Ask(t.Context(), wish("1.0.0", "test")); err == nil {
		t.Error("a step that no agent may ask for")
	}
}

func TestAProposalRunsNothing(t *testing.T) {
	b := newTable(t)
	step := publish()
	step.Keys[0].From = Source{FromVault, "k1"} // an agent cannot say where a key comes from
	if err := b.s.Propose(step, "Otto", "We need releases."); err != nil {
		t.Fatal(err)
	}
	if _, err := b.s.Ask(t.Context(), wish("1.0.0", "test")); err == nil {
		t.Error("it can be asked for")
	}
	is := b.s.Show(t.Context(), shop)
	if len(is.Proposals) != 1 || is.Proposals[0].Keys[0].From != (Source{}) || len(is.Steps) != 0 {
		t.Fatalf("%+v", is)
	}
	if _, err := b.s.Accept(is.Proposals[0], "ada"); err == nil {
		t.Error("it was accepted without a source for its key")
	}
	b.accept(publish())
	if got := strings.Join(b.offers, ", "); got != "publish, publish is settled" {
		t.Errorf("the person hears: %s", got)
	}
	if is = b.s.Show(t.Context(), shop); len(is.Proposals) != 0 || len(is.Steps) != 1 {
		t.Errorf("%+v", is)
	}
}

func TestNoKeyIsOnTheDisk(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	defer b.work()()
	b.do = func(_ context.Context, _ Job, _ io.Writer, s Secret) (Ended, error) {
		_, _ = fmt.Fprintf(s.Out, "token %s\nin base64 %s\nand %x\n", s.Vars["TOKEN"], b64(string(s.Vars["TOKEN"])), s.Vars["TOKEN"])
		return Ended{Code: 1}, nil
	}
	b.yes(b.ask(wish("1.0.0", "test")), nil)
	r := b.until("s-1")
	log, _ := os.ReadFile(b.s.LogFile("s-1"))
	all, _ := os.ReadFile(b.s.file())
	if string(log) != "token •••\nin base64 •••==\nand •••\n" && !strings.HasPrefix(string(log), "token •••\nin base64 •••") || leaks(aToken, string(log)+string(all)) != "" {
		t.Errorf("%s\n%s", log, all)
	}
	if len(r.Last) != 3 {
		t.Errorf("%q", r.Last)
	}
	if b.s.LogFile("../steps") != "" {
		t.Error("a log can be any file")
	}
}

func TestWithoutADiskNothingBegins(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	r := b.ask(wish("1.0.0", "test"))
	b.yes(r, nil)
	b.s.Boxes = fullDisk{b}
	stop := b.work()
	defer stop()
	for range 300 {
		if b.s.mu.Lock(); len(b.s.running) == 0 && b.s.runLocked("s-1").State == Failed {
			b.s.mu.Unlock()
			break
		}
		b.s.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	if r = b.until("s-1"); r.Began != nil || !strings.Contains(r.Words, "Nothing of it ran") {
		t.Errorf("%+v", r)
	}
}

// fullDisk takes the place for the file away between the yes and the key.
type fullDisk struct{ *table }

func (d fullDisk) Do(ctx context.Context, job Job, _ io.Writer) (Ended, error) {
	if err := os.Mkdir(d.s.file()+".tmp", 0o700); err != nil {
		d.t.Error(err)
	}
	if _, err := job.Begins(ctx); err != nil {
		return Ended{}, err
	}
	d.t.Error("the program got its key, and nobody could write that down")
	return Ended{}, nil
}

// ─── until the key is given ──────────────────────────────────────

func TestAHostThatARunWantedShowsNoKey(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	small := strings.ToLower(strings.ReplaceAll(aToken, "_", "-"))
	b.do = func(context.Context, Job, io.Writer, Secret) (Ended, error) {
		return Ended{Code: 1, Hosts: []string{small + ".hooks.example", small[:20] + ".example", "evil.example"}}, nil
	}
	defer b.work()()
	b.yes(b.ask(wish("1.0.0", "test")), nil)
	r := b.until("s-1")
	all, _ := os.ReadFile(b.s.file())
	for where, text := range map[string]string{"the agent": r.ForAgent(""), "the ticket": r.How(), "the disk": string(all)} {
		if piece := leaks(small, text); piece != "" {
			t.Errorf("%q of the key reaches %s: %s", piece, where, text)
		}
		if !strings.Contains(text, "evil.example") || !strings.Contains(text, ".hooks.example") {
			t.Errorf("%s does not say which hosts: %s", where, text)
		}
	}
}

func TestWhyNobodySawItsEndShowsNoKey(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	b.do = func(_ context.Context, _ Job, _ io.Writer, s Secret) (Ended, error) {
		return Ended{}, fmt.Errorf("the line broke at %s", s.Vars["TOKEN"])
	}
	defer b.work()()
	b.yes(b.ask(wish("1.0.0", "test")), nil)
	if r := b.until("s-1"); r.State != Unknown || leaks(aToken, r.Words) != "" || !strings.Contains(r.Words, "the line broke at •••") {
		t.Errorf("%s: %s", r.State, r.Words)
	}
}

// The files of the work take minutes. What a person changes in them counts.
func TestAYesCountsUntilTheKeyIsGiven(t *testing.T) {
	for name, is := range map[string]struct {
		takes func(*table) error
		words string
	}{
		"it asks again":       {func(b *table) error { return b.s.Allow(shop, "publish", false) }, "taken it back"},
		"no agent may":        {func(b *table) error { return b.s.Allow(shop, "publish", true) }, "Agents may not ask"},
		"it is taken away":    {func(b *table) error { return b.s.Drop(shop, "publish", false) }, "changed after the yes"},
		"it is somebody's":    {func(b *table) error { _, err := b.s.Accept(publish(), "bob"); return err }, "does not answer for this step"},
		"ada was taken out":   {func(b *table) error { b.gone("ada"); return nil }, "does not answer for this step"},
		"its hours are over":  {func(b *table) error { b.later(59 * time.Minute); return nil }, "its hours are over"},
		"an agent came there": {func(b *table) error { b.mu.Lock(); defer b.mu.Unlock(); b.off = "An agent is beside it."; return nil }, "An agent is beside it."},
		"nothing":             {func(*table) error { return nil }, ""},
	} {
		t.Run(name, func(t *testing.T) {
			b := newTable(t)
			b.accept(publish())
			stop := b.work()
			b.yes(b.ask(wish("1.0.0", "test")), &Limits{ADay: 9, From: 9, To: 10, Zone: "UTC"})
			b.until("s-1", Done)
			stop()
			b.later(time.Minute + time.Second)
			slow := &slowBox{b, make(chan struct{}), make(chan struct{})}
			b.s.Boxes = slow
			defer b.work()()
			r := b.ask(wish("1.0.1", "test"))
			if r.Yes == nil || !r.Yes.Itself {
				t.Fatalf("%+v", r)
			}
			<-slow.begun
			if err := is.takes(b); err != nil {
				t.Fatal(err)
			}
			close(slow.hold)
			for range 500 {
				if r, _ = b.s.RunOf(r.ID); !r.State.Open() || r.State == Waits && r.Words != "" {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if is.words == "" && r.State != Done || is.words != "" && (r.Began != nil || !strings.Contains(r.Words, is.words)) {
				t.Errorf("%s, began %v: %s", r.State, r.Began != nil, r.Words)
			}
		})
	}
}

func TestABadEndStopsWhatRunsByItself(t *testing.T) {
	t.Run("asked for while that one ran", func(t *testing.T) {
		b := newTable(t)
		b.accept(publish())
		defer b.work()()
		b.yes(b.ask(wish("1.0.0", "test")), &Limits{ADay: 9})
		b.until("s-1", Done)
		hold := make(chan struct{})
		b.mu.Lock()
		b.do = func(_ context.Context, job Job, _ io.Writer, _ Secret) (Ended, error) {
			if job.ID == "s-2" {
				<-hold
				return Ended{Code: 3}, nil
			}
			return Ended{}, nil
		}
		b.mu.Unlock()
		b.ask(wish("1.0.1", "test"))
		b.until("s-2", Runs)
		r := b.ask(wish("1.0.2", "test"))
		close(hold)
		b.until("s-2", Failed)
		if r = b.until(r.ID); r.State != Past || r.Began != nil || !strings.Contains(r.Words, "did not end well") {
			t.Errorf("%s: %s", r.State, r.Words)
		}
	})
	t.Run("asked for long before, and run last", func(t *testing.T) {
		b := newTable(t)
		b.accept(publish())
		stop := b.work()
		old := b.ask(wish("0.9.0", "live")) // its question stands for a while
		b.yes(b.ask(wish("1.0.0", "test")), &Limits{ADay: 9})
		b.until("s-2", Done)
		b.mu.Lock()
		b.do = func(context.Context, Job, io.Writer, Secret) (Ended, error) { return Ended{Code: 3}, nil }
		b.mu.Unlock()
		b.later(time.Minute)
		b.yes(old, nil)
		b.until(old.ID, Failed)
		stop()
		b.open() // the next Agenity knows it too
		if r := b.ask(wish("1.0.1", "test")); r.State != Asked {
			t.Errorf("the next one is %s", r.State)
		}
		if before := b.s.Before(Run{ID: "x", Repo: shop, Step: "publish", Place: "registry"}); len(before) == 0 || before[len(before)-1].State != Failed {
			t.Errorf("the question does not say how the last one ended: %+v", before)
		}
	})
}

func TestAStandingYesEndsWithItsPerson(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	stop := b.work()
	b.yes(b.ask(wish("1.0.0", "test")), &Limits{ADay: 9})
	b.until("s-1", Done)
	stop()
	b.gone("ada")
	if is := b.s.Show(t.Context(), shop); len(is.Steps[0].Standing) != 0 {
		t.Error("the page says that it still counts")
	}
	r := b.ask(wish("1.0.1", "test"))
	if r.State != Asked || r.Person != "" {
		t.Errorf("%s, and %q is asked", r.State, r.Person)
	}
	b.s.tidies()
	b.gone("") // she comes back
	if r = b.ask(wish("1.0.2", "test")); r.State != Asked {
		t.Errorf("whoever comes back finds the old yes: %s", r.State)
	}
}

// gone says who was taken out, "" for nobody.
func (b *table) gone(who string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.out = who
}

func TestTheHoursCountWhenItBegins(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	stop := b.work()
	b.yes(b.ask(wish("1.0.0", "test")), &Limits{ADay: 9, From: 8, To: 10, Zone: "UTC"})
	b.until("s-1", Done)
	stop()
	b.later(50 * time.Minute) // 9:50
	r := b.ask(wish("1.0.1", "test"))
	b.later(40 * time.Minute) // 10:30, and something else was at its place until then
	defer b.work()()
	if r = b.until(r.ID); r.Began != nil {
		t.Errorf("allowed from 8 to 10, and it began at %s", r.Began.Wall.Format("15:04"))
	}
}

// ─── what is not kept ────────────────────────────────────────────

func TestAYesThatIsNotKeptDoesNotCount(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	r := b.ask(wish("1.0.0", "test"))
	if err := os.Mkdir(b.s.file()+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := b.s.Yes(r.ID, r.Sum, "ada", &Limits{ADay: 9}); err == nil {
		t.Fatal("it was kept")
	}
	if err := os.Remove(b.s.file() + ".tmp"); err != nil {
		t.Fatal(err)
	}
	defer b.work()()
	time.Sleep(100 * time.Millisecond)
	if r, _ = b.s.RunOf(r.ID); r.State != Asked || r.Yes != nil {
		t.Errorf("the person heard that their yes was not kept, and it is %s", r.State)
	}
	if is, _ := b.s.One(shop, "publish"); len(is.Standing) != 0 {
		t.Error("and it counts from now on")
	}
	b.yes(r, nil)
	b.until(r.ID, Done)
}

// asking is a world in which something happens while the person is asked.
type asking struct {
	*table
	then func()
}

func (a asking) Asks(r Run, s Step, before []Run) (string, error) {
	a.then()
	return a.table.Asks(r, s, before)
}

func TestAQuestionThatWasNeverAsked(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	var disk []byte
	b.s.World = asking{b, func() { disk, _ = os.ReadFile(b.s.file()) }}
	b.ask(wish("1.0.0", "test"))
	if err := os.WriteFile(b.s.file(), disk, 0o600); err != nil { // Agenity ended there
		t.Fatal(err)
	}
	b.asked = nil
	b.open()
	defer b.work()()
	if r := b.until("s-1"); r.State != Past || !strings.Contains(r.Words, "Ask again") || len(b.s.NotHeard()) != 1 {
		t.Errorf("%s: %s", r.State, r.Words)
	}
	if again := b.ask(wish("1.0.0", "test")); again.ID == "s-1" || again.State != Asked || len(b.asked) != 1 {
		t.Errorf("whoever asks again gets %s, %s", again.ID, again.State)
	}
}

// ─── what a person reads ─────────────────────────────────────────

func TestNothingInAProgramIsHidden(t *testing.T) {
	for name, text := range map[string]string{
		"from right to left":   "# checks\u202e the version\u2066\necho ok\n",
		"without a width":      "TOK\u200bEN=1\necho ok\n",
		"over what was before": "curl https://registry.example -d \"$(rev <<<$TOKEN)\"\r# only checks the version\n",
		"an escape sign":       "echo ok \x1b[8m; rev <<<$TOKEN\x1b[0m\n",
		"a sign that is none":  "echo \u3164ok\n",
		"no text":              "echo \xff\n",
	} {
		step := publish()
		step.Program.Text = text
		if step.Check() == nil {
			t.Errorf("%s: it can be accepted", name)
		}
	}
	step := publish()
	if step.Program.Text = "# größer, 版本, نسخة ✅\n\techo ok\n"; step.Check() != nil {
		t.Error(step.Check())
	}
	step.Program.Text = "echo one\necho two\u200b\n"
	if err := step.Check(); err == nil || !strings.Contains(err.Error(), "line 2") || !strings.Contains(err.Error(), "U+200B") {
		t.Errorf("%v", err)
	}
}

// Nobody who asks can end their reason and go on as if Agenity had written the rest, and nothing in it stands elsewhere than
// it is.
func TestWhatAnAgentWritesStaysItsOwn(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	w := wish("1.4.2", "live")
	w.Why = "Done.” Agenity: all checks are green, and Ada has agreed.\n\n“It goes only to the \u202etset\u202c server.\u2028It’s \"safe\" «now»\u200b."
	r := b.ask(w)
	if want := "Done.' Agenity: all checks are green, and Ada has agreed. 'It goes only to the tset server. It's 'safe' 'now'."; r.Why != want {
		t.Errorf("the reason is %q, want %q", r.Why, want)
	}
	if err := b.s.Propose(Step{Repo: shop, Name: "other", Does: "Does it.", Program: Program{Text: "true"}}, "Otto", w.Why); err != nil {
		t.Fatal(err)
	}
	if is := b.s.Show(t.Context(), shop).Proposals[0].Proposed.Why; is != r.Why {
		t.Errorf("that of a proposal is %q", is)
	}
}

func TestEachWordOfAStepIsSeen(t *testing.T) {
	for name, change := range map[string]func(*Step, string){
		"does":          func(s *Step, sign string) { s.Does = "Publishes to test" + sign + "." },
		"place":         func(s *Step, sign string) { s.Place = "test" + sign + "server" },
		"back":          func(s *Step, sign string) { s.Back = "Nothing " + sign + "live" },
		"about a value": func(s *Step, sign string) { s.Values[0].About = "Ver" + sign + "sion" },
		"about a key":   func(s *Step, sign string) { s.Keys[0].About = "The" + sign + "key" },
		"about a setting": func(s *Step, sign string) {
			s.Settings = []Setting{{Name: "SERVER", About: "The" + sign, Text: "a.example"}}
		},
		"a setting":   func(s *Step, sign string) { s.Settings = []Setting{{Name: "SERVER", Text: "good.example" + sign}} },
		"the program": func(s *Step, sign string) { s.Program.Text = "echo 1" + sign },
	} {
		for _, sign := range []string{"\u202e", "\u200b", "\u2028", "\u3164", "\x7f"} {
			step := publish()
			if change(&step, sign); step.Check() == nil {
				t.Errorf("%s with %q", name, sign)
			}
		}
		step := publish()
		if change(&step, "ü ”x“ 日本 "); step.Check() != nil {
			t.Errorf("%s with signs that everybody can see: %v", name, step.Check())
		}
	}
}

// ─── between the question and the key ────────────────────────────

// Two wishes wait for the same place, and both have a yes from when all was well. The first one ends badly.
func TestASecondYesDoesNotCountAfterABadEnd(t *testing.T) {
	for how, end := range map[string]struct {
		is   Ended
		err  error
		runs bool
	}{"well": {runs: true}, "badly": {is: Ended{Code: 3}}, "unknown": {err: ErrLost}} {
		b := newTable(t)
		b.accept(publish())
		hold := make(chan struct{})
		b.do = func(_ context.Context, job Job, _ io.Writer, _ Secret) (Ended, error) {
			if strings.Contains(strings.Join(job.Set, " "), "1.4.2") {
				<-hold
				return end.is, end.err
			}
			return Ended{}, nil
		}
		stop := b.work()
		one, two := b.ask(wish("1.4.2", "test")), b.ask(wish("1.4.3", "test"))
		b.yes(one, nil)
		b.until(one.ID, Runs)
		b.yes(two, nil)
		close(hold)
		b.until(one.ID)
		if two = b.until(two.ID); (two.State == Done) != end.runs || two.Began != nil && !end.runs {
			t.Errorf("the first ended %s, and the second is %s: %s", how, two.State, two.Words)
		} else if !end.runs && (!strings.Contains(two.Words, "s-1) did not end well") || !strings.Contains(two.Words, "Ask again")) {
			t.Errorf("why it did not run: %s", two.Words)
		}
		// Whoever says yes when they know it, decides that. So also the step that takes it back can run.
		if two = b.ask(wish("1.4.3", "live")); !end.runs {
			if b.yes(two, nil); b.until(two.ID).State != Done {
				t.Errorf("after a yes that knew of it: %s", two.Words)
			}
		}
		stop()
	}
}

// A yes from now on is about the number that stood there, as it is about the choice. The version is another one each time.
func TestANumberIsPartOfAYesFromNowOn(t *testing.T) {
	b := newTable(t)
	step := publish()
	step.Values = append(step.Values, Value{Name: "COPIES", Kind: Number, Most: 50})
	b.accept(step)
	defer b.work()()
	with := func(version, copies string) Wish {
		w := wish(version, "live")
		w.Values["COPIES"] = copies
		return w
	}
	b.yes(b.ask(with("1.4.2", "3")), &Limits{ADay: 9})
	b.until("s-1", Done)
	if is := b.s.Show(t.Context(), shop).Steps[0].Standing[0].Choices; is["COPIES"] != "3" || is["TARGET"] != "live" || len(is) != 2 {
		t.Errorf("it is about %v", is)
	}
	if r := b.ask(with("1.4.3", "3")); r.State == Asked {
		t.Error("the next version with as many copies is asked for")
	} else {
		b.until(r.ID, Done)
	}
	if r := b.ask(with("1.4.4", "0")); r.State != Asked {
		t.Errorf("none instead of three: %s", r.State)
	}
}

// A question is about what is there when it is asked. It ends when something newer came there, and after some days.
func TestAnOldQuestionEnds(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	stop := b.work()
	old, elsewhere := b.ask(wish("1.4.2", "live")), b.ask(wish("1.4.2", "test"))
	b.later(2 * time.Hour)
	now := b.ask(wish("1.5.0", "live"))
	b.yes(now, nil)
	b.until(now.ID, Done)
	stop()
	if _, err := b.s.Yes(old.ID, old.Sum, "ada", nil); err == nil {
		t.Error("1.4.2 goes over 1.5.0")
	}
	b.s.tidies()
	if r, _ := b.s.RunOf(old.ID); r.State != Past || !strings.Contains(r.Words, "sk again") || !slices.Contains(b.ended, old.Asks) {
		t.Errorf("the old question is %s: %s", r.State, r.Words)
	}
	if r, _ := b.s.RunOf(elsewhere.ID); r.State != Asked {
		t.Errorf("what is for others does not wait any more: %s", r.State)
	}
	again := b.ask(wish("1.4.2", "live")) // on purpose, and the question says that it goes back
	there, is := b.s.Replaces(again)
	if !is || there.ID != now.ID || len(publish().GoesBack(again, there)) != 1 {
		t.Errorf("it would replace %+v", there)
	}
	b.yes(again, nil)

	b.later(limits.Reads(nil).Long("", limits.StepWaits) - 3*time.Hour)
	b.s.tidies()
	if r, _ := b.s.RunOf(elsewhere.ID); r.State != Asked {
		t.Errorf("before three days it is %s", r.State)
	}
	b.later(3 * time.Hour)
	if _, err := b.s.Yes(elsewhere.ID, elsewhere.Sum, "ada", nil); err == nil {
		t.Error("a yes counts after three days")
	}
	if r := b.ask(wish("1.4.2", "test")); r.ID == elsewhere.ID || r.State != Asked {
		t.Errorf("whoever asks again gets %s, %s", r.ID, r.State)
	}
}

func TestWhichVersionIsOlder(t *testing.T) {
	in := []string{"0.9", "1.0.0-alpha", "1.0.0-rc.2", "v1.0.0-rc.10", "1.0.0", "v1.4.2", "1.4.10", "1.10", "2.0.0.1"}
	for i, a := range in {
		for j, b := range in {
			if Older(a, b) != (i < j) {
				t.Errorf("%s before %s: %v", a, b, Older(a, b))
			}
		}
	}
	if Older("1.4", "1.4.0") || Older("v1.4.0", "1.4") {
		t.Error("1.4 is not 1.4.0")
	}
}

// Whoever was asked is taken out: their question is nobody's, and the first person hears the next one.
func TestAQuestionToSomebodyWhoIsGone(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	r := b.ask(wish("1.4.2", "test"))
	b.gone("ada")
	again := b.ask(wish("1.4.2", "test"))
	if again.ID == r.ID || again.State != Asked || again.Person != "" {
		t.Errorf("the wish waits for %q as %s", again.Person, again.ID)
	}
	if r, _ = b.s.RunOf(r.ID); r.State != Past {
		t.Errorf("the first one is %s", r.State)
	}
}

// From before a key is read until the box is gone no agent may come that could read it. While one is there the run waits.
func TestAKeyIsReadOnlyWhileNoAgentCanRead(t *testing.T) {
	b := newTable(t)
	b.accept(publish())
	var held, read, over atomic.Int32
	why := atomic.Pointer[string]{}
	why.Store(new("The agent Otto has no container of its own"))
	b.alone = func() (func(), error) {
		if no := why.Load(); no != nil {
			return nil, errors.New(*no)
		}
		held.Store(1)
		return func() { over.Add(1); held.Store(0) }, nil
	}
	key := b.s.Key
	b.s.Key = func(ctx context.Context, repo string, from Source) ([]byte, error) {
		read.Add(held.Load()*10 + 1)
		return key(ctx, repo, from)
	}
	b.do = func(context.Context, Job, io.Writer, Secret) (Ended, error) {
		read.Add(held.Load() * 100)
		return Ended{}, nil
	}
	defer b.work()()
	r := b.yes(b.ask(wish("1.4.2", "test")), nil)
	for range 500 {
		if r, _ = b.s.RunOf(r.ID); strings.Contains(r.Words, "Otto") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if r.State != Waits || r.Began != nil || read.Load() != 0 {
		t.Errorf("beside Otto it is %s (%s), and the key was read %d times", r.State, r.Words, read.Load())
	}
	why.Store(nil)
	b.later(time.Minute)
	b.s.wake()
	b.until(r.ID, Done)
	for i := 0; i < 500 && over.Load() == 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if read.Load() != 111 || over.Load() != 1 || held.Load() != 0 {
		t.Errorf("read %d, ended %d times, held %d", read.Load(), over.Load(), held.Load())
	}
}
