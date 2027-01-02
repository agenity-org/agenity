package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/automationdb"
	"github.com/agenity-org/agenity/internal/persistence/conversations"
	"github.com/agenity-org/agenity/internal/persistence/historydb"
	"github.com/agenity-org/agenity/internal/persistence/inboxdb"
	"github.com/agenity-org/agenity/internal/persistence/librarydb"
	"github.com/agenity-org/agenity/internal/persistence/memorydb"
	"github.com/agenity-org/agenity/internal/persistence/migrate"
	"github.com/agenity-org/agenity/internal/persistence/plandb"
	"github.com/agenity-org/agenity/internal/persistence/projectdb"
	"github.com/agenity-org/agenity/internal/persistence/ruledb"
	"github.com/agenity-org/agenity/internal/persistence/sourcesdb"
	"github.com/agenity-org/agenity/internal/persistence/tellingdb"
)

// Store implements persistence.Store backed by a single *sql.DB
// connected to a SQLite file. It owns the 13 Repository instances and
// returns them via the persistence.Store interface methods.
//
// NewStore opens the database, runs migrations, and returns a ready
// Store. Callers should defer Close.
//
// Refs #208.
type Store struct {
	db *sql.DB

	sessions    *SessionRepository
	skills      *SkillRepository
	agents      *AgentRepository
	canon       *CanonRepository
	keychain    *KeychainRepository
	templates   *TemplateRepository
	authSecrets *AuthSecretRepository
	events      *EventRepository
	grants      *RBACGrantRepository
	auditEvents *AuditEventRepository
	tasks       *TaskRepository
	artifacts   *ArtifactRepository
	pushConfigs *PushNotificationConfigRepository
	agentCards  *AgentCardRepository
	accounts    *AccountRepository
	channels    *ChannelRepository
	desired     *DesiredAgentRepository
	ledger      *LedgerRepository
	projects    *projectdb.DB
	memory      *memorydb.DB
	talks       *conversations.Repository
	automations *automationdb.DB
	plans       *plandb.DB
	rules       *ruledb.DB
	tellings    *tellingdb.DB
	inbox       *inboxdb.DB
	library     *librarydb.DB
	sources     *sourcesdb.DB
	history     *historydb.DB
}

// NewStore opens a SQLite database at path, runs migrations, and
// returns a ready Store.
func NewStore(ctx context.Context, path string) (*Store, error) {
	db, err := Open(path)
	if err != nil {
		return nil, fmt.Errorf("sqlite.NewStore: %w", err)
	}
	if err := migrate.Run(ctx, db, "sqlite"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqlite.NewStore migrate: %w", err)
	}
	return NewStoreFromDB(db), nil
}

// NewStoreFromDB wraps an already-open *sql.DB (e.g., one with
// migrations already applied — useful for testing against an in-memory
// database).
func NewStoreFromDB(db *sql.DB) *Store {
	return &Store{
		db:          db,
		sessions:    NewSessionRepository(db),
		skills:      NewSkillRepository(db),
		agents:      NewAgentRepository(db),
		canon:       NewCanonRepository(db),
		keychain:    NewKeychainRepository(db),
		templates:   NewTemplateRepository(db),
		authSecrets: NewAuthSecretRepository(db),
		events:      NewEventRepository(db),
		grants:      NewRBACGrantRepository(db),
		auditEvents: NewAuditEventRepository(db),
		tasks:       NewTaskRepository(db),
		artifacts:   NewArtifactRepository(db),
		pushConfigs: NewPushNotificationConfigRepository(db),
		agentCards:  NewAgentCardRepository(db),
		accounts:    NewAccountRepository(db),
		channels:    NewChannelRepository(db),
		desired:     NewDesiredAgentRepository(db),
		ledger:      NewLedgerRepository(db),
		projects:    projectdb.New(db),
		memory:      memorydb.SQLite(db),
		talks:       conversations.New(db),
		automations: automationdb.New(db),
		plans:       plandb.New(db),
		rules:       ruledb.New(db),
		tellings:    tellingdb.New(db),
		inbox:       inboxdb.New(db),
		library:     librarydb.New(db),
		history:     historydb.SQLite(db),
		sources:     sourcesdb.New(db, `PRAGMA wal_checkpoint(TRUNCATE)`),
	}
}

func (s *Store) Sessions() persistence.SessionRepository       { return s.sessions }
func (s *Store) Skills() persistence.SkillRepository           { return s.skills }
func (s *Store) Agents() persistence.AgentRepository           { return s.agents }
func (s *Store) Canon() persistence.CanonRepository            { return s.canon }
func (s *Store) Keychain() persistence.KeychainRepository      { return s.keychain }
func (s *Store) Templates() persistence.TemplateRepository     { return s.templates }
func (s *Store) AuthSecrets() persistence.AuthSecretRepository { return s.authSecrets }
func (s *Store) Events() persistence.EventRepository           { return s.events }
func (s *Store) Grants() persistence.RBACGrantRepository       { return s.grants }
func (s *Store) AuditEvents() persistence.AuditEventRepository { return s.auditEvents }
func (s *Store) Tasks() persistence.TaskRepository             { return s.tasks }
func (s *Store) Artifacts() persistence.ArtifactRepository     { return s.artifacts }
func (s *Store) PushConfigs() persistence.PushNotificationConfigRepository {
	return s.pushConfigs
}
func (s *Store) AgentCards() persistence.AgentCardRepository { return s.agentCards }
func (s *Store) Accounts() persistence.AccountRepository     { return s.accounts }
func (s *Store) Channels() persistence.ChannelRepository     { return s.channels }

func (s *Store) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

var _ persistence.Store = (*Store)(nil)

func (s *Store) DesiredAgents() persistence.DesiredAgentRepository {
	return s.desired
}

func (s *Store) Ledger() persistence.LedgerRepository { return s.ledger }

func (s *Store) Memory() persistence.MemoryRepository               { return s.memory }
func (s *Store) Conversations() persistence.ConversationRepository  { return s.talks }
func (s *Store) Automations() persistence.AutomationRepository      { return s.automations }
func (s *Store) Plans() persistence.PlanRepository                  { return s.plans }
func (s *Store) Rules() persistence.RuleRepository                  { return s.rules }
func (s *Store) Tellings() persistence.TellingRepository            { return s.tellings }
func (s *Store) Sources() persistence.SourceRepository              { return s.sources }
func (s *Store) ProjectPeople() persistence.ProjectPeopleRepository { return s.projects }
func (s *Store) Inbox() persistence.InboxRepository                 { return s.inbox }
func (s *Store) Library() persistence.LibraryRepository             { return s.library }
func (s *Store) History() persistence.HistoryRepository             { return s.history }
