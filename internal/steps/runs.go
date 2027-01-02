package steps

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
)

// Run begins what may run, one at a time for each place, until ctx ends.
func (s *Steps) Run(ctx context.Context) {
	for _, r := range s.lost {
		s.World.Hears(r)
	}
	for {
		s.tidies()
		for s.next(ctx) {
		}
		select {
		case <-ctx.Done():
			return
		case <-s.work:
		case <-time.After(5 * time.Second):
		}
	}
}

func (s *Steps) wake() {
	select {
	case s.work <- struct{}{}:
	default:
	}
}

// tidies ends what nobody needs any more: a run whose question is gone, and a yes that does not count any more.
func (s *Steps) tidies() {
	now := s.Now()
	s.mu.Lock()
	var asked, gone []Run
	fewer := false
	for i, step := range s.kept.Steps { // whoever was taken out can come back, and that yes does not
		if stand := slices.DeleteFunc(slices.Clone(step.Standing), func(st Standing) bool { return !s.stands(step, st) }); len(stand) < len(step.Standing) {
			s.kept.Steps[i].Standing, fewer = stand, true
		}
	}
	for _, r := range s.kept.Runs {
		switch {
		case r.State == Asked && r.Asks != "":
			if why := s.agedLocked(*r, now); why != "" {
				r.State, r.Over, r.Words = Past, &now, why
				gone = append(gone, *r)
			} else if !r.Asked.surely(time.Minute, now) { // else its answer can be on its way
				asked = append(asked, *r)
			}
		case r.State == Waits && s.running[r.ID] == nil:
			if why := s.lapsedLocked(*r, now); why != "" {
				r.State, r.Over, r.Words = Past, &now, strings.Join(strings.Fields(why+" "+r.Words+" Ask again."), " ")
				gone = append(gone, *r)
			}
		}
	}
	if len(gone) > 0 || fewer {
		_ = s.saveLocked()
	}
	s.mu.Unlock()
	silent := map[string]bool{}
	for _, r := range asked {
		if s.World.Waits(r.Asks) {
			continue
		}
		if silent[r.ID] = true; !s.silent[r.ID] { // an answer can be on its way to here
			continue
		}
		s.mu.Lock()
		if o := s.runLocked(r.ID); o != nil && o.State == Asked {
			o.State, o.Over, o.Words = Past, &now, "Nobody waits for the answer any more."
			_ = s.saveLocked()
			gone = append(gone, *o)
		}
		s.mu.Unlock()
	}
	s.silent = silent // only Run comes here
	s.tell(gone)
}

// next begins the run whose yes is the oldest and whose place is free. It says whether there was one.
func (s *Steps) next(ctx context.Context) bool {
	now := s.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.running) >= s.Limits.Of("", limits.StepsAtOnce) || ctx.Err() != nil {
		return false
	}
	busy := map[string]bool{}
	for _, r := range s.kept.Runs {
		if r.State == Makes || r.State == Runs || s.running[r.ID] != nil {
			busy[r.Place] = true
		}
	}
	var waits []*Run
	for _, r := range s.kept.Runs {
		if r.State == Waits {
			waits = append(waits, r)
		}
	}
	slices.SortStableFunc(waits, func(a, b *Run) int { return a.Yes.At.Wall.Compare(b.Yes.At.Wall) })
	for _, first := range waits {
		if busy[first.Place] {
			continue
		}
		busy[first.Place] = true // whoever comes behind it waits, also when it cannot begin yet
		if first.next != (Moment{}) && first.next.surely(again, now) {
			continue
		}
		i := s.atLocked(first.Repo, first.Step)
		if i < 0 {
			continue
		}
		own, end := context.WithCancelCause(ctx)
		s.running[first.ID] = end
		first.State = Makes
		step, run := s.kept.Steps[i], *first
		go func() {
			defer end(nil)
			s.does(own, ctx, step, run)
			s.mu.Lock()
			delete(s.running, run.ID)
			s.mu.Unlock()
			s.wake()
		}()
		return true
	}
	return false
}

// does runs a step to its end. whole is the time of Agenity.
func (s *Steps) does(ctx, whole context.Context, step Step, r Run) {
	log, err := os.OpenFile(s.LogFile(r.ID), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		s.over(r.ID, func(r *Run) { r.State, r.Words = Failed, "Nothing of it ran: Agenity cannot write its log." })
		return
	}
	defer log.Close()
	s.World.Hears(r)
	set := []string{"STEP=" + step.Name, "RUN=" + r.ID}
	for _, t := range step.Settings {
		set = append(set, t.Name+"="+t.Text)
	}
	for name, is := range r.Values {
		set = append(set, name+"="+is)
	}
	slices.Sort(set)
	var out io.WriteCloser
	var has Secret
	began, lapsed, alone := false, "", func() {}
	defer func() { alone() }()
	ended, err := s.Boxes.Do(ctx, Job{
		ID: r.ID, At: step.At, Repo: r.Repo, Commit: r.Commit, Work: step.Work, Program: step.Program.Text, Set: set, Tools: step.Tools, Hosts: step.Hosts,
		Limit: time.Duration(step.Minutes) * time.Minute,
		Begins: func(ctx context.Context) (secret Secret, err error) {
			secret = Secret{Vars: map[string][]byte{}, Files: map[string][]byte{}}
			var all [][]byte
			if s.Alone != nil {
				over, err := s.Alone()
				if err != nil {
					return Secret{}, Later{sentence(err)}
				}
				alone = over
			}
			for _, k := range step.Keys {
				key, err := s.Key(ctx, r.Repo, k.From)
				if err != nil {
					return Secret{}, fmt.Errorf("the key %s is not there: %w", k.Name, err)
				}
				if all = append(all, key); k.File {
					secret.Files[k.Name] = key
				} else {
					secret.Vars[k.Name] = []byte(strings.TrimSpace(string(key)))
				}
			}
			if out, err = Covers(log, mostPrinted, all...); err != nil {
				return Secret{}, err
			}
			secret.Out = out
			if off := s.off(ctx, step.At); off != "" { // since it was asked for, an agent can have come here
				return Secret{}, Later{off}
			} else if err := s.equipped(step); err != nil { // likewise, and the program in the box can be another one
				return Secret{}, err
			}
			// The last look, and in the same breath it is written down: after this nobody can say that nothing has happened.
			is, why, err := s.begins(ctx, r, step)
			if lapsed = why; err != nil {
				return Secret{}, err
			}
			began, has = true, secret
			s.World.Hears(is)
			return secret, nil
		},
	}, log)
	if out != nil {
		_ = out.Close()
	}
	if whole.Err() != nil { // the next Agenity says what is so, from what is on the disk
		return
	}
	last, later := s.lastOf(r.ID), Later{}
	s.over(r.ID, func(o *Run) {
		o.Last, o.Hosts = last, has.Without(ended.Hosts...)
		switch cause := context.Cause(ctx); {
		case errors.Is(cause, errStopped) && began:
			o.State, o.Words = Stopped, "A person stopped it. What it had done until then stands."
		case errors.Is(cause, errStopped):
			o.State, o.Words = Stopped, "A person stopped it before it had the key, so nothing has happened."
		case !began && errors.As(err, &later):
			o.State, o.Words, o.Over, o.next = Waits, later.Words, nil, s.Now()
		case lapsed != "":
			o.State, o.Words = Past, lapsed+" Ask again."
		case !began:
			o.State, o.Words = Failed, "Nothing of it ran: "+sentence(err)
		case err != nil:
			o.State, o.Words = Unknown, "Nobody saw how it ended: "+strings.Join(has.Without(sentence(err)), " ")+" It does not begin again by itself. Look at "+o.Place+" first."
		case ended.Limit != "":
			o.State, o.Limit, o.Words = Stopped, ended.Limit, "It was ended because of "+ended.Limit+". What it had done until then stands."
		default:
			o.Code = &ended.Code
			if o.State = Done; ended.Code != 0 {
				o.State, o.Words = Failed, fmt.Sprintf("Its program ended with %d.", ended.Code)
			}
		}
		if len(o.Hosts) > 0 && o.State != Done {
			o.Words += " It wanted to reach " + strings.Join(o.Hosts, ", ") + ", which the step does not name."
		}
	})
}

// begins writes down that a run gets its keys, if its yes still counts. lapsed says why it does not.
func (s *Steps) begins(ctx context.Context, r Run, step Step) (is Run, lapsed string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, now := s.runLocked(r.ID), s.Now()
	if ctx.Err() != nil {
		return Run{}, "", context.Cause(ctx)
	} else if o == nil || step.Sum() != r.Sum {
		return Run{}, "", errChanged
	} else if lapsed = s.lapsedLocked(*o, now); lapsed != "" {
		return Run{}, lapsed, errors.New(lapsed)
	}
	was := *o
	s.kept.Turns++
	o.State, o.Began, o.Turn, o.Words = Runs, &now, s.kept.Turns, ""
	if err := s.saveLocked(); err != nil {
		*o = was
		return Run{}, "", fmt.Errorf("that it begins cannot be written down: %w", err)
	}
	return *o, "", nil
}

// lapsedLocked says why the yes of a run does not count any more, "" while it does: right before the key is given, all is
// asked again that a person or the end of another run can have changed since the yes.
func (s *Steps) lapsedLocked(r Run, now Moment) string {
	i := s.atLocked(r.Repo, r.Step)
	if i < 0 || s.kept.Steps[i].Sum() != r.Sum {
		return "The step was changed after the yes, so it did not run."
	}
	step := s.kept.Steps[i]
	last := s.lastLocked(func(o *Run) bool { return o.ID != r.ID && o.Place == r.Place && !o.State.Open() })
	who, known := s.answers(step)
	switch {
	case !r.Yes.At.surely(yesHolds, now):
		return "Its yes was more than an hour old before it could begin, so it does not count any more."
	case r.Agent != "" && step.Never:
		return "Agents may not ask for this step any more."
	case !known || who != s.whoIs(r.Yes.Person, r.Yes.At):
		return "Whoever has said yes does not answer for this step any more."
	case r.Yes.Itself:
		if stands, _ := s.byItselfLocked(step, r); stands == nil {
			return "The yes from before does not cover it any more: a person has taken it back, its hours are over, or the last run at " + step.Place + " did not end well."
		}
	case r.Yes.Step && s.asks(step):
		return "A person wants to be asked before a run of this step now."
	case last != nil && last.State != Done && last.ID != r.Yes.Behind:
		return "The run before it at " + step.Place + " (" + last.Step + ", " + last.ID + ") did not end well, and that was after the yes. Look at it first."
	}
	return ""
}

func (s *Steps) over(id string, how func(*Run)) {
	now := s.Now()
	s.mu.Lock()
	r := s.runLocked(id)
	if r == nil {
		s.mu.Unlock()
		return
	}
	r.Over = &now
	how(r)
	if err := s.saveLocked(); err != nil {
		fmt.Fprintf(os.Stderr, "[steps] how %s ended is not kept: %v\n", id, err)
	}
	is := *r
	s.mu.Unlock()
	s.World.Hears(is)
}

func sentence(err error) string {
	if err == nil {
		return "nobody knows why."
	}
	return strings.TrimSuffix(cut(err.Error(), 600), ".") + "."
}

// lastOf are the last lines that a run printed.
func (s *Steps) lastOf(id string) []string {
	f, err := os.Open(s.LogFile(id))
	if err != nil {
		return nil
	}
	defer f.Close()
	const most = 6 << 10
	if is, err := f.Stat(); err == nil && is.Size() > most {
		_, _ = f.Seek(-most, io.SeekEnd)
	}
	text, _ := io.ReadAll(io.LimitReader(f, most))
	lines := strings.Split(strings.TrimSpace(strings.ToValidUTF8(string(text), "")), "\n")
	lines = lines[max(0, len(lines)-20):]
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	return lines
}

// Heard notes that whoever asked knows how a run ended.
func (s *Steps) Heard(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r := s.runLocked(id); r != nil && !r.Shown {
		r.Shown = true
		_ = s.saveLocked()
	}
}

// NotHeard are runs that are over and whose agent does not know it: Agenity ended before it could say so.
func (s *Steps) NotHeard() (all []Run) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.kept.Runs {
		if r.Agent != "" && !r.State.Open() && !r.Shown {
			all = append(all, *r)
		}
	}
	return all
}
