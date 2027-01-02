package delivery

import (
	"cmp"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/connectors/kubernetes/pods/podstest"
	boxjobs "github.com/agenity-org/agenity/connectors/podman"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/places/podmantest"
)

// A person has chosen a cluster of their own for the checks (docs/adr/0045, point 5). In these tests
// Agenity has a podman that works, so whatever goes there without having been sent there is seen.

// ranHere are the boxes that podman has started.
func ranHere(e *podmantest.Engine) (all []string) {
	for _, call := range e.Calls() {
		if strings.HasPrefix(call, "run ") || strings.Contains(call, " run ") {
			all = append(all, call)
		}
	}
	return all
}

func (b *bench) choose(id string) {
	b.t.Helper()
	b.rounds.mu.Lock()
	s := b.rounds.kept.Settings
	b.rounds.mu.Unlock()
	s.At = id
	if err := b.rounds.Set(s); err != nil {
		b.t.Fatal(err)
	}
}

const ranInTheCellar = "It ran in a box of its own in the cluster cellar, which was chosen for the checks."

// Whatever stands in the way in the chosen cluster: the round waits for it and says what helps, its ticket
// stays open, and it runs nowhere else. When it is over the round runs there by itself.
func TestTheChosenClusterOrNowhere(t *testing.T) {
	open := httptest.NewServer(http.NotFoundHandler())
	defer open.Close()
	for name, c := range map[string]struct {
		now, then func(*building)
		why, help string
	}{
		"its line is down": {func(at *building) { at.cut(true) }, func(at *building) { at.cut(false) }, "The cluster cellar has not called for 12 minutes.", helpBuilding},
		"it was taken out": {func(at *building) { at.is(func() { at.gone = true }) }, func(at *building) { at.is(func() { at.gone = false }) },
			"The cluster cellar, which you chose for the checks, is not connected any more.", helpChoose},
		"it waits for a new command": {func(at *building) { at.is(func() { at.new = true }) }, func(at *building) { at.is(func() { at.new = false }) }, "The cluster cellar has not called yet.", helpNotCalled},
		"its network keeps no rule": {func(at *building) { at.is(func() { at.wall = strings.TrimPrefix(open.URL, "http://") }) }, func(at *building) { at.is(func() { at.wall = "127.0.0.1:1" }) },
			"The cluster cellar does not keep a box from its network, so no check runs there.", helpWall},
		"nobody there has room": {func(at *building) { at.Hold(podstest.NoRoom) }, func(at *building) { at.Hold(nil) }, "No computer of the cluster has", helpGoesOn},
		"it may have no more": {func(at *building) {
			at.Refuse(`pods "x" is forbidden: exceeded quota: agents, requested: requests.memory=4Gi, used: requests.memory=30Gi, limited: requests.memory=32Gi`)
		}, func(at *building) { at.Refuse("") }, "The share of the cluster that this installation has is full.", helpGoesOn},
		"its program is too old": {func(at *building) { at.is(func() { at.old = true }) }, func(at *building) { at.is(func() { at.old = false }) }, "What Agenity has installed in the cluster cellar is of an older version.", helpGoesOn},
	} {
		t.Run(name, func(t *testing.T) {
			was := triesWall
			triesWall = 200 * time.Millisecond
			t.Cleanup(func() { triesWall = was })
			b := newBench(t)
			here := b.standIn()
			at := b.inBuilding()
			b.run()
			b.choose("cellar")
			c.now(at)
			b.forgets()
			commit := b.push("feat/x", "x (#7)", nil)
			for range 3 { // however often it is tried
				one := b.until(commit, func(r Round) bool { return r.Waiting != nil && r.Waiting.Why != "" && r.Waiting.Help != "" })
				if one.Tries > 1 || !strings.HasPrefix(one.Waiting.Why, c.why) || one.Waiting.Help != c.help {
					t.Fatalf("%+v %+v", one, one.Waiting)
				}
				b.rounds.tellWaiting()
				if got := b.rounds.MayClose(t.Context(), b.repo, 7); !strings.Contains(got, "cannot begin: "+c.why) {
					t.Errorf("its ticket may be closed: %q", got)
				}
				b.forgets()
				b.hurry()
				time.Sleep(200 * time.Millisecond)
			}
			c.then(at)
			b.forgets()
			b.hurry()
			if one := b.ends(commit, Green); one.Where != ranInTheCellar || one.Cluster != "cellar" {
				t.Errorf("%+v", one)
			}
			if ran := ranHere(here); len(ran) > 0 || b.rounds.noBox != "" {
				t.Errorf("it ran where nobody has sent it: %q", ran)
			}
		})
	}
}

// Its boxes break before they call. In Agenity's own place the rounds run beside it then for a while. A
// chosen one is the only one, so nobody knows how the push is, and it is tried there again.
func TestTheChosenClusterStartsNoBox(t *testing.T) {
	b := newBench(t)
	here := b.standIn()
	at := b.inBuilding()
	b.run()
	b.choose("cellar")
	at.Hold(map[string]any{"phase": "Failed", "containerStatuses": []map[string]any{{"name": "main", "state": map[string]any{"terminated": map[string]any{"exitCode": 126, "message": "exec format error"}}}}})
	commit := b.push("feat/x", "x (#7)", nil)
	one := b.ends(commit, Broke)
	if !strings.HasPrefix(one.Words, "The box did not start") || one.Next == nil || one.Help != helpNoStart {
		t.Errorf("%+v", one)
	}
	at.Hold(nil)
	b.goesOn()
	b.becomes(commit, Green)
	if ran := ranHere(here); len(ran) > 0 || b.rounds.noBox != "" {
		t.Errorf("it ran where nobody has sent it: %q", ran)
	}
}

// The person chooses another place while rounds wait for the first one. They begin in the new one at
// once: also one whose Pod waits for a computer there, and one that nobody could run.
func TestAnotherPlaceIsChosen(t *testing.T) {
	b := newBench(t)
	here := b.standIn()
	at := b.inBuilding()
	b.run()
	b.rounds.pause = time.Hour
	b.choose("cellar")
	at.Hold(podstest.NoRoom)
	held := b.push("feat/x", "x (#7)", nil)
	b.until(held, func(r Round) bool { return r.State == Runs && r.Waiting != nil && len(at.Left()) == 1 })
	b.choose("")
	if one := b.ends(held, Green); one.Where != "It ran in a box of its own on this computer, because podman is here." || one.Tries != 1 || one.Cluster != "" || one.Waiting != nil {
		t.Errorf("%+v", one)
	}
	if left := at.Left(); len(left) > 0 {
		t.Errorf("its Pod still waits there: %q", left)
	}

	at.Hold(nil)
	rounds := func() []string { // the box that packs the tools for the next ones begins at some moment after a round
		return slices.DeleteFunc(ranHere(here), func(call string) bool { return strings.Contains(call, "-stock-") })
	}
	ran := len(rounds())
	here.Put("fault", "the lock is held")
	b.forgets()
	away := b.push("feat/y", "y (#8)", map[string]string{"y": "y\n"})
	b.until(away, func(r Round) bool {
		return r.Waiting != nil && r.Waiting.Why == "Podman does not answer: the lock is held"
	})
	b.choose("cellar")
	if one := b.ends(away, Green); one.Where != ranInTheCellar || len(rounds()) != ran {
		t.Errorf("%+v, and podman was asked for %q", one, rounds()[ran:])
	}
}

// The choice, the sizes and the name are kept on the disk, and somebody else reads the ticket: at the Git
// server a cluster of the person has no name.
func TestTheChoiceIsKeptAndNotTold(t *testing.T) {
	b := newBench(t)
	here := b.standIn()
	at := b.inBuilding()
	b.run()
	b.choose("cellar")
	b.stop()
	b.open()
	b.goOn()
	b.ends(b.push("feat/7-a", "a (#7)", nil), Green)
	if is := b.rounds.Show(""); is.Settings.At != "cellar" || is.Where.Words != "Each check runs in a box of its own in the cluster cellar, because you chose it." || is.Where.Kind != InBuilding || is.Own != OnComputer ||
		!slices.Equal(is.Clusters, []Offered{{ID: "cellar", Name: "cellar"}}) {
		t.Errorf("the page: %+v, %+v", is.Where, is.Clusters)
	}
	at.cut(true)
	b.forgets()
	b.rounds.findPlace(t.Context())
	if is := b.rounds.Show(""); is.Where.Words != "The checks wait. The cluster cellar has not called for 12 minutes." || !strings.HasSuffix(is.Where.Help, "Or choose another place for them.") || is.Clusters[0].Away == "" {
		t.Errorf("the page: %+v, %+v", is.Where, is.Clusters)
	}
	b.server.mu.Lock()
	defer b.server.mu.Unlock()
	told := slices.Concat(b.server.comments, b.server.statuses)
	if !slices.ContainsFunc(told, func(s string) bool {
		return strings.Contains(s, "in a box of its own in another cluster, which was chosen for the checks.")
	}) ||
		slices.ContainsFunc(told, func(s string) bool { return strings.Contains(s, "cellar") }) {
		t.Errorf("the Git server is told %q", told)
	}
	if ran := ranHere(here); len(ran) > 0 {
		t.Errorf("it ran where nobody has sent it: %q", ran)
	}
}

func TestWhatCanBeChosen(t *testing.T) {
	b := newBench(t)
	at := b.inBuilding()
	r := b.open()
	at.is(func() { at.new = true })
	if is := r.Show(""); len(is.Clusters) > 0 {
		t.Errorf("one that has never called is offered: %+v", is.Clusters)
	}
	for id, want := range map[string]string{"attic": "There is no such cluster (any more).", "cellar": "The cluster cellar has not called yet."} {
		if err := r.Set(Settings{At: id}); err == nil || err.Error() != want {
			t.Errorf("%s: %v", id, err)
		}
	}
	at.is(func() { at.new = false })
	// What was right for another place can be more than this one gives.
	if err := r.Set(Settings{At: "cellar", Limits: Limits{MemoryMiB: 64 << 10, DiskMiB: 50 << 10}}); err != nil {
		t.Fatal(err)
	}
	if w := r.findPlace(t.Context()); w.MemoryMiB != 8192 || w.DiskMiB != 10240 || w.Most != 8192 || w.Kind != InBuilding {
		t.Errorf("%+v", w)
	}
	if err := r.Set(Settings{At: "cellar", Limits: Limits{MemoryMiB: 65 << 10}}); err == nil || err.Error() != "The cluster gives a box at most 8 GB of memory." {
		t.Error(err)
	}
	// It is gone, and the other settings can still be changed.
	at.is(func() { at.gone = true })
	if err := r.Set(Settings{At: "cellar", Limits: Limits{AtOnce: 2}}); err != nil {
		t.Error(err)
	}
	if is := r.Show(""); len(is.Clusters) != 1 || is.Clusters[0].Name != "cellar" || !strings.HasSuffix(is.Clusters[0].Away, "is not connected any more.") {
		t.Errorf("%+v", is.Clusters)
	}
	if err := r.Set(Settings{}); err != nil {
		t.Error(err)
	}
	if is := r.Show(""); len(is.Clusters) > 0 {
		t.Errorf("nobody has chosen it, and it is not there: %+v", is.Clusters)
	}
}

// Tools for one kind of processor start on no other one. Podman here has another one than the cluster.
func TestAStockIsForOneKindOfProcessor(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	b := newBench(t)
	here := b.standIn()
	mise := filepath.Join(t.TempDir(), "mise") // the steps have no other sign of where they are
	if err := os.WriteFile(mise, []byte("#!/bin/sh\nexport ON=riscv64\n"+read(t, b.mise)), 0o755); err != nil {
		t.Fatal(err)
	}
	at := b.inBuilding("AGENITY_TEST_PROCESSOR=riscv64", "CHEPHERD_MISE="+mise)
	tool := "[ -f $MISE_DATA_DIR/node ] || { echo fetched; mkdir -p $MISE_DATA_DIR; echo \"on ${ON:-here}\" >$MISE_DATA_DIR/node; }\n"
	check := "[ \"$(cat $MISE_DATA_DIR/node)\" = \"on ${ON:-here}\" ] || { echo 'a program for another processor'; exit 1; }\n" + honest
	b.foreignFirst("main", "tools", map[string]string{"tasks/install": tool, "tasks/check": check})
	b.run()
	fetched := func(branch string) bool {
		t.Helper()
		gitIn(t, b.clone, "checkout", "-q", "main")
		one := b.ends(b.push(branch, branch+" (#7)", map[string]string{branch: "x\n"}), Green)
		return strings.Contains(read(t, b.rounds.LogFile(one.ID)), "\nfetched\n")
	}
	if !fetched("here-1") {
		t.Error("the first one has fetched nothing")
	}
	b.nothingLeft(here)
	if fetched("here-2") {
		t.Error("the stock is not used here")
	}
	b.choose("cellar")
	if !fetched("cellar-1") {
		t.Error("the stock of another processor was used")
	}
	b.nothingLeft(at)
	if fetched("cellar-2") {
		t.Error("the stock is not used there")
	}
	b.choose("")
	if fetched("here-3") {
		t.Error("the stock for here is gone")
	}
}

// An Agenity that was killed has said goodbye to nobody. Its line did not stand yet when the next one
// began, so that one looks before its first box there what is left.
func TestWhatIsLeftInAChosenCluster(t *testing.T) {
	b := newBench(t)
	at := b.inBuilding()
	at.Hold(podstest.NoRoom)
	order := places.Order{ID: "r9-left", Name: "a round of checks", Job: true, CPUs: 1, MemoryMiB: 512, DiskMiB: 512, EndsAfter: time.Minute,
		Arguments: []string{BoxCommand, boxFirst}, Settings: map[string]string{"AGENITY_LINE": "{}"}}
	if _, err := at.way.Start(t.Context(), order); err != nil {
		t.Fatal(err)
	}
	at.cut(true)
	b.open()
	b.choose("cellar")
	b.goOn()
	time.Sleep(100 * time.Millisecond)
	at.cut(false)
	commit := b.push("feat/x", "x (#7)", nil)
	b.until(commit, func(r Round) bool { return len(at.Made()) == 2 })
	if left := at.Left(); len(left) != 1 || left[0] == "agenity-r9-left" {
		t.Errorf("there are %q", left)
	}
	at.Hold(nil)
	b.ends(commit, Green)
}

// The line is cut in the middle of a check, and stays down. Nobody blames the change, and the person reads
// that it was the line.
func TestTheLineOfTheChosenClusterStaysDown(t *testing.T) {
	b := newBench(t)
	at := b.inBuilding()
	b.run()
	b.choose("cellar")
	commit := b.push("feat/7-a", "a (#7)", map[string]string{"tasks/check": "sleep 20\n" + honest})
	b.until(commit, func(r Round) bool { return r.State == Runs && r.Step == stepCheck })
	at.cut(true)
	one := b.until(commit, func(r Round) bool { return r.State == Waits && r.Waiting != nil })
	if !strings.HasPrefix(one.Waiting.Why, "The line to the cluster cellar broke in the middle of check.") {
		t.Errorf("%+v", one.Waiting)
	}
	b.forgets()
	b.hurry()
	b.until(commit, func(r Round) bool {
		return r.State == Waits && r.Waiting != nil && r.Waiting.Why == "The cluster cellar has not called for 12 minutes."
	})
	b.rounds.patient = 0
	b.rounds.tellWaiting()
	if heard := b.agents.heard("lead"); len(heard) != 1 || !strings.Contains(heard[0], "The cluster cellar has not called for 12 minutes. "+helpBuilding) {
		t.Errorf("the lead heard %q", heard)
	}
	if got := b.rounds.MayClose(t.Context(), b.repo, 7); got == "" {
		t.Error("its ticket may be closed")
	}
}

// forgets lets the next look ask the place, and not what was known of it.
func (b *bench) forgets() {
	b.rounds.mu.Lock()
	defer b.rounds.mu.Unlock()
	b.rounds.placed = time.Time{}
	if p, is := b.site.Boxes.(*boxjobs.Jobs); is {
		p.Forget()
	}
}

// The test program is the box too, and this is for which processor it says that it is.
func init() { processor = cmp.Or(os.Getenv("AGENITY_TEST_PROCESSOR"), processor) }
