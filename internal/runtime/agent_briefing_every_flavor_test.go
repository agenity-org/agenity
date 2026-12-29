package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/ptyhost/agentcatalog"
)

// Every agent type of the catalog gets a briefing with its team and role, in its own context
// file when it has one and in ~/.claude/CLAUDE.md when it has none. #742 skipped the second group.
func TestEveryCatalogFlavorGetsABriefing(t *testing.T) {
	for _, slug := range agentcatalog.AllSlugs() {
		t.Run(slug, func(t *testing.T) {
			home := t.TempDir()
			spec := SpawnSpec{Name: "a1", AgentSlug: slug, Team: "team-x", Role: "worker"}
			materializeAgentBriefing(spec, home, nil)

			rel := flavorContextFile(slug)
			if rel == "" {
				rel = filepath.Join(".claude", "CLAUDE.md")
			}
			body, err := os.ReadFile(filepath.Join(home, rel))
			if err != nil {
				t.Fatalf("%s has no briefing: %v", slug, err)
			}
			for _, want := range []string{"team-x", "worker"} {
				if !strings.Contains(string(body), want) {
					t.Errorf("%s: %s does not name %s", slug, rel, want)
				}
			}
		})
	}
}

// materializeAgentBriefing puts the files of a briefing into a plain folder.
func materializeAgentBriefing(spec SpawnSpec, home string, peers []PeerBrief) {
	(&Runtime{}).giveFiles("test", spec.Name, home, briefingFiles(spec, peers, "", false))
}
