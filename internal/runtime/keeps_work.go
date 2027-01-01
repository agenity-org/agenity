package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/register"
)

// What an agent has in a container of its own ends with the container: the files that are in no commit, the
// commits that it has not pushed, and the conversation of its program. Beside Agenity all of that lies on the
// disk of the installation. So that a person finds it again in both cases, no container ends before Agenity has
// saved it: at a stop, a restart, a hand-over, when a subscription is taken back, and when the program ends by
// itself. The next container gets it (luggage.go).
//
// When that does not work nothing ends. The agent goes on, whoever wanted the end reads why, and they can say
// that it may be lost ("anyway"). Whoever deletes an agent reads first what goes away with it.
//
// A container that went away by itself took along what was not saved. Nobody can do anything about that.

// NotKept is why the container of an agent does not end: something lies only in it.
type NotKept struct {
	Agent string
	Why   string   // it could not be saved
	Lies  []string // what is in no commit, of an agent that somebody deletes
	Ended bool     // its program has ended
	err   error
}

// notKept is that error for an agent whose work could not be saved.
func notKept(agent string, ended bool, err error) *NotKept {
	return &NotKept{Agent: agent, Why: strings.TrimSuffix(err.Error(), "."), Ended: ended, err: err}
}

func (e *NotKept) Unwrap() error { return e.err }

func (e *NotKept) Error() string {
	switch long := errors.Is(e.err, errLongTalk); {
	case len(e.Lies) > 0:
		return fmt.Sprintf("this of %s is nowhere else, and it goes away with the agent: %s", e.Agent, strings.Join(e.Lies, ", "))
	case long && e.Ended:
		return fmt.Sprintf("%s does not run any more, and its container stays, because %s. When you start it anyway, it has its files and begins a new conversation", e.Agent, e.Why)
	case long:
		return fmt.Sprintf("%s goes on, because %s. Without that it has its files and begins a new conversation", e.Agent, e.Why)
	case e.Ended:
		return fmt.Sprintf("%s does not run any more, and its container stays, because its work could not be saved: %s. Agenity goes on trying", e.Agent, e.Why)
	}
	return fmt.Sprintf("%s goes on, because its work could not be saved and would end with its container: %s", e.Agent, e.Why)
}

// keepsAgain is how often a save is tried at once: git works in the folder for a moment, or a commit comes in between.
const keepsAgain = 3

// betweenSaves is how long it waits before. Only tests change it, see QuickForTests.
var betweenSaves = time.Second

// keeps saves all that a container has and nobody else, and its row names it. With talk also the conversation,
// for the same agent to go on with. The program can still run: then it is saved once more when that has ended.
func (r *Runtime) keeps(run *farRun, talk bool, tries int) (err error) {
	run.saving.Lock()
	defer run.saving.Unlock()
	for n := 1; ; n++ {
		err = r.keepsNow(run, talk)
		if definite := (staysError{}); err == nil || n >= tries || errors.As(err, &definite) {
			return err
		}
		time.Sleep(betweenSaves)
	}
}

func (r *Runtime) keepsNow(run *farRun, talk bool) error {
	r.mu.Lock()
	d := run.agent
	if !run.Begun || run.gone || !r.isOfLocked(d, run) {
		r.mu.Unlock()
		return nil // its row has all of it, or it is the row of somebody else by now
	}
	info := &SessionInfo{Name: d.spec.Name, Where: d.spec.Where, run: run}
	talk = talk && register.IsClaude(d.spec.AgentSlug)
	anew := run.anew || run.lets
	r.mu.Unlock()
	if up, _ := r.far.host.Line(run.ID); !up {
		if r.isGone(run) {
			r.wentAway(run)
			return nil
		}
		return notNowError{errors.New("there is no line to its container now")}
	}
	_, p, err := r.savesThere(d, run, info)
	if err != nil && r.hasNoFolder(run) {
		p, err = packed{}, nil
	}
	k := p.kept
	if k == nil && (talk || len(p.made) > 0) {
		k = &luggage{At: time.Now().UTC(), Made: p.made}
	}
	if err == nil && talk {
		if err = r.keepsTalk(run, k); anew && errors.Is(err, errLongTalk) {
			err = nil
		}
	}
	if err == nil {
		err = r.namesKept(d, run, k)
	}
	if err != nil {
		r.dropsLuggage(k)
		if r.isGone(run) {
			r.wentAway(run)
			return nil
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if !r.isOfLocked(d, run) {
			return nil // a save takes minutes, and it went back meanwhile: the same as above
		}
		return err
	}
	return nil
}

// isOfLocked says whether the row of d is still about this container.
func (r *Runtime) isOfLocked(d *desired, run *farRun) bool {
	return r.desired[d.id] == d && d.far == run
}

// hasNoFolder says whether an agent has taken its whole folder away, so that nothing is left to save in it.
func (r *Runtime) hasNoFolder(run *farRun) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	said := &firstBytes{most: 10}
	err := r.far.host.Run(ctx, run.ID, line.Command{Argv: []string{"/bin/sh", "-c", `[ -e "$1" ] || [ -L "$1" ] || echo gone`, "sh", farFolder}, Dir: farHome}, nil, said)
	return err == nil && string(said.kept) == "gone\n"
}

// namesKept writes into the row of d what was saved, and takes away what was saved before.
func (r *Runtime) namesKept(d *desired, run *farRun, k *luggage) error {
	if k != nil && k.File == "" && k.Record == "" && len(k.Made) == 0 {
		k = nil
	}
	r.mu.Lock()
	if !r.isOfLocked(d, run) {
		r.mu.Unlock()
		return notNowError{errors.New("somebody else has it")}
	}
	was, over := d.moves, d.moves.Kept
	if over != nil && len(over.Made) > 0 && !run.Worked { // nobody has read yet that these did not come along
		if k == nil {
			k = &luggage{At: over.At}
		}
		k.Made = append(k.Made, over.Made...)
		slices.Sort(k.Made)
		k.Made = slices.Compact(k.Made)
	}
	if run.refused && k != nil { // its program does not take that conversation, so the next one begins a new one
		k.Talk = ""
	} else if run.others && over != nil && over.Talk != "" { // see goesBack
		if k == nil {
			k = &luggage{At: over.At}
		}
		k.Talk, k.Record, over = over.Talk, over.Record, &luggage{File: over.File}
	}
	d.moves.Kept, d.moves.Whole, d.moves.Said = k, true, ""
	if err := r.saveLocked(d); err != nil {
		d.moves = was
		r.mu.Unlock()
		return err
	}
	r.mu.Unlock()
	r.dropsLuggage(over)
	return nil
}

// keepsTalk gets the conversation of Claude Code out of a container, into a file that only Agenity reads.
func (r *Runtime) keepsTalk(run *farRun, k *luggage) error {
	k.Record = uuid.NewString() + ".jsonl"
	id, err := r.fetchesRecord(run, func(string) string { return r.recordIn(k) })
	if k.Talk = id; id == "" {
		k.Record = "" // it got no message yet
	}
	return err
}

// isGone says whether a container went away, with all that was in it.
func (r *Runtime) isGone(run *farRun) bool {
	if run.At == "" {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	now, err := run.place.State(ctx, run.At, places.Status{})
	return err == nil && now.State.Over() || err != nil && places.CodeOf(err) == places.NotThere
}

// mayEnd is before a stop: it saves what d has in its container while its program still runs. When that does not
// work the agent is not stopped, and the error is NotKept. anyway is the word of somebody who has read it.
func (r *Runtime) mayEnd(d *desired, anyway bool) error {
	r.mu.Lock()
	run, name := d.far, d.spec.Name
	r.mu.Unlock()
	if run == nil {
		return nil
	}
	if anyway {
		r.mu.Lock()
		run.lets = true // what still can be saved is, see keepsLast
		r.mu.Unlock()
		return nil
	}
	if err := r.keeps(run, true, keepsAgain); err != nil {
		return notKept(name, false, err)
	}
	return nil
}

// mayGo is the same before somebody deletes d: then what is in no commit is lost, also when it is saved.
func (r *Runtime) mayGo(d *desired) error {
	r.mu.Lock()
	run, name, where := d.far, d.spec.Name, d.spec.Where
	r.mu.Unlock()
	if where == "" {
		return nil // its files are here, and stay
	}
	if run != nil {
		if err := r.keeps(run, false, keepsAgain); err != nil {
			return notKept(name, false, err)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if k := d.moves.Kept; k != nil && len(k.Files) > 0 {
		return &NotKept{Agent: name, Lies: k.Files}
	}
	return nil
}

// keepsLast is after the end of the program: it saves what was done since mayEnd, for a program writes when it
// ends too, or all when it has ended by itself. The caller holds the end of the run.
func (r *Runtime) keepsLast(run *farRun) error {
	r.mu.Lock()
	name, gives, lets, tries := run.agent.spec.Name, run.gives, run.lets, 1
	if lets { // it is not tried again after that
		tries = keepsAgain
	}
	r.mu.Unlock()
	if gives {
		return nil
	}
	err := r.keeps(run, true, tries)
	if err == nil {
		return nil
	}
	if !lets { // when somebody has said so meanwhile, the next try saves what it can
		return notKept(name, true, err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	run.agent.goneLocked(run)
	return nil
}

// endsWhenKept ends the container of an agent whose program has ended, as soon as its work is saved. That can take
// until its computer is back, and a person reads that it waits.
func (r *Runtime) endsWhenKept(run *farRun) {
	said := ""
	for began := time.Now(); ; time.Sleep(6 * r.far.pace.look) {
		err := r.endFar(run)
		not := (*NotKept)(nil)
		if !errors.As(err, &not) {
			return
		}
		if said != not.Why {
			said = not.Why
			fmt.Fprintf(os.Stderr, "[agenity-elsewhere] %v\n", err)
		}
		r.mu.Lock()
		d, ends := run.agent, r.stopping
		tells := d.moves.Said != not.Why && (time.Since(began) > r.far.pace.away || errors.As(err, new(staysError)))
		if tells {
			d.moves.Said = not.Why
			_ = r.saveLocked(d)
		}
		r.mu.Unlock()
		if ends {
			return
		} else if tells {
			r.tellPerson(d, sentence(not)+" Nothing of it is lost.")
		}
	}
}

// endsLeft ends the container of an agent that does not run and is not to run: an Agenity ended in the middle of its
// stop, or somebody stopped it before it was back.
func (r *Runtime) endsLeft(d *desired, lets bool) {
	r.mu.Lock()
	run := d.far
	if run == nil {
		r.mu.Unlock()
		return
	}
	run.lets = run.lets || lets
	place, is := r.far.places[d.spec.Where]
	if r.far.runs[run.ID] != nil || !is { // somebody waits for its end already
		r.mu.Unlock()
		return
	}
	run.place, run.agent = place, d
	r.far.runs[run.ID] = run
	r.mu.Unlock()
	if up, _ := r.far.host.Line(run.ID); !up && run.Key != "" {
		r.far.host.Admit(run.ID, run.Key)
	}
	go r.endsWhenKept(run)
}

// wentAway notes that a container went away by itself, with what was in it.
func (r *Runtime) wentAway(run *farRun) {
	r.mu.Lock()
	defer r.mu.Unlock()
	run.gone = true
	run.agent.goneLocked(run)
}

// goneLocked is for a container that ends with what was not saved. What the row still has of the conversation is from
// before that, and an agent that has worked since then would do all of it once more. An agent on OpenCode has handed over its own at each step.
func (d *desired) goneLocked(run *farRun) {
	if run.Worked {
		d.forgetsRecordLocked()
	}
}

// forgetsTalkLocked lets the next one begin a new conversation, with the same files. Its file goes away by itself,
// see keepsOnly.
func (d *desired) forgetsTalkLocked() {
	d.moves.OpenCode = nil
	d.about.Goes, d.about.Turns, d.about.Used = "", 0, ledger.Tokens{}
	d.forgetsRecordLocked()
}

func (d *desired) forgetsRecordLocked() {
	if k := d.moves.Kept; k != nil && k.Talk != "" {
		anew := *k
		anew.Talk, anew.Record = "", ""
		d.moves.Kept = &anew
	}
}

// staysThere is for an agent that is to leave its container, and cannot because of its work: it reads that once, for
// often only it can change that, and the person too. It is tried again after a while.
func (r *Runtime) staysThere(d *desired, not *NotKept) {
	r.mu.Lock()
	if d.far != nil {
		d.far.again = time.Now().Add(betweenSaves)
	}
	said := d.moves.Said == not.Why
	d.moves.Said = not.Why
	_ = r.saveLocked(d)
	r.mu.Unlock()
	if !said {
		r.sayTo(d, fmt.Sprintf(staysThereText, not.Why))
		r.tellPerson(d, sentence(not)+" Agenity tries again by itself.")
	}
}

// ─── the conversation that goes along ────────────────────────────

// along is the record with which the program of an agent begins in a new container.
type along struct {
	talk, path string // path is "" when it cannot go along, or not any more
	size       int64
}

// goesAlong is nil for an agent that begins a new conversation there.
func (r *Runtime) goesAlong(d *desired) *along {
	r.mu.Lock()
	k := d.moves.Kept
	r.mu.Unlock()
	if k != nil && k.Talk != "" { // out of its last container
		is, err := os.Stat(r.recordIn(k))
		if err != nil {
			return &along{talk: k.Talk}
		}
		return alongIf(k.Talk, r.recordIn(k), is.Size())
	}
	if e := r.talkAlong(d); e != nil { // it comes from this installation
		path, size := r.recordAt(*e)
		return alongIf(e.Talk, path, size)
	}
	return nil
}

func alongIf(talk, path string, size int64) *along {
	if size > mostAlong {
		path = ""
	}
	return &along{talk, path, size}
}

// made says to an agent in a new container what did not come along.
func (k *luggage) made() string {
	if k == nil || len(k.Made) == 0 {
		return ""
	}
	return " These are made by programs and did not come along. Make them again before you build or test:\n\n" + asList(k.Made)
}
