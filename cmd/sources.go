package cmd

import (
	"cmp"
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
	"github.com/agenity-org/agenity/internal/sources/microsoft"
	"github.com/agenity-org/agenity/internal/vault"
	"github.com/agenity-org/agenity/internal/webdav"
)

// documentsElsewhere reads what persons have connected: from OneDrive and SharePoint (docs/adr/0050), and from the folders of every
// connector that has some (docs/adr/0086).
//
// A release can carry a registration at Microsoft of its own. It is built in with
//
//	-ldflags "-X github.com/agenity-org/agenity/internal/sources/microsoft.Client=... -X ....Tenant=..."
//
// or set where Agenity runs. Neither is a secret. The two addresses are for a national cloud of Microsoft.
func documentsElsewhere(ctx context.Context, store persistence.Store, keys *vault.Vault, knows *memory.Keeper, known *people.People, rt *runtime.Runtime) (*sources.Keeper, error) {
	at, err := microsoft.New(os.Getenv("CHEPHERD_MICROSOFT_LOGIN"), os.Getenv("CHEPHERD_MICROSOFT_GRAPH"), Version)
	if err != nil {
		return nil, err
	}
	theirs := runtimehttp.AccountsOfPerson(known, keys)
	is := sources.New(sources.Options{
		Services: folders.Services{On: connectors.Here.DocumentServers, Way: func(service, person string) (webdav.Server, error) {
			return connectors.Here.DocumentsAt(service, theirs(person))
		}},
		Store: store.Sources(), Vault: keys, Memory: knows, Kinds: map[string]sources.Kind{microsoft.Name: at},
		Carried: map[string]sources.Registration{microsoft.Name: {Client: cmp.Or(os.Getenv("CHEPHERD_MICROSOFT_CLIENT"), microsoft.Client), Tenant: cmp.Or(os.Getenv("CHEPHERD_MICROSOFT_TENANT"), microsoft.Tenant)}},
		Owners:  runtimehttp.SourceOwners(known), Rests: runtimehttp.SourcesRest(rt, known),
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
