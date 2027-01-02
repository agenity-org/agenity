package delivery

import (
	"cmp"
	"context"
	"crypto/rand"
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

	"github.com/agenity-org/agenity/internal/apart"
	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/texts"
)

// A round runs the commands of a project on what an agent has pushed, on the merge with the main
// branch, and says at the Git server, at the ticket and to that agent what came out.
//
// Patterns: one consumer of a queue that lies on the disk, which starts as many rounds at once as
// have room; at least once for the run of a round (it changes nothing outside, so a second time does
// no harm), at most once for the message to an agent. docs/adr/0030 and 0039.

// How a round stands.
const (
	Waits = "waits"
	Runs  = "runs"
	Green = "green"
	Red   = "red"
	Ended = "ended" // a newer push took its place
	// Broke: Agenity could not run it, so nobody knows whether the push is good. That is an answer of
	// its own: it is no proof, it closes no ticket and it makes nobody repair anything. The round is
	// tried again by itself (Next).
	Broke = "broke"
)

// Round is one of a commit.
type Round struct {
	ID     string `json:"id"`
	Repo   string `json:"repo"` // its address, as a page opens it
	Branch string `json:"branch"`
	Commit string `json:"commit"`
	// Onto is the commit of the main branch with which Commit was joined for the checks, "" for one of
	// the main branch itself. What came out is true for these two and for no other pair.
	Onto string `json:"onto,omitempty"`
	From string `json:"from,omitempty"` // the newest commit of the branch before that push
	// Tickets are those that the push is about, the first one most.
	Tickets []int  `json:"tickets,omitempty"`
	Agent   string `json:"agent"` // that pushed
	AgentID string `json:"agent_id,omitempty"`
	State   string `json:"state"`
	Step    string `json:"step,omitempty"`  // where it is, or where it ended
	Words   string `json:"words,omitempty"` // one sentence for a person
	Help    string `json:"help,omitempty"`  // what helps, where a person can do something about it
	First   string `json:"first_error,omitempty"`
	NoWalk  bool   `json:"no_walk,omitempty"` // the project has none yet
	Reds    int    `json:"reds,omitempty"`    // red ones of its ticket in a row, with this one, and of its branch where it names none
	Stop    string `json:"stop,omitempty"`    // with it its ticket stands still, see circle.go

	Asked time.Time  `json:"asked"`
	Began *time.Time `json:"began,omitempty"`
	Over  *time.Time `json:"over,omitempty"`
	// Next is when one of which nobody knows is tried again by itself.
	Next *time.Time `json:"next,omitempty"`

	Tries int      `json:"tries,omitempty"`
	Last  []string `json:"last,omitempty"` // lines of the log
	Told  bool     `json:"told,omitempty"` // to its agent, the ticket and the Git server

	// Where is one sentence: where it ran and why there. Cluster is the name in it, when the person has
	// chosen one of their own.
	Where   string `json:"where,omitempty"`
	Cluster string `json:"cluster,omitempty"`
	// Took are its steps, in their order.
	Took []Took `json:"took,omitempty"`
	// Limit ended it: "time", "memory", "disk", or "full" and "computer" for the disk and the memory of
	// the whole computer, or "unclear" for one of both memories. Most is what it had of one of the first
	// three: seconds, or MB.
	Limit string `json:"limit,omitempty"`
	Most  int    `json:"most,omitempty"`
	// Refused are the hosts that it wanted and that a box does not reach.
	Refused []string `json:"refused,omitempty"`
	// Changes are what the push does to its judge and nobody has said yes to (docs/adr/0049).
	Changes []Change `json:"changes,omitempty"`
	Ask     *Ask     `json:"ask,omitempty"` // whether they may stay
	// Small: its box had less disk than the settings say, because no more was free, and that was not
	// enough. It waits for one that has all of it.
	Small bool `json:"small,omitempty"`

	// Found is what is not safe and new with it, when it ended at the step "safe".
	Found []safety.Finding `json:"found,omitempty"`

	// Lacks is since when it waits for something that does not end by itself. Heard: its lead knows.
	Lacks *time.Time `json:"lacks,omitempty"`
	Heard bool       `json:"heard,omitempty"`

	// Waiting is there while it waits, and is not kept.
	Waiting *Waiting `json:"waiting,omitempty"`

	// ForStep: the main branch is checked because Agent wants a step for it (steps.go). Without an Agent a person does.
	ForStep bool `json:"for_step,omitempty"`
	// ForTest is the ticket whose test is looked at, which somebody has written before its code (test_first.go).
	ForTest int `json:"for_test,omitempty"`

	processor string            // of the box in which it ran
	measures  []ledger.Measure  // of its commit
	searched  map[string]string // who has looked it through, with the release
	files     string            // git's name of all its files together, joined with the main branch
	notes     *notes            // of its quality, see counts.go
	browser   browser           // that its tests drive
	read      *reading          // it is read a second time before it is merged, see second_reader.go
}

// Took is how long a step took.
type Took struct {
	Step    string  `json:"step"`
	Seconds float64 `json:"seconds"`
}

// Waiting is what a round waits for.
type Waiting struct {
	Before int    `json:"before"`        // so many go first
	Why    string `json:"why,omitempty"` // a sentence
	// Help is what a person can do about it, "" where it ends by itself.
	Help string `json:"help,omitempty"`
	// Soon is in how many seconds it begins, by how long the last ones of those projects took. It is
	// not there where that is not known.
	Soon *int `json:"soon,omitempty"`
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
	Stocks map[string]string `json:"stocks,omitempty"` // of what its stock for a processor is, see stock.go
	Passed map[string]int    `json:"passed,omitempty"` // the least of each limit within which a round was green
	// Searched is the release of each tool that has looked it through once, see safe.go.
	Searched map[string]string `json:"searched,omitempty"`
	// Watched is how its main branch was when somebody looked at it last, and Unsafe are the tickets for what is not safe there, see watch.go.
	Watched *watched                `json:"watched,omitempty"`
	Unsafe  map[string]*knownTicket `json:"unsafe,omitempty"`
	Tried   []tried                 `json:"tried,omitempty"` // the newest last, see counts.go
	// Good is the newest commit of the main branch whose judge is as it should be: its round was green, or
	// somebody has put it there who is no agent. What comes after it is compared with it.
	Good    string `json:"good,omitempty"`
	Allowed []Yes  `json:"allowed,omitempty"` // of these changes
	// Passes are the files for which a round was green, the newest last, and Arrived is what has come to the main branch, see main_branch.go.
	Passes  []string           `json:"passes,omitempty"`
	Arrived *arrived           `json:"arrived,omitempty"`
	Traced  string             `json:"traced,omitempty"`  // the newest commit there whose repairs were looked at, see trace.go
	Whose   map[string]string  `json:"whose,omitempty"`   // the branches that agents have pushed, and which one, see beside.go
	Met     []string           `json:"met,omitempty"`     // what was told already: two branches and the files that both change
	Circles map[string]*circle `json:"circles,omitempty"` // of what its last rounds were red, by Round.of, see circle.go
	Tests   map[int]*testFirst `json:"tests,omitempty"`   // of its tickets, written before their code, see test_first.go
	// Shut are the places where nothing new begins, Opened are those where it does again and since when, and Told is the beginning
	// of the sprint for which whoever leads has heard how much is done again. See shut.go.
	Shut   map[string]*shutPlace `json:"shut,omitempty"`
	Opened map[string]time.Time  `json:"opened,omitempty"`
	Told   time.Time             `json:"told,omitzero"`
	// Reads are the branches that are read a second time, Needs what persons have said about whether a ticket is, and Leave who was started only for
	// that and has answered, see second_reader.go.
	Reads map[string]*reading `json:"reads,omitempty"`
	Needs map[int]*Need       `json:"needs_reader,omitempty"`
	Leave []leaves            `json:"leave,omitempty"`
}

type kept struct {
	Settings Settings             `json:"settings"`
	AtName   string               `json:"at_name,omitempty"` // of the cluster Settings.At. It stays when somebody has taken that out
	Next     int                  `json:"next"`
	Rounds   []*Round             `json:"rounds"`
	Projects map[string]*project  `json:"projects"`
	Said     map[string]time.Time `json:"said,omitempty"`  // what the person was told that helps, see person
	Boxed    bool                 `json:"boxed,omitempty"` // a box has worked here
	NextTry  int                  `json:"next_try,omitempty"`
	Tries    []*Try               `json:"tries,omitempty"` // of the agents, the oldest first, see try.go
}

// mostKept is how many rounds are remembered.
const mostKept = 200

// Pusher is an agent that has pushed a commit.
type Pusher struct {
	Agent string
	ID    string // its lasting one, "" where there is none
	Line  string // the file with the commands in that commit, "" when it has none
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
	// ComesBack notes what was said about a ticket of an agent whose round was red. second: it is the second one in a row. It is
	// true when the agent begins a new conversation for it that begins with that, so nobody has to tell it (docs/adr/0071).
	ComesBack(agent, repo string, ticket int, said string, second bool) bool
	// Tell gives an agent a message of Agenity itself.
	Tell(agent, text string) error
	// Person puts a line of Agenity itself before the person, in the talk with the team of an agent. It
	// asks nothing and calls nobody.
	Person(agent, text string)
	// Contained says that agents run in containers of their own.
	Contained() bool
	// AllContained says that every one of them does, and none is the same user as Agenity.
	AllContained() bool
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
	Kind   string // "round.green", "round.red", "round.broke", Line or Measured
	Repo   string
	Ticket int // 0 for none
	Agent  string
	Words  string
	Facts  map[string]any
	// Measures are those of a commit, in an event of the kind Measured.
	Measures []ledger.Measure
}

// Log takes the events. Whoever keeps them for good takes the place of the one that is there.
type Log interface{ Event(Event) }

// Options are what Rounds needs.
type Options struct {
	Dir  string   // a folder of its own in the state folder
	Self []string // how this program is called, for the box
	// Kits are how a project is built and tested (docs/adr/0103), by the repository. What holds for all projects is asked without one. Nil: all
	// that Agenity brings.
	Kits func(repo string) kits.Set
	// Launchers is the folder for the programs that run the commands of projects beside Agenity, each in one of its own.
	Launchers string
	Server    Server
	Agents    Agents
	Git       Git
	Log       Log
	// Limits are those of the work (docs/adr/0080), by the repository. What holds for all projects is asked without one.
	Limits limits.Reads
	// MayAsk says whether something waits for the person there (docs/adr/0098). Nil: nothing does.
	MayAsk func(repo string, when limits.ID) bool
	// Texts are what agents read, by the repository too.
	Texts texts.Says
	// Ports are those of Agenity on this computer. The code of a round does not reach them.
	Ports func() []int
	// Limit is how long a round may take, 10 minutes when it is 0. What is fetched once for all
	// rounds of a project has as long again.
	Limit time.Duration
	// Safety looks each change through for what is not safe. Nil only in tests: then no round has the step.
	Safety *safety.Search
	// Browsers are those that the tests of projects drive, and BrowsersBy is who has them for the project of a repository. Nil only in tests.
	Browsers   *browsers.Kept
	BrowsersBy func(repo string) browsers.Choice
	// Look is how often somebody looks for new commits, 20 seconds when it is 0.
	Look time.Duration
	// Site gives each round a container of its own. It has no Boxes where nothing can, and NoSite says
	// why, after "because".
	Site   Site
	NoSite string
	// Clusters are those that a person can choose instead. Nil for none.
	Clusters func() []Cluster
	// Hands brings what an agent has in its folder, for a try. Nil: no agent tries anything.
	Hands Hands
	// Desk asks the person what becomes of a ticket that goes round in circles, and says where nothing new begins.
	Desk Desk
	// Testers write the test of a ticket before its code. Nil: nobody does.
	Testers Testers
	// Work knows the tickets, for whoever looks whose work a repair changes and where much is done again, see trace.go and shut.go.
	// Nil: nobody does.
	Work Work
	// Readers read a second time what a mistake would make expensive. Nil: nobody does.
	Readers Readers
}

// Rounds are those of an installation: a queue, and some of them run.
type Rounds struct {
	Options
	boxes *boxes
	walls func() Walls // WallsHere. Tests change it
	// needs are the changes of a push to its judge that wait for a yes: notAllowed. Tests change it.
	needs func(repo, branch string, all []Change) []Change

	mu      sync.Mutex
	kept    kept
	running map[string]context.CancelCauseFunc // by the ID
	stock   map[string]context.CancelCauseFunc // the stocks that are made now, by the repository
	due     map[string]string                  // repositories whose stock may be old, and for which processor
	swept   map[string]bool                    // clusters somewhere else, by the ID, see sweeps
	sweeper sync.Mutex
	work    chan struct{}
	looks   sync.Map   // repository → *looking
	memory  sync.Map   // repository → *safety.Memory
	testing sync.Mutex // one at a time sees how it goes on with a test that is written first
	reading sync.Mutex // the same for what is read a second time
	fetches sync.Mutex // one at a time writes into a mirror
	waits   map[string]time.Time
	why     map[string]waitsFor // a round waits for a reason of its own
	full    waitsFor            // why no other round begins now
	beside  int                 // so many run beside Agenity now
	noBox   string              // why the last box did not start, where none ever has
	noBoxAt time.Time
	again   time.Duration    // before a round that broke is tried once more. Tests change it
	pause   time.Duration    // before what nobody could run is tried again, see tryAgain. The same
	patient time.Duration    // so long a round waits before somebody hears of it, see tellWaiting. The same
	weighed map[string]int64 // what was done again in a project when somebody looked last where that is, see shut.go

	tries trying // see try.go

	news func(repo string)                             // see OnNews
	tag  func(ctx context.Context, repo string, t Tag) // see OnTag

	place   Where
	placed  time.Time
	placing bool
	cleaned chan struct{} // closed when what an earlier Agenity has left is gone
}

// looking lets one at a time look at a repository.
type looking struct {
	mu    sync.Mutex
	fails int
	next  time.Time
	asked int            // how often the first ticket could not be made
	odd   map[string]int // branch and commit whose agent could not be found out, and for how many looks

	guards string // the main branch whose rule is as it should be, and whether it asks for the check
	fault  string // why it is not

	tags   string    // the newest ones, as git said it the last time
	tagsAt time.Time // before that nobody asks for them again
}

var (
	errNewer = errors.New("a newer push took its place")
	errLimit = errors.New("it took too long")
	errLeave = errors.New("Agenity ends")
	errMoved = errors.New("the person has chosen another place")
	// errAskLater: nobody has asked now who pushed a commit.
	errAskLater = errors.New("it is asked later")
)

// New opens the rounds of an installation. Run starts them.
func New(o Options) (*Rounds, error) {
	o.Look = cmp.Or(o.Look, 20*time.Second)
	r := &Rounds{Options: o, work: make(chan struct{}, 1), waits: map[string]time.Time{}, why: map[string]waitsFor{}, again: 3 * o.Look, pause: 5 * time.Minute, patient: 10 * time.Minute, walls: WallsHere, cleaned: make(chan struct{}),
		running: map[string]context.CancelCauseFunc{}, stock: map[string]context.CancelCauseFunc{}, weighed: map[string]int64{}, due: map[string]string{}, swept: map[string]bool{}}
	r.kept.Projects, r.needs = map[string]*project{}, r.notAllowed
	r.triesBegin()
	if r.Site.Boxes != nil || r.Clusters != nil {
		var err error
		if r.boxes, err = newBoxes(); err != nil {
			return nil, err
		}
		r.boxes.frees = r.freesBox
	}
	if err := os.MkdirAll(r.Dir, 0o700); err != nil {
		return nil, err
	}
	if err := apart.Copies(r.Dir, "*/mirror.git"); err != nil {
		return nil, fmt.Errorf("the copies of the repositories from before: %w", err)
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
				r.overLocked(one, Broke, "Agenity ended more than once in the middle of this round.")
				one.Help = helpLog
			}
		}
	}
	r.triesGoOn()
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
	k := r.kits(repo)
	if k.Starts == nil {
		return // nobody would try out what it asks for. It is made as soon as somebody does
	}
	var tests browsers.By
	if r.BrowsersBy != nil {
		tests = r.BrowsersBy(repo).By
	}
	number, err := firstTicket(ctx, k, r.Server, repo, tests)
	if number > 0 {
		r.Log.Event(Event{Kind: Line, Repo: repo, Ticket: number})
	}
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

// Line is the kind of the event that a ticket is the first one of a project, which Agenity itself has made.
const Line = "line"

// Measured is the kind of the event that has the measurements of a commit. No agent tells it, and it belongs to no ticket.
const Measured = "measured"

// tellLines says it of those that a version before has made, which did not tell the log.
func (r *Rounds) tellLines() {
	r.mu.Lock()
	lines := map[string]int{}
	for repo, p := range r.kept.Projects {
		if p.Line > 0 {
			lines[repo] = p.Line
		}
	}
	r.mu.Unlock()
	for repo, number := range lines {
		r.Log.Event(Event{Kind: Line, Repo: repo, Ticket: number})
	}
}

// Run looks for new commits and runs the rounds, until ctx ends.
func (r *Rounds) Run(ctx context.Context) {
	r.tellLines()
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
		r.clean(ctx)
		close(r.cleaned)
		defer r.triesEnd()
		for {
			r.tellAll(ctx)
			r.tidyTries()
			r.testsGoOn()
			r.readsGoOn(ctx)
			if run := r.next(ctx); run != nil {
				both.Go(func() { run(); r.wake() })
				continue
			}
			r.tellWaiting()
			r.tellMain(ctx)
			r.traces(ctx)
			r.repeats(ctx)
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

// clean removes what an earlier Agenity has left when it was ended in the middle of a round.
func (r *Rounds) clean(ctx context.Context) {
	left, _ := filepath.Glob(filepath.Join(r.Dir, "*", atWork+"*"))
	sweep(left...)
	if r.Site.Boxes != nil {
		if err := r.Site.Sweep(ctx); err != nil && ctx.Err() == nil {
			fmt.Fprintf(os.Stderr, "delivery: the boxes of an earlier run are not removed: %v\n", err)
		}
	}
}

// sweeps is clean for a cluster somewhere else, before the first box there: when Agenity starts, its line
// does not stand yet.
func (r *Rounds) sweeps(ctx context.Context, at Site) error {
	if at.ID == "" {
		return nil
	}
	r.sweeper.Lock()
	defer r.sweeper.Unlock()
	if r.swept[at.ID] {
		return nil
	}
	err := at.Sweep(ctx)
	r.swept[at.ID] = err == nil
	return err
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

// mostNew is how many branches the first look asks about. Each costs a question to every agent of the project.
const mostNew = 50

// before are the branches that are nobody's round when somebody looks for the first time. The main branch is as it was found.
// What lies on another one an agent can have pushed a moment ago, and that has its round. A repository with very many has a past.
func before(heads map[string]string, main string) map[string]string {
	if len(heads) > mostNew {
		return heads
	}
	found := map[string]string{}
	if heads[main] != "" {
		found[main] = heads[main]
	}
	return found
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

	off := r.off(r.now(ctx)) != ""
	r.mu.Lock()
	p := *r.projectLocked(repo)
	r.mu.Unlock()
	if p.New && p.Line == 0 && at.asked < 5 {
		at.asked++
		r.firstTicket(ctx, repo)
	}
	if off && (p.Seen || p.New) {
		return // what is pushed meanwhile stays new: it has its round when they run again
	}
	heads, main, err := r.Git.Heads(ctx, repo)
	if err != nil { // it stands in the log already; a server that is down is not asked all the time
		at.fails++
		at.next = time.Now().Add(min(r.Look<<min(at.fails, 5), 5*time.Minute))
		return
	}
	at.fails = 0
	mains := ""  // the agent that pushed to the main branch
	theirs := "" // what a person has on it since the look before
	if !p.Seen && !p.New {
		p.Heads = before(heads, main)
		if off { // an agent can have pushed the others: they stay new until the rounds run
			heads = p.Heads
		}
	}
	r.guard(ctx, at, repo, main, p, heads)
	defer r.lookForTags(ctx, at, repo) // after the rounds, for which somebody waits
	var pushes []onePush
	k := r.kits(repo)
	for _, branch := range slices.Sorted(maps.Keys(heads)) {
		commit := heads[branch]
		if p.Heads[branch] == commit {
			continue
		}
		key := branch + " " + commit
		who, ours, err := Pusher{}, false, errAskLater
		if n := at.odd[key]; n < 5 || n%15 == 0 { // at the next look the agent may answer, and else less often
			who, ours, err = r.Agents.Pushed(ctx, repo, branch, commit)
		}
		if err != nil {
			if at.odd[key]++; at.odd[key] == 5 {
				fmt.Fprintf(os.Stderr, "delivery: nobody can say yet who pushed %s, so its round has to wait: %v\n", short(commit), err)
			}
			if heads[branch] = p.Heads[branch]; heads[branch] == "" { // it stays new
				delete(heads, branch)
			}
			continue
		}
		delete(at.odd, key)
		if ours && branch == main {
			mains = who.Agent
		} else if branch == main {
			theirs = commit
		}
		push := onePush{branch: branch, from: p.Heads[branch], commit: commit}
		if ours {
			push.agent = who.Agent
		}
		pushes = append(pushes, push)
		test, late := 0, false
		if ours && branch != main {
			test, late = r.testOf(repo, branch, who.Agent, nil)
		}
		if ours && k.Starts != nil && (k.Has(who.Line, stepCheck) || p.Stands) && !off && !late {
			one := &Round{Repo: repo, Branch: branch, From: p.Heads[branch], Commit: commit, Agent: who.Agent, AgentID: who.ID}
			onto := main
			if heads[main] == "" {
				onto = branch
			}
			mirror := r.mirrorOf(repo)
			fault := r.fetch(ctx, mirror, one, onto)
			one.Tickets = r.ticketsOf(ctx, mirror, one, onto)
			if fault != nil { // the round tries it again
				fmt.Fprintf(os.Stderr, "delivery: %s is not fetched yet: %v\n", short(commit), fault)
				if len(one.Tickets) == 0 { // nobody can say yet which, so it is about each that this agent has
					one.Tickets = r.Agents.Tickets(who.Agent, repo)
				}
			}
			if test == 0 && branch != main {
				test, _ = r.testOf(repo, branch, who.Agent, one.Tickets)
			}
			if test > 0 {
				r.writes(one, test)
			}
			r.saysWaits(ctx, r.ask(one))
		}
	}
	r.bothSides(ctx, repo, heads, p.Heads, main, pushes)
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.projectLocked(repo)
	for branch, commit := range now.Heads {
		if heads[branch] == "" {
			r.endOlderLocked(repo, branch, "the branch is gone")
		}
		for _, one := range r.kept.Rounds {
			if one.Repo == repo && one.Branch == branch && one.Commit == commit && heads[branch] != commit {
				one.Next = nil // there is nothing any more that could be tried again
			}
		}
	}
	good := cmp.Or(now.Good, p.Heads[main]) // a round can have ended since the look began: what it has said counts
	if theirs != "" && good == p.Heads[main] {
		good = theirs // a person has it so. What agents did before it stays as it was
	}
	changed := !now.Seen || now.Main != main || len(now.Heads) != len(heads) || now.Good != good
	for branch, commit := range heads {
		changed = changed || now.Heads[branch] != commit
	}
	if now.Main == main {
		now.arrives(heads[main], mains)
	}
	if now.Seen, now.Heads, now.Main, now.Good = true, heads, main, good; now.Good == heads[main] {
		now.usedLocked(nil, heads)
	}
	if changed {
		_ = r.keepLocked()
	}
}

// kits are those of a project.
func (r *Rounds) kits(repo string) kits.Set {
	if r.Kits == nil {
		return kits.All()
	}
	return r.Kits(repo)
}

// unset says why no check of a project runs, when nobody is set up who runs its commands. Then its work goes on without one, as in a project that
// has no commands.
func (r *Rounds) unset(repo string) string {
	if r.kits(repo).Starts != nil {
		return ""
	}
	return "No check runs: " + NoStarter + "."
}

// guard sees to the rule of the main branch, at the first look and with each push: somebody can have
// changed it since (docs/adr/0049).
func (r *Rounds) guard(ctx context.Context, at *looking, repo, main string, p project, heads map[string]string) {
	green := p.Stands && r.unset(repo) == "" // nobody waits at the server for a check that never comes
	want := fmt.Sprint(main, " ", green)
	if at.guards == want && maps.Equal(p.Heads, heads) {
		return
	}
	fault := ""
	if err := r.Server.Guard(ctx, repo, main, green); err != nil {
		want, fault = "", err.Error()
	}
	if fault != "" && fault != at.fault {
		fmt.Fprintf(os.Stderr, "delivery: the main branch of %s has not the rule that it should have: %s\n", repo, fault)
	}
	at.guards, at.fault = want, fault
}

// ask puts a round into the queue and ends the older one of the same branch. It says how the round stood then: from now
// on whoever runs it writes into it.
func (r *Rounds) ask(one *Round) Round {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.askLocked(one)
	return *one
}

func (r *Rounds) askLocked(one *Round) {
	r.endOlderLocked(one.Repo, one.Branch, errNewer.Error())
	r.kept.Next++
	one.ID, one.State, one.Asked = "r"+strconv.Itoa(r.kept.Next), Waits, time.Now()
	r.kept.Rounds = append(r.kept.Rounds, one)
	_ = r.keepLocked()
	r.tellsLocked(one.Repo)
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
		if old.Repo != repo || old.Branch != branch {
			continue
		}
		if old.Next = nil; old.over() {
			continue
		}
		if stop := r.running[old.ID]; old.State == Runs && stop != nil {
			stop(errNewer) // it notes its end itself
			continue
		}
		r.overLocked(old, Ended, capital(why)+".")
	}
}

// overLocked notes how a round ended.
func (r *Rounds) overLocked(one *Round, state, words string) {
	now := time.Now()
	one.State, one.Words, one.Over, one.Next = state, words, &now, nil
	if state == Broke {
		one.Next = r.tryAgain(one, now)
	}
	r.countsLocked(one, now)
	r.tellsLocked(one.Repo)
}

// tryAgain is when a round that nobody could run is tried again: soon, then after twice as long each
// time, and at last each hour. What stood in the way is mostly over then. The person has a button.
func (r *Rounds) tryAgain(one *Round, now time.Time) *time.Time {
	if now.Sub(one.Asked) > r.Limits.Long("", limits.CheckWaits) {
		return nil
	}
	next := now.Add(min(r.pause<<min(max(one.Tries-2, 0), 4), 12*r.pause))
	return &next
}

// ─── the queue ───────────────────────────────────────────────────

// take runs the next round, to its end. It is false when none can begin.
func (r *Rounds) take(ctx context.Context) bool {
	run := r.next(ctx)
	if run == nil {
		return false
	}
	run()
	return ctx.Err() == nil
}

// dueLocked is the round that is next: one that waits, and else one of which nobody knows and that is
// tried again. None of a ticket that stands still is.
func (r *Rounds) dueLocked() int {
	now := time.Now()
	if at := slices.IndexFunc(r.kept.Rounds, func(one *Round) bool {
		return one.State == Waits && !now.Before(r.waits[one.ID]) && r.standsLocked(one) == nil
	}); at >= 0 {
		return at
	}
	return slices.IndexFunc(r.kept.Rounds, func(one *Round) bool {
		return one.State == Broke && one.Next != nil && !now.Before(*one.Next) && r.projectLocked(one.Repo).Heads[one.Branch] == one.Commit && r.standsLocked(one) == nil
	})
}

// next takes the next round out of the queue and returns what runs it, nil when none can begin now.
func (r *Rounds) next(ctx context.Context) (run func()) {
	r.mu.Lock()
	none := r.dueLocked() < 0
	r.mu.Unlock()
	if ctx.Err() != nil {
		return nil
	}
	if none {
		if run := r.nextStock(ctx); run != nil {
			return run
		}
		if run := r.nextTry(ctx); run != nil {
			return run
		}
		return r.nextWatch(ctx)
	}
	where := r.findPlace(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	at := r.dueLocked()
	if at < 0 {
		return nil
	}
	one := r.kept.Rounds[at]
	if off := cmp.Or(r.off(where), r.unset(one.Repo)); off != "" {
		r.overLocked(one, Broke, off)
		one.Help = helpOff
		_ = r.keepLocked()
		return func() {}
	}
	if r.full = where.room(len(r.running), len(r.tries.running)); r.full.words != "" {
		return nil
	}
	if one.Tries > 0 && r.stock[one.Repo] != nil { // it would fetch the same beside it, from nothing
		r.why[one.ID] = waitsFor{words: "The tools and packages of the main branch are fetched first, once for all checks of this project."}
		r.waits[one.ID] = time.Now().Add(r.Look / 4)
		return func() {}
	}
	if len(r.stock) > 0 && (where.Place == Beside || len(r.running)+len(r.stock) >= where.AtOnce) {
		for _, stop := range r.stock { // a round goes first
			stop(errGivesWay)
		}
		return nil
	}
	now := time.Now()
	one.State, one.Began, one.Tries, one.Where, one.Cluster, one.Took, one.Over, one.Next, one.Found = Runs, &now, one.Tries+1, where.Ran, where.site.Name, nil, nil, nil, nil
	own, stop := context.WithCancelCause(ctx)
	r.running[one.ID] = stop
	delete(r.why, one.ID)
	p := *r.projectLocked(one.Repo)
	p.Heads = maps.Clone(p.Heads)
	_ = r.keepLocked()
	job := *one
	if where.Place == Beside {
		r.beside++
	}
	where.whole, where.passed = one.Small, maps.Clone(p.Passed)
	return func() {
		defer stop(nil)
		step, began := "", time.Now()
		at := func(next string) {
			r.mu.Lock()
			defer r.mu.Unlock()
			if step != "" {
				if one.Began.After(began) {
					began = *one.Began // it waited for its box
				}
				took := Took{Step: step, Seconds: time.Since(began).Round(time.Second / 10).Seconds()}
				if at := slices.IndexFunc(one.Took, func(t Took) bool { return t.Step == step }); at >= 0 { // it is there for the second time
					one.Took[at].Seconds += took.Seconds
				} else {
					one.Took = append(one.Took, took)
				}
			}
			step, began, one.Step = next, time.Now(), next
			r.tellsLocked(one.Repo)
		}
		did := r.runs(own, &job, p, where, at)
		at("")
		r.concludes(&job, did)
		r.ends(ctx, own, one, job, did, where.Place == Beside)
	}
}

// heldLocked: this round has begun, and its box is not there yet: a cluster lets it wait.
func (r *Rounds) heldLocked(one *Round) bool { return one.State == Runs && r.why[one.ID].words != "" }

// reasonLocked is why a round waits: for something of its own, or for what lets none begin. When its own
// pause is over and a person has to help before any of them can begin, that is what it waits for.
func (r *Rounds) reasonLocked(one *Round) waitsFor {
	if c := r.standsLocked(one); c != nil {
		return waitsFor{words: c.notChecked(one.of())}
	}
	if one.State == Waits && r.full.help != "" && !time.Now().Before(r.waits[one.ID]) {
		return r.full
	}
	return cmp.Or(r.why[one.ID], r.full)
}

// says notes what a round that has begun waits for, nothing when the wait is over. Then it begins anew:
// how long a round takes tells the next ones how long they wait.
func (r *Rounds) says(id string, what waitsFor) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running[id] == nil { // a stock, which nobody waits for
		return
	}
	if what.words != "" {
		r.why[id] = what
	} else if r.why[id].words != "" {
		delete(r.why, id)
		now := time.Now()
		one := r.kept.Rounds[slices.IndexFunc(r.kept.Rounds, func(one *Round) bool { return one.ID == id })]
		one.Began, one.Lacks, one.Heard = &now, nil, false
	}
}

// ends notes what came out of a round.
func (r *Rounds) ends(ctx, own context.Context, one *Round, job Round, did did, beside bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	defer func() { _ = r.keepLocked() }()
	delete(r.running, one.ID)
	delete(r.waits, one.ID)
	delete(r.why, one.ID)
	if beside {
		r.beside--
	}
	one.Onto = job.Onto
	one.Tickets, one.Step, one.First, one.Last, one.NoWalk = job.Tickets, did.step, did.first, did.last, did.noWalk
	one.Limit, one.Most, one.Refused, one.Help, one.Found, one.Changes = did.limit, did.most, did.refused, did.help, did.found, did.changes
	r.searchedLocked(one.Repo, job.searched)
	one.Ask = r.askedLocked(one)
	wait := func(so time.Duration) {
		one.State, one.Step, one.Began, one.Took, one.Limit = Waits, "", nil, nil, ""
		r.waits[one.ID] = time.Now().Add(so)
	}
	if did.noBox != "" && !r.kept.Boxed {
		r.noBox, r.noBoxAt, r.placed = did.noBox, time.Now(), time.Time{}
	}
	if did.state != Waits && job.processor != "" { // also after one that was not green: a slow network makes none without a stock
		r.due[one.Repo] = job.processor
	}
	switch {
	case ctx.Err() != nil: // it stays at Runs, and goes on after the next start
		return
	case errors.Is(context.Cause(own), errNewer):
		r.overLocked(one, Ended, "A newer push took its place.")
	case errors.Is(context.Cause(own), errMoved) && did.state != Green && did.state != Red: // it had no box yet
		one.Tries--
		one.Lacks, one.Heard = nil, false
		wait(0)
		return
	case did.state == Waits: // it had no room after all
		one.Tries--
		one.Small = one.Small || did.small
		wait(r.pause / 5)
		r.why[one.ID] = waitsFor{did.words, did.help}
		return
	case did.state == Broke && one.Tries < 2 && did.most == 0: // once more, in a while
		wait(r.again)
		r.why[one.ID] = waitsFor{words: did.words + " It is tried once more."}
		return
	default:
		one.Lacks, one.Heard = nil, false
		if one.ForTest > 0 && did.state == Broke { // its ticket does not wait until somebody can
			did.state, did.saw = Ended, &sawTest{off: true, why: "Agenity could not run the one that is there: " + did.words}
		}
		r.testSeenLocked(one, did.saw)
		r.overLocked(one, did.state, did.words)
		// That nobody knows was told already when it was tried again and that is still so.
		one.Told = one.Told && one.State == Broke
		if did.most > 0 { // the same limit ends it again. Set tries it when somebody has raised that
			one.Next = nil
		}
	}
	if one.State == Green {
		p := r.projectLocked(one.Repo)
		p.Stands = true
		p.passes(job.files)
		if one.Branch == p.Main {
			p.Good = one.Commit
			p.usedLocked(did.all, nil)
		}
		if p.Passed == nil {
			p.Passed = map[string]int{}
		}
		for limit, had := range did.within {
			p.Passed[limit] = min(cmp.Or(p.Passed[limit], had), had)
		}
	}
}

// nextStock returns what makes the stock of a project new, nil when there is nothing to do. It only
// begins when nobody waits, and gives way to a round.
func (r *Rounds) nextStock(ctx context.Context) (run func()) {
	r.mu.Lock()
	repo, main, was := "", "", ""
	if len(r.stock) == 0 {
		for at, processor := range r.due {
			delete(r.due, at)
			p := r.projectLocked(at)
			repo, main, was = at, p.Main, p.Stocks[processor]
			break
		}
	}
	if repo == "" {
		r.mu.Unlock()
		return nil
	}
	own, stop := context.WithCancelCause(ctx)
	r.stock[repo] = stop // from here on, so that at no time it is neither due nor begun
	r.mu.Unlock()
	key := r.stockKey(ctx, repo, main)
	where := r.findPlace(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	if key == "" || key == was || where.Place != InBox || where.room(len(r.running), len(r.tries.running)).words != "" { // without room: after the next round
		delete(r.stock, repo)
		stop(nil)
		return nil
	}
	return func() {
		defer stop(nil)
		processor, err := r.makesStock(own, repo, main, key, where)
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.stock, repo)
		if err == nil {
			p := r.projectLocked(repo)
			if p.Stocks == nil {
				p.Stocks = map[string]string{}
			}
			p.Stocks[processor] = key
			_ = r.keepLocked()
		} else if ctx.Err() == nil && !errors.Is(err, errGivesWay) {
			fmt.Fprintf(os.Stderr, "delivery: the tools and packages of %s are not kept, so each round fetches them: %v\n", main, err)
		}
	}
}

// ─── where ───────────────────────────────────────────────────────

// findPlace finds out where the rounds run now, and remembers it for the page.
func (r *Rounds) findPlace(ctx context.Context) Where {
	w := r.where(ctx)
	r.mu.Lock()
	defer r.mu.Unlock()
	if ctx.Err() == nil {
		r.place, r.placed = w, time.Now()
	}
	return w
}

const placeHolds = 30 * time.Second

// now is findPlace for a page: it gets what is known, and somebody looks again after that.
func (r *Rounds) now(ctx context.Context) Where {
	r.mu.Lock()
	w, first, old := r.place, r.placed.IsZero(), time.Since(r.placed) > placeHolds && !r.placing
	r.placing = r.placing || !first && old
	r.mu.Unlock()
	switch {
	case first:
		return r.findPlace(ctx)
	case old:
		go func() {
			r.findPlace(context.Background())
			r.mu.Lock()
			r.placing = false
			r.mu.Unlock()
		}()
	}
	return w
}

// off says why no round may run here, "" when they may. An agent in a container must not get out of
// it by the code that it pushes. One that runs as the person themself has all that a round has, so
// there a round goes on with fewer walls, and the page says so. A box has walls of its own.
func (r *Rounds) off(w Where) string {
	if w.Place == Beside && apart.Only() {
		says := "No check runs: " + ErrNotBeside.Error() + ", and it gets none, because " + w.why + "."
		if r.Site.Kind == OnComputer {
			says += " The checks need " + r.Site.by().Name + " and the image of the agents, also where something else starts your agents. When both are there, they begin by themselves."
		}
		return says
	}
	if w.Place == Beside && r.wayOut() {
		return capital(ErrNoWalls.Error()) + ". Your agents have containers of their own, so no round runs here."
	}
	return ""
}

// wayOut: beside Agenity a round would be a way out of the container of the agent that pushed, or nobody runs there at all.
func (r *Rounds) wayOut() bool {
	walls := r.walls()
	return apart.Only() || r.Agents.Contained() && !(walls.Files && walls.Sockets)
}

// boxed remembers that a box has worked here, also for the next start of Agenity. What rounds beside
// Agenity have fetched is of no use then, and nobody removed it: it can be some GB for each project.
func (r *Rounds) boxed(at Site) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.kept.Boxed && at.ID == "" {
		r.kept.Boxed = true
		_ = r.keepLocked()
	}
	if r.beside > 0 {
		return
	}
	var old []string
	for _, name := range []string{"cache", "tools"} {
		found, _ := filepath.Glob(filepath.Join(r.Dir, "*", name))
		for _, dir := range found { // under another name at once: a round beside Agenity could begin again
			if to := filepath.Join(filepath.Dir(dir), atWork+name+"-"+rand.Text()[:8]); os.Rename(dir, to) == nil {
				old = append(old, to)
			}
		}
	}
	if len(old) > 0 {
		go sweep(old...)
	}
}

// ─── what a person sets ──────────────────────────────────────────

// The most and the least that a person can set.
const (
	leastBox, mostBox = 1 << 10, 256 << 10 // MB
	mostHosts         = 50
	mostBoxes         = 16
)

// Set takes the settings of the person. The error is a sentence.
func (r *Rounds) Set(s Settings) error {
	for _, one := range []struct {
		what string
		mib  int
	}{{"memory", s.MemoryMiB}, {"disk", s.DiskMiB}} {
		if one.mib != 0 && (one.mib < leastBox || one.mib > mostBox) {
			return fmt.Errorf("A box gets between %s and %s of %s.", places.GB(leastBox), places.GB(mostBox), one.what)
		}
	}
	r.mu.Lock()
	was, name := r.kept.Settings.At, r.kept.AtName
	most, cores := map[string]int{"memory": r.place.Most, "disk": r.place.MostDisk}, r.place.MostCores
	whose := map[string]string{OnComputer: "This computer has", InCluster: "The cluster gives a box at most", InBuilding: "The cluster gives a box at most"}[r.place.Kind]
	r.mu.Unlock()
	if s.At != was {
		whose, name = "", "" // what the other place has nobody has asked yet, and a box gets no more than that
		if s.At != "" {
			one, is := r.cluster(s.At)
			if !is {
				return errors.New("There is no such cluster (any more).")
			} else if one.Boxes == nil {
				return errors.New(one.away().words)
			}
			name = one.Name
		}
	}
	for what, mib := range map[string]int{"memory": s.MemoryMiB, "disk": s.DiskMiB} {
		if whose != "" && most[what] > 0 && mib > most[what] {
			return fmt.Errorf("%s %s of %s.", whose, places.GB(most[what]), what)
		}
	}
	if whose != "" && cores > 0 && s.Cores > cores {
		return fmt.Errorf("%s %s.", whose, processors(cores))
	}

	if s.AtOnce < 0 || s.AtOnce > mostBoxes {
		return fmt.Errorf("Between 1 and %d checks can run at once.", mostBoxes)
	}
	if s.Tries < 0 || s.Tries > mostTryBoxes {
		return fmt.Errorf("Between 1 and %d tries of your agents can run at once.", mostTryBoxes)
	}
	if s.Cores < 0 || s.Cores > mostCores {
		return fmt.Errorf("A box gets between 1 and %d processors.", mostCores)
	}
	var err error
	if s.Hosts, err = asHosts(s.Hosts, r.kits("").Hosts()); err != nil {
		return err
	}
	of := map[string][]string{}
	for repo, typed := range s.HostsOf {
		hosts, err := asHosts(typed, slices.Concat(r.kits(repo).Hosts(), s.Hosts))
		if err != nil {
			return err
		}
		if len(hosts) > 0 {
			of[repo] = hosts
		}
	}
	s.HostsOf = of
	r.mu.Lock()
	defer r.mu.Unlock()
	before, called := r.kept.Settings, r.kept.AtName
	s.Minutes = before.Minutes                                      // see OldTime
	r.kept.Settings, r.kept.AtName, r.placed = s, name, time.Time{} // the sizes are part of where
	if err := r.keepLocked(); err != nil {
		r.kept.Settings, r.kept.AtName = before, called
		return errors.New("The settings could not be written to the disk.")
	}
	if s.At != before.At {
		r.movedLocked()
	}
	r.raisedLocked(map[string]int{limitMemory: s.MemoryMiB, limitDisk: s.DiskMiB})
	r.wake()
	return nil
}

// lasts is how long one round may take.
func (r *Rounds) lasts() time.Duration { return cmp.Or(r.Limit, r.Limits.Long("", limits.CheckTime)) }

// LimitsChanged is told when a person has changed a limit. What took too long before goes once more when it may take longer now.
func (r *Rounds) LimitsChanged() {
	r.mu.Lock()
	r.placed = time.Time{} // how long one may take is part of where
	r.raisedLocked(map[string]int{limitTime: int(r.lasts() / time.Second)})
	r.mu.Unlock()
	r.wake()
}

// OldTime gives how many minutes a person had set for a round before that was a limit (docs/adr/0080), 0 for none. Once takes has it, it is
// forgotten here.
func (r *Rounds) OldTime(takes func(minutes int) error) error {
	r.mu.Lock()
	minutes := r.kept.Settings.Minutes
	r.mu.Unlock()
	if minutes == 0 {
		return nil
	}
	if err := takes(minutes); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.kept.Settings.Minutes = 0
	return r.keepLocked()
}

// movedLocked: the person has chosen another place. What waits for the old one begins in the new one, and
// what nobody could run is tried there at once. What has its box already ends where it is.
func (r *Rounds) movedLocked() {
	now := time.Now()
	r.full = waitsFor{}
	for _, one := range r.kept.Rounds {
		switch {
		case one.State == Broke && one.Next != nil:
			one.Next = &now
		case one.State == Waits:
			delete(r.waits, one.ID)
			delete(r.why, one.ID)
			one.Lacks, one.Heard = nil, false
		case r.heldLocked(one):
			r.running[one.ID](errMoved)
		}
	}
}

// asHosts are the hosts that a person typed, once each, without those that a box reaches anyway.
func asHosts(typed, anyway []string) (hosts []string, err error) {
	for _, one := range typed {
		host, err := asHost(one)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(hosts, host) && !slices.Contains(anyway, host) {
			hosts = append(hosts, host)
		}
	}
	if len(hosts) > mostHosts {
		return nil, fmt.Errorf("A box reaches at most %d hosts besides the usual ones.", mostHosts)
	}
	return hosts, nil
}

// raisedLocked runs what a limit has ended once more, where there is more of it now and nobody has
// pushed since.
func (r *Rounds) raisedLocked(now map[string]int) {
	for _, one := range slices.Clone(r.kept.Rounds) {
		if one.over() && one.Most > 0 && now[one.Limit] > one.Most && r.onceMoreLocked(one) == nil {
			fmt.Fprintf(os.Stderr, "delivery: %s is checked again, with more %s\n", short(one.Commit), one.Limit)
		}
	}
}

// ErrNoRound: there is none with that ID.
var ErrNoRound = errors.New("There is no such check.")

// Again puts a round that is over into the queue once more, for the same commit. The person wants it, so it goes on.
func (r *Rounds) Again(id string) error {
	r.mu.Lock()
	at := slices.IndexFunc(r.kept.Rounds, func(one *Round) bool { return one.ID == id })
	if at < 0 {
		r.mu.Unlock()
		return ErrNoRound
	}
	one := r.kept.Rounds[at]
	repo, of, stands := one.Repo, one.of(), r.standsLocked(one) != nil
	err := r.onceMoreLocked(one)
	r.mu.Unlock()
	if err == nil && stands {
		return r.GoesOn(context.Background(), repo, of, thePerson, true, "It is checked once more.", "")
	}
	return err
}

func (r *Rounds) onceMoreLocked(old *Round) error {
	for _, one := range r.kept.Rounds[slices.Index(r.kept.Rounds, old)+1:] {
		if one.Repo == old.Repo && one.Branch == old.Branch {
			return errors.New("There is a newer check of this branch.")
		}
	}
	switch {
	case !old.over():
		return errors.New("This check is not over yet.")
	case r.projectLocked(old.Repo).Heads[old.Branch] != old.Commit:
		return errors.New("The branch has another commit by now, or is gone.")
	}
	r.askLocked(&Round{Repo: old.Repo, Branch: old.Branch, From: old.From, Commit: old.Commit, Agent: old.Agent, AgentID: old.AgentID, ForStep: old.ForStep, Tickets: slices.Clone(old.Tickets)})
	return nil
}

// ─── for the page and for the tools ──────────────────────────────

// Shown is all that a person sees.
type Shown struct {
	Rounds []Round `json:"rounds"` // the newest first
	// Where is where the rounds run now, and why there.
	Where Where `json:"where"`
	// Own is what Agenity itself proposes: the Kind of its Site, "" when that is beside it. Clusters are
	// those that a person can choose instead.
	Own      string    `json:"own,omitempty"`
	Clusters []Offered `json:"clusters,omitempty"`
	// Settings are those that the person has made, and Usual are the hosts that each box reaches.
	Settings Settings `json:"settings"`
	Usual    []string `json:"usual_hosts,omitempty"`
	// Open names what the code of a round can reach on this computer, nil for nothing.
	Open []string `json:"open,omitempty"`
	// Off says why no round runs.
	Off string `json:"off,omitempty"`
	// Mute says why no result stands at the Git server, by the address of the repository.
	Mute map[string]string `json:"mute,omitempty"`
	// Tries are what the agents of it try now, and what they tried last, the newest first.
	Tries []Try `json:"tries,omitempty"`
}

// Offered is a cluster that a person can choose. Away says why no check begins there now.
type Offered struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Away string `json:"away,omitempty"`
}

// offered are those that have called once, and the chosen one also when it is not there any more.
func (r *Rounds) offered() (all []Offered) {
	at, why := r.chosen()
	if r.Clusters != nil {
		for _, one := range r.Clusters() {
			if one.Boxes != nil || one.ID == at.ID {
				all = append(all, Offered{ID: one.ID, Name: one.Name, Away: one.away().words})
			}
		}
	}
	if at.ID != "" && !slices.ContainsFunc(all, func(one Offered) bool { return one.ID == at.ID }) {
		all = append(all, Offered{ID: at.ID, Name: at.Name, Away: why.words})
	}
	return all
}

// Show is what a person sees of a repository, or of all when it is "".
func (r *Rounds) Show(repo string) Shown {
	where, offered := r.now(context.Background()), r.offered()
	r.mu.Lock()
	defer r.mu.Unlock()
	s := Shown{Rounds: []Round{}, Where: where, Own: r.Site.Kind, Clusters: offered, Settings: r.kept.Settings, Open: where.open, Off: cmp.Or(r.off(where), r.unset(repo)), Mute: map[string]string{}}
	if where.Place == InBox {
		s.Usual = r.kits(repo).Hosts()
	}
	before := r.waitingLocked(where)
	for _, one := range slices.Backward(r.kept.Rounds) {
		if repo == "" || one.Repo == repo {
			it := *one
			it.Waiting, it.Took = before[one.ID], slices.Clone(one.Took)
			s.Rounds = append(s.Rounds, it)
		}
	}
	for at, p := range r.kept.Projects {
		if p.Mute != "" && (repo == "" || at == repo) {
			s.Mute[at] = p.Mute
		}
	}
	s.Tries = r.triesOfLocked(repo)
	return s
}

// waitingLocked says for each round that waits what it waits for, and for how long. The rounds of a
// project take about as long as its last ones did.
func (r *Rounds) waitingLocked(where Where) map[string]*Waiting {
	all := map[string]*Waiting{}
	var lanes []float64 // the seconds until each place is free, 0 for one that is
	known := true
	add := func(repo string, gone time.Duration) {
		usual := r.usualLocked(repo)
		known = known && usual > 0
		lanes = append(lanes, max(usual-gone, 0).Seconds())
	}
	for _, one := range r.kept.Rounds {
		if one.State == Runs && one.Began != nil {
			if why := r.why[one.ID]; why.words != "" { // it has its turn, and waits for its box: nobody knows how long
				all[one.ID] = &Waiting{Why: why.words, Help: why.help}
				known = false
			}
			add(one.Repo, time.Since(*one.Began))
		}
	}
	for len(lanes) < max(where.AtOnce, 1) {
		lanes = append(lanes, 0)
	}
	before := 0
	for _, one := range r.kept.Rounds {
		if one.State != Waits {
			continue
		}
		why := r.reasonLocked(one)
		if r.standsLocked(one) != nil { // it is in nobody's way
			all[one.ID] = &Waiting{Why: why.words}
			continue
		}
		w := &Waiting{Before: before, Why: why.words, Help: why.help}
		all[one.ID] = w
		before++
		slices.Sort(lanes)
		soon := lanes[0]
		if own := time.Until(r.waits[one.ID]).Seconds(); own > soon {
			soon = own
		}
		// A place that is free, and still it waits: for memory or the disk, and nobody knows how long.
		if known && soon > 0 {
			seconds := int(soon + 0.5)
			w.Soon = &seconds
		}
		usual := r.usualLocked(one.Repo)
		known = known && usual > 0
		lanes[0] = soon + usual.Seconds()
	}
	return all
}

// usualLocked is how long a round of a project takes: the middle one of its last five, 0 when there
// was none.
func (r *Rounds) usualLocked(repo string) time.Duration {
	var last []time.Duration
	for _, one := range slices.Backward(r.kept.Rounds) {
		if one.Repo == repo && (one.State == Green || one.State == Red) && one.Began != nil && one.Over != nil {
			if last = append(last, one.Over.Sub(*one.Began)); len(last) == 5 {
				break
			}
		}
	}
	if len(last) == 0 {
		return 0
	}
	slices.Sort(last)
	return max(last[len(last)/2], time.Second)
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
	if r.unset(repo) != "" {
		return ""
	}
	off := r.off(r.now(ctx))
	if off == "" {
		r.look(ctx, repo)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.projectLocked(repo)
	if off != "" && (p.Stands || p.Line > 0) { // it has checks, and none of them can run
		return fmt.Sprintf("Ticket #%d is not done: what is pushed cannot be checked here now, so nobody knows whether it works. %s Your lead and the person can see that. Until then only the person can close it.", ticket, off)
	} else if off != "" {
		return ""
	}
	newest, good := r.newestLocked(repo, ticket)
	for _, one := range newest {
		branch := one.Branch
		about := fmt.Sprintf("Ticket #%d is not done: the round of %s (%s)", ticket, one.Branch, short(one.Commit))
		switch is, stands := r.haltedLocked(repo, one.of()); {
		case stands && is.Person:
			return fmt.Sprintf("Ticket #%d is not done: %d rounds in a row were red, and the person decides how it goes on. End your turn and do not wait.", ticket, is.Reds)
		case stands && is.Aside:
			return fmt.Sprintf("Ticket #%d is not done: %d rounds in a row were red, so it was put aside. Cut it smaller, or go on with other work.", ticket, is.Reds)
		case stands:
			return fmt.Sprintf("Ticket #%d is not done: %d rounds in a row were red, and the lead of %s decides how it goes on: agenity.write_ticket with go_on, or with another agent, or cut smaller.", ticket, is.Reds, is.Agent)
		case (one.State == Waits || r.heldLocked(one)) && one.Lacks != nil:
			return about + " waits since " + one.Lacks.Format("15:04") + " and cannot begin: " + r.reasonLocked(one).words + " Agenity tells " + one.Agent + " what came out, so end your turn and do not wait."
		case !one.over():
			return about + " is not over. Agenity tells " + one.Agent + " when it is, so end your turn and do not wait."
		case one.State == Red && p.Heads[branch] != "" && one.Step == stepTests && one.Ask != nil && one.Ask.No == "":
			return about + " is red at " + one.Step + ": " + one.First + ". " + capital(one.Ask.of()) + " was asked for a yes, and Agenity tells " + one.Agent + " the answer, so end your turn and do not wait."
		case one.State == Red && p.Heads[branch] != "" && one.Step == stepTests:
			return about + " is red at " + one.Step + ": " + one.First + ". Put it back and push, or say why with agenity.change_checks."
		case one.State == Red && p.Heads[branch] != "":
			return about + " is red at " + one.Step + ": " + cmp.Or(one.First, one.Words) + ". Repair it and push."
		case one.State == Red && one.Asked.After(good):
			return about + fmt.Sprintf(" was red, and that branch is gone. Push what repairs it, with #%d in the message of the commit.", ticket)
		case one.State == Broke && p.Heads[branch] == one.Commit && one.Next != nil:
			return about + " could not be run, so nobody knows whether it works: " + one.Words + " Agenity tries it again by itself and tells " + one.Agent +
				" what came out, so end your turn and do not wait. Until then only the person can close it."
		case one.State == Broke && one.Asked.After(good):
			return about + fmt.Sprintf(" could not be run, so nobody knows whether it works: %s The next push with #%d in the message of a commit is checked. Until then only the person can close it.", strings.TrimSpace(one.Words+" "+one.Help), ticket)
		}
	}
	if branch, is := r.holdsUpLocked(repo, ticket); is != nil {
		return is.notDone(ticket, branch, r.Readers.Lead(is.Agent))
	}
	if ticket == p.Line && !p.Stands {
		return fmt.Sprintf("Ticket #%d is not done: this project has had no green round. Push %s with its check, and Agenity tells you what came out.", ticket, r.kits(repo).CommandsFile())
	}
	return ""
}

// newestLocked are the newest rounds of the branches, those that are about a ticket. good is when its last green one was
// asked for. The caller holds mu.
func (r *Rounds) newestLocked(repo string, ticket int) (all []*Round, good time.Time) {
	newest := map[string]*Round{} // of each branch
	for _, one := range r.kept.Rounds {
		if one.Repo != repo || one.State == Ended || one.ForTest > 0 {
			continue
		}
		if newest[one.Branch] = one; one.State == Green && slices.Contains(one.Tickets, ticket) {
			good = one.Asked
		}
	}
	for _, branch := range slices.Sorted(maps.Keys(newest)) {
		if one := newest[branch]; slices.Contains(one.Tickets, ticket) {
			all = append(all, one)
		}
	}
	return all, good
}

// Checking says whether the checks of a ticket are red, or still come to an end by themselves. Then it is with the agent that
// pushed, and nobody has to look yet whether the ticket works. One that could not be run, or cannot begin, holds nobody up.
func (r *Rounds) Checking(ctx context.Context, repo string, ticket int) bool {
	if r.unset(repo) != "" {
		return false
	}
	if r.off(r.now(ctx)) == "" {
		r.look(ctx, repo) // somebody can have pushed a moment ago
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	newest, good := r.newestLocked(repo, ticket)
	return slices.ContainsFunc(newest, func(one *Round) bool {
		if !one.over() {
			return one.Lacks == nil
		}
		return one.State == Red && (r.projectLocked(repo).Heads[one.Branch] != "" || one.Asked.After(good))
	})
}

func short(commit string) string { return commit[:min(8, len(commit))] }

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
