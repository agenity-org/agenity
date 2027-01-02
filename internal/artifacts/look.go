package artifacts

import (
	"bytes"
	"context"
	"encoding/csv"
	"image"
	_ "image/gif" // the three that are read here
	_ "image/jpeg"
	"image/png"
	"path"
	"regexp"
	"strings"
	"sync"
	"unicode"

	"github.com/agenity-org/agenity/internal/memory"
)

// Kind is what a person would call it.
type Kind string

const (
	Page     Kind = "page"
	Picture  Kind = "picture"
	Document Kind = "document"
	Table    Kind = "table"
	Drawing  Kind = "drawing"
)

// Kinds are all of them.
var Kinds = []Kind{Page, Picture, Document, Table, Drawing}

var byEnding = map[string]Kind{
	".html": Page, ".htm": Page,
	".png": Picture, ".jpg": Picture, ".jpeg": Picture, ".gif": Picture, ".webp": Picture, ".avif": Picture,
	".pdf": Document, ".docx": Document, ".odt": Document, ".rtf": Document, ".pptx": Document, ".odp": Document, ".md": Document, ".markdown": Document, ".txt": Document,
	".csv": Table, ".tsv": Table, ".xlsx": Table, ".ods": Table,
	".svg": Drawing, ".drawio": Drawing, ".excalidraw": Drawing, ".mmd": Drawing,
}

// KindOf is the kind of a file by its name, "" for one that is made for no person.
func KindOf(name string) Kind { return byEnding[strings.ToLower(path.Ext(name))] }

// Look is what a small tile shows of a version. It was read here out of the first file, and nothing of it ran.
type Look struct {
	Is      Kind       `json:"is,omitempty"`      // page or drawing: its first file can stand in the frame that runs nothing
	Words   string     `json:"words,omitempty"`   // how its text begins
	Rows    [][]string `json:"rows,omitempty"`    // of a table, the first ones
	Picture bool       `json:"picture,omitempty"` // there is a small picture of it, see Small
	Runs    bool       `json:"runs,omitempty"`    // it is a page with a script, and here none runs
	Empty   bool       `json:"empty,omitempty"`   // it is a page that shows nothing without its script
}

const (
	mostWords  = 280
	mostDrawn  = 1 << 20 // bytes of a file that a tile loads
	mostRows   = 6
	mostCells  = 5
	mostCell   = 40
	smallWide  = 640
	smallHigh  = 400
	mostPixels = 24 << 20 // of a picture that is opened here, about 100 MB of memory
)

var hasScript = regexp.MustCompile(`(?i)<script\b|\son[a-z]+\s*=|\bjavascript:`)

// looks reads a file as far as a tile needs it: its title, and what to show.
func looks(ctx context.Context, by memory.PDFs, kind Kind, name string, content []byte) (title string, l Look, small []byte) {
	switch kind {
	case Picture:
		small = shrinks(content)
		l.Picture = small != nil
	case Table:
		if l.Rows = rows(name, content); l.Rows == nil {
			title, l.Words = memory.Glance(ctx, by, name, content, mostWords)
		}
	case Page:
		title, l.Words = memory.Glance(ctx, by, name, content, mostWords)
		l.Runs = hasScript.Match(content)
		l.Empty = l.Runs && len(l.Words) < 40 && !bytes.Contains(bytes.ToLower(content), []byte("<svg"))
	case Document:
		title, l.Words = memory.Glance(ctx, by, name, content, mostWords)
	}
	if is := KindOf(name); len(content) <= mostDrawn && (is == Page && !l.Empty || strings.HasSuffix(strings.ToLower(name), ".svg")) {
		l.Is = is
	}
	return title, l, small
}

func rows(name string, content []byte) (all [][]string) {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(content[:min(len(content), 64<<10)], []byte("\xef\xbb\xbf"))))
	r.FieldsPerRecord, r.LazyQuotes = -1, true
	switch strings.ToLower(path.Ext(name)) {
	case ".tsv":
		r.Comma = '\t'
	case ".csv":
		if first, _, _ := bytes.Cut(content, []byte("\n")); bytes.Count(first, []byte(";")) > bytes.Count(first, []byte(",")) {
			r.Comma = ';'
		}
	default:
		return nil
	}
	for len(all) < mostRows {
		cells, err := r.Read()
		if err != nil {
			break
		}
		cells = cells[:min(len(cells), mostCells)]
		for i, c := range cells {
			cells[i] = short(plain(c), mostCell)
		}
		all = append(all, cells)
	}
	return all
}

// one at a time: each opens a whole picture
var opening sync.Mutex

// shrinks makes a small picture out of a big one, nil for what is none or is too big to open.
func shrinks(content []byte) []byte {
	is, _, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil || is.Width < 1 || is.Height < 1 || is.Width > mostPixels || is.Height > mostPixels || int64(is.Width)*int64(is.Height) > mostPixels {
		return nil
	}
	opening.Lock()
	defer opening.Unlock()
	big, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return nil
	}
	b := big.Bounds()
	wide, high := b.Dx(), b.Dy()
	if wide > smallWide {
		wide, high = smallWide, max(1, high*smallWide/wide)
	}
	if high > smallHigh { // a long page shows how it begins
		if float64(high)/float64(wide) > 1.5 {
			high = smallHigh
		} else {
			wide, high = max(1, wide*smallHigh/high), smallHigh
		}
	}
	scale := float64(b.Dx()) / float64(wide)
	out := image.NewNRGBA(image.Rect(0, 0, wide, high))
	const each = 4 // looks at 4 times 4 places for one
	for y := range high {
		for x := range wide {
			var sum [4]uint64
			for n := range each * each {
				at := func(i, part int) int { return int((float64(i) + (float64(part)+.5)/each) * scale) }
				r, g, bl, a := big.At(b.Min.X+min(at(x, n%each), b.Dx()-1), b.Min.Y+min(at(y, n/each), b.Dy()-1)).RGBA()
				for i, v := range [4]uint32{r, g, bl, a} {
					sum[i] += uint64(v)
				}
			}
			i := out.PixOffset(x, y)
			if sum[3] > 0 {
				for c := range 3 {
					out.Pix[i+c] = uint8(sum[c] * 255 / sum[3])
				}
				out.Pix[i+3] = uint8(sum[3] / (each * each) >> 8)
			}
		}
	}
	var small bytes.Buffer
	if png.Encode(&small, out) != nil {
		return nil
	}
	return small.Bytes()
}

// SmallOf, LooksOf and Titled are for what lies somewhere else than in the library: with a person, who has it for themselves.
func SmallOf(content []byte) []byte { return shrinks(content) }

func LooksOf(ctx context.Context, by memory.PDFs, kind Kind, name string, content []byte) Look {
	_, l, _ := looks(ctx, by, kind, name, content)
	return l
}

func Titled(words string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(words), "\n")
	if first = short(plain(first), 80); first == "" {
		return "Without a title"
	}
	return first
}

// plain takes out what steers a screen or turns the direction of a line, and makes one line of it.
func plain(text string) string {
	return strings.Join(strings.FieldsFunc(text, func(c rune) bool {
		return unicode.IsSpace(c) || unicode.IsControl(c) || unicode.Is(unicode.Cf, c) && c != '\u200d' && c != '\u200c'
	}), " ")
}

func short(text string, most int) string {
	if letters := []rune(text); len(letters) > most {
		return strings.TrimSpace(string(letters[:most-1])) + "…"
	}
	return text
}

// called makes a title out of the name of a file: "price-list_v2.csv" is "Price list v2".
func called(name string) string {
	name = path.Base(name)
	name = plain(strings.Map(func(c rune) rune {
		if c == '-' || c == '_' {
			return ' '
		}
		return c
	}, strings.TrimSuffix(name, path.Ext(name))))
	letters := []rune(name)
	if len(letters) == 0 {
		return "Without a title"
	}
	letters[0] = unicode.ToUpper(letters[0])
	return string(letters)
}
