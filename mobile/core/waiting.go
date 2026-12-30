package core

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/rooms"
)

// Notes is what a phone shows while the app is closed. The calls come one after the other, from
// another thread.
type Notes interface {
	// Say shows the newest message of a chat, in the place of an earlier one of the same chat. asks
	// is that the agent waits for a yes or a no.
	Say(chat, title, text string, asks bool)
	// Read takes it away: the person has read it elsewhere.
	Read(chat string)
	// Works is true while the phone must not fall asleep.
	Works(on bool)
	// Keep is what Listen needs the next time, so that nothing is said twice.
	Keep(shown string)
	// Over is said when this phone was removed at Agenity. Nothing comes after it.
	Over(why string)
}

// shown is what the person knows already.
type shown struct {
	Since time.Time            `json:"since"` // by the clock of Agenity; nothing from before is news
	Chats map[string]time.Time `json:"chats,omitempty"`
}

// Waiting is a phone whose app is closed. It has no line to Agenity, which would keep it awake. It
// waits at the hub for a bell that says nothing, then opens the line for a moment and looks.
type Waiting struct {
	k     kept
	notes Notes
	ctx   context.Context
	stop  context.CancelFunc
	nudge chan struct{}

	one   sync.Mutex // one line at a time: the hub knows this phone by one key
	shown shown

	mu    sync.Mutex
	ends  context.CancelFunc // the waiting at the hub, nil while it does not
	since time.Time          // when that began, by the clock on the wall: the other one stands still in a phone that sleeps
}

// Listen begins to wait, with what Connect returned, and with what the last one gave to Keep, or "".
func Listen(connection, before string, notes Notes) (*Waiting, error) {
	var k kept
	if json.Unmarshal([]byte(connection), &k) != nil || len(k.Seed) != ed25519.SeedSize || k.Door.As == "" {
		return nil, errors.New("What this phone knows of its Agenity cannot be read. Connect it again.")
	}
	w := &Waiting{k: k, notes: notes, nudge: make(chan struct{}, 1)}
	_ = json.Unmarshal([]byte(before), &w.shown) // else everything unread is news
	w.ctx, w.stop = context.WithCancel(context.Background())
	go w.keep()
	return w, nil
}

// Since is what to give Listen when the app has just been open: the person has seen the list of the
// chats, and at is when the newest message in it was written, as Agenity has said it.
func Since(before, at string) string {
	var is shown
	_ = json.Unmarshal([]byte(before), &is)
	if t, err := time.Parse(time.RFC3339Nano, at); err == nil && t.After(is.Since) {
		is.Since, is.Chats = t, nil
	}
	b, _ := json.Marshal(is)
	return string(b)
}

// Close ends it. Nothing is said after it, but for what is being said.
func (w *Waiting) Close() { w.stop() }

// Nudge is said when the phone has another network (changed), and now and then: a connection that is
// gone does not say so itself.
func (w *Waiting) Nudge(changed bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !changed && w.ends != nil && time.Now().Round(0).Sub(w.since) < overdue {
		return
	}
	rooms.Fresh()
	select {
	case w.nudge <- struct{}{}:
	default:
	}
	if w.ends != nil {
		w.ends()
	}
}

// overdue is after how long the hub has answered for certain, with a bell or without.
const overdue = 5 * time.Minute

// Answer sends what the person writes into a note.
func (w *Waiting) Answer(chat, text string) error {
	body, _ := json.Marshal(map[string]string{"body": text})
	w.mu.Lock()
	if w.ends != nil {
		w.ends() // the hub knows this phone by one key, so it can do one thing at a time
	}
	w.mu.Unlock()
	err := w.with(func(ctx context.Context, client *http.Client) error {
		a, err := ask(ctx, client, http.MethodPost, "/api/v1/chats/"+url.PathEscape(chat)+"/messages", string(body))
		if err == nil && a.Status/100 != 2 {
			var said struct{ Error string }
			_ = json.Unmarshal(a.Body, &said)
			return errSaid(cmp.Or(said.Error, "Agenity did not take it."))
		}
		return err
	})
	var no errSaid
	if err != nil && !errors.As(err, &no) {
		return errors.New(sentence(err))
	}
	return err
}

// errSaid is a no of Agenity, in its own words.
type errSaid string

func (e errSaid) Error() string { return string(e) }

// with opens the line for one thing. After Close it still ends what the person has begun.
func (w *Waiting) with(do func(context.Context, *http.Client) error) error {
	w.one.Lock()
	defer w.one.Unlock()
	w.notes.Works(true)
	defer w.notes.Works(false)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(w.ctx), 45*time.Second)
	defer cancel()
	visit, err := call(ctx, w.k)
	if err != nil {
		return err
	}
	defer visit.Close()
	client := over(visit)
	defer client.CloseIdleConnections()
	return do(ctx, client)
}

// The pauses after a no. The way that a phone has at night can be gone for hours.
var rests = []time.Duration{2 * time.Second, 10 * time.Second, 30 * time.Second, time.Minute, 5 * time.Minute, 15 * time.Minute}

func (w *Waiting) keep() {
	look := true // the bell may have rung before
	for fails := 0; w.ctx.Err() == nil; {
		var err error
		if look {
			if err = w.look(); err == nil {
				look = false
			}
		} else {
			began := time.Now()
			if look, err = w.rung(); err == nil && !look && time.Since(began) < 10*time.Second {
				err = errors.New("the hub does not let this phone wait") // else it would ask again and again
			}
		}
		switch {
		case w.ctx.Err() != nil:
			return
		case err == nil:
			fails = 0
			continue
		case out(err):
			w.notes.Over(sentence(err))
			return
		}
		look = true // nobody knows what came meanwhile
		select {
		case <-w.ctx.Done():
			return
		case <-w.nudge:
			fails = 0
		case <-time.After(rests[min(fails, len(rests)-1)]):
			fails++
		}
	}
}

// rung waits for the bell. An error is a way that broke, also by Nudge.
func (w *Waiting) rung() (bool, error) {
	select { // the other network was there before this began
	case <-w.nudge:
	default:
	}
	ctx, cancel := context.WithCancel(w.ctx)
	defer cancel()
	w.one.Lock()
	defer w.one.Unlock()
	w.mu.Lock()
	w.ends, w.since = cancel, time.Now().Round(0)
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		w.ends = nil
		w.mu.Unlock()
	}()
	room := rooms.Room{Hub: strings.TrimPrefix(w.k.Door.To, "hub+"), Name: rooms.Of(w.k.Door.Key), Key: ed25519.NewKeyFromSeed(w.k.Seed)}
	return room.Rung(ctx)
}

// look opens the line, and says what is new.
func (w *Waiting) look() error {
	var got struct {
		ForYou *int `json:"for_you"` // nil from an Agenity before there were kinds of messages
		Chats  []struct {
			Name, Team   string
			Lead, Itself bool
			Through      bool // Agenity itself tells the person of it, so it is not said twice
			Unread       int
			Last         struct {
				ByPerson bool `json:"by_person"`
				Text     string
				Kind     string
				At       time.Time
			}
			Calls *struct { // an open question or an unread answer: only that is worth a note
				Text     string
				At       time.Time
				Question bool
				Choices  []string
			}
		}
	}
	err := w.with(func(ctx context.Context, client *http.Client) error {
		a, err := ask(ctx, client, http.MethodGet, "/api/v1/chats", "")
		if err != nil {
			return err
		}
		if a.Status != http.StatusOK || json.NewDecoder(bytes.NewReader(a.Body)).Decode(&got) != nil {
			return errors.New("the chats cannot be read")
		}
		return nil
	})
	if err != nil || w.ctx.Err() != nil {
		return err
	}
	chats := map[string]time.Time{}
	for _, c := range got.Chats {
		at, text, asks := c.Last.At, c.Last.Text, c.Last.Kind == "question"
		if none := got.ForYou != nil && c.Calls == nil; none || got.ForYou == nil && (c.Unread == 0 || c.Last.ByPerson) {
			w.notes.Read(c.Name) // or it was answered elsewhere
			continue
		} else if c.Calls != nil {
			at, text, asks, c.Through = c.Calls.At, c.Calls.Text, c.Calls.Question && len(c.Calls.Choices) == 0, false
		}
		switch {
		case !c.Through && at.After(w.shown.Since) && at.After(w.shown.Chats[c.Name]):
			title := c.Name
			if c.Lead {
				title = "Tech Lead"
			}
			if !c.Itself && c.Team != "" {
				title += " · " + c.Team
			}
			w.notes.Say(c.Name, title, text, asks)
			fallthrough
		default:
			chats[c.Name] = at
		}
	}
	w.shown.Chats = chats
	b, _ := json.Marshal(w.shown)
	w.notes.Keep(string(b))
	return nil
}
