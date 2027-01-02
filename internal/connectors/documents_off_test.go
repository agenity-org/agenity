package connectors

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// counted is a container for the adapter of a place of documents. It counts how often one was started.
type counted struct {
	calls atomic.Int32
	with  Done
	began chan string // with whose account, when a call is to go on until somebody ends it
	ended chan error
}

const anEmptyFolder = "Status: 207\nContent-Type: application/xml\n\n<multistatus xmlns=\"DAV:\"><response><href>/documents/example-documents/</href><propstat><prop><resourcetype><collection/></resourcetype></prop><status>HTTP/1.1 200 OK</status></propstat></response></multistatus>"

func (b *counted) Run(ctx context.Context, c Call) (Done, error) {
	b.calls.Add(1)
	if b.began == nil {
		return b.with, nil
	}
	b.began <- c.Env[accountVariable]
	select {
	case <-ctx.Done():
		b.ended <- context.Cause(ctx)
		return Done{}, ctx.Err()
	case <-time.After(6 * time.Second):
		b.ended <- nil
		return Done{}, nil
	}
}

func ofAnn(string, To) string { return "the key of ann" }

// exampleOf has the example of a place of documents on a shelf of its own.
func exampleOf(t *testing.T, b *counted) *Shelf {
	t.Helper()
	alone(t)
	files, err := Template(Documents)
	if err != nil {
		t.Fatal(err)
	}
	s := &Shelf{}
	if err := s.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	it, err := s.Read(files, map[string]string{"address": "https://files.example.com"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Yes(it, "a folder", "ann"); err != nil {
		t.Fatal(err)
	}
	s.Boxes(b)
	return s
}

// A call for a person ends when its service is switched off, like every other one: it holds their account. They hear that it is off.
func TestACallForAPersonEndsWhenItsServiceIsOff(t *testing.T) {
	b := &counted{began: make(chan string, 1), ended: make(chan error, 1)}
	s := exampleOf(t, b)
	way, err := s.DocumentsAt("example-documents", ofAnn)
	if err != nil {
		t.Fatal(err)
	}
	said := make(chan error, 1)
	go func() {
		_, err := way.List(context.Background(), "/")
		said <- err
	}()
	if with := <-b.began; with != "the key of ann" {
		t.Fatalf("it has %q", with)
	}
	if err := s.Switch("example-documents", Documents, "example-documents", false); err != nil {
		t.Fatal(err)
	}
	if why := <-b.ended; why == nil {
		t.Error("the adapter ran on to its own end after its service was switched off")
	}
	if err := <-said; !errors.Is(err, ErrNotOn) {
		t.Errorf("who asked hears: %v", err)
	}
}

// A way that somebody has opened before leads nowhere any more.
func TestAnOpenWayEndsWithItsService(t *testing.T) {
	for name, ends := range map[string]func(*Shelf) error{
		"switched off": func(s *Shelf) error { return s.Switch("example-documents", Documents, "example-documents", false) },
		"taken away":   func(s *Shelf) error { return s.Remove("example-documents") },
	} {
		t.Run(name, func(t *testing.T) {
			b := &counted{with: Done{Out: []byte(anEmptyFolder)}}
			s := exampleOf(t, b)
			way, err := s.DocumentsAt("example-documents", ofAnn)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := way.List(t.Context(), "/"); err != nil {
				t.Fatal(err)
			}
			if err := ends(s); err != nil {
				t.Fatal(err)
			}
			if _, err := way.List(t.Context(), "/"); !errors.Is(err, ErrNotOn) || b.calls.Load() != 1 {
				t.Errorf("its adapter was started again with the account of a person: %v, %d calls", err, b.calls.Load())
			}
		})
	}
}

// runs is a container that does what a test says.
type runs func(context.Context) (Done, error)

func (r runs) Run(ctx context.Context, _ Call) (Done, error) { return r(ctx) }

// Only a try goes on when its service is switched off meanwhile: whoever tries it waits for what comes of it.
func TestATryGoesOnWhenItsServiceIsSwitchedOff(t *testing.T) {
	s := exampleOf(t, nil)
	s.Boxes(runs(func(ctx context.Context) (Done, error) {
		if err := s.Switch("example-documents", Documents, "example-documents", false); err != nil {
			t.Error(err)
		}
		return Done{Out: []byte(anEmptyFolder)}, context.Cause(ctx)
	}))
	it, _ := s.Get("example-documents")
	if f := s.Try(t.Context(), it, ofAnn); f[0].Came != Works {
		t.Errorf("the try: %+v", f)
	}
	if now, _ := s.Get("example-documents"); now.Is(now.Gives[0]) {
		t.Error("it was not switched off")
	}
}

// What an adapter does wrong in a call for a person stands at its connector, where everybody reads it. What it wrote itself does not: it
// can name what only this person may see. Whoever tries the connector reads it there, and it stands nowhere.
func TestWhatGoesWrongForAPersonIsNamedWithoutWhatIsTheirs(t *testing.T) {
	s := exampleOf(t, &counted{with: Done{Code: 3, Says: "no such key: /plans/the dowry.md"}})
	it, _ := s.Get("example-documents")
	if f := s.Try(t.Context(), it, ofAnn); f[0].Came != Fails || !strings.Contains(f[0].Says, "dowry") || s.Trouble(it.ID) != "" {
		t.Errorf("a try: %+v, and everybody reads %q", f, s.Trouble(it.ID))
	}
	way, err := s.DocumentsAt("example-documents", ofAnn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := way.List(t.Context(), "/"); err == nil || !strings.Contains(err.Error(), "dowry") {
		t.Errorf("who asked hears: %v", err)
	}
	if says := s.Trouble("example-documents"); !strings.Contains(says, "ended with an error (3)") || strings.Contains(says, "dowry") {
		t.Errorf("everybody reads %q", says)
	}
}
