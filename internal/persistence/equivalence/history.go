package equivalence

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

func history(t *testing.T, r persistence.HistoryRepository, log persistence.LedgerRepository) {
	ctx := context.Background()
	at := time.Date(2027, 1, 10, 16, 0, 0, 123456000, time.UTC)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	row := func(id, team, person, words string, ended time.Time) persistence.PastRow {
		return persistence.PastRow{ID: id, Project: "https://git.example.org/" + team, Team: team, Person: person, Kind: "agent",
			Began: at.Add(-time.Hour), Ended: ended, Words: words, Body: []byte(`{"name":"` + id + `"}`), Mark: []byte(`{}`), Steps: []byte{0, 1, 0xff}}
	}
	for _, one := range []persistence.PastRow{
		row("a", "shop", "", "ada #12 the 100% basket", at), row("B", "shop", "maria", "bob", at), row("c", "blog", "maria", "ada_x", at.Add(time.Hour)),
		row("d", "shop", "", "ada", time.Time{}),
	} {
		must(r.KeepPast(ctx, one))
	}
	ids := func(q persistence.PastQuery) string {
		t.Helper()
		all, err := r.FindPast(ctx, q)
		must(err)
		out := ""
		for _, one := range all {
			out += one.ID
			if one.Steps != nil {
				t.Error("a list reads the steps")
			}
		}
		return out
	}
	maria := "maria"
	for what, one := range map[string]struct {
		q    persistence.PastQuery
		want string
	}{
		"those that are over, the last one first": {persistence.PastQuery{}, "caB"},
		"those at work":                            {persistence.PastQuery{Working: true}, "d"},
		"of one project":                           {persistence.PastQuery{Teams: []string{"shop"}}, "aB"},
		"of no project":                            {persistence.PastQuery{Teams: []string{}}, ""},
		"of a person":                              {persistence.PastQuery{Person: &maria}, "cB"},
		"of the first person":                      {persistence.PastQuery{Person: new(string)}, "a"},
		"all words stand in it":                    {persistence.PastQuery{Words: []string{"ada", "bask"}}, "a"},
		"a sign of the database is only that sign": {persistence.PastQuery{Words: []string{"0%"}}, "a"},
		"and so is this one":                       {persistence.PastQuery{Words: []string{"a_"}}, "c"},
		"of another kind":                          {persistence.PastQuery{Kinds: []string{"event"}}, ""},
		"since":                                    {persistence.PastQuery{Since: at.Add(time.Minute)}, "c"},
		"until":                                    {persistence.PastQuery{Until: at.Add(time.Minute)}, "aB"},
		"the next ones":                            {persistence.PastQuery{Before: persistence.Moment{At: at, ID: "a"}}, "B"},
		"only so many":                             {persistence.PastQuery{Limit: 1}, "c"},
	} {
		if got := ids(one.q); got != one.want {
			t.Errorf("%s: %q, not %q", what, got, one.want)
		}
	}
	got, err := r.Past(ctx, "a")
	must(err)
	if want := row("a", "shop", "", "", at); got == nil || !reflect.DeepEqual(*got, want) {
		t.Errorf("one with its steps: %+v", got)
	}
	if got, err := r.Past(ctx, "nobody"); err != nil || got != nil {
		t.Errorf("one that never was: %+v, %v", got, err)
	}
	next := row("a", "shop", "", "ada", at)
	next.Body, next.Steps = []byte(`{"name":"new"}`), nil
	must(r.KeepPast(ctx, next))
	if got, _ = r.Past(ctx, "a"); string(got.Body) != string(next.Body) || len(got.Steps) != 3 {
		t.Errorf("a row without steps takes them away: %+v", got)
	}
	agentsBefore, stepsBefore, _, err := r.HistorySize(ctx)
	must(err)
	must(r.KeepPast(ctx, row("size", "elsewhere", "", "", at)))
	if agents, steps, _, err := r.HistorySize(ctx); err != nil || agents != agentsBefore+1 || steps != stepsBefore+3 {
		t.Errorf("one more with 3 bytes of steps: %d agents and %d bytes, were %d and %d, %v", agents, steps, agentsBefore, stepsBefore, err)
	}
	people, err := r.PeopleOfPast(ctx, []string{"shop"})
	must(err)
	if !reflect.DeepEqual(people, []string{"", "maria"}) {
		t.Errorf("the people of a project: %q", people)
	}

	act := func(id, team, who, kind, words string, at time.Time) persistence.ActRow {
		return persistence.ActRow{ID: id, At: at, Project: "p", Team: team, Kind: kind, Who: who, Words: words, Body: []byte(`{"does":"` + id + `"}`)}
	}
	must(r.AddActs(ctx, act("1", "shop", "person:", "agents", "started ada", at), act("2", "shop", "agent:ada", "people", "gave", at.Add(time.Second)), act("3", "", "person:maria", "settings", "ada", at)))
	must(r.AddActs(ctx, act("1", "shop", "person:maria", "agents", "another", at)))
	acts := func(q persistence.ActQuery) string {
		t.Helper()
		all, err := r.Acts(ctx, q)
		must(err)
		out := ""
		for _, one := range all {
			out += one.ID
		}
		return out
	}
	for what, one := range map[string]struct {
		q    persistence.ActQuery
		want string
	}{
		"all, the newest first":      {persistence.ActQuery{}, "231"},
		"of one project":             {persistence.ActQuery{Teams: []string{"shop"}}, "21"},
		"of nobody":                  {persistence.ActQuery{Teams: []string{}}, ""},
		"of one, and their own":      {persistence.ActQuery{Teams: []string{"shop"}, Own: "person:maria"}, "231"},
		"of one, with no other's":    {persistence.ActQuery{Teams: []string{"shop"}, Own: "person:"}, "21"},
		"their own alone":            {persistence.ActQuery{Teams: []string{}, Own: "person:maria"}, "3"},
		"what stands there stays":    {persistence.ActQuery{Who: "person:"}, "1"},
		"of a kind and with a word":  {persistence.ActQuery{Kinds: []string{"agents", "settings"}, Words: []string{"ada"}}, "31"},
		"behind a moment, a few":     {persistence.ActQuery{Before: persistence.Moment{At: at.Add(time.Second), ID: "2"}, Limit: 1}, "3"},
		"between two times":          {persistence.ActQuery{Since: at, Until: at.Add(time.Second)}, "31"},
		"with a word that is not it": {persistence.ActQuery{Words: []string{"ada", "gave"}}, ""},
	} {
		if got := acts(one.q); got != one.want {
			t.Errorf("records, %s: %q, not %q", what, got, one.want)
		}
	}
	must(r.AddActs(ctx, act("4", "gone", "person:", "agents", "removed", at)))
	places, err := r.PlacesOfPast(ctx)
	must(err)
	for _, want := range []persistence.PlaceOfPast{{Team: "shop", Project: row("a", "shop", "", "", at).Project}, {Team: "gone"}} { // of the last there are only records
		if !slices.Contains(places, want) {
			t.Errorf("the projects are %v, without %v", places, want)
		}
	}
	all, err := r.Acts(ctx, persistence.ActQuery{Who: "person:"})
	must(err)
	if last := all[len(all)-1]; !reflect.DeepEqual(last.Body, []byte(`{"does":"1"}`)) || !last.At.Equal(at) {
		t.Errorf("a record that comes back: %+v", last)
	}

	event := func(id, project, kind, who string, ticket int, at time.Time) persistence.LedgerRow {
		return persistence.LedgerRow{ID: id, At: at, Learned: at, Project: project, Ticket: ticket, Kind: kind, Who: []byte(who), Data: []byte(`{}`)}
	}
	must(log.Append(ctx, []persistence.LedgerRow{
		event("h1", "log", "ticket.created", `{"person":true}`, 1, at), event("h2", "log", "ticket.closed", `{"agent":"Ada"}`, 2, at.Add(time.Millisecond)),
		event("h3", "log", "tokens", `{"agent":"Ada"}`, 2, at.Add(time.Second)), event("H4", "log", "ticket.created", `{"agent":"bob","model":"x"}`, 3, at), event("h5", "log2", "ticket.created", `{}`, 1, at),
	}))
	kinds := []string{"ticket.created", "ticket.closed"}
	logged := func(q persistence.LoggedQuery) (out []string) {
		t.Helper()
		if q.Projects == nil {
			q.Projects = []string{"log"}
		}
		if q.Kinds == nil {
			q.Kinds = kinds
		}
		all, err := r.Logged(ctx, q)
		must(err)
		for _, one := range all {
			out = append(out, one.ID)
			if !json.Valid(one.Who) {
				t.Errorf("who it was: %s", one.Who)
			}
		}
		return out
	}
	for what, one := range map[string]struct {
		q    persistence.LoggedQuery
		want []string
	}{
		"the newest first, only these kinds": {persistence.LoggedQuery{}, []string{"h2", "h1", "H4"}},
		"of two projects":                    {persistence.LoggedQuery{Projects: []string{"log", "log2"}}, []string{"h2", "h5", "h1", "H4"}},
		"of an agent":                        {persistence.LoggedQuery{Agent: "Ada"}, []string{"h2"}},
		"of a person":                        {persistence.LoggedQuery{Person: true}, []string{"h1"}},
		"by the name of an agent":            {persistence.LoggedQuery{Words: []persistence.LoggedWord{{Word: "ada"}}}, []string{"h2"}},
		"by a word of its kind or ticket":    {persistence.LoggedQuery{Words: []persistence.LoggedWord{{Word: "x9", Kinds: []string{"ticket.closed"}, Tickets: []int{3}}}}, []string{"h2", "H4"}},
		"behind a moment":                    {persistence.LoggedQuery{Before: persistence.Moment{At: at, ID: "h1"}, Limit: 5}, []string{"H4"}},
		"since and until":                    {persistence.LoggedQuery{Since: at.Add(time.Microsecond), Until: at.Add(time.Second)}, []string{"h2"}},
	} {
		if got := logged(one.q); !slices.Equal(got, one.want) {
			t.Errorf("the ledger, %s: %q, not %q", what, got, one.want)
		}
	}

	must(r.TeamIsCalled(ctx, "shop", "store"))
	if got := ids(persistence.PastQuery{Teams: []string{"store"}}) + acts(persistence.ActQuery{Teams: []string{"store"}}); got != "aB21" {
		t.Errorf("a project with a new name: %q", got)
	}
}
