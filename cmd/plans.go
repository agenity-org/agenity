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

// planDesk tells in the Inbox that the end of a project has moved, and offers a new plan (docs/adr/0066, 0098). Nothing waits for that. One of a
// project takes the place of the one before it, and a yes to what was shown before does not count.
type planDesk struct{ rt *runtime.Runtime }

// The one thing to do about it. Who keeps the plan does nothing.
const drawThePlan = "Draw the new plan"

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
	asked := func(i foryou.Item) bool { return i.Does == "plan" && i.Kind == foryou.Approval }
	for _, i := range rt.ForYou().EndsAll(asked, foryou.Gone, "You are not asked this any more: the plan stays until you draw a new one.", time.Now()) {
		rt.Puts(offersPlan(i.Team, i.Repo, i.Exactly, strings.TrimPrefix(i.Title, aNewPlan), i.Text, i.Facts))
	}
}

const aNewPlan = "A new plan for "

func offersPlan(team, repo string, exactly []byte, project, text string, facts []foryou.Fact) foryou.Item {
	return foryou.Item{Kind: foryou.News, Team: team, Repo: repo, Key: planKey(repo), Does: "plan", Exactly: exactly, Title: "The end of " + project + " has moved",
		Text: text + " Nothing waits for you: the plan stays until you draw a new one.", Facts: facts, Choices: []string{drawThePlan}}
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
	d.rt.Puts(offersPlan(name, q.Project, exactly, nameOr(name, q.Project),
		fmt.Sprintf("The work left now ends likely on %s, %s the plan. %s", day(q.Ends), farFrom(q.Was.In(in), q.Ends.In(in)), came),
		[]foryou.Fact{
			{Name: "What a new plan does", Text: fmt.Sprintf("Draws a new line from today, with %s left, to %s. Dates and speed are held against it from then on.", points(q.Left), day(q.Ends))},
			{Name: "What stays", Text: "The first plan, as it was. Everybody still sees what came in after it."},
			{Name: "Way back", Text: "A later plan can take its place. The lines before it stay."},
		}))
	return nil
}

func (d planDesk) TakeBackPlan(project, why string) { d.rt.TakesBack(planKey(project), why) }

func planKey(repo string) string { return "plan/" + repo }

// projectAt is the name of the project whose tickets stand in a repository, "" when nobody works there now.
func (d planDesk) projectAt(repo string) string { return d.rt.ProjectAt(repo) }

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
