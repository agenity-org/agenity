package runtime

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Which repository an agent asks the daemon for is written down before it starts for the
// first time, and stays: the settings of its folder are its own to change.
func TestTheRepositoryOfAnAgentIsWrittenDownOnce(t *testing.T) {
	dir := t.TempDir()
	origin := func(address string) {
		t.Helper()
		if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		if out, err := exec.Command("git", "-C", dir, "config", "remote.origin.url", address).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	const ours, other = "https://git.example.org/ada/app", "https://git.example.org/ada/secret"
	r := &Runtime{stateDir: t.TempDir(), desired: map[string]*desired{}}
	spec := func(by string) SpawnSpec { return SpawnSpec{startedBy: by, folder: folder{at: dir, real: dir}} }
	add := func(id string, spec SpawnSpec) *desired {
		d := &desired{id: id, home: id, created: time.Now(), spec: spec}
		d.spec.Name = id
		r.desired[id] = d
		return d
	}
	is := func(d *desired, want string) {
		t.Helper()
		if got := r.TicketRepo(Standing{id: d.id}); got != want {
			t.Errorf("%s: %q, want %q", d.id, got, want)
		}
	}

	origin("git@git.example.org:ada/app.git")
	lead := add("lead", spec(""))
	r.noteRepo(lead, lead.spec)
	is(lead, ours)
	origin(other)
	r.noteRepo(lead, lead.spec) // its next start
	is(lead, ours)
	kid := add("kid", spec("lead")) // nobody has the other repository
	r.noteRepo(kid, kid.spec)
	is(kid, "")
	origin(ours)
	kid2 := add("kid2", spec("lead"))
	r.noteRepo(kid2, kid2.spec)
	is(kid2, ours)

	// One that is saved without it comes from an earlier version.
	old := add("old", spec("gone"))
	again := old.spec
	again.desired = old
	r.noteRepo(old, again)
	is(old, ours)

	// What is saved comes back, also that there is none.
	kid2.tickets = []Ticket{{ours, 7}}
	for _, d := range []*desired{kid, kid2} {
		row, err := r.rowLocked(d)
		if err != nil {
			t.Fatal(err)
		}
		back, err := desiredOf(row)
		if err != nil || back.repo == nil || *back.repo != *d.repo || len(back.tickets) != len(d.tickets) {
			b, _ := json.Marshal(row.Spec)
			t.Errorf("%s came back as %+v, %v from %s", d.id, back, err, b)
		}
	}
	if err := r.GiveTicket("kid", Ticket{ours, 7}); err == nil || !strings.Contains(err.Error(), "does not work in") {
		t.Errorf("a ticket of a repository that it does not have: %v", err)
	}
	if err := r.GiveTicket("old", Ticket{ours, 7}); err != nil || len(kid2.tickets) != 0 || r.TicketHolders(ours)[7] != "old" {
		t.Errorf("one agent has a ticket: %v, %+v, %+v", err, kid2.tickets, old.tickets)
	}
}
