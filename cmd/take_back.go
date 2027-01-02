package cmd

import (
	"github.com/spf13/cobra"

	"github.com/agenity-org/agenity/internal/runtime"
)

// takeBackCmd is for the daemon itself: at its start it runs this through what its engine has for that (places.Ways.Inside)
// when agents of an earlier version left folders that belong to another user.
var takeBackCmd = &cobra.Command{
	Use:    "take-back <state-dir> <folder> ...",
	Short:  "Give the person what agents left in a state folder (used by the daemon; not interactive)",
	Hidden: true,
	Args:   cobra.MinimumNArgs(2),
	RunE:   func(_ *cobra.Command, args []string) error { return runtime.TakeBack(args[0], args[1:]) },
}

func init() { rootCmd.AddCommand(takeBackCmd) }
