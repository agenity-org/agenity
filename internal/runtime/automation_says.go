package runtime

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/foryou"
)

// What an automation says goes the ways that are there (docs/adr/0060, 9). Nobody of its name is there to hear
// an answer, so what it shows and asks stands with the one who leads the project, and that one hears the answer.

// LeadsRepo is the agent that leads the work in a repository and can hear something now, "" when there is none.
func (r *Runtime) LeadsRepo(repo string) string {
	r.mu.Lock()
	all := slices.Collect(maps.Values(r.desired))
	r.mu.Unlock()
	slices.SortFunc(all, func(a, b *desired) int { return strings.Compare(a.id, b.id) })
	for _, d := range all {
		if at := r.repoOf(d); at == "" || RepoAddress(at) != RepoAddress(repo) {
			continue
		}
		r.mu.Lock()
		name := d.spec.Name
		is, _ := r.standingLocked(name)
		leads := is.Leads() && !is.Off && !is.Stopped && is.Led == "" && is.Takes == "" && KindOf(is.Role) != RoleMemberShepherd
		r.mu.Unlock()
		if leads {
			return name
		}
	}
	return ""
}

// ReposHere are the addresses of the repositories in which a project has agents, also when none of them runs. known is false
// when nobody can say of one of them where it works.
func (r *Runtime) ReposHere() (here map[string]bool, known bool) {
	r.mu.Lock()
	all := slices.Concat(slices.Collect(maps.Values(r.inProjectsLocked()))...)
	r.mu.Unlock()
	here = map[string]bool{}
	for _, d := range all {
		repo, err := r.whichRepo(d)
		r.mu.Lock()
		new := d.repo == nil // it has not begun yet
		repo = cmp.Or(repo, map[bool]string{true: d.spec.RepoURL}[new])
		r.mu.Unlock()
		if err != nil || new && repo == "" {
			return nil, false
		}
		if repo != "" {
			here[RepoAddress(repo)] = true
		}
	}
	return here, true
}

// AutomationAsks puts a question of an automation before its owner. The same one stands there once.
func (r *Runtime) AutomationAsks(owner, lead, name string, q foryou.Item) {
	q.Text = fmt.Sprintf("The automation “%s” asks: %s", name, q.Text)
	if lead == "" {
		r.ItselfTells(owner, inFull(q))
		return
	}
	q = r.itemFrom(lead, foryou.Question, q)
	q.Person = owner
	if q, was := r.forYou.Ask(q); was == foryou.New {
		r.inbox(told{id: q.ID, from: lead, person: owner, kind: foryou.Question, body: q.Text, heard: inFull(q), instead: true})
	}
}

// AutomationShows gives the owner of an automation a page to look at, which they keep or not. id is the same
// each time that it is said, and then it is there once.
func (r *Runtime) AutomationShows(owner, lead, name, id, repo, title, text string) error {
	i := foryou.Item{ID: "msg-" + id, Text: fmt.Sprintf("The automation “%s” has written “%s”.", name, title), Repo: repo}
	if len(r.forYou.All(func(o foryou.Item) bool { return o.ID == i.ID })) > 0 {
		return nil
	}
	folder, page := r.forYou.Folder(i.ID), "# "+title+"\n\n"+text+"\n"
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(folder, "0"), []byte(page), 0o600); err != nil {
		return err
	}
	i.Files = []foryou.File{{Name: foryou.Called(title) + ".md", Size: int64(len(page))}}
	from := cmp.Or(lead, Itself)
	i = r.itemFrom(from, foryou.Look, i)
	i.Person = owner
	r.forYou.Add(i)
	r.inbox(told{id: i.ID, from: from, person: owner, kind: foryou.Look, body: i.Text, heard: "[" + string(foryou.Look) + "] " + i.Text, instead: true})
	return nil
}
