package runtime

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Economy is what the work costs and what is left for it: what an agent needs that carries the
// role of the Finance Manager (docs/adr/0014).
type Economy struct {
	Now           time.Time          `json:"now"`
	Subscriptions []SubscriptionLeft `json:"subscriptions"`
	Agents        []AgentCost        `json:"agents"`
	// Sources are those of models that cost by use and have a limit for the day, from 00:00 UTC.
	Sources []SourceDay `json:"sources,omitempty"`
	// HandsOver says that agents on a nearly full subscription hand over by themselves.
	HandsOver bool `json:"hands_over_by_itself"`
}

// SubscriptionLeft is what is left of a subscription.
type SubscriptionLeft struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	For    string   `json:"for,omitempty"` // see ForLeads
	Five   *Left    `json:"five_hours,omitempty"`
	Week   *Left    `json:"week,omitempty"`
	Agents []string `json:"agents,omitempty"`
	Others int      `json:"agents_of_other_projects,omitempty"`
	Next   bool     `json:"takes_over_next,omitempty"`
	Ended  bool     `json:"signed_out,omitempty"`
}

// Left is one limit.
type Left struct {
	Used  float64    `json:"used_per_cent"`
	Fresh *time.Time `json:"fresh_again,omitempty"`
	// Lasts is for how many minutes it lasts at the speed of the last minutes. It is not there
	// when it lasts until it is fresh again, or when nobody uses it.
	Lasts int `json:"lasts_minutes,omitempty"`
}

// AgentCost is what an agent has used, with what it is.
type AgentCost struct {
	Name         string   `json:"name"`
	Roles        []string `json:"roles,omitempty"`
	Program      string   `json:"program"`
	Model        string   `json:"model,omitempty"`
	ProgramName  string   `json:"program_name"` // both as a person reads them
	ModelName    string   `json:"model_name,omitempty"`
	Subscription string   `json:"subscription,omitempty"`
	Runs         bool     `json:"runs"`
	USD          float64  `json:"usd_used,omitempty"`  // of what is paid by use
	Most         float64  `json:"usd_most,omitempty"`  // with all that it started
	Below        float64  `json:"usd_below,omitempty"` // what those have used
	// Worth is what the same work costs where it is paid by use. On a subscription nobody pays
	// it; it says who uses how much of the limits.
	Worth  float64 `json:"worth_usd,omitempty"`
	Calls  int64   `json:"calls,omitempty"`
	Tokens int64   `json:"tokens,omitempty"`
	Cached int64   `json:"tokens_cached,omitempty"`
}

func cents(usd float64) float64 { return math.Round(usd*100) / 100 }

// Economy is that of everything a caller may see. With by it has only the subscriptions on which the work of that
// order may run: an agent plans with no other one.
func (r *Runtime) Economy(reach Reach, by *Order) Economy {
	e := Economy{Now: time.Now().UTC().Truncate(time.Second), Subscriptions: []SubscriptionLeft{}, Agents: []AgentCost{}, Sources: r.today.all(r.perDay)}
	all, handsOver := r.Subscriptions()
	e.HandsOver = handsOver
	carried := r.Carried()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range all {
		if by != nil && !r.MayRunOn(s.ID, *by) {
			continue
		}
		one := SubscriptionLeft{ID: s.ID, Name: s.Label, For: s.Use, Next: s.Next, Ended: s.Ended}
		m, agents := r.shifts.meterOf(s.ID), len(s.Agents)
		one.Five, one.Week = r.leftOf(e.Now, m.Five, s.Five, agents), r.leftOf(e.Now, m.Week, s.Week, agents)
		for _, name := range s.Agents {
			if reach.Sees(name) {
				one.Agents = append(one.Agents, name)
			} else {
				one.Others++
			}
		}
		e.Subscriptions = append(e.Subscriptions, one)
	}
	for _, d := range r.desired {
		if name := d.spec.Name; reach.Sees(name) && d.led == "" {
			model := cmp.Or(d.runsOn, d.spec.StatSheet.ModelTier)
			e.Agents = append(e.Agents, AgentCost{
				Name: name, Roles: carried[name], Program: d.spec.AgentSlug, Model: model,
				ProgramName: programName(d.spec.AgentSlug), ModelName: modelName(d.spec.AgentSlug, model),
				Subscription: d.spec.ClaudeAccount, Runs: d.state != stateOff && !d.stopped,
				USD: cents(d.spent.USD + d.spent.Place), Below: cents(d.below.USD + d.below.Place), Most: d.spec.StatSheet.TokenBudgetUSD,
				Worth: cents(d.spent.Worth), Calls: d.spent.Calls, Tokens: d.spent.In + d.spent.Out, Cached: d.spent.Cached,
			})
		}
	}
	slices.SortFunc(e.Agents, func(a, b AgentCost) int {
		return cmp.Or(cmp.Compare(b.USD+b.Worth, a.USD+a.Worth), strings.Compare(a.Name, b.Name))
	})
	return e
}

func (r *Runtime) leftOf(now time.Time, q quota, full *FullOf, agents int) *Left {
	if full == nil {
		return nil
	}
	left := &Left{Used: math.Round(full.Used*10) / 10, Fresh: full.Reset}
	if speed := r.shifts.rules.speed(now, q.Seen, agents); agents > 0 && speed > 0 && full.Used > 0 {
		lasts := (100 - full.Used) / speed
		if full.Reset != nil && now.Add(time.Duration(lasts*float64(time.Minute))).Before(*full.Reset) {
			left.Lasts = max(int(lasts), 1)
		}
	}
	return left
}

// readWorth is what Claude Code says that its conversation is worth in dollars so far.
func readWorth(note string) (usd float64, known bool) {
	parts := strings.Split(note, ",")
	if len(parts) != 6 {
		return 0, false
	}
	usd, err := strconv.ParseFloat(parts[5], 64)
	return usd, err == nil && usd >= 0 && !math.IsInf(usd, 0) && !math.IsNaN(usd)
}

// saveWorth is how much has to come together before it is stored at once. Smaller sums go with
// the next change of the agent.
const saveWorth = 0.25

// worthLocked adds what an agent has used since its last note. Claude Code counts from nothing
// again in a new conversation. The caller holds mu.
func (r *Runtime) worthLocked(d *desired, says float64) {
	more := says - d.worthSaid
	if more < 0 {
		more = says
	}
	if d.worthSaid = says; more <= 0 {
		return
	}
	rows := []*desired{d}
	d.spent.Worth += more
	for _, id := range d.above() {
		if a := r.desired[id]; a != nil && a != d {
			a.below.Worth += more
			rows = append(rows, a)
		}
	}
	if d.worthOpen += more; d.worthOpen >= saveWorth {
		d.worthOpen = 0
		_ = r.changeLocked(changed{agents: rows})
	}
}
