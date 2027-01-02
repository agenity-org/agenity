package cmd

import (
	"cmp"
	"context"
	"fmt"
	"github.com/gorilla/websocket"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/agenity-org/agenity/internal/apart"
	"github.com/agenity-org/agenity/internal/places"
	agentruntime "github.com/agenity-org/agenity/internal/runtime"
	stylepkg "github.com/agenity-org/agenity/internal/style"
)

var (
	doctorInstall bool
	doctorMCP     bool
)

var doctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Verify prerequisites and surface install hints (or auto-install with --install)",
	Long: `Checks what Agenity depends on:

  - git  (for the repositories that agents work in)
  - claude (Claude Code CLI, and whether somebody is signed in to it on this machine)
  - the agent image, with what starts containers here: whether it is there and of this version,
    and whether agents in containers reach Agenity's tools

It also finds the service that 'agenity init' of an older version left behind.

Without --install: shows missing tools + the platform-appropriate install command.
With --install: prompts for confirmation per missing tool, then runs the install.

Never auto-elevates with sudo silently; user-space installs are preferred where
possible.`,
	RunE: runDoctor,
}

func init() {
	rootCmd.AddCommand(doctorCmd)
	doctorCmd.Flags().BoolVar(&doctorInstall, "install", false,
		"Auto-install missing tools with per-tool confirmation")
	doctorCmd.Flags().BoolVar(&doctorMCP, "mcp", false,
		"Diagnose MCP transport from inside an agent container (#414): env vars, DNS, TCP, WS handshake, initialize roundtrip")
}

type checkResult struct {
	name    string
	ok      bool
	version string
	install string
	hint    string
}

func runDoctor(cmd *cobra.Command, args []string) error {
	if doctorMCP {
		return runDoctorMCP()
	}
	checks := []checkResult{
		checkBinary("git", "--version", installCmdFor("git")),
		checkClaudeAndCreds(),
	}
	if c, ok := checkAgentImage(); ok {
		checks = append(checks, c)
	}
	if engine, err := agentruntime.CheckTools(defaultStateDir()); err != nil {
		checks = append(checks, checkResult{name: "Agenity's tools for agents", hint: "a container of " + engine + " does not reach them: " + err.Error()})
	} else if engine != "" {
		checks = append(checks, checkResult{name: "Agenity's tools for agents", ok: true, version: "a container of " + engine + " reaches them"})
	}
	if c, found := checkOldService(); found {
		checks = append(checks, c)
	}

	// Print human-readable summary.
	fmt.Println()
	for _, c := range checks {
		mark := stylepkg.Sprint(stylepkg.BandTrusted, "✓")
		if !c.ok {
			mark = stylepkg.Sprint(stylepkg.BandCrisis, "✗")
		}
		ver := c.version
		if ver == "" && c.ok {
			ver = "(ok)"
		}
		fmt.Printf("  %s %-30s  %s\n", mark, c.name,
			stylepkg.Sprint(stylepkg.Ambient, ver))
		if !c.ok {
			if c.install != "" {
				fmt.Printf("       %s  %s\n",
					stylepkg.Sprint(stylepkg.Primary, "install:"),
					stylepkg.Sprint(stylepkg.IssueRef, c.install))
			}
			if c.hint != "" {
				fmt.Printf("       %s  %s\n",
					stylepkg.Sprint(stylepkg.Primary, "hint:"),
					stylepkg.Sprint(stylepkg.Ambient, c.hint))
			}
		}
	}
	fmt.Println()

	// Count + summary.
	failed, canInstall := 0, false
	for _, c := range checks {
		if !c.ok {
			failed++
			canInstall = canInstall || c.install != ""
		}
	}
	if failed == 0 {
		fmt.Println(stylepkg.Sprint(stylepkg.BandTrusted, "  all checks passed."))
		return nil
	}
	fmt.Printf("  %s\n",
		stylepkg.Sprint(stylepkg.BandCrisis,
			fmt.Sprintf("%d of %d checks failed.", failed, len(checks))))

	if !canInstall {
		return nil
	}
	if !doctorInstall {
		fmt.Printf("\n  %s  %s\n\n",
			stylepkg.Sprint(stylepkg.Primary, "run with --install to auto-install (with per-tool confirmation):"),
			stylepkg.Sprint(stylepkg.IssueRef, "agenity doctor --install"))
		return nil
	}

	// --install: prompt + run.
	for _, c := range checks {
		if c.ok || c.install == "" {
			continue
		}
		fmt.Printf("\n%s  %s ?  [y/N]: ", c.install,
			stylepkg.Sprint(stylepkg.Primary, "run this command now"))
		var answer string
		_, _ = fmt.Scanln(&answer)
		if strings.ToLower(strings.TrimSpace(answer)) != "y" {
			fmt.Println(stylepkg.Sprint(stylepkg.Ambient, "  skipped."))
			continue
		}
		if err := runInstallCmd(c.install); err != nil {
			fmt.Printf("  %s %v\n", stylepkg.Sprint(stylepkg.BandCrisis, "install failed:"), err)
		} else {
			fmt.Println(stylepkg.Sprint(stylepkg.BandTrusted, "  installed."))
		}
	}
	return nil
}

// checkAgentImage says whether the agent image has to be built, for the first time or again. An
// image that is not there is no fault only in a cluster, where each agent has a Pod, and where the
// installation lets agents run without a container.
func checkAgentImage() (c checkResult, ok bool) {
	build := ""
	var names []string
	for _, e := range places.Engines() {
		names = append(names, e.Name)
		program, by := e.Command()[0], e.Ways().Build
		if _, err := exec.LookPath(program); err != nil {
			continue
		}
		build = cmp.Or(build, "Build it with `"+by+"` in a clone of the repository") // in the order in which Agenity asks them at its start
		out, err := exec.Command(program, "image", "inspect", "--format",
			`{{index .Config.Labels "org.agenity.claude-code"}}`, "chepherd-agent:latest").Output()
		if err != nil {
			continue
		}
		c := checkResult{name: "agent image", ok: true, version: "Claude Code " + strings.TrimSpace(string(out))}
		if v := strings.TrimSpace(string(out)); v == "" || v == "<no value>" {
			c.ok, c.version = false, ""
			c.hint = "it is from before 0.9.8: build it again with `" + by + "`, or agents lose their own Claude Code settings at each start"
		}
		return c, true
	}
	if !apart.Only() || places.InCluster() {
		return c, false
	}
	return checkResult{name: "agent image", hint: "each agent runs in a container of its own, and without the image none starts here. " +
		cmp.Or(build, "One of these is needed: "+strings.Join(names, ", ")+". Install it, build the image as the README says") + ", and start Agenity again"}, true
}

// oldService matches the service that `agenity init` wrote up to 0.9.9. It starts
// `shadow`, which is gone since 0.9.2. install.sh writes one of the same name,
// which starts `chepherd run` and is right.
var oldService = regexp.MustCompile(`(?m)^ExecStart=.*chepherd shadow$`)

// checkOldService finds that service and says how to remove it. It changes nothing.
func checkOldService() (c checkResult, found bool) {
	home, _ := os.UserHomeDir()
	file := filepath.Join(home, ".config", "systemd", "user", "chepherd.service")
	unit, err := os.ReadFile(file)
	if err != nil || !oldService.Match(unit) {
		return c, false
	}
	// `init` wrote it on a Mac too, where nothing ever starts it.
	hint := "its command is gone. Delete " + file
	if _, err := exec.LookPath("systemctl"); err == nil {
		hint = "its command is gone; if you enabled it, it fails and starts again every five seconds. Run `systemctl --user disable --now chepherd`, then delete " + file
	}
	return checkResult{name: "service of an older version", hint: hint}, true
}

func checkBinary(name, versionArg, install string) checkResult {
	path, err := exec.LookPath(name)
	if err != nil {
		return checkResult{name: name, ok: false, install: install}
	}
	out, _ := exec.Command(path, versionArg).CombinedOutput()
	ver := strings.SplitN(string(out), "\n", 2)[0]
	return checkResult{name: name, ok: true, version: ver}
}

func checkClaudeAndCreds() checkResult {
	bin := checkBinary("claude", "--version", installCmdFor("claude"))
	if !bin.ok {
		return bin
	}
	// It says itself whether somebody is signed in: exit 0 when so. Nobody else opens its file.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "claude", "auth", "status").Run(); err != nil {
		return checkResult{
			name: "claude, signed in",
			hint: "connect an account in the dashboard, or run `claude auth login` for the one of this machine",
		}
	}
	return checkResult{name: "claude, signed in", ok: true, version: bin.version}
}

// installCmdFor returns a platform-appropriate install command for `name`.
func installCmdFor(name string) string {
	switch runtime.GOOS {
	case "darwin":
		switch name {
		case "git":
			return "brew install git"
		case "claude":
			return "curl -fsSL https://claude.ai/install.sh | sh"
		}
	case "linux":
		switch name {
		case "git":
			return "sudo apt-get install -y git  # or dnf/pacman per distro"
		case "claude":
			return "npm install -g @anthropic-ai/claude-code  # or `curl -fsSL https://claude.ai/install.sh | sh`"
		}
	}
	return ""
}

func runInstallCmd(cmdStr string) error {
	c := exec.Command("sh", "-c", cmdStr)
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	return c.Run()
}

// runDoctorMCP diagnoses MCP transport from inside an agent container.
// Captures the data needed to root-cause #414 -32000 without operator
// having to grep its logs manually. Walks each layer of the
// connection chain + reports pass/fail with detail at each step.
func runDoctorMCP() error {
	fmt.Println()
	fmt.Println(stylepkg.Sprint(stylepkg.Primary, "agenity doctor --mcp — MCP transport diagnostic (#414)"))
	fmt.Println()

	// Step 1: env vars
	url := os.Getenv("CHEPHERD_MCP_URL")
	if url == "" {
		url = "ws://127.0.0.1:9090/mcp/ws"
	}
	tok := os.Getenv("CHEPHERD_TOKEN")
	netMode := os.Getenv("CHEPHERD_CONTAINER_NETWORK")
	fmt.Printf("  env CHEPHERD_MCP_URL          = %s\n", url)
	fmt.Printf("  env CHEPHERD_TOKEN length     = %d %s\n", len(tok), tokSummary(tok))
	fmt.Printf("  env CHEPHERD_CONTAINER_NETWORK = %s\n", netMode)
	fmt.Println()

	// Step 2: parse URL → host + port
	host, port, scheme := parseWSURL(url)
	fmt.Printf("  parsed: scheme=%s host=%s port=%s\n", scheme, host, port)
	fmt.Println()

	// Step 3: DNS resolve
	addrs, err := net.LookupHost(host)
	if err != nil {
		fmt.Printf("  ✗ DNS resolve %s FAILED: %v\n", host, err)
		fmt.Println()
		fmt.Println("    HINT: host name doesn't resolve. Check that the container 'chepherd' is on the agent's network.")
		return fmt.Errorf("DNS lookup failed")
	}
	fmt.Printf("  ✓ DNS %s → %v\n", host, addrs)
	fmt.Println()

	// Step 4: TCP connect
	addr := net.JoinHostPort(host, port)
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		fmt.Printf("  ✗ TCP dial %s FAILED: %v\n", addr, err)
		fmt.Println()
		fmt.Println("    HINT: Agenity MCP server isn't listening on that port from the agent's network namespace.")
		fmt.Println("    HINT: unset CHEPHERD_MCP_URL and CHEPHERD_CONTAINER_NETWORK where Agenity starts: it finds the way itself then.")
		return fmt.Errorf("TCP dial failed")
	}
	conn.Close()
	fmt.Printf("  ✓ TCP dial %s OK\n", addr)
	fmt.Println()

	// Step 5: WS upgrade + initialize
	hdr := http.Header{}
	if tok != "" {
		hdr.Set("Authorization", "Bearer "+tok)
	}
	dialer := websocket.DefaultDialer
	dialer.HandshakeTimeout = 5 * time.Second
	c, resp, err := dialer.Dial(url, hdr)
	if err != nil {
		code := 0
		if resp != nil {
			code = resp.StatusCode
		}
		fmt.Printf("  ✗ WS handshake FAILED: HTTP %d %v\n", code, err)
		fmt.Println()
		if code == http.StatusUnauthorized {
			fmt.Println("    HINT: HTTP 401 — Agenity does not know the CHEPHERD_TOKEN that this command has.")
			fmt.Println("    HINT: run it in an agent, which has a credential of its own until it ends, or set CHEPHERD_TOKEN to your sign-in token.")
		} else {
			fmt.Println("    HINT: WS upgrade rejected. Check Agenity MCP server logs for [chepherd-mcp] auth REJECTED entries.")
		}
		return fmt.Errorf("WS dial failed")
	}
	defer c.Close()
	fmt.Printf("  ✓ WS handshake OK\n")
	fmt.Println()

	// Step 6: initialize roundtrip
	initReq := map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{"protocolVersion": "2024-11-05"},
	}
	if err := c.WriteJSON(initReq); err != nil {
		fmt.Printf("  ✗ initialize WRITE FAILED: %v\n", err)
		return err
	}
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	var initResp map[string]any
	if err := c.ReadJSON(&initResp); err != nil {
		fmt.Printf("  ✗ initialize READ FAILED: %v\n", err)
		return err
	}
	if errObj, ok := initResp["error"]; ok {
		fmt.Printf("  ✗ initialize returned ERROR: %v\n", errObj)
		fmt.Println("    HINT: Agenity MCP server received the request but returned an error — likely a bug in the handler.")
		return fmt.Errorf("initialize returned error")
	}
	fmt.Printf("  ✓ initialize OK → %v\n", initResp["result"])
	fmt.Println()
	fmt.Println(stylepkg.Sprint(stylepkg.BandTrusted, "  ALL CHECKS PASS — MCP transport is healthy."))
	fmt.Println("  If claude-code's /mcp still shows ✘ failed, the issue is in claude-code's MCP client, not Agenity.")
	return nil
}

func tokSummary(tok string) string {
	if tok == "" {
		return "(EMPTY — agent's chepherd-spawn env wasn't injected)"
	}
	if len(tok) < 20 {
		return "(suspiciously short — check Agenity token generation)"
	}
	return "(looks well-formed)"
}

func parseWSURL(url string) (host, port, scheme string) {
	scheme = "ws"
	if strings.HasPrefix(url, "wss://") {
		scheme = "wss"
		url = strings.TrimPrefix(url, "wss://")
	} else if strings.HasPrefix(url, "ws://") {
		url = strings.TrimPrefix(url, "ws://")
	}
	if i := strings.Index(url, "/"); i >= 0 {
		url = url[:i]
	}
	host = url
	port = "9090"
	if i := strings.LastIndex(url, ":"); i >= 0 {
		host = url[:i]
		port = url[i+1:]
	}
	return
}
