// Package kitstest is for tests of what builds and tests a project: each language and the program that runs the commands are folders that
// somebody can take away.
package kitstest

import (
	"context"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/kits"
)

// Needs leaves a test out where the image has no kit for one of these parts. kits.Starts is the program that runs the commands.
func Needs(t testing.TB, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !slices.ContainsFunc(kits.Built.IDs(), func(id string) bool { one, _ := kits.Built.Of(id); return one.Part == part && one != made }) {
			t.Skipf("nothing in this image does %q", part)
		}
	}
}

// Program is the variable with the program of a test that runs the commands.
const Program = "CHEPHERD_MISE"

// Launcher is a program that nobody has, in the form that each of them has. It runs the commands of a project from lay.toml: lay do check.
var Launcher = &kits.Launcher{
	Name: "lay", Version: "1", File: "lay.toml", Lock: "lay.lock", About: "Runs the commands of a project in a test.",
	Hosts:   []string{"lay.example.org"},
	Program: func(context.Context, string) (string, error) { return os.Getenv(Program), nil },
	InImage: func() string { return os.Getenv(Program) },
	Env:     func(at kits.Folders) []string { return []string{"LAY_TOOLS=" + at.Tools} },
	Here:    func(string, func(string) bool) []string { return nil },

	Install: []string{"install"},
	Run:     func(command string) []string { return []string{"run", command} },
	Exec:    func(_ string, call ...string) []string { return append([]string{"with"}, call...) },
	By:      func(args []string) (command, anything bool) { return args[0] == "run", args[0] == "with" },

	Has: has,
	Begins: func(text string) (all []string) {
		for _, name := range []string{"setup", "check", "walk"} {
			if has(text, name) {
				all = append(all, name)
			}
		}
		return all
	},
	Idle: func(text, command string) bool {
		return regexp.MustCompile(`^\s*run = "(true|echo [^"]*)"\s*$`).MatchString(kits.Sections(text)["tasks."+command])
	},
	Parts: parts,
	Decides: []kits.Decides{{Files: regexp.MustCompile(`^lay\.toml$`), Newly: kits.Always,
		Parts: func(text string, does kits.Work) map[string]string { return parts(text, does.Begins) }}},
	Writes: func(w kits.Writing) (done kits.Wrote, err error) {
		text := w.There
		for _, one := range w.Commands {
			if !has(w.There, one.Name) {
				text += "[tasks." + one.Name + "]\nrun = \"" + strings.Join(one.Run, " && ") + "\"\n"
			}
		}
		if text != w.There {
			done.File = text
		}
		return done, nil
	},
	Own:      regexp.MustCompile(`^lay: `),
	Pipeline: kits.Pipeline{Fetch: func(indent, _ string) string { return indent + "true\n" }, Bin: "bin", Trusts: "LAY_TRUSTS"},
}

func has(text, command string) bool { _, is := kits.Sections(text)["tasks."+command]; return is }

func parts(text string, begins []string) map[string]string {
	all := map[string]string{}
	for _, name := range begins {
		all[name] = kits.Sections(text)["tasks."+name]
	}
	return all
}

var made = &kits.Kit{Part: kits.Starts, Starts: Launcher}

// All are those of the image, and where nothing in it runs the commands of a project, this package does.
func All() kits.Set {
	if !kits.Built.Has("runs-commands") {
		kits.Built.Register([]byte("id: runs-commands\n"), made)
	}
	return kits.All()
}
