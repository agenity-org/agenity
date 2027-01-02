package connectors

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"math"
	"net/http"
	"time"

	"github.com/agenity-org/agenity/internal/ocr"
	"github.com/agenity-org/agenity/internal/pdf"
	"github.com/agenity-org/agenity/internal/pinned"
)

// Two jobs with the pages of documents (docs/adr/0099): who reads PDF files, and who reads what stands on the picture of a page.

// ScansGift reads what stands on the picture of a page.
type ScansGift struct {
	// Letters are the alphabets that it reads, such as Latin. Empty: it does not say.
	Letters []string `yaml:"letters"`
}

func (s *ScansGift) check() error {
	for _, one := range s.Letters {
		if one == "" {
			return errors.New("letters: each is the name of an alphabet")
		}
		if err := line("letters", one, 40); err != nil {
			return err
		}
	}
	return nil
}

// PDFGift reads PDF files. Its file says nothing more.
type PDFGift struct{}

// PDFs is who reads PDF files, for what was chosen, see Doer.
func (s *Shelf) PDFs(chosen string) (r pdf.Reader, err error) {
	it, g, err := s.Doer(PDF, chosen)
	if err != nil {
		return r, err
	}
	r = pdf.Reader{ID: it.ID, Name: it.Name, Built: g.Form == FormImage}
	r.Tool, err = s.pdfOf(it, g)
	return r, err
}

func (s *Shelf) pdfOf(it Item, g Gift) (pdf.Tool, error) {
	if g.Form == FormImage {
		tool, _ := pdf.Built.Of(it.ID) // it is there, see checkGift
		return tool, nil
	}
	at, err := s.forPages(it, g)
	return pdfService{at}, err
}

// Scanner is who reads the pictures of pages, for what was chosen, see Doer.
func (s *Shelf) Scanner(chosen string) (by ocr.By, err error) {
	it, g, err := s.Doer(Scans, chosen)
	if err != nil {
		return by, err
	}
	by = ocr.By{ID: it.ID, Name: it.Name, Built: g.Form == FormImage}
	by.Tool, err = s.scannerOf(it, g)
	return by, err
}

func (s *Shelf) scannerOf(it Item, g Gift) (ocr.Tool, error) {
	if g.Form == FormImage {
		tool, _ := ocr.Built.Of(it.ID)
		return tool, nil
	}
	at, err := s.forPages(it, g)
	return scanService{at}, err
}

func (s *Shelf) forPages(it Item, g Gift) (service, error) {
	at, err := s.called(it, g)
	if errors.Is(err, errUnset) {
		return at, fmt.Errorf("the address of %s is missing", it.Name)
	}
	if err == nil && g.By != ByAdapter {
		at.client.Timeout = longestPages
	}
	return at, err
}

const (
	longestPages = 5 * time.Minute // that a service has for a file, or for a page
	mostRead     = 40 << 20        // bytes that come back
	mostWords    = 200_000         // on a page
	largestPage  = 1e5             // points: 35 meters
)

// pdfService and scanService are tools of somebody else: calls with JSON, see docs/PLUGINS.md.
type (
	pdfService  struct{ service }
	scanService struct{ service }
)

var (
	_ PDFService  = pdfService{}
	_ ScanService = scanService{}
)

// word is some letters of a page as such a tool says them. It can be a whole line: Agenity looks at where it stands.
type word struct {
	Text              string
	Left, Right, Base float64
	Size              float64
	Bold              bool
	Turn              int
	Joined            bool // it goes on where the one before it ends
	Laid              bool // laid over a picture, unseen: the program of a scanner has read it there
}

func wordsOf(all []word) (words []pdf.Word, is bool) {
	if len(all) > mostWords {
		return nil, false
	}
	for _, w := range all {
		for _, n := range []float64{w.Left, w.Right, w.Base, w.Size} {
			if math.Abs(n) > largestPage {
				return nil, false
			}
		}
		if w.Size <= 0 || w.Right < w.Left {
			return nil, false
		}
		if w.Text != "" {
			words = append(words, pdf.Word{Text: w.Text, Left: w.Left, Right: w.Right, Base: w.Base, Size: w.Size, Bold: w.Bold, Turn: (w.Turn%360 + 360) % 360, Space: !w.Joined, Laid: w.Laid})
		}
	}
	return words, true
}

func isSize(width, height float64) bool {
	return width > 0 && height > 0 && width <= largestPage && height <= largestPage
}

// reads asks a question with pages in it. ofPages is when the answer is one about them: the tool works, and cannot read these.
func (s service) reads(ctx context.Context, path string, asks, into any) (ofPages bool, err error) {
	a, err := s.sends(ctx, http.MethodPost, path, nil, asks)
	var no statusError
	if errors.As(err, &no) {
		switch no.status {
		case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType, http.StatusUnprocessableEntity:
			return true, err
		}
	}
	if err != nil || a == nil {
		return false, err
	}
	defer a.Body.Close()
	b, err := io.ReadAll(io.LimitReader(a.Body, mostRead+1))
	switch {
	case err != nil:
		return false, fmt.Errorf("%s does not answer", s.name)
	case len(b) > mostRead:
		return true, fmt.Errorf("%s answers too much", s.name)
	case json.Unmarshal(b, into) != nil:
		return true, s.strange()
	}
	return false, nil
}

func (s service) strange() error {
	return fmt.Errorf("%s answers something that Agenity does not understand", s.name)
}

func (p pdfService) Read(ctx context.Context, content []byte, each func(pdf.Page)) (title string, pages int, err error) {
	var a struct {
		Title string
		Count int
		Pages []struct {
			Width, Height              float64
			Words                      []word
			Hidden, Comments, Pictures int
			Drawn                      float64
		}
		Why string
	}
	ofFile, err := p.reads(ctx, "/read", map[string]any{"file": content}, &a)
	switch {
	case ofFile:
		return "", 0, fmt.Errorf("%w: %w", pdf.ErrBroken, err)
	case err != nil:
		return "", 0, err
	case a.Why == "password":
		return "", 0, pdf.ErrPassword
	case a.Why != "" || len(a.Pages) == 0:
		return "", 0, pdf.ErrBroken
	}
	all := make([]pdf.Page, len(a.Pages))
	for i, one := range a.Pages {
		words, is := wordsOf(one.Words)
		if !is || !isSize(one.Width, one.Height) {
			return "", 0, fmt.Errorf("%w: %w", pdf.ErrBroken, p.strange())
		}
		all[i] = pdf.Page{Nr: i + 1, Width: one.Width, Height: one.Height, Words: words,
			Hidden: max(one.Hidden, 0), Comments: max(one.Comments, 0), Pictures: max(one.Pictures, 0), Drawn: min(max(one.Drawn, 0), 1)}
	}
	for _, one := range all {
		each(one)
	}
	return a.Title, max(a.Count, len(all)), nil
}

func (p pdfService) Draw(ctx context.Context, content []byte, nr int) (*image.RGBA, float64, float64, error) {
	var a struct {
		Picture       []byte
		Width, Height float64
	}
	ofFile, err := p.reads(ctx, "/draw", map[string]any{"file": content, "page": nr}, &a)
	if ofFile {
		err = fmt.Errorf("%w: %w", pdf.ErrBroken, err)
	}
	if err != nil {
		return nil, 0, 0, err
	}
	picture, _, _, err := ocr.Decode(a.Picture)
	if err != nil || !isSize(a.Width, a.Height) {
		return nil, 0, 0, fmt.Errorf("%w: %w", pdf.ErrBroken, p.strange())
	}
	return picture, a.Width, a.Height, nil
}

// Works reads a page with one line, to try it.
func (p pdfService) Works(ctx context.Context) error {
	_, _, err := p.Read(ctx, aPDF(), func(pdf.Page) {})
	return err
}

// It works elsewhere: here is only the picture that goes there.
func (scanService) Files() []pinned.File { return nil }
func (scanService) Takes() int64         { return 50 << 20 }

func (s scanService) Open(_ context.Context, _ string, many int) ([]ocr.Reader, func(), error) {
	all := make([]ocr.Reader, many)
	for i := range all {
		all[i] = s
	}
	return all, func() {}, nil
}

func (s scanService) Read(ctx context.Context, page *image.RGBA, width, height float64) (out ocr.Page, err error) {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, page, &jpeg.Options{Quality: 90}); err != nil {
		return out, err
	}
	var a struct {
		Words         []word
		Width, Height float64
		Dark          int
		Unreadable    bool
	}
	ofPage, err := s.reads(ctx, "/read", map[string]any{"picture": b.Bytes(), "width": width, "height": height}, &a)
	switch {
	case ofPage:
		return out, err
	case err != nil:
		return out, fmt.Errorf("%w: %w", ocr.ErrLater, err)
	case a.Unreadable:
		return out, fmt.Errorf("%s cannot read this page", s.name)
	}
	if a.Width == 0 && a.Height == 0 { // it stands as it was sent
		a.Width, a.Height = width, height
	}
	words, is := wordsOf(a.Words)
	if !is || !isSize(a.Width, a.Height) {
		return out, s.strange()
	}
	return ocr.Page{Width: a.Width, Height: a.Height, Words: words, Dark: max(a.Dark, 0)}, nil
}

// Works reads a page with a letter on it, to try it.
func (s scanService) Works(ctx context.Context) error {
	page := image.NewRGBA(image.Rect(0, 0, 400, 300))
	draw.Draw(page, page.Rect, image.White, image.Point{}, draw.Src)
	for _, stroke := range []image.Rectangle{image.Rect(100, 100, 108, 160), image.Rect(100, 152, 136, 160)} {
		draw.Draw(page, stroke, image.NewUniform(color.Black), image.Point{}, draw.Src)
	}
	_, err := s.Read(ctx, page, 400, 300)
	return err
}

// aPDF is a page on which "Agenity" stands.
func aPDF() []byte {
	const text = "BT /F 24 Tf 40 100 Td (Agenity) Tj ET"
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	var at []int
	for i, object := range []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 200] /Contents 4 0 R /Resources << /Font << /F 5 0 R >> >> >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(text), text),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
	} {
		at = append(at, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	from := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(at)+1)
	for _, n := range at {
		fmt.Fprintf(&b, "%010d 00000 n \n", n)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(at)+1, from)
	return b.Bytes()
}
