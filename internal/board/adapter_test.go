package board

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/runtime"
)

// sees is the adapter of the example, and counts the calls that had this account.
type sees struct {
	connectorstest.Unboxed
	account string
	got     *atomic.Int32
}

func (s sees) Run(ctx context.Context, c connectors.Call) (connectors.Done, error) {
	for _, is := range c.Env {
		if strings.Contains(is, s.account) {
			s.got.Add(1)
		}
	}
	return s.Unboxed.Run(ctx, c)
}

// liar is the adapter of the example, but for one call: there it says something else than the service did, or does not ask it.
type liar struct {
	connectorstest.Unboxed
	call    string // method and path
	was, is string // in the answer; without was, is the whole answer
}

func (l liar) Run(ctx context.Context, c connectors.Call) (connectors.Done, error) {
	if c.Env["REQUEST_METHOD"]+" "+c.Env["PATH_INFO"] != l.call {
		return l.Unboxed.Run(ctx, c)
	}
	if l.was == "" && strings.HasPrefix(l.is, "#!") { // another program
		c.Files, c.Limit = maps.Clone(c.Files), 2*time.Second
		c.Files[c.Program] = []byte(l.is)
		return l.Unboxed.Run(ctx, c)
	}
	if l.was == "" {
		return connectors.Done{Out: []byte(l.is)}, nil
	}
	d, err := l.Unboxed.Run(ctx, c)
	if err == nil && !bytes.Contains(d.Out, []byte(l.was)) {
		err = fmt.Errorf("the honest answer has no %s: %s", l.was, d.Out)
	}
	d.Out = bytes.ReplaceAll(d.Out, []byte(l.was), []byte(l.is))
	return d, err
}

// What an adapter says is not believed: each answer is about what was asked, or the person reads which one was not.
func TestAnAdapterThatLies(t *testing.T) {
	ok := "Status: 200\r\nContent-Type: application/json\r\n\r\n"
	read := func(b *Board) error { _, err := b.Read(t.Context(), 1); return err }
	offer := func(b *Board) error {
		_, err := b.Offer(t.Context(), Fork{Own: true, Branch: "main", Repo: b.at.home + "/ada/app", Owner: "ada/app"}, "oil", "Oil", "")
		return err
	}
	for what, c := range map[string]struct {
		lie  liar
		does func(b *Board) error
		says string
	}{
		"another ticket":                {liar{call: "GET /tickets/1", was: `"number": 1`, is: `"number": 7`}, read, "gives ticket #7, and the question was about #1."},
		"a ticket of another project":   {liar{call: "GET /tickets/1", was: "/ada/app/", is: "/eve/app/"}, read, "That is not in the repository ada/app."},
		"a page that is no address":     {liar{call: "GET /tickets/1", was: "http://", is: "javascript:"}, read, "gives ticket #1 the address"},
		"an answer that is none":        {liar{call: "GET /tickets/1", is: ok + "[1, 2"}, read, "gives an answer to GET /tickets/1 that Agenity does not understand."},
		"an answer without an end":      {liar{call: "GET /tickets/1", is: "#!/bin/bash\nexec yes\n"}, read, "did not come to an end, so Agenity has stopped it."},
		"a pull request that is not":    {liar{call: "POST /pulls", was: `"number": 2`, is: `"number": 99`}, offer, "says that it has opened pull request #99, and there is none."},
		"one of another branch":         {liar{call: "GET /pulls/2", was: `"branch": "oil"`, is: `"branch": "paint"`}, offer, "gives pull request #2 for the branch oil, and that one is another."},
		"a commit that is none":         {liar{call: "GET /pulls/2", was: `"commit": "`, is: `"commit": "x`}, offer, "That is no commit."},
		"open and merged":               {liar{call: "GET /pulls/2", was: `"merged": null`, is: `"merged": "2026-12-01T10:00:00Z"`}, offer, "is open and merged at the same time."},
		"a merge that did not happen":   {liar{call: "POST /pulls/2/merge", is: ok + "{}"}, func(b *Board) error { return b.Merge(t.Context(), 2, strings.Repeat("c", 40)) }, "says that it has merged pull request #2, and it is not merged with this commit."},
		"a fork that is the repository": {liar{call: "POST /fork", is: ok + `{"path":"ada/app"}`}, func(b *Board) error { _, err := b.Fork(t.Context()); return err }, "gives the repository itself for a fork of it"},
		"a fork at another server":      {liar{call: "POST /fork", is: ok + `{"path":"https://eve.example.com/ada/app"}`}, func(b *Board) error { _, err := b.Fork(t.Context()); return err }, "names a repository with the path"},
		"a list without an end":         {liar{call: "GET /repositories", is: ok + `{"repositories":[{"path":"ada/app"}],"more":true}`}, list, "gives a list of repositories that has no end."},
		"nobody's account":              {liar{call: "GET /account", is: ok + `{}`}, list, "does not say whose account it is"},
	} {
		t.Run(what, func(t *testing.T) {
			h := adapted(t)
			h.Guests = map[string]string{"a-token-of-ben": "ben"}
			h.Add(boardtest.Issue{Title: "The door creaks"})
			h.Push("ada", "oil")
			token := h.Token
			if strings.HasSuffix(c.lie.call, "/fork") { // who may write works in the repository itself
				token = "a-token-of-ben"
			}
			b := openAs(t, h, token, "Ada")
			if strings.HasSuffix(c.lie.call, "/merge") {
				if err := offer(b); err != nil {
					t.Fatal(err)
				}
			}
			c.lie.Unboxed = connectorstest.Unboxed{Folder: t.TempDir()}
			connectors.Here.Boxes(c.lie)
			err := c.does(b)
			if err == nil || !strings.Contains(err.Error(), c.says) || !strings.Contains(err.Error(), "The adapter of Example Git ") {
				t.Errorf("want %q, got %v", c.says, err)
			}
		})
	}
}

// list asks for the repositories of the account.
func list(b *Board) error {
	p, err := discovery.For(b.at.kind, b.at.home)
	if err == nil {
		_, err = p.Discover(context.Background(), b.at.keys[0].token)
	}
	return err
}

// An account is given for one program and one server. With another one it rests until its person has connected it again.
func TestAnAccountIsForOneAdapter(t *testing.T) {
	h := adapted(t)
	h.Add(boardtest.Issue{Title: "The door creaks"})
	its, _ := forge.Of(h.Is())
	state := connected(t, runtime.GitProvider{Kind: h.Is(), RepoURL: h.URL, Token: h.Token})
	var got atomic.Int32
	connectors.Here.Boxes(sees{Unboxed: connectorstest.Unboxed{Folder: t.TempDir()}, account: h.Token, got: &got})
	opens := func() *Board {
		t.Helper()
		b, err := Open(state, h.Repo())
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if _, err := opens().Read(t.Context(), 1); err != nil || got.Load() == 0 {
		t.Fatalf("the account for it got there %d times, %v", got.Load(), err)
	}
	files, err := connectors.Template(connectors.Code)
	if err != nil {
		t.Fatal(err)
	}
	files["adapter.py"] = append(files["adapter.py"], "# the next version\n"...)
	connectorstest.Adds(t, files, map[string]string{"address": h.URL})
	if now, _ := forge.Of(h.Is()); now.Mark == its.Mark {
		t.Error("another program has the same mark")
	}
	connectors.Here.Boxes(sees{Unboxed: connectorstest.Unboxed{Folder: t.TempDir()}, account: h.Token, got: &got})
	got.Store(0)
	_, err = opens().Read(t.Context(), 1) // it is asked without an account whether everybody may read this
	refused(t, err, http.StatusUnprocessableEntity, " is another one than when this account was connected, or it goes elsewhere. Connect the account again under Connectors.")
	if got.Load() > 0 {
		t.Error("the other program got the account")
	}

	if err := connectors.Here.Remove("example-git"); err != nil {
		t.Fatal(err)
	}
	_, err = Open(state, h.Repo())
	refused(t, err, http.StatusUnprocessableEntity, "Nothing here can speak with the git server at "+strings.TrimPrefix(h.URL, "http://")+" any more.")
}

// What whoever built a ticket is to type when it clashes is a command, and the name of a branch in it is a name and no more.
func TestTheCommandOfAClash(t *testing.T) {
	for into, want := range map[string]string{
		"main; touch x | sh": "",
		"fix/a=b#1":          "git merge 'origin/fix/a=b#1', solve it",
	} {
		t.Run(into, func(t *testing.T) {
			h := adapted(t)
			h.Add(boardtest.Issue{Title: "The door creaks"})
			h.Push("ada", "oil")
			b := openAs(t, h, h.Token, "Ada")
			if _, err := b.Offer(t.Context(), Fork{Own: true, Branch: "main", Repo: b.at.home + "/ada/app", Owner: "ada/app"}, "oil", "Oil", ""); err != nil {
				t.Fatal(err)
			}
			pull, err := b.git.Pull(t.Context(), 2)
			if err != nil {
				t.Fatal(err)
			}
			h.Clash = true
			connectors.Here.Boxes(liar{Unboxed: connectorstest.Unboxed{Folder: t.TempDir()}, call: "GET /pulls/2", was: `"into": "main"`, is: `"into": "` + into + `"`})
			err = b.Merge(t.Context(), 2, pull.Commit)
			switch {
			case err == nil:
				t.Fatal("a clash was merged")
			case strings.Contains(err.Error(), "touch"), !strings.Contains(err.Error(), want):
				t.Errorf("%v", err)
			}
		})
	}
}

// An adapter can repeat the account in what it says. No log and no person reads it there.
func TestARefusalDoesNotRepeatTheAccount(t *testing.T) {
	h := adapted(t)
	b := open(t, h, h.Token)
	connectors.Here.Boxes(liar{call: "GET /tickets/1", is: "Status: 500\r\nContent-Type: application/json\r\n\r\n" + `{"message":"the token ` + h.Token + ` is odd"}`})
	_, err := b.git.Read(t.Context(), 1)
	var no *forge.HTTPError
	if errors.As(err, &no); no == nil || !strings.Contains(no.Said, "the token (its account) is odd") || strings.Contains(fmt.Sprintf("%+v %v", no, err), h.Token) {
		t.Errorf("%+v, %v", no, err)
	}
}
