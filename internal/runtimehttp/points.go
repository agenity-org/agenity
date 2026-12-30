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
}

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
func (p *points) add(dir, to string, one point) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.loadLocked(dir)
	before := p.kept[to]
	after := slices.Clone(before)
	if last := len(after) - 1; last >= 0 && slices.Equal(after[last].Words, one.Words) {
		after[last].Short += " " + one.Short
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

// take gives all points of an agent, and they are gone here.
func (p *points) take(dir, to string) []point {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.loadLocked(dir)
	all := p.kept[to]
	if len(all) == 0 {
		return nil
	}
	delete(p.kept, to)
	if err := p.saveLocked(dir); err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-itself] what is handed over cannot be taken off the list: %v\n", err)
	}
	return all
}

// newest is when the last point of each agent came.
func (p *points) newest(dir string) map[string]time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.loadLocked(dir)
	at := map[string]time.Time{}
	for name, all := range p.kept {
		if len(all) > 0 {
			at[name] = all[len(all)-1].At
		}
	}
	return at
}

// waiting is since when the first point of each agent waits, and what they say in short.
func (p *points) waiting(dir string) (since map[string]time.Time, short map[string][]string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.loadLocked(dir)
	since, short = map[string]time.Time{}, map[string][]string{}
	for name, all := range p.kept {
		for i, one := range all {
			if i == 0 {
				since[name] = one.At
			}
			short[name] = append(short[name], one.Short)
		}
	}
	return since, short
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
	busy := map[string]bool{}
	runs, _ := s.rt.Agents()
	for _, info := range runs {
		busy[info.Name] = atWork(info)
	}
	return busy
}

// oneMessage is all that the person has said, in their words, and what Agenity made of it.
func oneMessage(all []point) string {
	var words, short []string
	for _, one := range all {
		words, short = append(words, one.Words...), append(short, one.Short)
	}
	in := strings.Join(short, " ")
	if len(all) > 1 {
		in += " Where two of these differ, the later one counts."
	}
	return inTheirWords(words, in)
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
	since, short := s.points.waiting(s.rt.StateDir())
	if len(since) == 0 {
		return
	}
	busy := s.inAStep()
	for to, first := range since {
		if busy[to] && now.Sub(first) < longestStep {
			continue
		}
		if _, known := s.rt.Standing(to); !known {
			s.points.take(s.rt.StateDir(), to)
			s.rt.HumanInbox(runtime.Itself, fmt.Sprintf("%s is not there any more, so it did not get this: %s", to, strings.Join(short[to], " ")))
			continue
		}
		if err := s.handOver(ctx, to); err != nil {
			fmt.Fprintf(os.Stderr, "[agenity-itself] what the person said did not reach %s: %v\n", to, err)
		}
	}
}

// handOver gives an agent all that waits for it. What does not arrive waits on.
func (s *Server) handOver(ctx context.Context, to string) error {
	all := s.points.take(s.rt.StateDir(), to)
	if len(all) == 0 {
		return nil
	}
	_, err := s.fromPerson(ctx, to, oneMessage(all))
	if err != nil {
		for _, one := range all {
			err = errors.Join(err, s.points.add(s.rt.StateDir(), to, one))
		}
	}
	return err
}
