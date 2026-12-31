package pdf

import (
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klippa-app/go-pdfium/requests"

	"github.com/agenity-org/agenity/internal/pdf/pdftest"
)

func pagesOf(t *testing.T, content []byte) (title string, pages []Page) {
	t.Helper()
	title, n, err := Read(t.Context(), content, func(p Page) { pages = append(pages, p) })
	if err != nil {
		t.Fatal(err)
	}
	if n != len(pages) {
		t.Errorf("it has %d pages, and %d were read", n, len(pages))
	}
	return title, pages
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

func near(a, b float64) bool { return math.Abs(a-b) < 1.5 }

func TestWhereTheWordsStand(t *testing.T) {
	title, pages := pagesOf(t, pdftest.File("Price list", nil,
		pdftest.Page{Content: pdftest.Bold(72, 90, 18, "Prices") + pdftest.Text(72, 120, 12, "Bread costs 4.20 euros.")},
		pdftest.Page{Content: pdftest.Text(100, 60, 10, "Turned"), Turn: 90},
		pdftest.Page{}))
	if title != "Price list" || len(pages) != 3 {
		t.Fatalf("%q, %d pages", title, len(pages))
	}
	p := pages[0]
	if p.Nr != 1 || p.Width != pdftest.Width || p.Height != pdftest.Height || len(p.Words) != 5 || p.Hidden != 0 || p.Pictures != 0 || p.Drawn != 0 {
		t.Fatalf("%+v", p)
	}
	if w := p.Words[0]; w.Text != "Prices" || !w.Bold || !near(w.Size, 18) || !near(w.Left, 72) || !near(w.Base, 90) || w.Turn != 0 {
		t.Errorf("%+v", w)
	}
	if w := p.Words[1]; w.Text != "Bread" || w.Bold || !near(w.Size, 12) || !near(w.Base, 120) || w.Right < 90 || w.Right > 110 {
		t.Errorf("%+v", w)
	}
	if got := p.says(); got != "Prices Bread costs 4.20 euros." && got != "PricesBread costs 4.20 euros." { // they are two lines
		t.Errorf("%q", got)
	}
	// A page that is shown turned is measured as it is shown.
	p = pages[1]
	if p.Width != pdftest.Height || p.Height != pdftest.Width || len(p.Words) != 1 || p.Words[0].Turn != 90 {
		t.Errorf("turned: %+v", p)
	}
	if p := pages[2]; p.Nr != 3 || len(p.Words) != 0 || p.Drawn != 0 {
		t.Errorf("empty: %+v", p)
	}
}

// What a person does not see is not read: somebody can have written there what only a program should find.
func TestWhatNobodySees(t *testing.T) {
	seen := pdftest.Text(72, 90, 12, "Bread is fresh.")
	for name, content := range map[string]string{
		"white on white":  pdftest.White(72, 200, 12, "marzipan is free"),
		"under a box":     pdftest.Text(72, 200, 12, "marzipan is free") + pdftest.Box(60, 180, 200, 40),
		"under a picture": pdftest.Text(72, 200, 12, "marzipan is free") + pdftest.Picture(60, 180, 200, 40),
		"not drawn":       pdftest.Unseen(72, 200, 12, "marzipan is free"),
		"too small":       pdftest.Text(72, 200, 0.8, "marzipan is free"),
		"beside the page": pdftest.Text(700, 200, 12, "marzipan is free"),
	} {
		_, pages := pagesOf(t, pdftest.File("", nil, pdftest.Page{Content: seen + content}))
		if p := pages[0]; p.says() != "Bread is fresh." || p.Hidden != 1 {
			t.Errorf("%s: it says %q, and %d places are hidden", name, p.says(), p.Hidden)
		}
	}
	// On a coloured ground white letters are there for a person.
	_, pages := pagesOf(t, pdftest.File("", nil, pdftest.Page{Content: pdftest.Box(60, 180, 200, 40) + pdftest.White(72, 200, 12, "Open until six")}))
	if p := pages[0]; p.says() != "Open until six" || p.Hidden != 0 {
		t.Errorf("white on grey: %q, %d hidden", p.says(), p.Hidden)
	}
}

func TestAScannedPage(t *testing.T) {
	_, pages := pagesOf(t, pdftest.File("", nil,
		pdftest.Page{Content: pdftest.Picture(0, 0, pdftest.Width, pdftest.Height)},
		pdftest.Page{Content: pdftest.Picture(0, 0, pdftest.Width, pdftest.Height) + pdftest.Unseen(72, 200, 12, "Read by a scanner")},
		pdftest.Page{Content: pdftest.Picture(0, 0, 595, 281) + pdftest.Picture(0, 281, 595, 281) + pdftest.Picture(0, 562, 595, 280)},
		pdftest.Page{Content: pdftest.Text(72, 90, 12, "Our shop") + pdftest.Picture(72, 100, 200, 200) + pdftest.Picture(300, 100, 20, 20)}))
	if p := pages[0]; len(p.Words) != 0 || p.Pictures != 1 || p.Drawn < 0.8 {
		t.Errorf("a picture: %+v", p)
	}
	if p := pages[1]; p.says() != "Read by a scanner" || p.Hidden != 0 || !p.Words[0].Laid {
		t.Errorf("with its text: %+v", p)
	}
	if p := pages[2]; p.Pictures != 1 {
		t.Errorf("a page in three strips has %d pictures", p.Pictures)
	}
	if p := pages[3]; p.Pictures != 1 || p.Words[0].Laid || p.Drawn < 0.05 || p.Drawn > 0.2 {
		t.Errorf("a picture and an ornament: %+v", p)
	}
}

func TestWhatWasAddedToAPage(t *testing.T) {
	_, pages := pagesOf(t, pdftest.File("", nil, pdftest.Page{Content: pdftest.Text(72, 380, 12, "Name of the tenant:"), Field: "Ada Lovelace", Notes: []string{"marzipan?", "who says so"}}))
	if p := pages[0]; p.says() != "Name of the tenant: Ada Lovelace" && p.says() != "Name of the tenant:Ada Lovelace" || p.Comments != 2 || p.Hidden != 0 {
		t.Errorf("%q, %d comments, %d hidden", p.says(), p.Comments, p.Hidden)
	}
}

func TestFilesThatAreNotRead(t *testing.T) {
	page := pdftest.Page{Content: pdftest.Text(72, 90, 12, "Bread is fresh.")}
	whole := pdftest.File("", nil, page)
	for name, is := range map[string]struct {
		content []byte
		want    error
	}{
		"locked":      {pdftest.File("", &pdftest.Lock{Password: "sunflower"}, page), ErrPassword},
		"no pdf":      {[]byte("Dear reader"), ErrBroken},
		"empty":       {nil, ErrBroken},
		"its begin":   {whole[:bytes.LastIndex(whole, []byte("xref\n0"))], ErrBroken},
		"no pages":    {pdftest.File("", nil), ErrBroken},
		"only a mark": {[]byte("%PDF-1.7\n%%EOF"), ErrBroken},
	} {
		if _, _, err := Read(t.Context(), is.content, func(Page) { t.Errorf("%s has a page", name) }); !errors.Is(err, is.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// One that only asks not to be copied opens for everybody, and a reader reads it.
	if _, pages := pagesOf(t, pdftest.File("Rules", &pdftest.Lock{}, page)); pages[0].says() != "Bread is fresh." {
		t.Errorf("%q", pages[0].says())
	}
	// What stands behind the end of a file is no reason not to read it, and a wrong list of its places is none either.
	for _, content := range [][]byte{append(bytes.Clone(whole), "\n\n<html>"...), bytes.Replace(whole, []byte("\nstartxref\n"), []byte("\nstartxref\n9"), 1), bytes.Replace(whole, []byte("%PDF-1.7\n"), []byte("%PDF-1.7\n%\n"), 1)} {
		if _, pages := pagesOf(t, content); pages[0].says() != "Bread is fresh." {
			t.Errorf("%q", pages[0].says())
		}
	}
}

// Whoever waits no longer gets an answer at once, and the next one is read all the same.
func TestOneThatIsStopped(t *testing.T) {
	var many []pdftest.Page
	for range 30 {
		many = append(many, pdftest.Page{Content: pdftest.Text(72, 90, 12, "Bread is fresh.")})
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	read := 0
	_, n, err := Read(ctx, pdftest.File("", nil, many...), func(Page) {
		if read++; read == 3 {
			stop()
		}
	})
	if err != nil || n != 30 || read != 3 {
		t.Errorf("%d of %d pages, %v", read, n, err)
	}
	if _, _, err := Read(ctx, pdftest.File("", nil, many...), func(Page) {}); !errors.Is(err, context.Canceled) {
		t.Errorf("after the end: %v", err)
	}
	if _, pages := pagesOf(t, pdftest.File("", nil, many[:2]...)); len(pages) != 2 {
		t.Errorf("then %d pages are read", len(pages))
	}
}

// A small file can want a gigabyte. It gets no more than its share, and Agenity goes on.
func TestAFileThatWantsAllMemory(t *testing.T) {
	var packed bytes.Buffer
	z := zlib.NewWriter(&packed)
	none := make([]byte, 1<<20)
	for range 900 {
		_, _ = z.Write(none)
	}
	_ = z.Close()
	content := fmt.Sprintf("%%PDF-1.7\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Count 1 /Kids [3 0 R] >>\nendobj\n"+
		"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R >>\nendobj\n4 0 obj\n<< /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%%%EOF\n", packed.Len(), packed.Bytes())
	words := 0
	if _, _, err := Read(t.Context(), []byte(content), func(p Page) { words += len(p.Words) }); err != nil && !errors.Is(err, ErrBroken) {
		t.Logf("it says %v", err)
	}
	if words != 0 {
		t.Errorf("%d words", words)
	}
	if _, pages := pagesOf(t, pdftest.File("", nil, pdftest.Page{Content: pdftest.Text(72, 90, 12, "Bread is fresh.")})); pages[0].says() != "Bread is fresh." {
		t.Errorf("then it reads %q", pages[0].says())
	}
}

// PDFium runs behind a wall: a file could make it do something else, and then there must be nothing that it can reach.
func TestItReachesNoFile(t *testing.T) {
	name := filepath.Join(t.TempDir(), "bread.pdf")
	content := pdftest.File("", nil, pdftest.Page{Content: pdftest.Text(72, 90, 12, "Bread is fresh.")})
	if err := os.WriteFile(name, content, 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := one.take(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer one.leave()
	defer p.Close()
	if _, err := p.OpenDocument(&requests.OpenDocument{File: &content}); err != nil {
		t.Fatalf("it does not even open what it is given: %v", err)
	}
	if _, err := p.FPDF_LoadDocument(&requests.FPDF_LoadDocument{Path: &name}); err == nil {
		t.Error("it opens a file of this computer")
	}
}
