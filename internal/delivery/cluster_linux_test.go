package delivery

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/connectors/kubernetes/pods"
	"github.com/agenity-org/agenity/connectors/kubernetes/pods/podstest"
	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
)

// In these tests a round has a Pod. The order, the program that starts Pods, its form, the line and
// what is believed are the real ones, the cluster is a stand-in (connectors/kubernetes/pods/podstest). A real one,
// with its walls and its limits, is in scripts/real-cluster.sh, points 7 to 10.

const inTheCluster = "in a box of its own in the cluster, because Agenity itself runs there"

// inCluster gives the bench a cluster.
func (b *bench) inCluster() *podstest.Cluster {
	b.t.Helper()
	b.site = Site{Kind: InCluster, Patience: 5 * time.Minute}
	c := podstest.New(b.t, pods.Audience, "CHEPHERD_MISE="+b.mise)
	p := pods.New(&pods.Cluster{Address: c.URL, TokenFile: c.TokenOfPods, Client: c.Client}, pods.Settings{
		Namespace: podstest.Namespace, Owner: "agenity", AgentImage: "example.org/agent:1", CPUs: 4, MemoryMiB: 8192, Disk: "10Gi", Pods: 20, Say: b.t.Logf})
	ctx, cancel := context.WithCancel(b.t.Context())
	over := make(chan struct{})
	go func() { defer close(over); p.Run(ctx) }()
	b.t.Cleanup(func() { cancel(); <-over })
	srv := httptest.NewServer(&pods.Handler{Pods: p, From: podstest.Agenity})
	b.t.Cleanup(srv.Close)
	b.site.Boxes = &places.Starter{Address: srv.URL, TokenFile: c.TokenOfAgenity}
	door, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		b.t.Fatal(err)
	}
	b.door = door.Addr().String()
	_ = door.Close()
	b.site.Door, b.site.Wall = "ws://"+b.door+DoorPath, "127.0.0.1:1"
	return c
}

// serves opens the door of the boxes, as cmd/rounds.go does.
func (b *bench) serves() {
	b.t.Helper()
	if b.shut != nil {
		b.shut()
	}
	l, err := net.Listen("tcp", b.door)
	if err != nil {
		b.t.Fatal(err)
	}
	srv := &http.Server{Handler: b.rounds.Door(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(l) }()
	b.shut = func() { _ = srv.Close() }
	b.t.Cleanup(b.shut)
}

// The same files as in a box on a computer, and what comes out of them is the same.
func TestEachRoundHasAPodOfItsOwn(t *testing.T) {
	b := newBench(t)
	c := b.inCluster()
	b.run()
	check := func(me, other string) string {
		return "echo " + me + " | tee ../home/mark ../tmp/mark ../cache/mark >/dev/null\nsleep 2\n" +
			"for f in ../home/mark ../tmp/mark ../cache/mark; do [ \"$(cat $f)\" = " + me + " ] || { echo \"$f is of another one\"; exit 1; }; done\n" +
			"[ ! -e leftover-" + other + " ] || exit 1\necho mine >leftover-" + me + "\n" + honest
	}
	one := b.push("feat/7-a", "a (#7)", map[string]string{"tasks/check": check("ada", "bob")})
	gitIn(t, b.clone, "checkout", "-q", "main")
	two := b.push("feat/8-b", "b (#8)", map[string]string{"tasks/check": check("bob", "ada")})
	together := false
	for range 6000 {
		n := 0
		all := b.rounds.Show(b.repo).Rounds
		for _, r := range all {
			if r.State == Runs && strings.HasPrefix(r.Step, "check") {
				n++
			}
		}
		if together = together || n == 2; together || len(all) == 2 && all[0].over() && all[1].over() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !together {
		t.Error("they did not run at once")
	}
	for _, commit := range []string{one, two} {
		r := b.ends(commit, Green)
		if r.Where != "It ran "+inTheCluster+"." {
			t.Errorf("where: %q", r.Where)
		}
		if log := read(t, b.rounds.LogFile(r.ID)); !strings.Contains(log, "It may use 4 processors, 4 GB of memory and 10 GB of disk, and take ") {
			t.Errorf("the log:\n%s", log)
		}
	}
	gitIn(t, b.clone, "checkout", "-q", "main")
	red := b.ends(b.push("feat/9-c", "c (#9)", map[string]string{"main.go": "say Bye\n"}), Red)
	if red.Step != "check" || red.First != "main.go:1:1: it does not say Hello" {
		t.Errorf("%+v", red)
	}
	b.nothingLeft(c)
	// Of all this Agenity tells the cluster nothing: not the commit, not the project, not who made it.
	for _, pod := range c.Made() {
		text, _ := json.Marshal(pod)
		for _, never := range []string{one, two, "shop", "feat/", "ben", "example.org/ada"} {
			if strings.Contains(string(text), never) {
				t.Errorf("a Pod names %q: %s", never, text)
			}
		}
	}
}

// What a change does to be believed, in a Pod.
func TestNobodyBelievesTheChangeInACluster(t *testing.T) {
	nobodyBelieves(t, func(b *bench) engine { return b.inCluster() }, false)
}

func TestNobodyBelievesTheSetupInACluster(t *testing.T) {
	nobodyBelieves(t, func(b *bench) engine { return b.inCluster() }, true)
}

// The code of a change looks for a key of the cluster.
func TestAPodHasNoKey(t *testing.T) {
	b := newBench(t)
	c := b.inCluster()
	b.run()
	// The mounts name a token also where a step may not look into its folder.
	look := ours + "env | sort\nls -laR /var/run/secrets /run/secrets 2>&1\ncat /proc/mounts\nfirst=$(cut -d' ' -f4 /proc/$p/stat)\n" +
		"for p in $p $first; do for f in environ maps mem; do head -c1 /proc/$p/$f && echo \"READ $f of $p\"; done; done\n"
	one := b.ends(b.push("feat/x", "curious (#7)", map[string]string{"tasks/check": look + honest}), Green)
	log := read(t, b.rounds.LogFile(one.ID))
	for _, never := range []string{"READ", "REACHED", "AGENITY_LINE", "KUBERNETES_", "serviceaccount", "kubernetes.io"} {
		if strings.Contains(log, never) {
			t.Errorf("%s:\n%s", never, log)
		}
	}
	if !strings.Contains(log, "ermission denied") || !strings.Contains(log, " /proc proc ") {
		t.Errorf("it did not look:\n%s", log)
	}
	b.nothingLeft(c)
}

// calls knocks at the door of the boxes.
func calls(t *testing.T, to, as, pass, key string) error {
	t.Helper()
	_, own, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	in, err := line.Call(ctx, line.Door{To: to, As: as, Token: pass, Key: key}, own, func(ctx context.Context) (net.Conn, error) { return line.Dial(ctx, to) })
	if err == nil {
		in.Close()
	}
	return err
}

// The door is on a port of its own, and a stranger there gets nothing.
func TestTheDoorOfTheBoxes(t *testing.T) {
	b := newBench(t)
	b.inCluster()
	r := b.open()
	for path, want := range map[string]int{"/": 404, "/api/v1/rounds": 404, "/mcp": 404, "/line": 404, DoorPath: http.StatusUpgradeRequired} {
		res, err := http.Get("http://" + b.door + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("%s answers %d", path, res.StatusCode)
		}
	}
	// Whoever has no pass, or the pass of another one, does not come in.
	pass := r.boxes.host.Invite("r1-abcdefgh", time.Minute)
	for name, door := range map[string][2]string{"no box": {"r2-abcdefgh", pass}, "a guess": {"r1-abcdefgh", "x"}} {
		if box := calls(t, b.site.Door, door[0], door[1], r.boxes.host.Fingerprint()); box == nil {
			t.Errorf("%s comes in", name)
		}
	}
	if err := calls(t, b.site.Door, "r1-abcdefgh", pass, r.boxes.host.Fingerprint()); err != nil {
		t.Errorf("the box itself: %v", err)
	}
	if err := calls(t, b.site.Door, "r1-abcdefgh", pass, r.boxes.host.Fingerprint()); err == nil {
		t.Error("the pass counts twice")
	}
}

// What a cluster does to a Pod is said as what it is, and nothing of it makes a round green. The change is
// to blame for a limit within which a check has passed before, and never for a computer that goes away.
func TestHowAClusterEndsAPod(t *testing.T) {
	for name, c := range map[string]struct {
		says  map[string]any
		new   bool // no check of this project has passed yet
		state string
		words string
		limit string
		help  string
		twice bool
	}{
		"its memory is used up":        {podstest.NoMemory, false, Red, "Check needed more than the 4 GB of memory that a box may use.", limitMemory, helpRaise, false},
		"it wrote too much":            {podstest.TooMuch, false, Red, "Check wrote more than the 10 GB that a box may write.", limitDisk, mostHere(), false}, // the cluster gives no more
		"the same in a new project":    {podstest.TooMuch, true, Broke, "Check wrote more than the 10 GB that a box may write. No check of this project has passed within that yet", limitDisk, mostHere(), false},
		"its computer went away":       {podstest.NodeGone, false, Broke, "The box broke in the middle of check", "", helpBoxThere, true},
		"the same in a project so new": {podstest.NodeGone, true, Broke, "The box broke in the middle of check", "", helpBoxThere, true},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			cluster := b.inCluster()
			b.run()
			if !c.new {
				b.passed()
			}
			commit := b.push("feat/x", "x (#7)", map[string]string{"tasks/check": "sleep 20\n" + honest})
			for tries := 1; tries <= 2; tries++ {
				b.until(commit, func(r Round) bool { return r.Step == "check" && r.State == Runs && r.Tries == tries })
				time.Sleep(200 * time.Millisecond)
				cluster.End(c.says)
				if !c.twice {
					break
				}
			}
			one := b.ends(commit, c.state)
			if !strings.HasPrefix(one.Words, c.words) || one.Limit != c.limit || one.Help != c.help || (one.Tries == 2) != c.twice || (one.First != "") != (c.state == Red) {
				t.Errorf("%+v", one)
			}
			if got := b.rounds.MayClose(t.Context(), b.repo, 7); got == "" {
				t.Error("its ticket may be closed")
			}
			b.nothingLeft(cluster)
		})
	}
}

// A cluster without room: the round waits for it, and the page says so.
func TestARoundWaitsForTheCluster(t *testing.T) {
	b := newBench(t)
	c := b.inCluster()
	b.run()
	first := b.ends(b.push("feat/w", "w (#6)", nil), Green)
	b.stop()
	// The wait is no part of the limit. So it is longer than the limit, and that longer than a round takes on this computer.
	b.limit = 2*first.Over.Sub(*first.Began) + time.Second
	c.Hold(podstest.NoRoom)
	b.run()
	commit := b.push("feat/x", "x (#7)", nil)
	one := b.until(commit, func(r Round) bool {
		return r.Waiting != nil && strings.HasPrefix(r.Waiting.Why, "No computer of the cluster has")
	})
	if one.State != Runs || len(c.Left()) != 1 {
		t.Errorf("%+v %+v, and %q are there", one, one.Waiting, c.Left())
	}
	time.Sleep(b.limit + time.Second)
	room := time.Now()
	c.Hold(nil)
	if one = b.ends(commit, Green); one.Tries != 1 || one.Waiting != nil || one.Began.Before(room) {
		t.Errorf("there was room at %v, and %+v", room, one)
	}
	for _, step := range one.Took {
		if step.Seconds > b.limit.Seconds() {
			t.Errorf("the wait is in %+v", step)
		}
	}

	// A quota is full: there is no Pod at all, and it is no fault of anybody.
	c.Refuse(`pods "x" is forbidden: exceeded quota: agents, requested: requests.memory=4Gi, used: requests.memory=30Gi, limited: requests.memory=32Gi`)
	commit = b.push("feat/y", "y (#8)", map[string]string{"tasks/check": "true\n" + honest})
	one = b.until(commit, func(r Round) bool { return r.State == Waits && r.Waiting != nil && r.Waiting.Why != "" })
	if one.Tries != 0 {
		t.Errorf("%+v %+v", one, one.Waiting)
	}
	t.Log(one.Waiting.Why)
}

// hurry lets the rounds that wait a minute begin now.
func (b *bench) hurry() {
	b.rounds.mu.Lock()
	defer b.rounds.mu.Unlock()
	for id := range b.rounds.waits {
		b.rounds.waits[id] = time.Now()
	}
}

// soonTired is a patience that a test can wait for. A box that runs has no longer than that to call, and with the race
// check, or beside much else, its program has needed more than 300 ms to begin.
const soonTired = 4 * time.Second

// Until its box calls nothing of a change has run. So whatever the cluster does until then, and however
// often, is no fault of the change, uses up no try and lets nobody close the ticket.
func TestWhatAClusterDoesBeforeTheChecksBegin(t *testing.T) {
	for name, c := range map[string]struct {
		hold  map[string]any
		then  func(*podstest.Cluster)
		waits string
		help  string // "" where it ends by itself
	}{
		"the image cannot be fetched": {podstest.NoImage, nil, "The cluster cannot fetch the image. It tries again. It says: Back-off pulling image", helpImage},
		"nobody has room":             {podstest.NoRoom, nil, "No computer of the cluster has", helpGoesOn},
		"its computer goes away":      {podstest.SlowImage, func(c *podstest.Cluster) { c.End(podstest.NodeGone) }, "The computer of the cluster went away with it. The check begins again.", ""},
		"somebody takes it away":      {podstest.SlowImage, (*podstest.Cluster).Take, "Somebody took its Pod away. The check begins again.", ""},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			cluster := b.inCluster()
			if c.then == nil { // the others wait for what happens, and for no time
				b.site.Patience = soonTired
			}
			cluster.Hold(c.hold)
			b.run()
			commit := b.push("feat/x", "x (#7)", nil)
			for times := 1; times <= 3; times++ {
				b.until(commit, func(r Round) bool { return len(cluster.Made()) == times && r.State == Runs && r.Waiting != nil })
				if c.then != nil {
					c.then(cluster)
				}
				one := b.until(commit, func(r Round) bool { return r.State != Runs })
				if one.State != Waits || one.Tries != 0 || one.Waiting == nil || !strings.HasPrefix(one.Waiting.Why, c.waits) || one.Waiting.Help != c.help {
					t.Fatalf("after %d: %+v %+v", times, one, one.Waiting)
				}
				b.rounds.tellWaiting()
				if got := b.rounds.MayClose(t.Context(), b.repo, 7); !strings.Contains(got, map[bool]string{true: "is not over", false: "cannot begin: " + c.waits}[c.help == ""]) {
					t.Errorf("its ticket may be closed: %q", got)
				}
				if times == 3 {
					cluster.Hold(nil)
				}
				b.hurry()
			}
			if one := b.ends(commit, Green); one.Tries != 1 {
				t.Errorf("%+v", one)
			}
			b.nothingLeft(cluster)
		})
	}
}

// In a cluster a round that waits for its box has begun already. Whoever is told of long waits hears of
// it like of the others: the lead and the person, once, with since when and what helps.
func TestALongWaitInAClusterIsHeard(t *testing.T) {
	b := newBench(t)
	c := b.inCluster()
	c.Hold(podstest.NoRoom)
	b.run()
	r := b.rounds
	r.mu.Lock()
	r.patient = 200 * time.Millisecond
	r.mu.Unlock()
	commit := b.push("feat/x", "x (#7)", nil)
	one := b.until(commit, func(r Round) bool { return r.Heard })
	if one.State != Runs || one.Lacks == nil || one.Waiting == nil || one.Waiting.Help != helpGoesOn {
		t.Errorf("%+v %+v", one, one.Waiting)
	}
	if got := r.MayClose(t.Context(), b.repo, 7); !strings.Contains(got, "cannot begin: No computer of the cluster has") {
		t.Errorf("its ticket: %q", got)
	}
	time.Sleep(500 * time.Millisecond) // it goes on to wait, and nobody hears it again
	for who, heard := range map[string][]string{"the lead": b.agents.heard("lead"), "the person": b.toPerson()} {
		if len(heard) != 1 || !strings.Contains(heard[0], "No computer of the cluster has") || !strings.Contains(heard[0], "and cannot begin") {
			t.Errorf("%s heard %q", who, heard)
		}
	}
	c.Hold(nil)
	if one = b.ends(commit, Green); one.Lacks != nil || one.Heard || one.Tries != 1 {
		t.Errorf("%+v", one)
	}
}

// An image that is on its way is waited for: whoever ends the Pod begins it anew, and it is never there.
func TestARoundWaitsForASlowImage(t *testing.T) {
	b := newBench(t)
	c := b.inCluster()
	b.site.Patience = soonTired
	c.Hold(podstest.SlowImage)
	b.run()
	commit := b.push("feat/x", "x (#7)", nil)
	b.until(commit, func(r Round) bool {
		return r.Waiting != nil && r.Waiting.Why == "The computer of the cluster fetches the image of the box."
	})
	time.Sleep(soonTired + time.Second)
	c.Hold(nil)
	if one := b.ends(commit, Green); one.Tries != 1 || forRounds(c) != 1 {
		t.Errorf("%d Pods for %+v", forRounds(c), one)
	}
}

// forRounds is how many Pods the cluster took for a round of checks. One that keeps the tools of the main branch comes by itself after a round.
func forRounds(c *podstest.Cluster) (n int) {
	for _, pod := range c.Made() {
		if text, _ := json.Marshal(pod); strings.Contains(string(text), `"a round of checks"`) {
			n++
		}
	}
	return n
}

// A network that keeps no rule: then no code of a change comes into a Pod, and the page says why.
func TestAClusterWithoutAWall(t *testing.T) {
	b := newBench(t)
	c := b.inCluster()
	tools, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tools.Close()
	b.site.Wall = tools.Addr().String()
	b.run()
	commit := b.push("feat/x", "x (#7)", nil)
	b.until(commit, func(r Round) bool {
		return r.State == Waits && r.Waiting != nil && strings.HasPrefix(r.Waiting.Why, "This cluster does not keep a box from its network")
	})
	b.hurry()
	one := b.ends(commit, Green)
	if one.Where != "It ran beside Agenity, because this cluster does not keep a box from its network: it needs a network that holds a NetworkPolicy." || len(c.Made()) != 1 {
		t.Errorf("%q, and %d Pods", one.Where, len(c.Made()))
	}
}

// Agenity ends in the middle, also while a Pod still waits for a computer. The next one removes it.
func TestNoPodOutlivesItsAgenity(t *testing.T) {
	b := newBench(t)
	c := b.inCluster()
	c.Hold(podstest.NoRoom)
	b.run()
	commit := b.push("feat/x", "x (#7)", nil)
	b.until(commit, func(r Round) bool { return len(c.Left()) == 1 })
	// One that was killed has said goodbye to nobody.
	if _, err := b.site.Start(t.Context(), places.Order{ID: "r9-left", Name: "a round of checks", Job: true, CPUs: 1, MemoryMiB: 512, DiskMiB: 512, EndsAfter: time.Minute,
		Arguments: []string{BoxCommand, boxFirst}, Settings: map[string]string{"AGENITY_LINE": "{}"}}); err != nil {
		t.Fatal(err)
	}
	b.stop()
	if left := c.Left(); !slices.Equal(left, []string{"agenity-r9-left"}) {
		t.Errorf("after the end: %q", left)
	}
	c.Hold(nil)
	b.open()
	b.goOn()
	if one := b.ends(commit, Green); one.Tries != 2 {
		t.Errorf("%+v", one)
	}
	b.nothingLeft(c)
}

// What a person can set follows what the cluster gives.
func TestTheSizeOfABoxInACluster(t *testing.T) {
	b := newBench(t)
	b.inCluster()
	r := b.open()
	w := r.findPlace(t.Context())
	if w.Place != InBox || w.Kind != InCluster || w.Limits != (Limits{MemoryMiB: 4096, DiskMiB: 10240, AtOnce: 2, Tries: 4}) || w.Cores != 4 || w.Most != 8192 || w.MostDisk != 10240 {
		t.Errorf("%+v", w)
	}
	if w.Words != "Each check runs "+inTheCluster+"." {
		t.Errorf("%q", w.Words)
	}
	for want, s := range map[string]Settings{
		"The cluster gives a box at most 8 GB of memory.": {Limits: Limits{MemoryMiB: 16 << 10}},
		"The cluster gives a box at most 10 GB of disk.":  {Limits: Limits{DiskMiB: 20 << 10}},
		"": {Limits: Limits{MemoryMiB: 8 << 10, DiskMiB: 5 << 10}},
	} {
		got := ""
		if err := r.Set(s); err != nil {
			got = err.Error()
		}
		if got != want {
			t.Errorf("%+v: %q, want %q", s, got, want)
		}
	}
	if w := r.where(t.Context()); cmp.Or(w.waits, w.room(1)).words != "" || w.room(2).words != "2 checks run, and no more run at once." {
		t.Errorf("%+v: %q", w, w.room(1))
	}
}
