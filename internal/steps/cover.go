package steps

import (
	"bytes"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// What a step prints goes to an agent, so no key of it may be in there, in whatever form a program prints one by
// habit: as it is, base64, base32, hex, as hexdump, od and xxd show it, in an address, cut by the end of a line
// (docs/adr/0059, 7, where also stands what is not covered).
//
// Both the forms of a key and what is printed are reduced, without a difference between small and capital letters: once to
// letters and digits, and once to all signs but blanks and quotes. Every stretch of eight in what is printed that is one
// of a form is covered, with all between its signs. A part of a key with fewer signs, such as a short password behind a
// name, is a word, and is covered where it stands alone. Where nobody can say whether something is a secret, it is one.

const (
	stretch = 8 // signs
	covered = "•••"
	// widest is over how many bytes a stretch can go: signs further apart belong to nothing in common.
	widest = 4096
	// mostTurned: so many bytes of a part are also covered in capitals and in small letters in each form.
	mostTurned = 4096
	// behind is how many bytes that are written already stay in sight, for what comes after them: two signs, each as %3A.
	behind = 8
)

// Covered stands where a key was.
const Covered = covered

type stretches map[[stretch]byte]bool

func (s stretches) takes(reduced []byte) {
	for i := 0; i+stretch <= len(reduced); i++ {
		s[[stretch]byte(reduced[i:i+stretch])] = true
	}
}

// keys are what all keys of a run look like when somebody prints them.
type keys struct {
	letters stretches       // of letters and digits
	signs   stretches       // of all signs but blanks and quotes
	words   map[string]bool // parts with fewer signs, as asWord writes them
	longest int             // of the words, in bytes
}

func noKeys() *keys { return &keys{stretches{}, stretches{}, map[string]bool{}, 0} }

// errShort: a key that could not be covered.
var errShort = fmt.Errorf("a key with fewer than %d signs cannot be taken out of what a step prints, so no step gets it. Make a longer one", stretch)

// Fits says why a key cannot be covered, nil when it can.
func Fits(key []byte) error { return noKeys().add(key) }

// add takes a key in, in all its forms.
func (k *keys) add(key []byte) error {
	text := strings.TrimSpace(string(key))
	var a apart
	a.takes(text, 0)
	long := false
	for _, one := range a.parts {
		long = k.takes(one) || long
	}
	if a.short || !long {
		return errShort
	}
	k.encoded(text) // of the whole file too, where nobody can read what is no secret in it
	return nil
}

// takes takes a part of a key in. long: it has enough signs for a stretch.
func (k *keys) takes(part string) (long bool) {
	if plain, err := url.PathUnescape(part); err == nil && plain != part { // the program can print it either way
		k.takes(plain)
	}
	forms := written(part)
	if long = len(signs(part)) >= stretch; !long { // of a longer one encoded has nearly all
		forms = append(forms, base64.RawStdEncoding.EncodeToString([]byte(part)), hex.EncodeToString([]byte(part)))
	}
	for _, form := range forms {
		if word := asWord(form); len(signs(form)) >= stretch {
			k.letters.takes(letters(form))
			k.signs.takes(signs(form))
		} else if len(signs(form)) > 1 { // a single sign is no secret
			k.words[word], k.longest = true, max(k.longest, len(word))
		}
	}
	k.encoded(part)
	if len(part) <= mostTurned { // `tr a-z A-Z` before it is encoded
		for _, turned := range []string{strings.ToUpper(part), strings.ToLower(part)} {
			if turned != part {
				k.encoded(turned)
			}
		}
	}
	return long
}

func (k *keys) encoded(text string) {
	for _, form := range encoded(text) {
		k.letters.takes(letters(form))
		k.signs.takes(signs(form))
	}
}

// ─── signs ───────────────────────────────────────────────────────

func small(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

func isLetter(c byte) bool { c = small(c); return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' }

// isQuote: a shell, JSON and others put one of them before a sign, or around all.
func isQuote(c byte) bool { return c == '\\' || c == '"' || c == '\'' }

func isSign(c byte) bool { return c > ' ' && c != 0x7f && !isQuote(c) }

func reduced(text string, stays func(byte) bool) (some []byte) {
	for i := range len(text) {
		if stays(text[i]) {
			some = append(some, small(text[i]))
		}
	}
	return some
}

func letters(text string) []byte { return reduced(text, isLetter) }
func signs(text string) []byte   { return reduced(text, isSign) }
func asWord(text string) string {
	return strings.TrimSpace(string(reduced(text, func(c byte) bool { return !isQuote(c) })))
}

// encoded are the ways in which a program writes bytes with other signs.
func encoded(text string) (all []string) {
	once := inBase64(text)
	all = append(all, once...)
	for _, one := range once {
		all = append(all, inBase64(one)...) // a sign-in in a Secret, for example
		all = append(all, url.QueryEscape(one))
	}
	for _, as := range []string{"%02x", `\x%02x`, "0x%02x", `\u%04x`, "%d", "%03o"} {
		var form strings.Builder
		for i := range len(text) {
			fmt.Fprintf(&form, as, text[i])
		}
		all = append(all, form.String())
	}
	for first := range 2 { // hexdump and od make one number of two bytes, with the second one in front. Either can be the first of a key
		var hexes, octal strings.Builder
		for i := first; i+1 < len(text); i += 2 {
			two := int(text[i+1])<<8 | int(text[i])
			fmt.Fprintf(&hexes, "%04x", two)
			fmt.Fprintf(&octal, "%06o", two)
		}
		all = append(all, hexes.String(), octal.String())
	}
	return append(all, inBase32(text)...)
}

// inBase32 is inBase64 with five bits in a sign, so there are five ways.
func inBase32(b string) (all []string) {
	for before := range 5 {
		text := base32.StdEncoding.EncodeToString(append(make([]byte, before), b...))
		if from, to := (before*8+4)/5, (before+len(b))*8/5; from < to {
			all = append(all, text[from:to])
		}
	}
	return all
}

// written are those in which most of the signs stay what they are, and the text itself.
func written(text string) []string {
	asJSON, _ := json.Marshal(text)
	back := []byte(text)
	slices.Reverse(back)
	return []string{text, url.QueryEscape(text), url.PathEscape(text), string(asJSON), html.EscapeString(text), string(back)}
}

// inBase64 is what of these bytes stands in a text of base64, wherever in it they begin: a sign there stands for six
// bits, so there are three ways. The first and the last signs, which others have a part in, are left out.
func inBase64(b string) (all []string) {
	for before := range 3 {
		text := base64.RawStdEncoding.EncodeToString(append(make([]byte, before), b...))
		from, to := []int{0, 2, 3}[before], len(text)
		if (before+len(b))%3 != 0 {
			to--
		}
		if from < to {
			all = append(all, text[from:to])
		}
	}
	return all
}

// ─── a key with a structure ──────────────────────────────────────

var (
	// aField is a line such as `token: abc` or `KEY="abc"`.
	aField = regexp.MustCompile(`^\s*(?:- )?(?:export )?"?([A-Za-z][A-Za-z0-9_.-]*)"?\s*[:=](?:\s+|$|"|'|\b)(.*)$`)
	// known are fields in which nobody keeps a secret, but for an address with one in it. Everything else is one.
	known = regexp.MustCompile(`(?i)^(?:apiversion|kind|name|namespace|clusters?|users?|username|contexts?|current-context|preferences|type|version|port|project_id|client_email|client_id|universe_domain|certificate-authority|insecure-skip-tls-verify|tls-server-name|certificate-authority-data)$`)
	aUser = regexp.MustCompile(`(?i)^user(?:name)?$`)
	// places are those with an address. Its host can be read, and nothing else of it.
	places = regexp.MustCompile(`(?i)^(?:server|host|.*ur[il]s?)$`)
	// secret are those that surely are one, however short.
	secret = regexp.MustCompile(`(?i)pass|secret|token|key|auth`)
	// naming are words that say what stands beside them.
	naming = regexp.MustCompile(`(?i)^(?:https?|api|v[0-9]+|git|oauth2?|machine|login|account|user(?:name)?|pass(?:word|wd)?|host|port|token|key|secret|auth|basic|bearer|true|false|null|yes|no|on|off)$`)
	aFrame = regexp.MustCompile(`^(?:-----[A-Z0-9 ]+-----|---)$`)
	aBlock = regexp.MustCompile(`^[|>][+-]?$`) // in YAML: the text comes in the next lines
	aSite  = regexp.MustCompile(`^(?:[A-Za-z0-9._-]*|\[[0-9A-Fa-f:.]+\])(?::[0-9]*)?$`)
)

// What ends a word in a line of a file, and in a key of one line, which a program puts into an address.
const (
	endsInFile = `:=;,<>"'`
	endsInLine = endsInFile + `/?#@&`
)

// apart is a key taken apart.
type apart struct {
	parts []string // each is a secret, or nobody can say that it is none
	short bool     // one that surely is a secret has too few signs
}

// takes takes a text apart. One without a structure is a part itself.
func (a *apart) takes(text string, deep int) {
	if strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
		var object any
		from := json.NewDecoder(strings.NewReader(text))
		from.UseNumber()
		if json.Valid([]byte(text)) && from.Decode(&object) == nil {
			a.object("", object, deep)
			return
		}
	}
	if !strings.Contains(text, "\n") {
		a.parts = append(a.parts, text)
		a.inside(text, endsInLine)
		for one := range strings.FieldsSeq(text) {
			if plain := decoded(one); plain != "" && deep < 2 { // user:password, or a whole file
				var more apart
				more.takes(plain, deep+1)
				a.parts = append(a.parts, more.parts...)
			}
		}
		return
	}
	run := "" // lines that belong together: they can be broken elsewhere when somebody prints them
	flush := func() {
		if run != "" {
			a.parts = append(a.parts, run)
		}
		run = ""
	}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || aFrame.MatchString(line) || a.line(line, deep) {
			flush()
			continue
		}
		run += line
		a.inside(line, endsInFile)
	}
	flush()
}

// line takes a line with a name apart, and says whether it is one.
func (a *apart) line(text string, deep int) bool {
	m := aField.FindStringSubmatch(text)
	switch {
	case m == nil, m[2] == "" && strings.HasSuffix(text, "="): // base64 ends so too, and that is no field
		return false
	case m[2] != "" && known.MatchString(m[1]) && strings.Contains(text, m[1]+":"+m[2]): // user:password
		return false
	}
	value := strings.TrimSpace(m[2])
	if in, is := strings.CutSuffix(value, ","); is { // one in quotes belongs to the value. Of another nobody can say it
		if !known.MatchString(m[1]) && !strings.HasSuffix(in, `"`) && !strings.HasSuffix(in, "'") {
			a.inside(value, endsInLine)
		}
		value = in
	}
	a.field(m[1], strings.Trim(value, `"' `), deep)
	return true
}

func (a *apart) object(name string, o any, deep int) {
	switch o := o.(type) {
	case map[string]any:
		for n, v := range o {
			if strings.Contains(n, "@") {
				a.address(n)
			}
			a.object(n, v, deep)
		}
	case []any:
		for _, v := range o {
			a.object(name, v, deep)
		}
	case string:
		a.field(name, o, deep)
	case json.Number:
		if !known.MatchString(name) {
			a.parts = append(a.parts, o.String())
		}
	}
}

func (a *apart) field(name, value string, deep int) {
	is, at := known.MatchString(name), places.MatchString(name)
	switch {
	case value == "" || aBlock.MatchString(value):
	case (is || at) && strings.ContainsAny(value[:1], "{["): // more fields, in the one line
		for _, one := range strings.FieldsFunc(value, func(r rune) bool { return strings.ContainsRune("{}[],", r) }) {
			if one = strings.TrimSpace(one); !a.line(one, deep) && (at || strings.Contains(one, "://")) {
				a.address(one)
			}
		}
	case at, is && strings.Contains(value, "://"):
		for one := range strings.FieldsSeq(value) {
			a.address(one)
		}
	case is && !(aUser.MatchString(name) && strings.Contains(value, ":") && !strings.HasPrefix(value, "arn:")): // else user:password
	case len(signs(value)) < stretch:
		a.short = a.short || secret.MatchString(name)
		if !naming.MatchString(value) {
			a.parts = append(a.parts, value)
		}
	default:
		a.takes(value, deep)
	}
}

// inside are the parts of a line that can be a secret of their own: what an address has beside its host, what stands
// behind the first colon, and each short word.
func (a *apart) inside(line, ends string) {
	if _, password, is := strings.Cut(line, ":"); is && !strings.HasPrefix(password, "//") {
		a.parts = append(a.parts, password)
	}
	for one := range strings.FieldsSeq(line) {
		if strings.Contains(one, "://") {
			a.address(one)
		} else if decoded(one) == "" { // else what is behind it is taken apart
			a.words(one, ends)
		}
	}
}

// words are the short parts of a text: each between two signs that can end one, and, because a password can have such signs
// in it, each run of four signs or more that goes from one of them to another.
func (a *apart) words(text, ends string) {
	for _, one := range strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(ends, r) }) {
		if len(signs(one)) < stretch && !naming.MatchString(one) {
			a.parts = append(a.parts, one)
		}
	}
	isEnd := func(i int) bool { return strings.IndexByte(endsInLine, text[i]) >= 0 }
	can := func(i int) bool { return i == 0 || i == len(text) || isEnd(i-1) || isEnd(i) }
	for from := range len(text) {
		for to := from + 1; can(from) && to <= len(text); to++ {
			n := len(signs(text[from:to]))
			if n >= stretch {
				break
			}
			if one := text[from:to]; n >= 4 && can(to) && !naming.MatchString(strings.Trim(one, endsInLine)) {
				a.parts = append(a.parts, one)
			}
		}
	}
}

// address takes an address apart: who signs in, and all behind the host. The host itself can be read, but for what looks
// made up in it. Where nobody can say what the host is, all of it is a part.
func (a *apart) address(text string) {
	if _, rest, is := strings.Cut(text, "://"); is {
		text = rest
	}
	if i := strings.LastIndexByte(text, '@'); i >= 0 { // a password can have a / in it, or an @
		who := text[:i]
		_, password, _ := strings.Cut(who, ":")
		a.parts = append(a.parts, who, password)
		a.words(who, endsInLine)
		text = text[i+1:]
	}
	host, path := text, ""
	if i := strings.IndexAny(text, "/?#"); i >= 0 {
		host, path = text[:i], text[i:]
	}
	if !aSite.MatchString(host) {
		host, path = "", text
	}
	if len(signs(path)) >= stretch {
		a.parts = append(a.parts, path)
	}
	a.words(path, endsInLine)
	for _, one := range strings.FieldsFunc(host, func(r rune) bool { return strings.ContainsRune(".-:", r) }) {
		if len(one) >= stretch && strings.ContainsAny(one, "0123456789") && strings.Trim(one, "0123456789") != "" {
			a.parts = append(a.parts, one)
		}
	}
}

// decoded is the text behind one in base64, "" when it is none.
func decoded(text string) string {
	if len(text) < stretch {
		return ""
	}
	text = strings.NewReplacer("-", "+", "_", "/").Replace(strings.TrimRight(text, "="))
	plain, err := base64.RawStdEncoding.DecodeString(text)
	if err != nil || !utf8.Valid(plain) || bytes.ContainsFunc(plain, func(r rune) bool { return r < ' ' && r != '\n' && r != '\r' && r != '\t' }) {
		return ""
	}
	return strings.TrimSpace(string(plain))
}

// ─── the way of what is printed ──────────────────────────────────

// cover writes what goes through it without the keys. It holds back the last signs, because a key can begin with them,
// until more comes or it is closed.
type cover struct {
	to   io.Writer
	keys *keys
	most int64 // bytes that it writes. What is more is left out, and it says so

	seq    int     // in a sequence that sets a colour or moves the cursor
	line   int     // where in a line it is, see where
	digits int     // of the number with which the line begins
	blanks int     // so many came last in a dump
	raw    []aByte // what is not decided, and before it the last that is written
	done   int     // so many of raw are written
	inside bool    // the last byte that it wrote was covered
	wrote  int64
}

type aByte struct {
	c      byte
	number bool // of a number with which its line begins: some programs count the lines, or the bytes
	column bool // it stands beside the hex of a dump
	hide   bool
}

func (c *cover) Write(b []byte) (int, error) {
	if c.wrote > c.most {
		return len(b), nil
	}
	for _, one := range b {
		if c.keeps(one) {
			number, column := c.where(one)
			c.raw = append(c.raw, aByte{c: one, number: number, column: column})
		}
	}
	return len(b), c.look(false)
}

// keeps leaves out what is no text: colours, and signs that move the cursor. A line that is written anew is a new one.
func (c *cover) keeps(one byte) bool {
	const escape, bracket = 1, 2
	switch {
	case c.seq == escape:
		if one >= ' ' && one <= '/' { // more comes, as in ESC ( B, with which tput ends a colour
			return false
		}
		if c.seq = 0; one == '[' || one == ']' {
			c.seq = bracket
		}
		return false
	case c.seq == bracket:
		if one >= '@' && one <= '~' || one == 7 {
			c.seq = 0
		}
		return false
	case one == 0x1b:
		c.seq = escape
		return false
	}
	return one >= ' ' && one != 0x7f || one == '\n' || one == '\t'
}

// Where in a line a byte is.
const (
	lineBegins = iota
	lineNumber // with which it begins
	lineText
	lineXxd    // the hex of a dump, before the text: `00000010: 6162 6364  abcd`
	lineDump   // the same of others: `00000010  61 62 63 64  |abcd|`
	lineBeside // the text beside it
)

// where says whether a byte is one of the number with which its line begins, and whether it stands beside the hex of a dump:
// there a key goes on in the next line, behind the hex of that.
func (c *cover) where(one byte) (number, column bool) {
	blank, isHex := one == ' ' || one == '\t', one >= '0' && one <= '9' || small(one) >= 'a' && small(one) <= 'f'
	const address = 6 // digits, of the first byte in the line of a dump. The number of a line has fewer
	switch {
	case one == '\n':
		c.line, c.digits, c.blanks = lineBegins, 0, 0
	case c.line == lineBeside:
		return false, true
	case c.line == lineBegins && blank:
	case c.line <= lineNumber && isHex:
		c.line = lineNumber
		c.digits++
	case c.line == lineNumber && one == ':' && c.digits >= address:
		c.line = lineXxd
	case c.line == lineNumber && blank && c.digits >= address:
		c.line = lineDump
	case c.line == lineXxd && blank:
		c.blanks++
	case c.line == lineXxd && c.blanks > 1:
		c.line = lineBeside
		return false, true
	case c.line == lineXxd && isHex:
		c.blanks = 0
	case c.line == lineDump && (one == '|' || one == '>'):
		c.line = lineBeside
	case c.line == lineDump && (blank || isHex):
	default:
		c.line = lineText
	}
	return c.line == lineNumber, false
}

// Close writes the rest.
func (c *cover) Close() error { return c.look(true) }

// aSign is one of what is printed. from and to are where it stands in raw.
type aSign struct {
	c        byte
	from, to int
	number   bool
	column   bool
}

// reads is what is printed, sign by sign. plain: %3A is the sign that it stands for, as in an address.
func (c *cover) reads(plain, last bool) []aSign {
	all := make([]aSign, 0, len(c.raw))
	for i := 0; i < len(c.raw); i++ {
		one := aSign{small(c.raw[i].c), i, i, c.raw[i].number, c.raw[i].column}
		if plain && one.c == '%' {
			if i+2 >= len(c.raw) && !last { // the rest of it can come
				break
			}
			if i+2 < len(c.raw) {
				if is, err := hex.DecodeString(string([]byte{c.raw[i+1].c, c.raw[i+2].c})); err == nil {
					one.c, one.to = small(is[0]), i+2
					i += 2
				}
			}
		}
		all = append(all, one)
	}
	return all
}

func (c *cover) hides(from, to int) {
	for i := from; i <= to; i++ {
		c.raw[i].hide = c.raw[i].hide || c.raw[i].c != '\n'
	}
}

func (c *cover) look(last bool) error {
	cut, asIs, plain := len(c.raw), c.reads(false, last), c.reads(true, last)
	for _, way := range []struct {
		of stretches
		in []aSign
		is func(aSign) bool
	}{
		{c.keys.letters, asIs, func(s aSign) bool { return isLetter(s.c) }},
		{c.keys.letters, asIs, func(s aSign) bool { return isLetter(s.c) && !s.number }}, // lines that are counted
		{c.keys.signs, asIs, func(s aSign) bool { return isSign(s.c) }},
		{c.keys.signs, asIs, func(s aSign) bool { return isSign(s.c) && !s.number }},
		{c.keys.signs, plain, func(s aSign) bool { return isSign(s.c) }},
		{c.keys.letters, asIs, func(s aSign) bool { return isLetter(s.c) && s.column }},
		{c.keys.signs, asIs, func(s aSign) bool { return isSign(s.c) && s.column && s.c != '|' && s.c != '<' }}, // with one of them a line of it ends
	} {
		if len(way.of) == 0 {
			continue
		}
		var some []aSign
		var text []byte
		for _, one := range way.in {
			if way.is(one) {
				some, text = append(some, one), append(text, one.c)
			}
		}
		for i := 0; i+stretch <= len(some); i++ {
			if from, to := some[i].from, some[i+stretch-1].to; to-from < widest && way.of[[stretch]byte(text[i:i+stretch])] {
				c.hides(from, to)
			}
		}
		if len(some) > 0 && !(some[len(some)-1].column && c.line == lineText) { // a key can begin with the last seven, and a word has no more. That dump is over
			cut = min(cut, some[max(0, len(some)-stretch+1)].from)
		}
	}
	c.words(asIs, last)
	c.words(plain, last)
	if cut = max(cut, len(c.raw)-widest, c.done); last {
		cut = len(c.raw)
	}
	var out []byte
	for _, one := range c.raw[c.done:cut] {
		switch {
		case !one.hide:
			out = append(out, one.c)
		case !c.inside:
			out = append(out, covered...)
		}
		c.inside = one.hide
	}
	stays := max(0, cut-behind)
	c.raw, c.done = slices.Clone(c.raw[stays:]), cut-stays
	return c.puts(out)
}

// words covers the short parts of a key where they stand alone.
func (c *cover) words(in []aSign, last bool) {
	var word []byte
	for i := range in {
		word = word[:0]
		for j := i; j < len(in) && len(word) < c.keys.longest; j++ {
			if isQuote(in[j].c) {
				if j == i {
					break
				}
				continue
			}
			if word = append(word, in[j].c); c.keys.words[string(word)] && alone(in, i, j, last) {
				c.hides(in[i].from, in[j].to)
			}
		}
	}
}

// alone says whether a word has no letter and no digit beside it. In front one can stand that belongs to something else:
// that of an option, as in -pWORD, or of an escaped sign, as in \nWORD.
func alone(in []aSign, from, to int, last bool) bool {
	if from > 0 && isLetter(in[from].c) && isLetter(in[from-1].c) && !(from > 1 && (in[from-2].c == '-' || in[from-2].c == '\\')) {
		return false
	}
	if !isLetter(in[to].c) {
		return true
	}
	if to+1 == len(in) {
		return last // else nobody knows yet what comes
	}
	return !isLetter(in[to+1].c)
}

func (c *cover) puts(out []byte) error {
	if len(out) == 0 || c.wrote > c.most {
		return nil
	}
	if c.wrote+int64(len(out)) > c.most {
		out = append(out[:c.most-c.wrote], "\n[It printed more than that, and the rest is not kept.]\n"...)
		c.wrote = c.most + 1
	}
	c.wrote += int64(len(out))
	_, err := c.to.Write(out)
	return err
}

// Covers is the way through which whatever a program with these keys prints has to go. An error means that one of them
// could not be covered: then the program may not run.
func Covers(to io.Writer, most int64, all ...[]byte) (io.WriteCloser, error) {
	c := &cover{to: to, most: most, keys: noKeys()}
	var no error
	for _, one := range all {
		no = errors.Join(no, c.keys.add(one))
	}
	return c, no
}

// Without is what is said of a run beside its output, without its keys: the hosts that it wanted to reach, for example. The
// program chooses those.
func (s Secret) Without(words ...string) []string {
	if len(words) == 0 {
		return nil
	}
	var out strings.Builder
	c, err := Covers(&out, 1<<20, slices.Concat(slices.Collect(maps.Values(s.Vars)), slices.Collect(maps.Values(s.Files)))...)
	if err != nil {
		return []string{covered}
	}
	_, _ = io.WriteString(c, strings.Join(words, "\n"))
	_ = c.Close()
	return strings.Split(out.String(), "\n")
}
