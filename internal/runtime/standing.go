package runtime

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"time"

	guard "github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/texts"
)

// KindOf is what a role counts as where somebody asks what an agent may do. Roles have
// free names: the ones of the templates are here, and any other one is a worker.
func KindOf(role Role) MembershipRole {
	switch name := strings.ToLower(strings.TrimSpace(string(role))); name {
	case "shepherd":
		return RoleMemberShepherd
	case "orchestrator", "tech-lead", "scrum-master":
		return RoleMemberOrchestrator
	case "code-reviewer", "security-engineer":
		return RoleMemberReviewer
	case "tester", "qa", "qa-engineer":
		return RoleMemberTester
	case "architect":
		return RoleMemberArchitect
	default:
		if name == "reviewer" || strings.HasPrefix(name, "reviewer-") {
			return RoleMemberReviewer
		}
		return RoleMemberWorker
	}
}

// Leads says whether the role is one that only a person gives and takes.
func Leads(role Role) bool {
	kind := KindOf(role)
	return kind == RoleMemberShepherd || kind == RoleMemberOrchestrator
}

// Standing is what an agent is at this moment, for whoever decides what it may do and
// what others may do to it.
type Standing struct {
	Team  string   // its own, see ownTeam, "" when it is in none
	Role  Role     // what it is there
	Teams []string // all that it is in
	Roles []Role   // what it is there, each once

	Since  time.Time // when it was started for the first time
	Helper bool      // an agent has started it, and no person

	// Off says that it is only listed since Agenity ran the last time: nothing starts it but a
	// person. Its name is free, and whoever takes it takes it off the list.
	Off bool
	// Stopped says that somebody stopped it; see StopAndKeep.
	Stopped bool

	Tickets []Ticket // that it was given
	Carries []string // the roles that it was given, see carries.go

	// Led is the name of the lead that came after it: it only answers that one. Takes is the
	// name of the lead whose place it will take; until then it starts and tells nothing. See
	// shifts.go.
	Led, Takes string

	id, startedBy string
	sits          bool
	task          *OneTask // of one that sits, see one_task.go
}

// ID is the same as long as the agent is there, whatever its name is then. What it did is kept under it (docs/adr/0069).
func (s Standing) ID() string { return s.id }

// Sits says that it is a seat, see seat.go. Only the caller itself can be one: nobody else hears of it.
func (s Standing) Sits() bool { return s.sits }

// Itself says that it is Agenity itself, see itself.go.
func (s Standing) Itself() bool { return s.id == itselfID }

// Standing is false when there is no agent with the name.
func (r *Runtime) Standing(name string) (Standing, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if isSeat(name) {
		return Standing{}, false
	}
	return r.standingLocked(name)
}

// StandingOf is the standing of a caller. It is false for an agent that is gone, also when
// another one has its name by now.
func (r *Runtime) StandingOf(by Caller) (Standing, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.standingLocked(r.nowLocked(by))
}

// nowLocked is the name that a caller has at this moment, "" for an agent that is gone.
func (r *Runtime) nowLocked(by Caller) string {
	if by.ID == "" {
		return by.Name
	}
	if d := r.desired[by.ID]; d != nil {
		return d.spec.Name
	}
	return ""
}

func (r *Runtime) standingLocked(name string) (s Standing, known bool) {
	is := func(role Role) {
		if !slices.Contains(s.Roles, role) {
			s.Roles = append(s.Roles, role)
		}
	}
	out := false
	if d := r.wantedLocked(name); d != nil { // also while it starts or waits
		known, s.id, s.startedBy, s.Team, s.Role, s.Off = true, d.id, d.spec.startedBy, d.spec.Team, d.spec.Role, d.state == stateOff
		s.Stopped, s.Tickets, s.Carries, s.sits = d.stopped, d.tickets, r.rolesGiven(d), d.spec.seat != nil
		if d.spec.seat != nil {
			s.task = d.spec.seat.task
		}
		s.Since, s.Helper, out = d.created, s.startedBy != "", d.out
		if next := r.desired[d.led]; next != nil {
			s.Led = next.spec.Name
		}
		if d.took != nil && r.desired[d.took.From] != nil {
			s.Takes = r.desired[d.took.From].spec.Name
		}
		is(d.spec.Role)
	}
	if info := r.info[r.byName[name]]; info != nil {
		known, s.id, s.Team, s.Role = true, info.AgentID, info.Team, info.Role
		is(info.Role)
	}
	in, start := r.membershipsLocked(name), s.Team
	if out { // what it was there went with that team
		start, s.Role, s.Roles = "", RoleWorker, nil
	}
	s.Team = ownTeam(start, s.Leads(), in)
	for _, m := range in {
		s.Teams = append(s.Teams, m.TeamName)
	}
	if start != "" && !slices.Contains(s.Teams, start) { // to add it to another one takes it out of none
		s.Teams = append(s.Teams, start)
	}
	for _, m := range in {
		is(Role(m.Role))
		if m.TeamName == s.Team {
			s.Role = Role(m.Role)
		}
	}
	if known && len(s.Roles) == 0 {
		is(RoleWorker)
	}
	return s, known
}

// TeamAgent is an agent as what it is in a team.
type TeamAgent struct {
	Name, AgentSlug string
	Role            Role // in that team
	Runs            bool
	Standing
}

// AgentsIn are the agents that are in a team, by name, also the ones that do not run:
// the members, and the ones that started there and were not taken out of it. This is the
// one answer to who is in a team; Standing.Teams is the same for one agent.
func (r *Runtime) AgentsIn(team string) []TeamAgent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.agentsInLocked(team)
}

func (r *Runtime) agentsInLocked(team string) (in []TeamAgent) {
	for _, a := range r.agentsLocked() {
		if !slices.Contains(a.Teams, team) {
			continue
		}
		if m := r.memberships[a.Name+"|"+team]; m != nil {
			a.Role = Role(m.Role)
		}
		in = append(in, a)
	}
	return in
}

// AgentNames are the names of all agents, also of those that do not run.
func (r *Runtime) AgentNames() (names []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, a := range r.agentsLocked() {
		names = append(names, a.Name)
	}
	return names
}

// agentsLocked are all agents, each as what it is in its own team.
func (r *Runtime) agentsLocked() (all []TeamAgent) {
	slugs := map[string]string{}
	for _, d := range r.desired {
		slugs[d.spec.Name] = d.spec.AgentSlug
	}
	for _, info := range r.info {
		slugs[info.Name] = info.AgentSlug
	}
	delete(slugs, Itself) // it is in no list of agents
	for _, name := range slices.Sorted(maps.Keys(slugs)) {
		s, _ := r.standingLocked(name)
		info := r.info[r.byName[name]]
		all = append(all, TeamAgent{Name: name, AgentSlug: slugs[name], Role: s.Role, Runs: info != nil && !info.Exited, Standing: s})
	}
	return all
}

// shownLocked is info for others: with the team and the role that the agent has now, not
// the ones of its start.
func (r *Runtime) shownLocked(info *SessionInfo) *SessionInfo {
	c := copyOf(info)
	if c != nil {
		is, _ := r.standingLocked(c.Name)
		c.Team, c.Role = is.Team, is.Role
		_, c.OwnFolder = r.ownFolder(c.Cwd)
		if d := r.desired[c.AgentID]; d != nil {
			c.Paused = c.Paused || d.work.Turn.IsZero() && r.itsPauseLocked(d) != nil // one that is in a step finishes that first
			if c.Roles, c.Skills = r.rolesGiven(d), d.spec.Skills; d.loaded != nil {
				c.Skills = d.loaded
			}
			if d.only != nil {
				c.LastOutput = "" // everybody gets the list
			}
			if d.spent != (Spent{}) || d.below != (Spent{}) {
				c.Spent, c.SpentBelow = new(d.spent), new(d.below)
			}
			if d.plan != nil {
				c.Plan = new(d.plan.named())
			}
			if c.Shift = d.inShift(); d.led == "" {
				c.Rests = d.rests
			}
			if h := r.restsLocked(d); h != nil && !c.Exited {
				c.Halt = h
			}
			c.Continues, c.Chosen = r.continuesLocked(d), d.chosen != nil
			c.ModelName, c.ProgramName = modelName(d.spec.AgentSlug, cmp.Or(d.spec.StatSheet.ModelTier, d.runsOn)), programName(d.spec.AgentSlug)
		}
	}
	return c
}

// asItIs is spec with the team, the role, the goal, the skills and the place that the agent has now.
func (r *Runtime) asItIs(spec SpawnSpec) SpawnSpec {
	if is, known := r.Standing(spec.Name); known {
		spec.Team, spec.Role = is.Team, is.Role
		r.mu.Lock()
		if d := r.desired[is.id]; d != nil {
			spec.place, spec.Skills, spec.Carries, spec.trial = d.place, d.spec.Skills, r.rolesGiven(d), d.spec.trial
			spec.runsOn = cmp.Or(spec.runsOn, d.runsOn, d.spec.StatSheet.ModelTier)
			if d.plan != nil {
				spec.Goal = d.plan.Goal
			}
			spec.startedBy, spec.folderSays = d.spec.startedBy, d.folderChange.forAgent(d.spec.Cwd)
			if d.took != nil {
				spec.tookOver = d.took.Text
				if lead := r.desired[d.took.From]; lead != nil && lead.plan != nil {
					spec.Goal = lead.plan.Goal
				} else if d.took.From == "" && strings.HasPrefix(d.took.Text, leadHead) && r.leadsNowLocked(d) {
					spec.tookOver += tookOverSince
				}
				spec.Goal = guard.Without(spec.Goal) // no password goes to who comes after somebody
			}
		}
		r.mu.Unlock()
	}
	spec.brought = r.broughtFor(spec)
	spec.roles, spec.asksFirst, spec.says = r.rolesOf(spec), r.MayAsk(spec.Team, limits.AskFirst), r.TextFor
	spec.asksOwn, spec.asksSteps = r.MayAsk(spec.Team, limits.AgentsAsk) || spec.asksFirst && Leads(spec.Role), r.MayAsk(spec.Team, limits.StepsAsk)
	spec.forAll = r.Rules().Text(spec.Team, texts.Everybody) != texts.Everybody.Shipped()
	spec.does, spec.merges, spec.live = r.whoDoesWhat(spec)
	spec.skills, spec.asks = r.skillsOf(spec)
	loaded := make([]string, len(spec.skills))
	for i, one := range spec.skills {
		loaded[i] = one.ID
		if one.Version != "" {
			loaded[i] += " (" + one.Version + ")"
		}
	}
	r.mu.Lock()
	if d := r.wantedLocked(spec.Name); d != nil {
		d.loaded = loaded
	}
	r.mu.Unlock()
	spec.environment = r.environmentText(spec)
	return spec
}

// ownTeam is the team of an agent that is in several. A team that it leads as a member
// comes first, then the one of its start, and then the others where it is a member. Of two
// that are alike the one of its start counts. start is "" for one that was taken out of the
// team of its start; see LeaveTeam.
func ownTeam(start string, leads bool, in []*Membership) string {
	own, best := start, 0
	switch {
	case leads:
		best = 3
	case start != "":
		best = 2
	}
	for _, m := range in {
		n := 1
		if Leads(Role(m.Role)) {
			n = 4
		}
		if m.TeamName == start {
			n++
		}
		if n > best {
			own, best = m.TeamName, n
		}
	}
	return own
}

// Is says whether one of its roles is of one of the kinds.
func (s Standing) Is(kinds ...MembershipRole) bool {
	return slices.ContainsFunc(s.Roles, func(role Role) bool { return slices.Contains(kinds, KindOf(role)) })
}

// Leads says whether it is a shepherd or an orchestrator somewhere.
func (s Standing) Leads() bool { return slices.ContainsFunc(s.Roles, Leads) }

// Started says whether it started the other one. That holds for the agent itself, not
// for its name: a new one with the same name has started none.
func (s Standing) Started(other Standing) bool { return s.id != "" && s.id == other.startedBy }
