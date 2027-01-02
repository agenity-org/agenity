package runtimehttp

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/limits"
)

// asksRounds notes each yes and each no to a change of the checks.
type asksRounds struct {
	someRounds
	open  bool
	fails error
	heard []string
}

func (r *asksRounds) Open(string) bool { return r.open }

func (r *asksRounds) Says(id, by string, yes bool, words string) error {
	if r.fails == nil {
		r.heard, r.open = append(r.heard, fmt.Sprint(id, " ", by, " ", yes, ": ", words)), false
	}
	return r.fails
}

// Whether a change of the checks may stay the person can say on each way, and nothing that they say otherwise allows it.
func TestThePersonSaysWhetherAChangeOfTheChecksMayStay(t *testing.T) {
	h := aTeam(t)
	limitIs(t, h.rt, limits.ReadersAsk, 1)
	is := &asksRounds{}
	h.person.Rounds = is
	made := 0
	asks := func() (check, id string) {
		t.Helper()
		made++
		is.open, is.heard, is.fails = true, nil, nil
		check = fmt.Sprint("r", made)
		q, was := h.rt.AsksPerson("ann", foryou.Item{Text: "May bob change how its work is checked?", Choices: []string{checks.MayStay, checks.MayNotStay}, Checks: check})
		if was != foryou.New {
			t.Errorf("%s: they are not asked, because they have answered another one", check)
		}
		h.waits("when it is asked", "1 0")
		return check, q.ID
	}
	says := func(way http.Handler, path, text string, code int) {
		t.Helper()
		body := map[string]any{"text": text}
		if strings.HasSuffix(path, "/messages") {
			body = map[string]any{"body": text}
		}
		if rec := h.ask(way.ServeHTTP, http.MethodPost, "/api/v1/"+path, body); rec.Code != code {
			t.Fatalf("%q: %d %s, want %d", text, rec.Code, rec.Body, code)
		}
	}
	came := func(when, waits string, want ...string) {
		t.Helper()
		h.waits(when, waits)
		if !slices.Equal(is.heard, want) {
			t.Errorf("%s: %q, want %q", when, is.heard, want)
		}
	}

	check, id := asks()
	says(h.page(), "for-you/"+id+"/answer", "Yes, it may stay", 201)
	came("a yes on the page", "0 0", check+" the person true: ")
	if !slices.ContainsFunc(h.talk("shop"), func(row string) bool {
		return strings.Contains(row, "Yes, it may stay") && strings.Contains(row, "delivered ann")
	}) {
		t.Errorf("whoever asked does not hear it: %q", h.talk("shop"))
	}
	check, id = asks()
	says(h.phone(), "for-you/"+id+"/answer", "No, put it back: people still pay with that.", 201)
	came("a no on the phone", "0 0", check+" the person false: people still pay with that.")

	_, id = asks()
	says(h.page(), "for-you/"+id+"/answer", "You decide", 201)
	came("they leave it to the others", "0 0")

	// In the chat only words that say so are an answer.
	check, _ = asks()
	for _, other := range []string{"Yes, it may stay cold tomorrow, so take a coat.", "Yesterday I was there.", "Not before I have seen it."} {
		says(h.page(), "chats/ann/messages", other, 201)
		came(other, "1 0")
	}
	says(h.page(), "chats/ann/messages", "Yes.", 201)
	came("a yes in the chat", "0 0", check+" the person true: ")

	// It could not be kept: they can say it again. Nobody needs it any more: they hear that.
	_, id = asks()
	is.fails = errors.New("The answer could not be written to the disk, so it does not count. Say it again.")
	says(h.page(), "for-you/"+id+"/answer", "Yes, it may stay", 409)
	h.waits("when it could not be kept", "1 0")
	is.open = false
	says(h.page(), "for-you/"+id+"/answer", "Yes, it may stay", 409)
	h.waits("when nobody needs it", "0 0")

	// At the check itself, without a question or beside one: that is over then too.
	check, id = asks()
	route := http.NewServeMux()
	route.HandleFunc("POST /api/v1/rounds/{id}/allow", h.person.roundAllow)
	says(route, "rounds/"+check+"/allow", "", 200)
	came("a yes at the check", "0 0", check+" the person true: ")
	if q, _ := h.rt.ForYou().One(id); q.How != foryou.Found {
		t.Errorf("the question about it ends as %+v", q)
	}
	is.fails = checks.ErrNoRound
	says(route, "rounds/r99/allow", "", 404)
	is.fails = errors.New("Nobody needs an answer to that any more.")
	says(route, "rounds/"+check+"/allow", "", 409)

	_, id = asks()
	h.person.endsWhatIsOver(t.Context())
	h.waits("while it is open", "1 0")
	is.open = false
	h.person.endsWhatIsOver(t.Context())
	h.waits("when somebody else has said yes", "0 0")
	if q, _ := h.rt.ForYou().One(id); q.How != foryou.Found || q.Said == "" {
		t.Errorf("it ends as %+v", q)
	}
}
