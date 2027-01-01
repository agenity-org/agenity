package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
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
	until   time.Time   // from then on the subscription is asked first again
	answers bool        // the turn that runs is one of that model
	on      modelSource // that model
	missed  bool        // the conversation on the subscription has not heard what was said meanwhile
	told    bool        // the person knows that this model answers, or that the one they have chosen does not
	away    time.Time   // until then the chosen one is not asked, because it gave no answer
	refuses []Choice    // the models whose source refuses the call, see passesBy
}

// insteadModel is the model that answers without a program: the one that the person has chosen, else
// nobodysChoice.
func (r *Runtime) insteadModel(by Order) (modelSource, bool) {
	chosen, has := r.chosenPaid(by)
	if !has {
		return r.nobodysChoice(Choice{}, by)
	}
	if r.answersOnChosen(by) {
		return chosen, true
	}
	return r.nobodysChoice(chosen.choice(), by)
}

// nobodysChoice is the cheapest model of unasked. When the one that the person has chosen fails, it
// is another one, and only one that is marked.
func (r *Runtime) nobodysChoice(fails Choice, by Order) (best modelSource, ok bool) {
	out := func(s modelSource) float64 {
		if s.model.Price == nil {
			return 0
		}
		return s.model.Price.Out
	}
	for _, s := range r.unasked(by) {
		if (fails == Choice{} || s.model.Speaks && s.choice() != fails) && (!ok || out(s) < out(best)) {
			best, ok = s, true
		}
	}
	return best, ok
}

// unasked are the models that may answer although nobody has chosen them: those that their source
// marks for Agenity itself (speaks). Where none is marked and no subscription is connected, it is the
// first one that can be asked, for else the person has nobody to speak with.
func (r *Runtime) unasked(by Order) []modelSource {
	if all := r.paidSpeakers(isMarked, by); len(all) > 0 {
		return all
	}
	r.itself.mu.Lock()
	runs, refuses := r.itself.hooks.Runs, slices.Clone(r.itself.instead.refuses)
	r.itself.mu.Unlock()
	if _, _, ok := runs(by.Person); ok {
		return nil
	}
	all := r.paidSpeakers(func(p register.Provider, m register.Model) bool {
		return canBeAsked(p, m) && !slices.Contains(refuses, modelSource{provider: p, model: m}.choice())
	}, by)
	return all[:min(1, len(all))]
}

// InsteadCall is the way for one call of it. A turn ends on the model on which it has begun.
func (r *Runtime) InsteadCall() (ModelCall, error) {
	by := r.itselfBy()
	r.itself.mu.Lock()
	s, ok := r.itself.instead.on, r.itself.instead.answers
	r.itself.mu.Unlock()
	if !ok {
		s, ok = r.insteadModel(by)
	}
	if !ok {
		return ModelCall{}, fmt.Errorf("%w that can answer in place of a subscription", ErrNoModel)
	}
	if err := r.today.spent(s.provider, r.perDay(s.provider)); err != nil {
		return ModelCall{}, err
	}
	_, address := s.kit()
	return ModelCall{Address: address, Via: s.via, Key: r.gateKey(s, "", by), Model: s.model, source: s.provider.ID, agent: itselfID}, nil
}

// asksItself says whether the daemon lets a model answer without a program at all.
func (r *Runtime) asksItself() bool {
	r.itself.mu.Lock()
	defer r.itself.mu.Unlock()
	return r.itself.hooks.Instead != nil
}

// canInstead says whether there is such a model here.
func (r *Runtime) canInstead(by Order) bool {
	if !r.asksItself() {
		return false
	}
	_, ok := r.insteadModel(by)
	return ok
}

// bringsSpeaker says whether the installation itself has such a model, with its key: then it answers
// before a person has connected anything.
func (r *Runtime) bringsSpeaker() bool {
	return r.asksItself() && slices.ContainsFunc(r.unasked(Order{}), func(s modelSource) bool { return KeyOfInstallation(s.provider.Account, s.to()) != "" })
}

// onInstead says whether that model answers now: the person has chosen it, a subscription has refused
// a short while ago, or Agenity does not run on one and is not about to.
func (r *Runtime) onInstead() bool {
	by := r.itselfBy()
	if !r.canInstead(by) {
		return false
	}
	if r.answersOnChosen(by) {
		return true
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
	started, fails := d != nil && d.spec.For == by.Person, d != nil && d.state != stateRuns && d.lastError != ""
	r.mu.Unlock()
	if started {
		return fails
	}
	if why != "" {
		return true
	}
	_, _, ok := runs(by.Person)
	return !ok
}

// goesInstead lets that model answer what a subscription did not, which is lost or still under way,
// and what comes after it for a while. All of it changes in one step: else the next message could be
// typed into the conversation that was refused, and be answered before this one. false when there is
// no such model. The person hears once what has happened and what helps.
func (r *Runtime) goesInstead(lost []Heard, what, helps string) bool {
	by := r.itselfBy()
	if !r.canInstead(by) {
		return false
	}
	s, _ := r.insteadModel(by)
	chosen := r.answersOnChosen(by)
	t := &r.itself
	t.mu.Lock()
	t.hearsAgainLocked()
	t.waits = slices.Concat(lost, t.waits)
	t.instead.until, t.instead.missed = time.Now().Add(triesAgain), true
	told := t.instead.told || chosen
	t.instead.told = t.instead.told || !chosen
	t.mu.Unlock()
	fmt.Fprintf(os.Stderr, "[agenity-itself] %s/%s answers for now\n", s.provider.ID, s.model.ID)
	if !told {
		r.itselfTells(t.speaksWith(), paidByUse(what, s, helps))
	}
	r.typeToItself()
	return true
}

// paidByUse is how the person hears that this model answers.
func paidByUse(what string, s modelSource, helps string) string {
	untried := ""
	if !s.model.Speaks && !s.model.Tried {
		untried = " Nobody has tried it for this yet."
	}
	return strings.TrimSpace(fmt.Sprintf("[note] %s"+ForNow+"%s, which is paid by use.%s %s", what, s.shownModel(), untried, helps))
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
	by := r.itselfBy()
	s, ok := r.insteadModel(by)
	if !ok {
		return
	}
	t, chosen := &r.itself, r.answersOnChosen(by)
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
	// The model can have refused while the projects were looked at. Then passesBy has chosen another one for the same words.
	refused := !chosen && !s.model.Speaks && slices.Contains(t.instead.refuses, s.choice())
	if !ok || refused || len(t.now) > 0 || len(t.waits) == 0 || t.waits[0].On != by.Person { // for somebody else it may be another model
		t.mu.Unlock()
		return
	}
	t.only = nil // it knows nothing of the turn before
	heard, ask := t.nextTurnLocked(projects), t.hooks.Instead
	told, whose, answers := t.instead.told || chosen, t.nowLocked(), t.speaksWithLocked()
	t.instead.answers, t.instead.missed, t.instead.on = true, true, s
	t.instead.told = t.instead.told || !chosen
	t.notesLocked("on", s.shownModel())
	t.notesLocked("hears", turnText(t.now, "")) // the projects are for the model alone
	t.mu.Unlock()
	if !told { // nobody has refused: there is no subscription, or the program does not run
		r.itselfTells(answers, paidByUse(strings.TrimSuffix(what, ".")+".", s, ""))
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), mostTurn)
		defer cancel()
		words, err := ask(ctx, whose, heard)
		if err == nil {
			t.mu.Lock()
			t.notesLocked("says", words)
			if chosen {
				t.instead.told = false // when it fails some day, the person reads it
			}
			t.mu.Unlock()
			r.itselfSaid(words, true)
			return
		}
		r.ItselfDid("fails", err.Error())
		fmt.Fprintf(os.Stderr, "[agenity-itself] the model that is paid by use gave no answer: %s\n", faultForLog(err))
		if chosen && r.leavesChosen(s, err) || !chosen && r.passesBy(s, err) {
			return
		}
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
			if chosen {
				says = fmt.Sprintf("[failure] I cannot answer: %s, the model that you have chosen for me, gives no answer: %v", s.shownModel(), err)
			}
			if left != "" {
				says = strings.TrimSuffix(says, ".") + ". " + left
			}
			r.itselfTells(now[0].Person, says)
		}
	}()
}

// leavesChosen lets something else answer for a while, because the model that the person has chosen
// gave none: a subscription, or another model that is marked for it. What has set nothing going is
// heard once more there. false when there is nothing else, and then the person reads the fault.
func (r *Runtime) leavesChosen(s modelSource, err error) bool {
	t := &r.itself
	t.mu.Lock()
	t.instead.away = time.Now().Add(triesAgain)
	t.mu.Unlock()
	by := r.itselfBy()
	next, other := r.insteadModel(by)
	program, model, runs := r.programCould(by)
	t.mu.Lock()
	if !other && !runs {
		t.instead.away = time.Time{}
		t.mu.Unlock()
		return false
	}
	t.instead.answers = false
	t.hearsAgainLocked()
	told := t.instead.told
	t.instead.told = !runs // else a subscription that refuses now is one more thing to tell
	t.mu.Unlock()
	fmt.Fprintf(os.Stderr, "[agenity-itself] %s/%s was chosen and gives no answer, so something else answers for now\n", s.provider.ID, s.model.ID)
	if !told {
		on := program + " with " + model
		if !runs {
			on = next.shownModel() + ", which is paid by use"
		}
		r.itselfTells(t.speaksWith(), fmt.Sprintf("[note] %s, the model that you have chosen for me, gives no answer: %s."+ForNow+"%s.", s.shownModel(), strings.TrimSuffix(err.Error(), "."), on))
	}
	r.wakeItself()
	return true
}

// passesBy lets the next model hear the same when this one was only the first of the list and its
// source refuses the call itself: some models cannot use tools, and the register does not know which.
// false when there is no other one. Then the person reads the fault, and the next message begins with
// the first one again.
func (r *Runtime) passesBy(s modelSource, err error) bool {
	var no *Refusal
	if s.model.Speaks || !errors.As(err, &no) || !slices.Contains([]int{http.StatusBadRequest, http.StatusNotFound, http.StatusUnprocessableEntity, http.StatusNotImplemented}, no.Status) {
		return false
	}
	t := &r.itself
	t.mu.Lock()
	t.instead.refuses = append(t.instead.refuses, s.choice())
	t.mu.Unlock()
	_, other := r.insteadModel(r.itselfBy())
	t.mu.Lock()
	defer t.mu.Unlock()
	if !other {
		t.instead.refuses = nil
		return false
	}
	t.instead.answers, t.instead.told = false, false
	t.hearsAgainLocked()
	defer r.wakeItself()
	return true
}

// programCould says on what the program of Agenity itself could answer now: somebody is signed in to
// a subscription that has room.
func (r *Runtime) programCould(by Order) (program, model string, ok bool) {
	r.itself.mu.Lock()
	runs := r.itself.hooks.Runs
	r.itself.mu.Unlock()
	if program, model, ok = runs(by.Person); !ok {
		return "", "", false
	}
	program, model = r.shown(Choice{program, model}, by)
	mine := slices.DeleteFunc(r.forOrder(r.rooms(time.Now()), by), func(s room) bool { return s.maker != "" })
	return program, model, len(mine) == 0 || slices.ContainsFunc(mine, func(s room) bool { return s.works && !s.closed })
}
