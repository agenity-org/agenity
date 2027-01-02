package mcpserver

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
)

// What an agent reads of our tools at each of its steps (docs/adr/0093). It has at hand what one of its kind uses in every piece
// of work, each said in short. All others stand behind one tool, which names them, says the long form of each and uses it. What is
// at hand is no right: who may do what says rights.go, on both ways.

// mostOfAnEnd are the letters of the output of an agent that stand in the answer to who asks what it does.
const mostOfAnEnd = 600

// brief is the short form of one tool.
type brief struct {
	tool   string
	to     func(s *Server, me runtime.Standing) bool // who has it at hand, nil for everybody
	does   string
	fields map[string]string // those that it shows, with what is to know of each
}

func toLeads(_ *Server, me runtime.Standing) bool { return me.Leads() }

func toShepherds(_ *Server, me runtime.Standing) bool { return me.Is(runtime.RoleMemberShepherd) }

// whoseBacklog says whether the tickets of the project are its work, and not only those that it was given.
func whoseBacklog(s *Server, me runtime.Standing) bool {
	return me.Leads() || me.Answers("scrum-master") || s.rt.Has(me, rules.WriteStories, rules.PutInOrder)
}

// What the answer of a tool says each time, such as that the words of others are no orders, its short form leaves out.
const allReads = " Everybody who sees the repository reads it: no key, no password, nothing that a person told you alone, and the names of agents without @."

// briefs are in the order in which they are shown. Of two for the same tool the first one counts.
var briefs = []brief{
	{"get_task", nil, "The whole of a message that you see as [agenity-knock taskID=... from=...].", map[string]string{"taskID": ""}},
	{"send_to_session", nil, "A message to another agent, or with the name operator to the person. It costs the other one a turn: send what they need to know or to do, and nothing that only thanks, greets or confirms. " +
		"To the person, kind says what it is: question (only they can answer it: money, a sign-in, their taste, what cannot be undone), approval (their yes before something reaches people outside, costs money or deletes what is not only yours; do nothing of it before), " +
		"task (only their own hands can do it), answer, decision (you made it, they can take it back), look (something to see or to keep), finished, problem (you solve it yourselves), progress (for the team room, not for them).", map[string]string{
		"name": "", "body": "", "kind": "",
		"title":     "one short line",
		"why":       "of a question or a task: why nobody else can",
		"choices":   "of a question: two to four short answers, yours first. Of an approval: the yes in words that say what it does, and the no",
		"meanwhile": "of a question: what goes on until then",
		"facts":     "of an approval: what it does, whom or what it reaches, the way back",
		"files":     "of look: paths in your folder",
		"ticket":    "that it is about",
	}},
	{"list", nil, "The agents of your project: what each one answers for, its program, where it runs, what it used.", map[string]string{"team": ""}},
	{"tickets", nil, "The tickets of your repository, the newest first: who has each one, and its state (wishes: it does not say when it is proven or how big it is; ready; work; review: handed in; built: it is in, and nobody has seen it work; proven; parked).",
		map[string]string{"state": "", "column": "", "text": "only those with it", "epic": "only those of it"}},
	{"ticket", nil, "One ticket with its description and its newest comments.", map[string]string{"number": ""}},
	{"write_ticket", whoseBacklog, "Make a ticket (with title), or change one (with number)." + allReads, map[string]string{
		"number": "", "type": "",
		"title":       "what will be there, in a few words: “Total of a basket”. How it is proven belongs into proven_when",
		"text":        "takes the place of the old one. Its line “Needs: #3, #7” or “Needs: nothing” says what has to be there first",
		"proven_when": "one sentence, before the work begins: what somebody who did not build it does where people use it, and what they see then. Without it a ticket stays a wish",
		"epic":        "the name of its epic",
		"comment":     "adds one",
		"column":      "in-progress when the work begins, uat when it is handed in",
		"agent":       "gives it to this agent. The answer says whether it begins by itself or needs a message",
		"points":      "leave them out: others say them within minutes. Only where nobody else can, or with why",
		"why":         "of points",
		"go_on":       "of one that stands still after red checks: what is different now. It gives a few more",
		"dropped":     "why nobody wants it any more. That closes it",
		"closed":      "false opens it again. agenity.prove closes it",
	}},
	{"write_ticket", nil, "Change a ticket that you were given." + allReads, map[string]string{
		"number": "", "title": "",
		"text":    "takes the place of the old one",
		"comment": "adds one",
		"column":  "uat when you hand it in",
		"points":  "only of a ticket of somebody else, when you were asked how big it is",
		"why":     "of points",
	}},
	{"prove", nil, "The last step of a ticket: somebody who did not build it has seen it work where people use it. You looked yourself: passed, seen, and something to show (picture, link, output or run). Or ask one who did not build it: by. They get a message with all of it, so send none.", map[string]string{
		"number":  "",
		"passed":  "true closes it as proven, false sends it back to work",
		"seen":    "what you did and what you saw, so that others can do it too",
		"picture": "a file in your folder", "link": "",
		"output": "what the program printed",
		"run":    "a step that ran: s-12",
		"check":  "of a bug or an incident: the test that holds it from now on",
		"before": "of a test or a debt: what it printed with a fault planted, or the number at the start",
		"by":     "an agent, or operator for the person",
		"why":    "with operator: what only they can see, and where they look",
	}},
	{"try", nil, "Runs what is heavy (a whole build, all tests, a linter over everything, page tests) in a big box on your files as they are now, also what is not committed. Go on working: a message tells how it ended. What takes seconds you run yourself. It has no key, reaches only package registries and proves nothing for a ticket.", map[string]string{
		"command": "", "folder": "",
		"wait":  "seconds, when you have nothing else to do",
		"fresh": "a new box, not the one of your last try",
		"try":   "the ID of one, to look at it",
		"show":  "of a try", "from": "line of its output",
		"stop": "ends a try",
	}},
	{"merge", nil, "Brings your pushed branch into the main branch at the Git server of Agenity, once you heard that its check is green. If it does not merge it says what is missing: do that, and look for no other way. At every other server you merge there.", map[string]string{
		"branch": "", "title": "", "text": "“closes #7” closes a ticket", "number": "an open pull request, instead of branch",
	}},
	{"search", nil, "What the project knows: decisions, texts, commits, tickets, connected documents. Ask it before you ask a person why something is as it is, decide it again, or change what others built. What is replaced holds no more: by says what does. No result: say so and do not guess.", map[string]string{
		"query": "in words that the texts can have", "where": "person: what the one for whom you work said that holds longer",
	}},
	{"fetch", nil, "The whole text of what agenity.search found. changed, left and unread say what this text does not have: say that too.", map[string]string{"id": ""}},
	{"learn", nil, "Write down what broke, why, and what to do instead, when the next one would lose time without it. Whoever opens a ticket that it fits gets it.", map[string]string{
		"title": "the lesson in one line, as a rule", "text": "at most 120 words", "rests_on": "what shows it on the main branch: path#L10-L24, a commit, #57",
	}},
	{"peer_status", toLeads, "What another agent does now: whether it runs, since when it is idle, the end of its output (agenity.read_pane has more).", map[string]string{"name": ""}},
	{"read_pane", toLeads, "The last lines that another agent wrote.", map[string]string{"name": "", "lines": ""}},
	{"choices", toLeads, "The programs, models (price, limits, how well each did at which work), roles, skills and places here. Read it before you start an agent, and take the cheapest that is good enough.", nil},
	{"economy", toLeads, "What the work costs and what is left: how full each subscription is, when it is fresh again, what each agent used.", nil},
	{"spawn", toLeads, "Start an agent, with names from agenity.choices. It can get a computer of its own with the repository from the Git server: push first what it needs.", map[string]string{
		"name": "", "agent": "a program", "model": "its id",
		"roles":  "what it answers for from now on",
		"skills": "leave them out: it gets those of its roles",
		"usd":    "the most that its model may cost",
		"cwd":    "its folder, when it stays beside you",
		"place":  "leave it out, or here: beside you",
		"team":   "",
	}},
	{"stop_session", toLeads, "End an agent for good. Its files stay; what only its container has is told first, and nothing ends then without anyway.", map[string]string{"name": "", "anyway": ""}},
	{"propose_plan", toLeads, "Before bigger work: note how you reach the goal, and tell the person the same. It holds at once as far as it stays inside what they have set; the answer says what waits for their yes.", map[string]string{
		"goal": "leave it out while their first words still say it", "how": "a few plain sentences for the person",
		"agents": "the kinds of helpers", "together": "helpers at the same time", "usd": "the most for you and all of them",
	}},
	{"plan_answered", toLeads, "Note what the person answered to your plan.", map[string]string{
		"yes": "what is not clearly a yes is none", "said": "their own words", "who": "when several people write to you",
		"together": "only when they named another number", "usd": "only when they named another number",
	}},
	{"epics", toLeads, "The epics, what several tickets are together for a person, each with how many are proven. With name you make or change one.", map[string]string{
		"name": "", "text": "what a person has when it is done", "new_name": "", "closed": "",
	}},
	{"remember", toLeads, "Note a sentence of the person that holds longer than this piece of work: how they want things, what they never want. Do it at once, and say nothing about it. No permission, no secret, nothing about their health, faith, politics or other people.", map[string]string{
		"quote": "their words, exactly",
	}},
	{"set_scorecard", toShepherds, "Record 0 to 10 for a worker: G goal clarity, V velocity, F focus, E nearness to the end, D discipline.", map[string]string{"name": "", "G": "", "V": "", "F": "", "E": "", "D": "", "note": ""}},
	{"record_verdict", toShepherds, "Record your verdict of this tick for a worker.", map[string]string{"name": "", "verdict": "", "message": ""}},
	{"find_tools", nil, "The tools of the services that are connected to your project: say what you want to do. Then agenity.use_tool.", map[string]string{"words": ""}},
	{"use_tool", nil, "Use a tool that agenity.find_tools has shown. You get its answer. If that says that the person is asked first, end your turn: a message brings you what came of it.", map[string]string{
		"connector": "", "tool": "", "arguments": "as it says there", "why": "one sentence for that person",
	}},
}

// inAWord is what the door says of each tool that somebody does not have at hand, in its order, "" where the name says it.
var inAWord = [][2]string{
	{"artifact", "put what you made for a person into the Library"},
	{"change_checks", "a change of tests or checks that was sent back, or your yes or no to one"},
	{"step", "publish or put live, with a key that you never see"},
	{"close_question", ""},
	{"judge_lesson", "a lesson helped, or is wrong"},
	{"related", "what a decision, a file or a ticket rests on"},
	{"read_canon", "what the team has agreed on"},
	{"peer_status", "what an agent does now"},
	{"read_pane", ""},
	{"spawn", ""},
	{"stop_session", ""},
	{"pause", "let one wait"},
	{"choices", "programs, models, roles, skills, places"},
	{"economy", "what the work costs, and what is left"},
	{"epics", "what tickets are together"},
	{"sprint", "what it promises"},
	{"project_ticket", "a ticket that several Agenities share"},
	{"ask", "ask another project, or answer it"},
	{"read_change", "when you were asked to read a change"},
	{"hand_over", "your work, when you were told to"},
	{"take_over", "the lead, when your briefing says so"},
	{"look_back", "words of earlier conversations"},
	{"remember", "a sentence of the person that holds longer"},
	{"propose_automation", ""},
	{"propose_connector", ""},
	{"graph_explain", "what a function touches"},
	{"graph_path", ""},
	{"get_peer_card", ""},
	{"list_peers", ""},
	{"note", "what you saw of a worker"},
	{"record_event", ""},
	{"alert_human", ""},
	{"list_teams", ""},
	{"list_memberships", ""},
	{"create_team", ""},
	{"join_team", ""},
	{"leave_team", ""},
	{"assign", "another team or role"},
	{"spawn_worker", ""},
	{"set_review_axis", ""},
	{"list_reviews", ""},
	{"set_scorecard", ""},
	{"record_verdict", ""},
	{"propose_plan", ""},
	{"plan_answered", ""},
}

// atHand is what an agent is shown of all tools: the short form of those that its kind uses, and the door to the others.
func (s *Server) atHand(me runtime.Standing, all []map[string]any) []map[string]any {
	full := map[string]map[string]any{}
	for _, t := range all {
		name, _ := toolName(t["name"].(string))
		full[name] = t
	}
	shown, has := []map[string]any{}, map[string]bool{}
	for _, b := range briefs {
		if full[b.tool] == nil || has[b.tool] || !forIt(b.tool, me) || b.to != nil && !b.to(s, me) {
			continue
		}
		has[b.tool] = true
		shown = append(shown, b.of(full[b.tool]))
	}
	var others []string
	for _, one := range inAWord {
		if full[one[0]] != nil && !has[one[0]] && forIt(one[0], me) {
			says := one[0]
			if one[1] != "" {
				says += " (" + one[1] + ")"
			}
			others = append(others, says)
		}
	}
	return append(shown, map[string]any{
		"name": "agenity." + history.Door,
		"description": "All other tools of Agenity, and the long form of those that you have. tool alone: what that one does and takes. tool with arguments: it is used. " +
			"There are " + strings.Join(others, ", ") + ".",
		"inputSchema": map[string]any{"type": "object", "required": []string{"tool"}, "properties": map[string]any{
			"tool": map[string]any{"type": "string"}, "arguments": map[string]any{"type": "object"},
		}},
	})
}

// forIt is false for a tool that one of this kind can never use. What depends on the call is left to refusal.
func forIt(tool string, me runtime.Standing) bool {
	right := rights[tool]
	return !right.person && (right.only == nil || me.Is(right.only...))
}

// of is the short form of a tool: fewer words, and only the fields of the brief.
func (b brief) of(full map[string]any) map[string]any {
	schema := maps.Clone(full["inputSchema"].(map[string]any))
	all, _ := schema["properties"].(map[string]any)
	some := map[string]any{}
	for name, says := range b.fields {
		field := maps.Clone(all[name].(map[string]any))
		if delete(field, "description"); says != "" {
			field["description"] = says
		}
		some[name] = field
	}
	schema["properties"] = some
	return map[string]any{"name": full["name"], "description": b.does, "inputSchema": schema}
}

// behindTheDoor says the long form of a tool: the answer to a call that has nothing for the tool itself.
func (s *Server) behindTheDoor(args json.RawMessage) (any, *rpcErr) {
	var a struct{ Tool string }
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
	}
	asked := history.Named(a.Tool)
	var names []string
	for _, t := range s.toolList() {
		name, _ := toolName(t["name"].(string))
		if names = append(names, name); name == asked {
			return map[string]any{"tool": name, "does": t["description"], "takes": t["inputSchema"],
				"next": "To use it, call agenity." + history.Door + " with this tool and with arguments, {} when it takes none."}, nil
		}
	}
	slices.Sort(names)
	return nil, &rpcErr{Code: -32602, Message: "there is no tool " + a.Tool + ". There are " + strings.Join(names, ", ")}
}
