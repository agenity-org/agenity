package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/artifacts"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/rights"
)

// What an automation says goes the ways that are there (docs/adr/0060, 9). Nobody of its name is there to hear
// an answer, so what it shows and asks stands with the one who leads the project, and that one hears the answer.

// LeadsRepo is the agent that leads the work in a repository and can hear something now, in a project in which this person
// orders work: two projects can have one repository. An automation says the words of its owner at another time, so the lead has
// to be one that takes their words: none on the subscription of somebody else (docs/adr/0062, 3). The error says why there is none.
func (r *Runtime) LeadsRepo(repo, person string) (string, error) {
	no := errors.New("nobody leads this project now. It is told as soon as somebody does")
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
		leads := d.spec.seat == nil && is.Leads() && !is.Off && !is.Stopped && is.Led == "" && is.Takes == "" && KindOf(is.Role) != RoleMemberShepherd &&
			(r.rights.Load() == nil || r.rightThereLocked(d, Asker{Person: person}).Has(rights.OrderWork))
		r.mu.Unlock()
		if !leads {
			continue
		}
		err := r.GivesWork(name, person)
		if err == nil {
			return name, nil
		}
		if whose := (NotYours{}); errors.As(err, &whose) && whose.Who != "" {
			err = fmt.Errorf("%s works for %s, and hears nothing from an automation of somebody else. It is told as soon as whoever leads works for the owner of this automation, or for all", name, whose.Who)
		}
		no = err
	}
	return "", no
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

const automationAsks = "The automation “" // so its questions begin, in the name of the one who leads

// AutomationAsks puts a question of an automation before its owner. The same one stands there once.
func (r *Runtime) AutomationAsks(owner, lead, name string, q foryou.Item) {
	q.Text = fmt.Sprintf(automationAsks+"%s” asks: %s", name, q.Text)
	if lead == "" {
		r.ItselfTells(owner, inFull(q))
		return
	}
	q = r.itemInstead(lead, foryou.Question, q)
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
	folder, file := r.forYou.Folder(i.ID), artifacts.Incoming{Name: foryou.Called(title) + ".md", Content: []byte("# " + title + "\n\n" + text + "\n")}
	how := foryou.Look
	ctx, cancel := context.WithTimeout(context.Background(), showTime)
	defer cancel()
	a, came, err := r.Brings(ctx, Brought{Repo: repo, Person: owner, By: "automation-" + name, From: name, How: artifacts.Shown, Title: title, Message: i.ID, Asked: true, Files: []artifacts.Incoming{file}})
	if err == nil && a.ID != "" {
		if how = r.asksWhere(a); how == foryou.Answer && came == artifacts.Known {
			return nil // it was told before, and Agenity has ended before it could note that
		}
		if i.Files, i.Artifact, err = r.ofArtifact(ctx, a); err != nil {
			return err
		}
	} else { // there is no library, or nobody works in the project: it lies beside the message
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(folder, "0"), file.Content, 0o600); err != nil {
			return err
		}
		i.Files = []foryou.File{{Name: file.Name, Size: int64(len(file.Content))}}
	}
	from := cmp.Or(lead, Itself)
	i = r.itemInstead(from, how, i)
	i.Person = owner
	if how == foryou.Look {
		r.forYou.Add(i)
	}
	r.inbox(told{id: i.ID, from: from, person: owner, kind: how, body: i.Text, heard: "[" + string(how) + "] " + i.Text, instead: true})
	return nil
}
