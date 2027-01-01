package runtimehttp

import (
	"testing"

	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/signin"
)

// What a group of one service was given, a group with the same name of another service does not have.
func TestAGroupIsOfTheServiceThatSaysIt(t *testing.T) {
	b := withAService(t)
	b.connects(true)
	w := b.browser()
	_, _, ada := w.signsIn("u-ada")
	given := func() (is whatIsGiven) {
		t.Helper()
		w.asks(firstToken, "GET", accessAt, "", 200, &is)
		return is
	}
	first := given().Groups
	if len(first) != 1 || first[0].Away || first[0].Count != 1 {
		t.Fatalf("%+v", first)
	}
	var role struct{ ID string }
	answer(t, b.s, firstToken, "POST", accessAt+"/roles", `{"name":"Keeps the users","can":["users.change"]}`, 201, &role)
	answer(t, b.s, firstToken, "POST", accessAt+"/grants", `{"kind":"group","who":"`+first[0].ID+`","role":"`+role.ID+`","scope":"all"}`, 200, nil)
	if !b.s.rt.Rights().Here(ada).Has(rights.ChangeUsers) {
		t.Fatal("she has not got it, so this shows nothing")
	}

	was := b.there
	b.there = b.anotherService()
	b.connectsAs("x-grace")
	if is := given().Groups; len(is) != 1 || !is[0].Away || is[0].Count != 0 {
		t.Errorf("the group of the service before: %+v", is)
	}
	signed, token, mallory := b.browser().signsIn("x-mallory")
	if signed != signin.Came {
		t.Fatal(signed)
	}
	for who, id := range map[string]string{"the one in the other group": mallory, "the one of before": ada} {
		if b.s.rt.Rights().Here(id).Has(rights.ChangeUsers) {
			t.Errorf("%s changes the users", who)
		}
	}
	answer(t, b.s, token, "POST", "/api/v1/people", `{"name":"Eve","mail":"eve@example.net"}`, 403, nil)
	if is := given().Groups; len(is) != 2 {
		t.Errorf("they are two groups: %+v", is)
	}

	// With the service from before it is the group from before.
	b.there = was
	b.connectsAs("u-grace")
	eventually(t, "a sign-in that is newer than her last one puts her into it", func() bool {
		signed, _, id := b.browser().signsIn("u-ada")
		return signed == signin.Came && id == ada && b.s.rt.Rights().Here(ada).Has(rights.ChangeUsers)
	})
	if b.s.rt.Rights().Here(mallory).Has(rights.ChangeUsers) {
		t.Error("the one of the other service has what the group of the first one has")
	}
}
