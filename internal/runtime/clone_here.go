package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// A clone in this installation for one agent alone: for one that comes back from another computer,
// and for one whose lead is on one and has no folder here to share. Nobody has worked in it when it
// is made, so the daemon's own git may run in it.

// ownClone is the name of a folder for it that is not taken. No repository is ever cloned into one
// whose name begins so: else a project "shop-api" would be opened in the clone of "shop" for "api".
func (r *Runtime) ownClone(repo, place string) string {
	first := WorkspaceDir(r.stateDir, "own-"+WithoutUser(repo)+"-"+farWord(place))
	for n, dir := 2, first; ; n++ {
		if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
			return dir
		}
		dir = fmt.Sprintf("%s-%d", first, n)
	}
}

// cloneFor makes the clone in dir, with the account that an agent elsewhere has for the repository,
// on a branch: as it is at the server, or a new one.
func (r *Runtime) cloneFor(dir, repo, branch string, account boundAccount) (folder, error) {
	return r.cloneDeep(dir, repo, branch, account, "--depth=50")
}

// cloneDeep is the same with a depth, "" for all that the server has.
func (r *Runtime) cloneDeep(dir, repo, branch string, account boundAccount, depth string) (folder, error) {
	repo = WithoutUser(repo)
	login, has := r.farLogin(&farRun{Repo: repo, Account: account})
	if err := login.fresh(r.stateDir, repo); err != nil {
		return folder{}, err
	}
	user, password := "", ""
	if has {
		user, password = login.pair()
	}
	address := dotGit(repo)
	r.isMade(cloneKey(dir))
	err := cloneInto(dir, 0o755, func(fresh string) error {
		args := slices.DeleteFunc([]string{"clone", "--progress", depth, "--no-single-branch", "--", address, fresh}, func(arg string) bool { return arg == "" })
		if err := gitWith(address, user, password, fresh, 0, args...).withoutTheirs(r.forOthers(address, "")).at(address, password); err != nil || branch == "" {
			return err
		}
		there := "origin/" + branch
		if gitFrom(address, "", "", "", gitReply, "-C", fresh, "rev-parse", "--verify", "--quiet", "refs/remotes/"+there) != nil {
			return gitFrom(address, "", "", "", gitReply, "-C", fresh, "switch", "-c", branch)
		}
		// What is on it is somebody's work: without it nobody begins on an empty one.
		return gitFrom(address, "", "", "", gitReply, "-C", fresh, "switch", "-c", branch, "--track", there)
	})
	if err != nil {
		return folder{}, cloneRefusal(address, err)
	}
	r.workspaceMu.Lock()
	defer r.workspaceMu.Unlock()
	if _, err = cloneServers(r.stateDir, filepath.Base(dir), nil, GitServer(address)); err == nil && has {
		_, err = prepareClone(r.stateDir, dir, login)
	}
	if err == nil {
		err = r.noteProject(dir, repo, time.Time{}) // no person began work in it
	}
	if err != nil {
		return folder{}, fmt.Errorf("the clone of %s is not ready: %w", repo, err)
	}
	real, err := filepath.EvalSymlinks(dir)
	return folder{at: real, real: real}, err
}

// cloneForHelper is the folder of an agent that starts here for a lead that runs on another
// computer: a clone of the repository of its lead, on a branch of its own. There is none for a lead
// without a repository.
func (r *Runtime) cloneForHelper(lead, name string) (folder, error) {
	r.mu.Lock()
	info, err := r.agentLocked(lead)
	var far *farRun
	if err == nil {
		if d := r.desired[info.AgentID]; d != nil {
			far = d.far
		}
	}
	r.mu.Unlock()
	if far == nil || far.Repo == "" {
		return folder{}, nil
	}
	return r.cloneFor(r.ownClone(far.Repo, name), far.Repo, "agenity/"+farWord(name), far.gitAccount())
}
