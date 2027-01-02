package memory

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/pdf/pdftest"
)

// most says how much memory this process took more at most while do ran.
func most(do func()) (bytes uint64) {
	var is runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&is)
	before := is.HeapInuse
	var peak atomic.Uint64
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			case <-time.After(10 * time.Millisecond):
				var is runtime.MemStats
				runtime.ReadMemStats(&is)
				peak.Store(max(peak.Load(), is.HeapInuse))
			}
		}
	}()
	do()
	close(stop)
	<-done
	return max(peak.Load(), before) - before
}

// manyColumns is a sheet with one cell in each row, no two of them in the same column: as a table it is as wide as it is long.
func manyColumns(t testing.TB, rows int) []byte {
	var b strings.Builder
	for i := 1; i <= rows; i++ {
		fmt.Fprintf(&b, `<row r="%d"><c r="%s%d" t="str"><v>a</v></c></row>`, i, columnName(i), i)
	}
	return excelFile(t, []string{"A"}, "<sheetData>"+b.String()+"</sheetData>")
}

// oneNote is a text with one long footnote to which each paragraph leads.
func oneNote(t testing.TB, long, often int) []byte {
	return zipped(t, map[string]string{
		"word/footnotes.xml": `<w:footnotes ` + ofWord + `><w:footnote w:id="7"><w:p><w:r><w:t>` + strings.Repeat("flour ", long/6) + `</w:t></w:r></w:p></w:footnote></w:footnotes>`,
		"word/document.xml":  `<w:document ` + ofWord + `><w:body>` + strings.Repeat(`<w:p><w:r><w:t>See</w:t></w:r><w:r><w:footnoteReference w:id="7"/></w:r></w:p>`, often) + `</w:body></w:document>`,
	})
}

// oneString is a sheet in which each cell has the same long text.
func oneString(t testing.TB, long, often int) []byte {
	var b strings.Builder
	for i := 1; i <= often; i++ {
		fmt.Fprintf(&b, `<row r="%d"><c r="A%d" t="s"><v>0</v></c></row>`, i, i)
	}
	return zipped(t, map[string]string{
		"xl/sharedStrings.xml":       `<sst ` + ofExcel + `><si><t>` + strings.Repeat("flour ", long/6) + `</t></si></sst>`,
		"xl/worksheets/sheet1.xml":   `<worksheet ` + ofExcel + `><sheetData>` + b.String() + `</sheetData></worksheet>`,
		"xl/workbook.xml":            `<workbook ` + ofExcel + `><sheets><sheet name="A" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="` + relation + `worksheet" Target="worksheets/sheet1.xml"/></Relationships>`,
	})
}

// unclosed is a page on which signs that nobody closes are put around each paragraph again, as a browser does it.
func unclosed(signs, paragraphs int) []byte {
	var b strings.Builder
	b.WriteString("<p>")
	for i := range signs {
		fmt.Fprintf(&b, "<b class=%d>", i)
	}
	return []byte(b.String() + "</p>" + strings.Repeat("<p>x</p>", paragraphs))
}

// Whatever a file becomes, Agenity takes no more memory for it than for any other, says that it is too large, and reads the next one.
func TestADocumentThatBecomesTooLarge(t *testing.T) {
	k := keeper(aStore(t), map[string]*repo{shop: newRepo(t)})
	k.Behind(&theirs{})
	for name, content := range map[string][]byte{
		"columns.xlsx":  manyColumns(t, 16000),
		"note.docx":     oneNote(t, 200_000, 1500),
		"string.xlsx":   oneString(t, 200_000, 1500),
		"elements.docx": wordFile(t, "<w:p>"+strings.Repeat("<w:a/>", 8_000_000)+"</w:p>"),
		"unclosed.html": unclosed(500, 400_000),
		"lines.pdf":     pdftest.Lines(1_000_000),
	} {
		t.Run(name, func(t *testing.T) {
			if len(content) > 4<<20 {
				t.Fatalf("it has %d bytes", len(content))
			}
			if strings.HasSuffix(name, ".pdf") {
				readsPDF(t)
			}
			from := time.Now()
			took := most(func() {
				k.brings(t, Elsewhere{Name: "m/d/" + name, File: name, Content: content, Readers: []string{"mira"}})
			})
			o, err := k.Open(t.Context(), Reader{Project: shop, Person: "mira"}, "document:m/d/"+name)
			if err != nil || o.Unread != "large" {
				t.Errorf("%+v, %v", o, err)
			}
			if took > 150<<20 {
				t.Errorf("Agenity took %d MB for %d KB", took>>20, len(content)>>10)
			}
			t.Logf("%d KB: %s, and %d MB here", len(content)>>10, time.Since(from).Round(time.Millisecond), took>>20)
		})
	}
	k.brings(t, Elsewhere{Name: "m/d/next", File: "next.docx", Content: wordFile(t, para("", "The heliotrope flour costs 41 dirhams.")), Readers: []string{"mira"}})
	if a := k.ask(t, Reader{Project: shop, Person: "mira"}, "heliotrope flour"); len(a.Results) == 0 {
		t.Error("the one after them is not read")
	}
}

// Pages and pictures on them can be as large as somebody writes it.
func TestPagesThatAreTooLarge(t *testing.T) {
	for name, content := range map[string][]byte{"huge.pdf": pdftest.Huge(100_000_000), "large.pdf": pdftest.Huge(800_000), "wide.pdf": pdftest.Wide(16_000)} {
		from := time.Now()
		var err, drawing error
		took := most(func() {
			_, err = apart(t.Context(), nil, name, content, nil)
			_, drawing = drawn(t.Context(), nil, content, false, 1)
		})
		_, its := whyNot(err)
		if _, too := whyNot(drawing); err != nil && !its || drawing != nil && !too || took > 100<<20 {
			t.Errorf("%s: %v, %v, and %d MB", name, err, drawing, took>>20)
		}
		t.Logf("%s, %d KB: %v and %v in %s, %d MB here", name, len(content)>>10, err, drawing, time.Since(from).Round(time.Millisecond), took>>20)
	}
}

// A file can also take as long as somebody wants. It has an end, and who does not wait any more is not held up by it.
func TestADocumentThatTakesTooLong(t *testing.T) {
	readsPDF(t)
	long := mostTaken
	t.Cleanup(func() { mostTaken = long })
	content := pdftest.Endless()
	ctx, stop := context.WithCancel(t.Context())
	time.AfterFunc(2*time.Second, stop) // a fast computer comes to the end of this one in four
	from := time.Now()
	if _, err := apart(ctx, nil, "a.pdf", content, nil); !errors.Is(err, context.Canceled) || time.Since(from) > 3*time.Second {
		t.Errorf("nobody waits, and it ends with %v after %s", err, time.Since(from))
	}
	mostTaken = 5 * time.Second
	from = time.Now()
	if _, err := apart(t.Context(), nil, "a.pdf", content, nil); !errors.Is(err, errLarge) || time.Since(from) > 7*time.Second {
		t.Errorf("%v after %s", err, time.Since(from))
	}
	mostTaken = long
	if r, err := apart(t.Context(), nil, "b.pdf", pdftest.File("", nil, pdftest.Page{Content: pdftest.Text(72, 100, 12, "The flour costs 41.")}), nil); err != nil || len(r.pieces) == 0 {
		t.Errorf("the next one: %v, %v", r.pieces, err)
	}
}

// What is left over of one file does not count against the next, and nothing of what this process knows is over there.
func TestWhatTakesADocumentApart(t *testing.T) {
	one := wordFile(t, para("", "The flour costs 41."))
	for range 3 {
		if r, err := apart(t.Context(), nil, "a.docx", one, nil); err != nil || r.pieces[0].body != "The flour costs 41." {
			t.Fatal(r, err)
		}
	}
	h := aside.is
	if h == nil || h.files < 3 {
		t.Fatalf("one process takes one after the other: %+v", h)
	}
	if env, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", h.cmd.Process.Pid)); err == nil && len(env) != 0 {
		t.Errorf("it has %q", env)
	}
	_ = h.cmd.Process.Kill() // somebody else needs the memory
	if r, err := apart(t.Context(), nil, "a.docx", one, nil); err != nil || len(r.pieces) != 1 {
		t.Errorf("it is not made again: %v, %v", r, err)
	}
	if aside.is == h {
		t.Error("it is the same one")
	}
	for _, name := range []string{"broken.docx", "locked.docx"} {
		content, want := []byte("no words"), errBroken
		if name == "locked.docx" {
			content, want = []byte("\xD0\xCF\x11\xE0"), errPassword
		}
		if _, err := apart(t.Context(), nil, name, content, nil); err != want {
			t.Errorf("%s: %v", name, err)
		}
	}
	aside.is.last = time.Now().Add(-longerNot)
	if rests(); aside.is != nil {
		t.Error("nobody needs it, and it stays")
	}
}

// Broken, deep and odd files. None stops anything, and none takes long.
func TestOddFiles(t *testing.T) {
	for name, content := range map[string][]byte{
		"empty.docx": {}, "zip.docx": []byte("PK\x03\x04"), "empty.xlsx": {}, "empty.pdf": {}, "head.pdf": []byte("%PDF-1.7\n"),
		"deep.docx":     wordFile(t, strings.Repeat("<w:sdt><w:sdtContent>", 5000)),
		"deep.html":     []byte(strings.Repeat("<div>", 200_000) + "x"),
		"tables.html":   []byte(strings.Repeat("<table><tr><td>", 20_000) + "x"),
		"lists.html":    []byte(strings.Repeat("<ol><li>", 20_000) + "x"),
		"links.html":    []byte(strings.Repeat("<a href='https://a.example.org/x'>", 60_000) + "x"),
		"cell.xlsx":     excelFile(t, []string{"A"}, `<sheetData><row r="1048576"><c r="XFD1048576"><v>1e308</v></c><c r="ZZZZZZZZZZ1"><v>1</v></c><c r=""><v>x</v></c><c r="\u00e91"><v>1</v></c></row></sheetData>`),
		"rows.xlsx":     excelFile(t, []string{"A"}, `<sheetData><row r="-5"><c><v>1</v></c></row><row r="99999999999999999999"><c><v>1</v></c></row></sheetData>`),
		"date.xlsx":     excelFile(t, []string{"A"}, `<cols><col min="-9999999999" max="999999999999" hidden="1"/></cols><sheetData><row r="1"><c s="2"><v>-1e300</v></c><c s="4"><v>NaN</v></c><c s="5"><v>Inf</v></c><c s="2"><v>2958466</v></c><c s="-1"><v>1</v></c><c t="s"><v>-1</v></c></row></sheetData>`),
		"brackets.md":   []byte(strings.Repeat("[a](", 200_000)),
		"stars.md":      []byte(strings.Repeat("**", 450_000)),
		"commas.md":     []byte(strings.Repeat("Miller & Sons Ltd., ", 45_000)),
		"clauses.md":    []byte(strings.Repeat("Clause 2.1 of the Supply Agreement is replaced by the following: \u201c", 12_000)),
		"spaces.md":     []byte("Contract No." + strings.Repeat(" ", 900_000) + "x"),
		"headings.md":   []byte(strings.Repeat("# a\n", 240_000)),
		"amending.docx": wordFile(t, strings.Repeat(para("", "Clause 2.1 of the Supply Agreement is replaced by the following: \u201c2.1 \u201cWorking Day\u201d means a day."), 9000)),
	} {
		from := time.Now()
		s, err := documentSource(t.Context(), nil, NewProject(shop, nil), Elsewhere{Name: "m/d/1", File: name, Sum: "s", Readers: []string{"mira"}, Content: content})
		if took := time.Since(from); err != nil || took > 5*tookTooLong {
			t.Errorf("%s: %v after %s", name, err, took)
		} else {
			t.Logf("%s, %d KB: %s, %d passages in %s", name, len(content)>>10, s.Kind, len(s.Passages), took.Round(time.Millisecond))
		}
	}
}

// Rules look at a paragraph as a whole. One that is longer than any is cut, at the end of a sentence where there is one, and nothing is lost.
func TestAParagraphThatIsTooLong(t *testing.T) {
	sentence := "The seller delivers the heliotrope flour to the shop each morning. "
	long := strings.Repeat(sentence, 2000)
	cut := cutLong([]block{{text: "Before", depth: 1}, {text: strings.TrimSpace(long), page: 3}, {text: strings.Repeat("| a | b |\n", 5000), table: true}, {text: strings.Repeat("ü", 30_000)}})
	if len(cut) < 9 || !slices.ContainsFunc(cut, func(b block) bool { return b.table && len(b.text) == 50_000 }) {
		t.Errorf("%d blocks", len(cut))
	}
	words := 0
	for _, b := range cut {
		if len(b.text) > longestBlock && !b.table || strings.ToValidUTF8(b.text, "") != b.text {
			t.Errorf("one has %d bytes", len(b.text))
		}
		if b.page == 3 {
			words += len(strings.Fields(b.text))
			if !strings.HasSuffix(b.text, ".") {
				t.Errorf("it ends with %q", b.text[len(b.text)-20:])
			}
		}
	}
	if words != 2000*len(strings.Fields(sentence)) {
		t.Errorf("%d words are left", words)
	}
}

// The rules for what refers to what have an end too, whatever somebody puts into one line: four times as much of it takes about
// four times as long, and not sixteen times. That holds on a computer that is busy as well.
func TestALineFullOfPointers(t *testing.T) {
	for name, of := range map[string]string{
		"links":   "a.b.c.[a](https://git.example.org/ada/shop/issues/7) ",
		"clauses": "Article 6 of the GDPR and Article 7 (2) of the Supply Agreement, ",
		"names":   "Regulation (EU) 2016/679 (GDPR) amending the Supply Agreement; ",
		"terms":   "“bread” means (the “Bread”) ",
		"signs":   "-*. ",
		"tickets": "#7, #8 !9 docs/plan.md ADR 0003 ",
		"Arabic":  "المادة ٧ من القانون رقم ٥ لسنة ٢٠٢٠ ",
	} {
		t.Run(name, func(t *testing.T) {
			takes := func(bytes int) time.Duration {
				from := time.Now()
				source(NewProject(shop, []string{"docs/plan.md", "docs/adr/0003-ovens.md"}), Address{Kind: Document, Name: "m/d/1"}, Text, "a", "", "",
					[]piece{{place: "art_1", body: strings.Repeat(of, bytes/len(of))}}, time.Now(), time.Now(), "mira")
				return time.Since(from)
			}
			var quarter, whole time.Duration
			for range 3 { // something else can get the processor in between
				if quarter, whole = takes(aLongLine/4), takes(aLongLine); whole < 9*quarter {
					t.Logf("%s, a quarter of it %s", whole.Round(time.Millisecond), quarter.Round(time.Millisecond))
					return
				}
			}
			t.Errorf("%d KB of it take %s, and a quarter of it %s", aLongLine>>10, whole, quarter)
		})
	}
}

// When the container is almost full, whoever takes a document apart is the one that has to go.
func TestTight(t *testing.T) {
	dir := t.TempDir()
	is := func(most, current, files string) bool {
		t.Helper()
		for name, says := range map[string]string{"memory.max": most, "memory.current": current, "memory.stat": "anon 5\ninactive_file " + files + "\nactive_file 7"} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(says+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return tight(dir)
	}
	if is("max", "1000000000", "0") || is("1073741824", "900000000", "0") || is("1073741824", "1050000000", "300000000") || tight(filepath.Join(dir, "none")) {
		t.Error("there is room")
	}
	if !is("1073741824", "1050000000", "1000") {
		t.Error("there is none")
	}
}
