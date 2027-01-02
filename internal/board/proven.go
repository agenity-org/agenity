package board

import (
	"context"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/ledger"
)

// When a ticket is proven stands in its text, in a line of its own that begins with "Proven when:".
// So whoever works with the ticket reads it, with whatever program (docs/adr/0035).

const mostProven = 600 // characters of that line

var (
	// Up to the next empty line. A person can also write it as a heading with the words below it.
	provenLine = regexp.MustCompile(`(?im)^[ \t]*(?:[>*+-][ \t]+)?(?:#{1,6}[ \t]*)?[*_]{0,3}proven when\b[*_ \t]*(?::[*_]{0,3}|\n)[ \t]*\n?(.*(?:\n[ \t]*\S.*)*)`)
	manySpaces = regexp.MustCompile(`\s+`)
	needsLine  = regexp.MustCompile(`(?im)^[ \t]*(?:[>*+-][ \t]+)?(?:#{1,6}[ \t]*)?[*_]{0,3}needs[*_ \t]*:[*_ \t]*[^\s*_]`)

	lineEnds    = strings.NewReplacer("\r\n", "\n", "\r", "\n")
	ticketNamed = regexp.MustCompile(`(?:^|[\s,;(*_])#(\d{1,9})\b`) // and none of another repository: "shop/web#3"
)

// ProvenWhen is what the text of a ticket says about its proof, "" when it says nothing.
func ProvenWhen(text string) string {
	text = Signature.ReplaceAllString(lineEnds.Replace(text), "")
	found := provenLine.FindStringSubmatch(text)
	if found == nil {
		return ""
	}
	return inOneLine(found[1])
}

// SaysNeeds is whether the text of a ticket names what has to be there before the work can begin: "Needs: #3, #7", or
// "Needs: nothing" (docs/adr/0047, point 8).
func SaysNeeds(text string) bool { return needsLine.MatchString(lineEnds.Replace(text)) }

// Needed are the tickets of the same repository that it names there, in their order.
func Needed(text string) (all []int) {
	text = lineEnds.Replace(text)
	at := needsLine.FindStringIndex(text)
	if at == nil {
		return nil
	}
	line, _, _ := strings.Cut(text[at[1]-1:], "\n")
	for _, m := range ticketNamed.FindAllStringSubmatch(line, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && !slices.Contains(all, n) {
			all = append(all, n)
		}
	}
	return all
}

func inOneLine(words string) string {
	words = strings.TrimSpace(manySpaces.ReplaceAllString(words, " "))
	if runes := []rune(words); len(runes) > mostProven {
		words = strings.TrimSpace(string(runes[:mostProven])) + " …"
	}
	return words
}

// WithProvenWhen is a text that says it with these words, in the place of what it said before.
// Without words it says nothing about it any more.
func WithProvenWhen(text, words string) string {
	text = strings.TrimSpace(Signature.ReplaceAllString(lineEnds.Replace(text), ""))
	line := ""
	if words = inOneLine(words); words != "" {
		line = "**Proven when:** " + words
	}
	if at := provenLine.FindStringIndex(text); at != nil {
		return strings.TrimSpace(strings.TrimSpace(text[:at[0]]) + "\n\n" + strings.TrimSpace(line+"\n\n"+strings.TrimSpace(text[at[1]:])))
	}
	return strings.TrimSpace(text + "\n\n" + line)
}

const typeColor = "0e8a86"

// Type writes at an issue what type of ticket it is. "" takes that away.
func (b *Board) Type(ctx context.Context, number int, name string) error {
	if name != "" && ledger.Colour(name) == "" {
		return Refusal{Status: http.StatusBadRequest, Words: "The type of a ticket is one of " + strings.Join(ledger.Types, ", ") + "."}
	}
	if name != "" {
		name = typeLabel + name
	}
	return b.explain(ctx, b.marks(ctx, number, Label{Name: name, Color: typeColor}, func(l Label) bool { return typeOf(l.Name) != "" }), number, true)
}
