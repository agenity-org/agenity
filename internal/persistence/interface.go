// Package persistence is the chepherd v0.9.2 storage abstraction layer.
//
// All persistable state goes through Repository interfaces defined here;
// concrete backends (SQLite, PostgreSQL) implement them in the sqlite/
// and postgres/ subpackages. Backend selection is config-driven via
// the CHEPHERD_DB_DRIVER env var (sqlite is the single-instance default;
// postgres is the HA backend).
//
// This package owns the canonical schema (in migrate/*.sql) and the
// interface shape. Existing v0.9.1 domain packages (skills, agent, canon,
// keychain, auth, runtime/events) wrap these
// Repositories with their existing NewStore(...) constructors so v0.9.1
// consumer code paths stay unchanged.
//
// Doc inventory mapping (per docs/V0.9.2-ARCHITECTURE.md §5):
//
//	#6  Session registry         → SessionRepository + AgentCardRepository
//	#7  RBAC / policy store      → RBACGrantRepository
//	#8  Audit log store          → EventRepository (extends v0.9.1 with A2A fields)
//	#10 Short-lived JWT secret   → AuthSecretRepository (extends v0.9.1 dashboard HS256 with new ES256 key)
//	#54 Operator Account         → AccountRepository (operator identity + LLM credential ref bindings)
//
// Plus 8 entity Repositories migrating existing v0.9.1 on-disk JSON
// (Session, Skill, Agent, Canon, Keychain, Template, AuthSecret, Event).
// Refs #208.
package persistence

import (
	"context"
	"time"
)

// Store is the top-level connection holder. Concrete backends expose
// per-Repository handles from a single underlying *sql.DB connection
// pool. Backends MUST be safe for concurrent use across all Repositories.
type Store interface {
	Sessions() SessionRepository
	Skills() SkillRepository
	Agents() AgentRepository
	Canon() CanonRepository
	Keychain() KeychainRepository
	Templates() TemplateRepository
	AuthSecrets() AuthSecretRepository
	Events() EventRepository
	Grants() RBACGrantRepository
	AuditEvents() AuditEventRepository
	Tasks() TaskRepository
	Artifacts() ArtifactRepository
	PushConfigs() PushNotificationConfigRepository
	AgentCards() AgentCardRepository
	Accounts() AccountRepository
	Channels() ChannelRepository
	DesiredAgents() DesiredAgentRepository
	Ledger() LedgerRepository
	Tellings() TellingRepository
	ProjectPeople() ProjectPeopleRepository
	Memory() MemoryRepository
	Conversations() ConversationRepository
	Automations() AutomationRepository
	Inbox() InboxRepository
	Library() LibraryRepository
	Sources() SourceRepository
	Plans() PlanRepository
	Rules() RuleRepository
	History() HistoryRepository

	// Close releases the underlying connection pool.
	Close() error
}

// ─── 1. SessionRepository ────────────────────────────────────────
// Migrates from ~/.local/state/chepherd/sessions/<uuid>.json
// (internal/daemon/state.go LoadState / SaveState).

type SessionRepository interface {
	Get(ctx context.Context, sessionID string) (map[string]any, error)
	Save(ctx context.Context, sessionID string, state map[string]any) error
	Delete(ctx context.Context, sessionID string) error
	List(ctx context.Context) ([]string, error)
}

// ─── 1b. DesiredAgentRepository ──────────────────────────────────

// DesiredAgentRepository keeps the agents that should be running (#769), and
// their teams. The sessions above are the agents that do run.
type DesiredAgentRepository interface {
	// List returns the agents, the oldest first.
	List(ctx context.Context) ([]*DesiredAgent, error)
	// Teams returns the teams, by name.
	Teams(ctx context.Context) ([]*Team, error)
	// Change does all of a change in one step, or nothing.
	Change(ctx context.Context, change DesiredChange) error
}

// DesiredChange is what somebody changed. What is removed goes before anything is
// saved, so that its name is free, and so are the ones that the saved agents had.
type DesiredChange struct {
	SaveAgents   []*DesiredAgent
	RemoveAgents []string // by AgentID
	SaveTeams    []*Team
	RemoveTeams  []string // by Name
}

// Team is what belongs to a team itself. Its members are part of their agents: see
// DesiredAgent.Spec.
type Team struct {
	Name      string
	Topology  string
	CanonPath string
	CreatedAt time.Time
	PausedBy  string // the ID of a person, "" = the first one
	PausedAt  int64  // in milliseconds since 1970, 0 = it goes on
}

// DesiredAgent is an agent that somebody started and nobody stopped.
type DesiredAgent struct {
	AgentID        string // the UUID of the Agent
	Name           string // no two have the same
	Spec           []byte // JSON: how it is started; the runtime owns its shape
	ConversationID string
	Attempts       int
	LastError      string
	CreatedAt      time.Time
}

// ─── 2. SkillRepository ───────────────────────────────────────────
// Migrates from $stateDir/skills-registry/{id}.override.json.

type SkillRepository interface {
	Get(ctx context.Context, id string) (*Skill, error)
	List(ctx context.Context, opts SkillListOpts) ([]Skill, error)
	Save(ctx context.Context, skill *Skill) error
	Delete(ctx context.Context, id string) error
}

type Skill struct {
	ID           string
	Name         string
	DefaultBody  string
	OverrideBody string // empty when no operator override
	ReadOnly     bool
	Source       string // upstream source URL
	Path         string // upstream path
	SortOrder    int
	Metadata     []byte // JSON-encoded domain-specific fields (Frontmatter,
	// DefaultTools, AgentTypeCompat, StatSheet, Tags, TeamOnly, etc.) that
	// don't have dedicated columns. Empty/nil → no extras.
	UpdatedAt time.Time
}

type SkillListOpts struct {
	IncludeOverridden bool
	Source            string
}

// ─── 3. AgentRepository ───────────────────────────────────────────
// Migrates from $stateDir/agents-registry/{id}.json.

type AgentRepository interface {
	Get(ctx context.Context, id string) (*Agent, error)
	List(ctx context.Context) ([]*Agent, error)
	Save(ctx context.Context, agent *Agent) error
	Delete(ctx context.Context, id string) error
}

type Agent struct {
	ID               string // UUID
	Type             string // agent_type slug (claude-code, codex, ...)
	Label            string
	RoleID           string
	CreatorAccount   string
	OwnedSkills      []string
	OwnedSkillsScope map[string]string
	Sessions         []SessionRef
	Metadata         []byte // JSON-encoded extras (status sheet, tags, etc.)
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type SessionRef struct {
	SessionID  string
	AttachedAt time.Time
}

// ─── 4. CanonRepository ───────────────────────────────────────────
// Migrates from $stateDir/canon/{current.json,history/*.json}.

type CanonRepository interface {
	Get(ctx context.Context) (*Canon, error)
	Save(ctx context.Context, body, updatedBy, title string) (*Canon, error)
	History(ctx context.Context, limit int) ([]*Canon, error)
	Rollback(ctx context.Context, toVersion int, actor string) (*Canon, error)
}

type Canon struct {
	Version   int
	Body      string
	UpdatedBy string
	Title     string
	UpdatedAt time.Time
}

// ─── 5. KeychainRepository ────────────────────────────────────────
// Adds a SQLite-backed backend alongside the existing macos/linux/file
// backends in internal/keychain/keychain.go (multi-backend pattern
// preserved; this is one of several Backend implementations).

type KeychainRepository interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string) error
	Delete(ctx context.Context, key string) error
}

// ─── 6. TemplateRepository ────────────────────────────────────────
// Migrates from $stateDir/templates-registry/{id}.yaml.

type TemplateRepository interface {
	Get(ctx context.Context, id string) (*Template, error)
	List(ctx context.Context) ([]*Template, error)
	Save(ctx context.Context, template *Template) error
	Delete(ctx context.Context, id string) error
}

type Template struct {
	ID          string
	Name        string
	Description string
	Body        []byte // canonical YAML / encoded body
	Metadata    []byte // JSON-encoded extras (Icon, WhenToUse, Slots, etc.)
	UpdatedAt   time.Time
}

// ─── 7. AuthSecretRepository ──────────────────────────────────────
// Migrates from $stateDir/auth.secret + adds A2A ES256 private key.
// HS256 dashboard secret and ES256 A2A signing key are stored in
// separate rows keyed by purpose.

type AuthSecretRepository interface {
	Get(ctx context.Context, purpose string) (*AuthSecret, error)
	Save(ctx context.Context, purpose string, key []byte, alg string) error
}

type AuthSecret struct {
	Purpose   string // "dashboard-hs256" | "a2a-es256-priv"
	Key       []byte // raw key bytes (PEM-encoded for ES256, opaque for HS256)
	Algorithm string // "HS256" | "ES256"
	CreatedAt time.Time
}

// ─── 8. EventRepository ───────────────────────────────────────────
// Persistence for the runtime-wide audit log (#8). Extends v0.9.1's
// internal/runtime events ring buffer with v0.9.2 A2A fields
// (Method / CallerOrg / CallerSID) so cross-org audit summaries
// can be derived from a single table.

type EventRepository interface {
	Append(ctx context.Context, event Event) error
	List(ctx context.Context, opts EventListOpts) ([]Event, error)
}

type Event struct {
	ID        string
	Kind      string
	Actor     string
	Body      string
	Timestamp time.Time

	// v0.9.2 A2A fields (empty for non-A2A events).
	A2AMethod string // which A2A method (SendMessage / GetTask / etc.)
	CallerOrg string // cross-org caller's org identifier
	CallerSID string // cross-org caller's agent SID
}

type EventListOpts struct {
	Limit int
	Since time.Time
	Kinds []string
}

// ─── 8b. LedgerRepository ─────────────────────────────────────────

// LedgerRepository keeps the log of what happened to the work of the projects (docs/adr/0032).
// internal/ledger owns the shape of what stands in it. Rows are only added.
type LedgerRepository interface {
	// Append adds all rows in one step, or none, with those who have yet to hear of each. One whose ID is there already changes nothing.
	Append(ctx context.Context, rows []LedgerRow) error
	// Read returns what this Agenity has learned of a project since a time, the oldest first.
	Read(ctx context.Context, project string, since time.Time) ([]LedgerRow, error)
}

// LedgerRow is one event of the log.
type LedgerRow struct {
	ID        string
	At        time.Time // when it happened
	Learned   time.Time // when this Agenity came to know it
	Project   string
	Ticket    int // 0 for none
	Kind      string
	Who, Data []byte // JSON
	Origin    string // who told it
	// Tells are those who have yet to hear of it, see TellingRepository. Read gives none back.
	Tells []string
}

// ─── 8c. ConversationRepository ───────────────────────────────────

// ConversationRepository keeps what agents and Agenity said to each other (docs/adr/0041).
// internal/drive owns the shape of what stands in it. Events are only added.
type ConversationRepository interface {
	// Begin stores a new conversation. One that is there already stays as it is.
	Begin(ctx context.Context, c Conversation) error
	// Get returns nil when there is none.
	Get(ctx context.Context, id string) (*Conversation, error)
	// Goes gives a conversation to another agent: one that has moved has a new ID.
	Goes(ctx context.Context, id, agent string) error
	// Of are the conversations of an agent, the oldest first.
	Of(ctx context.Context, agent string) ([]Conversation, error)
	// Append adds events and notes where the conversation stands then, all in one step or nothing.
	// It gives each event its number, and returns those that were not there yet.
	Append(ctx context.Context, id string, state []byte, events []ConversationEvent) ([]ConversationEvent, error)
	// Read returns what comes after a number, no more than limit.
	Read(ctx context.Context, id string, after int64, limit int) ([]ConversationEvent, error)
	// Find returns the event with this ID, nil when there is none.
	Find(ctx context.Context, id, event string) (*ConversationEvent, error)
	// Sizes is how much text of these kinds there is about each thing.
	Sizes(ctx context.Context, id string, kinds ...string) (map[string]int64, error)
	// Heard notes that all that follows from the events up to n is done. It never goes back.
	Heard(ctx context.Context, id string, n int64) error
}

// Conversation is one between Agenity and the program of an agent.
type Conversation struct {
	ID, Agent, Program string
	Began, Changed     time.Time
	Last, Heard        int64
	State              []byte // JSON
}

// ConversationEvent is one thing that happened in it.
type ConversationEvent struct {
	Conversation string
	N            int64 // the log gives it
	ID           string
	At           time.Time
	Kind         string
	Turn, About  string
	Who          []byte // JSON
	Text         string
	Data         []byte // JSON
}

// ─── 9. RBACGrantRepository ───────────────────────────────────────
// NEW in v0.9.2 (#7). Per-pair peering grants for cross-org A2A calls.

type RBACGrantRepository interface {
	Get(ctx context.Context, id string) (*Grant, error)
	List(ctx context.Context, opts GrantListOpts) ([]*Grant, error)
	Save(ctx context.Context, grant *Grant) error
	Delete(ctx context.Context, id string) error
}

type Grant struct {
	ID          string
	GranterOrg  string
	GranteeOrg  string
	Scope       GrantScope
	Permissions []string
	RateLimit   *GrantRateLimit
	ExpiresAt   *time.Time
	Accepted    bool // false until grantee accepts
	CreatedBy   string
	CreatedAt   time.Time
}

type GrantScope struct {
	Type        string // "workspace" | "team" | "agent"
	WorkspaceID string
	TeamID      string
	AgentSID    string
}

type GrantRateLimit struct {
	CallsPerMinute int
	CallsPerDay    int
}

type GrantListOpts struct {
	GranterOrg string
	GranteeOrg string
	OnlyActive bool
}

// ─── 9b. AuditEventRepository ─────────────────────────────────────
// NEW in v0.9.4 (#489 Wave AU2). Persists §10-step-24 audit events
// streamed up from runners over the register WS. Per-org partitioned;
// queries are org-scoped via OrgID filter.

type AuditEventRepository interface {
	Save(ctx context.Context, ev *AuditEventRecord) error
	List(ctx context.Context, opts AuditEventListOpts) ([]*AuditEventRecord, error)
}

// AuditEventRecord is the persisted form of runtime.AuditEvent + the
// receiver-daemon's org_id stamped at ingest. RawJSON preserves the
// wire-shape for forward-compat with additive event fields (AU3 +
// future dashboard consumers).
type AuditEventRecord struct {
	ID        string
	OrgID     string
	EventType string // audit.sent | audit.received
	Timestamp time.Time
	Caller    string
	Callee    string
	Method    string
	LatencyMS int64
	JTI       string
	Status    string // success | error
	Error     string
	TaskID    string
	RawJSON   []byte
}

// AuditEventListOpts filters the audit-events query. All fields
// optional; empty = no filter on that dimension. OrgID is the
// canonical privacy boundary — caller MUST set it to the request's
// org context.
type AuditEventListOpts struct {
	OrgID  string
	Caller string
	Callee string
	Method string
	Since  *time.Time
	Until  *time.Time
	Limit  int // default 100, max 1000
}

// ─── 10. TaskRepository ───────────────────────────────────────────
// NEW in v0.9.2. Persists A2A task state machines (one record per
// in-flight or completed A2A task on this runner).

type TaskRepository interface {
	Get(ctx context.Context, taskID string) (*Task, error)
	Save(ctx context.Context, task *Task) error
	List(ctx context.Context, opts TaskListOpts) ([]*Task, error)
	Delete(ctx context.Context, taskID string) error
}

type Task struct {
	ID            string
	RunnerSID     string
	State         string // A2A state enum (SUBMITTED | WORKING | COMPLETED | etc.)
	Method        string // A2A method that created it
	InputBlob     []byte // serialized A2A Message
	OutputBlob    []byte // serialized A2A Artifact / result
	AuthChallenge string // populated when state = AUTH_REQUIRED
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type TaskListOpts struct {
	RunnerSID string
	State     string
	SinceID   string // cursor
	Limit     int
	// Newest, when true, orders by created_at DESC so a Limit returns the
	// MOST-RECENT N tasks instead of the oldest N. The default (false)
	// keeps the ascending id order that SinceID cursor pagination relies on
	// (`id > cursor`). The team transcript needs Newest=true: without it,
	// `ORDER BY id LIMIT 200` over UUIDv7 (time-ordered) ids returns the
	// OLDEST 200 tasks, so once a daemon accumulates >200 tasks the most
	// recent operator/agent messages silently drop out of the Talk feed
	// (operator-reported 2026-06-20: "message delivered but I can't see it").
	Newest bool
}

// ─── 11. PushNotificationConfigRepository ─────────────────────────
// NEW in v0.9.2. Persists webhook configs registered via the 4 A2A
// push-notification-config methods (Create / Get / List / Delete).

type PushNotificationConfigRepository interface {
	Get(ctx context.Context, id string) (*PushNotificationConfig, error)
	List(ctx context.Context, taskID string) ([]*PushNotificationConfig, error)
	Save(ctx context.Context, config *PushNotificationConfig) error
	Delete(ctx context.Context, id string) error
}

// ─── 11c. Channel repositories (#655 epic #654 Slack-chat) ────────

type Channel struct {
	ID         string
	Name       string
	Kind       string // "team" | "ad-hoc" | "dm"
	CreatedBy  string
	CreatedAt  time.Time
	Visibility string // "irc" | "dm"
}

type ChannelMember struct {
	ChannelID string
	Member    string
	JoinedAt  time.Time
}

type ChannelMessage struct {
	ID        string
	ChannelID string
	Author    string
	Body      string
	Mentions  []string // parsed @-mentions
	TaskID    string   // FK to A2A Task spawned by fan-out (per recipient)
	CreatedAt time.Time
	AuthorID  string // the lasting ID of the agent that wrote it, "" for a person
	Person    string // the ID of the person who wrote it, "" for the first one (docs/adr/0029)
	Private   string // who reads it, as the daemon knows it (docs/adr/0029, 6d); "" in a row of an earlier version
}

type ChannelRepository interface {
	Get(ctx context.Context, id string) (*Channel, error)
	GetByName(ctx context.Context, name string) (*Channel, error)
	List(ctx context.Context) ([]*Channel, error)
	Save(ctx context.Context, ch *Channel) error
	Delete(ctx context.Context, id string) error

	Members(ctx context.Context, channelID string) ([]*ChannelMember, error)
	AddMember(ctx context.Context, m *ChannelMember) error
	RemoveMember(ctx context.Context, channelID, member string) error

	Messages(ctx context.Context, channelID string, limit int) ([]*ChannelMessage, error)
	// Message is the one with this ID, nil when there is none.
	Message(ctx context.Context, id string) (*ChannelMessage, error)
	SaveMessage(ctx context.Context, msg *ChannelMessage) error
	// KeepNewestAnswers removes what agents wrote in a channel, but the newest n of it.
	KeepNewestAnswers(ctx context.Context, channelID string, n int) error
}

type PushNotificationConfig struct {
	ID         string
	TaskID     string
	URL        string
	SigningKey []byte // HMAC signing secret for outbound webhook
	Filters    []string
	CreatedAt  time.Time
}

// ─── 11b. ArtifactRepository ──────────────────────────────────────
// NEW in v0.9.3 #225 row H3. Persists A2A Artifacts emitted by Tasks
// (one Task → zero-or-more Artifacts). Distinct from Task.OutputBlob
// which is a serialized SendMessageResult snapshot; Artifacts are
// individually addressable, FK'd to the Task (CASCADE on Task delete),
// and survive a TaskRepository.Save that updates output_blob without
// replaying the artifact stream.

type ArtifactRepository interface {
	Get(ctx context.Context, artifactID string) (*Artifact, error)
	List(ctx context.Context, taskID string) ([]*Artifact, error)
	Save(ctx context.Context, artifact *Artifact) error
	Delete(ctx context.Context, artifactID string) error
}

type Artifact struct {
	ID        string // A2A artifactId (UUIDv7 by convention)
	TaskID    string // FK → Task.ID
	Name      string // optional human-readable name
	Parts     []byte // serialized []a2a.Part JSON
	Metadata  []byte // serialized map[string]any caller metadata
	CreatedAt time.Time
}

// ─── 12. AgentCardRepository ──────────────────────────────────────
// NEW in v0.9.2. Caches Agent Cards for fast discovery.
// Canonical Cards are served by individual runners at their
// .well-known URI; this caches them for the daemon's directory plus
// the sync of public agents to a public hub.

type AgentCardRepository interface {
	Get(ctx context.Context, agentSID string) (*AgentCard, error)
	Save(ctx context.Context, card *AgentCard) error
	List(ctx context.Context, opts AgentCardListOpts) ([]*AgentCard, error)
	Delete(ctx context.Context, agentSID string) error
}

type AgentCard struct {
	SID              string
	Name             string
	Body             []byte // canonical JSON (signed for public agents)
	PublicVisibility bool   // true → pushed to a public hub's directory
	SyncedAt         time.Time
	UpdatedAt        time.Time
}

type AgentCardListOpts struct {
	PublicOnly bool
	Capability string
	Tag        string
}

// ─── 13. AccountRepository ────────────────────────────────────────
// NEW in v0.9.2 (#54). Persists operator account identity + LLM
// provider credential bindings. Distinct from #51 LLM credential
// vault (platform-held keys); #54 is operator-side
// identity (OIDC subject, email, org, role, claude-token reference,
// billing customer id). Different from KeychainRepository which
// holds the raw secret bytes — Account binds an operator-named
// identity to a keychain key reference.

type AccountRepository interface {
	Get(ctx context.Context, id string) (*Account, error)
	List(ctx context.Context) ([]*Account, error)
	Save(ctx context.Context, account *Account) error
	Delete(ctx context.Context, id string) error
}

type Account struct {
	ID          string
	Class       string // "anthropic" | "openai" | "google" | ...
	Label       string
	KeychainKey string // ref into KeychainRepository for the actual secret
	Email       string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
