package delivery

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/places"
)

// A try runs one command of an agent on the files that lie in its folder, in the box of a round, before anything is
// pushed. It proves nothing for a ticket and writes nothing at the Git server: only its agent hears what came out.
//
// Patterns: admission by class (the check of a push goes first, and nobody who runs is ended for it), a fair queue by
// agent, a lease on the box for the next try of the same agent, files handed in by their content, the same try once.
// docs/adr/0052. This file is the queue, try_box.go what happens in the box, and try_words.go what the agent hears.

// How a try stands, besides Waits and Runs. Ended says that the command ended by itself, and only then there is an exit code.
const (
	AtLimit = "limit"   // it came to one of the limits of its box, or of its time
	NotRun  = "not_run" // the command has not begun
	Unknown = "unknown" // it has begun, and nobody knows how it would have ended
	Stopped = "stopped" // its agent wanted no more of it, or is not there any more
)

// Try is one command of an agent.
type Try struct {
	ID      string `json:"id"`
	Agent   string `json:"agent"`
	Who     string `json:"who,omitempty"` // the ID of the agent: another one can have its name later
	Repo    string `json:"repo"`
	Ticket  int    `json:"ticket,omitempty"` // at which it worked then
	Command string `json:"command"`
	Folder  string `json:"folder,omitempty"` // below the top of the repository
	Fresh   bool   `json:"fresh,omitempty"`
	// Commit has all that lay in the folder. Onto, Roots and Left are those of Handed.
	Commit string   `json:"commit"`
	Onto   []string `json:"onto,omitempty"`
	Roots  []string `json:"roots,omitempty"`
	Left   []string `json:"left,omitempty"`

	State   string   `json:"state"`
	Step    string   `json:"step,omitempty"`  // where it is, or where it ended
	Words   string   `json:"words,omitempty"` // one sentence, unless it has ended by itself
	Help    string   `json:"help,omitempty"`
	Code    *int     `json:"exit_code,omitempty"`
	Limit   string   `json:"limit,omitempty"` // as in Round
	Most    int      `json:"most,omitempty"`
	Refused []string `json:"refused,omitempty"`
	// Changed are the files that the command has changed or made, as far as git does not leave them out. NotSeen: nobody could look.
	Changed []string `json:"changed,omitempty"`
	NotSeen bool     `json:"not_seen,omitempty"`
	// First is the first error that it wrote, and Last are its last lines.
	First string   `json:"first_error,omitempty"`
	Last  []string `json:"last,omitempty"`

	Asked time.Time  `json:"asked"`
	Began *time.Time `json:"began,omitempty"` // it, and not the command
	Over  *time.Time `json:"over,omitempty"`
	Took  []Took     `json:"took,omitempty"`
	Runs  int        `json:"runs,omitempty"` // so often it was begun
	Told  bool       `json:"told,omitempty"`
	Where string     `json:"where,omitempty"`

	// Waiting is there while it waits, and is not kept.
	Waiting *Waiting `json:"waiting,omitempty"`
	// Again: the agent had asked for the same already, and gets that one.
	Again bool `json:"-"`
}

func (t *Try) over() bool { return t.State != Waits && t.State != Runs }

// went is how a try ended, "" when that says nothing about the work.
func (t *Try) went() string {
	switch {
	case t.State == Ended && t.Code != nil && *t.Code == 0:
		return ledger.TryPassed
	case t.State == Ended && t.Code != nil, t.State == AtLimit:
		return ledger.TryRed
	}
	return ""
}

// Hands is what a try needs of the agents.
type Hands interface {
	// HandsIn writes a pack of git to out with what lies in the folder of an agent and is in none of the commits known. When that is more
	// than most KB nothing is written, KB says how much it is, and the error says it to the agent.
	HandsIn(ctx context.Context, agent string, known []string, most int, out io.Writer) (Handed, error)
	// Known is the ID of an agent that there is, also of one that waits or is stopped for a while, "" for none.
	Known(agent string) (id string)
	// Goes is who does now what the agent with that ID did: itself, by the name that it has now, or the one that has taken over from it.
	// It is "" when nobody does.
	Goes(id string) (agent, now string)
	// Used books how long a box worked for an agent at this ticket, 0 for the one at which it works now, and how the try went: see ledger.TryPassed.
	Used(agent string, ticket int, took time.Duration, how string)
}

// Handed is what lay in the folder of an agent, as one commit. See runtime.Handed.
type Handed struct {
	Commit string
	Onto   []string // commits that Agenity has, on which it lies
	Roots  []string // at which the history of the copy of the agent begins
	Folder string   // in which the agent works
	Left   []string // files that stayed there
	KB     int
}

// Order is what an agent wants to be run.
type Order struct {
	Agent, Repo string
	Ticket      int
	Command     string
	Folder      string // from where the agent works
	Fresh       bool   // in a new box, whatever waits for this agent
}

const (
	mostTryBoxes = 64
	mostCores    = 256

	mostTries   = 300       // that are remembered
	mostOfAgent = 30        // the same of one agent
	quickHand   = 4 << 10   // KB. What is more can be there already, at the Git server
	mostHand    = 200 << 10 // KB
	mostCommand = 8 << 10   // bytes
)

// trying is what is known of them beside what is kept. Rounds.mu guards it.
type trying struct {
	running map[string]context.CancelCauseFunc // by the ID
	output  map[string]*output                 // of those that run
	over    map[string]chan struct{}           // closed when one is over and somebody waits for it
	idle    []*warm
	turn    map[string]time.Time // when the last one of an agent began, by its ID
	waits   map[string]time.Time
	why     map[string]waitsFor // one waits for a reason of its own
	full    waitsFor            // why none begins now
	sends   map[string]time.Time
}

func (r *Rounds) triesBegin() {
	r.tries = trying{running: map[string]context.CancelCauseFunc{}, output: map[string]*output{}, over: map[string]chan struct{}{},
		turn: map[string]time.Time{}, waits: map[string]time.Time{}, why: map[string]waitsFor{}, sends: map[string]time.Time{}}
}

// triesGoOn puts those back into the row that ran when Agenity ended. A box changes nothing outside, so a second time does no harm.
func (r *Rounds) triesGoOn() {
	kept := map[string]bool{}
	for _, one := range r.kept.Tries {
		if one.State == Runs {
			one.State, one.Step, one.Began, one.Took = Waits, "", nil, nil
			if one.Runs >= 2 {
				r.triedLocked(one, outcome{state: Unknown, words: "Agenity ended more than once in the middle of it"})
			}
		}
		kept[one.ID] = true
	}
	files, _ := filepath.Glob(filepath.Join(r.Dir, "*", "tries", "*"))
	for _, file := range files { // of one that Agenity did not note any more
		if id, _, _ := strings.Cut(filepath.Base(file), "."); !kept[id] {
			_ = os.Remove(file)
		}
	}
}

// tryFile is a file of a try: "pack" has what the agent handed in, "log" what the command wrote, "patch" what it changed.
func (r *Rounds) tryFile(one *Try, what string) string {
	return filepath.Join(r.folderOf(one.Repo), "tries", one.ID+"."+what)
}

// noTry is why nobody tries anything here. It is a sentence for an agent.
type noTry struct{ words string }

func (n noTry) Error() string { return n.words }

// ErrNoTry: there is none with that ID, or it is of another agent.
var ErrNoTry = errors.New("You have no such try. Call agenity.try without anything to see yours.")

// Try takes the files of an agent as they lie there now, and puts its command into the row. The error is a sentence for the agent.
func (r *Rounds) Try(ctx context.Context, o Order) (Try, error) {
	o.Command = strings.TrimSpace(o.Command)
	who := ""
	if r.Hands != nil {
		who = r.Hands.Known(o.Agent)
	}
	switch {
	case who == "":
		return Try{}, noTry{"There are no boxes for tries here. Run the command yourself."}
	case o.Command == "":
		return Try{}, errors.New("Say which command.")
	case len(o.Command) > mostCommand:
		return Try{}, fmt.Errorf("A command has at most %d KB. Write it into a file in your folder and run that.", mostCommand>>10)
	case strings.ContainsRune(o.Command, 0):
		return Try{}, errors.New("The command has a zero byte in it.")
	}
	if where := r.now(ctx); where.Place != InBox {
		return Try{}, noTry{r.noBoxHere(where)}
	}
	row := func() error {
		n := 0
		for _, one := range r.kept.Tries {
			if one.Who == who && one.State == Waits {
				n++
			}
		}
		if n >= r.Limits.Of(o.Repo, limits.TriesWait) {
			return fmt.Errorf("%d tries of yours wait already, and that is the most. You are told when each is over; stop one that you do not need any more.", n)
		}
		return nil
	}
	r.mu.Lock()
	r.followLocked()
	err := row()
	r.mu.Unlock()
	if err != nil {
		return Try{}, err
	}
	h, pack, err := r.handsIn(ctx, o)
	if err != nil {
		return Try{}, err
	}
	defer os.Remove(pack) // it is not there any more when all went well
	folder := path.Join(h.Folder, o.Folder)
	if folder == "." {
		folder = ""
	}
	if folder != "" && !filepath.IsLocal(folder) || path.IsAbs(o.Folder) {
		return Try{}, errors.New("folder is one below the top of your repository, as you see it from where you work.")
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	for _, old := range r.kept.Tries {
		if old.Who == who && !old.over() && old.Commit == h.Commit && old.Command == o.Command && old.Folder == folder && old.Fresh == o.Fresh {
			it := r.shownLocked(old)
			it.Again = true
			return it, nil
		}
	}
	if err := row(); err != nil { // it has asked for several in one breath
		return Try{}, err
	}
	r.kept.NextTry++
	one := &Try{ID: "t" + strconv.Itoa(r.kept.NextTry), Agent: o.Agent, Who: who, Repo: o.Repo, Ticket: o.Ticket, Command: o.Command, Folder: folder, Fresh: o.Fresh,
		Commit: h.Commit, Onto: h.Onto, Roots: h.Roots, Left: h.Left, State: Waits, Asked: time.Now()}
	if err := os.Rename(pack, r.tryFile(one, "pack")); err != nil {
		return Try{}, err
	}
	r.kept.Tries = append(r.kept.Tries, one)
	r.forgetsLocked(who)
	if err := r.keepLocked(); err != nil {
		return Try{}, errors.New("Agenity cannot write to its disk now, so nothing is tried.")
	}
	r.wake()
	return r.shownLocked(one), nil
}

func (r *Rounds) noBoxHere(where Where) string {
	_, why, _ := strings.Cut(strings.TrimSuffix(where.Words, "."), "because ")
	return "There is no box here for a try, because " + cmp.Or(why, "none can be started") + ". Run the command yourself, beside you."
}

// handsIn brings the files of an agent into a file of Agenity, which nobody here opens: git reads it in the box. Agenity has most of what
// is large already, from the Git server, so it asks there before it lets an agent hand in much.
func (r *Rounds) handsIn(ctx context.Context, o Order) (h Handed, pack string, err error) {
	dir := filepath.Join(r.folderOf(o.Repo), "tries")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return h, "", err
	}
	f, err := os.CreateTemp(dir, ".pack-")
	if err != nil {
		return h, "", err
	}
	defer func() {
		if err = errors.Join(err, f.Close()); err != nil {
			_ = os.Remove(f.Name())
		}
	}()
	known := func() []string {
		out, _ := r.git(ctx, r.mirrorOf(o.Repo), "for-each-ref", "--format=%(objectname)", "refs/heads")
		return strings.Fields(out)
	}
	has, fetched := known(), error(nil)
	if len(has) == 0 {
		fetched = r.fetchMain(ctx, o.Repo)
		has = known()
	}
	most := quickHand
	if len(has) == 0 {
		most = mostHand
	}
	h, err = r.Hands.HandsIn(ctx, o.Agent, has, most, f)
	if h.KB > most && most == quickHand {
		fetched = r.fetchMain(ctx, o.Repo)
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return h, "", err
		}
		h, err = r.Hands.HandsIn(ctx, o.Agent, known(), mostHand, f)
	}
	if err != nil && fetched != nil && h.KB > mostHand {
		err = fmt.Errorf("%w. The Git server of this project does not answer now, so nobody knows what it has already (%w)", err, fetched)
	}
	return h, f.Name(), err
}

// fetchMain brings the main branch of a project into its mirror.
func (r *Rounds) fetchMain(ctx context.Context, repo string) error {
	r.mu.Lock()
	main := r.projectLocked(repo).Main
	r.mu.Unlock()
	if main == "" {
		heads, name, err := r.Git.Heads(ctx, repo)
		if err != nil || heads[name] == "" { // nobody has pushed anything there yet
			return err
		}
		main = name
	}
	return r.fetch(ctx, r.mirrorOf(repo), &Round{Repo: repo, Branch: main}, main)
}

// forgetsLocked lets old ones go, with their files.
func (r *Rounds) forgetsLocked(who string) {
	all, its := len(r.kept.Tries), 0
	for _, one := range r.kept.Tries {
		if one.Who == who {
			its++
		}
	}
	r.kept.Tries = slices.DeleteFunc(r.kept.Tries, func(one *Try) bool {
		if !one.over() || !one.Told || all <= mostTries && (one.Who != who || its <= mostOfAgent) {
			return false
		}
		if all--; one.Who == who {
			its--
		}
		for _, what := range []string{"pack", "log", "patch"} {
			_ = os.Remove(r.tryFile(one, what))
		}
		return true
	})
}

// ─── the row ─────────────────────────────────────────────────────

// rowLocked are those that wait, in the order in which they get their turn if nobody else asks: the agent that has the fewest running goes
// first, then the one whose last turn is the longest ago.
func (r *Rounds) rowLocked() (row []*Try) {
	running, turn, now := map[string]int{}, maps.Clone(r.tries.turn), time.Now()
	var wait []*Try
	for _, one := range r.kept.Tries {
		switch one.State {
		case Runs:
			running[one.Who]++
		case Waits:
			wait = append(wait, one)
		}
	}
	for len(wait) > 0 {
		at := 0
		for i, one := range wait {
			if first := wait[at]; cmp.Or(running[one.Who]-running[first.Who], turn[one.Who].Compare(turn[first.Who]), one.Asked.Compare(first.Asked)) < 0 {
				at = i
			}
		}
		one := wait[at]
		row, wait = append(row, one), slices.Delete(wait, at, at+1)
		running[one.Who]++
		turn[one.Who] = now
	}
	return row
}

// dueTryLocked is the next one that may begin.
func (r *Rounds) dueTryLocked() *Try {
	now := time.Now()
	for _, one := range r.rowLocked() {
		if !now.Before(r.tries.waits[one.ID]) {
			return one
		}
	}
	return nil
}

// checkWaitsLocked: the check of a push has no room yet. What is there is for it.
func (r *Rounds) checkWaitsLocked() bool {
	return slices.ContainsFunc(r.kept.Rounds, func(one *Round) bool {
		return one.State == Waits && r.standsLocked(one) == nil || r.heldLocked(one)
	})
}

var checkFirst = waitsFor{words: "The check of what somebody has pushed waits for room, and it goes first."}

// tryRoomLocked says why no try can begin now, nothing when one can. A check needs a box at any moment, so on a computer the last room for
// one stays free, unless a check has one already or nothing else works at all.
func (r *Rounds) tryRoomLocked(where Where) waitsFor {
	checks, tries := len(r.running)+len(r.stock), len(r.tries.running)
	switch {
	case where.waits.words != "":
		return where.waits
	case r.checkWaitsLocked():
		return checkFirst
	case tries >= where.Tries:
		return waitsFor{words: fmt.Sprintf("%s, and no more run at once.", manyTries(tries))}
	}
	where.AtOnce = mostBoxes + 1 // that is for checks
	if why := where.room(checks, tries); why.words != "" {
		return why
	}
	if checks == 0 && tries > 0 && where.room(checks+1, tries).words != "" {
		return waitsFor{words: "What memory is left stays free for the check of a push."}
	}
	return waitsFor{}
}

func manyTries(n int) string {
	if n == 1 {
		return "Another try runs"
	}
	return fmt.Sprintf("%d tries run", n)
}

// nextTry takes the next try out of the row and returns what runs it, nil when none can begin now. next calls it when no check waits.
func (r *Rounds) nextTry(ctx context.Context) (run func()) {
	r.mu.Lock()
	none := r.dueTryLocked() == nil
	r.mu.Unlock()
	if none {
		return nil
	}
	where := r.findPlace(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	one := r.dueTryLocked()
	if one == nil || ctx.Err() != nil {
		return nil
	}
	if where.Place != InBox { // it was one when the agent asked
		r.triedLocked(one, outcome{state: NotRun, words: strings.TrimSuffix(r.noBoxHere(where), ".")})
		_ = r.keepLocked()
		return func() {}
	}
	if r.tries.full = r.tryRoomLocked(where); r.tries.full.words != "" {
		return nil
	}
	output, err := newOutput(r.tryFile(one, "log"))
	if err != nil {
		r.tries.full = waitsFor{words: "Agenity cannot write to its disk now.", help: helpFolder}
		return nil
	}
	now := time.Now()
	one.State, one.Began, one.Runs, one.Where, one.Took = Runs, &now, one.Runs+1, where.Ran, nil
	delete(r.tries.why, one.ID)
	own, stop := context.WithCancelCause(ctx)
	r.tries.running[one.ID], r.tries.output[one.ID], r.tries.turn[one.Who] = stop, output, now
	box := r.takesWarmLocked(one, where)
	main := r.projectLocked(one.Repo).Main
	_ = r.keepLocked()
	r.tellsLocked(one.Repo)
	job := *one
	return func() {
		defer stop(nil)
		var step stepTimes
		did, box := r.tries1(own, &job, main, where, box, output, func(next string) {
			r.mu.Lock()
			defer r.mu.Unlock()
			step.next(next, *one.Began)
			one.Step, one.Took = next, slices.Clone(step.took)
		})
		if output.close(); did.file != "" {
			_ = os.WriteFile(r.tryFile(one, "patch"), []byte(did.file), 0o600)
		}
		r.keepsWarm(ctx, box)
		r.endsTry(ctx, own, one, did)
	}
}

// stepTimes measures how long each step takes.
type stepTimes struct {
	took  []Took
	began time.Time
	name  string
}

func (s *stepTimes) next(name string, notBefore time.Time) {
	if s.name != "" {
		if notBefore.After(s.began) { // it waited for its box
			s.began = notBefore
		}
		s.took = append(s.took, Took{Step: s.name, Seconds: time.Since(s.began).Round(time.Second / 10).Seconds()})
	}
	s.name, s.began = name, time.Now()
}

// outcome is what came out of a try.
type outcome struct {
	state, step, words, help, limit string
	first                           string
	code, most                      int
	last, refused, changed          []string
	notSeen                         bool
	file                            string        // the difference that the command has made, for `git apply`
	worked                          time.Duration // of its box
}

// endsTry notes what came out of one.
func (r *Rounds) endsTry(ctx, own context.Context, one *Try, did outcome) {
	r.mu.Lock()
	delete(r.tries.running, one.ID)
	delete(r.tries.output, one.ID)
	delete(r.tries.why, one.ID)
	delete(r.tries.waits, one.ID)
	if ctx.Err() != nil { // it stays at Runs, and goes on after the next start
		r.mu.Unlock()
		return
	}
	switch cause := context.Cause(own); {
	case errors.Is(cause, errStopped):
		did = outcome{state: Stopped, step: did.step, worked: did.worked, words: "You stopped it"}
	case errors.Is(cause, errNoAgent):
		did = outcome{state: Stopped, step: did.step, worked: did.worked, words: "Its agent is not there any more"}
	}
	if did.state == Waits { // it had no room after all
		one.State, one.Step, one.Began, one.Took = Waits, "", nil, nil
		one.Runs--
		r.tries.waits[one.ID], r.tries.why[one.ID] = time.Now().Add(r.pause/10), waitsFor{did.words, did.help}
	} else {
		r.triedLocked(one, did)
	}
	_ = r.keepLocked()
	r.tellsLocked(one.Repo)
	job := *one
	r.mu.Unlock()
	if did.worked > 0 {
		r.Hands.Used(job.Agent, job.Ticket, did.worked, job.went())
	}
}

// triedLocked notes the end of a try, whether it ran or not.
func (r *Rounds) triedLocked(one *Try, did outcome) {
	now := time.Now()
	one.State, one.Step, one.Words, one.Help, one.Limit, one.Most, one.Over = did.state, did.step, did.words, did.help, did.limit, did.most, &now
	one.Refused, one.Changed, one.NotSeen, one.First, one.Last = did.refused, did.changed, did.notSeen, did.first, did.last
	if one.Words != "" {
		one.Words = capital(one.Words) + "."
	}
	if did.state == Ended {
		one.Code = &did.code
	}
	if did.state == Stopped { // whoever stopped it knows
		one.Told = true
	}
	_ = os.Remove(r.tryFile(one, "pack"))
	if over := r.tries.over[one.ID]; over != nil {
		close(over)
		delete(r.tries.over, one.ID)
	}
}

var (
	errStopped = errors.New("its agent has stopped it")
	errNoAgent = errors.New("its agent is gone")
)

// ─── for its agent ───────────────────────────────────────────────

// followLocked gives each try and each box that waits to whoever does now what its agent did, by the name of now. Who is "" for those of
// which nobody wants to know any more.
func (r *Rounds) followLocked() {
	type agent struct{ name, id string }
	now := map[string]agent{}
	goes := func(name, id *string) {
		is, asked := now[*id]
		if !asked && *id != "" {
			is.name, is.id = r.Hands.Goes(*id)
			now[*id] = is
		}
		if *id = is.id; is.id != "" {
			*name = is.name
		}
	}
	for _, one := range r.kept.Tries {
		goes(&one.Agent, &one.Who)
	}
	for _, box := range r.tries.idle {
		goes(&box.agent, &box.who)
	}
}

func (r *Rounds) ofAgentLocked(agent, id string) *Try {
	who := ""
	if r.Hands != nil {
		r.followLocked()
		who = r.Hands.Known(agent)
	}
	at := slices.IndexFunc(r.kept.Tries, func(one *Try) bool { return one.ID == id && one.Who == who && who != "" })
	if at < 0 {
		return nil
	}
	return r.kept.Tries[at]
}

// Stop ends a try of an agent, or takes it out of the row.
func (r *Rounds) Stop(agent, id string) (Try, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	one := r.ofAgentLocked(agent, id)
	if one == nil {
		return Try{}, ErrNoTry
	}
	r.stopLocked(one, errStopped, "You stopped it")
	return r.shownLocked(one), nil
}

func (r *Rounds) stopLocked(one *Try, why error, words string) {
	if stop := r.tries.running[one.ID]; stop != nil {
		stop(why) // it notes its end itself
	} else if one.State == Waits {
		r.triedLocked(one, outcome{state: Stopped, words: words})
		_ = r.keepLocked()
	}
}

// Tried is a try of an agent, once it is over or so much time has gone by. told says that the agent has read then what came out, so that
// nobody tells it a second time.
func (r *Rounds) Tried(ctx context.Context, agent, id string, wait time.Duration) (Try, error) {
	r.mu.Lock()
	one := r.ofAgentLocked(agent, id)
	if one == nil {
		r.mu.Unlock()
		return Try{}, ErrNoTry
	}
	over := r.tries.over[id]
	if over == nil && !one.over() {
		over = make(chan struct{})
		r.tries.over[id] = over
	}
	was := one.over()
	r.mu.Unlock()
	if !was && wait > 0 {
		select {
		case <-over:
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if one.over() && !one.Told && ctx.Err() == nil {
		one.Told = true
		_ = r.keepLocked()
	}
	return r.shownLocked(one), nil
}

// TriesOf are those of an agent, the newest first.
func (r *Rounds) TriesOf(agent string) (all []Try) {
	if r.Hands == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.followLocked()
	who := r.Hands.Known(agent)
	for _, one := range slices.Backward(r.kept.Tries) {
		if one.Who == who && who != "" {
			all = append(all, r.shownLocked(one))
		}
	}
	return all
}

// TriesNow is whether something that an agent tries waits or runs.
func (r *Rounds) TriesNow(agent string) bool {
	return slices.ContainsFunc(r.TriesOf(agent), func(t Try) bool { return t.State == Waits || t.State == Runs })
}

// Busy are the tries that wait or run now, for a person.
type Busy struct {
	Tries []Try `json:"tries"`
	Full  *Full `json:"full,omitempty"` // nil when nobody waits
}

// Full says how much runs in boxes, how much waits for one, and for what the first of them waits.
type Full struct {
	Checks int    `json:"checks"`
	Runs   int    `json:"runs"` // tries
	Wait   int    `json:"wait"` // of both kinds
	Why    string `json:"why,omitempty"`
	Help   string `json:"help,omitempty"`
}

// Busy says it.
func (r *Rounds) Busy() (is Busy) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.Hands != nil {
		r.followLocked()
	}
	full := Full{}
	waits := func(why, help string) {
		if full.Wait++; full.Why == "" {
			full.Why, full.Help = why, help
		}
	}
	for _, one := range r.kept.Rounds {
		switch {
		case r.heldLocked(one):
			why := r.why[one.ID]
			waits(why.words, why.help)
		case one.State == Waits:
			why := r.reasonLocked(one)
			waits(why.words, why.help)
		case one.State == Runs:
			full.Checks++
		}
	}
	for _, one := range r.kept.Tries {
		if one.over() || one.Who == "" {
			continue
		}
		it := r.shownLocked(one)
		if it.Waiting != nil {
			waits(it.Waiting.Why, it.Waiting.Help)
		} else {
			full.Runs++
		}
		it.Onto, it.Roots, it.Left, it.Who = nil, nil, nil, ""
		is.Tries = append(is.Tries, it)
	}
	if full.Wait > 0 {
		is.Full = &full
	}
	return is
}

// triesOfLocked is what a person sees: those that wait or run, and the last of each agent.
func (r *Rounds) triesOfLocked(repo string) (all []Try) {
	last := map[string]int{}
	for _, one := range slices.Backward(r.kept.Tries) {
		if repo != "" && one.Repo != repo {
			continue
		}
		if last[one.Who]++; one.over() && last[one.Who] > 5 {
			continue
		}
		it := r.shownLocked(one)
		it.Onto, it.Roots, it.Left, it.Who = nil, nil, nil, ""
		all = append(all, it)
	}
	return all
}

// shownLocked is a try with what it waits for.
func (r *Rounds) shownLocked(one *Try) Try {
	it := *one
	it.Took = slices.Clone(one.Took)
	why := r.tries.why[one.ID]
	switch {
	case one.State == Waits:
		if why.words == "" {
			why = r.tries.full
			if r.checkWaitsLocked() { // as long as one does, nobody looks whether there is room for a try
				why = checkFirst
			}
		}
		it.Waiting = &Waiting{Before: slices.Index(r.rowLocked(), one), Why: why.words, Help: why.help}
	case one.State == Runs && why.words != "": // it has its turn, and waits for its box
		it.Waiting = &Waiting{Why: why.words, Help: why.help}
	}
	return it
}

// Output is what a try has written so far, as one text, and what is missing in it.
func (r *Rounds) Output(agent, id string) (string, error) {
	r.mu.Lock()
	one := r.ofAgentLocked(agent, id)
	if one == nil {
		r.mu.Unlock()
		return "", ErrNoTry
	}
	live, file := r.tries.output[id], r.tryFile(one, "log")
	r.mu.Unlock()
	if live != nil {
		return live.text(), nil
	}
	text, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(text), err
}

// Patch is what a try has changed, for `git apply`, "" for nothing or when it is too much.
func (r *Rounds) Patch(agent, id string) (string, error) {
	r.mu.Lock()
	one := r.ofAgentLocked(agent, id)
	if one == nil {
		r.mu.Unlock()
		return "", ErrNoTry
	}
	file := r.tryFile(one, "patch")
	r.mu.Unlock()
	text, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(text), err
}

// ─── boxes that wait for their agent ─────────────────────────────

// How long a box waits for the next try of its agent. Tests change it.
var (
	waitsHere = 30 * time.Minute // on this computer it takes room on the disk and no more
	waitsAway = 5 * time.Minute  // a cluster keeps memory and processors for it
	mostWarm  = 12
)

// takesWarmLocked is the box that waits for this agent, nil when there is none that is as the settings are now.
func (r *Rounds) takesWarmLocked(one *Try, where Where) *warm {
	for i, box := range slices.Backward(r.tries.idle) {
		if box.who == one.Who && box.repo == one.Repo {
			r.tries.idle = slices.Delete(r.tries.idle, i, i+1)
			if !one.Fresh && box.like == r.likeLocked(one.Repo, where) && time.Now().Before(box.until) {
				return box
			}
			go box.c.close()
		}
	}
	return nil
}

// likeLocked is all that a person has set for a box, in one line.
func (r *Rounds) likeLocked(repo string, where Where) string {
	return fmt.Sprint(where.site.ID, where.site.Kind, where.Cores, where.MemoryMiB, where.DiskMiB, where.Minutes, r.kept.Settings.Hosts, r.kept.Settings.HostsOf[repo])
}

// keepsWarm lets a box wait for the next try of its agent, when its computer has room for that.
func (r *Rounds) keepsWarm(ctx context.Context, box *warm) {
	if box == nil {
		return
	}
	if ctx.Err() != nil {
		box.c.close()
		return
	}
	if box.c.where.Kind == OnComputer {
		look, cancel := context.WithTimeout(ctx, 20*time.Second)
		free, err := box.c.free(look)
		cancel()
		if err != nil || free < 2*box.c.where.DiskMiB+diskLeft {
			box.c.close()
			return
		}
	}
	box.c.promises(0) // nothing writes there now
	r.mu.Lock()
	defer r.mu.Unlock()
	box.since = time.Now()
	r.tries.idle = append(r.tries.idle, box)
	if len(r.tries.idle) > mostWarm {
		go r.tries.idle[0].c.close()
		r.tries.idle = slices.Delete(r.tries.idle, 0, 1)
	}
}

// freesBox ends the box that has waited longest for its agent. It is false when none waits.
func (r *Rounds) freesBox() bool {
	r.mu.Lock()
	if len(r.tries.idle) == 0 {
		r.mu.Unlock()
		return false
	}
	box := r.tries.idle[0]
	r.tries.idle = slices.Delete(r.tries.idle, 0, 1)
	r.mu.Unlock()
	box.c.close()
	return true
}

// tidyTries ends boxes that nobody needs, and what an agent wanted that is not there any more. It also tells what came out.
func (r *Rounds) tidyTries() {
	if r.Hands == nil {
		return
	}
	r.mu.Lock()
	r.followLocked()
	r.mu.Unlock()
	r.tellTries()
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, one := range r.kept.Tries {
		if !one.over() && one.Who == "" {
			r.stopLocked(one, errNoAgent, "Its agent is not there any more")
		}
	}
	if len(r.tries.idle) == 0 {
		return
	}
	// In a cluster a box that waits takes the room of one that somebody waits for. Here it only takes some of the disk, see settles.
	wanted := r.checkWaitsLocked() || slices.ContainsFunc(r.kept.Tries, func(one *Try) bool { return !one.over() && r.tries.why[one.ID].words != "" })
	r.tries.idle = slices.DeleteFunc(r.tries.idle, func(box *warm) bool {
		here := box.c.where.Kind == OnComputer
		lasts := waitsAway
		if here {
			lasts = waitsHere
		}
		if time.Since(box.since) < lasts && time.Now().Before(box.until) && box.who != "" && (here || !wanted) {
			return false
		}
		go box.c.close()
		return true
	})
}

// triesEnd ends the boxes when Agenity ends.
func (r *Rounds) triesEnd() {
	r.mu.Lock()
	idle := r.tries.idle
	r.tries.idle = nil
	r.mu.Unlock()
	for _, box := range idle {
		box.c.close()
	}
}

func processors(n int) string {
	if n == 1 {
		return "1 processor"
	}
	return strconv.Itoa(n) + " processors"
}

// sizeOfTry says what a try may use, for an agent.
func (w Where) sizeOfTry() string {
	return fmt.Sprintf("%s, %s of memory and %s of disk, for %d minutes", processors(w.Cores), places.GB(w.MemoryMiB), places.GB(w.DiskMiB), w.Minutes)
}
