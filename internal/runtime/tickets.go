package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
)

// Ticket is an issue in a repository.
type Ticket struct {
	Repo   string `json:"repo"` // as RepoAddress gives it
	Number int    `json:"number"`
}

// TicketRepo is the address of the repository whose tickets an agent works with, "" when
// it has none. The daemon asks for them with the account of the person, and an agent can
// write any address into the settings of its repository. So the address there counts only
// in a clone of ours, and only for a server whose login the agents of that clone get
// anyway (cloneServers), and only for a repository in which the project may work
// (fallsTo), at the built-in server for its own alone. Everywhere else it is the one
// that the folder had when a person started an agent there; see noteRepo. An earlier
// version noted there what the folder said, so at the built-in one that has to be
// its own as well.
//
// It is "" also while nobody can tell it, because the built-in Git server starts. Whoever says that
// there is none, or decides something by it, asks WhichRepo.
func (r *Runtime) TicketRepo(of Standing) string {
	repo, _ := r.WhichRepo(of)
	return repo
}

// WhichRepo is TicketRepo with the reason, in words for a person, why nobody can tell it now.
func (r *Runtime) WhichRepo(of Standing) (string, error) {
	r.mu.Lock()
	d := r.desired[of.id]
	r.mu.Unlock()
	switch {
	case d == nil:
		return "", nil
	case of.task != nil: // it reads there, and is none of those who work there
		return of.task.Repo, nil
	}
	return r.whichRepo(d)
}

func (r *Runtime) repoOf(d *desired) string {
	repo, _ := r.whichRepo(d)
	return repo
}

func (r *Runtime) whichRepo(d *desired) (string, error) {
	r.mu.Lock()
	dir, noted, team, orderer := d.spec.folder.real, d.repo, d.spec.Team, d.spec.For
	r.mu.Unlock()
	if clone, is := r.cloneOf(dir); is && dir != "" {
		all, err := readCloneServers(r.stateDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "runtime: the list of the git servers of the clones cannot be read: %v\n", err)
		}
		address := normalizeRepoURL(r.GitRemote(dir))
		if server := GitServer(address); server != "" && slices.Contains(all[filepath.Base(clone)], server) &&
			(noted != nil && *noted == address || r.fallsTo(repoKey(address), nil, true, team, r.readers(team, orderer)...)) {
			if its, err := r.itsRepository(dir, address); its {
				return address, nil
			} else if err != nil {
				return "", err
			}
		}
	}
	if noted == nil || *noted == "" {
		return "", nil
	}
	if dir != "" {
		if its, err := r.itsRepository(dir, *noted); !its {
			return "", err
		}
	}
	return *noted, nil
}

// noteRepo writes down, before an agent starts for the first time, which repository its
// folder has: for one that a person starts what is there, and for one that an agent
// starts only the repository that this agent has itself, or another one that was in the same
// folder before. For an agent of an earlier version it is what its next start finds. While nobody
// can tell whether that is its own, it is what the folder says at this moment, and it counts when
// it turns out to be (whichRepo).
func (r *Runtime) noteRepo(d *desired, spec SpawnSpec) {
	r.mu.Lock()
	known := d.repo != nil
	r.mu.Unlock()
	if known {
		return
	}
	address := spec.RepoURL // of an agent elsewhere, which has no folder here
	if spec.Where == "" {
		address = normalizeRepoURL(r.GitRemote(spec.folder.real))
		if its, err := r.itsRepository(spec.folder.real, address); !its && err == nil {
			address = ""
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if spec.desired == nil && spec.startedBy != "" {
		has := false
		for id, other := range r.desired {
			has = has || other.repo != nil && *other.repo == address && (id == spec.startedBy || other.spec.Where == "" && other.spec.folder.real == spec.folder.real)
		}
		if !has {
			address = ""
		}
	}
	d.repo = &address
}

// GiveTicket gives a ticket to an agent, which may write there from then on. Nobody else
// has it then. The agent has to work in the repository of the ticket.
func (r *Runtime) GiveTicket(name string, t Ticket) error {
	_, err := r.GiveTicketAfter(name, t, time.Time{})
	return err
}

// GiveTicketAfter is GiveTicket for a ticket whose test somebody else writes first, until then at the latest. The agent waits for that, unless it
// has begun already, goes on in the same conversation for it, or a person talks with it.
func (r *Runtime) GiveTicketAfter(name string, t Ticket, until time.Time) (waits bool, err error) {
	is, known := r.Standing(name)
	if !known {
		return false, fmt.Errorf("there is no agent %q", name)
	}
	if repo, err := r.WhichRepo(is); err != nil {
		return false, fmt.Errorf("%q cannot get a ticket now: %w", name, err)
	} else if repo != t.Repo {
		return false, fmt.Errorf("%q does not work in %s, so it cannot get a ticket of it", name, t.Repo)
	}
	beside := r.worksWithout(t)
	r.mu.Lock()
	d := r.desired[is.id]
	r.mu.Unlock()
	if d != nil {
		r.hearsUse(d)
	}
	for _, d := range beside {
		r.hearsUse(d) // until now it worked at what it worked at
	}
	events, err := r.gives(is.id, name, t, beside, until)
	_ = r.logs(events...)
	r.wakeShifts() // it may begin anew for it
	return err == nil && r.waitsForTest(name, t), err
}

// gives does it, and returns what the log gets of it.
func (r *Runtime) gives(id, name string, t Ticket, beside []*desired, until time.Time) ([]ledger.Event, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[id]
	if d == nil {
		return nil, fmt.Errorf("there is no agent %q any more", name)
	}
	var c changed
	var had []*desired
	r.getsTicketLocked(d, t, until, time.Now())
	if slices.Contains(d.tickets, t) { // nobody else has it
		return nil, r.saveLocked(d)
	}
	for _, other := range r.desired {
		if has := slices.Contains(other.tickets, t); has && other != d {
			other.tickets = slices.DeleteFunc(slices.Clone(other.tickets), func(o Ticket) bool { return o == t })
			other.losesTicketLocked(t)
			c.agents = append(c.agents, other)
			had = append(had, other)
		} else if !has && other == d {
			d.tickets = append(slices.Clone(d.tickets), t)
			c.agents = append(c.agents, d)
		}
	}
	if err := r.changeLocked(c); err != nil {
		return nil, err
	}
	return r.givenLocked(t, had, d, beside), nil
}

// Holding is TicketHolders for the log.
func (r *Runtime) Holding(repo string) map[int]ledger.By {
	r.mu.Lock()
	defer r.mu.Unlock()
	all := map[int]ledger.By{}
	for _, d := range r.desired {
		for _, t := range d.tickets {
			if t.Repo == repo {
				all[t.Number] = byOf(d)
			}
		}
	}
	return all
}

// TicketHolders are the agents that were given tickets of a repository, by the number of
// the ticket.
func (r *Runtime) TicketHolders(repo string) map[int]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	holders := map[int]string{}
	for _, d := range r.desired {
		for _, t := range d.tickets {
			if t.Repo == repo {
				holders[t.Number] = d.spec.Name
			}
		}
	}
	return holders
}
