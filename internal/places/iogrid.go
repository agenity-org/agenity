package places

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// IoGrid is computers of other people, through ioGrid's interface for programs
// (docs/contracts/programs-v1.md in its repository).
type IoGrid struct {
	// Address is where its interface is.
	Address string
	// Key is the key of the person's workspace, "" when there is none.
	Key func() string
	// USD is what an hour of one size costs: one processor or 2 GB of memory, whichever is more.
	USD float64
	// Internet says whether programs there reach other computers.
	Internet bool
	// Levels are what it offers.
	Levels []Level
	Client *http.Client

	// Pause is the time between two questions about a program. Nobody there says when
	// something changes, so it grows from here to eight times as much.
	Pause time.Duration
}

// what an order is called there. A field that is not known there is an error, so level is
// left out where it says nothing.
type gridOrder struct {
	Name         string            `json:"name,omitempty"`
	Image        string            `json:"image"`
	Processor    string            `json:"processor,omitempty"`
	CPUs         int               `json:"cpus,omitempty"`
	MemoryMiB    int               `json:"memory_mib,omitempty"`
	CardMemory   int               `json:"card_memory_mib,omitempty"`
	EndsAfter    int               `json:"ends_after_secs,omitempty"`
	Stays        bool              `json:"stays,omitempty"`
	Port         int               `json:"port,omitempty"`
	Ready        string            `json:"ready,omitempty"`
	Internet     bool              `json:"internet,omitempty"`
	Checked      bool              `json:"checked,omitempty"`
	Level        string            `json:"level,omitempty"`
	Arguments    []string          `json:"arguments,omitempty"`
	Settings     map[string]string `json:"settings,omitempty"`
	SettingNames []string          `json:"setting_names,omitempty"` // only in an answer
}

type gridProgram struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	State  State  `json:"state"`
	Reason string `json:"reason"`
	URL    string `json:"url"`
	Copies []struct {
		State    State  `json:"state"`
		Reason   string `json:"reason"`
		ExitCode *int   `json:"exit_code"`
		Runs     int    `json:"runs"`
	} `json:"copies"`
}

func (g *IoGrid) status(p gridProgram) Status {
	s := Status{ID: p.ID, Name: p.Name, State: p.State, Reason: p.Reason, Address: p.URL}
	if s.Address != "" {
		s.Header = http.Header{"X-Iogrid-Api-Key": {g.Key()}}
	}
	if len(p.Copies) > 0 {
		one := p.Copies[0]
		s.ExitCode, s.Runs, s.Reason = one.ExitCode, one.Runs, cmp.Or(s.Reason, one.Reason)
	}
	return s
}

// size is how ioGrid counts what a program costs.
func size(o Order) int { return max(o.CPUs, (o.MemoryMiB+2047)/2048) }

func (g *IoGrid) Cost(o Order) float64 { return float64(size(o)) * g.USD }

// Offers finds what is known without a computer: the level and the way out. Then it asks
// whether programs are taken there at all, and with this key.
func (g *IoGrid) Offers(ctx context.Context, o Order) error {
	if err := g.fits(o); err != nil {
		return err
	}
	_, err := g.List(ctx)
	return err
}

func (g *IoGrid) fits(o Order) error {
	if g.Key() == "" {
		return &Refusal{Code: NoAccount, Message: "Connect your ioGrid workspace first: paste its key."}
	}
	if o.Job {
		return &Refusal{Code: NotPossible, Field: "job", Message: "Agenity runs no checks on ioGrid: they have the files of your project."}
	}
	covered := false
	for _, l := range g.Levels {
		covered = covered || l.Covers(o.Level)
	}
	if !covered {
		return &Refusal{Code: NoLevel, Field: "level", Message: noLevel}
	}
	if o.Internet && !g.Internet {
		return &Refusal{Code: NoInternet, Field: "internet", Message: noInternet}
	}
	return nil
}

const noInternet = "Programs on ioGrid cannot reach the internet yet, and this one needs it."

const noLevel = "This project is not public, and no computer on ioGrid keeps it from its owner yet. The agent can run here or on your own Kubernetes."

var badInName = regexp.MustCompile(`[^A-Za-z0-9 ._-]+`)

func (g *IoGrid) Start(ctx context.Context, o Order) (Status, error) {
	if err := o.check(); err != nil {
		return Status{}, err
	}
	if err := g.fits(o); err != nil {
		return Status{}, err
	}
	name := strings.Trim(badInName.ReplaceAllString(o.Name, "-"), " ._-")
	body := gridOrder{
		Name: name[:min(len(name), 63)], Image: o.Image, Processor: o.Processor, CPUs: o.CPUs, MemoryMiB: o.MemoryMiB, CardMemory: o.CardMemoryMiB,
		EndsAfter: int(o.EndsAfter / time.Second), Stays: o.Stays, Port: o.Port, Ready: o.Ready, Internet: o.Internet,
		Checked: len(o.Settings) > 0, Arguments: o.Arguments, Settings: o.Settings,
	}
	if o.Level.or() != Standard {
		body.Level = string(o.Level)
	}
	var p gridProgram
	if err := g.ask(ctx, http.MethodPost, "", http.Header{"Idempotency-Key": {o.ID}}, body, &p); err != nil {
		return Status{}, err
	}
	return g.status(p), nil
}

func (g *IoGrid) State(ctx context.Context, id string, known Status) (Status, error) {
	pause := cmp.Or(g.Pause, 2*time.Second)
	for wait := pause; ; wait = min(wait*3/2, 8*pause) {
		var p gridProgram
		err := g.ask(ctx, http.MethodGet, "/"+url.PathEscape(id), nil, nil, &p)
		if err != nil && (CodeOf(err) == NotThere || CodeOf(err) == NoAccount || ctx.Err() != nil) {
			return Status{}, err
		}
		if now := g.status(p); err == nil && !now.same(known) {
			return now, nil
		} // else it does not answer now, which says nothing about the program
		select {
		case <-ctx.Done():
			return Status{}, ctx.Err()
		case <-time.After(wait):
		}
	}
}

func (g *IoGrid) Stop(ctx context.Context, id string) error {
	err := g.ask(ctx, http.MethodDelete, "/"+url.PathEscape(id), nil, nil, nil)
	if CodeOf(err) == NotThere {
		return nil
	}
	return err
}

func (g *IoGrid) List(ctx context.Context) ([]Status, error) {
	var all struct {
		Programs []gridProgram `json:"programs"`
	}
	if err := g.ask(ctx, http.MethodGet, "", nil, nil, &all); err != nil {
		return nil, err
	}
	out := make([]Status, 0, len(all.Programs))
	for _, p := range all.Programs {
		out = append(out, g.status(p))
	}
	return out, nil
}

func (g *IoGrid) Log(ctx context.Context, id string) (string, error) {
	var b bytes.Buffer
	err := g.ask(ctx, http.MethodGet, "/"+url.PathEscape(id)+"/logs?copy=1&from=0", nil, nil, &b)
	if err != nil {
		return "", err
	}
	return lastOf(&b, 8000)
}

// ask sends one question. into is where the answer goes: a value, or a buffer for a text.
func (g *IoGrid) ask(ctx context.Context, method, path string, header http.Header, body, into any) error {
	key := g.Key()
	if key == "" {
		return &Refusal{Code: NoAccount, Message: "Connect your ioGrid workspace first: paste its key."}
	}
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
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(g.Address, "/")+"/v1/programs"+path, send)
	if err != nil {
		return err
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("X-Iogrid-Api-Key", key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := g.Client
	if client == nil {
		client = noRedirects
	}
	return answer(client, req, "ioGrid", into, func(r *Refusal) {
		switch {
		case r.Code == Off:
			r.Message = "ioGrid does not rent out computers yet."
		case r.Code == NoAccount:
			r.Message = "ioGrid does not know this key (any more). Paste a new one."
		case r.Code == BadOrder && r.Field == "internet":
			r.Code, r.Message = NoInternet, noInternet
		case r.Code == BadOrder && r.Field == "level":
			r.Code, r.Message = NoLevel, noLevel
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
		no = &Refusal{Code: NotReached, Message: fmt.Sprintf("%s answers with an error (%d).", who, res.StatusCode)}
	}
	no.Later = res.StatusCode >= 500 && no.Code != Off || res.StatusCode == http.StatusTooManyRequests
	if known != nil {
		known(no)
	}
	return no
}
