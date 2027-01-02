package codemap

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/agenity-org/agenity/internal/builtin"
)

// Tool draws a map of code and answers questions about it. It keeps nothing between two calls but what it leaves in Drawing.Work.
type Tool interface {
	// Version is another text when another release of the tool draws. The error says why it cannot work here.
	Version() (string, error)
	// ToDraw and ToAnswer are how much memory it takes beside the agents at most: for so many files, all anew or only what changed, and
	// for a question about a map of this size.
	ToDraw(files int, anew bool) int64
	ToAnswer(size int64) int64
	// Draw makes the map of a folder. The error is NoCode when nothing there is code to this tool.
	Draw(ctx context.Context, d Drawing) error
	// Explain says what a thing in the code is and what it belongs to, and Path how two of them belong together. file is a map that Draw
	// has made. That a name is not there, or there more than once, is an answer and no error.
	Explain(ctx context.Context, file, node string) (string, error)
	Path(ctx context.Context, file, from, to string) (string, error)
}

// Drawing is what a tool gets to draw.
type Drawing struct {
	Source string // a copy of the code alone, without a link, which is gone afterwards
	Files  int    // that are in it
	Map    string // where the tool puts the map, a file of its own form that is not there yet
	// Work is a folder that the tool finds again the next time for this source. Anew: what it drew from before counts no more.
	Work string
	Anew bool
	// Far hears how many files are read, of how many. Nobody has to call it.
	Far func(read, of int)
}

// NoCode says that there is nothing to draw.
var NoCode = errors.New("there is no code in this folder that a map can be made of") //nolint:staticcheck // it is an answer, not a fault

// Drawer is a tool with the connector that brings it.
type Drawer struct {
	ID   string // of the connector
	Name string // as a person reads it
	Tool Tool
}

// Built are the tools that are part of the image.
var Built builtin.Tools[Tool]

// Drawn are the maps of one tool: what another one has drawn is never asked.
type Drawn struct {
	*Maps
	Drawer
}

// By are the maps that this tool makes.
func (m *Maps) By(d Drawer) *Drawn { return &Drawn{m, d} }

func (c *Drawn) folder(repoPath string) string {
	return filepath.Join(c.StateDir, "graphs", nameOf(repoPath)+"-"+c.ID)
}
