// Command meaning-files puts the model that says what a text means into a folder, for a release and for the image of an
// installation (docs/adr/0061). It comes from its maker, and each file is taken only when it is the one that
// its folder in connectors/ names.
//
//	go run ./scripts/meaning-files FOLDER
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	_ "github.com/agenity-org/agenity/connectors"
	"github.com/agenity-org/agenity/internal/stores"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "meaning-files:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 {
		return errors.New("say into which folder")
	}
	if err := os.MkdirAll(args[0], 0o755); err != nil { //nolint:gosec // it is for the image
		return err
	}
	for _, id := range stores.BuiltModels.IDs() {
		open, _ := stores.BuiltModels.Of(id)
		m, err := open(stores.With{Folder: args[0]})
		if err != nil {
			return err
		}
		if has, is := m.(interface {
			Fetches(ctx context.Context, folder string) error
		}); is {
			if err := has.Fetches(context.Background(), args[0]); err != nil {
				return err
			}
		}
	}
	return nil
}
