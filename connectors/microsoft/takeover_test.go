package microsoft_test

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/connectors/microsoft/standin"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/sources/port"
	"github.com/agenity-org/agenity/internal/vault"
)

// before is what the last version wrote that had this service in the program itself.
//
//go:embed testdata/before.sql
var before string

// whose is as internal/people says it: one connection, and it is Mira's.
type whose struct{ ended []string }

func (*whose) Own(string, string) error         { return nil }
func (w *whose) Disown(id string)               { w.ended = append(w.ended, id) }
func (w *whose) Whose(id string) (string, bool) { return "mira", !slices.Contains(w.ended, id) }

// Who was connected before this service was a connector has done nothing, and everything is there: the account, the folders, the registration
// of the house and what was read (docs/adr/0097). Only what is new is read.
func TestWhatWasConnectedBeforeGoesOn(t *testing.T) {
	const client, shop = "11111111-2222-3333-4444-555555555555", "https://git.example.org/ada/shop"
	connectorstest.Brings(t)
	s := standin.New(client)
	t.Cleanup(s.Close)
	s.Back = "http://localhost:9090/api/v1/sources/callback"
	s.Drive("d", "OneDrive", "mira", "")
	s.Put("d", "work", "", "Work/", "")
	s.Put("d", "1", "work", "Supply Agreement.md", "# Supply Agreement\n\nThe flour costs 41 dirhams.")
	s.Put("d", "2", "work", "minutes.md", "# Minutes\n\nWe spoke of the oleander.")
	s.Drive("s", "Contracts", "", "legal")
	s.Put("s", "3", "", "Rent.md", "# Rent\n\nThe awning is rented until May.")
	s.Allow("legal")
	t.Setenv("CHEPHERD_MICROSOFT_LOGIN", s.Login())
	t.Setenv("CHEPHERD_MICROSOFT_GRAPH", s.Graph())
	e, is := port.Of("microsoft") // as connections have it
	if !is {
		t.Fatal("the service is not registered under its old name")
	}
	kind, err := e.Opens("test")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(err)

	// The state from before: the database, and the renewal token of her sign-in.
	dir := t.TempDir()
	store, err := sqlite.NewStore(t.Context(), filepath.Join(dir, "agenity.db"))
	must(err)
	t.Cleanup(func() { _ = store.Close() })
	keys, err := vault.Open(filepath.Join(dir, "vault.json"))
	must(err)
	ask := port.Ask{Registration: port.Registration{Client: client, Tenant: "bakery.example"}, Sites: true}
	came, err := s.Signs(kind.Browser(ask, s.Back, "state", "verifier"), "mira")
	must(err)
	signed, err := url.Parse(came)
	must(err)
	g, err := kind.Redeem(t.Context(), ask, s.Back, signed.Query().Get("code"), "verifier")
	must(err)
	u, err := url.Parse(s.URL)
	must(err)
	key, err := keys.SetFor("", "document-source", "", "", g.Renewal, []string{u.Scheme + "://" + u.Host}, func(string) error { return nil })
	must(err)
	db, err := sql.Open("sqlite", filepath.Join(dir, "agenity.db"))
	must(err)
	_, err = db.ExecContext(t.Context(), strings.NewReplacer("{there}", s.URL, "{key}", key).Replace(before))
	must(err)
	must(db.Close())

	// The first start.
	at, _ := time.Parse(time.RFC3339, "2027-01-02T15:50:00+08:00")
	owner := &whose{}
	knows := memory.New(memory.Options{Store: store.Memory(), Mirror: func(context.Context, string) (string, string, error) { return "", "", errors.New("no Git server") }})
	k := sources.New(sources.Options{Store: store.Sources(), Vault: keys, Memory: knows, Kinds: map[string]sources.Kind{e.Kind: kind}, Here: connectors.Here.PeopleSignIn,
		Now: func() time.Time { return at }, Owners: owner})
	knows.Behind(k)
	must(k.Settles(t.Context()))
	hers := func(person string) []sources.View {
		t.Helper()
		all, err := k.Theirs(t.Context(), person, shop)
		must(err)
		return all
	}
	finds := func(person, words string) bool {
		t.Helper()
		a, err := knows.Search(t.Context(), memory.Reader{Project: shop, Person: person}, memory.Question{Words: words})
		must(err)
		return slices.ContainsFunc(a.Results, func(h memory.Hit) bool { return strings.Contains(h.Text, words) })
	}
	all := hers("mira")
	if len(all) != 1 || all[0].Kind != "microsoft" || all[0].At != e.Name || all[0].Account != "mira@example.com" || all[0].State != "" || !all[0].Sites || len(all[0].Places) != 2 {
		t.Fatalf("she has %+v", all)
	}
	if p := all[0].Places; p[0].Title != "Work" || p[0].Files != 2 || p[0].Unread != 0 || p[0].New || !p[1].Whole || p[1].Files != 1 || p[1].Unread != 0 {
		t.Errorf("her folders: %+v, %+v", p[0], p[1])
	}
	if r, carried, err := k.Registration(t.Context(), "microsoft"); err != nil || carried || r.Client != client || r.Tenant != "bakery.example" {
		t.Errorf("as whom it comes there: %+v, %v, %v", r, carried, err)
	}
	for _, words := range []string{"flour", "oleander", "awning"} {
		if !finds("mira", words) {
			t.Errorf("%s is not found", words)
		}
		if finds("omar", words) || finds("", words) {
			t.Errorf("somebody else finds %s", words)
		}
	}
	if len(hers("omar")) != 0 {
		t.Error("somebody else has her connection")
	}
	if s.Count("delta") != 0 || s.Count("content") != 0 {
		t.Error("it was read again for that")
	}

	// It goes on from where it was: only what is new is read, with a key that is renewed as ever.
	s.Put("d", "9", "work", "new.md", "# New\n\nThe jasmine came meanwhile.")
	must(k.Round(t.Context(), all[0].ID))
	if !finds("mira", "jasmine") || s.Count("content") != 1 || s.Count("complete") != 0 {
		t.Errorf("after a round: %d files were read, %d times all of it was gone through", s.Count("content"), s.Count("complete"))
	}

	// Each of the two can be switched off, and hers is the one with sites.
	for gift, off := range map[string]bool{"onedrive": false, "sharepoint": true} {
		must(connectors.Here.Switch("microsoft", connectors.Documents, gift, false))
		if state := hers("mira")[0].State; (state == sources.Off) != off || finds("mira", "flour") == off {
			t.Errorf("without %s: %q", gift, state)
		}
		must(connectors.Here.Switch("microsoft", connectors.Documents, gift, true))
	}
	if !finds("mira", "flour") || s.Count("content") != 1 {
		t.Error("switched on again it is not as it was")
	}

	gone, err := k.Disconnect(t.Context(), "mira", all[0].ID)
	if err != nil || gone.Documents != 4 || len(keys.List()) != 0 || finds("mira", "flour") || len(hers("mira")) != 0 {
		t.Errorf("taken away: %+v, %v", gone, err)
	}
}
