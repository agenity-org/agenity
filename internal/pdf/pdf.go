// Package pdf reads PDF files. PDFium does it, the reader inside Chrome, compiled to WebAssembly: it runs inside Agenity
// and has no right there, no file, no network, no memory but its own (docs/adr/0044).
//
// A PDF draws letters at places and need not say in which order they are read, so each letter is asked for its place.
// Whether a person sees a letter is seen on the page itself: it is drawn once with its letters and once without.
package pdf

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"image"
	"io"
	"math"
	"runtime/debug"
	"sync"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	pdfiumerrors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

const (
	mostMemory = 512 << 20 // bytes that PDFium may take for one file
	mostTime   = 3 * time.Minute
	mostPages  = 3000
	mostPixels = 6e6 // of the picture of a page
	idle       = time.Minute
)

// Why a file is not read.
var (
	ErrPassword = errors.New("it is locked with a password")
	ErrBroken   = errors.New("it is damaged")
)

// Page is what stands on a page.
type Page struct {
	Nr            int // from 1
	Width, Height float64
	Words         []Word  // that a person sees, in the order in which the file draws them
	Hidden        int     // places with words that nobody sees
	Comments      int     // notes that somebody has put on the page
	Pictures      int     // that are more than an ornament
	Drawn         float64 // the part of the page that has something on it when its letters are taken away
	Read          bool    // its words were read from a picture, so they come line by line over the whole page
}

// Word is some letters that stand together. Lengths are points, 72 in an inch, from the top left corner. On a page that
// has text in several directions each is measured as if the page were turned so that it stands upright.
type Word struct {
	Text              string // in the order in which it is read, also from right to left
	Left, Right, Base float64
	Size              float64
	Bold              bool
	Space             bool // there is one before it
	Laid              bool // laid over a picture, unseen: the program of a scanner has read it there
	Turn              int  // degrees
}

// engine is PDFium. To make it ready takes three seconds and 50 MB, so it stays for a minute after its last file.
type engine struct {
	mu   sync.Mutex
	pool pdfium.Pool
	uses int
	off  *time.Timer
}

var one engine

func (e *engine) take(ctx context.Context) (pdfium.Pdfium, error) {
	e.mu.Lock()
	if e.off != nil {
		e.off.Stop()
	}
	if e.pool == nil {
		pool, err := webassembly.Init(webassembly.Config{
			MaxTotal: 2,
			FSConfig: wazero.NewFSConfig(), // without this it is given the whole disk
			Stdout:   io.Discard, Stderr: io.Discard,
			RuntimeConfig: wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling).
				WithMemoryLimitPages(mostMemory >> 16).WithCloseOnContextDone(true),
		})
		if err != nil {
			e.mu.Unlock()
			return nil, err
		}
		e.pool = pool
		debug.FreeOSMemory() // to compile it takes 250 MB that nobody needs any more
	}
	pool := e.pool
	e.uses++
	e.mu.Unlock()
	p, err := pool.GetInstanceWithContext(ctx)
	if err != nil {
		e.leave()
	}
	return p, err
}

func (e *engine) leave() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.uses--; e.uses > 0 {
		return
	}
	e.off = time.AfterFunc(idle, func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.uses == 0 && e.pool != nil {
			_ = e.pool.Close()
			e.pool = nil
		}
	})
}

// file is an open one.
type file struct {
	p   pdfium.Pdfium
	doc references.FPDF_DOCUMENT
}

// Read gives the pages of a file one after the other. pages is how many it has: when time is up, not all of them were
// given. title is what the file calls itself, which is often no title at all.
func Read(ctx context.Context, content []byte, each func(Page)) (title string, pages int, err error) {
	if err := ctx.Err(); err != nil { // nobody waits any more
		return "", 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, mostTime)
	defer cancel()
	p, err := one.take(ctx)
	if err != nil {
		return "", 0, err
	}
	defer one.leave()
	stop := context.AfterFunc(ctx, func() { _ = p.Kill() })
	defer func() {
		if stop() { // else it is gone already
			_ = p.Close()
		}
	}()
	open, err := p.OpenDocument(&requests.OpenDocument{File: &content})
	switch {
	case errors.Is(err, pdfiumerrors.ErrPassword) || errors.Is(err, pdfiumerrors.ErrSecurity):
		return "", 0, ErrPassword
	case err != nil:
		return "", 0, cmp.Or(ctx.Err(), ErrBroken)
	}
	f := file{p, open.Document}
	if m, err := p.FPDF_GetMetaText(&requests.FPDF_GetMetaText{Document: f.doc, Tag: "Title"}); err == nil {
		title = m.Value
	}
	n, err := p.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: f.doc})
	if err != nil || n.PageCount == 0 {
		return "", 0, cmp.Or(ctx.Err(), ErrBroken)
	}
	for nr := 1; nr <= min(n.PageCount, mostPages); nr++ {
		page, err := f.page(nr)
		if ctx.Err() != nil {
			break
		}
		if err != nil { // one page is damaged, the others are not
			page = Page{Nr: nr, Drawn: 1}
		}
		each(page)
	}
	return title, n.PageCount, nil
}

func (f file) page(nr int) (page Page, err error) {
	page.Nr = nr
	open, err := f.p.FPDF_LoadPage(&requests.FPDF_LoadPage{Document: f.doc, Index: nr - 1})
	if err != nil {
		return page, err
	}
	defer func() { _, _ = f.p.FPDF_ClosePage(&requests.FPDF_ClosePage{Page: open.Page}) }()
	ref := requests.Page{ByReference: &open.Page}
	page.Comments = f.comments(ref)
	// What somebody has filled into a form or written over the page becomes a part of it. When that fails, the page is
	// read without it.
	_, _ = f.p.FPDFPage_Flatten(&requests.FPDFPage_Flatten{Page: ref, Usage: requests.FPDFPage_FlattenUsageNormalDisplay})
	size, err := f.p.GetPageSize(&requests.GetPageSize{Page: ref})
	if err != nil {
		return page, err
	}
	page.Width, page.Height = size.Width, size.Height
	on, err := f.places(ref, page)
	if err != nil {
		return page, err
	}
	text, err := f.p.FPDFText_LoadPage(&requests.FPDFText_LoadPage{Page: ref})
	if err != nil {
		return page, err
	}
	defer func() {
		_, _ = f.p.FPDFText_ClosePage(&requests.FPDFText_ClosePage{TextPage: text.TextPage})
	}()
	letters, err := f.letters(text.TextPage, on)
	if err != nil {
		return page, err
	}
	with, err := f.picture(ref, page)
	if err != nil {
		return page, err
	}
	texts, pictures := f.objects(ref, page)
	page.Pictures = pictures
	without := with
	if len(texts) > 0 {
		for _, o := range texts {
			if _, err := f.p.FPDFPageObj_SetIsActive(&requests.FPDFPageObj_SetIsActive{PageObject: o, Active: false}); err != nil {
				return page, err
			}
		}
		if without, err = f.picture(ref, page); err != nil {
			return page, err
		}
	}
	page.Drawn = without.drawn()
	for i := range letters {
		l := &letters[i]
		if l.seen = changed(with, without, *l); !l.seen && !l.blank() && with.busy(*l) {
			l.laid = f.unseen(text.TextPage, l.nr)
		}
	}
	page.Words, page.Hidden = words(letters)
	return page, nil
}

// comments counts the notes on a page.
func (f file) comments(page requests.Page) (n int) {
	all, err := f.p.FPDFPage_GetAnnotCount(&requests.FPDFPage_GetAnnotCount{Page: page})
	if err != nil {
		return 0
	}
	for i := range all.Count {
		a, err := f.p.FPDFPage_GetAnnot(&requests.FPDFPage_GetAnnot{Page: page, Index: i})
		if err != nil {
			continue
		}
		kind, err := f.p.FPDFAnnot_GetSubtype(&requests.FPDFAnnot_GetSubtype{Annotation: a.Annotation})
		switch {
		case err != nil:
		case kind.Subtype == enums.FPDF_ANNOT_SUBTYPE_TEXT:
			n++
		case kind.Subtype >= enums.FPDF_ANNOT_SUBTYPE_LINE && kind.Subtype <= enums.FPDF_ANNOT_SUBTYPE_STRIKEOUT:
			if says, err := f.p.FPDFAnnot_GetStringValue(&requests.FPDFAnnot_GetStringValue{Annotation: a.Annotation, Key: "Contents"}); err == nil && says.Value != "" {
				n++
			}
		}
		_, _ = f.p.FPDFPage_CloseAnnot(&requests.FPDFPage_CloseAnnot{Annotation: a.Annotation})
	}
	return n
}

// objects are the texts of a page, and how many pictures it has. Both can lie in groups.
func (f file) objects(page requests.Page, is Page) (texts []references.FPDF_PAGEOBJECT, pictures int) {
	covered := 0.0
	var look func(o references.FPDF_PAGEOBJECT, deep int)
	look = func(o references.FPDF_PAGEOBJECT, deep int) {
		kind, err := f.p.FPDFPageObj_GetType(&requests.FPDFPageObj_GetType{PageObject: o})
		if err != nil {
			return
		}
		switch kind.Type {
		case enums.FPDF_PAGEOBJ_TEXT:
			texts = append(texts, o)
		case enums.FPDF_PAGEOBJ_IMAGE:
			if b, err := f.p.FPDFPageObj_GetBounds(&requests.FPDFPageObj_GetBounds{PageObject: o}); err == nil {
				if part := float64(b.Right-b.Left) * float64(b.Top-b.Bottom) / (is.Width * is.Height); part > 0.03 || deep > 0 {
					pictures++
					covered += part
				}
			}
		case enums.FPDF_PAGEOBJ_FORM:
			n, err := f.p.FPDFFormObj_CountObjects(&requests.FPDFFormObj_CountObjects{PageObject: o})
			if err != nil || deep > 5 {
				return
			}
			for i := range n.Count {
				if in, err := f.p.FPDFFormObj_GetObject(&requests.FPDFFormObj_GetObject{PageObject: o, Index: uint64(i)}); err == nil {
					look(in.PageObject, deep+1)
				}
			}
		}
	}
	n, err := f.p.FPDFPage_CountObjects(&requests.FPDFPage_CountObjects{Page: page})
	if err != nil {
		return nil, 0
	}
	for i := range n.Count {
		if o, err := f.p.FPDFPage_GetObject(&requests.FPDFPage_GetObject{Page: page, Index: i}); err == nil {
			look(o.PageObject, 0)
		}
	}
	if covered > 0.6 { // a scanner cuts a page into strips
		pictures = min(pictures, 1)
	}
	return texts, pictures
}

// place turns what the file calls a point into one of the page as a person sees it.
type place struct{ a, b, c, d, e, f float64 }

func (m place) of(x, y float64) (float64, float64) {
	return m.a*x + m.c*y + m.e, m.b*x + m.d*y + m.f
}

// places asks where three points of the page lie. That has in it how it is turned and cut.
func (f file) places(page requests.Page, is Page) (m place, err error) {
	const fine, far = 64, 1000 // PDFium answers in whole numbers
	var at [3][2]float64
	for i, p := range [3][2]float64{{0, 0}, {far, 0}, {0, far}} {
		r, err := f.p.FPDF_PageToDevice(&requests.FPDF_PageToDevice{Page: page, SizeX: int(is.Width * fine), SizeY: int(is.Height * fine), PageX: p[0], PageY: p[1]})
		if err != nil {
			return m, err
		}
		at[i] = [2]float64{float64(r.DeviceX) / fine, float64(r.DeviceY) / fine}
	}
	return place{(at[1][0] - at[0][0]) / far, (at[1][1] - at[0][1]) / far, (at[2][0] - at[0][0]) / far, (at[2][1] - at[0][1]) / far, at[0][0], at[0][1]}, nil
}

// letters asks for all letters of a page.
func (f file) letters(text references.FPDF_TEXTPAGE, on place) (all []letter, err error) {
	n, err := f.p.FPDFText_CountChars(&requests.FPDFText_CountChars{TextPage: text})
	if err != nil {
		return nil, err
	}
	all = make([]letter, 0, n.Count)
	for i := range n.Count {
		u, err := f.p.FPDFText_GetUnicode(&requests.FPDFText_GetUnicode{TextPage: text, Index: i})
		if err != nil {
			return nil, err
		}
		l := letter{nr: i, is: rune(u.Unicode)}
		if g, err := f.p.FPDFText_IsGenerated(&requests.FPDFText_IsGenerated{TextPage: text, Index: i}); err == nil && g.IsGenerated {
			l.made = true
			all = append(all, l)
			continue
		}
		if h, err := f.p.FPDFText_IsHyphen(&requests.FPDFText_IsHyphen{TextPage: text, Index: i}); err == nil && h.IsHyphen {
			l.is = '-' // PDFium has another sign there
		}
		if e, err := f.p.FPDFText_HasUnicodeMapError(&requests.FPDFText_HasUnicodeMapError{TextPage: text, Index: i}); err == nil && e.HasUnicodeMapError {
			l.is = unknown
		}
		origin, err := f.p.FPDFText_GetCharOrigin(&requests.FPDFText_GetCharOrigin{TextPage: text, Index: i})
		if err != nil {
			continue
		}
		tight, err := f.p.FPDFText_GetCharBox(&requests.FPDFText_GetCharBox{TextPage: text, Index: i})
		if err != nil {
			continue
		}
		l.box = on.box(tight.Left, tight.Bottom, tight.Right, tight.Top)
		wide := l.box
		if b, err := f.p.FPDFText_GetLooseCharBox(&requests.FPDFText_GetLooseCharBox{TextPage: text, Index: i}); err == nil {
			wide = on.box(float64(b.Rect.Left), float64(b.Rect.Bottom), float64(b.Rect.Right), float64(b.Rect.Top))
		}
		size, direction, height := 0.0, 0.0, 1.0
		if s, err := f.p.FPDFText_GetFontSize(&requests.FPDFText_GetFontSize{TextPage: text, Index: i}); err == nil {
			size = s.FontSize
		}
		if m, err := f.p.FPDFText_GetMatrix(&requests.FPDFText_GetMatrix{TextPage: text, Index: i}); err == nil {
			a, b, c, d := float64(m.Matrix.A), float64(m.Matrix.B), float64(m.Matrix.C), float64(m.Matrix.D)
			direction = math.Atan2(on.b*a+on.d*b, on.a*a+on.c*b)
			height = math.Hypot(on.a*c+on.c*d, on.b*c+on.d*d)
		}
		l.size = size * height
		if font, err := f.p.FPDFText_GetFontInfo(&requests.FPDFText_GetFontInfo{TextPage: text, Index: i}); err == nil {
			l.bold = isBold(font.FontName, font.Flags)
		}
		x, y := on.of(origin.X, origin.Y)
		l.stand(x, y, wide, direction)
		all = append(all, l)
	}
	return all, nil
}

func (m place) box(left, bottom, right, top float64) image4 {
	x1, y1 := m.of(left, bottom)
	x2, y2 := m.of(right, top)
	return image4{min(x1, x2), min(y1, y2), max(x1, x2), max(y1, y2)}
}

// unseen says whether a letter is written without being drawn. That is how a scanner lays its text over the picture.
func (f file) unseen(text references.FPDF_TEXTPAGE, nr int) bool {
	o, err := f.p.FPDFText_GetTextObject(&requests.FPDFText_GetTextObject{TextPage: text, Index: nr})
	if err != nil {
		return false
	}
	mode, err := f.p.FPDFTextObj_GetTextRenderMode(&requests.FPDFTextObj_GetTextRenderMode{PageObject: o.TextObject})
	return err == nil && mode.TextRenderMode == enums.FPDF_TEXTRENDERMODE_INVISIBLE
}

// picture draws a page as it is now.
func (f file) picture(page requests.Page, is Page) (picture, error) {
	dpi := int(min(100, 72*math.Sqrt(mostPixels/(is.Width*is.Height))))
	r, err := f.p.RenderPageInDPI(&requests.RenderPageInDPI{Page: page, DPI: max(dpi, 1), RenderFlags: enums.FPDF_RENDER_FLAG_ANNOT})
	if err != nil {
		return picture{}, err
	}
	defer r.CleanupFunc()
	in, ok := r.Result.RenderedImage.(*image.RGBA)
	if !ok || in.Rect.Empty() {
		return picture{}, errors.New("the page has no picture")
	}
	return picture{&image.RGBA{Pix: bytes.Clone(in.Pix), Stride: in.Stride, Rect: in.Rect}, float64(in.Rect.Dx()) / is.Width}, nil
}
