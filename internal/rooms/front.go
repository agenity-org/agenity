package rooms

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/coder/websocket"
)

// Front is a hub for the rooms of this Agenity alone, where phones reach it by an address of its
// own, such as the one of a workspace on a platform. A guest gets its line straight through that
// address, so nobody else is in between. A stranger gets no room, and is sent away before anything
// is read, counted or kept for him.
type Front struct {
	hub *Hub

	mu    sync.Mutex
	serve map[string]func(net.Conn) // what the owner of a room does with a line, by the room
}

// NewFront makes one that has no room yet. An owner brings its own (Room.Front).
func NewFront() *Front {
	f := &Front{hub: NewHub(), serve: map[string]func(net.Conn){}}
	f.hub.front = f
	return f
}

// ServeHTTP answers what comes from outside. The owner of a room asks only inside: what comes in
// its name from here was signed for another hub, whose keeper still has it.
func (f *Front) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if b, err := base64.RawURLEncoding.DecodeString(r.Header.Get(headKey)); err != nil || f.of(Name(b)) != nil {
		r = r.Clone(r.Context())
		r.Header.Del(headKey) // as one that nobody knows
	}
	f.hub.ServeHTTP(w, r)
}

func (f *Front) has(room string, serve func(net.Conn)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.serve[room] = serve
}

func (f *Front) of(room string) func(net.Conn) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.serve[room]
}

// knows says whether a request can be from somebody in this room at all, by what it says of
// itself. Whether that is true shows its signature, which costs more to look at.
func (f *Front) knows(r *http.Request) bool {
	room := r.PathValue("room")
	if f.of(room) == nil {
		return false
	}
	b, err := base64.RawURLEncoding.DecodeString(r.Header.Get(headKey))
	if err != nil {
		return false
	}
	key := Name(b)
	if key == room {
		return true
	}
	f.hub.mu.Lock()
	defer f.hub.mu.Unlock()
	in := f.hub.rooms[room]
	return in != nil && (slices.Contains(in.guests, key) || in.gone[key] != "")
}

// straightOnly is what a guest hears whose version looks for a way as over a hub.
const straightOnly = "This is an Agenity with an address of its own. Whoever comes there needs version 0.35 or newer: update your Agenity, or the app on your phone."

// line gives a guest the line to the owner of the room, over this very connection.
func (f *Front) line(w http.ResponseWriter, r *http.Request, a asker) {
	serve := f.of(a.room)
	if serve == nil || a.owns() {
		no(w, http.StatusNotFound, notHere)
		return
	}
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return // it has answered
	}
	serve(netConn(c))
}

func netConn(c *websocket.Conn) net.Conn {
	nc := websocket.NetConn(context.Background(), c, websocket.MessageBinary)
	c.SetReadLimit(-1)
	return nc
}

// inside brings the questions of an owner to its own Front without a way over the network.
type inside struct{ f *Front }

func (i inside) RoundTrip(r *http.Request) (*http.Response, error) {
	w := &kept{head: http.Header{}, status: http.StatusOK}
	in := r.Clone(r.Context())
	if _, path, is := strings.Cut(r.URL.Path, "/v2/rooms/"); is { // the address may have a folder, which a proxy takes away
		in.URL.Path, in.URL.RawPath = "/v2/rooms/"+path, ""
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		i.f.hub.ServeHTTP(w, in)
		_ = in.Body.Close()
	}()
	select {
	case <-done:
	case <-r.Context().Done():
		return nil, r.Context().Err()
	}
	return &http.Response{StatusCode: w.status, Header: w.head, Body: io.NopCloser(&w.body), Request: r, ProtoMajor: 1, ProtoMinor: 1}, nil
}

// kept is an answer that nobody has sent.
type kept struct {
	head   http.Header
	status int
	body   bytes.Buffer
}

func (k *kept) Header() http.Header         { return k.head }
func (k *kept) WriteHeader(status int)      { k.status = status }
func (k *kept) Write(b []byte) (int, error) { return k.body.Write(b) }
