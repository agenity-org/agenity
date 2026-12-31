package automations

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/agenity-org/agenity/internal/persistence"
)

func lastDone(automation string) persistence.AutomationRunQuery {
	return persistence.AutomationRunQuery{Automation: automation, States: []string{string(Done)}, Limit: 1}
}

// apart is a sign that nobody sees, between two that begin something when they stand side by side.
const apart = "\u200b"

var (
	oneEnd = strings.NewReplacer("\r\n", "\n", "\r", "\n")
	// A link and a picture say where they lead behind "](", or in a line of its own behind "]:". There is no third way.
	places = strings.NewReplacer("](", "] (", "]:", "] :")
	// <a> is HTML, and hides an address too. &#64; is a sign that is there only when the text is shown.
	begins = regexp.MustCompile(`(<)([A-Za-z/!?])|(&)(#?[0-9A-Za-z]+;)`)
	// What stands behind the fence of a block names the program that draws it.
	fence = regexp.MustCompile("(`{3,}|~{3,})([ \t]*[^`~\\s" + apart + "])")
	calls = regexp.MustCompile(`[0-9A-Za-z]?@` + apart + `?`)
	// A Git server and its helpers do something for a line that begins with /close, some also behind other signs.
	command = regexp.MustCompile(`(?m)^([^\pL\pN\n]*/)([A-Za-z])`)
	formula = regexp.MustCompile(`(\\)([A-Za-z])`)
)

// harmless takes out of a text what does something by itself where the text is shown: a picture whose address tells
// somebody outside what the agent has read, a link that hides where it goes, HTML, a name that calls somebody, a command of
// the Git server. It does not look for those, which each server reads in its own way: it parts the signs without which
// none of them can begin, wherever they stand, also in code. The words stay, and an address stands there to be read.
func harmless(text string) string {
	text = strings.Map(func(c rune) rune {
		if unicode.IsControl(c) && c != '\n' && c != '\t' || unicode.Is(unicode.Bidi_Control, c) {
			return -1 // a server can leave it out, and then its neighbours stand side by side
		}
		return c
	}, oneEnd.Replace(strings.ToValidUTF8(text, "")))
	text = begins.ReplaceAllString(places.Replace(text), "$1$3"+apart+"$2$4")
	text = fence.ReplaceAllString(text, "$1"+apart+"$2")
	text = calls.ReplaceAllStringFunc(text, func(at string) string {
		if at[0] != '@' { // an address of mail
			return at
		}
		return "@" + apart
	})
	if strings.Contains(text, "$") {
		text = formula.ReplaceAllString(text, "$1"+apart+"$2")
	}
	return command.ReplaceAllString(text, "$1"+apart+"$2")
}

// line is one line that says something about a run, with words of others in it.
func line(words string) string { return harmless(cut(inOneLine(words), mostLine)) }
