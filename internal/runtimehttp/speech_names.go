package runtimehttp

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/agenity-org/agenity/internal/runtime"
)

// The best models that listen take no names with the sound, so they write "Igenity" and "talent
// mesh". named puts right only what can be nothing else: a word that no language has, and a name in
// parts. "Agency" stays, for a person can mean it; who gets the message knows that it was spoken.

var (
	soundsLikeItself = regexp.MustCompile(`(?i)\b(?:(?:a[ -]|[a-z]{0,2})gen{1,2}it(?:y|ie|ee)|[aei]g[ei]?n{1,2}it(?:y|ie|ee)?)\b`)
	word             = regexp.MustCompile(`[\p{L}\p{N}]+`)
)

const (
	mostParts   = 3 // words that one name can fall into
	shortestOne = 6 // letters: a shorter name in parts can be a sentence, as "to do"
)

func named(said string, names []string) string {
	said = soundsLikeItself.ReplaceAllString(said, runtime.Itself)
	whole := map[string]string{}
	for _, name := range names {
		if small := letters(name); len([]rune(small)) >= shortestOne && whole[small] == "" {
			whole[small] = name
		}
	}
	var b strings.Builder
	at, words := 0, word.FindAllStringIndex(said, -1)
	for i := 0; i < len(words); i++ {
		for n := min(mostParts, len(words)-i); n > 1; n-- {
			from, to := words[i][0], words[i+n-1][1]
			name := whole[letters(said[from:to])]
			if name == "" || strings.ContainsFunc(said[from:to], endsAPart) {
				continue
			}
			b.WriteString(said[at:from] + name)
			at, i = to, i+n-1
			break
		}
	}
	return b.String() + said[at:]
}

func endsAPart(c rune) bool {
	return !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != ' ' && c != '-'
}

func letters(of string) string { return strings.ToLower(strings.Join(word.FindAllString(of, -1), "")) }
