package runtime

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/rules"
)

// Who does what in a project (docs/adr/0075): the parts that the rules give to its roles, for the agents that carry them now. So it
// changes at once when the lead gives a role away or a person gives a work to somebody else. The briefings say it, and where Agenity
// decides who may do something it asks here.

const personInRaci = rules.Person

// Raci is the matrix of a project.
type Raci struct {
	Team string      `json:"team"`
	Lead string      `json:"lead,omitempty"`
	Goal string      `json:"goal,omitempty"`
	Who  []RaciAgent `json:"who"`
	Rows []RaciRow   `json:"rows"`
}

// RaciAgent is a column: the person first, then the lead, then the others by age.
type RaciAgent struct {
	Name      string `json:"name"` // "person" for the person
	Program   string `json:"program,omitempty"`
	Model     string `json:"model,omitempty"`
	ModelName string `json:"model_name,omitempty"` // for a person

	ProgramName string `json:"program_name,omitempty"`
	Leads       bool   `json:"leads,omitempty"`
}

// RaciRow is a kind of work: the part of each one, by its name. Who has none is not there.
type RaciRow struct {
	Work  string            `json:"role"` // the phones that are out know it by this word
	Name  string            `json:"name"`
	Parts map[string]string `json:"parts"`
}

// KeepRules gives the runtime what persons have set. Without it all is as shipped.
func (r *Runtime) KeepRules(b *rules.Book) {
	b.Tells(r.rulesChanged)
	r.rules.Store(b)
	r.shipsLimits()
}

// Rules are what persons have set.
func (r *Runtime) Rules() *rules.Book { return r.rules.Load() }

// rulesChanged writes the briefings of a project anew, or of all: a rule holds from the next ticket on, without a restart.
func (r *Runtime) rulesChanged(project string) {
	teams := map[string]bool{}
	if project == "" {
		r.mu.Lock()
		for _, d := range r.desired {
			is, _ := r.standingLocked(d.spec.Name)
			teams[is.Team] = is.Team != ""
		}
		r.mu.Unlock()
	} else {
		teams[project] = true
	}
	for team, is := range teams {
		if is {
			r.fanOutTeamEvent(teamEvent{Kind: "rules", Team: team})
		}
	}
}

// crewLocked are the agents that count in a project: those that work in it now, or come back by themselves. A stopped lead stays
// until another one leads, and when all are stopped, all of them do: a project does not lose its goal, its tickets and its costs
// because nobody works on it at the moment. The lead comes first, then the oldest. The caller holds mu.
func (r *Runtime) crewLocked(team string) []*desired {
	var in, stopped []*desired
	for _, d := range r.desired {
		is, _ := r.standingLocked(d.spec.Name)
		switch {
		case is.Team != team || d.led != "" || KindOf(is.Role) == RoleMemberShepherd:
		case d.state == stateOff || d.stopped:
			stopped = append(stopped, d)
		default:
			in = append(in, d)
		}
	}
	leads := func(d *desired) bool { return d.plan != nil }
	if len(in) == 0 {
		in = stopped
	} else if !slices.ContainsFunc(in, leads) {
		in = append(in, slices.DeleteFunc(stopped, func(d *desired) bool { return !leads(d) })...)
	}
	slices.SortFunc(in, func(a, b *desired) int {
		return cmp.Or(before(leads(a), leads(b)), a.created.Compare(b.created), strings.Compare(a.spec.Name, b.spec.Name))
	})
	return in
}

// RoleColumns are all roles of the library, each as a column of the rules.
func (r *Runtime) RoleColumns() (all []rules.Column) {
	for _, one := range r.roleLibrary() {
		all = append(all, rules.Column{ID: one.ID, Name: one.Name})
	}
	return all
}

// Crew are the agents of a project with the roles that they carry now, as the rules ask for them.
func (r *Runtime) Crew(team string) rules.Crew {
	if team == "" {
		return nil
	}
	var all []string
	for _, one := range r.roleLibrary() {
		all = append(all, one.ID)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var crew rules.Crew
	lead := -1
	for i, d := range r.crewLocked(team) {
		is, _ := r.standingLocked(d.spec.Name)
		leads := lead < 0 && (d.plan != nil || is.Leads())
		if leads {
			lead = i
		}
		roles := r.carriedLocked(d, all)
		if called := strings.Join(r.Rules().Carried([]string{string(is.Role)}), ""); len(roles) == 0 && slices.Contains(all, called) { // it was given none, and is called so in its team
			roles = []string{called}
		}
		crew = append(crew, rules.Column{ID: d.id, Name: d.spec.Name, Roles: roles, Leads: leads})
	}
	if lead >= 0 { // also one that leads without a goal has what nobody else has
		crew[lead].Roles = slices.DeleteFunc(all, func(id string) bool {
			return id != TechLead && slices.ContainsFunc(crew, func(c rules.Column) bool { return !c.Leads && slices.Contains(c.Roles, id) })
		})
	}
	return crew
}

// Raci is the matrix of a team as it is now.
func (r *Runtime) Raci(team string) Raci {
	m := Raci{Team: team, Who: []RaciAgent{{Name: personInRaci}}, Rows: []RaciRow{}}
	r.mu.Lock()
	for _, d := range r.crewLocked(team) {
		leads := d.plan != nil && m.Lead == ""
		if leads {
			m.Lead, m.Goal = d.spec.Name, d.plan.Goal
		}
		model := cmp.Or(d.runsOn, d.spec.StatSheet.ModelTier)
		m.Who = append(m.Who, RaciAgent{Name: d.spec.Name, Program: d.spec.AgentSlug, Model: model, ModelName: modelName(d.spec.AgentSlug, model), ProgramName: programName(d.spec.AgentSlug), Leads: leads})
	}
	r.mu.Unlock()
	crew := r.Crew(team)
	if len(crew) == 0 {
		return m
	}
	for _, row := range r.Rules().Rows(team, crew) {
		parts := map[string]string{}
		if part := row.Part(rules.Person); part != "" {
			parts[personInRaci] = part
		}
		for _, one := range crew {
			if part := row.Part(one.ID); part != "" {
				parts[one.Name] = part
			}
		}
		m.Rows = append(m.Rows, RaciRow{Work: row.Work.ID, Name: row.Work.Name, Parts: parts})
	}
	return m
}

func before(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	}
	return 1
}

// calledIn are columns as somebody reads them: "Ada, Ben and the person", and "nobody". me is "you".
func calledIn(crew rules.Crew, ids []string, me string) string {
	var names []string
	for _, one := range crew {
		if slices.Contains(ids, one.ID) && one.ID == me {
			names = append([]string{"you"}, names...)
		} else if slices.Contains(ids, one.ID) {
			names = append(names, one.Name)
		}
	}
	if slices.Contains(ids, rules.Person) {
		names = append(names, "the person")
	}
	switch last := len(names) - 1; {
	case last < 0:
		return "nobody"
	case last == 0:
		return names[0]
	default:
		return strings.Join(names[:last], ", ") + " and " + names[last]
	}
}

// MayDo says whether an agent may do a kind of work in its project, and who does it there. One that does not belong to a project,
// or that Agenity itself has at work there, is asked nothing here.
func (r *Runtime) MayDo(me Standing, work string) (may bool, who string) {
	crew := r.Crew(me.Team)
	if !slices.ContainsFunc(crew, func(c rules.Column) bool { return c.ID == me.id }) {
		return true, ""
	}
	row := r.Rules().Of(me.Team, crew, work)
	return row.May(me.id), calledIn(crew, row.Doers(), "")
}

// DoneBy is who does a kind of work in a project by the rules, as somebody reads it, "nobody" when no agent is there.
func (r *Runtime) DoneBy(project, work string) string {
	crew := r.Crew(project)
	return calledIn(crew, r.Rules().Of(project, crew, work).Doers(), "")
}

// Has says whether one of these works is an agent's by the rules: it does it, or has the last word.
func (r *Runtime) Has(me Standing, works ...string) bool {
	crew := r.Crew(me.Team)
	return slices.ContainsFunc(works, func(work string) bool { return r.Rules().Of(me.Team, crew, work).Rank(me.id) < 2 })
}

// DoersFirst sorts agents of a project: who does this work by the rules comes first, then who has the last word, then the others as
// they were.
func (r *Runtime) DoersFirst(team, work string, names []string) []string {
	crew := r.Crew(team)
	row, rank := r.Rules().Of(team, crew, work), map[string]int{}
	for _, one := range crew {
		rank[one.Name] = row.Rank(one.ID)
	}
	of := func(name string) int {
		if n, in := rank[name]; in {
			return n
		}
		return 2
	}
	slices.SortStableFunc(names, func(a, b string) int { return of(a) - of(b) })
	return names
}

// WhoDoes is an agent in the project of a lead that does this work and runs now, else the lead itself.
func (r *Runtime) WhoDoes(lead, work string) string {
	is, _ := r.Standing(lead)
	crew := r.Crew(is.Team)
	row := r.Rules().Of(is.Team, crew, work)
	if row.Rank(is.id) == 0 {
		return lead
	}
	for _, one := range crew {
		if now, runs := r.Standing(one.Name); runs && !now.Off && row.Rank(one.ID) == 0 {
			return one.Name
		}
	}
	return lead
}

// whoDoesWhat are the parts of a briefing that follow from the rules. does is what the agent does and with whom. For whoever leads
// it is what a person has set otherwise than it is shipped: the rest stands in what it is for. merges and live are who does that
// when it is somebody else, and "" when the agent may.
func (r *Runtime) whoDoesWhat(spec SpawnSpec) (does, merges, live string) {
	me, _ := r.Standing(spec.Name)
	crew := r.Crew(me.Team)
	if !slices.ContainsFunc(crew, func(c rules.Column) bool { return c.ID == me.id }) {
		return "", "", ""
	}
	var lines []string
	shipped := (*rules.Book)(nil).Rows(me.Team, crew)
	for i, row := range r.Rules().Rows(me.Team, crew) {
		if who := calledIn(crew, row.Doers(), ""); !row.May(me.id) && row.Work.ID == rules.MergeIt {
			merges = who
		} else if !row.May(me.id) && row.Work.ID == rules.PutLive {
			live = who
		}
		if leads := spec.Goal != ""; leads && row.Same(shipped[i]) || !leads && row.Rank(me.id) == 2 {
			continue
		}
		line := fmt.Sprintf("- **%s**: %s.", row.Work.Name, calledIn(crew, row.Doers(), me.id))
		for _, one := range []struct{ says, part string }{{"Asked before", rules.Asked}, {"Told after", rules.Told}} {
			if ids := row.Who(func(part string) bool { return part == one.part }); len(ids) > 0 {
				line += fmt.Sprintf(" %s: %s.", one.says, calledIn(crew, ids, me.id))
			}
		}
		lines = append(lines, line+fmt.Sprintf(" The last word: %s.", calledIn(crew, row.Last(), me.id)))
	}
	if len(lines) == 0 {
		return "", merges, live
	}
	says := "What you do here, and with whom. Ask whoever is asked before, and tell whoever is told after; where two do not agree, the last word counts. The person is reached over whoever leads, and `agenity.list` shows who is there now."
	if spec.Goal != "" {
		says = "The person has set who does this here, and it goes before everything else that you read about it:"
	}
	return says + "\n\n" + strings.Join(lines, "\n") + "\n\n", merges, live
}
