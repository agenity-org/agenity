package cmd

import (
	"strconv"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/apart"
)

// The chart says on which step of record 0094 it counts. An image from before does not know the word, and one that keeps less
// says so: in both cases there is no way out.
func TestTheWayOutStartsOnlyWithAnImageThatKeepsEnough(t *testing.T) {
	was, door, own := wayOutApart, wayOutDoor.From, wayOutKnows.TokenFile
	t.Cleanup(func() { wayOutApart, wayOutDoor.From, wayOutKnows.TokenFile = was, door, own })
	starts := func(step int) string {
		if err := wayOutCmd.Flags().Parse([]string{"--from=system:serviceaccount:acme:agenity", "--own=" + t.TempDir() + "/token", "--apart=" + strconv.Itoa(step)}); err != nil {
			t.Fatal(err)
		}
		return runWayOut().Error() // there is no token, so none begins here
	}
	if why := starts(apart.Holds + 1); !strings.Contains(why, "Take a newer image") {
		t.Errorf("with a step that it does not keep: %s", why)
	}
	if why := starts(apart.Holds); !strings.Contains(why, "--own") {
		t.Errorf("with the one that it keeps: %s", why)
	}
}
