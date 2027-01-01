package ledger

import (
	"reflect"
	"testing"
	"time"
)

// What a ticket on its way has behind it: the last word of the checks, and nothing from before it came back.
func TestWhatATicketHasPassed(t *testing.T) {
	at := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	var log []Event
	happens := func(ticket int, kind Kind, data Data) {
		at = at.Add(time.Minute)
		log = append(log, Event{ID: NewID(), Project: "p", Ticket: ticket, At: at, Learned: at, Kind: kind, Data: data})
	}
	for n := 1; n <= 5; n++ {
		happens(n, TicketCreated, Data{})
	}
	for n := 2; n <= 5; n++ {
		happens(n, WorkStarted, Data{})
	}
	happens(2, RoundRed, Data{How: "tests"})
	happens(3, RoundRed, Data{How: "tests"})
	happens(3, RoundGreen, Data{})
	happens(3, WorkSubmitted, Data{Pull: 7})
	happens(3, ReviewPassed, Data{Pull: 7})
	happens(3, WorkBuilt, Data{Pull: 7})
	happens(0, DeployDone, Data{Tickets: []int{3}})
	happens(4, RoundGreen, Data{})
	happens(4, WorkSubmitted, Data{Pull: 8})
	happens(4, ReviewReturned, Data{Pull: 8})
	is := Fold(log, at)
	var tickets []Ticket
	for n := 1; n <= 5; n++ {
		tickets = append(tickets, is.Tickets[n])
	}
	want := map[int][]string{2: {Failing}, 3: {Checked, Read, Merged, RolledOut}}
	if is := Passed(log, tickets); !reflect.DeepEqual(is, want) {
		t.Errorf("they have passed %v, and not %v", is, want)
	}
	if is := Passed(log, tickets[:1]); is != nil {
		t.Errorf("nobody has begun, and %v is passed", is)
	}
}
