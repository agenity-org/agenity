package signedin

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/there"
	"github.com/agenity-org/agenity/internal/connectors/there/standin"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/vault"
)

const home = "http://localhost:8080"

// here is that whoever began it is still here, and is who comes back.
func here(string) bool { return true }

// place is an Agenity with one connector, the service behind it, and its people. Who works now is in who.
type place struct {
	t     *testing.T
	dir   string
	at    *standin.Service
	shelf *connectors.Shelf
	vault *vault.Vault
	k     *Keeper

	mu    sync.Mutex
	later time.Duration
	who   string
	whose map[string]string // the account, and its person
}

func begin(t *testing.T) *place {
	t.Helper()
	register.Added(t.TempDir())
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	t.Setenv("CHEPHERD_CONNECTORS_DIR", t.TempDir())
	register.Changed()
	t.Cleanup(func() { register.Added(""); register.Changed() })
	p := &place{t: t, dir: t.TempDir(), at: standin.New(t), who: "anna", whose: map[string]string{}}
	p.starts()
	p.adds(p.at.At)
	return p
}

func (p *place) must(err error) {
	p.t.Helper()
	if err != nil {
		p.t.Fatal(err)
	}
}

// starts is a start of the program on the folder.
func (p *place) starts() {
	p.t.Helper()
	var err error
	p.vault, err = vault.Open(filepath.Join(p.dir, "vault.json"))
	p.must(err)
	p.shelf = &connectors.Shelf{}
	p.must(p.shelf.Open(p.dir))
	p.shelf.Accounts(func(kind string, to connectors.To) string {
		for _, c := range p.vault.ListByProvider(kind) {
			p.mu.Lock()
			mine := p.whose[c.ID] == p.who
			p.mu.Unlock()
			if is, err := p.vault.GetValue(c.ID, to); mine && err == nil {
				return is
			}
		}
		return ""
	})
	p.k, err = Open(Options{Vault: p.vault, Home: home, Item: p.shelf.Get,
		Stores: func(person, kind, label, value string, hosts []string) (string, error) {
			return p.vault.SetFor("", kind, label, "", value, hosts, func(id string) error {
				p.mu.Lock()
				defer p.mu.Unlock()
				p.whose[id] = person
				return nil
			})
		},
		Removes: func(id string) { _ = p.vault.Delete(id) },
		Clock: func() time.Time {
			p.mu.Lock()
			defer p.mu.Unlock()
			return time.Now().Add(p.later)
		},
	})
	p.must(err)
	p.shelf.Guests(p.k)
	p.t.Cleanup(p.k.Close)
}

func (p *place) adds(at string) {
	p.t.Helper()
	it, err := p.shelf.Read(connectors.Files{connectors.FileName: []byte("version: agenity.org/v1\nkind: connector\nid: lake\nname: Lake\nabout: Boats.\ngives: [{kind: tools, address: \"" + at + "\"}]\n")}, nil, nil)
	p.must(err)
	p.must(p.shelf.Yes(it, "https://git.example.com/lake", "anna"))
}

func (p *place) item() connectors.Item {
	p.t.Helper()
	it, ok := p.shelf.Get("lake")
	if !ok {
		p.t.Fatalf("the connector is gone: %v", p.shelf.Problems())
	}
	return it
}

func (p *place) door() there.Door {
	p.t.Helper()
	it := p.item()
	d, err := p.shelf.Door(p.t.Context(), it, it.Gives[0])
	p.must(err)
	return *d
}

func (p *place) wants(account string) Want {
	return Want{Person: p.who, Connector: "lake", Kind: p.item().Asks[0].ID, Name: "Lake", Account: account}
}

// signsIn is a person who presses the button, and agrees there.
func (p *place) signsIn(account string) {
	p.t.Helper()
	address, carries, err := p.k.Begins(p.t.Context(), p.wants(account), p.k.Asks(p.door(), account))
	p.must(err)
	if at, how := p.k.Returns(p.t.Context(), carries, p.at.Yes(p.t, address).Query(), here); at != "lake" || how != Yes {
		p.t.Fatalf("%s: %s", at, how)
	}
}

func (p *place) accounts() (all []string) {
	for _, c := range p.vault.ListByProvider(p.item().Asks[0].ID) {
		all = append(all, c.ID)
	}
	return all
}

func (p *place) uses(tool string) (string, error) {
	p.t.Helper()
	a, err := p.shelf.UseTool(p.t.Context(), "lake", tool, json.RawMessage(`{"name":"Anna","boat":"Anna"}`), func(connectors.Tool) error { return nil })
	return a.Text, err
}

func (p *place) works(tool string) {
	p.t.Helper()
	if text, err := p.uses(tool); err != nil || text != "Done: "+tool {
		p.t.Fatalf("%q %v", text, err)
	}
}

// says is that a tool does not work, and why, in words that have nothing of the sign-in in them.
func (p *place) says(tool, why string) {
	p.t.Helper()
	text, err := p.uses(tool)
	if err == nil || !strings.Contains(err.Error(), why) {
		p.t.Fatalf("%q %v, want %q", text, err, why)
	}
	for _, one := range p.at.Secrets() {
		if strings.Contains(err.Error(), one) {
			p.t.Errorf("a secret is in %q", err)
		}
	}
}

func (p *place) renewed() (n int) {
	for _, one := range p.at.Heard() {
		if one == "/token" {
			n++
		}
	}
	return n
}

// A person signs in there, an agent uses the tools, and what opens the service is nowhere but in one entry that is covered.
func TestAPersonSignsInAndAnAgentUsesTheTools(t *testing.T) {
	p := begin(t)
	before := p.item().Calls()
	if slices.Contains(before, p.at.Login) {
		t.Fatalf("nobody has said yes, and it talks with %v", before)
	}
	address, carries, err := p.k.Begins(t.Context(), p.wants(""), p.door())
	p.must(err)
	if calls := p.item().Calls(); !slices.Contains(calls, p.at.Login) {
		t.Errorf("with the click it talks with %v, and not with %s", calls, p.at.Login)
	}
	if at, how := p.k.Returns(t.Context(), carries, p.at.Yes(t, address).Query(), here); at != "lake" || how != Yes {
		t.Fatal(at, how)
	}
	p.works("find_boat")
	p.works("rent_boat")
	accounts := p.accounts()
	if len(accounts) != 1 || p.whose[accounts[0]] != "anna" || p.vault.ListByProvider(p.item().Asks[0].ID)[0].Label != "Lake" {
		t.Fatalf("%v %v", accounts, p.whose)
	}
	word, err := p.vault.GetValue(accounts[0], connectors.InHand())
	p.must(err)
	if slices.Contains(p.at.Secrets(), word) || slices.Contains(p.at.Shown(), word) {
		t.Error("the account is the key itself, or the service has seen what stands for it")
	}
	if _, err := p.vault.GetValue(accounts[0], connectors.At("https://elsewhere.example/mcp")); err == nil {
		t.Error("the account goes somewhere else")
	}
	b, err := os.ReadFile(filepath.Join(p.dir, "vault.json"))
	p.must(err)
	for _, one := range p.at.Secrets() {
		if strings.Contains(string(b), one) {
			t.Error("a secret can be read in the file of the accounts")
		}
	}
	// A start later it is the same, and nobody had to ask for anything.
	n := p.renewed()
	p.starts()
	p.works("find_boat")
	if p.renewed() != n {
		t.Error("it was renewed although it was good")
	}
}

// Before it ends it is renewed, and everybody who comes meanwhile gets the same.
func TestItIsRenewedOnce(t *testing.T) {
	for _, how := range []string{"before its end", "after its end"} {
		t.Run(how, func(t *testing.T) {
			p := begin(t)
			p.signsIn("")
			n := p.renewed()
			p.mu.Lock()
			p.later = 59*time.Minute + 30*time.Second
			p.mu.Unlock()
			if how == "after its end" {
				p.later = 0
				p.at.KeysEnd()
			}
			var all sync.WaitGroup
			for range 12 {
				all.Go(func() {
					if text, err := p.uses("find_boat"); err != nil || text != "Done: find_boat" {
						t.Errorf("%q %v", text, err)
					}
				})
			}
			// The clock goes on only when the first one has its new key, or each of them would be late.
			all.Wait()
			if got := p.renewed() - n; how == "after its end" && got != 1 || got < 1 {
				t.Errorf("it was renewed %d times", got)
			}
			p.mu.Lock()
			p.later = 0
			p.mu.Unlock()
			p.works("find_boat")
			p.starts() // what came last was written down
			p.works("find_boat")
		})
	}
}

// Two who come at the same moment when it has to be renewed: one asks, and one waits. Who leaves takes nothing with them.
func TestWhoLeavesTakesNothingWithThem(t *testing.T) {
	p := begin(t)
	p.signsIn("")
	word, err := p.vault.GetValue(p.accounts()[0], connectors.InHand())
	p.must(err)
	was, _, err := p.k.Now(t.Context(), word, p.at.At, "")
	p.must(err)
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if now, _, err := p.k.Now(gone, word, p.at.At, was); err == nil && now == was {
		t.Error("it was not renewed")
	}
	now, _, err := p.k.Now(t.Context(), word, p.at.At, was)
	p.must(err)
	if again, _, err := p.k.Now(t.Context(), word, p.at.At, was); err != nil || again != now || now == was {
		t.Errorf("it is another one each time: %v", err)
	}
	if _, _, err := p.k.Now(t.Context(), word, "https://elsewhere.example/mcp", ""); err == nil {
		t.Error("the key goes somewhere else")
	}
	if _, is, err := p.k.Now(t.Context(), "another-account-of-somebody", p.at.At, ""); is || err != nil {
		t.Error("an account that came of no sign-in is taken for one")
	}
}

// When the service ends it, its person signs in again, and it is the same account.
func TestTheServiceEndsIt(t *testing.T) {
	p := begin(t)
	p.signsIn("")
	account := p.accounts()[0]
	p.at.Ends()
	p.says("find_boat", "Lake has ended the sign-in. Its person signs in there again")
	n := p.renewed()
	p.says("find_boat", "has ended the sign-in") // and nobody asks there any more
	p.starts()
	p.says("find_boat", "has ended the sign-in")
	if s, is := p.k.Of(account); !is || !s.Ended || "http://"+s.Host != p.at.Login {
		t.Errorf("%+v %v", s, is)
	}
	if p.renewed() != n {
		t.Error("it is asked for although it is ended")
	}
	p.signsIn(account)
	p.works("find_boat")
	if s, _ := p.k.Of(account); s.Ended || !slices.Equal(p.accounts(), []string{account}) {
		t.Errorf("%+v %v", s, p.accounts())
	}
}

// One that nothing renews ends with its key.
func TestNothingRenewsIt(t *testing.T) {
	p := begin(t)
	p.at.Set(func(d *standin.Does) { d.NoRenew = true })
	p.signsIn("")
	p.works("find_boat")
	p.at.KeysEnd()
	p.says("find_boat", "has ended the sign-in")
}

// Where nobody answers nothing is ended, and it goes on as soon as somebody does.
func TestWhoSignsPeopleInDoesNotAnswer(t *testing.T) {
	p := begin(t)
	p.signsIn("")
	p.at.Set(func(d *standin.Does) { d.Silent = true })
	p.mu.Lock()
	p.later = 59*time.Minute + 30*time.Second
	p.mu.Unlock()
	p.works("find_boat") // it is late, and the key is still good
	p.at.KeysEnd()
	p.says("find_boat", "could not be renewed")
	p.at.Set(func(d *standin.Does) { d.Silent = false })
	p.works("find_boat")
}

// A tool can want more than what the person has allowed. They are asked there for both.
func TestAToolWantsMore(t *testing.T) {
	p := begin(t)
	p.at.Set(func(d *standin.Does) { d.Needs = map[string]string{"rent_boat": "boats:rent"} })
	p.signsIn("")
	account := p.accounts()[0]
	p.works("find_boat")
	p.says("rent_boat", "Lake does not allow this with the sign-in that is there.")
	s, _ := p.k.Of(account)
	if !slices.Equal(s.Wants, []string{"boats:rent"}) || s.Ended {
		t.Fatalf("%+v", s)
	}
	if d := p.k.Asks(p.door(), account); !slices.Equal(d.Scopes, []string{"boats:read", "boats:rent"}) {
		t.Errorf("it asks for %v", d.Scopes)
	}
	p.signsIn(account)
	p.works("rent_boat")
	if s, _ := p.k.Of(account); len(s.Wants) > 0 {
		t.Errorf("%+v", s)
	}
}

// Taken away here, it is ended there too, and nothing of it stays.
func TestItIsTakenAway(t *testing.T) {
	p := begin(t)
	p.signsIn("")
	p.who = "ben"
	p.signsIn("")
	accounts := p.accounts()
	if len(accounts) != 2 || p.at.Live() != 2 {
		t.Fatalf("%v, %d live", accounts, p.at.Live())
	}
	p.must(p.vault.Delete(accounts[0]))
	p.k.End(accounts[0])
	p.k.Close()
	if p.at.Live() != 1 || len(p.vault.ListByProvider(vault.ThereKey)) != 1 || !slices.Contains(p.at.Heard(), "/revoke") {
		t.Errorf("%d live, %v", p.at.Live(), p.at.Heard())
	}
	p.works("find_boat") // that of the other person
	p.who = "anna"
	p.says("find_boat", "")
	// One whose account was taken away when nobody was there to hear it is ended with the next start.
	p.must(p.vault.Delete(accounts[1]))
	p.starts()
	p.k.Close()
	if p.at.Live() != 0 || len(p.vault.ListByProvider(vault.ThereKey)) != 0 {
		t.Errorf("%d live", p.at.Live())
	}
}

// Each person has an account of their own, and comes as the program that is known there already.
func TestASecondPerson(t *testing.T) {
	p := begin(t)
	p.signsIn("")
	p.who = "ben"
	p.says("find_boat", "")
	p.signsIn("")
	p.works("find_boat")
	n := 0
	for _, one := range p.at.Heard() {
		if one == "/register" {
			n++
		}
	}
	if shown := slices.Compact(slices.Sorted(slices.Values(p.at.Shown()))); n != 1 || len(shown) != 1 {
		t.Errorf("registered %d times, %d keys", n, len(shown))
	}
}

// What comes back counts once, for the browser that began it, and not for a connector that is another one since.
func TestTheWayBack(t *testing.T) {
	p := begin(t)
	begins := func() (address, carries string) {
		t.Helper()
		address, carries, err := p.k.Begins(t.Context(), p.wants(""), p.door())
		p.must(err)
		return address, carries
	}
	goes := func(carries string, back url.Values, want string) {
		t.Helper()
		if _, how := p.k.Returns(t.Context(), carries, back, here); how != want {
			t.Errorf("%s, want %s", how, want)
		}
	}
	one, mine := begins()
	_, other := begins()
	back := p.at.Yes(t, one).Query()
	goes("", back, Stranger)
	goes(other, back, Stranger)
	goes(mine, url.Values{"state": {"made-up"}, "code": {"made-up"}}, Stranger)
	goes(mine, back, Yes) // nobody's guess has taken it away
	goes(mine, back, Stranger)

	one, mine = begins()
	goes(mine, p.at.No(t, one).Query(), No)
	one, mine = begins()
	back = p.at.Yes(t, one).Query()
	p.later = BeginLasts
	goes(mine, back, Stranger)
	p.later = 0
	one, mine = begins()
	back = p.at.Yes(t, one).Query()
	p.at.Set(func(d *standin.Does) { d.Silent = true })
	goes(mine, back, Silent)
	p.at.Set(func(d *standin.Does) { d.Silent = false })

	one, mine = begins()
	back = p.at.Yes(t, one).Query()
	n := p.renewed()
	p.must(p.shelf.Remove("lake"))
	goes(mine, back, Changed)
	p.adds("https://another.example/mcp")
	if p.renewed() != n || len(p.accounts()) != 1 {
		t.Errorf("the code went out for a connector that is another one, %v", p.accounts())
	}
}

// Where a service takes only programs that somebody has registered there, the person types one, and it stays for the next one.
func TestAClientThatAPersonTypes(t *testing.T) {
	p := begin(t)
	p.at.Set(func(d *standin.Does) {
		d.Login = func(is map[string]any) { delete(is, "registration_endpoint") }
	})
	d := p.door()
	if !p.k.Types(t.Context(), "lake", d) {
		t.Fatal("nobody is asked for a client")
	}
	if _, _, err := p.k.Begins(t.Context(), p.wants(""), d); err != ErrClient {
		t.Fatal(err)
	}
	p.at.Knows("agenity-at-the-lake", "secret-of-the-lake-4711", home+Back)
	w := p.wants("")
	w.ID, w.Secret = " agenity-at-the-lake ", "secret-of-the-lake-4711"
	address, carries, err := p.k.Begins(t.Context(), w, d)
	p.must(err)
	if strings.Contains(address, w.Secret) {
		t.Error("the secret is in the address")
	}
	if _, how := p.k.Returns(t.Context(), carries, p.at.Yes(t, address).Query(), here); how != Yes {
		t.Fatal(how)
	}
	p.works("find_boat")
	if p.k.Types(t.Context(), "lake", d) {
		t.Error("the next one is asked again")
	}
	p.who = "ben"
	p.signsIn("")
	p.works("find_boat")
}

// Agenity says what it is only where everybody can read it.
func TestTheDocumentOfAgenity(t *testing.T) {
	for _, o := range []Options{{Home: home, Open: true}, {Home: "https://agenity.example", Open: false}, {Open: true}} {
		if _, is := (&Keeper{o: o}).Describes(); is {
			t.Errorf("%+v has one", o)
		}
	}
	is, ok := (&Keeper{o: Options{Home: "https://agenity.example", Open: true}}).Describes()
	if !ok || is["client_id"] != "https://agenity.example"+Document || !slices.Equal(is["redirect_uris"].([]string), []string{"https://agenity.example" + Back}) {
		t.Errorf("%v", is)
	}
}

// A connector moves to another address: the sign-in was for the one before.
func TestTheServiceMoves(t *testing.T) {
	p := begin(t)
	p.signsIn("")
	another := standin.New(t)
	another.Set(func(d *standin.Does) {
		d.Header = func(string) string { return "" }
	})
	p.must(p.shelf.Remove("lake"))
	p.adds(another.At)
	if _, err := p.uses("find_boat"); err == nil {
		t.Error("it works with the sign-in for another service")
	}
	if len(another.Shown()) > 0 {
		t.Error("another service has seen a key")
	}

}
