package runtime

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/rules"
)

// HelperFor starts an agent that does this work by the rules, where nobody is there for it and the person is not asked (docs/adr/0098): it looks at
// what another agent has built. It is a helper of whoever leads that one, within the limits of the project and on the same program, unless a
// person has chosen another for its role. t is what it reads. Whoever calls this tells it what to do. err is why nobody can be started.
func (r *Runtime) HelperFor(agent, work string, t Ticket) (name string, err error) {
	from := cmp.Or(r.LeadsReading(agent), agent)
	is, _ := r.Standing(from)
	roles := slices.DeleteFunc(r.Rules().Of(is.Team, nil, work).Doers(), func(id string) bool { return id == rules.Person || Leads(RightsOf([]string{id})) })
	if len(roles) == 0 {
		return "", fmt.Errorf("by the rules no role does this that a helper can have")
	}
	r.mu.Lock()
	d := r.wantedLocked(from)
	if d == nil {
		r.mu.Unlock()
		return "", fmt.Errorf("there is no agent %q any more", from)
	}
	spec := SpawnSpec{Name: r.freeNameLocked(roles[0]), AgentSlug: d.spec.AgentSlug, Team: is.Team, Role: RightsOf(roles[:1]), Carries: roles[:1],
		StatSheet: AgentStatSheet{ModelTier: cmp.Or(d.runsOn, d.spec.StatSheet.ModelTier)}}
	r.mu.Unlock()
	info, _, err := r.SpawnFor(Caller{ID: is.id, Name: from}, spec)
	if err != nil {
		return "", err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.wantedLocked(info.Name); d != nil {
		if t == (Ticket{}) {
			d.about.Once = true
		} else {
			d.about.takes(t)
			d.about.Reads = true
		}
		_ = r.saveLocked(d)
	}
	return info.Name, nil
}

// SomebodyLooks is an agent that can look whether a ticket works: one that is there, else a helper that is started for it. who has built it.
func (r *Runtime) SomebodyLooks(lead, repo string, who []ledger.By) (name string, err error) {
	if can := r.WhoCanLook(lead, repo, who); len(can) > 0 {
		return can[0], nil
	}
	return r.HelperFor(lead, rules.LookAtIt, Ticket{})
}

// EndsHelpers removes those that were started for one look, when their turn is over and they have got nothing else since.
func (r *Runtime) EndsHelpers() {
	now := time.Now()
	var over []string
	r.mu.Lock()
	for _, d := range r.desired {
		if a := &d.about; a.Once && a.Turns > 0 && len(d.tickets) == 0 && len(a.Next) == 0 && r.hasNothingToDoLocked(d, now) && !r.talksWithPersonLocked(d, now) {
			over = append(over, d.spec.Name)
		}
	}
	r.mu.Unlock()
	for _, name := range over {
		_ = r.RemoveNow(itDoes, name, false)
	}
}
