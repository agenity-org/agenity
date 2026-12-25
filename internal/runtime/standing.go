package runtime

import (
	"slices"
	"strings"
	"time"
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
	Team  string   // its own, see ownTeam
	Teams []string // all that it is in
	Roles []Role   // what it is there, each once

	Since  time.Time // when it was started for the first time
	Helper bool      // an agent has started it, and no person

	// Off says that it is only listed since Agenity ran the last time: nothing starts it but a
	// person. Its name is free, and whoever takes it takes it off the list.
	Off bool

	id, startedBy string
}

// Standing is false when there is no agent with the name.
func (r *Runtime) Standing(name string) (Standing, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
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
	is := func(team string, role Role) {
		if !slices.Contains(s.Teams, team) {
			s.Teams = append(s.Teams, team)
		}
		if !slices.Contains(s.Roles, role) {
			s.Roles = append(s.Roles, role)
		}
	}
	if d := r.wantedLocked(name); d != nil { // also while it starts or waits
		known, s.id, s.startedBy, s.Team, s.Off = true, d.id, d.spec.startedBy, d.spec.Team, d.state == stateOff
		s.Since, s.Helper = d.created, s.startedBy != ""
		is(d.spec.Team, d.spec.Role)
	}
	if info := r.info[r.byName[name]]; info != nil {
		known, s.id, s.Team = true, info.AgentID, info.Team
		is(info.Team, info.Role)
	}
	in := r.membershipsLocked(name)
	s.Team = ownTeam(s.Team, s.Leads(), in)
	for _, m := range in {
		is(m.TeamName, Role(m.Role))
	}
	return s, known
}

// ownTeam is the team of an agent that is in several. A person moves an agent by its
// memberships, and the team of its start stays what it was. So a team that it leads as a
// member comes first, then the one of its start when it leads there without being one,
// and then the ones where it is a member. Of two that are alike the one of its start
// counts.
func ownTeam(start string, leads bool, in []*Membership) string {
	own, best := start, 0
	if leads {
		best = 3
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
