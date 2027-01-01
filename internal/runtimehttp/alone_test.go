package runtimehttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/runtime"
)

func TestWhyAnAgentDoesNothing(t *testing.T) {
	now := time.Date(2027, 1, 10, 12, 0, 40, 0, time.UTC)
	later, since := now.Add(time.Hour), time.Date(2027, 1, 10, 11, 20, 0, 0, time.UTC)
	quiet := func(minutes float64) runtime.SessionInfo { return runtime.SessionInfo{IdleSeconds: minutes * 60} }
	with := func(is runtime.SessionInfo, change func(*runtime.SessionInfo)) *runtime.SessionInfo {
		change(&is)
		return &is
	}
	back := func(state string) *runtime.SessionInfo {
		b := &runtime.ComingBack{}
		if err := json.Unmarshal([]byte(`{"state":"`+state+`"}`), b); err != nil {
			t.Fatal(err)
		}
		b.NextTry = &later
		return &runtime.SessionInfo{ComingBack: b}
	}
	for name, c := range map[string]struct {
		is          *runtime.SessionInfo
		known, busy bool
		want        alone
	}{
		"it works":                         {is: new(quiet(0)), known: true, busy: true},
		"between two steps":                {is: new(quiet(9)), known: true},
		"nothing for 40 minutes":           {is: new(quiet(40)), known: true, want: alone{Why: isQuiet, Since: &since}},
		"it thinks for 40 minutes":         {is: new(quiet(40)), known: true, busy: true},
		"nobody has heard of it":           {want: alone{Why: isGone}},
		"only on the list":                 {known: true, want: alone{Why: isStopped}},
		"its program has ended":            {is: with(quiet(0), func(i *runtime.SessionInfo) { i.Exited = true }), known: true, want: alone{Why: isStopped}},
		"stopped":                          {is: back("stopped"), known: true, want: alone{Why: isStopped}},
		"three starts came to nothing":     {is: back("failed"), known: true, want: alone{Why: isStopped}},
		"its turn comes":                   {is: back("queued"), known: true},
		"it starts":                        {is: back("starting"), known: true},
		"it is tried again":                {is: back("waiting"), known: true, want: alone{Why: startsAgain, Until: &later}},
		"the person has paused it":         {is: with(quiet(1), func(i *runtime.SessionInfo) { i.Paused = true }), known: true, want: alone{Why: isPaused}},
		"paused, and in a last step":       {is: with(quiet(0), func(i *runtime.SessionInfo) { i.Paused = true }), known: true, busy: true},
		"its sign-in has ended":            {is: with(quiet(50), func(i *runtime.SessionInfo) { i.Halt = &runtime.Halt{Kind: runtime.HaltSignIn} }), known: true, want: alone{Why: isHalted, Halt: runtime.HaltSignIn}},
		"it waits for one before it runs":  {is: with(*back("waiting"), func(i *runtime.SessionInfo) { i.Halt = &runtime.Halt{Kind: runtime.HaltSignIn} }), known: true, want: alone{Why: isHalted, Halt: runtime.HaltSignIn}},
		"it waits for one elsewhere":       {is: with(quiet(9), func(i *runtime.SessionInfo) { i.Far = &runtime.FarState{State: "sign_in"} }), known: true, busy: true, want: alone{Why: isHalted, Halt: runtime.HaltSignIn}},
		"the limit of its plan is reached": {is: with(quiet(50), func(i *runtime.SessionInfo) { i.Halt = &runtime.Halt{Kind: runtime.HaltLimit, Until: &later} }), known: true, want: alone{Why: isResting, Until: &later}},
		"it pauses":                        {is: with(quiet(50), func(i *runtime.SessionInfo) { i.Rests = &later }), known: true, want: alone{Why: isResting, Until: &later}},
		"it pauses after this step":        {is: with(quiet(0), func(i *runtime.SessionInfo) { i.Rests = &later }), known: true, busy: true},
		"it prints that it is refused":     {is: with(quiet(0), func(i *runtime.SessionInfo) { i.Halt = &runtime.Halt{Kind: runtime.HaltLimit, Until: &later} }), known: true, busy: true, want: alone{Why: isResting, Until: &later}},
		"the day of its source is used up": {is: with(quiet(0), func(i *runtime.SessionInfo) {
			i.Halt = &runtime.Halt{Kind: runtime.HaltDay, Until: &later, Of: "Open models", Most: 5}
		}), known: true, busy: true, want: alone{Why: isResting, Halt: runtime.HaltDay, Of: "Open models", Most: 5, Until: &later}},
		"its money is used up": {is: with(quiet(0), func(i *runtime.SessionInfo) {
			i.Halt = &runtime.Halt{Kind: runtime.HaltMoney, Of: "ann", Most: 2}
		}), known: true, busy: true, want: alone{Why: isHalted, Halt: runtime.HaltMoney, Of: "ann", Most: 2}},
		"its model is not there": {is: with(quiet(0), func(i *runtime.SessionInfo) { i.Halt = &runtime.Halt{Kind: runtime.HaltModel} }), known: true, want: alone{Why: isHalted, Halt: runtime.HaltModel}},
		"it goes on with another model": {is: with(quiet(0), func(i *runtime.SessionInfo) {
			i.Halt, i.Continues = &runtime.Halt{Kind: runtime.HaltDay, Until: &later}, &runtime.Continues{Step: "starts"}
		}), known: true},
	} {
		if got := whyNot(c.is, c.known, c.busy, limits.Reads(nil).Long("", limits.QuietAgent), now); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, and not %+v", name, got, c.want)
		}
	}
}

func TestWhatIsLeftAlone(t *testing.T) {
	at := time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)
	var events []ledger.Event
	add := func(n int, kind ledger.Kind, who string) {
		when := at.Add(time.Duration(len(events)) * time.Minute)
		events = append(events, ledger.Event{ID: fmt.Sprint(len(events)), Project: "p", From: ledger.Own, Ticket: n, Kind: kind, By: ledger.By{Agent: who}, At: when, Learned: when})
	}
	for n := 1; n <= 7; n++ {
		add(n, ledger.TicketCreated, "")
	}
	for n, who := range []string{"ada", "ben", "cem", "", "ada", "ada"} { // the seventh is not begun
		add(n+1, ledger.WorkStarted, who)
	}
	add(5, ledger.WorkSubmitted, "ada")
	add(6, ledger.ProofPassed, "ben")
	is := ledger.Fold(events, at.Add(time.Hour))
	has := func(w *ledger.Way) string { return w.Steps[len(w.Steps)-1].Who }
	says := func(does map[string]string, helpers []string, asks ...foryou.Item) string {
		var said []string
		for _, a := range leftAlone(is, []string{"ada", "ben", "dan"}, has, func(who string) alone { return alone{Why: does[who]} }, func(string) []string { return helpers }, asks, func(q foryou.Item) string { return q.Person }) {
			line := fmt.Sprint(a.Ticket, " ", a.Who, " ", a.Why)
			if a.For != "" {
				line += " for " + a.For
			}
			if a.Needs {
				line += "!"
			}
			said = append(said, line)
		}
		return strings.Join(said, ", ")
	}
	question := foryou.Item{Ticket: 1, From: "dan", At: at}
	hers := foryou.Item{Ticket: 1, From: "dan", At: at, Person: "Grace"}
	for name, c := range map[string]struct{ got, want string }{
		"all work":                              {says(map[string]string{"cem": isGone}, nil), "3 cem gone, 4  nobody"},
		"one is still":                          {says(map[string]string{"ada": isQuiet, "cem": isGone}, nil), "1 ada quiet, 3 cem gone, 4  nobody"},
		"it waits for a helper":                 {says(map[string]string{"ada": isQuiet, "cem": isGone}, []string{"dan"}), "3 cem gone, 4  nobody"},
		"its helper is still too":               {says(map[string]string{"ada": isQuiet, "dan": isQuiet, "cem": isGone}, []string{"dan"}), "1 ada quiet, 3 cem gone, 4  nobody"},
		"nobody works at all":                   {says(map[string]string{"ada": isQuiet, "ben": isStopped, "dan": isStopped, "cem": isGone}, nil), "1 ada quiet!, 2 ben stopped!, 3 cem gone!, 4  nobody!"},
		"all wait for their subscription":       {says(map[string]string{"ada": isResting, "ben": startsAgain, "dan": isResting, "cem": isResting}, nil), "1 ada rests, 2 ben again, 3 cem rests, 4  nobody!"},
		"one needs a sign-in":                   {says(map[string]string{"ben": isHalted, "cem": isGone}, nil), "2 ben halted!, 3 cem gone, 4  nobody"},
		"it waits for an answer":                {says(map[string]string{"ada": isQuiet, "cem": isGone}, nil, question), "1 dan waits!, 3 cem gone, 4  nobody"},
		"it waits for somebody else":            {says(map[string]string{"ada": isQuiet, "cem": isGone}, nil, hers), "1 dan waits for Grace, 3 cem gone, 4  nobody"},
		"all wait for somebody else":            {says(map[string]string{"ada": isQuiet, "ben": isResting, "dan": isQuiet, "cem": isResting}, nil, hers), "1 dan waits for Grace, 2 ben rests, 3 cem rests, 4  nobody!"},
		"both were asked":                       {says(map[string]string{"ada": isQuiet, "cem": isGone}, nil, question, hers), "1 dan waits!, 3 cem gone, 4  nobody"},
		"it asked and goes on with other parts": {says(map[string]string{"cem": isGone}, nil, question), "3 cem gone, 4  nobody"},
	} {
		if c.got != c.want {
			t.Errorf("%s: %q, and not %q", name, c.got, c.want)
		}
	}
}

// The page hears it with the course, from the agents as they really are.
func TestTheCourseSaysWhatIsLeftAlone(t *testing.T) {
	h, git, log := aShop(t)
	busy := map[string]bool{"ann": true, "bob": true}
	h.person.steps = func() map[string]bool { return busy }
	tag := ""
	asks := func() (said string) {
		t.Helper()
		var got struct{ Alone []alone }
		rec := call(t, h.person, http.MethodGet, "/api/v1/teams/shop/course", "")
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got.Alone == nil {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		tag = rec.Header().Get("ETag")
		for _, a := range got.Alone {
			said += fmt.Sprintf("%d %s %s %v, ", a.Ticket, a.Who, a.Why, a.Needs)
		}
		return said
	}
	asks() // the log learns what was
	begins := func(n int, who, id string) {
		t.Helper()
		if err := log.Append(t.Context(), ledger.Event{ID: ledger.NewID(), Project: runtime.RepoAddress(git.Repo()), Ticket: n, Kind: ledger.WorkStarted, By: ledger.By{Agent: who, ID: id}, At: time.Now(), From: ledger.Own}); err != nil {
			t.Fatal(err)
		}
	}
	begins(3, "eve", "")
	if err := h.rt.GiveTicket("bob", runtime.Ticket{Repo: git.Repo(), Number: 2}); err != nil {
		t.Fatal(err)
	}
	begins(2, "somebody before", "")
	eventually(t, "the log has both", func() bool { return asks() == "3 eve gone false, " })
	before := tag
	if asks(); tag != before {
		t.Error("nothing has changed, and the answer is another one")
	}
	if err := h.rt.StopAndKeep(runtime.Doer{}, "bob"); err != nil {
		t.Fatal(err)
	}
	delete(busy, "bob")
	if got := asks(); got != "2 bob stopped false, 3 eve gone false, " {
		t.Errorf("bob is stopped: %s", got)
	}
	if err := h.rt.StopAndKeep(runtime.Doer{}, "ann"); err != nil {
		t.Fatal(err)
	}
	delete(busy, "ann")
	if got := asks(); got != "2 bob stopped true, 3 eve gone true, " {
		t.Errorf("both are stopped: %s", got)
	}
}

// A question belongs to one person: the ticket waits for them, and the others read for whom, and nothing of what was asked.
func TestATicketWaitsForOnePerson(t *testing.T) {
	h := theTwo(t, "link")
	h.can.Store(true)
	git, log := h.sells()
	h.person.steps = func() map[string]bool { return nil }
	asks := func(token string) (said string) {
		t.Helper()
		var got struct{ Alone []alone }
		answer(t, h.person, token, "GET", "/api/v1/teams/shop/course", "", 200, &got)
		for _, a := range got.Alone {
			said += fmt.Sprintf("%d %s %s %q %v %v, ", a.Ticket, a.Who, a.Why, a.For, a.Since != nil, a.Needs)
		}
		return said
	}
	asks(h.ada()) // the log learns what was
	h.works("to begin", h.rt.GiveTicket("bob", runtime.Ticket{Repo: git.Repo(), Number: 2}))
	h.works("the log", log.Append(t.Context(), ledger.Event{ID: ledger.NewID(), Project: runtime.RepoAddress(git.Repo()), Ticket: 2, Kind: ledger.WorkStarted, By: ledger.By{Agent: "bob"}, At: time.Now(), From: ledger.Own}))
	h.works("to stop", h.rt.StopAndKeep(runtime.Doer{}, "bob"))
	eventually(t, "bob is stopped", func() bool { return asks(h.ada()) == `2 bob stopped "" false false, ` })
	h.rt.AsksPerson("ann", foryou.Item{Text: "Which moonbeam?", Ticket: 2, Repo: git.Repo()})
	if a, g := asks(h.ada()), asks(h.grace()); a != `2 ann waits "" true true, ` || g != `2 ann waits "Ada" true false, ` {
		t.Errorf("Ada reads %s\nGrace reads %s", a, g)
	}
	h.nobodyElse("Grace", h.grace(), "moonbeam")
}
