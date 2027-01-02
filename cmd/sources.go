package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/runtimehttp"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/sources/folders"
	"github.com/agenity-org/agenity/internal/sources/port"
	"github.com/agenity-org/agenity/internal/vault"
	"github.com/agenity-org/agenity/internal/webdav"
)

// documentsElsewhere reads what persons have connected: at every connector at which each person signs in for their documents (docs/adr/0050,
// docs/adr/0097), and from the folders of every one that has some (docs/adr/0086).
func documentsElsewhere(ctx context.Context, store persistence.Store, keys *vault.Vault, knows *memory.Keeper, known *people.People, rt *runtime.Runtime) (*sources.Keeper, error) {
	kinds := map[string]sources.Kind{}
	for _, e := range port.All() {
		at, err := e.Opens(Version)
		if err != nil {
			return nil, fmt.Errorf("the connector %s: %w", e.Kind, err)
		}
		kinds[e.Kind] = at
	}
	theirs := runtimehttp.AccountsOfPerson(known, keys)
	is := sources.New(sources.Options{
		Services: folders.Services{On: connectors.Here.DocumentServers, Way: func(service, person string) (webdav.Server, error) {
			return connectors.Here.DocumentsAt(service, theirs(person))
		}},
		Store: store.Sources(), Vault: keys, Memory: knows, Kinds: kinds, Here: connectors.Here.PeopleSignIn,
		Owners: runtimehttp.SourceOwners(known), Rests: runtimehttp.SourcesRest(rt, known),
		Noted: func(what, person string) {
			fmt.Fprintf(os.Stderr, "[sources] %s by %s\n", what, person) // no event: those everybody reads
		},
	})
	if err := is.Settles(ctx); err != nil {
		return nil, err
	}
	knows.Behind(is)
	return is, nil
}
