package pdf

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/bidi"
	"golang.org/x/text/unicode/norm"
)

const (
	Unknown = '\ufffd' // the file draws a letter and does not say which one
	tiny    = 1.5      // points: smaller is not there for a person
)

// Box is a place on a page.
type Box struct{ Left, Top, Right, Bottom float64 }

// Letter is one of the file, with its place on the page.
type Letter struct {
	Nr          int
	Is          rune
	Made        bool       // a space or a new line that the tool has put there
	Box         Box        // of what is drawn, on the page
	At          [2]float64 // where it begins there: letters that are drawn in one form begin at one point
	Left, Right float64
	Base        float64 // these three upright
	Turn        int
	Size        float64
	Bold        bool
	Seen, Laid  bool
}

// Blank says whether there is nothing to see of it.
func (l Letter) Blank() bool { return l.Made || unicode.IsSpace(l.Is) || l.Is == 0 }

// Stand notes where a letter stands on its line, as if that were level.
func (l *Letter) Stand(x, y float64, wide Box, direction float64) {
	l.At = [2]float64{x, y}
	l.Turn = (int(math.Round(direction*180/math.Pi)) + 360) % 360
	if l.Turn == 0 {
		l.Left, l.Right, l.Base = wide.Left, wide.Right, y
		return
	}
	sin, cos := math.Sincos(float64(l.Turn) * math.Pi / 180)
	l.Base = y*cos - x*sin
	l.Left, l.Right = math.Inf(1), math.Inf(-1)
	for _, p := range [4][2]float64{{wide.Left, wide.Top}, {wide.Right, wide.Top}, {wide.Left, wide.Bottom}, {wide.Right, wide.Bottom}} {
		along := p[0]*cos + p[1]*sin
		l.Left, l.Right = min(l.Left, along), max(l.Right, along)
	}
	if l.Turn%90 != 0 { // the box of a letter that stands aslant is larger than the letter
		l.Left = x*cos + y*sin
		l.Right = l.Left + min(l.Right-l.Left, l.Size*0.6)
	}
}

// Words puts letters together that stand together. hidden counts the places with words that nobody sees.
func Words(all []Letter) (out []Word, hidden int) {
	wasHidden, backwards := false, joinedBackwards(all)
	for _, line := range lines(all) {
		var now []Letter
		space := false
		flush := func() {
			if len(now) == 0 {
				return
			}
			w, seen := wordOf(now, space)
			switch {
			case seen && w.Text != "":
				out, wasHidden = append(out, w), false
			case !seen && !wasHidden:
				hidden++
				wasHidden = true
			}
			now, space = nil, false
		}
		fromRight := slices.ContainsFunc(line, func(l Letter) bool { return directionOf(l.Is) < 0 })
		if fromRight {
			line = asRead(line, backwards)
		}
		made := false // the tool supposes a space, also where a heading only has its letters wide apart
		for _, l := range line {
			if l.Blank() && !l.Made {
				flush()
				space = true
			}
			if made = made || l.Blank(); l.Blank() {
				continue
			}
			if n := len(now); n > 0 && !fromRight {
				far := max(l.Left-now[n-1].Right, now[n-1].Left-l.Right) / min(l.Size, now[n-1].Size)
				overhangs := now[n-1].Is == 'f' // in italics, so the space behind it looks smaller
				if far > 0.3 || made && (far > 0.15 || overhangs && far > 0) {
					flush()
					space = true
				}
			}
			now, made = append(now, l), false
		}
		flush()
	}
	return out, hidden
}

// lines cuts the letters of a page into lines. A line from right to left is often drawn in pieces, cut at a mark in the
// middle of a word, its end first or after other lines.
func lines(all []Letter) (out [][]Letter) {
	type end struct {
		first       Letter
		Left, Right float64
		fromRight   bool
	}
	ends := func(line []Letter) end {
		e := end{Left: math.Inf(1), Right: math.Inf(-1)}
		for _, l := range line {
			if l.Blank() || unicode.Is(unicode.Mn, l.Is) {
				continue
			}
			if math.IsInf(e.Left, 1) {
				e.first = l
			}
			e.Left, e.Right, e.fromRight = min(e.Left, l.Left), max(e.Right, l.Right), e.fromRight || directionOf(l.Is) < 0
		}
		return e
	}
	var known []end // of the lines in out
	for len(all) > 0 {
		var line []Letter
		line, all = level(all)
		b := ends(line)
		at := len(known) - 1
		for ; at >= 0; at-- {
			a := known[at]
			if (a.fromRight || b.fromRight) && a.first.Size > 0 && b.first.Size > 0 && a.first.Turn == b.first.Turn &&
				math.Abs(a.first.Base-b.first.Base) <= 0.15*min(a.first.Size, b.first.Size) && max(b.Left-a.Right, a.Left-b.Right) < 0.6*a.first.Size {
				break
			}
		}
		if at < 0 {
			out, known = append(out, line), append(known, b)
			continue
		}
		out[at] = append(out[at], line...)
		known[at] = ends(out[at])
	}
	return out
}

// level takes the letters from the beginning that follow each other on one line. A mark over or under a letter is often
// drawn on its own, a bit higher or lower.
func level(all []Letter) (line, rest []Letter) {
	last, left, right := -1, math.Inf(1), math.Inf(-1)
	onLine := func(l Letter, most float64) bool {
		return l.Turn == all[last].Turn && math.Abs(l.Base-all[last].Base) <= most*max(l.Size, all[last].Size)
	}
	var others []Letter // marks of the lines around it
	for i, l := range all {
		mark := unicode.Is(unicode.Mn, l.Is)
		switch {
		case last < 0 && (l.Blank() || mark), l.Blank() && l.Is != '\n' && l.Is != '\r':
		case l.Is == '\n' || l.Is == '\r': // the tool says that a line ends here
			next := slices.IndexFunc(all[i:], func(l Letter) bool { return !l.Blank() && !unicode.Is(unicode.Mn, l.Is) })
			if next >= 0 && onLine(all[i+next], 0.15) && max(all[i+next].Left-right, left-all[i+next].Right) < 0.6*all[last].Size {
				continue
			}
			return line, append(others, all[i+1:]...)
		case mark && !onLine(l, 0.7):
			others = append(others, l)
			continue
		case mark:
		case last >= 0 && !onLine(l, 0.15):
			return line, append(others, all[i:]...)
		default:
			last, left, right = i, min(left, l.Left), max(right, l.Right)
		}
		line = append(line, l)
	}
	if len(line) == 0 {
		return others, nil
	}
	return line, others
}

func wordOf(letters []Letter, space bool) (w Word, isSeen bool) {
	first := letters[0]
	w = Word{Text: spell(letters), Left: first.Left, Right: first.Right, Base: first.Base, Size: first.Size, Turn: first.Turn, Space: space}
	seen, laid, bold := 0, 0, 0
	for _, l := range letters {
		w.Left, w.Right = min(w.Left, l.Left), max(w.Right, l.Right)
		if l.Bold {
			bold++
		}
		if l.Seen && l.Size >= tiny {
			seen++
		} else if l.Laid {
			laid++
		}
	}
	w.Bold, w.Laid = 2*bold > len(letters), laid > seen
	return w, 2*(seen+laid) > len(letters)
}

// RightToLeft says whether a text is read from right to left: by its first letter that has a direction.
func RightToLeft(text string) bool {
	for _, r := range text {
		if d := directionOf(r); d != 0 {
			return d < 0
		}
	}
	return false
}

func directionOf(r rune) int {
	p, _ := bidi.LookupRune(r)
	switch p.Class() {
	case bidi.L:
		return 1
	case bidi.R, bidi.AL:
		return -1
	}
	return 0
}

func spell(letters []Letter) string {
	var b strings.Builder
	for _, l := range letters {
		switch r := l.Is; {
		case r >= 0xE000 && r <= 0xF8FF: // a sign of its own font, most often the point of a list
			if len(letters) == 1 {
				b.WriteRune('•')
			} else {
				b.WriteRune(Unknown)
			}
		case r >= 0xFB00 && r <= 0xFDFF, r >= 0xFE70 && r <= 0xFEFC: // two letters in one form, or a form of one
			b.WriteString(norm.NFKC.String(string(r)))
		case unicode.IsControl(r):
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// joinedBackwards says whether letters that are drawn in one form come in the wrong order. Lam and alef tell: no form
// has the alef first.
func joinedBackwards(all []Letter) bool {
	wrong, right := 0, 0
	for i := 1; i < len(all); i++ {
		a, b := all[i-1], all[i]
		switch {
		case a.Blank() || b.Blank() || a.Box != b.Box:
		case b.Is == 'ل' && strings.ContainsRune(alefs, a.Is):
			wrong++
		case a.Is == 'ل' && strings.ContainsRune(alefs, b.Is):
			right++
		}
	}
	return wrong >= right
}

const alefs = "اأإآٱ"

// group are letters that are drawn in one form.
type group struct {
	letters []Letter
	middle  float64
	word    int // which one it is in the file
}

// box is one letter as wide as all of them.
func (g group) box() Letter {
	l := g.letters[0]
	for _, o := range g.letters[1:] {
		if !unicode.Is(unicode.Mn, o.Is) {
			l.Left, l.Right = min(l.Left, o.Left), max(l.Right, o.Right)
		}
	}
	return l
}

// asRead puts the letters of a line with a part that is read from right to left in the order in which they are read. Files
// have them in the one order or the other, and some have both in one line, so here their places count.
func asRead(line []Letter, backwards bool) []Letter {
	var all []group
	var marks []Letter
	word := 0
	for _, l := range line {
		switch n := len(all); {
		case l.Blank(): // that it is there counts, and not where: its place is often a wrong one
			word++
		case unicode.Is(unicode.Mn, l.Is):
			marks = append(marks, l)
		case n > 0 && l.At == all[n-1].letters[0].At: // two letters in one form, such as lam and alef
			g := &all[n-1]
			if first := g.letters[0]; directionOf(l.Is) < 0 && (l.Box == first.Box && backwards || l.Left > first.Left) {
				g.letters = slices.Insert(g.letters, 0, l)
			} else {
				g.letters = append(g.letters, l)
			}
			g.middle = 0
			for _, l := range g.letters {
				g.middle += (l.Left + l.Right) / 2 / float64(len(g.letters))
			}
			if len(g.letters) == 2 && g.letters[1].Is == 'ل' && strings.ContainsRune(alefs, g.letters[0].Is) { // whatever the others do
				slices.Reverse(g.letters)
			}
		default:
			all = append(all, group{[]Letter{l}, (l.Left + l.Right) / 2, word})
		}
	}
	for _, m := range marks { // each stands over or under its letter
		at, best, near := (m.Left+m.Right)/2, -1, math.Inf(1)
		for i, g := range all {
			if away := max(g.box().Left-at, at-g.box().Right, 0) + math.Abs(g.middle-at)/100; directionOf(g.letters[0].Is) < 0 && away < near {
				best, near = i, away
			}
		}
		if best >= 0 {
			g := &all[best]
			if n := len(g.letters); n > 1 && strings.ContainsRune(alefs, g.letters[n-1].Is) && m.Is != '\u064b' { // the alef has none
				g.letters = slices.Insert(g.letters, n-1, m)
			} else {
				g.letters = append(g.letters, m)
			}
		}
	}
	slices.SortStableFunc(all, func(a, b group) int { return cmp.Compare(b.middle, a.middle) })
	for i := len(all) - 1; i > 0; i-- {
		a, b := all[i-1].box(), all[i].box()
		counts := word > 0 && brackets[a.Is] == 0 && brackets[b.Is] == 0 // the space beside a bracket is on the wrong side
		if wide := (a.Left - b.Right) / min(a.Size, b.Size); wide > 0.6 || wide > 0.25 && !counts || wide > 0.12 && counts && all[i-1].word != all[i].word {
			all = slices.Insert(all, i, group{letters: []Letter{{Is: ' '}}})
		}
	}
	if first := func(i int) int { return directionOf(all[i].letters[0].Is) }; runsFromLeft(all) {
		slices.Reverse(all)
		for i := 0; i < len(all); i++ {
			if first(i) >= 0 {
				continue
			}
			end := i
			for j := i; j < len(all) && first(j) <= 0; j++ {
				if first(j) < 0 {
					end = j + 1
				}
			}
			slices.Reverse(all[i:end])
			latinInside(all[i:end])
			i = end - 1
		}
	} else {
		latinInside(all)
	}
	// A bracket that opens is drawn like one that closes here. Some files say the one and some the other, so it counts
	// on which side of it the word stands.
	first, open := func(i int) rune { return all[i].letters[0].Is }, 0
	for i := range all {
		other := brackets[first(i)]
		if other == 0 {
			continue
		}
		before := i == 0 || first(i-1) == ' '
		after := i+1 == len(all) || unicode.IsSpace(first(i+1)) || strings.ContainsRune(".,;:،؛؟!", first(i+1))
		opens := before
		if before == after {
			opens = open == 0
		}
		if opens {
			open++
		} else {
			open = max(open-1, 0)
		}
		if opens != strings.ContainsRune("([{«", first(i)) {
			all[i].letters[0].Is = other
		}
	}
	out := make([]Letter, 0, len(line))
	for _, g := range all {
		out = append(out, g.letters...)
	}
	return out
}

// runsFromLeft says whether a line runs from left to right although something in it does not: it begins and ends in Latin
// letters and has no fewer of them, or there is only a word or two of the others.
func runsFromLeft(all []group) bool {
	var ends []int
	latin, others := 0, 0
	for _, g := range all {
		switch d := directionOf(g.letters[0].Is); {
		case d > 0:
			latin++
			ends = append(ends, d)
		case d < 0:
			others++
			ends = append(ends, d)
		}
	}
	return latin > 6*others || latin >= others && ends[0] > 0 && ends[len(ends)-1] > 0
}

// latinInside puts numbers and Latin letters, and what stands between them, in their order again: they are read from left
// to right also in a text that is not.
func latinInside(all []group) {
	first := func(i int) rune { return all[i].letters[0].Is }
	western := func(i int) bool { return directionOf(first(i)) > 0 || unicode.IsDigit(first(i)) }
	next := func(i int) rune { // the letter or digit that comes from here on, 0 when it is none of them
		for ; i < len(all) && directionOf(first(i)) >= 0; i++ {
			if western(i) {
				return first(i)
			}
		}
		return 0
	}
	partner := func(i int) int { // of a bracket around such letters, 0 when it has none
		if brackets[first(i)] == 0 {
			return 0
		}
		for k := i + 1; k < len(all) && directionOf(first(k)) >= 0; k++ {
			if first(k) == first(i) || first(k) == brackets[first(i)] {
				if slices.ContainsFunc(all[i:k], func(g group) bool { return directionOf(g.letters[0].Is) > 0 || unicode.IsDigit(g.letters[0].Is) }) {
					return k
				}
				return 0
			}
		}
		return 0
	}
	latin := func(r rune) bool { return directionOf(r) > 0 }
	for i := 0; i < len(all); i++ {
		if !western(i) && (partner(i) == 0 || !latin(next(partner(i)+1))) { // "Article (18)" begins with its bracket here
			continue
		}
		end, last := i, rune(0)
		for j := i; j < len(all) && directionOf(first(j)) >= 0; j++ {
			if k := partner(j); k > 0 {
				if j > i && !latin(last) && !latin(next(k+1)) { // the number 18 before "(Article 18)" stands for itself
					break
				}
				j, end, last = k, k+1, next(j)
			} else if western(j) {
				end, last = j+1, first(j)
			}
		}
		slices.Reverse(all[i:end])
		i = end - 1
	}
}

var brackets = map[rune]rune{'(': ')', ')': '(', '[': ']', ']': '[', '{': '}', '}': '{', '«': '»', '»': '«'}

// Parts of the size of the letters.
const (
	between = 0.3 // a space is at least as wide
	farOff  = 1.0 // no letter is as wide, so there is a space, also when nobody said so
)

// Line puts the letters of a line together that were read from its picture. Of each it takes what it is and where along the line it
// stands, a space too. They come as they stand on the paper, from left to right. The words come in the order in which they are read.
func Line(letters []Letter, base, size float64) []Word {
	all := make([]Letter, 0, len(letters))
	for i, l := range letters {
		one := Letter{Nr: i, Is: l.Is, Left: l.Left, Right: l.Right, Base: base, Size: size, Seen: true}
		if unicode.Is(unicode.Mn, l.Is) { // it stands over the letter that comes after it on the paper
			for _, next := range letters[i+1:] {
				if !unicode.Is(unicode.Mn, next.Is) {
					one.Left, one.Right = next.Left, next.Right
					break
				}
			}
		}
		all = append(all, one)
	}
	// Letters of a word touch each other here, so that the places of the model make no spaces. Its spaces are the truth.
	last := -1
	var spaces []int // that have to be put in, before these letters
	for i := range all {
		if l := &all[i]; unicode.IsSpace(l.Is) || unicode.Is(unicode.Mn, l.Is) {
			continue
		}
		if last >= 0 {
			a, b := &all[last], &all[i]
			middle, half := (a.Right+b.Left)/2, 0.0
			for _, l := range all[last+1 : i] {
				if unicode.IsSpace(l.Is) {
					half = max(b.Left-a.Right, between*size) / 2
				}
			}
			if half == 0 && b.Left-a.Right > farOff*size {
				half = (b.Left - a.Right) / 2
				spaces = append(spaces, i)
			}
			a.Right, b.Left = max(middle-half, a.Left), middle+half
			b.Right = max(b.Right, b.Left)
		}
		last = i
	}
	for i := range all {
		l := &all[i]
		l.At, l.Box = [2]float64{l.Left, base}, Box{l.Left, base - size, l.Right, base}
	}
	for _, i := range slices.Backward(spaces) {
		all = slices.Insert(all, i, Letter{Is: ' ', Base: base, Size: size})
	}
	out, _ := Words(all)
	return out
}
