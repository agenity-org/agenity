// Package delivery is the line of a project: seven commands that stand in its repository, and the
// round that Agenity runs with them after each push of an agent (docs/adr/0030).
//
// The commands are the user's. They stand in one file, run without Agenity, and what stands behind
// them is free. Agenity, the pipeline of the Git server and a person call the same ones. Which program
// runs them, and how a project in each language is built and tested, the connectors say (package kits).
package delivery

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/kits"
)

// Names are the seven commands, in the order in which a change meets them.
var Names = []string{"setup", "check:fast", "check", "walk", "build", "deploy", "undo"}

// None is the exit code of a command that the project does not have yet. It says so in one sentence,
// and it is no pass. Only for the walk, which comes later in a project, a round goes on after it.
const None = kits.None

// NoStarter is what a person and an agent read where nothing runs the commands of a project.
const NoStarter = "nothing is set up that runs the commands of a project. A person chooses it under Connectors, at Build and test"

// Wanted is what `agenity commands` is asked for.
type Wanted struct {
	Stack  string     // "" for what the files say
	Server forge.Kind // of the repository, "" when nobody knows it
	Kits   kits.Set   // of the project, all when it is empty

	// NoWorkflow leaves the workflow file out: the Git server lets no agent push one.
	NoWorkflow bool
}

// Written is what it did.
type Written struct {
	Files []string // that are new, or got something new
	Lacks []string // the commands that the project does not have yet
	Notes []string // what a person or an agent still has to do
}

// Stacks are the languages with which a project can begin.
func Stacks(k kits.Set) (all []string) {
	for _, one := range k.Known() {
		all = append(all, one.Part)
	}
	return all
}

// orAll is the set of a project, and every kit where nobody has said one.
func orAll(k kits.Set) kits.Set {
	if len(k.Kits) == 0 {
		return kits.All()
	}
	return k
}

// WriteLine writes the seven commands and the workflow file into the repository in a folder. What is
// there stays: no file is replaced, and a command that is there is left as it is. An empty project
// gets the smallest beginning of its stack too, with one test, so that there is something to check.
func WriteLine(dir string, want Wanted) (w Written, err error) {
	k := orAll(want.Kits)
	if k.Starts == nil {
		return w, errors.New(NoStarter)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return w, err
	}
	defer root.Close()
	p := place{root}
	stack := cmp.Or(want.Stack, p.stack(k))
	its := k.For(stack)
	switch {
	case stack == "":
		if off := kits.All().For(p.stack(kits.All())); off != nil {
			return w, fmt.Errorf("the language of this project, %s, is switched off for it. A person switches it on under Connectors, at Build and test. Without it write the commands into %s yourself", off.Part, k.Starts.File)
		}
		var all []string
		for _, one := range k.Known() {
			all = append(all, cmp.Or(one.Says, one.Part))
		}
		if len(all) == 0 {
			return w, errors.New("no language is set up, so Agenity can begin with none. Write the commands into " + k.Starts.File + " yourself")
		}
		return w, errors.New("nothing here says what the project is built with. Name it: " + inOneLineOr(all))
	case its == nil || len(its.Projects) == 0:
		return w, fmt.Errorf("%q is not known. Agenity can begin with %s; for anything else write the commands into %s yourself", stack, strings.Join(Stacks(k), ", "), k.Starts.File)
	}
	if p.stack(k) == "" {
		if err := w.begin(p, its); err != nil {
			return w, err
		}
	}
	commands, tools := p.commands(k, its)
	if err := w.commands(p, k.Starts, commands, tools); err != nil {
		return w, err
	}
	flow := workflowOf(want.Server)
	if flow == nil || k.Starts.Pipeline.Fetch == nil {
		w.Notes = append(w.Notes, "There is no file for the pipeline of the Git server: nothing that Agenity writes runs there. Nothing is missing for the checks: Agenity runs them itself after each push.")
		return w, nil
	}
	name := flow.At
	if there := p.Read(name); there == "" && want.NoWorkflow {
		w.Notes = append(w.Notes, "Left out: "+name+". The Git server takes no push of an agent with a change of a workflow until the person allows it, under Connectors. "+
			"Nothing is missing for the checks: Agenity runs them itself after each push. When it is allowed: agenity commands --workflow")
	} else if there == "" {
		err = w.put(p, name, textOf(flow, k.Starts))
	} else if !strings.Contains(there, k.Starts.Calls(stepCheck)) {
		w.Notes = append(w.Notes, name+" was there already and stays as it is. It does not call the commands: let it run `"+k.Starts.Calls(stepSetup)+"` and `"+k.Starts.Calls(stepCheck)+"`.")
	}
	return w, err
}

func inOneLineOr(names []string) string {
	if n := len(names); n > 1 {
		return strings.Join(names[:n-1], ", ") + " or " + names[n-1]
	}
	return strings.Join(names, "")
}

// put writes a file that is not there.
func (w *Written) put(p place, name, text string) error {
	if dir := path.Dir(name); dir != "." {
		if err := p.root.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := p.root.WriteFile(name, []byte(text), 0o644); err != nil {
		return err
	}
	w.Files = append(w.Files, name)
	return nil
}

// begin writes the smallest beginning of a stack.
func (w *Written) begin(p place, its *kits.Kit) error {
	const start = "start"
	has := its.Files != nil
	if has {
		_, err := fs.Stat(its.Files, start)
		has = err == nil
	}
	if !has {
		w.Notes = append(w.Notes, "Only the commands are written: nobody has said how a program in "+cmp.Or(its.Says, its.Part)+" begins. Begin it in the way that is usual there, with "+inOneLineOr(its.Projects)+" at the top and one test.")
		return nil
	}
	return fs.WalkDir(its.Files, start, func(at string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		name := strings.TrimSuffix(strings.TrimPrefix(at, start+"/"), ".tmpl")
		text, err := fs.ReadFile(its.Files, at)
		if err != nil {
			return err
		}
		if there := p.Read(name); name == ".gitignore" && there != "" {
			more := missingLines(there, string(text))
			if more == "" {
				return nil
			}
			return w.put(p, name, strings.TrimRight(there, "\n")+"\n"+more)
		}
		if p.Has(name) {
			return nil
		}
		return w.put(p, name, string(text))
	})
}

func missingLines(there, wanted string) (more string) {
	has := strings.Fields(there)
	for line := range strings.Lines(wanted) {
		if !slices.Contains(has, strings.TrimSpace(line)) {
			more += line
		}
	}
	return more
}

// commands writes the file with the commands, or adds to the one that is there what it lacks.
func (w *Written) commands(p place, starts *kits.Launcher, commands []kits.Command, tools []kits.Locked) error {
	there := p.Read(starts.File)
	wrote, err := starts.Writes(kits.Writing{There: there, Locked: starts.Lock != "" && p.Has(starts.Lock), Commands: commands, Tools: tools})
	if err != nil {
		return err
	}
	for _, c := range commands {
		if c.Lacks != "" && !starts.Has(there, c.Name) {
			w.Lacks = append(w.Lacks, c.Name)
		}
	}
	w.Notes = append(w.Notes, wrote.Notes...)
	for _, one := range [][2]string{{starts.File, wrote.File}, {starts.Lock, wrote.Lock}} {
		if one[0] != "" && one[1] != "" {
			if err := w.put(p, one[0], one[1]); err != nil {
				return err
			}
		}
	}
	return nil
}

var numbersOnly = regexp.MustCompile(`^v?(\d+(?:\.\d+){0,2})$`)

// names is the version of a tool that the project says in a file of its own, "" when it says none, or one
// that only its own program understands (lts/*).
func (p place) names(tool kits.Tool) string {
	for _, file := range tool.Named {
		if is := numbersOnly.FindStringSubmatch(strings.TrimSpace(p.Read(file))); is != nil {
			return is[1]
		}
	}
	return ""
}

var does = map[string]string{
	"setup":      "Get what the other commands need, exactly as the lock files name it",
	"check:fast": "Before each push: format, types, the near tests",
	"check":      "All checks. What is red here is not done",
	"walk":       "Use the running program as its user does",
	"build":      "Make what is deployed",
	"deploy":     "Put a build where its users are",
	"undo":       "Go back to the build before",
}

var lacking = map[string]string{
	"setup":      "This project has no setup yet: say here how to get what it needs.",
	"check:fast": "This project has no fast check yet: put the checks here that take seconds.",
	"check":      "This project has no check yet: it needs a test that fails when the program is wrong.",
	"walk":       "This project has no walk yet: a walk uses the running program as its user does.",
	"build":      "This project has no build yet: say here how to make what is deployed.",
	"deploy":     "This project is deployed nowhere yet: say here how to put a build there.",
	"undo":       "This project has no way back yet: say here how to go back to the build before.",
}

// ─── what is there ───────────────────────────────────────────────

// place is a repository in a folder. It is the kits.Place that a kit looks into.
type place struct{ root *os.Root }

func (p place) Has(name string) bool { _, err := p.root.Stat(name); return err == nil }

func (p place) read(name string) string { return p.Read(name) }

func (p place) Read(name string) string {
	b, err := p.root.ReadFile(name)
	if err != nil {
		return ""
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// stack is the language whose file lies at the top, "" for none that is known.
func (p place) stack(k kits.Set) string {
	for _, one := range k.Known() {
		if slices.ContainsFunc(one.Projects, p.Has) {
			return one.Part
		}
	}
	return ""
}

// runner is a file with commands that a project has already.
type runner struct {
	*kits.Runner
	from *kits.Kit
	says map[string]string // its commands, and what each does, "" where nobody read it
}

func (r runner) has(name string) bool { _, is := r.says[name]; return is }

// runners are those of the project, the one that says most about its work first.
func (p place) runners(k kits.Set) (all []runner) {
	for _, one := range k.Kits {
		if one.Runner == nil || one.Runner.Named == nil {
			continue
		}
		for _, name := range one.Runner.Files {
			if text := p.Read(name); text != "" {
				if says := one.Runner.Named(text); len(says) > 0 {
					all = append(all, runner{one.Runner, one, says})
				}
				break
			}
		}
	}
	return all
}

// theirs are the names under which other runners have one of the seven.
var theirs = map[string][]string{
	"setup":      {"setup", "bootstrap", "deps"},
	"check:fast": {"check:fast", "check-fast", "lint"},
	"check":      {"check", "ci", "verify"},
	"walk":       {"walk", "e2e", "test:e2e", "test-e2e"},
	"build":      {"build"},
	"deploy":     {"deploy"},
	"undo":       {"undo", "rollback"},
}

// commands are the seven for this project, and the tools that they need: what its own runner has,
// then what its stack has, and a sentence for the rest.
func (p place) commands(k kits.Set, its *kits.Kit) (all []kits.Command, tools []kits.Locked) {
	comes := func(from *kits.Kit, t kits.Tool) {
		if names := p.names(t); names != "" && names != t.Version {
			tools = append(tools, kits.Locked{Name: t.Name, Version: names, Theirs: true})
			return
		}
		lock := ""
		if from.Files != nil && k.Starts.Lock != "" {
			text, _ := fs.ReadFile(from.Files, "locks/"+k.Starts.Lock+".tmpl")
			lock = string(text)
		}
		tools = append(tools, kits.Locked{Name: t.Name, Version: t.Version, Lock: lock})
	}
	for _, t := range its.Tools {
		comes(its, t)
	}
	var usual map[string]kits.Command
	if its.Commands != nil {
		usual = its.Commands(p)
	}
	var used []*kits.Kit // those whose runner stands in one of the commands
	runners := p.runners(k)
	for _, name := range Names {
		c := kits.Command{}
		for _, r := range runners {
			if c.Run = r.calls(name); c.Run != nil {
				if r.Tool != nil && !slices.Contains(used, r.from) {
					used = append(used, r.from)
				}
				break
			}
		}
		if ours, is := usual[name]; c.Run == nil && is {
			c = ours
		}
		c.Name, c.Does = name, does[name]
		if c.Run == nil {
			c.Lacks = lacking[name]
		}
		if name != "setup" && name != "deploy" && name != "undo" && all[0].Lacks == "" {
			c.Needs = "setup"
		}
		all = append(all, c)
	}
	for _, from := range used {
		comes(from, *from.Runner.Tool)
	}
	return all, tools
}

func (r runner) calls(name string) []string {
	if slices.Contains(r.Not, name) {
		return nil
	}
	for _, n := range theirs[name] {
		if !r.has(n) {
			continue
		}
		run := []string{r.Call + n}
		if says := r.says[n]; name == "check" && says != "" && !strings.Contains(says, "test") && r.has("test") {
			run = append(run, r.Call+"test") // `check` is there the types alone
		}
		return run
	}
	if name != "check" || !r.has("test") {
		return nil
	}
	var run []string
	for _, n := range []string{"lint", "typecheck", "types", "test"} {
		if r.has(n) {
			run = append(run, r.Call+n)
		}
	}
	return run
}

// ─── the workflow files ──────────────────────────────────────────

// workflowOf is the file with which a server runs something by itself, nil when there is none for it. Where nobody knows the
// server, it is the one that most of them read.
func workflowOf(server forge.Kind) *forge.Workflow {
	if its, known := forge.Of(server); known {
		return its.Workflow
	}
	for _, its := range forge.All() {
		if its.Workflow != nil {
			return its.Workflow
		}
	}
	return nil
}

var (
	fetches = regexp.MustCompile(`(?m)^( *)\{fetch_([\w-]+) (\S+)\}\n`)
	running = regexp.MustCompile(`\{run ([\w:-]+)\}`)
)

// textOf is the text of a workflow with the program in it that runs the commands. Who has written one of these texts before that program
// could be another one has called it by its name: {<name>}, {fetch_<name> <folder>}.
func textOf(its *forge.Workflow, starts *kits.Launcher) string {
	text := fetches.ReplaceAllStringFunc(its.Text, func(line string) string {
		at := fetches.FindStringSubmatch(line)
		if at[2] != "runner" && at[2] != starts.Name {
			return line
		}
		return starts.Pipeline.Fetch(at[1], at[3])
	})
	text = running.ReplaceAllStringFunc(text, func(call string) string { return starts.Calls(running.FindStringSubmatch(call)[1]) })
	return strings.NewReplacer("{runner}", starts.Name, "{runner_version}", starts.Version, "{runner_file}", starts.File, "{runner_bin}", starts.Pipeline.Bin,
		"{runner_trusts}", starts.Pipeline.Trusts, "{"+starts.Name+"}", starts.Version, "{none}", strconv.Itoa(None)).Replace(text)
}
