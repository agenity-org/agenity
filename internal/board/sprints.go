package board

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/runtime"
)

// The sprints of a project are a stretch of the clock (docs/adr/0035, 20 to 26). What they are and what they bring stands
// in internal/ledger; here is who writes them down at their hour, and what the person and the one who leads can say.

const eachSprint = 20 * time.Second // the clock is looked at

// Sprints are those of a project as the page shows them.
type Sprints struct {
	ledger.Flow
	All  []ledger.Sprint `json:"all"`            // the first one first
	Fits int             `json:"fits,omitempty"` // the length that fits what was measured here, 0 while too little is known
}

// Clock says where the person is who looks at a project. A sprint ends at the hours of their clock, as long as nobody has
// chosen another one. It is written into the log with the first sprint.
func (s *Scribe) Clock(is *time.Location) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clock = is
}

func (s *Scribe) theirClock() *time.Location {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cmp.Or(s.clock, time.Local)
}

// KeepSprints writes the beginning and the end of each sprint into the log, until ctx ends. It moves no ticket.
func (s *Scribe) KeepSprints(ctx context.Context, repos func() []string) {
	said := map[string]string{}
	for {
		for _, repo := range repos() {
			err := s.sprint(ctx, repo, time.Now())
			is := ""
			if err != nil && ctx.Err() == nil {
				is = err.Error()
			}
			if is != "" && is != said[repo] {
				fmt.Fprintf(os.Stderr, "sprints: %s: %s\n", repo, is)
			}
			said[repo] = is
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(eachSprint):
		}
	}
}

// history is the log of a project with what it says.
func (s *Scribe) history(ctx context.Context, repo string, now time.Time) ([]ledger.Event, ledger.State, error) {
	project := runtime.RepoAddress(repo)
	k := s.of(project)
	if _, err := s.events(ctx, project, k); err != nil {
		return nil, ledger.State{}, err
	}
	k.book.Lock()
	defer k.book.Unlock()
	return k.events, k.fold(now), nil
}

func (s *Scribe) sprint(ctx context.Context, repo string, now time.Time) error {
	in := s.theirClock()
	events, is, err := s.history(ctx, repo, now.In(in))
	if err != nil {
		return err
	}
	if did, err := s.follows(ctx, repo, events, now); err != nil {
		return err
	} else if did {
		if events, is, err = s.history(ctx, repo, now.In(in)); err != nil {
			return err
		}
	}
	due := ledger.Due(events, is, now, in, s.Limits.Of(repo, limits.SprintPromise))
	if len(due) == 0 {
		return nil
	}
	for i := range due {
		due[i].Learned = now
	}
	return s.Log().Append(ctx, due...)
}

// follows writes how long a sprint lasts here into the log when a limit says something else (docs/adr/0080): the log is what the sprints
// are counted by, also later, and the limit is what holds. What a person has chosen before that was a limit becomes one.
func (s *Scribe) follows(ctx context.Context, repo string, events []ledger.Event, now time.Time) (did bool, err error) {
	if s.TakesFlow == nil || len(events) == 0 {
		return false, nil
	}
	flow, direct := ledger.FlowSaid(events)
	is := flow.Hours
	if flow.Off {
		is = limits.NoSprints
	}
	if direct {
		if err := s.TakesFlow(ctx, repo, is); err != nil {
			return false, err
		}
	}
	hours := s.Limits.Of(repo, limits.SprintHours)
	if !direct && hours == is {
		return false, nil
	}
	return true, s.flows(ctx, repo, now, ledger.Flow{Off: hours == limits.NoSprints, Hours: hours, Zone: flow.Zone})
}

// SprintsOf are those of a project, now is any time not before what is known.
func (s *Scribe) SprintsOf(ctx context.Context, repo string, now time.Time) (Sprints, error) {
	events, is, err := s.history(ctx, repo, now)
	if err != nil {
		return Sprints{}, err
	}
	flow, all := ledger.Sprints(events, is, now)
	return Sprints{flow, all, ledger.Fits(is, over(all), now)}, nil
}

func over(all []ledger.Sprint) (n int) {
	for _, s := range all {
		if s.Over {
			n++
		}
	}
	return n
}

// Flows is what the limit of a project says of its sprints from now on: how long they are and whose clock it is, or that there are none.
func (s *Scribe) Flows(ctx context.Context, repo string, f ledger.Flow) error {
	if err := s.flows(ctx, repo, time.Now(), f); err != nil {
		return err
	}
	return s.sprint(ctx, repo, time.Now()) // after it: what is learned out of its order is counted all anew
}

func (s *Scribe) flows(ctx context.Context, repo string, at time.Time, f ledger.Flow) error {
	return s.Log().Append(ctx, ledger.Event{ID: ledger.NewID(), At: at, Project: runtime.RepoAddress(repo), Kind: ledger.FlowChosen, By: ledger.By{Person: true}, From: ledger.Own,
		Data: ledger.Data{Back: f.Off, Hours: f.Hours, Zone: f.Zone, Why: ledger.ByLimits}})
}

// Leads is what the one who leads says of a sprint: what this one promises, with its goal, or the one thing that is done in
// another way after the last one, 0 for nothing.
type Leads struct {
	Promise []int
	Goal    int
	Change  *int
}

// LeadSays writes that down, and answers how the sprints stand then.
func (s *Scribe) LeadSays(ctx context.Context, repo string, by ledger.By, l Leads) (Sprints, error) {
	now := time.Now()
	events, is, err := s.history(ctx, repo, now)
	if err != nil {
		return Sprints{}, err
	}
	var says []ledger.Event
	if len(l.Promise) > 0 {
		e, err := ledger.Promises(events, is, now, s.Limits.Long(repo, limits.SprintChoose), l.Promise, l.Goal)
		if err != nil {
			return Sprints{}, err
		}
		says = append(says, e)
	}
	if l.Change != nil {
		e, err := ledger.Reviews(events, is, now, *l.Change)
		if err != nil {
			return Sprints{}, err
		}
		says = append(says, e)
	}
	for i := range says {
		says[i].By = by
	}
	if len(says) > 0 {
		if err := s.Log().Append(ctx, says...); err != nil {
			return Sprints{}, err
		}
	}
	return s.SprintsOf(ctx, repo, time.Now())
}

// ToReview is the last sprint of a repository when there is something to learn from it and nobody has said yet what is done
// in another way, by the second at which it began, and what whoever leads is asked. It is no question to the person.
func (s *Scribe) ToReview(repo string) (sprints []int, asks string) {
	ctx, end := context.WithTimeout(context.Background(), 10*time.Second)
	defer end()
	is, err := s.SprintsOf(ctx, repo, time.Now())
	if err != nil {
		return nil, ""
	}
	i := len(is.All) - 1
	if i >= 0 && !is.All[i].Over {
		i--
	}
	if i < 0 || !is.All[i].Short() || is.All[i].Reviewed {
		return nil, ""
	}
	return []int{int(is.All[i].From.Unix())}, asksReview(is.All[i], is.Flow.Clock(s.theirClock()))
}

func asksReview(s ledger.Sprint, in *time.Location) string {
	says := []string{fmt.Sprintf("The sprint from %s to %s is over.", s.From.In(in).Format("15:04"), s.Until.In(in).Format("15:04"))}
	if s.Promise > 0 {
		says = append(says, fmt.Sprintf("%d of the %s that it promised are proven.", s.Kept, manyPoints(s.Promise)))
	}
	if len(s.Back) > 0 {
		says = append(says, fmt.Sprintf("Proven before, and it does not work: %s.", hashes(s.Back)))
	}
	if where := map[string]string{ledger.Ready: "not begun", ledger.InReview: "waiting for their review", ledger.Unproven: "waiting for their proof"}[s.Held]; where != "" {
		says = append(says, fmt.Sprintf("Its tickets lay the longest %s: %s, all of them together.", where, (time.Duration(s.HeldFor)*time.Second).Round(time.Minute)))
	}
	return strings.Join(append(says, "What is done in another way from now on, so that this does not come again? One thing at most: make a ticket for it with agenity.write_ticket, best for a check that a program can run, else for a skill, else for a sentence in AGENTS.md, and name its number with agenity.sprint (change). When it is nothing, say so with change 0."), " ")
}

func hashes(numbers []int) string {
	var all []string
	for _, n := range numbers {
		all = append(all, fmt.Sprintf("#%d", n))
	}
	return strings.Join(all, ", ")
}
