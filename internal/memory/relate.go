package memory

import (
	"cmp"
	"net/url"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Relations that a text states, found by rules. A rule reads what stands there and nothing else: "Of
// 0015 it replaces that ..." replaces a part, and only a line that says so of the whole makes a
// decision a replaced one.

// The kinds of relations that the rules here find. They are read from the source to its target.
const (
	Refers     = "refers"
	BasedOn    = "based-on"
	Replaces   = "replaces"
	ReplacedBy = "replaced-by" // the replaced one says it itself
	Implements = "implements"  // a commit or a pull request that ends a ticket
	Repeals    = "repeals"     // a commit that takes another one back
	Changes    = "changes"     // a commit and a file
	Shown      = "shown-in"    // what a commit keeps, and the message in which an agent has shown it
	// Those of documents are in cite.go.
)

// Kinds are all of them.
var Kinds = []string{Replaces, ReplacedBy, Amends, BasedOn, Implements, Repeals, Refers, Names, Defines, Called, Shown, Changes}

// pictured is the rule that finds a picture that a text shows.
const pictured = "picture"

// States of a relation. More come with models and with persons who say yes or no.
const Checked = "checked"

const (
	mostQuote     = 320    // letters of a sentence
	mostRelations = 300    // of one source
	mostLooked    = 10_000 // pointers of one source, most of them to the same
	longParagraph = 8_000  // letters. The rules look at each paragraph as a whole, so a longer one comes in parts
	near          = 4 * mostQuote
	mostTogether  = 50 // pointers in a row, of which the words before the first one speak
)

// Project is what the rules know of the project whose texts they read.
type Project struct {
	Address string          // https://git.example.org/owner/name
	files   map[string]bool // files and folders of the repository
	numbers map[string]string
	apart   bool // tickets and pull requests are counted each for themselves (forge.Facts.Apart)
}

// NewProject is a project with these files.
func NewProject(address string, files []string) Project {
	p := Project{Address: strings.TrimSuffix(address, "/"), files: map[string]bool{}, numbers: map[string]string{}}
	for _, f := range files {
		p.files[f] = true
		for d := path.Dir(f); d != "." && !p.files[d]; d = path.Dir(d) {
			p.files[d] = true
		}
		if kind, is := isText(f); is && kind == Decision {
			if n := decisionNumber.FindString(path.Base(f)); n != "" {
				p.numbers[strings.TrimLeft(n, "0")] = f
			}
		}
	}
	return p
}

var (
	decisionNumber = regexp.MustCompile(`^\d{1,4}\b`)

	mdLink   = regexp.MustCompile(`\[[^\]]*\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)`)
	imgTag   = regexp.MustCompile(`(?i)<img\b[^>]*?\ssrc\s*=\s*["']([^"']+)["'][^>]*>`)
	webLink  = regexp.MustCompile(`https?://[^\s<>()\[\]"']+`)
	filePath = regexp.MustCompile(`(?:[\w.@-]+/)+[\w.@-]*\w(?::\d+(?:-\d+)?|#L\d+(?:-L?\d+)?)?`)
	ticketNr = regexp.MustCompile(`(?:^|[\s(\[,;:/])#([1-9]\d{0,5})\b`)
	adrNr    = regexp.MustCompile(`(?i)\b(?:ADR|record|decision)s?[ -]?#?(\d{1,4})\b|\((\d{4})\)`)
	mergeNr  = regexp.MustCompile(`(?:^|[\s(\[,;:/])!([1-9]\d{0,5})\b`) // where they are counted apart
	reverts  = regexp.MustCompile(`(?i)\breverts commit ([0-9a-f]{7,40})\b`)

	wholeNew  = regexp.MustCompile(`(?i)^[\s\W]*(?:supersedes|replaces)\W*$`)
	thisNew   = regexp.MustCompile(`(?i)^[\s\W]*(?:\S+\s+)?(?:(?:this|these|the present)\s+\w+(?:\s+\w+){0,2}\s+(?:supersedes?|replaces?)(?:\s+(?:and\s+\w+\s+)?the)?|diese[rs]?\s+\p{L}+\s+ersetz(?:t|en)(?:\s+(?:den|die|das))?)\W*$`)
	wholeOld  = regexp.MustCompile(`(?i)^[\s\W]*(?:status\W+)?(?:superseded|replaced)(?:\s+by)?\W*$`)
	builds    = regexp.MustCompile(`(?i)\b(?:builds? (?:up)?on|based on|extends|follows from)\W*$`)
	ends      = regexp.MustCompile(`(?i)\b(?:close[sd]?|fix(?:e[sd])?|resolve[sd]?|implement(?:s|ed)?)\W*$`)
	together  = regexp.MustCompile(`^(?:\W|\band\b|\bor\b)*$`)
	lineOf    = regexp.MustCompile(`(?::|#L)(\d+)(?:-L?(\d+))?$`)
	shortened = regexp.MustCompile(`(?i)(?:^|[\s(])(?:nos?|nr|arts?|abs|secs?|paras?|lit|ziff|dr|mrs?|ms|st|co|vs|cf|vgl|bzw|\d{1,3}(?:\.\d{1,3})*)$`)
	listPoint = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s`)
)

// paragraph is one in a single line, and where each of its lines began.
type paragraph struct {
	text  string
	lines [][2]int // offset, number
}

func (p paragraph) line(at int) int {
	nr := 0
	for _, l := range p.lines {
		if l[0] > at {
			break
		}
		nr = l[1]
	}
	return nr
}

// byPart gives each clause of a document for itself, so that what is found in it has its place and not that of the passage.
func byPart(pieces []piece) (all []piece) {
	for _, p := range pieces {
		if len(p.parts) == 0 {
			all = append(all, p)
		}
		for _, one := range p.parts {
			all = append(all, piece{place: one.Place, head: p.head, body: one.Text, pages: [][2]int{{0, one.Page}}})
		}
	}
	return all
}

// page is the one on which a line of the body stands, 0 when there are none.
func (p piece) page(line int) (is int) {
	for _, at := range p.pages {
		if at[0] <= line {
			is = at[1]
		}
	}
	return is
}

func paragraphs(p piece) (all []paragraph) {
	var now paragraph
	flush := func() {
		if strings.TrimSpace(now.text) != "" {
			all = append(all, now)
		}
		now = paragraph{}
	}
	fence := ""
	for i, line := range strings.Split(p.body, "\n") {
		trimmed := strings.TrimSpace(line)
		if mark := fenceOf(trimmed); mark != "" && (fence == "" || mark == fence) {
			flush()
			if fence == "" {
				fence = mark
			} else {
				fence = ""
			}
			continue
		}
		if fence != "" { // an example refers to nothing
			continue
		}
		if trimmed == "" || heading.MatchString(line) || listPoint.MatchString(line) || strings.HasPrefix(trimmed, "|") {
			flush()
		}
		if len(now.text)+len(trimmed) > longParagraph {
			flush()
		}
		for len(trimmed) > longParagraph {
			at := longParagraph
			for !utf8.RuneStart(trimmed[at]) {
				at--
			}
			now = paragraph{text: trimmed[:at], lines: [][2]int{{0, p.line + i}}}
			flush()
			trimmed = trimmed[at:]
		}
		if now.text != "" {
			now.text += " "
		}
		now.lines = append(now.lines, [2]int{len(now.text), p.line + i})
		now.text += trimmed
	}
	flush()
	return all
}

// sentence is the one around a place in a paragraph.
func (p paragraph) sentence(from, to int) string {
	begin, end := max(0, from-near), min(len(p.text), to+near)
	for begin > 0 && !utf8.RuneStart(p.text[begin]) {
		begin--
	}
	first := begin
	for i, r := range p.text[begin:end] {
		if i += first; !strings.ContainsRune(".!?؟:;", r) {
			continue
		}
		after := i + utf8.RuneLen(r)
		if r == '.' && shortened.MatchString(lastWord(p.text[:i])) { // "No. 1", "Miller & Sons Ltd. agree"
			continue
		}
		rest := strings.TrimLeft(p.text[after:], ")*_\"”")
		if rest != "" && (rest[0] != ' ' || !begins(rest[1:])) {
			continue
		}
		if after <= from {
			begin = after
		} else if i >= to {
			end = after
			break
		}
	}
	s := strings.TrimSpace(strings.TrimLeft(p.text[begin:end], ")*_\"” "))
	if utf8.RuneCountInString(s) > mostQuote { // around the place, so that it stands in it
		skip := from - begin - mostQuote/3
		if skip > 0 {
			for !utf8.RuneStart(p.text[begin+skip]) {
				skip--
			}
			s = "…" + p.text[begin+skip:end]
		}
	}
	return short(plain(strings.TrimLeft(s, "-*+|>#• ")), mostQuote)
}

// lastWord is the end of a text from the last space on.
func lastWord(text string) string {
	from := max(0, len(text)-20) // none that is shortened is longer
	return text[from+strings.LastIndexAny(text[from:], " \t\n(")+1:]
}

// begins says whether a sentence can begin so: "e.g. this" goes on.
func begins(rest string) bool {
	r, _ := utf8.DecodeRuneInString(strings.TrimLeft(rest, " \"“(*_`["))
	return !unicode.IsLower(r)
}

// pointer is a place in a paragraph that points to something.
type pointer struct {
	from, to int
	at       Address
	rule     string
	kind     string // "" when the words before it say it, see kindOf
}

func relations(project Project, of Address, title string, pieces []piece) (all []persistence.MemoryRelation) {
	known, looked := map[string]int{}, 0 // by the target, where it is in all
	var d *document
	if of.Kind == File || of.Kind == Document {
		if title == of.Name { // it has none
			title = ""
		}
		d = documentOf(of.Kind == Document || formatOf(of.Name) != nil, title, pieces)
		all = d.ownNames()
	}
	for _, p := range byPart(pieces) {
		for _, para := range paragraphs(p) {
			if d != nil && d.formal && (defined.MatchString(p.head) || defined.MatchString(para.text)) {
				d.defining = articleIn(p.place)
			}
			found := project.cites(of, d, para.text, p.place, project.pointers(of, para.text))
			if looked += len(found); looked > mostLooked {
				return all
			}
			for i, f := range found {
				own := f.at.Now() == of.Now()
				if own && f.rule != "clause" {
					continue
				}
				r := persistence.MemoryRelation{Kind: f.kind, Place: p.place, Quote: para.sentence(f.from, f.to),
					Target: f.at.Now(), TargetPlace: f.at.Place, MadeBy: "rule:" + f.rule, State: Checked, Page: p.page(para.line(0) - p.line)}
				if r.Kind == "" && f.rule == "clause" {
					r.Kind = Refers // a clause that is replaced is no document that is
				}
				r.Kind = cmp.Or(r.Kind, kindOf(of, para.text, found[:i+1]))
				if p.line > 0 {
					r.Place = lines(para.line(f.from), para.line(f.from))
				}
				key := r.Target + "#" + r.TargetPlace
				if own { // each clause that cites it
					key += "@" + r.Place
				}
				if at, is := known[key]; is { // the first sentence stays, unless a later one says more
					if all[at].Kind == Refers && r.Kind != Refers {
						all[at] = r
					}
					continue
				}
				if len(all) == mostRelations {
					return all
				}
				known[key] = len(all)
				all = append(all, r)
			}
		}
	}
	return all
}

// kindOf reads the words before the last pointer of a paragraph. In "Supersedes 0003 and 0004" both are
// replaced: what stands between two pointers counts only when it says something.
func kindOf(of Address, text string, found []pointer) string {
	last := found[len(found)-1]
	if last.rule == "revert" {
		return Repeals
	}
	from := last.from
	for i := len(found) - 2; i >= max(0, len(found)-mostTogether) && together.MatchString(text[found[i].to:from]); i-- {
		from = found[i].from
	}
	before, whole := text[:from], from <= near
	if !whole { // what says it stands right before it
		before = before[from-near:]
	}
	if i := strings.LastIndexAny(before, "[("); i >= 0 && i == len(strings.TrimRight(before, " "))-1 {
		before = before[:i]
	}
	switch {
	case whole && (wholeNew.MatchString(before) || last.at.Kind == Name && thisNew.MatchString(before)):
		return Replaces
	case whole && wholeOld.MatchString(before):
		return ReplacedBy
	case builds.MatchString(before):
		return BasedOn
	case (of.Kind == Commit || of.Kind == Change) && last.at.Kind == Ticket && ends.MatchString(before):
		return Implements
	}
	return Refers
}

// pointers finds them in a paragraph, from the left. A part of the text points to one thing only.
func (p Project) pointers(of Address, text string) (found []pointer) {
	taken := func(from, to int) bool {
		for _, f := range found {
			if from < f.to && f.from < to {
				return true
			}
		}
		return false
	}
	add := func(from, to int, at Address, rule string) {
		if at.Name != "" && !taken(from, to) {
			found = append(found, pointer{from: from, to: to, at: at, rule: rule})
		}
	}
	for _, m := range mdLink.FindAllStringSubmatchIndex(text, -1) {
		rule := "link"
		if strings.HasSuffix(text[:m[0]], "!") {
			rule = pictured
		}
		add(m[0], m[1], p.linked(of, text[m[2]:m[3]]), rule)
		if !taken(m[0], m[1]) { // a link to the outside: the words in it are not ours either
			found = append(found, pointer{from: m[0], to: m[1]})
		}
	}
	for _, m := range imgTag.FindAllStringSubmatchIndex(text, -1) {
		add(m[0], m[1], p.linked(of, text[m[2]:m[3]]), pictured)
	}
	for _, m := range webLink.FindAllStringIndex(text, -1) {
		if !taken(m[0], m[1]) {
			found = append(found, pointer{from: m[0], to: m[1], at: p.linked(of, strings.TrimRight(text[m[0]:m[1]], ".,;:")), rule: "link"})
		}
	}
	for _, m := range reverts.FindAllStringSubmatchIndex(text, -1) {
		add(m[0], m[1], Address{Kind: Commit, Name: shortHash(text[m[2]:m[3]])}, "revert")
	}
	for _, m := range filePath.FindAllStringIndex(text, -1) {
		add(m[0], m[1], p.file(text[m[0]:m[1]]), "path")
	}
	for _, m := range adrNr.FindAllStringSubmatchIndex(text, -1) {
		at := 2
		if m[2] < 0 {
			at = 4
		}
		if name := p.numbers[strings.TrimLeft(text[m[at]:m[at+1]], "0")]; name != "" {
			add(m[0], m[1], Address{Kind: File, Name: name}, "number")
		}
	}
	for _, m := range ticketNr.FindAllStringSubmatchIndex(text, -1) {
		add(m[2]-1, m[3], Address{Kind: Ticket, Name: text[m[2]:m[3]]}, "number")
	}
	if p.apart {
		for _, m := range mergeNr.FindAllStringSubmatchIndex(text, -1) {
			add(m[2]-1, m[3], Address{Kind: Change, Name: text[m[2]:m[3]]}, "number")
		}
	}
	inOrder := make([]pointer, 0, len(found))
	for _, f := range found {
		if f.at.Name != "" {
			inOrder = append(inOrder, f)
		}
	}
	for i := range inOrder { // there are few
		for j := i; j > 0 && inOrder[j].from < inOrder[j-1].from; j-- {
			inOrder[j], inOrder[j-1] = inOrder[j-1], inOrder[j]
		}
	}
	return inOrder
}

// file is the address of a path in a text, when there is such a file or folder.
func (p Project) file(said string) Address {
	name, place := said, ""
	if m := lineOf.FindStringSubmatchIndex(said); m != nil {
		name = said[:m[0]]
		place = "L" + said[m[2]:m[3]]
		if m[4] >= 0 {
			place += "-L" + said[m[4]:m[5]]
		}
	}
	name = strings.TrimPrefix(name, "./")
	if p.files[name] {
		return Address{Kind: File, Name: name, Place: place}
	}
	if decisions.MatchString(name) { // "docs/adr/0032"
		if f := p.numbers[strings.TrimLeft(decisionNumber.FindString(path.Base(name)), "0")]; f != "" && path.Dir(f) == path.Dir(name) {
			return Address{Kind: File, Name: f}
		}
	}
	return Address{}
}

// linked is where a link goes to: in the repository, or to something of this project at its Git
// server. Of a link to a file that is not there it is the address that it would have: a gap.
func (p Project) linked(of Address, target string) Address {
	u, err := url.Parse(target)
	if err != nil {
		return Address{}
	}
	if u.Scheme != "" || u.Host != "" {
		rest, ours := strings.CutPrefix(target, p.Address+"/")
		if !ours || p.Address == "" {
			return Address{}
		}
		parts := strings.Split(strings.TrimPrefix(strings.SplitN(strings.SplitN(rest, "?", 2)[0], "#", 2)[0], "-/"), "/")
		if len(parts) < 2 {
			return Address{}
		}
		switch parts[0] {
		case "issues":
			if number(parts[1]) {
				return Address{Kind: Ticket, Name: parts[1]}
			}
		case "pull", "pulls", "merge_requests":
			if number(parts[1]) {
				return Address{Kind: Change, Name: parts[1]}
			}
		case "commit":
			return Address{Kind: Commit, Name: shortHash(parts[1])}
		case "blob", "tree":
			if len(parts) > 2 {
				return p.file(strings.Join(parts[2:], "/") + lineMark(u.Fragment))
			}
		case "src":
			if len(parts) > 3 {
				return p.file(strings.Join(parts[3:], "/") + lineMark(u.Fragment))
			}
		}
		return Address{}
	}
	if of.Kind != File || u.Path == "" || strings.HasPrefix(u.Path, "/") {
		return Address{}
	}
	name := path.Join(path.Dir(of.Name), u.Path)
	if strings.HasPrefix(name, "..") {
		return Address{}
	}
	return Address{Kind: File, Name: name, Place: u.Fragment}
}

func lineMark(fragment string) string {
	if strings.HasPrefix(fragment, "L") {
		return "#" + fragment
	}
	return ""
}

// shortHash is how a commit is called here.
func shortHash(hash string) string { return strings.ToLower(hash[:min(len(hash), 12)]) }
