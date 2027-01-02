// cmd/run.go — `chepherd run` v0.9.2 single canonical entrypoint.
//
// chepherd run wires the integrated control plane: runtime spawn-
// lifecycle + shepherd intelligence + persistence layer + A2A
// endpoint + MCP HTTP. The legacy `chepherd daemon` + `chepherd
// shadow` cobra verbs (tmux-based Python-supervisor parity paths)
// were retired in #208 — chepherd v0.9.2 has one canonical CLI
// entry per docs/V0.9.2-ARCHITECTURE.md.
//
// `chepherd run` stays in the foreground until somebody ends it.
//
// Usage:
//
//	chepherd run                          # default: no agent
//	chepherd run --no-shepherd=false      # with the shepherd
//	chepherd run --agent qwen-code        # use qwen-code as default agent
//	chepherd run --cwd ~/repos/myproject  # initial cwd for any session that omits it
package cmd

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // a day and a sprint end by the clock of the person, also where the computer knows no zones

	"github.com/spf13/cobra"

	"github.com/agenity-org/agenity/deploy"
	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/auth"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/buildings"
	"github.com/agenity-org/agenity/internal/codemap"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/federation"
	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/keychain"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/lessons"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/mcpserver"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/own"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/phones"
	"github.com/agenity-org/agenity/internal/profile"
	"github.com/agenity-org/agenity/internal/project"
	"github.com/agenity-org/agenity/internal/prompts"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/runtimehttp"
	"github.com/agenity-org/agenity/internal/scrummaster"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/telling"
	"github.com/agenity-org/agenity/internal/toolcalls"
	"github.com/agenity-org/agenity/internal/vault"
	"github.com/agenity-org/agenity/internal/wayout"
	"github.com/agenity-org/agenity/web"
)

var (
	runFlagAgent                    string
	runFlagCwd                      string
	runFlagTrustCwd                 bool
	runFlagNoShepherd               bool
	runFlagStateDir                 string
	runFlagListen                   string
	runFlagWebDir                   string
	runFlagMCPListen                string
	runFlagFederationRegistryURL    string // #225 row C1 — hosted peer registry
	runFlagFederationPublicURL      string // #225 row C1 — this chepherd's public URL for announcements
	runFlagFederationOutboundBearer string // #225 §DoD walk — retired in #471 Wave D5; flag retained as a no-op for back-compat; FederatedDeliverer moved to runner side in Wave R
	runFlagFederationMTLS           bool   // #487 Wave T3 — enforce mTLS on cross-org federation traffic
	runFlagFederationOrgID          string // #487 Wave T3 — this daemon's org identifier (CN on its cert)
	runFlagFederationListen         string // #527 Wave T3.1 — federation-facing mTLS HTTP listener address (separate from dashboard listener)
	runFlagKeychainBackend          string // #322 H6.1 — keychain backend (default = auto)
	runFlagOpenBaoAddr              string // #322 H6.1 — OpenBao server URL
	runFlagOpenBaoTokenFile         string // #322 H6.1 — OpenBao auth token file
	runFlagScrumMasterName          string // #225 row F4 — name for the auto-spawned Scrum Master (back-compat default: "shepherd")
	runFlagHubURL                   string // the hub over which other Agenities join the projects of this one
	runFlagDirectListen             string // where phones and other Agenities come straight in, and nobody else
	runFlagDirectAddress            string // and the address under which they reach that
	runFlagImages                   deploy.Images
	runFlagItself                   bool   // docs/adr/0019
	runFlagComeBack                 bool   // #769 — agents that ran come back at the next start
	runFlagReconnectAfter           string // how long a terminal of the page stays open
	runFlagPublicURL                string // where people open the page
	runFlagInvitation               string // of a project that somebody else leads: the page asks about it
	runFlagOrgID                    string // #672 — this daemon's org identity on the hub (X-Chepherd-Org)
)

var runCmd = &cobra.Command{
	Use:   "run",
	Short: "Start Agenity in the foreground",
	Long: `'agenity run' starts Agenity and stays in the foreground. It prints the address
of the dashboard, or how to get the dashboard when there is none, and the file
with the sign-in token. Ctrl-C ends Agenity and its agents, and so does closing
the terminal. The agents that ran come back at the next start.

The first start has no agent. Agents are started in the dashboard. With
--no-shepherd=false it also starts the shepherd, an agent that watches the
others in the "default" tribe.

agenity run is the single entrypoint — it integrates
runtime, shepherd tier, persistence layer, A2A endpoint, and MCP HTTP into
one process per docs/V0.9.2-ARCHITECTURE.md.`,
	RunE: runRunCmd,
}

func init() {
	runCmd.Flags().StringVar(&runFlagAgent, "agent", "claude-code", "default agent CLI slug (claude-code, qwen-code, aider, ...)")
	runCmd.Flags().StringVar(&runFlagCwd, "cwd", "", "folder of the default shepherd (default: current); when it is named, agents may start others in it")
	runCmd.Flags().BoolVar(&runFlagTrustCwd, "trust-cwd", false, "you trust the repository in --cwd: its settings may start programs, and say where agents send their requests")
	runCmd.Flags().BoolVar(&runFlagNoShepherd, "no-shepherd", true, "skip the default shepherd (4-eyes off); use --no-shepherd=false to enable")
	runCmd.Flags().StringVar(&runFlagStateDir, "state-dir", "", "runtime state dir (default: ~/.local/state/chepherd-v05)")
	runCmd.Flags().BoolVar(&runFlagItself, "itself", !slices.Contains([]string{"false", "0", "no", "off"}, strings.ToLower(os.Getenv("CHEPHERD_ITSELF"))),
		"run Agenity itself as an agent that you speak with above all projects; with =false you speak with the leads only (default from $AGENITY_ITSELF)")
	runCmd.Flags().BoolVar(&runFlagComeBack, "agents-come-back", !slices.Contains([]string{"false", "0", "no", "off"}, strings.ToLower(os.Getenv("CHEPHERD_AGENTS_COME_BACK"))),
		"start the agents again that ran when Agenity ended, with their conversation; with =false they are shown and a person starts them (default from $AGENITY_AGENTS_COME_BACK)")
	runCmd.Flags().StringVar(&runFlagPublicURL, "public-url", os.Getenv("CHEPHERD_PUBLIC_URL"),
		"the address at which people open Agenity, such as https://agents.example.com; a sign-in at a Git server comes back to it, and without it there is none (default from $AGENITY_PUBLIC_URL)")
	runCmd.Flags().StringVar(&runFlagReconnectAfter, "reconnect-after", cmp.Or(os.Getenv("CHEPHERD_RECONNECT_AFTER"), "15m"),
		"how long a terminal or a stream of the dashboard stays open, for example 5m; then the dashboard connects again, and a sign-in gate in front of Agenity is asked again (default from $AGENITY_RECONNECT_AFTER)")
	runCmd.Flags().Bool("headless", false, "changes nothing: Agenity always runs like this (accepted because services and images pass it)")
	runCmd.Flags().StringVar(&runFlagListen, "listen", "127.0.0.1:8080", "HTTP/WS listen addr (set to '' to disable; for web/mobile clients)")
	runCmd.Flags().StringVar(&runFlagWebDir, "web-dir", "", "folder with a built dashboard, to serve instead of the one in the program")
	runCmd.Flags().StringVar(&runFlagMCPListen, "mcp-listen", "", "MCP HTTP/WS listen addr (default: $CHEPHERD_MCP_LISTEN or "+mcpserver.DefaultListenAddr+")")
	// #225 row C1 — federation peer registry. Empty string disables;
	// when set, this chepherd announces itself + polls for peers + caches
	// each peer's agent-card via AgentCardRepository. PublicURL is what
	// peers will use to reach us (defaults to listen addr; override for
	// reverse-proxy + DNS-name setups).
	// #652 — default to $CHEPHERD_FEDERATION_REGISTRY_URL so operators
	// can enable federation via container env without editing the flag
	// list. The explicit flag still wins.
	runCmd.Flags().StringVar(&runFlagFederationRegistryURL, "federation-registry-url",
		os.Getenv("CHEPHERD_FEDERATION_REGISTRY_URL"),
		"hosted peer registry URL (empty = disabled; default from $CHEPHERD_FEDERATION_REGISTRY_URL). Peer discovery POSTs /announce + GETs /peers here.")
	runCmd.Flags().StringVar(&runFlagKeychainBackend, "keychain-backend", "",
		"explicit keychain backend (empty = auto-select per platform: macos | secret-tool | file). Set to 'openbao' to use OpenBao HA backend.")
	runCmd.Flags().StringVar(&runFlagOpenBaoAddr, "openbao-addr", "",
		"OpenBao server URL (required when --keychain-backend=openbao).")
	runCmd.Flags().StringVar(&runFlagOpenBaoTokenFile, "openbao-token-file", "",
		"File path containing the OpenBao auth token (required when --keychain-backend=openbao).")
	runCmd.Flags().StringVar(&runFlagFederationPublicURL, "federation-public-url", "",
		"this Agenity's public URL announced to peers (default: derived from --listen).")
	runCmd.Flags().BoolVar(&runFlagFederationMTLS, "federation-mtls", false,
		"#487 Wave T3 — enforce mTLS on cross-org federation client + server traffic. When false (dev/test default) federation HTTP stays plaintext; when true the daemon mints / loads its own org cert from AuthSecretRepository + presents on every outbound + requires peer cert with chain-to-pinned-CA on every inbound.")
	runCmd.Flags().StringVar(&runFlagFederationOrgID, "federation-org-id", "",
		"#487 Wave T3 — this daemon's org identifier (used as CN on the federation leaf cert). Empty defaults to InstanceUUID + 'org-' prefix. Stable across restarts because the cert is persisted under AuthSecretRepository.")
	runCmd.Flags().StringVar(&runFlagFederationListen, "federation-listen", "",
		"#527 Wave T3.1 — federation-facing mTLS HTTP listener address (host:port). Empty disables the federation listener (cross-org peers fall back to the main dashboard listener, which is dashboard-shaped). When set + --federation-mtls=true the daemon binds a SECOND HTTP listener on this address with mTLS server config; the dashboard listener stays unchanged. Recommend `127.0.0.1:0` for tests + a public address for production cross-org deployments.")
	runCmd.Flags().StringVar(&runFlagFederationOutboundBearer, "federation-outbound-bearer", "",
		"shared bearer token sent on every cross-instance SendMessage POST (use B3 trust-list + ES256 JWT in production; this flag is the §DoD walk-friendly bootstrap path).")
	runCmd.Flags().StringVar(&runFlagScrumMasterName, "scrummaster-name", "shepherd",
		"name for the auto-spawned Scrum Master session (back-compat default: 'shepherd'; set to 'scrummaster' for canonical naming).")
	// The projects with other Agenities (internal/project). They come straight to --direct-address.
	// Without one nobody has to reach this Agenity from outside: both sides ask the hub.
	runCmd.Flags().StringVar(&runFlagHubURL, "hub-url", hubFromStart(),
		"The address of the hub over which other Agenities can join your projects when this one has no --direct-address, first from $AGENITY_HUB_URL. Nothing goes there before you invite somebody. With an empty address you can still join the projects of others: an invitation says where they are.")
	runCmd.Flags().StringVar(&runFlagDirectListen, "direct-listen", os.Getenv("CHEPHERD_DIRECT_LISTEN"),
		"Where your phones, the Agenities that you invite and the clusters that you connect come in when this one has an address of its own, such as :8083. Nothing else is answered there, and nobody else. Goes with --direct-address. First from $AGENITY_DIRECT_LISTEN.")
	runCmd.Flags().StringVar(&runFlagDirectAddress, "direct-address", os.Getenv("CHEPHERD_DIRECT_ADDRESS"),
		"The address under which they reach --direct-listen, such as https://agents.example.org. Without it they find this Agenity over the hub. First from $AGENITY_DIRECT_ADDRESS.")
	runCmd.Flags().StringVar(&runFlagImages.Agenity, "image", os.Getenv("CHEPHERD_IMAGE"),
		"The image of this Agenity, with a fixed tag or a digest. A cluster somewhere else that you connect fetches it, so it is one that such a cluster can fetch. Without it that of the release. First from $AGENITY_IMAGE.")
	runCmd.Flags().StringVar(&runFlagImages.Agents, "agent-image", os.Getenv("CHEPHERD_AGENT_IMAGE"),
		"The same for the image of the agents, in which the checks run there. First from $AGENITY_AGENT_IMAGE.")
	runCmd.Flags().StringVar(&runFlagInvitation, "invitation", os.Getenv("CHEPHERD_INVITATION"),
		"The link of an invitation to a project of somebody else. Once you have a subscription and a Git account connected, the page shows whose project it is, and you say yes or no. First from $AGENITY_INVITATION.")
	runCmd.Flags().StringVar(&runFlagOrgID, "org-id", os.Getenv("CHEPHERD_ORG_ID"),
		"The name of this Agenity for a hub that lets only some of them in (default from $CHEPHERD_ORG_ID)")
	rootCmd.AddCommand(runCmd)
}

// aTime reads a time such as 15m, of one second at least.
func aTime(text string) (time.Duration, error) {
	if d, err := time.ParseDuration(text); err == nil && d >= time.Second {
		return d, nil
	}
	return 0, fmt.Errorf("%q is no time of a second or more; one is for example 15m", text)
}

func runRunCmd(cmd *cobra.Command, args []string) error {
	// Whoever reads the output may go first, as tee does at Ctrl-C. Then a write
	// fails, but it does not end the program and leave the agents behind: the loop
	// at the end does that in order. Agents would inherit signal.Ignore.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)

	// #322 H6.1 — explicit keychain backend selection. When the
	// operator passes --keychain-backend=openbao, install the OpenBao
	// backend ahead of any subsystem that reads secrets via
	// keychain.{Set,Get,Delete}. Empty flag → default platform chain.
	if runFlagKeychainBackend == "openbao" {
		bao, err := keychain.NewOpenBaoBackendFromFlags(
			runFlagOpenBaoAddr, runFlagOpenBaoTokenFile, "secret")
		if err != nil {
			return fmt.Errorf("--keychain-backend=openbao: %w", err)
		}
		keychain.Install(bao)
	}

	publicURL, err := runtimehttp.PublicAddress(runFlagPublicURL)
	if err != nil {
		return fmt.Errorf("--public-url: %w", err)
	}
	reconnectAfter, err := aTime(runFlagReconnectAfter)
	if err != nil {
		return fmt.Errorf("--reconnect-after or AGENITY_RECONNECT_AFTER: %w", err)
	}

	stateDir := runFlagStateDir
	if stateDir == "" {
		stateDir = defaultStateDir()
	}
	cwd := runFlagCwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}

	prof := profile.Resolve()

	fmt.Printf("Agenity %s\n", Version)
	fmt.Printf("  state-dir: %s\n", stateDir)
	fmt.Printf("  agent:     %s\n", runFlagAgent)
	fmt.Printf("  cwd:       %s\n", cwd)
	fmt.Printf("  shepherd:  %v\n", !runFlagNoShepherd)
	fmt.Printf("  profile:   %s (spawner=%s auth=%s storage=%s tls=%s)\n\n",
		profileNameOrDefault(prof.Name), prof.Spawner, prof.AuthMode, prof.StorageType, prof.TLSMode)

	// v0.9.2 (#208): open SQLite persistence.Store + thread into Runtime so
	// the agent registry (and incrementally other state) is read/written
	// through the Repository contract from PR #209 rather than file-on-disk.
	// Store stays open for the lifetime of the chepherd process.
	// #674 — auto-create the state dir so sqlite can open chepherd.db on a
	// fresh host/dir instead of dying with "unable to open database file
	// (14)". MkdirAll is a no-op when the dir already exists.
	stateName, stateDir, err := runtime.StateFolder(stateDir)
	if err != nil {
		return err
	}
	unlock, err := runtime.LockState(stateDir)
	if err != nil {
		return err
	}
	defer unlock()
	if err := unreadable(); err != nil {
		fmt.Fprintf(os.Stderr, "warning: other programs of this user can read the memory of Agenity: %v\n", err)
	}
	if why := wayout.Unused(); why != "" {
		fmt.Fprintln(os.Stderr, "warning: "+why)
	}
	persistDB := filepath.Join(stateDir, "chepherd.db")
	store, err := sqlite.NewStore(context.Background(), persistDB)
	if err != nil {
		return fmt.Errorf("runtime: open persistence store %q: %w", persistDB, err)
	}
	defer func() { _ = store.Close() }()
	if self, err := os.Executable(); err == nil {
		runtime.TakeBackCommand = []string{self, takeBackCmd.Name()}
	}
	// Who may use the daemon is settled before anything listens, also when
	// --listen is empty: the tool server needs the same check. It comes after
	// the database: of two daemons started at once on a new folder one may end
	// there, and it must not have written a token that the other does not know.
	authProvider, authToken, err := setUpAuth(prof.AuthMode, stateDir)
	if err != nil {
		return err
	}
	rt, err := runtime.NewIn(stateName, stateDir, store)
	if err != nil {
		return fmt.Errorf("runtime: %w", err)
	}
	// Who the people are is settled before anything listens too: with an empty list the next one
	// who comes would get all that belongs to the first person.
	known, err := people.Open(stateDir, os.Getenv("CHEPHERD_FIRST_PERSON"))
	if err != nil {
		return fmt.Errorf("the people who use this Agenity: %w", err)
	}
	known.Limits = rt.Limit
	rt.KnowPeople(known)
	// Who may do what in which project, too: without the book all projects would be the first person's.
	book, err := rights.Open(context.Background(), store.ProjectPeople())
	if err != nil {
		return fmt.Errorf("who is in which project: %w", err)
	}
	book.Before = func(project string) bool { return isLeftOf(stateDir, store.Channels(), project) }
	book.Limits = rt.Limit
	book.KnowsPeople(known.IsHere)
	book.Awaits(known.Awaits)
	book.Strangers(known.ByOpenDoor, rt.AgentsBeside)
	rt.KnowRights(book)
	ruled, err := keepsRules(rt, store.Rules(), stateDir)
	if err != nil {
		return fmt.Errorf("the rules by which the agents work: %w", err)
	}
	ruleFiles := rulesInRepositories(rt, ruled, stateDir)
	if err := phoneDays(os.Getenv("CHEPHERD_PHONE_DAYS"), ruled); err != nil {
		return err
	}
	if runFlagCwd != "" {
		if err := rt.AllowFolder(runFlagCwd); err != nil {
			fmt.Fprintf(os.Stderr, "warn: --cwd: %v (agents start no others there)\n", err)
		}
	}
	if err := connectors.Here.Open(filepath.Join(stateDir, "connectors")); err != nil {
		return err
	}
	connectors.Here.Accounts(rt.KeyOf)
	connectors.Here.Limits(rt.Limit)
	mcpListen := cmp.Or(runFlagMCPListen, os.Getenv("CHEPHERD_MCP_LISTEN"), mcpserver.DefaultListenAddr)
	far, room, err := runElsewhere(rt, stateDir, mcpListen)
	if err != nil {
		return fmt.Errorf("the way to agents on other computers: %w", err)
	}
	// #769 — before anything listens: nobody can take the name of an agent that
	// comes back.
	loadErr := rt.LoadAgents(context.Background(), runFlagComeBack)
	if loadErr != nil {
		msg := fmt.Sprintf("the agents and teams of before cannot be read: %v. Agenity starts none, also no shepherd, and changes nothing of what is saved. "+
			"What you start or change now is lost at the next start. Start Agenity again when it can be read", loadErr)
		fmt.Fprintf(os.Stderr, "warn: %s\n", msg)
		rt.RecordEvent(runtime.Event{Kind: "agent_not_saved", Actor: "runtime", Body: msg})
	}
	for _, was := range known.IDsOf(known.First()) { // also when the program ended while they became it
		rt.IsFirstNow(was)
		readGoesWith(stateDir, was, "")
	}
	for _, one := range known.List() {
		for _, was := range known.IDsOf(one.ID) {
			if was != one.ID && one.ID != known.First() {
				rt.IsNow(was, one.ID)
			}
		}
	}
	if loadErr == nil {
		textsOfProjects(rt, ruled)
		if err := book.FromBefore(rt.Orderers()); err != nil {
			return fmt.Errorf("the people of the projects from before: %w", err)
		}
	}
	known.Hears(func(c people.Change) {
		fmt.Fprintln(os.Stderr, "[people] "+c.Text)
		rt.RecordEvent(runtime.Event{Kind: "first_person", Actor: "runtime", Body: c.Text})
		if c.Now != "" { // they were here twice. What they have read stands under the ID that stays
			if c.Now == known.First() {
				c.Now = ""
			}
			rt.IsNow(c.Was, c.Now)
			if mine := rt.Own(); mine != nil {
				settles(mine, known)
			}
			return
		}
		rt.WasFirst(c.Left)
		rt.IsFirstNow(c.Was)
		if c.Left != "" {
			readGoesWith(stateDir, "", c.Left)
		}
		if c.Was != "" {
			readGoesWith(stateDir, c.Was, "")
		}
		if mine := rt.Own(); mine != nil { // else it is not open yet, and settles then
			settles(mine, known)
		}
	})
	if runFlagTrustCwd { // after LoadAgents, which trusts the folders of earlier versions
		if err := rt.TrustFolder(cwd); err != nil {
			fmt.Fprintf(os.Stderr, "warn: --trust-cwd: %v\n", err)
		}
	}
	// #270 — surface the instance UUID in the boot banner so operators
	// can confirm two chepherd binaries have distinct fingerprints +
	// won't cross-kill each other's agents at startup.
	fmt.Printf("  instance:  %s (#270 — derived from state-dir abs path)\n\n", rt.InstanceUUID())
	// #725: a map of the code is drawn for each new agent, here and not in its container, and the agent asks it over MCP. Nobody waits for it.
	// Which tool draws it is chosen for the project (docs/adr/0096).
	maps := &codemap.Maps{StateDir: rt.StateDir(), Room: rt.MemoryLeft, Tell: func(says string) {
		rt.RecordEvent(runtime.Event{Kind: "code_map_missing", Actor: "runtime", Body: says})
	}}
	before := "" // an earlier version drew with the tool that is part of the image
	if here := codemap.Built.IDs(); len(here) > 0 {
		before = here[0]
	}
	if err := maps.CleanUp(before, func(tool string) bool { _, is := connectors.Here.Get(tool); return is }); err != nil {
		fmt.Fprintf(os.Stderr, "[code map] what earlier builds left: %v\n", err)
	}
	builds, endBuilds := context.WithCancel(context.Background())
	defer maps.Wait()
	defer endBuilds()
	// drawMap does nothing where nobody draws a map. why is for the log, and the agent hears it when it asks.
	drawMap := func(name, cwd string) {
		_, info := rt.Get(name)
		if info == nil {
			return
		}
		tool, err := rt.MapTool(info.Team)
		if err != nil {
			return
		}
		if _, err := tool.Tool.Version(); err != nil {
			return
		}
		of := maps.By(tool)
		f, err := rt.OpenGraphFolder(cwd)
		if err == nil {
			defer f.Files.Close()
			err = of.Draw(builds, f)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "[code map] %s: none was drawn: %v\n", name, err)
			return
		}
		fmt.Fprintf(os.Stderr, "[code map] %s: it lies at %s\n", name, of.GraphPath(f.Path))
	}
	rt.AddSpawnHook(func(_ *session.Session, name string) {
		if _, info := rt.Get(name); info != nil && info.Cwd != "" && !info.NoMap {
			go drawMap(name, info.Cwd)
		}
	})
	// #273 — verify the chepherd-agent:latest image's entrypoint script
	// matches what this binary expects. Loud warning + rebuild
	// instructions on mismatch. Best-effort — boot does NOT block on
	// the check so dev builds without -X ldflags + bastions without
	// podman still proceed normally.
	runtime.VerifyAgentEntrypointSHA(rt.ContainerRuntime())
	// #592 — keyring quota preflight: warn loudly if the Linux kernel
	// keyring is near or over the per-user limit. OCI runtimes need
	// keyring slots for setns/newuidmap; exhaustion causes containers to
	// silently stay in "configured" state with a forever-silent PTY.
	if kr := runtime.KeyringPreflight(); kr != nil {
		if kr.Exceeded {
			fmt.Fprintf(os.Stderr,
				"[chepherd-keyring] ⚠ KEYRING QUOTA EXHAUSTED (uid=%d used=%d max=%d) — "+
					"new agent containers will silently fail to start. "+
					"Run: sudo keyctl clear @u  OR  loginctl kill-session <session> to free slots.\n",
				kr.UID, kr.Used, kr.MaxKeys)
		} else if kr.Warning {
			fmt.Fprintf(os.Stderr,
				"[chepherd-keyring] keyring quota at %d/%d (uid=%d) — approaching limit, "+
					"spawning many agents may cause container start failures (#592).\n",
				kr.Used, kr.MaxKeys, kr.UID)
		}
	}
	// #258 — reap orphan sibling agent containers BEFORE the HTTP
	// surface comes up. #270 — the listing is now instance-scoped so
	// a parallel chepherd binary on the same host has its own pool +
	// can't be cross-killed by this reap pass.
	_ = rt.ReapOrphanContainers()
	// #393 P2 — log orphan session-row count on boot. An "orphan" is
	// a persisted SessionStore row whose name has no live runtime
	// entry (typically: agent died between chepherd restarts, or the
	// row was abandoned). Loud number in the boot banner so operators
	// notice without having to scroll the dashboard. Set
	// CHEPHERD_CLEANUP_ORPHANS_ON_START=true to also delete them
	// automatically — useful for CI/test harnesses + operators who
	// want a clean slate on every bounce. Defaults to log-only so
	// existing operators aren't surprised by data loss on first
	// upgrade.
	if store != nil {
		ctx := context.Background()
		if ids, err := store.Sessions().List(ctx); err == nil {
			var orphans []string
			for _, name := range ids {
				if sess, _ := rt.Get(name); sess == nil {
					orphans = append(orphans, name)
				}
			}
			if len(orphans) > 0 {
				fmt.Printf("[chepherd-boot] %d orphan session-row(s) in store (no live container)\n", len(orphans))
				if os.Getenv("CHEPHERD_CLEANUP_ORPHANS_ON_START") == "true" {
					var deleted int
					for _, name := range orphans {
						if err := store.Sessions().Delete(ctx, name); err == nil {
							deleted++
						}
					}
					fmt.Printf("[chepherd-boot] auto-cleaned %d orphan row(s) (CHEPHERD_CLEANUP_ORPHANS_ON_START=true)\n", deleted)
				} else {
					fmt.Printf("[chepherd-boot]   → click 'Clean up orphans' in dashboard sessions pane, OR set CHEPHERD_CLEANUP_ORPHANS_ON_START=true to auto-clean at boot\n")
				}
			}
		}
	}
	// v0.9.2 (#208): internal/messagebus/relay.go (337 LOC + 4 Runtime
	// SessionRegistry methods) deleted in this sub-branch. A2A
	// SendMessage supersedes the regex @-line PTY relay entirely;
	// cross-agent conversation now goes through the A2A JSON-RPC
	// endpoint or the agenity.send_to_session shim (which itself
	// translates onto A2A SendMessage via the Deliverer wired below).

	// MCP server on HTTP/WebSocket — `chepherd mcp` subprocess (used by
	// agents) dials this endpoint and proxies JSON-RPC over the WS. One
	// server per runtime. Works on local Podman and multi-cluster K8s
	// without any code change. Closes #124.
	// #614 — wire A2ADeliverer into MCP server so agenity.send_to_session
	// routes messages into the target session's PTY. The Wave D5 (#471)
	// comment that "retired" this was wrong: agents call send_to_session
	// via MCP and there is no other path for them; the "use runner A2A
	// directly" migration note only applies to external HTTP callers, not
	// to in-session MCP tool calls. TaskStore enables task persistence.
	daemonDeliverer := runtime.NewA2ADeliverer(rt)
	daemonDeliverer.SetTaskStore(store.Tasks(), "daemon")
	daemonDeliverer.OnMessage(runtimehttp.RememberMembers(rt, store.Channels()))
	rt.OnAnswer(runtimehttp.KeepAnswers(rt, store.Channels()))
	rt.OnSent(daemonDeliverer.SentSince)
	rt.OnStartedAgain(daemonDeliverer.SendMissed)
	var mcpSrv *mcpserver.Server
	var rounds *delivery.Rounds
	var calls *toolcalls.Calls
	rt.KeepWork(runtime.WorkHooks{Talked: daemonDeliverer.Talked, Message: daemonDeliverer.Message, Told: runtimehttp.ToldPerson(store.Channels()), Tickets: board.Now(stateDir), Tell: daemonDeliverer.TellToGoOn,
		Once: daemonDeliverer.TellOnce, Page: func(ctx context.Context, name string, t runtime.Ticket, back string) string {
			return mcpSrv.Page(ctx, name, t, back)
		}, Tries: func(name string) bool { return rounds != nil && rounds.TriesNow(name) },
		Calls: func(name string) bool { return calls != nil && calls.Runs(name) }})
	rt.TalkOverACP(runtime.Spoken{
		Log:   store.Conversations(),
		Again: daemonDeliverer.Again,
		Person: func(m a2a.Message) error {
			_, err := daemonDeliverer.Deliver(context.Background(), m)
			return err
		},
	})
	mcpSrv = mcpserver.NewWithDeliverer(rt, daemonDeliverer)
	mcpSrv.SetTaskStore(store.Tasks())
	mcpSrv.Maps, mcpSrv.DrawMap = maps, drawMap
	callers, endCallers := context.WithCancel(context.Background())
	defer endCallers()
	clusters, err := openBuildings(callers, stateDir, runFlagDirectAddress, publicURL, runFlagHubURL, runFlagOrgID, runFlagImages)
	if err != nil {
		return fmt.Errorf("the clusters that call this Agenity: %w", err)
	}
	clusters.Takes(buildings.ForAgents, func(c net.Conn) { _ = far.Serve(c) })
	rounds = openRounds(rt, daemonDeliverer.TellToGoOn, clusters.Buildings, stateDir, mcpListen, runFlagListen, runFlagDirectListen)
	if rounds != nil {
		limitsOfRounds(rounds, ruled)
		mcpSrv.Rounds, mcpSrv.Tries = rounds, rounds
		clusters.Takes(buildings.ForBoxes, rounds.Serve)
		adapters := &delivery.Adapters{Boxes: delivery.StepBoxes{Rounds: rounds}, Limits: rt.Limit}
		connectors.Here.Boxes(adapters)
		defer adapters.Close()
	}
	teller := &telling.Teller{Store: store.Tellings(), Shelf: connectors.Here, Project: rt.ProjectAt, Uses: func(project, connector string) bool { return rt.Rules().Uses(project, connector) },
		Home: homeOf(publicURL, runFlagListen)} // docs/adr/0086
	defer tells(teller)()
	scribe := board.NewScribe(stateDir, ledger.Telling(store.Ledger(), telling.Hears(connectors.Here), connectors.Here.TellsFor, teller.News), rt.Holding)
	scribe.Limits, scribe.TakesFlow = rt.LimitAt, func(ctx context.Context, repo string, hours int) error {
		if project := rt.ProjectAt(repo); project != "" {
			return ruled.TakesLimits(ctx, project, map[limits.ID]int{limits.SprintHours: hours})
		}
		return fmt.Errorf("nobody works at %s now", repo)
	}
	rt.KeepLog(scribe.Log()) // before anybody works
	keepsPlans(scribe, store.Plans(), rt)
	keepsBrakes(rt, daemonDeliverer.TellToGoOn, scribe, rounds)
	keepsReaders(rt, daemonDeliverer.TellToGoOn, scribe, rounds)
	if err := rt.KeepHistory(history.Book{Store: store.History()}); err != nil {
		fmt.Fprintf(os.Stderr, "warning: what agents do is not kept: %v\n", err)
	}
	mcpSrv.Scribe = scribe
	keys := stepKeys{rt: rt, stateDir: stateDir, mounted: os.Getenv("CHEPHERD_STEP_KEYS")} // AGENITY_STEP_KEYS
	rt.KeepsFromAgents(keys.kept)
	rt.KeepsFromAgents(keys.keptOfPeople(known))
	withKeys := openSteps(rt, rounds, &keys, daemonDeliverer.TellToGoOn, known, clusters.Buildings, stateDir, authToken != "" || prof.AuthMode != "none", writesReleases(scribe, rounds))
	if withKeys != nil {
		mcpSrv.Steps, mcpSrv.StepFile = withKeys, rounds.FileOnMain
	}
	calls = &toolcalls.Calls{Rt: rt, Shelf: connectors.Here, Tell: daemonDeliverer.TellWaiting, Off: toolsOff(authToken != "" || prof.AuthMode != "none")} // docs/adr/0086
	mcpSrv.Calls = calls
	mine := own.Open(stateDir, own.Places(stateDir, os.Getenv("CHEPHERD_OWN_SECRET_FILE"), func(folder string) bool { return runtime.EndsWithContainer(folder, stateDir) })) // docs/adr/0042
	if n, err := mine.TakeIn(filepath.Join(stateDir, "kept-for-me"), runtime.RepoAddress, known.WhoIs); err != nil {
		fmt.Fprintf(os.Stderr, "[own] of what the person had kept, %d moved in, and the rest stays where it was: %v\n", n, err)
	}
	settles(mine, known) // also when the program ended while somebody became the first person
	rt.KeepOwn(mine)
	librarian := board.NewLibrarian(stateDir) // docs/adr/0036
	remembers := memory.Options{Store: store.Memory(), Mirror: rt.Mirror, Server: librarian.Server, Starts: runtime.BuiltInGitStarts, AskTickets: scribe.Soon, Scans: scanFiles(stateDir, rt)}
	connectStores(&remembers, stateDir)
	knows := memory.New(remembers)
	librarian.Memory, scribe.Librarian, mcpSrv.Memory = knows, librarian, knows
	reposHere := rt.ReposHere
	if loadErr != nil { // then it looks as if nobody was in any of them
		reposHere = nil
	}
	automated := openAutomations(store.Automations(), rt, stateDir, daemonDeliverer.TellToGoOn, daemonDeliverer.SentSince, known, newProjectEvents(scribe.Log(), rounds, librarian, rt.LimitAt), reposHere)
	mcpSrv.Automations = automated
	knows.Behind(sources.Closed{}) // until the keys to the sources are there, see documentsElsewhere
	mcpSrv.Readers, mcpSrv.Opens = runtimehttp.ReadersOf(rt, known), runtimehttp.OpensFor(rt, known)
	learned := lessons.New(lessons.Options{Limits: rt.LimitAt, Store: store.Memory(), Memory: knows, Put: board.Puts(stateDir), Remove: board.Removes(stateDir), NeedsPull: board.NeedsPull, Tell: daemonDeliverer.TellToGoOn})
	mcpSrv.Lessons = learned
	if runFlagInvitation != "" {
		if err := project.CheckInvitation(runFlagInvitation); err != nil {
			return fmt.Errorf("--invitation: %w", err)
		}
	}
	front, err := frontAt(runFlagDirectListen, runFlagDirectAddress)
	if err != nil {
		return err
	}
	projects, err := openProjects(rt, daemonDeliverer, store.Tasks(), stateDir, runFlagHubURL, runFlagOrgID, front, runFlagDirectAddress)
	if err != nil {
		return err
	}
	mcpSrv.SetProjects(projects)
	mcpSrv.SetAuthToken(authToken) // of the person; each agent has a credential of its own
	mcpSrv.Line = far
	go far.ServeHome(rt.Home(mcpSrv.Handler()))
	if err := mcpSrv.StartHTTP(mcpListen); err != nil {
		return fmt.Errorf("mcp server: %w", err)
	}
	// #595 — propagate the actual MCP listen addr into Runtime so
	// writeMCPConfig's .mcp.json `url` derives the correct port +
	// hostname for the deployment topology instead of hardcoding
	// `ws://chepherd:9090/mcp/ws` (which only works in the canonical
	// chepherd-net + container-pod deploy, NOT host-direct).
	rt.SetMCPListenAddr(mcpListen)
	if err := rt.ShareTools(mcpSrv.AddHTTPListener); err != nil {
		fmt.Fprintf(os.Stderr, "warning: no agent can start: %v\n", err)
	}

	// v0.9.2 (#208): wire the shepherd tier. Constructs ScrumMaster from
	// the same persistence.Store the runtime uses; attaches via
	// Runtime.WithShepherd so RecordEvent broadcasts reach Observe;
	// kicks off the periodic tick loop in a goroutine bound to the
	// process-lifetime context so ctrl-C cleanly shuts it down.
	shepCfg := scrummaster.Config{JudgeCfg: scrummaster.DefaultJudgeConfig()}
	shep := scrummaster.NewWithStore(store, shepCfg)
	rt.WithShepherd(shep)
	shepCtx, shepCancel := context.WithCancel(context.Background())
	defer shepCancel()
	go func() {
		if err := shep.Run(shepCtx); err != nil && err != context.Canceled {
			fmt.Fprintf(os.Stderr, "shepherd Run: %v\n", err)
		}
	}()
	go rt.FollowUse(shepCtx)
	if loadErr == nil { // else all agents would look as if they had ended
		go rt.FollowSteps(shepCtx)
	}
	if loadErr == nil { // else no project would be there
		go ruleFiles.Run(shepCtx)
	}
	go librarian.Work(shepCtx)
	go knows.Fill(shepCtx)
	fmt.Printf("✓ MCP server (HTTP/WS) listening on http://%s/mcp/ws\n", mcpListen)

	// HTTP/WS server — for web (chepherd-rc-web), mobile (rc-ios/android),
	// and remote-TUI clients. Disabled when --listen "".
	var httpSrv *http.Server
	var above *runtimehttp.Server
	forClusters := func(*http.ServeMux) {}
	if runFlagListen != "" {
		rs := runtimehttp.New(rt)
		if runFlagItself {
			above = rs
		}
		rs.Dashboard = web.Dashboard()
		if runFlagWebDir != "" {
			rs.Dashboard = os.DirFS(runFlagWebDir)
		}
		rs.Profile = &prof
		rs.ReconnectAfter = reconnectAfter
		rs.PublicURL = publicURL
		rs.Telling = teller
		rs.Clusters = clusters
		forClusters = func(mux *http.ServeMux) { rs.ForClusters(mux) }
		rs.AgentCardStore = store.AgentCards()
		rs.TaskStore = store.Tasks()
		rs.SessionStore = store.Sessions()
		rs.ChannelStore = store.Channels() // #657 epic #654 — Team Transcript
		rs.Scribe = scribe
		rs.Memory, rs.Lessons = knows, learned
		rs.RuleFiles = ruleFiles
		rs.Automations, rs.AutomationSecrets = automated, keychain.Active()
		rs.Deliverer = daemonDeliverer // transcript POST fan-out → agent knocks (operator-fix 2026-06-02)
		// #469 Wave D3 — wire the RBAC grant store + the production
		// GrantCheck that consults it. The mint endpoint (#468 Wave D2)
		// goes from "stub allow-all" to "real grant-gated" the moment
		// these two lines run.
		rs.GrantStore = store.Grants()
		// #489 Wave AU2 — wire the audit-event store for daemon-side
		// persistence + the GET /api/v1/audit/events query endpoint.
		// DaemonOrgID defaults to "default" in dev; production should
		// set CHEPHERD_DAEMON_ORG_ID env (or equivalent flag in a
		// follow-up) — until then daemon-internal traffic + cross-org
		// federation peers all share the same partition.
		rs.AuditEventStore = store.AuditEvents()
		rs.DaemonOrgID = os.Getenv("CHEPHERD_DAEMON_ORG_ID")
		// #557 Wave F8.1 — Server.OrgID is the iss claim on cross-org
		// JWTs minted via /api/v1/federation/jwt. Reuses the existing
		// --federation-org-id flag (T3 #487) so a single org identifier
		// drives both the mTLS cert CN AND the JWT issuer. Empty
		// disables the federation mint endpoint (returns 503).
		rs.HubURL = runFlagHubURL // #693 — surfaced in /healthz federation block
		rs.Projects = projects
		if rounds != nil {
			rs.Rounds = rounds
			scribe.Outside = rounds.Outside
			rs.NewProject = func(ctx context.Context, address string) { rounds.NewProject(ctx, runtime.RepoAddress(address)) }
		}
		rs.People = known
		book.Tells(rs.HasLess)
		known.ComesBack(rs.AreBack)
		if withKeys != nil {
			rs.Steps, rs.StepWork, rs.MountedKeys = withKeys, rounds, keys.names
		}
		rs.Company, _ = authProvider.(*auth.OIDCProvider)

		if connected, err := phones.New(phones.Options{Dir: stateDir, Hub: runFlagHubURL, Home: runFlagOrgID, Address: runFlagDirectAddress, Front: front}); err != nil {
			fmt.Fprintf(os.Stderr, "warning: no phone can talk to this Agenity: %v\n", err)
		} else {
			rs.Phones = connected
			defer connected.Close()
			go connected.Serve(rs.ForPhones())
			go rs.RingPhones(shepCtx)
		}
		if missing := rs.NobodyFirst(); missing != "" {
			fmt.Fprintln(os.Stderr, "warning: "+missing)
		}
		if loadErr == nil { // else all agents would look as if they were gone
			go rs.KeepsForYou(shepCtx)
		}
		rs.Invitation = runFlagInvitation
		rs.OrgID = runFlagFederationOrgID
		if rs.OrgID == "" {
			rs.OrgID = os.Getenv("CHEPHERD_ORG_ID")
		}
		rs.GrantCheck = runtimehttp.PersistenceGrantCheck(
			store.Grants(),
			func(sid string) (string, bool) {
				if rt == nil {
					return "", false
				}
				for _, info := range rt.List() {
					if info.ID == sid || info.Name == sid {
						return info.Team, info.Team != ""
					}
				}
				return "", false
			},
		)

		// #225 row C1 — federation peer registry. Boot Federation when
		// `--federation-registry-url` is set; cmd/run.go derives the
		// announce-URL from --listen if --federation-public-url wasn't
		// passed. The Federation runs in a goroutine for the chepherd
		// process lifetime; ctx cancellation on SIGTERM stops it
		// cleanly + flushes any in-flight fetches.
		if runFlagFederationRegistryURL != "" {
			selfURL := runFlagFederationPublicURL
			if selfURL == "" {
				selfURL = "http://" + runFlagListen
			}
			fed := federation.New(store.AgentCards())
			// #487 Wave T3 + #527 Wave T3.1 — wire mTLS onto Federation
			// outbound paths. T3 wired Federation.HTTPClient (agent-card
			// fetches). T3.1 ALSO wires the HostedRegistryDiscoverer +
			// FederatedDeliverer transports so EVERY outbound federation
			// HTTP call presents this daemon's leaf cert + verifies the
			// peer's against pinned CAs.
			var mtlsClient *http.Client
			if runFlagFederationMTLS {
				orgID := runFlagFederationOrgID
				if orgID == "" {
					orgID = "org-" + rt.InstanceUUID()
				}
				mtls, err := federation.LoadOrCreateMTLS(context.Background(), store.AuthSecrets(), orgID)
				if err != nil {
					fmt.Fprintf(os.Stderr, "warn: federation mTLS: %v (falling back to plaintext)\n", err)
				} else {
					mtlsClient = &http.Client{
						Timeout:   10 * time.Second,
						Transport: &http.Transport{TLSClientConfig: federation.BuildClientTLSConfig(mtls)},
					}
					fed.HTTPClient = mtlsClient
					rs.FederationMTLS = mtls
					fmt.Printf("✓ Federation mTLS active (org=%s, %d pinned CAs)\n",
						mtls.OrgID, len(mtls.PinnedCAs.Subjects()))
				}
			}
			// HostedRegistryDiscoverer's outbound HTTP also flows
			// cross-org — share the mTLS transport when wired.
			discoverer := &federation.HostedRegistryDiscoverer{
				RegistryURL: runFlagFederationRegistryURL,
				SelfSID:     rt.InstanceUUID(),
				SelfURL:     selfURL,
			}
			if mtlsClient != nil {
				discoverer.HTTPClient = mtlsClient
			}
			fed.Register(discoverer)
			fedCtx, fedCancel := context.WithCancel(context.Background())
			defer fedCancel()
			go fed.Run(fedCtx)
			fmt.Printf("✓ Federation peer discovery via %s (announce as %s)\n",
				runFlagFederationRegistryURL, selfURL)
			rs.Federation = fed
		}

		roomCtx, roomCancel := context.WithCancel(context.Background())
		defer roomCancel()
		opens := sync.OnceFunc(func() { go room.keep(roomCtx) })
		places := func() {
			rt.PlacesElsewhere(farPlaces(rt, mcpListen))
			if room != nil && callsOverHub() {
				opens()
			}
		}
		connectors.Here.Tells(places)
		places()

		// #466 Wave R5 — DAEMON DE-A2A CUTOVER. The A2A surface
		// (/jsonrpc + /.well-known/agent-card.json + /a2a/stream/) is
		// now hosted INSIDE each chepherd-runner process at
		// /a2a/<sid>/jsonrpc per V0.9.2-ARCHITECTURE §5 #3 + §22.
		// Peers discover the per-runner endpoint via daemon's Wave D1
		// directory (GET /api/v1/agents/) — daemon is now pure
		// registry + auth (D2 JWT mint) + RBAC (D3 grants) + JWKS
		// (T2) + audit.
		//
		// Historical: pre-Wave-R the daemon mounted A2A method bodies,
		// FederatedDeliverer, StreamBroker, PushConfigStore wiring,
		// MakeStreamingHandler, rs.A2ACard/A2ARouter/StreamBroker
		// here. All moved into chepherd-runner via R1-R4 (#504 #463
		// #464 #465) and the daemon-side /jsonrpc was retired via
		// R5 410-Gone (#466). D5 (#471) removed the residual
		// a2aDeliverer holder line that R5 left behind for the MCP
		// shim — the shim now degrades gracefully via mcpserver.New.
		// #505 Wave T2 — daemon-owned ES256 KeyStore with rotation +
		// overlap window. Supersedes the single-key LoadOrCreateES256
		// path. The store migrates the legacy "a2a-es256-priv" row on
		// first boot so existing instances upgrade without losing the
		// in-flight token verification capability.
		//
		// Failure is non-fatal — when persistence is unreachable, JWKS
		// stays unmounted and JWT mint reports 503 (same posture as
		// the pre-T2 ES256-disabled path).
		if ks, err := auth.LoadOrCreateKeyStore(context.Background(), store.AuthSecrets(), 0); err != nil {
			fmt.Fprintf(os.Stderr, "warn: es256 keystore: %v (JWKS endpoint disabled)\n", err)
		} else {
			rs.KeyStore = ks
			// Populate the legacy fields so any code path that still
			// reads them (test fixtures, BareExec smoke) keeps
			// functioning. The canonical sources are KeyStore.JWKS()
			// for the JWKS endpoint and KeyStore.Sign for JWT mint.
			if jwks, jerr := ks.JWKS(); jerr == nil {
				rs.JWKSBody = jwks
			}
			if active, aerr := ks.Active(); aerr == nil {
				if priv, perr := active.Priv(); perr == nil {
					rs.ES256Priv = priv
				}
			}
			fmt.Printf("✓ ES256 KeyStore loaded; JWKS public at /.well-known/jwks.json (#505 Wave T2)\n")
		}
		// Vault — open (or create) in the state directory
		if vlt, err := vault.Open(filepath.Join(stateDir, "vault.json")); err != nil {
			fmt.Fprintf(os.Stderr, "warn: vault: %v (credential vault disabled)\n", err)
		} else {
			rs.Vault = vlt
			keys.vault.Store(vlt)
			// The agents get their keys from it.
			rt.SetVault(newRuntimeVaultAdapter(vlt))
			if lie, err := documentsElsewhere(shepCtx, store, vlt, knows, known, rt); err != nil {
				fmt.Fprintf(os.Stderr, "warn: documents that lie elsewhere: %v (nothing can be connected)\n", err)
			} else {
				rs.Sources = lie
				go lie.Follow(shepCtx)
			}
		}
		rs.Auth = authProvider
		rs.AuthToken = authToken
		defer openSignIn(rs, known, rs.Vault, stateDir, homeOf(publicURL, runFlagListen))()
		defer openThere(rs, rs.Vault, homeOf(publicURL, runFlagListen))()
		hs, err := rs.ServeOn(runFlagListen)
		if err != nil {
			return fmt.Errorf("http server: %w", err)
		}
		httpSrv = hs
		fmt.Printf("✓ HTTP/WS server listening on http://%s (web/mobile clients)\n", runFlagListen)
		// #527 Wave T3.1 — federation-facing mTLS listener. Separate
		// bind so cross-org peers terminate mTLS at the dedicated
		// surface while the dashboard listener stays plain TLS
		// (browsers can't present client certs). The handler is the
		// same runtimehttp mux — every API exposed to dashboards is
		// ALSO reachable to mTLS-verified peers; access control
		// (D3 grants, A4 extended card) applies orthogonally.
		if runFlagFederationListen != "" && rs.FederationMTLS != nil {
			fedAddr, fedSrv, err := startFederationListener(runFlagFederationListen, rs)
			if err != nil {
				fmt.Fprintf(os.Stderr, "warn: federation listener: %v (cross-org inbound disabled)\n", err)
			} else {
				fmt.Printf("✓ Federation mTLS listener on https://%s (cross-org peers)\n", fedAddr)
				defer fedSrv.Close()
			}
		}
	}
	// They look into the vault, which is there only now.
	if withKeys != nil {
		go withKeys.Run(shepCtx)
		go tellsLater(shepCtx, withKeys, stepWorld{rt: rt, tell: daemonDeliverer.TellToGoOn, steps: &withKeys, stateDir: stateDir})
	}
	go calls.Opens(shepCtx)
	go rt.FollowClaudeAccounts(shepCtx)
	go rt.FollowShifts(shepCtx)

	if err := comeStraight(shepCtx, runFlagDirectListen, front, forClusters); err != nil {
		return err
	}

	// From here on there are agents, and whoever ends the program ends them too.
	stop, ends := make(chan os.Signal, 1), []os.Signal{syscall.SIGINT, syscall.SIGTERM}
	if !signal.Ignored(syscall.SIGHUP) { // under nohup it outlives its terminal
		ends = append(ends, syscall.SIGHUP)
	}
	signal.Notify(stop, ends...)
	rt.StartVoice()
	rt.KeepSkillsMeasured()
	// These two ask the Git servers. The built-in one tells when it stands, and until then nobody asks it.
	runtime.OnBuiltInGit(func() {
		go func() { // of which repository a clone is, the server itself may have to say
			for _, repo := range rt.TicketRepos() {
				if runtime.IsBuiltInGit(repo) {
					scribe.Soon(repo)
				}
			}
			knows.Soon()
		}()
	})
	rt.StartBuiltInGit(false)
	go scribe.Follow(shepCtx, rt.TicketRepos)
	go knows.Follow(shepCtx, rt.TicketRepos)
	go knows.ReadScans(shepCtx, rt.TicketRepos)
	for _, note := range rt.EnvironmentNotes() { // before the first agent has what they are about
		fmt.Fprintln(os.Stderr, "note: "+note)
	}

	// Zero workers by default — the operator opens the dashboard and
	// spawns what they want. ONE shepherd is auto-spawned to watch the
	// "default" tribe so 4-eyes coverage is on by default; pass
	// --no-shepherd to opt out (or stop it from the dashboard).
	_ = prompts.Worker // exposed via runtimehttp for explicit worker spawns w/ default prompt
	if !runFlagNoShepherd {
		rt.ShepherdLoop(runFlagScrumMasterName, func(sess *session.Session) { watchAgents(rt, sess) })
	}
	if !runFlagNoShepherd && loadErr == nil && !rt.ComesBack(runFlagScrumMasterName) {
		_, shepSess, err := rt.Spawn(runtime.SpawnSpec{
			Name:         runFlagScrumMasterName,
			AgentSlug:    runFlagAgent,
			Team:         "default",
			Role:         runtime.RoleShepherd,
			Cwd:          cwd,
			ByPerson:     runFlagCwd != "", // else nobody has named the folder
			SystemPrompt: prompts.ScrumMaster,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "warn: default shepherd failed (continuing): %v\n", err)
		} else {
			fmt.Println("✓ Default shepherd spawned (4-eyes on; --no-shepherd to opt out)")
			// Boot the shepherd: answer its first questions + kick off its
			// watch loop with an initial mission prompt. Without this the
			// shepherd just sits at "Yes, I trust this folder" forever
			// because Claude TUI is reactive — no operator means no input.
			go bootstrapShepherd(rt, shepSess)
		}
	}
	fmt.Println("\n" + whereToGo(runFlagListen, runFlagWebDir, web.Dashboard() != nil))
	if authToken != "" {
		fmt.Printf("Sign-in token: in the file %s\n", filepath.Join(stateDir, "auth.printed"))
	}

	// #769 — the agents that ran come back one after another. By now the tokens and
	// accounts they need can be read, and the tool server answers them.
	if above != nil { // before the agents: they write to it
		mcpSrv.SetItself(above.Above())
		above.AnswersInstead = mcpSrv.AnswersInstead
		go above.KeepItself(shepCtx)
	}
	rt.KeepProofs(scribe.Unproven)
	rt.KeepDone(scribe.NotDone)
	automationsOver := make(chan struct{})
	go func() {
		defer close(automationsOver)
		if automated != nil {
			automated.Work(shepCtx)
		}
	}()
	dealer := board.NewDealer(scribe, knows, board.AtTheTable{Runtime: rt})
	rt.KeepSizes(dealer.Returned)
	go dealer.Work(shepCtx, rt.TicketRepos)
	rt.KeepReviews(scribe.ToReview)
	go scribe.KeepSprints(shepCtx, rt.TicketRepos)
	go scribe.KeepPlans(shepCtx, rt.TicketRepos)
	rt.HoldMethod(shepCtx, board.Covers(stateDir))
	if rounds != nil {
		go rounds.Run(shepCtx)
	}
	if runFlagComeBack {
		go rt.BringBack(shepCtx)
	} else {
		go rt.TellsWhoWaits(shepCtx)
	}
	if loadErr == nil { // else nobody knows whose they are
		rt.TidyPlaces()
	}

	shutdown := func() {
		fmt.Println("\nShutting down...")
		shepCancel()
		endBuilds() // before the agents: whoever ends the daemon may not wait for all of them
		if httpSrv != nil {
			_ = httpSrv.Close()
		}
		rt.EndClaudeLogins()
		if projects != nil {
			projects.Close()
		}
		<-automationsOver // each run is noted as one that begins again
		mcpSrv.Stop()
		rt.BookUse()
		// They stay wanted, and come back at the next start. One that ignores SIGTERM, as a
		// shell does, takes 5 seconds, with docker 6 (stopContainer), and its container
		// would go on if this left before. scripts/stop.sh waits for 20.
		rt.Shutdown(15 * time.Second)
		far.Close()
	}

	leave := "Press Ctrl-C to stop Agenity and its agents."
	if runFlagComeBack {
		leave += " The agents come back at the next start."
	}
	fmt.Println(leave)
	heartbeat := time.NewTicker(30 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-stop:
			shutdown()
			return nil
		case <-heartbeat.C:
			// Nobody reads the output any more, as after the end of `ssh machine agenity
			// run`. Agents must not go on where nobody sees them.
			if _, err := fmt.Printf("[%s] alive sessions: %d\n", time.Now().UTC().Format("15:04:05"), len(rt.List())); errors.Is(err, syscall.EPIPE) {
				shutdown()
				return errors.New("nobody reads the output any more")
			}
		}
	}
}

// isLeftOf says whether something of a project of this name is still here from a version that did not write down whose it is:
// what was said in it, or its files. In doubt it does.
func isLeftOf(stateDir string, talks persistence.ChannelRepository, project string) bool {
	all, err := talks.List(context.Background())
	if err != nil || slices.ContainsFunc(all, func(talk *persistence.Channel) bool { return talk.Name == "#"+project }) {
		return true
	}
	_, err = os.Lstat(filepath.Join(stateDir, "teams", project))
	return !errors.Is(err, os.ErrNotExist)
}

// settles puts what each person has said for themselves under the ID that they have now.
func readGoesWith(stateDir, from, to string) {
	if err := runtimehttp.ReadGoesWith(stateDir, from, to); err != nil {
		fmt.Fprintf(os.Stderr, "[people] what somebody has read cannot go with them: %v\n", err)
	}
}

func settles(mine *own.Own, known *people.People) {
	ids := []string{""}
	for _, one := range known.List() {
		ids = append(ids, known.IDsOf(one.ID)...)
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	if err := mine.Settles(ids, known.WhoIs); err != nil {
		fmt.Fprintf(os.Stderr, "[own] what somebody has here lies still under the ID that they had before, and nobody else reads it: %v\n", err)
	}
	gone, err := mine.Cleans(ids)
	if gone > 0 {
		fmt.Fprintf(os.Stderr, "[own] %d of the sentences that were noted looked like a password or a key, and are gone\n", gone)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[own] whether a password is noted could not be looked at everywhere: %v\n", err)
	}
}

func defaultStateDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "chepherd-v05")
}

// setUpAuth returns the sign-in of the mode and the token to ask for. An error
// must end the start: a daemon that cannot check its callers does not serve.
// The token is empty in the mode "none", and in "oidc", where only the sign-in of the
// company counts.
func setUpAuth(mode, stateDir string) (auth.AuthProvider, string, error) {
	_, err := os.Stat(filepath.Join(stateDir, "auth.secret"))
	first := errors.Is(err, os.ErrNotExist) // each version writes it at its first start
	ap, err := auth.New(mode, stateDir)
	if err != nil {
		return nil, "", err
	}
	switch p := ap.(type) {
	case auth.NoneProvider:
		fmt.Fprintln(os.Stderr, "warning: CHEPHERD_AUTH_MODE=none: Agenity checks nobody who comes to the dashboard. Whoever reaches its port "+
			"controls the agents and everything they can reach, and all of them are one and the same person. Keep it to yourself, or behind a sign-in gate. "+
			"With AGENITY_AUTH_MODE=oidc Agenity checks what the gate says and tells people apart. An agent can reach that port behind the gate.")
		return p, "", nil
	case *auth.OIDCProvider:
		fmt.Printf("✓ People sign in with their company, and Agenity checks each sign-in itself\n")
		return p, "", nil
	case *auth.LocalProvider:
		token, err := operatorToken(p, filepath.Join(stateDir, "auth.printed"), first)
		if err != nil {
			return nil, "", fmt.Errorf("auth: sign-in token: %w", err)
		}
		fmt.Printf("✓ Auth provider: %s\n", p.Mode())
		return p, token, nil
	default:
		return nil, "", fmt.Errorf("auth: the mode %q gives the daemon nothing to check", ap.Mode())
	}
}

// operatorToken reads the person's token, and issues one when the file holds none.
// The same token is used at every start. It does not expire: it is replaced by
// deleting the file and starting again.
//
// Versions before the agents had credentials of their own gave this token to every
// agent and wrote it into their settings. So the first start of a version that does
// not replaces it, once. The file auth.renewed says that no agent has had the token.
// Whoever went back to an earlier version in between has the file and agents that
// have the token, so the settings of the agents are looked at too.
// first is the first start of any version on this folder: a token that is there
// then was put there by a person, and stays.
func operatorToken(lp *auth.LocalProvider, path string, first bool) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	old, renewed := strings.TrimSpace(string(b)), filepath.Join(filepath.Dir(path), "auth.renewed")
	stays := old != "" && !runtime.AnAgentHas(old, filepath.Dir(path))
	if _, err := os.Stat(renewed); err == nil && stays {
		return old, nil
	} else if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	noted := func(err error) {
		if err != nil {
			fmt.Fprintf(os.Stderr, "\nwarning: %v. Without the empty file %s the next start replaces the sign-in token once more.\n\n", err, renewed)
		}
	}
	if first && stays {
		noted(os.WriteFile(renewed, nil, 0o600))
		fmt.Printf("\n  The sign-in token is the one that was in %s before this first start.\n"+
			"  If agents of an earlier version have had it somewhere else, put another one there.\n\n", path)
		return old, nil
	}
	token, err := lp.IssueBootstrapToken(context.Background(), "operator", 0)
	if err != nil {
		return "", err
	}
	// Both files are written beside their places first: a full disk must not take the
	// old token away. The one that says it was done comes last: a start that ends in
	// between replaces the token once more.
	file := path
	if target, err := filepath.EvalSymlinks(path); err == nil {
		file = target // a person who has it elsewhere, with a link here, finds the new one there
	}
	err = os.WriteFile(file+".new", []byte(token), 0o600)
	if err == nil {
		err = os.WriteFile(renewed+".new", nil, 0o600)
	}
	if err == nil {
		err = os.Rename(file+".new", file)
	}
	if err != nil && old != "" {
		fmt.Fprintf(os.Stderr, "\nwarning: the sign-in token in %s must be replaced, because earlier versions gave it to every agent, and Agenity cannot do it: %v.\n"+
			"It goes on opening everything until you do one of these and start Agenity again:\n"+
			"  - Let Agenity write the file and its folder, or delete the file. The start then makes a new token.\n"+
			"  - Put a token there that no agent has had, and create the empty file %s.\n\n", path, err, renewed)
		return old, nil
	} else if err != nil {
		return "", err
	}
	noted(os.Rename(renewed+".new", renewed))
	if old != "" {
		fmt.Printf("\n  The sign-in token is a new one: earlier versions gave the old one to every agent.\n"+
			"  Sign in once more with the one in %s, and give it to your own tools that use Agenity.\n\n", path)
		return token, nil
	}
	fmt.Printf("\n  Bootstrap token (operator):\n  %s\n\n"+
		"  It does not expire. To replace it, delete %s and restart Agenity.\n\n", token, path)
	return token, nil
}

func profileNameOrDefault(n string) string {
	if n == "" {
		return "(auto)"
	}
	return n
}

// runtimeVaultAdapter adapts *vault.Vault to runtime.VaultProvider — the
// runtime package can't import vault directly without an import cycle, so
// we adapt at the cmd layer.
type runtimeVaultAdapter struct{ v *vault.Vault }

func newRuntimeVaultAdapter(v *vault.Vault) *runtimeVaultAdapter { return &runtimeVaultAdapter{v: v} }

func (a *runtimeVaultAdapter) ListByProvider(provider string) []runtime.VaultCredMeta {
	if provider == vault.StepKey || vault.OfSignIn(provider) { // no agent gets one, whoever asks for it here
		return nil
	}
	src := a.v.ForUse(provider)
	out := make([]runtime.VaultCredMeta, len(src))
	for i, c := range src {
		out[i] = runtime.VaultCredMeta{
			ID: c.ID, Provider: c.Provider, ProviderLabel: c.ProviderLabel,
			Label: c.Label, EnvVar: c.EnvVar,
		}
	}
	return out
}

func (a *runtimeVaultAdapter) GetValue(id string, to connectors.To) (string, error) {
	if a.v.IsStepKey(id) || a.v.IsSignInKey(id) {
		return "", errors.New("this is no key for an agent, and none gets it")
	}
	return a.v.GetValue(id, to)
}

func (a *runtimeVaultAdapter) IsOneOf(provider, value string) bool {
	return a.v.IsOneOf(provider, value)
}

func (a *runtimeVaultAdapter) Delete(id string) error { return a.v.Delete(id) }

// phoneDays reads for how many days a phone counts after the last sign-in of its person with the company. It is what the installation
// brings for that limit, and a person can set another one.
func phoneDays(set string, book *rules.Book) error {
	if set == "" {
		return nil
	}
	days, err := strconv.Atoi(set)
	if err != nil || days < 1 || days > 90 {
		return fmt.Errorf("AGENITY_PHONE_DAYS is %q. It has to be a number of days from 1 to 90: for so long a phone goes on after its person has signed in with the company", set)
	}
	book.Ships(limits.PhoneLasts, days*24)
	return nil
}

// bootstrapShepherd brings a freshly-spawned shepherd session into its
// watch cycle: answer the first questions of claude-code + send a mission
// prompt + then poke it on every spawn event AND on a regular tick so
// it actually runs list/read_pane periodically rather than going idle.
//
// Claude's TUI is reactive — without these pokes the shepherd would sit
// at the trust prompt and then at an empty input line indefinitely,
// which is exactly the symptom the operator reported on #79.
func bootstrapShepherd(rt *runtime.Runtime, sess *session.Session) {
	if !rt.AwaitStart(sess, runFlagScrumMasterName) {
		return
	}
	time.Sleep(5 * time.Second) // for its tool servers
	// Kick off the watch cycle.
	const kickoff = "Begin the tick loop from your system brief. For every non-paused worker, call agenity.list then agenity.read_pane(name, 60), then agenity.set_scorecard(name, G, V, F, E, D, note) with the 5-axis evaluation AND agenity.record_verdict(name, verdict, message). Use baseline scores of 5/5/5/5/5 with note 'first observation; baseline scores' for any worker you haven't observed before. Each tick poke means: re-list, re-read, re-score, re-verdict every worker."
	rt.Poke(sess, kickoff)
	sess.Tell()
	watchAgents(rt, sess)
}

// watchAgents pokes a shepherd that knows its task.
func watchAgents(rt *runtime.Runtime, sess *session.Session) {
	// Event-driven: every new spawn (other than shepherd itself) triggers
	// an immediate sweep so the operator sees shepherd react in real time.
	rt.AddSpawnHook(func(_ *session.Session, name string) {
		if _, info := rt.Get(name); name == runFlagScrumMasterName || info != nil && info.CameBack {
			return
		}
		// Give the new agent ~3s to print its initial pane content so
		// the Scrum Master's read_pane has something to actually observe.
		go func(n string) {
			time.Sleep(3 * time.Second)
			live, _ := rt.Get(runFlagScrumMasterName)
			if live == nil || live != sess {
				return
			}
			rt.Poke(sess, "A new session was just spawned: '"+n+"'. Do an immediate agenity.list + agenity.read_pane('"+n+"', 40) to see what it's doing, then report one short status line via agenity.alert_human with kind=progress.")
		}(name)
	})

	// Periodic baseline tick — 60s. Catches drift between explicit spawn
	// events (e.g. an existing agent that's been silent or stuck).
	// Anti-rot: after maxTicks the shepherd is retired and a fresh one
	// is spawned with anchored summary of the previous shepherd's state.
	const maxTicksBeforeRefresh = 50
	tickCount := 0
	tick := time.NewTicker(60 * time.Second)
	defer tick.Stop()
	for range tick.C {
		live, _ := rt.Get(runFlagScrumMasterName)
		if live == nil || live != sess {
			return
		}
		tickCount++
		if tickCount >= maxTicksBeforeRefresh {
			// Anti-rot: fresh shepherd. Capture the current shepherd's
			// pane as the anchored handoff summary, then retire it +
			// spawn replacement. The MCP socket + dashboard see no
			// discontinuity — same name, same membership, same role.
			rt.RecordEvent(runtime.Event{
				Kind: "shepherd_refresh", Actor: "runtime",
				Body: "shepherd hit tick limit (50); refreshing for anti-rot",
			})
			rt.Poke(sess, "FINAL TICK before refresh: write a 5-line summary of the current state of your watch (workers + their latest scorecard + any open coaching threads + open questions) via agenity.record_event(kind='shepherd_handoff', body='<summary>'). I'll spawn a replacement shepherd in 10s with this summary as its boot context.")
			time.Sleep(15 * time.Second)
			// Respawn (skip cycle; new bootstrapShepherd starts its own loop)
			_, newSess, err := rt.ReplaceShepherd(runFlagScrumMasterName, sess)
			if err == nil {
				go bootstrapShepherd(rt, newSess)
			}
			return
		}
		rt.Poke(sess, "Tick: agenity.list + read_pane each non-paused worker. Then agenity.set_scorecard + agenity.record_verdict for each — update scores based on what changed since last tick. Stay quiet unless alert_human is needed.")
	}
}
