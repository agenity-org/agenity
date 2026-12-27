package rooms

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// What a hub holds at most. All of it is in memory, and gone when the hub starts again: the
// owners then bring their rooms by themselves.
const (
	mostRooms  = 4096
	mostGuests = 200       // in a room, and as many notes
	mostFrames = 16        // that wait for one key
	mostBody   = 64 << 10  // of a request; an offer has a few thousand
	mostBytes  = 128 << 20 // that wait in all rooms together
	mostSeen   = 1 << 20   // requests that it remembers

	keepsRoom  = 3 * time.Minute  // without a word of its owner
	keepsFrame = 90 * time.Second // that nobody fetches; who sent it has given up by then
	longest    = 25 * time.Second // that a question waits for an answer
)

// What one key may ask in a room: so many times a second, and so many at once. An owner
// answers all guests.
var (
	guestAsks = limit{2, 30}
	ownerAsks = limit{20, 2 * mostGuests}
)

type limit struct {
	often  rate.Limit
	atOnce int
}

// Hub keeps the rooms. It writes nothing about them into a log.
type Hub struct {
	// May says whether the one who asks may have a room of its own on this hub. Everybody may
	// when it is nil. Guests come on the word of the owner.
	May func(r *http.Request) bool
	// Relay makes what somebody in a room needs to use the relay of the hub. It is nil where
	// the hub has none.
	Relay func() (any, error)

	mu    sync.Mutex
	rooms map[string]*room
	bytes int                  // that wait
	seen  map[string]time.Time // requests of the last minutes, so that nobody sends one again
	sweep time.Time
}

type room struct {
	guests  []string
	gone    map[string]string
	heard   time.Time // of the owner
	waiting map[string][]frame
	bells   map[string]chan struct{} // rings when something comes for a key
	asks    map[string]*rate.Limiter
}

var aKey = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// NewHub makes a hub without rooms.
func NewHub() *Hub { return &Hub{rooms: map[string]*room{}, seen: map[string]time.Time{}} }

// ServeHTTP answers /v2/rooms/{room} and what is under it.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /v2/rooms/{room}", h.as(h.put))
	mux.HandleFunc("GET /v2/rooms/{room}/frames", h.as(h.take))
	mux.HandleFunc("POST /v2/rooms/{room}/frames", h.as(h.post))
	mux.HandleFunc("GET /v2/rooms/{room}/relay", h.as(h.relay))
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
		slow := http.NewResponseController(w)
		_ = slow.SetReadDeadline(time.Now().Add(20 * time.Second)) // not every writer knows it
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, mostBody))
		_ = slow.SetReadDeadline(time.Time{})
		if err != nil {
			no(w, http.StatusRequestEntityTooLarge, "This is too long for a hub.")
			return
		}
		key, once, err := signer(r, body)
		if err != nil {
			no(w, http.StatusUnauthorized, "The hub does not take it: "+err.Error())
			return
		}
		a := asker{room: r.PathValue("room"), key: key, body: body}
		if a.owns() && r.Method == http.MethodPut && h.May != nil && !h.May(r) {
			no(w, http.StatusForbidden, "Whoever runs this hub has not allowed your Agenity to have projects on it.")
			return
		}
		if status, answer := h.letIn(a, once, r.Method == http.MethodPut); status != 0 {
			say(w, status, answer)
			return
		}
		do(w, r, a)
	}
}

// letIn is 0 for one who may ask in the room.
func (h *Hub) letIn(a asker, once string, makes bool) (int, refusal) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sweepLocked()
	in := h.rooms[a.room]
	switch {
	case in == nil && a.owns() && makes:
		if len(h.rooms) >= mostRooms {
			return http.StatusServiceUnavailable, refusal{Error: "This hub is full. Try again later."}
		}
		in = &room{heard: time.Now(), waiting: map[string][]frame{}, bells: map[string]chan struct{}{}, asks: map[string]*rate.Limiter{}}
		h.rooms[a.room] = in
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
	asks := in.asks[a.key]
	if asks == nil {
		may := guestAsks
		if a.owns() {
			may = ownerAsks
		}
		asks = rate.NewLimiter(may.often, may.atOnce)
		in.asks[a.key] = asks
	}
	if !asks.Allow() || len(h.seen) >= mostSeen {
		return http.StatusTooManyRequests, refusal{Error: "That is too much at once. Try again in a minute."}
	}
	if _, again := h.seen[a.key+once]; again {
		return http.StatusUnauthorized, refusal{Error: "The hub got this very request before."}
	}
	h.seen[a.key+once] = time.Now()
	return 0, refusal{}
}

// sweepLocked forgets what is over. It looks at everything, so it does that only now and then.
func (h *Hub) sweepLocked() {
	if time.Since(h.sweep) < 10*time.Second {
		return
	}
	h.sweep = time.Now()
	for once, at := range h.seen {
		if time.Since(at) > 2*clocks {
			delete(h.seen, once)
		}
	}
	for name, in := range h.rooms {
		for key := range in.waiting {
			h.freshLocked(in, key)
		}
		if time.Since(in.heard) > keepsRoom {
			for key := range in.waiting {
				h.emptyLocked(in, key)
			}
			delete(h.rooms, name)
		}
	}
}

// freshLocked throws away what waited too long for a key.
func (h *Hub) freshLocked(in *room, key string) {
	in.waiting[key] = slices.DeleteFunc(in.waiting[key], func(f frame) bool {
		old := time.Since(f.at) > keepsFrame
		if old {
			h.bytes -= len(f.Payload)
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
		h.bytes -= len(f.Payload)
	}
	delete(in.waiting, key)
	return all
}

// put is how an owner says who may come in. It makes the room when there is none.
func (h *Hub) put(w http.ResponseWriter, _ *http.Request, a asker) {
	var list List
	if err := json.Unmarshal(a.body, &list); err != nil || len(list.Guests) > mostGuests || len(list.Gone) > mostGuests ||
		slices.ContainsFunc(list.Guests, func(k string) bool { return !aKey.MatchString(k) }) {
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
	in.guests, in.gone = list.Guests, list.Gone
	for key := range in.waiting { // of one who may not come in any more
		if key != a.room && !slices.Contains(in.guests, key) {
			h.emptyLocked(in, key)
		}
	}
	in.waiting[a.room] = slices.DeleteFunc(in.waiting[a.room], func(f frame) bool {
		out := !slices.Contains(in.guests, f.From)
		if out {
			h.bytes -= len(f.Payload)
		}
		return out
	})
	for key, bell := range in.bells { // who waits hears that it is over
		if key != a.room && !slices.Contains(in.guests, key) {
			close(bell)
			delete(in.bells, key)
			delete(in.asks, key)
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
	if mine >= mostFrames || h.bytes+len(f.Payload) > mostBytes {
		no(w, http.StatusTooManyRequests, "Too much waits there already. Try again in a minute.")
		return
	}
	in.waiting[f.To] = append(in.waiting[f.To], f)
	h.bytes += len(f.Payload)
	if bell := in.bells[f.To]; bell != nil {
		close(bell)
		delete(in.bells, f.To)
	}
	say(w, http.StatusAccepted, struct{}{})
}

// take gives a key what came for it, and waits a while when that is nothing.
func (h *Hub) take(w http.ResponseWriter, r *http.Request, a asker) {
	seconds, _ := strconv.Atoi(r.URL.Query().Get("wait"))
	ctx, cancel := context.WithTimeout(r.Context(), min(time.Duration(max(seconds, 0))*time.Second, longest))
	defer cancel()
	for {
		h.mu.Lock()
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

// relay gives what the relay of the hub wants from somebody who is in a room.
func (h *Hub) relay(w http.ResponseWriter, _ *http.Request, _ asker) {
	if h.Relay == nil {
		no(w, http.StatusServiceUnavailable, "This hub has no relay.")
		return
	}
	answer, err := h.Relay()
	if err != nil {
		no(w, http.StatusInternalServerError, "The relay of this hub does not work.")
		return
	}
	say(w, http.StatusOK, answer)
}

// Count is how many rooms there are, for the one who runs the hub.
func (h *Hub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.rooms)
}
