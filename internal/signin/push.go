package signin

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"time"
)

// Ways is how the users of a service come here, as the file of its connector says it (internal/connectors, People). Where it says
// nothing, each of them appears when they first sign in.
type Ways struct {
	Push bool   `json:"push,omitempty"` // it can send them by itself
	ID   string `json:"id,omitempty"`   // where a sign-in says the ID under which it sends them. "" for the subject
	Page string `json:"page,omitempty"` // on which one adds them by hand
	Hint string `json:"hint,omitempty"` // what one has to know to let it send them
}

// Push is a service that sends its users by itself. It shows a key with each call.
type Push struct {
	Sum    string    `json:"sum"` // of the key, which nobody can read here again
	Since  time.Time `json:"since"`
	Heard  time.Time `json:"heard,omitzero"`   // when it has called last
	Brings bool      `json:"brings,omitempty"` // it has sent somebody: of those who are new here only whom it sends comes in from then on
}

var (
	// ErrKey is for a call without the key that the service was given last. Which of it was wrong nobody learns.
	ErrKey = errors.New("This call does not show the key that Agenity has given to the sign-in service.")
	// ErrNoPush is for a service whose file does not say that it can send its users.
	ErrNoPush = errors.New("This sign-in service does not send its users by itself.")
)

const notesHeard = time.Minute // so often at most it is written down that the service has called

func sumOf(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// Door says who of those who are new here comes in.
func (s Service) Door() (anybody bool) { return s.Anybody && (s.Push == nil || !s.Push.Brings) }

// Pushes lets the service send its users, and makes the key for it. It can be read this once, and the one of before is over.
func (k *Keeper) Pushes(stands string) (key string, err error) {
	k.change.Lock()
	defer k.change.Unlock()
	key = "scim-" + rand.Text() + rand.Text()
	return key, k.changesAs(stands, func(s *Service) error {
		if !s.Ways.Push {
			return ErrNoPush
		}
		is := Push{}
		if s.Push != nil {
			is = *s.Push
		}
		is.Sum, is.Since = sumOf(key), k.now().UTC()
		s.Push = &is
		return nil
	})
}

// PushesNoMore takes the key away. Whom the service has sent stays, and each of them comes in as before. It opens the door to nobody: when
// only those came in whom the service sends, only those come in afterwards who are known here, until somebody here opens it.
func (k *Keeper) PushesNoMore(stands string) error {
	k.change.Lock()
	defer k.change.Unlock()
	if err := k.changesAs(stands, func(s *Service) error { s.Anybody, s.Push = s.Door(), nil; return nil }); err != nil {
		return err
	}
	return k.quiet()
}

// quiet is for a service that says nothing by itself any more.
func (k *Keeper) quiet() error {
	err := k.o.People.NoneSent()
	if k.o.Quiet != nil {
		err = errors.Join(err, k.o.Quiet())
	}
	return err
}

func (k *Keeper) knows(key string) (Service, bool) {
	now, _ := k.Now()
	return now, now.Push != nil && subtle.ConstantTimeCompare([]byte(sumOf(key)), []byte(now.Push.Sum)) == 1
}

// Knows says whether this is the key of the service.
func (k *Keeper) Knows(key string) bool {
	_, is := k.knows(key)
	return is
}

// Sends does what a call of the service asks for, when it shows its key. One call is done after the other, and none beside a change of the
// service: nothing that it says counts after its key is taken away. Who calls has asked Knows before, so that nobody without the key holds
// anybody up. brings has to be called before somebody new is taken over.
func (k *Keeper) Sends(key string, do func(from Service, brings func() error)) error {
	k.change.Lock()
	defer k.change.Unlock()
	from, is := k.knows(key)
	if !is {
		return ErrKey
	}
	now := k.now().UTC()
	if now.Sub(from.Push.Heard) > notesHeard {
		if err := k.hears(func(p *Push) { p.Heard = now }); err != nil {
			return err
		}
	}
	do(from, func() error {
		if now, _ := k.Now(); now.Push.Brings {
			return nil
		}
		return k.hears(func(p *Push) { p.Brings = true })
	})
	return nil
}

func (k *Keeper) hears(what func(*Push)) error {
	return k.changes(func(s *Service) error {
		is := *s.Push
		what(&is)
		s.Push = &is
		return nil
	})
}
