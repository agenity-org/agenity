package runtime

import (
	"archive/tar"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/register"
)

// An agent moves: from this installation, where all share one container, into a container of its own
// in the cluster, or back.
//
// It is the hand-over of shifts.go with a target that is a place (wanted.Where), as "Continue with
// ..." is one with a target that is a model. The one after it has the same name, model, account,
// role, tickets and chat:
//
//	the computer  is ordered while the agent goes on (shift.Run). Only when it has called home, and
//	              Claude Code finds a sign-in there, anything else happens.
//	the note      is asked only of a program whose conversation cannot go along.
//	the work      goes along. What the agent has committed goes to the Git server, on a branch of its
//	              own, and what is in no commit over Agenity's own line (luggage.go).
//	the change    is one change of the table (nextHelper). Before it the old one is the agent, after
//	              it the new one, whatever ends Agenity.
//	it works      or the one before goes on where it was (worksOrGoesBack, goesBack).
//
// So a move is a saga whose steps can each be done twice, and what undoes it is kept until it has
// worked. Nobody is moved in the middle of a turn.
//
// Agents move by themselves when they have nothing to do, one after the other, and leads last. A
// person can switch that off, and can keep one where it is.

// moves is what is known of the moves of one agent. It is saved with it.
type moves struct {
	Stays  bool      `json:"stays,omitempty"`  // a person wants it in this installation
	Failed int       `json:"failed,omitempty"` // so often it did not work by itself, since it worked last
	Later  time.Time `json:"later,omitzero"`   // it does not move by itself before that
	Branch string    `json:"branch,omitempty"` // where its commits were sent. Elsewhere it goes on there
	Kept   *luggage  `json:"kept,omitempty"`   // what it had beside them when it left its last place
	Whole  bool      `json:"whole,omitempty"`  // that is all of it, and nobody has worked with it since
	Said   string    `json:"said,omitempty"`   // why it does not leave its place, as the person has read it

	OpenCode *openCodeTalk `json:"opencode,omitempty"` // the copy of its conversation, of an agent on OpenCode
}

// moved stands in took: the agent has come from another place.
type moved struct {
	ByItself bool     `json:"by_itself,omitempty"`
	Folder   string   `json:"folder,omitempty"` // in which it worked there
	Talk     *earlier `json:"talk,omitempty"`   // the record of its conversation here, for the first start there
	Knows    bool     `json:"knows,omitempty"`  // it has its conversation
	Lost     bool     `json:"lost,omitempty"`   // that came along, and its program did not take it
	Left     []string `json:"left,omitempty"`   // files that stayed behind
	Made     []string `json:"made,omitempty"`   // the same, but programs make them again
	Orders   string   `json:"orders,omitempty"` // the last ones, for one that does not know them
	Back     bool     `json:"back,omitempty"`   // it did not work there, and this is the one before
	Shared   bool     `json:"shared,omitempty"` // others work in that folder too
	NoGit    bool     `json:"no_git,omitempty"` // only its files came along, without what git kept there
}

const (
	here = "here" // this installation, as a place

	waitsForRoom = 2 * time.Minute  // for a free computer, until the order is taken back
	keepsReady   = 10 * time.Minute // a computer for an agent that got something to do meanwhile
	mostAlong    = 64 << 20         // of a conversation: in the container it lies in memory
	saveTime     = 3 * time.Minute
	savesAgain   = time.Minute      // when the work of a container could not be saved
	stillEnough  = time.Second      // so long an agent has printed nothing when that is tried
	waitsToSave  = 10 * time.Minute // then the person reads that its container stays, and why
	mostLeft     = 20               // files that are named
)

func (w *wanted) moves() bool { return w != nil && w.Where != "" }

// movesNow says whether an agent is on its way to another place.
func (d *desired) movesNow() bool {
	return d.shift != nil && d.shift.To.moves() && (d.shift.To.ByItself || !d.shift.Asked.IsZero()) || d.took != nil && d.took.Back != nil && d.took.Back.Moved
}

// givesWay says whether something more urgent can take the place of what an agent is about to do: it
// goes into the cluster by itself, and nobody has told it anything yet.
func (s *shift) givesWay() bool {
	return s != nil && s.To.moves() && s.To.ByItself && s.To.Where != here && s.Asked.IsZero()
}

// knows says whether an agent that has moved has its conversation.
func (t *took) knows() bool { return t != nil && t.Moved != nil && t.Moved.Knows }

// notNowError is a reason that goes away by itself. It is tried later, and does not count.
type notNowError struct{ error }

func (e notNowError) Unwrap() error { return e.error }

// ─── where an agent can go ───────────────────────────────────────

// PlaceOption is a place in which an agent can go on.
type PlaceOption struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Now   bool   `json:"now,omitempty"`
	Why   string `json:"why,omitempty"`   // it cannot go there now
	Stays string `json:"stays,omitempty"` // what does not go along
}

const (
	staysHere  = "What it has changed goes along, also what is in no commit. A program that it has started ends, and files outside of its repository stay in this installation."
	staysThere = "What it has changed comes along, also what is in no commit. A program that it has started ends, and files outside of its repository are gone with its container."
)

// placesFor are the places in which the agent called name can go on: this installation and a container
// of its own in the cluster. There are none where the installation has no such cluster.
func (r *Runtime) placesFor(name string) []PlaceOption {
	cluster, why := r.cannotMove(name)
	if cluster == "" {
		return nil
	}
	r.mu.Lock()
	d := r.wantedLocked(name)
	at := ""
	if d != nil {
		at = d.spec.Where
	}
	r.mu.Unlock()
	if d == nil || at != "" && at != cluster || at == "" && r.apart() { // the last goes by itself
		return nil
	}
	home := PlaceOption{ID: here, Name: "In this installation, with the others", Now: at == "", Stays: staysThere}
	own := PlaceOption{ID: cluster, Name: "In a container of its own", Now: at == cluster, Stays: staysHere}
	if home.Now {
		home.Stays, own.Why = "", why
	} else {
		own.Stays, home.Why = "", r.noRoomHere(name)
	}
	return []PlaceOption{home, own}
}

// noRoomHere is why an agent of the cluster cannot come back now.
func (r *Runtime) noRoomHere(name string) string {
	m := r.memoryNow()
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	if d == nil {
		return ""
	}
	if err := r.notLetInLocked(SpawnSpec{For: d.spec.For}); err != nil {
		return err.Error()
	}
	if no := r.couldReadLocked(SpawnSpec{Lets: LetsRead}); no != nil { // what a person can allow they read when they choose it
		return no.ForPerson()
	}
	if no := r.noMemoryLocked(m, d.spec.AgentSlug, 1, d); no != nil {
		return no.ForPerson()
	}
	return ""
}

// clusterPlace is the cluster of this installation, when agents may run there and this installation
// is one container for all others. why says that it takes nobody now.
func (r *Runtime) clusterPlace() (id, why string) {
	if !r.sharedHome() {
		return "", "" // each agent has a container of its own already
	}
	c := r.Choices(Order{})
	for _, p := range c.Places {
		if is, _, _ := r.ownCluster(p.ID); is && c.setup.MayRunIn(p.Place) {
			return p.ID, p.Missing
		}
	}
	return "", ""
}

// cannotMove is the cluster in which the agent called name can get a container of its own, and why it
// cannot now.
func (r *Runtime) cannotMove(name string) (cluster, why string) {
	cluster, full := r.clusterPlace()
	if cluster == "" {
		return "", ""
	}
	r.mu.Lock()
	d := r.wantedLocked(name)
	if d == nil || d.spec.itself || d.spec.Role == RoleShepherd {
		r.mu.Unlock()
		return "", ""
	}
	spec, lost := d.spec, d.argsLost
	r.mu.Unlock()
	if spec.Where != "" {
		return cluster, ""
	}
	program, _ := register.Current().Program(spec.AgentSlug)
	switch {
	case !runsElsewhere(program):
		return cluster, cmp.Or(program.Name, spec.AgentSlug) + " runs in this installation only."
	case lost || len(spec.AgentArgs) > 0:
		return cluster, "It was started with arguments of its own, and they do not go along."
	case register.IsClaude(spec.AgentSlug) && spec.ClaudeAccount == hostAccount:
		return cluster, "It works with the sign-in of this computer, and that one goes nowhere else."
	case signerFor(spec.AgentSlug) != nil && !r.keepsSignIn(cluster, spec.AgentSlug):
		return cluster, "The cluster has no place for the sign-in of its account."
	case r.StartsIn(cluster, &spec) != cluster:
		return cluster, "Nobody has signed in to its account there yet. Connectors, \"Agents run on\", asks for it."
	}
	there, err := r.specThere(spec, name, cluster)
	login, has := r.loginFor(there)
	if err != nil {
		return cluster, err.Error()
	} else if there.RepoURL == "" || there.noAccount || !has {
		return cluster, "It works in no repository that Agenity can send its work to, and what is not on a Git server is lost there when its computer breaks."
	} else if why := login.hasEnded(r.stateDir); why != "" {
		return cluster, why
	}
	return cluster, full
}

// hasEnded says what a person has to do when the sign-in of the account at the Git server is known to be over.
func (l *gitLogin) hasEnded(stateDir string) string {
	if l.signedIn == nil || !l.signedIn.SignIn.Ended {
		return ""
	}
	if err := l.fresh(stateDir, ""); err != nil { // of one that has ended it only says so
		return err.Error()
	}
	return ""
}

// gitReady sees to it that the login is good now for a repository. A sign-in that has ended comes back by nothing but a person.
func (r *Runtime) gitReady(login *gitLogin, repository string) error {
	err := login.fresh(r.stateDir, repository)
	if err != nil && login.signedIn != nil && login.signedIn.SignIn.Ended {
		return staysError{error: err}
	} else if err != nil {
		return notNowError{err}
	}
	return nil
}

// specThere is what an agent of here is in the cluster. The error says that nobody can tell its repository now.
func (r *Runtime) specThere(spec SpawnSpec, name, cluster string) (_ SpawnSpec, err error) {
	spec.Where, spec.Cwd, spec.folder, spec.desired = cluster, "", folder{}, nil
	spec.RepoURL, spec.GitProvider, spec.noAccount, err = r.farRepositoryFor(name)
	if GitServer(spec.RepoURL) == "" {
		spec.RepoURL = ""
	}
	if err != nil {
		err = notNowError{err}
	}
	return spec, err
}

func (r *Runtime) loginFor(spec SpawnSpec) (gitLogin, bool) {
	return r.farLogin(&farRun{Repo: spec.RepoURL, Account: r.farAccount(spec), NoAccount: spec.noAccount})
}

// MoveTo lets the agent called name go on in another place: "here", or the cluster of this
// installation. It returns at once, and FollowShifts does the rest. The word of a person counts
// from then on: whom they keep here does not move by itself. The error is CouldRead where it could read what no agent may,
// and they have not said that this one can.
func (r *Runtime) MoveTo(name, place string, said ...Lets) error {
	all := r.placesFor(name)
	i := slices.IndexFunc(all, func(o PlaceOption) bool { return o.ID == place })
	if i < 0 && place == here && r.apart() {
		return SetupRefusal(r.besideNobody("") + ".")
	} else if i < 0 {
		return SetupRefusal("This agent cannot run there.")
	} else if !all[i].Now && all[i].Why != "" {
		return SetupRefusal("It cannot move now. " + all[i].Why)
	} else if err := r.couldRead(r.startsThere(name, place, lets(said))); err != nil && !all[i].Now {
		return err
	}
	defer r.wakeShifts()
	r.mu.Lock()
	d := r.wantedLocked(name)
	if d == nil {
		r.mu.Unlock()
		return fmt.Errorf("unknown agent %q", name)
	}
	wasShift, wasMoves, wasRests, told := d.shift, d.moves, d.rests, false
	var err error
	switch {
	case d.led != "" || d.took != nil && d.took.From != "":
		err = SetupRefusal("This one is here only while the lead changes. Choose for the lead itself when that is done.")
	case d.took != nil && d.took.Back != nil:
		err = SetupRefusal("It has just changed. Choose again in a minute.")
	case d.shift != nil && !d.shift.To.moves():
		err = SetupRefusal("It hands its work over now. Choose again when that is done.")
	case all[i].Now:
		told = d.shift != nil && !d.shift.Asked.IsZero() && !d.shift.Made
		d.shift = nil
	case d.shift != nil && d.shift.To.Where == place: // it is on its way
		goes := *d.shift.To
		goes.ByItself, goes.lets = false, lets(said)
		d.shift.To = &goes
	case place != here && (d.stopped || d.state == stateOff):
		err = SetupRefusal("It is stopped. Start it first, then it can move.")
	default:
		d.shift = &shift{To: &wanted{Onto: d.runsOnto(), Where: place, lets: lets(said)}}
		d.rests = nil
		if d.stopped || d.state == stateOff {
			d.shift.To.Stood = true
			d.shift.Note, d.shift.Made, d.shift.Begin, d.shift.Asked = stoodNote, true, true, time.Now()
		}
	}
	if err == nil {
		d.moves = moves{Stays: place == here, Branch: d.moves.Branch, Kept: d.moves.Kept, Whole: d.moves.Whole, OpenCode: d.moves.OpenCode}
		if err = r.saveLocked(d); err != nil {
			d.shift, d.moves, d.rests, told = wasShift, wasMoves, wasRests, false
		}
	}
	r.mu.Unlock()
	if told {
		r.saysItStays(d, true)
	}
	r.broadcast()
	return err
}

// ─── by itself ───────────────────────────────────────────────────

// MovesNow is what the page says about the agents that share one container.
type MovesNow struct {
	Place string `json:"place"` // where they can have one of their own
	On    bool   `json:"on"`    // they go there by themselves
	Share int    `json:"share"` // so many run in the one container
}

// MovesNow is nil where agents have no containers of their own to go to, or have one each already.
func (r *Runtime) MovesNow() *MovesNow {
	cluster, _ := r.clusterPlace()
	if cluster == "" || r.apart() {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := &MovesNow{Place: cluster, On: !r.shifts.StayHere}
	for _, d := range r.desired {
		if info := r.info[r.byName[d.spec.Name]]; d.spec.Where == "" && !d.spec.itself && info != nil && !info.Exited {
			now.Share++
		}
	}
	return now
}

// MoveByThemselves turns that on and off. Who is on the way when it is turned off stays.
func (r *Runtime) MoveByThemselves(on bool) error {
	defer r.wakeShifts()
	if err := r.changeShiftBook(func(b *shiftBook) { b.StayHere = !on }); err != nil || on {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, d := range r.desired {
		if d.shift != nil && d.shift.To.moves() && d.shift.To.ByItself && d.shift.Asked.IsZero() {
			d.shift = nil
			_ = r.saveLocked(d)
		}
	}
	return nil
}

// movesByItself chooses the next one, when nobody is on the way: a helper that has nothing to do. A
// lead goes when none of its agents is left here that could go.
func (r *Runtime) movesByItself(now time.Time) {
	if r.apart() {
		r.movesOut(now)
		return
	}
	r.mu.Lock()
	cluster := false
	for _, p := range r.far.places {
		cluster = cluster || p.Brought && !p.Stranger
	}
	if !cluster || r.shifts.StayHere || r.stopping || !r.sharedHome() {
		r.mu.Unlock()
		return
	}
	var all []*desired
	tries := r.Limit("", limits.MoveFails) // by itself that came to nothing; then it is said, and not tried again
	for _, d := range r.desired {
		if d.movesNow() {
			r.mu.Unlock()
			return
		}
		if d.spec.Where == "" && !d.spec.itself && d.spec.Role != RoleShepherd && !d.moves.Stays && d.moves.Failed < tries && !d.moves.Later.After(now) &&
			d.state == stateRuns && !r.pausedLocked(d) && d.rests == nil && d.halt == nil && d.shift == nil && d.inShift() == "" && (d.took == nil || d.took.Worked) {
			all = append(all, d)
		}
	}
	slices.SortFunc(all, func(a, b *desired) int {
		return cmp.Or(cmp.Compare(asNumber(r.leadsNowLocked(a)), asNumber(r.leadsNowLocked(b))), a.created.Compare(b.created))
	})
	idle := slices.ContainsFunc(all, func(d *desired) bool { return r.idleLocked(d, now) })
	r.mu.Unlock()
	if !idle {
		return
	}
	left := []string{} // the IDs of those that will go, and cannot yet
	for _, d := range all {
		r.mu.Lock()
		name, free := d.spec.Name, r.idleLocked(d, now)
		waits := slices.ContainsFunc(left, func(id string) bool { return r.desired[id] != nil && slices.Contains(r.desired[id].above(), d.id) })
		pid := 0
		if info := r.info[r.byName[name]]; info != nil {
			pid = info.PID
		}
		r.mu.Unlock()
		cluster, why := r.cannotMove(name)
		if cluster == "" || why != "" {
			if why != "" {
				r.saysThatGitEnded(d, name, why)
			}
			continue
		}
		if waits || !free || r.callsNow(name) || runsSomething(processes, pid) {
			left = append(left, d.id)
			continue
		}
		if err := r.othersWorkThere(d); err != nil {
			r.mu.Lock()
			says := r.countsLocked(d, cluster, err, now)
			_ = r.saveLocked(d)
			r.mu.Unlock()
			if says != "" {
				r.tellPerson(d, says)
			}
			continue
		}
		r.saysThatTheyMove(d, now)
		r.mu.Lock()
		if r.desired[d.id] == d && d.shift == nil && r.idleLocked(d, now) {
			d.shift = &shift{To: &wanted{Onto: d.runsOnto(), Where: cluster, ByItself: true}}
			_ = r.saveLocked(d)
		}
		r.mu.Unlock()
		return
	}
}

const movesLine = "Your agents get containers of their own now, one after the other, each when it has nothing to do, so none takes the memory of another. They keep their work and what they know. " +
	"A program that one of them has started ends, and files outside of its repository stay in this installation. Connectors, \"Agents run on\", turns this off."

// saysThatTheyMove is one line in the chat of the project, for all its agents together and before the
// first one goes.
func (r *Runtime) saysThatTheyMove(d *desired, now time.Time) {
	r.mu.Lock()
	speaker := r.speaksForLocked(d)
	project := cmp.Or(speaker.spec.Team, speaker.spec.Name)
	_, known := r.shifts.MovesSaid[project]
	r.mu.Unlock()
	if known {
		return
	}
	err := r.changeShiftBook(func(b *shiftBook) {
		b.MovesSaid = maps.Clone(b.MovesSaid)
		if b.MovesSaid == nil {
			b.MovesSaid = map[string]time.Time{}
		}
		b.MovesSaid[project] = now
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-moves] that the agents move is not kept: %v\n", err)
	}
	r.tellPerson(speaker, movesLine)
}

// othersLocked are the names of those who work in the same folder of here.
func (r *Runtime) othersLocked(d *desired) (names []string) {
	for _, o := range r.everybodyLocked() {
		if o != d && o.spec.Where == "" && d.spec.Where == "" && o.spec.folder.real == d.spec.folder.real {
			names = append(names, o.spec.Name)
		}
	}
	slices.Sort(names)
	return names
}

// othersWorkThere looks into a folder that several agents share. Whose a file is that is in no commit nobody
// can tell, and each that takes it along brings it back in a merge as its own. So by itself nobody leaves
// such a folder before all in it is committed.
func (r *Runtime) othersWorkThere(d *desired) error {
	r.mu.Lock()
	others, name, info := r.othersLocked(d), d.spec.Name, r.info[r.byName[d.spec.Name]]
	if len(others) == 0 || info == nil {
		r.mu.Unlock()
		return nil
	}
	info = copyOf(info)
	r.mu.Unlock()
	p, err := r.packs(info, packOrder{look: true, most: mostLuggage})
	if err != nil {
		return err
	}
	return unfinishedOfAll(info.Cwd, append(others, name), p.files)
}

func unfinishedOfAll(folder string, who, files []string) error {
	if len(files) == 0 {
		return nil
	}
	slices.Sort(who)
	return staysError{
		error: fmt.Errorf("several agents work in the folder %s, and not all in it is committed", folder),
		all: fmt.Sprintf("%s work in one folder, %s, and this is in no commit there: %s. Nobody can tell whose it is, so they stay together for now. When it is committed, each gets a container of its own by itself. \"Continue with ...\" moves one of them before that, with all of it.",
			strings.Join(who, ", "), folder, strings.Join(files, ", ")),
	}
}

// saysThatGitEnded is one line for all agents that stay because their sign-in at the Git server is over: only
// a person can sign in again. All other reasons to stay stand where the places are chosen.
func (r *Runtime) saysThatGitEnded(d *desired, name, why string) {
	r.mu.Lock()
	spec := d.spec
	said := strings.TrimSuffix(why, ".") // as countsLocked notes it
	known := slices.ContainsFunc(r.everybodyLocked(), func(o *desired) bool { return o.moves.Said == said })
	r.mu.Unlock()
	if known {
		return
	}
	there, _ := r.specThere(spec, name, "")
	if login, has := r.loginFor(there); !has || login.hasEnded(r.stateDir) != why {
		return
	}
	r.mu.Lock()
	d.moves.Said = said
	_ = r.saveLocked(d)
	speaker := r.speaksForLocked(d)
	r.mu.Unlock()
	r.tellPerson(speaker, "Your agents get no containers of their own for now. "+why+" Then they go by themselves.")
}

// idleLocked says whether an agent has nothing in work: no turn, no message that it has not read, and
// a quiet screen.
func (r *Runtime) idleLocked(d *desired, now time.Time) bool {
	cut := d.work.Cut != nil && r.workHooks.Tell != nil // a restart cut it off, and it is still to hear so
	return d.work.Turn.IsZero() && len(d.work.Unread) == 0 && !cut && r.quietLocked(d, now) > r.shifts.quiet
}

// callsNow says whether a call of this agent is on its way to which a person has said yes: what comes of it is its next work.
func (r *Runtime) callsNow(name string) bool {
	r.mu.Lock()
	calls := r.workHooks.Calls
	r.mu.Unlock()
	return calls != nil && calls(name)
}

var processes = "/" // where proc is

// runsSomething says whether something still runs that the program with this process ID has started for
// its work: a process below it that began some time after it. What it starts together with itself, as
// its tools, counts for nothing.
func runsSomething(root string, pid int) bool {
	type process struct{ above, began int }
	all := map[int]process{}
	entries, _ := os.ReadDir(filepath.Join(root, "proc"))
	for _, e := range entries {
		id, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		b, _ := os.ReadFile(filepath.Join(root, "proc", e.Name(), "stat"))
		_, rest, _ := strings.Cut(string(b), "(") // its name can have any sign in it
		f := strings.Fields(rest[strings.LastIndexByte(rest, ')')+1:])
		if len(f) < 20 {
			continue
		}
		above, _ := strconv.Atoi(f[1])
		began, _ := strconv.Atoi(f[19]) // in hundredths of a second
		all[id] = process{above, began}
	}
	first, is := all[pid]
	if !is {
		return false
	}
	for id, p := range all {
		if id == pid || p.began-first.began < 60*100 {
			continue
		}
		for at, n := p.above, 0; at > 1 && n < len(all); at, n = all[at].above, n+1 {
			if at == pid {
				return true
			}
		}
	}
	return false
}

// ─── one move ────────────────────────────────────────────────────

const (
	moveAsks = "You move %s. Your repository goes along, but this conversation cannot. Stop at the next good point, and write into your ticket with `agenity.write_ticket` " + stateIs + ". " +
		"Then call `agenity.hand_over` with a note of a few lines for yourself: where to begin, and what stands in no ticket and in no file. Then end your turn, and start nothing new. A program that you have started ends."
)

// toWhere is a place in a sentence.
func toWhere(place string) string {
	if place == here {
		return "back into this installation"
	}
	return "into a container of your own"
}

// readyToMove does what comes before the change, and says whether that can happen now. It is called
// at each look until then.
func (r *Runtime) readyToMove(d *desired, now time.Time) bool {
	r.mu.Lock()
	sh := d.shift
	if r.desired[d.id] != d || sh == nil || !sh.To.moves() {
		r.mu.Unlock()
		return false
	}
	to, idle, pid, name := *sh.To, d.stands() || r.idleLocked(d, now), 0, d.spec.Name
	if info := r.info[r.byName[d.spec.Name]]; info != nil && sh.givesWay() {
		pid = info.PID
	}
	runs, failed := r.info[r.byName[d.spec.Name]] != nil, d.state == stateFailed
	r.mu.Unlock()
	if !runs && !d.stands() { // it comes back after a restart, and until then nobody knows where its work is
		if failed {
			r.doesNotMove(d, notNowError{errors.New("it does not run")}, now)
		}
		return false
	}
	if idle && pid != 0 && (r.callsNow(name) || runsSomething(processes, pid)) { // it began that while it waited for its computer
		idle = false
	}
	if to.Where != here {
		ready, err := r.computerFor(d, sh, now)
		if err != nil {
			r.doesNotMove(d, err, now)
			return false
		} else if !ready {
			return false
		}
	}
	knows := runs && (register.IsClaude(to.Program) || r.hasTalk(d) != "")
	if knows && to.Where != here { // one that is too long stays here. One that got no message yet has none
		path, is := r.recordOf(d)
		knows = is || path == ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if d.shift != sh || r.desired[d.id] != d {
		return false
	}
	if !idle {
		if to.ByItself && sh.Asked.IsZero() && sh.Run != nil && now.Sub(sh.Run.since) > keepsReady { // others can use the computer
			d.shift, d.moves.Later = nil, now.Add(triedAgain)
			_ = r.saveLocked(d)
			return false
		}
		return sh.Note == "" && !knows && (!to.ByItself || !sh.Asked.IsZero()) // it is told to finish and to write its note
	}
	if sh.Note == "" && knows {
		sh.Note, sh.Made, sh.Begin, sh.Asked = noNote, true, false, now
		_ = r.saveLocked(d)
	}
	return true
}

// computerFor orders the computer for an agent that moves, and says whether it is there: it has called
// home, and its program finds a sign-in in it. The agent goes on meanwhile.
func (r *Runtime) computerFor(d *desired, sh *shift, now time.Time) (ready bool, err error) {
	r.mu.Lock()
	run := sh.Run
	known := run != nil && r.far.ready[run.ID] == run
	r.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if run != nil && !known { // an Agenity before this one has ordered it
		if !r.findsAgain(ctx, d, run, now) {
			r.mu.Lock()
			sh.Run = nil
			_ = r.saveLocked(d)
			r.mu.Unlock()
			run = nil
		}
	}
	if run == nil {
		return false, r.ordersFor(ctx, d, sh, now)
	}
	if up, _ := r.far.host.Line(run.ID); !up {
		is, err := run.place.State(ctx, run.At, places.Status{})
		waited := now.Sub(run.since)
		switch code := places.CodeOf(err); {
		case err != nil && code != places.NotThere: // nothing is known
			return false, nil
		case err != nil:
			return false, errors.New("its container went away before it was ready")
		case is.State.Over():
			return false, errors.New(strings.TrimSuffix(cmp.Or(is.Reason, "its container ended before it was ready"), "."))
		case is.State == places.Waiting && waited > waitsForRoom:
			return false, notNowError{errors.New(strings.TrimSuffix(cmp.Or(is.Reason, "no computer of the cluster has room for it"), "."))}
		case waited > r.far.pace.patience:
			return false, errors.New("its container did not call home in time")
		}
		return false, nil
	}
	if run.SignIn == "" || run.signed {
		return true, nil
	}
	said, of := &firstBytes{most: 1 << 16}, signerOf(run.SignIn)
	err = r.far.host.Run(ctx, run.ID, asksWho(run.SignIn), nil, said)
	is, understood := of.reads(string(said.kept))
	if failed := (*line.Failed)(nil); err != nil && !errors.As(err, &failed) {
		return false, nil // the line went away, and comes back
	}
	if !understood { // it was ended, or did not start, and has not said that nobody is signed in: it is asked again
		if now.Sub(run.since) > r.far.pace.patience {
			return false, errors.New(of.name() + " in its container does not say whether somebody is signed in")
		}
		return false, nil
	}
	if !is.signedIn {
		if run.place.Apart {
			r.noteThere(run.SignIn, false) // and the page asks once more
		}
		if r.apart() { // it runs nowhere meanwhile, and asks in its terminal there
			return true, nil
		}
		return false, notNowError{errors.New("nobody is signed in to its account in the cluster")}
	}
	r.mu.Lock()
	run.signed = true
	r.mu.Unlock()
	return true, nil
}

// ordersFor orders it. The order is saved before it goes out, so no container is forgotten.
func (r *Runtime) ordersFor(ctx context.Context, d *desired, sh *shift, now time.Time) error {
	r.mu.Lock()
	spec, name, word := d.spec, d.spec.Name, cmp.Or(d.place, d.home, d.spec.Name)
	r.mu.Unlock()
	spec, err := r.specThere(spec, name, sh.To.Where)
	if err != nil {
		return err
	}
	place, order, err := r.checkFar(ctx, &spec)
	if err == nil {
		err = r.signInThere(&spec, place)
	}
	if err != nil {
		return laterOf(err)
	}
	if login, has := r.loginFor(spec); has { // else a computer is ordered, and a note written, for nothing
		if err := r.gitReady(&login, spec.RepoURL); err != nil {
			return err
		}
	}
	run := &farRun{ID: "agent-" + uuid.NewString(), Repo: spec.RepoURL, NoAccount: spec.noAccount, SignIn: spec.account, Moves: true}
	run.Account, run.App = r.farAccounts(spec)
	run.place, run.agent, run.since = place, d, now
	r.mu.Lock()
	if d.shift != sh || r.desired[d.id] != d || r.stopping {
		r.mu.Unlock()
		return nil
	}
	sh.Run = run
	r.readyLocked(run)
	err = r.saveLocked(d)
	r.mu.Unlock()
	if err != nil {
		return notNowError{err}
	}
	if err := r.orders(run, order, word); err != nil {
		return laterOf(err)
	}
	r.mu.Lock()
	run.At, run.Keeps = run.now.ID, run.now.Keeps
	_ = r.saveLocked(d)
	r.mu.Unlock()
	return nil
}

func laterOf(err error) error {
	if no := (*places.Refusal)(nil); errors.As(err, &no) && no.Later || errors.Is(err, errNoClaudeAccount) {
		return notNowError{err}
	}
	return err
}

// readyRunsLocked are the computers that were ordered for agents that are about to move, also by an
// Agenity before this one.
func (r *Runtime) readyRunsLocked() (all []*farRun) {
	for _, run := range r.far.ready {
		all = append(all, run)
	}
	for _, d := range r.desired {
		if d.shift != nil && d.shift.Run != nil {
			all = append(all, d.shift.Run)
		}
	}
	return all
}

func (r *Runtime) readyLocked(run *farRun) {
	if r.far.ready == nil {
		r.far.ready = map[string]*farRun{}
	}
	r.far.ready[run.ID] = run
}

// findsAgain lets the computer back in that an Agenity before this one has ordered.
func (r *Runtime) findsAgain(ctx context.Context, d *desired, run *farRun, now time.Time) bool {
	r.mu.Lock()
	place, is := r.far.places[d.shift.To.Where]
	run.place, run.agent, run.since = place, d, now
	r.mu.Unlock()
	if !is {
		return false
	}
	if run.At != "" {
		s, err := place.State(ctx, run.At, places.Status{})
		if run.Key != "" && err == nil && !s.State.Over() {
			r.mu.Lock()
			r.readyLocked(run)
			r.mu.Unlock()
			if up, _ := r.far.host.Line(run.ID); !up {
				r.far.host.Admit(run.ID, run.Key)
			}
			return true
		}
	}
	_ = r.stopRun(run) // it never came, and its token is lost
	return false
}

// tidiesReady takes the computers away that were ordered for a move that does not happen.
func (r *Runtime) tidiesReady() {
	r.mu.Lock()
	var over []*farRun
	for id, run := range r.far.ready {
		d := r.desired[run.agent.id]
		if d == nil || d.far != run && (d.shift == nil || d.shift.Run != run || !d.shift.To.moves()) {
			delete(r.far.ready, id)
			over = append(over, run)
		}
	}
	r.mu.Unlock()
	for _, run := range over {
		go func() { _ = r.stopRun(run) }()
	}
}

// doesNotMove ends a move that cannot be: the agent goes on where it is. When a person wants it, they
// read why. By itself it is tried again, once, and then one sentence says why it stays.
func (r *Runtime) doesNotMove(d *desired, err error, now time.Time) {
	why := strings.TrimSuffix(err.Error(), ".")
	r.mu.Lock()
	sh := d.shift
	if r.desired[d.id] != d || sh == nil || !sh.To.moves() {
		r.mu.Unlock()
		return
	}
	name := d.spec.Name
	if !sh.To.ByItself {
		r.mu.Unlock()
		r.staysAsItIs(d, fmt.Sprintf("%s cannot move now: %s.", name, why))
		return
	}
	told := !sh.Asked.IsZero() && !sh.Made
	d.shift = nil
	says := r.countsLocked(d, sh.To.Where, err, now)
	_ = r.saveLocked(d)
	r.mu.Unlock()
	if told {
		r.saysItStays(d, false)
	}
	fmt.Fprintf(os.Stderr, "[agenity-moves] %s does not move now: %s\n", name, visible(why))
	r.RecordEvent(Event{Kind: "shift", Actor: "runtime", Body: fmt.Sprintf("%s does not move now: %s", name, why), Meta: map[string]any{"name": name}})
	if says != "" {
		r.tellPerson(d, says)
	}
	r.broadcast()
}

// countsLocked notes that a move by itself came to nothing. It returns what the person reads when it
// is not tried again.
func (r *Runtime) countsLocked(d *desired, where string, err error, now time.Time) string {
	if where != here && r.apart() {
		return r.staysOutLocked(d, err, now)
	}
	d.moves.Later = now.Add(triedAgain)
	if where == here { // see handsOverLocked
		if r.shifts.later == nil {
			r.shifts.later = map[string]time.Time{}
		}
		r.shifts.later[d.id] = d.moves.Later
	}
	if first := (staysError{}); errors.As(err, &first) { // it can go when that is done, so this is no try
		why := strings.TrimSuffix(err.Error(), ".")
		known := d.moves.Said == why || first.all != "" && slices.ContainsFunc(r.everybodyLocked(), func(o *desired) bool { return o.moves.Said == why })
		if d.moves.Said = why; known {
			return ""
		} else if first.all != "" {
			return first.all
		}
		return fmt.Sprintf("%s stays where it is for now: %s. Agenity tries again by itself.", d.spec.Name, why)
	}
	if later := (notNowError{}); where == here || errors.As(err, &later) {
		return ""
	}
	if d.moves.Failed++; d.moves.Failed < r.Limit("", limits.MoveFails) {
		return ""
	}
	return fmt.Sprintf("%s stays in this installation. It did not get a container of its own: %s. Agenity does not try that again by itself.", d.spec.Name, strings.TrimSuffix(err.Error(), "."))
}

// ─── what goes along ─────────────────────────────────────────────

// carried is what goes along with an agent.
type carried struct {
	to   wanted
	run  *farRun   // into the cluster
	spec SpawnSpec // as it is there
	made string    // a clone that was made for it here
	mv   moved
	sent string   // the branch
	kept *luggage // what no server has
	talk string   // the ID of its conversation

	began  time.Time
	record string // the file of it here, and how long it was
	size   int64
}

// recordOf is the conversation of an agent of here, when its program can go on with it elsewhere: the
// record of Claude Code, a file of its own. All others begin with a note.
func (r *Runtime) recordOf(d *desired) (path string, is bool) {
	r.mu.Lock()
	claude := register.IsClaude(d.spec.AgentSlug) && d.spec.Where == ""
	r.mu.Unlock()
	if !claude {
		return "", false
	}
	r.followTalks()
	r.mu.Lock()
	e := earlier{d.home, d.claudeHome, d.conversation, d.spec.Cwd, d.spec.folder.at, d.spec.folder.real}
	r.mu.Unlock()
	path, size := r.recordAt(e)
	return path, path != "" && size <= mostAlong
}

func (r *Runtime) recordAt(e earlier) (path string, size int64) {
	if e.Talk == "" {
		return "", 0
	}
	home := agentHome(e.Home, r.stateDir)
	if r.sharedHome() {
		home = ""
	}
	path, err := r.transcript(r.claudeHome(&desired{claudeHome: e.ClaudeHome}, home), e.Talk, e.Cwd, folder{at: e.At, real: e.Real})
	if err != nil || path == "" {
		return "", 0
	}
	f, err := r.Open(path)
	if err != nil {
		return "", 0
	}
	defer f.Close()
	is, err := f.Stat()
	if err != nil {
		return "", 0
	}
	return path, is.Size()
}

// carries saves the work of an agent and gets all that goes along. Nothing of the agent changes: when
// this fails it goes on as if nobody had asked.
func (r *Runtime) carries(d *desired, now time.Time) (c *carried, err error) {
	defer func() {
		if err != nil {
			r.drops(c)
			c = nil
		}
	}()
	r.mu.Lock()
	sh := d.shift
	if sh == nil || !sh.To.moves() {
		r.mu.Unlock()
		return nil, notNowError{errors.New("somebody else has it")}
	}
	c = &carried{to: *sh.To, run: sh.Run, spec: d.spec, began: now}
	was, name, before := d.spec, d.spec.Name, d.moves.Branch
	from := earlier{d.home, d.claudeHome, d.conversation, was.Cwd, was.folder.at, was.folder.real}
	info := &SessionInfo{Name: name, Cwd: was.Cwd, folder: was.folder, Where: was.Where}
	if at := r.info[r.byName[name]]; at != nil {
		info = copyOf(at)
	}
	far := d.far
	others := r.othersLocked(d)
	alone := len(others) == 0
	taken := r.othersBranchesLocked(d)
	word := cmp.Or(d.place, d.home, name)
	r.mu.Unlock()
	c.mv = moved{ByItself: c.to.ByItself, Folder: was.Cwd, Shared: !alone}

	if c.to.Where != here {
		repo := c.run.Repo
		if c.spec, err = r.specThere(was, name, c.to.Where); err != nil {
			return c, err
		}
		if normalizeRepoURL(withoutPassword(c.spec.RepoURL)) != repo {
			return c, notNowError{errors.New("its repository is another one now")}
		}
		c.spec.RepoURL = repo
		login, has := r.farLogin(c.run)
		if !has {
			return c, errors.New("the Git account of its repository is not connected any more")
		}
		if err := r.gitReady(&login, repo); err != nil {
			return c, err
		}
		user, password := login.pair()
		order := packOrder{alone: alone, stood: c.to.Stood && was.Where == "", most: mostLuggage, notes: r.notesOf(from)}
		p, err := r.packs(info, order)
		if order.stood && errors.As(err, new(staysError)) { // only the agent could change that, and it would wait here for ever
			order.files = true
			p, err = r.packs(info, order)
		}
		if c.kept = p.kept; err != nil {
			return c, err
		}
		if p.unfinished && !alone && c.to.ByItself && !c.to.Stood { // since the look before the computer was ordered
			look, err := r.packs(info, packOrder{look: true, most: mostLuggage})
			return c, cmp.Or(err, unfinishedOfAll(was.Cwd, append(others, name), look.files), error(errHasGoneOn))
		}
		to := branches("agenity/"+farWord(word), before, taken)
		saved := savedWork{branch: to[0]}
		if !p.filesOnly {
			saved, err = r.saves(info, saveOrder{Address: dotGit(repo), User: user, Password: password, Own: alone, Taken: slices.Sorted(maps.Keys(taken)), Branches: to})
		}
		if err != nil {
			return c, err
		} else if saved.head != p.head {
			return c, errHasGoneOn
		}
		c.sent, c.mv.Left, c.mv.Made, c.mv.NoGit = saved.branch, p.left, p.made, p.filesOnly
		if path, knows := r.recordOf(d); knows {
			r.mu.Lock()
			from.Talk = d.conversation
			r.mu.Unlock()
			c.record, c.size = r.recordAt(from)
			if c.record == path {
				c.mv.Talk, c.mv.Knows, c.talk = &from, true, from.Talk
			}
		}
		c.mv.Knows = c.mv.Knows || r.hasTalk(d) != ""
	} else {
		if no := r.noRoomHere(name); no != "" {
			return c, notNowError{errors.New(no)}
		}
		c.mv.Folder = farFolder
		repo, branch, account := was.RepoURL, cmp.Or(before, "agenity/"+farWord(word)), r.farAccount(was)
		if repo == "" {
			return c, errors.New("it has no repository, so nothing of its work can come along")
		}
		depth := "--depth=50"
		if far != nil {
			saved, p, err := r.savesThere(d, far, info)
			if c.kept = p.kept; err != nil {
				return c, err
			}
			repo, branch, account, c.mv.Left, c.mv.Made = far.Repo, saved.branch, far.gitAccount(), p.left, p.made
			if p.refs {
				depth = "" // what they stand on can be old
			}
		}
		c.run, c.sent = nil, branch
		c.spec.Where, c.spec.RepoURL = "", repo
		c.made = r.ownClone(repo, word)
		f, err := r.cloneDeep(c.made, repo, branch, account, depth)
		if err != nil {
			return c, err
		}
		r.nowHas(was.Team, was.For, cloneKey(c.made))
		from.ClaudeHome = cmp.Or(from.ClaudeHome, filepath.Join("agents", from.Home, "home"))
		from.Cwd, from.At, from.Real = f.at, f.at, f.real
		talks := talkDirs(r.claudeHome(&desired{claudeHome: from.ClaudeHome}, ""), f.at, f)[0]
		if err := r.laysHere(f.at, filepath.Join(talks, "memory"), c.kept); err != nil {
			return c, err
		}
		c.spec.folder, c.spec.Cwd = f, f.at
		if far != nil && register.IsClaude(was.AgentSlug) {
			from.Talk, err = r.fetchesRecord(far, func(id string) string { return filepath.Join(talks, id+".jsonl") })
			if err != nil && !errors.Is(err, errLongTalk) {
				return c, err
			}
			if from.Talk != "" {
				c.mv.Talk, c.mv.Knows, c.talk = &from, true, from.Talk
			}
		}
		c.mv.Knows = c.mv.Knows || r.hasTalk(d) != ""
	}
	if !c.mv.Knows {
		c.mv.Orders = r.lastOrders(d)
	}
	return c, nil
}

// notesOf is the folder in which Claude Code keeps what it noted for itself in the folder of an agent of
// here, "" when it noted nothing.
func (r *Runtime) notesOf(e earlier) string {
	home := agentHome(e.Home, r.stateDir)
	if r.sharedHome() {
		home = ""
	}
	for _, dir := range talkDirs(r.claudeHome(&desired{claudeHome: e.ClaudeHome}, home), e.Cwd, folder{at: e.At, real: e.Real}) {
		if _, err := r.ReadDir(filepath.Join(dir, "memory")); err == nil {
			return filepath.Join(dir, "memory")
		}
	}
	return ""
}

// errHasGoneOn: a commit came between two looks into the folder.
var errHasGoneOn = notNowError{errors.New("it is at work in its folder")}

// drops takes back what was made for a move that does not happen now. Nobody has worked in it.
func (r *Runtime) drops(c *carried) {
	if c == nil {
		return
	}
	r.dropsLuggage(c.kept)
	if c.made != "" {
		_ = os.RemoveAll(c.made)
	}
}

// stillLocked says whether the agent did nothing since its work was saved.
func (c *carried) stillLocked(r *Runtime, d *desired) bool {
	if c == nil {
		return true
	}
	runs := r.info[r.byName[d.spec.Name]] != nil
	if !runs && c.to.ByItself && d.stands() {
		return true // nobody works on it until it has its container, and what it had in work goes along
	}
	if !d.work.Turn.IsZero() || len(d.work.Unread) > 0 || runs && r.quietLocked(d, time.Now()) < time.Since(c.began) {
		return false
	}
	if c.record == "" {
		return true
	}
	is, err := os.Stat(c.record)
	return err == nil && is.Size() == c.size
}

// branches are the names for the branch of an agent, in the order in which they are tried: a name
// can be taken at the server by work that is not in this one.
func branches(first, before string, taken map[string]bool) (all []string) {
	if before != "" {
		all = append(all, before)
	}
	for n := 1; len(all) < 10; n++ {
		name := first
		if n > 1 {
			name = fmt.Sprintf("%s-%d", first, n)
		}
		if !taken[name] && name != before {
			all = append(all, name)
		}
	}
	return all
}

func (r *Runtime) othersBranchesLocked(d *desired) map[string]bool {
	taken := map[string]bool{}
	for _, o := range r.desired {
		if o != d {
			taken[o.moves.Branch] = true
			if o.far != nil {
				taken[o.far.Branch] = true
			}
		}
	}
	return taken
}

// saveOrder is what changes.sh gets to send the commits of an agent.
type saveOrder struct {
	Address, User, Password string
	Own                     bool     // nobody else works in this folder, so the branch in it is the agent's
	Taken                   []string // the branches of others
	Branches                []string // to try, in this order
}

type savedWork struct {
	branch string
	head   string // the last commit
}

// saves sends the last commit of an agent to a branch at the Git server, with all below it. What is in
// no commit is not the server's, see luggage.go. The folder, its index and its branches stay as they are.
func (r *Runtime) saves(info *SessionInfo, o saveOrder) (savedWork, error) {
	for _, one := range append([]string{o.Address, o.User, o.Password}, o.Branches...) {
		if strings.ContainsAny(one, "\n\r") {
			return savedWork{}, errors.New("the address or the account of its repository cannot be used")
		}
	}
	if o.Password != "" {
		if err := discovery.Shows(context.Background(), o.Address); err != nil {
			return savedWork{}, fmt.Errorf("its work could not be saved: %w", err)
		}
	}
	order := strings.Join(append([]string{o.Address, o.User, o.Password, strconv.FormatBool(o.Own), strings.Join(o.Taken, " ")}, o.Branches...), "\n") + "\n"
	out := &firstBytes{most: mostAnswer}
	err := r.inItsPlace(context.Background(), info, "save", order, looks, saveTime, out)
	var answer map[string]frame
	if err == nil {
		answer, err = readAnswer(out.kept)
	}
	if err != nil {
		if o.Password != "" {
			err = errors.New(strings.ReplaceAll(err.Error(), o.Password, "…"))
		}
		return savedWork{}, fmt.Errorf("its work could not be saved: %w", err)
	}
	w := savedWork{}
	for line := range strings.Lines(string(answer["facts"].bytes)) {
		switch word, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " "); word {
		case "sent":
			w.branch = value
		case "head":
			w.head = value
		case "none":
			return w, errors.New("it does not work in a repository")
		}
	}
	if w.branch == "" {
		return w, errOddAnswer
	}
	return w, nil
}

var errLongTalk = staysError{error: fmt.Errorf("its conversation is longer than the %d MB that Agenity takes along", mostAlong>>20)}

// fetchesRecord gets the newest conversation of Claude Code out of the container of an agent, into the
// file that at names. The record alone: of the sign-in nothing is in that place. id is "" when there is none.
func (r *Runtime) fetchesRecord(run *farRun, at func(id string) string) (id string, err error) {
	const newest = `cd "$HOME/.claude/projects" 2>/dev/null || exit 0
f=$(ls -t ./*/????????-????-????-????-????????????.jsonl 2>/dev/null | head -n 1)
[ -z "$f" ] || echo "${f##*/} $(($(wc -c <"$f")))"`
	ctx, cancel := context.WithTimeout(context.Background(), saveTime)
	defer cancel()
	in := func(script string, out io.Writer) error {
		err := r.far.host.Run(ctx, run.ID, line.Command{Argv: []string{"/bin/sh", "-c", script}, Env: []string{"HOME=" + farHome}, Dir: farHome}, nil, out)
		if err != nil {
			return fmt.Errorf("its conversation could not be fetched: %w", err)
		}
		return nil
	}
	said := &firstBytes{most: 200}
	if err := in(newest, said); err != nil {
		return "", err
	}
	name, long, _ := strings.Cut(strings.TrimSpace(string(said.kept)), " ")
	size, err := strconv.ParseInt(long, 10, 64)
	one, err2 := uuid.Parse(strings.TrimSuffix(name, ".jsonl"))
	if err != nil || err2 != nil {
		return "", nil
	} else if size > mostAlong {
		return "", errLongTalk
	}
	folder, path, err := r.within(at(one.String()))
	if err != nil {
		return "", err
	}
	defer folder.Close()
	if err := folder.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	f, err := openIn(folder, path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	left := &atMost{f, size}
	if err := in(`exec cat "$HOME"/.claude/projects/*/`+one.String()+`.jsonl`, left); err != nil {
		return "", err
	} else if left.left > 0 {
		return "", errors.New("its conversation came in parts only")
	}
	return one.String(), f.Sync()
}

// atMost takes so many bytes, and drops the rest.
type atMost struct {
	to   io.Writer
	left int64
}

func (a *atMost) Write(p []byte) (int, error) {
	some := p[:min(int64(len(p)), a.left)]
	n, err := a.to.Write(some)
	if a.left -= int64(n); err != nil {
		return n, err
	}
	return len(p), nil
}

// lastOrders is what an agent has to do, for one that does not know its conversation, as goes_on.go
// says it.
func (r *Runtime) lastOrders(d *desired) string {
	r.mu.Lock()
	hooks, team := r.workHooks, d.spec.Team
	r.mu.Unlock()
	var talked, told []SentMessage
	if hooks.Talked != nil {
		talked = hooks.Talked()
	}
	if hooks.Told != nil {
		told = hooks.Told(d.id, team)
	}
	var o open
	r.mu.Lock()
	r.readsTalkLocked(&o, d, talked, told)
	r.mu.Unlock()
	var b strings.Builder
	if o.order != nil {
		fmt.Fprintf(&b, "Your last order:\n\n%s", o.order.quoted(mostOfOrder))
	}
	if len(o.earlier) > 0 {
		b.WriteString("Your orders before that one, the oldest first:\n\n")
		for _, m := range o.earlier {
			b.WriteString(m.quoted(mostOfWords))
		}
	}
	if len(o.said) > 0 {
		b.WriteString("What you said last, the oldest first:\n\n")
		for _, m := range o.said {
			b.WriteString(m.said(mostOfWords))
		}
	}
	return b.String()
}

// ─── the change ──────────────────────────────────────────────────

// movesLocked makes n, which goes on where d stands, the same agent in another place.
func (n *desired) movesLocked(d *desired, c *carried) {
	n.spec.Where, n.spec.Cwd, n.spec.folder = c.spec.Where, c.spec.Cwd, c.spec.folder
	n.spec.RepoURL, n.spec.GitProvider, n.spec.noAccount = c.spec.RepoURL, c.spec.GitProvider, c.spec.noAccount
	n.moves = d.moves
	n.moves.Branch, n.moves.Kept, n.moves.Said = c.sent, c.kept, ""
	if n.far = c.run; n.far != nil {
		n.far.agent, n.far.Branch = n, c.sent
	}
	if d.took != nil {
		n.took.Had, n.took.Stays = maps.Clone(d.took.Had), maps.Clone(d.took.Stays)
	}
	if c.to.ByItself && d.stands() { // it is still to hear what the end of Agenity cut off
		n.work = d.work
	}
	n.took.Back.Moved = true
	n.took.Back.placeOf(d)
	mv := c.mv
	n.took.Moved, n.took.Told, n.took.Wrote = &mv, c.to.ByItself, !d.shift.Made
	n.took.Begin = !mv.Knows && !d.shift.Made && !c.to.ByItself // by itself goes only one that had nothing to do
	if mv.Knows {                                               // it is its own conversation, and nobody else's
		n.took.Since = time.Now()
	}
	if mv.Talk != nil {
		n.conversation = c.talk
		n.before = slices.DeleteFunc(slices.Clone(d.before), func(e earlier) bool { return e.Talk == c.talk })
		if c.spec.Where == "" {
			n.claudeHome = mv.Talk.ClaudeHome
		}
	}
}

// undoneLocked takes back what movesLocked changed outside of the new row, which was not saved.
func (c *carried) undoneLocked(d *desired) {
	if c != nil && c.run != nil {
		c.run.agent, c.run.Branch = d, ""
	}
}

// placeOf keeps in b where d was.
func (b *ranOn) placeOf(d *desired) {
	b.Where, b.Cwd, b.FolderAt, b.FolderReal = d.spec.Where, d.spec.Cwd, d.spec.folder.at, d.spec.folder.real
	b.Repo, b.GitProvider, b.Branch, b.ClaudeHome = d.spec.RepoURL, d.spec.GitProvider, d.moves.Branch, d.claudeHome
}

// placeBack puts d back where the one before it was.
func (d *desired) placeBack(b *ranOn) {
	d.spec.Where, d.spec.Cwd, d.spec.folder = b.Where, b.Cwd, folder{at: b.FolderAt, real: b.FolderReal}
	d.spec.RepoURL, d.spec.GitProvider, d.far, d.claudeHome = b.Repo, b.GitProvider, nil, b.ClaudeHome
}

// moveText is what the briefing says to an agent that has moved.
func (n *desired) moveText() string {
	m := n.took.Moved
	var b strings.Builder
	b.WriteString("## You have moved\n\n")
	if n.spec.Where == "" {
		fmt.Fprintf(&b, "You had a container of your own until now. Now you run in the installation of Agenity again, in the folder `%s`, on the branch `%s`. ", n.spec.Cwd, n.moves.Branch)
	} else {
		fmt.Fprintf(&b, "You worked in `%s` until now, in one container with others. Now you have a container of your own, and your repository is in `%s`, on the branch `%s`. ", m.Folder, farFolder, n.moves.Branch)
	}
	b.WriteString("What you had changed is there, and what was in no commit is in no commit there either. A branch or a stash that no server had is there too, as `kept/...` where its name was taken. " +
		"Paths that you remember begin with the new folder now. A program that you had started has ended, and ")
	if n.spec.Where == "" {
		b.WriteString("what lay beside the repository in your home is in `" + besideHere + "` now. Only settings of programs and `/tmp` did not come along.\n\n")
	} else {
		b.WriteString("files outside of the repository did not come along.\n\n")
	}
	if m.Shared {
		b.WriteString("Others work in the folder where you were. What was in no commit there came along as it lay, so some of it can be theirs: commit only what you have changed yourself. The branches and stashes of that folder stayed there.\n\n")
	}
	if m.NoGit {
		b.WriteString("No git could run in your old folder. So its files came along as they lay, over the newest state of the branch, and your commits that were sent nowhere did not. Look with `git status` and `git diff` what differs, and commit only what you have changed yourself.\n\n")
	}
	if len(m.Left) > 0 {
		b.WriteString("These files of the folder did not come along either, because git leaves them out, they look like a key, or they are too big. Make them again when you need them, and ask the person for a key:\n\n")
		b.WriteString(asList(m.Left))
	}
	if len(m.Made) > 0 {
		b.WriteString("These are made by programs and did not come along. Make them again before you build or test:\n\n" + asList(m.Made))
	}
	if !m.Knows {
		b.WriteString("Your conversation could not come along, so you know nothing of what you did before. ")
		if len(n.tickets) > 0 {
			b.WriteString("Read your ticket " + ticketsText(n.tickets) + " with `agenity.ticket`. ")
		}
		b.WriteString("This is your note:\n\n" + inQuotes(n.took.Note) + m.Orders)
		b.WriteString("Do not do again what is done. When nothing of it is open, wait.\n\n")
	}
	return b.String()
}

// asList is a list of files for an agent.
func asList(files []string) string {
	var b strings.Builder
	for _, name := range files {
		fmt.Fprintf(&b, "- `%s`\n", strings.ReplaceAll(name, "`", "'"))
	}
	return b.String() + "\n"
}

// movedLine is what the person reads who let an agent move.
func (d *desired) movedLine() string {
	line := d.spec.Name + " runs in a container of its own now."
	if d.spec.Where == "" {
		line = d.spec.Name + " runs in this installation again."
	}
	if d.losesTalk() {
		line += " Its conversation did not come along. It has got its orders and its last words again, and knows nothing else of before."
	}
	if left := d.took.Moved.Left; len(left) > 0 {
		const most = 12 // names. The agent has all of them
		more := ""
		if n := len(left) - most; n > 1 {
			left, more = left[:most], fmt.Sprintf(" and %d more", n)
		}
		line += fmt.Sprintf(" These files did not go along: %s%s. They are where they were, in %s.", strings.Join(left, ", "), more, d.took.Moved.Folder)
	}
	return line
}

// losesTalk is whether an agent that has moved could have taken its conversation along, and did not.
func (d *desired) losesTalk() bool {
	return d.took.Moved.Lost || !d.took.Moved.Knows && register.IsClaude(d.spec.AgentSlug)
}

// onTrial says whether d has moved and has not worked there for long enough. Until then its old place
// stands ready with all that it had, so it goes back there when its container ends, and gets no new one.
func (d *desired) onTrial() bool {
	return d != nil && d.took != nil && d.took.Back != nil && d.took.Back.Moved
}

// movedOrGoesBack looks after an agent that has moved, until it runs in its new place.
func (r *Runtime) movedOrGoesBack(d *desired, now time.Time, h *Halt) {
	r.mu.Lock()
	if r.desired[d.id] != d || d.took == nil || d.took.Back == nil || d.shift != nil {
		r.mu.Unlock()
		return
	}
	info, why := r.info[r.byName[d.spec.Name]], r.whyItDoesNot(d, h)
	if r.apart() && d.spec.Where != "" && cmp.Or(d.took.Back.Where, here) == here {
		// It has no place to go back to: nobody runs there any more. And that its account or its money is at its end is no fault of its
		// container. It stays there, the page says what it waits for, and it goes on when that is over.
		why = d.whyNoStart()
	}
	begun := d.spec.Where == "" || d.far != nil && d.far.Begun
	began := time.Time{} // to fetch a large repository takes minutes, and in those its program has not run
	if info != nil {
		began = info.CreatedAt
	}
	if d.far != nil && d.far.began.After(began) {
		began = d.far.began
	}
	switch {
	case why != "" || d.state != stateRuns || info == nil:
	case info.Exited && info.onceMore:
	case info.Exited: // markExited notes how a moment after the end, and then the next look sees it
		why = strings.TrimSuffix(d.ended, ".")
	case d.far != nil && d.far.Asks && r.apart(): // that is its place, and somebody signs in there
	case d.far != nil && d.far.Asks:
		why = "nobody is signed in to its account in the cluster"
	case !begun && now.Sub(info.CreatedAt) > r.far.pace.patience:
		why = "its repository did not get there in time"
	case begun && now.Sub(began) > time.Minute:
		if t := d.took.Moved.Talk; t != nil && d.spec.Where != "" { // it can look things up in it when its container goes away
			d.before = append([]earlier{*t}, d.before[:min(len(d.before), mostBefore-1)]...)
			if d.took.Moved.Knows && d.far != nil && !d.far.heard {
				fmt.Fprintf(os.Stderr, "[agenity-moves] the program of %s has not said whether it goes on with its conversation\n", d.spec.Name)
			}
		}
		if !d.took.Told || len(d.took.Moved.Left) > 0 || d.losesTalk() { // a move by itself is no news, but what it left behind is
			d.took.Says = d.movedLine()
		}
		d.took.Worked, d.took.Told, d.took.Back, d.took.Moved.Talk, d.moves.Failed, d.moves.Later = true, true, nil, nil, 0, time.Time{}
		if d.spec.Where == "" { // it lies in its folder here
			d.moves.Kept = nil
		}
		_ = r.saveLocked(d)
	}
	r.mu.Unlock()
	if why != "" {
		r.goesBack(d, why, now)
	} else {
		r.saysWhy(d)
	}
}

// movesBackLocked completes the row of an agent that goes on where it was, because its move did not
// work. It returns the computer that nobody needs any more.
func (r *Runtime) movesBackLocked(d *desired, was desired, b *ranOn, why string, now time.Time) *farRun {
	if !b.Moved {
		return nil
	}
	mv, name := *was.took.Moved, d.spec.Name
	fmt.Fprintf(os.Stderr, "[agenity-moves] %s goes on where it was: %s\n", name, visible(why))
	d.placeBack(b)
	d.took.Says = fmt.Sprintf("%s could not move: %s. It goes on where it was.", name, why)
	if mv.ByItself {
		if r.apart() { // it has just been tried, and that counts
			d.behind = cmp.Or(d.behind, outSoon)
		}
		d.took.Says = r.countsLocked(d, cmp.Or(was.spec.Where, here), errors.New(why), now)
	}
	d.took.Begin, d.took.Text = false, ""
	d.took.Moved = &moved{Back: true, ByItself: mv.ByItself}
	d.moves.Branch, d.moves.Kept = b.Branch, nil
	if c := d.work.Cut; c != nil { // what ended there took nothing of its work along: that is here
		back := *c
		back.Why, back.Memory, back.Empty = "", false, false
		d.work.Cut = &back
	}
	if b.Where != "" { // its container is gone, but its work and its conversation are here
		d.took.Moved.Talk, d.took.Moved.Knows, d.took.Moved.Folder = mv.Talk, mv.Talk != nil || d.moves.OpenCode != nil, mv.Folder
		d.moves.Branch, d.moves.Kept = was.moves.Branch, was.moves.Kept
		if mv.Talk != nil {
			d.conversation = mv.Talk.Talk
		}
	}
	if was.far != nil && was.far.place.Place == nil { // it did not get as far as a start in this Agenity
		was.far.place = r.far.places[was.spec.Where]
	}
	return was.far
}

// begins is the first word for an agent that has moved, or did not after all. Without anything to do
// it hears nothing: its briefing says where it is.
func (m *moved) begins(begin bool, came string) string {
	switch {
	case !begin && came == "":
		return ""
	case m.Back:
		return "You were to move to another place, and stay where you were." + came
	case begin:
		return "You have moved. Your briefing says to where, and with what you go on. Begin with it now." + came
	}
	return "You have moved. Your briefing says to where." + came
}

// ─── what the computer gets, and what it gives back ──────────────

// talkAlong is the record with which the program of an agent that has moved begins there, nil for none.
func (r *Runtime) talkAlong(d *desired) *earlier {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d.spec.Where == "" || d.took == nil || d.took.Worked || d.took.Moved == nil || d.took.Moved.Talk == nil {
		return nil
	}
	e := *d.took.Moved.Talk
	return &e
}

// saysHowItBegan are the settings with which Claude Code says there whether it goes on with the conversation
// that came along. That it lies in the right folder with all its messages does not say so.
func saysHowItBegan() []any {
	return []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "timeout": 30,
		"command": "curl -fsS -m 20 -X POST --data-binary @- " + farAddress + "/conversation >/dev/null 2>&1; exit 0"}}}}
}

// beganWith hears that. "startup" is a new conversation. Later the program can begin one because somebody wants
// it (/clear), and says so.
func (r *Runtime) beganWith(run *farRun, said []byte) {
	var began struct{ Source string }
	if json.Unmarshal(said, &began) != nil || began.Source == "" {
		return
	}
	r.mu.Lock()
	run.heard = true
	d := run.agent
	r.mu.Unlock()
	if began.Source == "startup" {
		r.beganEmpty(d)
	}
}

// beganEmpty notes that the program of an agent did not take the conversation that came along with it. The agent
// hears its orders and its last words, as after the loss of its container (goes_on.go), and the person reads it.
// Of one that has moved they read it when the move has worked (movedLine), or at once when it has already.
func (r *Runtime) beganEmpty(d *desired) {
	orders := r.lastOrders(d)
	r.mu.Lock()
	moved, kept := d.took.knows(), d.moves.Kept != nil && d.moves.Kept.Talk != "" || d.moves.OpenCode != nil
	if r.desired[d.id] != d || !moved && !kept {
		r.mu.Unlock()
		return // this is known
	}
	if moved {
		if d.took.Moved.Knows, d.took.Moved.Lost, d.took.Moved.Orders = false, true, orders; d.took.Worked {
			d.took.Says = d.movedLine()
		}
	}
	d.forgetsRecordLocked() // an agent on OpenCode has handed over its new one by now, see lostTalk
	c := cut{At: time.Now(), Own: true}
	if d.work.Cut != nil {
		c = *d.work.Cut
	}
	c.Empty, c.Moved, d.work.Cut = true, c.Moved || moved, &c
	if info := r.info[r.byName[d.spec.Name]]; info != nil {
		info.Resumed = false
	}
	_ = r.saveLocked(d)
	r.wakeShifts()
	name := d.spec.Name
	r.mu.Unlock()
	fmt.Fprintf(os.Stderr, "[agenity-moves] the program of %s began in its new container without the conversation that came along\n", name)
	if !moved {
		r.tellPerson(d, name+" could not go on with its conversation in its new container, so it began a new one. Its files are there, it has got its orders and its last words again, and it knows nothing else of before.")
	}
}

// sendsTalk sends that record into the home of the agent there. It is not held in memory.
func (r *Runtime) sendsTalk(w io.Writer, run *farRun) {
	a := r.goesAlong(run.agent)
	if a == nil || a.path == "" {
		return
	}
	f, err := r.Open(a.path)
	if err != nil {
		return // Claude Code says there that it does not find it, and the agent goes back
	}
	defer f.Close()
	out := tar.NewWriter(w)
	at := ".claude/projects/" + projectDir(farFolder) + "/" + a.talk + ".jsonl"
	if out.WriteHeader(&tar.Header{Name: at, Mode: 0o600, Size: a.size, ModTime: time.Now()}) == nil {
		if _, err := io.CopyN(out, f, a.size); err == nil {
			_ = out.Close()
		}
	}
}

// savesThere packs what an agent in the cluster has in no commit, and sends its commits to its branch, the
// only one that it can push to. When it has changed what it had sent already (git commit --amend), nothing
// is forced: they go to the next free one, and that is its branch from then on. Of one that works in no
// repository of Agenity all goes along as it lies.
func (r *Runtime) savesThere(d *desired, run *farRun, info *SessionInfo) (saved savedWork, p packed, err error) {
	if p, err = r.packs(info, packOrder{ends: true, alone: true, whole: run.Repo == "", most: mostLuggage}); err != nil || run.Repo == "" {
		return saved, p, err
	}
	r.mu.Lock()
	first, before := "agenity/"+farWord(cmp.Or(d.place, d.home, d.spec.Name)), run.Branch
	all := branches(first, before, r.othersBranchesLocked(d))
	r.mu.Unlock()
	for _, branch := range all {
		r.mu.Lock()
		run.saves = branch
		r.mu.Unlock()
		if saved, err = r.saves(info, saveOrder{Address: farAddress + farRepository, Branches: []string{branch}}); err == nil || !strings.Contains(err.Error(), "[rejected]") {
			break
		}
	}
	if err == nil && saved.head != p.head {
		err = errHasGoneOn
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	run.saves = ""
	if err == nil && saved.branch != before && r.desired[d.id] == d {
		run.Branch, d.moves.Branch = saved.branch, saved.branch
		err = r.saveLocked(d)
	}
	return saved, p, err
}

func (r *Runtime) pushesTo(run *farRun) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return cmp.Or(run.saves, run.Branch)
}

// savesFar keeps the work of an agent in the cluster before its container goes away: whoever goes on
// with it begins in a new one, with its branch and its luggage. As long as something lies only in the old
// one it returns false, and the container stays, however long that takes. began is when it looked: whoever
// has worked since then is asked again.
func (r *Runtime) savesFar(d *desired, now time.Time) (began time.Time, saved bool) {
	began = time.Now()
	r.mu.Lock()
	run, info, sh := d.far, r.info[r.byName[d.spec.Name]], d.shift
	runs := info != nil && !info.Exited
	if run != nil {
		run.anew = true
	}
	if run == nil || !run.Begun || sh == nil {
		r.mu.Unlock()
		return time.Time{}, true
	} else if now.Before(sh.again) || runs && r.quietLocked(d, now) < stillEnough { // it says its last words: the next look
		r.mu.Unlock()
		return began, false
	}
	r.mu.Unlock()
	err := r.keeps(run, true, 1)
	r.mu.Lock()
	if err == nil && runs && r.quietLocked(d, time.Now()) < time.Since(began) {
		err = errHasGoneOn
	}
	if err != nil && err != error(errHasGoneOn) {
		sh.again = now.Add(savesAgain)
	}
	r.mu.Unlock()
	if err != nil {
		r.containerStays(d, sh, err, now)
		return began, false
	} else if !runs { // nobody has done anything meanwhile
		return time.Time{}, true
	}
	return began, true
}

const staysThereText = "Nobody can go on with your work in another container now, because it could not be saved: %s. When you can make that right, do it."

// containerStays is after a try to save the work of a container that did not work. What nobody but the
// agent or a person can change is said at once, and all else when it has been so for a while.
func (r *Runtime) containerStays(d *desired, sh *shift, err error, now time.Time) {
	why := strings.TrimSuffix(err.Error(), ".")
	r.mu.Lock()
	name := d.spec.Name
	if definite := (staysError{}); !errors.As(err, &definite) && (now.Sub(sh.Asked) < waitsToSave || err == error(errHasGoneOn)) || r.desired[d.id] != d || d.shift != sh {
		r.mu.Unlock()
		fmt.Fprintf(os.Stderr, "[agenity-shifts] %s: %s\n", name, why)
		return
	}
	if sh.To != nil { // a person chose it, and can choose again
		r.mu.Unlock()
		r.staysAsItIs(d, fmt.Sprintf("%s cannot leave its container now, because its work could not be saved: %s.", name, why))
		return
	}
	used, reset, _ := r.shifts.meterOf(d.spec.ClaudeAccount).used(now)
	said, rests := d.moves.Said == why, used >= r.shiftRules().From && reset.After(now)
	if d.moves.Said = why; rests && d.rests == nil {
		d.rests = &reset
	} else if !rests { // it has room on its subscription, so it can go on, and make right what is wrong
		d.shift = nil
	}
	_ = r.saveLocked(d)
	r.mu.Unlock()
	if !rests {
		r.sayTo(d, fmt.Sprintf(staysThereText, why)+" Go on with your work.")
	} else if !said {
		r.sayTo(d, fmt.Sprintf(staysThereText, why))
	}
	if said {
		return
	}
	then := "It goes on there."
	if rests {
		then = "This is tried again and again, and else it goes on there " + timeFor(reset) + "."
	}
	r.tellPerson(d, fmt.Sprintf("%s stays in its container, because its work could not be saved: %s. Nothing of it is lost. %s", name, why, then))
}

// ─── another subscription, for one in the cluster ────────────────

// roomsFor are the subscriptions that an agent can go on with where it is: in the cluster only those
// that somebody has signed in to there.
func (r *Runtime) roomsFor(d *desired, all []room) []room {
	if d.spec.Where == "" {
		return all
	}
	return slices.DeleteFunc(slices.Clone(all), func(s room) bool {
		return s.id != d.spec.ClaudeAccount && (s.maker != "" || !r.signedInThere(s.id))
	})
}

// handsOverLocked is the beginning of a hand-over because of the subscription. An agent in the cluster
// comes back into this installation first when nobody is signed in there to one that has room: there it
// would stand still, and here it goes on. It is nil when the next one would start here and could read what no agent may, and when
// nobody has let in whoever ordered its work: then it waits for its own subscription.
func (r *Runtime) handsOverLocked(d *desired, all []room, lead bool) *shift {
	from, by := d.spec.ClaudeAccount, d.spec.order()
	goes, where := &shift{}, d.spec.Where
	if where != "" && r.next(all, by, from, lead, d.took) != "" && r.next(r.roomsFor(d, all), by, from, lead, d.took) == "" {
		where = here
		goes.To = &wanted{Onto: d.runsOnto(), Where: here, ByItself: true}
	}
	if r.couldReadLocked(SpawnSpec{Where: where}) != nil || r.notLetInLocked(SpawnSpec{For: d.spec.For}) != nil {
		return nil
	}
	return goes
}
