package board

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/forge"
)

// A change that somebody can look at before it counts (docs/adr/0056): files on a branch of their own, and a pull
// request for it. The main branch stays as it is.

// Text is a file of the repository as it is on a branch, "" for the main one. is says whether there is one.
func (b *Board) Text(ctx context.Context, path, branch string) (content string, is bool, err error) {
	text, _, is, err := b.git.Text(ctx, path, branch)
	return string(text), is, b.explainPull(err, "read files there")
}

// IsOpen says whether people outside of the project can read the repository: it is public, or all who have an account at its server see it.
func (b *Board) IsOpen(ctx context.Context) (bool, error) {
	is, err := b.git.Public(ctx)
	return is, b.explainPull(err, "see this repository")
}

const mostTrees = 100 // pages of files. Some servers give a hundred on each

// Where says where files lie on the main branch, by the names that Git gives to their contents. It goes through at most mostTrees pages: what lies
// behind them is not found.
func (b *Board) Where(ctx context.Context, sums []string) (map[string]string, error) {
	where := map[string]string{}
	for page := 1; page <= mostTrees && len(where) < len(sums); page++ {
		some, more, err := b.git.Tree(ctx, page)
		if err != nil {
			return nil, b.explainPull(err, "see the files there")
		}
		for _, f := range some {
			if where[f.ID] == "" && slices.Contains(sums, f.ID) {
				where[f.ID] = f.Path
			}
		}
		if !more {
			break
		}
	}
	return where, nil
}

// HasBranch says whether there is a branch of this name.
func (b *Board) HasBranch(ctx context.Context, name string) (bool, error) {
	is, err := b.git.HasBranch(ctx, name)
	return is, b.explainPull(err, "see the branches there")
}

// Messages are those of the newest commits of a branch, "" for the main one.
func (b *Board) Messages(ctx context.Context, branch string) ([]string, error) {
	all, err := b.git.Messages(ctx, branch)
	return all, b.explainPull(err, "read the commits there")
}

// PullOf is the newest pull request of a branch of the repository itself, open or not. is says whether there is one.
func (b *Board) PullOf(ctx context.Context, branch string) (p Pull, is bool, err error) {
	return b.newest(ctx, branch, func(p Pull) bool { return p.Branch == branch })
}

// OpenPull is the newest one that is open and whose branch in the repository itself begins so. One from a copy of somebody else is none,
// whatever they call it.
func (b *Board) OpenPull(ctx context.Context, begins string) (p Pull, is bool, err error) {
	return b.newest(ctx, "", func(p Pull) bool { return p.Open && strings.HasPrefix(p.Branch, begins) })
}

func (b *Board) newest(ctx context.Context, branch string, is func(Pull) bool) (Pull, bool, error) {
	for page := 1; page <= forge.MostPages; page++ {
		some, more, err := b.git.Own(ctx, branch, page)
		if err != nil {
			return Pull{}, false, b.explainPull(err, "see the pull requests there")
		}
		if at := slices.IndexFunc(some, is); at >= 0 {
			return pullOf(some[at]), true, nil
		}
		if !more {
			break
		}
	}
	return Pull{}, false, nil
}

// Laid is a file for a pull request, with the message of its commit.
type Laid struct{ Path, Content, Message string }

// Propose lays files into a branch, which it makes when there is none, and opens a pull request for it. A second time it
// changes only what is different, and finds the same pull request.
func (b *Board) Propose(ctx context.Context, branch string, files []Laid, title, text string) (Pull, error) {
	if err := b.git.Branch(ctx, branch); err != nil {
		return Pull{}, b.explainPull(err, "make a branch there")
	}
	for _, f := range files {
		was, id, is, err := b.git.Text(ctx, f.Path, branch)
		if err == nil && (!is || string(was) != f.Content) {
			_, err = b.git.Write(ctx, forge.File{Path: f.Path, ID: id, Branch: branch}, []byte(f.Content), f.Message)
		}
		if err != nil {
			return Pull{}, b.explainPull(err, "write files there")
		}
	}
	from, err := b.fork(ctx)
	if err != nil {
		return Pull{}, b.explainPull(err, "open a pull request there")
	}
	if !from.Own {
		return Pull{}, Refusal{Status: http.StatusForbidden, Words: "The connected account may not make a branch in this repository."}
	}
	return b.Offer(ctx, from, branch, title, text)
}
