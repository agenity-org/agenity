package runtime

import (
	"slices"
	"strings"
	"unicode"
)

// NewProject is what Agenity itself asks for when the person wants a new project.
type NewProject struct {
	Name, Goal string
	Quote      *string // see Quoted
	Repository string  // one that exists
	Git        string  // the server on which the person wants a new one, "" when they named none
	Second     bool    // the person has said that it is to stand beside the project that is there
}

// Quoted is what the person said that belongs to a matter, out of all since something was passed on:
// each sentence that quote names, whole and in their own words. Whoever makes the quote is a model,
// which can change a word or invent one. So each sentence is looked up, and what nobody said is left
// out. A message of several lines was typed or pasted, and goes along as a whole: no model has to
// repeat a long log.
//
// An empty quote is on purpose: nothing belongs to the matter. Without one, nil, the model has
// forgotten it, and that must not take the person's own words away from the lead: their newest message
// of this turn goes along as it is, because it made the model act.
//
// With several people there is none: what somebody says to Agenity is theirs, and a project is read by all who are in it.
func (r *Runtime) Quoted(quote *string) []string {
	t := &r.itself
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.people != nil && t.people.Several() {
		return nil
	}
	if quote != nil {
		if is := t.said[t.nowLocked()]; is != nil {
			return belonging(is.words, *quote)
		}
		return nil
	}
	for _, h := range slices.Backward(t.now) {
		if h.From == "" {
			return []string{h.Text}
		}
	}
	return nil
}

func belonging(said []string, quote string) (all []string) {
	var named []string
	for _, one := range sentences(quote) {
		named = append(named, plainWords(one))
	}
	for _, message := range said {
		message = strings.TrimSpace(message)
		those := slices.DeleteFunc(sentences(message), func(one string) bool {
			is := plainWords(one)
			return !slices.ContainsFunc(named, func(n string) bool { return sameSentence(is, n) })
		})
		switch {
		case len(those) == 0:
		case strings.Contains(message, "\n"):
			all = append(all, message)
		default:
			all = append(all, strings.TrimSpace(strings.Join(those, "")))
		}
	}
	return all
}

// partOfOne is from how many bytes on a part of a sentence stands for the whole of it. A "no" is in
// too many of them.
const partOfOne = 12

func sameSentence(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	return a != "" && (a == b || len(a) >= partOfOne && strings.Contains(" "+b+" ", " "+a+" "))
}

// sentences cuts a text behind each mark that ends a sentence, and behind each line. Nothing gets
// lost: together they are the text.
func sentences(text string) (all []string) {
	letters, from := []rune(text), 0
	for i, l := range letters {
		last := i+1 == len(letters)
		// "3.5" and "example.org" go on behind their point. Scripts without spaces have marks of their own.
		ends := unicode.Is(unicode.Sentence_Terminal, l) && (last || l > unicode.MaxLatin1 || unicode.IsSpace(letters[i+1]))
		if last || ends || l == '\n' {
			all, from = append(all, string(letters[from:i+1])), i+1
		}
	}
	return all
}

// plainWords are the words of a sentence without what a model writes differently: capitals, marks and
// spaces.
func plainWords(sentence string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(sentence), func(l rune) bool {
		return !unicode.IsLetter(l) && !unicode.IsNumber(l) && !unicode.IsMark(l)
	}), " ")
}
