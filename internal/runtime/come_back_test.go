package runtime

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// place is what outlives a daemon: the state folder, the database, the accounts
// and a claude that notes how it was started. NAME.asks is what it asks a person
// before its prompt. NAME.notes is the conversation that it notes, and where.
type place struct {
	t      *testing.T
	state  string
	folder string
	db     string
	store  *sqlite.Store
	bin    string

	programs map[string]string // in bin, see program
}

// program puts a stand-in into bin, and the next daemon leaves it as it is: the programs of an image do not change
// when Agenity is started again. It is done in one step, because an agent can be starting it just now, and a file that
// is being written cannot be started.
func (p *place) program(name, text string) {
	p.t.Helper()
	at := filepath.Join(p.bin, name)
	write(p.t, at+".new", text)
	if err := errors.Join(os.Chmod(at+".new", 0o755), os.Rename(at+".new", at)); err != nil {
		p.t.Fatal(err)
	}
	if p.programs == nil {
		p.programs = map[string]string{}
	}
	p.programs[name] = text
}

var quickPace = pace{
	steady: time.Minute, quiet: 40 * time.Millisecond, settle: 4 * time.Second,
	pauses: []time.Duration{20 * time.Millisecond}, memory: 20 * time.Millisecond, grows: 20 * time.Millisecond, grace: 20 * time.Millisecond,
	apart: 10 * time.Millisecond, team: 20 * time.Second, again: time.Minute,
	calm: time.Hour, late: time.Hour, // what an agent hears of others is in nobody_waits_linux_test.go
}

func newPlace(t *testing.T) *place {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CHEPHERD_DEFAULT_MODEL", "")
	p := &place{t: t, state: t.TempDir(), folder: t.TempDir(), db: filepath.Join(t.TempDir(), "test.db"), bin: t.TempDir()}
	signedIn(t, p.state, "work")
	signedIn(t, p.state, "newest")
	store, err := sqlite.NewStore(context.Background(), p.db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	p.store = store
	return p
}

// asItIs keeps the database and the files beside it as they are at this moment, and what it gives back gives them to the next daemon. So the one of now
// can be ended after that, and what it does until then is what a daemon that was killed would never have done. When it only lived on, the next one
// had the same database, and what the old one still wrote there counted for a kill.
func (p *place) asItIs() (next func()) {
	p.t.Helper()
	type file struct {
		has []byte
		at  time.Time
	}
	files := func() map[string]file {
		all := map[string]file{}
		entries, err := os.ReadDir(p.state)
		ok(p.t, err)
		for _, e := range entries {
			if e.Type().IsRegular() {
				b, err := os.ReadFile(filepath.Join(p.state, e.Name()))
				ok(p.t, err)
				is, err := e.Info()
				ok(p.t, err)
				all[e.Name()] = file{b, is.ModTime()}
			}
		}
		return all
	}
	db := filepath.Join(p.t.TempDir(), "test.db")
	from, err := sql.Open("sqlite", p.db)
	ok(p.t, err)
	_, err = from.Exec("PRAGMA busy_timeout=5000; VACUUM INTO '" + db + "'")
	ok(p.t, err)
	ok(p.t, from.Close())
	were := files()
	return func() {
		p.t.Helper()
		for name := range files() {
			if _, was := were[name]; !was {
				ok(p.t, os.Remove(filepath.Join(p.state, name)))
			}
		}
		for name, f := range were {
			ok(p.t, os.WriteFile(filepath.Join(p.state, name), f.has, 0o600))
			ok(p.t, os.Chtimes(filepath.Join(p.state, name), f.at, f.at))
		}
		store, err := sqlite.NewStore(context.Background(), db)
		ok(p.t, err)
		p.t.Cleanup(func() { _ = store.Close() })
		p.db, p.store = db, store
	}
}

// killed ends a daemon without a word: what it still does goes to a database and to files that nobody reads any more.
func (p *place) killed(r *Runtime) {
	p.t.Helper()
	next := p.asItIs()
	r.Shutdown(10 * time.Second)
	next()
}

// daemon is a new daemon there. One that ran before lives on beside it, on the same database: that is good for a look at what is stored, and it is no
// kill. See killed.
func (p *place) daemon() *Runtime {
	p.t.Helper()
	r := withFakeClaude(p.t, p.state, p.store)
	// In one write, so that the lines of two do not mix. A file says how it ends.
	p.program("claude", cmp.Or(p.programs["claude"], asClaude+`printf '%s|%s|git=%s asks after %s min\n' "$CHEPHERD_AGENT_NAME" "$(echo "$*" | tr '\n' ' ')" "$GITHUB_TOKEN" "$CLAUDE_CODE_RESUME_THRESHOLD_MINUTES" >> `+p.bin+`/starts
[ -f "`+p.bin+`/$CHEPHERD_AGENT_NAME.notes" ] && { read -r talk at < "`+p.bin+`/$CHEPHERD_AGENT_NAME.notes"; ln -sfn "$(echo "$*" | sed -n 's/.*ln -sfn \([0-9a-f-]*\).*/\1/p')/$talk" "$at"; }
[ -f "`+p.bin+`/$CHEPHERD_AGENT_NAME.ends" ] && { cat "`+p.bin+`/$CHEPHERD_AGENT_NAME.ends"; exit 7; }
[ -f "`+p.bin+`/$CHEPHERD_AGENT_NAME.asks" ] && { cat "`+p.bin+`/$CHEPHERD_AGENT_NAME.asks"; read -r line; printf '%s: answer %s\n' "$CHEPHERD_AGENT_NAME" "$line" >> `+p.bin+`/heard; sleep 1; }
echo ready
echo 'bypass permissions on'
while read -r line; do
	printf '%s: %s\n' "$CHEPHERD_AGENT_NAME" "$line" >> `+p.bin+`/heard
	[ "$line" = /exit ] && exit 0
	[ "$line" = crash ] && exit 7
done
`))
	p.t.Setenv("PATH", p.bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	r.pace = quickPace
	r.memory = func() memoryLeft { return memoryLeft{} }
	return r
}

func (p *place) start(r *Runtime, spec SpawnSpec) *SessionInfo {
	p.t.Helper()
	if spec.AgentSlug == "" {
		spec.AgentSlug = "claude-code"
	}
	if spec.Cwd == "" {
		spec.Cwd = p.folder
	}
	info, s, err := r.Spawn(spec)
	if err != nil {
		p.t.Fatal(err)
	}
	until(p.t, spec.Name+" is ready", func() bool { return strings.Contains(string(s.RingSnapshot()), "ready") })
	return info
}

// talked gives the agent a conversation, as the first message does.
func (p *place) talked(info *SessionInfo) {
	p.t.Helper()
	if _, err := uuid.Parse(info.ClaudeUUID); err != nil {
		p.t.Fatalf("the conversation of %s is %q", info.Name, info.ClaudeUUID)
	}
	write(p.t, filepath.Join(talkDirs(info.AgentHomeDir, info.Cwd, info.folder)[0], info.ClaudeUUID+".jsonl"), "{}\n")
}

func (p *place) lines(file, name, between string) (out []string) {
	b, _ := os.ReadFile(filepath.Join(p.bin, file))
	for _, line := range strings.Split(string(b), "\n") {
		if rest, ok := strings.CutPrefix(line, name+between); ok {
			out = append(out, rest)
		}
	}
	return out
}

// starts are the arguments of each start of name, once there are n. A program notes
// its start a moment after the daemon knows of it.
func (p *place) starts(name string, n int) []string {
	p.t.Helper()
	until(p.t, fmt.Sprintf("%s was started %d times", name, n), func() bool { return len(p.lines("starts", name, "|")) >= n })
	return p.lines("starts", name, "|")
}

// attempts is how many starts the row of name counts, -1 without one.
func (p *place) attempts(name string) int {
	p.t.Helper()
	rows, err := p.store.DesiredAgents().List(context.Background())
	if err != nil {
		p.t.Fatal(err)
	}
	for _, row := range rows {
		if row.Name == name {
			return row.Attempts
		}
	}
	return -1
}

func (p *place) heard(name string) []string { return p.lines("heard", name, ": ") }

// until waits for what has to come. Its limit is for a computer that has much else to do, and says nothing about how fast it is.
func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for limit := time.Now().Add(time.Minute); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatalf("not within a minute: %s", what)
		}
	}
}

// loop lets the daemon bring its agents back until the test ends.
func loop(t *testing.T, r *Runtime) {
	t.Helper()
	if err := r.LoadAgents(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	bring(t, r)
}

func bring(t *testing.T, r *Runtime) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); r.BringBack(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
}

// comeBack waits until n agents came back and nobody waits.
func comeBack(t *testing.T, r *Runtime, n int) {
	t.Helper()
	loop(t, r)
	until(t, fmt.Sprintf("%d agents are back", n), func() bool { return len(r.Waiting()) == 0 && len(running(r)) == n })
}

func running(r *Runtime) (all []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, info := range r.info {
		all = append(all, info.Name)
	}
	slices.Sort(all)
	return all
}

func waiting(r *Runtime, name string) *ComingBack {
	for _, info := range r.Waiting() {
		if info.Name == name {
			return info.ComingBack
		}
	}
	return nil
}

// types writes a line as a person does, once the start of the agent is over.
func types(t *testing.T, r *Runtime, name, line string) {
	t.Helper()
	s, _ := r.Get(name)
	if s == nil {
		t.Fatalf("%s does not run", name)
	}
	until(t, "the start of "+name+" is over", func() bool { _, starting := answering.Load(s); return !starting })
	if _, err := s.Write([]byte(line + "\r")); err != nil {
		t.Fatal(err)
	}
}

// Whatever ends the daemon, the next one starts what ran, as it was. Who was
// removed, or had a task of its own and is done, stays away.
func TestTheAgentsThatRanComeBack(t *testing.T) {
	for _, end := range []string{"killed", "told to stop"} {
		t.Run(end, func(t *testing.T) {
			p := newPlace(t)
			first := p.daemon()
			first.GitAccess(func(provider string, _ []GitProviderKind) []string {
				return []string{"GITHUB_TOKEN=first-of-" + provider}
			})

			other := t.TempDir()
			if err := os.MkdirAll(filepath.Join(other, "sub"), 0o700); err != nil {
				t.Fatal(err)
			}
			whole := folder{at: other, real: other}
			p.talked(p.start(first, SpawnSpec{Name: "plain"}))
			p.talked(p.start(first, SpawnSpec{
				Name: "rich", Team: "crew", Role: RoleShepherd, Cwd: filepath.Join(other, "sub"), folder: whole, SystemPrompt: "the briefing",
				StatSheet: AgentStatSheet{ModelTier: "claude-opus-4-7"}, ClaudeTokenID: "work", GitAccess: true, GitProvider: "forge",
				AgentArgs: []string{"--effort", "high"}, DisableGraphify: true, RepoURL: "https://example.com/org/repo.git",
			}))
			p.talked(p.start(first, SpawnSpec{Name: "changed", Team: "crew", SystemPrompt: "old"}))
			for _, err := range []error{
				first.Rename(Doer{}, "changed", "renamed"),
				first.Assign("renamed", "others", "reviewer"),
				first.UpdateStatSheet("renamed", AgentStatSheet{ModelTier: "sonnet"}),
				first.Pause("renamed", true),
				first.SetIcon("renamed", "R"),
				first.PokePrompt(Doer{}, "renamed", "new"),
			} {
				if err != nil {
					t.Fatal(err)
				}
			}
			if _, _, err := first.CreateTeam("others", "", ""); err != nil {
				t.Fatal(err)
			}
			if err := first.UpdateTeam("others", "team-2", ""); err != nil {
				t.Fatal(err)
			}
			p.start(first, SpawnSpec{Name: "silent"}) // nobody wrote to it
			p.start(first, SpawnSpec{Name: "crashed"})
			types(t, first, "crashed", "crash")
			p.start(first, SpawnSpec{Name: "left", AgentArgs: []string{"a task"}})
			types(t, first, "left", "/exit")
			p.start(first, SpawnSpec{Name: "stopped"})
			if err := first.Stop("stopped"); err != nil {
				t.Fatal(err)
			}
			until(t, "left is not wanted, crashed has ended", func() bool {
				first.mu.Lock()
				defer first.mu.Unlock()
				info, _ := first.agentLocked("crashed")
				return first.wantedLocked("left") == nil && info != nil && info.Exited
			})
			was := map[string]*SessionInfo{}
			for _, name := range running(first) {
				_, was[name] = first.Get(name)
			}
			if end == "told to stop" {
				first.Shutdown(10 * time.Second)
			} else {
				p.killed(first)
			}

			second := p.daemon()
			second.GitAccess(func(provider string, _ []GitProviderKind) []string {
				return []string{"GITHUB_TOKEN=second-of-" + provider}
			})
			comeBack(t, second, 5)
			if got, want := running(second), []string{"crashed", "plain", "renamed", "rich", "silent"}; !slices.Equal(got, want) {
				t.Fatalf("%v are back, want %v", got, want)
			}
			until(t, "the dashboard shows these five and none of the first daemon", func() bool {
				ids, err := p.store.Sessions().List(context.Background())
				return err == nil && len(ids) == 5
			})
			for name, before := range was {
				_, now := second.Get(name)
				same := func(what string, now, before any) {
					t.Helper()
					if !reflect.DeepEqual(now, before) {
						t.Errorf("%s of %s is %v, was %v", what, name, now, before)
					}
				}
				same("the agent", now.AgentID+now.PVCHandle, before.AgentID+before.PVCHandle)
				same("the team", now.Team, before.Team)
				same("the role", now.Role, before.Role)
				same("the type", now.AgentSlug, before.AgentSlug)
				same("the folder", now.Cwd, before.Cwd)
				same("the mounted folder", now.folder, before.folder)
				same("the home", now.AgentHomeDir, before.AgentHomeDir)
				same("the briefing", now.SystemPrompt, before.SystemPrompt)
				same("the model", now.StatSheet.ModelTier, before.StatSheet.ModelTier) // the rest follows the role
				same("the picked account", now.ClaudeTokenID, before.ClaudeTokenID)
				same("the account", now.ClaudeAccount, before.ClaudeAccount)
				same("the icon", now.Icon, before.Icon)
				same("paused", now.Paused, before.Paused)
				same("the graph", now.GraphifyDisabled, before.GraphifyDisabled)
				same("the repository", now.RepoURL, before.RepoURL)
				same("the conversation", now.ClaudeUUID, before.ClaudeUUID)
				talked := name != "crashed" && name != "silent"
				if !now.CameBack || now.Resumed != talked || (now.Note == "") != talked {
					t.Errorf("%s: came back %v, resumed %v, note %q", name, now.CameBack, now.Resumed, now.Note)
				}
				flag := map[bool]string{true: "--resume ", false: "--session-id "}[talked]
				n := 2
				if name == "renamed" {
					n = 1 // the first one had the old name
				}
				if starts := p.starts(name, n); !strings.Contains(starts[len(starts)-1], flag+before.ClaudeUUID) {
					t.Errorf("%s was started with %s, want %s", name, starts[len(starts)-1], flag+before.ClaudeUUID)
				}
			}
			rich := p.starts("rich", 2)
			for _, want := range []string{"--effort high", "--model claude-opus-4-7", "--append-system-prompt the briefing", "git=second-of-forge", "asks after 5000000 min"} {
				if len(rich) != 2 || !strings.Contains(rich[1], want) {
					t.Errorf("rich has no %q now: %q", want, rich)
				}
			}
			if renamed := p.starts("renamed", 1); len(renamed) != 1 || !strings.Contains(renamed[0], "--model sonnet") || !strings.Contains(renamed[0], "--append-system-prompt new") {
				t.Errorf("renamed was started with %q", renamed)
			}
			if plain := p.starts("plain", 2); strings.Contains(plain[1], "--model") {
				t.Errorf("plain got a model that nobody picked: %s", plain[1])
			}
			for _, m := range second.ListMemberships("renamed", "") {
				if m.TeamName != "team-2" || m.Role != "reviewer" {
					t.Errorf("renamed is %s in %s", m.Role, m.TeamName)
				}
			}
			for _, name := range running(second) {
				if heard := p.heard(name); name != "crashed" && len(heard) > 0 && !strings.HasPrefix(heard[0], "Your updated working") {
					t.Errorf("%s was told %q", name, heard)
				}
			}
			second.mu.Lock()
			for _, d := range second.desired {
				want := 1
				if end == "killed" || d.spec.Name == "crashed" {
					want = 2 // it had not run for long when the first one ended
				}
				if d.attempts != want {
					t.Errorf("%s: %d attempts are counted, want %d", d.spec.Name, d.attempts, want)
				}
			}
			second.mu.Unlock()
		})
	}
}

// Only one starts at a time, and beside others only while there is memory.
func TestTheyComeBackOneAfterAnother(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	for _, name := range []string{"a", "b", "c"} {
		p.start(first, SpawnSpec{Name: name})
	}
	first.Shutdown(10 * time.Second)

	second := p.daemon()
	second.pace.quiet, second.pace.settle = 2*time.Second, 10*time.Second // a start alone takes less, also on a busy machine
	var mu sync.Mutex
	free := int64(oneMore - 1)
	second.memory = func() memoryLeft { mu.Lock(); defer mu.Unlock(); return memoryLeft{known: true, free: free} }
	var at []time.Time
	var order []string
	second.AddSpawnHook(func(_ *session.Session, name string) {
		mu.Lock()
		defer mu.Unlock()
		at, order = append(at, time.Now()), append(order, name)
	})
	if err := second.LoadAgents(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if n := len(second.Waiting()); n != 3 {
		t.Fatalf("%d wait at first, want 3", n)
	}
	if _, _, err := second.Spawn(SpawnSpec{Name: "a", AgentSlug: "claude-code"}); err == nil || !strings.Contains(err.Error(), "is to come back") {
		t.Errorf("somebody else can take the name of one that comes back: %v", err)
	}
	bring(t, second)
	until(t, "b waits for memory", func() bool {
		b := waiting(second, "b")
		return b != nil && b.State == stateWaiting && strings.Contains(b.Reason, "too small for one more agent") && b.NextTry != nil
	})
	if now := running(second); !slices.Equal(now, []string{"a"}) {
		t.Errorf("%v run without memory, want one", now)
	}
	if err := second.Rename(Doer{}, "a", "b"); err == nil {
		t.Error("two agents have the name b")
	}
	mu.Lock()
	free = oneMore
	mu.Unlock()
	until(t, "all are back", func() bool {
		mu.Lock()
		n := len(order)
		mu.Unlock()
		return n == 3 && len(second.Waiting()) == 0
	})
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(order, []string{"a", "b", "c"}) {
		t.Errorf("they started as %v", order)
	}
	for i := 1; i < len(at); i++ {
		if gap := at[i].Sub(at[i-1]); gap < second.pace.quiet/2 {
			t.Errorf("%s started %v after %s", order[i], gap, order[i-1])
		}
	}
}

// One that ends right after its start is tried three times and then shown with the
// reason, until a person starts it.
func TestOneThatCannotComeBackIsShownAndGivenUp(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.start(first, SpawnSpec{Name: "a"})
	first.Shutdown(10 * time.Second)

	write(t, filepath.Join(p.bin, "a.ends"), "\x1b[31mno such\x1b[0m model\r\n\r\n")
	second := p.daemon()
	loop(t, second)
	until(t, "a is given up", func() bool { a := waiting(second, "a"); return a != nil && a.State == stateFailed })
	a := waiting(second, "a")
	if !strings.Contains(a.Reason, "code 7") || !strings.HasSuffix(a.Reason, ": no such model") || a.Attempts != 3 {
		t.Errorf("shown as %+v", a)
	}
	time.Sleep(200 * time.Millisecond)
	if n := len(p.starts("a", 1+maxAttempts)); n != 1+maxAttempts {
		t.Errorf("it was started %d times after the restart, want %d", n-1, maxAttempts)
	}
	if got := second.List(); len(got) != 0 {
		t.Errorf("the list has %+v", got[0])
	}
	if got := second.containerRuntime.(*fakeContainerRuntime).stoppedNames(); !slices.Equal(got, []string{"a", "a", "a"}) {
		t.Errorf("stopped the containers of %v; docker keeps the name of one that ended", got)
	}
	if ids, err := p.store.Sessions().List(context.Background()); err != nil || len(ids) != 0 {
		t.Errorf("the dashboard shows its sessions too: %v %v", ids, err)
	}

	// Another restart does not begin again with it.
	third := p.daemon()
	loop(t, third)
	if a := waiting(third, "a"); a == nil || a.State != stateFailed || !strings.Contains(a.Reason, "code 7") || strings.Contains(a.Reason, "model") {
		t.Errorf("after one more restart it is %+v; what it printed is not to be kept", a)
	}
	if err := os.Remove(filepath.Join(p.bin, "a.ends")); err != nil {
		t.Fatal(err)
	}
	if _, err := third.Start("nobody"); err == nil {
		t.Error("nobody was started")
	}
	if _, err := third.Start("a"); err != nil {
		t.Fatal(err)
	}
	if _, err := third.Start("a"); err == nil || !strings.Contains(err.Error(), "runs already") {
		t.Errorf("started twice: %v", err)
	}
	if waiting(third, "a") != nil || !slices.Equal(running(third), []string{"a"}) {
		t.Error("a person cannot start it")
	}
	if n := p.attempts("a"); n != 1 {
		t.Errorf("a person started it, and %d starts are counted", n)
	}
}

// An agent that takes the daemon with it does so three times at most: the start is
// counted before the process is there.
func TestOneThatEndsTheDaemonIsGivenUp(t *testing.T) {
	p := newPlace(t)
	p.start(p.daemon(), SpawnSpec{Name: "a"})
	for n := 1; n <= maxAttempts; n++ {
		// Each of these daemons is gone before the agent is steady.
		if n == 1 {
			continue // the first start counts too
		}
		comeBack(t, p.daemon(), 1)
	}
	last := p.daemon()
	loop(t, last)
	if a := waiting(last, "a"); a == nil || a.State != stateFailed || !strings.Contains(a.Reason, "Agenity ended") {
		t.Errorf("it is %+v", a)
	}
	if n := len(p.starts("a", maxAttempts)); n != maxAttempts {
		t.Errorf("it was started %d times, want %d", n, maxAttempts)
	}
}

// Of two that were both started twice, one may have ended the daemon. The last start
// of each is alone, so that the other one is not given up with it.
func TestTheLastStartIsWatchedAlone(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.start(first, SpawnSpec{Name: "a"})
	p.start(first, SpawnSpec{Name: "b"})
	first.mu.Lock()
	for _, d := range first.desired {
		d.attempts = maxAttempts - 1
		first.saveLocked(d)
	}
	first.mu.Unlock()
	second := p.daemon()
	second.pace.steady = 2 * time.Second // a busy machine takes one for a start
	comeBack(t, second, 2)
	_, a := second.Get("a")
	_, b := second.Get("b")
	if between := b.CreatedAt.Sub(a.CreatedAt).Abs(); between < second.pace.steady {
		t.Errorf("the second one started %s after the first, want at least %s", between, second.pace.steady)
	}
}

// The others do not pay for it: on its last attempt an agent runs alone until it is
// known that it does no harm.
func TestTheOthersComeBackWithoutTheOneThatEndsTheDaemon(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.start(first, SpawnSpec{Name: "bad"})
	p.start(first, SpawnSpec{Name: "good"})
	for round := 1; ; round++ {
		if round > maxAttempts+1 {
			t.Fatal("bad is not given up")
		}
		next := p.daemon()
		next.pace.steady = 300 * time.Millisecond
		ended := make(chan struct{})
		next.AddSpawnHook(func(_ *session.Session, name string) {
			if name == "bad" { // now this daemon does nothing any more
				next.mu.Lock()
				next.stopping, next.desiredRepo = true, nil
				next.mu.Unlock()
				close(ended)
			}
		})
		loop(t, next)
		until(t, "bad starts or is given up", func() bool {
			select {
			case <-ended:
				return true
			default:
				bad := waiting(next, "bad")
				return bad != nil && bad.State == stateFailed && slices.Equal(running(next), []string{"good"})
			}
		})
		if waiting(next, "bad") != nil {
			break
		}
	}
	if n := len(p.starts("bad", maxAttempts)); n != maxAttempts {
		t.Errorf("bad was started %d times, want %d", n, maxAttempts)
	}
	// It was started before bad where bad had more attempts, though bad is older.
	if n := len(p.starts("good", 3)); n != 3 {
		t.Errorf("good was started %d times, want 3", n)
	}
}

type watching struct {
	AgentSpawner
	look func()
}

func (w watching) Spawn(ctx context.Context, req SpawnRequest) (*SpawnArtifact, error) {
	if ofAnAgent(req.Name) {
		w.look()
	}
	return w.AgentSpawner.Spawn(ctx, req)
}

// The start is counted before the process is there. One that ran for a while begins
// to count anew.
func TestTheAttemptsAreForgottenAfterAWhile(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	first.pace.steady = 50 * time.Millisecond
	first.spawner = watching{first.spawner, func() {
		rows, err := p.store.DesiredAgents().List(context.Background())
		if err != nil || len(rows) != 1 || rows[0].Attempts != 1 || rows[0].ConversationID == "" {
			t.Errorf("before the process: %d rows, %v", len(rows), err)
		}
	}}
	p.start(first, SpawnSpec{Name: "a"})
	until(t, "the row counts none", func() bool {
		rows, err := p.store.DesiredAgents().List(context.Background())
		return err == nil && len(rows) == 1 && rows[0].Attempts == 0
	})
}

// Without an account that works nobody is given up: they wait, and come back by
// themselves once there is one.
func TestTheyWaitForAnAccount(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.start(first, SpawnSpec{Name: "a"})
	first.Shutdown(10 * time.Second)

	signedOut(t, p.state, "newest")
	second := p.daemon()
	loop(t, second)
	until(t, "it was tried a few times", func() bool {
		second.mu.Lock()
		defer second.mu.Unlock()
		return second.wantedLocked("a").tries > maxAttempts+1
	})
	if a := waiting(second, "a"); a == nil || a.State == stateFailed || a.Reason != `the account "ann@example.org" needs a new sign-in. Sign in again in the dashboard` {
		t.Errorf("it is %+v", a)
	}
	signedIn(t, p.state, "newest")
	until(t, "a is back", func() bool { return len(second.Waiting()) == 0 && len(running(second)) == 1 })
	if n := len(p.starts("a", 2)); n != 2 {
		t.Errorf("%d starts, want 2", n)
	}
}

// The Claude sign-in ended, and then the daemon: the page still says why nobody answers and
// since when, and with a new sign-in the question that was open is answered.
func TestAQuestionStaysOpenWhileTheyWaitForAnAccount(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	hour := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	at := func(line string, minutes int) string {
		return fmt.Sprintf(line, hour.Add(time.Duration(minutes)*time.Minute).Format(time.RFC3339Nano)) + "\n"
	}
	for name, talk := range map[string]string{
		"asked": at(realAnswer, 0) + at(question, 5) + at(ended, 5),
		"done":  at(question, 0) + at(realAnswer, 1),
	} {
		info := p.start(first, SpawnSpec{Name: name})
		p.talked(info)
		write(t, filepath.Join(talkDirs(info.AgentHomeDir, info.Cwd, info.folder)[0], info.ClaudeUUID+".jsonl"), talk)
	}
	first.Shutdown(10 * time.Second)

	signedOut(t, p.state, "newest")
	second := p.daemon()
	loop(t, second)
	halts := func() map[string]*Halt {
		all := map[string]*Halt{}
		for _, info := range second.Waiting() {
			if info.Halt != nil && info.ComingBack != nil {
				all[info.Name] = info.Halt
			}
		}
		return all
	}
	until(t, "both say that the sign-in has ended", func() bool { return len(halts()) == 2 })
	for name, h := range halts() {
		if h.Kind != HaltSignIn || h.Answered == nil || (name == "asked") != h.Answered.Equal(hour) {
			t.Errorf("%s: %+v, answered %v; asked answered at %v", name, h, h.Answered, hour)
		}
	}
	for range 40 { // also while it is tried again: the page would close its dialog
		if n := len(halts()); n != 2 {
			t.Fatalf("%d say it now, want 2 all the time", n)
		}
		time.Sleep(5 * time.Millisecond)
	}
	wantLabels(t, second, "work=ann@example.org", "newest=ann@example.org*")
	signedIn(t, p.state, "newest")
	until(t, "both are back", func() bool { return len(second.Waiting()) == 0 && len(running(second)) == 2 })
	until(t, "the one with an open question is told", func() bool { return len(p.heard("asked")) > 0 })
	time.Sleep(300 * time.Millisecond)
	if got := p.heard("asked"); len(got) != 1 || !strings.Contains(got[0], claudeIsBack) {
		t.Errorf("asked was told %q, want once that Claude is back", got)
	}
	if got := p.heard("done"); len(got) != 0 {
		t.Errorf("done was told %q, want nothing", got)
	}
	for _, info := range second.List() {
		if info.Halt != nil && info.Name == "done" {
			t.Errorf("done still says %+v", info.Halt)
		}
	}
}

// What cannot become right by itself is not tried again and again.
func TestAFolderThatIsGoneIsSaidAtOnce(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	gone := filepath.Join(p.folder, "gone")
	if err := os.Mkdir(gone, 0o700); err != nil {
		t.Fatal(err)
	}
	p.start(first, SpawnSpec{Name: "a", Cwd: gone})
	p.start(first, SpawnSpec{Name: "b"})
	first.Shutdown(10 * time.Second)
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	for name, spec := range map[string]string{"garbled": `{"agent":`, "typeless": `{"agent":"no-such-type","team":"crew","role":"worker","home":"typeless"}`} {
		if err := p.store.DesiredAgents().Change(context.Background(), persistence.DesiredChange{SaveAgents: []*persistence.DesiredAgent{{AgentID: uuid.NewString(), Name: name, Spec: []byte(spec), CreatedAt: time.Now()}}}); err != nil {
			t.Fatal(err)
		}
	}
	second := p.daemon()
	loop(t, second)
	// A person removes each, for good.
	for name, why := range map[string]string{"a": "its folder", "garbled": "cannot be read", "typeless": "unknown agent"} {
		until(t, name+" is given up", func() bool { w := waiting(second, name); return w != nil && w.State == stateFailed })
		if w := waiting(second, name); !strings.Contains(w.Reason, why) {
			t.Errorf("%s is %+v", name, w)
		}
		if err := second.Stop(name); err != nil {
			t.Errorf("not removed: %v", err)
		}
	}
	until(t, "b is back", func() bool { return len(second.Waiting()) == 0 && slices.Equal(running(second), []string{"b"}) })
	comeBack(t, p.daemon(), 1)
}

// As the real one prints it, 2.1.185 and 2.1.357.
const (
	notFound = "\x1b7\x1b[r\x1b8\x1b[?25hNo\x1b[4Gconversation\x1b[17Gfound\x1b[23Gwith\x1b[28Gsession\x1b[36GID:\x1b[40G%s\r\r\n\x1b[?25h\x1b(B\x1bO\x1b[0m\x1b[?1016l\x1b[>4m\x1b[<u\x1b[?25h\x1b7\x1b[r\x1b8"
	inUse    = "\x1b[0m\x1b[31mError: Session ID %s is already in use.\x1b[0m\r\n"
)

// A claude-code that cannot go on with its conversation begins a new one, and says
// so.
func TestAConversationThatIsLostBeginsAnew(t *testing.T) {
	for _, says := range []string{notFound + "\r\nResume this session with:\r\nclaude --resume %s\r\n", inUse} {
		t.Run(says, func(t *testing.T) {
			was, now, why := afterAnError(t, says)
			if !strings.HasSuffix(why, "with code 7: claude-code cannot go on with its conversation; the next start begins a new one") {
				t.Errorf("the person reads %q", why)
			}
			if now.ClaudeUUID == was.ClaudeUUID || now.Resumed || !strings.Contains(now.Note, "began anew") {
				t.Errorf("it goes on with %q (was %q), resumed %v, note %q", now.ClaudeUUID, was.ClaudeUUID, now.Resumed, now.Note)
			}
		})
	}
}

// The screen of an agent shows its earlier conversation too, and the words of podman
// or docker. A sentence in there that only looks alike takes no conversation away.
func TestAnyOtherSentenceKeepsTheConversation(t *testing.T) {
	const another = "0b8f6a7e-3f0e-4c64-9d2c-8f3f4f1c2a10"
	for reads, says := range map[string]string{
		"Port 3000 is already in use, so the server ends.":                                 "",
		`docker: Conflict. The container name "/a" is already in use by container "2f1c".`: "",
		"No conversation found with session ID: " + another:                                strings.ReplaceAll(notFound, "%s", another),
		"Error: Session ID " + another + " is already in use.":                             strings.ReplaceAll(inUse, "%s", another),
	} {
		t.Run(reads, func(t *testing.T) {
			was, now, why := afterAnError(t, cmp.Or(says, reads))
			if !strings.HasSuffix(why, "with code 7: "+reads) {
				t.Errorf("the person reads %q", why)
			}
			if now.ClaudeUUID != was.ClaudeUUID || !now.Resumed || now.Note != "" {
				t.Errorf("it goes on with %q (was %q), resumed %v, note %q", now.ClaudeUUID, was.ClaudeUUID, now.Resumed, now.Note)
			}
		})
	}
}

// afterAnError is an agent before a restart of the daemon, and after it when its
// first start printed says, with its ID for %s, and ended with an error. why is what
// the person read meanwhile.
func afterAnError(t *testing.T, says string) (was, now *SessionInfo, why string) {
	t.Helper()
	p := newPlace(t)
	first := p.daemon()
	was = p.start(first, SpawnSpec{Name: "a"})
	p.talked(was)
	first.Shutdown(10 * time.Second)

	ends := filepath.Join(p.bin, "a.ends")
	write(t, ends, strings.ReplaceAll(says, "%s", was.ClaudeUUID)+"\n")
	second := p.daemon()
	second.pace.pauses = []time.Duration{300 * time.Millisecond}
	loop(t, second)
	until(t, "the first try failed", func() bool { a := waiting(second, "a"); return a != nil && a.State == stateWaiting })
	why = waiting(second, "a").Reason
	if err := os.Remove(ends); err != nil {
		t.Fatal(err)
	}
	until(t, "a is back", func() bool { return len(running(second)) == 1 && waiting(second, "a") == nil })
	_, now = second.Get("a")
	flag := map[bool]string{true: "--resume ", false: "--session-id "}[now.Resumed]
	if starts := p.starts("a", 3); len(starts) != 3 || !strings.Contains(starts[2], flag+now.ClaudeUUID) {
		t.Errorf("starts: %q", starts)
	}
	return was, now, why
}

// The ones that a person chose a conversation for, in all ways to say it.
func TestTheConversationAPersonAskedFor(t *testing.T) {
	const id = "0b8f6a7e-3f0e-4c64-9d2c-8f3f4f1c2a10"
	for args, want := range map[string]string{
		"--resume " + id + " --effort high":  id + "|--effort high",
		"--effort high --resume=" + id:       id + "|--effort high",
		"-r " + id:                           id + "|",
		"--session-id " + id:                 id + "|",
		"--resume " + id + " --fork-session": "|",
		"--continue --effort high":           "|--effort high",
		"-c":                                 "|",
		"--resume --effort high":             "|--effort high",
		"--resume some-title":                "|",
	} {
		got, rest, asked := conversationIn(strings.Fields(args))
		if !asked || got+"|"+strings.Join(rest, " ") != want {
			t.Errorf("%s: %q %q %v, want %q", args, got, rest, asked, want)
		}
	}
	if id, rest, asked := conversationIn([]string{"--effort", "high"}); asked || id != "" || len(rest) != 2 {
		t.Errorf("nobody asked: %q %q %v", id, rest, asked)
	}

	p := newPlace(t)
	first := p.daemon()
	info := p.start(first, SpawnSpec{Name: "a", AgentArgs: []string{"--resume", id, "--effort", "high"}})
	if info.ClaudeUUID != id || strings.Contains(p.starts("a", 1)[0], "--session-id") || !strings.Contains(p.starts("a", 1)[0], "asks after  min") {
		t.Errorf("it has %q and was started with %q", info.ClaudeUUID, p.starts("a", 1))
	}
	p.talked(info)
	second := p.daemon()
	comeBack(t, second, 1)
	if starts := p.starts("a", 2); strings.Count(starts[1], id) != 1 || !strings.Contains(starts[1], "--resume "+id) || !strings.Contains(starts[1], "--effort high") || !strings.Contains(starts[1], "asks after 5000000 min") {
		t.Errorf("it came back with %q", starts[1])
	}
}

// A person can switch it off. Then nobody comes back by itself, and each can be
// started or replaced.
func TestTheSwitch(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.talked(p.start(first, SpawnSpec{Name: "a"}))
	p.start(first, SpawnSpec{Name: "b"})
	first.Shutdown(10 * time.Second)

	second := p.daemon()
	if err := second.LoadAgents(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "b"} {
		if w := waiting(second, name); w == nil || w.State != stateOff || second.ComesBack(name) {
			t.Errorf("%s is %+v", name, w)
		}
	}
	if info, err := second.Start("a"); err != nil || !info.Resumed {
		t.Errorf("a person cannot start it: %+v %v", info, err)
	}
	// A new one takes the place of b only once it runs.
	good := second.spawner
	second.spawner = failing{good, errors.New("no process can be started")}
	for _, agent := range []string{"claude-code", "no-such-type"} {
		if _, _, err := second.Spawn(SpawnSpec{Name: "b", AgentSlug: agent}); err == nil {
			t.Fatal("started")
		}
		rows, err := p.store.DesiredAgents().List(context.Background())
		if w := waiting(second, "b"); w == nil || w.State != stateOff || err != nil || len(rows) != 2 {
			t.Errorf("after a new b (%s) that did not start the old one is %+v, with %d rows, %v", agent, w, len(rows), err)
		}
	}
	second.spawner = good
	since := func() time.Time {
		second.mu.Lock()
		defer second.mu.Unlock()
		return second.wantedLocked("b").nameSince()
	}
	was := since()
	if info := p.start(second, SpawnSpec{Name: "b"}); info.CameBack {
		t.Errorf("a new b came back")
	}
	if now := since(); !now.Equal(was) { // it goes on under the name, in the same place
		t.Errorf("it has the name since %v, and not since %v", now, was)
	}
	if n := len(second.Waiting()); n != 0 {
		t.Errorf("%d still wait", n)
	}
	rows, err := p.store.DesiredAgents().List(context.Background())
	if err != nil || len(rows) != 2 {
		t.Errorf("%d rows, %v, want 2", len(rows), err)
	}
}

// A shepherd that came back is not poked by the daemon: that would ask the model
// something which nobody wants to know. Once somebody writes to it, its rounds go on.
func TestAShepherdThatCameBackWaitsForAWord(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.start(first, SpawnSpec{Name: "s", Role: RoleShepherd, Team: "crew"})
	second := p.daemon()
	went := make(chan struct{})
	second.ShepherdLoop("s", func(*session.Session) { close(went) })
	comeBack(t, second, 1)
	s, _ := second.Get("s")
	if _, err := s.Write([]byte("\x1b[?1;2c")); err != nil { // a terminal answers what it is asked
		t.Fatal(err)
	}
	select {
	case <-went:
		t.Error("its rounds go on before anybody wrote")
	case <-time.After(300 * time.Millisecond):
	}
	types(t, second, "s", "hello")
	select {
	case <-went:
	case <-time.After(10 * time.Second):
		t.Error("its rounds do not go on")
	}
}

// Only a shepherd that had rounds goes on with them: a restart begins nothing that
// nobody asked for.
func TestAShepherdWithoutRoundsGetsNone(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	for _, name := range []string{"quiet", "looks", "late"} {
		p.start(first, SpawnSpec{Name: name, Role: RoleShepherd, Team: "crew"})
	}
	s, _ := first.Get("looks")
	first.BootstrapShepherd(s, "looks")
	second := p.daemon()
	if err := second.LoadAgents(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	comes := func(name string) {
		if _, err := second.Start(name); err != nil {
			t.Fatal(err)
		}
	}
	comes("quiet")
	comes("looks")
	rounds := func() int { second.mu.Lock(); defer second.mu.Unlock(); return len(second.spawnHooks) }
	types(t, second, "quiet", "hello")
	time.Sleep(300 * time.Millisecond)
	if n := rounds(); n != 0 {
		t.Errorf("%d have rounds, and none that had them was written to", n)
	}
	types(t, second, "looks", "hello")
	until(t, "the other one goes on with its rounds", func() bool { return rounds() == 1 })
	// It looks at an agent that is new, not at one that came back.
	comes("late")
	p.start(second, SpawnSpec{Name: "new"})
	until(t, "it is told of the new one", func() bool { return strings.Contains(strings.Join(p.heard("looks"), " "), `"new"`) })
	if heard := strings.Join(p.heard("looks"), " "); strings.Contains(heard, `"late"`) {
		t.Errorf("it was told %s", heard)
	}
}

// Somebody presses Remove again and again while the agent starts. Once that says
// done, the next daemon does not start the agent either.
func TestAStopWhileTheStartEnds(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	good := r.spawner
	r.spawner = watching{good, func() {
		_, start := r.Start("a")
		for what, err := range map[string]error{"stop": r.Stop("a"), "start": start} {
			if !errors.Is(err, ErrBusy) {
				t.Errorf("a %s while it starts: %v", what, err)
			}
		}
	}}
	p.start(r, SpawnSpec{Name: "a"})
	if err := r.Stop("a"); err != nil {
		t.Fatal(err)
	}
	r.spawner = good
	for n := range 40 {
		started := make(chan error, 1)
		go func() {
			_, _, err := r.Spawn(SpawnSpec{Name: "a", AgentSlug: "claude-code", Cwd: p.folder})
			started <- err
		}()
		until(t, "it is stopped", func() bool {
			for range 1000 {
				if r.Stop("a") == nil {
					return true
				}
			}
			return false
		})
		if err := <-started; err != nil {
			t.Fatal(err)
		}
		if rows, err := p.store.DesiredAgents().List(context.Background()); err != nil || len(rows) != 0 || len(running(r)) != 0 {
			t.Fatalf("round %d: %d rows, %v, %v run", n, len(rows), err, running(r))
		}
		r.mu.Lock()
		left := len(r.credentials)
		r.mu.Unlock()
		if left != 0 {
			t.Fatalf("round %d: its credential still works", n)
		}
	}
}

// Nothing that is stored holds a token.
func TestNoTokenIsKept(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	r.GitAccess(func(string, []GitProviderKind) []string { return []string{"GITHUB_TOKEN=SECRET-git"} })
	p.start(r, SpawnSpec{Name: "a", GitAccess: true, GitProvider: "gitea:https://me:SECRET-id@example.com", RepoURL: "https://me:SECRET-url@example.com/org/repo?token=SECRET-query", Env: []string{"X=SECRET-env"}})
	p.start(r, SpawnSpec{Name: "b", AgentArgs: []string{"--effort", "high", "--api-key", "SECRET-arg"}})
	db, err := sql.Open("sqlite", "file:"+p.db)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var all string
	if err := db.QueryRow(`SELECT group_concat(agent_id || name || spec_json || conversation_id || last_error) FROM desired_agents`).Scan(&all); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(all, "SECRET") || !strings.Contains(all, "https://example.com/org/repo") {
		t.Errorf("stored: %s", all)
	}

	// An agent that would come back changed does not: it says why.
	second := p.daemon()
	loop(t, second)
	until(t, "a is back, b is given up", func() bool {
		b := waiting(second, "b")
		return b != nil && b.State == stateFailed && slices.Equal(running(second), []string{"a"})
	})
	if b := waiting(second, "b"); !strings.Contains(b.Reason, "they may hold a key or a task") {
		t.Errorf("b is %+v", b)
	}
}

// Only what is known to hold no key and no task is kept.
func TestTheArgumentsThatAreKept(t *testing.T) {
	for args, want := range map[string]bool{
		"":                               true,
		"--effort high --verbose":        true,
		"--model=opus --effort=high":     true,
		"--add-dir /a /b --ide":          true,
		"--allowedTools Read Bash(ls:*)": true,
		"tidy-up":                        false,
		"--effort high tidy-up":          false,
		"--verbose tidy-up":              false,
		"--add-dir=/a tidy-up":           false,
		"--effort":                       false,
		"--effort --verbose":             false,
		"--verbose=x":                    false,
		"--api-key gsk_x":                false,
		"--settings {}":                  false,
		"-p":                             false,
	} {
		if got := kept("claude-code", strings.Fields(args)); got != want {
			t.Errorf("%q: %v, want %v", args, got, want)
		}
	}
	if kept("qwen-code", []string{"--model", "x"}) || !kept("qwen-code", nil) {
		t.Error("nobody knows the arguments of another program")
	}
}

func TestAnAddressWithoutItsPassword(t *testing.T) {
	for address, want := range map[string]string{
		"https://me:pw@example.com/a/b.git": "https://example.com/a/b.git",
		"https://token@example.com/a/b":     "https://example.com/a/b",
		"https://example.com/a/b?t=x#y":     "https://example.com/a/b",
		"ssh://git:pw@example.com:22/a/b":   "ssh://git@example.com:22/a/b",
		"git@example.com:a/b.git":           "git@example.com:a/b.git",
		"https://me:pw%zz@example.com/a/b":  "https://example.com/a/b",
		"github:https://me:pw@example.com":  "github:https://example.com",
		"https://example.com/@a/b/":         "https://example.com/@a/b/",
		"":                                  "",
	} {
		if got := withoutPassword(address); got != want {
			t.Errorf("%s: %q, want %q", address, got, want)
		}
	}
}

// Restart goes on with the conversation, and keeps how the agent was started and what was
// changed since.
func TestARestartKeepsTheAgent(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	r.GitAccess(func(provider string, _ []GitProviderKind) []string { return []string{"GITHUB_TOKEN=for-" + provider} })
	was := p.start(r, SpawnSpec{Name: "a", SystemPrompt: "the briefing", StatSheet: AgentStatSheet{ModelTier: "claude-opus-4-7"}, GitAccess: true, GitProvider: "forge", AgentArgs: []string{"--effort", "high"}})
	plain := p.start(r, SpawnSpec{Name: "plain"})
	p.talked(was)
	if err := errors.Join(r.SetIcon("a", "A"), r.Pause("a", true)); err != nil {
		t.Fatal(err)
	}
	now, err := r.Restart(Doer{}, "a")
	if err != nil {
		t.Fatal(err)
	}
	if now.AgentID != was.AgentID || now.Icon != "A" || !now.Paused || now.ClaudeUUID != was.ClaudeUUID || !now.Resumed || now.CameBack || now.Note != "" {
		t.Errorf("it is now %+v", now)
	}
	for _, want := range []string{"--effort high", "--model claude-opus-4-7", "--append-system-prompt the briefing", "git=for-forge", "--resume " + was.ClaudeUUID} {
		if got := p.starts("a", 2)[1]; !strings.Contains(got, want) {
			t.Errorf("no %q after the restart: %s", want, got)
		}
	}
	if n := p.attempts("a"); n != 1 {
		t.Errorf("after the restart %d starts are counted", n)
	}
	// One whose container cannot be stopped is started again too.
	r.containerRuntime = stubborn{r.containerRuntime.(*fakeContainerRuntime), "plain"}
	if _, err := r.Restart(Doer{}, "plain"); err != nil {
		t.Fatal(err)
	}
	if got := p.starts("plain", 2)[1]; strings.Contains(got, "--model") {
		t.Errorf("%s was restarted with a model that nobody picked: %s", plain.Name, got)
	}
}

// An agent whose account is gone runs on another one, and the person learns which.
func TestAnotherAccountIsNamed(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.talked(p.start(first, SpawnSpec{Name: "a", ClaudeTokenID: "work"}))
	p.talked(p.start(first, SpawnSpec{Name: "b"}))
	first.Shutdown(10 * time.Second)
	if err := first.forgetAccount("work"); err != nil {
		t.Fatal(err)
	}
	second := p.daemon()
	comeBack(t, second, 2)
	_, a := second.Get("a")
	_, b := second.Get("b")
	if a.ClaudeAccount != "newest" || !a.Resumed || !strings.Contains(a.Note, "runs on the account \"ann@example.org\" now, because the account work is not here any more") {
		t.Errorf("a runs on %s, and its note says %q", a.ClaudeAccount, a.Note)
	}
	if b.Note != "" {
		t.Errorf("b kept its account, and its note says %q", b.Note)
	}
	if events := strings.Join(noted(second, "agent_came_back"), "\n"); !strings.Contains(events, "account work") {
		t.Errorf("the events say %q", events)
	}
}

// A restart whose start fails does not lose the agent.
func TestARestartThatFailsIsTriedAgain(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	p.start(r, SpawnSpec{Name: "a"})
	bad := errors.New("no process can be started")
	good := r.spawner
	r.comeBack = true
	r.spawner = failing{good, bad}
	if _, err := r.Restart(Doer{}, "a"); !errors.Is(err, bad) {
		t.Fatalf("restart: %v", err)
	}
	if a := waiting(r, "a"); a == nil || a.State != stateWaiting || !strings.Contains(a.Reason, bad.Error()) {
		t.Errorf("a is %+v", a)
	}
	r.spawner = good
	bring(t, r)
	until(t, "a is back", func() bool { return slices.Equal(running(r), []string{"a"}) })

	// One that never ran is not wanted: whoever started it was told.
	r.mu.Lock()
	r.spawner = failing{good, bad}
	r.mu.Unlock()
	if _, _, err := r.Spawn(SpawnSpec{Name: "new", AgentSlug: "claude-code"}); !errors.Is(err, bad) {
		t.Fatalf("start: %v", err)
	}
	if _, _, err := r.Spawn(SpawnSpec{Name: "new", AgentSlug: "no-such-type"}); err == nil {
		t.Fatal("started")
	}
	rows, _ := p.store.DesiredAgents().List(context.Background())
	if waiting(r, "new") != nil || len(rows) != 1 {
		t.Errorf("a new agent that did not start is kept: %d rows", len(rows))
	}
}

type failing struct {
	AgentSpawner
	err error
}

func (f failing) Spawn(context.Context, SpawnRequest) (*SpawnArtifact, error) {
	return nil, f.err
}

// A handoff moves the conversation: afterwards one agent has it, and the source is
// not wanted. A rename in the middle of it is refused, so that the source which is
// stopped is the one that has the conversation.
func TestAHandoffLeavesOneAgentOnTheConversation(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	a := p.start(r, SpawnSpec{Name: "a"})
	b := p.start(r, SpawnSpec{Name: "b", Cwd: t.TempDir(), StatSheet: AgentStatSheet{ModelTier: "sonnet"}, AgentArgs: []string{"--verbose", "tidy up"}})
	if _, err := r.Handoff(Doer{}, "a", "b"); err == nil || !strings.Contains(err.Error(), "no conversation") {
		t.Fatalf("a handoff of nothing: %v", err)
	}
	if _, err := r.Handoff(Doer{}, "a", "a"); err == nil {
		t.Fatal("a took over from itself")
	}
	p.talked(a)
	var renames []error
	whileStopping(r, func() {
		for _, name := range []string{"a", "b"} {
			renames = append(renames, r.Rename(Doer{}, name, name+"-new"))
		}
	})
	r.mu.Lock()
	seen := &noting{DesiredAgentRepository: r.desiredRepo, from: a, to: b}
	r.desiredRepo = seen
	r.mu.Unlock()
	now, err := r.Handoff(Doer{}, "a", "b")
	if err != nil {
		t.Fatal(err)
	}
	if seen.together != 1 || seen.apart != 0 {
		t.Errorf("the conversation moved in %d changes together with the end of a, and in %d apart from it", seen.together, seen.apart)
	}
	whileStopping(r, nil)
	for _, err := range renames {
		if !errors.Is(err, ErrBusy) {
			t.Errorf("a rename during the handoff: %v", err)
		}
	}
	if len(renames) != 4 {
		t.Errorf("%d renames were tried", len(renames))
	}
	if now.ClaudeUUID != a.ClaudeUUID || !now.Resumed || now.AgentID != b.AgentID || !slices.Equal(running(r), []string{"b"}) {
		t.Errorf("%v run, b is %+v", running(r), now)
	}
	// Its own first task does not belong into the conversation of a, and nobody waits
	// there for a person to say whether to go on from a summary.
	if got := p.starts("b", 2); strings.Contains(got[0], "asks after 5") || !strings.Contains(got[1], "asks after 5000000 min") {
		t.Errorf("b was started with %q", got)
	}
	if got := p.starts("b", 2)[1]; !strings.Contains(got, "--resume "+a.ClaudeUUID) || !strings.Contains(got, "--model sonnet") || strings.Contains(got, "tidy up") {
		t.Errorf("b was started with %s", got)
	}
	if !strings.Contains(now.Note, "without the arguments") {
		t.Errorf("the person is told %q", now.Note)
	}
	// claude-code looks in the folder that is named after its own.
	if got := mustRead(t, filepath.Join(b.AgentHomeDir, ".claude/projects", projectDir(b.Cwd), a.ClaudeUUID+".jsonl")); got != "{}\n" {
		t.Errorf("b has %q", got)
	}
	second := p.daemon()
	comeBack(t, second, 1)
	if _, info := second.Get("b"); info == nil || info.ClaudeUUID != a.ClaudeUUID || !info.Resumed {
		t.Errorf("after a restart b is %+v", info)
	}
}

// After a handoff nobody but the target has the conversation. When it ends at once with
// code 0, as podman's client can although the container never ran, it stays in the list
// with the reason, and goes on with that conversation later.
func TestATargetThatEndsBeforeItRanIsWanted(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	loop(t, r)
	a := p.start(r, SpawnSpec{Name: "a"})
	p.start(r, SpawnSpec{Name: "b"})
	p.talked(a)
	claude := filepath.Join(p.bin, "claude")
	works := mustRead(t, claude)
	write(t, claude, asClaude+"echo 'create keyring: Disk quota exceeded'\nexit 0\n")
	if _, err := r.Handoff(Doer{}, "a", "b"); err != nil {
		t.Fatal(err)
	}
	until(t, "b is given up", func() bool { b := waiting(r, "b"); return b != nil && b.State == stateFailed })
	if b := waiting(r, "b"); !strings.Contains(b.Reason, "with code 0: create keyring: Disk quota exceeded") || p.attempts("b") != maxAttempts {
		t.Errorf("b is %+v, %d attempts are saved", b, p.attempts("b"))
	}
	write(t, claude, works)
	now, err := r.Start("b")
	if err != nil {
		t.Fatal(err)
	}
	if now.ClaudeUUID != a.ClaudeUUID || !now.Resumed || !slices.Equal(running(r), []string{"b"}) || p.attempts("a") != -1 {
		t.Errorf("%v run, the row of a is there: %v, b is %+v", running(r), p.attempts("a") != -1, now)
	}
}

// noting counts how the conversation of from moves to the row of to: in one change
// with the end of the row of from, or not.
type noting struct {
	persistence.DesiredAgentRepository
	from, to        *SessionInfo
	together, apart int
	moved           bool
}

func (n *noting) Change(ctx context.Context, change persistence.DesiredChange) error {
	moves := !n.moved && slices.ContainsFunc(change.SaveAgents, func(row *persistence.DesiredAgent) bool {
		return row.AgentID == n.to.AgentID && row.ConversationID == n.from.ClaudeUUID
	})
	switch ends := slices.Contains(change.RemoveAgents, n.from.AgentID); {
	case moves && ends:
		n.together++
	case moves != ends:
		n.apart++
	}
	n.moved = n.moved || moves
	return n.DesiredAgentRepository.Change(ctx, change)
}

type stubborn struct {
	*fakeContainerRuntime
	name string
}

func (s stubborn) StopContainer(name string) error {
	_ = s.fakeContainerRuntime.StopContainer(name)
	if name == s.name {
		return errors.New("the engine does not answer")
	}
	return nil
}

// A source that cannot be stopped may work on beside the target: the person is
// told, in the answer, on the agent and as an event.
func TestASourceThatStillRunsIsNamed(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	a, _ := p.start(r, SpawnSpec{Name: "was-a"}), p.start(r, SpawnSpec{Name: "b"})
	p.talked(a)
	if err := r.Rename(Doer{}, "was-a", "a"); err != nil { // its container keeps the old name
		t.Fatal(err)
	}
	r.containerRuntime = stubborn{r.containerRuntime.(*fakeContainerRuntime), "was-a"}
	now, err := r.Handoff(Doer{}, "a", "b")
	if err != nil {
		t.Fatal(err)
	}
	_, shown := r.Get("b")
	for what, text := range map[string]string{"the answer": now.Note, "the agent": shown.Note, "the event": strings.Join(noted(r, "handoff-source-runs"), "")} {
		if !strings.Contains(text, "could not be stopped") || !strings.Contains(text, `"a"`) {
			t.Errorf("%s says %q", what, text)
		}
	}
	// A target that cannot be stopped is another matter: the source works on.
	c := p.start(r, SpawnSpec{Name: "c"})
	p.talked(c)
	r.containerRuntime = stubborn{r.containerRuntime.(stubborn).fakeContainerRuntime, "b"}
	if _, err := r.Handoff(Doer{}, "c", "b"); err == nil {
		t.Error("the handoff went on")
	}
	if !slices.Equal(running(r), []string{"c"}) || waiting(r, "b") == nil {
		t.Errorf("%v run, b waits: %+v", running(r), waiting(r, "b"))
	}
}

// The daemon ends in time also when no agent wants to.
func TestAllAgentsAreStoppedTogether(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	write(t, filepath.Join(p.bin, "claude"), asClaude+"trap '' TERM HUP\necho ready\nwhile :; do sleep 1; done\n")
	for i := range 20 {
		p.start(r, SpawnSpec{Name: fmt.Sprintf("a%d", i)})
	}
	from := time.Now()
	r.Shutdown(10 * time.Second)
	if took := time.Since(from); took > 9*time.Second {
		t.Errorf("it took %v", took)
	}
	if left := running(r); len(left) != 0 {
		t.Errorf("%v still run", left)
	}
	if _, _, err := r.Spawn(SpawnSpec{Name: "late", AgentSlug: "claude-code"}); !errors.Is(err, errStopping) {
		t.Errorf("one more start: %v", err)
	}
	rows, _ := p.store.DesiredAgents().List(context.Background())
	for _, row := range rows {
		if row.Attempts != 0 {
			t.Errorf("%s: %d attempts are counted", row.Name, row.Attempts)
		}
	}
	if len(rows) != 20 {
		t.Errorf("%d are wanted, want 20", len(rows))
	}
}

// A service manager may tell all processes to end, and an agent can be faster than
// the daemon. It did not leave by itself.
func TestAnAgentThatIsToldToStopWithTheDaemonIsWanted(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	r.pace.grace = 300 * time.Millisecond
	write(t, filepath.Join(p.bin, "claude"), asClaude+"trap 'exit 0' TERM\necho ready\nwhile :; do sleep 0.02; done\n")
	info := p.start(r, SpawnSpec{Name: "a"})
	if err := syscall.Kill(info.PID, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	until(t, "it is gone", func() bool { return len(running(r)) == 0 })
	r.Shutdown(time.Second)
	time.Sleep(500 * time.Millisecond)
	if rows, _ := p.store.DesiredAgents().List(context.Background()); len(rows) != 1 || strings.Contains(string(rows[0].Spec), "stopped") {
		t.Errorf("%d are wanted, want 1 that is not stopped", len(rows))
	}
}

// The window for a sign-in is no agent, and never comes back.
func TestAWindowForASignInDoesNotComeBack(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	if _, err := r.StartClaudeLogin(""); err != nil {
		t.Fatal(err)
	}
	rows, err := p.store.DesiredAgents().List(context.Background())
	if err != nil || len(rows) != 0 || len(r.Waiting()) != 0 || len(r.List()) != 0 {
		t.Errorf("%d rows, %d agents, %v", len(rows), len(r.List()), err)
	}
}

// The version before looks for conversations in the sessions, and would start what
// it finds there without model, briefing and folder.
func TestAVersionBeforeStartsNobody(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	p.talked(p.start(r, SpawnSpec{Name: "a"}))
	r.List()
	db, err := sql.Open("sqlite", "file:"+p.db)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n, resumable int
	if err := db.QueryRow(`SELECT count(*), count(*) FILTER (WHERE claude_session_uuid != '') FROM sessions`).Scan(&n, &resumable); err != nil || n != 1 || resumable != 0 {
		t.Errorf("%d sessions, %d with a conversation, %v", n, resumable, err)
	}
}

// Whoever creates a team reads it while somebody else renames it.
func TestATeamIsRenamedWhileItIsRead(t *testing.T) {
	r := newPlace(t).daemon()
	var all sync.WaitGroup
	all.Add(2)
	go func() {
		defer all.Done()
		for range 200 {
			team, _, err := r.CreateTeam("a", "", "")
			if err != nil || team.Name != "a" {
				t.Errorf("%+v, %v", team, err)
				return
			}
		}
	}()
	go func() {
		defer all.Done()
		for range 200 {
			_ = r.UpdateTeam("a", "b", "")
			_ = r.DeleteTeam("", "b")
		}
	}()
	all.Wait()
}

// An agent comes back as what it was in its team, and never as more.
func TestTheRoleInTheTeamComesBack(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	member := func(name, team string, role MembershipRole) {
		t.Helper()
		if _, err := first.JoinTeam(name, team, role, ""); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"leads", "lowered", "left", "moved", "again", "outside"} {
		p.start(first, SpawnSpec{Name: name, Team: "crew"})
		if name != "outside" {
			member(name, "crew", RoleMemberOrchestrator)
		}
	}
	member("lowered", "crew", "tester")
	if !first.LeaveTeam("left", "crew") {
		t.Fatal("not left")
	}
	member("moved", "others", "reviewer")
	if err := first.Assign("moved", "others", RoleWorker); err != nil {
		t.Fatal(err)
	}
	if err := first.Stop("again"); err != nil {
		t.Fatal(err)
	}
	p.start(first, SpawnSpec{Name: "again", Team: "crew"})
	member("again", "crew", RoleMemberOrchestrator)
	if err := first.Rename(Doer{}, "leads", "led"); err != nil {
		t.Fatal(err)
	}

	second := p.daemon()
	comeBack(t, second, 6)
	for name, want := range map[string]string{
		"led": "crew orchestrator", "lowered": "crew tester", "left": "", "moved": "others worker", "again": "crew orchestrator", "outside": "",
	} {
		if got := in(second, name, ""); got != want {
			t.Errorf("%s came back as %q, want %q", name, got, want)
		}
	}
}

// Two agents that write into one conversation spoil it. Nobody can start the second
// one: not with the ID, and not with a team whose saved state still names it.
func TestNoTwoAgentsOnOneConversation(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	a := p.start(r, SpawnSpec{Name: "a", Team: "crew"})
	p.talked(a)
	saved := filepath.Join(p.state, "teams/crew/apply.json")
	write(t, saved, `{"members":[{"name":"a","claude_uuid":"`+a.ClaudeUUID+`"},{"name":"b","claude_uuid":""}]}`)
	resume := SpawnSpec{Name: "c", AgentSlug: "claude-code", Cwd: p.folder, AgentArgs: []string{"--resume", a.ClaudeUUID}}
	refused := func(by string) {
		t.Helper()
		if _, _, err := r.Spawn(resume); !errors.Is(err, errTwoOnOne) || !strings.Contains(err.Error(), by) {
			t.Errorf("c takes the conversation of %s: %v", by, err)
		}
		if !r.InConversation(a.ClaudeUUID) || r.InConversation("") {
			t.Error("nobody knows who has it")
		}
	}
	refused(`"a"`)
	resume.AgentArgs[1] = strings.ToUpper(a.ClaudeUUID)
	refused(`"a"`)
	resume.AgentArgs[1] = a.ClaudeUUID
	p.start(r, SpawnSpec{Name: "b", Team: "crew"})
	if _, err := r.Handoff(Doer{}, "a", "b"); err != nil {
		t.Fatal(err)
	}
	refused(`"b"`)
	if got := mustRead(t, saved); strings.Contains(got, a.ClaudeUUID) {
		t.Errorf("its team gives a the conversation back: %s", got)
	}
	if err := r.Stop("b"); err != nil {
		t.Fatal(err)
	}
	if info := p.start(r, resume); info.ClaudeUUID != a.ClaudeUUID {
		t.Errorf("nobody has it any more, and c goes on with %s", info.ClaudeUUID)
	}
}

// busy is a store that another program holds while a handoff ends the row of an agent.
type busy struct {
	persistence.DesiredAgentRepository
	ends  string
	times *int
}

func (b busy) Change(ctx context.Context, change persistence.DesiredChange) error {
	if slices.Contains(change.RemoveAgents, b.ends) {
		*b.times++
		return errors.New("database is locked")
	}
	return b.DesiredAgentRepository.Change(ctx, change)
}

// A handoff that could not be saved did not happen for the next daemon: a and b go on
// as they were before it. An earlier version could save half of one, and then two
// agents have the conversation. Nobody starts either, whichever is looked at first, and
// the reason is said. When a person removes one, the other goes on.
func TestAHandoffThatIsNotSaved(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	a := p.start(r, SpawnSpec{Name: "a"})
	b := p.start(r, SpawnSpec{Name: "b"})
	p.talked(a)
	failed := 0
	r.mu.Lock()
	good := r.desiredRepo
	r.desiredRepo = busy{good, a.AgentID, &failed}
	r.mu.Unlock()
	if _, err := r.Handoff(Doer{}, "a", "b"); err != nil || failed == 0 {
		t.Fatalf("%v, %d changes were not saved", err, failed)
	}
	next := p.next()
	if talkOf(next, "a") != a.ClaudeUUID || talkOf(next, "b") != b.ClaudeUUID {
		t.Errorf("a has the conversation %s and b %s", talkOf(next, "a"), talkOf(next, "b"))
	}
	next.mu.Lock()
	half := next.wantedLocked("b")
	half.conversation, half.tookFrom = a.ClaudeUUID, a.AgentID
	err := next.saveLocked(half)
	next.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	for range 12 { // the order in a map is another one each time
		next = p.daemon()
		loop(t, next)
		for name, why := range map[string]string{"a": `"b". It took the conversation over from this one`, "b": `"a". It handed the conversation over to this one`} {
			until(t, name+" is not started, and the person reads that a is the one to remove", func() bool {
				w := waiting(next, name)
				return w != nil && w.State == stateFailed && strings.Contains(w.Reason, errTwoOnOne.Error()+": "+why) && strings.HasSuffix(w.Reason, `Remove "a"`)
			})
		}
	}
	if err := next.Stop("a"); err != nil {
		t.Fatal(err)
	}
	if info, err := next.Start("b"); err != nil || info.ClaudeUUID != a.ClaudeUUID || !info.Resumed {
		t.Errorf("without a, b is %+v, %v", info, err)
	}
}

// One daemon works with a state folder. What it started does not keep the folder
// when it is gone.
func TestTheFolderHasOneDaemon(t *testing.T) {
	dir := t.TempDir()
	unlock, err := LockState(dir)
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command("sleep", "60")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = child.Process.Kill(); _ = child.Wait() }()
	if _, err := LockState(dir); err == nil || !strings.Contains(err.Error(), dir) {
		t.Errorf("a second daemon starts: %v", err)
	}
	unlock()
	if unlock, err = LockState(dir); err != nil {
		t.Fatalf("the next daemon does not start: %v", err)
	}
	unlock()
}

// full is a store on a disk without space.
type full struct {
	persistence.DesiredAgentRepository
}

func (full) Change(context.Context, persistence.DesiredChange) error {
	return errors.New("database or disk is full")
}

// A stop that cannot be saved is one until the next start only. Whoever stops the
// agent is told so, and can do it again.
func TestAStopThatIsNotSaved(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	p.start(r, SpawnSpec{Name: "a"})
	p.start(r, SpawnSpec{Name: "leaves"})
	r.mu.Lock()
	good := r.desiredRepo
	r.desiredRepo = full{good}
	r.mu.Unlock()
	for range 2 { // while it runs, and while it is only listed
		if err := r.Stop("a"); !errors.Is(err, ErrNotSaved) || !strings.Contains(err.Error(), "comes back at the next start") || !strings.Contains(err.Error(), "disk is full") {
			t.Errorf("the stop says %v", err)
		}
		if a := waiting(r, "a"); a == nil || a.State != stateStopped || !strings.Contains(a.Reason, "disk is full") || !slices.Equal(running(r), []string{"leaves"}) {
			t.Errorf("a is %+v, %v run", a, running(r))
		}
	}
	types(t, r, "leaves", "/exit")
	until(t, "an event names the one that left", func() bool { return strings.Contains(strings.Join(noted(r, "agent_not_saved"), "\n"), "leaves") })
	r.mu.Lock()
	r.desiredRepo = good
	r.mu.Unlock()
	if err := r.Stop("a"); err != nil || len(r.Waiting()) != 1 {
		t.Errorf("once more with space: %v, %d wait", err, len(r.Waiting()))
	}
	// And with it what could not be saved in between: the one that left is stopped.
	if rows, err := good.List(context.Background()); err != nil || len(rows) != 1 || rows[0].Name != "leaves" || !strings.Contains(string(rows[0].Spec), `"stopped":true`) {
		t.Errorf("%d rows, %v", len(rows), err)
	}
}

// When the daemon is told to stop in the middle of a start, it waits for that one,
// ends it too, and does not count it.
func TestAStopOfTheDaemonDuringAStart(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.start(first, SpawnSpec{Name: "a"})
	first.Shutdown(10 * time.Second)

	second := p.daemon()
	ended := make(chan []string, 1)
	second.spawner = watching{second.spawner, func() {
		go func() { second.Shutdown(10 * time.Second); ended <- running(second) }()
		until(t, "the daemon ends", func() bool { second.mu.Lock(); defer second.mu.Unlock(); return second.stopping })
		time.Sleep(100 * time.Millisecond)
	}}
	loop(t, second)
	if left := <-ended; len(left) != 0 {
		t.Errorf("%v still run", left)
	}
	if stopped := second.containerRuntime.(*fakeContainerRuntime).stoppedNames(); !slices.Equal(stopped, []string{"a"}) {
		t.Errorf("the containers of %v were stopped", stopped)
	}
	if rows, err := p.store.DesiredAgents().List(context.Background()); err != nil || len(rows) != 1 || rows[0].Attempts != 0 {
		t.Errorf("rows: %+v, %v", rows, err)
	}
}

// Somebody may tell the daemon to stop because it gives no answer, and an agent may
// be why. It gets more tries than one that ends the daemon, but not for ever.
func TestOneThatIsThereWheneverTheDaemonIsToldToStop(t *testing.T) {
	p := newPlace(t)
	counted := func() bool {
		rows, err := p.store.DesiredAgents().List(context.Background())
		if err != nil || len(rows) != 1 {
			t.Fatalf("%d rows, %v", len(rows), err)
		}
		return rows[0].Attempts != 0 || strings.Contains(string(rows[0].Spec), "stops")
	}
	next := p.daemon()
	p.start(next, SpawnSpec{Name: "a"})
	next.Shutdown(10 * time.Second)
	if !counted() {
		t.Error("the daemon was told to stop soon after the start, and nobody counted it")
	}
	next = p.daemon()
	next.pace.steady = 50 * time.Millisecond
	comeBack(t, next, 1)
	until(t, "it ran for a while and begins to count anew", func() bool { return !counted() })
	next.Shutdown(10 * time.Second)
	if counted() {
		t.Error("a stop after it had run for a while is counted")
	}
	for range maxStops {
		next = p.daemon()
		comeBack(t, next, 1)
		next.Shutdown(10 * time.Second)
	}
	next = p.daemon()
	loop(t, next)
	if a := waiting(next, "a"); a == nil || a.State != stateFailed || !strings.Contains(a.Reason, "10 times, and each time Agenity was told to stop") {
		t.Errorf("a is %+v", a)
	}
	if _, err := next.Start("a"); err != nil {
		t.Error(err)
	}
}

// A returned agent that ran for a while and then crashes stays in the list with what it
// printed last, as any other. It did not end because of its start.
func TestAReturnedOneThatCrashesLaterStaysListed(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.start(first, SpawnSpec{Name: "a"})
	first.Shutdown(10 * time.Second)
	next := p.daemon()
	next.pace.steady = 50 * time.Millisecond
	comeBack(t, next, 1)
	until(t, "it has run for a while", func() bool { return p.attempts("a") == 0 })
	types(t, next, "a", "crash")
	var a *SessionInfo
	until(t, "it crashed", func() bool { _, a = next.Get("a"); return a == nil || a.Exited || waiting(next, "a") != nil })
	time.Sleep(200 * time.Millisecond) // longer than the pause before another try
	if n := len(p.starts("a", 2)); n != 2 || waiting(next, "a") != nil || !slices.Equal(running(next), []string{"a"}) {
		t.Fatalf("%d starts, %v are listed, it waits: %+v", n, running(next), waiting(next, "a"))
	}
	if _, a = next.Get("a"); !a.Exited || a.ExitCode != 7 || !strings.Contains(a.LastOutput, "ready") {
		t.Errorf("it is listed as %+v", a)
	}
}

// Only an agent that still runs has its starts forgotten after a while. One that ended
// early keeps the count for the next daemon.
func TestTheStartOfOneThatEndedIsNotForgotten(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	r.pace.steady = 3 * time.Second // a busy machine takes one for a start
	write(t, filepath.Join(p.bin, "ended.ends"), "no such model\n")
	info, _, err := r.Spawn(SpawnSpec{Name: "ended", AgentSlug: "claude-code", Cwd: p.folder})
	if err != nil {
		t.Fatal(err)
	}
	var lived time.Duration
	until(t, "it has ended", func() bool {
		_, now := r.Get("ended")
		lived = time.Since(info.CreatedAt)
		return now != nil && now.Exited
	})
	if lived >= r.pace.steady {
		t.Skipf("the machine took %v for a start and an end", lived)
	}
	p.start(r, SpawnSpec{Name: "runs"})
	if ended, runs := p.attempts("ended"), p.attempts("runs"); ended != 1 || runs != 1 {
		t.Fatalf("%d and %d starts are counted", ended, runs)
	}
	until(t, "the start of the later one is forgotten", func() bool { return p.attempts("runs") == 0 })
	if n := p.attempts("ended"); n != 1 {
		t.Errorf("%d starts are counted of the one that ended", n)
	}
}

// Whoever looks at the list while agents start finds each one, and once.
func TestNobodyIsMissingWhileTheyStart(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	want := []string{"a", "b", "c", "d", "e", "f"}
	for _, name := range want {
		p.start(first, SpawnSpec{Name: name})
	}
	first.Shutdown(10 * time.Second)
	next := p.daemon()
	if err := next.LoadAgents(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	bring(t, next)
	for limit := time.Now().Add(20 * time.Second); ; { // no pause: it is to meet each start
		runs, waits := next.Agents()
		var got []string
		for _, info := range slices.Concat(runs, waits) {
			got = append(got, info.Name)
		}
		if slices.Sort(got); !slices.Equal(got, want) {
			t.Fatalf("somebody saw %v", got)
		}
		if len(waits) == 0 {
			return
		}
		if time.Now().After(limit) {
			t.Fatalf("%d agents are not back within 20 s", len(waits))
		}
	}
}

// An agent that crashed takes no memory, so nobody waits for it.
func TestACrashedAgentHoldsNobodyUp(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.start(first, SpawnSpec{Name: "a"})
	second := p.daemon()
	second.memory = func() memoryLeft { return memoryLeft{known: true} }
	if err := second.LoadAgents(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	p.start(second, SpawnSpec{Name: "crashed"})
	types(t, second, "crashed", "crash")
	until(t, "it crashed", func() bool { _, info := second.Get("crashed"); return info != nil && info.Exited })
	bring(t, second)
	until(t, "a is back", func() bool { return len(second.Waiting()) == 0 })
}

// A team is not deleted while an agent of it is to come back: that would make it
// again.
func TestATeamWaitsForItsAgents(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.start(first, SpawnSpec{Name: "a", Team: "crew"})
	second := p.daemon()
	if err := second.LoadAgents(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if _, _, err := second.CreateTeam("crew", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := second.DeleteTeam("", "crew"); err == nil || !strings.Contains(err.Error(), `"a"`) {
		t.Errorf("deleted while a waits: %v", err)
	}
	if err := errors.Join(second.Stop("a"), second.DeleteTeam("", "crew")); err != nil {
		t.Error(err)
	}
}

type looking struct {
	*fakeContainerRuntime
	looks *atomic.Int32
}

// ProbeContainerRunning counts the looks of the test, not the ones after 2 s.
func (l looking) ProbeContainerRunning(name string) (bool, string, error) {
	if name == "by the test" {
		l.looks.Add(1)
	}
	return true, "", nil
}

// Two seconds after a start somebody looks whether there is a container (#592). Not
// for an agent that was stopped meanwhile, nor when the daemon ends; one that ended by
// itself is looked at, because its engine may say why.
func TestNobodyLooksForAContainerThatWasStopped(t *testing.T) {
	leaves := func(r *Runtime) {
		types(t, r, "a", "/exit")
		until(t, "a has left", func() bool { return len(running(r)) == 0 })
	}
	for what, c := range map[string]struct {
		end   func(*Runtime)
		looks bool
	}{
		"it left":                       {leaves, true},
		"it was stopped":                {func(r *Runtime) { _ = r.Stop("a") }, false},
		"the daemon ends":               {func(r *Runtime) { r.Shutdown(10 * time.Second) }, false},
		"it left, and the daemon ends":  {func(r *Runtime) { leaves(r); r.Shutdown(10 * time.Second) }, false},
		"it left, and the store closes": {func(r *Runtime) { leaves(r); r.Close() }, false},
	} {
		p := newPlace(t)
		r, n := p.daemon(), new(atomic.Int32)
		r.containerRuntime = looking{r.containerRuntime.(*fakeContainerRuntime), n}
		info := p.start(r, SpawnSpec{Name: "a"})
		r.mu.Lock()
		kept := r.info[info.ID]
		r.mu.Unlock()
		c.end(r)
		r.mu.Lock()
		kept = copyOf(kept)
		r.mu.Unlock()
		kept.container = "by the test"
		r.postSpawnContainerCheck(kept, "a", 0)
		if looks := n.Load() != 0; looks != c.looks {
			t.Errorf("%s: somebody looks: %v", what, looks)
		}
	}
}

// slowEngine takes its time to start and to end a container.
type slowEngine struct {
	*fakeContainerRuntime
	starts int32         // so many looks find no container that runs
	takes  time.Duration // to end one
	ended  atomic.Bool
	looks  atomic.Int32
}

func (e *slowEngine) StopContainer(name string) error {
	if !ofAnAgent(name) {
		return nil
	}
	e.ended.Store(true)
	time.Sleep(e.takes)
	return e.fakeContainerRuntime.StopContainer(name)
}

func (e *slowEngine) ProbeContainerRunning(string) (bool, string, error) {
	n := e.looks.Add(1)
	if e.ended.Load() {
		return false, "it has ended", nil
	}
	return n > e.starts, "", nil
}

// An agent that comes back on a busy machine: two seconds after its start its container
// does not run yet. Nobody is told that it failed.
func TestASlowReturnIsNoFailure(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.start(first, SpawnSpec{Name: "a"})
	first.Shutdown(10 * time.Second)
	second := p.daemon()
	engine := &slowEngine{fakeContainerRuntime: second.containerRuntime.(*fakeContainerRuntime), starts: 1}
	second.containerRuntime = engine
	comeBack(t, second, 1)
	until(t, "somebody looked twice", func() bool { return engine.looks.Load() == 2 })
	time.Sleep(100 * time.Millisecond)
	if inbox := second.Inbox(); len(inbox) != 0 || !slices.Equal(running(second), []string{"a"}) {
		t.Errorf("the person reads %v, %v run", inbox, running(second))
	}
}

// Somebody starts an agent and removes it at once, and its container takes three
// seconds to end. The look two seconds after the start falls into that time, and
// nobody is told that the container failed to start. Spawn hands out one description
// of the agent and keeps another: the check must have the one that is kept.
func TestAStopRightAfterTheStartIsNoFailure(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.start(first, SpawnSpec{Name: "returned"})
	first.Shutdown(10 * time.Second)
	for name, how := range map[string]func(*Runtime){
		"new":      func(r *Runtime) { p.start(r, SpawnSpec{Name: "new"}) },
		"returned": func(r *Runtime) { comeBack(t, r, 1) },
	} {
		r := p.daemon()
		engine := &slowEngine{fakeContainerRuntime: r.containerRuntime.(*fakeContainerRuntime), takes: 3 * time.Second}
		r.containerRuntime = engine
		how(r)
		before := engine.looks.Load() // none, unless this machine needs two seconds for a start
		if err := r.Stop(name); err != nil {
			t.Fatal(err)
		}
		if looks := engine.looks.Load(); looks != before {
			t.Errorf("%s: somebody looks for a container that is being stopped", name)
		}
		if inbox := r.Inbox(); len(inbox) != 0 || len(noted(r, "container-start-failure")) != 0 {
			t.Errorf("%s: the person reads %v", name, inbox)
		}
	}
}

// Podman's client can end with code 0 although the container never ran. An agent
// that came back is not taken for one that has left then: it is tried again and shown
// with the reason, and the person is not told of the container as well.
func TestOneThatEndsBeforeItRanIsWanted(t *testing.T) {
	for _, code := range []int{0, 125} {
		p := newPlace(t)
		first := p.daemon()
		p.start(first, SpawnSpec{Name: "a"})
		first.Shutdown(10 * time.Second)
		next := p.daemon()
		engine := &slowEngine{fakeContainerRuntime: next.containerRuntime.(*fakeContainerRuntime)}
		engine.ended.Store(true)
		next.containerRuntime = engine
		write(t, filepath.Join(p.bin, "claude"), fmt.Sprintf(strings.ReplaceAll(asClaude, "%", "%%")+"echo 'create keyring: Disk quota exceeded'\nexit %d\n", code))
		loop(t, next)
		until(t, "a is given up", func() bool { a := waiting(next, "a"); return a != nil && a.State == stateFailed })
		if a := waiting(next, "a"); a.Attempts != maxAttempts || !strings.Contains(a.Reason, fmt.Sprintf("with code %d: create keyring: Disk quota exceeded", code)) {
			t.Errorf("code %d: a is %+v", code, a)
		}
		time.Sleep(2500 * time.Millisecond) // the look comes two seconds after a start
		if engine.looks.Load() != 0 || len(noted(next, "container-start-failure")) != 0 {
			t.Errorf("code %d: the person reads %v", code, next.Inbox())
		}
		if n := p.attempts("a"); n != maxAttempts {
			t.Errorf("code %d: %d attempts are saved", code, n)
		}
	}
}

// One that came back and is told to leave, a moment after its start, does so.
func TestAReturnedOneThatLeavesStaysAway(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.start(first, SpawnSpec{Name: "a"})
	first.Shutdown(10 * time.Second)
	next := p.daemon()
	comeBack(t, next, 1)
	types(t, next, "a", "/exit")
	until(t, "a is stopped", func() bool { a := waiting(next, "a"); return a != nil && a.State == stateStopped })
	time.Sleep(200 * time.Millisecond)
	if n := len(p.starts("a", 2)); n != 2 || len(running(next)) != 0 || !next.IsStopped("a") {
		t.Errorf("a was started %d times, and %v run", n, running(next))
	}
}

// Who answers a first question of a returned shepherd has given it nothing to do: its
// rounds do not begin. A message to it waits until the question is answered, and with
// it the rounds do.
func TestAnAnswerIsNoWordToAShepherd(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.start(first, SpawnSpec{Name: "s", Role: RoleShepherd, Team: "crew"})
	first.Shutdown(10 * time.Second)
	write(t, filepath.Join(p.bin, "s.asks"), "Is this right?\n\n❯ 1. No\n  2. Yes\n")
	second := p.daemon()
	went := make(chan []string, 1)
	second.ShepherdLoop("s", func(*session.Session) { went <- p.heard("s") })
	second.pace.settle = 100 * time.Millisecond
	comeBack(t, second, 1)
	s, _ := second.Get("s")
	waits := func(what string) {
		t.Helper()
		select {
		case <-went:
			t.Fatalf("%s: its rounds go on", what)
		case <-time.After(1200 * time.Millisecond):
		}
	}
	waits("the question is open")
	if _, err := s.Write([]byte("2\r")); err != nil {
		t.Fatal(err)
	}
	if !second.AwaitStart(s, "s") {
		t.Fatal("it has ended")
	}
	waits("a person answered the question")
	if heard := p.heard("s"); !slices.Equal(heard, []string{"answer 2"}) {
		t.Errorf("it heard %q", heard)
	}

	for what, send := range map[string]func(r *Runtime) error{
		"look at b": func(r *Runtime) error { return r.PokePrompt(Doer{}, "s", "look at b") },
		"[agenity-knock ": func(r *Runtime) error { // a message of another agent
			_, err := NewA2ADeliverer(r).Deliver(context.Background(), a2a.Message{
				ContextID: "s", From: "b", Role: "user", Kind: "message", Parts: []a2a.Part{{Kind: "text", Text: "done"}},
			})
			return err
		},
	} {
		second.Shutdown(10 * time.Second)
		second = p.daemon()
		second.ShepherdLoop("s", func(*session.Session) { went <- p.heard("s") })
		second.pace.settle = 100 * time.Millisecond
		comeBack(t, second, 1)
		before := len(p.heard("s"))
		if err := send(second); err != nil {
			t.Fatal(err)
		}
		waits(what + " waits for the answer")
		s, _ = second.Get("s")
		if _, err := s.Write([]byte("2\r")); err != nil {
			t.Fatal(err)
		}
		select {
		case <-went:
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: its rounds do not go on", what)
		}
		until(t, what+" arrives after the answer", func() bool {
			heard := p.heard("s")[before:]
			return len(heard) == 2 && heard[0] == "answer 2" && strings.Contains(heard[1], what)
		})
	}
}

// On half a CPU a claude-code can print nothing for a while and still load. The next
// one waits for its prompt, but not for ever for a person who has to answer.
func TestTheNextOneWaitsForThePrompt(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	for _, name := range []string{"a", "b", "c"} {
		p.start(first, SpawnSpec{Name: name})
	}
	first.Shutdown(10 * time.Second)
	second := p.daemon()
	write(t, filepath.Join(p.bin, "claude"), asClaude+`echo loading
[ $CHEPHERD_AGENT_NAME = a ] && sleep 2
[ $CHEPHERD_AGENT_NAME = b ] && { printf 'Is this right?\n\n❯ 1. No\n  2. Yes\n'; sleep 60; }
echo 'bypass permissions on'
sleep 60
`)
	second.pace.settle = 6 * time.Second
	var mu sync.Mutex
	at := map[string]time.Time{}
	second.AddSpawnHook(func(_ *session.Session, name string) { mu.Lock(); defer mu.Unlock(); at[name] = time.Now() })
	comeBack(t, second, 3)
	until(t, "the hooks ran for all three", func() bool { mu.Lock(); defer mu.Unlock(); return len(at) == 3 })
	mu.Lock()
	defer mu.Unlock()
	if gap := at["b"].Sub(at["a"]); gap < 2*time.Second || gap >= second.pace.settle {
		t.Errorf("b started %v after a, which needed 2 s for its prompt", gap)
	}
	if gap := at["c"].Sub(at["b"]); gap < second.pace.settle {
		t.Errorf("c started %v after b, which waits for a person", gap)
	}
}

func TestFreeMemory(t *testing.T) {
	root := t.TempDir()
	const mib = 1 << 20
	free := func(beside bool) int64 {
		got := freeMemory(root, beside)
		if !got.known {
			return -1
		}
		return got.free / mib
	}
	if got := free(true); got != -1 {
		t.Errorf("without any numbers: %d", got)
	}
	write(t, filepath.Join(root, "proc/meminfo"), "MemTotal:       16384000 kB\nMemAvailable:    8192000 kB\n")
	write(t, filepath.Join(root, "proc/self/cgroup"), "0::/service/agenity\n")
	write(t, filepath.Join(root, "sys/fs/cgroup/service/agenity/memory.max"), "max\n")
	if got := free(true); got != 8000 {
		t.Errorf("no limit: %d", got)
	}
	write(t, filepath.Join(root, "sys/fs/cgroup/service/memory.max"), fmt.Sprintln(2048*mib))
	write(t, filepath.Join(root, "sys/fs/cgroup/service/memory.current"), fmt.Sprintln(1900*mib))
	write(t, filepath.Join(root, "sys/fs/cgroup/service/memory.stat"), fmt.Sprintf("anon 5\ninactive_file %d\nactive_file 7\n", 300*mib))
	if got := free(true); got != 448 {
		t.Errorf("the limit above it: %d", got)
	}
	if got := free(false); got != 8000 {
		t.Errorf("agents in their own containers: %d", got)
	}
	// After a clone most of it are files that were read twice; 100 MiB of them are programs that run.
	write(t, filepath.Join(root, "sys/fs/cgroup/service/memory.stat"), fmt.Sprintf("anon 5\nfile_mapped %d\ninactive_file %d\nactive_file %d\n", 100*mib, 300*mib, 600*mib))
	if got := free(true); got != 948 {
		t.Errorf("with files that were read: %d", got)
	}
}

// A terminal narrower than the sentence breaks it between two words, as the real
// claude-code 2.1.185 and 2.1.357 print it at 60 columns.
func TestARefusedConversationIsKnownInANarrowTerminal(t *testing.T) {
	const says = "No\x1b[4Gconversation\x1b[17Gfound\x1b[23Gwith\x1b[28Gsession\x1b[36GID:\x1b[39m\r\r\n\x1b[38;5;211m%s\x1b[39m\r\r\n"
	p := newPlace(t)
	first := p.daemon()
	was := p.start(first, SpawnSpec{Name: "a"})
	p.talked(was)
	first.Shutdown(10 * time.Second)
	write(t, filepath.Join(p.bin, "a.ends"), strings.ReplaceAll(says, "%s", was.ClaudeUUID)+"\n")
	note := filepath.Join(was.AgentHomeDir, ".agenity", was.AgentID) // written before the refusal
	if err := os.MkdirAll(filepath.Dir(note), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(p.bin, "a.notes"), was.ClaudeUUID+" "+note+"\n")
	second := p.daemon()
	loop(t, second)
	until(t, "it begins a new conversation, or is given up", func() bool {
		a := waiting(second, "a")
		return a != nil && a.State == stateFailed || strings.Contains(strings.Join(p.lines("starts", "a", "|")[1:], ""), "--session-id")
	})
	if a := waiting(second, "a"); a != nil && a.State == stateFailed {
		t.Errorf("it is given up: %s", a.Reason)
	}
}

type stopsWith struct {
	*fakeContainerRuntime
	stop func(name string)
}

func (s stopsWith) StopContainer(name string) error {
	s.stop(name)
	return s.fakeContainerRuntime.StopContainer(name)
}

// The source came back a moment ago and crashes while the target is being stopped. Its next
// start would be beside the target, on the same conversation.
func TestTheSourceOfAHandoffIsNotStartedAgain(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	a := p.start(first, SpawnSpec{Name: "a"})
	p.start(first, SpawnSpec{Name: "b"})
	p.talked(a)
	first.Shutdown(10 * time.Second)
	r := p.daemon()
	r.pace.pauses = []time.Duration{20 * time.Millisecond}
	comeBack(t, r, 2)
	before := len(p.lines("starts", "a", "|"))
	var once sync.Once
	r.containerRuntime = stopsWith{r.containerRuntime.(*fakeContainerRuntime), func(name string) {
		if name == "b" {
			once.Do(func() { types(t, r, "a", "crash"); time.Sleep(400 * time.Millisecond) })
		}
	}}
	_, err := r.Handoff(Doer{}, "a", "b")
	time.Sleep(300 * time.Millisecond)
	if n := len(p.lines("starts", "a", "|")); err == nil && n != before {
		t.Errorf("the source was started %d times more", n-before)
	}
	_, ia := r.Get("a")
	_, ib := r.Get("b")
	if ia != nil && ib != nil && !ia.Exited && !ib.Exited && ia.ClaudeUUID == ib.ClaudeUUID {
		t.Errorf("a and b both run on %s", ia.ClaudeUUID)
	}
	if ib == nil || ib.ClaudeUUID != a.ClaudeUUID {
		t.Errorf("the target does not have the conversation (%v)", err)
	}
}

type stuckSessions struct{ persistence.SessionRepository }

func (s stuckSessions) Delete(ctx context.Context, _ string) error {
	select {
	case <-ctx.Done():
	case <-time.After(15 * time.Second): // so that the test ends
	}
	return ctx.Err()
}

// Everybody waits for the list while an agent is taken from it, /healthz too.
func TestADatabaseThatHangsDoesNotHoldTheList(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	p.start(r, SpawnSpec{Name: "a"})
	r.mu.Lock()
	r.sessionsRepo = stuckSessions{r.sessionsRepo}
	r.mu.Unlock()
	types(t, r, "a", "/exit")
	time.Sleep(500 * time.Millisecond)
	at := time.Now()
	r.List()
	if took := time.Since(at); took > 8*time.Second {
		t.Errorf("the list waited %v", took)
	}
}
