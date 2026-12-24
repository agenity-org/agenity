package cmd

import (
	"github.com/spf13/cobra"

	"github.com/agenity-org/agenity/internal/runtime"
)

// mergeClaudeNoteCmd is for the entrypoint of the agent image, which has this
// program for the agents' tools.
var mergeClaudeNoteCmd = &cobra.Command{
	Use:    "merge-claude-note <note> <file>",
	Short:  "Put the daemon's note into an agent's ~/.claude.json (used by the agent image; not interactive)",
	Hidden: true,
	Args:   cobra.ExactArgs(2),
	RunE:   func(_ *cobra.Command, args []string) error { return runtime.MergeClaudeNote(args[0], args[1]) },
}

func init() { rootCmd.AddCommand(mergeClaudeNoteCmd) }
