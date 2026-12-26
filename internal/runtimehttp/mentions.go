package runtimehttp

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// mentionsIn is parseMentions for a text to these agents. A name that parseMentions reads
// only in part, as one with a space from the time before those were refused, is found whole.
func mentionsIn(body string, agents []string) []string {
	odd := slices.DeleteFunc(slices.Clone(agents), func(name string) bool {
		return name == "" || mentionRegex.FindString("@"+name) == "@"+name
	})
	slices.SortFunc(odd, func(a, b string) int { return cmp.Compare(len(b), len(a)) }) // "my agent 2" before "my agent"
	var whole []string
	for _, name := range odd {
		rest, found := "", false
		for {
			before, after, more := strings.Cut(body, "@"+name)
			if !more {
				break
			}
			if next, _ := utf8.DecodeRuneInString(after); unicode.IsLetter(next) || unicode.IsDigit(next) {
				rest += before + "@" + name // a longer word, not this name
			} else {
				rest, found = rest+before+" ", true
			}
			body = after
		}
		if body = rest + body; found {
			whole = append(whole, name)
		}
	}
	return append(parseMentions(body), whole...)
}

// allAgents are the names of all agents, also of those that do not run.
func (s *Server) allAgents() []string {
	if s.rt == nil {
		return nil
	}
	return s.rt.AgentNames()
}

// stoppedOf are those of the agents that somebody stopped.
func (s *Server) stoppedOf(agents []string) []string {
	return slices.DeleteFunc(slices.Clone(agents), func(name string) bool {
		return s.rt == nil || !s.rt.IsStopped(name)
	})
}
