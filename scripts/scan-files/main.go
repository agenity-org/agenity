// Command scan-files puts what it takes to read scans into a folder, for a release and for the image of an installation
// (docs/adr/0044, 8): the engine that was built from internal/ocr/engine, and the models from their makers. Each file is
// taken only when it is the one that internal/ocr/files.go names.
//
//	go run ./scripts/scan-files "$(internal/ocr/engine/build.sh)" FOLDER
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/agenity-org/agenity/internal/ocr"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "scan-files:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 2 {
		return errors.New("say which engine, and into which folder")
	}
	engine, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	if err := os.MkdirAll(args[1], 0o755); err != nil {
		return err
	}
	for _, f := range ocr.Files {
		if f.From == "" {
			if err := os.WriteFile(filepath.Join(args[1], f.Name), engine, 0o644); err != nil {
				return err
			}
		}
	}
	return ocr.Fetch(context.Background(), args[1], func(f ocr.File) string { return f.From }, func(int64) {})
}
