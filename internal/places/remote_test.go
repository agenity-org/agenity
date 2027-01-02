package places

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// hills is a made-up place that speaks the open form of places, in the words of docs/PLUGINS.md.
func hills(t *testing.T, answers http.HandlerFunc) (*Remote, *[]string) {
	t.Helper()
	asked := &[]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		*asked = append(*asked, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization")+" "+string(b))
		answers(w, r)
	}))
	t.Cleanup(srv.Close)
	return &Remote{Name: "Hills", Address: srv.URL + "/v1/", Key: func() string { return "made-up" }, USD: 0.5, Internet: true, Pause: time.Millisecond}, asked
}

func small(id string) Order {
	return Order{ID: id, Name: "Ada", Image: "ghcr.io/example/agent:1", CPUs: 2, MemoryMiB: 4096, Stays: true, Internet: true}
}

func TestTheFormOfPlaces(t *testing.T) {
	states := []string{`{"id":"p/1","state":"waiting"}`, `no answer`, `{"id":"p/1","state":"waiting"}`, `{"id":"p/1","state":"ready","address":"https://hills.example/p1","with_account":true}`}
	place, asked := hills(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST":
			_, _ = io.WriteString(w, `{"id":"p/1","state":"waiting"}`)
		case r.Method == "DELETE":
			w.WriteHeader(404)
			_, _ = io.WriteString(w, `{"error":"not_found","message":"It is gone."}`)
		case strings.HasSuffix(r.URL.Path, "/log"):
			_, _ = io.WriteString(w, "what it wrote")
		case r.URL.Path == "/v1/programs":
			_, _ = io.WriteString(w, `{"programs":[{"id":"p/1","state":"ready"}]}`)
		default:
			_, _ = io.WriteString(w, states[0])
			states = states[1:]
		}
	})
	o := small("a1")
	o.Stays, o.EndsAfter = false, 90*time.Second
	s, err := place.Start(t.Context(), o)
	if err != nil || s.ID != "p/1" || s.State != Waiting {
		t.Fatalf("%+v, %v", s, err)
	}
	var sent map[string]any
	_ = json.Unmarshal([]byte((*asked)[0][strings.Index((*asked)[0], "{"):]), &sent)
	if !strings.HasPrefix((*asked)[0], "POST /v1/programs Bearer made-up {") || sent["id"] != "a1" || sent["ends_after_secs"] != 90.0 || sent["cpus"] != 2.0 || len(sent) != 7 {
		t.Errorf("it was asked %s", (*asked)[0])
	}
	if s, err = place.State(t.Context(), s.ID, s); err != nil || s.State != Ready || s.Address != "https://hills.example/p1" || !s.WithAccount {
		t.Errorf("%+v, %v", s, err)
	}
	if all, err := place.List(t.Context()); err != nil || len(all) != 1 {
		t.Errorf("%+v, %v", all, err)
	}
	if log, err := place.Log(t.Context(), s.ID); err != nil || log != "what it wrote" {
		t.Errorf("%q, %v", log, err)
	}
	if err := place.Stop(t.Context(), s.ID); err != nil {
		t.Errorf("one that is gone: %v", err)
	}
	if got := (*asked)[len(*asked)-2:]; !slices.Equal(got, []string{"GET /v1/programs/p/1/log Bearer made-up ", "DELETE /v1/programs/p/1 Bearer made-up "}) {
		t.Errorf("%q", got)
	}
	if place.Cost(small("a")) != 1 {
		t.Errorf("two processors cost %f", place.Cost(small("a")))
	}
}

// What a place cannot do is said before anything goes there.
func TestAPlaceIsNotAskedForWhatItHasNot(t *testing.T) {
	place, asked := hills(t, func(http.ResponseWriter, *http.Request) {})
	private, signed := small("p"), small("s")
	private.Level, signed.SignIn = Sealed, "mine"
	if _, err := place.Start(t.Context(), private); CodeOf(err) != NoLevel {
		t.Errorf("a project that is not public: %v", err)
	}
	if _, err := place.Start(t.Context(), signed); CodeOf(err) != NotPossible {
		t.Errorf("a sign-in: %v", err)
	}
	place.Levels = []Level{Standard, Sealed}
	most := small("e")
	most.Level = EncryptedMemory
	if _, err := place.Start(t.Context(), most); CodeOf(err) != NoLevel {
		t.Errorf("it went to a weaker computer: %v", err)
	}
	place.Internet = false
	if err := place.Offers(t.Context(), small("a")); CodeOf(err) != NoInternet {
		t.Errorf("no internet there: %v", err)
	}
	if len(*asked) > 0 {
		t.Errorf("it was asked: %v", *asked)
	}
}

// A no of the place comes to the person as the place says it, and an answer that is none is not taken for one.
func TestWhatAPlaceSays(t *testing.T) {
	status, body := 200, ""
	place, asked := hills(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status); _, _ = io.WriteString(w, body) })
	for _, c := range []struct {
		status     int
		body       string
		code, says string
		later      bool
	}{
		{402, `{"error":"insufficient_credit","message":"You have nothing left.","field":"x"}`, NoCredit, "You have nothing left.", false},
		{429, `{"error":"too_many"}`, TooMany, "Hills says no (too_many).", true},
		{503, `{"error":"programs_off"}`, Off, "Hills says no (programs_off).", false},
		{502, `<html>`, NotReached, "Hills answers with an error (502).", true},
		{200, `<html>`, NotReached, "Hills answers something that Agenity does not understand.", true},
		{200, `{}`, NotReached, "Hills says that it runs the program, and does not name it.", false},
		{302, ``, NotReached, "Hills answers with an error (302).", false},
	} {
		status, body = c.status, c.body
		var no *Refusal
		if _, err := place.Start(t.Context(), small("a")); !errors.As(err, &no) || no.Code != c.code || no.Message != c.says || no.Later != c.later {
			t.Errorf("%d %s: %+v", c.status, c.body, err)
		}
	}
	if len(*asked) != 7 {
		t.Errorf("%d questions", len(*asked))
	}
	place.Address = "http://127.0.0.1:1"
	if _, err := place.Start(t.Context(), small("a")); CodeOf(err) != NotReached {
		t.Errorf("nobody: %v", err)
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

func TestARemotePlaceRefusesAJob(t *testing.T) {
	job := Order{ID: "r1", Name: "a job", Job: true, CPUs: 2, MemoryMiB: 2048, DiskMiB: 4096, EndsAfter: time.Minute}
	if _, err := (&Remote{Name: "Hills"}).Start(t.Context(), job); CodeOf(err) != NotPossible {
		t.Error(err)
	}
}
