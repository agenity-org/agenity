package cmd

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/mcpserver"
	"github.com/agenity-org/agenity/internal/runtimehttp"
)

func TestTheTimeUntilTheDashboardConnectsAgain(t *testing.T) {
	for text, want := range map[string]time.Duration{"5m": 5 * time.Minute, "1h30m": 90 * time.Minute, "1s": time.Second, "999ms": 0, "": 0, "15": 0, "0s": 0, "-5m": 0, "never": 0} {
		if got, err := aTime(text); got != want || (err == nil) != (want > 0) {
			t.Errorf("%q: %v %v", text, got, err)
		}
	}
	if flag := runCmd.Flags().Lookup("reconnect-after"); flag.DefValue != "15m" || runtimehttp.DefaultReconnectAfter != 15*time.Minute {
		t.Errorf("without a setting it is %s or %s", flag.DefValue, runtimehttp.DefaultReconnectAfter)
	}
}

func TestTheHelpNamesTheToolServersRealDefault(t *testing.T) {
	usage := runCmd.Flags().Lookup("mcp-listen").Usage
	if !strings.Contains(usage, mcpserver.DefaultListenAddr) {
		t.Errorf("the help of --mcp-listen says %q, the default is %s", usage, mcpserver.DefaultListenAddr)
	}
}

func TestTheHubFromTheStart(t *testing.T) {
	t.Setenv("CHEPHERD_HUB_URL", "https://hub.example.org")
	if got := hubFromStart(); got != "https://hub.example.org" {
		t.Errorf("with a hub named: %q", got)
	}
	t.Setenv("CHEPHERD_HUB_URL", "")
	if got := hubFromStart(); got != "" {
		t.Errorf("a person who wants none gets %q", got)
	}
	_ = os.Unsetenv("CHEPHERD_HUB_URL")
	if got := hubFromStart(); got != connectors.Here.Settings().Hub {
		t.Errorf("without a word about it: %q", got)
	}
	connectorstest.Brings(t, "version: agenity.org/v1\nkind: connector\nid: hills\nname: Hills\nabout: A made-up provider.\n"+
		"gives: [{kind: events, address: \"https://hills.example.com\"}]\nsettings: {hub: \"https://hub.hills.example.com\"}\n")
	if got := connectors.Here.Settings().Hub; got == "" || hubFromStart() != got {
		t.Errorf("with a connector that names one: %q", got)
	}
}
