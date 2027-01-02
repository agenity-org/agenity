package pdf

import (
	"slices"
	"strings"
	"testing"
)

const wide = 6.0 // each letter, on ten points of height

// put draws a letter that begins at left.
func put(r rune, left, base float64) Letter {
	return Letter{Is: r, Box: Box{left, base - 8, left + wide, base}, At: [2]float64{left, base}, Left: left, Right: left + wide, Base: base, Size: 10, Seen: true}
}

func (p Page) says() string {
	var b strings.Builder
	for _, w := range p.Words {
		if w.Space {
			b.WriteByte(' ')
		}
		b.WriteString(w.Text)
	}
	return strings.TrimSpace(b.String())
}

// fromLeft draws a text from here on.
func fromLeft(left, base float64, text string) (all []Letter) {
	for _, r := range text {
		all = append(all, put(r, left, base))
		left += wide
	}
	return all
}

// fromRight draws one that ends here and is read from right to left. Its letters come in the order in which they are read.
func fromRight(right, base float64, text string) (all []Letter) {
	for _, r := range text {
		right -= wide
		all = append(all, put(r, right, base))
	}
	return all
}

// oneForm draws letters as one, each in its part of it.
func oneForm(right, base float64, text string) []Letter {
	all := fromRight(right, base, text)
	for i := range all {
		all[i].At = all[len(all)-1].At
	}
	return all
}

// inOne does the same and says of each only where all of them are.
func inOne(right, base float64, text string) []Letter {
	all := oneForm(right, base, text)
	for i := range all {
		all[i].Box, all[i].Left, all[i].Right = Box{right - wide, base - 8, right, base}, right-wide, right
	}
	return all
}

func reversed(all []Letter) []Letter {
	all = slices.Clone(all)
	slices.Reverse(all)
	return all
}

func said(all []Letter) string {
	out, _ := Words(all)
	return Page{Words: out}.says()
}

// A file has the letters of such a line in the order of reading, in the order of the paper, or partly in the one and
// partly in the other. It is read the same way each time.
func TestLinesFromRightToLeft(t *testing.T) {
	end := Letter{Is: '\n', Made: true}
	mark := func(over Letter, r rune) Letter {
		m := over
		m.Is, m.Left, m.Right, m.Base = r, over.Left+2, over.Right-2, over.Base-1.5
		m.At, m.Box = [2]float64{m.Left, m.Base}, Box{m.Left, m.Base - 2, m.Right, m.Base}
		return m
	}
	bread := fromRight(300, 100, "خبز")
	high := mark(bread[2], '\u064f')
	high.Base -= 3
	for name, is := range map[string]struct {
		letters []Letter
		want    string
	}{
		"as it is read":                            {fromRight(300, 100, "خبز طازج"), "خبز طازج"},
		"as it lies on the paper":                  {reversed(fromRight(300, 100, "خبز طازج")), "خبز طازج"},
		"a number":                                 {reversed(fromRight(300, 100, "المادة 21 من")), "المادة 12 من"},
		"english in it":                            {slices.Concat(fromRight(300, 100, "عقد "), fromLeft(240, 100, "L-2027"), fromRight(234, 100, " هنا")), "عقد L-2027 هنا"},
		"brackets":                                 {fromRight(300, 100, "المخبز (المؤجر) هنا"), "المخبز (المؤجر) هنا"},
		"a number, and english in brackets":        {slices.Concat(fromRight(300, 100, "المادة "), fromLeft(168, 100, "(Article 18) 18")), "المادة 18 (Article 18)"},
		"english with brackets in it":              {slices.Concat(fromRight(300, 100, "عقد "), fromLeft(168, 100, "Annex (A) list")), "عقد Annex (A) list"},
		"english with brackets at its end":         {slices.Concat(fromRight(300, 100, "عقد "), fromLeft(168, 100, "Article (18)")), "عقد Article (18)"},
		"english with brackets at its begin":       {slices.Concat(fromRight(300, 100, "عقد "), fromLeft(168, 100, "(A) Annex")), "عقد (A) Annex"},
		"a number with brackets":                   {slices.Concat(fromRight(300, 100, "عقد "), fromLeft(252, 100, "(18)"), fromRight(252, 100, " هنا")), "عقد (18) هنا"},
		"a bracket without another one":            {slices.Concat(fromRight(300, 100, "عقد "), fromLeft(168, 100, "a) first")), "عقد a) first"},
		"arabic in english":                        {slices.Concat(fromLeft(100, 100, "The Employer ("), fromRight(244, 100, "صاحب العمل"), fromLeft(244, 100, ") pays")), "The Employer (صاحب العمل) pays"},
		"arabic with a number in english":          {slices.Concat(fromLeft(100, 100, "Under "), fromRight(208, 100, "المادة "), fromLeft(154, 100, "18"), fromRight(154, 100, " من"), fromLeft(208, 100, " he pays")), "Under المادة 18 من he pays"},
		"one arabic word at the end":               {slices.Concat(fromLeft(100, 100, "What the bakery calls a loaf is "), fromRight(310, 100, "خبز")), "What the bakery calls a loaf is خبز"},
		"english at both ends of an arabic line":   {slices.Concat(fromLeft(258, 100, "Word"), fromRight(258, 100, " ملف من المخبز يفتح مع "), fromLeft(96, 100, "PDF")), "Word ملف من المخبز يفتح مع PDF"},
		"brackets as drawn":                        {fromRight(300, 100, "المخبز )المؤجر( هنا"), "المخبز (المؤجر) هنا"},
		"lam and alef in one form, the alef first": {slices.Concat(fromRight(300, 100, "س"), inOne(294, 100, "ال"), fromRight(288, 100, "م")), "سلام"},
		"and all others with them":                 {slices.Concat(inOne(300, 100, "ال"), fromRight(294, 100, " "), inOne(288, 100, "ام")), "لا ما"},
		"lam and alef in their order":              {slices.Concat(fromRight(300, 100, "س"), inOne(294, 100, "لا"), fromRight(288, 100, "م")), "سلام"},
		"one of three the other way round":         {slices.Concat(inOne(300, 100, "لا"), fromRight(294, 100, " "), inOne(288, 100, "لا"), fromRight(282, 100, " "), inOne(276, 100, "ال")), "لا لا لا"},
		"letters of one form by their places":      {slices.Concat(inOne(330, 100, "لا"), fromRight(324, 100, " "), reversed(oneForm(318, 100, "ما"))), "لا ما"},
		"a mark that comes too early":              {append([]Letter{mark(bread[1], '\u064f')}, bread...), "خب\u064fز"},
		"a mark that comes too late":               {append(slices.Clone(bread), mark(bread[0], '\u064f')), "خ\u064fبز"},
		"a high mark before the next line":         {slices.Concat(bread, []Letter{high, end}, fromRight(300, 114, "ملح")), "خبز\u064f ملح"},
		"a mark of the next line at the end":       {slices.Concat(bread, []Letter{mark(fromRight(300, 114, "ملح")[1], '\u0650'), end}, fromRight(300, 114, "ملح")), "خبز مل\u0650ح"},
		"a mark between two lines":                 {slices.Concat(fromRight(300, 100, "خبز"), []Letter{end, mark(fromRight(300, 114, "ملح")[1], '\u0650')}, fromRight(300, 114, "ملح")), "خبز مل\u0650ح"},
		"its end first":                            {slices.Concat(fromRight(282, 100, "طازج"), []Letter{end}, fromRight(300, 100, "خبز")), "خبزطازج"},
		"its end after another line":               {slices.Concat(fromRight(300, 100, "خبز"), []Letter{end}, fromRight(300, 114, "ملح"), []Letter{end}, fromRight(282, 100, "طازج")), "خبزطازج ملح"},
		"a column beside it":                       {slices.Concat(fromRight(300, 100, "خبز"), []Letter{end}, fromRight(300, 114, "ملح"), []Letter{end}, fromRight(200, 100, "طازج")), "خبز ملح طازج"},
	} {
		var got []string
		out, _ := Words(is.letters)
		for _, w := range out {
			got = append(got, w.Text)
		}
		if strings.Join(got, "") != strings.ReplaceAll(is.want, " ", "") || !strings.Contains(name, "line") && !strings.Contains(name, "column") && said(is.letters) != is.want {
			t.Errorf("%s: %q and not %q", name, said(is.letters), is.want)
		}
	}
}

// A tool may suppose a space where letters stand a bit apart. A heading has that between all its letters.
func TestSpacesThatNobodyWrote(t *testing.T) {
	supposed := Letter{Is: ' ', Made: true}
	two := func(a, b string, gap float64, between ...Letter) []Letter {
		left := fromLeft(100, 100, a)
		return slices.Concat(left, between, fromLeft(left[len(left)-1].Right+gap*10, 100, b))
	}
	for name, is := range map[string]struct {
		letters []Letter
		want    string
	}{
		"letters apart in a heading": {two("dat", "a", 0.1, supposed), "data"},
		"a small space":              {two("dat", "a", 0.2, supposed), "dat a"},
		"behind a leaning f":         {two("of", "the", 0.02, supposed), "of the"},
		"a wide gap":                 {two("of", "the", 0.35), "of the"},
		"no gap":                     {two("of", "ten", 0.1), "often"},
		"a space that is written":    {two("in", "to", 0.01, put(' ', 112, 100)), "in to"},
	} {
		if got := said(is.letters); got != is.want {
			t.Errorf("%s: %q and not %q", name, got, is.want)
		}
	}
}

func TestLettersThatStandForOthers(t *testing.T) {
	if got := said([]Letter{put('\ue0b7', 100, 100), put(' ', 106, 100), put('\ufb01', 112, 100), put('t', 118, 100)}); got != "• fit" {
		t.Errorf("%q", got)
	}
	if got := said([]Letter{put('a', 100, 100), put('\ue0b7', 106, 100)}); got != "a\ufffd" {
		t.Errorf("%q", got)
	}
}
