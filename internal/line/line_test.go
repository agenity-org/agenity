package line

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

func TestMain(m *testing.M) {
	firstPause, mostPause = 20*time.Millisecond, 100*time.Millisecond
	askEvery, askLimit = 200*time.Millisecond, 3*time.Second
	os.Exit(m.Run())
}

// wire is what lies between a container and Agenity.
type wire struct {
	to    atomic.Pointer[Host]
	mu    sync.Mutex
	conns []net.Conn
	rate  atomic.Int64 // bytes in a second to Agenity, 0: no limit
	deaf  atomic.Bool  // it swallows all, and nobody hears of it
	away  atomic.Bool
}

func (w *wire) dial(context.Context) (net.Conn, error) {
	if w.away.Load() {
		return nil, errors.New("nobody is there")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	defer l.Close()
	near, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		return nil, err
	}
	far, err := l.Accept()
	if err != nil {
		return nil, err
	}
	w.mu.Lock()
	w.conns = append(w.conns, near, far)
	w.mu.Unlock()
	go func() { _ = w.to.Load().Serve(far) }()
	return &slow{near, w}, nil
}

func (w *wire) cut() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, c := range w.conns {
		_ = c.Close()
	}
	w.conns = nil
}

type slow struct {
	net.Conn
	w *wire
}

func (s *slow) Write(p []byte) (int, error) {
	if s.w.deaf.Load() {
		return len(p), nil
	}
	if rate := s.w.rate.Load(); rate > 0 {
		time.Sleep(time.Duration(len(p)) * time.Second / time.Duration(rate))
	}
	return s.Conn.Write(p)
}

func newHost(t *testing.T, seed byte) *Host {
	t.Helper()
	h, err := NewHost(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	return h
}

// container starts one that calls h over a wire, and returns how it ends.
func container(t *testing.T, h *Host, d Door) (w *wire, g *Guest, end chan error) {
	t.Helper()
	w = &wire{}
	w.to.Store(h)
	g = &Guest{Door: d, Dial: w.dial, At: "127.0.0.1:0", Say: t.Logf}
	ctx, stop := context.WithCancel(context.Background())
	end = make(chan error, 1)
	over := make(chan struct{})
	go func() { defer close(over); end <- g.Run(ctx) }()
	t.Cleanup(func() { stop(); w.cut(); <-over })
	return w, g, end
}

func doorOf(h *Host, id string) Door {
	return Door{To: "test", As: id, Token: h.Invite(id, time.Minute), Key: h.Fingerprint()}
}

func shell(script string) session.Spec {
	return session.Spec{Command: []string{"sh", "-c", script}}
}

func start(t *testing.T, h *Host, id, name, script string) *session.Session {
	t.Helper()
	s, err := h.Session(id, name, shell(script))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// shows waits until a terminal shows something.
func shows(t *testing.T, s *session.Session, what string) string {
	t.Helper()
	is := regexp.MustCompile(what)
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		out := string(s.RingSnapshot())
		if is.MatchString(out) {
			return out
		}
		if time.Now().After(end) {
			t.Fatalf("it does not show %q but %q", what, out)
		}
	}
}

func ends(t *testing.T, s *session.Session) int {
	t.Helper()
	select {
	case <-s.Done():
	case <-time.After(20 * time.Second):
		t.Fatalf("it does not end; it shows %q", s.RingSnapshot())
	}
	return s.ExitCode()
}

func TestATerminalOverTheLine(t *testing.T) {
	h := newHost(t, 1)
	d := doorOf(h, "ada")
	s := start(t, h, "ada", "t", `stty -echo; echo ready; read x; echo "it heard $x"; exit 3`)
	if _, err := s.Write([]byte("hello\r")); err != nil { // before there is a line
		t.Fatal(err)
	}
	container(t, h, d)
	shows(t, s, "it heard hello")
	if code := ends(t, s); code != 3 {
		t.Errorf("it ended with %d, want 3", code)
	}
	if code := ends(t, start(t, h, "ada", "t2", "exit 0")); code != 0 {
		t.Errorf("it ended with %d, want 0", code)
	}
	bad, _ := h.Session("ada", "t3", session.Spec{Command: []string{"/no/such/program"}})
	if ends(t, bad) != -1 || !strings.Contains(fmt.Sprint(bad.ExitError()), "could not be started") {
		t.Errorf("a program that is not there ends with %d, %v", bad.ExitCode(), bad.ExitError())
	}
}

// Nothing of the output is lost or comes twice when the line breaks, and nothing that is typed.
func TestALineThatBreaks(t *testing.T) {
	h := newHost(t, 1)
	w, _, _ := container(t, h, doorOf(h, "ada"))
	term := h.Terminal("ada", "t", &Command{Argv: []string{"sh", "-c", `stty -echo -icrnl; echo ready
		(i=0; while [ $i -lt 400 ]; do i=$((i+1)); echo "n$i."; sleep 0.005; done) & cat | tr -d '\n' | tr ';' '\n' & wait %1; sleep 1; kill %2; exit 7`}})
	s := session.Of("t", term, session.Spec{})
	shows(t, s, "ready")
	for i := range 60 {
		if _, err := s.Write(fmt.Appendf(nil, "k%d;\n", i)); err != nil {
			t.Fatal(err)
		}
		if i%10 == 5 {
			w.cut()
		}
		time.Sleep(30 * time.Millisecond)
	}
	ends(t, s)
	out := string(s.RingSnapshot())
	for i := 1; i <= 400; i++ {
		if n := strings.Count(out, fmt.Sprintf("n%d.", i)); n != 1 {
			t.Fatalf("line %d of the output is there %d times", i, n)
		}
	}
	if len(w.conns) == 0 {
		t.Error("the line never came back")
	}
}

// Somebody is taken out in the moment in which their line breaks. The race detector sees it.
func TestDroppedWhileTheLineBreaks(t *testing.T) {
	h := newHost(t, 1)
	for i := range 40 {
		id := fmt.Sprintf("ada-%d", i)
		w, _, _ := container(t, h, doorOf(h, id))
		ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		_, err := h.Await(ctx, id)
		stop()
		if err != nil {
			t.Fatal(err)
		}
		w.away.Store(true)
		cut := make(chan struct{})
		go func() { defer close(cut); w.cut() }()
		time.Sleep(time.Duration(i*10) * time.Microsecond)
		h.Drop(id)
		<-cut
		if up, _ := h.Line(id); up {
			t.Fatalf("%s still has a line", id)
		}
	}
}

func TestWhatIsTypedArrivesOnce(t *testing.T) {
	h := newHost(t, 1)
	w, _, _ := container(t, h, doorOf(h, "ada"))
	file := filepath.Join(t.TempDir(), "typed")
	s := start(t, h, "ada", "t", "stty raw -echo; echo ready; head -c 3000 > "+file+"; echo all")
	shows(t, s, "ready")
	want := ""
	for i := range 300 {
		one := fmt.Sprintf("<%08d>", i)
		want += one
		if _, err := s.Write([]byte(one)); err != nil {
			t.Fatal(err)
		}
		if i%40 == 20 {
			w.cut()
		}
		time.Sleep(3 * time.Millisecond)
	}
	shows(t, s, "all")
	if got, _ := os.ReadFile(file); string(got) != want {
		t.Errorf("the program got something else than was typed: %d bytes, want %d", len(got), len(want))
	}
}

// Agenity is started anew: the agent goes on, and the new Agenity finds it with its output.
func TestAgenityIsStartedAnew(t *testing.T) {
	h := newHost(t, 1)
	keys := make(chan string, 1)
	h.OnKey = func(_, key string) { keys <- key }
	w, _, _ := container(t, h, doorOf(h, "ada"))
	s := start(t, h, "ada", "t", `stty -echo; echo begun; while read x; do echo "$x at $(stty size)"; done`)
	shows(t, s, "begun")
	_ = s.Resize(33, 111)
	_, _ = s.Write([]byte("one\r"))
	shows(t, s, "one at 33 111")
	w.away.Store(true)
	h.Close()

	again := newHost(t, 1)
	again.Admit("ada", <-keys)
	w.to.Store(again)
	found := session.Of("t", again.Terminal("ada", "t", nil), session.Spec{})
	w.away.Store(false)
	shows(t, found, "begun(.|\n)*one at")
	if rows := found.Rows(); rows != 33 {
		t.Errorf("the terminal has %d rows for the new Agenity, want 33", rows)
	}
	_, _ = found.Write([]byte("two\r"))
	out := shows(t, found, "two at 33 111")
	if strings.Count(out, "one at") != 1 {
		t.Errorf("the output is not there once: %q", out)
	}
	lost := session.Of("x", again.Terminal("ada", "another", nil), session.Spec{})
	if ends(t, lost); !strings.Contains(fmt.Sprint(lost.ExitError()), "does not run on the computer any more") {
		t.Errorf("a program that is not there: %v", lost.ExitError())
	}
}

func TestWhoIsNotLetIn(t *testing.T) {
	h := newHost(t, 1)
	why := make(chan string, 20)
	h.OnRefused = func(id, w string) { why <- id + ": " + w }
	ada := doorOf(h, "ada")
	_, _, first := container(t, h, ada)
	if _, err := h.Await(t.Context(), "ada"); err != nil {
		t.Fatal(err)
	}
	had := map[string]bool{}
	refused := func(name string, d Door, want string) {
		t.Helper()
		_, _, end := container(t, h, d)
		select {
		case err := <-end:
			if !errors.Is(err, ErrRefused) {
				t.Errorf("%s: %v", name, err)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("%s: it is not refused", name)
		}
		for {
			var got string
			select {
			case got = <-why:
			case <-time.After(20 * time.Second):
				t.Fatalf("%s: Agenity does not say why", name)
			}
			switch {
			case strings.Contains(got, want):
				had[got] = true
				return
			case !had[got]: // it says each on a goroutine of its own, so one of a case before may come late
				t.Fatalf("%s: Agenity says %q, want %q", name, got, want)
			}
		}
	}
	refused("a used token", ada, "ada: the token was used before")
	bob := doorOf(h, "bob")
	refused("a wrong token", Door{To: "x", As: "bob", Token: "wrong", Key: bob.Key}, "bob: the token is wrong")
	refused("the token of another agent", Door{To: "x", As: "bob", Token: doorOf(h, "eve").Token, Key: bob.Key}, "bob: the token is wrong")
	refused("nobody knows it", Door{To: "x", As: "carl", Token: bob.Token, Key: bob.Key}, "carl: Agenity does not expect")
	late := Door{To: "x", As: "bob", Token: h.Invite("bob", -time.Second), Key: bob.Key}
	refused("a token that is too old", late, "bob: the token is not valid any more")
	h.Drop("ada")
	select {
	case err := <-first:
		if !errors.Is(err, ErrRefused) {
			t.Errorf("the container of an agent that is gone ends with %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Error("the container of an agent that is gone goes on")
	}
}

// Agenity is started again and comes to one agent after the other. A container whose turn has not come
// keeps what it has, however often it asks. One that nobody comes back to ends.
func TestAContainerWaitsForItsTurn(t *testing.T) {
	h := newHost(t, 1)
	keys := make(chan string, 1)
	h.OnKey = func(_, key string) { keys <- key }
	w, _, end := container(t, h, doorOf(h, "ada"))
	s := start(t, h, "ada", "t", `echo begun; while read x; do echo "heard $x"; done`)
	shows(t, s, "begun")
	w.away.Store(true)
	h.Close()

	again, asked, gone := newHost(t, 1), atomic.Int32{}, atomic.Bool{}
	again.OnRefused = func(id, why string) {
		if !gone.Load() {
			t.Errorf("%s hears: %s", id, why)
		}
	}
	again.Later = func(id string) bool { asked.Add(1); return id == "ada" && !gone.Load() }
	w.to.Store(again)
	w.away.Store(false)
	for limit := time.Now().Add(20 * time.Second); asked.Load() < int32(3*refusals); time.Sleep(10 * time.Millisecond) {
		select {
		case err := <-end:
			t.Fatalf("it ended after it had asked %d times: %v", asked.Load(), err)
		default:
		}
		if time.Now().After(limit) {
			t.Fatalf("it has asked %d times", asked.Load())
		}
	}
	again.Admit("ada", <-keys)
	found := session.Of("t", again.Terminal("ada", "t", nil), session.Spec{})
	shows(t, found, "begun")
	_, _ = found.Write([]byte("two\r"))
	shows(t, found, "heard two")

	gone.Store(true)
	again.Drop("ada")
	select {
	case err := <-end:
		if !errors.Is(err, ErrRefused) {
			t.Errorf("it ends with %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Error("nobody comes back to it, and it goes on")
	}
}

// The network of a container was gone for so long that it asks only now and then. Agenity has another
// one for its agent meanwhile. It hears that soon after its first question, and ends.
func TestAContainerThatIsTooLateEndsAtOnce(t *testing.T) {
	first, most := firstPause, mostPause
	mostPause = 3 * time.Second
	t.Cleanup(func() { firstPause, mostPause = first, most }) // after the container has ended: it is made later
	h := newHost(t, 1)
	w, _, end := container(t, h, doorOf(h, "ada"))
	if _, err := h.Await(t.Context(), "ada"); err != nil {
		t.Fatal(err)
	}
	w.away.Store(true)
	w.cut()
	h.Drop("ada")
	time.Sleep(6 * time.Second) // with 20 ms first and twice as long each time, it pauses three seconds now
	refused := make(chan time.Time, refusals)
	h.OnRefused = func(string, string) { refused <- time.Now() }
	w.away.Store(false)
	err := <-end
	if took := time.Since(<-refused); !errors.Is(err, ErrRefused) || took > time.Second {
		t.Errorf("it ends %s after it has heard it for the first time, with %v", took, err)
	}
}

// Whoever guards the way to Agenity hears who may come in: the token of one that is invited,
// then its key, and at the end nothing.
func TestWhoMayComeInIsTold(t *testing.T) {
	h := newHost(t, 1)
	var mu sync.Mutex
	var told []string
	h.OnGuest = func(id, token, key string) {
		mu.Lock()
		defer mu.Unlock()
		told = append(told, id+" "+token+" "+key)
	}
	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromSigner(key)
	if err != nil {
		t.Fatal(err)
	}
	mine := ssh.FingerprintSHA256(signer.PublicKey())
	d := doorOf(h, "ada")
	ctx, stop := context.WithCancel(t.Context())
	w, over := &wire{}, make(chan struct{})
	w.to.Store(h)
	g := &Guest{Door: d, Key: key, Dial: w.dial, At: "127.0.0.1:0", Say: t.Logf}
	go func() { defer close(over); _ = g.Run(ctx) }()
	<-start(t, h, "ada", "t", "true").Done()
	stop()
	<-over
	h.Drop("ada")
	h.Admit("bob", "SHA256:his")
	_, sum := NewToken()
	h.Expect("eve", sum, time.Now().Add(time.Minute)) // nobody knows this token here

	mu.Lock()
	defer mu.Unlock()
	want := []string{"ada  ", "ada " + d.Token + " ", "ada  " + mine, "ada  ", "bob  SHA256:his", "eve  "}
	if !slices.Equal(told, want) {
		t.Errorf("told %q, want %q", told, want)
	}
}

// A container gives its token to no one but its own Agenity.
func TestSomebodyElseAnswers(t *testing.T) {
	h, other := newHost(t, 1), newHost(t, 2)
	d := doorOf(h, "ada")
	other.Invite("ada", time.Minute)
	asked := make(chan string, 20)
	other.OnRefused = func(_, why string) { asked <- why }
	g := &Guest{Door: d, Say: t.Logf}
	w := &wire{}
	w.to.Store(other)
	g.Dial, g.At, g.Patience = w.dial, "127.0.0.1:0", 300*time.Millisecond
	if err := g.Run(t.Context()); err == nil || !strings.Contains(err.Error(), "somebody else answers") {
		t.Errorf("it ends with %v", err)
	}
	if len(asked) > 0 {
		t.Errorf("the token went to somebody else: %s", <-asked)
	}
}

func TestTwoAtOnce(t *testing.T) {
	h := newHost(t, 1)
	go h.ServeHome(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, _ := Caller(r.Context())
		fmt.Fprintf(w, "you are %s", id)
	}))
	var all sync.WaitGroup
	for _, name := range []string{"ada", "bob"} {
		_, g, _ := container(t, h, doorOf(h, name))
		all.Go(func() {
			s := start(t, h, name, "t", `stty -echo; echo ready; while read x; do echo "`+name+` heard $x"; done`)
			shows(t, s, "ready")
			for i := range 20 {
				_, _ = s.Write(fmt.Appendf(nil, "%s-%d\r", name, i))
			}
			out := shows(t, s, name+"-19\r")
			for other := range strings.SplitSeq("ada bob", " ") {
				if other != name && strings.Contains(out, other) {
					t.Errorf("%s shows what belongs to %s: %q", name, other, out)
				}
			}
			if got := ask(t, g, "/"); got != "you are "+name {
				t.Errorf("Agenity says %q to %s", got, name)
			}
		})
	}
	all.Wait()
}

// ask is a program in the container that asks Agenity something.
func ask(t *testing.T, g *Guest, path string) string {
	t.Helper()
	near, far := net.Pipe()
	l := &oneConn{c: make(chan net.Conn, 1)}
	l.c <- far
	go g.forward(t.Context(), l)
	c := http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(context.Context, string, string) (net.Conn, error) { return near, nil }}}
	r, err := c.Get("http://agenity" + path)
	if err != nil {
		return "error: " + err.Error()
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return string(b)
}

type oneConn struct{ c chan net.Conn }

func (l *oneConn) Accept() (net.Conn, error) { return <-l.c, nil }
func (l *oneConn) Close() error              { return nil }
func (l *oneConn) Addr() net.Addr            { return &net.TCPAddr{} }

// What a program asks while the line is away gets its answer when it is back.
func TestAQuestionWaitsForTheLine(t *testing.T) {
	h := newHost(t, 1)
	go h.ServeHome(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "here") }))
	w, g, _ := container(t, h, doorOf(h, "ada"))
	if _, err := h.Await(t.Context(), "ada"); err != nil {
		t.Fatal(err)
	}
	w.away.Store(true)
	w.cut()
	for up := true; up; up, _ = h.Line("ada") {
		time.Sleep(time.Millisecond)
	}
	time.AfterFunc(200*time.Millisecond, func() { w.away.Store(false) })
	if got := ask(t, g, "/"); got != "here" {
		t.Errorf("the answer is %q", got)
	}
}

func TestTenMegabytes(t *testing.T) {
	for name, rate := range map[string]int{"a usual line": 0, "a slow line": 6 << 20} {
		t.Run(name, func(t *testing.T) {
			h := newHost(t, 1)
			w, _, _ := container(t, h, doorOf(h, "ada"))
			w.rate.Store(int64(rate))
			const n = 10_000_000
			term := h.Terminal("ada", "t", &Command{Argv: []string{"sh", "-c", fmt.Sprintf("stty raw -echo; yes 0123456789abcdef | head -c %d; exit 5", n)}})
			sum, count := sha256.New(), 0
			cuts := 0
			for buf := make([]byte, 64<<10); ; {
				m, err := term.Read(buf)
				sum.Write(buf[:m])
				if count += m; count > (cuts+1)*3_000_000 {
					cuts++
					w.cut()
				}
				if err != nil {
					break
				}
			}
			want := sha256.Sum256([]byte(strings.Repeat("0123456789abcdef\n", n/17+1)[:n]))
			if count != n || !bytes.Equal(sum.Sum(nil), want[:]) {
				t.Errorf("%d bytes came, want these %d", count, n)
			}
			if term.ExitCode() != 5 || cuts < 3 {
				t.Errorf("it ended with %d after %d breaks", term.ExitCode(), cuts)
			}
		})
	}
}

// Typing works while much output is on a slow line.
func TestTypingOnASlowLine(t *testing.T) {
	h := newHost(t, 1)
	w, _, _ := container(t, h, doorOf(h, "ada"))
	s := start(t, h, "ada", "t", `stty -echo; echo ready; read x; echo "$x" > "$x"; sleep 60`)
	loud := start(t, h, "ada", "loud", `yes loud`)
	shows(t, s, "ready")
	shows(t, loud, "loud")
	w.rate.Store(1 << 20)
	file := filepath.Join(t.TempDir(), "typed")
	_, _ = s.Write([]byte(file + "\r"))
	for end := time.Now().Add(15 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(file); err == nil {
			break
		}
		if time.Now().After(end) {
			t.Fatal("what was typed does not arrive")
		}
	}
	w.rate.Store(0)
	_ = loud.Close()
	_ = s.Close()
}

// While the line is away the container keeps the newest output. What it could not keep is named.
func TestMoreOutputThanTheContainerKeeps(t *testing.T) {
	h := newHost(t, 1)
	w, _, _ := container(t, h, doorOf(h, "ada"))
	file := filepath.Join(t.TempDir(), "printed")
	term := h.Terminal("ada", "t", &Command{Argv: []string{"sh", "-c",
		"stty raw -echo; echo ready; sleep 1; yes much | head -c 20000000; echo the end; touch " + file + "; sleep 1"}})
	buf := make([]byte, 64<<10)
	if n, err := term.Read(buf); err != nil || !strings.Contains(string(buf[:n]), "ready") {
		t.Fatalf("it shows %q, %v", buf[:n], err)
	}
	w.away.Store(true)
	w.cut()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(file); err == nil {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the program waits for the line")
		}
	}
	w.away.Store(false)
	all, err := io.ReadAll(term)
	if err != nil || !regexp.MustCompile(`and \d+ bytes of output are missing here`).Match(all) || !bytes.Contains(all, []byte("the end")) {
		t.Errorf("%d bytes came, %v, they end with %q", len(all), err, all[max(0, len(all)-100):])
	}
}

func TestASizeReachesTheProgram(t *testing.T) {
	h := newHost(t, 1)
	w, _, _ := container(t, h, doorOf(h, "ada"))
	s := start(t, h, "ada", "t", `trap 'echo now $(stty size)' WINCH; echo ready; while :; do sleep 0.05; done`)
	shows(t, s, "ready")
	_ = s.Resize(40, 120)
	shows(t, s, "now 40 120")
	w.away.Store(true)
	w.cut()
	_ = s.Resize(50, 150)
	w.away.Store(false)
	shows(t, s, "now 50 150")
	_ = s.Close()
	if s.ExitCode() == 0 {
		t.Error("a program that was stopped ends as if it had finished")
	}
}

func TestACommand(t *testing.T) {
	h := newHost(t, 1)
	w, _, _ := container(t, h, doorOf(h, "ada"))
	run := func(script, in string) (string, error) {
		var out strings.Builder
		err := h.Run(t.Context(), "ada", Command{Argv: []string{"sh", "-c", script}, Env: []string{"A=1"}, Dir: "/"}, strings.NewReader(in), &out)
		return out.String(), err
	}
	if out, err := run(`pwd; echo $A; tr a-z A-Z`, "text"); err != nil || out != "/\n1\nTEXT" {
		t.Errorf("it says %q, %v", out, err)
	}
	var failed *Failed
	if _, err := run(`echo why >&2; exit 4`, "much that nobody reads"); !errors.As(err, &failed) || failed.Code != 4 || !strings.Contains(failed.Error(), "why") {
		t.Errorf("it ends with %v", err)
	}
	if err := h.Run(t.Context(), "ada", Command{Argv: []string{"/no/such"}}, nil, nil); !errors.As(err, &failed) || failed.Code != -1 {
		t.Errorf("a command that is not there: %v", err)
	}
	file := filepath.Join(t.TempDir(), "alive")
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if err := h.Run(ctx, "ada", Command{Argv: []string{"sh", "-c", "sleep 1; touch " + file}}, nil, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a command that takes too long: %v", err)
	}
	time.Sleep(1200 * time.Millisecond)
	if _, err := os.Stat(file); err == nil {
		t.Error("a command goes on after nobody waits for it")
	}
	time.AfterFunc(200*time.Millisecond, w.cut)
	if _, err := run("sleep 30", ""); !errors.Is(err, ErrBroken) {
		t.Errorf("a command whose line broke: %v", err)
	}
}

// A computer that is switched off closes nothing.
func TestTheOtherSideIsSilent(t *testing.T) {
	h := newHost(t, 1)
	w, _, _ := container(t, h, doorOf(h, "ada"))
	if _, err := h.Await(t.Context(), "ada"); err != nil {
		t.Fatal(err)
	}
	w.away.Store(true)
	w.deaf.Store(true)
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if up, _ := h.Line("ada"); !up {
			break
		}
		if time.Now().After(end) {
			t.Fatal("Agenity does not notice that the computer is silent")
		}
	}
	w.deaf.Store(false)
	w.away.Store(false)
	if _, err := h.Await(t.Context(), "ada"); err != nil {
		t.Fatal(err)
	}
}

func TestOverAWebSocket(t *testing.T) {
	h := newHost(t, 1)
	srv := httptest.NewServer(h)
	defer srv.Close()
	d := doorOf(h, "ada")
	d.To = "ws" + strings.TrimPrefix(srv.URL, "http") + "/line"
	g := &Guest{Door: d, At: "127.0.0.1:0", Say: t.Logf}
	ctx, stop := context.WithCancel(t.Context())
	over := make(chan struct{})
	go func() { defer close(over); _ = g.Run(ctx) }()
	defer func() { stop(); <-over }()
	s := start(t, h, "ada", "t", "head -c 200000 /dev/zero | tr '\\0' x; echo; echo end")
	shows(t, s, "end")
	if n := bytes.Count(s.RingSnapshot(), []byte("x")); n != 200000 {
		t.Errorf("%d bytes came", n)
	}
}

func TestTheSettingOfAContainer(t *testing.T) {
	d := Door{To: "ws://agenity:9090/line", As: "ada", Token: "made-up", Key: "SHA256:x"}
	t.Setenv(Variable, d.String())
	t.Setenv("CHEPHERD_LINE", d.String())
	got, err := TakeDoor()
	if err != nil || got != d {
		t.Errorf("it reads %+v, %v", got, err)
	}
	for _, kv := range os.Environ() {
		if strings.Contains(kv, "made-up") {
			t.Error("the token is still in the environment")
		}
	}
	t.Setenv(Variable, d.Plain())
	if got, err := TakeDoor(); err != nil || got != d {
		t.Errorf("from a command: %+v, %v", got, err)
	}
	for _, wrong := range []string{"", "made-up", `{"to":"x","token":"made-up"}`} {
		t.Setenv(Variable, wrong)
		if _, err := TakeDoor(); err == nil || strings.Contains(err.Error(), "made-up") {
			t.Errorf("%q: %v", wrong, err)
		}
	}
}
