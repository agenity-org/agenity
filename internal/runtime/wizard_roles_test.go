package runtime

import (
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/roles"
)

// Only the roles that ship changes are told to do so. The card knows all roles of the
// wizard.
func TestTheBriefingKnowsTheRolesOfTheWizard(t *testing.T) {
	store, err := roles.NewStore(t.TempDir())
	ok(t, err)
	all, err := store.List()
	ok(t, err)
	ships := "generalist full-stack-developer frontend-developer backend-developer devops-sre"
	unknown := "general-purpose"
	for _, role := range all {
		text, list := roleGuidance(role.ID), roleSkillChecklist(role.ID)
		if got, want := strings.Contains(text, "SHIP CONCRETE CHANGES"), slices.Contains(strings.Fields(ships), role.ID); got != want {
			t.Errorf("%s is told to ship changes: %v, want %v", role.ID, got, want)
		}
		if got, want := strings.Contains(list, "Commit + push"), slices.Contains(strings.Fields(ships), role.ID); got != want {
			t.Errorf("the list of %s says to commit: %v, want %v", role.ID, got, want)
		}
		if can := capabilitiesForRole(role.ID); slices.Contains(can, unknown) {
			t.Errorf("the card of %s says %v", role.ID, can)
		}
	}
	for role, word := range map[string]string{"tech-lead": "architect", "architect": "architect", "qa-engineer": "FIND DEFECTS"} {
		if text := roleGuidance(role); !strings.Contains(text, word) {
			t.Errorf("%s: %s", role, text)
		}
	}
}
