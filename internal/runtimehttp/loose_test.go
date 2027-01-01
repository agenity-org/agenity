package runtimehttp

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/artifacts"
)

type looseOnes struct {
	Total int
	Piles []loosePile
	Said  []saidYes
}

func (h *twoPeople) loose(token string) (got looseOnes) {
	h.t.Helper()
	answer(h.t, h.person, token, "GET", "/api/v1/loose", "", 200, &got)
	return got
}

// Each sorts what lies in no project and is theirs: one yes for a pile, and each can be taken back. Nobody hears of what
// others have there, and of what somebody has left behind who is gone the first person reads the number.
func TestWhatLiesInNoProjectIsSortedByItsPerson(t *testing.T) {
	h := aLibraryOfTwo(t)
	lies := func(person, title string) string {
		t.Helper()
		a, _, err := h.rt.Artifacts().Add(t.Context(), artifacts.New{Team: "default", Person: person, By: "agent-" + title, From: "helper", Program: "codex", How: artifacts.ByTool,
			Title: title, Path: title + ".md", Files: []artifacts.Incoming{{Name: title + ".md", Content: []byte("# " + title + " of " + person)}}})
		if err != nil {
			t.Fatal(err)
		}
		return a.ID
	}
	opening, sign, cake := lies("", "The hours of the shop"), lies("", "A sign for the shop"), lies("", "Cake")
	bread := lies(h.graceID, "Bread")
	things := func(ids ...string) string { b, _ := json.Marshal(ids); return string(b) }
	says := func(token string, code int, body string) (is saidYes, wrong string) {
		t.Helper()
		var got struct {
			Said  saidYes
			Error string
		}
		answer(t, h.person, token, "POST", "/api/v1/loose", body, code, &got)
		return got.Said, got.Error
	}

	ofAda := h.loose(h.ada())
	if ofAda.Total != 3 || len(ofAda.Piles) != 2 || ofAda.Piles[0].Project != "shop" || ofAda.Piles[0].Why != artifacts.NamesProject || len(ofAda.Piles[0].Things) != 2 || ofAda.Piles[1].Why != artifacts.IsRest {
		t.Fatalf("Ada has %+v", ofAda)
	}
	if ofGrace := h.loose(h.grace()); ofGrace.Total != 1 || len(ofGrace.Piles) != 1 || ofGrace.Piles[0].Things[0] != bread {
		t.Errorf("Grace has %+v", ofGrace)
	}

	// To a project: everybody in it has them then, and nobody before.
	same(t, "the shop has before", h.library(h.grace(), "team=shop").titles())
	yes, _ := says(h.ada(), 200, `{"things":`+things(opening, sign, bread)+`,"project":"shop"}`)
	if yes.N != 2 || yes.Project != "shop" {
		t.Errorf("Ada has put %+v there, and Bread is not hers", yes)
	}
	same(t, "the shop has", h.library(h.grace(), "team=shop").titles(), "A sign for the shop", "The hours of the shop")
	if left := h.loose(h.ada()); left.Total != 1 || len(left.Said) != 1 || left.Said[0].ID != yes.ID {
		t.Errorf("what is left: %+v", left)
	}
	// Whoever has not said it does not take it back, and hears that there is none.
	answer(t, h.person, h.grace(), "POST", "/api/v1/loose/"+yes.ID+"/back", "", 404, nil)
	answer(t, h.person, h.ada(), "POST", "/api/v1/loose/"+yes.ID+"/back", "", 200, nil)
	answer(t, h.person, h.ada(), "POST", "/api/v1/loose/"+yes.ID+"/back", "", 404, nil)
	if again := h.loose(h.ada()); again.Total != 3 || len(again.Said) != 0 {
		t.Errorf("taken back: %+v", again)
	}
	same(t, "the shop has then", h.library(h.grace(), "team=shop").titles())

	// Away: no list shows it, a search finds it.
	says(h.ada(), 200, `{"things":`+things(cake)+`,"away":true}`)
	if all := h.library(h.ada(), ""); strings.Contains(strings.Join(all.titles(), "|"), "Cake") || all.Total != 2 {
		t.Errorf("it was put away, and the list has %q of %d", all.titles(), all.Total)
	}
	same(t, "a search finds", h.library(h.ada(), "q=cake").titles(), "Cake")

	// To a person: then it is theirs, and not Ada's any more.
	if given, _ := says(h.ada(), 200, `{"things":`+things(sign)+`,"person":"`+h.graceID+`"}`); given.Person == "" || given.N != 1 {
		t.Errorf("given to Grace: %+v", given)
	}
	h.isNone("Ada", h.ada(), sign)
	if ofGrace := h.loose(h.grace()); ofGrace.Total != 2 {
		t.Errorf("Grace has %+v", ofGrace)
	}

	for body, code := range map[string]int{
		`{"things":[]}`: 400, `{"things":` + things(opening) + `}`: 400, `{"things":` + things(opening) + `,"away":true,"project":"shop"}`: 400, `{"things":["art-1"],"away":true}`: 409,
		`{"things":` + things(opening) + `,"person":"nobody"}`: 404, `{"things":` + things(opening) + `,"project":"default"}`: 0, `{"things":` + things(opening) + `,"project":"never"}`: 0,
	} {
		if is := answer(t, h.person, h.ada(), "POST", "/api/v1/loose", body, code, nil); is.Code < 400 {
			t.Errorf("%s is done: %s", body, is.Body)
		}
	}
	// Only who may order work in a project puts something there.
	if is := answer(t, h.person, h.grace(), "POST", "/api/v1/loose", `{"things":`+things(bread)+`,"project":"other"}`, 0, nil); is.Code < 400 {
		t.Errorf("Grace puts something into a project that is not hers: %s", is.Body)
	}

	// Grace goes. Ada reads how much she has left behind, and no title.
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/people/"+h.graceID, "", 200, nil)
	all := h.loose(h.ada())
	if fmt.Sprint(all.Total, len(all.Piles)) != "3 2" || all.Piles[0].Why != artifacts.OfSomebodyGone || len(all.Piles[0].Things) != 2 || len(all.Piles[0].Shown) != 0 || all.Piles[0].Person == "" {
		t.Errorf("after Grace: %+v", all)
	}
	says(h.ada(), 200, `{"things":`+things(all.Piles[0].Things...)+`,"person":""}`)
	if all := h.loose(h.ada()); all.Total != 3 || all.Piles[0].Why == artifacts.OfSomebodyGone {
		t.Errorf("Ada has taken them: %+v", all)
	}
}
