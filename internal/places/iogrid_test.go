package places

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// grid stands in for ioGrid's interface for programs, version 1, and answers in its words.
type grid struct {
	mu       sync.Mutex
	refuse   *Refusal // what it answers to everything
	status   int
	programs map[string]*gridProgram // by ID
	keys     map[string]string       // of an order: its program
	bodies   []string
	checks   func(map[string]any) *Refusal
}

const madeUpKey = "made-up-key"

func (g *grid) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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
		p := &gridProgram{ID: id, Name: fmt.Sprint(raw["name"]), State: Waiting, Reason: "No computer is free now."}
		g.programs[id], g.keys[key] = p, id
		say(201, p)
	case what == "logs":
		_, _ = io.WriteString(w, "what it wrote")
	case r.Method == "DELETE":
		p.State = Stopping
		say(202, p)
	case id == "":
		all := []*gridProgram{}
		for _, p := range g.programs {
			all = append(all, p)
		}
		say(200, map[string]any{"programs": all})
	default:
		say(200, p)
	}
}

func (g *grid) becomes(id string, state State, runs int, code *int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	b, _ := json.Marshal(map[string]any{"copies": []any{map[string]any{"copy": 1, "state": state, "runs": runs, "exit_code": code}}})
	p := g.programs[id]
	p.State, p.Reason = state, ""
	_ = json.Unmarshal(b, p)
}

func newGrid(t *testing.T) (*grid, *IoGrid) {
	g := &grid{programs: map[string]*gridProgram{}, keys: map[string]string{}}
	srv := httptest.NewServer(g)
	t.Cleanup(srv.Close)
	return g, &IoGrid{Address: srv.URL, Key: func() string { return madeUpKey }, USD: 0.0096, Internet: true, Levels: []Level{Standard}, Pause: 5 * time.Millisecond}
}

func agent(id string) Order {
	return Order{ID: id, Name: "Ada", Image: "ghcr.io/example/agent:1", CPUs: 2, MemoryMiB: 4096, Stays: true, Internet: true,
		Arguments: []string{"agenity", "elsewhere"}, Settings: map[string]string{"AGENITY_LINE": "made-up"}}
}

type vectors struct {
	Orders []struct {
		Order    json.RawMessage `json:"order"`
		Complete gridOrder       `json:"complete"`
		Size     int             `json:"size"`
	} `json:"orders"`
	WrongOrders []struct {
		Order json.RawMessage `json:"order"`
		Field string          `json:"field"`
	} `json:"wrong_orders"`
}

func readVectors(t *testing.T) (v vectors) {
	t.Helper()
	b, err := os.ReadFile("testdata/iogrid-programs-v1.json")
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
	g, place := newGrid(t)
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
		o := Order{ID: fmt.Sprint("o", i), Name: c.Name, Image: c.Image, Processor: c.Processor, CPUs: c.CPUs, MemoryMiB: c.MemoryMiB, Stays: c.Stays,
			EndsAfter: time.Duration(c.EndsAfter) * time.Second, Port: c.Port, Ready: c.Ready, Internet: c.Internet, Arguments: c.Arguments, Settings: c.Settings}
		if _, err := place.Start(t.Context(), o); err != nil {
			t.Fatal(err)
		}
		var sent, want gridOrder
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
		if size(o) != v.Size {
			t.Errorf("order %d has the size %d, want %d", i, size(o), v.Size)
		}
	}
}

// Every no of the contract comes to the person as a sentence, with the field that it is about.
func TestWhatIoGridRefuses(t *testing.T) {
	g, place := newGrid(t)
	for _, v := range readVectors(t).WrongOrders {
		g.checks = func(map[string]any) *Refusal {
			return &Refusal{Code: "bad_order", Message: "It is wrong.", Field: v.Field}
		}
		var no *Refusal
		if _, err := place.Start(t.Context(), agent("w")); !errors.As(err, &no) || no.Code != BadOrder || no.Field != v.Field || no.Message != "It is wrong." || no.Later {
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
		{503, "programs_off", "ioGrid does not take programs yet.", "", Off, "ioGrid does not rent out computers yet.", false},
		{401, "invalid_api_key", "The key is not valid.", "", NoAccount, "Paste a new one", false},
		{402, "insufficient_credit", "You have no GRID left.", "", NoCredit, "You have no GRID left.", false},
		{409, "idempotency_conflict", "Another order had this key.", "", Conflict, "Another order", false},
		{429, "too_many", "You have too many programs.", "", TooMany, "too many programs", true},
		{503, "registry_unavailable", "The registry does not answer.", "", NoRegistry, "The registry", true},
		{503, "billing_unavailable", "The credit could not be held.", "", NoBilling, "The credit", true},
		{400, "bad_order", "No internet.", "internet", NoInternet, "cannot reach the internet yet", false},
		{400, "bad_order", "No such level.", "level", NoLevel, "no computer on ioGrid keeps it from its owner yet", false},
	} {
		g.refuse, g.status = &Refusal{Code: c.code, Message: c.message, Field: c.field}, c.status
		var no *Refusal
		_, err := place.Start(t.Context(), agent("a"))
		if !errors.As(err, &no) || no.Code != c.want || !strings.Contains(no.Message, c.words) || no.Later != c.later {
			t.Errorf("%d %s: %+v", c.status, c.code, err)
		}
	}
	// What a gate in front of it says, and nobody at all.
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(502); _, _ = io.WriteString(w, "<html>") }))
	place.Address = broken.URL
	if _, err := place.Start(t.Context(), agent("a")); CodeOf(err) != NotReached {
		t.Errorf("a gate: %v", err)
	}
	broken.Close()
	if _, err := place.Start(t.Context(), agent("a")); CodeOf(err) != NotReached {
		t.Errorf("nobody: %v", err)
	}
}

// What ioGrid cannot do is said before anything goes there.
func TestIoGridIsNotAskedForWhatItHasNot(t *testing.T) {
	g, place := newGrid(t)
	private := agent("p")
	private.Level = Sealed
	if _, err := place.Start(t.Context(), private); CodeOf(err) != NoLevel {
		t.Errorf("a project that is not public: %v", err)
	}
	place.Internet = false
	if err := place.Offers(t.Context(), agent("a")); CodeOf(err) != NoInternet {
		t.Errorf("no internet there: %v", err)
	}
	place.Key = func() string { return "" }
	if err := place.Offers(t.Context(), agent("a")); CodeOf(err) != NoAccount {
		t.Errorf("no key: %v", err)
	}
	if len(g.bodies) > 0 {
		t.Errorf("it was asked: %v", g.bodies)
	}
	// The day that it offers more, the order names the level.
	place.Internet, place.Levels, place.Key = true, []Level{Standard, Sealed}, func() string { return madeUpKey }
	if _, err := place.Start(t.Context(), private); err != nil || !strings.Contains(g.bodies[0], `"level":"sealed"`) {
		t.Errorf("%v %v", g.bodies, err)
	}
	if _, err := place.Start(t.Context(), agent("a")); err != nil || strings.Contains(g.bodies[1], "level") {
		t.Errorf("an order of today has a field that ioGrid does not know: %v %v", g.bodies[1], err)
	}
	most := agent("e")
	most.Level = EncryptedMemory
	if _, err := place.Start(t.Context(), most); CodeOf(err) != NoLevel {
		t.Errorf("it went to a weaker computer: %v", err)
	}
}

func TestTheLifeOfAProgramOnIoGrid(t *testing.T) {
	g, place := newGrid(t)
	s, err := place.Start(t.Context(), agent("a1"))
	if err != nil || s.State != Waiting || len(s.ID) != 32 {
		t.Fatalf("%+v, %v", s, err)
	}
	if again, err := place.Start(t.Context(), agent("a1")); err != nil || again.ID != s.ID {
		t.Errorf("the same order again is another program: %+v, %v", again, err)
	}
	next := func(state State, runs int, code *int) {
		t.Helper()
		time.AfterFunc(20*time.Millisecond, func() { g.becomes(s.ID, state, runs, code) })
		now, err := place.State(t.Context(), s.ID, s)
		if err != nil || now.State != state || now.Runs != runs {
			t.Fatalf("after %s: %+v, %v", s.State, now, err)
		}
		s = now
	}
	next(Fetching, 1, nil)
	next(Starting, 1, nil)
	next(Ready, 1, nil)
	next(Waiting, 1, nil) // its computer went away
	next(Ready, 2, nil)   // on another one
	if all, err := place.List(t.Context()); err != nil || len(all) != 1 || all[0].Name != "Ada" {
		t.Errorf("%+v, %v", all, err)
	}
	if log, err := place.Log(t.Context(), s.ID); err != nil || log != "what it wrote" {
		t.Errorf("%q, %v", log, err)
	}
	next(Ended, 2, new(3))
	if s.ExitCode == nil || *s.ExitCode != 3 || !s.State.Over() {
		t.Errorf("%+v", s)
	}
	if err := place.Stop(t.Context(), s.ID); err != nil {
		t.Error(err)
	}
	if err := place.Stop(t.Context(), "nobody"); err != nil {
		t.Errorf("one that is not there: %v", err)
	}
	if _, err := place.State(t.Context(), "nobody", Status{}); CodeOf(err) != NotThere {
		t.Errorf("one that is not there: %v", err)
	}
	// While ioGrid does not answer, nothing is known, and nothing is made up.
	g.mu.Lock()
	g.refuse, g.status = &Refusal{Code: "internal", Message: "x"}, 503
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

func TestTheLevels(t *testing.T) {
	for _, c := range []struct {
		offers, needs Level
		is            bool
	}{{Standard, "", true}, {Standard, Standard, true}, {Standard, Sealed, false}, {Sealed, Standard, true}, {EncryptedMemory, Sealed, true}, {Sealed, EncryptedMemory, false}, {"new", Standard, false}, {EncryptedMemory, "new", false}} {
		if got := c.offers.Covers(c.needs); got != c.is {
			t.Errorf("%s covers %s: %v", c.offers, c.needs, got)
		}
	}
	if err := (Order{ID: "a", CPUs: 1, MemoryMiB: 512, Stays: true, Level: "new"}).Check(); CodeOf(err) != BadOrder {
		t.Errorf("a level that nobody knows: %v", err)
	}
}
