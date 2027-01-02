// Package runtimehttp serves chepherd's runtime over HTTP + WebSocket
// for the web / mobile / TUI-remote clients.
//
// Routes:
//
//	GET    /healthz                       liveness
//	GET    /api/v1/sessions               list sessions (JSON)
//	GET    /api/v1/inbox                  what is for the person, see inbox.go
//	GET    /api/v1/sessions/{name}        describe one session
//	POST   /api/v1/sessions               spawn (JSON: name, agent, tribe, role, cwd)
//	DELETE /api/v1/sessions/{name}        stop
//	POST   /api/v1/sessions/{name}/pause  pause/unpause (JSON: paused bool)
//	WS     /api/v1/sessions/{name}/attach attach to live output + accept stdin
//
// The WS attach frame format is that of internal/ptyhost (binary
// frames of raw PTY bytes — see internal/ptyhost/LICENSE-NOTICE for the
// shape contract). Clients can use xterm.js directly.
package runtimehttp

import (
	"bufio"
	"cmp"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"golang.org/x/sync/singleflight"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/auth"
	"github.com/agenity-org/agenity/internal/automations"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/canon"
	"github.com/agenity-org/agenity/internal/catalog"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/federation"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/lessons"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/phones"
	"github.com/agenity-org/agenity/internal/profile"
	"github.com/agenity-org/agenity/internal/project"
	"github.com/agenity-org/agenity/internal/prompts"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/signedin"
	"github.com/agenity-org/agenity/internal/signin"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/steps"
	"github.com/agenity-org/agenity/internal/vault"
	"github.com/agenity-org/agenity/internal/webrtcrtc"
)

// Server hosts chepherd runtime endpoints. Caller is responsible for
// listening on a port + calling http.Serve(listener, server.Handler()).
type Server struct {
	rt        *runtime.Runtime
	Dashboard fs.FS             // optional: the built web part
	Vault     *vault.Vault      // optional: credential vault (nil = vault API returns 503)
	cloning   sync.Map          // folder → *cloneRun
	Auth      auth.AuthProvider // optional: auth provider (nil = no token validation, dev only)
	Scribe    *board.Scribe     // the log of what happens to the tickets, nil when nobody keeps one
	Memory    *memory.Keeper    // what the projects know, nil when nobody reads them
	Lessons   *lessons.Lessons  // what their agents have learned, nil without Memory
	Sources   *sources.Keeper   // what persons have connected from elsewhere, nil when no key can be kept

	Automations       *automations.Engine // see automations.go, nil when they cannot be read
	AutomationSecrets AutomationSecrets   // see automation_calls.go
	KeysAtStart       string              // the connector that the start names as the safe for secrets, "" when people choose it
	automationKeys    sync.Mutex          // held while an automation changes together with one of its secrets
	patience          time.Duration       // how long a stranger may take to send something, see forStrangers
	AuthToken         string              // bearer token required on /api/v1/* (#139) — empty disables enforcement
	Profile           *profile.Profile    // optional: deployment profile, surfaced via /healthz (#129)

	// v0.9.2 (#208): A2A endpoints — GET /.well-known/agent-card.json and
	// POST /jsonrpc. Wired by cmd/run.go before ServeOn; nil disables
	// (legacy callers / unit tests). authMiddleware bypasses these paths
	// because A2A advertises its own securitySchemes on the Agent Card.
	A2ACard   *a2a.AgentCard
	A2ARouter *a2a.Router
	// v0.9.3 #225 row A2 — SSE broker for SendStreamingMessage +
	// ResubscribeTask. nil disables /a2a/stream/* + the streaming
	// JSON-RPC methods return -32004.
	StreamBroker *a2a.StreamBroker

	// v0.9.3 #225 row B2 — ES256 signing-key lifecycle. JWKSBody is
	// the marshalled JSON published at /.well-known/jwks.json; empty
	// disables the endpoint. ES256Priv is the in-memory handle the
	// runtime uses to sign outbound JWTs (B3 — peers verify via JWKS
	// lookup against this body).
	JWKSBody  []byte
	ES256Priv *ecdsa.PrivateKey

	// KeyStore is the v0.9.4 #505 Wave T2 daemon-owned multi-key
	// signing store with rotation + overlap window. When non-nil it
	// supersedes the legacy single-key JWKSBody + ES256Priv fields:
	// JWKS handler serves KeyStore.JWKS() dynamically, jwt mint signs
	// via KeyStore.Sign (per-key kid). Runners never carry their own
	// signing keys; they verify inbound JWTs by fetching this daemon's
	// JWKS. Legacy fields are retained as fallback for unit tests that
	// construct Server without persistence.
	KeyStore *auth.KeyStore

	// HubURL is the central chepherd-hub the daemon is connected to
	// (#672); empty when hub mesh is disabled. Surfaced in /healthz so
	// the dashboard's Settings ▸ Mesh shows the REAL connection state
	// instead of a false-negative "start with --hub-url" hint (#693
	// review catch).
	HubURL string

	// Rounds are the checks after each push, nil when they are off.
	Rounds Rounds

	// What somebody brings along for a project that runs already, see arrive.go. Sorters and HomeOfPerson are others in a test.
	arriving     arrivals
	Sorters      Sorters
	HomeOfPerson string
	// toMerge is when Agenity told a lead that the main branch does not have the change of a ticket, by the repository and its number.
	toMerge sync.Map
	// Clusters are those somewhere else that call this Agenity, nil when it takes none.
	Clusters *Clusters
	// NewProject is told the address of each repository that Agenity has made, before an agent
	// works there: it gets its first ticket (internal/delivery). Nil for none.
	NewProject func(ctx context.Context, address string)
	// Projects are those on which other Agenities work too (projects.go). Nil turns them off.
	Projects *project.Projects
	// People are those who use this Agenity, nil in tests: then there is one person, without a name.
	People *people.People
	// Steps are those that need a key (docs/adr/0059), nil where none can run. StepWork is what the main branch has, and
	// MountedKeys are the names of the keys that the installation brings as files.
	Steps       *steps.Steps
	StepWork    StepWork
	MountedKeys func() []string
	// Company checks the sign-in of a company, nil without one. Then AuthToken is empty.
	Company *auth.OIDCProvider
	// SignIn is the sign-in service that the first person has connected, where no gate is set. TokenAt is the file with their own
	// sign-in token, which goes on working beside it.
	SignIn *signin.Keeper
	// There keeps what came of the sign-ins at services that people connect, nil when the store for keys is closed (docs/adr/0090).
	There    *signedin.Keeper
	TokenAt  string
	notTaken notTaken
	// PhoneLasts is how long a phone counts after the last sign-in of its person with the company, 0 for what the limits say.
	PhoneLasts time.Duration
	// Phones are those of the people, nil when they are off.
	Phones *phones.Phones
	// Invitation is the link to a project of somebody else with which Agenity was started. The
	// page asks about it until the person has said yes or no.
	Invitation     string
	invitationOver atomic.Bool

	// OrgID identifies this daemon's organization. Surfaced as the
	// iss claim in cross-org JWTs minted via /api/v1/federation/jwt
	// (#557 Wave F8.1). When empty, the cross-org mint endpoint
	// returns 503 ("not configured"). Production deploys set this
	// from cmd/run.go's --org-id flag / CHEPHERD_ORG_ID env.
	OrgID string

	// GrantCheck is the RBAC dispatch seam for POST /api/v1/jwt/mint
	// (#468 Wave D2). nil = default allow-all so the JWT pipeline is
	// exercisable end-to-end before the grant store lands. Wave D3
	// (#469) wires the persistence-backed check here without touching
	// the mint endpoint's wire shape.
	GrantCheck GrantCheckFn

	// GrantStore backs the §13 grant CRUD endpoints + the production
	// GrantCheck implementation (#469 Wave D3). nil disables the CRUD
	// surface (responds 503) — the JWT mint endpoint stays operational
	// in stub-allow-all mode in that case.
	GrantStore persistence.RBACGrantRepository

	// CrossOrgGrantCheck is the override seam for the cross-org federation
	// mint (#557 F8.1). When non-nil it is threaded into crossOrgGrantAdapter
	// as the explicit check function, taking precedence over GrantStore.
	// Use in tests or cmd/run.go to inject a store-backed allow/deny function
	// without touching the GrantStore field. nil + GrantStore nil → deny-all
	// (fail-closed, #639).
	CrossOrgGrantCheck func(callerOrg, scope string) error

	// AuditEventStore backs the §10-step-24 audit persistence +
	// GET /api/v1/audit/events query endpoint (#489 Wave AU2). nil
	// disables persistence — the AU1 stub-log path stays active so
	// the WS receiver doesn't fail open, but query API responds 503.
	AuditEventStore persistence.AuditEventRepository

	// DaemonOrgID is this daemon's org identifier. Stamped on every
	// audit event at ingest so cross-org events from federation peers
	// stay scoped to the receiver-daemon's org. Empty disables the
	// org-partition guard (dev / unit-test mode); production
	// deployments MUST set it.
	DaemonOrgID string

	// v0.9.3 #225 row C1 — federation orchestrator + cached agent-card
	// store. Federation is nil when --federation-registry-url is empty;
	// AgentCardStore is always set when persistence is wired (used by
	// the /api/v1/peers endpoint to enumerate cached peers).
	Federation     *federation.Federation
	AgentCardStore persistence.AgentCardRepository

	// FederationMTLS holds the daemon's federation leaf cert + pinned-
	// CA pool when --federation-mtls is enabled (#527 Wave T3.1).
	// cmd/run.go uses this to build the optional federation-facing
	// mTLS HTTP listener (`--federation-listen` flag) on a separate
	// port so cross-org peers terminate mTLS at the dedicated surface
	// while the dashboard listener stays plain TLS. nil = mTLS
	// disabled (dev/test default).
	FederationMTLS *federation.MTLSConfig
	// TaskStore is wired when persistence is enabled; surfaces the
	// A2A Task records for the dashboard's A2A Inbox tab (#225 row G2).
	TaskStore persistence.TaskRepository

	// SessionStore — #314 D4. Persisted-but-not-live session records
	// so the dashboard's reconciler sees what's available even when
	// the live runtime hasn't (yet) re-spawned them. Fixes the 5s 404
	// loop where the dashboard kept attaching to "full-stack".
	SessionStore persistence.SessionRepository

	// #655 epic #654 — ChannelStore backs the Team Transcript pane
	// (POST/GET /api/v1/teams/{name}/messages). Nil = transcript
	// endpoints return 503.
	ChannelStore persistence.ChannelRepository

	// Deliverer backs the Team Transcript POST fan-out — each parsed
	// recipient triggers an a2a.Deliver call so the addressed agents
	// actually receive a knock. Wired from cmd/run.go's daemonDeliverer.
	// Nil = persistence-only mode (transcript shows the message but
	// agents don't get woken). 2026-06-02 operator hit the nil path:
	// "they are not getting operator's messages".
	Deliverer a2a.Deliverer

	// AnswersInstead is Agenity itself on a model that is paid by use, for while no subscription
	// answers (mcpserver.Server.AnswersInstead). nil: then the person reads the reason instead.
	AnswersInstead func(ctx context.Context, instructions, heard string) (string, error)

	// #198 — Operator Canon (Layer 1 of the 3-layer agent context).
	canon *canon.Store

	// #174 — Discovery Layer service. Initialised in New(); each saved
	// account gets a provider at its own host (resolveProviderToken), so
	// SpawnWizard Stage-2 can auto-enumerate orgs + repos.
	discovery *discovery.Service

	upgrader websocket.Upgrader

	// ReconnectAfter ends the terminals and streams of the page, which then opens them
	// again. 0 is DefaultReconnectAfter.
	ReconnectAfter time.Duration

	// RuleFiles are the copies of the rules in the repositories, see rules.go.
	RuleFiles *rules.Files

	// PublicURL is the address at which people open Agenity, from PublicAddress; "" when
	// nobody has said it. A sign-in at a Git server comes back to it.
	PublicURL    string
	brought      broughtFolders // of connectors, see connectors.go
	Telling      Telling        // tells connected services what happens, see connector_used.go. nil: nobody does
	gitSignInsMu sync.Mutex
	gitSignIns   map[string]gitSignIn
	makingApps   singleflight.Group

	// #504 Wave R1 — registry of chepherd-runner processes that have
	// dialed in via /api/v1/runners/register. In-memory for R1; Wave
	// R5 cutover may persist via the agent registry. Lazily-init via
	// runnerReg() so the daemon doesn't carry the alloc when nothing
	// has registered yet.
	runnerRegMu    sync.Mutex
	runnerRegistry *runnerRegistry

	// #660 — live Team Transcript push (poll→SSE). Per-team tick fan-out.
	transcripts *transcriptBroadcaster
	courses     *transcriptBroadcaster // by the address of the repository, see course.go
	library     *transcriptBroadcaster // see artifacts.go
	moved       chan struct{}          // something is new in a project, see KeepsForYou
	hand        inHand                 // the tickets that a person puts somewhere now
	inVain      inVain                 // the tickets about which nobody could be asked
	asksShown   int                    // see bringsAsks, which nobody else calls at the same time
	asksLost    map[string]time.Time   // the projects without an agent, since when: see endsAsks
	talks       talksAloud             // see speechBegins
	read        readMarks              // of the first person, see chats.go
	readMu      sync.Mutex             // for readOf
	readOf      map[string]*readMarks  // of the others
	points      points                 // see points.go
	begun       begun                  // see begun.go
	began       time.Time              // it has heard nothing that was said before, see cutOff
	steps       func() map[string]bool // for a test: who is in the middle of a step
	keeping     sync.Mutex             // one thing after the other is kept, see look.go
	onWay       singleflight.Group     // messages that can come a second time, see once.go
}

// New constructs a Server bound to the runtime.
func New(rt *runtime.Runtime) *Server {
	disc := discovery.NewService() // #174
	s := &Server{
		rt:          rt,
		began:       time.Now(),
		discovery:   disc,
		transcripts: newTranscriptBroadcaster(), // #660
		courses:     newTranscriptBroadcaster(),
		library:     newTranscriptBroadcaster(),
		moved:       make(chan struct{}, 1),
		patience:    20 * time.Second,

		upgrader: websocket.Upgrader{
			ReadBufferSize:  4096,
			WriteBufferSize: 4096,
			// ownPageOnly has looked at it, for these and all other requests.
			CheckOrigin: func(*http.Request) bool { return true },
		},
	}
	if rt != nil {
		rt.GitAccess(s.gitAccess)
		rt.OnTold(func(team string) { s.transcripts.notify(cmp.Or(team, allTeams)) })
		// #198 — Operator Canon.
		if c, err := canon.NewStore(rt.StateDir()); err == nil {
			s.canon = c
		}
	}
	return s
}

// Handler returns the HTTP mux ready to be served.
func (s *Server) Handler() http.Handler {
	mux := s.routes()
	return logMiddleware(ownPageOnly(oldAddresses(noWayUp(s.authMiddleware(mux.ServeMux))), s.AuthToken == "", os.Stderr))
}

// routes are all routes of the page and of programs. whoMay says who may call each of them.
func (s *Server) routes() *routes {
	mux := &routes{ServeMux: http.NewServeMux(), s: s}
	few := fewFromPrograms(s.AuthToken == "")
	mux.HandleFunc("/healthz", s.healthz)
	mux.HandleFunc("/api/v1/sessions", s.sessionsRoot)
	mux.HandleFunc("/api/v1/sessions/", s.sessionByName)
	mux.HandleFunc("GET /api/v1/sessions/{name}/changes", few(s.changes))
	mux.HandleFunc("GET /api/v1/sessions/{name}/files", few(s.files))
	// #504 Wave R1 — chepherd-runner registration WS + read-side
	// list. The WS endpoint accepts a register frame, assigns a SID,
	// then receives audit notifications until the runner exits.
	// The list endpoint is the seam Wave D1 (#467) builds the
	// /api/v1/agents/ Agent Card directory atop.
	mux.HandleFunc("/api/v1/runners/register", s.handleRunnerRegister)
	mux.HandleFunc("/api/v1/runners", s.handleRunnersList)
	// #489 Wave AU2 — audit event query endpoint. Auth-gated by the
	// same Bearer middleware that protects other /api/v1/* routes;
	// per-org scoped at the repository layer.
	mux.HandleFunc("/api/v1/audit/events", s.handleAuditEventsQuery)
	mux.HandleFunc("/api/v1/claude-sessions", few(s.claudeSessions))
	mux.HandleFunc("/api/v1/folders/recent", few(s.recentFolders))
	mux.HandleFunc("/api/v1/folders/trusted", s.trustFolder)

	// v0.6 unified-model endpoints
	mux.HandleFunc("/api/v1/teams", s.teamsHandler)
	mux.HandleFunc("/api/v1/teams/", s.teamByName)
	mux.HandleFunc("GET /api/v1/teams/{name}/tickets/{number}", few(s.teamTicket))
	mux.HandleFunc("GET /api/v1/teams/{name}/board", few(s.teamBoard))
	mux.HandleFunc("POST /api/v1/teams/{name}/pause", s.pauseTeam)
	mux.HandleFunc("GET /api/v1/teams/{name}/tickets/{number}/pictures/{proof}", s.proofPicture)
	// #668 — multi-team merged transcript endpoint. Replaces N per-team
	// fetches with one round-trip for the frontend's "all" scope. Each
	// row carries its team tag so the UI can render cross-team feeds.
	mux.HandleFunc("/api/v1/transcript", s.transcriptMultiTeamHandler)
	s.chatRoutes(mux)
	s.forYouRoutes(mux)
	s.allOfMineRoutes(mux)
	s.arriveRoutes(mux)
	s.homeRoutes(mux)
	s.followCourses()
	s.itselfRoutes(mux)
	s.historyRoutes(mux)
	s.meRoutes(mux)
	mux.HandleFunc("/api/v1/memberships", s.membershipsHandler)
	mux.HandleFunc("/api/v1/reviews/", s.reviewsByTarget)
	mux.HandleFunc("/api/v1/workspaces", s.workspacesHandler)
	mux.HandleFunc("/api/v1/workspaces/", s.workspaceByName)
	mux.HandleFunc("/api/v1/events", s.eventsHandler)
	mux.HandleFunc("/api/v1/events/stream", s.eventsStream)
	mux.HandleFunc("/api/v1/templates", s.templatesHandler)
	mux.HandleFunc("/api/v1/templates/", s.templateApply)
	mux.HandleFunc("/api/v1/prompts/", s.promptsHandler) // /api/v1/prompts/{role}
	mux.HandleFunc("/api/v1/runtime/global-md", s.globalMDHandler)
	mux.HandleFunc("/api/v1/folders/git-info", few(s.gitInfoHandler))
	mux.HandleFunc("/api/v1/folders/git-setup", s.gitSetupHandler)
	mux.HandleFunc("/api/v1/git-providers", s.gitProvidersHandler)
	mux.HandleFunc("/api/v1/git-providers/", s.gitProviderByID)
	mux.HandleFunc("/api/v1/repo-address", s.repoByAddress)
	s.setupRoutes(mux)
	mux.HandleFunc("/api/v1/teams/saved", s.savedTeamsHandler)
	mux.HandleFunc("/api/v1/kanban", few(s.kanbanTable))
	mux.HandleFunc("/api/v1/kanban/move", s.kanbanMove)
	mux.HandleFunc("POST /api/v1/kanban/size", s.kanbanSize)
	mux.HandleFunc("POST /api/v1/kanban/epic", s.kanbanEpic)
	mux.HandleFunc("POST /api/v1/kanban/epics", s.kanbanEpics)
	mux.HandleFunc("POST /api/v1/kanban/tickets", s.kanbanNew)
	s.projectRoutes(mux)
	s.phoneRoutes(mux)
	s.peopleRoutes(mux)
	s.signInRoutes(mux)
	s.projectPeopleRoutes(mux)
	s.accessRoutes(mux)

	// Credential vault
	mux.HandleFunc("GET /api/v1/register", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.rt.Choices(s.orderOf(r))) // what is for the work of who asks
	})
	mux.HandleFunc("GET /api/v1/steps", s.stepsOf)
	mux.HandleFunc("POST /api/v1/steps", s.stepAccept)
	mux.HandleFunc("POST /api/v1/steps/drop", s.stepDrop)
	mux.HandleFunc("POST /api/v1/steps/allow", s.stepAllow)
	mux.HandleFunc("POST /api/v1/steps/keys", s.stepKey)
	mux.HandleFunc("POST /api/v1/steps/run", s.stepRun)
	mux.HandleFunc("GET /api/v1/steps/file", s.stepFile)
	mux.HandleFunc("GET /api/v1/steps/runs/{id}", s.stepRunOf)
	mux.HandleFunc("GET /api/v1/steps/runs/{id}/log", s.stepLog)
	mux.HandleFunc("POST /api/v1/steps/runs/{id}/{what}", s.stepSays)
	mux.HandleFunc("GET /api/v1/rounds", s.rounds)
	mux.HandleFunc("GET /api/v1/rounds/{id}/log", s.roundLog)
	mux.HandleFunc("PUT /api/v1/rounds/settings", s.setRounds)
	mux.HandleFunc("POST /api/v1/rounds/{id}/again", s.roundAgain)
	mux.HandleFunc("POST /api/v1/rounds/{id}/allow", s.roundAllow)
	mux.HandleFunc("GET /api/v1/automations", s.automations)
	mux.HandleFunc("POST /api/v1/automations", s.makeAutomation)
	mux.HandleFunc("GET /api/v1/automations/{id}", s.oneAutomation)
	mux.HandleFunc("PUT /api/v1/automations/{id}", s.changeAutomation)
	mux.HandleFunc("DELETE /api/v1/automations/{id}", s.removeAutomation)
	mux.HandleFunc("POST /api/v1/automations/{id}/on", s.automationOn)
	mux.HandleFunc("POST /api/v1/automations/{id}/off", s.automationOff)
	mux.HandleFunc("POST /api/v1/automations/{id}/run", s.runAutomation)
	mux.HandleFunc("POST /api/v1/automations/{id}/runs/{run}/stop", s.stopAutomationRun)
	mux.HandleFunc("POST /api/v1/automations/{id}/secret", s.newCallSecret)
	mux.HandleFunc("POST /api/v1/automations/{id}/call", s.forStrangers(s.callAutomation))
	mux.HandleFunc("GET /a2a/automations/{id}/.well-known/agent-card.json", s.forStrangers(s.automationCard))
	mux.HandleFunc("POST /a2a/automations/{id}", s.forStrangers(s.automationA2A))
	mux.HandleFunc("GET /api/v1/clusters", s.clusters)
	mux.HandleFunc("POST /api/v1/clusters", s.addCluster)
	mux.HandleFunc("POST /api/v1/clusters/{id}/again", s.clusterAgain)
	mux.HandleFunc("DELETE /api/v1/clusters/{id}", s.removeCluster)
	s.ForClusters(mux)
	mux.HandleFunc("GET /api/v1/speech", s.speechWay)
	mux.HandleFunc("POST /api/v1/speech/listen", s.speechListen)
	mux.HandleFunc("POST /api/v1/speech/say", s.speechSay)
	mux.HandleFunc("POST /api/v1/speech/begin", s.speechBegins)
	mux.HandleFunc("GET /api/v1/speech/files/{sum}", s.speechFile)
	mux.HandleFunc("GET /api/v1/voice", s.voiceNow)
	mux.HandleFunc("PUT /api/v1/voice", s.voiceChoose)
	mux.HandleFunc("POST /api/v1/voice/connect", s.voiceConnect)
	mux.HandleFunc("/api/v1/vault", s.vaultRoot)
	mux.HandleFunc("/api/v1/vault/", s.vaultByID)
	mux.HandleFunc("/api/v1/vault/providers", s.vaultProviders)
	// #172 — first-class Agent entity CRUD.
	mux.HandleFunc("/api/v1/agents", s.agentsEntity)
	mux.HandleFunc("/api/v1/agents/", s.agentEntityByID)
	// #468 Wave D2 — per-call JWT mint endpoint (§15.2). ES256-signed,
	// 60s expiry, RBAC-gated. The grant check is a no-op stub until
	// Wave D3 wires the real persistence-backed check.
	mux.HandleFunc("/api/v1/jwt/mint", s.jwtMint)
	// #557 Wave F8.1 — cross-org JWT mint endpoint (daemon-Y side).
	// Hub /v1/federation/auth (F8 #498) forwards here.
	s.mountCrossOrgFederationMint(mux)
	mux.HandleFunc("/api/v1/agent-types", s.agentsCatalog)
	// #469 Wave D3 — RBAC grant CRUD (§13). Operator-facing surface
	// the dashboard Federation tab consumes to create / list / revoke
	// peering grants. The production GrantCheck is wired to this same
	// store via cmd/run.go so JWT mint (#468) actually enforces grants.
	mux.HandleFunc("/api/v1/grants", s.grantsRoot)
	mux.HandleFunc("/api/v1/grants/", s.grantByID)
	s.skillFitRoutes(mux)
	s.rulesRoutes(mux)
	s.connectorsRoutes(mux)
	// #194 — Role catalog
	mux.HandleFunc("GET /api/v1/roles", s.listRoles)
	mux.HandleFunc("GET /api/v1/economy", func(w http.ResponseWriter, r *http.Request) {
		who := s.who(r.Context())
		writeJSON(w, http.StatusOK, s.rt.Economy(s.rt.ReachOfPerson(who), &runtime.Order{Person: who}))
	})
	mux.HandleFunc("GET /api/v1/roles/{id}", s.oneRole)
	// #198 — Operator Canon (Layer 1 of 3-layer agent context)
	mux.HandleFunc("/api/v1/canon", s.canonRoot)
	// v0.9.3 #225 row C1 — federated peer registry view (read-only cache
	// of agent cards harvested from federation peers).
	mux.HandleFunc("/api/v1/peers", s.peersList)
	// #669 — external A2A peer registration (POST register, heartbeat,
	// DELETE deregister, GET registered list). The bare /api/v1/peers
	// path stays the federation cache; everything under /api/v1/peers/
	// is the live registration surface.
	mux.HandleFunc("/api/v1/peers/register", s.peersRegisterHandler)
	mux.HandleFunc("/api/v1/peers/", s.peersByNameHandler)
	mux.HandleFunc("/api/v1/tasks", s.tasksList)
	mux.HandleFunc("/api/v1/tasks/", s.taskByID)
	// #311 C5.1 — WebRTC signaling relay endpoints. /webrtc/offer
	// answers inbound SDP offers by spawning a chepherd-side
	// PeerConnection. /webrtc/ice trickles ICE candidates into the
	// most-recent open PeerConnection. The DataChannel 'a2a' then
	// flows A2A traffic P2P over DTLS, bypassing this relay.
	mux.Handle("/webrtc/offer", webrtcrtc.HandleOffer(func() (*webrtcrtc.PeerConnection, error) {
		return webrtcrtc.NewPeerConnectionForAnswerer(webrtcrtc.Config{})
	}))
	mux.HandleFunc("/webrtc/ice", s.webrtcICE)
	mux.HandleFunc("/api/v1/canon/history", s.canonHistory)
	mux.HandleFunc("/api/v1/canon/rollback", s.canonRollback)
	// #174 — discovery layer (auto-enumerate orgs + repos from saved tokens)
	mux.HandleFunc("/api/v1/discovery/", few(s.discoveryRouter))

	// #650 — per-runner /a2a/<sid>/ agent card endpoint. The D1 directory
	// (/api/v1/agents/) advertises agent card URLs of this form. Runners
	// in sibling-container mode don't expose their own HTTP listener, so
	// the daemon serves the card directly from its runtime session index.
	// Only /.well-known/agent-card.json is supported; other sub-paths
	// under /a2a/<sid>/ return 404 JSON (not SPA HTML).
	mux.HandleFunc("/a2a/", s.a2aSessionCardHandler)

	// #466 Wave R5 — DAEMON DE-A2A CUTOVER. Per V0.9.2-ARCH §5 #3 +
	// §22, A2A goes through per-runner endpoints at /a2a/<sid>/jsonrpc
	// (Wave R2 #463). The daemon's legacy /jsonrpc + agent-card paths
	// return 410-Gone with structured operator-visible diagnostics:
	//   - Deprecation: true (RFC 9745)
	//   - Sunset header (RFC 8594) — Wave R5 merge date
	//   - Link: rel="successor-version" pointing at Wave D1 directory
	//   - JSON-RPC -32601 body so A2A clients see a parseable error
	//
	// JWKS (T2 #505) is unaffected — daemon owns the keystore + JWKS
	// publication; runners verify peer JWTs against this URL.
	mux.Handle("/jsonrpc", r5A2ACutoverHandler("/jsonrpc"))
	mux.Handle(a2a.AgentCardPath, r5A2ACutoverHandler(a2a.AgentCardPath))
	mux.Handle(a2a.AgentCardAliasPath, r5A2ACutoverHandler(a2a.AgentCardAliasPath))
	// JWKS path stays daemon-owned — peers verify JWTs against this
	// URL whether minted for daemon-side admin endpoints or per-call
	// A2A authorization issued by the same daemon.
	if s.KeyStore != nil {
		mux.HandleFunc(a2a.JWKSPath, s.jwksDynamic)
	} else if len(s.JWKSBody) > 0 {
		mux.HandleFunc(a2a.JWKSPath, a2a.ServeJWKS(s.JWKSBody))
	}
	// #466 — back-compat fields A2ACard / A2ARouter / StreamBroker
	// stay on the Server struct so existing test fixtures that
	// populate them don't fail to compile. They're no longer
	// consumed in this mount block.
	_ = s.A2ACard
	_ = s.A2ARouter
	_ = s.StreamBroker

	// The accounts of Claude, and the window to sign in to one: claude_accounts.go.
	mux.HandleFunc("/api/v1/claude-accounts", s.claudeAccounts)
	mux.HandleFunc("/api/v1/claude-accounts/", s.claudeAccounts)
	mux.HandleFunc("/api/v1/claude-logins", s.claudeLogins)
	mux.HandleFunc("/api/v1/claude-logins/", s.claudeLogins)

	// #297 — one-release-window 301 redirect for bookmark holders who
	// still type /v0.9.2/. The dashboard route moved to /v0.9.3/ with
	// the v0.9.3 ship; this redirect ships in v0.9.3 and gets removed
	// in v0.9.4. The /v0.9.1/ redirect from #223 is dropped per the
	// one-release-window rule (two versions back = bookmark forfeit).
	mux.HandleFunc("/v0.9.2/", func(w http.ResponseWriter, r *http.Request) {
		target := "/v0.9.3/" + strings.TrimPrefix(r.URL.Path, "/v0.9.2/")
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusMovedPermanently)
	})

	if s.Dashboard != nil {
		mux.HandleFunc("/", dashboardHandler(s.Dashboard))
	}

	return mux
}

// noWayUp refuses an address with a ".." in it. Names in an address become names
// of files, and the mux cleans only what was sent, where %2F is not a "/".
func noWayUp(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if slices.Contains(strings.Split(r.URL.Path, "/"), "..") {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": `an address cannot contain ".."`})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// FederationHandler returns an http.Handler for the mTLS-protected
// federation listener. Unlike Handler() it does NOT wrap in
// authMiddleware — the federation listener's mTLS certificate
// pinning is the authentication layer for cross-org traffic.
//
// Exposes only the endpoints that federation peers need:
//   - POST /api/v1/federation/jwt  — cross-org JWT mint (#557 F8.1)
//   - GET  /.well-known/jwks.json  — JWKS for peer JWT verification
//   - GET  /healthz                 — liveness probe
//
// #562 root cause: pre-fix, the federation listener used Handler()
// which wraps authMiddleware → hub's forwarded requests hit 401
// (no daemon-Bearer token). FederationHandler() fixes the wiring.
func (s *Server) FederationHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.healthz)
	s.mountCrossOrgFederationMint(mux)
	if s.KeyStore != nil {
		mux.HandleFunc(a2a.JWKSPath, s.jwksDynamic)
	} else if len(s.JWKSBody) > 0 {
		a2a.RegisterJWKS(mux, s.JWKSBody)
	}
	return logMiddleware(mux)
}

func constantTimeEqualString(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := 0; i < len(a); i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

// savedTeamsHandler — list every team apply on disk that's now dormant
// (no live members) so the wizard's Stage 1 can offer one-click
// resurrect. Each team carries the template name, member list, last-
// observed claude_uuid per member, and last_active timestamp.
func (s *Server) savedTeamsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	root := filepath.Join(s.rt.StateDir(), "teams")
	entries, _ := os.ReadDir(root)
	out := []map[string]any{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p := filepath.Join(root, e.Name(), "apply.json")
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal(b, &rec); err != nil {
			continue
		}
		rec["name"] = e.Name()
		rec["live"] = slices.ContainsFunc(s.rt.AgentsIn(e.Name()), func(a runtime.TeamAgent) bool { return a.Runs })
		out = append(out, rec)
	}
	writeJSON(w, http.StatusOK, map[string]any{"teams": out})
}

// gitInfoHandler — GET /api/v1/folders/git-info?cwd=<abs>
// Reports whether the given cwd is a git repo, its current branch, and
// the origin remote URL (if set). Used by the SpawnWizard to decide
// whether to offer init / connect-remote / no-git options.
func (s *Server) gitInfoHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	cwd := r.URL.Query().Get("cwd")
	if cwd == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cwd required"})
		return
	}
	if st, err := os.Stat(cwd); err != nil || !st.IsDir() {
		writeJSON(w, http.StatusOK, map[string]any{"exists": false, "is_git": false})
		return
	}
	// Cheap heuristic: .git directory or .git file (worktree).
	_, gerr := os.Stat(filepath.Join(cwd, ".git"))
	if gerr != nil {
		writeJSON(w, http.StatusOK, map[string]any{"exists": true, "is_git": false})
		return
	}
	branch := s.rt.GitBranch(cwd)
	remote := s.rt.GitRemote(cwd)
	writeJSON(w, http.StatusOK, map[string]any{
		"exists": true, "is_git": true,
		"branch": branch, "remote": remote,
	})
}

// gitSetupHandler — POST /api/v1/folders/git-setup
// {cwd, mode: "init-new" | "connect-remote", remote?: "..."}
// Best-effort: runs `git init` and/or `git remote add origin <url>` in cwd.
// Skips silently on "no-git" mode.
func (s *Server) gitSetupHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct{ Cwd, Mode, Remote string }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if req.Cwd == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "cwd required"})
		return
	}
	if s.rt.AgentsWrite(req.Cwd) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "agents work in " + req.Cwd + ", and Agenity runs no git where they can change its settings. Set it up there yourself, or let an agent do it"})
		return
	}
	if err := os.MkdirAll(req.Cwd, 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
		return
	}
	if req.Mode == "init-new" || req.Mode == "connect-remote" {
		if _, err := os.Stat(filepath.Join(req.Cwd, ".git")); err != nil {
			cmd := exec.Command("git", "init")
			cmd.Dir = req.Cwd
			if out, err := cmd.CombinedOutput(); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": fmt.Sprintf("git init: %v — %s", err, out)})
				return
			}
		}
	}
	req.Remote = runtime.WithoutUser(req.Remote)
	if req.Mode == "connect-remote" && req.Remote != "" {
		cmd := exec.Command("git", "remote", "add", "origin", req.Remote)
		cmd.Dir = req.Cwd
		_, _ = cmd.CombinedOutput() // ignore "remote already exists"
	}
	s.record(r.Context(), runtime.Event{
		Kind: "git_setup",
		Body: fmt.Sprintf("git setup in %q (mode=%s, remote=%q)", req.Cwd, req.Mode, req.Remote),
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// gitReposHandler — GET /api/v1/folders/git-repos
// Discovers git repos in ~/repos/, ~/projects/, ~/work/, ~/src/, ~/code/ and CWD.
// Returns up to 60 repos sorted by modification time (newest first).
// gitProvidersHandler — GET /api/v1/git-providers  (list)
//
//	POST /api/v1/git-providers  (register / update)
func (s *Server) gitProvidersHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		providers, err := s.rt.GitAccountsOf(s.who(r.Context()))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
			return
		}
		if providers == nil {
			providers = []*runtime.GitProvider{}
		}
		// Never return raw tokens to the UI — mask them.
		type safeProvider struct {
			ID           string                  `json:"id"`
			Kind         runtime.GitProviderKind `json:"kind"`
			RepoURL      string                  `json:"repo_url"`
			DisplayName  string                  `json:"display_name"`
			RegisteredAt string                  `json:"registered_at"`
			HasToken     bool                    `json:"has_token"`
			CommitName   string                  `json:"commit_name,omitempty"`
			Login        string                  `json:"login,omitempty"`
			Ended        bool                    `json:"ended,omitempty"` // it needs a new sign-in
		}
		var out []safeProvider
		for _, p := range providers {
			out = append(out, safeProvider{
				ID:           p.ID,
				Kind:         p.Kind,
				RepoURL:      p.RepoURL,
				DisplayName:  p.Name(),
				RegisteredAt: p.RegisteredAt.UTC().Format(time.RFC3339),
				HasToken:     p.Connected(),
				CommitName:   p.CommitName,
				Login:        p.Login,
				Ended:        p.SignIn.Ended,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"providers": out})

	case http.MethodPost:
		var req struct {
			Kind        runtime.GitProviderKind `json:"kind"`
			RepoURL     string                  `json:"repo_url"`
			Token       string                  `json:"token"`
			DisplayName string                  `json:"display_name"`
			Stands      string                  `json:"stands"` // what the page has shown of where it goes, see setupService
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON"})
			return
		}
		if req.Kind == "" || (req.Kind != runtime.GitProviderEmbedded && req.RepoURL == "") {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "kind and repo_url are required"})
			return
		}
		typed := runtime.GitProvider{RepoURL: req.RepoURL, Token: req.Token, DisplayName: req.DisplayName}
		typed.CleanAddress()
		req.RepoURL, req.Token, req.DisplayName = typed.RepoURL, typed.Token, typed.DisplayName

		p := &runtime.GitProvider{
			ID:           "embedded",
			Kind:         req.Kind,
			RepoURL:      req.RepoURL,
			Token:        req.Token,
			User:         typed.User,
			DisplayName:  req.DisplayName,
			RegisteredAt: time.Now().UTC(),
			Person:       s.who(r.Context()),
			For:          req.Stands,
		}
		if req.Kind == runtime.GitProviderEmbedded && p.Person != "" {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "The built-in Git server is there for everybody who uses this Agenity, so nobody connects it for themselves."})
			return
		}
		// Nothing is saved that does not work: a token that is refused, an address
		// that is typed wrong, or a server that does not answer.
		connect := func() error { return runtime.ConnectGitProvider(r.Context(), s.rt.StateDir(), p) }
		if req.Kind == runtime.GitProviderEmbedded {
			connect = func() error { return runtime.UpsertGitProvider(s.rt.StateDir(), p) }
		}
		if err := connect(); errors.Is(err, runtime.ErrNotSaved) {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
			return
		} else if err != nil {
			status, words := gitHostWords(req.Kind, req.RepoURL, err)
			writeJSON(w, status, map[string]any{"error": words})
			return
		}
		s.discovery.Forget(p.ID) // what an earlier token saw
		s.record(r.Context(), runtime.Event{
			Kind: "git_provider_registered",
			Body: fmt.Sprintf("registered git provider %q (%s)", p.Name(), req.Kind),
		})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": p.ID, "login": p.Login, "name": p.Name()})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// gitProviderByID — DELETE /api/v1/git-providers/{id} OR
// DELETE /api/v1/git-providers/?id=<composite-id>
//
// git-provider IDs are composite ("forge:https://forge.example/<org>/<repo>")
// and CANNOT be passed via path segment — Go's http.ServeMux issues a
// 301 redirect that collapses "//" → "/" before this handler runs,
// breaking the lookup. Composite IDs must use the query-param form.
// Opaque slug IDs ("embedded") still work as path segments. Same fix
// as the discovery handler (#200 walk).
func (s *Server) gitProviderByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// Query-param form wins (composite IDs); fall back to path segment
	// for opaque slugs.
	id := r.URL.Query().Get("id")
	if id == "" {
		rawTail := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v1/git-providers/")
		id, _ = url.QueryUnescape(rawTail)
	}
	if id == "" {
		http.NotFound(w, r)
		return
	}
	if (&runtime.GitProvider{ID: id}).OfInstallation() {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "This account comes with the installation, so it can only be removed there."})
		return
	}
	if err := s.disconnectGit(id, s.who(r.Context())); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// MemberOverrideReq lets the operator specialize a single template member
// at apply time — pick a specific resume UUID, swap cwd, or replace the
// per-role prompt without forking the YAML.
type MemberOverrideReq struct {
	ResumeUUID    string `json:"resume_uuid,omitempty"`
	Cwd           string `json:"cwd,omitempty"`
	Prompt        string `json:"prompt,omitempty"`
	Fresh         bool   `json:"fresh,omitempty"`           // explicit opt-out from resume_strategy
	Agent         string `json:"agent,omitempty"`           // override agent CLI for this member (#164)
	ClaudeTokenID string `json:"claude_token_id,omitempty"` // override Claude OAuth credential (#164)
}

// promptsHandler returns the default system prompt for a given role so
// the SpawnModal can pre-fill its textarea + the operator can tweak.
//
//	GET /api/v1/prompts/worker       → { role: "worker",      prompt: "..." }
//	GET /api/v1/prompts/scrummaster  → { role: "scrummaster", prompt: "..." }
//	GET /api/v1/prompts/shepherd     → { role: "shepherd",    prompt: "..." }
//	                                   (legacy back-compat alias; same body)
//
// Refs #292.
func (s *Server) promptsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	role := strings.TrimPrefix(r.URL.Path, "/api/v1/prompts/")
	var body string
	switch role {
	case "scrummaster", "shepherd": // legacy alias for back-compat (#292)
		body = prompts.ScrumMaster
	default:
		body = prompts.Worker
	}
	writeJSON(w, http.StatusOK, map[string]any{"role": role, "prompt": body})
}

// ServeOn binds to addr + serves. Returns once listen is established;
// runs the accept loop on a goroutine. Returns an error from Listen.
// Use Stop() via the returned *http.Server.
//
// The port is open when it returns. A port that is taken is an error: the
// daemon used to say it was listening and stay unreachable.
func (s *Server) ServeOn(addr string) (*http.Server, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		_ = srv.Serve(ln)
	}()
	return srv, nil
}

// ---- handlers ----

// Version is the version /healthz reports. It is empty until cmd sets it.
var Version string

func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	resp := map[string]any{
		"ok":       true,
		"version":  Version,
		"sessions": s.rt.Count(),
		"ts":       time.Now().UTC(),
	}
	// #693 — surface hub-mesh connection state so Settings ▸ Mesh can
	// show the real hub/org instead of guessing from absence.
	if s.HubURL != "" || s.OrgID != "" {
		resp["federation"] = map[string]string{"hub_url": s.HubURL, "org_id": s.OrgID}
	}
	// #383 P0 — surface the ACTUAL container runtime in use (the ID of its engine |
	// "bare"). The `profile.spawner` field below is
	// hardcoded to "podman-sidecar" by LocalRuntimeSpawner regardless
	// of whether the cr fell back to BareExec; that was misleading
	// operators into bisecting unrelated PRs when an env-level image
	// gap caused DetectRuntime to silently fallback to bare. The
	// `container_runtime` field is the source of truth; if it shows
	// "bare" in production, you've got a missing chepherd-agent image
	// (run `make agent-image`).
	if s.rt != nil {
		if cr := s.rt.ContainerRuntime(); cr != nil {
			resp["container_runtime"] = cr.Name()
		}
	}
	// Deployment profile (#129) — operators + dashboard read this to
	// know what spawner/auth/storage/tls is wired in.
	if s.Profile != nil {
		resp["profile"] = map[string]string{
			"name":     profileNameOrAuto(s.Profile.Name),
			"spawner":  s.Profile.Spawner,
			"auth":     s.Profile.AuthMode,
			"storage":  s.Profile.StorageType,
			"tls":      s.Profile.TLSMode,
			"oidc_iss": s.Profile.OIDCIssuer,
		}
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func profileNameOrAuto(n string) string {
	if n == "" {
		return "auto"
	}
	return n
}

// collectVCSTokenEnv assembles the set of credential env vars to inject
// into a freshly-spawned agent. Two sources are merged:
//
//  1. The account of its project, as it is at this start (runtime.GitAccess), if any —
//     its token goes into the variables that its service names (forge.Facts.Tokens). This is
//     the "token used to clone the repo also lets the agent push back" case (R1).
//  2. Every vault credential whose provider declares a DefaultEnv —
//     a key of a maker → its variable, etc.
//     Vault entries are the operator's "saved across all teams" tokens. One for a
//     kind of Git server where its project has an account is not among them.
//
// The token of an account that a person signed in to is not among them: it ends soon, and
// git asks the daemon for it (runtime.GitLoginFor).
//
// Provider-supplied tokens (source 1) take precedence over vault tokens
// (source 2) for the same env-var name. The result is a slice of
// "KEY=VALUE" strings ready to feed into runtime.SpawnSpec.Env.
//
// R1 / #132.
func (s *Server) collectVCSTokenEnv(providerID string, noOther []runtime.GitProviderKind) []string {
	providerID = runtime.WithoutUser(providerID) // it holds an address
	env := map[string]string{}

	// 2. Vault keys — set first so step 1 can overwrite if there's a conflict.
	if s.Vault != nil {
		if vEnv, err := s.Vault.EnvWithout(func(kind, variable string) bool { return gitTokenOf(noOther, kind, variable) }); err == nil {
			for k, v := range vEnv {
				env[k] = v
			}
		}
	}

	// 1. Provider token by kind.
	if providerID != "" {
		if ps, err := runtime.LoadGitProviders(s.rt.StateDir()); err == nil {
			for _, p := range ps {
				if p.ID != providerID || p.Token == "" || p.SignedIn() {
					continue
				}
				its, _ := forge.Of(p.Kind)
				for _, variable := range its.Tokens {
					env[variable] = p.Token
				}
				break
			}
		}
	}

	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	return out
}

// gitTokenOf says whether a key of the vault signs in at one of these kinds of Git servers: by the
// kind that a person gave it, or by the variable that it goes into.
func gitTokenOf(kinds []runtime.GitProviderKind, kind, variable string) bool {
	return slices.ContainsFunc(kinds, func(k runtime.GitProviderKind) bool {
		name, its := string(k), forge.Entry{}
		its, _ = forge.Of(k)
		return kind == name || strings.HasPrefix(kind, name+"-") || strings.HasPrefix(strings.ToUpper(variable), strings.ToUpper(name)+"_") ||
			slices.ContainsFunc(its.Tokens, func(t string) bool {
				return strings.HasPrefix(strings.ToUpper(variable), strings.TrimSuffix(t, "TOKEN"))
			})
	})
}

// gitAccess is what an agent gets that a person starts: the variables above, also
// when it comes back. R1 (#132) — with them `gh`, `glab`, `git push` etc. work
// inside the container without re-entering credentials.
//
// ANTHROPIC_API_KEY is never among them: claude-code refuses to start when it has
// that and a sign-in ("Auth conflict: Both a token (claude.ai) and an API key set").
func (s *Server) gitAccess(account string, noOther []runtime.GitProviderKind) []string {
	return stripEnvKey(s.collectVCSTokenEnv(account, noOther), "ANTHROPIC_API_KEY")
}

// mayWork says why an agent cannot work in a folder or a repository, or nil.
type mayWork func(dir, address string) error

// resolveProviderCwd maps a provider_id to a working directory, "" when neither a repository
// nor a folder is named.
// cloneURL, when non-empty, is the specific repo URL the operator selected
// in the Stage 2 discovery tree (#651). It overrides the provider's generic
// base RepoURL (e.g. "https://forge.example") so git clone targets the right repo.
func (s *Server) resolveProviderCwd(ctx context.Context, providerID, fallbackCwd, cloneURL string) (string, error) {
	return s.folderFor(ctx, providerID, fallbackCwd, cloneURL, func(string, string) error { return nil })
}

// folderFor is the same for an agent of a project: may is asked before a clone is made or used again, see runtime.MayWorkIn.
func (s *Server) folderFor(ctx context.Context, providerID, fallbackCwd, cloneURL string, may mayWork) (string, error) {
	providerID = runtime.WithoutUser(providerID) // it holds an address
	if providerID == "" && cloneURL != "" {
		return s.byAddress(ctx, cloneURL, may)
	}
	if providerID == "" {
		if fallbackCwd == "" {
			return "", nil // it gets a folder of its own, see runtime.settleFolder
		}
		// #594 — translate v0.9-wizard's hardcoded
		// '/home/chepherd/...' (container-only path) to the daemon's
		// actual host home when running host-direct. The wizard was
		// designed for the canonical scripts/start.sh topology where
		// chepherd runs in a container as user 'chepherd'; on
		// host-direct deploy /home/chepherd doesn't exist and spawn
		// fails with the misleading 'fork/exec: no
		// such file' error (the real failure is os/exec chdir to
		// non-existent cwd before exec).
		if strings.HasPrefix(fallbackCwd, "/home/chepherd/") {
			if home, err := os.UserHomeDir(); err == nil && home != "/home/chepherd" {
				translated := home + strings.TrimPrefix(fallbackCwd, "/home/chepherd")
				if _, statErr := os.Stat(translated); statErr == nil {
					fallbackCwd = translated
				}
			}
		}
		// #649 — when running containerised and cwd is the
		// bare container home (/home/chepherd), toHostPath cannot
		// translate it (the prefix table only covers sub-paths). The
		// resulting mount -v /home/chepherd:/home/chepherd:rw hits a
		// root-owned dir on the host → OCI permission denied → agent
		// container stuck in Created. Fall back to /home/chepherd/repos
		// which IS in the prefix table and maps to CHEPHERD_HOST_REPOS_DIR.
		if fallbackCwd == "/home/chepherd" && os.Getenv("CHEPHERD_HOST_REPOS_DIR") != "" {
			if reposCwd := "/home/chepherd/repos"; func() bool { _, e := os.Stat(reposCwd); return e == nil }() {
				fallbackCwd = reposCwd
			}
		}
		// #594 Fix 2 — pre-validate cwd exists so we surface
		// actionable errors instead of the kernel-level ENOENT from
		// os/exec.
		if _, err := os.Stat(fallbackCwd); err != nil {
			return fallbackCwd, fmt.Errorf("there is no folder %s on this computer. Choose another one under “Where's the code?”", fallbackCwd)
		}
		return fallbackCwd, nil
	}
	// #682 — the built-in sandbox is a VIRTUAL provider: the wizard's
	// pickBuiltin() sends provider_id "embedded" with no clone_url and
	// NEVER persists a git-providers.json record (it needs no token).
	// The persisted-record loop below therefore can't find it and used
	// to fall through to the "provider not registered" error at the
	// bottom. Short-circuit it here to the same embedded ensure+clone
	// path, deriving the repo name from the wizard's cwd basename
	// (cwd is /home/chepherd/repos/<owner>/<repo> → <repo>).
	if providerID == string(runtime.GitProviderEmbedded) {
		return s.resolveEmbeddedCwd(ctx, repoNameFromCwd(fallbackCwd), fallbackCwd, may)
	}
	p, err := s.rt.GitAccountOf(s.who(ctx), providerID, cloneURL)
	if err != nil {
		return fallbackCwd, err
	}
	if p != nil {
		if p.Kind == runtime.GitProviderEmbedded {
			// The built-in Git server (#137) — ensure the sidecar container is
			// running, then clone the workspace repo into the state dir.
			return s.resolveEmbeddedCwd(ctx, p.DisplayName, fallbackCwd, may)
		}
		// External provider — clone if needed, return clone path.
		// #651: use the caller-supplied cloneURL (specific repo selected
		// by the operator in Stage 2 discovery tree) if non-empty;
		// otherwise fall back to the provider's generic RepoURL (which is
		// the provider homepage, e.g. "https://forge.example", and is NOT a
		// valid git remote).
		effectiveCloneURL := cloneURL
		if effectiveCloneURL == "" {
			effectiveCloneURL = p.RepoURL
		}
		address, user, password := runtime.CutUserPart(effectiveCloneURL)
		if err := s.atAServer(ctx, address, p); err != nil {
			return "", err
		}
		if p, err = s.rt.WorksWith(s.who(ctx), address, p); err != nil {
			return fallbackCwd, err
		}
		if p.Short != nil && runtime.GitServer(address) == runtime.GitServer(p.RepoURL) {
			password = "" // what stood in the address is a token beside it
		}
		keep, signedIn := password != "", false
		// Derive workspace dir from the effective URL so each repo gets
		// its own directory (provider ID is non-unique across repos from
		// the same provider token).
		dir := runtime.WorkspaceDir(s.rt.StateDir(), cmp.Or(address, p.ID))
		if password == "" {
			// https://name@host (some services give such addresses out): until 0.9.5
			// the name was in the folder's name too. That clone is used again.
			old := runtime.WorkspaceDir(s.rt.StateDir(), effectiveCloneURL)
			if _, err := os.Stat(filepath.Join(old, ".git")); user != "" && !os.IsNotExist(err) {
				dir = old
			}
			// The login of an account goes only to the server of the account: one
			// scheme, one name, one port. A repository elsewhere is cloned without one.
			server := runtime.GitServer(address)
			if keep = server != "" && server == runtime.GitServer(p.RepoURL); keep {
				user, password = cmp.Or(user, p.User), p.Token
				if dir, err = s.rt.RepositoryDir(dir, address); err != nil {
					return fallbackCwd, err
				}
				dir, signedIn = s.rt.ProjectDir(dir, p), p.AsksEachTime()
			}
		}
		if dir, err = s.rt.RepositoryDir(dir, address); err != nil {
			return fallbackCwd, err
		}
		if err := may(dir, address); err != nil {
			return dir, err
		}
		if signedIn {
			return dir, s.cloneOnce(ctx, dir, func() error { return s.rt.CloneSignedIn(s.who(ctx), dir, address, p) })
		}
		return dir, s.gitClone(ctx, dir, address, user, password, keep)
	}
	return fallbackCwd, errors.New("the account for this repository is not connected any more. Connect it again under “Where's the code?”")
}

// ensureEmbeddedGiteaFn is the call that starts the built-in Git server, indirected through
// a package var so tests can stub it without booting a real container (the
// #682 routing regression is pinned this way — see the embedded-spawn test).
var ensureEmbeddedGiteaFn = runtime.EnsureEmbeddedGitea

// reachesEmbeddedGiteaFn too, because no test runs in the container of scripts/start.sh.
var reachesEmbeddedGiteaFn = (*runtime.Runtime).ReachesEmbeddedGitea

// resolveEmbeddedCwd ensures the built-in Git server is up, clones the
// named repo into the state dir, and returns the clone path. Shared by the
// virtual built-in-sandbox path (#682) and the persisted embedded-provider
// path. An empty repoName falls back to "workspace".
func (s *Server) resolveEmbeddedCwd(ctx context.Context, repoName, fallbackCwd string, may mayWork) (string, error) {
	if repoName == "" {
		repoName = "workspace"
	}
	if err := may(sandboxDir(s.rt.StateDir(), repoName), ""); err != nil {
		return "", err
	}
	if !reachesEmbeddedGiteaFn(s.rt) {
		return localSandbox(s.rt.StateDir(), repoName)
	}
	info, err := ensureEmbeddedGiteaFn(s.rt.StateDir(), repoName)
	if err != nil {
		return fallbackCwd, err
	}
	if info.Made {
		s.newProject(ctx, info.CloneURLForRepo(repoName))
	}
	address := info.CloneURLForRepo(repoName)
	dir, err := s.rt.RepositoryDir(sandboxDir(s.rt.StateDir(), repoName), address)
	if err != nil {
		return fallbackCwd, err
	}
	if err := may(dir, address); err != nil { // also when it was never cloned here
		return "", err
	}
	return dir, s.gitClone(ctx, dir, address, "", "", true)
}

// repositoryElsewhere is the address that an agent on another computer gets its code from. A
// folder of this machine does not go there.
func (s *Server) repositoryElsewhere(providerID, cloneURL, cwd string) (string, error) {
	if cloneURL != "" || providerID != string(runtime.GitProviderEmbedded) || !reachesEmbeddedGiteaFn(s.rt) {
		return cloneURL, nil
	}
	name := cmp.Or(repoNameFromCwd(cwd), "workspace")
	info, err := ensureEmbeddedGiteaFn(s.rt.StateDir(), name)
	if err != nil {
		return "", err
	}
	if info.Made {
		s.newProject(context.Background(), info.CloneURLForRepo(name))
	}
	return info.CloneURLForRepo(name), nil
}

// cloneRun is a clone in progress.
type cloneRun struct {
	done chan struct{}
	err  error
}

// gitClone clones a repository into dir, unless one is there. The agents of a
// team ask for it at the same moment: the first one clones, the others wait and
// get its answer. A request that is cancelled does not wait; the clone goes on.
func (s *Server) gitClone(ctx context.Context, dir, address, user, password string, keep bool) error {
	return s.cloneOnce(ctx, dir, func() error { return s.rt.CloneRepository(s.who(ctx), dir, address, user, password, keep) })
}

func (s *Server) cloneOnce(ctx context.Context, dir string, clone func() error) error {
	run := &cloneRun{done: make(chan struct{})}
	if first, waits := s.cloning.LoadOrStore(dir, run); waits {
		run = first.(*cloneRun)
	} else {
		go func() {
			run.err = clone()
			s.cloning.Delete(dir)
			close(run.done)
		}()
	}
	select {
	case <-run.done:
		return run.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// repoNameFromCwd extracts the repo name from a wizard-supplied cwd of the
// form .../repos/<owner>/<repo>, returning the trailing path segment. Empty
// when cwd has no usable basename. Used to name the embedded sandbox repo
// when the built-in provider sends no clone_url (#682).
func repoNameFromCwd(cwd string) string {
	if cwd == "" {
		return ""
	}
	return filepath.Base(strings.TrimRight(cwd, "/"))
}

// listSessionsMerged combines live runtime sessions with persisted
// session records from SessionStore so the dashboard sees the full
// available-session set. Each entry includes a `live` boolean —
// live==true means runtime has it in memory (attachable); live==false
// means it was persisted previously but isn't currently spawned.
//
// ROOT-CAUSE FIX (the real one): dedup must be by SessionStore key
// (id), not by name. Pre-fix the live-set was keyed by info.Name
// ("tech-lead") and the persisted-set was keyed by id ("tech-lead-
// 1780381185841682501"). Every check missed → every persisted row
// was re-emitted as a fake "orphan" even when its agent was alive.
// That's what produced the "61 orphans" sidebar mess AND the
// "3 fresh orphans on Trio spawn" symptom — they were duplicates of
// the live agents, not real orphans.
func (s *Server) listSessionsMerged(ctx context.Context) []map[string]any {
	var (
		out     []map[string]any
		liveIDs = map[string]struct{}{}
		ids     []string
		err     error
	)
	if s.SessionStore != nil { // before the agents: one that starts meanwhile is no row without an agent
		ids, err = s.SessionStore.List(ctx)
	}
	if s.rt != nil {
		live, waits := s.rt.Agents()
		out = make([]map[string]any, 0, len(live)+len(waits))
		busy, now := s.stepsAmong(live), time.Now()
		for _, info := range live {
			liveIDs[info.ID] = struct{}{} // key by ID to match SessionStore.List()
			if !s.seesAgent(ctx, info.Name) {
				continue
			}
			one := s.agentToMap(ctx, info, true)
			if why := whyNot(info, true, busy[info.Name], s.rest(info.Team), now); why.rests() {
				one["rest"] = why // the same as on Home and in State
			}
			out = append(out, one)
		}
		for _, info := range waits { // with "coming_back"
			if s.seesAgent(ctx, info.Name) {
				out = append(out, s.agentToMap(ctx, info, false))
			}
		}
		// #671 — surface #669/#672 externally-registered + hub-discovered
		// peers here too, so the dashboard /api/v1/sessions matches what the
		// MCP agenity.list tool returns (parity; see mcpserver/server.go
		// case "list"). external=true distinguishes them from PTY sessions.
		if s.rt.Peers() != nil {
			for _, p := range s.rt.Peers().List() {
				if !s.sees(ctx, p.Team) {
					continue
				}
				out = append(out, map[string]any{
					"name": p.Name, "id": p.Name, "team": p.Team,
					"agent": "external-a2a", "role": "",
					"live": true, "external": true,
					"agent_card_url": p.AgentCardURL, "created_at": p.JoinedAt,
				})
			}
		}
	}
	if err != nil || !s.alone() { // nobody can say in which project one was that is gone
		return out
	}
	for _, id := range ids {
		if _, alreadyLive := liveIDs[id]; alreadyLive {
			continue
		}
		state, err := s.SessionStore.Get(ctx, id)
		if err != nil || len(state) == 0 { // it is empty when the session has ended meanwhile
			continue
		}
		out = append(out, map[string]any{
			"name":  id,
			"id":    id,
			"live":  false,
			"state": state,
		})
	}
	return out
}

// agentToMap is infoToMap with for whom the agent works, when that is somebody else than who asks: what they write to it runs on
// what that one has connected, so it hears nothing from them until they take its work over (runtime.GivesWork).
func (s *Server) agentToMap(ctx context.Context, info *runtime.SessionInfo, live bool) map[string]any {
	is := infoToMap(info, live)
	if notYours := (runtime.NotYours{}); errors.As(s.rt.GivesWork(info.Name, s.who(ctx)), &notYours) {
		is["works_for"], is["works_for_all"] = notYours.Who, notYours.All
	}
	return is
}

// infoToMap returns a JSON-friendly representation of the full
// SessionInfo struct + a `live` boolean. Uses json.Marshal of the
// SessionInfo so every json-tagged field on the struct (pid, started,
// container_runtime, system_prompt, stat_sheet, agent_home_dir,
// repo_url, branch, etc.) flows through to the dashboard.
//
// #356 P0: an earlier flattened-handcoded version of this helper
// stripped pid + started + container_runtime, causing the dashboard's
// WidgetAgentRuntime to display 'pid: —' and 'started: —' even when
// the spawn succeeded.
func infoToMap(info *runtime.SessionInfo, live bool) map[string]any {
	body, _ := json.Marshal(info)
	out := map[string]any{}
	_ = json.Unmarshal(body, &out)
	out["live"] = live
	return out
}

// beginAgent is what the page and Agenity itself ask for when a new agent shall start.
type beginAgent struct {
	Name, Agent, Team, Role, Cwd, SystemPrompt string
	ProviderID                                 string `json:"provider_id"`
	// CloneURL is the specific repo URL selected in Stage 2 (#651).
	CloneURL         string                 `json:"clone_url"`
	AgentArgs        []string               `json:"agent_args"`
	ResumeUUID       string                 `json:"resume_uuid"`
	UseDefaultPrompt bool                   `json:"use_default_prompt"`
	StatSheet        runtime.AgentStatSheet `json:"stat_sheet"`
	ClaudeTokenID    string                 `json:"claude_token_id"`
	NoMap            bool                   `json:"no_map"` // no map of the code is drawn for it
	Roles            []string               `json:"roles"`  // what it answers for, see runtime.SpawnSpec.Carries
	Goal             string                 `json:"goal"`   // it leads, see runtime.Plan
	Skills           []string               `json:"owned_skills"`
	Place            string                 `json:"place"`  // where it runs, see Runtime.PlaceFor
	Beside           string                 `json:"beside"` // an agent whose repository it works on too, instead of an own one
	Anyway           allows                 `json:"anyway"` // also where memory is missing, or where it can read what no agent may
	Says             string                 `json:"-"`      // what it hears first, when that is not the goal
	Said             string                 `json:"said"`   // the ID of that message, see once.go
	private          string                 // who else reads that
	olderStart
}

// badAgent is what is wrong with such a wish.
type badAgent struct{ error }

// placeOf is where an agent of a person starts. When nobody named a place, what a container has
// goes with it: without a repository nothing would be left of the work. And what the person began
// here goes on here.
//
// An agent on Claude stays here until somebody has signed in to its account there, see
// Runtime.StartsIn.
func (s *Server) placeOf(ctx context.Context, req beginAgent, role runtime.Role) string {
	spec := runtime.SpawnSpec{AgentSlug: req.Agent, Team: req.Team, For: s.who(ctx), ClaudeTokenID: req.ClaudeTokenID, Role: role, Goal: req.Goal, ByPerson: true}
	if req.Place != "" {
		return s.rt.StartsIn(req.Place, &spec)
	}
	bound := req.CloneURL == "" || req.Beside != "" || req.ResumeUUID != "" || len(req.AgentArgs) > 0
	if bound && !s.rt.OnlyElsewhere(req.Agent) {
		return ""
	}
	return s.rt.StartsIn(s.rt.PlaceFor(req.Agent), &spec)
}

// beginAgent starts the agent that a person wants.
func (s *Server) beginAgent(ctx context.Context, req beginAgent) (*runtime.SessionInfo, error) {
	err := runtime.CheckNewName(req.Name)
	if err == nil && req.Team != "" {
		err = runtime.CheckName(req.Team)
	}
	if err == nil {
		err = cmp.Or(runtime.CheckRole(req.Role), s.rt.CheckRoles(req.Roles))
	}
	if err != nil {
		return nil, badAgent{err}
	}
	var cwd string
	if req.Beside != "" {
		if cwd, req.CloneURL, req.ProviderID, err = s.rt.Beside(req.Beside); err != nil {
			return nil, badAgent{err}
		}
	}
	role := runtime.Role(req.Role)
	if role == "" || role == runtime.RoleWorker {
		role = runtime.RightsByPerson(req.Roles)
	}
	if req.Goal = strings.TrimSpace(req.Goal); req.Goal != "" {
		role = runtime.Role(runtime.RoleMemberOrchestrator)
	}
	stays := req.Place == "here" // somebody wants it here, and it does not move by itself
	req.Place = s.placeOf(ctx, req, role)
	if err := s.rt.NotBeside(req.Agent, req.Place); err != nil { // before a folder is made for it
		return nil, err
	}
	if req.Place != "" && req.Place != "here" {
		cwd = ""
		req.CloneURL, err = s.repositoryElsewhere(req.ProviderID, req.CloneURL, req.Cwd)
	} else if cwd != "" {
		// it works in the folder of the other one
	} else {
		cwd, err = s.folderFor(ctx, req.ProviderID, req.Cwd, req.CloneURL, func(dir, address string) error {
			return s.rt.MayWorkIn(req.Team, s.who(ctx), dir, address)
		})
	}
	if err != nil {
		return nil, badAgent{err}
	}
	args := req.AgentArgs
	if req.ResumeUUID != "" {
		args = append(args, "--resume", req.ResumeUUID)
	}
	systemPrompt := req.SystemPrompt
	if req.UseDefaultPrompt && systemPrompt == "" {
		if role == runtime.RoleShepherd {
			systemPrompt = prompts.ScrumMaster
		} else {
			systemPrompt = prompts.Worker
		}
	}
	info, _, err := s.rt.Spawn(runtime.SpawnSpec{
		Name:          req.Name,
		AgentSlug:     req.Agent,
		Team:          req.Team,
		Role:          role,
		Member:        req.Team != "",
		Cwd:           cwd,
		ByPerson:      true,
		SystemPrompt:  systemPrompt,
		StatSheet:     req.StatSheet,
		AgentArgs:     args,
		For:           s.who(ctx),
		ClaudeTokenID: req.ClaudeTokenID,
		GitAccess:     true,
		GitProvider:   req.ProviderID,
		NoMap:         req.NoMap || req.DisableGraphify,
		// #651 — carry the Stage 2 clone_url so SessionInfo stores the
		// lossless repo URL (dashboard repo link is exact, not decoded
		// from the cwd-encoded path).
		RepoURL: req.CloneURL,
		Where:   req.Place,
		Stays:   stays,
		Anyway:  req.Anyway.costs(),
		Lets:    req.Anyway.reads(),
		Goal:    req.Goal,
		Skills:  req.Skills,
		Carries: req.Roles,
	})
	if err != nil {
		return nil, err
	}
	if req.Goal != "" { // it stands in its briefing too, which says how to lead; this is what makes it begin
		if _, err := s.tellOnce(ctx, req.Said, info.Team, info.Name, cmp.Or(req.Says, req.Goal), cmp.Or(req.private, forEverybody)); err != nil {
			fmt.Fprintf(os.Stderr, "[runtimehttp] the goal did not reach %s: %v\n", info.Name, err)
		}
	}
	return info, nil
}

func (s *Server) sessionsRoot(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		all := map[string]any{"sessions": s.listSessionsMerged(r.Context())}
		if is := s.seenItself(s.who(r.Context())); is != nil {
			all["itself"] = is
		}
		if s.rt != nil {
			if low := s.rt.MemoryIsLow(); low != "" {
				all["memory_is_low"] = low
			}
			if asks := s.rt.SignInsThere(s.who(r.Context())); len(asks) > 0 {
				all["sign_ins_there"] = asks
			}
		}
		writeJSON(w, http.StatusOK, all)
	case http.MethodPost:
		var req beginAgent
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		info, err := s.beginOnce(r.Context(), req)
		if bad := (badAgent{}); errors.As(err, &bad) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": bad.Error()})
			return
		}
		if errors.Is(err, runtime.ErrFolder) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		if asks := (*runtime.NotTrusted)(nil); errors.As(err, &asks) {
			// The dashboard asks the person, says so to trustedFolders, and starts it again.
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": asks.Error(), "trust": asks.Folder})
			return
		}
		if errors.Is(err, runtime.ErrNotTheirs) {
			notForYou(w)
			return
		}
		if errors.Is(err, runtime.ErrBusy) || runtime.NeedsClaudeAccount(err) || errors.As(err, new(*runtime.NoMemory)) || errors.As(err, new(*runtime.CouldRead)) || errors.As(err, new(*runtime.ProjectPaused)) || errors.Is(err, rights.ErrTaken) || errors.Is(err, runtime.ErrNoProject) || errors.Is(err, rights.ErrNotLetIn) {
			refuse(w, err, req.Anyway)
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
			return
		}
		writeJSON(w, http.StatusCreated, info)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// giveMoney lets an agent go on that has used its money: POST /api/v1/sessions/{name}/money.
func (s *Server) giveMoney(w http.ResponseWriter, r *http.Request, info *runtime.SessionInfo) {
	var req struct{ USD float64 }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if err := s.rt.GiveMoney(info.Name, req.USD); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": plain(err)})
		return
	}
	says := fmt.Sprintf("You and those that you started may use up to $%.2f in all now. Go on where you stopped.", req.USD)
	s.record(r.Context(), runtime.Event{Kind: "money_given", Body: says, Meta: map[string]any{"name": info.Name}})
	delivered, err := s.tell(r.Context(), info.Team, info.Name, says, forEverybody)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"usd": req.USD, "delivered": delivered})
}

// trustFolder takes a person's word that they trust the settings in a folder.
func (s *Server) trustFolder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct{ Folder string }
	err := json.NewDecoder(r.Body).Decode(&req)
	if err == nil && !filepath.IsAbs(req.Folder) {
		err = errors.New("folder: its whole path is needed")
	}
	project, may := "", false
	if err == nil {
		project, may = s.rt.MayTrust(req.Folder, s.who(r.Context()))
	}
	if err == nil && !may {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "You trust the settings of a repository in which one of your projects works. Any other folder is for the person whose Agenity this is."})
		return
	}
	if err == nil {
		err = s.rt.TrustFolder(req.Folder)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	is := runtime.Event{Kind: "folder_trusted", Body: fmt.Sprintf("trusts the settings in %s", req.Folder)}
	if project != "" { // all who are in it see who has said so
		is.Meta = map[string]any{"team": project}
	}
	s.record(r.Context(), is)
	writeJSON(w, http.StatusOK, map[string]any{"trusted": req.Folder})
}

// busyOr400 is the status for a stop, a restart or a handoff that was refused: 409
// when one of the agents is only just being started, restarted or handed off, when
// a person has to sign in to Claude first, or when something lies only in its container,
// 500 when a stop could not be saved.
func busyOr400(err error) int {
	switch {
	case errors.Is(err, runtime.ErrNoSuchProject):
		return http.StatusNotFound
	case errors.Is(err, runtime.ErrBusy), runtime.NeedsClaudeAccount(err), errors.As(err, new(*runtime.NoMemory)), errors.As(err, new(*runtime.ProjectPaused)), errors.As(err, new(*runtime.NotKept)), errors.As(err, new(*runtime.CouldRead)),
		errors.Is(err, rights.ErrTaken), errors.Is(err, rights.ErrLast), errors.Is(err, rights.ErrIn), errors.Is(err, runtime.ErrChangesOver), errors.Is(err, runtime.ErrNothingOfTheirs):
		return http.StatusConflict
	case errors.Is(err, rights.ErrNotIn), errors.Is(err, rights.ErrNoLook), errors.Is(err, rights.ErrNotLetIn):
		return http.StatusForbidden
	case errors.Is(err, runtime.ErrNotSaved), errors.Is(err, rights.ErrNotKept):
		return http.StatusInternalServerError
	}
	return http.StatusBadRequest
}

// cleanupOrphans implements POST /api/v1/sessions/_cleanup-orphans
// (#393 P1, deferred from #377). Walks the SessionStore, deletes
// every row whose name is NOT in the live runtime registry, returns
// {deleted: N, kept: M}. Idempotent: running twice on the same state
// yields deleted=0 the second time.
//
// The operator unblock for #393 was a curl loop I gave them
// (workaround documented in #393 body). This endpoint is the
// programmatic equivalent + the backend for the dashboard's
// "Clean up orphans" header button.
//
// Live sessions (rt.Get returns non-nil) are PRESERVED unconditionally —
// the rt-Get gate guards against accidentally killing a session that
// happens to also have a persisted row (the canonical case is "every
// live session HAS a row").
func (s *Server) cleanupOrphans(w http.ResponseWriter, r *http.Request) {
	if s.SessionStore == nil {
		writeJSON(w, http.StatusOK, map[string]any{"deleted": 0, "kept": 0, "note": "no session store wired"})
		return
	}
	ctx := r.Context()
	ids, err := s.SessionStore.List(ctx)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "SessionStore.List: " + plain(err)})
		return
	}
	var deleted, kept int
	var deletedNames []string
	for _, name := range ids {
		var live bool
		if s.rt != nil {
			sess, _ := s.rt.Get(name)
			live = sess != nil
		}
		if live {
			kept++
			continue
		}
		if err := s.SessionStore.Delete(ctx, name); err != nil {
			continue // soft-fail per-row; report the others
		}
		deleted++
		deletedNames = append(deletedNames, name)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted":       deleted,
		"kept":          kept,
		"deleted_names": deletedNames,
	})
}

func (s *Server) sessionByName(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/sessions/")
	parts := strings.SplitN(path, "/", 2)
	name := parts[0]
	sub := ""
	if len(parts) == 2 {
		sub = parts[1]
	}
	// #393 P1 — bulk orphan cleanup. Walks the SessionStore, deletes
	// every row whose name has no live runtime entry, returns the
	// deleted count. Operator-driven via dashboard's "Clean up
	// orphans" header button; previously they had to click DELETE
	// N times or run a curl loop (#393 body documents the workaround
	// I gave them). Deferred bonus from #377.
	if name == "_cleanup-orphans" && sub == "" && r.Method == http.MethodPost {
		s.cleanupOrphans(w, r)
		return
	}

	if name == runtime.Itself {
		s.itselfByName(w, r, sub)
		return
	}

	// #694 — identity icon PATCH must work for any KNOWN agent, not just
	// live-PTY ones: external/hub peers have no PTY session (sess==nil
	// below would 404 them) but absolutely have an identity to decorate.
	if sub == "icon" && r.Method == http.MethodPatch {
		var req struct {
			Icon string `json:"icon"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		// Sanity-cap: an icon is a short glyph/emoji, not free text.
		if len(req.Icon) > 16 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "icon too long (max 16 bytes)"})
			return
		}
		if err := s.rt.SetIcon(name, req.Icon); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "icon": req.Icon})
		return
	}

	if s.stopOrStart(w, r, name, sub) || s.continueWith(w, r, name, sub) {
		return
	}

	var (
		sess *session.Session
		info *runtime.SessionInfo
	)
	if s.rt != nil {
		sess, info = s.rt.Get(name)
	}
	if sess == nil {
		// An agent that is just being started has no session either. It is not gone,
		// and deleting its row would not stop it.
		if s.rt != nil && (sub == "" && r.Method == http.MethodDelete || sub == "restart" || sub == "handoff") {
			if err := s.rt.Busy(name); err != nil {
				writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
				return
			}
		}
		if s.rt != nil {
			for _, waits := range s.rt.Waiting() {
				if waits.Name != name {
					continue
				}
				if sub == "" && r.Method == http.MethodDelete {
					if err := s.rt.RemoveNow(s.doer(r.Context()), name, anyway(r).costs()); err != nil {
						refuse(w, err, anyway(r))
						return
					}
					writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cleaned": true, "wasLive": false})
					return
				}
				why := fmt.Sprintf("%q does not run (%s). POST /api/v1/sessions/%s/start starts it, DELETE removes it", name, waits.ComingBack.State, name)
				if err := s.rt.WhyNot(name); waits.ComingBack.State == "stopped" && err != nil {
					why = err.Error()
				}
				writeJSON(w, http.StatusGone, map[string]any{
					"error": why,
					"name":  name, "live": false, "coming_back": waits.ComingBack,
				})
				return
			}
		}
		// #357 P0: distinguish persisted-but-not-live (410 Gone, can
		// resume) from never-existed (404, definitive). The dashboard
		// uses the distinction to stop the 5s WebSocket attach loop on
		// stale-cache sessions + transition to a Resume UI.
		//
		// #377 P0: DELETE on a persisted-but-not-live row must clean
		// the store (idempotent garbage-collection), not return 410.
		// Pre-fix this branch short-circuited for ALL methods → the
		// DELETE handler at the switch below was unreachable for
		// orphan rows → operator's dashboard X button returned 410
		// and the row stayed forever. Operator accumulated 58 orphan
		// rows from chepherd restarts. Method-gate the cleanup:
		// DELETE → remove row + 200; everything else → 410.
		if s.SessionStore != nil {
			if state, err := s.SessionStore.Get(r.Context(), name); err == nil && len(state) > 0 {
				if sub == "" && r.Method == http.MethodDelete {
					_ = s.SessionStore.Delete(r.Context(), name)
					writeJSON(w, http.StatusOK, map[string]any{
						"ok":      true,
						"cleaned": true,
						"wasLive": false,
					})
					return
				}
				writeJSON(w, http.StatusGone, map[string]any{
					"error":     "session persisted but not running",
					"canResume": true,
					"name":      name,
					"live":      false,
					"state":     state,
				})
				return
			}
		}
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "no such session: " + name})
		return
	}

	switch {
	case sub == "" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, info)
	case sub == "agent-card" && r.Method == http.MethodGet:
		// #404 P0.1 — per-session AgentCard for peer-awareness. A spawned
		// agent can call agenity.get_peer_card(peerName) which fetches
		// this endpoint to discover the peer's role, capabilities,
		// skills, current state, scorecard. Sibling of the chepherd-
		// instance-level /.well-known/agent-card.json (a2a discovery)
		// but scoped to ONE session inside the team.
		writeJSON(w, http.StatusOK, runtime.BuildPeerAgentCard(info))
	case (sub == "peer-status" || sub == "attach") && r.Method == http.MethodGet && !s.isAmong(r.Context(), s.rt.PrivateOf(name), time.Now()):
		writeJSON(w, http.StatusConflict, map[string]any{"error": s.whyClosed(s.rt.PrivateOf(name), time.Now()), "name": name, "state": theirs})
	case sub == "peer-status" && r.Method == http.MethodGet:
		// #404 P0.2 — live activity status. Pulls runtime.sessionActivity
		// counters (total bytes, 5-minute window, idle seconds) + a
		// ring-buffer tail excerpt so peer agents answer "what is X
		// doing right now" without polling each other. Companion to
		// /agent-card (#404 P0.1, capabilities surface).
		writeJSON(w, http.StatusOK, s.rt.BuildPeerStatus(name))
	case sub == "" && r.Method == http.MethodDelete:
		s.agentLeaves(name)
		if err := s.rt.RemoveNow(s.doer(r.Context()), name, anyway(r).costs()); errors.Is(err, runtime.ErrBusy) || errors.Is(err, runtime.ErrNotSaved) || errors.As(err, new(*runtime.NotKept)) {
			refuse(w, err, anyway(r))
			return
		}
		// #377 P0 TRIGGER layer: also delete the persistence row so the
		// next chepherd restart doesn't auto-resume a stopped container
		// and re-create the orphan. Without this, every live DELETE
		// leaves a future orphan; that's how the operator accumulated
		// 58 of them. The Get-then-Delete branch above handles existing
		// orphans (CONTAINMENT); this prevents new ones (TRIGGER).
		if s.SessionStore != nil {
			_ = s.SessionStore.Delete(r.Context(), name)
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "cleaned": true, "wasLive": true})
	case sub == "pause" && r.Method == http.MethodPost:
		var req struct{ Paused bool }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		if err := s.rt.Pause(name, req.Paused); err == nil {
			kind, says := "agent_resumed", "goes on"
			if req.Paused {
				kind, says = "agent_paused", "is paused"
			}
			s.record(r.Context(), runtime.Event{Kind: kind, Body: fmt.Sprintf("agent %q %s", name, says), Meta: map[string]any{"name": name}})
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "paused": req.Paused})
	case sub == "attach" && r.Method == http.MethodGet:
		s.handleAttach(w, r, sess, onlyLooks(r.Context()))
	case sub == "stat-sheet" && r.Method == http.MethodPatch:
		sent := struct {
			runtime.AgentStatSheet
			USD *float64 `json:"token_budget_usd"`
		}{}
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		patch := sent.AgentStatSheet
		if sent.USD != nil { // a 0 that was sent takes the limit away
			patch.TokenBudgetUSD = cmp.Or(*sent.USD, runtime.NoLimit)
		}
		if err := s.rt.UpdateStatSheet(name, patch); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		_, info2 := s.rt.Get(name)
		writeJSON(w, http.StatusOK, info2)
	case sub == "rename" && r.Method == http.MethodPost:
		var req struct {
			NewName string `json:"new_name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		if err := s.rt.Rename(s.doer(r.Context()), name, req.NewName); err != nil {
			refuse(w, err, "")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": req.NewName})
	case sub == "restart" && r.Method == http.MethodPost:
		info2, err := s.rt.RestartNow(s.doer(r.Context()), name, anyway(r).costs(), anyway(r).reads())
		if err != nil {
			refuse(w, err, anyway(r))
			return
		}
		writeJSON(w, http.StatusOK, info2)
	case sub == "handoff" && r.Method == http.MethodPost:
		var req struct{ Target string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		if req.Target == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "target required"})
			return
		}
		info, err := s.rt.Handoff(s.doer(r.Context()), name, req.Target, anyway(r).reads())
		if errors.As(err, new(*runtime.CouldRead)) {
			refuse(w, err, anyway(r))
			return
		} else if err != nil {
			writeJSON(w, busyOr400(err), map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, info)
	case sub == "money" && r.Method == http.MethodPost:
		s.giveMoney(w, r, info)
	case sub == "poke-prompt" && r.Method == http.MethodPost:
		var req struct{ Prompt string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		if req.Prompt == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "prompt required"})
			return
		}
		if err := s.rt.PokePrompt(s.doer(r.Context()), name, req.Prompt); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		http.Error(w, "method not allowed for "+sub, http.StatusMethodNotAllowed)
	}
}

// latestClaudeSessionUUID returns the UUID of the most-recently-modified
// Claude session whose canonical cwd matches `cwd`, or "" if none. Used
// by templateApply's "resume_strategy=latest-in-cwd" path so a Council /
// Pair template can auto-resume each member's prior session. It looks where the
// last agent called name had its own, and at those of the person.
func (s *Server) latestClaudeSessionUUID(name, cwd string) string {
	home, _ := os.UserHomeDir()
	type cand struct {
		uuid string
		mod  time.Time
	}
	var best cand
	for _, home := range []string{filepath.Join(s.rt.StateDir(), "agents", name, "home"), home} {
		root := filepath.Join(home, ".claude", "projects")
		entries, _ := s.rt.ReadDir(root)
		for _, projDir := range entries {
			if !projDir.IsDir() {
				continue
			}
			if decodeClaudeProjectDir(projDir.Name()) != cwd {
				continue
			}
			files, err := s.rt.ReadDir(filepath.Join(root, projDir.Name()))
			if err != nil {
				continue
			}
			for _, f := range files {
				if f.IsDir() || !strings.HasSuffix(f.Name(), ".jsonl") {
					continue
				}
				if f.ModTime().After(best.mod) {
					best.mod = f.ModTime()
					best.uuid = strings.TrimSuffix(f.Name(), ".jsonl")
				}
			}
		}
	}
	return best.uuid
}

// claudeSessions enumerates Claude Code session files under
// ~/.claude/projects/<encoded-cwd>/<uuid>.jsonl so the web Spawn modal
// can offer a "resume which session?" picker for a chosen folder.
//
// Query: ?cwd=<absolute-path> filters to one project; omit to list all.
// Response: {sessions: [{uuid, cwd, modified, size_bytes, first_message}]}
//
// Those of Agenity itself are left out: no agent goes on with one, and each holds what one person has said to it.
//
// We read the cwd from each JSONL's first record carrying a top-level
// `cwd` field (typically the first `type:user` record). The legacy
// approach of decoding the directory name with "-"→"/" was broken for
// hyphenated repos (talent-mesh → talent/mesh) — fixed per reviewer
// finding on #78.
func (s *Server) claudeSessions(w http.ResponseWriter, r *http.Request) {
	filterCwd := r.URL.Query().Get("cwd")
	home, _ := os.UserHomeDir()
	root := filepath.Join(home, ".claude", "projects")
	entries, err := s.rt.ReadDir(root)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"sessions": []any{}})
		return
	}
	type cs struct {
		UUID         string `json:"uuid"`
		Cwd          string `json:"cwd"`
		Modified     string `json:"modified"`
		SizeBytes    int64  `json:"size_bytes"`
		FirstMessage string `json:"first_message"`
	}
	out := []cs{}
	for _, projDir := range entries {
		if !projDir.IsDir() || runtime.OfItself(projDir.Name()) {
			continue
		}
		// The directory name is the project's canonical cwd (Claude
		// persists sessions by where they were started). A session's
		// first-record cwd field may have drifted (resumed under a
		// different cwd). Treat the directory as
		// authoritative for "which project this session belongs to".
		decodedDir := decodeClaudeProjectDir(projDir.Name())
		projPath := filepath.Join(root, projDir.Name())
		files, err := s.rt.ReadDir(projPath)
		if err != nil {
			continue
		}
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".jsonl") {
				continue
			}
			uuid := strings.TrimSuffix(f.Name(), ".jsonl")
			_, first := s.readSessionMeta(filepath.Join(projPath, f.Name()))
			// The directory-decoded cwd is what we filter and display by.
			cwd := decodedDir
			if filterCwd != "" && cwd != filterCwd {
				continue
			}
			out = append(out, cs{
				UUID:         uuid,
				Cwd:          cwd,
				Modified:     f.ModTime().UTC().Format(time.RFC3339),
				SizeBytes:    f.Size(),
				FirstMessage: first,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Modified > out[j].Modified })
	writeJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

// recentFolders lists folders that have at least one Claude session,
// for the Spawn modal's folder autocomplete. Most-recently-active first.
// Reads cwd from JSONL records (same fix as claudeSessions above).
func (s *Server) recentFolders(w http.ResponseWriter, _ *http.Request) {
	home, _ := os.UserHomeDir()
	root := filepath.Join(home, ".claude", "projects")
	entries, err := s.rt.ReadDir(root)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"folders": []any{}})
		return
	}
	type fe struct {
		Path     string `json:"path"`
		Modified string `json:"modified"`
		Sessions int    `json:"sessions"`
	}
	byPath := map[string]*fe{}
	for _, d := range entries {
		if !d.IsDir() || runtime.OfItself(d.Name()) {
			continue
		}
		// Directory name → cwd (authoritative; see claudeSessions comment).
		cwd := decodeClaudeProjectDir(d.Name())
		if cwd == "" {
			continue
		}
		files, err := s.rt.ReadDir(filepath.Join(root, d.Name()))
		if err != nil {
			continue
		}
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".jsonl") {
				continue
			}
			modTime := f.ModTime().UTC().Format(time.RFC3339)
			if cur, ok := byPath[cwd]; ok {
				cur.Sessions++
				if modTime > cur.Modified {
					cur.Modified = modTime
				}
			} else {
				byPath[cwd] = &fe{Path: cwd, Modified: modTime, Sessions: 1}
			}
		}
	}
	out := make([]fe, 0, len(byPath))
	for _, v := range byPath {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Modified > out[j].Modified })
	writeJSON(w, http.StatusOK, map[string]any{"folders": out})
}

// readSessionMeta scans a Claude session JSONL line-by-line and returns
// (cwd, first_user_message). Earlier versions read a fixed 16KB window
// which dropped sessions where the first user record is past 16KB
// (e.g. long multi-hour sessions,
// 98MB, where many summary/queue-operation records precede the first
// user message). We now stream via bufio.Scanner with a large line cap.
// Fallback: derive cwd from the encoded directory name when the JSONL
// has no cwd field at all (very early Claude versions).
func (s *Server) readSessionMeta(path string) (string, string) {
	f, err := s.rt.Open(path)
	if err != nil {
		return "", ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 4*1024*1024) // 4 MiB max line
	var cwd, first string
	// Cap how many lines we'll scan so a 100 MB file doesn't block the API.
	const maxLines = 5000
	scanned := 0
	for sc.Scan() && scanned < maxLines {
		scanned++
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var rec struct {
			Type    string `json:"type"`
			Cwd     string `json:"cwd"`
			Message struct {
				Role    string `json:"role"`
				Content any    `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal(line, &rec); err != nil {
			continue
		}
		if cwd == "" && rec.Cwd != "" {
			cwd = rec.Cwd
		}
		if first == "" && (rec.Type == "user" || rec.Message.Role == "user") {
			switch c := rec.Message.Content.(type) {
			case string:
				first = truncate(c, 120)
			case []any:
				for _, item := range c {
					if m, ok := item.(map[string]any); ok {
						if t, _ := m["text"].(string); t != "" {
							first = truncate(t, 120)
							break
						}
					}
				}
			}
		}
		if cwd != "" && first != "" {
			break
		}
	}
	// Fallback: decode the parent directory name. This is lossy for
	// hyphenated repos (talent-mesh would become /talent/mesh) but it's
	// strictly better than dropping the session from the picker entirely.
	if cwd == "" {
		dir := filepath.Base(filepath.Dir(path))
		if strings.HasPrefix(dir, "-") {
			cwd = "/" + strings.ReplaceAll(strings.TrimPrefix(dir, "-"), "-", "/")
		}
	}
	return cwd, first
}

// ===== v0.6 endpoints: teams, memberships, reviews, workspaces =====

func (s *Server) teamsHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.theirProjects(r.Context()))
	case http.MethodPost:
		var req struct {
			Name, CanonPath, Topology string
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		if req.Name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name required"})
			return
		}
		t, created, err := s.begins(r.Context(), req.Name, req.CanonPath, runtime.Topology(req.Topology))
		if err != nil {
			writeJSON(w, busyOr400(err), map[string]any{"error": err.Error()})
			return
		}
		status := http.StatusCreated
		if !created {
			status = http.StatusOK
		}
		writeJSON(w, status, map[string]any{"team": t, "created": created})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// begins makes a project, which is the one of whoever asks, or answers with the one that is there when they order work in it.
func (s *Server) begins(ctx context.Context, name, canonPath string, topology runtime.Topology) (*runtime.Team, bool, error) {
	if err := s.rt.WorksIn(name, s.who(ctx)); err != nil {
		return nil, false, err
	}
	return s.rt.CreateTeam(name, canonPath, topology)
}

func (s *Server) teamByName(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/teams/")
	parts := strings.SplitN(path, "/", 2)
	name := parts[0]
	sub := ""
	if len(parts) == 2 {
		sub = parts[1]
	}
	if person, private := runtime.ItselfTalkOf(name); name == "" || private && person != s.who(r.Context()) {
		http.NotFound(w, r)
		return
	}

	// Sub-resource: /api/v1/teams/{name}/resurrect
	if sub == "resurrect" && r.Method == http.MethodPost {
		s.resurrectTeamHandler(w, r, name)
		return
	}
	// Sub-resource: /api/v1/teams/{name}/messages — Team Transcript (#657)
	if sub == "messages" {
		s.teamMessagesHandler(w, r)
		return
	}
	// Sub-resource: /api/v1/teams/{name}/ticket-mentions — per-ticket
	// counts for the kanban "💬 N" badge (#665 BE).
	if sub == "ticket-mentions" {
		s.ticketMentionsHandler(w, r, name)
		return
	}
	// Sub-resource: /api/v1/teams/{name}/stream — live transcript SSE
	// (#660). Replaces the dashboard's 5s poll.
	if sub == "stream" {
		s.teamTranscriptStream(w, r, name)
		return
	}
	// Sub-resource: /api/v1/teams/{name}/lead — resolved lead @-handle
	// for the team (#662 default-route compose hint). Frontend calls this
	// lazily on team-picker change so the compose box can render
	// "→ default: @<lead>" before the operator types.
	if sub == "lead" {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
			return
		}
		lead := s.resolveTeamLead(name)
		writeJSON(w, http.StatusOK, map[string]any{
			"team": name,
			"lead": lead,
			"role": s.resolveTeamLeadRole(name, lead),
		})
		return
	}
	if part, is := memoryPart(sub); is {
		s.teamMemory(w, r, name, part)
		return
	}
	// Who does what in the project, and how far it is.
	if sub == "raci" && r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, s.rt.Raci(name))
		return
	}
	if sub == "course" && r.Method == http.MethodGet {
		s.teamCourse(w, r, name)
		return
	}
	if sub == "found" && r.Method == http.MethodGet {
		s.teamFound(w, r, name)
		return
	}
	if sub == "waited" && r.Method == http.MethodGet {
		s.teamWaited(w, r, name)
		return
	}
	if sub == "progress" && r.Method == http.MethodGet {
		s.teamProgress(w, r, name)
		return
	}
	// Sub-resource: /api/v1/teams/{name}/canon — view + edit team CLAUDE.md.
	if sub == "canon" {
		switch r.Method {
		case http.MethodGet:
			path, text, err := s.rt.TeamText(name)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"team": name, "path": path, "body": text})
		case http.MethodPut:
			var req struct{ Body string }
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			no := rules.Refusal("")
			if err := s.setsProjectText(r.Context(), name, req.Body); errors.As(err, &no) {
				writeJSON(w, http.StatusConflict, map[string]any{"error": no.Error()})
				return
			} else if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
				return
			}
			s.record(r.Context(), runtime.Event{
				Kind: "canon_updated",
				Body: fmt.Sprintf("canon for team %q updated (%d bytes)", name, len(req.Body)),
				Meta: map[string]any{"team": name, "bytes": len(req.Body)},
			})
			writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	switch r.Method {
	case http.MethodDelete:
		if err := s.rt.DeleteTeam(s.who(r.Context()), name); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		s.projectIsGone(name)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case http.MethodPatch:
		var req struct {
			NewName  string `json:"new_name"`
			Topology string `json:"topology"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		if err := s.rt.UpdateTeam(name, req.NewName, runtime.Topology(req.Topology)); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		s.renameTalk(r.Context(), name, req.NewName)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		// Find by name in ListTeams
		for _, t := range s.rt.ListTeams() {
			if t.Name == name {
				writeJSON(w, http.StatusOK, map[string]any{"team": t})
				return
			}
		}
		http.NotFound(w, r)
	}
}

func (s *Server) membershipsHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		agent := r.URL.Query().Get("agent")
		team := r.URL.Query().Get("team")
		all := s.rt.ListMemberships(agent, team)
		all = slices.DeleteFunc(all, func(m *runtime.Membership) bool { return !s.sees(r.Context(), m.TeamName) })
		writeJSON(w, http.StatusOK, map[string]any{"memberships": all})
	case http.MethodPost:
		var req struct {
			Agent, Team, Role, BriefOverride string
			Brief                            string `json:"brief_override"` // as in the answer
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		var m *runtime.Membership
		err := s.rt.WorksIn(req.Team, s.who(r.Context()))
		if err == nil {
			m, err = s.rt.JoinTeam(req.Agent, req.Team, runtime.MembershipRole(req.Role), cmp.Or(req.Brief, req.BriefOverride))
		}
		if err != nil {
			writeJSON(w, busyOr400(err), map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"membership": m})
	case http.MethodDelete:
		agent := r.URL.Query().Get("agent")
		team := r.URL.Query().Get("team")
		ok := s.rt.LeaveTeam(agent, team)
		writeJSON(w, http.StatusOK, map[string]any{"removed": ok})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) reviewsByTarget(w http.ResponseWriter, r *http.Request) {
	target := strings.TrimPrefix(r.URL.Path, "/api/v1/reviews/")
	if target == "" {
		http.NotFound(w, r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reviews": s.rt.ListReviews(target)})
}

// Workspaces: persist a person's pane layouts, on all their devices.
// Stored as JSON files, see arranged.
// Simple key-value: GET list / GET by name / PUT (save) / DELETE.
func (s *Server) workspacesHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		entries, _ := os.ReadDir(s.arranged(r.Context()))
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".json") {
				names = append(names, strings.TrimSuffix(e.Name(), ".json"))
			}
		}
		sort.Strings(names)
		writeJSON(w, http.StatusOK, map[string]any{"workspaces": names})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// arranged is the folder with the arrangements of whoever asks. They name agents, so each has their own.
func (s *Server) arranged(ctx context.Context) string {
	if who := s.who(ctx); who != "" {
		return filepath.Join(s.rt.StateDir(), "arranged", runtime.SanitizeID(who))
	}
	return filepath.Join(s.rt.StateDir(), "workspaces")
}

func (s *Server) workspaceByName(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/api/v1/workspaces/")
	if name == "" || strings.Contains(name, "/") {
		http.NotFound(w, r)
		return
	}
	dir := s.arranged(r.Context())
	path := filepath.Join(dir, name+".json")
	switch r.Method {
	case http.MethodGet:
		b, err := os.ReadFile(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
	case http.MethodPut:
		b, err := io.ReadAll(r.Body)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		// Validate it's JSON
		var v any
		if err := json.Unmarshal(b, &v); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON: " + err.Error()})
			return
		}
		_ = os.MkdirAll(dir, 0o700)
		if err := os.WriteFile(path, b, 0o600); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case http.MethodDelete:
		_ = os.Remove(path)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func truncatePrompt(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 160 {
		return s[:160] + "…"
	}
	return s
}

// catalogDirs are the folders with templates of teams: those of the image, of the
// folder the daemon was started in, and the operator's own. A template says in
// which folder an agent starts, so none counts that an agent can write.
func (s *Server) catalogDirs() []string {
	return slices.DeleteFunc([]string{"/app/catalog", "./catalog", filepath.Join(s.rt.StateDir(), "catalog")}, s.rt.AgentsWrite)
}

func (s *Server) templatesHandler(w http.ResponseWriter, r *http.Request) {
	dirs := s.catalogDirs()
	seen := map[string]bool{}
	var out []map[string]any
	for _, d := range dirs {
		ps, _ := catalog.LoadAll(d)
		for _, p := range ps {
			if seen[p.Name] {
				continue
			}
			seen[p.Name] = true
			memberSpecs := make([]map[string]any, 0, len(p.Members))
			for _, m := range p.Members {
				memberSpecs = append(memberSpecs, map[string]any{
					"name":           m.Name,
					"agent":          m.Agent,
					"role":           string(m.Role),
					"prompt_preview": truncatePrompt(m.Prompt + m.BriefOverride),
					"cwd":            m.Cwd,
				})
			}
			out = append(out, map[string]any{
				"name":         p.Name,
				"description":  p.Description,
				"topology":     p.Topology,
				"members":      len(p.Members),
				"member_specs": memberSpecs,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": out})
}

// templateApply — POST /api/v1/templates/{name}/apply {team, cwd}
//
//	POST /api/v1/templates/{name}/fork {new_name}        — copy YAML to operator dir
//	PUT  /api/v1/templates/{name}                         — overwrite YAML in operator dir
func (s *Server) templateApply(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/templates/")
	parts := strings.SplitN(path, "/", 2)
	if len(parts) == 1 && r.Method == http.MethodPut {
		// Save / publish operator-edited template YAML.
		name := parts[0]
		body, _ := io.ReadAll(r.Body)
		opDir := filepath.Join(s.rt.StateDir(), "catalog")
		_ = os.MkdirAll(opDir, 0o700)
		if err := os.WriteFile(filepath.Join(opDir, name+".yaml"), body, 0o600); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
			return
		}
		s.record(r.Context(), runtime.Event{
			Kind: "template_published",
			Body: fmt.Sprintf("operator published template %q (%d bytes)", name, len(body)),
			Meta: map[string]any{"template": name, "bytes": len(body)},
		})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": filepath.Join(opDir, name+".yaml")})
		return
	}
	if len(parts) == 2 && parts[1] == "fork" && r.Method == http.MethodPost {
		// Copy a built-in template YAML to operator dir so it's editable.
		srcName := parts[0]
		var req struct {
			NewName string `json:"new_name"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		newName := req.NewName
		if newName == "" {
			newName = srcName + "-fork"
		}
		if err := runtime.CheckName(newName); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		var srcPath string
		for _, d := range s.catalogDirs() {
			candidate := filepath.Join(d, srcName+".yaml")
			if _, err := os.Stat(candidate); err == nil {
				srcPath = candidate
				break
			}
		}
		if srcPath == "" {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "no such template: " + srcName})
			return
		}
		b, err := os.ReadFile(srcPath)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
			return
		}
		// Rewrite the leading `name:` field of the YAML (cheap regex-free
		// scan over the first non-comment line that starts with "name:")
		lines := strings.Split(string(b), "\n")
		for i, ln := range lines {
			trim := strings.TrimLeft(ln, " \t")
			if strings.HasPrefix(trim, "name:") {
				indent := ln[:len(ln)-len(trim)]
				lines[i] = indent + "name: " + newName
				break
			}
		}
		out := []byte(strings.Join(lines, "\n"))
		opDir := filepath.Join(s.rt.StateDir(), "catalog")
		_ = os.MkdirAll(opDir, 0o700)
		dstPath := filepath.Join(opDir, newName+".yaml")
		if err := os.WriteFile(dstPath, out, 0o600); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
			return
		}
		s.record(r.Context(), runtime.Event{
			Kind: "template_forked",
			Body: fmt.Sprintf("template %q forked → %q", srcName, newName),
			Meta: map[string]any{"src": srcName, "new": newName},
		})
		writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "name": newName, "path": dstPath, "body": string(out)})
		return
	}
	if len(parts) != 2 || parts[1] != "apply" || r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	templateName := parts[0]
	var req struct {
		Team       string
		Cwd        string
		ProviderID string `json:"provider_id"`
		// CloneURL is the specific repo URL from Stage 2 (#651) — must be
		// threaded into resolveProviderCwd so the team apply path clones
		// the right repo instead of the provider's generic base URL.
		CloneURL        string `json:"clone_url"`
		Topology        string
		ResumeStrategy  string                       `json:"resume_strategy"` // "" | "fresh" | "latest-in-cwd"
		MemberOverrides map[string]MemberOverrideReq `json:"member_overrides"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	// Find the template
	var p *catalog.TeamProfile
	for _, d := range s.catalogDirs() {
		ps, _ := catalog.LoadAll(d)
		for _, t := range ps {
			if t.Name == templateName {
				p = t
				break
			}
		}
		if p != nil {
			break
		}
	}
	if p == nil {
		why := "no such template: " + templateName
		for _, d := range s.catalogDirs() { // it may be there, with a fault
			if _, err := catalog.Load(filepath.Join(d, templateName+".yaml")); err != nil && !errors.Is(err, os.ErrNotExist) {
				why += ". " + err.Error()
			}
		}
		writeJSON(w, http.StatusNotFound, map[string]any{"error": why})
		return
	}
	team := req.Team
	if team == "" {
		team = p.Name
	}
	if err := runtime.CheckName(team); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	for _, m := range p.Members {
		if err := runtime.CheckRole(string(m.Role)); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": fmt.Sprintf("the role of %q: %v", m.Name, err)})
			return
		}
	}
	cwd, err := s.folderFor(r.Context(), req.ProviderID, req.Cwd, req.CloneURL, func(dir, address string) error {
		return s.rt.MayWorkIn(team, s.who(r.Context()), dir, address)
	})
	if r.Context().Err() != nil {
		return // nobody waits for the team any more, and its clone may not be complete
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	cwd, unused, err := s.rt.FolderForTeam(cwd, team) // its agents work in one
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
		return
	}
	defer unused()
	// Spawn each member; auto-join to team
	effectiveTopology := p.Topology
	if req.Topology != "" {
		effectiveTopology = runtime.Topology(req.Topology)
	}
	if _, _, err := s.begins(r.Context(), team, "", effectiveTopology); err != nil {
		writeJSON(w, busyOr400(err), map[string]any{"error": err.Error()})
		return
	}
	type spawned struct {
		Name, Role string
		Err        string `json:",omitempty"`
	}
	var results []spawned
	for _, m := range p.Members {
		role := runtime.Role(m.Role)
		if role != runtime.RoleShepherd {
			role = runtime.RoleWorker
		}
		ov := req.MemberOverrides[m.Name]
		// Effective per-member cwd: override > YAML m.Cwd > apply-time cwd.
		memberCwd := ov.Cwd
		if memberCwd == "" {
			memberCwd = m.Cwd
		}
		if memberCwd == "" {
			memberCwd = cwd
		}
		// Effective per-member system prompt:
		//   override.Prompt > member.Prompt > member.BriefOverride > role-default
		sysPrompt := ov.Prompt
		if sysPrompt == "" {
			sysPrompt = m.Prompt
		}
		if sysPrompt == "" {
			sysPrompt = m.BriefOverride
		}
		if sysPrompt == "" {
			if role == runtime.RoleShepherd {
				sysPrompt = prompts.ScrumMaster
			} else {
				sysPrompt = prompts.Worker
			}
		}
		// Resume resolution chain:
		//   1. override.ResumeUUID (operator picked explicitly per-member)
		//   2. resume_strategy="latest-in-cwd" → newest .jsonl in memberCwd
		//   3. fresh (override.Fresh=true also forces fresh even if 2 would resolve)
		var agentArgs []string
		if register.IsClaude(m.Agent) && !ov.Fresh {
			resumeUUID := ov.ResumeUUID
			if resumeUUID == "" && req.ResumeStrategy == "latest-in-cwd" {
				if latest := s.latestClaudeSessionUUID(m.Name, memberCwd); !s.rt.InConversation(latest) { // one of them has it
					resumeUUID = latest
				}
			}
			if resumeUUID != "" {
				agentArgs = append(agentArgs, "--resume", resumeUUID)
			}
		}
		// Guard against duplicate spawns: if a session with this name is
		// already live and healthy, skip re-spawning it — the operator hit
		// Launch twice or refreshed the page. If it exited, clear the record
		// so the spawn below doesn't fail with "already in use". (#647)
		if _, existingInfo := s.rt.Get(m.Name); existingInfo != nil {
			if !existingInfo.Exited {
				results = append(results, spawned{Name: m.Name, Role: string(m.Role)})
				continue
			}
			if err := s.rt.StopFor(s.doer(r.Context()), m.Name); errors.As(err, new(*runtime.NotKept)) {
				results = append(results, spawned{Name: m.Name, Role: string(m.Role), Err: plain(err)})
				continue
			}
		}
		// #651 — carry the team's Stage 2 clone_url as the lossless repo
		// URL, but only for members landing in the shared apply-time cwd (a
		// per-member cwd override points at a different repo, so we let Spawn
		// fall back to that repo's git-context origin URL).
		memberRepoURL := ""
		if memberCwd == cwd {
			memberRepoURL = req.CloneURL
		}
		_, newSess, err := s.rt.Spawn(runtime.SpawnSpec{
			Name:          m.Name,
			AgentSlug:     firstNonEmpty(ov.Agent, m.Agent),
			Team:          team,
			Role:          runtime.Role(m.Role),
			Member:        true,
			MemberBrief:   m.BriefOverride,
			Cwd:           memberCwd,
			ByPerson:      true,
			SystemPrompt:  sysPrompt,
			StatSheet:     m.StatSheet,
			AgentArgs:     agentArgs,
			For:           s.who(r.Context()),
			ClaudeTokenID: ov.ClaudeTokenID,
			RepoURL:       memberRepoURL,
		})
		res := spawned{Name: m.Name, Role: string(m.Role)}
		if err != nil {
			res.Err = plain(err)
		} else {
			// If the spawned member is a shepherd, kick off its watch
			// loop so it actually starts ticking (otherwise it'd sit at
			// the trust prompt indefinitely).
			if role == runtime.RoleShepherd && newSess != nil {
				s.rt.BootstrapShepherd(newSess, m.Name)
			}
		}
		results = append(results, res)
	}
	// Persist team apply for resurrect. Member→claude_uuid is "" at apply
	// time; the List() refresh fills it in as Claude writes its JSONL.
	memberRecs := make([]map[string]any, 0, len(p.Members))
	for _, m := range p.Members {
		memberRecs = append(memberRecs, map[string]any{
			"name":  m.Name,
			"agent": m.Agent,
			"role":  string(m.Role),
			"cwd": func() string {
				if m.Cwd != "" {
					return m.Cwd
				}
				return cwd
			}(),
			"claude_uuid":     "",
			"claude_token_id": req.MemberOverrides[m.Name].ClaudeTokenID,
		})
	}
	teamDir := filepath.Join(s.rt.StateDir(), "teams", team)
	_ = os.MkdirAll(teamDir, 0o700)
	apply := map[string]any{
		"template":    p.Name,
		"team":        team,
		"cwd":         cwd,
		"topology":    string(effectiveTopology),
		"members":     memberRecs,
		"last_active": time.Now().UTC().Format(time.RFC3339),
	}
	if b, err := json.MarshalIndent(apply, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(teamDir, "apply.json"), b, 0o600)
	}
	s.rt.RecordEvent(runtime.Event{
		Kind: "template_applied", Actor: "runtime",
		Body: fmt.Sprintf("template %q applied as team %q (%d members)", p.Name, team, len(p.Members)), Meta: map[string]any{"team": team},
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"template": p.Name, "team": team, "members": results,
	})
}

// savedTeam reads the apply.json of a team. When the team or a member has a name
// from before names were checked, both get one that is allowed, on disk too.
func (s *Server) savedTeam(team string) (name string, apply []byte, err error) {
	root := filepath.Join(s.rt.StateDir(), "teams")
	apply, err = os.ReadFile(filepath.Join(root, team, "apply.json"))
	if err != nil {
		return team, nil, err
	}
	var rec map[string]any
	if json.Unmarshal(apply, &rec) != nil {
		return team, apply, nil // the caller says what is wrong with it
	}
	members, _ := rec["members"].([]any)
	var names []string
	for _, m := range members {
		if m, ok := m.(map[string]any); ok {
			name, _ := m["name"].(string)
			names = append(names, name)
		}
	}
	changed, now := false, s.rt.AgentsComeBack(names)
	for _, m := range members {
		if m, ok := m.(map[string]any); ok {
			if name, _ := m["name"].(string); now[name] != name {
				m["name"], changed = now[name], true
			}
		}
	}
	if was, _ := rec["cwd"].(string); was != "" {
		dir, _, err := s.rt.FolderForTeam(was, team)
		if err != nil {
			return team, nil, err
		}
		for _, m := range members {
			if m, ok := m.(map[string]any); ok && m["cwd"] == was {
				m["cwd"] = dir
			}
		}
		rec["cwd"], changed = dir, changed || dir != was
	}
	var teams []string
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		teams = append(teams, e.Name())
	}
	if name = runtime.AllowedNames(append(teams, team))[team]; name != team {
		rec["team"], changed = name, true
		if err := os.Rename(filepath.Join(root, team), filepath.Join(root, name)); err != nil {
			return team, nil, err
		}
	}
	if changed {
		if apply, err = json.MarshalIndent(rec, "", "  "); err == nil {
			err = os.WriteFile(filepath.Join(root, name, "apply.json"), apply, 0o600)
		}
	}
	return name, apply, err
}

// resurrectTeamHandler — POST /api/v1/teams/{name}/resurrect
// Reads <stateDir>/teams/<name>/apply.json and re-spawns every member
// using its last-known claude_uuid as --resume. Used by the wizard's
// Saved-teams card.
func (s *Server) resurrectTeamHandler(w http.ResponseWriter, r *http.Request, team string) {
	team, b, err := s.savedTeam(team)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "no saved state for team " + team})
		return
	}
	if s.rt.PauseOf(team) != nil {
		no := &runtime.ProjectPaused{Project: team}
		writeJSON(w, busyOr400(no), map[string]any{"error": no.Error()})
		return
	}
	var rec struct {
		Template string `json:"template"`
		Cwd      string `json:"cwd"`
		Topology string `json:"topology"`
		Members  []struct {
			Name, Agent, Role, Cwd, ClaudeUUID string `json:"-"`
		} `json:"members"`
	}
	// Use a flexible decode so JSON tags match the saved shape.
	var loose struct {
		Template string                   `json:"template"`
		Cwd      string                   `json:"cwd"`
		Topology string                   `json:"topology"`
		Members  []map[string]interface{} `json:"members"`
	}
	if err := json.Unmarshal(b, &loose); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
		return
	}
	_ = rec
	// Ensure team exists with saved topology
	if _, _, err := s.begins(r.Context(), team, "", runtime.Topology(loose.Topology)); err != nil {
		writeJSON(w, busyOr400(err), map[string]any{"error": err.Error()})
		return
	}
	type res struct {
		Name string `json:"name"`
		Err  string `json:"err,omitempty"`
	}
	var results []res
	for _, m := range loose.Members {
		name, _ := m["name"].(string)
		agent, _ := m["agent"].(string)
		role, _ := m["role"].(string)
		mcwd, _ := m["cwd"].(string)
		uuid, _ := m["claude_uuid"].(string)
		account, _ := m["claude_token_id"].(string)
		if mcwd == "" {
			mcwd = loose.Cwd
		}
		var args []string
		if uuid != "" && register.IsClaude(agent) {
			args = append(args, "--resume", uuid)
		}
		if role != "" { // saved before roles were checked, maybe
			role = runtime.AllowedNames([]string{role})[role]
		}
		role0 := runtime.Role(role)
		if role0 != runtime.RoleShepherd {
			role0 = runtime.RoleWorker
		}
		// Try to source a default prompt
		var sysPrompt string
		if role0 == runtime.RoleShepherd {
			sysPrompt = prompts.ScrumMaster
		} else {
			sysPrompt = prompts.Worker
		}
		if s.rt.IsStopped(name) { // it is there, with its home and its conversation
			one := res{Name: name}
			if may, _ := s.rightOver(r.Context(), name); !may.Has(rights.OrderWork) { // it works in another project now
				one.Err = errNobody.Error()
			} else if _, err := s.rt.Start(name); err != nil {
				one.Err = plain(err)
			}
			results = append(results, one)
			continue
		}
		by := runtime.Order{Person: s.who(r.Context()), Team: team}
		if account != "" && !s.rt.MayRunOn(account, by) {
			account = "" // somebody else has picked theirs then. Whoever starts the team again orders the work now
		}
		_, newSess, err := s.rt.Spawn(runtime.SpawnSpec{
			Name: name, AgentSlug: agent, Team: team, Role: runtime.Role(role), Member: true, Cwd: mcwd, ByPerson: true,
			SystemPrompt: sysPrompt, AgentArgs: args, For: by.Person, ClaudeTokenID: account,
		})
		r := res{Name: name}
		if err != nil {
			r.Err = plain(err)
		} else {
			if role0 == runtime.RoleShepherd && newSess != nil {
				s.rt.BootstrapShepherd(newSess, name)
			}
		}
		results = append(results, r)
	}
	s.record(r.Context(), runtime.Event{
		Kind: "team_resurrected",
		Body: fmt.Sprintf("team %q resurrected from saved state (%d members)", team, len(results)),
		Meta: map[string]any{"team": team},
	})
	writeJSON(w, http.StatusOK, map[string]any{"team": team, "members": results})
}

// eventsHandler returns the most recent N events (default 200).
func (s *Server) eventsHandler(w http.ResponseWriter, r *http.Request) {
	limit := 200
	if l := r.URL.Query().Get("limit"); l != "" {
		fmt.Sscanf(l, "%d", &limit)
	}
	all := []runtime.Event{}
	for _, e := range s.rt.Events(limit) {
		if e, ok := s.eventFor(r.Context(), e); ok {
			all = append(all, e)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": all})
}

// eventsStream — server-sent events of every runtime event. Stays open
// for the dashboard's live events strip, until ReconnectAfter. Each line:
//
//	data: {"id":"...","at":"...","kind":"...","actor":"...","body":"...","meta":{...}}
func (s *Server) eventsStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	over := s.endOf(w)
	defer over.Stop()
	chats, quiet := s.transcripts.subscribe(allTeams)
	defer quiet()
	courses, still := s.courses.subscribe(allTeams)
	defer still()
	library, silent := s.library.subscribe(allTeams)
	defer silent()
	ch, unsub := s.rt.SubscribeEvents() // before what is told again, so that nothing falls between
	defer unsub()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	// Replay recent events first so the client has context.
	told := map[string]bool{}
	for _, e := range s.rt.Events(50) {
		if e, ok := s.eventFor(r.Context(), e); ok {
			told[e.ID] = true
			b, _ := json.Marshal(e)
			fmt.Fprintf(w, "data: %s\n\n", string(b))
		}
	}
	flusher.Flush()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-over.C:
			return
		case <-chats: // something is new in one of them, the page reads it
			fmt.Fprint(w, "event: chats\ndata: {}\n\n")
			flusher.Flush()
		case <-courses: // the same for the course of a project
			_, _ = fmt.Fprint(w, "event: course\ndata: {}\n\n")
			flusher.Flush()
		case <-library: // and for what agents make
			_, _ = fmt.Fprint(w, "event: artifacts\ndata: {}\n\n")
			flusher.Flush()
		case e, ok := <-ch:
			if !ok {
				return
			}
			if e, ok = s.eventFor(ctx, e); !ok {
				continue
			}
			b, _ := json.Marshal(e)
			if !told[e.ID] {
				fmt.Fprintf(w, "data: %s\n\n", string(b))
			}
			if e.Kind == "connect" { // by its own name: what is told again above opens no chat
				fmt.Fprintf(w, "event: connect\ndata: %s\n\n", string(b))
			}
			flusher.Flush()
		}
	}
}

// decodeClaudeProjectDir converts Claude's "-home-you-repos-project"
// directory name back to "/home/you/repos/project". Hyphens are
// ambiguous (talent-mesh could be "/talent/mesh" or "/talent-mesh") —
// we resolve by trying each interpretation and picking the one that
// exists on disk. Falls back to naive "-"→"/" replacement if no
// candidate is found.
func decodeClaudeProjectDir(dirName string) string {
	if !strings.HasPrefix(dirName, "-") {
		return ""
	}
	trimmed := strings.TrimPrefix(dirName, "-")
	// Recursive search: at each hyphen, try both "/" and literal "-" and
	// pick the longest existing prefix. Bounded to keep cost predictable.
	resolved := resolveClaudeDirName("/", trimmed, 0)
	if resolved != "" {
		return resolved
	}
	// Last-resort: naive decode.
	return "/" + strings.ReplaceAll(trimmed, "-", "/")
}

func resolveClaudeDirName(prefix, remaining string, depth int) string {
	if depth > 12 || remaining == "" {
		full := prefix + remaining
		if _, err := os.Stat(full); err == nil {
			return full
		}
		return ""
	}
	// Try splitting at the leftmost hyphen.
	idx := strings.IndexByte(remaining, '-')
	if idx < 0 {
		full := prefix + remaining
		if _, err := os.Stat(full); err == nil {
			return full
		}
		return ""
	}
	head := remaining[:idx]
	tail := remaining[idx+1:]
	// Prefer the slash interpretation when the prefix+head exists as a dir.
	if head != "" {
		slashCandidate := prefix + head
		if fi, err := os.Stat(slashCandidate); err == nil && fi.IsDir() {
			r := resolveClaudeDirName(slashCandidate+"/", tail, depth+1)
			if r != "" {
				return r
			}
		}
	}
	// Else try keeping the hyphen literal and recursing.
	return resolveClaudeDirName(prefix, head+"-"+tail, depth+1)
}

func truncate(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// stillComes is how often writesWhenThere says that the answer still comes.
const stillComes = 10 * time.Second

// writesWhenThere sends the head of a good answer at once, and a space now and then until the work is done: JSON takes
// spaces before it. What stands in front of Agenity gives up a call that has no head after half a minute, and says then
// that Agenity does not answer. So it is for work that takes long and of which every result is a good answer.
func writesWhenThere(w http.ResponseWriter, every time.Duration, work func() any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	out := http.NewResponseController(w)
	_ = out.Flush()
	done, quiet := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(quiet)
		for tick := time.NewTicker(every); ; {
			select {
			case <-done:
				tick.Stop()
				return
			case <-tick.C:
				_, _ = io.WriteString(w, " ")
				_ = out.Flush()
			}
		}
	}()
	is := func() any {
		defer func() { close(done); <-quiet }() // also when the work panics: nobody writes to w after that
		return work()
	}()
	_ = json.NewEncoder(w).Encode(is)
}

// globalMDHandler returns the content of ~/.claude/CLAUDE.md (the user-global
// instruction file that Claude Code reads on every session). Read-only; used
// by the settings of an agent, under what it was told.
func (s *Server) globalMDHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"body": ""})
		return
	}
	data, err := s.rt.ReadFile(filepath.Join(home, ".claude", "CLAUDE.md"))
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"body": ""})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"body": string(data)})
}

// ─── vault handlers ──────────────────────────────────────────────────────────

func (s *Server) vaultRoot(w http.ResponseWriter, r *http.Request) {
	if s.Vault == nil {
		http.Error(w, "vault not initialised", http.StatusServiceUnavailable)
		return
	}
	switch r.Method {
	case http.MethodGet:
		// A sign-in for Claude from a version before 0.18 is shown as an account.
		type owned struct {
			vault.CredMeta
			Owner string `json:"owner,omitempty"` // the name, when somebody else has connected it
			Left  bool   `json:"left,omitempty"`  // who asks may take it away nevertheless: its person was taken out
		}
		all := []owned{}
		for _, c := range s.Vault.List() {
			if c.Provider != "claude-oauth" && c.Provider != sources.TokenKind && !vault.OfSignIn(c.Provider) { // the second stands in the Library
				name := s.notMe(r.Context(), s.ownerOf(people.Subscription, c.ID))
				all = append(all, owned{c, name, name != "" && s.mayRemove(r.Context(), c.ID)})
			}
		}
		writeJSON(w, http.StatusOK, all)
	case http.MethodPost:
		var body struct {
			ID       string `json:"id"`
			Provider string `json:"provider"`
			Label    string `json:"label"`
			EnvVar   string `json:"env_var"`
			Value    string `json:"value"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if body.Provider == "" || body.Value == "" {
			http.Error(w, "provider and value required", http.StatusBadRequest)
			return
		}
		if body.Provider == sources.TokenKind || s.isOfSource(body.ID) {
			http.Error(w, "This is connected in the Library", http.StatusBadRequest)
			return
		}
		if vault.OfSignIn(body.Provider) || s.Vault.IsSignInKey(body.ID) {
			http.Error(w, "This is connected under Connectors", http.StatusBadRequest)
			return
		}
		if runtime.SignsIn(body.Provider) {
			http.Error(w, "Agenity keeps no sign-in for this subscription. Connect the account in the dashboard", http.StatusBadRequest)
			return
		}
		if err := s.rt.TakesPlan(body.Provider, body.Value, connectors.Here.GoesTo(body.Provider)); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if body.ID != "" && !s.mayChange(r.Context(), body.ID) {
			notTheirs(w)
			return
		}
		if was := body.ID != "" && s.Vault.IsStepKey(body.ID); was || body.Provider == vault.StepKey {
			if body.ID != "" && (!was || body.Provider != vault.StepKey) {
				http.Error(w, "The key of a step stays one, and no other key becomes one. Make a new one.", http.StatusConflict)
				return
			}
			id, err := s.storesStepKey(r.Context(), body.ID, body.Label, body.Value)
			if err != nil {
				http.Error(w, err.Error(), http.StatusConflict)
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"id": id})
			return
		}
		id, err := s.stores(r.Context(), body.ID, body.Provider, body.Label, body.EnvVar, body.Value)
		if err != nil {
			http.Error(w, plain(err), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"id": id})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) vaultByID(w http.ResponseWriter, r *http.Request) {
	if s.Vault == nil {
		http.Error(w, "vault not initialised", http.StatusServiceUnavailable)
		return
	}
	if r.Method != http.MethodDelete {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/v1/vault/")
	if id == "" {
		http.Error(w, "id required", http.StatusBadRequest)
		return
	}
	if s.isOfSource(id) || s.Vault.IsSignInKey(id) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if !s.mayRemove(r.Context(), id) {
		notTheirs(w)
		return
	}
	if why := s.keepsStepKeys(id); why != "" {
		http.Error(w, why, http.StatusConflict)
		return
	}
	if err := s.Vault.Delete(id); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	s.isGone(id)
	writeJSON(w, http.StatusOK, map[string]string{"deleted": id})
}

func (s *Server) vaultProviders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	type providerResp struct {
		ID          string `json:"id"`
		Label       string `json:"label"`
		DefaultEnv  string `json:"default_env"`
		Description string `json:"description"`
	}
	out := []providerResp{}
	for _, p := range register.Current().Providers {
		if !runtime.SignsIn(p.Account) { // the vault takes no sign-in of a program
			out = append(out, providerResp{ID: p.Account, Label: p.Name, DefaultEnv: p.Env, Description: p.About})
		}
	}
	others := append([]vault.GitToken{{ID: "newapi", ProviderMeta: vault.KnownProviders["newapi"]}}, vault.GitTokens()...)
	for _, one := range append(others, vault.GitToken{ID: "custom", ProviderMeta: vault.KnownProviders["custom"]}) {
		out = append(out, providerResp{ID: one.ID, Label: one.Label, DefaultEnv: one.DefaultEnv, Description: one.Description})
	}
	writeJSON(w, http.StatusOK, out)
}

// agentsCatalog surfaces the compiled-in + override agent registry so the
// spawn wizard can let operators pick an agent type (#127 R5 redo).
// Returns a slim view: slug + label + description + which credential
// types it expects, hiding internal Binary / DefaultArgs / RequiredEnv.
func (s *Server) agentsCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	type entry struct {
		Slug         string   `json:"slug"`
		Label        string   `json:"label"`
		Description  string   `json:"description"`
		RequiresVCS  bool     `json:"requires_vcs"`  // tokens of a Git service are useful
		RequiresAuth string   `json:"requires_auth"` // the kind of its account, "" (none)
		RequiredEnv  []string `json:"required_env,omitempty"`
	}
	programs := register.Current().Programs
	out := make([]entry, 0, len(programs))
	for _, p := range programs {
		e := entry{Slug: p.ID, Label: p.Name, Description: p.About, RequiredEnv: p.Needs}
		if p.SignIn != nil {
			e.RequiresAuth = p.SignIn.From
		} else if len(p.Keys) > 0 {
			e.RequiresAuth = p.Keys[0].From
		}
		e.RequiresVCS = e.RequiresAuth != ""
		out = append(out, e)
	}
	writeJSON(w, http.StatusOK, map[string]any{"agents": out})
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

// stripEnvKey returns env with all KEY=... entries matching key removed.
// Used to keep ANTHROPIC_API_KEY out of agents that work with a subscription.
func stripEnvKey(env []string, key string) []string {
	prefix := key + "="
	out := env[:0]
	for _, e := range env {
		if strings.HasPrefix(e, prefix) {
			continue
		}
		out = append(out, e)
	}
	return out
}

func logMiddleware(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		h.ServeHTTP(w, r)
		_ = fmt.Sprintf // placeholder for future structured logging
		_ = start
	})
}

// authProviderValidator adapts auth.AuthProvider to a2a.TokenValidator.
// #225 row B1 — bridges the runtimehttp Server's existing auth provider
// (HS256 dashboard JWT today; ES256 / OAuth2 / mTLS layered later) to
// the A2A AuthMiddleware's minimal seam without internal/a2a importing
// internal/auth (cycle-breaker).
type authProviderValidator struct {
	provider auth.AuthProvider
}

func (v *authProviderValidator) Validate(ctx context.Context, token string) (string, error) {
	id, err := v.provider.Validate(ctx, token)
	if err != nil {
		return "", err
	}
	if id == nil {
		return "", fmt.Errorf("auth: validator returned nil identity")
	}
	return id.Subject, nil
}

// peersList implements GET /api/v1/peers — returns the cached peer
// agent-cards persisted by the federation orchestrator (#225 row C1).
// Always returns an array (possibly empty); never 503 when federation
// is disabled — operator sees an empty list + UI can prompt them to
// configure --federation-registry-url.
func (s *Server) peersList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.AgentCardStore == nil {
		writeJSON(w, http.StatusOK, map[string]any{"peers": []any{}})
		return
	}
	cards, err := s.AgentCardStore.List(r.Context(), persistence.AgentCardListOpts{})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
		return
	}
	type peerView struct {
		SID      string          `json:"sid"`
		Name     string          `json:"name"`
		Card     json.RawMessage `json:"card"`
		SyncedAt time.Time       `json:"syncedAt"`
	}
	out := make([]peerView, 0, len(cards))
	for _, c := range cards {
		if s.rt != nil && !s.seesAgent(r.Context(), c.Name) {
			continue
		}
		out = append(out, peerView{
			SID:      c.SID,
			Name:     c.Name,
			Card:     json.RawMessage(c.Body),
			SyncedAt: c.SyncedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"peers": out})
}

// webrtcICE accepts ICE candidates trickled from the offering peer.
// v0.9.3 scaffold: parses the candidate + returns 200; full plumbing
// requires session-keyed PeerConnection routing (#311 C5.2 follow-up
// — track open peer connections by session-id from the offer's SDP).
//
// Refs #311 (C5.1) #311 (C5).
func (s *Server) webrtcICE(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// Parse the body just to validate it's a candidate envelope; the
	// candidate trickle is best-effort + the negotiation is driven by
	// the answerer's own ICE gathering at this layer.
	body, _ := io.ReadAll(r.Body)
	defer r.Body.Close()
	if len(body) == 0 {
		http.Error(w, "empty body", http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// tasksList implements GET /api/v1/tasks: the newest 50 messages that agents got, each with who wrote
// it, to whom, how it begins, and whether the one who got it has written back since. With ?to=<agent>
// only what others wrote to that agent: this is how a person sees who waits for an answer of it.
// Always an array, also where nothing keeps them.
//
// Refs #225 row G2.
func (s *Server) tasksList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	type taskView struct {
		ID        string    `json:"id"`
		RunnerSID string    `json:"runnerSID"`
		State     string    `json:"state"`
		Method    string    `json:"method"`
		From      string    `json:"from,omitempty"`
		To        string    `json:"to,omitempty"`
		Text      string    `json:"text,omitempty"`
		Answered  bool      `json:"answered"`
		Unread    bool      `json:"unread,omitempty"` // it was given that and has not read it yet
		CreatedAt time.Time `json:"createdAt"`
		UpdatedAt time.Time `json:"updatedAt"`
	}
	const most, read, letters = 50, 200, 280
	out := []taskView{}
	if s.TaskStore == nil {
		writeJSON(w, http.StatusOK, map[string]any{"tasks": out})
		return
	}
	tasks, err := s.TaskStore.List(r.Context(), persistence.TaskListOpts{Newest: true, Limit: read})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
		return
	}
	to := r.URL.Query().Get("to")
	wrote := map[[2]string]bool{} // who has written to whom after the one that is looked at
	var unread []string
	if to != "" && s.rt != nil {
		unread = s.rt.Unread(to)
	}
	reads := s.readsTasks(r.Context())
	for _, task := range tasks {
		if s.isTheirs(r.Context(), task) || !reads(task) {
			continue
		}
		one := taskView{ID: task.ID, RunnerSID: task.RunnerSID, State: task.State, Method: task.Method, CreatedAt: task.CreatedAt, UpdatedAt: task.UpdatedAt}
		var msg a2a.Message
		if json.Unmarshal(task.InputBlob, &msg) == nil {
			one.From, one.To = msg.From, msg.ContextID
			one.Text, _ = a2a.ExtractText(msg)
			if cut := []rune(one.Text); len(cut) > letters {
				one.Text = string(cut[:letters]) + " …"
			}
			one.Answered, one.Unread = wrote[[2]string{one.To, one.From}], slices.Contains(unread, one.ID)
			wrote[[2]string{one.From, one.To}] = true
		}
		if to != "" && (one.To != to || one.From == "" || one.From == to || runtime.IsPerson(one.From)) {
			continue
		}
		if out = append(out, one); len(out) == most {
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": out})
}

// taskByID implements GET /api/v1/tasks/{id} — returns the FULL task
// envelope including the decoded input Message + output result blobs.
// Drives the dashboard's A2A Inbox detail panel so operators can see
// WHO talked to WHOM and WHAT was said. Bearer auth required.
func (s *Server) taskByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method not allowed"})
		return
	}
	if s.TaskStore == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "task store not configured"})
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/v1/tasks/")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "task id required"})
		return
	}
	t, err := s.TaskStore.Get(r.Context(), id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "no such task: " + id})
		return
	}
	if s.isTheirs(r.Context(), t) || !s.readsTasks(r.Context())(t) {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "no such task: " + id})
		return
	}
	// Decode input/output blobs as raw JSON for the UI to pretty-print.
	// Surface decode errors as nil so the rest of the envelope still renders.
	var input any
	if len(t.InputBlob) > 0 {
		_ = json.Unmarshal(t.InputBlob, &input)
	}
	var output any
	if len(t.OutputBlob) > 0 {
		_ = json.Unmarshal(t.OutputBlob, &output)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":        t.ID,
		"runnerSID": t.RunnerSID,
		"state":     t.State,
		"method":    t.Method,
		"createdAt": t.CreatedAt,
		"updatedAt": t.UpdatedAt,
		"input":     input,
		"output":    output,
	})
}
