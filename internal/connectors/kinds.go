package connectors

import (
	"bytes"
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/codemap"
	"github.com/agenity-org/agenity/internal/colleague"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/keychain"
	"github.com/agenity-org/agenity/internal/ocr"
	"github.com/agenity-org/agenity/internal/pdf"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/speech"
	"github.com/agenity-org/agenity/internal/stores"
	"github.com/agenity-org/agenity/internal/wayout"
)

// The kinds of service, as Agenity calls them. Whoever speaks the form of a kind is one of it, by itself or through the
// adapter of its connector: Agenity sees no difference.
type (
	// ModelService answers a prompt.
	ModelService interface {
		Says(ctx context.Context, model, prompt string) (string, error)
		Models(ctx context.Context) ([]string, error)
	}
	// VoiceService writes down what a person says, or reads a text out. speech.Service is one.
	VoiceService interface {
		WriteDown(ctx context.Context, sound []byte, language string) (string, error)
		ReadOut(ctx context.Context, text string) (io.ReadCloser, string, error)
		Answers(ctx context.Context, path string) error
	}
	// PlaceService runs programs. places.Remote is one.
	PlaceService = places.Place
	// CodeService says what an account at a Git server reaches. Repositories and tickets are then read and written by
	// internal/discovery and internal/board.
	CodeService interface {
		Whose(ctx context.Context) (name string, err error)
	}
	// AgentService is an agent of somebody else. colleague.Agent is one.
	AgentService interface {
		Send(ctx context.Context, id, text string) (task string, says colleague.Answer, err error)
		Waits(ctx context.Context, id string, each time.Duration) (colleague.Answer, error)
		Stop(ctx context.Context, id string) error
	}
	// ToolService has tools for the agents. left is how many of them no agent gets.
	ToolService interface {
		Tools(ctx context.Context) (names []string, left int, err error)
	}
	// SignInService is where people sign in, and who they are.
	SignInService interface {
		Doors(ctx context.Context) (Doors, error)
		People(ctx context.Context) ([]Person, error)
	}
	// DocumentService has documents. internal/sources reads them.
	DocumentService interface {
		Names(ctx context.Context) ([]string, error)
	}
	// EventService hears what happened.
	EventService interface {
		Hear(ctx context.Context, e Event) error
	}
	// MapService draws a map of code and answers questions about it. internal/codemap keeps the maps.
	MapService = codemap.Tool
	// BrowserService says which files the browser for the tests is. internal/browsers fetches and keeps them.
	BrowserService = browsers.Tool
	// ScanService reads the pictures of pages, and PDFService the pages of PDF files. internal/memory asks them.
	ScanService = ocr.Tool
	PDFService  = pdf.Tool
	// KeyService keeps secrets.
	KeyService = keychain.Store
	// MeaningService finds the passages that mean nearly the same. internal/memory fills it, and asks it with the rights of who asks.
	MeaningService = stores.MeaningHome
	// MeaningModelService says in numbers what a text means.
	MeaningModelService = stores.Model
	// RelationsService gets a copy of which text belongs to which.
	RelationsService = stores.Home
	// SafetyService looks for a part of what is not safe. internal/safety judges what it finds.
	SafetyService = safety.Tool
)

var (
	_ VoiceService  = speech.Service{}
	_ AgentService  = (*colleague.Agent)(nil)
	_ ModelService  = models{}
	_ ToolService   = tools{}
	_ SignInService = signIn{}
	_ EventService  = events{}
	_ CodeService   = code{}

	_ DocumentService = documents{}
)

// Doors are the addresses of a sign-in with OpenID Connect, as its discovery document names them.
type Doors struct {
	Issuer string `json:"issuer"`
	Asks   string `json:"authorization_endpoint"`
	Gives  string `json:"token_endpoint"`
	Keys   string `json:"jwks_uri"`
}

// Person is one of those who can sign in.
type Person struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Email  string   `json:"email"`
	Groups []string `json:"groups"`
}

// Event is something that happened.
type Event struct {
	ID      string    `json:"id"` // the same each time the same thing is told
	Kind    string    `json:"kind"`
	Project string    `json:"project,omitempty"`
	Ticket  int       `json:"ticket,omitempty"`
	At      time.Time `json:"at"`
	Says    string    `json:"says"`
	Link    string    `json:"link,omitempty"` // to the page of Agenity, where it knows at which address people open it
}

// service is where a service of a connector is called: with an account, by a client that goes through its adapter when it
// has one.
type service struct {
	name    string
	address string
	form    string
	key     string
	client  *http.Client
}

// answer is the most that Agenity reads of an answer that is no sound.
const answer = 4 << 20

// statusError is an answer that is no good one.
type statusError struct {
	name   string
	status int
}

func (e statusError) Error() string {
	switch e.status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return e.name + " does not take the account"
	case http.StatusNotFound:
		return e.name + " has nothing at this address"
	}
	return fmt.Sprintf("%s answers with an error (%d)", e.name, e.status)
}

// sends sends a question. The answer is a good one, and whoever gets it closes it. With an error that is an answer too, its header
// comes along.
func (s service) sends(ctx context.Context, method, path string, header http.Header, body any) (*http.Response, error) {
	var send io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		send = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(s.address, "/")+path, send)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if s.key != "" {
		req.Header.Set("Authorization", "Bearer "+s.key)
	}
	for k, v := range header {
		req.Header[k] = v
	}
	a, err := s.client.Do(req)
	if err != nil {
		var no *Misbehaved
		var silent *wayout.Silent
		switch {
		case errors.As(err, &no):
			return nil, no
		case errors.As(err, &silent):
			return nil, silent
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			return nil, fmt.Errorf("%s does not answer in time", s.name)
		}
		var not *NotIn
		if errors.As(err, &not) {
			return nil, not
		}
		return nil, fmt.Errorf("%s does not answer", s.name)
	}
	if a.StatusCode/100 != 2 {
		a.Body.Close()
		return a, statusError{s.name, a.StatusCode}
	}
	return a, nil
}

// asks sends a question and reads the answer, a value of JSON.
func (s service) asks(ctx context.Context, method, path string, header http.Header, body, into any) (http.Header, error) {
	a, err := s.sends(ctx, method, path, header, body)
	if a == nil {
		return nil, err
	}
	defer a.Body.Close()
	if err != nil {
		return a.Header, err
	}
	if into == nil {
		return a.Header, nil
	}
	b, err := io.ReadAll(io.LimitReader(a.Body, answer))
	if err != nil || json.Unmarshal(b, into) != nil {
		return a.Header, fmt.Errorf("%s answers something that Agenity does not understand", s.name)
	}
	return a.Header, nil
}

type models struct{ service }

func (m models) Says(ctx context.Context, model, prompt string) (string, error) {
	said := []map[string]string{{"role": "user", "content": prompt}}
	switch m.form {
	case register.AnthropicMessages:
		var a struct {
			Content []struct{ Text string }
		}
		header := http.Header{"X-Api-Key": {m.key}, "Anthropic-Version": {"2023-06-01"}}
		if _, err := m.asks(ctx, http.MethodPost, "/v1/messages", header, map[string]any{"model": model, "max_tokens": 64, "messages": said}, &a); err != nil {
			return "", err
		}
		for _, part := range a.Content {
			if part.Text != "" {
				return part.Text, nil
			}
		}
	case register.Gemini:
		var a struct {
			Candidates []struct {
				Content struct{ Parts []struct{ Text string } }
			}
		}
		body := map[string]any{"contents": []any{map[string]any{"parts": []any{map[string]string{"text": prompt}}}}}
		if _, err := m.asks(ctx, http.MethodPost, "/v1beta/models/"+url.PathEscape(model)+":generateContent", http.Header{"X-Goog-Api-Key": {m.key}}, body, &a); err != nil {
			return "", err
		}
		if len(a.Candidates) > 0 && len(a.Candidates[0].Content.Parts) > 0 {
			return a.Candidates[0].Content.Parts[0].Text, nil
		}
	default:
		var a struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if _, err := m.asks(ctx, http.MethodPost, "/chat/completions", nil, map[string]any{"model": model, "messages": said}, &a); err != nil {
			return "", err
		}
		if len(a.Choices) > 0 {
			return a.Choices[0].Message.Content, nil
		}
	}
	return "", fmt.Errorf("%s answers without a word", m.name)
}

func (m models) Models(ctx context.Context) (ids []string, err error) {
	var a struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	_, err = m.asks(ctx, http.MethodGet, "/models", nil, nil, &a)
	for _, d := range a.Data {
		ids = append(ids, d.ID)
	}
	return ids, err
}

type code struct {
	service
	its forge.Entry
}

// codeOf is a Git service with its own code, or with the adapter of its connector.
func (s *Shelf) codeOf(it Item, g Gift, at service) code {
	if w, is := at.client.Transport.(*way); is {
		at.address = w.address
		return code{at, s.gitOf(it, g, w.address)}
	}
	its, _ := forge.Of(forge.Kind(g.Form))
	return code{at, its}
}

// Whose asks with the account who it is.
func (c code) Whose(ctx context.Context) (string, error) {
	its := c.its
	api := its.API(c.address)
	if api == "" {
		return "", fmt.Errorf("%s is no address of %s", c.address, c.name)
	}
	who, err := its.Service.Whose(ctx, forge.Server{Asker: asker{c.service, its}, Kind: its.Kind, Name: c.name, Home: its.Home(c.address), API: api})
	return cmp.Or(who.Login, who.Name), err
}

// asker asks a Git service with the account of the connector.
type asker struct {
	service
	its forge.Entry
}

func (a asker) Account() error { return nil }

func (a asker) AskAt(ctx context.Context, method, address string, body, into any) error {
	header := http.Header{}
	header.Set(a.its.Authorization(a.key))
	for name, value := range a.its.Headers {
		header.Set(name, value)
	}
	a.address, a.key = "", ""
	_, err := a.asks(ctx, method, address, header, body, into)
	return err
}

type signIn struct {
	service
	people     service // where the list of them is
	peopleForm string
}

func (s signIn) Doors(ctx context.Context) (d Doors, err error) {
	open := s.service
	open.key = "" // anybody may read it
	if _, err := open.asks(ctx, http.MethodGet, "/.well-known/openid-configuration", nil, nil, &d); err != nil {
		return d, err
	}
	if d.Issuer == "" || d.Asks == "" || d.Gives == "" || d.Keys == "" {
		return d, fmt.Errorf("%s does not say where one signs in", s.name)
	}
	return d, nil
}

func (s signIn) People(ctx context.Context) (all []Person, err error) {
	switch s.peopleForm {
	case FormSCIM:
		for from := 1; ; {
			var a struct {
				Total     int `json:"totalResults"`
				Resources []struct {
					ID       string `json:"id"`
					UserName string `json:"userName"`
					Name     string `json:"displayName"`
					Emails   []struct{ Value string }
					Groups   []struct{ Display string }
					Active   *bool
				} `json:"Resources"`
			}
			if _, err := s.people.asks(ctx, http.MethodGet, fmt.Sprintf("/Users?startIndex=%d&count=200", from), nil, nil, &a); err != nil {
				return nil, err
			}
			for _, r := range a.Resources {
				if r.Active != nil && !*r.Active {
					continue
				}
				p := Person{ID: r.ID, Name: cmp.Or(r.Name, r.UserName)}
				if len(r.Emails) > 0 {
					p.Email = r.Emails[0].Value
				}
				for _, g := range r.Groups {
					p.Groups = append(p.Groups, g.Display)
				}
				all = append(all, p)
			}
			if from += len(a.Resources); len(a.Resources) == 0 || from > a.Total {
				return all, nil
			}
		}
	case FormList:
		_, err := s.people.asks(ctx, http.MethodGet, "", nil, nil, &all)
		return all, err
	}
	return nil, nil
}

type events struct{ service }

// Hear sends an event, signed with the account so that whoever hears it knows who says it.
func (e events) Hear(ctx context.Context, what Event) error {
	b, err := json.Marshal(what)
	if err != nil {
		return err
	}
	h := hmac.New(sha256.New, []byte(e.account()))
	h.Write(b)
	signed := e.service
	signed.key = "" // the account signs, and it goes nowhere
	_, err = signed.asks(ctx, http.MethodPost, "", http.Header{"X-Hub-Signature-256": {"sha256=" + hex.EncodeToString(h.Sum(nil))}}, json.RawMessage(b), nil)
	return err
}
