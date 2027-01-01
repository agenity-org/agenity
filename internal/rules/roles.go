package rules

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/roles"
)

// The roles of the agents (docs/adr/0079): those that Agenity brings, as a person has changed them, and those that a person has
// made. A text or a skill can be another one in a project. Nothing is thrown away: a role that was removed has a rule that says so
// and who took over, and with that rule taken back it is there again, with its parts and with the agents that carried it.

// InRoles is the area of these rules, with keys role/field. InSkills has the skills that come with a role: role/skill, "yes" or "no".
const (
	InRoles  = "roles"
	InSkills = "skills"
)

// The fields of a role. Only a role of a person has Kind, and Removed has who took over, or Nobody.
const (
	RoleName  = "name"
	RoleWhat  = "what"  // what it answers for, in one line
	RoleText  = "text"  // what an agent with it reads
	RoleModel = "model" // what an agent with it thinks with: BySize, or a program and a model with a space between them
	RoleKind  = "kind"
	Removed   = "removed"

	BySize = "size" // whoever starts the agent chooses, by the size of the ticket

	Nobody    = "-"
	AllSkills = "skills" // no field: what goes back when all skills do
)

// Leading is the role that there always is: each project has somebody who leads.
const Leading = "tech-lead"

const (
	mostName, mostWhat, mostText = 60, 160, 4000
	yes, no                      = "yes", "no"
)

func inRole(role, field string) string { return role + "/" + field }

// Setting is a field or a skill of a role that was changed in a layer.
type Setting struct {
	Is, Base string // what holds, and what does without the change
	Rule
}

// RoleIn is a role as it holds in a layer, with what was changed there.
type RoleIn struct {
	roles.Role
	Model  string             // see RoleModel
	Own    bool               // a person has made it
	Set    map[string]Setting // by the field
	Skills map[string]Setting // by the skill
	Gone   *Rule              // it was removed, and by whom
	Heir   string             // who took over, "" for nobody
}

// rolesBelow are all roles without what the last layer has changed in them, also those that were removed. A role of a person is in them
// with its kind alone as long as no layer below has it.
func (b *Book) rolesBelow(project string) []RoleIn {
	all := []RoleIn{}
	if project != "" {
		for _, one := range b.RolesIn("") {
			one.Set, one.Skills = map[string]Setting{}, map[string]Setting{}
			all = append(all, one)
		}
		return all
	}
	for _, one := range roles.Shipped() {
		all = append(all, RoleIn{Role: one, Model: BySize, Set: map[string]Setting{}, Skills: map[string]Setting{}})
	}
	var own []RoleIn
	for key, rule := range b.own(InRoles, "") {
		id, field, _ := strings.Cut(key, "/")
		if field == RoleKind {
			own = append(own, RoleIn{Own: true, Model: BySize, Set: map[string]Setting{}, Skills: map[string]Setting{}, Role: roles.Role{
				ID: id, Source: id, Icon: "Sparkles", Category: rule.Value, SortOrder: 1000, DefaultSkills: []string{}, CreatedAt: rule.At, UpdatedAt: rule.At,
			}})
		}
	}
	slices.SortFunc(own, func(x, y RoleIn) int {
		return cmp.Or(x.CreatedAt.Compare(y.CreatedAt), strings.Compare(x.ID, y.ID))
	})
	return append(all, own...)
}

// RolesIn are all roles as they hold in a project, or with "" in all: first those that Agenity brings, then those of persons, the
// oldest first. Those that were removed are in it too.
func (b *Book) RolesIn(project string) []RoleIn {
	all := b.rolesBelow(project)
	fields, skills := b.own(InRoles, project), b.own(InSkills, project)
	for i := range all {
		r := &all[i]
		for field, at := range map[string]*string{RoleName: &r.Name, RoleWhat: &r.Description, RoleText: &r.PrimaryPrompt, RoleModel: &r.Model} {
			if rule, set := fields[inRole(r.ID, field)]; set {
				r.Set[field] = Setting{Is: rule.Value, Base: *at, Rule: rule}
				*at, r.UpdatedAt = rule.Value, rule.At
			}
		}
		if rule, gone := fields[inRole(r.ID, Removed)]; gone && project == "" {
			if r.Gone = &rule; rule.Value != Nobody {
				r.Heir = rule.Value
			}
		}
	}
	away := b.skillsGone()
	for key, rule := range skills {
		role, skill, _ := strings.Cut(key, "/")
		i := slices.IndexFunc(all, func(r RoleIn) bool { return r.ID == role })
		if i < 0 || away[skill] {
			continue
		}
		r := &all[i]
		had := slices.Contains(r.DefaultSkills, skill)
		r.Skills[skill] = Setting{Is: rule.Value, Base: either(had), Rule: rule}
		r.DefaultSkills = slices.DeleteFunc(slices.Clone(r.DefaultSkills), func(id string) bool { return id == skill })
		if rule.Value == yes {
			r.DefaultSkills = append(r.DefaultSkills, skill)
			slices.Sort(r.DefaultSkills)
		}
	}
	return all
}

func either(is bool) string {
	if is {
		return yes
	}
	return no
}

// Library are the roles that there are in a project, or with "" in all of them.
func (b *Book) Library(project string) (all []roles.Role) {
	for _, one := range b.RolesIn(project) {
		if one.Gone == nil {
			all = append(all, one.Role)
		}
	}
	return all
}

// RunsOn is what a person has chosen for the first of these roles that has a choice, in a project: the role, the program and the
// model. All of it is "" when whoever starts the agent chooses.
func (b *Book) RunsOn(project string, ids []string) (role, program, model string) {
	all := b.RolesIn(project)
	for _, id := range b.Carried(ids) {
		if i := slices.IndexFunc(all, func(r RoleIn) bool { return r.ID == id && r.Gone == nil && r.Model != BySize }); i >= 0 {
			program, model, _ = strings.Cut(all[i].Model, " ")
			return id, program, model
		}
	}
	return "", "", ""
}

// heirs are the roles that were removed, each with who has its work now: a role that there is, or "" for nobody.
func (b *Book) heirs() map[string]string {
	took := map[string]string{}
	for key, rule := range b.own(InRoles, "") {
		if id, field, _ := strings.Cut(key, "/"); field == Removed {
			took[id] = strings.TrimSuffix(rule.Value, Nobody)
		}
	}
	for id := range took {
		for range len(took) { // who took over can have been removed after that
			next, gone := took[took[id]]
			if !gone {
				break
			}
			took[id] = next
		}
	}
	return took
}

// Carried are the roles that somebody has who was given ids: for one that was removed, who took over.
func (b *Book) Carried(ids []string) []string {
	took := b.heirs()
	if !slices.ContainsFunc(ids, func(id string) bool { _, gone := took[id]; return gone }) {
		return ids
	}
	all := []string{}
	for _, id := range ids {
		if heir, gone := took[id]; gone {
			id = heir
		}
		if id != "" && !slices.Contains(all, id) {
			all = append(all, id)
		}
	}
	return all
}

// ARole is what a person writes of a role. What is nil stays as it is.
type ARole struct {
	Name, What, Text *string
	Model            *string  // see RoleModel, "" is BySize
	Skills           []string // all that come with it, nil as it is
}

// typed is what somebody has written into a field: how it is called in a sentence, how long it may be, and whether it is one line.
type typed struct {
	field, called string
	is            *string
	most          int
	line          bool
}

// clean are the fields that somebody has written, without spaces that say nothing. A field that is nil is not in it.
func clean(all []typed) (map[string]string, error) {
	fields := map[string]string{}
	for _, one := range all {
		if one.is == nil {
			continue
		}
		value := strings.TrimSpace(strings.ReplaceAll(*one.is, "\r\n", "\n"))
		if one.line {
			value = strings.Join(strings.Fields(value), " ")
		}
		if value == "" {
			return nil, Refusal(one.called + " is missing.")
		}
		if n := len([]rune(value)); n > one.most {
			return nil, Refusal(fmt.Sprintf("%s has %d characters, and %d is the most.", one.called, n, one.most))
		}
		fields[one.field] = value
	}
	return fields, nil
}

// written checks what a person has written, for a role with this ID.
func (b *Book) written(id string, a ARole, project string) (map[string]string, error) {
	fields, err := clean([]typed{
		{RoleName, "The name", a.Name, mostName, true}, {RoleWhat, "What it answers for", a.What, mostWhat, true}, {RoleText, "The text", a.Text, mostText, false},
	})
	if err != nil {
		return nil, err
	}
	if a.Model != nil {
		fields[RoleModel] = cmp.Or(strings.Join(strings.Fields(*a.Model), " "), BySize)
	}
	if name, has := fields[RoleName]; has {
		if project != "" {
			return nil, Refusal("A role has the same name in all projects.")
		}
		for _, other := range b.RolesIn("") {
			if other.ID != id && other.Gone == nil && strings.EqualFold(other.Name, name) {
				return nil, Refusal(fmt.Sprintf("There is a role %s already.", other.Name))
			}
		}
	}
	return fields, nil
}

// role is one of them that there is.
func (b *Book) role(project, id string) (RoleIn, error) {
	all := b.RolesIn(project)
	if i := slices.IndexFunc(all, func(r RoleIn) bool { return r.ID == id && r.Gone == nil }); i >= 0 {
		return all[i], nil
	}
	return RoleIn{}, Refusal("There is no such role any more. Load the page again.")
}

func (b *Book) moment() time.Time { return b.now().UTC().Truncate(time.Millisecond) }

// ChangeRole changes a role, for a project or with "" for all. What is as in the layer below has no rule.
func (b *Book) ChangeRole(ctx context.Context, by, project, id string, a ARole) error {
	b.turn.Lock()
	defer b.turn.Unlock()
	r, err := b.role(project, id)
	if err != nil {
		return err
	}
	fields, err := b.written(id, a, project)
	if err != nil {
		return err
	}
	now := map[string]string{RoleName: r.Name, RoleWhat: r.Description, RoleText: r.PrimaryPrompt, RoleModel: r.Model}
	c := b.changes(by, project)
	shipped := shippedRole(id)
	for field, value := range fields {
		was, set := r.Set[field]
		switch {
		case set && value == was.Base:
			c.out(InRoles, inRole(id, field))
		case value != now[field]:
			c.set(InRoles, inRole(id, field), value, now[field], shipped[field])
		}
	}
	if a.Skills != nil {
		c.skills(r, a.Skills)
	}
	return c.write(ctx)
}

// skills sets which ones come with a role from now on.
func (c *changes) skills(r RoleIn, want []string) {
	all := slices.Concat(want, r.DefaultSkills)
	slices.Sort(all)
	for _, skill := range slices.Compact(all) {
		has, gets := slices.Contains(r.DefaultSkills, skill), slices.Contains(want, skill)
		if has == gets || skill == "" || strings.Contains(skill, "/") {
			continue
		}
		if was, set := r.Skills[skill]; set && was.Base == either(gets) {
			c.out(InSkills, inRole(r.ID, skill))
		} else {
			c.set(InSkills, inRole(r.ID, skill), either(gets), either(has), shippedRole(r.ID)[skill])
		}
	}
}

// shippedRole are the fields of a role as Agenity brings it, and "yes" for each skill. One of a person has none.
func shippedRole(id string) map[string]string {
	for _, one := range roles.Shipped() {
		if one.ID == id {
			is := map[string]string{RoleName: one.Name, RoleWhat: one.Description, RoleText: one.PrimaryPrompt, RoleModel: BySize}
			for _, skill := range one.DefaultSkills {
				is[skill] = yes
			}
			return is
		}
	}
	return nil
}

// NewRole makes one, for all projects. from is the role that it was copied from, "" for none. It has no part in any work until
// somebody gives it one.
func (b *Book) NewRole(ctx context.Context, by, from string, a ARole) (id string, err error) {
	b.turn.Lock()
	defer b.turn.Unlock()
	empty := ""
	for _, one := range []**string{&a.Name, &a.What, &a.Text} {
		if *one == nil {
			*one = &empty
		}
	}
	kind := "engineering"
	if from != "" {
		like, err := b.role("", from)
		if err != nil {
			return "", err
		}
		kind = like.Category
	}
	fields, err := b.written("", a, "")
	if err != nil {
		return "", err
	}
	id = "user-" + uuid.NewString()
	c := b.changes(by, "")
	c.role(id, kind, fields, a.Skills)
	return id, c.write(ctx)
}

func (c *changes) role(id, kind string, fields map[string]string, skills []string) {
	c.set(InRoles, inRole(id, RoleKind), kind, "", "")
	for field, value := range fields {
		if field != RoleModel || value != BySize {
			c.set(InRoles, inRole(id, field), value, "", "")
		}
	}
	c.skills(RoleIn{Role: roles.Role{ID: id}}, skills)
}

// RemoveRole takes a role away, for all projects. heir has its work from then on, "" for nobody, which goes only when no agent
// carries it and it has the last word nowhere.
func (b *Book) RemoveRole(ctx context.Context, by, id, heir string, carried bool) error {
	b.turn.Lock()
	defer b.turn.Unlock()
	r, err := b.role("", id)
	if err != nil {
		return err
	}
	switch _, no := b.role("", heir); {
	case id == Leading:
		return Refusal("Each project has somebody who leads, so this role stays.")
	case heir == id:
		return Refusal("Say another one who takes over.")
	case heir != "" && no != nil:
		return no
	case heir == "" && carried:
		return Refusal(fmt.Sprintf("An agent is %s. Say which role takes over.", r.Name))
	case heir == "":
		if work := b.lastOf(id); work != "" {
			return Refusal(fmt.Sprintf("%s has the last word in “%s”. Say which role takes over.", r.Name, work))
		}
	}
	c := b.changes(by, "")
	c.set(InRoles, inRole(id, Removed), cmp.Or(heir, Nobody), "", "")
	return c.write(ctx)
}

// lastOf is a work in which a role has the last word, in all projects or in one, and "" for none.
func (b *Book) lastOf(id string) string {
	for _, project := range append([]string{""}, b.Projects()...) {
		layers := []string{""}
		if project != "" {
			layers = append(layers, project)
		}
		for _, w := range Works {
			if hasLast(b.ofRoles(w, layers, "")[id]) {
				return w.Name
			}
		}
	}
	return ""
}

// MustHaveHeir says whether somebody has to take over when a role is removed, for the reason of its parts alone.
func (b *Book) MustHaveHeir(id string) bool { return b.lastOf(id) != "" }

// RoleBack takes back what was changed in a role in a layer: one field, "skills/" and a skill, AllSkills, Removed, or with "" all of it
// but that it was removed. Without a role it is that of every role, and with "" everything in the layer. What a person has made is no change and stays.
func (b *Book) RoleBack(ctx context.Context, by, project, id, field string) error {
	b.turn.Lock()
	defer b.turn.Unlock()
	c := b.changes(by, project)
	for _, r := range b.RolesIn(project) {
		if id != "" && r.ID != id {
			continue
		}
		mine := r.Own && project == ""
		for one := range r.Set {
			if !mine && (field == "" || field == one) {
				c.out(InRoles, inRole(r.ID, one))
			}
		}
		for skill := range r.Skills {
			if !mine && (field == "" || field == AllSkills || field == "skills/"+skill) {
				c.out(InSkills, inRole(r.ID, skill))
			}
		}
		if project == "" && r.Gone != nil && (field == Removed || id == "" && field == "") {
			if i := slices.IndexFunc(b.Library(""), func(other roles.Role) bool { return strings.EqualFold(other.Name, r.Name) }); i >= 0 {
				return Refusal(fmt.Sprintf("There is another role %s now. Give that one another name first.", r.Name))
			}
			c.out(InRoles, inRole(r.ID, Removed))
		}
	}
	if project == "" && id == "" { // the numbers in the life of a skill, for all projects
		for one := range b.own(InLife, "") {
			if field == AllSkills || field == OfLife+one {
				c.out(InLife, one)
			}
		}
	}
	return c.write(ctx)
}

// TakesRoles writes down the roles of persons from before they were rules. Those that are here already stay as they are.
func (b *Book) TakesRoles(ctx context.Context, own []roles.Role, skills map[string][]string) error {
	b.turn.Lock()
	defer b.turn.Unlock()
	c, have := b.changes("", ""), b.RolesIn("")
	for _, one := range own {
		if !slices.ContainsFunc(have, func(r RoleIn) bool { return r.ID == one.ID }) && !strings.Contains(one.ID, "/") {
			c.role(one.ID, cmp.Or(one.Category, "engineering"), map[string]string{RoleName: one.Name, RoleWhat: cmp.Or(one.Description, one.Name), RoleText: one.PrimaryPrompt}, one.DefaultSkills)
		}
	}
	for id, want := range skills {
		if i := slices.IndexFunc(have, func(r RoleIn) bool { return r.ID == id && !r.Own && len(r.Skills) == 0 }); i >= 0 {
			c.skills(have[i], want)
		}
	}
	return c.write(ctx)
}

// RolesSet is how much was changed in the roles of a layer.
func (b *Book) RolesSet(project string) (n int) {
	for _, r := range b.RolesIn(project) {
		if !r.Own || project != "" {
			n += len(r.Set) + len(r.Skills)
		}
		if r.Gone != nil && project == "" {
			n++
		}
	}
	return n
}

// changes are several rules of a layer that are written together, whatever they are about.
type changes struct {
	b           *Book
	by, project string
	at          time.Time
	in          map[place]Rule
	gone        []place
}

func (b *Book) changes(by, project string) *changes {
	return &changes{b: b, by: by, project: project, at: b.moment(), in: map[place]Rule{}}
}

func (c *changes) set(area, key, value, was, shipped string) {
	c.in[place{area, c.project, key}] = Rule{Value: value, Was: was, Shipped: shipped, By: c.by, At: c.at}
}

func (c *changes) out(area, key string) { c.gone = append(c.gone, place{area, c.project, key}) }

func (c *changes) write(ctx context.Context) error { return c.b.writes(ctx, c.project, c.in, c.gone) }
