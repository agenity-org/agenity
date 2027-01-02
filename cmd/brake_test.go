package cmd

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

const brakeRepo = "https://git.example.org/ann/reader"

type brakeBench struct {
	*testing.T
	rt   *runtime.Runtime
	desk brakeDesk
	told []string // agent: text
	went []string // what was let go on
	err  error    // what comes of that
}

func newBrakeBench(t *testing.T) *brakeBench {
	rt, err := runtime.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	b := &brakeBench{T: t, rt: rt}
	b.desk = brakeDesk{rt, func(agent, text string) error {
		b.told = append(b.told, agent+": "+text)
		return nil
	}}
	rt.WhenSaid("brake", b.desk.said(func(_ context.Context, repo, of, by string, person bool, why, to string) error {
		b.went = append(b.went, fmt.Sprint(repo, " ", of, " ", by, " ", person, " ", why, to))
		return b.err
	}))
	return b
}

func (b *brakeBench) open() []foryou.Item { return b.rt.ForYou().All(foryou.Item.Open) }

// says answers the only thing that lies there.
func (b *brakeBench) says(choice, words string) {
	b.Helper()
	all := b.open()
	if len(all) != 1 {
		b.Fatalf("%d things lie there and not one", len(all))
	}
	reply, err := all[0].Reply(foryou.Given{Choices: []string{choice}, Text: words, Shown: all[0].Sign()})
	if err != nil {
		b.Fatal(err)
	}
	is, _ := b.rt.ForYou().Says(all[0].ID, reply, all[0].At)
	if err := b.rt.FollowsFrom(b.Context(), is); err != nil {
		b.Fatal(err)
	}
}

func (b *brakeBench) in(text string, all ...string) {
	b.Helper()
	for _, one := range all {
		if !strings.Contains(text, one) {
			b.Errorf("%q is not in\n%s", one, text)
		}
	}
}

func halted(reds int) delivery.Halted {
	is := delivery.Halted{Repo: brakeRepo, Of: "7", Ticket: 7, Agent: "ben", Reds: reds, Person: true, Went: []delivery.Word{{By: "lead", Why: "the library is another one"}}}
	for n := range 3 {
		is.First = append(is.First, delivery.RedRound{Agent: "ben", Branch: "feat/x", Commit: "abc", Step: "check", First: fmt.Sprint("error ", n)})
	}
	return is
}

func TestATicketThatGoesRoundInCirclesLiesBeforeThePerson(t *testing.T) {
	b := newBrakeBench(t)
	b.desk.Stops(halted(5))
	b.desk.Stops(halted(5)) // after a crash
	all := b.open()
	if len(all) != 1 || all[0].Kind != foryou.Approval || all[0].Ticket != 7 || all[0].Repo != brakeRepo || !slices.Equal(all[0].Choices, []string{goOnWithIt, cutItSmall, stopTheWork}) {
		t.Fatalf("%+v", all)
	}
	b.in(all[0].Title+all[0].Text+fmt.Sprint(all[0].Facts), "Ticket #7 goes round in circles", "5 checks in a row were red", "Round 3", "check: error 0", "Round 5", "lead: the library is another one")
	b.says(goOnWithIt, "I have looked at it")
	if want := brakeRepo + " 7 the person true I have looked at it"; !slices.Equal(b.went, []string{want}) {
		t.Errorf("%q", b.went)
	}
	b.desk.Stops(halted(7)) // two more, and it is a new question
	b.says(cutItSmall, "")
	b.desk.Stops(halted(9))
	b.says(stopTheWork, "not worth it")
	if len(b.told) != 2 || len(b.went) != 1 {
		t.Fatalf("%q, %q", b.told, b.went)
	}
	b.in(b.told[0], "ben: The person wants ticket #7 cut smaller")
	b.in(b.told[1], "ben: The person wants no more work at ticket #7", "They say: not worth it")
	b.desk.Stops(halted(11))
	b.desk.Goes(brakeRepo, "7", "Its checks are green.")
	if len(b.open()) != 0 {
		t.Error("it still lies there")
	}
}

// A place where nothing new begins lies before the person, who can let it go on.
func TestAPlaceWhereNothingNewBeginsLiesBeforeThePerson(t *testing.T) {
	b := newBrakeBench(t)
	var opened []string
	b.rt.WhenSaid("anew", b.desk.saidOfPlace(func(repo, place, why string) error {
		opened = append(opened, repo+" "+place+": "+why)
		return b.err
	}))
	is := delivery.Shut{Repo: brakeRepo, Place: "internal/door", Anew: 9, Share: 48, By: []int{2, 3}, Lead: "lead"}
	b.desk.Shuts(is)
	b.desk.Shuts(is) // after a crash
	all := b.open()
	if len(all) != 1 || all[0].Kind != foryou.Approval || all[0].Ticket != 9 || all[0].Repo != brakeRepo || !slices.Equal(all[0].Choices, []string{beginThere, anewFirst}) {
		t.Fatalf("%+v", all)
	}
	b.in(all[0].Title+all[0].Text+fmt.Sprint(all[0].Facts), "Nothing new begins at internal/door", "48 of 100 tokens", "Ticket #9 builds it anew", "#2, #3")
	b.says(beginThere, "I know why")
	if !slices.Equal(opened, []string{brakeRepo + " internal/door: the person lets it go on (“I know why”)"}) || len(b.told) != 0 {
		t.Fatalf("%q, %q", opened, b.told)
	}
	shuts := func() { // once more, with another ticket
		is.Anew++
		b.desk.Shuts(is)
	}
	shuts()
	b.says(anewFirst, "")
	shuts()
	b.says(anewFirst, "and without the old lock")
	if len(opened) != 1 || len(b.told) != 1 {
		t.Fatalf("%q, %q", opened, b.told)
	}
	b.in(b.told[0], "lead: The person wants internal/door built anew", "ticket #11: and without the old lock")
	shuts()
	b.err = delivery.ErrOpen // it was proven a moment before
	b.says(beginThere, "")
	shuts()
	b.desk.Opens(brakeRepo, "internal/door", "Ticket #9 is proven.")
	if len(b.open()) != 0 {
		t.Error("it still lies there")
	}
}

func costs(used int64, who string) ledger.Costly {
	return ledger.Costly{Number: 9, Points: 3, Who: "ben", Used: used, Usual: 1_000_000, Repairing: 1_200_000, Again: 850_400, Steps: []ledger.Dear{{To: who}}}
}

func TestATicketThatUsesFarMoreThanUsual(t *testing.T) {
	b := newBrakeBench(t)
	b.desk.costly(brakeRepo, costs(3_100_000, ledger.ToLead))
	if len(b.told) != 1 || len(b.open()) != 0 {
		t.Fatalf("%q, %+v", b.told, b.open())
	}
	b.in(b.told[0], "ben: Ticket #9 has used 3.1 million tokens, 3.1 times as many as a proven ticket of 3 points", "(1 million)", "1.2 million of that", "850 thousand were read again", "Nothing was stopped", "Cut it smaller", "another agent", "Let it go on")
	b.desk.costly(brakeRepo, costs(5_000_000, ledger.ToPerson))
	if len(b.told) != 1 {
		t.Errorf("the lead hears it twice: %q", b.told)
	}
	b.in(b.open()[0].Title+b.open()[0].Text, "Ticket #9 uses far more than usual", "5 million tokens, 5 times", "It goes on.")
	if b.open()[0].Kind != foryou.News {
		t.Errorf("somebody has to answer it: %+v", b.open()[0])
	}
}

// Where the person is not asked they read what becomes of a ticket that goes round in circles, once.
func TestATicketThatGoesRoundInCirclesIsNews(t *testing.T) {
	b := newBrakeBench(t)
	is := halted(5)
	is.Unasked, is.Lead, is.Since = true, "lead", time.Now()
	b.desk.Stops(is)
	b.desk.Stops(is)
	is.Lead, is.Aside, is.Since = "", true, is.Since.Add(time.Hour)
	b.desk.Stops(is)
	all := b.open()
	if len(all) != 2 || all[0].Kind != foryou.News || all[1].Kind != foryou.News || all[0].Ticket != 7 {
		t.Fatalf("%+v", all)
	}
	b.in(all[0].Text, "lead decides: cut it smaller")
	b.in(all[1].Text, "Nobody leads ben, so it was put aside", "Move it on the Board")
}

func TestAnAnswerThatCannotBeDone(t *testing.T) {
	b := newBrakeBench(t)
	b.desk.Stops(halted(5))
	b.err = errors.New("the disk is full")
	is := b.open()[0]
	reply, err := is.Reply(foryou.Given{Choices: []string{goOnWithIt}, Shown: is.Sign()})
	if err != nil {
		t.Fatal(err)
	}
	is, _ = b.rt.ForYou().Says(is.ID, reply, is.At)
	if err := b.rt.FollowsFrom(t.Context(), is); !errors.Is(err, b.err) {
		t.Errorf("%v", err)
	}
}
