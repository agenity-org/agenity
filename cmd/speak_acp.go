package cmd

import (
	"os"

	"github.com/spf13/cobra"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/runtime"
)

// speakACPCmd runs in the terminal of an agent, in front of its program, and carries what the two
// say to each other (docs/adr/0041).
var speakACPCmd = &cobra.Command{
	Use:                runtime.SpeakACPCommand + " <order>",
	Short:              "Carry the conversation between Agenity and the program of an agent (used by the daemon; not interactive)",
	Hidden:             true,
	DisableFlagParsing: true,
	Args:               cobra.ExactArgs(1),
	RunE: func(_ *cobra.Command, args []string) error {
		code, err := drive.Carry(args[0])
		if err == nil && code != 0 { // the program has ended with that, and has said why
			os.Exit(code)
		}
		return err
	},
}

func init() { rootCmd.AddCommand(speakACPCmd) }
