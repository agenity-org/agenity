package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	limits "github.com/agenity-org/agenity/internal/quota"
	"github.com/agenity-org/agenity/internal/register"
)

// Plans of other makers than that of Claude Code (docs/adr/0017).
//
// They fill up and are fresh again as a Claude subscription, and take part in the same shifts:
// an agent on one has its account where an agent on Claude has it (ClaudeAccount), and each has
// a meter. Only who reads the meter differs. Claude Code says it to its status line
// (shift_meter.go); the others Agenity asks, with the key of the plan, at the address that the
// register names, or the program that signs in to it (codex.go).

const (
	askEvery = 5 * time.Minute
	askSoon  = time.Minute // from soonFrom on it can be over before the next look
	soonFrom = 75          // per cent

	// refusedFor is how long a plan counts as full whose maker refuses calls and does not say
	// how full it is.
	refusedFor = 15 * time.Minute
)

// planBook is what the makers said. mu guards it.
type planBook struct {
	asked   map[string]time.Time
	refused map[string]time.Time // when the maker did not accept the key
	ask     func(p register.Plan, key string) ([]limits.Limit, error)
}

func (b *planBook) begin() {
	if b.asked == nil {
		b.asked, b.refused = map[string]time.Time{}, map[string]time.Time{}
	}
}

func askMaker(p register.Plan, key string) ([]limits.Limit, error) {
	ctx, end := context.WithTimeout(context.Background(), 20*time.Second)
	defer end()
	return limits.Ask(ctx, connectors.Here.Through(nil), p.Form, p.Ask, key)
}

// planAccount is an account of a plan, and its source.
type planAccount struct {
	ClaudeAccount
	of register.Provider
}

// planAccounts are those that are stored here, of each maker the one of the installation
// first and the newest last.
func (r *Runtime) planAccounts() (all []planAccount) {
	for _, p := range register.Current().Providers {
		if p.Plan == nil {
			continue
		}
		if p.Account == codexSigns.kind {
			for _, a := range r.chatGPTAccounts() {
				all = append(all, planAccount{a, p})
			}
			continue
		}
		if KeyOfInstallation(p.Account, connectors.At(p.Plan.Ask)) != "" {
			all = append(all, planAccount{ClaudeAccount{ID: ofInstallation(p.Account), Label: p.Name, Plan: p.Name}, p})
		}
		if r.vaultNow() != nil {
			for _, c := range r.vaultNow().ListByProvider(p.Account) {
				all = append(all, planAccount{ClaudeAccount{ID: c.ID, Label: cmp.Or(c.Label, p.Name), Plan: p.Name}, p})
			}
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range all {
		_, refused := r.shifts.plans.refused[all[i].ID]
		all[i].Ended = all[i].Ended || refused
	}
	return all
}

// planAccountsOf are those of one source.
func (r *Runtime) planAccountsOf(source string) []planAccount {
	return slices.DeleteFunc(r.planAccounts(), func(a planAccount) bool { return a.of.ID != source })
}

func (r *Runtime) planByAccount(account string) (planAccount, bool) {
	all := r.planAccounts()
	i := slices.IndexFunc(all, func(a planAccount) bool { return a.ID == account })
	if i < 0 {
		return planAccount{}, false
	}
	return all[i], true
}

func (r *Runtime) hasSubscription(id string) bool {
	_, is := r.planByAccount(id)
	return is || r.hasAccount(id)
}

// noPlanHere is the error when nobody has signed in here to a plan of that name.
type noPlanHere string

func (e noPlanHere) Error() string {
	return "no " + string(e) + " is signed in. Connect it under your picture, My subscriptions"
}

// choosePlan gives an agent whose model comes from a plan the account that it works on: the
// one that it has or that somebody chose, else the first one with room.
func (r *Runtime) choosePlan(spec *SpawnSpec) error {
	program, found := register.Current().Program(spec.AgentSlug)
	if !found || register.IsClaude(spec.AgentSlug) {
		return nil
	}
	source, own := ownPlan(program)
	if !own {
		s, ok := sourceOf(program, cmp.Or(r.modelOf(program, *spec), r.firstModel(program, spec.order())))
		if source = s.provider; !ok || source.Plan == nil {
			return nil
		}
	}
	all := slices.DeleteFunc(r.forOrder(r.rooms(time.Now()), spec.order()), func(one room) bool { return one.maker != source.ID })
	if len(all) == 0 && own {
		return r.noneFor(spec.order(), noPlanHere(source.Name))
	} else if len(all) == 0 {
		return nil // its key comes another way, and nobody can ask how full it is
	}
	if source.Plan.Alone { // who starts it says on which one, and else it is the first: a full one is no reason for the next
		r.mu.Lock()
		had := spec.storedAccount()
		one := cmp.Or(had, r.accountAboveLocked(spec, signerFor(spec.AgentSlug)))
		r.mu.Unlock()
		if !slices.ContainsFunc(all, func(s room) bool { return s.id == one }) {
			if had != "" && spec.desired != nil && !spec.asked {
				return fmt.Errorf("its %s is not here any more, and %w", source.Name, errGetsNoOther)
			}
			one = slices.MinFunc(all, func(a, b room) int { return cmp.Compare(a.nth, b.nth) }).id
		}
		all = slices.DeleteFunc(all, func(s room) bool { return s.id != one })
	}
	lead := spec.Goal != "" || Leads(spec.Role)
	i := slices.IndexFunc(all, func(one room) bool { return one.id == spec.storedAccount() })
	if i < 0 {
		i = slices.IndexFunc(all, func(one room) bool { return one.works && !one.closed && one.allows(lead) })
	}
	if i < 0 && spec.startedBy != "" && spec.desired == nil {
		when := ""
		if !all[0].reset.IsZero() {
			when = fmt.Sprintf(". It is fresh again at %s", all[0].reset.UTC().Format(freshAgain))
		}
		return fmt.Errorf("%s has no room for another agent now%s. Take a model of another source, or wait. %s", source.Name, when, thenItGoesOn)
	}
	spec.plan = all[max(i, 0)].id
	spec.ClaudeTokenID = spec.plan // the key that the gate takes, see ModelFor
	if own && !r.signInOf(spec.plan, true).signedIn {
		return signInNeeded{r.accountName(spec.plan), signerFor(spec.AgentSlug)}
	}
	return nil
}

// ─── who goes on there ───────────────────────────────────────────

type worker struct {
	Program string `json:"program"`
	Model   string `json:"model,omitempty"`
}

// able is with what an agent of another maker goes on at this one.
type able struct{ lead, helper worker }

func (a able) runs(lead bool) worker {
	if lead {
		return a.lead
	}
	return a.helper
}

// whoIsAble looks that up. While there is only Claude nobody needs it.
func (r *Runtime) whoIsAble(plans []planAccount) func(maker string, told bool) able {
	if len(plans) == 0 {
		return func(string, bool) able { return able{} }
	}
	return r.ableAt
}

// ableAt is that of one maker, "" for Claude. told: a person said that its plan is for leads.
func (r *Runtime) ableAt(maker string, told bool) (a able) {
	set, claude := register.Current(), maker == ""
	for _, s := range set.Providers {
		if s.ID != maker && !(claude && s.Account == claudeAccountKind) {
			continue
		}
		_, own := s.Offers[register.Own]
		for _, p := range set.Programs {
			if via := register.Fits(p, s); via == "" || p.Hidden || (via == register.Own) != own || !r.installed(p) {
				continue
			}
			return able{ableOn(p, s, true, told, r.leadsFrom()), ableOn(p, s, false, told, r.leadsFrom())}
		}
	}
	return a
}

// ableOn is the model of s with which an agent goes on. A lead goes only to one that can lead,
// but for a plan of which a person said that it is for leads. For a helper the best one counts
// that was measured, and where none was, the first one that is not there for leads.
func ableOn(p register.Program, s register.Provider, lead, told bool, leadsFrom float64) worker {
	if len(s.Models) == 0 {
		return worker{}
	}
	points := func(m register.Model) float64 {
		switch {
		case !lead:
			return (m.Measured["feature"] + m.Measured["fix"]) / 2
		case m.Leads:
			return 1
		}
		return m.Measured["lead"]
	}
	best := s.Models[0]
	for _, m := range s.Models {
		if points(m) > points(best) {
			best = m
		}
	}
	if lead && points(best) < leadsFrom && !told {
		return worker{}
	}
	if !lead && points(best) == 0 {
		if i := slices.IndexFunc(s.Models, func(m register.Model) bool { return !m.Leads }); i >= 0 {
			best = s.Models[i]
		}
	}
	return worker{p.ID, register.Current().OwnName(p, s.ID+"/"+best.ID)}
}

// moveTo puts n on the subscription of a room, in the place of d on one of the maker from. At
// another maker it gets the program and the model that it had there before, else those that fit
// its work, and with its start its skills in the size for that model (skill_fit.go).
func (n *desired) moveTo(to room, d *desired, was room, lead bool) {
	from := was.maker
	n.spec.ClaudeTokenID, n.spec.ClaudeAccount = "", to.id
	if to.maker != "" {
		n.spec.ClaudeTokenID = to.id
	}
	if d.took != nil {
		n.took.Had, n.took.Stays = maps.Clone(d.took.Had), maps.Clone(d.took.Stays)
	}
	if was.alone {
		if n.took.Stays == nil {
			n.took.Stays = map[string]string{}
		}
		n.took.Stays[from] = was.id
	}
	if to.maker == from && (from != "" || register.IsClaude(d.spec.AgentSlug)) || to.id == "" {
		return
	}
	goes, had := n.took.Had[to.maker]
	if !had {
		goes = to.able.runs(lead)
	}
	if goes.Program == "" {
		return
	}
	if n.took.Had == nil {
		n.took.Had = map[string]worker{}
	}
	n.took.Had[from] = worker{d.spec.AgentSlug, d.spec.StatSheet.ModelTier}
	n.spec.AgentSlug, n.spec.StatSheet.ModelTier, n.spec.AgentArgs = goes.Program, goes.Model, nil
}

// takesAgent says whether an agent can start on a subscription now: somebody is signed in to it,
// or its maker accepts the key and it is not nearly full. A person can have used a plan
// elsewhere, so it is asked again.
func (r *Runtime) takesAgent(account string, now time.Time) bool {
	a, is := r.planByAccount(account)
	if !is {
		return r.signInOf(account, true).signedIn
	}
	r.mu.Lock()
	r.shifts.plans.begin()
	ask := now.Sub(r.shifts.plans.asked[account]) > askSoon
	if ask {
		r.shifts.plans.asked[account] = now
	}
	r.mu.Unlock()
	if ask {
		r.askNow(a, now, false)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_, refused := r.shifts.plans.refused[account]
	used, _, _ := r.shifts.meterOf(account).used(now)
	return !refused && used < r.shiftRules().From
}

// ─── how full a plan is ──────────────────────────────────────────

// PlanIsFull is said by whoever saw that a maker takes no more calls of an agent. It can be
// too many at once also, so its maker is asked.
func (r *Runtime) PlanIsFull(agent string) {
	r.mu.Lock()
	account := ""
	if d := r.desired[agent]; d != nil && !register.IsClaude(d.spec.AgentSlug) {
		account = d.spec.ClaudeAccount
	}
	r.mu.Unlock()
	if account != "" {
		r.askPlan(account, time.Now(), askSoon/4, true) // many calls can fail at once
	}
}

// silent is said of an agent that does not take its messages. Its plan can be full, or its
// sign-in has ended, and a person should not have to wait for the next look to read that.
func (r *Runtime) silent(account string) {
	if account != "" {
		r.askPlan(account, time.Now(), askSoon, false)
	}
}

// askPlans asks about those that agents work on, and now and then about one whose maker did
// not accept the key: a person can have put that right.
func (r *Runtime) askPlans(now time.Time, on map[string][]string) {
	due := map[string]bool{}
	for account := range on {
		due[account] = true
	}
	r.mu.Lock()
	for account, since := range r.shifts.plans.refused {
		if now.Sub(since) > triedAgain {
			due[account] = true
		}
	}
	r.mu.Unlock()
	for account := range due {
		r.askPlan(account, now, askEvery, false)
	}
}

// askPlan asks about a plan when it is time for that, and waits for nobody: what the answer
// brings counts from the next look on. It was not asked for so long then as wait says, or for
// less when it is nearly full. refuses says that its maker has just refused a call.
func (r *Runtime) askPlan(account string, now time.Time, wait time.Duration, refuses bool) {
	a, is := r.planByAccount(account)
	if !is {
		return
	}
	r.mu.Lock()
	r.shifts.plans.begin()
	if used, _, _ := r.shifts.meterOf(account).used(now); used >= soonFrom {
		wait = min(wait, askSoon)
	}
	due := now.Sub(r.shifts.plans.asked[account]) >= wait
	if due {
		r.shifts.plans.asked[account] = now
	}
	r.mu.Unlock()
	if due {
		go func() {
			r.askNow(a, now, refuses)
			r.wakeShifts()
		}()
	}
}

func (r *Runtime) askNow(a planAccount, now time.Time, refuses bool) {
	r.mu.Lock()
	ask := r.shifts.plans.ask
	r.mu.Unlock()
	if ask == nil {
		ask = askMaker
	}
	var all []limits.Limit
	var err error
	if SignsIn(a.of.Account) {
		all, err = r.limitsOf(a.ID)
	} else if key := r.keyOf(a.of.Account, a.ID, connectors.At(a.of.Plan.Ask)); key == "" {
		return // it is not for there, and nobody asks without one
	} else {
		all, err = ask(*a.of.Plan, key)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tookLocked(a, now, all, err, refuses)
}

// tookLocked puts an answer into the meter. Of several limits for hours the fullest one
// counts, and the same for those of a week or longer.
func (r *Runtime) tookLocked(a planAccount, now time.Time, all []limits.Limit, err error, refuses bool) {
	_, was := r.shifts.plans.refused[a.ID]
	if err != nil && !(was && errors.Is(err, limits.ErrRefused)) {
		fmt.Fprintf(os.Stderr, "[agenity-plans] %s (%s): %v\n", a.Label, a.of.ID, err)
	}
	if errors.Is(err, limits.ErrRefused) {
		r.shifts.plans.refused[a.ID] = now
	} else if err == nil {
		delete(r.shifts.plans.refused, a.ID)
	}
	agents := 0
	for _, d := range r.desired {
		if d.spec.ClaudeAccount == a.ID && d.state == stateRuns {
			agents++
		}
	}
	m := r.shifts.meterOf(a.ID)
	if err != nil {
		if refuses { // nobody says until when: it is tried again soon
			m.Five.add(now, 100, now.Add(refusedFor), agents, r.shifts.rules.Look)
		}
		return
	}
	fullest := map[*quota]limits.Limit{}
	for _, one := range all {
		q := &m.Week
		if one.Window <= 24*time.Hour {
			q = &m.Five
		}
		if had, is := fullest[q]; !is || one.Used > had.Used {
			fullest[q] = one
		}
	}
	for q, one := range fullest {
		reset := one.Reset
		if reset.IsZero() && q.Reset.After(now) { // the maker does not say it, and it stays what it was
			reset = q.Reset
		} else if reset.IsZero() {
			reset = now.Add(one.Window)
		}
		if reset.After(now) && reset.Before(now.Add(latestLimit)) {
			q.add(now, one.Used, reset, agents, r.shifts.rules.Look)
		}
	}
}

// TakesPlan asks the maker of a plan whether it accepts a key, before a person has it stored.
// Only a plain no counts: a maker that does not answer now is no reason. hosts are those for which the person gives the key,
// and no other one is asked.
func (r *Runtime) TakesPlan(kind, key string, hosts []string) error {
	r.mu.Lock()
	ask := r.shifts.plans.ask
	r.mu.Unlock()
	if ask == nil {
		ask = askMaker
	}
	for _, p := range register.Current().Providers {
		if p.Account != kind || p.Plan == nil || SignsIn(kind) || !connectors.Here.Goes(kind, hosts, connectors.At(p.Plan.Ask)) {
			continue
		}
		if _, err := ask(*p.Plan, strings.TrimSpace(key)); errors.Is(err, limits.ErrRefused) {
			return fmt.Errorf("%s does not accept this key. It has to be the key of the plan", p.Name)
		}
	}
	return nil
}
