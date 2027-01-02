package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
)

// roundReaders says which changes are read a second time, and who reads them (docs/adr/0085): the two lists and the matrix are what persons have
// set, the labels are as the log of the project has them, and the agents are those of the one who leads.
type roundReaders struct {
	rt     *runtime.Runtime
	scribe *board.Scribe
	tell   func(agent, text string) error
}

// The answers of the person. The first one lets it be merged.
const (
	nothingAgainst = "Nothing stands against it"
	givenBack      = "Give it back"
)

// aReading is what comes back with the answer.
type aReading struct {
	Repo   string `json:"repo"`
	Branch string `json:"branch"`
	Commit string `json:"commit"`
	Ticket int    `json:"ticket,omitempty"`
}

// keepsReaders lets costly changes be read a second time. rounds is nil when nothing is checked here: then nothing is held up either.
func keepsReaders(rt *runtime.Runtime, tell func(agent, text string) error, scribe *board.Scribe, rounds *delivery.Rounds) {
	if rounds == nil {
		return
	}
	rounds.Readers = roundReaders{rt, scribe, tell}
	scribe.ReadsAgain = rounds.ReadsAgain
	scribe.Reviewed = func(project, branch, commit string, is board.Review) {
		go func() { // it writes at the ticket and into the log, and the Scribe is reading both
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			rounds.Reviewed(ctx, project, branch, commit, is.By, is.Passed, is.Said, is.At)
		}()
	}
	rt.WhenSaid("second-reader", func(ctx context.Context, i foryou.Item) error {
		var is aReading
		if err := json.Unmarshal(i.Exactly, &is); err != nil {
			return fmt.Errorf("nobody can tell which change that is: %w", err)
		}
		_, words, _ := strings.Cut(i.Said, "\n") // after the choice
		var points []delivery.Point
		if passed := i.Agreed(); !passed {
			if words = strings.Join(strings.Fields(words), " "); words == "" {
				words = "The person has not said what is wrong. Ask them."
			}
			points = []delivery.Point{{What: words}}
		}
		_, err := rounds.HasRead(ctx, is.Repo, is.Ticket, is.Branch, delivery.Reader{Name: "The person", Person: true}, is.Commit, i.Agreed(), points)
		return err
	})
}

func (a roundReaders) Costly(repo, agent string, tickets []int, files func() []string) string {
	is, _ := a.rt.Standing(agent)
	project := is.Team
	if project == "" {
		project = planDesk{a.rt}.projectAt(repo)
	}
	var labels []string
	for _, n := range tickets {
		if issue, known := a.scribe.TicketOf(repo, n); known {
			for _, l := range issue.Labels {
				labels = append(labels, l.Name)
			}
		}
	}
	if why := a.rt.Rules().IsCostly(project, labels, nil); why != "" {
		return why
	}
	if !slices.ContainsFunc(a.rt.Rules().Costly(project), func(l rules.List) bool { return l.ID == rules.ByPath && len(l.Is) > 0 }) {
		return ""
	}
	return a.rt.Rules().IsCostly(project, nil, files())
}

func (a roundReaders) HasWritten(name, repo string, tickets []int, pushed []delivery.Pushed) bool {
	me := a.rt.By(name)
	if slices.ContainsFunc(pushed, func(p delivery.Pushed) bool {
		return ledger.Built([]ledger.By{{Agent: p.Agent, ID: p.ID}}, me)
	}) {
		return true
	}
	is, _ := a.rt.Standing(name)
	return slices.ContainsFunc(tickets, func(n int) bool {
		return slices.Contains(is.Tickets, runtime.Ticket{Repo: repo, Number: n}) || ledger.Built(a.scribe.Builders(repo, n, ledger.By{}), me)
	})
}

func (a roundReaders) Lead(agent string) string { return a.rt.LeadsReading(agent) }

func (a roundReaders) WhoReads(repo, agent, first string, not func(name string) bool) (name string, busy, person bool) {
	return a.rt.WhoReads(agent, repo, first, not)
}

func (a roundReaders) MayRead(name, repo, agent string, ticket int, since time.Time) (may, started bool) {
	return a.rt.MayRead(name, agent, runtime.Ticket{Repo: repo, Number: ticket}, since)
}

func (a roundReaders) Reads(name, repo string, ticket int, how string) bool {
	anew, may := a.rt.Reads(name, runtime.Ticket{Repo: repo, Number: ticket})
	return may && (anew || a.tell(name, how) == nil)
}

func (a roundReaders) HowReads(name, repo string, ticket int) (works, over bool) {
	return a.rt.HowReads(name, runtime.Ticket{Repo: repo, Number: ticket})
}

func (a roundReaders) EndsRead(name, repo string, ticket int, started bool) {
	a.rt.EndsRead(name, runtime.Ticket{Repo: repo, Number: ticket}, started)
}

func (a roundReaders) Starts(repo, agent string, ticket int, how string) (string, error) {
	t := runtime.Ticket{}
	if ticket > 0 {
		t = runtime.Ticket{Repo: repo, Number: ticket}
	}
	name, err := a.rt.HelperFor(agent, rules.ReadAgain, t)
	if err == nil {
		if err = a.tell(name, how); err != nil {
			a.rt.EndsRead(name, t, true)
		}
	}
	return name, err
}

func (a roundReaders) NobodyReads(repo string, is delivery.Reading, why string) {
	of := "The work on " + is.Branch
	if is.Ticket > 0 {
		of = fmt.Sprintf("Ticket #%d", is.Ticket)
	}
	a.rt.Puts(foryou.Item{
		Kind: foryou.News, Team: planDesk{a.rt}.projectAt(repo), Repo: repo, Ticket: is.Ticket, Key: "nobody-" + readingKey(repo, is.Branch) + "/" + is.Commit,
		Title: of + " waits until an agent can read it a second time",
		Text:  fmt.Sprintf("%s is read a second time before it is merged, because %s. No agent is there for that, and none could be started: %s. Agenity tries it again, and you need to do nothing.", of, is.Why, strings.TrimSuffix(why, ".")),
	})
}

func (a roundReaders) AsksPerson(repo string, is delivery.Reading) {
	exactly, err := json.Marshal(aReading{repo, is.Branch, is.Commit, is.Ticket})
	if err != nil {
		return
	}
	of := "The work on " + is.Branch
	if is.Ticket > 0 {
		of = fmt.Sprintf("Ticket #%d", is.Ticket)
	}
	a.rt.Puts(foryou.Item{
		Kind: foryou.Approval, Team: planDesk{a.rt}.projectAt(repo), Repo: repo, Ticket: is.Ticket, Key: readingKey(repo, is.Branch), Does: "second-reader", Exactly: exactly,
		Title: of + " waits for you as its second reader",
		Text: fmt.Sprintf("%s is read a second time before it is merged, because %s. No agent is there that does this by your rules and has not worked at it.\n\n"+
			"Read what has changed, and say whether it may be merged. When you give it back, write what is wrong: %s repairs it.", of, is.Why, is.Agent),
		Facts:   []foryou.Fact{{Name: "Branch", Text: is.Branch}, {Name: "Commit", Text: is.Commit}},
		Choices: []string{nothingAgainst, givenBack},
	})
}

func (a roundReaders) TakesBack(repo, branch, why string) {
	a.rt.TakesBack(readingKey(repo, branch), why)
}

func readingKey(repo, branch string) string { return "read/" + repo + "/" + branch }
