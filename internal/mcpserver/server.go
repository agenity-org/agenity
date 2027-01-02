// Package mcpserver implements chepherd's MCP server — the control-plane
// tool surface every chepherd-hosted agent calls into.
//
// Wire: MCP over JSON-RPC 2.0 carried by HTTP + WebSocket on TCP :9090.
// The chepherd binary's `mcp` subcommand is the stdio→WS bridge:
// claude-code spawns it as a stdio subprocess; the subprocess opens a
// WebSocket back to chepherd's daemon (CHEPHERD_MCP_URL env or --url
// flag) and shuttles frames between agent stdio and the WS connection.
//
// The Unix-socket transport (v0.5–v0.7) has been retired — it didn't
// survive the borders between the computers of a cluster.
//
// Tool set (agenity.* namespace):
//
//	agenity.spawn              spawn a peer session
//	agenity.assign             change a session's tribe/role
//	agenity.grant_channel      authorize cross-tribe routing
//	agenity.list               enumerate sessions/tribes/grants
//	agenity.read_pane          observe a session's recent output
//	agenity.send_to_session    direct write (for shepherd's advise_adam)
//	agenity.pause              pause/unpause a session
//	agenity.alert_human        push to dashboard inbox
package mcpserver

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/automations"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/codemap"
	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/lessons"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/project"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/steps"
	"github.com/agenity-org/agenity/internal/toolcalls"
)

// SetTaskStore wires the runner's R2-owned TaskRepository so the
// agenity.get_task MCP tool (#473 Wave K2) can fetch persisted
// tasks recipient-scoped. nil disables the tool.
func (s *Server) SetTaskStore(store persistence.TaskRepository) {
	s.taskStore = store
}

// taskFetchMarker is the optional #79 seam: an a2a.Deliverer that wants
// to know when a recipient called agenity.get_task implements
// MarkTaskFetched. runtime.A2ADeliverer does; federation deliverers and
// test fakes don't (the get_task handler's type-assert is a no-op for
// them). Kept here (not in a2a) so the deliverer interface stays minimal.
type taskFetchMarker interface {
	MarkTaskFetched(taskID string)
}

// Server hosts the chepherd MCP JSON-RPC surface. Constructed once per
// chepherd-run process. The HTTP/WebSocket listener is started via
// StartHTTP() and torn down via Stop().
type Server struct {
	// Maps are the maps of the code, and DrawMap brings that of an agent's folder up to date.
	Maps    *codemap.Maps
	DrawMap func(agent, cwd string)

	rt           *runtime.Runtime
	small        smallTalk
	looks        looks
	deliverer    a2a.Deliverer // v0.9.2: backs the agenity.send_to_session shim onto A2A SendMessage. Removed in v1.0.
	httpListener net.Listener
	httpServer   *http.Server
	// extraListeners + extraServers hold additional listeners bound
	// by AddHTTPListener (#478 Wave M2). chepherd-runner uses this
	// to expose the same MCP handler on BOTH the canonical Unix
	// socket AND a localhost TCP port (the agent-facing transport,
	// since claude-code's HTTP transport requires a TCP URL).
	extraListeners []net.Listener
	extraServers   []*http.Server
	modelCalls     sync.Map // the ID of an agent → how many calls of its model are under way
	// Line is where agents that run on another computer call home (internal/line), nil when
	// none does. It asks each of them for a token of its own.
	Line http.Handler
	// Rounds says why a ticket is not done yet (internal/delivery), nil when nobody checks what
	// the agents push.
	Rounds Rounds
	// Tries runs commands of agents in boxes, nil when nothing does.
	Tries Tries
	// authToken is the person's token (#139/#153), see caller.
	authToken string

	// a2aBaseURL is the daemon's externally-reachable base URL
	// (scheme://host[:port]) used by agenity.list_peers to template
	// absolute §12.1 agent_card_urls. Empty leaves URLs relative.
	// Set via SetA2ABaseURL — wired from cmd/run.go. #474 Wave K3.
	a2aBaseURL string

	// taskStore backs the agenity.get_task MCP tool (#473 Wave K2).
	// Runner's MCP server gets this set to its R2-owned sqlite store
	// so agents can fetch tasks emitted via knock markers. nil
	// disables the tool (returns -32000 "task store not wired").
	taskStore persistence.TaskRepository

	projects *project.Projects // with other Agenities, see SetProjects
	above    Above             // see SetItself
	noReason noReason          // see person.go
	saidDone noReason          // who has heard what is not proven, and says all the same that it is finished, see titles.go
	makes    oneByOne          // tickets, see titles.go

	// Scribe writes into the log what happens to the tickets, nil when nobody keeps one.
	Scribe *board.Scribe
	// Steps are those that need a key (docs/adr/0059), nil where none can run. StepFile is a file of the main branch.
	Steps    *steps.Steps
	StepFile func(ctx context.Context, repo, name string) (text, commit string, err error)
	// Calls are those of the tools of connected services (docs/adr/0086), nil where nobody makes them.
	Calls   *toolcalls.Calls
	Memory  *memory.Keeper   // what the projects know, nil when nobody reads them
	Lessons *lessons.Lessons // what their agents have learned, nil without Memory
	// Automations are the agents that come, do one thing and are gone, nil when there are none.
	Automations *automations.Engine
	// Readers are the persons who read what an agent writes, for documents that not everybody may read. nil finds none of those.
	Readers func(by runtime.Caller) string
	// Opens notes that an agent gets the words of documents that only these persons may open. With an error it does not get them.
	Opens func(by runtime.Caller, persons []string) error

	// keepAliveInterval overrides the streamable-HTTP SSE keep-alive
	// cadence. Zero (the default in both constructors) means use the
	// package const sseKeepAliveInterval; tests inject a short interval
	// to assert keep-alive frames flow without waiting 15s. Read via
	// sseKeepAlive().
	keepAliveInterval time.Duration

	// bodyTime overrides the package const of that name in the same way.
	bodyTime time.Duration
}

// sseKeepAlive returns the effective SSE keep-alive interval: the
// per-server override when set (>0), otherwise the package default.
func (s *Server) sseKeepAlive() time.Duration {
	if s.keepAliveInterval > 0 {
		return s.keepAliveInterval
	}
	return sseKeepAliveInterval
}

// SetAuthToken sets the person's token. The daemon has none in the mode
// CHEPHERD_AUTH_MODE=none; then only its agents can call.
func (s *Server) SetAuthToken(tok string) { s.authToken = tok }

// who makes a call.
type who struct {
	runtime.Caller
	agent bool // it has shown the credential of an agent
}

// as is the name for what the call asks to write down under the name given. An
// agent writes only as itself. A person's own tools may write for another.
func (w who) as(given string) string {
	if w.agent || given == "" {
		return w.Name
	}
	return given
}

// caller says who makes a call, and is false for whoever may not make one. An
// agent is the one whose credential it shows, whatever name it sends. A person's
// own tools show the person's token and are who they say they are.
//
// The runner has no runtime and so no agents to know: there one token is for all,
// and without one everybody may call.
//
// The credential or token comes in one of:
//
//   - Authorization: Bearer <tok>
//   - ?token=<tok> query param  (WS clients that can't set headers)
//   - X-Chepherd-Token: <tok>   (older clients)
func (s *Server) caller(r *http.Request, sent string) (w who, ok bool) {
	got := ""
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		got = strings.TrimPrefix(h, "Bearer ")
	}
	if got == "" {
		got = r.Header.Get("X-Chepherd-Token")
	}
	if got == "" {
		got = r.URL.Query().Get("token")
	}
	if s.rt != nil {
		if agent, ok := s.rt.AgentWith(got, sent); ok {
			return who{agent, true}, true
		}
	}
	if sent == "" {
		sent = "anonymous"
	}
	w = who{Caller: runtime.Caller{Name: sent}}
	if s.authToken == "" {
		return w, s.rt == nil
	}
	return w, constantTimeEq(got, s.authToken)
}

// hears says why whoever calls gets no words of an agent. A person's own tools are the first person's.
func (s *Server) hears(w who, agent string) *rpcErr {
	err := s.rt.HearsFrom(w.Caller, agent)
	if persons, only := s.rt.OnlyFor(agent); only && !w.agent && !slices.Contains(persons, "") {
		err = errors.New(agent + " has read documents that the first person may not open")
	}
	if err != nil {
		return &rpcErr{Code: -32000, Message: err.Error()}
	}
	return nil
}

const errNoCaller = "missing or invalid Bearer token"

func constantTimeEq(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := 0; i < len(a); i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

// taskIDOrEmpty returns task.ID or empty string when task is nil.
// Used by the agenity.send_to_session shim to surface the auto-
// generated A2A task ID back to legacy MCP callers.
func taskIDOrEmpty(task *a2a.Task) string {
	if task == nil {
		return ""
	}
	return task.ID
}

// New constructs a Server bound to the runtime. Call StartHTTP(addr) to
// begin accepting connections.
//
// Deprecated: use NewWithDeliverer for v0.9.2 callers; the legacy
// agenity.send_to_session MCP tool requires an a2a.Deliverer to bridge
// onto A2A SendMessage. Calling New produces a Server whose
// send_to_session handler returns -32000 with a descriptive error.
// Removed in v1.0.
func New(rt *runtime.Runtime) *Server {
	return &Server{rt: rt}
}

// NewWithDeliverer constructs a Server bound to the runtime AND an
// a2a.Deliverer. The Deliverer backs the agenity.send_to_session MCP
// tool — the legacy v0.9.1 tool now translates calls onto A2A
// SendMessage rather than writing directly to the target session's PTY.
//
// agenity.send_to_session is DEPRECATED. v0.9.2 callers should migrate
// to A2A SendMessage directly. The shim is removed in v1.0. Per
// architect 2026-05-29.
//
// Refs #208.
func NewWithDeliverer(rt *runtime.Runtime, deliverer a2a.Deliverer) *Server {
	return &Server{rt: rt, deliverer: deliverer}
}

// DefaultListenAddr is the canonical MCP HTTP bind address. v0.8+ defaults
// to 127.0.0.1 so the control plane is not exposed to the LAN by default
// (#154). Operators running chepherd inside a container that needs to be
// reached by sibling containers on a bridge network must override via
// CHEPHERD_MCP_LISTEN=0.0.0.0:9090 explicitly — scripts/start.sh does
// this since the in-pod network is already isolated.
const DefaultListenAddr = "127.0.0.1:9090"

// Stop closes the HTTP listener. Idempotent.
func (s *Server) Stop() {
	s.stopHTTP()
}

// dispatch routes one request to its handler. Every way into the server comes
// through here. Who calls goes with the call down to the handler and is never kept
// on the Server: one Server serves all agents at the same time, and a handler may
// wait before it uses the name.
//
// #414 P0 — every dispatch logs a one-line audit entry to stderr
// (caller + method + outcome) so when the agent's `/mcp` shows
// "-32000" or "disconnected", the operator can grep
// `journalctl -u chepherd | grep '\[chepherd-mcp\]'` for the exact
// failure point. Pre-#414 the only signal was the agent-side
// error, with no server-side visibility into auth/dispatch/error
// emission.
func (s *Server) dispatch(req *rpcReq, w who) rpcResp {
	caller := w.Name
	if req.Method == "" {
		fmt.Fprintf(os.Stderr, "[chepherd-mcp] %s: empty method → -32600\n", caller)
		return rpcResp{JSONRPC: "2.0", ID: req.ID, Error: &rpcErr{Code: -32600, Message: "invalid request"}}
	}
	// Standard MCP discovery
	if req.Method == "initialize" {
		fmt.Fprintf(os.Stderr, "[chepherd-mcp] %s: initialize → OK\n", caller)
		return rpcResp{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "agenity", "version": "0.5.0"},
		}}
	}
	if req.Method == "tools/list" {
		tools := s.toolList()
		if w.agent && s.rt != nil {
			switch me, _ := s.rt.StandingOf(w.Caller); {
			case me.Itself():
				tools = s.withConnected(itsTools(), w)
			case me.Sits():
				tools = s.withConnected(toolsOf(me, tools), w)
			default:
				tools = s.atHand(me, s.withConnected(tools, w))
			}
		} else {
			tools = s.withConnected(tools, w)
		}
		fmt.Fprintf(os.Stderr, "[chepherd-mcp] %s: tools/list → OK (%d tools)\n", caller, len(tools))
		return rpcResp{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": tools}}
	}
	if req.Method == "tools/call" {
		summary := toolCallSummary(req.Params) // #741 — log tool name + peer target for comms visibility
		resp := s.toolCall(req, w)
		if resp.Error != nil {
			fmt.Fprintf(os.Stderr, "[chepherd-mcp] %s: tools/call %s → ERROR %d: %s\n", caller, summary, resp.Error.Code, resp.Error.Message)
		} else if resp.refused != "" { // an answer of the protocol, in which the tool says no
			fmt.Fprintf(os.Stderr, "[chepherd-mcp] %s: tools/call %s → REFUSED: %s\n", caller, summary, inShort(resp.refused, 400))
		} else {
			fmt.Fprintf(os.Stderr, "[chepherd-mcp] %s: tools/call %s → OK\n", caller, summary)
		}
		return resp
	}

	// Direct agenity.* method calls (non-MCP test path)
	if tool, ok := toolName(req.Method); ok {
		resp := s.toolCallDirect(req.ID, tool, req.Params, w)
		if resp.Error != nil {
			fmt.Fprintf(os.Stderr, "[chepherd-mcp] %s: %s → ERROR %d: %s\n", caller, req.Method, resp.Error.Code, resp.Error.Message)
		}
		return resp
	}
	// #743 — notifications/* are JSON-RPC notifications; the MCP spec expects
	// NO error response. The old -32601 fall-through made gemini-cli treat the
	// server as broken ("MCP issues detected") and re-handshake in a loop
	// (claude tolerated it; gemini does not). Ack with a non-error empty result.
	if strings.HasPrefix(req.Method, "notifications/") {
		return rpcResp{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	}
	// #744 follow-up — gemini-cli (unlike claude-code) probes the full MCP
	// discovery surface after tools/list: prompts/list, resources/list, and
	// resources/templates/list. chepherd is a tools-only server, so the old
	// -32601 fall-through on these made gemini flag "MCP issues detected" even
	// though initialize + tools/list succeeded. Answer with empty collections
	// (a valid, spec-compliant "this server has none") so gemini sees a clean
	// server. Operator-observed live on a gemini-cli agent stuck after a knock.
	switch req.Method {
	case "prompts/list":
		return rpcResp{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"prompts": []any{}}}
	case "resources/list":
		return rpcResp{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"resources": []any{}}}
	case "resources/templates/list":
		return rpcResp{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"resourceTemplates": []any{}}}
	}
	fmt.Fprintf(os.Stderr, "[chepherd-mcp] %s: %s → -32601 method not found\n", caller, req.Method)
	return rpcResp{JSONRPC: "2.0", ID: req.ID, Error: &rpcErr{Code: -32601, Message: "method not found: " + req.Method}}
}

// toolList returns the JSON-Schema descriptors for every tool.
func (s *Server) toolList() []map[string]any {
	return append([]map[string]any{
		{"name": "agenity.spawn", "description": "Spawn a new peer session. You can pause and stop the ones that you spawned. Args: name (string), agent (string: a program that agenity.choices names), model (string, optional: the id of a model exactly as agenity.choices names it), usd (number, optional: the most that its model may cost, with all that it starts), roles (optional: the IDs of the roles of agenity.choices that it answers for from now on, one or several; until it is stopped they are not yours. Where agenity.choices says runs_on for a role, a person has chosen that, and the agent runs on it whatever you name), skills (optional: leave them out and it gets those of its roles that help its model; else at most three IDs of skills that agenity.choices names, and only for a model for which it names a number of skills), team (string, optional, default your own team), role (string, optional, default 'worker'), cwd (string, optional, default your own folder; allowed are your own folder, a repository that Agenity cloned, but none of another project at the built-in Git server, and a folder that a person allowed), place (string, optional: one of the places that agenity.choices names. Without it an agent goes to the cluster of this installation where that takes it, see by_itself there, and else stays beside you, as with 'here'; elsewhere the agent has a computer of its own with your repository from the git server, on a branch of its own, so push first what it needs; cwd does not count there). role is only about rights and follows from roles: leave it out. An orchestrator or a shepherd can choose any team, and also the role 'reviewer', 'tester' or 'architect'; only a person makes a shepherd or an orchestrator.", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"name", "agent"},
			"properties": map[string]any{
				"name":   map[string]any{"type": "string"},
				"agent":  map[string]any{"type": "string"},
				"model":  map[string]any{"type": "string"},
				"team":   map[string]any{"type": "string"},
				"role":   map[string]any{"type": "string"},
				"cwd":    map[string]any{"type": "string"},
				"place":  map[string]any{"type": "string"},
				"usd":    map[string]any{"type": "number"},
				"roles":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				"skills": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			},
		}},
		{"name": "agenity.assign", "description": "For an orchestrator: change a session's team and role. Args: name, team, role (for example 'worker', 'reviewer', 'tester' or 'architect'; only a person makes, changes or stops a shepherd or an orchestrator).", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"name", "team", "role"},
			"properties": map[string]any{
				"name": map[string]any{"type": "string"},
				"team": map[string]any{"type": "string"},
				"role": map[string]any{"type": "string"},
			},
		}},
		{"name": "agenity.grant_channel", "description": "For a person: let the agents of one team see those of a team of another project (scope 'read'), or write to them too ('write' or 'both'). Without it the agents of a project see and reach only each other. Args: from_team, to_team, scope.", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"from_team", "to_team", "scope"},
			"properties": map[string]any{
				"from_team": map[string]any{"type": "string"},
				"to_team":   map[string]any{"type": "string"},
				"scope":     map[string]any{"type": "string", "enum": []string{"read", "write", "both"}},
			},
		}},
		{"name": "agenity.choices", "description": "What an agent can be made of here: the programs, the models with their price in US dollars for a million tokens, their limits and how well they did at each kind of work (measured, 0 to 1), how many skills help a model at most, the roles and the skills that are there, and the places to run. Read it before you start an agent, and take the cheapest that is good enough.", "inputSchema": map[string]any{
			"type": "object", "properties": map[string]any{},
		}},
		{"name": "agenity.economy", "description": "What the work costs and what is left for it. For each subscription: how full its limits of five hours and of the week are, when each is fresh again, for how many minutes it lasts at the speed of now (when that is before it is fresh again), and who works on it. For each agent of your project: its roles, program, model and subscription, what it has used in US dollars where a model is paid by use (usd_used, usd_most), and what its work on a subscription is worth in dollars (worth_usd: nobody pays it, it shows who uses how much). A source of models with a limit for the day says what all agents have used of it today.", "inputSchema": map[string]any{
			"type": "object", "properties": map[string]any{},
		}},
		{"name": "agenity.propose_plan", "description": "For a lead that a person gave a goal, before bigger work: note how you reach it, and tell the person the same in the conversation. The plan holds at once, as far as it stays inside what the person has set; the answer says whether something waits for their yes. Args: goal (string: what you both want to reach, in one or two sentences; leave it out while the person's first words still say it), how (string: a few plain sentences for the person), agents (the kinds of helpers: program, model, roles and skills as agenity.choices names them, and what they do; leave it out when you do it alone), together (how many helpers at the same time), usd (the most that it may cost, for you and all helpers). When the person answers to it, call agenity.plan_answered. Small work needs no plan.", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"how"},
			"properties": map[string]any{
				"goal": map[string]any{"type": "string"},
				"how":  map[string]any{"type": "string"},
				"agents": map[string]any{"type": "array", "items": map[string]any{
					"type": "object", "required": []string{"program", "does"},
					"properties": map[string]any{
						"program": map[string]any{"type": "string"},
						"model":   map[string]any{"type": "string"},
						"does":    map[string]any{"type": "string"},
						"roles":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						"skills":  map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					},
				}},
				"together": map[string]any{"type": "integer"},
				"usd":      map[string]any{"type": "number"},
			},
		}},
		{"name": "agenity.plan_answered", "description": "For a lead with a plan: note what the person answered to it in the conversation. Args: yes (boolean: whether they agree; what is not clearly a yes is none), said (string: their own words), together and usd (numbers, only when they named others than the plan, also when they want it smaller; more money needs another plan), who (string: whose answer it is, as get_task named them; only when several people have written to you since). A no or a smaller number counts at once, and the answer says which helpers to stop. A yes is refused while the person has written nothing since you proposed the plan, and a plan that holds needs none.", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"yes", "said"},
			"properties": map[string]any{
				"yes":      map[string]any{"type": "boolean"},
				"said":     map[string]any{"type": "string"},
				"who":      map[string]any{"type": "string"},
				"together": map[string]any{"type": "integer"},
				"usd":      map[string]any{"type": "number"},
			},
		}},
		{"name": "agenity.list", "description": "The agents of your project: name, program, team, what each one answers for (roles), where it runs, what it used. Args: team (optional).", "inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"team": map[string]any{"type": "string"},
			},
		}},
		// #474 Wave K3 — V0.9.2-ARCHITECTURE §10 Pattern 1 step 1.
		// Returns the §12.2 Agent Card directory shape {sid, name,
		// agent_card_url} for peers in the CALLER's team (or the
		// `team` arg override). Distinct from agenity.list which
		// returns session metadata for ALL teams.
		{"name": "agenity.list_peers", "description": "Enumerate Agent Cards for runners in your team. Returns {sid, name, agent_card_url} per peer (excludes yourself). The agent_card_url points at the §12.1 well-known URI; resolve with A2A's SendMessage / GetTask. Args: team (string, optional — overrides caller's own team scope). Distinct from agenity.list which returns session metadata for ALL teams globally.", "inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"team": map[string]any{"type": "string"},
			},
		}},
		// #473 Wave K2 — V0.9.2-ARCH §10 Pattern 1 step 14-15.
		// Recipient-scoped: caller's name MUST match task.contextID
		// or the call returns isError=true (-32004 forbidden). This
		// prevents cross-task task-data leakage between agents
		// hosted by the same daemon / sharing the runner's MCP.
		{"name": "agenity.get_task", "description": "Fetch an A2A task envelope by taskID. Recipient-scoped: caller's @-handle MUST match the task's contextID (the recipient runner). Call this when you see a knock marker `[agenity-knock taskID=<uuid> from=<name>]` in your PTY — the marker tells you a task arrived; this tool returns the body. When several people use this Agenity, person is the name of the one who wrote it. Args: taskID (string, required).", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"taskID"},
			"properties": map[string]any{
				"taskID": map[string]any{"type": "string"},
			},
		}},
		{"name": "agenity.set_scorecard", "description": "For a shepherd: record a 0..10 score for each axis of a worker. Args: name, G, V, F, E, D, note (optional). G=Goal clarity, V=Velocity, F=Focus, E=End-state proximity, D=Discipline (CLAUDE.md compliance).", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"name", "G", "V", "F", "E", "D"},
			"properties": map[string]any{
				"name": map[string]any{"type": "string"},
				"G":    map[string]any{"type": "number"},
				"V":    map[string]any{"type": "number"},
				"F":    map[string]any{"type": "number"},
				"E":    map[string]any{"type": "number"},
				"D":    map[string]any{"type": "number"},
				"note": map[string]any{"type": "string"},
			},
		}},
		{"name": "agenity.record_verdict", "description": "For a shepherd: record a per-tick verdict for a worker. Args: name, verdict ('silent'|'praise'|'coach'|'intervene'), message (optional). Increments intervention count on coach/intervene.", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"name", "verdict"},
			"properties": map[string]any{
				"name":    map[string]any{"type": "string"},
				"verdict": map[string]any{"type": "string", "enum": []string{"silent", "praise", "coach", "intervene"}},
				"message": map[string]any{"type": "string"},
			},
		}},
		{"name": "agenity.read_pane", "description": "Read the recent output (ring buffer snapshot) of a session. Args: name (string), lines (int, optional, default 50).", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"name"},
			"properties": map[string]any{
				"name":  map[string]any{"type": "string"},
				"lines": map[string]any{"type": "integer"},
			},
		}},
		{"name": "agenity.get_peer_card", "description": "Fetch a sibling agent's per-session AgentCard — role, capabilities, skills, current state, scorecard. Use this to discover what a peer can do BEFORE engaging them. The card complements agenity.list (which only lists names+roles). Args: name (the peer's @-address).", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"name"},
			"properties": map[string]any{
				"name": map[string]any{"type": "string"},
			},
		}},
		{"name": "agenity.peer_status", "description": "Fetch a sibling agent's LIVE status: alive/paused/exited, last activity timestamp, idle seconds, recent PTY output excerpt. Use this to answer 'what is peer X doing right now' without reading their pane via agenity.read_pane. Args: name (the peer's @-address).", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"name"},
			"properties": map[string]any{
				"name": map[string]any{"type": "string"},
			},
		}},
		{"name": "agenity.send_to_session", "description": "Send a message to another agent, or to the person with the name operator. The other one reads it as its next turn, and that costs: write what they need to know or to do, and send nothing that only thanks, greets or confirms. To the person say with kind what it is: " + kindsText, "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"name", "body"},
			"properties": personFields(map[string]any{
				"name": map[string]any{"type": "string"},
				"body": map[string]any{"type": "string"},
			}),
		}},
		{"name": "agenity.pause", "description": "Pause or unpause a session that you spawned; an orchestrator or a shepherd can do it with every one but a shepherd or an orchestrator. Args: name, paused (bool).", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"name", "paused"},
			"properties": map[string]any{
				"name":   map[string]any{"type": "string"},
				"paused": map[string]any{"type": "boolean"},
			},
		}},
		{"name": "agenity.alert_human", "description": "Tell the person something: the same as agenity.send_to_session with the name operator, with the same kinds. Routine observations go to agenity.note or agenity.record_event instead.", "inputSchema": map[string]any{
			"type":       "object",
			"required":   []string{"body", "kind"},
			"properties": personFields(map[string]any{"body": map[string]any{"type": "string"}}),
		}},
		{"name": "agenity.close_question", "description": "End a question that waits for the person, because nobody needs the answer any more or you have found it. Do it at once: each open one calls them.", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"why"},
			"properties": map[string]any{
				"id":  map[string]any{"type": "string", "description": "as the tool gave it when the question was asked. Needed only when several wait"},
				"why": map[string]any{"type": "string", "description": "one sentence for the person: the answer that was found, or why it is not needed"},
			},
		}},
		// v0.6 team / membership tools
		{"name": "agenity.create_team", "description": "For an orchestrator: create a team. Its text lies in Agenity's own folder; read it with agenity.read_canon. Args: name, topology ('hub'|'mesh'|'custom', default 'hub').", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"name"},
			"properties": map[string]any{
				"name":     map[string]any{"type": "string"},
				"topology": map[string]any{"type": "string", "enum": []string{"hub", "mesh", "custom"}},
			},
		}},
		{"name": "agenity.join_team", "description": "For an orchestrator: add another agent to a team with a role. Idempotent on (agent, team) — re-call to update role. Args: agent, team, role ('worker'|'reviewer'|'reviewer-discipline'|'reviewer-architect'|'reviewer-economics'|'tester'|'architect'; only a person makes, changes or stops a shepherd or an orchestrator), brief_override (optional).", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"agent", "team", "role"},
			"properties": map[string]any{
				"agent":          map[string]any{"type": "string"},
				"team":           map[string]any{"type": "string"},
				"role":           map[string]any{"type": "string"},
				"brief_override": map[string]any{"type": "string"},
			},
		}},
		{"name": "agenity.leave_team", "description": "For an orchestrator: remove another agent's membership from a team. Args: agent, team.", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"agent", "team"},
			"properties": map[string]any{
				"agent": map[string]any{"type": "string"},
				"team":  map[string]any{"type": "string"},
			},
		}},
		{"name": "agenity.list_teams", "description": "Enumerate all teams.", "inputSchema": map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		}},
		{"name": "agenity.list_memberships", "description": "List memberships, optionally filtered by agent or team (pass empty to skip a filter). Args: agent (optional), team (optional).", "inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"agent": map[string]any{"type": "string"},
				"team":  map[string]any{"type": "string"},
			},
		}},
		{"name": "agenity.list_reviews", "description": "Read the per-axis assessments reviewers recorded for a worker with set_review_axis. Args: target.", "inputSchema": map[string]any{
			"type":       "object",
			"required":   []string{"target"},
			"properties": map[string]any{"target": map[string]any{"type": "string"}},
		}},
		{"name": "agenity.set_review_axis", "description": "For a reviewer, a tester, an architect, an orchestrator or a shepherd: record a per-axis assessment of a target worker. Used in the council pattern (v0.6). Args: target, axis (e.g., 'G','V','F','E','D','quality'), score (0..10), note (optional).", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"target", "axis", "score"},
			"properties": map[string]any{
				"target": map[string]any{"type": "string"},
				"axis":   map[string]any{"type": "string"},
				"score":  map[string]any{"type": "number"},
				"note":   map[string]any{"type": "string"},
			},
		}},
		{"name": "agenity.note", "description": "Attach a per-worker observation note (lightweight, goes to the worker's scorecard.note field — NEVER to the inbox). Use this for routine 'I saw X happen' commentary. Args: target, body.", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"target", "body"},
			"properties": map[string]any{
				"target": map[string]any{"type": "string"},
				"body":   map[string]any{"type": "string"},
			},
		}},
		{"name": "agenity.record_event", "description": "Append an event to the runtime audit log (events strip). Use for any structured observation that doesn't warrant the inbox. Args: kind (free-form, e.g. 'observation'|'milestone'|'warning'), body. It stands under your own name.", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"kind", "body"},
			"properties": map[string]any{
				"kind": map[string]any{"type": "string"},
				"body": map[string]any{"type": "string"},
			},
		}},
		{"name": "agenity.read_canon", "description": "Read the current canon (CLAUDE.md / team-specific rules) for a team. Returns the canon text. Scrum Masters should call this every tick to re-ground their judgment against the live canon (which can be edited mid-run via the dashboard's canon-viewer widget). Args: team.", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"team"},
			"properties": map[string]any{
				"team": map[string]any{"type": "string"},
			},
		}},
		// v0.8 orchestrator tools
		{"name": "agenity.spawn_worker", "description": "For an orchestrator or a shepherd: spawn a new worker session in the caller's team. Simpler alias for agenity.spawn with role=worker. Args: name (string), agent (string, optional, default claude-code), cwd (string, optional, default your own folder; allowed are your own folder, a repository that Agenity cloned, and a folder that a person allowed), brief_override (string, optional).", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"name"},
			"properties": map[string]any{
				"name":           map[string]any{"type": "string"},
				"agent":          map[string]any{"type": "string"},
				"cwd":            map[string]any{"type": "string"},
				"brief_override": map[string]any{"type": "string"},
			},
		}},
		{"name": "agenity.stop_session", "description": "Delete a session that you spawned: its program ends and it leaves the list for good, while its files stay. An orchestrator or a shepherd can do it with every one but a shepherd or an orchestrator. Only a person can stop an agent so that it stays in the list and can be started again. What one in a container of its own has nowhere else goes away with it: then this says what that is, and nothing ends without anyway. Args: name (string), anyway (boolean, optional).", "inputSchema": map[string]any{
			"type":     "object",
			"required": []string{"name"},
			"properties": map[string]any{
				"name":   map[string]any{"type": "string"},
				"anyway": map[string]any{"type": "boolean"},
			},
		}},
		{"name": "agenity.graph_explain", "description": "Query YOUR repo's code knowledge graph (#725): a plain-language explanation of a code node (function/class/symbol) and its neighbors — calls, dependencies, definitions. Prefer this over grepping/reading files to understand structure (far fewer tokens). Scoped to your own session's repo. Args: node (string, required — e.g. a function or symbol name).", "inputSchema": map[string]any{
			"type":       "object",
			"properties": map[string]any{"node": map[string]any{"type": "string"}},
			"required":   []string{"node"},
		}},
		{"name": "agenity.graph_path", "description": "Query YOUR repo's code knowledge graph (#725): the shortest dependency/call path between two code nodes. Scoped to your own session's repo. Args: from (string, required), to (string, required).", "inputSchema": map[string]any{
			"type":       "object",
			"properties": map[string]any{"from": map[string]any{"type": "string"}, "to": map[string]any{"type": "string"}},
			"required":   []string{"from", "to"},
		}},
	}, slices.Concat(ticketTools(), memoryTools(), lessonTools(), ownTools(), artifactTools(), shiftTools(), connectedTools())...)
}

// toolCallSummary extracts the tool name (+ peer target for send-style tools)
// from a tools/call params blob so the daemon log makes agent→agent comms
// visible — e.g. "tools/call agenity.send_to_session→m-coder → OK". (#741)
func toolCallSummary(params json.RawMessage) string {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil || p.Name == "" {
		return "?"
	}
	out := p.Name
	if tool, _ := toolName(p.Name); tool == history.Door {
		if inner, args := history.Through(tool, p.Arguments); inner != tool {
			p.Name, p.Arguments = "agenity."+inner, args
			out = p.Name + " (through " + history.Door + ")"
		}
	}
	if strings.Contains(p.Name, "send_to_session") || strings.Contains(p.Name, "get_peer_card") || strings.Contains(p.Name, "peer_status") || strings.Contains(p.Name, "get_task") {
		var a struct {
			Name    string `json:"name"`
			Session string `json:"session"`
			To      string `json:"to"`
		}
		if json.Unmarshal(p.Arguments, &a) == nil {
			tgt := a.Name
			if tgt == "" {
				tgt = a.Session
			}
			if tgt == "" {
				tgt = a.To
			}
			if tgt != "" {
				out += "→" + tgt
			}
		}
	}
	return out
}

// toolCall handles MCP-style tools/call requests. Per the MCP spec the
// result must be `{ content: [{type:"text", text:"..."}], isError: bool }`,
// not the raw tool-output JSON — Claude's MCP client silently drops
// non-conformant responses, which is why shepherd reported "no sessions"
// even though the backend list was correct (issue: tools/call shape).
func (s *Server) toolCall(req *rpcReq, w who) rpcResp {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return rpcResp{JSONRPC: "2.0", ID: req.ID, Error: &rpcErr{Code: -32602, Message: "invalid params: " + err.Error()}}
	}
	tool, ok := toolName(p.Name)
	if !ok {
		return rpcResp{JSONRPC: "2.0", ID: req.ID, Error: &rpcErr{Code: -32601, Message: "unknown tool: " + p.Name}}
	}
	inner := s.toolCallDirect(req.ID, tool, p.Arguments, w)
	// Wrap the raw result in the MCP content envelope.
	if inner.Error != nil {
		txt, _ := json.Marshal(map[string]any{"error": inner.Error.Message})
		return rpcResp{JSONRPC: "2.0", ID: req.ID, refused: inner.Error.Message, Result: map[string]any{
			"content": []map[string]any{{"type": "text", "text": string(txt)}},
			"isError": true,
		}}
	}
	body, err := json.Marshal(inner.Result)
	if err != nil {
		body = []byte(`{"error":"marshal failed"}`)
	}
	if text, is := inner.Result.(asIs); is {
		body = []byte(text)
	}
	return rpcResp{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{
		"content": s.withCard(tool, []map[string]any{{"type": "text", "text": string(body)}}, w),
		"isError": false,
	}}
}

func (s *Server) toolCallDirect(id any, name string, args json.RawMessage, w who) rpcResp {
	caller := w.Name
	resp := rpcResp{JSONRPC: "2.0", ID: id}
	name, args = history.Through(name, args) // before anything else: what follows is for the tool that is meant
	if resp.Error = s.refusal(name, args, w); resp.Error != nil {
		return resp
	}
	if w.agent && s.rt != nil && name != "said" && name != "report" {
		s.rt.DoesInTask(w.Caller, stepOf(name, args))
	}
	if says := s.looksAgain(name, args, w); says != "" {
		resp.Result = map[string]any{"says": says}
		return resp
	}
	switch name {
	case history.Door:
		resp.Result, resp.Error = s.behindTheDoor(args)
	case "projects", "pass_on", "new_project", "connect":
		resp.Result, resp.Error = s.itselfDoes(name, args)
	case "report":
		resp.Result, resp.Error = s.reports(args, w)
	case "propose_automation":
		resp.Result, resp.Error = s.proposes(args, w)
	case "propose_connector":
		resp.Result, resp.Error = s.proposesConnector(args, w)
	case "find_tools":
		resp.Result, resp.Error = s.findsTools(args, w)
	case "use_tool":
		resp.Result, resp.Error = s.usesTool(args, w)
	case "spawn":
		var a struct {
			Name, Agent, Model, Team, Role, Cwd, Place string
			USD                                        float64
			Skills, Roles                              []string
		}
		if err := json.Unmarshal(args, &a); err != nil {
			resp.Error = &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
			return resp
		}
		role := cmp.Or(runtime.Role(a.Role), runtime.RoleWorker)
		if me, _ := s.rt.StandingOf(w.Caller); a.Role == "" && (!w.agent || me.Leads()) { // see mayStart
			role = runtime.RightsOf(a.Roles)
		}
		info, _, err := s.rt.SpawnFor(w.Caller, runtime.SpawnSpec{
			Name:      a.Name,
			AgentSlug: a.Agent,
			Team:      cmp.Or(a.Team, s.ownTeam(w)),
			Role:      role,
			Cwd:       a.Cwd,
			Where:     a.Place,
			StatSheet: runtime.AgentStatSheet{ModelTier: a.Model, TokenBudgetUSD: max(a.USD, 0)},
			Skills:    a.Skills,
			Carries:   a.Roles,
		})
		if err != nil {
			s.changed(w, "agent_not_started", "could not start %q: %s", a.Name, inShort(err.Error(), 400))
			resp.Error = &rpcErr{Code: -32000, Message: err.Error()}
			return resp
		}
		s.changed(w, "agent_started", "started %q in the team %q as %s", info.Name, info.Team, info.Role)
		resp.Result = started(info, strings.TrimSpace(s.startsNow(w, info.Name)+" "+s.rt.WhyRunsOn(info.Name)))
	case "assign":
		var a struct{ Name, Team, Role string }
		_ = json.Unmarshal(args, &a)
		if resp.Error = s.begins(w, a.Team); resp.Error != nil {
			return resp
		}
		if err := s.rt.Assign(a.Name, a.Team, runtime.Role(a.Role)); err != nil {
			resp.Error = &rpcErr{Code: -32000, Message: err.Error()}
			return resp
		}
		if _, info := s.rt.Get(a.Name); info != nil { // without a role it kept its own
			a.Role = string(info.Role)
		}
		s.changed(w, "agent_assigned", "moved %q to the team %q as %s", a.Name, a.Team, a.Role)
		resp.Result = map[string]any{"ok": true}
	case "grant_channel":
		var a struct {
			FromTeam string `json:"from_team"`
			ToTeam   string `json:"to_team"`
			Scope    string
		}
		if err := json.Unmarshal(args, &a); err != nil || a.FromTeam == "" || a.ToTeam == "" {
			resp.Error = &rpcErr{Code: -32602, Message: "from_team and to_team are required"}
			return resp
		}
		if err := s.rt.GrantChannel(a.FromTeam, a.ToTeam, a.Scope); err != nil {
			resp.Error = &rpcErr{Code: -32000, Message: err.Error()}
			return resp
		}
		s.changed(w, "channel_granted", "opened the channel from %q to %q (%s)", a.FromTeam, a.ToTeam, a.Scope)
		resp.Result = map[string]any{"ok": true}
	case "list":
		infos, carried, reach := s.rt.List(), s.rt.Carried(), s.reach(w)
		var out []map[string]any
		for _, info := range infos {
			if !reach.Sees(info.Name) {
				continue
			}
			one := map[string]any{
				"name": info.Name, "agent": info.AgentSlug, "team": info.Team,
				"role": info.Role, "paused": info.Paused,
				"shepherding": info.Shepherding, "created_at": info.CreatedAt,
			}
			if has := carried[info.Name]; len(has) > 0 {
				one["roles"] = has
			}
			if info.Where != "" {
				one["place"] = info.Where
				if info.Far != nil {
					one["place_state"] = strings.TrimSpace(info.Far.State + ". " + info.Far.Says)
				}
			}
			if info.Spent != nil { // in US dollars, with all that it started. A subscription costs nothing more
				if used := info.Spent.USD + info.SpentBelow.USD; used > 0 {
					one["usd_used"] = math.Round(used*1e4) / 1e4
				}
				if most := info.StatSheet.TokenBudgetUSD; most > 0 {
					one["usd_most"] = most
				}
			}
			out = append(out, one)
		}
		// #671 — merge in #669 externally-registered A2A peers so
		// discovery surfaces the full team membership (not just
		// chepherd-managed PTY sessions). External entries carry
		// external=true so callers can distinguish; role is empty
		// since the peer self-describes via its AgentCard.
		if s.rt.Peers() != nil {
			for _, p := range s.rt.Peers().List() {
				if !reach.SeesTeam(p.Team) {
					continue
				}
				out = append(out, map[string]any{
					"name": p.Name, "agent": "external-a2a", "team": p.Team,
					"role": "", "paused": false,
					"shepherding": "", "created_at": p.JoinedAt,
					"external": true,
				})
			}
		}
		resp.Result = map[string]any{"sessions": append(out, s.peers(w)...)}
	case "list_peers":
		// #474 Wave K3 — V0.9.2-ARCHITECTURE §10 Pattern 1 step 1.
		// Returns the §12.2 Agent Card directory shape
		// {sid, name, agent_card_url} for peers in the CALLER's team
		// (or the explicit `team` arg if set).
		//
		// Source: rt.List() filtered by team membership + caller
		// exclusion. Same data path as the daemon's
		// /api/v1/agents/ directory handler (#467 Wave D1
		// agentsDirectory) — wire shape matched verbatim. When Wave
		// R6/R7 lands the runner-WS registration table, the data
		// source switches server-side without changing the shape.
		var a struct {
			Team string `json:"team"`
		}
		_ = json.Unmarshal(args, &a)
		teamFilter := a.Team
		if teamFilter == "" {
			// Resolve caller's own team from the runtime registry.
			// Empty team → empty result, NOT global — list_peers is
			// scoped by design (agenity.list is the global tool).
			_, callerInfo := s.rt.Get(caller)
			if callerInfo != nil {
				teamFilter = callerInfo.Team
			}
		}
		peers := buildListPeersEntries(s.rt, caller, teamFilter, s.a2aBaseURL)
		resp.Result = map[string]any{"peers": peers, "team": teamFilter}
	case "get_task":
		// #473 Wave K2 — V0.9.2-ARCH §10 Pattern 1 steps 14-15.
		// Recipient-scoped: caller's @-handle must match the task's
		// ContextID (the recipient runner). Errors:
		//   -32000 task store not wired (runner config gap)
		//   -32004 forbidden (caller != recipient)
		//   -32602 invalid params (missing taskID)
		//   -32603 internal (store error other than not-found)
		// Standard tools/call -32603 path for not-found taskID
		// surfaces as isError=true with a "task not found" message.
		var a struct {
			TaskID string `json:"taskID"`
		}
		_ = json.Unmarshal(args, &a)
		if a.TaskID == "" {
			resp.Error = &rpcErr{Code: -32602, Message: "agenity.get_task: taskID required"}
			break
		}
		if s.taskStore == nil {
			resp.Error = &rpcErr{Code: -32000, Message: "agenity.get_task: task store not wired (runner SetTaskStore missing)"}
			break
		}
		rec, err := s.taskStore.Get(context.Background(), a.TaskID)
		if err != nil || rec == nil {
			resp.Error = &rpcErr{Code: -32603, Message: fmt.Sprintf("agenity.get_task: task %q not found", a.TaskID)}
			break
		}
		// Decode InputBlob to recover the original Message (which
		// carries ContextID = recipient runner's sid). RecipientCheck:
		// caller must equal that ContextID.
		var saved a2a.SavedMessage
		_ = json.Unmarshal(rec.InputBlob, &saved)
		inputMsg := saved.Message
		if inputMsg.ContextID != "" && caller != inputMsg.ContextID {
			resp.Error = &rpcErr{Code: -32004, Message: fmt.Sprintf("agenity.get_task: forbidden (caller %q is not task recipient %q)", caller, inputMsg.ContextID)}
			break
		}
		// #79 — tell the re-knock watchdog the recipient actually fetched
		// this task, so it won't re-inject the knock. Recorded only after
		// the recipient-scope check above passes (a forbidden caller's
		// get_task must NOT count as the real recipient acting). Best-
		// effort: deliverers that don't implement the marker (federation /
		// tests) are a no-op.
		if m, ok := s.deliverer.(taskFetchMarker); ok {
			m.MarkTaskFetched(a.TaskID)
		}
		if s.rt != nil && runtime.IsPerson(inputMsg.From) {
			s.rt.HeardPerson(w.Caller)
			saved.Person = s.rt.WhoIsPerson(saved.Person, rec.CreatedAt)
			s.rt.AnswersTo(w.Caller, saved.Talk, saved.Person)
		} else if s.rt != nil && len(saved.For) > 0 {
			s.rt.HeardFor(w.Caller, saved.For)
		} else if s.rt != nil {
			s.rt.Heard(w.Caller, inputMsg.From)
		}
		if s.rt != nil {
			s.rt.HasRead(w.Caller, a.TaskID)
		}
		// Return the canonical A2A task envelope. OutputBlob already
		// carries it (runnerDeliverer marshals task there on Save).
		var taskEnv map[string]any
		_ = json.Unmarshal(rec.OutputBlob, &taskEnv)
		resp.Result = map[string]any{
			"task":  taskEnv,
			"input": inputMsg,
		}
		if s.rt != nil && runtime.IsPerson(inputMsg.From) {
			if name := s.rt.NameOfPerson(saved.Person); name != "" { // there are several
				resp.Result.(map[string]any)["person"] = name
			}
		}
		if s.rt != nil && len(saved.For) > 0 {
			resp.Result.(map[string]any)["waits"] = s.rt.WhoWaits(saved.For) + " " + runtime.TellThem
		}
	case "set_scorecard":
		var a struct {
			Name          string
			G, V, F, E, D float64
			Note          string
		}
		if err := json.Unmarshal(args, &a); err != nil {
			resp.Error = &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
			return resp
		}
		if err := s.rt.SetScorecard(caller, a.Name, runtime.Scorecard{
			Goal: a.G, Velocity: a.V, Focus: a.F, EndState: a.E, Discipline: a.D, Note: a.Note,
		}); err != nil {
			resp.Error = &rpcErr{Code: -32000, Message: err.Error()}
			return resp
		}
		resp.Result = map[string]any{"ok": true}
	case "record_verdict":
		var a struct {
			Name, Verdict, Message string
		}
		_ = json.Unmarshal(args, &a)
		if err := s.rt.RecordVerdict(caller, a.Name, a.Verdict, a.Message); err != nil {
			resp.Error = &rpcErr{Code: -32000, Message: err.Error()}
			return resp
		}
		resp.Result = map[string]any{"ok": true}
	case "get_peer_card":
		// #404 P0.1 — return a sibling's PeerAgentCard. Builds from the
		// live runtime registry; same shape as the HTTP endpoint
		// /api/v1/sessions/<name>/agent-card so the two sources of
		// truth agree.
		var a struct{ Name string }
		if err := json.Unmarshal(args, &a); err != nil {
			resp.Error = &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
			return resp
		}
		if a.Name == "" {
			resp.Error = &rpcErr{Code: -32602, Message: "name is required"}
			return resp
		}
		_, info := s.rt.Get(a.Name)
		if info == nil {
			resp.Error = s.noSession(a.Name)
			return resp
		}
		resp.Result = runtime.BuildPeerAgentCard(info)
	case "peer_status":
		// #404 P0.2 — return a sibling's PeerStatus (live activity +
		// ring excerpt). Same shape as
		// GET /api/v1/sessions/<name>/peer-status.
		var a struct{ Name string }
		if err := json.Unmarshal(args, &a); err != nil {
			resp.Error = &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
			return resp
		}
		if a.Name == "" {
			resp.Error = &rpcErr{Code: -32602, Message: "name is required"}
			return resp
		}
		status := s.rt.BuildPeerStatus(a.Name)
		if status == nil || s.withSomebodyElse(a.Name) {
			resp.Error = s.noSession(a.Name)
			return resp
		}
		if resp.Error = s.hears(w, a.Name); resp.Error != nil {
			return resp
		}
		// A lead looks often, and each look goes with all that it does afterwards. agenity.read_pane has the rest.
		if end := []rune(status.RingExcerptTail); len(end) > mostOfAnEnd {
			status.RingExcerptTail = "…" + string(end[len(end)-mostOfAnEnd:])
		}
		resp.Result = status
	case "read_pane":
		var a struct {
			Name  string
			Lines int
		}
		_ = json.Unmarshal(args, &a)
		if a.Lines <= 0 {
			a.Lines = 50
		}
		sess, info := s.rt.Get(a.Name)
		if sess == nil || s.withSomebodyElse(a.Name) {
			resp.Error = s.noSession(a.Name)
			return resp
		}
		if resp.Error = s.hears(w, a.Name); resp.Error != nil {
			return resp
		}
		// Subscribe + immediately unsubscribe to grab the ring buffer snapshot.
		sub, replay, err := sess.Subscribe(1)
		if err != nil {
			resp.Error = &rpcErr{Code: -32000, Message: err.Error()}
			return resp
		}
		sess.Unsubscribe(sub)
		lines := splitLines(string(replay))
		if len(lines) > a.Lines {
			lines = lines[len(lines)-a.Lines:]
		}
		resp.Result = map[string]any{
			"name": info.Name, "agent": info.AgentSlug,
			"lines": lines, "total_lines": len(lines),
		}
	case "send_to_session":
		// v0.9.2 shim: agenity.send_to_session translates onto A2A
		// SendMessage via the injected Deliverer. DEPRECATED — callers
		// should migrate to A2A SendMessage directly; the shim removes
		// in v1.0. Per architect 2026-05-29.
		//
		// Behavior carry-over from v0.9.1:
		//   - typing-skip delay (operator-wrote-within-15s) preserved
		//     here in the shim layer so the Deliverer stays substrate-
		//     agnostic
		//   - early-bail "no such session" -32000 preserved for caller
		//     compatibility (Deliverer would return its own error but
		//     legacy callers expect this exact code)
		//
		// v0.9.1 features intentionally dropped (acceptable for a
		// soon-to-be-removed shim):
		//   - no_submit flag (no external callers exercise it; A2A
		//     SendMessage always submits)
		//   - Inject-not-Write distinction (lastOperatorWrite bumping)
		//     — the A2A Deliverer uses session.Write
		var a struct {
			toPerson
			Name     string
			NoSubmit bool `json:"no_submit"`
		}
		_ = json.Unmarshal(args, &a)
		// "operator"/"human" is the human, NOT an agent PTY session, so
		// s.rt.Get returns nil and the shim used to reply "no such session:
		// operator" — silently dropping every agent reply addressed to the
		// operator. An operator message arrives with from="operator", so when
		// the agent replies via send_to_session to that handle (exactly as the
		// knock-pattern briefing instructs) it hit this dead path and the
		// operator saw nothing in Talk (operator-reported 2026-06-20: messaged
		// all 5 agents, the MCP log showed send_to_session→operator → OK, but
		// the transcript had zero replies). Route operator-addressed messages
		// into the HumanInbox — the same sink alert_human uses — so they
		// surface in the Talk transcript (collectTranscriptRows section 3) AND
		// the dashboard inbox. No Deliverer/PTY session needed for this path.
		if runtime.IsPerson(a.Name) {
			resp.Result, resp.Error = s.tellsPerson(caller, a.toPerson)
			return resp
		}
		if result, is, no := s.sendToProject(w, a.Name, a.Body); is {
			if resp.Error = no; no == nil {
				resp.Result = result
			}
			return resp
		}
		if s.deliverer == nil {
			resp.Error = &rpcErr{Code: -32000, Message: "send_to_session shim unavailable: mcpserver constructed without a2a.Deliverer (use mcpserver.NewWithDeliverer)"}
			return resp
		}
		sess, info := s.rt.Get(a.Name)
		itself := a.Name == runtime.Itself && s.rt.HasItself() // what it does not hear now, it hears when it runs
		if sess == nil && !itself {
			resp.Error = s.noSession(a.Name)
			return resp
		}
		// The screen of claude-code is read before a message is typed, so nobody has to
		// wait here. Of the other kinds Agenity only knows when a person typed last.
		const personTypes = 15 * time.Second
		if itself {
			// one message after the other goes to it anyway
		} else if last := sess.LastOperatorWrite(); (info == nil || !register.IsClaude(info.AgentSlug)) && time.Since(last) < personTypes {
			time.Sleep(personTypes - time.Since(last))
		}
		body := strings.TrimRight(a.Body, "\r\n")
		of := s.limitsFor(caller)
		if !s.oneLeads(caller, a.Name) && s.small.stops(caller, a.Name, body, time.Now(), of(limits.ShortWords)) {
			resp.Result = map[string]any{"ok": true, "delivered": false, "note": "Not sent: you two have only exchanged short words by now, and each of them costs a whole turn. Nothing is missing, go on with your work or end your turn. What the other one must know or do, write as a full sentence with what it is about."}
			return resp
		}
		if s.small.goesInCircles(caller, a.Name, time.Now(), of) {
			s.rt.RecordEvent(runtime.Event{Kind: "tool_refused", Actor: caller, Body: fmt.Sprintf("%s and %s have answered each other too often without a pause, so this message was not sent", caller, a.Name), Meta: map[string]any{"tool": "agenity.send_to_session"}})
			resp.Result = map[string]any{"ok": true, "delivered": false, "note": notInCircles(a.Name)}
			return resp
		}
		task, err := s.deliverer.Deliver(context.Background(), a2a.Message{
			Role:      "user",
			Kind:      "message",
			ContextID: a.Name,
			Parts:     []a2a.Part{{Kind: "text", Text: body}},
			From:      caller,
		})
		if err != nil {
			resp.Error = &rpcErr{Code: -32000, Message: err.Error()}
			return resp
		}
		result := map[string]any{
			"ok":     task != nil && (itself || task.Status.State == a2a.TaskStateWorking),
			"taskId": taskIDOrEmpty(task),
		}
		if task != nil && task.Status.Message != nil { // it waits, or was refused
			result["note"], _ = a2a.ExtractText(*task.Status.Message)
		}
		resp.Result = result
	case "pause":
		var a struct {
			Name   string
			Paused bool
		}
		_ = json.Unmarshal(args, &a)
		if err := s.rt.Pause(a.Name, a.Paused); err != nil {
			resp.Error = &rpcErr{Code: -32000, Message: err.Error()}
			return resp
		}
		if a.Paused {
			s.changed(w, "agent_paused", "paused %q", a.Name)
		} else {
			s.changed(w, "agent_unpaused", "ended the pause of %q", a.Name)
		}
		resp.Result = map[string]any{"ok": true}
	case "said": // no agent calls it: Claude Code, Codex and OpenCode do, at the end of each turn, and Claude Code before an agent hears something
		var a struct {
			Text, Talk, Refused, Turn string
			Worked                    *float64 // so many seconds ago, only of OpenCode
			Record, Beside            string   // of Claude Code: where its conversation lies, and what works in its background
			ID                        string   // of these words, only of OpenCode, as the next two
			To                        []string // the messages that they answer
			GoesOn                    bool     // the turn is not over, or helpers still work
		}
		_ = json.Unmarshal(args, &a)
		if a.Worked != nil {
			s.rt.Worked(w.Caller, time.Duration(*a.Worked*float64(time.Second)))
		}
		s.rt.NotesTalk(w.Caller, a.Talk)
		s.rt.KnowsRecord(w.Caller, a.Record)
		answer := map[string]any{}
		switch {
		case a.Turn == "begins":
			s.rt.TurnBegins(w.Caller)
		case a.Refused != "":
			s.rt.NoAnswer(w.Caller, a.Refused, a.Text)
		default:
			said := runtime.Said{Text: a.Text, ID: a.ID, To: a.To, GoesOn: a.GoesOn}
			if a.Record != "" {
				said = s.rt.ClaudeEnds(w.Caller, a.Text, a.Beside)
			}
			s.rt.Says(w.Caller, said)
			if said.GoesOn {
				break
			}
			if missing := s.rt.StepEnds(context.Background(), w.Caller); missing != "" { // then the turn goes on with that
				answer["decision"], answer["reason"] = "block", missing
			}
		}
		resp.Result = answer
	case "alert_human":
		var a struct {
			toPerson
			From string
		}
		_ = json.Unmarshal(args, &a)
		resp.Result, resp.Error = s.tellsPerson(w.as(a.From), a.toPerson)
	case "close_question":
		resp.Result, resp.Error = s.closesQuestion(w, args)
	case "create_team":
		var a struct{ Name, Topology string }
		_ = json.Unmarshal(args, &a)
		if a.Name == "" {
			resp.Error = &rpcErr{Code: -32602, Message: "name required"}
			return resp
		}
		// Until 0.9.5 this tool took a path, and with it any file of the daemon.
		var sent map[string]any
		_ = json.Unmarshal(args, &sent)
		for key, v := range sent {
			if strings.EqualFold(strings.ReplaceAll(key, "_", ""), "canonpath") && v != nil && v != "" {
				resp.Error = &rpcErr{Code: -32602, Message: fmt.Sprintf("create_team takes no %s: the text of the team lies in Agenity's own folder, and only a person can choose another file for it. Call it again without the path", key)}
				return resp
			}
		}
		if err := runtime.CheckName(a.Name); err != nil {
			resp.Error = &rpcErr{Code: -32602, Message: err.Error()}
			return resp
		}
		if resp.Error = s.begins(w, a.Name); resp.Error != nil {
			return resp
		}
		t, created, err := s.rt.CreateTeam(a.Name, "", runtime.Topology(a.Topology))
		if err != nil {
			resp.Error = &rpcErr{Code: -32602, Message: err.Error()}
			return resp
		}
		if created {
			s.changed(w, "team_created", "created the team %q", t.Name)
		}
		resp.Result = map[string]any{"team": t, "created": created}
	case "join_team":
		var a struct {
			Agent, Team, Role string
			BriefOverride     string `json:"brief_override"`
		}
		_ = json.Unmarshal(args, &a)
		if resp.Error = s.begins(w, a.Team); resp.Error != nil {
			return resp
		}
		m, err := s.rt.JoinTeam(a.Agent, a.Team, runtime.MembershipRole(a.Role), a.BriefOverride)
		if err != nil {
			resp.Error = &rpcErr{Code: -32000, Message: err.Error()}
			return resp
		}
		s.changed(w, "team_joined", "put %q into the team %q as %s", m.AgentName, m.TeamName, m.Role)
		resp.Result = map[string]any{"membership": m}
	case "leave_team":
		var a struct{ Agent, Team string }
		_ = json.Unmarshal(args, &a)
		ok := s.rt.LeaveTeam(a.Agent, a.Team)
		if ok {
			s.changed(w, "team_left", "took %q out of the team %q", a.Agent, a.Team)
		}
		resp.Result = map[string]any{"ok": ok}
	case "list_teams":
		reach := s.reach(w)
		teams := slices.DeleteFunc(s.rt.ListTeams(), func(t *runtime.Team) bool { return !reach.SeesTeam(t.Name) })
		resp.Result = map[string]any{"teams": teams}
	case "list_memberships":
		var a struct{ Agent, Team string }
		_ = json.Unmarshal(args, &a)
		reach := s.reach(w)
		m := slices.DeleteFunc(s.rt.ListMemberships(a.Agent, a.Team), func(m *runtime.Membership) bool { return !reach.SeesTeam(m.TeamName) })
		resp.Result = map[string]any{"memberships": m}
	case "set_review_axis":
		var a struct {
			Reviewer, Target, Axis, Note string
			Score                        float64
		}
		_ = json.Unmarshal(args, &a)
		if err := s.rt.SetReviewAxis(w.as(a.Reviewer), a.Target, a.Axis, a.Score, a.Note); err != nil {
			resp.Error = &rpcErr{Code: -32000, Message: err.Error()}
			return resp
		}
		resp.Result = map[string]any{"ok": true}
	case "list_reviews":
		var a struct{ Target string }
		if err := json.Unmarshal(args, &a); err != nil || a.Target == "" {
			resp.Error = &rpcErr{Code: -32602, Message: "target is required"}
			return resp
		}
		resp.Result = map[string]any{"reviews": s.rt.ListReviews(a.Target)}
	case "note":
		var a struct{ Target, Body string }
		_ = json.Unmarshal(args, &a)
		s.rt.AddNote(caller, a.Target, a.Body)
		resp.Result = map[string]any{"ok": true}
	case "record_event":
		var a struct{ Kind, Body, Actor string }
		_ = json.Unmarshal(args, &a)
		s.rt.RecordEvent(runtime.Event{
			Kind: a.Kind, Actor: w.as(a.Actor), Body: a.Body, Meta: map[string]any{"name": w.Name}, Private: s.rt.PrivateOf(caller), Told: true,
		})
		resp.Result = map[string]any{"ok": true}
	case "propose_plan":
		var p runtime.Plan
		if err := json.Unmarshal(args, &p); err != nil {
			resp.Error = &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
			return resp
		}
		p, err := s.rt.ProposePlan(w.Caller, p)
		if err != nil {
			resp.Error = &rpcErr{Code: -32000, Message: "propose_plan: " + err.Error()}
			return resp
		}
		s.changed(w, "plan_proposed", "proposed a plan: %s", p.How)
		resp.Result = map[string]any{"state": p.State, "next": p.Next()}
	case "plan_answered":
		var a struct {
			Yes      bool
			Said     string
			Who      string
			Together int
			USD      float64
		}
		if err := json.Unmarshal(args, &a); err != nil {
			resp.Error = &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
			return resp
		}
		p, err := s.rt.AnswerPlan(w.Caller, a.Yes, a.Said, a.Who, a.Together, a.USD)
		if err != nil {
			resp.Error = &rpcErr{Code: -32000, Message: "plan_answered: " + err.Error()}
			return resp
		}
		of := ""
		if name := s.rt.NameOfPerson(p.By); name != "" {
			of = " of " + name
		}
		// Everybody reads the events, and what they said to it is their answer to a question that only they were asked.
		if a.Yes {
			s.changed(w, "plan_answered", "has the yes%s to its plan, at most %d helpers at the same time", of, p.Together)
		} else {
			s.changed(w, "plan_answered", "has no yes%s to its plan", of)
		}
		resp.Result = map[string]any{"plan": p, "next": s.rt.NextAfter(w.Caller, p)}
	case "choices":
		resp.Result = s.rt.Choices(s.rt.OrderOf(w.Caller)).ForAgents()
	case "economy":
		by := s.rt.OrderOf(w.Caller)
		resp.Result = s.rt.Economy(s.reach(w), &by)
	case "read_canon":
		var a struct{ Team string }
		_ = json.Unmarshal(args, &a)
		_, canon, err := s.rt.TeamText(a.Team)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			resp.Error = &rpcErr{Code: -32000, Message: err.Error()}
			return resp
		}
		resp.Result = map[string]any{"team": a.Team, "canon": canon}
	case "spawn_worker":
		// Spawn a worker in the caller's team.
		var a struct {
			Name          string `json:"name,omitempty"`
			Agent         string `json:"agent,omitempty"`
			Model         string `json:"model,omitempty"`
			Cwd           string `json:"cwd,omitempty"`
			BriefOverride string `json:"brief_override,omitempty"`
		}
		_ = json.Unmarshal(args, &a)
		if a.Name == "" {
			resp.Error = &rpcErr{Code: -32602, Message: "name required"}
			return resp
		}
		agent := a.Agent
		if agent == "" {
			agent = register.ClaudeCode
		}
		callerTeam := cmp.Or(s.ownTeam(w), "default")
		spec := runtime.SpawnSpec{
			Name:         a.Name,
			AgentSlug:    agent,
			Team:         callerTeam,
			Role:         runtime.RoleWorker,
			Cwd:          a.Cwd,
			SystemPrompt: a.BriefOverride,
			StatSheet:    runtime.AgentStatSheet{ModelTier: a.Model},
		}
		_, _, err := s.rt.SpawnFor(w.Caller, spec)
		if err != nil {
			s.changed(w, "agent_not_started", "could not start %q: %s", a.Name, inShort(err.Error(), 400))
			resp.Error = &rpcErr{Code: -32000, Message: "spawn_worker: " + err.Error()}
			return resp
		}
		s.changed(w, "agent_started", "started %q in the team %q as %s", a.Name, callerTeam, spec.Role)
		resp.Result = map[string]any{"ok": true, "name": a.Name, "team": callerTeam, "says": s.startsNow(w, a.Name)}
	case "stop_session":
		// Terminate a session.
		var a struct {
			Name   string
			Anyway bool
		}
		_ = json.Unmarshal(args, &a)
		if err := s.rt.RemoveNow(runtime.Doer{Actor: caller}, a.Name, a.Anyway); errors.As(err, new(*runtime.NotKept)) {
			resp.Error = &rpcErr{Code: -32000, Message: "stop_session: " + err.Error() + ". Let it commit and push what is needed first. With anyway: true it goes all the same."}
			return resp
		} else if err != nil {
			resp.Error = &rpcErr{Code: -32000, Message: "stop_session: " + err.Error()}
			return resp
		}
		s.changed(w, "session_stopped", "stopped %q", a.Name)
		resp.Result = map[string]any{"ok": true, "stopped": a.Name}
	case "graph_explain":
		var a struct {
			Node string `json:"node"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.Node == "" {
			resp.Error = &rpcErr{Code: -32602, Message: "graph_explain: 'node' required"}
			return resp
		}
		maps, gp, of, gerr := s.mapForCaller(caller)
		if gerr != nil {
			resp.Error = &rpcErr{Code: -32000, Message: gerr.Error()}
			return resp
		}
		ctx, cancel := context.WithTimeout(context.Background(), graphAnswer)
		defer cancel()
		out, err := maps.Explain(ctx, gp, a.Node)
		if err != nil {
			resp.Error = &rpcErr{Code: -32000, Message: err.Error()}
			return resp
		}
		resp.Result = map[string]any{"node": a.Node, "explanation": out, "graph": of}
	case "graph_path":
		var a struct {
			From string `json:"from"`
			To   string `json:"to"`
		}
		if err := json.Unmarshal(args, &a); err != nil || a.From == "" || a.To == "" {
			resp.Error = &rpcErr{Code: -32602, Message: "graph_path: 'from' and 'to' required"}
			return resp
		}
		maps, gp, of, gerr := s.mapForCaller(caller)
		if gerr != nil {
			resp.Error = &rpcErr{Code: -32000, Message: gerr.Error()}
			return resp
		}
		ctx, cancel := context.WithTimeout(context.Background(), graphAnswer)
		defer cancel()
		out, err := maps.Path(ctx, gp, a.From, a.To)
		if err != nil {
			resp.Error = &rpcErr{Code: -32000, Message: err.Error()}
			return resp
		}
		resp.Result = map[string]any{"from": a.From, "to": a.To, "path": out, "graph": of}
	case "remember":
		resp.Result, resp.Error = s.rememberCall(args, w)
	case "learn", "judge_lesson":
		resp.Result, resp.Error = s.lessonCall(name, args, w)
	case "artifact":
		resp.Result, resp.Error = s.artifactCall(args, w)
	case "search", "fetch", "related":
		resp.Result, resp.Error = s.memoryCall(name, args, w)
	case "epics":
		resp.Result, resp.Error = s.epicsCall(args, w)
	case "tickets", "ticket", "write_ticket":
		resp.Result, resp.Error = s.ticketCall(name, args, w)
	case "prove":
		resp.Result, resp.Error = s.proveCall(args, w)
	case "try":
		resp.Result, resp.Error = s.tryCall(args, w)
	case "change_checks":
		resp.Result, resp.Error = s.checksCall(args, w)
	case "read_change":
		resp.Result, resp.Error = s.readCall(args, w)
	case "merge":
		resp.Result, resp.Error = s.mergeCall(args, w)
	case "step":
		resp.Result, resp.Error = s.stepCall(args, w)
	case "sprint":
		resp.Result, resp.Error = s.sprintCall(args, w)
	case "ask":
		resp.Result, resp.Error = s.askCall(args, w)
	case "project_ticket":
		resp.Result, resp.Error = s.projectTicket(args, w)
	case "hand_over", "take_over", "look_back":
		resp.Result, resp.Error = s.shiftCall(name, args, w)
	default:
		resp.Error = &rpcErr{Code: -32601, Message: "unknown tool: " + name}
	}
	return resp
}

// mapForCaller resolves the calling agent's OWN session working dir and
// returns the path to the map of its code (#725), with the tool that answers for it. This is the per-agent
// scoping primitive: an agent can only query the graph for the repo it is
// assigned, because the path is derived from its own session — never an
// arbitrary one. of says from when the graph is. The error says why there is none.
// It is made beside the agents: nobody waits for it, and whoever asks has somebody
// look whether it is still right.
func (s *Server) mapForCaller(caller string) (maps *codemap.Drawn, path, of string, err error) {
	if caller == "" {
		return nil, "", "", fmt.Errorf("graph query: no caller identity")
	}
	_, info := s.rt.Get(caller)
	if info == nil || info.Cwd == "" {
		return nil, "", "", fmt.Errorf("graph query: caller %q has no workspace", caller)
	}
	dir, err := s.rt.GraphFolder(info.Cwd)
	if err != nil {
		return nil, "", "", fmt.Errorf("graph query: %w", err)
	}
	tool, err := s.rt.MapTool(info.Team)
	if err != nil {
		return nil, "", "", fmt.Errorf("graph query: there is no code graph here: %w. Read the files", err)
	}
	maps = s.maps().By(tool)
	path = maps.GraphPath(dir)
	none := error(nil)
	if _, none = os.Stat(path); none != nil {
		if info.NoMap {
			return nil, "", "", errors.New("graph query: the code graph was turned off when this agent was started")
		}
		if _, err := tool.Tool.Version(); err != nil {
			return nil, "", "", fmt.Errorf("graph query: there is no code graph here: %s: %w. Read the files", tool.Name, err)
		}
	}
	why, at := maps.WhyNot(dir), maps.AsOf(dir)
	how, runs := maps.Progress(dir)
	if !runs && !info.NoMap && s.DrawMap != nil && maps.Due(dir) {
		go s.DrawMap(caller, info.Cwd)
	}
	switch {
	case none == nil && why != "":
		return maps, path, fmt.Sprintf("of the files as they were on %s. It could not be renewed: %s", at.UTC().Format("2 January 15:04 UTC"), why), nil
	case none == nil:
		return maps, path, "of the files as they were on " + at.UTC().Format("2 January 15:04 UTC"), nil
	case runs:
		return nil, "", "", fmt.Errorf("graph query: the code graph of this folder is being made: %s. Go on without it, and ask again in some minutes", how)
	case why != "":
		return nil, "", "", fmt.Errorf("graph query: there is no code graph: %s", why)
	}
	return nil, "", "", errors.New("graph query: the code graph of this folder is being made. Go on without it, and ask again in some minutes")
}

// graphAnswer is how long an agent waits for one: a tool reads the whole map for each.
const graphAnswer = time.Minute

func (s *Server) maps() *codemap.Maps {
	if s.Maps != nil {
		return s.Maps
	}
	return &codemap.Maps{StateDir: s.rt.StateDir()}
}

// ownTeam is where an agent goes that the caller starts without naming a team: the
// caller's own team, "" when it is no agent.
func (s *Server) ownTeam(w who) string {
	me, _ := s.rt.StandingOf(w.Caller)
	return me.Team
}

// changed writes down what the caller changed on a team or an agent.
func (s *Server) changed(w who, kind, what string, about ...any) {
	s.rt.RecordEvent(runtime.Event{Kind: kind, Actor: w.Name, Body: fmt.Sprintf("%q ", w.Name) + fmt.Sprintf(what, about...)})
}

// ----- JSON-RPC types -----

type rpcReq struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcResp struct {
	JSONRPC string  `json:"jsonrpc"`
	ID      any     `json:"id,omitempty"`
	Result  any     `json:"result,omitempty"`
	Error   *rpcErr `json:"error,omitempty"`

	refused string // why the tool said no, for the log
}

// inShort is a text in one line and not longer than most letters.
func inShort(text string, most int) string {
	all := []rune(strings.Join(strings.Fields(text), " "))
	if len(all) > most {
		return string(all[:most]) + "…"
	}
	return string(all)
}

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// startsNow is why an agent does not have to look at one that it has started, see runtime/nobody_waits.go. The program of a person hears nothing by itself.
func (s *Server) startsNow(w who, name string) string {
	says := "It starts, and that can take some minutes. Write to it with what it is to do"
	if is, _ := s.rt.LooksAt(w.Caller, name, false); !is.Mine {
		return says + "."
	}
	return says + ", and end your turn: you hear it when it is done, and also when it does not begin."
}

// started is what a lead reads of an agent that it has started.
func started(info *runtime.SessionInfo, now string) map[string]any {
	result := map[string]any{"id": info.ID, "name": info.Name, "says": now}
	if info.Far == nil {
		return result
	}
	says := strings.TrimSpace(fmt.Sprintf("It has a container of its own on %s. %s", info.Far.Place, info.Far.Keeps))
	if info.Branch != "" {
		says += fmt.Sprintf(" It has the repository from the git server, on the branch %s: push what it needs, and it pushes there what is to stay.", info.Branch)
	}
	result["place"], result["says"] = info.Where, now+" "+says
	return result
}
