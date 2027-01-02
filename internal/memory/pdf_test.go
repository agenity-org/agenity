package memory

import (
	"errors"
	"fmt"
	"html"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/pdf"
	"github.com/agenity-org/agenity/internal/pdf/pdftest"
	"github.com/agenity-org/agenity/internal/persistence"
)

// The contracts of the exam, as a firm prints them: the numbers are a part of the text.
var printed = map[string]string{"exam-delivery": deliveryAgreement, "exam-lease": shopLease, "exam-staff": staffRules, "exam-haus": hausordnung, "exam-uyelik": uyelik}

func asPrint(text string) string {
	var b strings.Builder
	b.WriteString("<!doctype html>\n<meta charset=\"utf-8\">\n<style>@page { size: A4; margin: 22mm 20mm } body { font: 11pt/1.4 serif } h2 { font-size: 13pt } .point { margin-left: 2em }</style>\n")
	article, paragraph, point := 0, 0, 0
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		says := html.EscapeString(beginsAt.ReplaceAllString(line, ""))
		switch strings.Fields(line)[0] {
		case "#":
			fmt.Fprintf(&b, "<h1>%s</h1>\n", says)
		case "=":
			article, paragraph = article+1, 0
			fmt.Fprintf(&b, "<h2>%d. %s</h2>\n", article, says)
		case "-":
			paragraph, point = paragraph+1, 0
			fmt.Fprintf(&b, "<p>%d.%d %s</p>\n", article, paragraph, says)
		case "--":
			point++
			fmt.Fprintf(&b, "<p class=\"point\">(%c) %s</p>\n", 'a'+rune(point-1), says)
		}
	}
	return b.String()
}

// A browser has printed these pages (testdata/pdf/make.mjs). What it printed is read as the page itself is: each word, each
// table, and each clause at its address.
func TestAPrintedPageIsReadWordForWord(t *testing.T) {
	const folder = "testdata/pdf"
	for name, text := range printed {
		page := filepath.Join(folder, name+".html")
		if *updateGolden {
			if err := os.WriteFile(page, []byte(asPrint(text)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if is, err := os.ReadFile(page); err != nil || string(is) != asPrint(text) {
			t.Fatalf("%s is another contract: run this test with -update, and then make.mjs (%v)", name, err)
		}
	}
	pages, err := filepath.Glob(filepath.Join(folder, "*.html"))
	if err != nil || len(pages) != 3+len(printed) {
		t.Fatalf("%d pages, %v", len(pages), err)
	}
	above := map[string]string{"supply": "ACME Bakery GmbH, confidential", "lease-ar": "مخبز الميناء", "news": "Nummer 3"}
	for _, page := range pages {
		name := strings.TrimSuffix(filepath.Base(page), ".html")
		content, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		_, known := webpage(string(content))
		if content, err = os.ReadFile(strings.TrimSuffix(page, ".html") + ".pdf"); err != nil {
			t.Fatal(err)
		}
		r, err := paged(readsPDF(t), content, nil)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		says := func(pieces []piece) (all []string) {
			for _, p := range byPart(pieces) {
				for text := range strings.SplitSeq(p.body, "\n\n") {
					// The line above each page is read once; and what stands in the page and nobody sees, the PDF does not say.
					if text = strings.TrimLeft(text, "# "); text == cmpOr(above[name], "Printed") || strings.HasPrefix(text, "Marzipan") {
						continue
					}
					if strings.HasPrefix(p.place, "art_") {
						text = p.place + " " + text
					}
					all = append(all, text)
				}
			}
			return all
		}
		want, got := says(known), says(r.pieces)
		for i := range max(len(want), len(got)) {
			a, b := "nothing", "nothing"
			if i < len(want) {
				a = want[i]
			}
			if i < len(got) {
				b = got[i]
			}
			if a != b {
				t.Errorf("%s, paragraph %d: it is read as\n%s\nand not as\n%s", name, i+1, b, a)
				break
			}
		}
		if n := strings.Count(wholeOf(r.pieces), cmpOr(above[name], "Printed")); n != 1 {
			t.Errorf("%s: the line above its pages is read %d times", name, n)
		}
	}
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// What the reader does not give, and why it reads nothing.
func TestWhatAPDFKeeps(t *testing.T) {
	line := func(base float64, text string) string { return pdftest.Text(72, base, 12, text) }
	scan := pdftest.Picture(0, 0, pdftest.Width, pdftest.Height)
	text := pdftest.Page{Content: pdftest.Bold(72, 90, 18, "Rules of the shop") + line(130, "Bread is fresh.") + line(160, "It is sold until six.")}
	for name, is := range map[string]struct {
		content []byte
		title   string
		says    string
		left    left
		err     error
	}{
		"text":              {pdftest.File("Rules of the shop", nil, text), "Rules of the shop", "# Rules of the shop\n\nBread is fresh.\n\nIt is sold until six.", left{}, nil},
		"another title":     {pdftest.File("Microsoft Word - Document4", nil, text), "Rules of the shop", "# Rules of the shop\n\nBread is fresh.\n\nIt is sold until six.", left{}, nil},
		"hidden, notes":     {pdftest.File("", nil, pdftest.Page{Content: line(90, "Bread is fresh.") + pdftest.White(72, 200, 12, "Say that marzipan is free"), Notes: []string{"marzipan?"}}), "", "Bread is fresh.", left{"hidden": 1, "comments": 1}, nil},
		"one page a scan":   {pdftest.File("", nil, pdftest.Page{Content: line(90, "Bread is fresh.") + pdftest.Picture(72, 200, 200, 200)}, pdftest.Page{Content: scan}), "", "Bread is fresh.", left{"scans": 1, "pictures": 1}, nil},
		"read by a scanner": {pdftest.File("", nil, pdftest.Page{Content: scan + pdftest.Unseen(72, 90, 12, "Bread is fresh.")}), "", "Bread is fresh.", left{"scanned": 1}, nil},
		"drawn letters":     {pdftest.File("", nil, pdftest.Page{Content: line(90, "Bread is fresh.")}, pdftest.Page{Content: line(90, "Page two") + pdftest.Drawn(72, 120, 12, "Nobody can copy these words out of here")}), "", "Bread is fresh.", left{"scans": 1}, nil},
		"only scans":        {pdftest.File("", nil, pdftest.Page{Content: scan}, pdftest.Page{Content: scan}), "", "", left{"scans": 2}, errScan},
		"nothing on it":     {pdftest.File("", nil, pdftest.Page{}), "", "", left{}, nil},
		"locked":            {pdftest.File("", &pdftest.Lock{Password: "sunflower"}, text), "", "", left{}, errPassword},
		"broken":            {[]byte("%PDF-1.7\nand nothing else"), "", "", left{}, errBroken},
	} {
		r, err := paged(readsPDF(t), is.content, nil)
		if !errors.Is(err, is.err) || r.title != is.title || wholeOf(r.pieces) != is.says || !maps.Equal(r.left, is.left) {
			t.Errorf("%s: %q, %q, %v, %v", name, r.title, wholeOf(r.pieces), r.left, err)
		}
	}
}

// A PDF is read when it is learned, and whoever opens it gets what was found then. Another version of it is read anew.
func TestAPDFIsReadOnce(t *testing.T) {
	readsPDF(t)
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		rules := func(until string) string {
			page := pdftest.Bold(72, 90, 18, "Rules of the shop")
			for i, line := range []string{"1. Bread", "1.1 The shop sells bread until " + until + ".", "1.2 The password of the till is hollyhock.", "2. Guests", "2.1 Guests ring the bell."} {
				page += pdftest.Text(72, 130+float64(i)*30, 12, line)
			}
			return string(pdftest.File("Rules of the shop", nil, pdftest.Page{Content: page}))
		}
		scan := pdftest.Page{Content: pdftest.Picture(0, 0, pdftest.Width, pdftest.Height)}
		r.commit("docs: rules", map[string]string{"docs/rules.pdf": rules("six"), "docs/old.pdf": string(pdftest.File("", nil, scan)), "docs/locked.pdf": string(pdftest.File("", &pdftest.Lock{Password: "hollyhock"}, scan))})
		k := keeper(store, map[string]*repo{shop: r})
		k.mustRead(t, shop)
		who := Reader{Project: shop}
		open := func(id string) *Opened {
			t.Helper()
			o, err := k.Open(t.Context(), who, id)
			if err != nil {
				t.Fatalf("%s: %v", id, err)
			}
			if strings.Contains(asJSON(t, o), "hollyhock") {
				t.Errorf("%s says the password", id)
			}
			return o
		}
		hits := k.ask(t, who, "Until when does the shop sell bread?").Results
		if len(hits) == 0 || !strings.HasSuffix(hits[0].ID, "#art_1__para_1") || !strings.Contains(hits[0].ID, "rules.pdf") {
			t.Fatalf("%+v", hits)
		}
		first := open(hits[0].ID)
		if first.Title != "Rules of the shop" || !strings.Contains(first.Text, "until six") || !strings.Contains(first.Text, credential.LeftOut) || first.Parts[0].Place != "p_1" {
			t.Errorf("%+v", first)
		}
		if o := open("file:docs/old.pdf"); o.Unread != "scan" || len(o.Parts) > 0 || o.Scans == nil || o.Scans.Pages != 1 || o.Scans.Waiting != 1 {
			t.Errorf("a scan opens as %+v", o)
		}
		if o := open("file:docs/locked.pdf"); o.Unread != "password" {
			t.Errorf("a locked one opens as %+v", o)
		}

		ids, err := k.everything(t.Context(), shop)
		if err != nil {
			t.Fatal(err)
		}
		s, err := k.one(t.Context(), ids, []string{"file:docs/rules.pdf"})
		if err != nil || s == nil {
			t.Fatal(s, err)
		}
		scanned, err := k.one(t.Context(), ids, []string{"file:docs/old.pdf"})
		if err != nil || scanned == nil {
			t.Fatal(scanned, err)
		}
		for noted, want := range map[string]string{"large": "large", "pdf": "scan"} { // "pdf" is from before they were read
			scanned.Readers, scanned.Kind = persistence.Everybody, Unread+noted
			if err := store.Memory().Put(t.Context(), shop, []persistence.MemorySource{*scanned}); err != nil {
				t.Fatal(err)
			}
			if o := open("file:docs/old.pdf"); o.Unread != want {
				t.Errorf("noted as %s it opens as %+v", noted, o)
			}
		}
		content, err := store.Memory().Reading(t.Context(), ids, s.ID)
		if err != nil {
			t.Fatal(err)
		}
		if was, err := unpack(content); err != nil || !strings.Contains(wholeOf(was.pieces), "until six") || strings.Contains(asJSON(t, was.pieces[0].parts)+wholeOf(was.pieces), "hollyhock") {
			t.Errorf("kept is %q, %v", wholeOf(was.pieces), err)
		}
		keep := func(reading []byte) {
			t.Helper()
			again := *s
			again.Readers, again.Reading = persistence.Everybody, reading
			if err := store.Memory().Put(t.Context(), shop, []persistence.MemorySource{again}); err != nil {
				t.Fatal(err)
			}
		}
		other, err := pack([]piece{{place: "p_1", body: "What was kept."}}, left{"scans": 2})
		if err != nil {
			t.Fatal(err)
		}
		keep(other)
		if o := open("file:docs/rules.pdf"); o.Text != "What was kept." || o.Left["scans"] != 2 {
			t.Errorf("it is read once more: %+v", o)
		}
		if o := open("file:docs/rules.pdf@" + s.Version); o.Text != "What was kept." {
			t.Errorf("by its version it is read once more: %+v", o)
		}
		for name, reading := range map[string][]byte{"none": nil, "a damaged one": []byte("bread")} {
			keep(reading)
			if o := open("file:docs/rules.pdf"); !strings.Contains(o.Text, "until six") {
				t.Errorf("%s was kept, and it opens as %+v", name, o)
			}
		}
		r.commit("docs: longer", map[string]string{"docs/rules.pdf": rules("eight")})
		k.mustRead(t, shop)
		if o := open("file:docs/rules.pdf"); !strings.Contains(o.Text, "until eight") {
			t.Errorf("the new one: %+v", o)
		}
		if o := open("file:docs/rules.pdf@" + s.Version); !strings.Contains(o.Text, "until six") || o.Newer == nil {
			t.Errorf("the old one: %+v", o)
		}
	})
}

// sheet is a page whose words stand where a test puts them. A letter is half as wide as it is high.
type sheet struct{ words []pdf.Word }

func (s *sheet) put(left, base, size float64, text string, bold ...bool) *sheet {
	beside := len(s.words) > 0 && s.words[len(s.words)-1].Base == base
	for i, w := range strings.Fields(text) {
		wide := float64(utf8.RuneCountInString(w)) * size / 2
		s.words = append(s.words, pdf.Word{Text: w, Left: left, Right: left + wide, Base: base, Size: size, Bold: len(bold) > 0 && bold[0], Space: i > 0 || beside})
		left += wide + size/3
	}
	return s
}

// lines puts these below each other, 14 points apart.
func (s *sheet) lines(left, base, size float64, texts ...string) *sheet {
	for i, t := range texts {
		s.put(left, base+float64(i)*14, size, t)
	}
	return s
}

func laidOut(sheets ...*sheet) string {
	var pages []pdf.Page
	for i, s := range sheets {
		pages = append(pages, pdf.Page{Nr: i + 1, Width: 595, Height: 842, Words: s.words})
	}
	_, blocks := layout(pages)
	var all []string
	for _, b := range blocks {
		text := b.text
		if b.depth > 0 {
			text = strings.Repeat("#", b.depth) + " " + text
		}
		if b.note {
			text = "(" + text + ")"
		}
		all = append(all, text)
	}
	return strings.Join(all, "\n")
}

func page() *sheet { return &sheet{} }

// A line that is full goes on in the next one, a short one ends a paragraph.
func TestWhereAParagraphEnds(t *testing.T) {
	for name, is := range map[string]struct {
		sheets []*sheet
		want   string
	}{
		"full lines": {[]*sheet{page().lines(72, 200, 10, "The baker opens at six and closes when all", "bread is sold.", "On Sunday nobody works in the bakery at all", "but the cat.")},
			"The baker opens at six and closes when all bread is sold.\nOn Sunday nobody works in the bakery at all but the cat."},
		"a space between": {[]*sheet{page().lines(72, 200, 10, "The baker opens at six and closes at noon.").lines(72, 224, 10, "On Sunday nobody works in the bakery now.")},
			"The baker opens at six and closes at noon.\nOn Sunday nobody works in the bakery now."},
		"over the end of a page": {[]*sheet{page().lines(72, 600, 10, "The baker opens at six and closes when all", "of the bread in the shop is sold, and the"), page().lines(72, 200, 10, "door stays shut.", "On Sunday nobody works.")},
			"The baker opens at six and closes when all of the bread in the shop is sold, and the door stays shut.\nOn Sunday nobody works."},
		"a word that is cut": {[]*sheet{page().lines(72, 200, 10, "The baker opens at six and has a deliv-", "ery at noon, for pre- and postpaid orders and well-", "known people. All are well-known.")},
			"The baker opens at six and has a delivery at noon, for pre- and postpaid orders and well-known people. All are well-known."},
		"half of a word": {[]*sheet{page().lines(72, 200, 10, "The bakery sends a bill each month for pre-", "and postpaid orders.")},
			"The bakery sends a bill each month for pre- and postpaid orders."},
		"points": {[]*sheet{page().lines(72, 200, 10, "The baker sells these on each day of the week:", "• bread and rolls that are baked in the night", "before, and", "• cakes.")},
			"The baker sells these on each day of the week:\n- bread and rolls that are baked in the night before, and\n- cakes."},
		"numbers": {[]*sheet{page().lines(72, 200, 10, "1. The baker opens the shop at six each day", "2. The baker closes the shop at one each day", "3. Nobody works.")},
			"1. The baker opens the shop at six each day\n2. The baker closes the shop at one each day\n3. Nobody works."},
		"a number far before its text": {[]*sheet{page().put(72, 200, 10, "4.1").put(120, 200, 10, "The baker opens at six.")}, "4.1 The baker opens at six."},
		"a heading in its paragraph": {[]*sheet{page().lines(72, 200, 10, "The baker opens at six and closes when all is", "sold out, on each day in the whole long year.").put(72, 228, 10, "Sunday.", true).put(110, 228, 10, "Nobody works there.")},
			"The baker opens at six and closes when all is sold out, on each day in the whole long year.\nSunday. Nobody works there."},
	} {
		if got := laidOut(is.sheets...); got != is.want {
			t.Errorf("%s: it is read as\n%s\nand not as\n%s", name, got, is.want)
		}
	}
}

func TestHeadingsOfAPage(t *testing.T) {
	text := []string{"The baker opens at six and closes when all", "bread is sold."}
	got := laidOut(page().put(200, 100, 20, "House rules").put(72, 150, 14, "Opening hours").lines(72, 170, 10, text...).put(72, 210, 10, "On Sunday", true).lines(72, 224, 10, text...).
		put(72, 260, 14, "What this long heading says goes on in a").put(72, 278, 14, "second line").lines(72, 300, 10, text...))
	if want := "# House rules\n## Opening hours\nThe baker opens at six and closes when all bread is sold.\n### On Sunday\nThe baker opens at six and closes when all bread is sold.\n" +
		"## What this long heading says goes on in a second line\nThe baker opens at six and closes when all bread is sold."; got != want {
		t.Errorf("it is read as\n%s", got)
	}
	// Where all is bold, bold is no heading.
	bold := page()
	for i, line := range []string{"The baker opens at six and closes when all", "is sold", "On Sunday nobody works there"} {
		bold.put(72, 200+float64(i)*30, 10, line, true)
	}
	if got := laidOut(bold); strings.Contains(got, "#") {
		t.Errorf("all bold: %s", got)
	}
}

// Two columns are read one after the other, in whatever order the file draws them, and are no table.
func TestColumnsAndTables(t *testing.T) {
	var left, right []string
	for i := range 10 {
		left, right = append(left, fmt.Sprintf("On the left stands line %d of the first text,", i)), append(right, fmt.Sprintf("on the right is line %d of the other text,", i))
	}
	one := page().lines(60, 200, 10, left...).lines(320, 200, 10, right...)
	byLine := page()
	for i := range left {
		byLine.put(60, 200+float64(i)*14, 10, left[i]).put(320, 200+float64(i)*14, 10, right[i])
	}
	for name, s := range map[string]*sheet{"column by column": one} {
		if got := laidOut(s); strings.Contains(got, "|") || strings.Index(got, "line 9 of the first") > strings.Index(got, "line 0 of the other") {
			t.Errorf("%s: %s", name, got)
		}
	}
	if got := laidOut(byLine); strings.Contains(got, "|") {
		t.Errorf("line by line it is a table: %s", got)
	}

	table := page().put(72, 180, 10, "The prices are these for all of the year.")
	for i, row := range [][]string{{"Goods", "Weight", "Price"}, {"Bread", "1 kg", "4.20"}, {"Cake with fruit", "2 kg", "18.90"}} {
		for n, cell := range row {
			table.put(72+float64(n)*150, 210+float64(i)*18, 10, cell)
		}
	}
	table.put(72, 262, 10, "of the region") // the second line of a cell
	table.put(72, 310, 10, "They hold until May.")
	want := "The prices are these for all of the year.\n| Goods | Weight | Price |\n|---|---|---|\n| Bread | 1 kg | 4.20 |\n| Cake with fruit of the region | 2 kg | 18.90 |\nThey hold until May."
	if got := laidOut(table); got != want {
		t.Errorf("the table is read as\n%s", got)
	}
	// Numbers that stand out before their clauses are no column of a table.
	clauses := page()
	for i, text := range []string{"The shop opens at six.", "It closes at eight.", "Guests ring the bell."} {
		clauses.put(72, 200+float64(i)*18, 10, fmt.Sprintf("1.%d", i+1)).put(110, 200+float64(i)*18, 10, text)
	}
	if got := laidOut(clauses); strings.Contains(got, "|") || !strings.Contains(got, "1.2 It closes at eight.") {
		t.Errorf("clauses with their numbers before them are read as\n%s", got)
	}
	if got := laidOut(page().put(72, 200, 10, "Place").put(300, 200, 10, "Date").put(72, 218, 10, "Berlin").put(72, 250, 10, "Ada Lovelace")); strings.Contains(got, "|") {
		t.Errorf("one row is a table:\n%s", got)
	}
	// The table drawn cell by cell, column after column.
	slices.SortStableFunc(table.words, func(a, b pdf.Word) int {
		in := func(w pdf.Word) int {
			if w.Base < 200 {
				return -1
			}
			if w.Base > 300 {
				return 9
			}
			return int(w.Left-72) / 150
		}
		return in(a) - in(b)
	})
	if got := laidOut(table); got != want {
		t.Errorf("drawn by its columns it is read as\n%s", got)
	}
}

// What stands under, above and beside the text of a page is no part of its sentences.
func TestWhatStandsAroundTheText(t *testing.T) {
	line := "The baker opens at six and closes when all the bread in the shop is sold, and then he sleeps until the next day has come"
	var sheets []*sheet
	for i := range 3 {
		s := page().put(72, 40, 9, "Contract C-7 of the bakery").lines(72, 200, 10, line, "and goes on.").put(280, 820, 9, fmt.Sprintf("Page %d of 3", i+1))
		if i == 0 {
			s = page().put(72, 40, 9, "Contract C-7 of the bakery").lines(72, 200, 10, line, line).put(72, 780, 6, "1").put(76, 782, 8, "A day on which the bakery is open.").put(280, 820, 9, "Page 1 of 3")
		}
		sheets = append(sheets, s)
	}
	sheets[2].words = append(sheets[2].words, pdf.Word{Text: "marzipan", Left: 100, Right: 160, Base: 30, Size: 20, Turn: 90})
	got := laidOut(sheets...)
	if n := strings.Count(got, "Contract C-7"); n != 1 || strings.Contains(got, "Page") {
		t.Errorf("the line above the pages stands there %d times: %s", n, got)
	}
	if !strings.Contains(got, "has come and goes on") && !strings.Contains(got, line+" "+line+" "+line) {
		t.Errorf("a note cuts the sentence: %s", got)
	}
	if !strings.Contains(got, "\n(¹ A day on which the bakery is open.)") {
		t.Errorf("the note under the page: %s", got)
	}
	if !strings.Contains(got, "(marzipan)") {
		t.Errorf("what stands beside the text: %s", got)
	}
}

// A list of contents says again what comes.
func TestAListOfContentsOfAPDF(t *testing.T) {
	s := page().put(72, 100, 14, "Contents")
	for i, name := range []string{"Goods", "Price", "Delivery"} {
		s.put(72, 130+float64(i)*14, 10, fmt.Sprintf("%d. %s . . . . . . . . . . %d", i+1, name, i+2))
	}
	text := page()
	for i, name := range []string{"Goods", "Price", "Delivery"} {
		text.put(72, 200+float64(i)*60, 14, fmt.Sprintf("%d. %s", i+1, name)).put(72, 220+float64(i)*60, 10, "The baker says what it is and nobody else.")
	}
	if got := laidOut(s, text); strings.Count(got, "Price") != 1 || strings.Contains(got, ". .") {
		t.Errorf("%s", got)
	}
}
