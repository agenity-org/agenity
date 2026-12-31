package board

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// Librarian gives the memory of each project (docs/adr/0036) its tickets and pull requests, with what
// was said to them. It takes them from the Scribe, which asks the Git servers for them anyway, and
// itself asks only for the comments of a ticket that has changed. A nil one does nothing.
type Librarian struct {
	Memory *memory.Keeper

	stateDir string
	news     chan struct{}

	mu      sync.Mutex
	shelves map[string]*shelf
	kinds   map[string]string          // of the servers, by the project
	opened  map[string]map[int]NewPull // for Opened
}

// shelf is what waits for the memory of a project.
type shelf struct {
	board  *Board
	issues map[int]Issue
	works  map[int]work
	whole  bool  // issues are all that there are
	pulls  bool  // all pull requests are still to be asked for
	err    error // why the server could not be asked
}

const mostTalks = 100 // whose comments are asked for before another project has its turn

// NewLibrarian is one for the accounts in a state folder. Memory is still to be set.
func NewLibrarian(stateDir string) *Librarian {
	return &Librarian{stateDir: stateDir, news: make(chan struct{}, 1), shelves: map[string]*shelf{}, kinds: map[string]string{}, opened: map[string]map[int]NewPull{}}
}

// Server is the kind of the Git server of a project, "" when nobody knows it.
func (l *Librarian) Server(project string) string {
	l.mu.Lock()
	kind, is := l.kinds[project]
	l.mu.Unlock()
	if is {
		return kind
	}
	b, err := Open(l.stateDir, project)
	if err != nil {
		return ""
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.kinds[project] = string(b.at.kind)
	return l.kinds[project]
}

// hear takes what the Scribe has read. It keeps nobody waiting.
func (l *Librarian) hear(project string, b *Board, issues []Issue, works []work, whole bool, err error) {
	if l == nil {
		return
	}
	if err != nil && l.Memory != nil && runtime.BuiltInGitStarts(project) { // it is asked again when it stands
		l.Memory.Waits(project, memory.Tickets)
		return
	}
	l.mu.Lock()
	if b != nil {
		l.kinds[project] = string(b.at.kind)
	}
	s := l.shelves[project]
	if s == nil {
		s = &shelf{issues: map[int]Issue{}, works: map[int]work{}}
		l.shelves[project] = s
	}
	s.board, s.err = cmp.Or(b, s.board), err
	if whole { // what is not in the list is gone, also from here
		s.whole, s.pulls, s.issues = true, true, map[int]Issue{}
	}
	for _, i := range issues {
		s.issues[i.Number] = i
	}
	for _, w := range works {
		s.works[w.number] = w
	}
	l.keepOpened(project, works)
	l.mu.Unlock()
	l.ring()
}

// NewPull is a pull request that was opened a short time ago.
type NewPull struct {
	Number int
	Opened time.Time
	Agent  bool // an agent of an Agenity says in it that it has written it
}

const opened = 24 * time.Hour // how long Opened knows a pull request

// keepOpened holds l.mu.
func (l *Librarian) keepOpened(project string, works []work) {
	if l.opened[project] == nil {
		l.opened[project] = map[int]NewPull{}
	}
	maps.DeleteFunc(l.opened[project], func(_ int, p NewPull) bool { return time.Since(p.Opened) > opened })
	for _, w := range works {
		if time.Since(w.opened) < opened {
			l.opened[project][w.number] = NewPull{w.number, w.opened, WrittenBy(w.text) != ""}
		}
	}
}

// Opened are the pull requests of a project that were opened since a time, and not longer than a day ago, the first one first.
func (l *Librarian) Opened(project string, since time.Time) (all []NewPull) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, n := range slices.Sorted(maps.Keys(l.opened[project])) {
		if p := l.opened[project][n]; !p.Opened.Before(since) {
			all = append(all, p)
		}
	}
	return all
}

func (l *Librarian) ring() {
	select {
	case l.news <- struct{}{}:
	default:
	}
}

// Work gives the memory what comes, until ctx ends.
func (l *Librarian) Work(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-l.news:
		}
		l.once(ctx)
	}
}

func (l *Librarian) once(ctx context.Context) {
	l.mu.Lock()
	all := slices.Sorted(maps.Keys(l.shelves))
	l.mu.Unlock()
	for _, project := range all {
		l.mu.Lock()
		s := l.shelves[project]
		delete(l.shelves, project)
		l.mu.Unlock()
		if s == nil {
			continue
		}
		if ctx.Err() != nil {
			return
		}
		one, end := context.WithTimeout(ctx, longest)
		more, err := l.give(one, project, s)
		end()
		if err != nil && ctx.Err() == nil {
			fmt.Fprintf(os.Stderr, "memory: the tickets of %s: %v\n", project, err)
		}
		if s.pulls || len(s.issues)+len(s.works) > 0 { // what was not done waits, behind what came meanwhile
			l.mu.Lock()
			if now := l.shelves[project]; now == nil {
				l.shelves[project] = s
			} else if !now.whole {
				maps.Copy(s.issues, now.issues)
				maps.Copy(s.works, now.works)
				now.issues, now.works, now.pulls = s.issues, s.works, s.pulls
			}
			l.mu.Unlock()
		}
		if more {
			l.ring()
		}
	}
}

// inPlainWords is why a server did not answer, for a person. The log has the rest.
func inPlainWords(err error) string {
	var refusal Refusal
	switch {
	case err == nil:
		return ""
	case errors.As(err, &refusal):
		return refusal.Words
	}
	return trouble.Says("The tickets could not be read.", err)
}

// give brings what waits on a shelf into the memory, the newest first, and takes it off the shelf.
// more says that it stopped only to let others have their turn.
func (l *Librarian) give(ctx context.Context, project string, s *shelf) (more bool, err error) {
	if s.board == nil || s.err != nil {
		return false, l.Memory.Hear(ctx, project, nil, inPlainWords(s.err))
	}
	known, err := l.Memory.Talks(ctx, project)
	if err != nil {
		return false, err
	}
	var said error
	if s.whole {
		s.whole = false
		l.gone(ctx, project, s, known)
	}
	if s.pulls {
		all, err := s.board.issues.(history).works(ctx, time.Time{})
		if said = s.board.explain(ctx, err, 0, false); err == nil {
			s.pulls = false
			for _, w := range all {
				if have, is := s.works[w.number]; !is || have.updated.Before(w.updated) {
					s.works[w.number] = w
				}
			}
		}
	}
	var talks []memory.Talk
	for _, w := range s.works {
		t := memory.Talk{Kind: memory.Change, Number: w.number, Title: w.title, Text: unsigned(w.text), Changed: w.updated}
		if t.Version = version(w.updated); known[t.Address()] != t.Version {
			talks = append(talks, t)
		}
	}
	comments := map[int]int{}
	for _, i := range s.issues {
		t := memory.Talk{Kind: memory.Ticket, Number: i.Number, Title: i.Title, Text: unsigned(i.Text), Link: i.URL, Changed: i.Updated}
		if t.Version = version(i.Updated); known[t.Address()] != t.Version {
			talks = append(talks, t)
			comments[i.Number] = i.Comments
		}
	}
	slices.SortFunc(talks, func(a, b memory.Talk) int {
		return cmp.Or(b.Changed.Compare(a.Changed), cmp.Compare(b.Number, a.Number))
	})
	asked := 0
	for {
		var some []memory.Talk
		for _, t := range talks[:min(len(talks), 20)] {
			if t.Kind == memory.Ticket && comments[t.Number] > 0 {
				all, err := s.board.Comments(ctx, s.issues[t.Number])
				if err != nil {
					said = err
					break
				}
				asked++
				for _, c := range all {
					t.Comments = append(t.Comments, memory.Said{At: c.Created, Text: unsigned(c.Text)})
				}
			}
			some = append(some, t)
		}
		talks = talks[len(some):]
		words := inPlainWords(said)
		if words == "" && len(talks) > 0 {
			words = fmt.Sprintf("%d of them are not read yet.", len(talks))
		}
		if err := l.Memory.Hear(ctx, project, some, words); err != nil {
			return false, err
		}
		if said != nil || len(talks) == 0 || asked >= mostTalks {
			break
		}
	}
	left := &shelf{issues: map[int]Issue{}, works: map[int]work{}}
	for _, t := range talks {
		if t.Kind == memory.Ticket {
			left.issues[t.Number] = s.issues[t.Number]
		} else {
			left.works[t.Number] = s.works[t.Number]
		}
	}
	s.issues, s.works = left.issues, left.works
	return len(talks) > 0 && said == nil, nil
}

// gone takes tickets away that the server does not have any more. A list can be behind, so it is
// asked for each of them.
func (l *Librarian) gone(ctx context.Context, project string, s *shelf, known map[string]string) {
	looked := 0
	for _, address := range slices.Sorted(maps.Keys(known)) {
		a, err := memory.ParseAddress(address)
		n := 0
		if _, no := fmt.Sscan(a.Name, &n); err != nil || no != nil || a.Kind != memory.Ticket || s.issues[n].Number == n {
			continue
		}
		if looked++; looked > mostGone {
			return
		}
		if _, err := s.board.read(ctx, n); status(err) == http.StatusNotFound || status(err) == http.StatusGone {
			if err := l.Memory.Gone(ctx, project, n); err != nil {
				fmt.Fprintf(os.Stderr, "memory: %s of %s: %v\n", address, project, err)
			}
		}
	}
}

func version(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// unsigned is a text without the line that Agenity puts under what an agent writes.
func unsigned(text string) string { return strings.TrimSpace(Signature.ReplaceAllString(text, "")) }
