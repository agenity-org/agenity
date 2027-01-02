// Package runnertask knows the file of the runner Task: when the check of a project calls it, its file decides what is checked.
// docs/adr/0103-how-a-project-is-built-and-tested-comes-from-connectors.md.
package runnertask

import (
	_ "embed"

	"github.com/agenity-org/agenity/internal/kits"
)

//go:embed connector.yaml
var file []byte

func init() {
	kits.Built.Register(file, &kits.Kit{Part: "task", Rank: 6, Runner: &kits.Runner{Word: "task", Files: []string{"Taskfile.yml", "Taskfile.yaml"}}})
}
