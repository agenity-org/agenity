package pdfium

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"image"
	"math"

	"github.com/klippa-app/go-pdfium/enums"
	pdfiumerrors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/requests"

	"github.com/agenity-org/agenity/internal/pdf"
)

const forReading = 200 // points in an inch: letters of a contract are 28 points high then

func (reader) Draw(ctx context.Context, content []byte, nr int) (picture *image.RGBA, width, height float64, err error) {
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
		return nil, 0, 0, pdf.ErrPassword
	case err != nil:
		return nil, 0, 0, cmp.Or(ctx.Err(), pdf.ErrBroken)
	}
	page := requests.Page{ByIndex: &requests.PageByIndex{Document: open.Document, Index: nr - 1}}
	size, err := p.GetPageSize(&requests.GetPageSize{Page: page})
	if err != nil {
		return nil, 0, 0, cmp.Or(ctx.Err(), err)
	}
	dpi := int(min(forReading, 72*math.Sqrt(mostPixels/(size.Width*size.Height))))
	if dpi < 1 { // it says that it is larger than a house
		return nil, 0, 0, pdf.ErrBroken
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
