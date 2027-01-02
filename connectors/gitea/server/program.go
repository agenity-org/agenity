package server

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
	"github.com/agenity-org/agenity/internal/gitserver"
)

// The built-in Git server where Agenity starts no containers, such as in a Pod: the program
// gitea of the image or of the machine, on an address that only this machine reaches. What it
// keeps lies in the state folder. In containers it is the image of container.go.

// Program is the program, "" where there is none or where a container does it.
func Program() string {
	if besideAgents() {
		return ""
	}
	p, err := exec.LookPath("gitea")
	if err != nil {
		return ""
	}
	return p
}

// Dir is the folder of the built-in Git server. The program and the container lay out
// theirs in different ways, so each has its own.
func (s *Server) Dir() string {
	if Program() != "" {
		return filepath.Join(s.in.State, "built-in-git")
	}
	return filepath.Join(s.in.State, "embedded-gitea")
}

const (
	Owner = "agenity" // of the projects: people read it in their addresses
	ports = 100
	ends  = 10 * time.Second

	FirstPause = 5 * time.Second
)

// FirstPort is below those that the system gives to outgoing calls. Only tests change it.
var FirstPort = 23480

// Starts is how long somebody waits for an answer of the server. One that takes longer to start is
// left to it: on half a processor, with new tables after an update, nobody knows how long that is, and
// one that is ended there begins again. Only after Hangs is it a server that does not start.
var (
	Starts = 2 * time.Minute
	Hangs  = time.Hour
)

// lostPort is what Gitea says when another program has its port. It does not end then: it stays, and
// never listens.
var lostPort = regexp.MustCompile(`\[E\] Failed to start server: `)

type child struct {
	of       *Server
	cmd      *exec.Cmd
	began    time.Time
	answered bool          // since then; mu protects it
	ended    chan struct{} // closed when it has ended
	quit     chan struct{} // closed when it shall
}

// starts says whether it is still on its way to its first answer.
func (c *child) starts() bool {
	if c == nil || c.answered || time.Since(c.began) > Hangs {
		return false
	}
	select {
	case <-c.ended:
		return false
	default:
		return true
	}
}

const Settings = `RUN_MODE = prod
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
	NoFreeForks = "ALLOW_FORK_WITHOUT_MAXIMUM_LIMIT = false"
	// Without it a page that is open stays so, also when the server starts anew (endPages).
	NoKeptPages = "PROVIDER = memory"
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

var portLine = regexp.MustCompile(`(?m)^HTTP_PORT\s*=\s*(\d+)\s*$`)

// Address is where the program answers. The settings are written once, and later only what an
// earlier version did not know: Gitea keeps its own secrets there too, and the address stands in
// every clone.
func Address(dir string) (string, error) {
	file := filepath.Join(dir, "app.ini")
	was, err := os.ReadFile(file)
	b := withSetting(withSetting(was, "repository", NoFreeForks), "session", NoKeptPages)
	if errors.Is(err, fs.ErrNotExist) {
		port := 0
		for p := FirstPort; p < FirstPort+ports && port == 0; p++ {
			if ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); err == nil {
				ln.Close()
				port = p
			}
		}
		if port == 0 {
			return "", errors.New("no port is free for it")
		}
		b, err = fmt.Appendf(nil, Settings, dir, port), nil
	}
	if err == nil && !bytes.Equal(b, was) {
		if err = os.WriteFile(file+".tmp", b, 0o600); err == nil {
			err = os.Rename(file+".tmp", file)
		}
	}
	if err != nil {
		return "", err
	}
	port := portLine.FindSubmatch(b)
	if port == nil {
		return "", fmt.Errorf("%s names no port", file)
	}
	return "http://127.0.0.1:" + string(port[1]), nil
}

// Command calls the program with its own home and nothing of the environment of Agenity,
// where keys can stand.
func Command(program, dir string, args ...string) *exec.Cmd {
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

// ensureProgram is ensure with the program. mu is held.
func (s *Server) ensureProgram(program string) (*Login, error) {
	dir := s.Dir()
	anew, home := apart.Anew() && !s.run.runs(), filepath.Join(dir, "home")
	if anew {
		home = dir // FolderAnew makes the one in it
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, err
	}
	if anew {
		if err := s.FolderAnew(dir); err != nil {
			return nil, err
		}
	}
	base, err := Address(dir)
	if err == nil && anew {
		err = s.isAt(base)
	}
	if err != nil {
		return nil, err
	}
	info, err := s.Load()
	if errors.Is(err, fs.ErrNotExist) {
		info, err = s.firstAccount(program, dir, base)
	}
	if err != nil {
		return nil, err
	}
	if anew {
		if err := hooksAnew(program, dir); err != nil {
			return nil, err
		}
	}
	if !info.Answers() {
		if !s.run.starts() {
			if err := s.start(program, dir); err != nil {
				return nil, err
			}
		}
		if err := s.run.wait(dir, info); err != nil {
			return nil, err
		}
	}
	if s.run != nil {
		s.run.answered, s.pause = true, FirstPause
	}
	return info, nil
}

var tokenForm = regexp.MustCompile(`^[0-9a-f]{40}$`)

// firstAccount makes the tables and the account that owns the projects and administers the
// server. What Agenity shows is a token of that account: nobody ever sees its password. A start
// that broke off in between is repeated.
func (s *Server) firstAccount(program, dir, base string) (*Login, error) {
	call := func(args ...string) (string, error) {
		out, err := Command(program, dir, args...).CombinedOutput()
		_, said := splitPassword(string(out))
		if err != nil {
			return said, fmt.Errorf("gitea %s: %w (%s)", strings.Join(args[:min(3, len(args))], " "), err, lastLine(said))
		}
		return said, nil
	}
	if _, err := call("migrate"); err != nil {
		return nil, err
	}
	if said, err := call("admin", "user", "create", "--username", Owner, "--email", Owner+"@agenity.local",
		"--random-password", "--random-password-length", "32", "--admin", "--must-change-password=false"); err != nil && !strings.Contains(said, "already exists") {
		return nil, err
	}
	said, err := call("admin", "user", "generate-access-token", "--username", Owner,
		"--token-name", fmt.Sprintf("agenity-%d", time.Now().UnixNano()), "--scopes", "all", "--raw")
	if err != nil {
		return nil, err
	}
	token := lastLine(said)
	if !tokenForm.MatchString(token) {
		return nil, errors.New("gitea gave no token for its account")
	}
	info := &Login{CloneURLBase: base, AdminUser: Owner, AdminPass: token}
	s.isOwn(base)
	return info, s.Save(info)
}

// Answers says whether the server is there and knows the account: another program can have
// taken the port.
func (g *Login) Answers() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return g.Ask(ctx, http.MethodGet, "/user", nil, nil) == nil
}

// start starts the server. When it ends by itself, it is started again.
func (s *Server) start(program, dir string) error {
	s.stop() // one that runs and does not answer any more
	s.in.Begins()
	said, err := os.OpenFile(filepath.Join(dir, "gitea.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer said.Close()
	cmd := Command(program, dir, "web")
	cmd.Stdout, cmd.Stderr = said, said
	if err := cmd.Start(); err != nil {
		return err
	}
	s.run = &child{of: s, cmd: cmd, began: time.Now(), ended: make(chan struct{}), quit: make(chan struct{})}
	go s.run.watch()
	return nil
}

// wait waits until the program answers.
func (c *child) wait(dir string, info *Login) error {
	over := time.After(Starts)
	said := func() string { b, _ := os.ReadFile(filepath.Join(dir, "gitea.log")); return string(b) }
	for {
		select {
		case <-c.ended:
			return fmt.Errorf("it does not start: %s", why(said()))
		case <-over:
			return gitserver.ErrStarts
		case <-time.After(500 * time.Millisecond):
			if info.Answers() {
				return nil
			}
			if lostPort.MatchString(said()) {
				_ = syscall.Kill(-c.cmd.Process.Pid, syscall.SIGTERM) // and watch starts it again
			}
		}
	}
}

// watch waits until the program ends, and starts it again when nobody wanted that.
func (c *child) watch() {
	s := c.of
	_ = c.cmd.Wait()
	select {
	case <-c.quit:
	default:
		s.in.Begins()
	}
	close(c.ended)
	s.mu.Lock()
	pause := s.pause
	s.pause = min(2*pause, 5*time.Minute)
	s.mu.Unlock()
	select {
	case <-c.quit: // Agenity ends, or somebody needed it meanwhile and starts it
		return
	case <-time.After(pause):
	}
	fmt.Fprintln(os.Stderr, "[agenity-git] the built-in Git server has ended and is started again")
	for run := c; run.again(); {
		s.mu.Lock()
		run = s.run // the watch of this one sees to what follows when it ends
		s.mu.Unlock()
	}
}

// again sees to it that the program runs when nothing else came in between, and says whether somebody
// has to look for its answer once more.
func (c *child) again() bool {
	if c == nil {
		return false
	}
	s := c.of
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run != c {
		return false
	}
	_, err := s.ensureProgram(c.cmd.Path)
	starts := errors.Is(err, gitserver.ErrStarts)
	if err = s.in.Went(err); err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-git] %v\n", err)
	}
	return starts
}

// stop ends the program that Agenity runs. mu is held.
func (s *Server) stop() {
	c := s.run
	if c == nil {
		return
	}
	s.run = nil
	close(c.quit)
	_ = syscall.Kill(-c.cmd.Process.Pid, syscall.SIGTERM)
	select {
	case <-c.ended:
	case <-time.After(ends):
		_ = syscall.Kill(-c.cmd.Process.Pid, syscall.SIGKILL)
		<-c.ended
	}
}

// restart ends the server and starts it again, also one that an Agenity left which was killed.
func (s *Server) restart() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.in.Begins()
	program := Program()
	switch {
	case program == "":
		s.cached = nil // so that it is waited for
		if out, err := engine("restart", "--time", "30", containerName).CombinedOutput(); err != nil {
			return fmt.Errorf("its container does not start again: %w (%s)", err, lastLine(string(out)))
		}
	case s.run != nil:
		s.stop()
	default:
		info, err := s.Load()
		if err != nil {
			return err
		}
		if out, err := Command(program, s.Dir(), "manager", "shutdown").CombinedOutput(); err != nil {
			return fmt.Errorf("gitea manager shutdown: %w (%s)", err, lastLine(string(out)))
		}
		for end := time.Now().Add(ends); info.Answers(); time.Sleep(100 * time.Millisecond) {
			if time.Now().After(end) {
				return errors.New("the built-in Git server does not end")
			}
		}
	}
	_, err := s.ensure()
	return err
}
