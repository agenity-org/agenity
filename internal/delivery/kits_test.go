package delivery

import (
	"regexp"

	_ "github.com/agenity-org/agenity/connectors"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
)

// allKits are those of a project for which nobody has chosen anything, and toRun how its commands begin.
var (
	allKits = kitstest.All()
	toRun   = allKits.Starts
)

func anyKits(string) kits.Set { return allKits }

// sums are the checksums with which a pipeline takes that program, for x64 and for arm64.
func sums() (all []string) {
	for _, m := range regexp.MustCompile(`sum=([0-9a-f]{64})`).FindAllStringSubmatch(toRun.Pipeline.Fetch("", "x"), -1) {
		all = append(all, m[1])
	}
	return all
}
