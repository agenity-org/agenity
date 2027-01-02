// Package pdf is what Agenity knows about PDF files: what stands on a page, and how letters that lie on paper become words in
// the order in which they are read. Who opens the files is a connector (docs/adr/0099): a tool of the image in connectors/, or
// one elsewhere.
package pdf

import (
	"context"
	"errors"
	"image"

	"github.com/agenity-org/agenity/internal/builtin"
)

// Tool reads PDF files.
type Tool interface {
	// Read gives the pages of a file one after the other. pages is how many it has: when time is up, not all of them were
	// given. title is what the file calls itself, which is often no title at all.
	Read(ctx context.Context, content []byte, each func(Page)) (title string, pages int, err error)
	// Draw gives the picture of one page, as large as it is needed to read letters from it, and how large the page is.
	Draw(ctx context.Context, content []byte, nr int) (picture *image.RGBA, width, height float64, err error)
}

// Why a file is not read. Any other error is one of the tool.
var (
	ErrPassword = errors.New("it is locked with a password")
	ErrBroken   = errors.New("it is damaged")
)

// Built are the tools that are part of the image. They run in a process of their own, which has an end for memory and time.
var Built builtin.Tools[Tool]

// Reader is a tool with the connector that brings it.
type Reader struct {
	ID   string // of the connector
	Name string // as a person reads it
	Tool Tool
	// Built is one of the image. It runs in the process that takes documents apart, and one elsewhere is asked from here.
	Built bool
}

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
