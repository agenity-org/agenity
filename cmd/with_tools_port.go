package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/agenity-org/agenity/internal/runtime"
)

// withToolsPortCmd is what the container of an agent runs first when the daemon runs on
// the machine. With only a socket and a start it is the process that this leaves behind.
var withToolsPortCmd = &cobra.Command{
	Use:                runtime.WithToolsPortCommand + " <port> <socket> <start> <program> [argument ...]",
	Short:              "Open the port of Agenity's tools in a container, then run the program (used by the daemon; not interactive)",
	Hidden:             true,
	DisableFlagParsing: true, // the flags are for the program
	RunE: func(_ *cobra.Command, args []string) error {
		switch len(args) {
		case 2:
			return runtime.HandToolsOn(args[0], args[1])
		case 0, 1, 3:
			return errors.New("it needs a port, a socket, a start and a program")
		}
		return runtime.WithToolsPort(args[0], args[1], args[2], args[3:])
	},
}

func init() { rootCmd.AddCommand(withToolsPortCmd) }
