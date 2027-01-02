package sources

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"maps"
	"time"
)

// signIn is one that a person has begun.
type signIn struct {
	person, kind string
	ask          Ask
	again        string // the connection that gets a new key
	ends         time.Time

	state, verifier, back string // in the browser

	code *Code  // with a code
	how  string // "" while it waits, else how it ended
}

// SignInLasts is how long a person can take for it in their browser.
const SignInLasts = 10 * time.Minute

// How a sign-in ended, beside the states of a source.
const (
	Connected = "connected"
	Late      = "late"  // it took too long, or this browser did not begin it
	Other     = "other" // another account than before
)

// Want is what a person wants to connect.
type Want struct {
	Kind  string
	Sites bool
	Again string // a connection that they have, whose sign-in does not count any more
}

func (k *Keeper) begins(ctx context.Context, person string, w Want) (*signIn, error) {
	kind := k.o.Kinds[w.Kind]
	if kind == nil {
		return nil, errOff
	}
	if k.o.Rests() {
		return nil, &Trouble{State: Resting}
	}
	s := &signIn{person: person, kind: w.Kind, again: w.Again, ends: k.o.Now().Add(SignInLasts)}
	r, _, err := k.Registration(ctx, w.Kind)
	if err != nil {
		return nil, err
	}
	if kind.Abilities().Registers && r.Client == "" {
		return nil, ErrNotRegistered
	}
	s.ask = Ask{Registration: r, Sites: w.Sites}
	if w.Again != "" {
		c, err := k.theirs(ctx, person, w.Again)
		if err != nil {
			return nil, err
		}
		if c.Kind != w.Kind {
			return nil, ErrNotTheirs
		}
		s.ask.Sites = c.Ask.Sites
	}
	if _, on := k.here(w.Kind, s.ask.Sites); !on {
		return nil, errOff
	}
	return s, nil
}

func (k *Keeper) keeps(key string, s *signIn) {
	k.mu.Lock()
	defer k.mu.Unlock()
	maps.DeleteFunc(k.signs, func(_ string, old *signIn) bool { return k.o.Now().After(old.ends.Add(time.Minute)) })
	k.signs[key] = s
}

// Browser begins a sign-in in the browser. address is where it goes, and key is what only this browser gets, in a cookie.
func (k *Keeper) Browser(ctx context.Context, person string, w Want, back string) (address, key string, err error) {
	s, err := k.begins(ctx, person, w)
	if err != nil {
		return "", "", err
	}
	s.state, s.verifier, s.back = rand.Text(), rand.Text()+rand.Text(), back
	key = rand.Text()
	k.keeps(key, s)
	return k.o.Kinds[w.Kind].Browser(s.ask, back, s.state, s.verifier), key, nil
}

// Came is what the browser brings back from a source: a code, or an error in the words of the source.
type Came struct{ State, Code, Error, Description string }

// Back is the browser that comes back. It is good once. how is one word for the page, and the error is for the log.
func (k *Keeper) Back(ctx context.Context, key string, came Came) (how string, err error) {
	k.mu.Lock()
	s := k.signs[key]
	its := key != "" && s != nil && s.state != "" && subtle.ConstantTimeCompare([]byte(s.state), []byte(came.State)) == 1
	if its {
		delete(k.signs, key)
	}
	k.mu.Unlock()
	switch {
	case !its || k.o.Now().After(s.ends):
		return Late, nil
	case came.Error != "":
		said := k.o.Kinds[s.kind].Said(came.Error, came.Description)
		return StateOf(said), said
	case came.Code == "":
		return Silent, nil
	}
	g, err := k.o.Kinds[s.kind].Redeem(ctx, s.ask, s.back, came.Code, s.verifier)
	if err != nil {
		return StateOf(err), err
	}
	return k.ended(ctx, s, g)
}

// ended keeps what a sign-in gave. The source gives it once, so it is kept also when the browser goes away now.
func (k *Keeper) ended(ctx context.Context, s *signIn, g *Grant) (how string, err error) {
	switch err = k.connects(context.WithoutCancel(ctx), s, g); {
	case errors.Is(err, ErrOther):
		return Other, nil
	case StateOf(err) == Resting, StateOf(err) == Off:
		return StateOf(err), nil
	case err != nil:
		return Silent, err
	}
	return Connected, nil
}

// Entering is a sign-in with a code, as the page shows it.
type Entering struct {
	ID   string    `json:"id"`
	Code string    `json:"code"`
	At   string    `json:"at"`
	Ends time.Time `json:"ends"`
	How  string    `json:"how,omitempty"` // "" while it waits
}

// WithCode begins a sign-in with a code, and asks the source until the person has entered it or the code is too old.
func (k *Keeper) WithCode(ctx context.Context, person string, w Want) (*Entering, error) {
	s, err := k.begins(ctx, person, w)
	if err != nil {
		return nil, err
	}
	if s.code, err = k.o.Kinds[w.Kind].Code(ctx, s.ask); err != nil {
		return nil, err
	}
	s.ends = s.code.Ends
	key := rand.Text()
	k.keeps(key, s)
	go k.waits(context.WithoutCancel(ctx), s) // the page asks how it stands, and this request is over then
	return &Entering{ID: key, Code: s.code.User, At: s.code.At, Ends: s.code.Ends}, nil
}

func (k *Keeper) waits(ctx context.Context, s *signIn) {
	how, every := "", s.code.Every
	for how == "" {
		time.Sleep(every)
		g, err := k.o.Kinds[s.kind].Poll(ctx, s.ask, s.code)
		switch t := (*Trouble)(nil); {
		case err == nil:
			if how, err = k.ended(ctx, s, g); err != nil {
				k.log("that is new", err)
			}
		case errors.Is(err, ErrNotYet):
		case errors.Is(err, ErrLate):
			how = Late
		case errors.As(err, &t) && (t.State == Silent || t.State == Busy): // the line, not the person
			every = min(2*every, time.Minute)
			if !k.o.Now().Before(s.ends) {
				how = Late
			}
		default:
			how = StateOf(err)
			k.log("that is new", err)
		}
	}
	k.mu.Lock()
	s.how = how
	k.mu.Unlock()
}

// Entered says how a sign-in with a code stands, to the person who began it.
func (k *Keeper) Entered(person, id string) (*Entering, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	s := k.signs[id]
	if s == nil || s.code == nil || s.person != person {
		return nil, ErrNotTheirs
	}
	return &Entering{ID: id, Code: s.code.User, At: s.code.At, Ends: s.code.Ends, How: s.how}, nil
}
