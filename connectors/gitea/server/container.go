package server

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/gitserver"
	"github.com/agenity-org/agenity/internal/places"
)

const (
	// Version stands only here: scripts/board-real-gitea.sh and scripts/git-server-move.sh read it from this line.
	Version      = "28.5.0"
	Image        = "docker.io/gitea/gitea:" + Version + "@" + digest
	digest       = "sha256:619803f3608fee9d3689e7747343f09ca341230a0c32122740802609b097fa3d" // of the index: amd64, arm64
	firstVersion = "1.21"                                                                    // wrote each folder that names no version

	label         = "agenity-git-server" // of the container: what it was made from
	made          = Image + "+2"         // the image, and a number that changes with the settings below
	containerName = "chepherd-gitea"
	Port          = 3000
	AdminUser     = "chepherd-admin"
)

// Login is the address of the server with the login of its administrator, as they stand in credentials.json.
type Login struct {
	// CloneURLBase is the base URL agents use to clone, without a user or
	// password.
	CloneURLBase string `json:"clone_url_base"`
	AdminUser    string `json:"admin_user"`
	// AdminPass is the password of the administrator or a token of that account, which the
	// server takes in its place. It is Agenity's own: an agent gets the login of its project.
	AdminPass string `json:"admin_pass"`
}

// engine calls the engine that starts the container of the built-in Git server: the one beside whose containers Agenity
// runs in one itself. They share a network.
func engine(args ...string) *exec.Cmd {
	command := []string{""} // it does not start, and says that there is no command
	if engine, is := places.Beside(); is {
		command = engine.Command()
	}
	return exec.Command(command[0], append(command[1:], args...)...)
}

// ensureContainer is ensure with a container. mu is held.
func (s *Server) ensureContainer() (*Login, error) {
	lost := func() bool { return lostPort.MatchString(containerLog()) }
	if running() && madeFrom() == made {
		if s.cached != nil && !lost() {
			return s.cached, nil
		}
	} else if err := s.startContainer(); err != nil {
		return nil, err
	}

	// Resolve container IP (in-pod bridge network) so agent containers
	// on the same bridge can dial it via http://<ip>:3000. Then wait until
	// /api/v1/version returns 200: a new version changes its tables first.
	fell := func() bool { return endedItself() || lost() }
	base := ""
	at, err := containerIP(20 * time.Second)
	if err == nil {
		base = fmt.Sprintf("http://%s:%d", at, Port)
		s.isOwn(base)
		err = waitFor(base, Starts, fell)
	}
	if err != nil {
		if fell() {
			err = errors.New(why(containerLog()))
			removeContainer() // else it starts again and again
		}
		if errors.Is(err, gitserver.ErrStarts) {
			return nil, err
		}
		return nil, fmt.Errorf("Gitea %s does not start: %w", Version, err)
	}

	// Create admin user. The Gitea image's $USER inside is `git` but
	//    `exec` defaults to root and the gitea binary handles
	//    privilege drop itself when called by root with the right
	//    --config flag. We pass --config explicitly so install-mode
	//    settings are picked up.
	//
	// Gitea makes the password up and prints it, so that it stands on no
	// command line. The output therefore goes into no error or log line.
	//
	// When the account is there from a prior boot, its password
	// is the one in credentials.json. The one Gitea just printed is not used.
	//
	// Gitea writes the runtime config at /data/gitea/conf/app.ini (not
	// /etc/gitea/app.ini as one might guess). Pass --config explicitly
	// so `admin user create` finds the right DB config.
	out, err := engine(
		"exec", "--user", "git", containerName,
		"gitea", "--config", "/data/gitea/conf/app.ini", "admin", "user", "create",
		"--username", AdminUser,
		"--random-password", "--random-password-length", "24",
		"--email", AdminUser+"@chepherd.local",
		"--admin",
		"--must-change-password=false").CombinedOutput()
	pass, rest := splitPassword(string(out))
	if err != nil {
		existing, lerr := s.Load()
		if !strings.Contains(rest, "already exists") || lerr != nil || existing.AdminPass == "" {
			return nil, fmt.Errorf("gitea admin user create: %w (%s)", err, rest)
		}
		pass = existing.AdminPass
	} else if pass == "" {
		return nil, fmt.Errorf("gitea admin user create: no password in its output")
	}

	info := &Login{
		CloneURLBase: base,
		AdminUser:    AdminUser,
		AdminPass:    pass,
	}
	if err := s.Save(info); err != nil {
		return nil, fmt.Errorf("save gitea creds: %w", err)
	}
	if err := os.WriteFile(filepath.Join(s.Dir(), "version"), []byte(Version+"\n"), 0o600); err != nil {
		return nil, err
	}
	s.cached = info
	return info, nil
}

// startContainer starts the container of Version. What runs or lies under its name goes
// first, and an earlier version does not come back: the new one changes the tables of the folder.
func (s *Server) startContainer() error {
	s.cached = nil
	s.in.Begins()
	if containerExists() {
		if said := removeContainer(); containerExists() {
			return fmt.Errorf("the container of the earlier one cannot be removed: %s", said)
		}
	}

	dataDir := filepath.Join(s.Dir(), "data")
	configDir := filepath.Join(s.Dir(), "config")
	for _, d := range []string{dataDir, configDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", d, err)
		}
	}

	// An image that is there needs no internet; a pull would ask for it each time.
	if engine("image", "exists", Image).Run() != nil {
		if out, err := engine("pull", Image).CombinedOutput(); err != nil {
			return fmt.Errorf("Gitea %s cannot be loaded, and nothing was changed: %s", Version, cmp.Or(lastLine(string(out)), err.Error()))
		}
	}
	if err := s.keepAsItWas(); err != nil {
		return err
	}

	// Run.
	runArgs := append([]string{"run", "-d"}, s.in.Network()...)
	runArgs = append(runArgs,
		"--name", containerName,
		"--label", label+"="+made,
		"--restart", "unless-stopped",
		// #682 — gitea runs as a SIBLING container spawned via the host
		// engine, so the bind-mount SOURCE must be the host path,
		// not chepherd's in-container path. Without Outside the host
		// one statfs'd /home/chepherd/.local/state/... (which doesn't
		// exist on the host) and the run failed with exit 125. The dirs
		// were just MkdirAll'd at the in-container path, which the state
		// bind-mount mirrors onto the host, so the translated source
		// exists. No-op on host-direct (env vars unset → path unchanged).
		"-v", s.in.Outside(dataDir)+":/data:rw",
		"-v", s.in.Outside(configDir)+":/etc/gitea:rw",
		// Default install-mode env per the Gitea image.
		"-e", "USER_UID=1000",
		"-e", "USER_GID=1000",
		"-e", "GITEA__server__DISABLE_SSH=true",
		"-e", "GITEA__security__INSTALL_LOCK=true",
		"-e", "GITEA__service__DISABLE_REGISTRATION=true",
		"-e", "GITEA__service__REGISTER_EMAIL_CONFIRM=false",
		"-e", "GITEA__database__DB_TYPE=sqlite3",
		// Else an account that may make no repository can still make forks.
		"-e", "GITEA__repository__ALLOW_FORK_WITHOUT_MAXIMUM_LIMIT=false",
		// Who is signed in at its pages has to do it again after a start: an account can have
		// another password by then.
		"-e", "GITEA__session__PROVIDER=memory",
		Image)
	if out, err := engine(runArgs...).CombinedOutput(); err != nil {
		return fmt.Errorf("the container of %s: %w (%s)", Image, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// removeContainer ends the container, with time to write what is open, and returns what was
// said to that.
func removeContainer() string {
	_ = engine("stop", "--time", "60", containerName).Run()
	out, _ := engine("rm", "-f", containerName).CombinedOutput()
	return lastLine(string(out))
}

var versionNumber = regexp.MustCompile(`^\d+(\.\d+)+$`)

// writtenBy is the version that has written the folder of the container.
func (s *Server) writtenBy() string {
	b, _ := os.ReadFile(filepath.Join(s.Dir(), "version"))
	if v := strings.TrimSpace(string(b)); versionNumber.MatchString(v) {
		return v
	}
	return firstVersion
}

// kept is where the folder lies as that version left it, once another one has started on it.
func (s *Server) kept() string { return s.Dir() + "-" + s.writtenBy() }

// keepAsItWas copies the folder of an earlier version before this one starts on it. There is
// one copy of each version: after a start that failed the folder is not any more what it was.
func (s *Server) keepAsItWas() error {
	dir, was, kept := s.Dir(), s.writtenBy(), s.kept()
	if was == Version || onDisk(kept) || !onDisk(filepath.Join(dir, "data", "gitea", "gitea.db")) {
		return nil
	}
	part := kept + ".part"
	err := os.RemoveAll(part) // of a copy that broke off
	if err == nil {
		var out []byte
		if out, err = exec.Command("cp", "-a", "--reflink=auto", dir, part).CombinedOutput(); err != nil {
			err = fmt.Errorf("%w (%s)", err, lastLine(string(out)))
			_ = os.RemoveAll(part)
		}
	}
	if err == nil {
		_ = exec.Command("sync", "-f", part).Run() // the copy is on the disk before the tables change
		err = os.Rename(part, kept)
	}
	if err != nil {
		return fmt.Errorf("its folder %s cannot be copied before Gitea %s starts on it, and nothing was changed: %w", s.in.Outside(dir), Version, err)
	}
	fmt.Fprintf(os.Stderr, "[agenity-git] Gitea %s follows on %s. To go back: stop Agenity, move %s away, rename %s to that, and start the earlier Agenity.\n",
		Version, was, s.in.Outside(dir), s.in.Outside(kept))
	return nil
}

func running() bool {
	out, err := engine("ps", "--filter", "name="+containerName, "--format", "{{.Names}}").Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == containerName
}

func containerExists() bool {
	out, err := engine("ps", "-a", "--filter", "name="+containerName, "--format", "{{.Names}}").Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == containerName
}

// madeFrom is the made of the container, "" for one of an early Agenity.
func madeFrom() string {
	out, _ := engine("inspect", containerName,
		"--format", `{{index .Config.Labels "`+label+`"}}`).Output()
	return strings.TrimSpace(string(out))
}

// isOurs says whether the container works in the folder of this Agenity.
func (s *Server) isOurs() bool {
	out, _ := engine("inspect", containerName, "--format", `{{range .Mounts}}{{println .Source}}{{end}}`).Output()
	return slices.Contains(strings.Split(string(out), "\n"), s.in.Outside(filepath.Join(s.Dir(), "data")))
}

// endedItself says whether Gitea has ended by itself since its container was made.
func endedItself() bool {
	out, err := engine("inspect", containerName,
		"--format", "{{.State.Running}} {{.RestartCount}}").Output()
	return err == nil && strings.TrimSpace(string(out)) != "true 0"
}

// The words of Gitea about what ends it, behind the time and the place in its code.
var fatal = regexp.MustCompile(`(?m)^.*\[[FE]\] (.+)$`)

// why is why Gitea has ended, in its own words out of its log. What it says last can be only that it ends.
func why(log string) string {
	if all := fatal.FindAllStringSubmatch(log, -1); len(all) > 0 {
		return lastLine(all[len(all)-1][1])
	}
	return cmp.Or(lastLine(log), "it says nothing")
}

func containerLog() string {
	out, _ := engine("logs", "--tail", "200", containerName).CombinedOutput()
	return string(out)
}

func containerIP(timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		out, err := engine("inspect", containerName,
			"--format", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}").Output()
		if err == nil {
			ip := strings.TrimSpace(string(out))
			if ip != "" && ip != "<nil>" {
				return ip, nil
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return "", fmt.Errorf("timeout waiting for gitea IP")
}

func waitFor(base string, timeout time.Duration, fell func() bool) error {
	deadline := time.Now().Add(timeout)
	client := &http.Client{Timeout: 2 * time.Second}
	last := error(nil)
	for time.Now().Before(deadline) {
		resp, err := client.Get(base + "/api/v1/version")
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode == 200 {
				if last = discovery.Shows(context.Background(), base); last == nil {
					return nil
				}
			}
		}
		if fell() {
			return errors.New("it has ended")
		}
		time.Sleep(800 * time.Millisecond)
	}
	if errors.Is(last, discovery.ErrNotOwn) {
		return last
	}
	return gitserver.ErrStarts
}

// MakeRepository also says whether it is a new one.
func (g *Login) MakeRepository(name string) (made bool, err error) {
	if name == "" {
		return false, nil
	}
	body, _ := json.Marshal(map[string]any{
		"name":           name,
		"auto_init":      true,
		"default_branch": "main",
		"private":        true, // else every account of the server can read it
	})
	req, _ := http.NewRequest("POST", g.CloneURLBase+"/api/v1/user/repos", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(g.AdminUser, g.AdminPass)
	client := discovery.NewClient()
	client.Timeout = 30 * time.Second
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 201 {
		return true, nil
	}
	rb, _ := io.ReadAll(resp.Body)
	// 409 = already exists; treat as success.
	if resp.StatusCode == 409 {
		return false, nil
	}
	return false, fmt.Errorf("gitea create repo: status %d: %s", resp.StatusCode, string(rb))
}

// CloneURLForRepo is the clone URL of a repository, without the password; see
// gitLogin for how an agent gets that. Format: http://<host>:<port>/<user>/<repo>.git
func (g *Login) CloneURLForRepo(repoName string) string {
	return fmt.Sprintf("%s/%s/%s.git", g.CloneURLBase, g.AdminUser, repoName)
}

// splitPassword takes the password out of what `gitea admin user create
// --random-password` prints, and returns the rest for an error text.
func splitPassword(out string) (pass, rest string) {
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if _, p, found := strings.Cut(line, "generated random password is '"); found {
			pass = strings.TrimSuffix(p, "'")
		} else if line != "" {
			lines = append(lines, line)
		}
	}
	return pass, strings.Join(lines, "\n")
}

// ─── persistent credential store ────────────────────────────────────────────
//
// credentials.json in Dir — mode 0600, owned by the
// chepherd process. Survives across restarts so the random admin
// password isn't lost. An earlier version of Agenity reads it too.

func (s *Server) Save(info *Login) error {
	return writeWhole(filepath.Join(s.Dir(), "credentials.json"), info)
}

func (s *Server) Load() (*Login, error) {
	p := filepath.Join(s.Dir(), "credentials.json")
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var info Login
	if err := json.Unmarshal(b, &info); err != nil {
		return nil, err
	}
	info.AdminUser = cmp.Or(info.AdminUser, AdminUser)
	s.isOwn(info.CloneURLBase)
	return &info, nil
}
