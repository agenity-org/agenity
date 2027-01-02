package places

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/wayout"
)

// Remote is a place that speaks the open form of places over HTTP (docs/PLUGINS.md), by itself or through the adapter of
// its connector (internal/connectors).
type Remote struct {
	// Name is what a person calls it.
	Name string
	// Address is where its interface is.
	Address string
	// Key is the account there, sent as a bearer token. nil where the client brings it, or none is needed.
	Key func() string
	// USD is what an hour of one size costs: one processor or 2 GB of memory, whichever is more.
	USD float64
	// Internet says whether programs there reach other computers.
	Internet bool
	// Levels are what it offers. None: Standard.
	Levels []Level
	Client *http.Client

	// Pause is the time between two questions about a program. Nobody there says when something changes, so it grows
	// from here to eight times as much.
	Pause time.Duration
}

// RemoteOrder is an Order as Remote sends it.
type RemoteOrder struct {
	Order
	Seconds int `json:"ends_after_secs,omitempty"` // for EndsAfter
}

// RemoteList is the answer to a question for all programs.
type RemoteList struct {
	Programs []Status `json:"programs"`
}

// size is how the cost of a program is counted.
func size(o Order) int { return max(o.CPUs, (o.MemoryMiB+2047)/2048) }

func (g *Remote) Cost(o Order) float64 { return float64(size(o)) * g.USD }

// Offers finds what is known without a computer: the level and the way out. Then it asks whether programs are taken
// there at all, and with this account.
func (g *Remote) Offers(ctx context.Context, o Order) error {
	if err := g.fits(o); err != nil {
		return err
	}
	_, err := g.List(ctx)
	return err
}

func (g *Remote) fits(o Order) error {
	if o.Job {
		return &Refusal{Code: NotPossible, Field: "job", Message: "Agenity runs no checks at " + g.Name + ": they have the files of your project."}
	}
	if o.SignIn != "" {
		return &Refusal{Code: NotPossible, Field: "sign_in", Message: g.Name + " has no sign-in of yours."}
	}
	covered := len(g.Levels) == 0 && Standard.Covers(o.Level)
	for _, l := range g.Levels {
		covered = covered || l.Covers(o.Level)
	}
	if !covered {
		return &Refusal{Code: NoLevel, Field: "level", Message: "This project is not public, and no computer at " + g.Name + " keeps it from its owner. The agent can run here or on your own Kubernetes."}
	}
	if o.Internet && !g.Internet {
		return &Refusal{Code: NoInternet, Field: "internet", Message: "Programs at " + g.Name + " cannot reach the internet, and this one needs it."}
	}
	return nil
}

func (g *Remote) Start(ctx context.Context, o Order) (s Status, err error) {
	if err := o.check(); err != nil {
		return s, err
	}
	if err := g.fits(o); err != nil {
		return s, err
	}
	body := RemoteOrder{Order: o, Seconds: int(o.EndsAfter / time.Second)}
	body.EndsAfter = 0
	if err = g.ask(ctx, http.MethodPost, "", body, &s); err == nil && s.ID == "" {
		err = &Refusal{Code: NotReached, Message: g.Name + " says that it runs the program, and does not name it."}
	}
	return s, err
}

func (g *Remote) State(ctx context.Context, id string, known Status) (Status, error) {
	pause := cmp.Or(g.Pause, 2*time.Second)
	for wait := pause; ; wait = min(wait*3/2, 8*pause) {
		var now Status
		err := g.ask(ctx, http.MethodGet, "/"+url.PathEscape(id), nil, &now)
		if err != nil && (CodeOf(err) == NotThere || CodeOf(err) == NoAccount || ctx.Err() != nil) {
			return Status{}, err
		}
		if err == nil && !now.same(known) {
			return now, nil
		} // else it does not answer now, which says nothing about the program
		select {
		case <-ctx.Done():
			return Status{}, ctx.Err()
		case <-time.After(wait):
		}
	}
}

func (g *Remote) Stop(ctx context.Context, id string) error {
	err := g.ask(ctx, http.MethodDelete, "/"+url.PathEscape(id), nil, nil)
	if CodeOf(err) == NotThere {
		return nil
	}
	return err
}

func (g *Remote) List(ctx context.Context) ([]Status, error) {
	var all RemoteList
	if err := g.ask(ctx, http.MethodGet, "", nil, &all); err != nil {
		return nil, err
	}
	return all.Programs, nil
}

func (g *Remote) Log(ctx context.Context, id string) (string, error) {
	var b bytes.Buffer
	if err := g.ask(ctx, http.MethodGet, "/"+url.PathEscape(id)+"/log", nil, &b); err != nil {
		return "", err
	}
	return lastOf(&b, 8000)
}

// ask sends one question. into is where the answer goes: a value, or a buffer for a text.
func (g *Remote) ask(ctx context.Context, method, path string, body, into any) error {
	var send io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		send = bytes.NewReader(b)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(g.Address, "/")+"/programs"+path, send)
	if err != nil {
		return err
	}
	if g.Key != nil {
		if key := g.Key(); key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := g.Client
	if client == nil {
		client = noRedirects
	}
	return answer(client, req, g.Name, into, func(r *Refusal) {
		if r.Message == "" {
			r.Message = fmt.Sprintf("%s says no (%s).", g.Name, r.Code)
		}
	})
}

// noRedirects: a request holds a key, and it goes to the address of the settings only.
var noRedirects = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// answer sends a request to a place and reads what comes back, a value or a refusal.
func answer(client *http.Client, req *http.Request, who string, into any, known func(*Refusal)) error {
	res, err := client.Do(req)
	if err != nil {
		if ctx := req.Context().Err(); ctx == context.Canceled {
			return ctx
		}
		var why interface { // the way to the place can know better why, as that of an adapter does
			error
			ForPerson() string
		}
		var silent *wayout.Silent
		if errors.As(err, &silent) {
			return &Refusal{Code: NotReached, Message: silent.ForPerson(), Later: true}
		}
		if errors.As(err, &why) {
			return &Refusal{Code: NotPossible, Message: why.ForPerson()}
		}
		return &Refusal{Code: NotReached, Message: who + " does not answer.", Later: true}
	}
	defer res.Body.Close()
	if res.StatusCode/100 == 2 {
		if b, ok := into.(*bytes.Buffer); ok {
			_, err = io.Copy(b, io.LimitReader(res.Body, 4<<20))
			return err
		}
		if into == nil {
			return nil
		}
		if err := json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(into); err != nil {
			return &Refusal{Code: NotReached, Message: fmt.Sprintf("%s answers something that Agenity does not understand.", who), Later: true}
		}
		return nil
	}
	no := &Refusal{}
	if json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(no) != nil || no.Code == "" {
		no = &Refusal{Code: NotReached, Message: fmt.Sprintf("%s answers with an error (%d).", who, res.StatusCode), Status: res.StatusCode}
	}
	no.Later = res.StatusCode >= 500 && no.Code != Off || res.StatusCode == http.StatusTooManyRequests
	if known != nil {
		known(no)
	}
	return no
}
