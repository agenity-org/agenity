package rooms

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"hash/maphash"
	"io"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/agenity-org/agenity/internal/webrtcrtc"
)

// What a hub holds at most. All of it is in memory, and gone when the hub starts again: the
// owners then bring their rooms by themselves.
//
// An empty room costs 1.1 KB as measured. Every room has a little of its own that others cannot
// use up, and all that is more comes from one store for everybody. So the most is
// mostRooms * (1 KB + ofItsOwn) + mostBytes, that is not quite 700 MB.
const (
	mostRooms  = 1 << 15
	mostGuests = 200       // in a room, and as many notes
	mostFrames = 16        // that wait for one key
	mostBody   = 64 << 10  // of a request; an offer has a few thousand
	ofItsOwn   = 16 << 10  // a room has always
	mostInRoom = 2 << 20   // one room holds
	mostBytes  = 128 << 20 // all rooms hold together

	keepsRoom  = 3 * time.Minute  // without a word of its owner
	keepsShort = 45 * time.Second // the same when no room is left; an owner speaks every 25 seconds
	keepsFrame = 90 * time.Second // that nobody fetches; who sent it has given up by then
	longest    = 25 * time.Second // that a question waits for an answer
	dozes      = 4 * time.Minute  // that a guest waits for the bell; many ways through the internet end after five
)

// What things cost beside the bytes in them, as measured and a little more.
const (
	keyCosts   = 400
	entryCosts = 100
	onceCosts  = 32
)

// What one key may ask in a room: so many times a second, and so many at once. An owner
// answers all guests. The last number is how many of its requests the hub remembers.
var (
	guestAsks = limit{2, 30, 128}
	ownerAsks = limit{20, 2 * mostGuests, 1024}
)

type limit struct {
	often     rate.Limit
	atOnce    int
	remembers int
}

// What comes from one address, where the hub knows it. Behind one there can be a whole company
// whose Agenities all come back at the moment when the hub starts again.
const (
	roomsFromOne = 512
	asksFromOne  = 50 // a second
	burstFromOne = 2000
	mostCallers  = 1 << 16 // addresses that it counts; more than that are not held back
)

// Hub keeps the rooms. It writes nothing about them into a log.
type Hub struct {
	// May says whether the one who asks may have a room of its own on this hub. Everybody may
	// when it is nil. Guests come on the word of the owner.
	May func(r *http.Request) bool
	// Relay makes what somebody in a room needs to use the relay of the hub. It is nil where
	// the hub has none.
	// It is told whose key asks, and whether that one is the owner of the room.
	Relay func(key string, owner bool) (webrtcrtc.HubTURNCredentials, error)
	// From is the address of the one who asks. It is nil, or says nothing, where the hub does not
	// know it: behind a proxy all come from one address, and a limit for that one would let one
	// caller keep all others out.
	From func(r *http.Request) netip.Addr

	front   *Front // whose hub this is, when it is for the rooms of one Agenity alone
	most    int    // rooms
	mu      sync.Mutex
	rooms   map[string]*room
	callers map[netip.Addr]*caller
	bytes   int // that all rooms hold
	salt    maphash.Seed
	sweep   time.Time
}

type room struct {
	guests  []string
	gone    map[string]string
	ways    []string
	heard   time.Time // of the owner
	from    *caller   // who made it, where the hub knows that
	waiting map[string][]frame
	dozing  map[string]*context.CancelFunc // the one long wait of a guest
	bells   map[string]chan struct{}       // rings when something comes for a key
	keys    map[string]*known
	bytes   int
}

// known is what the hub knows of one key in a room.
type known struct {
	asks *rate.Limiter
	was  memory
}

// caller is one address.
type caller struct {
	asks  *rate.Limiter
	rooms int
}

var aKey = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// NewHub makes a hub without rooms.
func NewHub() *Hub {
	return &Hub{most: mostRooms, rooms: map[string]*room{}, callers: map[netip.Addr]*caller{}, salt: maphash.MakeSeed()}
}

// ServeHTTP answers /v2/rooms/{room} and what is under it.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /v2/rooms/{room}", h.as(h.put))
	mux.HandleFunc("GET /v2/rooms/{room}/frames", h.as(h.take))
	mux.HandleFunc("POST /v2/rooms/{room}/frames", h.as(h.post))
	mux.HandleFunc("GET /v2/rooms/{room}/relay", h.as(h.relay))
	if h.front != nil {
		mux.HandleFunc("GET /v2/rooms/{room}/line", h.as(h.front.line))
	}
	w.Header().Set(speaks, version)
	w.Header().Set("Cache-Control", "no-store")
	mux.ServeHTTP(w, r)
}

// notHere is the same for a room that is not there and for one whose owner does not know the
// key: nobody else learns that a room is there.
const notHere = "There is no such room for this key now."

func no(w http.ResponseWriter, status int, words string) { say(w, status, refusal{Error: words}) }

func say(w http.ResponseWriter, status int, what any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(what)
}

type asker struct {
	room, key string
	body      []byte
}

func (a asker) owns() bool { return a.room == a.key }

// as finds out who asks, and whether that one may.
func (h *Hub) as(do func(http.ResponseWriter, *http.Request, asker)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.front != nil && !h.front.knows(r) {
			no(w, http.StatusNotFound, notHere)
			return
		}
		from := h.caller(r)
		if from != nil && !from.asks.Allow() {
			no(w, http.StatusTooManyRequests, tooMuch)
			return
		}
		slow := http.NewResponseController(w)
		_ = slow.SetReadDeadline(time.Now().Add(20 * time.Second)) // not every writer knows it
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, mostBody))
		if err != nil { // the time stays: the rest of the body may never come
			no(w, http.StatusRequestEntityTooLarge, "This is too long for a hub.")
			return
		}
		_ = slow.SetReadDeadline(time.Time{})
		key, once, at, err := signer(r, body)
		if err != nil {
			no(w, http.StatusUnauthorized, "The hub does not take it: "+err.Error())
			return
		}
		a := asker{room: r.PathValue("room"), key: key, body: body}
		if a.owns() && r.Method == http.MethodPut && h.May != nil && !h.May(r) {
			no(w, http.StatusForbidden, "Whoever runs this hub has not allowed your Agenity to have projects on it.")
			return
		}
		if status, answer := h.letIn(a, from, request{maphash.String(h.salt, once), at}, r.Method == http.MethodPut); status != 0 {
			say(w, status, answer)
			return
		}
		do(w, r, a)
	}
}

const tooMuch = "That is too much at once. Try again in a minute."

// caller is who asks by the address, or nil where the hub does not know that.
func (h *Hub) caller(r *http.Request) *caller {
	if h.From == nil {
		return nil
	}
	at := h.From(r).Unmap().WithZone("")
	if !at.IsValid() {
		return nil
	}
	if at.Is6() { // whoever has one has as many as fit into this
		net, _ := at.Prefix(64)
		at = net.Addr()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	c := h.callers[at]
	if c == nil && len(h.callers) < mostCallers {
		c = &caller{asks: rate.NewLimiter(asksFromOne, burstFromOne)}
		h.callers[at] = c
	}
	return c
}

// letIn is 0 for one who may ask in the room.
func (h *Hub) letIn(a asker, from *caller, this request, makes bool) (int, refusal) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sweepLocked()
	in := h.rooms[a.room]
	switch {
	case in == nil && a.owns() && makes:
		if from != nil && from.rooms >= roomsFromOne {
			return http.StatusTooManyRequests, refusal{Error: "Too many projects come from your address already."}
		}
		if len(h.rooms) >= h.most {
			return http.StatusServiceUnavailable, refusal{Error: "This hub is full. Try again later."}
		}
		in = &room{heard: time.Now(), from: from, waiting: map[string][]frame{}, bells: map[string]chan struct{}{}, dozing: map[string]*context.CancelFunc{}, keys: map[string]*known{}}
		h.rooms[a.room] = in
		if from != nil {
			from.rooms++
		}
	case in == nil || makes && !a.owns():
		return http.StatusNotFound, refusal{Error: notHere}
	case a.owns():
		in.heard = time.Now()
	case !slices.Contains(in.guests, a.key):
		if note := in.gone[a.key]; note != "" {
			return http.StatusGone, refusal{Error: "The owner of this room lets this key in no more.", Note: note}
		}
		return http.StatusNotFound, refusal{Error: notHere}
	}
	may := guestAsks
	if a.owns() {
		may = ownerAsks
	}
	who := in.keys[a.key]
	if who == nil {
		if !h.holdLocked(in, keyCosts) {
			return http.StatusTooManyRequests, refusal{Error: tooMuch}
		}
		who = &known{asks: rate.NewLimiter(may.often, may.atOnce)}
		in.keys[a.key] = who
	}
	if !who.asks.Allow() || !h.holdLocked(in, onceCosts) {
		return http.StatusTooManyRequests, refusal{Error: tooMuch}
	}
	had := len(who.was.seen) + 1
	again := who.was.again(this, may.remembers)
	h.holdLocked(in, (len(who.was.seen)-had)*onceCosts)
	if again {
		return http.StatusUnauthorized, refusal{Error: "The hub got this very request before."}
	}
	return 0, refusal{}
}

// request is one that was here: its number, made short, and the second in which it was signed.
type request struct {
	once uint64
	at   int64
}

// memory is which requests of one key were here, so that nobody sends one again. It has an end:
// then the oldest go, and nothing is taken any more that was signed as early as those. So a
// key that asks without a pause costs nobody else a place.
type memory struct {
	seen  []request
	floor int64
}

func (m *memory) again(this request, most int) bool {
	m.forget()
	if this.at <= m.floor || slices.ContainsFunc(m.seen, func(r request) bool { return r.once == this.once }) {
		return true
	}
	if len(m.seen) >= most {
		m.floor = slices.MinFunc(m.seen, func(a, b request) int { return cmp.Compare(a.at, b.at) }).at
		m.seen = slices.DeleteFunc(m.seen, func(r request) bool { return r.at <= m.floor })
		if this.at <= m.floor {
			return true
		}
	}
	m.seen = append(m.seen, this)
	return false
}

// forget drops what is too old to be taken again anyway.
func (m *memory) forget() {
	over := time.Now().Add(-clocks - time.Minute).Unix()
	m.seen = slices.DeleteFunc(m.seen, func(r request) bool { return r.at < over })
}

// holdLocked counts n bytes that a room wants to hold, or gives back. It says no when that is
// too much, but never for what a room has of its own.
func (h *Hub) holdLocked(in *room, n int) bool {
	if n > 0 && in.bytes+n > ofItsOwn && (in.bytes+n > mostInRoom || h.bytes+n > mostBytes) {
		return false
	}
	in.bytes += n
	h.bytes += n
	return true
}

// sweepLocked forgets what is over. It looks at everything, so it does that only now and then.
func (h *Hub) sweepLocked() {
	pause, keeps := 10*time.Second, keepsRoom
	if len(h.rooms) >= h.most { // whose owner speaks keeps the place
		pause, keeps = time.Second, keepsShort
	}
	if time.Since(h.sweep) < pause {
		return
	}
	h.sweep = time.Now()
	for name, in := range h.rooms {
		if time.Since(in.heard) > keeps {
			h.bytes -= in.bytes
			if in.from != nil {
				in.from.rooms--
			}
			delete(h.rooms, name)
			continue
		}
		for key := range in.waiting {
			h.freshLocked(in, key)
		}
		for key, who := range in.keys {
			had := len(who.was.seen)
			who.was.forget()
			h.holdLocked(in, (len(who.was.seen)-had)*onceCosts)
			if len(who.was.seen) == 0 && key != name {
				h.holdLocked(in, -keyCosts)
				delete(in.keys, key)
			}
		}
	}
	for at, c := range h.callers {
		if c.rooms == 0 && c.asks.Tokens() >= burstFromOne {
			delete(h.callers, at)
		}
	}
}

// freshLocked throws away what waited too long for a key.
func (h *Hub) freshLocked(in *room, key string) {
	in.waiting[key] = slices.DeleteFunc(in.waiting[key], func(f frame) bool {
		old := time.Since(f.at) > keepsFrame
		if old {
			h.holdLocked(in, -f.costs())
		}
		return old
	})
	if len(in.waiting[key]) == 0 {
		delete(in.waiting, key)
	}
}

// emptyLocked takes what waits for a key.
func (h *Hub) emptyLocked(in *room, key string) []frame {
	h.freshLocked(in, key)
	all := in.waiting[key]
	for _, f := range all {
		h.holdLocked(in, -f.costs())
	}
	delete(in.waiting, key)
	return all
}

// put is how an owner says who may come in. It makes the room when there is none.
func (h *Hub) put(w http.ResponseWriter, _ *http.Request, a asker) {
	var list List
	if err := json.Unmarshal(a.body, &list); err != nil || len(list.Guests) > mostGuests || len(list.Gone) > mostGuests ||
		slices.ContainsFunc(list.Guests, func(k string) bool { return !aKey.MatchString(k) }) || badWays(list.Ways) {
		no(w, http.StatusBadRequest, "The hub does not understand this list of guests.")
		return
	}
	for key, note := range list.Gone {
		if !isFarewell(note, a.room, key) {
			no(w, http.StatusBadRequest, "The hub does not understand this list of guests.")
			return
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	in := h.rooms[a.room]
	if in == nil {
		no(w, http.StatusNotFound, notHere)
		return
	}
	if !h.holdLocked(in, list.costs()-List{in.guests, in.gone, in.ways}.costs()) {
		no(w, http.StatusTooManyRequests, tooMuch)
		return
	}
	in.guests, in.gone, in.ways = list.Guests, list.Gone, list.Ways
	for key := range in.waiting { // of one who may not come in any more
		if key != a.room && !slices.Contains(in.guests, key) {
			h.emptyLocked(in, key)
		}
	}
	in.waiting[a.room] = slices.DeleteFunc(in.waiting[a.room], func(f frame) bool {
		out := !slices.Contains(in.guests, f.From)
		if out {
			h.holdLocked(in, -f.costs())
		}
		return out
	})
	for key, bell := range in.bells { // who waits hears that it is over
		if key != a.room && !slices.Contains(in.guests, key) {
			close(bell)
			delete(in.bells, key)
		}
	}
	say(w, http.StatusOK, struct{}{})
}

// post is an offer of a guest to the owner, or the answer to it.
func (h *Hub) post(w http.ResponseWriter, _ *http.Request, a asker) {
	var f frame
	if err := json.Unmarshal(a.body, &f); err != nil || len(f.Payload) == 0 || f.Talk == "" || len(f.Talk) > 64 {
		no(w, http.StatusBadRequest, "The hub does not understand what it should pass on.")
		return
	}
	f.From, f.at = a.key, time.Now()
	if !a.owns() {
		if h.front != nil { // its guests come straight. Only one that does not know how has something to offer
			no(w, http.StatusUpgradeRequired, straightOnly)
			return
		}
		f.To = a.room // guests do not see each other
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	in := h.rooms[a.room]
	if in == nil || a.owns() && !slices.Contains(in.guests, f.To) {
		no(w, http.StatusNotFound, notHere)
		return
	}
	h.freshLocked(in, f.To)
	mine := 0
	for _, other := range in.waiting[f.To] {
		if other.From == a.key {
			mine++
		}
	}
	if mine >= mostFrames || !h.holdLocked(in, f.costs()) {
		no(w, http.StatusTooManyRequests, "Too much waits there already. Try again in a minute.")
		return
	}
	in.waiting[f.To] = append(in.waiting[f.To], f)
	if bell := in.bells[f.To]; bell != nil {
		close(bell)
		delete(in.bells, f.To)
	}
	say(w, http.StatusAccepted, struct{}{})
}

// take gives a key what came for it, and waits a while when that is nothing.
func (h *Hub) take(w http.ResponseWriter, r *http.Request, a asker) {
	seconds, _ := strconv.Atoi(r.URL.Query().Get("wait"))
	wait := time.Duration(max(seconds, 0)) * time.Second
	if a.owns() { // it has to be heard, or its room goes
		wait = min(wait, longest)
	}
	ctx, cancel := context.WithTimeout(r.Context(), min(wait, dozes))
	defer cancel()
	if !a.owns() {
		defer h.doze(a, &cancel, wait > longest)()
	}
	for {
		h.mu.Lock()
		if errors.Is(ctx.Err(), context.Canceled) { // nobody hears this answer, so it takes nothing away
			h.mu.Unlock()
			say(w, http.StatusOK, frames{[]frame{}})
			return
		}
		in := h.rooms[a.room]
		if in == nil || !a.owns() && !slices.Contains(in.guests, a.key) {
			gone := refusal{Error: notHere}
			status := http.StatusNotFound
			if in != nil && in.gone[a.key] != "" {
				status, gone = http.StatusGone, refusal{"The owner of this room lets this key in no more.", in.gone[a.key]}
			}
			h.mu.Unlock()
			say(w, status, gone)
			return
		}
		if a.owns() {
			in.heard = time.Now()
		}
		if found := h.emptyLocked(in, a.key); len(found) > 0 {
			h.mu.Unlock()
			say(w, http.StatusOK, frames{found})
			return
		}
		bell := in.bells[a.key]
		if bell == nil {
			bell = make(chan struct{})
			in.bells[a.key] = bell
		}
		h.mu.Unlock()
		select {
		case <-ctx.Done():
			say(w, http.StatusOK, frames{[]frame{}})
			return
		case <-bell:
		}
	}
}

// doze lets a guest have one long wait, and the next question of that guest ends it. So nobody can
// hold many of them open, and the one that a phone has left behind in another network does not
// take away what comes for the new one.
func (h *Hub) doze(a asker, wakes *context.CancelFunc, long bool) (over func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	in := h.rooms[a.room]
	if in == nil {
		return func() {}
	}
	if before := in.dozing[a.key]; before != nil {
		(*before)()
		delete(in.dozing, a.key)
	}
	if !long {
		return func() {}
	}
	in.dozing[a.key] = wakes
	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if in.dozing[a.key] == wakes {
			delete(in.dozing, a.key)
		}
	}
}

// relay gives what the relay of the hub wants from somebody who is in a room.
func (h *Hub) relay(w http.ResponseWriter, _ *http.Request, a asker) {
	if h.front != nil {
		say(w, http.StatusOK, way{Straight: true})
		return
	}
	var by way
	h.mu.Lock()
	if in := h.rooms[a.room]; in != nil {
		by.Ways = in.ways
	}
	h.mu.Unlock()
	switch {
	case h.Relay != nil:
		var err error
		if by.HubTURNCredentials, err = h.Relay(a.key, a.owns()); err != nil {
			no(w, http.StatusInternalServerError, "The relay of this hub does not work.")
			return
		}
	case len(by.Ways) == 0:
		no(w, http.StatusServiceUnavailable, "This hub has no relay.")
		return
	}
	say(w, http.StatusOK, by)
}

func (f frame) costs() int { return len(f.Payload) + len(f.Talk) + entryCosts }

func (l List) costs() int {
	n := 0
	for _, key := range l.Guests {
		n += len(key) + 16
	}
	for key, note := range l.Gone {
		n += len(key) + len(note) + entryCosts
	}
	for _, one := range l.Ways {
		n += len(one) + 16
	}
	return n
}
