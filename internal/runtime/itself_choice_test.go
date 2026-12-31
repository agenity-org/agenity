package runtime

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	usualModel = "claude-sonnet-5-6" // the one that the register marks for Agenity itself
	otherModel = "claude-opus-5-6"
)

// choosing is a daemon with Agenity itself on what the person has chosen. begun is how many
// conversations have begun.
func choosing(t *testing.T, p *place, instead func(ctx context.Context, heard string) (string, error)) (r *Runtime, begun *atomic.Int32) {
	t.Helper()
	r, begun = p.daemon(), &atomic.Int32{}
	loop(t, r)
	finished := true
	if err := r.ChangeSetup(nil, nil, &finished, nil, nil); err != nil {
		t.Fatal(err)
	}
	r.itself.hooks = ItselfHooks{Answer: func(string, string) {}, Briefing: func(string) string { begun.Add(1); return "x" }, Instead: withoutPerson(instead),
		Runs: r.ItselfRuns}
	t.Cleanup(func() { _ = r.Stop(Itself) })
	return r, begun
}

func withoutPerson(instead func(context.Context, string) (string, error)) func(context.Context, string, string) (string, error) {
	if instead == nil {
		return nil
	}
	return func(ctx context.Context, _, heard string) (string, error) { return instead(ctx, heard) }
}

func chooses(t *testing.T, r *Runtime, program, model string) {
	t.Helper()
	if err := r.ChooseItself(Choice{program, model}, ""); err != nil {
		t.Fatalf("the person cannot choose %s %s: %v", program, model, err)
	}
}

// lastStart is the model with which its program was started last.
func (p *place) lastStart() string {
	all := p.lines("starts", Itself, "|")
	if len(all) == 0 {
		return ""
	}
	_, rest, _ := strings.Cut(all[len(all)-1], "--model ")
	model, _, _ := strings.Cut(rest, " ")
	return model
}

// startedOn waits until its program was started with this model: it says so a moment after the daemon has it.
func (p *place) startedOn(t *testing.T, when, model string) {
	t.Helper()
	until(t, when+" it runs on "+model, func() bool { return p.lastStart() == model })
}

// The person chooses another model of the subscription. What is being answered ends on the old one,
// the next message goes to the new one in a new conversation, and the choice is still there after a
// restart of the daemon.
func TestThePersonChoosesTheModelOfAgenityItself(t *testing.T) {
	p, me := newPlace(t), Caller{ID: itselfID, Name: Itself}
	r, begun := choosing(t, p, nil)
	until(t, "Agenity itself runs", func() bool { r.keepItself(); return itselfOn(r) != "" })
	p.startedOn(t, "without a choice", usualModel)
	if r.ItselfUntried("") {
		t.Error("the usual model counts as untried")
	}
	marked := func() (all []string) {
		for _, o := range r.ItselfOptions("") {
			if o.Chosen || o.Usual {
				all = append(all, fmt.Sprintf("%s %s of %s chosen=%v usual=%v", o.Runs, o.Name, o.From, o.Chosen, o.Usual))
			}
		}
		return all
	}
	if got := marked(); !slices.Equal(got, []string{"Claude Code " + ShownModel(usualModel) + " of Claude subscription chosen=true usual=true"}) {
		t.Errorf("the page offers %q", got)
	}
	if err := r.ChooseItself(Choice{"claude-code", "claude-none-1"}, ""); err == nil {
		t.Error("a model that nobody has can be chosen")
	}

	first, _ := r.Get(Itself)
	r.HearsItself(Heard{Text: "one"})
	until(t, "it hears one", func() bool { return slices.Contains(p.heard(Itself), "[the person] one") })
	chooses(t, r, "claude-code", otherModel)
	r.HearsItself(Heard{Text: "two"})
	r.keepItself()
	if now, _ := r.Get(Itself); now != first || !r.ItselfWorks("") {
		t.Error("what was being answered breaks off")
	}
	if !r.EndsTurn(me, "Answer to one") {
		t.Error("the answer that was under way is lost")
	}
	m := &model{t: t, p: p, r: r, lines: []string{"[the person] one"}}
	m.answers("two", 1)
	if now, _ := r.Get(Itself); now == first || p.lastStart() != otherModel || begun.Load() != 2 {
		t.Errorf("the next message is heard on %q, after %d starts", p.lastStart(), begun.Load())
	}
	if got := inbox(r); !slices.Equal(got, []string{"Answer to one", "Answer to two"}) {
		t.Errorf("the person reads %q", got)
	}
	if _, model, account := r.ItselfOn(""); model != ShownModel(otherModel) || account == "" {
		t.Errorf("the page says that it runs on %q, %q", model, account)
	}
	if got := marked(); len(got) != 2 || !strings.HasSuffix(got[0], ShownModel(otherModel)+" of Claude subscription chosen=true usual=false") {
		t.Errorf("the page offers %q", got)
	}

	r.Shutdown(10 * time.Second)
	r, _ = choosing(t, p, nil)
	until(t, "Agenity itself runs again", func() bool { r.keepItself(); return itselfOn(r) != "" })
	if got := p.lastStart(); got != otherModel {
		t.Errorf("after a restart of the daemon it runs on %q", got)
	}
}

// While the program is being started the person chooses once more: the last choice counts.
func TestTheLastChoiceCounts(t *testing.T) {
	p := newPlace(t)
	r, _ := choosing(t, p, nil)
	chosen := false
	r.itself.hooks.Briefing = func(string) string {
		if !chosen {
			chosen = true
			chooses(t, r, "claude-code", otherModel)
		}
		return "x"
	}
	r.HearsItself(Heard{Text: "hello"})
	(&model{t: t, p: p, r: r}).answers("hello", 1)
	if got := p.lastStart(); got != otherModel {
		t.Errorf("it answers on %q", got)
	}
}

// The person starts it again in the middle of an answer that does not come.
func TestThePersonStartsAgenityItselfAgain(t *testing.T) {
	p := newPlace(t)
	r, begun := choosing(t, p, nil)
	until(t, "Agenity itself runs", func() bool { r.keepItself(); return itselfOn(r) != "" })
	first, _ := r.Get(Itself)
	r.HearsItself(Heard{Text: "hello"})
	until(t, "it hears it", func() bool { return slices.Contains(p.heard(Itself), "[the person] hello") })
	if err := r.RestartItself(); err != nil {
		t.Fatal(err)
	}
	(&model{t: t, p: p, r: r, lines: []string{"[the person] hello"}}).answers("hello", 2)
	if now, _ := r.Get(Itself); now == first || begun.Load() != 2 {
		t.Errorf("it has begun %d times", begun.Load())
	}
	if got := inbox(r); !slices.Equal(got, []string{"Answer to hello"}) {
		t.Errorf("the person reads %q", got)
	}
}

// The person chooses a model that is paid by use, although a subscription is there. It answers
// without a program and without a word about it. When it fails, the subscription hears the same, the
// person reads that once, and later the chosen one is asked again.
func TestThePersonChoosesAModelPaidByUse(t *testing.T) {
	openModels(t, "") // none is marked: only a person chooses it
	p := newPlace(t)
	type asked struct{ heard, model string }
	calls, answers := make(chan asked, 9), make(chan error, 9)
	var r *Runtime
	r, _ = choosing(t, p, func(ctx context.Context, heard string) (string, error) {
		on, err := r.InsteadCall()
		if err != nil {
			return "", err
		}
		calls <- asked{heard, on.Model.ID}
		select {
		case err := <-answers:
			return "Paid answer", err
		case <-ctx.Done():
			return "", ctx.Err()
		}
	})
	waits := func(what string, ok func() bool) {
		t.Helper()
		until(t, what, func() bool { r.keepItself(); return ok() })
	}
	waits("Agenity itself runs", func() bool { return itselfOn(r) != "" })

	r.HearsItself(Heard{Text: "one"})
	waits("it hears one", func() bool { return slices.Contains(p.heard(Itself), "[the person] one") })
	chooses(t, r, "", "house/big")
	r.HearsItself(Heard{Text: "two"})
	r.keepItself()
	if len(calls) != 0 {
		t.Error("two messages are under way at once")
	}
	r.EndsTurn(Caller{ID: itselfID, Name: Itself}, "Answer to one")
	waits("the chosen model is asked", func() bool { return len(calls) == 1 })
	chooses(t, r, "", "house/quick") // it ends what it is at as big
	if on, err := r.InsteadCall(); err != nil || on.Model.ID != "big" {
		t.Errorf("in the middle of the answer the model becomes %q, %v", on.Model.ID, err)
	}
	answers <- nil
	if got := <-calls; got != (asked{"[the person] two", "big"}) {
		t.Errorf("asked is %+v", got)
	}
	waits("its program ends", func() bool { s, _ := r.Get(Itself); return s == nil })
	if _, runs, why := r.ItselfState(""); !runs || why != "" {
		t.Errorf("the page says that it does not run: %q", why)
	}
	if program, model, on := r.ItselfOn(""); program != "" || model != "Quick" || on != "House" {
		t.Errorf("the page says that it runs on %q %q %q", program, model, on)
	}
	if !r.ItselfUntried("") {
		t.Error("the page does not say that nobody has tried this model")
	}

	// It fails. The subscription answers the same, and the person reads which one does.
	r.HearsItself(Heard{Text: "three"})
	waits("the chosen model is asked", func() bool { return len(calls) == 1 })
	if got := <-calls; got.model != "quick" {
		t.Errorf("the next message goes to %q", got.model)
	}
	answers <- errors.New("it answered 402: no money left.")
	m := &model{t: t, p: p, r: r, lines: p.heard(Itself)}
	m.answers("three", 1)
	const note = "[note] Quick, the model that you have chosen for me, gives no answer: it answered 402: no money left. For now I answer on Claude Code with " + ShownModel(usualModel) + "."
	if got := inbox(r); !slices.Equal(got, []string{"Answer to one", "Paid answer", note, "Answer to three"}) {
		t.Errorf("the person reads %q", got)
	}
	if len(calls) != 0 {
		t.Error("the model that has failed is asked again at once")
	}
	r.itself.mu.Lock()
	r.itself.instead.away = time.Now()
	r.itself.mu.Unlock()
	r.HearsItself(Heard{Text: "four"})
	waits("the chosen model is asked again", func() bool { return len(calls) == 1 })
	<-calls
	answers <- nil
	waits("it answers", func() bool { got := inbox(r); return got[len(got)-1] == "Paid answer" })

	// Back to the subscription, which knows nothing of the last answer: a new conversation.
	chooses(t, r, "claude-code", otherModel)
	r.HearsItself(Heard{Text: "five"})
	m.answers("five", 1)
	if p.lastStart() != otherModel || len(calls) != 0 {
		t.Errorf("it answers on %q", p.lastStart())
	}
	var kinds []string
	for _, s := range r.ItselfSteps("") {
		kinds = append(kinds, s.Kind+" "+s.Text)
	}
	if want := []string{"on big", "hears [the person] two", "says Paid answer", "on Quick", "hears [the person] three", "fails it answered 402: no money left."}; !slices.Equal(kinds[:min(len(kinds), 6)], want) {
		t.Errorf("the page shows %q", kinds)
	}
}

// Without a subscription nothing else can answer. The person reads which model it was, and it is
// asked again with the next message.
func TestAChosenModelFailsAndNothingElseIsThere(t *testing.T) {
	openModels(t, "")
	r := newPlace(t).daemon()
	loop(t, r)
	finished := true
	if err := r.ChangeSetup(nil, nil, &finished, nil, nil); err != nil {
		t.Fatal(err)
	}
	fails := errors.New("it answered 500")
	r.itself.hooks = ItselfHooks{Runs: func(string) (string, string, bool) { return "", "", false }, Briefing: func(string) string { return "x" }, Answer: func(string, string) {},
		Instead: func(context.Context, string, string) (string, error) { return "Hello.", fails }}
	chooses(t, r, "", "house/quick")
	if !r.HasItself() {
		t.Error("a model is chosen, and it is not here")
	}
	r.HearsItself(Heard{Text: "Hello?"})
	until(t, "the person reads why", func() bool {
		return slices.Equal(inbox(r), []string{"[failure] I cannot answer: Quick, the model that you have chosen for me, gives no answer: it answered 500"})
	})
	until(t, "it is ready again", func() bool { return !r.ItselfWorks("") })
	r.itself.mu.Lock()
	fails = nil
	r.itself.mu.Unlock()
	r.HearsItself(Heard{Text: "Hello?"})
	until(t, "it answers", func() bool { return len(inbox(r)) == 2 && inbox(r)[1] == "Hello." })
}
