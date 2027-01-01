package mcpserver

import (
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
)

// What GLM and Qwen wrote to each other in the first test with five makers.
func TestTwoAgentsDoNotThankEachOtherForEver(t *testing.T) {
	var talk smallTalk
	now := time.Date(2026, 12, 29, 22, 10, 0, 0, time.UTC)
	for _, one := range []struct {
		from, to, text string
		stops          bool
	}{
		{"qwen", "glm", "Hi glm, what's the interface of lengths.py? What functions does it expose and what do they do?", false},
		{"glm", "qwen", "`convert(value, from_unit, to_unit) -> float`, and it raises ValueError.", false},
		{"qwen", "glm", "Thanks!", false},
		{"glm", "qwen", "No problem! 😊", false},
		{"glm", "qwen", "Bye!", false}, // no answer to it, so nobody is kept busy
		{"qwen", "glm", "Appreciate it!", true},
		{"qwen", "glm", "👍", true},
		{"qwen", "kimi", "Thanks for the weights.py interface info!", false}, // another one
		{"qwen", "glm", "The rounding is wrong for miles.", true},            // the price: it has to say more
		{"qwen", "glm", "The rounding is wrong for miles: 1 mi must give 1609.344 m and it gives 1609.", false},
		{"glm", "qwen", "Done.", false}, // and so it begins again
		{"qwen", "glm", "Fine.", false},
		{"glm", "qwen", "ok", true},
	} {
		now = now.Add(5 * time.Second)
		if got := talk.stops(one.from, one.to, one.text, now, mostShort); got != one.stops {
			t.Errorf("%s to %s, %q: stopped is %v", one.from, one.to, one.text, got)
		}
	}
	if talk.stops("glm", "qwen", "ok", now.Add(time.Hour), mostShort) {
		t.Error("an hour later it is still small talk")
	}
	if talk.stops("", "qwen", "ok", now, mostShort) || talk.stops("", "qwen", "ok", now, mostShort) || talk.stops("", "qwen", "ok", now, mostShort) {
		t.Error("a person may write what they like")
	}
}

// A lead and Agenity itself used up the money of a day in twelve minutes: each had an answer to each
// answer, and all of them were whole sentences.
func TestTwoAgentsDoNotAnswerEachOtherForEver(t *testing.T) {
	var talk smallTalk
	now := time.Date(2026, 12, 31, 9, 33, 0, 0, time.UTC)
	sends := func(from, to string) bool {
		now = now.Add(10 * time.Second)
		return !talk.goesInCircles(from, to, now, asShipped)
	}
	for n := 1; n <= 9; n++ { // what Agenity answers does not come by here
		if got := sends("lead", runtime.Itself); got != (n <= mostToItself) {
			t.Errorf("message %d of the lead to Agenity itself: sent is %v", n, got)
		}
	}
	if !sends("other-lead", runtime.Itself) || !sends("lead", "helper") {
		t.Error("who has not written yet is not heard")
	}
	if now = now.Add(shortForgets); !sends("lead", runtime.Itself) {
		t.Error("after a pause the lead is not heard")
	}
	from, to := "ann", "bob"
	for n := 1; n <= mostToAndFro; n++ {
		if !sends(from, to) {
			t.Errorf("message %d between two agents is not sent", n)
		}
		from, to = to, from
	}
	for range 3 { // and so the other one has nothing to answer
		if sends(from, to) {
			t.Error("two agents answer each other without end")
		}
	}
	for range 3 * mostToAndFro { // whoever writes several in a row waits for no answer
		if !sends("eve", "bob") {
			t.Fatal("a lead that gives out much work is stopped")
		}
	}
	for range 3 * mostToAndFro {
		if !sends("", "bob") {
			t.Fatal("a person may write what they like")
		}
	}
}
