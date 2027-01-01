package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// openModels is a source that is paid by use, with one model that is marked for Agenity itself.
func openModels(t *testing.T, speaks string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	key := filepath.Join(t.TempDir(), "key") // as the installation brings it
	if err := os.WriteFile(key, []byte("a-key\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	text := "version: agenity.org/v1\nkind: provider\nid: house\nname: House\naccount: house-api\nkey_file: " + key + "\nusd_per_day: 1\n" +
		"offers: {openai-chat: \"http://127.0.0.1:9/v1\"}\nmodels: [{id: big, price: {in: 1, out: 9}}, {id: quick, name: Quick" + speaks + ", price: {in: 1, out: 2}}]\n"
	if err := os.WriteFile(filepath.Join(dir, "house.yaml"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func inbox(r *Runtime) (all []string) {
	for _, e := range r.Inbox() {
		all = append(all, e.Body)
	}
	return all
}

// No subscription answers. A model that is paid by use does, on the word of whoever has spoken, and
// the person knows it. After a while the subscription is asked again.
func TestAgenityItselfAnswersOnAnotherModel(t *testing.T) {
	openModels(t, ", speaks: true")
	p := newPlace(t)
	r := itselfAt(t, p)
	me := Caller{ID: itselfID, Name: Itself}
	type asked struct {
		heard, from string
		words       []string
	}
	calls, answers := make(chan asked, 9), make(chan string, 9)
	r.itself.mu.Lock()
	r.itself.hooks.Instead = func(ctx context.Context, _, heard string) (string, error) {
		by, words, _ := r.PassesOn()
		calls <- asked{heard, by.From, words}
		select {
		case a := <-answers:
			if a == "" {
				return "", errors.New("it answered 500")
			}
			return a, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	r.itself.mu.Unlock()
	typed := func(text string) {
		t.Helper()
		until(t, "it is typed: "+text, func() bool {
			r.keepItself()
			_, words, ok := r.PassesOn()
			return itselfOn(r) != "" && ok && len(words) > 0 && words[len(words)-1] == text
		})
	}
	next := func() asked {
		t.Helper()
		until(t, "the other model is asked", func() bool { r.keepItself(); return len(calls) > 0 })
		return <-calls
	}
	reads := func(want ...string) {
		t.Helper()
		until(t, "the person reads "+strings.Join(want, " | "), func() bool {
			return slices.EqualFunc(inbox(r), want, func(got, want string) bool { return strings.HasPrefix(got, want) })
		})
	}

	// Both subscriptions refuse, then the other model hears the same.
	r.HearsItself(Heard{Text: "Can you hear me?"})
	typed("Can you hear me?")
	first := itselfOn(r)
	r.NoAnswer(me, "oauth_org_not_allowed", "your plan has ended")
	until(t, "it runs on the other subscription", func() bool { r.keepItself(); on := itselfOn(r); return on != "" && on != first })
	typed("Can you hear me?")
	r.NoAnswer(me, "oauth_org_not_allowed", "your plan has ended")
	if a := next(); a.heard != "[the person] Can you hear me?" || a.from != "" || !slices.Equal(a.words, []string{"Can you hear me?"}) {
		t.Errorf("the other model is asked %+v", a)
	}
	const note = "[note] Claude does not let me use "
	reads(note)
	if got := inbox(r)[0]; !strings.Contains(got, "For now I answer on Quick, which is paid by use.") || !strings.HasSuffix(got, "Claude says: your plan has ended") {
		t.Errorf("the person reads %q", got)
	}
	if _, model, on := r.ItselfOn(""); model != "Quick" || on != "House" {
		t.Errorf("the page says that it runs on %q, %q", model, on)
	}

	// What an agent writes has the word of that agent. A late end of the turn that was given up is
	// no answer, and no reason to begin again.
	r.HearsItself(Heard{From: "ann", Team: "shop", Lead: true, Told: true, Text: "Done."})
	r.EndsTurn(me, "late words")
	r.NoAnswer(me, "server_error", "late")
	if len(calls) != 0 {
		t.Error("two messages are under way at once")
	}
	answers <- "Yes, I hear you."
	if a := next(); a.from != "ann" {
		t.Errorf("the second one is asked on the word of %q", a.from)
	}
	answers <- "" // the other model fails too
	reads(note, "Yes, I hear you.", "[failure] I cannot answer: no subscription answers me, and the model that is paid by use does not either: it answered 500")

	// The next one goes there at once, without a second note.
	r.HearsItself(Heard{Text: "And now?"})
	next()
	answers <- "Now too."
	reads(note, "Yes, I hear you.", "[failure]", "Now too.")

	// Later the subscription is asked again, in a new conversation that knows what was said.
	was, _ := r.Get(Itself)
	r.itself.mu.Lock()
	r.itself.instead.until = time.Now()
	r.itself.mu.Unlock()
	r.HearsItself(Heard{Text: "Good morning"})
	typed("Good morning")
	if now, _ := r.Get(Itself); now == was {
		t.Error("it goes on in the conversation that has missed the answers")
	}
	if !r.EndsTurn(me, "Good morning!") || len(calls) != 0 {
		t.Error("the subscription answers, and nobody hears it")
	}
}

// refusesSoon is a daemon with a subscription and another model, which notes what it is asked. two
// lets the person speak and an agent wait behind them, in a conversation on the subscription.
func refusesSoon(t *testing.T) (p *place, r *Runtime, asked chan string, two func()) {
	t.Helper()
	openModels(t, ", speaks: true")
	p = newPlace(t)
	r = itselfAt(t, p)
	asked = make(chan string, 9)
	r.itself.mu.Lock()
	r.itself.hooks.Instead = func(_ context.Context, _, heard string) (string, error) {
		asked <- heard
		return "It is well.", nil
	}
	r.itself.mu.Unlock()
	return p, r, asked, func() {
		t.Helper()
		before := len(p.heard(Itself))
		r.itself.mu.Lock()
		r.itself.instead.until = time.Time{}
		r.itself.mu.Unlock()
		r.HearsItself(Heard{Text: "How is the shop?"})
		until(t, "it hears the person", func() bool {
			r.keepItself()
			return slices.Contains(p.heard(Itself)[before:], personThenAnn[0])
		})
		r.HearsItself(Heard{From: "ann", Team: "shop", Lead: true, Told: true, Text: "All is sold."})
	}
}

var personThenAnn = []string{"[the person] How is the shop?", "[ann, the lead of the project shop, tells the person] All is sold."}

// What was refused is answered before what came later, whoever types at that moment, and nothing
// more goes into the conversation that was refused.
func TestTheOtherModelKeepsTheOrder(t *testing.T) {
	p, r, asked, two := refusesSoon(t)
	for n := range 10 {
		two()
		rest := typists(t, r)
		r.NoAnswer(Caller{ID: itselfID, Name: Itself}, "server_error", "API Error: Overloaded")
		until(t, "the other model has answered both", func() bool { return len(asked) == 2 && !r.ItselfWorks("") })
		rest()
		if got := []string{<-asked, <-asked}; !slices.Equal(got, personThenAnn) {
			t.Fatalf("round %d: the other model is asked %q", n+1, got)
		}
		if got := p.heard(Itself); slices.Contains(got, personThenAnn[1]) {
			t.Fatalf("round %d: the conversation that was refused hears %q", n+1, got)
		}
	}
}

// The subscription refuses, and on the next one the program does not even start. The other model
// answers what was under way, instead of nobody.
func TestTheOtherModelAnswersWhenTheNextStartFails(t *testing.T) {
	p, r, asked, two := refusesSoon(t)
	two()
	write(t, filepath.Join(p.bin, Itself+".ends"), "no memory\n")
	r.NoAnswer(Caller{ID: itselfID, Name: Itself}, "rate_limit", "You've hit your weekly limit")
	until(t, "the other model has answered both", func() bool { r.keepItself(); return len(asked) == 2 })
	if got := []string{<-asked, <-asked}; !slices.Equal(got, personThenAnn) {
		t.Errorf("the other model is asked %q", got)
	}
}

// Without a subscription at all Agenity itself is here on the other model: on one that is marked for
// it, else on the first one, and then the person reads that nobody has tried it. When the installation
// brings that model, nobody has to go through the setup first: a Git account can be missing for long,
// and the person has somebody to ask all the same.
func TestAgenityItselfWithoutASubscription(t *testing.T) {
	const quick, big = "Quick, which is paid by use.", "big, which is paid by use. Nobody has tried it for this yet."
	for name, c := range map[string]struct {
		speaks, on string
		finished   bool
	}{"a model is marked": {", speaks: true", quick, true}, "none is": {"", big, true},
		"a model is marked and the setup is open": {", speaks: true", quick, false}, "none is and the setup is open": {"", big, false}} {
		t.Run(name, func(t *testing.T) {
			openModels(t, c.speaks)
			p := newPlace(t)
			if err := os.RemoveAll(filepath.Join(p.state, accountsFolder)); err != nil {
				t.Fatal(err)
			}
			r := p.daemon()
			loop(t, r)
			if err := r.ChangeSetup(nil, nil, &c.finished); err != nil {
				t.Fatal(err)
			}
			r.itself.hooks = ItselfHooks{Runs: func(string) (string, string, bool) { return "", "", false }, Briefing: func(string) string { return "x" }, Answer: func(string, string) {},
				Instead: func(context.Context, string, string) (string, error) { return "Hello.", nil }}
			r.keepItself()
			if !r.HasItself() {
				t.Fatal("Agenity itself is not here")
			}
			r.HearsItself(Heard{Text: "Hello?"})
			until(t, "it answers", func() bool {
				return slices.Equal(inbox(r), []string{"[note] No subscription is connected that I can run on. For now I answer on " + c.on, "Hello."})
			})
			if chosen := slices.DeleteFunc(r.ItselfOptions(""), func(o ItselfOption) bool { return !o.Chosen || !o.Usual }); len(chosen) != 1 || !strings.HasPrefix(c.on, chosen[0].Name) {
				t.Errorf("the page shows as chosen %+v", chosen)
			}
			if _, runs, why := r.ItselfState(""); !runs || why != "" {
				t.Errorf("the page says that it does not run: %q", why)
			}
		})
	}
}

// Some models cannot use tools, and their source refuses the call. Then the next one hears the same,
// and the first one is not asked again. When none is left, the person reads the reason.
func TestAModelThatCannotUseToolsIsPassedBy(t *testing.T) {
	openModels(t, "")
	r := newPlace(t).daemon()
	loop(t, r)
	finished := true
	if err := r.ChangeSetup(nil, nil, &finished); err != nil {
		t.Fatal(err)
	}
	refuse, asked := map[string]bool{"big": true}, make(chan string, 9)
	r.itself.hooks = ItselfHooks{Runs: func(string) (string, string, bool) { return "", "", false }, Briefing: func(string) string { return "x" }, Answer: func(string, string) {},
		Instead: func(_ context.Context, _, heard string) (string, error) {
			on, err := r.InsteadCall()
			if err != nil {
				return "", err
			}
			asked <- on.Model.ID + " " + heard
			if refuse[on.Model.ID] {
				return "", &Refusal{Status: 400, Said: "tools are not supported"}
			}
			return "Hello.", nil
		}}
	says := func(n int, want string) {
		t.Helper()
		r.HearsItself(Heard{Text: "Hello?"})
		until(t, "the person reads "+want, func() bool {
			r.keepItself()
			all := inbox(r)
			return len(all) == n && all[n-1] == want && !r.ItselfWorks("")
		})
	}
	says(3, "Hello.") // two notes, for each of them answers for the first time
	says(4, "Hello.")
	for _, want := range []string{"big", "quick", "quick"} {
		if got := <-asked; got != want+" [the person] Hello?" {
			t.Errorf("asked is %q, want %q", got, want)
		}
	}
	refuse["quick"] = true
	says(5, "[failure] I cannot answer: no subscription answers me, and the model that is paid by use does not either: it answered 400: tools are not supported")
}

// A model can refuse while the next turn is being prepared. Then that turn is for the one after it.
func TestAModelThatHasJustRefusedIsNotAskedAgain(t *testing.T) {
	openModels(t, "")
	r := newPlace(t).daemon()
	loop(t, r)
	finished := true
	if err := r.ChangeSetup(nil, nil, &finished); err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	asked := make(chan string, 9)
	r.itself.mu.Lock()
	r.itself.hooks = ItselfHooks{Runs: func(string) (string, string, bool) { return "", "", false }, Briefing: func(string) string { return "x" }, Answer: func(string, string) {},
		Projects: func(string) string { // after the choice of the model, and before it is asked
			once.Do(func() {
				r.itself.mu.Lock()
				defer r.itself.mu.Unlock()
				r.itself.instead.refuses = append(r.itself.instead.refuses, Choice{Model: "house/big"})
			})
			return ""
		},
		Instead: func(context.Context, string, string) (string, error) {
			on, err := r.InsteadCall()
			asked <- on.Model.ID
			return "Hello.", err
		}}
	r.itself.mu.Unlock()
	r.HearsItself(Heard{Text: "Hello?"})
	until(t, "an answer", func() bool { r.keepItself(); return len(asked) > 0 })
	if got := <-asked; got != "quick" {
		t.Errorf("asked is %q, which has just refused", got)
	}
}

// A subscription that is connected and full is no reason to spend money on a model that nobody has
// chosen or marked.
func TestAnUnmarkedModelIsNotAskedBesideASubscription(t *testing.T) {
	openModels(t, "")
	r := itselfAt(t, newPlace(t))
	r.itself.mu.Lock()
	r.itself.hooks.Instead = func(context.Context, string, string) (string, error) { return "Hello.", nil }
	r.itself.mu.Unlock()
	if r.canInstead(Order{}) {
		t.Error("a model that nobody has chosen could answer")
	}
	for _, o := range r.ItselfOptions("") {
		if o.Usual != (o.Model == usualModel) {
			t.Errorf("%s is the usual one: %v", o.Model, o.Usual)
		}
		if want := !slices.Contains([]string{usualModel, "claude-haiku-5-5"}, o.Model); o.Untried != want {
			t.Errorf("%s was never tried for this: %v, want %v", o.Model, o.Untried, want)
		}
	}
}
