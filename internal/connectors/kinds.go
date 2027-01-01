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

	"github.com/agenity-org/agenity/internal/colleague"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/speech"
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
	// ToolService has tools for the agents.
	ToolService interface {
		Tools(ctx context.Context) ([]string, error)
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
	ID      string    `json:"id"`
	Kind    string    `json:"kind"`
	Project string    `json:"project,omitempty"`
	At      time.Time `json:"at"`
	Says    string    `json:"says"`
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

// asks sends a question and reads the answer, a value of JSON.
func (s service) asks(ctx context.Context, method, path string, header http.Header, body, into any) (http.Header, error) {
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
		if errors.As(err, &no) {
			return nil, no
		}
		return nil, fmt.Errorf("%s does not answer", s.name)
	}
	defer a.Body.Close()
	if a.StatusCode/100 != 2 {
		return a.Header, statusError{s.name, a.StatusCode}
	}
	if into == nil {
		return a.Header, nil
	}
	b, err := io.ReadAll(io.LimitReader(a.Body, answer))
	if err == nil && strings.HasPrefix(a.Header.Get("Content-Type"), "text/event-stream") {
		b = lastEvent(b)
	}
	if err != nil || json.Unmarshal(b, into) != nil {
		return a.Header, fmt.Errorf("%s answers something that Agenity does not understand", s.name)
	}
	return a.Header, nil
}

// lastEvent is the data of the last event of a stream.
func lastEvent(b []byte) (data []byte) {
	for _, l := range bytes.Split(b, []byte("\n")) {
		if rest, is := bytes.CutPrefix(l, []byte("data:")); is {
			data = bytes.TrimSpace(rest)
		}
	}
	return data
}

type models struct{ service }

func (m models) Says(ctx context.Context, model, prompt string) (string, error) {
	said := []map[string]string{{"role": "user", "content": prompt}}
	switch m.form {
	case register.Anthropic:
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

type code struct{ service }

// Whose asks with the account who it is.
func (c code) Whose(ctx context.Context) (string, error) {
	path, header := "/user", http.Header{}
	switch c.form {
	case "github":
		if HostOf(c.address) == "github.com" {
			c.address = "https://api.github.com"
		} else {
			path = "/api/v3/user"
		}
	case "gitlab":
		path = "/api/v4/user"
	case "gitea":
		path = "/api/v1/user"
		header.Set("Authorization", "token "+c.key)
	case "bitbucket":
		c.address = "https://api.bitbucket.org/2.0"
	}
	var who struct{ Login, Username, Name string }
	if _, err := c.asks(ctx, http.MethodGet, path, header, nil, &who); err != nil {
		return "", err
	}
	return cmp.Or(who.Login, who.Username, who.Name), nil
}

type tools struct{ service }

// Tools are the names of what a server of tools has (MCP over HTTP).
func (t tools) Tools(ctx context.Context) (names []string, err error) {
	type call struct {
		Version string `json:"jsonrpc"`
		ID      int    `json:"id,omitempty"`
		Method  string `json:"method"`
		Params  any    `json:"params,omitempty"`
	}
	header := http.Header{"Accept": {"application/json, text/event-stream"}}
	hello := map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "agenity", "version": "1"}}
	back, err := t.asks(ctx, http.MethodPost, "", header, call{"2.0", 1, "initialize", hello}, &struct{}{})
	if err != nil {
		return nil, err
	}
	if id := back.Get("Mcp-Session-Id"); id != "" {
		header.Set("Mcp-Session-Id", id)
	}
	if _, err := t.asks(ctx, http.MethodPost, "", header, call{"2.0", 0, "notifications/initialized", nil}, nil); err != nil {
		return nil, err
	}
	var a struct {
		Result struct {
			Tools []struct{ Name string }
		}
	}
	if _, err := t.asks(ctx, http.MethodPost, "", header, call{"2.0", 2, "tools/list", map[string]any{}}, &a); err != nil {
		return nil, err
	}
	for _, one := range a.Result.Tools {
		names = append(names, one.Name)
	}
	return names, nil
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
	h := hmac.New(sha256.New, []byte(e.key))
	h.Write(b)
	signed := e.service
	signed.key = ""
	_, err = signed.asks(ctx, http.MethodPost, "", http.Header{"X-Hub-Signature-256": {"sha256=" + hex.EncodeToString(h.Sum(nil))}}, json.RawMessage(b), nil)
	return err
}
