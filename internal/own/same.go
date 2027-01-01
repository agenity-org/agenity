package own

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Whether two sentences are one thing, written twice, or two things (docs/adr/0056, 14).

var (
	// aSpan is code in a sentence. aStar stands in place of a star in it, because there it dresses nothing up.
	aSpan = regexp.MustCompile("``?([^`]+)``?")
	aStar = "\ue000"
	// bold and slanted are how Markdown dresses words up.
	bold    = regexp.MustCompile(`(^|[\s("'\[{:-])\*\*(\S|\S.*?\S)\*\*($|[\s.,;:!?)"'\]}-])`)
	slanted = regexp.MustCompile(`(^|[\s("'\[{:-])\*([^\s*]|[^\s*][^*]*[^\s*])\*($|[\s.,;:!?)"'\]}-])`)
	// aTick is the box of a step: the step is the same when it is done.
	aTick = regexp.MustCompile(`((?:^| )\d{1,3}\.) \[[ x✓✔]?\] `)
	// joins stand between two letters of a word, of an address or of a number and make no other thing of it.
	joins = regexp.MustCompile(`([\pL\pM\pN])[./_:,'@&-]([\pL\pM\pN])`)
)

// Spelled are the words of a text as they count when it is asked whether two texts are one thing. These make no difference: capital letters, spaces, what
// nobody sees, bold and slanted letters and the sign of code, the kind of a dash and of quotation marks, the box of a step, and the signs with which the
// text ends (". ! , ; :"). Everything else does, so that C, C++ and C#, 5 and -5, < 3 and > 3, == and != stay different. In doubt they are two: then
// somebody sees one thing twice, and nothing gets lost.
//
// The marks in the tickets and the commits of others are made of this, so it does not change: each thing that was brought would come a second time. A
// better rule gets a mark with a name of its own beside "agenity-brought:", and whoever looks for a thing looks for both.
func Spelled(text string) []string {
	text = strings.Map(func(r rune) rune {
		switch {
		case r == '\ufe0e' || r == '\ufe0f' || unicode.Is(unicode.Cf, r) && r < 0xe0000: // nobody sees them. Those above tell two flags apart
			return -1
		case unicode.Is(unicode.Pd, r) || r == '−':
			return '-'
		case strings.ContainsRune("“”„‟«»＂", r):
			return '"'
		case strings.ContainsRune("‘’‚‛‹›", r):
			return '\''
		}
		return r
	}, text)
	text = strings.Join(strings.Fields(strings.ToLower(norm.NFC.String(text))), " ")
	text = strings.NewReplacer("…", "...", "<! --", "<!--").Replace(text)
	text = aSpan.ReplaceAllStringFunc(text, func(span string) string { return strings.ReplaceAll(strings.Trim(span, "`"), "*", aStar) })
	for was := ""; was != text; {
		was = text
		text = slanted.ReplaceAllString(bold.ReplaceAllString(text, "$1$2$3"), "$1$2$3")
	}
	text = aTick.ReplaceAllString(strings.ReplaceAll(text, aStar, "*"), "$1 ")
	words := strings.Fields(text)
	for len(words) > 1 && strings.Trim(words[len(words)-1], "!,;:") == "" {
		words = words[:len(words)-1]
	}
	if n := len(words); n > 0 {
		if short := strings.TrimRight(words[n-1], ".!,;:"); short != "" { // "cd .." does not end with a sentence
			words[n-1] = short
		}
	}
	return words
}

// Signs are the words of a text that have a sign which can make another thing of them, in the order of the alphabet: "c++", "-5", "<", "10%". What only
// builds a sentence or joins two words does not count.
func Signs(text string) (all []string) {
	for _, w := range Spelled(text) {
		w = strings.TrimRight(strings.TrimLeft(w, `"'([{`), `.,;:!?"')]}`)
		bare := w
		for range 2 { // "a-b-c" has a letter that stands between both
			bare = joins.ReplaceAllString(bare, "$1$2")
		}
		if bare != "-" && bare != "&" && strings.ContainsFunc(bare, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) }) {
			all = append(all, w)
		}
	}
	slices.Sort(all)
	return all
}
