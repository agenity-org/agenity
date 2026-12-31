package runtime

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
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
	giteaOwner     = "agenity" // of the projects: people read it in their addresses
	giteaFirstPort = 23480     // below those that the system gives to outgoing calls
	giteaPorts     = 100
	giteaStarts    = 2 * time.Minute // on half a processor, with a new version of its tables
	giteaEnds      = 10 * time.Second

	giteaFirstPause = 5 * time.Second
)

// giteaRun is the program while Agenity runs it, and giteaPause how long the next start by
// itself waits. giteaMu protects both.
var (
	giteaRun   *giteaChild
	giteaPause = giteaFirstPause
)

type giteaChild struct {
	stateDir string
	cmd      *exec.Cmd
	ended    chan struct{} // closed when it has ended
	quit     chan struct{} // closed when it shall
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

[security]
INSTALL_LOCK = true

[service]
DISABLE_REGISTRATION = true
REQUIRE_SIGNIN_VIEW = true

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

var giteaPort = regexp.MustCompile(`(?m)^HTTP_PORT\s*=\s*(\d+)\s*$`)

// giteaAddress is where the program answers. The settings are written once: Gitea keeps its
// own secrets there too, and the address stands in every clone.
func giteaAddress(dir string) (string, error) {
	file := filepath.Join(dir, "app.ini")
	b, err := os.ReadFile(file)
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
		b = fmt.Appendf(nil, giteaSettings, dir, port)
		if err := os.WriteFile(file+".tmp", b, 0o600); err != nil {
			return "", err
		}
		err = os.Rename(file+".tmp", file)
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
	if err := os.MkdirAll(filepath.Join(dir, "home"), 0o700); err != nil {
		return nil, err
	}
	base, err := giteaAddress(dir)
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
	if !info.answers() {
		if err := startGitea(stateDir, program, dir, info); err != nil {
			return nil, err
		}
	}
	return info, nil
}

var giteaToken = regexp.MustCompile(`^[0-9a-f]{40}$`)

// firstGiteaAccount makes the tables and the account that owns the projects. What Agenity and
// its agents show is a token of that account: nobody ever sees its password. A start that broke
// off in between is repeated.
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
	return info, saveGiteaCredsToState(stateDir, info)
}

// answers says whether the server is there and knows the account: another program can have
// taken the port.
func (g *EmbeddedGiteaInfo) answers() bool {
	req, err := http.NewRequest(http.MethodGet, g.CloneURLBase+"/api/v1/user", nil)
	if err != nil {
		return false
	}
	req.SetBasicAuth(g.AdminUser, g.AdminPass)
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// startGitea starts the server and waits until it answers. When it ends by itself, it is
// started again.
func startGitea(stateDir, program, dir string, info *EmbeddedGiteaInfo) error {
	stopGitea() // one that runs and does not answer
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
	run := &giteaChild{stateDir: stateDir, cmd: cmd, ended: make(chan struct{}), quit: make(chan struct{})}
	giteaRun = run
	go run.watch()
	over := time.After(giteaStarts)
	for {
		select {
		case <-run.ended:
			b, _ := os.ReadFile(said.Name())
			return fmt.Errorf("it does not start: %s", cmp.Or(lastLine(string(b)), "it says nothing"))
		case <-over:
			return errors.New("it starts and does not answer")
		case <-time.After(500 * time.Millisecond):
			if info.answers() {
				giteaPause = giteaFirstPause
				return nil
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
	giteaMu.Lock()
	defer giteaMu.Unlock()
	if giteaRun != c {
		return
	}
	fmt.Fprintln(os.Stderr, "[agenity-git] the built-in Git server has ended and is started again")
	_, err := ensureGiteaProgram(c.stateDir, c.cmd.Path)
	if err = noteGitea(c.stateDir, err); err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-git] %v\n", err) // the watch of that start tries again
	}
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

// endBuiltInGit ends the program with the daemon.
func (r *Runtime) endBuiltInGit() {
	giteaMu.Lock()
	defer giteaMu.Unlock()
	if giteaRun != nil && giteaRun.stateDir == r.stateDir {
		stopGitea()
	}
}

// StartBuiltInGit starts the built-in Git server in the background when somebody has used it before,
// and else only where it is wanted: its first start takes a while, and an agent asks for it at once.
func (r *Runtime) StartBuiltInGit(wanted bool) {
	login := giteaLogin(r.stateDir)
	if !r.ReachesEmbeddedGitea() || !wanted && login.password == "" {
		return
	}
	if login.address != "" {
		giteaAt.Store(GitServer(login.address))
	}
	giteaComes.Store(true) // who begins to ask after this knows it
	go func() {
		for pause := giteaFirstPause; ; pause = min(2*pause, 5*time.Minute) {
			_, err := EnsureEmbeddedGitea(r.stateDir, "")
			if err == nil {
				return
			}
			fmt.Fprintf(os.Stderr, "[agenity-git] %v\n", err)
			if giteaProgram() != "" {
				return // its watch tries again
			}
			time.Sleep(pause) // a computer that has just started can be without internet
		}
	}()
}
