package runtimehttp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime/pprof"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/agenity-org/agenity/internal/runtime"
)

// agentThatRuns starts a shell with a script, on a server whose terminals and streams
// stay open for limit. It returns the address of the terminal.
func agentThatRuns(t *testing.T, limit time.Duration, script string) (s *Server, server *httptest.Server, attach string) {
	t.Helper()
	s, _, _ = bareServer(t)
	s.ReconnectAfter = limit
	server = httptest.NewServer(s.Handler())
	t.Cleanup(server.Close)
	t.Cleanup(func() { s.rt.Shutdown(20 * time.Second) })
	if _, _, err := s.rt.Spawn(runtime.SpawnSpec{Name: "worker", AgentSlug: "sovereign-shell", Cwd: t.TempDir(), AgentArgs: []string{"-c", script}}); err != nil {
		t.Fatal(err)
	}
	return s, server, "ws" + strings.TrimPrefix(server.URL, "http") + "/api/v1/sessions/worker/attach"
}

// screen is what the page does with a terminal: it knows how much of the output it has,
// and connects again when the daemon asks it to.
type screen struct {
	// What was shown, and in it each size of the terminal where the daemon said it.
	sized   bytes.Buffer
	t       *testing.T
	attach  string
	conn    *websocket.Conn
	run     string
	at      int64
	shown   bytes.Buffer
	anew    int // how often it had to begin with an empty screen
	renewed int // how often the daemon ended the connection
}

func (s *screen) connect() {
	s.t.Helper()
	q := url.Values{"run": {s.run}, "from": {fmt.Sprint(s.at)}}
	conn, _, err := websocket.DefaultDialer.Dial(s.attach+"?"+q.Encode(), nil)
	if err != nil {
		s.t.Fatal(err)
	}
	s.conn = conn
	s.t.Cleanup(func() { _ = conn.Close() })
}

// until reads until the screen shows a text.
func (s *screen) until(text string) {
	s.t.Helper()
	end := time.Now().Add(30 * time.Second)
	for !strings.Contains(s.shown.String(), text) {
		_ = s.conn.SetReadDeadline(end)
		kind, data, err := s.conn.ReadMessage()
		if err != nil {
			s.t.Fatalf("no %q on the screen after %d renewals: %v", text, s.renewed, err)
		}
		if kind == websocket.BinaryMessage {
			s.shown.Write(data)
			s.sized.Write(data)
			s.at += int64(len(data))
			continue
		}
		var msg struct {
			Type, Run  string
			At         int64
			Rows, Cols int
		}
		if err := json.Unmarshal(data, &msg); err != nil {
			s.t.Fatalf("%s: %v", data, err)
		}
		switch msg.Type {
		case "from":
			if msg.Run != s.run || msg.At != s.at {
				s.anew++
				s.shown.Reset()
				s.sized.Reset()
			}
			s.run, s.at = msg.Run, msg.At
		case "size":
			fmt.Fprintf(&s.sized, "[%d %d]", msg.Rows, msg.Cols)
		case "again":
			s.renewed++
			s.leave()
			s.connect()
		default:
			s.t.Fatalf("an unknown message: %s", data)
		}
	}
}

func (s *screen) resize(rows, cols int) {
	s.t.Helper()
	if err := s.conn.WriteJSON(map[string]any{"type": "resize", "rows": rows, "cols": cols}); err != nil {
		s.t.Fatal(err)
	}
}

// leave closes like a browser: it says so, and waits until the daemon has said it too.
func (s *screen) leave() {
	s.t.Helper()
	_ = s.conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	_ = s.conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	for {
		kind, _, err := s.conn.ReadMessage()
		if err == nil {
			s.t.Errorf("output after the daemon asked to connect again (%d)", kind)
			continue
		}
		if !websocket.IsCloseError(err, websocket.CloseNormalClosure) {
			s.t.Errorf("the end of the connection: %v", err)
		}
		return
	}
}

// A sign-in gate asks only when a connection opens. So a terminal ends after a while,
// also while the agent writes without a pause and whatever its reader does.
func TestATerminalDoesNotStayOpen(t *testing.T) {
	const limit = 300 * time.Millisecond
	for _, agent := range []struct{ name, script string }{
		{"quiet", "sleep 60"},
		{"busy", "while :; do echo working; done"},
	} {
		_, _, attach := agentThatRuns(t, limit, agent.script)
		for _, who := range []struct {
			name, query string
			want        func(error) bool
		}{
			{"a program", "", func(err error) bool { return websocket.IsCloseError(err, websocket.CloseGoingAway) }},
			{"a page that does not close", "?from=", func(err error) bool {
				return !websocket.IsCloseError(err, websocket.CloseGoingAway) && !errors.Is(err, os.ErrDeadlineExceeded)
			}},
		} {
			t.Run(agent.name+" agent, "+who.name, func(t *testing.T) {
				begun := time.Now()
				conn, _, err := websocket.DefaultDialer.Dial(attach+who.query, nil)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = conn.Close() }()
				_ = conn.SetReadDeadline(begun.Add(10 * time.Second))
				for err == nil {
					_, _, err = conn.ReadMessage()
				}
				if took := time.Since(begun); !who.want(err) || took < limit || took > 5*time.Second {
					t.Errorf("the terminal ended after %s with %v", took, err)
				}
			})
		}
	}
}

// Somebody who reads nothing could type for ever, because the daemon waits with its
// output. The end does not wait for that.
func TestATerminalEndsForAReaderWhoStopped(t *testing.T) {
	s, server, _ := agentThatRuns(t, time.Second, "yes working") // more than the network takes
	conn := readsNothingYet(t, server, "")
	if took := typesFor(t, s, conn, 8*time.Second); took < 800*time.Millisecond || took > 4*time.Second {
		t.Errorf("the agent got what was typed for %s; the terminal may be open for one second or two", took)
	}
}

// Who reads again just before the end gains nothing by it.
func TestATerminalEndsForAReaderWhoWaitsUntilTheEnd(t *testing.T) {
	const limit = 3 * time.Second
	s, server, _ := agentThatRuns(t, limit, "yes working")
	conn := readsNothingYet(t, server, "?from=")
	time.AfterFunc(2*limit-500*time.Millisecond, func() { _, _ = io.Copy(io.Discard, conn) })
	if took := typesFor(t, s, conn, 4*limit); took < limit-200*time.Millisecond || took > 2*limit+1500*time.Millisecond {
		t.Errorf("the agent got what was typed for %s; the terminal may be open for %s at most", took, 2*limit)
	}
}

// readsNothingYet opens the terminal, and leaves the output where it is.
func readsNothingYet(t *testing.T, server *httptest.Server, query string) net.Conn {
	t.Helper()
	// Little fits in, so that the daemon soon waits with its output. Made small only after the
	// connection is open, the buffer makes the kernel drop also the news that it has ended.
	small := net.Dialer{Control: func(_, _ string, c syscall.RawConn) (err error) {
		_ = c.Control(func(fd uintptr) { err = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, 4096) })
		return err
	}}
	conn, err := small.Dial("tcp", strings.TrimPrefix(server.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := fmt.Fprintf(conn, "GET /api/v1/sessions/worker/attach%s HTTP/1.1\r\nHost: %s\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n"+
		"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n", query, conn.RemoteAddr()); err != nil {
		t.Fatal(err)
	}
	const opened = "HTTP/1.1 101 Switching Protocols"
	got := make([]byte, len(opened))
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != opened {
		t.Fatalf("%q %v", got, err)
	}
	return conn
}

// typesFor types for a while, or until the connection ends, and says how long that came to
// the agent.
func typesFor(t *testing.T, s *Server, conn net.Conn, long time.Duration) time.Duration {
	t.Helper()
	agent, _ := s.rt.Get("worker")
	if agent == nil {
		t.Fatal("no agent")
	}
	begun := time.Now()
	for time.Since(begun) < long {
		// One message with one space, as a browser sends it.
		if _, err := conn.Write([]byte{0x82, 0x81, 0, 0, 0, 0, ' '}); err != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	return agent.LastOperatorWrite().Sub(begun)
}

// The page connects again so often here that a loss or a double would show: every line
// of the agent is on the screen once, and the agent gets every line once, in order.
func TestAPageThatConnectsAgainMissesNothing(t *testing.T) {
	typed := filepath.Join(t.TempDir(), "typed")
	_, _, attach := agentThatRuns(t, 100*time.Millisecond,
		`stty -echo; exec 3<&0; (while read -r line; do printf '%s\n' "$line" >> `+typed+`; done) <&3 & echo ready; for i in $(seq 1 300); do echo "line $i."; sleep 0.01; done; echo the end; sleep 60`)
	page := &screen{t: t, attach: attach}
	page.connect()
	page.until("ready")
	var want, sent strings.Builder
	for i := 1; i <= 300; i++ {
		fmt.Fprintf(&sent, "key %d\n", i)
		if err := page.conn.WriteMessage(websocket.BinaryMessage, fmt.Appendf(nil, "key %d\n", i)); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&want, "line %d.\r\n", i)
		page.until(fmt.Sprintf("line %d.", i))
	}
	page.until("the end\r\n")
	if got := page.shown.String(); got != "ready\r\n"+want.String()+"the end\r\n" {
		t.Errorf("the screen shows %d bytes, the agent wrote %d", len(got), want.Len())
	}
	// The first connection knows nothing, and that is the only time.
	if page.renewed < 10 || page.anew != 1 {
		t.Errorf("connected again %d times, began anew %d times", page.renewed, page.anew)
	}
	var got []byte
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end) && len(got) < sent.Len(); time.Sleep(20 * time.Millisecond) {
		got, _ = os.ReadFile(typed)
	}
	if string(got) != sent.String() {
		t.Errorf("the agent got %d bytes, typed were %d", len(got), sent.Len())
	}
}

// An agent has one terminal with one size, whoever looks at it. Lines made for a wide one
// lie over each other in a narrow one, so every page has to know the size before it draws,
// also when another page changed it, or did so while this one was away.
func TestEveryPageKnowsTheSizeOfTheTerminal(t *testing.T) {
	_, _, attach := agentThatRuns(t, time.Minute, `trap 'echo "drawn for $(stty size)."' WINCH; echo begun; while :; do sleep 0.1; done`)
	desk, phone, late := &screen{t: t, attach: attach}, &screen{t: t, attach: attach}, &screen{t: t, attach: attach}
	program, _, err := websocket.DefaultDialer.Dial(attach, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = program.Close() }()

	desk.connect()
	desk.until("begun")
	phone.connect()
	phone.until("begun")
	phone.resize(42, 43)
	phone.until("drawn for 42 43.")
	desk.until("drawn for 42 43.")
	phone.leave()
	desk.resize(49, 98)
	desk.until("drawn for 49 98.")
	phone.connect()
	phone.until("drawn for 49 98.")
	late.connect()
	late.until("drawn for 49 98.")
	for who, s := range map[string]*screen{"the desk": desk, "the phone": phone, "a page opened later": late} {
		got := strings.Join(strings.Fields(s.sized.String()), " ")
		if want := "[24 80]begun [42 43]drawn for 42 43. [49 98]drawn for 49 98."; got != want {
			t.Errorf("%s got %q, want %q", who, got, want)
		}
	}

	// A program that knows nothing of pages gets the output and nothing else.
	var got strings.Builder
	_ = program.SetReadDeadline(time.Now().Add(30 * time.Second))
	for !strings.Contains(got.String(), "drawn for 49 98.") {
		kind, data, err := program.ReadMessage()
		if err != nil || kind != websocket.BinaryMessage {
			t.Fatalf("a program got a message of kind %d: %q, %v", kind, data, err)
		}
		got.Write(data)
	}
}

// What is not in the daemon any more, or belongs to an earlier run of the agent, does
// not go on where it was: the page is told to begin with an empty screen.
func TestAPageThatWasAwayTooLongBeginsAnew(t *testing.T) {
	s, _, attach := agentThatRuns(t, 0, "stty -echo; echo one; read x; head -c 3000000 /dev/zero | tr '\\0' x; echo two; sleep 60")
	page := &screen{t: t, attach: attach}
	page.connect()
	page.until("one\r\n")
	page.leave()

	sess, _ := s.rt.Get("worker")
	if _, err := sess.Write([]byte("\n")); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(30 * time.Second); !bytes.Contains(sess.RingSnapshot(), []byte("two\r\n")); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the agent did not go on")
		}
	}
	page.anew = 0
	page.connect()
	page.until("two\r\n")
	if page.anew != 1 || !bytes.Equal(page.shown.Bytes(), sess.RingSnapshot()) {
		t.Errorf("began anew %d times, the screen shows %d bytes", page.anew, page.shown.Len())
	}

	page.leave()
	page.run, page.anew = "worker-of-yesterday", 0
	page.shown.Reset()
	page.connect()
	page.until("two\r\n")
	if page.anew != 1 || !bytes.Equal(page.shown.Bytes(), sess.RingSnapshot()) {
		t.Errorf("another run: began anew %d times, the screen shows %d bytes", page.anew, page.shown.Len())
	}
}

// An agent can write more than the daemon keeps while the page does not read. The page is
// told that something is missing, and shows the last part without a hole.
func TestAPageThatReadsTooSlowlyBeginsAnew(t *testing.T) {
	s, _, attach := agentThatRuns(t, 0, "stty -echo; echo one; read x; head -c 30000000 /dev/zero | tr '\\0' x; echo two; sleep 60")
	page := &screen{t: t, attach: attach}
	page.connect()
	page.until("one\r\n")

	sess, _ := s.rt.Get("worker")
	if _, err := sess.Write([]byte("\n")); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(60 * time.Second); !bytes.Contains(sess.RingSnapshot(), []byte("two\r\n")); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the agent did not go on")
		}
	}
	page.anew = 0
	page.until("two\r\n")
	if page.anew == 0 || !bytes.Equal(page.shown.Bytes(), sess.RingSnapshot()) {
		t.Errorf("began anew %d times, the screen shows %d bytes", page.anew, page.shown.Len())
	}
}

// An agent ends while the page has still to read. Its last words are on the screen. The
// daemon hears of the output and of the end at once, so this looks several times.
func TestTheLastWordsOfAnAgentArrive(t *testing.T) {
	for range 8 {
		s, _, attach := agentThatRuns(t, 0, "stty -echo; echo one; read x; head -c 16000000 /dev/zero | tr '\\0' x; echo two")
		page := &screen{t: t, attach: attach}
		page.connect()
		page.until("one\r\n")
		sess, _ := s.rt.Get("worker")
		if _, err := sess.Write([]byte("\n")); err != nil {
			t.Fatal(err)
		}
		select {
		case <-sess.Done():
		case <-time.After(60 * time.Second):
			t.Fatal("the agent did not end")
		}
		page.until("two\r\n")
	}
}

// held says whether a function of the daemon still runs.
func held(name string) bool {
	var all bytes.Buffer
	_ = pprof.Lookup("goroutine").WriteTo(&all, 2)
	return strings.Contains(all.String(), name)
}

// A page that is gone takes its connection along, also when the agent says nothing.
func TestAClosedTerminalLeavesNothingBehind(t *testing.T) {
	_, _, attach := agentThatRuns(t, 0, "sleep 60")
	conn, _, err := websocket.DefaultDialer.Dial(attach, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !held("handleAttach") {
		t.Fatal("the daemon holds no connection")
	}
	_ = conn.Close()
	for end := time.Now().Add(5 * time.Second); held("handleAttach"); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the daemon still holds the connection")
		}
	}
}

// The daemon waits for a reader with its output, but not longer than the stream is open.
func TestAStreamEndsForAReaderWhoStopped(t *testing.T) {
	s, server, _ := agentThatRuns(t, 2*time.Second, "sleep 60")
	for range 50 { // more than the network takes
		s.rt.RecordEvent(runtime.Event{Kind: "test", Body: strings.Repeat("x", 200_000)})
	}
	conn, err := net.Dial("tcp", strings.TrimPrefix(server.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.(*net.TCPConn).SetReadBuffer(4096)
	if _, err := fmt.Fprintf(conn, "GET /api/v1/events/stream HTTP/1.1\r\nHost: %s\r\n\r\n", conn.RemoteAddr()); err != nil {
		t.Fatal(err)
	}
	for _, open := range []bool{true, false} {
		for end := time.Now().Add(15 * time.Second); held("eventsStream") != open; time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("after 15 seconds the stream is open: %v", !open)
			}
		}
	}
}

// The streams of the page are connections that a gate has let in once, too.
func TestAStreamDoesNotStayOpen(t *testing.T) {
	const limit = 300 * time.Millisecond
	_, server, _ := agentThatRuns(t, limit, "sleep 60")
	for _, path := range []string{"/api/v1/events/stream", "/api/v1/teams/default/stream"} {
		t.Run(path, func(t *testing.T) {
			client := http.Client{Timeout: 10 * time.Second}
			begun := time.Now()
			resp, err := client.Get(server.URL + path)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			_, err = io.Copy(io.Discard, resp.Body)
			if took := time.Since(begun); err != nil || resp.StatusCode != http.StatusOK || took < limit || took > 5*time.Second {
				t.Errorf("%d, the stream ended after %s with %v", resp.StatusCode, took, err)
			}
		})
	}
}
