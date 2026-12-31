package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/agenity-org/agenity/internal/runtime"
)

// gitLoginCmd is what git runs in the clone of an agent whose account a person signed in to, or
// whose project is at the built-in Git server (a credential helper, see gitcredentials(7)). The
// daemon has the token.
var gitLoginCmd = &cobra.Command{
	Use:   runtime.GitLoginCommand + " [token]",
	Short: "Give git the login that Agenity has for the project of an agent (used by git; not interactive)",
	Long: `Git runs it in the clone of an agent when it needs a login.

With the word "token" it writes the token alone, for another tool that speaks with the
Git server of the clone: GH_TOKEN=$(agenity git-login token) gh pr list`,
	Hidden:        true,
	SilenceErrors: true, // main says it once
	Args:          cobra.MaximumNArgs(1),
	ValidArgs:     []string{"token"},
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 1 {
			return tokenAlone(cmd.OutOrStdout())
		}
		return gitLogin(cmd.InOrStdin(), cmd.OutOrStdout())
	},
}

// tokenAlone is for a tool that is not git. The daemon decides as it does for git.
func tokenAlone(out io.Writer) error {
	origin, err := exec.Command("git", "remote", "get-url", "origin").Output()
	if err != nil {
		return errors.New("this folder is no clone of a repository, so nobody knows at which Git server the token is for")
	}
	scheme, host, _ := strings.Cut(runtime.GitServer(strings.TrimSpace(string(origin))), "://")
	var said strings.Builder
	if err := gitLogin(strings.NewReader("protocol="+scheme+"\nhost="+host+"\n"), &said); err != nil {
		return err
	}
	for line := range strings.Lines(said.String()) {
		if token, is := strings.CutPrefix(line, "password="); is {
			_, err = io.WriteString(out, token)
			return err
		}
	}
	return errors.New("Agenity has no login for this repository")
}

func init() { rootCmd.AddCommand(gitLoginCmd) }

func gitLogin(in io.Reader, out io.Writer) error {
	asked := map[string]string{}
	for lines := bufio.NewScanner(in); lines.Scan(); {
		name, value, _ := strings.Cut(lines.Text(), "=")
		asked[name] = value
	}
	tools, err := url.Parse(os.Getenv("CHEPHERD_MCP_URL"))
	credential := os.Getenv("CHEPHERD_TOKEN")
	if err != nil || tools.Host == "" || credential == "" {
		return errors.New("only the git of an agent gets its login from Agenity") // git goes on and asks the person
	}
	at := url.URL{Scheme: "http", Host: tools.Host, Path: "/" + runtime.GitLoginCommand}
	if tools.Scheme == "wss" || tools.Scheme == "https" {
		at.Scheme = "https"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second) // it may have to renew the token
	defer cancel()
	form := url.Values{"server": {asked["protocol"] + "://" + asked["host"]}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, at.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+credential)
	resp, err := (&http.Client{Transport: &http.Transport{}}).Do(req) // past the proxy that the agent may have
	if err == nil {
		defer resp.Body.Close()
		var said []byte
		if said, err = io.ReadAll(io.LimitReader(resp.Body, 1<<16)); err == nil && resp.StatusCode == http.StatusOK {
			_, err = out.Write(said)
			return err
		}
		if err == nil {
			err = errors.New(strings.TrimSpace(string(said)))
		}
	}
	// Nobody else has a login, and git must not ask for one in the terminal of the agent.
	_, _ = fmt.Fprintln(out, "quit=1")
	return err
}
