package runtime

import (
	"cmp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/roles"
)

// Who does what in a project (docs/adr/0015): a RACI matrix, made each time from what the
// agents carry now. So it changes at once when the lead gives a role away or gets it back.

// The parts that somebody has in a role, as the matrix writes them.
const (
	partDoes     = "R" // responsible: does the work
	partAnswers  = "A" // accountable: has the last word. One for each role
	partBoth     = "AR"
	partIsAsked  = "C" // consulted: is asked before
	partIsTold   = "I" // informed: hears of it afterwards
	personInRaci = "person"
)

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

// RaciRow is a role: the part of each one, by its name. Who has none is not there.
type RaciRow struct {
	Role  string            `json:"role"`
	Name  string            `json:"name"`
	What  string            `json:"what,omitempty"`
	Parts map[string]string `json:"parts"`
}

// Raci is the matrix of a team: of the agents that work in it now, or come back by themselves. A stopped
// lead stays in it until another one leads, and when all are stopped, all of them do: a project does not
// lose its goal, its tickets and its costs because nobody works on it at the moment.
func (r *Runtime) Raci(team string) Raci {
	library := r.roleLibrary()
	var all []string
	for _, one := range library {
		all = append(all, one.ID)
	}
	m := Raci{Team: team, Who: []RaciAgent{{Name: personInRaci}}, Rows: []RaciRow{}}
	carries := map[string][]string{}
	r.mu.Lock()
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
	for _, d := range in {
		carries[d.spec.Name] = r.carriedLocked(d, all)
	}
	slices.SortFunc(in, func(a, b *desired) int {
		return cmp.Or(before(a.plan != nil, b.plan != nil), a.created.Compare(b.created), strings.Compare(a.spec.Name, b.spec.Name))
	})
	for _, d := range in {
		leads := d.plan != nil && m.Lead == ""
		if leads {
			m.Lead, m.Goal = d.spec.Name, d.plan.Goal
		}
		model := cmp.Or(d.runsOn, d.spec.StatSheet.ModelTier)
		m.Who = append(m.Who, RaciAgent{Name: d.spec.Name, Program: d.spec.AgentSlug, Model: model, ModelName: modelName(d.spec.AgentSlug, model), ProgramName: programName(d.spec.AgentSlug), Leads: leads})
	}
	r.mu.Unlock()
	for _, role := range library {
		if row := raciRow(role, m, carries); len(row.Parts) > 1 || m.Lead != "" {
			m.Rows = append(m.Rows, row)
		}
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

func raciRow(role roles.Role, m Raci, carries map[string][]string) RaciRow {
	row := RaciRow{Role: role.ID, Name: role.Name, What: role.Description, Parts: map[string]string{}}
	have := func(id string) (names []string) { // who carries it, in the order of the columns
		if id == roles.Person {
			return []string{personInRaci}
		}
		for _, a := range m.Who[1:] {
			if slices.Contains(carries[a.Name], id) {
				names = append(names, a.Name)
			}
		}
		return names
	}
	give := func(name, part string) { // who has a stronger part keeps it
		if row.Parts[name] == "" {
			row.Parts[name] = part
		}
	}
	// What is built is the person's to say. For all else the lead has the last word, and where
	// there is none the person has it.
	last := cmp.Or(m.Lead, personInRaci)
	if role.ID == "product-owner" {
		last = personInRaci
	}
	give(last, partAnswers)
	for _, name := range have(role.ID) {
		if name == last {
			row.Parts[name] = partBoth
		} else {
			give(name, partDoes)
		}
	}
	for _, id := range role.Asks {
		for _, name := range have(id) {
			give(name, partIsAsked)
		}
	}
	for _, id := range role.Tells {
		for _, name := range have(id) {
			give(name, partIsTold)
		}
	}
	return row
}
