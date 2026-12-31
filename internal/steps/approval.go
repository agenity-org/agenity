package steps

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
)

// What stands in the Inbox of a person before a run, and what follows from their answer (docs/adr/0059, 5; 0065).

// Follows is the name of what follows from the answer, see WhenSaid in internal/runtime.
const Follows = "step"

// RunIn is the run that an item asks about, "" when it asks about something else.
func RunIn(i foryou.Item) string {
	var is theOne
	if i.Does == Follows {
		_ = json.Unmarshal(i.Exactly, &is)
	}
	return is.Run
}

// theOne comes back with the answer: this run alone, of the step as they have read it.
type theOne struct {
	Run string `json:"run"`
	Sum string `json:"sum"`
}

// Around is what others know about a run.
type Around struct {
	Key     func(id string) string                                 // what whoever is asked calls that key of the vault, "" where it is not theirs
	Cluster func(id string) string                                 // what a person calls it
	Commits func(repo, from, to string) (some []string, count int) // that the second has and the first has not
	In      *time.Location                                         // of whoever is asked
}

// Approval is what whoever answers for a step has to know before they say yes to this run. What can go wrong stands first. Only Why
// is in the words of the agent, and the page says so.
func (s *Steps) Approval(r Run, step Step, around Around) foryou.Item {
	exactly, _ := json.Marshal(theOne{r.ID, r.Sum})
	title := "Run the step " + r.Step
	if chosen := r.chosen(); len(chosen) > 0 {
		title += " with " + strings.Join(chosen, ", ")
	}
	// Agenity itself asks this, so it stays when the agent goes or works for somebody else.
	is := foryou.Item{Kind: foryou.Approval, Person: r.Person, From: r.Agent, Repo: r.Repo, Ticket: r.Ticket, Key: Follows + "/" + r.ID, Does: Follows, Exactly: exactly,
		Title: title + "?", Text: r.Does, Facts: s.facts(r, step, around), Choices: []string{"Yes, run it once", "No"}}
	if r.Why != "" {
		is.Why = r.Agent + " says: “" + r.Why + "”"
	}
	return is
}

// chosen are the values that the agent has chosen, in the order of their names.
func (r Run) chosen() (all []string) {
	for _, name := range r.names() {
		all = append(all, r.Values[name])
	}
	return all
}

func (r Run) names() (all []string) {
	for name, is := range r.Values {
		if is != r.Commit || r.Commit == "" {
			all = append(all, name)
		}
	}
	slices.Sort(all)
	return all
}

func (s *Steps) facts(r Run, step Step, around Around) (all []foryou.Fact) {
	add := func(name string, text ...string) {
		if text = slices.DeleteFunc(text, func(one string) bool { return one == "" }); len(text) > 0 {
			all = append(all, foryou.Fact{Name: name, Text: strings.Join(text, "\n")})
		}
	}
	warns := func(name string, text ...string) {
		n := len(all)
		if add(name, text...); len(all) > n {
			all[n].Warns = true
		}
	}
	called := func(name string) string {
		for _, v := range step.Values {
			if v.Name == name && v.About != "" {
				return v.About
			}
		}
		return name
	}
	on := func(m Moment) string { return m.Wall.In(cmp.Or(around.In, time.UTC)).Format("2 Jan 15:04") }
	short := func(commit string) string { return cmp.Or(commit[:min(8, len(commit))], "none") }
	commits := func(from, to string) ([]string, int) {
		if around.Commits == nil || from == "" || to == "" || from == to {
			return nil, 0
		}
		return around.Commits(r.Repo, from, to)
	}

	var back []string
	if there, is := s.Replaces(r); is {
		for _, one := range step.GoesBack(r, there) {
			back = append(back, fmt.Sprintf("%s %s is older than %s, which is there now.", called(one[0]), one[1], one[2]))
		}
		if _, less := commits(r.Commit, there.Commit); less > 0 {
			if _, more := commits(there.Commit, r.Commit); more == 0 {
				back = append(back, "The code is older than what is there now: it takes "+amount(less, "commit")+" back.")
			}
		}
	}
	warns("It goes back", back...)
	var last *Run
	before := s.Before(r)
	for i, b := range before {
		if b.Step == r.Step && b.State == Done {
			last = &before[i]
		} else if b.State != Done {
			warns("Look at this first", fmt.Sprintf("The last run there, %s on %s, did not end well: %s.", b.Step, on(b.Asked), b.State.words()))
		}
	}

	for _, name := range r.names() {
		add(called(name), r.Values[name])
	}
	for _, one := range step.Settings {
		add(cmp.Or(one.About, one.Name), one.Text)
	}
	add("It changes", r.Place)
	if step.At != "" {
		at := ""
		if around.Cluster != nil {
			at = around.Cluster(step.At)
		}
		add("It runs in", "The cluster "+cmp.Or(at, step.At))
	}
	if r.Commit != "" {
		add("Code", "Commit "+short(r.Commit)+" of the main branch, all checks green.")
	}
	switch {
	case last == nil:
		add("Since the last time", "It has never run before.")
	default:
		var other []string
		for _, name := range r.names() {
			if was := last.Values[name]; was != r.Values[name] {
				other = append(other, fmt.Sprintf("%s: %s, before %s", called(name), r.Values[name], cmp.Or(was, "none")))
			}
		}
		if last.Sum != r.Sum {
			warns("The step has changed", "Its program or what it gets is another one than last time. Read it.")
		}
		if some, n := commits(last.Commit, r.Commit); n > 0 {
			other = append(other, amount(n, "new commit")+": "+strings.Join(some, "; ")+map[bool]string{true: " and more"}[n > len(some)])
		} else if last.Commit != r.Commit {
			other = append(other, "Another commit, before "+short(last.Commit)+".")
		}
		if len(other) == 0 && last.Sum == r.Sum {
			other = []string{"Nothing is different: it is the same as on " + on(last.Asked) + "."}
		}
		add("Since the last time", other...)
	}
	undo := s.UndoneBy(r.Repo, r.Step)
	if undo != "" {
		undo = "The step " + undo + " takes it back."
	}
	add("The way back", cmp.Or(undo, step.Back, "Nobody has written down a way back."))
	var keys []string
	for _, k := range step.Keys {
		from := "A key of whoever has accepted this step"
		switch k.From.Kind {
		case FromMounted:
			from = "File of the installation: " + k.From.ID
		case FromGit:
			from = "The sign-in of Agenity at the Git server"
		case FromVault:
			if around.Key != nil {
				from = cmp.Or(around.Key(k.From.ID), from)
			}
		}
		keys = append(keys, from+" ("+k.Name+")")
	}
	add("It gets the key", keys...)
	add("It reaches", cmp.Or(strings.Join(step.Hosts, ", "), "Nothing outside of its box."))
	add("It takes", "At most "+amount(step.Minutes, "minute")+".")
	return all
}

func amount(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}

// Said does what follows from the answer to an Approval. It comes again when Agenity ended before that was done, and then nothing
// happens twice.
func (s *Steps) Said(_ context.Context, i foryou.Item) error {
	var is theOne
	if err := json.Unmarshal(i.Exactly, &is); err != nil || is.Run == "" || is.Sum == "" {
		return errors.New("nobody can tell which step that is")
	}
	yes := i.Agreed()
	if r, there := s.RunOf(is.Run); there && (yes && r.Yes != nil || !yes && r.State == Refused) {
		return nil
	}
	who := s.whoIs(i.Person, Moment{Wall: i.At})
	if yes {
		_, err := s.Yes(is.Run, is.Sum, who, nil)
		return err
	}
	why := ""
	if len(i.Chose) == 1 { // what they have written behind their no
		why = strings.TrimPrefix(i.Said, i.Chose[0])
	}
	_, err := s.No(is.Run, who, why)
	return err
}
