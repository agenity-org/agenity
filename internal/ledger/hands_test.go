package ledger

import (
	"reflect"
	"testing"
	"time"
)

// How long boxes worked for an agent stands with it at the ticket. It is no work on the ticket for anybody who counts points, dates or
// scores, and whoever only had a command run there has built nothing.
func TestWhatBoxesWorkedForAnAgent(t *testing.T) {
	ben, eva := By{Agent: "ben", ID: "1", Model: "m"}, By{Agent: "eva", ID: "2"}
	by := func(e Event, who By) Event { e.By = who; return e }
	work := []Event{
		event("c", 7, TicketCreated, noon, Data{}), event("s", 7, TicketSized, noon, Data{Points: 3}),
		by(event("w", 7, WorkStarted, noon.Add(time.Hour), Data{}), ben), by(event("b", 7, WorkSubmitted, noon.Add(2*time.Hour), Data{}), ben),
	}
	boxes := []Event{
		by(event("x1", 7, BoxUsed, noon.Add(90*time.Minute), Data{Tries: 2, Seconds: 100}), By{Agent: "ben", ID: "1"}),
		by(event("x2", 7, BoxUsed, noon.Add(100*time.Minute), Data{Tries: 1, Seconds: 20}), By{Agent: "ben", ID: "1", Role: "architect"}),
		by(event("x3", 7, BoxUsed, noon.Add(3*time.Hour), Data{Tries: 1, Seconds: 5}), eva),
		by(event("x4", 8, BoxUsed, noon.Add(3*time.Hour), Data{Tries: 9, Seconds: 9}), ben),
		by(event("x5", 0, BoxUsed, noon.Add(3*time.Hour), Data{Tries: 9, Seconds: 9}), ben),
	}
	for _, e := range boxes {
		if err := Check(e); err != nil {
			t.Errorf("%s: %v", e.ID, err)
		}
	}
	all := append(append([]Event{}, work...), boxes...)
	hands := Hands(all, 7)
	if len(hands) != 2 || hands[0].Agent != "ben" || hands[0].Tries != 3 || hands[0].Seconds != 120 || !hands[0].Built || hands[0].Role != "architect" || hands[1].Role != "" || hands[1].Agent != "eva" || hands[1].Tries != 1 || hands[1].Seconds != 5 || hands[1].Built {
		t.Errorf("at the ticket stand %+v", hands)
	}
	until := noon.Add(5 * time.Hour)
	with, without := Fold(all, until), Fold(work, until)
	if with.Events != 9 || without.Events != 4 { // so many are in the log
		t.Errorf("it has read %d and %d events", with.Events, without.Events)
	}
	if with.Events = without.Events; !reflect.DeepEqual(with, without) {
		t.Errorf("the state of the project is another one:\n%+v\n%+v", with, without)
	}
}
