package runtime

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/rights"
)

// What an agent gets of the machine's files.
//
// A person starts an agent in any folder. An agent starts another one only in
// its own folder, in a repository that the daemon cloned, and in what a person
// allowed: the folder they named when they started the daemon, and each one where
// they have started an agent. Their home is never allowed in this way. The state
// folder holds the token, the vault and its key, and no container shows them,
// whoever starts it.
//
// An agent may write in its folder, so a path below it can become a link at any
// moment, also between a look at it and the mount. Therefore an agent that is
// started below the folder of the one that asks, or below an allowed one, gets
// the whole folder and begins further down.
//
// One for which nobody named a folder gets one of its own (own_folder.go). Only that
// agent can start others there.
//
// Without containers all agents are one user and reach the same files. The rules
// then keep an agent from a mistake, not from what it wants to do.

// ErrFolder is wrapped by the error of a start in a folder that cannot be used.
var ErrFolder = errors.New("this folder cannot be used")

// folder is what an agent works in. The zero value is none.
type folder struct {
	at   string // where the agent sees it
	real string // where it lies, without any link, as it was at the agent's first start
}

// Mount is a place of the machine that a container shows.
type Mount struct {
	From, At string
	Mode     string // "rw" or "ro"
}

// still returns an error when the folder is gone or somebody put a link on the
// way to it.
func (f folder) still() error {
	if f.real == "" {
		return nil
	}
	now, err := filepath.EvalSymlinks(f.real)
	if err != nil {
		return fmt.Errorf("its folder: %w", err)
	}
	if now != f.real {
		return fmt.Errorf("its folder %s was replaced by a link to %s", f.real, now)
	}
	return nil
}

// inside says whether path is dir or below it, by their names alone.
func inside(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}

// holds says whether path is dir or below it, and where. It compares the folders
// themselves: a second name for one of them, by a bind mount or by other letters
// where case does not count, makes no difference.
func holds(dir, path string) (rel string, ok bool) {
	want, err := os.Stat(dir)
	if err != nil {
		return "", false
	}
	for {
		if is, err := os.Stat(path); err == nil && os.SameFile(is, want) {
			return rel, true
		}
		up := filepath.Dir(path)
		if up == path {
			return "", false
		}
		rel, path = filepath.Join(filepath.Base(path), rel), up
	}
}

// stateFolder is where the state folder lies, without any link.
func (r *Runtime) stateFolder() (string, error) {
	abs, err := filepath.Abs(r.stateDir)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

// SpawnFor starts an agent for another agent, the caller. It refuses a folder
// that an agent may not choose, and a caller that is gone: nobody would have started
// the new one.
func (r *Runtime) SpawnFor(by Caller, spec SpawnSpec) (*SessionInfo, *session.Session, error) {
	if looksLikePerson(spec.Name) {
		return nil, nil, fmt.Errorf("no agent is started under the name %q: it stands for the person", spec.Name)
	}
	if err := CheckNewName(spec.Name); err != nil {
		return nil, nil, err
	}
	var own folder
	ownCwd := ""
	r.mu.Lock()
	name := r.nowLocked(by)
	if info, err := r.agentLocked(name); err == nil {
		own, ownCwd = info.folder, info.Cwd
	}
	me, known := r.standingLocked(name)
	spec.startedBy, spec.words = me.id, ""
	starts := SpawnSpec{}
	if d := r.desired[me.id]; d != nil {
		spec.further, spec.For, starts = d.above(), d.spec.For, d.spec
		spec.only = d.only // its order can have words that the caller has got
	}
	r.mu.Unlock()
	if r.rights.Load() != nil && starts.AgentSlug != "" && r.forAll(starts) {
		spec.words = wordsOfAll
	}
	if by.ID != "" && !known {
		return nil, nil, fmt.Errorf("there is no agent %q any more", by.Name)
	}
	spec.Goal = "" // a person gives it
	spec.Stays = spec.Where == "here"
	r.onItsRole(&spec)
	var err error
	if spec.Where == "" { // nobody named one
		if spec.Where = cmp.Or(r.PlaceFor(spec.AgentSlug), "here"); spec.Where != "here" && !r.OnlyElsewhere(spec.AgentSlug) {
			// Its code comes from the git server there. Whoever has none, or none that anybody can tell now, or names
			// another folder, wants it here.
			if repo, _, none, _ := r.farRepositoryFor(name); repo == "" || none || spec.Cwd != "" && filepath.Clean(spec.Cwd) != filepath.Clean(ownCwd) {
				spec.Where = "here"
			}
		}
	}
	if no := r.NotBeside(spec.AgentSlug, spec.Where); no != nil {
		return nil, nil, r.goOnWithout(no, me.id)
	}
	if !slices.ContainsFunc(r.Choices(spec.order()).ForAgents().Places, func(p PlaceChoice) bool { return p.ID == spec.Where }) {
		return nil, nil, fmt.Errorf("no agent can start in the place %q now. agenity.choices names the places", spec.Where)
	}
	if spec.Where = r.StartsIn(spec.Where, &spec); spec.Where != "here" {
		if spec.RepoURL, spec.GitProvider, spec.noAccount, err = r.farRepositoryFor(name); err != nil {
			return nil, nil, fmt.Errorf("no agent is started there now: %w", err)
		}
	} else if own.at == "" && spec.Cwd == "" {
		if spec.folder, err = r.cloneForHelper(name, spec.Name); err != nil {
			return nil, nil, err
		}
		spec.Cwd = spec.folder.at
	} else if spec.folder, spec.Cwd, err = r.folderForAgent(own, spec); err != nil {
		return nil, nil, err
	} else if err = r.notOfAnother(name, own, me, spec.folder); known && err != nil {
		return nil, nil, err
	}
	order := spec.order()
	order.Team = cmp.Or(order.Team, "default")
	model, err := r.modelFor(spec.AgentSlug, spec.StatSheet.ModelTier, order)
	if err != nil {
		return nil, nil, err
	}
	spec.StatSheet.ModelTier = model
	if err := cmp.Or(r.CheckRoles(spec.Carries), r.checkSkills(spec.Skills)); err != nil {
		return nil, nil, err
	}
	if spec.Skills == nil { // it named none, and not that it wants none
		spec.Skills = r.skillsThatFit(spec)
	}
	spec.ByPerson, spec.Anyway, spec.Lets = false, false, false // what that costs the others only a person decides
	info, s, err := r.Spawn(spec)
	if no := (*NoMemory)(nil); errors.As(err, &no) {
		err = r.goOnWithout(no, me.id)
	} else if places.IsFull(err) || errors.As(err, new(*CouldRead)) || errors.Is(err, rights.ErrNotLetIn) {
		err = r.goOnWithout(err, me.id)
	}
	return info, s, err
}

// folderForAgent is what a new agent gets when an agent with the folder own asks
// for one in spec.Cwd, and where in it the new one begins.
func (r *Runtime) folderForAgent(own folder, spec SpawnSpec) (f folder, cwd string, err error) {
	asked := spec.Cwd
	if asked == "" && own.at == "" {
		return folder{}, "", nil // the caller has none to share
	}
	const where = "An agent can start another one in its own folder, in a repository that Agenity cloned, or in a folder that a person allowed"
	refuse := func(why string) (folder, string, error) {
		name := asked
		if name == "" {
			name = own.at
		}
		return folder{}, "", fmt.Errorf("no agent is started in %s: %s", name, why)
	}
	cwd = asked
	if !filepath.IsAbs(cwd) {
		cwd = own.at + string(filepath.Separator) + cwd
	}
	cwd = filepath.Clean(cwd)
	path, mine := cwd, own.at != "" && inside(cwd, own.at)
	if mine {
		rel, _ := filepath.Rel(own.at, cwd)
		path = filepath.Join(own.real, rel)
	}
	state, err := r.stateFolder()
	if err != nil {
		return folder{}, "", err
	}
	// Neither tells what is there.
	const notMine = "there is no such folder, or a link leads out of the folder of the agent that asks. " + where
	notAllowed := "it is not allowed. " + where + ". Ask the person who runs Agenity: "
	if each(r.decides(spec), isFirst) {
		notAllowed += "starting it with this folder as --cwd allows it"
	} else {
		notAllowed += "once they have started an agent of this project there, others of it can"
	}
	real, err := filepath.EvalSymlinks(path)
	is, statErr := os.Stat(path)
	if err != nil || statErr != nil || !is.IsDir() {
		if mine {
			return refuse(notMine)
		}
		return refuse(notAllowed)
	}
	if clones := filepath.Join(state, "workspaces"); real != clones && inside(real, clones) {
		rel, _ := filepath.Rel(clones, real)
		first, _, _ := strings.Cut(rel, string(filepath.Separator))
		if strings.HasPrefix(first, ".") {
			return refuse(notAllowed) // it is being made
		}
		clone := filepath.Join(clones, first)
		if isOwnName(first) && !inside(own.real, clone) {
			return refuse(notAllowed) // it belongs to another agent
		}
		return folder{at: clone, real: clone}, real, nil
	}
	if mine && (own.still() != nil || !inside(real, own.real)) {
		return refuse(notMine)
	}
	// When the state folder lies in the caller's own folder, it is covered there.
	_, inState := holds(state, real)
	if _, around := holds(real, state); inState || around && !mine {
		return refuse("Agenity's own data lies there. " + where + ", but never in this one")
	}
	if mine {
		return own, cwd, nil
	}
	if allowed := r.allowedFolder(real, state, spec); allowed != "" {
		return folder{at: allowed, real: allowed}, real, nil
	}
	if holdsHome(real) {
		return refuse("the home of the person who runs Agenity lies there. " + where + ", but never in this one")
	}
	return refuse(notAllowed)
}

// allowedFolder is the widest folder that a person allowed and that path is in, or
// "". Agents work in the widest one, and could put a link in the place of one in
// it. One that holds the state folder or the person's home allows nothing: it would
// come with it. A folder in which another project works is allowed to nobody but whoever that is for, too.
func (r *Runtime) allowedFolder(path, state string, by SpawnSpec) string {
	found := ""
	for _, dir := range append(r.startedByPerson(), r.namedFolder) {
		if dir == "" || !inside(path, dir) || found != "" && len(dir) >= len(found) {
			continue
		}
		if _, around := holds(dir, state); !around && !holdsHome(dir) && r.sharesFolder(dir, by) {
			found = dir
		}
	}
	return found
}

// holdsHome says whether dir is the home of the person who runs the daemon, or
// holds it. A service can run with another HOME than the one in the list of users.
func holdsHome(dir string) bool {
	home, _ := os.UserHomeDir()
	homes := []string{home}
	if u, err := user.Current(); err == nil {
		homes = append(homes, u.HomeDir)
	}
	return slices.ContainsFunc(homes, func(home string) bool {
		if home == "" {
			return false
		}
		if real, err := filepath.EvalSymlinks(home); err == nil {
			home = real // the folders above a link do not hold what it leads to
		}
		_, ok := holds(dir, home)
		return ok
	})
}

// AllowFolder lets agents start others in dir, which the person named when they
// started the daemon, until the daemon ends. It is called before any agent starts.
func (r *Runtime) AllowFolder(dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	r.namedFolder, err = filepath.EvalSymlinks(abs)
	return err
}

// settleFolder decides what the agent of spec gets, before anything is written or
// started. A restart keeps the folder of the first start.
func (r *Runtime) settleFolder(spec *SpawnSpec) error {
	state, err := r.stateFolder()
	if err != nil {
		return err
	}
	if real := spec.folder.real; real != "" {
		again, err := r.ownFolderAgain(spec.folder, spec.Cwd)
		if err := errors.Join(err, spec.folder.still(), r.linkToState(real)); err != nil {
			return err
		}
		if again {
			spec.folderAgain = true
		}
		return r.worksIn(real)
	}
	if spec.desired == nil && (spec.Cwd == "" || r.isHomeThatEnds(spec.Cwd)) {
		dir, err := r.makeOwnFolder(spec.Name)
		if err != nil {
			return err
		}
		spec.Cwd, spec.folder, spec.madeFolder = dir, folder{at: dir, real: dir}, dir
		return r.worksIn(dir)
	}
	if spec.Cwd == "" {
		return nil // it was started before, and works where the daemon does
	}
	real, err := r.follow(spec.Cwd)
	if errors.Is(err, errLeadsOut) {
		// Only a person gets this far: an agent's folder is settled in SpawnFor.
		if to, err := filepath.EvalSymlinks(spec.Cwd); err == nil {
			return fmt.Errorf("agents have worked around %s, so Agenity follows no link there that leads out of their folder. Start this one in the folder that it leads to: %s", spec.Cwd, to)
		}
	}
	if err == nil {
		_, err = os.Stat(real)
	}
	if err != nil {
		return fmt.Errorf("its folder: %w", err)
	}
	if err := r.linkToState(real); err != nil {
		return err
	}
	if _, in := holds(state, real); in && !inside(real, filepath.Join(state, "workspaces")) {
		return fmt.Errorf("no agent is started in %s: Agenity keeps its own data there", spec.Cwd)
	}
	spec.folder = folder{at: spec.Cwd, real: real}
	return r.worksIn(real)
}

// linkToState returns an error when the daemon found its state folder through a
// link in dir. An agent in dir could put a folder of its own in the place of the
// link, and the next daemon would keep its data there.
func (r *Runtime) linkToState(dir string) error {
	if r.sharedHome() {
		return nil
	}
	for _, link := range r.stateLinks {
		if _, there := holds(dir, filepath.Dir(link)); there {
			return fmt.Errorf("no agent is started in %s: Agenity reaches its own data through a link there, %s. Start Agenity with --state-dir %s, then an agent can work there", dir, link, r.stateDir)
		}
	}
	return nil
}

// mounts is what the container of the agent shows of the machine: its folder,
// and over the state folder, when that lies in it, an empty one with only what
// the agent needs from there.
func (r *Runtime) mounts(agent string, f folder) ([]Mount, error) {
	if f.real == "" {
		return nil, nil
	}
	if err := f.still(); err != nil {
		return nil, err
	}
	state, err := r.stateFolder()
	if err != nil {
		return nil, err
	}
	all := []Mount{{f.real, f.at, "rw"}}
	rel, ok := holds(f.real, state)
	if !ok {
		return all, nil
	}
	// Each folder on the way is a mount of its own. The agent cannot rename those,
	// and so cannot move the state folder to where a later start does not cover it.
	for i, c := range rel {
		if c == filepath.Separator {
			all = append(all, Mount{filepath.Join(f.real, rel[:i]), filepath.Join(f.at, rel[:i]), "rw"})
		}
	}
	// The places for the mounts in it have to be there, because it is read-only.
	// The session folder gets its own mount, see mcpMounts.
	cover := filepath.Join(state, "agents", agent, "cover")
	all = append(all, Mount{cover, filepath.Join(f.at, rel), "ro"})
	places := []string{filepath.Join("sessions", agent), "workspaces"}
	clones, err := os.ReadDir(filepath.Join(state, "workspaces"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, clone := range clones {
		if clone.IsDir() && !strings.HasPrefix(clone.Name(), ".") && !isOwnName(clone.Name()) { // else it is being made, or belongs to another agent
			place := filepath.Join("workspaces", clone.Name())
			places = append(places, place)
			all = append(all, Mount{filepath.Join(state, place), filepath.Join(f.at, rel, place), "rw"})
		}
	}
	for _, place := range places {
		if err := os.MkdirAll(filepath.Join(cover, place), 0o755); err != nil {
			return nil, err
		}
	}
	return all, nil
}

// startedByPerson are the folders in which a person has started an agent, each
// without any link, as it was then.
func (r *Runtime) startedByPerson() []string {
	r.foldersMu.Lock()
	defer r.foldersMu.Unlock()
	return r.readFolders(personsFolders)
}

// The lists of folders in the state folder.
const (
	personsFolders = "persons-folders.json" // where a person has started an agent
	agentsFolders  = "agents-folders.json"  // where any agent has worked; see links.go
)

func (r *Runtime) readFolders(list string) []string {
	all := []string{}
	b, err := os.ReadFile(filepath.Join(r.stateDir, list))
	if err == nil {
		err = json.Unmarshal(b, &all)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "[chepherd-folders] this list of folders does not count: %v\n", err)
	}
	return all
}

func (r *Runtime) writeFolders(list string, all []string) error {
	b, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(r.stateDir, list)
	if err := os.WriteFile(path+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// addPersonsFolder allows agents to start others in it from now on.
func (r *Runtime) addPersonsFolder(real string) error {
	r.foldersMu.Lock()
	defer r.foldersMu.Unlock()
	all := r.readFolders(personsFolders)
	if slices.Contains(all, real) {
		return nil
	}
	return r.writeFolders(personsFolders, append(all, real))
}
