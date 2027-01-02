package runtime

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/agenity-org/agenity/internal/apart"
	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/trouble"
	"github.com/agenity-org/agenity/internal/wayout"
)

// gitStall is how long git may work without any sign of progress. A big repository
// that grows is never cut off, a server that says nothing is.
var gitStall = 2 * time.Minute

// gitReply is how long a git server may take to say whether it has a repository.
const gitReply = 30 * time.Second

var errGitStalled = errors.New("no progress")

// errNotShown is a server of Agenity's own that has not shown that it is that one, so git was not started.
var errNotShown = errors.New("no login was sent")

// gitRun is one run of git that talks to a server.
type gitRun struct {
	args  []string
	env   []string
	grows string // the folder that git fills
	limit time.Duration
	ctx   context.Context // nil for one without an end
	out   io.Writer       // for what git writes to its standard output, nil when that goes with the rest
	shows string          // the server that gets a login

	address string // the repository, when git talks with a server
}

// lastWords keeps the end of what a program says, and how much it was.
type lastWords struct {
	mu   sync.Mutex
	text []byte
	all  int64
}

func (w *lastWords) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.all += int64(len(b))
	w.text = append(w.text, b...)
	if most := 8 << 10; len(w.text) > 2*most {
		w.text = append([]byte(nil), w.text[len(w.text)-most:]...)
	}
	return len(b), nil
}

func (w *lastWords) count() int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.all
}

// plain is the text without the many states of git's counters.
func (w *lastWords) plain() string {
	var lines []string
	for line := range strings.Lines(string(w.text)) {
		line = strings.TrimRight(line, "\r\n")
		if line = strings.TrimSpace(line[strings.LastIndex(line, "\r")+1:]); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// run returns what git said. Nobody is asked for a password, and git goes with
// everything that it started when it is cut off.
func (g gitRun) run() (string, error) {
	if apart.Only() { // who ran beside Agenity could write into the home of this computer
		g = g.withoutTheirs(true)
	}
	if g.ctx == nil {
		g.ctx = context.Background()
	}
	ctx, cancel := context.WithCancelCause(g.ctx)
	defer cancel(nil)
	if g.limit > 0 {
		t := time.AfterFunc(g.limit, func() { cancel(errGitStalled) })
		defer t.Stop()
	}
	if g.shows != "" {
		if err := discovery.Shows(ctx, g.shows); err != nil {
			return err.Error(), fmt.Errorf("%w: %w", errNotShown, err)
		}
	}
	out, ends, err := wayout.Beside("git", strings.TrimPrefix(GitServer(g.address), "https://"))
	defer ends()
	if err != nil {
		return err.Error(), err
	}
	cmd := exec.CommandContext(ctx, "git", g.args...)
	cmd.Env = append(append(append(os.Environ(), g.env...), out...), "GIT_ASKPASS=", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	said := &lastWords{}
	cmd.Stdout, cmd.Stderr = said, said
	if g.out != nil {
		cmd.Stdout = g.out
	}
	done := make(chan struct{})
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		tick := time.NewTicker(max(gitStall/8, time.Millisecond))
		defer tick.Stop()
		var words, size int64
		last := time.Now()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
			}
			w, s := said.count(), size
			if w == words && g.grows != "" {
				s = sizeOf(g.grows)
			}
			if w != words || s != size {
				words, size, last = w, s, time.Now()
			} else if time.Since(last) >= gitStall {
				cancel(errGitStalled)
				return
			}
		}
	}()
	err = cmd.Run()
	close(done)
	<-watched
	if err != nil && context.Cause(ctx) != nil {
		err = context.Cause(ctx)
	}
	return said.plain(), err
}

// withoutTheirs lets git speak to a server over http and https alone, and without what the person whose computer this is has set
// up for it at home: other addresses, logins, the keys of ssh. What is set for all, in the environment and for the whole computer, counts.
func (g gitRun) withoutTheirs(others bool) gitRun {
	if others {
		g.env = append(slices.Clone(g.env), "GIT_ALLOW_PROTOCOL=http:https", "GIT_CONFIG_GLOBAL="+os.DevNull, "HOME="+os.DevNull)
	}
	return g
}

// forOthers says whether git works in a repository for others than the person whose computer this is: for who asks, or because
// that person has never had work begun there.
func (r *Runtime) forOthers(address, person string) bool {
	return r.rights.Load() != nil && (person != "" || !slices.Contains(begunBy(r.stateDir, repoKey(address)), ""))
}

// sizeOf is the size of all files in a folder that changes meanwhile.
func sizeOf(dir string) (size int64) {
	_ = filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			if info, err := e.Info(); err == nil {
				size += info.Size() + 1
			}
		}
		return nil
	})
	return size
}

// GitRefusal says in plain words why a repository cannot be had. What git itself
// said stands in the log.
type GitRefusal struct {
	Words   string
	Private bool            // there may be one, for somebody with an account
	At      GitProviderKind // of the server that gives no login, "" where another one is meant
}

func (e *GitRefusal) Error() string { return e.Words }

// gitRefusal finds the words. With an account the server knew who asked.
func gitRefusal(address, said string, err error, account bool) *GitRefusal {
	server := strings.TrimPrefix(strings.TrimPrefix(GitServer(address), "https://"), "http://")
	server = cmp.Or(server, "The git server")
	silent := BuiltInGitSilent(address)
	if silent != "" {
		server = "The built-in Git server"
	}
	has := func(any ...string) bool {
		for _, s := range any {
			if strings.Contains(said, s) {
				return true
			}
		}
		return false
	}
	private := has("could not read Username", "could not read Password", "Authentication failed", "not found", "returned error: 40")
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return &GitRefusal{Words: "Git is not installed on this computer. Install it and try again."}
	case errors.Is(err, fs.ErrPermission), has("Permission denied", "ead-only file system"):
		return &GitRefusal{Words: "Agenity may not write into its own folder for repositories. Whoever runs it finds in its log which one."}
	case has("cannot take its place"):
		return &GitRefusal{Words: "Where this repository belongs there are other files already, so it was not copied. Whoever runs this Agenity finds in its log in which folder."}
	case has("No space left on device", "no space left on device", "quota exceeded"):
		return &GitRefusal{Words: trouble.Full}
	case errors.Is(err, errNotShown), has("Could not resolve host", "Failed to connect", "Couldn't connect", "Connection refused", "Connection timed out", "No route to host", "Network is unreachable",
		"from proxy after CONNECT", "CONNECT tunnel failed"):
		return &GitRefusal{Words: cmp.Or(silent, server+" does not answer. Check the address and the connection, and try again.")}
	case has("certificate"):
		return &GitRefusal{Words: server + " has a certificate that this computer does not trust, so nothing was copied."}
	case errors.Is(err, errGitStalled):
		return &GitRefusal{Words: server + " stopped answering, so the copy was ended. Try again."}
	case private && !account:
		return &GitRefusal{Private: true, Words: "This repository is private, or there is none at this address. For a private one, choose the service where it lies, under “Where's the code?”, and connect your account."}
	case has("Authentication failed", "could not read Username", "returned error: 401"):
		return &GitRefusal{Private: true, Words: server + " does not accept the token of your account any more. Go back to “Where's the code?” and connect the account again."}
	case private && silent != "":
		return &GitRefusal{Words: "This repository is not at the built-in Git server any more."}
	case private:
		return &GitRefusal{Private: true, Words: "Your account does not see this repository, or it is gone. Check on " + server + " whether the token of the account may read it."}
	case has("is this a git repository", "not valid: ", "' does not exist"):
		return &GitRefusal{Words: "There is no repository at this address. Open the repository in the browser and copy its address from there."}
	case has("early EOF", "RPC failed", "disconnect", "unable to access 'http"):
		return &GitRefusal{Words: "The connection to " + server + " broke off. Try again."}
	}
	return &GitRefusal{Words: "The repository could not be copied. " + trouble.InTheLog}
}

// gitFrom runs git for a repository. The password goes to git in its environment,
// and git asks for it only for the server of the address; the logins that the
// machine itself has are not used, because the agents would not have them.
func gitFrom(address, user, password, grows string, limit time.Duration, args ...string) error {
	return gitWith(address, user, password, grows, limit, args...).at(address, password)
}

func gitWith(address, user, password, grows string, limit time.Duration, args ...string) gitRun {
	g := gitRun{address: address, args: append([]string{"-c", "credential.helper="}, args...), grows: grows, limit: limit}
	if password != "" {
		l := gitLogin{address: address, user: user, password: password, variable: "AGENITY_GIT_CLONE"}
		// The empty helper drops those that the machine has for this server alone.
		setting := "credential." + GitServer(address) + ".helper="
		g.args = append([]string{"-c", setting, "-c", setting + l.helper()}, args...)
		g.env, g.shows = []string{l.env()}, address
	}
	return g
}

// at runs it and has plain words for what went wrong. What git said goes to the log.
func (g gitRun) at(address, password string) error {
	_, err := g.answer(address, password)
	return err
}

// answer is at with what git said when it went well.
func (g gitRun) answer(address, password string) (string, error) {
	said, err := g.run()
	if err == nil {
		return said, nil
	}
	if password != "" {
		said = strings.ReplaceAll(said, password, "…")
	}
	refusal := gitRefusal(address, said, err, password != "")
	fmt.Fprintf(os.Stderr, "runtime: git %s %s: %v\n%s\n", g.does(), WithoutUser(address), err, said)
	return "", refusal
}

// does is the command of git, without the settings before it.
func (g gitRun) does() string {
	for i := 0; i < len(g.args); i++ {
		if a := g.args[i]; a == "-c" || a == "-C" {
			i++
		} else {
			return a
		}
	}
	return ""
}

// cloneRefusal has plain words for a clone that did not take its place, too.
func cloneRefusal(address string, err error) error {
	var refusal *GitRefusal
	if errors.As(err, &refusal) {
		return refusal
	}
	fmt.Fprintf(os.Stderr, "runtime: the clone of %s: %v\n", WithoutUser(address), err)
	return gitRefusal(address, err.Error(), err, false)
}

// RepositoryAccess says with which connected account a person can have a repository whose address they
// gave. It is none when everybody may read the repository and no account of its server does. The
// account goes into the clone, and so to the agents there. So this is never the login of the built-in
// Git server; what the daemon itself does there goes with withAccount.
func (r *Runtime) RepositoryAccess(address, person string) (*GitProvider, error) {
	accounts, err := r.Accounts(address, person)
	if err != nil {
		return nil, err
	}
	return r.whoMay(accounts, address, func(user, password string) error {
		return gitWith(address, user, password, "", gitReply, "ls-remote", "--", address, "HEAD").withoutTheirs(r.forOthers(address, person)).at(address, password)
	})
}

// whoMay does something at the Git server of a repository with one account after the other, until one
// may do it, and returns that one. The last try is without any. An account goes only to its own server.
func (r *Runtime) whoMay(accounts []*GitProvider, address string, do func(user, password string) error) (*GitProvider, error) {
	var refused error
	for _, p := range accounts {
		if !p.Connected() || GitServer(p.RepoURL) != GitServer(address) || p.Short != nil && len(accounts) > 1 && !p.Short.Reaches(address) {
			continue
		}
		if err := p.at(r.stateDir, address); err != nil {
			refused = cmp.Or(refused, err)
			continue // another account may do
		}
		err := do(p.User, p.Token)
		var refusal *GitRefusal
		if err == nil {
			return p, nil
		} else if !errors.As(err, &refusal) || !refusal.Private {
			return nil, err // no account helps
		}
		refused = cmp.Or(refused, err)
	}
	err := do("", "")
	if err != nil && refused != nil {
		err = refused
	}
	return nil, err
}
