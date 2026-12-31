package runtime

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/rights"
)

// What a project leaves on this computer is there when its agents are gone: a clone with work that nobody has pushed, the home
// of an agent with its conversations. Whoever gives the same address or the same name would find it. So it is written down which
// projects had something, and it goes on in those, or in one of somebody who owns one of them (docs/adr/0062, 4).

const whoseFiles = "whose-files.json"

// ErrOthersWork says no more than the caller may know: that somebody else works there is not theirs.
var ErrOthersWork = errors.New("This repository or folder cannot be used here. Choose another one, or ask whoever runs this Agenity.")

// hadBy is one start in a project. By is the person, in case the project never came to be.
type hadBy struct {
	Project string `json:"project"`
	By      string `json:"by,omitempty"`
}

// readHadLocked reads whose the files are. The caller holds hadMu.
func (r *Runtime) readHadLocked() map[string][]hadBy {
	if r.had == nil {
		r.had = map[string][]hadBy{}
		b, err := os.ReadFile(filepath.Join(r.stateDir, whoseFiles))
		if err == nil {
			err = json.Unmarshal(b, &r.had)
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintf(os.Stderr, "[rights] whose the files of the projects are cannot be read, so they are the first person's: %v\n", err)
		}
	}
	return r.had
}

func (r *Runtime) writeHadLocked() {
	b, err := json.Marshal(r.had)
	if err == nil {
		file := filepath.Join(r.stateDir, whoseFiles)
		if err = os.WriteFile(file+".tmp", b, 0o600); err == nil {
			err = os.Rename(file+".tmp", file)
		}
	}
	if err != nil { // the next daemon takes them for the first person's
		fmt.Fprintf(os.Stderr, "[rights] whose the files of the projects are cannot be written down: %v\n", err)
	}
}

// isNew notes that something is about to be made for whoever comes first. What nobody has noted is from before.
func (r *Runtime) isNew(key string) {
	r.hadMu.Lock()
	defer r.hadMu.Unlock()
	if _, known := r.readHadLocked()[key]; !known {
		r.had[key] = []hadBy{}
		r.writeHadLocked()
	}
}

// isMade notes that Agenity has just made an empty folder. What one of the same name was before is gone.
func (r *Runtime) isMade(key string) {
	r.hadMu.Lock()
	defer r.hadMu.Unlock()
	if had, known := r.readHadLocked()[key]; !known || len(had) > 0 {
		r.had[key] = []hadBy{}
		r.writeHadLocked()
	}
}

// nowHas notes that an agent of a project starts there.
func (r *Runtime) nowHas(project, person string, keys ...string) {
	r.hadMu.Lock()
	defer r.hadMu.Unlock()
	had, now, changed := r.readHadLocked(), hadBy{project, person}, false
	for _, key := range keys {
		if !slices.Contains(had[key], now) {
			had[key], changed = append(slices.Clone(had[key]), now), true
		}
	}
	if changed {
		r.writeHadLocked()
	}
}

// projectRenamed keeps it with a project that gets another name.
func (r *Runtime) projectRenamed(was, now string) {
	r.hadMu.Lock()
	defer r.hadMu.Unlock()
	changed := false
	for _, all := range r.readHadLocked() {
		for i := range all {
			if all[i].Project == was {
				all[i].Project, changed = now, true
			}
		}
	}
	if changed {
		r.writeHadLocked()
	}
}

// readers are all who read what the agents of a project say and do.
func (r *Runtime) readers(project, orderer string) (people []string) {
	book := r.rights.Load()
	if book == nil || !book.Known(project) {
		return []string{orderer}
	}
	for _, one := range book.People(project) {
		if one.Mail == "" && one.May.Can().Has(rights.ReadHistory) {
			people = append(people, one.Person)
		}
	}
	return people
}

// decides are those who bring something into a project: the person who starts an agent there. An agent takes words of several,
// so what one starts by itself has to be for each of them who reads what it finds.
func (r *Runtime) decides(spec SpawnSpec) []string {
	if spec.startedBy == "" {
		return []string{spec.For}
	}
	return r.readers(spec.Team, spec.For)
}

func each(people []string, may func(person string) bool) bool {
	return len(people) > 0 && !slices.ContainsFunc(people, func(person string) bool { return !may(person) })
}

func isFirst(person string) bool { return person == "" }

// fallsTo says whether something that projects had may go to one that these people bring it into. work are the projects that
// have agents there now, and there says whether something lies there. mu may be held.
func (r *Runtime) fallsTo(key string, work []string, there bool, project string, people ...string) bool {
	book := r.rights.Load()
	if book == nil {
		return true
	}
	r.hadMu.Lock()
	had, noted := r.readHadLocked()[key]
	had = slices.Clone(had)
	r.hadMu.Unlock()
	for _, name := range work {
		had = append(had, hadBy{Project: name})
	}
	if len(had) == 0 {
		return noted || !there || each(people, isFirst)
	}
	return slices.ContainsFunc(had, func(one hadBy) bool {
		return one.Project == project && project != "" || each(people, func(person string) bool {
			return book.In(one.Project, person).Has(rights.ChangeProject) || !book.Known(one.Project) && one.By == person
		})
	})
}

// RightAt is what somebody may do with a repository: the most that they may in a project that works on it. When none does, it
// is there for whoever can begin there again: those who order work in a project that had it, and the first person when nobody
// ever had it or all those projects are gone. known is false then. A run of an automation that reads there works in no project,
// so it opens the repository to nobody. sure is false while nobody can tell where one of the agents works.
func (r *Runtime) RightAt(address string, by Asker) (may rights.Can, known, sure bool) {
	if sure = true; RepoAddress(address) == "" {
		return 0, false, true
	}
	r.mu.Lock()
	all := slices.Collect(maps.Values(r.desired))
	r.mu.Unlock()
	for _, d := range all {
		if d.id == itselfID {
			continue
		}
		at, err := r.whichRepo(d)
		sure = sure && err == nil
		r.mu.Lock()
		if at != "" && d.spec.seat == nil && SameRepository(at, address) {
			known, may = true, may|r.rightThereLocked(d, by)
		}
		r.mu.Unlock()
	}
	if known {
		return may, known, sure
	}
	var had []hadBy
	book := r.rights.Load()
	if book != nil {
		r.hadMu.Lock()
		had = slices.Clone(r.readHadLocked()[repoKey(address)])
		r.hadMu.Unlock()
	}
	for _, one := range had {
		known = known || r.Exists(one.Project)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, one := range had {
		var teams []string // of a project that nobody has written down it is of whoever began there
		if book.Known(one.Project) {
			teams = []string{one.Project}
		}
		if can := r.rightInLocked(teams, one.By, by); can.Has(rights.OrderWork) {
			may |= can
		}
	}
	if !known {
		may |= r.rightInLocked(nil, "", by)
	}
	return may, known, sure
}

// rightThereLocked is what somebody may do in the project of an agent, whatever that one does as a guest in others.
func (r *Runtime) rightThereLocked(d *desired, by Asker) rights.Can {
	is, _ := r.standingLocked(d.spec.Name)
	teams := is.Teams
	if is.Team != "" && is.Team != "default" {
		teams = []string{is.Team}
	}
	return r.rightInLocked(teams, d.spec.order().Person, by)
}

func cloneKey(dir string) string   { return "clone:" + filepath.Base(dir) }
func homeKey(place string) string  { return "home:" + place }
func folderKey(real string) string { return "folder:" + real }

// aServer is the user, if there is one, the name and the port of a server, as the address of a repository begins with them.
var aServer = regexp.MustCompile(`^(?:[^/@\s]*@)?(\[[0-9A-Fa-f:.]+\]|[A-Za-z0-9._-]+)(?::([0-9]*))?$`)

// sshElsewhere are the servers that answer ssh under a second name, and the first one.
var sshElsewhere = map[string]string{"ssh.github.com": "github.com", "altssh.gitlab.com": "gitlab.com", "altssh.bitbucket.org": "bitbucket.org"}

// repoKey is a repository, whatever way its address is written: a server takes many for the same one. It is "" for what is no
// address of a server.
func repoKey(address string) string {
	address = strings.TrimSpace(WithoutUser(address))
	if end := strings.IndexAny(address, "?#"); end >= 0 {
		address = address[:end]
	}
	scheme, rest, found := strings.Cut(address, "://")
	host, its, _ := strings.Cut(rest, "/")
	if !found { // git@server:owner/name, or a server and a path alone
		if host, its, found = strings.Cut(address, ":"); !found || strings.Contains(host, "/") {
			host, its, _ = strings.Cut(address, "/")
			if scheme = "https"; !strings.Contains(host, ".") {
				return ""
			}
		} else {
			scheme = "ssh"
		}
	}
	at := aServer.FindStringSubmatch(host)
	if at == nil {
		return ""
	}
	host = strings.TrimPrefix(strings.TrimRight(strings.ToLower(at[1]), "."), "www.")
	if is, second := sshElsewhere[host]; second {
		host = is
	}
	if host == "" {
		return ""
	}
	if here := net.ParseIP(strings.Trim(host, "[]")); here != nil && (here.IsLoopback() || here.IsUnspecified()) || strings.HasSuffix(host, ".localhost") || oddNumber(host) {
		host = "localhost"
	}
	port := strings.TrimLeft(at[2], "0")
	switch strings.ToLower(scheme) {
	case "http", "https":
		if port != "" && port != "80" && port != "443" {
			host += ":" + port
		}
	case "ssh", "git", "git+ssh", "ssh+git": // their port says nothing about that of the web
	default:
		return ""
	}
	if plain, err := url.PathUnescape(its); err == nil {
		its = plain
	}
	its = strings.ToLower(path.Clean("/" + its))
	for _, end := range []string{".git", ".wiki"} {
		its = strings.TrimSuffix(its, end)
	}
	if its == "/" {
		return ""
	}
	return "repository:" + host + its
}

// oddNumber says whether the name of a server is a number that is not written as usual. 127.1 and 0x7f000001 are this computer,
// and nobody writes another one like that.
func oddNumber(host string) bool {
	last := host[strings.LastIndex(host, ".")+1:]
	return net.ParseIP(strings.Trim(host, "[]")) == nil && last != "" && (strings.Trim(last, "0123456789") == "" || strings.HasPrefix(last, "0x"))
}

// MayWorkIn is asked before a repository is cloned for an agent of a project, or the clone that is there gets an account. In
// one repository all see its tickets, and in one clone what the others have not pushed.
func (r *Runtime) MayWorkIn(project, person, dir, address string) error {
	_, err := r.mayWorkIn(project, []string{person}, dir, address)
	if clone, is := r.cloneOf(dir); err == nil && is {
		if _, err := os.Lstat(clone); errors.Is(err, fs.ErrNotExist) {
			r.isNew(cloneKey(clone))
		}
	}
	return err
}

// mayWorkIn says also what of it is left of projects that are gone, see isLeft.
func (r *Runtime) mayWorkIn(project string, people []string, dir, address string) (left []string, err error) {
	if r.rights.Load() == nil {
		return nil, nil
	}
	clone, isClone := r.cloneOf(dir)
	repo := repoKey(address)
	r.mu.Lock()
	all := make([]*desired, 0, len(r.desired))
	for _, d := range r.desired {
		if d.id != itselfID && d.spec.seat == nil && d.spec.Team != trialTeam {
			all = append(all, d)
		}
	}
	r.mu.Unlock()
	var inClone, inRepo []string
	for _, d := range all {
		at := repoKey(r.repoOf(d))
		r.mu.Lock()
		team, real := d.spec.Team, d.spec.folder.real
		r.mu.Unlock()
		if its, is := r.cloneOf(real); isClone && is && its == clone {
			inClone = append(inClone, team)
		}
		if repo != "" && at == repo {
			inRepo = append(inRepo, team)
		}
	}
	if isClone {
		_, err := os.Lstat(clone)
		if !r.fallsTo(cloneKey(clone), inClone, err == nil, project, people...) {
			if !r.isLeft(cloneKey(clone), inClone, people) {
				return nil, ErrOthersWork
			}
			left = append(left, filepath.Base(clone))
		}
	}
	if repo != "" && !r.fallsTo(repo, inRepo, false, project, people...) {
		if !r.isLeft(repo, inRepo, people) {
			return nil, ErrOthersWork
		}
		left = append(left, RepoAddress(address))
	}
	return left, nil
}

// isLeft says whether the first person can take what is left there: nobody works there, and none of its projects is there any
// more. It lies on their computer, and nobody else could ever use the repository again.
func (r *Runtime) isLeft(key string, work, people []string) bool {
	if !each(people, isFirst) || len(work) > 0 {
		return false
	}
	r.hadMu.Lock()
	had := slices.Clone(r.readHadLocked()[key])
	r.hadMu.Unlock()
	return !slices.ContainsFunc(had, func(one hadBy) bool { return r.Exists(one.Project) })
}

// comesInto is the same for an agent that is just about to start for the first time, and notes it.
func (r *Runtime) comesInto(spec *SpawnSpec) error {
	if spec.desired != nil || spec.itself || spec.seat != nil || spec.Team == trialTeam {
		return nil
	}
	dir, address := spec.folder.real, spec.RepoURL
	if spec.Where == "" && dir != "" {
		address = cmp.Or(normalizeRepoURL(r.GitRemote(dir)), address)
	}
	r.intoMu.Lock() // two that begin there at the same moment
	defer r.intoMu.Unlock()
	left, err := r.mayWorkIn(spec.Team, r.decides(*spec), dir, address)
	if err != nil {
		return err
	}
	if len(left) > 0 {
		r.RecordEvent(Event{Kind: "left_taken", Actor: "runtime", Person: spec.For, Meta: map[string]any{"team": spec.Team},
			Body: fmt.Sprintf("%s works now in what a project left that is gone: %s", spec.Team, strings.Join(left, ", "))})
	}
	var keys []string
	if clone, is := r.cloneOf(dir); is && dir != "" {
		keys = append(keys, cloneKey(clone))
	} else if dir != "" {
		keys = append(keys, folderKey(dir))
	}
	if repo := repoKey(address); repo != "" {
		keys = append(keys, repo)
	}
	r.nowHas(spec.Team, spec.For, keys...)
	return nil
}

// sharesFolder says whether the agents of a project start others in a folder that a person allowed: it is noted as a clone is,
// and what nobody has noted is the first person's.
func (r *Runtime) sharesFolder(real string, by SpawnSpec) bool {
	var work []string
	r.mu.Lock()
	for _, d := range r.desired {
		if d.spec.folder.real == real && d.id != itselfID && d.spec.seat == nil && d.spec.Team != trialTeam {
			work = append(work, d.spec.Team)
		}
	}
	r.mu.Unlock()
	return r.fallsTo(folderKey(real), work, true, by.Team, r.decides(by)...)
}

// MayTrust says whether somebody may let the settings in a folder run programs: the first person in all of them, and somebody
// else in the clone of a project in which they order work. project is that one, when the folder is a clone.
func (r *Runtime) MayTrust(dir, person string) (project string, may bool) {
	book := r.rights.Load()
	if book == nil {
		return "", true
	}
	real, err := r.follow(dir)
	if err != nil {
		return "", person == ""
	}
	if clone, is := r.cloneOf(real); is {
		r.hadMu.Lock()
		defer r.hadMu.Unlock()
		for _, one := range r.readHadLocked()[cloneKey(clone)] {
			if book.In(one.Project, person).Has(rights.OrderWork) {
				return one.Project, true
			}
		}
	}
	return "", person == ""
}

// homeGoesTo says whether the home of an agent that is gone can be that of a new one. mu may be held.
func (r *Runtime) homeGoesTo(place string, spec SpawnSpec) bool {
	if spec.itself || spec.seat != nil || spec.Team == trialTeam {
		return true
	}
	_, err := os.Lstat(filepath.Dir(r.whose(place)))
	return r.fallsTo(homeKey(place), nil, err == nil, spec.Team, r.decides(spec)...)
}
