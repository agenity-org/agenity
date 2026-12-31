package cmd

import (
	"context"
	"errors"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/runtimehttp"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/sources/microsoft"
	"github.com/agenity-org/agenity/internal/sources/microsoft/standin"
	"github.com/agenity-org/agenity/internal/vault"
)

// The installation can name another human as the first person. What somebody has connected stays theirs, and the next first person
// neither sees it nor finds anything by it (docs/adr/0029, 0050).
func TestAConnectionStaysWithTheHuman(t *testing.T) {
	const shop, back = "https://git.example.org/ada/shop", "http://localhost:9090/api/v1/sources/callback"
	dir := t.TempDir()
	at := standin.New("program")
	t.Cleanup(at.Close)
	at.Back = back
	at.Drive("d", "OneDrive", "mira", "")
	at.Put("d", "work", "", "Work/", "")
	at.Put("d", "1", "work", "Supply Agreement.md", "# Supply Agreement\n\nThe heliotrope flour costs 41 dirhams.")
	t.Setenv("CHEPHERD_MICROSOFT_LOGIN", at.Login())
	t.Setenv("CHEPHERD_MICROSOFT_GRAPH", at.Graph())
	t.Setenv("CHEPHERD_MICROSOFT_CLIENT", "program")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var known *people.People
	var is *sources.Keeper
	var knows *memory.Keeper
	starts := func(names string) {
		t.Helper()
		store, err := sqlite.NewStore(t.Context(), filepath.Join(dir, "agenity.db"))
		must(err)
		t.Cleanup(func() { _ = store.Close() })
		keys, err := vault.Open(filepath.Join(dir, "vault.json"))
		must(err)
		known, err = people.Open(dir, names)
		must(err)
		knows = memory.New(memory.Options{Store: store.Memory(), Mirror: func(context.Context, string) (string, string, error) { return "", "", errors.New("no Git server") }})
		is, err = documentsElsewhere(t.Context(), store, keys, knows, known, &runtime.Runtime{})
		must(err)
	}
	comes := func(name string) string {
		t.Helper()
		v, err := known.BySignIn(people.SignIn{Issuer: "https://id.example.com", Subject: name, Name: name, Mail: name + "@example.com", MailIsTheirs: true}, func() bool { return true })
		must(err)
		return runtimehttp.SourcePerson(v.Person)
	}
	has := func(person string) []sources.View {
		t.Helper()
		all, err := is.Theirs(t.Context(), person, shop)
		must(err)
		return all
	}
	finds := func(person string) bool {
		t.Helper()
		a, err := knows.Search(t.Context(), memory.Reader{Project: shop, Person: person}, memory.Question{Words: "What does the heliotrope flour cost?"})
		must(err)
		return slices.ContainsFunc(a.Results, func(h memory.Hit) bool { return strings.HasPrefix(h.ID, "document:") })
	}

	starts("mira@example.com")
	mira := comes("mira")
	address, key, err := is.Browser(t.Context(), mira, sources.Want{Kind: microsoft.Name}, back)
	must(err)
	end, err := at.Signs(address, "mira")
	must(err)
	u, _ := url.Parse(end)
	if how, err := is.Back(t.Context(), key, u.Query().Get("state"), u.Query().Get("code"), nil); how != sources.Connected {
		t.Fatal(how, err)
	}
	id := has(mira)[0].ID
	must(is.Choose(t.Context(), mira, id, sources.Place{Project: shop, Drive: "d", Folder: "work", Title: "Work"}))
	must(is.Round(t.Context(), id))
	if !finds(mira) {
		t.Fatal("mira does not find it")
	}

	starts("omar@example.com")
	if first := known.First(); len(has(first)) != 0 || finds(first) { // before anybody of the two has come in
		t.Error("the place of the first person has her connection")
	}
	omar, now := comes("omar"), comes("mira")
	if omar != mira || now == mira {
		t.Fatalf("omar is %s; mira was %s and is %s", omar, mira, now)
	}
	for _, round := range []string{"before", "after"} {
		if all := has(omar); len(all) != 0 || finds(omar) {
			t.Errorf("%s a round omar has %+v", round, all)
		}
		if _, err := is.Folders(t.Context(), omar, id, "d", ""); !errors.Is(err, sources.ErrNotTheirs) {
			t.Errorf("%s a round omar looks through her folders: %v", round, err)
		}
		if all := has(now); len(all) != 1 || all[0].ID != id || len(all[0].Places) != 1 {
			t.Errorf("%s a round mira has %+v", round, all)
		}
		must(is.Round(t.Context(), id))
	}
	if !finds(now) {
		t.Error("mira does not find what is hers")
	}
}
