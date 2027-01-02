package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/runtime"
)

var alsoWorkflow bool

// commandsCmd is for whoever sets a project up: an agent for its first ticket, or a person. What it can begin with says init.
var commandsCmd = &cobra.Command{
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var at forge.Kind
		for _, its := range forge.All() {
			if its.Workflow != nil && cmd.Flags().Changed(string(its.Kind)) {
				at = its.Kind
			}
		}
		return writeLine(cmd.OutOrStdout(), ".", strings.Join(args, ""), at, alsoWorkflow)
	},
}

// launcherCmd is a program that runs the commands of a project, in the version that Agenity uses, for whoever has none.
func launcherCmd(its *kits.Launcher) *cobra.Command {
	return &cobra.Command{
		Use:   its.Name + " <argument ...>",
		Short: "Run " + its.Name + ", which runs the commands of a project (agenity " + its.Calls("check") + "); it is fetched the first time",
		Long: its.About + `

When the tests of the project drive a browser, they get it from here too, as in the checks of
Agenity: in the version that a file of the project names, and with a display that nobody sees
where the computer has none.`,
		DisableFlagParsing: true, // the flags are for that program
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
				fmt.Printf("It hands everything on to %[1]s, for example: agenity %[2]s\nHelp of %[1]s itself: agenity %[1]s help\n", its.Name, its.Calls("check"))
				return nil
			}
			cache, err := os.UserCacheDir()
			if err != nil {
				return err
			}
			program, err := its.Program(context.Background(), filepath.Join(cache, "agenity"))
			if err != nil {
				return err
			}
			env := os.Environ()
			here, err := os.Getwd()
			if err == nil {
				env = append(env, its.Here(here, func(variable string) bool { return os.Getenv(variable) != "" })...)
			}
			// What the daemon has fetched for its checks lies there already, when it runs on this computer.
			at := []*browsers.Kept{{Dir: filepath.Join(cache, "agenity", "browsers")}}
			if its := os.Getenv("CHEPHERD_BROWSERS"); its != "" {
				at = append([]*browsers.Kept{{Dir: its}}, at...)
			}
			browser, window := delivery.ByHand(cmd.Context(), here, args, env, func() browsers.Choice { return whoBrowses(cmd.Context()) }, at, os.Stderr)
			env, args = append(env, browser...), append([]string{its.Name}, args...)
			if !window {
				return syscall.Exec(program, args, env)
			}
			code, err := delivery.WithScreen("/proc/self/exe", program, args, env, os.Stderr)
			if err == nil && code != 0 {
				os.Exit(code)
			}
			return err
		},
	}
}

// helpOfCommands says what `agenity commands` can do with the connectors of this version.
func helpOfCommands(k kits.Set) (use, short, long string) {
	file, lock, then := "the file with the commands", "the lock file of its tools", ""
	if its := k.Starts; its != nil {
		file, lock = its.File, its.Lock
		then = "\n\nThen 'agenity " + its.Calls("check") + "' runs the checks. Agenity runs the same ones after each push."
	}
	return "commands [" + strings.Join(delivery.Stacks(k), "|") + "]",
		"Write the seven commands of a project (" + file + ") and its workflow file into this folder",
		`Writes ` + file + ` with the commands setup, check:fast, check, walk, build, deploy and
undo, ` + lock + `, and one workflow file for the Git server. The commands call what the
project has already, and no file that is there is replaced. An empty folder gets the smallest
beginning of a program in the language that you name, with one test.` + then
}

// roundBoxCmd is for the daemon: what a round runs, runs in it (internal/delivery/box.go).
var roundBoxCmd = &cobra.Command{
	Use:                delivery.BoxCommand,
	Short:              "Run one step of a round apart from everything else (used by the daemon; not interactive)",
	Hidden:             true,
	DisableFlagParsing: true,
	Run: func(_ *cobra.Command, args []string) {
		os.Exit(delivery.ServeBox(args, os.Stdin, os.Stdout, os.Stderr))
	},
}

func init() {
	for _, its := range forge.All() {
		if its.Workflow != nil {
			commandsCmd.Flags().Bool(string(its.Kind), false, "the repository lies at "+its.Name+" (seen by itself when its address says so)")
		}
	}
	commandsCmd.Flags().BoolVar(&alsoWorkflow, "workflow", false, "write the workflow file also where the Git server takes it from an agent only when the person allows it")
	commandsCmd.Use, commandsCmd.Short, commandsCmd.Long = helpOfCommands(kits.All())
	rootCmd.AddCommand(commandsCmd, roundBoxCmd)
	for _, its := range kits.Launchers() {
		rootCmd.AddCommand(launcherCmd(its))
	}
}

func writeLine(out io.Writer, dir, stack string, at forge.Kind, workflow bool) error {
	if at == "" {
		origin, err := exec.Command("git", "-C", dir, "remote", "get-url", "origin").Output()
		if err == nil {
			at = forge.Tells(runtime.RepoAddress(string(origin)))
		}
	}
	// The login of an App for an agent does not change workflows (docs/adr/0053).
	settings, _ := exec.Command("git", "-C", dir, "config", "--local", "--list").Output()
	byApp := strings.Contains(string(settings), runtime.AppVariable)
	its, asked := kitsHere()
	done, err := delivery.WriteLine(dir, delivery.Wanted{Stack: stack, Server: at, Kits: its, NoWorkflow: byApp && !workflow})
	if err != nil {
		return errors.Join(err, asked)
	}
	if asked != nil {
		done.Notes = append(done.Notes, asked.Error())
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
	fmt.Fprintf(&text, "Next: `%[1]s`, or `agenity %[1]s` where there is no %[2]s. Then commit all of it.\n", its.Starts.Calls("check"), its.Starts.Name)
	_, err = io.WriteString(out, text.String())
	return err
}

// kitsHere are those of the project of the agent that asks, and all that come with Agenity when a person does. With an error they are the
// ones of the image too.
func kitsHere() (kits.Set, error) {
	said, err := askAgenity(runtime.KitsPath, nil, 20*time.Second)
	if errors.Is(err, errNoAgent) {
		return kits.All(), nil
	}
	var all []kits.Wire
	if err == nil {
		err = json.Unmarshal(said, &all)
	}
	if err != nil {
		return kits.All(), fmt.Errorf("Agenity did not say what was chosen for this project, so this is for the languages that come with Agenity: %w", err)
	}
	return kits.OfWire(all), nil
}
