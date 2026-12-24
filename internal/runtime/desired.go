package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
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
)

// The agents that should be running (#769).
//
// An agent that somebody started is wanted until somebody stops it, or until it
// ends by itself with code 0. That is kept apart from what runs: info and the
// sessions table follow the processes, desired and its table follow what people
// and agents asked for. When the daemon ends, crashes or is killed it changes
// nothing here, and the next one starts what is wanted (come_back.go).

// desired is one agent that is wanted. mu guards all of it.
type desired struct {
	id           string // of the Agent; it stays when the session changes
	spec         SpawnSpec
	member       *MembershipRole // its role as a member of its own team, nil while it is none
	conversation string          // claude-code's ID of it, "" when none is known
	tookFrom     string          // the ID of the agent that handed it over
	rounds       bool            // it looks after its team by itself; see BootstrapShepherd
	icon         string
	paused       bool
	home         string // the name whose home it has: a rename does not move the home
	created      time.Time
	argsLost     bool // see savedSpec

	attempts  int // starts since it last ran for a while; counted before each start
	stops     int // since then: how often Agenity was told to stop before that
	lastError string

	// While it does not run.
	state  comingBack
	next   time.Time // when stateWaiting ends
	tries  int       // since it last ran for a while, also the ones that did not get as far as a start
	output string    // the last line it printed. Not saved: nobody knows what is in it

	instead *desired // until its first start worked: the one that was listed under its name
}

// savedSpec is the JSON of a row. The tokens for git are looked up at each start,
// addresses lose their password, and of the arguments only those in keptFlags are
// kept.
type savedSpec struct {
	Agent         string          `json:"agent"`
	Team          string          `json:"team"`
	Role          Role            `json:"role"`
	Member        *MembershipRole `json:"member,omitempty"`
	Cwd           string          `json:"cwd,omitempty"`
	FolderAt      string          `json:"folder_at,omitempty"`
	FolderReal    string          `json:"folder_real,omitempty"`
	SystemPrompt  string          `json:"system_prompt,omitempty"`
	StatSheet     AgentStatSheet  `json:"stat_sheet"`
	RepoURL       string          `json:"repo_url,omitempty"`
	GitAccess     bool            `json:"git_access,omitempty"`
	GitProvider   string          `json:"git_provider,omitempty"`
	Args          []string        `json:"args,omitempty"`
	ArgsLost      bool            `json:"args_lost,omitempty"`
	NoGraphify    bool            `json:"no_graphify,omitempty"`
	ClaudeTokenID string          `json:"claude_token_id,omitempty"`
	ClaudeAccount string          `json:"claude_account,omitempty"`
	Icon          string          `json:"icon,omitempty"`
	Paused        bool            `json:"paused,omitempty"`
	Rounds        bool            `json:"rounds,omitempty"`
	Stops         int             `json:"stops,omitempty"`
	TookFrom      string          `json:"took_from,omitempty"`
	Home          string          `json:"home"`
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
	if agent != "claude-code" {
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

func (d *desired) row() (*persistence.DesiredAgent, error) {
	s := savedSpec{
		Agent: d.spec.AgentSlug, Team: d.spec.Team, Role: d.spec.Role, Member: d.member,
		Cwd: d.spec.Cwd, FolderAt: d.spec.folder.at, FolderReal: d.spec.folder.real,
		SystemPrompt: d.spec.SystemPrompt, StatSheet: d.spec.StatSheet,
		RepoURL: withoutPassword(d.spec.RepoURL), GitAccess: d.spec.GitAccess, GitProvider: withoutPassword(d.spec.GitProvider),
		Args: d.spec.AgentArgs, ArgsLost: d.argsLost, NoGraphify: d.spec.DisableGraphify,
		ClaudeTokenID: d.spec.ClaudeTokenID, ClaudeAccount: d.spec.ClaudeAccount,
		Icon: d.icon, Paused: d.paused, Rounds: d.rounds, Stops: d.stops, TookFrom: d.tookFrom, Home: d.home,
	}
	if !kept(s.Agent, s.Args) {
		s.Args, s.ArgsLost = nil, true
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
	return &desired{
		id: row.AgentID, conversation: row.ConversationID, tookFrom: s.TookFrom, attempts: row.Attempts, stops: s.Stops, lastError: row.LastError, member: s.Member,
		created: row.CreatedAt, icon: s.Icon, paused: s.Paused, rounds: s.Rounds, home: s.Home, argsLost: s.ArgsLost,
		spec: SpawnSpec{
			Name: row.Name, AgentSlug: s.Agent, Team: s.Team, Role: s.Role,
			Cwd: s.Cwd, folder: folder{at: s.FolderAt, real: s.FolderReal},
			SystemPrompt: s.SystemPrompt, StatSheet: s.StatSheet,
			RepoURL: s.RepoURL, GitAccess: s.GitAccess, GitProvider: s.GitProvider,
			AgentArgs: s.Args, DisableGraphify: s.NoGraphify,
			ClaudeTokenID: s.ClaudeTokenID, ClaudeAccount: s.ClaudeAccount,
		},
	}, nil
}

// withoutPassword is the address of a repository without what signs somebody in. The
// ID of a git server, such as "github:https://…", holds one too.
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
// The caller holds mu, so of two changes the later one stays. Without a row the
// next daemon does what it did before the change: an event says that, and
// whoever stopped an agent gets the error.
func (r *Runtime) saveLocked(d *desired, remove ...*desired) error {
	var row *persistence.DesiredAgent
	var err error
	var ids, names []string
	if d != nil && r.desired[d.id] == d { // else somebody stopped it meanwhile
		row, err = d.row()
		names = append(names, d.spec.Name)
	}
	for _, gone := range remove {
		delete(r.desired, gone.id)
		ids = append(ids, gone.id)
		names = append(names, gone.spec.Name)
	}
	if r.desiredRepo == nil || row == nil && ids == nil {
		return nil
	}
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err = r.desiredRepo.Change(ctx, row, ids...)
	}
	if err == nil {
		return nil
	}
	msg := fmt.Sprintf("a change of %s could not be saved, so the next start of Agenity does not know it: %v", strings.Join(names, " and "), err)
	fmt.Fprintf(os.Stderr, "[chepherd-desired] %s\n", msg)
	r.RecordEvent(Event{Kind: "agent_not_saved", Actor: "runtime", Body: msg})
	return fmt.Errorf("%w: %v", ErrNotSaved, err)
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
	if d.spec.Team != info.Team {
		d.member = nil
		if m := r.memberships[info.Name+"|"+info.Team]; m != nil {
			role := m.Role
			d.member = &role
		}
	}
	d.spec.Name, d.spec.Team, d.spec.Role = info.Name, info.Team, info.Role
	d.spec.SystemPrompt, d.icon, d.paused = info.SystemPrompt, info.Icon, info.Paused
	_ = r.saveLocked(d)
}

// keepMemberLocked saves the role that an agent has as a member of its own team,
// nil when it left. The caller holds mu.
func (r *Runtime) keepMemberLocked(name, team string, role *MembershipRole) {
	d := r.wantedLocked(name)
	if d == nil || d.spec.Team != team || d.member != nil && role != nil && *d.member == *role {
		return
	}
	d.member = role
	_ = r.saveLocked(d)
}

// errStopping is the error of a start while the daemon ends.
var errStopping = errors.New("Agenity is being stopped and starts no agent")

// reserve takes the name of spec for one start, so that nobody else starts an
// agent under it (#647), and returns what is wanted: spec.desired when an agent
// is started again, else a new one. Shutdown waits until r.starts.Done.
func (r *Runtime) reserve(spec SpawnSpec) (*desired, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopping {
		return nil, errStopping
	}
	if id, taken := r.byName[spec.Name]; taken && id == spawnPendingSentinel {
		return nil, fmt.Errorf("name %q spawn already in progress", spec.Name)
	} else if taken {
		return nil, fmt.Errorf("name %q already in use", spec.Name)
	}
	d := spec.desired
	if d == nil {
		var instead *desired
		if old := r.wantedLocked(spec.Name); old != nil {
			switch {
			case r.restarting[spec.Name]:
				return nil, errRestarting(spec.Name)
			case old.state != stateOff && old.state != stateRuns:
				return nil, fmt.Errorf("name %q already in use: that agent is to come back (%s). Start it or remove it first", spec.Name, old.state)
			case old.state == stateRuns: // it has just ended by itself
				_ = r.saveLocked(nil, old)
				old = nil
			default:
				delete(r.desired, old.id) // its row goes when the new one has its own
			}
			instead = old
		}
		d = &desired{id: uuid.NewString(), spec: spec, home: spec.Name, created: time.Now().UTC(), instead: instead}
		d.spec.ByPerson, d.spec.signIn = false, nil
		if r.desired == nil {
			r.desired = map[string]*desired{}
		}
		r.desired[d.id] = d
	} else if r.desired[d.id] != d {
		return nil, fmt.Errorf("somebody stopped %q", spec.Name)
	}
	r.byName[spec.Name] = spawnPendingSentinel
	r.starts.Add(1)
	return d, nil
}

// giveBack ends a start that failed. Whoever started an agent for the first time
// is told so at once, and it is not wanted. One that it was to replace is listed
// again.
func (r *Runtime) giveBack(name string, d *desired, first bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.byName[name] == spawnPendingSentinel {
		delete(r.byName, name)
	}
	if first && r.desired[d.id] == d {
		if d.instead != nil {
			r.desired[d.instead.id] = d.instead
		}
		_ = r.saveLocked(d.instead, d)
	}
}

var errTwoOnOne = errors.New("another agent has this conversation")

// willStart counts a start and saves what it begins with, before the process is
// there: when the start takes the daemon with it, the next one knows. No two
// agents go on with one conversation.
func (r *Runtime) willStart(d *desired, conversation string, args []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if other := r.talksLocked(conversation, d); other != nil {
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
	d.conversation, d.spec.AgentArgs = conversation, args
	if d.instead != nil {
		_ = r.saveLocked(d, d.instead)
	} else {
		_ = r.saveLocked(d)
	}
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
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.talksLocked(id, nil) != nil
}

// startedLocked notes that d runs in the session, and forgets its earlier starts once
// it has run for a while. The caller holds mu.
func (r *Runtime) startedLocked(d *desired, info *SessionInfo) {
	d.state, d.lastError, d.output, d.instead = stateRuns, "", "", nil
	d.spec.ClaudeTokenID, d.spec.ClaudeAccount = info.ClaudeTokenID, info.ClaudeAccount
	_ = r.saveLocked(d)
	id := info.ID
	time.AfterFunc(r.pace.steady, func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if now := r.info[id]; now != nil && !now.Exited {
			d.attempts, d.stops, d.tries = 0, 0, 0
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
	id   string   // "" when none is known
	args []string // the arguments of the agent, with the ones for the conversation
	keep []string // the same without them, for the next start
	goes bool     // it goes on with an earlier one
	note string   // why not, for the person
}

// conversation is what the next start of d does about it. again says that the
// agent ran before and should go on. claude-code gets the ID of a new
// conversation from us, so that it is known from the start. An agent that got no
// message yet has none that could go on: claude-code writes it with the first one.
func (r *Runtime) conversation(d *desired, home string, again bool) (talk, error) {
	args := d.spec.AgentArgs
	if d.spec.AgentSlug != "claude-code" {
		t := talk{args: args, keep: args}
		if again {
			t.note = "It began anew: only agents of the type claude-code go on with their conversation."
		}
		return t, nil
	}
	asked, keep, own := conversationIn(args)
	if own {
		return talk{id: asked, args: args, keep: keep, goes: true}, nil
	}
	t := talk{id: d.conversation, keep: args}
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
	if !closed || r.containerRuntime.Name() != "podman" {
		return "", nil
	}
	// With podman the home belongs to the agents' user, and claude-code lets nobody
	// else look into it. This only looks, and follows no link below projects.
	found, err := inTime("podman", "unshare", "find", projects, "-name", id+".jsonl", "-type", "f", "-size", "+0")
	if errors.Is(err, errNoReply) {
		return "", fmt.Errorf("its conversation: %w", err)
	}
	path, _, _ := strings.Cut(found, "\n")
	return path, nil
}

// copyTalk copies a conversation from one home to the other. In one step: an earlier
// copy stays whole when a later one fails.
func (r *Runtime) copyTalk(fromHome, from, toHome, to string) error {
	if from == to {
		return nil // without containers all agents have one home
	}
	err := r.copyFile(from, to, mostOfATalk, 0o700, 0o600)
	if !errors.Is(err, fs.ErrPermission) || r.containerRuntime.Name() != "podman" {
		return err
	}
	// Both homes belong to the agents' user, see transcript. A container sees nothing
	// but the two, so a link that an agent put there leads to no file of the person.
	from, err = filepath.Rel(fromHome, from)
	if err == nil {
		to, err = filepath.Rel(toHome, to)
	}
	if err != nil {
		return err
	}
	args := append(podmanArgs(), "run", "--rm", "--network", "none", "-v", toHostPath(fromHome)+":/from:ro", "-v", toHostPath(toHome)+":/to:rw",
		"--entrypoint", "/bin/sh", agentImage, "-c", copyTalkScript, "sh", "/from/"+from, "/to/"+to, strconv.Itoa(mostOfATalk))
	if _, err := inTime(args...); err != nil {
		return fmt.Errorf("the conversation is not copied: %w", err)
	}
	return nil
}

// copyTalkScript copies the file $1 to $2 when it is no longer than $3 bytes. It may
// grow meanwhile.
const copyTalkScript = `mkdir -p "$(dirname "$2")" && head -c $(($3 + 1)) "$1" > "$2.new" || exit 1
if [ "$(wc -c < "$2.new")" -gt "$3" ]; then rm "$2.new"; echo "it is longer than $(($3 >> 20)) MiB" >&2; exit 1; fi
mv "$2.new" "$2"`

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
