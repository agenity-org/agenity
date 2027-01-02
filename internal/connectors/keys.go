package connectors

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/keychain"
)

// KeysGift is a safe for secrets: for the keys and secrets of automations, and for what opens what a person has noted for themselves. The
// accounts of the connectors do not lie there, and among them is the one that opens the safe.
type KeysGift struct{}

func (*KeysGift) check(id string) error {
	if slices.Contains(keychain.Taken, id) {
		return fmt.Errorf("%q is a place of Agenity itself. Give the connector another id", id)
	}
	return nil
}

// keysTime is how long one of them has for an answer.
const keysTime = 10 * time.Second

// Keeps says where secrets lie beside this computer, for what was chosen, see Doer. Nobody, and no choice, is this computer.
func (s *Shelf) Keeps(chosen string) (now keychain.Elsewhere) {
	for _, it := range s.CanDo(Keys) {
		for _, g := range it.Gives {
			if g.Kind != Keys || it.ID == chosen || !it.Is(g) {
				continue
			}
			if one, err := s.keysOf(it, g); err == nil { // else nobody has connected it
				now.Others = append(now.Others, keychain.Place{ID: it.ID, Name: it.Name, Store: one})
			}
		}
	}
	if chosen == "" || chosen == builtin.Nobody {
		return now
	}
	it, g, err := s.Doer(Keys, chosen)
	if err == nil {
		now.Chosen = keychain.Place{ID: it.ID, Name: it.Name}
		now.Chosen.Store, err = s.keysOf(it, g)
	}
	if err != nil {
		now.Chosen.Store, now.Why = nil, err
	}
	return now
}

func (s *Shelf) keysOf(it Item, g Gift) (keychain.Store, error) {
	at, err := s.called(it, g)
	switch {
	case errors.Is(err, errUnset):
		return nil, fmt.Errorf("the address of %s is missing", it.Name)
	case err != nil:
		return nil, err
	case it.needs(g) && !s.hasAccount(it, g, at):
		return nil, fmt.Errorf("%s has no account", it.Name)
	}
	if g.By != ByAdapter { // for the others a container starts first
		at.client.Timeout = keysTime
	}
	if g.Form == FormImage {
		tool, _ := keychain.Built.Of(it.ID) // it is there, see checkGift
		return tool.Opens(at.address, at.key, at.client), nil
	}
	return keyService{at}, nil
}

// keyService is a safe of somebody else: three calls with JSON, see docs/PLUGINS.md.
type keyService struct{ service }

var _ KeyService = keyService{}

type aKey struct {
	Value *string `json:"value"`
}

func (k keyService) calls(method, key string, body, into any) error {
	_, err := k.asks(context.Background(), method, "/keys/"+url.PathEscape(key), nil, body, into)
	if no := (statusError{}); errors.As(err, &no) && no.status == http.StatusNotFound && method != http.MethodPut {
		return keychain.ErrNotFound
	}
	return err
}

func (k keyService) Set(key, value string) error {
	return k.calls(http.MethodPut, key, aKey{&value}, nil)
}

func (k keyService) Get(key string) (string, error) {
	var is aKey
	if err := k.calls(http.MethodGet, key, nil, &is); err != nil {
		return "", err
	}
	if is.Value == nil {
		return "", fmt.Errorf("%s answers something that Agenity does not understand", k.name)
	}
	return *is.Value, nil
}

func (k keyService) Delete(key string) error { return k.calls(http.MethodDelete, key, nil, nil) }

// triesKeys puts a secret there that opens nothing, reads it and takes it away.
func triesKeys(name string, in keychain.Store) error {
	key, value := "agenity.try."+rand.Text(), rand.Text()
	if err := in.Set(key, value); err != nil {
		return err
	}
	back, err := in.Get(key)
	gone := in.Delete(key)
	switch {
	case err != nil && !errors.Is(err, keychain.ErrNotFound):
		return err
	case back != value:
		return fmt.Errorf("%s does not give back what it got", name)
	case gone != nil && !errors.Is(gone, keychain.ErrNotFound):
		return gone
	}
	if _, err := in.Get(key); !errors.Is(err, keychain.ErrNotFound) {
		return fmt.Errorf("%s still has what was taken away", name)
	}
	return nil
}
