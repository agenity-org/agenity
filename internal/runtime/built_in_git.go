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
	"sync/atomic"
	"time"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/gitserver"
	"github.com/agenity-org/agenity/internal/trouble"
)

// The Git server that runs beside Agenity for whoever has none of their own, which people read as "the built-in Git server". Which one it is
// says a connector (internal/gitserver, docs/adr/0106), and nobody here asks for its name. A person chooses it, or Agenity takes the one that it
// had before, or the first that can run here. It is settled once, when Agenity begins: the repositories lie in the folder of the server that
// made them, and no other one serves them. One that was chosen gives way to nobody.

// ownGit is the server of one Agenity. Where none runs, why says what helps.
type ownGit struct {
	gitserver.Brought
	why string
}

// ownGits has them by the state folder. An Agenity has one; tests have many.
var ownGits = struct {
	sync.Mutex
	of map[string]ownGit
}{of: map[string]ownGit{}}

// How the last start went, for whoever has to hear it at once: a start can take minutes.
var (
	gitTrouble atomic.Value // the string of BuiltInGitTrouble
	gitAt      atomic.Value // its address, as GitServer has it, since somebody has used it
	gitComes   atomic.Bool  // somebody starts it, or it has ended and is started again
	gitStands  atomic.Pointer[func()]
	gitStood   atomic.Int64 // how often it came to stand: what it did not answer before is asked again
	gitRests   sync.Map     // the address of each one that this Agenity had and does not run any more, with why
)

const (
	gitServersFile = "git-servers.json" // the addresses of those that were here, also when their connector goes away
	gitPause       = 5 * time.Second    // before the next start after one that failed, and twice as long each time
	gitLongPause   = 5 * time.Minute
	chooseGit      = " on the page Connectors, under Code"
)

// gitServerHere is the one of this state folder.
func gitServerHere(stateDir string) ownGit {
	ownGits.Lock()
	defer ownGits.Unlock()
	one, is := ownGits.of[stateDir]
	if !is {
		all := gitServers(stateDir)
		one = pickGitServer(all, "", !besideAgents())
		remembersGitServers(stateDir, one, all)
		ownGits.of[stateDir] = one
	}
	return one
}

// startsGitServer settles which one it is, for an Agenity that begins. alone: no agent runs in a container of this computer.
func startsGitServer(stateDir, chosen string, alone bool) {
	all := gitServers(stateDir)
	is := pickGitServer(all, chosen, alone)
	remembersGitServers(stateDir, is, all)
	ownGits.Lock()
	was := ownGits.of[stateDir]
	same := was.Server != nil && was.ID == is.ID // in one process it goes on
	if !same {
		ownGits.of[stateDir] = is
	}
	ownGits.Unlock()
	if !same && was.Server != nil {
		was.Ends() // not while anybody waits here: it can be in the middle of its start, and that asks which one it is
	}
}

func gitServers(stateDir string) []gitserver.Brought {
	return gitserver.Begin(gitserver.In{State: stateDir, Outside: toHostPath, Network: agentNetwork,
		Begins: func() { gitComes.Store(true) },
		Went:   func(err error) error { return noteGitServer(stateDir, err) }})
}

// endGitServersOfBefore ends what still runs of one that is not the one any more.
func endGitServersOfBefore(stateDir string) {
	now := gitServerHere(stateDir)
	for _, s := range gitServers(stateDir) {
		if s.ID == now.ID || s.Admin().Address == "" {
			continue
		}
		if err := s.Rests(); err != nil {
			fmt.Fprintf(os.Stderr, "[agenity-git] %s was not chosen, and its container still runs: %v\n", s.Name, err)
		}
	}
}

// pickGitServer is the one of these that it is, when this one is chosen.
func pickGitServer(all []gitserver.Brought, chosen string, alone bool) ownGit {
	var off []string
	may := slices.DeleteFunc(slices.Clone(all), func(s gitserver.Brought) bool {
		if chosen != "" && s.ID != chosen {
			return true
		}
		is := connectors.Here.IsOff(connectors.GitServer, s.ID)
		if is {
			off = append(off, s.Name)
		}
		return is
	})
	one := ownGit{}
	for _, fits := range []func(gitserver.Brought) bool{
		func(s gitserver.Brought) bool { return s.Admin().Address != "" }, // its repositories are here
		func(s gitserver.Brought) bool { return s.Here(alone) },
		func(gitserver.Brought) bool { return true },
	} {
		if i := slices.IndexFunc(may, fits); i >= 0 {
			one.Brought = may[i]
			break
		}
	}
	switch {
	case one.Server != nil:
	case len(off) > 0:
		one.why = strings.Join(off, " and ") + either(len(off) > 1, " are", " is") + " switched off on the page Connectors. Switch it on there" + again
	case chosen == builtin.Nobody:
		one.why = "nobody was chosen to do it" + chooseGit + ". Choose it there" + again
	case chosen != "":
		one.why = "what was chosen to do it is not there any more. Choose" + chooseGit + " who does it," + again
	default:
		one.why = "this Agenity has none"
	}
	return one
}

// BuiltInGitBy is the connector whose server is the built-in Git server, "" where none can run.
func (r *Runtime) BuiltInGitBy() string {
	if !r.ReachesBuiltInGit() {
		return ""
	}
	return gitServerHere(r.stateDir).ID
}

// BuiltInGitChoice is who is the built-in Git server since this Agenity began, and who could be.
func (r *Runtime) BuiltInGitChoice() StartsHere {
	is := StartsHere{By: r.BuiltInGitBy(), Chosen: r.Rules().DoneBy(connectors.GitServer, ""), Can: []CouldStart{}, Idle: []string{}}
	all := gitServers(r.stateDir)
	for _, s := range all {
		one := CouldStart{ID: s.ID, Name: s.Name, Off: connectors.Here.IsOff(connectors.GitServer, s.ID)}
		if !s.Here(r.sharedHome()) {
			one.Missing = "it cannot run where this Agenity runs"
		}
		is.Can = append(is.Can, one)
	}
	next := ""
	if s := pickGitServer(all, is.Chosen, r.sharedHome()); s.Server != nil && s.Here(r.sharedHome()) {
		next = s.ID
	}
	if next != is.By {
		is.Next = &next
	}
	return is
}

// gitServerWas is what stays known of a server without its connector.
type gitServerWas struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

// remembersGitServers keeps the address of each one that has repositories here, so that a person hears why one of them is not served now.
func remembersGitServers(stateDir string, runs ownGit, all []gitserver.Brought) {
	path, known := filepath.Join(stateDir, gitServersFile), map[string]gitServerWas{}
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &known)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "[agenity-git] which Git servers were here cannot be read: %v\n", err)
		known = map[string]gitServerWas{}
	}
	was := maps.Clone(known)
	for _, s := range all {
		if at := s.Admin().Address; at != "" {
			known[s.ID] = gitServerWas{s.Name, at}
		}
	}
	if !maps.Equal(was, known) {
		if err := writeWhole(path, known); err != nil {
			fmt.Fprintf(os.Stderr, "[agenity-git] which Git servers were here cannot be written down: %v\n", err)
		}
	}
	for id, its := range known {
		if at := GitServer(its.Address); runs.Server != nil && id == runs.ID {
			gitRests.Delete(at)
		} else {
			gitRests.Store(at, its.Name+", the built-in Git server that has this project, does not run: "+gitServerRests(id, runs)+". Nothing of it is deleted.")
		}
	}
}

// gitServerRests is why this one does not run, and what helps.
func gitServerRests(id string, runs ownGit) string {
	switch {
	case !gitserver.Has(id):
		return "its connector is no part of this Agenity"
	case connectors.Here.IsOff(connectors.GitServer, id):
		return "it is switched off on the page Connectors. Switch it on there" + again
	case runs.Server != nil:
		return runs.Name + " was chosen in its place" + chooseGit + ". Choose it there" + again
	}
	return runs.why
}

// BuiltInGitRests is why the built-in Git server at an address does not run any more, in words for a person, and "" for every other address.
func BuiltInGitRests(address string) string {
	if server := GitServer(address); server != "" {
		if why, rests := gitRests.Load(server); rests {
			return why.(string)
		}
	}
	return ""
}

// OnBuiltInGit has do called each time that the built-in Git server stands after a start. It must not
// wait for anybody.
func OnBuiltInGit(do func()) { gitStands.Store(&do) }

// IsBuiltInGit says whether an address is of a built-in Git server. Only Agenity and its agents reach
// it, so its address says nothing to a person.
func IsBuiltInGit(address string) bool {
	at, _ := gitAt.Load().(string)
	return at != "" && GitServer(address) == at || BuiltInGitRests(address) != ""
}

// BuiltInGitStarts says whether an address is of the built-in Git server while that one starts. Nobody
// has to ask it before OnBuiltInGit.
func BuiltInGitStarts(address string) bool {
	trouble, _ := gitTrouble.Load().(string)
	return trouble == "" && gitComes.Load() && IsBuiltInGit(address) && BuiltInGitRests(address) == ""
}

// BuiltInGitSilent says to a person why the built-in Git server does not answer, "" for the address of
// another server.
func BuiltInGitSilent(address string) string {
	trouble, _ := gitTrouble.Load().(string)
	rests := BuiltInGitRests(address)
	switch {
	case rests != "":
		return rests
	case !IsBuiltInGit(address):
		return ""
	case trouble != "":
		return trouble
	case gitComes.Load():
		return "The built-in Git server is starting. This takes a moment."
	}
	return "The built-in Git server does not answer now. Try again in a minute."
}

// BuiltInGitTrouble says to a person why the built-in Git server does not run. It is "" when it
// runs, when nobody has needed it, and for the address of another server.
func BuiltInGitTrouble(stateDir, address string) string {
	words, _ := gitTrouble.Load().(string)
	if GitServer(address) != GitServer(builtInLogin(stateDir).address) {
		return ""
	}
	return words
}

// noteGitServer keeps how a start of the built-in Git server went, and puts an error into words.
func noteGitServer(stateDir string, err error) error {
	is, words := gitServerHere(stateDir), ""
	if errors.Is(err, gitserver.ErrStarts) {
		gitComes.Store(true)
	} else if err != nil {
		words = "The built-in Git server does not run: " + strings.TrimRight(err.Error(), ".") + "."
		if version, folder := is.Before(); folder != "" {
			words += fmt.Sprintf(" What it had before, as %s %s left it, lies in %s.", is.Name, version, folder)
		}
		err = errors.New(words)
	}
	gitTrouble.Store(words)
	if login := builtInLogin(stateDir); login.address != "" {
		gitAt.Store(GitServer(login.address))
	}
	if err == nil && gitComes.Swap(false) {
		remembersGitServers(stateDir, is, []gitserver.Brought{is.Brought})
		gitStood.Add(1)
		if do := gitStands.Load(); do != nil {
			(*do)()
		}
	}
	return err
}

// ReachesBuiltInGit says whether there is a built-in Git server here.
func (r *Runtime) ReachesBuiltInGit() bool {
	is := gitServerHere(r.stateDir)
	return is.Server != nil && is.Here(r.sharedHome())
}

// BuiltInRepository is a repository at the built-in Git server.
type BuiltInRepository struct {
	Address string // of a clone, without a login
	Made    bool   // it is a new one
}

// EnsureBuiltInGit starts the built-in Git server where it does not run, and makes the repository of this name there, unless one is there. ""
// makes none. Whoever asks while it starts waits for the one start. An error is a sentence for the person.
func EnsureBuiltInGit(stateDir, name string) (*BuiltInRepository, error) {
	is := gitServerHere(stateDir)
	if is.Server == nil {
		return nil, errors.New("The built-in Git server does not run: " + is.why + ".")
	}
	if err := is.Runs(); err != nil {
		return nil, err
	}
	if name == "" {
		return &BuiltInRepository{}, nil
	}
	address, made, err := is.Make(name)
	if err != nil {
		return nil, fmt.Errorf("The built-in Git server did not make the project: %w", err)
	}
	return &BuiltInRepository{address, made}, nil
}

// BuiltInKind is how the built-in Git server answers, also where a person wants none now, and "" where there is none.
func BuiltInKind(stateDir string) GitProviderKind {
	if is := gitServerHere(stateDir); is.Server != nil {
		return is.Kind()
	}
	for _, one := range gitServers(stateDir) {
		return one.Kind()
	}
	return ""
}

// builtInAdmin is the login of Agenity at the built-in Git server, without an address where nobody has used it.
func builtInAdmin(stateDir string) gitserver.Admin {
	if is := gitServerHere(stateDir); is.Server != nil {
		return is.Admin()
	}
	return gitserver.Admin{}
}

// BuiltInGitAccount is the built-in Git server as an account: its address, and the name and
// password that Agenity itself asks it with, as its administrator. The address is empty until somebody used it.
func (r *Runtime) BuiltInGitAccount() (address, login string) {
	is := builtInAdmin(r.stateDir)
	if is.Address == "" {
		return "", ""
	}
	return is.Address, is.User + ":" + is.Password
}

// builtInPath is the repository in an address at the built-in Git server, as owner/name in small
// letters, and "" for every other address.
func builtInPath(stateDir, address string) string {
	l := builtInLogin(stateDir)
	if !l.builtIn || GitServer(l.address) != GitServer(address) {
		return ""
	}
	path := strings.TrimPrefix(strings.ToLower(WithoutUser(address)), strings.ToLower(strings.TrimRight(l.address, "/"))+"/")
	path = strings.TrimSuffix(strings.TrimRight(path, "/"), ".git")
	if !builtInRepositoryPath.MatchString(path) {
		return ""
	}
	return path
}

var builtInRepositoryPath = regexp.MustCompile(`^[a-z0-9_.-]*[a-z0-9_-][a-z0-9_.-]*/[a-z0-9_.-]*[a-z0-9_-][a-z0-9_.-]*$`)

// builtInLoginAt is the login of the agents of a project at an address of the built-in Git server. One that
// has none yet gets it now.
func builtInLoginAt(stateDir, address string) (user, token string, err error) {
	return builtInLoginOf(stateDir, address, false)
}

// builtInItselfAt is the login with which Agenity itself writes there. No agent gets it.
func builtInItselfAt(stateDir, address string) (user, token string, err error) {
	return builtInLoginOf(stateDir, address, true)
}

func builtInLoginOf(stateDir, address string, itself bool) (user, token string, err error) {
	is, path := gitServerHere(stateDir), builtInPath(stateDir, address)
	if path == "" {
		return "", "", &GitRefusal{Words: cmp.Or(BuiltInGitRests(address), "There is no project of the built-in Git server at "+WithoutUser(address)+".")}
	}
	if folder := is.Aside(path); folder != "" {
		return "", "", &GitRefusal{Words: fmt.Sprintf("The built-in Git server does not serve %s any more: in its folder lies something that git does not make there, "+
			"and Agenity opens no such folder. Nothing of it is deleted. It lies in %s.", path, folder)}
	}
	user, token, err = is.Login(path, itself)
	if errors.Is(err, gitserver.ErrNone) {
		return "", "", &GitRefusal{Private: true, Words: "The built-in Git server has no project " + path + " any more."}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime: the login of %s at the built-in Git server: %v\n", path, err)
	}
	if token == "" {
		return "", "", &GitRefusal{Words: trouble.Says("The built-in Git server gives no login for "+path+" now.", err)}
	}
	return user, token, nil
}

// endBuiltInGit ends the built-in Git server with the daemon.
func (r *Runtime) endBuiltInGit() {
	r.gitServerMu.Lock()
	end, ended := r.gitServerEnd, r.gitServerEnded
	r.gitServerMu.Unlock()
	if end != nil { // what goes on in the background starts nothing after this
		end()
		<-ended
	}
	if is := gitServerHere(r.stateDir); is.Server != nil {
		is.Ends()
	}
}

// StartBuiltInGit starts the built-in Git server in the background when somebody has used it before,
// and else only where it is wanted: its first start takes a while, and an agent asks for it at once.
// Then it sees to it that each project there has its login and only Agenity that of the administrator.
func (r *Runtime) StartBuiltInGit(wanted bool) {
	go endGitServersOfBefore(r.stateDir)
	login := builtInLogin(r.stateDir)
	if !r.ReachesBuiltInGit() || !wanted && !login.builtIn {
		return
	}
	r.gitServerMu.Lock()
	defer r.gitServerMu.Unlock()
	if r.gitServerEnded != nil {
		select {
		case <-r.gitServerEnded:
		default:
			return // one at a time
		}
	}
	ctx, end := context.WithCancel(context.Background())
	ended := make(chan struct{})
	r.gitServerEnd, r.gitServerEnded = end, ended
	if login.address != "" {
		gitAt.Store(GitServer(login.address))
	}
	gitComes.Store(true) // who begins to ask after this knows it
	go func() {
		defer close(ended)
		is, logins := gitServerHere(r.stateDir), false
		for pause := gitPause; ctx.Err() == nil; pause = min(2*pause, gitLongPause) {
			err := is.Runs()
			if err == nil {
				if err = is.Settle(ctx, logins); errors.As(err, new(gitserver.Lacks)) {
					logins = true // the administrator has a new login since this start, and only a project lacks one
				}
			}
			if err == nil || ctx.Err() != nil {
				return
			}
			fmt.Fprintf(os.Stderr, "[agenity-git] %v\n", err)
			if errors.Is(err, gitserver.ErrStarts) {
				pause = gitPause // it is only looked for its answer once more
			}
			select {
			case <-ctx.Done():
			case <-time.After(pause): // a computer that has just started can be without internet
			}
		}
	}()
}

// writeWhole writes a file with a login in it: whole or not at all, also when the power fails.
func writeWhole(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path+".tmp", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
