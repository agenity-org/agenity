package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// While no subscription of the person answers, Agenity itself answers on a model that is paid by
// use, when one is connected (docs/adr/0019). No other program is started for that: the daemon asks
// the model with the same instructions and the same four tools, one message after the other, and
// tries the subscription again after a while.

// triesAgain is how long it stays on that model before the subscription is asked again.
const triesAgain = 10 * time.Minute

// instead is what the daemon knows about that. itself.mu guards it.
type instead struct {
	until   time.Time // from then on the subscription is asked first again
	answers bool      // the turn that runs is one of that model
	missed  bool      // the conversation on the subscription has not heard what was said meanwhile
	told    bool      // the person knows that this model answers
}

// insteadModel is the cheapest one that its source marks for Agenity itself (speaks) and that the
// daemon can call.
func (r *Runtime) insteadModel() (best modelSource, ok bool) {
	out := func(s modelSource) float64 {
		if s.model.Price == nil {
			return 0
		}
		return s.model.Price.Out
	}
	for _, p := range register.Current().Providers {
		if p.Offers[register.OpenAIChat] == "" {
			continue
		}
		for _, m := range p.Models {
			s := modelSource{provider: p, model: m, via: register.OpenAIChat, env: cmp.Or(p.Env, "AGENITY_MODEL_KEY")}
			if m.Speaks && (!ok || out(s) < out(best)) && r.gateKey(s, "") != "" {
				best, ok = s, true
			}
		}
	}
	return best, ok
}

// InsteadCall is the way for one call of it.
func (r *Runtime) InsteadCall() (ModelCall, error) {
	s, ok := r.insteadModel()
	if !ok {
		return ModelCall{}, fmt.Errorf("%w that can answer in place of a subscription", ErrNoModel)
	}
	if err := r.today.spent(s.provider); err != nil {
		return ModelCall{}, err
	}
	_, address := s.kit()
	return ModelCall{Address: address, Via: s.via, Key: r.gateKey(s, ""), Model: s.model, source: s.provider.ID, agent: itselfID}, nil
}

// canInstead says whether there is such a model here.
func (r *Runtime) canInstead() bool {
	r.itself.mu.Lock()
	ask := r.itself.hooks.Instead
	r.itself.mu.Unlock()
	if ask == nil {
		return false
	}
	_, ok := r.insteadModel()
	return ok
}

// onInstead says whether that model answers now: a subscription has refused a short while ago, or
// Agenity does not run on one and is not about to.
func (r *Runtime) onInstead() bool {
	if !r.canInstead() {
		return false
	}
	t := &r.itself
	t.mu.Lock()
	runs, until, why := t.hooks.Runs, t.instead.until, t.why
	t.mu.Unlock()
	if time.Now().Before(until) {
		return true
	}
	r.mu.Lock()
	d := r.desired[itselfID]
	started, fails := d != nil, d != nil && d.state != stateRuns && d.lastError != ""
	r.mu.Unlock()
	if started {
		return fails
	}
	if why != "" {
		return true
	}
	_, _, ok := runs()
	return !ok
}

// goesInstead lets that model answer what a subscription did not, which is lost or still under way,
// and what comes after it for a while. All of it changes in one step: else the next message could be
// typed into the conversation that was refused, and be answered before this one. false when there is
// no such model. The person hears once what has happened and what helps.
func (r *Runtime) goesInstead(lost []Heard, what, helps string) bool {
	if !r.canInstead() {
		return false
	}
	s, _ := r.insteadModel()
	t := &r.itself
	t.mu.Lock()
	t.hearsAgainLocked()
	t.waits = slices.Concat(lost, t.waits)
	t.instead.until, t.instead.missed = time.Now().Add(triesAgain), true
	told := t.instead.told
	t.instead.told = true
	t.mu.Unlock()
	fmt.Fprintf(os.Stderr, "[agenity-itself] %s/%s answers for now\n", s.provider.ID, s.model.ID)
	if !told {
		r.HumanInbox(Itself, paidByUse(what, s, helps))
	}
	r.typeToItself()
	return true
}

// paidByUse is how the person hears that this model answers.
func paidByUse(what string, s modelSource, helps string) string {
	return strings.TrimSpace(fmt.Sprintf("[note] %s For now I answer on %s, which is paid by use. %s", what, s.shownModel(), helps))
}

// Refusal is what the source of that model says instead of an answer. Said is for the person alone:
// some repeat in it what they were asked.
type Refusal struct {
	Status int
	Said   string
}

func (no *Refusal) Error() string { return fmt.Sprintf("it answered %d: %s", no.Status, no.Said) }

// faultForLog is what the log gets of it.
func faultForLog(err error) string {
	var no *Refusal
	if errors.As(err, &no) {
		return fmt.Sprintf("it answered %d", no.Status)
	}
	return err.Error()
}

// answersInstead gives that model the next message when the turn before is over. It remembers nothing,
// so each message of the person brings the projects.
func (r *Runtime) answersInstead() {
	t := &r.itself
	t.takes.Lock()
	defer t.takes.Unlock()
	r.mu.Lock()
	t.mu.Lock()
	if r.itselfRunsLocked() == "" {
		t.hearsAgainLocked() // whoever was to answer it is gone
	}
	what := cmp.Or(t.why, "No subscription is connected that I can run on")
	if d := r.desired[itselfID]; d != nil {
		what = "My program does not run: " + cmp.Or(d.lastError, "it is about to start")
	}
	r.mu.Unlock()
	t.mu.Unlock()
	projects, ok := t.looksAtProjects()
	t.mu.Lock()
	if !ok || len(t.now) > 0 || len(t.waits) == 0 {
		t.mu.Unlock()
		return
	}
	heard, ask := t.nextTurnLocked(projects), t.hooks.Instead
	told := t.instead.told
	t.instead.answers, t.instead.missed, t.instead.told = true, true, true
	t.mu.Unlock()
	if s, ok := r.insteadModel(); ok && !told { // nobody has refused: there is no subscription, or the program does not run
		r.HumanInbox(Itself, paidByUse(strings.TrimSuffix(what, ".")+".", s, ""))
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), mostTurn)
		defer cancel()
		words, err := ask(ctx, heard)
		if err == nil {
			r.itselfSaid(words, true)
			return
		}
		fmt.Fprintf(os.Stderr, "[agenity-itself] the model that is paid by use gave no answer: %s\n", faultForLog(err))
		t.mu.Lock()
		now, left := t.now, ""
		if len(now) > 0 {
			left = t.leftLocked("")
		}
		t.now, t.instead.answers = nil, false
		t.mu.Unlock()
		defer r.wakeItself()
		if len(now) > 0 && now[0].forPerson() {
			says := fmt.Sprintf("[failure] I cannot answer: no subscription answers me, and the model that is paid by use does not either: %v", err)
			if left != "" {
				says = strings.TrimSuffix(says, ".") + ". " + left
			}
			r.HumanInbox(Itself, says)
		}
	}()
}
