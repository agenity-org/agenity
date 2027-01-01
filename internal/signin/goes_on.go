package signin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/agenity-org/agenity/internal/auth"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/vault"
)

// A session goes on only as long as the service says so. It is asked again a quarter of an hour after it has said it the last time,
// or a little before that runs out: when somebody asks for something, and for as long as they have something open. Nobody who is
// away is asked for.

// when is the time from which the service has to be asked about a session.
func (k *Keeper) when(s people.Serviced) time.Time {
	at := s.Asked.Add(min(auth.RenewAtLatest, k.o.People.Limits.Long("", limits.SignInAsked)))
	if early := s.Asked.Add(s.Until.Sub(s.Asked) * 4 / 5); early.Before(at) {
		return early
	}
	return at
}

// GoesOn asks the service about the session that somebody shows, when it is time. An error says that nobody can tell now whether it
// goes on, and it has to. When it is over there is no session any more.
func (k *Keeper) GoesOn(token string) error {
	s, is := k.o.People.Serviced(token)
	if !is || s.Key == "" || k.now().Before(k.when(s)) || !k.o.People.IsHere(s.Person) { // who is blocked asks nobody
		return nil
	}
	return k.renews(s.ID)
}

// renews asks the service once for all who wait for the answer.
func (k *Keeper) renews(session string) error {
	_, err, _ := k.flights.Do(session, func() (any, error) { return nil, k.asks(session) })
	return err
}

func (k *Keeper) asks(session string) error {
	s, is := k.o.People.ServicedBy(session)
	if !is || s.Key == "" || k.now().Before(k.when(s)) {
		return nil
	}
	late := func() error { // what it has said last counts until it has said
		if k.now().Before(s.Until) {
			return nil
		}
		return ErrAway
	}
	k.mu.Lock()
	client, not, by := k.client, k.later[session], Service{}
	if k.service == nil || k.service.Issuer != s.Issuer {
		client = nil
	} else {
		by = *k.service
	}
	k.mu.Unlock()
	if client == nil || k.now().Before(not) {
		return late()
	}
	shown := ""
	refresh := func(at string) (_ string, err error) {
		shown, err = k.o.Vault.GetValue(s.Key, connectors.At(at))
		return shown, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second) // several wait for this one answer
	defer cancel()
	says, err := client.Renew(ctx, refresh, s.Issuer, s.Subject)
	if says != nil && says.Refresh != "" && says.Refresh != shown {
		if err := k.o.Vault.Replace(s.Key, says.Refresh); err != nil && !errors.Is(err, vault.ErrGone) {
			fmt.Fprintf(os.Stderr, "[sign-in] with what the service is asked the next time cannot be kept: %v\n", err)
		}
	}
	k.mu.Lock()
	if delete(k.later, session); errors.Is(err, auth.ErrIssuerAway) {
		k.later[session] = k.now().Add(away)
	}
	k.mu.Unlock()
	switch {
	case errors.Is(err, auth.ErrIssuerAway):
		fmt.Fprintf(os.Stderr, "[sign-in] the service does not answer: %v\n", err)
		return late()
	case err != nil:
		return k.over(s, err)
	}
	if says.Who != nil {
		if err := k.o.People.Says(s.Person, by.person(says.Who)); errors.Is(err, people.ErrNobody) || errors.Is(err, people.ErrOut) {
			return k.over(s, err)
		} else if err != nil {
			fmt.Fprintf(os.Stderr, "[sign-in] what the service says of somebody cannot be written down: %v\n", err)
		}
		if err := k.o.Heard(s.Person, says.Who); err != nil {
			return err
		}
	}
	k.o.People.GoesOn(session, says.Until)
	return nil
}

// over ends a session to which the service has said no, and all that is open with it. A phone of that person counts because of what the
// service has said last. So it is asked about their other sessions too, and when it says yes to none the phones wait for the next sign-in.
func (k *Keeper) over(s people.Serviced, why error) error {
	said := time.Now()
	defer func() { k.othersOf(s.Person, said) }()
	fmt.Fprintf(os.Stderr, "[sign-in] a sign-in does not go on: %v\n", why)
	if err := k.o.People.SignOut(s.ID); err != nil {
		fmt.Fprintf(os.Stderr, "[sign-in] that it is over cannot be written down: %v\n", err)
	}
	k.notes(s.Person, "was signed out, because the sign-in service does not let them go on")
	return nil
}

// othersOf asks the service, beside whoever waits for an answer, about all sessions that somebody to whom it has just said no still has.
func (k *Keeper) othersOf(person string, said time.Time) {
	waits := func() {
		if err := k.o.People.PhonesWait(person, said); err != nil {
			fmt.Fprintf(os.Stderr, "[sign-in] that the phones of somebody wait cannot be written down: %v\n", err)
		}
	}
	others := k.o.People.Due(person)
	k.mu.Lock()
	beside := len(others) > 0 && k.beginsLocked()
	k.mu.Unlock()
	if !beside {
		waits()
		return
	}
	go func() {
		defer k.beside.Done()
		for _, one := range others {
			_ = k.renews(one)
		}
		waits()
	}()
}

// watched is a session with which somebody has something open.
type watched struct {
	open  int
	timer *time.Timer
}

// Watches asks the service about a session in time for as long as somebody has something open with it, until done is called.
func (k *Keeper) Watches(session string) (done func()) {
	s, is := k.o.People.ServicedBy(session)
	if session == "" || !is || s.Key == "" {
		return func() {}
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	w := k.open[session]
	if w == nil {
		w = &watched{timer: time.AfterFunc(k.untilAsked(s), func() { k.looks(session) })}
		k.open[session] = w
	}
	w.open++
	return func() {
		k.mu.Lock()
		defer k.mu.Unlock()
		if w.open--; w.open == 0 {
			w.timer.Stop()
			delete(k.open, session)
		}
	}
}

func (k *Keeper) looks(session string) {
	k.mu.Lock()
	begins := k.beginsLocked()
	k.mu.Unlock()
	if !begins {
		return
	}
	defer k.beside.Done()
	if s, is := k.o.People.ServicedBy(session); !is || !k.o.People.IsHere(s.Person) {
		return
	}
	_ = k.renews(session)
	s, is := k.o.People.ServicedBy(session)
	k.mu.Lock()
	defer k.mu.Unlock()
	if w := k.open[session]; w != nil && is && !k.closed {
		w.timer.Reset(k.untilAsked(s))
	}
}

// untilAsked is how long it is until the service is asked about a session. mu is held.
func (k *Keeper) untilAsked(s people.Serviced) time.Duration {
	at := k.when(s)
	if not := k.later[s.ID]; not.After(at) {
		at = not
	}
	return max(time.Second, at.Sub(k.now()))
}
