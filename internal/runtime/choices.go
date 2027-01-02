package runtime

import (
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/register"
)

// Choices is what an agent can be made of here and now: the registers, with what this
// installation has of them. No key is in it, only the names that a person gave to them.
type Choices struct {
	Programs  []ProgramChoice  `json:"programs"`
	Providers []ProviderChoice `json:"providers"`
	Places    []PlaceChoice    `json:"places"`
	Roles     []RoleChoice     `json:"roles"`
	Skills    []SkillChoice    `json:"skills"`
	Problems  []string         `json:"problems,omitempty"`
	Lead      *Choice          `json:"lead,omitempty"` // what a person has chosen for the role Tech Lead, see role_model.go

	setup  Setup // where the person lets agents run
	marked bool  // a model that is paid by use is marked for Agenity itself, and can be asked
}

// ProgramChoice is a program, and over which interface it can use which provider.
type ProgramChoice struct {
	register.Program
	Installed bool              `json:"installed"`
	Providers map[string]string `json:"providers"`
	// Waits is a sentence for people about why no agent can choose it here, although it is here.
	Waits string `json:"waits,omitempty"`

	held bool // beside Claude Code: Agenity itself can run on it, see itself_programs.go
}

// ProviderChoice is a source of models with the accounts that are stored for it.
type ProviderChoice struct {
	register.Provider
	Accounts []AccountChoice `json:"accounts"`
}

// PlaceChoice is a place with the accounts that are stored for it. In it Ready says that an
// agent can start there now, and PerHour is what the computer of one agent costs.
type PlaceChoice struct {
	register.Place
	Accounts []AccountChoice `json:"accounts,omitempty"`
	// Missing is a sentence for people about why no agent can start there, and Code the same
	// for programs: see the codes in internal/places.
	Missing string `json:"missing,omitempty"`
	Code    string `json:"code,omitempty"`
	// ByItself is a sentence about who goes there without anybody choosing it.
	ByItself string `json:"by_itself,omitempty"`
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

// Choices reads the registers and the library. The accounts are those that the work of this order may run on.
func (r *Runtime) Choices(by Order) Choices {
	set, setup := register.Current(), r.Setup()
	setup.Itself = setup.itselfOf(by.Person)
	c := r.modelsFor(by)
	c.Roles, c.Skills, c.Problems, c.setup, c.marked = r.roleChoices(by.Team), r.skillChoices(), set.Problems, setup, r.asksItself() && len(r.paidSpeakers(isMarked, by)) > 0
	if i := slices.IndexFunc(c.Roles, func(one RoleChoice) bool { return one.ID == TechLead }); i >= 0 {
		c.Lead = c.Roles[i].RunsOn
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for _, p := range set.Places {
		one := PlaceChoice{Place: p, Accounts: r.accountsOf(p.Account)}
		if p.ID == here && setup.apart {
			one.Ready, one.Missing = false, r.besideNobody("")+"."
		} else if p.ID == here && r.sharedHome() {
			one.ByItself = besideMeans + " Whoever runs the installation has set that with AGENITY_AGENTS_BESIDE."
		} else if p.ID != here {
			one.Missing, one.Code = r.farOffer(ctx, p.ID, one.Accounts)
			one.Ready = p.Ready && one.Missing == ""
			var brought bool
			one.PerHour, brought = r.farPlace(p.ID)
			one.Brought = p.Brought || brought
			one.ByItself = r.whoGoesTo(p.ID)
		}
		c.Places = append(c.Places, one)
	}
	far := slices.ContainsFunc(c.Places, func(p PlaceChoice) bool { return p.ID != "here" && p.Ready })
	for i, p := range c.Programs { // the containers in the other places have it
		c.Programs[i].Installed = p.Installed || far && runsElsewhere(p.Program)
	}
	return c
}

// modelsFor is the part of Choices that says on what the work of this order can run.
func (r *Runtime) modelsFor(by Order) Choices {
	set := register.Current()
	c := Choices{Programs: []ProgramChoice{}, Providers: []ProviderChoice{}, Places: []PlaceChoice{}}
	for _, p := range set.Programs {
		one := ProgramChoice{Program: p, Installed: r.installed(p), Providers: map[string]string{}, held: r.canBeHeld(p)}
		if r.apart() && !runsElsewhere(p) {
			one.Waits = r.besideNobody(p.ID) + "."
		}
		for _, s := range set.Providers {
			if via := register.Fits(p, s); via != "" {
				one.Providers[s.ID] = via
			}
		}
		c.Programs = append(c.Programs, one)
	}
	for _, s := range set.Providers {
		c.Providers = append(c.Providers, ProviderChoice{s, r.accountsFor(s.Account, by)})
	}
	return c
}

// ownCluster is whether a place is the cluster of this installation, where each agent has a
// container of its own, and whether an agent on Claude finds a sign-in there. apart: each account has one that is
// for the cluster only.
func (r *Runtime) ownCluster(place string) (is, signIns, apart bool) {
	r.mu.Lock()
	p := r.far.places[place]
	r.mu.Unlock()
	return p.Brought && !p.Stranger, p.SignIns && (p.Apart || r.claudeApart()), p.SignIns && p.Apart
}

// keepsSignIn says whether that cluster has a place for the sign-in of a program that signs in itself. Where all
// accounts share one, it is there for Claude only.
func (r *Runtime) keepsSignIn(place, slug string) bool {
	_, signIns, apart := r.ownCluster(place)
	of := signerFor(slug)
	return of != nil && signIns && (apart || of == claudeSigns)
}

// whoGoesTo says it for people, "" of a place where nobody goes by itself.
func (r *Runtime) whoGoesTo(place string) string {
	const lost = " When its computer breaks, what an agent there has not sent to the Git server is lost"
	const rest = lost + ", so without a repository it stays in this installation."
	const yourself = "the cluster has no storage from which several containers can read one sign-in of theirs. If you choose this place for one all the same, you sign in in its terminal."
	switch is, signIns, apart := r.ownCluster(place); {
	case !is:
		return ""
	case r.apart(): // see apart.go
		says := "Every agent works there, in a container of its own. One on " + makersBut(nil, " or ") + " asks for a sign-in in its terminal until somebody has signed in to its account there."
		if apart {
			says += " All agents of one account run on one computer of the cluster."
		}
		return says + lost + ": all of its work when it has no repository."
	case apart:
		return "New agents go there by themselves, so none takes the memory of another. One on " + makersBut(nil, " or ") + " goes there when you have signed in to its account there, once for each account. Until then it works in this installation. " +
			"All agents of one account run on one computer of the cluster." + rest
	case signIns:
		return "New agents go there by themselves, so none takes the memory of another. Agents on " + makersBut(claudeSigns, " and ") + " stay in this installation: " + yourself + rest
	}
	return "New agents on OpenCode go there by themselves, so none takes the memory of another. Agents on " + makersBut(nil, " and ") + " stay in this installation: " + yourself + rest
}

// PlaceFor is where an agent starts when nobody names a place: in the cluster of this installation
// when it needs nobody to sign in there, else here when agents may run here and its program is
// here, else in the first other place that takes it.
func (r *Runtime) PlaceFor(slug string) string {
	program, _ := register.Current().Program(slug)
	all := r.Choices(Order{}).ForAgents().Places
	if !runsElsewhere(program) {
		return ""
	}
	for _, p := range all {
		if is, _, _ := r.ownCluster(p.ID); is && (program.AnySource || r.keepsSignIn(p.ID, program.ID)) {
			return p.ID
		}
	}
	if r.installed(program) && slices.ContainsFunc(all, func(p PlaceChoice) bool { return p.ID == "here" }) {
		return ""
	}
	for _, p := range all {
		if p.ID != "here" {
			return p.ID
		}
	}
	return ""
}

// OnlyElsewhere says whether a program cannot run in this installation: it is not here, or no agent
// may run here.
func (r *Runtime) OnlyElsewhere(slug string) bool {
	program, _ := register.Current().Program(slug)
	return runsElsewhere(program) && (!r.installed(program) || !slices.ContainsFunc(r.Choices(Order{}).ForAgents().Places, func(p PlaceChoice) bool { return p.ID == "here" }))
}

// accountsFor are those of them on which the work of this order may run.
func (r *Runtime) accountsFor(kind string, by Order) []AccountChoice {
	return slices.DeleteFunc(r.accountsOf(kind), func(a AccountChoice) bool { return !r.MayRunOn(a.ID, by) })
}

func (r *Runtime) accountsOf(kind string) []AccountChoice {
	all := []AccountChoice{}
	if kind == "" {
		return all
	}
	if kind == claudeAccountKind {
		for _, a := range r.ClaudeAccounts() {
			all = append(all, AccountChoice{a.ID, a.Label})
		}
	} else if kind == codexSigns.kind {
		for _, a := range r.chatGPTAccounts() {
			all = append(all, AccountChoice{a.ID, a.Label})
		}
	} else if r.vaultNow() != nil {
		for _, a := range r.vaultNow().ListByProvider(kind) {
			all = append(all, AccountChoice{a.ID, a.Label})
		}
	}
	if KeyOfInstallation(kind, connectors.InHand()) != "" {
		all = append(all, AccountChoice{ofInstallation(kind), "The key of this installation"})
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
	out := Choices{Programs: []ProgramChoice{}, Providers: []ProviderChoice{}, Places: []PlaceChoice{}, Roles: c.Roles, Skills: c.Skills} // whoever reads this leads already
	usable := map[string]bool{}
	for _, s := range c.Providers {
		if len(s.Accounts) > 0 && (s.Speech == nil || len(s.Models) > 0) { // what only listens and speaks is for the page
			s.Speech, s.Plan = nil, nil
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
		if p.Installed && !p.Hidden && p.Waits == "" && len(fits) > 0 {
			p.Providers = fits
			out.Programs = append(out.Programs, p)
		}
	}
	for _, p := range c.Places {
		if p.Ready && c.setup.MayRunIn(p.Place) && (p.Account == "" || len(p.Accounts) > 0) {
			p.Address, p.GetKey = "", ""
			out.Places = append(out.Places, p)
		}
	}
	return out
}

// Choice is a program with a model, and there is an account for it.
type Choice struct {
	Program string `json:"program,omitempty"` // "" where the daemon asks the model itself, see itself_choice.go
	Model   string `json:"model"`
}

// WhoLeads is on what a lead begins when nobody chose: the page has the same rule (leadOn in
// web/src/lib/register.js).
func (c Choices) WhoLeads() (Choice, bool) {
	if c.Lead != nil {
		has := false
		c.each(func(_ ProgramChoice, _ string, _ register.Model, is Choice) { has = has || is == *c.Lead })
		if has {
			return *c.Lead, true
		}
	}
	return c.best(func(_ ProgramChoice, m register.Model) (bool, []float64) {
		return true, []float64{asNumber(m.Leads), m.Measured["lead"]}
	})
}

// best is the model with the highest rank. Of those alike a sign-in of the program's own maker
// comes first, then the cheaper one, then the first one in the register.
func (c Choices) best(rank func(ProgramChoice, register.Model) (bool, []float64)) (first Choice, ok bool) {
	var most []float64
	c.each(func(p ProgramChoice, via string, m register.Model, is Choice) {
		can, points := rank(p, m)
		if !can {
			return
		}
		out := 0.0
		if m.Price != nil {
			out = m.Price.Out
		}
		points = append(points, asNumber(via == register.Own), -out)
		if !ok || slices.Compare(points, most) > 0 {
			first, most, ok = is, points, true
		}
	})
	return first, ok
}

// each goes through what an agent can run on: a program that is here, and a model of a source with an account. via is over which
// interface the program gets it.
func (c Choices) each(do func(p ProgramChoice, via string, m register.Model, is Choice)) {
	for _, p := range c.Programs {
		if !p.Installed || p.Hidden || p.Waits != "" {
			continue
		}
		for _, s := range c.Providers {
			if via := p.Providers[s.ID]; via != "" && len(s.Accounts) > 0 {
				for _, m := range s.Models {
					do(p, via, m, Choice{p.ID, modelFor(via, s.ID, m.ID)})
				}
			}
		}
	}
}

// modelFor is the name of a model for a program that gets it over this interface.
func modelFor(via, source, model string) string {
	if via == register.Own {
		return model
	}
	return source + "/" + model
}

func asNumber(is bool) float64 {
	if is {
		return 1
	}
	return 0
}
