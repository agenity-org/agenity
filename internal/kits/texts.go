package kits

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"regexp"
	"strings"
)

// What more than one language needs to read a text.

// Hashed is the same for texts that differ in blanks alone: in how far a line stands to the right, or where it breaks.
func Hashed(parts ...string) string {
	sum := sha256.New()
	for _, part := range parts {
		sum.Write([]byte(strings.Join(strings.Fields(part), " ")))
		sum.Write([]byte{0})
	}
	return hex.EncodeToString(sum.Sum(nil)[:8])
}

// Word finds a name that stands alone.
func Word(name string) *regexp.Regexp {
	return regexp.MustCompile(`(^|[^\w:.-])` + regexp.QuoteMeta(name) + `($|[^\w:.-])`)
}

func trimmed(text, end string) string { return strings.TrimSuffix(text, end) }

// Within is a file as its folder names it.
func Within(dir, name string) string {
	if dir == "." {
		return name
	}
	return strings.TrimPrefix(name, dir+"/")
}

// Above is the nearest folder above a file of which somebody says yes, and else the top one.
func Above(name string, is func(dir string) bool) string {
	for dir := path.Dir(name); ; dir = path.Dir(dir) {
		if is(dir) || dir == "." {
			return dir
		}
	}
}

// HasOne says whether a folder has one of these files.
func (p Program) HasOne(dir string, names ...string) bool {
	for _, name := range names {
		if _, is := p.Texts[path.Join(dir, name)]; is {
			return true
		}
	}
	return false
}

// Closes is the place after the end of what opens at this one: a bracket, or a template. It is the end of the text when it does not end.
func Closes(masked string, at int) int {
	if at >= len(masked) {
		return len(masked)
	}
	if masked[at] == '`' {
		if end := strings.IndexByte(masked[at+1:], '`'); end >= 0 {
			return at + 1 + end + 1
		}
		return len(masked)
	}
	depth := 0
	for i := at; i < len(masked); i++ {
		switch masked[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth--; depth <= 0 {
				return i + 1
			}
		}
	}
	return len(masked)
}

// Masker writes blanks over what is no program, and leaves the length and the lines as they are.
type Masker struct {
	In  string
	Out []byte
}

// To blanks up to a place, and returns it.
func (m Masker) To(from, to int) int {
	to = min(to, len(m.In))
	for i := from; i < to; i++ {
		if m.Out[i] != '\n' {
			m.Out[i] = ' '
		}
	}
	return to
}

// Line is where the line of a place ends.
func (m Masker) Line(at int) int {
	if n := strings.IndexByte(m.In[at:], '\n'); n >= 0 {
		return at + n
	}
	return len(m.In)
}

// After is the place behind the next end after from, or the end of the text.
func (m Masker) After(from int, end string) int {
	if n := strings.Index(m.In[min(from, len(m.In)):], end); n >= 0 {
		return from + n + len(end)
	}
	return len(m.In)
}

// Quoted blanks a string that begins at a place, but for its two marks. One of a single line ends there.
func (m Masker) Quoted(at int, mark string) int {
	i := at + len(mark)
	for ; i < len(m.In); i++ {
		switch {
		case m.In[i] == '\\':
			i++
		case strings.HasPrefix(m.In[i:], mark):
			m.To(at+len(mark), i)
			return i + len(mark)
		case m.In[i] == '\n' && len(mark) == 1:
			m.To(at+1, i)
			return i
		}
	}
	return m.To(at+1, len(m.In))
}

var tomlHead = regexp.MustCompile(`^\s*(\[\[?)\s*([^\[\]]+?)\s*\]\]?\s*(#.*)?$`)

// Sections cuts a TOML into its tables, by their names as they stand there without quotes and blanks. What stands before the first one is "".
// Lines that are only a comment are left out. Nobody reads what it means: a table that is written in another way counts as another one.
func Sections(text string) map[string]string {
	all := map[string]string{}
	at, long := "", "" // the mark of a string of several lines that is open
	for line := range strings.Lines(strings.ReplaceAll(text, "\r\n", "\n")) {
		if long == "" {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if head := tomlHead.FindStringSubmatch(line); head != nil && !strings.Contains(line, "=") {
				at = strings.Join(strings.FieldsFunc(head[2], func(c rune) bool { return strings.ContainsRune(" \t\"'", c) }), "")
				if head[1] == "[[" {
					at = "[" + at + "]"
				}
				all[at] += "" // it is there, also when nothing stands in it
				continue
			}
		}
		for rest := line; ; {
			if long == "" {
				a, b := strings.Index(rest, `"""`), strings.Index(rest, "'''")
				switch {
				case a >= 0 && (b < 0 || a < b):
					long, rest = `"""`, rest[a+3:]
				case b >= 0:
					long, rest = "'''", rest[b+3:]
				}
				if long == "" {
					break
				}
			}
			end := strings.Index(rest, long)
			if end < 0 {
				break
			}
			long, rest = "", rest[end+3:]
		}
		all[at] += line
	}
	return all
}
