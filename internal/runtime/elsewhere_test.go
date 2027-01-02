package runtime

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/http/cgi"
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
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/register"
)

// computers is a place somewhere else. For each order it begins a container: the real other end
// of the line, whose programs are processes of this machine.
type computers struct {
	t  *testing.T
	mu sync.Mutex

	orders  []places.Order
	now     map[string]places.Status
	ends    map[string]func()
	changed chan struct{}

	usd   float64
	fresh bool                  // each order gets an empty computer; without it, the one of before
	says  error                 // to an order
	none  bool                  // it takes orders, and no container ever comes
	lost  string                // the containers call home there, where nobody is
	full  atomic.Bool           // it takes no order now
	waits chan struct{}         // until then no computer has room
	cut   map[string]chan error // containers that nobody can end from outside, and how each ends
	keeps string                // what it answers to an order
	sees  func(account string)  // gives a container the folder of an account

	// guest says how the container of an order is, when each has a home of its own. See moves_linux_test.go.
	guest func(o places.Order) *line.Guest
}

func (c *computers) set(s places.Status) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now[s.ID] = s
	close(c.changed)
	c.changed = make(chan struct{})
}

func (c *computers) Start(_ context.Context, o places.Order) (places.Status, error) {
	if err := o.Check(); err != nil {
		c.t.Error(err)
	}
	c.mu.Lock()
	c.orders = append(c.orders, o)
	c.mu.Unlock()
	if c.says != nil {
		return places.Status{}, c.says
	}
	if c.full.Load() {
		return places.Status{}, &places.Refusal{Code: places.NoRoom, Later: true, Message: "The cluster is full. There is room again when an agent ends."}
	}
	if c.fresh {
		if err := errors.Join(os.RemoveAll(farHome), os.Mkdir(farHome, 0o700)); err != nil {
			c.t.Error(err)
		}
	}
	if o.SignIn != "" {
		c.sees(o.SignIn)
	}
	s := places.Status{ID: "at-" + o.ID, Name: o.Name, State: places.Ready, Runs: 1, Keeps: c.keeps}
	ready := s
	if c.waits != nil {
		s.State, s.Reason = places.Waiting, "No computer has room."
	}
	var door line.Door
	if err := json.Unmarshal([]byte(o.Settings[line.Variable]), &door); err != nil {
		c.t.Error(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	over := make(chan struct{})
	go func() {
		defer close(over)
		if c.waits != nil {
			select {
			case <-c.waits:
				c.set(ready)
			case <-ctx.Done():
				return
			}
		}
		if !c.none {
			g := &line.Guest{Door: door, At: strings.TrimPrefix(farAddress, "http://")}
			if c.guest != nil {
				g = c.guest(o)
				g.Door = door
			}
			if c.lost != "" {
				g.Door.To, g.Arrive = c.lost, 200*time.Millisecond
			}
			err := g.Run(ctx)
			c.mu.Lock()
			cut := c.cut[s.ID]
			c.mu.Unlock()
			if cut != nil {
				cut <- err
			} else if c.lost != "" && ctx.Err() == nil {
				c.set(places.Status{ID: s.ID, Name: s.Name, State: places.Ended, Reason: err.Error(), Runs: 1})
			} else if err != nil && ctx.Err() == nil && !errors.Is(err, line.ErrRefused) {
				c.t.Errorf("the container %s ended: %v", o.Name, err)
			}
		}
	}()
	end := sync.OnceFunc(func() { stop(); <-over })
	c.mu.Lock()
	c.ends[s.ID] = end
	c.mu.Unlock()
	c.t.Cleanup(end)
	c.set(s)
	return s, nil
}

func (c *computers) State(ctx context.Context, id string, known places.Status) (places.Status, error) {
	for {
		c.mu.Lock()
		now, is, changed := c.now[id], false, c.changed
		_, is = c.now[id]
		c.mu.Unlock()
		if !is {
			return now, places.ErrNotThere
		}
		if now.State != known.State || now.Reason != known.Reason {
			return now, nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return now, ctx.Err()
		}
	}
}

func (c *computers) over(id string, state places.State, why string) {
	c.mu.Lock()
	end, was := c.ends[id], c.now[id]
	if c.cut[id] != nil {
		end = nil
	}
	c.mu.Unlock()
	if end != nil {
		end()
	}
	if !was.State.Over() {
		c.set(places.Status{ID: id, Name: was.Name, State: state, Reason: why, Runs: 1})
	}
}

// usesUp ends a container as the cluster does when its memory is used up.
func (c *computers) usesUp(id string) {
	c.mu.Lock()
	end, was := c.ends[id], c.now[id]
	c.mu.Unlock()
	end()
	c.set(places.Status{ID: id, Name: was.Name, State: places.Failed, Reason: usedUp, Memory: true, Runs: 1})
}

const usedUp = "Its last step needed more memory than its container has (4 GB)."

func (c *computers) Stop(_ context.Context, id string) error {
	c.over(id, places.Stopped, "")
	return nil
}

func (c *computers) List(context.Context) (all []places.Status, _ error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range c.now {
		all = append(all, s)
	}
	return all, nil
}

func (c *computers) Log(_ context.Context, id string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lost != "" {
		return "a line\n" + c.now[id].Reason + "\n", nil // as Kubernetes has it from the same log
	}
	return "the last line\n", nil
}
func (c *computers) Cost(places.Order) float64 { return c.usd }

func (c *computers) Offers(_ context.Context, o places.Order) error {
	if c.says == nil && !places.Standard.Covers(o.Level) {
		return &places.Refusal{Code: places.NoLevel, Message: "No computer there keeps it from its owner."}
	}
	return c.says
}

func (c *computers) runs() (all []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, s := range c.now {
		if !s.State.Over() {
			all = append(all, id)
		}
	}
	return all
}

// afar is a daemon with a place somewhere else, and what outlives it.
type afar struct {
	*place
	there  *computers
	door   string
	host   atomic.Pointer[line.Host]
	knocks atomic.Int32       // how often a container has called home
	calls  chan *http.Request // that came to the tool server
	git    string             // the address of the repository
	bare   string             // and where it lies
	cut    atomic.Pointer[halfAnswer]
	tools  http.HandlerFunc // the tool server, nil when a test only counts who comes
}

// halfAnswer is a request of a container that the end of Agenity cuts off: a part of the answer comes, and then nothing more.
type halfAnswer struct {
	path string                 // how that of the request ends
	part func(whole []byte) int // so many bytes of the answer come. Without it Agenity has not even heard the request
	here chan struct{}          // closed when that is so
}

func (a *afar) cutsOff(home http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		c := a.cut.Load()
		if c == nil || !strings.HasSuffix(req.URL.Path, c.path) || !a.cut.CompareAndSwap(c, nil) {
			home.ServeHTTP(w, req)
			return
		}
		if c.part != nil {
			whole := httptest.NewRecorder()
			home.ServeHTTP(whole, req)
			maps.Copy(w.Header(), whole.Header())
			w.WriteHeader(whole.Code)
			_, _ = w.Write(whole.Body.Bytes()[:c.part(whole.Body.Bytes())])
			_ = http.NewResponseController(w).Flush()
		}
		close(c.here)
		<-req.Context().Done()
	})
}

const gitPassword = "the-password-of-the-git-server"

// theProgram stands for Claude Code and for OpenCode in the container, and for the lead here.
const theProgram = `#!/bin/sh
case "$1 $2" in
"auth status") [ -f "$HOME/signed-in" ] && exit; [ -z "$AGENITY_HOME" ] || echo '{"loggedIn": false}'; exit 1 ;; # of the accounts here it knows nothing
"auth login") ls "$HOME/work" 2>/dev/null; printf 'the code: '; read -r code; [ "$code" = 1234 ] && touch "$HOME/signed-in"; exit ;;
esac
env > "$HOME/env-of-the-agent"
echo "I am $CHEPHERD_AGENT_NAME ($$) in $PWD on $(git branch --show-current 2>/dev/null)"
echo 'bypass permissions on'
echo '┃ Build · '
while read -r line; do
	echo "heard: $line"
	printf '%s: %s\n' "$CHEPHERD_AGENT_NAME" "$line" >> BIN/heard
	[ "$line" = crash ] && exit 7
done
`

// theNetwork is that of the containers: closed for the makers of models until somebody opens it. No test calls one.
const theNetwork = `#!/bin/sh
case "$*" in "-sI -o /dev/null"*) for at; do :; done; echo "$at" >> BIN/tried; [ -e BIN/open ]; exit ;; esac
exec CURL "$@"
`

func newAfar(t *testing.T) *afar {
	t.Helper()
	p := newPlace(t)
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	b, err := os.ReadFile("../register/shipped/programs.yaml")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.NewReplacer("/usr/bin/claude", filepath.Join(p.bin, "claude"), "/usr/local/bin/opencode", filepath.Join(p.bin, "opencode"), "/usr/local/bin/codex", filepath.Join(p.bin, "codex")).Replace(string(b))
	write(t, filepath.Join(os.Getenv("CHEPHERD_REGISTER_DIR"), "programs.yaml"), text)
	write(t, filepath.Join(os.Getenv("CHEPHERD_REGISTER_DIR"), "places.yaml"), "version: agenity.org/v1\nkind: place\nid: iogrid\nname: ioGrid\ntrust: stranger\naccount: iogrid-api\nready: true\n")
	for _, name := range []string{"claude", "opencode"} {
		p.program(name, strings.ReplaceAll(theProgram, "BIN", p.bin))
	}
	p.program("codex", asCodexThere)
	curl, err := exec.LookPath("curl")
	if err != nil {
		t.Fatal(err)
	}
	p.program("curl", strings.NewReplacer("BIN", p.bin, "CURL", curl).Replace(theNetwork))
	register.Changed() // an Agenity of the test before may have looked before the files were there
	if c, _ := register.Current().Program("claude-code"); c.Command.Binary != filepath.Join(p.bin, "claude") {
		t.Fatalf("the program is %s", c.Command.Binary)
	}

	home, folder, address := farHome, farFolder, farAddress
	t.Cleanup(func() { farHome, farFolder, farAddress = home, folder, address })
	farHome = t.TempDir()
	farFolder = filepath.Join(farHome, "work")
	farAddress = "http://" + freeAddress(t)

	a := &afar{place: p, there: &computers{t: t, now: map[string]places.Status{}, ends: map[string]func(){}, changed: make(chan struct{})}, calls: make(chan *http.Request, 20)}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.knocks.Add(1)
		a.host.Load().ServeHTTP(w, r)
	}))
	t.Cleanup(func() { a.host.Load().Close(); srv.CloseClientConnections(); srv.Close() })
	a.door = "ws" + strings.TrimPrefix(srv.URL, "http") + "/line"
	a.git, a.bare = aGitServer(t, "ada", gitPassword)
	return a
}

// freeAddress is one that stays free until it is used. A port that the system picks can be
// gone by then: it gives those from 32768 on to every connection that goes out.
func freeAddress(t *testing.T) string {
	t.Helper()
	for n := range 100 {
		l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", 20000+(os.Getpid()+97*n)%10000))
		if err == nil {
			_ = l.Close()
			return l.Addr().String()
		}
	}
	t.Fatal("no port is free")
	return ""
}

// aGitServer has one repository with one commit. Without a password it is public.
func aGitServer(t *testing.T, user, password string) (address, bare string) {
	t.Helper()
	root, first := t.TempDir(), t.TempDir()
	bare = filepath.Join(root, "ada", "demo.git")
	git := func(dir string, args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=x", "-c", "user.email=x@example.org"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write(t, filepath.Join(first, "README.md"), "demo\n")
	git(first, "init", "-q", "-b", "main")
	git(first, "add", "README.md")
	git(first, "commit", "-qm", "first")
	git(first, "clone", "-q", "--bare", first, bare)
	git(bare, "config", "http.receivepack", "true")
	git(bare, "config", "receive.advertisePushOptions", "true")
	backend := &cgi.Handler{Path: filepath.Join(git(first, "--exec-path"), "git-http-backend"), Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, _ := r.BasicAuth(); password != "" && (u != user || p != password) {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		r.Header.Set("Content-Type", cmp.Or(r.Header.Get("Content-Type"), "text/plain"))
		backend.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/ada/demo.git", bare
}

// daemon is a new Agenity there, with the same key for the containers.
func (a *afar) daemon() *Runtime {
	a.t.Helper()
	r := a.place.daemon()
	a.program("opencode", a.programs["opencode"])
	h, err := line.NewHost(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, 32)))
	if err != nil {
		a.t.Fatal(err)
	}
	r.RunElsewhere(h, map[string]FarPlace{
		"kubernetes": {Place: a.there, Door: a.door, Brought: true},
		"iogrid":     {Place: a.there, Door: a.door, Image: "example.org/agents:1", Stranger: true},
	})
	if was := a.host.Swap(h); was != nil {
		was.Close()
	}
	r.far.pace = farPace{time.Minute, 20 * time.Millisecond, 300 * time.Millisecond, time.Minute}
	go h.ServeHome(a.cutsOff(r.Home(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if a.tools != nil {
			a.tools(w, req)
			return
		}
		a.calls <- req
		_, _ = w.Write([]byte("the tools"))
	}))))
	if _, err := keepGitLogin(a.state, a.git, "ada", gitPassword, ""); err != nil {
		a.t.Fatal(err)
	}
	return r
}

// begin starts ada in the place for the lead, and signs her in.
func (a *afar) begin(r *Runtime, spec SpawnSpec) (*farRun, *session.Session) {
	a.t.Helper()
	spec.Name, spec.AgentSlug, spec.Where = cmp.Or(spec.Name, "ada"), "claude-code", cmp.Or(spec.Where, "kubernetes")
	info, s, err := r.Spawn(spec)
	if err != nil {
		a.t.Fatal(err)
	}
	run := r.farOf(info.ID)
	if run == nil {
		a.t.Fatal("it has no run")
	}
	a.shows(s, "the code: ")
	if _, err := s.Write([]byte("1234\r")); err != nil {
		a.t.Fatal(err)
	}
	a.shows(s, "I am "+spec.Name)
	return run, s
}

func (a *afar) shows(s *session.Session, what string) {
	a.t.Helper()
	for limit := time.Now().Add(20 * time.Second); !strings.Contains(string(s.RingSnapshot()), what); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(limit) {
			a.t.Fatalf("it does not show %q but %q", what, s.RingSnapshot())
		}
	}
}

// in runs a script in the container of a run.
func (a *afar) in(run *farRun, script string) string {
	a.t.Helper()
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_ = a.host.Load().Run(ctx, run.ID, line.Command{Argv: []string{"sh", "-c", "exec 2>&1\n" + script}, Env: []string{"HOME=" + farHome, "GIT_TERMINAL_PROMPT=0"}, Dir: farFolder}, nil, &out)
	return out.String()
}

// infoOf is what the list says of an agent now, nil when it is not in it.
func infoOf(r *Runtime, name string) *SessionInfo {
	for _, info := range r.List() {
		if info.Name == name {
			return info
		}
	}
	return nil
}

// farStateOf is what the page says of an agent.
func farStateOf(r *Runtime, name string) FarState {
	r.mu.Lock()
	defer r.mu.Unlock()
	if info := r.info[r.byName[name]]; info != nil && info.Far != nil {
		return *info.Far
	}
	return FarState{}
}

// The whole way of an agent somewhere else: ordered, let in, signed in by a person before
// anything of the project is there, with its repository, its tools and its messages.
func TestAnAgentOnAnotherComputer(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	info, s, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "claude-code", Where: "kubernetes", RepoURL: a.git, SystemPrompt: "You are Ada.", Team: "one"})
	if err != nil {
		t.Fatal(err)
	}
	a.shows(s, "the code: ")
	if _, err := os.Stat(farFolder); err == nil {
		t.Error("the project is there before the sign-in")
	}
	until(t, "the page says that somebody has to sign in", func() bool { return farStateOf(r, "ada").State == "sign_in" })
	if _, err := s.Write([]byte("1234\r")); err != nil {
		t.Fatal(err)
	}
	a.shows(s, "I am ada")
	a.shows(s, "in "+farFolder+" on agenity/ada")
	until(t, "the page says that it runs", func() bool { return farStateOf(r, "ada").State == "runs" })
	if o := a.there.orders[0]; len(o.Settings) != 1 || o.Image != "" || !slices.Equal(o.Arguments, []string{"agenity", "elsewhere"}) || !o.Stays || !o.Internet || !strings.HasPrefix(o.Name, r.farName()) {
		t.Errorf("the order is %+v", o)
	}
	run := r.farOf(info.ID)
	if b := a.in(run, `cat "$HOME/.claude/CLAUDE.md"`); !strings.Contains(b, "You run on another computer") || !strings.Contains(b, "agenity/ada") {
		t.Errorf("its briefing is %s", b)
	}
	types(t, r, "ada", "hello")
	a.shows(s, "heard: hello")

	// Whatever it says about itself, its calls are its own.
	a.in(run, `curl -s -H "Authorization: Bearer of-somebody" -H "X-Chepherd-Token: x" -H "X-Api-Key: y" "`+farAddress+`/mcp?token=z&a=b"`)
	select {
	case req := <-a.calls:
		who := r.credentials[sha256.Sum256([]byte(strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")))]
		if who == nil || who.name != "ada" || req.Header.Get("X-Chepherd-Token")+req.Header.Get("X-Api-Key") != "" || req.URL.RawQuery != "a=b" {
			t.Errorf("the tools hear %v of %+v, %s", req.Header, who, req.URL)
		}
	case <-time.After(10 * time.Second):
		t.Error("the tools hear nothing")
	}
	for _, path := range []string{"/", "/api/v1/vault", "/line", "/mcp/../api", "/repository.git/../other.git/info/refs", "/repository.git/objects/info/packs"} {
		if out := a.in(run, `curl -s --path-as-is -o /dev/null -w %{http_code} "`+farAddress+path+`"`); out != "404" {
			t.Errorf("%s: %s", path, out)
		}
	}
	if len(a.calls) > 0 {
		t.Error("the tools heard more")
	}

	// What the page and the others see of it is as of any other agent.
	if now := infoOf(r, "ada"); now == nil || now.Where != "kubernetes" || now.Exited || now.Branch != "agenity/ada" {
		t.Errorf("the list says %+v", now)
	}
	if err := r.Stop("ada"); err != nil {
		t.Error(err)
	}
	if left := a.there.runs(); len(left) > 0 {
		t.Errorf("after its stop there still runs %v", left)
	}
}

// With the account of a person it reaches one repository, changes one branch, and never sees
// the account.
func TestGitOfAnAgentOnAnotherComputer(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	run, _ := a.begin(r, SpawnSpec{RepoURL: a.git})
	commit := `git commit -q --allow-empty -m work && `
	if out := a.in(run, commit+`git push -q && git log -1 --format=%an`); !strings.Contains(out, nobody.name) {
		t.Errorf("its push: %s", out)
	}
	branches := func() string {
		out, _ := exec.Command("git", "-C", a.bare, "for-each-ref", "--format=%(refname:short) %(objectname:short)").CombinedOutput()
		return string(out)
	}
	was := branches()
	if !strings.Contains(was, "agenity/ada ") {
		t.Fatalf("the server has %s", was)
	}
	for what, c := range map[string]struct{ script, says string }{
		"the main branch":           {commit + `git push origin HEAD:main`, "this agent pushes to agenity/ada only"},
		"another branch":            {commit + `git push origin HEAD:refs/heads/x`, "this agent pushes to agenity/ada only"},
		"its branch and another":    {commit + `git push origin HEAD HEAD:refs/heads/x`, "this agent pushes to agenity/ada only"},
		"a tag":                     {commit + `git tag v1 && git push origin v1`, "this agent pushes to agenity/ada only"},
		"no branch any more":        {`git push origin :agenity/ada`, "the branch of an agent stays"},
		"a wish to the server":      {commit + `git push -o merge_request.merge_when_pipeline_succeeds origin HEAD`, "without options"},
		"another repository":        {`git clone -q ` + strings.Replace(a.git, "demo", "other", 1) + ` /dev/null/x`, "fatal"},
		"the repository by its way": {`git clone -q ` + farAddress + `/repository.git/../other.git o`, "404"},
	} {
		if out := a.in(run, c.script); !strings.Contains(out, c.says) {
			t.Errorf("%s: %s, want %q", what, out, c.says)
		}
		if now := branches(); now != was {
			t.Errorf("%s: the server has %s now", what, now)
		}
	}
	// It can fetch what the others do.
	if out := a.in(run, `git fetch -q origin main && git log --format=%s origin/main`); !strings.Contains(out, "first") {
		t.Errorf("it cannot fetch: %s", out)
	}

	// The server says no, and git gets a sentence instead of a question for a password.
	r.mu.Lock()
	run.NoAccount = true
	r.mu.Unlock()
	if out := a.in(run, `git fetch origin main`); !strings.Contains(out, "403") {
		t.Errorf("without an account: %s", out)
	}
	res := httptest.NewRecorder()
	r.serveRepository(res, httptest.NewRequest("GET", "/repository.git/info/refs?service=git-upload-pack", nil), run)
	if !strings.Contains(res.Body.String(), "A person can add one under Accounts") || res.Header().Get("Www-Authenticate") != "" {
		t.Errorf("without an account the server says %d %s", res.Code, res.Body)
	}
}

// The image says which version of a program it is. One that looks for a newer version of itself finds
// that it may not write there, and says so in red in the terminal of every agent.
func TestNoProgramRenewsItselfInItsContainer(t *testing.T) {
	a := newAfar(t)
	run, _ := a.begin(a.daemon(), SpawnSpec{})
	has := a.in(run, `cat "$HOME/env-of-the-agent"`)
	for _, want := range []string{"DISABLE_AUTOUPDATER=1", "COPILOT_AUTO_UPDATE=false"} {
		if !strings.Contains(has, want) {
			t.Errorf("the agent starts without %s: %s", want, has)
		}
	}
}

// Nothing in the container opens anything: no password of the git server, no key and sign-in of
// a person, no credential for the tools, and no token of its line that still works.
func TestNoSecretTravels(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	const signIn = "the-sign-in-of-the-person"
	signedIn(t, a.state, "ann")
	write(t, filepath.Join(a.state, accountsFolder, "ann", ".claude", signInFileName), signIn)
	t.Setenv("CHEPHERD_AUTH_TOKEN", "the-token-of-the-person")
	run, s := a.begin(r, SpawnSpec{RepoURL: strings.Replace(a.git, "://", "://ada:"+gitPassword+"@", 1)})
	all := a.in(run, `cat "$HOME/env-of-the-agent" "$HOME"/.*/* "$HOME"/.[a-z]* .git/config 2>/dev/null; cat "$HOME"/.config/*/* 2>/dev/null; git remote -v; ls -laR "$HOME"`) + string(s.RingSnapshot()) + string(run.files)
	r.mu.Lock()
	info := *r.info[run.session]
	r.mu.Unlock()
	command, _ := json.Marshal(a.there.orders)
	shown, _ := json.Marshal(info)
	kept, err := a.store.DesiredAgents().List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	saved, _ := json.Marshal(kept)
	secrets := map[string]string{"the password of the git server": gitPassword, "the sign-in of the person": signIn, "its credential": run.credential}
	for where, text := range map[string]string{"the container": all, "the order": string(command), "the page": string(shown), "the database": string(saved)} {
		for what, secret := range secrets {
			if secret == "" {
				t.Fatalf("%s is not known", what)
			}
			if strings.Contains(text, secret) {
				t.Errorf("%s has %s", where, what)
			}
		}
	}
	if !strings.Contains(all, "insteadOf") || !strings.Contains(all, "CHEPHERD_AGENT_NAME=ada") {
		t.Errorf("the test does not see the files: %s", all)
	}
	// The one that came with the order opened the line once.
	var door line.Door
	if err := json.Unmarshal([]byte(a.there.orders[0].Settings[line.Variable]), &door); err != nil {
		t.Fatal(err)
	}
	again := &line.Guest{Door: door, At: "127.0.0.1:0"}
	if err := again.Run(t.Context()); !errors.Is(err, line.ErrRefused) {
		t.Errorf("a second container with the same token: %v", err)
	}
}

// An agent with a model of another maker gets the address of Agenity for it, and never the key.
func TestTheModelOfAnAgentOnAnotherComputer(t *testing.T) {
	const key = "the-key-of-the-maker"
	a := newAfar(t)
	r := a.daemon()
	r.SetVault(&fakeVault{creds: map[string]fakeCred{"k1": {meta: VaultCredMeta{ID: "k1", Provider: "deepseek-api", Label: "mine"}, value: key}}})
	info, s, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "opencode", Where: "kubernetes", ClaudeTokenID: "k1", StatSheet: AgentStatSheet{ModelTier: "deepseek/deepseek-v4-pro"}})
	if err != nil {
		t.Fatal(err)
	}
	a.shows(s, "I am ada")
	run := r.farOf(info.ID)
	orders, _ := json.Marshal(a.there.orders)
	all := a.in(run, `cat "$HOME/env-of-the-agent" "$HOME"/.config/opencode/*.* "$HOME"/.config/opencode/agenity/index.js`) + string(orders)
	if !strings.Contains(all, `"package": "./agenity"`) || !strings.Contains(all, openCodePlugin) {
		t.Errorf("it cannot say when its turn is over: %s", all)
	}
	if !strings.Contains(all, farAddress+"/model") || !strings.Contains(all, "deepseek-v4-pro") || strings.Contains(all, key) {
		t.Errorf("it has %s", all)
	}
	a.in(run, `curl -s -X POST -H "Authorization: Bearer x" "`+farAddress+`/model/deepseek/chat/completions"`)
	select {
	case req := <-a.calls:
		if req.URL.Path != "/model/deepseek/chat/completions" || req.Header.Get("Authorization") != "Bearer "+run.credential {
			t.Errorf("Agenity hears %s with %v", req.URL, req.Header)
		}
	case <-time.After(10 * time.Second):
		t.Error("Agenity hears nothing")
	}
	if now := infoOf(r, "ada"); now.ClaudeTokenID != "k1" {
		t.Errorf("its key is %q", now.ClaudeTokenID)
	}
}

// An Agenity that ends leaves the agent where it is, and the next one goes on with it: the same
// process, with what it wrote meanwhile.
func TestAgenityEndsAndTheAgentGoesOn(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	run, s := a.begin(r, SpawnSpec{RepoURL: a.git})
	ada := Caller{ID: run.agent.id, Name: "ada"}
	r.TurnBegins(ada)
	pid := func(s *session.Session) string {
		_, rest, _ := strings.Cut(string(s.RingSnapshot()), "I am ada (")
		pid, _, _ := strings.Cut(rest, ")")
		return pid
	}
	was := pid(s)
	r.Shutdown(5 * time.Second)
	if left := a.there.runs(); len(left) != 1 {
		t.Fatalf("while no Agenity is there %d run", len(left))
	}

	r = a.daemon()
	var told atomic.Int32
	r.KeepWork(WorkHooks{Tell: func(string, string) error { told.Add(1); return nil }})
	comeBack(t, r, 1)
	s, info := r.Get("ada")
	a.shows(s, "I am ada")
	until(t, "it is known that nothing of her was cut off", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.desired[ada.ID].work.Cut == nil && !r.desired[ada.ID].work.Turn.IsZero()
	})
	r.mu.Lock()
	if says := r.goesOnLocked(r.desired[ada.ID], info); says != "It is at work" || told.Load() != 0 {
		t.Errorf("her lead reads %q, and she was told %d times to go on", says, told.Load())
	}
	r.mu.Unlock()
	if now := pid(s); now != was || was == "" || len(a.there.orders) != 1 {
		t.Errorf("it was %q and is %q after %d orders", was, now, len(a.there.orders))
	}
	if !info.Resumed || info.Where != "kubernetes" {
		t.Errorf("the list says %+v", info)
	}
	types(t, r, "ada", "still there?")
	a.shows(s, "heard: still there?")
	r.TidyPlaces()
	time.Sleep(50 * time.Millisecond)
	if left := a.there.runs(); len(left) != 1 {
		t.Errorf("%d run", len(left))
	}

	// One that a person stopped before does not come back, and one that nobody knows is stopped.
	a.there.set(places.Status{ID: "lost", Name: r.farName() + "bob", State: places.Ready})
	a.there.set(places.Status{ID: "of-others", Name: "speech", State: places.Ready})
	r.TidyPlaces()
	until(t, "the lost one is stopped", func() bool { return !slices.Contains(a.there.runs(), "lost") })
	if left := a.there.runs(); len(left) != 2 {
		t.Errorf("there run %v", left)
	}
}

// What a container needs for its start it gets from an Agenity that stays. One that ends does not answer any more, for
// what it hears could be lost with it, and its server for Git has ended before its line has. The next one has another
// name, and by that a container knows that a clone which was cut off is worth another try.
func TestAnAgenityThatEndsAnswersNoStart(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	run, _ := a.begin(r, SpawnSpec{})
	asks := func(path string) string {
		return strings.TrimSpace(a.in(run, "curl -sS -m 1 "+farAddress+path+" | head -c 200"))
	}
	first := asks("/which")
	if first == "" || strings.ContainsAny(first, " \n") || asks("/which") != first {
		t.Errorf("its name is %q", first)
	}
	r.Shutdown(5 * time.Second)
	for _, path := range []string{"/which", "/start", "/luggage"} {
		if got := asks(path); !strings.Contains(got, "timed out") {
			t.Errorf("one that ends answers %q to %s", got, path)
		}
	}
	r = a.daemon()
	comeBack(t, r, 1)
	run = r.farOf(infoOf(r, "ada").ID)
	if second := asks("/which"); second == "" || second == first || strings.Contains(second, " ") {
		t.Errorf("the next one is %q after %q", second, first)
	}
}

// Agenity is started again and has many agents. It comes to each after the one before has started up,
// so to the last one after minutes. Until then the container of that one calls in vain, and does not
// end itself with all that was not pushed.
func TestTheLastAgentIsStillThere(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	a.begin(r, SpawnSpec{RepoURL: a.git})
	r.Shutdown(5 * time.Second)

	r = a.daemon()
	ok(t, r.LoadAgents(t.Context(), true)) // before anything listens: it knows them, and has not come to any
	from := a.knocks.Load()
	for limit := time.Now().Add(40 * time.Second); a.knocks.Load() < from+3 && time.Now().Before(limit); { // so many are enough to end one
		time.Sleep(50 * time.Millisecond)
	}
	bring(t, r)
	until(t, "ada is back", func() bool { return len(r.Waiting()) == 0 && len(running(r)) == 1 })
	s, info := r.Get("ada")
	a.shows(s, "I am ada")
	types(t, r, "ada", "still there?")
	a.shows(s, "heard: still there?")
	if a.there.mu.Lock(); len(a.there.orders) != 1 || !info.Resumed {
		t.Errorf("after %d calls in vain it is in another container, the %d. one: %q", a.knocks.Load()-from, len(a.there.orders), info.Note)
	}
	a.there.mu.Unlock()
}

// unreadable is a list of the agents that the database does not give.
type unreadable struct {
	persistence.DesiredAgentRepository
}

func (unreadable) List(context.Context) ([]*persistence.DesiredAgent, error) {
	return nil, errors.New("database disk image is malformed")
}

// An Agenity that cannot read its agents, or one of them, does not know whose a container is. It turns
// none away and stops none, and the next one that can read them goes on with each.
func TestAnAgenityThatCannotReadItsAgents(t *testing.T) {
	for _, what := range []string{"all of them", "one of them"} {
		t.Run(what, func(t *testing.T) {
			a := newAfar(t)
			r := a.daemon()
			run, _ := a.begin(r, SpawnSpec{RepoURL: a.git})
			r.Shutdown(5 * time.Second)
			rows, err := a.store.DesiredAgents().List(t.Context())
			ok(t, err)
			if len(rows) != 1 {
				t.Fatalf("%d agents are saved", len(rows))
			}
			save := func(spec []byte) {
				row := *rows[0]
				row.Spec = spec
				ok(t, a.store.DesiredAgents().Change(t.Context(), persistence.DesiredChange{SaveAgents: []*persistence.DesiredAgent{&row}}))
			}

			r = a.daemon()
			later := a.host.Load().Later
			if !later(run.ID) {
				t.Error("it is turned away before anybody has looked whose it is")
			}
			if what == "one of them" {
				save([]byte(`{"far":`))
				ok(t, r.LoadAgents(t.Context(), true))
			} else {
				r.desiredRepo = unreadable{r.desiredRepo}
				if err := r.LoadAgents(t.Context(), true); err == nil {
					t.Fatal("they were read")
				}
			}
			if !later(run.ID) {
				t.Error("it is turned away")
			}
			r.sweep("kubernetes")
			if left := a.there.runs(); len(left) != 1 {
				t.Fatalf("there run %v", left)
			}
			if what == "one of them" {
				if _, err := r.Start("ada"); err == nil {
					t.Error("one starts that nobody can read")
				}
				now, err := a.store.DesiredAgents().List(t.Context())
				ok(t, err)
				if len(now) != 1 || string(now[0].Spec) != `{"far":` {
					t.Errorf("what nobody could read is written over: %s", now[0].Spec)
				}
				if !later(run.ID) {
					t.Error("it is turned away after somebody has tried to start its agent")
				}
			}
			r.far.ended["old"] = true
			if later("old") {
				t.Error("one that this Agenity itself has given up waits for its turn")
			}
			r.Shutdown(5 * time.Second)

			save(rows[0].Spec)
			r = a.daemon()
			comeBack(t, r, 1)
			s, info := r.Get("ada")
			a.shows(s, "I am ada")
			if a.there.mu.Lock(); len(a.there.orders) != 1 || !info.Resumed {
				t.Errorf("ada is in another container, the %d. one: %q", len(a.there.orders), info.Note)
			}
			a.there.mu.Unlock()

			// Whoever deletes the agent that nobody can read has decided about its container too.
			if what == "one of them" {
				save([]byte(`{"far":`))
				r = a.daemon()
				ok(t, r.LoadAgents(t.Context(), true))
				ok(t, r.Stop("ada"))
				if a.host.Load().Later(run.ID) {
					t.Error("its container waits for an agent that somebody has deleted")
				}
			}
		})
	}
}

// The lead hears that the computer is gone. The next agent of that name goes on from the branch.
func TestTheComputerGoesAway(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	boss := a.start2(r, "boss", "")
	start := func() *farRun {
		info, s, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "claude-code", Where: "kubernetes", RepoURL: a.git, startedBy: boss.AgentID})
		if err != nil {
			t.Fatal(err)
		}
		a.shows(s, "the code: ")
		_, _ = s.Write([]byte("1234\r"))
		a.shows(s, "I am ada")
		return r.farOf(info.ID)
	}
	run := start()
	if out := a.in(run, `echo half > half && git add half && git commit -qm half && git push -q && echo pushed`); !strings.Contains(out, "pushed") {
		t.Fatal(out)
	}
	a.there.over(run.At, places.Gone, "The node of its Pod went away.")
	until(t, "the lead hears it", func() bool {
		all := strings.Join(a.heard("boss"), "\n")
		return strings.Contains(all, `"ada" does not run any more: The node of its Pod went away.`) && strings.Contains(all, "branch agenity/ada")
	})
	until(t, "the list says that it ended", func() bool { info := infoOf(r, "ada"); return info != nil && info.Exited })
	if err := r.Stop("ada"); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(farHome); err != nil { // another computer
		t.Fatal(err)
	}
	if err := os.Mkdir(farHome, 0o700); err != nil {
		t.Fatal(err)
	}
	run = start()
	if out := a.in(run, `git branch --show-current; cat half`); out != "agenity/ada\nhalf\n" {
		t.Errorf("the next one has %q", out)
	}
	// Two at once do not share a branch.
	r.mu.Lock()
	second := r.farBranchLocked(&farRun{Repo: run.Repo}, "ada")
	r.mu.Unlock()
	if second != "agenity/ada-2" {
		t.Errorf("the second one has %s", second)
	}
}

// start2 starts an agent of this installation that works on a repository.
func (p *place) start2(r *Runtime, name, repo string) *SessionInfo {
	p.t.Helper()
	info, s, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "claude-code", Cwd: p.folder, RepoURL: repo})
	if err != nil {
		p.t.Fatal(err)
	}
	until(p.t, name+" is ready", func() bool { return strings.Contains(string(s.RingSnapshot()), "I am "+name) })
	return info
}

// A line that breaks is said, and nobody ends the agent for it.
func TestTheLineOfAnAgentBreaks(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	run, s := a.begin(r, SpawnSpec{})
	real := a.host.Load()
	other, err := line.NewHost(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{8}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	a.host.Store(other) // nobody reaches Agenity
	conn, err := real.Await(t.Context(), run.ID)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	until(t, "the page says that it is away", func() bool { return farStateOf(r, "ada").State == "away" })
	if info := infoOf(r, "ada"); info == nil || info.Exited {
		t.Error("it ended")
	}
	a.host.Store(real)
	until(t, "it is back", func() bool { return farStateOf(r, "ada").State == "runs" })
	types(t, r, "ada", "hello again")
	a.shows(s, "heard: hello again")
}

// What cannot start somewhere else is said before anything is ordered.
func TestWhatDoesNotRunElsewhere(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	r.SetVault(&fakeVault{})
	open, _ := aGitServer(t, "", "")
	for name, c := range map[string]struct {
		spec SpawnSpec
		says string
	}{
		"a program with a key beside it":    {SpawnSpec{AgentSlug: "gemini-cli", Where: "kubernetes"}, "no key of a person goes to another computer"},
		"a model without a key":             {SpawnSpec{AgentSlug: "opencode", Where: "kubernetes"}, "Agenity needs the key"},
		"a place that nobody knows":         {SpawnSpec{AgentSlug: "claude-code", Where: "moon"}, `no way to the place "moon"`},
		"a repository of this machine":      {SpawnSpec{AgentSlug: "claude-code", Where: "kubernetes", RepoURL: "/srv/git/demo"}, "over https"},
		"a private repository at strangers": {SpawnSpec{AgentSlug: "claude-code", Where: "iogrid", RepoURL: a.git}, "keeps it from its owner"},
	} {
		c.spec.Name = "ada"
		if _, _, err := r.Spawn(c.spec); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}
	if len(a.there.orders) > 0 || len(r.List()) > 0 {
		t.Errorf("there are %d orders and %d agents", len(a.there.orders), len(r.List()))
	}

	// A public one can go to strangers.
	run, _ := a.begin(r, SpawnSpec{Where: "iogrid", RepoURL: open})
	if o := a.there.orders[0]; o.Image != "example.org/agents:1" || o.Level != places.Standard {
		t.Errorf("the order is %+v", o)
	}
	if err := r.Stop("ada"); err != nil {
		t.Error(err)
	}

	// The place says no: nothing is left of it, and the sentence of the place is what one reads.
	a.there.says = &places.Refusal{Code: places.NoCredit, Message: "The credit of the workspace is used up."}
	run.place = FarPlace{}
	if _, _, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "claude-code", Where: "kubernetes"}); err == nil || !strings.Contains(err.Error(), "The credit of the workspace is used up.") {
		t.Errorf("it says %v", err)
	}
	if len(r.List()) > 0 {
		t.Error("an agent is left")
	}
}

// A computer that never calls home is given back.
func TestAComputerThatNeverCalls(t *testing.T) {
	a := newAfar(t)
	a.there.none = true
	r := a.daemon()
	r.far.pace.patience = 200 * time.Millisecond
	_, s, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "claude-code", Where: "kubernetes"})
	if err != nil {
		t.Fatal(err)
	}
	a.shows(s, "did not call home in time")
	until(t, "its container is stopped", func() bool { return len(a.there.runs()) == 0 })
}

// An agent takes its own repository along, and the account only when it has that itself: it can
// write any address into its clone.
func TestWhoseRepositoryGoesAlong(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	boss := a.start2(r, "boss", a.git)
	if repo, _, none, _ := r.farRepositoryFor("boss"); dotGit(repo) != a.git || !none {
		t.Errorf("from a folder that Agenity did not clone: %s, without an account %v", repo, none)
	}
	r.mu.Lock()
	r.info[boss.ID].folder.real = filepath.Join(a.state, "workspaces", "demo")
	r.mu.Unlock()
	b, _ := json.Marshal(map[string][]string{"demo": {GitServer(a.git)}})
	write(t, cloneServersPath(a.state), string(b))
	if repo, _, none, _ := r.farRepositoryFor("boss"); dotGit(repo) != a.git || none {
		t.Errorf("from a clone with the account: %s, without an account %v", repo, none)
	}
	r.mu.Lock()
	r.info[boss.ID].RepoURL = "https://example.org/of/others"
	r.mu.Unlock()
	if _, _, none, _ := r.farRepositoryFor("boss"); !none {
		t.Error("another server than that of its clone, and it gets the account")
	}
	if repo, _, none, _ := r.farRepositoryFor("nobody"); repo != "" || !none {
		t.Error("nobody has a repository")
	}
}

// An agent starts only where agents may, also when that is not here. One that starts here is
// one of here, whether somebody said the word or not.
func TestWhereAgentsMayStart(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	info, _, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "claude-code", Cwd: a.folder, Where: "here"})
	if err != nil {
		t.Fatal(err)
	}
	saved, id := "", ""
	r.mu.Lock()
	for _, d := range r.desired {
		saved, id = d.spec.Where, d.id
	}
	r.mu.Unlock()
	if info.Where+saved != "" || id == "" {
		t.Errorf("an agent of here is in %q, and saved in %q", info.Where, saved)
	}

	own := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", own)
	write(t, filepath.Join(own, "places.yaml"), "version: agenity.org/v1\nkind: place\nid: here\nname: This installation\ntrust: own\nready: false\n")
	for where, says := range map[string]string{"here": `the place "here"`, "moon": `the place "moon"`} {
		_, _, err := r.SpawnFor(Caller{Name: "ada", ID: id}, SpawnSpec{Name: "eve", AgentSlug: "claude-code", Where: where})
		if err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("in %s, where no agent may start: %v", where, err)
		}
	}
}

// With two accounts at one git server an agent elsewhere works with that of its project, also
// one that another agent started there. When a person removes the account it has none, and not
// that of the other person. One that began without an account gets none later, and neither does
// one that it starts. Its tickets are those of its repository.
func TestTheAccountOfAnAgentOnAnotherComputer(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	if err := SaveGitProviders(a.state, nil); err != nil {
		t.Fatal(err)
	}
	server := twoPeople(t, map[string]string{"a1": "ada", "b1": "bob"})
	repo := server + "/o/r"
	before := &farRun{Repo: repo, Account: r.farAccount(SpawnSpec{RepoURL: repo})}
	ada, bob := connect(t, a.state, server, "a1"), connect(t, a.state, server, "b1")
	r.mu.Lock()
	r.desired["lead"] = &desired{id: "lead", repo: &repo}
	r.mu.Unlock()
	for what, run := range map[string]*farRun{
		"it began before there was one":     before,
		"its account is gone, without name": {Repo: repo, Account: boundAccount{server, "gone", "", ""}},
		"its account is of another server":  {Repo: repo, Account: boundAccount{"https://elsewhere.example", ada.ID, ada.Login, ""}},
	} {
		if l, ok := r.farLogin(run); ok {
			t.Errorf("%s, and it gets that of %s", what, l.login)
		}
	}
	without := a.start2(r, "without", repo)
	r.mu.Lock()
	r.desired[without.AgentID].far = before
	r.mu.Unlock()
	if _, account, none, _ := r.farRepositoryFor("without"); account != "" || !none {
		t.Errorf("one that it starts gets %q, without an account %v", account, none)
	}

	for _, who := range []*GitProvider{ada, bob} {
		spec := SpawnSpec{RepoURL: repo, GitProvider: who.ID}
		run := &farRun{Repo: repo, Account: r.farAccount(spec)}
		if l, ok := r.farLogin(run); !ok || l.id != who.ID {
			t.Errorf("%s picked, and it gets %s, %v", who.Login, l.login, ok)
		}
		if err := bindProject(a.state, "of-"+who.Login, []gitLogin{who.login()}); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(map[string][]string{"of-" + who.Login: {server}})
		write(t, cloneServersPath(a.state), string(b))
		boss := a.start2(r, "boss-of-"+who.Login, repo)
		r.mu.Lock()
		r.info[boss.ID].folder.real = filepath.Join(a.state, "workspaces", "of-"+who.Login)
		r.mu.Unlock()
		if _, account, none, _ := r.farRepositoryFor(boss.Name); account != who.ID || none {
			t.Errorf("from the project of %s: %s, without an account %v", who.Login, account, none)
		}
	}

	run := &farRun{Repo: repo, Account: r.farAccount(SpawnSpec{RepoURL: repo, GitProvider: bob.ID})}
	if err := DeleteGitProvider(a.state, bob.ID, ""); err != nil {
		t.Fatal(err)
	}
	if l, ok := r.farLogin(run); ok {
		t.Errorf("the account of bob is removed, and it goes on as %s", l.login)
	}

	d := &desired{id: "far"}
	r.noteRepo(d, SpawnSpec{RepoURL: repo, Where: "kubernetes", startedBy: "lead"})
	if d.repo == nil || *d.repo != repo {
		t.Errorf("its tickets are of %v", d.repo)
	}
	other := &desired{id: "other"}
	if r.noteRepo(other, SpawnSpec{RepoURL: server + "/o/other", Where: "kubernetes", startedBy: "lead"}); *other.repo != "" {
		t.Errorf("it gets the tickets of %s, where nobody works", *other.repo)
	}
}

// The money for the computer stands beside that for the models, also at whoever started the
// agent, and ends it when it is used up.
func TestTheCostOfAComputer(t *testing.T) {
	a := newAfar(t)
	a.there.usd = 2
	r := a.daemon()
	boss := a.start2(r, "boss", "")
	info, s, err := r.SpawnFor(Caller{ID: boss.AgentID, Name: "boss"}, SpawnSpec{Name: "ada", AgentSlug: "claude-code", Where: "kubernetes", StatSheet: AgentStatSheet{TokenBudgetUSD: 5}})
	if err != nil {
		t.Fatal(err)
	}
	a.shows(s, "the code: ")
	run := r.farOf(info.ID)
	until(t, "it is counted", func() bool { r.mu.Lock(); defer r.mu.Unlock(); return !run.Paid.IsZero() })
	later := func(d time.Duration) {
		r.mu.Lock()
		run.Paid = run.Paid.Add(-d)
		r.mu.Unlock()
	}
	later(time.Hour)
	spent := func(name string) Spent {
		r.mu.Lock()
		defer r.mu.Unlock()
		for _, d := range r.desired {
			if d.spec.Name == name {
				return d.spent.plus(d.below)
			}
		}
		return Spent{}
	}
	near := func(s Spent, usd float64) bool { return s.USD > usd-0.01 && s.USD < usd+0.01 && s.Place == s.USD }
	until(t, "an hour is counted", func() bool { return near(spent("ada"), 2) && near(spent("boss"), 2) })
	later(2 * time.Hour)
	until(t, "it is stopped", func() bool { return len(a.there.runs()) == 0 })
	if s := spent("ada"); !near(s, 6) {
		t.Errorf("it has used %+v", s)
	}
}

// What a person and the lead read about a place is what it says now, and not what it said
// before the person connected an account.
func TestTheChoiceOfAPlace(t *testing.T) {
	a := newAfar(t)
	a.there.says, a.there.usd = &places.Refusal{Code: places.Off, Message: "ioGrid does not take agents yet."}, 0.0192
	r := a.daemon()
	choice := func(id string) PlaceChoice {
		for _, p := range r.Choices(Order{}).Places {
			if p.ID == id {
				return p
			}
		}
		t.Fatalf("there is no place %s", id)
		return PlaceChoice{}
	}
	if p := choice("iogrid"); p.Ready || p.Missing != "ioGrid does not take agents yet." || p.Code != places.Off || p.PerHour != 0.0192 {
		t.Errorf("it is %+v", p)
	}
	if p := choice("here"); !p.Ready || p.Missing != "" {
		t.Errorf("here is %+v", p)
	}
	a.there.says = nil
	if p := choice("iogrid"); p.Ready {
		t.Error("each look asks the place anew")
	}
	r.SetVault(&fakeVault{creds: map[string]fakeCred{"k": {meta: VaultCredMeta{ID: "k", Provider: "iogrid-api", Label: "grid"}, value: "the-key"}}})
	if p := choice("iogrid"); !p.Ready || p.Missing != "" {
		t.Errorf("with a key it is %+v", p)
	}
	// Until a person chose, agents may run here and where the installation set it up itself.
	can := func() (ids string) {
		for _, p := range r.Choices(Order{}).ForAgents().Places {
			ids += p.ID + p.GetKey + p.Address + " "
		}
		return ids
	}
	r.far.offers = map[string]*offer{}
	if ids := can(); ids != "here kubernetes " {
		t.Errorf("an agent can choose %s", ids)
	}
	if err := r.ChangeSetup(&[]string{"here", "iogrid"}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if ids := can(); ids != "here iogrid " {
		t.Errorf("after a person chose, an agent can choose %s", ids)
	}

	// Who names no place gets this installation, as long as the program is here.
	if at := r.PlaceFor("claude-code"); at != "" {
		t.Errorf("it starts at %s", at)
	}
	if err := os.Remove(filepath.Join(a.bin, "opencode")); err != nil {
		t.Fatal(err)
	}
	r.containerRuntime = &BareExecRuntime{}
	t.Setenv("PATH", "/usr/bin:/bin")
	if at := r.PlaceFor("opencode"); at != "iogrid" {
		t.Errorf("a program that is not here starts at %q", at)
	}
	if at := r.PlaceFor("aider"); at != "" {
		t.Errorf("a program that needs its key beside it starts at %q", at)
	}

	// A place without a way back is none.
	r.far.places["iogrid"] = FarPlace{Place: a.there}
	r.far.offers = map[string]*offer{}
	if p := choice("iogrid"); p.Ready || p.Code != places.NotPossible {
		t.Errorf("without a hub it is %+v", p)
	}
}

// What a push asks for is read before it goes on, also when it is no push of git.
func TestAPushThatNobodyCanRead(t *testing.T) {
	line := func(s string) string { return fmt.Sprintf("%04x%s", len(s)+4, s) }
	zero, one := strings.Repeat("0", 40), strings.Repeat("1", 40)
	good := line(zero+" "+one+" refs/heads/x\x00 report-status side-band-64k agent=git/2") + "0000PACK"
	read, no := readPush(strings.NewReader(good), "refs/heads/x")
	if no != nil {
		t.Fatalf("it refuses a push: %s", no.why)
	}
	var b bytes.Buffer
	_, _ = b.ReadFrom(read)
	if b.String() != good {
		t.Errorf("the server would get %q", b.String())
	}
	for name, body := range map[string]string{
		"nothing":           "",
		"no push":           "hello",
		"a length too long": "ffff",
		"a cut one":         line(zero + " " + one + " refs/heads/x")[:20],
		"a signed one":      line("push-cert\x00 report-status") + "0000",
		"a second zero":     line(zero+" "+one+" refs/heads/x\x00 report-status") + line(zero+" "+one+" refs/heads/x\x00y") + "0000",
		"a hidden branch":   line(zero+" "+one+" refs/heads/x\x00 report-status") + line(zero+" "+one+" refs/heads/main") + "0000",
		"another branch":    line(zero+" "+one+" refs/heads/x/../main\x00") + "0000",
	} {
		if _, no := readPush(strings.NewReader(body), "refs/heads/x"); no == nil {
			t.Errorf("%s goes on", name)
		}
	}
	// Of what a push can ask the server for, that goes on with which git itself pushes.
	asks := func(words string) *noPush {
		_, no := readPush(strings.NewReader(line(zero+" "+one+" refs/heads/x\x00"+words)+"0000PACK"), "refs/heads/x")
		return no
	}
	for _, words := range []string{
		"", " report-status-v2 side-band-64k quiet atomic object-format=sha1 agent=git/2.43.0-Linux session-id=1a-2b\n",
	} {
		if no := asks(words); no != nil {
			t.Errorf("%q is refused: %s", words, no.why)
		}
	}
	for words, why := range map[string]string{
		"push-options":          "without options",
		"push-options=1":        "without options",
		"push-options=":         "without options",
		"quiet\tpush-options":   "without options",
		"merge-it":              "does not know",
		"agent=git\x00merge-it": "does not know",
		"quiet=merge-it":        "does not know",
	} {
		if no := asks("report-status " + words); no == nil || !no.report || len(no.refs) != 1 || !strings.Contains(no.why, why) {
			t.Errorf("%q: %+v, want a report that says %q", words, no, why)
		}
	}
	// A program that hears no report gets the sentence.
	_, no = readPush(strings.NewReader(line(zero+" "+one+" refs/heads/main\x00")+"0000"), "refs/heads/x")
	res := httptest.NewRecorder()
	no.answer(res, strings.NewReader("PACK"))
	if res.Code != http.StatusForbidden || !strings.Contains(res.Body.String(), "pushes to x only") {
		t.Errorf("it hears %d %s", res.Code, res.Body)
	}
}
