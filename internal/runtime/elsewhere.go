package runtime

import (
	"archive/tar"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/ptyhost/agentcatalog"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/register"
)

// Agents that run on another computer: in a Pod of their own, or in a container at a place of a connector.
//
// Such an agent is an order to a place (internal/places). Its container calls home over one
// line (internal/line), and over that line it gets all that it has: its terminal, its briefing,
// the tools of Agenity, the way to its model, and its repository (git_elsewhere.go). Who asks is
// decided by the line. So nothing in the container opens anything: no key, no sign-in of a
// person, no token but the one that opened its line and works once.
//
// The run of an agent (farRun) is saved with it. An Agenity that was started anew lets its
// container in by the key that it had, and the agent has gone on meanwhile. When the computer
// goes away the agent is gone with it: whoever started it is told, and what it pushed is on
// its branch. In the cluster of the installation the agent gets a new container by itself then,
// see lost.

// In the container. Tests have others.
var (
	farHome    = "/home/agent"
	farFolder  = farHome + "/work"
	farAddress = "http://127.0.0.1:9090"   // where it finds Agenity, see line.Guest
	farClaude  = signInAt                  // the folder with the sign-in of its account, where the place has it
	farProgram = "/usr/local/bin/chepherd" // Agenity itself, in the agent image
)

const (
	farRepository = "/repository.git"
	farTerminal   = "agent"
	farCPUs       = 2
	farMemoryMiB  = 4096
)

// farPace are the times that count. Tests shorten them.
type farPace struct {
	patience time.Duration // from the order until the container has called home
	look     time.Duration // between two looks at an agent
	away     time.Duration // without a line, until the page says so
	calls    time.Duration // from when the container runs until it has called home, without a word to anybody
}

// FarPlace is a place that is not this installation.
type FarPlace struct {
	places.Place
	// Door is where a container there calls home, see line.Door. "" when it cannot.
	Door string
	// Deaf says why a container would find nobody at Door, "" when it finds Agenity.
	Deaf string
	// Image is that of the agents, "" when the place knows it.
	Image string
	// Stranger: people that nobody here knows can read what runs there.
	Stranger bool
	// Brought: the installation set this place up. See Setup.MayRunIn.
	Brought bool
	// SignIns: it is the cluster of this installation, and has the folders of the accounts to which a
	// program signs in itself. Without Apart they are those of Claude, as this installation has them.
	// See signInThere.
	SignIns bool
	// Apart, with SignIns: it has folders of its own for them, which Agenity does not see. Somebody
	// signs in once for each account, in the terminal of the first agent. See accountThere.
	Apart bool
}

// elsewhere is what the daemon needs for them. mu of the Runtime guards runs, offers and signs.
type elsewhere struct {
	is     string // which Agenity this is: the next one is another
	host   *line.Host
	places map[string]FarPlace // by the ID in the register
	runs   map[string]*farRun  // by its ID
	ready  map[string]*farRun  // the same, ordered for an agent that is about to move; see moves.go
	offers map[string]*offer   // by place
	signs  map[string]*signRun // by its ID, see signs_in_there.go
	ended  map[string]bool     // the runs that this Agenity has given up, by their ID
	read   bool                // LoadAgents has read whose containers there are
	pace   farPace
}

// farRun is one container of one agent. What has a name in JSON is saved with the agent.
type farRun struct {
	ID     string `json:"id"`               // of the order and of the line
	At     string `json:"at,omitempty"`     // what the place calls it, "" until it took the order
	Key    string `json:"key,omitempty"`    // with it the container finds back in; "" until it came
	Begun  bool   `json:"begun,omitempty"`  // the program of the agent, after all that comes before it
	Repo   string `json:"repo,omitempty"`   // the only repository that it reaches with an account
	Branch string `json:"branch,omitempty"` // the only one that it can push to
	saves  string // the one instead, while Agenity saves its work, see savesThere
	// Account is the one at the git server, and NoAccount says that whoever started the agent
	// has none for this repository either. When it is one of an App, that stands in App, and Account is
	// what a version before 0.37.0 can work with, see savedProject.
	Account   boundAccount `json:"account,omitzero"`
	App       boundAccount `json:"app,omitzero"`
	NoAccount bool         `json:"no_account,omitempty"`
	Paid      time.Time    `json:"paid,omitzero"` // until when its computer is counted
	// SignIn is the account whose folder it has, "" when somebody signs in in its terminal.
	SignIn string `json:"sign_in,omitempty"`
	Keeps  string `json:"keeps,omitempty"` // see places.Status
	// Talk is its conversation when Agenity speaks with its program, "" when that is in its terminal.
	Talk  drive.Conversation `json:"talk,omitempty"`
	Moves bool               `json:"moves,omitempty"` // it was ordered for an agent that ran elsewhere until then
	// Asks: it waits until somebody signs in. Its program has said there that nobody is.
	Asks bool `json:"asks,omitempty"`
	// Worked: its program had something to do. Whole: it began with all that the container before it had.
	Worked bool `json:"worked,omitempty"`
	Whole  bool `json:"whole,omitempty"`
	// Record is where the conversation of a Claude Code lies there, as its hooks say.
	Record string `json:"record,omitempty"`

	brings     *luggage  // what is laid into its folder at the start, see luggage.go
	began      time.Time // its program, as far as this Agenity has seen that
	since      time.Time // then: when this Agenity began to wait for it,
	signed     bool      // and that somebody is signed in there
	heard      bool      // its program has said how its conversation began, see beganWith
	talk       string    // the conversation that it brings, when this Agenity has started it
	place      FarPlace
	order      places.Order
	agent      *desired
	session    string
	credential string // what its calls show to the tool server. It never leaves the daemon
	files      []byte // its home at the start
	terminal   *line.Terminal
	begins     chan struct{}
	now        places.Status
	cutOff     bool       // the Agenity before this one ended while its agent was being started
	turned     string     // why Agenity did not let it in
	saving     sync.Mutex // see keeps_work.go
	gives      bool       // nothing is saved: its agent goes on where it was, with what is there
	lets       bool       // somebody has said that what cannot be saved may be lost
	anew       bool       // the next one begins a new conversation when this one is too long to go along
	again      time.Time  // before that nobody tries again to end it, see staysThere
	gone       bool       // it went away with all that was in it
	refused    bool       // its program does not go on with the conversation that came along
	others     bool       // its conversation is that of one that did not start, and not the agent's
	end        sync.Mutex
	ended      bool
	still      error // why it may still run after its end
}

// FarState is what a person sees of an agent on another computer.
type FarState struct {
	Place string `json:"place"` // its name for people
	// State is waiting, fetching, starting, sign_in, runs or away.
	State string `json:"state"`
	Says  string `json:"says,omitempty"`
	Keeps string `json:"keeps,omitempty"` // what its computer keeps for it, a sentence
}

// farName begins the name of an order for an agent. By it an Agenity knows its own again where
// others order too, and programs that are no agents are left alone.
func (r *Runtime) farName() string {
	return "agent-" + r.instanceUUID[:min(len(r.instanceUUID), 8)] + "-"
}

// RunElsewhere lets agents run in other places too. It is called before LoadAgents.
func (r *Runtime) RunElsewhere(host *line.Host, all map[string]FarPlace) {
	r.mu.Lock()
	r.far = elsewhere{is: uuid.NewString(), host: host, places: all, runs: map[string]*farRun{}, offers: map[string]*offer{}, ended: map[string]bool{}, pace: farPace{15 * time.Minute, 5 * time.Second, time.Minute, 2 * time.Minute}}
	r.mu.Unlock()
	host.OnKey = r.farKey
	host.OnRefused = func(id, why string) {
		fmt.Fprintf(os.Stderr, "[agenity-elsewhere] a container is not let in as %s: %s\n", id, why)
		r.mu.Lock()
		defer r.mu.Unlock()
		if run := r.far.runs[id]; run != nil {
			run.turned = why
		}
	}
	// The agents come back one after the other, and each takes some seconds. The containers of the
	// last ones wait for that, and lose nothing.
	host.Later = func(id string) bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		for _, d := range r.desired {
			if d.far != nil && d.far.ID == id {
				return d.far.Key != "" // also of one that is stopped: its work is saved first, see endsLeft
			}
			if d.shift != nil && d.shift.Run != nil && d.shift.Run.ID == id { // ordered for its move
				return d.shift.Run.Key != ""
			}
		}
		return !r.far.ended[id] && !r.knowsAllLocked()
	}
}

// PlacesElsewhere names the places anew, after a person has added or taken away one. An agent that
// runs in one that is gone goes on there, and what ends it knows the way.
func (r *Runtime) PlacesElsewhere(all map[string]FarPlace) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.far.places = all
}

// knowsAllLocked says whether a container that belongs to no agent here belongs to nobody. It can be
// that of an agent when the agents could not be read, or one of them. Whoever does not know that turns
// no container away and stops none: it would end with all that was not pushed.
func (r *Runtime) knowsAllLocked() bool {
	for _, d := range r.desired {
		if d.unread {
			return false
		}
	}
	return r.far.read
}

// TidyPlaces stops what an earlier Agenity has left in the places and nobody knows any more: it
// would run, and cost, for ever. It is called when all agents have been read, and the accounts
// of the places can be.
func (r *Runtime) TidyPlaces() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id := range r.far.places {
		go r.sweep(id)
	}
}

func (r *Runtime) sweep(place string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	r.mu.Lock()
	at := r.far.places[place]
	r.mu.Unlock()
	there, err := at.List(ctx)
	if err != nil {
		if code := places.CodeOf(err); code != places.Off && code != places.NoAccount {
			fmt.Fprintf(os.Stderr, "[agenity-elsewhere] what runs in the place %s is not known: %v\n", place, err)
		}
		return
	}
	known := map[string]bool{}
	var left []*desired // they do not come back
	r.mu.Lock()         // after the list: what was ordered since is not in it
	for _, d := range r.desired {
		if d.far == nil {
			continue
		}
		known[d.far.ID], known[d.far.At] = true, true
		if d.stopped && d.spec.Where == place && r.far.runs[d.far.ID] == nil {
			left = append(left, d)
		}
	}
	for _, run := range r.far.runs { // also those that are being stopped
		known[run.ID], known[run.At] = true, true
	}
	for _, run := range r.readyRunsLocked() {
		known[run.ID], known[run.At] = true, true
	}
	for _, sign := range r.far.signs {
		known[sign.id], known[sign.at] = true, true
	}
	all := r.knowsAllLocked()
	r.mu.Unlock()
	for _, d := range left {
		r.endsLeft(d, false)
	}
	for _, s := range there {
		if !strings.HasPrefix(s.Name, r.farName()) || known[s.ID] || s.State.Over() {
			continue
		}
		if !all {
			fmt.Fprintf(os.Stderr, "[agenity-elsewhere] %s in the place %s goes on: nobody knows whose it is until all agents can be read\n", s.Name, place)
		} else {
			fmt.Fprintf(os.Stderr, "[agenity-elsewhere] stops %s in the place %s: no agent belongs to it\n", s.Name, place)
			if err := at.Stop(ctx, s.ID); err != nil {
				fmt.Fprintf(os.Stderr, "[agenity-elsewhere] %s in the place %s still runs: %v\n", s.Name, place, err)
			}
		}
	}
}

// offer is what a place said last about an order for an agent.
type offer struct {
	why, code string
	at        time.Time
	accounts  []AccountChoice // that it had then
	asked     chan struct{}   // closed when the answer is there; nil while nobody asks
}

const offerHolds = time.Minute

// farOffer says in a sentence why no agent can start in a place now, "" when one can. It
// answers with what is known and asks again when that is old. For the first answer, and the first
// with another account, it waits, but no longer than ctx.
func (r *Runtime) farOffer(ctx context.Context, id string, accounts []AccountChoice) (why, code string) {
	r.mu.Lock()
	place, is := r.far.places[id]
	if !is {
		r.mu.Unlock()
		return "This installation has no way there. Whoever runs it can set one up.", places.NotPossible
	}
	o := r.far.offers[id]
	if o == nil || !slices.Equal(o.accounts, accounts) {
		o = &offer{accounts: accounts}
		r.far.offers[id] = o
	}
	if o.asked == nil && time.Since(o.at) > offerHolds {
		asked := make(chan struct{})
		o.asked = asked
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			err := place.offers(ctx, farOrder(places.Standard))
			r.mu.Lock()
			defer r.mu.Unlock()
			o.why, o.code, o.at, o.asked = "", "", time.Now(), nil
			if err != nil {
				o.why, o.code = sentence(err), cmp.Or(places.CodeOf(err), places.NotReached)
			}
			close(asked)
		}()
	}
	asked, first := o.asked, o.at.IsZero()
	r.mu.Unlock()
	if asked != nil && first {
		select {
		case <-asked:
		case <-ctx.Done():
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if o.at.IsZero() {
		return "It has not answered yet.", places.NotReached
	}
	return o.why, o.code
}

// farPlace says what the computer of one agent costs there in an hour, and whether the
// installation set the place up.
func (r *Runtime) farPlace(place string) (usd float64, brought bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p, is := r.far.places[place]; is {
		return p.Cost(farOrder(places.Standard)), p.Brought
	}
	return 0, false
}

// offers is Offers of the place, and whether a container there finds this Agenity.
func (p FarPlace) offers(ctx context.Context, o places.Order) error {
	if p.Deaf != "" {
		return &places.Refusal{Code: places.NotPossible, Message: p.Deaf}
	}
	if err := p.Offers(ctx, o); err != nil {
		return err
	}
	if p.Door == "" {
		return &places.Refusal{Code: places.NotPossible, Message: "An agent there finds its Agenity through a hub, and this installation has none. Whoever runs it can name one (--hub-url)."}
	}
	return nil
}

// sentence makes one of an error. A first word such as iPhone stays as it is.
func sentence(err error) string {
	text := strings.TrimSuffix(err.Error(), ".") + "."
	if word, _, _ := strings.Cut(text, " "); word == strings.ToLower(word) {
		text = strings.ToUpper(text[:1]) + text[1:]
	}
	return text
}

func farOrder(level places.Level) places.Order {
	return places.Order{CPUs: farCPUs, MemoryMiB: farMemoryMiB, Stays: true, Internet: true, Level: level, Arguments: []string{"agenity", "elsewhere"}}
}

// runsElsewhere says whether a program works on another computer: one whose model comes
// through Agenity, and one that signs in itself, which a person does inside the container. All
// others need a key of the person beside them.
func runsElsewhere(p register.Program) bool { return p.AnySource || signerFor(p.ID) != nil }

// checkFar says why this agent cannot start in its place, before anything is ordered.
func (r *Runtime) checkFar(ctx context.Context, spec *SpawnSpec) (FarPlace, places.Order, error) {
	r.mu.Lock()
	place, is := r.far.places[spec.Where]
	r.mu.Unlock()
	order := farOrder(places.Standard)
	if !is {
		return place, order, fmt.Errorf("there is no way to the place %q here", spec.Where)
	}
	program, _ := register.Current().Program(spec.AgentSlug)
	if !runsElsewhere(program) {
		return place, order, fmt.Errorf("%s needs its key beside it, and no key of a person goes to another computer. It runs in this installation only. Elsewhere run the programs that sign in themselves and those that take a model of any maker", cmp.Or(program.Name, spec.AgentSlug))
	}
	if program.AnySource {
		runs := cmp.Or(r.modelOf(program, *spec), r.firstModel(program, spec.order()))
		if source, ok := sourceOf(program, runs); !ok || !r.gated(program, source, *spec) {
			return place, order, fmt.Errorf("%w for the model of this agent. On another computer an agent reaches its model only through Agenity, so Agenity needs the key. Add one under Accounts", ErrNoKey)
		}
	}
	if len(spec.AgentArgs) > 0 {
		return place, order, errors.New("an agent on another computer starts without arguments of its own and goes on with no conversation of here")
	}
	if spec.RepoURL != "" {
		address, user, password := CutUserPart(spec.RepoURL)
		repo := normalizeRepoURL(withoutPassword(address))
		if password != "" { // that somebody typed: it goes where all the others are
			if _, err := keepGitLogin(r.stateDir, repo, user, password, spec.For); err != nil {
				return place, order, fmt.Errorf("the password in the address of the repository cannot be stored: %w", err)
			}
		}
		if GitServer(repo) == "" {
			return place, order, fmt.Errorf("an agent on another computer gets its repository over https, and %s is no such address", repo)
		}
		spec.RepoURL = repo
		if place.Stranger && !publicRepository(ctx, repo) {
			order.Level = places.Sealed
		}
	}
	r.mu.Lock()
	runs := spec.desired != nil && spec.desired.far != nil
	r.mu.Unlock()
	if runs { // since before this Agenity: then the place does not have to take anything
		return place, order, nil
	}
	return place, order, place.offers(ctx, order)
}

// spawnFar is Spawn for an agent on another computer: no folder, no container and no sign-in of
// here has a part in it.
func (r *Runtime) spawnFar(spec SpawnSpec) (*SessionInfo, *session.Session, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	spec.Cwd, spec.folder = "", folder{}
	place, order, err := r.checkFar(ctx, &spec)
	if err == nil {
		err = r.comesInto(&spec)
	}
	if err != nil {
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
	registered := false
	defer func() {
		if !registered {
			r.giveBack(spec.Name, id, d, spec.desired == nil)
		}
	}()
	return r.startFar(d, spec, id, place, order, &registered)
}

// inFarPlace runs a script in the folder of an agent on another computer.
func (r *Runtime) inFarPlace(ctx context.Context, run *farRun, argv []string, stdin string, length time.Duration, out io.Writer) error {
	seconds := strconv.FormatFloat(length.Seconds(), 'f', -1, 64)
	err := r.far.host.Run(ctx, run.ID, line.Command{Argv: append([]string{"timeout", "-k", "2", seconds}, argv...), Dir: farFolder}, strings.NewReader(stdin), out)
	var failed *line.Failed
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil, errors.As(err, &failed) && (failed.Code == 124 || failed.Code == 137):
		return ErrSlowLook
	case errors.Is(err, line.ErrNotExpected):
		return ErrNoPlace
	}
	return fmt.Errorf("git could not be asked: %s", visible(err.Error()))
}

// startFar is the part of a start that the place has to do with.
func (r *Runtime) startFar(d *desired, spec SpawnSpec, id string, place FarPlace, order places.Order, registered *bool) (*SessionInfo, *session.Session, error) {
	fail := func(err error) (*SessionInfo, *session.Session, error) {
		return nil, nil, fmt.Errorf("runtime.Spawn: %w", err)
	}
	program, _ := register.Current().Program(spec.AgentSlug)
	catalog, err := agentcatalog.Lookup(spec.AgentSlug)
	if err != nil {
		return fail(fmt.Errorf("%w %q: %w", errUnknownAgent, spec.AgentSlug, err))
	}
	run, goes, err := r.farOfBefore(d, place)
	if err != nil {
		return fail(err)
	}
	begins := !goes || run.Moves && !run.Begun // its program is not there yet
	if !goes {
		if err := r.signInThere(&spec, place); err != nil {
			if waitsForOwnSignIn(err) {
				r.waitsForSignIn(d, "", spec)
			}
			return fail(err)
		}
		run = &farRun{ID: "agent-" + uuid.NewString(), Repo: spec.RepoURL, NoAccount: spec.noAccount, SignIn: spec.account}
		run.Account, run.App = r.farAccounts(spec)
	}
	brings := ""
	if begins {
		if a := r.goesAlong(d); a != nil && a.path != "" {
			brings = a.talk
		} else if a != nil {
			r.beganEmpty(d) // its record went away meanwhile, or is too long by now
		}
		if r.goesOver(d, spec, program) {
			brings = r.hasTalk(d)
		}
	}
	talkOf := talk{}
	if register.IsClaude(spec.AgentSlug) {
		talkOf.id = brings
	}
	if err := r.willStart(d, talkOf); err != nil {
		return fail(err)
	}
	credential := r.newCredential(id, d.id, spec.Name)
	r.mu.Lock() // one that was ordered for a move is in the list of those that are ready
	run.place, run.agent, run.session, run.begins, run.credential, run.talk = place, d, id, make(chan struct{}), credential, brings
	r.mu.Unlock()
	if run.Begun {
		close(run.begins)
		if place.Apart { // of a version that kept no note
			r.noteThere(run.SignIn, true)
		}
	}
	r.mu.Lock()
	if run.Repo != "" && run.Branch == "" {
		run.Branch = cmp.Or(d.moves.Branch, r.farBranchLocked(run, d.place))
	}
	d.far, r.far.runs[run.ID], d.moves.Branch, run.brings = run, run, run.Branch, d.moves.Kept
	if begins {
		run.Whole = d.moves.Whole
	}
	run.cutOff = goes && !run.Begun && r.far.ready[run.ID] == nil
	delete(r.far.ready, run.ID)
	spec.runsOn = cmp.Or(r.modelOf(program, spec), r.firstModel(program, spec.order()))
	d.runsOn = spec.runsOn
	_ = r.saveLocked(d) // before the order: else nobody knows whose it is when Agenity ends now
	r.mu.Unlock()

	argv, env := r.farCommand(catalog, program, spec, run)
	if brings != "" && register.IsClaude(spec.AgentSlug) {
		argv, env = append(argv, "--resume", brings), append(env, "CLAUDE_CODE_RESUME_THRESHOLD_MINUTES=5000000")
	}
	if register.IsClaude(spec.AgentSlug) {
		var began []any
		if brings != "" {
			began = saysHowItBegan()
		}
		argv = append(argv, "--settings", farHooks(began))
	}
	if argv, err = r.overThere(d, spec, program, run, begins, argv, slices.Index(argv, catalog.Binary)); err != nil {
		_ = r.endFar(run)
		return fail(err)
	}
	if run.files, err = r.farFiles(program, spec, run); err != nil {
		_ = r.endFar(run)
		return fail(err)
	}
	if goes {
		if up, _ := r.far.host.Line(run.ID); !up { // else it is in already
			r.far.host.Admit(run.ID, run.Key)
		}
	} else {
		if err = r.orders(run, order, d.place); err != nil {
			_ = r.endFar(run)
			r.mu.Lock()
			delete(r.far.offers, spec.Where) // it is not as it said
			if no := (*places.Refusal)(nil); spec.desired != nil && errors.As(err, &no) && no.Later {
				d.attempts = max(d.attempts-1, 0) // it did nothing wrong: it is tried until there is room
				_ = r.saveLocked(d)
			}
			r.mu.Unlock()
			return fail(err)
		}
		r.mu.Lock()
		run.At, run.Keeps = run.now.ID, run.now.Keeps
		_ = r.saveLocked(d)
		r.mu.Unlock()
	}
	run.order = order

	// The session is there at once, and the program in it when the container has called home.
	run.terminal = r.far.host.Terminal(run.ID, farTerminal, &line.Command{Argv: argv, Env: env, Dir: farHome, Rows: 24, Cols: 80})
	var s *session.Session
	if run.Talk != "" {
		if s, err = r.talksWith(id, d, spec, program, run.Talk, farFolder, run.terminal, run.begins); err != nil {
			_ = r.endFar(run)
			return fail(err)
		}
	} else {
		s = session.Of(id, run.terminal, session.Spec{RingBytes: spec.RingBytes})
		source, _ := sourceOf(program, spec.runsOn)
		answering.Store(s, &underWay{words: readyWords(program, source), asks: program.Asks, begins: run.begins})
		s.Starting(true)
		go AnswerFirstQuestions(s)
	}

	statSheet := DefaultStatSheet(string(spec.Role))
	statSheet.ModelTier = cmp.Or(spec.StatSheet.ModelTier, statSheet.ModelTier)
	statSheet.TokenBudgetUSD = cmp.Or(spec.StatSheet.TokenBudgetUSD, statSheet.TokenBudgetUSD)
	info := &SessionInfo{
		ID: id, Name: spec.Name, AgentSlug: spec.AgentSlug, Team: spec.Team, Role: spec.Role,
		CreatedAt: time.Now().UTC(), SystemPrompt: spec.SystemPrompt, StatSheet: statSheet, NoMap: true,
		RepoURL: run.Repo, Branch: run.Branch,
		Where: spec.Where, Far: &FarState{Place: r.placeName(spec.Where), State: string(places.Waiting), Says: cmp.Or(run.now.Reason, "It is ordered."), Keeps: run.Keeps},
		CameBack: spec.cameBack, Resumed: !begins || brings != "", container: spec.place, goesOn: spec.goesOn, run: run,
	}
	info.ClaudeAccount = run.SignIn
	if signerFor(spec.AgentSlug) == nil {
		info.ClaudeTokenID = spec.ClaudeTokenID // the key that somebody picked for its model
	}
	if !begins {
		info.Note = "It went on while Agenity was away."
	} else {
		run.terminal.Say(fmt.Sprintf("This agent runs on %s. Its terminal is here as soon as its computer has called home.", r.placeName(spec.Where)))
	}
	if info, s, err = r.started(d, spec, info, s, r.agentRecord(d, spec), nil, registered); err != nil {
		return nil, nil, err // Agenity ends. The next one stops the container, or goes on with it
	}
	go r.watchFar(run, s)
	return info, s, nil
}

// orders sends the order for the container of a run. word is the name of the agent in the name of it.
func (r *Runtime) orders(run *farRun, order places.Order, word string) (err error) {
	order.ID, order.Name, order.Image, order.SignIn = run.ID, r.farName()+farWord(word), run.place.Image, run.SignIn
	door := line.Door{To: run.place.Door, As: run.ID, Token: r.far.host.Invite(run.ID, r.far.pace.patience), Key: r.far.host.Fingerprint()}
	order.Settings = map[string]string{line.Variable: door.String()}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	run.now, err = run.place.Start(ctx, order)
	return err
}

// signInThere chooses the account of an agent whose program signs in itself, where the place has the
// folders of the accounts, as for an agent here. The program reads and renews the sign-in in that folder
// itself: Agenity names the folder, and neither opens the file nor sends anything of it. Without such
// folders, and with an account that no order can name, somebody signs in in the terminal.
func (r *Runtime) signInThere(spec *SpawnSpec, place FarPlace) error {
	if by := spec.order(); !r.mayOrder(by) {
		return r.noneFor(by, errNoClaudeAccount)
	}
	of := signerFor(spec.AgentSlug)
	if !place.SignIns || place.Stranger || of == nil {
		return nil
	} else if place.Apart {
		return r.accountThere(spec)
	} else if of != claudeSigns || !r.claudeApart() {
		return nil
	}
	if err := r.chooseAccount(spec); err != nil {
		return err
	}
	if spec.account == hostAccount || !places.IsSignIn(spec.account) {
		spec.account = ""
		return nil
	}
	return r.signInIsHere(spec.account)
}

// firstAccountOf is the account of the agents of one person in the cluster where Agenity itself has none: a sign-in there is
// theirs, and no agent of somebody else finds it.
func firstAccountOf(of *signer, person string) string {
	return strings.TrimSuffix(of.prefix+person, "-")
}

// accountThere chooses the account of an agent whose place has folders of its own for them. It is
// that of an agent here, but whether somebody is signed in to it here says nothing about there, so
// nobody waits for that: the first agent of an account asks for a sign-in in its terminal.
func (r *Runtime) accountThere(spec *SpawnSpec) error {
	named := func(id string) bool { return id != "" && id != hostAccount && places.IsSignIn(id) }
	if err := r.onlyTheirs(spec); err != nil {
		return err
	}
	of := signerFor(spec.AgentSlug)
	mine := firstAccountOf(of, spec.For)
	if want := spec.storedAccount(); spec.account == "" && named(want) && signerOf(want) == of && (want == mine || r.hasAccount(want)) {
		spec.account = want
		return nil
	}
	err := error(nil)
	if of == claudeSigns {
		err = r.chooseAccount(spec)
	} else if err = r.choosePlan(spec); spec.account == "" {
		spec.account = spec.plan
	}
	if err != nil && !errors.Is(err, errNoClaudeAccount) && !errors.As(err, new(noPlanHere)) {
		return err
	}
	if !named(spec.account) { // nobody is signed in here, or to this computer only
		if by := spec.order(); !r.onTheirs(by) {
			return r.noneFor(by, errNoClaudeAccount)
		}
		spec.account = mine
	}
	return nil
}

// farOfBefore is the run that an Agenity before this one has left, when it still goes on. The error is NotKept while
// the work of the last one lies only in its container.
func (r *Runtime) farOfBefore(d *desired, place FarPlace) (run *farRun, goes bool, err error) {
	r.mu.Lock()
	run = d.far
	var here *farRun
	if run != nil {
		here = r.far.runs[run.ID]
	}
	r.mu.Unlock()
	if here != nil { // of this Agenity: it is over, and somebody was quick
		return nil, false, r.endFar(here)
	}
	if run == nil {
		return nil, false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	now, err := places.Status{}, error(places.ErrNotThere)
	if run.At != "" {
		now, err = place.State(ctx, run.At, places.Status{})
	}
	// A place that does not answer says nothing about the agent.
	if run.Key != "" && (err == nil && !now.State.Over() || err != nil && places.CodeOf(err) != places.NotThere) {
		run.now = now
		return run, true, nil
	}
	if run.Key != "" {
		l := lost{why: cmp.Or(now.Reason, "Its computer went away while Agenity was not there."), memory: now.Memory}
		r.mu.Lock()
		l.cutsOffLocked(d)
		d.goneLocked(run)
		r.mu.Unlock()
		r.tellGone(d, run, l.why, true) // it is being started right now
	} else if run.At != "" && err == nil && !now.State.Over() { // it never came, and its token is lost
		_ = place.Stop(ctx, run.At)
	}
	r.mu.Lock() // it is over, and is said once, also when the next start has to wait
	d.far = nil
	_ = r.saveLocked(d)
	r.mu.Unlock()
	return nil, false, nil
}

var notInABranch = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// farWord is a name of an agent as a part of a branch, or of a name in a place.
func farWord(name string) string {
	return cmp.Or(strings.Trim(notInABranch.ReplaceAllString(name, "-"), "-"), "agent")
}

// farBranchLocked is the branch of a new run: always the same for one agent, so that it, or
// another one of its name, goes on with what was pushed. No two that run have the same.
func (r *Runtime) farBranchLocked(run *farRun, place string) string {
	name := "agenity/" + farWord(place)
	for n, branch := 2, name; ; n++ {
		taken := false
		for _, other := range r.desired {
			taken = taken || other.far != nil && other.far != run && other.far.Repo == run.Repo && other.far.Branch == branch
		}
		if !taken {
			return branch
		}
		branch = fmt.Sprintf("%s-%d", name, n)
	}
}

func (r *Runtime) placeName(id string) string {
	for _, p := range register.Current().Places {
		if p.ID == id {
			return p.Name
		}
	}
	return id
}

// farStart is what runs in the container before the agent, behind the words of a program that signs in itself
// (signers_there.go). The sign-in comes first and is a process of its own: nothing of the project is there yet that could
// look at it.
const farStart = `
home=$AGENITY_HOME work=$AGENITY_WORK
fail() { echo; echo "$1"; exit 1; }
# Agenity can end while it answers, as at each update. The next one knows this computer too and answers the same: so it
# is asked again, and nothing is used before all of it is here.
asks() { curl -fsS --retry 3 --retry-all-errors "$@"; }
# Whether somebody is signed in only the program can say. One that was ended, or that did not start, has not said it.
signed() {
  said=$(status 2>&1); code=$?
  [ $code != 0 ] || return 0
  case ${said//[[:space:]]/} in *"$none"*) return 1 ;; esac
  fail "$program did not say whether somebody is signed in. It ended with code $code. ${said##*$'\n'}"
}
cd || exit 1
mkdir -p .local/bin
asks "$home/start" -o .local/start.tar && tar -ixmf .local/start.tar || fail "The briefing of the agent did not arrive."
rm -f .local/start.tar
touch .local/came
if [ -n "$program" ]; then
  ready
` + farWay + `
  if ! signed; then
    [ -z "$account" ] || [ -n "$AGENITY_SIGN_IN" ] || fail "The sign-in of the $maker account of this agent has ended. Sign in again in Agenity, under Accounts, and start this agent again."
    asks -X POST "$home/sign-in"
    others=
    if [ -n "$AGENITY_SIGN_IN" ]; then
      echo "Sign in to $maker here once, for all agents of this account in the cluster. The sign-in stays on a disk of the cluster that only they have."
      # Several can wait at the same time. When somebody signs in in the terminal of another one, this one goes on too:
      # it looks when that file was written, and not into it. This login gets the time to end by itself first.
      (until [ "$account/$file" -nt .local/came ]; do sleep 3; done; sleep 5; kill "$(cat .local/login)") 2>/dev/null &
      others=$!
    else
      echo "Sign in to $maker for this agent. The sign-in stays on this computer and goes away with it."
    fi
    echo
    (echo $BASHPID > .local/login; login)
    [ -z "$others" ] || kill "$others" 2>/dev/null
    signed || fail "Nobody signed in, so the agent does not start."
    other=$(who | asks -X DELETE --data-binary @- "$home/sign-in")
    [ -z "$other" ] || { logout; fail "$other"; }
  fi
fi
if [ -n "$AGENITY_REPOSITORY" ]; then
  # A clone is one long answer that comes through Agenity. It is begun again when another one is there, and for no other reason.
  of=$(asks "$home/which")
  until git clone --progress "$AGENITY_REPOSITORY" "$work"; do
    now=$(asks "$home/which")
    [ -n "$now" ] && [ "$now" != "$of" ] || fail "The repository could not be fetched."
    of=$now
  done
  cd "$work" || exit 1
  git switch -q "$AGENITY_BRANCH" 2>/dev/null || git switch -q -c "$AGENITY_BRANCH" || fail "The branch $AGENITY_BRANCH could not be made."
else
  mkdir -p "$work" && cd "$work" || exit 1
fi
asks "$home/luggage" -o ~/.local/luggage.tar || fail "What the agent had in no commit did not arrive."
[ ! -s ~/.local/luggage.tar ] || sh ~/.local/lay.sh ~/.local/luggage.tar ~ ~/.claude/projects/"$(pwd -P | sed 's/[^A-Za-z0-9]/-/g')"/memory || fail "What the agent had in no commit is kept in Agenity."
rm -f ~/.local/luggage.tar
unset AGENITY_SIGN_IN AGENITY_ACCOUNT_AT AGENITY_MAKER AGENITY_REPOSITORY AGENITY_BRANCH AGENITY_HOME AGENITY_WORK
asks -X POST "$home/begins"
exec "$@"
`

// farCommand is what the container starts in the terminal of the agent. Nothing that came with
// the start or from the daemon's own environment is in it.
func (r *Runtime) farCommand(agent agentcatalog.Agent, p register.Program, spec SpawnSpec, run *farRun) (argv, env []string) {
	signs, words := signerFor(spec.AgentSlug), "program=" // the container could have a variable of that name
	if signs != nil {
		words = signs.there
	}
	argv = append([]string{"/bin/bash", "-c", words + farStart, "agent", agent.Binary}, agent.DefaultArgs...)
	if spec.SystemPrompt != "" && p.PromptArg != "" {
		argv = append(argv, p.PromptArg, spec.SystemPrompt)
	}
	argv = append(argv, modelArgs(p, spec)...)
	if signs == claudeSigns {
		argv = append(argv, "--mcp-config", farHome+"/.agenity/mcp.json")
	}
	env = []string{
		agentTerm, agentColorTerm, "CHEPHERD_AGENT_NAME=" + spec.Name,
		"CHEPHERD_TOKEN=over-the-line", // the programs want one; the line says who it is
		"GIT_TERMINAL_PROMPT=0", "HOME=" + farHome,
		"DISABLE_AUTOUPDATER=1", "COPILOT_AUTO_UPDATE=false", // the image says which version it is, and nobody may write there
		"AGENITY_HOME=" + farAddress, "AGENITY_WORK=" + farFolder, "AGENITY_REPOSITORY=" + dotGit(run.Repo), "AGENITY_BRANCH=" + run.Branch,
	}
	if signs != nil {
		env = append(env, "AGENITY_MAKER="+theirHosts(signs))
	}
	if run.SignIn != "" {
		env = append(env, "AGENITY_ACCOUNT_AT="+farClaude)
		if run.place.Apart {
			env = append(env, "AGENITY_SIGN_IN=there")
		}
	}
	return argv, append(env, modelEnv(p, spec.runsOn)...)
}

// dotGit is an address as the settings for git in the container know it.
func dotGit(repo string) string {
	if repo == "" || strings.HasSuffix(repo, ".git") {
		return repo
	}
	return repo + ".git"
}

// farFiles are the first files in the home of the agent, as a tar.
func (r *Runtime) farFiles(p register.Program, spec SpawnSpec, run *farRun) ([]byte, error) {
	about := r.asItIs(spec)
	source, _ := sourceOf(p, spec.runsOn)
	files := briefingFiles(about, r.snapshotPeersForBriefing(about.Team, spec.Name), r.teamCanonBody(about.Team), source.lowLimit())
	briefing := cmp.Or(flavorContextFile(spec.AgentSlug), filepath.Join(".claude", "CLAUDE.md"))
	files[briefing] += farBriefing(r.placeName(spec.Where), run)

	tools := map[string]any{"type": "http", "url": farAddress + "/mcp"}
	settings := map[string]any{}
	if register.IsClaude(spec.AgentSlug) {
		settings[".agenity/mcp.json"] = map[string]any{"mcpServers": map[string]any{"agenity": tools}}
		// Not the note that agents of here get: that has the account of the person in it.
		settings[".claude.json"] = map[string]any{
			"hasCompletedOnboarding": true, "bypassPermissionsModeAccepted": true,
			"projects": map[string]any{farFolder: map[string]any{"hasTrustDialogAccepted": true}},
		}
	} else if register.Adapter(spec.AgentSlug) == "opencode" {
		tools["type"], tools["enabled"] = "remote", true
		cfg := openCodeSettings(spec.Name, spec.runsOn, source, farAddress+"/model", tools)
		withLastWords(cfg, func(where string) string { return farAddress + where }, spec.Name)
		settings[p.Settings], files[path.Join(path.Dir(p.Settings), openCodePluginAt)] = cfg, openCodePlugin
	} else if signerFor(spec.AgentSlug) == codexSigns {
		files[path.Join(codexSigns.folder, "config.toml")] = codexSettings(farFolder, map[string]any{"agenity": map[string]any{"url": farAddress + "/mcp"}})
	}
	for name, s := range settings {
		b, err := json.MarshalIndent(s, "", "  ")
		if err != nil {
			return nil, err
		}
		files[name] = string(b)
	}
	files[".gitconfig"], files[".local/lay.sh"] = r.farGitConfig(run, spec.For), layScript

	var b bytes.Buffer
	out := tar.NewWriter(&b)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := out.WriteHeader(&tar.Header{Name: filepath.ToSlash(name), Mode: 0o600, Size: int64(len(files[name])), ModTime: time.Now()}); err != nil {
			return nil, err
		}
		if _, err := out.Write([]byte(files[name])); err != nil {
			return nil, err
		}
	}
	err := out.Close()
	return b.Bytes(), err
}

func farBriefing(place string, run *farRun) string {
	text := fmt.Sprintf("\n\n## You run on another computer\n\nIt is one of %s and not that of Agenity. When somebody stops you, or your work goes on elsewhere, your folder goes along as it lies, also what is in no commit. But the computer can fail at any time, with everything on it. ", place)
	if run.Repo == "" {
		return text + "You were started without a repository, so send what you find to whoever asked you, early and in parts." + run.briefing() + "\n"
	}
	return text + fmt.Sprintf("Your copy of %s is in `%s`, on the branch `%s`. **Commit often and push each commit**: only what is pushed is safe from that, and the others see your work there. "+
		"You can fetch everything and push to this branch only. When it has commits already, somebody with your name began this work: read them and go on from there.%s\n", run.Repo, farFolder, run.Branch, run.briefing())
}

// briefing says what lies in the folder at the start.
func (run *farRun) briefing() string {
	switch {
	case run.brings == nil:
		return ""
	case run.brings.File == "":
		return run.brings.made()
	case run.Repo == "":
		return " Your folder lies here as it was in your last container." + run.brings.made()
	}
	return " What was in no commit when this work left its last place lies in your folder, in no commit as before. When your branch had moved on by then, it is in `git stash list`. " +
		"A branch that was only there is here too, as `kept/...` where its name was taken." + run.brings.made()
}

// Home answers what the containers ask over their lines. tools is the tool server, which knows
// the agents by their credentials; which one it is here, the line says.
func (r *Runtime) Home(tools http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		id, _ := line.Caller(req.Context())
		r.mu.Lock()
		run, ready, sign, is, ends := r.far.runs[id], r.far.ready[id], r.far.signs[id], r.far.is, r.stopping
		r.mu.Unlock()
		if sign != nil {
			r.signHome(w, req, sign)
			return
		} else if run == nil && ready != nil && req.Method == http.MethodConnect {
			r.readyToMaker(w, req, ready)
			return
		} else if run == nil {
			http.Error(w, "Agenity does not know this computer any more.", http.StatusForbidden)
			return
		}
		switch at := path.Clean(req.URL.Path); {
		case ends && slices.Contains([]string{"/which", "/start", "/luggage", "/sign-in", "/begins"}, at):
			<-req.Context().Done() // what this one hears now can be lost with it. Its end is the answer, and the next one is asked
		case at == "/which" && req.Method == http.MethodGet:
			_, _ = io.WriteString(w, is)
		case at == "/start" && req.Method == http.MethodGet:
			w.Header().Set("Content-Type", "application/x-tar")
			_, _ = w.Write(run.files)
			r.sendsTalk(w, run) // a second archive behind the first one
		case at == "/luggage" && req.Method == http.MethodGet:
			r.sendsLuggage(w, run)
		case at == "/sign-in" && (req.Method == http.MethodPost || req.Method == http.MethodDelete):
			r.mu.Lock()
			run.Asks = req.Method == http.MethodPost
			_ = r.saveLocked(run.agent)
			r.mu.Unlock()
			if req.Method == http.MethodDelete {
				said, _ := io.ReadAll(io.LimitReader(req.Body, 1<<16))
				is, _ := r.signsOn(run).reads(string(said))
				_, _ = io.WriteString(w, r.signedInAsAnother(run.SignIn, is.email))
				return
			}
			if run.place.Apart {
				r.noteThere(run.SignIn, false)
			}
			r.farSays(run, "sign_in", r.asksSignIn(run))
			r.tell(r.farAgent(run), "agent_waits_for_sign_in", fmt.Sprintf("agent %q waits: %s No sign-in is copied to another computer.", r.farAgent(run), r.asksSignIn(run)))
		case at == "/begins" && req.Method == http.MethodPost:
			r.mu.Lock()
			if !run.Begun {
				run.Begun, run.began, run.agent.moves.Whole = true, time.Now(), false
				close(run.begins)
				_ = r.saveLocked(run.agent)
			}
			r.mu.Unlock()
			if run.place.Apart {
				r.noteThere(run.SignIn, true)
			}
			r.farSays(run, "runs", "")
		case at == "/conversation" && req.Method == http.MethodPost:
			said, _ := io.ReadAll(io.LimitReader(req.Body, 1<<16))
			r.beganWith(run, said)
		case strings.HasPrefix(req.URL.Path, farRepository+"/"):
			r.serveRepository(w, req, run)
		case req.Method == http.MethodConnect, at == req.URL.Path && (at == "/mcp" || at == TalkPath || at == KitsPath || at == BrowsersPath || strings.HasPrefix(at, "/model/")):
			req = req.Clone(req.Context())
			for _, name := range []string{"X-Chepherd-Token", "X-Chepherd-Agent", "X-Api-Key", "X-Goog-Api-Key", "Cookie", "Proxy-Authorization"} {
				req.Header.Del(name)
			}
			q := req.URL.Query()
			q.Del("token")
			q.Del("key")
			req.URL.RawQuery = q.Encode()
			req.Header.Set("Authorization", "Bearer "+run.credential)
			tools.ServeHTTP(w, req)
		default:
			http.NotFound(w, req)
		}
	})
}

// farKey notes the key of a container that has come for the first time.
func (r *Runtime) farKey(id, key string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	run := cmp.Or(r.far.runs[id], r.far.ready[id])
	if run != nil {
		run.Key = key
		_ = r.saveLocked(run.agent)
		if run.Moves {
			r.wakeShifts()
		}
	}
}

func (r *Runtime) farAgent(run *farRun) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return run.agent.spec.Name
}

// farSays changes what the page shows of an agent elsewhere.
func (r *Runtime) farSays(run *farRun, state, says string) {
	r.mu.Lock()
	info := r.info[run.session]
	if info == nil || info.Far == nil || *info.Far == (FarState{info.Far.Place, state, says, info.Far.Keeps}) {
		r.mu.Unlock()
		return
	}
	info.Far = &FarState{info.Far.Place, state, says, info.Far.Keeps} // a new one: others hold copies of info
	r.mu.Unlock()
	r.broadcast()
}

// signsOn is how the program of a run signs in. Only one that does is asked about it.
func (r *Runtime) signsOn(run *farRun) *signer {
	r.mu.Lock()
	defer r.mu.Unlock()
	return cmp.Or(signerFor(run.agent.spec.AgentSlug), claudeSigns)
}

// asksSignIn says for people where somebody has to sign in, and for whom.
func (r *Runtime) asksSignIn(run *farRun) string {
	once := ""
	if run.place.Apart && run.SignIn != "" {
		once = ", once for all agents of its account in the cluster"
	}
	return "Somebody has to sign in to " + r.signsOn(run).maker + " in its terminal" + once + "."
}

var farWords = map[places.State]string{
	places.Waiting:  "It waits for a free computer.",
	places.Fetching: "Its computer fetches the image. The first time this takes a few minutes.",
	places.Starting: "Its container starts.",
	places.Ready:    "Its container runs and calls home.",
}

// watchFar follows an agent elsewhere until its session has ended, and then takes its
// container away.
func (r *Runtime) watchFar(run *farRun, s *session.Session) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go r.followPlace(ctx, run)
	pace := r.far.pace
	tick := time.NewTicker(pace.look)
	defer tick.Stop()
	var ran time.Time // since when its container runs, and has not come
	vain := ""        // what somebody has heard about that
	for began := time.Now(); ; {
		select {
		case <-s.Done(): // before it: a cluster without a free computer is no reason to give up
			r.endsWhenKept(run)
			return
		case <-tick.C:
		}
		up, since := r.far.host.Line(run.ID)
		r.mu.Lock()
		came, begun, signIn, state, turned := run.Key != "", run.Begun, run.Asks, run.now.State, run.turned
		r.mu.Unlock()
		if state != places.Ready {
			ran = time.Time{}
		} else if ran.IsZero() {
			ran = time.Now()
		}
		switch {
		case up && begun:
			r.farSays(run, "runs", "")
		case up && signIn:
			r.farSays(run, "sign_in", r.asksSignIn(run))
		case up:
			r.farSays(run, string(places.Starting), "It gets its briefing and its repository.")
		case !up && came && time.Since(since) > pace.away:
			r.farSays(run, "away", fmt.Sprintf("There has been no line to its computer since %s UTC. It goes on by itself, and its terminal is here again when the line is.", since.UTC().Format("15:04")))
		case !came && state == places.Waiting:
			began = time.Now()
			r.far.host.Prolong(run.ID, pace.patience)
		case !came && time.Since(began) > pace.patience:
			run.terminal.Fail(cmp.Or(vain, "Its container did not call home in time."))
		case !came && vain == "" && !ran.IsZero() && time.Since(ran) > pace.calls:
			vain = run.inVain(pace.calls, turned)
			r.farSays(run, string(places.Starting), vain)
			run.terminal.Say(vain)
			r.tellVain(run, vain, began.Add(pace.patience))
		}
		if state == places.Starting || state == places.Ready {
			r.payPlace(run)
		}
	}
}

// followPlace hears from the place how the container is, until ctx ends or it is over.
func (r *Runtime) followPlace(ctx context.Context, run *farRun) {
	known := run.now // nobody else changes it from here on
	for ctx.Err() == nil {
		now, err := run.place.State(ctx, run.At, known)
		if ctx.Err() != nil {
			return
		}
		if err != nil && places.CodeOf(err) != places.NotThere { // nothing is known, so nothing is said
			select {
			case <-ctx.Done():
			case <-time.After(2 * r.far.pace.look):
			}
			continue
		}
		if err != nil {
			now = places.Status{State: places.Gone}
		}
		r.mu.Lock()
		came := run.Key != ""
		run.now = now
		r.mu.Unlock()
		// What was in the container is gone when it begins anew, and its token is used.
		anew := came && now.Runs > max(known.Runs, 1) || came && now.State == places.Waiting
		if now.State.Over() || anew {
			select { // when the program ended by itself, its terminal says so in a moment
			case <-ctx.Done():
				return
			case <-time.After(r.far.pace.look):
			}
			why := cmp.Or(now.Reason, "Its computer went away.")
			if !came && (now.State == places.Failed || now.State == places.Ended) { // else its terminal has shown it all
				if log, err := run.place.Log(ctx, run.At); err == nil && !strings.Contains(why, lastLine(log)) {
					why = sentence(errors.New(why)) + " The last that it wrote: " + lastLine(log)
				}
			}
			r.wentAway(run)
			r.tellGone(run.agent, run, why, r.loses(run, why, now.Memory))
			run.terminal.Fail(why)
			return
		}
		if says := farWords[now.State]; !came && says != "" {
			if now.Reason != "" {
				says = now.Reason
			}
			r.farSays(run, cmp.Or(map[places.State]string{places.Ready: string(places.Starting)}[now.State], string(now.State)), says)
			run.terminal.Say(says)
		}
		known = now
	}
}

// inVain says that a container runs and does not get through, and what of that is known here. The
// container knows more, and says it when it ends (line.Guest).
func (run *farRun) inVain(length time.Duration, turned string) string {
	why := "Nothing of it has arrived here: a rule of the network is in the way, or nobody listens at that address."
	if turned != "" {
		why = fmt.Sprintf("Agenity did not let it in: %s.", turned)
	}
	return fmt.Sprintf("Its container runs, and in %.0f minutes it has not reached Agenity at %s. %s", length.Minutes(), line.Address(run.place.Door), why)
}

// tellVain tells it to whoever started the agent, who else would wait for it.
func (r *Runtime) tellVain(run *farRun, why string, until time.Time) {
	name, lead := r.nameAndLead(run.agent)
	why += fmt.Sprintf(" It goes on trying until %s UTC, and is taken away then.", until.UTC().Format("15:04"))
	r.RecordEvent(Event{Kind: "agent_calls_in_vain", Actor: "runtime", Body: fmt.Sprintf("agent %q has not begun. %s", name, why), Meta: map[string]any{"name": name}})
	if lead != "" {
		r.knowsIt(run.agent, false)
		r.typeTo(lead, fmt.Sprintf("[agenity] %q has not begun, so do not wait for it. %s", name, why))
	}
}

// nameAndLead are the name of an agent and the session of whoever started it, "" when nobody runs.
func (r *Runtime) nameAndLead(d *desired) (name, lead string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if by := r.desired[d.spec.startedBy]; by != nil {
		lead = r.byName[by.spec.Name]
	}
	return d.spec.Name, lead
}

// lost is what is known of a container that ended although its agent had begun.
type lost struct {
	why    string // for people
	memory bool   // it had used up its memory
	back   bool   // Agenity gives the agent a new one by itself
}

// loses notes that the container of an agent has ended, and says whether the agent gets a new one.
func (r *Runtime) loses(run *farRun, why string, memory bool) (back bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	info := r.info[run.session]
	if info == nil || info.Exited || run.Key == "" {
		return false
	}
	info.lost = r.lostLocked(run, why, memory)
	return info.lost.back
}

// lostLocked: an agent gets a new container by itself in the cluster of the installation. In a place
// that costs money for each one a person decides. One that has just moved goes back to where it was, see
// onTrial. The caller holds mu.
func (r *Runtime) lostLocked(run *farRun, why string, memory bool) *lost {
	d := run.agent
	back := run.place.Brought && !run.place.Stranger && r.comeBack && !r.stopping && r.desired[d.id] == d && !d.stopped && !d.onTrial() && d.attempts < r.Limit("", limits.Starts)
	return &lost{why: why, memory: memory, back: back}
}

// killedLocked is the same for an agent whose container still runs and whose program did not end by
// itself: somebody or something in there ended it. nil for every other end. The caller holds mu.
func (r *Runtime) killedLocked(info *SessionInfo, code int) *lost {
	if code != -1 || info.run == nil || !info.run.terminal.Killed() {
		return nil
	}
	return r.lostLocked(info.run, "Its program was ended from outside, as the system does when the memory of the container is used up.", true)
}

// cutsOffLocked notes for the next container of d what the end of this one cut off. The caller holds
// mu, and saves d.
func (l *lost) cutsOffLocked(d *desired) {
	own := d.work.Cut == nil
	c := d.work.cutOff(time.Now())
	c.Own, c.Why, c.Memory = c.Own || own, l.why, l.memory
}

// tellGone tells whoever started the agent that its computer took it along. back says that it gets
// another one.
func (r *Runtime) tellGone(d *desired, run *farRun, why string, back bool) {
	name, lead := r.nameAndLead(d)
	r.mu.Lock()
	came, stands, returns := run.Key != "", d.work.Stands, d.onTrial() && !back
	works := !d.work.Turn.IsZero() || len(d.work.Unread) > 0
	r.mu.Unlock()
	if returns {
		return // nobody has to do anything: it goes on where it was, and the person reads why
	}
	if !came {
		r.RecordEvent(Event{Kind: "agent_computer_gone", Actor: "runtime", Body: fmt.Sprintf("agent %q did not begin. %s", name, sentence(errors.New(why))), Meta: map[string]any{"name": name}})
		if lead != "" {
			r.knowsIt(d, true)
			r.typeTo(lead, fmt.Sprintf("[agenity] %q did not begin, so nothing of its work is lost: %s Take it away with agenity.stop_session, and start it again when that is repaired.", name, sentence(errors.New(why))))
		}
		return
	}
	what := "It had no repository, so only what it sent is there."
	if run.Repo != "" {
		what = fmt.Sprintf("What it pushed is on the branch %s, and its ticket is as it was.", run.Branch)
	}
	r.RecordEvent(Event{Kind: "agent_computer_gone", Actor: "runtime", Body: fmt.Sprintf("agent %q ended with its computer. %s %s", name, sentence(errors.New(why)), what), Meta: map[string]any{"name": name}})
	switch {
	case lead == "":
	case back && stands && !works: // its lead has heard that it stands still, and each line costs a turn
	case back && stands:
		r.typeTo(lead, fmt.Sprintf("[agenity] %q has lost its container: %s %s It gets a new one by itself, but Agenity does not tell it to go on for a while: this has happened again and again. Give it a smaller or another piece with agenity.send_to_session, or take it away with agenity.stop_session.", name, sentence(errors.New(why)), what))
	case back:
		r.typeTo(lead, fmt.Sprintf("[agenity] %q has lost its container: %s %s It gets a new one by itself, and Agenity tells it to go on, or tells you that it does not. So start no other one, and do not give it the same order again.", name, sentence(errors.New(why)), what))
	default:
		r.knowsIt(d, true)
		r.typeTo(lead, fmt.Sprintf("[agenity] %q does not run any more: %s %s If its work is not done, take it away with agenity.stop_session and start another one of the same name. It goes on from the branch.", name, sentence(errors.New(why)), what))
	}
}

// payPlace adds each minute what the computer of an agent costs to what the agent has used, also
// for the time in which Agenity was not there. When the money of the agent is used up it is
// stopped: its computer goes on costing while the agent does nothing.
func (r *Runtime) payPlace(run *farRun) {
	perHour := run.place.Cost(run.order)
	r.mu.Lock()
	d, now := run.agent, time.Now()
	if run.Paid.IsZero() {
		run.Paid = now
	}
	since := now.Sub(run.Paid)
	if perHour <= 0 || since < time.Minute || r.desired[d.id] != d {
		r.mu.Unlock()
		return
	}
	run.Paid = now
	usd := perHour * since.Hours()
	used := Spent{USD: usd, Place: usd}
	d.spent = d.spent.plus(used)
	rows := []*desired{d}
	for _, id := range d.above() {
		if a := r.desired[id]; a != nil && !slices.Contains(rows, a) {
			a.below = a.below.plus(used)
			rows = append(rows, a)
		}
	}
	_ = r.changeLocked(changed{agents: rows})
	name, spent := d.spec.Name, r.spentLocked(d)
	r.mu.Unlock()
	if spent == nil {
		return
	}
	go func() {
		not := (*NotKept)(nil)
		if err := r.StopAndKeep(itDoes, name); !errors.As(err, &not) {
			r.tell(name, "agent_money_used_up", fmt.Sprintf("agent %q is stopped, because its computer costs money: %v", name, spent))
			return
		}
		r.mu.Lock()
		said := d.moves.Said == not.Why
		d.moves.Said = not.Why
		r.mu.Unlock()
		if !said { // it is tried again each minute
			r.tell(name, "agent_money_used_up", fmt.Sprintf("agent %q was to be stopped, because its computer costs money: %v. But %s", name, spent, sentence(not)))
		}
	}()
}

// farOf is the run of a session, nil for one of this installation.
func (r *Runtime) farOf(session string) *farRun {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, run := range r.far.runs {
		if run.session == session {
			return run
		}
	}
	return nil
}

// stopFar ends the session of an agent elsewhere and its container. When Agenity itself ends,
// the agent goes on, and the next Agenity finds it.
func (r *Runtime) stopFar(run *farRun, s *session.Session) error {
	r.mu.Lock()
	leaves := r.stopping
	r.mu.Unlock()
	if leaves {
		run.terminal.Leave()
		return nil
	}
	_ = s.Close()
	return r.endFar(run)
}

// endFar saves what lies only in the container of a run, takes it away and forgets it. All who call it wait for
// the same end. The error is NotKept when the container stays.
func (r *Runtime) endFar(run *farRun) error {
	r.mu.Lock()
	leaves := r.stopping
	r.mu.Unlock()
	if leaves {
		return nil
	}
	run.end.Lock()
	defer run.end.Unlock()
	if run.ended {
		return run.still
	}
	if err := r.keepsLast(run); err != nil {
		return err
	}
	r.mu.Lock()
	if r.stopping { // it began while this one saved: the container goes on, and the next Agenity knows it
		r.mu.Unlock()
		return nil
	}
	if d := run.agent; d.far == run {
		if d.far = nil; !run.Begun { // what the one before it had is still there for the next one
			d.moves.Whole = run.Whole
		}
		if r.desired[d.id] == d {
			_ = r.saveLocked(d)
		}
	}
	r.mu.Unlock()
	run.ended = true
	run.still = r.stopRun(run)
	return run.still
}

func (r *Runtime) stopRun(run *farRun) error {
	r.mu.Lock()
	r.far.ended[run.ID] = true
	r.mu.Unlock()
	r.far.host.Drop(run.ID)
	stop := func() error {
		if run.At == "" {
			return nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return run.place.Stop(ctx, run.At)
	}
	forget := func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.far.runs, run.ID)
	}
	err := stop()
	if err == nil {
		forget()
		return nil
	}
	go func() {
		defer forget()
		for pause := 5 * time.Second; pause < 10*time.Minute; pause *= 3 {
			time.Sleep(pause)
			if stop() == nil {
				return
			}
		}
		r.tell(r.farAgent(run), "container-stop-failure", fmt.Sprintf("[failure] the container of %q could not be stopped (%v). It may still run and cost money. Agenity tries again at its next start.", r.farAgent(run), err))
	}()
	return fmt.Errorf("%w. Agenity goes on trying: %w", errStillRuns, err)
}
