package cmd

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/agenity-org/agenity/internal/daemon/rc"
	stylepkg "github.com/agenity-org/agenity/internal/style"
)

const rcNotYet = "The daemon does not connect to a relay yet: this version only stores the settings."

var rcCmd = &cobra.Command{
	Use:   "rc",
	Short: "Agenity remote-control — drive the dashboard from web/mobile",
	Long: `agenity rc sets up the remote control through a relay that you run.

` + rcNotYet + `
How to build and start a relay:
https://github.com/agenity-org/agenity/tree/main/relay

Two transport modes:

  PRIVACY (default) — WebRTC DataChannel. Client and daemon establish a
                       DTLS-encrypted peer-to-peer channel via the relay's
                       signaling endpoints. The relay sees SDP + ICE for
                       NAT traversal but NEVER decrypts your payload.

  RELAYED (opt-in)  — WebSocket through the relay. Simpler, but the relay
                       sees plaintext-at-app over its TLS connection.
                       Choose this only if WebRTC NAT traversal fails AND
                       you accept that trade-off.

Subcommands:
  agenity rc enable    store the address of your relay; needs --relay
  agenity rc disable   remove the settings
  agenity rc status    show the settings
`,
}

var rcEnableCmd = &cobra.Command{
	Use:   "enable",
	Short: "Store the relay and the mode of the remote control",
	Long: `Store the relay and the mode of the remote control. A bastion_id and an
auth_token that you wrote into the settings stay, the token only as long as the
relay stays the same.

` + rcNotYet,
	RunE: runRCEnable,

	SilenceErrors: true, // main prints them; twice is hard to read
}

var rcDisableCmd = &cobra.Command{
	Use:   "disable",
	Short: "Remove the settings of the remote control",
	RunE:  runRCDisable,
}

var rcStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show the settings of the remote control",
	RunE:  runRCStatus,

	SilenceErrors: true,
}

var (
	rcRelayURL    string
	rcMode        string
	rcSelfSignal  bool
	rcSTUNServers []string
	rcTURNServer  string
)

func init() {
	rootCmd.AddCommand(rcCmd)
	rcCmd.AddCommand(rcEnableCmd, rcDisableCmd, rcStatusCmd)

	rcEnableCmd.Flags().StringVar(&rcRelayURL, "relay",
		"", "address of your relay, for example https://relay.example.com; there is no default")
	rcEnableCmd.Flags().StringVar(&rcMode, "mode",
		"privacy", "transport mode: privacy (WebRTC) or relayed (WebSocket)")
	rcEnableCmd.Flags().BoolVar(&rcSelfSignal, "signaling-self", false,
		"use self-hosted signaling, without a relay (advanced)")
	rcEnableCmd.Flags().StringSliceVar(&rcSTUNServers, "stun", nil,
		"override default STUN server list (default: google + cloudflare public)")
	rcEnableCmd.Flags().StringVar(&rcTURNServer, "turn", "",
		"TURN server URL for symmetric-NAT fallback (empty ⇒ P2P-or-fail)")
}

func runRCEnable(cmd *cobra.Command, args []string) error {
	relay := rc.Relay(rcRelayURL)
	if relay == "" && !rcSelfSignal {
		return rc.ErrNoRelay
	}
	if u, err := url.Parse(relay); relay != "" && (err != nil || u.Scheme == "" || u.Host == "") {
		return fmt.Errorf("--relay must be an address like https://relay.example.com, got %q", relay)
	}

	home, _ := os.UserHomeDir()
	configDir := filepath.Join(home, ".config", "chepherd")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		return fmt.Errorf("mkdir config: %w", err)
	}

	mode := rcMode
	if mode != "privacy" && mode != "relayed" {
		return fmt.Errorf("--mode must be 'privacy' or 'relayed', got %q", mode)
	}

	intentFile := filepath.Join(configDir, "rc.toml")
	was, err := rc.LoadConfig(intentFile)
	if err != nil {
		return err
	}
	if relay == "" {
		relay = was.RelayURL
	}
	kept, err := rcKept(intentFile, relay == was.RelayURL)
	if err != nil {
		return err
	}

	fmt.Println()
	fmt.Printf("  %s\n",
		stylepkg.SprintBold(stylepkg.Title, "agenity rc enable"))
	fmt.Printf("  %s\n",
		stylepkg.Sprint(stylepkg.TitleRule, "──────────────────"))
	fmt.Println()
	shown := relay
	if shown == "" {
		shown = "none, self-hosted signaling"
	}
	fmt.Printf("  %s     %s\n",
		stylepkg.Sprint(stylepkg.Primary, "relay:"),
		stylepkg.Sprint(stylepkg.IssueRef, shown))
	fmt.Printf("  %s      %s\n",
		stylepkg.Sprint(stylepkg.Primary, "mode:"),
		stylepkg.Sprint(stylepkg.BandTrusted, mode))
	if mode == "privacy" {
		fmt.Printf("    %s\n",
			stylepkg.Sprint(stylepkg.Ambient,
				"DataChannel data plane — your data NEVER leaves your peers"))
	} else {
		fmt.Printf("    %s\n",
			stylepkg.Sprint(stylepkg.BandConcerned,
				"WebSocket relay — relay sees your payloads (plaintext-at-app over TLS)"))
	}
	fmt.Println()

	// v0.2.0 wires the actual transports here. v0.1 (this binary) prints the
	// config + records intent so chepherd init can verify everything is set
	// up correctly. The daemon-side rc client is being built incrementally;
	// see github.com/agenity-org/agenity/issues/31.
	intent := fmt.Sprintf(`# Written by 'agenity rc enable' — do not edit by hand.
# Driven by Agenity's daemon rc client (see #31).

relay       = %q
mode        = %q
self_signal = %v
%s`, relay, mode, rcSelfSignal, kept)
	if err := os.WriteFile(intentFile, []byte(intent), 0o600); err != nil {
		return fmt.Errorf("write %s: %w", intentFile, err)
	}
	fmt.Printf("  %s %s\n",
		stylepkg.Sprint(stylepkg.BandTrusted, "✓ intent written:"),
		stylepkg.Sprint(stylepkg.Ambient, intentFile))
	if was.AuthToken != "" && relay != was.RelayURL {
		fmt.Println("  The auth_token is removed: it was for another relay.")
	}
	fmt.Println()
	fmt.Println(stylepkg.Sprint(stylepkg.Primary, "  "+rcNotYet))
	fmt.Println()
	return nil
}

// rcKept returns the lines of the settings that `rc enable` has no option for,
// as a person wrote them. The token is only for the relay it was made for.
func rcKept(path string, sameRelay bool) (string, error) {
	text, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	kept := ""
	for _, line := range strings.Split(string(text), "\n") {
		key, _, _ := strings.Cut(line, "=")
		if key = strings.TrimSpace(key); key == "bastion_id" || key == "auth_token" && sameRelay {
			kept += line + "\n"
		}
	}
	return kept, nil
}

func runRCDisable(cmd *cobra.Command, args []string) error {
	home, _ := os.UserHomeDir()
	intentFile := filepath.Join(home, ".config", "chepherd", "rc.toml")
	if err := os.Remove(intentFile); err != nil && !os.IsNotExist(err) {
		return err
	}
	fmt.Println(stylepkg.Sprint(stylepkg.BandTrusted, "  ✓ agenity rc disabled"))
	return nil
}

func runRCStatus(cmd *cobra.Command, args []string) error {
	home, _ := os.UserHomeDir()
	intentFile := filepath.Join(home, ".config", "chepherd", "rc.toml")
	cfg, err := rc.LoadConfig(intentFile)
	if err != nil {
		return err
	}
	if !cfg.Enabled {
		fmt.Println(stylepkg.Sprint(stylepkg.Ambient,
			"  rc is disabled (no ~/.config/chepherd/rc.toml found)"))
		fmt.Println(stylepkg.Sprint(stylepkg.Ambient,
			"  enable with: agenity rc enable --relay https://relay.example.com"))
		return nil
	}
	if cfg.RelayURL == "" && !cfg.SelfSignal {
		return fmt.Errorf("%s: %w", intentFile, rc.ErrNoRelay)
	}
	fmt.Println(stylepkg.Sprint(stylepkg.BandTrusted, "  rc is enabled:"))
	fmt.Println(stylepkg.Sprint(stylepkg.Primary, "  "+rcNotYet))
	fmt.Println()
	fmt.Printf("relay       = %q\nmode        = %q\nself_signal = %v\n", cfg.RelayURL, cfg.Mode, cfg.SelfSignal)
	return nil
}
