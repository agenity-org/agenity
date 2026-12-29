package mcpserver

import (
	"testing"
	"time"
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
		if got := talk.stops(one.from, one.to, one.text, now); got != one.stops {
			t.Errorf("%s to %s, %q: stopped is %v", one.from, one.to, one.text, got)
		}
	}
	if talk.stops("glm", "qwen", "ok", now.Add(time.Hour)) {
		t.Error("an hour later it is still small talk")
	}
	if talk.stops("", "qwen", "ok", now) || talk.stops("", "qwen", "ok", now) || talk.stops("", "qwen", "ok", now) {
		t.Error("a person may write what they like")
	}
}
