package runtime

import (
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
)

// Only the agents of a project that uses a connected tool server hear of its tools.
func TestTheBriefingNamesConnectedTools(t *testing.T) {
	r := planHouse(t)
	connectorstest.Brings(t, "version: agenity.org/v1\nkind: connector\nid: lake\nname: Lake\nabout: Boats.\ngives: [{kind: tools, address: \"https://lake.example.com/mcp\"}]\n")
	hears := func(project string) bool {
		return strings.Contains(r.environmentText(SpawnSpec{Name: "a", Team: project, Cwd: t.TempDir()}), "agenity.find_tools")
	}
	if hears("shop") {
		t.Error("it hears of tools that no project uses")
	}
	ok(t, ruled(t, r).UseIn(t.Context(), "", "shop", "lake", true))
	if !hears("shop") || hears("mill") || hears("") {
		t.Errorf("shop hears of them: %v, mill: %v, who is in none: %v", hears("shop"), hears("mill"), hears(""))
	}
}
