package runtime

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/trouble"
)

// Of which repository a clone is, the daemon has to know by itself: an agent can write anything into the
// settings of its clone. What a person opened is noted in the list of projects. Until 0.18.0 nobody noted
// it; there the name of the folder tells it, which was made from the repository, and Agenity's own look at
// all repositories of the built-in Git server tells whether that name fits one alone.

// unclear is a clone of which nobody can say with certainty of which repository it is. Nothing is given to
// it then, and a person who opens a project gets another folder.
type unclear struct{}

func (unclear) Error() string {
	return "Agenity cannot tell which project this folder belongs to, so it gives no login here. " +
		"The person opens the project once more: it gets a folder of its own then. What was not pushed stays in this one."
}

// lookedUp is a clone for which no repository was found.
type lookedUp struct {
	until time.Time
	stood int64 // see giteaStood
	err   error
}

// A page asks for the repository of each agent, each time that it is drawn.
const (
	giteaOneLook = 10 * time.Second
	lookAgain    = time.Minute     // when there was none
	lookSoon     = 3 * time.Second // when the server did not answer
)

func plainAddress(address string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimRight(WithoutUser(address), "/"), ".git"))
}

// SameRepository compares two addresses of repositories, whatever way each of them is written.
func SameRepository(a, b string) bool {
	return plainAddress(a) == plainAddress(b) || repoKey(a) != "" && repoKey(a) == repoKey(b)
}

// sameFolder says whether two repositories make one name for a folder, as shop.net and shop-net do.
func sameFolder(a, b string) bool {
	a, b = plainAddress(a), plainAddress(b)
	return a != b && SanitizeID(a) == SanitizeID(b)
}

// RepositoryDir is the folder for the clone of a repository. That is dir, which was made from its address,
// unless dir is of another repository: then this one has a folder of its own beside it.
func (r *Runtime) RepositoryDir(dir, address string) (string, error) {
	sum := sha256.Sum256([]byte(plainAddress(address)))
	own := fmt.Sprintf("%s-%x", dir, sum[:4])
	if _, err := os.Stat(filepath.Join(own, ".git")); err == nil {
		return own, nil
	}
	its, err := r.notedRepository(dir)
	if err == nil && its == "" {
		if _, no := os.Stat(filepath.Join(dir, ".git")); no == nil {
			its, err = r.builtInRepository(dir)
		}
	}
	switch {
	case errors.As(err, new(unclear)):
		return own, nil
	case err != nil:
		return "", err
	case its == "":
		// Two that nobody has opened yet can be opened at one moment, and the first one alone gets the folder.
		first, _ := r.claimed.LoadOrStore(dir, address)
		its = first.(string)
	}
	if !SameRepository(its, address) {
		return own, nil
	}
	return dir, nil
}

// notedRepository is the repository that a person opened a clone with, "" when nobody noted that.
func (r *Runtime) notedRepository(dir string) (string, error) {
	projects, err := readProjects(r.stateDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime: the list of projects cannot be read: %v\n", err)
		return "", err
	}
	its := projects[filepath.Base(dir)]
	if its == nil || its.Address == "" {
		return "", nil
	}
	// Until 0.36.0 the second one of two with one folder was opened in the clone of the first one, and noted.
	if sameFolder(its.Address, r.GitRemote(dir)) {
		return "", unclear{}
	}
	return its.Address, nil
}

// builtInRepository is the address of the repository at the built-in Git server that a clone is of, "" when
// it is of none there. A server that does not answer yet says nothing about a clone: that is an error, in
// words for a person, and never "none".
func (r *Runtime) builtInRepository(dir string) (string, error) {
	its, err := r.notedRepository(dir)
	if err != nil {
		return "", err
	}
	if its != "" {
		if giteaPath(r.stateDir, its) == "" {
			return "", nil
		}
		return its, nil
	}
	stood := giteaStood.Load()
	if had, is := r.unfound.Load(dir); is && had.(lookedUp).stood == stood && time.Now().Before(had.(lookedUp).until) {
		return "", had.(lookedUp).err
	}
	its, err = r.lookUpRepository(dir)
	if errors.As(err, new(*GitRefusal)) {
		return "", err // it starts, and nobody has asked it
	}
	if its == "" {
		wait := lookAgain
		if err != nil && !errors.As(err, new(unclear)) {
			wait = lookSoon
			fmt.Fprintf(os.Stderr, "runtime: of which repository %s is: %v\n", filepath.Base(dir), err)
			err = &GitRefusal{Words: cmp.Or(BuiltInGitSilent(giteaLogin(r.stateDir).address), trouble.Says("The built-in Git server does not answer now.", err))}
		}
		r.unfound.Store(dir, lookedUp{time.Now().Add(wait), stood, err})
		return "", err
	}
	// It is noted now, so nothing that an agent writes or that becomes of the names later changes it.
	return its, changeProjects(r.stateDir, func(all map[string]*project) bool {
		clone := filepath.Base(dir)
		if all[clone] == nil {
			all[clone] = &project{Accounts: []boundAccount{}}
		}
		if all[clone].Address != "" { // meanwhile a person has opened it
			its = all[clone].Address
			return false
		}
		all[clone].Address = its
		return true
	})
}

// lookUpRepository finds the one repository of the built-in Git server that the name of a folder fits.
func (r *Runtime) lookUpRepository(dir string) (string, error) {
	at, clone := giteaLogin(r.stateDir), filepath.Base(dir)
	is := func(name string) bool { return strings.EqualFold(SanitizeID(name), clone) } // on some disks one folder
	low, server := strings.ToLower(clone), strings.ToLower(SanitizeID(at.address))
	if !at.builtIn || !strings.HasPrefix(low, "embedded-") && !strings.HasPrefix(low, server) {
		return "", nil
	}
	if BuiltInGitStarts(at.address) {
		return "", &GitRefusal{Words: BuiltInGitSilent(at.address)}
	}
	ctx, cancel := context.WithTimeout(context.Background(), giteaOneLook)
	defer cancel()
	repos, err := giteaAdmin{ctx, r.stateDir}.repositories()
	if err != nil {
		return "", err
	}
	fits := slices.DeleteFunc(repos, func(repo giteaRepository) bool {
		// One that Agenity made itself is called by the name alone, so it is one of its own account.
		owner, name, _ := strings.Cut(repo.FullName, "/")
		ours := (owner == giteaOwner || owner == giteaAdminUser) && is("embedded-"+name)
		whole := at.address + "/" + repo.FullName
		return !ours && !is(whole) && !is(whole+".git")
	})
	if len(fits) == 0 {
		return "", nil
	}
	its := at.address + "/" + fits[0].FullName
	if says := r.GitRemote(dir); len(fits) > 1 || giteaPath(r.stateDir, says) != "" && !SameRepository(says, its) {
		return "", unclear{}
	}
	return its, nil
}

// itsRepository says whether an agent in a folder may name the repository at this address as its
// own. What stands in the settings of a repository an agent can write. At the built-in Git server the
// daemon has a login for each project, so there it goes by what the clone is of. In a folder that Agenity
// did not clone nobody knows who wrote the address, so no agent there has a project at that server, and
// none gets a login for it (GitLoginFor). The error says that nobody can tell it now: then nothing is
// given, and nobody says that it has none.
func (r *Runtime) itsRepository(folder, address string) (bool, error) {
	if l := giteaLogin(r.stateDir); !l.builtIn || GitServer(address) != GitServer(l.address) {
		return r.itsShort(folder, address)
	}
	dir, is := r.cloneOf(folder)
	if !is || giteaPath(r.stateDir, address) == "" {
		return false, nil
	}
	its, err := r.builtInRepository(dir)
	if errors.As(err, new(unclear)) { // nobody will ever know it
		return false, nil
	}
	return err == nil && its != "" && SameRepository(its, address), err
}
