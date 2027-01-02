package sources

import "context"

// gate is a source at which a person has signed in, as long as its connector is there and switched on. It is asked at each question: while it is
// switched off nothing goes there, nobody opens what was read, and all of it stays as it is.
type gate struct {
	on func() bool
	at Source // nil when Agenity does not know this kind any more
}

var errOff = &Trouble{State: Off}

func (g gate) Changes(ctx context.Context, drive string, folders []string, mark string) (*Changes, error) {
	if !g.on() {
		return nil, errOff
	}
	return g.at.Changes(ctx, drive, folders, mark)
}

func (g gate) Open(ctx context.Context, r Ref, most int64) ([]byte, error) {
	if !g.on() {
		return nil, errOff
	}
	return g.at.Open(ctx, r, most)
}

func (g gate) MayRead(ctx context.Context, items []Ref) ([]bool, error) {
	if !g.on() {
		return nil, errOff
	}
	return g.at.MayRead(ctx, items)
}

func (g gate) Drives(ctx context.Context, site string) ([]Drive, error) {
	if !g.on() {
		return nil, errOff
	}
	return g.at.Drives(ctx, site)
}

func (g gate) Folders(ctx context.Context, drive, in string) ([]Folder, error) {
	if !g.on() {
		return nil, errOff
	}
	return g.at.Folders(ctx, drive, in)
}

// Anew is for one that goes by the time, see Look.
func (g gate) Anew() {
	if f, is := g.at.(interface{ Anew() }); is {
		f.Anew()
	}
}
