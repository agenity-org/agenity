package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/agenity-org/agenity/internal/apart"
	"github.com/agenity-org/agenity/internal/places"
)

// extractEnv pulls one KEY out of a "KEY=VAL" slice. Returns "" if not
// present. Used for threading runtime-side values (e.g. the per-agent
// PVC handle minted by the Agent registry, #172) through the existing
// ContainerRuntime.SpawnArgs interface without changing the signature.
func extractEnv(env []string, key string) string {
	prefix := key + "="
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			return strings.TrimPrefix(kv, prefix)
		}
	}
	return ""
}

// inTime runs a short command and returns what it printed. Whoever waits for it
// does not hang when the engine of the containers does.
func inTime(command ...string) (string, error) { return places.Ask(places.Replies, command...) }

// ContainerRuntime abstracts how agent processes are launched.
// Containers gives each agent a container on this computer, by one of the engines that are connectors.
// BareExecRuntime starts programs beside Agenity. Agents in other places are orders (elsewhere.go).
type ContainerRuntime interface {
	// Name is the id of the connector that starts the containers, or "bare".
	Name() string
	// AgentHomeDir returns (and creates) the per-agent persistent home
	// directory on the HOST that is bind-mounted into the container.
	AgentHomeDir(agentName string, stateDir string) (string, error)
	// SpawnArgs returns the full argv to execute, given the agent's
	// argv, env, cwd, home directory, and secrets directory. For bare
	// exec this is just argv. For a container it wraps argv in the `run` of its engine.
	// The second result is the environment to execute it with.
	// The secrets directory is materialized by the runtime (which has
	// access to the token vault); the container runtime just bind-mounts
	// it at /run/secrets.
	SpawnArgs(agentName, agentHomeDir, agentSecretsDir, cwd string, mounts []Mount, argv []string, env []string) ([]string, []string)
	// StopContainer terminates + removes the named sibling container.
	// #258 — Runtime.Stop only closed the PTY which left containers
	// leaking on the operator's computer (19 zombies counted).
	// Implementations must be best-effort: a container that's already
	// gone is not an error. `name` is the agent label (without the
	// `chepherd-agent-<uuid>-` prefix); implementations prepend the
	// prefix using the instance UUID set via SetInstanceUUID.
	StopContainer(name string) error
	// ListAgentContainers returns all live OR exited containers whose
	// name starts with `chepherd-agent-<this-instance-uuid>-`. #270 —
	// pre-#270 the filter was `chepherd-agent-` (matched ALL chepherd
	// instances' agents) which made `ReapOrphanContainers` cross-kill
	// agents owned by a second chepherd binary on the same host. The
	// scoped filter ensures only THIS instance's agents are surfaced.
	ListAgentContainers() ([]string, error)
	// SetInstanceUUID configures the 8-char chepherd-instance UUID that
	// the runtime prefixes onto container names + filters by. #270 —
	// each chepherd binary derives a stable UUID from the absolute path
	// of its state-dir (see runtime.instanceUUID), so two binaries with
	// distinct state-dirs spawn distinct container-name pools and never
	// cross-kill each other. Implementations that don't manage
	// containers (BareExec) accept and ignore.
	SetInstanceUUID(uuid string)
	// ProbeContainerRunning checks whether the named agent container is
	// actually running after a spawn. Returns (true, "", nil) when the
	// container's State.Status is "running". Returns (false, ociErr, nil)
	// when the container exists but is NOT running (configured/created/
	// exited) — ociErr is the OCI runtime error message (e.g. "create
	// keyring: Disk quota exceeded"). Returns (false, "", err) when the
	// probe itself fails (e.g. its engine does not answer, container never
	// recorded). BareExec implementations always return (true, "", nil).
	//
	// name is the agent label (without the chepherd-agent-<uuid>- prefix);
	// implementations prepend the prefix. Callers must wait a short
	// grace period (≥1s) before calling so the OCI runtime has had time
	// to attempt container start.
	//
	// #592 post-spawn container health check.
	ProbeContainerRunning(name string) (running bool, ociErr string, err error)
}

// noneAsked is why there is no container where whoever runs the installation has said so.
const noneAsked = "AGENITY_FORCE_BAREEXEC=1 is set, so Agenity looks for nothing that starts containers. Take it out and start Agenity again"

// DetectRuntime returns what starts the containers of the agents on this computer: the engine that a person chose, or with "" the first that
// can. Caller must call
// SetInstanceUUID on the result before any SpawnArgs / StopContainer / ListAgentContainers invocation so the #270 instance-scoping holds.
//
// With BareExec only Agenity itself runs on this computer, and no agent starts here (apart.go). Why there is no container
// goes along with it, for the log and for the person.
func DetectRuntime(chosen string) ContainerRuntime {
	// #522 — CHEPHERD_FORCE_BAREEXEC=1 forces BareExec immediately, and no engine is looked for. Used by the e2e harness so
	// tests run deterministically on hosts where an engine rejects new containers (kernel keyring quota, persistent
	// keyring storage full, missing CAP_SYS_ADMIN, etc.) without pulling those environment failures into test assertions about
	// unrelated CONTRACTS (team-routing, MCP RPC envelopes, etc.). Tests that specifically exercise the container path opt back
	// in via NOT setting this var.
	if os.Getenv("CHEPHERD_FORCE_BAREEXEC") == "1" {
		fmt.Fprintf(os.Stderr, "[chepherd-runtime-detect] CHEPHERD_FORCE_BAREEXEC=1 — forcing BareExecRuntime (e2e test mode)\n")
		return &BareExecRuntime{Why: noneAsked}
	}
	engine, why := engineHere(chosen, func(said string) { fmt.Fprintf(os.Stderr, "[chepherd-runtime-detect] %s\n", said) })
	if why == "" {
		return &Containers{engine: engine}
	}
	if !places.InCluster() && apart.Only() {
		fmt.Fprintf(os.Stderr, "[chepherd-runtime-detect] no agent starts on this computer: %s\n", why)
	}
	return &BareExecRuntime{Why: why}
}

// noEngine is what a person does where none of them is on this computer.
func noEngine(all []places.Brought) string {
	const itself = again + ", which finds it by itself"
	switch last := len(all) - 1; last {
	case -1:
		return "this Agenity has no connector that starts containers on a computer"
	case 0:
		return "this computer does not have " + all[0].Name + ". Install it" + itself
	default:
		var names []string
		for _, e := range all[:last] {
			names = append(names, e.Name)
		}
		return "this computer has neither " + strings.Join(names, ", ") + " nor " + all[last].Name + ". Install one of them" + itself
	}
}

// ─── Containers ──────────────────────────────────────────────────────────────

// Containers spawns each agent as a SIBLING of the container of chepherd, or as a container on the computer on which chepherd runs. So
// one chepherd and N agents are all visible to whoever looks at the containers of that computer. What its engine does in a way of its own
// is asked there (places.Engine).
type Containers struct {
	engine places.Brought
	// instanceUUID is the 8-char chepherd-instance fingerprint set by
	// SetInstanceUUID (#270). Empty until configured — defensive: if
	// never set, container names fall back to the pre-#270 unscoped
	// shape so a forgotten configure doesn't silently break spawn.
	instanceUUID string
	stateDir     string            // the daemon's state folder; see ownedTree
	tell         func(what string) // the person, when an agent has to wait for its container
}

// containerNamePrefix returns the per-instance prefix used for all
// chepherd-agent-* container names. With UUID set (#270 canonical
// path): "chepherd-agent-<uuid>-". Without UUID (defensive fallback
// or BareExec): "chepherd-agent-".
func containerNamePrefix(uuid string) string {
	if uuid == "" {
		return "chepherd-agent-"
	}
	return "chepherd-agent-" + uuid + "-"
}

// agentImage is what every container of an agent runs.
const agentImage = places.AgentImage

// noLabels takes the container of an agent out of SELinux's labels; without SELinux it
// changes nothing. With them the container may not run the program, use the socket or
// open the folders that are mounted into it. The other way, new labels on those, would
// change the person's own files. All else that shuts a container in stays.
var noLabels = []string{"--security-opt", "label=disable"}

// daemonUser is who runs the daemon. Only tests change it.
var daemonUser = func() (uid, gid int) { return os.Getuid(), os.Getgid() }

// asDaemon gives an agent in its container the number of the person who runs the daemon.
// So what lies in its home and in a clone belongs to both: the daemon brings a new
// briefing there and finds the conversation, and the agent can work
// in the person's own folder. Without it an engine gives an agent a number that nobody else
// has, or the one of the image's user, 1000. It is not for root, which an agent
// never is, nor where the daemon runs beside the agents and has their number.
func asDaemon(engine places.Engine) []string {
	uid, gid := daemonUser()
	if engine == nil || hostOS != "linux" || uid == 0 || besideAgents() {
		return nil
	}
	return engine.As(uid, gid)
}

// engine is what starts the containers of agents on this computer, nil where nothing does.
func (r *Runtime) engine() places.Engine {
	if c, is := r.containerRuntime.(*Containers); is {
		return c.engine
	}
	return nil
}

var errNoEngine = errors.New("nothing starts containers on this computer")

// enter is how a program is started in the container of an agent that runs. What it is comes behind it.
func (r *Runtime) enter(agent string, flags ...string) ([]string, error) {
	engine := r.engine()
	if engine == nil {
		return nil, errNoEngine
	}
	return slices.Concat(engine.Command(), []string{"exec"}, flags, []string{containerNamePrefix(r.instanceUUID) + agent}), nil
}

// ready comes before the start of a container: some engines make a copy of the image first.
func (r *Containers) ready() error {
	return r.engine.Ready(agentImage, r.instanceUUID, asDaemon(r.engine), r.tell)
}

// toHostPath translates a path that exists inside the chepherd
// container (e.g. /home/chepherd/repos/foo) to the equivalent host
// path (e.g. /home/you/repos/foo) the engine of the computer will
// see when constructing bind-mounts. Returns the input unchanged when
// we're not running containerised (the host-state-dir env vars are
// only set by scripts/start.sh when chepherd is itself in a pod).
//
// Mappings come from env vars set by scripts/start.sh:
//
//	CHEPHERD_HOST_STATE_DIR  ← inside: /home/chepherd/.local/state/chepherd
//	CHEPHERD_HOST_REPOS_DIR  ← inside: /home/chepherd/repos
func toHostPath(p string) string {
	type mapping struct{ in, env string }
	maps := []mapping{
		{"/home/chepherd/.local/state/chepherd", "CHEPHERD_HOST_STATE_DIR"},
		{"/home/chepherd/repos", "CHEPHERD_HOST_REPOS_DIR"},
	}
	for _, m := range maps {
		host := os.Getenv(m.env)
		if host == "" {
			continue
		}
		if p == m.in {
			return host
		}
		if strings.HasPrefix(p, m.in+"/") {
			return host + p[len(m.in):]
		}
	}
	return p
}

func (r *Containers) Name() string { return r.engine.ID }

func (r *Containers) SetInstanceUUID(uuid string) { r.instanceUUID = uuid }

// AgentHomeDir returns (and creates) the per-agent state directory on the
// host. v0.8 design: chepherd no longer copies credentials into the home
// dir directly — credentials are delivered via /run/secrets bind-mount,
// and the entrypoint script in the agent image copies them into place. The
// sign-in for Claude is in a folder of its own, see claude_accounts.go.
// The home dir is just persistent storage (projects/, session files,
// claude-code's auto-save state). Whose it is: see asDaemon.
func (r *Containers) AgentHomeDir(agentName, stateDir string) (string, error) {
	dir := agentHome(agentName, stateDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	// The agent may have put something else there. Its entrypoint makes the folder too.
	if in, err := os.OpenRoot(dir); err == nil {
		_ = in.MkdirAll(filepath.Join(".claude", "projects"), 0o755)
		_ = in.Close()
	}
	return dir, nil
}

// agentSecretsDirPath returns the on-host directory used as the source
// for the /run/secrets bind-mount. Materializing the directory's contents
// is the runtime's responsibility (it has access to the token vault);
// this helper just resolves and creates the path.
func agentSecretsDirPath(agentName, stateDir string) (string, error) {
	dir := filepath.Join(stateDir, "agents", agentName, "secrets")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func (r *Containers) SpawnArgs(agentName, agentHomeDir, agentSecretsDir, cwd string, mounts []Mount, argv []string, env []string) ([]string, []string) {
	// When chepherd runs containerised, the engine is that of the computer, and each folder has another path there.
	hostHome := toHostPath(agentHomeDir)
	hostSecrets := toHostPath(agentSecretsDir)
	ways := r.engine.Ways()
	full := containerNamePrefix(r.instanceUUID) + agentName
	// An agent that ended by itself leaves its container (#363: for whoever looks why it ended), and the next one has its name.
	if ways.KeepsNames {
		_, _ = inTime(append(r.engine.Command(), "rm", "-f", full)...)
	}
	runArgs := append(append(r.engine.Command(), "run", "--interactive", "--tty"), r.engine.Flags()...)
	runArgs = append(runArgs,
		// #270 — instance-scoped container name. The prefix carries
		// this chepherd binary's UUID so a parallel chepherd binary
		// on the same host can't clobber or reap these containers.
		"--name", full,
		// Per-agent persistent home (claude session files, config).
		"-v", hostHome+":/home/agent:rw"+ways.Gives,
		"--workdir", cwd,
	)
	runArgs = append(append(append(runArgs, noLabels...), asDaemon(r.engine)...), agentNetwork()...)
	for i, m := range mounts {
		from, flags := toHostPath(m.From), ":"+m.Mode
		if i == 0 && m.Mode != "ro" {
			// Working repo — read/write. What gives it to the user of the container changes the owner of all in it. That is
			// SAFE on chepherd-managed workspace clones (under state-dir), FATAL on operator-owned host bind mounts (it fails
			// on foreign-owned files like shop/.git/index → container stuck in Created). Operator-hit 2026-06-02.
			flags = ":rw"
			if ownedTree(m.From, r.stateDir) {
				flags += ways.Gives
			}
		}
		runArgs = append(runArgs, "-v", from+":"+m.At+flags)
	}

	// #172 — per-agent PVC. Lives with the engine, as the container does.
	if pvcHandle := extractEnv(env, "CHEPHERD_PVC_HANDLE"); pvcHandle != "" {
		if _, err := inTime(append(r.engine.Command(), "volume", "inspect", pvcHandle)...); err != nil {
			_, _ = inTime(append(r.engine.Command(), "volume", "create", pvcHandle)...)
		}
		runArgs = append(runArgs, "-v", pvcHandle+":/workspace:rw"+ways.Gives)
	}

	// Per-agent secrets — mounted at /run/secrets so the entrypoint script
	// in the agent image can copy them into the agent's home (R4).
	if agentSecretsDir != "" {
		runArgs = append(runArgs, "-v", hostSecrets+":/run/secrets:ro"+ways.Gives)
		// #273 — log the actual bind-mount so the operator's bastion log
		// shows the host path being mapped into /run/secrets.
		fmt.Fprintf(os.Stderr, "[chepherd-spawn-mount] %s: -v %s:/run/secrets:ro%s\n", agentName, hostSecrets, ways.Gives)
	}

	// Mount MCP infrastructure: the session dir (contains .mcp.json), the
	// chepherd binary (run as subprocess by claude-code), and the Unix socket.
	// All three live at host paths that must be bind-mounted into the container.
	for _, mount := range mcpMounts(env) {
		runArgs = append(runArgs, "-v", mount)
	}

	// Names only: the values travel in the environment of its client (container_env.go).
	envFlags, command, clientEnv := containerEnv(agentName, env, argv, ways.Cuts)
	runArgs = append(runArgs, envFlags...)

	// Override HOME so claude-code writes to the mounted home dir.
	runArgs = append(runArgs, "-e", "HOME=/home/agent")
	runArgs = append(runArgs, "-e", agentTerm, "-e", agentColorTerm)
	// claude-code ships an "auto-updater" that runs `npm i -g
	// @anthropic-ai/claude-code` on every start. In chepherd's containerised
	// agents this is wrong on three counts: (1) the agent user (UID 1000) has
	// no write perms on /usr/lib/node_modules so it always fails; (2) the
	// container is ephemeral — any successful update would be lost next
	// spawn; (3) the canonical update path is bumping the chepherd-agent
	// image tag, not mutating a running container. Disable the noisy banner.
	runArgs = append(runArgs, "-e", "DISABLE_AUTOUPDATER=1")
	// Same trap for Copilot's CLI: it updates its
	// linux-x64 binary on start and hits EACCES on the root-owned
	// /usr/lib/node_modules — which DERAILS the agent (operator-observed
	// 2026-06-20: qa/copilot connected MCP but never called get_task, stuck on
	// the failed update). COPILOT_AUTO_UPDATE=false disables that self-update.
	runArgs = append(runArgs, "-e", "COPILOT_AUTO_UPDATE=false")
	// Second copilot startup-gate: on first launch in a not-yet-trusted folder
	// the CLI renders a blocking "Confirm folder trust" modal that ONLY listens
	// for ↑/↓/Enter/Esc/1/2/3. The injected [agenity-knock] marker + CR is
	// swallowed by that modal (the CR just dismisses it) so the knock never
	// reaches copilot as a prompt — agent shows "Session: 0 AIC used", never
	// calls get_task (operator-observed 2026-06-20). The bundle's trust gate is
	// `process.env.COPILOT_ALLOW_ALL === "true" || <folder in trustedFolders>`,
	// so COPILOT_ALLOW_ALL=true skips the modal outright (A/B-verified against
	// the real binary). This is copilot's analogue of claude-code's
	// permission-bypass; it also enables all tool/path/url permissions, the
	// intended full-autonomy posture for a sandboxed mesh agent (pairs with the
	// --allow-all-tools DefaultArg).
	runArgs = append(runArgs, "-e", "COPILOT_ALLOW_ALL=true")

	runArgs = append(runArgs, agentImage)
	runArgs = append(runArgs, command...)
	return runArgs, clientEnv
}

// StopContainer terminates + removes the sibling agent container.
// Best-effort: a container that's already gone is not an error. We
// run `stop --time 5` followed by `rm -f` so an
// already-stopped-but-not-removed container still gets cleaned up.
//
// #258 — Before this PR, Runtime.Stop only closed the PTY; the
// `run --rm` cleanup didn't fire reliably (operator counted
// 19 zombies). Explicit stop+rm here is the source of truth.
func (r *Containers) StopContainer(name string) error { return r.stopWithin(name, 5) }

// stopWithin gives the agent this many seconds between SIGTERM and SIGKILL.
func (r *Containers) stopWithin(name string, seconds int) error {
	full := containerNamePrefix(r.instanceUUID) + name
	engine := r.engine.Command()
	// An engine that hangs does not hold up whoever ends an agent, nor a start of Agenity (starts_here.go).
	call := func(limit time.Duration, args ...string) (string, error) {
		ctx, end := context.WithTimeout(context.Background(), limit)
		defer end()
		cmd := exec.CommandContext(ctx, engine[0], slices.Concat(engine[1:], args)...)
		cmd.WaitDelay = time.Second // what it started may hold the output open
		// Ctrl-C goes to every program of the terminal. Who presses it again while Agenity ends its
		// agents would end this one, and the containers would go on.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		out, err := cmd.CombinedOutput()
		if ctx.Err() != nil {
			err = places.ErrNoReply
		}
		return strings.TrimSpace(string(out)), err
	}
	gone := func(said string) bool {
		said = strings.ToLower(said)
		return strings.Contains(said, "no such container") || strings.Contains(said, "not found")
	}
	// #258 reopen + #272 — `[chepherd-stop]` in front of every line, so that one word finds the
	// whole Stop chain (Runtime.Stop entry → StopContainer call → stop/rm shell-outs).
	say := func(format string, args ...any) {
		fmt.Fprintf(os.Stderr, "[chepherd-stop] %s: %s "+format+"\n", append([]any{name, engine[0]}, args...)...)
	}
	say("stops %s", full)
	// "no such container" is the only benign case — anything else
	// is the operator's stuck-stop bug surfacing. Don't fail the
	// chain (rm -f below will retry), but DO log.
	if said, err := call(time.Duration(seconds)*time.Second+places.Replies, "stop", "--time", strconv.Itoa(seconds), full); err == nil {
		say("stop ok (%s)", said)
	} else if gone(said) {
		say("stop: already gone")
	} else {
		say("stop FAILED: %v (%s)", err, said)
	}
	said, err := call(places.Replies, "rm", "-f", full)
	if err != nil && !gone(said) {
		say("rm -f FAILED: %v (%s)", err, said)
		return fmt.Errorf("%s rm %s: %w (%s)", engine[0], full, err, said)
	}
	say("rm -f ok (%s)", said)
	return nil
}

// ListAgentContainers returns the names of all containers of this Agenity's agents. Includes BOTH running + exited so
// the orphan cleanup helper can reap exited shells too. Empty list
// when no agents exist; error only when its engine does not say it.
func (r *Containers) ListAgentContainers() ([]string, error) {
	// #270 — filter on the instance-scoped prefix so a second
	// chepherd binary on the same host can't see/reap our agents,
	// and we don't see/reap theirs. Pre-#270 containers with the
	// unscoped `chepherd-agent-<slug>` shape are intentionally NOT
	// matched here — they age out via natural operator churn and
	// the migration cost is operator-side `rm -f` of the
	// pre-fix containers (documented in the #270 PR body).
	args := append(r.engine.Command(), "ps", "-a", "--filter", "name="+containerNamePrefix(r.instanceUUID), "--format", "{{.Names}}")
	out, err := inTime(args...)
	if err != nil {
		return nil, err
	}
	return strings.Fields(out), nil
}

// ProbeContainerRunning checks whether the named agent container is
// actually running after a spawn. See ContainerRuntime.ProbeContainerRunning.
func (r *Containers) ProbeContainerRunning(name string) (bool, string, error) {
	full := containerNamePrefix(r.instanceUUID) + name
	out, err := inTime(append(r.engine.Command(), "inspect", full,
		"--format", "{{.State.Status}}\t{{.State.Error}}")...)
	if err != nil {
		return false, "", err // it does not know the container
	}
	status, ociErr, _ := strings.Cut(strings.TrimSpace(out), "\t")
	return strings.TrimSpace(status) == "running", strings.TrimSpace(ociErr), nil
}

// ─── BareExec ────────────────────────────────────────────────────────────────

// BareExecRuntime runs a program directly beside Agenity — no isolation.
// Used where no engine starts containers on this computer: for Agenity itself, and for
// agents only where whoever runs the installation has said so (apart.Only).
type BareExecRuntime struct {
	Why string // there is no container from this computer, and what to do
}

func (r *BareExecRuntime) Name() string { return "bare" }
func (r *BareExecRuntime) AgentHomeDir(agentName, stateDir string) (string, error) {
	// On bare exec, use the real host home — no isolation.
	return os.UserHomeDir()
}
func (r *BareExecRuntime) SpawnArgs(agentName, agentHomeDir, agentSecretsDir, cwd string, mounts []Mount, argv []string, env []string) ([]string, []string) {
	return argv, append(stripEnv(env, "TERM", "COLORTERM"), agentTerm, agentColorTerm)
}

// BareExec has no container — Runtime.Stop's PTY close is sufficient.
func (r *BareExecRuntime) StopContainer(name string) error                    { return nil }
func (r *BareExecRuntime) ListAgentContainers() ([]string, error)             { return nil, nil }
func (r *BareExecRuntime) ProbeContainerRunning(string) (bool, string, error) { return true, "", nil }

// #270 — BareExec doesn't manage containers; the UUID is accepted and
// silently ignored to satisfy the interface.
func (r *BareExecRuntime) SetInstanceUUID(string) {}

// ─── helpers ─────────────────────────────────────────────────────────────────

// mcpMounts returns the `-v host:container:mode` strings needed to give a
// container access to chepherd's MCP infrastructure. How it reaches the
// tool server is decided in agent_network.go. These it needs in any case:
//   - CHEPHERD_MCP_CONFIG  → the session dir containing .mcp.json (ro)
//   - the chepherd binary  → looked up via os.Executable (ro), so the
//     agent's stdio→WS bridge subprocess can launch
//
// Paths that don't exist are silently skipped.
func mcpMounts(env []string) []string {
	envMap := make(map[string]string, len(env))
	for _, e := range env {
		if k, v, ok := strings.Cut(e, "="); ok {
			envMap[k] = v
		}
	}

	var mounts []string

	// Session dir containing the .mcp.json file. Source path must be
	// host-visible (toHostPath translates /home/chepherd/.local/state/
	// → CHEPHERD_HOST_STATE_DIR for sibling-container spawn).
	if cfgPath := envMap["CHEPHERD_MCP_CONFIG"]; cfgPath != "" {
		sessDir := filepath.Dir(cfgPath)
		if _, err := os.Stat(sessDir); err == nil {
			mounts = append(mounts, toHostPath(sessDir)+":"+sessDir+":ro")
		}
	}

	// Chepherd binary — claude-code spawns it as an MCP subprocess.
	// Two modes:
	//   - Dev (chepherd on host): bind-mount the executable into the
	//     agent so the agent's `chepherd mcp` subprocess can launch.
	//   - Containerised (host socket present): the executable lives
	//     inside the chepherd container's filesystem — NOT visible to
	//     the engine of the computer. Skip the mount; the chepherd-agent
	//     image ships its own /usr/local/bin/chepherd binary (built
	//     by Dockerfile.agent) so the MCP bridge launches from the
	//     image's copy. So it does on a Mac, whose programs do not
	//     run in a container.
	if exe := mountedProgram(); exe != "" {
		mounts = append(mounts, exe+":"+exe+":ro")
	}

	return mounts
}

// ownedTree says whether all in the folder that an agent works in can get another owner.
// So it is when it lies in the workspaces/ tree of the state folder
// (safe to recursive-chown), or when it is the sign-in of a Claude account
// for one of Claude Code's own commands. Both are paths as the daemon
// sees them, and a link in cwd that leads out of the tree counts. Every other folder is
// the operator's own, where that would fail on
// foreign-owned files (e.g. another user's git checkout in the same
// repos parent) and leave the container in Created status forever.
func ownedTree(cwd, stateDir string) bool {
	real, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return false
	}
	for _, ours := range []string{"workspaces", accountsFolder} {
		tree, err := filepath.EvalSymlinks(filepath.Join(stateDir, ours))
		if err != nil {
			continue
		}
		if rel, err := filepath.Rel(tree, real); err == nil && rel != "." && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}

// hostOAuthCredsPath is the sign-in that the person has on this machine, or "".
func hostOAuthCredsPath(spec signInFile) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	p := filepath.Join(home, spec.File)
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}
