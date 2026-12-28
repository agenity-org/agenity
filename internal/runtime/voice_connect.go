package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"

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
}

func connectKey(at register.VoicePlace) string { return at.Connect + "\n" + at.Account }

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
		if err := deviceflow.Offered(ctx, at.Connect); err != nil {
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

// ConnectVoice asks the service of a voice for a page on which the person says yes, and then waits
// for that in the background. keep stores what comes. Whoever begins anew ends the question before.
func (r *Runtime) ConnectVoice(ctx context.Context, pick VoicePick, keep func(kind, label, key string) error) (VoiceConnect, error) {
	v, at, ok := pick.found(speech.Speaks)
	if !ok {
		v, at, ok = pick.found(speech.Listens)
	}
	if !ok || at.Connect == "" {
		return VoiceConnect{}, errors.New("there is no account to connect for this voice")
	}
	name := serviceName(v, at)
	g, err := deviceflow.Ask(ctx, at.Connect, at.Scope)
	if err != nil {
		return VoiceConnect{}, errors.New(connectWords(name, err))
	}
	waits, quit := context.WithCancel(context.Background())
	c := &voiceConnecting{VoiceConnect{URL: g.Page, Code: g.Code}, quit}
	r.voice.mu.Lock()
	defer r.voice.mu.Unlock()
	if closed(r.voice.over) {
		quit()
		return VoiceConnect{}, errors.New("Agenity ends")
	}
	if before := r.voice.connects[connectKey(at)]; before != nil {
		before.quit()
	}
	r.voice.connects[connectKey(at)] = c
	r.voice.running.Go(func() {
		defer quit()
		key, err := g.Wait(waits)
		r.voice.mu.Lock()
		defer r.voice.mu.Unlock()
		if r.voice.connects[connectKey(at)] != c {
			return // another question took its place, or Agenity ends
		}
		if err == nil {
			err = keep(at.Account, name, key)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "voice: no account at %s was connected: %v\n", name, err)
			r.voice.connects[connectKey(at)] = &voiceConnecting{VoiceConnect{Reason: connectWords(name, err)}, quit}
			return
		}
		delete(r.voice.connects, connectKey(at))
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
