package cmd

import (
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/mcpserver"
)

func TestTheHelpNamesTheToolServersRealDefault(t *testing.T) {
	usage := runCmd.Flags().Lookup("mcp-listen").Usage
	if !strings.Contains(usage, mcpserver.DefaultListenAddr) {
		t.Errorf("the help of --mcp-listen says %q, the default is %s", usage, mcpserver.DefaultListenAddr)
	}
}
