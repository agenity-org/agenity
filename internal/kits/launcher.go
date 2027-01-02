package kits

import (
	"context"
	"regexp"
	"strings"
)

// Launcher is the program that runs the commands of a project: they stand in its file, and it brings the tools that its lock file names.
type Launcher struct {
	Name    string // as a person types it after agenity
	About   string // what it says of itself in the help of that command
	Version string
	File    string // with the commands, at the top of the repository
	Lock    string // with the tools, "" when it has none

	Hosts []string // from which it comes, and what it brings

	// Program is where it lies on this computer, in a folder for it alone. The first time it is fetched.
	Program func(ctx context.Context, folder string) (string, error)
	// InImage is where it lies in the image in which a check runs.
	InImage func() string
	// Env has the variables with which it runs in a round, and Here those that a person's call lacks.
	Env  func(at Folders) []string
	Here func(folder string, has func(variable string) bool) []string

	// These are its arguments: to bring the tools, to run a command of the project, and to run any other one from a folder with the tools.
	Install []string
	Run     func(command string) []string
	Exec    func(folder string, call ...string) []string
	// By says of the arguments of a person's call whether it runs a command of the project, or any other program.
	By func(args []string) (command, anything bool)

	// Has says whether the text of its file has a command, and Begins which ones of a round it has that do something.
	Has    func(text, command string) bool
	Begins func(text string) []string
	// Idle says whether a command does nothing that could fail.
	Idle func(text, command string) bool
	// Parts are those of the text that decide whether the check says yes: what these commands come to.
	Parts func(text string, begins []string) map[string]string
	// Decides are its files, and those that it reads beside them.
	Decides []Decides
	// Writes writes the commands into its file, or adds to it what it lacks.
	Writes func(w Writing) (Wrote, error)

	Own      *regexp.Regexp // a line in what a command has written that is its own
	Pipeline Pipeline
}

// Folders are those of one round.
type Folders struct {
	Tree, Home, Cache, Tools string
	Locked                   bool // the project has its lock file
}

// Writing is what belongs into the file of a launcher.
type Writing struct {
	There    string // what stands in it already, "" for nothing
	Locked   bool   // the lock file is there
	Commands []Command
	Tools    []Locked
}

// None is the exit code of a command that the project does not have yet. It says so in one sentence, and it is no pass.
const None = 78

// Locked is a tool with what stands in the lock file for it, "" when nobody has written that yet.
type Locked struct {
	Name, Version, Lock string
	Theirs              bool // the project says this version itself
}

// Wrote is what a launcher made of it. A text that is as it was stays "".
type Wrote struct {
	File, Lock string
	Notes      []string // what a person or an agent still has to do
}

// Pipeline is how a computer of a Git service gets the launcher, by its checksum.
type Pipeline struct {
	Fetch  func(indent, folder string) string // the lines of a shell
	Bin    string                             // the folder with the program, below that one
	Trusts string                             // the variable that names the folder of the project
}

// CommandsFile is the one with the commands of a project, "" where nothing runs them.
func (s Set) CommandsFile() string {
	if s.Starts == nil {
		return ""
	}
	return s.Starts.File
}

// Launchers are all of the image, whoever runs the commands of a project: a box does not know what was chosen outside.
func Launchers() (all []*Launcher) {
	for _, id := range Built.IDs() {
		if one, _ := Built.Of(id); one.Starts != nil {
			all = append(all, one.Starts)
		}
	}
	return all
}

// Stands is the word in place of which a box puts where the launcher lies in it.
func (l *Launcher) Stands() string { return "{" + l.Name + "}" }

// Has says whether the text of that file has a command.
func (s Set) Has(text, command string) bool { return s.Starts != nil && s.Starts.Has(text, command) }

// Calls is how a person, a file of the project or a pipeline has a command run: <name> run check.
func (l *Launcher) Calls(command string) string {
	return l.Name + " " + strings.Join(l.Run(command), " ")
}
