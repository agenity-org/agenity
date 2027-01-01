package rules

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"
)

// Who does what: a RACI matrix of the kinds of work and the roles, which the agents are told and by which Agenity decides who may
// do something. In a project the columns are its agents, each with the parts of the roles that it carries.

// WhoDoesWhat is the area of these rules. The key of one is work/role, in a project also work/@agent.
const WhoDoesWhat = "who-does-what"

// The parts that somebody can have in a work, and "" for none.
const (
	Does  = "R"  // responsible: does it
	Last  = "A"  // accountable: has the last word. Always exactly one
	Both  = "AR" // does it and has the last word
	Asked = "C"  // consulted: is asked before
	Told  = "I"  // informed: hears of it after
)

// Person is the column of the person.
const Person = "person"

// The kinds of work where Agenity itself asks the matrix.
const (
	WriteStories = "stories"
	PutInOrder   = "order"
	CountPoints  = "points"
	TestFirst    = "test"
	LookAtIt     = "look"
	ReadAgain    = "read"
	MergeIt      = "merge"
	PutLive      = "live"
)

// Work is a kind of work, with the parts that the roles have in it as shipped.
type Work struct {
	ID, Name string
	shipped  map[string]string
}

// OnlyAPerson says whether the last word stays with the person: nothing goes live without their yes (docs/adr/0059).
func (w Work) OnlyAPerson() bool { return w.ID == PutLive }

// Works are all of them, in the order in which a ticket meets them.
var Works = []Work{
	{WriteStories, "Write the stories", map[string]string{Person: Last, "product-owner": Does, "architect": Told, "tech-lead": Asked, "scrum-master": Told, "finance-manager": Asked, "qa-engineer": Asked}},
	{PutInOrder, "Put them in order", map[string]string{Person: Last, "product-owner": Does, "tech-lead": Asked, "scrum-master": Told, "finance-manager": Asked}},
	{CountPoints, "Count the points", map[string]string{"product-owner": Asked, "architect": Does, "tech-lead": Last, "scrum-master": Told, "frontend-developer": Does, "backend-developer": Does, "qa-engineer": Does}},
	{"shape", "Decide the shape", map[string]string{Person: Told, "product-owner": Asked, "architect": Both, "tech-lead": Asked, "frontend-developer": Asked, "backend-developer": Asked, "devops-sre": Told, "security-engineer": Asked, "code-reviewer": Told}},
	{TestFirst, "Write the test first", map[string]string{"product-owner": Asked, "tech-lead": Last, "frontend-developer": Told, "backend-developer": Told, "qa-engineer": Does}},
	{"code", "Write the code", map[string]string{"architect": Asked, "tech-lead": Last, "frontend-developer": Does, "backend-developer": Does, "qa-engineer": Told, "code-reviewer": Told}},
	{LookAtIt, "Use it as a user would", map[string]string{"product-owner": Told, "tech-lead": Last, "frontend-developer": Asked, "qa-engineer": Does}},
	{"holes", "Look for holes", map[string]string{"tech-lead": Last, "backend-developer": Told, "devops-sre": Asked, "security-engineer": Does, "code-reviewer": Told}},
	{ReadAgain, "Read it a second time", map[string]string{"architect": Asked, "tech-lead": Last, "frontend-developer": Told, "backend-developer": Told, "code-reviewer": Does}},
	{MergeIt, "Merge it", map[string]string{"tech-lead": Both, "scrum-master": Told, "devops-sre": Told, "qa-engineer": Asked, "code-reviewer": Asked}},
	{PutLive, "Put it live", map[string]string{Person: Last, "product-owner": Told, "tech-lead": Asked, "scrum-master": Told, "devops-sre": Does, "security-engineer": Asked}},
	{"money", "Spend more than planned", map[string]string{Person: Last, "tech-lead": Asked, "scrum-master": Told, "finance-manager": Does}},
	{"report", "Tell you what happened", map[string]string{Person: Told, "product-owner": Told, "tech-lead": Last, "scrum-master": Does, "finance-manager": Asked}},
}

func workOf(id string) (Work, bool) {
	i := slices.IndexFunc(Works, func(w Work) bool { return w.ID == id })
	if i < 0 {
		return Work{}, false
	}
	return Works[i], true
}

// Column is an agent of a project with the roles that it carries now. Its ID stays when it gets another name.
type Column struct {
	ID    string
	Name  string
	Roles []string
	Leads bool
}

// Crew are the agents of a project: the one that leads first, then the oldest. Without any the matrix is that of the roles.
type Crew []Column

func agentKey(id string) string { return "@" + id }

// Cell is the part of one column in one work.
type Cell struct {
	Part string
	Base string // what it is without what was set here
	Own  *Rule  // what was set here, nil when it is as in Base
}

// Row is a work with the parts of all, by the ID of the column: Person, a role or an agent. Who has none is not there, but when
// somebody has set that.
type Row struct {
	Work  Work
	Cells map[string]Cell
	// Nobody is true when the agent that it falls to is not there: nobody carries a role that does this, and nobody leads.
	Nobody bool
}

func hasLast(part string) bool { return strings.Contains(part, Last) }
func hasDoes(part string) bool { return strings.Contains(part, Does) }

// withLast is a part with the last word, and withoutLast what is left of one: who did nothing else hears of it from then on.
func withLast(part string) string {
	if hasDoes(part) {
		return Both
	}
	return Last
}

func withoutLast(part string) string {
	switch part {
	case Both:
		return Does
	case Last:
		return Told
	}
	return part
}

// settles lets exactly one have the last word: of several the first in order that was set here, else the one that had it before,
// and without any that one. It returns who it is.
func settles(row map[string]string, order []string, here func(string) bool, before string) string {
	var have []string
	for _, id := range order {
		if hasLast(row[id]) {
			have = append(have, id)
		}
	}
	is := before
	if i := slices.IndexFunc(have, here); i >= 0 {
		is = have[i]
	} else if len(have) > 0 && !slices.Contains(have, before) {
		is = have[0]
	}
	for _, id := range have {
		if id != is {
			row[id] = withoutLast(row[id])
		}
	}
	row[is] = withLast(row[is])
	return is
}

// ofRoles are the parts of the roles in a work, up to one layer: "" is the organization, and with a project that one over it. as
// is whose own rules in the project do not count.
func (b *Book) ofRoles(w Work, layers []string, as string) map[string]string {
	row, heirs := map[string]string{}, b.heirs()
	for id, part := range w.shipped {
		if heir, gone := heirs[id]; gone {
			id = heir
		}
		if id != "" {
			row[id] = mix([]string{row[id], part})
		}
	}
	last := settles(row, slices.Sorted(maps.Keys(row)), func(string) bool { return false }, Person)
	for _, project := range layers {
		own, here := b.ofWork(project, w.ID), map[string]bool{}
		for id, one := range own {
			if id == as && project != "" || strings.HasPrefix(id, "@") {
				continue
			}
			part := one.Value
			if heir, gone := heirs[id]; gone { // who took over has it, unless a person has said what that one does
				if _, said := own[heir]; said || heir == "" {
					continue
				}
				id, part = heir, mix([]string{row[heir], part})
			}
			row[id], here[id] = part, here[id] || hasLast(one.Value)
		}
		last = settles(row, slices.Sorted(maps.Keys(row)), func(id string) bool { return here[id] }, last)
	}
	return row
}

// ofWork are the rules of one layer for a work, by the column.
func (b *Book) ofWork(project, work string) map[string]Rule {
	all := map[string]Rule{}
	for key, one := range b.own(WhoDoesWhat, project) {
		if of, id, is := strings.Cut(key, "/"); is && of == work {
			all[id] = one
		}
	}
	return all
}

var stronger = []string{Both, Last, Does, Asked, Told, ""}

// mix is the part of an agent that carries several roles.
func mix(parts []string) string {
	does, last := slices.ContainsFunc(parts, hasDoes), slices.ContainsFunc(parts, hasLast)
	switch {
	case does && last:
		return Both
	case len(parts) == 0:
		return ""
	}
	return slices.MinFunc(parts, func(a, b string) int { return slices.Index(stronger, a) - slices.Index(stronger, b) })
}

// row is one work as it holds now, by the keys of the columns.
func (b *Book) row(project string, crew Crew, w Work) Row {
	layers := []string{""}
	if project != "" {
		layers = append(layers, project)
	}
	base, is, own := map[string]string{}, map[string]string{}, b.ofWork(project, w.ID)
	r := Row{Work: w, Cells: map[string]Cell{}}
	order := []string{Person}
	if len(crew) == 0 {
		base, is = b.ofRoles(w, layers[:len(layers)-1], ""), b.ofRoles(w, layers, "")
		maps.DeleteFunc(own, func(id string, _ Rule) bool { return strings.HasPrefix(id, "@") })
	} else {
		roles := b.ofRoles(w, layers, Person)
		base[Person] = roles[Person]
		for _, one := range crew {
			var parts []string
			for _, role := range one.Roles {
				parts = append(parts, roles[role])
			}
			order, base[agentKey(one.ID)] = append(order, agentKey(one.ID)), mix(parts)
		}
		lead := slices.IndexFunc(crew, func(c Column) bool { return c.Leads })
		falls := Person // to whom the last word comes when nobody carries its role
		if lead >= 0 {
			falls = agentKey(crew[lead].ID)
		}
		settles(base, order, func(string) bool { return false }, falls)
		r.Nobody = lead < 0 && !slices.ContainsFunc(order[1:], func(id string) bool { return hasDoes(base[id]) || hasLast(base[id]) })
		is = maps.Clone(base)
		maps.DeleteFunc(own, func(id string, _ Rule) bool { return !slices.Contains(order, id) })
		for id, one := range own {
			is[id] = one.Value
		}
		before := order[slices.IndexFunc(order, func(id string) bool { return hasLast(base[id]) })]
		settles(is, order, func(id string) bool { return hasLast(own[id].Value) }, before)
	}
	for id, part := range is {
		cell := Cell{Part: part, Base: base[id]}
		if one, set := own[id]; set {
			cell.Own = &one
		}
		if part != "" || cell.Base != "" || cell.Own != nil {
			r.Cells[strings.TrimPrefix(id, "@")] = cell
		}
	}
	return r
}

// Rows are all works as they hold in a project, or with "" in the organization.
func (b *Book) Rows(project string, crew Crew) (all []Row) {
	for _, w := range Works {
		all = append(all, b.row(project, crew, w))
	}
	return all
}

// Of is one of them. One that there is not has no cells.
func (b *Book) Of(project string, crew Crew, work string) Row {
	w, is := workOf(work)
	if !is {
		return Row{}
	}
	return b.row(project, crew, w)
}

// Part is that of one column.
func (r Row) Part(id string) string { return r.Cells[id].Part }

// Rank is 0 for who does the work, 1 for who only has the last word, and 2 for all others.
func (r Row) Rank(id string) int {
	switch part := r.Part(id); {
	case hasDoes(part):
		return 0
	case hasLast(part):
		return 1
	}
	return 2
}

// Last is who has the last word: always one.
func (r Row) Last() []string { return r.Who(hasLast) }

// Same says whether everybody has the same part in both.
func (r Row) Same(as Row) bool {
	for _, two := range [][2]Row{{r, as}, {as, r}} {
		for id, one := range two[0].Cells {
			if one.Part != two[1].Part(id) {
				return false
			}
		}
	}
	return true
}

// Who are those with a part that is, in no order.
func (r Row) Who(is func(part string) bool) (ids []string) {
	for id, one := range r.Cells {
		if one.Part != "" && is(one.Part) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// Doers are those who do the work: who does it, and where nobody does, who has the last word.
func (r Row) Doers() []string {
	if all := r.Who(hasDoes); len(all) > 0 {
		return all
	}
	return r.Who(hasLast)
}

// May says whether an agent may do this: who does it may, and who has the last word. Where nobody has it to do and nobody leads,
// everybody may, unless a person has said that it is theirs.
func (r Row) May(id string) bool {
	part := r.Part(id)
	if hasDoes(part) || hasLast(part) {
		return true
	}
	person := r.Cells[Person]
	theirs := hasDoes(person.Part) || hasLast(person.Part) && person.Own != nil
	others := r.Who(func(part string) bool { return hasDoes(part) || hasLast(part) })
	return r.Nobody && !theirs && !slices.ContainsFunc(others, func(has string) bool { return has != Person })
}

// needsAnother is the answer to whoever takes the last word away without saying who has it then.
const needsAnother = Refusal("One always has the last word. Say who has it then.")

// Give sets the part of one column in a work, for a project or with "" for the organization. id is Person, a role or the ID of an
// agent of crew. Whoever gets the last word takes it from whoever had it. When it is taken away, last says who has it then.
func (b *Book) Give(ctx context.Context, by, project string, crew Crew, work, id, part, last string) error {
	w, is := workOf(work)
	switch {
	case !is:
		return Refusal("There is no such work.")
	case part != "" && !slices.Contains(stronger, part):
		return Refusal("There is no such part.")
	case len(crew) > 0 && project == "":
		return Refusal("The agents are those of a project. Say of which.")
	case last == id:
		last = ""
	}
	column := func(id string) (string, bool) {
		if id == Person || len(crew) == 0 {
			return id, id != "" && !strings.ContainsAny(id, "/@")
		}
		return agentKey(id), slices.ContainsFunc(crew, func(c Column) bool { return c.ID == id })
	}
	key, known := column(id)
	other, knows := column(last)
	if !known || last != "" && !knows {
		return Refusal("There is nobody of this name in the table now. Load the page again.")
	}
	if w.OnlyAPerson() && (hasLast(part) && id != Person || last != "" && last != Person) {
		return Refusal("Nothing goes live without the yes of a person, so the last word stays with you.")
	}
	b.turn.Lock()
	defer b.turn.Unlock()
	row := b.row(project, crew, w)
	now := func(key string) Cell { return row.Cells[strings.TrimPrefix(key, "@")] }
	holder, _ := column(row.Who(hasLast)[0])
	want := map[string]string{key: part}
	switch {
	case hasLast(part) && holder != key:
		if want[holder] = withoutLast(now(holder).Part); !hasLast(now(holder).Base) {
			want[holder] = now(holder).Base // it has the part that it had before it got the last word
		}
	case !hasLast(part) && holder == key:
		if w.OnlyAPerson() {
			return Refusal("Nothing goes live without the yes of a person, so the last word stays with you.")
		}
		if last == "" {
			return needsAnother
		}
		want[other] = withLast(now(other).Part)
	}
	set, gone := map[string]Rule{}, []string{}
	for id, value := range want {
		at := work + "/" + id
		if was := now(id); value == was.Base && was.Own != nil {
			gone = append(gone, at)
		} else if value != was.Part {
			shipped := w.shipped[id]
			if strings.HasPrefix(id, "@") {
				shipped = was.Base
			}
			set[at] = Rule{Value: value, Was: was.Part, Shipped: shipped, By: by, At: b.now().UTC().Truncate(time.Millisecond)}
		}
	}
	return b.write(ctx, WhoDoesWhat, project, set, gone)
}

// Back takes away what was set for one column in a work, and with a work of "" all of the layer. The last word goes back with both
// ends: whoever had it before has it again.
func (b *Book) Back(ctx context.Context, project string, crew Crew, work, id string) error {
	b.turn.Lock()
	defer b.turn.Unlock()
	var gone []string
	if work == "" {
		for key := range b.own(WhoDoesWhat, project) {
			gone = append(gone, key)
		}
		return b.write(ctx, WhoDoesWhat, project, nil, gone)
	}
	w, is := workOf(work)
	if !is {
		return Refusal("There is no such work.")
	}
	row := b.row(project, crew, w)
	moved := func(c Cell) bool { return c.Own != nil && hasLast(c.Own.Value) != hasLast(c.Base) }
	for at, one := range row.Cells {
		if at == id && one.Own != nil || moved(row.Cells[id]) && moved(one) {
			if len(crew) > 0 && at != Person {
				at = agentKey(at)
			}
			gone = append(gone, work+"/"+at)
		}
	}
	return b.write(ctx, WhoDoesWhat, project, nil, gone)
}

// Set is how many cells were set for a project, or with "" for the organization. Those of an agent or a role that is gone do not
// count.
func (b *Book) Set(project string, crew Crew) (n int) {
	heirs := b.heirs()
	for key := range b.own(WhoDoesWhat, project) {
		_, id, _ := strings.Cut(key, "/")
		if _, removed := heirs[id]; removed {
			continue
		}
		if gone, agent := strings.CutPrefix(id, "@"); !agent || slices.ContainsFunc(crew, func(c Column) bool { return c.ID == gone }) {
			n++
		}
	}
	return n
}
