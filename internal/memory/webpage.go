package memory

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// A web page has no lines that somebody could cite: its paragraphs are counted instead, and p_12-p_14
// is a place in it. What a reader of the page does not see is not read: programs, styles, and what is
// hidden, because that is where somebody would put a sentence that is meant for an agent only.

// webpage takes a page apart as markdown does with a text. The bodies are Markdown.
func webpage(text string) (title string, pieces []piece) {
	root, err := html.Parse(strings.NewReader(strings.ReplaceAll(text, lineBreak, "")))
	if err != nil { // it is nested deeper than any page
		return "", nil
	}
	w := &pageReader{}
	w.walk(root)
	w.flush()
	return w.title(), assemble(withNumbers(w.blocks, 0))
}

// block is a paragraph, a point of a list, a table or a heading.
type block struct {
	text  string
	depth int // of a heading, else 0
	table bool
	note  bool // a footnote: its number is not one of the document
	page  int  // on which it begins, 0 where there are none
}

type pageReader struct {
	named  string // by <title>
	blocks []block
	now    strings.Builder // the paragraph that is being read
	before string          // the sign of a point in a list
}

func (w *pageReader) title() string {
	if w.named != "" {
		return w.named
	}
	for _, b := range w.blocks {
		if b.depth > 0 {
			return plain(b.text)
		}
	}
	return ""
}

func (w *pageReader) add(b block) {
	if b.text != "" {
		w.blocks = append(w.blocks, b)
	}
}

func (w *pageReader) flush() {
	text := oneLine(w.now.String())
	w.now.Reset()
	if text != "" {
		w.add(block{text: w.before + text})
		w.before = ""
	}
}

// oneLine is a text as a browser sets it, except that a <br> stays a new line.
func oneLine(text string) string {
	all := strings.Split(text, lineBreak)
	for i, line := range all {
		all[i] = strings.Join(strings.Fields(line), " ")
	}
	return strings.TrimSpace(strings.Join(all, "\n"))
}

const lineBreak = "\x01"

// Elements that begin and end a paragraph. All others stand in one.
var ofItsOwn = map[atom.Atom]bool{
	atom.Address: true, atom.Article: true, atom.Aside: true, atom.Blockquote: true, atom.Body: true, atom.Caption: true, atom.Dd: true, atom.Details: true, atom.Dialog: true, atom.Div: true, atom.Dl: true, atom.Dt: true,
	atom.Fieldset: true, atom.Figcaption: true, atom.Figure: true, atom.Footer: true, atom.Form: true, atom.Header: true, atom.Hr: true, atom.Html: true, atom.Legend: true, atom.Li: true, atom.Main: true, atom.Menu: true,
	atom.Nav: true, atom.Ol: true, atom.Option: true, atom.P: true, atom.Section: true, atom.Summary: true, atom.Ul: true, atom.Table: true, atom.Pre: true,
	atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true,
}

// What nobody reads on a page.
var unread = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Template: true, atom.Svg: true, atom.Math: true, atom.Iframe: true, atom.Object: true, atom.Canvas: true, atom.Audio: true, atom.Video: true, atom.Datalist: true,
}

func attribute(n *html.Node, name string) (string, bool) {
	for _, a := range n.Attr {
		if a.Namespace == "" && a.Key == name {
			return a.Val, true
		}
	}
	return "", false
}

var unseen = regexp.MustCompile(`(?:^|;)(?:display:none|visibility:hidden|(?:font-size|opacity):0(?:\.0+)?(?:px|r?em|%)?)(?:!important)?(?:;|$)`)

func hiddenIn(n *html.Node) bool {
	if _, is := attribute(n, "hidden"); is {
		return true
	}
	if v, _ := attribute(n, "aria-hidden"); strings.EqualFold(v, "true") {
		return true
	}
	style, _ := attribute(n, "style")
	return unseen.MatchString(strings.ToLower(strings.Join(strings.Fields(style), "")))
}

func (w *pageReader) walk(n *html.Node) {
	switch n.Type {
	case html.TextNode:
		w.now.WriteString(n.Data)
		return
	case html.CommentNode, html.DoctypeNode:
		return
	case html.ElementNode:
		if unread[n.DataAtom] || hiddenIn(n) {
			return
		}
	}
	inside := func() {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			w.walk(c)
		}
	}
	switch n.DataAtom {
	case atom.Head:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.DataAtom == atom.Title && w.named == "" {
				w.named = oneLine(wordsIn(c))
			}
		}
	case atom.Br:
		w.now.WriteString(lineBreak)
	case atom.Img:
		alt, _ := attribute(n, "alt")
		w.now.WriteString(" " + alt + " ")
	case atom.A:
		to, _ := attribute(n, "href")
		if holdsParagraphs(n) || !leads(to) {
			inside()
			return
		}
		if text := strings.NewReplacer("[", "(", "]", ")", lineBreak, " ").Replace(oneLine(wordsIn(n))); text != "" {
			w.now.WriteString("[" + text + "](" + strings.NewReplacer(" ", "%20", "(", "%28", ")", "%29").Replace(to) + ")")
		}
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		w.flush()
		inside()
		text := strings.ReplaceAll(oneLine(w.now.String()), "\n", " ")
		w.now.Reset()
		w.before = ""
		if text != "" {
			w.add(block{text: text, depth: int(n.Data[1] - '0')})
		}
	case atom.Pre:
		w.flush()
		if text := strings.Trim(strings.ReplaceAll(wordsIn(n), lineBreak, "\n"), "\n"); strings.TrimSpace(text) != "" {
			w.add(block{text: "```\n" + strings.ReplaceAll(text, "```", "'''") + "\n```"})
		}
	case atom.Table:
		w.flush()
		w.table(n)
	case atom.Li:
		w.flush()
		w.before = w.point(n)
		inside()
		w.flush()
		w.before = ""
	default:
		if ofItsOwn[n.DataAtom] {
			w.flush()
			inside()
			w.flush()
			return
		}
		inside()
	}
}

// leads says whether a link goes to a page or a file, and not to a program or into the page itself.
func leads(to string) bool {
	u, err := url.Parse(strings.TrimSpace(to))
	return err == nil && (u.Scheme == "" || u.Scheme == "http" || u.Scheme == "https") && (u.Path != "" || u.Host != "")
}

func holdsParagraphs(n *html.Node) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if c.Type == html.ElementNode && (ofItsOwn[c.DataAtom] || holdsParagraphs(c)) {
			return true
		}
	}
	return false
}

// wordsIn is all that somebody sees in an element, one after the other.
func wordsIn(n *html.Node) string {
	var b strings.Builder
	var add func(*html.Node)
	add = func(n *html.Node) {
		switch {
		case n.Type == html.TextNode:
			b.WriteString(n.Data)
		case n.Type != html.ElementNode || unread[n.DataAtom] || hiddenIn(n):
		case n.DataAtom == atom.Br:
			b.WriteString(lineBreak)
		case n.DataAtom == atom.Img:
			alt, _ := attribute(n, "alt")
			b.WriteString(" " + alt + " ")
		default:
			if ofItsOwn[n.DataAtom] {
				b.WriteString(" ")
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				add(c)
			}
			if ofItsOwn[n.DataAtom] {
				b.WriteString(" ")
			}
		}
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		add(c)
	}
	return b.String()
}

// table writes a table as Markdown does. One that only arranges the page, with other tables or
// headings in its cells, is read as if it were none.
func (w *pageReader) table(n *html.Node) {
	var rows [][]string
	arranges := false
	var find func(*html.Node)
	find = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode || unread[c.DataAtom] || hiddenIn(c) {
				continue
			}
			switch c.DataAtom {
			case atom.Caption:
				w.walk(c)
			case atom.Tr:
				var row []string
				for cell := c.FirstChild; cell != nil; cell = cell.NextSibling {
					if (cell.DataAtom == atom.Td || cell.DataAtom == atom.Th) && !hiddenIn(cell) {
						arranges = arranges || holds(cell, atom.Table, atom.H1, atom.H2, atom.H3)
						row = append(row, strings.NewReplacer("|", "/", "\n", " ").Replace(oneLine(wordsIn(cell))))
					}
				}
				if strings.Join(row, "") != "" {
					rows = append(rows, row)
				}
			default:
				find(c)
			}
		}
	}
	find(n)
	if arranges || isList(rows) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			w.cells(c)
		}
		return
	}
	var b strings.Builder
	for i, row := range rows {
		b.WriteString("| " + strings.Join(row, " | ") + " |\n")
		if i == 0 {
			b.WriteString("|" + strings.Repeat("---|", len(row)) + "\n")
		}
	}
	w.add(block{text: strings.TrimSpace(b.String()), table: true})
}

// isList says whether a table only sets numbers beside their paragraphs, as laws and contracts do.
func isList(rows [][]string) bool {
	numbers := 0
	for _, row := range rows {
		row = slices.DeleteFunc(slices.Clone(row), func(cell string) bool { return cell == "" })
		if len(row) > 2 || len(row) == 2 && !onlyNumber.MatchString(row[0]) {
			return false
		}
		if len(row) == 2 {
			numbers++
		}
	}
	return numbers > 0
}

// onlyNumber is the number of a paragraph, or the sign of a point, without its text.
var onlyNumber = regexp.MustCompile(`^(?:[•·▪◦‣■□–—\-*]|(?:\d{1,3}\.)+\d{0,3}\.?|\d{1,3}[.)]|\(?[\p{L}\d]{1,5}\)|[A-Za-z]\.|§+ ?\d+[a-z]?)$`)

// withNumbers puts the numbers that stand alone since then before the paragraphs that follow them.
func withNumbers(blocks []block, from int) []block {
	out := blocks[:from:from]
	for i := from; i < len(blocks); i++ {
		b := blocks[i]
		if i+1 < len(blocks) && b.depth == 0 && !b.table && onlyNumber.MatchString(b.text) && !blocks[i+1].table {
			i++
			sign := b.text
			if strings.ContainsAny(sign, "•·▪◦‣■□–—-*") {
				sign = "-"
			}
			b = blocks[i]
			b.text = sign + " " + b.text
		}
		out = append(out, b)
	}
	return out
}

// point is the sign before a point of a list: "- ", or the number that a browser puts there.
func (w *pageReader) point(n *html.Node) string {
	list := n.Parent
	if list == nil || list.DataAtom != atom.Ol {
		return "- "
	}
	at := 1
	if v, is := attribute(list, "start"); is {
		if v, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			at = v
		}
	}
	if _, is := attribute(list, "reversed"); is {
		return "- " // nobody cites these
	}
	for c := list.FirstChild; c != nil; c = c.NextSibling {
		if c.DataAtom != atom.Li {
			continue
		}
		if v, is := attribute(c, "value"); is {
			if v, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
				at = v
			}
		}
		if c == n {
			break
		}
		at++
	}
	kind, _ := attribute(list, "type")
	return numbered(at, map[string]string{"a": "lowerLetter", "A": "upperLetter", "i": "lowerRoman", "I": "upperRoman"}[kind]) + ". "
}

func (w *pageReader) cells(n *html.Node) {
	if n.DataAtom == atom.Td || n.DataAtom == atom.Th {
		w.flush()
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			w.walk(c)
		}
		w.flush()
		return
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		w.cells(c)
	}
}

func holds(n *html.Node, what ...atom.Atom) bool {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if slices.Contains(what, c.DataAtom) || holds(c, what...) {
			return true
		}
	}
	return false
}

// byLength puts the paragraphs together that stand under one heading, up to the size of a passage.
func byLength(blocks []block) (all []piece) {
	var heads, block []string
	var pages [][2]int
	begin, size, line := 1, 0, 0
	flush := func(next int) {
		if len(block) > 0 {
			head := strings.Join(slices.DeleteFunc(slices.Clone(heads), func(h string) bool { return h == "" }), " › ")
			all = append(all, piece{place: counted(begin, next-1), head: short(head, mostHead), body: strings.Join(block, "\n\n"), pages: pages})
		}
		block, pages, begin, size, line = nil, nil, next, 0, 0
	}
	for i, b := range blocks {
		nr, letters := i+1, utf8.RuneCountInString(b.text)
		if b.depth > 0 {
			flush(nr)
			for len(heads) < b.depth {
				heads = append(heads, "")
			}
			heads = append(heads[:b.depth-1], plain(b.text))
			b.text = strings.Repeat("#", b.depth) + " " + b.text
		} else if size > 0 && size+letters > passageSize {
			flush(nr)
		}
		if n := len(pages); b.page > 0 && (n == 0 || pages[n-1][1] != b.page) {
			pages = append(pages, [2]int{line, b.page})
		}
		line += strings.Count(b.text, "\n") + 2
		block = append(block, b.text)
		size += letters
	}
	flush(len(blocks) + 1)
	return all
}

// counted is the place of some paragraphs, as lines is that of lines.
func counted(from, to int) string {
	if from == to {
		return fmt.Sprintf("p_%d", from)
	}
	return fmt.Sprintf("p_%d-p_%d", from, to)
}

// countedOf reads such a place, 0 and 0 for none.
func countedOf(place string) (from, to int) {
	a, b, two := strings.Cut(place, "-")
	number := func(s string) int {
		n, is := strings.CutPrefix(s, "p_")
		if !is {
			return 0
		}
		v, _ := strconv.Atoi(n)
		return v
	}
	from = number(a)
	if to = from; two {
		to = number(b)
	}
	if from < 1 || to < from {
		return 0, 0
	}
	return from, to
}
