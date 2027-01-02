package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/forge"
)

// NewClient makes the client for the requests to a git host. They carry a token, so
// it follows no answer that leads to another server.
func NewClient() *http.Client {
	return &http.Client{Timeout: 15 * time.Second, Transport: plainWay, CheckRedirect: func(next *http.Request, before []*http.Request) error {
		from, to := before[0].URL, next.URL
		same := from.Scheme == to.Scheme && from.Host == to.Host || from.Scheme == "http" && to.Scheme == "https" && from.Hostname() == to.Hostname()
		if !same || len(before) >= 10 {
			return ErrOtherServer
		}
		return nil
	}}
}

// Ask sends a request to the host of an account, in the name of the account when
// there is a token, and reads the answer into out.
func Ask(ctx context.Context, kind Kind, method, address, token string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return err
	}
	e, there := forge.Of(kind)
	if !there && kind != "" { // it was switched off in between, and the account goes nowhere without it
		return forge.Refusal{Status: http.StatusUnprocessableEntity, Words: "The connector of this Git service is switched off, or it is not there any more."}
	}
	if token != "" {
		req.Header.Set(e.Authorization(token))
	}
	req.Header.Set("Accept", "application/json")
	for name, value := range e.Headers {
		req.Header.Set(name, value)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	was := before(kind, req, token)
	client := NewClient()
	if e.Way != nil { // it ends what takes too long by itself
		client.Transport, client.Timeout = e.Way, 0
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	was.or(resp)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		said, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		text := strings.TrimSpace(string(said))
		if token != "" {
			text = strings.ReplaceAll(text, token, "…")
		}
		return &HTTPError{Kind: kind, Status: resp.StatusCode, Path: req.URL.Path, Said: text}
	}
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(out); err != nil {
		return fmt.Errorf("%w: %w", ErrNoAnswer, err)
	}
	return nil
}
