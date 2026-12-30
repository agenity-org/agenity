package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
)

var theModel = Caller{ID: itselfID, Name: Itself}

const givenToAnn = "I have given this to ann, but my model broke off before it could answer you."

// linesOf are the ones that Agenity itself has read, in all its conversations.
func linesOf(p *place) []string {
	return slices.DeleteFunc(p.heard(Itself), func(line string) bool { return line == "" || line == "crash" })
}

// hearsNow says something to Agenity itself and waits until it hears it, with whatever else.
func hearsNow(t *testing.T, p *place, r *Runtime, h Heard) {
	t.Helper()
	before := len(linesOf(p))
	r.HearsItself(h)
	until(t, "it hears "+h.Text, func() bool {
		r.keepItself()
		return slices.ContainsFunc(linesOf(p)[before:], func(line string) bool { return strings.Contains(line, h.Text) })
	})
}

// personReads waits until the person has read this and nothing else. " … " stands for any words.
func personReads(t *testing.T, r *Runtime, want ...string) {
	t.Helper()
	var got []string
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		r.keepItself()
		got = slices.DeleteFunc(inbox(r), func(s string) bool { return strings.HasPrefix(s, "[failure] agent ") })
		if slices.EqualFunc(got, want, func(got, want string) bool {
			begins, ends, _ := strings.Cut(want, " … ")
			return strings.HasPrefix(got, begins) && strings.HasSuffix(got, ends)
		}) {
			return
		}
	}
	t.Fatalf("the person reads\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
}

// hangs is a turn that has not ended for an hour.
func hangs(r *Runtime) {
	r.itself.mu.Lock()
	r.itself.since = time.Now().Add(-time.Hour)
	r.itself.mu.Unlock()
	r.keepItself()
}

// Agenity has given the message of the person to a lead, and then its model breaks off. Whatever
// takes over does not hear that message once more: it would give it to the lead a second time. The
// person reads what was done, and the next message is heard as always.
func TestWhatIsPassedOnIsNotHeardOnceMore(t *testing.T) {
	const said = "Tell the shop to delete the old page."
	for name, c := range map[string]struct {
		breaks func(*testing.T, *Runtime)
		reads  string
	}{
		"its subscription is full": {func(_ *testing.T, r *Runtime) { r.NoAnswer(theModel, "rate_limit", "You've hit your weekly limit") }, "[note] " + givenToAnn},
		"its model fails": {func(_ *testing.T, r *Runtime) { r.NoAnswer(theModel, "server_error", "API Error: Overloaded") },
			"[failure] My model on … gave no answer. " + givenToAnn + " Claude says: API Error: Overloaded"},
		"its turn hangs": {func(_ *testing.T, r *Runtime) { hangs(r) }, "[note] " + givenToAnn},
		"its program ends": {func(t *testing.T, r *Runtime) {
			first, _ := r.Get(Itself)
			if _, err := first.Inject([]byte("crash\r")); err != nil {
				t.Fatal(err)
			}
			until(t, "its program has ended", func() bool { now, _ := r.Get(Itself); return now != first })
		}, "[note] " + givenToAnn},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPlace(t)
			r := itselfAt(t, p)
			hearsNow(t, p, r, Heard{Text: said})
			r.SetsGoing("given this to ann")(nil)
			c.breaks(t, r)
			personReads(t, r, c.reads)
			hearsNow(t, p, r, Heard{Text: "And now?"})
			if got, want := linesOf(p), []string{"[the person] " + said, "[the person] And now?"}; !slices.Equal(got, want) {
				t.Errorf("it hears %q, want %q", got, want)
			}
			r.EndsTurn(theModel, "All is well.")
			personReads(t, r, c.reads, "All is well.")
		})
	}
}

// The same when a model that is paid by use takes over: it gets what came after that message.
func TestTheOtherModelDoesNotHearWhatIsPassedOn(t *testing.T) {
	const paid, given = "[note] My model … For now I answer on Quick, which is paid by use.", "[note] " + givenToAnn
	for name, c := range map[string]struct {
		breaks func(*Runtime)
		reads  []string
	}{
		"its model fails": {func(r *Runtime) { r.NoAnswer(theModel, "server_error", "API Error: Overloaded") }, []string{"[note] My model … Claude says: API Error: Overloaded", given, "It is well."}},
		"its turn hangs":  {hangs, []string{given, paid, "It is well."}},
	} {
		t.Run(name, func(t *testing.T) {
			_, r, asked, two := refusesSoon(t)
			two()
			r.SetsGoing("given this to ann")(nil)
			c.breaks(r)
			personReads(t, r, c.reads...)
			if got := <-asked; got != personThenAnn[1] || len(asked) != 0 {
				t.Errorf("the other model is asked %q, and %d more", got, len(asked))
			}
		})
	}
}

// What was not done is heard once more, as before. A repository that was made is there, also when no
// lead has started in it. What an agent asked for is no matter of the person.
func TestWhatIsLeftOfATurnThatBreaksOff(t *testing.T) {
	no := errors.New("no")
	for name, c := range map[string]struct {
		heard Heard
		tool  func(*Runtime)
		again bool
		reads []string
	}{
		"it could not pass it on": {Heard{Text: "Tell the shop"}, func(r *Runtime) { r.SetsGoing("given this to ann")(no) }, true, nil},
		"only a repository is made": {Heard{Text: "Begin a shop"}, func(r *Runtime) { r.SetsGoing("begun the project shop")(no, "made the repository ada/shop") }, false,
			[]string{"[note] I have made the repository ada/shop, but my model broke off before it could answer you."}},
		"two leads have it": {Heard{Text: "Tell both"}, func(r *Runtime) { r.SetsGoing("given this to ann")(nil); r.SetsGoing("given this to bob")(nil) }, false,
			[]string{"[note] I have given this to ann and given this to bob, but my model broke off before it could answer you."}},
		"an agent has asked": {Heard{From: "bob", Team: "blog", Text: "Ask the shop"}, func(r *Runtime) { r.SetsGoing("given this to ann")(nil) }, false, nil},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPlace(t)
			r := itselfAt(t, p)
			hearsNow(t, p, r, c.heard)
			c.tool(r)
			first := itselfOn(r)
			r.NoAnswer(theModel, "rate_limit", "You've hit your weekly limit")
			until(t, "it runs on the other subscription", func() bool { r.keepItself(); on := itselfOn(r); return on != "" && on != first })
			want := 1
			if c.again {
				want = 2
				until(t, "it hears that once more", func() bool { r.keepItself(); return len(linesOf(p)) == want })
			}
			r.keepItself()
			if got := linesOf(p); len(got) != want || r.ItselfWorks("") != c.again {
				t.Errorf("it hears %q and works: %v", got, r.ItselfWorks(""))
			}
			personReads(t, r, c.reads...)
		})
	}
}

// A tool takes longer than its turn. What it does belongs to that turn and not to the next one, and
// when it fails in the end the person hears that too.
func TestAToolThatTakesLongerThanItsTurn(t *testing.T) {
	p := newPlace(t)
	r := itselfAt(t, p)
	hearsNow(t, p, r, Heard{Text: "Begin a shop"})
	ended := r.SetsGoing("begun the project shop")
	hangs(r)
	const left = "[note] I have begun the project shop, but my model broke off before it could answer you."
	personReads(t, r, left)
	hearsNow(t, p, r, Heard{Text: "And now?"})
	ended(errors.New("the Git host is away"))
	const failed = "[failure] I have not begun the project shop after all: the Git host is away"
	personReads(t, r, left, failed)
	r.NoAnswer(theModel, "rate_limit", "You've hit your weekly limit")
	until(t, "it hears the next message once more", func() bool { r.keepItself(); return len(linesOf(p)) == 3 })
	if got, want := linesOf(p), []string{"[the person] Begin a shop", "[the person] And now?", "[the person] And now?"}; !slices.Equal(got, want) {
		t.Errorf("it hears %q, want %q", got, want)
	}
	personReads(t, r, left, failed)
}

// A turn that hangs is given up. The person hears it, also when it was the answer of a lead that
// Agenity was to tell them: it stands in the chat with that lead.
func TestThePersonHearsOfEachTurnThatIsGivenUp(t *testing.T) {
	const gone = "[failure] My model has not answered for 90 seconds, and nobody told me why. I have begun anew. "
	for name, c := range map[string]struct {
		heard Heard
		reads []string
	}{
		"what the person has said":      {Heard{Text: "Hello?"}, []string{gone + "Please say it once more."}},
		"what a lead has told them":     {Heard{From: "ann", Team: "shop", Lead: true, Told: true, Text: "All is sold."}, []string{gone + "What ann has told you stands in the chat with ann."}},
		"what a lead has asked Agenity": {Heard{From: "ann", Team: "shop", Lead: true, Text: "What does the blog do?"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPlace(t)
			r := itselfAt(t, p)
			hearsNow(t, p, r, c.heard)
			hangs(r)
			hearsNow(t, p, r, Heard{Text: "And now?"})
			personReads(t, r, c.reads...)
		})
	}
}

// Two places find at the same moment that it has to begin anew. The second one does not end the
// conversation that the first one has begun.
func TestAgenityItselfBeginsAnewOnce(t *testing.T) {
	p := newPlace(t)
	r := itselfAt(t, p)
	first, _ := r.Get(Itself)
	r.mu.Lock()
	d := r.desired[itselfID]
	r.mu.Unlock()
	r.beginItselfAnew(d)
	until(t, "it runs in a new session", func() bool { r.keepItself(); now, _ := r.Get(Itself); return itselfOn(r) != "" && now != first })
	second, _ := r.Get(Itself)
	r.beginItselfAnew(d)
	hearsNow(t, p, r, Heard{Text: "Hello?"})
	if now, _ := r.Get(Itself); now != second {
		t.Error("the new conversation is ended too")
	}
}

// Its program ends and does not come up again, so a model that is paid by use answers. Nobody has
// refused anything, and the person reads it all the same, once.
func TestThePersonAlwaysReadsThatTheModelIsPaidByUse(t *testing.T) {
	p, r, asked, _ := refusesSoon(t)
	write(t, filepath.Join(p.bin, Itself+".ends"), "no memory\n")
	first, _ := r.Get(Itself)
	_ = first.Close()
	until(t, "it does not run", func() bool { return itselfOn(r) == "" })
	const note = "[note] My program does not run: … For now I answer on Quick, which is paid by use."
	want := []string{note}
	for _, text := range []string{"How is the shop?", "And the blog?"} {
		r.HearsItself(Heard{Text: text})
		until(t, "the other model is asked "+text, func() bool { r.keepItself(); return len(asked) > 0 })
		if got := <-asked; got != "[the person] "+text {
			t.Errorf("the other model is asked %q", got)
		}
		want = append(want, "It is well.")
		personReads(t, r, want...)
	}
}

// The model that is paid by use gets the time with each message too, and what it repeats of that
// reaches nobody.
func TestTheModelPaidByUseKnowsTheTime(t *testing.T) {
	p, r, asked, _ := refusesSoon(t)
	r.itself.mu.Lock()
	r.itself.hooks.Instead = func(_ context.Context, _, heard string) (string, error) {
		asked <- heard
		return strings.Replace(heard, "What time is it?", "It is noon.", 1), nil
	}
	r.itself.hooks.Projects = func(string) string { return `{"projects":[]}` }
	r.itself.mu.Unlock()
	write(t, filepath.Join(p.bin, Itself+".ends"), "no memory\n")
	first, _ := r.Get(Itself)
	_ = first.Close()
	until(t, "it does not run", func() bool { return itselfOn(r) == "" })
	d := NewA2ADeliverer(r)
	const layout = "Monday 2 January 2006, 15:04 UTC-07:00"
	for minutes, zone := range map[int]string{0: " UTC+00:00", -210: " UTC-03:30"} {
		r.PersonIsAt("", minutes)
		msg := a2a.Message{Role: "user", Kind: "message", From: "operator", ContextID: Itself, Parts: []a2a.Part{{Kind: "text", Text: "What time is it?"}}}
		if _, err := d.Deliver(t.Context(), msg); err != nil {
			t.Fatal(err)
		}
		until(t, "the other model is asked", func() bool { r.keepItself(); return len(asked) > 0 })
		heard := strings.Replace(<-asked, ", PROJECTS in the last line] What time is it?\n\nPROJECTS {\"projects\":[]}", "] What time is it?", 1)
		when, _ := strings.CutSuffix(strings.TrimPrefix(heard, "[the person, "), "] What time is it?")
		if at, err := time.Parse(layout, when); err != nil || !strings.HasSuffix(when, zone) || at.Format(layout) != when || time.Since(at) > 3*time.Minute {
			t.Errorf("the other model is asked %q, want the time of now in%s", heard, zone)
		}
		until(t, "the person reads the answer", func() bool { r.keepItself(); return !r.ItselfWorks("") })
	}
	personReads(t, r, "[note] My program does not run: … For now I answer on Quick, which is paid by use.", "It is noon.", "It is noon.")
}

// What the projects are stands behind the words of the person when it is new in this conversation. A new
// one hears it again, and the model that is paid by use with each message: it remembers nothing.
func TestTheProjectsAreToldOnceInAConversation(t *testing.T) {
	p, r, asked, _ := refusesSoon(t)
	var is atomic.Value
	is.Store(`{"projects":["shop"]}`)
	r.itself.mu.Lock()
	other := r.itself.hooks.Instead
	r.itself.hooks.Instead = nil
	r.itself.hooks.Projects = func(string) string {
		r.AgentNames() // it asks the runtime, as the real one does
		return is.Load().(string)
	}
	r.itself.mu.Unlock()
	const below, shop, both = "[the person, PROJECTS in the last line] ", `PROJECTS {"projects":["shop"]}`, `PROJECTS {"projects":["blog","shop"]}`
	var want []string
	comes := func(lines ...string) {
		t.Helper()
		want = append(want, lines...)
		var got []string
		for end := time.Now().Add(20 * time.Second); len(got) < len(want) && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			r.keepItself()
			got = linesOf(p)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("it hears\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
		}
	}
	hears := func(h Heard, lines ...string) {
		t.Helper()
		r.HearsItself(h)
		comes(lines...)
	}
	hears(Heard{Text: "One?"}, below+"One?", shop)
	r.EndsTurn(theModel, "Yes.")
	hears(Heard{Text: "Two?"}, "[the person] Two?")
	r.EndsTurn(theModel, "Yes.")
	is.Store(`{"projects":["blog","shop"]}`)
	hears(Heard{From: "ann", Team: "shop", Lead: true, Told: true, Text: "All is sold."}, personThenAnn[1])
	r.EndsTurn(theModel, "All is sold.")
	hears(Heard{Text: "Three?"}, below+"Three?", both)

	first, _ := r.Get(Itself)
	if _, err := first.Inject([]byte("crash\r")); err != nil {
		t.Fatal(err)
	}
	comes(below+"Three?", both) // once more, in the next one
	r.EndsTurn(theModel, "Yes.")
	hears(Heard{Text: "Four?"}, "[the person] Four?")
	r.itself.mu.Lock()
	r.itself.hooks.Instead = other
	r.itself.mu.Unlock()
	r.NoAnswer(theModel, "server_error", "API Error: Overloaded")
	r.HearsItself(Heard{Text: "Five?"})
	for _, text := range []string{"Four?", "Five?"} {
		until(t, "the other model is asked "+text, func() bool { r.keepItself(); return len(asked) > 0 })
		if got := <-asked; got != below+text+"\n\n"+both {
			t.Errorf("the other model is asked %q", got)
		}
	}
	until(t, "it has answered", func() bool { return !r.ItselfWorks("") })
	r.itself.mu.Lock()
	r.itself.instead.until = time.Time{}
	r.itself.mu.Unlock()
	hears(Heard{Text: "Six?"}, below+"Six?", both)
}

// Some services repeat in a refusal what they were asked. The person reads all of it, and the log
// gets the kind and the status.
func TestTheLogHoldsNoWordsOfThePerson(t *testing.T) {
	log, err := os.Create(filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = log
	t.Cleanup(func() { os.Stderr = stderr; _ = log.Close() })
	p, r, _, _ := refusesSoon(t)
	r.itself.mu.Lock()
	r.itself.hooks.Instead = func(context.Context, string, string) (string, error) {
		return "", &Refusal{Status: 422, Said: "not allowed: How is my mother?"}
	}
	r.itself.mu.Unlock()
	hearsNow(t, p, r, Heard{Text: "How is my mother?"})
	r.NoAnswer(theModel, "invalid_request", "API Error: 400 not allowed: How is my mother?")
	personReads(t, r, "[note] My model … Claude says: API Error: 400 not allowed: How is my mother?", "[failure] I cannot answer: … it answered 422: not allowed: How is my mother?")
	b, err := os.ReadFile(log.Name())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"its model gave no answer: invalid_request, status 400\n", "the model that is paid by use gave no answer: it answered 422\n"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the log lacks %q", want)
		}
	}
	if strings.Contains(string(b), "mother") {
		t.Errorf("the log has words of the person:\n%s", b)
	}
}
