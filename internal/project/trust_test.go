package project

import (
	"context"
	"crypto/sha1"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
)

// handsIn is Ben with ticket 1 and a pull request for it, at which the lead has looked.
func handsIn(t *testing.T, commits int) (git *boardtest.Host, ada *home, pull int, commit string) {
	t.Helper()
	_, git, ada, id := project(t)
	ben := newHome(t, "", "token-ben", git)
	joins(t, ada, id, ben, "ben", true)
	ada.free(1)
	must[Taken](t)(ben.now.Take(ctx, boss, "", 1))
	until(t, "Ben sees that he has it", func() bool { return len(ben.only().Work) == 1 })
	for range commits {
		commit = git.Push("ben", "ticket-1")
	}
	pull = must[board.Pull](t)(ben.now.HandIn(ctx, boss, "", 1, "", "Look at it.")).Number
	ada.hears(commit)
	return git, ada, pull, commit
}

func TestOnlyTheWholeCommitIsAccepted(t *testing.T) {
	// The first seven characters of two commits can be the same.
	seen, one, two := map[string]int{}, 0, 0
	for n := 1; two == 0; n++ {
		short := fmt.Sprintf("%x", sha1.Sum(fmt.Append(nil, "ben", "ticket-1", n)))[:7]
		if seen[short] > 0 {
			one, two = seen[short], n
		}
		seen[short] = n
	}
	git, ada, pull, commit := handsIn(t, one)
	refuses(t, ada.now.Accept(ctx, boss, "shop", 1, commit[:7], "main", ""), "the whole commit")
	refuses(t, ada.now.Accept(ctx, boss, "shop", 1, commit[:39], "main", ""), "the whole commit")
	refuses(t, ada.now.Accept(ctx, boss, "shop", 1, "", "main", ""), "the whole commit")
	other := ""
	for range two - one {
		other = git.Push("ben", "ticket-1")
	}
	if other[:7] != commit[:7] || other == commit {
		t.Fatalf("%s and %s: the stand-in for a Git server names its commits in another way now", commit, other)
	}
	refuses(t, ada.now.Accept(ctx, boss, "shop", 1, commit[:7], "main", ""), "the whole commit")
	refuses(t, ada.now.Accept(ctx, boss, "shop", 1, commit, "main", ""), "ends with commit "+other)
	if p := git.SeePull(pull); p.Merged != "" {
		t.Errorf("it is merged: %+v", p)
	}
	ok(t, ada.now.Accept(ctx, boss, "shop", 1, strings.ToUpper(other), "main", ""))
	if p := git.SeePull(pull); p.Merged != other {
		t.Errorf("it is not merged: %+v", p)
	}
}

func TestTheWorkGoesIntoTheBranchThatTheLeadWasTold(t *testing.T) {
	git, ada, pull, commit := handsIn(t, 1)
	refuses(t, ada.now.Accept(ctx, boss, "shop", 1, commit, " ", ""), "the branch that the work goes into")
	git.SetInto(pull, "release")
	refuses(t, ada.now.Accept(ctx, boss, "shop", 1, commit, "main", ""), "goes into the branch “release” by now, not into “main”")
	if p := git.SeePull(pull); p.Merged != "" {
		t.Errorf("it is merged into %s", p.Into)
	}
	git.SetInto(pull, "main")
	ok(t, ada.now.Accept(ctx, boss, "shop", 1, commit, "main", ""))
	if p := git.SeePull(pull); p.Merged != commit || p.Into != "main" {
		t.Errorf("after all: %+v", p)
	}
}

func TestTheYesIsForTheProjectThatThePersonSaw(t *testing.T) {
	_, git, ada, id := project(t)
	is := func(name, repo, me string) {
		ada.now.mu.Lock()
		defer ada.now.mu.Unlock()
		l := ada.now.led[id]
		l.Name, l.Repo, l.Me = name, repo, me
	}
	for i, now := range [][3]string{{"other", git.Repo(), "ada"}, {"shop", git.URL + "/ada/other", "ada"}, {"shop", git.Repo(), "eve"}} {
		is("shop", git.Repo(), "ada")
		ben := newHome(t, "", "token-ben", git)
		asks := link(t, ada, id)
		saw := must[Invited](t)(ben.now.Look(ctx, asks))
		is(now[0], now[1], now[2])
		name := fmt.Sprintf("ben%d", i)
		refuses(t, ben.now.Join(ctx, saw.ID, name, "crew", true), fmt.Sprintf("the project “%s” of “%s” with the repository %s.", now[0], now[2], now[1]))
		if in := ben.now.List(); len(in) != 0 {
			t.Errorf("Ben is in %+v", in)
		}
		ben.restart() // it keeps what he sees next
		if again := must[Invited](t)(ben.now.Look(ctx, asks)); again.ID != saw.ID || again.Name != now[0] || again.Repo != now[1] || again.Lead != now[2] {
			t.Errorf("he sees %+v", again)
		}
		ok(t, ben.now.Join(ctx, saw.ID, name, "crew", true))
		if s := ben.only(); s.Name != now[0] || s.Repo != now[1] || s.Lead != now[2] {
			t.Errorf("he is in %+v", s)
		}
	}
}

// What Agenity says because of somebody costs the agent of the lead as much as what they write.
func TestNewsAboutSomebodyHasTheirPace(t *testing.T) {
	_, git, ada, id := project(t)
	eve := comesRaw(t, ada, id, "eve")
	ada.free(1)
	var work Work
	ok(t, request(ctx, eve.client, http.MethodPost, "/tickets/1", nil, &work))
	ada.run(false)
	add := func(news bool) {
		ada.now.mu.Lock()
		defer ada.now.mu.Unlock()
		in := &ada.now.led[id].In
		for range 15 {
			if news {
				in.newsOf("eve", "flood of news")
			} else {
				in.add(Message{From: "eve", Text: "flood of words"})
			}
		}
	}
	add(true)
	add(false)
	ada.run(true)
	ada.hears("flood of words")
	ben := newHome(t, "", "token-ben", git)
	joins(t, ada, id, ben, "ben", true)
	ada.hears("“ben” has joined") // the others and Agenity itself go on
	must[bool](t)(first(ben.now.Send(boss, "ada@shop", "Is all well?")))
	ada.hears("Is all well?")
	if n := ada.times("flood of"); n > 21 {
		t.Errorf("the agent of Ada got %d of them in seconds", n)
	}

	// While no agent runs nothing grows over the limit, by whatever she does.
	ada.run(false)
	var err error
	for n := 0; n < 2*mostWaiting && err == nil; n++ {
		err = eve.say(Message{Text: "One more."})
	}
	refuses(t, err, "wait already for the agent of the lead")
	waiting := func() (int, time.Time) {
		ada.now.mu.Lock()
		defer ada.now.mu.Unlock()
		l := ada.now.led[id]
		return l.In.untold("eve"), l.claim(1).Heard
	}
	_, before := waiting()
	refuses(t, eve.say(Message{Step: &Step{Do: giveBack, Number: 1}}), "wait already for the agent of the lead")
	n, heard := waiting()
	if n > mostWaiting || !heard.After(before) {
		t.Errorf("%d wait, and she was heard at %s and at %s", n, before, heard)
	}
	refuses(t, request(ctx, eve.client, http.MethodPost, "/tickets/2", nil, &work), "wait already for the agent of the lead")
}

func TestSomebodyIsOutAlsoWhenThatCannotBeWrittenDown(t *testing.T) {
	_, _, ada, id := project(t)
	eve := comesRaw(t, ada, id, "eve")
	ok(t, eve.say(Message{Text: "I am here."}))
	who := ada.only().People[1].ID
	ok(t, os.Chmod(ada.o.Dir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(ada.o.Dir, 0o700) })
	if err := os.WriteFile(ada.o.Dir+"/x", nil, 0o600); err == nil {
		t.Skip("this account writes into every folder")
	}
	if err := ada.now.Remove(id, who); err == nil {
		t.Error("it says that all is well")
	}
	near, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var v View
	if err := request(near, eve.client, http.MethodGet, "/project", nil, &v); err == nil {
		t.Errorf("she still reads %+v", v)
	}
	ok(t, os.Chmod(ada.o.Dir, 0o700))
	ok(t, ada.now.Remove(id, who))
	if s := ada.only(); len(s.People) != 1 {
		t.Errorf("%+v", s.People)
	}
}
