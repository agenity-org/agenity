package mcpserver

import (
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	os.Setenv("CHEPHERD_AGENTS_BESIDE", "1") // the agents of these tests have no container
	os.Exit(m.Run())
}
