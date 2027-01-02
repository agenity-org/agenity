package connectors

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/places"
)

// stage stands for the container: it starts an adapter as a process, and says of a host what the gate of a container
// would say. The real one is in internal/delivery.
type stage struct {
	t       *testing.T
	limit   time.Duration
	refuses []string
	last    Call
}

func (b *stage) Run(ctx context.Context, c Call) (Done, error) {
	b.last = c
	dir := b.t.TempDir()
	if err := c.Files.Write(filepath.Join(dir, c.Connector), c.Program); err != nil {
		return Done{}, err
	}
	b.t.Setenv("CHEPHERD_ADAPTERS_DIR", dir)
	if b.limit > 0 {
		c.Limit = b.limit
	}
	d, err := beside(ctx, c)
	d.Refused = b.refuses
	return d, err
}

const (
	hillsPlace = "{kind: place, form: places, internet: true}"
	// adapted has an adapter that names one host and takes one account.
	adapted = "adapter: run\nreaches: [api.example.com]\n" + hillsKey
)

func withAdapter(script string) Files {
	f := hills(hillsPlace, adapted)
	f["run"] = []byte("#!/bin/bash\n" + script)
	return f
}

func hillsAt(t *testing.T, script string, b *stage) (*Shelf, places.Place) {
	t.Helper()
	b.t = t
	s, _ := added(t, withAdapter(script), map[string]string{"hills.account": "s3cret", "iogrid-api": "another"})
	s.Boxes(b)
	p, err := s.Place("hills", "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	return s, p
}

// An adapter is called like any service, and it has its own account and no other variable of Agenity.
func TestAnAdapterSpeaksForItsService(t *testing.T) {
	alone(t)
	t.Setenv("CHEPHERD_SECRET_OF_AGENITY", "never")
	b := &stage{}
	_, p := hillsAt(t, `
if [ "$REQUEST_METHOD $PATH_INFO" = "GET /programs" ] && [ "$AGENITY_ACCOUNT" = s3cret ] && [ "$AGENITY_KIND/$AGENITY_SERVICE" = place/hills ] && ! env | grep -q -e never -e another; then
  printf 'Content-Type: application/json\n\n{"programs":[{"id":"p1","phase":"running"}]}'
elif [ "$REQUEST_METHOD $PATH_INFO" = "POST /programs" ]; then
  printf 'Status: 402\nContent-Type: application/json\n\n{"error":"no_credit","message":"%s"}' "$(wc -c)"
else
  printf 'Status: 404 Not Found\nContent-Type: text/plain\n\nno'
fi`, b)
	all, err := p.List(t.Context())
	if err != nil || len(all) != 1 || all[0].ID != "p1" {
		t.Errorf("%v %v", all, err)
	}
	// The registers name the place by the address of its adapter, and whoever starts an agent there comes with that one.
	s, _ := added(t, withAdapter(`printf 'Content-Type: application/json\n\n{"programs":[{"id":"at-%s"}]}' "$AGENITY_ADDRESS"`), nil)
	s.Boxes(&stage{t: t})
	it, _ := s.Get("hills")
	there, err := s.PlaceOf("hills", AdapterAddress("hills", it.Gives[0]))
	if err != nil {
		t.Fatal(err)
	}
	if all, err := there.List(t.Context()); err != nil || len(all) != 1 || all[0].ID != "at-" {
		t.Errorf("%+v %v", all, err)
	}
	if b.last.Limit == 0 || len(b.last.Reaches) != 1 || b.last.Reaches[0] != "api.example.com" {
		t.Errorf("%v %v", b.last.Limit, b.last.Reaches)
	}
	_, err = p.Start(t.Context(), places.Order{ID: "a", Image: "x@sha256:" + strings.Repeat("0", 64), CPUs: 1, MemoryMiB: 512, DiskMiB: 512, Internet: true, Stays: true})
	var no *places.Refusal
	if !errors.As(err, &no) || no.Code != "no_credit" || no.Message == "0" {
		t.Errorf("what was sent did not arrive, or the no of the service: %v", err)
	}
}

// An adapter that lies, hangs, breaks or wants more than its file says is refused and named.
func TestAnAdapterThatMisbehaves(t *testing.T) {
	alone(t)
	good := `printf 'Content-Type: application/json\n\n{"programs":[]}'`
	for what, c := range map[string]struct {
		script, says string
		b            stage
	}{
		"lies":             {`echo '{"programs":[]}'`, "The adapter of Hills gives an answer that is none", stage{}},
		"has a wrong code": {`printf 'Status: fine\n\n{}'`, `with the status "fine"`, stage{}},
		"hangs":            {`sleep 600`, "The adapter of Hills did not come to an end, so Agenity has stopped it.", stage{limit: 300 * time.Millisecond}},
		"breaks":           {`echo one >&2; echo "no such thing" >&2; exit 3`, "The adapter of Hills ended with an error (3). no such thing", stage{}},
		"wants more":       {good, "wanted to reach evil.example.com, which its file does not name. Agenity did not let it.", stage{refuses: []string{"evil.example.com"}}},
	} {
		t.Run(what, func(t *testing.T) {
			s, p := hillsAt(t, c.script, &c.b)
			_, err := p.List(t.Context())
			var no *places.Refusal
			if !errors.As(err, &no) || !strings.Contains(no.Message, c.says) {
				t.Errorf("want %q, got %v", c.says, err)
			}
			if !strings.Contains(s.Trouble("hills"), c.says) {
				t.Errorf("the shelf does not name it: %q", s.Trouble("hills"))
			}
		})
	}
}

// An account goes to an adapter only after a yes to this very folder, and only for what is switched on.
func TestWhoGetsAnAccount(t *testing.T) {
	alone(t)
	accounts := map[string]string{"hills.account": "s3cret"}
	s, dir := added(t, withAdapter("exit 0"), accounts)
	it, _ := s.Get("hills")
	if got := s.accountFor(it, it.Gives[0], it.goal("")); got != "s3cret" {
		t.Errorf("after the yes: %q", got)
	}
	tried, err := s.Read(withAdapter("exit 1"), nil, map[string]string{"account": "typed"})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.accountFor(tried, tried.Gives[0], tried.goal("")); got != "typed" {
		t.Errorf("a try has what was typed for it, not %q", got)
	}
	if tried, err = s.Read(withAdapter("exit 1"), nil, nil); err != nil || s.accountFor(tried, tried.Gives[0], tried.goal("")) != "" {
		t.Errorf("a new version got the account before the yes: %v", err)
	}
	if err := s.Yes(tried, "https://git.example.com/hills", "anna"); err != nil {
		t.Fatal(err)
	}
	if s.accountFor(it, it.Gives[0], it.goal("")) != "" {
		t.Error("the version before still gets it")
	}
	it, _ = s.Get("hills")
	if err := s.Switch("hills", Place, "hills", false); err != nil || s.accountFor(it, it.Gives[0], it.goal("")) != "" {
		t.Errorf("it gets it while it is switched off: %v", err)
	}
	if err := s.Remove("hills"); err != nil || s.accountFor(it, it.Gives[0], it.goal("")) != "" {
		t.Errorf("it gets it after it was removed: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "connected.json")); strings.Contains(string(b), "typed") || strings.Contains(string(b), "s3cret") {
		t.Errorf("an account lies beside the folder: %s", b)
	}
}

// A place says where its program answers. Agenity goes there only when the file names that host.
func TestWhereAPlaceSendsAgenity(t *testing.T) {
	alone(t)
	s, _ := added(t, withAdapter("exit 0"), map[string]string{"hills.account": "s3cret"})
	c, err := s.Place("hills", "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if at, key, err := c.Reach(places.Status{Address: "https://api.example.com/programs/p1/http", WithAccount: true}); err != nil || at == "" || key != "s3cret" {
		t.Errorf("%q %q %v", at, key, err)
	}
	if _, key, err := c.Reach(places.Status{Address: "https://api.example.com/p1"}); err != nil || key != "" {
		t.Errorf("it got an account that it does not need: %v", err)
	}
	for _, other := range []string{"https://evil.example.com/p1", "http://api.example.com/p1", "http://169.254.169.254/", "nowhere"} {
		if at, key, err := c.Reach(places.Status{Address: other, WithAccount: true}); err == nil || at != "" || key != "" {
			t.Errorf("%s: %q %q %v", other, at, key, err)
		}
	}
}

// Nobody else's adapter runs beside Agenity.
func TestAnAdapterWithoutAContainer(t *testing.T) {
	alone(t)
	s, _ := added(t, withAdapter("exit 0"), nil)
	p, err := s.Place("hills", "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.List(t.Context()); err == nil {
		t.Error("it ran")
	}
}

// A try of an adapter goes the same way, and says what came of each kind.
func TestATryOfAnAdapter(t *testing.T) {
	alone(t)
	s := &Shelf{}
	if err := s.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	b := &stage{t: t}
	s.Boxes(b)
	files := withAdapter(`[ "$AGENITY_ACCOUNT" = typed ] && printf 'Content-Type: application/json\n\n{"programs":[]}' || printf 'Status: 401\n\n{"error":"no_account","message":"Hills does not know this key."}'`)
	for typed, want := range map[string]Found{
		"":      {Place, "hills", "Hills", Untried, "Hills account: Key is missing.", "", nil},
		"wrong": {Place, "hills", "Hills", Fails, "Hills does not know this key.", "", nil},
		"typed": {Place, "hills", "Hills", Works, "It takes orders. 0 programs run there now.", "", nil},
	} {
		it, err := s.Read(files, nil, map[string]string{"account": typed})
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Try(t.Context(), it, nil); len(got) != 1 || got[0] != want {
			t.Errorf("%q: %+v", typed, got)
		}
	}
}

// An agent of somebody else gets its work through an adapter as well, until its service is switched off.
func TestAnAgentThroughAnAdapter(t *testing.T) {
	alone(t)
	files := hills("{kind: agents, form: a2a}", adapted)
	files["run"] = []byte(`#!/bin/bash
printf 'Content-Type: application/json\n\n'
if [ "$PATH_INFO" = /.well-known/agent-card.json ]; then
  printf '{"name":"Reader","supportedInterfaces":[{"url":"http://%s%s","protocolBinding":"JSONRPC","protocolVersion":"1.0"}]}' "$SERVER_NAME" "$SCRIPT_NAME"
else
  printf '{"jsonrpc":"2.0","id":1,"result":{"task":{"id":"%s"}}}' "$AGENITY_ACCOUNT"
fi`)
	s, _ := added(t, files, map[string]string{"hills.account": "s3cret"})
	s.Boxes(&stage{t: t})
	all := s.Agents()
	if len(all) != 1 {
		t.Fatalf("%+v", all)
	}
	a, is, err := s.Agent(t.Context(), all[0].Card)
	if err != nil || !is || a.Name != "Reader" {
		t.Fatalf("%+v %v %v", a, is, err)
	}
	if task, _, err := a.Send(t.Context(), "1", "Read it."); err != nil || task != "s3cret" {
		t.Errorf("%q %v", task, err)
	}
	if err := s.Switch("hills", Agents, "hills", false); err != nil {
		t.Fatal(err)
	}
	if _, is, err := s.Agent(t.Context(), all[0].Card); !is || err == nil || len(s.Agents()) != 0 {
		t.Errorf("switched off, it still works: %v %v", is, err)
	}
	if _, is, _ := s.Agent(t.Context(), "https://another.example.com"); is {
		t.Error("an agent of nobody is one of a connector")
	}
}

// The transport for adapters leads to what the shelf has, and leaves other addresses alone.
func TestTheWayThroughAnAdapter(t *testing.T) {
	alone(t)
	s, _ := added(t, withAdapter(`printf 'Content-Type: text/plain\n\n%s %s %s' "$PATH_INFO" "$QUERY_STRING" "$HTTP_AUTHORIZATION"`), nil)
	s.Boxes(&stage{t: t})
	client := http.Client{Transport: s.Through(nil)}
	ask := func(address string) (string, error) {
		req, err := http.NewRequest(http.MethodGet, address, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer of-somebody-else")
		a, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer a.Body.Close()
		b, err := io.ReadAll(a.Body)
		return string(b), err
	}
	it, _ := s.Get("hills")
	at := AdapterAddress("hills", it.Gives[0])
	if got, err := ask(at + "/programs?a=b"); err != nil || got != "/programs a=b " {
		t.Errorf("%q %v", got, err)
	}
	for _, other := range []string{"http://valleys.adapter.invalid/place/hills", "http://hills.adapter.invalid/voice/hills", "http://hills.adapter.invalid/"} {
		if got, err := ask(other); err == nil {
			t.Errorf("%s: %q", other, got)
		}
	}
}
