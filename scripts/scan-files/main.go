// Command scan-files puts what it takes to read scans into a folder, for a release and for the image of an installation
// (docs/adr/0044, 8): the engine that was built from its source, and the models from their makers. Each file is taken only when
// it is one that a tool of the image names (docs/adr/0099).
//
//	go run ./scripts/scan-files ENGINE FOLDER
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	_ "github.com/agenity-org/agenity/connectors"
	"github.com/agenity-org/agenity/internal/ocr"
	"github.com/agenity-org/agenity/internal/pinned"
)

func main() {
	var files []pinned.File
	for _, id := range ocr.Built.IDs() {
		tool, _ := ocr.Built.Of(id)
		files = append(files, tool.Files()...)
	}
	if err := run(files, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "scan-files:", err)
		os.Exit(1)
	}
}

func run(files []pinned.File, args []string) error {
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
	for _, f := range files {
		if f.From == "" {
			if err := os.WriteFile(filepath.Join(args[1], f.Name), engine, 0o644); err != nil {
				return err
			}
		}
	}
	return pinned.Fetch(context.Background(), files, args[1], func(f pinned.File) string { return f.From }, func(int64) {})
}
