// Package style has the colours of what the commands print in a terminal.
package style

// Color is a colour as 0xRRGGBB.
type Color uint32

// The values are those of docs/DESIGN-SYSTEM.md, section 2. The page has its own,
// in web/src/lib/look.js.
const (
	Primary       Color = 0xFFFFFF // white: text to read
	Ambient       Color = 0x5F9EA0 // cadetblue: text of less weight
	Title         Color = 0x00FFFF // aqua
	TitleRule     Color = 0x87CEFA // lightskyblue: the line under a title
	IssueRef      Color = 0x4682B4 // steelblue: a command or an address
	BandTrusted   Color = 0xADFF2F // greenyellow: good
	BandConcerned Color = 0xFF8C00 // darkorange: take care
	BandCrisis    Color = 0xFF4500 // orangered: bad
)
