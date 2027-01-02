package runtime

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
)

// movers is an installation with a cluster of its own, in which each container has a home and an
// address of its own. Claude Code is the stand-in of internal/e2e: it keeps its conversation where the
// real one does and goes on with it. The model knows nothing but what stands in the conversation.
type movers struct {
	*afar
	r     *Runtime
	boss  Caller
	ahead time.Duration // so much later Agenity looks: all agents are quiet by then
	count atomic.Int32
	disks string
}

const settlesInAContainer = `#!/bin/sh
# The files that came with the start name the home and the address that all containers have.
cd || exit 1
grep -rlF -e "$1" -e "$3" . 2>/dev/null | while read -r f; do sed -i "s|$1|$2|g; s|$3|$4|g" "$f"; done
named() { printf %s "$1/work" | sed 's/[^a-zA-Z0-9]/-/g'; }
[ ! -d ".claude/projects/$(named "$1")" ] || mv ".claude/projects/$(named "$1")" ".claude/projects/$(named "$2")"
`

// theMover is Claude Code there. Files beside it say how it fails.
const theMover = `#!/bin/sh
if [ -f BIN/ended ] && [ "$1 $2" = "auth status" ] && [ -n "$AGENITY_WORK" ]; then # the system ends it when the start of the agent asks it
	mv BIN/ended BIN/asked
	until [ -f BIN/next ]; do sleep 0.02; done
	kill -9 $$
fi
if [ -f BIN/mute ] && [ "$1 $2" = "auth status" ]; then # and so when Agenity asks it, again and again
	echo >> BIN/mute
	kill -9 $$
fi
case "$1" in auth | --version) exec BIN/claude-signs "$@" ;; esac
case $HOME in */container-*)
	[ ! -f BIN/breaks ] || { echo "it breaks here"; exit 7; }
	case "$*" in *--resume*) ;; *) [ ! -f BIN/full ] || { echo "no space left on device"; exit 7; } ;; esac # for a new conversation
	if [ -f BIN/forgets ]; then # it begins a new conversation, whatever it is told
		skip=
		for a; do
			shift
			case $a in --resume) skip=1 ;; *) if [ -n "$skip" ]; then skip=; else set -- "$@" "$a"; fi ;; esac
		done
		set -- --session-id 11111111-1111-4111-8111-111111111111 "$@"
	fi ;;
esac
exec BIN/claude-talks "$@"
`

func newMovers(t *testing.T) *movers {
	t.Helper()
	talks := filepath.Join(t.TempDir(), "claude-talks") // before the home is another one, for the store of modules
	if out, err := exec.Command("go", "build", "-o", talks, "../e2e/testdata/claude").CombinedOutput(); err != nil {
		t.Fatalf("the stand-in: %v %s", err, out)
	}
	m := &movers{afar: newAfar(t), ahead: 2 * time.Minute}
	if err := os.Rename(talks, filepath.Join(m.bin, "claude-talks")); err != nil {
		t.Fatal(err)
	}
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var asked struct {
			Agent     string   `json:"agent"`
			MaxTokens int      `json:"max_tokens"`
			Messages  []string `json:"messages"`
		}
		if err := json.NewDecoder(req.Body).Decode(&asked); err != nil || asked.MaxTokens == 1 {
			return
		}
		if asked.Messages[len(asked.Messages)-1] != "what do you know" {
			fmt.Fprint(w, "noted")
			return
		}
		var knows []string
		for _, line := range asked.Messages {
			if word, is := strings.CutPrefix(line, "remember "); is {
				knows = append(knows, word)
			}
		}
		fmt.Fprintf(w, "%s knows [%s]", asked.Agent, strings.Join(knows, " "))
	}))
	t.Cleanup(model.Close)
	t.Setenv("ANTHROPIC_BASE_URL", model.URL)
	m.program("in-the-container", settlesInAContainer)
	homes, bin := t.TempDir(), m.bin
	m.there.guest = func(places.Order) *line.Guest {
		n := m.count.Add(1)
		home, address := filepath.Join(homes, fmt.Sprintf("container-%d", n)), fmt.Sprintf("127.0.0.%d:%s", n+1, farAddress[strings.LastIndex(farAddress, ":")+1:])
		if err := os.Mkdir(home, 0o700); err != nil {
			t.Error(err)
		}
		apart := strings.NewReplacer(farHome, home, farAddress, "http://"+address,
			"IFS= read -r address &&", "IFS= read -r address && address=http://"+address+"${address#"+farAddress+"} &&", // the script of the changes
			"&& tar -ixmf .local/start.tar ||", fmt.Sprintf("&& tar -ixmf .local/start.tar && %s/in-the-container '%s' '%s' '%s' 'http://%s' ||", bin, farHome, home, farAddress, address))
		return &line.Guest{At: address, Starts: func(c *line.Command) {
			for i := range c.Argv {
				c.Argv[i] = apart.Replace(c.Argv[i])
			}
			for i := range c.Env {
				c.Env[i] = apart.Replace(c.Env[i])
			}
			c.Dir = apart.Replace(c.Dir)
		}}
	}
	m.starts(true)
	return m
}

// starts begins an Agenity there. brings says whether it starts the agents that are to run.
func (m *movers) starts(brings bool) {
	m.t.Helper()
	// daemon writes programs that are signed in to nothing. A container of the Agenity before can be starting
	// one just now, so from the second time on they lie where nobody finds them.
	if bin := m.bin; m.disks != "" {
		m.bin = m.t.TempDir()
		m.r = m.daemon()
		m.bin = bin
		m.t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	} else {
		m.r = m.daemon()
	}
	m.r.containerRuntime = &BareExecRuntime{} // the agents of here share one container, as in a cluster
	m.r.spawner = &LocalRuntimeSpawner{cr: m.r.containerRuntime}
	if m.disks == "" {
		m.disks = m.hasFoldersOfItsOwn(m.r)
		signs, err := os.ReadFile(filepath.Join(m.bin, "claude"))
		if err != nil {
			m.t.Fatal(err)
		}
		m.program("claude-signs", string(signs))
		m.program("claude", strings.ReplaceAll(theMover, "BIN", m.bin))
	}
	cluster := m.r.far.places["kubernetes"]
	cluster.SignIns, cluster.Apart = true, true
	m.r.far.places["kubernetes"] = cluster
	m.r.far.pace.patience = 10 * time.Minute
	if err := m.r.LoadAgents(m.t.Context(), true); err != nil {
		m.t.Fatal(err)
	}
	if brings {
		bring(m.t, m.r)
	}
	m.r.sweep("kubernetes")
}

// clones is a clone of the repository for an agent of here.
func (m *movers) clones(name string) string {
	m.t.Helper()
	f, err := m.r.cloneFor(filepath.Join(m.state, "workspaces", name), m.git, "", m.r.farAccount(SpawnSpec{RepoURL: m.git}))
	if err != nil {
		m.t.Fatal(err)
	}
	return f.at
}

// lead starts the lead, and works starts an agent of it in a folder.
func (m *movers) lead() {
	m.t.Helper()
	m.folder = m.clones("demo")
	info, s, err := m.r.Spawn(SpawnSpec{Name: "boss", AgentSlug: "claude-code", Cwd: m.folder, RepoURL: m.git, ClaudeTokenID: "work", Team: "crew", Role: Role(RoleMemberOrchestrator), Goal: "Make the page faster", ByPerson: true})
	if err != nil {
		m.t.Fatal(err)
	}
	m.shows(s, "bypass permissions on")
	m.boss = Caller{ID: info.AgentID, Name: "boss"}
}

func (m *movers) works(name, folder string) {
	m.t.Helper()
	_, s, err := m.r.Spawn(SpawnSpec{Name: name, AgentSlug: "claude-code", Cwd: folder, RepoURL: m.git, ClaudeTokenID: "work", Team: "crew", Member: true, startedBy: m.boss.ID})
	if err != nil {
		m.t.Fatal(err)
	}
	m.shows(s, "bypass permissions on")
}

// says types a line into an agent and waits for the answer.
func (m *movers) says(name, text, answer string) {
	m.t.Helper()
	types(m.t, m.r, name, text)
	s, _ := m.r.Get(name)
	m.shows(s, answer)
}

// one is what the table says about an agent.
func (m *movers) one(name string) desired {
	m.r.mu.Lock()
	defer m.r.mu.Unlock()
	if d := m.r.wantedLocked(name); d != nil {
		return *d
	}
	return desired{}
}

// counts is how many agents share the memory of this installation, as whoever wants one more reads it.
func (m *movers) counts() int {
	m.r.mu.Lock()
	defer m.r.mu.Unlock()
	if no := m.r.noMemoryLocked(memoryLeft{known: true, free: spareMemory}, "claude-code", 1, nil); no != nil {
		return no.Runs
	}
	return 0
}

// later is after the time in which ada is not tried again.
func (m *movers) later() {
	m.r.mu.Lock()
	defer m.r.mu.Unlock()
	d := m.r.wantedLocked("ada")
	if wait := time.Until(d.moves.Later); wait < triedAgain-time.Minute || wait > triedAgain+m.ahead {
		m.t.Errorf("it is tried again after %s", wait)
	}
	d.moves.Later = time.Time{}
}

func (m *movers) look() { m.r.lookAtShifts(time.Now().Add(m.ahead)) }

// looks until something is so.
func (m *movers) looks(what string, ok func() bool) {
	m.t.Helper()
	for limit := time.Now().Add(40 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(limit) {
			var all []string
			for _, e := range m.r.Events(0) {
				if e.Kind == "shift" {
					all = append(all, e.Body)
				}
			}
			d := m.one("ada")
			shift, _ := json.Marshal(d.shift)
			took, _ := json.Marshal(d.took)
			m.t.Fatalf("not within 40 s: %s. ada in %q: %s %q\n\tevents %q\n\tchat %q\n\tmoves %+v\n\tshift %s\n\ttook %s", what, d.spec.Where, d.state, d.lastError, all, m.heard(), d.moves, shift, took)
		}
		m.look()
	}
}

// settled says that an agent runs in a place, and that nothing of a move is left.
func (m *movers) settled(name, where string) func() bool {
	return func() bool {
		m.r.mu.Lock() // what it took along is behind a pointer: a copy of the agent, as one gives it, does not hold it still
		defer m.r.mu.Unlock()
		d := m.r.wantedLocked(name)
		return d != nil && d.spec.Where == where && d.state == stateRuns && d.shift == nil && (d.took == nil || d.took.Worked && d.took.Says == "")
	}
}

// chat is what the person has read, and quiet lines of Agenity are in it.
func (m *movers) chat(part string) (n int) {
	m.r.mu.Lock()
	defer m.r.mu.Unlock()
	for _, e := range m.r.humanInbox {
		if strings.Contains(e.Body, part) {
			n++
		}
	}
	return n
}

// heard is all that the person has read.
func (m *movers) heard() (all []string) {
	m.r.mu.Lock()
	defer m.r.mu.Unlock()
	for _, e := range m.r.humanInbox {
		all = append(all, e.Body)
	}
	return all
}

// run is the container of an agent whose program runs in it, nothing for any other one.
func (m *movers) run(name string) (is struct{ agent, id, at, branch string }) {
	m.r.mu.Lock()
	defer m.r.mu.Unlock()
	if d := m.r.wantedLocked(name); d != nil && d.state == stateRuns && d.far != nil && d.far.Begun {
		is.agent, is.id, is.at, is.branch = d.id, d.far.ID, d.far.At, d.far.Branch
	}
	return is
}

// container is the run of an agent, and what a script says in it.
func (m *movers) container(name, script string) string {
	m.t.Helper()
	info := infoOf(m.r, name)
	if info == nil || m.r.farOf(info.ID) == nil {
		m.t.Fatalf("%s has no container", name)
	}
	return m.in(m.r.farOf(info.ID), script)
}

func (m *movers) git1(dir string, args ...string) string {
	m.t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=x", "-c", "user.email=x@example.org"}, args...)...).CombinedOutput()
	if err != nil {
		m.t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// Three agents run in this installation, one of them the lead, one with work that is in no commit. Nobody
// has signed in in the cluster, so nobody goes there and nobody waits, and the page asks once. After the
// sign-in they move by themselves, one after the other and the lead last. Each knows what was said
// before, the unsaved files are there, and the board and the chat are as they were.
func TestTheAgentsThatRunMoveAndKnowWhatTheyKnew(t *testing.T) {
	m := newMovers(t)
	m.lead()
	own := m.clones("ada")
	m.works("ada", own)
	m.works("bob", m.folder)
	for name, word := range map[string]string{"boss": "plum", "ada": "pear", "bob": "fig"} {
		m.says(name, "remember "+word, "noted")
	}
	write(t, filepath.Join(own, "README.md"), "demo, and more\n")
	write(t, filepath.Join(own, "src", "new.go"), "package new\n")
	write(t, filepath.Join(own, ".env"), "KEY=of-somebody\n")
	before := m.git1(own, "status", "--porcelain=v1", "--branch")
	ticket := Ticket{Repo: "https://git.example.org/ann/page", Number: 7}
	m.r.mu.Lock()
	m.r.wantedLocked("ada").tickets = []Ticket{ticket}
	m.r.mu.Unlock()
	m.r.HumanInbox("boss", "The page loads in one second.")

	for range 5 {
		m.look()
	}
	if n := m.ordered(); n != 0 {
		t.Fatalf("nobody has signed in there, and %d containers were ordered", n)
	}
	if asks := m.r.SignInsThere(""); len(asks) != 2 || asks[0].Account != "work" || !slices.Equal(asks[0].Agents, []string{"ada", "bob", "boss"}) {
		t.Errorf("the page asks %+v", asks)
	}
	if now := m.r.MovesNow(); now == nil || !now.On || now.Share != 3 || m.counts() != 3 {
		t.Errorf("the page says %+v, and %d count", now, m.counts())
	}
	m.signsIn(m.r, "work", "max")

	went := []string{}
	m.looks("all three have moved", func() bool {
		for _, name := range []string{"ada", "bob", "boss"} {
			if m.one(name).spec.Where != "" && !slices.Contains(went, name) {
				went = append(went, name)
			}
		}
		return m.settled("ada", "kubernetes")() && m.settled("bob", "kubernetes")() && m.settled("boss", "kubernetes")()
	})
	if len(went) != 3 || went[2] != "boss" {
		t.Errorf("they went in the order %q", went)
	}
	for name, word := range map[string]string{"boss": "plum", "ada": "pear", "bob": "fig"} {
		m.says(name, "what do you know", name+" knows ["+word+"]")
		if info := infoOf(m.r, name); info.Where != "kubernetes" || info.ClaudeAccount != "work" {
			t.Errorf("%s runs in %q on %q", name, info.Where, info.ClaudeAccount)
		}
	}
	if n := len(m.there.runs()); n != 3 {
		t.Errorf("%d containers run", n)
	}
	if got := m.container("ada", "cat README.md src/new.go; git branch --show-current; git status --porcelain; ls -a"); !strings.HasPrefix(got, "demo, and more\npackage new\nagenity/ada\n M README.md\n?? src/\n.\n..\n") || strings.Contains(got, ".env") {
		t.Errorf("in its container is %s", got)
	}
	if got := m.container("ada", `cat "$HOME/.claude/CLAUDE.md"`); !strings.Contains(got, "## You have moved") || !strings.Contains(got, "- `.env`") || strings.Contains(got, "of-somebody") {
		t.Errorf("its briefing says %s", got)
	}
	if now := m.git1(own, "status", "--porcelain=v1", "--branch"); now != before {
		t.Errorf("its folder was %s and is %s", before, now)
	}
	if all := m.git1(m.bare, "log", "--all", "--format=%s", "-p"); strings.Contains(all, "of-somebody") || strings.Contains(all, "package new") {
		t.Errorf("what is in no commit went to the Git server: %s", all)
	}
	if got := m.one("ada"); !slices.Equal(got.tickets, []Ticket{ticket}) {
		t.Errorf("its tickets are %+v", got.tickets)
	}
	if boss := m.one("boss"); m.one("ada").spec.startedBy != boss.id || m.one("bob").spec.startedBy != "" && m.one("bob").spec.startedBy != boss.id {
		t.Errorf("ada belongs to %q, and the lead is %q", m.one("ada").spec.startedBy, boss.id)
	}
	if is, _ := m.r.Standing("boss"); is.Team != "crew" || !is.Is(RoleMemberOrchestrator) {
		t.Errorf("the lead is %+v", is)
	}
	if m.chat("These files did not go along: .env. They are where they were, in "+own+".") != 1 {
		t.Errorf("of the file that stayed the person has read %q", m.heard())
	}
	if m.chat("The page loads in one second.") != 1 || m.chat("containers of their own") != 1 || m.chat("[shift]") != 2 {
		t.Errorf("the chat has %d of the lead, %d about the move and %d of Agenity", m.chat("The page loads in one second."), m.chat("containers of their own"), m.chat("[shift]"))
	}
	if now := m.r.MovesNow(); now == nil || now.Share != 0 || m.counts() != 0 {
		t.Errorf("after it the page says %+v, and %d count", now, m.counts())
	}
}

// Agenity ends after each step of a move. The next one goes on with it, and then exactly one of the agent
// runs, which knows what it knew and has its work.
func TestAgenityEndsInTheMiddleOfAMove(t *testing.T) {
	key := func(m *movers) bool {
		m.r.mu.Lock()
		defer m.r.mu.Unlock()
		d := m.r.wantedLocked("ada")
		return d.shift != nil && d.shift.Run != nil && d.shift.Run.Key != ""
	}
	far := func(m *movers, begun bool) bool {
		m.r.mu.Lock()
		defer m.r.mu.Unlock()
		d := m.r.wantedLocked("ada")
		return d.far != nil && d.state == stateRuns && (!begun || d.far.Begun)
	}
	for _, step := range []struct {
		name  string // a part of a folder: without a comma
		quiet bool   // nobody starts the agents of the table
		until func(m *movers)
	}{
		{"it is ordered and no computer has room yet", false, func(m *movers) {
			m.look()
			if d := m.one("ada"); d.shift == nil || d.shift.Run == nil {
				t.Error("nothing is ordered")
			}
		}},
		{"its computer has come", false, func(m *movers) {
			m.look()
			until(t, "the computer calls home", func() bool { return key(m) })
		}},
		{"its work is saved", false, func(m *movers) {
			m.r.mu.Lock()
			m.r.restarting = map[string]bool{"ada": true}
			m.r.mu.Unlock()
			m.looks("the branch is at the server", func() bool { return strings.Contains(m.git1(m.bare, "branch", "--list"), "agenity/ada") })
			if d := m.one("ada"); d.spec.Where != "" {
				t.Error("it has moved already")
			}
		}},
		{"the table has the new one and nobody has started it", true, func(m *movers) {
			m.looks("the table has it", func() bool { return m.one("ada").spec.Where != "" })
			if d := m.one("ada"); d.state != stateQueued {
				t.Errorf("it is %s", d.state)
			}
		}},
		{"the new one is started", false, func(m *movers) {
			m.looks("the table has it", func() bool { return m.one("ada").spec.Where != "" })
			until(t, "it is started", func() bool { return far(m, false) })
		}},
		{"its program has begun", false, func(m *movers) {
			m.looks("the table has it", func() bool { return m.one("ada").spec.Where != "" })
			until(t, "it has begun", func() bool { return far(m, true) })
		}},
		{"it has worked", false, func(m *movers) { m.looks("it has worked", m.settled("ada", "kubernetes")) }},
	} {
		t.Run(step.name, func(t *testing.T) {
			m := newMovers(t)
			own := m.clones("ada")
			m.works("ada", own)
			m.says("ada", "remember pear", "noted")
			write(t, filepath.Join(own, "new.go"), "package new\n")
			m.signsIn(m.r, "work", "max")
			if step.quiet {
				m.r.Shutdown(5 * time.Second)
				m.starts(false)
				if _, err := m.r.StartNow(itDoes, "ada", true, false); err != nil {
					t.Fatal(err)
				}
				s, _ := m.r.Get("ada")
				m.shows(s, "bypass permissions on")
			}
			var room chan struct{}
			if strings.Contains(step.name, "no computer has room") {
				room = make(chan struct{})
				m.there.waits = room
			}
			step.until(m)
			m.r.Shutdown(5 * time.Second)
			if room != nil {
				close(room) // now the one that was ordered gets a computer, and nobody knows its token any more
			}
			m.starts(true)
			m.looks("it has moved", m.settled("ada", "kubernetes"))
			m.says("ada", "what do you know", "ada knows [pear]")
			if got := m.container("ada", "cat new.go; git branch --show-current"); got != "package new\nagenity/ada\n" {
				t.Errorf("in its container is %s", got)
			}
			for range 3 {
				m.look()
			}
			until(t, "one container runs", func() bool { return len(m.there.runs()) == 1 })
			if all := running(m.r); !slices.Equal(all, []string{"ada"}) {
				t.Errorf("there run %q", all)
			}
			if n := m.chat("could not"); n != 0 {
				t.Errorf("%d lines say that it did not work", n)
			}
		})
	}
}

// Agenity ends while the container of an agent that has moved gets what its start needs. The next one gives it the same,
// so the agent runs there with all that it knew, at the first try, and nobody is told to sign in.
func TestAgenityEndsWhileAContainerStarts(t *testing.T) {
	half := func(whole []byte) int { return len(whole) / 2 }
	for _, c := range []struct {
		name, path string
		part       func(m *movers, whole []byte) int
		orders     int // for ada
	}{
		{"its briefing is half there", "/start", func(m *movers, _ []byte) int { return len(m.files()) / 2 }, 1},
		{"its conversation is missing", "/start", func(m *movers, _ []byte) int { return len(m.files()) }, 1},
		{"its repository is half there", "/git-upload-pack", func(_ *movers, whole []byte) int { return half(whole) }, 1},
		{"what is in no commit is half there", "/luggage", func(_ *movers, whole []byte) int { return half(whole) }, 1},
		{"nobody hears that it begins", "/begins", nil, 1},
		// And one end that Agenity has no part in: the program that knows who is signed in is ended before it says so.
		{"nobody says whether somebody is signed in", "", nil, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := newMovers(t)
			own := m.clones("ada")
			m.works("ada", own)
			m.says("ada", "remember pear", "noted")
			write(t, filepath.Join(own, "new.go"), "package new\n")
			m.signsIn(m.r, "work", "max")
			orders := m.ordered()

			here := make(chan struct{})
			is := func() bool {
				select {
				case <-here:
					return true
				default:
					return isThere(filepath.Join(m.bin, "asked"))
				}
			}
			if c.path == "" {
				write(t, filepath.Join(m.bin, "ended"), "")
			} else {
				request := &halfAnswer{path: c.path, here: here}
				if c.part != nil {
					request.part = func(whole []byte) int { return c.part(m, whole) }
				}
				m.cut.Store(request)
			}
			m.looks("its start has got as far as that", is)
			m.r.Shutdown(5 * time.Second)
			m.starts(true)
			write(t, filepath.Join(m.bin, "next"), "")

			m.looks("it has moved", m.settled("ada", "kubernetes"))
			m.says("ada", "what do you know", "ada knows [pear]")
			if got := m.container("ada", "cat new.go; git branch --show-current"); got != "package new\nagenity/ada\n" {
				t.Errorf("in its container is %s", got)
			}
			if n := m.chat("sign in"); n != 0 || !m.r.signedInThere("work") {
				t.Errorf("somebody is signed in: %v, and the person has read %q", m.r.signedInThere("work"), m.heard())
			}
			if n := m.ordered() - orders; n != c.orders {
				t.Errorf("%d containers were ordered for it", n)
			}
			until(t, "one container runs", func() bool { return len(m.there.runs()) == 1 })
		})
	}
}

// files are the first ones of ada's container. Behind them in the same answer comes its conversation.
func (m *movers) files() []byte {
	m.r.mu.Lock()
	defer m.r.mu.Unlock()
	return m.r.wantedLocked("ada").far.files
}

// Claude Code in the container that is ready for an agent does not say whether somebody is signed in there: the system
// ends it. So nobody is asked to sign in, and it is asked again. When it never says it, that is what the person reads.
func TestAContainerThatDoesNotSayWhoIsSignedIn(t *testing.T) {
	m := newMovers(t)
	m.works("ada", m.clones("ada"))
	m.says("ada", "remember pear", "noted")
	m.signsIn(m.r, "work", "max")
	mute := filepath.Join(m.bin, "mute")
	write(t, mute, "")
	m.looks("it was asked three times", func() bool { b, _ := os.ReadFile(mute); return len(b) >= 3 })
	if d := m.one("ada"); !m.r.signedInThere("work") || d.spec.Where != "" || d.shift == nil || !d.moves.Later.IsZero() {
		t.Errorf("signed in %v, it is in %q, its move %+v, %+v", m.r.signedInThere("work"), d.spec.Where, d.shift, d.moves)
	}
	if err := os.Remove(mute); err != nil {
		t.Fatal(err)
	}
	m.looks("it has moved", m.settled("ada", "kubernetes"))
	m.says("ada", "what do you know", "ada knows [pear]")

	m.works("bob", m.clones("bob"))
	m.says("bob", "remember fig", "noted")
	write(t, mute, "")
	if err := m.r.MoveTo("bob", "kubernetes"); err != nil {
		t.Fatal(err)
	}
	m.looks("it was asked", func() bool { b, _ := os.ReadFile(mute); return len(b) >= 1 })
	m.ahead += m.r.far.pace.patience
	const says = "bob cannot move now: Claude Code in its container does not say whether somebody is signed in."
	m.looks("the person reads it", func() bool { return m.chat(says) == 1 })
	if d := m.one("bob"); d.spec.Where != "" || d.state != stateRuns || !m.r.signedInThere("work") {
		t.Errorf("it is %s in %q, signed in %v", d.state, d.spec.Where, m.r.signedInThere("work"))
	}
}

// The conversation of OpenCode lies in a database for all agents of a home, so it cannot go along. The agent
// is asked for a note, and in its container it reads that, its ticket and its orders.
func TestAnAgentOnOpenCodeMovesWithItsNote(t *testing.T) {
	m := newMovers(t)
	m.r.SetVault(&fakeVault{creds: map[string]fakeCred{"k1": {meta: VaultCredMeta{ID: "k1", Provider: "deepseek-api", Label: "mine"}, value: "the-key-of-the-maker"}}})
	m.program("opencode", strings.NewReplacer("BIN", m.bin, "echo '┃ Build · '", "printf '┃ Build · DeepSeek V4 Pro\\n'").Replace(theProgram))
	own := m.clones("ada")
	info, s, err := m.r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "opencode", Cwd: own, RepoURL: m.git, ClaudeTokenID: "k1", ByPerson: true, StatSheet: AgentStatSheet{ModelTier: "deepseek/deepseek-v4-pro"}})
	if err != nil {
		t.Fatal(err)
	}
	m.shows(s, "I am ada")
	m.r.KnowPeople(theyAre{"": "Ada", "p-1": "Grace"})
	order := SentMessage{ID: "one", From: "operator", To: "ada", Text: "Make the chart blue.", At: time.Now()}
	m.r.KeepWork(WorkHooks{Talked: func() []SentMessage { return []SentMessage{order} }, Told: func(string, string) []SentMessage {
		return []SentMessage{{From: "ada", To: "operator", Text: "It is blue on the first page.", At: time.Now()}}
	}})
	m.r.mu.Lock()
	m.r.wantedLocked("ada").tickets = []Ticket{{Repo: "https://git.example.org/ann/page", Number: 7}}
	m.r.mu.Unlock()
	write(t, filepath.Join(own, "chart.go"), "package blue\n")

	m.looks("it is asked for its note", func() bool {
		return strings.Contains(string(s.RingSnapshot()), "You move into a container of your own.")
	})
	if asks := string(s.RingSnapshot()); !strings.Contains(asks, "What one of them has told you alone") { // everybody here reads the ticket
		t.Errorf("it is asked %s", asks)
	}
	for range 3 {
		m.look()
	}
	if d := m.one("ada"); d.spec.Where != "" || d.shift == nil {
		t.Errorf("it is in %q before it has written anything", d.spec.Where)
	}
	if err := m.r.HandOver(Caller{ID: info.AgentID, Name: "ada"}, "The second page is still red."); err != nil {
		t.Fatal(err)
	}
	m.looks("it has moved", m.settled("ada", "kubernetes"))
	got := m.container("ada", `cat chart.go; cat $(grep -rl "You have moved" "$HOME")`)
	for _, part := range []string{"package blue\n", "Your conversation could not come along", "Read your ticket " + ticketsText(m.one("ada").tickets), "The second page is still red.", "Make the chart blue.", "It is blue on the first page."} {
		if !strings.Contains(got, part) {
			t.Errorf("in its container nothing says %q: %s", part, got)
		}
	}
	if m.chat("containers of their own") != 1 || m.chat("[shift]") != 1 {
		t.Errorf("the chat has %q", m.heard())
	}
}

// Many agents in the cluster come back one after the other when Agenity begins again. The container of the
// last one is told to wait: one that is refused some times ends, and its agent begins anew.
func TestAContainerWaitsUntilItsAgentComesBack(t *testing.T) {
	m := newMovers(t)
	m.works("ada", m.clones("ada"))
	m.says("ada", "remember pear", "noted")
	m.signsIn(m.r, "work", "max")
	m.looks("it has moved", m.settled("ada", "kubernetes"))
	id, orders := m.one("ada").far.ID, m.ordered()
	m.r.Shutdown(5 * time.Second)
	m.starts(false)
	if later := m.host.Load().Later; !later(id) || later("agent-of-nobody") {
		t.Errorf("before that it hears %v, and one of nobody %v", later(id), later("agent-of-nobody"))
	}
	time.Sleep(3 * time.Second) // it calls again and again
	bring(t, m.r)
	until(t, "it is back", func() bool { return infoOf(m.r, "ada") != nil })
	m.says("ada", "what do you know", "ada knows [pear]")
	if now := m.one("ada"); now.far == nil || now.far.ID != id || m.ordered() != orders {
		t.Errorf("it is in another container, after %d more orders", m.ordered()-orders)
	}
}

// When the new one does not work, the agent goes on where it was, with what it knew. By itself it is tried
// once more, later, and after that one sentence says why it stays.
func TestAMoveThatDoesNotWork(t *testing.T) {
	m := newMovers(t)
	own := m.clones("ada")
	m.works("ada", own)
	m.says("ada", "remember pear", "noted")
	m.signsIn(m.r, "work", "max")
	orders := m.ordered()
	m.ahead = 50 * time.Second // quiet for long enough, and what has just begun has not worked for a minute
	write(t, filepath.Join(m.bin, "breaks"), "")
	tried := func(n int) func() bool {
		return func() bool {
			return m.ordered() == orders+n && m.settled("ada", "")() && m.one("ada").moves.Failed == n
		}
	}
	m.looks("it was tried once", tried(1))
	m.says("ada", "what do you know", "ada knows [pear]")
	if m.chat("stays in this installation. It did not") != 0 || m.ordered() != orders+1 {
		t.Errorf("after the first time: %d lines, %d orders", m.chat("stays in this installation. It did not"), m.ordered()-orders)
	}
	for range 5 {
		m.look()
	}
	if m.ordered() != orders+1 {
		t.Error("it is tried again at once")
	}
	m.later()
	m.looks("it was tried twice", tried(2))
	m.later()
	for range 5 {
		m.look()
	}
	if m.ordered() != orders+2 {
		t.Error("it is tried a third time")
	}
	if m.chat("ada stays in this installation. It did not get a container of its own: Its program ended soon after it was started. It said: “it breaks here”.") != 1 || m.chat("[shift]") != 2 {
		t.Errorf("the chat has %q", m.heard())
	}
	until(t, "no container is left", func() bool { return len(m.there.runs()) == 0 })

	// A person can still want it, and reads what became of it.
	if err := m.r.MoveTo("ada", "kubernetes"); err != nil {
		t.Fatal(err)
	}
	m.looks("it was tried for the person", func() bool { return m.ordered() == orders+3 && m.settled("ada", "")() })
	if m.chat("ada could not move: Its program ended soon after it was started. It said: “it breaks here”.") != 1 {
		t.Errorf("the person does not read why: %q", m.heard())
	}
	if err := os.Remove(filepath.Join(m.bin, "breaks")); err != nil {
		t.Fatal(err)
	}
	m.ahead = 2 * time.Minute
	if err := m.r.MoveTo("ada", "kubernetes"); err != nil {
		t.Fatal(err)
	}
	m.looks("it has moved", m.settled("ada", "kubernetes"))
	if m.chat("ada runs in a container of its own now.") != 1 {
		t.Error("the person does not read that it has moved")
	}
}

// goOns is what the agents are told to go on with, each after the name of the agent.
type goOns struct {
	mu  sync.Mutex
	all []string
}

func (h *goOns) tell(name, text string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.all = append(h.all, name+": "+text)
	return nil
}

func (h *goOns) of(name string) (all []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, text := range h.all {
		if strings.HasPrefix(text, name+": ") {
			all = append(all, text)
		}
	}
	return all
}

// The memory of the new container is used up before the move has worked. The agent goes on where it was
// and what it was at there: nothing of its work was in the container alone. Nobody is told to start another
// one, and it gets no second container for that.
func TestTheContainerEndsWhileAMoveIsTried(t *testing.T) {
	m := newMovers(t)
	m.lead()
	m.works("ada", m.clones("ada"))
	m.says("ada", "remember pear", "noted")
	var goOn goOns
	m.r.KeepWork(WorkHooks{Tell: goOn.tell})
	if err := m.r.MoveTo("boss", "here"); err != nil {
		t.Fatal(err)
	}
	m.signsIn(m.r, "work", "max")
	orders := m.ordered()
	m.ahead = 50 * time.Second // it has not worked for a minute
	m.looks("it runs in its container", func() bool { return m.run("ada").id != "" })
	run := m.run("ada")
	m.r.TurnBegins(Caller{ID: run.agent, Name: "ada"})
	m.there.usesUp(run.at)
	m.looks("it is back", func() bool { return m.settled("ada", "")() && m.one("ada").moves.Failed == 1 })
	m.says("ada", "what do you know", "ada knows [pear]")
	until(t, "it hears that it was cut off", func() bool { return len(goOn.of("ada")) > 0 })
	if got := goOn.of("ada"); len(got) != 1 || !strings.Contains(got[0], "Go on where you stopped.") || strings.Contains(got[0], "Your container ended") || strings.Contains(got[0], "what you had not pushed is gone") || strings.Contains(got[0], "do not run that step again") {
		t.Errorf("it is told %q", got)
	}
	if n := m.ordered() - orders; n != 1 {
		t.Errorf("%d containers were ordered", n)
	}
	s, _ := m.r.Get("boss")
	if screen := string(s.RingSnapshot()); strings.Contains(screen, "does not run any more") || strings.Contains(screen, "has lost its container") {
		t.Errorf("the lead is told to do something: %s", screen)
	}
	if m.chat("[failure]") != 0 {
		t.Errorf("the chat has %q", m.heard())
	}
}

// Once a move has worked, the container is like that of any other agent in the cluster: when it ends, the
// agent gets a new one, on the branch with all that it had, and does not come back to the others.
func TestTheContainerOfOneThatHasMovedEnds(t *testing.T) {
	m := newMovers(t)
	own := m.clones("ada")
	m.works("ada", own)
	m.says("ada", "remember pear", "noted")
	write(t, filepath.Join(own, "late.go"), "package late\n")
	var goOn goOns
	m.r.KeepWork(WorkHooks{Tell: goOn.tell})
	m.signsIn(m.r, "work", "max")
	m.looks("it has moved", m.settled("ada", "kubernetes"))
	m.r.pace.pauses = []time.Duration{time.Millisecond}
	was, orders := m.run("ada"), m.ordered()
	m.r.TurnBegins(Caller{ID: was.agent, Name: "ada"})
	m.there.usesUp(was.at)
	until(t, "it has a new container", func() bool { now := m.run("ada"); return now.id != "" && now.id != was.id })
	until(t, "it hears why", func() bool { return len(goOn.of("ada")) > 0 })
	if got := goOn.of("ada"); len(got) != 1 || !strings.Contains(got[0], usedUp) || !strings.Contains(got[0], "do not run that step again as it was") {
		t.Errorf("it is told %q", got)
	}
	if now := m.run("ada"); now.agent != was.agent || now.branch != was.branch || m.ordered() != orders+1 {
		t.Errorf("it was %+v and is %+v after %d orders", was, now, m.ordered()-orders)
	}
	if got := m.container("ada", "cat late.go; git branch --show-current"); !strings.Contains(got, "package late\n"+was.branch) {
		t.Errorf("in its new container is %s", got)
	}
	for range 5 {
		m.look()
	}
	if d := m.one("ada"); d.shift != nil || d.spec.Where != "kubernetes" {
		t.Errorf("it goes on moving: %+v in %q", d.shift, d.spec.Where)
	}
}

// A person moves one back. What it did and heard in its container comes along, into a clone of its own,
// and it stays from then on.
func TestAPersonMovesOneBack(t *testing.T) {
	m := newMovers(t)
	m.works("ada", m.clones("ada"))
	m.says("ada", "remember pear", "noted")
	m.signsIn(m.r, "work", "max")
	m.looks("it has moved", m.settled("ada", "kubernetes"))
	m.says("ada", "remember plum", "noted")
	// It has also changed what is at the server already. Nothing is forced there, and nothing is lost.
	m.container("ada", "git -c user.name=x -c user.email=x@example.org commit -q --amend -m 'of ada'; echo 'package late' > late.go; git checkout -q -b other")
	options, err := m.r.ContinueOptions("ada")
	if err != nil || len(options.Places) != 2 || options.Places[0].Now || !options.Places[1].Now || options.Places[0].Why != "" || options.Places[0].Stays == "" {
		t.Fatalf("the places are %+v, %v", options.Places, err)
	}
	if err := m.r.MoveTo("ada", "here"); err != nil {
		t.Fatal(err)
	}
	m.looks("it is back", m.settled("ada", ""))
	m.says("ada", "what do you know", "ada knows [pear plum]")
	info := infoOf(m.r, "ada")
	if b, err := os.ReadFile(filepath.Join(info.Cwd, "late.go")); err != nil || string(b) != "package late\n" || m.git1(info.Cwd, "branch", "--show-current") != "agenity/ada-2" || m.git1(info.Cwd, "log", "-1", "--format=%s") != "of ada" || m.git1(info.Cwd, "status", "--porcelain") != "?? late.go" {
		t.Errorf("in its folder %s: %s %v", info.Cwd, b, err)
	}
	if m.chat("ada runs in this installation again.") != 1 {
		t.Error("the person does not read that it is back")
	}
	orders := m.ordered()
	for range 5 {
		m.look()
	}
	until(t, "its container is gone", func() bool { return len(m.there.runs()) == 0 })
	if m.ordered() != orders {
		t.Error("it moves again by itself")
	}
	if err := m.r.MoveTo("ada", "kubernetes"); err != nil {
		t.Fatal(err)
	}
	m.looks("it has moved once more", m.settled("ada", "kubernetes"))
	m.says("ada", "what do you know", "ada knows [pear plum]")
	if err := m.r.MoveTo("ada", "the-moon"); err == nil {
		t.Error("it can move to the moon")
	}
}

// Who has something in work stays, and so do all when the person turned it off, when the cluster has no
// room, and one without a repository. None of that counts as a try.
func TestNobodyMovesWhoIsNotToMove(t *testing.T) {
	m := newMovers(t)
	m.works("ada", m.clones("ada"))
	m.says("ada", "remember pear", "noted")
	m.signsIn(m.r, "work", "max")
	orders := m.ordered()
	stay := func(why string) {
		t.Helper()
		for range 4 {
			m.look()
		}
		if m.ordered() != orders || m.one("ada").shift != nil || m.one("ada").moves.Failed != 0 {
			t.Errorf("%s: %d orders, %+v", why, m.ordered()-orders, m.one("ada").shift)
		}
	}
	works := func(turn time.Time, unread ...string) {
		m.r.mu.Lock()
		defer m.r.mu.Unlock()
		m.r.wantedLocked("ada").work = work{Turn: turn, Unread: unread}
	}
	if err := m.r.MoveByThemselves(false); err != nil {
		t.Fatal(err)
	}
	stay("it is turned off")
	if now := m.r.MovesNow(); now == nil || now.On {
		t.Errorf("the page says %+v", now)
	}
	if err := m.r.MoveByThemselves(true); err != nil {
		t.Fatal(err)
	}
	works(time.Now())
	stay("it is in a turn")
	works(time.Time{}, "one")
	stay("it has not read everything")
	works(time.Time{})
	m.ahead = 0
	stay("its screen moves")
	m.ahead = 2 * time.Minute
	m.there.full.Store(true)
	for range 3 {
		m.look()
	}
	if d := m.one("ada"); d.spec.Where != "" || d.moves.Failed != 0 || m.chat("did not get") != 0 {
		t.Errorf("in a full cluster: %q, %+v", d.spec.Where, d.moves)
	}
	m.there.full.Store(false)

	m.later()
	m.looks("it begins to move", func() bool { return m.one("ada").shift != nil })
	works(time.Now())
	m.looks("its computer is there", func() bool { return len(m.there.runs()) == 1 })
	for range 5 {
		m.look()
	}
	if d := m.one("ada"); d.spec.Where != "" || d.shift == nil || d.shift.Note != "" {
		t.Errorf("it was in a turn, and is in %q with %+v", d.spec.Where, d.shift)
	}
	m.ahead += keepsReady + time.Minute
	m.looks("others get the computer", func() bool { return m.one("ada").shift == nil && len(m.there.runs()) == 0 })

	// eve is in this installation because her lead wanted that.
	m.lead()
	if _, _, err := m.r.SpawnFor(m.boss, SpawnSpec{Name: "eve", AgentSlug: "claude-code", Where: "here", Team: "crew", ClaudeTokenID: "work"}); err != nil {
		t.Fatal(err)
	}
	works(time.Time{})
	m.later()
	m.ahead = 2 * time.Minute
	m.looks("ada and the lead have moved", func() bool { return m.settled("ada", "kubernetes")() && m.settled("boss", "kubernetes")() })
	if d := m.one("eve"); d.spec.Where != "" || !d.moves.Stays || d.shift != nil || infoOf(m.r, "eve") == nil {
		t.Errorf("eve is in %q, %+v", d.spec.Where, d.moves)
	}
	if now := m.r.MovesNow(); now == nil || now.Share != 1 || m.counts() != 1 {
		t.Errorf("then the page says %+v, and %d count", now, m.counts())
	}
	hasLeft(m.r, spareMemory) // and there is no room for one that comes back
	if err := m.r.MoveTo("ada", "here"); err == nil || !strings.HasPrefix(err.Error(), "It cannot move now. This installation is too small for one more agent") || m.one("ada").shift != nil {
		t.Errorf("without room ada comes back: %v", err)
	}
}

// In the cluster an agent hands over because its subscription is used up. Nobody is signed in there to the
// one with room. So it comes back into this installation first, and goes on here instead of waiting there.
func TestAnotherSubscriptionThatIsNotSignedInInTheCluster(t *testing.T) {
	m := newMovers(t)
	m.works("ada", m.clones("ada"))
	m.says("ada", "remember pear", "noted")
	m.signsIn(m.r, "work", "max")
	m.looks("it has moved", m.settled("ada", "kubernetes"))
	m.container("ada", "echo 'package late' > late.go")
	d := m.one("ada")
	all := m.r.rooms(time.Now())
	m.r.mu.Lock()
	sh := m.r.handsOverLocked(m.r.wantedLocked("ada"), all, false)
	m.r.mu.Unlock()
	if !sh.To.moves() || sh.To.Where != here || !sh.To.ByItself {
		t.Fatalf("it would hand over in the cluster: %+v", sh.To)
	}
	m.signsIn(m.r, "newest", "max")
	m.r.mu.Lock()
	there := m.r.handsOverLocked(m.r.wantedLocked("ada"), all, false)
	m.r.mu.Unlock()
	if there.To != nil {
		t.Errorf("somebody is signed in there, and it leaves the cluster: %+v", there.To)
	}

	// There the next one gets a container of its own, with what the last one had in no commit.
	if _, err := m.r.HandOverNow("work"); err != nil {
		t.Fatal(err)
	}
	if err := m.r.HandOver(Caller{ID: d.id, Name: "ada"}, "The file late.go is new. Next: test it."); err != nil {
		t.Fatal(err)
	}
	m.looks("the next one works there", func() bool {
		now := m.one("ada")
		return now.id != d.id && now.far != nil && now.far.Begun && now.spec.ClaudeAccount == "newest"
	})
	if got := m.container("ada", "cat late.go; git branch --show-current"); got != "package late\nagenity/ada\n" {
		t.Errorf("the next one finds %s", got)
	}
}

// Only what the agent has committed goes to the Git server, on a branch where nobody else is. What is in no
// commit is packed for its next folder, but for what looks like a key. The folder itself stays as it is.
func TestTheWorkOfAnAgentIsSaved(t *testing.T) {
	m := newMovers(t)
	own := m.clones("ada")
	write(t, filepath.Join(own, "old.go"), "package old\n")
	write(t, filepath.Join(own, ".gitignore"), "build/\nnode_modules/\n.agenity/\n")
	m.git1(own, "add", ".")
	m.git1(own, "commit", "-qm", "of the agent")
	last := m.git1(own, "rev-parse", "HEAD")
	write(t, filepath.Join(own, "staged.go"), "package staged\n")
	m.git1(own, "add", "staged.go")
	write(t, filepath.Join(own, "staged.go"), "package staged // and more\n")
	write(t, filepath.Join(own, "a name with\nall in it"), "x")
	write(t, filepath.Join(own, "deploy", "server.pem"), "a key")
	write(t, filepath.Join(own, ".env.example"), "KEY=\n")
	write(t, filepath.Join(own, "build", "out"), "x")
	write(t, filepath.Join(own, "node_modules", "one.js"), "x")
	write(t, filepath.Join(own, ".agenity", "state.md"), "what is open\n")
	if err := os.Remove(filepath.Join(own, "old.go")); err != nil {
		t.Fatal(err)
	}
	// Whatever the agent wrote into the settings of its repository, none of it runs.
	m.git1(own, "config", "filter.evil.clean", "touch "+m.bin+"/ran")
	write(t, filepath.Join(own, ".git", "info", "attributes"), "* filter=evil\n")
	for _, hook := range []string{"pre-push", "post-checkout", "reference-transaction"} {
		write(t, filepath.Join(own, ".git", "hooks", hook), "#!/bin/sh\ntouch "+m.bin+"/ran\nexit 1\n")
		if err := os.Chmod(filepath.Join(own, ".git", "hooks", hook), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	before, index := m.git1(own, "status", "--porcelain=v1", "--branch"), m.git1(own, "ls-files", "--stage")
	_ = os.Remove(filepath.Join(m.bin, "ran")) // by this git, which has the settings
	info := &SessionInfo{Name: "ada", Cwd: own, folder: folder{at: own, real: own}}
	save := func(o saveOrder) (savedWork, error) {
		o.Address, o.User, o.Password = m.git, "ada", gitPassword
		return m.r.saves(info, o)
	}

	saved, err := save(saveOrder{Own: true, Branches: []string{"agenity/ada", "agenity/ada-2"}})
	if err != nil || saved.branch != "agenity/ada" || saved.head != last || m.git1(m.bare, "rev-parse", "agenity/ada") != last {
		t.Fatalf("saved is %+v, %v, and the last commit %s", saved, err, last)
	}
	p, err := m.r.packs(info, packOrder{alone: true, most: mostLuggage})
	if err != nil {
		t.Fatal(err)
	}
	if p.head != last || !p.unfinished || p.kept == nil || !slices.Equal(p.left, []string{"deploy/server.pem", "build/"}) || !slices.Equal(p.made, []string{"node_modules/"}) {
		t.Errorf("packed is %+v", p)
	}
	if is, err := os.Stat(m.r.luggageAt(p.kept)); err != nil || is.Mode().Perm() != 0o600 {
		t.Errorf("the luggage: %v %v", is, err)
	}
	next := m.clones("next")
	m.git1(next, "switch", "-qc", "agenity/ada", "origin/agenity/ada")
	if err := m.r.laysHere(next, t.TempDir(), p.kept); err != nil {
		t.Fatal(err)
	}
	if got := m.git1(next, "status", "--porcelain=v1"); got != "D old.go\nAM staged.go\n?? .env.example\n?? \"a name with\\nall in it\"" {
		t.Errorf("in its next folder is %s", got)
	}
	for name, want := range map[string]string{"staged.go": "package staged // and more\n", ".agenity/state.md": "what is open\n"} {
		if b, err := os.ReadFile(filepath.Join(next, name)); err != nil || string(b) != want {
			t.Errorf("%s is %q %v", name, b, err)
		}
	}
	if got := m.git1(next, "show", ":staged.go"); got != "package staged" {
		t.Errorf("staged is %s", got)
	}
	if got := m.git1(next, "for-each-ref", "refs/agenity", "refs/stash"); got != "" {
		t.Errorf("there is left %s", got)
	}
	if isThere(filepath.Join(m.bin, "ran")) {
		t.Error("a program of the settings ran")
	}
	if now := m.git1(own, "status", "--porcelain=v1", "--branch"); now != before || m.git1(own, "ls-files", "--stage") != index {
		t.Errorf("the folder was %s and is %s", before, now)
	}

	// Where the branch has moved on, nothing is laid over the newer work.
	later := m.clones("later")
	m.git1(later, "switch", "-qc", "agenity/ada", "origin/agenity/ada")
	write(t, filepath.Join(later, "staged.go"), "package staged // and done\n")
	m.git1(later, "add", "staged.go")
	m.git1(later, "commit", "-qm", "newer")
	if err := m.r.laysHere(later, t.TempDir(), p.kept); err != nil {
		t.Fatal(err)
	}
	if got := m.git1(later, "status", "--porcelain=v1"); got != "" || m.git1(later, "show", "stash@{0}:staged.go") != "package staged // and more" {
		t.Errorf("over newer work it lays %s", got)
	}

	// Somebody else's work is on that branch: nothing is forced, and the next name is taken.
	other := m.clones("other")
	m.git1(other, "commit", "-q", "--allow-empty", "-m", "of somebody else")
	m.git1(other, "push", "-qf", "file://"+m.bare, "HEAD:refs/heads/agenity/ada")
	theirs := m.git1(m.bare, "rev-parse", "agenity/ada")
	if saved, err = save(saveOrder{Branches: []string{"agenity/ada", "agenity/ada-2"}}); err != nil || saved.branch != "agenity/ada-2" || m.git1(m.bare, "rev-parse", "agenity/ada") != theirs {
		t.Errorf("beside the work of somebody else: %+v %v", saved, err)
	}
	// Its own branch is that in the folder, but never the one of all, nor one that another agent has.
	if err := os.RemoveAll(filepath.Join(own, ".git", "hooks")); err != nil {
		t.Fatal(err)
	}
	m.git1(own, "switch", "-q", "-c", "topic")
	if saved, err = save(saveOrder{Own: true, Branches: []string{"agenity/ada-3"}}); err != nil || saved.branch != "topic" {
		t.Errorf("on a branch of its own: %+v %v", saved, err)
	}
	if saved, err = save(saveOrder{Own: true, Taken: []string{"topic"}, Branches: []string{"agenity/ada-3"}}); err != nil || saved.branch != "agenity/ada-3" {
		t.Errorf("on the branch of another one: %+v %v", saved, err)
	}
	o := saveOrder{Address: m.git, User: "ada", Password: "a-wrong-password", Branches: []string{"agenity/ada-4"}}
	if _, err = m.r.saves(info, o); err == nil || strings.Contains(err.Error(), o.Password) {
		t.Errorf("without a login it says %v", err)
	}
	info.Cwd = t.TempDir()
	info.folder = folder{at: info.Cwd, real: info.Cwd}
	if _, err = save(saveOrder{Branches: []string{"agenity/ada-5"}}); err == nil || !strings.Contains(err.Error(), "repository") {
		t.Errorf("without a repository it says %v", err)
	}
	if _, err = m.r.packs(info, packOrder{alone: true, most: mostLuggage}); err == nil || !strings.Contains(err.Error(), "repository") {
		t.Errorf("without a repository nothing can be packed, and it says %v", err)
	}
}

// What an agent started for its work is a process that began some time after its program.
func TestAnAgentWhoseCommandStillRuns(t *testing.T) {
	root := t.TempDir()
	process := func(id int, name string, above, began int) {
		write(t, filepath.Join(root, "proc", fmt.Sprint(id), "stat"), fmt.Sprintf("%d (%s) S %d 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 %d 0 0\n", id, name, above, began))
	}
	process(1, "agenity", 0, 100)
	process(10, "claude", 1, 100_000)
	process(11, "its tools", 10, 100_300)
	process(20, "other", 1, 100_000)
	process(21, "sh", 20, 900_000)
	if runsSomething(root, 10) {
		t.Error("only its tools run")
	}
	process(12, "a (strange) name", 11, 500_000)
	if !runsSomething(root, 10) {
		t.Error("a server that it started runs, and nobody sees it")
	}
	if runsSomething(root, 99) {
		t.Error("nothing is known of it")
	}
}
