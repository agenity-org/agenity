// Package envalias lets every setting be given under the product's name:
// AGENITY_X is read wherever the code reads CHEPHERD_X. The old name keeps
// working and wins when both are set, so a deployment that sets the old names
// does not change.
//
// The copy happens in init, because some flags take their default from the
// environment in the init of package cmd. A program gets it by importing this
// package; Go initialises it before the package that imports it.
package envalias

import (
	"os"
	"strings"
)

const (
	newPrefix = "AGENITY_"
	oldPrefix = "CHEPHERD_"
)

func init() { apply() }

func apply() {
	for _, kv := range os.Environ() {
		name, value, _ := strings.Cut(kv, "=")
		rest, ok := strings.CutPrefix(name, newPrefix)
		if !ok || rest == "" {
			continue
		}
		if _, set := os.LookupEnv(oldPrefix + rest); !set {
			_ = os.Setenv(oldPrefix+rest, value)
		}
	}
}
