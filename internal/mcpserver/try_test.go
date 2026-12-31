package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/delivery"
)

// fakeTries is a row of boxes that nobody has to wait for.
type fakeTries struct {
	asked  []delivery.Order
	all    map[string]delivery.Try // by agent and ID
	output string
	patch  string
	waited time.Duration
	ended  []string
}

func (f *fakeTries) Try(_ context.Context, o delivery.Order) (delivery.Try, error) {
	if o.Folder == "/etc" {
		return delivery.Try{}, errors.New("Work in the folder of your project, and not in /etc.")
	}
	f.asked = append(f.asked, o)
	one := delivery.Try{ID: fmt.Sprintf("t%d", len(f.asked)), Agent: o.Agent, Repo: o.Repo, Ticket: o.Ticket, Command: o.Command, State: delivery.Waits, Left: []string{".env"}}
	if f.all == nil {
		f.all = map[string]delivery.Try{}
	}
	f.all[o.Agent+one.ID] = one
	return one, nil
}

func (f *fakeTries) Tried(_ context.Context, agent, id string, wait time.Duration) (delivery.Try, error) {
	f.waited = wait
	one, is := f.all[agent+id]
	if !is {
		return one, fmt.Errorf("You have no try %q.", id)
	}
	return one, nil
}

func (f *fakeTries) TriesOf(agent string) (all []delivery.Try) {
	for _, one := range f.all {
		if one.Agent == agent {
			all = append(all, one)
		}
	}
	return all
}

func (f *fakeTries) Stop(agent, id string) (delivery.Try, error) {
	one, err := f.Tried(context.Background(), agent, id, 0)
	if err == nil {
		f.ended = append(f.ended, id)
	}
	return one, err
}

func (f *fakeTries) Output(agent, id string) (string, error) {
	_, err := f.Tried(context.Background(), agent, id, 0)
	return f.output, err
}

func (f *fakeTries) Patch(agent, id string) (string, error) {
	_, err := f.Tried(context.Background(), agent, id, 0)
	return f.patch, err
}

// An agent has a command run, goes on, and looks at it. What it is told never says more than what is known.
func TestAnAgentHasACommandRun(t *testing.T) {
	h := boardtest.New(t, "github")
	rt := newRuntime(t)
	connect(t, rt, h, h.Token)
	s, boxes := New(rt), &fakeTries{}
	base, dir := serve(t, s), inRepo(t, h.Repo()+".git")
	ben, eva := at(t, rt, base, "ben", "worker", dir), at(t, rt, base, "eva", "worker", dir)

	fails(t, ben, "try", map[string]any{"command": "go test ./..."}, "no boxes", "Run the command yourself")
	s.Tries = boxes

	var is triesAnswer
	ok(t, ben, "try", map[string]any{"command": "go test ./...", "folder": "web", "fresh": true}, &is)
	if is.Try != "t1" || is.State != delivery.Waits || is.ExitCode != nil || len(is.Left) != 1 || !strings.Contains(is.Is, "You are told when it is over") {
		t.Errorf("the answer is %+v", is)
	}
	if o := boxes.asked[0]; o.Agent != "ben" || o.Repo != h.Repo() || o.Command != "go test ./..." || o.Folder != "web" || !o.Fresh || boxes.waited != 0 {
		t.Errorf("it was ordered as %+v, and waited %s", o, boxes.waited)
	}
	fails(t, ben, "try", map[string]any{"command": "ls", "folder": "/etc"}, "Work in the folder of your project")
	fails(t, ben, "try", map[string]any{"command": "ls", "try": "t1"}, "either command")

	// Nobody has more than 50 seconds of a call.
	ok(t, ben, "try", map[string]any{"command": "ls", "wait": 4000}, nil)
	if boxes.waited != 50*time.Second {
		t.Errorf("the call waited %s", boxes.waited)
	}

	// Only a command that ended by itself has an exit code.
	began, over, zero := time.Now().Add(-4*time.Minute), time.Now(), 0
	for state, one := range map[string]delivery.Try{
		delivery.Ended:   {Code: &zero, Over: &over, Last: []string{"ok"}},
		delivery.AtLimit: {Limit: "time", Words: "It was ended after 20 minutes.", Over: &over},
		delivery.NotRun:  {Words: "It did not run.", Over: &over},
		delivery.Unknown: {Words: "Nobody knows how it ended.", Over: &over},
		delivery.Runs:    {Step: "command"},
	} {
		one.ID, one.Agent, one.State, one.Command, one.Began = "t1", "ben", state, "go test ./...", &began
		boxes.all["bent1"] = one
		var got triesAnswer
		text := ok(t, ben, "try", map[string]any{"try": "t1"}, &got)
		if got.State != state || (got.ExitCode != nil) != (state == delivery.Ended) || strings.Contains(text, "exit_code") != (state == delivery.Ended) {
			t.Errorf("%s: %s", state, text)
		}
		if state == delivery.Runs && !strings.Contains(got.Is, "4m") {
			t.Errorf("nobody hears for how long it runs: %s", got.Is)
		}
	}

	// What it wrote, from a line on or the end of it, and what it changed.
	var lines []string
	for i := range 500 {
		lines = append(lines, fmt.Sprintf("line %d", i+1))
	}
	boxes.output = strings.Join(lines, "\n") + "\n"
	var part struct {
		Lines, Output string
		Next          int
	}
	ok(t, ben, "try", map[string]any{"try": "t1", "show": "output"}, &part)
	if part.Lines != "401 to 500 of 500" || part.Next != 0 || !strings.HasSuffix(part.Output, "line 500\n") {
		t.Errorf("the end of it is %s, next %d", part.Lines, part.Next)
	}
	ok(t, ben, "try", map[string]any{"try": "t1", "show": "output", "from": 1}, &part)
	if part.Lines != "1 to 200 of 500" || part.Next != 201 || !strings.HasPrefix(part.Output, "line 1\nline 2\n") {
		t.Errorf("the beginning of it is %s, next %d", part.Lines, part.Next)
	}
	boxes.output = strings.Repeat("x", 5<<20)
	if text := ok(t, ben, "try", map[string]any{"try": "t1", "show": "output"}, nil); len(text) > 3000 {
		t.Errorf("one line of 5 MB comes back as %d bytes", len(text))
	}
	if text := ok(t, ben, "try", map[string]any{"try": "t1", "show": "patch"}, nil); !strings.Contains(text, "no difference") {
		t.Error(text)
	}
	boxes.patch = "diff --git a/x b/x\n"
	if text := ok(t, ben, "try", map[string]any{"try": "t1", "show": "patch"}, nil); !strings.Contains(text, "diff --git a/x b/x") {
		t.Error(text)
	}

	// It is nobody else's.
	for _, args := range []map[string]any{{"try": "t1"}, {"try": "t1", "show": "output"}, {"try": "t1", "show": "patch"}, {"try": "t1", "stop": true}} {
		fails(t, eva, "try", args, "You have no try")
	}
	if text := ok(t, eva, "try", map[string]any{}, nil); strings.Contains(text, "t1") {
		t.Errorf("another agent sees %s", text)
	}
	if text := ok(t, ben, "try", map[string]any{}, nil); !strings.Contains(text, `"t1"`) || !strings.Contains(text, `"t2"`) {
		t.Errorf("its own are %s", text)
	}
	ok(t, ben, "try", map[string]any{"try": "t2", "stop": true}, nil)
	if len(boxes.ended) != 1 || boxes.ended[0] != "t2" {
		t.Errorf("stopped were %v", boxes.ended)
	}
}

// An agent whose folder belongs to no repository at a Git server has no box, and hears what to do.
func TestWithoutARepositoryThereIsNoBox(t *testing.T) {
	rt := newRuntime(t)
	s := New(rt)
	s.Tries = &fakeTries{}
	ben := at(t, rt, serve(t, s), "ben", "worker", t.TempDir())
	fails(t, ben, "try", map[string]any{"command": "ls"}, "Run the command yourself")
}
