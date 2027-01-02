package kits

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// system is the one runner that belongs to the system, as the shell does. No connector brings it.
var system = &Kit{Part: "make", Rank: 5, Runner: &Runner{
	Word: "make", Call: "make ", Files: []string{"GNUmakefile", "makefile", "Makefile"}, Named: NamedBy(regexp.MustCompile(`(?m)^([A-Za-z0-9_.-]+)[ \t]*:(?:[^=]|$)`)),
}}

// NamedBy finds the commands of a runner by the line with which each begins. Nobody reads what they do.
func NamedBy(line *regexp.Regexp) func(text string) map[string]string {
	return func(text string) map[string]string {
		all := map[string]string{}
		for _, one := range line.FindAllStringSubmatch(text, -1) {
			all[one[1]] = ""
		}
		return all
	}
}

// decides: a file of a runner that the check calls is a part of the check.
func (r *Runner) decides() Decides {
	var names []string
	for _, name := range r.Files {
		names = append(names, regexp.QuoteMeta(name))
	}
	called := Word(r.Word)
	return Decides{Files: regexp.MustCompile(`(^|/)(` + strings.Join(names, "|") + `)$`), Newly: InPlace, Parts: func(text string, does Work) map[string]string {
		if !called.MatchString(does.Says) {
			return nil
		}
		return map[string]string{"": text}
	}}
}

// Calls says whether commands call the runner that has a file, and is false for a file of no runner.
func (s Set) Calls(says, name string) (calls, its bool) {
	for _, one := range s.Kits {
		if r := one.Runner; r != nil && r.Word != "" && slices.Contains(r.Files, path.Base(name)) {
			return Word(r.Word).MatchString(says), true
		}
	}
	return false, false
}

// Reach is how more is called out of a file, nil when nobody knows that of it.
func (s Set) Reach(name string) *Reach {
	for _, one := range s.Kits {
		for i := range one.Reaches {
			if one.Reaches[i].Files.MatchString(path.Base(name)) {
				return &one.Reaches[i]
			}
		}
	}
	return nil
}
