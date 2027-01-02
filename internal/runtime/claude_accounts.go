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
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/ptyhost/agentcatalog"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	limits "github.com/agenity-org/agenity/internal/quota"
	"github.com/agenity-org/agenity/internal/register"
)

// The accounts of Claude, and with them those of any maker whose own program signs in to them
// (signers.go).
//
// Only Claude Code signs in, and only Claude Code reads and renews a sign-in. Each account
// has one folder for that, and all agents on the account use it:
//
//	claude-accounts/<id>/account.json  Agenity's own note about it
//	claude-accounts/<id>/.claude       Claude Code's, and all that an agent gets of it
//
// Agenity never opens the file with the sign-in. Who is signed in it asks Claude Code
// (claude auth status), and that the file changed it sees from outside. It shares the folder
// and not the file, because a program may put a new file in the place of the old one.
//
// An agent can write in .claude, so nothing that Agenity finds there counts for more than that
// agent: Claude Code's own commands run with empty settings, and see nothing else of the
// account, see claudeFolders.

const (
	// claudeAccountKind is what the registers call an account of Claude.
	claudeAccountKind = "claude-oauth"
	// hostAccount is the sign-in of the machine itself. Claude Code uses it where it lies.
	hostAccount = "host"

	accountsFolder = "claude-accounts"
	signInFileName = ".credentials.json"
	// signInAt is where an agent in a container has the folder of its account.
	signInAt = places.SignInAt

	// signInFolderEnv names the folder of the sign-in, when it is not that of the settings.
	// It stands in no page of its maker, so claudeApart tries it.
	signInFolderEnv = "CLAUDE_SECURESTORAGE_CONFIG_DIR"
	configFolderEnv = "CLAUDE_CONFIG_DIR"
)

// claudeCommandTime is how long an answer of `claude auth status` may take. The first
// container after a start of the machine is slow.
const claudeCommandTime = 45 * time.Second

// ClaudeAccount is an account as the page shows it.
type ClaudeAccount struct {
	ID    string    `json:"id"`
	Name  string    `json:"name,omitempty"` // as a person gave it
	Added time.Time `json:"added,omitzero"`
	Label string    `json:"label"`
	Email string    `json:"email,omitempty"` // of the sign-in in the last window
	Plan  string    `json:"plan,omitempty"`
	Ended bool      `json:"ended,omitempty"` // it needs a sign-in
	// Barred: Claude does not let Agenity use it, see shiftBook.
	Barred bool `json:"barred,omitempty"`
}

// claudeAccounts is what the daemon knows about them. The zero value is ready to use.
type claudeAccounts struct {
	asking sync.Map   // the ID of an account → *sync.Mutex: one question about it at a time
	mu     sync.Mutex // guards the rest
	said   map[string]signInState
	apart  *bool // see claudeApart
	logins map[string]*ClaudeLogin
}

// turn waits until nobody asks Claude Code about the account, and returns what ends that.
func (c *claudeAccounts) turn(id string) (done func()) {
	m, _ := c.asking.LoadOrStore(id, new(sync.Mutex))
	m.(*sync.Mutex).Lock()
	return m.(*sync.Mutex).Unlock
}

// window waits until nobody opens a window for the account or removes it, and returns what
// ends that. The end of a window does not wait here: whoever opens the next one waits for it.
func (c *claudeAccounts) window(id string) (done func()) { return c.turn("window " + id) }

// signInState is what Claude Code last said about an account.
type signInState struct {
	signedIn    bool
	email, plan string
	unsure      bool           // it gave no answer that Agenity understands
	limits      []limits.Limit // with the answer, only from Codex
	noLimits    error          // why there are none
	stamp       string         // of the file when it was asked
	asked       time.Time      // when that was
	since       time.Time      // when a person signed in here
}

var (
	errNoClaudeAccount = errors.New("no Claude account is signed in. Connect one in the dashboard")
	// ErrNoSuchAccount and ErrAccountInUse are for the page.
	ErrNoSuchAccount = errors.New("there is no such account")
	ErrAccountInUse  = errors.New("agents work with this account")
)

// signInNeeded is the error when an account is here and nobody is signed in to it.
type signInNeeded struct {
	account string
	of      *signer
}

func (e signInNeeded) Error() string {
	return e.account + " needs a new sign-in. Sign in again in the dashboard"
}
func (signInNeeded) Is(target error) bool { return target == errNoClaudeAccount }

// NeedsClaudeAccount says that an agent was refused only because no Claude account can take it:
// a person signs in, and the same start works.
func NeedsClaudeAccount(err error) bool {
	other := signInNeeded{of: claudeSigns}
	return errors.Is(err, errNoClaudeAccount) && (!errors.As(err, &other) || other.of == claudeSigns)
}

var isAccount = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// ownMachine says whether the machine is a person's own, with a sign-in that agents can use.
// They can only without containers. In a container of a server there is no such person.
func (r *Runtime) ownMachine() bool {
	return r.sharedHome() && os.Getenv("CHEPHERD_NO_HOST_CLAUDE") == "" && os.Getenv("KUBERNETES_SERVICE_HOST") == ""
}

// accountFolder is where an account lies.
func (r *Runtime) accountFolder(id string) string {
	return filepath.Join(r.stateDir, accountsFolder, id)
}

// signInFolder is where Claude Code keeps the sign-in of an account.
func (r *Runtime) signInFolder(id string) string {
	if id != hostAccount {
		return filepath.Join(r.accountFolder(id), signerOf(id).folder)
	}
	home, _ := os.UserHomeDir()
	return cmp.Or(os.Getenv(signInFolderEnv), os.Getenv(configFolderEnv), filepath.Join(home, ".claude"))
}

// signInFileOf looks at the file with the sign-in from outside: when Claude Code wrote it, and
// a stamp that is another one then. It is "" without a file.
func (r *Runtime) signInFileOf(id string) (written time.Time, stamp string) {
	is, err := os.Lstat(filepath.Join(r.signInFolder(id), signerOf(id).file))
	if err != nil {
		return time.Time{}, ""
	}
	return is.ModTime(), fmt.Sprint(is.ModTime().UnixNano(), " ", is.Size())
}

// signInIsHere says whether an account has its folder for the sign-in. A link in its place is
// none: nothing here makes one, and it would lead a command or an agent elsewhere. The person's
// own lies where they want it.
func (r *Runtime) signInIsHere(id string) error {
	if id == hostAccount {
		return nil
	}
	is, err := os.Lstat(r.signInFolder(id))
	if err == nil && !is.IsDir() {
		err = fmt.Errorf("in place of the folder for the sign-in of %s is something else. Remove the account, and connect it again", r.accountName(id))
	}
	return err
}

// accountNote reads Agenity's note about an account. One without a note never got a sign-in.
func (r *Runtime) accountNote(id string) (a ClaudeAccount, ok bool) {
	if !isAccount.MatchString(id) {
		return a, false
	}
	file := filepath.Join(r.accountFolder(id), "account.json")
	if is, err := os.Lstat(file); err != nil || !is.Mode().IsRegular() {
		return a, false
	}
	b, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(b, &a) != nil {
		return ClaudeAccount{}, false
	}
	a.ID = id
	return a, true
}

func (r *Runtime) writeAccountNote(a ClaudeAccount) error {
	b, err := json.Marshal(map[string]any{"id": a.ID, "name": a.Name, "email": a.Email, "added": a.Added})
	if err != nil {
		return err
	}
	file := filepath.Join(r.accountFolder(a.ID), "account.json")
	if err := os.Remove(file + ".new"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := os.OpenFile(file+".new", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // a new file, through no link
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(file+".new", file)
}

// earlierAccounts are the sign-ins that a version before 0.18 kept in the vault. Nothing uses
// them any more. A person signs in once more, or removes them.
func (r *Runtime) earlierAccounts() (all []ClaudeAccount) {
	if r.vaultNow() == nil {
		return nil
	}
	for _, c := range r.vaultNow().ListByProvider(claudeAccountKind) {
		if _, again := r.accountNote(c.ID); !again {
			name := c.Label
			if strings.HasPrefix(name, "oauth-captured-") { // nobody gave it that one
				name = ""
			}
			all = append(all, ClaudeAccount{ID: c.ID, Name: name, Ended: true})
		}
	}
	return all
}

// signedInAccounts are the ones with a folder, the oldest first.
func (r *Runtime) signedInAccounts() (all []ClaudeAccount) {
	entries, _ := os.ReadDir(filepath.Join(r.stateDir, accountsFolder))
	for _, e := range entries {
		if a, ok := r.accountNote(e.Name()); ok {
			all = append(all, a)
		}
	}
	slices.SortStableFunc(all, func(a, b ClaudeAccount) int { return a.Added.Compare(b.Added) })
	return all
}

// ClaudeAccounts lists the accounts, the oldest first and the one of this computer last. It
// says what is known, and asks nobody.
func (r *Runtime) ClaudeAccounts() []ClaudeAccount {
	all := append([]ClaudeAccount{}, r.earlierAccounts()...)
	refused := r.refusedAccounts()
	r.mu.Lock()
	barred := maps.Clone(r.shifts.Barred)
	r.mu.Unlock()
	for _, a := range r.signedInAccounts() {
		if signerOf(a.ID) != claudeSigns {
			continue
		}
		is, known := r.lastState(a.ID)
		a.Plan, a.Ended = is.plan, known && !is.signedIn || slices.Contains(refused, a.ID)
		all = append(all, a)
	}
	for i, a := range all {
		all[i].Label = cmp.Or(a.Name, a.Email, "Claude account")
		all[i].Barred = !barred[a.ID].IsZero()
	}
	if r.ownMachine() {
		is, known := r.lastState(hostAccount)
		_, stamp := r.signInFileOf(hostAccount)
		if is.signedIn || stamp != "" || len(r.agentsOn(hostAccount)) > 0 {
			all = append(all, ClaudeAccount{ID: hostAccount, Label: "This computer", Email: is.email, Plan: is.plan,
				Ended: known && !is.signedIn || slices.Contains(refused, hostAccount), Barred: !barred[hostAccount].IsZero()})
		}
	}
	return all
}

// accountName is an account in a sentence for a person.
func (r *Runtime) accountName(id string) string {
	if id == hostAccount {
		return "the sign-in of this computer"
	}
	name := ""
	for _, a := range append(r.earlierAccounts(), r.signedInAccounts()...) {
		if a.ID == id {
			name = cmp.Or(a.Name, a.Email)
		}
	}
	if name == "" {
		return "the account " + id
	}
	return fmt.Sprintf("the account %q", name)
}

// ─── the questions to Claude Code ────────────────────────────────

// claudeNeeds are the variables that Claude Code's own commands get of the daemon's: the
// language, the way to the network, and what the person does not want to be sent.
var claudeNeeds = []string{
	"LANG", "LANGUAGE", "TZ",
	"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "all_proxy", "no_proxy",
	"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC", "DISABLE_ERROR_REPORTING", "DISABLE_TELEMETRY", "DO_NOT_TRACK",
}

// certificateFiles are paths. In a container they lead somewhere only when the person said so.
var certificateFiles = []string{"CODEX_CA_CERTIFICATE", "NODE_EXTRA_CA_CERTS", "SSL_CERT_DIR", "SSL_CERT_FILE"}

// claudeFolders are what one of Claude Code's own commands has of the disk. The zero value is
// the sign-in of this computer, which is used where it lies.
type claudeFolders struct {
	of     *signer // nil: Claude Code
	seen   string  // signIn, as the command sees it
	home   string  // its own, with its settings in .claude
	signIn string  // the folder with the sign-in of the account
	whole  bool    // its settings are in signIn too, see claudeApart
}

// errOldClaude is a Claude Code whose settings and sign-in lie in one folder, where no agent runs beside Agenity.
var errOldClaude = errors.New("this Claude Code cannot keep its sign-in apart from its settings. Update it")

// foldersFor makes the folders for a command on an account, and returns what removes them. The
// settings are empty: they say what Claude Code runs, and agents can write in the folder of the
// sign-in.
func (r *Runtime) foldersFor(id string) (in claudeFolders, done func(), err error) {
	done = func() {}
	if id == hostAccount && !r.apart() {
		return in, done, nil
	}
	if err := r.signInIsHere(id); err != nil {
		return in, done, err
	}
	if r.apart() && signerOf(id) == claudeSigns && !r.claudeApart() {
		return in, done, errOldClaude
	}
	in.of, in.signIn = signerOf(id), r.signInFolder(id)
	if in.seen = in.signIn; !r.sharedHome() {
		in.seen = signInAt
	}
	in.whole = in.of == claudeSigns && !r.claudeApart()
	// The dot keeps it apart from the accounts. What a daemon that was killed leaves goes at the
	// next start, see removeOldSignIns.
	if in.home, err = os.MkdirTemp(filepath.Join(r.stateDir, accountsFolder), ".run-"); err != nil {
		return in, done, err
	}
	done = func() {
		if err := os.RemoveAll(in.home); err != nil {
			fmt.Fprintf(os.Stderr, "[agenity] the settings of a command of Claude Code are still there: %v\n", err)
		}
	}
	err = os.Mkdir(filepath.Join(in.home, in.of.folder), 0o700)
	if err == nil && in.of == codexSigns {
		err = errors.Join(in.writeQuestionSettings(), in.linkSignIn())
	}
	if err != nil {
		done()
		return in, func() {}, err
	}
	return in, done, nil
}

// startClaude starts one of Claude Code's own commands in its folders, in a terminal of its
// own: in a container of the agents' image, or beside the daemon.
//
// It is a process of the daemon and no agent: no list, pane, team or tool knows it, and it gets
// no briefing and no key. What it finds in its environment stands here, and nothing else.
func (r *Runtime) startClaude(in claudeFolders, command ...string) (s *session.Session, stop func(), err error) {
	of := cmp.Or(in.of, claudeSigns)
	agent, err := agentcatalog.Lookup(of.program)
	if err == nil {
		err = r.canStart()
	}
	if err != nil {
		return nil, nil, err
	}
	argv, _ := r.resolve(agent, nil, nil)
	argv = append(argv[:1:1], command...)

	bare, settings, signIn := r.sharedHome(), filepath.Join(in.home, of.folder), in.signIn
	gets := slices.Clone(claudeNeeds)
	var mounts []Mount
	if !bare {
		mounts, settings, signIn = []Mount{{in.signIn, signInAt, "rw"}}, "/home/agent/"+of.folder, signInAt
	} else {
		gets = append(append(gets, "PATH", "HOME", "USER", "LOGNAME", "TMPDIR"), certificateFiles...)
		if in.home == "" {
			gets = append(gets, configFolderEnv, signInFolderEnv)
		}
	}
	if r.apart() { // an agent of before could write in the home
		gets = slices.DeleteFunc(gets, func(name string) bool { return name == "HOME" || name == "TMPDIR" })
	}
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if slices.Contains(gets, name) || strings.HasPrefix(name, "LC_") && name != "LC_TERMINAL" ||
			slices.Contains(certificateFiles, name) && slices.Contains(alsoInherits(), name) {
			env = append(env, kv)
		}
	}
	env = append(env, "DISABLE_AUTOUPDATER=1")
	if r.apart() { // and no browser is on the machine of Agenity: the window shows the address
		env = append(env, "HOME="+in.home, "TMPDIR="+in.home, "BROWSER=true")
	}
	switch {
	case of == codexSigns:
		env = append(env, codexHomeEnv+"="+settings)
	case in.home == "":
	case in.whole:
		env = append(env, configFolderEnv+"="+signIn)
	default:
		env = append(env, configFolderEnv+"="+settings, signInFolderEnv+"="+signIn)
	}

	// The dot keeps the name of its container apart from those of agents, see CheckName.
	name := fmt.Sprintf(".claude-%d", time.Now().UnixNano())
	art, err := r.spawner.Spawn(context.Background(), SpawnRequest{Name: name, AgentHomeDir: in.home, Cwd: "/home/agent", Mounts: r.withName(mounts), Argv: argv, Env: env, Own: true})
	if err != nil {
		return nil, nil, err
	}
	where := ""
	if bare {
		where = cmp.Or(in.home, r.stateDir)
	}
	s, err = session.New(newSessionID("claude-login"), session.Spec{Command: art.LocalArgv, Env: art.LocalEnv, Cwd: where, Cols: 120, Rows: 32})
	if err != nil {
		return nil, nil, err
	}
	return s, func() { _ = r.stopContainer(name, closeClient(s)) }, nil
}

// askClaude runs a command that ends by itself, and returns what it printed.
func (r *Runtime) askClaude(in claudeFolders, command ...string) (string, error) {
	s, stop, err := r.startClaude(in, command...)
	if err != nil {
		return "", err
	}
	defer stop()
	select {
	case <-s.Done():
		return printed(string(s.RingSnapshot())), nil
	case <-time.After(claudeCommandTime):
		return "", fmt.Errorf("`claude %s`: %w after %s", strings.Join(command, " "), errNoReply, claudeCommandTime)
	}
}

// answerIn is the answer of `claude auth status` in what it printed.
func answerIn(said string) (is signInState, ok bool) {
	from, to := strings.Index(said, "{"), strings.LastIndex(said, "}")
	if from < 0 || to < from {
		return is, false
	}
	var answer struct {
		LoggedIn         *bool
		Email            string
		SubscriptionType string
	}
	if json.Unmarshal([]byte(said[from:to+1]), &answer) != nil || answer.LoggedIn == nil {
		return is, false
	}
	return signInState{signedIn: *answer.LoggedIn, email: answer.Email, plan: answer.SubscriptionType}, true
}

// claudeApart says whether this Claude Code takes the sign-in from another folder than its
// settings. A made-up sign-in in an empty folder shows it. When it does not, an agent works in
// the whole folder of its account. It is asked once, and again only without an answer.
func (r *Runtime) claudeApart() bool {
	const try = ".try" // no account can be called that
	defer r.claude.turn(try)()
	r.claude.mu.Lock()
	known := r.claude.apart
	r.claude.mu.Unlock()
	if known != nil {
		return *known
	}
	home := r.accountFolder(try)
	defer os.RemoveAll(home)
	_ = os.RemoveAll(home)
	in := claudeFolders{home: home, signIn: filepath.Join(home, "login")}
	err := errors.Join(os.MkdirAll(filepath.Join(home, ".claude"), 0o700), os.MkdirAll(in.signIn, 0o700))
	if err == nil {
		const madeUp = `{"claudeAiOauth":{"accessToken":"made-up","refreshToken":"made-up","expiresAt":4102444800000,"scopes":["user:inference"],"subscriptionType":"max"}}`
		err = os.WriteFile(filepath.Join(in.signIn, signInFileName), []byte(madeUp), 0o600)
	}
	said := ""
	if err == nil {
		said, err = r.askClaude(in, "auth", "status")
	}
	is, understood := answerIn(said)
	if understood {
		r.claude.mu.Lock()
		r.claude.apart = &is.signedIn
		r.claude.mu.Unlock()
	} else if err == nil {
		err = errors.New("`claude auth status` gave no answer that Agenity understands")
	}
	if !is.signedIn {
		why := ""
		if err != nil {
			why = " (" + err.Error() + ")"
		}
		fmt.Fprintf(os.Stderr, "[agenity] this Claude Code does not take its sign-in from a folder of its own%s: agents on one account share its whole folder, with the settings and the conversations\n", why)
	}
	return is.signedIn
}

func (r *Runtime) lastState(id string) (signInState, bool) {
	r.claude.mu.Lock()
	defer r.claude.mu.Unlock()
	is, known := r.claude.said[id]
	return is, known
}

// signInOf is what Claude Code says about an account now. It is asked again when it wrote the
// file with the sign-in since, and before a start also when the last answer was no good and is
// older than a minute: on a Mac there is no such file.
func (r *Runtime) signInOf(id string, start bool) signInState {
	if r.signInIsHere(id) != nil {
		return signInState{} // of a version before 0.18
	}
	defer r.claude.turn(id)()
	was, known := r.lastState(id)
	_, stamp := r.signInFileOf(id)
	doubt := !was.signedIn || was.unsure || stamp == ""
	again := start && doubt && time.Since(was.asked) > time.Minute
	if known && was.stamp == stamp && !again {
		return was
	}
	in, done, err := r.foldersFor(id)
	defer done()
	return r.askState(id, in, err)
}

// askState asks Claude Code about an account, in the folders of a command on it, and notes the
// answer. The caller has its turn. err is what went wrong before.
func (r *Runtime) askState(id string, in claudeFolders, err error) signInState {
	was, _ := r.lastState(id)
	_, stamp := r.signInFileOf(id)
	is, understood := signInState{}, false
	if err == nil && in.of == codexSigns {
		is, understood, err = r.askCodex(in)
	} else if err == nil {
		said := ""
		said, err = r.askClaude(in, "auth", "status")
		is, understood = answerIn(said)
	}
	if !understood { // the agent will say it when the sign-in does not work
		is = signInState{signedIn: stamp != "", unsure: true}
		if err != nil && !was.unsure {
			fmt.Fprintf(os.Stderr, "[agenity] nobody says whether somebody is signed in to %s: %v\n", r.accountName(id), err)
		}
	}
	is.email, is.plan = cmp.Or(is.email, was.email), cmp.Or(is.plan, was.plan)
	is.asked, is.since = time.Now(), was.since
	_, is.stamp = r.signInFileOf(id)
	r.claude.mu.Lock()
	defer r.claude.mu.Unlock()
	if r.claude.said == nil {
		r.claude.said = map[string]signInState{}
	}
	r.claude.said[id] = is
	return is
}

// signedInSince says whether an account got a sign-in that works after at. While nobody knows
// yet what Claude Code wrote, it did not. It asks nobody.
func (r *Runtime) signedInSince(id string, at time.Time) bool {
	is, _ := r.lastState(id)
	written, stamp := r.signInFileOf(id)
	return is.signedIn && is.stamp == stamp && (written.After(at) || is.since.After(at))
}

// FollowClaudeAccounts asks Claude Code about each account, and again whenever it wrote the
// sign-in, until ctx ends. So a person who signs in elsewhere, for example in a terminal of
// this computer, has the agents back that wait for it.
func (r *Runtime) FollowClaudeAccounts(ctx context.Context) {
	here := map[*signer]bool{}
	for _, s := range signers {
		program, ok := register.Current().Program(s.program)
		here[s] = ok && r.installed(program)
	}
	if !here[claudeSigns] && !here[codexSigns] {
		return
	}
	if here[claudeSigns] {
		r.claudeApart()
	}
	for {
		var ids []string
		for _, a := range r.signedInAccounts() {
			if here[signerOf(a.ID)] {
				ids = append(ids, a.ID)
			}
		}
		if here[claudeSigns] && r.ownMachine() {
			ids = append(ids, hostAccount)
		}
		for _, id := range ids {
			was, known := r.lastState(id)
			if is := r.signInOf(id, false); known && is.signedIn && is.stamp != was.stamp {
				r.signedIn(id, false)
				if !was.signedIn || is.email != was.email || is.plan != was.plan { // else its program has only renewed it
					r.isGoodAgain(id)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(r.accountsEvery):
		}
	}
}

// ─── the account of an agent ─────────────────────────────────────

// storedAccount is the account an agent is to start with: the picked one, or
// else the one it ran on before. "" when neither is known.
func (s SpawnSpec) storedAccount() string { return cmp.Or(s.ClaudeTokenID, s.ClaudeAccount) }

// hasAccount says whether an account is here, signed in or not.
func (r *Runtime) hasAccount(id string) bool {
	if id == hostAccount {
		return r.ownMachine()
	}
	_, ok := r.accountNote(id)
	return ok || slices.ContainsFunc(r.earlierAccounts(), func(a ClaudeAccount) bool { return a.ID == id })
}

// chooseAccount chooses the Claude account for the start of spec, unless that is done. Whoever
// stops an agent to start it again calls this before the stop: when nobody is signed in, the
// agent that runs must stay.
//
// An agent stays on its account. While that one needs a sign-in, the agent waits for it. Only
// one whose account a person removed gets another; see rooms for the order. A new helper gets
// that of the one that starts it, as long as that one is for helpers and has room.
//
// The agents of an account that is by itself get no other one unless a person starts them, also
// when it is gone, and nobody else gets it by himself. See ForItself.
func (r *Runtime) chooseAccount(spec *SpawnSpec) error {
	if spec.account != "" {
		return nil
	}
	by := spec.order()
	if !r.mayOrder(by) {
		return r.noneFor(by, errNoClaudeAccount)
	}
	if err := r.onlyTheirs(spec); err != nil || !register.IsClaude(spec.AgentSlug) {
		return err
	}
	want := spec.storedAccount()
	if spec.itself && spec.seat == nil {
		want = "" // no conversation goes on there, so each start takes the one with the most room
	} else if want == "" && spec.desired != nil && spec.desired.spec.storedAccount() == "" && r.ownMachine() && r.MayRunOn(hostAccount, by) {
		want = hostAccount // so it was without containers before 0.18, and nobody wrote it down
	}
	if want != "" && r.hasAccount(want) {
		if !r.signInOf(want, true).signedIn {
			return signInNeeded{r.accountName(want), claudeSigns}
		}
		spec.account = want
		return nil
	}
	byPerson := spec.asked || spec.startedBy == "" && (want == "" || spec.desired == nil)
	rooms := slices.DeleteFunc(r.forOrder(r.rooms(time.Now()), by), func(s room) bool { return s.maker != "" })
	r.mu.Lock()
	if r.ownMachine() && r.MayRunOn(hostAccount, by) && !slices.ContainsFunc(rooms, func(s room) bool { return s.id == hostAccount }) {
		rooms = append(rooms, room{id: hostAccount, use: r.shifts.Use[hostAccount]}) // nobody asked yet whether somebody is signed in
	}
	near := r.accountAboveLocked(spec, claudeSigns)
	itsOwn, nearsOwn := r.shifts.Use[want] == ForItself, r.shifts.Use[near] == ForItself // it is known of one that is gone too
	leaves := ""
	if spec.itself {
		leaves = r.itselfOff
	}
	r.mu.Unlock()
	if !byPerson && itsOwn {
		return errItsOwnIsGone
	}
	if nearsOwn {
		if r.hasAccount(near) {
			return r.staysWith(spec, near, rooms)
		} else if !byPerson {
			return errItsOwnIsGone
		}
	}
	// What a subscription is for, and that its agents hand over, holds for the agents of agents.
	// A person's own start always gets one. In each part the one with the most room comes first.
	free := func(s room) bool { return !s.closed && s.allows(spec.Goal != "" || Leads(spec.Role)) }
	part := func(s room) int {
		switch {
		case s.id == near && free(s):
			return 0
		case free(s) && (leaves == "" || s.id != leaves):
			if spec.itself && s.barred { // a person waits for it, and it was refused there
				return 2
			}
			return 1
		case s.use != ForItself:
			return 3
		}
		return 4
	}
	slices.SortStableFunc(rooms, func(a, b room) int { return cmp.Compare(part(a), part(b)) })
	if !byPerson {
		rooms = slices.DeleteFunc(rooms, func(s room) bool { return s.use == ForItself })
	}
	full := time.Time{}
	for _, s := range rooms {
		if !r.signInOf(s.id, true).signedIn {
			continue
		}
		if spec.startedBy == "" || spec.desired != nil || free(s) {
			spec.account = s.id
			return nil
		}
		if s.closed && !s.reset.IsZero() && (full.IsZero() || s.reset.Before(full)) {
			full = s.reset
		}
	}
	if !full.IsZero() {
		return fmt.Errorf("no subscription has room for another agent now. The first one is fresh again at %s. %s", full.UTC().Format(freshAgain), thenItGoesOn)
	} else if len(rooms) > 0 && spec.startedBy != "" {
		return errNoRoom
	}
	return r.noneFor(by, errNoClaudeAccount)
}

const (
	freshAgain   = "15:04 UTC on 2 January"
	thenItGoesOn = "Write down where the work stands and end your turn; the work goes on then"
)

var (
	errNoRoom       = errors.New("no subscription that is signed in is meant for this work. The person decides what each one is for, under their picture, My subscriptions")
	errItsOwnIsGone = errors.New("its subscription was only for what a person starts on it, and is not here any more. It gets no other one by itself. Start it to give it another one")
	errGetsNoOther  = errors.New("it gets no other one by itself. Start it to give it another one")
)

// accountAboveLocked is the account of the nearest agent above spec that has one. An agent of
// another program has none.
func (r *Runtime) accountAboveLocked(spec *SpawnSpec, of *signer) string {
	if spec.startedBy == "" {
		return ""
	}
	for _, id := range append([]string{spec.startedBy}, spec.further...) {
		if d := r.desired[id]; d != nil && signerFor(d.spec.AgentSlug) == of && d.spec.ClaudeAccount != "" && r.MayRunOn(d.spec.ClaudeAccount, spec.order()) {
			return d.spec.ClaudeAccount
		}
	}
	return ""
}

// staysWith gives spec the account of the one that starts it, which is by itself, or says why
// it has to wait.
func (r *Runtime) staysWith(spec *SpawnSpec, account string, rooms []room) error {
	if !r.signInOf(account, true).signedIn {
		return signInNeeded{r.accountName(account), claudeSigns}
	}
	for _, s := range rooms {
		if s.id != account || !s.closed || spec.desired != nil {
			continue
		}
		when := ""
		if !s.reset.IsZero() {
			when = fmt.Sprintf(". It is fresh again at %s", s.reset.UTC().Format(freshAgain))
		}
		return fmt.Errorf("your subscription has no room for another agent now, and you get no other one%s. %s", when, thenItGoesOn)
	}
	spec.account = account
	return nil
}

// pickToKeep is the pick that a session goes on with: none when it gave way to
// the account the agent runs on.
func pickToKeep(program, picked, runsOn string) string {
	if register.IsClaude(program) && runsOn != picked {
		return ""
	}
	return picked
}

// claudeHome is the folder whose .claude has the settings and the conversations of an agent.
// home is its home, which without containers is the person's.
func (r *Runtime) claudeHome(d *desired, home string) string {
	if d.claudeHome == "" {
		return home
	}
	return filepath.Join(r.stateDir, d.claudeHome)
}

// settleClaude decides where Claude Code of an agent has what belongs to it alone, and returns
// what leads it there and to its account. Without containers a new agent gets a folder of its
// own. One from before 0.18 stays in the person's, where its conversation is.
func (r *Runtime) settleClaude(d *desired, spec *SpawnSpec, home string) (env []string, mounts []Mount, err error) {
	whole := filepath.Join(accountsFolder, spec.account)
	at := d.claudeHome
	switch apart := r.claudeApart(); {
	case spec.account == hostAccount && (!apart || hostOS == "darwin"):
		// Used in place. On a Mac the sign-in lies in the keychain, under a name that
		// Claude Code makes from the folder.
		at = ""
	case !apart:
		at = whole
	case spec.desired == nil && r.sharedHome():
		at = filepath.Join("agents", d.home, "home")
	}
	was := r.claudeHome(d, home)
	r.mu.Lock()
	d.claudeHome = at // saved with the start, see willStart
	talks := []string{d.conversation}
	r.mu.Unlock()
	spec.claudeHome = r.claudeHome(d, home)

	config, signIn := filepath.Join(spec.claudeHome, ".claude"), r.signInFolder(spec.account)
	if err := r.signInIsHere(spec.account); err != nil {
		return nil, nil, err
	}
	if at != "" {
		if err := os.MkdirAll(config, 0o700); err != nil {
			return nil, nil, err
		}
	}
	if err := r.ownOnly(*spec); err != nil {
		return nil, nil, err
	}
	moved := at != "" // from the .claude of its home, as the agent sees it
	if !r.sharedHome() {
		mounts, config, signIn, moved = []Mount{{signIn, signInAt, "rw"}}, signInAt, signInAt, at == whole
	}
	if moved {
		env = append(env, configFolderEnv+"="+config)
	}
	if at != whole && (moved || spec.account != hostAccount) {
		env = append(env, signInFolderEnv+"="+signIn)
	}

	// A conversation from elsewhere comes along: the agent's own when its folder is another one
	// now, and one of the person's that somebody asked for.
	from := []string{was}
	for _, arg := range spec.AgentArgs {
		if id, err := uuid.Parse(arg[strings.Index(arg, "=")+1:]); err == nil { // --resume id, or --resume=id
			person, _ := os.UserHomeDir()
			talks, from = append(talks, id.String()), append(from, person)
		}
	}
	for _, id := range talks {
		if has, err := r.transcript(spec.claudeHome, id, spec.Cwd, spec.folder); id == "" || has != "" || err != nil {
			continue
		}
		for _, other := range from {
			path, _ := r.transcript(other, id, spec.Cwd, spec.folder)
			if path == "" {
				continue
			}
			to := filepath.Join(spec.claudeHome, ".claude", "projects", filepath.Base(filepath.Dir(path)), filepath.Base(path))
			if err := r.copyTalk(path, to); err != nil {
				return nil, nil, fmt.Errorf("its conversation: %w", err)
			}
			break
		}
	}
	return env, mounts, nil
}

// noteForClaude puts the answers to Claude Code's first questions where an agent without a
// container finds them. In a container the entrypoint does that.
func (r *Runtime) noteForClaude(spec SpawnSpec, secrets, home string) error {
	if !r.sharedHome() || spec.claudeHome == home {
		return nil // it is the person's own file there
	}
	return MergeClaudeNote(filepath.Join(secrets, claudeNote), filepath.Join(spec.claudeHome, ".claude", ".claude.json"))
}

// ─── removing ────────────────────────────────────────────────────

// NameClaudeAccount gives an account a name, "" to have it shown with the address.
func (r *Runtime) NameClaudeAccount(id, name string) error {
	a, ok := r.accountNote(id)
	if !ok {
		return ErrNoSuchAccount
	}
	a.Name = strings.TrimSpace(name)
	return r.writeAccountNote(a)
}

// agentsOn names the agents that work with an account, or have their conversation in it.
func (r *Runtime) agentsOn(id string) (names []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, d := range r.desired {
		if d.claudeHome == filepath.Join(accountsFolder, id) || d.state == stateRuns && signerFor(d.spec.AgentSlug) != nil && d.spec.ClaudeAccount == id {
			names = append(names, d.spec.Name)
		}
	}
	slices.Sort(names)
	return names
}

// RemoveClaudeAccount signs an account out and removes its folder, and what a version before
// 0.18 kept of it. It stays while an agent works with it or has its conversation there.
func (r *Runtime) RemoveClaudeAccount(id string) error {
	if id == hostAccount {
		return errors.New("that is your own sign-in on this computer. End it there: `claude auth logout`")
	}
	if !r.hasAccount(id) {
		return ErrNoSuchAccount
	}
	if users := r.agentsOn(id); len(users) > 0 {
		return fmt.Errorf("%w: %s. Stop or delete them first", ErrAccountInUse, strings.Join(users, ", "))
	}
	defer r.claude.window(id)()
	r.endLoginsOf(id)
	if _, ok := r.accountNote(id); ok {
		// Its maker then knows that nobody uses it any more. Without the network it stays valid
		// there until it ends, and here it is gone in any case.
		done := r.claude.turn(id)
		in, remove, err := r.foldersFor(id)
		if err == nil {
			_, err = r.askClaude(in, signerOf(id).logout...)
		}
		remove()
		done()
		if err != nil {
			fmt.Fprintf(os.Stderr, "[agenity] %s is removed here, but was not signed out: %v\n", r.accountName(id), err)
		}
	}
	return errors.Join(r.forgetEarlier(id), r.forgetAccount(id))
}

func (r *Runtime) forgetAccount(id string) error {
	r.claude.mu.Lock()
	delete(r.claude.said, id)
	r.claude.mu.Unlock()
	return os.RemoveAll(r.accountFolder(id))
}

// forgetEarlier removes the sign-in of an account from the vault.
func (r *Runtime) forgetEarlier(id string) error {
	if r.vaultNow() == nil || !slices.ContainsFunc(r.vaultNow().ListByProvider(claudeAccountKind), func(c VaultCredMeta) bool { return c.ID == id }) {
		return nil
	}
	return r.vaultNow().Delete(id)
}

var earlierHelper = regexp.MustCompile(`^oauth-capture-\d+$`)

// removeOldSignIns removes the folders of accounts that nobody finished signing in to, and what
// versions before 0.18 left of sign-ins: the homes of their helpers, and the copies that agents
// had. An agent can be called like a helper, and keeps its home; when nobody could read which
// agents there are, all of them stay.
func (r *Runtime) removeOldSignIns() {
	remove := func(path string) {
		if err := os.RemoveAll(path); err != nil {
			fmt.Fprintf(os.Stderr, "[agenity] a sign-in for Claude is still in %s, because Agenity cannot remove it: %v. The next start of Agenity tries it again\n", path, err)
		}
	}
	accounts, _ := os.ReadDir(filepath.Join(r.stateDir, accountsFolder))
	for _, e := range accounts {
		if _, ok := r.accountNote(e.Name()); !ok {
			remove(r.accountFolder(e.Name()))
		}
	}
	r.mu.Lock()
	unknown := r.sessionsRepo != nil && r.desiredRepo == nil // see LoadAgents
	agents := map[string]bool{}
	for name := range r.byName {
		agents[name] = true
	}
	for _, d := range r.desired {
		agents[cmp.Or(d.home, d.spec.Name)] = true
	}
	r.mu.Unlock()
	all, _ := os.ReadDir(filepath.Join(r.stateDir, "agents"))
	for _, e := range all {
		dir := filepath.Join(r.stateDir, "agents", e.Name())
		if e.IsDir() && earlierHelper.MatchString(e.Name()) && !agents[e.Name()] && !unknown {
			remove(dir)
			continue
		}
		copies, _ := filepath.Glob(filepath.Join(dir, "secrets", "*", "claude-credentials"))
		for _, path := range copies {
			remove(path)
		}
		// The agent can have put a link anywhere there.
		if home, err := os.OpenRoot(filepath.Join(dir, "home")); err == nil {
			_ = home.Remove(filepath.Join(".claude", signInFileName))
			_ = home.Close()
		}
	}
}
