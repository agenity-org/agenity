package cmd

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/rooms"
)

// overHub begins the address of an Agenity that has none of its own. The hub follows, and there
// a container finds the room of the key that its door names.
const overHub = "hub+"

// guestOf is the end of the line in a container, with the way to its Agenity.
func guestOf(door line.Door, ice []webrtc.ICEServer) (*line.Guest, error) {
	g := &line.Guest{Door: door, Say: log.Printf}
	if !strings.HasPrefix(door.To, overHub) {
		return g, nil
	}
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	g.Key, g.Dial = key, dialOver(door, key, ice)
	return g, nil
}

// dialOver opens the way to an Agenity over the hub that is in its door. It is nil when the door is an
// address: the line opens a WebSocket there itself. The hub knows whoever comes by the key of the line.
func dialOver(door line.Door, key ed25519.PrivateKey, ice []webrtc.ICEServer) func(context.Context) (net.Conn, error) {
	hub, ok := strings.CutPrefix(door.To, overHub)
	if !ok {
		return nil
	}
	room := rooms.Room{Hub: hub, Name: rooms.Of(door.Key), Key: key, ICE: ice}
	return func(ctx context.Context) (net.Conn, error) {
		c, err := room.DialWith(ctx, door.Token)
		if errors.Is(err, rooms.ErrFarewell) { // only that Agenity can say this, not the hub
			return nil, fmt.Errorf("%w (%w)", line.ErrRefused, err)
		}
		return c, err
	}
}

// mostGone is how many of those that were dropped the hub still tells so. It takes no more.
const mostGone = 200

// hubRoom is the room of this Agenity for its containers on other computers. The hub lets in
// whom the host of the line expects or knows, and nobody else gets as far as this computer.
type hubRoom struct {
	key   ed25519.PrivateKey
	owner *rooms.Owner
	news  chan struct{}

	mu   sync.Mutex
	now  map[string][]string // the names in the room of each container: two while a new one is awaited for it
	gone []string            // names that are dropped, the newest last
}

func newHubRoom(room rooms.Room, host *line.Host) *hubRoom {
	r := &hubRoom{key: room.Key, news: make(chan struct{}, 1), now: map[string][]string{}}
	r.owner = rooms.NewOwner(room, func(c net.Conn) { _ = host.Serve(c) })
	host.OnGuest = r.guest
	return r
}

// guest hears from the host of the line who may come in. See line.Host.OnGuest.
func (r *hubRoom) guest(id, token, key string) {
	var names []string
	if key != "" {
		names = append(names, rooms.Of(key))
	}
	if token != "" {
		names = append(names, rooms.Name(rooms.KeyOf(token).Public().(ed25519.PublicKey)))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	old := r.now[id]
	if slices.Equal(old, names) {
		return
	}
	for _, name := range old {
		if !slices.Contains(names, name) {
			r.gone = append(r.gone, name)
		}
	}
	r.gone = slices.DeleteFunc(r.gone, func(name string) bool { return slices.Contains(names, name) }) // it is back
	r.gone = r.gone[max(len(r.gone)-mostGone, 0):]
	if len(names) == 0 {
		delete(r.now, id)
	} else {
		r.now[id] = names
	}
	select {
	case r.news <- struct{}{}:
	default: // the news that waits is told with the names of then
	}
}

func (r *hubRoom) list() rooms.List {
	r.mu.Lock()
	defer r.mu.Unlock()
	l := rooms.List{Guests: make([]string, 0, len(r.now)), Gone: make(map[string]string, len(r.gone))}
	for _, names := range r.now {
		l.Guests = append(l.Guests, names...)
	}
	for _, name := range r.gone {
		l.Gone[name] = rooms.Farewell(r.key, name)
	}
	return l
}

// keep takes the calls of the containers until ctx ends. All of it goes out from here, and what
// is said on a line the hub cannot read.
func (r *hubRoom) keep(ctx context.Context) {
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-r.news:
			}
			soon, cancel := context.WithTimeout(ctx, 30*time.Second)
			_ = r.owner.Let(soon, r.list()) // Keep says it again
			cancel()
		}
	}()
	said := ""
	r.owner.Keep(ctx, func(err error) {
		trouble := ""
		if err != nil {
			trouble = err.Error()
		}
		if trouble != said && trouble != "" {
			fmt.Fprintf(os.Stderr, "warning: agents on other computers may not reach this Agenity over the hub: %s\n", trouble)
		}
		said = trouble
	})
}
