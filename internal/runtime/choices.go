package runtime

import (
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/agenity-org/agenity/internal/register"
)

// Choices is what an agent can be made of here and now: the registers, with what this
// installation has of them. No key is in it, only the names that a person gave to them.
type Choices struct {
	Programs  []ProgramChoice  `json:"programs"`
	Providers []ProviderChoice `json:"providers"`
	Places    []PlaceChoice    `json:"places"`
	Skills    []SkillChoice    `json:"skills"`
	Problems  []string         `json:"problems,omitempty"`

	setup Setup // where the person lets agents run
}

// ProgramChoice is a program, and over which interface it can use which provider.
type ProgramChoice struct {
	register.Program
	Installed bool              `json:"installed"`
	Providers map[string]string `json:"providers"`
}

// ProviderChoice is a source of models with the accounts that are stored for it.
type ProviderChoice struct {
	register.Provider
	Accounts []AccountChoice `json:"accounts"`
}

// PlaceChoice is a place with the accounts that are stored for it.
type PlaceChoice struct {
	register.Place
	Accounts []AccountChoice `json:"accounts,omitempty"`
}

// AccountChoice is a stored key or sign-in.
type AccountChoice struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// SkillChoice is a skill of the library: a text that says how a kind of work is done well.
type SkillChoice struct {
	ID   string `json:"id"`
	What string `json:"what"`
}

// Choices reads the registers and the library.
func (r *Runtime) Choices() Choices {
	set := register.Current()
	c := Choices{Programs: []ProgramChoice{}, Providers: []ProviderChoice{}, Places: []PlaceChoice{}, Skills: r.skillChoices(), Problems: set.Problems, setup: r.Setup()}
	for _, p := range set.Programs {
		one := ProgramChoice{Program: p, Installed: r.installed(p), Providers: map[string]string{}}
		for _, s := range set.Providers {
			if via := register.Fits(p, s); via != "" {
				one.Providers[s.ID] = via
			}
		}
		c.Programs = append(c.Programs, one)
	}
	for _, s := range set.Providers {
		c.Providers = append(c.Providers, ProviderChoice{s, r.accountsOf(s.Account)})
	}
	for _, p := range set.Places {
		c.Places = append(c.Places, PlaceChoice{p, r.accountsOf(p.Account)})
	}
	return c
}

func (r *Runtime) accountsOf(kind string) []AccountChoice {
	all := []AccountChoice{}
	if kind == "" {
		return all
	}
	if r.vault != nil {
		for _, a := range r.vault.ListByProvider(kind) {
			all = append(all, AccountChoice{a.ID, a.Label})
		}
	}
	if keyOfInstallation(kind) != "" {
		all = append(all, AccountChoice{ofInstallation(kind), "The key of this installation"})
	}
	if kind == claudeSignInFile.From && hostOAuthCredsPath(claudeSignInFile) != "" {
		all = append(all, AccountChoice{hostAccount, "The sign-in of this machine"})
	}
	return all
}

// installed says whether an agent finds the program. The image of the containers has them all.
func (r *Runtime) installed(p register.Program) bool {
	if !r.sharedHome() {
		return true
	}
	if _, err := exec.LookPath(p.Command.Binary); err == nil {
		return true
	}
	_, err := exec.LookPath(filepath.Base(p.Command.Binary))
	return err == nil
}

// ForAgents leaves out what no agent can choose: programs that are not here or have no
// source of models with an account, sources without an account, and places that are not ready
// or where the person lets no agent run.
// A model has the name there with which an agent is started: source/model.
func (c Choices) ForAgents() Choices {
	out := Choices{Programs: []ProgramChoice{}, Providers: []ProviderChoice{}, Places: []PlaceChoice{}, Skills: c.Skills}
	usable := map[string]bool{}
	for _, s := range c.Providers {
		if len(s.Accounts) > 0 && (s.Speech == nil || len(s.Models) > 0) { // what only listens and speaks is for the page
			s.Speech = nil
			usable[s.ID] = true
			if _, own := s.Offers[register.Own]; !own {
				s.Models = slices.Clone(s.Models)
				for i := range s.Models {
					s.Models[i].ID = s.ID + "/" + s.Models[i].ID
				}
			}
			s.Offers, s.Env, s.GetKey = nil, "", ""
			out.Providers = append(out.Providers, s)
		}
	}
	for _, p := range c.Programs {
		fits := map[string]string{}
		for id, via := range p.Providers {
			if usable[id] {
				fits[id] = via
			}
		}
		if p.Installed && !p.Hidden && len(fits) > 0 {
			p.Providers = fits
			out.Programs = append(out.Programs, p)
		}
	}
	for _, p := range c.Places {
		if p.Ready && c.setup.MayRunIn(p.Place) && (p.Account == "" || len(p.Accounts) > 0) {
			out.Places = append(out.Places, p)
		}
	}
	return out
}
