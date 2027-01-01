package rules

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// What holds in a project lies as a file in its repository too, where everybody can read it who reads the code. The page counts:
// what somebody writes into the file changes nothing, and the next change on the page writes over it.

// Where each of them lies.
const (
	WhoFile    = ".agenity/rules/who-does-what.md"
	RolesFile  = ".agenity/rules/roles.md"
	LimitsFile = ".agenity/rules/limits.md"
	TextsFile  = ".agenity/rules/texts.md"
)

// copied is one of the files, with what is in it and the first line of its commits.
type copied struct {
	path, said, back string
	areas            []string // without a rule in one of them there is no file
	text             func(f *Files, project string) string
}

var copies = []copied{
	{WhoFile, "docs: who does what", "docs: who does what is as shipped again", []string{WhoDoesWhat, InReading}, func(f *Files, project string) string {
		return f.Book.Table(project, f.Crew(project), f.Roles())
	}},
	{RolesFile, "docs: the roles of the agents", "docs: the roles of the agents are as shipped again", []string{InRoles, InSkills}, func(f *Files, project string) string {
		return f.Book.RolesText(project, f.Skills())
	}},
	{LimitsFile, "docs: the limits of the work", "docs: the limits of the work are as shipped again", []string{InLimits}, func(f *Files, project string) string {
		return f.Book.LimitsText(project)
	}},
	{TextsFile, "docs: the texts that steer the work", "docs: the texts that steer the work are as shipped again", []string{InTexts}, func(f *Files, project string) string {
		return f.Book.TextsText(project)
	}},
}

const (
	untilWritten = time.Minute      // several changes in a row are one commit
	untilAgain   = 15 * time.Minute // after a Git server that did not answer
)

// File is how the copy of a project stands.
type File struct {
	Path  string
	At    time.Time // when it was written or looked at last, zero when not yet
	Waits bool
	Why   string // why it is not there, for a person
}

// Files writes them. Each project that has something other than the shipped rules has one, in all others there is none.
type Files struct {
	Book     *Book
	Projects func() []string             // all that there are
	Repo     func(project string) string // "" when it has none
	Crew     func(project string) Crew   // the agents there
	Roles    func() []Column             // all roles with their names
	Skills   func() map[string]string    // all skills by their IDs, with their names
	Set      func(ctx context.Context, repo, path string, content []byte, message string) error
	Remove   func(ctx context.Context, repo, path, message string) error
	Refused  func(error) string // the words for a person when asking again changes nothing, else ""
	Wait     time.Duration      // for tests

	mu   sync.Mutex
	due  map[string]time.Time
	is   map[string]File // by project and path
	wake chan struct{}
}

// Open lets them follow the rules. It is called before anybody changes something.
func (f *Files) Open() *Files {
	f.due, f.is, f.wake = map[string]time.Time{}, map[string]File{}, make(chan struct{}, 1)
	f.Wait = cmp.Or(f.Wait, untilWritten)
	f.Book.Tells(f.changed)
	return f
}

// changed notes that the file of a project says something else now, or with "" those of all.
func (f *Files) changed(project string) { f.soon(f.Wait, project) }

func (f *Files) soon(wait time.Duration, project string) {
	all := []string{project}
	if project == "" {
		all = f.Projects()
	}
	f.mu.Lock()
	for _, one := range all {
		f.due[one] = time.Now().Add(wait)
	}
	f.mu.Unlock()
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

// Of is how a file of a project stands.
func (f *Files) Of(project, path string) File {
	if f == nil {
		return File{Path: path}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	is := f.is[project+" "+path]
	is.Path = path
	_, is.Waits = f.due[project]
	return is
}

// Run writes what is due, until ctx ends. What was changed in the last minute before Agenity ended is written now.
func (f *Files) Run(ctx context.Context) {
	for _, project := range f.Projects() {
		if slices.ContainsFunc(copies, func(one copied) bool { return f.Book.set(project, one.areas...) }) {
			f.soon(f.Wait, project)
		}
	}
	for {
		wait := time.Hour
		f.mu.Lock()
		var now []string
		for project, at := range f.due {
			if left := time.Until(at); left <= 0 {
				now = append(now, project)
				delete(f.due, project)
			} else {
				wait = min(wait, left)
			}
		}
		f.mu.Unlock()
		for _, project := range now {
			f.write(ctx, project)
		}
		if len(now) > 0 {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-f.wake:
		case <-time.After(wait):
		}
	}
}

func (f *Files) write(ctx context.Context, project string) {
	if !slices.Contains(f.Projects(), project) {
		return // it is gone, and its repository is not Agenity's any more
	}
	repo := f.Repo(project)
	for _, one := range copies {
		is := File{At: time.Now()}
		if repo == "" {
			is.Why = "This project has no repository at a Git server."
		} else {
			within, cancel := context.WithTimeout(ctx, time.Minute)
			var err error
			if f.Book.set(project, one.areas...) {
				err = f.Set(within, repo, one.path, []byte(one.text(f, project)), one.said+"\n\nChanged on the page Rules of Agenity.\n")
			} else {
				err = f.Remove(within, repo, one.path, one.back+"\n\nSet back on the page Rules of Agenity.\n")
			}
			cancel()
			switch why := ""; {
			case err == nil:
			case errors.Is(err, context.Canceled):
				return
			default:
				if why = f.Refused(err); why == "" {
					why = "The Git server does not answer. Agenity tries it again."
					f.soon(untilAgain, project)
				}
				is.At, is.Why = time.Time{}, why
				fmt.Fprintf(os.Stderr, "[rules] %s of %q could not be written: %v\n", one.path, project, err)
			}
		}
		f.mu.Lock()
		f.is[project+" "+one.path] = is
		f.mu.Unlock()
	}
}

// set says whether something of these kinds holds in a project that is not as shipped.
func (b *Book) set(project string, areas ...string) bool {
	return slices.ContainsFunc(areas, func(area string) bool { return len(b.own(area, project))+len(b.own(area, "")) > 0 })
}

// Says are the parts in words, as the page says them.
var Says = map[string]string{
	Does: "does it", Last: "has the last word", Both: "does it and has the last word", Asked: "is asked before", Told: "hears of it after", "": "has nothing to do with it",
}

// Table is who does what in a project, to read.
func (b *Book) Table(project string, crew Crew, all []Column) string {
	var t strings.Builder
	t.WriteString("# Who does what\n\nAgenity writes this file. The page Rules counts, under “Who does what”: what is changed here changes nothing there.\n\n" +
		"R does it, A has the last word, C is asked before, I hears of it after. What a person has set is **bold**.\n\n| Work | You |")
	rows := b.Rows(project, nil)
	columns := []Column{{ID: Person}}
	for _, one := range all {
		if slices.ContainsFunc(rows, func(r Row) bool { return r.Part(one.ID) != "" }) {
			columns = append(columns, one)
			t.WriteString(" " + inTable(one.Name) + " |")
		}
	}
	t.WriteString("\n|---|" + strings.Repeat("---|", len(columns)) + "\n")
	for _, r := range rows {
		t.WriteString("| " + r.Work.Name + " |")
		for _, one := range columns {
			part := r.Part(one.ID)
			if part != r.Work.shipped[one.ID] {
				part = "**" + cmp.Or(part, "-") + "**"
			}
			t.WriteString(" " + part + " |")
		}
		t.WriteString("\n")
	}
	var alone strings.Builder
	for _, r := range b.Rows(project, crew) {
		for _, one := range crew {
			if c := r.Cells[one.ID]; c.Own != nil {
				fmt.Fprintf(&alone, "- %s: %s %s.\n", r.Work.Name, one.Name, Says[c.Part])
			}
		}
	}
	if len(crew) > 0 && alone.Len() > 0 {
		t.WriteString("\nSet for one agent, whatever its roles are:\n\n" + alone.String())
	}
	return t.String() + b.costlyText(project)
}

// RolesText are the roles of a project, to read.
func (b *Book) RolesText(project string, skills map[string]string) string {
	var t strings.Builder
	t.WriteString("# The roles of the agents\n\nAgenity writes this file. The page Rules counts, under “Roles”: what is changed here changes nothing there.\n")
	for _, one := range b.RolesIn(project) {
		if one.Gone != nil {
			continue
		}
		t.WriteString("\n## " + one.Name + "\n\n" + one.Description + "\n")
		var with []string
		if one.Model != BySize {
			t.WriteString("\nThinks with: " + strings.Replace(one.Model, " ", ", ", 1) + "\n")
		}
		for _, id := range one.DefaultSkills {
			with = append(with, cmp.Or(skills[id], id))
		}
		if len(with) > 0 {
			t.WriteString("\nSkills: " + strings.Join(with, ", ") + "\n")
		}
		t.WriteString("\n" + strings.TrimSpace(one.PrimaryPrompt) + "\n")
	}
	return t.String()
}

func inTable(s string) string { return strings.NewReplacer("|", "/", "\n", " ").Replace(s) }
