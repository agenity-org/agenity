package runtime

import (
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// sends starts ada in the cluster for boss, who leads.
func (a *afar) sends(r *Runtime) (boss string, s *session.Session) {
	a.t.Helper()
	lead := a.start2(r, "boss", "")
	_, s, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "claude-code", Where: "kubernetes", startedBy: lead.AgentID})
	if err != nil {
		a.t.Fatal(err)
	}
	return "boss", s
}

func (a *afar) hearsOf(name, what string) (lines []string) {
	for _, line := range a.heard(name) {
		if strings.Contains(line, what) {
			lines = append(lines, line)
		}
	}
	return lines
}

// readsOnce is that the person reads once in the inbox and in the chat of ada why it did not begin.
func (a *afar) readsOnce(r *Runtime, why string) {
	a.t.Helper()
	until(a.t, "the chat says why", func() bool { says, _ := r.Ended("ada"); return strings.Contains(says, why) })
	var reads []string
	r.mu.Lock()
	for _, e := range r.humanInbox {
		if strings.Contains(e.Body, `"ada"`) {
			reads = append(reads, e.Body)
		}
	}
	r.mu.Unlock()
	if len(reads) != 1 || !strings.HasPrefix(reads[0], `[failure] agent "ada" did not begin. `) || !strings.Contains(reads[0], why) {
		a.t.Errorf("the person reads %q", reads)
	}
}

// Nobody listens where the container calls home. It ends soon, and the terminal, the list, the
// person and whoever started the agent hear why.
func TestAContainerThatFindsNobodySaysWhy(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	nobody := closed.Addr().String()
	_ = closed.Close()
	a.there.lost = "ws://" + nobody + "/line"
	boss, s := a.sends(r)
	why := "It did not reach its Agenity in 0 seconds: nobody listens at " + nobody + " (connection refused)."
	a.shows(s, strings.TrimSuffix(why, "."))
	until(t, "the lead hears it", func() bool { return len(a.hearsOf(boss, `"ada"`)) > 0 })
	time.Sleep(200 * time.Millisecond)
	if got := a.hearsOf(boss, `"ada"`); len(got) != 1 || !strings.Contains(got[0], `[agenity] "ada" did not begin, so nothing of its work is lost: `+why+" Take it away with agenity.stop_session") {
		t.Errorf("the lead hears %q", got)
	}
	until(t, "the list says that it ended", func() bool { info := infoOf(r, "ada"); return info != nil && info.Exited })
	a.readsOnce(r, why)
}

// A container runs, and nothing of it arrives: that is said after two minutes and not after a
// quarter of an hour, on the page and once to whoever waits for the agent.
func TestAContainerThatNobodyHearsIsSaid(t *testing.T) {
	for name, c := range map[string]struct {
		refused, want string
	}{
		"nothing arrives": {"", "Nothing of it has arrived here: a rule of the network is in the way, or nobody listens at that address."},
		"it is refused":   {"the token is wrong", "Agenity did not let it in: the token is wrong."},
	} {
		t.Run(name, func(t *testing.T) {
			a := newAfar(t)
			a.there.none = true
			r := a.daemon()
			r.far.pace.calls, r.far.pace.patience = 300*time.Millisecond, 2*time.Second
			boss, s := a.sends(r)
			if says := farStateOf(r, "ada").Says; strings.Contains(says, "has not reached") {
				t.Errorf("it is said at once: %s", says)
			}
			if c.refused != "" {
				_, info := r.Get("ada")
				a.host.Load().OnRefused(r.farOf(info.ID).ID, c.refused)
			}
			said := regexp.MustCompile(`^Its container runs, and in \d minutes it has not reached Agenity at 127\.0\.0\.1:\d+\. ` + regexp.QuoteMeta(c.want) + `$`)
			until(t, "the page says it", func() bool { return said.MatchString(farStateOf(r, "ada").Says) })
			a.shows(s, c.want)
			until(t, "its container is taken away", func() bool { return len(a.there.runs()) == 0 })
			time.Sleep(200 * time.Millisecond)
			if got := a.hearsOf(boss, `"ada"`); len(got) != 1 || !strings.Contains(got[0], `"ada" has not begun, so do not wait for it. Its container runs`) || !strings.Contains(got[0], c.want+" It goes on trying until ") {
				t.Errorf("the lead hears %q", got)
			}
			a.readsOnce(r, c.want)
		})
	}
}

// Where Agenity listens to its own computer only, the cluster is no place for agents: no container
// is ordered that would find nobody.
func TestAPlaceThatCannotReachAgenityIsNotReady(t *testing.T) {
	a := newAfar(t)
	r := a.daemon()
	const deaf = "Agenity listens only to its own computer."
	place := r.far.places["kubernetes"]
	place.Deaf = deaf
	r.far.places["kubernetes"] = place
	if _, _, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "claude-code", Where: "kubernetes"}); err == nil || !strings.Contains(err.Error(), deaf) {
		t.Errorf("a start there: %v", err)
	}
	if len(a.there.orders) != 0 {
		t.Errorf("%d containers were ordered", len(a.there.orders))
	}
	for _, p := range r.Choices(Order{}).Places {
		if p.ID == "kubernetes" && (p.Ready || p.Missing != deaf) {
			t.Errorf("the page says %+v", p)
		}
	}
	// A new agent does not go there by itself then, and starts here.
	write(t, filepath.Join(a.bin, "opencode"), "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(a.bin, "opencode"), 0o755); err != nil {
		t.Fatal(err)
	}
	if at := r.PlaceFor("opencode"); at != "" {
		t.Errorf("a new agent goes to %s", at)
	}
}
