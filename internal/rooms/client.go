package rooms

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/pion/webrtc/v4"

	"github.com/agenity-org/agenity/internal/webrtcrtc"
)

var (
	// ErrOldHub is a hub of a version before 0.18.
	ErrOldHub = errors.New("the hub is of a version before 0.18 and has no rooms, so nobody can meet there. Whoever runs it has to update it")
	// ErrNotThere: the room is not there for this key at the moment.
	ErrNotThere = errors.New("the other Agenity is not on the hub at the moment")
	// ErrFarewell: the owner of the room has written that this key may not come in any more.
	ErrFarewell = errors.New("the owner of the room lets this key in no more")
)

// Refused is another no of the hub, in its own words.
type Refused struct {
	Status int
	Words  string
}

func (r *Refused) Error() string { return "the hub says: " + r.Words }

// NoHub is an answer from where the hub should be, and not from a hub with rooms: any other page, an
// old hub, or what stands in front of a hub that does not work at the moment.
type NoHub struct {
	Host   string
	Status int
}

func (n *NoHub) Error() string {
	if n.Is(ErrOldHub) {
		return ErrOldHub.Error()
	}
	return fmt.Sprintf("there is no hub at %s and no Agenity, or it does not work at the moment (it answers with status %d)", n.Host, n.Status)
}

// Is says of what an old hub answers too that it is one.
func (n *NoHub) Is(target error) bool {
	return target == ErrOldHub && (n.Status == http.StatusNotFound || n.Status == http.StatusNotImplemented)
}

// Room is a room on a hub, as the one with this key sees it.
type Room struct {
	Hub  string // its address
	Name string // of the owner's key, see Of
	Key  ed25519.PrivateKey
	// Home is how a hub that allows only some Agenities knows this one. An owner needs it there.
	Home string
	// ICE are the servers that help two computers to find a way to each other. When there are none, those of webrtcrtc do, or where
	// that has nobody to say which there are, those of the owner.
	ICE []webrtc.ICEServer
	// Front is where an owner has the room when that is not a hub of others. Hub is then the
	// address under which guests reach it.
	Front *Front
}

var asks = &http.Client{
	// Nobody but the hub that the person named is asked.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// CheckHub says whether the text is the address of a hub.
func CheckHub(address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("this is not the address of a hub, such as https://hub.example.org")
	}
	return nil
}

func (r Room) ask(ctx context.Context, method, path string, send, out any) error {
	return r.askFor(ctx, longest, method, path, send, out)
}

// Fresh lets go of the connections to the hub. After a change of the network they are dead, and
// nobody would say so for minutes.
func Fresh() { asks.CloseIdleConnections() }

// askFor is ask for a question that the hub may leave open so long.
func (r Room) askFor(parent context.Context, open time.Duration, method, path string, send, out any) error {
	ctx, cancel := context.WithTimeout(parent, open+20*time.Second)
	defer cancel()
	var body []byte
	if send != nil {
		var err error
		if body, err = json.Marshal(send); err != nil {
			return err
		}
	}
	req, err := r.request(ctx, method, path, body)
	if err != nil {
		return err
	}
	client := asks
	if r.Front != nil {
		client = &http.Client{Transport: inside{r.Front}}
	}
	resp, err := client.Do(req)
	if err != nil {
		if parent.Err() != nil {
			return parent.Err()
		}
		return fmt.Errorf("%s does not answer (%w). When this installation may call only named addresses, whoever runs it has to add this one", host(r.Hub), short(err))
	}
	defer resp.Body.Close()
	if resp.Header.Get(speaks) == "" {
		// What somebody else answers there is not shown: it can be any computer.
		return &NoHub{host(r.Hub), resp.StatusCode}
	}
	text, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("the answer of the hub broke off: %w", err)
	}
	if resp.StatusCode/100 == 2 {
		if out == nil {
			return nil
		}
		return json.Unmarshal(text, out)
	}
	return r.no(resp.StatusCode, text)
}

// no is what an answer means that is not a yes.
func (r Room) no(status int, text []byte) error {
	var said refusal
	_ = json.Unmarshal(text, &said)
	switch {
	case status == http.StatusNotFound:
		return ErrNotThere
	case status == http.StatusGone && isFarewell(said.Note, r.Name, Name(r.Key.Public().(ed25519.PublicKey))):
		return ErrFarewell
	}
	return &Refused{status, cmp.Or(said.Error, http.StatusText(status))}
}

// request is one that the key of the room has signed.
func (r Room) request(ctx context.Context, method, path string, body []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(r.Hub, "/")+"/v2/rooms/"+r.Name+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if r.Home != "" {
		req.Header.Set("X-Chepherd-Org", r.Home)
	}
	// A hub can be in a folder of its address, and does not know that. So its part is not signed.
	seen := req.Clone(ctx)
	seen.URL.Path, seen.URL.RawPath = "/v2/rooms/"+r.Name+strings.SplitN(path, "?", 2)[0], ""
	sign(seen, r.Key, body)
	req.Header = seen.Header
	return req, nil
}

// short is an error without the whole address, which has the name of the room.
func short(err error) error {
	var why *url.Error
	if errors.As(err, &why) {
		return why.Err
	}
	return err
}

func host(address string) string {
	if u, err := url.Parse(address); err == nil {
		return u.Host
	}
	return address
}

// ice are the servers with which two computers find each other, and the relay of the hub
// when it has one. The error is that this key may not come into the room: looking for the own
// addresses takes seconds, and is not needed then. straight says that none of it is needed: the
// owner is right there.
func (r Room) ice(ctx context.Context) (cfg webrtcrtc.Config, straight bool, err error) {
	cfg = webrtcrtc.Config{ICEServers: r.ICE}
	var by way
	err = r.ask(ctx, http.MethodGet, "/relay", nil, &by)
	switch {
	case err == nil:
		if _, known := webrtcrtc.Servers(); !known && len(r.ICE) == 0 && !badWays(by.Ways) {
			cfg.ICEServers = webrtcrtc.Asked(by.Ways)
		}
		cfg = webrtcrtc.MergeTURN(cfg, by.HubTURNCredentials)
	case errors.Is(err, ErrNotThere), errors.Is(err, ErrFarewell):
		return cfg, false, err
	}
	return cfg, by.Straight, nil
}

// way is how a guest gets to the owner.
type way struct {
	webrtcrtc.HubTURNCredentials
	Straight bool     `json:"straight,omitempty"` // over /line of the same address, without anybody in between
	Ways     []string `json:"ways,omitempty"`     // see List
}

// ways are the servers that this one asks, as its guests hear them. Nobody hears of an account at a relay.
func (r Room) ways() (all []string) {
	if len(r.ICE) == 0 {
		all, _ = webrtcrtc.Servers()
	}
	for _, one := range r.ICE {
		all = append(all, one.URLs...)
	}
	all = slices.DeleteFunc(slices.Clone(all), func(one string) bool { return webrtcrtc.HostOf(one) == "" })
	return all[:min(len(all), mostWays)]
}

func (r Room) straight(ctx context.Context) (net.Conn, error) {
	req, err := r.request(ctx, http.MethodGet, "/line", nil)
	if err != nil {
		return nil, err
	}
	c, resp, err := websocket.Dial(ctx, req.URL.String(), &websocket.DialOptions{HTTPClient: asks, HTTPHeader: req.Header, CompressionMode: websocket.CompressionDisabled})
	if resp != nil && resp.Header.Get(speaks) != "" && resp.StatusCode/100 == 4 { // its owner has changed the list since the question before
		text, _ := io.ReadAll(resp.Body)
		return nil, r.no(resp.StatusCode, text)
	}
	if err != nil {
		return nil, fmt.Errorf("the way to %s broke off: %w", host(r.Hub), short(err))
	}
	return netConn(c), nil
}

func (r Room) frames(ctx context.Context, wait time.Duration) ([]frame, error) {
	var got frames
	err := r.askFor(ctx, wait, http.MethodGet, fmt.Sprintf("/frames?wait=%d", int(wait.Seconds())), nil, &got)
	return got.Frames, err
}

// bell is the talk of a frame that says nothing but: come and look.
const bell = "bell"

// Rung waits until the owner rings, and says whether it did: after some minutes the hub answers
// that nobody has. A guest that looks for the owner at the same time takes the bell away.
func (r Room) Rung(ctx context.Context) (bool, error) {
	got, err := r.frames(ctx, dozes)
	return slices.ContainsFunc(got, func(f frame) bool { return f.Talk == bell }), err
}

// Dial opens a connection to the owner of the room. It goes from computer to computer, or
// over the relay of the hub, or straight to an owner that has an address of its own.
func (r Room) Dial(ctx context.Context) (net.Conn, error) {
	cfg, straight, err := r.ice(ctx)
	if err != nil {
		return nil, err
	}
	if straight {
		return r.straight(ctx)
	}
	return webrtcrtc.DialStream(ctx, cfg, offers{r}, "")
}

// DialWith is Dial for somebody who has come with an invitation. The room knows the key of the
// invitation until the own one has come in with it, and from then on only the own one.
func (r Room) DialWith(ctx context.Context, token string) (net.Conn, error) {
	c, err := r.Dial(ctx)
	if token == "" || !errors.Is(err, ErrNotThere) || ctx.Err() != nil {
		return c, err
	}
	knock := r
	knock.Key = KeyOf(token)
	if c, err = knock.Dial(ctx); errors.Is(err, ErrNotThere) || errors.Is(err, ErrFarewell) { // or has learned the own one between the two questions
		if again, no := r.Dial(ctx); no == nil {
			return again, nil
		}
	}
	return c, err
}

// offers brings an offer to the owner and waits for the answer.
type offers struct{ Room }

func (o offers) ExchangeOffer(ctx context.Context, _ string, offer webrtc.SessionDescription) (answer webrtc.SessionDescription, err error) {
	payload, err := json.Marshal(offer)
	if err != nil {
		return answer, err
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	talk := base64.RawURLEncoding.EncodeToString(b)
	if err := o.ask(ctx, http.MethodPost, "/frames", frame{Talk: talk, Payload: payload}, nil); err != nil {
		return answer, err
	}
	for {
		got, err := o.frames(ctx, longest)
		if err != nil {
			if ctx.Err() != nil {
				err = ErrNotThere // the offer lies there, and nobody took it
			}
			return answer, err
		}
		if at := slices.IndexFunc(got, func(f frame) bool { return f.Talk == talk }); at >= 0 {
			return answer, json.Unmarshal(got[at].Payload, &answer)
		}
	}
}

// SendICECandidate is not needed: the offer has all addresses.
func (o offers) SendICECandidate(context.Context, string, webrtc.ICECandidateInit) error { return nil }

// Owner keeps a room of its own on a hub.
type Owner struct {
	room  Room
	serve func(net.Conn)

	putting sync.Mutex
	mu      sync.Mutex
	list    List
	said    int                                  // how many lists there were
	heard   int                                  // and up to which of them the hub knows
	ways    []string                             // the servers that it knows
	opening map[string]*webrtcrtc.PeerConnection // of whom it waits, by the key
	held    map[string]bool                      // see Hold
}

// NewOwner makes the owner of the room of its key. serve gets each connection that a guest
// opens, and returns when it has ended.
func NewOwner(room Room, serve func(net.Conn)) *Owner {
	room.Name = Name(room.Key.Public().(ed25519.PublicKey))
	if room.Front != nil {
		room.Front.has(room.Name, serve)
	}
	return &Owner{room: room, serve: serve, opening: map[string]*webrtcrtc.PeerConnection{}}
}

// Let says who may come in from now on. When it returns nil the hub knows it.
func (o *Owner) Let(ctx context.Context, list List) error {
	o.mu.Lock()
	o.list, o.held = list, nil
	o.said++
	for key, pc := range o.opening {
		if !slices.Contains(list.Guests, key) {
			_ = pc.Close()
			delete(o.opening, key)
		}
	}
	o.mu.Unlock()
	return o.put(ctx)
}

// Hold answers a guest no more until the next Let. It is for one whose line is cut because it may not come in any more: it
// comes back at once, maybe before the hub has the new list. With an answer it would wait half a minute for a connection
// that Let has closed. Without one it hears from the hub that it is out.
func (o *Owner) Hold(guest string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.held == nil {
		o.held = map[string]bool{}
	}
	o.held[guest] = true
}

func (o *Owner) put(ctx context.Context) error {
	o.putting.Lock() // the newest list goes last
	defer o.putting.Unlock()
	o.mu.Lock()
	list, now := o.list, o.said
	o.mu.Unlock()
	if list.Guests == nil {
		list.Guests = []string{}
	}
	list.Ways = o.room.ways()
	if err := o.room.ask(ctx, http.MethodPut, "", list, nil); err != nil {
		return err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.heard, o.ways = now, list.Ways
	return nil
}

// Ring tells a guest that there is something new for it. The hub sees that and nothing else. For a
// guest that does not wait now the bell lies there for a minute and a half.
func (o *Owner) Ring(ctx context.Context, guest string) error {
	return o.room.ask(ctx, http.MethodPost, "/frames", frame{To: guest, Talk: bell, Payload: []byte("1")}, nil)
}

// told says whether the hub has heard the newest list, with the servers of now.
func (o *Owner) told() bool {
	ways := o.room.ways()
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.heard == o.said && slices.Equal(o.ways, ways)
}

// The pauses between two tries to reach a hub. Tests shorten them.
var (
	firstPause = time.Second
	mostPause  = time.Minute
)

// Keep keeps the room until ctx ends: it answers the guests, says a list again that
// the hub has missed, and brings the room back after the hub has started again. note hears nil when the hub answers, and otherwise why not.
func (o *Owner) Keep(ctx context.Context, note func(error)) {
	defer func() {
		o.mu.Lock()
		defer o.mu.Unlock()
		for key, pc := range o.opening {
			_ = pc.Close()
			delete(o.opening, key)
		}
	}()
	pause, there := firstPause, false
	for ctx.Err() == nil {
		var got []frame
		var err error
		if !there || !o.told() {
			err = o.put(ctx)
		}
		if err == nil {
			there = true
			note(nil)
			got, err = o.room.frames(ctx, longest)
		}
		switch {
		case ctx.Err() != nil:
			return
		case errors.Is(err, ErrNotThere): // the hub has started again
			there = false
		case err != nil:
			note(err)
		}
		if err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(pause):
			}
			pause = min(2*pause, mostPause)
			continue
		}
		pause = firstPause
		for _, f := range got {
			go o.answer(ctx, f)
		}
	}
}

// patient is how long a guest that got an answer has until its connection stands.
const patient = 40 * time.Second

// answer opens the connection that a guest asks for. One guest gets one at a time.
func (o *Owner) answer(ctx context.Context, f frame) {
	ctx, cancel := context.WithTimeout(ctx, patient)
	defer cancel()
	var offer webrtc.SessionDescription
	if json.Unmarshal(f.Payload, &offer) != nil || offer.Type != webrtc.SDPTypeOffer {
		return
	}
	cfg, _, err := o.room.ice(ctx)
	if err != nil {
		return
	}
	pc, err := webrtcrtc.NewPeerConnectionForAnswerer(cfg)
	if err != nil {
		return
	}
	o.mu.Lock()
	if before := o.opening[f.From]; before != nil {
		_ = before.Close()
	}
	if !slices.Contains(o.list.Guests, f.From) || o.held[f.From] {
		o.mu.Unlock()
		_ = pc.Close()
		return
	}
	o.opening[f.From] = pc
	o.mu.Unlock()
	mine := func() bool { // it does not wait any more
		o.mu.Lock()
		defer o.mu.Unlock()
		if o.opening[f.From] != pc {
			return false
		}
		delete(o.opening, f.From)
		return true
	}
	late := time.AfterFunc(patient, func() {
		if mine() {
			_ = pc.Close()
		}
	})
	pc.OnStream(func(c net.Conn) {
		defer c.Close()
		late.Stop()
		if mine() {
			o.serve(c)
		}
	})
	answer, err := pc.SetRemoteOfferGathered(offer)
	if err == nil {
		var payload []byte
		if payload, err = json.Marshal(answer); err == nil {
			err = o.room.ask(ctx, http.MethodPost, "/frames", frame{To: f.From, Talk: f.Talk, Payload: payload}, nil)
		}
	}
	if err != nil && mine() {
		late.Stop()
		_ = pc.Close()
	}
}
