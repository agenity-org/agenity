package delivery

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/connectors/kubernetes/pods"
	"github.com/agenity-org/agenity/connectors/kubernetes/pods/podstest"
	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
)

// building is a cluster behind a wall. All that lies between it and Agenity is the one connection that
// it opened.
type building struct {
	*podstest.Cluster
	post   *line.Post
	orders *pods.Handler
	way    *places.Starter
	mu     sync.Mutex
	open   []net.Conn
	n      int         // how often it has called
	away   bool        // the way out is cut
	up     func() bool // Agenity sees its line
	gone   bool        // a person has taken it out
	new    bool        // it has not called since its last command was made
	old    bool        // its program knows nothing of boxes
	wall   string      // what a box there must not reach
}

// is changes one of these.
func (at *building) is(so func()) {
	at.mu.Lock()
	defer at.mu.Unlock()
	so()
}

// cut ends its line, and returns when Agenity knows it. Until away is false again it stays so.
func (at *building) cut(away bool) {
	at.mu.Lock()
	at.away = away
	for _, c := range at.open {
		_ = c.Close()
	}
	at.open = nil
	at.mu.Unlock()
	for range 1000 {
		if at.up() != away {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// inBuilding gives the bench a cluster in a building of its own that a person can choose, "cellar". env is
// of its image.
func (b *bench) inBuilding(env ...string) *building {
	b.t.Helper()
	at := &building{Cluster: podstest.New(b.t, pods.Audience, append([]string{"CHEPHERD_MISE=" + b.mise}, env...)...)}
	p := pods.New(&pods.Cluster{Address: at.URL, TokenFile: at.TokenOfPods, Client: at.Client}, pods.Settings{
		Namespace: podstest.Namespace, Owner: "agenity", AgentImage: "example.org/agent:1", CPUs: 4, MemoryMiB: 8192, Disk: "10Gi", Pods: 20, Say: b.t.Logf,
		KeepJob: cmp.Or(b.keepJob, 3*time.Second)})
	host, err := line.NewHost(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{3}, 32)))
	if err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(host.Close)
	outside, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(func() { _ = outside.Close() })
	go func() {
		for {
			c, err := outside.Accept()
			if err != nil {
				return
			}
			go func() { _ = host.Serve(c) }()
		}
	}()
	host.Carried = func(_, door string) func(net.Conn) {
		if door != "box" {
			return nil
		}
		return func(c net.Conn) { b.rounds.Serve(c) }
	}
	at.orders, at.wall = &pods.Handler{Pods: p}, "127.0.0.1:1" // Agenity knows neither address, only the program there does
	at.post = &line.Post{
		Door: line.Door{To: "agenity", As: "cellar", Token: host.Invite("cellar", time.Hour), Key: host.Fingerprint()},
		Key:  ed25519.NewKeyFromSeed(bytes.Repeat([]byte{4}, 32)), Say: b.t.Logf,
		Orders: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			at.mu.Lock()
			old, orders := at.old, *at.orders
			orders.Wall = at.wall
			at.mu.Unlock()
			if old && r.URL.Path == "/v1/most" {
				w.WriteHeader(http.StatusNotFound)
				_ = json.NewEncoder(w).Encode(places.ErrNotThere)
				return
			}
			orders.OverLine().ServeHTTP(w, r)
		}),
		Dial: func(context.Context) (net.Conn, error) {
			at.mu.Lock()
			defer at.mu.Unlock()
			if at.away {
				return nil, &net.OpError{Op: "dial", Err: io.ErrClosedPipe}
			}
			c, err := net.Dial("tcp", outside.Addr().String())
			if err == nil {
				at.open = append(at.open, c)
				at.n++
			}
			return c, err
		},
	}
	ctx, cancel := context.WithCancel(context.Background())
	var over sync.WaitGroup
	over.Go(func() { p.Run(ctx) })
	over.Go(func() { _ = at.post.Run(ctx) })
	b.t.Cleanup(func() { cancel(); over.Wait() })
	door := httptest.NewServer(at.post.ServePost("box")) // in the building, for its boxes
	b.t.Cleanup(door.Close)
	p.Alone(at.post.Away)
	at.orders.Door = "ws" + strings.TrimPrefix(door.URL, "http")
	at.way = places.Called("cellar", func(ctx context.Context) (net.Conn, error) { return host.Orders(ctx, "cellar") })
	at.up = func() bool { is, _ := host.Line("cellar"); return is }
	b.others = func() []Cluster { // as cmd/rounds.go makes them
		at.mu.Lock()
		defer at.mu.Unlock()
		if at.gone {
			return nil
		}
		is := Cluster{Site: Site{ID: "cellar", Name: "cellar", Kind: InBuilding, Patience: 5 * time.Minute, Door: line.Beside + "box"}}
		if at.new {
			return []Cluster{is}
		}
		is.Boxes, is.Since = at.way, time.Now().Add(-12*time.Minute)
		is.Here = at.up()
		return []Cluster{is}
	}
	if _, err := host.Await(b.t.Context(), "cellar"); err != nil {
		b.t.Fatal(err)
	}
	for end := time.Now().Add(time.Minute); ; time.Sleep(time.Millisecond) { // it takes no order before it has read its cluster
		if _, synced := p.List(); synced {
			return at
		}
		if time.Now().After(end) {
			b.t.Fatal("the building does not read its cluster")
		}
	}
}

// The orders go out over the line that the building opened, and the box calls home through it.
func TestARoundRunsInABuildingThatCalls(t *testing.T) {
	b := newBench(t)
	at := b.inBuilding()
	b.run()
	b.choose("cellar")
	r := b.ends(b.push("feat/7-a", "a (#7)", map[string]string{"tasks/check": "curl -s -o /dev/null -w '%{http_connect} for a stranger\\n' https://stranger.example.org/\n" + honest}), Green)
	if log := read(t, b.rounds.LogFile(r.ID)); !strings.Contains(log, "403 for a stranger") {
		t.Errorf("a box there gets to other hosts than one here:\n%s", log)
	}
	red := b.ends(b.push("feat/9-c", "c (#9)", map[string]string{"main.go": "say Bye\n"}), Red)
	if red.First != "main.go:1:1: it does not say Hello" {
		t.Errorf("%+v", red)
	}
	b.nothingLeft(at.Cluster)
	if len(at.Made()) < 2 {
		t.Errorf("%d Pods in the building", len(at.Made()))
	}
	at.mu.Lock()
	defer at.mu.Unlock()
	if at.n != 1 {
		t.Errorf("%d connections left the building, want one", at.n)
	}
}

// The way out of the building is cut in the middle of a check. Nobody can know then what came out, so
// it is not red, and it runs again when the building calls again.
func TestTheLineOfABuildingBreaksInTheMiddle(t *testing.T) {
	b := newBench(t)
	at := b.inBuilding()
	b.run()
	b.choose("cellar")
	commit := b.push("feat/7-a", "a (#7)", map[string]string{"tasks/check": "sleep 3\n" + honest})
	for end := time.Now().Add(time.Minute); ; time.Sleep(10 * time.Millisecond) {
		if all := b.rounds.Show(b.repo).Rounds; len(all) == 1 && all[0].State == Runs && strings.HasPrefix(all[0].Step, "check") {
			break
		}
		if time.Now().After(end) {
			t.Fatal("its check does not run")
		}
	}
	at.cut(true)
	time.Sleep(time.Second)
	at.cut(false)
	r := b.ends(commit, Green)
	if r.Reds != 0 {
		t.Errorf("a line that broke counts against the change: %+v", r)
	}
	at.keepsNothing(t)
}

// keepsNothing waits until the building has no Pod of ours any more.
func (at *building) keepsNothing(t *testing.T) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); len(at.Left()) > 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the building keeps %q", at.Left())
		}
	}
}

// waitsThere pushes something that gets no room in the building, and returns when Agenity knows that its Pod
// waits there.
func (b *bench) waitsThere(branch string) (commit string) {
	b.t.Helper()
	commit = b.push(branch, "waits (#7)", map[string]string{"waits": branch})
	b.until(commit, func(r Round) bool {
		return r.Waiting != nil && strings.HasPrefix(r.Waiting.Why, "No computer of the cluster has")
	})
	return commit
}

// Somebody else's cluster keeps nothing of ours, whatever becomes of the line. Each of these Pods still
// waits for a computer, so none ends by itself.
func TestABuildingKeepsNoPodOfOurs(t *testing.T) {
	was := asksAgain
	asksAgain = 200 * time.Millisecond
	t.Cleanup(func() { asksAgain = was })
	t.Run("the line stays away for good", func(t *testing.T) {
		b := newBench(t)
		at := b.inBuilding()
		at.Hold(podstest.NoRoom)
		b.run()
		b.choose("cellar")
		b.waitsThere("feat/7-a")
		at.cut(true)
		at.keepsNothing(t)
	})
	t.Run("a newer push while the line is away for a moment", func(t *testing.T) {
		b := newBench(t)
		b.keepJob = time.Hour // so it is not the building that takes it away
		at := b.inBuilding()
		at.Hold(podstest.NoRoom)
		b.run()
		b.choose("cellar")
		old := b.waitsThere("feat/7-a")
		at.cut(true)
		commit := b.push("feat/7-a", "newer (#7)", map[string]string{"newer": "x\n"})
		b.until(old, func(r Round) bool { return r.State == Ended })
		at.Hold(nil)
		at.cut(false)
		b.ends(commit, Green)
		at.keepsNothing(t)
	})
	t.Run("a moment without a line takes nothing away", func(t *testing.T) {
		b := newBench(t)
		at := b.inBuilding()
		at.Hold(podstest.NoRoom)
		b.run()
		b.choose("cellar")
		commit := b.waitsThere("feat/7-a")
		at.cut(true)
		at.cut(false)
		at.Hold(nil)
		b.ends(commit, Green)
		if n := forRounds(at.Cluster); n != 1 {
			t.Errorf("%d Pods for one round: what waits for an image would begin anew at each breath of the line", n)
		}
	})
}

// A token of the cluster is asked for at the port also when nobody was named who may come in.
func TestTheOrdersOfALineAreAtNoPort(t *testing.T) {
	c := podstest.New(t, pods.Audience)
	p := pods.New(&pods.Cluster{Address: c.URL, TokenFile: c.TokenOfPods, Client: c.Client}, pods.Settings{Namespace: podstest.Namespace, Owner: "agenity", AgentImage: "example.org/agent:1"})
	srv := httptest.NewServer(&pods.Handler{Pods: p})
	defer srv.Close()
	for _, path := range []string{"/v1/most", "/v1/pods"} {
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s says %d to anybody", path, res.StatusCode)
		}
	}
}
