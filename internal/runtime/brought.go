package runtime

import (
	"cmp"
	"strings"
)

// MovesIn is what a lead of this person begins with in a project that ran before it came to Agenity (docs/adr/0056),
// "" when the person has brought nothing. repo is the address of the repository.
type MovesIn func(person, repo string) string

// OnBrought connects whoever keeps that.
func (r *Runtime) OnBrought(page MovesIn) { r.brought.Store(&page) }

// broughtFor is the part of a briefing about it. Only a lead has it, and only the first one: whoever takes the lead over has the
// note of the one before, which knows more by then.
func (r *Runtime) broughtFor(spec SpawnSpec) string {
	page := r.brought.Load()
	if page == nil || spec.Goal == "" || strings.HasPrefix(spec.tookOver, leadHead) || spec.itself {
		return ""
	}
	repo := normalizeRepoURL(spec.RepoURL)
	if repo == "" {
		repo = r.deriveRepoURL(cmp.Or(spec.folder.real, spec.Cwd))
	}
	if repo == "" {
		return ""
	}
	return (*page)(spec.order().Person, repo)
}
