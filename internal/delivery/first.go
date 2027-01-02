package delivery

import (
	"context"
	"fmt"
	"strings"

	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/kits"
)

// Server is the Git server of a repository, as far as this package needs it.
type Server interface {
	// Name is the server as a person calls it: "Forge", "Forge at git.example.org".
	Name(repo string) (string, error)
	// Untouched says that the repository has no ticket yet, open or closed.
	Untouched(ctx context.Context, repo string) (bool, error)
	// Ticket makes one and returns its number, also when it has no size or no type then. kind is one of ledger.Types, "" for none.
	Ticket(ctx context.Context, repo, title, text, kind string, points int) (int, error)
	// Comment writes under a ticket.
	Comment(ctx context.Context, repo string, ticket int, text string) error
	// Say puts a status at a commit: "pending", "success", "failure" or "error", and one sentence.
	Say(ctx context.Context, repo, commit, state, sentence string) error
	// Guard closes the main branch for a merge that is not good, at the server that Agenity runs itself
	// and nowhere else. green says that a check has said yes here once, so it can ask for that.
	Guard(ctx context.Context, repo, main string, green bool) error
}

// LineTitle is the first ticket of a new project. The person has not asked for it, so it says what they
// have of it.
const LineTitle = "Each change is tried out by itself before it counts"

const linePoints = 2

// firstTicket makes the first ticket of a repository that was made just now. It is 0 where there
// are tickets already. tests is who brings the browser for its tests, nothing for nobody.
func firstTicket(ctx context.Context, k kits.Set, at Server, repo string, tests browsers.By) (int, error) {
	server, err := at.Name(repo)
	if err != nil {
		return 0, err
	}
	if fresh, err := at.Untouched(ctx, repo); err != nil || !fresh {
		return 0, err
	}
	return at.Ticket(ctx, repo, LineTitle, lineText(k, server, tests), "", linePoints)
}

// ArrivedText is the text of that ticket in a project that ran before it came to Agenity (docs/adr/0056): it has commands of its
// own, and its code stays as it is. server is its Git server, as Name says it.
func ArrivedText(k kits.Set, server string) string {
	k = orAll(k)
	command, file := lineCommand(server)
	kinds := Stacks(k)
	if len(kinds) > 0 {
		command += " " + kinds[0]
	}
	return fmt.Sprintf(`**Why this comes first:** nobody has asked for it, and all that comes next rests on it. This project ran before it came to Agenity. From here on Agenity tries out each change by itself, and says no when something that worked is broken by it.

**Proven when:** a change that breaks something on purpose gets a red “Agenity: check”, and the next one that is right gets a green one.

**What:** %[1]s with the seven commands setup, check:fast, check, walk, build, deploy and undo, around the commands that this project has already (%[6]s, a script).

**What stays as it is:** no line of the product code changes for this, and neither does its pipeline. A test that is red already is written down in this ticket and left out of check by its name, so that check is green for what works today.

**Where:** %[1]s and %[2]s, which run them; %[3]s, for the pipeline of the Git server, when it has none of its own.

**How:** in the folder of the repository, followed by the kind that fits best (%[7]s):

`+"```"+`
%[4]s
agenity %[5]s
`+"```"+`

**The check:** the commit has the status “Agenity: check” in green, and the difference to the main branch names no file of the product.
`, k.CommandsFile(), lockOf(k), file, command, callOf(k, stepCheck), strings.Join(runnersOf(k), ", "), inOneLineOr(kinds))
}

// lockOf, callOf and runnersOf are for the texts here: what somebody reads stands in no fixed words.
func lockOf(k kits.Set) string {
	if k.Starts == nil || k.Starts.Lock == "" {
		return "the lock file of its tools"
	}
	return k.Starts.Lock
}

func callOf(k kits.Set, command string) string {
	if k.Starts == nil {
		return command
	}
	return k.Starts.Calls(command)
}

func runnersOf(k kits.Set) (all []string) {
	for _, one := range k.Runners() {
		if its := strings.Fields(one.Call); len(its) > 0 {
			all = append(all, its[0])
		}
	}
	return all
}

// lineCommand is what writes the commands of a project, and the file for the pipeline of its server. The command names the
// server where that one reads another file than most do: an address of somebody's own does not always tell it.
func lineCommand(server string) (command, file string) {
	command = "agenity commands"
	most, its := workflowOf(""), workflowOf("")
	for _, one := range forge.All() {
		if server != one.Name && !strings.HasPrefix(server, one.Name+" at ") {
			continue
		}
		if its = one.Workflow; its != nil && its.At != most.At {
			command += " --" + string(one.Kind)
		}
	}
	if its == nil {
		return command, "no file"
	}
	return command, its.At
}

func lineText(k kits.Set, server string, tests browsers.By) string {
	command, file := lineCommand(server)
	fits := ""
	if kinds := Stacks(k); len(kinds) > 0 {
		command += " " + kinds[0]
		if len(kinds) > 1 {
			fits = ", with " + inOneLineOr(kinds[1:]) + " in place of " + kinds[0] + " where that fits better"
		}
	}
	reports := []string{"coverage/lcov.info"}
	for _, one := range k.Kits {
		if len(one.Reports) > 0 {
			reports = append(reports, one.Reports[0].Name)
		}
	}
	walk := ""
	if tests.Has != "" {
		walk = fmt.Sprintf("**A walk through a page:** let it drive a browser with %s. Nobody installs that browser: agenity %s brings the %s of the version that the project names and a display that nobody sees, and so do the checks of Agenity.\n\n", tests.Name, callOf(k, stepWalk), tests.Has)
	}
	return fmt.Sprintf(`**Why this comes first:** nobody has asked for it, and all that you did ask for rests on it. From here on Agenity tries out each change by itself, and says no when something that worked is broken by it. Later on that costs days, and now it takes minutes.

**Proven when:** a change that breaks something on purpose gets a red “Agenity: check”, and the next one that is right gets a green one.

**What:** the project has its seven commands before its first feature: setup, check:fast, check, walk, build, deploy and undo. From then on Agenity runs setup and check by itself after each push, on the merge with the main branch.

**Where:** %[1]s and %[2]s, which run them; %[3]s, for the pipeline of the Git server.

**How:** in the folder of the repository%[6]s:

`+"```"+`
%[4]s
agenity %[5]s
`+"```"+`

It writes the files, and in an empty project the smallest beginning with one test. A project that has commands for %[7]s keeps them. For another language write %[1]s yourself, with the same names. Then commit all of it and push.

If the test program of the project can write down which lines its tests have run, let the check do it: as %[8]s, and never in a commit. Agenity reads it after each check and shows it.

**Not yet:** walk, deploy and undo say in one sentence that there is none yet. That is right until there is something to use and a place to put it.

%[9]s**The check:** the commit has the status “Agenity: check” in green. Agenity gives it after it has run setup and check, broken the source files on purpose in a copy, and seen that check says no then. Whoever pushed is told. Only then this ticket is closed.
`, k.CommandsFile(), lockOf(k), file, command, callOf(k, stepCheck), fits, inOneLineOr(runnersOf(k)), inOneLineOr(reports), walk)
}
