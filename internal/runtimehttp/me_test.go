package runtimehttp

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/auth"
	"github.com/agenity-org/agenity/internal/auth/issuertest"
	"github.com/agenity-org/agenity/internal/people"
)

// The projects at the top of the page are of one person: the others neither see nor change them. They go with that person when
// the installation names them as the first one, and nothing of them stays when they were taken out.
func TestTheProjectsAtTheTopAreOfOnePerson(t *testing.T) {
	issuer, key := issuertest.New(t)
	dir := t.TempDir()
	company, err := auth.NewOIDCProvider(issuer.URL, issuertest.Client, "")
	if err != nil {
		t.Fatal(err)
	}
	s, _, _ := bareServer(t)
	s.Company = company
	starts := func(first string) {
		t.Helper()
		known, err := people.Open(dir, first)
		if err != nil {
			t.Fatal(err)
		}
		s.People = known
		s.rt.KnowPeople(known)
		known.Hears(func(c people.Change) { s.rt.WasFirst(c.Left); s.rt.IsFirstNow(c.Was) })
	}
	starts("eve@example.org")
	comes := func(subject string) string { return key.Sign(t, nil, issuer.Says(subject, nil)) }
	type me struct{ Stars []string }
	of := func(who string) []string {
		t.Helper()
		var is me
		answer(t, s, comes(who), http.MethodGet, "/api/v1/me", "", 200, &is)
		return is.Stars
	}
	keeps := func(who, body string, code int) {
		t.Helper()
		answer(t, s, comes(who), http.MethodPut, "/api/v1/me", body, code, nil)
	}
	stands := func(who string, want []string) {
		t.Helper()
		if got := of(who); !slices.Equal(got, want) || (got == nil) != (want == nil) {
			t.Errorf("at the top of %s stands %#v, want %#v", who, got, want)
		}
	}

	stands("eve", nil) // nobody has chosen, so the page shows the first ones
	keeps("eve", `{"stars":["shop","bank","shop"]}`, 200)
	stands("eve", []string{"shop", "bank"})
	stands("ada", nil)
	keeps("ada", `{"stars":[]}`, 200)
	stands("ada", []string{}) // she wants none of them there
	stands("eve", []string{"shop", "bank"})

	for _, body := range []string{`{}`, `{"stars":null}`, `nonsense`} {
		keeps("eve", body, 400)
	}
	for _, body := range []string{`{"stars":[""]}`, `{"stars":["` + strings.Repeat("a", 201) + `"]}`, `{"stars":[` + strings.TrimSuffix(many(51), ",") + `]}`} {
		keeps("eve", body, 422)
	}
	stands("eve", []string{"shop", "bank"})

	keeps("ada", `{"stars":["bank"]}`, 200)
	starts("ada@example.org") // each keeps what is theirs
	stands("ada", []string{"bank"})
	stands("eve", []string{"shop", "bank"})

	var is struct{ Me struct{ ID string } }
	answer(t, s, comes("eve"), http.MethodGet, "/api/v1/people", "", 200, &is)
	s.rt.PersonLeft(is.Me.ID)
	if left := s.rt.StarsOf(is.Me.ID); left != nil {
		t.Errorf("of somebody who was taken out %v is still there", left)
	}
	stands("ada", []string{"bank"})
}

func many(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(`"` + strings.Repeat("a", i+1) + `",`)
	}
	return b.String()
}
