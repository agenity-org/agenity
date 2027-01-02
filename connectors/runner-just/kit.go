// Package runnerjust knows the commands of a project that has a justfile. docs/adr/0103-how-a-project-is-built-and-tested-comes-from-connectors.md.
package runnerjust

import (
	"embed"
	"regexp"

	"github.com/agenity-org/agenity/internal/kits"
)

//go:embed connector.yaml
var file []byte

//go:embed locks
var files embed.FS

func init() {
	kits.Built.Register(file, &kits.Kit{Part: "just", Rank: 1, Files: files, Runner: &kits.Runner{
		Word: "just", Call: "just ", Files: []string{"justfile", "Justfile", ".justfile", ".Justfile"}, Tool: &kits.Tool{Name: "just", Version: "1"},
		Named: kits.NamedBy(regexp.MustCompile(`(?m)^@?([A-Za-z_][A-Za-z0-9_-]*)(?:[ \t]+[^:\n]*)?:(?:[^=]|$)`)),
	}})
}
