// Package core is the part of the phone app that speaks with an Agenity.
//
// A phone finds its Agenity as another Agenity finds one that shares a project: through a room
// on a hub, and what is said there is sealed from end to end (docs/adr/0020). So the app has the
// same code for it, and only the screens are its own. gomobile makes a library for both kinds of
// phones out of this package, and therefore nothing here has a type that it does not know.
package core

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/rooms"
)

// The states of a line, as the app hears them.
const (
	Calling = "calling" // it looks for the way
	Up      = "up"
	Away    = "away" // Agenity does not answer now; the phone goes on trying
	Out     = "out"  // this phone may not come in any more, and has to be connected again
)

// News is what the app hears without asking.
type News interface {
	// State says how the line is, and why in words for a person.
	State(state, why string)
	// Event is something new in Agenity: its kind, and what it says as JSON.
	Event(kind, data string)
}

// Answer is what Agenity answers to a question.
type Answer struct {
	Status int
	Body   []byte
}

// Text is the answer as text.
func (a *Answer) Text() string { return string(a.Body) }

// kept is what the app keeps in the safe place of the phone.
type kept struct {
	Door line.Door `json:"door"`
	Seed []byte    `json:"seed"`
}

var (
	errLink = errors.New("This is not a code of Agenity. Open Agenity on your computer, press your picture and choose My devices.")
	errName = errors.New("Agenity did not take the name of this phone.")
)

func doorOf(link string) (line.Door, error) {
	_, code, is := strings.Cut(strings.TrimSpace(link), "#")
	if !is {
		code = strings.TrimSpace(link)
	}
	var d line.Door
	b, err := base64.RawURLEncoding.DecodeString(code)
	if err != nil || len(b) > 4000 || json.Unmarshal(b, &d) != nil || d.As == "" || d.Token == "" || !strings.HasPrefix(d.Key, "SHA256:") {
		return d, errLink
	}
	hub, is := strings.CutPrefix(d.To, "hub+")
	if !is || rooms.CheckHub(hub) != nil {
		return d, errLink
	}
	return d, nil
}

// IsCode says whether this is a code with which a phone can be connected. It asks nobody.
func IsCode(link string) bool { _, err := doorOf(link); return err == nil }

// coming is the last try to connect. Agenity may know the key of one that was given up, or whose
// line broke: the code works again with that key, and with no other. So the key stays until a try
// has come in.
var coming struct {
	sync.Mutex
	token string
	seed  []byte
	in    bool
	stop  context.CancelFunc
}

// GiveUp ends the Connect that runs. The same code can be used again after it.
func GiveUp() {
	coming.Lock()
	defer coming.Unlock()
	if coming.in = false; coming.stop != nil {
		coming.stop()
	}
}

// begins is the key for a try with this code, which takes the place of the one before.
func begins(token string, stop context.CancelFunc) ([]byte, error) {
	coming.Lock()
	defer coming.Unlock()
	if coming.stop != nil {
		coming.stop()
	}
	coming.stop = stop
	if coming.token != token || coming.in {
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		coming.token, coming.seed, coming.in = token, key.Seed(), false
	}
	return coming.seed, nil
}

// Connect uses the code that Agenity shows. It returns what Open needs from then on. The app
// keeps that where only it can read it: whoever has it is this phone.
func Connect(link, name string) (string, error) {
	d, err := doorOf(link)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	seed, err := begins(d.Token, cancel)
	if err != nil {
		return "", err
	}
	connection, err := comeIn(ctx, kept{Door: d, Seed: seed}, name)
	coming.Lock()
	defer coming.Unlock()
	var no *rooms.NoHub
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return "", errors.New("The connecting was cancelled.")
	case errors.As(err, &no) && !busy(no):
		return "", errors.New(sentence(err) + " Let Agenity show a new code, and use that one.")
	case err != nil:
		return "", errors.New(sentence(err))
	}
	coming.in = true
	return connection, nil
}

func comeIn(ctx context.Context, k kept, name string) (string, error) {
	visit, err := call(ctx, k)
	if err != nil {
		return "", err
	}
	defer visit.Close()
	body, _ := json.Marshal(map[string]string{"name": name})
	client := over(visit)
	defer client.CloseIdleConnections()
	if a, err := ask(ctx, client, http.MethodPut, "/api/v1/phone", string(body)); err != nil {
		return "", err
	} else if a.Status/100 != 2 {
		return "", errName
	}
	k.Door.Token = "" // it has worked, and never does again
	b, err := json.Marshal(k)
	return string(b), err
}

// servers help the two to find a way to each other. nil are those that the computer asks: it says them over the hub.
var servers []webrtc.ICEServer

func call(ctx context.Context, k kept) (*line.Visit, error) {
	if len(k.Seed) != ed25519.SeedSize {
		return nil, errLink
	}
	key := ed25519.NewKeyFromSeed(k.Seed)
	room := rooms.Room{Hub: strings.TrimPrefix(k.Door.To, "hub+"), Name: rooms.Of(k.Door.Key), Key: key, ICE: servers}
	return line.Call(ctx, k.Door, key, func(ctx context.Context) (net.Conn, error) { return room.DialWith(ctx, k.Door.Token) })
}

func over(visit *line.Visit) *http.Client {
	return &http.Client{Transport: &http.Transport{
		DialContext:     func(ctx context.Context, _, _ string) (net.Conn, error) { return visit.Dial(ctx) },
		MaxConnsPerHost: 6,
	}}
}

// sentence is an error for the person with the phone.
func sentence(err error) string {
	var no *rooms.NoHub
	var said *rooms.Refused
	switch {
	case errors.Is(err, line.ErrUsed):
		return "This code has been used already. Let Agenity show a new one."
	case errors.Is(err, line.ErrLate):
		return "This code is too old. Let Agenity show a new one."
	case out(err):
		return "This phone is not connected any more. Connect it again: in Agenity, press your picture and choose My devices."
	case errors.Is(err, line.ErrSomebody):
		return "Somebody else answers in the place of your Agenity. Nothing was sent to them."
	case errors.Is(err, rooms.ErrNotThere):
		return "Your Agenity does not answer. Is it running, and does its computer have the internet?"
	case errors.As(err, &no) && busy(no):
		return no.Host + " answers, but your Agenity cannot be reached there at the moment. Please try it again in a few minutes."
	case errors.As(err, &no):
		return "Something answers at " + no.Host + ", but it is no Agenity."
	case errors.As(err, &said):
		return "The hub on the way to your Agenity says: " + said.Words
	case errors.Is(err, errLink), errors.Is(err, errName):
		return err.Error()
	case errors.Is(err, context.DeadlineExceeded):
		return "Your Agenity did not answer in time."
	}
	return "There is no way to your Agenity now. Does this phone have the internet?"
}

// busy: what answers says itself that it does not work now.
func busy(no *rooms.NoHub) bool { return no.Status/100 == 5 && !no.Is(rooms.ErrOldHub) }

// out: no new try helps.
func out(err error) bool {
	return errors.Is(err, line.ErrNoMore) || errors.Is(err, line.ErrUsed) || errors.Is(err, line.ErrLate) || errors.Is(err, rooms.ErrFarewell)
}

// Phone is this phone with the line to its Agenity. The line comes back by itself.
type Phone struct {
	k    kept
	news News
	ctx  context.Context
	stop context.CancelFunc
	wake chan struct{}

	mu     sync.Mutex
	state  string
	why    string
	visit  *line.Visit
	client *http.Client
	change chan struct{} // closed at each change of the line, and made anew
	asleep bool
}

// Open opens the line with what Connect returned. The news come from other threads.
func Open(connection string, news News) (*Phone, error) {
	var k kept
	if json.Unmarshal([]byte(connection), &k) != nil || len(k.Seed) != ed25519.SeedSize || k.Door.As == "" {
		return nil, errors.New("What this phone knows of its Agenity cannot be read. Connect it again.")
	}
	p := &Phone{k: k, news: news, wake: make(chan struct{}, 1), change: make(chan struct{})}
	p.ctx, p.stop = context.WithCancel(context.Background())
	go p.keep()
	return p, nil
}

// Close ends the line for good.
func (p *Phone) Close() { p.stop() }

// Sleep is said when the app leaves the screen. A line would soon be broken by the phone, and
// nobody would notice.
func (p *Phone) Sleep() {
	p.mu.Lock()
	p.asleep = true
	visit := p.visit
	p.mu.Unlock()
	if visit != nil {
		visit.Close()
	}
}

// Wake is said when the app is on the screen again, or the phone has another network.
func (p *Phone) Wake() {
	p.mu.Lock()
	p.asleep = false
	p.mu.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *Phone) set(state, why string, visit *line.Visit) {
	p.mu.Lock()
	same := p.state == state && p.why == why
	p.state, p.why, p.visit = state, why, visit
	if p.client != nil {
		p.client.CloseIdleConnections()
	}
	if p.client = nil; visit != nil {
		p.client = over(visit)
	}
	close(p.change)
	p.change = make(chan struct{})
	asleep := p.asleep
	p.mu.Unlock()
	if asleep && visit != nil {
		visit.Close()
	}
	if !same && p.ctx.Err() == nil {
		p.news.State(state, why)
	}
}

// The pauses between two tries. A person who looks at the phone waits for them.
var pauses = []time.Duration{0, time.Second, 2 * time.Second, 5 * time.Second, 10 * time.Second, 20 * time.Second}

func (p *Phone) keep() {
	for try := 0; ; {
		p.mu.Lock()
		asleep := p.asleep
		p.mu.Unlock()
		pause := time.After(pauses[min(try, len(pauses)-1)])
		if asleep {
			pause = nil
		}
		select {
		case <-p.ctx.Done():
			return
		case <-p.wake:
			try = 0
		case <-pause:
		}
		if p.ctx.Err() != nil {
			return
		}
		if try == 0 {
			p.set(Calling, "", nil)
		}
		ctx, cancel := context.WithCancel(p.ctx) // the line ends with it, so only the call has a limit
		late := time.AfterFunc(40*time.Second, cancel)
		visit, err := call(ctx, p.k)
		late.Stop()
		cancelled := p.ctx.Err() != nil
		if err != nil {
			cancel()
			switch {
			case cancelled:
				return
			case out(err):
				p.set(Out, sentence(err), nil)
				return
			}
			p.set(Away, sentence(err), nil)
			try++
			continue
		}
		since := time.Now()
		p.set(Up, "", visit)
		p.listen(visit)
		visit.Close()
		cancel()
		if p.ctx.Err() != nil {
			return
		}
		p.set(Calling, "", nil)
		if try = 1; time.Since(since) > 10*time.Second {
			try = 0
		}
	}
}

// listen hears what is new until the line ends.
func (p *Phone) listen(visit *line.Visit) {
	client := over(visit)
	defer client.CloseIdleConnections()
	for {
		req, err := http.NewRequestWithContext(p.ctx, http.MethodGet, "http://agenity/api/v1/events/stream", nil)
		if err != nil {
			return
		}
		if resp, err := client.Do(req); err == nil {
			if resp.StatusCode == http.StatusOK {
				events(resp.Body, p.news.Event)
			}
			_ = resp.Body.Close()
		}
		select {
		case <-visit.Done():
			return
		case <-p.ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// events reads a stream of server-sent events until it ends.
func events(from io.Reader, tell func(kind, data string)) {
	lines := bufio.NewScanner(from)
	lines.Buffer(nil, 4<<20)
	kind, data := "", []string(nil)
	for lines.Scan() {
		field, value, _ := strings.Cut(lines.Text(), ":")
		value = strings.TrimPrefix(value, " ")
		switch {
		case lines.Text() == "":
			if len(data) > 0 {
				tell(cmp.Or(kind, "message"), strings.Join(data, "\n"))
			}
			kind, data = "", nil
		case field == "event":
			kind = value
		case field == "data":
			data = append(data, value)
		}
	}
}

// Ask asks Agenity one thing and waits for the answer. While the line is on its way it waits
// for that too. A message that did not go out is an error in words for the person.
func (p *Phone) Ask(method, path, body string) (*Answer, error) {
	return p.ask(time.Minute, question{method: method, path: path, kind: "application/json", body: []byte(body)})
}

// Sound is Ask with a sound, or for one. kind is what the body is, and before are the last words
// that the person said before it, as encodeURIComponent makes them, for who writes the sound down.
// It is over after so many milliseconds, also in Agenity: the phone does it itself then.
func (p *Phone) Sound(path, kind, before string, body []byte, most int) (*Answer, error) {
	// The phone lends the body only until this returns, and a call that was given up may still read it.
	return p.ask(time.Duration(most)*time.Millisecond, question{http.MethodPost, path, kind, before, bytes.Clone(body)})
}

func (p *Phone) ask(most time.Duration, q question) (*Answer, error) {
	ctx, cancel := context.WithTimeout(p.ctx, most)
	defer cancel()
	soon := time.After(20 * time.Second)
	for {
		p.mu.Lock()
		client, change, state, why := p.client, p.change, p.state, p.why
		p.mu.Unlock()
		if client != nil {
			a, err := q.over(ctx, client)
			if err == nil {
				return a, nil
			}
			// What has not gone out, and what only reads, is asked again on the next line.
			if ctx.Err() != nil || q.method != http.MethodGet && !errors.Is(err, line.ErrBroken) {
				return nil, errors.New("The line broke. Please try it again.")
			}
			select {
			case <-change:
			case <-soon:
				return nil, errors.New("The line broke. Please try it again.")
			case <-ctx.Done():
				return nil, errors.New("The line broke. Please try it again.")
			}
			continue
		}
		if state == Out {
			return nil, errors.New(why)
		}
		select {
		case <-change:
		case <-soon:
			return nil, errors.New(cmp.Or(why, "There is no way to your Agenity now."))
		case <-ctx.Done():
			return nil, errors.New("There is no way to your Agenity now.")
		}
	}
}

func ask(ctx context.Context, client *http.Client, method, path, body string) (*Answer, error) {
	return question{method: method, path: path, kind: "application/json", body: []byte(body)}.over(ctx, client)
}

type question struct {
	method, path string
	kind, before string // see Phone.Sound
	body         []byte
}

func (q question) over(ctx context.Context, client *http.Client) (*Answer, error) {
	req, err := http.NewRequestWithContext(ctx, q.method, "http://agenity"+q.path, bytes.NewReader(q.body))
	if err != nil {
		return nil, err
	}
	if len(q.body) > 0 {
		req.Header.Set("Content-Type", q.kind)
	}
	if q.before != "" {
		req.Header.Set("X-Said-Before", q.before)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	return &Answer{Status: resp.StatusCode, Body: b}, nil
}
