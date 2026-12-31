package runtimehttp

import (
	"net/url"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/runtime"
)

// What waits for one person is not in the past of another one, and State does not count it for them (docs/adr/0029, 0037).
func TestThePastAndTheStateAreOfWhoeverAsks(t *testing.T) {
	h := theShop(t, "link")
	asks := func(question string) string {
		t.Helper()
		got := h.talkers.tells("ann", "question", question, "why=Only you know it.")
		id, _ := got["question"].(string)
		if id == "" {
			t.Fatalf("ann asks: %v", got)
		}
		return id
	}
	bank, name := asks("Which bank shall the starfish use?"), asks("What is the name of the starfish?") // Ada has begun the shop
	_, info := h.rt.Get("ann")
	by := runtime.Caller{ID: info.AgentID, Name: "ann"}
	h.rt.HeardPerson(by)
	h.rt.AnswersTo(by, "the message of Grace", h.graceID)
	bread := asks("How sweet is the bread?")
	h.agent("ann", "look", "The page of the bank")
	then := time.Now()
	for id, token := range map[string]string{bank: h.ada(), name: h.ada(), bread: h.grace()} {
		answer(t, h.person, token, "POST", "/api/v1/for-you/"+id+"/answer", `{"text":"The third one."}`, 201, nil)
	}

	at := "at=" + url.QueryEscape(then.UTC().Format(time.RFC3339Nano))
	type waited struct {
		Open int
		Days []foryou.Day
	}
	for _, one := range []struct {
		who, token string
		words      []string
		look       int
	}{
		{"Ada", h.ada(), []string{"Which bank shall the starfish use?", "What is the name of the starfish?"}, 1},
		{"Grace", h.grace(), []string{"How sweet is the bread?"}, 0},
	} {
		for _, project := range []string{"project=shop&", ""} {
			past := h.homeOf(one.token, "?"+project+at)
			var words []string
			for _, q := range past.Questions {
				words = append(words, q.Text)
			}
			same(t, "what waited for "+one.who+" on Home with "+project, words, one.words...)
			if past.ForYou != len(one.words) || past.ToLookAt != one.look {
				t.Errorf("%s, %s: %d questions and %d to look at", one.who, project, past.ForYou, past.ToLookAt)
			}
		}
		var was, is waited
		answer(t, h.person, one.token, "GET", "/api/v1/teams/shop/waited?"+at, "", 200, &was)
		answer(t, h.person, one.token, "GET", "/api/v1/teams/shop/waited", "", 200, &is)
		if was.Open != len(one.words) || is.Open != 0 {
			t.Errorf("State says to %s that %d waited and %d wait", one.who, was.Open, is.Open)
		}
		if last := was.Days[len(was.Days)-1]; last.Asked != len(one.words) || is.Days[len(is.Days)-1].Asked != len(one.words) {
			t.Errorf("%s was asked %d questions in the project that day", one.who, last.Asked)
		}
	}
	// Each of them has the days of their own clock: between these two there is always another date.
	h.rt.PersonIsAt("", 14*60)
	h.rt.PersonIsAt(h.graceID, -12*60)
	for token, zone := range map[string]int{h.ada(): 14, h.grace(): -12} {
		var is waited
		answer(t, h.person, token, "GET", "/api/v1/teams/shop/waited", "", 200, &is)
		if day := time.Now().In(time.FixedZone("", zone*3600)).Format(time.DateOnly); is.Days[len(is.Days)-1].Day != day {
			t.Errorf("at UTC%+d it is %s, and State says %s", zone, day, is.Days[len(is.Days)-1].Day)
		}
	}
	answer(t, h.person, "", "GET", "/api/v1/teams/shop/waited", "", 401, nil)
	answer(t, h.person, h.ada(), "GET", "/api/v1/teams/shop/waited?at=yesterday", "", 400, nil)
}
