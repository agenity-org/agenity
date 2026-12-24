// Agenity, called chepherd until June 2026: a runtime and dashboard for teams of
// AI coding agents. `agenity run` starts it.
//
// See https://github.com/agenity-org/agenity for documentation.
package main

import (
	"fmt"
	"os"

	"github.com/agenity-org/agenity/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "chepherd:", err)
		os.Exit(1)
	}
}
