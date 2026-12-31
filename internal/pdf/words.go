package pdf

import (
	"cmp"
	"image"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/bidi"
	"golang.org/x/text/unicode/norm"
)

const (
	unknown = '\ufffd' // the file draws a letter and does not say which one
	tiny    = 1.5      // points: smaller is not there for a person
)

type image4 struct{ left, top, right, bottom float64 }

// letter is one of the file, with its place on the page.
type letter struct {
	nr          int
	is          rune
	made        bool       // a space or a new line that PDFium has put there
	box         image4     // of what is drawn, on the page
	at          [2]float64 // where it begins there: letters that are drawn in one form begin at one point
	left, right float64
	base        float64 // these three upright
	turn        int
	size        float64
	bold        bool
	seen, laid  bool
}

func (l letter) blank() bool { return l.made || unicode.IsSpace(l.is) || l.is == 0 }

// stand notes where a letter stands on its line, as if that were level.
func (l *letter) stand(x, y float64, wide image4, direction float64) {
	l.at = [2]float64{x, y}
	l.turn = (int(math.Round(direction*180/math.Pi)) + 360) % 360
	if l.turn == 0 {
		l.left, l.right, l.base = wide.left, wide.right, y
		return
	}
	sin, cos := math.Sincos(float64(l.turn) * math.Pi / 180)
	l.base = y*cos - x*sin
	l.left, l.right = math.Inf(1), math.Inf(-1)
	for _, p := range [4][2]float64{{wide.left, wide.top}, {wide.right, wide.top}, {wide.left, wide.bottom}, {wide.right, wide.bottom}} {
		along := p[0]*cos + p[1]*sin
		l.left, l.right = min(l.left, along), max(l.right, along)
	}
	if l.turn%90 != 0 { // the box of a letter that stands aslant is larger than the letter
		l.left = x*cos + y*sin
		l.right = l.left + min(l.right-l.left, l.size*0.6)
	}
}

var boldNames = regexp.MustCompile(`(?i)bold|black|heavy|[-, ](demi|bd)|-medi(ital)?$|^([a-z]{6}\+)?(cm|sf|ec|lm)[a-z]*bx`)

func isBold(name string, flags int) bool { return flags&(1<<18) != 0 || boldNames.MatchString(name) }

// words puts letters together that stand together. hidden counts the places with words that nobody sees.
func words(all []letter) (out []Word, hidden int) {
	wasHidden, backwards := false, joinedBackwards(all)
	for _, line := range lines(all) {
		var now []letter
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
		fromRight := slices.ContainsFunc(line, func(l letter) bool { return directionOf(l.is) < 0 })
		if fromRight {
			line = asRead(line, backwards)
		}
		made := false // PDFium supposes a space, also where a heading only has its letters wide apart
		for _, l := range line {
			if l.blank() && !l.made {
				flush()
				space = true
			}
			if made = made || l.blank(); l.blank() {
				continue
			}
			if n := len(now); n > 0 && !fromRight {
				far := max(l.left-now[n-1].right, now[n-1].left-l.right) / min(l.size, now[n-1].size)
				overhangs := now[n-1].is == 'f' // in italics, so the space behind it looks smaller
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
func lines(all []letter) (out [][]letter) {
	type end struct {
		first       letter
		left, right float64
		fromRight   bool
	}
	ends := func(line []letter) end {
		e := end{left: math.Inf(1), right: math.Inf(-1)}
		for _, l := range line {
			if l.blank() || unicode.Is(unicode.Mn, l.is) {
				continue
			}
			if math.IsInf(e.left, 1) {
				e.first = l
			}
			e.left, e.right, e.fromRight = min(e.left, l.left), max(e.right, l.right), e.fromRight || directionOf(l.is) < 0
		}
		return e
	}
	var known []end // of the lines in out
	for len(all) > 0 {
		var line []letter
		line, all = level(all)
		b := ends(line)
		at := len(known) - 1
		for ; at >= 0; at-- {
			a := known[at]
			if (a.fromRight || b.fromRight) && a.first.size > 0 && b.first.size > 0 && a.first.turn == b.first.turn &&
				math.Abs(a.first.base-b.first.base) <= 0.15*min(a.first.size, b.first.size) && max(b.left-a.right, a.left-b.right) < 0.6*a.first.size {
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
func level(all []letter) (line, rest []letter) {
	last, left, right := -1, math.Inf(1), math.Inf(-1)
	onLine := func(l letter, most float64) bool {
		return l.turn == all[last].turn && math.Abs(l.base-all[last].base) <= most*max(l.size, all[last].size)
	}
	var others []letter // marks of the lines around it
	for i, l := range all {
		mark := unicode.Is(unicode.Mn, l.is)
		switch {
		case last < 0 && (l.blank() || mark), l.blank() && l.is != '\n' && l.is != '\r':
		case l.is == '\n' || l.is == '\r': // PDFium says that a line ends here
			next := slices.IndexFunc(all[i:], func(l letter) bool { return !l.blank() && !unicode.Is(unicode.Mn, l.is) })
			if next >= 0 && onLine(all[i+next], 0.15) && max(all[i+next].left-right, left-all[i+next].right) < 0.6*all[last].size {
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
			last, left, right = i, min(left, l.left), max(right, l.right)
		}
		line = append(line, l)
	}
	if len(line) == 0 {
		return others, nil
	}
	return line, others
}

func wordOf(letters []letter, space bool) (w Word, isSeen bool) {
	first := letters[0]
	w = Word{Text: spell(letters), Left: first.left, Right: first.right, Base: first.base, Size: first.size, Turn: first.turn, Space: space}
	seen, laid, bold := 0, 0, 0
	for _, l := range letters {
		w.Left, w.Right = min(w.Left, l.left), max(w.Right, l.right)
		if l.bold {
			bold++
		}
		if l.seen && l.size >= tiny {
			seen++
		} else if l.laid {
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

func spell(letters []letter) string {
	var b strings.Builder
	for _, l := range letters {
		switch r := l.is; {
		case r >= 0xE000 && r <= 0xF8FF: // a sign of its own font, most often the point of a list
			if len(letters) == 1 {
				b.WriteRune('•')
			} else {
				b.WriteRune(unknown)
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
func joinedBackwards(all []letter) bool {
	wrong, right := 0, 0
	for i := 1; i < len(all); i++ {
		a, b := all[i-1], all[i]
		switch {
		case a.blank() || b.blank() || a.box != b.box:
		case b.is == 'ل' && strings.ContainsRune(alefs, a.is):
			wrong++
		case a.is == 'ل' && strings.ContainsRune(alefs, b.is):
			right++
		}
	}
	return wrong >= right
}

const alefs = "اأإآٱ"

// group are letters that are drawn in one form.
type group struct {
	letters []letter
	at      float64 // its middle
	word    int     // which one it is in the file
}

// box is one letter as wide as all of them.
func (g group) box() letter {
	l := g.letters[0]
	for _, o := range g.letters[1:] {
		if !unicode.Is(unicode.Mn, o.is) {
			l.left, l.right = min(l.left, o.left), max(l.right, o.right)
		}
	}
	return l
}

// asRead puts the letters of a line with a part that is read from right to left in the order in which they are read. Files
// have them in the one order or the other, and some have both in one line, so here their places count.
func asRead(line []letter, backwards bool) []letter {
	var all []group
	var marks []letter
	word := 0
	for _, l := range line {
		switch n := len(all); {
		case l.blank(): // that it is there counts, and not where: its place is often a wrong one
			word++
		case unicode.Is(unicode.Mn, l.is):
			marks = append(marks, l)
		case n > 0 && l.at == all[n-1].letters[0].at: // two letters in one form, such as lam and alef
			g := &all[n-1]
			if first := g.letters[0]; directionOf(l.is) < 0 && (l.box == first.box && backwards || l.left > first.left) {
				g.letters = slices.Insert(g.letters, 0, l)
			} else {
				g.letters = append(g.letters, l)
			}
			g.at = 0
			for _, l := range g.letters {
				g.at += (l.left + l.right) / 2 / float64(len(g.letters))
			}
			if len(g.letters) == 2 && g.letters[1].is == 'ل' && strings.ContainsRune(alefs, g.letters[0].is) { // whatever the others do
				slices.Reverse(g.letters)
			}
		default:
			all = append(all, group{[]letter{l}, (l.left + l.right) / 2, word})
		}
	}
	for _, m := range marks { // each stands over or under its letter
		at, best, near := (m.left+m.right)/2, -1, math.Inf(1)
		for i, g := range all {
			if away := max(g.box().left-at, at-g.box().right, 0) + math.Abs(g.at-at)/100; directionOf(g.letters[0].is) < 0 && away < near {
				best, near = i, away
			}
		}
		if best >= 0 {
			g := &all[best]
			if n := len(g.letters); n > 1 && strings.ContainsRune(alefs, g.letters[n-1].is) && m.is != '\u064b' { // the alef has none
				g.letters = slices.Insert(g.letters, n-1, m)
			} else {
				g.letters = append(g.letters, m)
			}
		}
	}
	slices.SortStableFunc(all, func(a, b group) int { return cmp.Compare(b.at, a.at) })
	for i := len(all) - 1; i > 0; i-- {
		a, b := all[i-1].box(), all[i].box()
		counts := word > 0 && brackets[a.is] == 0 && brackets[b.is] == 0 // the space beside a bracket is on the wrong side
		if wide := (a.left - b.right) / min(a.size, b.size); wide > 0.6 || wide > 0.25 && !counts || wide > 0.12 && counts && all[i-1].word != all[i].word {
			all = slices.Insert(all, i, group{letters: []letter{{is: ' '}}})
		}
	}
	if first := func(i int) int { return directionOf(all[i].letters[0].is) }; runsFromLeft(all) {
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
	first, open := func(i int) rune { return all[i].letters[0].is }, 0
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
			all[i].letters[0].is = other
		}
	}
	out := make([]letter, 0, len(line))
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
		switch d := directionOf(g.letters[0].is); {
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
	first := func(i int) rune { return all[i].letters[0].is }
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
				if slices.ContainsFunc(all[i:k], func(g group) bool { return directionOf(g.letters[0].is) > 0 || unicode.IsDigit(g.letters[0].is) }) {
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

// picture is a page as it is drawn, with so many pixels for a point.
type picture struct {
	*image.RGBA
	scale float64
}

// part are the pixels under a letter.
func (p picture) part(l letter) image.Rectangle {
	b := l.box
	r := image.Rect(int(math.Floor(b.left*p.scale)), int(math.Floor(b.top*p.scale)), int(math.Ceil(b.right*p.scale)), int(math.Ceil(b.bottom*p.scale)))
	return r.Intersect(p.Rect)
}

const visible = 24 // of 255: a person notices this difference between two colours

func apart(a, b []uint8) bool {
	for i := range 3 {
		if d := int(a[i]) - int(b[i]); d >= visible || d <= -visible {
			return true
		}
	}
	return false
}

// changed says whether the page looks another way with a letter than without it.
func changed(with, without picture, l letter) bool {
	r := with.part(l)
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if i := with.PixOffset(x, y); apart(with.Pix[i:i+3], without.Pix[i:i+3]) {
				n++
			}
		}
	}
	return n > 0 && n*25 >= r.Dx()*r.Dy()
}

// busy says whether something is drawn where a letter stands.
func (p picture) busy(l letter) bool {
	r := p.part(l)
	if r.Empty() {
		return false
	}
	first := p.PixOffset(r.Min.X, r.Min.Y)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if i := p.PixOffset(x, y); apart(p.Pix[i:i+3], p.Pix[first:first+3]) {
				return true
			}
		}
	}
	return false
}

// drawn is the part of a picture that has another colour than its paper.
func (p picture) drawn() float64 {
	const step = 2
	count := map[[3]uint8]int{}
	var paper [3]uint8
	all := 0
	for y := p.Rect.Min.Y; y < p.Rect.Max.Y; y += step {
		for x := p.Rect.Min.X; x < p.Rect.Max.X; x += step {
			i := p.PixOffset(x, y)
			c := [3]uint8{p.Pix[i] >> 4, p.Pix[i+1] >> 4, p.Pix[i+2] >> 4}
			count[c]++
			all++
			if count[c] > count[paper] {
				paper = c
			}
		}
	}
	return 1 - float64(count[paper])/float64(max(all, 1))
}
