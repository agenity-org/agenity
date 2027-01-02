package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/delivery"
)

var connectorCmd = &cobra.Command{
	Use:   "connector",
	Short: "Write a connector for a service of your own, and try it",
	Long: `A connector is a folder with a file connector.yaml. It tells Agenity what a service gives
and how to call it. docs/PLUGINS.md says what can be in the file.`,
}

var connectorNewCmd = &cobra.Command{
	Use:   "new <folder>",
	Short: "Write an example that works into a new folder",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true
		if there, err := os.ReadDir(args[0]); err == nil && len(there) > 0 {
			return fmt.Errorf("%s is there already, and it is not empty", args[0])
		}
		files, err := connectors.Template(exampleOf)
		if err != nil {
			return err
		}
		if err := files.Write(args[0], "adapter.py"); err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "It is there. Try it: agenity connector try %s\n", args[0])
		return nil
	},
}

var connectorTryCmd = &cobra.Command{
	Use:   "try <folder>",
	Short: "Read a connector, call each of its services once and say what works",
	Long: `Reads the folder as Agenity does, and calls each of its services once.

What the connector asks for comes from variables: the field key of the account
dale is DALE_KEY. None of them is printed. What is missing is named, and what
needs it is not tried.

An adapter runs on this computer and not in a container: try only what you have
written yourself. It ends with an error when something does not work.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true
		return tryConnector(cmd.Context(), cmd.OutOrStdout(), args[0], os.Getenv)
	},
}

// exampleOf is the kind of service that the example is for.
var exampleOf string

func init() {
	connectorNewCmd.Flags().StringVar(&exampleOf, "kind", connectors.Voice, "what the example is for: "+strings.Join(connectors.Templates, " or "))
	connectorCmd.AddCommand(connectorNewCmd, connectorTryCmd)
	rootCmd.AddCommand(connectorCmd)
}

// fieldVariable is the variable in which the field of an account is.
func fieldVariable(ask, field string) string {
	return strings.ToUpper(strings.ReplaceAll(ask+"_"+field, "-", "_"))
}

// tryConnector says on out what a connector is and what came of each of its services.
func tryConnector(ctx context.Context, out io.Writer, folder string, variable func(string) string) error {
	files, err := connectors.FilesOf(os.DirFS(folder))
	if err != nil {
		return err
	}
	c, err := connectors.Parse(files[connectors.FileName])
	if err != nil {
		return fmt.Errorf("%s: %w", connectors.FileName, err)
	}
	values, accounts, missing := map[string]string{}, map[string]string{}, []string{}
	for _, ask := range c.Asks {
		for _, f := range ask.Fields {
			name := fieldVariable(ask.ID, f.ID)
			switch is := strings.TrimSpace(variable(name)); {
			case is == "" && !f.Optional:
				missing = append(missing, fmt.Sprintf("%s (%s, %s)", name, ask.Name, f.Name))
			case is == "":
			case f.Secret:
				accounts[ask.ID] = is
			default:
				values[f.ID] = is
			}
		}
	}
	shelf := connectors.Here // it knows which names are taken
	shelf.Boxes(delivery.AuthorsAdapter{})
	it, err := shelf.Read(files, values, accounts)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%s: %s\n", it.Name, it.About)
	if talks := it.Calls(); len(talks) > 0 {
		fmt.Fprintf(out, "It talks with %s.\n", strings.Join(talks, ", "))
	}
	if len(missing) > 0 {
		fmt.Fprintf(out, "Not set: %s.\n", strings.Join(missing, ", "))
	}
	fmt.Fprintln(out)
	table, bad := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0), false
	for _, f := range shelf.Try(ctx, it, nil) {
		came := map[string]string{connectors.Works: "works", connectors.Fails: "DOES NOT WORK", connectors.Untried: "not tried", connectors.WantsSignIn: "works after a sign-in"}[f.Came]
		bad = bad || f.Came == connectors.Fails
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\n", f.Kind, f.Name, came, strings.TrimSpace(f.Says+" "+f.Link))
	}
	if err := table.Flush(); err != nil {
		return err
	}
	if bad {
		return errors.New("not everything works")
	}
	return nil
}
