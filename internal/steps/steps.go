package steps

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
)

// Run is one time that somebody has asked for a step.
type Run struct {
	ID     string            `json:"id"`
	Repo   string            `json:"repo"`
	Step   string            `json:"step"`
	Sum    string            `json:"sum"` // of the step that was asked for
	Does   string            `json:"does"`
	Place  string            `json:"place"`
	Values map[string]string `json:"values,omitempty"`
	Commit string            `json:"commit,omitempty"` // of main, where the step is about one
	Undoes string            `json:"undoes,omitempty"`

	Agent   string `json:"agent,omitempty"` // who asked, "" for a person
	AgentID string `json:"agent_id,omitempty"`
	Ticket  int    `json:"ticket,omitempty"`
	Why     string `json:"why,omitempty"`      // in the words of the agent
	Person  string `json:"person"`             // who says yes
	Asks    string `json:"question,omitempty"` // the ID of the question before them

	State State   `json:"state"`
	Asked Moment  `json:"asked"`
	Yes   *Yes    `json:"yes,omitempty"`
	Began *Moment `json:"began,omitempty"` // when its program got the key. Nothing has happened outside before that
	Turn  int     `json:"turn,omitempty"`  // it was the so-and-so-many-th that began
	Over  *Moment `json:"over,omitempty"`

	Code  *int     `json:"code,omitempty"`
	Limit string   `json:"limit,omitempty"` // that ended it
	Words string   `json:"words,omitempty"` // one sentence: how it ended, or what it waits for
	Hosts []string `json:"hosts,omitempty"` // that it wanted and does not reach
	Last  []string `json:"last,omitempty"`  // lines of what it printed
	Shown bool     `json:"shown,omitempty"` // whoever asked knows how it ended

	next Moment // it is not tried before
}

// State is where a run is.
type State string

const (
	Asked   State = "asked"   // a person
	Waits   State = "waits"   // for its place, with a yes
	Makes   State = "makes"   // the files of the work, without a key
	Runs    State = "runs"    //
	Done    State = "done"    //
	Failed  State = "failed"  // the program said so, or it could not begin
	Stopped State = "stopped" // by its time or by a person
	Unknown State = "unknown" // it had the key, and nobody saw its end
	Refused State = "refused" // by the person
	Past    State = "past"    // nobody has to answer it any more
)

// Open says whether something still happens with it.
func (s State) Open() bool { return s == Asked || s == Waits || s == Makes || s == Runs }

// Yes is who has allowed a run. Itself: by a yes from before, see Standing.
type Yes struct {
	Person string `json:"person"`
	At     Moment `json:"at"`
	Itself bool   `json:"itself,omitempty"`
	Step   bool   `json:"step,omitempty"`   // it was to the step, and nobody is asked before a run: see asks
	Behind string `json:"behind,omitempty"` // the last run at its place that was over by then
}

// ─── the others ──────────────────────────────────────────────────

// Boxes runs a step where no agent is.
type Boxes interface {
	// Off says why no step can run at that place now, "" when it can.
	Off(ctx context.Context, at string) string
	// Do runs a job to its end. The error is a Later when nothing has begun and it can work after a while, and
	// ErrLost when the program had begun and nobody saw its end.
	Do(ctx context.Context, job Job, log io.Writer) (Ended, error)
}

// Job is a step for Boxes.
type Job struct {
	ID, At, Repo, Commit string
	Work                 *Work
	Program              string
	Set                  []string // variables, as NAME=value
	Tools, Hosts         []string
	Limit                time.Duration
	// Begins is asked when the box stands and has all but the keys. Where it gives an error the program does not run.
	Begins func(context.Context) (Secret, error)
}

// Secret is what the program alone gets, and where to all goes that it prints.
type Secret struct {
	Vars, Files map[string][]byte // by the name of the variable
	Out         io.Writer
}

// Ended is how the program ended, as our own program in the box says it.
type Ended struct {
	Code  int
	Limit string // in words: what ended it
	Hosts []string
}

// Later is why a job has not begun, where that ends by itself.
type Later struct{ Words string }

func (l Later) Error() string { return l.Words }

// ErrLost: the box went away in the middle of the program.
var ErrLost = errors.New("the box ended in the middle of it")

// Head is how the main branch of a project stands.
type Head struct {
	Commit string
	Green  bool
	Words  string // why it is not green
}

// Options are what an installation gives.
type Options struct {
	Dir   string
	Boxes Boxes
	Key   func(ctx context.Context, repo string, from Source) ([]byte, error)
	Main  func(ctx context.Context, repo, agent string) (Head, error) // agent hears of checks that begin for it
	Off   func() string                                               // why no step may run in this installation, "" when they may
	// Alone keeps every agent away that could read a key, from before it is read until the box is gone. The error says why it
	// cannot. nil: no agent ever could.
	Alone  func() (over func(), err error)
	People People // nil: whoever has accepted a step is who they were
	World  World
	Now    func() Moment                          // nil for the clock of this computer
	Limits limits.Reads                           // those of the work, by the repository
	MayAsk func(repo string, when limits.ID) bool // whether something waits for the person there (docs/adr/0098). nil: nothing does
	// Tools are the programs that connectors bring for the steps of a project. nil: there are none.
	Tools func(repo string) []Tool
}

// People says whose something is. The first person of an installation is "": that is a place, and another human can come
// into it. So whose a step is stands there, and goes with the human who has accepted it.
type People interface {
	// Accepts notes that a step is theirs from now on, and Drops that it is nobody's.
	Accepts(step, person string) error
	Drops(step string)
	// Answers is who says yes to a step now: whoever has accepted it, and the first person once they were taken out. known is
	// false when nobody has noted whose it is. Then nobody answers until somebody has accepted it once more.
	Answers(step string) (person string, known bool)
	// WhoIs is who somebody is now who was called so at that time.
	WhoIs(person string, at time.Time) string
}

// World is where a run is asked about and heard of. None of it is called while something here is locked.
type World interface {
	Asks(r Run, step Step, before []Run) (question string, err error)
	Ends(question, why string)  // nobody has to answer it any more
	Waits(question string) bool // it stands before the person
	Hears(r Run)                // its state is another one
	Offers(step Step)           // an agent proposes it
	Settled(repo, name string)  // nobody has to read a proposal any more
}

// Steps are those of an installation.
type Steps struct {
	Options
	mu      sync.Mutex
	kept    kept
	running map[string]context.CancelCauseFunc
	lost    []Run           // Agenity ended in the middle of them, and Run tells the others so
	silent  map[string]bool // runs whose question was gone at the last look
	work    chan struct{}
}

type kept struct {
	Next      int    `json:"next"`
	Turns     int    `json:"turns,omitempty"` // runs that have begun
	Steps     []Step `json:"steps"`
	Proposals []Step `json:"proposals,omitempty"`
	Runs      []*Run `json:"runs,omitempty"` // the oldest first
}

const (
	mostRuns = 1000

	mostPrinted = 2 << 20
	mostInVain  = 3         // so often the very same step can end badly within a day, and then something has to change first
	yesHolds    = time.Hour // until it begins
	aDay        = 24 * time.Hour

	again = 20 * time.Second // after which a box is tried again
)

var (
	errStopped = errors.New("a person stopped it")
	errChanged = errors.New("the step has changed since the yes")
)

// Open reads what is there. What had the key when Agenity ended is unknown from then on, and never begins again.
func Open(o Options) (*Steps, error) {
	if o.Now == nil {
		o.Now = here
	}
	s := &Steps{Options: o, running: map[string]context.CancelCauseFunc{}, silent: map[string]bool{}, work: make(chan struct{}, 1)}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return nil, err
	}
	text, err := os.ReadFile(s.file())
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	} else if err == nil {
		err = json.Unmarshal(text, &s.kept)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.file(), err)
	}
	now := s.Now()
	for _, r := range s.kept.Runs {
		switch r.State {
		case Makes: // it had no key yet
			r.State = Waits
		case Asked:
			if r.Asks == "" {
				r.State, r.Over, r.Words = Past, &now, "Agenity ended before it could ask. Ask again."
				s.lost = append(s.lost, *r)
			}
		case Runs:
			r.State, r.Over = Unknown, &now
			r.Words = "Agenity ended in the middle of it, so nobody knows how it ended. It does not begin again by itself. Look at " + r.Place + " first."
			r.Last = s.lastOf(r.ID)
			s.lost = append(s.lost, *r)
		}
	}
	return s, s.saveLocked()
}

func (s *Steps) file() string { return filepath.Join(s.Dir, "steps.json") }

var anID = regexp.MustCompile(`^s-[0-9]{1,9}$`)

// LogFile is where what a run printed lies, without the keys. It can be missing.
func (s *Steps) LogFile(id string) string {
	if !anID.MatchString(id) {
		return ""
	}
	return filepath.Join(s.Dir, id+".log")
}

// saveLocked writes all of it to the disk, and it is there when this returns: that a program got a key has to be known
// also when the computer loses its power a moment later.
func (s *Steps) saveLocked() error {
	for len(s.kept.Runs) > mostRuns && !s.kept.Runs[0].State.Open() {
		_ = os.Remove(s.LogFile(s.kept.Runs[0].ID))
		s.kept.Runs = slices.Delete(s.kept.Runs, 0, 1)
	}
	text, err := json.Marshal(s.kept)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(s.file()+".tmp", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(text)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err = os.Rename(s.file()+".tmp", s.file()); err != nil {
		return err
	}
	if dir, err := os.Open(s.Dir); err == nil { // the name too
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}

// ─── what a person makes ─────────────────────────────────────────

// id is the name of a step among those of all projects.
func (s Step) id() string { return s.Repo + " " + s.Name }

func (s *Steps) atLocked(repo, name string) int {
	return slices.IndexFunc(s.kept.Steps, func(one Step) bool { return one.Repo == repo && one.Name == name })
}

// One is a step that somebody has accepted.
func (s *Steps) One(repo, name string) (Step, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.atLocked(repo, name); i >= 0 {
		return s.kept.Steps[i], true
	}
	return Step{}, false
}

// Accept keeps a step as this person has read it. When it is another one than before, no yes for the old one counts.
func (s *Steps) Accept(step Step, person string) (Step, error) {
	step = step.filled()
	step.Minutes, step.Place = cmp.Or(step.Minutes, 10), cmp.Or(strings.TrimSpace(step.Place), step.Name+" of "+step.Repo)
	if err := cmp.Or(step.Check(), s.pins(&step)); err != nil {
		return Step{}, err
	}
	sum := step.Sum()
	step.Proposed, step.Standing, step.Accepted, step.Starts, step.Each = nil, nil, &Accepted{person, s.Now()}, ByRules, false
	s.mu.Lock()
	i := s.atLocked(step.Repo, step.Name)
	was, known := "", false
	if i >= 0 {
		was, known = s.answers(s.kept.Steps[i])
	}
	if s.People != nil { // before it is here: else it could be nobody's
		if err := s.People.Accepts(step.id(), person); err != nil {
			s.mu.Unlock()
			return Step{}, fmt.Errorf("whose it is could not be written down: %w", err)
		}
	}
	before := slices.Clone(s.kept.Steps)
	if i < 0 {
		s.kept.Steps = append(s.kept.Steps, step)
	} else {
		old := s.kept.Steps[i]
		if step.Starts, step.Each = old.Starts, old.Each; old.Sum() == sum && known && was == person {
			step.Standing = old.Standing
		}
		s.kept.Steps[i] = step
	}
	s.kept.Proposals = slices.DeleteFunc(s.kept.Proposals, func(p Step) bool { return p.Repo == step.Repo && p.Name == step.Name })
	gone := s.pastLocked(step.Repo, step.Name, "The step was changed after this was asked, so no yes counts for it. Ask again.", func(r *Run) bool { return r.Sum != sum || s.whoIs(r.Person, r.Asked) != person })
	err := s.saveLocked()
	if err != nil && s.People != nil { // the old one counts, and it stays with whom it was
		s.kept.Steps = before
		if s.People.Drops(step.id()); known {
			err = errors.Join(err, s.People.Accepts(step.id(), was))
		}
	}
	s.mu.Unlock()
	s.tell(gone)
	if err == nil {
		s.World.Settled(step.Repo, step.Name)
	}
	return step, err
}

// pastLocked ends what is open of a step and has not begun.
func (s *Steps) pastLocked(repo, name, why string, is func(*Run) bool) (gone []Run) {
	now := s.Now()
	for _, r := range s.kept.Runs {
		if r.Repo == repo && r.Step == name && (r.State == Asked || r.State == Waits) && is(r) {
			r.State, r.Over, r.Words = Past, &now, why
			gone = append(gone, *r)
		}
	}
	return gone
}

// tell lets the others hear of runs, and takes their questions away.
func (s *Steps) tell(all []Run) {
	for _, r := range all {
		if r.Asks != "" && r.State != Asked {
			s.World.Ends(r.Asks, r.Words)
		}
		s.World.Hears(r)
	}
}

// Drop takes a step away, or with proposal only what an agent has proposed under its name.
func (s *Steps) Drop(repo, name string, proposal bool) error {
	is := func(one Step) bool { return one.Repo == repo && one.Name == name }
	s.mu.Lock()
	var gone []Run
	if s.kept.Proposals = slices.DeleteFunc(s.kept.Proposals, is); !proposal {
		s.kept.Steps = slices.DeleteFunc(s.kept.Steps, is)
		gone = s.pastLocked(repo, name, "The step was taken away.", func(*Run) bool { return true })
	}
	err := s.saveLocked()
	if err == nil && !proposal && s.People != nil {
		s.People.Drops(Step{Repo: repo, Name: name}.id())
	}
	s.mu.Unlock()
	s.tell(gone)
	if err == nil {
		s.World.Settled(repo, name)
	}
	return err
}

// Allow says whether agents may ask for a step at all. When they may, each run is asked from then on, whatever ran by itself before.
func (s *Steps) Allow(repo, name string, never bool) error {
	return s.changes(repo, name, func(step *Step) (why string, ends func(*Run) bool, no error) {
		if step.Never, step.Each, step.Standing = never, !never, nil; never {
			return "Agents may not ask for this step any more.", byAnAgent, nil
		}
		return "This step does not run by itself any more. Ask again, and a person says yes.", func(r *Run) bool { return r.Yes != nil && (r.Yes.Itself || r.Yes.Step) }, nil
	})
}

func byAnAgent(r *Run) bool { return r.Agent != "" }

// Starts says which agents may ask for a step: ByRules, ByLead, ByEvery or ByPerson. What agents have asked for and has not begun ends
// where fewer of them may: who asked then may be one that may not any more.
func (s *Steps) Starts(repo, name, who string) error {
	switch who {
	case ByPerson:
		return s.Allow(repo, name, true)
	case ByRules, ByLead, ByEvery:
	default:
		return fmt.Errorf("nobody knows who %.40q is", who)
	}
	return s.changes(repo, name, func(step *Step) (why string, ends func(*Run) bool, no error) {
		fewer := who != step.Starts && who != ByEvery
		step.Never, step.Starts = false, who
		return "A person has changed who may ask for this step. If that is still you, ask again.", func(r *Run) bool { return fewer && byAnAgent(r) }, nil
	})
}

// Stands is a yes from now on that no run has asked for: for the step as the person has read it, for these choices, and within limits.
func (s *Steps) Stands(repo, name, sum, person string, choices map[string]string, from Limits) error {
	if err := from.check(); err != nil {
		return err
	}
	return s.changes(repo, name, func(step *Step) (string, func(*Run) bool, error) {
		who, known := s.answers(*step)
		switch {
		case step.Never:
			return "", nil, errors.New("no agent asks for this step, so there is nobody who could run it without asking you")
		case !known || who != person:
			return "", nil, errors.New("only the person who has accepted this step says yes to it")
		case step.Sum() != sum:
			return "", nil, errChanged
		}
		for _, v := range step.Values {
			if is := choices[v.Name]; (v.Kind == Number || v.Kind == List && len(v.Of) > 1) && !v.has(is) {
				return "", nil, fmt.Errorf("say for which %s your yes counts: %s", cmp.Or(v.About, v.Name), v.Offers())
			}
		}
		step.Each = false
		step.stands(Run{Sum: sum, Values: choices}, person, s.Now(), from)
		return "", func(*Run) bool { return false }, nil
	})
}

// changes does something with a step, and ends with these words what was asked for and does not count any more. When no is not nil
// nothing has changed.
func (s *Steps) changes(repo, name string, how func(*Step) (why string, ends func(*Run) bool, no error)) error {
	s.mu.Lock()
	i := s.atLocked(repo, name)
	if i < 0 {
		s.mu.Unlock()
		return errors.New("this step is not there any more")
	}
	why, ends, no := how(&s.kept.Steps[i])
	if no != nil {
		s.mu.Unlock()
		return no
	}
	gone := s.pastLocked(repo, name, why, ends)
	err := s.saveLocked()
	s.mu.Unlock()
	s.tell(gone)
	return err
}

// Propose keeps what an agent offers. It runs nothing before a person has accepted it.
func (s *Steps) Propose(step Step, agent, why string) error {
	step.Minutes, step.Place = cmp.Or(step.Minutes, 10), cmp.Or(strings.TrimSpace(step.Place), step.Name+" of "+step.Repo)
	step.Accepted, step.Standing, step.Never, step.Starts, step.Each = nil, nil, false, ByRules, false
	step.Proposed = &Proposed{Agent: agent, Why: plain(why, 500), At: s.Now()}
	try := step
	try.Keys = slices.Clone(step.Keys) // where they come from a person says
	for i := range try.Keys {
		try.Keys[i].From = Source{Kind: FromGit}
		step.Keys[i].From = Source{}
	}
	if err := cmp.Or(try.Check(), s.pins(&try), s.equipped(try)); err != nil {
		return err
	}
	step.ToolSums = nil // those count with which a person accepts it
	if err := s.keeps(step); err != nil {
		return err
	}
	s.World.Offers(step)
	return nil
}

func (s *Steps) keeps(step Step) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.kept.Proposals = slices.DeleteFunc(s.kept.Proposals, func(p Step) bool { return p.Repo == step.Repo && p.Name == step.Name })
	n := 0
	for _, p := range s.kept.Proposals {
		if p.Repo == step.Repo {
			n++
		}
	}
	if n >= s.Limits.Of(step.Repo, limits.StepsProposed) {
		return fmt.Errorf("%d proposals wait for the person already. No other one is taken before they have looked at them", n)
	}
	s.kept.Proposals = append(s.kept.Proposals, step)
	return s.saveLocked()
}

// asks says whether somebody is asked before a run of this step that an agent wants. Who has accepted it and given it its key has said yes to it,
// so nobody is, unless they have switched that on, for everything or for this step, or have said from now on within limits: what is over those they
// are asked.
func (s *Steps) asks(step Step) bool {
	return step.Each || slices.ContainsFunc(step.Standing, func(st Standing) bool { return s.stands(step, st) }) || s.MayAsk != nil && s.MayAsk(step.Repo, limits.StepsAsk)
}

// ─── what an agent asks for ──────────────────────────────────────

// Wish is what somebody asks for.
type Wish struct {
	Repo, Step     string
	Values         map[string]string
	Agent, AgentID string // "" when a person asks
	Person         string // who asks then
	Ticket         int
	Why            string
}

// Ask takes a wish. What comes back runs, waits for its place, or waits for the person: its state says it. The same
// wish is there once as long as it is open.
func (s *Steps) Ask(ctx context.Context, w Wish) (Run, error) {
	step, is := s.One(w.Repo, w.Step)
	who, known := s.WhoAnswers(w.Repo, w.Step)
	switch {
	case !is:
		return Run{}, fmt.Errorf("this project has no step %.60q. %s", w.Step, s.names(w.Repo))
	case w.Agent != "" && step.Never:
		return Run{}, fmt.Errorf("no agent may ask for the step %s: the person runs it themselves", step.Name)
	case !known:
		return Run{}, fmt.Errorf("nobody answers for the step %s now, because this installation has another first person than when it was accepted. A person has to read it and accept it once more", step.Name)
	case w.Agent == "" && w.Person != who:
		return Run{}, errors.New("only the person who has accepted this step can run it")
	}
	if off := s.off(ctx, step.At); off != "" {
		return Run{}, errors.New(off)
	} else if err := s.equipped(step); err != nil {
		return Run{}, err
	}
	values, err := step.takes(w.Values)
	if err != nil {
		return Run{}, err
	}
	r := Run{Repo: w.Repo, Step: step.Name, Sum: step.Sum(), Does: step.Does, Place: step.Place, Values: values, Undoes: step.Undoes, Person: who,
		Agent: w.Agent, AgentID: w.AgentID, Ticket: w.Ticket, Why: plain(w.Why, 500), State: Asked, Asked: s.Now()}
	if step.needsMain() {
		head, err := s.Main(ctx, w.Repo, w.Agent)
		if err != nil {
			return Run{}, fmt.Errorf("nobody knows now how the main branch stands: %w", err)
		}
		if !head.Green {
			return Run{}, fmt.Errorf("the step %s takes the newest commit of the main branch, and only when its checks are green. %s", step.Name, head.Words)
		}
		if r.Commit = head.Commit; !aCommit.MatchString(r.Commit) {
			return Run{}, errors.New("nobody knows the newest commit of the main branch")
		}
		for _, v := range step.Values {
			if v.Kind == Commit {
				r.Values[v.Name] = r.Commit
			}
		}
	}

	s.mu.Lock()
	if i := s.atLocked(w.Repo, w.Step); i < 0 || s.kept.Steps[i].Sum() != r.Sum || s.kept.Steps[i].Never && w.Agent != "" {
		s.mu.Unlock()
		return Run{}, errors.New("the step was changed just now. Ask again")
	} else {
		step = s.kept.Steps[i]
	}
	var gone []Run
	defer func() { s.tell(gone) }()
	open := 0
	for _, o := range s.kept.Runs {
		if o.State == Asked && o.Asks != "" && o.Repo == r.Repo { // one that nobody can answer any more stands in nobody's way
			if why := s.agedLocked(*o, r.Asked); why != "" {
				o.State, o.Over, o.Words = Past, &r.Asked, why
				gone = append(gone, *o)
				continue
			}
		}
		if o.State.Open() && o.Repo == r.Repo && o.Step == r.Step && o.Sum == r.Sum && maps.Equal(o.Values, r.Values) && o.Commit == r.Commit {
			same := *o
			s.mu.Unlock()
			if w.Agent == "" && same.State == Asked {
				return s.Yes(same.ID, same.Sum, w.Person, nil)
			}
			return same, nil
		}
		if o.State == Asked && o.Repo == r.Repo {
			open++
		}
	}
	if w.Agent == "" {
		r.State, r.Yes = Waits, &Yes{Person: w.Person, At: r.Asked, Behind: s.lastOverLocked(r.Place)}
	} else if stands, did := s.byItselfLocked(step, r); did != nil {
		s.mu.Unlock()
		return *did, nil
	} else if stands != nil {
		r.State, r.Yes = Waits, &Yes{Person: stands.Person, At: r.Asked, Itself: true}
	} else if !s.asks(step) {
		if did := s.didLocked(r); did != nil {
			s.mu.Unlock()
			return *did, nil
		} else if n := s.inVainLocked(r); n >= mostInVain {
			s.mu.Unlock()
			return Run{}, fmt.Errorf("it has ended badly %d times today with just these values. Look for the reason and change something before you ask again", n)
		}
		r.State, r.Yes = Waits, &Yes{Person: who, At: r.Asked, Step: true, Behind: s.lastOverLocked(r.Place)}
	} else if open >= s.Limits.Of(r.Repo, limits.StepsAsked) {
		s.mu.Unlock()
		return Run{}, fmt.Errorf("%d steps of this project wait for a yes of the person already. Wait for one of them", open)
	}
	s.kept.Next++
	r.ID = fmt.Sprintf("s-%d", s.kept.Next)
	kept := r
	s.kept.Runs = append(s.kept.Runs, &kept)
	before := s.beforeLocked(r)
	err = s.saveLocked()
	s.mu.Unlock()
	if err != nil {
		return Run{}, s.takesOut(r.ID, fmt.Errorf("it could not be kept: %w", err))
	}
	if r.State == Asked {
		question, err := s.World.Asks(r, step, before)
		if err != nil {
			return Run{}, s.takesOut(r.ID, err)
		}
		s.mu.Lock()
		kept.Asks = question
		err = s.saveLocked()
		r = kept
		s.mu.Unlock()
		if err != nil {
			s.World.Ends(question, "It could not be kept.")
			return Run{}, s.takesOut(r.ID, fmt.Errorf("it could not be kept: %w", err))
		}
	}
	s.World.Hears(r)
	s.wake()
	return r, nil
}

// stands says whether a yes from now on counts: for the step as it is, and of whoever says yes to it now. It ends also when
// they are the first person from then on, or not any more.
func (s *Steps) stands(step Step, st Standing) bool {
	who, known := s.answers(step)
	return known && st.Sum == step.Sum() && st.Person == who && s.whoIs(st.Person, st.Since) == who
}

// answers is who says yes to a step. What only the installation gives, its first person alone can say yes to.
func (s *Steps) answers(step Step) (person string, known bool) {
	if s.People == nil {
		return step.Accepted.Person, true
	}
	person, known = s.People.Answers(step.id())
	if person != "" && slices.ContainsFunc(step.Keys, func(k Key) bool { return k.From.Kind != FromVault }) {
		return "", false
	}
	return person, known
}

// WhoAnswers is answers by the name of a step. known is false also when there is none.
func (s *Steps) WhoAnswers(repo, name string) (person string, known bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.atLocked(repo, name); i >= 0 {
		return s.answers(s.kept.Steps[i])
	}
	return "", false
}

func (s *Steps) whoIs(person string, at Moment) string {
	if s.People == nil {
		return person
	}
	return s.People.WhoIs(person, at.Wall)
}

// shown is a run for whoever looks at it: who has said yes to it is written there as they are called now.
func (s *Steps) shown(r Run) Run {
	r.Person = s.whoIs(r.Person, r.Asked)
	if r.Yes != nil {
		yes := *r.Yes
		yes.Person = s.whoIs(yes.Person, yes.At)
		r.Yes = &yes
	}
	return r
}

func (s *Steps) takesOut(id string, why error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.kept.Runs = slices.DeleteFunc(s.kept.Runs, func(r *Run) bool { return r.ID == id })
	return errors.Join(why, s.saveLocked())
}

func (s *Steps) off(ctx context.Context, at string) string {
	if off := s.Off(); off != "" {
		return off
	}
	return s.Boxes.Off(ctx, at)
}

func (s *Steps) names(repo string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var all []string
	for _, one := range s.kept.Steps {
		if one.Repo == repo && !one.Never {
			all = append(all, one.Name)
		}
	}
	if len(all) == 0 {
		return "It has none yet. Offer one with propose, or tell the person what is needed"
	}
	return "It has: " + strings.Join(all, ", ")
}

// byItselfLocked is the yes from before that covers a run, or the run that has done the same already.
func (s *Steps) byItselfLocked(step Step, r Run) (stands *Standing, did *Run) {
	now := s.Now()
	for i, st := range step.Standing {
		if st.Sum != r.Sum || !s.stands(step, st) || !st.hour(now.Wall) {
			continue
		}
		fits := true
		for name, is := range st.Choices {
			fits = fits && r.Values[name] == is
		}
		if !fits {
			continue
		}
		n := 0
		for _, o := range s.kept.Runs {
			if o.ID != r.ID && o.Repo == r.Repo && o.Step == r.Step && o.Yes != nil && o.Yes.Itself && o.State != Past && o.Yes.At.within(aDay, now) {
				n++
			}
		}
		last := s.lastLocked(func(o *Run) bool { return o.Place == r.Place })
		if did := s.didLocked(r); did != nil {
			return nil, did
		}
		if n >= st.ADay || last != nil && last.State != Done && !last.State.Open() {
			continue
		}
		return &step.Standing[i], nil
	}
	return nil, nil
}

// didLocked is the last run at its place when it has done the very same already.
func (s *Steps) didLocked(r Run) *Run {
	last := s.lastLocked(func(o *Run) bool { return o.Place == r.Place })
	if last == nil || last.State != Done || r.Commit == "" || !last.same(r) {
		return nil
	}
	one := *last
	return &one
}

func (r *Run) same(as Run) bool {
	return r.Repo == as.Repo && r.Step == as.Step && r.Sum == as.Sum && maps.Equal(r.Values, as.Values) && r.Commit == as.Commit
}

// inVainLocked is how often the very same has ended badly within a day.
func (s *Steps) inVainLocked(r Run) (n int) {
	now := s.Now()
	for _, o := range s.kept.Runs {
		if o.same(r) && o.Began != nil && !o.State.Open() && o.State != Done && o.Began.within(aDay, now) {
			n++
		}
	}
	return n
}

// lastLocked is the one of these runs that was the last to begin, whenever it was asked for.
func (s *Steps) lastLocked(is func(*Run) bool) (last *Run) {
	for _, o := range s.kept.Runs {
		if o.Began != nil && is(o) && (last == nil || o.Turn >= last.Turn) {
			last = o
		}
	}
	return last
}

// lastForLocked is the last run that began for the same as this one: the same step, with the same choices.
func (s *Steps) lastForLocked(step Step, r Run, is func(*Run) bool) *Run {
	chosen := step.chosen(r, false)
	return s.lastLocked(func(o *Run) bool {
		return o.ID != r.ID && o.Repo == r.Repo && o.Step == r.Step && maps.Equal(step.chosen(*o, false), chosen) && is(o)
	})
}

// lastOverLocked is the ID of the last run at a place that is over, "" for none.
func (s *Steps) lastOverLocked(place string) string {
	if last := s.lastLocked(func(o *Run) bool { return o.Place == place && !o.State.Open() }); last != nil {
		return last.ID
	}
	return ""
}

// Replaces is the run whose work this one would replace: the last that was done for the same.
func (s *Steps) Replaces(r Run) (Run, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.atLocked(r.Repo, r.Step); i >= 0 {
		if last := s.lastForLocked(s.kept.Steps[i], r, func(o *Run) bool { return o.State == Done }); last != nil {
			return *last, true
		}
	}
	return Run{}, false
}

// agedLocked says why a question does not wait for its answer any more, "" while it does: who was asked, what is there and
// what the main branch is have to be what they were.
func (s *Steps) agedLocked(r Run, now Moment) string {
	i := s.atLocked(r.Repo, r.Step)
	if i < 0 {
		return "The step was taken away."
	}
	step := s.kept.Steps[i]
	if who, known := s.answers(step); !known || who != s.whoIs(r.Person, r.Asked) {
		return "Whoever was asked does not answer for this step any more. Ask again."
	}
	if !s.asks(step) {
		return "Nobody is asked before a run of this step any more. Ask for it again, and it runs."
	}
	if !r.Asked.surely(s.Limits.Long(r.Repo, limits.StepWaits), now) { // what is there and what is green is another thing by then
		return "Nobody has answered it for " + s.Limits.Says(r.Repo, limits.StepWaits) + ". Ask again if it is still needed."
	}
	asked := slices.IndexFunc(s.kept.Runs, func(o *Run) bool { return o.ID == r.ID })
	if newer := s.lastForLocked(step, r, func(o *Run) bool { return slices.Contains(s.kept.Runs[asked+1:], o) }); newer != nil {
		return "A newer one for the same (" + strings.TrimSuffix(newer.With(), ".") + ") has run since this was asked. Look at how that ended, and ask again if it is still needed."
	}
	return ""
}

// hour says whether it is one of its hours of the day.
func (st Standing) hour(now time.Time) bool {
	zone, err := time.LoadLocation(st.Zone)
	if err != nil {
		return false
	}
	h := now.In(zone).Hour()
	switch {
	case st.From == st.To:
		return true
	case st.From < st.To:
		return h >= st.From && h < st.To
	}
	return h >= st.From || h < st.To
}

// beforeLocked are the last time that this step was done, and the last run at its place when that is another one.
func (s *Steps) beforeLocked(r Run) (before []Run) {
	done := s.lastLocked(func(o *Run) bool { return o.ID != r.ID && o.Repo == r.Repo && o.Step == r.Step && o.State == Done })
	there := s.lastLocked(func(o *Run) bool { return o.ID != r.ID && o.Place == r.Place })
	if done != nil {
		before = append(before, *done)
	}
	if there != nil && there != done {
		before = append(before, *there)
	}
	return before
}

// Before is beforeLocked for somebody who looks at a run.
func (s *Steps) Before(r Run) []Run {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.beforeLocked(r)
	for i := range all {
		all[i] = s.shown(all[i])
	}
	return all
}

// ─── the answer ──────────────────────────────────────────────────

// Limits are those of a yes from now on.
type Limits struct {
	ADay int    `json:"a_day"`
	From int    `json:"from"`
	To   int    `json:"to"`
	Zone string `json:"zone"`
}

func (l Limits) check() error {
	if l.ADay < 1 || l.ADay > 100 {
		return errors.New("say how often in a day, from 1 to 100")
	}
	if min(l.From, l.To) < 0 || max(l.From, l.To) > 24 {
		return errors.New("the hours go from 0 to 24")
	}
	if _, err := time.LoadLocation(l.Zone); err != nil || l.Zone == "Local" {
		return errors.New("nobody knows this time zone")
	}
	return nil
}

// stands keeps a yes from now on for what is chosen in a run. One for the same choices it takes the place of.
func (s *Step) stands(r Run, person string, now Moment, from Limits) {
	st := Standing{Sum: r.Sum, Person: person, Since: now, Choices: s.chosen(r, true), ADay: from.ADay, From: from.From % 24, To: from.To % 24, Zone: from.Zone}
	s.Standing = append(slices.DeleteFunc(slices.Clone(s.Standing), func(o Standing) bool { return o.Sum != st.Sum || maps.Equal(o.Choices, st.Choices) }), st)
}

// Yes allows a run, once. sum is of the step that the person has read, "" where they have only seen the question: it
// was asked for the step as it is in the run. from allows the same from now on, within limits.
func (s *Steps) Yes(id, sum, person string, from *Limits) (Run, error) {
	if from != nil {
		if err := from.check(); err != nil {
			return Run{}, err
		}
	}
	s.mu.Lock()
	r, err := s.answersLocked(id, person)
	if err != nil {
		s.mu.Unlock()
		return Run{}, err
	}
	i := s.atLocked(r.Repo, r.Step)
	if i < 0 || s.kept.Steps[i].Sum() != r.Sum || sum != "" && sum != r.Sum {
		s.mu.Unlock()
		return Run{}, errChanged
	}
	now, step := s.Now(), &s.kept.Steps[i]
	if why := s.agedLocked(*r, now); why != "" {
		s.mu.Unlock()
		return Run{}, errors.New(why)
	}
	was, stood := *r, step.Standing
	r.State, r.Yes, r.Words = Waits, &Yes{Person: person, At: now, Behind: s.lastOverLocked(r.Place)}, ""
	if from != nil {
		step.stands(*r, person, now, *from)
	}
	if err = s.saveLocked(); err != nil { // they hear that it was not kept, so it does not count
		*r, step.Standing = was, stood
	}
	is := *r
	s.mu.Unlock()
	if err != nil {
		return Run{}, fmt.Errorf("your yes could not be kept: %w", err)
	}
	s.World.Hears(is)
	s.wake()
	return is, nil
}

// No refuses a run.
func (s *Steps) No(id, person, why string) (Run, error) {
	s.mu.Lock()
	r, err := s.answersLocked(id, person)
	if err != nil {
		s.mu.Unlock()
		return Run{}, err
	}
	now := s.Now()
	r.State, r.Over, r.Words = Refused, &now, cut(strings.TrimSpace(why), 1000)
	err = s.saveLocked()
	is := *r
	s.mu.Unlock()
	s.World.Hears(is)
	return is, err
}

// answersLocked is a run that waits for the answer of this person.
func (s *Steps) answersLocked(id, person string) (*Run, error) {
	r := s.runLocked(id)
	switch {
	case r == nil:
		return nil, errors.New("this is not there any more")
	case s.whoIs(r.Person, r.Asked) != person:
		return nil, errors.New("only the person who has accepted this step can say this")
	case r.State != Asked:
		return nil, fmt.Errorf("this does not wait for an answer any more: %s", r.State.words())
	}
	return r, nil
}

func (s State) words() string {
	return map[State]string{Waits: "somebody has said yes, and it waits for its turn", Makes: "somebody has said yes, and it has begun", Runs: "it runs", Done: "it is done", Failed: "it has failed", Stopped: "it was stopped",
		Unknown: "nobody knows how it ended", Refused: "somebody has said no", Past: "the step was changed, or nobody needs it any more"}[s]
}

func (s *Steps) runLocked(id string) *Run {
	for _, r := range slices.Backward(s.kept.Runs) {
		if r.ID == id {
			return r
		}
	}
	return nil
}

// RunOf is one run.
func (s *Steps) RunOf(id string) (Run, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r := s.runLocked(id); r != nil {
		return s.shown(*r), true
	}
	return Run{}, false
}

// Stop ends a run that has begun, or takes one back that waits for its place.
func (s *Steps) Stop(id string) error {
	s.mu.Lock()
	r := s.runLocked(id)
	if r == nil || !r.State.Open() {
		s.mu.Unlock()
		return errors.New("it does not run any more")
	}
	if end := s.running[id]; end != nil {
		s.mu.Unlock()
		end(errStopped)
		return nil
	}
	now := s.Now()
	r.State, r.Over, r.Words = Stopped, &now, "A person took it back before it had begun."
	err, is := s.saveLocked(), *r
	s.mu.Unlock()
	s.tell([]Run{is})
	return err
}

// Shown is what the page and an agent read of a project.
type Shown struct {
	Steps     []Step `json:"steps"`
	Proposals []Step `json:"proposals"`
	Runs      []Run  `json:"runs"` // the newest first
	Off       string `json:"off,omitempty"`
	Each      bool   `json:"each,omitempty"` // somebody is asked before each run of a step that is accepted now, see asks
}

// Repos are the repositories for which there is a step, or a proposal for one.
func (s *Steps) Repos() (all []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, one := range slices.Concat(s.kept.Steps, s.kept.Proposals) {
		if !slices.Contains(all, one.Repo) {
			all = append(all, one.Repo)
		}
	}
	slices.Sort(all)
	return all
}

// Show is all of a project.
func (s *Steps) Show(ctx context.Context, repo string) Shown {
	is := Shown{Steps: []Step{}, Proposals: []Step{}, Runs: []Run{}, Off: s.off(ctx, ""), Each: s.MayAsk != nil && s.MayAsk(repo, limits.StepsAsk)}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, one := range s.kept.Steps {
		if one.Repo == repo {
			one.Each = s.asks(one)
			one.Standing = slices.DeleteFunc(slices.Clone(one.Standing), func(st Standing) bool { return !s.stands(one, st) })
			if who, known := s.answers(one); known {
				one.Accepted = &Accepted{who, one.Accepted.At}
			} else {
				one.Accepted = nil // nobody answers for it
			}
			is.Steps = append(is.Steps, one)
		}
	}
	for _, one := range s.kept.Proposals {
		if one.Repo == repo {
			is.Proposals = append(is.Proposals, one)
		}
	}
	for _, r := range slices.Backward(s.kept.Runs) {
		if r.Repo == repo && len(is.Runs) < 100 {
			is.Runs = append(is.Runs, s.shown(*r))
		}
	}
	return is
}

// UndoneBy is the step that takes back what another one did, "" when there is none.
func (s *Steps) UndoneBy(repo, name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, one := range s.kept.Steps {
		if one.Repo == repo && one.Undoes == name {
			return one.Name
		}
	}
	return ""
}

// UsesKey names the steps that take a key of the vault.
func (s *Steps) UsesKey(id string) (all []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, one := range s.kept.Steps {
		if slices.ContainsFunc(one.Keys, func(k Key) bool { return k.From == Source{FromVault, id} }) {
			all = append(all, one.Name)
		}
	}
	return all
}

func cut(text string, most int) string {
	text = strings.ToValidUTF8(text, "")
	if len(text) <= most {
		return text
	}
	return strings.ToValidUTF8(text[:most], "") + "…"
}
