package mcpserver

import (
	"cmp"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/runtime"
)

// looks ends the waiting of an agent that asks again and again how another one stands. Each look costs what its whole conversation costs, and it
// hears by itself when the other one is done (docs/adr/0073). The first ones are answered at once. Then a look waits for something new, and in the
// end Agenity ends that turn.
type looks struct {
	mu   sync.Mutex
	by   map[string]*looker // by the ID of whoever looks
	held int                // since Agenity runs
	ends int

	hold, apart, answers time.Duration // a test has shorter ones
}

// looker is one turn of an agent.
type looker struct {
	turn  string
	at    map[string]look // by the name of the other one, everyOne for all of them
	held  int
	ended bool // Agenity has tried to end it
}

type look struct {
	mark string
	many int
	with []string // these tools, each of which shows something else
	last time.Time
}

const (
	lookForgets = 10 * time.Minute

	holdsLook   = 25 * time.Second       // well below what a program gives a tool
	looksApart  = 200 * time.Millisecond // between two looks for something new
	lookAnswers = time.Second            // so long the program has to read the answer before its turn ends

	everyOne = "*"
)

// counts notes a look. wait is whether it is one too many: so many at the same agent in one turn are free while nothing about that one is
// new (limits.Looks), and one with each tool. Then so many in this turn wait (limits.LooksHeld), and ends is whether it is the next one, at which
// the turn ends. of reads these two.
func (l *looks) counts(by, at, tool string, is runtime.Look, now time.Time, of func(limits.ID) int) (wait, ends bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.by == nil {
		l.by = map[string]*looker{}
	}
	o := l.by[by]
	if o == nil || o.turn != is.Turn {
		o = &looker{turn: is.Turn, at: map[string]look{}}
		l.by[by] = o
	}
	was := o.at[at]
	if was.mark != is.Mark || now.Sub(was.last) > lookForgets {
		was = look{mark: is.Mark}
	}
	first := !slices.Contains(was.with, tool)
	if was.many, was.last = was.many+1, now; first {
		was.with = append(was.with, tool)
	}
	if o.at[at] = was; first || was.many <= of(limits.Looks) {
		return false, false
	}
	o.held++
	l.held++
	return true, o.held > of(limits.LooksHeld) && !o.ended
}

// sees notes that something was new while a look waited, and so its answer is the first one of that.
func (l *looks) sees(by, at, tool string, is runtime.Look, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if o := l.by[by]; o != nil && o.turn == is.Turn {
		o.at[at] = look{mark: is.Mark, many: 1, with: []string{tool}, last: now}
	}
}

// looksAt is how those stand whom a tool shows, when whoever calls may see them.
func (s *Server) looksAt(tool string, args json.RawMessage, w who, hear bool) (is runtime.Look, at string, known bool) {
	switch tool {
	case "peer_status", "read_pane", "get_peer_card":
		var a struct{ Name string }
		if json.Unmarshal(args, &a) != nil || a.Name == "" || s.withSomebodyElse(a.Name) || s.hears(w, a.Name) != nil {
			return is, "", false
		}
		is, known = s.rt.LooksAt(w.Caller, a.Name, hear)
		return is, a.Name, known
	case "list":
		reach := s.reach(w)
		for _, info := range s.rt.List() {
			if !reach.Sees(info.Name) {
				continue
			}
			if one, ok := s.rt.LooksAt(w.Caller, info.Name, false); ok {
				is.Turn, is.Mark, is.Hears, known = one.Turn, is.Mark+info.Name+one.Mark, is.Hears || one.Hears && one.Mine, true
			}
		}
		return is, everyOne, known
	}
	return is, "", false
}

// looksAgain is what an agent reads instead of what it has asked for, when it has just seen the same. "" is for every other look.
func (s *Server) looksAgain(tool string, args json.RawMessage, w who) string {
	if !w.agent || s.rt == nil {
		return ""
	}
	is, at, known := s.looksAt(tool, args, w, false)
	if !known {
		return ""
	}
	l := &s.looks
	wait, ends := l.counts(w.ID, at, tool, is, time.Now(), s.limitsFor(w.Name))
	if !wait {
		return ""
	}
	if promised, _, _ := s.looksAt(tool, args, w, true); ends && promised.Hears && s.rt.MayStopLooking(w.Caller) {
		l.mu.Lock()
		l.by[w.ID].ended = true
		l.mu.Unlock()
		time.AfterFunc(cmp.Or(l.answers, lookAnswers), func() {
			if s.rt.StopsLooking(w.Caller, is.Turn) {
				l.mu.Lock()
				l.ends++
				l.mu.Unlock()
				l.logs("the turn of " + w.Name + " is ended, which looked again and again")
			}
		})
		return nothingNew(at, is) + " Agenity ends this turn now, because you look again and again."
	}
	for until := time.Now().Add(cmp.Or(l.hold, holdsLook)); time.Now().Before(until); {
		time.Sleep(cmp.Or(l.apart, looksApart))
		now, _, known := s.looksAt(tool, args, w, false)
		if !known || now.Turn != is.Turn { // it is gone, its turn is over, or Agenity ends
			break
		}
		if now.Mark != is.Mark {
			l.sees(w.ID, at, tool, now, time.Now())
			return ""
		}
	}
	l.logs(w.Name + " looked once more at what it had seen")
	return nothingNew(at, is)
}

func (l *looks) logs(what string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	log.Printf("[agenity-looks] %s: %d looks held and %d turns ended since Agenity runs", what, l.held, l.ends)
}

func nothingNew(at string, is runtime.Look) string {
	says, who := "Nothing new", at
	if at == everyOne {
		who = "one of them"
	}
	if is.Begins > 0 {
		says += fmt.Sprintf(": %s begins with ticket #%d", who, is.Begins)
	}
	if is.Hears {
		return fmt.Sprintf("%s. End your turn now: you hear it when %s is done or asks.", says, who)
	}
	return fmt.Sprintf("%s, and another look shows the same. Write to %s what is to be done, or end your turn.", says, who)
}
