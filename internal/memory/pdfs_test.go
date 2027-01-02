package memory

import (
	"bytes"
	"context"
	"errors"
	"image"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/agenity-org/agenity/internal/ocr"
	"github.com/agenity-org/agenity/internal/pdf"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/pinned"
)

// readsPDF is the tool of the image. Without one a test about PDF files has nothing to look at.
func readsPDF(t *testing.T) reads {
	t.Helper()
	for _, id := range pdf.Built.IDs() {
		tool, _ := pdf.Built.Of(id)
		return tool.Read
	}
	t.Skip("no tool of the image reads PDF files")
	return nil
}

// dale is a made-up tool elsewhere. It says of each file what its second line says, and of each picture the same words.
type dale struct {
	silent error // why it does not answer
	asked  atomic.Int32
}

func (d *dale) Read(_ context.Context, content []byte, each func(pdf.Page)) (string, int, error) {
	d.asked.Add(1)
	if d.silent != nil {
		return "", 0, d.silent
	}
	_, says, _ := bytes.Cut(content, []byte("\n"))
	each(pdf.Page{Nr: 1, Width: 595, Height: 842, Words: wordsSaid(string(says))})
	return "", 1, nil
}

func (d *dale) Draw(context.Context, []byte, int) (*image.RGBA, float64, float64, error) {
	return image.NewRGBA(image.Rect(0, 0, 60, 80)), 595, 842, nil
}

func wordsSaid(says string) (all []pdf.Word) {
	for i, w := range strings.Fields(says) {
		all = append(all, pdf.Word{Text: w, Left: 72 + 60*float64(i), Right: 128 + 60*float64(i), Base: 90, Size: 12, Space: i > 0})
	}
	return all
}

// daleSees is the same tool for the pages that are pictures.
type daleSees struct{ *dale }

func (daleSees) Files() []pinned.File { return nil }
func (daleSees) Takes() int64         { return 0 }
func (d daleSees) Open(_ context.Context, _ string, many int) ([]ocr.Reader, func(), error) {
	return slices.Repeat([]ocr.Reader{d}, many), func() {}, nil
}

func (d daleSees) Read(_ context.Context, _ *image.RGBA, width, height float64) (ocr.Page, error) {
	d.asked.Add(1)
	if d.silent != nil {
		return ocr.Page{}, errors.Join(ocr.ErrLater, d.silent)
	}
	return ocr.Page{Width: width, Height: height, Words: wordsSaid("Honey lies behind the oven.")}, nil
}

// Who reads PDF files can be nobody, and it can be a tool that does not answer. Neither is an error, and nothing that was read is lost.
func TestWhoReadsPDFFilesIsAChoice(t *testing.T) {
	inBoth(t, func(t *testing.T, store persistence.Store) {
		r := newRepo(t)
		r.commit("docs: papers", map[string]string{"docs/bread.pdf": "%PDF-1.7\nBread is brought before seven.", "docs/cake.pdf": "%PDF-1.7\nCake is ordered by noon."})
		k, is, off := keeper(store, map[string]*repo{shop: r}), &dale{silent: errors.New("it is away")}, errors.New("it is switched off")
		k.o.PDF = func(string) (pdf.Reader, error) { return pdf.Reader{}, off }
		says := func(file, unread, part string) {
			t.Helper()
			if o := k.opens(t, "file:docs/"+file); o.Unread != unread || !strings.Contains(o.Text, part) {
				t.Errorf("%s: %q, want %q with %q", file, o.Unread, unread, part)
				t.Log(o.Text)
			}
		}
		asked := func(want int32) {
			t.Helper()
			if n := is.asked.Swap(0); n != want {
				t.Errorf("it was asked %d times, want %d", n, want)
			}
		}

		k.mustRead(t, shop)
		says("bread.pdf", Nobody, "it is switched off. A person can choose who does it, under Connectors.")

		k.o.PDF = func(string) (pdf.Reader, error) { return pdf.Reader{ID: "dale", Name: "Dale", Tool: is}, nil }
		k.mustRead(t, shop)
		asked(1) // one that does not answer is not asked about each file
		says("cake.pdf", Nobody, "Dale has not read this file yet.")

		is.silent = nil
		k.mustRead(t, shop)
		asked(2)
		says("bread.pdf", "", "before seven")
		if hits := k.ask(t, Reader{Project: shop}, "When is the cake ordered?").Results; len(hits) == 0 || !strings.Contains(hits[0].ID, "docs/cake.pdf") {
			t.Errorf("it is found as %+v", hits)
		}

		k.o.PDF = func(string) (pdf.Reader, error) { return pdf.Reader{}, off }
		r.commit("docs: one more", map[string]string{"docs/tea.pdf": "%PDF-1.7\nTea is free."})
		k.mustRead(t, shop)
		says("bread.pdf", "", "before seven")
		says("tea.pdf", Nobody, "it is switched off")
		asked(0)
	})
}

// The same for the pages that are pictures: a tool that does not answer says nothing about a page, so the page waits.
func TestWhoReadsScansIsAChoice(t *testing.T) {
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	r := newRepo(t)
	r.commit("docs: old papers", map[string]string{"docs/old.pdf": pictures(5)})
	k, is := keeper(store, map[string]*repo{shop: r}), &dale{silent: errors.New("it is away")}
	opens := &counts{dale: is, tool: readsPDF(t)}
	k.o.PDF = func(string) (pdf.Reader, error) {
		return pdf.Reader{ID: "dale", Name: "Dale", Tool: opens}, nil
	}
	var chosen atomic.Bool
	k.o.Scans = ScanFiles{Many: func(int64) int { return 1 }, Who: func(string) (ocr.By, error) {
		if !chosen.Load() {
			return ocr.By{}, errors.New("it is switched off")
		}
		return ocr.By{ID: "dale", Name: "Dale", Tool: daleSees{is}}, nil
	}}
	k.mustRead(t, shop)
	if s := k.waiting(t); s.Waiting != 5 || s.Here || s.Nobody != "it is switched off" {
		t.Errorf("nobody: %+v", s)
	}
	chosen.Store(true)
	ends := k.reads(t)
	until(t, "it is asked", func() bool { return is.asked.Load() > 0 })
	ends()
	if s := k.waiting(t); s.Waiting != 5 || !s.Here || s.By != "Dale" || s.Nobody != "" {
		t.Errorf("it does not answer: %+v", s)
	}
	is.silent = nil
	defer k.reads(t)()
	until(t, "the pages are read", func() bool { return k.waiting(t).Waiting == 0 })
	if o := k.opens(t, "file:docs/old.pdf"); !strings.Contains(o.Text, "behind the oven") {
		t.Errorf("%+v", o)
	}
	if n := opens.files.Load(); n != 2 { // when it comes, and when its pages are read, not once for each page
		t.Errorf("the file was sent %d times", n)
	}
}

// counts reads like a tool of the image, and draws like the made-up one.
type counts struct {
	*dale
	tool  reads
	files atomic.Int32
}

func (c *counts) Read(ctx context.Context, content []byte, each func(pdf.Page)) (string, int, error) {
	c.files.Add(1)
	return c.tool(ctx, content, each)
}
