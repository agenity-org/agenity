package runtime

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/line"
)

// asksAsAgenity runs a call over Agenity in a container that no agent has, as Agenity itself asks there.
func (a *afar) asksAsAgenity(id, call string) string {
	a.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var out bytes.Buffer
	if err := a.host.Load().Run(ctx, id, line.Command{Argv: []string{"sh", "-c", "exec 2>&1\n" + call}, Env: []string{"HOME=" + farHome}, Dir: farHome}, nil, &out); err != nil {
		out.WriteString(" " + err.Error())
	}
	return out.String()
}

// A program that signs in itself has the maker of its sign-in, whatever somebody writes for its model.
func TestTheTextOfAModelNamesNoMaker(t *testing.T) {
	tries := func(t *testing.T, a *afar, run *farRun) {
		t.Helper()
		its, another := aHostOf(t, "claude-code"), aHostOf(t, "codex")
		if out := a.in(run, asksOver(another, "")); strings.TrimSpace(out) != "403" {
			t.Errorf("the host %s of another maker: %q", another, out)
		}
		if out := a.in(run, asksOver(its, "")); out != "this is "+its+" 200" {
			t.Errorf("its own maker says %q", out)
		}
	}
	for _, model := range []string{"chatgpt/peak", "anthropic/peak", "claude/peak", "peak"} {
		t.Run("at its start "+model, func(t *testing.T) {
			a := newAfar(t)
			r := a.daemon()
			a.reachesMakers(r)
			run, _ := a.begin(r, SpawnSpec{ByPerson: true, StatSheet: AgentStatSheet{ModelTier: model}})
			if tried := mustRead(t, filepath.Join(a.bin, "tried")); !strings.Contains(tried, aHostOf(t, "claude-code")) {
				t.Errorf("its start tried %q", tried)
			}
			tries(t, a, run)
		})
	}
	t.Run("by its sheet while it runs", func(t *testing.T) {
		a := newAfar(t)
		r := a.daemon()
		a.reachesMakers(r)
		run, _ := a.begin(r, SpawnSpec{})
		if err := r.UpdateStatSheet("ada", AgentStatSheet{ModelTier: "chatgpt/peak"}); err != nil {
			t.Fatal(err)
		}
		tries(t, a, run)
	})
}

// A container into which an agent is to move gets the hosts of the maker of its sign-in, because Agenity asks there who is
// signed in. It gets nothing else of Agenity before the agent is there.
func TestTheQuestionBeforeAMoveReachesTheMaker(t *testing.T) {
	m := newMovers(t)
	makers := m.reachesMakers(m.r)
	its, another := aHostOf(t, "claude-code"), aHostOf(t, "codex")
	m.works("ada", m.clones("ada"))
	m.says("ada", "remember pear", "noted")
	m.signsIn(m.r, "work", "max")
	mute := filepath.Join(m.bin, "mute") // the program says nothing, so the container waits
	write(t, mute, "")
	m.looks("it was asked", func() bool { b, _ := os.ReadFile(mute); return len(b) >= 1 })
	m.r.mu.Lock()
	var run *farRun
	for _, one := range m.r.far.ready {
		run = one
	}
	m.r.mu.Unlock()
	if run == nil {
		t.Fatal("no container is ready")
	}
	if out := m.asksAsAgenity(run.ID, asksOver(its, "")); out != "this is "+its+" 200" {
		t.Errorf("its maker says %q", out)
	}
	if out := m.asksAsAgenity(run.ID, asksOver(another, "")); !strings.HasPrefix(strings.TrimSpace(out), "403") {
		t.Errorf("%s: %q", another, out)
	}
	for _, at := range []string{"/which", "/start", "/luggage", "/begins", "/sign-in", "/conversation", "/mcp", "/model/v1/models", TalkPath, KitsPath, BrowsersPath} {
		for _, method := range []string{"GET", "POST"} {
			if out := m.asksAsAgenity(run.ID, "curl -s -X "+method+" -o /dev/null -w '%{http_code}' "+farAddress+at); out != "403" {
				t.Errorf("%s %s: %q", method, at, out)
			}
		}
	}
	if _, lines := makers.did(); !strings.Contains(lines, `"agent":"ada","host":"`+its+`","verdict":"admitted"`) {
		t.Errorf("the lines are\n%s", lines)
	}
}

// Where the network is closed, a program that has to ask its maker who is signed in answers before a move too.
func TestAProgramThatAsksItsMakerMoves(t *testing.T) {
	m := newMovers(t)
	m.reachesMakers(m.r)
	its := aHostOf(t, "claude-code")
	m.works("ada", m.clones("ada"))
	m.says("ada", "remember pear", "noted")
	m.signsIn(m.r, "work", "max")
	unheard := filepath.Join(m.bin, "unheard")
	asks := `if [ "$1 $2" = "auth status" ] && [ -n "$HTTPS_PROXY" ]; then
	curl -skf -o /dev/null https://` + its + `/ || { echo no >> ` + unheard + `; exit 1; }
fi
`
	m.program("claude", strings.Replace(mustRead(t, filepath.Join(m.bin, "claude")), "#!/bin/sh\n", "#!/bin/sh\n"+asks, 1))
	m.looks("it has moved", m.settled("ada", "kubernetes"))
	if b, _ := os.ReadFile(unheard); len(b) > 0 {
		t.Errorf("its program asked its maker %d times and was refused", strings.Count(string(b), "no"))
	}
}

// Whoever is taken out or blocked loses the open windows of their sign-ins at once, and with them the way to the maker. Those
// of somebody else stay.
func TestTheWindowOfSomebodyWhoIsGone(t *testing.T) {
	for how, leaves := range map[string]func(*Runtime){
		"taken out": func(r *Runtime) { r.PersonLeft("p-lee") },
		"blocked":   func(r *Runtime) { r.PersonPauses("p-lee") },
	} {
		t.Run(how, func(t *testing.T) {
			a := newAfar(t)
			r := a.daemon()
			a.hasFoldersOfItsOwn(r)
			a.reachesMakers(r)
			people := &ownersAre{theyAre: theyAre{"": "Ada", "p-lee": "Lee", "p-kim": "Kim"}, owns: map[string]string{}}
			r.KnowPeople(people)
			there, err := r.StartLoginThere("p-lee", firstAccountOf(codexSigns, "p-lee"))
			if err != nil {
				t.Fatal(err)
			}
			a.shows(there.Session, "one-time code")
			here := func(person string) *ClaudeLogin { // for a new account of this installation
				t.Helper()
				l, err := r.StartLogin(codexSigns.kind, "")
				if err != nil {
					t.Fatal(err)
				}
				people.mu.Lock()
				people.owns[l.Account] = person
				people.mu.Unlock()
				return l
			}
			lees, kims := here("p-lee"), here("p-kim")

			people.leaves("p-lee")
			leaves(r)
			for what, l := range map[string]*ClaudeLogin{"in the cluster": there, "here": lees} {
				if over, signedIn := l.Over(); !over || signedIn {
					t.Errorf("the window %s is over: %v, somebody signed in: %v", what, over, signedIn)
				}
			}
			if over, _ := kims.Over(); over {
				t.Error("the window of somebody else is over")
			}
			r.mu.Lock()
			left := len(r.far.signs)
			r.mu.Unlock()
			if left != 0 {
				t.Error("its container has the way to the maker")
			}
			if l, err := r.StartLoginThere("p-lee", there.Account); err == nil { // asked for before, and the cluster took its time
				over, _ := l.Over()
				t.Errorf("they get another one, which is over: %v", over)
			}
			r.EndClaudeLogins()
		})
	}
}

// heldConn is a connection to a maker that says nothing.
type heldConn struct {
	net.Conn
	closed *atomic.Int32
}

func (c heldConn) Close() error { c.closed.Add(1); return c.Conn.Close() }

// What is open over the line of a container ends with an agent that is stopped and with a window that ends, and not at the
// next look.
func TestWhatIsOpenEndsWithItsContainer(t *testing.T) {
	for _, window := range []bool{false, true} {
		a := newAfar(t)
		r := a.daemon()
		a.hasFoldersOfItsOwn(r)
		a.reachesMakers(r)
		var opened, closed atomic.Int32
		r.Makers.Directly = func(context.Context, string, string) (net.Conn, error) {
			here, there := net.Pipe()
			go func() { _, _ = there.Read(make([]byte, 1<<16)) }()
			opened.Add(1)
			return heldConn{here, &closed}, nil
		}
		its, id, ends := aHostOf(t, "codex"), "", func() {}
		if window {
			l, err := r.StartLoginThere("", firstAccountOf(codexSigns, ""))
			if err != nil {
				t.Fatal(err)
			}
			a.shows(l.Session, "one-time code")
			r.mu.Lock()
			for one := range r.far.signs {
				id = one
			}
			r.mu.Unlock()
			ends = l.End
		} else {
			info, s := a.inTheCluster(r, "ada", "")
			a.types(s, "ann@example.org")
			a.shows(s, "I am ada")
			id, ends = r.farOf(info.ID).ID, func() { _ = r.Stop("ada") }
		}
		asked := make(chan struct{})
		go func() { defer close(asked); a.asksAsAgenity(id, asksOver(its, "")) }()
		until(t, "it is open", func() bool { return opened.Load() == 1 })
		ends()
		began := time.Now()
		until(t, "it is closed", func() bool { return closed.Load() > 0 })
		if took := time.Since(began); took > 3*time.Second {
			t.Errorf("window %v: that took %s", window, took)
		}
		<-asked
		if out := a.asksAsAgenity(id, asksOver(its, "")); opened.Load() != 1 {
			t.Errorf("window %v: after its end it gets another one: %q", window, out)
		}
	}
}
