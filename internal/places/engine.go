package places

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/builtin"
)

// Engine is a program that starts containers on the computer of Agenity itself. All of them know the same words: run, exec, stop, rm, ps
// and inspect, with -v, -e and --network. So what is the same is written once, where a container is needed, and only what one of them does in
// a way of its own is asked here. Nobody asks for its name. See docs/adr/0105-where-agents-run-is-a-connector-too.md.
type Engine interface {
	// Ways are the differences that are always the same.
	Ways() Ways
	// Command is how each call of it begins: its program, and where it finds the engine.
	Command() []string
	// Can is nil where it can start a container of this image now. Else help says what a person does, and is "" where its program is not on
	// this computer at all.
	Can(image string) (help string, err error)
	// Beside says that Agenity runs in a container itself, beside those that this engine starts.
	Beside() bool
	// Here is the name that its containers have for this computer where they run in a virtual machine, "" where they run on it.
	Here(system string) string
	// Stops is why no agent can work in a container of it, although it can start one, and what to do.
	Stops(Start) error
	// Ready comes before a container of an agent, and mostly has nothing to do. as is what As gives, nil where the container gets no number
	// of a person. tell hears it when somebody has to wait.
	Ready(image, owner string, as []string, tell func(string)) error
	// As gives the user of a container these numbers, those of the person on this computer.
	As(uid, gid int) []string
	// Flags are more arguments of `run` for an agent.
	Flags() []string
	// Machine is where its containers run. ask calls the engine with these arguments.
	Machine(ask func(args ...string) (string, error)) (Machine, error)
	// Jobs gives each round of checks a container without a network, nil where it cannot.
	Jobs(image, owner string) Jobs
}

// Ways are what an engine does in a way of its own. What is not said is what most do.
type Ways struct {
	// Turn: the one with the lowest number is asked first whether it can, and the first that can is taken.
	Turn int
	// Build is the command that makes the image of the agents, in a clone of the repository.
	Build string
	// Gives is what follows the mode of a mount, so that all in the folder belongs to the user of the container. "": it cannot.
	Gives string
	// Inside stands before a program that changes files of the users of its containers, without being root on the computer. nil: they never
	// had numbers that the person does not have.
	Inside []string
	// KeepsNames: a container that ended keeps its name until somebody removes it, and a new one does not get that.
	KeepsNames bool
	// HandsOn: its client hands a signal on to the program in the container, and stays until that ends.
	HandsOn bool
	// Cuts are the characters that its client removes in front of the name of a variable.
	Cuts string
}

// Start is what an engine has to know before it says whether an agent can work in its containers.
type Start struct {
	Image  string
	System string // as Go names it: linux, darwin
	Root   bool   // Agenity runs as root on a Linux, and not beside its agents
	Shares bool   // the agent reaches the tools of Agenity over a file of this computer
}

// Machine is where the containers of an engine run. That can be a virtual one.
type Machine struct {
	Cores, MemoryMiB int
	// NotLimited are the limits that it cannot set there: cpu, memory, pids.
	NotLimited []string
	// OwnRoot: root in a container is whoever started it, and nobody more.
	OwnRoot bool
}

// Jobs is a place on this computer for the rounds of checks.
type Jobs interface {
	Place
	Facts(context.Context) (Facts, error)
	Sweep(context.Context) error
	Says() Words
}

// Words are what a person reads about a place for checks on this computer.
type Words struct {
	Name string // as in a sentence
	Help string // what helps when it does not answer
	More string // what gives its containers more memory where they have a computer of their own, in front of "gives it more"
}

// engines are those that the image has.
var engines builtin.Tools[func() Engine]

// Bring adds an engine. file is the connector.yaml of its connector. Each Agenity gets one of its own from begin.
func Bring(file []byte, begin func() Engine) { engines.Register(file, begin) }

// HasEngine says whether the image has the engine of this connector.
func HasEngine(connector string) bool { return engines.Has(connector) }

// AgentImage is what each container of an agent runs.
const AgentImage = "chepherd-agent:latest"

// engineWorks says that the engine of this connector can start an agent here now, or why not.
func engineWorks(connector string) error {
	begin, is := engines.Of(connector)
	if !is {
		return errors.New("it is no part of Agenity any more")
	}
	help, err := begin().Can(AgentImage)
	if err != nil && help != "" {
		return errors.New(help)
	}
	return err
}

// Brought is an engine with its connector.
type Brought struct {
	Engine
	ID, Name string
}

// Engines are all that there are, in the order in which they are asked.
func Engines() (all []Brought) {
	for _, id := range engines.IDs() {
		begin, _ := engines.Of(id)
		all = append(all, Brought{begin(), id, engines.Name(id)})
	}
	slices.SortStableFunc(all, func(a, b Brought) int { return cmp.Compare(a.Ways().Turn, b.Ways().Turn) })
	return all
}

// Beside is the engine beside whose containers Agenity itself runs in one.
func Beside() (Brought, bool) {
	all := Engines()
	if i := slices.IndexFunc(all, Brought.Beside); i >= 0 {
		return all[i], true
	}
	return Brought{}, false
}

// ─── how an engine is called ─────────────────────────────────────

// ErrNoReply is that of a call that did not end in its time.
var ErrNoReply = errors.New("no answer in time")

// Replies is how long a short command of an engine may take. Only tests change it.
var Replies = time.Minute

// Ask runs a command and returns what it printed. Whoever waits for it does not hang when the engine does.
func Ask(limit time.Duration, command ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.WaitDelay = time.Second // what it started may hold the output open
	var out, said strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &said
	err := cmd.Run()
	if ctx.Err() != nil {
		err = ErrNoReply
	}
	if err != nil {
		err = fmt.Errorf("%s: %w %s", command[0], err, strings.TrimSpace(said.String()))
	}
	return out.String(), err
}
