package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/places"
)

// TestMain makes this program the adapter when Agenity starts it as one.
func TestMain(m *testing.M) {
	if os.Getenv("GATEWAY_INTERFACE") != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

// Agenity starts the adapter for each call, and what it asks arrives with the account for programs.
func TestAgenityStartsTheAdapter(t *testing.T) {
	g, _, a := newGrid(t)
	dir := t.TempDir()
	self, err := os.Executable()
	if err = errors.Join(err, os.Mkdir(dir+"/iogrid", 0o755), os.Symlink(self, dir+"/iogrid/adapter")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHEPHERD_ADAPTERS_DIR", dir)
	s := &connectors.Shelf{}
	s.Accounts(func(kind string, _ connectors.To) string {
		return map[string]string{"iogrid-programs": madeUpKey}[kind]
	})
	place, err := s.Place("iogrid", "", a.address, false)
	if err != nil {
		t.Fatal(err)
	}
	one, err := place.Start(t.Context(), agent("a1"))
	if err != nil || one.State != places.Waiting || g.programs[one.ID] == nil {
		t.Fatalf("%+v, %v", one, err)
	}
	if all, err := place.List(t.Context()); err != nil || len(all) != 1 || all[0].ID != one.ID {
		t.Errorf("%+v, %v", all, err)
	}
	if log, err := place.Log(t.Context(), one.ID); err != nil || log != "what it wrote" {
		t.Errorf("%q, %v", log, err)
	}
	if err := place.Stop(t.Context(), one.ID); err != nil || g.programs[one.ID].State != places.Stopping {
		t.Errorf("%+v, %v", g.programs[one.ID], err)
	}
}

// theirs stands in for ioGrid's interface for programs, version 1, and answers in its words.
type theirs struct {
	mu       sync.Mutex
	refuse   *places.Refusal // what it answers to everything
	status   int
	programs map[string]*program // by ID
	keys     map[string]string   // of an order: its program
	bodies   []string
	checks   func(map[string]any) *places.Refusal
}

const madeUpKey = "made-up-key"

func (g *theirs) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	no := func(status int, code, message, field string) {
		body := map[string]string{"error": code, "message": message}
		if field != "" {
			body["field"] = field
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	if g.refuse != nil {
		no(g.status, g.refuse.Code, g.refuse.Message, g.refuse.Field)
		return
	}
	if r.Header.Get("X-Iogrid-Api-Key") != madeUpKey {
		no(401, "invalid_api_key", "The API key is missing or not valid.", "")
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/v1/programs")
	id, what, _ := strings.Cut(strings.TrimPrefix(rest, "/"), "/")
	p := g.programs[id]
	if id != "" && p == nil {
		no(404, "not_found", "There is no such program.", "")
		return
	}
	say := func(status int, v any) { w.WriteHeader(status); _ = json.NewEncoder(w).Encode(v) }
	switch {
	case r.Method == "POST":
		b, _ := io.ReadAll(r.Body)
		g.bodies = append(g.bodies, string(b))
		var raw map[string]any
		_ = json.Unmarshal(b, &raw)
		if g.checks != nil {
			if wrong := g.checks(raw); wrong != nil {
				no(400, wrong.Code, wrong.Message, wrong.Field)
				return
			}
		}
		key := r.Header.Get("Idempotency-Key")
		if had := g.programs[g.keys[key]]; had != nil {
			say(200, had)
			return
		}
		id := fmt.Sprintf("%032x", len(g.programs)+1)
		p := &program{ID: id, Name: fmt.Sprint(raw["name"]), State: places.Waiting, Reason: "No computer is free now."}
		g.programs[id], g.keys[key] = p, id
		say(201, p)
	case what == "logs":
		_, _ = io.WriteString(w, "what it wrote")
	case r.Method == "DELETE":
		p.State = places.Stopping
		say(202, p)
	case id == "":
		all := []*program{}
		for _, p := range g.programs {
			all = append(all, p)
		}
		say(200, map[string]any{"programs": all})
	default:
		say(200, p)
	}
}

func (g *theirs) becomes(id string, state places.State, runs int, code *int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	b, _ := json.Marshal(map[string]any{"copies": []any{map[string]any{"copy": 1, "state": state, "runs": runs, "exit_code": code}}})
	p := g.programs[id]
	p.State, p.Reason = state, ""
	_ = json.Unmarshal(b, p)
}

// newGrid is ioGrid as Agenity sees it: through the form of places, which the adapter speaks.
func newGrid(t *testing.T) (*theirs, *places.Remote, *grid) {
	g := &theirs{programs: map[string]*program{}, keys: map[string]string{}}
	srv := httptest.NewServer(g)
	t.Cleanup(srv.Close)
	a := &grid{srv.URL, madeUpKey}
	form := httptest.NewServer(a.form())
	t.Cleanup(form.Close)
	return g, &places.Remote{Name: "ioGrid", Address: form.URL, USD: 0.0096, Internet: true, Levels: []places.Level{places.Standard}, Pause: 5 * time.Millisecond}, a
}

func agent(id string) places.Order {
	return places.Order{ID: id, Name: "Ada", Image: "ghcr.io/example/agent:1", CPUs: 2, MemoryMiB: 4096, Stays: true, Internet: true,
		Arguments: []string{"agenity", "elsewhere"}, Settings: map[string]string{"AGENITY_LINE": "made-up"}}
}

type vectors struct {
	Orders []struct {
		Order    json.RawMessage `json:"order"`
		Complete order           `json:"complete"`
		Size     int             `json:"size"`
	} `json:"orders"`
	WrongOrders []struct {
		Order json.RawMessage `json:"order"`
		Field string          `json:"field"`
	} `json:"wrong_orders"`
}

func readVectors(t *testing.T) (v vectors) {
	t.Helper()
	b, err := os.ReadFile("testdata/programs-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Orders) < 3 || len(v.WrongOrders) < 12 {
		t.Fatalf("%d orders and %d wrong ones", len(v.Orders), len(v.WrongOrders))
	}
	return v
}

// Our orders are what ioGrid's own test vectors have: the same fields, and the same size, which
// is what a program costs.
func TestOurOrdersAreThoseOfTheContract(t *testing.T) {
	g, place, _ := newGrid(t)
	for i, v := range readVectors(t).Orders {
		c := v.Complete
		if strings.Contains(string(v.Order), `"copies"`) || strings.Contains(string(v.Order), `"card_memory_mib"`) {
			var o map[string]any // Agenity orders neither
			_ = json.Unmarshal(v.Order, &o)
			delete(o, "copies")
			delete(o, "card_memory_mib")
			delete(o, "country")
			v.Order, _ = json.Marshal(o)
		}
		o := places.Order{ID: fmt.Sprint("o", i), Name: c.Name, Image: c.Image, Processor: c.Processor, CPUs: c.CPUs, MemoryMiB: c.MemoryMiB, Stays: c.Stays,
			EndsAfter: time.Duration(c.EndsAfter) * time.Second, Port: c.Port, Ready: c.Ready, Internet: c.Internet, Arguments: c.Arguments, Settings: c.Settings}
		if _, err := place.Start(t.Context(), o); err != nil {
			t.Fatal(err)
		}
		var sent, want order
		in := json.NewDecoder(strings.NewReader(g.bodies[len(g.bodies)-1]))
		in.DisallowUnknownFields()
		if err := in.Decode(&sent); err != nil {
			t.Fatal(err)
		}
		_ = json.Unmarshal(v.Order, &want)
		want.Processor, want.CPUs, want.MemoryMiB, want.Checked = c.Processor, c.CPUs, c.MemoryMiB, c.Checked // what it fills in itself
		if !reflect.DeepEqual(sent, want) {
			t.Errorf("order %d is %+v, want %+v", i, sent, want)
		}
		if cost := place.Cost(o); math.Abs(cost-float64(v.Size)*place.USD) > 1e-9 {
			t.Errorf("order %d costs %f, and has the size %d", i, cost, v.Size)
		}
	}
}

// Every no of the contract comes to the person as a sentence, with the field that it is about.
func TestWhatIoGridRefuses(t *testing.T) {
	g, place, a := newGrid(t)
	for _, v := range readVectors(t).WrongOrders {
		g.checks = func(map[string]any) *places.Refusal {
			return &places.Refusal{Code: "bad_order", Message: "It is wrong.", Field: v.Field}
		}
		var no *places.Refusal
		if _, err := place.Start(t.Context(), agent("w")); !errors.As(err, &no) || no.Code != places.BadOrder || no.Field != v.Field || no.Message != "It is wrong." || no.Later {
			t.Errorf("%s: %+v", v.Order, err)
		}
	}
	g.checks = nil
	for _, c := range []struct {
		status        int
		code, message string
		field         string
		want          string
		words         string
		later         bool
	}{
		{503, "programs_off", "ioGrid does not take programs yet.", "", places.Off, "ioGrid does not rent out computers yet.", false},
		{401, "invalid_api_key", "The key is not valid.", "", places.NoAccount, "Connect it again", false},
		{402, "insufficient_credit", "You have no GRID left.", "", places.NoCredit, "You have no GRID left.", false},
		{409, "idempotency_conflict", "Another order had this key.", "", places.Conflict, "Another order", false},
		{429, "too_many", "You have too many programs.", "", places.TooMany, "too many programs", true},
		{503, "registry_unavailable", "The registry does not answer.", "", places.NoRegistry, "The registry", true},
		{503, "billing_unavailable", "The credit could not be held.", "", places.NoBilling, "The credit", true},
		{400, "bad_order", "No internet.", "internet", places.NoInternet, "cannot reach the internet yet", false},
		{400, "bad_order", "No such level.", "level", places.NoLevel, "No computer on ioGrid keeps this from its owner yet", false},
	} {
		g.refuse, g.status = &places.Refusal{Code: c.code, Message: c.message, Field: c.field}, c.status
		var no *places.Refusal
		_, err := place.Start(t.Context(), agent("a"))
		if !errors.As(err, &no) || no.Code != c.want || !strings.Contains(no.Message, c.words) || no.Later != c.later {
			t.Errorf("%d %s: %+v", c.status, c.code, err)
		}
	}
	// What a gate in front of it says, and nobody at all.
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(502); _, _ = io.WriteString(w, "<html>") }))
	a.address = broken.URL
	if _, err := place.Start(t.Context(), agent("a")); places.CodeOf(err) != places.NotReached {
		t.Errorf("a gate: %v", err)
	}
	broken.Close()
	if _, err := place.Start(t.Context(), agent("a")); places.CodeOf(err) != places.NotReached {
		t.Errorf("nobody: %v", err)
	}
}

// Without an account it says so, and a level that is not the usual one is named in the order.
func TestWhoAsksAndForWhat(t *testing.T) {
	g, place, a := newGrid(t)
	place.Levels = []places.Level{places.Standard, places.Sealed}
	private := agent("p")
	private.Level = places.Sealed
	if _, err := place.Start(t.Context(), private); err != nil || !strings.Contains(g.bodies[0], `"level":"sealed"`) {
		t.Errorf("%v %v", g.bodies, err)
	}
	if _, err := place.Start(t.Context(), agent("a")); err != nil || strings.Contains(g.bodies[1], "level") {
		t.Errorf("an order of today has a field that ioGrid does not know: %v %v", g.bodies[1], err)
	}
	a.account = ""
	if err := place.Offers(t.Context(), agent("a")); places.CodeOf(err) != places.NoAccount || err.Error() != "Connect your account at ioGrid first." {
		t.Errorf("no account: %v", err)
	}
}

func TestTheLifeOfAProgramOnIoGrid(t *testing.T) {
	g, place, a := newGrid(t)
	s, err := place.Start(t.Context(), agent("a1"))
	if err != nil || s.State != places.Waiting || len(s.ID) != 32 {
		t.Fatalf("%+v, %v", s, err)
	}
	if want := a.address + "/v1/programs/" + s.ID + "/http"; s.Address != want || !s.WithAccount {
		t.Errorf("its port is at %q (%v), want %q with the account", s.Address, s.WithAccount, want)
	}
	if again, err := place.Start(t.Context(), agent("a1")); err != nil || again.ID != s.ID {
		t.Errorf("the same order again is another program: %+v, %v", again, err)
	}
	next := func(state places.State, runs int, code *int) {
		t.Helper()
		time.AfterFunc(20*time.Millisecond, func() { g.becomes(s.ID, state, runs, code) })
		now, err := place.State(t.Context(), s.ID, s)
		if err != nil || now.State != state || now.Runs != runs {
			t.Fatalf("after %s: %+v, %v", s.State, now, err)
		}
		s = now
	}
	next(places.Fetching, 1, nil)
	next(places.Starting, 1, nil)
	next(places.Ready, 1, nil)
	next(places.Waiting, 1, nil) // its computer went away
	next(places.Ready, 2, nil)   // on another one
	if all, err := place.List(t.Context()); err != nil || len(all) != 1 || all[0].Name != "Ada" {
		t.Errorf("%+v, %v", all, err)
	}
	if log, err := place.Log(t.Context(), s.ID); err != nil || log != "what it wrote" {
		t.Errorf("%q, %v", log, err)
	}
	next(places.Ended, 2, new(3))
	if s.ExitCode == nil || *s.ExitCode != 3 || !s.State.Over() {
		t.Errorf("%+v", s)
	}
	if err := place.Stop(t.Context(), s.ID); err != nil {
		t.Error(err)
	}
	if err := place.Stop(t.Context(), "nobody"); err != nil {
		t.Errorf("one that is not there: %v", err)
	}
	if _, err := place.State(t.Context(), "nobody", places.Status{}); places.CodeOf(err) != places.NotThere {
		t.Errorf("one that is not there: %v", err)
	}
	// While ioGrid does not answer, nothing is known, and nothing is made up.
	g.mu.Lock()
	g.refuse, g.status = &places.Refusal{Code: "internal", Message: "x"}, 503
	g.mu.Unlock()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if now, err := place.State(ctx, s.ID, s); err == nil {
		t.Errorf("it says %+v", now)
	}
	if hour := place.Cost(agent("a")); hour < 0.0191 || hour > 0.0193 {
		t.Errorf("two processors cost %f", hour)
	}
}
