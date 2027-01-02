package discovery

import (
	"testing"

	"github.com/agenity-org/agenity/internal/forge"
)

const (
	KindGitHub    Kind = "github"
	KindGitLab    Kind = "gitlab"
	KindBitbucket Kind = "bitbucket"
	KindGitea     Kind = "gitea"
)

// needs leaves a test out when the folder of its service was taken away.
func needs(t *testing.T, kind Kind) forge.Service {
	t.Helper()
	e, there := forge.Of(kind)
	if !there {
		t.Skipf("connectors/%s is not there", kind)
	}
	return e.Service
}

// serverAt is one that answers at this address itself.
func serverAt(kind Kind, api, token string) forge.Server {
	return forge.Server{Asker: asks{kind, token}, Anybody: asks{kind: kind}, Kind: kind, API: api}
}
