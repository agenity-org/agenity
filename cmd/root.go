// Package cmd implements the chepherd CLI surface.
//
// The root command (no subcommand) opens the interactive TUI dashboard.
// Subcommands provide non-interactive operations: status snapshot,
// daemon lifecycle, per-session pause/unpause, and the init wizard.
package cmd

import (
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	_ "github.com/agenity-org/agenity/internal/envalias" // AGENITY_* is read as CHEPHERD_*
)

var rootCmd = &cobra.Command{
	Use:   "chepherd",
	Short: "TUI supervisor for parallel AI coding agents",
	Long: `chepherd watches every Claude Code session running in tmux on this host,
scores each session on goal-clarity / velocity / focus / end-state-proximity,
and coaches them when they drift using your own ~/.claude/CLAUDE.md as the rubric.

Run with no arguments to open the interactive dashboard. Use subcommands for
non-interactive operations.`,
	SilenceUsage: true,
	// Run is intentionally left nil here — when a subcommand isn't given,
	// cobra falls through to the dashboard command (wired in dashboard.go).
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
