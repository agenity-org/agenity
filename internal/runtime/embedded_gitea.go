// Package runtime — embedded Gitea sidecar (#137). Without containers it is a program: gitea_program.go.
//
// When the operator picks "Embedded Gitea" in the spawn wizard, chepherd
// boots a gitea/gitea container in the same inner-podman storage as the
// agent containers. The first boot:
//
//  1. starts gitea/gitea with persistent volume at $stateDir/embedded-gitea; when an earlier
//     version wrote that folder, a copy of it stays beside it (keepGiteaAsItWas)
//  2. polls /api/v1/version until ready
//  3. creates a single admin user, whose login only Agenity has: it lies in the
//     folder of the server and is a new one after each start (gitea_logins.go)
//  4. creates the named repo, and the account that its agents work with
//
// Subsequent calls reuse the running container + return the cached
// admin credentials.
package runtime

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
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agenity-org/agenity/internal/discovery"
)

const (
	// giteaVersion stands only here: scripts/board-real-gitea.sh reads it from this line.
	giteaVersion = "28.5.0"
	giteaImage   = "docker.io/gitea/gitea:" + giteaVersion + "@" + giteaDigest
	giteaDigest  = "sha256:619803f3608fee9d3689e7747343f09ca341230a0c32122740802609b097fa3d" // of the index: amd64, arm64
	giteaBefore  = "1.21"                                                                    // wrote each folder that names no version

	giteaImageLabel    = "agenity-git-server" // of the container: what it was made from
	giteaMade          = giteaImage + "+2"    // the image, and a number that changes with the settings below
	giteaContainerName = "chepherd-gitea"
	giteaInternalPort  = 3000
	giteaAdminUser     = "chepherd-admin"
)

// BuiltInKind is how the built-in Git server answers: like any other of this kind.
const BuiltInKind GitProviderKind = "gitea"

// EmbeddedGiteaInfo describes the live embedded Gitea instance.
type EmbeddedGiteaInfo struct {
	// CloneURLBase is the base URL agents use to clone, without a user or
	// password: http://chepherd-gitea:3000 (network-internal) or
	// http://localhost:3000 (host-side). The runtime picks the one
	// reachable from where the agent will run.
	CloneURLBase string `json:"clone_url_base"`
	AdminUser    string `json:"admin_user"`
	// AdminPass is the password of the administrator or a token of that account, which the
	// server takes in its place. It is Agenity's own: an agent gets the login of its project.
	AdminPass string `json:"admin_pass"`
	// PodmanArgs is the storage-root prefix used when spawning Gitea
	// (e.g. ["--root","/var/lib/chepherd-agents/storage","--runroot",...])
	// — same as how agent containers are spawned. Empty for dev mode.
	PodmanArgs []string `json:"-"`
	// Made says that the repository that was asked for is a new one.
	Made bool `json:"-"`
}

var (
	giteaMu       sync.Mutex
	giteaCached   *EmbeddedGiteaInfo
	giteaStateDir string
	giteaTrouble  atomic.Value // the string of BuiltInGitTrouble; giteaMu can be held for minutes
	giteaAt       atomic.Value // its address, as GitServer has it, since somebody has used it
	giteaComes    atomic.Bool  // somebody starts it, or it has ended and is started again
	giteaStands   atomic.Pointer[func()]
	giteaStood    atomic.Int64 // how often it came to stand: what it did not answer before is asked again
)

// OnBuiltInGit has do called each time that the built-in Git server stands after a start. It must not
// wait for anybody.
func OnBuiltInGit(do func()) { giteaStands.Store(&do) }

// IsBuiltInGit says whether an address is of the built-in Git server. Only Agenity and its agents reach
// it, so its address says nothing to a person.
func IsBuiltInGit(address string) bool {
	at, _ := giteaAt.Load().(string)
	return at != "" && GitServer(address) == at
}

// BuiltInGitStarts says whether an address is of the built-in Git server while that one starts. Nobody
// has to ask it before OnBuiltInGit.
func BuiltInGitStarts(address string) bool {
	trouble, _ := giteaTrouble.Load().(string)
	return trouble == "" && giteaComes.Load() && IsBuiltInGit(address)
}

// BuiltInGitSilent says to a person why the built-in Git server does not answer, "" for the address of
// another server.
func BuiltInGitSilent(address string) string {
	trouble, _ := giteaTrouble.Load().(string)
	switch {
	case !IsBuiltInGit(address):
		return ""
	case trouble != "":
		return trouble
	case giteaComes.Load():
		return "The built-in Git server is starting. This takes a moment."
	}
	return "The built-in Git server does not answer now. Try again in a minute."
}

// BuiltInGitTrouble says to a person why the built-in Git server does not run. It is "" when it
// runs, when nobody has needed it, and for the address of another server.
func BuiltInGitTrouble(stateDir, address string) string {
	words, _ := giteaTrouble.Load().(string)
	if GitServer(address) != GitServer(giteaLogin(stateDir).address) {
		return ""
	}
	return words
}

// noteGitea keeps how a start of the built-in Git server went, and puts an error into words.
func noteGitea(stateDir string, err error) error {
	words := ""
	if errors.Is(err, errGiteaStarts) {
		giteaComes.Store(true)
	} else if err != nil {
		words = "The built-in Git server does not run: " + strings.TrimRight(err.Error(), ".") + "."
		if kept := giteaKept(stateDir); onDisk(kept) {
			words += fmt.Sprintf(" What it had before, as Gitea %s left it, lies in %s.", giteaWrittenBy(stateDir), toHostPath(kept))
		}
		err = errors.New(words)
	}
	giteaTrouble.Store(words)
	if login := giteaLogin(stateDir); login.address != "" {
		giteaAt.Store(GitServer(login.address))
	}
	if err == nil && giteaComes.Swap(false) {
		giteaStood.Add(1)
		if do := giteaStands.Load(); do != nil {
			(*do)()
		}
	}
	return err
}

// ReachesEmbeddedGitea says whether there is a built-in Git server here: where agents run
// without containers the program gitea, else a container. That one shares the network of the
// agents, so the daemon has to be there too. A network that the person chose for the agents
// (CHEPHERD_CONTAINER_NETWORK) says nothing about that.
func (r *Runtime) ReachesEmbeddedGitea() bool {
	if r.sharedHome() {
		return giteaProgram() != ""
	}
	return besideAgents()
}

// EnsureEmbeddedGitea returns a running embedded Gitea, booting it if
// necessary. Thread-safe (sync.Mutex) — concurrent spawn requests share
// a single boot.
//
// repoName: the repo to ensure exists under the admin user. Created
// lazily (re-creation is a no-op if already there).
//
// stateDir: chepherd's state root (e.g. /home/chepherd/.local/state/chepherd).
// Gitea persistence lives under stateDir/embedded-gitea/.
//
// An error is a sentence for the person.
func EnsureEmbeddedGitea(stateDir, repoName string) (*EmbeddedGiteaInfo, error) {
	giteaMu.Lock()
	defer giteaMu.Unlock()

	giteaStateDir = stateDir
	info, err := ensureGitea(stateDir)
	if err != nil {
		return nil, err
	}
	made, err := ensureGiteaRepo(info, repoName)
	if made { // also where a project had this name before: its login is not for this one
		ctx, cancel := context.WithTimeout(context.Background(), giteaOneLogin)
		defer cancel()
		_, err = makeGiteaLogin(ctx, stateDir, strings.ToLower(info.AdminUser+"/"+repoName))
	}
	if err != nil {
		return nil, fmt.Errorf("The built-in Git server did not make the project: %w", err)
	}
	this := *info
	this.Made = made
	return &this, nil
}

// ensureGitea is EnsureEmbeddedGitea without a repository. giteaMu is held.
func ensureGitea(stateDir string) (info *EmbeddedGiteaInfo, err error) {
	if program := giteaProgram(); program != "" {
		info, err = ensureGiteaProgram(stateDir, program)
	} else {
		info, err = ensureGiteaContainer(stateDir)
	}
	return info, noteGitea(stateDir, err)
}

// ensureGiteaContainer is ensureGitea with a container. giteaMu is held.
func ensureGiteaContainer(stateDir string) (*EmbeddedGiteaInfo, error) {
	// Embedded Gitea + every agent container run on the same host
	// podman (sibling containers). podArgs is the flag prefix that
	// every podman subcommand will receive — empty in dev mode (chepherd
	// on host), or "--remote --url unix://..." when chepherd runs in a
	// container talking to the host daemon via the bind-mounted socket.
	podArgs := podmanArgs()[1:]

	lost := func() bool { return giteaLost.MatchString(giteaLog(podArgs)) }
	if isGiteaRunning(podArgs) && giteaMadeFrom(podArgs) == giteaMade {
		if giteaCached != nil && !lost() {
			return giteaCached, nil
		}
	} else if err := startGiteaContainer(stateDir, podArgs); err != nil {
		return nil, err
	}

	// Resolve container IP (in-pod bridge network) so agent containers
	// on the same bridge can dial it via http://<ip>:3000. Then wait until
	// /api/v1/version returns 200: a new version changes its tables first.
	fell := func() bool { return giteaFell(podArgs) || lost() }
	base := ""
	giteaIP, err := waitForGiteaIP(podArgs, 20*time.Second)
	if err == nil {
		base = fmt.Sprintf("http://%s:%d", giteaIP, giteaInternalPort)
		giteaIsOwn(stateDir, base)
		err = waitForGitea(base, giteaStarts, fell)
	}
	if err != nil {
		if fell() {
			err = errors.New(giteaSaid(giteaLog(podArgs)))
			removeGiteaContainer(podArgs) // else podman starts it again and again
		}
		if errors.Is(err, errGiteaStarts) {
			return nil, err
		}
		return nil, fmt.Errorf("Gitea %s does not start: %w", giteaVersion, err)
	}

	// Create admin user. The Gitea image's $USER inside is `git` but
	//    `podman exec` defaults to root and the gitea binary handles
	//    privilege drop itself when called by root with the right
	//    --config flag. We pass --config explicitly so install-mode
	//    settings are picked up.
	//
	// Gitea makes the password up and prints it, so that it stands on no
	// command line. The output therefore goes into no error or log line.
	//
	// IMPORTANT: when the account is there from a prior boot, its password
	// is the one in credentials.json. The one Gitea just printed is not used.
	//
	// Gitea writes the runtime config at /data/gitea/conf/app.ini (not
	// /etc/gitea/app.ini as one might guess). Pass --config explicitly
	// so `admin user create` finds the right DB config.
	adminCmd := append(append([]string{}, podArgs...),
		"exec", "--user", "git", giteaContainerName,
		"gitea", "--config", "/data/gitea/conf/app.ini", "admin", "user", "create",
		"--username", giteaAdminUser,
		"--random-password", "--random-password-length", "24",
		"--email", giteaAdminUser+"@chepherd.local",
		"--admin",
		"--must-change-password=false")
	out, err := exec.Command("podman", adminCmd...).CombinedOutput()
	pass, rest := splitGiteaPassword(string(out))
	if err != nil {
		existing, lerr := loadGiteaCredsFromState(stateDir)
		if !strings.Contains(rest, "already exists") || lerr != nil || existing.AdminPass == "" {
			return nil, fmt.Errorf("gitea admin user create: %w (%s)", err, rest)
		}
		pass = existing.AdminPass
	} else if pass == "" {
		return nil, fmt.Errorf("gitea admin user create: no password in its output")
	}

	info := &EmbeddedGiteaInfo{
		CloneURLBase: base,
		AdminUser:    giteaAdminUser,
		AdminPass:    pass,
		PodmanArgs:   podArgs,
	}
	if err := saveGiteaCredsToState(stateDir, info); err != nil {
		return nil, fmt.Errorf("save gitea creds: %w", err)
	}
	if err := os.WriteFile(filepath.Join(giteaDir(stateDir), "version"), []byte(giteaVersion+"\n"), 0o600); err != nil {
		return nil, err
	}
	giteaCached = info
	return info, nil
}

// startGiteaContainer starts the container of giteaVersion. What runs or lies under its name goes
// first, and an earlier version does not come back: the new one changes the tables of the folder.
func startGiteaContainer(stateDir string, podArgs []string) error {
	giteaCached = nil
	giteaComes.Store(true)
	if giteaContainerExists(podArgs) {
		if said := removeGiteaContainer(podArgs); giteaContainerExists(podArgs) {
			return fmt.Errorf("the container of the earlier one cannot be removed: %s", said)
		}
	}

	dataDir := filepath.Join(stateDir, "embedded-gitea", "data")
	configDir := filepath.Join(stateDir, "embedded-gitea", "config")
	for _, d := range []string{dataDir, configDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("mkdir %s: %w", d, err)
		}
	}

	// An image that is there needs no internet; `podman pull` would ask for it each time.
	if exec.Command("podman", append(append([]string{}, podArgs...), "image", "exists", giteaImage)...).Run() != nil {
		pullArgs := append(append([]string{}, podArgs...), "pull", giteaImage)
		if out, err := exec.Command("podman", pullArgs...).CombinedOutput(); err != nil {
			return fmt.Errorf("Gitea %s cannot be loaded, and nothing was changed: %s", giteaVersion, cmp.Or(lastLine(string(out)), err.Error()))
		}
	}
	if err := keepGiteaAsItWas(stateDir); err != nil {
		return err
	}

	// Run.
	runArgs := append(append(append([]string{}, podArgs...), "run", "-d"), agentNetwork()...)
	runArgs = append(runArgs,
		"--name", giteaContainerName,
		"--label", giteaImageLabel+"="+giteaMade,
		"--restart", "unless-stopped",
		// #682 — gitea runs as a SIBLING container spawned via the host
		// podman socket, so the bind-mount SOURCE must be the host path,
		// not chepherd's in-container path. Without toHostPath the host
		// podman statfs'd /home/chepherd/.local/state/... (which doesn't
		// exist on the host) and the run failed with exit 125. The dirs
		// were just MkdirAll'd at the in-container path, which the state
		// bind-mount mirrors onto the host, so the translated source
		// exists. No-op on host-direct (env vars unset → path unchanged).
		"-v", toHostPath(dataDir)+":/data:rw",
		"-v", toHostPath(configDir)+":/etc/gitea:rw",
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
		giteaImage)
	if out, err := exec.Command("podman", runArgs...).CombinedOutput(); err != nil {
		return fmt.Errorf("podman run %s: %w (%s)", giteaImage, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// removeGiteaContainer ends the container, with time to write what is open, and returns what podman
// said to that.
func removeGiteaContainer(podArgs []string) string {
	_ = exec.Command("podman", append(append([]string{}, podArgs...), "stop", "--time", "60", giteaContainerName)...).Run()
	out, _ := exec.Command("podman", append(append([]string{}, podArgs...), "rm", "-f", giteaContainerName)...).CombinedOutput()
	return lastLine(string(out))
}

func onDisk(path string) bool { _, err := os.Lstat(path); return err == nil }

var versionNumber = regexp.MustCompile(`^\d+(\.\d+)+$`)

// giteaWrittenBy is the version that has written the folder of the container.
func giteaWrittenBy(stateDir string) string {
	b, _ := os.ReadFile(filepath.Join(giteaDir(stateDir), "version"))
	if v := strings.TrimSpace(string(b)); versionNumber.MatchString(v) {
		return v
	}
	return giteaBefore
}

// giteaKept is where the folder lies as that version left it, once another one has started on it.
func giteaKept(stateDir string) string { return giteaDir(stateDir) + "-" + giteaWrittenBy(stateDir) }

// keepGiteaAsItWas copies the folder of an earlier version before this one starts on it. There is
// one copy of each version: after a start that failed the folder is not any more what it was.
func keepGiteaAsItWas(stateDir string) error {
	dir, was, kept := giteaDir(stateDir), giteaWrittenBy(stateDir), giteaKept(stateDir)
	if was == giteaVersion || onDisk(kept) || !onDisk(filepath.Join(dir, "data", "gitea", "gitea.db")) {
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
		return fmt.Errorf("its folder %s cannot be copied before Gitea %s starts on it, and nothing was changed: %w", toHostPath(dir), giteaVersion, err)
	}
	fmt.Fprintf(os.Stderr, "[agenity-git] Gitea %s follows on %s. To go back: stop Agenity, move %s away, rename %s to that, and start the earlier Agenity.\n",
		giteaVersion, was, toHostPath(dir), toHostPath(kept))
	return nil
}

func isGiteaRunning(podArgs []string) bool {
	args := append(append([]string{}, podArgs...), "ps", "--filter", "name="+giteaContainerName, "--format", "{{.Names}}")
	out, err := exec.Command("podman", args...).Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == giteaContainerName
}

func giteaContainerExists(podArgs []string) bool {
	args := append(append([]string{}, podArgs...), "ps", "-a", "--filter", "name="+giteaContainerName, "--format", "{{.Names}}")
	out, err := exec.Command("podman", args...).Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == giteaContainerName
}

// giteaMadeFrom is the giteaMade of the container, "" for one of an early Agenity.
func giteaMadeFrom(podArgs []string) string {
	out, _ := exec.Command("podman", append(append([]string{}, podArgs...), "inspect", giteaContainerName,
		"--format", `{{index .Config.Labels "`+giteaImageLabel+`"}}`)...).Output()
	return strings.TrimSpace(string(out))
}

// giteaFell says whether Gitea has ended by itself since its container was made.
func giteaFell(podArgs []string) bool {
	out, err := exec.Command("podman", append(append([]string{}, podArgs...), "inspect", giteaContainerName,
		"--format", "{{.State.Running}} {{.RestartCount}}")...).Output()
	return err == nil && strings.TrimSpace(string(out)) != "true 0"
}

// The words of Gitea about what ends it, behind the time and the place in its code.
var giteaFatal = regexp.MustCompile(`(?m)^.*\[[FE]\] (.+)$`)

// giteaSaid is why Gitea has ended, in its own words out of its log. What it says last can be only that it ends.
func giteaSaid(log string) string {
	if all := giteaFatal.FindAllStringSubmatch(log, -1); len(all) > 0 {
		return lastLine(all[len(all)-1][1])
	}
	return cmp.Or(lastLine(log), "it says nothing")
}

func giteaLog(podArgs []string) string {
	out, _ := exec.Command("podman", append(append([]string{}, podArgs...), "logs", "--tail", "200", giteaContainerName)...).CombinedOutput()
	return string(out)
}

func waitForGiteaIP(podArgs []string, timeout time.Duration) (string, error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		args := append(append([]string{}, podArgs...), "inspect", giteaContainerName,
			"--format", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}")
		out, err := exec.Command("podman", args...).Output()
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

func waitForGitea(base string, timeout time.Duration, fell func() bool) error {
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
	return errGiteaStarts
}

// ensureGiteaRepo also says whether it is a new one.
func ensureGiteaRepo(info *EmbeddedGiteaInfo, name string) (made bool, err error) {
	if name == "" {
		return false, nil
	}
	body, _ := json.Marshal(map[string]any{
		"name":           name,
		"auto_init":      true,
		"default_branch": "main",
		"private":        true, // else every account of the server can read it
	})
	req, _ := http.NewRequest("POST", info.CloneURLBase+"/api/v1/user/repos", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(info.AdminUser, info.AdminPass)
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
func (g *EmbeddedGiteaInfo) CloneURLForRepo(repoName string) string {
	return fmt.Sprintf("%s/%s/%s.git", g.CloneURLBase, g.AdminUser, repoName)
}

// splitGiteaPassword takes the password out of what `gitea admin user create
// --random-password` prints, and returns the rest for an error text.
func splitGiteaPassword(out string) (pass, rest string) {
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
// credentials.json in giteaDir — mode 0600, owned by the
// chepherd process. Survives across restarts so the random admin
// password isn't lost. An earlier version of Agenity reads it too.

func saveGiteaCredsToState(stateDir string, info *EmbeddedGiteaInfo) error {
	return writeWhole(filepath.Join(giteaDir(stateDir), "credentials.json"), info)
}

func loadGiteaCredsFromState(stateDir string) (*EmbeddedGiteaInfo, error) {
	p := filepath.Join(giteaDir(stateDir), "credentials.json")
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var info EmbeddedGiteaInfo
	if err := json.Unmarshal(b, &info); err != nil {
		return nil, err
	}
	info.AdminUser = cmp.Or(info.AdminUser, giteaAdminUser)
	giteaIsOwn(stateDir, info.CloneURLBase)
	return &info, nil
}
