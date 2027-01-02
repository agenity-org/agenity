package signedin

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors/there/standin"
	"github.com/agenity-org/agenity/internal/vault"
)

// What can happen while a browser is on its way, or while a key is fetched there. Nothing is kept then that nobody would take away any more,
// and nothing lives on at the service.

// meanwhile does this once, while the service makes a key.
func (p *place) meanwhile(do func()) {
	once := sync.Once{}
	p.at.Set(func(d *standin.Does) { d.Key = func(map[string]any) { once.Do(do) } })
}

// nearlyOver is the time shortly before the key has to be renewed.
func (p *place) nearlyOver() {
	p.mu.Lock()
	p.later = 59*time.Minute + 30*time.Second
	p.mu.Unlock()
}

// kept is how many accounts and keys there are here, and how many sign-ins live at the service.
func (p *place) kept(kind string) [3]int {
	p.t.Helper()
	p.k.Close()
	return [3]int{len(p.vault.ListByProvider(kind)), len(p.vault.ListByProvider(vault.ThereKey)), p.at.Live()}
}

// The connector is taken away with all its accounts while the code becomes a key, or another one is there in its place.
func TestTheConnectorGoesDuringTheWayBack(t *testing.T) {
	for _, what := range []string{"it is gone", "it is another one"} {
		t.Run(what, func(t *testing.T) {
			p := begin(t)
			address, carries, err := p.k.Begins(t.Context(), p.wants(""), p.door())
			p.must(err)
			back, kind := p.at.Yes(t, address).Query(), p.item().Asks[0].ID
			p.meanwhile(func() {
				p.must(p.shelf.Remove("lake"))
				if what == "it is another one" {
					p.adds("https://another.example/mcp")
				}
			})
			if _, how := p.k.Returns(t.Context(), carries, back, here); how != Changed || p.kept(kind) != [3]int{} {
				t.Errorf("it ends with %q, and there are %v", how, p.kept(kind))
			}
		})
	}
}

// Who has begun it is asked for before the code becomes a key, before that is kept, and when it is.
func TestWhoBeganItIsNotHereAnyMore(t *testing.T) {
	for _, again := range []bool{false, true} {
		for last, what := range []string{"before the code becomes a key", "before the key is kept", "once it is kept"} {
			if again && last == 2 { // whoever takes the account away then ends what has just come
				continue
			}
			p := begin(t)
			kind, account, want := p.item().Asks[0].ID, "", [3]int{}
			if again {
				p.signsIn("")
				account, want = p.accounts()[0], [3]int{1, 1, 1}
			}
			address, carries, err := p.k.Begins(t.Context(), p.wants(account), p.k.Asks(p.door(), account))
			p.must(err)
			fetched, asked := p.renewed(), 0
			_, how := p.k.Returns(t.Context(), carries, p.at.Yes(t, address).Query(), func(person string) bool {
				asked++
				return person == "anna" && asked <= last
			})
			if how != Stranger || asked != last+1 || p.kept(kind) != want {
				t.Errorf("again: %v, not here %s: it ends with %q after %d questions, and there are %v, want %v", again, what, how, asked, p.kept(kind), want)
			}
			if last == 0 && p.renewed() != fetched {
				t.Errorf("again: %v: the code was sent", again)
			}
			if again {
				p.works("find_boat") // with the sign-in that she had
			}
		}
	}
}

// The account is taken away while its key is renewed: nothing of it stays, here or there.
func TestItIsTakenAwayDuringARenewal(t *testing.T) {
	p := begin(t)
	p.signsIn("")
	account, kind := p.accounts()[0], p.item().Asks[0].ID
	p.nearlyOver()
	p.meanwhile(func() {
		p.must(p.vault.Delete(account))
		p.k.End(account)
	})
	_, _ = p.uses("find_boat")
	if p.kept(kind) != [3]int{} {
		t.Errorf("there are %v", p.kept(kind))
	}
	if text, err := p.uses("find_boat"); err == nil {
		t.Errorf("it works: %q", text)
	}
}

// The store cannot be written while a key is renewed. It goes on, and once the store can be written again a start finds the key.
func TestTheStoreCannotBeWritten(t *testing.T) {
	p := begin(t)
	p.signsIn("")
	p.nearlyOver()
	file := filepath.Join(p.dir, "vault.json")
	p.must(os.Chmod(file, 0o400))
	p.must(os.Chmod(p.dir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(p.dir, 0o700) })
	p.works("find_boat")
	p.works("find_boat")
	p.must(os.Chmod(p.dir, 0o700))
	p.must(os.Chmod(file, 0o600))
	_, err := p.vault.SetFor("", "else", "else", "", "made-up-and-long-enough", nil, func(string) error { return nil })
	p.must(err)
	p.starts()
	p.works("find_boat")
}

// Somebody signs in again while the sign-in before is renewed: the new one counts, whichever is later.
func TestASignInAgainDuringARenewal(t *testing.T) {
	p := begin(t)
	p.signsIn("")
	account := p.accounts()[0]
	address, carries, err := p.k.Begins(t.Context(), p.wants(account), p.k.Asks(p.door(), account))
	p.must(err)
	back := p.at.Yes(t, address).Query()
	p.nearlyOver()
	p.k.mu.Lock() // the clock of the test has gone on, and a sign-in has ten minutes
	p.k.begun[carries].until = p.k.begun[carries].until.Add(2 * time.Hour)
	p.k.mu.Unlock()
	var all sync.WaitGroup
	all.Go(func() { _, _ = p.uses("find_boat") })
	all.Go(func() {
		if _, how := p.k.Returns(t.Context(), carries, back, here); how != Yes {
			t.Errorf("it ends with %s", how)
		}
	})
	all.Wait()
	p.works("find_boat")
	if len(p.accounts()) != 1 || len(p.vault.ListByProvider(vault.ThereKey)) != 1 {
		t.Errorf("%v", p.accounts())
	}
	p.starts()
	p.works("find_boat")
}
