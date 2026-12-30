package delivery

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A round runs the commands of a project on what an agent has pushed, on the merge with the main
// branch, and says at the Git server, at the ticket and to that agent what came out.
//
// Patterns: one consumer of a queue that lies on the disk; at least once for the run of a round
// (it changes nothing outside, so a second time does no harm), at most once for the message to an
// agent. docs/adr/0030.

// How a round stands.
const (
	Waits = "waits"
	Runs  = "runs"
	Green = "green"
	Red   = "red"
	Ended = "ended" // a newer push took its place
	Broke = "broke" // Agenity could not run it, so nobody knows
)

// Round is one of a commit.
type Round struct {
	ID     string `json:"id"`
	Repo   string `json:"repo"` // its address, as a page opens it
	Branch string `json:"branch"`
	Commit string `json:"commit"`
	From   string `json:"from,omitempty"` // the newest commit of the branch before that push
	// Tickets are those that the push is about, the first one most.
	Tickets []int  `json:"tickets,omitempty"`
	Agent   string `json:"agent"` // that pushed
	State   string `json:"state"`
	Step    string `json:"step,omitempty"`  // where it is, or where it ended
	Words   string `json:"words,omitempty"` // one sentence for a person
	First   string `json:"first_error,omitempty"`
	NoWalk  bool   `json:"no_walk,omitempty"` // the project has none yet
	Reds    int    `json:"reds,omitempty"`    // red ones of this branch in a row, with this one

	Asked time.Time  `json:"asked"`
	Began *time.Time `json:"began,omitempty"`
	Over  *time.Time `json:"over,omitempty"`

	Tries int      `json:"tries,omitempty"`
	Last  []string `json:"last,omitempty"` // lines of the log
	Told  bool     `json:"told,omitempty"` // to its agent, the ticket and the Git server
}

// Ticket is the one that a round is most about, 0 for none.
func (r Round) Ticket() int {
	if len(r.Tickets) == 0 {
		return 0
	}
	return r.Tickets[0]
}

func (r Round) over() bool { return r.State != Waits && r.State != Runs }

// project is what is known of a repository.
type project struct {
	New    bool              `json:"new,omitempty"`    // Agenity has made it, so its first ticket is the line
	Line   int               `json:"line,omitempty"`   // the number of that ticket
	Seen   bool              `json:"seen,omitempty"`   // somebody has looked at the branches before
	Heads  map[string]string `json:"heads,omitempty"`  // the branches at the last look, with their newest commits
	Main   string            `json:"main,omitempty"`   // the name of the main one
	Stands bool              `json:"stands,omitempty"` // a round was green once
	Mute   string            `json:"mute,omitempty"`   // why no status stands at the commits
}

type kept struct {
	Next     int                 `json:"next"`
	Rounds   []*Round            `json:"rounds"`
	Projects map[string]*project `json:"projects"`
}

// mostKept is how many rounds are remembered.
const mostKept = 200

// Pusher is an agent that has pushed a commit.
type Pusher struct {
	Agent string
	Line  string // the mise.toml of that commit, "" when it has none
}

// Agents are those of this Agenity.
type Agents interface {
	// Repos are the repositories in which agents work now.
	Repos() []string
	// Pushed is the agent that has pushed a commit as the newest of a branch, false when it was
	// none of them. An error means that nobody can say it now.
	Pushed(ctx context.Context, repo, branch, commit string) (Pusher, bool, error)
	// Tickets are those that an agent was given in a repository.
	Tickets(agent, repo string) []int
	// Lead leads the work of an agent, "" when there is none.
	Lead(agent string) string
	// Tell gives an agent a message of Agenity itself.
	Tell(agent, text string) error
	// Contained says that agents run in containers of their own.
	Contained() bool
}

// Git gets what lies at the Git servers, with the accounts of the person.
type Git interface {
	// Heads are the branches of a repository with their newest commits, and the main one.
	Heads(ctx context.Context, repo string) (heads map[string]string, main string, err error)
	// Fetch brings branches into a bare repository in a folder of Agenity.
	Fetch(ctx context.Context, repo, into string, branches ...string) error
}

// Event is one thing that happened to a ticket.
type Event struct {
	Kind   string // "round.green", "round.red", "round.broke"
	Repo   string
	Ticket int // 0 for none
	Agent  string
	Words  string
	Facts  map[string]any
}

// Log takes the events. Whoever keeps them for good takes the place of the one that is there.
type Log interface{ Event(Event) }

// Options are what Rounds needs.
type Options struct {
	Dir    string   // a folder of its own in the state folder
	Self   []string // how this program is called, for the box
	Mise   *Mise
	Server Server
	Agents Agents
	Git    Git
	Log    Log
	// Ports are those of Agenity on this computer. The code of a round does not reach them.
	Ports func() []int
	// Limit is how long a round may take, 10 minutes when it is 0. What is fetched once for all
	// rounds of a project has as long again.
	Limit time.Duration
	// Look is how often somebody looks for new commits, 20 seconds when it is 0.
	Look time.Duration
}

// Rounds are those of an installation: a queue, and one of them runs.
type Rounds struct {
	Options

	mu      sync.Mutex
	kept    kept
	running string // the ID
	stop    context.CancelCauseFunc
	work    chan struct{}
	looks   sync.Map   // repository → *looking
	fetches sync.Mutex // one at a time writes into a mirror
	waits   map[string]time.Time
	noWalls string
}

// looking lets one at a time look at a repository.
type looking struct {
	mu    sync.Mutex
	fails int
	next  time.Time
	asked int            // how often the first ticket could not be made
	odd   map[string]int // branch and commit whose agent could not be found out, and how often
}

var (
	errNewer = errors.New("a newer push took its place")
	errLimit = errors.New("it took too long")
	errLeave = errors.New("Agenity ends")
)

// New opens the rounds of an installation. Run starts them.
func New(o Options) (*Rounds, error) {
	o.Limit, o.Look = cmp.Or(o.Limit, 10*time.Minute), cmp.Or(o.Look, 20*time.Second)
	r := &Rounds{Options: o, work: make(chan struct{}, 1), waits: map[string]time.Time{}}
	r.kept.Projects = map[string]*project{}
	if err := os.MkdirAll(r.Dir, 0o700); err != nil {
		return nil, err
	}
	text, err := os.ReadFile(r.file())
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return r, nil
	case err == nil:
		err = json.Unmarshal(text, &r.kept)
	}
	if err != nil {
		return nil, fmt.Errorf("the rounds of the projects cannot be read, so none runs: %s: %w", r.file(), err)
	}
	if r.kept.Projects == nil {
		r.kept.Projects = map[string]*project{}
	}
	for _, one := range r.kept.Rounds {
		if one.State == Runs { // Agenity ended in the middle of it
			one.State, one.Step, one.Began = Waits, "", nil
			if one.Tries >= 2 {
				r.overLocked(one, Broke, "Agenity ended twice in the middle of this round, so nobody knows. Push again to repeat it.")
			}
		}
	}
	return r, r.keepLocked()
}

func (r *Rounds) file() string { return filepath.Join(r.Dir, "rounds.json") }

// keepLocked writes all of it to the disk. The caller holds mu, or nobody else has r yet.
func (r *Rounds) keepLocked() error {
	if over := len(r.kept.Rounds) - mostKept; over > 0 {
		for _, old := range r.kept.Rounds[:over] {
			_ = os.Remove(r.logOf(old))
		}
		r.kept.Rounds = slices.Clone(r.kept.Rounds[over:])
	}
	text, err := json.Marshal(r.kept)
	if err == nil {
		if err = os.WriteFile(r.file()+".tmp", text, 0o600); err == nil {
			err = os.Rename(r.file()+".tmp", r.file())
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "delivery: the rounds are not kept: %v\n", err)
	}
	return err
}

// projectLocked is what is known of a repository.
func (r *Rounds) projectLocked(repo string) *project {
	p := r.kept.Projects[repo]
	if p == nil {
		p = &project{}
		r.kept.Projects[repo] = p
	}
	if p.Heads == nil {
		p.Heads = map[string]string{}
	}
	return p
}

// folderOf is where the rounds of a repository have their files.
func (r *Rounds) folderOf(repo string) string {
	sum := sha256.Sum256([]byte(repo))
	name := regexp.MustCompile(`[^A-Za-z0-9.-]+`).ReplaceAllString(repo[strings.LastIndex(repo, "/")+1:], "-")
	return filepath.Join(r.Dir, strings.Trim(name, ".-")+"-"+hex.EncodeToString(sum[:4]))
}

func (r *Rounds) mirrorOf(repo string) string { return filepath.Join(r.folderOf(repo), "mirror.git") }

func (r *Rounds) logOf(one *Round) string {
	return filepath.Join(r.folderOf(one.Repo), "logs", one.ID+".log")
}

// NewProject is called for a repository that Agenity has made just now, before an agent works
// there: its first ticket is the line.
func (r *Rounds) NewProject(ctx context.Context, repo string) {
	r.mu.Lock()
	r.projectLocked(repo).New = true
	_ = r.keepLocked()
	r.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if heads, main, err := r.Git.Heads(ctx, repo); err == nil {
		r.mu.Lock()
		if p := r.projectLocked(repo); !p.Seen {
			p.Seen, p.Heads, p.Main = true, heads, main
		}
		r.mu.Unlock()
	}
	r.firstTicket(ctx, repo)
}

// firstTicket makes it, unless it is there. What does not work now is tried again at the next look.
func (r *Rounds) firstTicket(ctx context.Context, repo string) {
	number, err := firstTicket(ctx, r.Server, repo)
	r.mu.Lock()
	defer r.mu.Unlock()
	switch p := r.projectLocked(repo); {
	case number > 0: // also when it has no points
		p.Line = number
	case err == nil:
		p.New = false // it has tickets of its own
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "delivery: the first ticket of a new project: %v\n", err)
	}
	_ = r.keepLocked()
}

// Run looks for new commits and runs the rounds, until ctx ends.
func (r *Rounds) Run(ctx context.Context) {
	var both sync.WaitGroup
	both.Go(func() {
		tick := time.NewTicker(r.Look)
		defer tick.Stop()
		for {
			r.lookAll(ctx)
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	})
	both.Go(func() {
		for {
			r.tellAll(ctx)
			if r.take(ctx) {
				continue
			}
			select {
			case <-ctx.Done():
				return
			case <-r.work:
			case <-time.After(time.Second):
			}
		}
	})
	both.Wait()
}

// ─── new commits ─────────────────────────────────────────────────

func (r *Rounds) lookAll(ctx context.Context) {
	for _, repo := range r.Agents.Repos() {
		if ctx.Err() != nil {
			return
		}
		at := r.lookingAt(repo)
		at.mu.Lock()
		due := !time.Now().Before(at.next)
		at.mu.Unlock()
		if due {
			r.look(ctx, repo)
		}
	}
}

func (r *Rounds) lookingAt(repo string) *looking {
	at, _ := r.looks.LoadOrStore(repo, &looking{odd: map[string]int{}})
	return at.(*looking)
}

// look finds what is new at the Git server and puts a round into the queue for it.
func (r *Rounds) look(ctx context.Context, repo string) {
	at := r.lookingAt(repo)
	at.mu.Lock()
	defer at.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	r.mu.Lock()
	p, off := *r.projectLocked(repo), r.apart() != ""
	r.mu.Unlock()
	if p.New && p.Line == 0 && at.asked < 5 {
		at.asked++
		r.firstTicket(ctx, repo)
	}
	heads, main, err := r.Git.Heads(ctx, repo)
	if err != nil { // it stands in the log already; a server that is down is not asked all the time
		at.fails++
		at.next = time.Now().Add(min(r.Look<<min(at.fails, 5), 5*time.Minute))
		return
	}
	at.fails = 0
	if !p.Seen && !p.New { // what was pushed before anybody looked is nobody's round
		p.Heads = heads
	}
	for _, branch := range slices.Sorted(maps.Keys(heads)) {
		commit := heads[branch]
		if p.Heads[branch] == commit {
			continue
		}
		who, ours, err := r.Agents.Pushed(ctx, repo, branch, commit)
		key := branch + " " + commit
		if err != nil {
			if at.odd[key]++; at.odd[key] < 5 { // at the next look the agent may answer
				heads[branch] = p.Heads[branch]
				if heads[branch] == "" {
					delete(heads, branch)
				}
				continue
			}
			fmt.Fprintf(os.Stderr, "delivery: nobody can say who pushed %s, so it has no round: %v\n", short(commit), err)
		}
		delete(at.odd, key)
		if ours && (HasLine(who.Line) || p.Stands) && !off {
			one := &Round{Repo: repo, Branch: branch, From: p.Heads[branch], Commit: commit, Agent: who.Agent}
			onto := main
			if heads[main] == "" {
				onto = branch
			}
			mirror := r.mirrorOf(repo)
			if err := r.fetch(ctx, mirror, one, onto); err != nil { // the round tries it again
				fmt.Fprintf(os.Stderr, "delivery: %s is not fetched yet: %v\n", short(commit), err)
			}
			one.Tickets = r.ticketsOf(ctx, mirror, one, onto)
			r.ask(one)
			r.say(ctx, Round{Repo: repo, Commit: commit}, "pending", "Waits for its turn.")
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.projectLocked(repo)
	for branch := range now.Heads {
		if heads[branch] == "" {
			r.endOlderLocked(repo, branch, "the branch is gone")
		}
	}
	changed := !now.Seen || now.Main != main || len(now.Heads) != len(heads)
	for branch, commit := range heads {
		changed = changed || now.Heads[branch] != commit
	}
	if now.Seen, now.Heads, now.Main = true, heads, main; changed {
		_ = r.keepLocked()
	}
}

// ask puts a round into the queue. It ends the older one of the same branch.
func (r *Rounds) ask(one *Round) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.endOlderLocked(one.Repo, one.Branch, errNewer.Error())
	r.kept.Next++
	one.ID, one.State, one.Asked = "r"+strconv.Itoa(r.kept.Next), Waits, time.Now()
	r.kept.Rounds = append(r.kept.Rounds, one)
	_ = r.keepLocked()
	r.wake()
}

func (r *Rounds) wake() {
	select {
	case r.work <- struct{}{}:
	default:
	}
}

// endOlderLocked ends the round of a branch that waits or runs.
func (r *Rounds) endOlderLocked(repo, branch, why string) {
	for _, old := range r.kept.Rounds {
		if old.Repo != repo || old.Branch != branch || old.over() {
			continue
		}
		if old.State == Runs && old.ID == r.running {
			r.stop(errNewer) // it notes its end itself
			continue
		}
		r.overLocked(old, Ended, capital(why)+".")
	}
}

// overLocked notes how a round ended.
func (r *Rounds) overLocked(one *Round, state, words string) {
	now := time.Now()
	one.State, one.Words, one.Over = state, words, &now
	if state != Red {
		return
	}
	one.Reds = 1
	for _, old := range slices.Backward(r.kept.Rounds) {
		if old == one || old.Repo != one.Repo || old.Branch != one.Branch {
			continue
		}
		if old.State == Red {
			one.Reds += old.Reds
		}
		if old.State == Red || old.State == Green {
			return
		}
	}
}

// ─── the queue ───────────────────────────────────────────────────

// take runs the next round. It is false when none waits.
func (r *Rounds) take(ctx context.Context) bool {
	r.mu.Lock()
	at := slices.IndexFunc(r.kept.Rounds, func(one *Round) bool { return one.State == Waits && !time.Now().Before(r.waits[one.ID]) })
	if at < 0 || ctx.Err() != nil {
		r.mu.Unlock()
		return false
	}
	one := r.kept.Rounds[at]
	if r.noWalls = r.apart(); r.noWalls != "" {
		r.overLocked(one, Broke, r.noWalls)
		_ = r.keepLocked()
		r.mu.Unlock()
		return true
	}
	now := time.Now()
	one.State, one.Began, one.Tries = Runs, &now, one.Tries+1
	own, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	r.running, r.stop = one.ID, stop
	p := *r.projectLocked(one.Repo)
	_ = r.keepLocked()
	job := *one
	r.mu.Unlock()

	did := r.runs(own, &job, p, func(step string) {
		r.mu.Lock()
		one.Step = step
		r.mu.Unlock()
	})

	r.mu.Lock()
	defer r.mu.Unlock()
	r.running = ""
	one.Tickets, one.Step, one.First, one.Last, one.NoWalk = job.Tickets, did.step, did.first, did.last, did.noWalk
	switch {
	case ctx.Err() != nil: // it stays at Runs, and goes on after the next start
		return false
	case errors.Is(context.Cause(own), errNewer):
		r.overLocked(one, Ended, "A newer push took its place.")
	case did.state == Broke && one.Tries < 2: // once more, in a while
		one.State, one.Step = Waits, ""
		r.waits[one.ID] = time.Now().Add(r.Look * 3)
		_ = r.keepLocked()
		return true
	default:
		r.overLocked(one, did.state, did.words)
	}
	if one.State == Green {
		r.projectLocked(one.Repo).Stands = true
	}
	delete(r.waits, one.ID)
	_ = r.keepLocked()
	return true
}

// apart says why no round may run here, "" when they may. An agent in a container must not get
// out of it by the code that it pushes. One that runs as the person themself has all that a round
// has, so there a round goes on with fewer walls, and the page says so.
func (r *Rounds) apart() string {
	walls := WallsHere()
	if r.Agents.Contained() && !(walls.Files && walls.Sockets) {
		return capital(ErrNoWalls.Error()) + ". Your agents have containers of their own, so no round runs here."
	}
	return ""
}

// ─── for the page and for the tools ──────────────────────────────

// Shown is all that a person sees.
type Shown struct {
	Rounds []Round `json:"rounds"` // the newest first
	// Open names what the code of a round can reach on this computer, nil for nothing.
	Open []string `json:"open,omitempty"`
	// Off says why no round runs.
	Off string `json:"off,omitempty"`
	// Mute says why no result stands at the Git server, by the address of the repository.
	Mute map[string]string `json:"mute,omitempty"`
}

// Show is what a person sees of a repository, or of all when it is "".
func (r *Rounds) Show(repo string) Shown {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := Shown{Rounds: []Round{}, Open: WallsHere().Open(), Off: r.apart(), Mute: map[string]string{}}
	for _, one := range slices.Backward(r.kept.Rounds) {
		if repo == "" || one.Repo == repo {
			s.Rounds = append(s.Rounds, *one)
		}
	}
	for at, p := range r.kept.Projects {
		if p.Mute != "" && (repo == "" || at == repo) {
			s.Mute[at] = p.Mute
		}
	}
	return s
}

// LogFile is where the log of a round lies, "" when there is no such round.
func (r *Rounds) LogFile(id string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, one := range r.kept.Rounds {
		if one.ID == id {
			return r.logOf(one)
		}
	}
	return ""
}

// MayClose says in one line why a ticket is not done yet, "" when nothing speaks against it. It
// looks for new commits first: an agent can push and close in one breath.
func (r *Rounds) MayClose(ctx context.Context, repo string, ticket int) string {
	r.mu.Lock()
	off := r.apart() != ""
	r.mu.Unlock()
	if off {
		return ""
	}
	r.look(ctx, repo)
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.projectLocked(repo)
	newest := map[string]*Round{} // of each branch
	nobodyKnows := false          // the last one could not be run
	var good time.Time            // when the last green one of this ticket was asked for
	for _, one := range r.kept.Rounds {
		if one.Repo != repo || one.State == Ended {
			continue
		}
		if newest[one.Branch] = one; one.State == Green && slices.Contains(one.Tickets, ticket) {
			good = one.Asked
		}
		nobodyKnows = one.State == Broke
	}
	for _, branch := range slices.Sorted(maps.Keys(newest)) {
		one := newest[branch]
		if !slices.Contains(one.Tickets, ticket) {
			continue
		}
		about := fmt.Sprintf("Ticket #%d is not done: the round of %s (%s)", ticket, one.Branch, short(one.Commit))
		switch {
		case !one.over():
			return about + " is not over. Agenity tells " + one.Agent + " when it is, so end your turn and do not wait."
		case one.State == Red && p.Heads[branch] != "":
			return about + " is red at " + one.Step + ": " + cmp.Or(one.First, one.Words) + ". Repair it and push."
		case one.State == Red && one.Asked.After(good):
			return about + fmt.Sprintf(" was red, and that branch is gone. Push what repairs it, with #%d in the message of the commit.", ticket)
		}
	}
	if ticket == p.Line && !p.Stands && !nobodyKnows {
		return fmt.Sprintf("Ticket #%d is not done: this project has had no green round. Push %s with its check, and Agenity tells you what came out.", ticket, CommandsFile)
	}
	return ""
}

func short(commit string) string { return commit[:min(8, len(commit))] }

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
