package runtime

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// stood is what the person read under this Agenity about work that stands still.
func (h *workHouse) stood() (lines []string) {
	for _, e := range h.r.Inbox() {
		if strings.Contains(e.Body, "ended again and again") {
			lines = append(lines, e.Team+": "+strings.TrimPrefix(e.Body, "[shift] "))
		}
	}
	return lines
}

// quick is a pace at which each restart counts as one that all have outlived.
func quick(p *pace) { p.steady, p.again = 50*time.Millisecond, time.Millisecond }

// round ends this Agenity in one way, and waits until the next one has told whom it tells.
func (h *workHouse) round(end string) {
	h.t.Helper()
	h.again(end)
	h.settled()
}

func (h *workHouse) heardTimes(ann, lead int) {
	h.t.Helper()
	if a, l := len(h.hears("ann")), len(h.hears("lead")); a != ann || l != lead {
		h.t.Fatalf("ann was told %d times to go on and the lead %d times, want %d and %d", a, l, ann, lead)
	}
}

func (h *workHouse) commits(folder, name string) {
	h.t.Helper()
	write(h.t, filepath.Join(folder, name), "new\n")
	git(h.t, folder, "add", name)
	git(h.t, folder, "commit", "-q", "-m", name)
}

// Agenity ends again and again, each time after all of them have run for longer than steady, as
// when a build uses up the memory. After three times nobody is told to go on any more, and the
// person reads it once, with what is known of the last end. What they write starts it again.
func TestARestartLoopEnds(t *testing.T) {
	h := newWorkHouse(t)
	h.helper("ann", SpawnSpec{})
	h.says("lead", "ann", "Measure the page.", true)
	h.pace = quick
	for range 3 {
		h.round("told to stop")
	}
	h.heardTimes(3, 3)
	if got := h.stood(); len(got) != 0 {
		t.Fatalf("the person reads %q too early", got)
	}
	h.round("told to stop")
	until(t, "the person reads it", func() bool { return len(h.stood()) > 0 })
	const line = "crew: Agenity has ended again and again within an hour, each time in the middle of this work. So that nothing more is used up in vain, the work stands still now. " +
		"The last time it was told to stop from outside, as an update does, or a cluster that takes it for dead. It is tried again in an hour, and then after longer pauses. Write here, and it goes on at once."
	if got := h.stood(); !slices.Equal(got, []string{line}) {
		t.Errorf("the person reads %q", got)
	}
	for range 3 {
		h.round("told to stop")
		time.Sleep(100 * time.Millisecond)
		if got := h.stood(); len(got) != 0 {
			t.Errorf("the person reads it again: %q", got)
		}
	}
	h.heardTimes(3, 3)

	h.says("operator", "lead", "Go on, one after the other.", true) // to the lead, and all of its team go on
	until(t, "both are told again", func() bool { return len(h.hears("ann")) == 4 && len(h.hears("lead")) == 4 })
	has(t, "the lead", h.hears("lead")[3], "do it once") // it has heard that already
	h.round("told to stop")
	h.heardTimes(5, 5)
}

// Nobody has to come for it: after a pause it is tried once, and each pause is longer than the one before. The person reads it only the first time.
func TestWhatStandsStillIsTriedAgain(t *testing.T) {
	h := newWorkHouse(t)
	h.helper("ann", SpawnSpec{})
	h.says("lead", "ann", "Measure the page.", true)
	h.pace = quick
	for range 4 {
		h.round("told to stop")
	}
	until(t, "the person reads it", func() bool { return len(h.stood()) > 0 })
	h.heardTimes(3, 3)
	passes := func(length time.Duration) {
		for _, name := range []string{"ann", "lead"} {
			h.change(name, func(d *desired) { d.work.Stood = d.work.Stood.Add(-length) })
		}
	}
	hears := func(n int) func() bool {
		return func() bool { return len(h.hears("ann")) == n && len(h.hears("lead")) == n }
	}
	passes(firstPause)
	until(t, "both are told again", hears(4))
	h.round("told to stop")
	h.heardTimes(4, 4)
	passes(firstPause)
	time.Sleep(100 * time.Millisecond)
	h.heardTimes(4, 4)
	passes(firstPause)
	until(t, "both are told once more", hears(5))
	if got := h.stood(); len(got) != 0 {
		t.Errorf("the person reads it again: %q", got)
	}
	h.change("ann", func(d *desired) {
		if d.work.Times = 9; d.work.pause() != aNight {
			t.Errorf("the longest pause is %s", d.work.pause())
		}
		if d.work.Stood = time.Now().Add(-2*aNight - time.Minute); d.work.stood(time.Now()) != 0 {
			t.Error("after a night of good work it still counts")
		}
	})
}

// The word of the person starts the count again also before anybody stands still, and an hour does.
func TestOnlyWhatIsInVainCounts(t *testing.T) {
	h := newWorkHouse(t)
	h.helper("ann", SpawnSpec{})
	h.says("lead", "ann", "Measure the page.", true)
	h.pace = quick
	h.round("told to stop")
	h.round("told to stop")
	h.says("operator", "lead", "How does it go?", true)
	for range 3 {
		h.round("told to stop")
	}
	h.heardTimes(5, 5)
	before := func(d *desired) {
		for i := range d.work.Told {
			d.work.Told[i] = d.work.Told[i].Add(-time.Hour)
		}
		d.work.Told = slices.Repeat(d.work.Told, 2) // so many that no commit would help, see limits.AnHour
		d.work.Word = d.work.Word.Add(-time.Hour)
	}
	h.change("ann", before)
	h.change("lead", before)
	h.round("told to stop")
	h.heardTimes(6, 6)
}

// Agenity itself passes on what the lead of another project says, and answers the lead. That is no word
// of the person: they wrote nothing, so the end that comes again and again ends here too.
func TestAnotherAgentIsNotThePerson(t *testing.T) {
	h := newWorkHouse(t)
	h.helper("ann", SpawnSpec{})
	h.says("lead", "ann", "Measure the page.", true)
	h.pace = quick
	for range mostInVain + 3 {
		h.round("told to stop")
		h.listens("lead") // who stands still may not be back yet
		h.says(Itself, "lead", "lead-2 of the project shop writes to you through Agenity. It is not the word of the person.\n\nIs the page ready?", true)
	}
	if got := len(h.hears("ann")); got > mostInVain {
		t.Errorf("ann was told to go on %d times", got)
	}
	until(t, "the person has read it", func() (said bool) { // in one of the rounds, and that is kept
		h.change("ann", func(d *desired) { said = d.work.Stands && d.work.Said })
		return said
	})
}

// Work that went forward is not in vain: a commit, or a closed ticket. Whoever got no further
// stands still beside the others. But nobody is told more than six times within an hour.
func TestWorkThatWentForwardGoesOn(t *testing.T) {
	h := newWorkHouse(t)
	h.helper("ann", SpawnSpec{})
	h.says("lead", "ann", "Measure the page.", true)
	bobs := filepath.Join(h.folder, "part")
	ok(t, os.Mkdir(bobs, 0o755))
	git(t, bobs, "init", "-q", "-b", "piece-8")
	h.commits(bobs, "first.txt")
	bob, _, err := h.r.SpawnFor(h.as("lead"), SpawnSpec{Name: "bob", Team: "crew", Role: RoleWorker, Cwd: bobs, AgentSlug: "claude-code", ClaudeTokenID: "work"})
	ok(t, err)
	h.listens("bob")
	h.talked(bob)
	h.says("lead", "bob", "Do the other part.", true)
	h.pace = quick
	next := func(files ...string) {
		t.Helper()
		time.Sleep(1100 * time.Millisecond) // git notes whole seconds
		for _, name := range files {
			h.commits(bobs, name)
		}
		h.round("told to stop")
	}
	for range 3 {
		h.round("told to stop")
	}
	next("second.txt") // bob did it, and that is work of the lead too
	h.heardTimes(3, 4)
	until(t, "the person reads it", func() bool { return len(h.stood()) > 0 })
	if got := h.stood(); len(got) != 1 || !strings.Contains(got[0], "in vain, ann stands still now.") {
		t.Errorf("the person reads %q", got)
	}
	has(t, "the lead", h.hears("lead")[3], "- `ann` came back with its conversation. It stays quiet: Agenity ended again and again within an hour in the middle of its work. It is tried again at ",
		"- `bob` came back with its conversation. Agenity has told it to go on.")

	h.mu.Lock() // a ticket of the project is closed: that is work of the lead
	h.tickets = append(h.tickets, TicketNow{Number: 8, Title: "The other part", Closed: time.Now().Add(time.Hour)})
	h.mu.Unlock()
	next()
	next()
	h.heardTimes(3, 6)
	if got := len(h.hears("bob")); got != 6 {
		t.Errorf("bob was told %d times: he had a commit after the third one", got)
	}
	next("third.txt")
	h.heardTimes(3, 6)
	if got := len(h.hears("bob")); got != 6 {
		t.Errorf("within an hour bob was told %d times", got)
	}
}

// The ticket of a helper is closed: that is its work, and the one of somebody else is not.
func TestAClosedTicketIsWork(t *testing.T) {
	h := newWorkHouse(t)
	h.helper("ann", SpawnSpec{})
	h.helper("bob", SpawnSpec{AgentSlug: "opencode"})
	for name, n := range map[string]int{"ann": 7, "bob": 8} {
		ok(t, h.r.GiveTicket(name, Ticket{Repo: thePage, Number: n}))
		h.says("lead", name, "Do your part.", true)
	}
	h.pace = quick
	for range 3 {
		h.round("told to stop")
	}
	h.mu.Lock()
	h.tickets = []TicketNow{{Number: 7, Closed: time.Now()}, {Number: 8, Open: true, Updated: time.Now().Add(time.Hour)}}
	h.mu.Unlock()
	h.round("told to stop")
	h.heardTimes(4, 4)
	if got := len(h.hears("bob")); got != 3 {
		t.Errorf("bob was told %d times to go on, and it is not his ticket that was closed", got)
	}
}

// The person presses Enter in the terminal of one: all of its team go on. That a browser has the
// terminal open is no word of theirs, although it answers the questions of the program there.
func TestAWordInTheTerminalLetsTheWorkGoOn(t *testing.T) {
	h := newWorkHouse(t)
	h.helper("ann", SpawnSpec{})
	h.says("lead", "ann", "Measure the page.", true)
	h.pace = quick
	for range 4 {
		h.round("told to stop")
	}
	s, _ := h.r.Get("lead")
	_, err := s.Write([]byte("\x1b[?1;2c"))
	ok(t, err)
	time.Sleep(200 * time.Millisecond)
	h.heardTimes(3, 3)
	h.r.PersonSaid(s.ID, "")
	until(t, "both are told again", func() bool { return len(h.hears("ann")) == 4 && len(h.hears("lead")) == 4 })
}

// One that stands still and gets something to do from another agent works on that. When it has
// done it, nothing is cut off any more.
func TestWhoStandsStillCanDoSomethingElse(t *testing.T) {
	h := newWorkHouse(t)
	h.helper("ann", SpawnSpec{})
	h.says("lead", "ann", "Measure the page.", true)
	h.pace = quick
	for range 4 {
		h.round("told to stop")
	}
	h.says("lead", "ann", "Look at the letters.", true)
	h.ends("ann")
	h.r.mu.Lock()
	w := h.r.wantedLocked("ann").work
	h.r.mu.Unlock()
	if w.Stands || w.Cut != nil {
		t.Errorf("she has done something, and still stands still: %+v", w)
	}
	h.heardTimes(3, 3)
}

// The next Agenity knows how the one before ended, as far as that one could write it down.
func TestTheLastEndIsKnown(t *testing.T) {
	h := newWorkHouse(t)
	file := h.r.lastAlive()
	why := func() string { _, why := howItEndedLast(file); return why }
	if got := why(); !strings.HasPrefix(got, "The last time it ended without a word: ") {
		t.Errorf("killed right after its start: %q", got)
	}
	h.r.isAlive(time.Now())
	old, err := os.ReadFile(file)
	ok(t, err)
	hasLeft(h.r, spareMemory-1)
	h.r.lookAtMemory()
	h.r.isAlive(time.Now().Add(time.Second)) // the memory gets low: that is not left until the next half minute
	if got := why(); !strings.HasPrefix(got, "The last time its memory was nearly used up right before, ") || !strings.Contains(got, ownContainers) {
		t.Errorf("with the memory used up: %q", got)
	}
	h.again("killed")
	if got := h.r.lastEnd; !strings.HasPrefix(got, "The last time its memory") {
		t.Errorf("the next one says %q", got)
	}
	h.pace = func(p *pace) { p.apart = time.Hour } // it is killed before it looks for the first time
	h.again("killed")
	if got := why(); !strings.HasPrefix(got, "The last time it ended without a word: ") {
		t.Errorf("killed before it looked at its memory: %q", got)
	}
	h.r.Shutdown(10 * time.Second)
	h.r.isAlive(time.Now().Add(time.Hour)) // it still looks for a moment
	if got := why(); !strings.HasPrefix(got, "The last time it was told to stop from outside") {
		t.Errorf("told to stop: %q", got)
	}
	ok(t, os.WriteFile(file, old[:21], 0o600)) // one that did not say how
	if at, why := howItEndedLast(file); at.IsZero() || why != "" {
		t.Errorf("an older one ended at %v: %q", at, why)
	}
	if at, why := howItEndedLast(file + ".gone"); !at.IsZero() || why != "" {
		t.Errorf("without the file: %v, %q", at, why)
	}
}

// Agenity itself always starts, however little memory is left beside the others: when it begins
// its conversation anew, and when its program has ended. No other agent takes room for granted.
func TestAgenityItselfNeedsNoRoom(t *testing.T) {
	p := newPlace(t)
	r := itselfAt(t, p)
	p.start(r, SpawnSpec{Name: "other"})
	grown(t, r)
	hasLeft(r, oneMore-1)
	r.mu.Lock()
	d := r.desired[itselfID]
	r.mu.Unlock()
	ok(t, r.beginItselfAnew(d))
	until(t, "it has begun anew", func() bool { r.keepItself(); return itselfOn(r) != "" })

	was, _ := r.Get(Itself)
	_, err := was.Inject([]byte("crash\r"))
	ok(t, err)
	until(t, "it is back", func() bool { now, _ := r.Get(Itself); return now != nil && now != was && itselfOn(r) != "" })
	if _, _, err := r.Spawn(SpawnSpec{Name: "one more", AgentSlug: "claude-code", Cwd: p.folder}); err == nil || !strings.Contains(err.Error(), "too small for one more agent") {
		t.Errorf("one more agent: %v", err)
	}
}
