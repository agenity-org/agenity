package memory

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/pdf"
)

// A PDF has words at places, and no paragraphs. What belongs together is found as a reader finds it: by the distance of
// the lines, by where they begin and end, and by the size of the letters (docs/adr/0044). The order in which the file
// draws the words is nearly always the order of reading, also in columns and tables, so it is kept unless a line jumps
// up over what stands above it.

// stretch are words of one line without a wide gap between them.
type stretch struct {
	text        string
	left, right float64
	base, size  float64
	bold        bool
	strong      bool // its first word is bold
	fades       bool // its last word is not
	turn        int
	first       float64 // the width of the first word
	last        float64 // the base of the last one
}

// row is what stands beside each other on a page.
type row struct {
	cells []stretch
	page  int
	edge  bool // near an end of its page
	aside bool // it runs up or down beside the text
	note  bool // under the text of its page, in smaller letters, or aside
}

func (r row) base() float64 { return r.cells[0].base }
func (r row) size() float64 { return r.cells[0].size }

func (r row) text() string {
	all := make([]string, len(r.cells))
	for i, c := range r.cells {
		all[i] = c.text
	}
	return strings.Join(all, " ")
}

func distance(aLeft, aRight, bLeft, bRight float64) float64 { return max(bLeft-aRight, aLeft-bRight) }

// stretches puts the words of a page together, in the order of the file.
func stretches(words []pdf.Word) (all []stretch) {
	for _, w := range words {
		one := stretch{w.Text, w.Left, w.Right, w.Base, w.Size, w.Bold, w.Bold, !w.Bold, w.Turn, w.Right - w.Left, w.Base}
		if n := len(all); n > 0 && all[n-1].takes(w) {
			all[n-1].add(w)
			continue
		}
		all = append(all, one)
	}
	return all
}

const wideGap = 1.0 // of the size of the letters: no space in a sentence is as wide

func (s stretch) takes(w pdf.Word) bool {
	size := max(s.size, w.Size)
	return w.Turn == s.turn && math.Abs(w.Base-s.base) <= 0.5*size && distance(s.left, s.right, w.Left, w.Right) <= wideGap*size &&
		(math.Abs(w.Base-s.base) <= 0.15*size || min(s.size, w.Size) < 0.85*size) // a small letter stands higher or lower
}

var onlyDigits = regexp.MustCompile(`^\d{1,3}$`)

var raised = strings.NewReplacer("0", "⁰", "1", "¹", "2", "²", "3", "³", "4", "⁴", "5", "⁵", "6", "⁶", "7", "⁷", "8", "⁸", "9", "⁹")

func (s *stretch) add(w pdf.Word) {
	text, space := w.Text, w.Space
	if math.Abs(w.Base-s.last) > 0.15*max(s.size, w.Size) { // the file has no space where a small letter ends
		space = space || distance(s.left, s.right, w.Left, w.Right) > 0.15*max(s.size, w.Size)
	}
	if w.Size < 0.85*s.size && w.Base < s.base-0.15*s.size {
		text = raised.Replace(text)
	}
	if w.Size > s.size { // it began with a small one, the number of a note
		if s.size < 0.85*w.Size && s.base < w.Base-0.15*w.Size && onlyDigits.MatchString(s.text) {
			s.text, space = raised.Replace(s.text), true
		}
		s.size, s.base = w.Size, w.Base
	}
	if before := w.Right <= s.left; before != pdf.RightToLeft(s.text+text) && (before || w.Left >= s.right) { // drawn later
		s.text, s.strong, s.first = text+" "+s.text, w.Bold, w.Right-w.Left
	} else {
		if space {
			text = " " + text
		}
		s.text, s.fades = s.text+text, !w.Bold
	}
	s.last = w.Base
	s.left, s.right, s.bold = min(s.left, w.Left), max(s.right, w.Right), s.bold && w.Bold
}

// inOrder puts what jumps up over other lines where a reader finds it: headers that the file draws at the end, what was
// filled into a form. A new column jumps up too, and goes on below its first line, beside what was there before.
func inOrder(all []stretch) (out []stretch) {
	over := func(a, b stretch) bool { return distance(a.left, a.right, b.left, b.right) < 0 }
	for i, s := range all {
		n := len(out)
		if n == 0 || s.turn != out[n-1].turn || s.base > out[n-1].base-0.5*s.size {
			out = append(out, s)
			continue
		}
		if !over(s, out[n-1]) {
			cell := slices.ContainsFunc(out[max(0, n-mostBeside):], func(o stretch) bool { return math.Abs(o.base-s.base) < 0.3*s.size })
			goesOn := i+1 < len(all) && over(all[i+1], s) && all[i+1].base > s.base && all[i+1].base < s.base+4*s.size
			if cell || goesOn {
				out = append(out, s)
				continue
			}
		}
		at, beside, above := 0, math.Inf(1), math.Inf(-1)
		for i, o := range out {
			if o.turn != s.turn {
				continue
			}
			if d := distance(o.left, o.right, s.left, s.right); math.Abs(o.base-s.base) < 0.3*s.size && d < beside && (s.left > o.left) != pdf.RightToLeft(s.text) {
				at, beside = i+1, d
			} else if math.IsInf(beside, 1) && d < 0 && o.base < s.base && o.base >= above {
				at, above = i+1, o.base
			}
		}
		out = slices.Insert(out, at, s)
	}
	return out
}

const mostBeside = 6 // lines of a cell that others stand beside; with more it is a column of text

// rows puts beside each other what stands on one line, also when the file draws a table cell by cell.
func rows(all []stretch, page int, width, height float64) (out []row) {
	split := gutter(all, width)
	columns := func(a, b stretch) bool { // both are lines of a page with two columns of text
		return split > 0 && (a.left < split) != (b.left < split) && (ofColumn(a, width) || ofColumn(b, width))
	}
	after := func(a, b stretch) bool { // b stands behind a
		d := distance(a.left, a.right, b.left, b.right)
		return a.turn == b.turn && d > 0 && (b.left > a.left) != pdf.RightToLeft(a.text)
	}
next:
	for _, s := range all {
		for back := 1; back <= min(len(out), mostBeside); back++ {
			r := &out[len(out)-back]
			same := math.Abs(r.base()-s.base) <= 0.3*max(s.size, r.size())
			if !after(r.cells[len(r.cells)-1], s) || !same && r.base() < s.base {
				if back > 1 && r.base() < s.base && r.cells[0].turn == s.turn { // beside them, and on no line of theirs
					out = slices.Insert(out, len(out)-back+1, row{cells: []stretch{s}, page: page})
					continue next
				}
				break
			}
			if same && !columns(r.cells[len(r.cells)-1], s) {
				r.cells = append(r.cells, s)
				continue next
			}
		}
		out = append(out, row{cells: []stretch{s}, page: page})
	}
	for i := range out {
		if out[i].cells[0].turn == 0 {
			out[i].edge = out[i].base() < 0.12*height || out[i].base() > 0.88*height
		}
		out[i].cells = withNumber(out[i].cells)
	}
	return out
}

func ofColumn(s stretch, width float64) bool {
	return s.right-s.left > 0.25*width && strings.Count(s.text, " ") >= 4
}

// gutter is where the space between two columns of text lies, 0 on a page without them.
func gutter(all []stretch, width float64) float64 {
	type column struct {
		left, right float64
		lines       int
	}
	var columns []column
	for _, s := range all {
		if !ofColumn(s, width) {
			continue
		}
		at := slices.IndexFunc(columns, func(c column) bool { return math.Abs(c.left-s.left) < 3 || math.Abs(c.right-s.right) < 3 })
		if at < 0 {
			columns = append(columns, column{s.left, s.right, 1})
			continue
		}
		c := &columns[at]
		c.left, c.right, c.lines = min(c.left, s.left), max(c.right, s.right), c.lines+1
	}
	const many = 8
	columns = slices.DeleteFunc(columns, func(c column) bool { return c.lines < many })
	slices.SortFunc(columns, func(a, b column) int { return cmp.Compare(a.left, b.left) })
	for i := 1; i < len(columns); i++ {
		if columns[i-1].right < columns[i].left {
			return (columns[i-1].right + columns[i].left) / 2
		}
	}
	return 0
}

// withNumber puts a number that stands far before its paragraph back to it.
func withNumber(cells []stretch) []stretch {
	if len(cells) < 2 || !onlyNumber.MatchString(cells[0].text) || distance(cells[0].left, cells[0].right, cells[1].left, cells[1].right) > 6*cells[0].size {
		return cells
	}
	a, b := cells[0], cells[1]
	b.text, b.first = a.text+" "+b.text, a.first
	b.left, b.right = min(a.left, b.left), max(a.right, b.right)
	return append([]stretch{b}, cells[2:]...)
}

var (
	numbers  = regexp.MustCompile(`\d+|(?i)\b[ivxlc]+$|^[ivxlc]+\b`)
	onlyPage = regexp.MustCompile(`(?i)^[-–— ]*(?:page|seite|p\.|s\.|صفحة)?\s*(?:\d{1,4}|[ivxlc]{1,6})\s*(?:(?:/|of|von|de|sur|من)\s*\d{1,4})?[-–— ]*$`)
)

// withoutEdges leaves out the numbers of the pages, and what stands at the same place of many of them. Once it is read:
// the number of a contract often stands there and nowhere else.
func withoutEdges(all []row) []row {
	pages := 0 // with text
	key := func(r row) string { return numbers.ReplaceAllString(strings.ToLower(r.text()), "0") }
	at := map[string][]row{}
	before := 0
	for _, r := range all {
		if r.page != before {
			before = r.page
			pages++
		}
		if r.edge {
			at[key(r)] = append(at[key(r)], r)
		}
	}
	said := map[string]bool{}
	var out []row
	for _, r := range all {
		if !r.edge {
			out = append(out, r)
			continue
		}
		on := map[int]bool{}
		for _, o := range at[key(r)] {
			if math.Abs(o.base()-r.base()) < 6 {
				on[o.page] = true
			}
		}
		n := len(on)
		switch often := n > 1 && 10*n >= 3*pages || n > 3 && 10*n >= pages; {
		case onlyPage.MatchString(r.text()):
		case !often:
			out = append(out, r)
		case !said[key(r)] && strings.ContainsFunc(r.text(), unicode.IsLetter):
			said[key(r)], r.note = true, true
			out = append(out, r)
		}
	}
	return out
}

// withoutContents leaves out a table of contents: it says again what comes. Its lines end with the number of a page, and
// what stands before that stands once more in the document.
func withoutContents(all []row) []row {
	says := map[string]int{}
	plain := func(s string) string {
		return strings.ToLower(strings.Join(strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " "))
	}
	for _, r := range all {
		says[plain(r.text())]++
	}
	contents := make([]bool, len(all))
	for i, r := range all {
		m := endsWithPage.FindStringSubmatch(r.text())
		if m == nil || plain(m[1]) == "" {
			continue
		}
		contents[i] = strings.Contains(m[0], "....") || strings.Contains(m[0], ". . .") || says[plain(m[1])] > 0
	}
	is := func(i int) bool { return i >= 0 && i < len(all) && contents[i] }
	var out []row
	for i, r := range all {
		// An entry can have two lines, and only the last one has the page.
		first := !is(i) && is(i-1) && is(i+1) && all[i+1].page == r.page && all[i+1].base()-r.base() < 1.6*r.size()
		if !first && (!is(i) || !is(i-1) && !is(i+1)) {
			out = append(out, r)
		}
	}
	return out
}

var endsWithPage = regexp.MustCompile(`^(.*?\pL.*?)[ .…·_]*\s(\d{1,4}|[ivxl]{1,6})$`)

// tableAt reads the table that begins with this row. next is the row after it, i when there is none.
func tableAt(all []row, i int) (text string, next int) {
	type column struct{ left, right float64 }
	var columns []column
	fit := func(r row) ([]column, bool) { // the columns with this row, false when it lies over two of them
		now := slices.Clone(columns)
		for _, c := range r.cells {
			over := -1
			for k := range now {
				if distance(now[k].left, now[k].right, c.left, c.right) < 0.3*c.size {
					if over >= 0 {
						return nil, false
					}
					over = k
				}
			}
			if over < 0 {
				now = append(now, column{c.left, c.right})
			} else {
				now[over] = column{min(now[over].left, c.left), max(now[over].right, c.right)}
			}
		}
		return now, true
	}
	first := all[i]
	if len(first.cells) < 2 {
		return "", i
	}
	many, pitch := 0, math.Inf(1)
	end := i
	for ; end < len(all); end++ {
		r := all[end]
		if r.page != first.page || r.cells[0].turn != first.cells[0].turn {
			break
		}
		if end > i {
			down := r.base() - all[end-1].base()
			if down > 4*max(r.size(), first.size()) || down < 0 {
				break
			}
			if down > 0 {
				pitch = min(pitch, down)
			}
		}
		now, is := fit(r)
		if !is || len(now) > 30 {
			break
		}
		if len(r.cells) > 1 {
			many++
		}
		columns = now
	}
	for end > i && len(all[end-1].cells) < 2 && !within1(all[end-1], all[i:end]) { // lines after the table
		end--
	}
	if many < 2 || len(columns) < 2 {
		return "", i
	}
	apart, close := 0, 0
	for k := i + 1; k < end; k++ {
		if down := all[k].base() - all[k-1].base(); down > 1.25*pitch {
			apart++
		} else {
			close++
		}
	}
	spaced := apart > close && close > 0 // the rows stand apart, the lines of one do not
	rtl := pdf.RightToLeft(first.text())
	slices.SortFunc(columns, func(a, b column) int {
		if rtl {
			a, b = b, a
		}
		return cmp.Compare(a.left, b.left)
	})
	var rows [][]string
	used := map[int]bool{}
	for k, r := range all[i:end] {
		texts := make([]string, len(columns))
		for _, c := range r.cells {
			for n, col := range columns {
				if distance(col.left, col.right, c.left, c.right) < 0 {
					texts[n] = strings.TrimSpace(texts[n] + " " + c.text)
					used[n] = true
					break
				}
			}
		}
		// A row that has little and stands close under the one before goes on with it.
		if k > 0 && (spaced || 2*len(r.cells) <= len(columns)) && r.base()-all[i+k-1].base() <= 1.1*pitch {
			last := rows[len(rows)-1]
			for n, t := range texts {
				last[n] = joined(last[n], t)
			}
			continue
		}
		rows = append(rows, texts)
	}
	if len(rows) < 2 || len(used) < 2 {
		return "", i
	}
	var b strings.Builder
	for k, texts := range rows {
		for n := range texts {
			texts[n] = strings.NewReplacer("|", "/", "\n", " ").Replace(texts[n])
		}
		b.WriteString("| " + strings.Join(texts, " | ") + " |\n")
		if k == 0 {
			b.WriteString("|" + strings.Repeat("---|", len(texts)) + "\n")
		}
	}
	return strings.TrimSpace(b.String()), end
}

// within1 says whether a row of one cell goes on with a cell above it and is no line of the text after the table.
func within1(r row, table []row) bool {
	for _, o := range table {
		if len(o.cells) < 2 {
			continue
		}
		for n, c := range o.cells {
			if math.Abs(c.left-r.cells[0].left) < 1 && (n+1 == len(o.cells) || r.cells[0].right < o.cells[n+1].left) {
				return true
			}
		}
	}
	return false
}

// line is a row of text on its way into a paragraph. begin and end go in the direction in which it is read.
type line struct {
	text       string
	begin, end float64
	base, size float64
	first      float64
	bold       bool
	strong     bool // it begins with a bold word
	fades      bool // it ends with one that is not
	page, turn int
	edge       float64 // where the lines around it end
}

func asLine(r row) line {
	first := r.cells[0]
	l := line{text: r.text(), base: first.base, size: first.size, first: first.first, bold: true, strong: first.strong, fades: r.cells[len(r.cells)-1].fades, page: r.page, turn: first.turn}
	left, right := first.left, first.right
	for _, c := range r.cells {
		left, right, l.bold = min(left, c.left), max(right, c.right), l.bold && c.bold
	}
	if l.begin, l.end = left, right; pdf.RightToLeft(l.text) {
		l.begin, l.end = -right, -left
	}
	return l
}

// paper is a document on its way from rows to blocks.
type paper struct {
	body   float64 // the size of its ordinary letters
	bold   bool    // they are bold
	pitch  float64 // from one line to the next, for a size of one
	blocks []block
	now    []line // the paragraph that is being read
	notes  []block
	sizes  []float64 // of the headings, the largest first
}

func (p *paper) measure(all []line) {
	letters, pitch := map[float64]int{}, map[float64]int{}
	bold := 0
	for i, l := range all {
		if n := utf8.RuneCountInString(l.text); l.bold {
			bold += n
		} else {
			bold -= n
		}
		letters[math.Round(l.size*2)/2] += utf8.RuneCountInString(l.text)
		if i > 0 && all[i-1].page == l.page && math.Abs(all[i-1].size-l.size) < 0.1*l.size && math.Abs(all[i-1].begin-l.begin) < l.size {
			if down := (l.base - all[i-1].base) / l.size; down > 0.8 && down < 2.6 {
				pitch[math.Round(down*20)/20] += utf8.RuneCountInString(all[i-1].text)
			}
		}
	}
	most := func(count map[float64]int, other float64) float64 {
		best := 0
		for v, n := range count {
			if n > best || n == best && v < other {
				best, other = n, v
			}
		}
		return other
	}
	p.body, p.pitch, p.bold = most(letters, 10), most(pitch, 1.2), bold > 0
	// Where the lines around one end says whether its own end was a choice.
	for from := 0; from < len(all); {
		to := from + 1
		for ; to < len(all); to++ {
			a, b := all[to-1], all[to]
			if down := b.base - a.base; b.page != a.page || b.turn != a.turn || down <= 0 || down > 1.3*p.pitch*max(a.size, b.size) || math.Abs(a.size-b.size) > 0.1*b.size {
				break
			}
		}
		edge := math.Inf(-1)
		for _, l := range all[from:to] {
			edge = max(edge, l.end)
		}
		for i := from; i < to; i++ {
			all[i].edge = edge
		}
		from = to
	}
}

var endsSentence = regexp.MustCompile(`[.;:!?؟؛]["'”’»)\]⁰¹²³⁴-⁹]*$`)

// goesOn says whether a line belongs to the paragraph before it.
func (p *paper) goesOn(l line) bool {
	n := len(p.now)
	if n == 0 {
		return false
	}
	a, first := p.now[n-1], p.now[0]
	if math.Abs(a.size-l.size) > 0.1*l.size || a.turn != l.turn || a.bold != l.bold && (a.bold || l.bold) && n == 1 && len(strings.Fields(a.text)) < 12 {
		return false
	}
	small := startsSmall(l.text)
	hyphen := strings.HasSuffix(a.text, "\u00ad") || strings.HasSuffix(a.text, "\u2010") || small && cutHere.MatchString(a.text)
	mark, marked := markOf(l.text, false)
	before, _ := markOf(first.text, false)
	next := marked && mark.form != "" && mark.form == before.form && follows(before.ids, mark.ids)
	marked = marked || strings.HasPrefix(l.text, "•")
	full := a.edge-a.end < l.first+0.2*l.size // the first word of this line had no room there
	if a.page != l.page || l.base < a.base {  // over the end of a page or a column
		return !marked && (hyphen || !endsSentence.MatchString(a.text) && (small || full && !p.isHeading(p.now)))
	}
	down := (l.base - a.base) / l.size
	switch {
	case down > 1.25*p.pitch || down <= 0, down > 1.8 && !small && endsSentence.MatchString(a.text): // in a letter each paragraph can be one line
		return false
	case hyphen:
		return true
	case marked && (!full || next || endsSentence.MatchString(a.text)):
		return false
	case l.strong && !l.bold && a.fades && endsSentence.MatchString(a.text): // a heading that stands in its paragraph
		return false
	case centered(a, l):
		return true
	case !full:
		return false
	case n == 1:
		// The first line of a paragraph can stand further in, or its number further out.
		return l.begin <= a.begin+0.8*l.size || isMarked(a.text)
	}
	return math.Abs(l.begin-a.begin) < 0.8*l.size
}

func isMarked(text string) bool {
	_, is := markOf(text, false)
	return is || strings.HasPrefix(text, "•") || strings.HasPrefix(text, "- ") || strings.HasPrefix(text, "– ")
}

func centered(a, b line) bool {
	return math.Abs((a.begin+a.end)-(b.begin+b.end)) < 0.4*b.size && math.Abs(a.begin-b.begin) > 0.8*b.size
}

func startsSmall(text string) bool {
	r, _ := utf8.DecodeRuneInString(text)
	return unicode.IsLower(r)
}

var cutHere = regexp.MustCompile(`\pL-$`)

// halfWord begins a line after "pre-" when the word is not cut there: "pre- and postpaid".
var halfWord = regexp.MustCompile(`^(?:and|or|to|und|oder|bis|sowie|bzw\.|ve|veya|et|ou|y|o|e|en|of|och|eller|og|i|lub)\s`)

// joined puts two lines together. A word that was cut at the end of the first one is whole again.
func joined(a, b string) string {
	switch cut := strings.TrimRight(a, "\u00ad\u2010"); {
	case a == "" || b == "":
		return a + b
	case cut != a:
		return cut + b
	case strings.HasSuffix(a, "-") && startsSmall(b) && len(a) > 1 && unicode.IsLetter(rune(a[len(a)-2])) && !halfWord.MatchString(b):
		return strings.TrimSuffix(a, "-") + "\u00ad" + b // whether the line belongs there is seen when all words are known
	}
	return a + " " + b
}

func (p *paper) isHeading(lines []line) bool {
	n := 0
	for _, l := range lines {
		n += utf8.RuneCountInString(l.text)
	}
	first, last := lines[0], lines[len(lines)-1]
	large := first.size >= 1.12*p.body
	if len(lines) > 4 || n > 250 || !strings.ContainsFunc(first.text, unicode.IsLetter) {
		return false
	}
	return large || !p.bold && first.bold && last.bold && n <= 160 && !strings.HasSuffix(last.text, ".") && !strings.HasSuffix(last.text, ";") && !strings.HasSuffix(last.text, ",")
}

func (p *paper) flush() {
	if len(p.now) == 0 {
		return
	}
	text := ""
	for _, l := range p.now {
		text = joined(text, l.text)
	}
	b := block{text: strings.TrimSpace(text)}
	if p.isHeading(p.now) {
		b.depth = -int(math.Round(p.now[0].size * 2)) // which depth that is, is known at the end
	}
	if strings.HasPrefix(b.text, "• ") {
		b.text = "- " + strings.TrimPrefix(b.text, "• ")
	}
	if b.text != "" {
		p.blocks = append(p.blocks, b)
	}
	p.now = nil
	if len(p.notes) > 0 {
		p.blocks, p.notes = append(p.blocks, p.notes...), nil
	}
}

// upright takes the words that run up or down beside the text from it.
func upright(words []pdf.Word) (text, aside []pdf.Word) {
	letters, most := map[int]int{}, 0
	for _, w := range words {
		letters[w.Turn] += utf8.RuneCountInString(w.Text)
		if n := letters[w.Turn]; n > letters[most] || n == letters[most] && w.Turn < most {
			most = w.Turn
		}
	}
	for _, w := range words {
		if w.Turn == most {
			text = append(text, w)
		} else {
			aside = append(aside, w)
		}
	}
	return text, aside
}

// layout reads the pages of a document as a person does.
func layout(pages []pdf.Page) (title string, blocks []block) {
	var all []row
	for _, page := range pages {
		text, aside := upright(page.Words)
		all = append(all, rows(inOrder(stretches(text)), page.Nr, page.Width, page.Height)...)
		for _, r := range rows(stretches(aside), page.Nr, page.Height, page.Width) {
			r.edge, r.aside = true, true
			all = append(all, r)
		}
	}
	all = withoutContents(withoutEdges(all))
	p := &paper{}
	lines := make([]line, len(all))
	for i, r := range all {
		lines[i] = asLine(r)
	}
	p.measure(lines)
	for end := len(all); end > 0; {
		if all[end-1].aside || all[end-1].note {
			end--
			all[end].note = true
			continue
		}
		page, from := all[end-1].page, end
		for from > 0 && all[from-1].page == page && lines[from-1].turn == 0 && lines[from-1].size < 0.93*p.body {
			from--
		}
		for ; end > from; end-- {
			all[end-1].note = all[end-1].note || from > 0 && all[from-1].page == page
		}
		for end > 0 && all[end-1].page == page {
			end--
		}
	}
	for i := 0; i < len(all); i++ {
		if all[i].note {
			i = p.foot(all, lines, i)
			continue
		}
		if text, next := tableAt(all, i); next > i {
			p.flush()
			p.blocks = append(p.blocks, block{text: text, table: true})
			i = next - 1
			continue
		}
		if !p.goesOn(lines[i]) {
			p.flush()
		}
		p.now = append(p.now, lines[i])
	}
	p.flush()
	return p.done()
}

// foot reads the notes under a page. They stand behind the paragraph with which the page ends, also when that one goes on
// on the next page. It gives the last row of them.
func (p *paper) foot(all []row, lines []line, i int) int {
	under := &paper{body: p.body, pitch: p.pitch}
	for ; i < len(all) && all[i].note; i++ {
		if !under.goesOn(lines[i]) {
			under.flush()
		}
		under.now = append(under.now, lines[i])
	}
	under.flush()
	for _, b := range under.blocks {
		b.depth, b.note = 0, true
		p.notes = append(p.notes, b)
	}
	if len(p.now) == 0 {
		p.blocks, p.notes = append(p.blocks, p.notes...), nil
	}
	return i - 1
}

// done gives each heading its depth by its size, and puts words together that were cut at the end of a line.
func (p *paper) done() (title string, blocks []block) {
	sizes := map[int]bool{}
	for _, b := range p.blocks {
		if b.depth < 0 {
			sizes[b.depth] = true
		}
	}
	var order []int
	for d := range sizes {
		order = append(order, d)
	}
	slices.Sort(order)
	whole := map[string]bool{}
	for _, b := range p.blocks {
		for _, w := range strings.FieldsFunc(strings.ToLower(b.text), func(r rune) bool { return !unicode.IsLetter(r) && r != '-' }) {
			whole[w] = true
		}
	}
	for i := range p.blocks {
		b := &p.blocks[i]
		b.text = cutWord.ReplaceAllStringFunc(b.text, func(w string) string {
			if with := strings.ReplaceAll(w, "\u00ad", "-"); whole[strings.ToLower(with)] {
				return with
			}
			return strings.ReplaceAll(w, "\u00ad", "")
		})
		if b.depth < 0 {
			b.depth = min(slices.Index(order, b.depth)+1, 6)
			if title == "" && b.depth == 1 {
				title = b.text
			}
		}
	}
	return title, p.blocks
}

var cutWord = regexp.MustCompile(`[\p{L}-]*\x{00ad}[\p{L}\x{00ad}-]*`)
