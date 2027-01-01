package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/runtime"
)

// planDesk lays the question about a new plan into the Inbox (docs/adr/0066). One of a project takes the place of the one
// before it, and a yes to what was shown before does not count.
type planDesk struct{ rt *runtime.Runtime }

// The answers. The first one is the yes.
const (
	drawThePlan = "Draw the new plan"
	keepThePlan = "Keep the plan"
)

// aPlan is what comes back with the answer.
type aPlan struct {
	Repo   string    `json:"repo"`
	Number int       `json:"plan"`
	Asked  time.Time `json:"asked"`
}

// keepsPlans lets the Scribe keep the plans, ask for new ones, and hear the answers. Before anybody is served.
func keepsPlans(scribe *board.Scribe, plans persistence.PlanRepository, rt *runtime.Runtime) {
	scribe.Plans, scribe.Desk = plans, planDesk{rt}
	rt.WhenSaid("plan", planSaid(scribe.PlanSaid))
}

func planSaid(say func(ctx context.Context, repo string, number int, asked time.Time, yes bool) error) runtime.AfterAnswer {
	return func(ctx context.Context, i foryou.Item) error {
		var p aPlan
		if err := json.Unmarshal(i.Exactly, &p); err != nil {
			return fmt.Errorf("nobody can tell which plan that is: %w", err)
		}
		return say(ctx, p.Repo, p.Number, p.Asked, i.Agreed())
	}
}

func (d planDesk) AskPlan(q board.NewPlan) error {
	name := d.projectAt(q.Project)
	exactly, err := json.Marshal(aPlan{q.Project, q.Number, q.Asked})
	if err != nil {
		return err
	}
	in := q.Asked.Location() // the clock of the person
	day := func(t time.Time) string { return t.In(in).Format("Mon 2 Jan") }
	came := fmt.Sprintf("%s came in since the first plan, and %d %s done.", points(q.Came.Came), q.Came.Done, are(q.Came.Done))
	if q.Came.Came == 0 {
		came = fmt.Sprintf("Nothing came in since the first plan, and %s %s done.", points(q.Came.Done), are(q.Came.Done))
	}
	d.rt.Puts(foryou.Item{Kind: foryou.Approval, Team: name, Repo: q.Project, Key: planKey(q.Project), Does: "plan", Exactly: exactly,
		Title: "A new plan for " + nameOr(name, q.Project),
		Text:  fmt.Sprintf("The work left now ends likely on %s, %s the plan. %s", day(q.Ends), farFrom(q.Was.In(in), q.Ends.In(in)), came),
		Facts: []foryou.Fact{
			{Name: "What it does", Text: fmt.Sprintf("Draws a new line from today, with %s left, to %s. Dates and speed are held against it from then on.", points(q.Left), day(q.Ends))},
			{Name: "What stays", Text: "The first plan, as it was. Everybody still sees what came in after it."},
			{Name: "Way back", Text: "A later plan can take its place. The lines before it stay."},
		},
		Choices: []string{drawThePlan, keepThePlan}})
	return nil
}

func (d planDesk) TakeBackPlan(project, why string) { d.rt.TakesBack(planKey(project), why) }

func planKey(repo string) string { return "plan/" + repo }

// projectAt is the name of the project whose tickets stand in a repository, "" when nobody works there now.
func (d planDesk) projectAt(repo string) string {
	for _, name := range d.rt.ProjectNames() {
		if at := d.rt.RepoOf(name); at != "" && runtime.RepoAddress(at) == repo {
			return name
		}
	}
	return ""
}

func nameOr(name, repo string) string {
	if name != "" {
		return name
	}
	return strings.TrimSuffix(path.Base(repo), ".git")
}

func points(n int) string {
	if n == 1 {
		return "1 point"
	}
	return fmt.Sprintf("%d points", n)
}

func are(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

// farFrom says how far a date is from that of the plan, in days of the calendar.
func farFrom(plan, is time.Time) string {
	noon := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, time.UTC) }
	switch days := int(noon(is).Sub(noon(plan)).Hours() / 24); {
	case days == 1:
		return "1 day after"
	case days == -1:
		return "1 day before"
	case days < 0:
		return fmt.Sprintf("%d days before", -days)
	default:
		return fmt.Sprintf("%d days after", days)
	}
}
