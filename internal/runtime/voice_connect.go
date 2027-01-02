package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/deviceflow"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/speech"
)

// VoiceConnect is how the account that pays for a voice is connected with one click. Without URL
// nobody has asked the person yet, or it did not work, and Reason says why.
type VoiceConnect struct {
	URL    string `json:"url,omitempty"`  // the page of the service on which they say yes
	Code   string `json:"code,omitempty"` // that page shows it too
	Reason string `json:"reason,omitempty"`
}

type voiceConnecting struct {
	VoiceConnect
	quit context.CancelFunc
	by   string // the person who has begun it
}

func connectKey(at register.VoicePlace) string { return at.Connect + "\n" + at.Account }

// Connecting is how it goes with an account that a person connects with a click, nil when they do not.
func (r *Runtime) Connecting(address, kind, by string) *VoiceConnect {
	r.voice.mu.Lock()
	defer r.voice.mu.Unlock()
	if c := r.voice.connects[connectKey(register.VoicePlace{Connect: address, Account: kind})]; c != nil && c.by == by {
		return &c.VoiceConnect
	}
	return nil
}

// EndConnecting ends the questions for all kinds of accounts that begin like this: what comes now is for nobody.
func (r *Runtime) EndConnecting(kinds string) {
	r.voice.mu.Lock()
	defer r.voice.mu.Unlock()
	for which, c := range r.voice.connects {
		if _, kind, _ := strings.Cut(which, "\n"); strings.HasPrefix(kind, kinds) {
			c.quit()
			delete(r.voice.connects, which)
		}
	}
}

// connectable says how a person gives the voice at a place the account that it needs. Where the
// service does not connect accounts, the voice cannot be chosen: a key that somebody would type
// has no source.
func (r *Runtime) connectable(v register.Voice, at register.VoicePlace, o *VoicePlaceOption) {
	r.voice.mu.Lock()
	c := r.voice.connects[connectKey(at)]
	r.voice.mu.Unlock()
	if c != nil {
		o.Connecting = &c.VoiceConnect
		return
	}
	a := r.askedOnce(at.Connect+"\n", func(ctx context.Context) (a voiceAnswer) {
		if err := deviceflow.Offered(ctx, connectors.Here.Through(nil), at.Connect); err != nil {
			a.why = connectWords(serviceName(v, at), err)
		}
		return a
	})
	if a.why == "" {
		o.Connecting = &VoiceConnect{}
		return
	}
	if o.Missing == "" {
		o.Missing = a.why
	}
	o.NeedsKey, o.KeyFor = "", ""
}

// Keep stores a key that a person has connected. hosts are those to which their connector went when they began: for those
// they give it.
type Keep func(kind, label, key string, hosts []string) error

// ConnectVoice asks the service of a voice for a page on which the person says yes, and then waits
// for that in the background. keep stores what comes. Whoever begins anew ends the question before.
func (r *Runtime) ConnectVoice(ctx context.Context, pick VoicePick, by string, keep Keep) (VoiceConnect, error) {
	v, at, ok := pick.found(speech.Speaks)
	if !ok {
		v, at, ok = pick.found(speech.Listens)
	}
	if !ok || at.Connect == "" {
		return VoiceConnect{}, errors.New("there is no account to connect for this voice")
	}
	return r.ConnectAccount(ctx, serviceName(v, at), at.Connect, at.Scope, at.Account, by, keep)
}

// ConnectAccount does the same for any account whose sign-in begins at an address (RFC 8628). name is who has it.
func (r *Runtime) ConnectAccount(ctx context.Context, name, address, scope, kind, by string, keep Keep) (VoiceConnect, error) {
	hosts := connectors.Here.GoesTo(kind)
	g, err := deviceflow.Ask(ctx, connectors.Here.Through(nil), address, scope)
	if err != nil {
		return VoiceConnect{}, errors.New(connectWords(name, err))
	}
	waits, quit := context.WithCancel(context.Background())
	which := address + "\n" + kind
	c := &voiceConnecting{VoiceConnect{URL: g.Page, Code: g.Code}, quit, by}
	r.voice.mu.Lock()
	defer r.voice.mu.Unlock()
	if closed(r.voice.over) {
		quit()
		return VoiceConnect{}, errors.New("Agenity ends")
	}
	if before := r.voice.connects[which]; before != nil {
		before.quit()
	}
	r.voice.connects[which] = c
	r.voice.running.Go(func() {
		defer quit()
		key, err := g.Wait(waits)
		r.voice.mu.Lock()
		defer r.voice.mu.Unlock()
		if r.voice.connects[which] != c {
			return // another question took its place, or Agenity ends
		}
		if err == nil {
			err = keep(kind, name, key, hosts)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "no account at %s was connected: %v\n", name, err)
			r.voice.connects[which] = &voiceConnecting{VoiceConnect{Reason: connectWords(name, err)}, quit, by}
			return
		}
		delete(r.voice.connects, which)
	})
	return c.VoiceConnect, nil
}

// connectWords says to a person why an account is not connected.
func connectWords(name string, err error) string {
	switch {
	case errors.Is(err, deviceflow.ErrNotOffered):
		return name + " does not connect accounts so far."
	case errors.Is(err, deviceflow.ErrSilent):
		return name + " does not answer."
	case errors.Is(err, deviceflow.ErrNo):
		return "The answer at " + name + " was no."
	case errors.Is(err, deviceflow.ErrLate):
		return "Nobody said yes at " + name + " in time."
	}
	return "It did not work: " + err.Error() + "."
}
