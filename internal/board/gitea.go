package board

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
)

// gitea is the issues of a repository on a Gitea or a Forgejo. Much of it is as on
// GitHub, but a label has a number, and a page has as many issues as the server likes.
// https://gitea.com/swagger.v1.json, https://codeberg.org/swagger.v1.json
type gitea struct{ github }

func (g gitea) list(ctx context.Context, state string) ([]Issue, bool, error) {
	return pages(0, func(page int) ([]Issue, int, error) {
		return g.page(ctx, fmt.Sprintf("/issues?type=issues&state=%s&limit=50&page=%d", state, page))
	})
}

func (g gitea) comments(ctx context.Context, of Issue) ([]Comment, error) {
	all, err := g.commentsAt(ctx, fmt.Sprintf("/issues/%d/comments", of.Number))
	return all[max(0, len(all)-mostComments):], err
}

func (g gitea) change(ctx context.Context, number int, to Change) (Issue, error) {
	send := hubChange(to)
	switch {
	case to.Assignee == nil:
	case *to.Assignee == "":
		send["assignee"] = "" // it takes an empty list for none given
	default: // of a name that it does not know it says 500 and no more
		var may []hubUser
		if err := g.ask(ctx, http.MethodGet, "/assignees", nil, &may); err != nil {
			return Issue{}, err
		}
		if !slices.ContainsFunc(may, func(u hubUser) bool { return strings.EqualFold(u.Login, *to.Assignee) }) {
			return Issue{}, g.nobody(*to.Assignee)
		}
	}
	var said hubIssue
	err := g.ask(ctx, http.MethodPatch, fmt.Sprintf("/issues/%d", number), send, &said)
	return said.issue(), err
}

func (g gitea) move(ctx context.Context, number int, to Column) error {
	at := fmt.Sprintf("/issues/%d/labels", number)
	var said []hubLabel // those of the issue then
	if to.Label == "" {
		if err := g.ask(ctx, http.MethodGet, at, nil, &said); err != nil {
			return err
		}
	} else {
		id, err := g.labelOf(ctx, to)
		if err != nil {
			return err
		}
		if err := g.ask(ctx, http.MethodPost, at, map[string]any{"labels": []int64{id}}, &said); err != nil {
			return err
		}
	}
	var err error
	for _, l := range others(hubLabels(said), to) {
		err = cmp.Or(err, unlessGone(g.ask(ctx, http.MethodDelete, fmt.Sprintf("%s/%d", at, l.id), nil, nil)))
	}
	return err
}

// making is held while a label is looked for and made, one lock for each repository.
// Two agents that move their first tickets at once would each make one of that name.
var making sync.Map

// labelOf finds the number of a column's label in the repository, and makes the label
// when it is not there.
func (g gitea) labelOf(ctx context.Context, of Column) (int64, error) {
	lock, _ := making.LoadOrStore(g.api, &sync.Mutex{})
	lock.(*sync.Mutex).Lock()
	defer lock.(*sync.Mutex).Unlock()
	for page, before := 1, 0; page <= mostPages; page++ {
		var some []hubLabel
		if err := g.ask(ctx, http.MethodGet, fmt.Sprintf("/labels?limit=50&page=%d", page), nil, &some); err != nil {
			return 0, err
		}
		if i := slices.IndexFunc(some, func(l hubLabel) bool { return strings.EqualFold(l.Name, of.Label) }); i >= 0 {
			return some[i].ID, nil
		}
		if len(some) == 0 || len(some) < before {
			break
		}
		before = len(some)
	}
	var made hubLabel
	err := g.ask(ctx, http.MethodPost, "/labels", map[string]any{"name": of.Label, "color": "#" + of.color}, &made)
	return made.ID, err
}
