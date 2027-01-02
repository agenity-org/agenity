package runtime

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	agententity "github.com/agenity-org/agenity/internal/agent"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/register"
)

// The agents that should be running (#769).
//
// An agent that somebody started is wanted until somebody deletes it. One that
// somebody stopped, or that ended by itself with code 0, is still wanted, but only
// a person starts it. That is kept apart from what runs: info and the
// sessions table follow the processes, desired and its table follow what people
// and agents asked for. When the daemon ends, crashes or is killed it changes
// nothing here, and the next one starts what is wanted (come_back.go).
//
// The same tables hold the teams. A team has a row of its own. Who is in it, as
// what, belongs to the agent and stands in the agent's row, so both go together.
// teams and memberships are the copy of that in memory: whoever changes them saves
// the change before mu is free again (changeLocked). What could not be saved is
// saved with the next change, so the tables hold what once was, as a whole.

// desired is one agent that is wanted. mu guards all of it.
type desired struct {
	id                   string // of the Agent; it stays when the session changes
	spec                 SpawnSpec
	conversation         string // claude-code's ID of it, "" when none is known
	start                string // names the last start of claude-code; see followTalks
	tookFrom             string // the ID of the agent that handed it over
	rounds               bool   // it looks after its team by itself; see BootstrapShepherd
	icon                 string
	runsOn               string   // the choice of its model at its last start, see ModelFor
	spent, below         Spent    // what it has used, and what those that it started have used
	worthSaid, worthOpen float64  // the last note of Claude Code about it, and what is not stored yet; see worthLocked
	plan                 *Plan    // of a lead, see plan.go
	far                  *farRun  // on another computer, see elsewhere.go
	loaded               []string // the skills that it got at its last start, nil before
	saidNoModel          string   // the session of which whoever started it knows that its model is not there
	leadGone             string   // the name of the lead that was above it, when the person had said no to its plan, see withoutLeadLocked
	paused               bool
	lets                 Lets   // for its next start alone, and not saved: see no_agent_reads.go
	home                 string // the name whose home it has: a rename does not move the home
	folderChange         *folderChange
	place                string // see placeLocked
	claudeHome           string // in the state folder, "" for its home; see Runtime.claudeHome
	created              time.Time
	named, moved         time.Time // since when it has its name, and is in its projects, zero when that is since created
	argsLost             bool      // see savedSpec
	unread               bool      // its row cannot be read, so nobody knows which container it has
	stopped              bool      // somebody stopped it or it ended by itself, and it does not run until somebody starts it
	out                  bool      // it was taken out of the team of its start; see LeaveTeam

	given   given     // what it has read about the person, see own.go
	knows   bool      // that it has read something about them. A conversation that goes on after a restart still has it
	repo    *string   // the one whose tickets it may read, nil until its first start; see noteRepo
	tickets []Ticket  // that it was given
	tokens  []string  // the accounts whose tokens are in its environment since its last start, see hasTokensOf
	only    *[]string // who reads what it says, nil for everybody; see only.go

	attempts  int // starts since it last ran for a while; counted before each start
	stops     int // since then: how often Agenity was told to stop before that
	lastError string

	// While it does not run.
	state  comingBack
	next   time.Time // when stateWaiting ends
	tries  int       // since it last ran for a while, also the ones that did not get as far as a start
	output string    // the last line it printed. Not saved: nobody knows what is in it
	halt   *Halt     // it waits for a Claude sign-in; see waitsForSignIn

	ended   string    // why its program ended by itself, for a person, see Ended. Not saved either
	missing time.Time // since when it may lack messages for that reason, until it has run for a while

	// The shift from one subscription to another, see shifts.go.
	shift     *shift     // it is to hand over
	took      *took      // it goes on with the work of another one, or is about to
	about     about      // of which ticket its conversation is, and what comes after that, see anew.go
	promise   promise    // who hears how its work ends, see nobody_waits.go
	before    []earlier  // whose work that was, the last one first
	inPlaceOf []string   // the lasting IDs of those whose place it has, the last one first, see inPlaceOfLocked
	led       string     // it was the lead, and this one is it now: it only answers that one
	ends      time.Time  // then: until when
	rests     *time.Time // it waits until its subscription is fresh again
	owed      bool       // its model refused it for want of money, or a message waits for that: it hears when there is some again, see used_up.go
	chosen    *chosen    // a person chose on what it runs, see continue_with.go
	volume    string     // the one that it works in, "" for its own
	moves     moves      // from one place to another, see moves.go
	behind    string     // why it has no container of its own yet where each has one, see apart.go. Not saved

	others  []string // these people have written to it, and it does not work for them, see sharedLocked
	through []string // these people wrote to it last through Agenity itself, so that one hears the answers too

	wish wish // of the person, see last_words.go
	// reads is how far the conversation of a Claude Code was read for its answers, see claude_reads.go.
	reads *claudeReads

	method   *method   // what is known of its work, see method.go. Not saved are the next nine
	worked   time.Time // it used a tool then, as its program has said
	over     time.Time // its program said then that its turn is over
	asked    time.Time // it has asked the person something then, and they have not answered
	ownWay   string    // the message of the person after which it was told to take its own best answer, see asksNobody
	seen     int64     // so much had its screen printed when the end of its last step was looked at
	looked   bool      // that is being done
	unlooked bool      // another one worked in its folder when its last step ended, so nobody has looked at that yet
	left     []int     // these tickets are not proven, and it has heard that before its words went to the person, see all_done.go
	kept     string    // those words, until it has said others
	first    string    // and what it hears in their place

	// What it does, for the next Agenity, see goes_on.go. Only work is saved.
	work     work
	older    bool            // its row does not say what it did: an Agenity before wrote it
	turnOver time.Time       // when its program said last that its turn is over
	typed    typed           // what its program got since it runs. Not saved: that ends with it
	lasted   []time.Duration // the last steps, see PaceOf
	tellAt   time.Time       // it is not told to go on before that,
	quiet    string          // for this reason,
	asks     int             // and its tickets could not be read so often
	wasOn    string          // the account that it had before its last start

	askedBoard   time.Time // whether its ticket is handed in, see asksWhetherIn
	gives, tells bool      // somebody brings it what waits for it, or the page of its new conversation
	waitsOn      bool      // one of the former has to wait once more

	wroteTo   map[string]int // so often to each other agent, since Agenity runs
	downSince time.Time      // it was seen then that it does not run any more
	pressed   time.Time      // Agenity itself has pressed Esc in its terminal then, and no person

	// Whether the source of its model answered it since its last start, or why not; see RefusedModel.
	answered bool
	refused  string
	last     time.Time // when its model answered it last on the way through Agenity

	refusedMoney bool // the gate has passed on no call since then for want of money, and the log says so

	// Until its first start worked.
	instead  *desired // the one that was listed under its name, and is again when the start fails
	madeTeam *Team    // the team that it made

	memberships []*Membership // only while Runtime.memberships does not have them
}

// savedSpec is the JSON of a row. The tokens for git are looked up at each start,
// addresses lose their password, and of the arguments only those in keptFlags are
// kept.
type savedSpec struct {
	Agent         string          `json:"agent"`
	Team          string          `json:"team"`
	Role          Role            `json:"role"`
	Member        *MembershipRole `json:"member,omitempty"` // Role once more, none while it is no member of Team; see desiredOf
	MemberBrief   string          `json:"member_brief,omitempty"`
	MemberSince   time.Time       `json:"member_since,omitzero"`
	Named         time.Time       `json:"named,omitzero"`
	Moved         time.Time       `json:"moved,omitzero"`
	OtherTeams    []savedMember   `json:"other_teams,omitempty"`
	Out           *bool           `json:"out,omitempty"` // see desired.out, nil in a row of 0.11.0 and before
	Cwd           string          `json:"cwd,omitempty"`
	FolderAt      string          `json:"folder_at,omitempty"`
	FolderReal    string          `json:"folder_real,omitempty"`
	SystemPrompt  string          `json:"system_prompt,omitempty"`
	Skills        []string        `json:"skills,omitempty"`
	Carries       []string        `json:"carries,omitempty"`
	Because       *roleModel      `json:"because,omitempty"` // see SpawnSpec.because
	StatSheet     AgentStatSheet  `json:"stat_sheet"`
	RepoURL       string          `json:"repo_url,omitempty"`
	GitAccess     bool            `json:"git_access,omitempty"`
	GitProvider   string          `json:"git_provider,omitempty"`
	Args          []string        `json:"args,omitempty"`
	ArgsLost      bool            `json:"args_lost,omitempty"`
	NoMap         bool            `json:"no_map,omitempty"`
	For           string          `json:"for,omitempty"`   // see SpawnSpec.For, "" in a row of a version before
	Words         string          `json:"words,omitempty"` // see SpawnSpec.words
	Others        []string        `json:"others,omitempty"`
	Knows         bool            `json:"knows_the_person,omitempty"`
	Only          *[]string       `json:"only_for,omitempty"`
	ClaudeTokenID string          `json:"claude_token_id,omitempty"`
	ClaudeAccount string          `json:"claude_account,omitempty"`
	Icon          string          `json:"icon,omitempty"`
	Paused        bool            `json:"paused,omitempty"`
	Stopped       bool            `json:"stopped,omitempty"`
	Rounds        bool            `json:"rounds,omitempty"`
	Stops         int             `json:"stops,omitempty"`
	Start         string          `json:"start,omitempty"`
	TookFrom      string          `json:"took_from,omitempty"`
	StartedBy     string          `json:"started_by,omitempty"` // the ID of an agent
	Further       []string        `json:"further,omitempty"`    // those above that one
	Plan          *Plan           `json:"plan,omitempty"`
	LeadGone      string          `json:"lead_refused,omitempty"` // lead_gone, before 0098, was written after every lead
	Through       bool            `json:"through,omitempty"`      // the first person
	ThroughOf     []string        `json:"through_of,omitempty"`   // the others
	Missing       time.Time       `json:"missing,omitzero"`
	Spent         *Spent          `json:"spent,omitempty"`
	Below         *Spent          `json:"below,omitempty"`
	WorthSaid     float64         `json:"worth_said,omitempty"`
	Shift         *shift          `json:"shift,omitempty"`
	Move          *shift          `json:"move,omitempty"` // the same to another place: 0.36.0 would take it for a hand-over to the next subscription
	Took          *took           `json:"took,omitempty"`
	Before        []earlier       `json:"before,omitempty"`
	InPlaceOf     []string        `json:"in_place_of,omitempty"`
	Led           string          `json:"led,omitempty"`
	Rests         *time.Time      `json:"rests,omitempty"`
	Owed          bool            `json:"owed,omitempty"`
	Last          time.Time       `json:"last,omitzero"`
	Chosen        *chosen         `json:"chosen,omitempty"`
	Volume        string          `json:"volume,omitempty"`
	TicketRepo    *string         `json:"ticket_repo,omitempty"`
	Tickets       []Ticket        `json:"tickets,omitempty"`
	Home          string          `json:"home"`
	FolderChange  *folderChange   `json:"folder_change,omitempty"`
	Where         string          `json:"where,omitempty"`
	Far           *farRun         `json:"far,omitempty"`
	ClaudeHome    string          `json:"claude_home,omitempty"`
	Method        *method         `json:"method,omitempty"`
	Wish          *wish           `json:"wish,omitempty"`
	Moves         *moves          `json:"moves,omitempty"`
	Work          *work           `json:"work,omitempty"` // nil in a row of a version that did not note it
	About         *about          `json:"about,omitempty"`
	Promise       promise         `json:"promise,omitzero"`
	olderSwitches
}

// savedMember is a membership in a team that is not the agent's own.
type savedMember struct {
	Team  string         `json:"team"`
	Role  MembershipRole `json:"role"`
	Brief string         `json:"brief,omitempty"`
	Since time.Time      `json:"since"`
}

// keptFlags are the arguments of claude-code that are kept for the next start, and
// how many values each takes; many is one or more. Any other argument may hold a
// key, or a task that would be given once more at each start.
var keptFlags = map[string]int{
	"--add-dir": many, "--allowedTools": many, "--allowed-tools": many, "--disallowedTools": many, "--disallowed-tools": many, "--tools": many,
	"--agent": 1, "--effort": 1, "--fallback-model": 1, "--model": 1, "--permission-mode": 1,
	"--chrome": 0, "--no-chrome": 0, "--dangerously-skip-permissions": 0, "--disable-slash-commands": 0, "--ide": 0, "--strict-mcp-config": 0, "--verbose": 0,
}

const many = -1

// kept says whether args can be kept for the next start.
func kept(agent string, args []string) bool {
	if !register.IsClaude(agent) {
		return len(args) == 0
	}
	open := 0 // values that may still come
	for _, arg := range args {
		if !strings.HasPrefix(arg, "-") {
			if open == 0 {
				return false
			}
			open = min(open, 0) // one value, or many more
			continue
		}
		flag, _, joined := strings.Cut(arg, "=")
		values, known := keptFlags[flag]
		if !known || open > 0 || joined && values == 0 {
			return false
		}
		if open = values; joined {
			open = 0
		}
	}
	return open <= 0
}

// rowLocked is the row of d. The caller holds mu.
func (r *Runtime) rowLocked(d *desired) (*persistence.DesiredAgent, error) {
	s := savedSpec{
		Agent: d.spec.AgentSlug, Team: d.spec.Team, Role: d.spec.Role, Out: new(d.out),
		Cwd: d.spec.Cwd, FolderAt: d.spec.folder.at, FolderReal: d.spec.folder.real,
		SystemPrompt: d.spec.SystemPrompt, Skills: d.spec.Skills, Carries: d.spec.Carries, Because: d.spec.because, StatSheet: d.spec.StatSheet,
		RepoURL: withoutPassword(d.spec.RepoURL), GitAccess: d.spec.GitAccess, GitProvider: withoutPassword(d.spec.GitProvider),
		Args: d.spec.AgentArgs, ArgsLost: d.argsLost, NoMap: d.spec.NoMap,
		Named: d.named, Moved: d.moved,
		For: d.spec.For, Words: d.spec.words, Others: d.others, Knows: d.knows, Only: d.only, ClaudeTokenID: d.spec.ClaudeTokenID, ClaudeAccount: d.spec.ClaudeAccount,
		Icon: d.icon, Paused: d.paused, Stopped: d.stopped, Rounds: d.rounds, Stops: d.stops, Start: d.start, TookFrom: d.tookFrom, StartedBy: d.spec.startedBy, Further: d.spec.further, Plan: d.plan, LeadGone: d.leadGone, Missing: d.missing, Home: d.home, FolderChange: d.folderChange, ClaudeHome: d.claudeHome,
		TicketRepo: d.repo, Tickets: d.tickets, Method: d.method,
		Where: d.spec.Where, Far: d.far,
		Shift: d.shift, Took: d.took, Before: d.before, InPlaceOf: d.inPlaceOf, Led: d.led, Rests: d.rests, Owed: d.owed, Last: d.last, Chosen: d.chosen, Volume: d.volume, WorthSaid: d.worthSaid,
		Work: new(d.work), About: new(d.about), Promise: d.promise,
	}
	s.Through, s.ThroughOf = d.savedThrough()
	if d.spent != (Spent{}) {
		s.Spent = new(d.spent)
	}
	if d.below != (Spent{}) {
		s.Below = new(d.below)
	}
	if d.wish != (wish{}) {
		s.Wish = new(d.wish)
	}
	if d.moves != (moves{}) {
		s.Moves = new(d.moves)
	}
	if s.Shift != nil && s.Shift.To.moves() {
		s.Shift, s.Move = nil, s.Shift
	}
	if !kept(s.Agent, s.Args) {
		s.Args, s.ArgsLost = nil, true
	}
	in := d.memberships
	if r.desired[d.id] == d {
		in = r.membershipsLocked(d.spec.Name)
	}
	for _, m := range in {
		if m.TeamName == s.Team {
			s.Member, s.MemberBrief, s.MemberSince = &m.Role, m.BriefOverride, m.JoinedAt
		} else {
			s.OtherTeams = append(s.OtherTeams, savedMember{Team: m.TeamName, Role: m.Role, Brief: m.BriefOverride, Since: m.JoinedAt})
		}
	}
	b, err := json.Marshal(s)
	return &persistence.DesiredAgent{
		AgentID: d.id, Name: d.spec.Name, Spec: b, ConversationID: d.conversation,
		Attempts: d.attempts, LastError: d.lastError, CreatedAt: d.created,
	}, err
}

func desiredOf(row *persistence.DesiredAgent) (*desired, error) {
	var s savedSpec
	if err := json.Unmarshal(row.Spec, &s); err != nil {
		return nil, err
	}
	var in []*Membership
	if s.Member != nil {
		// A row can name two roles. The one of the member counts. One of before has no
		// date.
		s.Role = cmp.Or(Role(*s.Member), RoleWorker)
		if s.MemberSince.IsZero() {
			s.MemberSince = row.CreatedAt
		}
		in = append(in, &Membership{AgentName: row.Name, TeamName: s.Team, Role: MembershipRole(s.Role), BriefOverride: s.MemberBrief, JoinedAt: s.MemberSince})
	}
	for _, m := range s.OtherTeams {
		in = append(in, &Membership{AgentName: row.Name, TeamName: m.Team, Role: m.Role, BriefOverride: m.Brief, JoinedAt: m.Since})
	}
	// A person moved an agent in 0.11.0 and before: then it is a worker in the team of its
	// start, without a membership, and a member elsewhere. But one that was started without a
	// team, or by an agent, and only added to a second team can look the same, and so can one
	// that a tool moved. So it stays in all of them, and nobody loses a team by an update. The
	// old one is a membership now, which a person can remove, and the other one its own.
	if s.Out == nil && s.Member == nil && len(in) > 0 && s.StartedBy == "" && cmp.Or(s.Role, RoleWorker) == RoleWorker {
		old := &Membership{AgentName: row.Name, TeamName: s.Team, Role: MembershipRole(RoleWorker), JoinedAt: row.CreatedAt}
		s.Team = ownTeam("", false, in)
		for _, m := range in {
			if m.TeamName == s.Team {
				s.Role = Role(m.Role)
			}
		}
		in = append(in, old)
	}
	if s.Spent == nil {
		s.Spent = &Spent{}
	}
	if s.Below == nil {
		s.Below = &Spent{}
	}
	if s.Wish == nil {
		s.Wish = &wish{}
	}
	if s.About == nil { // it goes on as it does, and the next ticket begins a conversation
		s.About = &about{Turns: shortTalk + 1}
		if len(s.Tickets) > 0 {
			s.About.Ticket = s.Tickets[len(s.Tickets)-1]
		}
	}
	older := s.Work == nil
	if older {
		s.Work = &work{}
	}
	d := &desired{
		work: *s.Work, older: older, about: *s.About, promise: s.Promise,
		memberships: in, plan: s.Plan, far: s.Far, leadGone: s.LeadGone, through: s.throughOf(), others: s.Others, knows: s.Knows, only: s.Only, missing: s.Missing, spent: *s.Spent, below: *s.Below, worthSaid: s.WorthSaid,
		id: row.AgentID, conversation: row.ConversationID, start: s.Start, tookFrom: s.TookFrom, attempts: row.Attempts, stops: s.Stops, lastError: row.LastError,
		repo: s.TicketRepo, tickets: s.Tickets, method: s.Method, wish: *s.Wish,
		shift: cmp.Or(s.Shift, s.Move), took: s.Took, before: s.Before, inPlaceOf: s.InPlaceOf, led: s.Led, rests: s.Rests, owed: s.Owed, last: s.Last, chosen: s.Chosen, volume: s.Volume,
		created: row.CreatedAt, named: s.Named, moved: s.Moved, icon: s.Icon, paused: s.Paused, stopped: s.Stopped, rounds: s.Rounds, home: s.Home, folderChange: s.FolderChange, claudeHome: s.ClaudeHome, argsLost: s.ArgsLost, out: s.Out != nil && *s.Out,
		spec: SpawnSpec{
			Name: row.Name, AgentSlug: s.Agent, Team: s.Team, Role: s.Role,
			Cwd: s.Cwd, folder: folder{at: s.FolderAt, real: s.FolderReal},
			SystemPrompt: s.SystemPrompt, Skills: s.Skills, Carries: s.Carries, because: s.Because, StatSheet: s.StatSheet,
			RepoURL: s.RepoURL, GitAccess: s.GitAccess, GitProvider: s.GitProvider,
			AgentArgs: s.Args, NoMap: s.NoMap || s.NoGraphify,
			For: s.For, words: s.Words, ClaudeTokenID: s.ClaudeTokenID, ClaudeAccount: s.ClaudeAccount,
			startedBy: s.StartedBy, further: s.Further, Where: s.Where,
		},
	}
	if d.last.IsZero() && d.spent.Calls > 0 { // an Agenity before did not note it, so nothing from then counts as without an answer
		d.last = time.Now().UTC()
	}
	if s.Moves != nil {
		d.moves = *s.Moves
	}
	d.limitsOfBefore()
	return d, nil
}

// withoutPassword is the address of a repository without what signs somebody in. The
// ID of a git server, such as "forge:https://…", holds one too.
func withoutPassword(address string) string {
	address = WithoutUser(address)
	if i := strings.IndexAny(address, "?#"); i >= 0 && strings.Contains(address, "://") {
		return address[:i]
	}
	return address
}

// ErrNotSaved is the error when what should run could not be written, for example
// because the disk is full.
var ErrNotSaved = errors.New("Agenity could not save this")

// saveLocked writes the row of d and removes the ones of others, in one step.
// The caller holds mu, so of two changes the later one stays. While that does not
// work, the next daemon would do what it did before the change: an event says so,
// and whoever stopped an agent gets the error.
func (r *Runtime) saveLocked(d *desired, remove ...*desired) error {
	c := changed{gone: remove}
	if d != nil {
		c.agents = []*desired{d}
	}
	return r.changeLocked(c)
}

// changed is what somebody changed in one step.
type changed struct {
	agents, gone []*desired
	teams        []*Team
	goneTeams    []string
}

// unsaved names the rows that are not as they are here, because a change of them
// could not be written.
type unsaved struct {
	agents, teams map[string]bool // by ID, by name
}

// changeLocked is saveLocked for a change of several agents or of teams. An agent
// that is gone is in no team any more.
func (r *Runtime) changeLocked(c changed) error {
	if r.unsaved.agents == nil {
		r.unsaved = unsaved{agents: map[string]bool{}, teams: map[string]bool{}}
	}
	for _, gone := range c.gone {
		c.agents = append(c.agents, r.withoutLeadLocked(gone)...)
	}
	for _, d := range c.agents {
		if !d.spec.itself { // the daemon starts it anew each time
			r.unsaved.agents[d.id] = true
		}
	}
	for _, gone := range c.gone {
		if r.desired[gone.id] != nil {
			r.isGoneLocked(gone.spec.Name)
		}
		delete(r.desired, gone.id)
		if r.wantedLocked(gone.spec.Name) == nil {
			gone.memberships = r.takeMembershipsLocked(gone.spec.Name)
		}
		if !gone.spec.itself {
			r.unsaved.agents[gone.id] = true
		}
	}
	for _, t := range c.teams {
		r.unsaved.teams[t.Name] = true
		c.goneTeams = append(c.goneTeams, t.Name)
	}
	for _, name := range c.goneTeams {
		r.unsaved.teams[name] = true
	}
	err := r.saveUnsavedLocked()
	var names []string
	for _, d := range append(c.agents, c.gone...) {
		if r.unsaved.agents[d.id] {
			names = append(names, d.spec.Name)
		}
	}
	for _, name := range c.goneTeams {
		if r.unsaved.teams[name] {
			names = append(names, "the team "+name)
		}
	}
	if len(names) == 0 {
		return nil // or a row of somebody else, and that was told when it changed
	}
	msg := fmt.Sprintf("a change of %s could not be saved: %v. The next change saves what is so then; when Agenity ends before that, its next start does not know it",
		strings.Join(names, " and "), err)
	fmt.Fprintf(os.Stderr, "[chepherd-desired] %s\n", msg)
	r.RecordEvent(Event{Kind: "agent_not_saved", Actor: "runtime", Body: msg})
	return fmt.Errorf("%w: %v", ErrNotSaved, err)
}

// saveUnsavedLocked writes what is not saved, in one step and as it is now: the row
// of one that is not here any more goes. A row that cannot be made stays unsaved, and
// the others are written.
func (r *Runtime) saveUnsavedLocked() error {
	if r.desiredRepo == nil { // this daemon saves nothing
		r.unsaved = unsaved{}
	}
	if len(r.unsaved.agents)+len(r.unsaved.teams) == 0 {
		return nil
	}
	rows := map[string]*desired{}
	for _, d := range r.desired {
		if d.instead != nil && d.attempts == 0 { // until it starts, the other one has the row
			d = d.instead
		}
		rows[d.id] = d
	}
	var change persistence.DesiredChange
	var wrong error
	left := unsaved{agents: map[string]bool{}, teams: map[string]bool{}}
	for id := range r.unsaved.agents {
		if rows[id] == nil {
			change.RemoveAgents = append(change.RemoveAgents, id)
			continue
		}
		if rows[id].unread { // what nobody could read stays, for one that can
			continue
		}
		row, err := r.rowLocked(rows[id])
		if err != nil {
			wrong, left.agents[id] = errors.Join(wrong, err), true
			continue
		}
		change.SaveAgents = append(change.SaveAgents, row)
	}
	for name := range r.unsaved.teams {
		if t := r.teams[name]; t != nil {
			change.SaveTeams = append(change.SaveTeams, r.teamRow(t))
		} else {
			change.RemoveTeams = append(change.RemoveTeams, name)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := r.desiredRepo.Change(ctx, change); err != nil {
		return errors.Join(wrong, err)
	}
	r.unsaved = left
	if r.sharedHome() { // else the note goes with the home
		for _, id := range change.RemoveAgents {
			go func() { // everybody waits for the lock
				_ = os.Remove(filepath.Join(r.stateDir, "talks", id))
				_ = os.Remove(filepath.Join(r.stateDir, "talks", id+useEnds))
			}()
		}
	}
	return wrong
}

// everybodyLocked are the wanted agents, and the ones that are listed again when the
// start of another one with their name fails. The caller holds mu.
func (r *Runtime) everybodyLocked() []*desired {
	all := slices.Collect(maps.Values(r.desired))
	for _, d := range all {
		if d.instead != nil {
			all = append(all, d.instead)
		}
	}
	return all
}

// wantedLocked is the wanted agent called name, or nil. The caller holds mu.
func (r *Runtime) wantedLocked(name string) *desired {
	for _, d := range r.desired {
		if d.spec.Name == name {
			return d
		}
	}
	return nil
}

// keepLocked saves what somebody changed on an agent that runs. The caller holds mu.
func (r *Runtime) keepLocked(info *SessionInfo) {
	d := r.desired[info.AgentID]
	if d == nil {
		return
	}
	d.spec.Name, d.spec.Team, d.spec.Role = info.Name, info.Team, info.Role
	d.spec.SystemPrompt, d.icon, d.paused = info.SystemPrompt, info.Icon, info.Paused
	_ = r.saveLocked(d)
}

// membershipsLocked are the ones of the agent called name, by team.
func (r *Runtime) membershipsLocked(name string) (all []*Membership) {
	for _, m := range r.memberships {
		if m.AgentName == name {
			all = append(all, m)
		}
	}
	slices.SortFunc(all, func(a, b *Membership) int { return strings.Compare(a.TeamName, b.TeamName) })
	return all
}

// takeMembershipsLocked takes the agent called name out of its teams, and returns
// what it was there.
func (r *Runtime) takeMembershipsLocked(name string) []*Membership {
	all := r.membershipsLocked(name)
	for _, m := range all {
		delete(r.memberships, m.key())
	}
	return all
}

// giveMembershipsLocked puts d in the teams that it was in.
func (r *Runtime) giveMembershipsLocked(d *desired) {
	for _, m := range d.memberships {
		r.memberships[m.key()] = m
	}
	d.memberships = nil
}

// loadTeamsLocked takes over the teams that were saved, and puts the wanted agents in
// theirs. A team without a row is from a version that saved none, or from one that
// did not know this table.
func (r *Runtime) loadTeamsLocked(rows []*persistence.Team) {
	for _, row := range rows {
		t := &Team{Name: row.Name, CanonPath: row.CanonPath, Topology: Topology(row.Topology), CreatedAt: row.CreatedAt}
		if row.PausedAt != 0 {
			t.Paused = &Pause{By: row.PausedBy, Since: time.UnixMilli(row.PausedAt).UTC()}
		}
		if !filepath.IsAbs(t.CanonPath) {
			t.CanonPath = filepath.Join(r.stateDir, t.CanonPath)
		}
		r.teams[t.Name] = t
	}
	var c changed
	for _, d := range r.desired {
		r.giveMembershipsLocked(d)
	}
	for _, m := range r.memberships {
		if r.teams[m.TeamName] == nil {
			c.teams = append(c.teams, r.newTeamLocked(m.TeamName, "", ""))
		}
	}
	_ = r.changeLocked(c)
}

// newTeamLocked makes a team. The caller saves it.
func (r *Runtime) newTeamLocked(name, canonPath string, topology Topology) *Team {
	t := &Team{Name: name, CanonPath: canonPath, Topology: topology, CreatedAt: time.Now().UTC()}
	if t.CanonPath == "" {
		t.CanonPath = r.teamTextPathLocked(name)
	}
	if t.Topology == "" {
		t.Topology = TopologyHub
	}
	r.teams[name] = t
	return t
}

// teamRow is the row of a team. The state folder can be moved, so a path in it is
// saved as one in it.
func (r *Runtime) teamRow(t *Team) *persistence.Team {
	path := t.CanonPath
	if in, err := filepath.Rel(r.stateDir, path); err == nil && filepath.IsLocal(in) {
		path = in
	}
	row := &persistence.Team{Name: t.Name, Topology: string(t.Topology), CanonPath: path, CreatedAt: t.CreatedAt}
	if t.Paused != nil {
		row.PausedBy, row.PausedAt = t.Paused.By, t.Paused.Since.UnixMilli()
	}
	return row
}

// errStopping is the error of a start while the daemon ends.
var errStopping = errors.New("Agenity is being stopped and starts no agent")

// reserve takes the name of spec for one start, so that nobody else starts an
// agent under it (#647), and returns what is wanted: spec.desired when an agent
// is started again, else a new one. Shutdown waits until r.starts.Done.
func (r *Runtime) reserve(spec SpawnSpec) (*desired, error) {
	m := r.memoryNow()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopping {
		return nil, errStopping
	}
	if id, taken := r.byName[spec.Name]; taken && id == spawnPendingSentinel {
		return nil, fmt.Errorf("name %q spawn already in progress", spec.Name)
	} else if taken {
		return nil, fmt.Errorf("the name %q is taken. Choose another one", spec.Name)
	}
	if err := r.notLetInLocked(spec); err != nil {
		return nil, err
	}
	if no := r.couldReadLocked(spec); no != nil {
		return nil, no
	}
	d := spec.desired
	if d == nil {
		if err := r.planAllowsLocked(spec); err != nil {
			return nil, err
		}
		if spec.needsRoom() {
			if no := r.noMemoryLocked(m, spec.AgentSlug, 1, nil); no != nil && !(spec.Anyway && no.Anyway) {
				return nil, no
			}
		}
		if !spec.itself && spec.seat == nil {
			if err := r.worksInLocked(spec.Team, spec.For); err != nil {
				return nil, err
			}
		}
		var instead *desired
		var named, moved time.Time
		if old := r.wantedLocked(spec.Name); old != nil {
			if old.spec.Team == spec.Team && (spec.Team != "" || old.spec.For == spec.For) { // it goes on under the name
				named, moved = old.nameSince(), old.moved
			}
			switch {
			case !r.fallsTo(homeKey(old.home), []string{old.spec.Team}, true, spec.Team, r.decides(spec)...): // it is an agent of others, and what it does is not said
				return nil, fmt.Errorf("the name %q is taken. Choose another one", spec.Name)
			case r.restarting[spec.Name]:
				return nil, r.busyLocked(spec.Name)
			case old.stopped:
				return nil, fmt.Errorf("the name %q is taken by an agent that is stopped. Start that one, or delete it first", spec.Name)
			case old.state != stateOff && old.state != stateRuns:
				return nil, fmt.Errorf("the name %q is taken by an agent that is to come back (%s). Start that one, or delete it first", spec.Name, old.state)
			case old.state == stateRuns: // it has just ended by itself
				_ = r.saveLocked(nil, old)
				old = nil
			default:
				r.isGoneLocked(old.spec.Name)
				delete(r.desired, old.id) // its row goes when the new one has its own
				old.memberships = r.takeMembershipsLocked(old.spec.Name)
			}
			instead = old
		}
		d = &desired{id: uuid.NewString(), spec: spec, created: time.Now().UTC(), named: named, moved: moved, instead: instead, moves: moves{Stays: spec.Stays}, only: spec.only}
		if spec.itself && spec.seat == nil {
			d.id = itselfID
		}
		if instead != nil && !slices.ContainsFunc(r.everybodyLocked(), func(o *desired) bool { return o.home == instead.home }) {
			d.home = instead.home // also when it is not named after it
		}
		d.place = r.placeLocked(d)
		if r.ending[d.place] {
			if instead != nil {
				r.desired[instead.id] = instead
				r.giveMembershipsLocked(instead)
			}
			return nil, fmt.Errorf("the last agent called %q is still being stopped; %w", spec.Name, ErrBusy)
		}
		d.home = cmp.Or(d.home, d.place)
		if !spec.itself && spec.seat == nil && spec.Team != trialTeam {
			r.nowHas(spec.Team, spec.For, homeKey(d.home))
		}
		d.spec.ByPerson, d.spec.Anyway, d.spec.Lets, d.spec.account = false, false, false, ""
		if spec.Goal != "" {
			d.plan, d.spec.Goal = &Plan{Goal: spec.Goal, Named: Named{USD: spec.named}}, ""
		}
		if r.desired == nil {
			r.desired = map[string]*desired{}
		}
		r.desired[d.id] = d
		r.gaveLocked(spec.startedBy, d, d.created)
		if spec.Member {
			m := &Membership{AgentName: spec.Name, TeamName: spec.Team, Role: MembershipRole(spec.Role), BriefOverride: spec.MemberBrief, JoinedAt: d.created}
			r.memberships[m.key()] = m
			if r.teams[spec.Team] == nil {
				d.madeTeam = r.newTeamLocked(spec.Team, "", "")
			}
		}
	} else if r.desired[d.id] != d {
		return nil, fmt.Errorf("somebody stopped %q", spec.Name)
	} else if d.place == "" {
		d.place = r.placeLocked(d)
	}
	r.byName[spec.Name] = spawnPendingSentinel
	r.starts.Add(1)
	return d, nil
}

// placeLocked is the name of the container of d and of its folders in agents/ and
// sessions/. An agent keeps those when somebody renames it, and a new one can get its old
// name: then the new one has a number behind it. With the same container the engine would end
// the agent that was renamed. Before 0.12.2 two such agents got one home. They keep it,
// because both have their conversations there.
//
// An agent that is gone leaves its home for the next one of its name in the same project, see
// goesTo. In a folder with a number a file says which name that is.
func (r *Runtime) placeLocked(d *desired) string {
	taken := map[string]bool{}
	for _, other := range r.everybodyLocked() {
		if other != d && other != d.instead {
			taken[other.place] = true
			taken[other.home] = taken[other.home] || d.home == ""
		}
	}
	name := cmp.Or(d.home, d.spec.Name)
	place := name
	if d.home == "" {
		if own := r.ownHomeLocked(name, taken, d.spec); own != "" {
			return own
		}
	}
	for n := 2; ; n++ {
		if !taken[place] && (d.home != "" || r.homeGoesTo(place, d.spec)) {
			if place == name || d.home != "" {
				return place
			}
			file := r.whose(place)
			of, _ := os.ReadFile(file)
			if _, err := os.Lstat(filepath.Dir(file)); err != nil || string(of) == name {
				err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, []byte(name), 0o600))
				if err != nil {
					fmt.Fprintf(os.Stderr, "[agenity] the next agent %q does not find the home of this one, %s: %v\n", name, filepath.Dir(file), err)
				}
				return place
			}
		}
		place = fmt.Sprintf("%s-%d", name, n)
	}
}

// whose is the file with the name of the agent that has this place.
func (r *Runtime) whose(place string) string {
	return filepath.Join(r.stateDir, "agents", place, "name")
}

// giveBack ends a start that failed. Whoever started an agent for the first time
// is told so at once, and it is not wanted. One that it was to replace is listed
// again.
func (r *Runtime) giveBack(name, session string, d *desired, first bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.endCredentialLocked(session)
	if r.byName[name] == spawnPendingSentinel {
		delete(r.byName, name)
	}
	if !first || r.desired[d.id] != d {
		return
	}
	c := changed{gone: []*desired{d}}
	r.isGoneLocked(name)
	delete(r.desired, d.id)
	r.takeMembershipsLocked(name)
	if d.instead != nil {
		r.desired[d.instead.id] = d.instead
		r.giveMembershipsLocked(d.instead)
		c.agents = []*desired{d.instead}
	}
	if t := d.madeTeam; t != nil && !r.usedLocked(t.Name) {
		delete(r.teams, t.Name)
		c.goneTeams = []string{t.Name}
	}
	_ = r.changeLocked(c)
}

// arrangedLocked is told that somebody asks for a team or changes it. Then it stays,
// also when the start fails that made it.
func (r *Runtime) arrangedLocked(t *Team) {
	for _, d := range r.desired {
		if t != nil && d.madeTeam == t {
			d.madeTeam = nil
			_ = r.changeLocked(changed{teams: []*Team{t}})
		}
	}
}

// usedLocked says whether anybody is in a team, or belongs to it.
func (r *Runtime) usedLocked(team string) bool {
	for _, m := range r.memberships {
		if m.TeamName == team {
			return true
		}
	}
	return slices.ContainsFunc(r.everybodyLocked(), func(d *desired) bool { return d.spec.Team == team })
}

var errTwoOnOne = errors.New("another agent has this conversation")

// willStart counts a start and saves what it begins with, before the process is
// there: when the start takes the daemon with it, the next one knows. No two
// agents go on with one conversation.
func (r *Runtime) willStart(d *desired, t talk) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if other := r.talksLocked(t.id, d); other != nil {
		what := "Hand it over, or stop or remove that agent first"
		switch { // a handoff that was not saved
		case d.tookFrom == other.id:
			what = "It handed the conversation over to this one, and Agenity could not save that. Remove " + strconv.Quote(other.spec.Name)
		case other.tookFrom == d.id:
			what = "It took the conversation over from this one, and Agenity could not save that. Remove " + strconv.Quote(d.spec.Name)
		}
		return fmt.Errorf("%w: %q. %s", errTwoOnOne, other.spec.Name, what)
	}
	d.attempts++
	d.conversation, d.start, d.spec.AgentArgs = t.id, t.start, t.keep
	c := changed{agents: []*desired{d}}
	if d.instead != nil {
		c.gone = []*desired{d.instead}
	}
	if d.madeTeam != nil {
		c.teams = []*Team{d.madeTeam}
	}
	_ = r.changeLocked(c)
	return nil
}

// talksLocked is the wanted agent other than but that has a conversation, or nil.
// Two have one when a handoff could not be saved. The caller holds mu.
func (r *Runtime) talksLocked(conversation string, but *desired) *desired {
	for _, d := range r.desired {
		if conversation != "" && d != but && d.conversation == conversation {
			return d
		}
	}
	return nil
}

// InConversation says whether an agent that runs or is to run has a conversation.
func (r *Runtime) InConversation(id string) bool {
	r.followTalks()
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.talksLocked(id, nil) != nil
}

// startedLocked notes that d runs in the session, and forgets its earlier starts once
// it has run for a while. The caller holds mu.
func (r *Runtime) startedLocked(d *desired, info *SessionInfo) {
	d.state, d.lastError, d.output, d.ended, d.halt, d.instead, d.madeTeam, d.answered, d.refused = stateRuns, "", "", "", nil, nil, nil, false, ""
	d.spec.ClaudeTokenID, d.spec.ClaudeAccount = info.ClaudeTokenID, info.ClaudeAccount
	if d.work.Cut == nil { // else goOn tells it, and the person
		d.folderIsTold()
	}
	_ = r.saveLocked(d)
	id := info.ID
	time.AfterFunc(r.pace.steady, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if now := r.info[id]; now != nil && !now.Exited {
			d.attempts, d.stops, d.tries, d.missing = 0, 0, 0, time.Time{}
			_ = r.saveLocked(d)
		}
	})
}

// agentRecord is the Agent of d: the one it had, else a new one with its ID.
func (r *Runtime) agentRecord(d *desired, spec SpawnSpec) *agententity.Agent {
	id, err := uuid.Parse(d.id)
	if err == nil {
		if ag, err := r.agentRegistry.Get(id); err == nil && ag != nil {
			return ag
		}
	}
	ag := agententity.New(spec.AgentSlug, spec.Name, "")
	if err == nil {
		ag.ID, ag.PVCHandle = id, agententity.PVCName(id)
	}
	if err := r.agentRegistry.Save(ag); err != nil {
		fmt.Fprintf(os.Stderr, "runtime: agent registry save %s: %v\n", spec.Name, err)
	}
	return ag
}

// ─── the conversation ────────────────────────────────────────────

// talk is what a start does about the conversation.
type talk struct {
	id    string   // "" when none is known
	start string   // names this start; see followTalks
	args  []string // the arguments of the agent, with the ones for the conversation
	keep  []string // the same without them, for the next start
	goes  bool     // it goes on with an earlier one
	note  string   // why not, for the person
}

// conversation is what the next start of d does about it. home is where claude-code has it,
// see Runtime.claudeHome. again says that the
// agent ran before and should go on. claude-code gets the ID of a new
// conversation from us, so that it is known from the start. An agent that got no
// message yet has none that could go on: claude-code writes it with the first one.
func (r *Runtime) conversation(d *desired, home string, again bool) (talk, error) {
	args := d.spec.AgentArgs
	if signerFor(d.spec.AgentSlug) == codexSigns {
		return codexTalk(d, home, again), nil
	}
	if !register.IsClaude(d.spec.AgentSlug) {
		t := talk{args: args, keep: args}
		if again {
			t.note = "It began anew: only agents on Claude Code and Codex go on with their conversation."
		}
		return t, nil
	}
	start, again := uuid.NewString(), again && !d.spec.itself
	asked, keep, own := conversationIn(args)
	if own {
		return talk{id: asked, start: start, args: args, keep: keep, goes: true}, nil
	}
	t := talk{id: d.conversation, start: start, keep: args}
	flag, path := "--session-id", ""
	if again && t.id != "" {
		var err error
		if path, err = r.transcript(home, t.id, d.spec.Cwd, d.spec.folder); err != nil {
			return talk{}, err
		}
	}
	switch {
	case !again || t.id == "":
		t.id = uuid.NewString()
		if again {
			t.note = "It began anew: its earlier conversation is not known."
		}
	case path == "":
		t.note = "It began anew: nothing of an earlier conversation was found."
	default:
		flag, t.goes = "--resume", true
		if !kept(d.spec.AgentSlug, args) { // a task among them would go into the conversation
			t.keep, t.note = nil, "It goes on without the arguments it was started with."
		}
	}
	t.args = append(slices.Clone(t.keep), flag, t.id)
	return t, nil
}

// agentHome is where the home of an agent in a container lies.
func agentHome(name, stateDir string) string {
	return filepath.Join(stateDir, "agents", name, "home")
}

// talkNotes is the folder in which the agent with this home notes its conversation,
// and the same folder as the agent sees it.
func (r *Runtime) talkNotes(home string) (dir, seen string, err error) {
	if r.sharedHome() { // the home is the person's own
		dir, err = filepath.Abs(filepath.Join(r.stateDir, "talks"))
		return dir, dir, err
	}
	return filepath.Join(home, ".agenity"), "/home/agent/.agenity", nil
}

// notesTalk are the arguments with which claude-code notes its conversation, at the
// start and whenever it goes on in another one, as after /clear. The note is a link
// that leads nowhere, "start/conversation", so nobody has to open a file of an
// agent. No settings file changes, and a claude that the agent starts by itself does
// not get them.
func (r *Runtime) notesTalk(d *desired, t talk, home string) []string {
	if slices.ContainsFunc(t.args, func(arg string) bool { return arg == "--settings" || strings.HasPrefix(arg, "--settings=") }) {
		return nil // it takes one
	}
	_, dir, err := r.talkNotes(home)
	if err != nil {
		return nil
	}
	command := `id=$(sed -n 's/.*"session_id" *: *"\([0-9a-fA-F-]*\)".*/\1/p'); umask 022; ` +
		`[ -n "$id" ] && mkdir -p ` + quoted(dir) + ` && ln -sfn ` + t.start + `/"$id" ` + quoted(filepath.Join(dir, d.id)) + `; exit 0`
	hooks := map[string]any{"SessionStart": []any{
		// The next message waits for the note. Without one Agenity does not know the
		// conversation, so a machine that is busy gets the time.
		map[string]any{"hooks": []any{map[string]any{"type": "command", "command": command, "timeout": 60}}},
	}}
	if last := r.lastWordsHook(); last != nil {
		hooks["Stop"], hooks["UserPromptSubmit"] = last, hearsHook()
		if d.spec.itself { // of the others the daemon reads it in their conversation, see agent_halt.go
			hooks["StopFailure"] = refusedHook()
		}
	}
	settings, _ := json.Marshal(map[string]any{"hooks": hooks})
	return []string{"--settings", string(settings)}
}

// followTalks reads the notes. An agent can write anything there. So a note counts
// only when it is from the last start of this agent, and not when another agent has
// the conversation; and it only names one, which is looked for where the
// conversations of this agent are.
func (r *Runtime) followTalks() { r.takeTalks(r.readTalks()) }

type talkNote struct {
	d                 *desired
	home, start, talk string
}

func (r *Runtime) readTalks() (notes []*talkNote) {
	r.mu.Lock()
	for _, d := range r.desired {
		if d.start != "" {
			notes = append(notes, &talkNote{d: d, home: d.home, start: d.start})
		}
	}
	r.mu.Unlock()
	for _, n := range notes {
		dir, _, err := r.talkNotes(agentHome(n.home, r.stateDir)) // that makes no folder
		if err != nil {
			continue
		}
		at, err := r.follow(filepath.Join(dir, n.d.id))
		if err != nil || filepath.Base(filepath.Dir(at)) != n.start {
			continue
		}
		if id, err := uuid.Parse(filepath.Base(at)); err == nil {
			n.talk = id.String()
		}
	}
	return notes
}

func (r *Runtime) takeTalks(notes []*talkNote) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var c changed
	for range notes { // a conversation may be free only once the note of its last agent counted
		before := len(c.agents)
		for _, n := range notes {
			if n.talk == "" || r.desired[n.d.id] != n.d || n.d.start != n.start || r.talksLocked(n.talk, n.d) != nil {
				continue
			}
			if info := r.info[r.byName[n.d.spec.Name]]; info != nil {
				info.ClaudeUUID = n.talk
			}
			if n.d.conversation != n.talk {
				n.d.conversation = n.talk
				c.agents = append(c.agents, n.d)
			}
		}
		if len(c.agents) == before {
			break
		}
	}
	if c.agents != nil {
		_ = r.changeLocked(c)
	}
}

// refused says whether claude-code printed that it cannot go on with the
// conversation, or cannot begin one with this ID. The sentence has to name the ID: an
// earlier conversation is on the screen too, and it can hold any text.
func refused(output, id string) bool {
	text := strings.Join(strings.Fields(printed(output)), "") // a narrow terminal breaks the line
	return id != "" && (strings.Contains(text, "NoconversationfoundwithsessionID:"+id) ||
		strings.Contains(text, "SessionID"+id+"isalreadyinuse"))
}

// conversationIn is the conversation that a person asked for in the arguments,
// "" when it cannot be told which that is, and the arguments without it.
func conversationIn(args []string) (id string, rest []string, asked bool) {
	copied := false
	for i := 0; i < len(args); i++ {
		flag, value, joined := strings.Cut(args[i], "=")
		switch flag {
		case "--continue", "-c":
			asked = true
		case "--fork-session":
			asked, copied = true, true
		case "--resume", "-r", "--session-id":
			asked = true
			if !joined && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				value = args[i]
			}
			if parsed, err := uuid.Parse(value); err == nil {
				id = parsed.String()
			}
		default:
			rest = append(rest, args[i])
		}
	}
	if copied {
		id = ""
	}
	return id, rest, asked
}

// projectDir is the folder in which claude-code keeps the conversations of dir.
func projectDir(dir string) string {
	return strings.Map(func(c rune) rune {
		if c < unicode.MaxASCII && (unicode.IsLetter(c) || unicode.IsDigit(c)) {
			return c
		}
		return '-'
	}, dir)
}

// talkDirs are where claude-code keeps the conversations of an agent that runs in
// cwd: named after the path that it sees, or after the real one when that differs.
func talkDirs(home, cwd string, f folder) []string {
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	if cwd == "" { // then it runs where the daemon does
		cwd, _ = os.Getwd()
	}
	projects := filepath.Join(home, ".claude", "projects")
	dirs := []string{filepath.Join(projects, projectDir(cwd))}
	if rel, err := filepath.Rel(f.at, cwd); err == nil && f.real != f.at && inside(cwd, f.at) {
		dirs = append(dirs, filepath.Join(projects, projectDir(filepath.Join(f.real, rel))))
	}
	return dirs
}

// transcript is the file of a conversation of an agent in cwd, or "". The error
// says that nobody knows whether there is one.
func (r *Runtime) transcript(home, id, cwd string, f folder) (string, error) {
	dirs := talkDirs(home, cwd, f)
	projects := filepath.Dir(dirs[0])
	all, err := r.ReadDir(projects) // it shortens long names in a way of its own
	closed := errors.Is(err, fs.ErrPermission)
	for _, dir := range all {
		if dir.IsDir() {
			dirs = append(dirs, filepath.Join(projects, dir.Name()))
		}
	}
	for _, dir := range dirs {
		path := filepath.Join(dir, id+".jsonl")
		err := r.isFile(path)
		if err == nil {
			return path, nil
		}
		closed = closed || errors.Is(err, fs.ErrPermission)
	}
	if engine := r.engine(); closed && engine != nil && engine.Ways().Inside != nil {
		// Its home did not come back to the person (takeBack). An agent that began anew
		// now would leave its conversation behind.
		return "", fmt.Errorf("its conversation: %s cannot be read: %w", projects, fs.ErrPermission)
	}
	return "", nil
}

// copyTalk copies a conversation from one home to the other. In one step: an earlier
// copy stays whole when a later one fails.
func (r *Runtime) copyTalk(from, to string) error {
	if from == to {
		return nil // two agents of the person's home, or of one account; see claudeHome
	}
	return r.copyFile(from, to, mostOfATalk, 0o700, 0o600)
}

// isFile is nil when path is a file with something in it.
func (r *Runtime) isFile(path string) error {
	f, err := r.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	is, err := f.Stat()
	if err == nil && (!is.Mode().IsRegular() || is.Size() == 0) {
		err = fmt.Errorf("%s has nothing to read", path)
	}
	return err
}
