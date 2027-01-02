package connectors

import (
	"context"
	"fmt"

	"github.com/agenity-org/agenity/internal/webrtcrtc"
)

// WayGift helps two computers to find the way to each other. All that are switched on are asked at once, and each answer is a way more to
// try, so nobody chooses between them.
type WayGift struct{}

func (*WayGift) check(address string) error {
	plain := address
	if at := inBraces.FindStringIndex(plain); at != nil && at[0] == 0 {
		plain = "stun:" + plain
	}
	if webrtcrtc.HostOf(inBraces.ReplaceAllString(plain, "1")) == "" {
		return fmt.Errorf("%q is no address of a STUN server. Write it like stun:stun.example.org:3478", address)
	}
	return nil
}

// host is that of the server, and what a person has still to type where nobody has.
func (*WayGift) host(address string, values map[string]string) string {
	at, err := fill(address, values)
	if err != nil {
		return inBraces.FindString(address)
	}
	return webrtcrtc.HostOf(at)
}

// Ways are the servers that this Agenity asks.
func (s *Shelf) Ways() (all []string) {
	for _, it := range s.All() {
		for _, g := range it.Gives {
			if g.Way == nil || !it.Is(g) {
				continue
			}
			if at, err := fill(g.Address, it.Values); err == nil && webrtcrtc.HostOf(at) != "" {
				all = append(all, at)
			}
		}
	}
	return all
}

// works asks one of them.
func (w *WayGift) works(ctx context.Context, name, address string) error {
	if err := w.check(address); err != nil {
		return err
	}
	if webrtcrtc.Seen(ctx, address) != nil {
		return fmt.Errorf("%s does not answer", name)
	}
	return nil
}
