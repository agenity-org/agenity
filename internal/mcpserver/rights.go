package mcpserver

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/steps"
)

// Who may use which tool. This table alone says so: toolCallDirect asks refusal before
// it does anything, and every way into the server ends there. A tool without a line
// is unknown, to everybody.
//
// What an agent may do follows from what it is at that moment, in any of its teams
// (runtime.Standing). It gives nobody more than it has, and nobody but a person makes,
// changes or stops a shepherd or an orchestrator. A person may do everything.
var rights = map[string]right{
	"get_task": {}, "send_to_session": {}, "alert_human": {}, "close_question": {}, "said": {},
	"list": {}, "choices": {}, "economy": {}, "list_peers": {}, "get_peer_card": {}, "peer_status": {}, "read_pane": {}, "read_canon": {},
	"note": {}, "record_event": {},
	history.Door: {},                                   // it says what a tool takes. A call that goes through it is asked for the tool itself
	"hand_over":  {}, "take_over": {}, "look_back": {}, // who was not asked to hears so from the tool
	"list_teams": {}, "list_memberships": {}, "list_reviews": {},
	"graph_explain": {}, "graph_path": {},

	"search": {also: inATeam}, "fetch": {also: inATeam}, "related": {also: inATeam}, // of its own project
	"remember": {},                                               // the words of the person to itself
	"learn":    {also: inATeam}, "judge_lesson": {also: inATeam}, // who may confirm a lesson or take one away says internal/lessons
	"artifact": {also: inATeam}, // what it has made itself, into the library of its own project

	"tickets":       {also: inATeam},
	"ticket":        {also: inATeam},
	"epics":         {also: mayEpics},
	"write_ticket":  {also: mayWrite},
	"prove":         {also: inATeam},
	"try":           {also: inATeam},
	"step":          {also: mayAskForStep}, // it only asks: who says yes is in internal/steps
	"change_checks": {also: inATeam},
	"read_change":   {also: inATeam}, // only who was asked, see internal/delivery
	"merge":         {also: mayMerge},
	"sprint":        {also: maySprint},
	"ask":           {also: inATeam}, // the tool itself knows who speaks for the project

	"project_ticket": {only: arranging},

	"spawn":         {also: mayStart},
	"propose_plan":  {only: arranging},
	"plan_answered": {only: arranging},
	"spawn_worker":  {only: leading, also: mayStart},
	"pause":         {also: mayStop},
	"stop_session":  {also: mayStop},

	"set_review_axis": {only: []runtime.MembershipRole{runtime.RoleMemberReviewer, runtime.RoleMemberTester, runtime.RoleMemberArchitect, runtime.RoleMemberOrchestrator, runtime.RoleMemberShepherd}},
	"set_scorecard":   {only: []runtime.MembershipRole{runtime.RoleMemberShepherd}},
	"record_verdict":  {only: []runtime.MembershipRole{runtime.RoleMemberShepherd}},

	"create_team": {only: arranging},
	"join_team":   {only: arranging, also: func(s *Server, me runtime.Standing, a asked) no { return mayArrange(s, me, a.Agent, a.Role) }},
	"leave_team":  {only: arranging, also: func(s *Server, me runtime.Standing, a asked) no { return mayArrange(s, me, a.Agent, "") }},
	"assign":      {only: arranging, also: func(s *Server, me runtime.Standing, a asked) no { return mayArrange(s, me, a.Name, a.Role) }},

	"grant_channel": {person: true},

	"projects": {}, "pass_on": {}, "new_project": {}, "connect": {}, // only Agenity itself, see notItsTool
	"report":             {}, // only an agent that is there for one task, see notItsTool
	"propose_automation": {also: inATeam},
	"propose_connector":  {also: inATeam},
	"find_tools":         {also: inATeam}, // of the services that its own project uses, see connected.go
	"use_tool":           {also: inATeam}, // what changes something a person says yes to, see internal/toolcalls
}

var (
	leading   = []runtime.MembershipRole{runtime.RoleMemberOrchestrator, runtime.RoleMemberShepherd}
	arranging = []runtime.MembershipRole{runtime.RoleMemberOrchestrator}
)

// right is who may use one tool: every agent, or only those with one of the roles, or
// only a person. also looks at what the call asks for.
type right struct {
	only   []runtime.MembershipRole
	person bool
	also   func(s *Server, me runtime.Standing, a asked) no
}

// asked are the arguments that also looks at. The tools read them in the same way.
type asked struct {
	Name, Agent, Team, Role string
	Target                  string
	Number                  int
	Assignee                *string
	Free                    *bool
	Hours                   hours
	Points                  *int
	Type, Dropped, By       string
	ProvenWhen              *string `json:"proven_when"`
	GoOn                    string  `json:"go_on"`
	Epic                    *string
	FromTeam                string `json:"from_team"`
	ToTeam                  string `json:"to_team"`
	Comment                 any

	Title, Text, Column, Closed any // whether they are there, see onlyPoints

	by string // the one that asks
}

// no is why an agent may not do something, "" when it may, and whether nobody but a
// person can.
type no struct {
	why    string
	person bool
}

const onlyAPerson = "only a person makes, changes or stops a shepherd or an orchestrator"

// refusal is the error for a call that its caller may not make, or nil. It says what
// is missing and who can help, and it stands in the events.
func (s *Server) refusal(tool string, args json.RawMessage, w who) *rpcErr {
	right, is := rights[tool]
	if !is {
		return &rpcErr{Code: -32601, Message: "unknown tool: " + tool}
	}
	free := right.only == nil && right.also == nil && !right.person
	if free && s.rt == nil || s.rt == nil && !w.agent {
		return nil
	}
	if !w.agent {
		return s.notInIt(tool, args, w)
	}
	var a asked
	if err := json.Unmarshal(args, &a); err != nil && len(args) > 0 && !free {
		return &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
	}
	a.by = w.Name
	me, runs := s.rt.StandingOf(w.Caller)
	if why := notItsTool(tool, w, me); why != "" {
		return &rpcErr{Code: -32004, Message: why}
	}
	if why := notTheLead(tool, args, me); why != "" {
		return &rpcErr{Code: -32004, Message: why}
	}
	if (tool == "spawn" || tool == "spawn_worker") && a.Name != "" && !s.reach(w).Writes(a.Name) {
		// There is nothing to pass on: names are for all projects, and it only needs another one.
		return &rpcErr{Code: -32004, Message: fmt.Sprintf("agenity.%s: the name %q is taken. Call it again with another one, such as %q", tool, a.Name, s.rt.FreeName(a.Name))}
	}
	if why := s.behindTheWall(tool, a, w); why != "" {
		msg := fmt.Sprintf("agenity.%s: %s. The agents of a project see and reach only each other. %s", tool, why, s.whoPassesOn(me))
		s.rt.RecordEvent(runtime.Event{Kind: "tool_refused", Actor: w.Name, Body: msg, Meta: map[string]any{"tool": "agenity." + tool}})
		return &rpcErr{Code: -32004, Message: msg}
	}
	if free {
		return nil
	}
	not := no{}
	switch {
	case !runs:
		return &rpcErr{Code: -32004, Message: fmt.Sprintf("there is no agent %q any more", w.Name)}
	case right.person:
		not = no{"it is for a person", true}
	case right.only != nil && !me.Is(right.only...):
		not = no{why: "it is for " + names(right.only)}
	case right.also != nil:
		not = right.also(s, me, a)
	}
	if not.why == "" {
		return nil
	}
	help := "Ask one of them with agenity.send_to_session, or a person: agenity.send_to_session to operator"
	if not.person {
		help = "Ask a person: agenity.send_to_session to operator"
	}
	var roles []string
	for _, role := range me.Roles {
		roles = append(roles, string(role))
	}
	msg := fmt.Sprintf("%q (%s) may not use agenity.%s: %s. %s", w.Name, strings.Join(roles, ", "), tool, not.why, help)
	s.rt.RecordEvent(runtime.Event{Kind: "tool_refused", Actor: w.Name, Body: msg, Meta: map[string]any{"tool": "agenity." + tool}})
	return &rpcErr{Code: -32004, Message: msg}
}

// notInIt is the error for a call with the token of the daemon that names something of a project that is not the first
// person's: with several people that one is a person like the others (docs/adr/0062). The token can speak for an agent by its
// name, so that agent counts too.
func (s *Server) notInIt(tool string, args json.RawMessage, w who) *rpcErr {
	var a asked
	_ = json.Unmarshal(args, &a) // the tool itself says what is wrong with it
	reach := s.rt.ReachOfPerson("")
	switch {
	case !reach.Sees(w.Name), s.behindTheWall(tool, a, w) != "":
	case tool == "grant_channel" && !(s.rt.OwnsProject(a.FromTeam, "") && s.rt.OwnsProject(a.ToTeam, "")):
	default:
		return nil
	}
	return &rpcErr{Code: -32004, Message: fmt.Sprintf("agenity.%s: there is nothing of this name in a project that you are in", tool)}
}

// begins is asked before somebody works in a team: one of somebody else they cannot name, and a new one is theirs.
func (s *Server) begins(w who, team string) *rpcErr {
	if err := s.rt.WorksIn(team, s.rt.OrderOf(w.Caller).Person); err != nil {
		return &rpcErr{Code: -32000, Message: err.Error()}
	}
	return nil
}

// whoPassesOn is how something gets to another project.
func (s *Server) whoPassesOn(me runtime.Standing) string {
	if me.Leads() {
		return "What you need of the other project, or have to tell it, ask it with agenity.ask"
	}
	if s.rt.HasItself() {
		return fmt.Sprintf("What the other one has to know, write with agenity.send_to_session to %q: it passes it on", runtime.Itself)
	}
	return "What the other one has to know, tell the person with agenity.send_to_session to \"operator\": they pass it on"
}

// mayMerge and mayAskForStep follow who does what in the project (docs/adr/0075). For one step a person can have said otherwise (0080).
func mayMerge(s *Server, me runtime.Standing, a asked) no {
	if not := inATeam(s, me, a); not.why != "" {
		return not
	}
	return notYours(s, me, rules.MergeIt, "bringing work into the main branch")
}

func mayAskForStep(s *Server, me runtime.Standing, a asked) no {
	if not := inATeam(s, me, a); not.why != "" || a.Name == "" { // to look what there is, or to propose one, is free
		return not
	}
	var step steps.Step
	if s.Steps != nil {
		step, _ = s.Steps.One(runtime.RepoAddress(s.rt.TicketRepo(me)), a.Name)
	}
	switch {
	case step.Starts == steps.ByEvery || step.Starts == steps.ByLead && me.Leads():
		return no{}
	case step.Starts == steps.ByLead:
		return no{why: "a person has set that only whoever leads the project asks for this step. Say there what is ready"}
	}
	return notYours(s, me, rules.PutLive, "putting something live")
}

func notYours(s *Server, me runtime.Standing, work, what string) no {
	if may, who := s.rt.MayDo(me, work); !may {
		return no{why: fmt.Sprintf("%s is the work of %s in this project. A person has set that, or it came so with Agenity. Say there what is ready", what, who), person: who == "the person"}
	}
	return no{}
}

// mayStart is for the tools that start an agent.
func mayStart(s *Server, me runtime.Standing, a asked) no {
	role := cmp.Or(runtime.Role(a.Role), runtime.RoleWorker)
	switch {
	case runtime.Leads(role):
		return no{fmt.Sprintf("%s, and %q is one", onlyAPerson, role), true}
	case me.Leads():
	case runtime.KindOf(role) != runtime.RoleMemberWorker:
		return no{why: fmt.Sprintf("it starts only workers, and %q is none. %s can start one", role, capital(names(leading)))}
	case a.Team != "" && !slices.Contains(me.Teams, a.Team):
		return no{why: fmt.Sprintf("it starts agents only in a team of its own, and it is not in %q. Leave the team out, and the new one comes into yours. %s can start one there", a.Team, capital(names(leading)))}
	}
	if old, is := s.rt.Standing(a.Name); is && old.Off { // the new one takes its place
		if not := mayStop(s, me, a); not.why != "" {
			return no{fmt.Sprintf("that would take the listed %q off the list: %s", a.Name, not.why), not.person}
		}
	}
	return no{}
}

// mayStop is for the tools that pause or stop an agent. Of one that does not exist the
// tool itself says so.
func mayStop(s *Server, me runtime.Standing, a asked) no {
	it, is := s.rt.Standing(a.Name)
	switch {
	case is && it.Takes != "":
		return no{fmt.Sprintf("%q takes over the lead from %q. Only a person stops that", a.Name, it.Takes), true}
	case is && it.Leads():
		return no{fmt.Sprintf("%s, and %q is one", onlyAPerson, a.Name), true}
	case is && !me.Leads() && !me.Started(it):
		return no{why: fmt.Sprintf("it did not start %q. The agent that did can, and so can %s", a.Name, names(leading))}
	}
	return no{}
}

// mayArrange is for the tools that change the teams and the role of an agent.
func mayArrange(s *Server, me runtime.Standing, name, role string) no {
	it, is := s.rt.Standing(name)
	switch {
	case is && it.Leads(): // the caller too
		return no{fmt.Sprintf("%s, and %q is one", onlyAPerson, name), true}
	case runtime.Leads(runtime.Role(role)):
		return no{fmt.Sprintf("%s, and %q is one", onlyAPerson, role), true}
	}
	return no{}
}

// names are the kinds in a sentence: "a reviewer, a tester or an architect".
func names(kinds []runtime.MembershipRole) string {
	var all []string
	for _, kind := range kinds {
		article := "a "
		if strings.ContainsRune("aeiou", rune(kind[0])) {
			article = "an "
		}
		all = append(all, article+string(kind))
	}
	last := len(all) - 1
	if last == 0 {
		return all[0]
	}
	return strings.Join(all[:last], ", ") + " or " + all[last]
}

func capital(s string) string { return strings.ToUpper(s[:1]) + s[1:] }
