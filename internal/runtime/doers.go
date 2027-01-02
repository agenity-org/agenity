package runtime

import (
	"strings"

	"github.com/agenity-org/agenity/internal/codemap"
	"github.com/agenity-org/agenity/internal/connectors"
)

// MapTool is the tool that draws the map of the code for the agents of a project (docs/adr/0096). The error says why nobody does, and an
// agent goes on without a map then.
func (r *Runtime) MapTool(project string) (codemap.Drawer, error) {
	return connectors.Here.Mapper(r.Rules().DoneBy(connectors.Map, project))
}

// olderSwitches are those of an agent that an earlier version has saved.
type olderSwitches struct {
	NoGraphify bool `json:"no_graphify,omitempty"`
}

// changesScriptHere is changes.sh, with the folders that the tools of connectors leave in a repository. Each is letters, digits and . _ -
// alone, see connectors.MapGift.
func changesScriptHere() string {
	return strings.Replace(changesScript, "@LEFT@", strings.Join(connectors.Here.Leaves(), " "), 1)
}
