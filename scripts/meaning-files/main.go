// Command meaning-files puts the model that says what a text means into a folder, for a release and for the image of an
// installation (docs/adr/0061). It comes from its maker, and each file is taken only when it is the one that
// internal/meaning/meaning.go names.
//
//	go run ./scripts/meaning-files FOLDER
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/agenity-org/agenity/internal/meaning"
	"github.com/agenity-org/agenity/internal/pinned"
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
	return pinned.Fetch(context.Background(), meaning.Files, args[0], func(f pinned.File) string { return f.From }, func(int64) {})
}
