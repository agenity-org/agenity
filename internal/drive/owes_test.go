package drive

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

// atPoint is a conversation that stands at some point, without a carrier.
func atPoint(on *turn, all ...owed) *talk {
	t := &talk{tolds: map[string]*sent{}, told: map[string]bool{}}
	t.st = state{Stage: stageOpen, Session: "ses", Run: "run", Can: Abilities{Steer: true, Replay: true, Resume: true}, Turn: on, Owes: all}
	return t
}

func one(id, stands string) owed {
	return owed{Message: Message{ID: id, Person: "writer of " + id, Text: "message " + id}, Stands: stands}
}

// A message leaves the list only when the log says why, whatever ends: the turn, the program, or what it was put into.
func TestAMessageIsHandedOn(t *testing.T) {
	busy := message{Error: &wireError{Code: -32603, Message: "Internal error: Session already has an active ACP prompt: ses"}}
	read := func(o owed) owed { o.Since, o.Ended = true, true; return o }
	words := func(o owed) owed { o.Since, o.At = true, "said1"; return o }
	for name, c := range map[string]struct {
		talk *talk
		does func(*talk)
		want string // how the messages stand then, * for one that is given once more
		log  string // the kinds of the events
		told string // what the program is told
	}{
		"the turn ends by itself, and it was read": {atPoint(&turn{ID: "m1", Took: true}, one("m1", began), read(one("m2", inTurn))),
			func(t *talk) { t.endTurn(Done) }, "", "read turn.ended", ""},
		"the turn ends by itself, and nothing came since": {atPoint(&turn{ID: "m1", Took: true}, one("m1", began), one("m2", inTurn), one("m3", waits)),
			func(t *talk) { t.endTurn(Done); t.givesNext() }, "m2*=began m3=", "turn.ended turn.began", "turn:m2"},
		"the turn ends by itself, and one answer came since: it can have been on its way before the message": {atPoint(&turn{ID: "m1", Took: true}, one("m1", began), words(one("m2", inTurn))),
			func(t *talk) { t.endTurn(Done) }, "m2*=", "turn.ended", ""},
		"the turn ends by itself, and a second answer came since": {atPoint(&turn{ID: "m1", Took: true}, one("m1", began), words(one("m2", inTurn))),
			func(t *talk) { t.writes(true, "said2", true); t.endTurn(Done) }, "", "read turn.ended", ""},
		"it is stopped": {atPoint(&turn{ID: "m1", Took: true}, one("m1", began), read(one("m2", inTurn))),
			func(t *talk) { t.endTurn(Cancelled) }, "m2*=", "turn.ended", ""},
		"somebody stops it, and it had ended by itself": {atPoint(&turn{ID: "m1", Took: true, Off: true}, one("m1", began), read(one("m2", inTurn))),
			func(t *talk) { t.endTurn(Done) }, "", "read turn.ended", ""},
		"no turn begins while an offer has no answer": {atPoint(nil, one("m2", waits), one("m3", isOffered)),
			func(t *talk) { t.givesNext() }, "m2= m3=offered", "", ""},
		"it went into a turn that the program began by itself": {atPoint(nil, one("m3", isOffered)),
			func(t *talk) { t.joined("m3", message{Result: json.RawMessage(`{"outcome":"injected"}`)}) }, "m3=in", "turn.began turn.joined", ""},
		"no turn runs for it": {atPoint(nil, one("m3", isOffered)),
			func(t *talk) {
				t.joined("m3", message{Result: json.RawMessage(`{"outcome":"promptRequired"}`)})
				t.givesNext()
			}, "m3=began", "turn.began", "turn:m3"},
		"the model is silent, so nobody could say whether its answer is one to the message": {atPoint(&turn{ID: "m1", Took: true}, one("m1", began), one("m3", waits)),
			func(t *talk) { t.givesNext() }, "m1=began m3=", "", ""},
		"it speaks": {atPoint(&turn{ID: "m1", Took: true}, one("m1", began), one("m3", waits)),
			func(t *talk) { t.writes(true, "said1", true); t.givesNext() }, "m1=began m3=offered", "", "steer:m3"},
		"it calls a tool": {atPoint(&turn{ID: "m1", Took: true}, one("m1", began), one("m3", waits)),
			func(t *talk) { t.hasCalled(true, false); t.givesNext() }, "m1=began m3=offered", "", "steer:m3"},
		"the last call has ended, and it is silent again": {atPoint(&turn{ID: "m1", Took: true, Says: true}, one("m1", began), one("m3", waits)),
			func(t *talk) { t.hasCalled(false, true); t.givesNext() }, "m1=began m3=", "", ""},
		"the end of the turn is on its way": {atPoint(&turn{ID: "m1", Took: true}, one("m1", began), one("m3", isOffered)),
			func(t *talk) {
				t.joined("m3", message{Result: json.RawMessage(`{"outcome":"promptRequired"}`)})
				t.givesNext()
			}, "m1=began m3=", "", ""},
		"the program is in a turn of its own": {atPoint(&turn{ID: "m1", Took: true}, one("m1", began)),
			func(t *talk) { t.turnOver("m1", busy) }, "m1=began", "", ""},
		"and that is over": {atPoint(&turn{ID: "m1", Took: true, Busy: true}, one("m1", began), read(one("m2", inTurn))),
			func(t *talk) { t.isFree() }, "m1=began m2*=", "", "turn:m1#2"},
		"Agenity comes back, and asks what became of an offer": {atPoint(&turn{ID: "m1", Took: true}, one("m1", began), one("m3", isOffered)),
			func(t *talk) { t.tellsAgain() }, "m1=began m3=offered", "", "turn:m1 steer:m3"},
		"the program dies, and has all": {atPoint(&turn{ID: "m1", Took: true}, one("m1", began), one("m2", inTurn), one("m3", isOffered)),
			func(t *talk) {
				t.afterCut(&replay{users: []string{"message m1", "message m2", "message m3"}, answered: 3})
			}, "", "read turn.joined read turn.ended", ""},
		"the program dies, and has read none": {atPoint(&turn{ID: "m1", Took: true}, one("m1", began), one("m2", inTurn), one("m3", isOffered)),
			func(t *talk) { t.afterCut(&replay{}) }, "m1=began m2*= m3*=", "", "turn:m1"},
		"somebody stops a turn that the program began by itself": {atPoint(&turn{ID: "own:1", Own: true}, read(one("m2", inTurn)), one("m3", waits)),
			func(t *talk) { t.cancels(); t.givesNext(); t.writes(true, "said9", true) }, "m2*= m3=", "", ""},
		"somebody has stopped it, and the program that died never kept it": {atPoint(&turn{ID: "m1", Took: true, Off: true}, one("m1", began)),
			func(t *talk) { t.afterCut(&replay{}) }, "m1=began", "", "turn:m1"},
		"somebody has stopped it, and the program that died has it": {atPoint(&turn{ID: "m1", Took: true, Off: true}, one("m1", began)),
			func(t *talk) { t.afterCut(&replay{users: []string{"message m1"}}) }, "", "turn.ended", ""},
		"it dies of it": {atPoint(&turn{ID: "m1", Took: true, Tries: 2}, one("m1", began), one("m2", waits)),
			func(t *talk) { t.afterCut(&replay{}) }, "m2=", "not.taken turn.ended", ""},
		"it cannot say it again, and has not said a word since": {atPoint(&turn{ID: "m1", Took: true}, one("m1", began)),
			func(t *talk) { t.st.How = "resume"; t.afterCut(nil) }, "m1*=began", "", "turn:m1"},
		"it cannot say it again, and was at work": {atPoint(&turn{ID: "m1", Took: true, Shown: true}, one("m1", began)),
			func(t *talk) { t.st.How = "resume"; t.afterCut(nil) }, "", "turn.ended", ""},
		"the conversation that came along ends before it, and it was at work": {atPoint(&turn{ID: "m1", Took: true, Shown: true}, one("m1", began), one("m2", waits)),
			func(t *talk) { t.afterCut(&replay{}) }, "m2=", "turn.ended", ""},
		"it has forgotten the conversation": {atPoint(&turn{ID: "m1", Took: true, Shown: true}, one("m1", began), one("m2", inTurn)),
			func(t *talk) { t.st.How = "new"; t.afterCut(nil) }, "m2=", "turn.ended", ""},
	} {
		c.does(c.talk)
		var stands, log, told []string
		for _, o := range c.talk.st.Owes {
			s := o.ID
			if strings.HasPrefix(o.given(), maybeKnown) {
				s += "*"
			}
			stands = append(stands, s+"="+o.Stands)
		}
		for _, e := range c.talk.events {
			log = append(log, e.Kind)
			if e.Kind != TurnBegan && e.Kind != SteeredNow {
				continue
			}
			if is := (ToldData{}); json.Unmarshal(e.Data, &is) != nil || strings.HasPrefix(e.About, "m") && is.Person != "writer of "+e.About {
				t.Errorf("%s: %s of %s does not name its writer: %s", name, e.Kind, e.About, e.Data)
			}
		}
		for id := range c.talk.tolds {
			if strings.HasPrefix(id, "cancel:") {
				continue
			}
			told = append(told, id)
		}
		slices.Sort(told)
		slices.Reverse(told)
		if got := strings.Join(stands, " "); got != c.want {
			t.Errorf("%s: the messages stand as %q, not %q", name, got, c.want)
		}
		if got := strings.Join(log, " "); got != c.log {
			t.Errorf("%s: the log says %q, not %q", name, got, c.log)
		}
		if got := strings.Join(told, " "); got != c.told {
			t.Errorf("%s: the program is told %q, not %q", name, got, c.told)
		}
	}
}

// The program says its messages again without a name of ours. So each text has to say which message it is.
func TestTwoMessagesWithTheSameWords(t *testing.T) {
	talk := atPoint(nil)
	talk.takes(Message{ID: "m1", Text: "go on"})
	talk.takes(Message{ID: "m2", Text: "go on"})
	if a, b := talk.st.Owes[0].Text, talk.st.Owes[1].Text; a == b || !strings.HasSuffix(a, "\ngo on") {
		t.Errorf("they are %q and %q", a, b)
	}
}

// And after a death only its words tell which giving of a message the program has kept.
func TestEachGivingHasItsOwnWords(t *testing.T) {
	o, had := one("m1", waits), map[string]bool{}
	for o.Again = range 4 {
		text := o.given()
		if had[text] || isAgain(text) != (o.Again > 0) || nameOf(text) != "m1" {
			t.Errorf("the giving %d says %q", o.Again+1, text)
		}
		had[text] = true
	}
}

// A turn that the program began by itself can end with a call that never ended, and nothing says so. It is asked, else all that waits
// would wait for ever.
func TestAnOwnTurnWithAnOpenCallIsAskedToo(t *testing.T) {
	now := time.Now()
	for still, want := range map[time.Duration]int{quietTurn / 2: 0, quietTurn + time.Second: 1} {
		talk := atPoint(&turn{ID: "own:1", Own: true}, one("m2", waits))
		talk.attached, talk.askedWho, talk.helloSeen, talk.heard = true, now, now, now.Add(-still)
		talk.st.Open = map[string]opencl{"c1": {About: "c1"}}
		if talk.looks(now); talk.waitsFor("runs") != want {
			t.Errorf("still for %s: it is asked %d times, not %d", still, talk.waitsFor("runs"), want)
		}
	}
}
