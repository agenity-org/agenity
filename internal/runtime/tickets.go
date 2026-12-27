package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
	var dir string
	var noted *string
	if d := r.desired[of.id]; d != nil {
		dir, noted = d.spec.folder.real, d.repo
	}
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
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[is.id]
	if d == nil {
		return fmt.Errorf("there is no agent %q any more", name)
	}
	var c changed
	for _, other := range r.desired {
		if has := slices.Contains(other.tickets, t); has && other != d {
			other.tickets = slices.DeleteFunc(slices.Clone(other.tickets), func(o Ticket) bool { return o == t })
			c.agents = append(c.agents, other)
		} else if !has && other == d {
			d.tickets = append(slices.Clone(d.tickets), t)
			c.agents = append(c.agents, d)
		}
	}
	if len(c.agents) == 0 {
		return nil
	}
	return r.changeLocked(c)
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
