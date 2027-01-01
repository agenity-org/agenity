package mcpserver

import "github.com/agenity-org/agenity/internal/limits"

// The limits as they are shipped, by which these tests count.
var (
	asShipped    = limits.Reads(nil).In("")
	mostShort    = asShipped(limits.ShortWords)
	mostToItself = asShipped(limits.ToItself)
	mostToAndFro = asShipped(limits.ToAndFro)
	mostOnPage   = asShipped(limits.FirstPage) - frameOfPage
)
