package connectors

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/agenity-org/agenity/internal/sources/port"
	"github.com/agenity-org/agenity/internal/webdav"
)

// A connected service can have folders with documents (docs/adr/0086). Who has chosen which of them, and what was read there, is kept by
// internal/sources; here is the way to it.

type documents struct{ service }

func (d documents) way() webdav.Server {
	return webdav.Server{Address: d.address, Key: d.key, Client: d.client}
}

// Names asks for what lies in the folder at the address.
func (d documents) Names(ctx context.Context) (names []string, err error) {
	all, err := d.way().List(ctx, "/")
	var no webdav.Status
	var why interface { // the way there can know better why, see internal/places
		error
		ForPerson() string
	}
	switch {
	case errors.As(err, &why):
		return nil, why
	case errors.As(err, &no):
		return nil, statusError{d.name, no.Code}
	case errors.Is(err, webdav.ErrWords), errors.Is(err, webdav.ErrFile), errors.Is(err, webdav.ErrPath):
		return nil, fmt.Errorf("%s answers something that Agenity does not understand", d.name)
	case err != nil:
		return nil, fmt.Errorf("%s does not answer", d.name)
	}
	for _, e := range all {
		names = append(names, e.Name())
	}
	return names, nil
}

// DocumentServer is a service with documents that is switched on.
type DocumentServer struct {
	ID        string // of its connector, and of the service behind it where that has one of its own
	Connector string
	Name      string
}

var (
	// ErrNotOn says that a service is switched off, is not set up yet, or is not there any more.
	ErrNotOn = errors.New("this service is switched off, or it is not there any more")
	// ErrNoAccount says that who asks has given no account for where this service is.
	ErrNoAccount = errors.New("this service needs an account")
)

// DocumentServers are all that are switched on.
func (s *Shelf) DocumentServers() (all []DocumentServer) {
	for _, it := range s.All() {
		for _, g := range it.Gives {
			if g.Kind == Documents && !g.ByPerson() && it.Is(g) {
				all = append(all, DocumentServer{it.idOf(g), it.ID, g.Name})
			}
		}
	}
	return all
}

// DocumentsIn are the IDs of those of one connector, also of those that are switched off. gift is one of its services, "" for all.
func (it Item) DocumentsIn(gift string) (ids []string) {
	for _, g := range it.Gives {
		if g.Kind == Documents && !g.ByPerson() && (gift == "" || g.ID == gift) {
			ids = append(ids, it.idOf(g))
		}
	}
	return ids
}

// DocumentsByPerson are those of one connector at which each person signs in, by whether sites belong to it. gift is as in DocumentsIn.
func (it Item) DocumentsByPerson(gift string) (sites []bool) {
	for _, g := range it.Gives {
		if g.ByPerson() && (gift == "" || g.ID == gift) {
			sites = append(sites, g.Documents.Sites)
		}
	}
	return sites
}

// PeopleSignIn says how a place of documents is called at which each person signs in, and whether it is switched on: for what is theirs, or for
// sites too. kind is the id of its connector.
func (s *Shelf) PeopleSignIn(kind string, sites bool) (name string, on bool) {
	e, there := port.Of(kind)
	it, is := s.Get(kind)
	if !there || !is {
		return cmp.Or(e.Name, kind), false
	}
	return e.Name, slices.ContainsFunc(it.Gives, func(g Gift) bool { return g.ByPerson() && g.Documents.Sites == sites && it.Is(g) })
}

// DocumentsAt is the way to the folders of a service. theirs gives the account of whoever looks there, for the address to which it goes:
// what somebody finds is what their own account opens, and never what that of somebody else does.
func (s *Shelf) DocumentsAt(server string, theirs func(kind string, to To) string) (webdav.Server, error) {
	for _, it := range s.All() {
		for _, g := range it.Gives {
			if g.Kind != Documents || g.ByPerson() || !it.Is(g) || it.idOf(g) != server {
				continue
			}
			if it.mine = theirs; theirs == nil { // without one it would be that of anybody
				return webdav.Server{}, ErrNoAccount
			}
			at, err := s.called(it, g)
			if errors.Is(err, errUnset) {
				return webdav.Server{}, ErrNotOn
			}
			if err != nil {
				return webdav.Server{}, err
			}
			if at.account() == "" && it.needs(g) {
				return webdav.Server{}, ErrNoAccount
			}
			return documents{at}.way(), nil
		}
	}
	return webdav.Server{}, ErrNotOn
}
