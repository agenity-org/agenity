package memory

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/persistence"
)

// Reading: a text becomes passages with their places. All of it is a function of the text alone.

// What a source is for a person.
const (
	Decision = "decision"
	Lesson   = "lesson"
	Rule     = "rule" // what the agents of the project are told
	Text     = "text"
	Code     = "code" // only known by its name: agents read code where it is
	// A commit, a ticket and a pull request are what their address says.
)

const (
	passageSize = 900  // letters, about; a longer paragraph is cut at the end of a sentence or a line
	mostHead    = 300  // letters of the headings
	longestLine = 4000 // a line that is longer is no text
)

// Text files, and the folders in which they belong to somebody else.
var (
	textEndings = []string{".md", ".markdown", ".mdx", ".txt", ".rst", ".adoc", ".org"}
	pageEndings = []string{".html", ".htm", ".xhtml"}
	documents   = regexp.MustCompile(`(?i)(^|/)(docs?|documentation)/`) // elsewhere a page is a part of a program
	notOurs     = regexp.MustCompile(`(^|/)(node_modules|vendor|third_party|dist|build|\.venv)/`)
	decisions   = regexp.MustCompile(`(?i)(^|/)(adrs?|decisions?|decision-records?)/[^/]+$`)
	lessons     = regexp.MustCompile(`(?i)(^|/)lessons?/[^/]+$`)
	rules       = regexp.MustCompile(`(^|/)(AGENTS|CLAUDE|GEMINI|CONTRIBUTING)\.md$`)
	legal       = regexp.MustCompile(`(?i)(^|/)(licen[cs]es?|copying|notice|third.?party.?notices)(\.[a-z]+)?$`)
)

// isOfOthers says whether a file belongs to somebody else, or was made by the tool of a connector.
func isOfOthers(name string) bool { return notOurs.MatchString(name) || connectors.Here.IsLeft(name) }

// isText says whether a file of a repository is a source here, and as what.
func isText(name string) (kind string, is bool) {
	if isOfOthers(name) || legal.MatchString(name) {
		return "", false
	}
	if why := unreadable(name); why != "" {
		return Unread + why, true
	}
	if !isWebpage(name) && !(isDocument(name) && !ofTests.MatchString(name)) && !slices.Contains(textEndings, strings.ToLower(path.Ext(name))) {
		return "", false
	}
	switch {
	case lessons.MatchString(name):
		return Lesson, true
	case decisions.MatchString(name) && !strings.EqualFold(strings.TrimSuffix(path.Base(name), path.Ext(name)), "readme"):
		return Decision, true
	case rules.MatchString(name):
		return Rule, true
	}
	return Text, true
}

func isWebpage(name string) bool {
	return slices.Contains(pageEndings, strings.ToLower(path.Ext(name))) && documents.MatchString(name)
}

// sumOf says whether two texts are the same.
func sumOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:16])
}

// clean is a text that every database takes.
func clean(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ToValidUTF8(text, "\uFFFD"), "\x00", ""), "\r\n", "\n")
}

var heading = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)

// piece is a passage before its words are taken.
type piece struct {
	place, head, body string
	line              int       // the first, 0 when it has none
	parts             []Passage // of a document with clauses: each paragraph with its own place
	pages             [][2]int  // of one without them: the lines of the body with which a page begins, and its number
}

// markdown takes a text apart at its headings and paragraphs. Text without headings is only paragraphs.
func markdown(text string) (title string, pieces []piece) {
	var heads []string // the headings above, by their depth
	var block []string
	begin, size, fence := 0, 0, ""
	flush := func(next int) {
		from := 0
		for from < len(block) && strings.TrimSpace(block[from]) == "" {
			from++
		}
		to := len(block)
		for to > from && strings.TrimSpace(block[to-1]) == "" {
			to--
		}
		if to > from {
			head := strings.Join(slices.DeleteFunc(slices.Clone(heads), func(h string) bool { return h == "" }), " › ")
			pieces = append(pieces, piece{place: lines(begin+from, begin+to-1), head: short(head, mostHead), body: strings.Join(block[from:to], "\n"), line: begin + from})
		}
		block, begin, size = block[:0], next, 0
	}
	all := strings.Split(text, "\n")
	for i, line := range all {
		nr := i + 1
		if len(line) > longestLine {
			line = short(line, longestLine)
		}
		trimmed := strings.TrimSpace(line)
		if mark := fenceOf(trimmed); mark != "" && (fence == "" || strings.HasPrefix(mark, fence)) {
			if fence == "" {
				fence = mark
			} else {
				fence = ""
			}
		} else if h := heading.FindStringSubmatch(line); fence == "" && h != nil {
			flush(nr)
			depth := len(h[1])
			for len(heads) < depth {
				heads = append(heads, "")
			}
			heads = append(heads[:depth-1], plain(h[2]))
			if title == "" {
				title = heads[depth-1]
			}
		}
		if len(block) == 0 {
			begin = nr
		}
		// A new piece begins where a paragraph or a point of a list does, once this one is long enough.
		starts := trimmed == "" || strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "|")
		if n := utf8.RuneCountInString(line); size > 0 && (size+n > passageSize && (starts || size > passageSize) || size > passageSize*2) {
			flush(nr)
		}
		block = append(block, line)
		size += utf8.RuneCountInString(line)
	}
	flush(0)
	return title, pieces
}

func fenceOf(line string) string {
	for _, mark := range []string{"```", "~~~"} {
		if strings.HasPrefix(line, mark) {
			return mark
		}
	}
	return ""
}

var (
	link  = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	signs = strings.NewReplacer("**", "", "__", "", "`", "")
)

// plain is a line of Markdown as somebody reads it.
func plain(line string) string {
	return strings.TrimSpace(signs.Replace(link.ReplaceAllString(line, "$1")))
}

// short cuts a text after so many letters.
func short(text string, letters int) string {
	n := 0
	for i := range text {
		if n == letters {
			return strings.TrimSpace(text[:i]) + "…"
		}
		n++
	}
	return text
}

// passages gives pieces their words. The title of the source counts as a heading of each.
func passages(title, language string, pieces []piece) (all []persistence.MemoryPassage) {
	for _, p := range pieces {
		head := p.head
		if !strings.HasPrefix(head, title) {
			head = strings.TrimSuffix(title+" › "+head, " › ")
		}
		above, below := termsOf(head, language), termsOf(p.body, language)
		all = append(all, persistence.MemoryPassage{Place: p.place, Head: head, Body: p.body, Size: len(below),
			Terms: strings.Join(slices.Concat(above, []string{between}, below), " ")})
	}
	return all
}

// between stands between the words of the headings and those of the text. No word is like it.
const between = "|"

// withoutSecrets leaves out the lines that give a password or a key away.
func withoutSecrets(pieces []piece) []piece {
	pieces = slices.Clone(pieces)
	for i := range pieces {
		p := &pieces[i]
		body := credential.Without(p.body)
		if body != p.body && len(p.parts) > 0 { // the body is its paragraphs with an empty line between them, and has as many lines as before
			lines, at := strings.Split(body, "\n"), 0
			p.parts = slices.Clone(p.parts)
			for n := range p.parts {
				end := at + 1 + strings.Count(p.parts[n].Text, "\n")
				p.parts[n].Text = strings.Join(lines[at:end], "\n")
				at = end + 1
			}
		}
		p.head, p.body = credential.Without(p.head), body
	}
	return pieces
}

// source is one with its passages and what it points to.
func source(project Project, a Address, kind, title, address, text string, pieces []piece, changed, now time.Time, readers string) persistence.MemorySource {
	// Nothing of a secret comes into the index, whoever wrote it down where.
	title, pieces = credential.Without(title), withoutSecrets(pieces)
	language := languageOf(text)
	return persistence.MemorySource{
		Address: a.Now(), Version: a.Version, Readers: readers, Kind: kind, Title: short(plain(title), 200), Link: address, Sum: sumOf(text), Language: language,
		Changed: changed, Learned: now, Passages: passages(title, language, pieces), Relations: relations(project, a, title, pieces),
	}
}
