package cmd

import (
	"github.com/spf13/cobra"

	"github.com/agenity-org/agenity/internal/runtime"
)

// cleanStateCmd is for the daemon itself: at its start it runs this through
// `podman unshare` when a clone in its state folder belongs to the agents' user.
var cleanStateCmd = &cobra.Command{
	Use:    "clean-state <state-dir>",
	Short:  "Take passwords out of the addresses in a state folder (used by the daemon; not interactive)",
	Hidden: true,
	Args:   cobra.ExactArgs(1),
	RunE:   func(_ *cobra.Command, args []string) error { return runtime.CleanState(args[0]) },
}

func init() { rootCmd.AddCommand(cleanStateCmd) }
