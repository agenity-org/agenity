package runtime

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/register"
)

// A seat is an agent that is asked something and can do nothing: how big a ticket is (docs/adr/0035).
// It is held as Agenity itself is (itself_programs.go), and to no tool at all. It hears a text, and
// its answer is what it says last in that turn. Nobody else sees it: it is in no list, nobody can write to it
// or read its screen, nothing of it is stored, and it takes part in nothing that agents do. One that has a
// task has a few tools, see one_task.go.

// seatName is how the names of all of them begin. No other agent can have such a name.
const seatName = "agenity-seat-"

func isSeat(name string) bool { return strings.HasPrefix(strings.ToLower(name), seatName) }

// unseen says whether it is one of those that are in no list of agents: that one, and Agenity itself.
func unseen(info *SessionInfo) bool { return info.AgentID == itselfID || isSeat(info.Name) }

// seatFolder is the name of the empty folder that they run in.
const seatFolder = "agenity-seats"

// Seat is where somebody can sit: a model, and the subscription that it answers on.
type Seat struct {
	Program, Model string // as the register has them
	Name           string // of the model, for a person
	Maker          string // the source of its plan, "" for Claude
	Account        string
	by             Order // for whose work, see whose_work.go
}

// seated is what the daemon has of one that sits.
type seated struct {
	briefing string
	by       Order
	said     chan saidThere
	mu       sync.Mutex
	used     ledger.Tokens
	task     *OneTask // nil for one that is only asked
}

type saidThere struct {
	words string
	err   error
}

func (s *seated) says(is saidThere) {
	select {
	case s.said <- is:
	default: // nobody has asked it anything
	}
}

// SeatsFree are the seats for the project of a repository that cost its work nothing: on subscriptions on which
// that work may run (docs/adr/0029, 6a), that are for helpers and have much room. The one that agents get first
// comes first.
func (r *Runtime) SeatsFree(repo string, now time.Time) []Seat {
	by, known := r.orderedIn(repo)
	if !known {
		return nil
	}
	return r.seatsFor(by, now)
}

// SeatsOf are the same for a person, before anybody works for them in a project.
func (r *Runtime) SeatsOf(person string, now time.Time) []Seat {
	return r.seatsFor(Order{Person: person}, now)
}

// orderedIn is who ordered the work in a repository: what its lead works on, else what any agent there does.
func (r *Runtime) orderedIn(repo string) (by Order, known bool) {
	r.mu.Lock()
	all := slices.Collect(maps.Values(r.desired))
	r.mu.Unlock()
	slices.SortFunc(all, func(a, b *desired) int { return strings.Compare(a.id, b.id) })
	project := RepoAddress(repo)
	for _, d := range all {
		if at := r.repoOf(d); at == "" || RepoAddress(at) != project {
			continue
		}
		r.mu.Lock()
		order, leads := d.spec.order(), d.spec.Goal != "" || Leads(d.spec.Role)
		r.mu.Unlock()
		if leads {
			return order, true
		} else if !known {
			by, known = order, true
		}
	}
	return by, known
}

func (r *Runtime) seatsFor(by Order, now time.Time) []Seat { return r.seatsUpTo(by, now, r.roomy()) }

// seatsUpTo are those on subscriptions of which less than so many per cent are used.
func (r *Runtime) seatsUpTo(by Order, now time.Time, most float64) (all []Seat) {
	speakers := r.Choices(by).speakers()
	for _, s := range r.forOrder(r.rooms(now), by) {
		if !s.works || s.closed || s.barred || s.used >= most || !s.allows(false) || s.alone && !s.first {
			continue
		}
		on := r.ableAt(s.maker, false).helper
		at := slices.IndexFunc(speakers, func(o ItselfOption) bool { return o.Choice == Choice{on.Program, on.Model} })
		if at < 0 || register.IsClaude(on.Program) && !r.claudeCallsTools() {
			continue
		}
		all = append(all, Seat{Program: on.Program, Model: on.Model, Name: speakers[at].Name, Maker: s.maker, Account: s.id, by: by})
	}
	return all
}

// Sitting is a seat that somebody sits on.
type Sitting struct {
	Seat
	r             *Runtime
	name, session string
	ended         <-chan struct{}
	*seated
}

// SitDown starts one. briefing is all that it knows beside what it is asked.
func (r *Runtime) SitDown(s Seat, briefing string) (*Sitting, error) {
	return r.sitDown(seatName, s, &seated{briefing: briefing, by: s.by, said: make(chan saidThere, 1)}, 0)
}

// sitDown starts one whose name begins so. usd is what it may cost, 0 for one that nobody counts.
func (r *Runtime) sitDown(named string, s Seat, one *seated, usd float64) (*Sitting, error) {
	folder := filepath.Join(r.stateDir, "workspaces", seatFolder)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return nil, err
	}
	err := ErrBusy
	for n := range 2 * r.Limit("", limits.PokerSeats) { // the last one can still be on its way out
		name := fmt.Sprint(named, n+1)
		if r.sits(name) {
			continue
		}
		var info *SessionInfo
		if info, _, err = r.Spawn(SpawnSpec{
			Name: name, Team: name, AgentSlug: s.Program, Role: RoleWorker, Cwd: folder, itself: true, seat: one, DisableGraphify: true,
			ClaudeTokenID: s.Account, StatSheet: AgentStatSheet{ModelTier: s.Model, TokenBudgetUSD: usd},
		}); errors.Is(err, ErrBusy) {
			continue
		} else if err != nil {
			return nil, err
		}
		r.mu.Lock()
		sess := r.sessions[info.ID]
		r.mu.Unlock()
		if sess == nil {
			_ = r.Stop(name)
			return nil, errors.New("it ended at once")
		}
		return &Sitting{Seat: s, r: r, name: name, session: info.ID, ended: sess.Done(), seated: one}, nil
	}
	return nil, err
}

func (r *Runtime) sits(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.wantedLocked(name) != nil || r.byName[name] != ""
}

// Ask says something to it and waits for the answer.
func (s *Sitting) Ask(ctx context.Context, text string) (string, error) {
	select {
	case <-s.said: // the late words of a turn that nobody waits for any more
	default:
	}
	s.r.typeTo(s.session, text)
	select {
	case is := <-s.said:
		return is.words, is.err
	case <-s.ended:
		return "", fmt.Errorf("%s ended without an answer", s.Name)
	case <-ctx.Done():
		return "", fmt.Errorf("%s gave no answer in time", s.Name)
	}
}

// End lets it go, and says what it has used. Nobody knows that of a program that does not say it, then
// it is nothing.
func (s *Sitting) End() ledger.Tokens {
	var spent Spent
	s.r.mu.Lock()
	if d := s.r.wantedLocked(s.name); d != nil {
		spent = d.spent
	}
	s.r.mu.Unlock()
	if err := s.r.Stop(s.name); err != nil {
		fmt.Fprintf(os.Stderr, "[agenity] %s does not end: %v\n", s.name, err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.used == (ledger.Tokens{}) { // our gate has counted it, see model_gate.go
		return ledger.Tokens{Calls: spent.Calls, In: spent.In, Cached: spent.Cached, Out: spent.Out}
	}
	return s.used
}

// briefed is all that one which is held knows at its start.
func (s SpawnSpec) briefed(r *Runtime) string {
	if s.seat != nil {
		return s.seat.briefing
	}
	return r.itself.hooks.Briefing(s.with)
}

// tools are those that one which is held can see.
func (s SpawnSpec) tools() []string {
	switch {
	case s.seat == nil:
		return itsTools
	case s.seat.task != nil:
		return taskTools
	}
	return nil
}
