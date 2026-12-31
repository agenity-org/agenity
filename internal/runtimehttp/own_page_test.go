package runtimehttp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/gorilla/websocket"
)

// asker is somebody who asks, by what a browser and the proxies put into the headers.
// Chromium 151 was measured: it sends no Sec-Fetch-Site for a WebSocket, and none to a
// plain http address that is not localhost.
type asker struct {
	name    string
	refused string            // one of these, or never ("")
	header  map[string]string // %s is the address of the daemon
}

const (
	both = "in both modes"
	none = "none" // only in this mode
)

func (a asker) refusedIn(mode string) bool {
	return a.refused == both || mode == none && a.refused == none
}

func at(host, origin string) map[string]string {
	return map[string]string{"Host": host, "Origin": origin}
}

var askers = []asker{
	{"a program", "", nil},
	{"a program that names its host as the origin", "", map[string]string{"Origin": "ws://%s"}},
	{"a program that names a full name as the origin", "", at("agenity.example", "ws://agenity.example")},
	{"the own page", "", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "http://%s"}},
	{"the own page, a GET", "", map[string]string{"Sec-Fetch-Site": "same-origin"}},
	{"the own page, a WebSocket or plain http", "", map[string]string{"Origin": "http://%s"}},
	{"a person who types the address", "", map[string]string{"Sec-Fetch-Site": "none"}},
	{"the own page behind a proxy that changes Host", "", map[string]string{"Origin": "https://agenity.test", "X-Forwarded-Host": "agenity.test"}},
	{"the own page behind two proxies", "", map[string]string{"Origin": "https://agenity.test", "X-Forwarded-Host": "agenity.test, inner.example"}},
	{"the own page behind a proxy that hides the address, https", "", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": "https://agenity.example"}},

	{"the own page behind a proxy that hides the address, a WebSocket", both, map[string]string{"Origin": "https://agenity.example"}},
	{"the own page behind a proxy that names an inner address too", "", map[string]string{"Origin": "http://%s", "X-Forwarded-Host": "inner.example"}},
	{"the own page behind a proxy that adds the port of https", "", at("agenity.test:443", "https://agenity.test")},
	{"the own page behind a proxy that adds the port of http", "", at("10.0.0.7:80", "http://10.0.0.7")},
	{"the own page behind a proxy that adds the port and changes Host", "", map[string]string{"Origin": "https://agenity.test", "X-Forwarded-Host": "agenity.test:443"}},

	{"the own page at an IP address", "", at("10.0.0.7:8080", "http://10.0.0.7:8080")},
	{"the own page at an IPv6 address", "", at("[fd00::7]:8080", "http://[fd00::7]:8080")},
	{"the own page at localhost", "", at("localhost:8080", "http://localhost:8080")},
	{"the own page at the short name of a machine", "", at("workshop:8080", "http://workshop:8080")},
	{"the own page at .localhost", "", at("agenity.localhost:8080", "http://agenity.localhost:8080")},
	{"the own page at .local", "", at("workshop.local:8080", "http://workshop.local:8080")},
	{"the own page at .local, with the dot at its end", "", at("workshop.local.:8080", "http://workshop.local.:8080")},
	{"the own page at .lan", "", at("workshop.lan:8080", "http://workshop.lan:8080")},
	{"the own page at .internal", "", at("workshop.internal:8080", "http://workshop.internal:8080")},
	{"the own page at .home.arpa", "", at("workshop.home.arpa:8080", "http://workshop.home.arpa:8080")},
	{"the own page at .test", "", at("agenity.test:8080", "http://agenity.test:8080")},
	{"the own page at a full name over https", "", map[string]string{"Host": "agenity.example", "Origin": "https://agenity.example", "Sec-Fetch-Site": "same-origin"}},
	{"the own page at a full name over https, an older Safari", "", map[string]string{"Host": "agenity.example", "Origin": "https://agenity.example", "X-Agenity-Page": "1"}},
	{"the own page at a full name over https, a WebSocket", "", map[string]string{"Host": "agenity.example", "Origin": "https://agenity.example", "Cookie": "other=1; __Host-agenity-https=1"}},
	{"a full name over https, with a cookie that every page can set", none, map[string]string{"Host": "agenity.example", "Origin": "https://agenity.example", "Cookie": "agenity-https=1; other=__Host-agenity-https=1"}},
	{"a full name over plain http, with the cookie", none, map[string]string{"Host": "agenity.example", "Origin": "http://agenity.example", "Cookie": "__Host-agenity-https=1"}},
	{"a full name over https, without Sec-Fetch-Site", none, at("agenity.example", "https://agenity.example")},
	{"a full name over https, with a password that the browser adds", none, map[string]string{"Host": "agenity.example", "Origin": "https://agenity.example", "Authorization": "Basic eDp4"}},
	{"a full name over https, with a token", none, map[string]string{"Host": "agenity.example", "Origin": "https://agenity.example", "Authorization": "Bearer x"}},
	{"a full name over plain http", none, at("agenity.example:8080", "http://agenity.example:8080")},
	{"a full name over plain http, with the header of the dashboard", none, map[string]string{"Host": "agenity.example:8080", "Origin": "http://agenity.example:8080", "X-Agenity-Page": "1"}},
	{"a full name over plain http, with the dot at its end", none, at("workshop.lan.example.:8080", "http://workshop.lan.example.:8080")},
	{"a full name over plain http, behind a proxy", none, map[string]string{"Origin": "http://agenity.example", "X-Forwarded-Host": "agenity.example"}},

	{"another website", both, map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://foreign.example"}},
	{"another website, the usual port", both, at("agenity.example:443", "https://foreign.example")},
	{"the port of http beside https", both, at("agenity.example:80", "https://agenity.example")},
	{"the port of https beside http", both, at("10.0.0.7:443", "http://10.0.0.7")},
	{"another website, a WebSocket or plain http", both, map[string]string{"Origin": "https://foreign.example"}},
	{"another website, a picture", both, map[string]string{"Sec-Fetch-Site": "cross-site"}},
	{"another website, behind a proxy", both, map[string]string{"Origin": "https://foreign.example", "X-Forwarded-Host": "agenity.example"}},
	{"another subdomain", both, map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "https://other.agenity.example"}},
	{"another subdomain, a picture", both, map[string]string{"Sec-Fetch-Site": "same-site"}},
	{"another port", both, map[string]string{"Origin": "http://127.0.0.1:1"}},
	{"a frame without an origin", both, map[string]string{"Origin": "null"}},
}

func TestOnlyTheOwnPageUsesTheAPI(t *testing.T) {
	const token = "the-token"
	for mode, local := range map[string]bool{none: false, "local": true} {
		s, _, _ := bareServer(t)
		s.Dashboard = fstest.MapFS{"index.html": {Data: []byte("the first page")}, "app/index.html": {Data: []byte("the dashboard")}, "_astro/a.js": {Data: []byte("code")}}
		if local {
			s.AuthToken = token
		}
		server := httptest.NewServer(s.Handler())
		t.Cleanup(server.Close)
		for _, c := range []struct {
			ask    string // the method, the path, and whether it is a WebSocket
			answer int    // to whoever is no foreign page
			open   bool   // to foreign pages too
		}{
			{"GET /api/v1/sessions", 200, false},
			{"HEAD /api/v1/sessions", 405, false},
			{"POST /api/v1/sessions", 400, false},
			{"DELETE /api/v1/sessions/x", 404, false},
			{"OPTIONS /api/v1/sessions", 405, false},
			{"PUT /api/v1/teams/x/canon", 400, false},
			{"PATCH /api/v1/sessions/x/icon", 400, false},
			{"GET /api-v08/v1/sessions", 200, false},
			{"POST /api-v08/v1/sessions", 400, false},
			{"GET /api/v1/sessions/x/attach WebSocket", 404, false},
			{"GET /api-v08/v1/sessions/x/attach WebSocket", 404, false},
			{"GET /api/v1/runners/register WebSocket", 101, false},
			{"GET /api/v1/events/stream", 200, false},
			{"GET /api/v1/teams/x/stream", 200, false},
			{"GET /api/v1/unknown", 404, false},
			{"POST /webrtc/offer", 400, false},
			{"POST /webrtc/ice", 400, false},
			{"POST /jsonrpc", 410, false},
			{"POST /app/", 200, false},
			{"GET /app/ WebSocket", 200, false}, // there is none, but should there be one
			{"GET /", 302, true},
			{"GET /app/", 200, true},
			{"HEAD /app/", 200, true},
			{"GET /_astro/a.js", 200, true},
			{"GET /healthz", 200, true},
			{"GET /a2a/x/.well-known/agent-card.json", 404, true},
		} {
			for _, who := range askers {
				for _, sent := range []string{"", token} {
					want := c.answer
					if local && sent == "" && (strings.Contains(c.ask, " /api") || strings.Contains(c.ask, " /webrtc")) {
						want = http.StatusUnauthorized
					}
					if who.refusedIn(mode) && !c.open {
						want = http.StatusForbidden
					}
					code, header, body := ask(t, server.URL, c.ask, sent, who.header)
					if code != want {
						t.Errorf("mode %s, token %q: %s, %s: %d, want %d %s", mode, sent, c.ask, who.name, code, want, body)
					}
					if code == http.StatusForbidden && !strings.HasPrefix(c.ask, "HEAD") {
						saysWhatToDo(t, body, who, strings.TrimPrefix(server.URL, "http://"))
					}
					if frames := header.Get("Content-Security-Policy") + " " + header.Get("X-Frame-Options"); code != http.StatusSwitchingProtocols && frames != "frame-ancestors 'none'; frame-src about: DENY" {
						t.Errorf("mode %s: %s, %s: another page can show the answer %d in a frame: %q", mode, c.ask, who.name, code, frames)
					}
					for name := range header {
						if strings.HasPrefix(name, "Access-Control-") {
							t.Errorf("%s, %s: the answer has %s", c.ask, who.name, name)
						}
					}
				}
			}
		}
	}
}

// The page gets the cookie with its first answer, before it opens a terminal, and once.
func TestThePageGetsTheCookieThatShowsHTTPS(t *testing.T) {
	s, _, _ := bareServer(t)
	page := map[string]string{"Host": "agenity.example", "Sec-Fetch-Site": "same-origin", "X-Agenity-Page": "1"}
	later := maps.Clone(page)
	later["Cookie"] = "__Host-agenity-https=1"
	for _, c := range []struct {
		name, token string
		header      map[string]string
		want        []string
	}{
		{"the page", "", page, []string{"__Host-agenity-https=1; Path=/; HttpOnly; Secure; SameSite=Strict"}},
		{"the page that has it", "", later, nil},
		{"the page where one signs in with the token", "the-token", page, nil},
		{"a program", "", nil, nil},
		{"another website", "", map[string]string{"Sec-Fetch-Site": "cross-site", "X-Agenity-Page": "1"}, nil},
	} {
		s.AuthToken = c.token
		server := httptest.NewServer(s.Handler())
		_, header, _ := ask(t, server.URL, "GET /api/v1/sessions", c.token, c.header)
		if got := header.Values("Set-Cookie"); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		server.Close()
	}
}

// saysWhatToDo looks at the answer to a person whose own page is refused.
func saysWhatToDo(t *testing.T, body string, who asker, host string) {
	t.Helper()
	if own := who.header["Host"]; own != "" {
		host = own
	}
	wants := []string{host, "in the header Host or X-Forwarded-Host"}
	if who.refused != both {
		wants = []string{who.header["Origin"], "over https,", "IP address", "sign-in token"}
		if strings.HasPrefix(who.header["Origin"], "https:") {
			wants = []string{who.header["Origin"], "load it again", "cookies"}
		}
	} else if who.header["Origin"] == "" {
		wants = append(wants, "asked for another page, and")
	}
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("%s: no %q in %q", who.name, want, body)
		}
	}
}

// ask sends one request as it stands in the table.
func ask(t *testing.T, url, what, token string, header map[string]string) (int, http.Header, string) {
	t.Helper()
	method, path, _ := strings.Cut(what, " ")
	path, socket := strings.CutSuffix(path, " WebSocket")
	r, err := http.NewRequestWithContext(t.Context(), method, url+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "text/plain;charset=UTF-8")
	}
	if socket {
		for name, value := range map[string]string{"Connection": "Upgrade", "Upgrade": "websocket", "Sec-WebSocket-Version": "13", "Sec-WebSocket-Key": "AAAAAAAAAAAAAAAAAAAAAA=="} {
			r.Header.Set(name, value)
		}
	}
	for name, value := range header {
		r.Header.Set(name, strings.ReplaceAll(value, "%s", r.URL.Host))
	}
	r.Host = r.Header.Get("Host")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultTransport.RoundTrip(r)
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 400 { // a stream has no end
		return resp.StatusCode, resp.Header, ""
	}
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, string(body)
}

// The same askers and what it is about: the start of an agent and its terminal.
func TestAForeignPageGetsNoShell(t *testing.T) {
	s, home, _ := bareServer(t)
	server := httptest.NewServer(s.Handler())
	t.Cleanup(server.Close)
	t.Cleanup(func() { s.rt.Shutdown(20 * time.Second) })
	host := strings.TrimPrefix(server.URL, "http://")
	start := func(name string, header http.Header) int {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"name": name, "agent": "sovereign-shell", "cwd": home})
		r, err := http.NewRequest(http.MethodPost, server.URL+"/api/v1/sessions", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Header, r.Host = header.Clone(), header.Get("Host")
		r.Header.Set("Content-Type", "text/plain;charset=UTF-8")
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	if code := start("the-persons", http.Header{}); code != http.StatusCreated {
		t.Fatalf("the person's own agent: %d", code)
	}
	for i, who := range askers {
		t.Run(who.name, func(t *testing.T) {
			header := http.Header{}
			for name, value := range who.header {
				header.Set(name, strings.ReplaceAll(value, "%s", host))
			}
			name, want, refused := fmt.Sprintf("agent-%d", i), http.StatusCreated, who.refusedIn(none)
			if refused {
				want = http.StatusForbidden
			}
			code := start(name, header)
			if sess, _ := s.rt.Get(name); code != want || (sess == nil) != refused {
				t.Errorf("a start: %d, want %d, and there is an agent: %v", code, want, sess != nil)
			}

			conn, resp, err := websocket.DefaultDialer.Dial("ws://"+host+"/api/v1/sessions/the-persons/attach", header)
			if who.refusedIn(none) {
				if err == nil {
					_ = conn.Close()
					t.Fatal("the terminal is open")
				}
				if resp == nil || resp.StatusCode != http.StatusForbidden {
					t.Errorf("the terminal: %v %v", resp, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("the terminal: %v %v", resp, err)
			}
			defer func() { _ = conn.Close() }()
			typed := filepath.Join(home, name)
			if err := conn.WriteMessage(websocket.BinaryMessage, []byte("echo here > '"+typed+"'\n")); err != nil {
				t.Fatal(err)
			}
			for limit := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
				if _, err := os.Stat(typed); err == nil {
					break
				}
				if time.Now().After(limit) {
					t.Fatal("what was typed did not reach the shell")
				}
			}
		})
	}
}

// The person whose proxy hides the address reads why, where Agenity runs. Another page
// that asks without end neither fills that terminal nor hides the line.
func TestTheTerminalSaysWhoWasRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) { // it has a clock of its own
		var terminal bytes.Buffer
		h := ownPageOnly(http.NotFoundHandler(), false, &terminal)
		asks := func(page string) {
			r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8083/api/v1/sessions/x/attach?token=secret", nil)
			r.Header.Set("Origin", page)
			h.ServeHTTP(httptest.NewRecorder(), r)
		}
		says := func(lines int, wants ...string) {
			t.Helper()
			said := terminal.String()
			terminal.Reset()
			if strings.Count(said, "\n") != lines {
				t.Errorf("not %d lines: %q", lines, said)
			}
			for _, want := range wants {
				if !strings.Contains(said, want) {
					t.Errorf("no %q in %q", want, said)
				}
			}
			for _, never := range []string{"secret", "\x1b"} {
				if strings.Contains(said, never) {
					t.Errorf("%q in %q", never, said)
				}
			}
		}
		var together sync.WaitGroup
		for range 50 {
			together.Go(func() { asks("https://foreign.example\x1b[2J") })
		}
		together.Wait()
		says(1, "https://foreign.example", "127.0.0.1:8083", "Host or X-Forwarded-Host")
		asks("https://agenity.example")
		says(1, "https://agenity.example")
		for i := range 50 {
			asks(fmt.Sprintf("https://foreign-%d.example", i))
		}
		says(8)
		time.Sleep(time.Minute - time.Nanosecond)
		asks("https://agenity.example")
		says(0)
		time.Sleep(time.Nanosecond)
		asks("https://agenity.example")
		says(1, "https://agenity.example")
	})
}

// The dev server of the dashboard is a proxy too. In Vite a target that is only a text
// changes Host as well.
func TestTheDevServerKeepsHost(t *testing.T) {
	config, err := os.ReadFile("../../web/astro.config.mjs")
	if err != nil {
		t.Fatal(err)
	}
	if changes := regexp.MustCompile(`changeOrigin:.*|'/api[^']*':\s*[^{\s].*`).FindString(string(config)); changes != "" || !strings.Contains(string(config), "'/api': {") {
		t.Errorf("web/astro.config.mjs changes Host, and then npm run dev opens no terminal: %q", changes)
	}
}
