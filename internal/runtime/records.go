package runtime

import (
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/rights"
)

// What agents and Agenity itself change goes into the records from here (docs/adr/0069). What a person changes comes over a
// route, and is written down there, see runtimehttp. What happens to the work stands in the ledger, and is not written twice.

// stayingEvents are the events that stay, with the kind under which they are found. Every other event is gone with the program.
var stayingEvents = map[string]string{
	"agent_started": history.OfAgents, "agent_not_started": history.OfAgents, "agent_assigned": history.OfAgents,
	"agent_paused": history.OfAgents, "agent_unpaused": history.OfAgents, "session_stopped": history.OfAgents,
	"agent_removed": history.OfAgents, "agent_stopped": history.OfAgents,
	"team_created": history.OfAgents, "team_joined": history.OfAgents, "team_left": history.OfAgents, "channel_granted": history.OfAgents,
	"plan_proposed": history.OfAgents, "plan_answered": history.OfAgents,
	"shift": history.OfAgents, "work_stands_still": history.OfAgents, "agent_calls_in_vain": history.OfAgents, "agent_computer_gone": history.OfAgents,
	"agent_no_answer": history.OfAgents, "agent_not_told": history.OfAgents, "money_used_up": history.OfAgents, "tool_refused": history.OfAgents,
	"setting_left_out": history.OfSettings, "settings_not_trusted": history.OfSettings,
	"sprint_changed": history.OfWork, "ask_changed": history.OfWork,
	"automation_proposed": history.OfAutomations,
}

// Keeps writes something into the records. What it is about can be gone a moment later, so who calls has looked up all of it.
func (r *Runtime) Keeps(name string, a history.Act) {
	if a.At.IsZero() {
		a.At = time.Now()
	}
	r.pasts.later(func(ctx context.Context) {
		if err := r.Book().Note(ctx, name, a); err != nil {
			fmt.Fprintf(os.Stderr, "[records] not written: %s: %v\n", a.Does, err)
		}
	})
}

// recordsEvent keeps an event that stays. The caller can hold mu.
func (r *Runtime) recordsEvent(e Event) {
	kind, stays := stayingEvents[e.Kind]
	h := &r.pasts
	if e.Kind == "agent_started" || e.Kind == "agent_removed" || e.Kind == "agent_stopped" {
		h.kick()
	}
	if !stays || e.Told || e.Actor == "operator" || e.Actor == "person" {
		return
	}
	about, _ := e.Meta["name"].(string)
	a := history.Act{At: e.At, Kind: kind, Does: e.Body, About: about}
	at := h.lastSeen(about)
	if e.Actor != "" && e.Actor != "runtime" {
		a.Who, a.Does = history.ByAgent(e.Actor), hasDone(e.Actor, e.Body)
		if at.ID == "" {
			at = h.lastSeen(e.Actor)
		}
	} else {
		first, size := utf8.DecodeRuneInString(a.Does)
		a.Does = string(unicode.ToUpper(first)) + a.Does[size:]
	}
	if team, _ := e.Meta["team"].(string); team != "" && team != at.Team { // it is about that one
		at.Team, at.Project, at.Also = team, "", nil
	}
	a.Agent, a.Team, a.Project, a.Also = at.ID, at.Team, at.Project, at.Also
	r.Keeps(e.Actor, a)
}

// hasDone is a line about what somebody did, without its subject.
func hasDone(who, line string) string {
	for _, subject := range []string{fmt.Sprintf("agent %q ", who), fmt.Sprintf("%q ", who)} {
		line = strings.TrimPrefix(line, subject)
	}
	first, _, _ := strings.Cut(line, " ")
	if first == "has" || first == "could" || !strings.HasSuffix(first, "ed") && first != "put" && first != "took" && first != "said" {
		return line
	}
	return "has " + strings.Replace(line, "took ", "taken ", 1)
}

func (h *pasts) lastSeen(name string) Place {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.last[name]
}

// Place is where an agent is or was, for the records: its ID in the history, its project, those that it is in beside that, and
// the address of the repository.
type Place struct {
	ID, Team, Project string
	Also              []string
}

// PlaceOf is where an agent was when it was seen last.
func (r *Runtime) PlaceOf(name string) Place {
	at := r.pasts.lastSeen(name)
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	if d == nil {
		return at
	}
	is, _ := r.standingLocked(name)
	if d.id != at.ID || is.Team != at.Team { // it has just come
		at = Place{ID: d.id, Team: is.Team}
	}
	at.Also = is.besides()
	return at
}

// ProjectOf is the project that works on a repository and in which a person reads along, "" when there is none: two projects can
// have one repository, and what this person did there is told in theirs. The one of an agent that leads there goes first.
func (r *Runtime) ProjectOf(repo, person string) (team string) {
	if RepoAddress(repo) == "" {
		return ""
	}
	r.mu.Lock()
	all := slices.Collect(maps.Values(r.desired))
	r.mu.Unlock()
	slices.SortFunc(all, func(a, b *desired) int { return strings.Compare(a.id, b.id) })
	for _, d := range all {
		if at := r.repoOf(d); at == "" || !SameRepository(at, repo) {
			continue
		}
		r.mu.Lock()
		is, _ := r.standingLocked(d.spec.Name)
		may := d.spec.seat == nil && is.Team != "" && (r.rights.Load() == nil || r.rightThereLocked(d, Asker{Person: person}).Has(rights.ReadHistory))
		r.mu.Unlock()
		if may && is.Leads() {
			return is.Team
		} else if may && team == "" {
			team = is.Team
		}
	}
	return team
}

// besides are the projects that an agent is in beside the one of its work.
func (s Standing) besides() []string {
	return slices.DeleteFunc(slices.Clone(s.Teams), func(team string) bool { return team == s.Team })
}

// teamIsCalled gives the past and the records of a team to its new name. The caller can hold mu.
func (r *Runtime) teamIsCalled(old, now string) {
	h := &r.pasts
	h.mu.Lock()
	for name, at := range h.last {
		if at.Team == old {
			at.Team = now
			h.last[name] = at
		}
	}
	h.mu.Unlock()
	h.later(func(ctx context.Context) {
		if err := r.Book().Store.TeamIsCalled(ctx, old, now); err != nil {
			fmt.Fprintf(os.Stderr, "[records] what stood under the project %s is still there and not under %s: %v\n", old, now, err)
		}
	})
}

// later writes into the store after all that was to be written before it. Whoever has something to write waits for nobody.
func (h *pasts) later(write func(context.Context)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.book == nil {
		return
	}
	h.todo = append(h.todo, write)
	if h.writes != nil {
		return
	}
	h.writes = make(chan struct{})
	go func() {
		for {
			h.mu.Lock()
			if len(h.todo) == 0 {
				close(h.writes)
				h.writes = nil
				h.mu.Unlock()
				return
			}
			next := h.todo[0]
			h.todo = h.todo[1:]
			h.mu.Unlock()
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			next(ctx)
			cancel()
		}
	}()
}

// RecordsWritten waits until all is written that was to be written before.
func (r *Runtime) RecordsWritten() {
	h := &r.pasts
	h.mu.Lock()
	writes := h.writes
	h.mu.Unlock()
	if writes != nil {
		<-writes
	}
}
