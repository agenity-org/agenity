package discovery

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// ownHost is a server that Agenity runs itself. It answers with the texts that were laid for it, and
// remembers each login that somebody sends there.
type ownHost struct {
	texts sync.Map
	first atomic.Value // the text that it was asked for first
	asked atomic.Int32
	mu    sync.Mutex
	got   []string
}

func (h *ownHost) proof(context.Context) (path, text string, err error) {
	h.asked.Add(1)
	path, text = "/assets/"+rand.Text(), rand.Text()
	h.first.CompareAndSwap(nil, text)
	h.texts.Store(path, text)
	return path, text, nil
}

func (h *ownHost) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if text, ok := h.texts.Load(r.URL.Path); ok {
		_, _ = io.WriteString(w, text.(string))
		return
	}
	h.notes(r)
}

func (h *ownHost) notes(r *http.Request) {
	if login := r.Header.Get("Authorization"); login != "" {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.got = append(h.got, login)
	}
}

func (h *ownHost) logins() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.got)
}

func listenAt(t *testing.T, at string) net.Listener {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		ln, err := net.Listen("tcp", at)
		if err == nil {
			return ln
		}
		if time.Now().After(end) {
			t.Skipf("the test needs %s: %v", at, err)
		}
	}
}

// serveAt is a server at an address, which is over with end.
func serveAt(t *testing.T, at string, h http.Handler) (address string, end func()) {
	t.Helper()
	srv := httptest.NewUnstartedServer(h)
	srv.Listener.Close()
	srv.Listener = listenAt(t, at)
	srv.Start()
	t.Cleanup(srv.Close)
	return srv.Listener.Addr().String(), srv.Close
}

// sends is a request with a login, on a connection of its own.
func sends(ctx context.Context, address string) error {
	return Ask(ctx, KindGitea, http.MethodGet, "http://"+address+"/api/v1/user", "made-up:login", nil, nil)
}

// both are the two ways of Agenity to look: the system says who listens, or nobody does, as on a Mac.
func both(t *testing.T, test func(t *testing.T, sees bool)) {
	t.Run("the system says who listens", func(t *testing.T) {
		if _, sees := listens("127.0.0.1:1"); !sees {
			t.Skip("it does not here")
		}
		test(t, true)
	})
	t.Run("the system says nothing", func(t *testing.T) {
		defer listenersIn.Store(listenersIn.Swap(&[]string{"/nowhere"}))
		test(t, false)
	})
}

func TestALoginGoesOnlyToAgenitysOwnServer(t *testing.T) {
	both(t, func(t *testing.T, _ bool) {
		for on, listen := range map[string]string{"at one address": "127.0.0.79:0", "at all addresses, as in its container": ":0"} {
			own := &ownHost{}
			address, end := serveAt(t, listen, own)
			_, port, _ := net.SplitHostPort(address)
			address = "127.0.0.79:" + port
			Own("http://"+address, "a folder", own.proof)
			works := func(when string) {
				t.Helper()
				was := own.logins()
				if err := errors.Join(sends(t.Context(), address), Shows(t.Context(), "http://"+address+"/a/b")); err != nil || own.logins() != was+1 {
					t.Errorf("%s, %s: %v, and it has %d logins more", on, when, err, own.logins()-was)
				}
			}
			works("the server is there")
			for what, answers := range map[string]func(w http.ResponseWriter, r *http.Request){
				"says yes to all":          func(http.ResponseWriter, *http.Request) {},
				"says what it was asked":   func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, r.URL.Path) },
				"says what it heard once":  func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, own.first.Load().(string)) },
				"wants a login":            func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) },
				"does not speak that well": func(w http.ResponseWriter, _ *http.Request) { panic(http.ErrAbortHandler) },
			} {
				end()
				other := &ownHost{}
				_, end = serveAt(t, address, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					other.notes(r)
					answers(w, r)
				}))
				for range 2 {
					if err := sends(t.Context(), address); !errors.Is(err, ErrNotOwn) {
						t.Errorf("%s, somebody who %s: %v", on, what, err)
					}
				}
				if err := Shows(t.Context(), "http://"+address); !errors.Is(err, ErrNotOwn) {
					t.Errorf("%s, for git, somebody who %s: %v", on, what, err)
				}
				if n := other.logins(); n > 0 {
					t.Errorf("%s, somebody who %s got %d logins", on, what, n)
				}
			}
			end()
			if err := sends(t.Context(), address); err == nil || errors.Is(err, ErrNotOwn) {
				t.Errorf("%s, nobody is there: %v", on, err)
			}
			_, end = serveAt(t, address, own)
			works("it is there again")
			end()
		}
	})
}

// Somebody who listens there first can let the server take the place and pass the question on to it.
func TestNobodyPassesTheQuestionOn(t *testing.T) {
	if _, sees := listens("127.0.0.1:1"); !sees {
		t.Skip("the system does not say who listens")
	}
	own, other := &ownHost{}, &ownHost{}
	ln := listenAt(t, "127.0.0.79:0")
	address := ln.Addr().String()
	Own("http://"+address, "a folder", own.proof)
	var once sync.Once
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		other.notes(r)
		once.Do(func() {
			ln.Close()
			serveAt(t, address, own)
		})
		resp, err := http.Get("http://" + address + r.URL.Path)
		if err != nil {
			t.Error(err)
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if own.first.Load() != nil && !bytes.Equal(b, []byte(own.first.Load().(string))) {
			t.Errorf("it does not hear the answer: %q", b)
		}
		_, _ = w.Write(b)
	})}
	go srv.Serve(ln)
	defer srv.Close()
	if err := sends(t.Context(), address); err != nil {
		t.Errorf("then the server is there: %v", err)
	}
	if other.logins() != 0 || own.logins() != 1 {
		t.Errorf("who was there first got %d logins, the server %d", other.logins(), own.logins())
	}
}

// While the server ends and starts, others take its place again and again.
func TestNoLoginInBetween(t *testing.T) {
	both(t, func(t *testing.T, _ bool) {
		own, other := &ownHost{}, &ownHost{}
		ln := listenAt(t, "127.0.0.79:0")
		address := ln.Addr().String()
		Own("http://"+address, "a folder", own.proof)
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			for n := range 100 {
				h, was := http.Handler(own), own.logins()
				if n%2 == 1 {
					h = http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { other.notes(r) })
				}
				srv := &http.Server{Handler: h}
				go srv.Serve(ln)
				if n%2 == 1 {
					time.Sleep(3 * time.Millisecond)
				} else { // it goes just when somebody works with it
					for end := time.Now().Add(5 * time.Second); own.logins() == was && time.Now().Before(end); {
						time.Sleep(time.Millisecond)
					}
				}
				srv.Close()
				ln = listenAt(t, address)
			}
			ln.Close()
		}()
		var all sync.WaitGroup
		for range 4 {
			all.Go(func() {
				for {
					select {
					case <-ended:
						return
					default:
						_ = sends(t.Context(), address)
					}
				}
			})
		}
		all.Wait()
		if other.logins() > 0 || own.logins() == 0 {
			t.Errorf("somebody else got %d logins, the server %d", other.logins(), own.logins())
		}
	})
}

// Whoever works with the server all day asks it once: a proof is a file and, with containers, a program.
func TestTheServerShowsItselfOnce(t *testing.T) {
	both(t, func(t *testing.T, sees bool) {
		own := &ownHost{}
		address, end := serveAt(t, "127.0.0.79:0", own)
		Own("http://"+address, "a folder", own.proof)
		Own("http://"+address, "a folder", own.proof) // each time that somebody reads the login
		for n := range int32(3) {
			var all sync.WaitGroup
			for range 5 {
				all.Go(func() {
					if err := errors.Join(sends(t.Context(), address), Shows(t.Context(), "http://"+address)); err != nil {
						t.Error(err)
					}
				})
			}
			all.Wait()
			if asked := own.asked.Load(); sees && asked != n+1 || !sees && asked == 0 {
				t.Errorf("it was asked %d times after %d starts", asked, n+1)
			}
			end()
			_, end = serveAt(t, address, own)
		}
		// Nor is somebody else asked with each request that he does not get.
		end()
		serveAt(t, address, http.NotFoundHandler())
		was := own.asked.Load()
		for range 5 {
			if err := sends(t.Context(), address); !errors.Is(err, ErrNotOwn) {
				t.Errorf("somebody else: %v", err)
			}
		}
		if asked := own.asked.Load() - was; sees && asked != 1 {
			t.Errorf("somebody else was asked %d times", asked)
		}
	})
}

// A proxy is for the way to the servers of others. The way to Agenity's own never leaves the computer.
func TestTheWayToTheOwnServerHasNoProxy(t *testing.T) {
	own, other, proxy := &ownHost{}, &ownHost{}, &ownHost{}
	address, _ := serveAt(t, "127.0.0.79:0", own)
	elsewhere, _ := serveAt(t, "127.0.0.79:0", other)
	between, _ := serveAt(t, "127.0.0.79:0", proxy)
	Own("http://"+address, "a folder", own.proof)
	client := &http.Client{Transport: Way(&http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: between})})}
	for _, to := range []string{address, elsewhere} {
		r, _ := http.NewRequest(http.MethodGet, "http://"+to+"/api/v1/user", nil)
		r.SetBasicAuth("made-up", "login")
		resp, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	if own.logins() != 1 || other.logins() != 0 || proxy.logins() != 1 {
		t.Errorf("the own server got %d logins, the other one %d, the proxy %d", own.logins(), other.logins(), proxy.logins())
	}
}

// When two listen at the address, nobody knows whom a connection reaches.
func TestNoLoginWhereTwoListen(t *testing.T) {
	if _, sees := listens("127.0.0.1:1"); !sees {
		t.Skip("the system does not say who listens")
	}
	together := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) (err error) {
		_ = c.Control(func(fd uintptr) { err = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, 0xf, 1) }) // SO_REUSEPORT of Linux
		return err
	}}
	for range 16 { // the system gives the first connection to one or the other
		own, other, at := &ownHost{}, &ownHost{}, "127.0.0.79:0"
		for _, h := range []http.Handler{own, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { other.notes(r) })} {
			ln, err := together.Listen(t.Context(), "tcp", at)
			if err != nil {
				t.Fatal(err)
			}
			at = ln.Addr().String()
			srv := &http.Server{Handler: h}
			go srv.Serve(ln)
			defer srv.Close()
		}
		Own("http://"+at, "a folder", own.proof)
		for range 3 {
			if err := sends(t.Context(), at); !errors.Is(err, ErrNotOwn) {
				t.Errorf("two listen: %v", err)
			}
		}
		if own.logins()+other.logins() > 0 {
			t.Errorf("the server got %d logins, the other one %d", own.logins(), other.logins())
		}
	}
}

// The server can lie in another folder than before, at the same address.
func TestTheServerOfAnotherFolder(t *testing.T) {
	both(t, func(t *testing.T, _ bool) {
		own := &ownHost{}
		address, _ := serveAt(t, "127.0.0.79:0", own)
		Own("http://"+address, "the former folder", (&ownHost{}).proof)
		Own("http://"+address, "its folder", own.proof)
		if err := sends(t.Context(), address); err != nil || own.logins() != 1 {
			t.Errorf("%v, and it got %d logins", err, own.logins())
		}
	})
}

// Somebody who takes the question and says nothing holds up nobody who has gone.
func TestNobodyWaitsForSomebodySilent(t *testing.T) {
	both(t, func(t *testing.T, _ bool) {
		ln := listenAt(t, "127.0.0.79:0")
		defer ln.Close()
		Own("http://"+ln.Addr().String(), "a folder", (&ownHost{}).proof)
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		began := time.Now()
		if err := Shows(ctx, "http://"+ln.Addr().String()); err == nil || time.Since(began) > ownAnswers/2 {
			t.Errorf("after %v: %v", time.Since(began), err)
		}
	})
}

// A server that Agenity does not run is asked for nothing.
func TestOtherServersAreNotAsked(t *testing.T) {
	h, paths := &ownHost{}, atomic.Int32{}
	// The other tests enter theirs at 127.0.0.79 as Agenity's own, and the system can give one of those ports out again.
	address, _ := serveAt(t, "127.0.0.80:0", http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		paths.Add(1)
		h.notes(r)
	}))
	if err := errors.Join(Shows(t.Context(), "http://"+address), Shows(t.Context(), "https://git.example.org/a/b"), sends(t.Context(), address)); err != nil {
		t.Error(err)
	}
	if h.logins() != 1 || paths.Load() != 1 {
		t.Errorf("%d requests, %d logins", paths.Load(), h.logins())
	}
}

func TestTheTablesOfTheSystem(t *testing.T) {
	if b := []byte{1, 0}; b[0] != 1 { // the texts are those of a computer that begins with the small end
		t.Skip()
	}
	for text, want := range map[string]string{
		"0100007F:5BB8":                         "127.0.0.1:23480",
		"00000000:0BB8":                         "0.0.0.0:3000",
		"00000000000000000000000000000000:0BB8": "[::]:3000",
		"00000000000000000000000001000000:0BB8": "[::1]:3000",
		"0000000000000000FFFF00000100007F:0BB8": "127.0.0.1:3000",
	} {
		if at, ok := tableAddress(text); !ok || at != netip.MustParseAddrPort(want) {
			t.Errorf("%s is %v, want %s", text, at, want)
		}
	}
	for _, text := range []string{"", "local_address", "0100007F", "0100007F:", "0100:5BB8", "0100007G:5BB8"} {
		if at, ok := tableAddress(text); ok {
			t.Errorf("%q is %v", text, at)
		}
	}
	if !strings.Contains((*listenersIn.Load())[0], "/proc/") {
		t.Error("another test has left its table")
	}
}
