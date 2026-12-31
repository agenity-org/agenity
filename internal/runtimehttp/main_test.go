package runtimehttp

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/mcpserver"
	"github.com/agenity-org/agenity/internal/runtime"
)

// gitAsks is `agenity git-login` for the agents of these tests, whose git runs this binary. The
// program itself, with all that it says when there is no login, is in cmd/git_login.go.
func gitAsks() int {
	asked := map[string]string{}
	for lines := bufio.NewScanner(os.Stdin); lines.Scan(); {
		name, value, _ := strings.Cut(lines.Text(), "=")
		asked[name] = value
	}
	at := "http" + strings.TrimSuffix(strings.TrimPrefix(os.Getenv("CHEPHERD_MCP_URL"), "ws"), "/mcp/ws") + "/" + runtime.GitLoginCommand
	req, err := http.NewRequest(http.MethodPost, at, strings.NewReader(url.Values{"server": {asked["protocol"] + "://" + asked["host"]}}.Encode()))
	if err != nil {
		return 1
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+os.Getenv("CHEPHERD_TOKEN"))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	to := os.Stdout
	if resp.StatusCode != http.StatusOK {
		to = os.Stderr
	}
	_, _ = io.Copy(to, resp.Body)
	return 0
}

// answersAgents lets the agents that start from now on reach the daemon, as git does for a login.
func answersAgents(t *testing.T, s *Server) {
	t.Helper()
	srv := httptest.NewServer(mcpserver.New(s.rt).Handler())
	t.Cleanup(srv.Close)
	t.Setenv("CHEPHERD_MCP_URL", "ws"+strings.TrimPrefix(srv.URL, "http")+"/mcp/ws")
}

// TestMain hides the container programs of the machine. An agent that a test started is stopped in the
// background, also after that test has ended and its own podman is gone from the PATH: then the real one
// ran, with the home of the next test, and wrote into its folder while that was being removed. A test
// that needs a podman puts its own in front.
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == runtime.GitLoginCommand {
		os.Exit(gitAsks())
	}
	runtime.QuickForTests()
	reads = 300 * time.Millisecond // here, because whoever rings the phones of one test can still read it in the next one
	bin, err := os.MkdirTemp("", "no-containers-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, name := range []string{"podman", "docker"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\necho 'no containers in these tests' >&2\nexit 125\n"), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	os.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	code := m.Run()
	os.RemoveAll(bin)
	os.Exit(code)
}
