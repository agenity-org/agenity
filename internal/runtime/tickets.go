package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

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
// anyway (cloneServers). Everywhere else it is the one that the folder had when a person
// started an agent there; see noteRepo.
func (r *Runtime) TicketRepo(of Standing) string {
	r.mu.Lock()
	d := r.desired[of.id]
	r.mu.Unlock()
	if d == nil {
		return ""
	}
	return r.repoOf(d)
}

func (r *Runtime) repoOf(d *desired) string {
	r.mu.Lock()
	dir, noted := d.spec.folder.real, d.repo
	r.mu.Unlock()
	if clone, is := r.cloneOf(dir); is && dir != "" {
		all, err := readCloneServers(r.stateDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "runtime: the list of the git servers of the clones cannot be read: %v\n", err)
		}
		address := normalizeRepoURL(r.GitRemote(dir))
		if server := GitServer(address); server != "" && slices.Contains(all[filepath.Base(clone)], server) {
			return address
		}
	}
	if noted == nil {
		return ""
	}
	return *noted
}

// noteRepo writes down, before an agent starts for the first time, which repository its
// folder has: for one that a person starts what is there, and for one that an agent
// starts only a repository that another agent has already. For an agent of an earlier
// version it is what its next start finds.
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
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if spec.desired == nil && spec.startedBy != "" {
		has := false
		for _, other := range r.desired {
			has = has || other.repo != nil && *other.repo == address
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
	is, known := r.Standing(name)
	if !known {
		return fmt.Errorf("there is no agent %q", name)
	}
	if r.TicketRepo(is) != t.Repo {
		return fmt.Errorf("%q does not work in %s, so it cannot get a ticket of it", name, t.Repo)
	}
	beside := r.worksWithout(t)
	for _, d := range beside {
		r.hearsUse(d) // until now it worked at what it worked at
	}
	events, err := r.gives(is.id, name, t, beside)
	_ = r.logs(events...)
	return err
}

// gives does it, and returns what the log gets of it.
func (r *Runtime) gives(id, name string, t Ticket, beside []*desired) ([]ledger.Event, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[id]
	if d == nil {
		return nil, fmt.Errorf("there is no agent %q any more", name)
	}
	var c changed
	var had []*desired
	for _, other := range r.desired {
		if has := slices.Contains(other.tickets, t); has && other != d {
			other.tickets = slices.DeleteFunc(slices.Clone(other.tickets), func(o Ticket) bool { return o == t })
			c.agents = append(c.agents, other)
			had = append(had, other)
		} else if !has && other == d {
			d.tickets = append(slices.Clone(d.tickets), t)
			c.agents = append(c.agents, d)
		}
	}
	if len(c.agents) == 0 {
		return nil, nil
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
