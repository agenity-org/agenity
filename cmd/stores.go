package cmd

import (
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/stores"
)

// toolsHere says what a tool of the image that helps the memory of a project gets beside what its connector has (docs/adr/0100): the
// folder for files of its own, and where the release of this program has the ones that it fetches. An installation names the address of
// such a tool, and the file with its password, by the settings that its connector.yaml has.
func toolsHere(stateDir string) {
	connectors.Here.Own(stores.With{Folder: stateDir, From: func(file string) string { return scanFilesAt(Version) + file }})
}
