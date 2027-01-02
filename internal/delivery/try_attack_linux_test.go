package delivery

import (
	"cmp"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/connectors/kubernetes/pods/podstest"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
)

// More agents work at once than there are boxes, and each asks for as much as it may. No more run at a time than the settings say, each one
// has its end, and when the agents are gone nothing is left of any.
func TestFiftyTriesAtOnce(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	b, hand, engine := newTries(t)
	b.run()
	if err := b.rounds.Set(Settings{Limits: Limits{Tries: 6}}); err != nil {
		t.Fatal(err)
	}
	var most atomic.Int32
	over := make(chan struct{})
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		for {
			b.rounds.mu.Lock()
			n := int32(len(b.rounds.tries.running))
			b.rounds.mu.Unlock()
			most.Store(max(most.Load(), n))
			select {
			case <-over:
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
	}()
	all := map[string]int{}
	for n := range 50 {
		one, err := b.rounds.Try(t.Context(), Order{Agent: fmt.Sprintf("agent%d", n%10), Repo: b.repo, Command: fmt.Sprintf("echo this is %d; exit %d", n, n%3)})
		if err != nil {
			t.Fatalf("number %d: %v", n, err)
		}
		all[one.ID] = n
	}
	for id, n := range all {
		one := b.exits(id, n%3)
		if text, err := b.rounds.Output(one.Agent, id); err != nil || !strings.Contains(text, fmt.Sprintf("\nthis is %d\n", n)) {
			t.Errorf("number %d wrote %q: %v", n, text, err)
		}
	}
	close(over)
	<-watched
	if n := most.Load(); n > 6 || n < 2 {
		t.Errorf("%d ran at once", n)
	}
	hand.mu.Lock()
	for n := range 10 {
		hand.away[fmt.Sprintf("agent%d", n)] = true
	}
	hand.mu.Unlock()
	b.nothingLeft(engine)
}

// What fills its box is ended with a word of its own, and the next one begins in a clean one.
func TestATryThatFillsItsDisk(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	b, _, _ := newTries(t)
	b.run()
	b.rounds.mu.Lock()
	b.rounds.kept.Settings.DiskMiB = 40
	b.rounds.mu.Unlock()
	one := b.comes(b.tries("head -c 60000000 /dev/zero >big; sleep 60").ID)
	if one.State != AtLimit || one.Limit != limitDisk || one.Code != nil || one.Words != "The command wrote more than the 0 GB that a box may write." {
		t.Errorf("%+v", one)
	}
	if d := one.Over.Sub(*one.Began); d > 30*time.Second {
		t.Errorf("it was ended after %s", d)
	}
	next := b.exits(b.tries("ls").ID, 0)
	if out := b.wrote(next.ID); strings.Contains(out, "big") || strings.Contains(out, "goes on") {
		t.Errorf("the next one begins with\n%s", out)
	}
	// What one leaves counts for the next one in the same box, and is no fault of it.
	b.exits(b.tries("mkdir -p node_modules; head -c 25000000 /dev/zero >node_modules/x").ID, 0)
	after := b.exits(b.tries("head -c 25000000 /dev/zero >y; sleep 3").ID, 0)
	if out := b.wrote(after.ID); !strings.Contains(out, "begins again in a new one") {
		t.Errorf("after a box that was half full:\n%s", out)
	}
}

// What one agent has left in its box no other agent meets, not even the next one that asks while the first box waits.
func TestNobodyGetsTheBoxOfAnother(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	b, _, _ := newTries(t)
	b.run()
	b.exits(b.tries("mkdir -p node_modules; echo of-ben >node_modules/x").ID, 0)
	hers, err := b.rounds.Try(t.Context(), Order{Agent: "ada", Repo: b.repo, Command: "ls node_modules; echo looked; exit 5"})
	if err != nil {
		t.Fatal(err)
	}
	b.exits(hers.ID, 5)
	if text, err := b.rounds.Output("ada", hers.ID); err != nil || !strings.Contains(text, "\nlooked\n") || strings.Contains(text, "\nx\n") || strings.Contains(text, "goes on") {
		t.Errorf("ada meets\n%s %v", text, err)
	}
	if again := b.exits(b.tries("cat node_modules/x").ID, 0); !strings.Contains(b.wrote(again.ID), "\nof-ben\n") {
		t.Errorf("and ben does not find his any more:\n%s", b.wrote(again.ID))
	}
	fresh, err := b.rounds.Try(t.Context(), Order{Agent: "ben", Repo: b.repo, Command: "ls node_modules || exit 6", Fresh: true})
	if err != nil {
		t.Fatal(err)
	}
	b.exits(fresh.ID, 6)
}

// A command that was stopped left something half done. The next one finds the files as they are, and what git ignores.
func TestWhatAStoppedTryLeftIsGone(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	b, _, _ := newTries(t)
	b.run()
	one := b.tries("mkdir -p node_modules; echo made >node_modules/x; echo half >half.txt; echo half >main.go; echo so-far; sleep 1000")
	b.comes(one.ID, Runs)
	for end := time.Now().Add(time.Minute); !strings.Contains(b.wrote(one.ID), "\nso-far\n"); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("it does not begin")
		}
	}
	if _, err := b.rounds.Stop("ben", one.ID); err != nil {
		t.Fatal(err)
	}
	b.comes(one.ID, Stopped)
	next := b.exits(b.tries("cat node_modules/x; ls half.txt; grep half main.go; echo looked").ID, 0)
	if text := b.wrote(next.ID); !strings.Contains(text, "goes on") || !strings.Contains(text, "\nmade\n") || strings.Contains(text, "\nhalf") {
		t.Errorf("the next one meets\n%s", text)
	}
}

// An agent has its box in a cluster too, and what the cluster does to it is never an exit code of the command.
func TestATryInACluster(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	b, hand, _ := newTries(t)
	cluster := b.inCluster()
	b.run()
	first := b.exits(b.tries("mkdir -p node_modules; echo made >node_modules/x; exit 4").ID, 4)
	if out := b.wrote(first.ID); !strings.Contains(out, "exit 4 ==\n") {
		t.Errorf("it wrote\n%s", out)
	}
	if again := b.exits(b.tries("cat node_modules/x").ID, 0); !strings.Contains(b.wrote(again.ID), "\nmade\n") || !strings.Contains(b.wrote(again.ID), "goes on") {
		t.Errorf("the second one had a box of its own:\n%s", b.wrote(again.ID))
	}
	// The first one goes on in the box of the last, and after it each has a new one: a box that is full of what was before would only make
	// the command begin again, see TestATryThatFillsItsDisk.
	for _, c := range []struct {
		name                string
		says                map[string]any
		state, limit, words string
	}{
		{"its computer went away", podstest.NodeGone, Unknown, "", "The box broke in the middle of the command."},
		{"its memory is used up", podstest.NoMemory, AtLimit, limitMemory, "The command needed more than the 4 GB of memory that a box may use."},
		{"it wrote too much", podstest.TooMuch, AtLimit, limitDisk, "The command wrote more than the 10 GB that a box may write."},
	} {
		one := b.tries("echo " + strings.ReplaceAll(c.name, " ", "-") + "; sleep 20")
		for b.comes(one.ID, Runs).Step != stepCommand {
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(200 * time.Millisecond)
		cluster.End(c.says)
		if done := b.comes(one.ID); done.State != c.state || done.Limit != c.limit || done.Words != c.words || done.Code != nil {
			t.Errorf("%s: it is %+v", c.name, done)
		}
	}
	hand.mu.Lock()
	hand.away["ben"] = true
	hand.mu.Unlock()
	b.nothingLeft(cluster)
}

// The boxes of a cluster somewhere else serve for tries, and when the line to it breaks nobody knows what came out.
func TestATryInABuildingThatCalls(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	b, _, _ := newTries(t)
	at := b.inBuilding()
	b.run()
	b.choose("cellar")
	one := b.exits(b.tries("cat main.go; exit 2").ID, 2)
	if len(at.Made()) == 0 || !strings.Contains(b.wrote(one.ID), "\nsay Hello\n") {
		t.Errorf("%d Pods there, and it wrote\n%s", len(at.Made()), b.wrote(one.ID))
	}
	cut := b.tries("sleep 3; echo over")
	for b.comes(cut.ID, Runs).Step != stepCommand {
		time.Sleep(10 * time.Millisecond)
	}
	at.cut(true)
	time.Sleep(time.Second)
	at.cut(false)
	if done := b.comes(cut.ID); done.State != Unknown || done.Code != nil || !strings.HasPrefix(done.Words, "The line to the cluster") {
		t.Errorf("after the line has broken it is %+v", done)
	}
	at.keepsNothing(t)
}

// Two agents have a box each. Neither sees anything of the other, of Agenity or of the person: the walls are those of a round, and what is
// new here is that a box stays for a while.
func TestNoTryReachesAnotherBox(t *testing.T) {
	needsPodman(t)
	b, hand, engine := newTries(t)
	put(t, b.state, map[string]string{"git-accounts.json": "ghp_secret"})
	b.run()
	ada := filepath.Join(t.TempDir(), "ada")
	gitIn(t, t.TempDir(), "clone", "-q", b.origin, ada)
	hand.mu.Lock()
	hand.clone["ada"] = ada
	hand.mu.Unlock()
	const marks = "for d in ../home ../tmp ../cache /tmp /var/tmp /run; do echo mark-of-ada >$d/mark; done 2>/dev/null; mkdir -p node_modules; echo mark-of-ada >node_modules/mark; "
	hers, err := b.rounds.Try(t.Context(), Order{Agent: "ada", Repo: b.repo, Command: marks + "true"})
	if err != nil {
		t.Fatal(err)
	}
	b.exits(hers.ID, 0) // and her box waits for her
	runs, err := b.rounds.Try(t.Context(), Order{Agent: "ada", Repo: b.repo, Command: "cp /bin/sleep ../home/othersleep; ../home/othersleep 20"})
	if err != nil {
		t.Fatal(err)
	}
	b.comes(runs.ID, Runs)
	home := cmp.Or(b.state, "/nowhere")
	his := b.exits(b.tries("found() { echo \"OPEN $1\"; }\n"+
		"grep -rqs 'mark-of-ad[a]' /home /tmp /var/tmp /run .. && found marks\n"+
		"cat /proc/[0-9]*/cmdline | tr '\\0' ' ' | grep -q 'othersl[e]ep' && found program\n"+
		"ls "+home+" >/dev/null 2>&1 && found state\n"+
		"curl -m 3 --noproxy '*' -sS https://1.1.1.1/ >/dev/null 2>&1 && found network\n"+
		"[ $(id -u) = 0 ] && found root\necho looked").ID, 0)
	if out := b.wrote(his.ID); strings.Contains(out, "OPEN ") && !strings.Contains(out, "\nlooked\n") || strings.Contains(out, "secret") || strings.Contains(out, "\nOPEN ") {
		t.Errorf("he sees\n%s", out)
	}
	b.exits(runs.ID, 0)
	hand.mu.Lock()
	hand.away["ada"], hand.away["ben"] = true, true
	hand.mu.Unlock()
	b.nothingLeft(engine)
}
