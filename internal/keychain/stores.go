package keychain

import (
	"errors"
	"fmt"
	"net/http"
	"os"

	"github.com/agenity-org/agenity/internal/builtin"
)

// Store keeps secrets. Get says ErrNotFound for one that is not there, and Delete may.
type Store interface {
	Set(key, value string) error
	Get(key string) (string, error)
	Delete(key string) error
}

// Tool opens a store that does not lie on this computer (docs/adr/0102). client says how long a call may take and where it goes.
type Tool interface {
	Opens(address, token string, client *http.Client) Store
}

// Built are the tools that are part of the image.
var Built builtin.Tools[Tool]

// Taken are the places of Agenity itself (own.Place). They stand on the disk in the same field as the ID of a connector, so none has one of
// these.
var Taken = []string{"mounted", "keyring", "folder", "beside"}

// Place is a store of a connector.
type Place struct {
	ID   string // of the connector. It stands on the disk beside what a secret of this store opens
	Name string // as a person reads it
	Store
}

// Elsewhere are the stores beside the keychain of this computer.
type Elsewhere struct {
	// Chosen keeps what is new. Without a Store this computer does.
	Chosen Place
	// Why says why the one that was chosen cannot be asked. Nothing new is kept then: no other place takes it by itself.
	Why error
	// Others are connected too. What was put there before is still found, and nothing new comes in.
	Others []Place
}

// NotKept is a new secret that is kept nowhere, because the store that somebody has chosen cannot be asked or does not take it.
type NotKept struct{ Why error }

func (n NotKept) Error() string { return n.Why.Error() }
func (n NotKept) Unwrap() error { return n.Why }

// All are the secrets of this Agenity, wherever they lie. It asks each time where that is, so a choice holds from the next secret on. Nil is
// for this computer alone.
type All func() Elsewhere

// Now says which stores there are beside this computer.
func (a All) Now() Elsewhere {
	if a == nil {
		return Elsewhere{}
	}
	return a()
}

// places are all stores, the one that keeps what is new first.
func (e Elsewhere) places() []Place {
	all := []Place{{Name: "this computer", Store: Computer()}}
	if e.Chosen.Store != nil {
		all = append([]Place{e.Chosen}, all...)
	}
	return append(all, e.Others...)
}

// Set keeps a secret where somebody has chosen. An older one of this name goes from everywhere else: whoever chooses that place again
// would find it there.
func (a All) Set(key, value string) error {
	now := a.Now()
	if now.Why != nil {
		return NotKept{now.Why}
	}
	all := now.places()
	if err := all[0].Set(key, value); err != nil {
		if now.Chosen.Store != nil {
			return NotKept{err}
		}
		return err
	}
	for _, one := range all[1:] {
		if err := one.Delete(key); err != nil && !errors.Is(err, ErrNotFound) {
			fmt.Fprintf(os.Stderr, "[keychain] an older secret stays in %s: %v\n", one.Name, err)
		}
	}
	return nil
}

// Get finds a secret also where it was put before. One that does not answer may have it, so that is no ErrNotFound.
func (a All) Get(key string) (string, error) {
	now := a.Now()
	no := now.Why
	for i, one := range now.places() {
		is, err := one.Get(key)
		switch {
		case err == nil:
			return is, nil
		case errors.Is(err, ErrNotFound):
		case i == 0: // another one may have an older one
			return "", err
		default:
			no = errors.Join(no, err)
		}
	}
	if no != nil {
		return "", no
	}
	return "", ErrNotFound
}

// Delete takes a secret away from everywhere.
func (a All) Delete(key string) error {
	now := a.Now()
	no, was := now.Why, false
	for _, one := range now.places() {
		if err := one.Delete(key); err == nil {
			was = true
		} else if !errors.Is(err, ErrNotFound) {
			no = errors.Join(no, err)
		}
	}
	if no == nil && !was {
		return ErrNotFound
	}
	return no
}
