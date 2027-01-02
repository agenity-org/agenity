package delivery

import (
	"context"
	"fmt"
	"strings"

	"github.com/agenity-org/agenity/internal/forge"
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
// are tickets already.
func firstTicket(ctx context.Context, at Server, repo string) (int, error) {
	server, err := at.Name(repo)
	if err != nil {
		return 0, err
	}
	if fresh, err := at.Untouched(ctx, repo); err != nil || !fresh {
		return 0, err
	}
	return at.Ticket(ctx, repo, LineTitle, lineText(server), "", linePoints)
}

// ArrivedText is the text of that ticket in a project that ran before it came to Agenity (docs/adr/0056): it has commands of its
// own, and its code stays as it is. server is its Git server, as Name says it.
func ArrivedText(server string) string {
	command, file := lineCommand(server)
	return fmt.Sprintf(`**Why this comes first:** nobody has asked for it, and all that comes next rests on it. This project ran before it came to Agenity. From here on Agenity tries out each change by itself, and says no when something that worked is broken by it.

**Proven when:** a change that breaks something on purpose gets a red “Agenity: check”, and the next one that is right gets a green one.

**What:** %[1]s with the seven commands setup, check:fast, check, walk, build, deploy and undo, around the commands that this project has already (just, make, npm, a script).

**What stays as it is:** no line of the product code changes for this, and neither does its pipeline. A test that is red already is written down in this ticket and left out of check by its name, so that check is green for what works today.

**Where:** %[1]s and %[2]s, which run them; %[3]s, for the pipeline of the Git server, when it has none of its own.

**How:** in the folder of the repository, followed by the kind that fits best (web, go or python):

`+"```"+`
%[4]s go
agenity mise run check
`+"```"+`

**The check:** the commit has the status “Agenity: check” in green, and the difference to the main branch names no file of the product.
`, CommandsFile, lockFile, file, command)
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

func lineText(server string) string {
	command, file := lineCommand(server)
	command += " web"
	return fmt.Sprintf(`**Why this comes first:** nobody has asked for it, and all that you did ask for rests on it. From here on Agenity tries out each change by itself, and says no when something that worked is broken by it. Later on that costs days, and now it takes minutes.

**Proven when:** a change that breaks something on purpose gets a red “Agenity: check”, and the next one that is right gets a green one.

**What:** the project has its seven commands before its first feature: setup, check:fast, check, walk, build, deploy and undo. From then on Agenity runs setup and check by itself after each push, on the merge with the main branch.

**Where:** %[1]s and %[2]s, which run them; %[3]s, for the pipeline of the Git server.

**How:** in the folder of the repository, with go or python in place of web where that fits better:

`+"```"+`
%[4]s
agenity mise run check
`+"```"+`

It writes the files, and in an empty project the smallest beginning with one test. A project that has just, make or npm scripts keeps them. For another language write %[1]s yourself, with the same names. Then commit all of it and push.

If the test program of the project can write down which lines its tests have run, let the check do it: as coverage/lcov.info, coverage/coverage-final.json, out/coverage.out or coverage.xml, and never in a commit. Agenity reads it after each check and shows it.

**Not yet:** walk, deploy and undo say in one sentence that there is none yet. That is right until there is something to use and a place to put it.

**A walk through a page:** let it drive a browser with Playwright. Nobody installs that browser: agenity mise run walk brings the Chromium of the version in the lock file and a display that nobody sees, and so do the checks of Agenity.

**The check:** the commit has the status “Agenity: check” in green. Agenity gives it after it has run setup and check, broken the source files on purpose in a copy, and seen that check says no then. Whoever pushed is told. Only then this ticket is closed.
`, CommandsFile, lockFile, file, command)
}
