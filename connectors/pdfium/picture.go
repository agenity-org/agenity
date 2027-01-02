package pdfium

import (
	"image"
	"math"
	"regexp"

	"github.com/agenity-org/agenity/internal/pdf"
)

var boldNames = regexp.MustCompile(`(?i)bold|black|heavy|[-, ](demi|bd)|-medi(ital)?$|^([a-z]{6}\+)?(cm|sf|ec|lm)[a-z]*bx`)

func isBold(name string, flags int) bool { return flags&(1<<18) != 0 || boldNames.MatchString(name) }

// picture is a page as it is drawn, with so many pixels for a point.
type picture struct {
	*image.RGBA
	scale float64
}

// part are the pixels under a letter.
func (p picture) part(l pdf.Letter) image.Rectangle {
	b := l.Box
	r := image.Rect(int(math.Floor(b.Left*p.scale)), int(math.Floor(b.Top*p.scale)), int(math.Ceil(b.Right*p.scale)), int(math.Ceil(b.Bottom*p.scale)))
	return r.Intersect(p.Rect)
}

const visible = 24 // of 255: a person notices this difference between two colours

func apart(a, b []uint8) bool {
	for i := range 3 {
		if d := int(a[i]) - int(b[i]); d >= visible || d <= -visible {
			return true
		}
	}
	return false
}

// changed says whether the page looks another way with a letter than without it.
func changed(with, without picture, l pdf.Letter) bool {
	r := with.part(l)
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if i := with.PixOffset(x, y); apart(with.Pix[i:i+3], without.Pix[i:i+3]) {
				n++
			}
		}
	}
	return n > 0 && n*25 >= r.Dx()*r.Dy()
}

// busy says whether something is drawn where a letter stands.
func (p picture) busy(l pdf.Letter) bool {
	r := p.part(l)
	if r.Empty() {
		return false
	}
	first := p.PixOffset(r.Min.X, r.Min.Y)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if i := p.PixOffset(x, y); apart(p.Pix[i:i+3], p.Pix[first:first+3]) {
				return true
			}
		}
	}
	return false
}

// drawn is the part of a picture that has another colour than its paper.
func (p picture) drawn() float64 {
	const step = 2
	count := map[[3]uint8]int{}
	var paper [3]uint8
	all := 0
	for y := p.Rect.Min.Y; y < p.Rect.Max.Y; y += step {
		for x := p.Rect.Min.X; x < p.Rect.Max.X; x += step {
			i := p.PixOffset(x, y)
			c := [3]uint8{p.Pix[i] >> 4, p.Pix[i+1] >> 4, p.Pix[i+2] >> 4}
			count[c]++
			all++
			if count[c] > count[paper] {
				paper = c
			}
		}
	}
	return 1 - float64(count[paper])/float64(max(all, 1))
}
