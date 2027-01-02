package kubernetes

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/connectors/kubernetes/pods"
	"github.com/agenity-org/agenity/connectors/kubernetes/pods/podstest"
	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
)

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func gets(t *testing.T, address string) (int, string) {
	t.Helper()
	res, err := http.Get(address)
	if err != nil {
		return 0, err.Error()
	}
	defer res.Body.Close()
	said, _ := io.ReadAll(res.Body)
	return res.StatusCode, strings.TrimSpace(string(said))
}

// The program as the chart starts it in a building: it calls, is ready then, gives its Pods its own
// address, and is the same one after a restart, with a token that is long spent.
func TestAStarterThatCallsHome(t *testing.T) {
	c := podstest.New(t, pods.Audience)
	host, err := line.NewHost(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{5}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	host.Carried = func(string, string) func(net.Conn) { return nil }
	agenity := httptest.NewServer(host)
	defer agenity.Close()
	door := line.Door{To: "ws" + strings.TrimPrefix(agenity.URL, "http") + "/building", As: "cellar", Token: host.Invite("cellar", time.Hour), Key: host.Fingerprint()}

	is := &starter{Around: places.Around{Version: func() string { return "v1" }, Dial: func(line.Door, ed25519.PrivateKey) places.Dials { return nil }}}
	is.settings = pods.Settings{Namespace: podstest.Namespace, Owner: "agenity", AgentImage: "example.org/agent:1", CPUs: 4, MemoryMiB: 8192, Disk: "10Gi", Pods: 20, Say: t.Logf}
	is.listen, is.pass, is.key = freePort(t), freePort(t), podstest.Secret
	is.here = "ws://" + strings.Replace(is.pass, "127.0.0.1", "localhost", 1)
	cluster := &pods.Cluster{Address: c.URL, TokenFile: c.TokenOfPods, Client: c.Client}

	run := func(door line.Door) (stop func()) {
		t.Setenv(line.Variable, door.String())
		ctx, cancel := context.WithCancel(context.Background())
		over := make(chan error, 1)
		p := pods.New(cluster, is.settings)
		go p.Run(ctx)
		go func() { over <- is.callsHome(ctx, cluster, p) }()
		return func() {
			cancel()
			if err := <-over; err != nil {
				t.Errorf("it ends with %v", err)
			}
		}
	}
	ready := func() {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			code, said := gets(t, "http://"+is.listen+"/ready")
			if code == 200 {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("it is not ready: %d %s", code, said)
			}
		}
	}
	stop := run(door)
	ready()

	at := places.Called("cellar", func(ctx context.Context) (net.Conn, error) { return host.Orders(ctx, "cellar") })
	facts, err := at.Facts(t.Context())
	if err != nil || facts.MemoryMiB != 8192 || !strings.HasSuffix(facts.Wall, is.listen[strings.LastIndex(is.listen, ":"):]) {
		t.Errorf("what it says of its cluster: %+v, %v", facts, err)
	}
	// Nobody gives an order at one of its ports, and the wall answers.
	for _, address := range []string{is.listen, is.pass} {
		for _, path := range []string{"/v1/pods", "/v1/most"} {
			if code, _ := gets(t, "http://"+address+path); code != http.StatusNotFound {
				t.Errorf("%s%s answers %d", address, path, code)
			}
		}
	}
	if code, _ := gets(t, "http://"+facts.Wall+"/healthz"); code != 200 {
		t.Errorf("the wall that a box must not reach answers nobody: %d", code)
	}
	pass := line.Door{To: line.Beside + "box", As: "r1", Token: "a token", Key: "SHA256:x"}
	if _, err := at.Start(t.Context(), places.Order{ID: "r1-abcdefgh", Name: "a round", Job: true, CPUs: 1, MemoryMiB: 512, DiskMiB: 1024, EndsAfter: time.Minute,
		Arguments: []string{"round-box", "first"}, Settings: map[string]string{line.Variable: pass.String()}}); err != nil {
		t.Fatal(err)
	}
	made, _ := json.Marshal(c.Made())
	var got line.Door
	for _, one := range strings.SplitAfter(string(made), `"name":"`+line.Variable+`","value":`) {
		var setting string
		if json.NewDecoder(strings.NewReader(one)).Decode(&setting) == nil {
			_ = json.Unmarshal([]byte(setting), &got)
		}
	}
	if _, port, _ := net.SplitHostPort(is.pass); got.To != "ws://127.0.0.1:"+port+"/box" && got.To != "ws://[::1]:"+port+"/box" || got.Token != pass.Token {
		t.Errorf("the Pod is told to call at %q", got.To)
	}

	stop()
	stop = run(line.Door{To: door.To, As: door.As, Key: door.Key, Token: "spent"})
	ready()
	stop()

	// Another program with the same command, which somebody has read, is not let in, and says so.
	c2 := podstest.New(t, pods.Audience)
	cluster = &pods.Cluster{Address: c2.URL, TokenFile: c2.TokenOfPods, Client: c2.Client}
	stop = run(door)
	defer func() { stop() }()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		code, said := gets(t, "http://"+is.listen+"/ready")
		if code == 200 {
			t.Fatal("a second one is let in with the same token")
		}
		if strings.HasPrefix(said, "Agenity does not let this program in: ") {
			t.Log(said)
			return
		}
		if time.Now().After(end) {
			t.Fatalf("it says %d %q", code, said)
		}
	}
}

func TestWhereItsPodsCall(t *testing.T) {
	for here, want := range map[string]string{
		"ws://127.0.0.1:9092": "ws://127.0.0.1:9092 127.0.0.1:9091",
		"ws://[fd00::7]:9092": "ws://[fd00::7]:9092 [fd00::7]:9091",
		"http://x:1":          "error",
		"ws://127.0.0.1":      "error",
		"":                    "error",
	} {
		door, wall, err := addressHere(t.Context(), here, ":9091")
		got := door + " " + wall
		if err != nil {
			got = "error"
		}
		if got != want {
			t.Errorf("%q: %q, %v", here, got, err)
		}
	}
}
