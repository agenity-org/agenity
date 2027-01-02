package runtime

import (
	"cmp"
	"math"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/register"
)

// The limits of the work as they hold here (docs/adr/0080). What each of them is stands in internal/limits, and what persons have set in
// internal/rules. Nothing here keeps a value: it is read where it counts, so a change holds at once.

// Limit is how a limit is now in a project, "" for what holds for all of them. It is a limits.Reads.
func (r *Runtime) Limit(project string, id limits.ID) int { return r.Rules().Limit(project, id) }

// limits are the same for who reads several, or one in words.
func (r *Runtime) limits() limits.Reads { return r.Limit }

// LimitAt is the same for who knows only the repository of a project.
func (r *Runtime) LimitAt(repo string, id limits.ID) int {
	project := ""
	if repo != "" && r.Rules().LimitsDiffer(id) {
		project = r.ProjectAt(repo)
	}
	return r.Limit(project, id)
}

// ProjectAt is the project that has a repository, "" when nobody works there.
func (r *Runtime) ProjectAt(repo string) string { return cmp.Or(r.notedAt(repo), r.projectAt(repo)) }

// notedAt is the project of whose agents it is noted that they work in a repository. No folder is asked.
func (r *Runtime) notedAt(repo string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	first, team := "", ""
	for _, d := range r.desired {
		if d.repo != nil && *d.repo != "" && d.spec.Team != "" && RepoAddress(*d.repo) == RepoAddress(repo) && (first == "" || d.id < first) {
			first, team = d.id, d.spec.Team
		}
	}
	return team
}

// shipsLimits notes the limits that this installation brings: its rules for the shifts, and what its models may cost in a day.
func (r *Runtime) shipsLimits() {
	b := r.Rules()
	b.Ships(limits.HandOver, int(math.Round(r.shifts.rules.From)))
	b.Ships(limits.HandedOver, int(math.Round(r.shifts.rules.Full)))
	most := 0.0
	for _, p := range register.Current().Providers {
		most = max(most, p.PerDay)
	}
	b.Ships(limits.ModelsDay, int(math.Ceil(most)))
}

// sums are how much money goes without a word of the person.
type sums struct {
	first  float64 // for looking around and noting a plan, where the cost of the model of a lead is counted. Without a plan by then it goes on, see planGoesOnLocked, unless it has to wait for a yes
	unseen float64 // for a plan to which nobody said yes, beyond what the person knows of, where no source of it has a limit for a day
	perDay func(register.Provider) float64
}

func (r *Runtime) sums(project string) sums {
	return sums{float64(r.Limit(project, limits.LeadMoney)), float64(r.Limit(project, limits.UnseenMoney)), r.perDay}
}

// perDay is how much a source may cost in a day, 0 for one without a limit: as the installation says it, or as a person has set it.
func (r *Runtime) perDay(p register.Provider) float64 {
	if most, set := r.Rules().LimitSet("", limits.ModelsDay); set && p.PerDay > 0 {
		return float64(most)
	}
	return p.PerDay
}

// shiftRules are the numbers by which subscriptions take turns, with what a person has set.
func (r *Runtime) shiftRules() ShiftRules {
	s := r.shifts.rules
	if from, set := r.Rules().LimitSet("", limits.HandOver); set {
		s.From = float64(from)
	}
	if full, set := r.Rules().LimitSet("", limits.HandedOver); set {
		s.Full = float64(full)
	}
	s.Full = max(s.Full, s.From)
	return s
}

// leadsFrom is the share of points from which a measured model counts as one that can lead.
func (r *Runtime) leadsFrom() float64 { return float64(r.Limit("", limits.LeadPoints)) / 100 }

// patience is how often an agent is told to go on before it stands still, see stands_still.go.
type patience struct{ vain, hour int }

// Who stood still already is tried once.
func (r *Runtime) patience(d *desired) patience {
	p := patience{r.Limit(d.spec.Team, limits.InVain), r.Limit(d.spec.Team, limits.AnHour)}
	if d.work.stood(time.Now()) > 0 {
		p.vain = 1
	}
	return p
}
