// Package forgetest brings the Git services into a test. One whose folder was taken away leaves out the tests that are
// about it (scripts/without-providers.sh).
package forgetest

import (
	"testing"

	_ "github.com/agenity-org/agenity/connectors" // the services themselves
	"github.com/agenity-org/agenity/internal/forge"
)

// Needs leaves a test out that is about a service which is not there.
func Needs(t testing.TB, kinds ...forge.Kind) {
	t.Helper()
	for _, kind := range kinds {
		if _, there := forge.Of(kind); !there {
			t.Skipf("connectors/%s is not there", kind)
		}
	}
}
