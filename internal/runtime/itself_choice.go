package runtime

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// On which model Agenity itself answers is the choice of the person (docs/adr/0019). A model of a
// subscription comes with its program. One that is paid by use has none: the daemon asks it, see
// itself_instead.go. The choice is stored with the setup and counts from the next message on.

// ItselfOption is a model that Agenity itself can answer on here.
type ItselfOption struct {
	Choice
	Name    string  `json:"name"`                // of the model, as the register has it
	Runs    string  `json:"runs,omitempty"`      // the name of the program, "" for one that is paid by use
	From    string  `json:"from"`                // the name of its source
	Usual   bool    `json:"usual,omitempty"`     // it answers when nobody has chosen
	Chosen  bool    `json:"chosen,omitempty"`    // by the person, or by nobody and it is the usual one
	Untried bool    `json:"untried,omitempty"`   // nobody has put it to the questions of docs/adr/0019 yet
	Cost    float64 `json:"about_usd,omitempty"` // of one answer, about. 0: the register has no price, or there is a subscription
}

// PaidByUse says whether each of its answers costs something.
func (o ItselfOption) PaidByUse() bool { return o.Program == "" }

// An answer is about this many tokens: what Agenity itself has to know and the last messages, asked
// twice, because it looks at the projects first.
const tokensIn, tokensOut = 9000, 300

// ItselfOptions are the models that Agenity itself can answer on: those of the subscriptions that are
// connected, and those that are paid by use and that the daemon can ask.
func (r *Runtime) ItselfOptions() (all []ItselfOption) {
	c := r.Choices()
	usual, has := c.usualSpeaker()
	for _, s := range c.speakers() {
		s.Usual = has && s.Choice == usual
		all = append(all, s)
	}
	if r.asksItself() {
		if !has {
			if s, ok := r.nobodysChoice(Choice{}); ok {
				usual, has = s.choice(), true
			}
		}
		for _, s := range r.paidSpeakers(canBeAsked) {
			o := ItselfOption{Choice: s.choice(), Name: s.shownModel(), From: cmp.Or(s.provider.Name, s.provider.ID), Untried: !s.model.Tried}
			o.Usual = has && o.Choice == usual
			if s.model.Price != nil {
				o.Cost = s.model.Price.Of(tokensIn, 0, tokensOut, time.Now())
			}
			all = append(all, o)
		}
	}
	chosen := c.setup.Itself
	known := chosen != nil && slices.ContainsFunc(all, func(o ItselfOption) bool { return o.Choice == *chosen })
	for i, o := range all {
		all[i].Chosen = known && o.Choice == *chosen || !known && o.Usual
	}
	return all
}

// speakers are the models on which a program runs that Agenity itself can be: those of the
// subscriptions, and those that Claude Code brings from a source that is paid by use. Any other one of
// that kind needs no program, see paidSpeakers.
func (c Choices) speakers() (all []ItselfOption) {
	for _, p := range c.Programs {
		if !p.Installed || p.Hidden || !register.IsClaude(p.ID) && !p.held {
			continue
		}
		for _, s := range c.Providers {
			via := p.Providers[s.ID]
			if via == "" || len(s.Accounts) == 0 || s.Plan == nil && p.held {
				continue
			}
			for _, m := range s.Models {
				all = append(all, ItselfOption{Choice: Choice{p.ID, modelFor(via, s.ID, m.ID)}, Name: cmp.Or(m.Name, m.ID), Runs: cmp.Or(p.Name, p.ID), From: cmp.Or(s.Name, s.ID), Untried: !m.Tried})
			}
		}
	}
	return all
}

// WhoSpeaks is on what the program of Agenity itself runs: the model that the person has chosen, as
// long as it is here, else the one that is marked for it.
func (c Choices) WhoSpeaks() (Choice, bool) {
	if is := c.setup.Itself; is != nil && slices.ContainsFunc(c.speakers(), func(o ItselfOption) bool { return o.Choice == *is }) {
		return *is, true
	}
	return c.usualSpeaker()
}

// shown is how a person knows a program and its model.
func (r *Runtime) shown(is Choice) (program, model string) {
	for _, o := range r.Choices().speakers() {
		if o.Choice == is {
			return o.Runs, o.Name
		}
	}
	p, _ := register.Current().Program(is.Program)
	return cmp.Or(p.Name, is.Program), is.Model
}

// ItselfRuns is the program and the model on which Agenity itself runs, or would now.
func (r *Runtime) ItselfRuns() (program, model string, ok bool) {
	is, _, ok := r.itselfCouldRun("")
	return is.Program, is.Model, ok
}

// itselfCouldRun is that of the person's choice. While the subscriptions of its maker are full or let
// nobody in, it is the usual one of another maker, if that has room: lacks is the subscription then that
// the person hears about. without is one that has just refused.
func (r *Runtime) itselfCouldRun(without string) (is Choice, lacks string, ok bool) {
	c := r.Choices()
	is, ok = c.WhoSpeaks()
	usual, _ := c.usualSpeaker()
	mine, other := makerOf(is), makerOf(usual)
	if !ok || mine == other || mine == "" {
		return is, "", ok
	}
	first := map[string]string{} // choosePlan takes no other one of a maker that wants it so
	for _, a := range r.planAccounts() {
		first[a.of.ID] = cmp.Or(first[a.of.ID], a.ID)
	}
	all := slices.DeleteFunc(r.rooms(time.Now()), func(s room) bool { return s.alone && s.id != first[s.maker] })
	has := func(maker string) bool {
		return slices.ContainsFunc(all, func(s room) bool {
			return s.maker == maker && s.id != without && s.works && !s.closed && (maker == mine || s.use == ForAll)
		})
	}
	at := slices.IndexFunc(all, func(s room) bool { return s.maker == mine && s.id == cmp.Or(without, s.id) })
	if at < 0 || has(mine) || !has(other) {
		return is, "", true
	}
	return usual, all[at].id, true
}

// makerOf is the source of a plan on which such a model runs, "" for Claude.
func makerOf(c Choice) string {
	p, _ := register.Current().Program(c.Program)
	if register.IsClaude(p.ID) {
		return ""
	} else if s, own := ownPlan(p); own {
		return s.ID
	}
	source, _, _ := strings.Cut(c.Model, "/")
	return source
}

// itselfMoves says whether it runs at another maker than it would now: that of the choice has no room any
// more, or has it again.
func (r *Runtime) itselfMoves(d *desired) bool {
	if is := r.Setup().Itself; is == nil || is.Program == "" || makerOf(*is) == "" {
		return false
	}
	is, _, ok := r.itselfCouldRun("")
	return ok && makerOf(is) != makerOf(Choice{d.spec.AgentSlug, d.spec.StatSheet.ModelTier})
}

// usualSpeaker is the one that is marked. Without a subscription of Claude it is the first model of
// another one, unless a model that is paid by use is marked: that one answers then.
func (c Choices) usualSpeaker() (Choice, bool) {
	best, ok := c.best(func(p ProgramChoice, m register.Model) (bool, []float64) {
		return register.IsClaude(p.ID), []float64{asNumber(m.Speaks)}
	})
	if all := c.speakers(); !ok && !c.marked && len(all) > 0 {
		return all[0].Choice, true
	}
	return best, ok
}

func isMarked(_ register.Provider, m register.Model) bool { return m.Speaks }

// canBeAsked says whether a person can choose this model. A plan that comes with a key is only for
// the programs that its maker names, so its models are none, unless the installation marks one.
func canBeAsked(p register.Provider, m register.Model) bool { return m.Speaks || p.Plan == nil }

// paidSpeakers are those of these models that the daemon can ask itself.
func (r *Runtime) paidSpeakers(these func(register.Provider, register.Model) bool) (all []modelSource) {
	for _, p := range register.Current().Providers {
		if p.Offers[register.OpenAIChat] == "" {
			continue
		}
		var of []modelSource
		for _, m := range p.Models {
			if these(p, m) {
				of = append(of, modelSource{provider: p, model: m, via: register.OpenAIChat, env: cmp.Or(p.Env, "AGENITY_MODEL_KEY")})
			}
		}
		if len(of) > 0 && r.gateKey(of[0], "") != "" {
			all = append(all, of...)
		}
	}
	return all
}

func (s modelSource) choice() Choice { return Choice{Model: s.provider.ID + "/" + s.model.ID} }

// chosenPaid is the model that is paid by use and that the person has chosen, as long as it is here.
func (r *Runtime) chosenPaid() (modelSource, bool) {
	is := r.Setup().Itself
	if is == nil || is.Program != "" || !r.asksItself() {
		return modelSource{}, false
	}
	all := r.paidSpeakers(func(p register.Provider, m register.Model) bool {
		return canBeAsked(p, m) && modelSource{provider: p, model: m}.choice() == *is
	})
	if len(all) == 0 {
		return modelSource{}, false
	}
	return all[0], true
}

// answersOnChosen says whether that one answers now: it does not for a while after it has failed,
// when something else can.
func (r *Runtime) answersOnChosen() bool {
	r.itself.mu.Lock()
	away := r.itself.instead.away
	r.itself.mu.Unlock()
	if time.Now().Before(away) {
		return false
	}
	_, ok := r.chosenPaid()
	return ok
}

// ChooseItself lets Agenity itself answer on another model from the next message on. What it answers
// at the moment it ends as it began, and the new conversation knows the last messages.
func (r *Runtime) ChooseItself(c Choice) error {
	if !slices.ContainsFunc(r.ItselfOptions(), func(o ItselfOption) bool { return o.Choice == c }) {
		return SetupRefusal("Agenity cannot answer on this model now. Choose another one.")
	}
	if err := r.changeSetup(func(s *Setup) error { s.Itself = &c; return nil }); err != nil {
		return err
	}
	r.itselfAnew()
	return nil
}

// RestartItself begins its conversation anew at once. What has no answer yet it hears once more, but
// a model that is paid by use ends the answer that it is at.
func (r *Runtime) RestartItself() error {
	r.itselfAnew()
	r.mu.Lock()
	d := r.desired[itselfID]
	r.mu.Unlock()
	if d == nil {
		return nil // it is about to be started
	}
	return r.beginItselfAnew(d)
}

// itselfAnew forgets who has refused, and lets the next look begin a new conversation.
func (r *Runtime) itselfAnew() {
	t := &r.itself
	t.mu.Lock()
	t.refused, t.instead.until, t.instead.away, t.instead.refuses, t.instead.told, t.anew = nil, time.Time{}, time.Time{}, nil, false, true
	t.mu.Unlock()
	r.wakeItself()
}

// ItselfRoom is how full the subscription is on which it runs, in per cent, and when that is fresh
// again. known is false when nobody has said it, and where it is paid by use.
func (r *Runtime) ItselfRoom() (used float64, reset time.Time, known bool) {
	if r.onInstead() {
		return 0, time.Time{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[itselfID]
	if d == nil || d.spec.ClaudeAccount == "" {
		return 0, time.Time{}, false
	}
	return r.shifts.meterOf(d.spec.ClaudeAccount).used(time.Now())
}

// ItselfUntried says whether nobody has put the model on which it runs now to the questions of
// docs/adr/0019.
func (r *Runtime) ItselfUntried() bool {
	if r.onInstead() {
		s, _ := r.insteadModel()
		return !s.model.Tried
	}
	program, model, _ := r.itselfRunsOn()
	return slices.ContainsFunc(r.Choices().speakers(), func(o ItselfOption) bool { return o.Choice == Choice{program, model} && o.Untried })
}

// ItselfPaid says whether a model that is paid by use answers now.
func (r *Runtime) ItselfPaid() bool { return r.onInstead() }

// ─── what it does without a program ──────────────────────────────

// ItselfStep is something that Agenity itself has done on a model that is paid by use. There is no
// program then and no terminal, so this is what a person can see of its work.
type ItselfStep struct {
	At   time.Time `json:"at"`
	Kind string    `json:"kind"` // "on" the model that answers, "hears", "uses" a tool, "gets" what that says, "says" its last words, "fails"
	Text string    `json:"text"`

	person string // in whose conversation
}

const (
	mostSteps    = 200
	mostStepText = 2000 // letters of one of them
)

// ItselfDid notes such a step. Nothing of it is stored.
func (r *Runtime) ItselfDid(kind, text string) {
	r.itself.mu.Lock()
	defer r.itself.mu.Unlock()
	r.itself.notesLocked(kind, text)
}

func (t *itself) notesLocked(kind, text string) {
	if long := []rune(text); len(long) > mostStepText {
		text = string(long[:mostStepText]) + " … (cut here)"
	}
	t.steps = append(t.steps, ItselfStep{time.Now(), kind, text, t.nowLocked()})
	if over := len(t.steps) - mostSteps; over > 0 {
		t.steps = slices.Clone(t.steps[over:])
	}
}

// ItselfSteps are the last ones that a person may see, the oldest first: those for them, and those for agents.
func (r *Runtime) ItselfSteps(person string) []ItselfStep {
	r.itself.mu.Lock()
	defer r.itself.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(r.itself.steps), func(s ItselfStep) bool { return s.person != person && s.person != NoPerson })
}
