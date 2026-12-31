package runtime

import (
	"testing"
)

// The first lead of a project that ran before begins with what its person has brought, on every program. Nobody else gets it.
func TestOnlyTheFirstLeadBeginsWithWhatWasBrought(t *testing.T) {
	r := &Runtime{}
	lead := SpawnSpec{Name: "lead", Role: "worker", Team: "kettle", For: "ada", Goal: "Go on where we stopped.", RepoURL: "https://git.example.org/ada/kettle.git"}
	if got := r.broughtFor(lead); got != "" {
		t.Errorf("before anybody keeps something it begins with %q", got)
	}
	r.OnBrought(func(person, repo string) string {
		if repo != normalizeRepoURL("https://git.example.org/ada/kettle") {
			t.Errorf("it asks about %q", repo)
		}
		if person != "ada" {
			return ""
		}
		return "## What Ada has brought\n\nThe totals are missing.\n\n"
	})
	lead.brought = r.broughtFor(lead)
	for _, program := range []string{"claude-code", "codex", "opencode"} {
		lead.AgentSlug = program
		all := ""
		if program == "claude-code" {
			all = briefingOf(t, lead)
		}
		for _, text := range briefingFiles(lead, nil, "", false) {
			all += text
		}
		says(t, all, "Go on where we stopped.", "The totals are missing.")
	}
	for who, change := range map[string]func(*SpawnSpec){
		"an agent without a goal":     func(s *SpawnSpec) { s.Goal = "" },
		"whoever takes the lead over": func(s *SpawnSpec) { s.tookOver = leadHead + "The note." },
		"the lead of somebody else":   func(s *SpawnSpec) { s.For = "grace" },
		"Agenity itself":              func(s *SpawnSpec) { s.itself = true },
	} {
		spec := lead
		change(&spec)
		if got := r.broughtFor(spec); got != "" {
			t.Errorf("%s begins with %q", who, got)
		}
	}
}
