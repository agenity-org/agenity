// Package credential sees whether a text gives a password, a key or the number of a card away (docs/adr/0042, 4).
// Whatever is noted, kept, found or handed on goes through it, so there is one answer to one sentence.
//
// They are rules and no model. They look for the name of a secret, in the languages that people write here, and then
// for what is said to be its value, however plain that is: "The password is sunflower". A rule about passwords names
// none, and is let through: "Never write a password into a repository".
//
// There are two measures. A sentence of the person is noted only when it is plain that it gives nothing away, and
// rather one too many is refused (Said). In a long text of somebody else a line is left out when it is plain that it
// does (Written): a page about passwords has to stay a page.
package credential

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Said says whether a sentence of a person can give a secret away.
func Said(text string) bool { return len(In(text)) > 0 }

// In finds the places in what a person said that can give a secret away: the sentence, and the few words after it that
// can be the value.
func In(text string) [][2]int { return look(text, true) }

// Written says whether a text of somebody else gives a secret away.
func Written(text string) bool { return len(look(text, false)) > 0 }

// Key says whether a key stands in a text that is not made of sentences, as a program is: by how it looks, whatever stands around it.
func Key(text string) bool { return keys.MatchString(text) }

// LeftOut stands in place of a line that gives a secret away.
const LeftOut = "(Left out here: this line looks as if it held a password or a key.)"

// Without is a text of somebody else without the lines that give a secret away. It has as many lines as before.
func Without(text string) string {
	places := look(text, false)
	if len(places) == 0 {
		return text
	}
	lines, at := strings.SplitAfter(text, "\n"), 0
	for i, line := range lines {
		end := at + len(line)
		if slices.ContainsFunc(places, func(p [2]int) bool { return p[0] < end && at < p[1] }) && strings.TrimSpace(line) != "" {
			lines[i] = LeftOut
			if strings.HasSuffix(line, "\n") {
				lines[i] += "\n"
			}
		}
		at = end
	}
	return strings.Join(lines, "")
}

// Answers says whether these few words can be a secret that somebody was asked for: "What is the password?", "Sunflower".
func Answers(question, answer string) bool {
	all, words := segments(question), tokens(fold(answer))
	if len(all) == 0 || len(words) == 0 || len(words) > 6 || polite.has(words[0].word) {
		return false
	}
	asks := all[len(all)-1].text
	if said := padded(fold(answer)); !strings.ContainsAny(asks, "?؟") || rules.MatchString(said) || rulesThere.MatchString(said) {
		return false
	}
	for _, names := range []*regexp.Regexp{sure, maybe, codes} {
		for _, m := range names.FindAllStringSubmatchIndex(asks, -1) {
			if n := (name{before: asks[:m[2]], is: asks[m[2]:m[3]], after: asks[m[3]:]}); !n.isOther() {
				return true
			}
		}
	}
	return false
}

// hasOne is false for nearly every text, and quick: a name of a secret has one of these in it.
func hasOne(text string) bool {
	return slices.ContainsFunc(stems, func(s string) bool { return strings.Contains(text, s) }) ||
		slices.ContainsFunc(small, func(s string) bool {
			for from := 0; ; {
				at := strings.Index(text[from:], s)
				if at < 0 {
					return false
				}
				at += from
				if from = at + len(s); (at == 0 || !isLetter(text[at-1])) && (from == len(text) || !isLetter(text[from])) {
					return true
				}
			}
		})
}

func isLetter(b byte) bool { return b >= 'a' && b <= 'z' }

// These need no name: nothing else looks like it.
var (
	keys = regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE|\b(?:sk-|[sr]k_(?:live|test)_|whsec_|npm_|hf_|gh[opsu]_|github_pat_|glpat-|xox[abps]-|AKIA|AIza|eyJ)[A-Za-z0-9_-]{8,}`)
	// STRIPE_KEY=…, as in a file of settings. The value has letters and digits, and is not the name of another variable.
	setting = regexp.MustCompile(`(?m)^[ \t>*-]*(?:export[ \t]+)?[A-Z][A-Z0-9_]*(?:KEY|TOKEN|SECRET|PASSWORD|PASSWD|PWD)[ \t]*=[ \t]*["']?([A-Za-z0-9+/=_.-]{12,})["']?[ \t]*\r?$`)
	inURL   = regexp.MustCompile(`\b[a-z][a-z0-9+.-]*://[^/\s:@<>{}$*]*:([^/\s:@<>{}$*]+)@`)
	card    = regexp.MustCompile(`\p{Nd}{4}[ -]?\p{Nd}{4,6}[ -]?\p{Nd}{4,5}(?:[ -]?\p{Nd}{1,4}){0,2}`)
)

// isCard counts the digits of a number as cards do (Luhn), so that hardly another one is taken for one.
func isCard(number string) bool {
	sum, n := 0, 0
	for i := len(number) - 1; i >= 0; i-- {
		if number[i] < '0' || number[i] > '9' {
			continue
		}
		d := int(number[i] - '0')
		if n%2 == 1 {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
		n++
	}
	return n >= 13 && n <= 19 && sum%10 == 0 && strings.ContainsAny(number[:1], "23456")
}

// fold writes a text in one way: small letters without accents, one form of each Arabic letter, our digits.
func fold(text string) string {
	if !beyond.MatchString(text) {
		return strings.ToLower(text)
	}
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range norm.NFKD.String(strings.ToLower(text)) {
		switch {
		case r < 0x80:
		case r >= 0x300 && r <= 0x36f, r >= 0x64b && r <= 0x65f, r == 0x670, r == 0x640, r == 0x93c, unicode.Is(unicode.Cf, r):
			continue
		case r == 'ı':
			r = 'i'
		case r == 'ة' || r == 'ہ' || r == 'ھ' || r == 'ۃ':
			r = 'ه'
		case r == 'ى' || r == 'ی':
			r = 'ي'
		case r == 'ک':
			r = 'ك'
		case r >= 0x660 && r <= 0x669:
			r -= 0x660 - '0'
		case r >= 0x6f0 && r <= 0x6f9:
			r -= 0x6f0 - '0'
		case r >= 0x966 && r <= 0x96f:
			r -= 0x966 - '0'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// segment is a sentence, or a line, where it stands.
type segment struct {
	from, to int
	text     string // folded
}

func segments(text string) (all []segment) {
	at, end := 0, false // whether a sentence has ended, but for the space behind it
	add := func(to int) {
		if strings.TrimSpace(text[at:to]) != "" {
			all = append(all, segment{at, to, fold(text[at:to])})
		}
		at, end = to, false
	}
	space := false
	for i, r := range text {
		switch {
		case r == '\n':
			add(i + 1)
		case unicode.IsSpace(r):
			space = end
			continue
		case end && space:
			add(i)
		}
		space = false
		if strings.ContainsRune(".!?؟।۔;", r) {
			end = true
		} else if !strings.ContainsRune(")\"'”“»’*_`", r) {
			end = false
		}
	}
	add(len(text))
	return all
}

func look(text string, said bool) (places [][2]int) {
	for _, r := range []*regexp.Regexp{keys, inURL} {
		for _, m := range r.FindAllStringSubmatchIndex(text, -1) {
			if len(m) < 4 || !harmless(fold(text[m[2]:m[3]])) {
				places = append(places, [2]int{m[0], m[1]})
			}
		}
	}
	for _, m := range setting.FindAllStringSubmatchIndex(text, -1) {
		if v := (token{word: fold(text[m[2]:m[3]])}); v.isCode() && !isCalled.MatchString(v.word) && !harmless(v.word) {
			places = append(places, [2]int{m[0], m[1]})
		}
	}
	for _, m := range card.FindAllStringIndex(text, -1) {
		if isCard(fold(text[m[0]:m[1]])) {
			places = append(places, [2]int{m[0], m[1]})
		}
	}
	if !hasOne(fold(text)) { // most texts end here
		return places
	}
	all := segments(text)
	for i, s := range all {
		if !hasOne(s.text) {
			continue
		}
		gives, open := s.gives(said)
		next := ""
		if i+1 < len(all) {
			next = all[i+1].text
		}
		switch few := isFew(next, said); {
		case gives && open && few, !gives && open && few: // "The password of the till? Sunflower."
			places = append(places, [2]int{s.from, all[i+1].to})
		case gives:
			from := s.from
			if i > 0 && said && itIs.MatchString(strings.TrimLeft(before(s.text), " ")) && isFew(all[i-1].text, true) { // "Sunflower. That's the password."
				from = all[i-1].from
			}
			places = append(places, [2]int{from, s.to})
		}
	}
	return append(places, inTables(text)...)
}

// before is what stands before the name of a secret in a sentence.
func before(text string) string {
	if m := sure.FindStringSubmatchIndex(text); m != nil {
		return text[:m[2]]
	}
	return ""
}

// isFew says whether the next sentence is only a few words that can be the value.
func isFew(next string, said bool) bool {
	words := tokens(next)
	if len(words) == 0 || len(words) > 4 {
		return false
	}
	if !said {
		return len(words) == 1 && words[0].isCode()
	}
	return !polite.has(words[0].word) && !leads.has(words[0].word)
}

// gives says whether a sentence gives a secret away. open says that it names one, and that its value can come after it.
func (s segment) gives(said bool) (gives, open bool) {
	ends := strings.TrimRight(s.text, " \t\n\"'*_`”“»")
	asks := strings.HasSuffix(ends, ":") || strings.HasSuffix(ends, "?") || strings.HasSuffix(ends, "؟") || strings.HasSuffix(ends, "=")
	near, named := 200, 0 // bytes on each side of a name, and names
	if said {
		near = 800
	}
	for _, kind := range []struct {
		names *regexp.Regexp
		sure  bool
	}{{sure, true}, {maybe, false}, {codes, false}} {
		if kind.names == codes && !said {
			continue
		}
		for _, m := range kind.names.FindAllStringSubmatchIndex(s.text, -1) {
			n := name{before: s.text[:m[2]], is: s.text[m[2]:m[3]], after: s.text[m[3]:], sure: kind.sure}
			if named++; said && named > mostNames {
				return true, false
			}
			n.cut(near)
			if n.isOther() || kind.names == codes && !n.isNumber() {
				continue
			}
			if said && n.isSaid() || !said && n.isWritten() {
				return true, asks // the value stands here, so the next sentence is another matter
			}
			open = open || asks || said && kind.sure && !n.many()
			gives = gives || said && kind.sure && !n.many() && !n.isRule()
		}
	}
	return gives, open
}

// name is the name of a secret in a sentence.
type name struct {
	before, is, after string
	sure              bool // it means nothing else, as "password" does and "key" does not
}

// mostNames is how many a sentence of a person can have. One with more is no sentence, and nobody notes it.
const mostNames = 50

// cut leaves only so many bytes on each side, in whole words. A file can be one line of a megabyte with thousands of names
// in it.
func (n *name) cut(around int) {
	if from := len(n.before) - around; from > 0 {
		if at := strings.IndexFunc(n.before[from:], unicode.IsSpace); at >= 0 {
			from += at
		}
		n.before = strings.ToValidUTF8(n.before[from:], "")
	}
	if len(n.after) > around {
		to := around
		if at := strings.LastIndexFunc(n.after[:to], unicode.IsSpace); at > 0 {
			to = at
		}
		n.after = strings.ToValidUTF8(n.after[:to], "")
	}
}

// isOther says that this is something else: a password manager, the key point.
func (n name) isOther() bool {
	next, _, _ := strings.Cut(strings.TrimLeft(n.after, " -"), " ")
	return others.has(trimmed(next)) || otherWord.MatchString(n.is) || ofOther.MatchString(n.before)
}

// isNumber says whether a number stands right behind this code, or is said to be it.
func (n name) isNumber() bool {
	before := tokens(n.before)
	_, after := n.behind()
	if len(before) > 0 && ofThings.has(before[len(before)-1].word) {
		return false
	}
	for i, t := range after {
		if (t.isCode() || inGroups(after[i:])) && !t.counts(after[i+1:]) {
			return i == 0 || is.has(after[i-1].word) || strings.ContainsAny(after[i-1].after, gives1)
		}
	}
	return false
}

// inGroups says whether these begin with a number that is written in groups: "22 14 08", "22-14-08".
func inGroups(words []token) bool {
	digits := 0
	for _, t := range words {
		if strings.Trim(t.word, "0123456789-.") != "" {
			break
		}
		digits += len(t.word) - strings.Count(t.word, "-") - strings.Count(t.word, ".")
	}
	return digits >= 4
}

func (n name) many() bool { return several.MatchString(n.is) }

// token is a word with the signs around it.
type token struct {
	word          string
	before, after string
}

const signs = "\"'“”„‘’«»‹›()[]{}<>*_`~,.;:!?…،؛؟।۔-–—|=→"

func trimmed(word string) string { return strings.Trim(word, signs) }

var glued = regexp.MustCompile(`([\pL\pM\pN]["'*_` + "`" + `)\]]{0,3})([:=]+)([^/\s]|$)`)

func tokens(text string) (all []token) {
	for _, w := range strings.Fields(glued.ReplaceAllString(text, "$1$2 $3")) {
		core := strings.TrimLeft(w, signs)
		t := token{before: w[:len(w)-len(core)]}
		t.word = strings.TrimRight(core, signs)
		t.after = core[len(t.word):]
		all = append(all, t)
	}
	return all
}

// ending is one that a name gets behind an apostrophe: "PIN'i", "the password's".
var ending = regexp.MustCompile(`^['’]\pL{1,4}`)

const (
	gives1 = ":=→" // after these comes the value
	gives2 = "-–—|"
	quotes = "\"“”„«»‹›`"
)

// behind are the words after the name, and the signs between them and the name.
func (n name) behind() (first string, after []token) {
	after = tokens("." + ending.ReplaceAllString(n.after, "")) // so that a sign behind the name is one of an empty word
	first = after[0].before[1:]
	if after[0].word == "" {
		after = after[1:]
	}
	for len(after) > 0 && after[0].word == "" { // "Password | sunflower"
		first += after[0].before
		after = after[1:]
	}
	return first, after
}

// isWritten says whether a long text gives this secret away. Only a value counts that stands where values stand, and that
// looks like one: a page about passwords is full of other words.
func (n name) isWritten() bool {
	if n.many() || !n.sure && len(n.before) > 1 && inName.MatchString(n.before) || beginsName.MatchString(n.after) {
		return false
	}
	first, after := n.behind()
	if len(after) == 0 {
		return n.isBefore()
	}
	if strings.ContainsAny(first, ":=") {
		return n.isWrittenAs(after, true)
	}
	if n.isWrittenAs(after, strings.Contains(first, "|")) && after[0].isCode() && !isCalled.MatchString(after[0].word) {
		return true
	}
	for i, t := range after[:min(len(after), 9)] {
		sign := i < 5 && strings.ContainsAny(t.after, ":=")
		if (sign || is.has(t.word)) && (n.sure || i < 1 || n.isPIN()) {
			return n.isWrittenAs(after[i+1:], sign)
		}
		if strings.ContainsAny(t.after, ",،()|") {
			break
		}
	}
	return n.isBefore()
}

// isBefore is for "`hunter2` is the password".
func (n name) isBefore() bool {
	before := tokens(n.before)
	for i := max(1, len(before)-4); n.sure && i < len(before); i++ {
		if (is.has(before[i].word) || as.has(before[i].word)) && before[i-1].isCode() && !before[i-1].counts(before[i:]) {
			return true
		}
	}
	return false
}

func (n name) isPIN() bool { return n.is == "pin" || n.is == "पिन" || n.is == "پن" }

func (n name) isWrittenAs(words []token, sign bool) bool {
	for len(words) > 0 && (words[0].word == "" && !words[0].isLeft() || still.has(words[0].word)) {
		words = words[1:]
	}
	if len(words) == 0 {
		return false
	}
	x, rest := words[0], words[1:]
	ends := sign || len(rest) == 0 || strings.ContainsAny(x.after, ".,;:!?)|"+quotes) ||
		n.sure && mixed.MatchString(x.word) && !isCalled.MatchString(x.word) // "the password is hunter2 and the user is ada"
	switch {
	case x.isOpen(), x.counts(rest), strings.ContainsAny(x.word, "/:"), !ends, len(x.word) < 4 && strings.Trim(x.word, "0123456789") == "":
		return false
	case n.isPIN():
		return aPIN.MatchString(x.word)
	case !n.sure:
		return aKey.MatchString(x.word) && twice.MatchString(x.word) && !known.MatchString(x.word) && !aCommit.MatchString(x.word)
	case x.isCode():
		return true
	}
	return spoken.MatchString(n.is) && len(rest) == 0 && letters.MatchString(x.word) && !harmless(x.word) && !follows.has(x.word) && !saysHow.MatchString(x.word)
}

var (
	inName     = regexp.MustCompile(`[\pL\pN][-_./@]$`)
	beginsName = regexp.MustCompile(`^[-_./@]\pL`)
	aPIN       = regexp.MustCompile(`^\d{4,8}$`)
	aKey       = regexp.MustCompile(`^[a-z0-9_-]{8,}$`)
	aCommit    = regexp.MustCompile(`^[0-9a-f]{7,12}$|^[0-9a-f]{40}$`)
	twice      = regexp.MustCompile(`\d.*\d`)
	// isCalled are names of tickets, rules and things, made of words and small numbers: "this credential (AIP-105)", "the secret k8s-ws-proxy".
	isCalled = regexp.MustCompile(`^(?:[a-z]{2,}|[a-z]?\d{1,3}[a-z]?|k8s|sha\d+)(?:[-_.+](?:[a-z]+|[a-z]?\d{1,3}[a-z]?|k8s|sha\d+))+$`)
	letters  = regexp.MustCompile(`^[\pL\pM]{4,}$`)
	// spoken are names of what people say to each other, so that the value can be a word. A token is a word in no text.
	spoken = pattern(`passwor|kennwor|passphras|passcod|mot de passe|contrasena|sifre|parola|كلم|باس|पास|पासवर्ड|پاس`)
)

// isSaid looks at each place of what a person said in which the value can stand.
func (n name) isSaid() bool {
	first, after := n.behind()
	if len(after) > 0 {
		switch {
		case strings.ContainsAny(first, gives1):
			if n.isValue(after, true) {
				return true
			}
		case strings.ContainsAny(first, gives2+",(،"):
			if n.sure && n.beside(after) || after[0].isCode() {
				return true
			}
		case after[0].isCode() || strings.ContainsAny(after[0].before, quotes) && !harmless(after[0].word):
			return true
		case n.sure && !n.many() && !follows.has(after[0].word) && n.isValue(after, false) && !verbs.MatchString(after[0].word) && !after[0].counts(after[1:]) && !n.verbLast():
			return true // "with password sunflower"
		}
	}
	if n.sure && !n.many() && itIs.MatchString(n.before) && !rules.MatchString(padded(n.after)) {
		return true
	}
	sets := sets.MatchString(padded(n.before + " " + n.after))
	// "The password of the shop, as we said, is sunflower."
	skips := false
	for i, t := range after {
		if joins.has(t.word) {
			skips = true
		}
		if !skips && (is.has(t.word) && !strings.ContainsAny(t.after, ",،") && (t.word != "es" || !isDe.MatchString(n.is)) || strings.ContainsAny(t.after, gives1)) && n.isValue(after[i+1:], strings.ContainsAny(t.after, gives1)) {
			return true
		}
		if strings.ContainsAny(t.after, ",،") {
			skips = false
		}
		if sets && !skips && i < 5 && (to.has(t.word) || toFr.has(t.word) && isFr.MatchString(n.is)) && t.after == "" && i+1 < len(after) && !after[i+1].counts(after[i+2:]) && n.isValue(after[i+1:min(len(after), i+2)], false) {
			return true
		}
		if n.sure && (t.isCode() || strings.ContainsAny(t.before, quotes) && !harmless(t.word)) && !t.counts(after[i+1:]) {
			return true
		}
		if i > 0 && isLast.has(t.word) && !goes.has(after[i-1].word) && !still.has(after[i-1].word) { // "पासवर्ड सूरजमुखी है"
			return true
		}
	}
	if last := len(after) - 1; last > 0 && n.sure && !n.many() {
		if strings.ContainsAny(after[last-1].after, ",،") && isName(after[last].word) { // "one password for everything, sunflower"
			return true
		}
		if after[0].word == "olarak" && isName(after[1].word) { // "şifre olarak ayçiçeği kullan"
			return true
		}
	}
	return n.isSaidBefore()
}

// isName says whether a word is neither polite nor one of a rule.
func isName(word string) bool {
	return !harmless(word) && !polite.has(word) && !rules.MatchString(padded(word)) && !rulesThere.MatchString(padded(word))
}

// isSaidBefore looks for a value that stands before the name: "sunflower is the password", "use sunflower as the password".
func (n name) isSaidBefore() bool {
	before := tokens(n.before)
	if i := len(before) - 1; i > 0 && asOne.MatchString(n.is) && !isNot.MatchString(n.before) && !harmless(before[i].word) {
		return true
	}
	for i := len(before) - 1; i >= 0; i-- {
		t := before[i]
		near := len(before)-i <= 5
		if n.sure && (t.isCode() || strings.ContainsAny(t.before, quotes) && !harmless(t.word)) && !t.counts(before[i+1:]) {
			return true
		}
		if i == 0 || !near || !is.has(t.word) && !as.has(t.word) {
			continue
		}
		x := before[i-1]
		if x.isCode() && !x.counts(before[i:]) {
			return true
		}
		if !n.many() && !subjects.has(x.word) && !harmless(x.word) && (i < 2 || !leads.has(before[i-2].word)) {
			return true
		}
	}
	return false
}

// beside says whether what stands after a comma or in brackets is a value: "the password, sunflower, …".
func (n name) beside(words []token) bool {
	if polite.has(words[0].word) || follows.has(words[0].word) || harmless(words[0].word) {
		return false
	}
	for i, t := range words[:min(len(words), 3)] {
		if strings.ContainsAny(t.after, ",.)،!") || i == len(words)-1 {
			return true
		}
	}
	return false
}

// isValue says whether these words, which stand where a value stands, are one.
func (n name) isValue(words []token, sign bool) bool {
	for len(words) > 0 && (words[0].word == "" || still.has(words[0].word)) {
		words = words[1:]
	}
	if len(words) == 0 {
		return false
	}
	x, rest := words[0], words[1:]
	switch {
	case x.counts(rest) || x.isOpen():
		return false
	case x.isCode():
		return true
	case goes.has(x.word), leads.has(x.word), is.has(x.word):
		return false
	case like.has(x.word): // "is correct", and not "is correct horse battery staple"
		return n.sure && len(rest) > 0 && !strings.ContainsAny(x.after, ",.;:!?)،") && !follows.has(rest[0].word) && !leads.has(rest[0].word) && !like.has(rest[0].word) && !still.has(rest[0].word)
	case n.many() && !sign && saysHow.MatchString(x.word):
		return false
	}
	return n.sure || !n.many()
}

var (
	mixed = regexp.MustCompile(`\pL.*\pN|\pN.*\pL`)
	known = regexp.MustCompile(`^(?:sha|aes|rsa|hs|rs|es|ps|md|utf|base|http|oauth|ed|x|k|h|s|v|p|b|f|e|m|a|i|l|web|mp|ipv|ssl|tls|p0|bcrypt|argon|scrypt|pbkdf|curve|secp|node|python|java|vue|es|css|html|sqlite|neo|bip|en|iso|rfc|adr|totp|oidc|saml|gpt|claude|kimi|qwen|gemini)[-.]?\d{1,5}(?:[-./][a-z0-9]{1,6}){0,3}$|^[a-z]\d[a-z]$|^\d+(?:fa|st|nd|rd|th|x|k|m|g|kb|mb|gb|ki|mi|gi|ti|px|pt|em|rem|ms|s|h|d|w|min|sec|bit|bits|byte|er|te|ten|mal|e|eme|ma|a)$|^v?\d+(?:\.(?:\d+|x)){1,3}(?:-[a-z0-9.]+)?$|^b64\w*$|^i18n$|^l10n$|^a11y$|^k8s$|^\d+-(?:digit|character|letter|word|bit|byte|factor|stellig\w*|day|hour|minute|month)s?$`)
	aDate = regexp.MustCompile(`^\d{1,4}[-./]\d{1,2}(?:[-./]\d{1,4})?$|^\d{1,2}[:.]\d{2}(?::\d{2})?(?:am|pm)?$|^\d{4}-\d{2}-\d{2}t`)
	odd   = regexp.MustCompile(`[\pL\pN][!@#$%^&+][\pL\pN]|^[#$%&!]?[\pL\pN]+[!@#$%^&*+]{2,}`)
	aLink = regexp.MustCompile(`://|^www\.|^[\w.+-]+@[\w-]+\.[\w.]+$|[(){}\\]|^\.?/|\.(?:go|js|ts|json|ya?ml|md|html?|txt|sh|py|env|pem|key|sql|svelte|css|toml|conf|ini)$`)
	hexes = regexp.MustCompile(`^#?\d{1,2}$|^#\d+$`)
)

// isCode says whether a word looks like something that nobody says: letters among digits, or a number that counts nothing.
func (t token) isCode() bool {
	w := t.word
	if n := utf8.RuneCountInString(w); n < 3 || t.isOpen() || aLink.MatchString(w) || aDate.MatchString(w) || known.MatchString(w) || hexes.MatchString(t.before+w) || strings.Contains(t.before, "#") {
		return false
	}
	return mixed.MatchString(w) || odd.MatchString(w+t.after) || strings.Trim(w, "0123456789- .,") == ""
}

// isOpen says whether something is still to be put there: "<your password>", "$TOKEN", "…".
func (t token) isOpen() bool {
	return strings.ContainsAny(t.before+t.word, "<{$%") && !odd.MatchString(t.word) || strings.HasPrefix(t.word, "your") || strings.HasPrefix(t.word, "example") ||
		t.word == "" || strings.Trim(t.word, "x*.•") == "" || strings.Contains(t.word, "xxx")
}

// isLeft says whether a word has only signs that stand for something: "password: ****".
func (t token) isLeft() bool {
	return strings.ContainsAny(t.before, "*…<{") || strings.Contains(t.before, "...")
}

// counts says whether a number says how many: "12 characters", "at least 12".
func (t token) counts(after []token) bool {
	w := strings.Trim(t.word, "0123456789.,-")
	if w != "" && !numbers.has(t.word) {
		return false
	}
	return len(after) > 0 && !strings.ContainsAny(t.after, ".;") && (units.has(after[0].word) || len(after) > 1 && units.has(after[1].word))
}

// harmless says whether a word in the place of a value is none.
func harmless(word string) bool {
	return word == "" || goes.has(word) || leads.has(word) || like.has(word) || kinds.has(word) || strings.HasPrefix(word, "your") || strings.HasPrefix(word, "example") || strings.Trim(word, "x*.") == ""
}

// verbLast says whether this name is of a language in which the value has no word before it: "şifresi ayçiçeği".
func (n name) verbLast() bool { return noIs.MatchString(n.is) }

// isRule says whether a sentence that shows no value is plainly a rule, a wish or a complaint, and no "the password,
// you know, sunflower".
func (n name) isRule() bool {
	text := n.before + n.is + n.after
	if n.verbLast() { // nothing shows the value there, so the part of the sentence in which the name stands has to say it
		from, to := 0, len(text)
		for _, m := range parts.FindAllStringIndex(text, -1) {
			if m[1] <= len(n.before) {
				from = m[1]
			} else if m[0] >= len(n.before)+len(n.is) && m[0] < to {
				to = m[0]
			}
		}
		text = text[from:to]
	}
	if n.verbLast() {
		return rulesThere.MatchString(padded(text))
	}
	return n.isLong() || rules.MatchString(padded(text))
}

// isLong says whether a sentence only tells how long the secret is: "The password has four digits."
func (n name) isLong() bool {
	_, after := n.behind()
	for i := max(1, len(after)-3); i < len(after)-1; i++ {
		if after[i].counts(after[i+1:]) && units.has(after[len(after)-1].word) {
			return true
		}
	}
	return false
}

// padded has two spaces between its words, so that a pattern can take one of them on each side.
func padded(text string) string {
	words := " "
	for _, t := range tokens(text) {
		words += t.word + "  "
	}
	return words
}
