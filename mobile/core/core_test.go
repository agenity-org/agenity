package core

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/phones"
	"github.com/agenity-org/agenity/internal/rooms"
)

func TestMain(m *testing.M) {
	servers = []webrtc.ICEServer{{}} // nobody is asked for the way
	pauses = []time.Duration{0, 50 * time.Millisecond, 200 * time.Millisecond}
	os.Exit(m.Run())
}

// home is an Agenity that phones reach over a hub, both on this machine, or by its own address.
type home struct {
	*phones.Phones
	o      phones.Options
	hub    atomic.Pointer[rooms.Hub]
	door   atomic.Pointer[http.Handler] // its own, nil when there is only the hub
	url    string
	breaks func()
	news   chan string // is sent on the stream of the events

	keeps   atomic.Pointer[chan struct{}] // hears of a phone that says its name and gets no answer
	chats   atomic.Pointer[string]
	written chan string   // what the person has written into a chat
	hungUp  chan struct{} // the phone has not waited for the end
}

func newHome(t *testing.T) *home { return newHomeAt(t, false) }

// ways runs a test over a hub, and by an address of its own.
func ways(t *testing.T, test func(t *testing.T, h *home)) {
	t.Run("hub", func(t *testing.T) { test(t, newHomeAt(t, false)) })
	t.Run("own address", func(t *testing.T) { test(t, newHomeAt(t, true)) })
}

func newHomeAt(t *testing.T, own bool) *home {
	t.Helper()
	h := &home{news: make(chan string, 8), written: make(chan string, 8), hungUp: make(chan struct{}, 8)}
	h.hub.Store(rooms.NewHub())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if door := h.door.Load(); door != nil {
			(*door).ServeHTTP(w, r)
			return
		}
		h.hub.Load().ServeHTTP(w, r)
	}))
	t.Cleanup(func() { srv.CloseClientConnections(); srv.Close() })
	h.url, h.breaks = srv.URL, srv.CloseClientConnections
	h.o = phones.Options{Dir: t.TempDir(), Hub: srv.URL, ICE: servers}
	if own {
		h.o.Hub, h.o.Address = "", srv.URL
	}
	h.starts(t)
	t.Cleanup(func() { h.Close() })
	return h
}

func (h *home) starts(t *testing.T) {
	t.Helper()
	p, err := phones.New(h.o)
	if err != nil {
		t.Fatal(err)
	}
	h.Phones = p
	if door := p.Door(); door != nil {
		h.door.Store(&door)
		h.breaks() // a phone that came back too early waits at the one that has ended, which a program does not leave behind
	}
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /api/v1/phone", func(w http.ResponseWriter, r *http.Request) {
		if keeps := h.keeps.Load(); keeps != nil {
			*keeps <- struct{}{}
			<-r.Context().Done()
			return
		}
		var a struct{ Name string }
		is, known := p.Asking(r.Context())
		if json.NewDecoder(r.Body).Decode(&a) != nil || !known || p.Name(is.ID, a.Name) != nil {
			w.WriteHeader(http.StatusBadRequest)
		}
	})
	mux.HandleFunc("GET /who", func(w http.ResponseWriter, r *http.Request) {
		is, _ := p.Asking(r.Context())
		_, _ = io.WriteString(w, is.Name)
	})
	mux.HandleFunc("POST /echo", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = io.Copy(w, r.Body)
	})
	mux.HandleFunc("POST /sound", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.WriteHeader(http.StatusAccepted)
		_, _ = fmt.Fprintf(w, "%s|%s|", r.Header.Get("Content-Type"), r.Header.Get("X-Said-Before"))
		_, _ = w.Write(body)
	})
	mux.HandleFunc("POST /silent", func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
		h.hungUp <- struct{}{}
	})
	mux.HandleFunc("GET /api/v1/events/stream", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case one := <-h.news:
				fmt.Fprint(w, one)
				w.(http.Flusher).Flush()
			}
		}
	})
	h.chatRoutes(mux)
	go p.Serve(mux)
}

func (h *home) code(t *testing.T) string {
	t.Helper()
	link, _, _, err := h.Invite(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !IsCode(link) || !strings.HasPrefix(link, h.url+"/phone#") {
		t.Fatalf("this is no code: %s", link)
	}
	return link
}

// heard keeps what the app hears.
type heard struct {
	states chan string
	events chan string
}

func (h heard) State(state, why string) { h.states <- state + "|" + why }
func (h heard) Event(kind, data string) { h.events <- kind + "|" + data }

func opens(t *testing.T, connection string) (*Phone, heard) {
	t.Helper()
	h := heard{make(chan string, 100), make(chan string, 100)}
	p, err := Open(connection, h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p, h
}

func waits(t *testing.T, from chan string, want string) string {
	t.Helper()
	late := time.After(40 * time.Second)
	for {
		select {
		case one := <-from:
			if strings.HasPrefix(one, want) {
				return one
			}
		case <-late:
			t.Fatalf("%q did not come", want)
		}
	}
}

func asks(t *testing.T, p *Phone, method, path, body, want string) {
	t.Helper()
	a, err := p.Ask(method, path, body)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	if a.Text() != want {
		t.Fatalf("%s %s: %d %q, not %q", method, path, a.Status, a.Text(), want)
	}
}

func TestAPhoneComesInOnceWithTheCodeAndThenWithItsKey(t *testing.T) {
	ways(t, comesInOnce)
}

func comesInOnce(t *testing.T, h *home) {
	link := h.code(t)
	connection, err := Connect(link, "  My\nphone ")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(connection, "token\":\"") && !strings.Contains(connection, `"token":""`) {
		t.Error("the code is kept, and is not needed any more")
	}
	if all := h.List(); len(all) != 1 || all[0].Name != "My phone" {
		t.Fatalf("the phones are %+v", all)
	}
	if _, err := Connect(link, "another one"); err == nil || !strings.Contains(err.Error(), "used already") && !strings.Contains(err.Error(), "does not answer") {
		t.Errorf("the code works a second time: %v", err)
	}

	p, says := opens(t, connection)
	waits(t, says.states, Up)
	asks(t, p, "GET", "/who", "", "My phone")
	asks(t, p, "POST", "/echo", strings.Repeat("ş", 300_000), strings.Repeat("ş", 300_000))
	h.news <- "event: chats\ndata: {}\n\n"
	waits(t, says.events, "chats|{}")
	h.news <- "data: {\"a\":\ndata: 1}\n\n"
	waits(t, says.events, "message|{\"a\":\n1}")

	// Agenity starts again, and nobody does anything on the phone.
	h.Close()
	waits(t, says.states, Calling)
	h.starts(t)
	waits(t, says.states, Up)
	asks(t, p, "GET", "/who", "", "My phone")

	// The app leaves the screen and comes back.
	p.Sleep()
	for end := time.Now().Add(10 * time.Second); h.List()[0].Here; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the phone sleeps, and its line is still there")
		}
	}
	p.Wake()
	asks(t, p, "GET", "/who", "", "My phone")

	// The person takes it out.
	if was, err := h.Remove(h.List()[0].ID); !was || err != nil {
		t.Fatal(was, err)
	}
	if one := waits(t, says.states, Out); !strings.Contains(one, "Connect it again") {
		t.Errorf("the phone does not say what to do: %s", one)
	}
	if _, err := p.Ask("GET", "/who", ""); err == nil {
		t.Error("a phone that is out can still ask")
	}
	// Also after Agenity has started again.
	h.Close()
	h.starts(t)
	if len(h.List()) != 0 {
		t.Error("the phone is back")
	}
}

func TestASoundGoesAndComesAsItIs(t *testing.T) {
	ways(t, func(t *testing.T, h *home) {
		connection, err := Connect(h.code(t), "a")
		if err != nil {
			t.Fatal(err)
		}
		p, says := opens(t, connection)
		waits(t, says.states, Up)
		sound := make([]byte, 300_000) // about six seconds of a voice
		for i := range sound {
			sound[i] = byte(i * 31 / 7)
		}
		began := time.Now()
		a, err := p.Sound("/sound", "audio/wav", "%C5%9Fimdi%20yes", sound, 20_000)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%d bytes went and came in %v", len(sound), time.Since(began))
		if want := append([]byte("audio/wav|%C5%9Fimdi%20yes|"), sound...); a.Status != http.StatusAccepted || !bytes.Equal(a.Body, want) {
			t.Errorf("%d, %d bytes: %.60q", a.Status, len(a.Body), a.Body)
		}

		// Who does not answer in time is not waited for, and hears that nobody waits.
		began = time.Now()
		if a, err := p.Sound("/silent", "audio/wav", "", sound, 300); err == nil {
			t.Errorf("an answer: %+v", a)
		}
		if took := time.Since(began); took > 3*time.Second {
			t.Errorf("it waited %v", took)
		}
		select {
		case <-h.hungUp:
		case <-time.After(10 * time.Second):
			t.Error("Agenity goes on for nobody")
		}
		// Nor for a line that does not come back.
		h.Close()
		waits(t, says.states, Calling)
		began = time.Now()
		if _, err := p.Sound("/sound", "audio/wav", "", sound, 300); err == nil || time.Since(began) > 3*time.Second {
			t.Errorf("without a line: %v after %v", err, time.Since(began))
		}
	})
}

func TestWhatIsKeptOfThePhonesIsForNobodyElse(t *testing.T) {
	h := newHome(t)
	h.code(t)
	if _, err := os.Stat(filepath.Join(h.o.Dir, "phones.json")); err == nil {
		t.Error("a code that waits is written down")
	}
	if _, err := Connect(h.code(t), "a"); err != nil {
		t.Fatal(err)
	}
	f, err := os.Stat(filepath.Join(h.o.Dir, "phones.json"))
	if err != nil || f.Mode().Perm() != 0o600 {
		t.Errorf("the file is %v, %v", f, err)
	}
}

func TestANewCodeEndsTheOneBefore(t *testing.T) {
	h := newHome(t)
	old := h.code(t)
	now := h.code(t)
	if _, err := Connect(old, "old"); err == nil {
		t.Error("the old code still works")
	}
	if _, err := Connect(now, "now"); err != nil {
		t.Errorf("the new one does not: %v", err)
	}
}

func TestAWrongCodeIsSaidInWords(t *testing.T) {
	for _, link := range []string{"", "https://example.org", "https://hub.example/phone#abc", "https://hub.example/phone#e30"} {
		if IsCode(link) {
			t.Errorf("%q is a code", link)
		}
		if _, err := Connect(link, "a"); err == nil || !strings.Contains(err.Error(), "Settings, then Phones") {
			t.Errorf("%q: %v", link, err)
		}
	}
	if _, err := Open("{}", heard{}); err == nil {
		t.Error("nothing is enough for a connection")
	}
}

// codeFor is a code that leads to this address.
func codeFor(address, token string) string {
	b, _ := json.Marshal(line.Door{As: "a", Token: token, Key: "SHA256:abc", To: "hub+" + address})
	return address + "/phone#" + base64.RawURLEncoding.EncodeToString(b)
}

func TestAnAddressThatIsNoAgenityIsSaidInWords(t *testing.T) {
	for status, want := range map[int]string{200: "no Agenity. Let Agenity show a new code", 302: "no Agenity. Let", 403: "no Agenity. Let", 404: "no Agenity. Let", 405: "no Agenity. Let", 501: "no Agenity. Let", 500: "in a few minutes", 502: "in a few minutes", 503: "in a few minutes"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "http://127.0.0.1:1/")
			w.WriteHeader(status)
			_, _ = io.WriteString(w, "<h1>A page about books</h1>")
		}))
		_, err := Connect(codeFor(srv.URL, "page"), "a")
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), strings.TrimPrefix(srv.URL, "http://")) || strings.Contains(err.Error(), "internet") || strings.Contains(err.Error(), "books") {
			t.Errorf("%d: %v", status, err)
		}
		srv.Close()
	}
	if _, err := Connect(codeFor("http://127.0.0.1:1", "nobody"), "a"); err == nil || !strings.Contains(err.Error(), "have the internet") {
		t.Errorf("nobody there: %v", err)
	}
	if one := sentence(&rooms.Refused{Status: http.StatusTooManyRequests, Words: "Too much at once."}); !strings.HasSuffix(one, "says: Too much at once.") {
		t.Errorf("the no of a hub: %s", one)
	}
}

// connects runs Connect while the test does something else.
func connects(link, name string) chan error {
	end := make(chan error, 1)
	go func() { _, err := Connect(link, name); end <- err }()
	return end
}

func ends(t *testing.T, end chan error) error {
	t.Helper()
	select {
	case err := <-end:
		return err
	case <-time.After(20 * time.Second):
		t.Fatal("the connecting goes on")
		return nil
	}
}

func TestGivingUpEndsTheConnecting(t *testing.T) {
	GiveUp() // there is nothing to end
	asked := make(chan struct{}, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		asked <- struct{}{}
		<-r.Context().Done()
	}))
	defer srv.Close()
	end := connects(codeFor(srv.URL, "silent"), "a")
	<-asked
	GiveUp()
	if err := ends(t, end); err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Errorf("it was given up: %v", err)
	}
	// Another code takes the place of the one that runs.
	first := connects(codeFor(srv.URL, "first"), "a")
	<-asked
	second := connects(codeFor(srv.URL, "second"), "a")
	if err := ends(t, first); err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Errorf("two at the same time: %v", err)
	}
	GiveUp()
	_ = ends(t, second)
}

// Agenity knows the phone already when somebody gives up a moment too late.
func TestACodeWorksAgainAfterGivingUp(t *testing.T) {
	ways(t, func(t *testing.T, h *home) {
		link, keeps := h.code(t), make(chan struct{}, 1)
		h.keeps.Store(&keeps)
		end := connects(link, "a")
		<-keeps
		GiveUp()
		if err := ends(t, end); err == nil {
			t.Fatal("it has come in all the same")
		}
		h.keeps.Store(nil)
		if _, err := Connect(link, "b"); err != nil {
			t.Fatalf("the same code: %v", err)
		}
		GiveUp() // the app has heard of it too late
		connection, err := Connect(link, "c")
		if err != nil {
			t.Fatalf("the same code once more: %v", err)
		}
		if all := h.List(); len(all) != 1 || all[0].Name != "c" {
			t.Errorf("the phones are %+v", all)
		}
		p, _ := opens(t, connection)
		asks(t, p, "GET", "/who", "", "c")
		if _, err := Connect(link, "d"); err == nil {
			t.Error("the code works after the phone has come in")
		}
	})
}

// Without the hub there is no way, and the phone says so and goes on trying.
func TestThePhoneWaitsForTheHub(t *testing.T) {
	h := newHome(t)
	connection, err := Connect(h.code(t), "a")
	if err != nil {
		t.Fatal(err)
	}
	real := h.hub.Load()
	h.Close() // nobody keeps the room
	h.hub.Store(rooms.NewHub())
	p, says := opens(t, connection)
	if one := waits(t, says.states, Away); !strings.Contains(one, "Is it running") {
		t.Errorf("the phone says %s", one)
	}
	h.hub.Store(real)
	h.starts(t)
	waits(t, says.states, Up)
	asks(t, p, "GET", "/who", "", "a")
}
