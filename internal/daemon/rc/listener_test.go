package rc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// oldDefault is what `agenity rc enable` wrote down up to 0.9.7.
const oldDefault = "https://relay.chepherd.org"

func load(t *testing.T, text string) *Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rc.toml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BastionID == "" {
		cfg.BastionID = "here"
	}
	return cfg
}

func TestTheOldDefaultIsNoRelay(t *testing.T) {
	for name, text := range map[string]string{
		"the file of an earlier version": "relay       = \"" + oldDefault + "\"\nmode        = \"privacy\"\nself_signal = false\n",
		"the same through the relay":     "relay = \"" + oldDefault + "\"\nmode = \"relayed\"\n",
		"with a slash and capitals":      "relay = \"https://Relay.Chepherd.org/\"\n",
		"with a port, for WebSocket":     "relay = \"wss://relay.chepherd.org:443\"\nmode = \"relayed\"\n",
		"with a dot at the end":          "relay = \"https://relay.chepherd.org.\"\n",
		"with a comment behind it":       "relay = \"" + oldDefault + "\" # \"home\"\n",
		"no relay in the file":           "mode = \"privacy\"\n",
		"an empty one":                   "relay = \"\"\nself_signal = true\n",
	} {
		t.Run(name, func(t *testing.T) {
			cfg := load(t, text)
			if cfg.RelayURL != "" {
				t.Errorf("the relay is %q, want none", cfg.RelayURL)
			}
			l, err := New(cfg)
			if err == nil || l != nil {
				t.Fatalf("New gave %v and %v, want an error", l, err)
			}
			if !strings.Contains(err.Error(), "agenity rc enable --relay https://") {
				t.Errorf("the error does not say what to give: %v", err)
			}
		})
	}
}

func TestARelayOfYourOwnIsUsed(t *testing.T) {
	for _, relay := range []string{"https://relay.example.com", "https://chepherd.org.example.com", "https://notchepherd.org"} {
		cfg := load(t, "relay = \""+relay+"\"\n")
		if cfg.RelayURL != relay {
			t.Errorf("the relay is %q, want %q", cfg.RelayURL, relay)
		}
		if l, err := New(cfg); err != nil || l == nil {
			t.Errorf("New with %s: %v", relay, err)
		}
	}
}

func TestWithoutSettingsRemoteControlIsOff(t *testing.T) {
	cfg, err := LoadConfig(filepath.Join(t.TempDir(), "rc.toml"))
	if err != nil || cfg.Enabled {
		t.Fatalf("LoadConfig gave %+v and %v", cfg, err)
	}
	if l, err := New(cfg); l != nil || err != nil {
		t.Errorf("New gave %v and %v, want neither", l, err)
	}
}
