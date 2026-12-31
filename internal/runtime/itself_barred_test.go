package runtime

import (
	"slices"
	"testing"
	"time"
)

// refusedOn is a daemon whose Agenity itself was refused on the subscription first, for this reason,
// and has answered the person on the other one.
func refusedOn(t *testing.T, p *place, reason string) (r *Runtime, first, other string) {
	t.Helper()
	r = itselfAt(t, p)
	first = itselfOn(r)
	r.HearsItself(Heard{Text: "Can you hear me?"})
	hears := func() bool { r.keepItself(); return itselfOn(r) != "" && r.ItselfWorks("") }
	until(t, "it hears the person", hears)
	r.NoAnswer(Caller{ID: itselfID, Name: Itself}, reason, "no")
	until(t, "it hears the person on the other one", func() bool { return hears() && itselfOn(r) != first })
	other = itselfOn(r)
	r.EndsTurn(Caller{ID: itselfID, Name: Itself}, "Yes.")
	return r, first, other
}

// anewOn begins its conversation anew and says on which subscription.
func anewOn(t *testing.T, r *Runtime) string {
	t.Helper()
	was, _ := r.Get(Itself)
	if err := r.RestartItself(); err != nil {
		t.Fatal(err)
	}
	until(t, "Agenity itself runs anew", func() bool {
		r.keepItself()
		now, _ := r.Get(Itself)
		return itselfOn(r) != "" && now != was
	})
	return itselfOn(r)
}

// barred are the subscriptions of which the page says that Claude does not let Agenity use them.
func barred(r *Runtime) (all []string) {
	list, _ := r.Subscriptions()
	for _, a := range list {
		if a.Barred {
			all = append(all, a.ID)
		}
	}
	return all
}

// An update does not forget which subscription was refused a moment ago: else the next message of a
// person would pay for one more try. A new sign-in to it takes the mark away.
func TestWhatWasRefusedStaysClosedAfterARestart(t *testing.T) {
	p := newPlace(t)
	r, first, other := refusedOn(t, p, "rate_limit")
	r.Shutdown(10 * time.Second)
	r = itselfAt(t, p)
	if on := itselfOn(r); on != other || !roomOf(r.rooms(time.Now()), first).closed {
		t.Errorf("after a restart it runs on %q again", on)
	}
	if roomOf(r.rooms(time.Now().Add(triedAgain+time.Minute)), first).closed {
		t.Error("it is never tried again, although it was only full")
	}
	if got := barred(r); len(got) != 0 {
		t.Errorf("Claude does not let Agenity use %q, says the page", got)
	}
	r.signedIn(first, true)
	if roomOf(r.rooms(time.Now()), first).closed {
		t.Error("somebody has signed in to it, and it is still closed")
	}
	r.Shutdown(10 * time.Second)
	if r = itselfAt(t, p); roomOf(r.rooms(time.Now()), first).closed {
		t.Error("after a restart it is closed again")
	}
}

// What Claude does not let Agenity use, Agenity itself does not try again by itself while another one
// works, however long that is ago. It does when there is no other one, and once it has an answer
// there, or somebody has signed in to it again, it is like the others.
func TestAgenityItselfDoesNotGoBackToWhatClaudeRefuses(t *testing.T) {
	for _, reason := range []string{"oauth_org_not_allowed", "account_on_hold", "billing_error"} {
		t.Run(reason, func(t *testing.T) {
			p := newPlace(t)
			r, first, other := refusedOn(t, p, reason)
			later := func() { // the mark has run out
				r.mu.Lock()
				defer r.mu.Unlock()
				delete(r.shifts.Bad, first)
			}
			later()
			if on := anewOn(t, r); on != other {
				t.Errorf("half an hour later it runs on %q again", on)
			}
			r.Shutdown(10 * time.Second)
			r = itselfAt(t, p)
			later()
			if on := anewOn(t, r); on != other {
				t.Errorf("after a restart it runs on %q again", on)
			}
			if got := barred(r); !slices.Equal(got, []string{first}) {
				t.Errorf("Claude does not let Agenity use %q, says the page", got)
			}

			signedOut(t, p.state, other)
			if on := anewOn(t, r); on != first {
				t.Fatalf("there is no other one, and it runs on %q", on)
			}
			signedIn(t, p.state, other)
			r.signInOf(other, true) // as FollowClaudeAccounts does
			until(t, "it goes to the other one as soon as that works", func() bool { r.keepItself(); return itselfOn(r) == other })
			signedOut(t, p.state, other)
			if on := anewOn(t, r); on != first {
				t.Fatalf("there is no other one, and it runs on %q", on)
			}
			r.HearsItself(Heard{Text: "And now?"})
			until(t, "it hears the person", func() bool { r.keepItself(); return r.ItselfWorks("") })
			r.EndsTurn(Caller{ID: itselfID, Name: Itself}, "Now it goes.")
			if got := barred(r); len(got) != 0 {
				t.Errorf("it has answered on %q, and the page says still that Claude does not let it", got)
			}
			signedIn(t, p.state, other)

			r.mu.Lock()
			r.barLocked(first, time.Now())
			r.mu.Unlock()
			r.signedIn(first, true)
			if got := barred(r); len(got) != 0 {
				t.Errorf("somebody has signed in again, and the page still says it of %q", got)
			}
		})
	}
}
