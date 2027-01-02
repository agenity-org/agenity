// Package colleague speaks with an agent that belongs to others, over A2A 1.0 (JSON-RPC over HTTP). Nothing of A2A gets further than this package: whoever calls it has words and errors.
package colleague

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/agenity-org/agenity/internal/wayout"
)

// Agent is one that was found by its card.
type Agent struct {
	Name   string // as the card says it
	at     string // where it takes calls
	key    string
	client *http.Client
}

const (
	cardPath   = "/.well-known/agent-card.json"
	version    = "1.0"
	mostAnswer = 4 << 20
	oneCall    = 30 * time.Second
	mostWait   = 10 * time.Second // between two looks at a task
)

// errNever is an address that no agent has: with it the metadata of a cloud machine could be read, and its keys with them.
var errNever = errors.New("this address belongs to the machine itself and not to an agent")

// metadata are the addresses of it that are not of the link, as some clouds have them.
var metadata = []net.IP{net.ParseIP("fd00:ec2::254"), net.ParseIP("fd20:ce::254"), net.ParseIP("100.100.100.200")}

// way asks no address of the link.
var way = wayout.New(wayout.Patience, func(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if ip := net.ParseIP(host); err != nil || ip == nil || ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.IsUnspecified() || slices.ContainsFunc(metadata, ip.Equal) {
		return errNever
	}
	return nil
})

// Client is one for the agent that the connector who names, see wayout.For. It follows nobody to another place, so a key goes
// nowhere else.
func Client(who string, names func(host string) bool) *http.Client {
	return &http.Client{Transport: way.For(who, names),
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Find reads the card of an agent. address is that of the card or of the agent, and key opens it, "" when it needs none.
func Find(ctx context.Context, client *http.Client, address, key string) (*Agent, error) {
	at, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	if !strings.HasSuffix(at.Path, ".json") {
		at.Path = strings.TrimSuffix(at.Path, "/") + cardPath
	}
	a := &Agent{key: key, client: client}
	var card struct {
		Name       string
		Interfaces []struct {
			URL     string
			Binding string `json:"protocolBinding"`
			Version string `json:"protocolVersion"`
		} `json:"supportedInterfaces"`
	}
	if err := a.asks(ctx, http.MethodGet, at.String(), nil, &card); err != nil {
		return nil, fmt.Errorf("the card of the agent cannot be read: %w", err)
	}
	if a.Name = card.Name; a.Name == "" {
		return nil, errors.New("there is no card of an agent at this address")
	}
	base := strings.TrimSuffix(at.Path, cardPath)
	for _, one := range card.Interfaces {
		if !strings.EqualFold(one.Binding, "JSONRPC") || one.Version != version {
			continue
		}
		to, err := url.Parse(one.URL)
		switch {
		case err != nil:
			return nil, fmt.Errorf("the card of %s has an address that cannot be read", a.Name)
		case strings.TrimSuffix(to.Path, "/") == base: // its server is known there under another name than here, as behind a forwarded port
			to.Scheme, to.Host = at.Scheme, at.Host
		case to.Scheme != at.Scheme || to.Host != at.Host:
			return nil, fmt.Errorf("the card of %s says that it takes calls at another server, %s. Enter the address of its card there", a.Name, to.Host)
		}
		a.at = to.String()
		return a, nil
	}
	return nil, fmt.Errorf("%s does not speak A2A %s over JSON-RPC", a.Name, version)
}

// Refused is the answer of an agent that does not take a call.
type Refused struct {
	Code   int
	Words  string
	Reason string
}

func (r Refused) Error() string {
	return "it answers: " + cmp.Or(r.Words, fmt.Sprint("error ", r.Code))
}

// NotBegun are the reasons with which an agent says that nothing has begun, and that the same message can come again. A2A
// has no word of its own for that. The connectors name them (docs/adr/0077).
var NotBegun = func() []string { return nil }

func (a *Agent) asks(ctx context.Context, method, address string, body []byte, into any) error {
	ctx, cancel := context.WithTimeout(ctx, oneCall)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, address, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("A2A-Version", version)
	if a.key != "" {
		req.Header.Set("Authorization", "Bearer "+a.key)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		if errors.Is(err, errNever) {
			return errNever
		}
		var why interface { // the way there can know better why, see internal/places
			error
			ForPerson() string
		}
		if errors.As(err, &why) {
			return why
		}
		return err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("it wants another key (%s)", resp.Status)
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("its server answers %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, mostAnswer+1))
	if err != nil {
		return err
	}
	if len(b) > mostAnswer {
		return errors.New("its answer is too long")
	}
	if err := json.Unmarshal(b, into); err != nil {
		return fmt.Errorf("its answer is not in the form of A2A: %w", err)
	}
	return nil
}

func (a *Agent) calls(ctx context.Context, method string, params, into any) error {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return err
	}
	var is struct {
		Result json.RawMessage
		Error  *struct {
			Code    int
			Message string
			Data    json.RawMessage
		}
	}
	if err := a.asks(ctx, http.MethodPost, a.at, body, &is); err != nil {
		return err
	}
	if is.Error != nil {
		no := Refused{Code: is.Error.Code, Words: is.Error.Message}
		for _, one := range NotBegun() {
			if bytes.Contains(is.Error.Data, []byte(one)) {
				no.Reason = one
			}
		}
		return no
	}
	if err := json.Unmarshal(is.Result, into); err != nil {
		return fmt.Errorf("its answer is not in the form of A2A: %w", err)
	}
	return nil
}

type part struct {
	Text      string          `json:"text,omitempty"`
	Data      json.RawMessage `json:"data,omitempty"`
	Raw       []byte          `json:"raw,omitempty"`
	URL       string          `json:"url,omitempty"`
	Filename  string          `json:"filename,omitempty"`
	MediaType string          `json:"mediaType,omitempty"`
	File      *inFile         `json:"file,omitempty"`
}

type message struct {
	ID    string `json:"messageId"`
	Role  string `json:"role"`
	Parts []part `json:"parts"`
}

func wordsOf(parts []part) string {
	var all []string
	for _, p := range parts {
		if words := cmp.Or(p.Text, string(p.Data)); words != "" && p.Filename == "" {
			all = append(all, words)
		}
	}
	return strings.Join(all, "\n")
}

type task struct {
	ID     string `json:"id"`
	Status struct {
		State   string   `json:"state"`
		Message *message `json:"message"`
	} `json:"status"`
	Artifacts []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Parts       []part `json:"parts"`
	} `json:"artifacts"`
}

func (t task) words() string {
	var all []string
	for _, a := range t.Artifacts {
		if words := wordsOf(a.Parts); words != "" {
			all = append(all, words)
		}
	}
	if len(all) == 0 && t.Status.Message != nil {
		return wordsOf(t.Status.Message.Parts)
	}
	return strings.Join(all, "\n")
}

// over says whether nothing comes any more, and why there are no words then.
func (t task) over() (is bool, err error) {
	switch state := strings.TrimPrefix(t.Status.State, "TASK_STATE_"); state {
	case "COMPLETED":
		return true, nil
	case "FAILED":
		return true, fmt.Errorf("it has failed: %s", cmp.Or(t.words(), "it does not say why"))
	case "CANCELED":
		return true, errors.New("it was stopped where it runs")
	case "REJECTED":
		return true, fmt.Errorf("it does not take the task: %s", cmp.Or(t.words(), "it does not say why"))
	case "INPUT_REQUIRED", "AUTH_REQUIRED":
		return true, fmt.Errorf("it wants to know something before it goes on, and nobody is there to answer: %s", cmp.Or(t.words(), "it does not say what"))
	}
	return false, nil
}

// Send gives it a task, and says what the task is called there, or its answer when it answers at once. The same id is the
// same message: it runs once, however often it comes.
func (a *Agent) Send(ctx context.Context, id, text string) (task string, says Answer, err error) {
	params := map[string]any{"message": message{ID: id, Role: "ROLE_USER", Parts: []part{{Text: text}}}, "configuration": map[string]any{"returnImmediately": true, "acceptedOutputModes": mayCome}}
	for tries := 0; ; tries++ {
		var is struct {
			Task    *struct{ ID string }
			Message *message
		}
		err = a.calls(ctx, "SendMessage", params, &is)
		var no Refused
		switch {
		case err == nil && is.Task != nil && is.Task.ID != "":
			return is.Task.ID, says, nil
		case err == nil && is.Message != nil:
			m := Made{}
			if m.adds(is.Message.Parts); len(m.Files)+len(m.Elsewhere) > 0 {
				says.Made = []Made{m}
			}
			says.Words = wordsOf(is.Message.Parts)
			return "", says, nil
		case err == nil:
			return "", says, errors.New("it answers with no task and no message")
		case tries < 5 && errors.As(err, &no) && no.Reason != "":
			if !rests(ctx, time.Duration(tries+1)*200*time.Millisecond) {
				return "", says, ctx.Err()
			}
			continue
		}
		return "", says, err
	}
}

func rests(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// mayCome is what it may answer with: words first, and what can be shown to a person.
var mayCome = []string{"text/plain", "text/html", "text/markdown", "text/csv", "image/png", "image/jpeg", "image/svg+xml", "application/pdf"}

// Waits looks at a task until it is over, and returns what it has brought. A server that is away for a while ends nothing.
func (a *Agent) Waits(ctx context.Context, id string, each time.Duration) (says Answer, err error) {
	for away := 0; ; {
		var is task
		err := a.calls(ctx, "GetTask", map[string]any{"id": id, "historyLength": 0}, &is)
		var no Refused
		switch {
		case ctx.Err() != nil:
			return says, ctx.Err()
		case errors.As(err, &no):
			return says, err
		case err != nil:
			if away++; away >= 10 {
				return says, fmt.Errorf("its server does not answer any more: %w", err)
			}
		default:
			away = 0
			if done, err := is.over(); done {
				return is.answer(), err
			}
		}
		if !rests(ctx, each) {
			return says, ctx.Err()
		}
		each = min(each+each/2, mostWait)
	}
}

// Stop ends a task.
func (a *Agent) Stop(ctx context.Context, id string) error {
	var is json.RawMessage
	return a.calls(ctx, "CancelTask", map[string]any{"id": id}, &is)
}
