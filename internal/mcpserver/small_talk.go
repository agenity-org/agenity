package mcpserver

import (
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// smallTalk ends the thanks between two agents. Some models answer each message, also a thumb
// up, and two of them never stop: each turn costs what their whole context costs.
type smallTalk struct {
	mu   sync.Mutex
	runs map[[2]string]shortWords
}

type shortWords struct {
	many int
	from string // who wrote the last one
	last time.Time
}

const (
	shortWord    = 90 // characters: "Thanks, I will let you know if anything else is needed."
	mostShort    = 2  // to and fro between two agents: one word and its answer
	shortForgets = 10 * time.Minute
)

// oneLeads says that one of the two leads work. A short word there is an order or a report.
func (s *Server) oneLeads(names ...string) bool {
	for _, name := range names {
		if is, runs := s.rt.Standing(name); runs && is.Leads() {
			return true
		}
	}
	return false
}

// stops says that this message is one short word too many between the two. A question, more
// than one line, a number or a name of something in code (`x`, a/b, a_b, a.py) is never small talk.
func (t *smallTalk) stops(from, to, text string, now time.Time) bool {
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
	if run.many > mostShort {
		return true
	}
	run.from, run.last = from, now
	t.runs[pair] = run
	return false
}
