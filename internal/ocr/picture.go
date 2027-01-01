package ocr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg" // the formats that Decode takes
	_ "image/png"
)

const (
	mostPixels = 80e6  // of a picture; a photo of a phone has 12 to 50 million
	mostRoom   = 500e6 // bytes that it may take while it is opened. As much is free when a reader is made ready
	paper      = 842   // points: the longer side of a sheet of A4, for a picture says no size
)

// ErrLarge is a picture that has too many points.
var ErrLarge = errors.New("the picture is too large")

// Decode opens the picture of a page, turned as its camera says, and says how large the page is when it is a sheet of A4.
func Decode(content []byte) (page *image.RGBA, width, height float64, err error) {
	is, _, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return nil, 0, 0, err
	}
	points := float64(is.Width) * float64(is.Height)
	if is.Width < 1 || is.Height < 1 || points > mostPixels || points*(4+each(is.ColorModel, content)) > mostRoom {
		return nil, 0, 0, ErrLarge
	}
	in, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return nil, 0, 0, err
	}
	page = turned(in, orientation(content))
	w, h := float64(page.Rect.Dx()), float64(page.Rect.Dy())
	scale := paper / max(w, h)
	return page, w * scale, h * scale, nil
}

// each is how many bytes a point of a picture takes while it is opened.
func each(kind color.Model, content []byte) float64 {
	switch kind {
	case color.GrayModel:
		return progressive(content, 1)
	case color.Gray16Model:
		return 2
	case color.RGBA64Model, color.NRGBA64Model:
		return 8
	case color.YCbCrModel:
		return progressive(content, 3)
	case color.CMYKModel:
		return progressive(content, 4)
	case color.RGBAModel, color.NRGBAModel:
		return 4
	}
	return 1 // it has a list of its colours
}

// progressive is that of a JPEG with so many colours. One that comes sharper and sharper is kept in numbers of four bytes until its end.
func progressive(content []byte, colours float64) float64 {
	is := false
	parts(content, func(kind byte, _ []byte) bool {
		is = is || kind == 0xc2
		return !is
	})
	if is {
		return colours * 5
	}
	return colours
}

// turned is a picture on white paper, turned as its camera says: 3 is upside down, 6 and 8 lie on a side. The mirrored ones no camera makes.
// It is done in strips, so that a large one is not there twice.
func turned(in image.Image, orientation int) *image.RGBA {
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	to := func(x, y int) (int, int) { return x, y }
	switch orientation {
	case 3:
		to = func(x, y int) (int, int) { return w - 1 - x, h - 1 - y }
	case 6:
		out = image.NewRGBA(image.Rect(0, 0, h, w))
		to = func(x, y int) (int, int) { return h - 1 - y, x }
	case 8:
		out = image.NewRGBA(image.Rect(0, 0, h, w))
		to = func(x, y int) (int, int) { return y, w - 1 - x }
	}
	strip := image.NewRGBA(image.Rect(0, 0, w, min(h, 64)))
	for top := 0; top < h; top += strip.Rect.Dy() {
		draw.Draw(strip, strip.Rect, image.White, image.Point{}, draw.Src) // under what one can see through
		draw.Draw(strip, strip.Rect, in, in.Bounds().Min.Add(image.Pt(0, top)), draw.Over)
		for y := range min(strip.Rect.Dy(), h-top) {
			for x := range w {
				tx, ty := to(x, top+y)
				copy(out.Pix[out.PixOffset(tx, ty):], strip.Pix[strip.PixOffset(x, y):][:4])
			}
		}
	}
	return out
}

// parts gives what stands in a JPEG before the picture begins, as long as somebody wants it.
func parts(content []byte, each func(kind byte, part []byte) (more bool)) {
	if len(content) < 4 || content[0] != 0xff || content[1] != 0xd8 {
		return
	}
	for at := 2; at+4 <= len(content) && content[at] == 0xff; {
		if content[at+1] == 0xff { // it may be written more than once
			at++
			continue
		}
		size := int(binary.BigEndian.Uint16(content[at+2:]))
		end := at + 2 + size
		if content[at+1] == 0xda || size < 2 || end > len(content) || !each(content[at+1], content[at+4:end]) {
			return
		}
		at = end
	}
}

// orientation is what a camera has written into its JPEG about how it was held, 1 when it says nothing.
func orientation(content []byte) int {
	is := 1
	parts(content, func(kind byte, part []byte) bool {
		exif, has := bytes.CutPrefix(part, []byte("Exif\x00\x00"))
		if kind != 0xe1 || !has || len(exif) < 8 {
			return true
		}
		var order binary.ByteOrder = binary.BigEndian
		if exif[0] == 'I' {
			order = binary.LittleEndian
		}
		first := int64(order.Uint32(exif[4:]))
		if first+2 > int64(len(exif)) {
			return false
		}
		list := exif[first:]
		for i := range int(order.Uint16(list)) {
			entry := 2 + 12*i
			if entry+12 > len(list) {
				break
			}
			if order.Uint16(list[entry:]) == 0x0112 {
				is = int(order.Uint16(list[entry+8:]))
				break
			}
		}
		return false
	})
	return is
}
