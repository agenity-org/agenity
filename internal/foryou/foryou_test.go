package foryou

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
	"time"
)

var noon = time.Date(2026, 12, 31, 12, 0, 0, 0, time.FixedZone("", 4*3600))

func asks(id, team, text string, at time.Time) Item {
	return Item{ID: id, Team: team, By: "a", From: "ann", Text: text, At: at}
}

func TestTheSameQuestionIsThereOnce(t *testing.T) {
	const first = "Which colour should the header have?"
	for _, one := range []struct {
		text string
		same bool
	}{
		{"what colour shall the header have", true},
		{"The header: which colours?", true},
		{"Which colour should the footer have?", false},
		{"Which colour should the header not have?", false},
		{"When should the header have the colour?", false},
	} {
		l := In(t.TempDir(), nil)
		l.Ask(asks("1", "shop", first, noon))
		got, was := l.Ask(asks("2", "shop", one.text, noon.Add(time.Minute)))
		if (was == Same) != one.same || one.same && (got.ID != "1" || got.Times != 2) || len(l.Waiting(Question)) != map[bool]int{true: 1, false: 2}[one.same] {
			t.Errorf("%q: %v %+v", one.text, was, got)
		}
		if _, was := l.Ask(asks("3", "blog", first, noon)); was != New {
			t.Errorf("another project may ask it too: %v", was)
		}
	}
}

func TestAnAnswerCountsForTheSameQuestion(t *testing.T) {
	const text = "Shall it go online now?"
	ask := func(l *List, id string, at time.Time) (Item, Was) { return l.Ask(asks(id, "shop", text, at)) }

	l := In(t.TempDir(), nil)
	ask(l, "1", noon)
	if _, first := l.End("1", Answered, "Yes", noon.Add(time.Minute)); !first {
		t.Error("the first answer does not count")
	}
	if is, first := l.End("1", Answered, "No", noon.Add(time.Minute)); first || is.Said != "Yes" {
		t.Errorf("a second one counts: %+v", is)
	}
	if is, was := ask(l, "2", noon.Add(30*time.Minute)); was != Known || is.Said != "Yes" {
		t.Errorf("asked once more in the same hour: %v %+v", was, is)
	}
	if _, was := ask(l, "3", noon.Add(3*time.Hour)); was != New {
		t.Errorf("asked once more in the afternoon: %v", was)
	}

	// What they wrote in the chat was about something else. Then the question has waited all the time, and
	// calls them once more.
	l = In(t.TempDir(), nil)
	ask(l, "1", noon)
	l.End("1", InTheChat, "And the prices?", noon.Add(time.Minute))
	again := noon.Add(5 * time.Minute)
	if is, was := ask(l, "2", again); was != New || !is.At.Equal(noon) || !is.Asked.Equal(again) || is.Times != 2 {
		t.Errorf("asked once more: %v %+v", was, is)
	}
	if open := l.Waiting(Question); len(open) != 1 || open[0].ID != "2" {
		t.Errorf("open: %+v", open)
	}

	l.End("2", Answered, "Yes", again)
	l.Again("2") // it did not get to the agent
	if open := l.Waiting(Question); len(open) != 1 || open[0].Said != "" {
		t.Errorf("open: %+v", open)
	}
}

func TestItIsKept(t *testing.T) {
	dir := t.TempDir()
	book := aBook(t)
	l := In(dir, book)
	l.Ask(asks("1", "shop", "Which bank?", noon))
	l.Add(Item{ID: "2", Kind: Decision, Team: "shop", Text: "Prices with tax", At: noon})
	l.Belongs("3", "1")
	l.Went("a", Step{Text: "Draws the page", At: noon})
	l.Visits("", "shop", noon)
	l.Renamed("shop", "bakery")
	l = In(dir, book) // after a restart
	if open := l.Waiting(Question); len(open) != 1 || open[0].Text != "Which bank?" || open[0].Team != "bakery" || l.To("3") != "1" || l.LastStep("a").Text != "Draws the page" {
		t.Errorf("after a restart: %+v, %q, %+v", open, l.To("3"), l.LastStep("a"))
	}
	if before := l.Visits("", "bakery", noon.Add(time.Hour)); !before.Equal(noon) {
		t.Errorf("the visit before: %s", before)
	}

	// What is over goes after a month, and never what waits.
	for i := range most + 50 {
		l.Add(Item{ID: fmt.Sprint("d", i), Kind: Finished, Team: "shop", At: noon.Add(time.Minute)})
	}
	if _, there := l.One("1"); !there || len(l.All(func(Item) bool { return true })) > most {
		t.Error("the open question is gone, or the list has no end")
	}
	l.Add(Item{ID: "new", Kind: Finished, At: noon.Add(40 * 24 * time.Hour)})
	if all := l.All(func(Item) bool { return true }); len(all) != 2 {
		t.Errorf("after a month: %d", len(all))
	}
}

func TestWhatIsNewStaysSoDuringAVisit(t *testing.T) {
	l := In(t.TempDir(), nil)
	if before := l.Visits("", "shop", noon); !before.IsZero() {
		t.Errorf("the first visit: %s", before)
	}
	evening := noon.Add(6 * time.Hour)
	for _, minutes := range []int{0, 1, 20, 45, 70} { // the page is open all the time
		if before := l.Visits("", "shop", evening.Add(time.Duration(minutes)*time.Minute)); !before.Equal(noon) {
			t.Errorf("after %d minutes: %s", minutes, before)
		}
	}
	if before := l.Visits("", "shop", evening.Add(5*time.Hour)); !before.Equal(evening.Add(70 * time.Minute)) {
		t.Errorf("the next one: %s", before)
	}
}

func TestHowLongThePersonWasNeeded(t *testing.T) {
	l := In(t.TempDir(), nil)
	l.Ask(asks("1", "shop", "Which bank?", noon.Add(-24*time.Hour))) // yesterday at noon
	l.End("1", Answered, "Mine", noon.Add(-9*time.Hour))             // today at three
	l.Ask(asks("2", "shop", "Until when?", noon.Add(-2*time.Hour)))
	l.Ask(asks("3", "blog", "Which name?", noon.Add(-time.Hour)))
	shop := "shop"
	for _, one := range []struct {
		team *string
		want string
	}{
		{&shop, "[{2026-12-29 0 0} {2026-12-30 1 12} {2026-12-31 1 5}]"},
		{nil, "[{2026-12-29 0 0} {2026-12-30 1 12} {2026-12-31 2 5}]"}, // the last two waited side by side
	} {
		if got := fmt.Sprint(l.Days(func(i Item) bool { return one.team == nil || i.Team == *one.team }, noon, 3)); got != one.want {
			t.Errorf("%s, want %s", got, one.want)
		}
	}
}

// Whatever is asked and answered when, no day has more hours than went by, and they are those in which something waited.
func TestNoDayWaitsLongerThanItIs(t *testing.T) {
	for seed := range uint64(40) {
		l, r := In(t.TempDir(), nil), rand.New(rand.NewPCG(seed, 1))
		waited := map[string]map[int]bool{} // of each day the minutes, one by one
		for n := range 12 {
			from := noon.Add(-time.Duration(r.IntN(4*24*60)) * time.Minute)
			until := from.Add(time.Duration(r.IntN(40*60)) * time.Minute)
			l.Ask(asks(fmt.Sprint(n), "shop", fmt.Sprint("Which one, ", n, "?"), from))
			if until.Before(noon) {
				l.End(fmt.Sprint(n), Answered, "This", until)
			} else {
				until = noon
			}
			for at := from; at.Before(until); at = at.Add(time.Minute) {
				day := at.Format(time.DateOnly)
				if waited[day] == nil {
					waited[day] = map[int]bool{}
				}
				waited[day][at.Hour()*60+at.Minute()] = true
			}
		}
		for _, d := range l.Days(func(Item) bool { return true }, noon, 5) {
			if want := float64(len(waited[d.Day])) / 60; math.Abs(d.Hours-want) > 0.001 {
				t.Errorf("seed %d, %s: %.2f hours, and something waited %.2f", seed, d.Day, d.Hours, want)
			}
		}
	}
}

func TestTheKinds(t *testing.T) {
	for word, want := range map[string]Kind{"question": Question, " Question ": Question, "stuck": Question, "failure": Problem, "accomplishment": Finished, "progress": Progress, "": "", "urgent": "", "note": ""} {
		if got, ok := KindOf(word); got != want || ok != (want != "") {
			t.Errorf("%q: %q %v", word, got, ok)
		}
	}
}
