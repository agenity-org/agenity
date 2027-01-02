package delivery

import (
	"regexp"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

// The log of a check has hundreds of lines, and an agent needs one of them: the first error. Each
// program writes it in its own way, and the kits say how theirs do. What nobody knows gets the first
// line that speaks of an error, and else the last one.

var colours = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]|\x1b\\][^\x07]*\x07")

var speaks = regexp.MustCompile(`(?i)\b(\w*error|fatal|panic|\w*exception|not found|cannot|failed)\b`)

// passes is a line about what went well, whatever the name of the test speaks of, and one that says an error's name once more.
var passes = regexp.MustCompile(`^\s*(✔|✓|√|ok \d+\b|ok\s|PASS\b|--- PASS|\[?name'?: ')`)

const (
	mostOfAnError = 300 // characters
	mostLast      = 10  // lines
)

// firstError finds the first error in what a command has written, and the lines around it.
func firstError(k kits.Set, text string) (first string, around []string) {
	ours := func(line string) bool {
		return k.Starts != nil && k.Starts.Own != nil && k.Starts.Own.MatchString(line)
	}
	var lines []string
	for line := range strings.Lines(colours.ReplaceAllString(text, "")) {
		line = strings.TrimRight(line, " \t\r\n")
		line = line[strings.LastIndex(line, "\r")+1:] // a counter that writes over itself
		if line != "" && !ours(line) {
			lines = append(lines, seen(line))
		}
	}
	at := -1
	for i := range lines {
		if first = readSigns(k.Signs(), lines, i); first != "" {
			at = i
			break
		}
	}
	for i := 0; at < 0 && i < len(lines); i++ {
		if speaks.MatchString(lines[i]) && !passes.MatchString(lines[i]) {
			first, at = strings.TrimSpace(lines[i]), i
		}
	}
	if at < 0 && len(lines) > 0 {
		at = len(lines) - 1
		first = strings.TrimSpace(lines[at])
	}
	if at >= 0 {
		from := max(0, min(at-1, len(lines)-mostLast))
		around = lines[from:min(from+mostLast, len(lines))]
	}
	return cutAt(first, mostOfAnError), around
}

func readSigns(signs []kits.Sign, lines []string, i int) string {
	for _, s := range signs {
		is := s.Is.FindStringSubmatch(lines[i])
		if is == nil {
			continue
		}
		put := s.Put
		if put == nil {
			put = func(is, _ []string) string { return is[1] }
		}
		if s.Next == nil {
			return put(is, nil)
		}
		for _, line := range lines[i+1 : min(i+1+s.Within, len(lines))] {
			if next := s.Next.FindStringSubmatch(line); next != nil {
				return put(is, next)
			}
		}
	}
	return ""
}

// seen is a line that cannot do anything where it is shown: no sign of it moves the cursor, or
// turns the direction of the text. It is cut when it is very long.
func seen(line string) string { return cutAt(visible(line), mostOfAnError) }

// visible is a line without what nobody sees or what turns its order around.
func visible(line string) string {
	return strings.Map(func(c rune) rune {
		switch {
		case c == '\t':
			return ' '
		case c < ' ', c >= 0x7f && c < 0xa0, c >= 0x202a && c <= 0x202e, c >= 0x2066 && c <= 0x2069, c == 0x200e, c == 0x200f, c == 0x61c:
			return -1
		}
		return c
	}, line)
}

func cutAt(s string, most int) string {
	if runes := []rune(s); len(runes) > most {
		return string(runes[:most-1]) + "…"
	}
	return s
}
