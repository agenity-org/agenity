package discovery

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/agenity-org/agenity/internal/forge"
)

// Kind is that of a Git service, HTTPError the refusal of its server, and the others are what it says of an account.
type (
	Kind      = forge.Kind
	HTTPError = forge.HTTPError
	Identity  = forge.Identity
	Org       = forge.Org
	Repo      = forge.Repo
)

var (
	ErrOtherServer = forge.ErrOtherServer
	ErrNoAnswer    = forge.ErrNoAnswer
	ErrNameTaken   = forge.ErrNameTaken
)

// Name is what a person calls a git server of this kind.
func Name(kind Kind) string { return forge.Name(kind) }

// Home is the address of a git host without the repository that an account of an earlier version may have there.
func Home(kind Kind, address string) string {
	e, _ := forge.Of(kind)
	return e.Home(address)
}

// API is where the host of an account answers. A token goes nowhere else. It is empty where there is no such host.
func API(kind Kind, address string) string {
	e, _ := forge.Of(kind)
	return e.API(address)
}

// asks sends requests with one token, or with none.
type asks struct {
	kind  Kind
	token string
}

func (a asks) AskAt(ctx context.Context, method, address string, body, out any) error {
	var send io.Reader
	if body != nil {
		text, err := json.Marshal(body)
		if err != nil {
			return err
		}
		send = bytes.NewReader(text)
	}
	return Ask(ctx, a.kind, method, address, a.token, send, out)
}

func (asks) Account() error { return nil }

// At is the server of an account, and the service that answers there.
func At(kind Kind, address, token string) (forge.Service, forge.Server, error) {
	e, _ := forge.Of(kind)
	api := e.API(address)
	if api == "" {
		return nil, forge.Server{}, fmt.Errorf("%w: %s at %s", ErrUnknownProvider, kind, address)
	}
	return e.Service, forge.Server{Asker: asks{kind, token}, Anybody: asks{kind: kind}, Kind: kind, Name: e.Name, Home: e.Home(address), API: api}, nil
}

// lists is the provider for one server.
type lists struct {
	service forge.Service
	at      forge.Server
}

// For is the provider that lists the repositories of one account at its own host.
func For(kind Kind, address string) (DiscoveryProvider, error) {
	service, at, err := At(kind, address, "")
	if err != nil {
		return nil, err
	}
	return lists{service, at}, nil
}

func (l lists) Name() Kind { return l.at.Kind }

func (l lists) Discover(ctx context.Context, token string) (*DiscoveryResult, error) {
	at := l.at
	at.Asker = asks{at.Kind, token}
	me, orgs, err := l.service.Repositories(ctx, at)
	if err != nil {
		return nil, err
	}
	return &DiscoveryResult{Identity: me, Orgs: orgs, FetchedAt: time.Now().UTC()}, nil
}

// Create makes a repository for the person of an account. address is that of the account.
func Create(ctx context.Context, kind Kind, address, token, name string, private bool) (Repo, error) {
	service, at, err := At(kind, address, token)
	if err != nil {
		return Repo{}, err
	}
	return create(ctx, service, at, name, private)
}

func create(ctx context.Context, service forge.Service, at forge.Server, name string, private bool) (Repo, error) {
	made, err := service.Create(ctx, at, name, private)
	if err != nil {
		return Repo{}, err
	}
	if made.CloneURL == "" {
		return Repo{}, fmt.Errorf("%w: it names no address for the new repository", ErrNoAnswer)
	}
	return made, nil
}
