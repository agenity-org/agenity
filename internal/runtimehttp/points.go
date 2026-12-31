package runtimehttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
)

// Who speaks says one thing after the other, and an agent in the middle of a step loses its thread
// with each of them. So what the person says to Agenity for such an agent waits until its step is
// over, and arrives as one message. Only what cannot wait goes at once: stop, or do something else.

// point is what the person has said for an agent, with what Agenity made of it.
type point struct {
	Words []string  `json:"words"`
	Short string    `json:"short"`
	At    time.Time `json:"at"`
	// Person is who has said it, "" for whoever was the first person then.
	Person string `json:"person,omitempty"`
	// Private is who else reads it when it goes out, see whose_words.go.
	Private string `json:"private,omitempty"`
}

// whoNow is who somebody is now who was written down at a time, see people.WhoIs: while something waits, the setting can name
// somebody else as the first person.
type whoNow func(person string, at time.Time) string

func (who whoNow) said(one point) string { return who(one.Person, one.At) }

// waiter is an agent for which something waits that one person has said. Each person's arrives as a message of theirs.
type waiter struct{ to, person string }

// points lie in one small file, so that nothing that was said is lost with a restart.
type points struct {
	mu    sync.Mutex
	known bool
	kept  map[string][]point // by the name of the agent
}

const (
	pointsFile = "points.json"
	// longestStep is how long a point waits at most.
	longestStep = 15 * time.Minute
)

// add keeps a point. Agenity can pass on several things of one message of the person: the words are
// the same then, and stand there once.
func (p *points) add(dir string, who whoNow, to string, one point) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.loadLocked(dir)
	before := p.kept[to]
	after := slices.Clone(before)
	if last := len(after) - 1; last >= 0 && who.said(after[last]) == who.said(one) && slices.Equal(after[last].Words, one.Words) {
		after[last].Short += " " + one.Short
		if one.Private != forEverybody {
			after[last].Private = one.Private
		}
	} else {
		after = append(after, one)
	}
	p.kept[to] = after
	err := p.saveLocked(dir)
	if err != nil {
		p.kept[to] = before
	}
	return err
}

// take gives all points of one person for an agent, and they are gone here.
func (p *points) take(dir string, who whoNow, of waiter) (all []point) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.loadLocked(dir)
	var others []point
	for _, one := range p.kept[of.to] {
		if who.said(one) == of.person {
			all = append(all, one)
		} else {
			others = append(others, one)
		}
	}
	if len(all) == 0 {
		return nil
	}
	if p.kept[of.to] = others; len(others) == 0 {
		delete(p.kept, of.to)
	}
	if err := p.saveLocked(dir); err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-itself] what is handed over cannot be taken off the list: %v\n", err)
	}
	return all
}

// newest is when the last of the points came.
func (p *points) newest(dir string, who whoNow) map[waiter]time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.loadLocked(dir)
	at := map[waiter]time.Time{}
	for name, all := range p.kept {
		for _, one := range all {
			at[waiter{name, who.said(one)}] = one.At
		}
	}
	return at
}

// waiting is since when the first of the points waits, and what they say in short.
func (p *points) waiting(dir string, who whoNow) (since map[waiter]time.Time, short map[waiter][]string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.loadLocked(dir)
	since, short = map[waiter]time.Time{}, map[waiter][]string{}
	for name, all := range p.kept {
		for _, one := range all {
			of := waiter{name, who.said(one)}
			if _, had := since[of]; !had {
				since[of] = one.At
			}
			short[of] = append(short[of], one.Short)
		}
	}
	return since, short
}

// forget is for a person who was taken out: nothing more goes out in their name.
func (p *points) forget(dir string, who whoNow, person string) {
	since, _ := p.waiting(dir, who)
	for of := range since {
		if of.person == person {
			p.take(dir, who, of)
		}
	}
}

func (p *points) saveLocked(dir string) error {
	b, err := json.Marshal(p.kept)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, pointsFile)
	if err := os.WriteFile(path+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func (p *points) loadLocked(dir string) {
	if p.known {
		return
	}
	p.known = true
	b, err := os.ReadFile(filepath.Join(dir, pointsFile))
	if err == nil {
		err = json.Unmarshal(b, &p.kept)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "[agenity-itself] what waited for the agents is not known any more: %v\n", err)
	}
	if p.kept == nil {
		p.kept = map[string][]point{}
	}
}

// inAStep are the agents that are in the middle of a step.
func (s *Server) inAStep() map[string]bool {
	if s.steps != nil {
		return s.steps()
	}
	runs, _ := s.rt.Agents()
	return s.stepsAmong(runs)
}

// stepsAmong is that for whoever has asked for the agents already.
func (s *Server) stepsAmong(runs []*runtime.SessionInfo) map[string]bool {
	if s.steps != nil {
		return s.steps()
	}
	busy := map[string]bool{}
	for _, info := range runs {
		busy[info.Name] = atWork(info)
	}
	return busy
}

// oneMessage is all that the person has said, in their words when these may go along, and what Agenity made of it.
func oneMessage(all []point, withWords bool) (body, in string) {
	var words, short []string
	for _, one := range all {
		if short = append(short, one.Short); withWords {
			words = append(words, one.Words...)
		}
	}
	in = strings.Join(short, " ")
	if len(all) > 1 {
		in += " Where two of these differ, the later one counts."
	}
	return inTheirWords(words, in), in
}

// handsOver gives the agents what waits for them, as soon as their step is over.
func (s *Server) handsOver(ctx context.Context) {
	look := time.NewTicker(3 * time.Second)
	defer look.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-look.C:
			s.handOverNow(ctx, time.Now())
		}
	}
}

func (s *Server) handOverNow(ctx context.Context, now time.Time) {
	since, short := s.points.waiting(s.rt.StateDir(), s.whoIs)
	if len(since) == 0 {
		return
	}
	busy := s.inAStep()
	for of, first := range since {
		if busy[of.to] && now.Sub(first) < longestStep {
			continue
		}
		if _, known := s.rt.Standing(of.to); !known {
			s.points.take(s.rt.StateDir(), s.whoIs, of)
			s.rt.ItselfTells(of.person, fmt.Sprintf("%s is not there any more, so it did not get this: %s", of.to, strings.Join(short[of], " ")))
			continue
		}
		if err := s.handOver(ctx, of); err != nil {
			fmt.Fprintf(os.Stderr, "[agenity-itself] what the person said did not reach %s: %v\n", of.to, err)
		}
	}
}

// handOver gives an agent all that waits for it from one person. What does not arrive waits on.
func (s *Server) handOver(ctx context.Context, of waiter) error {
	all := s.points.take(s.rt.StateDir(), s.whoIs, of)
	if len(all) == 0 {
		return nil
	}
	_, err := s.fromPerson(ctx, of.person, of.to, all)
	if err != nil {
		for _, one := range all {
			err = errors.Join(err, s.points.add(s.rt.StateDir(), s.whoIs, of.to, one))
		}
	}
	return err
}
