package ocr

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"slices"
	"testing"
)

func TestDecode(t *testing.T) {
	// A sheet with one dark corner, at the top on the left.
	in := image.NewNRGBA(image.Rect(0, 0, 32, 64))
	for y := range 64 {
		for x := range 32 {
			in.SetNRGBA(x, y, color.NRGBA{A: 0}) // nothing there: white paper, and no black one
			if x < 16 && y < 16 {
				in.SetNRGBA(x, y, color.NRGBA{A: 255})
			}
		}
	}
	white := image.NewNRGBA(in.Rect)
	for i := range white.Pix {
		white.Pix[i] = 255
		if in.Pix[i/4*4+3] != 0 && i%4 != 3 {
			white.Pix[i] = 0
		}
	}
	var asPNG, asJPEG bytes.Buffer
	if err := errors.Join(png.Encode(&asPNG, in), jpeg.Encode(&asJPEG, white, &jpeg.Options{Quality: 100})); err != nil {
		t.Fatal(err)
	}
	// held gives it what a camera writes about how it was held.
	held := func(order binary.AppendByteOrder, nr uint16) []byte {
		exif := []byte("Exif\x00\x00II")
		if order.String() == "BigEndian" {
			exif = []byte("Exif\x00\x00MM")
		}
		exif = order.AppendUint16(exif, 42)
		exif = order.AppendUint32(exif, 8)
		exif = order.AppendUint16(exif, 2)
		for _, e := range [][2]uint16{{0x0100, 5}, {0x0112, nr}} {
			exif = order.AppendUint16(exif, e[0])
			exif = order.AppendUint16(exif, 3)
			exif = order.AppendUint32(exif, 1)
			exif = order.AppendUint16(exif, e[1])
			exif = order.AppendUint16(exif, 0)
		}
		out := append([]byte{0xff, 0xd8, 0xff, 0xe0, 0, 4, 1, 2, 0xff, 0xe1}, binary.BigEndian.AppendUint16(nil, uint16(len(exif)+2))...)
		return append(append(out, exif...), asJPEG.Bytes()[2:]...)
	}
	for name, is := range map[string]struct {
		content []byte
		corner  image.Point // where the dark one is then
		wide    bool
	}{
		"PNG":          {asPNG.Bytes(), image.Pt(2, 2), false},
		"JPEG":         {asJPEG.Bytes(), image.Pt(2, 2), false},
		"held 1":       {held(binary.LittleEndian, 1), image.Pt(2, 2), false},
		"held 3":       {held(binary.LittleEndian, 3), image.Pt(29, 61), false},
		"held 6":       {held(binary.BigEndian, 6), image.Pt(61, 2), true},
		"held 8":       {held(binary.LittleEndian, 8), image.Pt(2, 29), true},
		"held somehow": {held(binary.LittleEndian, 77), image.Pt(2, 2), false},
	} {
		page, width, height, err := Decode(is.content)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if wide := page.Rect.Dx() > page.Rect.Dy(); wide != is.wide || max(width, height) != paper || (width > height) != wide || min(width, height) != paper/2 {
			t.Errorf("%s: %v, %g x %g", name, page.Rect, width, height)
		}
		dark := 0
		for y := range page.Rect.Dy() {
			for x := range page.Rect.Dx() {
				if page.RGBAAt(x, y).R < 128 {
					dark++
				}
			}
		}
		if page.RGBAAt(is.corner.X, is.corner.Y).R > 30 || dark != 256 {
			t.Errorf("%s: the corner is elsewhere, %d points are dark", name, dark)
		}
	}
	large := slices.Clone(asPNG.Bytes())
	binary.BigEndian.PutUint32(large[16:], 60_000)
	binary.BigEndian.PutUint32(large[20:], 60_000)
	// The sum of that part of the file has to be right, else it is only broken.
	binary.BigEndian.PutUint32(large[29:], crc32.ChecksumIEEE(large[12:29]))
	if _, _, _, err := Decode(large); !errors.Is(err, ErrLarge) {
		t.Errorf("a large one: %v", err)
	}
	// What it takes to open one counts, and not only how many points it has. These are cut off: one that is opened is broken.
	of := func(side int, bits, kind byte) []byte {
		b := slices.Clone(asPNG.Bytes()[:60])
		binary.BigEndian.PutUint32(b[16:], uint32(side))
		binary.BigEndian.PutUint32(b[20:], uint32(side))
		b[24], b[25] = bits, kind
		binary.BigEndian.PutUint32(b[29:], crc32.ChecksumIEEE(b[12:29]))
		return b
	}
	photo := func(side uint16, kind byte) []byte {
		b := append([]byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00\xff"), kind, 0, 17, 8)
		b = binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint16(b, side), side)
		return append(b, 3, 1, 0x11, 0, 2, 0x11, 0, 3, 0x11, 0)
	}
	for name, is := range map[string]struct {
		content []byte
		large   bool
	}{
		"8,900 points in 16 bits":     {of(8900, 16, 6), true},
		"6,000 points in 16 bits":     {of(6000, 16, 6), false},
		"8,900 points in grey":        {of(8900, 8, 0), false},
		"7,000 points of a phone":     {photo(7000, 0xc0), false}, // 50 million
		"the same, sharper each time": {photo(7000, 0xc2), true},
		"4,900 of those":              {photo(4900, 0xc2), false},
	} {
		if _, _, _, err := Decode(is.content); err == nil || errors.Is(err, ErrLarge) != is.large {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, bad := range [][]byte{nil, []byte("no picture"), asPNG.Bytes()[:60]} {
		if _, _, _, err := Decode(bad); err == nil {
			t.Errorf("%q is a picture", bad)
		}
	}
	for n := range 70 { // cut off anywhere
		orientation(held(binary.LittleEndian, 6)[:n])
	}
}
