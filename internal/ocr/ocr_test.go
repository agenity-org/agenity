package ocr

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/agenity-org/agenity/internal/pdf"
)

// bars stand in for the models. They look at the picture: a letter is a black bar that stands on the line, small letters
// are lower than the others, and the paper of each line has its own grey, by which they know what is written there.
type bars struct {
	texts  []string // of each line, by the grey of its paper: 250, 240, ...
	letter map[rune]int
	likely []float32
	looks  []string // which model has looked at which line
	fails  bool
}

const (
	findIt   = 7
	readIt   = 8 // and 9 for Arabic
	barWide  = 8.0
	barApart = 20.0
)

func (b *bars) run(_ context.Context, model uint64, in layers) error {
	if b.fails {
		return fmt.Errorf("broken")
	}
	b.likely = nil
	at := func(x, y int) float32 { return in.pix[(in.height+y)*in.width+x] } // green
	if model == findIt {
		for y := range in.height {
			for x := range in.width { // white is 2.43, the brightest paper of a line 2.34
				v := float32(0)
				if at(x, y) < 2.38 {
					v = 0.9
				}
				b.likely = append(b.likely, v)
			}
		}
		return nil
	}
	var papers []float32
	for x := range in.width {
		if v := at(x, high/2); v > 0.3 && v < 0.976 { // no bar, not behind the end of the line, and not the white page around it
			papers = append(papers, v)
		}
	}
	slices.Sort(papers)
	paper := papers[len(papers)/2]
	nr := int(math.Round((250 - (float64(paper)*0.5+0.5)*255) / 10))
	arabicOne := model == readIt+1
	b.looks = append(b.looks, fmt.Sprintf("%v %d", arabicOne, nr))
	// The bars, from left to right, and whether they stand or hang.
	var middles, tops, feet []int
	for x, from := 0, -1; x < in.width; x++ {
		top, foot := high, -1
		for y := range high {
			if at(x, y) < paper-0.9 && at(x, y) != 0 { // 0 is what is behind the end of the line
				top, foot = min(top, y), y
			}
		}
		if foot >= 0 && from < 0 {
			from, tops, feet = x, append(tops, high), append(feet, 0)
		}
		if n := len(tops) - 1; foot >= 0 {
			tops[n], feet[n] = min(tops[n], top), max(feet[n], foot)
		}
		if foot < 0 && from >= 0 {
			middles, from = append(middles, (from+x)/2), -1
		}
	}
	uneven := func(all []int) int { return slices.Max(all) - slices.Min(all) }
	text := []rune(b.texts[nr])
	likely := float32(0.97)
	of := func(r rune) bool { return unicode.Is(unicode.Arabic, r) }
	isArabic := slices.ContainsFunc(text, of)
	both := isArabic && slices.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Latin, r) })
	switch {
	case both && arabicOne: // it knows all of them, and is a bit less sure
		likely = 0.92
	case isArabic != arabicOne && !both:
		likely = 0.4
	}
	if len(tops) > 0 && uneven(feet) > uneven(tops)+2 { // upside down: letters stand on their feet, and small ones are lower
		likely = 0.2
	}
	if strings.HasPrefix(b.texts[nr], "?") {
		likely = 0.3
	}
	b.likely = make([]float32, in.width/step*2)
	i := 0
	for _, r := range text {
		if i >= len(middles) {
			break
		}
		at := middles[i] / step
		if r == ' ' {
			at = (middles[i-1] + middles[i]) / 2 / step
		} else {
			i++
		}
		if both && !arabicOne && of(r) { // it says nothing of what it does not know
			continue
		}
		b.likely[2*at], b.likely[2*at+1] = float32(b.letter[r]), likely
		if r != ' ' && i < len(middles) && middles[i]/step > at+2 { // each is seen over two steps, with nothing before the next
			b.likely[2*at+2], b.likely[2*at+3] = float32(b.letter[r]), likely
		}
	}
	return nil
}

func (b *bars) best(context.Context) ([]float32, error) { return b.likely, nil }
func (b *bars) answer(_ context.Context, n int) ([]float32, error) {
	return b.likely[:n], nil
}

// written is a page of 1000 to 1400 points with these lines. Each stands on its line at 24 points a letter; Arabic is given as it
// stands on the paper, from left to right.
func written(texts ...string) (*image.RGBA, *Reader, *bars) {
	page := image.NewRGBA(image.Rect(0, 0, 1000, 1400))
	fill(page, page.Rect, 255)
	b := &bars{texts: texts, letter: map[rune]int{}}
	letters := []string{""}
	for i, text := range texts {
		base := 200 + 120*i
		n := len([]rune(strings.ReplaceAll(text, " ", ""))) + 2*strings.Count(text, " ")
		fill(page, image.Rect(100-4, base-16, 100+int(float64(n)*barApart)-8, base), uint8(250-10*i))
		x := 100.0
		for _, r := range text {
			if b.letter[r] == 0 {
				b.letter[r] = len(letters)
				letters = append(letters, string(r))
			}
			if r == ' ' {
				x += 2 * barApart
				continue
			}
			tall := 24 * capitalHigh
			switch {
			case strings.ContainsRune("acemnorsuvwxz", r):
				tall = 24 * smallHigh
			case unicode.Is(unicode.Arabic, r):
				tall = 24 * alifHigh
			}
			fill(page, image.Rect(int(x), base-int(math.Round(tall)), int(x+barWide), base), 0)
			x += barApart
		}
	}
	return page, &Reader{models: b, find: findIt, with: [2]script{{nr: readIt, letters: letters, stretch: 1}, {nr: readIt + 1, letters: letters, stretch: 1.4}}}, b
}

func fill(page *image.RGBA, in image.Rectangle, grey uint8) {
	for y := in.Min.Y; y < in.Max.Y; y++ {
		for x := in.Min.X; x < in.Max.X; x++ {
			page.SetRGBA(x, y, color.RGBA{grey, grey, grey, 255})
		}
	}
}

func says(p Page) string {
	var b strings.Builder
	for i, w := range p.Words {
		switch {
		case i > 0 && w.Base != p.Words[i-1].Base:
			b.WriteString(" / ")
		case w.Space:
			b.WriteString(" ")
		}
		b.WriteString(w.Text)
	}
	return b.String()
}

func TestReadsWhereWordsStand(t *testing.T) {
	page, r, _ := written("bread and cake", "before noon", "?????", "an oven")
	is, err := r.Read(t.Context(), page, 500, 700) // half as many points as the picture has
	if err != nil {
		t.Fatal(err)
	}
	if got := says(is); got != "bread and cake / before noon / an oven" || is.Dark != 1 || is.Width != 500 || is.Height != 700 {
		t.Fatalf("%q, %d dark, %g x %g", got, is.Dark, is.Width, is.Height)
	}
	for i, want := range map[int]pdf.Word{
		0: {Text: "bread", Left: 50, Right: 50 + 5*barApart/2, Base: 100, Size: 12},
		1: {Text: "and", Left: 50 + 7*barApart/2, Right: 50 + 10*barApart/2, Base: 100, Size: 12, Space: true},
		3: {Text: "before", Left: 50, Right: 50 + 6*barApart/2, Base: 160, Size: 12},
		5: {Text: "an", Left: 50, Right: 50 + 2*barApart/2, Base: 280, Size: 12},
	} {
		got := is.Words[i]
		if got.Text != want.Text || got.Space != want.Space || got.Turn != 0 || math.Abs(got.Left-want.Left) > 4 || math.Abs(got.Right-want.Right) > 9 || math.Abs(got.Base-want.Base) > 1 || math.Abs(got.Size-want.Size) > 1 {
			t.Errorf("%+v, and not %+v", got, want)
		}
	}
}

func TestEachLineIsReadByWhoKnowsIt(t *testing.T) {
	page, r, b := written("bread and cake", "زبخ", "رحبلا", "before noon", "an oven")
	is, err := r.Read(t.Context(), page, 1000, 1400)
	if err != nil {
		t.Fatal(err)
	}
	if got := says(is); got != "bread and cake / خبز / البحر / before noon / an oven" {
		t.Errorf("%q", got)
	}
	// The first look is whether the page stands upright. After that each line is read once, and twice where the script changes.
	if want := "false 0, false 0, false 1, true 1, true 2, true 3, false 3, false 4"; strings.Join(b.looks, ", ") != want {
		t.Errorf("%s", strings.Join(b.looks, ", "))
	}
}

// The model for Latin letters is sure of what it reads, also when it leaves out a word of the line.
func TestNoWordIsLeftOut(t *testing.T) {
	page, r, _ := written("bread and cake", "bread and رحبلا زبخ and cake", "an oven")
	is, err := r.Read(t.Context(), page, 1000, 1400)
	if err != nil {
		t.Fatal(err)
	}
	if got := says(is); got != "bread and cake / bread and خبز البحر and cake / an oven" {
		t.Errorf("%q", got)
	}
}

// The model for Arabic also knows Persian, and now and then takes its letters. The lines are given as they stand on the paper.
func TestAnArabicPageHasArabicLetters(t *testing.T) {
	for want, lines := range map[string][]string{
		"المدينة الكبيرة / يوم تأخير على كل": {"ةريبكلا ةنيدملا", "لک یلع ریخأت موی"},
		"کتاب پدر / یکی بود":                 {"ردپ باتک", "دوب یکی"},
	} {
		page, r, _ := written(lines...)
		if is, err := r.Read(t.Context(), page, 1000, 1400); err != nil || says(is) != want {
			t.Errorf("%q, %v, and not %q", says(is), err, want)
		}
	}
}

func TestAPageThatLiesTheWrongWay(t *testing.T) {
	texts := []string{"bread and cake before noon", "an oven", "the bread and the cake"}
	for name, turn := range map[string]int{"upside down": 3, "on its right side": 6, "on its left side": 8} {
		page, r, _ := written(texts...)
		is, err := r.Read(t.Context(), turned(page, turn), 1000, 1400)
		if err != nil {
			t.Fatal(err)
		}
		if got := says(is); got != strings.Join(texts, " / ") {
			t.Errorf("%s: %q", name, got)
			continue
		}
		if turn != 3 && (is.Width != 1400 || is.Height != 1000) {
			t.Errorf("%s: %g x %g", name, is.Width, is.Height)
		}
		if w := is.Words[0]; w.Turn != 0 || !(w.Base < is.Words[len(is.Words)-1].Base) || w.Left > is.Words[1].Left {
			t.Errorf("%s: %+v", name, is.Words)
		}
	}
}

// A photo is never quite straight: words of one line have one height all the same, and lines begin below each other.
func TestALineThatRunsDown(t *testing.T) {
	page, r, _ := written("bread and cake before noon", "an oven", "the bread and the cake")
	const angle = 2 * math.Pi / 180
	sin, cos := math.Sincos(angle)
	tilted := image.NewRGBA(page.Rect)
	fill(tilted, tilted.Rect, 255)
	for y := range 1400 {
		for x := range 1000 {
			u, v := float64(x)-500, float64(y)-700
			if at := image.Pt(int(u*cos+v*sin+500), int(v*cos-u*sin+700)); at.In(page.Rect) {
				tilted.SetRGBA(x, y, page.RGBAAt(at.X, at.Y))
			}
		}
	}
	is, err := r.Read(t.Context(), tilted, 1000, 1400)
	if err != nil {
		t.Fatal(err)
	}
	if got := says(is); got != "bread and cake before noon / an oven / the bread and the cake" {
		t.Fatalf("%q", got)
	}
	for _, w := range is.Words {
		if i := math.Round((w.Base - 200) / 120); math.Abs(w.Base-200-120*i) > 3 {
			t.Errorf("%s stands at %g", w.Text, w.Base)
		}
	}
	if a, b := is.Words[0].Left, is.Words[5].Left; math.Abs(a-b) > 5 || math.Abs(a-100) > 8 {
		t.Errorf("lines begin at %g and %g", a, b)
	}
}

// A word that the model does not know may not be lost only because it is sure of all others.
func TestAWordThatAModelLeavesOut(t *testing.T) {
	for name, is := range map[string]struct {
		ink     string // x is ink, o ink under a letter, - paper, for each half of the height of a line
		covered float64
		left    bool
	}{
		"all is read":     {"o-ooo-oo-o", 1, false},
		"one at the end":  {"o-ooo-xxxx", 0.5, true},
		"one before":      {"xxxx-oooo-", 0.5, true},
		"one between":     {"oo-xxxx-oo", 0.5, true},
		"a speck":         {"oooo---x--", 0.8, false},
		"nothing is read": {"xxxx", 0, true},
		"nothing there":   {"-----", 0, false},
	} {
		const half = high / 2
		l := &line{}
		for i, r := range is.ink {
			if r == 'o' {
				l.letters = append(l.letters, pdf.Letter{Is: 'a', Left: float64(i * half), Right: float64((i + 1) * half)})
			}
		}
		l.cover(func(x int) float64 {
			if is.ink[x/half] != '-' {
				return 1
			}
			return 0
		}, len(is.ink)*half, 1)
		if math.Abs(l.covered-is.covered) > 0.35 || l.left != is.left || is.covered == 1 && l.covered != 1 || is.covered < 1 && l.covered > 0.95 {
			t.Errorf("%s: %.2f covered, left out %v", name, l.covered, l.left)
		}
	}
}

// A line of 48 rows has letters of a dozen: a size that is only known by whole rows differs by a twelfth from line to line, and
// then a heading that is a seventh larger than the text is not known from it.
func TestSizesOfLetters(t *testing.T) {
	// Letters as in a typeface whose small ones are higher than usual. Their upper half has ink only at its two sides, as u has.
	measured := func(text string, size float64) float64 {
		const apart, foot = 30, 31
		wide := apart * len(text)
		picture := layers{wide, high, slices.Repeat([]float32{1}, 3*high*wide)}
		l := line{box: box{long: float64(wide), high: high}}
		for i, r := range text {
			tall := size * capitalHigh
			if strings.ContainsRune("acemnorsuvwxz", r) {
				tall = size * smallHigh * 1.1
			}
			for y := range foot {
				ink := min(max(tall-float64(foot-1-y), 0), 1) // the row at its upper end has a part of it
				for x := range 20 {
					if y > foot-6 || x < 3 || x > 16 {
						picture.pix[(high+y)*wide+apart*i+5+x] -= float32(2 * ink)
					}
				}
			}
			l.letters = append(l.letters, pdf.Letter{Is: r, Left: float64(apart*i + 5), Right: float64(apart*i + 25)})
		}
		l.measure(picture, wide)
		if !l.exact {
			t.Errorf("%s of %g was not measured", text, size)
		}
		return l.size / size
	}
	var small, both []float64
	for size := 24.0; size < 28; size += 0.125 {
		small, both = append(small, measured("nun", size)), append(both, measured("NuNu", size))
	}
	if a, z := slices.Min(small), slices.Max(small); z/a > 1.03 || a < 1.08 || z > 1.15 {
		t.Errorf("the same letters are %.3f to %.3f of their size", a, z)
	}
	// Half of the letters say a tenth more than the others, and none of the two has the only word.
	if a, z := slices.Min(both), slices.Max(both); a < 1.03 || z > 1.09 {
		t.Errorf("beside capitals they are %.3f to %.3f of their size", a, z)
	}
}

func TestHeadingsStayLarger(t *testing.T) {
	l := func(size float64, exact bool, y float64) line {
		long := 300.0
		if size == 20 {
			long = 900
		}
		return line{letters: []pdf.Letter{{Is: 'a', Right: size / 2}}, size: size, exact: exact, box: box{middle: point{500, y}, long: long, high: 30}}
	}
	var out Page
	out.straight([]line{l(20, true, 100), l(21.5, true, 200), l(25, true, 300), l(33, false, 400), l(20, true, 500), l(50, false, 600), l(26, false, 700)}, image.Rect(0, 0, 1000, 1000), 1000, 1000)
	var sizes []float64
	for _, w := range out.Words {
		sizes = append(sizes, w.Size)
	}
	// 21.5 is no other size, 33 was not measured, but 50 is so much that it has to be another one.
	if want := []float64{20, 20, 25, 20, 20, 50, 20}; !slices.Equal(sizes, want) {
		t.Errorf("%v", sizes)
	}
	out = Page{}
	out.straight(nil, image.Rect(0, 0, 10, 10), 10, 10)
	if out.Words != nil {
		t.Errorf("%+v", out)
	}
}

// The model often sees no space behind the number of a clause, and then the clause has no address.
func TestNumbersOfClauses(t *testing.T) {
	for text, want := range map[string]string{
		"1.1“Goods\" means": "1.1|“Goods\"| means", "12.3.4.The shop": "12.3.4.|The| shop", "1.1 The": "1.1| The", "3.5kg of": "3.5kg| of", "1.A": "1.A", "2.1": "2.1", "the 1.1A": "the| 1.1A",
	} {
		var words []pdf.Word
		for i, w := range strings.Fields(text) {
			words = append(words, pdf.Word{Text: w, Left: float64(100 * i), Right: float64(100*i + 90), Space: i > 0})
		}
		all := numbered(words)
		got := ""
		for i, w := range all {
			if i > 0 {
				got += "|"
				if all[i-1].Right > w.Left {
					t.Errorf("%s: %+v", text, all)
				}
			}
			if w.Space && w.Left >= 100 {
				got += " "
			}
			got += w.Text
			if i > 0 && !w.Space {
				t.Errorf("%s: no space before %s", text, w.Text)
			}
		}
		if got != want {
			t.Errorf("%s: %s", text, got)
		}
	}
	page, r, _ := written("1.1Bread and cake", "an oven")
	if is, err := r.Read(t.Context(), page, 1000, 1400); err != nil || says(is) != "1.1 Bread and cake / an oven" {
		t.Errorf("%q, %v", says(is), err)
	}
	if numbered(nil) != nil {
		t.Error("nothing became something")
	}
}

func TestReadingEnds(t *testing.T) {
	page, r, b := written("bread")
	b.fails = true
	if _, err := r.Read(t.Context(), page, 1000, 1400); err == nil {
		t.Error("a broken engine has read a page")
	}
	page, r, _ = written("bread")
	ctx, stop := context.WithCancel(t.Context())
	stop()
	if _, err := r.Read(ctx, page, 1000, 1400); err == nil {
		t.Error("a page was read after the end")
	}
	page, r, _ = written()
	if is, err := r.Read(t.Context(), page, 1000, 1400); err != nil || len(is.Words) != 0 || is.Dark != 0 {
		t.Errorf("a white page: %+v, %v", is, err)
	}
}

func TestLinesInTheMap(t *testing.T) {
	const w, h = 200, 100
	likely := make([]float32, w*h)
	put := func(v float32, from, to image.Point) {
		for y := from.Y; y < to.Y; y++ {
			for x := from.X; x < to.X; x++ {
				likely[y*w+x] = v
			}
		}
	}
	put(0.9, image.Pt(20, 10), image.Pt(120, 20))  // a line
	put(0.3, image.Pt(20, 40), image.Pt(120, 50))  // too little of it is likely
	put(0.9, image.Pt(5, 5), image.Pt(7, 7))       // a speck
	put(0.9, image.Pt(180, 20), image.Pt(188, 90)) // one that runs down
	got := lines(likely, w, h)
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	put(0.9, image.Pt(150, 10), image.Pt(155, 20)) // a 1 beside the line
	if more := lines(likely, w, h); len(more) != 3 || !slices.ContainsFunc(more, func(b box) bool { return math.Abs(b.middle.x-152.5) < 1 && math.Abs(b.angle) < 0.01 && b.high > b.long }) {
		t.Errorf("a lone digit: %+v", more)
	}
	slices.SortFunc(got, func(a, b box) int { return int(a.middle.x - b.middle.x) })
	a, b := got[0], got[1]
	if math.Abs(a.middle.x-70) > 1 || math.Abs(a.middle.y-15) > 1 || math.Abs(a.angle) > 0.01 || a.long < 105 || a.long > 125 || a.high < 15 || a.high > 26 {
		t.Errorf("%+v", a)
	}
	if math.Abs(b.middle.x-184) > 1 || math.Abs(b.angle-math.Pi/2) > 0.01 || b.long < 75 || b.high > 24 {
		t.Errorf("%+v", b)
	}
}

// The true models on true pages. It takes the files, so it runs where a release is made, and nowhere else.
func TestTheModelsRead(t *testing.T) {
	dir := os.Getenv("AGENITY_SCAN_FILES")
	if dir == "" {
		t.Skip("AGENITY_SCAN_FILES names no folder")
	}
	all, closing, err := Open(t.Context(), dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer closing()
	for name, most := range map[string]float64{"supply": 0.01, "exam-haus": 0.01, "exam-uyelik": 0.03, "lease-ar": 0.05} {
		content, err := os.ReadFile(filepath.Join("..", "memory", "testdata", "pdf", name+".pdf"))
		if err != nil {
			t.Fatal(err)
		}
		words := map[string]int{}
		if _, _, err := pdf.Read(t.Context(), content, func(p pdf.Page) {
			for _, w := range p.Words {
				if p.Nr == 1 {
					words[w.Text]++
				}
			}
		}); err != nil {
			t.Fatal(err)
		}
		picture, width, height, err := pdf.Draw(t.Context(), content, 1)
		if err != nil {
			t.Fatal(err)
		}
		is, err := all[0].Read(t.Context(), picture, width, height)
		if err != nil {
			t.Fatal(err)
		}
		// Letters that are too many or too few, whatever their order.
		count := map[rune]int{}
		of := 0
		for w, n := range words {
			for _, r := range w {
				count[r] += n
				of += n
			}
		}
		for _, w := range is.Words {
			for _, r := range w.Text {
				count[r]--
			}
		}
		wrong := 0
		for _, n := range count {
			wrong += max(n, -n)
		}
		if part := float64(wrong) / 2 / float64(of); part > most || of < 100 {
			t.Errorf("%s: %.2f %% of %d letters are wrong: %q", name, 100*part, of, says(is))
		}
	}
}
