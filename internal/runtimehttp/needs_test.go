package runtimehttp

import (
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Only what this person alone can end is theirs: a limit ends by itself, and an agent that has ended waits for nobody.
func TestForWhatAnAgentNeedsItsPerson(t *testing.T) {
	soon := time.Now().Add(time.Hour)
	for name, c := range map[string]struct {
		is   runtime.SessionInfo
		want string
	}{
		"it works":                         {},
		"its sign-in has ended":            {is: runtime.SessionInfo{Halt: &runtime.Halt{Kind: runtime.HaltSignIn}}, want: "sign_in"},
		"it waits for one before it runs":  {is: runtime.SessionInfo{ComingBack: &runtime.ComingBack{}, Halt: &runtime.Halt{Kind: runtime.HaltSignIn}}, want: "sign_in"},
		"its subscription is refused":      {is: runtime.SessionInfo{Halt: &runtime.Halt{Kind: runtime.HaltPlan}}, want: "plan"},
		"the limit of its plan is reached": {is: runtime.SessionInfo{Halt: &runtime.Halt{Kind: runtime.HaltLimit, Until: &soon}}},
		"its model is not there":           {is: runtime.SessionInfo{Halt: &runtime.Halt{Kind: runtime.HaltModel}}},
		"it works elsewhere":               {is: runtime.SessionInfo{Far: &runtime.FarState{State: "runs"}}},
		"it waits for a sign-in elsewhere": {is: runtime.SessionInfo{Far: &runtime.FarState{State: "sign_in"}}, want: "sign_in"},
		"it goes on with another model":    {is: runtime.SessionInfo{Halt: &runtime.Halt{Kind: runtime.HaltSignIn}, Continues: &runtime.Continues{Step: "starts"}}},
		"it has ended":                     {is: runtime.SessionInfo{Exited: true, Halt: &runtime.Halt{Kind: runtime.HaltSignIn}}},
		"it has ended elsewhere":           {is: runtime.SessionInfo{Exited: true, Far: &runtime.FarState{State: "sign_in"}}},
	} {
		if got := (&Server{}).needsOf(t.Context(), &c.is); got != c.want {
			t.Errorf("%s: %q, and not %q", name, got, c.want)
		}
	}
}

// The list of the conversations says it, on the page and on a phone. Of several people the one hears it who has connected the
// subscription, because the others cannot sign in to it.
func TestTheChatsSayWhichAgentNeedsThePerson(t *testing.T) {
	h := theTwo(t, "link")
	h.asked("ann", "shop", "tech-lead")
	h.asked("bob", "shop", "backend-developer")
	if err := h.person.People.Own(people.Subscription, "graces", h.graceID); err != nil {
		t.Fatal(err)
	}
	needs := func(token string) (all string) {
		var got struct{ Chats []chat }
		answer(t, h.person, token, "GET", "/api/v1/chats", "", 200, &got)
		for _, c := range got.Chats {
			if c.Needs != "" {
				all += c.Name + " " + c.Needs + " "
			}
		}
		return all
	}
	if got := needs(h.ada()) + needs(h.grace()); got != "" {
		t.Errorf("before anything has ended: %q", got)
	}
	_, info := h.rt.Get("ann")
	waits := *info
	waits.ClaudeAccount, waits.Far = "graces", &runtime.FarState{State: "sign_in"}
	h.rt.UpsertSessionInfoForTest(&waits)
	if got := needs(h.grace()); got != "ann sign_in " {
		t.Errorf("Grace, whose subscription it is, hears %q", got)
	}
	// Home says the same as the red dot at Team, and why.
	h.asked("cem", "blog", "tech-lead")
	home := func(token string) (got home) {
		answer(t, h.person, token, "GET", "/api/v1/home", "", 200, &got)
		return got
	}
	if got := home(h.grace()); len(got.Rest) != 1 || got.Rest[0].Who != "ann" || got.Rest[0].Halt != runtime.HaltSignIn || got.Says != "Nobody is at work now in your 2 projects, and one agent needs you." {
		t.Errorf("Home tells Grace %q, %+v", got.Says, got.Rest)
	}
	if got := home(h.ada()); len(got.Rest) != 1 || got.Says != "Nobody is at work now in your 2 projects, and no question waits for you." {
		t.Errorf("Home tells Ada %q, %+v", got.Says, got.Rest)
	}
	if got := needs(h.ada()); got != "" {
		t.Errorf("Ada cannot sign in to it, and hears %q", got)
	}
}
