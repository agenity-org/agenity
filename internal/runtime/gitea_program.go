package runtime

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/agenity-org/agenity/internal/apart"
)

// The built-in Git server where Agenity starts no containers, such as in a Pod: the program
// gitea of the image or of the machine, on an address that only this machine reaches. What it
// keeps lies in the state folder. In containers it is the image of embedded_gitea.go.

// giteaProgram is the program, "" where there is none or where a container does it.
func giteaProgram() string {
	if besideAgents() {
		return ""
	}
	p, err := exec.LookPath("gitea")
	if err != nil {
		return ""
	}
	return p
}

// giteaDir is the folder of the built-in Git server. The program and the container lay out
// theirs in different ways, so each has its own.
func giteaDir(stateDir string) string {
	if giteaProgram() != "" {
		return filepath.Join(stateDir, "built-in-git")
	}
	return filepath.Join(stateDir, "embedded-gitea")
}

const (
	giteaOwner = "agenity" // of the projects: people read it in their addresses
	giteaPorts = 100
	giteaEnds  = 10 * time.Second

	giteaFirstPause = 5 * time.Second
)

// giteaFirstPort is below those that the system gives to outgoing calls. Only tests change it.
var giteaFirstPort = 23480

// giteaStarts is how long somebody waits for an answer of the server. One that takes longer to start is
// left to it: on half a processor, with new tables after an update, nobody knows how long that is, and
// one that is ended there begins again. Only after giteaHangs is it a server that does not start.
var (
	giteaStarts = 2 * time.Minute
	giteaHangs  = time.Hour
)

// errGiteaStarts is a server that runs and has not answered yet, in words for the person.
var errGiteaStarts = errors.New("The built-in Git server is still starting. After an update this can take some minutes. Try again then.")

// giteaLost is what Gitea says when another program has its port. It does not end then: it stays, and
// never listens.
var giteaLost = regexp.MustCompile(`\[E\] Failed to start server: `)

// giteaRun is the program while Agenity runs it, and giteaPause how long the next start by
// itself waits. giteaMu protects both.
var (
	giteaRun   *giteaChild
	giteaPause = giteaFirstPause
)

type giteaChild struct {
	stateDir string
	cmd      *exec.Cmd
	began    time.Time
	answered bool          // since then; giteaMu protects it
	ended    chan struct{} // closed when it has ended
	quit     chan struct{} // closed when it shall
}

// starts says whether it is still on its way to its first answer.
func (c *giteaChild) starts(stateDir string) bool {
	if c == nil || c.stateDir != stateDir || c.answered || time.Since(c.began) > giteaHangs {
		return false
	}
	select {
	case <-c.ended:
		return false
	default:
		return true
	}
}

const giteaSettings = `RUN_MODE = prod
WORK_PATH = %[1]s

[server]
HTTP_ADDR = 127.0.0.1
HTTP_PORT = %[2]d
ROOT_URL = http://127.0.0.1:%[2]d/
DISABLE_SSH = true
OFFLINE_MODE = true

[database]
DB_TYPE = sqlite3
PATH = %[1]s/gitea.db

[repository]
ROOT = %[1]s/repositories
DEFAULT_BRANCH = main
ALLOW_FORK_WITHOUT_MAXIMUM_LIMIT = false

[security]
INSTALL_LOCK = true

[service]
DISABLE_REGISTRATION = true
REQUIRE_SIGNIN_VIEW = true

[session]
PROVIDER = memory

[openid]
ENABLE_OPENID_SIGNIN = false

[oauth2]
ENABLED = false

[actions]
ENABLED = false

[packages]
ENABLED = false

[indexer]
ISSUE_INDEXER_TYPE = db

[picture]
DISABLE_GRAVATAR = true

[cron.update_checker]
ENABLED = false

[log]
MODE = console
LEVEL = Warn
`

// Two settings that the file of an earlier version lacks.
const (
	// Without it an account that may make no repository can still make forks.
	noFreeForks = "ALLOW_FORK_WITHOUT_MAXIMUM_LIMIT = false"
	// Without it a page that is open stays so, also when the server starts anew (endGiteaPages).
	noKeptPages = "PROVIDER = memory"
)

// withSetting are the settings with this line in this part.
func withSetting(ini []byte, part, line string) []byte {
	at := regexp.MustCompile(`(?m)^\[` + part + `\][ \t]*$`).FindIndex(ini)
	if at == nil {
		return slices.Concat(bytes.TrimRight(ini, "\n"), []byte("\n\n["+part+"]\n"+line+"\n"))
	}
	end := len(ini)
	if next := regexp.MustCompile(`(?m)^\[`).FindIndex(ini[at[1]:]); next != nil {
		end = at[1] + next[0]
	}
	name, _, _ := strings.Cut(line, " ")
	if set := regexp.MustCompile(`(?m)^[ \t]*` + name + `[ \t]*=.*$`); set.Match(ini[at[1]:end]) {
		return slices.Concat(ini[:at[1]], set.ReplaceAllLiteral(ini[at[1]:end], []byte(line)), ini[end:])
	}
	return slices.Concat(ini[:at[1]], []byte("\n"+line), ini[at[1]:])
}

var giteaPort = regexp.MustCompile(`(?m)^HTTP_PORT\s*=\s*(\d+)\s*$`)

// giteaAddress is where the program answers. The settings are written once, and later only what an
// earlier version did not know: Gitea keeps its own secrets there too, and the address stands in
// every clone.
func giteaAddress(dir string) (string, error) {
	file := filepath.Join(dir, "app.ini")
	was, err := os.ReadFile(file)
	b := withSetting(withSetting(was, "repository", noFreeForks), "session", noKeptPages)
	if errors.Is(err, fs.ErrNotExist) {
		port := 0
		for p := giteaFirstPort; p < giteaFirstPort+giteaPorts && port == 0; p++ {
			if ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); err == nil {
				ln.Close()
				port = p
			}
		}
		if port == 0 {
			return "", errors.New("no port is free for it")
		}
		b, err = fmt.Appendf(nil, giteaSettings, dir, port), nil
	}
	if err == nil && !bytes.Equal(b, was) {
		if err = os.WriteFile(file+".tmp", b, 0o600); err == nil {
			err = os.Rename(file+".tmp", file)
		}
	}
	if err != nil {
		return "", err
	}
	port := giteaPort.FindSubmatch(b)
	if port == nil {
		return "", fmt.Errorf("%s names no port", file)
	}
	return "http://127.0.0.1:" + string(port[1]), nil
}

// giteaCommand calls the program with its own home and nothing of the environment of Agenity,
// where keys can stand.
func giteaCommand(program, dir string, args ...string) *exec.Cmd {
	cmd := exec.Command(program, append([]string{"--config", filepath.Join(dir, "app.ini")}, args...)...)
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + filepath.Join(dir, "home"), "GITEA_WORK_DIR=" + dir}
	for _, name := range []string{"PATH", "USER", "LANG", "TZ"} {
		if v := os.Getenv(name); v != "" {
			cmd.Env = append(cmd.Env, name+"="+v)
		}
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // Ctrl-C in the terminal of the daemon is not for it
	return cmd
}

// ensureGiteaProgram is ensureGitea with the program. giteaMu is held.
func ensureGiteaProgram(stateDir, program string) (*EmbeddedGiteaInfo, error) {
	dir := giteaDir(stateDir)
	anew, home := apart.Only() && !giteaRun.runs(stateDir), filepath.Join(dir, "home")
	if anew {
		home = dir // giteaFolderAnew makes the one in it
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, err
	}
	if anew {
		if err := giteaFolderAnew(dir); err != nil {
			return nil, err
		}
	}
	base, err := giteaAddress(dir)
	if err == nil && anew {
		err = giteaIsAt(stateDir, base)
	}
	if err != nil {
		return nil, err
	}
	info, err := loadGiteaCredsFromState(stateDir)
	if errors.Is(err, fs.ErrNotExist) {
		info, err = firstGiteaAccount(stateDir, program, dir, base)
	}
	if err != nil {
		return nil, err
	}
	if anew {
		if err := giteaHooksAnew(program, dir); err != nil {
			return nil, err
		}
	}
	if !info.answers() {
		if !giteaRun.starts(stateDir) {
			if err := startGitea(stateDir, program, dir); err != nil {
				return nil, err
			}
		}
		if err := giteaRun.wait(dir, info); err != nil {
			return nil, err
		}
	}
	if giteaRun != nil && giteaRun.stateDir == stateDir {
		giteaRun.answered, giteaPause = true, giteaFirstPause
	}
	return info, nil
}

var giteaToken = regexp.MustCompile(`^[0-9a-f]{40}$`)

// firstGiteaAccount makes the tables and the account that owns the projects and administers the
// server. What Agenity shows is a token of that account: nobody ever sees its password. A start
// that broke off in between is repeated.
func firstGiteaAccount(stateDir, program, dir, base string) (*EmbeddedGiteaInfo, error) {
	call := func(args ...string) (string, error) {
		out, err := giteaCommand(program, dir, args...).CombinedOutput()
		_, said := splitGiteaPassword(string(out))
		if err != nil {
			return said, fmt.Errorf("gitea %s: %w (%s)", strings.Join(args[:min(3, len(args))], " "), err, lastLine(said))
		}
		return said, nil
	}
	if _, err := call("migrate"); err != nil {
		return nil, err
	}
	if said, err := call("admin", "user", "create", "--username", giteaOwner, "--email", giteaOwner+"@agenity.local",
		"--random-password", "--random-password-length", "32", "--admin", "--must-change-password=false"); err != nil && !strings.Contains(said, "already exists") {
		return nil, err
	}
	said, err := call("admin", "user", "generate-access-token", "--username", giteaOwner,
		"--token-name", fmt.Sprintf("agenity-%d", time.Now().UnixNano()), "--scopes", "all", "--raw")
	if err != nil {
		return nil, err
	}
	token := lastLine(said)
	if !giteaToken.MatchString(token) {
		return nil, errors.New("gitea gave no token for its account")
	}
	info := &EmbeddedGiteaInfo{CloneURLBase: base, AdminUser: giteaOwner, AdminPass: token}
	giteaIsOwn(stateDir, base)
	return info, saveGiteaCredsToState(stateDir, info)
}

// answers says whether the server is there and knows the account: another program can have
// taken the port.
func (g *EmbeddedGiteaInfo) answers() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return g.ask(ctx, http.MethodGet, "/user", nil, nil) == nil
}

// startGitea starts the server. When it ends by itself, it is started again.
func startGitea(stateDir, program, dir string) error {
	stopGitea() // one that runs and does not answer any more
	giteaComes.Store(true)
	said, err := os.OpenFile(filepath.Join(dir, "gitea.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer said.Close()
	cmd := giteaCommand(program, dir, "web")
	cmd.Stdout, cmd.Stderr = said, said
	if err := cmd.Start(); err != nil {
		return err
	}
	giteaRun = &giteaChild{stateDir: stateDir, cmd: cmd, began: time.Now(), ended: make(chan struct{}), quit: make(chan struct{})}
	go giteaRun.watch()
	return nil
}

// wait waits until the program answers.
func (c *giteaChild) wait(dir string, info *EmbeddedGiteaInfo) error {
	over := time.After(giteaStarts)
	said := func() string { b, _ := os.ReadFile(filepath.Join(dir, "gitea.log")); return string(b) }
	for {
		select {
		case <-c.ended:
			return fmt.Errorf("it does not start: %s", giteaSaid(said()))
		case <-over:
			return errGiteaStarts
		case <-time.After(500 * time.Millisecond):
			if info.answers() {
				return nil
			}
			if giteaLost.MatchString(said()) {
				_ = syscall.Kill(-c.cmd.Process.Pid, syscall.SIGTERM) // and watch starts it again
			}
		}
	}
}

// watch waits until the program ends, and starts it again when nobody wanted that.
func (c *giteaChild) watch() {
	_ = c.cmd.Wait()
	select {
	case <-c.quit:
	default:
		giteaComes.Store(true)
	}
	close(c.ended)
	giteaMu.Lock()
	pause := giteaPause
	giteaPause = min(2*pause, 5*time.Minute)
	giteaMu.Unlock()
	select {
	case <-c.quit: // Agenity ends, or somebody needed it meanwhile and starts it
		return
	case <-time.After(pause):
	}
	fmt.Fprintln(os.Stderr, "[agenity-git] the built-in Git server has ended and is started again")
	for run := c; run.again(); {
		giteaMu.Lock()
		run = giteaRun // the watch of this one sees to what follows when it ends
		giteaMu.Unlock()
	}
}

// again sees to it that the program runs when nothing else came in between, and says whether somebody
// has to look for its answer once more.
func (c *giteaChild) again() bool {
	giteaMu.Lock()
	defer giteaMu.Unlock()
	if c == nil || giteaRun != c {
		return false
	}
	_, err := ensureGiteaProgram(c.stateDir, c.cmd.Path)
	starts := errors.Is(err, errGiteaStarts)
	if err = noteGitea(c.stateDir, err); err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-git] %v\n", err)
	}
	return starts
}

// stopGitea ends the program that Agenity runs. giteaMu is held.
func stopGitea() {
	c := giteaRun
	if c == nil {
		return
	}
	giteaRun = nil
	close(c.quit)
	_ = syscall.Kill(-c.cmd.Process.Pid, syscall.SIGTERM)
	select {
	case <-c.ended:
	case <-time.After(giteaEnds):
		_ = syscall.Kill(-c.cmd.Process.Pid, syscall.SIGKILL)
		<-c.ended
	}
}

// restartGitea ends the server and starts it again, also one that an Agenity left which was killed.
func restartGitea(stateDir string) error {
	giteaMu.Lock()
	defer giteaMu.Unlock()
	giteaComes.Store(true)
	program := giteaProgram()
	switch {
	case program == "":
		giteaCached = nil // so that it is waited for
		if out, err := exec.Command("podman", append(podmanArgs()[1:], "restart", "--time", "30", giteaContainerName)...).CombinedOutput(); err != nil {
			return fmt.Errorf("podman restart: %w (%s)", err, lastLine(string(out)))
		}
	case giteaRun != nil && giteaRun.stateDir == stateDir:
		stopGitea()
	default:
		info, err := loadGiteaCredsFromState(stateDir)
		if err != nil {
			return err
		}
		if out, err := giteaCommand(program, giteaDir(stateDir), "manager", "shutdown").CombinedOutput(); err != nil {
			return fmt.Errorf("gitea manager shutdown: %w (%s)", err, lastLine(string(out)))
		}
		for end := time.Now().Add(giteaEnds); info.answers(); time.Sleep(100 * time.Millisecond) {
			if time.Now().After(end) {
				return errors.New("the built-in Git server does not end")
			}
		}
	}
	_, err := ensureGitea(stateDir)
	return err
}

// endBuiltInGit ends the program with the daemon.
func (r *Runtime) endBuiltInGit() {
	r.gitServerMu.Lock()
	end, ended := r.gitServerEnd, r.gitServerEnded
	r.gitServerMu.Unlock()
	if end != nil { // what goes on in the background starts nothing after this
		end()
		<-ended
	}
	giteaMu.Lock()
	defer giteaMu.Unlock()
	if giteaRun != nil && giteaRun.stateDir == r.stateDir {
		stopGitea()
	}
}

// StartBuiltInGit starts the built-in Git server in the background when somebody has used it before,
// and else only where it is wanted: its first start takes a while, and an agent asks for it at once.
// Then it sees to it that each project there has its login and only Agenity that of the administrator.
func (r *Runtime) StartBuiltInGit(wanted bool) {
	login := giteaLogin(r.stateDir)
	if !r.ReachesEmbeddedGitea() || !wanted && !login.builtIn {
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
		giteaAt.Store(GitServer(login.address))
	}
	giteaComes.Store(true) // who begins to ask after this knows it
	go func() {
		defer close(ended)
		settle := settleGitea
		for pause := giteaFirstPause; ctx.Err() == nil; pause = min(2*pause, 5*time.Minute) {
			_, err := EnsureEmbeddedGitea(r.stateDir, "")
			if err == nil {
				if err = settle(ctx, r.stateDir); errors.As(err, new(withoutLogin)) {
					settle = settleGiteaProjects // the administrator has a new login since this start, and only a project lacks one
				}
			}
			if err == nil || ctx.Err() != nil {
				return
			}
			fmt.Fprintf(os.Stderr, "[agenity-git] %v\n", err)
			if errors.Is(err, errGiteaStarts) {
				pause = giteaFirstPause // it is only looked for its answer once more
			}
			select {
			case <-ctx.Done():
			case <-time.After(pause): // a computer that has just started can be without internet
			}
		}
	}()
}
