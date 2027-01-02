// Package ocr is what Agenity knows about pages that are a picture: a scan, or a photo that somebody took of a page. Who reads what
// stands on them is a connector (docs/adr/0099): a tool of the image in connectors/, or one elsewhere. What it says is a reading
// and no copy: letters can be wrong.
package ocr

import (
	"context"
	"errors"
	"image"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/pdf"
	"github.com/agenity-org/agenity/internal/pinned"
)

// Tool reads the pictures of pages.
type Tool interface {
	// Files are what it takes to read and is no part of the program, because it is large and only some need it. The image of an
	// installation has them, and on somebody's computer they come once, when that person wants it. One without an address at its
	// maker is built from its source for a release. None: the tool can read at once.
	Files() []pinned.File
	// Takes is how much memory one reader takes beside the agents.
	Takes() int64
	// Open makes so many readers ready, with the files in a folder. closing gives back what they take.
	Open(ctx context.Context, dir string, many int) (all []Reader, closing func(), err error)
}

// Reader reads one page at a time.
type Reader interface {
	// Read reads a picture. width and height say how large the page is, in the measure that its words shall have. After an error
	// nobody asks this reader again, and the page counts as one that cannot be read. With ErrLater it waits for another time.
	Read(ctx context.Context, page *image.RGBA, width, height float64) (Page, error)
}

// ErrLater is an error that says nothing about the page: who reads it does not answer now.
var ErrLater = errors.New("it is read another time")

// Page is what was read from a picture. Lines that nobody could make out are counted, and not given.
type Page struct {
	Width, Height float64 // as it stands upright
	Words         []pdf.Word
	Dark          int
}

// Built are the tools that are part of the image.
var Built builtin.Tools[Tool]

// By is a tool with the connector that brings it.
type By struct {
	ID   string // of the connector
	Name string // as a person reads it
	Tool Tool
	// Built is one of the image. Its readers stay as long as there are pages, because it takes long to make them ready.
	Built bool
}
