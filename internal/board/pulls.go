package board

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/forge"
)

// Free is the label of a ticket that somebody else may take: a member of the project, with
// agents of their own.
const Free = "free-to-take"

var free = Column{Label: Free, color: "7a5cff"}

type (
	Pull = forge.Pull
	Fork = forge.Fork
)

// pullOf is one as the page may have it.
func pullOf(said forge.Pull) Pull {
	said.URL = link(said.URL)
	return said
}

// Free says that others may take the issue, or that they may not any more.
func (b *Board) Free(ctx context.Context, number int, is bool) error {
	change := b.git.Unlabel
	if is {
		change = b.git.Label
	}
	return b.explain(ctx, change(ctx, number, Label{Name: free.Label, Color: free.color}), number, true)
}

// Fork is where the connected account can push its work, made when there is none.
func (b *Board) Fork(ctx context.Context) (Fork, error) {
	f, err := b.fork(ctx)
	return f, b.explainPull(err, "make a copy (fork) of this repository")
}

func (b *Board) fork(ctx context.Context) (Fork, error) {
	f, err := b.git.Fork(ctx)
	f.Repo = link(f.Repo)
	return f, err
}

// Offer opens a pull request with a branch of the fork. A second time it returns the same one.
func (b *Board) Offer(ctx context.Context, from Fork, branch, title, text string) (Pull, error) {
	said, err := b.git.Offer(ctx, from, branch, title, text)
	p := pullOf(said)
	if s := status(err); slices.Contains([]int{http.StatusUnprocessableEntity, http.StatusBadRequest, http.StatusNotFound}, s) {
		fmt.Fprintf(os.Stderr, "board: %s: %v\n", b.at.api, err)
		return p, Refusal{Status: http.StatusUnprocessableEntity, Words: fmt.Sprintf("%s did not open a pull request for the branch “%s”. Is it pushed to %s, and does it have a commit that the project has not?", b.at.name, branch, from.Repo)}
	}
	return p, b.explainPull(err, "open a pull request there")
}

// Pull reads a pull request.
func (b *Board) Pull(ctx context.Context, number int) (Pull, error) {
	said, err := b.git.Pull(ctx, number)
	p := pullOf(said)
	if status(err) == http.StatusNotFound {
		return p, Refusal{Status: http.StatusNotFound, Words: fmt.Sprintf("There is no pull request #%d in this repository.", number)}
	}
	return p, b.explainPull(err, "see the pull requests there")
}

// Merge takes the work of a pull request over, as it was at this commit. A pull request that
// has another one by now is refused, and at the built-in Git server one that is not good.
func (b *Board) Merge(ctx context.Context, number int, commit string) error {
	at := b
	if no := b.noJudge(); no != "" {
		return Refusal{Status: http.StatusUnprocessableEntity, Words: no}
	} else if judge := b.judge(); judge != nil {
		if err := judge.good(ctx, number, commit); err != nil {
			return err
		}
		at = judge
	}
	err := at.git.Merge(ctx, number, commit)
	for n := 0; n < 15 && notYet(err); n++ { // after that it has looked, and it can say the same of a clash
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
			err = at.git.Merge(ctx, number, commit)
		}
	}
	switch status(err) {
	case http.StatusConflict, http.StatusMethodNotAllowed, http.StatusUnprocessableEntity, http.StatusNotAcceptable:
		if is, no := b.git.Pull(ctx, number); no == nil && is.Clash && is.Open && is.Commit == commit {
			return Refusal{Status: http.StatusConflict, Words: clash(is)}
		}
	}
	switch status(err) {
	case http.StatusConflict:
		return Refusal{Status: http.StatusConflict, Words: fmt.Sprintf("Pull request #%d has other commits by now, or it does not fit to the newest state of the project. Look at it again.", number)}
	case http.StatusMethodNotAllowed, http.StatusUnprocessableEntity, http.StatusNotAcceptable:
		fmt.Fprintf(os.Stderr, "board: %s: %v\n", b.at.api, err)
		return Refusal{Status: http.StatusConflict, Words: fmt.Sprintf("%s does not merge pull request #%d now: it does not fit to the newest state of the project, or a check or a review is still missing.", b.at.name, number)}
	}
	return b.explainPull(err, "merge there")
}

// clash is what whoever wants to merge reads when both sides have changed the same lines.
func clash(p Pull) string {
	return fmt.Sprintf("Pull request #%d cannot go in as it is: it and “%s” have changed the same lines. Asking again changes nothing. Whoever built it brings the newest state in and keeps what both wanted: on the branch “%s” git fetch, git merge %s, solve it, run the tests, commit and push to the same branch. Then it can be merged.",
		p.Number, p.Into, p.Branch, forge.InShell("origin/"+p.Into))
}

// notYet says whether the server is still looking at what was pushed just now. Not each of them says so.
func notYet(err error) bool {
	var said *forge.HTTPError
	return errors.As(err, &said) && said.Status == http.StatusMethodNotAllowed && strings.Contains(strings.ToLower(said.Said), "try again later")
}

// Remark writes a comment at a pull request.
func (b *Board) Remark(ctx context.Context, number int, text string) error {
	return b.explainPull(b.git.Remark(ctx, number, text), "write there")
}

func (b *Board) explainPull(err error, do string) error {
	var refusal Refusal
	if err == nil || errors.As(err, &refusal) {
		return err
	}
	fmt.Fprintf(os.Stderr, "board: %s: %v\n", b.at.api, err)
	said := status(err)
	if said != http.StatusForbidden && said != http.StatusNotFound && (len(b.at.keys) > 0 || b.at.lacks != "") {
		return b.at.words(err, said, true)
	}
	if len(b.at.keys) == 0 {
		return Refusal{Status: http.StatusUnprocessableEntity, Words: cmp.Or(b.at.lacks, "For that, connect your account at "+b.at.name+" "+whereAccounts+".")}
	}
	account := "The connected account at " + b.at.name
	if name := b.at.keys[0].account; name != "" {
		account += " (" + name + ")"
	}
	return Refusal{Status: http.StatusUnprocessableEntity, Words: fmt.Sprintf("%s may not %s. Connect one that may, with a token for repositories and pull requests, %s.", account, do, whereAccounts)}
}
