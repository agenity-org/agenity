package cmd

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// brakeDesk asks the person what becomes of a ticket that goes round in circles, or that has used far more than usual
// (docs/adr/0070), and tells whoever leads what they have said.
type brakeDesk struct {
	rt   *runtime.Runtime
	tell func(agent, text string) error
}

// The answers. The first one lets it go on.
const (
	goOnWithIt  = "Let it go on"
	cutItSmall  = "Cut it smaller"
	stopTheWork = "Stop it"
)

// aBrake is what comes back with the answer.
type aBrake struct {
	Repo  string `json:"repo"`
	Of    string `json:"of"` // see delivery.Halted
	Agent string `json:"agent"`
}

// keepsBrakes lets the person hear of such tickets, and their answers count. rounds is nil when nothing is checked here.
func keepsBrakes(rt *runtime.Runtime, tell func(agent, text string) error, scribe *board.Scribe, rounds *delivery.Rounds) {
	d := brakeDesk{rt, tell}
	goesOn := func(context.Context, string, string, string, bool, string, string) error { return delivery.ErrGoes }
	if rounds != nil {
		goesOn = rounds.GoesOn
	}
	rt.WhenSaid("brake", d.said(goesOn))
	scribe.OnCostly(d.costly)
}

func (d brakeDesk) said(goesOn func(ctx context.Context, repo, of, by string, person bool, why, to string) error) runtime.AfterAnswer {
	return func(ctx context.Context, i foryou.Item) error {
		var b aBrake
		if err := json.Unmarshal(i.Exactly, &b); err != nil {
			return fmt.Errorf("nobody can tell which ticket that is: %w", err)
		}
		_, words, _ := strings.Cut(i.Said, "\n") // after the choice
		if i.Agreed() {
			if err := goesOn(ctx, b.Repo, b.Of, "the person", true, cmp.Or(words, "Go on."), ""); !errors.Is(err, delivery.ErrGoes) {
				return err
			}
			return nil // it was never stopped, or somebody was faster
		}
		what := "The person wants " + calledHere(b.Of) + " cut smaller. Write the pieces with agenity.write_ticket, each with a branch of its own, and take this one away with dropped, which says where it went."
		if slices.Contains(i.Chose, stopTheWork) {
			what = "The person wants no more work at " + calledHere(b.Of) + ". Tell whoever works at it to stop, and put it aside: agenity.write_ticket with the column parked, or with dropped when nobody wants it any more."
		}
		if words != "" {
			what += " They say: " + words
		}
		return d.tell(d.leadOf(b.Agent), what)
	}
}

// Stops is delivery.Desk.
func (d brakeDesk) Stops(is delivery.Halted) {
	last := is.First[len(is.First)-1]
	facts := []foryou.Fact{}
	for n, one := range is.First {
		facts = append(facts, foryou.Fact{Name: fmt.Sprintf("Round %d", is.Reds-len(is.First)+n+1), Text: one.Step + ": " + one.First})
	}
	for _, w := range is.Went {
		facts = append(facts, foryou.Fact{Name: "It went on before", Text: w.By + ": " + w.Why})
	}
	d.asks("circle", aBrake{is.Repo, is.Of, is.Agent}, foryou.Item{
		Title: capitalised(calledHere(is.Of)) + " goes round in circles",
		Text:  fmt.Sprintf("%d checks in a row were red, the last one at %s. Nothing more is checked for it until you say how it goes on. With yes it gets two more.", is.Reds, last.Step),
		Facts: facts,
	})
}

// Goes is delivery.Desk.
func (d brakeDesk) Goes(repo, of, why string) { d.rt.TakesBack(brakeKey("circle", repo, of), why) }

// costly hears of a ticket that has used far more than usual. Nothing is stopped for that.
func (d brakeDesk) costly(repo string, is ledger.Costly) {
	of := strconv.Itoa(is.Number)
	agent := cmp.Or(d.rt.TicketHolders(repo)[is.Number], is.Who)
	used := fmt.Sprintf("has used %s, %s as many as a proven ticket of %s usually does here (%s). %s of that went into repairing what had come back, and %s were read again.",
		tokens(is.Used), times(is.Used, is.Usual), points(is.Points), number(is.Usual), capitalised(number(is.Repairing)), number(is.Again))
	if slices.Contains(is.Steps, ledger.TimesLead) && agent != "" {
		text := fmt.Sprintf("Ticket #%s %s Nothing was stopped. Look why before it goes on, and choose:"+
			"\n- Cut it smaller: write the pieces with agenity.write_ticket, each with a branch of its own, and take this one away with dropped."+
			"\n- Give it to another agent, or to one with another model (agenity.spawn): agenity.write_ticket with number %s and agent."+
			"\n- Let it go on, when it is nearly there: then you do nothing."+
			"\nYou hear this once. At %d times the person decides.", of, used, of, ledger.TimesPerson)
		if err := d.tell(d.leadOf(agent), text); err != nil {
			fmt.Fprintf(os.Stderr, "ledger: nobody hears what ticket #%s of %s has used: %v\n", of, repo, err)
		}
	}
	if slices.Contains(is.Steps, ledger.TimesPerson) {
		d.asks("costly", aBrake{repo, of, agent}, foryou.Item{
			Title: "Ticket #" + of + " uses far more than usual",
			Text:  "It " + used + " It goes on while you decide.",
		})
	}
}

func (d brakeDesk) asks(what string, b aBrake, i foryou.Item) {
	exactly, err := json.Marshal(b)
	if err != nil {
		return
	}
	i.Kind, i.Team, i.Repo, i.Key, i.Does, i.Exactly = foryou.Approval, planDesk{d.rt}.projectAt(b.Repo), b.Repo, brakeKey(what, b.Repo, b.Of), "brake", exactly
	i.Ticket, _ = strconv.Atoi(b.Of)
	i.Choices = []string{goOnWithIt, cutItSmall, stopTheWork}
	d.rt.Puts(i)
}

// leadOf is who hears it: the lead of an agent, or itself where nobody leads it.
func (d brakeDesk) leadOf(agent string) string { return cmp.Or(d.rt.LeadOf(agent), agent) }

func brakeKey(what, repo, of string) string { return what + "/" + repo + "/" + of }

func calledHere(of string) string {
	if branch, is := strings.CutPrefix(of, "refs/heads/"); is {
		return "the work on " + branch
	}
	return "ticket #" + of
}

func capitalised(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

func tokens(n int64) string { return number(n) + " tokens" }

// number is short enough to be read: 3.2 million, 850 thousand.
func number(n int64) string {
	switch {
	case n >= 999_500:
		return strings.TrimSuffix(strconv.FormatFloat(float64(n)/1e6, 'f', 1, 64), ".0") + " million"
	case n >= 1000:
		return fmt.Sprintf("%d thousand", (n+500)/1000)
	case n == 0:
		return "none"
	}
	return strconv.FormatInt(n, 10)
}

func times(n, of int64) string {
	return strings.TrimSuffix(strconv.FormatFloat(float64(n*10/of)/10, 'f', 1, 64), ".0") + " times"
}
