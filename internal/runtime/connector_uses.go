package runtime

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/speech"
)

// What works with a connector, and how it goes on without it. A person reads this before they switch a service off or take
// the whole connector away, and nothing that works with it stops without a word.

// ConnectorUse is something that works with a connector now.
type ConnectorUse struct {
	Kind string `json:"kind"` // that of the service
	What string `json:"what"` // "Listening", or the name of an agent or of a project
	// Next is what goes on in its place, by its name. Empty: nothing does, and Why says what that means.
	Next string `json:"next,omitempty"`
	Why  string `json:"why,omitempty"`
	// Holds: the service cannot go before this is over.
	Holds bool `json:"holds,omitempty"`

	agent   string
	project string
	onto    Onto      // where the agent goes on
	half    string    // of talking aloud
	pick    VoicePick // what goes on there
}

// Agent is the agent that it is about, Project the project. Whoever may not see them does not read their names.
func (u ConnectorUse) Agent() string   { return u.agent }
func (u ConnectorUse) Project() string { return u.project }

// UsesOf are the ones of some services of a connector, as they give them to the registers.
func (r *Runtime) UsesOf(gives register.Entries) (all []ConnectorUse) {
	all = append(r.voiceUses(gives), r.agentUses(gives)...)
	return append(all, r.codeUses(gives)...)
}

// UsesTools says whether the agents of a project have tools of a connected server (docs/adr/0086).
func (r *Runtime) UsesTools(project string) bool {
	return slices.ContainsFunc(connectors.Here.ToolServers(), func(s connectors.ToolServer) bool { return r.Rules().Uses(project, s.Connector) })
}

// AccountOf is the kind of account that a subscription is, as the register names it.
func AccountOf(s Subscription) string {
	if p, is := register.Current().Provider(s.Maker); is {
		return p.Account
	}
	return claudeAccountKind
}

func (r *Runtime) voiceUses(gives register.Entries) (all []ConnectorUse) {
	r.voice.mu.Lock()
	c := r.voiceNowLocked()
	r.voice.mu.Unlock()
	ofIt := func(p VoicePick) bool {
		return slices.ContainsFunc(gives.Places, func(one register.Place) bool { return one.ID == p.Place }) ||
			slices.ContainsFunc(gives.Voices, func(v register.Voice) bool { _, is := v.Place(p.Place); return is && v.ID == p.Voice })
	}
	for half, what := range map[string]string{speech.Listens: "Listening", speech.Speaks: "Speaking"} {
		if pick := r.pickOf(c, half); pick.Voice == "" || !ofIt(pick) {
			continue
		}
		u := ConnectorUse{Kind: connectors.Voice, What: what, Next: "the browser", half: half, pick: VoicePick{register.InBrowser, register.InBrowser}}
		// The next one is a voice for which somebody has connected an account. Nothing is rented, and nobody new hears
		// what is said.
		for _, v := range allVoices() {
			for _, at := range v.At {
				p := VoicePick{v.ID, at.Place}
				if u.pick.Voice == register.InBrowser && voiceHalf(v, half) != nil && !ofIt(p) && at.Address != "" && !at.Rents() && needsKey(at) && r.voiceKey(at) != "" {
					u.pick, u.Next = p, v.Name
				}
			}
		}
		all = append(all, u)
	}
	slices.SortFunc(all, func(a, b ConnectorUse) int { return strings.Compare(a.What, b.What) })
	return all
}

func (r *Runtime) agentUses(gives register.Entries) (all []ConnectorUse) {
	type worker struct{ name, project, source, where string }
	var them []worker
	r.mu.Lock()
	for _, d := range r.desired {
		if d.spec.itself || d.stopped {
			continue
		}
		them = append(them, worker{d.spec.Name, d.spec.Team, sourceNow(d), d.spec.Where})
	}
	r.mu.Unlock()
	slices.SortFunc(them, func(a, b worker) int { return strings.Compare(a.name, b.name) })
	ofIt := func(source string) bool {
		return source != "" && slices.ContainsFunc(gives.Providers, func(p register.Provider) bool { return p.ID == source })
	}
	for _, a := range them {
		if slices.ContainsFunc(gives.Places, func(p register.Place) bool { return p.ID == a.where }) {
			all = append(all, ConnectorUse{Kind: connectors.Place, What: a.name, Holds: true, Why: "It runs there. End it first, or let it finish.", agent: a.name, project: a.project})
		}
		if !ofIt(a.source) {
			continue
		}
		u := ConnectorUse{Kind: connectors.Models, What: a.name, agent: a.name, project: a.project}
		if can, err := r.ContinueOptions(a.name); err == nil {
			for _, paid := range []bool{false, true} { // what costs nothing for each answer goes first
				for _, o := range can.Options {
					if u.Next == "" && !o.Now && o.Why == "" && o.Paid == paid && !ofIt(r.sourceOfOnto(o.Onto)) {
						u.Next, u.onto = o.Name+" ("+o.From+")", o.Onto
					}
				}
			}
		}
		if u.Next == "" {
			u.Why = "It waits until you connect other models."
		}
		all = append(all, u)
	}
	return all
}

// sourceNow is the ID of the provider of the register whose models an agent runs on, "" when nobody knows it.
func sourceNow(d *desired) string {
	return sourceOn(cmp.Or(d.runsOn, d.spec.StatSheet.ModelTier), d.spec.AgentSlug, d.spec.ClaudeAccount)
}

func (r *Runtime) sourceOfOnto(o Onto) string { return sourceOn(o.Model, o.Program, o.Account) }

func sourceOn(model, program, account string) string {
	if id, _, named := strings.Cut(model, "/"); named {
		if _, is := register.Current().Provider(id); is {
			return id
		}
	}
	signs := signerFor(program)
	if account != "" && signs == nil {
		signs = signerOf(account)
	}
	if signs == nil {
		return ""
	}
	for _, p := range register.Current().Providers {
		if p.Account == signs.kind {
			return p.ID
		}
	}
	return ""
}

func (r *Runtime) codeUses(gives register.Entries) (all []ConnectorUse) {
	if len(gives.Git) == 0 {
		return nil
	}
	for _, project := range r.AllProjects() {
		server := GitServer(r.RepoOf(project))
		if server != "" && slices.ContainsFunc(gives.Git, func(g register.Git) bool { return GitServer(g.Address) == server }) {
			all = append(all, ConnectorUse{Kind: connectors.Code, What: project, Why: "Its code and its tickets stay there. Nobody works on them until it is connected again.", project: project})
		}
	}
	return all
}

// GoOnWithout lets everything that works with some services of a connector go on with the next one. Agents that change their
// model finish their step first, so their names come back as waits: until they are done the service has to stay.
func (r *Runtime) GoOnWithout(ctx context.Context, gives register.Entries) (waits []string, err error) {
	uses := r.UsesOf(gives)
	for _, u := range uses {
		if u.Holds {
			return nil, SetupRefusal(u.What + " works there now. " + strings.TrimPrefix(u.Why, "It runs there. "))
		}
	}
	for _, u := range uses {
		if u.Kind != connectors.Models || u.onto == (Onto{}) || ctx.Err() != nil {
			continue
		}
		if err := r.ContinueWith(u.agent, u.onto, false); err != nil {
			return waits, SetupRefusal(fmt.Sprintf("%s cannot go on with %s now. %v", u.What, u.Next, err))
		}
		waits = append(waits, u.agent)
	}
	if len(waits) > 0 {
		return waits, nil
	}
	return nil, r.nextVoices(uses)
}

// nextVoices lets the next voice listen and speak, where the one that did goes.
func (r *Runtime) nextVoices(uses []ConnectorUse) error {
	r.voice.mu.Lock()
	var c VoiceChoice
	if r.voice.chosen != nil {
		c = *r.voice.chosen
	}
	chosen := r.voice.chosen != nil
	r.voice.mu.Unlock()
	changed := false
	for _, u := range uses {
		switch u.half {
		case speech.Listens:
			c.Listen, changed = u.pick, true
		case speech.Speaks:
			c.Speak, changed = u.pick, true
		}
	}
	if !changed || !chosen { // without a choice the register says who it is, see pickOf
		return nil
	}
	return r.keepsVoice(c)
}
