package runtime

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/agenity-org/agenity/internal/register"
)

// makersThere is every host of every maker: a server that says which one was called, and the lines about the connections.
type makersThere struct {
	mu     sync.Mutex
	lines  bytes.Buffer
	called []string
}

func (m *makersThere) Write(b []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lines.Write(b)
}

func (m *makersThere) did() (called []string, lines string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.called, m.lines.String()
}

// reachesMakers lets the agents of this daemon ask for the makers of their models, as the tool server does it.
func (a *afar) reachesMakers(r *Runtime) *makersThere {
	a.t.Helper()
	m := &makersThere{}
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		_, _ = w.Write([]byte("this is " + req.Host))
	}))
	a.t.Cleanup(s.Close)
	r.Makers.Log = m
	r.Makers.Directly = func(ctx context.Context, network, address string) (net.Conn, error) {
		m.mu.Lock()
		m.called = append(m.called, address)
		m.mu.Unlock()
		return (&net.Dialer{}).DialContext(ctx, network, s.Listener.Addr().String())
	}
	a.tools = func(w http.ResponseWriter, req *http.Request) {
		shows := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
		by, is := r.AgentWith(shows, "")
		if !is || req.Method != http.MethodConnect {
			http.Error(w, "no", http.StatusProxyAuthRequired)
			return
		}
		r.ToMaker(w, req, by, func() bool { now, is := r.AgentWith(shows, ""); return is && now.ID == by.ID })
	}
	return m
}

// aHostOf is the first host of the maker to which the accounts of a program belong.
func aHostOf(t *testing.T, program string) string {
	t.Helper()
	_, hosts := hostsOf(sourceOn("", program, ""))
	if len(hosts) == 0 {
		t.Fatalf("the maker of %s has no hosts", program)
	}
	return hosts[0]
}

// asksOver is a call of a command in the container over Agenity, which the address of this way names nobody for.
func asksOver(host, more string) string {
	return "curl -sk --max-time 15 -w ' %{http_connect}' " + more + " --proxy " + farAddress + " https://" + host + "/"
}

// An agent in a container of its own has no credential there. Who it is, the line says, and it gets the hosts of its maker.
func TestAnAgentElsewhereReachesItsMaker(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	makers := a.reachesMakers(r)
	run, _ := a.begin(r, SpawnSpec{})
	its, another := aHostOf(t, "claude-code"), aHostOf(t, "codex")
	// What it says about itself counts for nothing, as with its tools.
	if out := a.in(run, asksOver(its, "--proxy-user ada:x")); out != "this is "+its+" 200" {
		t.Errorf("its maker says %q", out)
	}
	for _, host := range []string{another, "third." + its, its + ":80"} {
		if out := a.in(run, asksOver(host, "")); strings.TrimSpace(out) != "403" {
			t.Errorf("%s: %q", host, out)
		}
	}
	called, lines := makers.did()
	if len(called) != 1 || called[0] != its+":443" {
		t.Errorf("called were %q", called)
	}
	for _, want := range []string{`"agent":"ada","host":"` + its + `","verdict":"admitted"`, `"agent":"ada","host":"` + another + `","verdict":"not-its-maker"`} {
		if !strings.Contains(lines, want) {
			t.Errorf("no line %s in\n%s", want, lines)
		}
	}
	if strings.Contains(lines, run.credential) {
		t.Error("its credential is in the log")
	}
}

// The program of an agent goes through Agenity only where the network of its container is closed for its maker, and what it
// runs does not.
func TestOnlyTheProgramGoesThroughAgenity(t *testing.T) {
	for _, open := range []bool{false, true} {
		a := newAfar(t)
		if open {
			write(t, filepath.Join(a.bin, "open"), "")
		}
		run, _ := a.begin(a.daemon(), SpawnSpec{})
		env := "\n" + a.in(run, `cat "$HOME/env-of-the-agent"`)
		for _, want := range []string{"HTTPS_PROXY=" + farAddress, "NO_PROXY=127.0.0.1,localhost", "CLAUDE_ENV_FILE=" + farHome + "/.agenity/commands.sh"} {
			if strings.Contains(env, "\n"+want+"\n") == open {
				t.Errorf("open %v, and %s is there: %v", open, want, !open)
			}
		}
		if strings.Contains(env, "AGENITY_MAKER") {
			t.Error("it has the list of the script")
		}
		_, hosts := hostsOf(sourceOn("", "claude-code", ""))
		tried := strings.ReplaceAll(strings.ReplaceAll(mustRead(t, filepath.Join(a.bin, "tried")), "https://", ""), "/\n", " ")
		if want := strings.Join(hosts, " ") + " "; open && tried != want || !open && tried != hosts[0]+" " {
			t.Errorf("open %v, tried were %s of %s", open, tried, want)
		}
		if !open {
			if left := a.in(run, `export HTTPS_PROXY=x NO_PROXY=y; . "$HOME/.agenity/commands.sh"; env`); strings.Contains(left, "_PROXY") {
				t.Errorf("a command has %s", left)
			}
		}
	}
}

// A maker that the installation puts in the place of one of Agenity, and that says nothing of hosts, keeps those.
func TestTheHostsOfAMakerInPlaceOfAnother(t *testing.T) {
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	register.Changed()
	t.Cleanup(register.Changed)
	maker := sourceOn("", "claude-code", "")
	was, _ := register.Current().Provider(maker)
	for hosts, want := range map[string][]string{"": was.Hosts, "hosts: [api.hill.example]\n": {"api.hill.example"}} {
		write(t, filepath.Join(os.Getenv("CHEPHERD_REGISTER_DIR"), "ours.yaml"), "version: agenity.org/v1\nkind: provider\nid: "+maker+"\nname: Ours\naccount: "+was.Account+"\nlogin: x\n"+hosts+"models: [{id: peak}]\n")
		register.Changed()
		p, _ := register.Current().Provider(maker)
		if p.Name != "Ours" || len(want) == 0 || !slices.Equal(p.Hosts, want) {
			t.Errorf("with %q it is %s and has %q, not %q: %v", hosts, p.Name, p.Hosts, want, register.Current().Problems)
		}
	}
	if none, its := hostsOf("nobody"); none != "" || its != nil {
		t.Errorf("one that is not there has %q", its)
	}
}
