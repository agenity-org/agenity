package runtime

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/roles"
)

// Roles are not agents (docs/adr/0014). A role is a responsibility, and there are the same
// ones in every work. One agent can carry all of them, or many agents share them. The lead
// carries what no helper of it carries: it gives a role with the start of a helper, and has
// it back when that one is gone.
//
// What an agent may do with the tools is another matter: that is its Role (standing.go).

// TechLead is the role that a lead never gives away.
const TechLead = "tech-lead"

// RoleChoice is a role of the library.
type RoleChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	What string `json:"what"`
}

// roleLibrary are the roles that there are, those of the person too.
func (r *Runtime) roleLibrary() []roles.Role {
	library, err := roles.NewStore(r.stateDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-roles] the roles cannot be read: %v\n", err)
		return nil
	}
	all, err := library.List()
	if err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-roles] the roles cannot be read: %v\n", err)
	}
	return all
}

func (r *Runtime) roleChoices() []RoleChoice {
	all := []RoleChoice{}
	for _, one := range r.roleLibrary() {
		all = append(all, RoleChoice{one.ID, one.Name, one.Description})
	}
	return all
}

// CheckRoles says what is wrong with the roles that somebody gives to an agent.
func (r *Runtime) CheckRoles(ids []string) error {
	have := r.roleChoices()
	for i, id := range ids {
		if slices.Contains(ids[:i], id) {
			return fmt.Errorf("roles: %q stands there twice", id)
		}
		if !slices.ContainsFunc(have, func(one RoleChoice) bool { return one.ID == id }) {
			return fmt.Errorf("roles: there is no %q. agenity.choices names those that are there", id)
		}
	}
	return nil
}

// RightsOf is what an agent with these roles counts as where somebody asks what it may do. One
// that only looks at the work of others is a reviewer or a tester, and one that only designs
// an architect. Any other mix is a worker.
func RightsOf(carries []string) Role {
	is := Role("")
	for _, id := range carries {
		kind := KindOf(Role(id))
		if kind == RoleMemberWorker || kind == RoleMemberOrchestrator || kind == RoleMemberShepherd {
			return RoleWorker
		}
		is = cmp.Or(is, Role(id))
	}
	return cmp.Or(is, RoleWorker)
}

// RightsByPerson is the same for the roles that a person gives. Only a person makes an agent
// that leads others: with the role of the Tech Lead or of the Scrum Master.
func RightsByPerson(carries []string) Role {
	for _, id := range carries {
		if KindOf(Role(id)) == RoleMemberOrchestrator {
			return Role(id)
		}
	}
	return RightsOf(carries)
}

// carriedLocked are the roles of an agent now. A lead has all that none of its helpers has. A stopped
// helper has given its roles back, unless the lead is stopped too.
// The caller holds mu, and all is the library.
func (r *Runtime) carriedLocked(d *desired, all []string) []string {
	if d.plan == nil {
		return d.spec.Carries
	}
	given := map[string]bool{}
	for _, h := range r.desired {
		if off := h.state == stateOff || h.stopped; (!off || d.state == stateOff || d.stopped) && slices.Contains(h.above(), d.id) {
			for _, id := range h.spec.Carries {
				given[id] = id != TechLead
			}
		}
	}
	return slices.DeleteFunc(slices.Clone(all), func(id string) bool { return given[id] })
}

// Carried are the roles of each agent now, as IDs, by its name.
func (r *Runtime) Carried() map[string][]string {
	var all []string
	for _, one := range r.roleLibrary() {
		all = append(all, one.ID)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	by := map[string][]string{}
	for _, d := range r.desired {
		if have := r.carriedLocked(d, all); len(have) > 0 {
			by[d.spec.Name] = have
		}
	}
	return by
}

// namesOfRoles are the names of what an agent answers for, by what the library calls them. For a
// lead it is one: that it has all the others is no news to anybody. The caller holds mu.
func (r *Runtime) namesOfRoles(names map[string]string, a TeamAgent) (have []string) {
	d := r.desired[a.id]
	switch {
	case d == nil:
		return nil
	case d.plan != nil:
		return []string{cmp.Or(names[TechLead], "Tech Lead") + " of this work"}
	}
	for _, id := range d.spec.Carries {
		if names[id] != "" {
			have = append(have, names[id])
		}
	}
	return have
}

// NamesOfRoles are what each agent is for, as a person reads it, by its name. Of a lead it is that alone. One that was given no
// role of the library can still be called something in its team, a reviewer for example.
func (r *Runtime) NamesOfRoles() map[string][]string {
	names := map[string]string{}
	for _, one := range r.roleLibrary() {
		names[one.ID] = one.Name
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	by := map[string][]string{}
	for _, d := range r.desired {
		var have []string
		for _, id := range d.spec.Carries {
			if names[id] != "" {
				have = append(have, names[id])
			}
		}
		is, _ := r.standingLocked(d.spec.Name)
		switch called := string(is.Role); {
		case d.plan != nil || len(have) == 0 && is.Leads():
			have = []string{cmp.Or(names[TechLead], "Tech Lead")}
		case len(have) == 0 && called != "" && is.Role != RoleWorker && is.Role != RoleShepherd:
			words := strings.ReplaceAll(called, "-", " ")
			have = []string{cmp.Or(names[called], strings.ToUpper(words[:1])+words[1:])}
		}
		by[d.spec.Name] = have
	}
	return by
}

// Answers says whether an agent was given one of the roles.
func (s Standing) Answers(ids ...string) bool {
	return slices.ContainsFunc(s.Carries, func(id string) bool { return slices.Contains(ids, id) })
}

// rolesOf are the roles of an agent with their texts, for its briefing.
func (r *Runtime) rolesOf(spec SpawnSpec) (have []roles.Role) {
	library := r.roleLibrary()
	carried := spec.Carries
	if now, is := r.Carried()[spec.Name]; is {
		carried = now
	}
	for _, one := range library {
		if slices.Contains(carried, one.ID) {
			have = append(have, one)
		}
	}
	return have
}

// ownWork are the roles whose whole text a lead reads: it does their work itself as long as
// nobody else does. Of the others it reads a line, and gives them away or does what they say.
var ownWork = []string{TechLead, "product-owner", "scrum-master", "finance-manager"}

// rolesText is the part of a briefing about the roles, "" without any.
func rolesText(spec SpawnSpec) string {
	if len(spec.roles) == 0 {
		return ""
	}
	leads := spec.Goal != ""
	var b strings.Builder
	b.WriteString("## What you answer for\n\n")
	if leads {
		b.WriteString("A role is a responsibility, not an agent. Each of them is carried in every work, by you alone or by several. These are yours now, because nobody else has them:\n\n")
	}
	var short []string
	for _, one := range spec.roles {
		if leads && !slices.Contains(ownWork, one.ID) {
			short = append(short, fmt.Sprintf("- %s (`%s`): %s", one.Name, one.ID, one.Description))
			continue
		}
		fmt.Fprintf(&b, "**%s** (`%s`). %s\n\n", one.Name, one.ID, strings.TrimSpace(one.PrimaryPrompt))
	}
	if len(short) > 0 {
		b.WriteString(strings.Join(short, "\n") + "\n\n")
	}
	b.WriteString(othersText(spec))
	if len(spec.asks) > 0 {
		b.WriteString("What good work has here, whoever does it:\n\n- " + strings.Join(spec.asks, "\n- ") + "\n\n")
	}
	return b.String()
}

// othersText says whom an agent asks before it decides, and who hears what it did. Who carries
// a role changes while the work goes on, so it names the roles and where to see who has them.
func othersText(spec SpawnSpec) string {
	if spec.Goal != "" { // a lead gives the roles away, it knows
		return ""
	}
	mine := func(id string) bool {
		return slices.ContainsFunc(spec.roles, func(one roles.Role) bool { return one.ID == id })
	}
	name := func(ids func(roles.Role) []string) string {
		var names []string
		for _, one := range spec.roles {
			for _, id := range ids(one) {
				if n := roleNames[id]; !mine(id) && n != "" && !slices.Contains(names, n) {
					names = append(names, n)
				}
			}
		}
		return strings.Join(names, ", ")
	}
	asks, tells := name(func(one roles.Role) []string { return one.Asks }), name(func(one roles.Role) []string { return one.Tells })
	if asks == "" && tells == "" {
		return ""
	}
	return fmt.Sprintf("Ask before you decide something that is theirs: %s. Tell when it is done: %s. `agenity.list` shows who carries which role; one that nobody else has is the lead's.\n\n",
		cmp.Or(asks, "nobody"), cmp.Or(tells, "the lead"))
}

// roleNames are those of the roles that Agenity brings. The person is reached over the lead.
var roleNames = roles.Names()

// skillsThatFit are the skills of a new agent: those that its roles name, or those that whoever
// starts it names. How much of each it gets follows from its model at each start (skillsOf).
func (r *Runtime) skillsThatFit(spec SpawnSpec) []string {
	if len(spec.Skills) > 0 {
		return spec.Skills
	}
	var want []string
	for _, one := range r.roleLibrary() {
		if slices.Contains(spec.Carries, one.ID) {
			for _, id := range one.DefaultSkills {
				if !slices.Contains(want, id) {
					want = append(want, id)
				}
			}
		}
	}
	return want
}
