package pdf

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"image"
	"math"
	"slices"
	"unicode"

	"github.com/klippa-app/go-pdfium/enums"
	pdfiumerrors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/requests"
)

const forReading = 200 // points in an inch: letters of a contract are 28 points high then

// Draw gives the picture of one page, as large as it is needed to read letters from it, and how large the page is.
func Draw(ctx context.Context, content []byte, nr int) (picture *image.RGBA, width, height float64, err error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, mostTime)
	defer cancel()
	p, err := one.take(ctx)
	if err != nil {
		return nil, 0, 0, err
	}
	defer one.leave()
	stop := context.AfterFunc(ctx, func() { _ = p.Kill() })
	defer func() {
		if stop() {
			_ = p.Close()
		}
	}()
	open, err := p.OpenDocument(&requests.OpenDocument{File: &content})
	switch {
	case errors.Is(err, pdfiumerrors.ErrPassword) || errors.Is(err, pdfiumerrors.ErrSecurity):
		return nil, 0, 0, ErrPassword
	case err != nil:
		return nil, 0, 0, cmp.Or(ctx.Err(), ErrBroken)
	}
	page := requests.Page{ByIndex: &requests.PageByIndex{Document: open.Document, Index: nr - 1}}
	size, err := p.GetPageSize(&requests.GetPageSize{Page: page})
	if err != nil {
		return nil, 0, 0, cmp.Or(ctx.Err(), err)
	}
	dpi := int(min(forReading, 72*math.Sqrt(mostPixels/(size.Width*size.Height))))
	if dpi < 1 { // it says that it is larger than a house
		return nil, 0, 0, ErrBroken
	}
	r, err := p.RenderPageInDPI(&requests.RenderPageInDPI{Page: page, DPI: dpi, RenderFlags: enums.FPDF_RENDER_FLAG_ANNOT})
	if err != nil {
		return nil, 0, 0, cmp.Or(ctx.Err(), err)
	}
	defer r.CleanupFunc()
	in, ok := r.Result.RenderedImage.(*image.RGBA)
	if !ok || in.Rect.Empty() {
		return nil, 0, 0, errors.New("the page has no picture")
	}
	return &image.RGBA{Pix: bytes.Clone(in.Pix), Stride: in.Stride, Rect: in.Rect}, size.Width, size.Height, nil
}

// Letter is one that was read from the picture of a line, and where along the line it stands. A space is one too.
type Letter struct {
	Is          rune
	Left, Right float64
}

// Parts of the size of the letters.
const (
	between = 0.3 // a space is at least as wide
	farOff  = 1.0 // no letter is as wide, so there is a space, also when nobody said so
)

// Line puts the letters of a line together, which come as they stand on the paper, from left to right. The words come in
// the order in which they are read.
func Line(letters []Letter, base, size float64) []Word {
	all := make([]letter, 0, len(letters))
	for i, l := range letters {
		one := letter{nr: i, is: l.Is, left: l.Left, right: l.Right, base: base, size: size, seen: true}
		if unicode.Is(unicode.Mn, l.Is) { // it stands over the letter that comes after it on the paper
			for _, next := range letters[i+1:] {
				if !unicode.Is(unicode.Mn, next.Is) {
					one.left, one.right = next.Left, next.Right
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
		if l := &all[i]; unicode.IsSpace(l.is) || unicode.Is(unicode.Mn, l.is) {
			continue
		}
		if last >= 0 {
			a, b := &all[last], &all[i]
			middle, half := (a.right+b.left)/2, 0.0
			for _, l := range all[last+1 : i] {
				if unicode.IsSpace(l.is) {
					half = max(b.left-a.right, between*size) / 2
				}
			}
			if half == 0 && b.left-a.right > farOff*size {
				half = (b.left - a.right) / 2
				spaces = append(spaces, i)
			}
			a.right, b.left = max(middle-half, a.left), middle+half
			b.right = max(b.right, b.left)
		}
		last = i
	}
	for i := range all {
		l := &all[i]
		l.at, l.box = [2]float64{l.left, base}, image4{l.left, base - size, l.right, base}
	}
	for _, i := range slices.Backward(spaces) {
		all = slices.Insert(all, i, letter{is: ' ', base: base, size: size})
	}
	out, _ := words(all)
	return out
}
