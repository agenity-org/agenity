package cmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/agenity-org/agenity/internal/delivery"
)

var atGitLab bool

// commandsCmd is for whoever sets a project up: an agent for its first ticket, or a person.
var commandsCmd = &cobra.Command{
	Use:   "commands [web|go|python]",
	Short: "Write the seven commands of a project (mise.toml) and its workflow file into this folder",
	Long: `Writes mise.toml with the commands setup, check:fast, check, walk, build, deploy and
undo, its lock file, and one workflow file for the Git server. The commands call what the
project has already (just, make, npm scripts), and no file that is there is replaced. An empty
folder gets the smallest beginning of a web, Go or Python program with one test.

Then 'agenity mise run check' runs the checks. Agenity runs the same ones after each push.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return writeLine(cmd.OutOrStdout(), ".", strings.Join(args, ""), atGitLab)
	},
}

// miseCmd is mise in the version that Agenity uses, for whoever has none.
var miseCmd = &cobra.Command{
	Use:                "mise <argument ...>",
	Short:              "Run mise, which runs the commands of a project (agenity mise run check); it is fetched the first time",
	DisableFlagParsing: true, // the flags are for mise
	RunE: func(_ *cobra.Command, args []string) error {
		if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
			fmt.Println("It hands everything on to mise, for example: agenity mise run check\nHelp of mise itself: agenity mise help")
			return nil
		}
		cache, err := os.UserCacheDir()
		if err != nil {
			return err
		}
		program, err := (&delivery.Mise{Dir: filepath.Join(cache, "agenity")}).Program(context.Background())
		if err != nil {
			return err
		}
		env := os.Environ()
		if here, err := os.Getwd(); err == nil && os.Getenv("MISE_TRUSTED_CONFIG_PATHS") == "" {
			env = append(env, "MISE_TRUSTED_CONFIG_PATHS="+here) // whoever runs the commands here trusts them
		}
		return syscall.Exec(program, append([]string{"mise"}, args...), env)
	},
}

// roundBoxCmd is for the daemon: what a round runs, runs in it (internal/delivery/box.go).
var roundBoxCmd = &cobra.Command{
	Use:                delivery.BoxCommand,
	Short:              "Run one step of a round apart from everything else (used by the daemon; not interactive)",
	Hidden:             true,
	DisableFlagParsing: true,
	Run:                func(_ *cobra.Command, args []string) { os.Exit(delivery.ServeBox(args, os.Stdin, os.Stdout, os.Stderr)) },
}

func init() {
	commandsCmd.Flags().BoolVar(&atGitLab, "gitlab", false, "the repository lies at a GitLab (seen by itself when its address says so)")
	rootCmd.AddCommand(commandsCmd, miseCmd, roundBoxCmd)
}

func writeLine(out io.Writer, dir, stack string, gitlab bool) error {
	if !gitlab {
		origin, err := exec.Command("git", "-C", dir, "remote", "get-url", "origin").Output()
		gitlab = err == nil && strings.Contains(string(origin), "gitlab")
	}
	done, err := delivery.WriteLine(dir, delivery.Wanted{Stack: stack, GitLab: gitlab})
	if err != nil {
		return err
	}
	var text strings.Builder
	if len(done.Files) == 0 {
		text.WriteString("The commands were there already. Nothing was changed.\n")
	} else {
		text.WriteString("Written: " + strings.Join(done.Files, ", ") + "\n")
	}
	if len(done.Lacks) > 0 {
		fmt.Fprintf(&text, "This project has none yet: %s. Each of them says so and ends with %d, which is no pass.\n", strings.Join(done.Lacks, ", "), delivery.None)
	}
	for _, note := range done.Notes {
		text.WriteString(note + "\n")
	}
	text.WriteString("Next: `mise run check`, or `agenity mise run check` where there is no mise. Then commit all of it.\n")
	_, err = io.WriteString(out, text.String())
	return err
}
