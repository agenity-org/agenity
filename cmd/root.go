// Package cmd implements the command line of Agenity.
//
// `agenity run` starts the runtime with its dashboard. The root command (no
// subcommand) prints the help. The other subcommands are for a check of the
// machine, the remote control, templates and the agents' own tools.
package cmd

import (
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	_ "github.com/agenity-org/agenity/internal/envalias" // AGENITY_* is read as CHEPHERD_*
)

var rootCmd = &cobra.Command{
	Use:   "chepherd",
	Short: "A runtime and dashboard for teams of AI coding agents",
	Long: `Agenity is a runtime and dashboard for teams of AI coding agents. Start it with:

  agenity run

It stays in the foreground and prints the address of the dashboard, where you
start agents and steer them. 'agenity doctor' checks what it needs.`,
	SilenceUsage: true,
	// One wrong letter. With the usual two, "live" would propose another command of four letters.
	SuggestionsMinimumDistance: 1,
	// No Run: without a subcommand cobra prints the help and ends with 0.
}

// commandName is the name the help shows: agenity when the program was
// started under that name (a link to the same binary), else chepherd.
func commandName(arg0 string) string {
	if filepath.Base(arg0) == "agenity" {
		return "agenity"
	}
	return "chepherd"
}

// Execute is the package entry point called from main().
func Execute() error {
	rootCmd.Use = commandName(os.Args[0])
	return rootCmd.Execute()
}
