package mcpserver

import (
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/runtime"
)

// smallTalk ends the thanks between two agents. Some models answer each message, also a thumb
// up, and two of them never stop: each turn costs what their whole context costs.
type smallTalk struct {
	mu    sync.Mutex
	runs  map[[2]string]shortWords
	talks map[[2]string]shortWords // of any length, see goesInCircles
}

type shortWords struct {
	many int
	from string // who wrote the last one
	last time.Time
}

const (
	shortWord    = 90 // characters: "Thanks, I will let you know if anything else is needed."
	shortForgets = 10 * time.Minute
)

// limitsFor are the limits in the project of an agent.
func (s *Server) limitsFor(name string) func(limits.ID) int {
	is, _ := s.rt.Standing(name)
	return limits.Reads(s.rt.Limit).In(is.Team)
}

// goesInCircles says that these two have written to each other so often without a pause that this
// message is not sent. An answer wakes the other one, who answers it, and some models never end that:
// a lead and Agenity itself used up the money of a day in twelve minutes. It ends here, for whoever
// is not answered has nothing to answer. Between two agents each answer counts too (limits.ToAndFro), and Agenity itself answers each
// message (limits.ToItself).
func (t *smallTalk) goesInCircles(from, to string, now time.Time, of func(limits.ID) int) bool {
	if from == "" || from == to {
		return false
	}
	pair, most := [2]string{min(from, to), max(from, to)}, of(limits.ToAndFro)
	if to == runtime.Itself {
		most = of(limits.ToItself)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.talks == nil {
		t.talks = map[[2]string]shortWords{}
	}
	run := t.talks[pair]
	if now.Sub(run.last) > shortForgets {
		run = shortWords{}
	}
	if run.from != from || to == runtime.Itself { // the answers of Agenity itself do not come by here
		run.many++
	}
	if run.many > most {
		return true
	}
	run.from, run.last = from, now
	t.talks[pair] = run
	return false
}

// notInCircles is what the one hears whose message was not sent.
func notInCircles(to string) string {
	if to == runtime.Itself {
		return "Not sent: you have written to Agenity itself several times within a few minutes, and it knows no more than it has told you. Do not write to it about this again. Decide yourself what you can decide and go on with your work, or end your turn. What only the person can answer, ask them with agenity.choices."
	}
	return fmt.Sprintf("Not sent: you and %s have answered each other many times without a pause, and each message costs a whole turn. Go on with the work on what you two know by now, or end your turn. Write down in the ticket what is still open. What only the person can answer, ask them with agenity.choices.", to)
}

// oneLeads says that one of the two leads work. A short word there is an order or a report.
func (s *Server) oneLeads(names ...string) bool {
	for _, name := range names {
		if is, runs := s.rt.Standing(name); runs && is.Leads() {
			return true
		}
	}
	return false
}

// stops says that this message is one short word too many between the two (most is limits.ShortWords: one word and its answer). A
// question, more than one line, a number or a name of something in code (`x`, a/b, a_b, a.py) is never small talk.
func (t *smallTalk) stops(from, to, text string, now time.Time, most int) bool {
	if from == "" || from == to {
		return false
	}
	pair := [2]string{min(from, to), max(from, to)}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.runs == nil {
		t.runs = map[[2]string]shortWords{}
	}
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > shortWord || strings.ContainsAny(text, "?？؟\n0123456789`/_@#") || strings.Contains(strings.TrimRight(text, ".!… "), ".") {
		delete(t.runs, pair)
		return false
	}
	run := t.runs[pair]
	if now.Sub(run.last) > shortForgets {
		run = shortWords{}
	}
	if run.from != from { // who writes several in a row waits for no answer
		run.many++
	}
	if run.many > most {
		return true
	}
	run.from, run.last = from, now
	t.runs[pair] = run
	return false
}
