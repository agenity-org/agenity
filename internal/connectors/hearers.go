package connectors

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
)

// A connected service hears what happens in a project (docs/adr/0086). Who has yet to hear of what is kept and tried again by
// internal/telling; here is the one call.

// Hearer is a service that hears what happens.
type Hearer struct {
	ID        string // of its connector, and of the service behind it where the connector has several
	Connector string
	Name      string
	Of        []string // the kinds of which it hears, empty for every one
	Off       bool     // it is switched off, and hears later what happens now
}

var errNoHearer = errors.New("this connector hears nothing, it is switched off, or it is not there any more")

// hearTime is what a service has to take one event. It has only to keep it.
const hearTime = 15 * time.Second

// Hearers are all of them, also those that are switched off.
func (s *Shelf) Hearers() (all []Hearer) {
	for _, it := range s.All() {
		all = append(all, it.HearersIn()...)
	}
	return all
}

// HearersOf are those of a kind of event, by their IDs. One that is switched off is among them: it hears of it when it is back.
func (s *Shelf) HearersOf(kind string) (ids []string) {
	for _, h := range s.Hearers() {
		if len(h.Of) == 0 || slices.Contains(h.Of, kind) {
			ids = append(ids, h.ID)
		}
	}
	return ids
}

// HearersIn are those of one connector.
func (it Item) HearersIn() (all []Hearer) {
	for _, g := range it.Gives {
		if g.Kind == Events {
			all = append(all, Hearer{it.idOf(g), it.ID, g.Name, g.Events.Of, !it.Is(g)})
		}
	}
	return all
}

// Hear tells a service of one event, with the account that it has now.
func (s *Shelf) Hear(ctx context.Context, hearer string, what Event) error {
	for _, it := range s.All() {
		for _, g := range it.Gives {
			if g.Kind != Events || !it.Is(g) || it.idOf(g) != hearer {
				continue
			}
			at, err := s.called(it, g)
			if errors.Is(err, errUnset) {
				return fmt.Errorf("nobody has said yet where %s is", g.Name)
			}
			if err != nil {
				return err
			}
			if at.account() == "" {
				return fmt.Errorf("%s has no account now that was given for where it goes, and without one it could not know who calls", g.Name)
			}
			ctx, end := context.WithTimeout(ctx, hearTime)
			defer end()
			return events{at}.Hear(ctx, what)
		}
	}
	return errNoHearer
}

// Refused says whether a service does not take this one event. It is there and takes the account, so to say the same again changes
// nothing.
func Refused(err error) bool {
	var no statusError
	if !errors.As(err, &no) {
		return false
	}
	switch no.status {
	case http.StatusBadRequest, http.StatusConflict, http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType, http.StatusUnprocessableEntity:
		return true
	}
	return false
}

// TellsFor is so long a service is told again of an event that it has not taken.
func (s *Shelf) TellsFor() time.Duration {
	s.mu.Lock()
	reads := s.limits
	s.mu.Unlock()
	return time.Duration(reads.Of("", limits.TellTime)) * time.Hour
}
