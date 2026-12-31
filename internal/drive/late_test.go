package drive

import (
	"encoding/json"
	"strings"
	"testing"
)

// Two messages were put into a turn that is stopped. The first one was not read, so it has a turn of its own at once. Only then comes
// the answer that the second one went in. It went into the turn that is over, so the words of the new one say nothing about it.
func TestALateAnswerBelongsToTheTurnThatIsOver(t *testing.T) {
	for _, c := range []struct {
		name, runs string // the turn that runs when the answer comes
		answer     string
		told       bool // again, with the line that it may be known
		joins      bool
	}{
		{"another turn runs", "m2", `{"outcome":"injected"}`, true, false},
		{"another turn runs, and it did not go in", "m2", `{"outcome":"none"}`, false, false},
		{"no turn runs", "", `{"outcome":"injected"}`, true, false},
		{"its own turn still runs, and ends soon", "m1", `{"outcome":"none"}`, false, true},
	} {
		talk := &talk{}
		if c.runs != "" {
			talk.st.Turn = &turn{Message: Message{ID: c.runs}}
		}
		talk.st.Queue = []waiting{{Message: Message{ID: "m3", Text: "three"}, Joins: true, Into: "m1"}}
		talk.joined("m3", message{Result: json.RawMessage(c.answer)})
		if on := talk.st.Turn; on != nil && len(on.Joined) > 0 {
			t.Errorf("%s: it counts as a part of the turn %s", c.name, on.ID)
		}
		if len(talk.st.Queue) != 1 {
			t.Errorf("%s: it is lost, nobody will be told", c.name)
			continue
		}
		if w := talk.st.Queue[0]; strings.HasPrefix(w.Text, maybeKnown) != c.told || w.Joins != c.joins {
			t.Errorf("%s: it waits as %+v", c.name, w)
		}
	}
}

// Agenity or the carrier was away when the turn ended, and asks again what became of a message that was put into it.
func TestItAsksAgainWhatBecameOfAMessage(t *testing.T) {
	talk := &talk{tolds: map[string]*sent{}}
	talk.st.Stage, talk.st.Session, talk.st.Run = stageOpen, "ses", "run"
	talk.st.Queue = []waiting{{Message: Message{ID: "m3", Text: "three"}, Joins: true, Into: "m1"}}
	talk.tellsAgain()
	if w := talk.st.Queue[0]; !w.Joins || w.Into != "m1" || talk.tolds["steer:m3"] == nil {
		t.Errorf("it waits as %+v, and the program is asked for %v", w, talk.tolds)
	}
}
