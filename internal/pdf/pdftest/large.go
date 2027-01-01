package pdftest

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strings"
)

// Files of a few kilobytes that want more of whoever reads them than there is.

// Lines is a page on which so many of them stand, one on the other.
func Lines(many int) []byte {
	return odd("0 0 595 842", "", squeezed("", "BT /F1 9 Tf 10 400 Td ", "(The flour costs 41 dirhams for each sack) Tj 0 .1 Td (and the seller brings it) Tj 0 -.1 Td ", many/2, "ET"))
}

// Huge is a page of this many points on each side.
func Huge(side int) []byte {
	return odd(fmt.Sprintf("0 0 %d %d", side, side), "", squeezed("", "BT /F1 12 Tf 10 10 Td (flour) Tj ET", "", 0, ""))
}

// Wide is a picture of this many points on each side.
func Wide(side int) []byte {
	return odd("0 0 595 842", "/XObject << /X 6 0 R >>", squeezed("", "q 595 0 0 842 0 0 cm /X Do Q", "", 0, ""),
		squeezed(fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8", side, side), "", "\x00", side*side, ""))
}

// Endless is a page that draws ten things, of which each draws ten others, and so on.
func Endless() []byte {
	const deep = 12
	var things []string
	for i := range deep {
		things = append(things, squeezed(fmt.Sprintf("/Type /XObject /Subtype /Form /BBox [0 0 595 842] /Resources << /XObject << /X %d 0 R >> >>", 7+i), "", "/X Do ", 10, ""))
	}
	things = append(things, squeezed("/Type /XObject /Subtype /Form /BBox [0 0 595 842] /Resources << >>", "0 0 9 9 re f", "", 0, ""))
	return odd("0 0 595 842", "/XObject << /X 6 0 R >>", squeezed("", "/X Do", "", 0, ""), things...)
}

// squeezed is a stream with this in it so many times between a beginning and an end.
func squeezed(about, begin, what string, times int, end string) string {
	var b bytes.Buffer
	z := zlib.NewWriter(&b)
	_, _ = z.Write([]byte(begin))
	const some = 1 << 16
	for part := []byte(strings.Repeat(what, some)); times > 0 && what != ""; times -= some {
		_, _ = z.Write(part[:min(times, some)*len(what)])
	}
	_, _ = z.Write([]byte(end))
	_ = z.Close()
	return fmt.Sprintf("<< %s /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream", about, b.Len(), b.String())
}

// odd is a file with one page. The numbers of more begin with 6.
func odd(box, resources, content string, more ...string) []byte {
	var out bytes.Buffer
	var at []int
	out.WriteString("%PDF-1.7\n")
	for _, body := range append([]string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [" + box + "] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> " + resources + " >> >>",
		content,
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
	}, more...) {
		at = append(at, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(at), body)
	}
	begin := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(at)+1)
	for _, a := range at {
		fmt.Fprintf(&out, "%010d 00000 n \n", a)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(at)+1, begin)
	return out.Bytes()
}
