package runtimehttp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
)

// slow is a container that takes as long as the test wants.
type slow struct{ goes chan struct{} }

func (s slow) Run(ctx context.Context, _ connectors.Call) (connectors.Done, error) {
	select {
	case <-s.goes:
	case <-ctx.Done():
		return connectors.Done{}, ctx.Err()
	}
	return connectors.Done{Out: []byte("Content-Type: application/json\n\n{\"programs\":[]}")}, nil
}

// What stands in front of Agenity hears at once that an answer comes, also while a container still starts.
func TestTheAnswerOfATryBeginsAtOnce(t *testing.T) {
	h, _ := connecting(t)
	box := slow{make(chan struct{})}
	connectors.Here.Boxes(box)
	var read struct{ Sum string }
	answer(t, h.person, h.ada(), "POST", "/api/v1/connectors/read", folder(map[string]string{
		"connector.yaml": "version: agenity.org/v1\nkind: connector\nid: dale\nname: Dale\nabout: A made-up provider.\ngives: [{kind: place, form: places}]\nadapter: run\nreaches: [api.example.com]\n",
		"run":            "#!/bin/bash\n",
	}), 200, &read)

	head := make(chan struct{})
	w := &seesTheHead{ResponseRecorder: httptest.NewRecorder(), head: head}
	r := httptest.NewRequest("POST", "/api/v1/connectors/trial", strings.NewReader(`{"sum":"`+read.Sum+`"}`))
	r.Header.Set("Authorization", "Bearer "+h.ada())
	r.Header.Set("X-Agenity-Page", "1")
	over := make(chan struct{})
	go func() { defer close(over); h.person.Handler().ServeHTTP(w, r) }()
	select {
	case <-head: // the container has not begun yet
	case <-time.After(time.Minute):
		t.Fatal("no head while the container starts")
	}
	close(box.goes)
	<-over
	var is struct{ Found []connectors.Found }
	if err := json.Unmarshal(w.Body.Bytes(), &is); err != nil || w.Code != 200 || len(is.Found) != 1 || is.Found[0].Came != connectors.Works {
		t.Errorf("%d %s, %v", w.Code, w.Body, err)
	}
}

type seesTheHead struct {
	*httptest.ResponseRecorder
	head chan struct{}
}

func (s *seesTheHead) Flush() {
	if !s.Flushed {
		close(s.head)
	}
	s.ResponseRecorder.Flush()
}

// A front that gives a call up when it has no head for a while gets the whole answer.
func TestAFrontThatWaitsForTheHead(t *testing.T) {
	goes := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writesWhenThere(w, time.Millisecond, func() any { <-goes; return map[string]string{"it": "works"} })
	}))
	defer s.Close()
	front := &http.Client{Transport: &http.Transport{ResponseHeaderTimeout: 20 * time.Second}}
	a, err := front.Get(s.URL)
	if err != nil {
		close(goes)
		t.Fatal(err)
	}
	defer a.Body.Close()
	first := make([]byte, 3)
	if _, err := io.ReadFull(a.Body, first); err != nil || !bytes.Equal(first, []byte("   ")) {
		t.Errorf("while it waits: %q, %v", first, err)
	}
	close(goes)
	var is map[string]string
	if err := json.NewDecoder(a.Body).Decode(&is); err != nil || is["it"] != "works" || a.Header.Get("Content-Type") != "application/json" {
		t.Errorf("%v, %v", is, err)
	}
}
