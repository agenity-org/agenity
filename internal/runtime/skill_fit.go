package runtime

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/fit"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/skills"
)

// How much of a skill an agent gets follows from its model and its program (docs/adr/0016).
// Agenity measures that itself: an agent does an exercise three times, without the skill, with
// its light and with its full version, and the lightest one that is as good as the best stays.

// trialTeam is the team of the agents that do the exercises.
const trialTeam = "skill-check"

// trialFolder is how their folders begin, beside those of the clones.
const trialFolder = "." + trialTeam + "-"

// isPractice says whether a skill tells how a kind of work is done well, which a model may
// know already. What a person wrote, and what is about Agenity, no model knows.
func isPractice(one skills.Skill) bool {
	return one.ReadOnly && !one.House && one.OrgOverrideBody == ""
}

// toldOf is how much of a skill a model is told. Of one that a person has made nothing is known but what they say themselves, and
// without that each model gets it whole.
func toldOf(table fit.Table, one skills.Skill, program, model string) fit.Entry {
	is := table.For(one.ID, program, model)
	if !one.ReadOnly && is.By != fit.ByPerson {
		return fit.Entry{Level: fit.Full}
	}
	return is
}

// modelNow is the name of the model that an agent runs on, "" when nobody knows it.
func (r *Runtime) modelNow(spec SpawnSpec) string {
	program, _ := register.Current().Program(spec.AgentSlug)
	if choice := cmp.Or(r.modelOf(program, spec), r.firstModel(program, spec.order())); choice != "" {
		return choice
	}
	for _, s := range register.Current().Providers { // a program with a sign-in of its own
		if register.Fits(program, s) == register.Own && len(s.Models) > 0 {
			return s.Models[0].ID
		}
	}
	return ""
}

// fitTable is what is known about models and skills here.
func (r *Runtime) fitTable() fit.Table {
	t, err := fit.Load(r.stateDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-skills] what was measured here cannot be read, only what the connectors bring counts: %v\n", err)
	}
	return t.With(register.Current().Fits).Under(r.Rules().Numbers())
}

// ---- what a person sees ----

// SkillFit is the table for a person: each skill with what it asks for, each model that agents
// here use, and which version it gets.
type SkillFit struct {
	Skills []SkillText `json:"skills"`
	Models []ModelFit  `json:"models"`
	// Checks: a model that nobody has measured is measured by itself when it costs little.
	Checks bool   `json:"checks"`
	Trial  *Trial `json:"trial,omitempty"` // the one that runs, else the last one that failed
}

// SkillText is a skill with its versions.
type SkillText struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	What       string `json:"what"`
	Asks       string `json:"asks,omitempty"`
	Light      string `json:"light,omitempty"`
	Full       string `json:"full"`
	Everybody  bool   `json:"everybody"`  // every model gets the full one
	Always     bool   `json:"always"`     // and every agent, whatever its roles are
	Measurable bool   `json:"measurable"` // Agenity has an exercise for it
	Own        bool   `json:"own"`        // a person has made it: a model gets it whole, or not at all when they say so
}

// ModelFit is a model on a program.
type ModelFit struct {
	Program string               `json:"program"`
	Model   string               `json:"model"`
	Fits    map[string]fit.Entry `json:"fits"` // by the ID of the skill
	States  map[string]fit.State `json:"states"`

	ProgramName string `json:"program_name"` // both as a person reads them
	ModelName   string `json:"model_name"`
}

// Trial is a measurement.
type Trial struct {
	Program string    `json:"program"`
	Model   string    `json:"model"`
	Name    string    `json:"model_name"` // as a person reads it
	Since   time.Time `json:"since"`
	Skill   string    `json:"skill,omitempty"` // the one that is measured now
	Step    int       `json:"step,omitempty"`
	Of      int       `json:"of,omitempty"`
	Failed  string    `json:"failed,omitempty"` // why it ended without a result
}

type trials struct {
	mu   sync.Mutex
	now  *Trial
	wait time.Duration // for the answer of an agent
	look time.Duration
}

// SkillFit is what is known now.
func (r *Runtime) SkillFit() SkillFit {
	f := SkillFit{Skills: []SkillText{}, Models: []ModelFit{}, Checks: !r.Setup().NoSkillChecks}
	r.trials.mu.Lock() // before the table: when it says that nothing is measured any more, all is in there
	if r.trials.now != nil {
		f.Trial = new(*r.trials.now)
	}
	r.trials.mu.Unlock()
	var choices []skills.Skill
	for _, one := range r.Rules().Skills() {
		text := SkillText{ID: one.ID, Name: one.Name, What: one.Description, Asks: one.Asks, Light: one.Light, Full: one.EffectiveBody(), Own: !one.ReadOnly, Always: one.Everybody}
		text.Everybody = !isPractice(one) && !text.Own
		text.Measurable = slices.ContainsFunc(fit.Exercises(), func(e fit.Exercise) bool { return e.Skill == one.ID && isPractice(one) })
		if f.Skills = append(f.Skills, text); !text.Everybody {
			choices = append(choices, one)
		}
	}
	table := r.fitTable()
	for _, m := range r.modelsInUse() {
		one := ModelFit{Program: m.program, Model: m.model, Fits: map[string]fit.Entry{}, States: map[string]fit.State{}, ProgramName: programName(m.program), ModelName: modelName(m.program, m.model)}
		for _, skill := range choices {
			is := toldOf(table, skill, m.program, m.model)
			one.Fits[skill.ID], one.States[skill.ID] = is, table.State(is, time.Now())
		}
		f.Models = append(f.Models, one)
	}
	return f
}

type usedModel struct {
	program, model, account string
	by                      Order    // who ordered the work of an agent that uses it, and pays for the measuring
	skills                  []string // of the agents that work on it
}

// modelsInUse are the models of the agents that there are, each once for each program.
func (r *Runtime) modelsInUse() (all []usedModel) {
	r.mu.Lock()
	var specs []SpawnSpec
	for _, d := range r.desired {
		if d.spec.Team != trialTeam && d.led == "" {
			spec := d.spec
			spec.runsOn = cmp.Or(d.runsOn, d.spec.StatSheet.ModelTier)
			specs = append(specs, spec)
		}
	}
	r.mu.Unlock()
	for _, spec := range specs {
		one := usedModel{spec.AgentSlug, r.modelNow(spec), cmp.Or(spec.ClaudeTokenID, spec.ClaudeAccount), spec.order(), slices.Clone(spec.Skills)}
		if one.model == "" {
			continue
		}
		if i := slices.IndexFunc(all, func(is usedModel) bool { return is.program == one.program && fit.Name(is.model) == fit.Name(one.model) }); i >= 0 {
			all[i].skills = append(all[i].skills, one.skills...)
		} else {
			all = append(all, one)
		}
	}
	slices.SortFunc(all, func(a, b usedModel) int {
		return cmp.Or(strings.Compare(a.model, b.model), strings.Compare(a.program, b.program))
	})
	return all
}

// ChooseSkillFit is the word of a person about a skill on a model. "" takes it back.
func (r *Runtime) ChooseSkillFit(skill, program, model string, level fit.Level) error {
	all := r.SkillFit().Skills
	i := slices.IndexFunc(all, func(s SkillText) bool { return s.ID == skill && !s.Everybody })
	if i < 0 {
		return fmt.Errorf("there is no skill %q that some models get and others not", skill)
	}
	if level == fit.Light && all[i].Light == "" {
		return fmt.Errorf("the skill %q has no light text", skill)
	}
	if fit.Name(model) == "" {
		return errors.New("which model?")
	}
	return fit.Put(r.stateDir, fit.Entry{Skill: skill, Program: program, Models: []string{fit.Name(model)}, Level: level, On: time.Now().UTC().Format(time.DateOnly), By: fit.ByPerson})
}

// ---- measuring ----

// ErrTrial says why nothing is measured now. Its text is for a person.
type ErrTrial string

func (e ErrTrial) Error() string { return string(e) }

// MeasureSkills measures a model that an agent here uses. Without all it measures only what
// nobody knows yet, or what is old. It returns at once; SkillFit says how far it is. It runs on a subscription
// of the person who asks for it.
func (r *Runtime) MeasureSkills(program, model string, all bool, person string) error {
	used := r.modelsInUse()
	i := slices.IndexFunc(used, func(m usedModel) bool { return m.program == program && fit.Name(m.model) == fit.Name(model) })
	if i < 0 {
		return ErrTrial("No agent here uses this model with this program.")
	}
	todo, m := r.unmeasured(used[i], all), used[i]
	if len(todo) == 0 {
		return ErrTrial("All of it is measured.")
	}
	if m.by = (Order{Person: person, Team: trialTeam}); !r.MayRunOn(m.account, m.by) {
		m.account = "" // the start takes one of theirs, or says that there is none
	}
	return r.begin(m, todo)
}

func (r *Runtime) begin(m usedModel, todo []fit.Exercise) error {
	if r.OnlyElsewhere(m.program) {
		return ErrTrial("This program runs only on other machines here, and Agenity measures on its own.")
	}
	if err := r.couldRead(SpawnSpec{}); err != nil {
		return ErrTrial("To measure, agents work beside Agenity for a moment. " + err.Error() + ".")
	}
	left := r.memoryNow()
	r.mu.Lock()
	no := r.noMemoryLocked(left, m.program, int64(len(fit.Levels)), nil) // all versions side by side
	r.mu.Unlock()
	if no != nil {
		return ErrTrial(fmt.Sprintf("To measure, %d agents work at the same time. %v.", len(fit.Levels), no))
	}
	r.trials.mu.Lock()
	defer r.trials.mu.Unlock()
	if r.trials.now != nil && r.trials.now.Failed == "" {
		return ErrTrial(fmt.Sprintf("Agenity is measuring %s now. One after the other.", r.trials.now.Name))
	}
	trial := &Trial{Program: m.program, Model: m.model, Name: modelName(m.program, m.model), Since: time.Now().UTC(), Of: len(todo) * rounds}
	r.trials.now = trial
	go func() {
		err := r.measure(m, todo, func(step int, skill string) {
			r.trials.mu.Lock()
			defer r.trials.mu.Unlock()
			trial.Step, trial.Skill = step, skill
		})
		r.trials.mu.Lock()
		defer r.trials.mu.Unlock()
		if r.trials.now = nil; err != nil {
			fmt.Fprintf(os.Stderr, "[agenity-skills] %s was not measured: %v\n", m.model, err)
			trial.Failed, trial.Skill = err.Error(), ""
			r.trials.now = trial
		}
	}()
	return nil
}

func (r *Runtime) unmeasured(m usedModel, all bool) (todo []fit.Exercise) {
	table, now := r.fitTable(), time.Now()
	for _, e := range fit.Exercises() {
		if is := table.For(e.Skill, m.program, m.model); all || table.State(is, now) == fit.Tried {
			todo = append(todo, e)
		}
	}
	return todo
}

// measure does the exercises one after the other, each one with all versions side by side.
func (r *Runtime) measure(m usedModel, todo []fit.Exercise, at func(step int, skill string)) error {
	state, err := r.stateFolder()
	if err != nil {
		return err
	}
	base := filepath.Join(state, "workspaces")
	if err := os.MkdirAll(base, 0o700); err != nil {
		return err
	}
	var counts map[fit.Level]fit.Count
	for i := range len(todo) * rounds {
		e := todo[i/rounds]
		at(i+1, e.Skill)
		if i%rounds == 0 {
			counts = map[fit.Level]fit.Count{}
		}
		dir, err := os.MkdirTemp(base, trialFolder)
		if err != nil {
			return err
		}
		errs := []error{}
		var mu sync.Mutex
		var wg sync.WaitGroup
		for _, level := range fit.Levels {
			wg.Go(func() {
				c, err := r.tryOnce(m, e, level, filepath.Join(dir, string(level)))
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					errs = append(errs, err)
					return
				}
				counts[level] = counts[level].And(c)
			})
		}
		wg.Wait()
		_ = os.RemoveAll(dir) // only what stands above was in it
		if len(errs) > 0 {    // two of three say nothing
			return errs[0]
		}
		if i%rounds < rounds-1 {
			continue
		}
		if err := fit.Put(r.stateDir, fit.Entry{Skill: e.Skill, Program: m.program, Models: []string{fit.Name(m.model)}, Level: fit.Decide(counts, r.Rules().Numbers().More), On: time.Now().UTC().Format(time.DateOnly), By: fit.Here, Counts: counts}); err != nil {
			return err
		}
	}
	return nil
}

// tryOnce lets one agent do an exercise.
func (r *Runtime) tryOnce(m usedModel, e fit.Exercise, level fit.Level, dir string) (c fit.Count, err error) {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return c, err
	}
	if err := os.WriteFile(filepath.Join(dir, fit.PiecesFile), []byte(e.Text()), 0o600); err != nil {
		return c, err
	}
	name := "check-" + e.Skill + "-" + string(level)
	info, _, err := r.Spawn(SpawnSpec{
		Name: name, AgentSlug: m.program, Team: trialTeam, Role: RoleWorker, Cwd: dir, Skills: []string{e.Skill}, trial: level,
		For: m.by.Person, ClaudeTokenID: m.account, StatSheet: AgentStatSheet{ModelTier: m.model, TokenBudgetUSD: trialUSD}, DisableGraphify: true,
	})
	if err != nil {
		return c, err
	}
	defer func() {
		r.mu.Lock()
		if d := r.desired[info.AgentID]; d != nil {
			c.Tokens, c.USD = d.spent.In+d.spent.Out, math.Round((d.spent.USD+d.spent.Worth)*1e4)/1e4
		}
		r.mu.Unlock()
		if gone := r.Stop(name); gone != nil && err == nil {
			err = gone
		}
	}()
	r.typeTo(info.ID, fit.Task)
	why := fmt.Errorf("%s gave no answer within %s", modelName(m.program, m.model), r.trials.wait)
	for end := time.Now().Add(r.trials.wait); time.Now().Before(end); time.Sleep(r.trials.look) {
		if _, now := r.Get(name); now == nil || now.Exited {
			return c, fmt.Errorf("the agent %s ended before it had an answer", name)
		}
		b, err := r.readIn(filepath.Join(dir, fit.AnswerFile))
		if err != nil {
			continue
		}
		if c, err = e.Grade(b); err == nil {
			return c, nil
		}
		why = err // it may be writing still
	}
	return c, why
}

// readIn reads a small file that an agent wrote in its folder, and follows no link out of it.
func (r *Runtime) readIn(path string) ([]byte, error) {
	in, name, err := r.within(path)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	if is, err := in.Lstat(name); err != nil || !is.Mode().IsRegular() {
		return nil, cmp.Or(err, os.ErrInvalid)
	}
	f, err := in.OpenFile(name, os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, 64<<10))
}

// ---- by itself ----

const (
	rounds   = 2                   // of each exercise: one alone is too much chance
	trialUSD = 0.50                // at most for one agent
	trialIn  = 3 * rounds * 40_000 // tokens for it, about: three agents in a round
	trialOut = 3 * rounds * 8_000  //

	trialEvery = time.Minute * 10
)

// KeepSkillsMeasured measures each model that comes into use and that nobody has measured,
// and again when that was long ago: one skill after the other, and only those that an agent on
// this model works with. It ends with the daemon.
func (r *Runtime) KeepSkillsMeasured() {
	r.endOldTrials()
	go func() {
		for range time.Tick(trialEvery) {
			r.mu.Lock()
			over := r.stopping
			r.mu.Unlock()
			if over {
				return
			}
			r.measureNext()
		}
	}()
}

// endOldTrials takes away the agents of a measurement that the end of a daemon cut off.
func (r *Runtime) endOldTrials() {
	r.mu.Lock()
	var names []string
	for _, d := range r.desired {
		if d.spec.Team == trialTeam && strings.HasPrefix(d.spec.Name, "check-") {
			names = append(names, d.spec.Name)
		}
	}
	r.mu.Unlock()
	for _, name := range names {
		_ = r.Stop(name)
	}
	if state, err := r.stateFolder(); err == nil {
		left, _ := filepath.Glob(filepath.Join(state, "workspaces", trialFolder+"*"))
		for _, dir := range left {
			_ = os.RemoveAll(dir)
		}
	}
}

func (r *Runtime) measureNext() {
	if r.Setup().NoSkillChecks {
		return
	}
	r.trials.mu.Lock()
	last := r.trials.now
	r.trials.mu.Unlock()
	for _, m := range r.modelsInUse() {
		if last != nil && (last.Failed == "" || last.Model == m.model && last.Program == m.program) {
			continue // it runs, or it has just failed: only a person tries that again
		}
		todo := slices.DeleteFunc(r.unmeasured(m, false), func(e fit.Exercise) bool { return !slices.Contains(m.skills, e.Skill) })
		if len(todo) > 0 && r.cheapNow(m) {
			_ = r.begin(m, todo[:1])
			return
		}
	}
}

// cheapNow says whether measuring one skill costs so little that nobody has to be asked: no more
// cents than a person allows (internal/rules), or on a subscription that has room.
func (r *Runtime) cheapNow(m usedModel) bool {
	program, ok := register.Current().Program(m.program)
	if !ok {
		return false
	}
	if source, paid := sourceOf(program, m.model); paid && source.provider.Plan == nil {
		p := source.model.Price
		return p != nil && (p.In*trialIn+p.Out*trialOut)/1e6 <= float64(r.Rules().Numbers().Cents)/100
	}
	i := slices.IndexFunc(r.Economy(Everybody(), nil).Subscriptions, func(s SubscriptionLeft) bool { return s.ID == m.account })
	if i < 0 {
		return false
	}
	s := r.Economy(Everybody(), nil).Subscriptions[i]
	most := func(id limits.ID) float64 { return float64(r.Limit("", id)) } // a subscription that is fuller is for the work
	return !s.Ended && s.Five != nil && s.Five.Used <= most(limits.TrialShort) && s.Week != nil && s.Week.Used <= most(limits.TrialWeek)
}
