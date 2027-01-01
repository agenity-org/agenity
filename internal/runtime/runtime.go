// Package runtime owns the live operational state of a chepherd instance:
// session registry, tribe + role + shepherding metadata, and the spawn /
// assign / list / grant operations the MCP server and TUI both call.
//
// One Runtime per chepherd process. Goroutine-safe (sync.Mutex-protected).
// Persists per-session metadata to ~/.local/state/chepherd/sessions/<id>.json
// so the runtime can be restarted without losing tribe/role assignments.
package runtime

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	agententity "github.com/agenity-org/agenity/internal/agent"
	"github.com/agenity-org/agenity/internal/artifacts"
	mutual "github.com/agenity-org/agenity/internal/asks"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/fit"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/own"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/ptyhost/agentcatalog"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/roles"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/scrummaster"
	"github.com/agenity-org/agenity/internal/skills"
	"github.com/agenity-org/agenity/internal/texts"
	"github.com/google/uuid"
)

// Role is what an agent does inside its tribe.
type Role string

const (
	RoleWorker   Role = "worker"
	RoleShepherd Role = "shepherd"
)

// SessionInfo is the metadata chepherd tracks for each live session.
// session.Session is the live process; SessionInfo is the framework
// context (name, team, role, etc.).
type SessionInfo struct {
	ID        string `json:"id"`    // ptyhost session ID (stable across restart attempts)
	Name      string `json:"name"`  // canonical @-address (e.g. "builder-1")
	AgentSlug string `json:"agent"` // claude-code, qwen-code, etc.

	// #172 — first-class Agent entity backing this session. AgentID is
	// the stable UUID; PVCHandle is the podman-volume / k8s-PVC mounted
	// at /workspace inside the agent container. Both stay constant
	// across resume / handoff (#173 / #STAGE-3); the live session ID
	// (above) rotates per attach.
	AgentID   string `json:"agent_id,omitempty"`
	PVCHandle string `json:"pvc_handle,omitempty"`
	Team      string `json:"team"` // team membership — workers in same team @-reach freely
	Role      Role   `json:"role"` // worker | shepherd
	// Roles are what it answers for now, as IDs. See carries.go.
	Roles   []string `json:"roles,omitempty"`
	Skills  []string `json:"skills,omitempty"` // that were chosen for it, as IDs of the library
	Cwd     string   `json:"cwd"`              // working directory the agent was spawned in
	folder  folder   // what it has of the machine; Cwd is that or lies in it
	stopped bool     // somebody stopped it; not set for one that ended by itself
	// OwnFolder: nobody named a folder for it, and Cwd is one that Agenity made. See own_folder.go.
	OwnFolder bool `json:"own_folder,omitempty"`
	// GraphifyDisabled opts the session out of the #725 code-graph plugin
	// (carried from SpawnSpec.DisableGraphify so the spawn hook can check it).
	GraphifyDisabled bool      `json:"graphify_disabled,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	// AgentCreatedAt is when the agent was started for the first time. CreatedAt is its
	// last start. Lists sort by it, so that an agent keeps its place.
	AgentCreatedAt time.Time `json:"agent_created_at,omitzero"`
	Paused         bool      `json:"paused"`

	// #694 — operator-set identity icon (emoji) shown across the
	// dashboard (rail row, terminal tab, transcript chip, inspector
	// header). Empty → the UI derives a default from Role. Set via
	// PATCH /api/v1/sessions/{name}/icon; persists across restarts.
	Icon string `json:"icon,omitempty"`

	// Set non-empty only when Role == RoleShepherd. Teams this shepherd oversees.
	Shepherding []string `json:"shepherding,omitempty"`

	// Where is the place in which it runs when that is not this installation, and Far how it
	// is there; see elsewhere.go.
	Where string    `json:"where,omitempty"`
	Far   *FarState `json:"far,omitempty"`

	// PID of the spawned child process (the actual agent CLI — claude,
	// qwen-code, etc). Surfaces in the dashboard right pane "Process" card.
	PID int `json:"pid,omitempty"`

	// Git context — populated at spawn from `git config --get remote.origin.url`
	// and `git branch --show-current` when cwd is a git repo. Static for
	// the GitHubURL (origin doesn't change mid-session); Branch is refreshed
	// on every List() call.
	GitHubURL string `json:"github_url,omitempty"`
	Branch    string `json:"branch,omitempty"`

	// RepoURL is the LOSSLESS canonical repo URL the session is bound to,
	// carried from the spawn's clone_url (Stage 2 selection). Stored at
	// spawn BEFORE the cwd-encoding flattens `/ . :` → `-`, so the
	// dashboard's Agent Details REPO link can render it exactly instead of
	// reverse-decoding the lossy cwd. Falls back to the git-context URL when
	// no clone_url was supplied. Frontend (CalmInspector) prefers this.
	RepoURL string `json:"repo_url,omitempty"`

	// Exit detection — flipped by the activity sniffer when the PTY EOFs.
	// Failed exits (non-zero code) stay in List() so the operator can see
	// what went wrong; after a clean exit the agent is listed as stopped.
	Exited   bool `json:"exited,omitempty"`
	ExitCode int  `json:"exit_code,omitempty"`

	// #363 — trailing tail of PTY stdout/stderr captured at agent
	// death. Surfaced in dashboard agent-details.
	LastOutput string `json:"last_output,omitempty"`

	// Activity counters (populated by the runtime's per-session sniffer).
	// Reported on every Get/List; values are wall-clock snapshots.
	TotalBytes  int64   `json:"total_bytes"`
	Bytes5m     int64   `json:"bytes_5m"`
	Chunks5m    int     `json:"chunks_5m"` // distinct PTY writes in last 5 min
	IdleSeconds float64 `json:"idle_seconds"`

	// Latest scorecard produced by shepherd. Fields are 0..10 (Goal,
	// Velocity, Focus, EndState, Discipline). Nil until shepherd's first
	// tick assesses this session; UI shows "—" + "shepherd assessing..."
	// when absent.
	Scorecard *Scorecard `json:"scorecard,omitempty"`

	// What it has used of its models, and what the agents that it started have used. Known
	// for programs whose calls go through the daemon; see model_gate.go.
	Spent      *Spent `json:"spent,omitempty"`
	SpentBelow *Spent `json:"spent_below,omitempty"`
	Plan       *Plan  `json:"plan,omitempty"` // of a lead

	// TrustBand is derived from Scorecard.D at scorecard-update time.
	// Drives the shepherd's adaptive tick interval.
	TrustBand TrustBand `json:"trust_band,omitempty"`

	// ScrumMaster verdict history — count of coach/intervene verdicts AND
	// the most recent one (with timestamp + message). Empty until first
	// non-silent verdict.
	InterventionCount int       `json:"intervention_count,omitempty"`
	LastVerdict       string    `json:"last_verdict,omitempty"` // silent|praise|coach|intervene
	LastVerdictAt     time.Time `json:"last_verdict_at,omitempty"`
	LastVerdictMsg    string    `json:"last_verdict_msg,omitempty"`

	// v0.6: operator-configurable per-agent settings.
	// SystemPrompt is the effective prompt the agent was spawned with
	// (either the role default from internal/prompts/*.md, or an operator
	// override). Surfaced read-only in WidgetAgentPrompt; refining a
	// running agent's working instructions goes through POST .../poke-prompt
	// which writes a fresh user message and updates this field.
	SystemPrompt string         `json:"system_prompt,omitempty"`
	StatSheet    AgentStatSheet `json:"stat_sheet,omitempty"`

	// Live Claude-side details, refreshed in List() from the most recent
	// JSONL the spawned agent is writing to. Cheap to compute (we only
	// scan the last ~50 lines of one file). Zero values when not applicable
	// (non-claude-code agents) or when no JSONL has been written yet.
	Model         string `json:"model,omitempty"`          // e.g. "claude-opus-4-7"
	ModelName     string `json:"model_name,omitempty"`     // the same for a person, of every program: "Kimi K2.5"
	ProgramName   string `json:"program_name,omitempty"`   // its program for a person: "Claude Code"
	ContextSize   int    `json:"context_size,omitempty"`   // model context window (e.g. 200_000 or 1_000_000)
	ContextTokens int    `json:"context_tokens,omitempty"` // tokens currently held in the window (last usage block)
	ClaudeUUID    string `json:"claude_uuid,omitempty"`    // sessionId of the JSONL Claude is appending to

	// ContainerRuntime is "podman", "docker", or "bare" — how this agent was spawned.
	ContainerRuntime string `json:"container_runtime,omitempty"`
	// AgentHomeDir is the per-agent persistent home directory on the host.
	AgentHomeDir string `json:"agent_home_dir,omitempty"`

	// ClaudeTokenID is the account that was picked, as in SpawnSpec. Empty when it
	// gave way to another.
	ClaudeTokenID string `json:"claude_token_id,omitempty"`
	// ClaudeAccount is the subscription that the agent runs on: an account of Claude, see
	// ClaudeAccounts, or a plan of another maker (plans.go).
	ClaudeAccount string `json:"claude_account,omitempty"`
	claudeHome    string // see Runtime.claudeHome

	// CameBack: the daemon started it by itself. Resumed: it goes on with an
	// earlier conversation. Note is what the person should know about that.
	CameBack bool   `json:"came_back,omitempty"`
	Resumed  bool   `json:"resumed,omitempty"`
	Note     string `json:"note,omitempty"`
	// ComingBack is set for an agent that should run and does not; see Waiting.
	ComingBack *ComingBack `json:"coming_back,omitempty"`

	Halt *Halt `json:"halt,omitempty"` // why it runs and does not answer; all of it is known to Agents alone
	// Shift says that it hands over ("hands_over"), will be the lead ("next") or was it
	// ("before"), and Rests until when it pauses; see shifts.go.
	Shift string     `json:"shift,omitempty"`
	Rests *time.Time `json:"rests,omitempty"`
	// Continues is set while a person's choice of another model for it is on its way, and Chosen
	// when a person chose on what it runs; see continue_with.go.
	Continues *Continues `json:"continues,omitempty"`
	Chosen    bool       `json:"chosen,omitempty"`

	container string  // the name it was started with; a rename does not reach its container
	goesOn    bool    // as in SpawnSpec
	run       *farRun // of an agent elsewhere
	lost      *lost   // its container ended, see elsewhere.go
	onceMore  bool    // its start was cut off, and it is started again where it is
}

// Scorecard is shepherd's latest 5-axis assessment of a session.
// Goal/Velocity/Focus/End-state from the legacy supervisor; Discipline
// (CLAUDE.md/canon compliance) added as the 5th. Each axis is 0..10.
type Scorecard struct {
	Goal       float64   `json:"G"`
	Velocity   float64   `json:"V"`
	Focus      float64   `json:"F"`
	EndState   float64   `json:"E"`
	Discipline float64   `json:"D"`
	Note       string    `json:"note,omitempty"`
	At         time.Time `json:"at"`
}

// TrustBand is the adaptive coaching level derived from scorecard data.
// Maps to tick intervals: trusted=30m, standard=10m, concerned=5m, crisis=2m.
type TrustBand string

const (
	TrustBandTrusted   TrustBand = "trusted"   // D >= 8
	TrustBandStandard  TrustBand = "standard"  // D >= 6
	TrustBandConcerned TrustBand = "concerned" // D >= 4
	TrustBandCrisis    TrustBand = "crisis"    // D < 4
)

// BandFromScorecard derives the trust band from a scorecard's discipline
// score. Returns TrustBandStandard if sc is nil (no scorecard yet).
func BandFromScorecard(sc *Scorecard) TrustBand {
	if sc == nil {
		return TrustBandStandard
	}
	switch {
	case sc.Discipline >= 8:
		return TrustBandTrusted
	case sc.Discipline >= 6:
		return TrustBandStandard
	case sc.Discipline >= 4:
		return TrustBandConcerned
	default:
		return TrustBandCrisis
	}
}

// BandTickInterval returns the shepherd tick interval for a given trust band.
func BandTickInterval(b TrustBand) time.Duration {
	switch b {
	case TrustBandTrusted:
		return 30 * time.Minute
	case TrustBandConcerned:
		return 5 * time.Minute
	case TrustBandCrisis:
		return 2 * time.Minute
	default: // standard
		return 10 * time.Minute
	}
}

// sessionActivity holds the running tally for one session — used by the
// runtime's per-session sniffer goroutine to populate SessionInfo's
// activity counters without locking the main runtime.
type sessionActivity struct {
	over    *spoke // Agenity talks with it, and knows whether it works
	mu      sync.Mutex
	total   int64
	last    time.Time
	created time.Time
	recent  []recentChunk // chunks within the last 5 minutes
}

type recentChunk struct {
	at   time.Time
	size int
}

// snapshot returns a copy of the activity counters with the 5-min
// window trimmed to the current wall clock. Safe to call from any
// goroutine (locks internally).
func (a *sessionActivity) snapshot() (total int64, bytes5m int64, chunks5m int, idleSeconds float64) {
	if a.over != nil {
		defer func() { bytes5m, idleSeconds = a.over.activity(bytes5m, idleSeconds) }()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	cutoff := time.Now().Add(-5 * time.Minute)
	for len(a.recent) > 0 && a.recent[0].at.Before(cutoff) {
		a.recent = a.recent[1:]
	}
	chunks5m = len(a.recent)
	for _, c := range a.recent {
		bytes5m += int64(c.size)
	}
	total = a.total
	if a.last.IsZero() {
		idleSeconds = time.Since(a.created).Seconds()
	} else {
		idleSeconds = time.Since(a.last).Seconds()
	}
	return
}

// Grant is a channel that a person opened from one team to another, see project_wall.go.
type Grant struct {
	FromTeam string `json:"from_team"`
	ToTeam   string `json:"to_team"`
	Scope    string `json:"scope"` // "read" | "write" | "both"
}

// Runtime is the chepherd state authority.
type Runtime struct {
	mu      sync.Mutex
	rights  atomic.Pointer[rights.Book] // who may do what in a project, see whose_project.go
	rules   atomic.Pointer[rules.Book]  // what persons have set otherwise than it is shipped, see raci.go
	gone    map[string][]wasThere       // of the agents that are not there any more, by name, see project_wall.go
	counted atomic.Int64                // the agents that run, see Count

	// live process handles (not persisted)
	sessions map[string]*session.Session // by ID
	byName   map[string]string           // name → ID

	// restarting are the names of the agents that are being restarted, replaced
	// or handed off; see claim.
	restarting map[string]bool
	ending     map[string]bool // the places whose container or process is being stopped; see placeLocked

	kept  []func() Kept // what no agent may read, see no_agent_reads.go
	alone int           // so many use it now

	desired       map[string]*desired // by the ID of the Agent; see desired.go
	desiredRepo   persistence.DesiredAgentRepository
	unsaved       unsaved
	teamTexts     sync.Mutex     // held while the text of a team is replaced; whoever takes mu too takes it after this one
	comeBack      bool           // BringBack runs
	stopping      bool           // the daemon ends
	trials        trials         // how much of a skill a model needs, see skill_fit.go
	far           elsewhere      // agents on other computers
	spoken        spokenWith     // agents that Agenity talks with over ACP
	there         thereBook      // which accounts are signed in in the cluster, see signs_in_there.go
	starts        sync.WaitGroup // the ones under way, and what waits for the end of one; none is added once stopping is set
	wake          chan struct{}  // BringBack looks again
	pace          pace
	memory        func() memoryLeft // for tests; see memoryNow
	memoryLow     bool              // see lookAtMemory
	shepherdLoops map[string]func(*session.Session)

	// gitAccess looks up what an agent with SpawnSpec.GitAccess gets.
	gitAccess func(account string, noOther []GitProviderKind) []string

	claimed sync.Map // folder of a clone → the address that got it first, see RepositoryDir
	unfound sync.Map // folder of a clone → lookedUp, see builtInRepository

	foldersMu   sync.Mutex // guards the lists in folders.go and worked
	worked      []string   // see workFolders
	namedFolder string     // see AllowFolder

	hadMu  sync.Mutex         // guards had
	had    map[string][]hadBy // whose the files of the projects are, see whose_files.go
	intoMu sync.Mutex         // held while an agent begins in a clone

	// persistent metadata
	info   map[string]*SessionInfo // by ID
	grants []Grant

	// configuration
	stateDir         string           // ~/.local/state/chepherd, without any link
	today            *modelDay        // what the models cost today
	stateName        string           // the same as the person named it
	stateLinks       []string         // the links on the way from there, as they were at the start
	containerRuntime ContainerRuntime // podman | docker | bare
	spawner          AgentSpawner

	refused       map[string]time.Time // when the person was told that a source refuses its key, by its ID
	firstOpenCode sync.Mutex           // held while OpenCode makes its database in a shared home

	programs map[string]programStarter // by the place, see programs.go
	voice    voices
	ear      voiceFiles // see voice_files.go

	// mcpListenAddr is the host:port the chepherd MCP server is bound on.
	// Set via SetMCPListenAddr from cmd/run.go after the MCP server boots.
	// Used by writeMCPConfig (#595) to derive the .mcp.json URL when no
	// explicit override is set — replaces the hardcoded :9090 fallback.
	mcpListenAddr string

	// How agents in containers reach the tool server, see agent_network.go.
	inVM     string   // nameInVM
	toolsDir *os.File // the folder of the socket that is mounted into them
	toolsErr error

	// #270 — instanceUUID is the 8-char SHA256 fingerprint of the
	// absolute state-dir path. Two chepherd binaries with distinct
	// --state-dir flags get distinct UUIDs → distinct container-name
	// pools → cross-instance reap impossible. Computed once during
	// NewWithStore + propagated to containerRuntime via SetInstanceUUID.
	instanceUUID string

	// vault has the keys of the person, see SetVault. nil: there are none.
	vault VaultProvider

	claude   claudeAccounts  // see claude_accounts.go
	hooks    claudeHooks     // see last_words.go
	versions programVersions // see itself_programs.go

	itself      itself                             // see itself.go
	itselfWakes chan struct{}                      // KeepItself looks again
	itselfOff   string                             // the subscription that a person wants Agenity itself to leave
	shifts      shifts                             // see shifts.go
	saying      sync.Mutex                         // held over a line about who goes on, and over the change that makes it wrong; taken before mu
	books       books                              // see ledger.go
	pasts       pasts                              // see steps.go
	sendMissed  func(name string, since time.Time) // see OnStartedAgain

	coming map[string]int // by the ID of the agent: messages that somebody is bringing to it, see comes

	// How work goes on after a restart, see goes_on.go.
	workHooks  WorkHooks
	loaded     time.Time // when this Agenity read its agents
	lastEnd    string    // what is known of the end of the one before, for the person
	saidAlive  time.Time // when it said last that it runs, and how
	saidHow    string
	saidGoesOn []*desired // in whose name the person has read that the work goes on
	saidFolder []*desired // of whom the person has read that the folder is a new one
	// accountsEvery is how often the daemon looks whether Claude Code wrote a sign-in, and
	// loginLimit how long a window for one stays open. Tests shorten both.
	accountsEvery, loginLimit time.Duration

	ports sync.Map // the start of a container → the session; see hearPorts

	// shepherdHandoffTime is how long a shepherd that is to be replaced gets to
	// write its handoff. Tests shorten it.
	shepherdHandoffTime time.Duration
	// shepherdStartTime is how long a shepherd that takes messages gets for its
	// settings and tool servers, before its first message. otherStartTime is the
	// whole start of an agent that is no claude-code. Tests shorten both.
	shepherdStartTime, otherStartTime time.Duration

	// credentials are those of the running agents, by their hash; see credentials.go.
	credentials map[[sha256.Size]byte]*credential

	// agentRegistry is the first-class Agent entity store (#172). Every
	// successful Spawn mints / re-binds an Agent record here, keyed by
	// stable UUID. Session bookkeeping (attach / detach) flows through
	// the registry so resume + handoff (#173) have a durable identity to
	// reference.
	agentRegistry *agententity.Store

	// sessionToAgent maps live session ID → Agent UUID so DetachSession
	// can find the right record without a registry scan.
	sessionToAgent map[string]uuid.UUID

	// human-inbox sink
	humanInbox []HumanInboxEntry
	told       func(team string)          // see OnTold
	keepAnswer func(HumanInboxEntry) bool // see OnAnswer
	forYou     *foryou.List               // see for_you.go. Its lock comes after mu
	follows    afterAnswers               // see puts.go
	withs      presence                   // see here.go
	asks       *mutual.List               // see asks.go. Its lock comes after mu
	asksNews   chan struct{}
	own        *own.Own // see own.go, nil when nothing of a person is kept
	ownHooks   atomic.Pointer[OwnHooks]
	brought    atomic.Pointer[MovesIn] // see brought.go

	// What agents have made, see library.go.
	store       persistence.Store
	library     *artifacts.Library
	libraryNews atomic.Pointer[func()]
	netLine     chan struct{}           // two look at a time
	covers      Covers                  // see HoldMethod
	unproven    func(repo string) []int // see KeepProofs
	unsized     func(repo string) []int // see KeepSizes
	toReview    Reviews                 // see KeepReviews

	// for waking up subscribers when state changes (used by TUI ticker, etc.)
	cond *sync.Cond

	// spawnHooks are invoked after every successful Spawn with the new
	// session + its canonical name. The messagebus relay registers a
	// hook here so dynamically-spawned agents (via agenity.spawn MCP
	// tool) get their output watched for @target relay routing.
	spawnHooks []func(*session.Session, string)

	// activity counters by session ID. Populated by per-session sniffer
	// goroutines attached at Spawn time; read on every List/Get to fill
	// SessionInfo.{TotalBytes,Bytes5m,IdleSeconds}.
	activity map[string]*sessionActivity

	// repoURLCache memoizes serve-time RepoURL derivation (#1). Sessions
	// spawned before SessionInfo.RepoURL existed (or whose spawn didn't
	// carry a clone_url) have an empty RepoURL; List() derives the canonical
	// repo URL by reading `git -C <cwd> config remote.origin.url` from the
	// cloned repo on disk — the LOSSLESS source of truth (cwd-decoding is
	// irrecoverably ambiguous for dashed owner+repo names). Keyed by cwd so
	// repeated List() calls don't re-exec git. Guarded by repoURLCacheMu.
	repoURLCache   map[string]string
	repoURLCacheMu sync.Mutex

	// workspaceMu guards the settings of the clones (repo_address.go).
	workspaceMu sync.Mutex
	askedWho    sync.Map // the accounts that are asked for their name now (git_identity.go)
	fetched     sync.Map // when the news of a clone were fetched (git_fetch.go)

	// What StartBuiltInGit does in the background; gitServerMu guards both.
	gitServerMu    sync.Mutex
	gitServerEnd   context.CancelFunc
	gitServerEnded chan struct{}

	// v0.6 unified data model — Agent + Team + Membership as first-class objects.
	// Coexists with v0.5 SessionInfo during the transition; new MCP tools
	// (create_team / join_team / leave_team / list_teams) operate on these.
	teams       map[string]*Team       // by name
	memberships map[string]*Membership // by composite key "agent_name|team_name"

	// #404 P0.3 — team-event bus. emitTeamEvent pushes onto teamEvents;
	// teamEventLoop reads + fans out PTY notifications + scheduled
	// briefing regens. regenTimers debounces per-session regen at 1s
	// (cancel + reschedule on burst events). regenMu protects
	// regenTimers separately from r.mu so a long-running regen doesn't
	// block the rest of the runtime.
	teamEvents  chan teamEvent
	regenTimers map[string]*time.Timer
	regenMu     sync.Mutex
	regenWG     sync.WaitGroup // the briefings that are due or being written; Close waits for it
	// #684 — lifecycle for the team-event fan-out goroutine so tests
	// using a t.TempDir() state dir can stop it (and wait for in-flight
	// team-canon writes) before the dir is removed. eventsClosed +
	// teamEvents are guarded by r.mu; eventWG tracks the loop goroutine.
	eventWG      sync.WaitGroup
	eventsClosed bool

	// Per-axis review records (v0.6-C council pattern). Keyed by target
	// agent name; inner map keyed by axis (G|V|F|E|D|custom).
	axisReviews map[string]map[string]*AxisReview

	// Event log — runtime-wide chronological audit (v0.6-F).
	events *eventBuffer

	// shepherd is the worker-observation tier (#208 v0.9.2).
	// Nil-OK: when no shepherd is wired, RecordEvent + Observe paths
	// no-op the broadcast and the Runtime behaves as a v0.9.1-only
	// spawn-and-manage runtime. cmd/run.go in v0.9.2 mode calls
	// rt.WithShepherd(scrummaster.New(cfg)) to enable.
	shepherd scrummaster.ScrumMaster

	// peers is the registry of external A2A peers that have registered
	// themselves as team members via POST /api/v1/peers/register (#669).
	// Always non-nil after NewWithStore. External peers are NOT chepherd-
	// managed sessions (no container, no PTY) — they live in another
	// process / host and expose their own /jsonrpc endpoint to receive
	// A2A messages. teamMembersOf in internal/runtimehttp merges
	// peers.ListByTeam with rt.List() so @everyone fans out to both.
	peers *PeerRegistry

	// sessionsRepo is the SessionRepository handle (#208 v0.9.2).
	// Set by NewWithStore when a persistence.Store is provided; Spawn
	// writes an initial session record so shepherd.discoverSessions
	// (which queries store.Sessions().List) can see runtime-spawned
	// sessions. Pre-#216 the agent registry was wired through but the
	// session repo was not — the shepherd tick loop saw an empty list
	// forever even though sessions existed in the runtime's in-memory
	// map. Nil → file-on-disk fallback (v0.9.1 mode).
	sessionsRepo persistence.SessionRepository
}

// WithShepherd attaches a scrummaster.ScrumMaster to this Runtime so every
// RecordEvent broadcast is also delivered to the shepherd's Observe
// path. Idempotent: re-calling replaces the previously-attached
// ScrumMaster. Returns the Runtime for fluent chaining.
//
// Refs #208.
func (r *Runtime) WithShepherd(s scrummaster.ScrumMaster) *Runtime {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.shepherd = s
	return r
}

// RecordEvent appends an event to the runtime's audit log. Called by
// runtime internals on spawn/exit/scorecard/etc. and by agents via the
// agenity.record_event MCP tool.
//
// v0.9.2 (#208): when a shepherd is attached via WithShepherd, the
// event is also broadcast to scrummaster.Observe so band/judge/signals
// can react. The shepherd broadcast happens AFTER the local audit
// buffer push so any panic in shepherd code doesn't lose the audit
// trail.
func (r *Runtime) RecordEvent(e Event) {
	if r.events == nil {
		return
	}
	if name, _ := e.Meta["name"].(string); isSeat(name) {
		return
	}
	r.events.push(e)
	r.recordsEvent(e)
	// v0.9.2 (#208): broadcast to attached shepherd, if any. Nil-OK
	// pattern keeps RecordEvent safe when no shepherd is wired.
	if r.shepherd != nil {
		r.shepherd.Observe(context.Background(), e)
	}
}

// Events returns the most recent N events (or all if limit == 0).
func (r *Runtime) Events(limit int) []Event {
	if r.events == nil {
		return nil
	}
	return r.events.snapshot(limit)
}

// SubscribeEvents returns a channel that receives future events + an
// unsubscribe function. Used by SSE/WS endpoints.
func (r *Runtime) SubscribeEvents() (<-chan Event, func()) {
	if r.events == nil {
		ch := make(chan Event)
		close(ch)
		return ch, func() {}
	}
	return r.events.subscribe()
}

// AxisReview is one reviewer's score on one axis of one target worker.
// Multiple reviewers can write to the same target; shepherd composes
// the final scorecard by reading the union.
type AxisReview struct {
	Reviewer string    `json:"reviewer"`
	Axis     string    `json:"axis"`
	Score    float64   `json:"score"`
	Note     string    `json:"note,omitempty"`
	At       time.Time `json:"at"`
}

// VaultProvider is the interface the runtime needs from a token vault to
// materialize /run/secrets/ for agent containers. Implementation lives in
// internal/vault; broken out as an interface here to avoid an import cycle
// (vault may want to call back into runtime in the future).
type VaultProvider interface {
	ListByProvider(provider string) []VaultCredMeta
	// GetValue gives it only for where it is about to go, see internal/connectors/account.go.
	GetValue(id string, to connectors.To) (string, error)
	// IsOneOf says whether this is the value of one of that kind, without giving any away.
	IsOneOf(provider, value string) bool
	Delete(id string) error
}

// VaultCredMeta is the safe (value-less) view of one credential the vault
// exposes. Mirrors internal/vault.CredMeta to break the import cycle.
type VaultCredMeta struct {
	ID            string
	Provider      string
	ProviderLabel string
	Label         string
	EnvVar        string
}

// SetVault gives the runtime the vault with the keys of the person. Safe to call before or
// after Spawn. Pass nil to detach.
func (r *Runtime) SetVault(v VaultProvider) {
	r.vault = v
}

// SetMCPListenAddr records the host:port the chepherd MCP server is
// bound on. Called from cmd/run.go after StartHTTP succeeds. Used by
// writeMCPConfig (#595) to derive .mcp.json's MCP URL when no env
// override is set — replaces the hardcoded ":9090" fallback so any
// non-default --mcp-listen works correctly out-of-the-box.
func (r *Runtime) SetMCPListenAddr(addr string) {
	r.mcpListenAddr = addr
}

// deriveAgentMCPURL builds the .mcp.json `url` field for spawned
// agents when neither CHEPHERD_MCP_URL nor CHEPHERD_AGENT_MCP_URL is
// set explicitly. Detects topology + uses the actual MCP listen port
// instead of hardcoding ":9090" (#595).
//
// Detection:
//   - Agents without containers are child processes of the daemon, on a
//     machine, in a container or in a Kubernetes Pod, and agents beside the
//     daemon's own container share its network: use the address the daemon
//     listens on, or 127.0.0.1 when it listens on all of them.
//   - The containers run in a virtual machine: use their name for this machine.
//   - Otherwise 127.0.0.1 of the container, which WithToolsPort hands on.
//
// Port comes from r.mcpListenAddr (set via SetMCPListenAddr after
// MCP boot). Falls back to 9090 only when mcpListenAddr is unset
// (legacy / test-mode pre-SetMCPListenAddr).
func (r *Runtime) deriveAgentMCPURL() string {
	port := mcpPortFromListenAddr(r.mcpListenAddr)
	if r.sharedHome() || besideAgents() {
		host, _, _ := net.SplitHostPort(r.mcpListenAddr)
		if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
			host = "127.0.0.1"
		}
		return "ws://" + net.JoinHostPort(host, port) + "/mcp/ws"
	}
	return fmt.Sprintf("ws://%s:%s/mcp/ws", cmp.Or(r.inVM, "127.0.0.1"), port)
}

// mcpPortFromListenAddr extracts the port from a host:port string.
// Empty / invalid input falls back to "9090" (the legacy hardcode)
// so tests + pre-SetMCPListenAddr code paths still work.
// net.SplitHostPort handles IPv6 bracketed addresses ([::1]:9090) correctly.
func mcpPortFromListenAddr(addr string) string {
	if addr == "" {
		return "9090"
	}
	if _, port, err := net.SplitHostPort(addr); err == nil && port != "" {
		return port
	}
	return "9090"
}

// agentAuthEnv are the variables with the keys that the program of an agent takes. Claude
// Code takes none: its sign-in is in the folder of its account (claude_accounts.go). A token in
// CLAUDE_CODE_OAUTH_TOKEN would go before that one, and nobody could renew it (#227).
func (r *Runtime) agentAuthEnv(spec SpawnSpec) []string {
	program, _ := register.Current().Program(spec.AgentSlug)
	var out []string
	for _, k := range program.Keys {
		if key := r.keyFor(k.From, spec.ClaudeTokenID, spec.order(), connectors.InHand()); key != "" {
			out = append(out, k.Env+"="+key)
		}
	}
	return out
}

// signInFile is where the sign-in of a program comes from and which file it goes into.
// Claude Code has none: see claude_accounts.go.
type signInFile struct {
	program string
	register.SignIn
}

// StateDir returns the root state directory for this runtime
// (~/.local/state/chepherd-v0X). Used by HTTP server for workspace
// persistence paths.
func (r *Runtime) StateDir() string {
	return r.stateDir
}

// AgentRegistry exposes the first-class Agent store (#172) so the HTTP
// layer + #173 handoff can query / mutate it without poking the runtime's
// internals.
func (r *Runtime) AgentRegistry() *agententity.Store {
	return r.agentRegistry
}

// Peers exposes the external A2A peer registry (#669). Used by the
// runtimehttp package to register / heartbeat / deregister external
// peers and by team_transcript.go's teamMembersOf to merge external
// peers into the team's member list for fan-out.
//
// Always non-nil after NewWithStore. Returns a pointer so callers see
// live state without taking a snapshot.
func (r *Runtime) Peers() *PeerRegistry {
	return r.peers
}

// RegisteredPeers returns the @-handles of external peers registered
// against the given team (filtered + TTL-swept). Convenience wrapper
// used by teamMembersOf to merge external peers with chepherd-managed
// sessions in one call.
//
// Refs #669.
func (r *Runtime) RegisteredPeers(team string) []PeerInfo {
	if r.peers == nil {
		return nil
	}
	return r.peers.ListByTeam(team)
}

// TeamMembers returns the merged @-handle list of every agent on the
// given team — chepherd-managed sessions (AgentsIn, also the ones that
// do not run) PLUS externally-registered A2A peers
// (peers.ListByTeam(team)). Used as the single source of truth for
// @everyone fan-out so external peers are first-class team members
// (#669 DoD).
//
// Returns deduplicated names (in case an external peer accidentally
// shares a name with a managed session — managed-session wins to
// preserve PTY-delivery semantics).
func (r *Runtime) TeamMembers(team string) []string {
	seen := map[string]struct{}{}
	out := []string{}
	for _, a := range r.AgentsIn(team) {
		seen[a.Name] = struct{}{}
		out = append(out, a.Name)
	}
	for _, p := range r.RegisteredPeers(team) {
		if _, dup := seen[p.Name]; dup {
			continue
		}
		seen[p.Name] = struct{}{}
		out = append(out, p.Name)
	}
	return out
}

// AgentForSession returns the registered Agent that the given live
// session is currently attached to, or nil if the session predates
// the v0.9 registry (legacy v0.8 spawn without UUID).
func (r *Runtime) AgentForSession(sessionID string) (*agententity.Agent, error) {
	r.mu.Lock()
	id, ok := r.sessionToAgent[sessionID]
	r.mu.Unlock()
	if !ok {
		return nil, nil
	}
	return r.agentRegistry.Get(id)
}

// AddSpawnHook registers a callback invoked after every successful Spawn.
// Called synchronously in Spawn after persistence, before broadcast.
func (r *Runtime) AddSpawnHook(hook func(*session.Session, string)) {
	r.mu.Lock()
	r.spawnHooks = append(r.spawnHooks, hook)
	r.mu.Unlock()
}

// HumanInboxEntry is a routed @human message in the dashboard's "Messages → Human" view.
type HumanInboxEntry struct {
	ID   string    `json:"id"`
	From string    `json:"from"`
	Body string    `json:"body"`
	At   time.Time `json:"at"`
	Read bool      `json:"read"`
	Team string    `json:"team,omitempty"` // of the agent that wrote it, at that time
	By   string    `json:"-"`              // the lasting ID of that agent, "" when no agent wrote it
	// Person is for whom it is, when it is for one person alone. Everybody reads the others of a project.
	Person  string `json:"-"`
	Private string `json:"-"` // who else reads it, as in a2a.Message
	Kept    bool   `json:"-"` // it stands in the database, see OnAnswer
	About   string `json:"-"` // the name that an agent had then, when the program itself says something about it
}

// New constructs an empty Runtime rooted at stateDir.
func New(stateDir string) (*Runtime, error) {
	return NewWithStore(stateDir, nil)
}

// NewWithStore is the chepherd v0.9.2 constructor: when store is
// non-nil, the agent registry is opened via the Repository-backed
// wrapper from PR #209 (agent.NewStoreFromRepository) instead of the
// file-on-disk path. When store is nil, falls back to v0.9.1 file-on-
// disk for backward compat. cmd/run.go in v0.9.2 mode passes a
// sqlite-backed persistence.Store; v0.9.1 callers can keep using New.
//
// Refs #208.
func NewWithStore(stateDir string, store persistence.Store) (*Runtime, error) {
	name, real, err := StateFolder(stateDir)
	if err != nil {
		return nil, err
	}
	return NewIn(name, real, store)
}

// StateFolder makes the state folder that a person named. real is where it lies,
// without any link. A daemon asks once, at its start: a link may lie in a folder
// where an agent works, who can change it.
func StateFolder(named string) (name, real string, err error) {
	if name, err = filepath.Abs(named); err != nil {
		return "", "", err
	}
	if err = os.MkdirAll(name, 0o700); err != nil {
		return "", "", fmt.Errorf("runtime: create state dir %q: %w", named, err)
	}
	real, err = filepath.EvalSymlinks(name)
	return name, real, err
}

// LockState keeps the state folder for this daemon until unlock or its end, also
// when it is killed. Two on one folder would start every agent twice. The kernel
// holds the lock, so it also counts between containers that share the folder.
func LockState(dir string) (unlock func(), err error) {
	f, err := os.OpenFile(filepath.Join(dir, "daemon.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for err = syscall.EINTR; err == syscall.EINTR; {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	}
	if err == syscall.EWOULDBLOCK {
		_ = f.Close()
		return nil, fmt.Errorf("another Agenity works with the folder %s. Stop that one first, or name another folder with --state-dir", dir)
	} else if err != nil { // not every file system has locks
		fmt.Fprintf(os.Stderr, "warn: nothing keeps a second Agenity away from %s: %v\n", dir, err)
	}
	return func() { _ = f.Close() }, nil
}

// NewIn is NewWithStore for a state folder that StateFolder has found.
func NewIn(name, stateDir string, store persistence.Store) (*Runtime, error) {
	var links []string
	if _, err := goAlong(name, func(at, to string) string { links = append(links, at); return to }); err != nil {
		return nil, err
	}
	register.Added(ownModels(stateDir))
	if err := os.MkdirAll(filepath.Join(stateDir, "sessions"), 0o700); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(stateDir, "inbox"), 0o700); err != nil {
		return nil, err
	}
	// The clones in it are open (see CleanState), so it is closed itself.
	if err := os.MkdirAll(filepath.Join(stateDir, "workspaces"), 0o700); err != nil {
		return nil, err
	}
	cr := DetectRuntime()
	if p, ok := cr.(*PodmanRuntime); ok {
		p.stateDir = stateDir
	}
	// #270 — derive a stable 8-char UUID from the absolute state-dir
	// path so two chepherd binaries with distinct state-dirs spawn
	// distinct container-name pools. SHA256 of the resolved absolute
	// path; first 8 hex chars suffice (collision probability ~1e-19
	// across the realistic count of chepherd binaries on one host).
	// It is the path as the person named it, so containers keep their names.
	instUUID := instanceUUIDFromStateDir(name)
	cr.SetInstanceUUID(instUUID)
	if err := os.MkdirAll(filepath.Join(stateDir, "agents"), 0o700); err != nil {
		return nil, err
	}
	spawner, err := NewAgentSpawner(os.Getenv("CHEPHERD_SPAWNER"), cr)
	if err != nil {
		return nil, fmt.Errorf("spawner init: %w", err)
	}
	// #172 + #208: Agent registry is repository-backed when a
	// persistence.Store is provided; file-on-disk otherwise.
	var agentStore *agententity.Store
	if store != nil {
		agentStore = agententity.NewStoreFromRepository(store.Agents())
	} else {
		agentStore, err = agententity.NewStore(stateDir)
		if err != nil {
			return nil, fmt.Errorf("agent registry init: %w", err)
		}
	}
	r := &Runtime{
		sessions:         make(map[string]*session.Session),
		byName:           make(map[string]string),
		info:             make(map[string]*SessionInfo),
		stateDir:         stateDir,
		today:            newModelDay(stateDir),
		stateName:        name,
		stateLinks:       links,
		activity:         make(map[string]*sessionActivity),
		repoURLCache:     make(map[string]string),
		teams:            make(map[string]*Team),
		grants:           readChannels(stateDir),
		memberships:      make(map[string]*Membership),
		axisReviews:      make(map[string]map[string]*AxisReview),
		events:           newEventBuffer(1000),
		containerRuntime: cr,
		spawner:          spawner,
		agentRegistry:    agentStore,
		sessionToAgent:   make(map[string]uuid.UUID),
		credentials:      make(map[[sha256.Size]byte]*credential),
		instanceUUID:     instUUID,
		inVM:             nameInVM(cr),
		peers:            NewPeerRegistry(),
		accountsEvery:    30 * time.Second,
		loginLimit:       loginLimit,
		shifts:           shifts{rules: shiftRules(os.Getenv("CHEPHERD_SHIFT_RULES")), every: 10 * time.Second, quiet: 45 * time.Second, wake: make(chan struct{}, 1)},

		shepherdHandoffTime: 15 * time.Second,
		shepherdStartTime:   15 * time.Second,
		otherStartTime:      8 * time.Second,

		desired: make(map[string]*desired),
		forYou:  foryou.In(stateDir, nil),
		netLine: make(chan struct{}, 2),
		asks:    mutual.In(stateDir),
		wake:    make(chan struct{}, 1),

		asksNews:    make(chan struct{}, 1),
		itselfWakes: make(chan struct{}, 1),
		pace:        usualPace,
		trials:      trials{wait: 8 * time.Minute, look: 2 * time.Second},
	}
	// #216 closes the Spawn ↔ SessionRepository seam left open by
	// PR #211 (runtime migration) + PR #213 (daemon retire). With a
	// store wired, Spawn writes the initial session row so shepherd's
	// discoverSessions can see runtime-spawned sessions on every tick.
	if store != nil {
		r.store = store
		r.opensLibrary(stateDir)
		r.sessionsRepo = store.Sessions()
		r.desiredRepo = store.DesiredAgents()
		r.forYou = foryou.In(stateDir, store.Inbox())
	}
	r.forYou.Limits, r.asks.Limits = r.Limit, r.Limit
	r.cond = sync.NewCond(&r.mu)
	r.shifts.shiftBook, err = readShiftBook(stateDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-shifts] what is known of the subscriptions cannot be read, and begins anew: %v\n", err)
	}
	if podman, ok := cr.(*PodmanRuntime); ok {
		podman.tell = func(what string) { r.tell("", "agent-image", what) }
	}
	// #404 P0.3 — team-event bus + fan-out goroutine. After this
	// emitTeamEvent is safe to call; pre-this calls are no-ops (the
	// channel is nil, emitTeamEvent's nil-check drops the event).
	r.startTeamEventLoop()
	// Background orphan reaper — every 30s, delete sessionsRepo rows
	// whose id has no matching in-memory session. Catches the cases
	// Stop's explicit Delete misses: container crashes, daemon restart
	// where the agent died, raw `podman kill` from outside chepherd.
	// Boot-time CHEPHERD_CLEANUP_ORPHANS_ON_START handles the daemon-
	// restart case at startup; this catches everything that leaks at
	// runtime between restarts.
	if r.sessionsRepo != nil {
		go r.orphanReaperLoop()
	}
	r.takeBack()
	r.cleanOldState()
	r.loadVoice()
	return r, nil
}

// orphanReaperLoop runs forever (until process exit), scanning
// sessionsRepo for rows whose id is not in r.sessions and deleting
// them. Tick interval = 30s. Safe to run concurrent with Spawn/Stop
// because Spawn writes the in-memory map BEFORE the persistence row,
// so "in repo but not in memory" is always a real orphan.
func (r *Runtime) orphanReaperLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		r.reapOnce(context.Background())
		r.lookAtMemory()
	}
}

// reapOnce performs one pass of the orphan reaper. Extracted so tests
// can drive it deterministically without waiting on the ticker.
func (r *Runtime) reapOnce(ctx context.Context) int {
	if r.sessionsRepo == nil {
		return 0
	}
	ids, err := r.sessionsRepo.List(ctx)
	if err != nil {
		return 0
	}
	r.mu.Lock()
	live := make(map[string]struct{}, len(r.sessions))
	for id := range r.sessions {
		live[id] = struct{}{}
	}
	r.mu.Unlock()
	deleted := 0
	for _, id := range ids {
		if _, alive := live[id]; alive {
			continue
		}
		if err := r.sessionsRepo.Delete(ctx, id); err == nil {
			deleted++
		}
	}
	if deleted > 0 {
		fmt.Fprintf(os.Stderr, "[chepherd-reaper] swept %d orphan session row(s)\n", deleted)
	}
	return deleted
}

// SpawnSpec describes how to bring up a new session.
type SpawnSpec struct {
	Name         string         // canonical @-address; must be unique
	AgentSlug    string         // claude-code | qwen-code | aider | ...
	Team         string         // default "default"
	Role         Role           // default worker
	Cwd          string         // optional working dir
	Stays        bool           // whoever starts it wants it in this installation, see moves.go
	ByPerson     bool           // a person starts it; agents may then start others in Cwd too
	folder       folder         // set when it is not simply Cwd; see settleFolder
	madeFolder   string         // the folder that Agenity made for this start, see own_folder.go
	folderAgain  bool           // its folder was gone and is made again for this start
	folderSays   string         // what its briefing says of that, see folderChange
	Member       bool           // it is a member of Team, as Role, from its first start on
	MemberBrief  string         // then: its briefing there
	SystemPrompt string         // optional override for the agent's system prompt
	StatSheet    AgentStatSheet // optional override for the default per-role stat sheet

	// Skills are the IDs of what it gets from the library, see skills.go.
	Skills []string
	skills []skills.Skill
	asks   []string  // what the skills of its roles ask for, on every model
	trial  fit.Level // it does an exercise with this version of its skill, see skill_fit.go

	// Carries are the roles that it answers for, as IDs of the library. See carries.go.
	Carries []string
	roles   []roles.Role
	because *roleModel // it runs on what a person has chosen for one of them, see role_model.go

	environment string // what its briefing says about where it works, see environment.go

	// RepoURL is the lossless clone_url the operator selected in Stage 2
	// (#651). Carried straight onto SessionInfo.RepoURL so the dashboard
	// repo link is exact rather than decoded from the cwd-encoded path.
	// Empty when the spawn has no repo (bare cwd) — Spawn then falls back to
	// the git-context origin URL.
	RepoURL string

	// AgentArgs is appended to the agent CLI's default args. Useful for
	// passing --resume <uuid> or similar.
	AgentArgs []string

	// Env adds to the spawned process's environment. nil = inherit only. It is
	// never saved: an agent that comes back does not have it.
	Env []string

	// GitAccess gives the agent the tokens for git. They are looked up at every start and never saved.
	GitAccess bool
	// GitProvider is the account that somebody picked for it. In a project it is the account of the project
	// that counts, as it is at each start (tokenNow, accountNow).
	GitProvider string

	// RingBytes overrides ptyhost.Session default (1 MiB).
	RingBytes int

	// For is the ID of the person who ordered this work, "" for the first one. It runs on what is theirs, see
	// whose_work.go. For an agent that another one starts it is whoever ordered that one's work.
	For string

	words string // whose words it works by, when that is said: wordsOfAll or wordsOfOne, see whose_work.go

	// ClaudeTokenID picks the account: for Claude Code one of ClaudeAccounts, for the
	// others a key of the vault. "" takes the newest one that works.
	ClaudeTokenID string

	// ClaudeAccount is the account that the agent ran on (SessionInfo.ClaudeAccount).
	// It counts when none was picked, so that no start moves it to another account.
	ClaudeAccount string

	account    string  // the Claude account for this start, once it is chosen. See chooseAccount.
	plan       string  // the same for a plan of another maker, see choosePlan
	claudeHome string  // see Runtime.claudeHome
	place      string  // see placeLocked
	key        apiKey  // set once the variables of the agent are settled. See keepSignIn.
	use        useNote // where Claude Code of this start notes how full its subscription is
	tookOver   string  // the part of its briefing about the work that it goes on with, see shift_text.go
	brought    string  // the same about a project that ran before it came to Agenity, see OnBrought

	// Goal makes the agent a lead: it notes a plan for bigger work, and starts others only as that
	// allows. See plan.go.
	Goal      string
	asksFirst bool       // it waits for a yes before bigger work, see limits.AskFirst
	says      texts.Says // what it reads, see texts.go
	forAll    bool       // a person has changed the text for everybody

	does, merges, live string  // what the rules say about it, see whoDoesWhat
	named              float64 // the money that the person has named for the goal, see Named

	// Where is the place in which it runs, by its ID in the register. "" is this installation.
	Where     string
	noAccount bool // see farRun.NoAccount

	startedBy string    // the ID of the agent that asked for it, "" when a person did
	only      *[]string // who may read what that one has got, nil for everybody; see only.go
	further   []string  // the IDs of those above that one, the nearest first
	runsOn    string    // the choice of its model that counts for this start, see modelOf

	itself bool    // it is Agenity itself, see itself.go
	with   string  // then: whose conversation it is, see people.go
	seat   *seated // it is held as that one is, but it is a seat, see seat.go

	// Anyway starts it also where memory is missing, as far as NoMemory.Anyway allows that.
	Anyway bool
	// Lets: a person has read what it can read here, and starts it all the same. See no_agent_reads.go.
	Lets Lets

	desired  *desired // set when an agent is started again
	goesOn   bool     // then: with its conversation
	cameBack bool     // then: nobody asked for it
	asked    bool     // then: a person asked for this start, and not the daemon by itself

	// DisableGraphify opts this session out of the Graphify code-graph
	// plugin (#725). Default false → graphify builds on spawn (default-on);
	// the provisioning Plugins step sets this true when the operator opts out.
	DisableGraphify bool
}

// spawnPendingSentinel stands in byName for the ID of an agent that is still being
// started. There is no info for it; see agentLocked.
const spawnPendingSentinel = "__pending__"

// Spawn creates a new session, registers it, persists metadata, and starts
// the underlying PTY child process.
func (r *Runtime) Spawn(spec SpawnSpec) (*SessionInfo, *session.Session, error) {
	if err := CheckName(spec.Name); err != nil {
		return nil, nil, fmt.Errorf("runtime.Spawn: %w", err)
	}
	if spec.Team == "" {
		spec.Team = "default"
	}
	if err := CheckName(spec.Team); err != nil {
		return nil, nil, fmt.Errorf("runtime.Spawn: team: %w", err)
	}
	if !spec.itself && spec.desired == nil && (isItself(spec.Name) || spec.Team == Itself) {
		return nil, nil, fmt.Errorf("runtime.Spawn: %w", errItsName)
	}
	if isSeat(spec.Name) && spec.seat == nil {
		return nil, nil, fmt.Errorf("runtime.Spawn: names that begin with %q are for Agenity. Take another one", seatName)
	}
	if spec.Role == "" {
		spec.Role = RoleWorker
	}
	if err := CheckRole(string(spec.Role)); err != nil {
		return nil, nil, fmt.Errorf("runtime.Spawn: role: %w", err)
	}
	if spec.AgentSlug == "" {
		return nil, nil, errors.New("runtime.Spawn: AgentSlug required")
	}
	if set := register.Current(); spec.StatSheet.ModelTier != "" {
		program, _ := set.Program(spec.AgentSlug)
		spec.StatSheet.ModelTier = set.OwnName(program, spec.StatSheet.ModelTier)
	}
	if spec.desired == nil {
		spec.because = r.becauseOf(spec)
	}
	if spec.ByPerson && spec.desired == nil {
		spec.Skills = r.skillsThatFit(spec)
	}
	if spec.Goal != "" {
		spec.named = spec.StatSheet.TokenBudgetUSD
		spec.StatSheet.TokenBudgetUSD = cmp.Or(spec.named, r.sums(spec.Team).first)
	}
	if spec.Where == "here" {
		spec.Where = "" // one word for it from here on, also in what is saved
	}
	if spec.Where != "" {
		return r.spawnFar(spec)
	}
	err := r.settleFolder(&spec)
	if err == nil {
		err = r.comesInto(&spec)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("runtime.Spawn: %w: %w", ErrFolder, err)
	}
	registered := false
	if spec.madeFolder != "" {
		defer func() {
			if !registered {
				r.dropUnused(spec.madeFolder)
			}
		}()
	}
	var asks *NotTrusted
	if errors.As(r.trusts(spec.AgentSlug, spec.folder, spec.Cwd), &asks) {
		body := fmt.Sprintf("agent %q does not start: %v", spec.Name, asks)
		if spec.desired != nil {
			// It has worked there already, and nobody may be there to answer. What it finds
			// now came later.
			body = fmt.Sprintf("agent %q goes on in %s, and there is something new that no person has trusted: %s", spec.Name, asks.Folder, inWords(asks.settings))
		}
		if spec.desired != nil || !spec.ByPerson { // else the person reads the answer
			fmt.Fprintf(os.Stderr, "[chepherd-folders] %s\n", body)
			r.RecordEvent(Event{Kind: "settings_not_trusted", Actor: "runtime", Body: body, Meta: map[string]any{"name": spec.Name}})
		}
		if spec.desired == nil {
			return nil, nil, fmt.Errorf("runtime.Spawn: %w", asks)
		}
	}
	if err := r.canStart(); err != nil {
		return nil, nil, fmt.Errorf("runtime.Spawn: %w", err)
	}

	d, err := r.reserve(spec)
	if err != nil {
		return nil, nil, fmt.Errorf("runtime.Spawn: %w", err)
	}
	defer r.starts.Done()
	spec.place = d.place
	r.noteRepo(d, spec)
	id := newSessionID(spec.Name)
	defer func() {
		if !registered {
			r.giveBack(spec.Name, id, d, spec.desired == nil)
		}
	}()

	// Resolve the agent via agentcatalog
	agent, err := agentcatalog.Lookup(spec.AgentSlug)
	if err != nil {
		return nil, nil, fmt.Errorf("runtime.Spawn: %w %q: %w", errUnknownAgent, spec.AgentSlug, err)
	}

	// Its home is where it was at its first start, also after a rename.
	agentHomeDir, err := r.containerRuntime.AgentHomeDir(d.home, r.stateDir)
	if err != nil {
		return nil, nil, fmt.Errorf("runtime.Spawn: agent home dir: %w", err)
	}
	if err := r.chooseAccount(&spec); err != nil {
		if waitsForOwnSignIn(err) {
			r.waitsForSignIn(d, agentHomeDir, spec)
		}
		return nil, nil, fmt.Errorf("runtime.Spawn: agent secrets: %w", err)
	}
	had := spec.storedAccount()
	if err := r.choosePlan(&spec); err != nil {
		if waitsForOwnSignIn(err) {
			r.waitsForSignIn(d, agentHomeDir, spec)
		}
		return nil, nil, fmt.Errorf("runtime.Spawn: %w", err)
	}
	r.followTalks()
	var claudeEnv []string
	var claudeMounts []Mount
	if spec.account != "" {
		if claudeEnv, claudeMounts, err = r.settleClaude(d, &spec, agentHomeDir); err != nil {
			return nil, nil, fmt.Errorf("runtime.Spawn: the folder of its Claude account: %w", err)
		}
	} else if signerFor(spec.AgentSlug) == codexSigns {
		if claudeEnv, claudeMounts, err = r.settleCodex(d, &spec, agentHomeDir); err != nil {
			return nil, nil, fmt.Errorf("runtime.Spawn: the folder of its ChatGPT account: %w", err)
		}
	}
	tokenOf, noOther, short := r.tokenNow(spec)
	talk, err := r.conversation(d, cmp.Or(spec.claudeHome, agentHomeDir), spec.goesOn)
	if err == nil {
		err = r.willStart(d, talk)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("runtime.Spawn: %w", err)
	}
	if spec.account != "" {
		spec.use = r.useNoteOf(d, talk, agentHomeDir)
	}
	r.mu.Lock()
	gitAccess := r.gitAccess
	if spec.folderAgain {
		d.folderChanged(folderNew)
	}
	r.mu.Unlock()
	if spec.GitAccess && gitAccess != nil {
		gets := gitAccess(tokenOf, noOther)
		if short {
			gets = withoutGitHub(spec.Name, gets, nil)
		}
		spec.Env = append(slices.Clone(spec.Env), gets...)
	}

	program, _ := register.Current().Program(spec.AgentSlug)
	spec.runsOn = cmp.Or(r.modelOf(program, spec), r.firstModel(program, spec.order())) // once: the variables that it can come from go
	extraArgs := slices.Clone(talk.args)
	systemPrompt := spec.SystemPrompt
	about := r.asItIs(spec)
	if spec.itself {
		extraArgs = append(extraArgs, r.itselfFlags(spec)...)
	} else if register.IsClaude(spec.AgentSlug) && r.sharedHome() {
		// Its briefing goes on the command line, not into the person's own
		// ~/.claude/CLAUDE.md (shared_home.go).
		systemPrompt = strings.TrimSpace(sharedHomeBriefing(about, r.snapshotPeersForBriefing(about.Team, spec.Name)) + "\n" + systemPrompt)
	}
	if systemPrompt != "" {
		if program.PromptArg != "" { // the others have it in their briefing only
			extraArgs = append(extraArgs, program.PromptArg, systemPrompt)
		}
	}
	// A model that somebody chose for this agent; else the one of the installation, which is
	// a model of Claude and so only for a program that takes it as an argument.
	if model := cmp.Or(strings.TrimSpace(spec.StatSheet.ModelTier), strings.TrimSpace(os.Getenv("CHEPHERD_DEFAULT_MODEL"))); model != "" && program.Model.Arg != "" {
		if source, ok := sourceOf(program, model); ok && !program.Model.WithSource {
			model = source.model.ID
		}
		extraArgs = append(extraArgs, program.Model.Arg, model)
	}

	// Write per-session MCP config so the agent discovers chepherd's MCP
	// server. Writes a project-scoped .mcp.json next to the agent's cwd
	// AND a per-session env var pointing to it. Idempotent.
	mcpEnv, mcpCfgPath, err := r.writeMCPConfig(spec.Name, spec.place, spec.Cwd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime: warning: mcp config write failed for %s: %v\n", spec.Name, err)
	}
	if source, ok := sourceOf(program, spec.runsOn); ok || program.AnySource {
		spec.Env = r.withoutOtherKeys(source, spec.Env, !ok || r.gated(program, source, spec))
	}
	envWithMCP := append(append([]string(nil), spec.Env...), mcpEnv...)
	envWithMCP = append(envWithMCP, r.prepareWorkspace(spec.folder.real)...)
	r.prepareIdentity(spec.folder.real, agentHomeDir, spec.For)
	envWithMCP = append(envWithMCP, claudeEnv...)
	r.mu.Lock()
	d.runsOn = spec.runsOn
	r.mu.Unlock()
	keys, err := r.modelKeys(program, spec)
	if err != nil {
		return nil, nil, fmt.Errorf("runtime.Spawn: %w", err)
	}
	envWithMCP = append(envWithMCP, keys...)
	// Tag the child process with its agent name so the MCP bridge can
	// forward it as actor identity on every JSON-RPC call. Without this
	// the server can't tell which shepherd / worker made which call
	// (#89). Read by the bridge in BridgeStdioToHTTP via os.Getenv.
	envWithMCP = append(envWithMCP, "CHEPHERD_AGENT_NAME="+spec.Name, "CHEPHERD_TOKEN="+r.newCredential(id, d.id, spec.Name))
	if r.sharedHome() { // it can read there what was fetched for the checks
		envWithMCP = append(envWithMCP, "CHEPHERD_BROWSERS="+filepath.Join(r.stateDir, "browsers"))
	}

	// After the variables of the accounts: the choice for this agent counts.
	envWithMCP = append(envWithMCP, modelEnv(program, spec.StatSheet.ModelTier)...)
	if own := r.ownFile(program, spec.place, program.Settings); own != "" {
		envWithMCP = append(envWithMCP, program.SettingsEnv+"="+own)
	}

	// For Claude Code, pass the absolute mcp-config path explicitly.
	// Without --mcp-config, Claude only loads .mcp.json after the
	// operator approves it in the workspace-trust dialog — which our
	// auto-bootstrapped shepherd will never see.
	if register.IsClaude(spec.AgentSlug) && mcpCfgPath != "" {
		extraArgs = append(extraArgs, "--mcp-config", mcpCfgPath)
	}
	if register.IsClaude(spec.AgentSlug) {
		extraArgs = append(extraArgs, r.notesTalk(d, talk, agentHomeDir)...)
	}
	if register.IsClaude(spec.AgentSlug) && spec.goesOn {
		// It asks before it goes on with a conversation that is long and old. Nobody
		// but a person can answer that, and until then the agent does nothing and all
		// messages to it wait. A person who asked for a conversation (resume_uuid)
		// gets the question.
		envWithMCP = append(envWithMCP, "CLAUDE_CODE_RESUME_THRESHOLD_MINUTES=5000000")
	}
	if spec.itself {
		envWithMCP = append(envWithMCP, r.itselfEnv(spec)...)
	}

	set := envSliceToMap(envWithMCP)
	argv, env := r.resolve(agent, extraArgs, set)
	if spec.itself {
		argv = slices.DeleteFunc(argv, func(a string) bool { return a == mayAll || a == mayAllOfCodex })
	}
	env = r.inherited(env, set)
	if short {
		env = withoutGitHub(spec.Name, env, set)
	}
	if spec.itself {
		env = onlyOurs(env, set)
	}
	tokens := hasTokensOf(r.stateDir, env)
	r.mu.Lock()
	d.tokens = tokens
	r.mu.Unlock()
	if register.IsClaude(spec.AgentSlug) {
		var says string
		if env, spec.key, says = r.keepSignIn(env, set, r.sharedHome() && spec.claudeHome == agentHomeDir); says != "" {
			log.Printf("[chepherd-spawn-env] %s: %s", spec.Name, says)
		}
		if argv, err = r.holdSettings(spec, argv, env, agentHomeDir, filepath.Join(r.stateDir, "sessions", spec.place, "settings.json")); err != nil {
			return nil, nil, fmt.Errorf("runtime.Spawn: %w", err)
		}
	}

	// Resolve the per-agent secrets dir, then wrap argv in container.
	// The secrets dir is bind-mounted at /run/secrets inside the container
	// and the agent image's entrypoint copies what is in it into place.
	agentSecretsDir, err := r.materializeAgentSecrets(spec)
	if err == nil && spec.account != "" {
		err = r.noteForClaude(spec, agentSecretsDir, agentHomeDir)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("runtime.Spawn: agent secrets: %w", err)
	}
	// #395 P0 + #396 P0 — write the chepherd briefing (CLAUDE.md +
	// skills/) into the per-agent home dir BEFORE spawner.Spawn. The
	// container's bind-mount of agentHomeDir → /home/agent makes
	// these visible to claude-code on session start. Without this,
	// spawned agents are "vanilla" claude-code — they don't know
	// they're in a chepherd team, can't message peers, answer "who
	// are your siblings" with claude-code's local subagent catalog
	// (Explore, Plan, statusline-setup) instead of the actual peer
	// list. Best-effort: failures log + spawn continues.
	if r.sharedHome() {
		setAsideOldBriefing(agentHomeDir)
	}
	if !spec.itself {
		r.writeBriefing(about, agentHomeDir, r.snapshotPeersForBriefing(about.Team, spec.Name))
	}
	// #741 — for non-claude flavors, register chepherd's MCP server in
	// the CLI's NATIVE config under the agent home dir (gemini-cli /
	// qwen-code settings.json, opencode.json, copilot mcp-config.json).
	// claude-code's .mcp.json is written by writeMCPConfig above and is
	// untouched here. Done after agentHomeDir + the HTTP MCP URL are
	// resolved so the HTTP transport stanza points at the real endpoint.
	r.writeFlavorMCPConfig(spec, agentHomeDir)
	if spec.itself {
		if err := r.isHeld(spec, agentHomeDir); err != nil {
			return nil, nil, fmt.Errorf("runtime.Spawn: %w", err)
		}
	}
	// #172 — mint the Agent UUID BEFORE the spawner runs so its PVC
	// handle can be threaded into the container env. The container
	// runtime sees CHEPHERD_PVC_HANDLE and provisions /workspace from
	// a per-agent named volume. Record persistence happens here too;
	// SessionRef gets appended after we know the session ID below.
	ag := r.agentRecord(d, spec)
	env = append(env, "CHEPHERD_PVC_HANDLE="+cmp.Or(d.volume, ag.PVCHandle))
	fmt.Fprintf(os.Stderr, "[chepherd-spawn-pipeline] %s: spawner.Spawn ENTER (mode=%s argv=%v)\n", spec.Name, r.spawner.Mode(), forLog(argv))
	mounts, err := r.mounts(spec.place, spec.folder)
	if err != nil {
		return nil, nil, fmt.Errorf("runtime.Spawn: %w", err)
	}
	var over drive.Conversation
	if r.goesOver(d, spec, program) {
		var goes bool
		if over, goes, argv, err = r.overACP(d, spec, program, argv); err != nil {
			return nil, nil, fmt.Errorf("runtime.Spawn: %w", err)
		}
		if spec.goesOn {
			talk.goes, talk.note = goes, "It began anew: nothing of an earlier conversation was found."
		}
		if goes {
			talk.note = ""
		}
	}
	mounts, argv = r.withTools(append(r.withName(mounts), claudeMounts...), argv, id)
	artifact, err := r.spawner.Spawn(context.Background(), SpawnRequest{
		Name:         spec.place,
		AgentHomeDir: agentHomeDir,
		SecretsDir:   agentSecretsDir,
		Cwd:          spec.Cwd,
		Mounts:       mounts,
		Argv:         argv,
		Env:          env,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "[chepherd-spawn-pipeline] %s: spawner.Spawn FAILED: %v\n", spec.Name, err)
		return nil, nil, fmt.Errorf("runtime.Spawn: %w", err)
	}
	fmt.Fprintf(os.Stderr, "[chepherd-spawn-pipeline] %s: spawner.Spawn OK (LocalArgv=%v)\n", spec.Name, forLog(artifact.LocalArgv))
	spawnArgv, spawnEnv := artifact.LocalArgv, artifact.LocalEnv

	// Spawn the PTY child via ptyhost
	fmt.Fprintf(os.Stderr, "[chepherd-spawn-pipeline] %s: session.New ENTER (cmd=%v cwd=%s)\n", spec.Name, forLog(spawnArgv), spec.Cwd)
	dir, err := r.startIn(spec.Cwd)
	if err != nil {
		return nil, nil, fmt.Errorf("runtime.Spawn: its folder: %w", err)
	}
	made := r.beforeOpenCode(spec.AgentSlug, spawnEnv)
	start := session.Spec{
		Command:   spawnArgv,
		Env:       spawnEnv,
		Cwd:       dir,
		RingBytes: spec.RingBytes,
		After:     r.after(d.id),
	}
	var s *session.Session
	if over == "" {
		s, err = session.New(id, start)
	} else {
		var t session.Program
		if t, err = session.Start(&start); err == nil {
			s, err = r.talksWith(id, d, spec, program, over, spec.Cwd, t, nil)
		}
	}
	if err != nil {
		made(nil)
		fmt.Fprintf(os.Stderr, "[chepherd-spawn-pipeline] %s: session.New FAILED: %v\n", spec.Name, err)
		return nil, nil, fmt.Errorf("runtime.Spawn: ptyhost: %w", err)
	}
	fmt.Fprintf(os.Stderr, "[chepherd-spawn-pipeline] %s: session.New OK (id=%s pid=%d)\n", spec.Name, id, s.PID())
	// Whoever starts it: else it waits for ever where claude-code asks something.
	// Noted here and not in the goroutine: a message can come before that runs.
	if over == "" && (register.IsClaude(spec.AgentSlug) || program.Ready != "") {
		source, _ := sourceOf(program, r.modelOf(program, spec))
		words := readyWords(program, source)
		if spec.itself { // OpenCode shows there which of its agents hears
			words = strings.Replace(words, "Build ", "Itself ", 1)
		}
		answering.Store(s, &underWay{gateway: spec.key.use, words: words, asks: program.Asks})
		s.Starting(true)
		go AnswerFirstQuestions(s)
	}
	made(s)

	// Resolve the effective stat sheet — operator override falls back to
	// the per-role default when fields are zero-valued.
	statSheet := DefaultStatSheet(string(spec.Role))
	if spec.StatSheet.ContextBudget != 0 {
		statSheet.ContextBudget = spec.StatSheet.ContextBudget
	}
	if spec.StatSheet.ModelTier != "" {
		statSheet.ModelTier = spec.StatSheet.ModelTier
	}
	if spec.StatSheet.DisciplineWeight != 0 {
		statSheet.DisciplineWeight = spec.StatSheet.DisciplineWeight
	}
	if spec.StatSheet.VelocityExpect != "" {
		statSheet.VelocityExpect = spec.StatSheet.VelocityExpect
	}
	if spec.StatSheet.TokenBudgetUSD != 0 {
		statSheet.TokenBudgetUSD = spec.StatSheet.TokenBudgetUSD
	}
	if len(spec.StatSheet.ToolAllowlist) > 0 {
		statSheet.ToolAllowlist = spec.StatSheet.ToolAllowlist
	}

	note := talk.note
	if has := cmp.Or(spec.account, spec.plan); spec.desired != nil && had != "" && has != "" && has != had && !r.hasSubscription(had) {
		note = strings.TrimSpace(fmt.Sprintf("%s It runs on %s now, because %s is not here any more.", note, r.accountName(has), r.accountName(had)))
	}

	r.mu.Lock()
	note += " " + aboutFolder(d.folderIs(), spec.Cwd)
	r.mu.Unlock()
	note = strings.TrimSpace(strings.TrimSpace(note) + " " + r.closedFolder(spec.Cwd))

	info := &SessionInfo{
		ID:               id,
		Name:             spec.Name,
		AgentSlug:        spec.AgentSlug,
		Team:             spec.Team,
		Role:             spec.Role,
		Cwd:              spec.Cwd,
		folder:           spec.folder,
		GraphifyDisabled: spec.DisableGraphify,
		CreatedAt:        time.Now().UTC(),
		PID:              s.PID(),
		SystemPrompt:     spec.SystemPrompt,
		StatSheet:        statSheet,
		ContainerRuntime: r.containerRuntime.Name(),
		AgentHomeDir:     agentHomeDir,
		ClaudeTokenID:    pickToKeep(spec.AgentSlug, spec.ClaudeTokenID, spec.account),
		ClaudeAccount:    cmp.Or(spec.account, spec.plan),
		claudeHome:       spec.claudeHome,
		ClaudeUUID:       talk.id,
		CameBack:         spec.cameBack,
		Resumed:          talk.goes,
		Note:             note,
		container:        spec.place,
		goesOn:           spec.goesOn,
	}
	// Extract GitHub URL once at spawn — cheap (single git config read),
	// makes the right-pane "GitHub" link populate immediately. Branch is
	// refreshed in List() since it can change mid-session.
	info.GitHubURL, info.Branch = githubFromGitURL(r.GitRemote(spec.Cwd)), r.GitBranch(spec.Cwd)
	// Store the LOSSLESS repo URL from the spawn's clone_url (#651 Stage 2
	// selection) BEFORE it's lost to cwd-encoding. Normalize ssh→https +
	// strip .git/trailing-slash via normalizeRepoURL so the dashboard link
	// is canonical for ANY host (github, gitea, gitlab). When no clone_url
	// was passed, read the cloned repo's actual remote.origin.url from disk
	// (#1) — the lossless source of truth, never the ambiguous cwd encoding.
	if spec.RepoURL != "" {
		info.RepoURL = normalizeRepoURL(spec.RepoURL)
	} else {
		info.RepoURL = r.deriveRepoURL(spec.Cwd)
	}

	return r.started(d, spec, info, s, ag, spawnEnv, &registered)
}

// started is the end of every start: from here on the agent is one of the list.
func (r *Runtime) started(d *desired, spec SpawnSpec, info *SessionInfo, s *session.Session, ag *agententity.Agent, spawnEnv []string, registered *bool) (*SessionInfo, *session.Session, error) {
	id := info.ID
	act := &sessionActivity{created: time.Now(), over: r.overOf(id)}

	// #172 — link this session to the Agent record created above
	// (before spawner.Spawn so PVC handle could thread through env).
	if err := r.agentRegistry.AttachSession(ag.ID, id); err != nil {
		fmt.Fprintf(os.Stderr, "runtime: agent attach %s: %v\n", spec.Name, err)
	}
	info.AgentID, info.AgentCreatedAt = d.id, d.created
	info.PVCHandle = cmp.Or(d.volume, ag.PVCHandle)

	r.mu.Lock()
	if r.stopping {
		// Shutdown knows nothing of it yet, and waits for this start. It did not end
		// the daemon. What a first start changed giveBack takes back, in one step.
		if spec.desired != nil {
			d.attempts--
			_ = r.saveLocked(d)
		}
		r.mu.Unlock()
		if run := r.farOf(id); run != nil {
			_ = r.stopFar(run, s)
		} else {
			_ = r.stopContainer(spec.place, closeClient(s))
		}
		return nil, nil, fmt.Errorf("runtime.Spawn: %w", errStopping)
	}
	info.Icon, info.Paused = d.icon, d.paused
	spec.Team, spec.Role = d.spec.Team, d.spec.Role // they may have changed during the start
	info.Team, info.Role = spec.Team, spec.Role
	if spec.Role == RoleShepherd {
		info.Shepherding = []string{spec.Team}
	}
	r.startedLocked(d, info)
	r.sessions[id] = s
	r.byName[spec.Name] = id // replaces sentinel with real ID
	kept := copyOf(info)     // the caller gets info itself
	r.info[id] = kept
	if spec.itself && spec.seat == nil {
		r.itself.begins()
	}
	r.activity[id] = act
	r.sessionToAgent[id] = ag.ID
	is, _ := r.standingLocked(spec.Name)
	hooks := append([]func(*session.Session, string){}, r.spawnHooks...)
	r.mu.Unlock()
	*registered = true

	if _, own := r.ownFolder(spec.folder.real); spec.ByPerson && spec.folder.real != "" && !own {
		if err := r.addPersonsFolder(spec.folder.real); err != nil {
			fmt.Fprintf(os.Stderr, "[chepherd-folders] agents cannot start others in %s: %v\n", spec.folder.real, err)
		}
	}
	if spec.seat != nil {
		// it is asked, see Ask
	} else if spec.itself {
		go r.typeToItself()
	} else if err := r.persistInfo(info); err != nil {
		// Non-fatal: session is live, just won't survive restart.
		fmt.Fprintf(os.Stderr, "runtime: persist %s failed: %v\n", id, err)
	}
	if spec.itself {
		// no row of it stays
	} else if err := r.persistInitialSessionState(context.Background(), id, spec, info, info.AgentID); err != nil {
		// Non-fatal: session is live, just won't be discovered by shepherd
		// until the next Spawn happens to write through.
		fmt.Fprintf(os.Stderr, "runtime: session repo save %s: %v\n", id, err)
	}
	// Spawn a sniffer goroutine on the PTY output stream. It writes to
	// the activity tracker without ever touching r.mu so it can't deadlock
	// any caller of List/Get.
	go r.runActivitySniffer(s, act, id)
	// #592 — post-spawn container health check. After a 2s grace period
	// (time for OCI runtime to attempt container start), probe whether
	// the container actually entered "running" state. Kernel keyring
	// exhaustion (#592) causes podman run to record the container but
	// the OCI runtime silently fails to start it — the session looks
	// healthy from the spawn pipeline's perspective but the PTY is
	// forever silent.
	if spec.Where == "" {
		go func() {
			r.postSpawnContainerCheck(kept, spec.Name, 2*time.Second)
			r.fetchClone(kept, spec.Name, spec.folder.real, spawnEnv)
		}()
	}
	for _, h := range hooks {
		h(s, spec.Name)
	}
	// Event: agent spawned
	r.RecordEvent(Event{
		Kind: "spawn", Actor: "runtime",
		Body: fmt.Sprintf("agent %q spawned (%s, team=%s, role=%s)", spec.Name, spec.AgentSlug, is.Team, is.Role),
		Meta: map[string]any{"name": spec.Name, "agent_slug": spec.AgentSlug, "team": is.Team, "role": string(is.Role), "cwd": spec.Cwd},
	})
	// #404 P0.3 — emit a team-join event so every other peer in the
	// same team gets a [agenity team-event] PTY notification + a
	// debounced briefing regen (1s). Without this, alpha (spawned
	// first) never learns about beta (spawned later) — exactly the
	// peer-awareness gap operator filed #404 against.
	r.mu.Lock()
	for _, team := range is.Teams {
		r.emitTeamEvent(teamEvent{
			Kind:    TeamEventJoin,
			Agent:   spec.Name,
			Team:    team,
			NewRole: string(r.roleLocked(spec.Name, team, "")),
			At:      time.Now().UTC(),
		})
	}
	r.mu.Unlock()
	r.broadcast()
	return info, s, nil
}

// startIn is the folder in which the daemon starts the process of an agent.
// Without containers it is the agent's own. With them the process is the client
// of podman or docker, and --workdir takes the agent to its folder. The daemon
// may not go there when the folder is another user's. It only sees to it that
// there is such a folder.
func (r *Runtime) startIn(cwd string) (string, error) {
	if cwd == "" || r.sharedHome() {
		return cwd, nil
	}
	fi, err := os.Stat(cwd)
	if err == nil && !fi.IsDir() {
		return "", fmt.Errorf("%s is not a folder", cwd)
	}
	if err != nil && !errors.Is(err, os.ErrPermission) {
		return "", err
	}
	return "", nil
}

// runActivitySniffer subscribes to a session's PTY output stream and
// tallies bytes per chunk. Stops when the session closes — and uses
// that close signal to flip SessionInfo.Exited so the dashboard sees
// the agent exit immediately (Ctrl-C / clean exit / killed child).
func (r *Runtime) runActivitySniffer(s *session.Session, act *sessionActivity, id string) {
	defer r.markExited(id) // PTY EOF → flip Exited immediately, no GC delay
	sub, early, err := s.Subscribe(256)
	if err != nil {
		return // it has ended already
	}
	defer s.Unsubscribe(sub)
	printed := func(chunk []byte) {
		act.mu.Lock()
		defer act.mu.Unlock()
		act.total += int64(len(chunk))
		act.last = time.Now()
		act.recent = append(act.recent, recentChunk{at: act.last, size: len(chunk)})
		cutoff := time.Now().Add(-5 * time.Minute)
		for len(act.recent) > 0 && act.recent[0].at.Before(cutoff) {
			act.recent = act.recent[1:]
		}
	}
	if len(early) > 0 {
		printed(early)
	}
	for {
		select {
		case <-sub.Done:
			return
		case chunk, ok := <-sub.Ch:
			if !ok {
				return
			}
			printed(chunk)
		}
	}
}

// postSpawnContainerCheck waits grace, then probes whether the named
// agent container is actually running. Kernel keyring exhaustion (#592)
// causes the OCI runtime to silently fail to start the container while
// podman run itself exits 0 — the session is "spawned" but the PTY is
// forever silent. Loud stderr + HumanInbox on failure; no-op on BareExec.
// A busy machine can take longer than grace to start a container, so it asks again while
// podman's client is there and names no error, also when podman does not answer about the
// container. Nobody can tell then whether it will run. So after ten times the person hears
// that it takes long, not that it failed, and later how it went.
func (r *Runtime) postSpawnContainerCheck(info *SessionInfo, name string, grace time.Duration) {
	begin := time.Now()
	after := func() time.Duration { return time.Since(begin).Round(time.Second) }
	for n := 1; ; n++ {
		time.Sleep(grace)
		done, runs, err := r.checkContainer(info, name)
		switch {
		case n > 10 && runs:
			r.tell(name, "container-start-slow", fmt.Sprintf("agent %q: its container runs now, %s after the start.", name, after()))
		case n > 10 && done && err != nil:
			r.tell(name, "container-start-slow", fmt.Sprintf("agent %q has ended, %s after the start, and Agenity never saw its container run (%v).", name, after(), err))
		}
		if done {
			return
		}
		if n == 10 {
			state := fmt.Sprintf("its container does not run yet, %s after the start", after())
			if err != nil {
				state = fmt.Sprintf("Agenity cannot see yet whether its container runs, %s after the start (%v)", after(), err)
			}
			r.tell(name, "container-start-slow", fmt.Sprintf("agent %q: %s. On a busy machine, or with very many files, a start can take minutes. "+
				"Agenity goes on looking and says when it runs. If you do not want to wait, stop the agent.", name, state))
			grace *= 5
		}
	}
}

// checkContainer asks once and returns whether that is enough, whether the container runs,
// and why podman does not say it. It says nothing when somebody stopped the agent or the
// daemon ends meanwhile, and when one that came back has ended: then no container is right.
func (r *Runtime) checkContainer(info *SessionInfo, name string) (done, runs bool, err error) {
	r.mu.Lock()
	gone := func() bool { return info.stopped || r.stopping || r.eventsClosed }
	if gone() {
		r.mu.Unlock()
		return true, false, nil
	}
	r.eventWG.Add(1) // Close waits for it
	defer r.eventWG.Done()
	r.mu.Unlock()
	running, ociErr, err := r.containerRuntime.ProbeContainerRunning(cmp.Or(info.container, name))
	r.mu.Lock()
	over, ended := gone(), info.Exited
	r.mu.Unlock()
	if over || running && err == nil {
		return true, !over, nil
	}
	if !ended && ociErr == "" {
		return false, false, err
	}
	if err != nil {
		// inspect failure — either the container doesn't exist any more
		// or podman/docker is broken. Emit a warning but don't fire failure.
		fmt.Fprintf(os.Stderr, "[chepherd-probe] %s: inspect error: %v\n", name, err)
		return true, false, err
	}
	msg := fmt.Sprintf("[failure] agent %q container failed to start", name)
	if ociErr != "" {
		msg += ": " + ociErr
	}
	fmt.Fprintf(os.Stderr, "[chepherd-probe] %s\n", msg)
	r.saysOf(name, msg)
	r.RecordEvent(Event{
		Kind:  "container-start-failure",
		Actor: "runtime",
		Body:  msg,
		Meta:  map[string]any{"name": name, "oci_error": ociErr},
	})
	return true, false, nil
}

// endedByItself is why an agent is stopped that nobody stopped; the page shows it.
const endedByItself = "it ended by itself. Start it to go on."

// markExited flips the session's Exited flag + records its exit code.
// Called by the activity sniffer when the PTY EOFs. The session of a clean
// exit (code == 0) goes at once, and its agent stays in the list as stopped;
// failed exits stay visible so the operator can see what went wrong.
func (r *Runtime) markExited(id string) {
	r.mu.Lock()
	info, ok := r.info[id]
	if !ok {
		r.mu.Unlock()
		return
	}
	if info.Exited {
		// Idempotent — sniffer can fire multiple "Done" paths.
		r.mu.Unlock()
		return
	}
	info.Exited = true
	r.endCredentialLocked(id)
	if r.eventsClosed { // nothing is written after Close
		r.mu.Unlock()
		return
	}
	r.eventWG.Add(1) // Close waits for it
	defer r.eventWG.Done()
	d := r.desired[info.AgentID]
	sess := r.sessions[id]
	if sess != nil {
		info.ExitCode = sess.ExitCode()
		// #363 — capture trailing tail of agent output (8KB cap).
		const tailCap = 8 * 1024
		if snap := sess.RingSnapshot(); len(snap) > 0 {
			if len(snap) > tailCap {
				snap = snap[len(snap)-tailCap:]
			}
			info.LastOutput = string(snap)
		}
	}
	name := info.Name
	code := info.ExitCode
	lived := time.Since(info.CreatedAt)
	// Podman's client can end with code 0 although the container never ran. An agent
	// that came back or took over in a handoff, and heard nothing, did not finish its
	// work, and nobody else has its conversation.
	// Agenity itself always comes back: it is in no list where a person could start it.
	// One that has just moved is no such one: it goes back to where it was.
	again := d != nil && !r.stopping && !d.onTrial() && (d.spec.itself && d.spec.seat == nil || (info.CameBack && code != 0 || info.goesOn && sess != nil && !sess.Heard()) && lived < r.pace.steady)
	if info.lost == nil {
		info.lost = r.killedLocked(info, code)
	}
	// The start of one that has just moved was cut off by the end of the Agenity before this one. Nothing had begun
	// there, so that says nothing about its new place, and it is started there once more.
	info.onceMore = d != nil && d.onTrial() && !r.stopping && code != 0 && info.lost == nil && info.run != nil && info.run.cutOff && !info.run.Begun && !info.run.Asks && d.attempts < r.Limit("", limits.Starts)
	again = again || info.onceMore
	left := info.lost
	if left != nil && d != nil {
		again = left.back && !r.stopping
		left.cutsOffLocked(d)
	}
	never := "" // why a program elsewhere never came to be. Its terminal says it, which nobody may look at
	if left == nil && info.run != nil && !r.stopping {
		if why := info.run.terminal.Why(); why != "" {
			never = sentence(errors.New(why))
		}
	}
	info.stopped = info.stopped || again // else postSpawnContainerCheck tells of it once more
	// Whoever types /exit does not ask to delete the agent. One with arguments that are not
	// kept is different: it had a task of its own, and is done.
	stays := code == 0 && d != nil && !again && kept(d.spec.AgentSlug, d.spec.AgentArgs)
	goesBack := d.onTrial() // where it was, and says it in a sentence
	output, container, was := info.LastOutput, info.container, copyOf(info)
	agentID, hasAgent := r.sessionToAgent[id]
	r.mu.Unlock()

	// #172 — close out the SessionRef on the Agent record so resume
	// can see the previous attach as ended.
	if hasAgent {
		_ = r.agentRegistry.DetachSession(agentID, id)
	}
	// Event: agent exited
	r.RecordEvent(Event{
		Kind: "exit", Actor: "runtime",
		Body: fmt.Sprintf("agent %q exited (code %d)", name, code),
		Meta: map[string]any{"name": name, "exit_code": code},
	})
	// Inbox: only for failed exits (clean exits = routine, lives in events
	// only per v0.6-F refinement)
	switch {
	case isSeat(name): // whoever has asked it hears that
	case goesBack:
	case left != nil:
		r.saysOf(name, fmt.Sprintf("[failure] agent %q ended with its container. %s", name, left.why))
	case never != "":
		r.saysOf(name, fmt.Sprintf("[failure] agent %q did not begin. %s", name, never))
	case code != 0:
		r.saysOf(name, fmt.Sprintf("[failure] agent %q exited (code %d)", name, code))
	}

	if d != nil && !d.spec.itself {
		why := cmp.Or(never, r.howItEnded(was, sess, lived))
		if left != nil {
			why = left.why
		}
		r.mu.Lock()
		if r.desired[d.id] == d && !d.stopped && r.info[id] == info {
			d.endedLocked(why, was.CreatedAt)
			if code != 0 && !again {
				_ = r.saveLocked(d)
			}
		}
		r.mu.Unlock()
	}

	// The session of a clean exit (code 0) goes immediately, and the list
	// shows its agent as stopped.
	// Failed exits (non-zero) stay visible so the operator can see
	// what went wrong and inspect the final pane content. One that is started
	// again after an early end is shown with the reason meanwhile.
	if again && r.containerRuntime != nil && info.Where == "" {
		_ = r.containerRuntime.StopContainer(container) // docker keeps its name else
	}
	if code == 0 || again {
		r.mu.Lock()
		cur, ok := r.info[id]
		if ok && cur.Exited {
			delete(r.info, id)
			delete(r.sessions, id)
			delete(r.activity, id)
			delete(r.byName, cur.Name)
			if r.sessionsRepo != nil { // else the dashboard lists it until the reaper comes
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second) // everybody waits for the lock
				_ = r.sessionsRepo.Delete(ctx, id)
				cancel()
			}
			if again {
				said := lastLine(output)
				if refused(output, d.conversation) {
					d.conversation, d.start = "", "" // the next try begins a new one, whatever this one noted
					d.forgetsTalkLocked()
					if info.run != nil {
						info.run.refused = true
					}
					said = "claude-code cannot go on with its conversation; the next start begins a new one"
				}
				how := fmt.Errorf("it ended %s after its start with code %d", lived.Round(time.Second), code)
				if left != nil {
					how, said = errors.New(left.why), ""
				}
				r.notStartedLocked(d, how, said)
				if info.onceMore { // no try that came to nothing, for which it would go back
					d.state, d.tries, d.next = stateQueued, 0, time.Time{}
				}
			} else if stays && r.desired[d.id] == d && !r.stopping {
				d.stopped, d.state, d.lastError, d.output = true, stateStopped, endedByItself, "" // as StopAndKeep leaves it
			}
		}
		r.mu.Unlock()
	}
	if code == 0 && d != nil && !again {
		// It ended by itself, so the next daemon does not start it. But when the whole
		// service is told to stop, an agent can hear of it before the daemon does: so
		// this is saved a little later.
		time.AfterFunc(r.pace.grace, func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			if _, runs := r.byName[d.spec.Name]; runs || r.stopping || r.desired[d.id] != d {
				return
			}
			if d.state == stateStopped {
				_ = r.saveLocked(d)
			} else if d.state == stateRuns {
				_ = r.saveLocked(nil, d)
			}
		})
	}
	r.broadcast()
}

// Assign moves a running agent to a team and gives it its role there. Its membership in
// the team that was its own goes with it.
func (r *Runtime) Assign(name string, team string, role Role) error {
	if err := CheckName(team); err != nil {
		return fmt.Errorf("runtime.Assign: team: %w", err)
	}
	if err := CheckRole(string(role)); err != nil {
		return fmt.Errorf("runtime.Assign: role: %w", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	info, err := r.agentLocked(name)
	if err != nil {
		return fmt.Errorf("runtime.Assign: %w", err)
	}
	role = r.roleLocked(name, team, role)
	was, _ := r.standingLocked(name)
	member := func(team string, role Role, since time.Time) {
		m := &Membership{AgentName: name, TeamName: team, Role: MembershipRole(role), JoinedAt: since}
		r.memberships[m.key()] = m
		if r.teams[team] == nil {
			_ = r.changeLocked(changed{teams: []*Team{r.newTeamLocked(team, "", "")}})
		}
	}
	if was.Team != team {
		r.movesAwayLocked(name)
	}
	if d := r.desired[info.AgentID]; d != nil && d.spec.Team != team && d.spec.Team != was.Team && slices.Contains(was.Teams, d.spec.Team) && r.memberships[name+"|"+d.spec.Team] == nil {
		member(d.spec.Team, d.spec.Role, d.created) // it moves out of another team than the one of its start, and stays there
	}
	if in := r.membershipsLocked(name); len(in) > 0 && r.memberships[name+"|"+team] == nil {
		member(team, role, time.Now().UTC())
	}
	if was.Team != team {
		delete(r.memberships, name+"|"+was.Team)
	}
	info.Team = team
	if d := r.desired[info.AgentID]; d != nil {
		d.spec.Team, d.out = team, false
	}
	r.setRoleLocked(name, team, role)
	if was.Team != team {
		defer r.moved()
		now := time.Now().UTC()
		r.emitTeamEvent(teamEvent{Kind: TeamEventLeave, Agent: name, Team: was.Team, OldRole: string(was.Role), At: now})
		r.emitTeamEvent(teamEvent{Kind: TeamEventJoin, Agent: name, Team: team, NewRole: string(role), At: now})
	}
	if role == RoleShepherd && !slices.Contains(info.Shepherding, team) {
		info.Shepherding = append(info.Shepherding, team)
	}
	r.keepLocked(info)
	_ = r.persistInfoLocked(info)
	r.cond.Broadcast()
	return nil
}

// roleLocked is the role that somebody gives the agent called name in a team. Without
// one it keeps what it is there, and a new member is a worker. The caller holds mu.
func (r *Runtime) roleLocked(name, team string, given Role) Role {
	if m := r.memberships[name+"|"+team]; m != nil {
		given = cmp.Or(given, Role(m.Role))
	}
	if d := r.wantedLocked(name); d != nil && d.spec.Team == team {
		if is, _ := r.standingLocked(name); slices.Contains(is.Teams, team) { // and not moved since its start
			given = cmp.Or(given, d.spec.Role)
		}
	}
	return cmp.Or(given, RoleWorker)
}

// setRoleLocked gives the agent called name its role in a team. In its own team it has
// one: what it is as a session, as a member and at its next start. The caller holds mu
// and saves it.
func (r *Runtime) setRoleLocked(name, team string, role Role) {
	if m := r.memberships[name+"|"+team]; m != nil {
		m.Role = MembershipRole(role)
	}
	if d := r.wantedLocked(name); d != nil && d.spec.Team == team {
		d.spec.Role = role
	}
	if info := r.info[r.byName[name]]; info != nil && info.Team == team {
		info.Role = role
	}
}

// HumanInbox tells the person something that has no kind (docs/adr/0031): the last words of a turn, what
// Agenity says, and what a model sends that has forgotten to name one. It stands in the chat and calls nobody.
// What Agenity itself says there goes to the first person.
func (r *Runtime) HumanInbox(from, body string) {
	r.inbox(told{id: newMessage(time.Now()), from: from, body: body, heard: body})
}

// ChatOnly is HumanInbox for words that may ask nobody: they stand in the chat, whatever they end with.
func (r *Runtime) ChatOnly(from, body string) {
	r.inbox(told{id: newMessage(time.Now()), from: from, body: body, heard: body, quiet: true})
}

// saysOf is something that the program says about an agent, to whoever may see that one.
func (r *Runtime) saysOf(agent, body string) {
	r.inbox(told{id: newMessage(time.Now()), from: "runtime", about: agent, body: body, heard: body})
}

// ItselfTells is something that Agenity itself says to one person. Nobody else gets it.
func (r *Runtime) ItselfTells(person, body string) {
	r.inbox(told{id: newMessage(time.Now()), from: Itself, person: person, body: body, heard: body})
}

func (r *Runtime) itselfTells(person, body string) { r.ItselfTells(person, body) }

// told is a message to a person.
type told struct {
	id, from string
	person   string // for whom, when it is for one person alone: what Agenity itself says, and the kinds of foryou.OfOne
	kind     foryou.Kind
	body     string
	heard    string    // the same for Agenity itself, which tells them of it
	only     *[]string // who reads what Agenity itself says, see only.go
	daemon   bool      // the words are those of the daemon, and not of the agent in whose name they stand
	instead  bool      // so are these, and that agent has done nothing
	answers  bool      // it is an answer that the agent has said, and not sent with a tool
	of       string    // then the message that it answers, and also with an answer of Agenity itself
	with     string    // who wrote that
	quiet    bool      // it asks nobody
	about    string    // see HumanInboxEntry
}

func (r *Runtime) inbox(m told) {
	from, kind, body := m.from, m.kind, m.body
	r.mu.Lock()
	was := m.answers && slices.ContainsFunc(r.humanInbox, func(e HumanInboxEntry) bool { return e.ID == m.id })
	if r.mu.Unlock(); was { // what it said came again after a restart
		return
	}
	if kind != "" {
		body = "[" + string(kind) + "] " + body
	}
	r.mu.Lock()
	now := time.Now()
	is, _ := r.standingLocked(from)
	owed, of, with := false, "", ""
	if from == Itself {
		owed, of, with = m.of != "", m.of, m.with
	} else if d := r.desired[is.id]; d != nil && m.answers { // whose it is, and who still waits, is known already, see endsTurn
		with = m.with
		owed, of = true, m.of
		w := d.wish
		w.Told = now
		if r.wishLocked(d, w); isQuestion(body) {
			d.asked = now
		}
	} else if d != nil && kind != foryou.Progress && !m.instead { // that is not for the person
		if owed = d.wish.Owes; owed || kind == foryou.Answer {
			of, with = d.wish.Of, d.wish.With
		}
		if !strings.HasPrefix(body, "[shift] ") && !strings.HasPrefix(body, "[passed] ") { // Agenity itself says that in its name
			w := d.wish
			w.Owes, w.Told, w.Tool = false, now, now
			r.wishLocked(d, w)
		} else {
			owed, of = false, ""
		}
		if isQuestion(body) {
			d.asked = now
		}
	}
	if of != "" {
		r.forYou.Belongs(m.id, of)
	}
	only := m.only
	if d := r.desired[is.id]; d != nil && !m.daemon && !m.instead {
		only = both(only, d.only)
	}
	e := HumanInboxEntry{ID: m.id, From: from, Body: body, At: now, Read: false, Team: is.Team, By: is.id, Person: m.person, Private: onlyOf(only), About: m.about}
	if from == Itself { // also when a model that is paid by use answers, and no program of it has ever run
		e.By, e.Team = itselfID, ItselfTeam(m.person)
	}
	if keep := r.keepAnswer; keep != nil && e.By != "" {
		r.mu.Unlock() // it asks the runtime, and writes to the database
		e.Kept = keep(e)
		r.mu.Lock()
	}
	r.humanInbox = append(r.humanInbox, e)
	if len(r.humanInbox) > 500 {
		r.humanInbox = r.humanInbox[len(r.humanInbox)-500:]
	}
	r.cond.Broadcast()
	told := r.told
	var through []Heard
	if d := r.desired[is.id]; d != nil && passesKind(kind, owed) {
		for _, one := range d.through {
			if foryou.OfOne(kind) && one != m.person || !mayRead(only, one) {
				continue
			}
			h := Heard{From: from, Lead: is.Leads(), Team: is.Team, Told: true, Text: m.heard, At: r.PersonsClock(one), Person: one, only: only}
			if foryou.Asks(kind) { // what Agenity says about it is not a second one
				h.Of = m.id
			}
			through = append(through, h)
		}
	}
	r.mu.Unlock()
	if !m.quiet {
		r.lays(m, e, with, foryou.Happens{Kind: kind, Asks: isQuestion(m.body), Owed: owed}, of)
	}
	if told != nil {
		told(e.Team)
	}
	for _, h := range through {
		r.HearsItself(h)
	}
}

// List returns a snapshot of all session metadata, augmented with the
// activity counters from each session's sniffer.
// snapshotPeersForBriefing returns the current peer list (filtered to
// the given team, excluding self) used by materializeAgentBriefing
// to populate the per-agent CLAUDE.md at spawn time. Best-effort:
// peers spawned AFTER this snapshot won't appear in the static list;
// the agent is expected to use agenity.list for live data
// (called out in the CLAUDE.md text). #395.
func (r *Runtime) snapshotPeersForBriefing(team, selfName string) []PeerBrief {
	names := map[string]string{}
	for _, one := range r.roleLibrary() {
		names[one.ID] = one.Name
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	// Filter to same team when team set; otherwise include all peers.
	peers := r.agentsLocked()
	if team != "" {
		peers = r.agentsInLocked(team)
	}
	out := make([]PeerBrief, 0, len(peers))
	for _, a := range peers {
		if a.Name != selfName && !a.Off && !a.Stopped { // the others that do not run come back in a moment
			out = append(out, PeerBrief{Name: a.Name, Role: string(a.Role), AgentSlug: a.AgentSlug, Team: cmp.Or(team, a.Team), Roles: r.namesOfRoles(names, a)})
		}
	}
	return out
}

// UpsertSessionInfoForTest inserts or replaces a SessionInfo record
// in the live registry, bypassing the full Spawn path. Intended only
// for tests that need to assert behavior dependent on SessionInfo
// presence (e.g. the v0.9.4 §12.2 directory endpoint, #467) without
// paying the cost of provisioning a real container.
//
// The bare-Server tests in runtimehttp_test.go cannot reach r.info
// directly because it is package-private to runtime. This seam is
// the minimum surface needed to inject SessionInfo from external
// packages. Production code MUST NOT call it.
//
// Refs #467.
func (r *Runtime) UpsertSessionInfoForTest(info *SessionInfo) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.info == nil {
		r.info = map[string]*SessionInfo{}
	}
	if r.byName == nil {
		r.byName = map[string]string{}
	}
	r.info[info.ID] = info
	// Mirror name → ID so JoinTeam (which validates against byName) and
	// other byName-keyed lookups (Get, Pause, Stop) work in tests that
	// inject SessionInfo without going through Spawn. Idempotent.
	if info.Name != "" {
		r.byName[info.Name] = info.ID
	}
}

func (r *Runtime) List() []*SessionInfo {
	runs, _ := r.Agents()
	return runs
}

// Count is how many run, as in List. It waits for nobody: while somebody works with the state, it
// is the last number. The check of the cluster asks for it, and ends the daemon when no answer
// comes.
func (r *Runtime) Count() int {
	if r.mu.TryLock() {
		n := 0
		for _, info := range r.info {
			if !unseen(info) {
				n++
			}
		}
		r.counted.Store(int64(n))
		r.mu.Unlock()
	}
	return int(r.counted.Load())
}

// HoldForTest works with the state until release is called, so that everybody else waits.
func (r *Runtime) HoldForTest() (release func()) {
	r.mu.Lock()
	return r.mu.Unlock
}

// Agents are the ones that run, as in List, and the ones that should and do not, as
// in Waiting, at one moment: nobody who starts meanwhile is missing.
func (r *Runtime) Agents() (runs, waits []*SessionInfo) {
	r.followTalks()
	r.mu.Lock()
	waits = r.waitingLocked()
	type pair struct {
		info  *SessionInfo
		start string // the team of its start, whose saved wizard answers name it
		act   *sessionActivity
	}
	pairs := make([]pair, 0, len(r.info))
	for id, info := range r.info {
		if unseen(info) {
			continue // no list of agents has it
		}
		pairs = append(pairs, pair{info: r.shownLocked(info), start: info.Team, act: r.activity[id]})
	}
	r.mu.Unlock()
	out := make([]*SessionInfo, 0, len(pairs))
	for _, p := range pairs {
		c := *p.info
		if p.act != nil {
			c.TotalBytes, c.Bytes5m, c.Chunks5m, c.IdleSeconds = p.act.snapshot()
		}
		// Refresh branch on every read — cheap and changes mid-session.
		if c.Cwd != "" {
			c.Branch = r.GitBranch(c.Cwd)
		}
		// #1 — derive RepoURL at serve-time for sessions that lack it
		// (spawned before SessionInfo.RepoURL existed, or whose spawn
		// carried no clone_url). Reads the cloned repo's actual remote
		// from disk — the LOSSLESS source of truth (cwd-decoding is
		// irrecoverably ambiguous for dashed owner+repo names). Cached
		// by cwd so we don't re-exec git on every List().
		if c.RepoURL == "" && c.Cwd != "" {
			c.RepoURL = r.deriveRepoURL(c.Cwd)
		}
		// Refresh Claude extras (model + context tokens + sessionId UUID)
		// from the JSONL transcript. Cheap: tail-reads last ~200 lines.
		extras := r.claudeRuntimeExtras(&c)
		if h := r.stillHalted(&c, extras.halt); h != nil {
			c.Halt = h
		}
		if signerFor(c.AgentSlug) == codexSigns && !c.Exited {
			c.Halt = r.codexHalt(c.ClaudeAccount)
		}
		if p.act != nil && p.act.over != nil && !c.Exited {
			c.Halt = r.stillHalted(&c, p.act.over.halt.Load())
		}
		if extras.Model != "" {
			c.Model = extras.Model
		}
		c.ModelName, c.ProgramName = modelName(c.AgentSlug, cmp.Or(c.Model, c.StatSheet.ModelTier)), programName(c.AgentSlug)
		if extras.ContextSize != 0 {
			c.ContextSize = extras.ContextSize
		}
		if extras.ContextTokens != 0 {
			c.ContextTokens = extras.ContextTokens
		}
		if extras.ClaudeUUID != "" {
			c.ClaudeUUID = extras.ClaudeUUID
			// Persist into the team's apply.json so resurrect can pick
			// up where this session left off after a runtime restart.
			r.maybeUpdateTeamApply(p.start, c.Name, extras.ClaudeUUID)
		}
		out = append(out, &c)
	}
	return out, waits
}

// maybeUpdateTeamApply patches the saved team apply record with the
// latest observed claude_uuid for a member, "" when it handed its
// conversation over. Best-effort: silently
// no-ops if the apply.json doesn't exist (solo spawns, manual joins).
func (r *Runtime) maybeUpdateTeamApply(team, member, uuid string) {
	if team == "" || team == "default" || member == "" {
		return
	}
	p := filepath.Join(r.stateDir, "teams", team, "apply.json")
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var rec map[string]interface{}
	if err := json.Unmarshal(b, &rec); err != nil {
		return
	}
	members, _ := rec["members"].([]interface{})
	changed := false
	for i, m := range members {
		mm, ok := m.(map[string]interface{})
		if !ok {
			continue
		}
		if mm["name"] == member {
			if mm["claude_uuid"] != uuid {
				mm["claude_uuid"] = uuid
				members[i] = mm
				changed = true
			}
			break
		}
	}
	if !changed {
		return
	}
	rec["members"] = members
	rec["last_active"] = time.Now().UTC().Format(time.RFC3339)
	if nb, err := json.MarshalIndent(rec, "", "  "); err == nil {
		_ = os.WriteFile(p, nb, 0o600)
	}
}

// TeamWorstBand returns the most urgent TrustBand among all non-exited workers
// in the given team(s). If teams is empty, considers all workers in the runtime.
// Used by the shepherd tick loop to set its next interval.
func (r *Runtime) TeamWorstBand(teams []string) TrustBand {
	r.mu.Lock()
	defer r.mu.Unlock()
	teamSet := make(map[string]bool, len(teams))
	for _, t := range teams {
		teamSet[t] = true
	}
	worst := TrustBandTrusted
	urgency := map[TrustBand]int{
		TrustBandTrusted:   0,
		TrustBandStandard:  1,
		TrustBandConcerned: 2,
		TrustBandCrisis:    3,
	}
	for _, info := range r.info {
		if info.Role == RoleShepherd || info.Exited {
			continue
		}
		is, _ := r.standingLocked(info.Name)
		if len(teamSet) > 0 && !slices.ContainsFunc(is.Teams, func(team string) bool { return teamSet[team] }) {
			continue
		}
		band := info.TrustBand
		if band == "" {
			band = TrustBandStandard
		}
		if urgency[band] > urgency[worst] {
			worst = band
		}
	}
	return worst
}

// SetScorecard stores shepherd's latest assessment of a worker. Idempotent:
// each call overwrites the previous scorecard for that name.
// `caller` is the agent name that produced the scorecard (recorded as the
// event actor for audit attribution — see #89).
func (r *Runtime) SetScorecard(caller, name string, sc Scorecard) error {
	private, note := r.PrivateOf(caller), sc.Note
	if private != "" {
		sc.Note = "" // everybody reads that one
	}
	r.mu.Lock()
	info, err := r.agentLocked(name)
	if err != nil {
		r.mu.Unlock()
		return fmt.Errorf("runtime.SetScorecard: %w", err)
	}
	sc.At = time.Now().UTC()
	info.Scorecard = &sc
	info.TrustBand = BandFromScorecard(&sc)
	r.cond.Broadcast()
	r.mu.Unlock()
	if caller == "" {
		caller = "shepherd"
	}
	r.RecordEvent(Event{
		Kind: "scorecard", Actor: caller, Private: private,
		Body: fmt.Sprintf("scorecard for %q: G=%.1f V=%.1f F=%.1f E=%.1f D=%.1f", name, sc.Goal, sc.Velocity, sc.Focus, sc.EndState, sc.Discipline),
		Meta: map[string]any{"target": name, "G": sc.Goal, "V": sc.Velocity, "F": sc.Focus, "E": sc.EndState, "D": sc.Discipline, "note": note},
	})
	return nil
}

// AddNote appends a note to the scorecard of an agent and leaves the scores as they
// are. Without a scorecard it is only an event.
func (r *Runtime) AddNote(caller, name, body string) {
	private := r.PrivateOf(caller)
	r.mu.Lock()
	if info, err := r.agentLocked(name); err == nil && info.Scorecard != nil && private == "" { // everybody reads that one
		sc := *info.Scorecard // a new one: others read the old one without the lock
		sc.Note += "\n" + body
		info.Scorecard = &sc
	}
	r.mu.Unlock()
	r.RecordEvent(Event{
		Kind: "note", Actor: caller, Private: private,
		Body: name + ": " + body,
		Meta: map[string]any{"target": name, "body": body},
	})
}

// RecordVerdict appends to a session's intervention history. Only
// coach/intervene verdicts increment the count; silent/praise are
// surfaced for "last_verdict" but don't bump InterventionCount.
func (r *Runtime) RecordVerdict(caller, name, verdict, msg string) error {
	private := r.PrivateOf(caller)
	r.mu.Lock()
	info, err := r.agentLocked(name)
	if err != nil {
		r.mu.Unlock()
		return fmt.Errorf("runtime.RecordVerdict: %w", err)
	}
	info.LastVerdict = verdict
	info.LastVerdictAt = time.Now().UTC()
	if info.LastVerdictMsg = msg; private != "" {
		info.LastVerdictMsg = "" // everybody reads that one
	}
	if verdict == "coach" || verdict == "intervene" {
		info.InterventionCount++
	}
	r.cond.Broadcast()
	r.mu.Unlock()
	if caller == "" {
		caller = "shepherd"
	}
	r.RecordEvent(Event{
		Kind: "verdict", Actor: caller, Private: private,
		Body: fmt.Sprintf("verdict for %q: %s — %s", name, verdict, msg),
		Meta: map[string]any{"target": name, "verdict": verdict, "message": msg},
	})
	return nil
}

// Inbox returns the recent human-inbox entries.
func (r *Runtime) Inbox() []HumanInboxEntry {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]HumanInboxEntry, len(r.humanInbox))
	copy(out, r.humanInbox)
	return out
}

// Get returns the ptyhost.Session by name, or nil.
func (r *Runtime) Get(name string) (*session.Session, *SessionInfo) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id, ok := r.byName[name]
	if !ok || isSeat(name) {
		return nil, nil
	}
	return r.sessions[id], r.shownLocked(r.info[id])
}

// copyOf is info for use outside the lock: Rename, Pause and others change the
// original at any time.
func copyOf(info *SessionInfo) *SessionInfo {
	if info == nil {
		return nil
	}
	c := *info
	c.Shepherding = slices.Clone(info.Shepherding) // UpdateTeam writes into it
	return &c
}

// GetByContextID resolves a session against EITHER its byID index OR
// its byName index, in that order. Introduced to fix the A2A
// contextId-vs-name ambiguity surfaced by PR #216's e2e walk:
// /api/v1/sessions returns the full long-form session ID
// ("shepherd-1780057429428571338"); historical chepherd convention is
// the short @-name ("shepherd"). Both are legitimate identifiers and
// A2A's spec gloss for contextId is "stable conversation identifier" —
// callers can reasonably pass either.
//
// Lock-safe (same single-mutex contract as Get). Returns nil/nil when
// neither lookup matches. Used by A2ADeliverer; legacy single-shape
// callers can keep using Get.
//
// Refs #208.
func (r *Runtime) GetByContextID(contextID string) (*session.Session, *SessionInfo) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if info, ok := r.info[contextID]; ok && !isSeat(info.Name) {
		return r.sessions[contextID], r.shownLocked(info)
	}
	if id, ok := r.byName[contextID]; ok && !isSeat(contextID) {
		return r.sessions[id], r.shownLocked(r.info[id])
	}
	return nil, nil
}

// UpdateStatSheet replaces the operator-configurable stat sheet on a
// running agent. Zero-valued fields in the patch are interpreted as
// "leave alone" (per-field merge, not whole-sheet replace).
func (r *Runtime) UpdateStatSheet(name string, patch AgentStatSheet) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	info, err := r.agentLocked(name)
	if err != nil {
		return fmt.Errorf("runtime.UpdateStatSheet: %w", err)
	}
	info.StatSheet = info.StatSheet.with(patch)
	if d := r.desired[info.AgentID]; d != nil {
		if usd := patch.TokenBudgetUSD; d.plan != nil && usd > 0 && usd != d.spec.StatSheet.TokenBudgetUSD {
			p := *d.plan
			p.Named.USD, d.plan = usd, &p // the person has named it
		}
		d.spec.StatSheet = d.spec.StatSheet.with(patch)
		r.saveLocked(d)
	}
	_ = r.persistInfoLocked(info)
	return nil
}

// NoLimit in what patches a sheet takes its limit of money away. 0 there says nothing about it.
const NoLimit = -1

// with is the sheet with what patch sets.
func (cur AgentStatSheet) with(patch AgentStatSheet) AgentStatSheet {
	if patch.ContextBudget != 0 {
		cur.ContextBudget = patch.ContextBudget
	}
	if patch.ModelTier != "" {
		cur.ModelTier = patch.ModelTier
	}
	if patch.DisciplineWeight != 0 {
		cur.DisciplineWeight = patch.DisciplineWeight
	}
	if patch.VelocityExpect != "" {
		cur.VelocityExpect = patch.VelocityExpect
	}
	if patch.TokenBudgetUSD != 0 {
		cur.TokenBudgetUSD = max(patch.TokenBudgetUSD, 0)
	}
	if patch.ToolAllowlist != nil {
		cur.ToolAllowlist = patch.ToolAllowlist
	}
	return cur
}

// PokePrompt writes a refined working-instructions message to a running
// agent's PTY and records the new effective prompt on the SessionInfo.
// Equivalent to typing "Your updated working instructions from the
// operator: <body>" into the agent's REPL. Uses the same kitty-kbd-safe
// two-write pattern as the shepherd bootstrap.
func (r *Runtime) PokePrompt(by Doer, name, body string) error {
	r.mu.Lock()
	info, err := r.agentLocked(name)
	if err != nil {
		r.mu.Unlock()
		return fmt.Errorf("runtime.PokePrompt: %w", err)
	}
	sess := r.sessions[r.byName[name]]
	info.SystemPrompt = body
	r.keepLocked(info)
	_ = r.persistInfoLocked(info)
	r.mu.Unlock()
	if sess == nil {
		return fmt.Errorf("runtime.PokePrompt: session %q has no live PTY", name)
	}
	wrapped := "Your updated working instructions from the operator (please incorporate going forward): " + body
	r.typeTo(sess.ID, wrapped)
	r.did(by, "prompt_poke", fmt.Sprintf("operator updated prompt for %q (%d chars)", name, len(body)), map[string]any{"target": name})
	return nil
}

// Pause sets the .Paused bit on the named session. The relay watcher
// honors this on routed messages.
func (r *Runtime) Pause(name string, paused bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	info, err := r.agentLocked(name)
	if err != nil {
		return fmt.Errorf("runtime.Pause: %w", err)
	}
	info.Paused = paused
	r.keepLocked(info)
	_ = r.persistInfoLocked(info)
	r.cond.Broadcast()
	return nil
}

// SetIcon sets the operator-chosen identity icon for a session (#694).
// Empty icon clears the override (UI falls back to the role default).
// Persisted like Pause so it survives restarts and reaches every
// dashboard viewer on the next List().
func (r *Runtime) SetIcon(name, icon string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	info, err := r.agentLocked(name)
	if err != nil {
		return fmt.Errorf("runtime.SetIcon: %w", err)
	}
	info.Icon = icon
	r.keepLocked(info)
	_ = r.persistInfoLocked(info)
	r.cond.Broadcast()
	return nil
}

// ErrBusy is the error for an agent that has no session because it is being
// started, restarted or handed off. The same call works once that is done.
var ErrBusy = errors.New("try again when that is done")

// agentLocked is what is known of the agent called name. The caller holds mu. A
// name is reserved before its agent is there: whoever reads info by name asks
// here, because there is none until then.
func (r *Runtime) agentLocked(name string) (*SessionInfo, error) {
	id, reserved := r.byName[name]
	switch info := r.info[id]; {
	case info != nil:
		return info, nil
	case r.restarting[name]:
		return nil, r.busyLocked(name)
	case reserved:
		return nil, fmt.Errorf("%q is still being started; %w", name, ErrBusy)
	}
	if d := r.wantedLocked(name); d != nil && d.state == stateStarting {
		return nil, fmt.Errorf("%q is still being started; %w", name, ErrBusy)
	} else if d != nil && d.state == stateStopped {
		return nil, fmt.Errorf("%q is stopped. Start it first", name)
	} else if d != nil && d.state != stateRuns {
		return nil, fmt.Errorf("%q does not run (%s)", name, d.state)
	}
	return nil, fmt.Errorf("unknown session %q", name)
}

// Busy is ErrBusy with the reason while the agent has no session yet, else nil.
func (r *Runtime) Busy(name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, err := r.agentLocked(name); errors.Is(err, ErrBusy) {
		return err
	}
	return nil
}

// claim is for whoever stops agents to start one of them again. It returns what is
// known of each, and release, to be called at the end. Until then nobody else can
// claim them: two restarts at once stop each other's start, and leave two agents
// with one name or none.
func (r *Runtime) claim(names ...string) (agents []SessionInfo, release func(), err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, name := range names {
		if r.restarting[name] {
			return nil, nil, r.busyLocked(name)
		}
		info, err := r.agentLocked(name)
		if err != nil {
			return nil, nil, err
		}
		agents = append(agents, *info)
	}
	if r.restarting == nil {
		r.restarting = map[string]bool{}
	}
	for _, name := range names {
		r.restarting[name] = true
	}
	return agents, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		for _, name := range names {
			delete(r.restarting, name)
		}
	}, nil
}

// Stop removes the agent; StopAndKeep only ends its program.
//
// It closes the named session's PTY and removes it from the registry. While the
// agent is only being started there is nothing to stop yet: the error is ErrBusy.
//
// #258 — also calls containerRuntime.StopContainer so the sibling
// podman/docker container is actually terminated. Pre-#258 this
// function only closed the PTY; in practice `podman run --rm`'s
// cleanup didn't fire reliably when ptyhost dropped the FD (operator
// counted 19 zombie chepherd-agent-* containers on `podman ps -a`).
// StopContainer is best-effort — a container that's already gone is
// not an error.
//
// The agent is not wanted any more, and that is written first. One that waits to
// come back is stopped with it. The error is errStillRuns when its container could
// not be stopped, and the person is told. It is ErrNotSaved when the agent is
// stopped and the next daemon starts it again: it stays in the list, so that
// somebody can stop it once more.
func (r *Runtime) Stop(name string) error { return r.RemoveNow(itDoes, name, true) }

// StopFor is Stop because somebody asks for it. The error is NotKept, and the agent goes on, when something of an
// agent in a container of its own is in no commit.
func (r *Runtime) StopFor(by Doer, name string) error { return r.RemoveNow(by, name, false) }

// RemoveNow is StopFor. With anyway somebody has read what goes away with the agent.
func (r *Runtime) RemoveNow(by Doer, name string, anyway bool) error {
	r.hearsLast(name)
	r.mu.Lock()
	d := r.wantedLocked(name)
	was, _ := r.standingLocked(name)
	_, err := r.agentLocked(name)
	if !errors.Is(err, ErrBusy) && d != nil && !anyway {
		r.mu.Unlock()
		if err := r.mayGo(d); err != nil {
			return fmt.Errorf("runtime.Stop: %w", err)
		}
		r.mu.Lock()
		d = r.wantedLocked(name)
		_, err = r.agentLocked(name)
	}
	if errors.Is(err, ErrBusy) { // it may run a moment later, and would stay wanted
		r.mu.Unlock()
		return fmt.Errorf("runtime.Stop: %w", err)
	}
	waits := d != nil && d.state != stateRuns
	var notSaved error
	if d != nil && (err == nil || waits) {
		notSaved = r.saveLocked(nil, d)
	}
	r.mu.Unlock()
	if !waits {
		err = r.stop(name, "")
	} else {
		err = nil
	}
	if d != nil && notSaved == nil {
		r.dropsLuggage(d.moves.Kept)
		r.dropsTalk(d.moves.OpenCode)
	}
	if d != nil && err == nil && notSaved == nil {
		r.did(by, "agent_removed", fmt.Sprintf("agent %q was removed and does not come back", name), map[string]any{"name": name, "team": was.Team})
		r.isEnded(d, by, "has taken it away")
	}
	if notSaved != nil {
		notSaved = fmt.Errorf("it comes back at the next start, because %w. Remove it once more when Agenity can write again", notSaved)
		r.mu.Lock()
		if _, taken := r.byName[name]; !r.unsaved.agents[d.id] {
			notSaved = nil // the next change was saved meanwhile, and the stop with it
		} else if !taken {
			d.state, d.lastError, d.output = stateStopped, notSaved.Error(), ""
			r.desired[d.id] = d
			r.giveMembershipsLocked(d)
		}
		r.mu.Unlock()
		if notSaved != nil {
			err = errors.Join(fmt.Errorf("%q is stopped now, but %w", name, notSaved), err)
		}
	}
	if by != itDoes { // else another one can go on with what this one has asked
		r.NobodyAsks()
	}
	r.broadcast()
	return err
}

// errStillRuns is the error for an agent whose container could not be stopped.
var errStillRuns = errors.New("its container could not be stopped and may still run")

// tell says something to the person: in the inbox, and as an event for the
// dashboard, which shows no inbox. agent is about whom it is, "" when it is about the program.
func (r *Runtime) tell(agent, kind, msg string) {
	fmt.Fprintf(os.Stderr, "runtime: %s\n", msg)
	r.saysOf(agent, msg)
	e := Event{Kind: kind, Actor: "runtime", Body: msg}
	if agent != "" {
		e.Meta = map[string]any{"name": agent}
	}
	r.RecordEvent(e)
}

// stop ends the process of the agent, which stays wanted. With an ID it stops only
// that session of the agent: a restart must not bring back an agent that somebody
// else stopped or replaced since its claim.
func (r *Runtime) stop(name, only string) error {
	// #272 — log every Stop entry/exit so silent-Stop bugs are traceable.
	// Walker on #258 (round 2) found zero log lines for a Stop click;
	// either Runtime.Stop's name lookup returned "unknown session" + early-
	// returned (no log line at the StopContainer layer), or some other path
	// fired the container removal. Both cases are now diagnosable from
	// stderr.
	fmt.Fprintf(os.Stderr, "[chepherd-stop] %s: enter Runtime.Stop\n", name)
	r.hearsLast(name)
	r.mu.Lock()
	id := r.byName[name]
	info, err := r.agentLocked(name)
	if only != "" && id != only {
		err = fmt.Errorf("somebody else stopped, renamed or replaced %q", name)
	}
	if err != nil {
		r.mu.Unlock()
		fmt.Fprintf(os.Stderr, "[chepherd-stop] %s: %v (no container teardown attempted)\n", name, err)
		return fmt.Errorf("runtime.Stop: %w", err)
	}
	s := r.sessions[id]
	// #404 P0.3 — snapshot team + role BEFORE we delete info so we can
	// emit a leave event with the right fields after the mutex
	// unlock. The event must fire AFTER the registry mutation so peer
	// fan-out + briefing regen reflect post-leave state.
	left, _ := r.standingLocked(name)
	roles := map[string]string{}
	for _, team := range left.Teams {
		roles[team] = string(r.roleLocked(name, team, ""))
	}
	info.stopped = true
	place := cmp.Or(info.container, name)
	if r.ending == nil {
		r.ending = map[string]bool{}
	}
	r.ending[place] = true // a new agent there would be stopped below
	defer func() {
		r.mu.Lock()
		delete(r.ending, place)
		r.mu.Unlock()
	}()
	delete(r.sessions, id)
	delete(r.activity, id)
	delete(r.byName, name)
	delete(r.info, id)
	r.endCredentialLocked(id)
	// The dashboard lists a row without a session as an agent of its own, called by the
	// ID, so the row goes in the same step: closing the terminal below takes a while.
	if r.sessionsRepo != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second) // everybody waits for the lock
		if err := r.sessionsRepo.Delete(ctx, id); err != nil {
			fmt.Fprintf(os.Stderr, "[chepherd-stop] %s: sessionsRepo.Delete %s: %v\n", name, id, err)
		}
		cancel()
	}
	// Emit BEFORE unlock so the event ordering is deterministic with
	// respect to peers' subsequent rt.Get() calls — they'd see the
	// session already gone.
	for _, team := range left.Teams {
		r.emitTeamEvent(teamEvent{
			Kind:    TeamEventLeave,
			Agent:   name,
			Team:    team,
			OldRole: roles[team],
			At:      time.Now().UTC(),
		})
	}
	r.mu.Unlock()
	fmt.Fprintf(os.Stderr, "[chepherd-stop] %s: removed from registry (session id %s)\n", name, id)
	stayed, far := false, r.farOf(id)
	if s != nil && far == nil {
		stayed = closeClient(s)
		fmt.Fprintf(os.Stderr, "[chepherd-stop] %s: PTY closed\n", name)
	}
	_ = os.Remove(filepath.Join(r.stateDir, "sessions", id+".json"))
	// #258 — kill the sibling container explicitly. PTY close alone
	// doesn't reliably propagate to `podman run --rm`'s cleanup. Run
	// before broadcast so the next List() doesn't include a row whose
	// container is still up (small race avoided).
	var still error
	if far != nil {
		if err := r.stopFar(far, s); err != nil {
			still = fmt.Errorf("%q: %w", name, err)
		}
	} else if r.containerRuntime != nil {
		fmt.Fprintf(os.Stderr, "[chepherd-stop] %s: calling containerRuntime.StopContainer\n", name)
		if err := r.stopContainer(place, stayed); err != nil {
			still = fmt.Errorf("%q: %w: %v", name, errStillRuns, err)
			r.tell(name, "container-stop-failure", "[failure] "+still.Error())
		}
	} else {
		fmt.Fprintf(os.Stderr, "[chepherd-stop] %s: containerRuntime nil — no container teardown (BareExec mode)\n", name)
	}
	r.broadcast()
	fmt.Fprintf(os.Stderr, "[chepherd-stop] %s: exit Runtime.Stop ok\n", name)
	return still
}

// betweenAgents is from the end of an agent to the start of the one that takes its place. Only tests
// change it, see QuickForTests.
var betweenAgents = 500 * time.Millisecond

// closeClient ends the client of an agent's container. It says whether the client stayed
// as long as Close waits.
func closeClient(s *session.Session) (stayed bool) {
	began := time.Now()
	_ = s.Close()
	return time.Since(began) >= session.CloseWait
}

// stopContainer ends the container after closeClient. An agent has 5 seconds between
// SIGTERM and SIGKILL. The client of podman ends at once, so they begin here. That of docker
// hands the signal on, and most versions then stay: the agent has had the 5 seconds by now,
// and 5 more would only make everybody wait. 27.0 hands it on and ends, so they begin here.
func (r *Runtime) stopContainer(name string, stayed bool) error {
	if docker, ok := r.containerRuntime.(*DockerRuntime); ok && stayed {
		return docker.stopWithin(name, 1)
	}
	return r.containerRuntime.StopContainer(name)
}

// #273 — expectedAgentEntrypointSHA is set at build time via Makefile's
// -X ldflag to the SHA256 of scripts/agent-entrypoint.sh. At chepherd
// boot, VerifyAgentEntrypointSHA shells out to the chepherd-agent:latest
// image's /usr/local/bin/agent-entrypoint and compares — a mismatch
// means the operator's chepherd binary was rebuilt after a scripts/
// agent-entrypoint.sh change but the chepherd-agent image was NOT, so
// every new spawn uses the stale entrypoint and silently regresses to
// whichever bug the entrypoint change was meant to fix (e.g. #254's
// `! -e` skip-if-exists pinning yesterday's credentials).
//
// Empty when chepherd is built without the -X (e.g. plain `go build`).
// In that case the check is skipped — operator-friendly fallback for
// dev builds.
var expectedAgentEntrypointSHA = ""

// VerifyAgentEntrypointSHA computes the SHA256 of the chepherd-agent:latest
// image's /usr/local/bin/agent-entrypoint and compares it to the
// build-time baked expectedAgentEntrypointSHA. Loud stderr warning +
// rebuild instruction on mismatch. Best-effort: podman-call failures
// (image missing, podman unavailable in dev mode) are silent — we
// don't block boot on diagnostic infrastructure.
//
// Returns true when the SHAs match OR the check was intentionally
// skipped (empty expected, podman unavailable, BareExec). Returns
// false ONLY when a real drift was detected.
func VerifyAgentEntrypointSHA(containerRuntime ContainerRuntime) bool {
	if expectedAgentEntrypointSHA == "" {
		return true // build-skipped (dev `go build` without ldflags)
	}
	if containerRuntime == nil || containerRuntime.Name() == "bare" {
		return true // BareExec doesn't use the agent image
	}
	bin := "podman"
	if containerRuntime.Name() == "docker" {
		bin = "docker"
	}
	cmd := exec.Command(bin, "run", "--rm", "--entrypoint=/bin/sha256sum",
		"chepherd-agent:latest", "/usr/local/bin/agent-entrypoint")
	out, err := cmd.Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "[chepherd-image-check] skipped: %v (run `make agent-image` to build the agent image)\n", err)
		return true
	}
	fields := strings.Fields(string(out))
	if len(fields) < 1 {
		return true
	}
	actualSHA := fields[0]
	if actualSHA == expectedAgentEntrypointSHA {
		fmt.Fprintf(os.Stderr, "[chepherd-image-check] chepherd-agent:latest entrypoint SHA matches build (#273)\n")
		return true
	}
	fmt.Fprintf(os.Stderr, "\n[chepherd-image-check] ⚠ STALE chepherd-agent:latest IMAGE DETECTED (#273)\n")
	fmt.Fprintf(os.Stderr, "[chepherd-image-check]   expected agent-entrypoint SHA: %s (this chepherd binary)\n", expectedAgentEntrypointSHA)
	fmt.Fprintf(os.Stderr, "[chepherd-image-check]   actual   agent-entrypoint SHA: %s (in chepherd-agent:latest)\n", actualSHA)
	fmt.Fprintf(os.Stderr, "[chepherd-image-check]   every Spawn from this chepherd uses the STALE entrypoint\n")
	fmt.Fprintf(os.Stderr, "[chepherd-image-check]   → rebuild the agent image:  make agent-image  (or: podman build -f Dockerfile.agent -t chepherd-agent:latest .)\n")
	fmt.Fprintf(os.Stderr, "[chepherd-image-check]   until then agents run with what the old image brings, for example another version of claude-code, and may lose their own settings at each start.\n\n")
	return false
}

// instanceUUIDFromStateDir derives the chepherd instance UUID from the
// absolute state-dir path: SHA256 of the resolved absolute path, first
// 8 hex chars. Stable across reboots (same path → same UUID), unique
// across distinct paths. Used by #270 to namespace container names so
// two chepherd binaries on the same host can't cross-kill each other's
// agents. If filepath.Abs fails (genuinely unusual — symlink loop on
// /tmp etc.), falls back to the raw input string so the function never
// returns empty (an empty UUID would silently re-introduce the pre-#270
// unscoped behaviour).
func instanceUUIDFromStateDir(stateDir string) string {
	abs, err := filepath.Abs(stateDir)
	if err != nil {
		abs = stateDir
	}
	sum := sha256.Sum256([]byte(abs))
	return hex.EncodeToString(sum[:])[:8]
}

// InstanceUUID exposes this chepherd's 8-char instance fingerprint
// for cmd/run.go's boot-banner + #270's verification logging.
func (r *Runtime) InstanceUUID() string { return r.instanceUUID }

// ContainerRuntime exposes the active ContainerRuntime so cmd/run.go's
// startup checks (#273 image-drift verification) can interrogate the
// running image without poking r.containerRuntime directly.
func (r *Runtime) ContainerRuntime() ContainerRuntime { return r.containerRuntime }

// ReapOrphanContainers garbage-collects sibling agent containers that
// aren't tracked by the live runtime — they survived a chepherd crash
// or were spawned by a prior chepherd run. Called once at chepherd
// startup from cmd/run.go. Best-effort: a podman-list failure logs +
// returns nil so chepherd boot doesn't block on container-runtime
// flakiness.
//
// #258 — bundled with the Runtime.Stop fix to clean up the 19 zombies
// the operator already has. New chepherd boot enumerates all
// chepherd-agent-* containers via `podman ps -a` then removes any
// whose agent name isn't in the live registry.
//
// #270 — the listing is now instance-scoped: ListAgentContainers's
// filter only matches `chepherd-agent-<this-instance-uuid>-*`. A
// second chepherd binary on the same host has a different UUID, so
// its agents are invisible here + safe from reap. Pre-#270 containers
// (no UUID infix) are also invisible to the new filter and age out
// naturally via operator-side cleanup.
//
// What is left of sign-ins to Claude goes too, after their containers.
func (r *Runtime) ReapOrphanContainers() int {
	defer r.removeOldSignIns()
	if r.containerRuntime == nil {
		return 0
	}
	all, err := r.containerRuntime.ListAgentContainers()
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime.ReapOrphanContainers: list: %v\n", err)
		return 0
	}
	prefix := containerNamePrefix(r.instanceUUID)
	live := map[string]struct{}{}
	r.mu.Lock()
	for name, id := range r.byName {
		container := name
		if d := r.wantedLocked(name); d != nil {
			container = cmp.Or(d.place, name)
		}
		if info := r.info[id]; info != nil {
			container = cmp.Or(info.container, container)
		}
		live[prefix+container] = struct{}{}
	}
	r.mu.Unlock()
	reaped := 0
	for _, full := range all {
		if _, ok := live[full]; ok {
			continue
		}
		// Strip the prefix so StopContainer can re-add it. Defensive:
		// skip any list entry that doesn't actually carry our prefix
		// (would happen only if ListAgentContainers's --filter ever
		// loosened — belt-and-braces).
		if len(full) <= len(prefix) || full[:len(prefix)] != prefix {
			continue
		}
		name := full[len(prefix):]
		if err := r.containerRuntime.StopContainer(name); err != nil {
			fmt.Fprintf(os.Stderr, "runtime.ReapOrphanContainers: stop %s: %v\n", full, err)
			continue
		}
		reaped++
	}
	if reaped > 0 {
		// #272 — `[chepherd-stop]` prefix so the reaper's mass-removals
		// show up under the same grep token as Stop-click teardowns.
		// Walker's earlier observation of "9 agents Stop+Remove'd between
		// 21:15:07-21:15:24 with ZERO log lines" was specifically about
		// the reaper-vs-Stop-click ambiguity — now it's traceable to the
		// boot-time reap pass via this log line + the per-container
		// `[chepherd-stop] <name>: PodmanRuntime.StopContainer enter`
		// trail above.
		fmt.Fprintf(os.Stderr, "[chepherd-stop] reaper-pass: removed %d orphan agent container(s) for instance %s (#258 #270 #272)\n", reaped, r.instanceUUID)
	}
	return reaped
}

// claudeRuntimeExtras reads the most recent Claude JSONL written under
// ~/.claude/projects/<encoded-cwd>/*.jsonl for this session's cwd, and
// extracts model + last-usage context tokens + sessionId. Cheap: only
// the last ~80 lines of a single file are parsed. Returns zero values
// for non-claude agents or sessions whose JSONL doesn't exist yet.
//
// Why we read JSONL rather than ask Claude over IPC: Claude Code doesn't
// expose a control socket, but it does persist its full transcript with
// per-message usage blocks. Reading is harmless + reflects reality.
type claudeExtras struct {
	Model         string
	ContextTokens int
	ContextSize   int
	ClaudeUUID    string
	halt          *Halt // why its last request was refused; see stillHalted
}

// talksIn is the folder whose .claude has the conversations of a claude-code.
func (info *SessionInfo) talksIn() string { return cmp.Or(info.claudeHome, info.AgentHomeDir) }

// talkOf is the file with the conversation of a claude-code, "" when there is none.
func (r *Runtime) talkOf(info *SessionInfo) string {
	var bestPath string
	var bestMod time.Time
	for _, dir := range talkDirs(info.talksIn(), info.Cwd, info.folder) {
		if info.ClaudeUUID != "" {
			if path := filepath.Join(dir, info.ClaudeUUID+".jsonl"); r.isFile(path) == nil {
				return path
			}
			continue
		}
		// A person chose the conversation in a way that does not tell us which.
		// Take the most recent one modified since the start.
		files, _ := r.ReadDir(dir)
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".jsonl") || f.ModTime().Before(info.CreatedAt) {
				continue
			}
			if f.ModTime().After(bestMod) {
				bestMod = f.ModTime()
				bestPath = filepath.Join(dir, f.Name())
			}
		}
	}
	return bestPath
}

func (r *Runtime) claudeRuntimeExtras(info *SessionInfo) claudeExtras {
	if !register.IsClaude(info.AgentSlug) || info.Where != "" { // its conversation is on another computer
		return claudeExtras{}
	}
	bestPath := r.talkOf(info)
	if bestPath == "" {
		return claudeExtras{}
	}
	uuid := strings.TrimSuffix(filepath.Base(bestPath), ".jsonl")
	// Tail-read the file: only need the last assistant usage block.
	data, err := r.readEnd(bestPath, mostOfAFile)
	if err != nil {
		return claudeExtras{ClaudeUUID: uuid}
	}
	// Walk lines back-to-front looking for the last record with message.model + usage
	lines := strings.Split(string(data), "\n")
	var model string
	var ctxTokens int
	for i := len(lines) - 1; i >= 0 && i >= len(lines)-200; i-- {
		ln := strings.TrimSpace(lines[i])
		if ln == "" {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(ln), &rec); err != nil {
			continue
		}
		msg, _ := rec["message"].(map[string]any)
		if msg == nil {
			continue
		}
		if m, ok := msg["model"].(string); ok && m != "" && m != "<synthetic>" {
			if model == "" {
				model = m
			}
		}
		usage, _ := msg["usage"].(map[string]any)
		if usage != nil && ctxTokens == 0 {
			ctxTokens = sumIntField(usage, "input_tokens") +
				sumIntField(usage, "cache_creation_input_tokens") +
				sumIntField(usage, "cache_read_input_tokens")
		}
		if model != "" && ctxTokens > 0 {
			break
		}
	}
	ctxSize := contextSizeFor(model)
	// If observed usage exceeds the default 200k cap, the session is
	// running the 1M extended-context beta. Upgrade the size so the
	// UI's "used %" stays meaningful (otherwise it would render > 100%).
	if ctxTokens > 200_000 && ctxSize <= 200_000 {
		ctxSize = 1_000_000
		// Tag the model so the UI's modelLabel() shows [1m] suffix.
		if model != "" && !strings.Contains(model, "[1m]") {
			model = model + "[1m]"
		}
	}
	return claudeExtras{
		Model:         model,
		ContextTokens: ctxTokens,
		ContextSize:   ctxSize,
		ClaudeUUID:    uuid,
		halt:          lastHalt(info, lines),
	}
}

func sumIntField(m map[string]any, k string) int {
	v, ok := m[k]
	if !ok {
		return 0
	}
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	}
	return 0
}

func contextSizeFor(model string) int {
	// Conservative defaults — Anthropic doesn't publish a single source
	// of truth machine-readable. Override the 1M variant by checking
	// for an explicit [1m] tag (our convention).
	m := strings.ToLower(model)
	if strings.Contains(m, "[1m]") {
		return 1_000_000
	}
	if strings.Contains(m, "opus-4") {
		return 200_000
	}
	if strings.Contains(m, "sonnet") {
		return 200_000
	}
	if strings.Contains(m, "haiku") {
		return 200_000
	}
	if strings.Contains(m, "claude-3") {
		return 200_000
	}
	return 0
}

// Rename changes the @-address of a live session. Cascades through
// byName index, memberships, and any in-flight scorecards / verdicts.
// The underlying PTY process is unaffected.
func (r *Runtime) Rename(by Doer, oldName, newName string) error {
	if oldName == "" || newName == "" {
		return fmt.Errorf("runtime.Rename: oldName and newName required")
	}
	if oldName == newName {
		return nil
	}
	if err := CheckNewName(newName); err != nil {
		return fmt.Errorf("runtime.Rename: %w", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	info, err := r.agentLocked(oldName)
	if err != nil {
		return fmt.Errorf("runtime.Rename: %w", err)
	}
	if r.restarting[oldName] { // that works with the old name until it is done
		return fmt.Errorf("runtime.Rename: %w", r.busyLocked(oldName))
	}
	if _, taken := r.byName[newName]; taken || r.wantedLocked(newName) != nil {
		return fmt.Errorf("runtime.Rename: the name %q is taken. Choose another one", newName)
	}
	if d := r.wantedLocked(oldName); d != nil {
		_ = os.Remove(r.whose(d.place)) // nobody gets its home by the old name
	}
	r.isGoneLocked(oldName)
	if d := r.wantedLocked(oldName); d != nil {
		d.named = time.Now().UTC()
	}
	info.Name = newName
	r.byName[newName] = r.byName[oldName]
	delete(r.byName, oldName)
	for _, m := range r.takeMembershipsLocked(oldName) {
		m.AgentName = newName
		r.memberships[m.key()] = m
	}
	r.keepLocked(info)
	r.cond.Broadcast()
	r.did(by, "agent_renamed", fmt.Sprintf("agent %q renamed → %q", oldName, newName), map[string]any{"name": newName})
	return nil
}

// Restart stops the named session + starts it again as it was started, with what
// was changed since: name, team, role, type, folder, briefing, model, account and
// git access. It goes on with its conversation; StartFresh begins a new one. Used for
// re-priming an agent after editing its prompt/skills (when poke-prompt isn't strong
// enough). Returns the new SessionInfo on success. When nobody is signed in to its account, the
// agent is not stopped. When the start fails, it is tried again like one that comes back.
// While the agent is already being restarted or handed off, the error is ErrBusy.
//
// The error is NotKept, and the agent goes on, when what it has in a container of its own could not be saved.
func (r *Runtime) Restart(by Doer, name string) (*SessionInfo, error) {
	return r.restart(by, name, true, false, false)
}

// RestartNow is Restart. With anyway somebody has read that, and it may be lost. The error is CouldRead, and the agent goes
// on, where one that is started now could read what no agent may, and nobody has said that this one can.
func (r *Runtime) RestartNow(by Doer, name string, anyway bool, said ...Lets) (*SessionInfo, error) {
	return r.restart(by, name, true, anyway, lets(said))
}

func (r *Runtime) restart(by Doer, name string, goesOn, anyway bool, reads Lets) (*SessionInfo, error) {
	agents, release, err := r.claim(name)
	if err != nil {
		return nil, fmt.Errorf("runtime.Restart: %w", err)
	}
	defer release()
	info := agents[0]
	asks := r.startsThere(name, info.Where, reads)
	asks.itself = unseen(&info)
	if err := r.couldRead(asks); err != nil {
		return nil, err
	}
	if info.Exited && info.Where == "" { // else it gives back what the next one takes
		m := r.memoryNow()
		r.mu.Lock()
		no := r.noMemoryLocked(m, info.AgentSlug, 1, r.desired[info.AgentID])
		r.mu.Unlock()
		if no != nil && !(anyway && no.Anyway) {
			return nil, no
		}
	}
	spec, err := r.specAgain(&info)
	spec.goesOn, spec.Lets = goesOn, reads
	if err == nil {
		err = r.settleFolder(&spec)
	}
	if err == nil && spec.Where == "" { // elsewhere its place says what it signs in with, see signInThere
		err = r.chooseAccount(&spec)
	}
	if err != nil {
		return nil, fmt.Errorf("runtime.Restart: %q was not stopped: %w", name, err)
	}
	if err := r.mayEnd(spec.desired, anyway); err != nil {
		return nil, err
	}
	r.looksOnce(spec.desired)
	if err := r.stop(name, info.ID); errors.As(err, new(*NotKept)) { // the next start waits for that
		r.notStarted(spec.desired, err)
		return nil, err
	} else if err != nil && !errors.Is(err, errStillRuns) {
		return nil, err
	}
	time.Sleep(betweenAgents)
	var unread []string
	if !goesOn {
		unread = r.leavesTalk(spec.desired)
	}
	r.mu.Lock()
	r.goesOnForPersonLocked(spec.desired) // as when they write to it
	if !goesOn {
		spec.desired.forgetsTalkLocked()
		spec.desired.conversation, spec.desired.start = "", "" // else a next try goes on with it
		spec.desired.work.Cut, spec.desired.work.Turn = nil, time.Time{}
	}
	r.mu.Unlock()
	newInfo, _, err := r.Spawn(spec)
	if err != nil {
		r.notStarted(spec.desired, err)
		return nil, err
	}
	r.did(by, "agent_restart", fmt.Sprintf("agent %q restarted (new id=%s)", name, newInfo.ID), map[string]any{"target": name})
	r.giveMissed(spec.desired)
	r.givesAgain(name, unread)
	return newInfo, nil
}

// Handoff copies the conversation of the source, an agent of the type claude-code,
// into the home of the target, another one, and starts the target with it, so that
// it goes on where the source left off.
//
// Neither agent is stopped when nobody is signed in for the start or the conversation
// cannot be copied. The target is stopped before the source, and has all that the
// source did until its end. Then the source is not wanted any more and the target
// has its conversation, in one step: whatever ends the daemon, one agent goes on
// with it. A source whose container cannot be stopped is named in the Note.
//
// Returns the new target SessionInfo on success. While either agent is already
// being restarted or handed off, the error is ErrBusy. It is CouldRead as for RestartNow.
func (r *Runtime) Handoff(by Doer, source, target string, said ...Lets) (*SessionInfo, error) {
	if source == target {
		return nil, fmt.Errorf("runtime.Handoff: %q cannot take over from itself", source)
	}
	r.followTalks()
	agents, release, err := r.claim(source, target)
	if err != nil {
		return nil, fmt.Errorf("runtime.Handoff: %w", err)
	}
	defer release()
	src, dst := agents[0], agents[1]
	if src.Where != "" || dst.Where != "" {
		return nil, fmt.Errorf("runtime.Handoff: a conversation stays on its computer, and %q and %q run on two. Start another agent of the same name there: it goes on from the branch", source, target)
	}
	if err := r.couldRead(r.startsThere(target, "", lets(said))); err != nil {
		return nil, err
	}
	from := ""
	if src.ClaudeUUID != "" {
		if from, err = r.transcript(src.talksIn(), src.ClaudeUUID, src.Cwd, src.folder); err != nil {
			return nil, fmt.Errorf("runtime.Handoff: neither %q nor %q was stopped: %w", source, target, err)
		}
	}
	if from == "" {
		return nil, fmt.Errorf("runtime.Handoff: %q has no conversation to hand over: it got no message yet, or it is not a claude-code whose conversation is known", source)
	}
	if src.AgentSlug != dst.AgentSlug {
		return nil, fmt.Errorf("runtime.Handoff: %q (%s) cannot read the conversation of %q (%s)", target, dst.AgentSlug, source, src.AgentSlug)
	}
	spec, err := r.specAgain(&dst)
	spec.goesOn, spec.Lets = true, lets(said)
	if err == nil {
		err = r.settleFolder(&spec)
	}
	if err == nil {
		err = r.chooseAccount(&spec)
	}
	if err != nil {
		return nil, fmt.Errorf("runtime.Handoff: neither %q nor %q was stopped: %w", source, target, err)
	}

	// claude-code looks in the folder that is named after where it runs.
	copySession := func() error {
		to := filepath.Join(talkDirs(dst.talksIn(), dst.Cwd, dst.folder)[0], filepath.Base(from))
		if src.Cwd == dst.Cwd {
			to = filepath.Join(dst.talksIn(), ".claude", "projects", filepath.Base(filepath.Dir(from)), filepath.Base(from))
		}
		return r.copyTalk(from, to)
	}
	if err := copySession(); err != nil { // shows it while both still run
		return nil, fmt.Errorf("runtime.Handoff: neither %q nor %q was stopped: copy of the conversation: %w", source, target, err)
	}

	// The target is stopped first: when somebody else stopped it meanwhile, it
	// stays stopped and the source runs on.
	if err := r.stop(target, dst.ID); err != nil {
		if errors.Is(err, errStillRuns) {
			r.notStarted(spec.desired, err)
		}
		return nil, fmt.Errorf("runtime.Handoff: %q was not stopped: %w", source, err)
	}
	time.Sleep(betweenAgents)
	note := ""
	if err := r.stop(source, src.ID); errors.Is(err, errStillRuns) {
		note = fmt.Sprintf("%v. It may work on beside %q, on the same task", err, target)
		r.tell(target, "handoff-source-runs", "[handoff] "+note)
	}
	time.Sleep(betweenAgents)
	// The source worked on while the target stopped, maybe in a new conversation.
	r.followTalks()
	r.mu.Lock()
	last := src.ClaudeUUID
	if d := r.desired[src.AgentID]; d != nil {
		last = d.conversation
	}
	r.mu.Unlock()
	if last != src.ClaudeUUID {
		if path, err := r.transcript(src.talksIn(), last, src.Cwd, src.folder); path != "" {
			src.ClaudeUUID, from = last, path
		} else {
			why := "nothing was said in it"
			if err != nil {
				why = err.Error()
			}
			r.tell(target, "handoff-incomplete", fmt.Sprintf("[handoff] %q began a new conversation (%s) while %q was stopped, but %s. %q goes on with the one from before", source, last, target, why, target))
		}
	}
	if err := copySession(); err != nil {
		r.tell(target, "handoff-incomplete", fmt.Sprintf("[handoff] %q goes on from %q, but does not know what %q did last: %v. The file of %q itself was not touched: %s", target, source, source, err, source, from))
	}
	r.mu.Lock()
	spec.desired.conversation, spec.desired.tookFrom = src.ClaudeUUID, src.AgentID
	spec.desired.start = "" // what it noted was about its earlier conversation
	var gone []*desired
	if d := r.desired[src.AgentID]; d != nil {
		gone = append(gone, d)
	}
	_ = r.saveLocked(spec.desired, gone...)
	r.mu.Unlock()
	r.maybeUpdateTeamApply(src.Team, source, "") // else its team, started again, takes it back

	newInfo, _, err := r.Spawn(spec)
	if err != nil {
		r.notStarted(spec.desired, err)
		return nil, fmt.Errorf("runtime.Handoff: %q has the conversation of %q, but did not start: %w", target, source, err)
	}
	if note != "" {
		newInfo.Note = note
		r.mu.Lock()
		if info := r.info[newInfo.ID]; info != nil {
			info.Note = note
		}
		r.mu.Unlock()
	}
	r.did(by, "agent_handoff", fmt.Sprintf("session handed off from %q to %q (uuid=%s)", source, target, src.ClaudeUUID),
		map[string]any{"source": source, "target": target, "uuid": src.ClaudeUUID})
	return newInfo, nil
}

// specAgain is how a person starts an agent again: as it is wanted, and on its account.
func (r *Runtime) specAgain(info *SessionInfo) (SpawnSpec, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[info.AgentID]
	if d == nil {
		return SpawnSpec{}, fmt.Errorf("somebody stopped %q", info.Name)
	}
	d.attempts, d.stops, d.tries = 0, 0, 0
	spec := d.spec
	spec.desired = d
	return spec, nil
}

// Wait blocks until the runtime's state changes (used by long-poll style
// subscribers like the TUI ticker). Cancellable via the returned function.
func (r *Runtime) Wait() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cond.Wait()
}

func (r *Runtime) broadcast() {
	r.mu.Lock()
	r.cond.Broadcast()
	r.mu.Unlock()
}

// --- persistence helpers ---

func (r *Runtime) persistInfo(info *SessionInfo) error {
	path := filepath.Join(r.stateDir, "sessions", info.ID+".json")
	b, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// caller holds r.mu
func (r *Runtime) persistInfoLocked(info *SessionInfo) error {
	info = copyOf(info)
	r.mu.Unlock()
	err := r.persistInfo(info)
	r.mu.Lock()
	return err
}

// writeMCPConfig writes a per-session .mcp.json into the session's CWD
// (or a chepherd-managed dir if cwd is empty) so the spawned agent
// discovers chepherd's MCP server. Returns env vars to forward to the
// child process for tools that prefer env-pointing over file discovery.
func (r *Runtime) writeMCPConfig(sessionName, place, cwd string) ([]string, string, error) {
	cfgDir := filepath.Join(r.stateDir, "sessions", place)
	// A tool server of CHEPHERD_EXTRA_MCP_JSON can bring a key into the file. In a
	// container another user reads it (a different UID in the user namespace); the
	// other users of the machine are kept out by the folder above, which is 0700.
	dirMode, fileMode := os.FileMode(0o755), os.FileMode(0o644)
	if r.sharedHome() {
		dirMode, fileMode = 0o700, 0o600
	}
	if err := os.MkdirAll(cfgDir, dirMode); err != nil {
		return nil, "", err
	}
	// MkdirAll does not change permissions on pre-existing dirs, and WriteFile
	// is subject to the process umask. Chmod explicitly.
	_ = os.Chmod(cfgDir, dirMode)
	// MCP URL the agent's bridge subprocess will dial. v0.8 default:
	// resolve the host's primary outbound IP — rootless Podman's reported
	// bridge gateway (10.88.0.1) is a slirp4netns phantom that isn't
	// actually routed back to host services, so we use the eth0-equivalent
	// IP that the container's NAT reaches via the default route. Override
	// via CHEPHERD_MCP_URL when chepherd is in-cluster (K8s Service DNS
	// becomes ws://chepherd:9090).
	mcpURL := os.Getenv("CHEPHERD_MCP_URL")
	if mcpURL == "" {
		// #595 — auto-detect topology + actual listen port instead of
		// hardcoding `ws://chepherd:9090/mcp/ws`. The hardcode broke
		// every host-direct deploy (no `chepherd` container hostname
		// to resolve) AND every deploy that bound MCP on a non-9090
		// port (the wizard reported success but agents couldn't reach
		// the backend → operator-visible /mcp DISCONNECTED).
		mcpURL = r.deriveAgentMCPURL()
	}
	// Use the absolute path of the currently-running chepherd binary so
	// the MCP-bridge subprocess matches the running runtime regardless
	// of PATH or install name.
	chepBin := r.agentsProgram()
	// Pass CHEPHERD_TOKEN + CHEPHERD_AGENT_NAME explicitly in the env
	// block so claude-code's MCP spawner doesn't drop them. Empty env: {}
	// caused "1 MCP server failed" because the bridge couldn't auth.
	//
	// Each agent reads its own credential from its environment. The value itself
	// would be wrong for whoever shares the file, and stay in it after the agent.
	const own = "${CHEPHERD_TOKEN}"
	mcpEnv := map[string]string{
		"CHEPHERD_AGENT_NAME": sessionName,
		"CHEPHERD_TOKEN":      own,
	}
	// #478 Wave M2 — Anthropic MCP Streamable HTTP transport. When
	// CHEPHERD_AGENT_MCP_URL is set (the runner injects this after
	// it binds the TCP loopback listener via AddHTTPListener with
	// the actual bound port), the agent's .mcp.json points the HTTP
	// transport at the local MCP server directly — no stdio bridge
	// subprocess, no WS dial to a remote daemon. claude-code's HTTP
	// transport handles the rest.
	//
	// Back-compat: when CHEPHERD_AGENT_MCP_URL is empty (legacy /
	// chepherd-v05 path / unit-test mode), emit the stdio bridge
	// stanza as before so existing deployments keep working until
	// M3 #479 finishes the cutover. Bearer auth flows via the
	// `Authorization` header on the HTTP transport's request
	// headers, which claude-code's HTTP transport supports natively.
	var cfg map[string]any
	if httpURL := os.Getenv("CHEPHERD_AGENT_MCP_URL"); httpURL != "" {
		entry := map[string]any{
			"type": "http",
			"url":  httpURL,
			"headers": map[string]any{
				"Authorization":    "Bearer " + own,
				"X-Chepherd-Agent": sessionName,
			},
		}
		cfg = map[string]any{"mcpServers": map[string]any{"agenity": entry}}
	} else {
		cfg = map[string]any{
			"mcpServers": map[string]any{
				"agenity": map[string]any{
					"command": chepBin,
					"args":    []string{"mcp", "--url", mcpURL},
					"env":     mcpEnv,
				},
			},
		}
	}
	// #4010 — extra MCP servers merge. When CHEPHERD_EXTRA_MCP_JSON holds
	// a JSON object of {"mcpServers":{...}} (or a bare {<name>:{...}} map),
	// merge those server entries into every spawned agent's .mcp.json
	// alongside the chepherd server. So a platform gives the agents its own
	// tools, each with the key that is for them, and nothing here knows it.
	if sessionName != Itself { // it only speaks
		mergeExtraMCPServers(cfg, os.Getenv("CHEPHERD_EXTRA_MCP_JSON"))
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, "", err
	}
	cfgPath := filepath.Join(cfgDir, ".mcp.json")
	_ = os.Chmod(cfgPath, fileMode) // one from before is there with 0644
	if err := os.WriteFile(cfgPath, b, fileMode); err != nil {
		return nil, "", err
	}
	_ = os.Chmod(cfgPath, fileMode)
	// Symlink into cwd as ./.mcp.json so Claude Code's per-project lookup
	// finds our config, the freshly written one of this session. Never
	// clobber a real non-symlink file the user may have authored themselves.
	if cwd != "" {
		r.linkSettings(sessionName, cwd, cfgPath)
	}
	// Env hint for agents that read MCP server URL directly (e.g. some
	// experimental SDK paths). Harmless if unused.
	return []string{
		"CHEPHERD_MCP_URL=" + mcpURL,
		"CHEPHERD_MCP_CONFIG=" + cfgPath,
	}, cfgPath, nil
}

// mergeExtraMCPServers merges additional MCP server stanzas (provided as a
// JSON blob via CHEPHERD_EXTRA_MCP_JSON) into cfg["mcpServers"] (#4010).
//
// The blob may be either the canonical {"mcpServers":{<name>:{...}}} shape
// or a bare {<name>:{...}} server map. Existing servers (e.g. "chepherd")
// are never overwritten — extras are additive. A malformed blob is ignored
// (logged to stderr) so a bad deployment value can never wedge agent spawn.
func mergeExtraMCPServers(cfg map[string]any, blob string) {
	blob = strings.TrimSpace(blob)
	if blob == "" {
		return
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(blob), &parsed); err != nil {
		fmt.Fprintf(os.Stderr, "runtime: CHEPHERD_EXTRA_MCP_JSON ignored (invalid JSON): %v\n", err)
		return
	}
	// Accept both the wrapped {"mcpServers":{...}} and bare {<name>:{...}}.
	extras := parsed
	if wrapped, ok := parsed["mcpServers"].(map[string]any); ok {
		extras = wrapped
	}
	servers, ok := cfg["mcpServers"].(map[string]any)
	if !ok || servers == nil {
		servers = map[string]any{}
		cfg["mcpServers"] = servers
	}
	for name, entry := range extras {
		// Skip the reserved wrapper key (a bare-shape blob that also
		// happened to carry a non-object mcpServers value), never clobber
		// a built-in server (chepherd), and only accept object stanzas.
		if name == "mcpServers" {
			continue
		}
		if _, exists := servers[name]; exists {
			continue
		}
		if _, isObj := entry.(map[string]any); !isObj {
			continue
		}
		servers[name] = entry
	}
}

// writeFlavorMCPConfig registers the chepherd MCP server in a non-claude
// flavor's NATIVE config file, reusing the SAME server details
// writeMCPConfig computes for claude-code (the HTTP transport URL +
// credential + X-Chepherd-Agent header). Each CLI reads a different
// config file with a different schema (docs fetched 2026-06-16):
//
//   - gemini-cli → ~/.gemini/settings.json — mcpServers.chepherd with
//     "httpUrl" (StreamableHTTPClientTransport) + "headers"
//     (google-gemini/gemini-cli docs/tools/mcp-server.md).
//   - qwen-code  → ~/.qwen/settings.json — same schema (gemini fork;
//     QwenLM/qwen-code docs/users/features/mcp.md).
//   - opencode   → ~/.config/opencode/opencode.json — top-level "mcp"
//     key, type "remote", "url", "enabled", "headers" (opencode.ai/
//     docs/mcp-servers). The daemon writes the COMPLETE file (model +
//     mcp) so it doesn't clobber the entrypoint's model-only write —
//     see the model-merge note + the agent-entrypoint.sh coordination
//     callout in the PR.
//   - copilot    → ~/.copilot/mcp-config.json — mcpServers.chepherd with
//     "type":"http", "url", "headers", "tools":["*"] (GitHub Copilot
//     CLI docs + github/github-mcp-server install-copilot-cli.md).
//
// claude-code is handled by writeMCPConfig (.mcp.json) and is NOT
// touched here. This write requires the HTTP transport URL
// (CHEPHERD_AGENT_MCP_URL, injected by the runner once it binds its
// loopback listener); when absent (legacy stdio-bridge path / unit-test
// mode) the non-claude flavors have no usable HTTP endpoint, so the
// write is skipped with a loud stderr note rather than emitting a
// stdio-bridge stanza these CLIs can't drive. Best-effort: failures log
// + the spawn continues.
func (r *Runtime) writeFlavorMCPConfig(spec SpawnSpec, agentHomeDir string) {
	program, _ := register.Current().Program(spec.AgentSlug)
	flavor := register.Adapter(spec.AgentSlug)
	if spec.AgentSlug == "" || flavor == register.ClaudeCode {
		return
	}
	// #741 fix — two transports, mirroring claude's .mcp.json: HTTP when the
	// runner injects CHEPHERD_AGENT_MCP_URL, else the stdio bridge
	// (chepBin mcp --url <ws>) every current host deploy uses. Previously this
	// skipped when the HTTP env was unset, leaving these flavors MCP-blind.
	httpURL := os.Getenv("CHEPHERD_AGENT_MCP_URL")
	mcpURL := os.Getenv("CHEPHERD_MCP_URL")
	if mcpURL == "" {
		mcpURL = r.deriveAgentMCPURL()
	}
	chepBin := r.agentsProgram()
	stdioArgs := []string{"mcp", "--url", mcpURL}
	// The agent's own credential, as each program writes a variable; see writeMCPConfig.
	own := "${CHEPHERD_TOKEN}"
	if flavor == "opencode" {
		own = "{env:CHEPHERD_TOKEN}"
	}
	headers := map[string]any{"X-Chepherd-Agent": spec.Name, "Authorization": "Bearer " + own}
	stdioEnv := map[string]any{"CHEPHERD_AGENT_NAME": spec.Name, "CHEPHERD_TOKEN": own}

	rel, plugin := program.Settings, "" // of OpenCode, beside its settings
	var cfg map[string]any
	switch flavor {
	case "gemini-cli", "qwen-code":
		// gemini settings.json / qwen settings.json (qwen is a gemini
		// fork → identical schema). httpUrl selects the streamable-HTTP
		// transport; headers carry bearer + agent identity.
		entry := map[string]any{"command": chepBin, "args": stdioArgs, "env": stdioEnv}
		if httpURL != "" {
			entry = map[string]any{"httpUrl": httpURL, "headers": headers}
		}
		// gemini-cli / qwen-code require the MCP server to be TRUSTED to
		// auto-execute its tools without a per-call confirmation prompt.
		// --yolo auto-approves the CLI's BUILTIN tools only, NOT MCP server
		// tools — so without trust the agent connects + lists chepherd tools
		// but never CALLS get_task/send_to_session (it silently waits on a
		// confirmation that never comes). This was the gemini "doesn't emit
		// tool calls" symptom. Trust the chepherd MCP server explicitly.
		entry["trust"] = true
		// #741 — security block: disable the folder-trust prompt (both flavors),
		// and for gemini pin auth to the API key so it doesn't fall into the
		// OAuth "Enter the authorization code" flow despite GEMINI_API_KEY set.
		security := map[string]any{"folderTrust": map[string]any{"enabled": false}}
		if flavor == "gemini-cli" {
			security["auth"] = map[string]any{"selectedType": "gemini-api-key"}
		}
		cfg = map[string]any{
			"mcpServers": map[string]any{"agenity": entry},
			"security":   security,
		}
		withExtraServers(cfg, "mcpServers", flavor)
		// #79 — pin gemini-3.1-flash-lite via settings.model.name (mirrors the
		// catalog --model flag). The earlier gemini-2.5-flash pin (#743/c9ff5d0)
		// does NOT stick: gemini-cli v0.46 under gemini-api-key auth force-
		// remaps EVERY 2.x/3.x "flash" model to gemini-3.5-flash inside
		// resolveModel (useGemini3_5Flash && isFlashModel(resolved) →
		// DEFAULT_GEMINI_FLASH_MODEL="gemini-3.5-flash"). Proven live 2026-06-21:
		// --model gemini-2.5-flash hit "limit: 20, model: gemini-3.5-flash".
		// gemini-3.1-flash-lite ends in "flash-lite" (isFlashModel false), so the
		// pin survives the remap (verified live — agent replied on
		// gemini-3.1-flash-lite, no remap) AND has free daily headroom (200) when
		// the *-flash variants are 20/day-exhausted. Residual: every free gemini
		// model is 20 req/day; on exhaustion gemini-cli still shows the
		// interactive "Usage limit reached" modal an unattended agent can't
		// dismiss (no non-interactive daily-quota fallback exists in the bundle).
		// qwen-code runs its own (qwen) models — gemini-only pin.
		if flavor == "gemini-cli" {
			cfg["model"] = map[string]any{"name": "gemini-3.1-flash-lite"}
		}
	case "copilot":
		entry := map[string]any{"type": "local", "command": chepBin, "args": stdioArgs, "env": stdioEnv, "tools": []string{"*"}}
		if httpURL != "" {
			entry = map[string]any{"type": "http", "url": httpURL, "headers": headers, "tools": []string{"*"}}
		}
		cfg = map[string]any{"mcpServers": map[string]any{"agenity": entry}}
		withExtraServers(cfg, "mcpServers", flavor)
	case "opencode":
		// opencode's MCP block: top-level "mcp" key. remote (http) or local
		// (stdio bridge: command is an ARRAY, env key is "environment").
		chepEntry := map[string]any{
			"type":        "local",
			"command":     append([]string{chepBin}, stdioArgs...),
			"enabled":     true,
			"environment": stdioEnv,
		}
		if httpURL != "" {
			chepEntry = map[string]any{"type": "remote", "url": httpURL, "enabled": true, "headers": headers}
		}
		model := r.modelOf(program, spec)
		source, ok := sourceOf(program, model)
		gate := ""
		if ok && r.gated(program, source, spec) {
			gate = r.gateURL()
		}
		cfg = openCodeSettings(spec.Name, model, source, gate, chepEntry)
		if spec.itself {
			says, err := r.givesOpenCodeSays(spec, agentHomeDir)
			if err != nil {
				fmt.Fprintf(os.Stderr, "[chepherd-mcp-flavor] %s: %v\n", spec.Name, err)
			}
			openCodeItself(cfg, spec.briefed(r), says, spec.tools())
			break
		}
		if !source.lowLimit() {
			withExtraServers(cfg, "mcp", flavor)
		}
		if own := r.ownFile(program, spec.place, program.Briefing); own != "" {
			cfg["instructions"] = []string{own}
		}
		if !r.sharedHome() || r.ownFile(program, spec.place, rel) != "" {
			withLastWords(cfg, r.atTools, spec.Name)
			plugin = openCodePlugin
		}
	case codexSigns.program:
		one := map[string]any{"command": chepBin, "args": stdioArgs, "env": map[string]any{"CHEPHERD_AGENT_NAME": spec.Name, "CHEPHERD_TOKEN": own}}
		if httpURL != "" {
			one = map[string]any{"url": httpURL, "headers": headers}
		}
		if spec.itself {
			r.giveFiles("chepherd-mcp-flavor", spec.Name, spec.claudeHome, map[string]string{
				filepath.Join(codexSigns.folder, "config.toml"): codexItself(spec.Cwd, one, spec.tools()),
				filepath.Join(codexSigns.folder, codexBriefing): spec.briefed(r) + codexNotes,
			})
			return
		}
		servers := map[string]any{"agenity": codexServer(one)}
		withExtraServers(map[string]any{"mcp_servers": servers}, "mcp_servers", flavor)
		// The folder is the agent's own, also where all share the home of the person.
		r.giveFiles("chepherd-mcp-flavor", spec.Name, spec.claudeHome, map[string]string{filepath.Join(codexSigns.folder, "config.toml"): codexSettings(spec.Cwd, servers)})
		return
	default:
		fmt.Fprintf(os.Stderr, "[chepherd-mcp-flavor] %s: no native MCP schema for flavor %q — skipping (#741)\n", spec.Name, flavor)
		return
	}

	if own := r.ownFile(program, spec.place, rel); own != "" {
		b, err := json.MarshalIndent(cfg, "", "  ")
		if at := filepath.Join(filepath.Dir(own), openCodePluginAt); err == nil && plugin != "" {
			if err = os.MkdirAll(filepath.Dir(at), 0o700); err == nil {
				err = os.WriteFile(at, []byte(plugin), 0o600)
			}
		}
		if err == nil {
			err = os.WriteFile(own, b, 0o600)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "[chepherd-shared-home] %s: %s not written: %v\n", spec.Name, own, err)
		}
		return
	}
	if r.sharedHome() {
		dest := filepath.Join(agentHomeDir, rel)
		if err := r.writeSettings(dest, cfg); err != nil {
			fmt.Fprintf(os.Stderr, "[chepherd-shared-home] %s: %s not written: %v\n", spec.Name, dest, err)
		}
		return
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "[chepherd-mcp-flavor] %s: marshal %s config: %v\n", spec.Name, flavor, err)
		return
	}
	files := map[string]string{rel: string(b)}
	if plugin != "" {
		files[filepath.Join(filepath.Dir(rel), openCodePluginAt)] = plugin
	}
	r.giveFiles("chepherd-mcp-flavor", spec.Name, agentHomeDir, files)
}

// opencodeMeshTools is the allow-list of chepherd MCP tools an opencode
// mesh worker actually needs: read an inbound task, reply to a peer,
// escalate to the operator, and enumerate peers. Everything else (the
// other 23 chepherd tools + all opencode builtins) is denied to keep the
// per-request tool schema tiny (measured 34,255→1,928 chars).
//
// Names are opencode's sanitized form <server>_<tool>. The chepherd MCP
// server registers tools already named "chepherd.<x>", and opencode
// prefixes the server id and replaces '.' with '_', yielding the
// DOUBLE-prefixed "agenity_agenity_<x>" (verified live 2026-06-21).
var opencodeMeshTools = []string{
	"agenity_agenity_get_task",
	"agenity_agenity_send_to_session",
	"agenity_agenity_alert_human",
	"agenity_agenity_list",
}

// openCodeSettings are the settings of an agent in OpenCode: our server, the model with where
// it comes from, and no question before a tool, as every agent of Agenity works.
//
// For a source with a low limit in a minute (measured 21 June 2026 with Cerebras, 30,000
// tokens, and Groq, 12,000): OpenCode's own request for a short answer has 11,034 tokens. So
// such an agent gets 4 tools instead of 37, an instruction of its own of 1,257 characters
// instead of 21,850, no rules from files, and answers of at most 1,024 tokens. Then the same
// request has 730, and to fetch, do and answer a message fits into a minute of both.
func openCodeSettings(name, model string, s modelSource, gate string, ours map[string]any) map[string]any {
	ours["codemode"] = false // else version 2 offers our tools only to a script that the model writes
	cfg := map[string]any{
		"$schema":    "https://opencode.ai/config.json",
		"mcp":        map[string]any{"agenity": ours},
		"permission": "allow",
		"share":      "disabled",
	}
	if model != "" {
		cfg["model"], cfg["small_model"] = model, model // small_model writes the titles
	}
	if s.model.ID != "" {
		cfg["provider"] = s.openCodeProvider(gate)
		cfg["enabled_providers"] = []string{s.provider.ID} // nothing goes to another maker
	}
	if s.lowLimit() {
		cfg["tools"], cfg["instructions"] = opencodeToolSlim(), []string{}
		cfg["agent"] = map[string]any{"build": map[string]any{"prompt": opencodeMeshPrompt(name)}}
	}
	return cfg
}

// opencodeToolSlim builds the opencode.json "tools" map: deny every
// builtin + every chepherd tool via a wildcard, then re-enable only the
// mesh-essential chepherd tools.
//
// CORRECTNESS (the #743 bug this fixes): opencode resolves the "tools"
// map into permissions by iterating Object.entries and applying
// last-entry-wins. Go's json.Marshal sorts map keys alphabetically, and
// the deny-wildcard "agenity_agenity_*" sorts BEFORE the specific
// "agenity_agenity_<x>" allows ('*' = 0x2A precedes '_a'/'_g'/'_l'/'_s'),
// so the specific allows land last and win. The old #743 slim used
// "chepherd*": false with single-prefix re-enables that never matched the
// real double-prefixed names, so every chepherd tool stayed denied.
//
// Builtins are listed explicitly (a bare "*": false would also deny the
// chepherd wildcard's specific re-enables if it sorted between them, and
// keeping the builtin set explicit makes the deny surface auditable).
func opencodeToolSlim() map[string]any {
	t := map[string]any{
		// opencode builtins this mesh worker doesn't need.
		"bash": false, "edit": false, "write": false, "read": false,
		"glob": false, "grep": false, "webfetch": false, "websearch": false,
		"skill": false, "task": false, "todowrite": false, "patch": false,
		// deny every chepherd MCP tool…
		"agenity_agenity_*": false,
	}
	// …then re-enable only the mesh-essential ones.
	for _, name := range opencodeMeshTools {
		t[name] = true
	}
	return t
}

// opencodeMeshPrompt is the focused build-agent system prompt that
// replaces opencode's ~10.5 kB builtin prompt. It carries the agent's
// identity, the four MCP tool names, and the knock protocol so the model
// can drive a full round-trip without the verbose AGENTS.md (system
// prompt drops 21,850→1,257 chars; tool-calling verified intact live).
func opencodeMeshPrompt(name string) string {
	return fmt.Sprintf(`You are %q, a worker agent in a chepherd multi-agent mesh. `+
		`You collaborate with peer agents and a human operator through MCP tools. `+
		`Call MCP tools as native tool calls (never as bash).

Available chepherd tools:
- agenity_agenity_get_task(taskID): fetch an inbound task envelope
- agenity_agenity_send_to_session(name, body): reply to or message a peer
- agenity_agenity_alert_human(kind, body, why): tell the operator something; kind "question" only for what nobody else can answer
- agenity_agenity_list: list peers

KNOCK PROTOCOL: when your input contains a line like [agenity-knock taskID=<uuid> from=<name>], `+
		`a peer sent you a task. Handle it now: (1) call agenity_agenity_get_task with that taskID `+
		`to read the request; (2) do the task; (3) call agenity_agenity_send_to_session with `+
		`name=<from> and body=<your reply>. A line [agenity-message <uuid> from=<name>] has the whole message behind it: skip step 1. Also print your reply. Be concise — do not call tools you do not need.`, name)
}

const (
	// opencodeMaxOutputTokens caps each opencode request's reserved
	// completion budget. Mesh replies are short (a peer message / an
	// operator alert), so 1024 is ample and keeps Groq's
	// prompt+reserved-output total well under its 12k TPM.
	opencodeMaxOutputTokens = 1024
	// opencodeContextWindow is a generous context limit; opencode clamps
	// it to the model's real window. Required alongside output by the
	// per-model limit schema.
	opencodeContextWindow = 131072
)

// opencodeModelFromEnv resolves the opencode provider/model string from
// the spawn env, mirroring scripts/agent-entrypoint.sh's selection EXACTLY:
//
//	OPENCODE_MODEL (operator override) > GROQ_API_KEY → groq/llama-3.3-70b-versatile
//	> CEREBRAS_API_KEY → cerebras/llama-3.3-70b
//
// Reads from spec.Env first (per-spawn), then what the agent inherits of the
// daemon's environment. Returns "" when none apply —
// opencode then auto-resolves from any provider key present at runtime.
func opencodeModelFromEnv(spec SpawnSpec, inContainer bool) string {
	// The operator's PER-AGENT pick in the spawn wizard (stat_sheet.model_tier,
	// a "provider/model" string) wins over everything. opencode reads its model
	// from opencode.json (this value), and that config file takes precedence
	// over the OPENCODE_MODEL env var — so without this branch the wizard pick
	// was silently overridden by the global vault default written below
	// (operator-reported 2026-06-20: picked groq/cerebras, every opencode agent
	// still ran google/gemini-2.5-flash — its log showed providerID=google even
	// though the container env OPENCODE_MODEL was the picked provider).
	// A whitespace-only model_tier ("  ") is NOT a real pick (a malformed
	// client can set it verbatim from JSON with no trim on the path) — trim
	// it so it falls through to the provider-key defaults / vault default
	// rather than returning "  " as a bogus provider/model string.
	if tier := strings.TrimSpace(spec.StatSheet.ModelTier); tier != "" {
		return tier
	}
	lookup := func(key string) string {
		prefix := key + "="
		// per-spawn env wins
		for i := len(spec.Env) - 1; i >= 0; i-- {
			if strings.HasPrefix(spec.Env[i], prefix) {
				return strings.TrimPrefix(spec.Env[i], prefix)
			}
		}
		if !inherits(key, nil, inContainer) {
			return ""
		}
		return os.Getenv(key)
	}
	if m := lookup("OPENCODE_MODEL"); m != "" {
		return m
	}
	// Prefer Groq over Cerebras for the opencode default (REVERSES the #744
	// Cerebras-first preference, which the TPM slim + a live A/B made obsolete).
	//
	// The #744 comment claimed "Groq 413s, never works" — that was true while
	// opencode reserved the model's full 40,960 max_tokens, which Groq counts
	// against its 12k TPM. The per-model output cap (opencodeProviderOutputCap,
	// writeFlavorMCPConfig) drops that reservation to 1024, so a full
	// knock→get_task→reply round-trip now fits Groq 12k (measured live
	// 2026-06-21: sum 8,272 prompt_tokens, no 413).
	//
	// Why Groq is now the BETTER default: Cerebras's free models (gpt-oss-120b,
	// zai-glm-4.7) are REASONING models. opencode replays the assistant's
	// reasoning_content in the follow-up request, and Cerebras's OpenAI-compatible
	// endpoint REJECTS that field ("messages.N.assistant.reasoning_content …
	// unsupported"), which kills the multi-step tool loop on the SECOND request —
	// reproduced live on the production path even with the output cap, and not
	// fixable via opencode.json today. Groq's llama-3.3-70b-versatile is a
	// non-reasoning model, so it has no reasoning_content to replay: the full
	// round-trip completes cleanly (verified live on the production daemon).
	// Cerebras stays selectable (per-agent pick / OPENCODE_MODEL) for short,
	// single-shot work where the reasoning replay doesn't bite, and as a
	// fallback when no Groq key is present.
	if lookup("GROQ_API_KEY") != "" {
		return "groq/llama-3.3-70b-versatile"
	}
	if lookup("CEREBRAS_API_KEY") != "" {
		return "cerebras/gpt-oss-120b"
	}
	return ""
}

// claudeNote is the file with the answers to the first questions of Claude Code.
const claudeNote = "claude-onboarding"

// materializeAgentSecrets prepares the per-agent secrets directory that
// will be bind-mounted at /run/secrets inside the agent container, and
// returns its host path. The entrypoint of the agent image copies what is in it into the
// home of the agent (scripts/agent-entrypoint.sh). A sign-in for Claude never lies there.
func (r *Runtime) materializeAgentSecrets(spec SpawnSpec) (dir string, err error) {
	// Per-spawn UNIQUE secrets dir under agents/<place>/secrets: a container of the
	// agent that is still ending keeps its own. The older ones are removed below.
	parent, err := agentSecretsDirPath(cmp.Or(spec.place, spec.Name), r.stateDir)
	if err != nil {
		return "", err
	}
	dir = filepath.Join(parent, fmt.Sprintf("spawn-%d", time.Now().UnixNano()))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	program, _ := register.Current().Program(spec.AgentSlug)
	switch {
	case program.Adapter == register.ClaudeCode:
		// Without the note claude-code asks for another sign-in, and in each new
		// folder whether it may work there.
		if err := os.WriteFile(filepath.Join(dir, claudeNote), []byte(noteOfAnswers(spec.Cwd, spec.key)), 0o644); err != nil {
			return "", err
		}
	case program.SignIn != nil && signerFor(program.ID) == nil: // Codex: see settleCodex
		if r.sharedHome() {
			fmt.Fprintf(os.Stderr, "[chepherd-spawn-secrets] %s: without containers all agents share the sign-in of this machine for %s\n", spec.Name, program.Name)
		}
		r.materializeGenericOAuthSecrets(spec, dir, signInFile{program.ID, *program.SignIn})
	}
	// Best-effort GC of prior per-spawn dirs.
	go cleanupStaleSecretsDirs(parent, dir)
	return dir, nil
}

// materializeGenericOAuthSecrets resolves an OAuth-file flavor's
// credential blob (gemini-cli, qwen-code, copilot): spec.ClaudeTokenID (vault) →
// most-recent vault entry of the kind it takes → host
// autodetect file — and writes it to dir/<its name>. No refresh and
// no hard refuse: if no source produces a payload the
// agent simply boots without this file (key-path or in-container OAuth
// applies). Best-effort; logs which source won.
func (r *Runtime) materializeGenericOAuthSecrets(spec SpawnSpec, dir string, fs signInFile) {
	var payload, src string
	if r.vault != nil {
		ids := r.keysFor(fs.From, spec.order())
		if slices.Contains(ids, spec.ClaudeTokenID) {
			if v, err := r.vault.GetValue(spec.ClaudeTokenID, connectors.InHand()); err == nil {
				payload = v
				src = "vault:by-token-id:" + spec.ClaudeTokenID
			}
		}
		if payload == "" {
			if len(ids) > 0 {
				latest := ids[len(ids)-1]
				if v, err := r.vault.GetValue(latest, connectors.InHand()); err == nil {
					payload = v
					src = "vault:fallback-most-recent-" + fs.From + ":" + latest
				}
			}
		}
	}
	if payload == "" && r.MayRunOn(hostAccount, spec.order()) { // that of this computer is the first person's
		if hostSrc := hostOAuthCredsPath(fs); hostSrc != "" {
			b, err := r.ReadFile(hostSrc)
			if err == nil {
				payload = string(b)
				src = "host-fallback:" + hostSrc
			} else if errors.Is(err, errLeadsOut) {
				r.leaveOut(spec.Name, hostSrc)
			}
		}
	}
	if payload == "" {
		fmt.Fprintf(os.Stderr, "[chepherd-spawn-secrets] %s: no %s OAuth credential available (vault=%v provider=%q host=%q) — skipping %s mount; agent may use key-path or in-container OAuth\n",
			spec.Name, fs.program, r.vault != nil, fs.From, hostOAuthCredsPath(fs), fs.Secret)
		return
	}
	dst := filepath.Join(dir, fs.Secret)
	if err := os.WriteFile(dst, []byte(payload), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "[chepherd-spawn-secrets] %s: WRITE FAILED to %s: %v\n", spec.Name, dst, err)
		return
	}
	if !r.sharedHome() { // where nobody reads this copy
		fmt.Fprintf(os.Stderr, "[chepherd-spawn-secrets] %s: %s payload from %s (%d bytes) → %s\n", spec.Name, fs.program, src, len(payload), dst)
	}
}

// noteOfAnswers is what goes into the .claude.json of an agent (MergeClaudeNote). It answers
// what claude-code would ask at its
// start, for the person who started the agent with this folder and with
// --dangerously-skip-permissions: the first run is done, the mode without
// permissions is accepted, and cwd, the agent's folder as the agent sees it, is
// trusted. No other folder is. It also says whether claude-code may use the key. Nothing of
// the person's own ~/.claude.json is in it.
func noteOfAnswers(cwd string, key apiKey) string {
	note := map[string]any{"hasCompletedOnboarding": true, "bypassPermissionsModeAccepted": true}
	if cwd != "" {
		note["projects"] = map[string]any{filepath.Clean(cwd): map[string]any{"hasTrustDialogAccepted": true}}
	}
	if key.value != "" {
		note["customApiKeyResponses"] = key.answer()
	}
	b, _ := json.Marshal(note)
	return string(b)
}

// answer is how claude-code keeps the answer to its question whether it may use an
// ANTHROPIC_API_KEY. It asks once, and the home of an agent stays: without this, an
// agent would go on with the answer from another start.
func (k apiKey) answer() map[string][]string {
	end := []string{k.value[max(0, len(k.value)-20):]}
	if k.use {
		return map[string][]string{"approved": end, "rejected": {}}
	}
	return map[string][]string{"approved": {}, "rejected": end}
}

// cleanupStaleSecretsDirs removes the spawn-* subdirectories of parent that
// are older than keep, the one we just wrote. It runs in the background, so a
// newer one is a later start of the same agent and still in use.
// Failures are swallowed — this is best-effort cleanup.
func cleanupStaleSecretsDirs(parent, keep string) {
	entries, err := os.ReadDir(parent)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "spawn-") {
			continue
		}
		full := filepath.Join(parent, e.Name())
		if full >= keep { // the names end in the time in nanoseconds
			continue
		}
		_ = os.RemoveAll(full)
	}
}

// deriveRepoURL returns the canonical repo URL for a cwd by reading the
// cloned repo's actual `remote.origin.url` from disk and normalizing it
// (ssh→https, strip .git/trailing slash). Memoized per cwd so repeated
// List() calls don't re-exec git. Returns "" if cwd isn't a git repo.
// This is the #1 fix: the cwd-encoded path flattens `/ . :` → `-`, which
// is irrecoverably ambiguous when BOTH owner and repo contain dashes
// (e.g. ping-cash/ping-cash mis-splits to ping-cash-ping/cash) — so we
// never guess from cwd; we read the on-disk remote, the lossless truth.
func (r *Runtime) deriveRepoURL(cwd string) string {
	if cwd == "" {
		return ""
	}
	r.repoURLCacheMu.Lock()
	if r.repoURLCache == nil {
		// Defensive: tests may build a Runtime literal without the cache map.
		r.repoURLCache = make(map[string]string)
	}
	if v, ok := r.repoURLCache[cwd]; ok {
		r.repoURLCacheMu.Unlock()
		return v
	}
	r.repoURLCacheMu.Unlock()

	url := normalizeRepoURL(r.GitRemote(cwd))

	r.repoURLCacheMu.Lock()
	r.repoURLCache[cwd] = url
	r.repoURLCacheMu.Unlock()
	return url
}

// normalizeRepoURL canonicalizes ANY git remote URL (ssh or https, any
// host) to a browseable https URL: ssh→https for arbitrary hosts, strip
// trailing slash, strip .git suffix. Unlike githubFromGitURL it does not
// drop non-github remotes — gitea/gitlab/etc all normalize to their https
// form. Used by serve-time RepoURL derivation (#1) where we want the EXACT
// repo regardless of host. Returns "" for empty/unparseable input.
func normalizeRepoURL(url string) string { return webLink(rawRepoURL(url)) }

// RepoAddress is the address of a repository as a page can open it, from any that git
// takes, "" for what is none.
func RepoAddress(address string) string { return normalizeRepoURL(address) }

func rawRepoURL(url string) string {
	url = WithoutUser(strings.TrimSpace(url))
	if url == "" {
		return ""
	}
	url = strings.TrimSuffix(url, "/")
	url = strings.TrimSuffix(url, ".git")
	// scp-style ssh: git@host:owner/repo  → https://host/owner/repo
	if strings.HasPrefix(url, "git@") {
		rest := strings.TrimPrefix(url, "git@")
		if i := strings.IndexByte(rest, ':'); i >= 0 {
			host := rest[:i]
			path := strings.TrimPrefix(rest[i+1:], "/")
			return "https://" + host + "/" + path
		}
	}
	// ssh://git@host/owner/repo  → https://host/owner/repo
	if strings.HasPrefix(url, "ssh://") {
		rest := strings.TrimPrefix(url, "ssh://")
		rest = strings.TrimPrefix(rest, "git@")
		return "https://" + rest
	}
	// http(s):// already browseable — return as-is (slash/.git already stripped).
	if strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://") {
		return url
	}
	// Bare host/owner/repo or anything else — best-effort https prefix.
	return url
}

// githubFromGitURL normalizes a git remote URL (ssh or https) to the
// canonical https://github.com/org/repo form. Returns "" for non-github
// remotes (gitea, gitlab) — those still work in the dashboard via the
// raw URL but no special-casing. What is no address of the web gives "".
func githubFromGitURL(url string) string { return webLink(rawGitHubURL(url)) }

func rawGitHubURL(url string) string {
	url = strings.TrimSpace(url)
	url = strings.TrimSuffix(url, ".git")
	// git@github.com:org/repo
	if strings.HasPrefix(url, "git@github.com:") {
		return "https://github.com/" + strings.TrimPrefix(url, "git@github.com:")
	}
	// ssh://git@github.com/org/repo
	if strings.HasPrefix(url, "ssh://git@github.com/") {
		return "https://github.com/" + strings.TrimPrefix(url, "ssh://git@github.com/")
	}
	// https://github.com/org/repo — return as is (already canonical).
	if strings.HasPrefix(url, "https://github.com/") {
		return url
	}
	// Non-github remote (gitea, etc) — return raw URL so the dashboard
	// link still works.
	if url != "" {
		return url
	}
	return ""
}

// stripEnv returns env with the named keys removed. Used to scrub
// inherited env vars (like TMUX) that would falsely orient the child
// process about its execution context.
func stripEnv(env []string, keys ...string) []string {
	drop := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		drop[k] = struct{}{}
	}
	out := env[:0]
	for _, kv := range env {
		eq := strings.IndexByte(kv, '=')
		if eq <= 0 {
			out = append(out, kv)
			continue
		}
		if _, skip := drop[kv[:eq]]; !skip {
			out = append(out, kv)
		}
	}
	return out
}

// =========== v0.6 unified-model methods (Agent + Team + Membership) ===========

// CreateTeam adds a new Team to the runtime. Idempotent — if a team with
// the same name already exists, returns it unchanged. Returns the team
// + a "created" bool (true if new, false if pre-existed).
//
// canonPath is a file that a person chose for the text of the team, or "" for
// the usual place. It never comes from an agent; see team_text.go.
func (r *Runtime) CreateTeam(name string, canonPath string, topology Topology) (*Team, bool, error) {
	if err := CheckName(name); err != nil {
		return nil, false, fmt.Errorf("runtime.CreateTeam: %w", err)
	}
	if canonPath != "" { // the next daemon may run somewhere else
		var err error
		if canonPath, err = filepath.Abs(canonPath); err != nil {
			return nil, false, fmt.Errorf("runtime.CreateTeam: %w", err)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing, ok := r.teams[name]; ok {
		r.arrangedLocked(existing)
		c := *existing // UpdateTeam changes the original
		return &c, false, nil
	}
	t := r.newTeamLocked(name, canonPath, topology)
	_ = r.changeLocked(changed{teams: []*Team{t}})
	r.cond.Broadcast()
	c := *t
	return &c, true, nil
}

// JoinTeam adds a Membership, also of an agent that waits to come back.
// Idempotent on (agent, team) — if already joined, updates the role + brief
// override; with the same role an empty one changes nothing, and without a role it
// keeps the one it has. In its own team that is its role as a session too.
// Auto-creates the team if it doesn't exist (with default topology=hub).
func (r *Runtime) JoinTeam(agentName, teamName string, role MembershipRole, briefOverride string) (*Membership, error) {
	if err := CheckName(teamName); err != nil {
		return nil, fmt.Errorf("runtime.JoinTeam: team: %w", err)
	}
	if err := CheckRole(string(role)); err != nil {
		return nil, fmt.Errorf("runtime.JoinTeam: role: %w", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(agentName)
	if _, ok := r.byName[agentName]; !ok && d == nil {
		return nil, fmt.Errorf("runtime.JoinTeam: unknown agent %q", agentName)
	}
	role = MembershipRole(r.roleLocked(agentName, teamName, Role(role)))
	var change changed
	if d != nil {
		change.agents = []*desired{d}
	}
	if _, ok := r.teams[teamName]; !ok {
		change.teams = []*Team{r.newTeamLocked(teamName, "", "")}
	}
	key := agentName + "|" + teamName
	// #404 P0.3 — detect role-change vs first-join so the event carries
	// the right kind. Without this, JoinTeam-as-role-change would emit a
	// "join" event + re-paste the welcome notification on every role
	// update.
	var evKind TeamEventKind
	var oldRole MembershipRole
	if existing, ok := r.memberships[key]; ok {
		if existing.Role == role {
			// No event: it would be noise.
			if briefOverride != "" && briefOverride != existing.BriefOverride {
				existing.BriefOverride = briefOverride
				_ = r.changeLocked(change)
			}
			r.cond.Broadcast()
			c := *existing // Rename changes the original
			return &c, nil
		}
		evKind = TeamEventRoleChange
		oldRole = existing.Role
	} else {
		evKind = TeamEventJoin
	}
	defer r.moved()
	m := &Membership{
		AgentName:     agentName,
		TeamName:      teamName,
		Role:          role,
		BriefOverride: briefOverride,
		JoinedAt:      time.Now().UTC(),
	}
	r.memberships[key] = m
	r.setRoleLocked(agentName, teamName, Role(role))
	if d != nil && d.spec.Team == teamName { // it is back, as what it is now
		d.out = false
	}
	_ = r.changeLocked(change)
	r.emitTeamEvent(teamEvent{
		Kind:    evKind,
		Agent:   agentName,
		Team:    teamName,
		OldRole: string(oldRole),
		NewRole: string(role),
		At:      time.Now().UTC(),
	})
	r.cond.Broadcast()
	c := *m // Rename changes the original
	return &c, nil
}

// DeleteTeam removes the team + all its memberships. Returns an error
// if any agent is in it that has no other one (Standing.Team), also one that
// is to come back. Refuses to delete the "default" team.
func (r *Runtime) DeleteTeam(by, name string) error {
	if name == "default" {
		return fmt.Errorf("runtime.DeleteTeam: refusing to delete the default team")
	}
	r.teamTexts.Lock() // nobody writes a text for a new team of this name before the old one is away
	defer r.teamTexts.Unlock()
	path, err := r.deleteTeam(by, name)
	if err != nil {
		return err
	}
	if path != "" {
		if err := r.putAside(path); err != nil {
			fmt.Fprintf(os.Stderr, "[chepherd-team-canon] the text of the deleted team %s stays: %v\n", name, err)
		}
	}
	r.endsWith(func(team string) bool { return team == name })
	r.libraryFollows("what the project "+name+" has made stays in the library", func(ctx context.Context, l *artifacts.Library) error { return l.ProjectEnds(ctx, name) })
	return nil
}

// deleteTeam returns where the text of the team lies, "" when somebody still needs it.
func (r *Runtime) deleteTeam(by, name string) (text string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.teams[name]
	if !ok {
		return "", fmt.Errorf("runtime.DeleteTeam: unknown team %q", name)
	}
	comesBack := func(agent string) error {
		return fmt.Errorf("runtime.DeleteTeam: agent %q of team %q does not run and may come back — remove the agent first", agent, name)
	}
	for _, a := range r.agentsLocked() {
		d := r.wantedLocked(a.Name)
		switch {
		case a.Team != name || d == nil && !a.Runs:
		case d != nil && d.spec.Team != name && !d.out: // it has the team of its start again
		case a.Runs:
			return "", fmt.Errorf("runtime.DeleteTeam: agent %q still rooted in team %q — move or stop the agent first", a.Name, name)
		default:
			return "", comesBack(a.Name)
		}
	}
	for _, d := range r.everybodyLocked() {
		if r.desired[d.id] != d && d.spec.Team == name {
			return "", comesBack(d.spec.Name)
		}
	}
	for _, a := range r.agentsInLocked(name) {
		r.movesAwayLocked(a.Name)
	}
	c := changed{goneTeams: []string{name}}
	var moved []*desired // to another team, and not back to this one when they leave that
	for _, d := range r.desired {
		if d.spec.Team == name && !d.out {
			d.out = true
			moved = append(moved, d)
		}
	}
	c.agents = append(c.agents, moved...)
	members, listed := []*Membership{}, map[*desired][]*Membership{}
	for key, m := range r.memberships {
		if m.TeamName == name {
			delete(r.memberships, key)
			members = append(members, m)
			if d := r.wantedLocked(m.AgentName); d != nil {
				c.agents = append(c.agents, d)
			}
		}
	}
	for _, d := range r.everybodyLocked() {
		if stay := slices.DeleteFunc(slices.Clone(d.memberships), func(m *Membership) bool { return m.TeamName == name }); len(stay) != len(d.memberships) {
			listed[d], d.memberships = d.memberships, stay
			c.agents = append(c.agents, d)
		}
	}
	delete(r.teams, name)
	if err := r.changeLocked(c); r.unsaved.teams[name] { // the next daemon would have it, and its text must be there
		r.teams[name] = t
		for _, m := range members {
			r.memberships[m.key()] = m
		}
		for d, in := range listed {
			d.memberships = in
		}
		for _, d := range moved {
			d.out = false
		}
		return "", fmt.Errorf("runtime.DeleteTeam: the team %q stays, because %w. Delete it once more when Agenity can write again", name, err)
	}
	if book := r.rights.Load(); book != nil {
		warnKept(name, book.Ends(name, by))
	}
	r.rules.Load().Ends(name)
	r.cond.Broadcast()
	if r.desiredRepo == nil || r.textOfATeamLocked(t.CanonPath) { // nothing is saved: the text may be the one of a team that nobody could read
		return "", nil
	}
	return t.CanonPath, nil
}

// UpdateTeam renames a team and/or changes its topology. newName == ""
// keeps the existing name; topology == "" keeps the existing topology. The text of
// the team stays where it lies.
func (r *Runtime) UpdateTeam(name, newName string, topology Topology) error {
	if newName != "" && newName != name {
		if err := CheckName(newName); err != nil {
			return fmt.Errorf("runtime.UpdateTeam: %w", err)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.teams[name]
	if !ok {
		return fmt.Errorf("runtime.UpdateTeam: unknown team %q", name)
	}
	renamed := newName != "" && newName != name
	if _, taken := r.teams[newName]; renamed && (taken || len(r.agentsInLocked(newName)) > 0) { // one that nobody made has agents too
		return fmt.Errorf("runtime.UpdateTeam: name %q already in use", newName)
	}
	if book := r.rights.Load(); renamed && book != nil { // first, and not without it: nobody else may find the project under its new name
		if err := book.Renamed(name, newName); err != nil {
			return fmt.Errorf("the name stays, because who is in the project cannot be written down now: %w", err)
		}
	}
	if renamed {
		r.projectRenamed(name, newName)
	}
	if topology != "" {
		t.Topology = topology
	}
	r.arrangedLocked(t)
	c := changed{teams: []*Team{t}}
	if renamed {
		c.goneTeams = []string{name}
		theirs := map[string]bool{} // the agents that are in it
		t.Name = newName
		delete(r.teams, name)
		r.teams[newName] = t
		// Cascade: rename in memberships + SessionInfo
		for key, m := range r.memberships {
			if m.TeamName == name {
				m.TeamName = newName
				delete(r.memberships, key)
				r.memberships[m.key()] = m
				theirs[m.AgentName] = true
			}
		}
		for i := range r.humanInbox {
			if r.humanInbox[i].Team == name {
				r.humanInbox[i].Team = newName
			}
		}
		r.teamIsCalled(name, newName)
		r.forYou.Renamed(name, newName)
		r.asks.Renamed(name, newName)
		r.rules.Load().Renamed(name, newName)
		r.libraryFollows("what "+newName+" has made lies under its name of before", func(ctx context.Context, l *artifacts.Library) error { return l.Renamed(ctx, name, newName) })
		for _, info := range r.info {
			if info.Team == name {
				info.Team = newName
			}
			for i, sh := range info.Shepherding {
				if sh == name {
					info.Shepherding[i] = newName
				}
			}
		}
		for _, d := range r.everybodyLocked() {
			if d.spec.Team == name {
				d.spec.Team = newName
				theirs[d.spec.Name] = true
			}
			for _, m := range d.memberships {
				if m.TeamName == name {
					m.TeamName = newName
					theirs[d.spec.Name] = true
				}
			}
			if theirs[d.spec.Name] {
				c.agents = append(c.agents, d)
			}
		}
	}
	_ = r.changeLocked(c)
	r.cond.Broadcast()
	return nil
}

// LeaveTeam takes an agent out of a team, and with it goes the role there. One that has no
// membership in another team is in none then, also after its next start. Returns true if
// removed, false if not present.
func (r *Runtime) LeaveTeam(agentName, teamName string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(agentName)
	is, _ := r.standingLocked(agentName)
	if member := r.memberships[agentName+"|"+teamName] != nil; !member && (d == nil || !slices.Contains(is.Teams, teamName)) {
		return false
	}
	defer r.moved()
	role := r.roleLocked(agentName, teamName, "")
	r.movesAwayLocked(agentName)
	delete(r.memberships, agentName+"|"+teamName)
	r.setRoleLocked(agentName, teamName, RoleWorker)
	if d != nil {
		d.out = d.out || d.spec.Team == teamName
		_ = r.saveLocked(d)
	}
	r.emitTeamEvent(teamEvent{
		Kind:    TeamEventLeave,
		Agent:   agentName,
		Team:    teamName,
		OldRole: string(role),
		At:      time.Now().UTC(),
	})
	r.cond.Broadcast()
	return true
}

// ListTeams returns all teams (snapshot copy).
func (r *Runtime) ListTeams() []*Team {
	r.mu.Lock()
	out := make([]*Team, 0, len(r.teams))
	for _, t := range r.teams {
		c := *t
		out = append(out, &c)
	}
	r.mu.Unlock()
	for _, t := range out {
		if t.Paused != nil {
			t.Paused = &Pause{By: t.Paused.By, Name: r.NameOfPerson(t.Paused.By), Since: t.Paused.Since}
		}
	}
	slices.SortFunc(out, func(a, b *Team) int { return strings.Compare(a.Name, b.Name) }) // else each call has them in another order
	return out
}

// ListMemberships returns memberships, optionally filtered by agentName
// and/or teamName (pass "" to skip a filter), the oldest first.
func (r *Runtime) ListMemberships(agentName, teamName string) []*Membership {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*Membership, 0, len(r.memberships))
	for _, m := range r.memberships {
		if agentName != "" && m.AgentName != agentName {
			continue
		}
		if teamName != "" && m.TeamName != teamName {
			continue
		}
		c := *m
		out = append(out, &c)
	}
	slices.SortFunc(out, func(a, b *Membership) int {
		return cmp.Or(a.JoinedAt.Compare(b.JoinedAt), cmp.Compare(a.AgentName, b.AgentName), cmp.Compare(a.TeamName, b.TeamName))
	})
	return out
}

// SetReviewAxis records a per-axis review on a target agent. Used by
// reviewer agents in the council pattern (v0.6-C). Each reviewer has one
// review per axis and target, and a new one replaces only their own; the
// shepherd composes the final scorecard by reading all of them.
func (r *Runtime) SetReviewAxis(reviewer, target, axis string, score float64, note string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.byName[target]; !ok {
		return fmt.Errorf("runtime.SetReviewAxis: unknown target agent %q", target)
	}
	if r.axisReviews[target] == nil {
		r.axisReviews[target] = make(map[string]*AxisReview)
	}
	r.axisReviews[target][axis+"\x00"+reviewer] = &AxisReview{
		Reviewer: reviewer,
		Axis:     axis,
		Score:    score,
		Note:     note,
		At:       time.Now().UTC(),
	}
	r.cond.Broadcast()
	return nil
}

// ListReviews returns all per-axis reviews for a target agent, oldest first.
// Used by the shepherd to compose a final scorecard.
func (r *Runtime) ListReviews(target string) []*AxisReview {
	r.mu.Lock()
	defer r.mu.Unlock()
	reviews := r.axisReviews[target]
	out := make([]*AxisReview, 0, len(reviews))
	for _, rev := range reviews {
		c := *rev
		out = append(out, &c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

// --- utilities ---

func newSessionID(name string) string {
	return fmt.Sprintf("%s-%d", name, time.Now().UnixNano())
}

func envSliceToMap(env []string) map[string]string {
	m := make(map[string]string, len(env))
	for _, e := range env {
		for i := range e {
			if e[i] == '=' {
				m[e[:i]] = e[i+1:]
				break
			}
		}
	}
	return m
}

// modelEnv is the variable with the model that somebody chose, for a program that takes it so.
func modelEnv(p register.Program, model string) []string {
	if model = strings.TrimSpace(model); model == "" || p.Model.Env == "" {
		return nil
	}
	return []string{p.Model.Env + "=" + model}
}

// persistInitialSessionState writes the initial session row into the
// SessionRepository (#216). Closes the seam between Runtime.Spawn and
// store.Sessions() left open by PR #211 (runtime migration) + PR #213
// (daemon retire): pre-#216 the shepherd's discoverSessions queried
// store.Sessions().List which was permanently empty because nothing
// in the runtime ever wrote to it. The state map omits next_tick_at
// on purpose — shepherd treats a missing next_tick_at as "due now"
// (cf. tickOnce's adaptive-cadence skip in internal/shepherd/shepherd.go),
// so the first tick after Spawn fires immediately and the worker is
// observed within one tick interval. No-op when r.sessionsRepo is nil
// (v0.9.1 file-on-disk mode).
//
// Refs #208.
func (r *Runtime) persistInitialSessionState(ctx context.Context, sessionID string, spec SpawnSpec, info *SessionInfo, agentID string) error {
	if r.sessionsRepo == nil {
		return nil
	}
	state := map[string]any{
		"agent_id":   agentID,
		"name":       spec.Name,
		"role":       string(spec.Role),
		"team":       spec.Team,
		"created_at": info.CreatedAt.Format(time.RFC3339),

		// Never "claude_uuid": an older version would start such a row by itself,
		// without the agent's model, briefing and folder. What comes back is in
		// desired_agents.
		"claude_token_id": info.ClaudeTokenID,
		"claude_account":  info.ClaudeAccount,
	}
	return r.sessionsRepo.Save(ctx, sessionID, state)
}
