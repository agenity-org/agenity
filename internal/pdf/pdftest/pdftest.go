// Package pdftest makes small PDF files for tests, in which it is known what stands where and what nobody sees.
package pdftest

import (
	"bytes"
	"crypto/md5"
	"crypto/rc4"
	"encoding/binary"
	"fmt"
	"strings"
)

// The size of a page, in points.
const (
	Width  = 595
	Height = 842
)

// Page is one page. Content is what the functions below give, one after the other.
type Page struct {
	Content string
	Notes   []string // comments that somebody has put there
	Field   string   // what somebody has filled into a form, 400 points from the top
	Turn    int      // degrees by which it is shown turned
}

// Text is a line of text that begins here, measured from the top left corner.
func Text(left, base, size float64, text string) string { return line("F1", left, base, size, text) }

// Bold is the same in bold letters.
func Bold(left, base, size float64, text string) string { return line("F2", left, base, size, text) }

func line(font string, left, base, size float64, text string) string {
	return fmt.Sprintf("BT /%s %g Tf %g %g Td (%s) Tj ET\n", font, size, left, Height-base, escaped(text))
}

// Drawn is a line of signs that a person sees, and of which the file does not say which letters they are. Some programs
// write so, and some companies do it so that nobody copies the text.
func Drawn(left, base, size float64, text string) string {
	var b strings.Builder
	for _, word := range strings.Fields(text) {
		fmt.Fprintf(&b, "BT /F3 %g Tf %g %g Td <", size, left, Height-base)
		for _, r := range word {
			fmt.Fprintf(&b, "%04x", r-29) // its number in the font
		}
		b.WriteString("> Tj ET\n")
		left += 0.6 * size * float64(len(word)+1)
	}
	return b.String()
}

// Unseen is a line that is written and not drawn, as a scanner lays it over its picture.
func Unseen(left, base, size float64, text string) string {
	return "3 Tr\n" + Text(left, base, size, text) + "0 Tr\n"
}

// White is a line in the colour of the paper.
func White(left, base, size float64, text string) string {
	return "1 g\n" + Text(left, base, size, text) + "0 g\n"
}

// Box is a grey area. What was written there before is under it.
func Box(left, top, width, height float64) string {
	return fmt.Sprintf("0.8 g %g %g %g %g re f 0 g\n", left, Height-top-height, width, height)
}

// Picture is one.
func Picture(left, top, width, height float64) string {
	return fmt.Sprintf("q %g 0 0 %g %g %g cm /P1 Do Q\n", width, height, left, Height-top-height)
}

func escaped(text string) string {
	var b strings.Builder
	for _, r := range text { // as WinAnsi writes it
		switch {
		case r == '(' || r == ')' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x80:
			b.WriteRune(r)
		default:
			fmt.Fprintf(&b, "\\%03o", byte(r))
		}
	}
	return b.String()
}

// Lock says how a file is locked: Password is asked of whoever opens it. Without one it opens, and only asks programs
// not to print or copy.
type Lock struct{ Password string }

// File is a PDF with these pages. title is what it calls itself.
func File(title string, lock *Lock, pages ...Page) []byte {
	const id = "0123456789abcdef"
	var key []byte
	locked := ""
	if lock != nil {
		owner := md5.Sum(pad("owner"))
		o := crypt(owner[:5], pad(lock.Password))
		about := append(append(pad(lock.Password), o...), 0xc0, 0xff, 0xff, 0xff) // nothing is allowed: -64
		sum := md5.Sum(append(about, id...))
		key = sum[:5]
		locked = fmt.Sprintf("<< /Filter /Standard /V 1 /R 2 /P -64 /O <%x> /U <%x> >>", o, crypt(key, pad("")))
	}

	var out bytes.Buffer
	var at []int
	out.WriteString("%PDF-1.7\n")
	add := func(body string) {
		at = append(at, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(at), body)
	}
	// What stands in an object is locked with its number.
	hide := func(text string) string {
		if key == nil {
			return text
		}
		nr := binary.LittleEndian.AppendUint32(nil, uint32(len(at)+1))
		sum := md5.Sum(append(append([]byte{}, key...), nr[0], nr[1], nr[2], 0, 0))
		return string(crypt(sum[:10], []byte(text)))
	}
	text := func(t string) string { return fmt.Sprintf("<%x>", hide(t)) }
	stream := func(about, content string) string {
		return fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", about, len(content), hide(content))
	}

	const first, each = 7, 4 // the number of the first page, and how many objects a page has
	var kids []string
	for i := range pages {
		kids = append(kids, fmt.Sprintf("%d 0 R", first+each*i))
	}
	add("<< /Type /Catalog /Pages 2 0 R /AcroForm << /Fields [] /DR << /Font << /F1 3 0 R >> >> >> >>")
	add(fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", len(pages), strings.Join(kids, " ")))
	add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	var grey strings.Builder
	for i := range 150 * 210 {
		grey.WriteByte(byte(40 + i*53%160))
	}
	add(stream("/Type /XObject /Subtype /Image /Width 150 /Height 210 /ColorSpace /DeviceGray /BitsPerComponent 8", grey.String()))
	add("<< /Title " + text(title) + " >>")
	for i, p := range pages {
		nr := first + each*i
		drawn := ""
		if strings.Contains(p.Content, "/F3 ") {
			drawn = " /F3 << /Type /Font /Subtype /Type0 /BaseFont /Helvetica /Encoding /Identity-H /DescendantFonts [<< /Type /Font /Subtype /CIDFontType2 /BaseFont /Helvetica /DW 600 /CIDSystemInfo << /Registry (Adobe) /Ordering (Identity) /Supplement 0 >> >>] >>"
		}
		add(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d] /Rotate %d /Contents %d 0 R /Annots %d 0 R /Resources << /Font << /F1 3 0 R /F2 4 0 R%s >> /XObject << /P1 5 0 R >> >> >>",
			Width, Height, p.Turn, nr+1, nr+2, drawn))
		add(stream("", p.Content))
		var annotations []string
		for _, note := range p.Notes {
			annotations = append(annotations, "<< /Type /Annot /Subtype /Text /Rect [20 20 40 40] /Contents "+text(note)+" >>")
		}
		if p.Field != "" {
			annotations = append(annotations, fmt.Sprintf("<< /Type /Annot /Subtype /Widget /FT /Tx /F 4 /T %s /V %s /Rect [72 %d 372 %d] /DA %s /AP << /N %d 0 R >> >>",
				text("field"), text(p.Field), Height-405, Height-385, text("/F1 12 Tf 0 g"), nr+3))
		}
		add("[" + strings.Join(annotations, " ") + "]")
		add(stream("/Type /XObject /Subtype /Form /BBox [0 0 300 20] /Resources << /Font << /F1 3 0 R >> >>", "BT /F1 12 Tf 2 5 Td ("+escaped(p.Field)+") Tj ET"))
	}
	about := ""
	if key != nil {
		at = append(at, out.Len())
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", len(at), locked)
		about = fmt.Sprintf("/Encrypt %d 0 R ", len(at))
	}
	begin := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(at)+1)
	for _, a := range at {
		fmt.Fprintf(&out, "%010d 00000 n \n", a)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R /Info 6 0 R /ID [<%x> <%x>] %s>>\nstartxref\n%d\n%%%%EOF\n", len(at)+1, id, id, about, begin)
	return out.Bytes()
}

// pad is a password in the length that PDF wants.
func pad(password string) []byte {
	const rest = "\x28\xBF\x4E\x5E\x4E\x75\x8A\x41\x64\x00\x4E\x56\xFF\xFA\x01\x08\x2E\x2E\x00\xB6\xD0\x68\x3E\x80\x2F\x0C\xA9\xFE\x64\x53\x69\x7A"
	return []byte((password + rest)[:32])
}

func crypt(key, text []byte) []byte {
	c, err := rc4.NewCipher(key)
	if err != nil {
		panic(err)
	}
	out := make([]byte, len(text))
	c.XORKeyStream(out, text)
	return out
}
