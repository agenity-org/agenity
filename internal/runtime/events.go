// Package runtime — Events: chronological log of runtime + MCP activity.
// Last N entries in memory + GET /api/v1/events HTTP endpoint + an
// events widget on the dashboard. Refs #80, #86.
//
// Events are RUNTIME-WIDE and high-volume — every spawn, exit, MCP call,
// scorecard update, verdict, membership change. The inbox (HumanInboxEntry)
// is the LOW-volume, high-signal-only sibling.
package runtime

import (
	"fmt"
	"sync"
	"time"
)

// Event is one log entry.
type Event struct {
	ID    string    `json:"id"`
	At    time.Time `json:"at"`
	Kind  string    `json:"kind"`            // spawn | exit | scorecard | verdict | mcp_call | membership_change | note | custom
	Actor string    `json:"actor,omitempty"` // who triggered this (agent name or "runtime")
	Body  string    `json:"body"`            // human-readable summary
	// Structured metadata (varies by Kind). Indexable in the dashboard's
	// events widget for filtering.
	Meta map[string]any `json:"meta,omitempty"`

	// Person is the ID of the person who did it, as far as that is known, and By their name for whoever reads
	// this. An event "connect" is for this person alone, and for them "" is the first one.
	Person string `json:"-"`
	By     string `json:"by,omitempty"`
	// Private says who reads the words of an agent in it, as in a2a.Message; "" is everybody.
	Private string `json:"-"`
	// Told is one that an agent has written itself, under a kind of its choice. It is no record of what was done (records.go).
	Told bool `json:"-"`
}

// Doer is who does something to an agent: another agent by its name, "runtime", or "operator" and then which person.
type Doer struct{ Actor, Person string }

// itDoes is Agenity itself, without anybody asking for it.
var itDoes = Doer{Actor: "runtime"}

// did records what they did.
func (r *Runtime) did(by Doer, kind, body string, meta map[string]any) {
	r.RecordEvent(Event{Kind: kind, Actor: by.Actor, Person: by.Person, Body: body, Meta: meta})
}

// eventBuffer is an in-memory ring of recent events.
type eventBuffer struct {
	mu    sync.Mutex
	items []Event
	max   int
	subs  []chan Event // SSE/WS subscribers receive new events live
}

func newEventBuffer(max int) *eventBuffer {
	return &eventBuffer{max: max}
}

// push appends an event to the ring + fans out to subscribers. Non-blocking
// on subscribers — slow consumers get the event dropped on their channel.
func (b *eventBuffer) push(e Event) {
	if e.ID == "" {
		e.ID = fmt.Sprintf("ev-%d", time.Now().UnixNano())
	}
	if e.At.IsZero() {
		e.At = time.Now().UTC()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.items = append(b.items, e)
	if len(b.items) > b.max {
		b.items = b.items[len(b.items)-b.max:]
	}
	// #715 — fan out UNDER the lock. unsub closes subscriber channels
	// while holding b.mu; if push snapshotted and sent outside the lock
	// (the prior shape), a concurrent unsub could close a channel
	// mid-send → panic "send on closed channel" (reproduced under -race;
	// 5th member of the close-during-send family — #686/#703/#688/#711).
	// The sends are non-blocking buffered-drop (select/default), so
	// holding the lock here costs nothing — no blocking I/O, and push is
	// never called re-entrantly while holding b.mu.
	for _, ch := range b.subs {
		select {
		case ch <- e:
		default:
			// drop — subscriber is slow
		}
	}
}

// snapshot returns a copy of the current ring.
func (b *eventBuffer) snapshot(limit int) []Event {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(b.items)
	if limit > 0 && limit < n {
		out := make([]Event, limit)
		copy(out, b.items[n-limit:])
		return out
	}
	out := make([]Event, n)
	copy(out, b.items)
	return out
}

// subscribe registers a channel to receive future events. Returns the
// channel + an unsubscribe function. Channel buffered at 64.
func (b *eventBuffer) subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 64)
	b.mu.Lock()
	b.subs = append(b.subs, ch)
	b.mu.Unlock()
	return ch, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		for i, s := range b.subs {
			if s == ch {
				b.subs = append(b.subs[:i], b.subs[i+1:]...)
				close(ch)
				return
			}
		}
	}
}
