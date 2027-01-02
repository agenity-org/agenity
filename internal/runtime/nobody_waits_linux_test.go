package runtime

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// heardHouse is a house in which those who give work hear how it ends, a moment after that.
type heardHouse struct{ *anewHouse }

const soon = 80 * time.Millisecond

func newHeardHouse(t *testing.T) *heardHouse {
	t.Helper()
	h := &heardHouse{newAnewHouse(t)}
	h.pace = func(p *pace) { p.calm = soon }
	h.sets(soon, time.Hour)
	return h
}

func (h *heardHouse) sets(calm, late time.Duration) {
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	h.r.pace.calm, h.r.pace.late = calm, late
}

// news is what Agenity has said to an agent about others, or about a ticket that is not handed in.
func (h *heardHouse) news(name string) (all []string) {
	h.t.Helper()
	texts := h.hears(name)
	if name == "bob" {
		texts = h.got(name)
	}
	for _, text := range texts {
		if strings.Contains(text, "who work for you") || strings.Contains(text, "still in your hands") || strings.Contains(text, "Agenity has ended your turn") {
			all = append(all, text)
		}
	}
	return all
}

// hear waits until somebody has had n of them, and fails when there is one more a while later. It returns the last one.
func (h *heardHouse) hear(name string, n int, has_ ...string) string {
	h.t.Helper()
	for limit := time.Now().Add(30 * time.Second); len(h.news(name)) < n; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(limit) {
			h.t.Errorf("%s does not hear it, and has %q", name, h.news(name))
			h.tells()
			h.t.FailNow()
		}
	}
	time.Sleep(6 * soon)
	all := h.news(name)
	if len(all) != n {
		h.t.Fatalf("%s hears %d and not %d: %q", name, len(all), n, all)
	}
	if n == 0 {
		return ""
	}
	has(h.t, name, all[n-1], has_...)
	return all[n-1]
}

// turn lets an agent read a message, do its work and end the turn with these words, of which OpenCode says its own.
func (h *heardHouse) turn(from, name, text string, tells ...string) {
	h.t.Helper()
	id := h.says(from, name, text, name != "bob")
	h.done(name, id, tells...)
}

func (h *heardHouse) done(name, id string, tells ...string) {
	h.t.Helper()
	if name == "bob" && len(tells) > 0 { // it writes in its turn, and this is quicker than the program
		until(h.t, "it begins its turn", func() bool { return h.wanted(name).promise.Since.IsZero() })
	}
	for _, to := range tells {
		h.says(name, to, "It is done.", false)
	}
	if name == "bob" {
		h.over(name, id)
		return
	}
	h.r.EndsTurn(h.as(name), "I have looked around.")
}

// takes gives an agent a ticket in the name of the lead, as agenity.write_ticket does.
func (h *heardHouse) takes(name string, number int) {
	h.t.Helper()
	h.gives(name, number)
	h.r.GaveWork(h.as("lead"), name)
}

func lastWordsOf(name string) string {
	if name == "bob" {
		return "wörd1"
	}
	return "I have looked around."
}

// A helper that ends its turn without a word, and one that has said it itself. Nobody hears the same twice, and nothing when nobody gave it work.
func TestWhoGaveWorkHearsHowItEnds(t *testing.T) {
	for _, kind := range bothKinds {
		t.Run(kind, func(t *testing.T) {
			h := newHeardHouse(t)
			name := h.one(kind)
			h.turn("lead", name, "Look around.\nsay 2")
			told := h.hear("lead", 1, "- "+name+": It has ended its turn and wrote you nothing.", lastWordsOf(name), "`agenity.send_to_session`")
			hasNot(t, "the lead", told, "icket #")

			h.r.TurnBegins(h.as(name))
			h.r.turnEnds(h.as(name))
			h.hear("lead", 1) // nothing lies between that and the message before

			h.turn("lead", name, "Look once more.\nwait 300ms\nsay 2", "lead")
			h.hear("lead", 1)
			h.hear(name, 0)
			if d := h.wanted(name); d.promise.Gave != "" || len(d.promise.Hear) > 0 || !d.promise.Over.IsZero() {
				t.Errorf("there is something left: %+v", d.promise)
			}
		})
	}
}

// It has written to the lead, and its ticket is still in its hands: it hears that itself. When nothing comes of it the lead does, once.
func TestATicketThatIsNotHandedIn(t *testing.T) {
	for _, kind := range bothKinds {
		t.Run(kind, func(t *testing.T) {
			h := newHeardHouse(t)
			name := h.one(kind)
			h.takes(name, 7)
			h.takes(name, 12)
			h.turn("lead", name, "Take #7.\nwait 300ms\nsay 2", "lead")
			h.hear(name, 1, "Ticket #7 is still in your hands, and #12 comes after it.", HandIn(7), "say to lead what it is")
			if name != "bob" { // who is spoken with has read it and ended its turn by now
				h.r.TurnBegins(h.as(name))
				h.r.EndsTurn(h.as(name), "")
			}
			h.hear("lead", 1, name+": It has ended its turn once more, and ticket #7 is still not handed in, and #12 comes after it, although Agenity has told it that.")
			h.turn("lead", name, "What is missing?\nwait 300ms\nsay 2", "lead")
			h.hear(name, 1)
			h.hear("lead", 1)

			h.r.HandedIn(name, 7, false)
			h.begins(name, 12) // that is no end, and nobody hears of it
			h.hear("lead", 2, name+": It has ended its turn and wrote you nothing. Ticket #12 is not handed in.")
			h.r.HandedIn(name, 12, false)
			h.turn("lead", name, "And now?\nsay 2")
			h.hear("lead", 3, "Ticket #12 is handed in.")
			h.hear(name, 1)
		})
	}
}

// What a person has handed in on the board is not called missing.
func TestWhatTheBoardSaysIsHandedIn(t *testing.T) {
	h := newHeardHouse(t)
	name := h.one(bothKinds[0])
	h.takes(name, 7)
	h.mu.Lock()
	h.tickets = []TicketNow{{Number: 7, Title: "A faster page", Open: true, In: true}}
	h.mu.Unlock()
	h.turn("lead", name, "Take #7.", "lead")
	h.hear(name, 0)
	h.hear("lead", 0)
}

// Several tickets one after the other: the lead hears it when the last one is done, and not each time that the helper begins anew.
func TestBetweenTwoTicketsNobodyHears(t *testing.T) {
	for _, kind := range bothKinds {
		t.Run(kind, func(t *testing.T) {
			h := newHeardHouse(t)
			name := h.one(kind)
			for _, n := range []int{7, 12, 13} {
				h.takes(name, n)
			}
			h.sets(time.Hour, time.Hour) // the test is slower than the agent
			h.turn("lead", name, "Take #7.\nsay 2")
			for _, n := range []int{12, 13} {
				h.r.HandedIn(name, n-map[int]int{12: 5, 13: 1}[n], false)
				h.pages(name, n)
				if l, _ := h.r.LooksAt(h.as("lead"), name, false); !l.Hears {
					t.Errorf("the lead looks at %s, which begins with #%d, and is told %+v", name, n, l)
				}
				h.over(name, h.reads(name))
				h.settles(name)
			}
			h.r.HandedIn(name, 13, false)
			h.sets(soon, time.Hour)
			h.hear("lead", 1, name+": It has ended its turn and wrote you nothing. Ticket #13 is handed in.")
		})
	}
}

// Two that end together are one message. The lead is in a turn itself, and gets it there as any other one.
func TestTwoHelpersEndTogether(t *testing.T) {
	h := newHeardHouse(t)
	ann, bob := h.one(bothKinds[0]), h.one(bothKinds[1])
	h.sets(time.Hour, time.Hour)
	h.r.TurnBegins(h.as("lead"))
	h.turn("lead", ann, "Look around.")
	h.turn("lead", bob, "Look around.\nsay 2")
	h.sets(soon, time.Hour)
	h.hear("lead", 1, "- ann: It has ended", "- bob: It has ended")
}

// Who waits for its own helpers has not ended.
func TestWhoWaitsForItsOwnHelpers(t *testing.T) {
	h := newHeardHouse(t)
	ann, bob := h.one(bothKinds[0]), h.one(bothKinds[1])
	h.says("lead", ann, "Let bob look around.", true)
	id := h.says(ann, bob, "Look around.\nwait 1s\nsay 2", false)
	h.r.EndsTurn(h.as(ann), "I wait for bob.")
	h.over(bob, id)
	h.hear(ann, 1, "- bob: It has ended")
	h.hear("lead", 0)
	h.r.TurnBegins(h.as(ann))
	h.r.EndsTurn(h.as(ann), "Both of us are done.")
	h.hear("lead", 1, "- ann: It has ended", "Both of us are done.")
}

// What is no end of work, and what whoever gave it knows already.
func TestWhoHearsNothingOfAnEnd(t *testing.T) {
	for what, before := range map[string]func(h *heardHouse){
		"the lead has stopped it itself": func(h *heardHouse) {
			ok(h.t, h.r.StopNow(Doer{Actor: "lead"}, "ann", true))
		},
		"the lead has taken it away": func(h *heardHouse) {
			ok(h.t, h.r.RemoveNow(Doer{Actor: "lead"}, "ann", true))
		},
		"its account rests": func(h *heardHouse) {
			h.change("ann", func(d *desired) { d.rests = new(time.Now().Add(time.Hour)) })
			h.r.EndsTurn(h.as("ann"), "You've hit your limit.")
		},
		"a person talks with it": func(h *heardHouse) {
			h.says("operator", "ann", "Hello.", true)
			h.r.EndsTurn(h.as("ann"), "Hello.")
		},
		"it tries something": func(h *heardHouse) {
			h.r.mu.Lock()
			h.r.workHooks.Tries = func(name string) bool { return name == "ann" }
			h.r.mu.Unlock()
			h.r.EndsTurn(h.as("ann"), "I wait for the try.")
		},
		"the lead is gone": func(h *heardHouse) {
			ok(h.t, h.r.RemoveNow(Doer{Actor: "operator"}, "lead", true))
			h.r.EndsTurn(h.as("ann"), "Done.")
			time.Sleep(6 * soon)
			if d := h.wanted("ann"); !d.promise.Over.IsZero() {
				h.t.Errorf("it is looked at for ever: %+v", d.promise)
			}
		},
	} {
		t.Run(what, func(t *testing.T) {
			h := newHeardHouse(t)
			h.one(bothKinds[0])
			h.says("lead", "ann", "Look around.", true)
			before(h)
			h.hear("lead", 0)
		})
	}
}

// Somebody else has stopped it, its program has ended for good, or it does not begin: then nobody waits for it in vain.
func TestAHelperThatDoesNotGoOn(t *testing.T) {
	for what, c := range map[string]struct {
		does func(h *heardHouse)
		says string
	}{
		"a person has stopped it": {func(h *heardHouse) {
			ok(h.t, h.r.StopNow(Doer{Actor: "operator"}, "ann", true))
		}, "- ann: The person has stopped it."},
		"a person has taken it away": {func(h *heardHouse) {
			ok(h.t, h.r.RemoveNow(Doer{Actor: "operator"}, "ann", true))
		}, "- ann: The person has taken it away."},
		"it is given up": {func(h *heardHouse) {
			h.change("ann", func(d *desired) { d.state, d.lastError = stateFailed, "it ended three times" })
		}, "- ann: It does not run: it ended three times. It does not come back by itself."},
		"it has ended by itself": {func(h *heardHouse) {
			h.change("ann", func(d *desired) { d.stopped, d.state, d.lastError = true, stateStopped, endedByItself })
		}, "- ann: Its program has ended by itself. It does not come back by itself."},
		"it has asked the person": {func(h *heardHouse) {
			h.r.EndsTurn(h.as("ann"), "Which colour?")
			h.change("ann", func(d *desired) { d.asked = time.Now() })
		}, "- ann: It has asked the person something, and waits for the answer. You hear it when it has gone on and is done."},
	} {
		t.Run(what, func(t *testing.T) {
			h := newHeardHouse(t)
			h.one(bothKinds[0])
			h.says("lead", "ann", "Look around.", true)
			c.does(h)
			h.hear("lead", 1, c.says)
		})
	}
}

// After the answer of the person it goes on, and then the lead hears the end.
func TestTheEndAfterTheAnswerOfThePerson(t *testing.T) {
	h := newHeardHouse(t)
	h.one(bothKinds[0])
	h.turn("lead", "ann", "Look around.")
	h.change("ann", func(d *desired) { d.asked = time.Now() })
	h.hear("lead", 1, "waits for the answer")
	h.change("ann", func(d *desired) { d.asked = time.Time{} })
	h.r.TurnBegins(h.as("ann"))
	h.r.EndsTurn(h.as("ann"), "It is blue.")
	h.hear("lead", 2, "- ann: It has ended its turn and wrote you nothing.", "It is blue.")
}

// It was started and has nothing to do, or has begun nothing: whoever started it hears that, and later the end all the same.
func TestAHelperThatDoesNotBegin(t *testing.T) {
	h := newHeardHouse(t)
	h.sets(soon, 300*time.Millisecond)
	name := h.one(bothKinds[1])
	h.hear("lead", 1, "- bob: In 0 minutes it has not begun. It runs and has nothing to do")
	h.turn("lead", name, "Look around.\nsay 2")
	h.hear("lead", 2, "- bob: It has ended its turn and wrote you nothing.")
}

// Agenity ends between the end of a turn and the message: it comes once, whenever that is.
func TestAgenityEndsBeforeItIsTold(t *testing.T) {
	for _, when := range []string{"before anybody looks", "before the message goes out", "after it went out"} {
		t.Run(when, func(t *testing.T) {
			h := newHeardHouse(t)
			h.one(bothKinds[0])
			tried := make(chan struct{}, 100)
			if when == "before anybody looks" {
				h.sets(time.Hour, time.Hour)
				tried <- struct{}{}
			} else {
				h.mu.Lock()
				first := h.r
				h.onWay = func(r *Runtime, _ string, goes func() error) error {
					if r != first {
						return goes()
					}
					defer func() { tried <- struct{}{} }()
					if when == "after it went out" {
						_ = goes()
					}
					return errors.New("it is gone")
				}
				h.mu.Unlock()
			}
			h.turn("lead", "ann", "Look around.")
			<-tried
			h.again("killed")
			if when == "before anybody looks" { // the next Agenity tells it to go on, for the lead has no answer, and hears the end of that
				until(t, "ann goes on", func() bool { return !h.wanted("ann").work.Turn.IsZero() })
				h.r.EndsTurn(h.as("ann"), "I have looked around.")
			}
			h.hear("lead", 1, "- ann: It has ended its turn and wrote you nothing.")
			until(t, "nothing is left", func() bool { return h.wanted("lead").promise.News == nil })
			h.hear("lead", 1)
		})
	}
}

// With `--agents-come-back=false` the person starts them, and who gave work hears the same.
func TestWhoGaveWorkHearsWhereNobodyComesBack(t *testing.T) {
	h := newHeardHouse(t)
	h.one(bothKinds[0])
	h.stay = true
	h.again("stopped")
	for _, name := range []string{"lead", "ann"} {
		if _, err := h.r.Start(name); err != nil {
			t.Fatal(err)
		}
		h.listens(name)
	}
	h.turn("lead", "ann", "Look around.")
	h.hear("lead", 1, "- ann: It has ended its turn and wrote you nothing.", "I have looked around.")
}

// What the lead is to hear waits while that one cannot go on. When another one has its place by then, that one hears it.
func TestTheNewsWaitsForTheLead(t *testing.T) {
	h := newHeardHouse(t)
	h.one(bothKinds[0])
	h.change("lead", func(d *desired) { d.rests = new(time.Now().Add(time.Hour)) })
	h.turn("lead", "ann", "Look around.")
	until(t, "the news is there", func() bool { return h.wanted("lead").promise.News != nil })
	h.hear("lead", 0)
	h.change("lead", func(d *desired) { d.rests = nil })
	h.hear("lead", 1, "- ann: It has ended")

	h.says("lead", "ann", "Look around.", true)
	h.change("lead", func(d *desired) { d.inPlaceOf = []string{"the one before"} })
	h.change("ann", func(d *desired) { d.promise.Gave, d.promise.Hear = "the one before", []string{"the one before"} })
	h.r.EndsTurn(h.as("ann"), "I have looked around.")
	h.hear("lead", 2, "- ann: It has ended")
}

// Who looks finds something new when the other one begins or ends its turn, when its ticket moves, or when it has written to whoever looks.
func TestWhatIsNewToWhoLooks(t *testing.T) {
	h := newHeardHouse(t)
	h.one(bothKinds[0])
	lead := h.as("lead")
	h.sets(time.Hour, time.Hour)
	last := ""
	is := func(what string, other, hears bool) {
		t.Helper()
		l, known := h.r.LooksAt(lead, "ann", false)
		if !known || (l.Mark != last) != other || l.Hears != hears {
			t.Errorf("%s: %+v, and the mark was %q", what, l, last)
		}
		last = l.Mark
	}
	is("it was started, and begins nothing", true, true)
	h.says("lead", "ann", "Look around.", true)
	is("it works", true, true)
	is("it works on", false, true)
	h.says("ann", "lead", "I have begun.", false)
	is("it has written", true, true)
	h.takes("ann", 7)
	is("it has a ticket", true, true)
	h.r.HandedIn("ann", 7, false)
	is("the ticket is handed in", true, true)
	h.r.EndsTurn(h.as("ann"), "Done.")
	is("its turn is over", true, true)
	h.change("ann", func(d *desired) { d.promise = promise{} })
	is("it has nothing to do", false, false)
	itself := &desired{id: itselfID, spec: SpawnSpec{itself: true}}
	h.r.mu.Lock()
	h.r.desired[itselfID] = itself
	h.r.mu.Unlock()
	h.says("lead", "ann", "Look around.", true)
	if l, known := h.r.LooksAt(Caller{ID: itselfID}, "ann", true); !known || l.Hears || h.r.MayStopLooking(Caller{ID: itselfID}) || h.r.StopsLooking(Caller{ID: itselfID}, l.Turn) {
		t.Errorf("Agenity itself is told %+v", l)
	}
	h.r.mu.Lock()
	delete(h.r.desired, itselfID)
	h.r.mu.Unlock()
	if _, known := h.r.LooksAt(lead, "lead", false); known {
		t.Error("the lead looks at itself")
	}

	// Who was told that it hears the end does, although the other one has written to it in that turn.
	h.says("lead", "ann", "Look around.", true)
	h.says("ann", "lead", "I have begun.", false)
	if l, _ := h.r.LooksAt(lead, "ann", true); !l.Hears {
		t.Errorf("it is told %+v", l)
	}
	h.sets(soon, time.Hour)
	h.r.EndsTurn(h.as("ann"), "Done.")
	h.hear("lead", 1, "- ann: It has ended")
}

// The turn of one that looks again and again ends as with “Interrupt” on the page. It is no person who has done that.
func TestTheTurnOfWhoLooksAgainAndAgain(t *testing.T) {
	h := newHeardHouse(t)
	h.one(bothKinds[0])
	bob := h.one(bothKinds[1])
	o := h.open(bob)
	h.says("lead", bob, "Ask ann.\nsay 1\nstill", false)
	until(t, "it works", o.works)
	until(t, "Agenity knows it", func() bool { return !h.wanted(bob).work.Turn.IsZero() })
	l, _ := h.r.LooksAt(h.as(bob), "ann", false)
	if h.r.StopsLooking(h.as(bob), "another one") || !o.works() {
		t.Error("a turn is ended in which it did not look")
	}
	h.change(bob, func(d *desired) { d.about.Person = time.Now() })
	if h.r.StopsLooking(h.as(bob), l.Turn) || h.r.MayStopLooking(h.as(bob)) {
		t.Error("it is ended while a person talks with it")
	}
	h.change(bob, func(d *desired) { d.about.Person = time.Time{} })
	if !h.r.MayStopLooking(h.as(bob)) || !h.r.StopsLooking(h.as(bob), l.Turn) {
		t.Fatal("its turn goes on")
	}
	until(t, "its turn is over", func() bool { return !o.works() && h.wanted(bob).work.Turn.IsZero() })
	h.r.mu.Lock()
	talks := h.r.talksWithPersonLocked(h.r.wantedLocked(bob), time.Now())
	h.r.mu.Unlock()
	if talks {
		t.Error("that counts as a word of a person")
	}
	id := h.says(bob, "ann", "Look around.", true)
	if id == "" {
		t.Fatal("no message")
	}
	h.r.EndsTurn(h.as("ann"), "Done.")
	h.hear(bob, 1, "Agenity has ended your turn", "- ann: It has ended")
	if d := h.wanted(bob); d.promise.Ended {
		t.Errorf("the next news says it once more: %+v", d.promise)
	}
}
