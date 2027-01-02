// Package paddleocr reads what stands on a picture of a page with the models of PaddleOCR.
//
// Three of them do it, and they run in a program without any right (docs/adr/0044, 8). One finds the lines, two say for
// each step along a line which letter is there: one knows Latin letters, one Arabic ones. What they say is a reading and no
// copy: letters can be wrong.
package paddleocr

import (
	"cmp"
	"context"
	_ "embed"
	"image"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/ocr"
	"github.com/agenity-org/agenity/internal/pdf"
	"github.com/agenity-org/agenity/internal/pinned"
)

//go:embed connector.yaml
var file []byte

func init() { ocr.Built.Register(file, tool{}) }

type tool struct{}

func (tool) Files() []pinned.File { return Files }

// Takes: a reader has 250 MB while it reads, and a page beside it.
func (tool) Takes() int64 { return 300 << 20 }

func (tool) Open(ctx context.Context, dir string, many int) ([]ocr.Reader, func(), error) {
	// They get no context that ends: a line is read to its end, see open.
	all, closing, err := open(context.WithoutCancel(ctx), dir, many)
	out := make([]ocr.Reader, len(all))
	for i, r := range all {
		out[i] = r
	}
	return out, closing, err
}

// reader reads one page at a time.
type reader struct {
	models
	find uint64
	with [2]script
	last int // which of them could read the last line
}

// models answer: an engine.
type models interface {
	run(ctx context.Context, model uint64, in layers) error
	best(ctx context.Context) ([]float32, error)          // of a model that reads: a letter and how likely it is, for each step
	answer(ctx context.Context, n int) ([]float32, error) // of any model: its first n numbers
}

// script is a model that reads, for some scripts.
type script struct {
	nr      uint64
	letters []string // by the number that the model gives; 0 is none
	stretch float64  // how much longer than it is a line is shown to it
}

const (
	latin  = 0
	arabic = 1

	longest = 960  // side of the picture in which lines are looked for
	step    = 8    // points along a line for each answer
	high    = 48   // points that a line has for the model
	leastOf = 320  // points along a line, as the model was taught
	mostOf  = 3200 // points along a line: a longer one is pressed together

	sure   = 0.9 // the Latin model has 0.6 at most on a line in Arabic
	enough = 0.5 // less than that is no reading: an ornament, a signature, handwriting

	// Letters of a usual line in parts of the height of its box: how large they are, and how far below its middle they stand.
	ofLetters = 1.05
	toBase    = 0.27
	// How high small letters and capitals are, in parts of their size.
	smallHigh, capitalHigh = 0.5, 0.71
	alifHigh               = 0.75
	letterHalf             = 10 // points that a letter takes to each side of its middle, about
)

// line is one of them, as it was read.
type line struct {
	letters    []pdf.Letter // from its begin
	likely     float64
	size, base float64 // of the letters, and how far below the middle of the box they stand
	exact      bool    // the size was measured, and not guessed by the box
	covered    float64 // how much of the ink has letters
	left       bool    // out was a word at least: there is ink, and the model says nothing about it
	box
}

func (r *reader) Read(ctx context.Context, page *image.RGBA, width, height float64) (ocr.Page, error) {
	small, scale := smaller(page, longest)
	if err := r.run(ctx, r.find, small); err != nil {
		return ocr.Page{}, err
	}
	likely, err := r.answer(ctx, small.width*small.height)
	if err != nil {
		return ocr.Page{}, err
	}
	boxes := lines(likely, small.width, small.height)
	for i := range boxes {
		b := &boxes[i]
		b.middle.x, b.middle.y, b.long, b.high = b.middle.x*scale.x, b.middle.y*scale.y, b.long*scale.x, b.high*scale.y
	}
	if err := r.upright(ctx, page, boxes); err != nil {
		return ocr.Page{}, err
	}
	var out ocr.Page
	var all []line
	for _, b := range boxes {
		if ctx.Err() != nil {
			return ocr.Page{}, ctx.Err()
		}
		l, err := r.line(ctx, page, b)
		switch {
		case err != nil:
			return ocr.Page{}, err
		case len(l.letters) == 0:
		case l.likely < enough:
			out.Dark++
		default:
			all = append(all, l)
		}
	}
	ownLetters(all)
	straight(&out, all, page.Rect, width, height)
	return out, nil
}

// ownLetters gives a page in Arabic its own letters where the model wrote the Persian ones. In print they are the same, and
// a word with the wrong ones is never found.
func ownLetters(all []line) {
	arabic, persian := 0, 0
	for _, l := range all {
		for _, o := range l.letters {
			if strings.ContainsRune("يىةك", o.Is) {
				arabic++
			} else if strings.ContainsRune("یکپچژگ", o.Is) {
				persian++
			}
		}
	}
	if arabic <= persian {
		return
	}
	for _, l := range all {
		for i := range l.letters {
			switch o := &l.letters[i]; {
			case o.Is == 'ک':
				o.Is = 'ك'
			case o.Is == 'ی' && (i == 0 || !unicode.IsLetter(l.letters[i-1].Is)): // the end of a word, where it has no dots
				o.Is = 'ى'
			case o.Is == 'ی':
				o.Is = 'ي'
			}
		}
	}
}

// upright turns the lines of a page that lies upside down. Its longest lines tell.
func (r *reader) upright(ctx context.Context, page *image.RGBA, boxes []box) error {
	const many = 3
	some := slices.Clone(boxes)
	slices.SortStableFunc(some, func(a, b box) int { return cmp.Compare(b.long, a.long) })
	is, other := 0.0, 0.0
	for i, b := range some[:min(len(some), many)] {
		l, err := r.line(ctx, page, b)
		if err != nil || i == 0 && l.likely >= sure { // the longest one is no 1961, which one can read either way
			return err
		}
		b.angle += math.Pi
		o, err := r.line(ctx, page, b)
		if err != nil {
			return err
		}
		is, other = is+l.likely, other+o.likely
	}
	if other > is {
		for i := range boxes {
			boxes[i].angle += math.Pi
		}
	}
	return nil
}

// line reads one line, with the model that could read the one before, and with the other one when that does not know it.
func (r *reader) line(ctx context.Context, page *image.RGBA, b box) (line, error) {
	l, err := r.look(ctx, page, b, r.last)
	if err != nil {
		return l, err
	}
	if r.last == latin && l.likely >= sure && !l.left || r.last == arabic && slices.ContainsFunc(l.letters, func(l pdf.Letter) bool { return unicode.Is(unicode.Arabic, l.Is) && unicode.IsLetter(l.Is) }) {
		return l, nil
	}
	o, err := r.look(ctx, page, b, 1-r.last)
	if err != nil {
		return l, err
	}
	// The one for Arabic knows the plain Latin letters too, and none with a dot or a stroke.
	if a, b := o.likely*o.covered, l.likely*l.covered; a > b || a == b && r.last == arabic {
		l, r.last = o, 1-r.last
	}
	return l, nil
}

func (r *reader) look(ctx context.Context, page *image.RGBA, b box, which int) (line, error) {
	with := r.with[which]
	l := line{box: b}
	wide := min(max(int(math.Round(high*b.long/b.high*with.stretch)), 2*step), mostOf)
	picture := cut(page, b, wide)
	if err := r.run(ctx, with.nr, picture); err != nil {
		return l, err
	}
	best, err := r.best(ctx)
	if err != nil {
		return l, err
	}
	was, sum, count := 0, 0.0, 0
	for i := 0; i < len(best); i += 2 {
		is := int(best[i])
		again := is == was
		if was = is; is == 0 || again || is >= len(with.letters) {
			continue
		}
		sum += float64(best[i+1])
		count++
		from, to := float64(i/2*step)*b.long/float64(wide), float64((i/2+1)*step)*b.long/float64(wide)
		for _, letter := range with.letters[is] {
			l.letters = append(l.letters, pdf.Letter{Is: letter, Left: from, Right: to})
		}
	}
	if count > 0 {
		l.likely = sum / float64(count)
	}
	l.measure(picture, wide)
	return l, nil
}

// measure finds how large the letters are and where they stand: each letter that is known to end at the foot of the line
// says it, by its ink, and the middle of all counts. Small letters are higher beside capitals in one typeface than in
// another, so each of the two has its own middle. Where there are too few of them, the box has to do.
func (l *line) measure(picture layers, wide int) {
	l.size, l.base = ofLetters*l.high, toBase*l.high
	at := func(x, y int) float64 { return float64(picture.pix[(high+y)*picture.width+x]) } // green, of the three
	all := make([]float64, 0, wide)
	for x := range wide {
		all = append(all, max(at(x, 1), at(x, high-2)))
	}
	slices.Sort(all)
	paper := all[len(all)/2]
	per := float64(wide) / l.long
	l.cover(func(x int) (off float64) {
		for y := high / 4; y < high*3/4; y++ { // no line that is drawn under it
			off = max(off, math.Abs(at(x, y)-paper))
		}
		return off
	}, wide, per)
	var small, large, feet []float64 // sizes, and where they end
	for i, o := range l.letters {
		sizes, part := &large, capitalHigh
		switch {
		case strings.ContainsRune("acemnorsuvwxz", o.Is):
			sizes, part = &small, smallHigh
		case strings.ContainsRune("bdhkl", o.Is), o.Is >= '0' && o.Is <= '9', o.Is >= 'A' && o.Is <= 'Z' && o.Is != 'J' && o.Is != 'Q':
		case strings.ContainsRune("اأإآ", o.Is), o.Is == 'ل' && i+1 < len(l.letters) && unicode.Is(unicode.Arabic, l.letters[i+1].Is): // at the end of a word it goes below
			part = alifHigh
		default:
			continue
		}
		middle := int((o.Left + o.Right) / 2 * per)
		var row [high]float64
		most := 0.0
		for y := range high {
			for x := max(middle-letterHalf, 0); x <= min(middle+letterHalf, wide-1); x++ {
				row[y] = max(row[y], math.Abs(at(x, y)-paper))
			}
			most = max(most, row[y])
		}
		// Its ink hangs together. What is above or below it with a gap belongs to another line. A letter has less than thirty
		// rows, so where its ink ends is looked for between them.
		faint := 0.4 * most
		edge := func(step int) float64 {
			y := high / 2
			for y+step >= 0 && y+step < high && row[y+step] > faint {
				y += step
			}
			far := math.Abs(float64(y - high/2))
			if next := y + step; next >= 0 && next < high && row[y] > faint {
				return far + (row[y]-faint)/(row[y]-row[next])
			}
			return far + 0.5
		}
		above, below := edge(-1), edge(1)
		*sizes, feet = append(*sizes, (above+below)/part), append(feet, high/2+0.5+below)
	}
	if len(feet) == 0 {
		return
	}
	scale, size := l.high/high, 0.0
	for _, sizes := range [][]float64{small, large} {
		if len(sizes) > 0 {
			slices.Sort(sizes)
			size += sizes[len(sizes)/2] * scale * float64(len(sizes)) / float64(len(feet))
		}
	}
	slices.Sort(feet)
	if size > 0.4*l.size && size < 1.5*l.size {
		l.size, l.base, l.exact = size, (feet[len(feet)/2]-high/2)*scale, len(feet) > 1
	}
}

// cover looks for ink without letters. ink says how far a column of the picture is from the paper.
func (l *line) cover(ink func(x int) float64, wide int, per float64) {
	all, most := make([]float64, wide), 0.0
	for x := range all {
		all[x] = ink(x)
		most = max(most, all[x])
	}
	with, without, from := 0, 0, 0
	upTo := func(to, next int) {
		n := 0
		for x := from; x < min(to, wide); x++ {
			if all[x] > 0.4*most {
				n++
			}
		}
		l.left = l.left || n > high
		without += n
		for x := max(to, from, 0); x < min(next, wide); x++ {
			if all[x] > 0.4*most {
				with++
			}
		}
		from = max(from, next)
	}
	for _, o := range l.letters { // the place of a letter is known by a step or two
		if o.Is != ' ' { // a model puts spaces also where it cannot read
			upTo(int(o.Left*per)-2*step, int(o.Right*per)+2*step)
		}
	}
	upTo(wide, wide)
	l.covered = float64(with) / float64(max(with+without, 1))
}

// straight gives the words of the lines as they stand on a page that lies straight. A photo is never quite straight, and
// whoever looks for paragraphs asks where lines begin.
func straight(out *ocr.Page, all []line, page image.Rectangle, width, height float64) {
	if len(all) == 0 {
		return
	}
	middle := func(all []line, of func(line) float64) float64 { // half of all letters lie in lines that have less
		all = slices.Clone(all)
		slices.SortFunc(all, func(a, b line) int { return cmp.Compare(of(a), of(b)) })
		long, sum := 0.0, 0.0
		for _, l := range all {
			long += l.long
		}
		for _, l := range all {
			if sum += l.long; 2*sum >= long {
				return of(l)
			}
		}
		return 0
	}
	first := all[0].angle
	angle := middle(all, func(l line) float64 { return first + math.Remainder(l.angle-first, 2*math.Pi) })
	usual := middle(all, func(l line) float64 { return l.size })
	sin, cos := math.Sincos(angle)
	scale, w, h := width/float64(page.Dx()), float64(page.Dx()), float64(page.Dy())
	out.Width, out.Height = width, height
	if math.Abs(sin) > math.Sqrt2/2 { // it lies on its side
		out.Width, out.Height = height, width
	}
	var lines [][]pdf.Word // from top to bottom, and one beside the other from the left
	for _, l := range all {
		size := l.size
		if size > 0.86*usual && size < 1.14*usual || !l.exact && size > 0.5*usual && size < 2*usual { // no measure is so exact
			size = usual
		}
		x, y := l.middle.x-w/2, l.middle.y-h/2
		x, y = x*cos+y*sin+out.Width/scale/2, y*cos-x*sin+out.Height/scale/2
		turn := 0
		if off := math.Remainder(l.angle-angle, 2*math.Pi); math.Abs(off) > math.Pi/4 { // it runs up or down beside the text
			turn = (int(math.Round(off/(math.Pi/2)))*90 + 360) % 360
			sin, cos := math.Sincos(float64(turn) * math.Pi / 180)
			x, y = x*cos+y*sin, y*cos-x*sin
		}
		left, base := x-l.long/2, y+l.base
		words := numbered(pdf.Line(l.letters, base, size))
		for i := range words {
			o := &words[i]
			o.Left, o.Right, o.Base, o.Size, o.Turn = (left+o.Left)*scale, (left+o.Right)*scale, base*scale, size*scale, turn
		}
		if len(words) > 0 {
			lines = append(lines, words)
		}
	}
	slices.SortStableFunc(lines, func(a, b []pdf.Word) int {
		return cmp.Or(cmp.Compare(a[0].Turn, b[0].Turn), cmp.Compare(a[0].Base, b[0].Base), cmp.Compare(a[0].Left, b[0].Left))
	})
	out.Words = slices.Concat(lines...)
}

// number begins a clause, and what comes after it can never belong to it.
var number = regexp.MustCompile(`^\d{1,3}(?:\.\d{1,3})+\.?([\p{Lu}“„«"])`)

// numbered puts a space behind the number of a clause where the model saw none.
func numbered(words []pdf.Word) []pdf.Word {
	if len(words) == 0 {
		return words
	}
	first := words[0]
	at := number.FindStringSubmatchIndex(first.Text)
	if at == nil {
		return words
	}
	nr, rest := first, first
	nr.Text, rest.Text, rest.Space = first.Text[:at[2]], first.Text[at[2]:], true
	nr.Right = first.Left + (first.Right-first.Left)*float64(utf8.RuneCountInString(nr.Text))/float64(utf8.RuneCountInString(first.Text))
	rest.Left = nr.Right
	return append([]pdf.Word{nr, rest}, words[1:]...)
}

// smaller is the page as the model takes it that finds lines, and how much larger the page is.
func smaller(page *image.RGBA, longest int) (layers, point) {
	w, h := page.Rect.Dx(), page.Rect.Dy()
	by := min(1, float64(longest)/float64(max(w, h)))
	round := func(n int) int { return max(int(math.Round(float64(n)*by/32))*32, 32) }
	out := layers{width: round(w), height: round(h)}
	scale := point{float64(w) / float64(out.width), float64(h) / float64(out.height)}
	mean, by3 := [3]float32{0.485, 0.456, 0.406}, [3]float32{0.229, 0.224, 0.225}
	out.pix = make([]float32, 3*out.width*out.height)
	take(page, out, func(x, y float64) point { return point{x * scale.x, y * scale.y} }, scale.x, func(layer int, v float32) float32 {
		return (v/255 - mean[layer]) / by3[layer]
	})
	return out, scale
}

// cut is one line of the page, straight, as the model takes it that reads.
func cut(page *image.RGBA, b box, wide int) layers {
	out := layers{width: max((wide+step-1)/step*step, leastOf), height: high}
	out.pix = make([]float32, 3*out.width*out.height)
	sin, cos := math.Sincos(b.angle)
	scale := b.high / high
	line := layers{width: wide, height: high, pix: make([]float32, 3*wide*high)}
	take(page, line, func(x, y float64) point {
		u, v := x*b.long/float64(wide)-b.long/2, y*scale-b.high/2
		return point{b.middle.x + u*cos - v*sin, b.middle.y + u*sin + v*cos}
	}, scale, func(_ int, v float32) float32 { return (v/255 - 0.5) / 0.5 })
	for layer := range 3 {
		for y := range high {
			copy(out.pix[(layer*high+y)*out.width:], line.pix[(layer*high+y)*wide:(layer*high+y+1)*wide])
		}
	}
	return out
}

// take fills a picture from the page. at says where a point of it lies there, and scale how many points of the page are one
// of it: when it is more than one, their mean counts, else thin strokes fall out.
func take(page *image.RGBA, out layers, at func(x, y float64) point, scale float64, as func(layer int, v float32) float32) {
	many := max(int(math.Ceil(scale)), 1)
	w, h := page.Rect.Dx(), page.Rect.Dy()
	for y := range out.height {
		for x := range out.width {
			var sum [3]float32
			for i := range many * many {
				p := at(float64(x)+(float64(i%many)+0.5)/float64(many), float64(y)+(float64(i/many)+0.5)/float64(many))
				px, py := p.x-0.5, p.y-0.5
				x0, y0 := int(math.Floor(px)), int(math.Floor(py))
				fx, fy := float32(px-float64(x0)), float32(py-float64(y0))
				for _, c := range [4]struct {
					x, y int
					part float32
				}{{x0, y0, (1 - fx) * (1 - fy)}, {x0 + 1, y0, fx * (1 - fy)}, {x0, y0 + 1, (1 - fx) * fy}, {x0 + 1, y0 + 1, fx * fy}} {
					pix := page.Pix[min(max(c.y, 0), h-1)*page.Stride+4*min(max(c.x, 0), w-1):]
					sum[0] += c.part * float32(pix[2]) // the models were taught with blue first
					sum[1] += c.part * float32(pix[1])
					sum[2] += c.part * float32(pix[0])
				}
			}
			for layer := range 3 {
				out.pix[(layer*out.height+y)*out.width+x] = as(layer, sum[layer]/float32(many*many))
			}
		}
	}
}
