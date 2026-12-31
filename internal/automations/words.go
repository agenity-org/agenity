package automations

import (
	"regexp"

	"github.com/agenity-org/agenity/internal/persistence"
)

func lastDone(automation string) persistence.AutomationRunQuery {
	return persistence.AutomationRunQuery{Automation: automation, States: []string{string(Done)}, Limit: 1}
}

var (
	aPicture = regexp.MustCompile(`!\[([^\]]*)\]`)
	aLink    = regexp.MustCompile(`\[([^\[\]]*)\]\(\s*<?([^)\s>]*)>?[^)]*\)`)
	aNamed   = regexp.MustCompile(`(?m)^(\s{0,3})\[([^\]]+)\]:`) // [name]: address, which a picture or a link can use
	aMention = regexp.MustCompile("(^|[^\\w`/.@])@(\\w)")
	aTag     = regexp.MustCompile(`<([A-Za-z/!?])`)
	aCommand = regexp.MustCompile(`(?m)^(\s*)/([a-z])`) // a line that GitLab does something for
)

// harmless takes out of a text what does something by itself where the text is shown: a picture whose address
// tells somebody outside what the agent has read, a link that hides where it goes, HTML, a name that calls
// somebody, a command of the Git server. The words stay. Text between backticks loses it too: whether
// something is code each server says in its own way.
func harmless(text string) string {
	text = aTag.ReplaceAllString(text, "<\u200b$1")
	text = aPicture.ReplaceAllString(text, "(picture: $1) [$1]")
	text = aLink.ReplaceAllString(text, "$1 ($2)")
	text = aNamed.ReplaceAllString(text, "$1($2):")
	text = aMention.ReplaceAllString(text, "$1@\u200b$2")
	return aCommand.ReplaceAllString(text, "$1\u200b/$2")
}
