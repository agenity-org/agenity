package runtime

import (
	"cmp"
	"fmt"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// "Continue with ...": a person gives the work of one agent to another model, or to another kind of
// agent, at any moment. The name, the folder, the branch, the tickets and the chat stay.
//
// It is the hand-over of shifts.go with a target that somebody named, and no second mechanism: the
// agent is told, writes its note, and another one goes on. What is different:
//
//   - The target is one model of one subscription, or one that costs per use (Onto). The choice
//     stays with the agent (chosen), also when its subscription is nearly used up later.
//   - Nobody goes elsewhere by itself when the new one does not start. Until it works
//     (worksOrGoesBack) its row keeps on what the one before it ran (ranOn), and then that one goes
//     on where it stopped. A lead goes on anyhow until the next one takes over.
//
// So it is a saga that a loop drives: each step is one change of the table by the one writer
// (changeLocked), and is done again when the daemon ended in the middle of it.

// Onto is on what an agent runs, or is to go on.
type Onto struct {
	Choice
	Account string `json:"account,omitempty"` // the subscription, "" for a model that costs per use
}

// chosen stands with an agent for which a person chose on what it runs.
type chosen struct {
	Onto
	Role     Onto   `json:"role"` // on what it ran before the first choice, as its role or whoever started it has it
	RoleName string `json:"role_name,omitempty"`
}

// wanted is a choice on its way.
type wanted struct {
	Onto
	AsRole bool   `json:"as_role,omitempty"` // it takes the choice away
	Now    string `json:"now,omitempty"`     // the name of the model that the agent runs on until then
	Stood  bool   `json:"stood,omitempty"`   // the agent did not run, so nobody is asked for a note
	// Where is the place that it goes on in, "" when it stays where it is; ByItself: nobody asked for
	// that. See moves.go.
	Where    string `json:"where,omitempty"`
	ByItself bool   `json:"by_itself,omitempty"`

	lets Lets // not saved: see no_agent_reads.go
}

// ranOn is on what the one before ran, with all that lets it go on where it stopped.
type ranOn struct {
	Onto
	Now      string        `json:"now,omitempty"` // the name of the model, as the person saw it
	TokenID  string        `json:"token_id,omitempty"`
	Talk     string        `json:"talk,omitempty"`     // its conversation
	Kept     *luggage      `json:"kept,omitempty"`     // the same, out of its container
	OpenCode *openCodeTalk `json:"opencode,omitempty"` // the same, of one on OpenCode
	Args     []string      `json:"args,omitempty"`
	ArgsLost bool          `json:"args_lost,omitempty"`
	Stopped  bool          `json:"stopped,omitempty"`
	Chosen   *chosen       `json:"chosen,omitempty"`
	Before   []earlier     `json:"before,omitempty"`
	Took     *took         `json:"took,omitempty"`
	// Where it ran, when the place is what changed.
	Moved       bool   `json:"moved,omitempty"`
	Where       string `json:"where,omitempty"`
	Cwd         string `json:"cwd,omitempty"`
	FolderAt    string `json:"folder_at,omitempty"`
	FolderReal  string `json:"folder_real,omitempty"`
	Repo        string `json:"repo,omitempty"`
	GitProvider string `json:"git_provider,omitempty"`
	Branch      string `json:"branch,omitempty"`
	ClaudeHome  string `json:"claude_home,omitempty"`
}

// AgentOption is something that an agent can go on with here.
type AgentOption struct {
	Onto
	Name    string `json:"name"`              // of the model, as the register has it
	Runs    string `json:"runs"`              // the name of the program
	From    string `json:"from"`              // whose model it is: the subscription, or the source
	Paid    bool   `json:"paid,omitempty"`    // each answer costs something
	Now     bool   `json:"now,omitempty"`     // it runs on this
	Chosen  bool   `json:"chosen,omitempty"`  // by a person
	Untried bool   `json:"untried,omitempty"` // nobody has measured this model at such work
	Why     string `json:"why,omitempty"`     // it cannot be used now, in a sentence for a person
}

// ContinueOptions is what there is to choose from for one agent.
type ContinueOptions struct {
	Now     AgentOption   `json:"now"`
	Options []AgentOption `json:"options"`
	Role    *AgentOption  `json:"role,omitempty"`   // what its role says, when a person chose something else
	Places  []PlaceOption `json:"places,omitempty"` // where it can run, when there is more than one place
}

// Continues is where an agent stands that a person gave to another model.
type Continues struct {
	Step string `json:"step"` // see the steps below
	With string `json:"with"` // the name of the model
	// Place is where it goes when that is what changes: "here", or a place of the register.
	Place string `json:"place,omitempty"`
}

const (
	stepWaits  = "waits"  // for those that work for it, or until it runs
	stepNote   = "note"   // it finishes its step and writes its note
	stepStarts = "starts" // the next one starts
	stepReads  = "reads"  // the next lead reads, and this one still leads
)

func (d *desired) stands() bool {
	return d.shift != nil && d.shift.To != nil && d.shift.To.Stood
}

func (d *desired) runsOnto() Onto {
	return Onto{Choice{d.spec.AgentSlug, d.spec.StatSheet.ModelTier}, d.spec.ClaudeAccount}
}

func (r *Runtime) continuesLocked(d *desired) *Continues {
	if d.took != nil && d.took.Back != nil && d.took.Anew == nil && d.shift == nil && (d.state == stateQueued || d.state == stateStarting || d.state == stateWaiting) {
		c := &Continues{Step: stepStarts, With: d.runsOnto().shown()}
		if d.took.Back.Moved {
			c.Place = cmp.Or(d.spec.Where, here)
		}
		return c
	} else if d.shift == nil || d.shift.To == nil {
		return nil
	}
	c := &Continues{stepWaits, d.shift.To.shown(), d.shift.To.Where}
	switch next := r.desired[d.shift.Next]; {
	case next != nil && next.state == stateRuns:
		c.Step = stepReads
	case d.shift.Note != "":
		c.Step = stepStarts
	case !d.shift.Asked.IsZero():
		c.Step = stepNote
	}
	return c
}

// shown is the name that a person sees for the model.
func (c Choice) shown() string {
	set := register.Current()
	p, _ := set.Program(c.Program)
	if s, ok := sourceOf(p, c.Model); ok {
		return s.shownModel()
	}
	for _, s := range set.Providers {
		for _, m := range s.Models {
			if m.ID == c.Model && register.Fits(p, s) == register.Own {
				return m.Name
			}
		}
	}
	return cmp.Or(register.NameOf(c.Model), p.Name, c.Program)
}

// modelName is what a person reads for the model of an agent, "" when nobody knows which one it is.
func modelName(program, model string) string {
	if model == "" {
		return ""
	}
	return Choice{program, model}.shown()
}

// ShownModel is that name where nobody knows which program ran it: the log has only the model.
func ShownModel(model string) string {
	for _, p := range register.Current().Programs {
		if name := modelName(p.ID, model); name != register.NameOf(model) {
			return name
		}
	}
	return register.NameOf(model)
}

// programName is what a person reads for a program.
func programName(id string) string {
	p, _ := register.Current().Program(id)
	return cmp.Or(p.Name, id)
}

// ─── what there is to choose from ────────────────────────────────

// ContinueOptions are the models that an agent can go on with: those of each subscription, and those
// that cost per use. What cannot be used now is in it too, with the reason.
func (r *Runtime) ContinueOptions(name string) (ContinueOptions, error) {
	r.mu.Lock()
	d := r.wantedLocked(name)
	if d == nil || d.spec.itself {
		r.mu.Unlock()
		return ContinueOptions{}, fmt.Errorf("unknown agent %q", name)
	}
	is, past, choice, lead, where, far, runsOn, by := d.runsOnto(), d.took, d.chosen, r.leadsNowLocked(d), d.spec.Where, d.spec.Where != "", d.runsOn, d.spec.order()
	var info *SessionInfo
	if at := r.info[r.byName[name]]; at != nil {
		info = copyOf(at)
	}
	r.mu.Unlock()
	_, _, apart := r.ownCluster(where)
	is.Model = cmp.Or(is.Model, runsOn)
	if info != nil && register.IsClaude(is.Program) { // a person can change it in its terminal, and of the usual one nobody else knows the name
		if real := r.claudeRuntimeExtras(info).Model; real != "" {
			is.Model, _, _ = strings.Cut(real, "[")
		}
	}

	if hasNoModel(is.Program) {
		return ContinueOptions{Now: r.optionOf(is, nil, nil), Options: []AgentOption{}}, nil
	}
	c, rooms, table, now := r.Choices(by), r.forOrder(r.rooms(time.Now()), by), r.fitTable(), time.Now()
	c.Programs = slices.DeleteFunc(c.Programs, func(p ProgramChoice) bool { return p.Hidden })
	all := ContinueOptions{Options: []AgentOption{}}
	for _, p := range c.Programs {
		for _, s := range c.Providers {
			via := p.Providers[s.ID]
			if via == "" || !p.Installed && slices.ContainsFunc(c.Programs, func(o ProgramChoice) bool { return o.Installed && o.Providers[s.ID] != "" }) {
				continue
			}
			whose := []AgentOption{}
			if s.Plan != nil || s.Account == claudeAccountKind {
				maker := s.ID
				if s.Plan == nil {
					maker = ""
				}
				for _, one := range rooms {
					if one.maker == maker {
						whose = append(whose, AgentOption{Onto: Onto{Account: one.id}, From: one.name, Why: r.whyNotOn(one, is, rooms, past, now)})
					}
				}
			} else if source := (modelSource{provider: s.Provider, via: via, env: cmp.Or(s.Env, "AGENITY_MODEL_KEY")}); len(s.Accounts) > 0 || via != register.Own && r.gateKey(source, "", by) != "" {
				one := AgentOption{From: cmp.Or(s.Name, s.ID), Paid: via != register.Own}
				if err := r.today.spent(s.Provider, r.perDay(s.Provider)); err != nil {
					one.Why = "All that it may cost today is used up."
				}
				whose = append(whose, one)
			}
			for _, o := range whose {
				o.Program, o.Runs = p.ID, cmp.Or(p.Name, p.ID)
				switch {
				case !p.Installed:
					o.Why = o.Runs + " is not installed here."
				case p.Waits != "":
					o.Why = p.Waits
				case far && !p.AnySource && !r.keepsSignIn(where, p.ID): // it has a sign-in of its own there, and the next one gets another computer
					o.Why = "On another computer it needs a sign-in of its own. Add an agent for that."
				case apart && signerFor(p.ID) != nil && o.Why == "" && !r.signedInThere(o.Account):
					o.Why = "Nobody has signed in to it in the cluster yet. Connectors, \"Agents run on\", asks for it."
				}
				for _, m := range s.Models {
					o := o
					o.Model, o.Name = modelFor(via, s.ID, m.ID), m.Name
					if o.Now = o.Onto == is; o.Now {
						o.Why = ""
					}
					o.Chosen = choice != nil && o.Onto == choice.Onto
					o.Untried = !o.Now && !m.Leads && m.Measured["lead"] == 0 && (lead || len(m.Measured) == 0 && !table.Knows(p.ID, o.Model))
					all.Options = append(all.Options, o)
				}
			}
		}
	}
	slices.SortStableFunc(all.Options, func(a, b AgentOption) int { return cmp.Compare(asNumber(a.Paid), asNumber(b.Paid)) })
	all.Now = r.optionOf(is, rooms, all.Options)
	all.Now.Now = true
	if choice != nil {
		role := r.optionOf(r.asRole(choice.Role, is, all.Options), rooms, all.Options)
		role.Name, role.Untried, role.Chosen = cmp.Or(choice.RoleName, role.Name), false, false
		if role.Now = role.Program == is.Program && (role.Model == is.Model || role.Name == is.shown()); role.Now {
			role.Why = ""
		}
		all.Role = &role
	}
	all.Places = r.placesFor(name)
	return all, nil
}

// hasNoModel says whether a program is no agent but a shell. What Agenity types into one is run as a
// command, so nobody is asked there to hand over.
func hasNoModel(program string) bool {
	p, known := register.Current().Program(program)
	return known && len(p.Speaks) == 0
}

const connectAgain = "It has to be connected again, under your picture, My subscriptions."

// whyNotOn is why an agent cannot go on with the subscription s now, "" when it can. Of the one that
// it is on already it is known that it goes: whoever wants another model there gets it.
func (r *Runtime) whyNotOn(s room, is Onto, all []room, past *took, now time.Time) string {
	switch was := roomOf(all, is.Account); {
	case !s.works:
		return connectAgain
	case s.id == is.Account:
	case s.barred:
		return "Its maker does not let agents use it."
	case s.alone && (is.Account != "" && was.maker == s.maker || past != nil && !slices.Contains([]string{"", s.id}, past.Stays[s.maker])):
		return "Work that began on one ChatGPT subscription does not go to another one."
	case s.used >= r.shiftRules().From && s.reset.After(now):
		return "It is nearly used up, and is fresh again " + timeFor(s.reset) + "."
	case s.used >= r.shiftRules().From:
		return "It is nearly used up."
	}
	return ""
}

// optionOf is the option for something, also when the list does not have it.
func (r *Runtime) optionOf(is Onto, rooms []room, all []AgentOption) AgentOption {
	if i := slices.IndexFunc(all, func(o AgentOption) bool { return o.Onto == is }); i >= 0 {
		return all[i]
	}
	p, _ := register.Current().Program(is.Program)
	o := AgentOption{Onto: is, Name: is.shown(), Runs: cmp.Or(p.Name, is.Program), From: roomOf(rooms, is.Account).name}
	if s, ok := sourceOf(p, is.Model); ok && is.Account == "" {
		o.From, o.Paid = cmp.Or(s.provider.Name, s.provider.ID), true
	}
	if i := slices.IndexFunc(all, func(one AgentOption) bool { return one.Program == is.Program && one.Account == is.Account }); i >= 0 {
		o.Why = all[i].Why
	}
	return o
}

// asRole is what the role says, on a subscription that can be used now when there is one: the one it
// was on can be used up by now, and then the same work goes on beside it as in any shift.
func (r *Runtime) asRole(role, is Onto, all []AgentOption) Onto {
	fits := func(o AgentOption) bool {
		return o.Program == role.Program && (role.Model == "" || o.Model == role.Model) && o.Why == "" && !o.Paid
	}
	for _, account := range []string{is.Account, role.Account} {
		if account != "" && slices.ContainsFunc(all, func(o AgentOption) bool { return fits(o) && o.Account == account }) {
			role.Account = account
			return role
		}
	}
	if i := slices.IndexFunc(all, fits); role.Account != "" && i >= 0 {
		role.Account = all[i].Account
	}
	return role
}

// ─── the choice ──────────────────────────────────────────────────

// ContinueWith lets the agent called name go on with this, or with what its role says. It returns at
// once; FollowShifts does the rest. Asked twice for the same it does it once. What the agent runs on
// now ends a change that is on its way. The error is CouldRead where the next one could read what no agent may, and nobody
// has said that it can.
func (r *Runtime) ContinueWith(name string, to Onto, asRole bool, said ...Lets) error {
	r.mu.Lock()
	no := r.pausedNoLocked(r.wantedLocked(name))
	r.mu.Unlock()
	if no != nil {
		return no
	}
	all, err := r.ContinueOptions(name)
	if err != nil {
		return err
	}
	o := all.Now
	if hasNoModel(o.Program) {
		return SetupRefusal("This is a shell and no agent, so there is no work that another one could go on with.")
	} else if asRole {
		if all.Role == nil {
			return nil // nobody has chosen, so it runs on that
		}
		o = *all.Role
	} else if to != all.Now.Onto {
		i := slices.IndexFunc(all.Options, func(o AgentOption) bool { return o.Onto == to })
		if i < 0 {
			return SetupRefusal("This model is not here any more. Choose another one.")
		}
		o = all.Options[i]
	}
	if !o.Now {
		if why := r.notNow(o, all.Now.Account, time.Now()); why != "" {
			return SetupRefusal(why)
		}
	}

	defer r.wakeShifts()
	r.mu.Lock()
	d := r.wantedLocked(name)
	if d == nil {
		r.mu.Unlock()
		return fmt.Errorf("unknown agent %q", name)
	}
	wasShift, wasChosen, wasRests, told := d.shift, d.chosen, d.rests, false
	switch goes := d.shift != nil && d.shift.To != nil; {
	case d.led != "" || d.took != nil && d.took.From != "":
		err = SetupRefusal("This one is here only while the lead changes. Choose for the lead itself when that is done.")
	case goes && d.shift.To.Onto == o.Onto && d.shift.To.AsRole == asRole:
		r.mu.Unlock()
		return nil
	case d.shift != nil && d.shift.Next != "":
		err = SetupRefusal("Another lead is about to take over, and reads. Choose again when it leads.")
	case d.took != nil && d.took.Back != nil && d.took.Anew != nil:
		err = SetupRefusal("It has just begun a new conversation. Choose again in a minute.")
	case d.took != nil && d.took.Back != nil:
		err = SetupRefusal(fmt.Sprintf("It has just begun on %s. Choose again in a minute.", d.runsOnto().shown()))
	case o.Now:
		if asRole {
			d.chosen = nil
		}
		if goes {
			told, d.shift = !d.shift.Asked.IsZero() && !d.stands(), nil
		}
	default:
		if no := r.couldReadLocked(SpawnSpec{Where: d.spec.Where, Lets: lets(said)}); no != nil {
			err = no
			break
		}
		if d.shift == nil || d.shift.To.moves() {
			d.shift = &shift{}
		} else {
			d.shift = new(*d.shift)
		}
		d.shift.To, d.rests = &wanted{Onto: o.Onto, AsRole: asRole, Now: all.Now.Name, lets: lets(said)}, nil
		if d.stopped || d.state == stateOff {
			d.shift.To.Stood = true
			d.shift.Note, d.shift.Made, d.shift.Begin, d.shift.Asked = stoodNote, true, true, time.Now()
		}
	}
	if err == nil {
		if err = r.saveLocked(d); err != nil {
			d.shift, d.chosen, d.rests, told = wasShift, wasChosen, wasRests, false
		}
	}
	r.mu.Unlock()
	if told {
		r.saysItStays(d, true)
	}
	r.broadcast()
	return err
}

// cannotGo is why d does not go on with what a person chose after all, asked right before the change:
// a note can take some minutes, and a person can have used the subscription elsewhere.
func (r *Runtime) cannotGo(d *desired, to Onto, now time.Time) string {
	r.mu.Lock()
	name, is := d.spec.Name, d.spec.ClaudeAccount
	r.mu.Unlock()
	all, err := r.ContinueOptions(name)
	if err != nil {
		return ""
	}
	if !slices.ContainsFunc(all.Options, func(o AgentOption) bool { return o.Program == to.Program && o.Account == to.Account }) {
		return to.shown() + " is not here any more."
	}
	return r.notNow(r.optionOf(to, r.rooms(now), all.Options), is, now)
}

// notNow asks the subscription of o too whether it takes an agent; is is the one that the agent has.
func (r *Runtime) notNow(o AgentOption, is string, now time.Time) string {
	why := o.Why
	if why == "" && o.Account != "" && !r.takesAgent(o.Account, now) {
		if a, plan := r.planByAccount(o.Account); !plan || a.Ended {
			why = connectAgain
		} else if o.Account != is { // on the same one another model goes, see whyNotOn
			why = "It is nearly used up."
		}
	}
	if why == "" {
		return ""
	}
	return o.Name + " cannot be used now. " + why
}

// staysAsItIs ends a change that cannot be: the agent goes on, and the person reads why.
func (r *Runtime) staysAsItIs(d *desired, why string) {
	r.mu.Lock()
	if r.desired[d.id] != d || d.shift == nil || d.shift.To == nil {
		r.mu.Unlock()
		return
	}
	stood, now := d.shift.To.Stood, d.shift.To.Now
	d.shift = nil
	_ = r.saveLocked(d)
	r.mu.Unlock()
	stays := "It goes on as before"
	if stood {
		stays = "It is stopped as before"
	} else {
		r.saysItStays(d, true)
	}
	if now != "" {
		stays += ", on " + now
	}
	r.tellPerson(d, why+" "+stays+".")
	r.broadcast()
}

// goesOnto puts n on what a person chose, in the place of d. From then on the choice stays with the
// agent.
func (n *desired) goesOnto(w wanted, d *desired, was room) {
	if d.took != nil {
		n.took.Had, n.took.Stays = maps.Clone(d.took.Had), maps.Clone(d.took.Stays)
	}
	if was.alone {
		if n.took.Stays == nil {
			n.took.Stays = map[string]string{}
		}
		n.took.Stays[was.maker] = was.id
	}
	if d.spec.ClaudeAccount != "" && d.spec.ClaudeAccount != w.Account { // it can come back to this maker in a later shift
		if n.took.Had == nil {
			n.took.Had = map[string]worker{}
		}
		n.took.Had[was.maker] = worker{d.spec.AgentSlug, d.spec.StatSheet.ModelTier}
	}
	n.spec.AgentSlug, n.spec.StatSheet.ModelTier = w.Program, w.Model
	n.spec.ClaudeAccount, n.spec.ClaudeTokenID = w.Account, ""
	if w.Account != "" && !register.IsClaude(w.Program) {
		n.spec.ClaudeTokenID = w.Account
	}
	if w.Program != d.spec.AgentSlug {
		n.spec.AgentArgs = nil
	}
	n.chosen = nil
	if !w.AsRole {
		n.chosen = &chosen{Onto: w.Onto, Role: d.runsOnto(), RoleName: w.Now}
		if d.chosen != nil {
			n.chosen.Role, n.chosen.RoleName = d.chosen.Role, d.chosen.RoleName
		}
	}
}

// ranOnto is what lets d go on when the one after it does not start.
func (d *desired) ranOnto(now string) *ranOn {
	return &ranOn{
		Onto: d.runsOnto(), Now: now, TokenID: d.spec.ClaudeTokenID, Talk: d.conversation, Args: d.spec.AgentArgs, ArgsLost: d.argsLost,
		Stopped: d.stopped || d.state == stateOff, Chosen: d.chosen, Before: d.before, Took: d.took, Kept: d.moves.Kept, OpenCode: d.moves.OpenCode,
	}
}

// begun is the line for the person about what an agent runs on now, before its own first sentence.
func (r *Runtime) begun(on Onto, was string, note, asRole bool) string {
	o := r.optionOf(on, r.rooms(time.Now()), nil)
	line := "Goes on as " + o.Name + " now"
	if asRole {
		line += ", as its role says"
	}
	if on.Program != was {
		line += ", with " + o.Runs
	}
	if o.Paid {
		line += ". This model costs per use."
	} else {
		line += fmt.Sprintf(", on %q.", o.From)
	}
	if !note {
		line += " There was no note, so it goes on from the tickets and the commits."
	}
	return line
}

// ─── when the new one does not start ─────────────────────────────

// RefusedModel is said by the gate when the source of a model gives an agent no answer. Only for one
// that has just begun on it that is a reason to go back; others wait until somebody puts it right.
// It says whether it was one.
func (r *Runtime) RefusedModel(agent string, status int) bool {
	r.mu.Lock()
	d := r.desired[agent]
	if d == nil || d.took == nil || d.took.Worked || d.answered || (d.took.Back == nil || d.took.Anew != nil) && !r.chosenNextLocked(d) {
		r.mu.Unlock()
		return false
	}
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		d.refused = "its source does not let Agenity in any more"
	case http.StatusPaymentRequired:
		d.refused = "there is no money left for it"
	case http.StatusNotFound:
		d.refused = "its source does not have this model"
	}
	is := d.refused != ""
	r.mu.Unlock()
	r.wakeShifts()
	return is
}

// chosenNextLocked says whether d is the next lead because a person chose it.
func (r *Runtime) chosenNextLocked(d *desired) bool {
	old := r.desired[d.took.From]
	return old != nil && old.shift != nil && old.shift.To != nil
}

// whyItDoesNot is why an agent that a person has just chosen does not work, "" as long as it may.
// The caller holds mu.
func (r *Runtime) whyItDoesNot(d *desired, h *Halt) string {
	if h == nil {
		h = d.halt
	}
	switch {
	case h != nil && h.Kind == HaltSignIn:
		return "its subscription needs a new sign-in"
	case h != nil && h.Kind == HaltLimit:
		return "the limit of its subscription is reached"
	case h != nil && h.Kind == HaltModel:
		return "its subscription does not have this model"
	case h != nil && (h.Kind == HaltDay || h.Kind == HaltMoney):
		return "the money for it is used up"
	case h != nil:
		return "its maker does not let agents use this subscription"
	case d.refused != "" && !d.answered:
		return d.refused
	}
	return d.whyNoStart()
}

// whyNoStart is why its program does not run, "" when nothing says so. The caller holds mu.
func (d *desired) whyNoStart() string {
	switch {
	case d.state == stateFailed, d.state == stateOff && d.lastError != "", d.state == stateWaiting && d.tries > 0:
		why := d.lastError
		if d.output != "" {
			why += ": " + d.output
		}
		return strings.TrimSuffix(cmp.Or(why, "nobody knows why"), ".")
	case d.state == stateStopped && d.ended != "": // its program ended by itself, and no person stopped it
		return strings.TrimSuffix(d.ended, ".")
	}
	return ""
}

// haltOf is h, and for an agent that signs in to ChatGPT what is known of its account.
func (r *Runtime) haltOf(d *desired, h *Halt) *Halt {
	r.mu.Lock()
	program, account, runs := d.spec.AgentSlug, d.spec.ClaudeAccount, d.state == stateRuns
	r.mu.Unlock()
	if h == nil && runs && account != "" && signerFor(program) == codexSigns {
		return r.codexHalt(account)
	}
	return h
}

// worksOrGoesBack looks after one that goes on as a person chose, until its model has answered it. Of
// a program with a sign-in of its own nobody hears that: there it is enough that it runs for a minute
// and nothing is wrong.
func (r *Runtime) worksOrGoesBack(d *desired, now time.Time, h *Halt) {
	h = r.haltOf(d, h)
	r.mu.Lock()
	if d.took != nil && d.took.Moved != nil {
		r.mu.Unlock()
		r.movedOrGoesBack(d, now, h)
		return
	}
	if r.desired[d.id] != d || d.took == nil || d.took.Back == nil || d.shift != nil {
		r.mu.Unlock()
		return
	}
	info, why, least := r.info[r.byName[d.spec.Name]], r.whyItDoesNot(d, h), time.Minute
	p, _ := register.Current().Program(d.spec.AgentSlug)
	if _, gate := sourceOf(p, d.spec.StatSheet.ModelTier); d.answered {
		least = 0
	} else if gate { // it says so itself, see RefusedModel, and another computer can need minutes to start
		least = 10 * time.Minute
	}
	switch {
	case why != "" || d.state != stateRuns || info == nil || !d.took.Told || now.Sub(info.CreatedAt) <= least:
	case info.Exited: // markExited says it otherwise, a moment after the end
		why = strings.TrimSuffix(cmp.Or(d.ended, "its program ended right after its start"), ".")
	default:
		d.took.Worked, d.took.Back = true, nil
		_ = r.saveLocked(d)
	}
	r.mu.Unlock()
	if why != "" {
		r.goesBack(d, why, now)
	}
}

// saysWhy gives the person the line about an agent that went back, also when the daemon ended before.
func (r *Runtime) saysWhy(d *desired) {
	r.mu.Lock()
	line := ""
	if d.took != nil {
		line = d.took.Says
	}
	r.mu.Unlock()
	if line == "" {
		return
	}
	r.tellPerson(d, line)
	r.mu.Lock()
	defer r.mu.Unlock()
	if d.took != nil && d.took.Says == line { // else there is something new to say
		d.took.Says = ""
	}
	_ = r.saveLocked(d)
}

// goesBack lets the one before d go on where it stopped, with what d did not do. It is one change of
// the row, so there is an agent at any time.
func (r *Runtime) goesBack(d *desired, why string, now time.Time) {
	session, release, ok := r.holds(d)
	if !ok {
		return
	}
	r.saying.Lock()
	r.mu.Lock()
	if r.desired[d.id] != d || d.took == nil || d.took.Back == nil || session == "" && d.state == stateStarting {
		r.mu.Unlock()
		r.saying.Unlock()
		release()
		return
	}
	was, b, with, name := *d, d.took.Back, d.runsOnto().shown(), d.spec.Name
	stays := "It goes on as before"
	if b.Stopped {
		stays = "It is stopped as before"
	}
	if b.Now != "" {
		stays += ", on " + b.Now
	}
	t := &took{Says: fmt.Sprintf("%s did not start: %s. %s.", with, why, stays),
		Name: name, On: d.took.On, Note: d.took.Note, At: now, Since: d.took.Since, Begin: true, Again: true}
	if b.Took != nil {
		t.Had, t.Stays = b.Took.Had, b.Took.Stays
	}
	t.Text = againText(with, why, d.took.Note)
	d.spec.AgentSlug, d.spec.StatSheet.ModelTier, d.spec.AgentArgs, d.argsLost = b.Program, b.Model, b.Args, b.ArgsLost
	d.spec.ClaudeAccount, d.spec.ClaudeTokenID, d.runsOn = b.Account, b.TokenID, ""
	d.conversation, d.start, d.before, d.chosen, d.took = b.Talk, "", b.Before, b.Chosen, t
	d.attempts, d.stops, d.tries, d.next, d.halt, d.rests, d.refused, d.answered = 0, 0, 0, time.Time{}, nil, nil, "", false
	d.lastError, d.output, d.ended, d.missing = "", "", "", time.Time{}
	if d.state, d.stopped = stateQueued, b.Stopped; b.Stopped {
		d.state = stateStopped
	}
	left := r.movesBackLocked(d, was, b, why, now)
	if k := b.Kept; !b.Moved && k != nil && k.Talk != "" { // its files are as the other one leaves them
		now := luggage{At: k.At}
		if d.moves.Kept != nil {
			now = *d.moves.Kept
		}
		now.Talk, now.Record = k.Talk, k.Record
		d.moves.Kept = &now
	}
	if !b.Moved {
		d.moves.OpenCode = b.OpenCode
	}
	if d.far != nil { // the work of one that has moved, and did not start, is where it was
		d.far.others, d.far.gives = !b.Moved, d.far.gives || b.Moved
	}
	err := r.saveLocked(d)
	if err != nil {
		*d, left = was, nil
	}
	r.mu.Unlock()
	r.saying.Unlock()
	if err == nil && session != "" {
		if err := r.stop(name, session); err != nil {
			fmt.Fprintf(os.Stderr, "[agenity-shifts] %s: %v\n", name, err)
		}
	}
	release()
	if left != nil {
		_ = r.endFar(left)
	}
	if err != nil {
		return // nothing changed, and it is tried again
	}
	r.saysWhy(d)
	if !b.Stopped {
		r.startsNow(d)
	}
	r.broadcast()
}
